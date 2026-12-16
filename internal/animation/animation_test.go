package animation

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"joanofarc/internal/resources"
)

func near(a, b, eps float32) bool { return float32(math.Abs(float64(a-b))) <= eps }

func nearAffine(a, b Affine, eps float32) bool {
	for i := range a {
		for j := range a[i] {
			if !near(a[i][j], b[i][j], eps) {
				return false
			}
		}
	}
	return true
}

func translate(x, y, z float32) Affine {
	return Affine{{1, 0, 0, x}, {0, 1, 0, y}, {0, 0, 1, z}}
}

// rotZ is a rotation about +Z by deg (counter-clockwise).
func rotZ(deg float64, tx, ty, tz float32) Affine {
	s, c := math.Sincos(deg * math.Pi / 180)
	return Affine{{float32(c), float32(-s), 0, tx}, {float32(s), float32(c), 0, ty}, {0, 0, 1, tz}}
}

func TestAffineMath(t *testing.T) {
	r := rotZ(90, 1, 2, 3)
	if got := r.Apply([3]float32{1, 0, 0}); !near(got[0], 1, 1e-6) || !near(got[1], 3, 1e-6) || got[2] != 3 {
		t.Fatalf("Apply = %v, want [1 3 3]", got)
	}
	if got := r.ApplyDir([3]float32{1, 0, 0}); !near(got[0], 0, 1e-6) || !near(got[1], 1, 1e-6) {
		t.Fatalf("ApplyDir = %v", got)
	}
	tr := translate(10, 0, 0)
	m := tr.Mul(&r) // r first, then translate
	if got := m.Apply([3]float32{1, 0, 0}); !near(got[0], 11, 1e-6) || !near(got[1], 3, 1e-6) {
		t.Fatalf("Mul.Apply = %v", got)
	}
	// Mat4 is column-major: column 3 holds the translation, and
	// M·(x,y,z,1) computed GL-style equals Apply.
	c := r.Mat4()
	p := [3]float32{0.5, -2, 4}
	var gl [3]float32
	for i := 0; i < 3; i++ {
		gl[i] = c[i]*p[0] + c[4+i]*p[1] + c[8+i]*p[2] + c[12+i]
	}
	if want := r.Apply(p); !near(gl[0], want[0], 1e-5) || !near(gl[1], want[1], 1e-5) || !near(gl[2], want[2], 1e-5) {
		t.Fatalf("GL Mat4 product %v != Apply %v", gl, want)
	}
	if c[12] != 1 || c[13] != 2 || c[14] != 3 || c[15] != 1 || AffineFromMat4(c) != r {
		t.Fatalf("Mat4 layout %v", c)
	}
}

func TestTrackSampling(t *testing.T) {
	tr := Track{
		Times: []float32{0, 100, 100, 200},
		Keys:  []Affine{translate(0, 0, 0), translate(10, 0, 0), translate(50, 0, 0), translate(60, 0, 0)},
	}
	cases := []struct {
		t    float32
		want float32
	}{
		{-5, 0}, {0, 0}, {25, 2.5}, {99, 9.9}, {100, 50}, {150, 55}, {200, 60}, {300, 60},
	}
	for _, c := range cases {
		if got := tr.Sample(c.t); !near(got[0][3], c.want, 1e-4) {
			t.Errorf("Sample(%v).tx = %v, want %v", c.t, got[0][3], c.want)
		}
	}
	// At every key time with a unique time, the sample is the key exactly.
	for k, tm := range tr.Times {
		if k == 1 || k == 2 {
			continue // duplicated time: the later key wins
		}
		if got := tr.Sample(tm); got != tr.Keys[k] {
			t.Errorf("key %d at %v: %v != %v", k, tm, got, tr.Keys[k])
		}
	}
	if (&Track{}).Sample(5) != Identity {
		t.Error("empty track should sample Identity")
	}
}

