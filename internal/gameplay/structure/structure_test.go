package structure

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
)

func gateProto() *Proto {
	return &Proto{Class: ClassGate, Struction: StructWoodDoor, HP: 1500, Model: "broken.am1", Width: 10, Height: 240,
		Levels: []resources.ObjectLevel{{Margin: 0, Kind: 2, Model: "wood_door.am1", Anim: "default"}},
		Sound:  "GATE", Sound2: "LA_HIRE_WOODDOOR", Sound3: "BREAKDOOR",
		Effect1: resources.ObjectEmitter{Name: "Door_broke_dust"}, Effect2: resources.ObjectEmitter{Name: "hitdoor", X: 60, Z: 60}}
}

func always(*Structure, int) bool { return true }

func lahire(power float32) *Attacker {
	return &Attacker{ID: 7, Nation: 2, Valid: true, Lahire: true, MeleePower: power, RangedPower: power, Reach: always}
}

func TestFadeDurations(t *testing.T) {
	for _, c := range []struct {
		rate float32
		ms   float64
	}{{RateGate, 3333.33}, {RateObstacle, 5000}, {RateBox, 2000}} {
		if got := FadeMs(c.rate); math.Abs(got-c.ms) > 0.5 {
			t.Errorf("FadeMs(%v) = %v, want %v", c.rate, got, c.ms)
		}
	}
	f := Fade{Active: true, Start: 100, Rate: RateGate}
	if f.Done(100+3333) || !f.Done(100+3334) {
		t.Error("gate fade must finish strictly after 3333.33 ms")
	}
	if !(Fade{Active: true}).Done(0) {
		t.Error("rate 0 is done at once")
	}
}

func TestApplyHPTruncates(t *testing.T) {
	if got := applyHP(100, 2.75); got != 97 {
		t.Errorf("applyHP = %d, want 97 (truncation)", got)
	}
	if got := applyHP(3, 10); got != 0 {
		t.Errorf("applyHP clamps at 0, got %d", got)
	}
}

func TestGateMeleeRules(t *testing.T) {
	st := NewSet()
	g := New(1, gateProto(), [3]float32{}, 0, 0)
	st.Add(g)

	// Ordinary infantry cannot damage a gate, but the attack is still noted.
	foot := &Attacker{Nation: 2, Valid: true, MeleePower: 100, Reach: always}
	if r := st.Post(g, Event{Kind: EvMelee, Sub: 1, Att: foot}); r.Damage != 0 || g.HP != 1500 || !g.Attacked {
		t.Fatalf("foot soldier: dmg %v hp %d attacked %v", r.Damage, g.HP, g.Attacked)
	}
	// LAHIRE: power*0.5*3.
	r := st.Post(g, Event{Kind: EvMelee, Sub: 1, Att: lahire(100)})
	if r.Damage != 150 || g.HP != 1350 {
		t.Fatalf("LAHIRE: dmg %v hp %d", r.Damage, g.HP)
	}
	if len(r.Sounds) != 1 || r.Sounds[0] != "LA_HIRE_WOODDOOR" || r.Effects != 2 {
		t.Errorf("LAHIRE hit: sounds %v effects %d", r.Sounds, r.Effects)
	}
	// Battering ram: power*0.5.
	ram := &Attacker{Nation: 2, Valid: true, BodyShape: BodyShapeRam, MeleePower: 100, Reach: always}
	if r := st.Post(g, Event{Kind: EvMelee, Sub: 1, Att: ram}); r.Damage != 50 || g.HP != 1300 {
		t.Fatalf("ram: dmg %v hp %d", r.Damage, g.HP)
	}
	// Out of reach (mode 1) does nothing.
	far := &Attacker{Nation: 2, BodyShape: BodyShapeRam, MeleePower: 100, Reach: func(_ *Structure, m int) bool { return m != 1 }}
	if st.Post(g, Event{Kind: EvMelee, Sub: 1, Att: far}); g.HP != 1300 {
		t.Fatal("reach mode 1 refused, yet damage")
	}
	// Invulnerable or not closed: no damage of any kind.
	g.Invulnerable = true
	st.Post(g, Event{Kind: EvSiege, Sub: 2, ProjDamage: 500})
	g.Invulnerable = false
	g.State = GateOpen
	st.Post(g, Event{Kind: EvArrow, Sub: 1, Att: ram})
	st.Post(g, Event{Kind: EvSiege, Sub: 2, ProjDamage: 500})
	if g.HP != 1300 {
		t.Fatalf("invulnerable/open gate took damage: hp %d", g.HP)
	}
	g.State = GateClosed
	// Siege to 0: one level step (kind 2: fade 3333 ms), destroyed sound, blockers off.
	r = st.Post(g, Event{Kind: EvSiege, Sub: 2, ProjDamage: 5000})
	if !r.Stepped || g.Level != 0 || !r.Destroyed || g.Blockers || !g.Fade.Active || g.Fade.Rate != RateGate {
		t.Fatalf("destroy: %+v level %d blockers %v fade %+v", r, g.Level, g.Blockers, g.Fade)
	}
	if g.Model() != "broken.am1" {
		t.Errorf("level 0 model = %q", g.Model())
	}
}

