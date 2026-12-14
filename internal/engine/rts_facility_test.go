package engine

import (
	"testing"

	"joanofarc/internal/input"
	"joanofarc/internal/ui"
)

// TestRTSFacilityKind10Live: on mission 5 a right click whose ground point
// lies in the Orleans RECRUIT facility's owner place box classifies as kind
// 10 (0x44AC60) and the click opens the barrack screen (0x440B30 case 10):
// with no squad unit selected the hero is tested on nation and +0x97 only and
// the screen gets no leader; a selected squad leader must be within 512 of
// the place point; set_can_recruit_flag 0 refuses.
func TestRTSFacilityKind10Live(t *testing.T) {
	t.Parallel()
	_, ps, _ := bootHUD(t, 5)
	sc := ps.mp.script
	f := facilityByRec(t, ps, 3, facClassRecruit)
	if f.link == 0 {
		t.Skip("facility 3 has no recruit link")
	}
	p, ok := sc.ents.Places.Get(int32(f.Place))
	if !ok {
		t.Skip("no owner place")
	}
	hero, _ := sc.ents.Units.Get(ps.recno)
	if int(hero.NationID) != rdI32(p.Raw[:], 0x26) {
		t.Skip("hero is not of the place's nation")
	}
	o := ps.mp.stage.Origin
	b := func(i int) float32 { return rdF32(p.Raw[:], placeOffBox+4*i) }
	inside := [3]float32{(b(0)+b(3))/2 - o[0], (b(1)+b(4))/2 - o[1], (b(2) + b(5)) / 2}
	if rec, v := ps.RTSFacility(inside, nil); v != input.FacilityOpen || rec != int32(f.Recno) {
		t.Fatalf("hero branch: rec %d verdict %d", rec, v)
	}
	if !ps.IssueOrder(input.OrderRequest{Kind: input.RTSKindFacility, Target: int32(f.Recno)}) ||
		sc.fac.open == nil || sc.fac.open.Barrack != f.Recno || sc.fac.open.Leader != 0 {
		t.Fatalf("click opens the barrack with no leader: %+v", sc.fac.open)
	}
	sc.fac.open = nil
	if _, v := ps.RTSFacility([3]float32{-1e6, -1e6, 0}, nil); v != input.FacilityNone {
		t.Fatal("a point outside every place box is no facility")
	}

	// A selected squad leader within 512 of the place point (+0x2A).
	if info, _ := ps.RTSUnit(ps.recno); !info.Leader || info.Level <= 3 {
		t.Logf("hero is no squad leader of level > 3 (leader %v level %d): squad branch not run", info.Leader, info.Level)
	} else {
		pp := [3]float32{rdF32(p.Raw[:], placeOffPos), rdF32(p.Raw[:], placeOffPos+4), rdF32(p.Raw[:], placeOffPos+8)}
		placeHeroAt(ps, pp, 0)
		sel := []int32{ps.recno}
		if !ps.IssueOrder(input.OrderRequest{Kind: input.RTSKindFacility, Target: int32(f.Recno), Units: sel}) ||
			sc.fac.open == nil || sc.fac.open.Leader != ps.recno {
			t.Fatalf("leader within reach: %+v", sc.fac.open)
		}
		sc.fac.open = nil
		placeHeroAt(ps, [3]float32{pp[0] + 600, pp[1], pp[2]}, 0)
		if ps.IssueOrder(input.OrderRequest{Kind: input.RTSKindFacility, Target: int32(f.Recno), Units: sel}) {
			t.Fatal("a leader beyond 512 opens nothing")
		}
	}

	// +0x79 == 0 (no barrack_set_recruit_list ran) refuses even with a live
	// link: 0x440B30 case 10 tests the list object itself.
	fs := sc.State().Facilities[f.Recno]
	if !fs.RecruitList {
		t.Fatal("the mission's barrack_set_recruit_list set +0x79")
	}
	fs.RecruitList = false
	sc.State().Facilities[f.Recno] = fs
	if _, v := ps.RTSFacility(inside, nil); v != input.FacilityNone || f.link == 0 {
		t.Fatalf("+0x79 == 0 refuses: verdict %d link %d", v, f.link)
	}
	fs.RecruitList = true
	sc.State().Facilities[f.Recno] = fs

	if sc.State().Misc.CanRecruit == nil {
		sc.State().Misc.CanRecruit = map[int]int{}
	}
	sc.State().Misc.CanRecruit[f.Recno] = 0
	if _, v := ps.RTSFacility(inside, nil); v != input.FacilityNone {
		t.Fatal("can-recruit 0 refuses")
	}
}

