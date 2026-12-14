// Command joa-tools provides install validation and format inspection helpers
// for the Joan of Arc Go reimplementation (docs/08-development-roadmap.md M1,
// docs/09-testing-strategy.md §7).
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"joanofarc/internal/format/dbf"
	"joanofarc/internal/format/res"
	"joanofarc/internal/format/text"
	"joanofarc/internal/format/wave"
	"joanofarc/internal/resources/vfs"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "joa-tools: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printUsage(stderr)
		return fmt.Errorf("missing subcommand")
	}

	switch args[0] {
	case "validate":
		return runValidate(args[1:], stdout)
	case "dump":
		return runDump(args[1:], stdout)
	case "play-wave":
		return runPlayWave(args[1:])
	case "render-pose":
		return runRenderPose(args[1:], stdout)
	case "movies-info":
		return runMoviesInfo(args[1:], stdout)
	case "savediff":
		return runSaveDiff(args[1:], stdout)
	case "replay":
		return runReplay(args[1:], stdout, stderr)
	case "tracediff":
		return runTraceDiff(args[1:], stdout)
	case "imgdiff":
		return runImgDiff(args[1:], stdout)
	case "audiotrace":
		return runAudioTrace(args[1:], stdout)
	case "fmafence":
		return runFMAFence(args[1:], stdout)
	case "-h", "--help", "help":
		printUsage(stdout)
		return nil
	default:
		printUsage(stderr)
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: joa-tools <command> [args]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  validate [-data DIR]                  Validate a Joan of Arc install directory (read-only)")
	fmt.Fprintln(w, "  dump <format> <file> [entry]          Inspect a data file (res|dbf|gameplay|create|kv|dialogue|wave)")
	fmt.Fprintln(w, "  play-wave <file.wav>                 Play a PCM WAV clip (macOS, CGO)")
	fmt.Fprintln(w, "  movies-info [-data DIR] [-media-cache DIR]")
	fmt.Fprintln(w, "                                        Report whether the startup movies resolve (install vs media cache)")
	fmt.Fprintln(w, "  render-pose [-data DIR] -stage S1L1 -out img.png")
	fmt.Fprintln(w, "                                        Render a static stage pose or 512x256 save preview")
	fmt.Fprintln(w, "  savediff [-max N] a.SAV b.SAV         Section- and field-aware .SAV comparison")
	fmt.Fprintln(w, "  replay record [-game BIN] -out FILE -- [game flags]")
	fmt.Fprintln(w, "                                        Record a golden replay with the game")
	fmt.Fprintln(w, "  replay run [-game BIN] [-every N] [-fields] [-golden LOG] [-out LOG] FILE")
	fmt.Fprintln(w, "                                        Replay headless; state hash every N frames")
	fmt.Fprintln(w, "  replay bisect A.log B.log | -game-a BIN -game-b BIN FILE")
	fmt.Fprintln(w, "                                        First divergent tick and differing fields")
	fmt.Fprintln(w, "  replay info FILE                      Print a replay header")
	fmt.Fprintln(w, "  tracediff [-ignore k,..] [-max N] A B Compare two event traces event by event")
	fmt.Fprintln(w, "  imgdiff [-region n=x,y,w,h].. [-ssim T] [-de T] A B")
	fmt.Fprintln(w, "                                        Per-region SSIM and mean ΔE of two images")
	fmt.Fprintln(w, "  audiotrace [-max N] A [B]             Print or compare -audio-trace timelines")
	fmt.Fprintln(w, "  fmafence [-fix] <packages>            Report (or fence) unfenced float32 multiply-adds")
}

// requiredCoreFiles are the baseline files expected in a valid install
// (doc 07 §10, S04 §3).
var requiredCoreFiles = []string{
	"Resource/STD.SET",
	"Resource/INTERFAC.SET",
	"Resource/GAMEPLAY.RES",
	"Resource/CURSOR.RES",
}

