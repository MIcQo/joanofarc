package engine

import (
	"testing"
	"time"

	"joanofarc/internal/savecompat"
)

// i63 Q3.6: a load keeps the saved section 19 list and appends the .stg
// triggers of the nodes streamed in around the loaded hero (0x41EA60 ->
// 0x547630 -> 0x450EA0), with no dedupe: each load and save cycle grows the
// list by the streamed set again.
func TestLoadRestreamAppendsTriggers(t *testing.T) {
	fsys, root := saveTestFS(t)
	sf := retailSave(t, root, "Mission1-AutoSave.SAV")
	saved := sf.Sections[18].Triggers.Recs

	s := bringUp(t, fsys, 1)
	if _, err := s.Load(sf); err != nil {
		t.Fatal(err)
	}
	stream := s.restreamTriggers()
	if len(stream) == 0 {
		t.Fatal("no streamed node triggers around the loaded hero")
	}
	got := s.triggers()
	if len(got) != len(saved)+len(stream) {
		t.Fatalf("%d triggers after the load, want saved %d + streamed %d", len(got), len(saved), len(stream))
	}
	for i := range saved {
		if got[i] != saved[i] {
			t.Fatalf("saved trigger %d changed by the load", i)
		}
	}
	for i := range stream {
		if got[len(saved)+i] != stream[i] {
			t.Fatalf("streamed trigger %d not appended in order", i)
		}
	}
	// The 0x100 re-posts find their target among the loaded items.
	anim := 0
	for _, tr := range stream {
		if tr.Type == savecompat.TriggerPlayAnim {
			anim++
			if tr.ID == 0 {
				t.Error("animation trigger without a modify slot")
			}
		}
	}
	if anim == 0 {
		t.Error("M1 streams the two tent animation triggers")
	}

	// Save and load again: no dedupe, the streamed set is appended once more.
	out, err := s.SaveBytes(time.Unix(1_700_000_000, 0), "restream", true)
	if err != nil {
		t.Fatal(err)
	}
	sf2, err := savecompat.ParseSAV(out, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(sf2.Sections[18].Triggers.Recs); n != len(got) {
		t.Fatalf("saved %d triggers, live list %d", n, len(got))
	}
	s2 := bringUp(t, fsys, 1)
	if _, err := s2.Load(sf2); err != nil {
		t.Fatal(err)
	}
	if n := len(s2.triggers()); n != len(got)+len(stream) {
		t.Fatalf("second load: %d triggers, want %d", n, len(got)+len(stream))
	}
}
