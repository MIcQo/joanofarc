package replay

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestReplayRoundTrip(t *testing.T) {
	f := &File{
		Header: Header{Version: Version, SimSeed: 7, CosmeticSeed: 9, Rules: []byte(`{"FixOriginalQuirks":false}`),
			Fingerprint: []FileHash{{Path: "Resource/STD.SET", SHA256: "ab"}, {Path: "x", Missing: true}},
			Boot:        Boot{Mission: 1, Play: true, Headless: true, Scheme: "K"}},
		Frames: []Frame{{DTNanos: 2e6, In: Input{Down: []int{3, 5}, Focused: true}},
			{DTNanos: 33e6, In: Input{Pressed: []int{17}, MouseX: 12.5, Pad: &Pad{Hat: -1, Buttons: []bool{true}}}}},
	}
	var buf bytes.Buffer
	if err := Write(&buf, f); err != nil {
		t.Fatal(err)
	}
	g, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f, g) {
		t.Fatalf("round trip:\n%+v\n%+v", f, g)
	}
}

func TestReplayRejectsVersion(t *testing.T) {
	_, err := Read(strings.NewReader(`{"version":99}` + "\n"))
	if !errors.Is(err, ErrVersion) {
		t.Fatalf("err = %v", err)
	}
}

func TestFingerprintDiff(t *testing.T) {
	want := []FileHash{{Path: "a", SHA256: "1"}, {Path: "b", SHA256: "2"}, {Path: "c", Missing: true}}
	got := []FileHash{{Path: "a", SHA256: "1"}, {Path: "b", SHA256: "3"}}
	d := FingerprintDiff(want, got)
	if len(d) != 2 || !strings.HasPrefix(d[0], "b:") || !strings.HasPrefix(d[1], "c:") {
		t.Fatalf("diff = %v", d)
	}
}

func cps(hashes ...string) []Checkpoint {
	out := make([]Checkpoint, len(hashes))
	for i, h := range hashes {
		out[i] = Checkpoint{Tick: i * 10, Hash: h, Fields: map[string]string{"rng": "r", "unit[3]": h}}
	}
	return out
}

func TestBisect(t *testing.T) {
	if d := Bisect(cps("a", "b", "c"), cps("a", "b", "c")); d != nil {
		t.Fatalf("equal logs diverge: %+v", d)
	}
	d := Bisect(cps("a", "b", "c", "d"), cps("a", "b", "x", "y"))
	if d == nil || d.Tick != 20 || d.LastEqual != 10 || !reflect.DeepEqual(d.Fields, []string{"unit[3]"}) {
		t.Fatalf("divergence = %+v", d)
	}
	d = Bisect(cps("a", "b"), cps("a", "b", "c"))
	if d == nil || !d.Missing || d.Tick != 20 {
		t.Fatalf("short log = %+v", d)
	}
	var buf bytes.Buffer
	if err := WriteLog(&buf, cps("a", "b")); err != nil {
		t.Fatal(err)
	}
	l, err := ReadLog(&buf)
	if err != nil || !reflect.DeepEqual(l, cps("a", "b")) {
		t.Fatalf("log round trip %v %v", l, err)
	}
}