var optionalBankFiles = []string{
	"Resource/WAVE.RES",
	"Resource/animscr.res",
	"item/item.res",
	"unit/unit.res",
}

var dbfDisplayColumns = map[string]bool{
	"NAME": true, "ADJECTIVE": true, "DES": true, "DESC": true,
	"KEY_ACTION": true, "STRING": true,
}

var nonContainerRes = map[string]bool{
	"cursor.res":   true,
	"i_cursor.res": true,
	"pal_std.res":  true,
	"help.res":     true,
}

var knownMarkerFiles = []string{
	"MIXEDVP.SYS",
	"SOFTVP.SYS",
	"SOFTBONE.SYS",
	"no_save_preview_pict.sys",
	"free_world_video_memory.sys",
	"super_cheat_mode.sys",
	"output_bmp.sys",
	"fastflip.sys",
}

// ValidateReport summarizes the outcome of validating an install directory.
type ValidateReport struct {
	Root            string
	TotalFiles      int
	RES13Count      int
	RES38Count      int
	DBFTables       int
	GameplayEntries int
	Markers         []string
	Warnings        []string
	Errors          []string
}

func runValidate(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dataDir := fs.String("data", "", "path to the Joan of Arc install directory (defaults to JOA_DATA_DIR)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	root := *dataDir
	if root == "" && fs.NArg() > 0 {
		root = fs.Arg(0)
	}
	if root == "" {
		root = os.Getenv("JOA_DATA_DIR")
	}
	if root == "" {
		return fmt.Errorf("install directory not specified (pass -data DIR or set JOA_DATA_DIR)")
	}

	rep, err := validateInstall(root)
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "Install root:      %s\n", rep.Root)
	fmt.Fprintf(stdout, "Indexed files:     %d\n", rep.TotalFiles)
	fmt.Fprintf(stdout, "RES containers:    %d RES13, %d RES38\n", rep.RES13Count, rep.RES38Count)
	fmt.Fprintf(stdout, "DBF tables OK:     %d\n", rep.DBFTables)
	fmt.Fprintf(stdout, "GAMEPLAY entries:  %d\n", rep.GameplayEntries)
	if len(rep.Markers) > 0 {
		fmt.Fprintf(stdout, "Detected *.SYS:    %s\n", strings.Join(rep.Markers, ", "))
	}
	for _, w := range rep.Warnings {
		fmt.Fprintf(stdout, "WARNING: %s\n", w)
	}
	for _, e := range rep.Errors {
		fmt.Fprintf(stdout, "ERROR: %s\n", e)
	}

	if len(rep.Errors) > 0 {
		return fmt.Errorf("validation failed with %d error(s)", len(rep.Errors))
	}
	fmt.Fprintln(stdout, "Validation OK.")
	return nil
}

