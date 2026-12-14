package engine

import (
	"testing"
	"time"

	"joanofarc/internal/entities"
	"joanofarc/internal/savecompat"
)

// A load restores the hero's mount link +0x1E2 from the unit section and
// ctl+0xC4 / +0xC5 / +0xC9 from the controller block of section 15 (0x41EA60:
// reset 0x42DE70 -> 0x43C500 before the read, then 0x47DE30 and 0x485930), so
// a hero saved mounted loads mounted with the controller in the mounted
// branch, and a load of an unmounted save clears a live ctl+0xC4.
func TestLoadMountedHero(t *testing.T) {
	t.Parallel()
	fsys, root := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	hero := int32(s.m.State().Main[1])
	hu, ok := s.m.ents.Units.Get(hero)
	if !ok {
		t.Fatal("no main character")
	}
	horse := int32(0)
	s.m.ents.Units.ForEachLive(func(r int32, _ *entities.Unit) {
		if horse == 0 && r != hero {
			horse = r
		}
	})
	putU16(hu.Raw[:], unitOffMount, uint16(horse)) // set_unit_ride_horse's link (0x4FC220)

	live := &playSession{}
	live.setCtlMounted(true)
	live.rideCtl.c5, live.rideCtl.c9 = 1.5*degToRad32*100, 150
	s.ride, s.setRide = live.ctlRideView, live.restoreCtlRide
	out, err := s.SaveBytes(time.Unix(1_700_000_000, 0), "mounted", false)
	if err != nil {
		t.Fatal(err)
	}
	sf, err := savecompat.ParseSAV(out, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if c := sf.Sections[14].FixedRecs[0]; c[0xC4] != 1 {
		t.Fatalf("section 15 +0xC4 = %d", c[0xC4])
	}

	s2 := bringUp(t, fsys, 1)
	loaded := &playSession{}
	s2.ride, s2.setRide = loaded.ctlRideView, loaded.restoreCtlRide
	if _, err := s2.Load(sf); err != nil {
		t.Fatal(err)
	}
	u2, ok := s2.m.ents.Units.Get(int32(s2.m.State().Main[1]))
	if !ok || int32(rdI16(u2.Raw[:], unitOffMount)) != horse {
		t.Fatalf("loaded hero %d mount link lost", s2.m.main)
	}
	if !loaded.ctlMounted || loaded.rideCtl.c5 != live.rideCtl.c5 || loaded.rideCtl.c9 != 150 {
		t.Fatalf("loaded ctl+0xC4 %v c5 %v c9 %v", loaded.ctlMounted, loaded.rideCtl.c5, loaded.rideCtl.c9)
	}

	// A retail save taken on foot: the live MOUNTED byte goes with the reset.
	s3 := bringUp(t, fsys, 1)
	s3.ride, s3.setRide = loaded.ctlRideView, loaded.restoreCtlRide
	if _, err := s3.Load(retailSave(t, root, "Mission1-AutoSave.SAV")); err != nil {
		t.Fatal(err)
	}
	u3, _ := s3.m.ents.Units.Get(int32(s3.m.State().Main[1]))
	if loaded.ctlMounted || u3 == nil || rdI16(u3.Raw[:], unitOffMount) != 0 {
		t.Fatalf("on-foot load: ctl+0xC4 %v", loaded.ctlMounted)
	}
}