func TestOneStepPerHit(t *testing.T) {
	p := &Proto{Class: ClassObstacle, HP: 100, Model: "base", Levels: []resources.ObjectLevel{
		{Margin: 0, Kind: 1, Model: "l1"}, {Margin: 50, Kind: 1, Model: "l2"}}}
	st := NewSet()
	o := New(1, p, [3]float32{}, 0, 0)
	st.Add(o)
	r := st.Post(o, Event{Kind: EvSiege, Sub: 2, ProjDamage: 100})
	if o.HP != 0 || o.Level != 1 || !r.Stepped || r.Destroyed {
		t.Fatalf("one step only: hp %d level %d %+v", o.HP, o.Level, r)
	}
	r = st.Post(o, Event{Kind: EvSiege, Sub: 2, ProjDamage: 1})
	if o.Level != 0 || !r.Destroyed || !o.NavRemoved || !o.CollisionOff {
		t.Fatalf("second hit: level %d %+v", o.Level, r)
	}
	// Zero damage or level 0: nothing.
	if r := st.Post(o, Event{Kind: EvSiege, Sub: 2, ProjDamage: 10}); r.Stepped {
		t.Fatal("level 0 stepped")
	}
}

func TestObstacleLahireOnlyAndTrunkMargin(t *testing.T) {
	// TreeTrunk01: HP 10, one level with LevelMargin -1 (signed compare: the
	// clamped HP never reaches -1, so the trunk never falls).
	p := &Proto{Class: ClassObstacle, Struction: StructTrunk, HP: 10, Levels: []resources.ObjectLevel{{Margin: -1, Kind: 0, Anim: "f_broken"}},
		Effect1: resources.ObjectEmitter{Name: "a"}, Effect2: resources.ObjectEmitter{Name: "b"}}
	st := NewSet()
	o := New(1, p, [3]float32{}, 0, 0)
	st.Add(o)
	foot := &Attacker{Nation: 2, MeleePower: 100, RangedPower: 100, Reach: always}
	if st.Post(o, Event{Kind: EvMelee, Sub: 1, Att: foot}); o.HP != 10 {
		t.Fatal("non-LAHIRE melee hurt an obstacle")
	}
	r := st.Post(o, Event{Kind: EvMelee, Sub: 1, Att: lahire(100)})
	if r.Damage != 50 || o.HP != 0 || o.Level != 1 || r.Stepped || r.Effects != 3 {
		t.Fatalf("LAHIRE on trunk: %+v hp %d level %d", r, o.HP, o.Level)
	}
	// Arrows work on obstacles.
	o.HP = 10
	if r := st.Post(o, Event{Kind: EvArrow, Sub: 1, Att: foot}); r.Damage != 50 || r.Effects != 0 {
		t.Fatalf("arrow: %+v", r)
	}
}

