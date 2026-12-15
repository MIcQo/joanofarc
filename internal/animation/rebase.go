package animation

import (
	"math"
	"sort"
)

// .AM3 key re-basing and parent-space evaluation (i30c Gap 9, i39 2.3, [C]).
//
// The original turns every .AM2 key into {time, quaternion, position} at
// load (0x5B4B90: the 3x4 file matrix transposed into a row-vector
// D3DMATRIX, D3DXQuaternionRotationMatrix 0x767967, position = row 3), so
// scale and shear are dropped. A library with a .AM3 is then re-based to
// parent space by 0x5B6B30, children before parents:
//
//	K' = M(child key) * inverse(M(parent pose at the child key time))
//
// in row-vector D3D order. At run time each bone's keys are interpolated in
// parent space (0x5B8840: linear time, D3DXQuaternionSlerp 0x767EEB, linear
// position) and composed world = local * parent.world (0x60EE60).
//
// Go keeps Affine (column-vector) poses in model space for skinning; the
// D3D helpers below work on row-vector matrices, m[r][c] = Affine[c][r].

// QuatKey is the 0x20-byte runtime key: time, quaternion (x, y, z, w), position.
type QuatKey struct {
	T float32
	Q [4]float32
	P [3]float32
}

type d3dMat [4][4]float32

func d3dFromAffine(a *Affine) d3dMat {
	var m d3dMat
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			m[r][c] = a[c][r]
		}
		m[3][r] = a[r][3]
	}
	m[3][3] = 1
	return m
}

func (m *d3dMat) affine() Affine {
	var a Affine
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			a[c][r] = m[r][c]
		}
		a[r][3] = m[3][r]
	}
	return a
}

// quatFromD3D is D3DXQuaternionRotationMatrix (0x767967).
func quatFromD3D(m *d3dMat) [4]float32 {
	var q [4]float32
	tr := m[1][1] + m[0][0] + m[2][2]
	if tr > 0 {
		s := float32(math.Sqrt(float64(tr+1))) * 0.5
		q[3] = s
		f := 0.25 / s
		q[0] = (m[1][2] - m[2][1]) * f
		q[1] = (m[2][0] - m[0][2]) * f
		q[2] = (m[0][1] - m[1][0]) * f
		return q
	}
	next := [3]int{1, 2, 0}
	d := [3]float32{
		(m[0][0] - m[1][1]) - m[2][2],
		(m[1][1] - m[0][0]) - m[2][2],
		m[2][2] - (m[1][1] + m[0][0]),
	}
	i := 0
	if d[0] < d[1] {
		i = 1
	}
	if d[i] < d[2] {
		i = 2
	}
	j := next[i]
	k := next[j]
	s := float32(math.Sqrt(float64(d[i]+1))) * 0.5
	q[i] = s
	f := 0.25 / s
	q[j] = (m[j][i] + m[i][j]) * f
	q[k] = (m[k][i] + m[i][k]) * f
	q[3] = (m[j][k] - m[k][j]) * f
	return q
}

// d3dFromQuat is D3DXMatrixRotationQuaternion (0x767101).
func d3dFromQuat(q [4]float32) d3dMat {
	x2, y2, z2 := q[0]*2, q[1]*2, q[2]*2
	wx := float32(x2 * q[3])
	var m d3dMat
	m[0][0] = (1 - float32(y2*q[1])) - float32(z2*q[2])
	m[0][1] = float32(y2*q[0]) + float32(z2*q[3])
	m[0][2] = float32(z2*q[0]) - float32(y2*q[3])
	m[1][0] = float32(y2*q[0]) - float32(z2*q[3])
	m[1][1] = (1 - float32(x2*q[0])) - float32(z2*q[2])
	m[1][2] = float32(z2*q[1]) + wx
	m[2][0] = float32(z2*q[0]) + float32(y2*q[3])
	m[2][1] = float32(z2*q[1]) - wx
	m[2][2] = (1 - float32(x2*q[0])) - float32(y2*q[1])
	m[3][3] = 1
	return m
}

// keyMatrix is 0x5B8910: rotation from the quaternion, row 3 += position.
func keyMatrix(k *QuatKey) d3dMat {
	m := d3dFromQuat(k.Q)
	m[3][0] += k.P[0]
	m[3][1] += k.P[1]
	m[3][2] += k.P[2]
	return m
}

