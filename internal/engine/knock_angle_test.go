package engine

import (
	"encoding/binary"
	"math"
	"testing"

	"joanofarc/internal/animation"
)

func TestKnockByteAngleTables(t *testing.T) {
	cases := []struct {
		deg  float32
		want uint8
	}{{0, 0}, {90, 64}, {180, 128}, {270, 192}, {-90, 192}, {-0.5, 0}, {359.9, 255}, {1.3, 0}, {1.5, 1}}
	for _, c := range cases {
		if got := knockByteAngle(c.deg); got != c.want {
			t.Errorf("knockByteAngle(%v) = %d want %d", c.deg, got, c.want)
		}
	}
	for b := 0; b < 256; b++ {
		r := float64(b) * math.Pi / 128
		if math.Abs(float64(byteCos(uint8(b)))-math.Cos(r)) > 1e-6 || math.Abs(float64(byteSin(uint8(b)))-math.Sin(r)) > 1e-6 {
			t.Fatalf("byte %d: cos %v sin %v", b, byteCos(uint8(b)), byteSin(uint8(b)))
		}
	}
}

// i34 1.6: the ordinary melee knock goes along the bearing attacker -> victim,
// quantised to a byte angle.
func TestMeleeKnockBackOrdinaryQuantised(t *testing.T) {
	cb, a, v := synthetic(t)
	v.act.pos = [3]float32{50 + 30, 1, 0} // bearing ~1.9 deg -> byte 1
	a.action = 0x1C
	cb.meleeKnockBack(a, v, 3000, 500, 1)
	r := math.Pi / 128
	if d := v.knockDir; math.Abs(float64(d[0])-math.Cos(r)) > 1e-6 || math.Abs(float64(d[1])-math.Sin(r)) > 1e-6 {
		t.Fatalf("knockDir %v, want byte angle 1", d)
	}
}

// i34 1.6: H_RUN trample throws the victim sideways: heading+90 when the
// victim is on the attacker's left (rel < 0), heading-90 otherwise.
func TestMeleeKnockBackSideOn(t *testing.T) {
	for _, c := range []struct {
		y    float32
		want [2]float32
	}{{10, [2]float32{0, 1}}, {-10, [2]float32{0, -1}}, {0, [2]float32{0, -1}}} {
		cb, a, v := synthetic(t)
		a.action = 0x46 // H_RUN, attacker faces +X
		v.act.pos = [3]float32{80, c.y, 0}
		cb.meleeKnockBack(a, v, 3000, 500, 1)
		d := v.knockDir
		if math.Abs(float64(d[0]-c.want[0])) > 1e-6 || math.Abs(float64(d[1]-c.want[1])) > 1e-6 {
			t.Errorf("victim y=%v: knockDir %v want %v", c.y, d, c.want)
		}
	}
}

// The mounted branch needs action 0x49, an event item and a running horse.
func TestMeleeKnockBackMountedNeedsRunningHorse(t *testing.T) {
	cb, a, v := synthetic(t)
	a.action = 0x49
	a.sw = &swing{action: 0x49}
	v.act.pos = [3]float32{80, 10, 0}
	if cb.sideKnock(a) {
		t.Fatal("unmounted 0x49 must not knock side-on")
	}
	// Mount a on a stand-in horse (the hero cunit) and give the swing an item.
	ar, _ := cb.ps.mp.ents.Units.Get(int32(a.rec))
	binary.LittleEndian.PutUint16(ar.Raw[unitOffMount:], uint16(cb.hero))
	horse := cb.units[cb.hero]
	if cb.sideKnock(a) {
		t.Fatal("no event item: must not knock side-on")
	}
	a.sw.hit = &animation.HitScript{}
	if cb.sideKnock(a) {
		t.Fatal("horse not running: must not knock side-on")
	}
	horse.action = 0x0B
	if !cb.sideKnock(a) {
		t.Fatal("mounted attack on a running horse must knock side-on")
	}
}

// Side-on knock-back distance does not depend on the frame length.
func TestSideKnockFrameLengthIndependent(t *testing.T) {
	run := func(dt int) float32 {
		cb, a, v := synthetic(t)
		a.action = 0x46
		v.act.pos = [3]float32{80, 10, 0}
		cb.meleeKnockBack(a, v, 3000, 500, 1)
		y0 := cb.pos(v)[1]
		for e := 0; e < 330; e += dt {
			cb.stepKnock(dt)
		}
		return cb.pos(v)[1] - y0
	}
	a, b := run(33), run(2)
	if a <= 0 || math.Abs(float64(a-b)) > 0.1 {
		t.Fatalf("side knock 33ms %v vs 2ms %v", a, b)
	}
}
