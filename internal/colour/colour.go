// Package colour names the main colours of a photo by counting pixels.
package colour

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

// Share is a colour from domain.Colours and how much of the garment has it.
type Share struct {
	ID    string  `json:"id"`
	Share float64 `json:"share"`
}

const (
	grid     = 120  // points looked at, across and down
	edge     = 0.04 // this much on each side is the border
	middle   = 0.60 // the garment is looked for here
	same     = 10.0 // colours closer than this look alike
	fills    = 0.15 // a colour with this share of the border is background
	leastFit = 0.10 // if less of the middle is left, there was no background
	leastOf  = 0.15 // smaller colours are details
	most     = 3
)

// Main finds at most three colours of the garment in the middle of the photo,
// the largest first. A garment the colour of its background is still found:
// then nothing is taken for background.
func Main(img image.Image) []Share {
	b := img.Bounds()
	if b.Empty() {
		return nil
	}
	var border, garment []lab
	for y := range grid {
		for x := range grid {
			fx, fy := (float64(x)+0.5)/grid, (float64(y)+0.5)/grid
			at := func() lab {
				return toLab(img.At(b.Min.X+int(fx*float64(b.Dx())), b.Min.Y+int(fy*float64(b.Dy()))))
			}
			out := max(math.Abs(fx-0.5), math.Abs(fy-0.5))
			if out > 0.5-edge {
				border = append(border, at())
			} else if out < middle/2 {
				garment = append(garment, at())
			}
		}
	}
	ground := background(border)
	left := slices.DeleteFunc(slices.Clone(garment), func(c lab) bool {
		return slices.ContainsFunc(ground, func(g lab) bool { return c.far(g) < same })
	})
	if float64(len(left)) < leastFit*float64(len(garment)) {
		left = garment
	}

	count, total := map[string]float64{}, 0.0
	for _, c := range left {
		count[name(c)]++
	}
	// Shine and shadow turn part of any garment grey, so grey counts half.
	count["grey"] /= 2
	for _, n := range count {
		total += n
	}
	out := []Share{}
	for id, n := range count {
		if s := n / total; s >= leastOf {
			out = append(out, Share{id, s})
		}
	}
	slices.SortFunc(out, func(a, b Share) int {
		if a.Share != b.Share {
			if a.Share > b.Share {
				return -1
			}
			return 1
		}
		if a.ID < b.ID {
			return -1
		}
		return 1
	})
	return out[:min(len(out), most)]
}

// background groups the border into colours that look alike, and returns those
// that fill much of it.
func background(border []lab) []lab {
	type group struct {
		sum lab
		n   float64
	}
	var groups []group
	mean := func(g group) lab { return lab{g.sum.l / g.n, g.sum.a / g.n, g.sum.b / g.n} }
	for _, c := range border {
		i := slices.IndexFunc(groups, func(g group) bool { return c.far(mean(g)) < same })
		if i < 0 {
			groups = append(groups, group{})
			i = len(groups) - 1
		}
		g := &groups[i]
		g.sum = lab{g.sum.l + c.l, g.sum.a + c.a, g.sum.b + c.b}
		g.n++
	}
	var out []lab
	for _, g := range groups {
		if g.n >= fills*float64(len(border)) {
			out = append(out, mean(g))
		}
	}
	return out
}

// lab is a colour in CIELAB, where distance is close to how different two
// colours look.
type lab struct{ l, a, b float64 }

func (c lab) far(d lab) float64 {
	return math.Sqrt((c.l-d.l)*(c.l-d.l) + (c.a-d.a)*(c.a-d.a) + (c.b-d.b)*(c.b-d.b))
}

func toLab(c color.Color) lab {
	r, g, b, _ := c.RGBA()
	line := func(v uint32) float64 {
		x := float64(v) / 65535
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	f := func(t float64) float64 {
		if t > 216.0/24389 {
			return math.Cbrt(t)
		}
		return (24389.0/27*t + 16) / 116
	}
	x, y, z := line(r), line(g), line(b)
	fx := f((0.4124*x + 0.3576*y + 0.1805*z) / 0.9505)
	fy := f(0.2126*x + 0.7152*y + 0.0722*z)
	fz := f((0.0193*x + 0.1192*y + 0.9505*z) / 1.089)
	return lab{116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)}
}

type named struct {
	id string
	lab
}

// shades are other common looks of a colour: washed, pale or in poor light.
// The colour itself, from domain.Colours, is always one of its looks.
var shades = map[string][]uint32{
	"black":    {0x0A0A0A, 0x2B2A2C},
	"white":    {0xF0EFEB},
	"grey":     {0xBFC1C4, 0x5A5C60},
	"navy":     {0x2A3550, 0x141C33},
	"beige":    {0xC8B08A, 0xEADFC8},
	"brown":    {0x8A6242, 0x4A3226},
	"red":      {0xA02028},
	"burgundy": {0x4E1A28},
	"pink":     {0xD9507F, 0xF5CBD5},
	"orange":   {0xC4602A},
	"yellow":   {0xF3E28A, 0xC9A227},
	"olive":    {0x4A4D2C, 0x8A8A55},
	"green":    {0x7DB88A, 0x1F4D34, 0x6CB33F},
	"teal":     {0x5FB8B8},
	"blue":     {0x8FB4DC, 0x5B7896, 0x34506F, 0x7E9DBB, 0x2B3A94}, // sky, denim, royal
	"purple":   {0xB39CD0, 0x4A2F63, 0x7D3C78},
}

var known = func() []named {
	out := []named{}
	add := func(id string, n uint32) {
		out = append(out, named{id, toLab(color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255})})
	}
	for _, c := range domain.Colours {
		n, err := strconv.ParseUint(c.Hex[1:], 16, 32)
		if err != nil {
			panic(err)
		}
		add(c.ID, uint32(n))
		for _, s := range shades[c.ID] {
			add(c.ID, s)
		}
	}
	return out
}()

func name(c lab) string {
	return slices.MinFunc(known, func(a, b named) int {
		if a.far(c) < b.far(c) {
			return -1
		}
		return 1
	}).id
}
