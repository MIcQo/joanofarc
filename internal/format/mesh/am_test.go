package mesh

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func quadAM1() *AM1 {
	inf := func(bone int32, w float32, p, n [3]float32) AM1Influence {
		return AM1Influence{Bone: bone, Weight: w, Position: p, Normal: n}
	}
	up := [3]float32{0, 0, 1}
	return &AM1{
		Bones:  2,
		Sphere: [4]float32{0.5, 0.5, 0, 1},
		Objects: []AM1Object{{
			Colors:       [3][4]float32{{1, 1, 1, 1}, {1, 1, 1, 1}, {0, 0, 0, 1}},
			Sphere:       [4]float32{0.5, 0.5, 0, 1},
			TextureIndex: 0,
			ExtraTex:     [2]int32{-1, -1},
			Strip:        []uint16{0, 1, 2, 3},
			Vertices: []AM1Vertex{
				{UV: [2]float32{0, 0}, Influences: []AM1Influence{inf(0, 1, [3]float32{0, 0, 0}, up)}},
				{UV: [2]float32{1, 0}, Adjacency: []int32{0, 2}, Influences: []AM1Influence{inf(0, 1, [3]float32{1, 0, 0}, up)}},
				{UV: [2]float32{0, 1}, Influences: []AM1Influence{
					inf(0, 0.25, [3]float32{0, 1, 0}, up), inf(1, 0.75, [3]float32{0, 0, 0}, up)}},
				{UV: [2]float32{1, 1}, Influences: []AM1Influence{inf(0, 1, [3]float32{1, 1, 0}, up)}},
			},
		}},
		Textures: []SMOTexture{{Name: "joan_body.tga"}},
		Tags:     []MeshTag{{Tag: 1, Payload: []byte{0xFF, 0xFF, 0xFF, 0xFF, 2, 0, 0, 0}}},
		EndTag:   true,
	}
}

func TestAM1RoundTrip(t *testing.T) {
	in := quadAM1()
	raw, err := MarshalAM1(in)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseAM1(raw)
	if err != nil {
		t.Fatalf("ParseAM1: %v", err)
	}
	if got.Bones != 2 || got.Trailing != 0 || !got.EndTag || got.MaxInfluences() != 2 {
		t.Fatalf("header: %+v", got)
	}
	o := got.Objects[0]
	if o.ExtraTex != [2]int32{-1, 2} {
		t.Errorf("ExtraTex = %v, want [-1 2] from trailer tag 1", o.ExtraTex)
	}
	if !reflect.DeepEqual(o.Triangles, []uint16{0, 1, 2, 1, 3, 2}) {
		t.Errorf("Triangles = %v", o.Triangles)
	}
	if !reflect.DeepEqual(o.Vertices[2].Influences, in.Objects[0].Vertices[2].Influences) {
		t.Errorf("influences = %+v", o.Vertices[2].Influences)
	}
	again, _ := MarshalAM1(got)
	if !bytes.Equal(raw, again) {
		t.Fatal("re-marshal differs")
	}
}

func TestAM1RejectsBadBoneIndex(t *testing.T) {
	m := quadAM1()
	m.Objects[0].Vertices[0].Influences[0].Bone = 2
	raw, _ := MarshalAM1(m)
	if _, err := ParseAM1(raw); err == nil {
		t.Fatal("bone index == nBones accepted")
	}
}

// TestAM1RepairNormals flags a zero normal and a 0xCDCDCDCD normal and checks
// that the bone-space repair restores the face normal (+Z for the quad).
func TestAM1RepairNormals(t *testing.T) {
	m := quadAM1()
	m.Objects[0].Vertices[0].Influences[0].Normal = [3]float32{}
	m.Objects[0].Vertices[3].Influences[0].Normal = [3]float32{7, 8, 9} // sentinel
	raw, _ := MarshalAM1(m)
	// Overwrite vertex 3's sentinel normal with the MSVC fill pattern.
	var needle []byte
	for _, f := range []float32{7, 8, 9} {
		needle = binary.LittleEndian.AppendUint32(needle, math.Float32bits(f))
	}
	i := bytes.Index(raw, needle)
	if i < 0 {
		t.Fatal("sentinel normal not found")
	}
	copy(raw[i:], bytes.Repeat([]byte{0xCD}, 12))

	got, err := ParseAM1(raw)
	if err != nil {
		t.Fatal(err)
	}
	v := got.Objects[0].Vertices
	if !v[0].Influences[0].NormalMissing || !v[3].Influences[0].NormalMissing || v[1].Influences[0].NormalMissing {
		t.Fatalf("NormalMissing flags wrong: %+v %+v", v[0].Influences, v[3].Influences)
	}
	if n := got.RepairNormals(); n != 2 {
		t.Fatalf("RepairNormals = %d, want 2", n)
	}
	for _, vi := range []int{0, 3} {
		n := got.Objects[0].Vertices[vi].Influences[0].Normal
		if math.Abs(float64(n[2])-1) > 1e-6 || got.Objects[0].Vertices[vi].Influences[0].NormalMissing {
			t.Errorf("vertex %d normal = %v, want +Z", vi, n)
		}
	}
}

