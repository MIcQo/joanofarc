package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"joanofarc/internal/format/dbf"
	"joanofarc/internal/format/level"
	"joanofarc/internal/format/res"
)

func buildSyntheticInstall(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	resDir := filepath.Join(root, "Resource")
	if err := os.MkdirAll(resDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tblBytes, err := dbf.Marshal(&dbf.Table{
		Version:      3,
		Year:         2003,
		Month:        11,
		Day:          1,
		HasEOFMarker: true,
		Fields: []dbf.Field{
			{Name: "CODE", Type: 'C', Len: 10},
			{Name: "NAME", Type: 'C', Len: 24},
		},
		Rows: [][]string{
			{"JOAN", "Joan of Orléans"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	stdSet, err := res.Marshal(res.RES13, []res.RawEntry{{Name: "HEADER", Payload: tblBytes}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(resDir, "STD.SET"), stdSet, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(resDir, "INTERFAC.SET"), stdSet, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(resDir, "CURSOR.RES"), tblBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	gp, err := res.Marshal(res.RES13, []res.RawEntry{
		{Name: "UNIT", Payload: []byte("{UNIT}\r\n[DEF_RAT]0.3\r\n[DEX_DAM]1.5\r\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(resDir, "GAMEPLAY.RES"), gp, 0o644); err != nil {
		t.Fatal(err)
	}

	// Add an empty placeholder and a marker file to exercise both paths.
	if err := os.WriteFile(filepath.Join(resDir, "anim_am2.res"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "super_cheat_mode.sys"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestValidateSyntheticInstall(t *testing.T) {
	root := buildSyntheticInstall(t)

	var out, errOut bytes.Buffer
	if err := run([]string{"validate", "-data", root}, &out, &errOut); err != nil {
		t.Fatalf("validate failed: %v\nstdout:\n%s", err, out.String())
	}
	got := out.String()
	for _, want := range []string{"Validation OK.", "3 RES13", "DBF tables OK:     3", "GAMEPLAY entries:  2", "super_cheat_mode.sys"} {
		if !strings.Contains(got, want) {
			t.Errorf("validate output missing %q:\n%s", want, got)
		}
	}
}

func TestValidateMissingRequiredFails(t *testing.T) {
	emptyDir := t.TempDir()
	var out, errOut bytes.Buffer
	err := run([]string{"validate", "-data", emptyDir}, &out, &errOut)
	if err == nil {
		t.Fatalf("expected validate on empty dir to fail; output:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "missing required file") {
		t.Fatalf("expected missing required file message, got:\n%s", out.String())
	}
}

func TestDumpSubcommands(t *testing.T) {
	root := buildSyntheticInstall(t)

	var out, errOut bytes.Buffer
	if err := run([]string{"dump", "res", filepath.Join(root, "Resource", "STD.SET")}, &out, &errOut); err != nil {
		t.Fatalf("dump res: %v", err)
	}
	if !strings.Contains(out.String(), "RES13: 1 entries") || !strings.Contains(out.String(), "HEADER") {
		t.Fatalf("unexpected dump res output:\n%s", out.String())
	}

	out.Reset()
	if err := run([]string{"dump", "dbf", filepath.Join(root, "Resource", "STD.SET"), "HEADER"}, &out, &errOut); err != nil {
		t.Fatalf("dump dbf: %v", err)
	}
	if !strings.Contains(out.String(), "Joan of Orléans") {
		t.Fatalf("unexpected dump dbf output:\n%s", out.String())
	}

	out.Reset()
	if err := run([]string{"dump", "gameplay", filepath.Join(root, "Resource", "GAMEPLAY.RES"), "UNIT"}, &out, &errOut); err != nil {
		t.Fatalf("dump gameplay: %v", err)
	}
	if !strings.Contains(out.String(), "{UNIT} [DEF_RAT] = 0.3") {
		t.Fatalf("unexpected dump gameplay output:\n%s", out.String())
	}
}

func TestRenderPoseHeadless(t *testing.T) {
	root := t.TempDir()
	stageDir := filepath.Join(root, "map", "scenario1")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Build a minimal 2x2 .gri file.
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, int32(2))
	_ = binary.Write(&buf, binary.LittleEndian, int32(2))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	for p := 0; p < 16; p++ {
		plane := make([]byte, 9)
		if p == 0 {
			plane[0], plane[1], plane[3], plane[4] = 1, 1, 1, 1
		}
		buf.Write(level.EncodeRLE(plane))
	}
	if err := os.WriteFile(filepath.Join(stageDir, "S1L1.gri"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	outPNG := filepath.Join(t.TempDir(), "pose.png")
	var out, errOut bytes.Buffer
	err := run([]string{
		"render-pose",
		"-data", root,
		"-stage", "S1L1",
		"-pose", "64,64,0,45,30,300",
		"-width", "64",
		"-height", "48",
		"-headless",
		"-out", outPNG,
	}, &out, &errOut)
	if err != nil {
		t.Fatalf("render-pose png failed: %v", err)
	}
	if !strings.Contains(out.String(), "captured ") {
		t.Fatalf("unexpected output: %s", out.String())
	}
	if st, err := os.Stat(outPNG); err != nil || st.Size() == 0 {
		t.Fatalf("expected non-empty PNG at %s: stat=%v err=%v", outPNG, st, err)
	}

	outBMP := filepath.Join(t.TempDir(), "preview.bmp")
	out.Reset()
	err = run([]string{
		"render-pose",
		"-data", root,
		"-stage", "S1L1",
		"-save-preview",
		"-headless",
		"-out", outBMP,
	}, &out, &errOut)
	if err != nil {
		t.Fatalf("render-pose save-preview failed: %v", err)
	}
	st, err := os.Stat(outBMP)
	if err != nil || st.Size() != 393270 {
		t.Fatalf("save-preview BMP size = %d (err=%v), want 393270", st.Size(), err)
	}
}

func TestMoviesInfo(t *testing.T) {
	install, cache := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(install, "MOVIE"), 0o755)
	os.WriteFile(filepath.Join(install, "MOVIE", "ENLIGHT.WMV"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(install, "MOVIE", "INTRO.WMV"), []byte("x"), 0o644)

	var out bytes.Buffer
	if err := runMoviesInfo([]string{"-data", install, "-media-cache", cache}, &out); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); !strings.Contains(s, "0 of 2 movies will play") || !strings.Contains(s, "joa-import") {
		t.Fatalf("no-cache report:\n%s", s)
	}

	os.MkdirAll(filepath.Join(cache, "movie"), 0o755)
	os.WriteFile(filepath.Join(cache, "movie", "enlight.mpg"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(cache, "movie", "intro.mpg"), []byte("x"), 0o644)
	out.Reset()
	if err := runMoviesInfo([]string{"-data", install, "-media-cache", cache}, &out); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); !strings.Contains(s, "the startup movies will play") || !strings.Contains(s, "media-cache") {
		t.Fatalf("cached report:\n%s", s)
	}
}
