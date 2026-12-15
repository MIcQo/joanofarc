package engine

import (
	"encoding/binary"
	"testing"
	"time"

	"joanofarc/internal/savecompat"
)

// TestSaveRecruitFacilityLive: a save on mission 5 writes the Orleans
// RECRUIT facility's barrack_set_recruit_list state into its section 9
// record (i64 F5): list A present with its id and rows, the link +0x91, and
// the pending list rows of the live facility.
func TestSaveRecruitFacilityLive(t *testing.T) {
	t.Parallel()
	_, ps, _ := bootHUD(t, 5)
	sc := ps.mp.script
	f := facilityByRec(t, ps, 3, facClassRecruit)
	if f.listID == 0 || f.link == 0 {
		t.Fatalf("recruit list %d link %d", f.listID, f.link)
	}
	f.pending = append(f.pending, pendingRecruit{Type: 12, Group: 9999, N: 2})
	s, err := newSaveSession(sc, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.SaveBytes(time.Unix(1_700_000_000, 0), "t", true)
	if err != nil {
		t.Fatal(err)
	}
	sf, err := savecompat.ParseSAV(out, savecompat.ParseOptions{UnitKLookup: crewKLookup(sc.utypes)})
	if err != nil {
		t.Fatal(err)
	}
	fac := sf.Sections[8].Facilities.Slots[f.Recno-1].Facility
	if fac.Class != facClassRecruit {
		t.Fatalf("slot %d class %d", f.Recno, fac.Class)
	}
	ex := fac.Extra
	le := binary.LittleEndian
	if int(le.Uint32(ex[0x08:])) != f.listID || le.Uint32(ex[0x00:]) == 0 || len(fac.SubLists[0]) == 0 {
		t.Errorf("list A id %d flag %d rows %d, want %d", le.Uint32(ex[0x08:]), le.Uint32(ex[0x00:]), len(fac.SubLists[0]), f.listID)
	}
	if int(le.Uint16(ex[0x18:])) != f.link {
		t.Errorf("link %d, want %d", le.Uint16(ex[0x18:]), f.link)
	}
	if len(fac.SubLists[2]) != 1 || le.Uint16(fac.SubLists[2][0][0:]) != 12 || le.Uint32(fac.SubLists[2][0][2:]) != 9999 || le.Uint32(fac.SubLists[2][0][6:]) != 2 {
		t.Errorf("pending rows % x", fac.SubLists[2])
	}

	// Loaded path: a section 9 snapshot read back from a save (the shape the
	// exported live snapshot has after a load) is rewritten from live state.
	f.pending = f.pending[:0]
	snap := sf.Sections[8].Facilities
	sc.mirrorRecruitFacilities(snap)
	if got := snap.Slots[f.Recno-1].Facility.SubLists[2]; len(got) != 0 {
		t.Errorf("loaded snapshot keeps stale pending rows % x", got)
	}
}
