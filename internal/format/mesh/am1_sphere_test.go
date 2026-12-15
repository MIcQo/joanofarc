package mesh

import "testing"

// The skinned model sphere is the header sphere with the radius halved
// (0x5DC420 fdivs 2.0, copied by 0x5C53B0); vertices are not read.
func TestAM1ModelSphere(t *testing.T) {
	m := &AM1{Sphere: [4]float32{1, 2, 3, 80}, Objects: []AM1Object{{}}}
	c, r := m.ModelSphere()
	if c != [3]float32{1, 2, 3} || r != 40 {
		t.Fatalf("sphere %v %v", c, r)
	}
}
