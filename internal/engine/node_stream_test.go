package engine

import (
	"testing"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/ui"
	"joanofarc/internal/world"
)

// twoNodes is an S2L1w-like world: S2L1_2 spans x 0..16384, S2L1 16384..32768
// (both 16384 deep).
func twoNodes() (*world.Stage, *world.Stage) {
	a := &world.Stage{Origin: [2]float32{0, 0}, Size: [2]float32{16384, 16384}}
	b := &world.Stage{Origin: [2]float32{16384, 0}, Size: [2]float32{16384, 16384}}
	return a, b
}

func TestNodeStreamHysteresisEdges(t *testing.T) {
	a, _ := twoNodes()
	cases := []struct {
		name   string
		loaded bool
		c      [3]float32
		want   bool
	}{
		{"load edge inclusive", false, [3]float32{-8000, 100, 0}, true},
		{"just outside load", false, [3]float32{-8001, 100, 0}, false},
		{"keep edge inclusive", true, [3]float32{-16000, 100, 0}, true},
		{"just outside keep", true, [3]float32{-16001, 100, 0}, false},
		{"unloaded inside keep only", false, [3]float32{-12000, 100, 0}, false},
		{"z load edge", false, [3]float32{100, 100, 13000}, true},
		{"z past load", false, [3]float32{100, 100, 13001}, false},
		{"z keep edge", true, [3]float32{100, 100, -21000}, true},
		{"z past keep", true, [3]float32{100, 100, -21001}, false},
	}
	for _, tc := range cases {
		s := newNodeStream([]*world.Stage{a})
		if tc.loaded {
			s.nodes[0].state = nodeLoaded
		}
		changeWant := tc.want != tc.loaded
		if got := s.wouldChange(tc.c); got != changeWant {
			t.Errorf("%s: wouldChange = %v, want %v", tc.name, got, changeWant)
		}
		if got := s.apply(tc.c); got != changeWant {
			t.Errorf("%s: apply changed = %v, want %v", tc.name, got, changeWant)
		}
		if got := s.loaded(a); got != tc.want {
			t.Errorf("%s: loaded = %v, want %v", tc.name, got, tc.want)
		}
		if s.wouldChange(tc.c) {
			t.Errorf("%s: a second stream at the same centre still changes", tc.name)
		}
	}
}

func TestNodeStreamTransitionLoadUnload(t *testing.T) {
	a, b := twoNodes()
	s := newNodeStream([]*world.Stage{a, b})
	var unloaded []*world.Stage
	s.onUnload = func(st *world.Stage) { unloaded = append(unloaded, st) }
	s.seed([3]float32{30000, 8000, 0}) // deep in S2L1: load box 22000..38000
	if s.loaded(a) || !s.loaded(b) {
		t.Fatalf("seed: a=%v b=%v, want only b", s.loaded(a), s.loaded(b))
	}
	s.apply([3]float32{24000, 8000, 0}) // x < 16384 + 8000: both
	if !s.loaded(a) || !s.loaded(b) {
		t.Fatalf("near the border: a=%v b=%v, want both", s.loaded(a), s.loaded(b))
	}
	s.apply([3]float32{32000, 8000, 0}) // keep box 16000..: a still kept
	if !s.loaded(a) {
		t.Fatal("a dropped inside the keep box")
	}
	s.apply([3]float32{32500, 8000, 0}) // keep box 16500..: a leaves
	if s.loaded(a) || !s.loaded(b) || len(unloaded) != 1 || unloaded[0] != a {
		t.Fatalf("away: a=%v b=%v unloaded=%v", s.loaded(a), s.loaded(b), unloaded)
	}
}

func TestNodeStreamDeferredBehindTicker(t *testing.T) {
	a, b := twoNodes()
	s := newNodeStream([]*world.Stage{a, b})
	s.seed([3]float32{30000, 8000, 0})
	var posted []gscript.SMSNotice
	s.notice = func(n gscript.SMSNotice) { posted = append(posted, n) }
	held := false
	s.held = func() bool { return held }

	c := [3]float32{20000, 8000, 0}
	s.frame(c, false)
	if !s.pending || s.loaded(a) {
		t.Fatalf("first frame: pending=%v a=%v, want pending and not loaded", s.pending, s.loaded(a))
	}
	if len(posted) != 1 || posted[0].Row != ui.SMSLoading || posted[0].Kind != 1 || posted[0].Flag != 0 || posted[0].Retext {
		t.Fatalf("row 13 post = %+v", posted)
	}
	s.frame(c, false)
	s.frame(c, false)
	if s.loaded(a) || len(posted) != 1 {
		t.Fatalf("waiting: a=%v posts=%d, want still waiting", s.loaded(a), len(posted))
	}
	held = true
	s.frame(c, false)
	if !s.loaded(a) || s.pending {
		t.Fatalf("ticker held: a=%v pending=%v", s.loaded(a), s.pending)
	}
	if len(posted) != 2 || posted[1].Row != ui.SMSLoaded || !posted[1].Retext {
		t.Fatalf("row 14 post = %+v", posted)
	}
	s.frame(c, false)
	if len(posted) != 2 {
		t.Fatal("a settled stream posts again")
	}
}

