package engine

import (
	"math"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/rendering"
)

// Shoot south down the clear lane from the S1L1 start. A level shot
// released at the old feet+20 never rose above the aim camera's horizon.
func TestS1L1ArrowFlight(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	runTicks(ps, 400)
	ps.scheme, ps.sampler.Scheme = input.SchemeFPS, input.SchemeFPS
	sc := ps.mp.script
	id := sc.unitsHost.items.IDByCode("ARROW")
	sc.spawnFloorItem(id, 1, sc.itemQuantity(id), ps.pos, 0, 0)
	runTicks(ps, 2)
	placeHeroAt(ps, ps.pos, 270)
	pressRange(ps)
	for i := 0; i < 100 && ps.bow.phase != bowReady; i++ {
		runTicks(ps, 1)
	}
	if ps.bow.phase != bowReady || ps.bow.lock != 0 {
		t.Fatal("expected free aim")
	}
	ps.feed(tapSnap())
	traceMissionArrow(t, ps, ps.heroCU())
}

func TestS1L1ArrowFlightAI(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	runTicks(ps, 400)
	rt := ps.ai
	en := shooterOf(t, ps)
	en.act.pos = ps.pos
	en.act.heading = 270
	en.act.place()
	p := ps.pos
	p[1] -= 1450
	placeHeroAt(ps, p, 90)
	en.queue.Clear()
	en.cur = nil
	rt.postOrder(en.rec, ai.Order{ID: ai.OrderShoot, Prio: 7, P: [4]int{1, rt.hero}, Deadline: rt.clock + 5000})
	traceMissionArrow(t, ps, ps.cb.get(en.rec))
}

// Walk the actual order/input, release, collision and draw paths. Use
// simulation intervals from the fixed tick, which alternates 33 and 34 ms.
func traceMissionArrow(t *testing.T, ps *playSession, shooter *cunit) {
	t.Helper()
	for i := 0; i < 150 && len(ps.cb.shots) == 0; i++ {
		runTicks(ps, 1)
	}
	if len(ps.cb.shots) != 1 {
		t.Fatalf("expected one live shot, got %d", len(ps.cb.shots))
	}
	sh := ps.cb.shots[0]
	if sh.shooter != shooter.rec || sh.model == "" {
		t.Fatalf("shooter %d model %q", sh.shooter, sh.model)
	}
	hand, ok := animation.Attachment(shooter.char.Rig, shooter.anim.Pose(), "bip01 R Hand")
	if !ok {
		t.Fatal("missing right hand")
	}
	model := ps.hero.model
	if !shooter.hero {
		model = shooter.act.model
	}
	start := model.Mul4(mgl32.Mat4(hand.Mat4())).Col(3).Vec3()
	const n = 38
	const g = 0.5 * 9.81
	var heights [n]float32
	var apex int
	var prevPitch float32 = 1
	var firstY, midY, lastY float32
	for i := range heights {
		if i > 0 {
			runTicks(ps, 1)
		}
		planes := ps.pv.objs.shotPlanes(nil)
		if sh.dead || sh.pr.Landed || len(planes) == 0 {
			t.Fatalf("flight ended at tick %d", i+1)
		}
		mat := planes[0].Model
		pos, dir := mat.Col(3).Vec3(), mat.Col(0).Vec3()
		vel := mgl32.Vec3(sh.pr.Velocity)
		if pos != mgl32.Vec3(sh.pr.Pos) || dir.Sub(vel.Normalize()).Len() > 1e-5 || dir[2] >= prevPitch {
			t.Fatalf("tick %d model at %v forward %v body %v velocity %v", i+1, pos, dir, sh.pr.Pos, vel)
		}
		prevPitch = dir[2]
		elapsed := float32(sh.pr.AgeMs) / 1000
		want := start.Add(mgl32.Vec3(sh.dir).Mul(46.1 * elapsed))
		want[2] -= 46.1 * g * elapsed * elapsed / 2
		if pos.Sub(want).Len() > 0.05 || math.Abs(float64(vel[2]-(sh.dir[2]-g*elapsed))) > 1e-4 {
			t.Fatalf("tick %d position %v want %v from hand %v, vz %f", i+1, pos, want, start, vel[2])
		}
		heights[i] = pos[2]
		if pos[2] > heights[apex] {
			apex = i
		}
		if shooter.hero {
			cam := rendering.NewCamera(ps.pv.pose, 640, 480)
			_, y, visible := project(cam.ViewProj(), pos, 640, 480)
			if !visible {
				t.Fatalf("shot behind aim camera at tick %d", i+1)
			}
			switch i {
			case 0:
				firstY = y
			case n / 2:
				midY = y
			case n - 1:
				lastY = y
			}
		}
		t.Logf("tick %02d z=%.3f vz=%.3f pitch=%.3f", i+1, pos[2], vel[2], math.Asin(float64(dir[2]))*180/math.Pi)
	}
	chord := heights[0] + (heights[n-1]-heights[0])*float32(apex)/(n-1)
	if heights[apex] <= chord || sh.dir[2] <= 0 || prevPitch >= 0 {
		t.Fatalf("missing apex at tick %d, heights %v", apex+1, heights)
	}
	if shooter.hero {
		t.Logf("aim camera y (480p): %.1f -> %.1f -> %.1f", firstY, midY, lastY)
	}
	if shooter.hero && !(firstY > 240 && midY < 240 && lastY > 240) {
		t.Fatalf("level bow shot screen y %v -> %v -> %v", firstY, midY, lastY)
	}
}