func validateInstall(root string) (*ValidateReport, error) {
	v, err := vfs.OpenDir(root)
	if err != nil {
		return nil, err
	}

	rep := &ValidateReport{
		Root:       v.Root(),
		TotalFiles: len(v.Files()),
	}

	// 1. Check required files.
	for _, req := range requiredCoreFiles {
		if !v.Exists(req) {
			rep.Errors = append(rep.Errors, fmt.Sprintf("missing required file %q", req))
		}
	}
	for _, opt := range optionalBankFiles {
		if !v.Exists(opt) {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("optional/bank file %q not found", opt))
		}
	}

	// 2. Detect *.SYS marker files.
	for _, m := range knownMarkerFiles {
		if v.Exists(m) {
			rep.Markers = append(rep.Markers, m)
		}
	}

	// 3. Validate all .res and .set containers.
	for _, entry := range v.Glob(".res", ".set") {
		b, err := v.ReadFile(entry.RelPath)
		if err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("read %s: %v", entry.RelPath, err))
			continue
		}
		if len(b) == 0 {
			continue // anim_am2.res / ANIM_AM3.RES ship empty (doc 04 §2.3)
		}
		base := strings.ToLower(path.Base(entry.RelPath))
		c, err := res.Detect(b)
		if err != nil {
			if !nonContainerRes[base] && !strings.HasSuffix(base, "ex.res") {
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s: not a valid RES container: %v", entry.RelPath, err))
			}
			continue
		}
		switch c.Kind {
		case res.RES13:
			rep.RES13Count++
		case res.RES38:
			rep.RES38Count++
			for _, ce := range c.Entries {
				pl, err := c.Payload(ce)
				if err != nil {
					rep.Errors = append(rep.Errors, fmt.Sprintf("%s/%s: %v", entry.RelPath, ce.Name, err))
					continue
				}
				if len(pl) >= 4 && !(bytes.HasPrefix(pl, []byte("RIFF")) || pl[0] >= 0x20) {
					rep.Errors = append(rep.Errors, fmt.Sprintf("%s/%s: unexpected payload prefix % x", entry.RelPath, ce.Name, pl[:4]))
				}
			}
		}
	}

	// 4. Validate all DBF tables in STD.SET, INTERFAC.SET, and CURSOR.RES.
	for _, setPath := range []string{"Resource/STD.SET", "Resource/INTERFAC.SET"} {
		if !v.Exists(setPath) {
			continue
		}
		b, err := v.ReadFile(setPath)
		if err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("read %s: %v", setPath, err))
			continue
		}
		c, err := res.Parse(b, res.RES13)
		if err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s: %v", setPath, err))
			continue
		}
		for _, ce := range c.Entries {
			pl, err := c.Payload(ce)
			if err != nil {
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s/%s: %v", setPath, ce.Name, err))
				continue
			}
			validateDBF(rep, setPath+"/"+ce.Name, pl)
		}
	}
	if v.Exists("Resource/CURSOR.RES") {
		if b, err := v.ReadFile("Resource/CURSOR.RES"); err == nil {
			validateDBF(rep, "Resource/CURSOR.RES", b)
		} else {
			rep.Errors = append(rep.Errors, fmt.Sprintf("read Resource/CURSOR.RES: %v", err))
		}
	}

	// 5. Validate GAMEPLAY.RES sections.
	if v.Exists("Resource/GAMEPLAY.RES") {
		b, err := v.ReadFile("Resource/GAMEPLAY.RES")
		if err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("read Resource/GAMEPLAY.RES: %v", err))
		} else if c, err := res.Parse(b, res.RES13); err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("Resource/GAMEPLAY.RES: %v", err))
		} else {
			for _, ce := range c.Entries {
				pl, err := c.Payload(ce)
				if err != nil {
					rep.Errors = append(rep.Errors, fmt.Sprintf("Resource/GAMEPLAY.RES/%s: %v", ce.Name, err))
					continue
				}
				gd, err := text.ParseGameplay(pl)
				if err != nil {
					rep.Errors = append(rep.Errors, fmt.Sprintf("Resource/GAMEPLAY.RES/%s: %v", ce.Name, err))
					continue
				}
				rep.GameplayEntries += len(gd.Entries)
			}
		}
	}

	return rep, nil
}

func validateDBF(rep *ValidateReport, label string, payload []byte) {
	tb, err := dbf.Parse(payload)
	if err != nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf("%s: %v", label, err))
		return
	}
	if tb.Version != 3 {
		rep.Errors = append(rep.Errors, fmt.Sprintf("%s: unexpected dBase version %d", label, tb.Version))
		return
	}
	if tl := tb.Tail(payload); tl != 0 && !(tl == 1 && payload[len(payload)-1] == 0x1A) {
		rep.Errors = append(rep.Errors, fmt.Sprintf("%s: %d unexpected trailing bytes", label, tl))
		return
	}
	for col, f := range tb.Fields {
		if dbfDisplayColumns[f.Name] {
			continue
		}
		for _, row := range tb.Rows {
			v := row[col]
			for j := 0; j < len(v); j++ {
				if v[j] >= 0x80 {
					rep.Errors = append(rep.Errors, fmt.Sprintf("%s.%s: non-ASCII byte 0x%02X in identifier column (%q)", label, f.Name, v[j], v))
					return
				}
			}
		}
	}
	rep.DBFTables++
}