func TestNodeStreamCutSceneLoadsAtOnce(t *testing.T) {
	a, b := twoNodes()
	s := newNodeStream([]*world.Stage{a, b})
	s.seed([3]float32{30000, 8000, 0})
	posts := 0
	s.notice = func(gscript.SMSNotice) { posts++ }
	s.held = func() bool { return false }
	s.frame([3]float32{20000, 8000, 0}, true)
	if !s.loaded(a) || !s.afterCut || posts != 0 {
		t.Fatalf("cut scene: a=%v afterCut=%v posts=%d", s.loaded(a), s.afterCut, posts)
	}
	// The first frame after the cut scene streams at once too.
	s.frame([3]float32{-1000, 8000, 0}, false) // keep box max 15000 < 16384
	if s.loaded(b) || s.afterCut || posts != 0 {
		t.Fatalf("after cut: b=%v afterCut=%v posts=%d", s.loaded(b), s.afterCut, posts)
	}
}

func TestNodeStreamFocusFollowsSwitchAndRelink(t *testing.T) {
	a, b := twoNodes()
	s := newNodeStream([]*world.Stage{a, b})
	s.controlled = func() int32 { return 5 }
	s.seed([3]float32{16000, 8000, 0})
	na, nb := s.node(a), s.node(b)
	if na.focus != 5 || nb.focus != 5 {
		t.Fatalf("load focus = %d, %d, want the controlled unit 5", na.focus, nb.focus)
	}
	s.switchFocus(9, [3]float32{1000, 1000, 0})
	if na.focus != 9 || nb.focus != 5 {
		t.Fatalf("switch focus = %d, %d, want 9 on a only", na.focus, nb.focus)
	}
	// Unit 9 walks into b: b's set follows it (a's focus was 9).
	if n := s.link(9, [3]float32{20000, 1000, 0}); n != nb {
		t.Fatal("relink did not move to b")
	}
	if nb.focus != 9 {
		t.Fatalf("relink focus = %d, want 9", nb.focus)
	}
	// Outside every box the unit keeps its node.
	if n := s.link(9, [3]float32{40000, 1000, 0}); n != nb {
		t.Fatal("link is not sticky")
	}
	if n := s.link(77, [3]float32{40000, 1000, 0}); n != nil {
		t.Fatal("a never linked unit outside every box has a node")
	}
	// Unloading drops the set (0x449780).
	s.apply([3]float32{60000, 8000, 0})
	if na.focus != 0 || nb.focus != 0 {
		t.Fatalf("unloaded focus = %d, %d", na.focus, nb.focus)
	}
}

func TestNodeStreamUnloadClearsBodies(t *testing.T) {
	nav := &world.NavMesh{}
	st := &world.Stage{Size: [2]float32{16384, 16384}, Nav: nav}
	act := &missionActor{recno: 3, bodyNav: nav, bodyPoly: &world.NavPoly{}, bodySeeded: true}
	mp := &missionPreview{stage: st, actors: []*missionActor{act}}
	cb := &combatSim{units: map[int]*cunit{1: {bodyNav: nav, bodyPoly: &world.NavPoly{}, bodyPlaced: true}}}
	s := newNodeStream([]*world.Stage{st})
	s.onUnload = func(st *world.Stage) {
		mp.clearBodiesOn(st.Nav)
		cb.clearBodiesOn(st.Nav)
	}
	mp.stream = s
	s.seed([3]float32{100, 100, 0})
	if got, _ := mp.navAt([3]float32{100, 100, 0}); got != nav {
		t.Fatal("loaded stage has no mesh")
	}
	s.apply([3]float32{60000, 100, 0})
	if act.bodyPoly != nil || act.bodyNav != nil || act.bodySeeded {
		t.Fatal("actor body kept its polygon")
	}
	if u := cb.units[1]; u.bodyPoly != nil || u.bodyNav != nil || u.bodyPlaced {
		t.Fatal("combat body kept its polygon")
	}
	if got, _ := mp.navAt([3]float32{100, 100, 0}); got != nil {
		t.Fatal("unloaded stage still has a mesh")
	}
}

