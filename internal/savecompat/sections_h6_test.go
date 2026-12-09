package savecompat

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestH6RetailSectionsRoundTrip(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	files, _ := filepath.Glob(filepath.Join(root, "SAVE", "*.SAV"))
	if len(files) == 0 {
		t.Skip("no retail saves")
	}
	for _, p := range files {
		raw, _ := os.ReadFile(p)
		sf, err := ParseSAV(raw, ParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		s := sf.Sections
		if s[5].News == nil || s[7].Places == nil || s[11].Throws == nil {
			t.Fatalf("%s: typed sections missing", p)
		}
		out, err := MarshalSAV(sf)
		if err != nil || !bytes.Equal(out, raw) {
			t.Errorf("%s: whole-file round trip failed (%v)", p, err)
		}
		for _, sl := range s[7].Places.Slots {
			if sl.Live && sl.Place.HasLink() && sl.LinkID != 1 {
				t.Logf("%s: link %d", p, sl.LinkID)
			}
		}
		for i, tr := range s[18].Triggers.Recs {
			switch tr.Type {
			case 0x100, 0x1000, 0x800:
				t.Logf("%s: trigger %d type %#x x=%v z=%v a=%v b=%v", filepath.Base(p), i, tr.Type, tr.Float(0), tr.Float(1), tr.Float(2), tr.Float(3))
			}
		}
		t.Logf("%s: news=%d places=%d throws=%d", filepath.Base(p), len(s[5].News.Recs), len(s[7].Places.Slots), len(s[11].Throws.Slots))
	}
}

func TestH6Synthetic(t *testing.T) {
	var pl Place
	copy(pl.Name[:], "Gate")
	pl.RecNo, pl.Owner, pl.Pos = 1, 2, [3]float32{1, 2, 3}
	pl.SetLinked(true)
	pa := &PlaceArraySnapshot{Slots: []PlaceSlot{{}, {Live: true, Place: pl, LinkID: 1}}, FreeList: []FreeEntry{{1, FreeListPoison}}}
	b, _ := MarshalPlaceSection(pa)
	v, err := ParsePlaceSection(b)
	if err != nil || v.Slots[1].LinkID != 1 || v.Slots[1].Place.Pos[2] != 3 {
		t.Fatal(err, v)
	}
	b2, _ := MarshalPlaceSection(v)
	if !bytes.Equal(b, b2) {
		t.Fatal("place")
	}
	ta := &ThrowItemArraySnapshot{Slots: []ThrowSlot{{Live: true}, {}}}
	b, _ = MarshalThrowItemSection(ta)
	tv, err := ParseThrowItemSection(b)
	if err != nil || !tv.Slots[0].Live {
		t.Fatal(err)
	}
	if b2, _ = MarshalThrowItemSection(tv); !bytes.Equal(b, b2) {
		t.Fatal("throw")
	}
	na := &NewsSnapshot{Recs: make([][NewsSize]byte, 2)}
	b, _ = MarshalNewsSection(na)
	if nv, err := ParseNewsSection(b); err != nil || len(nv.Recs) != 2 {
		t.Fatal(err)
	}
	var tr Territory
	tr.ShapeCount, tr.ShapeType[0] = 1, ShapeCircle
	tr.Coord[0][0], tr.Coord[8][0], tr.Coord[5][0] = 10, 1000, 0x77147A2C
	tr.Raw[0x47] = 1
	tr.ZeroResidue()
	if tr.Coord[5][0] != 0 || tr.Coord[8][0] != 1000 || tr.Raw[0x47] != 0 {
		t.Fatal("ZeroResidue")
	}
	var g Trigger
	g.Type = 0x100
	g.SetFloat(0, 12055)
	e := g.encode()
	var g2 Trigger
	g2.Raw = e
	g2.decode()
	if g2.Float(0) != 12055 {
		t.Fatal("trigger f32")
	}
}

func TestConfigOptionDefaults(t *testing.T) {
	c := DefaultConfig(3000)
	for _, o := range ConfigOptions {
		switch o.Name {
		case "GrassEnabled", "GrassDrawDistance", "GrassDensity", "ShadowLevel", "GameLevel":
			continue
		}
		if g := c.Get(o); float32(g) != float32(o.Default) {
			t.Errorf("%s: %v want %v", o.Name, g, o.Default)
		}
	}
	if c.MouseSensitivity() != 0 || math.Abs(c.MouseTurnScale()-0.9) > 1e-9 {
		t.Fatal("sens")
	}
	if len(c.Marshal()) != ConfigSize || c.Raw[0x49] != 0 || c.Raw[0x4A] != 1 {
		t.Fatal("0x44 block")
	}
	c.Set(ConfigOptions[13], 5)
	if c.MouseSensitivity() != 1 {
		t.Fatal("clamp")
	}
	if SliderToGamma(100) != 6.0 || SliderToDrawDistance(20) != 0x4001 {
		t.Fatal("sliders")
	}
}