func TestHouseSiegeOnly(t *testing.T) {
	p := &Proto{Class: ClassHouse, HP: 10, Levels: []resources.ObjectLevel{{Margin: -1, Kind: 1, Model: "burning"}, {Margin: 0, Kind: 1, Model: "house01"}}}
	st := NewSet()
	h := New(1, p, [3]float32{}, 0, 0)
	st.Add(h)
	st.Post(h, Event{Kind: EvMelee, Sub: 1, Att: lahire(100)})
	st.Post(h, Event{Kind: EvArrow, Sub: 1, Att: lahire(100)})
	st.Post(h, Event{Kind: EvFire, Sub: 1, Att: lahire(100)})
	if h.HP != 10 {
		t.Fatal("house damaged by a non-siege event")
	}
	if r := st.Post(h, Event{Kind: EvSiege, Sub: 2, ProjDamage: 20}); h.Level != 1 || h.Model() != "burning" || !r.Stepped {
		t.Fatalf("siege: level %d model %q", h.Level, h.Model())
	}
}

func towerProto() *Proto {
	return &Proto{Class: ClassWall, Struction: StructTower, HP: 1000, Levels: []resources.ObjectLevel{{Margin: 0, Kind: 1, Model: "tower.smo"}},
		Sound3: "BREAKTOWER"}
}

func TestWallRulesAndTowerFire(t *testing.T) {
	st := NewSet()
	w := New(1, towerProto(), [3]float32{}, 0, 0)
	st.Add(w)
	if st.Post(w, Event{Kind: EvMelee, Sub: 1, Att: lahire(100)}); w.HP != 1000 {
		t.Fatal("LAHIRE must not break walls")
	}
	if st.Post(w, Event{Kind: EvFire, Sub: 1, Att: lahire(100)}); w.HP != 1000 {
		t.Fatal("fire arrows hurt walls outside mission 4")
	}
	ram := &Attacker{BodyShape: BodyShapeRam, MeleePower: 200, Reach: always}
	if r := st.Post(w, Event{Kind: EvMelee, Sub: 1, Att: ram}); w.HP != 900 || r.FireStarted {
		t.Fatalf("ram: hp %d", w.HP)
	}
	r := st.Post(w, Event{Kind: EvSiege, Sub: 2, ProjDamage: 401})
	if w.HP != 499 || !r.FireStarted || !w.Fire {
		t.Fatalf("below 50%%: hp %d fire %v", w.HP, w.Fire)
	}
	// Destroy: kind 1 keeps a ghost fading at -0.3.
	r = st.Post(w, Event{Kind: EvSiege, Sub: 2, ProjDamage: 1000})
	if !r.Destroyed || w.GhostLevel != 1 || len(r.Sounds) != 1 || r.Sounds[0] != "BREAKTOWER" {
		t.Fatalf("destroy: %+v ghost %d", r, w.GhostLevel)
	}
	// A tower at HP 0 never gets the fire; mission 4 never.
	st2 := NewSet()
	st2.MissionID = 4
	w2 := New(1, towerProto(), [3]float32{}, 0, 0)
	st2.Add(w2)
	if st2.Post(w2, Event{Kind: EvFire, Sub: 1, Att: lahire(1000)}); w2.HP != 500 || w2.Fire {
		t.Fatalf("mission 4: fire arrows damage (hp %d) and no tower fire (%v)", w2.HP, w2.Fire)
	}
	st3 := NewSet()
	w3 := New(1, towerProto(), [3]float32{}, 0, 0)
	st3.Add(w3)
	if st3.Post(w3, Event{Kind: EvSiege, Sub: 2, ProjDamage: 5000}); w3.Fire {
		t.Fatal("tower at HP 0 got the fire")
	}
	w.Invulnerable = true
	w.HP = 300
	if st.Post(w, Event{Kind: EvSiege, Sub: 2, ProjDamage: 100}); w.HP != 300 {
		t.Fatal("invulnerable wall damaged")
	}
}

