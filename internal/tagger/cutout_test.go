package tagger

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"io"
	"net/http"
	"testing"
)

// mask is unsure (0.05) everywhere and sure inside r, which is in shares of the side.
func mask(x0, y0, x1, y1 float64) []float32 {
	m := make([]float32, cutSide*cutSide)
	for i := range m {
		m[i] = 0.05
		x, y := float64(i%cutSide)/cutSide, float64(i/cutSide)/cutSide
		if x >= x0 && x < x1 && y >= y0 && y < y1 {
			m[i] = 1
		}
	}
	return m
}

func TestCutKeepsOnlyTheGarment(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 1000, 1500))
	red, blue := color.NRGBA{200, 0, 0, 255}, color.NRGBA{0, 0, 200, 255}
	draw.Draw(src, src.Bounds(), image.NewUniform(red), image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(500, 0, 1000, 1500), image.NewUniform(blue), image.Point{}, draw.Src)
	got := cut(src, mask(0.4, 0.2, 0.6, 0.8))
	if got == nil {
		t.Fatal("nothing")
	}
	b := got.Bounds()
	// 200x900 of the photo, with a little around it, at most 800 px
	if b.Dy() > cutLongest || b.Dy() < cutLongest-1 || b.Dx() < 170 || b.Dx() > 230 {
		t.Errorf("%v", b)
	}
	if a := got.NRGBAAt(b.Dx()/2, b.Dy()/2).A; a != 255 {
		t.Errorf("the garment is see-through: %d", a)
	}
	if c := got.NRGBAAt(0, 0); c.A != 0 {
		t.Errorf("the background is left: %v", c)
	}
	if l, r := got.NRGBAAt(b.Dx()/4, 400), got.NRGBAAt(b.Dx()*3/4, 400); l != red || r != blue {
		t.Errorf("not that part of the photo: %v %v", l, r)
	}
}

func TestCutIsNotMadeLarger(t *testing.T) {
	if b := cut(image.NewRGBA(image.Rect(0, 0, 300, 300)), mask(0.25, 0.25, 0.75, 0.75)).Bounds(); b.Dx() > 170 {
		t.Errorf("%v", b)
	}
}

func TestCutThatCannotBeRight(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 400, 400))
	for name, m := range map[string][]float32{
		"under 5%":          mask(0.4, 0.4, 0.6, 0.6),
		"over 95%":          mask(0, 0, 1, 0.98),
		"the same all over": make([]float32, cutSide*cutSide),
	} {
		if got := cut(src, m); got != nil {
			t.Errorf("%s: %v", name, got.Bounds())
		}
	}
}

func TestSmallEnough(t *testing.T) {
	var tried []int
	encode := func(size map[int]int) func(int) ([]byte, error) {
		return func(q int) ([]byte, error) { tried = append(tried, q); return make([]byte, size[q]), nil }
	}
	b, err := smallEnough(encode(map[int]int{80: 200_000, 60: 160_000, 40: 90_000}))
	if err != nil || len(b) != 90_000 || len(tried) != 3 {
		t.Errorf("%d %v %v", len(b), err, tried)
	}
	if _, err := smallEnough(encode(map[int]int{80: 200_000, 60: 200_000, 40: 200_000, 20: 200_000})); err == nil {
		t.Error("kept one over the limit")
	}
}

func TestServerCutout(t *testing.T) {
	w := worker(t)
	running := false
	s := serve(t, w, nil, func(b []byte) ([]byte, error) {
		running = w.Running()
		switch string(b) {
		case "bad":
			return nil, ErrPhoto
		case "crash":
			return nil, errors.New("killed")
		case "sky":
			return nil, nil
		}
		return []byte("RIFFwebp"), nil
	})
	if code, _ := post(t, s.URL+"/tag?kind=garment", "photo"); code != 200 {
		t.Fatal(code)
	}
	for body, want := range map[string]int{"photo": 200, "sky": 204, "bad": 422, "crash": 500, "": 422, string(make([]byte, 1_000_001)): 413} {
		res, err := http.Post(s.URL+"/cutout", "image/jpeg", bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != want || want == 200 && string(got) != "RIFFwebp" {
			t.Errorf("%.10q: %d %.40q, want %d", body, res.StatusCode, got, want)
		}
	}
	if running {
		t.Error("both models were in memory")
	}
}
