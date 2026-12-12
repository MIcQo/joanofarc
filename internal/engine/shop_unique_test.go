package engine

import (
	"testing"

	"joanofarc/internal/resources"
)

// TestShopSkipsUnique: 0x4697C0 / 0x4699F0 leave out a list entry whose item
// type is unique (+0x25B) and listed by 0x472740; plain items and uniques not
// yet handed out stay in stock.
func TestShopSkipsUnique(t *testing.T) {
	h := &unitsHost{items: &resources.ItemCatalogue{Items: []resources.ItemDef{
		{Code: "SWORD"}, {Code: "RELIC", UniqueItem: true}, {Code: "CROWN", UniqueItem: true},
	}}}
	h.noteUnique(2)
	h.noteUnique(1) // not unique: never listed
	for id, want := range map[int]bool{1: false, 2: true, 3: false, 0: false} {
		if got := shopSkipsUnique(h, id); got != want {
			t.Fatalf("id %d: skip %v, want %v", id, got, want)
		}
	}
}
