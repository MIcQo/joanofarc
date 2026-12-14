package engine

import (
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/format/text"
	"joanofarc/internal/rendering"
)

const fxTestScript = `ParticleSystem " fx " 1.00
{
   SourceBlending = 5
   DestBlending = 2
   EventSequence " a "
   {
      LifeTime = random(0.40,0.90)
      EmitRate = random(20,40)
      EmitRadius = XYZ(random(-5.00,5.00),random(-5.00,5.00),random(0.00,0.00))
      Gravity = XYZ(random(-10.00,10.00),0.00,50.00)
      FollowCamera = 1
      NumParticles = 12
      Loop = 0
      TextureNumber = 4
      TexturePeriod = 0.05
      RChange = 1
      Initial Velocity = XYZ(random(-5.00,5.00), random(0.00,0.00), random(10.00,20.00))
      Initial Size = random(5.00,15.00)
      Initial Color = RGBA(random(250,141), random(67,38), random(5,3), random(200,255))
      Fade So At 0.60 Color = RGBA(random(0,0),random(0,0),random(0,0),random(0,0))
   }
}
`

func testFX(t *testing.T) *particleFX {
	t.Helper()
	ps, err := text.ParseParticleSystem([]byte(fxTestScript))
	if err != nil {
		t.Fatal(err)
	}
	fx := newParticleFX(nil, rng.New(5))
	fx.defs["FX"] = rendering.CompileParticleSystem(ps)
	return fx
}

// TestParticleFXFrameLength: the emitters step once per world update, as
// the original (one 0x41AB50 call per update), so the random sequence is
// frame coupled [C]; the time outputs are not: with 2 ms and 33 ms updates
// the first spawn follows the start delay, emission stops at the end time,
// the emitter is dropped once its last particle dies and the live count
// stays under the NumParticles cap.
func TestParticleFXFrameLength(t *testing.T) {
	type res struct{ first, last, drop, peak int }
	var got [2]res
	for i, dt := range []int{2, 33} {
		fx := testFX(t)
		f := fx.spawn("fx.txt", [3]float32{100, 200, 0}, [3]float32{10, 0, 5}, 90, 66, 1000, 0)
		if f == nil {
			t.Fatal("spawn")
		}
		r := res{first: -1, drop: -1}
		prev := 0
		for ms := dt; ms <= 3300; ms += dt {
			fx.tick(dt)
			if len(fx.systems) == 0 {
				r.drop = ms
				break
			}
			n := f.sys.Live()
			if n > prev && r.first < 0 {
				r.first = ms
			}
			if n > prev {
				r.last = ms
			}
			r.peak, prev = max(r.peak, n), n
		}
		got[i] = r
		// The emission fraction reaches one particle within 1/20 s (EmitRate
		// 20..40 per second) of the start.
		if r.first < 66 || r.first > 66+50+2*dt {
			t.Fatalf("dt %d: first spawn at %d ms, start delay 66", dt, r.first)
		}
		if r.last > 1000+dt {
			t.Fatalf("dt %d: spawned at %d ms after the 1000 ms end", dt, r.last)
		}
		// Dropped once empty: after the end and within the longest life (0.9 s).
		if r.drop < 1000 || r.drop > 1000+900+2*dt {
			t.Fatalf("dt %d: dropped at %d ms", dt, r.drop)
		}
		if r.peak == 0 || r.peak > 12 {
			t.Fatalf("dt %d: peak live %d", dt, r.peak)
		}
	}
	if d := got[0].drop - got[1].drop; d < -400 || d > 400 {
		t.Fatalf("drop times differ: 2 ms %d vs 33 ms %d", got[0].drop, got[1].drop)
	}
}

// TestParticleFXGameplayStream: the particle draws advance the generator
// handed in (the gameplay stream), and an emitter out of view whose plane
// is empty still takes every step, so the view does not change the draw
// count until the plane holds quads.
func TestParticleFXGameplayStream(t *testing.T) {
	run := func(far bool) uint32 {
		fx := testFX(t)
		g := rng.New(9)
		fx.g = g
		pos := [3]float32{0, 0, 0}
		if far {
			pos = [3]float32{1e6, 1e6, 0}
		}
		fx.spawn("fx.txt", pos, [3]float32{}, 0, 0, 0, 0)
		fx.setView(rendering.NewCamera(rendering.Pose{Distance: 500, VDirDeg: 30}, 640, 480))
		fx.tick(33) // first step: always full
		return g.Seed()
	}
	if a := run(false); a == rng.New(9).Seed() {
		t.Fatal("no draw from the gameplay stream")
	}
	if run(false) != run(true) {
		t.Fatal("first step of an out-of-view emitter drew differently")
	}
}

