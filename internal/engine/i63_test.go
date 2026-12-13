package engine

import (
	"math"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/input"
	"joanofarc/internal/resources"
)

// i63 Q5: local +X of the in-flight model maps to the flight direction.
func TestShotMatrixForwardIsPlusX(t *testing.T) {
	vel := [3]float32{3, 4, -5}
	m := shotMatrix([3]float32{}, vel)
	got := m.Mul4x1(mgl32.Vec4{1, 0, 0, 0}).Vec3()
	want := mgl32.Vec3(vel).Normalize()
	if got.Sub(want).Len() > 1e-5 {
		t.Fatalf("M*(1,0,0) = %v, want %v", got, want)
	}
}

// i63 Q6.4: F11 hides bars and names together (no frozen label state).
func TestF11HidesNameLabels(t *testing.T) {
	var f overheadFlags
	f.reset()
	f.toggle()
	if f.barsOn() || f.nameOn() {
		t.Fatal("F11 must hide bars and names")
	}
	f.toggle()
	if !f.barsOn() || !f.nameOn() {
		t.Fatal("a second F11 shows them again")
	}
}

// i63 Q6.2: the glyph mesh is about 1.02 screen px per font px at 768 lines.
func TestNameGlyphScale(t *testing.T) {
	if math.Abs(nameGlyphScale-1.02) > 0.005 {
		t.Fatalf("glyph scale %v", nameGlyphScale)
	}
}

// i63 Q6.5: the 0x44AC60 kind 2 class filter.
func TestRTSItemKind2Filter(t *testing.T) {
	cb, _, _ := synthetic(t)
	ps := cb.ps
	nation := ps.heroNation() // 2
	mk := func(class int, nat int) *structure.Structure {
		return structure.New(1, &structure.Proto{Class: class, HP: 100}, [3]float32{}, 0, nat)
	}
	gate := mk(structure.ClassGate, 1)
	if ps.rtsItemKind2(gate, nation) {
		t.Fatal("gate with FinalState 0 is not a target")
	}
	gate.FinalState = 1
	if !ps.rtsItemKind2(gate, nation) {
		t.Fatal("closed hostile gate with FinalState 1 is a target")
	}
	gate.State = structure.GateOpen
	if ps.rtsItemKind2(gate, nation) {
		t.Fatal("gate already in its final state is not a target")
	}
	if ps.rtsItemKind2(mk(structure.ClassWall, 2), nation) || ps.rtsItemKind2(mk(structure.ClassKeg, 0), nation) {
		t.Fatal("friendly wall / nation-0 keg are not targets")
	}
	if !ps.rtsItemKind2(mk(structure.ClassWall, 1), nation) || !ps.rtsItemKind2(mk(structure.ClassKeg, 1), nation) {
		t.Fatal("hostile wall / keg are targets")
	}
	box := mk(structure.ClassBox, 2)
	if !ps.rtsItemKind2(box, nation) {
		t.Fatal("a box without OpenWithInteract is a target, no hostility test")
	}
	box.Proto.OpenWithInteract = true
	if ps.rtsItemKind2(box, nation) {
		t.Fatal("OpenWithInteract box is not a target")
	}
	if ps.rtsItemKind2(mk(structure.ClassObstacle, 1), nation) {
		t.Fatal("other classes are not kind 2")
	}
}

// i63 Q7: the RTS branch of 0x432300 sets +0x102 = 1 on the new hero and
// stops before the task steps; outside RTS the task is saved only when
// task != 0 || p1 == 0, and the old hero's saved block is reset to (0, 0, 1).
func TestRebindStateRTSAndTaskRules(t *testing.T) {
	cb, a, v := synthetic(t)
	ps := cb.ps
	h := &unitsHost{ents: ps.mp.ents}
	ps.mp.script = &missionScript{unitsHost: h, changes: map[int32]bool{}}
	ps.rts = input.NewRTS()
	ps.rts.Active = true
	h.State().Main[1] = a.rec
	ra, rv := cb.record(a), cb.record(v)
	rv.Raw[0x2A5], rv.Raw[0x23F] = 7, 1
	ps.rebindState(v.rec)
	if rv.Raw[0x102] != 1 || rv.Raw[0x23F] != 0 || rv.Raw[0x2A5] != 7 || rv.Raw[0x2BE] != 0 || ra.Raw[0x102] != 1 {
		t.Fatalf("RTS rebind: new +0x102 %d +0x23F %d task %d saved %d", rv.Raw[0x102], rv.Raw[0x23F], rv.Raw[0x2A5], rv.Raw[0x2BE])
	}
	ps.rts.Active = false
	// Back to a: a holds task 0 with p1 3 (a HOLD mark): not saved, not cleared.
	ra.Raw[0x2A5], ra.Raw[0x2AA] = 0, 3
	rv.Raw[0x2BE] = 5 // v's saved task comes back
	ps.rebindState(a.rec)
	if ra.Raw[0x2AA] != 3 || ra.Raw[0x2BE] != 0 {
		t.Fatal("task 0 with p1 != 0 is neither saved nor cleared")
	}
	if rv.Raw[0x2A5] != 5 || rv.Raw[0x2BE] != 0 || rv.Raw[0x2BE+5] != 1 {
		t.Fatalf("old hero restore: task %d saved %d p1 %d", rv.Raw[0x2A5], rv.Raw[0x2BE], rv.Raw[0x2BE+5])
	}
	// The (0, 0, 1) mark blocks a second restore.
	rv.Raw[0x2A5] = 9
	ps.rebindState(v.rec)
	ps.rebindState(a.rec)
	if rv.Raw[0x2A5] != 9 {
		t.Fatalf("saved (0,0,1) must not be restored, task %d", rv.Raw[0x2A5])
	}
}

// i63 Q1: the shipped rts_aim template is 5 keys 0..1600 ms at distance 800
// with pitches 45, 45, 45, 40, 45.
func TestRTSAimTemplateShipped(t *testing.T) {
	fsys, _ := saveTestFS(t)
	tracks, err := resources.LoadCM(fsys, "resource/rts.cm")
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range tracks {
		if tr.TrackName != input.RTSAimTrack {
			continue
		}
		v := [5]float32{45, 45, 45, 40, 45}
		if len(tr.Keyframes) != 5 {
			t.Fatalf("rts_aim has %d keys", len(tr.Keyframes))
		}
		for i, k := range tr.Keyframes {
			if k.FrameTimeMS != float32(400*i) || k.CamDist != 800 || k.VDir != v[i] || k.Z != 0 {
				t.Fatalf("rts_aim key %d: %+v", i, k)
			}
		}
		return
	}
	t.Fatal("rts.cm has no rts_aim")
}