// testLibrary: 3 bones (root, spine, hand) with two clips; the hand moves
// along +X in "f_swing" from 0 to 100 over 1000 ms.
func testLibrary(name string, boneNames []string) *Library {
	lib := &Library{Name: name, Skeleton: NewSkeletonFromNames(boneNames, []int{-1, 0, 1})}
	for b := range boneNames {
		tr := Track{Times: []float32{0, 500, 2000, 3000}, Keys: []Affine{translate(0, 0, float32(b)), translate(0, 0, float32(b)), translate(0, 0, float32(b)), translate(0, 0, float32(b))}}
		if boneNames[b] == "Bip01 R Hand" {
			tr.Keys = []Affine{translate(0, 0, 0), translate(5, 0, 0), translate(0, 0, 0), translate(100, 0, 0)}
		}
		lib.Tracks = append(lib.Tracks, tr)
	}
	lib.Clips = []Clip{{Name: "f_idle", StartMs: 0, EndMs: 500}, {Name: "f_swing", StartMs: 2000, EndMs: 3000}}
	lib.indexClips()
	return lib
}

func TestRigBindsByName(t *testing.T) {
	lib := testLibrary("lib", []string{"Bip01", "Bip01 Spine", "Bip01 R Hand"})
	// Mesh skeleton lists the bones in another order, with other case, plus a
	// bone the library does not animate.
	rig := NewRig(NewSkeletonFromNames([]string{"bip01 r hand", "BIP01", "Bip01 Spine", "Bip01 Ponytail1"}, []int{2, -1, 1, 2}), 4)
	if got := rig.Binding(lib); !reflect.DeepEqual(got, []int{2, 0, 1, -1}) {
		t.Fatalf("Binding = %v", got)
	}
	if got := rig.Unbound(lib); !reflect.DeepEqual(got, []int{3}) {
		t.Fatalf("Unbound = %v", got)
	}
	clip, ok := lib.Clip("F_SWING")
	if !ok {
		t.Fatal("clip lookup is not case-insensitive")
	}
	pose := make([]Affine, 4)
	rig.SampleClip(lib, clip, 500, pose)
	if !near(pose[0][0][3], 50, 1e-4) || pose[1] != translate(0, 0, 0) || pose[3] != Identity {
		t.Fatalf("pose = %v", pose)
	}
	// Anonymous rig (mesh without .AM3) of the same size binds by index.
	anon := NewRig(nil, 3)
	if got := anon.Binding(lib); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Fatalf("anonymous Binding = %v", got)
	}
}

func TestAnimatorBlendTiming(t *testing.T) {
	lib := testLibrary("lib", []string{"Bip01", "Bip01 Spine", "Bip01 R Hand"})
	rig := NewRig(lib.Skeleton, 3)
	an := NewAnimator(rig)
	idle, _ := lib.Clip("f_idle")
	swing, _ := lib.Clip("f_swing")

	an.Play(lib, idle, PlayOptions{Loop: true})
	an.Advance(250) // hand at 2.5 (idle: 0 → 5 over 500 ms)
	if got := an.Pose()[2][0][3]; !near(got, 2.5, 1e-4) {
		t.Fatalf("idle hand x = %v", got)
	}
	an.Play(lib, swing, PlayOptions{BlendMs: 100})
	if w := an.BlendWeight(); w != 0 {
		t.Fatalf("weight right after Play = %v", w)
	}
	if got := an.Pose()[2][0][3]; !near(got, 2.5, 1e-4) {
		t.Fatalf("blend start must equal the captured pose, got %v", got)
	}
	// Tick cadence 33/33/34 ms (doc 07 §4).
	wantW := []float32{0.33, 0.66, 1}
	for i, dt := range []int{33, 33, 34} {
		an.Advance(dt)
		if w := an.BlendWeight(); !near(w, wantW[i], 1e-6) {
			t.Fatalf("tick %d weight %v, want %v", i, w, wantW[i])
		}
	}
	// 100 ms into the swing: clip hand x = 10; blend done.
	if got := an.Pose()[2][0][3]; !near(got, 10, 1e-3) {
		t.Fatalf("after blend hand x = %v, want 10", got)
	}
	// Mid-blend value: from 2.5 to clip value, linear.
	an2 := NewAnimator(rig)
	an2.Play(lib, idle, PlayOptions{Loop: true})
	an2.Advance(250)
	an2.Play(lib, swing, PlayOptions{BlendMs: 200})
	an2.Advance(100) // w = 0.5, clip x = 10 → 0.5·2.5 + 0.5·10
	if got := an2.Pose()[2][0][3]; !near(got, 6.25, 1e-3) {
		t.Fatalf("mid-blend hand x = %v, want 6.25", got)
	}
	an.Advance(1000)
	if !an.Finished() || an.LocalMs() != 1000 {
		t.Fatalf("non-looping clip: finished=%v local=%v", an.Finished(), an.LocalMs())
	}
}

