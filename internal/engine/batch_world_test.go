package engine

import (
	"math"
	"testing"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
)

func TestM1BatchBridge(t *testing.T) {
	_, ps := bootPlay(t, 1, true)
	cb, m := ps.cb, ps.mp.script
	g := cb.structs.ByName("Castle Bridge")
	if g == nil || g.State != structure.GateClosed || len(g.NavPolys) == 0 {
		t.Fatal("missing closed bridge")
	}
	// S1L1_tactic.sce posts this order after the guard dialogue.
	m.State().Triggers = append(m.State().Triggers, gscript.UIEvent{Clock: m.Clock(), Kind: "GATE_TRIGGER", Args: []int{g.ID, 0}})
	cb.tickTriggers()
	if g.State != structure.GateOpening {
		t.Fatalf("bridge state %d", g.State)
	}
	cb.structs.Tick(cb.clock + 30000)
	cb.tickTriggers()
	if g.State != structure.GateOpen || len(g.NavPolys) != 0 {
		t.Fatalf("bridge state %d holds %d polygons", g.State, len(g.NavPolys))
	}
}

func TestM1BatchKnock(t *testing.T) {
	_, ps := bootPlay(t, 1, true)
	cb := ps.cb
	_, _, _, sound, device, _ := combatAudioRig(t)
	ps.audio = sound
	sound.Sys.Mixer().SetListener(ps.pos, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	var enemies []*cunit
	for _, rec := range cb.order {
		u := cb.units[rec]
		if !u.hero && u.act != nil && cb.alive(u) && cb.hostile(ps.heroCU(), u) && !cb.mounted(u) && cb.clip(u, "ATTACKED") != nil {
			enemies = append(enemies, u)
		}
	}
	if len(enemies) < 2 {
		t.Fatal("missing infantry")
	}
	a, b := enemies[0], enemies[1]
	cb.order = []int{a.rec, b.rec}
	a.act.pos = ps.pos
	b.act.pos = ps.pos
	b.act.pos[0] += 12
	cb.applyKnock(a, [2]float32{1, 0}, 3200, 1500)
	for n := 0; n < 150; n++ {
		cb.stepKnock(33)
		cb.stepHops(33)
		sound.Advance(33)
		if n == 0 && !b.knock.Active() {
			t.Fatal("first contact missing")
		}
	}
	if len(device.Starts) != 1 {
		t.Fatalf("expected one hurt sound, got %d", len(device.Starts))
	}
	for _, u := range []*cunit{a, b} {
		p := cb.pos(u)
		nav, st := ps.mp.navAt(p)
		x, y := st.ToLocal(p[0], p[1])
		if u.knock.Active() || u.hopping || math.Abs(float64(p[2]-nav.GroundHeight(x, y, ps.pos[2]))) > 0.1 {
			t.Fatalf("unit %d keeps reacting or left ground %v hop=%v knock=%v", u.rec, p, u.hop, u.knock)
		}
	}
}

func TestM1BatchFoothills(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	a := ps.mp.actors[0]
	nav := ps.mp.stage.Nav
	a.pos = ps.pos
	for i := 0; i < 5000; i++ {
		p := a.pos
		if nav.GlobalPolygon(p[0]+10, p[1], p[2]) == nil {
			ps.ai.slide(&aiEnt{act: a}, 0, 10)
			if nav.GlobalPolygon(a.pos[0], a.pos[1], a.pos[2]) == nil {
				t.Fatalf("dodge left walk mesh %v -> %v", p, a.pos)
			}
			return
		}
		a.pos[0] += 10
		a.pos[2] = nav.GroundHeight(a.pos[0], a.pos[1], p[2])
	}
	t.Fatal("no boundary")
}

func TestM1BatchWalkingHop(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	a := ps.mp.actors[0]
	u := ps.cb.get(int(a.recno))
	a.pos = ps.pos
	a.mover = &physics.Mover{Pos: a.pos, Speed: 1}
	goal := a.pos
	goal[0] += 100
	a.mover.Follow([][3]float32{a.pos, goal})
	ps.cb.launchVertical(u, 3)
	for i := 0; i < 30 && u.hopping; i++ {
		ps.mp.stepOrders(33)
		ps.cb.stepHops(33)
	}
	if u.hopping || math.Abs(float64(a.pos[2]-ps.pos[2])) > 0.1 {
		t.Fatalf("walker landed at %v, ground %v", a.pos, ps.pos)
	}
}
