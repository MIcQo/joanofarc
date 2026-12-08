package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"joanofarc/internal/format/dbf"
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
