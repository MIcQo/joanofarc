package engine

import (
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/animation"
	meshfmt "joanofarc/internal/format/mesh"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

func structGate(id int, x float32) *structure.Structure {
	p := &structure.Proto{Class: structure.ClassGate, HP: 1500, Width: 10, Height: 240, NeedCollision: true,
		Levels: []resources.ObjectLevel{{Margin: 0, Kind: 1}}}
	g := structure.New(id, p, [3]float32{x, 0, 0}, 0, 0)
	// The .pro Box3d of the gate model (first-show shape, 0x4227C0).
	g.HitShape = physics.Shape{Kind: physics.ShapeBox, Min: [3]float32{-5, -120, 0}, Max: [3]float32{5, 120, 300}}
	return g
}

func structSwing(a *cunit) {
	hs := &animation.HitScript{}
	hs.StartTime, hs.EndTime, hs.Range = 0, 1000, 60
	hs.StartHorizontalAngle, hs.EndHorizontalAngle = -45, 45
	a.sw, a.action = &swing{action: 0x1C, hit: hs, dmg: 2, done: map[int]bool{}}, 0x1C
}

func TestMeleeDamagesGateOnlyForLahireAndRams(t *testing.T) {
	cb, a, _ := synthetic(t)
	g := structGate(1, 100)
	cb.structs = structure.NewSet()
	cb.structs.Add(g)

	structSwing(a) // ordinary soldier 50 units in front of the gate
	cb.tick(33)
	if g.HP != 1500 || !g.Attacked {
		t.Fatalf("foot soldier: hp %d attacked %v", g.HP, g.Attacked)
	}
	a.code = "LAHIRE"
	structSwing(a)
	cb.tick(33)
	d := cb.dc.MeleePower(cb.fighter(a, 2)) * 0.5 * 3
	want := int32(1500 - float64(d)) // ftol truncation
	if g.HP != want || cb.StructHits != 1 {
		t.Fatalf("LAHIRE: hp %d want %d (hits %d)", g.HP, want, cb.StructHits)
	}
	// Too far: outside the footprint margin (range 60 + weapon 0).
	a.act.pos = [3]float32{-200, 0, 0}
	structSwing(a)
	cb.tick(33)
	if g.HP != want {
		t.Fatalf("out of reach damaged the gate: %d", g.HP)
	}
}

func TestGatewayBlockedByHorsesNotFoot(t *testing.T) {
	cb, a, _ := synthetic(t)
	g := structGate(1, 100)
	cb.structs = structure.NewSet()
	cb.structs.GatewayBlocked = cb.gatewayBlocked
	cb.structs.Add(g)
	if cb.gatewayBlocked(g) {
		t.Fatal("foot soldiers block the gateway")
	}
	a.special = "HORSE"
	if !cb.gatewayBlocked(g) {
		t.Fatal("a horse 50 units away does not block")
	}
	a.act.pos = [3]float32{450, 0, 0}
	if cb.gatewayBlocked(g) {
		t.Fatal("a horse 350 units away blocks")
	}
}

// TestStructureTickFrameLength: the gate cycle on the combat clock gives the
// same states at 2 ms and 33 ms frames at sample times away from the
// thresholds.
func TestStructureTickFrameLength(t *testing.T) {
	run := func(dt int) []structure.GateState {
		cb, _, _ := synthetic(t)
		g := structGate(1, 100)
		cb.structs = structure.NewSet()
		cb.structs.ClipMs = func(*structure.Structure, string) uint32 { return 1200 }
		cb.structs.Add(g)
		var got []structure.GateState
		cb.structs.Order(g)
		for _, until := range []int{600, 1500, 1500, 2300, 4000} {
			for int(cb.clock) < until {
				cb.tick(min(dt, until-int(cb.clock)))
			}
			got = append(got, g.State)
			if g.State == structure.GateOpen {
				cb.structs.Clock = cb.clock
				cb.structs.Order(g)
			}
		}
		return got
	}
	a, b := run(2), run(33)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("2 ms %v vs 33 ms %v", a, b)
		}
	}
	if a[0] != structure.GateOpening || a[1] != structure.GateOpen || a[4] != structure.GateClosed {
		t.Fatalf("states %v", a)
	}
}