// keyFromMatrix is 0x5B8770: time kept, quaternion 0x60C840, position = row 3.
func keyFromMatrix(t float32, m *d3dMat) QuatKey {
	return QuatKey{T: t, Q: quatFromD3D(m), P: [3]float32{m[3][0], m[3][1], m[3][2]}}
}

func d3dMul(a, b *d3dMat) d3dMat {
	var o d3dMat
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			var s float64
			for k := 0; k < 4; k++ {
				s += float64(a[i][k]) * float64(b[k][j])
			}
			o[i][j] = float32(s)
		}
	}
	return o
}

// d3dSingularFill is the result of matrix_inverse for a singular input: the
// DLL wrapper (v3d_87.dll / v3d_sse.dll 0x10001FD0) copies its result temp,
// left at the debug fill 0xCCCCCCCC, when D3DXMatrixInverse 0x1000339D returns
// without writing (1/det not finite, _finite 0x10006D10) [C i57 D12].
var d3dSingularFill = func() d3dMat {
	v := math.Float32frombits(0xCCCCCCCC)
	var o d3dMat
	for i := range o {
		o[i] = [4]float32{v, v, v, v}
	}
	return o
}()

// d3dInverse is a general 4x4 inverse (matrix_inverse, v3d_87.dll). When the
// float reciprocal of the determinant is not finite (a singular matrix, or a
// determinant whose float reciprocal overflows) every element is
// 0xCCCCCCCC (-107374176.0) [C i57 D12].
func d3dInverse(m *d3dMat) d3dMat {
	var a [4][8]float64
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			a[i][j] = float64(m[i][j])
		}
		a[i][4+i] = 1
	}
	det := 1.0
	for c := 0; c < 4; c++ {
		p := c
		for r := c + 1; r < 4; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[p][c]) {
				p = r
			}
		}
		if a[p][c] == 0 {
			return d3dSingularFill
		}
		if p != c {
			det = -det
		}
		det *= a[p][c]
		a[c], a[p] = a[p], a[c]
		inv := 1 / a[c][c]
		for j := 0; j < 8; j++ {
			a[c][j] *= inv
		}
		for r := 0; r < 4; r++ {
			if r != c && a[r][c] != 0 {
				f := a[r][c]
				for j := 0; j < 8; j++ {
					a[r][j] -= f * a[c][j]
				}
			}
		}
	}
	if r := float64(float32(1 / float32(det))); math.IsInf(r, 0) || math.IsNaN(r) {
		return d3dSingularFill
	}
	var o d3dMat
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			o[i][j] = float32(a[i][4+j])
		}
	}
	return o
}

// quatSlerp is D3DXQuaternionSlerp as linked in the exe (0x767EEB): the
// shorter arc (sign flip on a negative dot), linear below 1e-5 of 1 - dot.
func quatSlerp(a, b [4]float32, t float32) [4]float32 {
	dot := float64(float32(a[0]*b[0]) + float32(a[1]*b[1]) + float32(a[2]*b[2]) + float32(a[3]*b[3]))
	sign := 1.0
	if dot < 0 {
		sign = -1
	}
	dot = float64(float32(dot)) * sign
	wa := float64(1 - t)
	var wb float64
	if 1-dot <= 1e-5 {
		wb = float64(t)
	} else {
		sn := math.Sqrt(1 - dot*dot)
		th := math.Atan2(sn, float64(float32(dot)))
		inv := 1 / sn
		wa = float64(float32(math.Sin(float64(float32(th))*wa) * inv))
		wb = math.Sin(float64(float32(th))*float64(t)) * inv
	}
	wb *= sign
	var o [4]float32
	for i := range o {
		o[i] = float32(wb*float64(b[i]) + wa*float64(a[i]))
	}
	return o
}

// lerpKey is 0x5B8840(a, b, f).
func lerpKey(a, b *QuatKey, f float32) QuatKey {
	g := 1 - f
	k := QuatKey{T: float32(f*b.T) + float32(g*a.T), Q: quatSlerp(a.Q, b.Q, f)}
	for i := 0; i < 3; i++ {
		k.P[i] = float32(f*b.P[i]) + float32(g*a.P[i])
	}
	return k
}

// QuatTrack converts a model-space Affine track to runtime keys (the load
// step of 0x5B4B90).
func QuatTrack(tr *Track) []QuatKey {
	out := make([]QuatKey, len(tr.Keys))
	for i := range tr.Keys {
		m := d3dFromAffine(&tr.Keys[i])
		out[i] = keyFromMatrix(tr.Times[i], &m)
	}
	return out
}

