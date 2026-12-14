package resources

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

const bmSample = "CreateLight\r\n{\r\n\tlight_type:ambient;\r\n\tRed:90;\r\n\tGreen:91;\r\n\tBlue:92;\r\n\tAlpha:255;\r\n" +
	"\tHD:0;\r\n\tV:0;\r\n\tX:0;\r\n\tY:0;\r\n\tZ:0;\r\n\tATT0:1;\r\n\tATT1:0;\r\n\tATT2:0;\r\n\tRadius:0;\r\n}\r\n" +
	"CreateLight\r\n{\r\n\tlight_type:point;\r\n\tRed:255;\r\n\tGreen:128;\r\n\tBlue:1;\r\n\tAlpha:255;\r\n" +
	"\tHD:180;\r\n\tAngle:90;\r\n\tX:100;\r\n\tY:300;\r\n\tZ:90;\r\n\tATT0:1;\r\n\tATT1:0.5;\r\n\tATT2:0.25;\r\n\tRadius:2000;\r\n}\r\n" +
	"CreateMapActor\r\n{\r\n\tModelName:s6_3dmap;\r\n\tX:600;\r\n\tY:300;\r\n\tZ:0;\r\n\tX1:-600;\r\n\tY1:-300;\r\n" +
	"\tX2:600;\r\n\tY2:300;\r\n\tHD:180;\r\n\tScale:1.5;\r\n}\r\n"

// 0x731A60 / 0x731B00 / 0x731FF0 read the records by position; HD and V are
// radians only when their key is HD / V; the actor rectangle is absolute.
func TestParseBM(t *testing.T) {
	s := ParseBM([]byte(bmSample))
	if len(s.Lights) != 2 || len(s.Actors) != 1 {
		t.Fatalf("records %d lights %d actors", len(s.Lights), len(s.Actors))
	}
	a := s.Lights[0]
	if a.Type != BMLightAmbient || a.Red != 90 || a.Green != 91 || a.Blue != 92 || a.Alph != 255 || a.Att != [3]float32{1, 0, 0} {
		t.Fatalf("ambient %+v", a)
	}
	p := s.Lights[1]
	if p.Type != BMLightPoint || p.Red != 255 || p.Green != 128 || p.Blue != 1 || p.X != 100 || p.Y != 300 || p.Z != 90 ||
		p.Att != [3]float32{1, 0.5, 0.25} || p.Radius != 2000 {
		t.Fatalf("point %+v", p)
	}
	if math.Abs(float64(p.HD)-math.Pi) > 1e-5 || p.V != 90 { // key "Angle" is not V: raw value
		t.Fatalf("angles %v %v", p.HD, p.V)
	}
	m := s.Actors[0]
	if m.Model != "s6_3dmap" || m.X != 600 || m.Y != 300 || m.Z != 0 || m.X1 != 0 || m.Y1 != 0 || m.X2 != 1200 || m.Y2 != 600 ||
		m.HD != 180 || m.Scale != 1.5 {
		t.Fatalf("actor %+v", m)
	}
}

// The tokenizer stops at the 0x1A end mark: a truncated record keeps what
// was read and an unknown keyword leaves the light type unset.
func TestParseBMEdges(t *testing.T) {
	s := ParseBM([]byte("junk token\r\nCreateLight\r\n{\r\n\tlight_type:sun;\r\n\tRed:7"))
	if len(s.Lights) != 1 || s.Lights[0].Type != BMLightNone || s.Lights[0].Red != 0 {
		t.Fatalf("%+v", s.Lights)
	}
	for in, want := range map[string]float64{"90;": 90, "-1.5e2x": -150, "85.9375;": 85.9375, ";": 0, "+.5": 0.5} {
		if got := bmAtof(in); got != want {
			t.Fatalf("atof %q = %v", in, got)
		}
	}
}

// Every shipped .BM parses to one map actor named <s>_3dmap, one ambient
// light and point lights with ATT 1,0,0 and Radius 2000.
func TestParseBMShipped(t *testing.T) {
	dir := os.Getenv("JOA_DATA_DIR")
	if dir == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "script", "scenario", "*.bm"))
	if len(files) == 0 {
		t.Skip("no .bm files")
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := ParseBM(b)
		if len(s.Actors) != 1 || len(s.Lights) < 2 || s.Lights[0].Type != BMLightAmbient {
			t.Fatalf("%s: %d actors %d lights", f, len(s.Actors), len(s.Lights))
		}
		for _, l := range s.Lights[1:] {
			if l.Type != BMLightPoint || l.Att != [3]float32{1, 0, 0} || l.Radius != 2000 {
				t.Fatalf("%s: light %+v", f, l)
			}
		}
		if a := s.Actors[0]; a.X1 != 0 || a.Y1 != 0 || a.X2 != 2*a.X || a.Y2 != 2*a.Y || a.Scale != 1 {
			t.Fatalf("%s: actor %+v", f, a)
		}
	}
}
