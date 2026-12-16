package engine

import (
	"encoding/binary"
	"math"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
	"joanofarc/internal/ui"
)

// jumpSession is a hero standing on flat ground at 0 m with a jump about to
// start; no animation data is needed.
func jumpSession(t *testing.T) *playSession {
	t.Helper()
	cb, _, _ := synthetic(t)
	cb.jumpMaxD = 100
	ps := cb.ps
	ps.cb = cb
	ps.body = physics.Body{OnGround: true}
	return ps
}

func jumpTrace(t *testing.T, dt int) []float32 {
	ps := jumpSession(t)
	if !ps.heroJumpStart(60) {
		t.Fatal("jump refused")
	}
	var zs []float32
	for ms := 0; ms < 3000; ms += dt {
		ps.stepBody(0, dt)
		if (ms+dt)%66 == 0 {
			zs = append(zs, ps.body.Z)
		}
		if !ps.jumpPhase {
			break
		}
	}
	return zs
}

// The jump arc (delayed 80 ms force slot, then gravity) is the same at 2 ms and
// 33 ms frames at every common timestamp (multiples of 66 ms) and the hero
// lands (jumpPhase clears) at both.
func TestJumpArcFrameLengthEquivalence(t *testing.T) {
	a, b := jumpTrace(t, 2), jumpTrace(t, 33)
	if len(a) < 5 || len(b) < 5 {
		t.Fatalf("short arcs %d %d", len(a), len(b))
	}
	peak := float32(0)
	for i := 0; i < min(len(a), len(b))-1; i++ { // the last sample straddles the landing step
		if d := math.Abs(float64(a[i] - b[i])); d > 1e-3 {
			t.Fatalf("t=%dms: %v vs %v", (i+1)*66, a[i], b[i])
		}
		peak = max(peak, a[i])
	}
	if peak < 1.3 || peak > 1.6 { // 8000 over 80 ms on mass 60 with DefaultGravityLevel=3 and AirDrag=0.3 [C 0x6A45A0]
		t.Fatalf("peak %v m", peak)
	}
	if n := len(a) - len(b); n < -1 || n > 1 {
		t.Fatalf("flight time differs: %d vs %d samples", len(a), len(b))
	}
}

func TestJumpImpulseFollowsHoldAndKeyReleasesIt(t *testing.T) {
	ps := jumpSession(t)
	var f input.Frame
	f.Down[input.ActJump] = true
	if ps.heroJumpKey(&f, 33) || ps.jump.holdMs != 33 {
		t.Fatal("holding accumulates, no launch yet")
	}
	f = input.Frame{} // release with hold > 0
	if !ps.heroJumpKey(&f, 33) || !ps.jumpPhase {
		t.Fatal("release launches")
	}
	if want := physics.JumpImpulse(33, 100); ps.jump.fz != want || want != 6650 {
		t.Fatalf("force %v want %v", ps.jump.fz, want)
	}
	// Full hold launches by itself at JUMPMAXD and the force caps at 10000.
	ps2 := jumpSession(t)
	f.Down[input.ActJump] = true
	for i := 0; i < 5 && !ps2.jumpPhase; i++ {
		ps2.heroJumpKey(&f, 33)
	}
	if !ps2.jumpPhase || ps2.jump.fz < 8000 {
		t.Fatalf("hold launch: phase %v fz %v", ps2.jumpPhase, ps2.jump.fz)
	}
	// A second jump in the air is refused (+0x213 == 1).
	if ps2.heroJumpStart(0) {
		t.Fatal("double jump")
	}
}

// The jump attack becomes reachable from the key: the airborne state is set
// and airMs counts, so the 50 ms gate of 0x4367C0 opens.
func TestJumpOpensAirborneGate(t *testing.T) {
	ps := jumpSession(t)
	ps.heroJumpStart(100)
	for i := 0; i < 5; i++ {
		ps.stepBody(0, 33)
	}
	if !ps.jumpPhase || ps.airMs <= jumpAttackGateMs {
		t.Fatalf("jumpPhase %v airMs %d", ps.jumpPhase, ps.airMs)
	}
}

