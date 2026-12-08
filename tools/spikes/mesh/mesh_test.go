package mesh

import (
	"path/filepath"
	"strings"
	"testing"

	"joaspikes/internal/testdata"
)

// Known anomaly (doc 04 §6.1): grass03.SMO carries one stray trailing byte.
var knownTrailing = map[string]int{"grass03.smo": 1}

func walkAll(t *testing.T, ext string, k Kind) Stats {
	var tot Stats
	files := testdata.Glob(t, ext)
	for _, p := range files {
		s, err := Walk(testdata.Read(t, p), k)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		if s.Trailing != knownTrailing[strings.ToLower(filepath.Base(p))] {
			t.Errorf("%s: %d trailing bytes", p, s.Trailing)
		}
		st := s.Stats
		tot.Normals += st.Normals
		tot.BadNormals += st.BadNormals
		tot.ZeroNormals += st.ZeroNormals
		tot.NearNormals += st.NearNormals
		tot.UninitNormals += st.UninitNormals
		tot.WeightSums += st.WeightSums
		tot.BadSums += st.BadSums
		tot.BadBones += st.BadBones
		tot.BadStrip += st.BadStrip
		tot.BadTexIdx += st.BadTexIdx
	}
	t.Logf("%d %s files; invariants: %+v", len(files), ext, tot)
	if tot.BadStrip != 0 || tot.BadTexIdx != 0 || tot.BadBones != 0 {
		t.Errorf("index invariants violated: %+v", tot)
	}
	return tot
}

// Field-order proof: if the first vec3 of each vertex is the normal, (almost) all
// of them are unit length. A wrong order (e.g. position first) would fail massively.
func TestSMO(t *testing.T) {
	st := walkAll(t, ".smo", SMO)
	if bad := st.BadNormals; float64(bad) > 0.001*float64(st.Normals) {
		t.Errorf("too many non-unit normals: %d of %d", bad, st.Normals)
	}
}

func TestAM1(t *testing.T) {
	st := walkAll(t, ".am1", AM1)
	// AM1 influence normals: 619 are exactly zero and 416 are the MSVC fill
	// 0xCDCDCDCD (6 english_light_infantry* files); every other normal is unit length.
	if far := st.BadNormals - st.NearNormals; far != 0 {
		t.Errorf("too many far-from-unit normals: %d of %d", far, st.Normals)
	}
	if float64(st.BadSums) > 0.001*float64(st.WeightSums) {
		t.Errorf("too many weight sums != 1: %d of %d", st.BadSums, st.WeightSums)
	}
}

func TestAM3(t *testing.T) {
	files := testdata.Glob(t, ".am3")
	for _, p := range files {
		sk, rem, err := WalkAM3(testdata.Read(t, p))
		if err != nil || rem != 0 {
			t.Errorf("%s: rem=%d err=%v", p, rem, err)
			continue
		}
		for i, ch := range sk.Children { // children are listed after their parent
			for _, c := range ch {
				if c <= i || c >= len(sk.Names) {
					t.Errorf("%s: bone %d has out-of-order child %d", p, i, c)
				}
			}
		}
	}
	t.Logf("%d .AM3 files walked", len(files))
}

// Six files have an effect-track trailer whose grammar deviates (doc 04 §6.4, Q3.3).
var am2TrailerExceptions = map[string]bool{
	"joan_aaaa.am2": true, "watersplash.am2": true, "lc_g3_door.am2": true,
	"nd_door.am2": true, "paris_watergate.am2": true, "bur_heavy_inf_capt#2.am2": true,
}

func TestAM2(t *testing.T) {
	files := testdata.Glob(t, ".am2")
	kinds := map[string]int{}
	keys, bad, scaled, nonMono, nonFinite, exc := 0, 0, 0, 0, 0, 0
	for _, p := range files {
		base := strings.ToLower(filepath.Base(p))
		a, err := WalkAM2(testdata.Read(t, p))
		if err != nil || a.Trailing != 0 {
			if a != nil && len(a.Keys) == a.Bones {
				exc++ // bone key streams parsed; only the trailer deviates
				if !am2TrailerExceptions[base] {
					t.Logf("%s: trailer deviation (rem=%v err=%v)", base, trailing(a), err)
				}
				continue
			}
			t.Errorf("%s: err=%v", p, err)
			continue
		}
		kinds[a.TrailerKind]++
		for _, n := range a.Keys {
			keys += n
		}
		bad += a.BadMatrices
		scaled += a.ScaledMatrices
		nonMono += a.NonMonotonicTimes
		nonFinite += a.NonFinite
	}
	t.Logf("%d .AM2 files: trailer kinds %v, trailer deviations %d; %d keys, %d non-orthonormal (of which %d uniformly scaled), %d non-monotonic times",
		len(files), kinds, exc, keys, bad, scaled, nonMono)
	// Keys are general affine 3x4 matrices (non-uniform scale/shear occurs in props,
	// flags, carts, breaking walls), so orthonormality is reported, not asserted.
	if nonFinite != 0 || nonMono != 0 {
		t.Errorf("non-finite values %d, non-monotonic key times %d", nonFinite, nonMono)
	}
	if exc > len(am2TrailerExceptions) {
		t.Errorf("%d trailer deviations, expected at most %d", exc, len(am2TrailerExceptions))
	}
}

func trailing(a *AM2) int {
	if a == nil {
		return -1
	}
	return a.Trailing
}
