package input

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
)

type sinkFunc func(OrderRequest) bool

func (s sinkFunc) IssueOrder(o OrderRequest) bool { return s(o) }

func TestRTSSelectionAndOrders(t *testing.T) {
	units := []ScreenUnit{
		{Recno: 3, X: 100, Y: 100, Radius: 10, Depth: 50, Friendly: true, Pos: [3]float32{10, 10, 0}},
		{Recno: 1, X: 200, Y: 100, Radius: 10, Depth: 60, Friendly: true, Pos: [3]float32{20, 10, 0}},
		{Recno: 7, X: 300, Y: 300, Radius: 10, Depth: 40, Friendly: false, Pos: [3]float32{30, 30, 0}},
		{Recno: 9, X: 104, Y: 100, Radius: 10, Depth: 20, Friendly: true, Pos: [3]float32{11, 10, 0}}, // in front of 3
	}
	items := []ScreenItem{{Recno: 4, X: 500, Y: 500, Radius: 30, Depth: 10, Pos: [3]float32{50, 50, 0}}}
	r := NewRTS()
	ground := [3]float32{70, 80, 5}

	// Nearest unit under the cursor wins the pick.
	if p := PickAt(102, 100, units, items, ground, true); p.Unit == nil || p.Unit.Recno != 9 {
		t.Fatalf("pick = %+v", p.Unit)
	}
	// Orders need RTS mode and a selection.
	f := &Frame{RightClick: true, CursorX: 600, CursorY: 600}
	if _, ok := r.Update(f, false, units, PickAt(600, 600, units, items, ground, true), nil); ok {
		t.Fatal("order outside RTS mode")
	}
	r.Toggle()
	if _, ok := r.Update(f, false, units, PickAt(600, 600, units, items, ground, true), nil); ok {
		t.Fatal("order without selection")
	}

	// Click selects, Shift-click adds, box select.
	r.Click(PickAt(200, 100, units, items, ground, true), false)
	r.Click(PickAt(102, 100, units, items, ground, true), true)
	if sel := r.Selection(); len(sel) != 2 || sel[0] != 1 || sel[1] != 9 {
		t.Fatalf("selection = %v", sel)
	}
	r.Click(PickAt(300, 300, units, items, ground, true), false) // enemy: not selectable → clears
	if len(r.Selection()) != 0 {
		t.Fatal("clicking an enemy must not select it")
	}
	// Drag via Update: press at (90,90), release at (210,110).
	f = &Frame{Click: true, CursorX: 90, CursorY: 90}
	r.Update(f, true, units, PickAt(90, 90, units, items, ground, true), nil)
	f = &Frame{CursorX: 210, CursorY: 110}
	r.Update(f, true, units, PickAt(210, 110, units, items, ground, true), nil)  // live while held
	r.Update(f, false, units, PickAt(210, 110, units, items, ground, true), nil) // release keeps it
	if sel := r.Selection(); len(sel) != 3 || sel[0] != 1 || sel[1] != 3 || sel[2] != 9 {
		t.Fatalf("box selection = %v", sel)
	}

	var got []OrderRequest
	sink := sinkFunc(func(o OrderRequest) bool { got = append(got, o); return true })
	order := func(x, y float32, onMap bool) (OrderRequest, bool) {
		f := &Frame{RightClick: true, CursorX: float64(x), CursorY: float64(y)}
		return r.Update(f, false, units, PickAt(x, y, units, items, ground, onMap), sink)
	}
	if o, ok := order(600, 600, true); !ok || o.Task != TaskRTSMoveTo || o.Point != ground || len(o.Units) != 3 {
		t.Fatalf("move order = %+v", o)
	}
	if o, ok := order(300, 300, true); !ok || o.Task != TaskRTSAttackUnit || o.Target != 7 || o.Point != units[2].Pos {
		t.Fatalf("attack order = %+v", o)
	}
	if o, ok := order(510, 505, true); !ok || o.Task != TaskRTSAttackItem || o.Target != 4 {
		t.Fatalf("item order = %+v", o)
	}
	// A friend no kind matches falls through to the ground pick (LAB_0044C25F).
	if o, ok := order(200, 100, true); !ok || o.Task != TaskRTSMoveTo || o.Point != ground {
		t.Fatalf("order on a friend = %+v", o)
	}
	if _, ok := order(600, 600, false); ok {
		t.Fatal("order off the map")
	}
	if len(got) != 4 {
		t.Fatalf("sink got %d orders", len(got))
	}
	refuse := sinkFunc(func(OrderRequest) bool { return false })
	f = &Frame{RightClick: true}
	if _, ok := r.Update(f, false, units, PickAt(600, 600, units, items, ground, true), refuse); ok {
		t.Fatal("refused order reported as issued")
	}

	// Hero hotkeys select in RTS mode.
	r.Heroes[ActHero1] = 135
	f = &Frame{}
	f.Pressed[ActHero1] = true
	r.Update(f, false, units, Pick{}, nil)
	if sel := r.Selection(); len(sel) != 1 || sel[0] != 135 {
		t.Fatalf("hero hotkey selection = %v", sel)
	}
	r.Quit()
	if r.Active {
		t.Fatal("quit_rts_mode")
	}
}

