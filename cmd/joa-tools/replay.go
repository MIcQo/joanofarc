package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"joanofarc/internal/format/replay"
)

// `joa-tools replay record|run|bisect|info` (docs/09 §3.3, §7). The engine
// side lives in the game executable (-replay-record, -replay-run): the tools
// may not import the engine (tests/arch), so record and run start the game
// binary, found by -game, $JOA_GAME, a "game" next to joa-tools, or PATH.
func runReplay(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: joa-tools replay record|run|bisect|info ...")
	}
	switch args[0] {
	case "record":
		return replayRecord(args[1:], stdout, stderr)
	case "run":
		return replayRunCmd(args[1:], stdout, stderr)
	case "bisect":
		return replayBisect(args[1:], stdout, stderr)
	case "info":
		return replayInfo(args[1:], stdout)
	}
	return fmt.Errorf("unknown replay command %q", args[0])
}

// gameBinary resolves the game executable.
func gameBinary(flagVal string) (string, error) {
	if flagVal != "" {
		return flagVal, nil
	}
	if v := os.Getenv("JOA_GAME"); v != "" {
		return v, nil
	}
	if self, err := os.Executable(); err == nil {
		for _, n := range []string{"game", "game.exe"} {
			p := filepath.Join(filepath.Dir(self), n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	if p, err := exec.LookPath("game"); err == nil {
		return p, nil
	}
	return "", errors.New("game executable not found (pass -game, set JOA_GAME or build cmd/game next to joa-tools)")
}

func runGame(bin string, args []string, stdout, stderr io.Writer) error {
	cmd := exec.Command(bin, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(bin), err)
	}
	return nil
}

// replayRecord is `replay record [-game BIN] -out FILE -- [game flags...]`: the
// game runs with the given flags (after "--", e.g. -- -mission 1 -play -sim-seed 7) and
// records every frame into FILE.
func replayRecord(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("replay record", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	game := fs.String("game", "", "game executable")
	out := fs.String("out", "", "replay file to write")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return fmt.Errorf("usage: joa-tools replay record [-game BIN] -out FILE -- [game flags...]")
	}
	bin, err := gameBinary(*game)
	if err != nil {
		return err
	}
	if err := runGame(bin, append([]string{"-replay-record", *out}, fs.Args()...), stdout, stderr); err != nil {
		return err
	}
	f, err := readReplay(*out)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "recorded %d frame(s) to %s\n", len(f.Frames), *out)
	return nil
}

// runLog runs the replay in the game and returns its hash log.
func runLog(bin, file, data string, every int, fields, force bool, stderr io.Writer) ([]replay.Checkpoint, error) {
	tmp, err := os.CreateTemp("", "joa-replay-*.log")
	if err != nil {
		return nil, err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	args := []string{"-replay-run", file, "-replay-every", fmt.Sprint(every), "-replay-out", tmp.Name()}
	if fields {
		args = append(args, "-replay-fields")
	}
	if force {
		args = append(args, "-replay-force")
	}
	if data != "" {
		args = append(args, "-data", data)
	}
	if err := runGame(bin, args, io.Discard, stderr); err != nil {
		return nil, err
	}
	return readLog(tmp.Name())
}

// replayRunCmd is `replay run [-game BIN] [-data DIR] [-every N] [-fields]
// [-golden LOG] [-out LOG] FILE`: the hash log goes to -out (or stdout);
// with -golden the run fails on the first divergent hash and prints the
// differing fields.
func replayRunCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("replay run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	game := fs.String("game", "", "game executable")
	data := fs.String("data", "", "install directory (default JOA_DATA_DIR)")
	every := fs.Int("every", 30, "state hash every N frames")
	fields := fs.Bool("fields", false, "per-component hashes")
	golden := fs.String("golden", "", "golden hash log to compare against")
	out := fs.String("out", "", "hash log output (default stdout)")
	force := fs.Bool("force", false, "run even when the install fingerprint differs")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: joa-tools replay run [-game BIN] [-data DIR] [-every N] [-fields] [-golden LOG] [-out LOG] FILE")
	}
	bin, err := gameBinary(*game)
	if err != nil {
		return err
	}
	cps, err := runLog(bin, fs.Arg(0), *data, *every, *fields || *golden != "", *force, stderr)
	if err != nil {
		return err
	}
	if *out != "" {
		if err := writeLog(*out, cps); err != nil {
			return err
		}
	} else if *golden == "" {
		return replay.WriteLog(stdout, cps)
	}
	if *golden == "" {
		return nil
	}
	want, err := readLog(*golden)
	if err != nil {
		return err
	}
	if d := replay.Bisect(want, cps); d != nil {
		printDivergence(stdout, d)
		return fmt.Errorf("replay diverges from %s at tick %d", *golden, d.Tick)
	}
	fmt.Fprintf(stdout, "%d checkpoint(s) match %s\n", len(cps), *golden)
	return nil
}

// replayBisect is `replay bisect A.log B.log` (first divergent tick of two
// hash logs) or `replay bisect -game-a BIN -game-b BIN [-data DIR] FILE`,
// which runs the replay in both builds with a hash every frame and
// per-component hashes, then bisects the two logs.
func replayBisect(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("replay bisect", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	gameA := fs.String("game-a", "", "first game executable")
	gameB := fs.String("game-b", "", "second game executable")
	data := fs.String("data", "", "install directory (default JOA_DATA_DIR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var a, b []replay.Checkpoint
	var err error
	switch {
	case fs.NArg() == 2 && *gameA == "" && *gameB == "":
		if a, err = readLog(fs.Arg(0)); err != nil {
			return err
		}
		if b, err = readLog(fs.Arg(1)); err != nil {
			return err
		}
	case fs.NArg() == 1 && *gameA != "" && *gameB != "":
		if a, err = runLog(*gameA, fs.Arg(0), *data, 1, true, false, stderr); err != nil {
			return err
		}
		if b, err = runLog(*gameB, fs.Arg(0), *data, 1, true, false, stderr); err != nil {
			return err
		}
	default:
		return fmt.Errorf("usage: joa-tools replay bisect A.log B.log | -game-a BIN -game-b BIN [-data DIR] FILE")
	}
	d := replay.Bisect(a, b)
	if d == nil {
		fmt.Fprintf(stdout, "no divergence (%d / %d checkpoints)\n", len(a), len(b))
		return nil
	}
	printDivergence(stdout, d)
	return fmt.Errorf("first divergence at tick %d", d.Tick)
}

func printDivergence(w io.Writer, d *replay.Divergence) {
	if d.Missing {
		fmt.Fprintf(w, "tick %d: present in one log only (last equal tick %d)\n", d.Tick, d.LastEqual)
		return
	}
	fmt.Fprintf(w, "first divergent tick %d (last equal tick %d): %s vs %s\n", d.Tick, d.LastEqual, d.A.Hash, d.B.Hash)
	for _, f := range d.Fields {
		fmt.Fprintf(w, "  field %s: %s vs %s\n", f, d.A.Fields[f], d.B.Fields[f])
	}
}

// replayInfo prints a replay header and its length.
func replayInfo(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: joa-tools replay info FILE")
	}
	f, err := readReplay(args[0])
	if err != nil {
		return err
	}
	h := f.Header
	var ns int64
	for _, fr := range f.Frames {
		ns += fr.DTNanos
	}
	fmt.Fprintf(stdout, "version %d, sim seed %d, cosmetic seed %d\n", h.Version, h.SimSeed, h.CosmeticSeed)
	fmt.Fprintf(stdout, "boot %+v\n", h.Boot)
	fmt.Fprintf(stdout, "rules %s\n", h.Rules)
	for _, fh := range h.Fingerprint {
		v := fh.SHA256
		if fh.Missing {
			v = "missing"
		}
		fmt.Fprintf(stdout, "  %s %s\n", fh.Path, v)
	}
	fmt.Fprintf(stdout, "%d frame(s), %d ms\n", len(f.Frames), ns/1e6)
	return nil
}

func readReplay(path string) (*replay.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return replay.Read(f)
}

func readLog(path string) ([]replay.Checkpoint, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return replay.ReadLog(f)
}

func writeLog(path string, cps []replay.Checkpoint) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := replay.WriteLog(f, cps); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
