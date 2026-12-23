package photo

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

var (
	red   = color.RGBA{220, 20, 20, 255}
	green = color.RGBA{20, 200, 20, 255}
	grey  = color.RGBA{120, 120, 120, 255}
)

func fill(m draw.Image, r image.Rectangle, c color.Color) {
	draw.Draw(m, r, image.NewUniform(c), image.Point{}, draw.Src)
}

func asJPEG(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withEXIF puts an EXIF block with this orientation and a GPS marker into a JPEG.
func withEXIF(jpg []byte, orientation uint16) []byte {
	e := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01")
	e = binary.BigEndian.AppendUint16(e, orientation)
	e = append(e, 0, 0, 0, 0, 0, 0)
	e = append(e, "GPSLatitude 35.6"...)
	out := append([]byte{}, jpg[:2]...)
	out = append(out, 0xFF, 0xE1)
	out = binary.BigEndian.AppendUint16(out, uint16(len(e)+2))
	return append(append(out, e...), jpg[2:]...)
}

func process(t *testing.T, b []byte) (Result, image.Image) {
	t.Helper()
	r, err := Process(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	m, err := jpeg.Decode(bytes.NewReader(r.Photo))
	if err != nil {
		t.Fatal(err)
	}
	if m.Bounds().Dx() != r.Width || m.Bounds().Dy() != r.Height {
		t.Fatalf("says %dx%d, is %v", r.Width, r.Height, m.Bounds())
	}
	return r, m
}

func near(c color.Color, want color.RGBA) bool {
	r, g, b, _ := c.RGBA()
	d := func(a uint32, b uint8) bool { x := int(a>>8) - int(b); return x > -40 && x < 40 }
	return d(r, want.R) && d(g, want.G) && d(b, want.B)
}

func TestOrientation(t *testing.T) {
	const tl, tr, bl, br = 0, 1, 2, 3
	corner := func(b image.Rectangle, c int) image.Rectangle {
		const n = 16
		x, y := b.Min.X, b.Min.Y
		if c == tr || c == br {
			x = b.Max.X - n
		}
		if c == bl || c == br {
			y = b.Max.Y - n
		}
		return image.Rect(x, y, x+n, y+n)
	}
	// Where the upright picture's top-left (red) and top-right (green)
	// corners are in the stored one.
	for o, at := range map[uint16][2]int{1: {tl, tr}, 2: {tr, tl}, 3: {br, bl}, 4: {bl, br}, 5: {tl, bl}, 6: {bl, tl}, 7: {br, tr}, 8: {tr, br}} {
		m := image.NewRGBA(image.Rect(0, 0, 96, 64))
		fill(m, m.Bounds(), grey)
		fill(m, corner(m.Bounds(), at[0]), red)
		fill(m, corner(m.Bounds(), at[1]), green)
		r, got := process(t, withEXIF(asJPEG(t, m), o))
		wantW := 96
		if o >= 5 {
			wantW = 64
		}
		if r.Width != wantW {
			t.Errorf("orientation %d: %dx%d", o, r.Width, r.Height)
			continue
		}
		if !near(got.At(6, 6), red) || !near(got.At(r.Width-7, 6), green) {
			t.Errorf("orientation %d: corners %v %v", o, got.At(6, 6), got.At(r.Width-7, 6))
		}
	}
}

func TestDropsMetadata(t *testing.T) {
	in := withEXIF(asJPEG(t, image.NewRGBA(image.Rect(0, 0, 50, 50))), 1)
	if !bytes.Contains(in, []byte("GPS")) {
		t.Fatal("the sample has no GPS")
	}
	r, _ := process(t, in)
	for _, b := range [][]byte{r.Photo, r.Thumb} {
		if bytes.Contains(b, []byte("Exif")) || bytes.Contains(b, []byte("GPS")) {
			t.Fatal("metadata was kept")
		}
	}
}

func TestLimits(t *testing.T) {
	// Noise is the hardest thing to compress.
	noise := image.NewRGBA(image.Rect(0, 0, 2400, 1800))
	rnd := rand.New(rand.NewPCG(1, 2))
	for i := range noise.Pix {
		noise.Pix[i] = uint8(rnd.Uint32())
	}
	r, _ := process(t, asJPEG(t, noise))
	if len(r.Photo) > 500_000 || max(r.Width, r.Height) > 1600 {
		t.Errorf("photo: %d bytes, %dx%d", len(r.Photo), r.Width, r.Height)
	}
	c, err := jpeg.DecodeConfig(bytes.NewReader(r.Thumb))
	if err != nil || len(r.Thumb) > 40_000 || max(c.Width, c.Height) > 400 {
		t.Errorf("thumb: %d bytes, %dx%d, %v", len(r.Thumb), c.Width, c.Height, err)
	}
	if len(r.SHA256) != 64 {
		t.Errorf("sha %q", r.SHA256)
	}
}

func TestLargePhotoIsShrunkTo1600(t *testing.T) {
	r, _ := process(t, asJPEG(t, image.NewRGBA(image.Rect(0, 0, 2000, 4000))))
	if r.Width != 800 || r.Height != 1600 {
		t.Fatalf("%dx%d", r.Width, r.Height)
	}
}

func TestShrinkingHasNoSeamsAndNoMoire(t *testing.T) {
	// One-pixel stripes must become even grey, and a smooth ramp must stay
	// smooth where the bands meet.
	stripes := image.NewGray(image.Rect(0, 0, 3200, 3200))
	ramp := image.NewGray(image.Rect(0, 0, 40, 5000))
	for i := range stripes.Pix {
		stripes.Pix[i] = uint8(i%2) * 255
	}
	for i := range ramp.Pix {
		ramp.Pix[i] = uint8(i / 40 * 255 / 5000)
	}
	out := shrink(stripes, 1600, false)
	for i := 0; i < len(out.Pix); i += 4 {
		if out.Pix[i] < 126 || out.Pix[i] > 129 {
			t.Fatalf("stripes gave %d", out.Pix[i])
		}
	}
	out = shrink(ramp, 1600, false)
	for y := 1; y < 1600; y++ {
		if d := int(out.RGBAAt(5, y).R) - int(out.RGBAAt(5, y-1).R); d < 0 || d > 1 {
			t.Fatalf("a seam at row %d: %d", y, d)
		}
	}
}

func TestSmallPhotoIsNotEnlarged(t *testing.T) {
	r, _ := process(t, asJPEG(t, image.NewRGBA(image.Rect(0, 0, 300, 200))))
	if r.Width != 300 || r.Height != 200 {
		t.Fatalf("%dx%d", r.Width, r.Height)
	}
}

func TestVeryLongPhoto(t *testing.T) {
	r, _ := process(t, asJPEG(t, image.NewRGBA(image.Rect(0, 0, 5000, 1))))
	if r.Width != 1600 || r.Height != 1 {
		t.Fatalf("%dx%d", r.Width, r.Height)
	}
}

func TestWebP(t *testing.T) {
	for _, f := range []string{"lossy", "lossless"} {
		b, err := os.ReadFile("testdata/" + f + ".webp")
		if err != nil {
			t.Fatal(err)
		}
		if r, m := process(t, b); r.Width != 60 || !near(m.At(30, 20), color.RGBA{255, 0, 0, 255}) {
			t.Errorf("%s: %dx%d %v", f, r.Width, r.Height, m.At(30, 20))
		}
	}
}

func TestClearBackgroundBecomesWhite(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 40, 40))); err != nil {
		t.Fatal(err)
	}
	webp, err := os.ReadFile("testdata/clear.webp")
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string][]byte{"png": b.Bytes(), "webp": webp} {
		if _, m := process(t, in); !near(m.At(20, 20), color.RGBA{255, 255, 255, 255}) {
			t.Errorf("%s: %v", name, m.At(20, 20))
		}
	}
}

