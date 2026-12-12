package engine

import (
	"testing"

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
	fx := newParticleFX(nil, 5)
	fx.defs["FX"] = rendering.CompileParticleSystem(ps)
	return fx
}

// TestParticleFXFrameLength: the emitters run in whole 33 ms steps, so 2 ms
// and 33 ms frames give the same particles.
func TestParticleFXFrameLength(t *testing.T) {
	var got [2][]rendering.Particle
	for i, dt := range []int{2, 33} {
		fx := testFX(t)
		if fx.spawn("fx.txt", [3]float32{100, 200, 0}, [3]float32{10, 0, 5}, 90, 66, 0, 0) == nil {
			t.Fatal("spawn")
		}
		for ms := 0; ms < 3300; ms += dt {
			fx.tick(dt)
		}
		got[i] = append([]rendering.Particle(nil), fx.systems[0].sys.Seqs[0].Slots()...)
	}
	live := 0
	for k := range got[0] {
		if got[0][k] != got[1][k] {
			t.Fatalf("slot %d: 2 ms %+v vs 33 ms %+v", k, got[0][k], got[1][k])
		}
		if got[0][k].Alive() {
			live++
		}
	}
	if live == 0 {
		t.Fatal("no live particles")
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
