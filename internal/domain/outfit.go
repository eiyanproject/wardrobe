package domain

import (
	"slices"
	"strconv"
	"strings"
)

// Piece is an item in an outfit. X and Y are its centre as a share of the
// canvas (0 to 1). What is nil has the usual value of the slot.
type Piece struct {
	ItemID int64    `json:"item_id"`
	Slot   string   `json:"slot"`
	X      *float64 `json:"x"`
	Y      *float64 `json:"y"`
	Scale  *float64 `json:"scale"`
	Layer  *int     `json:"layer"`
	Item   *Item    `json:"item,omitempty"`
}

type Outfit struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Source   string  `json:"source"` // suggested or picked
	Saved    bool    `json:"saved"`
	Pieces   []Piece `json:"pieces"`
	LastWorn string  `json:"last_worn"` // YYYY-MM-DD, or "" for never
}

var Sources = []string{"suggested", "picked"}

// SortPieces puts pieces in the order of Slots.
func SortPieces(ps []Piece) {
	slices.SortFunc(ps, func(a, b Piece) int { return slices.Index(Slots, a.Slot) - slices.Index(Slots, b.Slot) })
}

// PieceKey is the same for the same pieces, whatever their order: "3,14,15".
func PieceKey(ps []Piece) string {
	ids := make([]int64, len(ps))
	for n, p := range ps {
		ids[n] = p.ItemID
	}
	return Key(ids)
}

func Key(ids []int64) string {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	var b strings.Builder
	for n, id := range ids {
		if n > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(id, 10))
	}
	return b.String()
}
