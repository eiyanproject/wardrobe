package tagger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"strconv"
	"time"

	ort "github.com/yalue/onnxruntime_go"
	"golang.org/x/image/draw"
)

const (
	cutSide    = 320 // what the model looks at; the photo is stretched to it
	cutLongest = 800
	cutBytes   = 150_000
	// Exit codes of the cut-out process that are no crash.
	exitPhoto   = 3
	exitNothing = 4
)

// ErrNothing: no garment stands out from the photo's background.
var ErrNothing = errors.New("nothing to cut out")

// CutOut gives the garment without its background as WebP, or nil when that
// would not look right. The model runs in a process of its own, which is gone
// before the picture is compressed.
func CutOut(photo []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Always this same program. nosemgrep: go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	picture, err := pipe(exec.CommandContext(ctx, os.Args[0], "cutout"), photo)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		switch exit.ExitCode() {
		case exitPhoto:
			return nil, ErrPhoto
		case exitNothing:
			return nil, nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("cut-out: %w", err)
	}
	return smallEnough(func(quality int) ([]byte, error) {
		q := strconv.Itoa(quality)
		return pipe(exec.CommandContext(ctx, "cwebp", "-quiet", "-q", q, "-alpha_q", q, "-o", "-", "--", "-"), picture)
	})
}

func pipe(cmd *exec.Cmd, in []byte) ([]byte, error) {
	var out, bad bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(in), &out, &bad
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%w: %.200s", err, bad.String())
	}
	return out.Bytes(), nil
}

func smallEnough(encode func(quality int) ([]byte, error)) ([]byte, error) {
	for _, q := range []int{80, 60, 40, 20} {
		b, err := encode(q)
		if err != nil {
			return nil, err
		}
		if len(b) <= cutBytes {
			return b, nil
		}
	}
	return nil, fmt.Errorf("a cut-out over %d bytes at the lowest quality", cutBytes)
}

// CutOne is the cut-out process: a JPEG in, a PNG out. ExitCode tells main how
// to end for its errors.
func CutOne(library, file string, in io.Reader, out io.Writer) error {
	src, err := jpeg.Decode(in)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrPhoto, err)
	}
	m, err := findGarment(library, file, src)
	if err != nil {
		return err
	}
	picture := cut(src, m)
	if picture == nil {
		return ErrNothing
	}
	return (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(out, picture)
}

func ExitCode(err error) int {
	switch {
	case errors.Is(err, ErrPhoto):
		return exitPhoto
	case errors.Is(err, ErrNothing):
		return exitNothing
	}
	return 1
}

// findGarment asks U²-Net small how much each spot belongs to the garment.
func findGarment(library, file string, src image.Image) ([]float32, error) {
	ort.SetSharedLibraryPath(library)
	if err := ort.InitializeEnvironment(); err != nil {
		return nil, err
	}
	ins, outs, err := ort.GetInputOutputInfo(file)
	if err != nil {
		return nil, err
	}
	if len(ins) != 1 || len(outs) == 0 {
		return nil, fmt.Errorf("%s is not the expected model", file)
	}
	o, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer func() { _ = o.Destroy() }()
	// Without these two it keeps memory for a second photo that never comes.
	if err := errors.Join(o.SetIntraOpNumThreads(2), o.SetCpuMemArena(false), o.SetMemPattern(false)); err != nil {
		return nil, err
	}
	s, err := ort.NewDynamicAdvancedSession(file, []string{ins[0].Name}, []string{outs[0].Name}, o)
	if err != nil {
		return nil, err
	}
	defer func() { _ = s.Destroy() }()

	small := image.NewRGBA(image.Rect(0, 0, cutSide, cutSide))
	draw.BiLinear.Scale(small, small.Bounds(), src, src.Bounds(), draw.Src, nil)
	x := make([]float32, 3*cutSide*cutSide)
	mean, spread := [3]float32{.485, .456, .406}, [3]float32{.229, .224, .225}
	for i := range cutSide * cutSide {
		for c := range 3 {
			x[c*cutSide*cutSide+i] = (float32(small.Pix[i*4+c])/255 - mean[c]) / spread[c]
		}
	}
	in, err := ort.NewTensor(ort.NewShape(1, 3, cutSide, cutSide), x)
	if err != nil {
		return nil, err
	}
	defer func() { _ = in.Destroy() }()
	res := []ort.Value{nil}
	if err := s.Run([]ort.Value{in}, res); err != nil {
		return nil, err
	}
	defer func() { _ = res[0].Destroy() }()
	t, ok := res[0].(*ort.Tensor[float32])
	if !ok || len(t.GetData()) != cutSide*cutSide {
		return nil, fmt.Errorf("the model answered with %T", res[0])
	}
	return append([]float32{}, t.GetData()...), nil
}

// cut leaves the part of src that mask is sure about, trimmed to it. nil: the
// mask covers so little or so much that it cannot be right.
func cut(src image.Image, mask []float32) *image.NRGBA {
	lo, hi := mask[0], mask[0]
	for _, v := range mask {
		lo, hi = min(lo, v), max(hi, v)
	}
	if hi-lo < 0.01 {
		return nil
	}
	soft := image.NewGray(image.Rect(0, 0, cutSide, cutSide))
	box, kept := image.Rectangle{}, 0
	for i, v := range mask {
		v = (v - lo) / (hi - lo)
		soft.Pix[i] = uint8(255 * min(1, max(0, (v-0.1)/0.8))) // no haze, no thin spots
		if v > 0.5 {
			kept++
			box = box.Union(image.Rect(i%cutSide, i/cutSide, i%cutSide+1, i/cutSide+1))
		}
	}
	if share := float64(kept) / float64(len(mask)); share < 0.05 || share > 0.95 {
		return nil
	}
	box = box.Inset(-2).Intersect(soft.Bounds())

	b := src.Bounds()
	from := image.Rect(
		b.Min.X+box.Min.X*b.Dx()/cutSide, b.Min.Y+box.Min.Y*b.Dy()/cutSide,
		b.Min.X+box.Max.X*b.Dx()/cutSide, b.Min.Y+box.Max.Y*b.Dy()/cutSide)
	scale := min(1, float64(cutLongest)/float64(max(from.Dx(), from.Dy())))
	to := image.Rect(0, 0, max(1, int(float64(from.Dx())*scale)), max(1, int(float64(from.Dy())*scale)))
	picture, alpha := image.NewRGBA(to), image.NewGray(to)
	draw.CatmullRom.Scale(picture, to, src, from, draw.Src, nil)
	draw.BiLinear.Scale(alpha, to, soft, box, draw.Src, nil)
	out := image.NewNRGBA(to)
	for i, a := range alpha.Pix {
		p := picture.Pix[i*4:]
		out.SetNRGBA(i%to.Dx(), i/to.Dx(), color.NRGBA{p[0], p[1], p[2], a})
	}
	return out
}
