package tagger

import "testing"

func TestReadLabel(t *testing.T) {
	for _, c := range []struct{ text, size, material string }{
		{"SIZEM", "M", ""},
		{"SIZE: XL", "XL", ""},
		{"サイズ L", "L", ""},
		{"サ イ ズ L", "L", ""}, // Tesseract puts spaces between Japanese letters
		{"Size 42", "42", ""},
		{"100% COTTON", "", "cotton"},
		{"綿 100%", "", "cotton"},
		{"綿100 %", "", "cotton"},
		{"80% WOOL\n20% POLYESTER", "", "wool 80%, polyester 20%"},
		{"ポリエステル 65% 綿 35%", "", "polyester 65%, cotton 35%"},
		{"表地 毛 70% ナイロン 30%", "", "wool 70%, nylon 30%"},
		{"Made in Japan", "", ""},
		{"MEDIUM IRON", "", ""},
		{"DRY CLEAN ONLY\nWASH AT 30°", "", ""},
		{"SIZE GUIDE", "", ""},
		{"150% COTTON", "", ""},
		{"100% COTTON MADE IN JAPAN SIZE S", "S", "cotton"},
		{"", "", ""},
	} {
		if size, material := readLabel(c.text); size != c.size || material != c.material {
			t.Errorf("%q: size %q, material %q", c.text, size, material)
		}
	}
}
