package rendering

import (
	"testing"

	"joanofarc/internal/resources"
)

const testPScript = `ParticleSystem " t " 1.00
{
   Position = XYZ(0.00,0.00,10.00)
   SourceBlending = 5
   DestBlending = 6

   EventSequence " burst "
   {
      LifeTime = random(1.00,1.00)
      EmitRate = random(100,100)
      EmitRadius = XYZ(random(0.00,0.00),random(0.00,0.00),random(0.00,0.00))
      Gravity = XYZ(0.00,0.00,0.00)
      FollowCamera = 1
      Texture = " blood "
      NumParticles = 10
      Loop = 1

      Initial Velocity = XYZ(random(10.00,10.00), random(0.00,0.00), random(0.00,0.00))
      Initial Size = random(10.00,10.00)
      Initial Color = RGBA(random(255,255), random(255,255), random(255,255), random(255,255))

      Fade So At 1.00 Color = RGBA(random(255,255),random(255,255),random(255,255),random(0,0))
      Fade So At 0.50 Size = random(20.00,20.00)
   }

   EventSequence " stream "
   {
      LifeTime = random(0.50,0.50)
      EmitRate = random(30,30)
      FollowCamera = 1
      NumParticles = 3
      Loop = 0
      TextureNumber = 4
      TexturePeriod = 0.1

      Initial Velocity = XYZ(random(0.00,0.00), random(0.00,0.00), random(0.00,0.00))
      Initial Size = random(5.00,5.00)
      Initial Color = RGBA(random(255,255), random(255,255), random(255,255), random(255,255))
   }
}
`

func testPSystemDef(t *testing.T) *PSystemDef {
	t.Helper()
	ps, err := resources.ParseParticleSystem([]byte(testPScript))
	if err != nil {
		t.Fatal(err)
	}
	return CompileParticleSystem(ps)
}

func TestCompileParticleEvents(t *testing.T) {
	d := testPSystemDef(t)
	if d.Src != 5 || d.Dst != 6 || d.Position[2] != 10 || len(d.Seqs) != 2 {
		t.Fatalf("system %+v", d)
	}
	e := d.Seqs[0]
	if !e.Loop || e.MaxLive != 10 || e.DelayMs != 0 {
		t.Fatalf("burst %+v", e)
	}
	// Initials at 0 (velocity, size, colour), size fade 0.5, colour fade 1.0.
	want := []struct {
		k    PEventKind
		t    float32
		fade bool
		next int
	}{{PEvVelocity, 0, false, -1}, {PEvSize, 0, false, 3}, {PEvColor, 0, false, 4}, {PEvSize, 0.5, true, -1}, {PEvColor, 1, true, -1}}
	if len(e.Events) != len(want) {
		t.Fatalf("%d events", len(e.Events))
	}
	for i, w := range want {
		g := e.Events[i]
		if g.Kind != w.k || g.T != w.t || g.Fade != w.fade || g.Next != w.next {
			t.Fatalf("event %d = %+v, want %+v", i, g, w)
		}
	}
}

// TestParticleEventRates: the initial events snap the values and set the
// rates toward the next fade (size 10 -> 20 over 0.5 s, alpha 255 -> 0 over
// 1 s); the colour bytes are re-truncated every step.
func TestParticleEventRates(t *testing.T) {
	d := testPSystemDef(t)
	m := NewPEmitter(&d.Seqs[0])
	m.Start(0)
	g := &testLCG{seed: 7}
	m.Update(0.05, 0, [3]float32{}, [3]float32{}, 0, g) // 100/s * 0.05 = 5 spawns
	if m.Live() != 5 {
		t.Fatalf("live %d", m.Live())
	}
	p := m.Slots()[0]
	if p.Size != 10 || p.SizeRate != 20 || p.RGBA != [4]uint8{255, 255, 255, 255} || p.CRate[3] != -255 || p.Vel[0] != 10 {
		t.Fatalf("spawned %+v", p)
	}
	// One 0.1 s step: alpha 255 - 25.5 = 229.5 -> 229, size 12, x += 1.
	before := p.Pos[0]
	m.Update(0.1, 100, [3]float32{}, [3]float32{}, 0, g)
	q := m.Slots()[0]
	age := q.Age
	if q.RGBA[3] >= 230 || q.Size <= 10 || q.Pos[0] <= before || age < 0.1 {
		t.Fatalf("after step %+v", q)
	}
}

