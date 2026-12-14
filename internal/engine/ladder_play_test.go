package engine

import (
	"math"
	"testing"
	"time"

	"joanofarc/internal/input"
	"joanofarc/internal/platform"
)

func near32(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }

// 0x4AC910: attach distance along the axis, top z = base + height - top - k
// (k by (height/22)&1), heading = yaw - 180.
func TestLadderAttachTable(t *testing.T) {
	l := ladderItem{Pos: [3]float32{100, 200, 10}, YawDeg: 90, Height: 198}
	p, h := ladderAttach(l, "JOAN_OF_ARC", false)
	if !near32(p[0], 100) || !near32(p[1], 222.405) || p[2] != 10 || h != -90 {
		t.Fatalf("bottom %v %v", p, h)
	}
	p, _ = ladderAttach(l, "JOAN_OF_ARC", true)
	if !near32(p[2], 10+198-66.877-10.668) {
		t.Fatalf("top z %v", p[2])
	}
	// LAHIRE: 198/22 = 9 is odd -> 5.946; 176/22 = 8 even -> 5.572.
	p, _ = ladderAttach(l, "LAHIRE", true)
	if !near32(p[2], 10+198-78.083-5.946) || !near32(p[1], 233.754) {
		t.Fatalf("lahire odd %v", p)
	}
	l.Height = 176
	p, _ = ladderAttach(l, "LAHIRE", true)
	if !near32(p[2], 10+176-78.083-5.572) {
		t.Fatalf("lahire even %v", p)
	}
	if ladderTableFor("lahire").D != 22.405 {
		t.Fatal("names compare case-sensitively")
	}
}

// climbSession is a session with no stage: the climb only moves ps.pos.
func climbSession() *playSession {
	return &playSession{}
}

// runClimb holds a key for ms with frames of dt.
func runClimb(ps *playSession, fwd, ms, dt int) {
	for t := 0; t < ms; t += dt {
		ps.climbLocomote(input.Intent{Forward: fwd}, dt)
	}
}

// Up from the bottom: rung steps until z + 110 reaches the top, then over the
// top and off with the exit offsets; the same end state with 2 ms and 33 ms
// frames.
func TestLadderClimbUpFrameIndependent(t *testing.T) {
	l := ladderItem{Recno: 5, Pos: [3]float32{0, 0, 0}, YawDeg: 0, Height: 198}
	end := func(dt int) ([3]float32, int) {
		ps := climbSession()
		ps.pos, ps.heading = ladderAttach(l, "", false)
		ps.climb = climbState{ladder: l, active: true}
		ps.climbPlay(actCUpSA)
		runClimb(ps, 1, 20000, dt)
		return ps.pos, ps.climb.Exits
	}
	a, ea := end(2)
	b, eb := end(33)
	if ea != 1 || eb != 1 {
		t.Fatalf("exits %d %d", ea, eb)
	}
	// Top z = 198 - 66.877 - 10.668, plus the exit height 66.886; forward
	// along the hero heading (180) by 45.201 from x = 22.405.
	wantZ := float32(198-66.877-10.668) + 66.886
	if !near32(a[2], wantZ) || !near32(a[0], 22.405-45.201) || a != b {
		t.Fatalf("2 ms %v, 33 ms %v (want z %v)", a, b, wantZ)
	}
}

// Down from the top: the entry clip, rung steps to the base, C_DN_AS puts the
// feet on the base z.
func TestLadderClimbDownFromTop(t *testing.T) {
	l := ladderItem{Pos: [3]float32{0, 0, 50}, Height: 198}
	ps := climbSession()
	ps.pos, ps.heading = ladderAttach(l, "", true)
	ps.climb = climbState{ladder: l, active: true}
	ps.climbPlay(actCDnSC)
	runClimb(ps, -1, 30000, 33)
	if ps.climb.active || ps.pos[2] != 50 || ps.climb.Exits != 1 {
		t.Fatalf("down: active %v z %v", ps.climb.active, ps.pos[2])
	}
}