func TestRTSCameraConstants(t *testing.T) {
	if RTSPitchDeg != 45 || RTSRotateDegPerMs != 0.15 || RTSZoomPerMs != 2 || RTSZoomMax != 2500 ||
		RTSPanPerMs != 0.5 || RTSEdgeMargin != 10 || FollowInitDist != 187.5 {
		t.Fatal("RTS camera constants drifted from h4")
	}
	c := NewCamera()
	c.ScreenW, c.ScreenH = 800, 600
	c.SetMode(CameraRTS)
	// Rotate: 100 ms -> 15 deg; pitch stays locked.
	h0 := c.Pose.HDir
	f := &Frame{}
	f.Down[ActRotateCCW] = true
	c.Update(f, [3]float32{}, 0, 100)
	if d := c.Pose.HDir - h0; math.Abs(float64(d)-15) > 1e-3 || c.Pose.VDir != 45 {
		t.Fatalf("rotate = %v pose %+v", d, c.Pose)
	}
	// Zoom: 2 u/ms, clamped to [follow dist, 2500].
	c.Pose.Dist = 700
	f = &Frame{}
	f.Down[ActZoomOut] = true
	c.Update(f, [3]float32{}, 0, 100)
	if c.Pose.Dist != 900 || c.RTS.Dist != 900 {
		t.Fatalf("zoom out = %v", c.Pose.Dist)
	}
	c.Update(f, [3]float32{}, 0, 100000)
	if c.Pose.Dist != 2500 {
		t.Fatalf("zoom max = %v", c.Pose.Dist)
	}
	f = &Frame{}
	f.Down[ActZoomIn] = true
	c.Update(f, [3]float32{}, 0, 100000)
	if c.Pose.Dist != c.Follow.Dist {
		t.Fatalf("zoom min = %v", c.Pose.Dist)
	}
	// Edge scroll: dead zone does nothing; edge needs mouse motion, speed int(d/2500*35+5).
	c.Pose.Dist = 2500
	x, y := c.Pose.X, c.Pose.Y
	c.Update(&Frame{CursorX: 400, CursorY: 300, MouseDX: 1}, [3]float32{}, 0, 10)
	c.Update(&Frame{CursorX: 790, CursorY: 300}, [3]float32{}, 0, 10)
	if c.Pose.X != x || c.Pose.Y != y {
		t.Fatal("scrolled without mouse motion / in dead zone")
	}
	c.Update(&Frame{CursorX: 795, CursorY: 300, MouseDX: 1}, [3]float32{}, 0, 10)
	if moved := math.Hypot(float64(c.Pose.X-x), float64(c.Pose.Y-y)); math.Abs(moved-40*10/10) > 1e-3 {
		t.Fatalf("edge scroll moved %v, want 40", moved)
	}
	// A rejected pose (validity probe) is not applied.
	c.Valid = func(Pose) bool { return false }
	before := c.Pose
	f = &Frame{}
	f.Down[ActMoveForward] = true
	c.Update(f, [3]float32{}, 0, 10)
	if c.Pose != before {
		t.Fatal("invalid pose applied")
	}
}