func boxProto() *Proto {
	return &Proto{Class: ClassBox, Levels: []resources.ObjectLevel{{Kind: 0, Anim: "break"}}, Sound: "BREAKBOX"}
}

func TestBoxHeroNationAndDrop(t *testing.T) {
	st := NewSet()
	st.HeroNation = 2
	b := New(1, boxProto(), [3]float32{}, 0, 0)
	b.Content = 33
	st.Add(b)
	drops := 0
	st.Drop = func(*Structure) { drops++ }
	enemy := &Attacker{Nation: 3, Valid: true, Reach: always}
	if st.Post(b, Event{Kind: EvMelee, Sub: 1, Att: enemy}); b.Level != 1 {
		t.Fatal("an enemy broke a box")
	}
	r := st.Post(b, Event{Kind: EvMelee, Sub: 1, Att: &Attacker{Nation: 2, Valid: true, Reach: always}})
	if b.Level != 0 || !r.Dropped || drops != 1 || !b.CollisionOff || len(r.Sounds) != 1 {
		t.Fatalf("hero break: %+v level %d", r, b.Level)
	}
	st.Post(b, Event{Kind: EvSiege, Sub: 2, ProjDamage: 10})
	if drops != 1 {
		t.Fatal("content dropped twice")
	}
	// OpenWithInteract boxes ignore hits and open on interact.
	p := boxProto()
	p.OpenWithInteract = true
	b2 := New(2, p, [3]float32{}, 0, 0)
	st.Add(b2)
	st.Post(b2, Event{Kind: EvMelee, Sub: 1, Att: &Attacker{Nation: 2, Valid: true, Reach: always}})
	if b2.Level != 1 {
		t.Fatal("OpenWithInteract box broken by melee")
	}
	if st.Post(b2, Event{Kind: EvInteract, Sub: 1}); b2.Level != 0 {
		t.Fatal("interact did not open the box")
	}
	// 0x48BA00: box +0xC8 (the .pro NeedKey, 0x489FB0) != 0 refuses it.
	p3 := boxProto()
	p3.OpenWithInteract, p3.NeedKey = true, 1
	b3 := New(3, p3, [3]float32{}, 0, 0)
	st.Add(b3)
	if st.Post(b3, Event{Kind: EvInteract, Sub: 1}); b3.Level != 1 || b3.Opening {
		t.Fatal("a NeedKey box opened by interaction")
	}
}

// runFrames advances the set from its clock to end in steps of dt.
func runFrames(st *Set, end uint32, dt uint32, sample map[uint32]func()) {
	for st.Clock < end {
		next := st.Clock + dt
		if next > end {
			next = end
		}
		st.Tick(next)
		if f := sample[next]; f != nil {
			f()
		}
	}
}