// The deferred load waits for the ticker, whose slide runs on the real dt:
// 2 ms and 33 ms frames load within two 33 ms frames of each other (the
// ticker starts its slide on the frame after the push and the hold is seen
// on the frame after it begins).
func TestNodeStreamTickerFrameLengthIndependent(t *testing.T) {
	loadAt := func(dt int) int {
		a, b := twoNodes()
		s := newNodeStream([]*world.Stage{a, b})
		s.seed([3]float32{30000, 8000, 0})
		var tk ui.SMSTicker
		s.held = tk.Holding
		s.notice = func(n gscript.SMSNotice) {
			if n.Retext {
				tk.SetHeadText("Map loaded.")
				return
			}
			tk.Push("Loading map...", n.Kind, n.Flag)
		}
		tk.Measure = func(string) int { return 120 }
		for ms := 0; ms < 5000; ms += dt {
			s.frame([3]float32{20000, 8000, 0}, false)
			if s.loaded(a) {
				if tk.Head() != "Map loaded." {
					t.Fatalf("dt %d: head %q", dt, tk.Head())
				}
				return ms
			}
			tk.Advance(dt)
		}
		t.Fatalf("dt %d: never loaded", dt)
		return 0
	}
	fine, coarse := loadAt(2), loadAt(33)
	if d := fine - coarse; d > 66 || d < -66 {
		t.Fatalf("load at %d ms (2 ms frames) vs %d ms (33 ms frames)", fine, coarse)
	}
}

func TestStreamTickerGateWaitsForPush(t *testing.T) {
	a, b := twoNodes()
	s := newNodeStream([]*world.Stage{a, b})
	hud := &hudRuntime{}
	ps := &playSession{mp: &missionPreview{stream: s}}
	ps.wireStreamTicker(nil, hud)
	if s.held() {
		t.Fatal("empty ticker holds")
	}
	hud.sms.Push("Loading map...", 1, 0)
	for i := 0; i < 60 && !hud.sms.Holding(); i++ {
		hud.sms.Advance(33)
	}
	if !s.held() {
		t.Fatal("held line not seen")
	}
	hud.sms.SetHeadText("Map loaded.")
	if hud.sms.Head() != "Map loaded." || !hud.sms.Holding() {
		t.Fatal("retext changed the ticker state")
	}
}

// Scenario 1 has one node: it is loaded from the start, stays loaded, posts
// no ticker line and every actor is on it, as before streaming.
func TestStreamScenario1SingleNodeUnchanged(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	s := ps.mp.stream
	if s == nil || len(s.nodes) != 1 || s.nodes[0].stage != ps.mp.stage {
		t.Fatal("scenario 1 stream is not its single node")
	}
	if got, _ := ps.mp.navAt(ps.pos); !s.loaded(ps.mp.stage) || got != ps.mp.stage.Nav {
		t.Fatal("scenario 1 node not loaded at start")
	}
	runTicks(ps, 90)
	if !s.loaded(ps.mp.stage) || s.pending {
		t.Fatal("scenario 1 node streamed")
	}
	for _, n := range ps.mp.script.State().Notices {
		if n.Table == "" && (n.Row == ui.SMSLoading || n.Row == ui.SMSLoaded) {
			t.Fatalf("scenario 1 posted map loading row %d", n.Row)
		}
	}
	if ps.ai != nil {
		for _, en := range ps.ai.ents {
			if en.act != nil && ps.ai.sectorOf(en) != ps.mp.stage {
				t.Fatalf("unit %d not on the single node", en.act.recno)
			}
		}
	}
}

// Scenario 2 has two nodes; the start stream follows the 8000 load box
// around the hero.
func TestStreamScenario2SeedsAroundHero(t *testing.T) {
	_, ps := bootPlay(t, 2, true)
	s := ps.mp.stream
	if s == nil || len(s.nodes) != 2 {
		t.Fatalf("scenario 2 stream has %v nodes", s)
	}
	hero := ps.mp.worldPoint(ps.pos)
	load := streamCube(hero, streamLoadHalf)
	for _, n := range s.nodes {
		if got, want := n.state == nodeLoaded, n.box.overlaps(load); got != want {
			t.Errorf("%s loaded=%v, want %v (hero %v)", n.stage.Node.Name, got, want, hero)
		}
	}
	if !s.loaded(ps.mp.stage) {
		t.Fatal("the stage in play is not loaded")
	}
}
