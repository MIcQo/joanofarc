package engine

import (
	"math"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/input"
)

// dodgeRun double-taps key within the 300 ms window on the real mission 1
// hero and plays the dodge to its end at frame length dt. It returns the
// action the tap started and the hero's travel in its own frame (forward,
// left).
func dodgeRun(t *testing.T, key input.Action, dt int) (action int, fwd, left float64) {
	t.Helper()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	tap := func() {
		var f input.Frame
		f.Pressed[key] = true
		if !ps.heroControls(&f, dt) {
			ps.heroDodge()
		}
	}
	start, head := ps.pos, float64(ps.heading)*math.Pi/180
	tap()
	if ps.heroCU().action != 0 {
		t.Fatalf("a single tap started action %#x", ps.heroCU().action)
	}
	ps.cb.clock += 132
	tap()
	action = ps.heroCU().action
	for ms := 0; ms < 3000 && ps.oneShot; ms += dt {
		ps.tick(dt)
	}
	dx, dy := float64(ps.pos[0]-start[0]), float64(ps.pos[1]-start[1])
	return action, dx*math.Cos(head) + dy*math.Sin(head), -dx*math.Sin(head) + dy*math.Cos(head)
}

// Double taps 5 / 7 / 6 start the dodges 0x15 / 0x16 / 0x17 and the clip's
// root travel moves the hero back, right and left [C 0x430480, 0x52DAA0].
func TestHeroDodgeTapsMoveByRootMotion(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		key    input.Action
		action int
		name   string
	}{
		{input.ActMoveBack, 0x15, "JUMP_B"},
		{input.ActStrafeRight, 0x16, "JUMP_R"},
		{input.ActStrafeLeft, 0x17, "JUMP_L"},
	} {
		ps := bootPlayTest(t, BootOptions{})
		if ps.heroRow(animation.ActionKey{Movement: c.name}) == nil {
			t.Fatalf("the hero has no %s row", c.name)
		}
		act, fwd, left := dodgeRun(t, c.key, 33)
		if act != c.action {
			t.Fatalf("%s: action %#x, want %#x", c.name, act, c.action)
		}
		switch c.action {
		case 0x15:
			if fwd > -5 {
				t.Fatalf("JUMP_B travel fwd %.1f left %.1f", fwd, left)
			}
		case 0x16:
			if left > -5 {
				t.Fatalf("JUMP_R travel fwd %.1f left %.1f", fwd, left)
			}
		case 0x17:
			if left < 5 {
				t.Fatalf("JUMP_L travel fwd %.1f left %.1f", fwd, left)
			}
		}
		// Frame-length independence: 2 ms frames travel the same distance.
		_, fwd2, left2 := dodgeRun(t, c.key, 2)
		if math.Abs(fwd-fwd2) > 1 || math.Abs(left-left2) > 1 {
			t.Fatalf("%s: 33 ms (%.2f, %.2f) vs 2 ms (%.2f, %.2f)", c.name, fwd, left, fwd2, left2)
		}
	}
}

// The gates of the dodge: a tap outside the 300 ms window, the jump phase
// and a busy hero start nothing; the J pad needs button A.
func TestHeroDodgeGates(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	tap := func(k input.Action) {
		var f input.Frame
		f.Pressed[k] = true
		if !ps.heroControls(&f, 33) {
			ps.heroDodge()
		}
	}
	tap(input.ActMoveBack)
	ps.cb.clock += 330
	tap(input.ActMoveBack)
	if a := ps.heroCU().action; a != 0 {
		t.Fatalf("late second tap started %#x", a)
	}
	// Another key between the taps cancels the pending tap.
	ps.cb.clock += 400
	tap(input.ActMoveBack)
	ps.cb.clock += 66
	tap(input.ActInteract)
	ps.cb.clock += 66
	tap(input.ActMoveBack)
	if a := ps.heroCU().action; a != 0 {
		t.Fatalf("interrupted tap started %#x", a)
	}
	// Jump phase (+0x213 == 1): the tap is consumed, nothing starts.
	ps.cb.clock += 400
	tap(input.ActMoveBack)
	ps.cb.clock += 66
	ps.jumpPhase = true
	ps.dodgeTap = input.FlickBack
	if !ps.heroDodge() || ps.heroCU().action != 0 {
		t.Fatal("dodge in the jump phase")
	}
	ps.jumpPhase = false
	ps.dodgeTap = input.FlickBack
	if !ps.heroDodge() || ps.heroCU().action != 0x15 {
		t.Fatalf("dodge refused: %#x", ps.heroCU().action)
	}
	// Busy (the dodge clip plays): a second dodge is refused.
	ps.dodgeTap = input.FlickLeft
	if !ps.heroDodge() || ps.heroCU().action != 0x15 {
		t.Fatalf("dodge while busy: %#x", ps.heroCU().action)
	}
}

// J pad: a double flick down / left / right with button A held is tap
// 5 / 6 / 7 (0x432D30); without the button nothing is armed.
func TestHeroDodgePadFlick(t *testing.T) {
	mid := (input.PadStickAxis.Min + input.PadStickAxis.Max) / 2
	flick := func(x, y int, buttonA bool) int {
		cb, _, _ := synthetic(t)
		ps := cb.ps
		ps.cb, ps.scheme = cb, input.SchemeJ
		cb.clock = 1000
		frame := func(px, py int) {
			var f input.Frame
			f.PadOn, f.PadX, f.PadY = true, px, py
			f.Down[input.ActCenterCamera] = buttonA
			ps.heroControls(&f, 33)
			cb.clock += 33
		}
		frame(x, y)
		frame(mid, mid) // the stick returns to the centre between the flicks
		frame(x, y)
		return ps.dodgeTap
	}
	for _, c := range []struct{ x, y, want int }{
		{mid, input.PadStickAxis.Max, input.FlickBack}, {input.PadStickAxis.Min, mid, input.FlickLeft}, {input.PadStickAxis.Max, mid, input.FlickRight},
	} {
		if got := flick(c.x, c.y, true); got != c.want {
			t.Fatalf("flick (%d, %d) with button A: tap %d, want %d", c.x, c.y, got, c.want)
		}
		if got := flick(c.x, c.y, false); got != 0 {
			t.Fatalf("flick (%d, %d) without button A armed tap %d", c.x, c.y, got)
		}
	}
}
