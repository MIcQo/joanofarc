package savecompat

import (
	"bytes"
	"testing"
)

// TestNewFacilityRecruit: a fresh RECRUIT (class 3) is the constructor state
// of 0x468300 / 0x468410: tail zero apart from the two flags +0x97 = +0x98 = 1
// and the present, empty pending list at +0x89 (tail +0x10). In the section
// the 0x20 record is followed by that list alone (long 0, no records).
func TestNewFacilityRecruit(t *testing.T) {
	f, err := NewFacility(FacilitySpec{Class: 3, Recno: 1, Name: "OrleanBarrackRecruit", X: 5090.72, Y: 4538.09, Width: 128, Length: 128, Place: 4})
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 0x20)
	want[0x10], want[0x1E], want[0x1F] = 1, 1, 1
	if f.WriterKind != FacilityWriterExtra20 || !bytes.Equal(f.Extra, want) {
		t.Fatalf("recruit tail % x", f.Extra)
	}
	b, err := MarshalFacilitySection(&FacilityArraySnapshot{Slots: []FacilitySlotSnapshot{{Live: true, Facility: f}}})
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseFacilitySection(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	g := back.Slots[0].Facility
	if g.Class != 3 || !bytes.Equal(g.Extra, want) || len(g.SubLists) != 3 || g.SubLists[0] != nil || g.SubLists[1] != nil || g.SubLists[2] == nil || len(g.SubLists[2]) != 0 {
		t.Fatalf("round trip: class %d extra % x lists %#v", g.Class, g.Extra, g.SubLists)
	}
	if _, err := NewFacility(FacilitySpec{Class: 16}); err == nil {
		t.Error("WORKSHOP (16) has no fresh template yet")
	}
}
