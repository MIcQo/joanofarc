package mesh

import (
	"encoding/binary"
	"math"
	"testing"
)

type bw struct{ b []byte }

func (w *bw) i(v int32)   { w.b = binary.LittleEndian.AppendUint32(w.b, uint32(v)) }
func (w *bw) f(v float32) { w.i(int32(math.Float32bits(v))) }
func (w *bw) name(s string) {
	var n [50]byte
	copy(n[:], s)
	w.b = append(w.b, n[:]...)
}

func TestParseMDAAndMA(t *testing.T) {
	w := &bw{}
	w.i(1)  // objects
	w.i(10) // verts
	w.i(1)  // morphed
	w.i(7)
	for i := 0; i < 6; i++ {
		w.f(float32(i))
	}
	w.i(1) // frames
	w.name("smile")
	w.i(1) // count
	w.i(7)
	for i := 0; i < 12; i++ {
		w.f(float32(i))
	}
	m, err := ParseMDA(w.b)
	if err != nil {
		t.Fatal(err)
	}
	if m.Objects[0].Base[0].Index != 7 || m.Frames[0].Objects[0][0].V4[2] != 11 || m.FrameIndex("smile") != 1 {
		t.Fatalf("%+v", m)
	}
	if _, err := ParseMDA(append(w.b, 0)); err == nil {
		t.Fatal("trailing byte accepted")
	}

	a := &bw{}
	a.i(2)
	a.f(366.67)
	a.name("smile")
	a.i(2)
	a.f(0)
	a.f(0)
	a.f(100)
	a.f(1)
	a.name("missing") // not in MDA: no key block
	ma, err := ParseMA(a.b, m)
	if err != nil {
		t.Fatal(err)
	}
	if len(ma.Tracks) != 2 || len(ma.Tracks[0].Keys) != 2 || ma.Tracks[0].Keys[1].Weight != 1 || ma.Tracks[1].Keys != nil || ma.DurationMs != 366.67 {
		t.Fatalf("%+v", ma)
	}
}

func TestAllShippedMDAMA(t *testing.T) {
	mdas := map[string]*MDA{}
	n := walkData(t, ".mda", func(p string, b []byte) {
		m, err := ParseMDA(b)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			return
		}
		mdas[p] = m
	})
	t.Logf("%d .MDA files parsed", n)
}