func testAM3() *AM3 {
	return &AM3{Bones: []AM3Bone{
		{Name: "Bip01", Children: []int32{1}},
		{Name: "Bip01 Pelvis", Children: []int32{2, 3}},
		{Name: "Bip01 Spine"},
		{Name: "Bip01 L Thigh"},
	}}
}

func TestAM3RoundTrip(t *testing.T) {
	raw, _ := MarshalAM3(testAM3())
	s, err := ParseAM3(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Parents, []int{-1, 0, 1, 1}) || s.Bones[3].Name != "Bip01 L Thigh" || s.Trailing != 0 {
		t.Fatalf("got %+v", s)
	}
	again, _ := MarshalAM3(s)
	if !bytes.Equal(raw, again) {
		t.Fatal("re-marshal differs")
	}
	bad := testAM3()
	bad.Bones[2].Children = []int32{1} // child before parent
	raw, _ = MarshalAM3(bad)
	if _, err := ParseAM3(raw); err == nil {
		t.Fatal("out-of-order child accepted")
	}
}

func testAM2(trailer []byte) *AM2 {
	key := func(t, tx float32) AM2Key {
		return AM2Key{TimeMs: t, M: [3][4]float32{{1, 0, 0, tx}, {0, 1, 0, 0}, {0, 0, 1, 0}}}
	}
	return &AM2{
		TotalMs: 2000,
		Clips:   []AM2Clip{{Name: "f_idle", StartMs: 0, EndMs: 100}, {Name: "F_ATKA", StartMs: 1100, EndMs: 2000}},
		Tracks:  [][]AM2Key{{key(0, 0), key(100, 10), key(1100, 0), key(2000, 5)}, {key(0, 0), key(2000, 0)}},
		Trailer: trailer,
	}
}

func TestAM2RoundTripAndTrailer(t *testing.T) {
	var tr []byte
	le := func(v int32) { tr = binary.LittleEndian.AppendUint32(tr, uint32(v)) }
	le(1)
	le(1) // k = 1 -> 2 entries
	le(0) // entry 0: flag 0
	le(0) //
	le(1) // entry 1: flag 1
	le(0) //
	le(0) // effect A
	var name [50]byte
	copy(name[:], "weapon_heal.txt")
	tr = append(tr, name[:]...)
	le(1)              // effect B
	tr = append(tr, 0) // effect flag

	cases := []struct {
		name    string
		trailer []byte
		kind    AM2TrailerKind
	}{
		{"none", nil, AM2TrailerNone},
		{"zero", []byte{0, 0, 0, 0}, AM2TrailerZero},
		{"track", tr, AM2TrailerTrack},
		{"deviant", tr[:len(tr)-1], AM2TrailerDeviant},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw, _ := MarshalAM2(testAM2(c.trailer))
			a, err := ParseAM2(raw)
			if err != nil {
				t.Fatal(err)
			}
			if a.TrailerKind != c.kind || len(a.Tracks) != 2 || a.Clips[1].Name != "F_ATKA" || a.Tracks[0][3].M[0][3] != 5 {
				t.Fatalf("got kind=%v %+v", a.TrailerKind, a.Clips)
			}
			if c.kind == AM2TrailerTrack && (len(a.Effects) != 1 || a.Effects[0].Script != "weapon_heal.txt" || a.Effects[0].B != 1) {
				t.Fatalf("effects = %+v", a.Effects)
			}
			again, _ := MarshalAM2(a)
			if !bytes.Equal(raw, again) {
				t.Fatal("re-marshal differs")
			}
		})
	}

	bad := testAM2(nil)
	bad.Tracks[0][1].TimeMs = -1 // decreasing
	raw, _ := MarshalAM2(bad)
	if _, err := ParseAM2(raw); err == nil {
		t.Fatal("decreasing key time accepted")
	}
}

func FuzzParseAM1(f *testing.F) {
	raw, _ := MarshalAM1(quadAM1())
	f.Add(raw)
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = ParseAM1(data) })
}

func FuzzParseAM2(f *testing.F) {
	raw, _ := MarshalAM2(testAM2([]byte{0, 0, 0, 0}))
	f.Add(raw)
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = ParseAM2(data) })
}

func FuzzParseAM3(f *testing.F) {
	raw, _ := MarshalAM3(testAM3())
	f.Add(raw)
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = ParseAM3(data) })
}

