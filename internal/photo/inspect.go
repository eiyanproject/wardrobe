// Package photo turns an uploaded picture into two small, upright JPEGs
// without metadata, and keeps them on disk.
package photo

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/webp"
)

var (
	ErrType          = errors.New("not a JPEG, PNG or WebP picture")
	ErrTooLarge      = errors.New("the file is over 15 MB")
	ErrTooManyPixels = errors.New("the picture has too many pixels to open safely")
	ErrDamaged       = errors.New("the picture is damaged")
)

const (
	maxUpload = 15_000_000
	maxPixels = 40_000_000
	// maxDecoded is what an open picture may take of the app's 128 MB.
	maxDecoded = 80_000_000
)

type format int

const (
	formatJPEG format = iota
	formatPNG
	formatWebP
)

type info struct {
	format      format
	orientation int // 1-8, as EXIF counts
	clear       bool
}

// inspect reads the headers only and refuses a picture that would need too
// much memory. A small file can be a huge picture.
func inspect(b []byte) (info, error) {
	in := info{orientation: 1}
	var w, h int
	var perPixel float64
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		c, err := jpeg.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return in, ErrDamaged
		}
		w, h = c.Width, c.Height
		in.orientation, perPixel = jpegHeader(b)
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		c, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return in, ErrDamaged
		}
		w, h, in.format, in.clear = c.Width, c.Height, formatPNG, true
		perPixel = 4
		if len(b) > 24 && b[24] == 16 {
			perPixel = 8
		}
		if len(b) > 28 && b[28] == 1 { // interlaced: each pass is opened by itself
			perPixel *= 1.5
		}
	case len(b) >= 16 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		c, err := webp.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return in, ErrDamaged
		}
		w, h, in.format, in.clear = c.Width, c.Height, formatWebP, true
		perPixel = 4
		if string(b[12:16]) == "VP8 " {
			perPixel, in.clear = 1.5, false
		}
	default:
		return in, ErrType
	}
	if w <= 0 || h <= 0 {
		return in, ErrDamaged
	}
	if px := float64(w) * float64(h); px > maxPixels || px*perPixel > maxDecoded {
		return in, ErrTooManyPixels
	}
	return in, nil
}

// jpegHeader finds which way up the picture is, and how many bytes a pixel
// takes once open. Colours stored as RGB are copied once more. A progressive
// JPEG keeps every coefficient (4 bytes each) until the end, five times what a
// plain one needs.
func jpegHeader(b []byte) (orientation int, perPixel float64) {
	orientation = 1
	var frame []byte // the parts: id, sampling and table of each
	var progressive, jfif, adobe bool
	var transform byte
scan:
	for i := 2; i+4 <= len(b) && b[i] == 0xFF; {
		m := b[i+1]
		if m == 0xFF { // padding
			i++
			continue
		}
		if m == 0xDA || m == 0xD9 {
			break
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if n < 2 || i+2+n > len(b) {
			break
		}
		seg := b[i+4 : i+2+n]
		switch m {
		case 0xE0:
			jfif = jfif || bytes.HasPrefix(seg, []byte("JFIF\x00"))
		case 0xE1:
			if o := exifOrientation(seg); o != 0 {
				orientation = o
			}
		case 0xEE:
			if len(seg) >= 12 && bytes.HasPrefix(seg, []byte("Adobe")) {
				adobe, transform = true, seg[11]
			}
		case 0xC0, 0xC1, 0xC2:
			if len(seg) < 6 {
				break scan
			}
			frame, progressive = seg[6:], m == 0xC2
		}
		i += 2 + n
	}
	switch {
	case len(frame) == 3:
		perPixel = 1
	case len(frame) == 9:
		rgb := !jfif && (adobe && transform == 0 || frame[0] == 'R' && frame[3] == 'G' && frame[6] == 'B')
		switch {
		case rgb:
			perPixel = 7
		case frame[1] == 0x22 && frame[4] == 0x11 && frame[7] == 0x11: // colour at half size
			perPixel = 1.5
		default:
			perPixel = 3
		}
	default:
		perPixel = 8
	}
	if progressive || frame == nil {
		perPixel *= 5
	}
	return orientation, perPixel
}

// exifOrientation reads tag 0x0112 from an EXIF block, or gives 0.
func exifOrientation(b []byte) int {
	if !bytes.HasPrefix(b, []byte("Exif\x00\x00")) {
		return 0
	}
	b = b[6:]
	if len(b) < 8 {
		return 0
	}
	var o binary.ByteOrder = binary.BigEndian
	if string(b[:2]) == "II" {
		o = binary.LittleEndian
	}
	at := int64(o.Uint32(b[4:]))
	if at+2 > int64(len(b)) {
		return 0
	}
	n := int64(o.Uint16(b[at:]))
	for e := at + 2; n > 0 && e+12 <= int64(len(b)); n, e = n-1, e+12 {
		if o.Uint16(b[e:]) == 0x0112 {
			if v := int(o.Uint16(b[e+8:])); v >= 1 && v <= 8 {
				return v
			}
			return 0
		}
	}
	return 0
}