// TestArrowStopsAtGateFrameLength: an arrow shot at a unit behind a closed
// gate hits the gate (event 0x40, ranged power x0.5) at 2 ms and 33 ms frames
// alike; the segment, not the step end point, is tested.
func TestArrowStopsAtGateFrameLength(t *testing.T) {
	run := func(dt int) (int32, int, int) {
		cb, a, v := synthetic(t)
		cb.arw = resources.ProjectileParams{TL: 30000, M: 0.1, FC: 15, GL: 1, ZE: 20}
		a.ranged, a.dex = 100, 4
		v.act.pos = [3]float32{300, 0, 0}
		g := structGate(1, 200) // 10 units thick, between shooter (50) and target (300)
		cb.structs = structure.NewSet()
		cb.structs.Add(g)
		if !cb.shoot(a.rec, v.rec) {
			t.Fatal("shoot refused")
		}
		for ms := 0; ms < 3000 && len(cb.shots) > 0; ms += dt {
			cb.tick(dt)
		}
		return g.HP, cb.ArrowHits, cb.StructHits
	}
	hp2, ah2, sh2 := run(2)
	hp33, ah33, sh33 := run(33)
	if hp2 != hp33 || ah2 != ah33 || sh2 != sh33 {
		t.Fatalf("2 ms (hp %d arrows %d struct %d) vs 33 ms (hp %d arrows %d struct %d)", hp2, ah2, sh2, hp33, ah33, sh33)
	}
	if sh2 != 1 || ah2 != 0 || hp2 >= 1500 {
		t.Fatalf("arrow did not stop at the gate: hp %d unit hits %d struct hits %d", hp2, ah2, sh2)
	}
	// An open gate lets the arrow through [C: 0x48C4D0, 0x48D4B0 (param 0 branch)].
	cb, a, v := synthetic(t)
	cb.arw = resources.ProjectileParams{TL: 30000, M: 0.1, FC: 15, GL: 1, ZE: 20}
	a.ranged, a.dex = 100, 4
	v.act.pos = [3]float32{300, 0, 0}
	g := structGate(1, 200)
	g.State = structure.GateOpen
	cb.structs = structure.NewSet()
	cb.structs.Add(g)
	cb.shoot(a.rec, v.rec)
	for i := 0; i < 90 && len(cb.shots) > 0; i++ {
		cb.tick(33)
	}
	if cb.ArrowHits != 1 || g.HP != 1500 {
		t.Fatalf("open gate: unit hits %d gate hp %d", cb.ArrowHits, g.HP)
	}
}

// TestBuildStructuresShipped: the structures of a shipped mission take the
// item recnos of the mission build and their HP and levels from the .pro.
func TestBuildStructuresShipped(t *testing.T) {
	t.Parallel()
	fsys := dataFS(t)
	counts := map[int]int{}
	for _, n := range []int{2, 4, 5, 6, 7, 8} {
		w, err := world.LoadMission(fsys, n)
		if err != nil {
			t.Fatal(err)
		}
		set := buildStructures(fsys, w)
		objs, _, _ := stageObjectItems(fsys, w)
		for _, s := range set.All() {
			o := objs[s.ID-1]
			if o.build != s.ID || int(o.spec.Class) != s.Proto.Class {
				t.Fatalf("mission %d: structure %d does not match the build item %+v", n, s.ID, o.spec)
			}
			if s.HP != int32(o.ty.Proto.HP) && s.Proto.Class != structure.ClassBox && s.Proto.Class != structure.ClassKeg {
				t.Fatalf("mission %d: %s hp %d", n, s.Name, s.HP)
			}
			if s.Level != len(o.ty.Proto.Levels) {
				t.Fatalf("mission %d: %s level %d", n, s.Name, s.Level)
			}
			counts[s.Proto.Class]++
		}
	}
	if counts[structure.ClassGate] == 0 || counts[structure.ClassBox] == 0 {
		t.Fatalf("no gates or boxes in missions 2, 4, 5: %v", counts)
	}
	t.Logf("structures by class: %v", counts)
}

// TestPlaySessionSharesStructures: the structures exist before the script's
// init{} and the combat sim and the script host share one set.
func TestPlaySessionSharesStructures(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, true)
	sc := ps.mp.script
	if sc == nil || sc.unitsHost.structs == nil || ps.cb.structs != sc.unitsHost.structs {
		t.Fatal("structures not shared between the script host and combat")
	}
	var h gscript.Host = sc
	sh, ok := h.(gscript.StructureHost)
	if !ok {
		t.Fatal("the script host is not a StructureHost")
	}
	all := ps.cb.structs.All()
	if len(all) == 0 {
		t.Fatal("mission 2 has no structures")
	}
	if s := all[0]; sh.Structure(s.ID) != s {
		t.Fatal("Structure(id) mismatch")
	}
}

// TestStructClipLengthsFollowLevelModel: 0x48A070 reads the clip on the
// item's current model (+0x86), so a level with its own ModelName times its
// clip from that model's .am2, not the base model's.
func TestStructClipLengthsFollowLevelModel(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, ms float32) {
		b, err := meshfmt.MarshalAM2(&meshfmt.AM2{Clips: []meshfmt.AM2Clip{{Name: "break", StartMs: 0, EndMs: ms}}, TotalMs: ms})
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "item", "box", "anim")
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, name+".am2"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("base", 500)
	write("broken", 1200)
	vf, err := vfs.OpenDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := &structure.Proto{Class: structure.ClassBox, Dir: "item/box", Model: "base.smo",
		Levels: []resources.ObjectLevel{{Kind: 2, Model: "broken.smo", Anim: "break"}, {Kind: 0, Anim: "break"}}}
	s := structure.New(1, p, [3]float32{}, 0, 0)
	clip := structClipLengths(vf)
	s.Level = 1 // level 1 uses ModelName "broken"
	if ms := clip(s, "break"); ms != 1200 {
		t.Fatalf("level-1 clip %d ms, want the level model's 1200", ms)
	}
	s.Level = 0
	if ms := clip(s, "break"); ms != 500 {
		t.Fatalf("level-0 clip %d ms, want the base model's 500", ms)
	}
}