// 0x5121C0: "RTS" + 0x453DA0 + "007" / "006" for rankings 4 and 5 only.
func TestHoldVoice(t *testing.T) {
	b := make([]byte, 0x400)
	wrI32(b, 0x104, 4)
	if c, ok := holdVoice(b, "lahire", holdVoiceHold); !ok || c != "RTS_LAHIRE_006" {
		t.Fatalf("ranking 4: %q %v", c, ok)
	}
	if c, _ := holdVoice(b, "ARTHUR_DE_RICHEMONT", holdVoiceResume); c != "RTS_RICHEMONT_007" {
		t.Fatalf("resume: %q", c)
	}
	if _, ok := holdVoice(b, "FRENCH_ARCHER", holdVoiceHold); ok {
		t.Fatal("no voice name: nothing")
	}
	wrI32(b, 0x104, 3)
	if _, ok := holdVoice(b, "LAHIRE", holdVoiceHold); ok {
		t.Fatal("ranking 3 is silent")
	}
}

// 0x639B40's hero lookup and 0x4E4B20's territory lookup on a live mission.
func TestPortraitArmourAndTerritoryLive(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 5)
	sc := ps.mp.script
	if rec := sc.highestUnitOfType("JOAN_OF_ARC"); rec == 0 {
		t.Fatal("Joan's unit not found by type")
	}
	if _, found := sc.heroArmour("NO_SUCH_TYPE"); found {
		t.Fatal("an unknown type finds no hero")
	}
	if code, found := sc.heroArmour("JOAN_OF_ARC"); !found || code == "" {
		t.Fatalf("Joan's armour item code %q found %v", code, found)
	}
	defs := territoryOrderOf(ps.mp.world.Territories)
	if len(defs) == 0 {
		t.Skip("no territories")
	}
	d := defs[len(defs)-1]
	pic, ok := h.territoryPic(d.Name)
	want := d.ScrName
	if len(want) > 8 {
		want = want[:8]
	}
	if !ok || pic != want {
		t.Fatalf("territory %q: pic %q ok %v, want %q", d.Name, pic, ok, want)
	}
	if _, ok := h.territoryPic("no such place"); ok {
		t.Fatal("unknown territory")
	}
}

// The ground cursor over the facility is BARR01 (+0x495 = 0xF).
func TestRTSFacilityCursorLive(t *testing.T) {
	t.Parallel()
	_, ps, _ := bootHUD(t, 5)
	sc := ps.mp.script
	f := facilityByRec(t, ps, 3, facClassRecruit)
	p, ok := sc.ents.Places.Get(int32(f.Place))
	hero, _ := sc.ents.Units.Get(ps.recno)
	if !ok || f.link == 0 || int(hero.NationID) != rdI32(p.Raw[:], 0x26) {
		t.Skip("no linked facility of the hero's nation")
	}
	if info, _ := ps.RTSUnit(ps.recno); info.Leader {
		// The selected leader must stand within 512 of the place point.
		placeHeroAt(ps, [3]float32{rdF32(p.Raw[:], placeOffPos), rdF32(p.Raw[:], placeOffPos+4), rdF32(p.Raw[:], placeOffPos+8)}, 0)
		ps.rts.Selected[ps.recno] = true
	}
	o := ps.mp.stage.Origin
	b := func(i int) float32 { return rdF32(p.Raw[:], placeOffBox+4*i) }
	inside := [3]float32{(b(0)+b(3))/2 - o[0], (b(1)+b(4))/2 - o[1], (b(2) + b(5)) / 2}
	if c := ps.rtsGroundCursor(inside); c != ui.OrderBarracks {
		t.Fatalf("cursor %d", c)
	}
	if c := ps.rtsGroundCursor([3]float32{-1e6, -1e6, 0}); c != ui.OrderMove {
		t.Fatalf("away: cursor %d", c)
	}
}
