package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"

	"joanofarc/internal/platform"
)

// runAudioTrace is `joa-tools audiotrace A [B]` (docs/09 §3.4: audio event
// timelines compared exactly). A is a -audio-trace file of the game; with
// one file the timeline is printed, with two the events are compared one by
// one (time, start/stop, source type and index, sound row, clip, gain,
// distance gain, position, loop) and the first difference fails the run.
func runAudioTrace(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("audiotrace", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	maxDiffs := fs.Int("max", 10, "differing events printed (0 = all)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() < 1 || fs.NArg() > 2 {
		return fmt.Errorf("usage: joa-tools audiotrace [-max N] A.jsonl [B.jsonl]")
	}
	var ev [2][]platform.AudioEvent
	for i := 0; i < fs.NArg(); i++ {
		f, err := os.Open(fs.Arg(i))
		if err != nil {
			return err
		}
		ev[i], err = platform.ReadAudioTrace(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", fs.Arg(i), err)
		}
	}
	if fs.NArg() == 1 {
		for _, e := range ev[0] {
			fmt.Fprintln(stdout, formatAudioEvent(e))
		}
		fmt.Fprintf(stdout, "%d event(s)\n", len(ev[0]))
		return nil
	}
	n := 0
	for i := 0; i < max(len(ev[0]), len(ev[1])); i++ {
		if i >= len(ev[0]) || i >= len(ev[1]) {
			n++
			fmt.Fprintf(stdout, "event %d: only in one trace (%d vs %d events)\n", i+1, len(ev[0]), len(ev[1]))
			break
		}
		if reflect.DeepEqual(ev[0][i], ev[1][i]) {
			continue
		}
		n++
		if *maxDiffs == 0 || n <= *maxDiffs {
			fmt.Fprintf(stdout, "event %d:\n  - %s\n  + %s\n", i+1, formatAudioEvent(ev[0][i]), formatAudioEvent(ev[1][i]))
		}
	}
	if n > 0 {
		return fmt.Errorf("%d differing audio event(s)", n)
	}
	fmt.Fprintf(stdout, "audio timelines match (%d events)\n", len(ev[0]))
	return nil
}

func formatAudioEvent(e platform.AudioEvent) string {
	if e.Op == "stop" {
		return fmt.Sprintf("%8d ms stop  %-5s src %2d sound %d", e.T, e.Kind, e.Src, e.Sound)
	}
	return fmt.Sprintf("%8d ms start %-5s src %2d sound %d clip %d gain %.4f dist %.4f pos (%.1f,%.1f,%.1f) loop %t",
		e.T, e.Kind, e.Src, e.Sound, e.Clip, e.Gain, e.DistGain, e.Pos[0], e.Pos[1], e.Pos[2], e.Loop)
}