func TestStepSpansWrap(t *testing.T) {
	st := Step{FromMs: 480, ToMs: 1020, DurationMs: 500, Loop: true}
	want := [][2]float32{{480, 500}, {0, 500}, {0, 20}}
	if got := st.Spans(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Spans = %v, want %v", got, want)
	}
	if got := (Step{FromMs: 0, ToMs: 33, DurationMs: 500}).Spans(); !reflect.DeepEqual(got, [][2]float32{{0, 33}}) {
		t.Fatalf("Spans = %v", got)
	}
}

// Values from Resource\animscr.res JOAN_ATK_A (doc 04 §10b).
func joanAtkA() *HitScript {
	return &HitScript{resources.AnimScript{
		Code: "JOAN_ATK_A", StartTime: 267, EndTime: 500, Range: 74, StartForceTime: 167,
		StartVerticalAngle: -45, EndVerticalAngle: 45, StartHorizontalAngle: -50, EndHorizontalAngle: 30,
		EmitterFlag: 1,
		Emitters: []resources.AnimEmitter{
			{FileName: "none", StartTime: 0, EndTime: 3000},
			{FileName: "Joan_B", StartTime: 0, EndTime: 800},
		},
	}}
}

func TestHitWindow(t *testing.T) {
	h := joanAtkA()
	for _, c := range []struct {
		t    int
		want bool
	}{{266, false}, {267, true}, {400, true}, {500, true}, {501, false}} {
		if got := h.Active(c.t, 317); got != c.want {
			t.Errorf("Active(%d) = %v", c.t, got)
		}
	}
	// JOAN_ATK_ENERGY_A: EndTime 0 → open until the clip ends.
	e := &HitScript{resources.AnimScript{StartTime: 1150, EndTime: 0}}
	if s, end := e.Window(1800); s != 1150 || end != 1800 {
		t.Fatalf("open window = %d..%d", s, end)
	}
	if s, end := e.Window(900); s != 1150 || end != 1150 {
		t.Fatalf("clip shorter than start: %d..%d", s, end)
	}
}

func TestHitCone(t *testing.T) {
	h := joanAtkA() // range 74, horizontal -50..30, vertical ±45
	at := func(deg, dist, dz float64) [3]float32 {
		s, c := math.Sincos(deg * math.Pi / 180)
		return [3]float32{float32(c * dist), float32(s * dist), float32(dz)}
	}
	o := [3]float32{}
	cases := []struct {
		name    string
		heading float32
		target  [3]float32
		want    bool
	}{
		{"ahead", 0, at(0, 50, 0), true},
		{"out of range", 0, at(0, 75, 0), false},
		{"at range", 0, at(0, 74, 0), true},
		{"right edge -50", 0, at(49.9, 50, 0), true},
		{"beyond right -51", 0, at(51, 50, 0), false},
		{"left edge 30", 0, at(-29.9, 50, 0), true},
		{"beyond left 31", 0, at(-31, 50, 0), false},
		{"behind", 0, at(180, 50, 0), false},
		{"heading rotates cone", 90, at(100, 50, 0), true},
		{"heading rotates cone (out)", 90, at(0, 50, 0), false},
		{"too high (elev 50)", 0, at(0, 40, 40*math.Tan(50*math.Pi/180)), false},
		{"high but inside (elev 40)", 0, at(0, 40, 40*math.Tan(40*math.Pi/180)), true},
		{"range is horizontal", 0, at(0, 70, 30), true},
		{"same position", 0, o, true},
	}
	for _, c := range cases {
		if got := h.InCone(o, c.heading, c.target); got != c.want {
			t.Errorf("%s: InCone = %v, want %v", c.name, got, c.want)
		}
	}
	// Wrapped and full spans seen in animscr.res.
	for _, c := range []struct {
		a, s, e float64
		want    bool
	}{
		{170, -180, 180, true}, {-179, -180, 180, true},
		{100, -260, 45, true}, // span 305° from -260 (= 100°) ccw to 45
		{60, -260, 45, false},
		{-20, 180, -10, false}, // start > end: plain [min,max] = [-10,180] (0x5048B0)
		{10, 180, -10, true},
	} {
		if got := angleInSpan(c.a, c.s, c.e); got != c.want {
			t.Errorf("angleInSpan(%v, %v..%v) = %v", c.a, c.s, c.e, got)
		}
	}
}