// Box removal [C: 0x4AFB20 / 0x48B900 / 0x48BA70, i53]: a box broken by an
// attack never fades and is deleted when its level clip ends; an
// OpenWithInteract box spawns its content when its clip ends, fades for
// 2000 ms and is then deleted. Same at 2 ms and 33 ms frames.
func TestBoxRemovalFrameLength(t *testing.T) {
	const clip = 700
	type obs struct{ midRemoved, removed, fading, dropMid, drop bool }
	run := func(dt uint32, interact bool) obs {
		st := NewSet()
		st.HeroNation = 2
		st.ClipMs = func(*Structure, string) uint32 { return clip }
		p := boxProto()
		p.OpenWithInteract = interact
		b := New(1, p, [3]float32{}, 0, 0)
		b.Content = 5
		drops := 0
		st.Drop = func(*Structure) { drops++ }
		st.Add(b)
		st.Clock = 1000
		var o obs
		if interact {
			st.Post(b, Event{Kind: EvInteract, Sub: 1})
			runFrames(st, 1000+clip-10, dt, nil)
			o.dropMid = drops != 0 // content waits for the clip end
			runFrames(st, 1000+clip+2000-20, dt, nil)
			o.midRemoved, o.fading = b.Removed, b.Fade.Active
			runFrames(st, 1000+clip+2000+40, dt, nil)
		} else {
			st.Post(b, Event{Kind: EvSiege, Sub: 2, ProjDamage: 1})
			o.dropMid = drops == 1 // content with the break
			runFrames(st, 1000+clip-10, dt, nil)
			o.midRemoved = b.Removed
			runFrames(st, 1000+clip+40, dt, nil)
			o.fading = b.Fade.Active
		}
		o.removed, o.drop = b.Removed, drops == 1
		return o
	}
	for _, dt := range []uint32{2, 33} {
		if o := run(dt, false); o.midRemoved || !o.removed || o.fading || !o.dropMid || !o.drop {
			t.Fatalf("dt %d attack-broken box: %+v", dt, o)
		}
		if o := run(dt, true); o.dropMid || o.midRemoved || !o.fading || !o.removed || !o.drop {
			t.Fatalf("dt %d interact box: %+v", dt, o)
		}
	}
	// No clip on the model: the remaining time is 0, the box goes at once.
	st := NewSet()
	st.HeroNation = 2
	b := New(1, boxProto(), [3]float32{}, 0, 0)
	st.Add(b)
	st.Clock = 1000
	st.Post(b, Event{Kind: EvSiege, Sub: 2, ProjDamage: 1})
	if st.Tick(1001); !b.Removed {
		t.Fatal("a box without a clip was not deleted on the next tick")
	}
}

func TestKegChain(t *testing.T) {
	kp := &Proto{Class: ClassKeg, Damage: 50, Levels: []resources.ObjectLevel{{Kind: 0, Anim: "break"}}}
	st := NewSet()
	k1 := New(1, kp, [3]float32{0, 0, 0}, 0, 0)
	k2 := New(2, kp, [3]float32{150, 0, 0}, 0, 0)
	k3 := New(3, kp, [3]float32{340, 0, 0}, 0, 0) // 190 from k2: chained
	k4 := New(4, kp, [3]float32{600, 0, 0}, 0, 0) // out of every radius
	g := New(5, gateProto(), [3]float32{-100, 0, 0}, 0, 0)
	for _, s := range []*Structure{k1, k2, k3, k4, g} {
		st.Add(s)
	}
	blasts := 0
	st.UnitBlast = func(_ [3]float32, r float32, _ int) {
		if r != KegRadius {
			t.Errorf("radius %v", r)
		}
		blasts++
	}
	// Melee and arrows do not set a keg off.
	st.Post(k1, Event{Kind: EvMelee, Sub: 1, Att: lahire(100)})
	st.Post(k1, Event{Kind: EvArrow, Sub: 1, Att: lahire(100)})
	if k1.Level != 1 {
		t.Fatal("keg reacted to melee/arrow")
	}
	r := st.Post(k1, Event{Kind: EvFire, Sub: 1, Att: lahire(100)})
	if !r.Explode || k1.Level != 0 || k2.Level != 0 || k3.Level != 0 || k4.Level != 1 {
		t.Fatalf("chain: levels %d %d %d %d", k1.Level, k2.Level, k3.Level, k4.Level)
	}
	if blasts != 3 {
		t.Errorf("unit blasts %d, want 3", blasts)
	}
	if g.HP != 1450 {
		t.Errorf("gate in radius took %d damage, want 50 (keg Damage)", 1500-g.HP)
	}
}

