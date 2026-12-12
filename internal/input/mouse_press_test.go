package input

import (
	"testing"

	"joanofarc/internal/platform"
)

// TestSamplerMouseTapInsideOnePoll: a click whose press and release both land
// between two polls (MouseDown empty, MousePressed set) is still the light
// attack press and a click, exactly once; a held button is not re-pressed.
func TestSamplerMouseTapInsideOnePoll(t *testing.T) {
	b, _ := FromDefaultK(sampleDefaultK)
	sp := NewSampler(b, SchemeFPS)
	tap := snap(nil, nil)
	tap.MousePressed = map[platform.MouseButton]bool{platform.MouseLeft: true}
	sp.Feed(tap)
	f := sp.Tick()
	if !f.IsPressed(ActLightAttack) || !f.Click {
		t.Fatalf("tap lost: pressed %v click %v", f.IsPressed(ActLightAttack), f.Click)
	}
	sp.Feed(snap(nil, nil))
	if f = sp.Tick(); f.IsPressed(ActLightAttack) {
		t.Fatal("tap pressed twice")
	}
	// Press seen as down in the same poll: one press, not two edges.
	hold := snap(nil, nil)
	hold.MouseDown[platform.MouseLeft] = true
	hold.MousePressed = map[platform.MouseButton]bool{platform.MouseLeft: true}
	sp.Feed(hold)
	if f = sp.Tick(); !f.IsPressed(ActLightAttack) {
		t.Fatal("press with button down lost")
	}
	held := snap(nil, nil)
	held.MouseDown[platform.MouseLeft] = true
	sp.Feed(held)
	if f = sp.Tick(); f.IsPressed(ActLightAttack) || !f.IsDown(ActLightAttack) {
		t.Fatal("held button must not re-press")
	}
	// Release and a new tap inside one poll while the button was down.
	again := snap(nil, nil)
	again.MousePressed = map[platform.MouseButton]bool{platform.MouseLeft: true}
	sp.Feed(again)
	if f = sp.Tick(); !f.IsPressed(ActLightAttack) {
		t.Fatal("re-tap within one poll lost")
	}
}