func TestRTSEntryExitTracks(t *testing.T) {
	init := &resources.CameraTrack{TrackName: "rts_init", Keyframes: []resources.CameraKeyframe{
		{FrameTimeMS: 0, VDir: 25, CamDist: 200}, {FrameTimeMS: 500, VDir: 25, CamDist: 400},
		{FrameTimeMS: 800, VDir: 30, CamDist: 550}, {FrameTimeMS: 1200, VDir: 40, CamDist: 700},
		{FrameTimeMS: 1600, VDir: 45, CamDist: 700}}}
	deinit := &resources.CameraTrack{TrackName: "rts_deinit", Keyframes: []resources.CameraKeyframe{
		{FrameTimeMS: 0, VDir: 45, CamDist: 700}, {FrameTimeMS: 400, VDir: 40, CamDist: 700},
		{FrameTimeMS: 800, VDir: 30, CamDist: 550}, {FrameTimeMS: 1100, VDir: 25, CamDist: 400},
		{FrameTimeMS: 1600, VDir: 25, CamDist: 200}}}
	c := NewCamera()
	c.RTSInit, c.RTSDeinit = init, deinit
	c.RTS.Dist = 600
	c.Pose = Pose{X: 5, Y: 6, Dist: 187.5, VDir: 11, HDir: 30}
	c.SetMode(CameraRTS)
	if c.Mode != CameraTrack || c.Track() == nil {
		t.Fatal("entry must play a track")
	}
	k := c.Track().Track.Keyframes
	if k[0].CamDist != 187.5 || k[0].VDir != 11 || k[4].CamDist != 600 || k[1].CamDist != 400 || k[2].CamDist != 550 || k[3].CamDist != 600 || k[4].VDir != 45 {
		t.Fatalf("entry keys = %+v", k)
	}
	for i := 0; i < 17; i++ {
		c.Update(&Frame{}, [3]float32{}, 0, 100)
	}
	if c.Mode != CameraRTS || c.Pose.Dist != 600 || c.Pose.VDir != 45 || c.Pose.X != 5 {
		t.Fatalf("after entry %v %+v", c.Mode, c.Pose)
	}
	c.SetMode(CameraFollow)
	if c.Mode != CameraTrack {
		t.Fatal("exit must play a track")
	}
	for i := 0; i < 17; i++ {
		c.Update(&Frame{}, [3]float32{}, 0, 100)
	}
	if c.Mode != CameraFollow || c.Pose.Dist != c.Follow.Dist {
		t.Fatalf("after exit %v %+v", c.Mode, c.Pose)
	}
}

func TestRTSSelectionRules(t *testing.T) {
	leader := ScreenUnit{Recno: 1, X: 100, Y: 100, Radius: 10, Friendly: true, Leader: true, Squad: []int32{2, 3}}
	others := []ScreenUnit{leader, {Recno: 4, X: 300, Y: 100, Radius: 10, Friendly: true}}
	r := NewRTS()
	r.Toggle()
	// Click selects on press (leader pulls its squad); shift only adds.
	r.Update(&Frame{Click: true, CursorX: 100, CursorY: 100}, true, others, PickAt(100, 100, others, nil, [3]float32{}, true), nil)
	if len(r.Selection()) != 3 {
		t.Fatalf("leader click = %v", r.Selection())
	}
	r.Click(PickAt(100, 100, others, nil, [3]float32{}, true), true) // shift on selected: no toggle
	if len(r.Selection()) != 3 {
		t.Fatal("shift must not remove")
	}
	// Live box select without threshold: 1 px of motion re-evaluates.
	r2 := NewRTS()
	r2.Toggle()
	r2.Update(&Frame{Click: true, CursorX: 290, CursorY: 90}, true, others, Pick{}, nil)
	r2.Update(&Frame{CursorX: 310, CursorY: 110}, true, others, Pick{}, nil)
	if s := r2.Selection(); len(s) != 1 || s[0] != 4 {
		t.Fatalf("live box = %v", s)
	}
	r2.Update(&Frame{CursorX: 90, CursorY: 110}, true, others, Pick{}, nil) // grows: now includes the leader squad
	if len(r2.Selection()) != 3 {
		t.Fatalf("live box grow = %v", r2.Selection())
	}
	// Cap 100.
	big := make([]ScreenUnit, 120)
	for i := range big {
		big[i] = ScreenUnit{Recno: int32(i), X: 5, Y: 5, Friendly: true}
	}
	r3 := NewRTS()
	r3.BoxSelect(0, 0, 10, 10, big, false)
	if len(r3.Selection()) != MaxSelection {
		t.Fatalf("cap = %d", len(r3.Selection()))
	}
	// Ctrl+digit assigns, Alt+digit recalls, plain digit does nothing, empty ignored.
	r.Update(&Frame{Digit: 2, Ctrl: true}, false, nil, Pick{}, nil)
	r.Click(Pick{}, false)
	r.Update(&Frame{Digit: 2}, false, nil, Pick{}, nil)
	if len(r.Selection()) != 0 {
		t.Fatal("plain digit recalled")
	}
	r.Update(&Frame{Digit: 2, Alt: true}, false, nil, Pick{}, nil)
	if len(r.Selection()) != 3 || r.ActiveGroup != 2 {
		t.Fatalf("recall = %v", r.Selection())
	}
	r.Update(&Frame{Digit: 5, Alt: true}, false, nil, Pick{}, nil)
	if r.ActiveGroup != 2 {
		t.Fatal("empty group recalled")
	}
}