// walkData calls fn for every install file with extension ext (case-insensitive),
// skipping the top-level src/ and re/ folders. Skips when JOA_DATA_DIR is unset.
func walkData(t *testing.T, ext string, fn func(path string, b []byte)) int {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 data test")
	}
	n := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			low := strings.ToLower(d.Name())
			if filepath.Dir(p) == root && (low == "src" || low == "re") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(p), ext) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		n++
		fn(p, b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestAllShippedAM1 carries over the spike invariants (588 files exact; Σw = 1;
// unit normals except the 619 zero and 416 0xCDCDCDCD ones) and checks that
// every file re-marshals byte-exactly and that RepairNormals fixes every gap.
func TestAllShippedAM1(t *testing.T) {
	var zero, fill, far, badSums, sums, maxInf, repaired int
	n := walkData(t, ".am1", func(p string, b []byte) {
		m, err := ParseAM1(b)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
			return
		}
		if m.Trailing != 0 {
			t.Errorf("%s: %d trailing bytes", filepath.Base(p), m.Trailing)
		}
		if out, _ := MarshalAM1(m); !bytes.Equal(out, b) {
			t.Errorf("%s: re-marshal is not byte-exact", filepath.Base(p))
		}
		maxInf = max(maxInf, m.MaxInfluences())
		for _, o := range m.Objects {
			for _, v := range o.Vertices {
				sum := 0.0
				for _, in := range v.Influences {
					sum += float64(in.Weight)
					l := math.Sqrt(float64(in.Normal[0]*in.Normal[0] + in.Normal[1]*in.Normal[1] + in.Normal[2]*in.Normal[2]))
					switch {
					case in.Normal == [3]float32{}:
						zero++
					case in.NormalMissing:
						fill++
					case l < 0.9 || l > 1.1:
						far++
					}
				}
				if len(v.Influences) > 0 {
					sums++
					if sum < 0.99 || sum > 1.01 {
						badSums++
					}
				}
			}
		}
		repaired += m.RepairNormals()
		for _, o := range m.Objects {
			for _, v := range o.Vertices {
				for _, in := range v.Influences {
					l := math.Sqrt(float64(in.Normal[0]*in.Normal[0] + in.Normal[1]*in.Normal[1] + in.Normal[2]*in.Normal[2]))
					if in.NormalMissing || (l < 0.9 || l > 1.1) {
						t.Errorf("%s: normal %v not repaired", filepath.Base(p), in.Normal)
						return
					}
				}
			}
		}
	})
	t.Logf("%d .AM1 files: %d zero + %d fill normals (repaired %d), %d far-from-unit, %d/%d bad weight sums, max %d influences",
		n, zero, fill, repaired, far, badSums, sums, maxInf)
	if n != 588 || zero != 619 || fill != 416 || repaired != zero+fill || far != 0 || badSums != 0 || maxInf != 7 {
		t.Errorf("spike invariants changed (want 588 files, 619 zero, 416 fill, 0 far, 0 bad sums, max 7 influences)")
	}
}

func TestAllShippedAM3(t *testing.T) {
	n := walkData(t, ".am3", func(p string, b []byte) {
		s, err := ParseAM3(b)
		if err != nil || s.Trailing != 0 {
			t.Errorf("%s: trailing=%v err=%v", filepath.Base(p), s != nil && s.Trailing != 0, err)
			return
		}
		if out, _ := MarshalAM3(s); !bytes.Equal(out, b) {
			t.Errorf("%s: re-marshal is not byte-exact", filepath.Base(p))
		}
	})
	if n != 944 {
		t.Errorf("walked %d .AM3 files, want 944", n)
	}
}

// Six files carry an effect trailer outside the documented grammar (Q3.3).
// LC_g3_door, nd_door and paris_watergate also ship a well-formed copy under
// the same name with a lower-case extension.
var am2TrailerDeviants = map[string]bool{
	"joan_aaaa.am2": true, "watersplash.am2": true, "lc_g3_door.am2": true,
	"nd_door.am2": true, "paris_watergate.am2": true, "bur_heavy_inf_capt#2.am2": true,
}

func TestAllShippedAM2(t *testing.T) {
	kinds := map[AM2TrailerKind]int{}
	keys := 0
	n := walkData(t, ".am2", func(p string, b []byte) {
		base := strings.ToLower(filepath.Base(p))
		a, err := ParseAM2(b)
		if err != nil {
			t.Errorf("%s: %v", base, err)
			return
		}
		kinds[a.TrailerKind]++
		if a.TrailerKind == AM2TrailerDeviant && !am2TrailerDeviants[base] {
			t.Errorf("%s: trailer kind %d", base, a.TrailerKind)
		}
		if out, _ := MarshalAM2(a); !bytes.Equal(out, b) {
			t.Errorf("%s: re-marshal is not byte-exact", base)
		}
		for _, tr := range a.Tracks {
			keys += len(tr)
			for _, k := range tr {
				for _, row := range k.M {
					for _, v := range row {
						if !finite32(v) {
							t.Errorf("%s: non-finite key value", base)
							return
						}
					}
				}
			}
		}
		for _, c := range a.Clips {
			if c.EndMs < c.StartMs {
				t.Errorf("%s: clip %s ends before it starts", base, c.Name)
			}
		}
	})
	t.Logf("%d .AM2 files, %d keys, trailer kinds %v", n, keys, kinds)
	// 2,134,315 keys in all files; the spike's 2,132,313 left out the 2,002
	// keys of the six files with deviant trailers.
	if n != 357 || keys != 2134315 || kinds[AM2TrailerDeviant] != len(am2TrailerDeviants) {
		t.Errorf("spike invariants changed (want 357 files, 2,134,315 keys, %d deviant trailers)", len(am2TrailerDeviants))
	}
}