func TestRefusals(t *testing.T) {
	var g bytes.Buffer
	if err := gif.Encode(&g, image.NewPaletted(image.Rect(0, 0, 9, 9), color.Palette{red, green}), nil); err != nil {
		t.Fatal(err)
	}
	good := asJPEG(t, image.NewRGBA(image.Rect(0, 0, 300, 300)))
	for name, c := range map[string]struct {
		in   []byte
		want error
	}{
		"gif":       {g.Bytes(), ErrType},
		"text":      {[]byte("just words, called photo.jpg"), ErrType},
		"nothing":   {nil, ErrType},
		"too large": {append(append([]byte{}, good...), make([]byte, 15_000_000)...), ErrTooLarge},
		"cut short": {good[:len(good)/2], ErrDamaged},
		"only head": {good[:20], ErrDamaged},
	} {
		if _, err := Process(bytes.NewReader(c.in)); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

// resized changes only the size a JPEG claims, and its coding when sof is
// 0xC2 (progressive).
func resized(t *testing.T, w, h int, sof byte) []byte {
	b := asJPEG(t, image.NewRGBA(image.Rect(0, 0, 16, 16)))
	i := bytes.Index(b, []byte{0xFF, 0xC0})
	b[i+1] = sof
	binary.BigEndian.PutUint16(b[i+5:], uint16(h))
	binary.BigEndian.PutUint16(b[i+7:], uint16(w))
	return b
}

func hugePNG(w, h uint32) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	p := b.Bytes()
	binary.BigEndian.PutUint32(p[16:], w)
	binary.BigEndian.PutUint32(p[20:], h)
	binary.BigEndian.PutUint32(p[29:], crc(p[12:29]))
	return p
}

func TestRefusesWhatWillNotFitInMemory(t *testing.T) {
	for name, in := range map[string][]byte{
		"41 megapixels":            resized(t, 8200, 5000, 0xC0),
		"40 megapixel png":         hugePNG(7300, 5475),
		"24 megapixel progressive": resized(t, 6000, 4000, 0xC2),
		"26 megapixel RGB jpeg":    components(resized(t, 6000, 4400, 0xC0), 'R', 0x11, 'G', 0x11, 'B', 0x11),
		"26 megapixel Adobe RGB":   adobeRGB(components(resized(t, 6000, 4400, 0xC0), 1, 0x11, 2, 0x11, 3, 0x11)),
		"40 megapixel odd colour":  components(resized(t, 7300, 5475, 0xC0), 1, 0x22, 2, 0x21, 3, 0x11),
		"19 megapixel interlaced":  interlaced(hugePNG(5000, 3920)),
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := Process(bytes.NewReader(in))
		runtime.ReadMemStats(&after)
		if !errors.Is(err, ErrTooManyPixels) {
			t.Errorf("%s: %v", name, err)
		}
		if used := after.TotalAlloc - before.TotalAlloc; used > 5_000_000 {
			t.Errorf("%s: used %d bytes to say no", name, used)
		}
	}
	if _, err := inspect(resized(t, 7300, 5475, 0xC0)); err != nil {
		t.Errorf("40 megapixel phone photo: %v", err)
	}
}

// components sets the id and sampling of the three parts of a JPEG.
func components(b []byte, idAndSampling ...byte) []byte {
	i := bytes.Index(b, []byte{0xFF, 0xC0}) + 10
	for c := range 3 {
		b[i+3*c], b[i+3*c+1] = idAndSampling[2*c], idAndSampling[2*c+1]
	}
	return b
}

// adobeRGB adds the mark that says the colours are not converted.
func adobeRGB(b []byte) []byte {
	mark := append([]byte{0xFF, 0xEE, 0, 14}, "Adobe\x00\x64\x00\x00\x00\x00\x00"...)
	return slices.Concat(b[:2], mark, b[2:])
}

func interlaced(p []byte) []byte {
	p[28] = 1
	binary.BigEndian.PutUint32(p[29:], crc(p[12:29]))
	return p
}

func files(t *testing.T, used float64) Files {
	return Files{Dir: t.TempDir(), Free: func(string) (float64, error) { return used, nil }}
}

func TestSaveOpenRemove(t *testing.T) {
	f := files(t, 0.5)
	if err := f.Save("a.jpg", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	h, err := f.Open("a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	h.Close()
	if n, err := f.Bytes(); err != nil || n != 5 {
		t.Fatalf("%d %v", n, err)
	}
	if err := f.Remove("a.jpg"); err != nil {
		t.Fatal(err)
	}
	if err := f.Remove("a.jpg"); err != nil {
		t.Fatalf("removing twice: %v", err)
	}
	if _, err := f.Open("a.jpg"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%v", err)
	}
}

func TestFailedSaveLeavesNothing(t *testing.T) {
	f := files(t, 0)
	// A folder with the final name makes the last step, the rename, fail.
	if err := os.MkdirAll(filepath.Join(f.Dir, "a.jpg", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if f.Save("a.jpg", []byte("hello")) == nil {
		t.Fatal("want an error")
	}
	if left, _ := os.ReadDir(f.Dir); len(left) != 1 {
		t.Fatalf("%d entries left", len(left))
	}
}

func TestNamesStayInTheFolder(t *testing.T) {
	f := files(t, 0)
	for _, n := range []string{"../x", "a/b", "", ".", ".."} {
		if f.Save(n, nil) == nil {
			t.Errorf("saved %q", n)
		}
		if _, err := f.Open(n); err == nil {
			t.Errorf("opened %q", n)
		}
		if f.Remove(n) == nil {
			t.Errorf("removed %q", n)
		}
	}
}

func TestDiskFull(t *testing.T) {
	f := files(t, 0.89)
	if err := f.Save("a.jpg", []byte("x")); err != nil {
		t.Fatal(err)
	}
	f.Free = func(string) (float64, error) { return 0.90, nil }
	if err := f.Save("b.jpg", []byte("x")); !errors.Is(err, ErrDiskFull) {
		t.Fatalf("%v", err)
	}
	if h, err := f.Open("a.jpg"); err != nil {
		t.Fatalf("reading stopped: %v", err)
	} else {
		h.Close()
	}
}

func TestDiskUsed(t *testing.T) {
	u, err := DiskUsed(t.TempDir())
	if err != nil || u <= 0 || u >= 1 {
		t.Fatalf("%v %v", u, err)
	}
}

func crc(b []byte) uint32 { return crc32.ChecksumIEEE(b) }