func TestDownAttackScanGates(t *testing.T) {
	cb, a, _ := synthetic(t)
	h := cb.units[cb.hero]
	hs := &animation.HitScript{}
	hs.StartHorizontalAngle, hs.EndHorizontalAngle = -90, 90
	cb.ps.heading = 0 // faces +X, a stands at x=50
	a.action = 0x41
	if !cb.downedTargetNear(h, hs) {
		t.Fatal("downed hostile in front and in reach")
	}
	a.downHit = true
	if cb.downedTargetNear(h, hs) {
		t.Fatal("already down-hit (+0x1E1)")
	}
	a.downHit, a.action = false, 0x23
	if cb.downedTargetNear(h, hs) {
		t.Fatal("standing unit")
	}
	a.action = 0x29
	cb.ps.heading = 180 // a is behind
	if cb.downedTargetNear(h, hs) {
		t.Fatal("outside the angle span")
	}
	hs.StartHorizontalAngle, hs.EndHorizontalAngle = -260, 180 // wrapped span of the energy rows
	if !cb.downedTargetNear(h, hs) {
		t.Fatal("wrapped span")
	}
	cb.ps.heading = 0
	a.act.pos[0] = 61 // 61^2 = 3721 > 3600
	if cb.downedTargetNear(h, hs) {
		t.Fatal("out of reach")
	}
	// Without a DOWNATK row the defend key is the guard only.
	cb.ps.cb = cb
	if cb.ps.heroDownAttackAvailable() {
		t.Fatal("no row, no down attack")
	}
}

func TestMountedHeavyNeedsRowAndEP(t *testing.T) {
	cb, _, _ := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	h := cb.units[cb.hero]
	hr, _ := ps.mp.ents.Units.Get(int32(cb.hero))
	binary.LittleEndian.PutUint32(hr.Raw[unitOffMount:], 9)
	h.ep = 100
	if ps.heroMountedAttack(true) || ps.heroMountedAttack(false) {
		t.Fatal("no row, no attack")
	}
	row := &animation.Action{Row: resources.ActionRow{Movement: "H_ATTACK", Combo: "B", EnergyPt: 30}, HasClip: true}
	ps.actions = &animation.ActionSet{Actions: []*animation.Action{row}}
	h.ep = 29
	if ps.heroMountedAttack(true) || h.ep != 29 {
		t.Fatal("heavy needs EP >= cost (non-strict)")
	}
	if rules.RushCost(30, 100, false) != 30 {
		t.Fatal("no equipment: plain ENERGY_PT")
	}
	// On foot the mounted path is not taken.
	binary.LittleEndian.PutUint32(hr.Raw[unitOffMount:], 0)
	if ps.heroMountedAttack(true) {
		t.Fatal("not mounted")
	}
}

func TestSwitchTargetCyclesAndRefuses(t *testing.T) {
	cb, a, v := synthetic(t)
	h := cb.units[cb.hero]
	h.code, a.code, v.code = "JOAN_OF_ARC", "LAHIRE", "ALENCON"
	find := func(code string) int {
		for _, rec := range cb.order {
			if cb.units[rec].code == code {
				return rec
			}
		}
		return 0
	}
	if got := cb.switchTarget(0, find, nil); got != a.rec {
		t.Fatalf("cycle from JOAN (JEAN_DE_METZ absent): %d want %d", got, a.rec)
	}
	cb.units[a.rec].hp = 0
	if got := cb.switchTarget(0, find, nil); got != v.rec {
		t.Fatalf("dead hero skipped: %d want %d", got, v.rec)
	}
	if got := cb.switchTarget(4, find, nil); got != v.rec {
		t.Fatalf("explicit 4 = ALENCON: %d", got)
	}
	if cb.switchTarget(1, find, nil) != 0 {
		t.Fatal("the current type is refused")
	}
	if cb.switchTarget(9, find, nil) != 0 || cb.switchTarget(-1, find, nil) != 0 {
		t.Fatal("out of range")
	}
	h.code = "CHARLIE7" // not a controllable type: nothing happens
	if cb.switchTarget(0, find, nil) != 0 {
		t.Fatal("non-hero type")
	}
}

