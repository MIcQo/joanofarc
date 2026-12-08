package light

import (
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDayLgtScaSynthetic(t *testing.T) {
	dayBytes := []byte("" +
		"StageCount : 2\r\n" +
		"RainProbability : 25\r\n" +
		"RainPercentage : 50\r\n" +
		"SkyMesh : model\\sky01.smo\r\n" +
		"CloudTexture1 : cloud1.dds\r\n" +
		"CloudTexture2 : cloud2.dds\r\n" +
		"StageName : Normal_06\r\n" +
		"StartTime : 360\r\n" +
		"Duration : 360\r\n" +
		"StageName : Normal_12\r\n" +
		"StartTime : 720\r\n" +
		"Duration : 360\r\n")

	day, err := ParseDay(dayBytes)
	if err != nil {
		t.Fatalf("ParseDay: %v", err)
	}
	if len(day.Stages) != 2 || day.SkyMesh != `model\sky01.smo` || day.Stages[1].Name != "Normal_12" || day.Stages[1].StartTime != 720 {
		t.Fatalf("unexpected DaySchedule: %+v", day)
	}

	lgtBytes := []byte("" +
		"LightNum : 2\r\n" +
		"StageNum : 1\r\n" +
		"IsOn : 1\r\n" +
		"StageName : Normal_12\r\n" +
		"Type : 1\r\n" +
		"Red : 255\r\nGreen : 240\r\nBlue : 220\r\nAlpha : 255\r\n" +
		"HDir : 45\r\nVDir : 90\r\n" +
		"IsOn : 1\r\n" +
		"StageName : Normal_12\r\n" +
		"Type : 0\r\n" +
		"Red : 100\r\nGreen : 110\r\nBlue : 120\r\nAlpha : 255\r\n")

	ls, err := ParseLGT(lgtBytes)
	if err != nil {
		t.Fatalf("ParseLGT: %v", err)
	}
	entries := ls.ByStage["Normal_12"]
	if len(entries) != 2 || entries[0].Type != LightDirectional || entries[0].VDir != 90 || entries[1].Type != LightAmbient {
		t.Fatalf("unexpected LightSet: %+v", entries)
	}

	scaBytes := []byte("" +
		"StageName : Normal_12\r\n" +
		"Rayleigh : 0.0025\r\n" +
		"Mie : 0.001\r\n" +
		"Inscattering : 1.0\r\n" +
		"G : -0.85\r\n" +
		"DistanceModifier : 0.5\r\n" +
		"Red : 1.0\r\nGreen : 0.95\r\nBlue : 0.85\r\n" +
		"DirectionX : 0.5\r\nDirectionY : 0.5\r\nDirectionZ : 0.707\r\n")

	ss, err := ParseSCA(scaBytes)
	if err != nil {
		t.Fatalf("ParseSCA: %v", err)
	}
	st, ok := ss.ByStage["Normal_12"]
	if !ok || st.G != float32(-0.85) || st.Direction[2] != float32(0.707) {
		t.Fatalf("unexpected ScatterStage: ok=%v st=%+v", ok, st)
	}

	// Synthetic ps.1.0 bytecode: version + tex + texkill + end.
	var pso [24]byte
	binary.LittleEndian.PutUint32(pso[0:], 0xFFFF0100)
	binary.LittleEndian.PutUint32(pso[4:], 0x42)  // tex (1 arg)
	binary.LittleEndian.PutUint32(pso[12:], 0x41) // texkill (1 arg)
	binary.LittleEndian.PutUint32(pso[20:], 0x0000FFFF)
	maj, min, ins, err := ParsePSO(pso[:])
	if err != nil || maj != 1 || min != 0 || len(ins) != 2 || ins[1].Op != "texkill" {
		t.Fatalf("ParsePSO: (%d.%d, %+v, %v)", maj, min, ins, err)
	}

	names, err := ParseNVO([]byte("NVFO....NVFNtransform_to_eyespace\x00NVFNscattering\x00"))
	if err != nil || len(names) != 2 || names[1] != "scattering" {
		t.Fatalf("ParseNVO: (%v, %v)", names, err)
	}
}

func globExt(t *testing.T, root, ext string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := strings.ToLower(d.Name())
			if p != root && (n == "src" || n == "re") && filepath.Dir(p) == root {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ext) {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestShippedLightingAndShaders carries over all T1 invariants from the retired
// render spike (docs/04-file-formats.md §10a). Skips when JOA_DATA_DIR is unset.
func TestShippedLightingAndShaders(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 lighting/shader test")
	}

	// 1. Validate .pso files
	for _, p := range globExt(t, root, ".pso") {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		_, _, ins, err := ParsePSO(b)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
			continue
		}
		if len(ins) < 2 || ins[1].Op != "texkill" {
			t.Errorf("%s: expected texkill as 2nd instruction", filepath.Base(p))
		}
	}

	// 2. Validate .nvo files
	for _, p := range globExt(t, root, ".nvo") {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		names, err := ParseNVO(b)
		if err != nil || len(names) == 0 {
			t.Errorf("%s: ParseNVO=%v err=%v", filepath.Base(p), names, err)
		}
	}

	// 3. Validate common.lgt / common.sca / all .day cross-references
	lgtBytes, err := os.ReadFile(filepath.Join(root, "map", "common.lgt"))
	if err != nil {
		t.Fatal(err)
	}
	scaBytes, err := os.ReadFile(filepath.Join(root, "map", "common.sca"))
	if err != nil {
		t.Fatal(err)
	}
	ls, err := ParseLGT(lgtBytes)
	if err != nil {
		t.Fatal(err)
	}
	ss, err := ParseSCA(scaBytes)
	if err != nil {
		t.Fatal(err)
	}
	for name, entries := range ls.ByStage {
		if len(entries) != 2 {
			t.Errorf("common.lgt stage %s has %d lights, want 2", name, len(entries))
		}
	}
	for _, p := range globExt(t, root, ".day") {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		day, err := ParseDay(b)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
			continue
		}
		for _, st := range day.Stages {
			if len(ls.ByStage[st.Name]) == 0 {
				t.Errorf("%s: stage %q missing from common.lgt", filepath.Base(p), st.Name)
			}
			if _, ok := ss.ByStage[st.Name]; !ok {
				t.Errorf("%s: stage %q missing from common.sca", filepath.Base(p), st.Name)
			}
		}
	}

	// 4. Validate special.lgt / special.sca weather overrides
	slBytes, err := os.ReadFile(filepath.Join(root, "map", "special.lgt"))
	if err != nil {
		t.Fatal(err)
	}
	ssBytes, err := os.ReadFile(filepath.Join(root, "map", "special.sca"))
	if err != nil {
		t.Fatal(err)
	}
	sls, err := ParseLGT(slBytes)
	if err != nil {
		t.Fatal(err)
	}
	sss, err := ParseSCA(ssBytes)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Rain", "Snow"} {
		if len(sls.ByStage[want]) != 2 {
			t.Errorf("special.lgt missing 2 lights for %s", want)
		}
		if _, ok := sss.ByStage[want]; !ok {
			t.Errorf("special.sca missing %s", want)
		}
	}
}
