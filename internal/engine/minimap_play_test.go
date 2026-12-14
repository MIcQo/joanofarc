package engine

import (
	"testing"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
	"joanofarc/internal/ui/minimap"
)

func TestMinimapZoomKey(t *testing.T) {
	var m minimapState
	var cues []string
	play := func(c string) { cues = append(cues, c) }
	press := func(alt bool) *input.Frame {
		f := &input.Frame{Alt: alt}
		f.Pressed[input.ActZoomMinimap] = true
		return f
	}
	if !m.zoomKey(press(false), false, play) || m.zoom != 1 || len(cues) != 1 || cues[0] != "MAP_BUTTON" {
		t.Fatalf("press: zoom %d cues %v", m.zoom, cues)
	}
	if m.zoomKey(press(true), false, play) || m.zoom != 1 {
		t.Fatal("Alt held: ignored")
	}
	if m.zoomKey(press(false), true, play) || m.zoom != 1 {
		t.Fatal("RTS mode: goes to the minimap click, no toggle")
	}
	if m.zoomKey(&input.Frame{}, false, play) {
		t.Fatal("no press")
	}
	m.zoomKey(press(false), false, play)
	if m.zoom != 0 || len(cues) != 2 {
		t.Fatalf("second press: zoom %d", m.zoom)
	}
}

func TestFogRevealerFilter(t *testing.T) {
	units := []fogUnit{
		{X: 1, R: 2000, Nation: 1, Class: 1},             // own nation
		{X: 2, R: 2000, Nation: 2, Class: 1},             // allied (status 4)
		{X: 3, R: 2000, Nation: 3, Class: 1},             // foreign
		{X: 4, R: 2000, Nation: 1, Class: 1, Dead: true}, // dead
		{X: 5, R: 2000, Nation: 1, Class: 1, Kind: 2},    // kind 2
		{X: 6, R: 2000, Nation: 1, Class: 1, Kind: 7},    // kind 7
		{X: 7, R: 2000, Nation: 1, Class: 0},             // class 0
	}
	got := revealers(units, 1, func(n int) bool { return n == 2 })
	if len(got) != 2 || got[0].X != 1 || got[1].X != 2 {
		t.Fatalf("revealers %+v", got)
	}
}

func TestSlotShapes(t *testing.T) {
	v := map[int]gscript.VisionArea{
		1:  {Kind: "rect", Coords: []float64{100, 200, 300, 400}},
		3:  {Kind: "circle", Coords: []float64{50, 60, 70}},
		10: {Kind: "quad", Coords: []float64{1, 2, 3, 4, 5, 6, 7, 8}},
		11: {Kind: "rect", Coords: []float64{0, 0, 1, 1}}, // out of the 1..10 range
	}
	s := slotShapes(v, 10, 20)
	if len(s) != 3 {
		t.Fatalf("shapes %+v", s)
	}
	if s[0].Kind != 0 || s[0].P != [8]int{90, 180, 290, 380} {
		t.Fatalf("rect %+v", s[0])
	}
	if s[1].Kind != 1 || s[1].P[0] != 40 || s[1].P[1] != 40 || s[1].P[2] != 70 {
		t.Fatalf("circle %+v", s[1])
	}
	if s[2].Kind != 2 || s[2].P[6] != -3 || s[2].P[7] != -12 {
		t.Fatalf("quad %+v", s[2])
	}
}

func TestRTSModelHidden(t *testing.T) {
	f := &minimap.Fog{}
	f.Reset(minimap.View{X0: 0, YTop: 2000, Ex: 2000, Ey: 2000}, 2000, 2000, 200, 200)
	f.RevealUnit(1000, 1000, 200)
	cases := []struct {
		rts, hostile, cheat bool
		x, y                float32
		want                bool
	}{
		{true, true, false, 1000, 1000, false}, // visible cell
		{true, true, false, 1500, 1000, true},  // hidden cell
		{true, true, false, 5000, 1000, true},  // outside the window
		{true, false, false, 1500, 1000, false},
		{false, true, false, 1500, 1000, false},
		{true, true, true, 1500, 1000, false},
	}
	for i, c := range cases {
		if got := rtsModelHidden(f, c.rts, c.hostile, c.cheat, c.x, c.y); got != c.want {
			t.Fatalf("case %d: %v", i, got)
		}
	}
}

