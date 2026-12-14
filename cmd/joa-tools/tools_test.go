package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"joanofarc/internal/format/replay"
	"joanofarc/internal/platform"
	"joanofarc/internal/savecompat"
)

// TestMain doubles as a fake game executable for the replay subcommands:
// with JOA_TOOLS_FAKE_GAME set the test binary behaves like cmd/game's
// -replay-record / -replay-run (a hash per frame derived from the frame's
// input, FAKE_DIVERGE_AT changing every hash from that tick on).
func TestMain(m *testing.M) {
	if os.Getenv("JOA_TOOLS_FAKE_GAME") != "" {
		os.Exit(fakeGame(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func fakeGame(args []string) int {
	fs := flag.NewFlagSet("game", flag.ContinueOnError)
	rec := fs.String("replay-record", "", "")
	run := fs.String("replay-run", "", "")
	every := fs.Int("replay-every", 30, "")
	fields := fs.Bool("replay-fields", false, "")
	out := fs.String("replay-out", "", "")
	fs.Bool("replay-force", false, "")
	fs.String("data", "", "")
	fs.Int("mission", 0, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	switch {
	case *rec != "":
		f := &replay.File{Header: replay.Header{Version: replay.Version, SimSeed: 7, Boot: replay.Boot{Mission: 1, Headless: true}}}
		for i := 0; i < 5; i++ {
			f.Frames = append(f.Frames, replay.Frame{DTNanos: 2e6, In: replay.Input{Pressed: []int{i}}})
		}
		w, _ := os.Create(*rec)
		defer w.Close()
		if replay.Write(w, f) != nil {
			return 1
		}
	case *run != "":
		r, err := os.Open(*run)
		if err != nil {
			return 1
		}
		f, err := replay.Read(r)
		r.Close()
		if err != nil {
			return 1
		}
		div := 1 << 30
		fmt.Sscan(os.Getenv("FAKE_DIVERGE_AT"), &div)
		var cps []replay.Checkpoint
		for i := range f.Frames {
			n := i + 1
			if n%*every != 0 && n != len(f.Frames) {
				continue
			}
			h := fmt.Sprintf("h%d", n)
			c := replay.Checkpoint{Tick: n, Hash: h}
			if n >= div {
				c.Hash += "x"
			}
			if *fields {
				c.Fields = map[string]string{"rng.sim": "r", "unit[2]": c.Hash}
			}
			cps = append(cps, c)
		}
		w, _ := os.Create(*out)
		defer w.Close()
		if replay.WriteLog(w, cps) != nil {
			return 1
		}
	}
	return 0
}

func fakeGameEnv(t *testing.T) string {
	t.Setenv("JOA_TOOLS_FAKE_GAME", "1")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return self
}

func TestReplayRecordRunBisect(t *testing.T) {
	bin := fakeGameEnv(t)
	dir := t.TempDir()
	rp := filepath.Join(dir, "m1.jrp")
	var out, errb bytes.Buffer
	if err := run([]string{"replay", "record", "-game", bin, "-out", rp, "--", "-mission", "1"}, &out, &errb); err != nil {
		t.Fatalf("record: %v %s", err, errb.String())
	}
	if !strings.Contains(out.String(), "recorded 5 frame(s)") {
		t.Fatalf("record output %q", out.String())
	}
	out.Reset()
	if err := run([]string{"replay", "info", rp}, &out, &errb); err != nil || !strings.Contains(out.String(), "5 frame(s), 10 ms") {
		t.Fatalf("info: %v %q", err, out.String())
	}
	golden := filepath.Join(dir, "golden.log")
	if err := run([]string{"replay", "run", "-game", bin, "-every", "1", "-fields", "-out", golden, rp}, &out, &errb); err != nil {
		t.Fatalf("run: %v", err)
	}
	out.Reset()
	if err := run([]string{"replay", "run", "-game", bin, "-every", "1", "-golden", golden, rp}, &out, &errb); err != nil {
		t.Fatalf("golden run: %v %s", err, out.String())
	}
	t.Setenv("FAKE_DIVERGE_AT", "3")
	out.Reset()
	err := run([]string{"replay", "run", "-game", bin, "-every", "1", "-golden", golden, rp}, &out, &errb)
	if err == nil || !strings.Contains(out.String(), "first divergent tick 3 (last equal tick 2)") || !strings.Contains(out.String(), "field unit[2]") {
		t.Fatalf("divergent run: %v %q", err, out.String())
	}
	bad := filepath.Join(dir, "bad.log")
	if err := run([]string{"replay", "run", "-game", bin, "-every", "1", "-fields", "-out", bad, rp}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	err = run([]string{"replay", "bisect", golden, bad}, &out, &errb)
	if err == nil || !strings.Contains(out.String(), "first divergent tick 3") {
		t.Fatalf("bisect logs: %v %q", err, out.String())
	}
	out.Reset()
	// Both "builds" see FAKE_DIVERGE_AT=3, so they agree frame by frame.
	if err := run([]string{"replay", "bisect", "-game-a", bin, "-game-b", bin, rp}, &out, &errb); err != nil || !strings.Contains(out.String(), "no divergence (5 / 5") {
		t.Fatalf("bisect builds: %v %q", err, out.String())
	}
}

func TestSaveDiff(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	p := filepath.Join(root, "SAVE", "Mission1-AutoSave.SAV")
	b, err := os.ReadFile(p)
	if root == "" || err != nil {
		t.Skip("retail save not available")
	}
	var out, errb bytes.Buffer
	if err := run([]string{"savediff", p, p}, &out, &errb); err != nil || !strings.Contains(out.String(), "identical") {
		t.Fatalf("same save: %v %q", err, out.String())
	}
	a, err := savecompat.ParseSAV(b, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := savecompat.ParseSAV(b, savecompat.ParseOptions{})
	c.Header.GameMode++
	raw := append([]byte(nil), c.Sections[0].Raw...)
	raw[2] ^= 0xFF
	c.Sections[0].Raw = raw
	out.Reset()
	n := diffSAV(a, c, 0, &out)
	if n < 2 || !strings.Contains(out.String(), "Header.GameMode: 9 -> 10") || !strings.Contains(out.String(), "section 1") {
		t.Fatalf("diff %d:\n%s", n, out.String())
	}
	other := filepath.Join(root, "SAVE", "joan0000.SAV")
	if _, err := os.Stat(other); err == nil {
		out.Reset()
		if err := run([]string{"savediff", "-max", "3", p, other}, &out, &errb); err == nil || !strings.Contains(out.String(), "section") {
			t.Fatalf("different saves: %v %q", err, out.String())
		}
	}
}

func TestDiffBytesRuns(t *testing.T) {
	var d []string
	diffBytes("Raw", []byte{1, 2, 3, 4, 5}, []byte{1, 9, 9, 4, 5, 6}, &d)
	if len(d) != 2 || d[0] != "Raw: length 5 vs 6" || d[1] != "Raw[0x1..0x2]: 02 03 -> 09 09" {
		t.Fatalf("diff = %q", d)
	}
}

func TestTraceDiff(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.log")
	b := filepath.Join(dir, "b.log")
	os.WriteFile(a, []byte("msg=think u=12 name=\"JOAN OF ARC\" clock=10\nmsg=order u=12 id=4 clock=20\n"), 0o644)
	os.WriteFile(b, []byte("msg=think u=12 name=\"JOAN OF ARC\" clock=11\n{\"msg\":\"order\",\"u\":12}\n"), 0o644)
	var out, errb bytes.Buffer
	err := run([]string{"tracediff", a, b}, &out, &errb)
	if err == nil || !strings.Contains(out.String(), "event 1") || !strings.Contains(out.String(), `clock: "10" -> "11"`) {
		t.Fatalf("diff: %v %q", err, out.String())
	}
	out.Reset()
	os.WriteFile(b, []byte("msg=think u=12 name=\"JOAN OF ARC\" clock=11\nmsg=order u=12 id=4 clock=21\n"), 0o644)
	if err := run([]string{"tracediff", "-ignore", "clock", a, b}, &out, &errb); err != nil {
		t.Fatalf("ignored keys: %v %q", err, out.String())
	}
	os.WriteFile(b, []byte("msg=think u=12 name=\"JOAN OF ARC\" clock=10\n"), 0o644)
	out.Reset()
	if err := run([]string{"tracediff", a, b}, &out, &errb); err == nil || !strings.Contains(out.String(), "only in "+a) {
		t.Fatalf("length: %v %q", err, out.String())
	}
}

func writePNG(t *testing.T, path string, fn func(x, y int) color.NRGBA) {
	m := image.NewNRGBA(image.Rect(0, 0, 32, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			m.Set(x, y, fn(x, y))
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, m); err != nil {
		t.Fatal(err)
	}
}

func TestImgDiff(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")
	grad := func(x, y int) color.NRGBA { return color.NRGBA{uint8(x * 8), uint8(y * 10), 100, 255} }
	writePNG(t, a, grad)
	writePNG(t, b, func(x, y int) color.NRGBA {
		if x >= 16 {
			return color.NRGBA{255, 0, 0, 255}
		}
		return grad(x, y)
	})
	var out, errb bytes.Buffer
	if err := run([]string{"imgdiff", a, a}, &out, &errb); err != nil || !strings.Contains(out.String(), "SSIM 1.0000  ΔE 0.000  ok") {
		t.Fatalf("same image: %v %q", err, out.String())
	}
	out.Reset()
	err := run([]string{"imgdiff", "-region", "left=0,0,16,24", "-region", "right=16,0,16,24", a, b}, &out, &errb)
	if err == nil || !strings.Contains(out.String(), "left") || !strings.Contains(out.String(), "right") {
		t.Fatalf("regions: %v %q", err, out.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if !strings.HasSuffix(lines[0], "ok") || !strings.HasSuffix(lines[1], "FAIL") {
		t.Fatalf("left must match, right fail: %q", out.String())
	}
	if l, aa, bb := lab(255, 255, 255); l < 99.9 || aa*aa+bb*bb > 0.01 {
		t.Fatalf("white Lab = %v %v %v", l, aa, bb)
	}
}

func TestAudioTraceCompare(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, evs []platform.AudioEvent) string {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		for _, e := range evs {
			enc.Encode(e)
		}
		p := filepath.Join(dir, name)
		os.WriteFile(p, buf.Bytes(), 0o644)
		return p
	}
	ev := []platform.AudioEvent{{T: 100, Op: "start", Kind: "sfx", Src: 0, Sound: 42, Clip: 1, Gain: 1, DistGain: 0.5},
		{T: 200, Op: "stop", Kind: "sfx", Src: 0, Sound: 42}}
	a := write("a.jsonl", ev)
	ev2 := append([]platform.AudioEvent(nil), ev...)
	ev2[0].DistGain = 0.25
	b := write("b.jsonl", ev2)
	var out, errb bytes.Buffer
	if err := run([]string{"audiotrace", a}, &out, &errb); err != nil || !strings.Contains(out.String(), "2 event(s)") {
		t.Fatalf("print: %v %q", err, out.String())
	}
	out.Reset()
	if err := run([]string{"audiotrace", a, a}, &out, &errb); err != nil {
		t.Fatalf("same: %v", err)
	}
	out.Reset()
	if err := run([]string{"audiotrace", a, b}, &out, &errb); err == nil || !strings.Contains(out.String(), "dist 0.2500") {
		t.Fatalf("diff: %v %q", err, out.String())
	}
}
