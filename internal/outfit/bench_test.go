package outfit

import "testing"

func BenchmarkSuggest500(b *testing.B) {
	items := wardrobe(500)
	for b.Loop() {
		Suggest(items, nil, ask("everyday", "smart"))
	}
	if ms := float64(b.Elapsed().Milliseconds()) / float64(b.N); ms > 50 {
		b.Errorf("%.0f ms, want under 50", ms)
	}
}
