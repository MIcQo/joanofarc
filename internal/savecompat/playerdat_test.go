package savecompat

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// shippedPlayerDat is the retail SAVE\Player.dat: $JOA_DATA_DIR first, else
// the data folder of the checkout (found walking up from the package).
func shippedPlayerDat(t *testing.T) []byte {
	t.Helper()
	var roots []string
	if r := os.Getenv("JOA_DATA_DIR"); r != "" {
		roots = append(roots, r)
	}
	if wd, err := os.Getwd(); err == nil {
		for d := wd; ; d = filepath.Dir(d) {
			roots = append(roots, filepath.Join(d, "data"))
			if filepath.Dir(d) == d {
				break
			}
		}
	}
	for _, r := range roots {
		if b, err := os.ReadFile(filepath.Join(r, "SAVE", "Player.dat")); err == nil {
			return b
		}
	}
	t.Skip("no SAVE/Player.dat under $JOA_DATA_DIR or ./data")
	return nil
}

// diskRoundTrip writes b to a temporary SAVE\Player.dat, reads it back and
// returns the parsed profile and the re-encoded bytes of the file read.
func diskRoundTrip(t *testing.T, b []byte) (*Profile, []byte) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "SAVE", "Player.dat")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, b, 0o644); err != nil {
		t.Fatal(err)
	}
	in, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParsePlayerDat(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := MarshalPlayerDat(p)
	if err != nil {
		t.Fatal(err)
	}
	return p, out
}

// The retail profile file parses to its end and re-encodes byte for byte,
// both directly and through the profile view over its header.
func TestPlayerDatRealRoundTrip(t *testing.T) {
	b := shippedPlayerDat(t)
	p, out := diskRoundTrip(t, b)
	if !bytes.Equal(out, b) {
		t.Fatalf("round trip differs: %d bytes in, %d out", len(b), len(out))
	}
	v := ViewFromPlayerDat(p)
	if v.Name != "Player" || len(v.Characters) != len(p.CharCodes) {
		t.Fatalf("view: name %q, %d characters / %d codes", v.Name, len(v.Characters), len(p.CharCodes))
	}
	t.Logf("Player.dat: %d bytes, %d characters, gold %d, play %d ms, lists %d / %d, command points %d",
		len(b), len(v.Characters), v.Gold, v.PlayMs, len(v.ListA), len(v.ListB), v.CommandPoints)
	q, err := PlayerDatFromViewHead(v, &p.P)
	if err != nil {
		t.Fatal(err)
	}
	if vb, err := MarshalPlayerDat(q); err != nil || !bytes.Equal(vb, b) {
		t.Fatalf("view round trip differs (%v)", err)
	}
	// Played fields replace the header's; the stale pointers stay.
	v.Gold, v.CommandPoints = 99, 5
	q, _ = PlayerDatFromViewHead(v, &p.P)
	if get32(q.P[:], 0x38) != 99 || get32(q.P[:], 0x40) != 5 || q.CommandPts != 5 ||
		get32(q.P[:], 0x2C) != get32(p.P[:], 0x2C) || !bytes.Equal(q.Name[:], p.Name[:]) {
		t.Fatalf("header % x", q.P)
	}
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
	if dq, out := diskRoundTrip(t, b); !bytes.Equal(out, b) || len(dq.Characters) != 1 || len(dq.Characters[0].Heroes) != 2 {
		t.Fatal("on-disk round trip differs")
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

// Over a read header, an emptied character table zeroes the table pointer
// +0x24 (0x4C8BB0) and a new name replaces the old one in both name blocks.
func TestPlayerDatHeadEmptyTable(t *testing.T) {
	var head [ProfileSize]byte
	copy(head[:], "Old")
	head[0x10] = 0xAA // stale bytes after the NUL
	put32(head[:], 0x24, 0x146D71B0)
	put32(head[:], 0x44, 0x01020304)
	p, err := PlayerDatFromViewHead(ProfileView{Name: "Old", Gold: 7}, &head)
	if err != nil {
		t.Fatal(err)
	}
	if get32(p.P[:], 0x24) != 0 || get32(p.P[:], 0x44) != 0x01020304 || p.P[0x10] != 0xAA || p.Name[0x10] != 0xAA || get32(p.P[:], 0x38) != 7 {
		t.Fatalf("header % x", p.P)
	}
	if p, _ = PlayerDatFromViewHead(ProfileView{Name: "New"}, &head); string(p.Name[:4]) != "New\x00" || p.P[0x10] != 0 {
		t.Fatalf("renamed header % x", p.P[:0x20])
	}
}