func TestGateStateMachine(t *testing.T) {
	run := func(dt uint32) []GateState {
		st := NewSet()
		st.ClipMs = func(*Structure, string) uint32 { return 1500 }
		blocked := false
		st.GatewayBlocked = func(*Structure) bool { return blocked }
		g := New(1, gateProto(), [3]float32{}, 0, 0)
		st.Add(g)
		var got []GateState
		sample := func() { got = append(got, g.State) }
		st.Order(g) // closed -> opening, at clock 0
		sample()
		runFrames(st, 1400, dt, nil)
		sample() // still opening
		if !g.Blockers {
			t.Error("blockers removed before the end of opening")
		}
		runFrames(st, 1600, dt, nil)
		sample() // open
		if g.Blockers {
			t.Error("blockers kept after opening")
		}
		// Ignored while not closed/open: none here. Close with a horse in the gateway.
		blocked = true
		st.Order(g)
		sample() // close pending
		runFrames(st, 3000, dt, nil)
		sample() // still pending
		st.Order(g)
		sample() // events ignored in state 4
		blocked = false
		runFrames(st, 3100, dt, nil)
		sample() // closing (retried every frame)
		if !g.Blockers {
			t.Error("blockers not re-inserted at the start of closing")
		}
		runFrames(st, 6000, dt, nil)
		sample() // closed
		return got
	}
	want := []GateState{GateOpening, GateOpening, GateOpen, GateClosePending, GateClosePending, GateClosePending, GateClosing, GateClosed}
	for _, dt := range []uint32{2, 33} {
		got := run(dt)
		if len(got) != len(want) {
			t.Fatalf("dt %d: %v", dt, got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("dt %d: states %v, want %v", dt, got, want)
			}
		}
	}
}

func TestGateInteract(t *testing.T) {
	st := NewSet()
	g := New(1, gateProto(), [3]float32{}, 0, 2)
	g.Proto.Struction = StructGate
	st.Add(g)
	own := &Operator{Shown: true, Nation: 2, Pos: [3]float32{150, 0, 0}}
	if r := st.Post(g, Event{Kind: EvInteract, Sub: 1, Op: own}); !r.Toggled || g.State != GateOpening {
		t.Fatalf("own gate: %+v", r)
	}
	g.State = GateClosed
	far := &Operator{Shown: true, Nation: 2, Pos: [3]float32{201, 0, 0}}
	if r := st.Post(g, Event{Kind: EvInteract, Sub: 1, Op: far}); r.Toggled {
		t.Fatal("operated from beyond 200")
	}
	// Foreign gate: only from outside the (-90, 90) bearing window.
	front := &Operator{Shown: true, Nation: 3, Pos: [3]float32{100, 0, 0}}
	back := &Operator{Shown: true, Nation: 3, Pos: [3]float32{-100, 0, 0}}
	if CanOperate(g, *front) || !CanOperate(g, *back) {
		t.Fatal("foreign gate bearing rule")
	}
	g.Proto.Struction = StructWoodDoor
	if CanOperate(g, *back) {
		t.Fatal("foreign WOODDOOR operated")
	}
	if CanOperate(g, Operator{Shown: true, Nation: 2, Pos: [3]float32{10, 0, 0}, InCutScene: true}) {
		t.Fatal("operated in a cut scene")
	}
	// Locked gate: no toggle, the unit is refused.
	g.NeedKey = 1
	if r := st.Post(g, Event{Kind: EvInteract, Sub: 1, Op: own}); r.Toggled || !r.Refused {
		t.Fatalf("locked: %+v", r)
	}
	// Destroyed gate cannot be operated.
	g.NeedKey, g.HP = 0, 0
	if CanOperate(g, *own) {
		t.Fatal("destroyed gate operated")
	}
}

