package tagger

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"slices"

	ort "github.com/yalue/onnxruntime_go"
	"golang.org/x/image/draw"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

// prompts.json is made by tools/prompts from descriptions of every type and
// pattern. Each vector has length 1.
//
//go:embed prompts.json
var promptsJSON []byte

type prompts struct {
	Types    map[string][]float32 `json:"types"`
	Patterns map[string][]float32 `json:"patterns"`
}

func loadPrompts() (prompts, error) {
	var p prompts
	return p, json.Unmarshal(promptsJSON, &p)
}

// Model is fashionSigLIP's image half: it turns a photo into numbers that are
// close to those of a fitting description.
type Model struct {
	session *ort.DynamicAdvancedSession
	prompts prompts
}

const side = 224 // what the model looks at; the photo is stretched to it

func OpenModel(library, file string) (*Model, error) {
	p, err := loadPrompts()
	if err != nil {
		return nil, err
	}
	ort.SetSharedLibraryPath(library)
	if err := ort.InitializeEnvironment(); err != nil {
		return nil, err
	}
	in, out, err := ort.GetInputOutputInfo(file)
	if err != nil {
		return nil, err
	}
	name := ""
	for _, o := range out {
		if o.Name == "image_embeds" || o.Name == "pooler_output" {
			name = o.Name
		}
	}
	if len(in) != 1 || name == "" {
		return nil, fmt.Errorf("%s is not the expected model", file)
	}
	o, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer func() { _ = o.Destroy() }()
	if err := o.SetIntraOpNumThreads(2); err != nil {
		return nil, err
	}
	s, err := ort.NewDynamicAdvancedSession(file, []string{in[0].Name}, []string{name}, o)
	if err != nil {
		return nil, err
	}
	return &Model{s, p}, nil
}

func (m *Model) Look(photo []byte) (domain.Tags, error) {
	src, err := jpeg.Decode(bytes.NewReader(photo))
	if err != nil {
		return domain.Tags{}, fmt.Errorf("%w: %v", ErrPhoto, err)
	}
	small := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.CatmullRom.Scale(small, small.Bounds(), src, src.Bounds(), draw.Src, nil)
	x := make([]float32, 3*side*side)
	for i := range side * side {
		for c := range 3 {
			x[c*side*side+i] = float32(small.Pix[i*4+c])/127.5 - 1
		}
	}
	in, err := ort.NewTensor(ort.NewShape(1, 3, side, side), x)
	if err != nil {
		return domain.Tags{}, err
	}
	defer func() { _ = in.Destroy() }()
	outs := []ort.Value{nil}
	if err := m.session.Run([]ort.Value{in}, outs); err != nil {
		return domain.Tags{}, err
	}
	defer func() { _ = outs[0].Destroy() }()
	t, ok := outs[0].(*ort.Tensor[float32])
	if !ok {
		return domain.Tags{}, fmt.Errorf("the model answered with %T", outs[0])
	}
	return domain.Tags{
		Types:   rank(t.GetData(), m.prompts.Types, 3),
		Pattern: rank(t.GetData(), m.prompts.Patterns, 1)[0],
	}, nil
}

// sharpness turns small differences in direction into shares. With this value
// the confidence threshold was measured; change both or neither.
const sharpness = 100

// rank gives the best descriptions for v; the confidences of all add up to 1.
func rank(v []float32, have map[string][]float32, most int) []domain.Guess {
	var length float64
	for _, x := range v {
		length += float64(x) * float64(x)
	}
	length = math.Sqrt(length)
	out := []domain.Guess{}
	best := math.Inf(-1)
	for id, d := range have {
		var dot float64
		for i := range min(len(d), len(v)) {
			dot += float64(d[i]) * float64(v[i])
		}
		c := dot / length * sharpness
		best = max(best, c)
		out = append(out, domain.Guess{ID: id, Confidence: c})
	}
	total := 0.0
	for i := range out {
		out[i].Confidence = math.Exp(out[i].Confidence - best)
		total += out[i].Confidence
	}
	for i := range out {
		out[i].Confidence /= total
	}
	slices.SortFunc(out, func(a, b domain.Guess) int {
		if a.Confidence > b.Confidence || a.Confidence == b.Confidence && a.ID < b.ID {
			return -1
		}
		return 1
	})
	return out[:min(most, len(out))]
}
