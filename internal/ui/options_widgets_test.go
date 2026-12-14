package ui

import (
	"reflect"
	"testing"
)

// The option menu's widgets are built once (0x73BA80 from 0x46F3A0), so a
// slider's hold timer +0x95, once past 300 ms, makes a later opening repeat
// at once, and the remap category spinner +0x100 keeps its selection. Two
// models sharing one OptionWidgets stand for two openings; separate models
// without one start fresh.
func TestOptionWidgetsOutliveOpening(t *testing.T) {
	a := newFake()
	var w OptionWidgets
	x := float32(optCtlX + optArrowRDX + 5)
	open := func(shared *OptionWidgets) (*OptionsModel, memStore) {
		store := memStore{"MusicVolume": 50}
		return &OptionsModel{Page: OptAudio, Store: store, Widgets: shared}, store
	}
	// First opening: 300 ms of hold, then one 50 ms interval: one repeat.
	m, store := open(&w)
	OptionClick(a, m, optSlide+"0", x)
	for ms := 0; ms < 350; ms += 10 {
		OptionHold(m, optSlide+"0", x, true, 10)
	}
	if store["MusicVolume"] != 52 {
		t.Fatalf("first opening: got %v, want 52", store["MusicVolume"])
	}
	OptionHold(m, optSlide+"0", x, false, 10)

	// Second opening with the same widgets: no 300 ms delay any more.
	m, store = open(&w)
	OptionClick(a, m, optSlide+"0", x)
	for ms := 0; ms < 100; ms += 10 {
		OptionHold(m, optSlide+"0", x, true, 10)
	}
	if store["MusicVolume"] < 52 {
		t.Fatalf("shared widgets lost the hold timer: %v", store["MusicVolume"])
	}
	// A fresh widget set waits again.
	m, store = open(nil)
	OptionClick(a, m, optSlide+"0", x)
	for ms := 0; ms < 100; ms += 10 {
		OptionHold(m, optSlide+"0", x, true, 10)
	}
	if store["MusicVolume"] != 51 {
		t.Fatalf("fresh widgets repeated early: %v", store["MusicVolume"])
	}

	// Remap category spinner: chosen in one opening, listed in the next.
	r := &fakeRemap{}
	rm := &OptionsModel{Page: OptInput, Store: memStore{"InputMethod": 3}, Remap: r, Widgets: &w}
	OptionClick(a, rm, OptRemap, 0)
	OptionClick(a, rm, optRemapCat+"_r", 0)
	OptionClick(a, rm, optRemapCat+"_r", 0)
	OptionClick(a, rm, OptCancel, 0)
	r.take()
	rm = &OptionsModel{Page: OptInput, Store: memStore{"InputMethod": 3}, Remap: r, Widgets: &w}
	OptionClick(a, rm, OptRemap, 0)
	if got := r.take(); !reflect.DeepEqual(got, []string{"rows 3 2"}) {
		t.Fatalf("category not kept across openings: %v", got)
	}
}