func TestRTSOrderTasksAndFormation(t *testing.T) {
	r := NewRTS()
	r.Selected = map[int32]bool{1: true, 2: true, 3: true, 4: true}
	info := map[int32]UnitInfo{
		1: {TypeID: 5, Pos: [3]float32{0, 0, 0}}, 2: {TypeID: 5, Pos: [3]float32{0, 0, 0}},
		3: {TypeID: 5, Pos: [3]float32{0, 0, 0}}, 4: {TypeID: 5, Pos: [3]float32{0, 0, 0}}}
	r.Lookup = func(id int32) (UnitInfo, bool) { u, ok := info[id]; return u, ok }
	g := [3]float32{1000, 0, 7}
	o, _ := r.Order(Pick{Ground: g, OnMap: true}, false)
	if o.Task != 12 || o.DeadlineMs != 180000 || len(o.Dests) != 4 {
		t.Fatalf("move = %+v", o)
	}
	// Heading +X, 4 units: 2 columns, spacing 80: x offsets 40/-40 rotate to y.
	ys := map[float32]bool{}
	for _, d := range o.Dests {
		if d.Point[2] != 7 {
			t.Fatal("z")
		}
		ys[float32(math.Round(float64(d.Point[1])))] = true
	}
	if len(ys) != 2 {
		t.Fatalf("grid = %+v", o.Dests)
	}
	if o, _ = r.Order(Pick{Ground: g, OnMap: true}, true); o.Task != 19 {
		t.Fatal("ctrl move")
	}
	if o, _ = r.Order(Pick{Item: &ScreenItem{Recno: 9, Interactive: true}}, false); o.Task != 15 {
		t.Fatal("weapon")
	}
	if o, ok := r.Order(Pick{Unit: &ScreenUnit{Recno: 9, Friendly: true, Leader: true, Pos: [3]float32{1, 2, 3}}}, false); !ok ||
		o.Task != TaskRTSMoveTo || o.Point != [3]float32{1, 2, 3} {
		t.Fatalf("a friend no kind matches, with the ground ray missed, moves to its feet: %+v", o)
	}
	if formationCols(1) != 1 || formationCols(4) != 2 || formationCols(9) != 3 {
		t.Fatal("cols")
	}
}

func TestFormationColsCeil(t *testing.T) {
	for n, want := range map[int]int{0: 1, 1: 1, 2: 2, 3: 2, 4: 2, 5: 3, 9: 3, 10: 4, 16: 4, 17: 5} {
		if got := formationCols(n); got != want {
			t.Errorf("formationCols(%d) = %d, want %d", n, got, want)
		}
	}
}

func TestRTSExitTriggers(t *testing.T) {
	if CanToggle(4, false, false) || !CanToggle(5, false, false) || !CanToggle(1, true, false) || CanToggle(7, true, true) {
		t.Fatal("CanToggle")
	}
	r := NewRTS()
	r.Active = true
	if r.HeroDeathExit(false) || !r.Active {
		t.Fatal("alive hero keeps RTS")
	}
	if !r.HeroDeathExit(true) || r.Active {
		t.Fatal("hero death exits")
	}
	r.Active = true
	if r.ScriptQuit(3, 1) || !r.Active {
		t.Fatal("quit_rts_mode is a no-op when the stored scheme differs from the previous mode")
	}
	if !r.ScriptQuit(1, 1) || r.Active {
		t.Fatal("quit_rts_mode")
	}
	r.Active = true
	r.Selected[5] = true
	r.dragging = true
	r.Reset()
	if r.Active || r.dragging || len(r.Selected) != 0 {
		t.Fatal("Reset")
	}
}