func pingRect(owner int32, x1, y1, x2, y2 int32) pingTerr {
	r := savecompat.Territory{Owner: owner, ShapeCount: 1}
	r.ShapeType[0] = shapeRect
	r.Coord[0][0], r.Coord[1][0], r.Coord[2][0], r.Coord[3][0] = x1, y1, x2, y2
	return pingTerr{Rec: r, X: float32(x1+x2) / 2, Y: float32(y1+y2) / 2}
}

func TestTerritoryPingRoundRobin(t *testing.T) {
	ts := []pingTerr{pingRect(1, 0, 0, 100, 100), pingRect(-1, 0, 0, 100, 100), pingRect(1, 200, 0, 300, 100)}
	intruder := pingUnit{X: 50, Y: 50, Nation: 2, Class: 1}
	var p territoryPings
	p.step(ts, []pingUnit{intruder}, nil, 1000) // territory 1
	if !p.st[0].Intruded || p.st[0].Stamp != 1000 {
		t.Fatalf("territory 1: %+v", p.st[0])
	}
	p.step(ts, []pingUnit{intruder}, nil, 1010) // cursor 2 is neutral (-1): visits 3
	if p.st[1].Intruded || p.st[2].Intruded || p.cursor != 3 {
		t.Fatalf("after step 2: %+v cursor %d", p.st, p.cursor)
	}
	p.step(ts, []pingUnit{intruder}, nil, 1020) // territory 3
	p.step(ts, []pingUnit{intruder}, nil, 5000) // territory 1 again: still intruded, stamp kept
	if p.st[0].Stamp != 1000 {
		t.Fatalf("stamp re-written: %d", p.st[0].Stamp)
	}
	if a := p.active(1000 + 60000); len(a) != 1 || a[0].Owner != 1 {
		t.Fatalf("active at 60000 ms: %+v", a)
	}
	if a := p.active(1000 + 60001); len(a) != 0 {
		t.Fatal("ping lasts < 60001 ms")
	}
	// Allied (status 4) and own-nation units do not intrude; neither do
	// kind 2/7, class 0/8/9 and dead units.
	rel := func(a, b int) int { return 4 }
	for _, u := range []pingUnit{
		{X: 50, Y: 50, Nation: 2, Class: 1, Field22: 4},
		{X: 50, Y: 50, Nation: 1, Class: 1},
		{X: 50, Y: 50, Nation: 2, Class: 8},
		{X: 50, Y: 50, Nation: 2, Class: 1, Dead: true},
	} {
		if pingIntruder(u, 1, nil) {
			t.Fatalf("intruder %+v", u)
		}
	}
	if pingIntruder(intruder, 1, rel) {
		t.Fatal("allied nation intrudes")
	}
	if !pingIntruder(pingUnit{Nation: 0, Class: 1}, 1, rel) {
		t.Fatal("a neutral unit skips the relation test")
	}
}

// The ping stamp follows the game clock, so a 2 ms and a 33 ms session
// detect the same intrusion within one visit of the territory list and keep
// the ping for the same 60 s.
func TestTerritoryPingFrameLength(t *testing.T) {
	ts := []pingTerr{pingRect(1, 0, 0, 100, 100), pingRect(1, 200, 0, 300, 100)}
	run := func(dt int) (stamp int64, activeAt70s bool, activeAt30s bool) {
		var p territoryPings
		var clock int64
		for clock < 70000 {
			clock += int64(dt)
			var us []pingUnit
			if clock >= 5000 { // the intruder stays: the flag holds, the ping ends at 60 s
				us = []pingUnit{{X: 50, Y: 50, Nation: 2, Class: 1}}
			}
			p.step(ts, us, nil, clock)
			if clock > 30000 && clock <= 30000+int64(dt) {
				activeAt30s = len(p.active(clock)) > 0
			}
		}
		return p.st[0].Stamp, len(p.active(clock)) > 0, activeAt30s
	}
	s2, a2, b2 := run(2)
	s33, a33, b33 := run(33)
	if s2 < 5000 || s2 > 5000+2*2 || s33 < 5000 || s33 > 5000+2*33 {
		t.Fatalf("stamps %d / %d", s2, s33)
	}
	if a2 || a33 || !b2 || !b33 {
		t.Fatalf("activity 2 ms %v %v, 33 ms %v %v", b2, a2, b33, a33)
	}
}

