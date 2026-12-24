package colour

import (
	"encoding/json"
	"image"
	_ "image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// TestRealPhotos measures on photos with a known colour. They are not in the
// repo: WARDROBE_LABELLED is a folder with labels.json, a list of
// [file, type, colour, ...], and the photos.
func TestRealPhotos(t *testing.T) {
	dir := os.Getenv("WARDROBE_LABELLED")
	if dir == "" {
		t.Skip("WARDROBE_LABELLED is not set")
	}
	names := map[string]string{"Navy Blue": "navy", "Blue": "blue", "Turquoise Blue": "teal", "Teal": "teal", "Black": "black", "White": "white", "Off White": "white",
		"Grey": "grey", "Charcoal": "grey", "Grey Melange": "grey", "Steel": "grey", "Silver": "grey", "Brown": "brown", "Tan": "brown", "Coffee Brown": "brown",
		"Beige": "beige", "Cream": "beige", "Khaki": "beige", "Red": "red", "Maroon": "burgundy", "Burgundy": "burgundy", "Pink": "pink", "Magenta": "pink",
		"Orange": "orange", "Rust": "orange", "Yellow": "yellow", "Mustard": "yellow", "Olive": "olive", "Green": "green", "Sea Green": "green", "Purple": "purple", "Lavender": "purple"}
	b, err := os.ReadFile(filepath.Join(dir, "labels.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	if err := json.Unmarshal(b, &rows); err != nil {
		t.Fatal(err)
	}
	// Tune on "tune", believe only "check".
	for half, part := range []string{"tune", "check"} {
		n, first, any := 0, 0, 0
		for row, r := range rows {
			if row%2 != half {
				continue
			}
			want, ok := names[r[2]]
			if !ok {
				t.Logf("not counted: %s", r[2])
				continue
			}
			f, err := os.Open(filepath.Join(dir, r[0]))
			if err != nil {
				t.Fatal(err)
			}
			m, _, err := image.Decode(f)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			got := ids(Main(m))
			n++
			hit := len(got) > 0 && got[0] == want
			if hit {
				first++
			} else {
				t.Logf("%s: %s %s is %s: %v", part, r[0], r[1], want, got)
			}
			for _, g := range got {
				if g == want {
					any++
				}
			}
		}
		t.Logf("%s: %d photos: first colour right %d (%d%%), among the colours %d (%d%%)", part, n, first, 100*first/n, any, 100*any/n)
	}
}
