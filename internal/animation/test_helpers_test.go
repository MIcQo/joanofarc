package animation

// AffineFromMat4 converts a column-major 4×4 matrix with an affine last row.
func AffineFromMat4(c [16]float32) Affine {
	return Affine{
		{c[0], c[4], c[8], c[12]},
		{c[1], c[5], c[9], c[13]},
		{c[2], c[6], c[10], c[14]},
	}
}
