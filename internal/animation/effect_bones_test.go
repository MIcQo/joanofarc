package animation

import (
	"reflect"
	"testing"
)

func skel(names ...string) *Skeleton {
	return NewSkeletonFromNames(names, make([]int, len(names)))
}

// TestEffectBoneMap covers 0x5BA1D0 (table or not) and 0x5BA300 (fill).
func TestEffectBoneMap(t *testing.T) {
	lib := skel("Bip01", "Bip01 Pelvis", "Bip01 R Hand")
	// Same tags at the same indices (case-insensitive registry): no table.
	if m := EffectBoneMap(skel("bip01", "BIP01 PELVIS", "Bip01 R Hand", "extra"), lib); m != nil {
		t.Fatalf("matching skeleton built a table %v", m)
	}
	// Anonymous mesh (no .AM3, tags 0) with enough bones: no table.
	if m := EffectBoneMap(skel("", "", ""), lib); m != nil {
		t.Fatalf("untagged mesh built a table %v", m)
	}
	// Reordered mesh: table by tag, -999 for a bone the mesh lacks.
	m := EffectBoneMap(skel("Bip01 R Hand", "Bip01"), lib)
	if want := []int{1, EffectWorldRef, 0}; !reflect.DeepEqual(m, want) {
		t.Fatalf("remap %v want %v", m, want)
	}
	// Fewer untagged mesh bones than the library: identity, -999 past the end.
	m = EffectBoneMap(skel("", ""), lib)
	if want := []int{0, 1, EffectWorldRef}; !reflect.DeepEqual(m, want) {
		t.Fatalf("identity %v want %v", m, want)
	}
	tbl := []int{1, EffectWorldRef, 0}
	for _, c := range []struct{ ref, want int }{{0, 1}, {1, -1}, {2, 0}, {3, -1}, {-1, -1}} {
		if got := EffectBone(tbl, c.ref); got != c.want {
			t.Fatalf("EffectBone(%d) = %d want %d", c.ref, got, c.want)
		}
	}
	if EffectBone(nil, 2) != 2 {
		t.Fatal("no table: the ref is the bone")
	}
}
