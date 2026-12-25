package colour

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strconv"
	"testing"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

func hex(t *testing.T, id string) color.RGBA {
	t.Helper()
	c, ok := domain.ColourByID(id)
	if !ok {
		t.Fatal(id)
	}
	n, err := strconv.ParseUint(c.Hex[1:], 16, 32)
	if err != nil {
		t.Fatal(err)
	}
	return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}
}

func square(c color.Color) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, 300, 400))
	draw.Draw(m, m.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	return m
}

func patch(m *image.RGBA, r image.Rectangle, c color.Color) *image.RGBA {
	draw.Draw(m, r, image.NewUniform(c), image.Point{}, draw.Src)
	return m
}

func ids(s []Share) []string {
	out := []string{}
	for _, v := range s {
		out = append(out, v.ID)
	}
	return out
}

func TestPlainSquares(t *testing.T) {
	for _, c := range domain.Colours {
		if got := ids(Main(square(hex(t, c.ID)))); !slices.Equal(got, []string{c.ID}) {
			t.Errorf("%s: %v", c.ID, got)
		}
	}
}

func TestBackgroundIsNotTheGarment(t *testing.T) {
	garment := image.Rect(60, 60, 240, 340)
	for _, ground := range []string{"white", "grey", "beige", "brown"} {
		if got := ids(Main(patch(square(hex(t, ground)), garment, hex(t, "navy")))); !slices.Equal(got, []string{"navy"}) {
			t.Errorf("navy on %s: %v", ground, got)
		}
	}
	if got := ids(Main(patch(square(color.White), garment, color.RGBA{248, 248, 246, 255}))); !slices.Equal(got, []string{"white"}) {
		t.Errorf("white on white: %v", got)
	}
}

func TestStripes(t *testing.T) {
	m := square(color.White)
	for y := 0; y < 400; y += 40 {
		patch(m, image.Rect(0, y, 300, y+20), hex(t, "blue"))
	}
	got := ids(Main(m))
	slices.Sort(got)
	if !slices.Equal(got, []string{"blue", "white"}) {
		t.Errorf("%v", got)
	}
}

func TestDarkPhotos(t *testing.T) {
	for id, fine := range map[string][]string{"red": {"red", "burgundy"}, "blue": {"blue", "navy"}} {
		c := hex(t, id)
		dim := func(v uint8) uint8 { return uint8(float64(v) * 0.6) }
		got := Main(square(color.RGBA{dim(c.R), dim(c.G), dim(c.B), 255}))
		if len(got) != 1 || !slices.Contains(fine, got[0].ID) {
			t.Errorf("dark %s: %v", id, got)
		}
	}
}

func TestShares(t *testing.T) {
	m := square(hex(t, "white"))
	patch(m, image.Rect(30, 30, 270, 370), hex(t, "green"))
	patch(m, image.Rect(30, 30, 270, 150), hex(t, "red"))
	patch(m, image.Rect(100, 200, 120, 220), hex(t, "purple")) // a badge: too small
	got := Main(m)
	if !slices.Equal(ids(got), []string{"green", "red"}) || got[0].Share < got[1].Share || got[0].Share+got[1].Share > 1.001 {
		t.Errorf("%+v", got)
	}
}

func TestOddPictures(t *testing.T) {
	Main(image.NewRGBA(image.Rect(0, 0, 0, 0)))
	if got := ids(Main(image.NewUniform(hex(t, "red")))); len(got) > 1 { // endless bounds
		t.Errorf("%v", got)
	}
	one := image.NewRGBA(image.Rect(5, 5, 6, 6))
	one.Set(5, 5, hex(t, "red"))
	if got := ids(Main(one)); !slices.Equal(got, []string{"red"}) {
		t.Errorf("%v", got)
	}
}

func TestShineIsNotGrey(t *testing.T) {
	m := square(color.White)
	patch(m, image.Rect(60, 60, 240, 340), color.RGBA{0x8E, 0x91, 0x96, 255}) // more shine than shoe
	patch(m, image.Rect(60, 60, 240, 190), hex(t, "black"))
	if got := ids(Main(m)); !slices.Equal(got, []string{"black", "grey"}) {
		t.Errorf("%v", got)
	}
}