func TestActionFindAndEvents(t *testing.T) {
	lib := testLibrary("joan_of_arc", []string{"Bip01", "Bip01 Spine", "Bip01 R Hand"})
	rows := []resources.ActionRow{
		{AnimCode: "DEFAULT", Position: "STAND", Movement: "IDLE", ItemUsing: "1SWORD", BlendTime: 200, UpperFile: "joan_of_arc", UpperName: "F_IDLE"},
		{AnimCode: "DEFAULT", Position: "STAND", Movement: "ATTACK", Combo: "A", ItemUsing: "1SWORD", BlendTime: 10, UpperFile: "joan_of_arc", UpperName: "F_SWING", Script: "JOAN_ATK_A", Sound1: "A", SoundTime1: 0},
		{AnimCode: "DEFAULT", Position: "STAND", Movement: "ATTACK", Combo: "AA", BlendTime: 10, UpperFile: "joan_of_arc", UpperName: "F_MISSING", Script: "NOPE", Sound1: "AA", SoundTime1: 100},
		{AnimCode: "DEFAULT", Position: "JUMP", Movement: "IDLE", UpperFile: "missing_lib", UpperName: "F_IDLE"},
	}
	scripts := resources.NewAnimScriptCatalogue([]resources.AnimScript{joanAtkA().AnimScript})
	set, problems := NewActionSet("JOAN", rows, func(name string) (*Library, error) {
		if name == "joan_of_arc" {
			return lib, nil
		}
		return nil, fmt.Errorf("library %q not found", name)
	}, scripts)
	if len(problems) != 3 { // missing clip, missing script, missing library
		t.Fatalf("problems = %v", problems)
	}
	a, ok := set.Find(ActionKey{Position: "stand", Movement: "attack", Combo: "a"})
	if !ok || !a.HasClip || a.Hit == nil || a.BlendMs() != 10 || a.DurationMs() != 1000 {
		t.Fatalf("Find attack A = %+v", a)
	}
	if idle, ok := set.Find(ActionKey{Position: "STAND", Movement: "IDLE"}); !ok || idle.Row.UpperName != "F_IDLE" {
		t.Fatal("idle not found")
	}
	if _, ok := set.Find(ActionKey{Position: "STAND", Movement: "RUN"}); ok {
		t.Fatal("RUN should not match")
	}
	ev := a.Events()
	kinds := []EventKind{}
	times := []int{}
	for _, e := range ev {
		kinds = append(kinds, e.Kind)
		times = append(times, e.AtMs)
	}
	if !reflect.DeepEqual(times, []int{0, 0, 167, 267, 500, 800}) ||
		!reflect.DeepEqual(kinds, []EventKind{EventSound, EventEmitterStart, EventForceStart, EventHitStart, EventHitEnd, EventEmitterEnd}) {
		t.Fatalf("events = %+v", ev)
	}
	// The time-0 events fire on the first Advance after Play; the next tick
	// reports nothing until 167 ms.
	rig := NewRig(lib.Skeleton, 3)
	an := NewAnimator(rig)
	an.Play(a.Library, a.Clip, PlayOptions{BlendMs: a.BlendMs()})
	if got := a.EventsIn(an.Advance(33)); len(got) != 2 {
		t.Fatalf("first tick events = %+v", got)
	}
	if got := a.EventsIn(an.Advance(33)); len(got) != 0 {
		t.Fatalf("second tick events = %+v", got)
	}
	if !LoopsForMovement("IDLE_BAT") || !LoopsForMovement("tiptoe") || LoopsForMovement("move_l") || LoopsForMovement("ATTACK") {
		t.Error("LoopsForMovement")
	}
}