// 0x4D6320 with a ladder: the bottom end needs the hero on the axis side and
// facing the ladder.
func TestLadderSearchFacing(t *testing.T) {
	l := ladderItem{Recno: 9, Pos: [3]float32{0, 0, 0}, YawDeg: 0, Height: 198}
	it := interactItem{Recno: 9, Pos: l.Pos, Class: ladderClass, TopZ: 198, Axis: l.axis()}
	h := interactHero{Pos: [3]float32{40, 0, 0}}
	if interactItemTarget(h, [3]float32{-1, 0, 0}, []interactItem{it}, 200) != 9 {
		t.Fatal("facing the ladder from its front side")
	}
	if interactItemTarget(h, [3]float32{1, 0, 0}, []interactItem{it}, 200) != 0 {
		t.Fatal("facing away")
	}
	it.Busy = true
	if interactItemTarget(h, [3]float32{-1, 0, 0}, []interactItem{it}, 200) != 0 {
		t.Fatal("already climbing")
	}
}

// Live path: a ladder next to the hero, INTERACT attaches, the climb keys
// replace the movement and the hero leaves at the top.
func TestLadderLive(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	frames(eng, win, 1, 33*time.Millisecond)
	o := ps.mp.stage.Origin
	base := [3]float32{o[0] + ps.pos[0] - 40, o[1] + ps.pos[1], ps.pos[2]}
	ps.heading = 180 // facing -x, toward the ladder
	ps.cb.ladders = append(ps.cb.ladders, ladderItem{Recno: 30000, Pos: base, YawDeg: 0, Height: 198})
	if !ps.interact() || !ps.climbing() {
		t.Fatal("interact did not attach to the ladder")
	}
	if wrap180(ps.heading-180) != 0 || !near32(ps.pos[0]+o[0], base[0]+22.405) {
		t.Fatalf("attach pose %v %v", ps.pos, ps.heading)
	}
	for i := 0; i < 600 && ps.climbing(); i++ {
		ps.locomote(input.Intent{Forward: 1}, 33)
	}
	if ps.climbing() || ps.climb.Exits != 1 || ps.pos[2] < base[2]+150 {
		t.Fatalf("did not leave at the top: z %v (base %v)", ps.pos[2], base[2])
	}
}

// Live path: DEFEND held on the ladder does not start GUARD or let the hero
// fall; the climb keeps the controls.
func TestLadderDefendHoldsZ(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	frames(eng, win, 1, 33*time.Millisecond)
	o := ps.mp.stage.Origin
	base := [3]float32{o[0] + ps.pos[0] - 40, o[1] + ps.pos[1], ps.pos[2]}
	ps.heading = 180
	ps.cb.ladders = append(ps.cb.ladders, ladderItem{Recno: 30001, Pos: base, YawDeg: 0, Height: 2000})
	if !ps.interact() {
		t.Fatal("no attach")
	}
	for i := 0; i < 120; i++ {
		ps.locomote(input.Intent{Forward: 1}, 33)
	}
	z := ps.pos[2]
	if z <= base[2] {
		t.Fatalf("did not climb: %v", z)
	}
	var key platform.Key
	for _, b := range ps.bindings.Get(ps.scheme, input.ActDefend) {
		if k, ok := input.KeyOf(input.Scancode(b.Code)); ok && b.Device == input.DeviceKeyboard {
			key = k
			break
		}
	}
	for i := 0; i < 10; i++ {
		win.EnqueueInput(platform.InputSnapshot{Focused: true, KeysDown: map[platform.Key]bool{key: true}})
		eng.StepFrame(33 * time.Millisecond)
	}
	if !ps.climbing() || ps.pos[2] < z || ps.cb.actionOf(int(ps.recno)) == 0x2B {
		t.Fatalf("defend broke the climb: climbing %v z %v -> %v", ps.climbing(), z, ps.pos[2])
	}
}
