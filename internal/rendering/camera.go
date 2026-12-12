package rendering

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

const (
	// MissionNear and MissionFar match the mission 3D view clip planes
	// (doc 06 §2a, 0x5615C0).
	MissionNear float32 = 4.0
	MissionFar  float32 = 4096.0

	// DefaultFOVDeg is the default vertical field of view in degrees:
	// atan(pose[8] = 1.0) [C, ghidra h4 sec 1].
	DefaultFOVDeg float32 = 45.0

	// WorldUnitsPerMeter is the universal world scale (doc 06 §2a, S07 §4.1).
	WorldUnitsPerMeter float32 = 46.1
)

// Pose describes a static or animated camera pose in Joan of Arc's Z-up world
// coordinate system (doc 06 §2a, S03 §5).
//
// Heading 0° points toward +X and increases toward +Y. Positive VDirDeg pitches
// the camera downward from above the pivot; Distance offsets the eye backward
// along the view ray from the pivot.
type Pose struct {
	PivotX   float32
	PivotY   float32
	PivotZ   float32
	HDirDeg  float32
	VDirDeg  float32
	RollDeg  float32
	Distance float32
}

// PoseFromKeyframe converts a single .cm camera track keyframe into a Pose.
func PoseFromKeyframe(kf resources.CameraKeyframe) Pose {
	return Pose{
		PivotX:   kf.X,
		PivotY:   kf.Y,
		PivotZ:   kf.Z,
		HDirDeg:  kf.HDir,
		VDirDeg:  kf.VDir,
		RollDeg:  kf.RotA,
		Distance: kf.CamDist,
	}
}

// ParsePoseString parses a comma-separated camera pose string:
//   - "x,y,z,hdir,vdir,dist" (6 values, roll=0)
//   - "x,y,z,hdir,vdir,roll,dist" (7 values)
func ParsePoseString(s string) (Pose, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 6 && len(parts) != 7 {
		return Pose{}, fmt.Errorf("rendering: pose %q must have 6 (x,y,z,hdir,vdir,dist) or 7 (x,y,z,hdir,vdir,roll,dist) floats", s)
	}
	vals := make([]float32, len(parts))
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 32)
		if err != nil {
			return Pose{}, fmt.Errorf("rendering: pose field %d (%q): %w", i, p, err)
		}
		vals[i] = float32(v)
	}
	if len(vals) == 6 {
		return Pose{
			PivotX:   vals[0],
			PivotY:   vals[1],
			PivotZ:   vals[2],
			HDirDeg:  vals[3],
			VDirDeg:  vals[4],
			Distance: vals[5],
		}, nil
	}
	return Pose{
		PivotX:   vals[0],
		PivotY:   vals[1],
		PivotZ:   vals[2],
		HDirDeg:  vals[3],
		VDirDeg:  vals[4],
		RollDeg:  vals[5],
		Distance: vals[6],
	}, nil
}

// Format formats the pose back into a 7-value comma-separated string.
func (p Pose) Format() string {
	return fmt.Sprintf("%.2f,%.2f,%.2f,%.2f,%.2f,%.2f,%.2f",
		p.PivotX, p.PivotY, p.PivotZ, p.HDirDeg, p.VDirDeg, p.RollDeg, p.Distance)
}

// Camera evaluates view, projection, eye position, and frustum planes for a Pose.
type Camera struct {
	Pose   Pose
	FOVDeg float32
	Aspect float32
	Near   float32
	Far    float32
}

// NewCamera constructs a Camera with mission defaults (FOV 45°, near 4, far 4096).
func NewCamera(pose Pose, width, height int) Camera {
	aspect := float32(4.0 / 3.0)
	if width > 0 && height > 0 {
		aspect = float32(width) / float32(height)
	}
	return Camera{
		Pose:   pose,
		FOVDeg: DefaultFOVDeg,
		Aspect: aspect,
		Near:   MissionNear,
		Far:    MissionFar,
	}
}

// Forward returns the unit forward look direction in Z-up world coordinates.
// Heading 0° = +X, 90° = +Y; positive VDirDeg pitches down (-Z).
func (c Camera) Forward() mgl32.Vec3 {
	h := float64(c.Pose.HDirDeg) * math.Pi / 180.0
	v := float64(c.Pose.VDirDeg) * math.Pi / 180.0
	ch, sh := math.Cos(h), math.Sin(h)
	cv, sv := math.Cos(v), math.Sin(v)
	dir := mgl32.Vec3{float32(ch * cv), float32(sh * cv), float32(-sv)}
	if dir.Len() < 1e-6 {
		return mgl32.Vec3{1, 0, 0}
	}
	return dir.Normalize()
}

// EyePosition returns the camera eye position in Z-up world coordinates.
func (c Camera) EyePosition() mgl32.Vec3 {
	pivot := mgl32.Vec3{c.Pose.PivotX, c.Pose.PivotY, c.Pose.PivotZ}
	return pivot.Sub(c.Forward().Mul(c.Pose.Distance))
}

// Up returns the camera up vector in Z-up world space, applying RollDeg.
func (c Camera) Up() mgl32.Vec3 {
	fwd := c.Forward()
	worldUp := mgl32.Vec3{0, 0, 1}
	if math.Abs(float64(fwd.Dot(worldUp))) > 0.999 {
		worldUp = mgl32.Vec3{0, 1, 0}
	}
	right := fwd.Cross(worldUp).Normalize()
	up := right.Cross(fwd).Normalize()
	if c.Pose.RollDeg != 0 {
		roll := mgl32.HomogRotate3D(mgl32.DegToRad(c.Pose.RollDeg), fwd)
		up = roll.Mul4x1(up.Vec4(0)).Vec3().Normalize()
	}
	return up
}

