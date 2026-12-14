package savecompat

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The retail profile file parses to its end and re-encodes byte for byte.
func TestPlayerDatRealRoundTrip(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	b, err := os.ReadFile(filepath.Join(root, "SAVE", "Player.dat"))
	if err != nil {
		t.Skip("no SAVE/Player.dat:", err)
	}
	p, err := ParsePlayerDat(b)
	if err != nil {
		t.Fatal(err)
	}
	out, err := MarshalPlayerDat(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, b) {
		t.Fatalf("round trip differs: %d bytes in, %d out", len(b), len(out))
	}
	v := ViewFromPlayerDat(p)
	if v.Name != "Player" || len(v.Characters) != len(p.CharCodes) {
		t.Fatalf("view: name %q, %d characters / %d codes", v.Name, len(v.Characters), len(p.CharCodes))
	}
	t.Logf("Player.dat: %d bytes, %d characters, gold %d, play %d ms, lists %d / %d, command points %d",
		len(b), len(v.Characters), v.Gold, v.PlayMs, len(v.ListA), len(v.ListB), v.CommandPoints)
}

// A synthetic profile with followers, both id lists and a negative tail
// survives the encoder and the decoder; the counts are shorts in the file.
func TestPlayerDatSyntheticRoundTrip(t *testing.T) {
	v := ProfileView{Name: "Tester", Gold: 4321, PlayMs: 987654, CommandPoints: 12,
		ListA: []uint16{3, 5, 0x1234}, ListB: []uint16{9}}
	var c ProfileCharacter
	copy(c.Code[:], "JOAN_OF_ARC")
	c.Hero.Raw[0x3B] = 7
	c.Heroes = []HeroSnapshot{{}, {}}
	c.Heroes[1].Raw[0x11C] = 0x55
	v.Characters = []ProfileCharacter{c}
	p, err := PlayerDatFromView(v)
	if err != nil {
		t.Fatal(err)
	}
	b, err := MarshalPlayerDat(p)
	if err != nil {
		t.Fatal(err)
	}
	// profile[0x48] + name[0x20] + count + one code, then the character.
	if got := int32(get32(b, ProfileSize+ProfileNameSize)); got != 1 {
		t.Fatalf("character count %d", got)
	}
	tail := b[len(b)-2-2-2-2*3-2:]
	if want := []byte{3, 0, 3, 0, 5, 0, 0x34, 0x12, 1, 0, 9, 0, 12, 0}; !bytes.Equal(tail, want) {
		t.Fatalf("list tail % x, want % x", tail, want)
	}
	q, err := ParsePlayerDat(b)
	if err != nil {
		t.Fatal(err)
	}
	got := ViewFromPlayerDat(q)
	if got.Name != v.Name || got.Gold != v.Gold || got.PlayMs != v.PlayMs || got.CommandPoints != v.CommandPoints ||
		len(got.Characters) != 1 || len(got.Characters[0].Heroes) != 2 || got.Characters[0].Heroes[1].Raw[0x11C] != 0x55 ||
		len(got.ListA) != 3 || got.ListA[2] != 0x1234 || len(got.ListB) != 1 || got.ListB[0] != 9 {
		t.Fatalf("decoded view %+v", got)
	}
	again, err := MarshalPlayerDat(q)
	if err != nil || !bytes.Equal(again, b) {
		t.Fatalf("second encode differs (%v)", err)
	}
	// A truncated file is an error, not a short profile.
	if _, err := ParsePlayerDat(b[:len(b)-1]); err == nil {
		t.Fatal("truncated file parsed")
	}
	// The tail short is sign-extended into the dword +0x40.
	b[len(b)-2], b[len(b)-1] = 0xFE, 0xFF
	if q, err = ParsePlayerDat(b); err != nil || int32(q.CommandPts) != -2 {
		t.Fatalf("tail: %v %d", err, int32(q.CommandPts))
	}
}