// Fresh siege / crew fixtures: an engine type with the given slot roles.
func crewFixture(t *testing.T, special string, roles ...string) (*combatSim, *cunit, []*cunit, *entities.Unit) {
	t.Helper()
	cb, _, _ := synthetic(t)
	var aps []resources.UnitAttachPoint
	for i, r := range roles {
		aps = append(aps, resources.UnitAttachPoint{X: float32(10 * (i + 1)), Usage: r})
	}
	def := resources.UnitDef{Code: "ENGINE", Raw: map[string]string{"special": special}, AttachPoints: aps}
	h := &unitsHost{ents: cb.ps.mp.ents, utypes: entities.BuildUnitTypeTable(&resources.UnitCatalogue{Units: []resources.UnitDef{def}}, nil)}
	cb.ps.mp.script = &missionScript{unitsHost: h, changes: map[int32]bool{}}
	eng := cb.ps.mp.ents.Units.Add(entities.Unit{NationID: 1})
	er, _ := cb.ps.mp.ents.Units.Get(eng)
	er.HP = 50
	binary.LittleEndian.PutUint16(er.Raw[entities.UnitOffType:], 1)
	ec := &cunit{rec: int(eng), hp: 50, maxH: 50, act: &missionActor{recno: eng}, anim: animation.NewAnimator(animation.NewRig(nil, 1))}
	cb.units[int(eng)] = ec
	cb.order = append(cb.order, int(eng))
	var crew []*cunit
	slots := &gscript.AttachSlots{}
	for range roles {
		c := cb.ps.mp.ents.Units.Add(entities.Unit{NationID: 1})
		cr, _ := cb.ps.mp.ents.Units.Get(c)
		cu := &cunit{rec: int(c), hp: 50, maxH: 50, act: &missionActor{recno: c}, anim: animation.NewAnimator(animation.NewRig(nil, 1))}
		cb.units[int(c)] = cu
		cb.order = append(cb.order, int(c))
		crew = append(crew, cu)
		slots.Occ, slots.Res = append(slots.Occ, int(c)), append(slots.Res, 0)
		wrI32(cr.Raw[:], unitOffAttEngine, int(eng))
		wrI32(cr.Raw[:], unitOffAttIndex, len(slots.Occ)-1)
	}
	h.Side().Attach = map[int]*gscript.AttachSlots{int(eng): slots}
	return cb, ec, crew, er
}

// Crew cascade: on a battering ram the operator slots (role flag 2) die with
// it, pushers are released alive; every slot and attach link is cleared.
func TestCrewCascadeRamOperatorsDieAndPushersAreReleased(t *testing.T) {
	cb, ram, crew, er := crewFixture(t, "BATTERING_RAM", "M", "F", "B")
	cb.crewCascade(ram, er, nil)
	if !crew[1].died || crew[1].hp != 0 || !crew[2].died {
		t.Fatalf("operators survived: %+v %+v", crew[1], crew[2])
	}
	if crew[0].died || crew[0].hp != 50 {
		t.Fatal("the pusher must live")
	}
	arr := cb.ps.mp.script.Side().Attach[ram.rec]
	for i, o := range arr.Occ {
		if o != 0 || arr.Res[i] != 0 {
			t.Fatalf("slot %d not freed", i)
		}
	}
	for _, c := range crew {
		r, _ := cb.ps.mp.ents.Units.Get(int32(c.rec))
		if rdI32(r.Raw[:], unitOffAttEngine) != 0 || rdI32(r.Raw[:], unitOffAttCache) != -1 {
			t.Fatalf("link of %d not cleared", c.rec)
		}
	}
}

// A catapult-like engine only releases its crew (nobody dies), and an engine
// without slot arrays is a no-op.
func TestCrewCascadeOtherEnginesReleaseOnly(t *testing.T) {
	cb, eng, crew, er := crewFixture(t, "TREBUCHET", "F", "F")
	cb.crewCascade(eng, er, nil)
	for _, c := range crew {
		if c.died || c.hp != 50 {
			t.Fatal("crew of a non-ram engine must survive")
		}
	}
	delete(cb.ps.mp.script.Side().Attach, eng.rec)
	cb.crewCascade(eng, er, nil) // no arrays: no panic, no change
}

// Every 0x432300 caller lands in switchHero: the request is counted even when
// nothing can be resolved (no script host in the fixture).
func TestSwitchHeroCountsEveryRequest(t *testing.T) {
	cb, _, _ := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	if ps.switchHero(0) != 0 || ps.switchHero(2) != 0 || ps.SwitchRequests != 2 {
		t.Fatalf("requests %d", ps.SwitchRequests)
	}
}