// TestParticleFXSpawnPlacement: 0x41A740 turns the offset by the heading;
// unknown scripts spawn nothing; ended emitters are dropped.
func TestParticleFXSpawnPlacement(t *testing.T) {
	fx := testFX(t)
	f := fx.spawn("FX", [3]float32{100, 200, 0}, [3]float32{10, 0, 5}, 90, 0, 100, 0)
	if p := f.sys.Pos; p[0] < 99.99 || p[0] > 100.01 || p[1] < 209.99 || p[1] > 210.01 || p[2] != 5 {
		t.Fatalf("placed at %v", p)
	}
	if fx.spawn("nothing.txt", [3]float32{}, [3]float32{}, 0, 0, 0, 0) != nil {
		t.Fatal("unknown script spawned")
	}
	for i := 0; i < 100; i++ {
		fx.tick(33)
	}
	if len(fx.systems) != 0 {
		t.Fatalf("%d systems left", len(fx.systems))
	}
	if fxKey(" Joan_B.TXT ") != "JOAN_B" {
		t.Fatal(fxKey("Joan_B.TXT"))
	}
}

// TestTerrainDustFrameLength: the hero's running dust (0x416680 ->
// 0x41B640) is spaced by the record's EmitterMinSeparateDist on the game
// clock, so 5 s of running gives the same spawn count with 2 ms and 33 ms
// updates (within one spawn).
func TestTerrainDustFrameLength(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{FixedTick: true, NoMissionScript: true})
	settle(ps)
	fx := ps.fx()
	if fx == nil {
		t.Skip("no emitter manager")
	}
	var run *animation.Action
	for _, a := range ps.hero.char.Actions.Actions {
		if h := a.Hit; h != nil && h.AnimScript.EmitterFlag != 0 && h.AnimScript.TerrainEmitterFlag == 1 &&
			len(h.AnimScript.Emitters) > 0 && h.AnimScript.Emitters[0].Used() {
			run = a
			break
		}
	}
	if run == nil {
		t.Skip("no terrain emitter run action")
	}
	saved, kind := ps.current, ps.mp.env.Weather.Kind
	defer func() { ps.current, ps.mp.env.Weather.Kind = saved, kind }()
	ps.mp.env.Weather.Kind = 0 // dry: rain and snow close the gate
	ps.current = run
	counts := map[int]int{}
	for _, dt := range []int{2, 33} {
		fx.dustAt = nil
		n0 := len(fx.systems)
		start := ps.mm.clock
		for ps.mm.clock-start < 5000 {
			ps.mm.clock += int64(dt)
			ps.terrainFX()
		}
		counts[dt] = len(fx.systems) - n0
	}
	t.Logf("dust spawns 2 ms %d, 33 ms %d", counts[2], counts[33])
	if counts[2] == 0 {
		t.Skip("terrain gate closed at the start pose")
	}
	if d := counts[2] - counts[33]; d < -1 || d > 1 {
		t.Fatalf("spawns 2 ms %d vs 33 ms %d", counts[2], counts[33])
	}
}

// TestRippleNoDraws: the rain ripple starts stopped (0x68B900 never calls
// 0x677250 and every shipped water has Ripple 0), so stepping it draws
// nothing from the gameplay generator.
func TestRippleNoDraws(t *testing.T) {
	fx := testFX(t)
	fx.defs["RIPPLE"] = fx.defs["FX"]
	s := fx.weatherSys(fxRipple)
	if s == nil {
		t.Fatal("no ripple")
	}
	before := fx.g.Seed()
	for i := 0; i < 30; i++ {
		s.sys.Stop()
		s.sys.StepDirect(33, uint32(33*i), fx.g)
	}
	if fx.g.Seed() != before {
		t.Fatal("ripple drew from the gameplay generator")
	}
}
