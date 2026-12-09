package particles

import (
	"os"
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

func fire(loop int) *resources.ParticleSystem {
	return &resources.ParticleSystem{
		Name: "fire", SourceBlending: 5, DestBlending: 2,
		Position: resources.PVec3{{Min: 0, Max: 0}, {Min: 0, Max: 0}, {Min: 4, Max: 4}},
		Sequences: []resources.PEventSequence{{
			Name:            "flame",
			LifeTime:        resources.PScalar{Min: 1, Max: 1},
			EmitRate:        resources.PScalar{Min: 10, Max: 10},
			EmitRadius:      resources.PVec3{{Min: -3, Max: 3, Random: true}, {Min: -3, Max: 3, Random: true}, {}},
			Gravity:         resources.PVec3{{}, {}, {Min: 50, Max: 50}},
			NumParticles:    5,
			Loop:            loop,
			HasLoop:         true,
			Texture:         "P_Glow_01",
			TextureNumber:   4,
			TexturePeriod:   0.25,
			InitialSize:     resources.PScalar{Min: 2, Max: 2},
			InitialColor:    resources.PColor{{Min: 255, Max: 255}, {Min: 255, Max: 255}, {Min: 255, Max: 255}, {Min: 200, Max: 200}},
			ColorKeys:       []resources.PKey{{T: 1, Color: resources.PColor{{Min: 255, Max: 255}, {Min: 255, Max: 255}, {Min: 255, Max: 255}, {Min: 0, Max: 0}}}},
			SizeKeys:        []resources.PKey{{T: 0.5, Scalar: resources.PScalar{Min: 6, Max: 6}}},
			InitialVelocity: resources.PVec3{{}, {}, {}},
		}},
	}
}

func TestEmissionLifetimeAndKeys(t *testing.T) {
	s := New(fire(1), [3]float32{100, 200, 0})
	cos := rng.New(1)
	s.Step(0.25, cos) // 2.5 particles due → 2 emitted
	if s.Count() != 2 {
		t.Fatalf("after 0.25 s: %d particles", s.Count())
	}
	peak := 0
	for i := 0; i < 10; i++ {
		s.Step(0.1, cos)
		peak = max(peak, s.Count())
	}
	if peak != 5 {
		t.Fatalf("live peak %d, want the NumParticles cap 5", peak)
	}
	bb := s.Billboards(nil)
	for _, b := range bb {
		if b.Pos[0] < 97 || b.Pos[0] > 103 || b.Pos[2] < 4 {
			t.Fatalf("billboard %+v outside the emitter", b)
		}
		if b.Color[3] > 200.0/255+1e-6 || b.Texture != "P_Glow_01" || b.SrcBlend != 5 || b.DstBlend != 2 {
			t.Fatalf("billboard %+v", b)
		}
		if b.Frame < 0 || b.Frame > 3 {
			t.Fatalf("frame %d", b.Frame)
		}
	}
	// Size key at 0.5: a particle at age 0.25 is halfway from 2 to 6.
	p := Particle{Age: 0.25, Life: 1, size0: 2, sizeKeys: []float32{6}}
	if got := lerpScalarKeys(fire(1).Sequences[0].SizeKeys, p.sizeKeys, p.size0, 0.25); got != 4 {
		t.Fatalf("size at t=0.25 = %v, want 4", got)
	}
	// Past the last key the value holds.
	if got := lerpScalarKeys(fire(1).Sequences[0].SizeKeys, p.sizeKeys, p.size0, 0.9); got != 6 {
		t.Fatalf("size at t=0.9 = %v, want 6", got)
	}

	s.Stop()
	for i := 0; i < 20; i++ {
		s.Step(0.1, cos)
	}
	if !s.Done() || s.Count() != 0 {
		t.Fatalf("stopped system not done: %d live", s.Count())
	}
}

func TestNonLoopingFinishesAndDeterminism(t *testing.T) {
	run := func(seed uint32) []Billboard {
		s := New(fire(0), [3]float32{})
		cos := rng.New(seed)
		var out []Billboard
		for i := 0; i < 40; i++ {
			s.Step(1.0/30, cos)
		}
		out = s.Billboards(out)
		return out
	}
	a, b := run(5), run(5)
	if len(a) != len(b) {
		t.Fatal("same seed, different counts")
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("same seed, different particle %d", i)
		}
	}
	c := run(6)
	same := len(a) == len(c)
	for i := 0; same && i < len(a); i++ {
		same = a[i] == c[i]
	}
	if same {
		t.Fatal("different seeds gave identical particles")
	}

	s := New(fire(0), [3]float32{})
	cos := rng.New(1)
	for i := 0; i < 90; i++ {
		s.Step(1.0/30, cos)
	}
	if !s.Done() {
		t.Fatalf("Loop 0 system still running after 3 s (%d live)", s.Count())
	}
}

func TestOrbit(t *testing.T) {
	p := rotateAbout([3]float32{10, 0, 5}, [3]float32{0, 0, 0}, [3]float32{0, 0, 1}, 3.14159265/2)
	if p[0] > 1e-4 || p[1] < 9.9999 || p[2] != 5 {
		t.Fatalf("quarter turn = %v", p)
	}
}

// TestShippedSystems runs every shipped particle system for two seconds (T1).
func TestShippedSystems(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	defs, err := resources.LoadParticleSystems(fsys)
	if err != nil {
		t.Fatal(err)
	}
	cos := rng.New(1)
	peak, total := 0, 0
	for name, def := range defs {
		s := New(def, [3]float32{1000, 1000, 0})
		for i := 0; i < 60; i++ {
			s.Step(1.0/30, cos)
			if n := s.Count(); n > peak {
				peak = n
			}
		}
		for _, b := range s.Billboards(nil) {
			for _, v := range b.Pos {
				if v != v {
					t.Fatalf("%s: NaN particle", name)
				}
			}
		}
		total += s.Count()
	}
	t.Logf("%d systems run 2 s: %d live particles in total, peak %d in one system", len(defs), total, peak)
}