// 0x432300 l.38-58 / l.130-140: the cycle skips a prisoner (+0x2E1), a unit
// with +0x2F set, a hidden one (+0x114 == -1) and one off the minimap window;
// the explicit pick only applies the +0x2F / +0x114 gates.
func TestSwitchTargetGates(t *testing.T) {
	cb, a, v := synthetic(t)
	h := cb.units[cb.hero]
	h.code, a.code, v.code = "JOAN_OF_ARC", "LAHIRE", "ALENCON"
	find := func(code string) int {
		for _, rec := range cb.order {
			if cb.units[rec].code == code {
				return rec
			}
		}
		return 0
	}
	ar := cb.record(a).Raw[:]
	ar[unitOffPrisoner] = 2
	if got := cb.switchTarget(0, find, nil); got != v.rec {
		t.Fatalf("prisoner not skipped by the cycle: %d", got)
	}
	if got := cb.switchTarget(3, find, nil); got != a.rec {
		t.Fatalf("explicit pick refused a prisoner: %d", got)
	}
	ar[unitOffPrisoner] = 0
	offMap := func(p [3]float32) bool { return p != cb.pos(a) }
	if got := cb.switchTarget(0, find, offMap); got != v.rec {
		t.Fatalf("off-map unit not skipped: %d", got)
	}
	if got := cb.switchTarget(3, find, offMap); got != a.rec {
		t.Fatalf("explicit pick tested on-map: %d", got)
	}
	ar[0x2F] = 1
	if cb.switchTarget(3, find, nil) != 0 {
		t.Fatal("+0x2F not refused")
	}
	ar[0x2F] = 0
	wrI32(ar, unitOffNoDelete, -1)
	if cb.switchTarget(3, find, nil) != 0 {
		t.Fatal("+0x114 == -1 not refused")
	}
}

// 0x6D8AC0 l.141-144: the card inventory gate reads the card unit's prisoner
// byte +0x2E1 (set_prisoner), not a constant 0, and its +0x2F byte.
func TestCardGatePrisoner(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	u, ok := ps.mp.ents.Units.Get(ps.recno)
	if !ok {
		t.Fatal("no hero")
	}
	if !h.cardGate(ps, u) {
		t.Fatal("gate closed for a free hero")
	}
	u.Raw[unitOffPrisoner] = 2
	if h.cardGate(ps, u) {
		t.Fatal("gate open for a prisoner")
	}
	u.Raw[unitOffPrisoner], u.Raw[0x2F] = 0, 1
	if h.cardGate(ps, u) {
		t.Fatal("gate open with +0x2F set")
	}
}

// 0x6F7780 l.99-106: a card switch to a party hero keeps the page; any other
// unit forces the inventory page.
func TestCardSwitchForcesInventoryForNonHero(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	sc := ps.mp.script
	hero, _ := sc.ents.Units.Get(ps.recno)
	if cardForcesInventory(sc, hero) {
		t.Fatalf("party hero %q forced the inventory page", unitCode(sc, hero))
	}
	for i := sc.ents.Units.Slots(); i >= 1; i-- {
		if u, ok := sc.ents.Units.Get(int32(i)); ok && heroTypeIndex(unitCode(sc, u)) < 0 {
			if !cardForcesInventory(sc, u) {
				t.Fatal("non-hero did not force the inventory page")
			}
			return
		}
	}
	t.Skip("no non-hero unit")
}

// 0x6FFD90 (this = 0xA4D618) is the hero-strip portrait picker, not a world
// pick: the card switches only on a press within 36 px of a strip portrait
// centre (115 + 92i - 800 + W, H - 58).
func TestCardSwitchPicksStripPortrait(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	l := ui.Default
	n := len(ps.holdSlots())
	cx, cy := 115+92*(8-n)-800+l.W, l.H-58
	if rec, ok := ps.stripPick(cx+36, cy); !ok || rec != ps.recno {
		t.Fatalf("portrait edge: %d %v", rec, ok)
	}
	if _, ok := ps.stripPick(cx+26, cy+26); ok { // 36.8 px away
		t.Fatal("outside the 36 px circle picked")
	}
	if _, ok := ps.stripPick(l.W/2, l.H/2); ok {
		t.Fatal("a world point picked a unit")
	}
}

// The air steer of 0x4352F0: no turn while rising, one eased turn of at most
// 30 deg once descending, the same at 2 ms and 33 ms frames.
func TestAirSteerOncePerJumpFrameLength(t *testing.T) {
	run := func(dt int) (float32, bool) {
		ps := jumpSession(t)
		ps.heading = 0
		if !ps.heroJumpStart(60) {
			t.Fatal("jump refused")
		}
		turnedRising := false
		for ms := 0; ms < 3000 && ps.jumpPhase; ms += dt {
			ps.stepBody(0, dt)
			rising := ps.body.VZ > 0
			if ps.airSteer(90) && rising {
				turnedRising = true
			}
		}
		return ps.heading, turnedRising
	}
	a, ra := run(2)
	b, rb := run(33)
	if a != 30 || b != 30 || ra || rb {
		t.Fatalf("heading 2ms %v 33ms %v (want 30, one capped turn after the apex); turned rising %v %v", a, b, ra, rb)
	}
}
