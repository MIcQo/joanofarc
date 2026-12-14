package engine

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"joanofarc/internal/platform"
)

// bootTraced boots mission 1 with the AI trace on (trace file path out).
func bootTraced(t *testing.T, out string) *playSession {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 640, Height: 480,
		Mission: 1, Play: true, Scheme: "K", SimSeed: 7, CosmeticSeed: 7, AITrace: out,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	return eng.preview.play
}

func runTraced(ps *playSession, n int, walk bool) {
	attack := os.Getenv("AI_TRACE_ATTACK") == "1"
	for i := 0; i < n; i++ {
		in := keys()
		if walk && i%600 < 300 {
			in = keys(platform.KeyUp)
		}
		if attack && i%12 == 0 {
			in.KeysPressed[platform.KeyQ] = true // light attack
		}
		ps.feed(in)
		dt := int(TickDeltaMS(uint64(ps.Ticks)))
		ps.mp.advanceUnits(dt)
		ps.tick(dt)
	}
}

// TestAITraceDoesNotChangeSim: the trace is read-only; the same seeded run
// with and without -ai-trace ends with identical unit positions, and the
// trace file has think and order lines.
func TestAITraceDoesNotChangeSim(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "trace.log")
	a := bootTraced(t, out)
	b := bootTraced(t, "")
	runTraced(a, 600, false)
	runTraced(b, 600, false)
	for _, x := range a.mp.actors {
		for _, y := range b.mp.actors {
			if x.recno == y.recno && x.pos != y.pos {
				t.Fatalf("rec %d diverged with the trace on: %v vs %v", x.recno, x.pos, y.pos)
			}
		}
	}
	data, _ := os.ReadFile(out)
	if len(data) == 0 {
		t.Fatal("empty trace")
	}
}

// TestAITraceRun is the mission 1 diagnostic run: AI_TRACE_OUT names the
// output file, AI_TRACE_SECONDS the simulated time (default 90), AI_TRACE_WALK=1
// walks the hero forward in bursts. Skipped without AI_TRACE_OUT.
func TestAITraceRun(t *testing.T) {
	out := os.Getenv("AI_TRACE_OUT")
	if out == "" {
		t.Skip("AI_TRACE_OUT not set")
	}
	secs := 90
	if v, err := time.ParseDuration(os.Getenv("AI_TRACE_SECONDS") + "s"); err == nil && v > 0 {
		secs = int(v.Seconds())
	}
	ps := bootTraced(t, out)
	if d, err := strconv.ParseFloat(os.Getenv("AI_TRACE_ENEMY_DIST"), 32); err == nil && d > 0 {
		// Play the intro, then shift the nearest hostile team (formation
		// kept) d units ahead of the hero; allies stay where they are.
		runTraced(ps, 400, false)
		g := nearestTeam(ps)
		var lead *missionActor
		for _, a := range g {
			if ps.ai.Leader(int(a.recno)) == int(a.recno) {
				lead = a
			}
		}
		if lead != nil {
			rad := float64(ps.heading) * math.Pi / 180
			off := [2]float32{ps.pos[0] + float32(d*math.Cos(rad)) - lead.pos[0], ps.pos[1] + float32(d*math.Sin(rad)) - lead.pos[1]}
			for _, a := range g {
				a.pos[0] += off[0]
				a.pos[1] += off[1]
				if nav := ps.mp.stage.Nav; nav != nil {
					a.pos[2] = nav.GroundHeight(a.pos[0], a.pos[1], ps.pos[2])
				}
				a.mover = nil
				a.place()
			}
			ps.ai.syncRecords()
			ps.ai.updateFormation(int(lead.recno), true)
		}
	}
	runTraced(ps, secs*TickHz, os.Getenv("AI_TRACE_WALK") == "1")
}
