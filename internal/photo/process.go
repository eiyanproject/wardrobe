package photo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	stddraw "image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"runtime/debug"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

const (
	photoSide, photoBytes = 1600, 500_000
	thumbSide, thumbBytes = 400, 40_000
)

type Result struct {
	Photo, Thumb  []byte // JPEG
	Width, Height int
	SHA256        string // of Photo
}

// one lets a single picture be read and opened at a time: two large ones
// together would not fit in the app's memory.
var one sync.Mutex

func Process(r io.Reader) (Result, error) {
	one.Lock()
	defer one.Unlock()

	data, err := readAll(r)
	if err != nil {
		return Result{}, fmt.Errorf("read upload: %w", err)
	}
	if len(data) > maxUpload {
		return Result{}, ErrTooLarge
	}
	in, err := inspect(data)
	if err != nil {
		return Result{}, err
	}
	src, err := decode(in.format, data)
	if err != nil {
		return Result{}, ErrDamaged
	}
	if len(data) > releaseOver {
		debug.FreeOSMemory() // data is not used again
	}

	photo := turn(shrink(src, photoSide, in.clear), in.orientation)

	big, err := encode(photo, photoSide, photoBytes, 85, 35)
	if err != nil {
		return Result{}, err
	}
	thumb, err := encode(photo, thumbSide, thumbBytes, 80, 30)
	if err != nil {
		return Result{}, err
	}
	c, err := jpeg.DecodeConfig(bytes.NewReader(big))
	if err != nil {
		return Result{}, err
	}
	sum := sha256.Sum256(big)
	return Result{Photo: big, Thumb: thumb, Width: c.Width, Height: c.Height, SHA256: hex.EncodeToString(sum[:])}, nil
}

// releaseOver: after a file this large its memory is given back at once,
// before the next step needs more. Smaller ones wait for the usual clean-up.
const releaseOver = 2_000_000

// readAll reads in pieces and joins them once. io.ReadAll grows one buffer and
// leaves twice the file size behind as garbage.
func readAll(r io.Reader) ([]byte, error) {
	const piece = 1 << 20
	var pieces [][]byte
	total := 0
	r = io.LimitReader(r, maxUpload+1)
	for {
		b := make([]byte, piece)
		n, err := io.ReadFull(r, b)
		pieces = append(pieces, b[:n])
		total += n
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	out := make([]byte, 0, total)
	for i, b := range pieces {
		out = append(out, b...)
		pieces[i] = nil
	}
	if total > releaseOver {
		debug.FreeOSMemory()
	}
	return out, nil
}

func decode(f format, b []byte) (image.Image, error) {
	switch f {
	case formatPNG:
		return png.Decode(bytes.NewReader(b))
	case formatWebP:
		return webp.Decode(bytes.NewReader(b))
	default:
		return jpeg.Decode(bytes.NewReader(b))
	}
}

// shrink makes the longer side at most side, never larger than it was. With
// onWhite, see-through parts become white instead of black.
func shrink(m image.Image, side int, onWhite bool) *image.RGBA {
	w, h := m.Bounds().Dx(), m.Bounds().Dy()
	if rgba, ok := m.(*image.RGBA); ok && w <= side && h <= side && !onWhite {
		return rgba
	}
	if long := max(w, h); long > side {
		w, h = max(1, w*side/long), max(1, h*side/long)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	scale := func(to *image.RGBA, full image.Rectangle) {
		op := draw.Src
		if onWhite {
			stddraw.Draw(to, to.Bounds(), image.NewUniform(color.White), image.Point{}, stddraw.Src)
			op = draw.Over
		}
		draw.ApproxBiLinear.Scale(to, full, m, m.Bounds(), op, nil)
	}
	if m.Bounds().Dx() <= 2*w && m.Bounds().Dy() <= 2*h {
		scale(out, out.Bounds())
		return out
	}
	// More than half: first to twice the size, then average each 2x2 block, so
	// fine patterns do not turn into noise. In bands, because the whole
	// in-between picture would take another 30 MB.
	const rows = 64
	double := image.Rect(0, 0, 2*w, 2*h)
	buf := make([]uint8, 2*w*4*2*rows)
	for y := 0; y < h; y += rows {
		part := image.Rect(0, y, w, min(y+rows, h))
		band := &image.RGBA{Pix: buf, Stride: 2 * w * 4, Rect: image.Rect(0, 2*part.Min.Y, 2*w, 2*part.Max.Y)}
		scale(band, double)
		draw.ApproxBiLinear.Scale(out, part, band, band.Bounds(), draw.Src, nil)
	}
	return out
}

// turn puts the picture upright. The camera only noted which way it was held.
func turn(m *image.RGBA, orientation int) *image.RGBA {
	if orientation <= 1 {
		return m
	}
	w, h := m.Bounds().Dx(), m.Bounds().Dy()
	outW, outH := w, h
	if orientation >= 5 {
		outW, outH = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, outW, outH))
	for y := range outH {
		for x := range outW {
			var sx, sy int
			switch orientation {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			copy(out.Pix[out.PixOffset(x, y):][:4], m.Pix[m.PixOffset(sx, sy):][:4])
		}
	}
	return out
}

// encode lowers the quality, then the size, until the JPEG fits in limit.
func encode(m *image.RGBA, side, limit, best, worst int) ([]byte, error) {
	for ; ; side = side * 4 / 5 {
		s := shrink(m, side, false)
		for q := best; q >= worst; q -= 10 {
			var b bytes.Buffer
			if err := jpeg.Encode(&b, s, &jpeg.Options{Quality: q}); err != nil {
				return nil, err
			}
			if b.Len() <= limit {
				return b.Bytes(), nil
			}
		}
	}
}
