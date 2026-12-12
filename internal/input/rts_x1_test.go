package input

import "testing"

// ctl+0x1237: a hero hotkey selection in RTS remembers the hero index; any
// other selection change clears it.
func TestRTSLastHero(t *testing.T) {
	r := NewRTS()
	r.Active = true
	r.Heroes[ActHero2] = 7
	if _, ok := r.HeroHotkey(ActHero2); !ok || r.LastHero != 2 {
		t.Fatalf("LastHero %d", r.LastHero)
	}
	r.clear()
	if r.LastHero != 0 {
		t.Fatal("a selection change clears it")
	}
}