func runDump(args []string, stdout io.Writer) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: joa-tools dump <res|dbf|gameplay|create|kv|dialogue|wave> <file> [entry]")
	}
	kind := strings.ToLower(args[0])
	filePath := args[1]
	b, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	// Optional third argument extracts a named entry from a RES container first.
	if len(args) >= 3 && kind != "res" {
		c, err := res.Detect(b)
		if err != nil {
			return fmt.Errorf("open container %s: %w", filePath, err)
		}
		pl, ok, err := c.EntryFold(args[2])
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("entry %q not found in %s", args[2], filePath)
		}
		b = pl
	}

	switch kind {
	case "wave":
		pcm, err := wave.Parse(b)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "PCM WAVE: %d Hz, %d channels, %d bits, %d frames\n",
			pcm.SampleRate, pcm.Channels, pcm.BitsPerSample, pcm.Frames())
		return nil

	case "res":
		c, err := res.Detect(b)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s: %d entries\n", c.Kind, len(c.Entries))
		for i, e := range c.Entries {
			fmt.Fprintf(stdout, "%4d  %-34s  [%d..%d)  %d bytes\n", i, e.Name, e.Start, e.End, e.Size())
		}
		return nil

	case "dbf":
		tb, err := dbf.Parse(b)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "dBase v%d (%04d-%02d-%02d) fields=%d rows=%d\n",
			tb.Version, tb.Year, tb.Month, tb.Day, len(tb.Fields), len(tb.Rows))
		headers := make([]string, len(tb.Fields))
		for i, f := range tb.Fields {
			headers[i] = fmt.Sprintf("%s(%c%d)", f.Name, f.Type, f.Len)
		}
		fmt.Fprintln(stdout, strings.Join(headers, "\t"))
		for i, row := range tb.Rows {
			prefix := " "
			if tb.Deleted[i] {
				prefix = "*"
			}
			fmt.Fprintf(stdout, "%s%s\n", prefix, strings.Join(row, "\t"))
		}
		return nil

	case "gameplay":
		gd, err := text.ParseGameplay(b)
		if err != nil {
			return err
		}
		for _, e := range gd.Entries {
			fmt.Fprintf(stdout, "{%s} [%s] = %s\n", e.Section, e.Key, e.Value)
		}
		return nil

	case "create":
		blocks, err := text.ParseCreateBlocks(b)
		if err != nil {
			return err
		}
		for _, blk := range blocks {
			fmt.Fprintf(stdout, "%s (%d items, %d children)\n", blk.Kind, len(blk.Items), len(blk.Children))
			for _, it := range blk.Items {
				if it.Marker {
					fmt.Fprintf(stdout, "  %s;\n", it.Key)
				} else {
					fmt.Fprintf(stdout, "  %s: %s;\n", it.Key, it.Value)
				}
			}
		}
		return nil

	case "kv":
		doc, err := text.ParseKeyValue(b)
		if err != nil {
			return err
		}
		if doc.Version != "" {
			fmt.Fprintf(stdout, "VERSION %s\n", doc.Version)
		}
		for _, p := range doc.Pairs {
			fmt.Fprintf(stdout, "%s : %s\n", p.Key, p.Value)
		}
		return nil

	case "dialogue":
		entries, err := text.ParseDialogue(b)
		if err != nil {
			return err
		}
		for _, e := range entries {
			fmt.Fprintf(stdout, "[%s] %q\n", e.ID, e.Text)
		}
		return nil

	default:
		return fmt.Errorf("unsupported dump format %q", kind)
	}
}
