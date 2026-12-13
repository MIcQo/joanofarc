package engine

import (
	"math"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// The dismount leaves the hero on the horse's spot while H_DMNT_L / R plays;
// the clip end moves it 30 units along the left axis (+ for 0x51, - for
// 0x52) and turns it by -90 / -270 degrees, at the same pose for 2 ms and
// 33 ms frames (0x7C7AB0 case 0x51 / 0x52, i57 D32).
func TestDismountClipEndShiftFrameLength(t *testing.T) {
	run := func(act, dt int) ([3]float32, float32) {
		cb, _, _ := synthetic(t)
		ps := cb.ps
		ps.cb = cb
		ps.pos, ps.heading = [3]float32{100, 100, 0}, 0
		ps.hero.anim = animation.NewAnimator(animation.NewRig(nil, 1))
		ps.hero.anim.Play(nil, animation.Clip{Name: "H_DMNT", EndMs: 700}, animation.PlayOptions{})
		cb.get(int(ps.recno)).action = act
		for ms := 0; ms <= 2000; ms += dt {
			if !ps.dismountHold() {
				break
			}
			if ps.pos != [3]float32{100, 100, 0} {
				t.Fatal("the hero moved during the clip")
			}
			ps.hero.anim.Advance(dt)
		}
		return ps.pos, ps.heading
	}
	for _, c := range []struct {
		act  int
		pos  [3]float32
		head float32
	}{{actHDmntL, [3]float32{100, 130, 0}, -90}, {actHDmntR, [3]float32{100, 70, 0}, 90}} {
		p2, h2 := run(c.act, 2)
		p33, h33 := run(c.act, 33)
		for _, p := range [][3]float32{p2, p33} {
			if math.Abs(float64(p[0]-c.pos[0])) > 1e-3 || math.Abs(float64(p[1]-c.pos[1])) > 1e-3 {
				t.Fatalf("act %#x: pos %v, want %v", c.act, p, c.pos)
			}
		}
		if h2 != c.head || h33 != c.head {
			t.Fatalf("act %#x: heading %v / %v, want %v", c.act, h2, h33, c.head)
		}
	}
}

// An AI rider's clip end takes the same shift and turn, then idles.
func TestAIDismountEnd(t *testing.T) {
	cb, a, _ := synthetic(t)
	a.action = actHDmntL
	cb.aiDismountEnd(a)
	if p := cb.pos(a); math.Abs(float64(p[0]-50)) > 1e-3 || math.Abs(float64(p[1]-30)) > 1e-3 || a.act.heading != -90 || a.action != 0 {
		t.Fatalf("pos %v heading %v action %#x", p, a.act.heading, a.action)
	}
}

// The hero's top entry goes on by the parity of (i16)height / 22.
func TestLadderTopGripParity(t *testing.T) {
	for h, want := range map[int]int{0: actCDnCA, 21: actCDnCA, 22: actCDnCB, 44: actCDnCA, 66: actCDnCB, -22: actCDnCB} {
		if got := ladderTopGrip(h); got != want {
			t.Errorf("height %d: %#x, want %#x", h, got, want)
		}
	}
}

// Structure HP is the type's .pro HP key for gates, walls and houses.
func TestObjectHPFromPro(t *testing.T) {
	ty := resources.ObjectType{}
	ty.Proto.HP = 1234
	for _, cls := range []int{1, 2, 3} {
		if got := objectHP(cls, ty); got != 1234 {
			t.Errorf("class %d: %d", cls, got)
		}
	}
	if objectHP(10, ty) != 0 {
		t.Error("a box has no HP extra")
	}
}

// The weapon-slot emitters are gated per slot by the hand selector: 0 = slot
// A (+0x1BD), 1 = slot B (+0x1BF), other none (i57 row 37).
func TestHandItemShown(t *testing.T) {
	cb, a, _ := synthetic(t)
	if cb.handItemShown(a, 0) || cb.handItemShown(a, 1) {
		t.Fatal("no weapons: nothing shown")
	}
	a.act.weapons = []unitWeapon{{slotB: true}} // a bow only
	if cb.handItemShown(a, 0) || !cb.handItemShown(a, 1) || cb.handItemShown(a, 2) {
		t.Fatal("bow in slot B")
	}
	a.act.hand = &unitWeapon{} // the shot arrow sits in slot A
	if !cb.handItemShown(a, 0) {
		t.Fatal("hand arrow in slot A")
	}
}

// Clip effects pass the AM2 byte +0x3B as the follow byte; a looping clip
// starts its emitters with delay 0, a one-shot clip delays them (i57 D49).
func TestClipEffectFollowAndLoopDelay(t *testing.T) {
	fx := testFX(t)
	fx.nowMs = 1000
	a := &missionActor{}
	fx.clipEffects(a, []animation.ScheduledEffect{{Script: "fx.txt", DelayMs: 300, ExpiresMs: 5300, Bone: -1, Flag: 1}}, true)
	if s := fx.systems[0].sys; s.Follow != 1 || s.StartMs != 1000 || s.EndMs != 0 {
		t.Fatalf("loop: follow %d start %d end %d", s.Follow, s.StartMs, s.EndMs)
	}
	fx.clipEffects(a, []animation.ScheduledEffect{{Script: "fx.txt", DelayMs: 300, ExpiresMs: 5300, Bone: -1, Flag: 4}}, false)
	if s := fx.systems[0].sys; s.Follow != 4 || s.StartMs != 1300 || s.EndMs != 6300 {
		t.Fatalf("one-shot: follow %d start %d end %d", s.Follow, s.StartMs, s.EndMs)
	}
}

// PLACE_SCALE umbrella is kind 4 and the hero inside its box is sheltered;
// a rotated place moves the hero into place space (i57 D48).
func TestHeroShelteredUmbrella(t *testing.T) {
	if placeScaleKind(" umbrella ") != placeUmbrella || placeScaleKind("castle") != 3 || placeScaleKind("x") != 0 {
		t.Fatal("PLACE_SCALE kinds")
	}
	ents := entities.NewWorldEntities()
	h := &unitsHost{ents: ents}
	w := &world.World{Stages: []*world.Stage{{Origin: [2]float32{1000, 2000}, Places: []resources.PlaceDef{
		{Name: "U", Scale: "umbrella", X: 100, Y: 100, Z: 0, HD: 90, Width: 200, Length: 40, Height: 100},
		{Name: "V", Scale: "village", X: 500, Y: 500, Z: 0, Width: 200, Length: 200, Height: 100},
	}}}}
	h.seedPlaces(w)
	ps := &playSession{mp: &missionPreview{ents: ents, stage: w.Stages[0]}}
	ps.pos = [3]float32{100, 180, 50} // rotated by 90: the 200 wide side runs along y
	if !ps.heroSheltered() {
		t.Fatal("inside the rotated umbrella")
	}
	ps.pos = [3]float32{180, 100, 50}
	if ps.heroSheltered() {
		t.Fatal("outside the rotated umbrella (its 40 side runs along x)")
	}
	ps.pos = [3]float32{500, 500, 50}
	if ps.heroSheltered() {
		t.Fatal("a village does not shelter")
	}
}

// A sheltered hero skips the rain body: no lightning roll (0x68A170, i57
// D48); outside every umbrella the roll runs.
func TestShelterSkipsStrikeRoll(t *testing.T) {
	cb, _, _ := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	hu, _ := ps.mp.ents.Units.Get(ps.recno)
	hu.HP = 50
	ps.mp.stage = &world.Stage{}
	h := &unitsHost{ents: ps.mp.ents}
	h.seedPlaces(&world.World{Stages: []*world.Stage{{Places: []resources.PlaceDef{
		{Name: "U", Scale: "UMBRELLA", X: 0, Y: 0, Width: 100, Length: 100, Height: 100}}}}})
	rolls := 0
	ps.stepWeatherFX(1, true, 33, func() { rolls++ })
	if rolls != 0 {
		t.Fatal("a sheltered hero rolls for a strike")
	}
	ps.pos = [3]float32{500, 500, 0}
	ps.stepWeatherFX(1, true, 33, func() { rolls++ })
	if rolls != 1 {
		t.Fatal("an unsheltered hero rolls once")
	}
}

// At the mount clip end the rider takes the mount's heading (0x7C7AB0 case
// 0x4F / 0x50), at the same moment for 2 ms and 33 ms frames.
func TestMountClipEndHeading(t *testing.T) {
	end := func(dt int) int {
		cb, horse, _ := synthetic(t)
		ps := cb.ps
		ps.cb = cb
		horse.act.heading = 37
		ps.linkMount(int(ps.recno), horse.rec)
		ps.heading = 0
		ps.hero.anim = animation.NewAnimator(animation.NewRig(nil, 1))
		ps.hero.anim.Play(nil, animation.Clip{Name: "H_MNT_L", EndMs: 600}, animation.PlayOptions{})
		cb.get(int(ps.recno)).action = actHMntL
		for ms := 0; ms <= 2000; ms += dt {
			if !ps.oneShotMount() {
				if ps.heading != 37 || cb.get(int(ps.recno)).action != 0 {
					t.Fatalf("dt %d: heading %v", dt, ps.heading)
				}
				return ms
			}
			if ps.heading != 0 {
				t.Fatal("the heading changed during the clip")
			}
			ps.hero.anim.Advance(dt)
		}
		return -1
	}
	a, b := end(2), end(33)
	if a < 600 || b < 600 || a-b > 33 || b-a > 33 {
		t.Fatalf("clip end at %d (2 ms) / %d (33 ms)", a, b)
	}
}

// The RTS talk posts the event; the acceptor 0x505820 sets +0x2E3 only for
// a target within 100 in front of the controlled hero (i57 row 20).
func TestRTSTalkAcceptor(t *testing.T) {
	cb, a, _ := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	ps.mp.stage = &world.Stage{}
	ps.mp.script = &missionScript{unitsHost: &unitsHost{ents: ps.mp.ents}}
	talkTo := func() int {
		u, _ := ps.mp.ents.Units.Get(ps.recno)
		putU16(u.Raw[:], unitOffInteractU, 0)
		ps.rtsTalk(input.OrderRequest{Units: []int32{ps.recno}, Target: int32(a.rec)})
		return rdI16(u.Raw[:], unitOffInteractU)
	}
	ps.heading = 0 // a stands at x 50, in front
	if talkTo() != a.rec {
		t.Fatal("a target in front within 100 is accepted")
	}
	ps.heading = 180
	if talkTo() != 0 {
		t.Fatal("a target behind the hero refuses")
	}
	ps.heading = 0
	a.act.pos = [3]float32{101, 0, 0}
	if talkTo() != 0 {
		t.Fatal("a target beyond 100 refuses")
	}
}

// The script search's sight test is the runtime's 0x560D80 (scriptLOS);
// records without an AI entity keep a clear ray (i57 PORT r22).
func TestScriptSearchLOS(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50, 50}, []float32{100, 200})
	w.rt.los = func(a, b *aiEnt) bool { return b.rec != 100 }
	p := aiSearchPop{w.rt}
	if p.LineOfSight(me.rec, 100) || !p.LineOfSight(me.rec, 101) || !p.LineOfSight(me.rec, 9999) {
		t.Fatal("scriptLOS")
	}
}
