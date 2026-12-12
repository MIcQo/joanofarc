package rendering

import (
	"testing"

	"github.com/go-gl/mathgl/mgl32"
)

// TestSectorDecorFade: the class 6 batch is opaque up to 1450 planar units
// from its box centre, fades to 3072 and is not drawn beyond (0x5F3FE0).
func TestSectorDecorFade(t *testing.T) {
	sec := &Sector{}
	sec.addDecor([3]float32{-10, -10, 0}, [3]float32{10, 10, 5})
	sec.addDecor([3]float32{0, 0, 0}, [3]float32{30, 10, 50}) // centre (10, 0)
	if a, ok := sec.decorFade(mgl32.Vec3{10, 1000, 9999}); !ok || a != 255 {
		t.Fatalf("near: %d %v", a, ok)
	}
	if a, ok := sec.decorFade(mgl32.Vec3{10 + 2261, 0, 0}); !ok || a < 126 || a > 128 {
		t.Fatalf("half way: %d %v", a, ok)
	}
	if _, ok := sec.decorFade(mgl32.Vec3{10 + 3100, 0, 0}); ok {
		t.Fatal("drawn beyond 3072")
	}
}
