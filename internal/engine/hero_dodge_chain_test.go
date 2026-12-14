package engine

import (
	"testing"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
)

// The dodge block of the controller chain (0x430480 l.219-262) returns 1, so
// the frame of a double tap runs nothing after it: the guard state is left
// alone. With the defend key held
// the guard handler 0x436250 ends the frame first and no dodge starts.
func TestHeroDodgeFrameEndsChain(t *testing.T) {
	t.Parallel()
	key := func(ps *playSession, a input.Action) platform.Key {
		for _, b := range ps.bindings.Get(ps.scheme, a) {
			if b.Device != input.DeviceKeyboard {
				continue
			}
			if k, ok := input.KeyOf(input.Scancode(b.Code)); ok {
				return k
			}
		}
		t.Fatalf("no key for action %d", a)
		return 0
	}
	for _, dt := range []int{2, 33} {
		for _, defend := range []bool{false, true} {
			ps := bootPlayTest(t, BootOptions{})
			settle(ps)
			if sc := ps.mp.script; sc != nil {
				sc.State().Cut = gscript.CutScene{} // the opening cut scene holds the controls
			}
			back, def := key(ps, input.ActMoveBack), key(ps, input.ActDefend)
			frame := func(press bool) {
				in := keys()
				if press {
					in.KeysDown[back], in.KeysPressed[back] = true, true
				}
				if defend {
					in.KeysDown[def] = true
				}
				ps.feed(in)
				ps.tick(dt)
			}
			frame(true)
			for ms := 0; ms < 100; ms += dt {
				frame(false)
			}
			guarding := func() bool { return ps.heroCU().action == 0x2B }
			if defend != guarding() {
				t.Fatalf("dt %d defend %v: guard %v before the second tap", dt, defend, !defend)
			}
			frame(true)
			act := ps.heroCU().action
			switch {
			case defend && act == 0x15:
				t.Fatalf("dt %d: a dodge started under the held guard", dt)
			case !defend && act != 0x15:
				t.Fatalf("dt %d: the double tap started action %#x, want 0x15", dt, act)
			case !defend && guarding():
				t.Fatalf("dt %d: the dodge frame raised the guard", dt)
			}
		}
	}
}
