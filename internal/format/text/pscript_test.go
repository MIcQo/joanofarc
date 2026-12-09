package text

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

const samplePScript = `ParticleSystem " CampFire " 1.00
{
   Position = XYZ(0.00,0.00,4.00)
   SourceBlending = 5
   DestBlending = 2

   EventSequence " Flame "
   {
      Offset = XYZ(0.00,0.00,10.00)
      LifeTime = random(0.50,1.00)
      EmitRate = random(20,30)
      EmitRadius = XYZ(random(-3.00,3.00),random(-3.00,3.00),random(0.00,0.00))
      Gravity = XYZ(0.00,0.00,50.00)
      Has_Rotation = 1
      Rotation_Speed = random(-4.00,4.00)
      Texture = " P_Glow_01 "
      NumParticles = 15
      Loop = 0

      Initial Velocity = XYZ(random(10.00,-5.00), random(0.00,0.00), random(50.00,20.00))
      Initial Size = random(5.00,15.00)
      Initial Color = RGBA(random(250,141), random(67,38), random(5,3), random(200,255))

      //// Color 1
      Fade So At 1.00 Color = RGBA(random(255,255),random(255,255),random(255,255),random(0,0))
      //// Size 2
      Fade So At 0.00 Size = random(1.00,1.00)
      Fade So At 0.50 Size = 4.00
      //// Velocity 0
   }
}
`

func TestParseParticleSystem(t *testing.T) {
	ps, err := ParseParticleSystem([]byte(samplePScript))
	if err != nil {
		t.Fatal(err)
	}
	if ps.Name != "CampFire" || ps.Version != "1.00" || ps.SourceBlending != 5 || ps.DestBlending != 2 || ps.Position[2].Min != 4 {
		t.Fatalf("header = %+v", ps)
	}
	if len(ps.Sequences) != 1 {
		t.Fatalf("%d sequences", len(ps.Sequences))
	}
	s := ps.Sequences[0]
	if s.Name != "Flame" || s.Texture != "P_Glow_01" || s.NumParticles != 15 || !s.HasLoop || s.Loop != 0 || s.TextureNumber != 1 {
		t.Fatalf("sequence = %+v", s)
	}
	if s.LifeTime != (PScalar{0.5, 1, true}) || s.InitialVelocity[0] != (PScalar{10, -5, true}) || s.InitialColor[3] != (PScalar{200, 255, true}) {
		t.Fatalf("values = %+v", s)
	}
	if len(s.ColorKeys) != 1 || s.ColorKeys[0].T != 1 || s.ColorKeys[0].Color[3].Max != 0 {
		t.Fatalf("colour keys = %+v", s.ColorKeys)
	}
	if len(s.SizeKeys) != 2 || s.SizeKeys[1].T != 0.5 || s.SizeKeys[1].Scalar != (PScalar{4, 4, false}) || !s.SizeKeys[1].Scalar.Const() {
		t.Fatalf("size keys = %+v", s.SizeKeys)
	}
	if len(s.Unknown) != 0 || len(ps.Unknown) != 0 {
		t.Fatalf("unknown = %v / %v", s.Unknown, ps.Unknown)
	}

	for _, bad := range []string{
		"",
		"EventSequence \" a \"\n{\n}\n",
		"ParticleSystem \" a \" 1.00\n{\n Position = XYZ(1,2)\n}\n",
		"ParticleSystem \" a \" 1.00\n{\n",
		"ParticleSystem \" a \" 1.00\n{\n EventSequence \" b \"\n {\n Fade So At x Color = 1\n }\n}\n",
	} {
		if _, err := ParseParticleSystem([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

var keyCountComment = regexp.MustCompile(`(?m)^\s*//// (Color|Size|Velocity) (\d+)`)

// TestShippedParticleScripts parses all 266 script\pscript\*.txt files with
// no unknown statements, and checks the "//// Color N" comments the exporter
// writes against the parsed keyframe counts.
func TestShippedParticleScripts(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	files, _ := filepath.Glob(filepath.Join(root, "script", "pscript", "*.txt"))
	if len(files) == 0 {
		t.Skip("no particle scripts")
	}
	seqs, keys, hand := 0, 0, 0
	for _, p := range files {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		ps, err := ParseParticleSystem(raw)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
			continue
		}
		if len(ps.Unknown) != 0 {
			t.Errorf("%s: unknown %v", filepath.Base(p), ps.Unknown)
		}
		// The comments come in Color/Size/Velocity triples, one per sequence.
		want := keyCountComment.FindAllStringSubmatch(string(raw), -1)
		if len(want) == 0 {
			hand++ // AttackSword.txt and Snow.txt were written by hand: no count comments
			seqs += len(ps.Sequences)
			continue
		}
		if len(want) != 3*len(ps.Sequences) {
			t.Errorf("%s: %d count comments for %d sequences", filepath.Base(p), len(want), len(ps.Sequences))
			continue
		}
		for i, s := range ps.Sequences {
			seqs++
			keys += len(s.ColorKeys) + len(s.SizeKeys) + len(s.VelocityKeys)
			if len(s.Unknown) != 0 {
				t.Errorf("%s/%s: unknown %v", filepath.Base(p), s.Name, s.Unknown)
			}
			got := map[string]int{"Color": len(s.ColorKeys), "Size": len(s.SizeKeys), "Velocity": len(s.VelocityKeys)}
			for _, m := range want[3*i : 3*i+3] {
				n, _ := strconv.Atoi(m[2])
				if got[m[1]] != n && !(filepath.Base(p) == "watersplash.txt" && m[1] == "Velocity") {
					// watersplash.txt was edited by hand after export: 3 velocity keys, comment says 1.
					t.Errorf("%s/%s: %d %s keys, comment says %d", filepath.Base(p), s.Name, got[m[1]], m[1], n)
				}
			}
		}
	}
	t.Logf("%d particle scripts (%d hand-written): %d event sequences, %d keyframes", len(files), hand, seqs, keys)
	if hand > 2 {
		t.Errorf("%d scripts without count comments, want 2", hand)
	}
}
