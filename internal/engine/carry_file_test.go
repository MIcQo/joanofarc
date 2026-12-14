package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/savecompat"
)

// The profile file is read once at the main menu (0x4C9CD0 -> 0x4C8BB0),
// written by New Campaign before the profile is cleared (0x4C9F00) and by
// the NEXT MISSION store (0x4C8810).
func TestProfileFileLoadAndStore(t *testing.T) {
	r := newFERig(t)
	src, err := os.ReadFile(filepath.Join(os.Getenv("JOA_DATA_DIR"), "SAVE", "Player.dat"))
	if err != nil {
		t.Skip("no SAVE/Player.dat:", err)
	}
	want, err := savecompat.ParsePlayerDat(src)
	if err != nil {
		t.Fatal(err)
	}
	wv := savecompat.ViewFromPlayerDat(want)
	dir := r.eng.Config.SaveDir
	file := filepath.Join(dir, "Player.dat")
	if err := os.WriteFile(file, src, 0o644); err != nil {
		t.Fatal(err)
	}
	fe := r.eng.fe
	r.until("the main menu reads the profile file", 600, func() bool { return fe.carry.fileRead })
	got := fe.carry.prof
	if got.Name != "Player" || got.Gold != wv.Gold || got.PlayMs != wv.PlayMs || got.CommandPoints != wv.CommandPoints ||
		len(got.Characters) != len(wv.Characters) || len(got.ListA) != len(wv.ListA) || len(got.ListB) != len(wv.ListB) {
		t.Fatalf("loaded profile: gold %d play %d cp %d chars %d", got.Gold, got.PlayMs, got.CommandPoints, len(got.Characters))
	}
	if fe.carry.avail {
		t.Fatal("DAT_00A58F95 is not in the file")
	}
	// Written back unchanged, the file is the one that was read, byte for byte.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	fe.writeProfileFile()
	if b, err := os.ReadFile(file); err != nil || !bytes.Equal(b, src) {
		t.Fatalf("unchanged profile written back differs (%v)", err)
	}
	// The store rewrites the file from the profile; the decoded content is
	// the one that was read.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	fe.carry.prof.Gold = 777
	fe.writeProfileFile()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	p, err := savecompat.ParsePlayerDat(b)
	if err != nil {
		t.Fatal(err)
	}
	if v := savecompat.ViewFromPlayerDat(p); v.Gold != 777 || len(v.Characters) != len(wv.Characters) ||
		v.Characters[0].Hero.Raw != wv.Characters[0].Hero.Raw || v.CommandPoints != wv.CommandPoints {
		t.Fatalf("stored profile: gold %d chars %d", v.Gold, len(v.Characters))
	}
	if len(b) != len(src) {
		t.Fatalf("stored file is %d bytes, the read one %d", len(b), len(src))
	}
	// New Campaign: the old profile is written, then cleared under its name.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	fe.resetCarryOver()
	if _, err := os.Stat(file); err != nil {
		t.Fatal("New Campaign did not write the profile file")
	}
	if c := fe.carry; c.prof.Gold != 100 || len(c.prof.Characters) != 0 || c.prof.Name != "Player" || c.avail {
		t.Fatalf("profile after New Campaign: %+v", c.prof)
	}
}
