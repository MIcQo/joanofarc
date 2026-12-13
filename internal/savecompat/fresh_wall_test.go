package savecompat

import "testing"

// TestFreshWallItem: a fresh WALL (class 4) record carries category 4, the
// ITEMTYPE index and the starting level in the base, and the i64 F1 tail
// (HP, max HP, type +0x67 copy, everything else 0); it round-trips through
// section 10.
func TestFreshWallItem(t *testing.T) {
	if !ObjectItemClassKnown(ItemClassWall) {
		t.Fatal("wall class not synthesizable")
	}
	it, err := NewObjectItem(ObjectItemSpec{Recno: 3, Type: 77, Class: ItemClassWall, Name: "w",
		ModelPath: "m.smo", HP: 500, ItemTypeIdx: 4, ModelLevel: 2, Margin0: 250})
	if err != nil {
		t.Fatal(err)
	}
	if le16at(it.Raw[:], 0x4A) != 4 || le16at(it.Raw[:], 0x4C) != 4 || le16at(it.Raw[:], 0x4E) != 2 {
		t.Fatalf("base % x", it.Raw[0x48:0x50])
	}
	if len(it.Extra) != 0x2D || le32(it.Extra, 4) != 500 || le32(it.Extra, 8) != 500 || le32(it.Extra, 0xC) != 250 {
		t.Fatalf("tail % x", it.Extra)
	}
	for _, off := range []int{0, 0x10, 0x14, 0x18, 0x1C, 0x25, 0x29} {
		if le32(it.Extra, off) != 0 {
			t.Errorf("tail +%#x = %d, want 0", off, le32(it.Extra, off))
		}
	}
	raw, err := MarshalItemSection(&ItemArraySnapshot{Slots: []ItemSlotSnapshot{{Live: true, Item: it}}})
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseItemSection(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if hp, ok := back.Slots[0].Item.WallHP(); !ok || hp != 500 {
		t.Errorf("wall HP %d %v", hp, ok)
	}
}
