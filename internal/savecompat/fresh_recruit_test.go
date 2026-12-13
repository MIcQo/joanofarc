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
}

// TestNewFacilityWorkshop: a fresh WORKSHOP (class 16) per i63 Q3.1: pay mode,
// +0x7D = 12, rows upserted by type (max 4, type 0 refused), build ms
// movsx16(ftol(F*1000)), list id, current row 0xFFFF, fund, billboard flag;
// the attached-worker count +0xF0 stays 0. It round-trips through section 9.
func TestNewFacilityWorkshop(t *testing.T) {
	ws := WorkshopSpec{PayMode: 1, Fund: 3000, ListID: 7, Rows: []WorkshopRowSpec{
		{Type: 40, Gold: 500, N: 0, F: 2},
		{Type: 41, Gold: 600, N: 2, F: 40}, // 40000 ms -> int16 -25536
		{Type: 0, Gold: 1, N: 1, F: 1},     // refused
		{Type: 40, Gold: 501, N: 1, F: 3},  // upsert
		{Type: 42, Gold: 1, N: 0, F: 1},
		{Type: 43, Gold: 1, N: 0, F: 1},
		{Type: 44, Gold: 1, N: 0, F: 1}, // fifth: refused
	}}
	f, err := NewFacility(FacilitySpec{Class: 16, Recno: 2, Name: "W", Workshop: ws})
	if err != nil {
		t.Fatal(err)
	}
	e := f.Extra
	if f.WriterKind != FacilityWriterExtra2E9B || len(e) != 0x2E9B {
		t.Fatalf("writer %v len %#x", f.WriterKind, len(e))
	}
	i16 := func(off int) int { return int(le16at(e, off)) }
	i32 := func(off int) int { return int(int32(le32(e, off))) }
	if i32(0) != 1 || i32(4) != 12 || i16(0x29) != 4 || i32(0x73) != 7 || i16(0x2E8B) != -1 || i32(0x2E91) != 3000 || e[0x2E97] == 0 {
		t.Fatalf("header: mode %d slots %d rows %d list %d cur %d fund %d", i32(0), i32(4), i16(0x29), i32(0x73), i16(0x2E8B), i32(0x2E91))
	}
	wantType := [4]int{40, 41, 42, 43}
	wantGold := [4]int{501, 600, 1, 1}
	wantN := [4]int{1, 2, 0, 0}
	wantMs := [4]int{3000, -25536, 1000, 1000}
	for i := 0; i < 4; i++ {
		if i16(0x2B+2*i) != wantType[i] || i16(0x33+2*i) != wantGold[i] || i16(0x3B+2*i) != wantN[i] || i32(0x43+4*i) != wantMs[i] {
			t.Fatalf("row %d: type %d gold %d n %d ms %d", i, i16(0x2B+2*i), i16(0x33+2*i), i16(0x3B+2*i), i32(0x43+4*i))
		}
	}
	if i16(0x77) != 0 || i16(0x99) != 0 {
		t.Fatal("workers / queue must start empty")
	}
	b, err := MarshalFacilitySection(&FacilityArraySnapshot{Slots: []FacilitySlotSnapshot{{Live: true, Facility: f}}})
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseFacilitySection(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if g := back.Slots[0].Facility; g.Class != 16 || !bytes.Equal(g.Extra, e) {
		t.Fatal("workshop round trip")
	}
	// An unknown list leaves the rows and list id 0.
	f, _ = NewFacility(FacilitySpec{Class: 16, Workshop: WorkshopSpec{Rows: ws.Rows}})
	if le16at(f.Extra, 0x29) != 0 || le32(f.Extra, 0x73) != 0 {
		t.Fatal("rows without a list id")
	}
}
