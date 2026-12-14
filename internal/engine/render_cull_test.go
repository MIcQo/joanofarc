package engine

import (
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/rendering"
)

// TestCullBoundsContainUnits checks the view-cull bound of every mission-1
// unit against its CPU-skinned vertices and weapon attach points over a
// stretch of live play (idles, runs, blends), so a culled unit could not have
// drawn a pixel. It also checks no mesh reads a palette entry the frame did
// not upload.
func TestCullBoundsContainUnits(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("short")
	}
	eng, win := bootBenchPlay(t)
	checked := 0
	for i := 0; i < 450; i++ {
		benchFrame(eng, win, i)
		if i%9 != 0 {
			continue
		}
		for _, a := range eng.preview.mission.actors {
			rad, ok := a.actorRadius()
			if !ok {
				t.Fatalf("unit %d %s: no bound", a.recno, a.unit.Code)
			}
			r, sc, _ := a.anim.Reach()
			pose := a.anim.Pose()
			if a.mesh.MaxBone >= len(pose) {
				t.Fatalf("unit %d: mesh bone %d, palette %d", a.recno, a.mesh.MaxBone, len(pose))
			}
			for b, m := range pose {
				if d := (mgl32.Vec3{m[0][3], m[1][3], m[2][3]}).Len(); d > r {
					t.Fatalf("unit %d bone %d at %v > reach %v", a.recno, b, d, r)
				}
				if c := matScale(mgl32.Mat4(m.Mat4())); c > sc {
					t.Fatalf("unit %d bone %d scale %v > %v", a.recno, b, c, sc)
				}
			}
			for _, obj := range animation.SkinCPU(a.char.Model.Mesh, pose) {
				for _, p := range obj.Positions {
					if d := (mgl32.Vec3(p)).Len(); d > rad {
						t.Fatalf("unit %d vertex at %v > bound %v", a.recno, d, rad)
					}
				}
			}
			for _, w := range a.weapons {
				if m, ok := animation.Attachment(a.char.Rig, pose, w.bone); ok {
					if d := (mgl32.Vec3{m[0][3], m[1][3], m[2][3]}).Len() + w.mesh.reach(sc); d > rad {
						t.Fatalf("unit %d weapon reach %v > bound %v", a.recno, d, rad)
					}
				}
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no unit checked")
	}
	// Structures, props and weapons: no mesh reads past its palette.
	for name, m := range eng.preview.objs.models {
		if m == nil || m.skinned == nil {
			continue
		}
		n := len(m.palette)
		if a := eng.preview.objs.anims[m]; a != nil {
			n = len(a.pose)
		}
		if m.skinned.MaxBone >= n {
			t.Fatalf("model %s: mesh bone %d, palette %d", name, m.skinned.MaxBone, n)
		}
	}
	for name, w := range eng.weapons.m {
		if w != nil && w.skinned != nil && w.skinned.MaxBone >= len(w.palette) {
			t.Fatalf("weapon %s: mesh bone %d, palette %d", name, w.skinned.MaxBone, len(w.palette))
		}
	}
}

// TestSideFrustumIgnoresNearFar: the side frustum keeps what lies beyond the
// far plane or before the near plane (the fog moves both per frame) and drops
// what is behind the camera or off to a side.
func TestSideFrustumIgnoresNearFar(t *testing.T) {
	pose := rendering.Pose{PivotX: 0, PivotY: 0, PivotZ: 0, HDirDeg: 0, VDirDeg: 0, Distance: 100}
	cam := rendering.NewCamera(pose, 1024, 768)
	f := cam.SideFrustum(1024, 768)
	eye, fwd := cam.EyePosition(), cam.Forward()
	far := eye.Add(fwd.Mul(rendering.MissionFar * 4))
	if !f.IntersectsSphere([3]float32(far), 1) {
		t.Fatal("beyond the far plane culled")
	}
	if behind := eye.Sub(fwd.Mul(500)); f.IntersectsSphere([3]float32(behind), 10) {
		t.Fatal("behind the camera kept")
	}
	side := eye.Add(fwd.Mul(100)).Add(mgl32.Vec3{0, 0, 1}.Cross(fwd).Mul(1000))
	if f.IntersectsSphere([3]float32(side), 10) {
		t.Fatal("far off to the side kept")
	}
	// The cull follows the target aspect: a wide window sees more.
	wide := cam.SideFrustum(2048, 768)
	edge := eye.Add(fwd.Mul(100)).Add(mgl32.Vec3{0, 0, 1}.Cross(fwd).Mul(80))
	if f.IntersectsSphere([3]float32(edge), 1) || !wide.IntersectsSphere([3]float32(edge), 1) {
		t.Fatal("aspect not applied")
	}
}
