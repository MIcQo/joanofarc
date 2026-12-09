// Package animation implements S05 (milestone M5): skeletons, .AM2 clip
// sampling in milliseconds, BLEND_TIME cross-fades, action tables
// (UPPERFILE/UPPERNAME), animscr.res hit scripts, bone-name attachments,
// bone palettes for GPU skinning and an exact CPU skinning reference.
//
// Conventions (S05 §3a, verified on the shipped data): .AM2 keys are
// model-space bone transforms applied to column vectors, p' = R·p + t with
// R = M[:, :3] and t = M[:, 3]; Z is up. A skinned vertex is Σ wᵢ·(Mᵢ·pᵢ)
// over its influences, with pᵢ the vertex position in bone i's space, so no
// hierarchy composition and no inverse bind matrices are involved.
//
// Determinism (doc 09 §6): every float32 multiply-add is fenced as
// float32(a*b) + c so the compiler cannot fuse it into an FMA.
package animation

// Affine is a 3×4 affine transform in the .AM2 key layout: rows [r0 r1 r2 | t]
// applied to column vectors.
type Affine [3][4]float32

// Identity is the identity transform.
var Identity = Affine{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}}

// Apply transforms point p.
func (m *Affine) Apply(p [3]float32) [3]float32 {
	var out [3]float32
	for i := 0; i < 3; i++ {
		out[i] = float32(m[i][0]*p[0]) + float32(m[i][1]*p[1]) + float32(m[i][2]*p[2]) + m[i][3]
	}
	return out
}

// ApplyDir transforms direction d (no translation).
func (m *Affine) ApplyDir(d [3]float32) [3]float32 {
	var out [3]float32
	for i := 0; i < 3; i++ {
		out[i] = float32(m[i][0]*d[0]) + float32(m[i][1]*d[1]) + float32(m[i][2]*d[2])
	}
	return out
}

// Mul returns m·n (n applied first).
func (m *Affine) Mul(n *Affine) Affine {
	var out Affine
	for i := 0; i < 3; i++ {
		for j := 0; j < 4; j++ {
			v := float32(m[i][0]*n[0][j]) + float32(m[i][1]*n[1][j]) + float32(m[i][2]*n[2][j])
			if j == 3 {
				v += m[i][3]
			}
			out[i][j] = v
		}
	}
	return out
}

// Translation returns the translation column.
func (m *Affine) Translation() [3]float32 { return [3]float32{m[0][3], m[1][3], m[2][3]} }

// Mat4 returns m as a column-major 4×4 matrix (GL layout). Doc 06 §2a: the
// original uploads its row-vector D3DMATRIX unchanged; read as a column-major
// GL mat4 that is exactly this matrix, so the shader computes M·vec4(p, 1).
func (m *Affine) Mat4() [16]float32 {
	return [16]float32{
		m[0][0], m[1][0], m[2][0], 0,
		m[0][1], m[1][1], m[2][1], 0,
		m[0][2], m[1][2], m[2][2], 0,
		m[0][3], m[1][3], m[2][3], 1,
	}
}

// AffineFromMat4 converts a column-major 4×4 matrix with an affine last row.
func AffineFromMat4(c [16]float32) Affine {
	return Affine{
		{c[0], c[4], c[8], c[12]},
		{c[1], c[5], c[9], c[13]},
		{c[2], c[6], c[10], c[14]},
	}
}

// LerpAffine interpolates the twelve components linearly: a + (b−a)·f. S05
// §3c: the original interpolates the affine keys component-wise [S]; keys may
// carry scale and shear (0.8% of shipped keys), which this preserves.
func LerpAffine(a, b *Affine, f float32) Affine {
	var out Affine
	for i := 0; i < 3; i++ {
		for j := 0; j < 4; j++ {
			out[i][j] = float32((b[i][j]-a[i][j])*f) + a[i][j]
		}
	}
	return out
}