// TestLoopSequenceStopsAfterMaxSpawns: Loop 1 (E+0x138) counts spawns and
// ends emission at NumParticles; Loop 0 keeps emitting but never exceeds
// NumParticles live particles.
func TestLoopSequenceStopsAfterMaxSpawns(t *testing.T) {
	d := testPSystemDef(t)
	burst, stream := NewPEmitter(&d.Seqs[0]), NewPEmitter(&d.Seqs[1])
	burst.Start(0)
	stream.Start(0)
	g := &testLCG{seed: 1}
	spawned := 0
	for i := 0; i < 90; i++ { // 3 s
		now := uint32(i * 33)
		n0 := burst.Live()
		burst.Update(0.033, now, [3]float32{}, [3]float32{}, 0, g)
		if burst.Live() > n0 {
			spawned += burst.Live() - n0
		}
		stream.Update(0.033, now, [3]float32{}, [3]float32{}, 0, g)
		if stream.Live() > 3 {
			t.Fatalf("stream live %d > 3", stream.Live())
		}
	}
	if spawned != 10 || burst.Live() != 0 || !burst.finished {
		t.Fatalf("burst spawned %d live %d finished %v", spawned, burst.Live(), burst.finished)
	}
	if stream.Live() == 0 {
		t.Fatal("stream stopped")
	}
}

// TestPSystemEndAndLazyUpdate: an emitter past its end time stops emitting
// and is dropped once empty; one out of view whose plane holds quads is
// stepped only after the ID*100 + 10000 ms period, that lazy step builds no
// quads, so the next update takes the full step again (0x41AB50).
func TestPSystemEndAndLazyUpdate(t *testing.T) {
	d := testPSystemDef(t)
	g := &testLCG{seed: 3}
	s := NewPSystem(d, [3]float32{100, 0, 0}, 0, 0, 500, 1)
	alive := true
	now := uint32(0)
	for i := 0; i < 200 && alive; i++ {
		now += 33
		alive = s.Tick(now, 33, true, g)
	}
	if alive || now > 2000 {
		t.Fatalf("system not dropped (alive %v at %d ms)", alive, now)
	}
	s = NewPSystem(d, [3]float32{}, 0, 0, 0, 2)
	s.Tick(33, 33, true, g)
	n := s.Seqs[1].Live()
	if !s.HasQuads() {
		t.Fatal("full step built no quads")
	}
	for now := uint32(66); now <= 10166; now += 33 {
		s.Tick(now, 33, false, g)
	}
	if s.lastMs != 33 || s.Seqs[1].Live() != n {
		t.Fatalf("invisible emitter stepped early: last %d", s.lastMs)
	}
	s.Tick(10300, 33, false, g)
	if s.lastMs != 10300 || s.HasQuads() {
		t.Fatalf("lazy step missing or built quads: last %d quads %v", s.lastMs, s.HasQuads())
	}
	s.Tick(10333, 33, false, g)
	if s.lastMs != 10333 {
		t.Fatalf("empty plane did not take the full step: last %d", s.lastMs)
	}
	// Without quads an emitter out of view is stepped every update.
	e := NewPSystem(d, [3]float32{}, 0, 100000, 0, 3)
	e.Tick(100000, 33, false, g)
	if e.lastMs != 100000 {
		t.Fatalf("first step skipped: last %d", e.lastMs)
	}
}

func TestParticleSimDeterministic(t *testing.T) {
	d := testPSystemDef(t)
	run := func() []Particle {
		g := &testLCG{seed: 11}
		s := NewPSystem(d, [3]float32{1, 2, 3}, 0, 0, 0, 1)
		for now := uint32(33); now < 1500; now += 33 {
			s.Tick(now, 33, true, g)
		}
		return append(append([]Particle(nil), s.Seqs[0].Slots()...), s.Seqs[1].Slots()...)
	}
	a, b := run(), run()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("slot %d differs", i)
		}
	}
}

func TestPackParticleVertices(t *testing.T) {
	b := PackParticleVertices(nil, []ParticleVertex{{Pos: [3]float32{1, 2, 3}, ARGB: 0x80FF0000, U: 0.5, V: 1}})
	if len(b) != 48 || b[32+3] != 0x3F || b[44+3] == 0 {
		t.Fatalf("packed % x", b)
	}
}