// Reproduces the double-origin subtraction bug in shotPlanes: sh.pr.Pos is
// already stage-local, so on a stage with non-zero stage.Origin the rendered
// arrow must stay at sh.pr.Pos rather than shifting by -stage.Origin.
func TestShotPlanesNonZeroStageOrigin(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	runTicks(ps, 10)
	ps.mp.stage.Origin = [2]float32{4000, -2500}
	hero := ps.heroCU()
	sc := ps.mp.script
	id := sc.unitsHost.items.IDByCode("ARROW")
	sc.spawnFloorItem(id, 1, sc.itemQuantity(id), [3]float32{ps.mp.stage.Origin[0] + ps.pos[0], ps.mp.stage.Origin[1] + ps.pos[1], ps.pos[2]}, 0, 0)
	runTicks(ps, 2)
	from := ps.cb.shotOrigin(hero, physics.FamPROJ)
	to := [3]float32{from[0] + 1000, from[1], from[2]}
	ps.cb.launchShot(hero, physics.FamPROJ, to)
	if len(ps.cb.shots) != 1 {
		t.Fatalf("expected 1 shot, got %d", len(ps.cb.shots))
	}
	sh := ps.cb.shots[0]
	planes := ps.pv.objs.shotPlanes(nil)
	if len(planes) == 0 {
		t.Fatal("expected rendered shot planes")
	}
	got := planes[0].Model.Col(3).Vec3()
	want := mgl32.Vec3(sh.pr.Pos)
	if got.Sub(want).Len() > 1e-3 {
		t.Fatalf("shot plane rendered at %v, want stage-local %v (origin=%v)", got, want, ps.mp.stage.Origin)
	}
}

// Verifies 0x5133E0 l.177-220 and 0x7C7AB0 l.529-535 launch origin offsets:
// attach bone for FamARW, AI crossbowman caller offset (5.337, 0, 7.5), and
// cannon/fauconneau muzzle offset along heading.
func TestShotOriginCrossbowAndCannonOffsets(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	runTicks(ps, 10)
	cb := ps.cb

	// AI archer with Normal Crossbow Weapon (type 0xC) in eqBow gets (5.337, 0, 7.5).
	en := shooterOf(t, ps)
	cu := cb.get(en.rec)
	base := cb.shotOrigin(cu, physics.FamARW)
	if base == physics.LaunchPoint(cb.projs["ARW"], cb.pos(cu)) {
		t.Fatalf("expected FamARW shotOrigin to resolve hand bone, got fallback %v", base)
	}
	xbowID := ps.mp.script.unitsHost.items.IDByCode("CROSSBOW")
	if xbowID == 0 {
		t.Fatal("CROSSBOW not found in item.res")
	}
	uRec, ok := ps.mp.ents.Units.Get(int32(cu.rec))
	if !ok {
		t.Fatal("unit record missing")
	}
	if uRec.Equipment == nil {
		uRec.Equipment = &entities.Equipment{}
	}
	var slot [18]byte
	slot[0], slot[1] = byte(xbowID), byte(xbowID>>8)
	uRec.Equipment.Equipped[eqBow] = &slot
	withXbow := cb.shotOrigin(cu, physics.FamARW)
	if math.Abs(float64(withXbow[0]-base[0]-crossbowOffsetX)) > 1e-3 ||
		math.Abs(float64(withXbow[1]-base[1])) > 1e-3 ||
		math.Abs(float64(withXbow[2]-base[2]-crossbowOffsetZ)) > 1e-3 {
		t.Fatalf("crossbow origin %v, base %v, want delta (%v, 0, %v)", withXbow, base, crossbowOffsetX, crossbowOffsetZ)
	}

	// Cannon (special 4) adds row0*68.695 + row1*12.0 + (0, 0, 10.122).
	cannon := &cunit{rec: 9999, special: "CANNON", act: &missionActor{pos: [3]float32{100, 200, 10}, heading: 90}}
	cOrig := cb.shotOrigin(cannon, physics.FamCAN)
	// At heading 90 deg: cos=0, sin=1 -> row0=(0,1), row1=(-1,0).
	// Fallback LaunchPoint is (100, 200, 30); + (-12, 68.695, 10.122) = (88, 268.695, 40.122).
	if math.Abs(float64(cOrig[0]-88)) > 1e-2 ||
		math.Abs(float64(cOrig[1]-268.695)) > 1e-2 ||
		math.Abs(float64(cOrig[2]-40.122)) > 1e-2 {
		t.Fatalf("cannon origin = %v, want (88, 268.695, 40.122)", cOrig)
	}
}