// ViewMatrix returns the right-handed OpenGL world-to-view matrix.
func (c Camera) ViewMatrix() mgl32.Mat4 {
	eye := c.EyePosition()
	target := eye.Add(c.Forward())
	return mgl32.LookAtV(eye, target, c.Up())
}

// ProjMatrix returns the OpenGL perspective projection matrix.
func (c Camera) ProjMatrix() mgl32.Mat4 {
	fov := c.FOVDeg
	if fov <= 1 || fov >= 179 {
		fov = DefaultFOVDeg
	}
	aspect := c.Aspect
	if aspect <= 0 {
		aspect = 4.0 / 3.0
	}
	near := c.Near
	if near <= 0 {
		near = MissionNear
	}
	far := c.Far
	if far <= near {
		far = MissionFar
	}
	return mgl32.Perspective(mgl32.DegToRad(fov), aspect, near, far)
}

// PerspectiveLH builds the original's projection (FUN_007674a4, D3DX
// PerspectiveFovLH style, row vectors) [C, g4 Q2.13]: yScale = cot(fovY/2),
// xScale = yScale/aspect, m[10] = far/(far-near), m[11] = 1, m[14] =
// -near*far/(far-near). The array layout is the transpose of the row-vector
// matrix, i.e. column-major for column vectors. The renderer's GL path keeps
// ProjMatrix/ViewMatrix (right-handed, same image); this is the reference form.
// Z is up and the view axis points along +Z in view space.
func PerspectiveLH(fovY, aspect, near, far float32) mgl32.Mat4 {
	y := float32(1 / math.Tan(float64(fovY)*0.5))
	var m mgl32.Mat4
	m[0] = y / aspect
	m[5] = y
	m[10] = far / (far - near)
	m[11] = 1
	m[14] = -near * far / (far - near)
	return m
}

// FOVFromPoseParam converts the pose FOV parameter (pose[8]) to the vertical
// field of view in radians: fovY = atan(p) [C]. The default parameter is 1.0
// for all six camera slots [C, ghidra h4 sec 1], i.e. fovY 45 deg (DefaultFOVDeg)
// and yScale 1+sqrt(2); xScale = yScale/aspect.
func FOVFromPoseParam(p float32) float32 { return float32(math.Atan(float64(p))) }

// ViewProj returns Proj * View.
func (c Camera) ViewProj() mgl32.Mat4 {
	return c.ProjMatrix().Mul4(c.ViewMatrix())
}

// ReflectAcrossZ returns a copy of the camera reflected across the horizontal
// water plane z = waterZ (used for Water Level 2 planar reflection, doc 06 §6).
func (c Camera) ReflectAcrossZ(waterZ float32) Camera {
	rc := c
	rc.Pose.PivotZ = 2*waterZ - c.Pose.PivotZ
	rc.Pose.VDirDeg = -c.Pose.VDirDeg
	rc.Pose.RollDeg = -c.Pose.RollDeg
	return rc
}

// Frustum holds the 6 normalized clip-space planes (ax + by + cz + d >= 0 is inside).
type Frustum struct {
	Planes [6]mgl32.Vec4
}

// ExtractFrustum extracts the 6 frustum planes from a column-major ViewProj matrix.
func ExtractFrustum(vp mgl32.Mat4) Frustum {
	row := func(r int) mgl32.Vec4 {
		return mgl32.Vec4{vp.At(r, 0), vp.At(r, 1), vp.At(r, 2), vp.At(r, 3)}
	}
	r0, r1, r2, r3 := row(0), row(1), row(2), row(3)
	raw := [6]mgl32.Vec4{
		r3.Add(r0), // left
		r3.Sub(r0), // right
		r3.Add(r1), // bottom
		r3.Sub(r1), // top
		r3.Add(r2), // near
		r3.Sub(r2), // far
	}
	var f Frustum
	for i, p := range raw {
		l := float32(math.Sqrt(float64(p[0]*p[0] + p[1]*p[1] + p[2]*p[2])))
		if l > 1e-6 {
			f.Planes[i] = p.Mul(1.0 / l)
		}
	}
	return f
}

// SideFrustum is the frustum of a frame rendered with c into a winW x winH
// target (the aspect renderToTarget uses) with only its four side planes:
// the near and far planes, which the frame's fog may move, never cull.
func (c Camera) SideFrustum(winW, winH int) Frustum {
	if winW <= 0 {
		winW = platform.DefaultWidth
	}
	if winH <= 0 {
		winH = platform.DefaultHeight
	}
	c.Aspect = float32(winW) / float32(winH)
	f := ExtractFrustum(c.ViewProj())
	f.Planes[4], f.Planes[5] = mgl32.Vec4{}, mgl32.Vec4{}
	return f
}

// IntersectsAABB reports whether the axis-aligned box [min, max] intersects or
// lies inside the frustum.
func (f Frustum) IntersectsAABB(min, max [3]float32) bool {
	for _, p := range f.Planes {
		px := min[0]
		if p[0] >= 0 {
			px = max[0]
		}
		py := min[1]
		if p[1] >= 0 {
			py = max[1]
		}
		pz := min[2]
		if p[2] >= 0 {
			pz = max[2]
		}
		if p[0]*px+p[1]*py+p[2]*pz+p[3] < 0 {
			return false
		}
	}
	return true
}

// IntersectsSphere reports whether a sphere intersects or lies inside the frustum.
func (f Frustum) IntersectsSphere(center [3]float32, radius float32) bool {
	for _, p := range f.Planes {
		if p[0]*center[0]+p[1]*center[1]+p[2]*center[2]+p[3] < -radius {
			return false
		}
	}
	return true
}
