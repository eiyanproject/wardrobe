package domain

// Guess is something a photo seems to show, and how sure that is, 0 to 1.
type Guess struct {
	ID         string  `json:"id"`
	Confidence float64 `json:"confidence"`
}

// Tags is what the tagger reads from one photo: Types and Pattern from a
// garment, the rest from its label. Types holds the best three.
type Tags struct {
	Types    []Guess `json:"types,omitempty"`
	Pattern  Guess   `json:"pattern"`
	Text     string  `json:"text,omitempty"`
	Size     string  `json:"size,omitempty"`
	Material string  `json:"material,omitempty"`
}