func TestReachItem(t *testing.T) {
	p := &Proto{Class: ClassGate, Width: 10, Height: 240}
	s := New(1, p, [3]float32{}, 0, 0)
	base := Reach{Shown: true, Hostile: true, Range: 80, Weapon: 20, A1: -30, A2: 30}
	// Facing the gate from 60 units on -X: in reach both modes.
	r := base
	r.Pos, r.HeadingDeg = [3]float32{-60, 0, 0}, 0
	if !ReachItem(s, s.Pos, r, 0) || !ReachItem(s, s.Pos, r, 1) {
		t.Fatal("facing the gate at 60: not in reach")
	}
	// Facing away: mode 0 fails, mode 1 fails (no ray window wider than 90).
	r.HeadingDeg = 180
	if ReachItem(s, s.Pos, r, 0) || ReachItem(s, s.Pos, r, 1) {
		t.Fatal("facing away: in reach")
	}
	// A window beyond 90 degrees adds the side rays.
	r.A1, r.A2 = -120, 120
	r.HeadingDeg = 90
	if !ReachItem(s, s.Pos, r, 1) {
		t.Fatal("side ray of a wide window missed")
	}
	// Out of the footprint margin.
	r = base
	r.Pos = [3]float32{-120, 0, 0}
	if ReachItem(s, s.Pos, r, 0) {
		t.Fatal("beyond reach")
	}
	// Not hostile / hidden.
	r = base
	r.Pos, r.Hostile = [3]float32{-60, 0, 0}, false
	if ReachItem(s, s.Pos, r, 0) {
		t.Fatal("same nation reached")
	}
	// Height difference above reach.
	r = base
	r.Pos = [3]float32{-60, 0, 150}
	if ReachItem(s, s.Pos, r, 0) {
		t.Fatal("dz above reach")
	}
}

func TestPostLoad(t *testing.T) {
	g := New(1, gateProto(), [3]float32{}, 0, 0)
	g.State = GateClosing
	PostLoad(g)
	if g.State != GateClosed || !g.Blockers {
		t.Fatal("closing must load closed")
	}
	g.State = GateOpening
	PostLoad(g)
	if g.State != GateOpen || g.Blockers {
		t.Fatal("opening must load open")
	}
	g.State = GateClosePending
	PostLoad(g)
	if g.State != GateClosePending {
		t.Fatal("state 4 is kept")
	}
}

func TestSegmentHits(t *testing.T) {
	s := New(1, &Proto{Class: ClassGate, Width: 10, Height: 240}, [3]float32{100, 0, 0}, 0, 0)
	if tt, ok := SegmentHits(s, s.Pos, [3]float32{0, 0, 50}, [3]float32{300, 0, 50}, 300); !ok || tt < 0.31 || tt > 0.32 {
		t.Fatalf("through the gate: %v %v", tt, ok)
	}
	if _, ok := SegmentHits(s, s.Pos, [3]float32{0, 200, 50}, [3]float32{300, 200, 50}, 300); ok {
		t.Fatal("beside the gate")
	}
	if _, ok := SegmentHits(s, s.Pos, [3]float32{0, 0, 400}, [3]float32{300, 0, 400}, 300); ok {
		t.Fatal("above the band")
	}
}

// A keg blast reaches items by the 0x41C5E0 footprint grown by the radius
// (0x4EF090, i52): a long box whose centre lies 450 away along its length is
// hit, height is ignored, and a box 450 away across its width is not.
func TestKegBlastFootprint(t *testing.T) {
	kp := &Proto{Class: ClassKeg, Damage: 50, Levels: []resources.ObjectLevel{{Kind: 0, Anim: "break"}}}
	long := func() *Proto {
		p := boxProto()
		p.Width, p.Height = 600, 20
		return p
	}
	st := NewSet()
	st.HeroNation = 2
	k := New(1, kp, [3]float32{0, 0, 0}, 0, 0)
	along := New(2, long(), [3]float32{450, 0, 900}, 0, 0)        // |lx| 450 <= 300 + 200, 900 above
	across := New(3, long(), [3]float32{0, 450, 0}, 0, 0)         // |ly| 450 > 10 + 200
	turned := New(4, long(), [3]float32{0, 450, 0}, 1.5707964, 0) // rotated 90 degrees: along again
	for _, s := range []*Structure{k, along, across, turned} {
		st.Add(s)
	}
	st.Post(k, Event{Kind: EvFire, Sub: 1})
	if along.Level != 0 || across.Level != 1 || turned.Level != 0 {
		t.Fatalf("levels along %d across %d turned %d, want 0 1 0", along.Level, across.Level, turned.Level)
	}
}