// RebaseTracks is 0x5B6B30: every bone with a parent is converted to parent
// space, children before their parent (reverse bone order: .AM3 lists
// children after parents), so parent keys are still model space when used.
func RebaseTracks(tracks [][]QuatKey, parents []int) {
	for b := len(tracks) - 1; b >= 0; b-- {
		p := -1
		if b < len(parents) {
			p = parents[b]
		}
		if p < 0 || p >= len(tracks) || len(tracks[p]) == 0 {
			continue
		}
		rebaseBone(tracks[b], tracks[p])
	}
}

func rebaseBone(child, parent []QuatKey) {
	// The cursor starts at keys 0 / 1 and only advances (child keys are
	// assumed ascending). A one-key parent reads past the array in the
	// original (undefined); [PORT] here both ends are key 0.
	n := len(parent)
	lower := &parent[0]
	upper := lower
	if n > 1 {
		upper = &parent[1]
	}
	i := 1
	for k := range child {
		ct := child[k].T
		for upper.T < ct && i+1 < n {
			i++
			lower, upper = upper, &parent[i]
		}
		f := (ct - lower.T) / (upper.T - lower.T)
		var pose QuatKey
		switch {
		case !(f > 0.001): // includes NaN (equal parent key times)
			pose = *lower
		case f >= 0.999:
			pose = *upper
		default:
			pose = lerpKey(lower, upper, f)
		}
		pm := keyMatrix(&pose)
		inv := d3dInverse(&pm)
		cm := keyMatrix(&child[k])
		out := d3dMul(&cm, &inv)
		child[k] = keyFromMatrix(ct, &out)
	}
}

// sampleQuat evaluates runtime keys at t: the bracketing keys interpolated
// by 0x5B8840, clamped to the first and last key (0x5B7C70).
func sampleQuat(keys []QuatKey, t float32) QuatKey {
	n := len(keys)
	switch {
	case n == 0:
		return QuatKey{Q: [4]float32{0, 0, 0, 1}}
	case t <= keys[0].T:
		return keys[0]
	case t >= keys[n-1].T:
		return keys[n-1]
	}
	j := sort.Search(n, func(i int) bool { return keys[i].T >= t }) // first key at or after t
	a, b := &keys[j-1], &keys[j]
	if b.T <= a.T {
		return *a
	}
	return lerpKey(a, b, (t-a.T)/(b.T-a.T))
}

// EnableParentSpace switches the library to the original's runtime keys:
// quaternion + position, re-based to parent space with the skeleton's
// parents, evaluated with slerp and composed down the hierarchy. The Affine
// Tracks stay as loaded (root motion and tools read them).
func (l *Library) EnableParentSpace() {
	l.local = make([][]QuatKey, len(l.Tracks))
	for b := range l.Tracks {
		l.local[b] = QuatTrack(&l.Tracks[b])
	}
	RebaseTracks(l.local, l.Skeleton.Parents)
	l.computeReach()
}

// ParentSpace reports whether EnableParentSpace ran.
func (l *Library) ParentSpace() bool { return l.local != nil }

// maxStackBones is the bone count the samplers handle without a heap buffer.
const maxStackBones = 64

// sampleScratch holds an owner's (Animator's) sampling buffers so per-frame
// sampling neither allocates nor clears a stack buffer.
type sampleScratch struct {
	model []Affine
	world []d3dMat
}

func (sc *sampleScratch) buffers(n int) ([]Affine, []d3dMat) {
	if cap(sc.model) < n {
		sc.model, sc.world = make([]Affine, n), make([]d3dMat, n)
	}
	return sc.model[:n], sc.world[:n]
}

// SampleModel evaluates every library bone at library time t into model
// space (len(out) == bone count): parent-space keys composed world = local *
// parent.world, parents first (.AM3 order guarantees parent < child).
func (l *Library) SampleModel(t float32, out []Affine) {
	var buf [maxStackBones]d3dMat
	world := buf[:]
	if len(l.local) > len(buf) {
		world = make([]d3dMat, len(l.local))
	}
	l.sampleModel(t, out, world)
}

// sampleModel is SampleModel with the caller's world buffer (len >= bones).
func (l *Library) sampleModel(t float32, out []Affine, world []d3dMat) {
	parents := l.Skeleton.Parents
	for b := range l.local {
		k := sampleQuat(l.local[b], t)
		m := keyMatrix(&k)
		if p := parents[b]; p >= 0 && p < b {
			m = d3dMul(&m, &world[p])
		}
		world[b] = m
		out[b] = m.affine()
	}
}
