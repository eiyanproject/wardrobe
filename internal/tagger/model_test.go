package tagger

import (
	"math"
	"testing"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

func TestEveryTypeAndPatternHasAVector(t *testing.T) {
	p, err := loadPrompts()
	if err != nil {
		t.Fatal(err)
	}
	check := func(what string, have map[string][]float32, id string) {
		v := have[id]
		var sum float64
		for _, x := range v {
			sum += float64(x) * float64(x)
		}
		if len(v) != 768 || math.Abs(math.Sqrt(sum)-1) > 0.01 {
			t.Errorf("%s %s: %d numbers, length %.3f", what, id, len(v), math.Sqrt(sum))
		}
	}
	for _, x := range domain.Types {
		check("type", p.Types, x.ID)
	}
	for _, x := range domain.Patterns {
		check("pattern", p.Patterns, x)
	}
	if len(p.Types) != len(domain.Types) || len(p.Patterns) != len(domain.Patterns) {
		t.Errorf("%d types, %d patterns", len(p.Types), len(p.Patterns))
	}
}

func TestRank(t *testing.T) {
	have := map[string][]float32{"a": {1, 0, 0}, "b": {0, 1, 0}, "c": {0, 0, 1}, "d": {-1, 0, 0}}
	got := rank([]float32{10, 9, 1}, have, 3) // any length: only the direction counts
	if len(got) != 3 || got[0].ID != "a" || got[1].ID != "b" || got[2].ID != "c" {
		t.Fatalf("%+v", got)
	}
	if got[0].Confidence <= got[1].Confidence || got[0].Confidence > 1 {
		t.Errorf("%+v", got)
	}
}
