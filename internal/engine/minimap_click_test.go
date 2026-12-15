package engine

import (
	"testing"

	"joanofarc/internal/input"
)

// TestRTSMinimapClickLive: the minimap click of 0x440B30 / 0x717240 on
// mission 1. The panel centre maps to the hero; a right click on a tile
// orders the selection there (task 12) and the click never reaches the
// selection; the left click jumps the RTS camera only at zoom 0.
func TestRTSMinimapClickLive(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	ps.mm.click = func(px, py float64) (float32, float32, bool, bool) {
		return h.minimapClickCanvas(ps, int(px), int(py))
	}
	// Minimap +0xE: without the loaded map the jump is refused.
	ps.cam.Mode = input.CameraRTS
	if ps.mm.hasMap = nil; ps.minimapJump(ps.pos[0], ps.pos[1]) {
		t.Fatal("jump without a minimap")
	}
	if ps.mm.hasMap = func() bool { return false }; ps.minimapJump(ps.pos[0], ps.pos[1]) {
		t.Fatal("jump with minimap +0xE clear")
	}
	ps.mm.hasMap = func() bool { return h.minimapLoaded(ps) }
	if !ps.mm.hasMap() {
		t.Fatal("mission 1 has a minimap")
	}
	ps.cam.Mode = input.CameraFollow
	if _, _, hit, _ := h.minimapClickCanvas(ps, 500, 400); hit {
		t.Fatal("the screen centre is not the minimap")
	}
	ps.mm.zoom = 0
	x, y, hit, tile := h.minimapClickCanvas(ps, 913, 110)
	if !hit || !tile {
		t.Fatalf("panel centre: hit %v tile %v", hit, tile)
	}
	// Zoom 0: lx = ly = 100 of 200, half a tile from the rounded origin.
	if dx, dy := x-ps.pos[0], y-ps.pos[1]; dx < -1 || dx > 1 || dy < -1 || dy > 1 {
		t.Fatalf("centre maps to (%v, %v), hero (%v, %v)", x, y, ps.pos[0], ps.pos[1])
	}

	ps.rts.Active = true
	ps.rts.Selected = map[int32]bool{ps.recno: true}
	ps.cam.SetMode(input.CameraRTS)
	ps.cam.Mode = input.CameraRTS // past the rts_init track
	ps.cam.Pose.Dist = 700

	// Outside the panel nothing is taken.
	f := input.Frame{CursorX: 500, CursorY: 400, Click: true, RightClick: true}
	pick := input.Pick{OnMap: true}
	ps.rtsMinimap(&f, &pick)
	if !f.Click || !f.RightClick || !pick.OnMap {
		t.Fatal("a click outside the minimap is left alone")
	}

	// Right click: order, no selection change, the classifier sees nothing.
	before := ps.Orders[input.TaskRTSMoveTo]
	px, py := ps.cam.Pose.X, ps.cam.Pose.Y
	f = input.Frame{CursorX: 923, CursorY: 120, RightClick: true}
	pick = input.Pick{OnMap: true}
	ps.rtsMinimap(&f, &pick)
	if f.RightClick || pick.OnMap {
		t.Fatal("the minimap click is consumed and the pick emptied")
	}
	if ps.Orders[input.TaskRTSMoveTo] != before+1 {
		t.Fatalf("move orders %d, want %d", ps.Orders[input.TaskRTSMoveTo], before+1)
	}
	if ps.cam.Pose.X != px || ps.cam.Pose.Y != py {
		t.Fatal("a right click does not move the camera")
	}
	// Ctrl gives the task 19 variant (DAT_00A51800 & 0xC).
	f = input.Frame{CursorX: 923, CursorY: 120, RightClick: true, Ctrl: true}
	ps.rtsMinimap(&f, &pick)
	if ps.Orders[input.TaskRTSMoveToCtrl] == 0 {
		t.Fatal("ctrl minimap order")
	}

	// Left click: camera jump at zoom 0; selection kept. The live probe
	// 0x453930 (rtsProbe, installed by startPlay) is checked in
	// TestRTSProbeLive; here every pose is accepted.
	if ps.cam.Valid == nil {
		t.Fatal("startPlay installs the 0x453930 probe")
	}
	ps.cam.Valid = nil
	wx, wy, _, _ := h.minimapClickCanvas(ps, 923, 120)
	f = input.Frame{CursorX: 923, CursorY: 120, Click: true}
	ps.rtsMinimap(&f, &pick)
	if f.Click || !ps.rts.Selected[ps.recno] {
		t.Fatal("the left click on the minimap selects nothing")
	}
	if ps.cam.Pose.X != wx || ps.cam.Pose.Y != wy || ps.cam.Pose.Dist != 700 {
		t.Fatalf("jump to (%v, %v): pose %+v", wx, wy, ps.cam.Pose)
	}

	// The probe 0x453930 walks the distance down by 200; a pose that never
	// validates is dropped.
	ps.cam.Pose.X, ps.cam.Pose.Y = px, py
	ps.cam.Valid = func(p input.Pose) bool { return p.Dist <= 300 }
	if !ps.minimapJump(wx, wy) || ps.cam.Pose.Dist != 300 || ps.cam.Pose.X != wx {
		t.Fatalf("probe walk: %+v", ps.cam.Pose)
	}
	ps.cam.Pose.X, ps.cam.Pose.Dist = px, 700
	ps.cam.Valid = func(input.Pose) bool { return false }
	if ps.minimapJump(wx, wy) || ps.cam.Pose.X != px || ps.cam.Pose.Dist != 700 {
		t.Fatal("no valid distance: no jump")
	}
	ps.cam.Valid = nil

	// At the follow distance the loop never runs; zoom 1 and a running
	// track refuse; a point outside the node box refuses.
	ps.cam.Pose.Dist = ps.cam.Follow.Dist
	if ps.minimapJump(wx, wy) {
		t.Fatal("distance at the floor")
	}
	ps.cam.Pose.Dist = 700
	if ps.minimapJump(-5, wy) {
		t.Fatal("outside the node box")
	}
	ps.mm.zoom = 1
	if ps.minimapJump(wx, wy) {
		t.Fatal("zoom 1")
	}
	ps.mm.zoom = 0
	// 0x428AA0: a cut-scene camera track refuses the jump in RTS mode.
	ps.cutCam = &cutCamera{}
	if ps.minimapJump(wx, wy) {
		t.Fatal("cut-scene camera track playing")
	}
	ps.cutCam = nil
	if !ps.minimapJump(wx, wy) {
		t.Fatal("jump after the track")
	}
	ps.cam.Mode = input.CameraTrack
	if ps.minimapJump(wx, wy) {
		t.Fatal("camera track playing")
	}
}

// TestAttentionUnitLive: the unit form of attention_call_message_2 (0x4AB330)
// takes the portrait from the unit's type and prefixes its +0x3D name; an
// invalid recno gives M0000 and the bare text.
func TestAttentionUnitLive(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	u, _ := sc.ents.Units.Get(ps.recno)
	copy(u.Raw[0x3D:0x3D+0x40], "Joan\x00")
	p, txt := h.attentionUnit(sc, int(ps.recno), "hello")
	if p != "FLINF" || txt != "_Joan:_ hello" {
		t.Fatalf("hero: %q %q", p, txt)
	}
	if p, txt := h.attentionUnit(sc, 30000, "hello"); p != "M0000" || txt != "hello" {
		t.Fatalf("invalid unit: %q %q", p, txt)
	}
}