func TestUnitMarkerKind(t *testing.T) {
	allied := func(n int) bool { return n == 3 }
	cases := []struct {
		u       fogUnit
		hostile bool
		want    ui.MinimapUnitKind
		ok      bool
	}{
		{fogUnit{Recno: 5, Nation: 2}, true, ui.MinimapUnitRed, true},
		{fogUnit{Recno: 5, Nation: 2, Tier: 4}, true, ui.MinimapUnitEnemy, true},
		{fogUnit{Recno: 5, Nation: 2, Tier: 4, Class: 8, NoCrew: true}, true, ui.MinimapUnitWhite, true},
		{fogUnit{Recno: 5, Nation: 3, Tier: 4}, false, ui.MinimapUnitGreen, true},
		{fogUnit{Recno: 5, Nation: 4}, false, 0, false},
		{fogUnit{Recno: 5, Nation: 1, Class: 1}, false, ui.MinimapUnitBlue, true},
		{fogUnit{Recno: 5, Nation: 1, Class: 0}, false, ui.MinimapUnitWhite, true},
		{fogUnit{Recno: 5, Nation: 1, Tier: 3}, false, ui.MinimapUnitModel, true},
		{fogUnit{Recno: 5, Nation: 1, TypeCode: "Lahire"}, false, ui.MinimapUnitHero, true}, // named hero icon
		{fogUnit{Recno: 1, Nation: 2}, true, 0, false},                                      // the hero itself
		{fogUnit{Recno: 5, Nation: 2, Dead: true}, true, 0, false},
	}
	for i, c := range cases {
		k, ok := unitMarkerKind(c.u, 1, 1, c.hostile, allied)
		if ok != c.ok || (ok && k != c.want) {
			t.Fatalf("case %d: %v %v", i, k, ok)
		}
	}
}

// TestUnitMarkerIcon: the MAPICON names 0x70FBE0 draws per marker kind.
func TestUnitMarkerIcon(t *testing.T) {
	cases := []struct {
		u    fogUnit
		k    ui.MinimapUnitKind
		want string
	}{
		{fogUnit{Tier: 4}, ui.MinimapUnitEnemy, "!ENEMY"},
		{fogUnit{Tier: 3}, ui.MinimapUnitModel, "!capt"},
		{fogUnit{Class: 8}, ui.MinimapUnitModel, "!siege"},
		{fogUnit{TypeCode: "JOAN_OF_ARC"}, ui.MinimapUnitHero, "!joan_M"},
		{fogUnit{TypeCode: "Lahire", TaskP1: 1}, ui.MinimapUnitHero, "!lahi_H"},
		{fogUnit{TypeCode: "ORLEAN", Task: 7, TaskP1: 1}, ui.MinimapUnitHero, "!bast_M"},
		{fogUnit{}, ui.MinimapUnitBlue, ""},
	}
	for i, c := range cases {
		if got := unitMarkerIcon(c.u, c.k); got != c.want {
			t.Fatalf("case %d: %q want %q", i, got, c.want)
		}
	}
}

// The minimap ctor 0x70E1D0 starts at zoom 1; set_minimap_rotation reaches the model.
func TestMinimapDefaultZoomAndRotation(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	if ps.mm.zoom != 1 {
		t.Fatalf("default zoom %d", ps.mm.zoom)
	}
	if sc := ps.scriptHost(); sc != nil {
		sc.State().MinimapRotation = 6
		if m := h.model(ps, 33); m.Minimap.Rotation != 2 {
			t.Fatalf("rotation %d", m.Minimap.Rotation)
		}
	}
}