func TestSkinCPUAndAttachment(t *testing.T) {
	mesh := &resources.AM1{Bones: 2, Objects: []resources.AM1Object{{Vertices: []resources.AM1Vertex{{
		Influences: []resources.AM1Influence{
			{Bone: 0, Weight: 0.25, Position: [3]float32{1, 0, 0}, Normal: [3]float32{1, 0, 0}},
			{Bone: 1, Weight: 0.75, Position: [3]float32{0, 0, 0}, Normal: [3]float32{0, 1, 0}},
		},
	}}}}}
	pose := []Affine{translate(0, 0, 10), rotZ(90, 4, 0, 0)}
	got := SkinCPU(mesh, pose)[0]
	// bone 0: (1,0,10); bone 1: (4,0,0) → 0.25·(1,0,10) + 0.75·(4,0,0) = (3.25, 0, 2.5)
	if p := got.Positions[0]; !near(p[0], 3.25, 1e-5) || !near(p[1], 0, 1e-5) || !near(p[2], 2.5, 1e-5) {
		t.Fatalf("position = %v", p)
	}
	// normals: 0.25·(1,0,0) + 0.75·R90(0,1,0)=(-1,0,0) → (-0.5,0,0) → (-1,0,0)
	if n := got.Normals[0]; !near(n[0], -1, 1e-5) || !near(n[1], 0, 1e-5) {
		t.Fatalf("normal = %v", n)
	}
	pal := Palette(pose, nil)
	if len(pal) != 2 || pal[1] != pose[1].Mat4() {
		t.Fatal("Palette")
	}
	rig := NewRig(NewSkeletonFromNames([]string{"Bip01", "Bip01 R Hand"}, []int{-1, 0}), 2)
	if m, ok := Attachment(rig, pose, "bip01 R Hand"); !ok || m != pose[1] {
		t.Fatal("Attachment by item.res bone name")
	}
	if _, ok := Attachment(rig, pose, "NONE"); ok {
		t.Fatal("NONE must not attach")
	}
}
func TestInSwingVolumeHorizontalOnly(t *testing.T) {
	h := &HitScript{}
	h.Range, h.StartHorizontalAngle, h.EndHorizontalAngle = 100, -45, 45
	at := [3]float32{}
	if !h.InSwingVolume(at, 0, [3]float32{90, 0, 40}, 0) { // elevated: vertical angles unused
		t.Error("vertical angle must not reject")
	}
	if h.InSwingVolume(at, 0, [3]float32{90, 0, 60}, 0) { // 3D 108 > 100
		t.Error("3D distance must count")
	}
	if !h.InSwingVolume(at, 0, [3]float32{90, 0, 60}, 10) { // weapon range
		t.Error("weapon range extends the sphere")
	}
	if h.InSwingVolume(at, 0, [3]float32{0, 50, 0}, 0) {
		t.Error("90 degrees is outside the cone")
	}
	// Unwrapped headings (0x505A00 wraps rel to [-180, 180] before testing).
	if !h.InSwingVolume(at, 360, [3]float32{90, 0, 0}, 0) {
		t.Error("heading 360 must match +X target")
	}
	if !h.InSwingVolume(at, 540, [3]float32{-90, 0, 0}, 0) {
		t.Error("heading 540 must match -X target")
	}
	if !h.InSwingVolume(at, -360, [3]float32{90, 0, 0}, 0) {
		t.Error("heading -360 must match +X target")
	}
}
