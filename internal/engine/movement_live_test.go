package engine

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// TestLiveMovementHooksWired: in a booted play session the mission mover loop
// runs the AI path rules (blocking move, detour counters) and the AI movers
// carry the blocking Move callback and the turn stall.
func TestLiveMovementHooksWired(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	if ps.mp.paths == nil || ps.ai.paths == nil {
		t.Fatal("path hooks not attached")
	}
	tuned, moving := 0, 0
	for i := 0; i < 600; i++ {
		runTicks(ps, 1)
		for _, a := range ps.mp.actors {
			if a.mover == nil {
				continue
			}
			moving++
			if a.mover.Move != nil && a.mover.StallWhileTurning {
				tuned++
			}
		}
	}
	if moving == 0 {
		t.Skip("no AI unit walked in 20 s")
	}
	if tuned != moving {
		t.Fatalf("%d of %d mover steps without the AI path rules", moving-tuned, moving)
	}
	if len(ps.ai.paths.units) == 0 {
		t.Fatal("no detour state was kept")
	}
}

// TestLiveAutoTargetSnap: a light attack started with a hostile 100 units
// behind the hero's left shoulder (inside the front half) snaps the hero to
// face it through the per-tick hook.
func TestLiveAutoTargetSnap(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	if ps.auto.enabled != nil && !ps.auto.enabled() {
		t.Skip("CONFIG.DAT has melee auto-target off")
	}
	enemyNearHero(t, ps, 100) // 100 units west: heading 180
	ps.heading = 200
	if ps.anims["LIGHT"] == nil {
		t.Skip("hero has no light attack")
	}
	ps.heroPress('A')
	runTicks(ps, 1)
	if ps.auto.Snaps != 1 || math.Abs(float64(ps.heading)-180) > 0.5 {
		t.Fatalf("snaps %d heading %v", ps.auto.Snaps, ps.heading)
	}
}

// TestLiveHoldShare: the blocked-path waits stay a small share of the AI
// mover steps in missions 1 and 2 (the contact rule must not stall
// formations).
func TestLiveHoldShare(t *testing.T) {
	t.Parallel()
	for _, m := range []int{1, 2} {
		_, ps := bootPlay(t, m, false)
		runTicks(ps, 900)
		p := ps.ai.paths
		t.Logf("mission %d: %d steps, %d holds", m, p.Steps, p.Holds)
		if p.Steps > 0 && p.Holds*4 > p.Steps {
			t.Fatalf("mission %d: %d holds for %d steps", m, p.Holds, p.Steps)
		}
	}
}

// TestLiveRideHero: a hero linked to a horse (+0x1E2) rides through the
// play loop: forward moves her and the horse keeps her position.
func TestLiveRideHero(t *testing.T) {
	t.Parallel()
	ps := walkStage(t)
	if len(ps.mp.actors) == 0 {
		t.Skip("no actors")
	}
	horse := ps.mp.actors[len(ps.mp.actors)-1]
	r, _ := ps.mp.ents.Units.Get(ps.recno)
	binary.LittleEndian.PutUint16(r.Raw[unitOffMount:], uint16(horse.recno))
	start := ps.pos
	for i := 0; i < 60; i++ {
		ps.feed(keys(platform.KeyUp))
		ps.tick(33)
	}
	if ps.ride.vel == ([3]float32{}) {
		t.Fatal("the horse servo did not run")
	}
	if horse.pos != ps.pos {
		t.Fatalf("horse %v rider %v", horse.pos, ps.pos)
	}
	// Walk 2.0 s at 33 ms: about 1 s of walk at 4.53 m/s, then gallop.
	if d := math.Hypot(float64(ps.pos[0]-start[0]), float64(ps.pos[1]-start[1])); d < 250 {
		t.Fatalf("rode %.0f units in 2 s", d)
	}
}

// walkStage boots mission 1 without its script (no opening cut scene), as
// TestPlayWalkTheStage does.
func walkStage(t *testing.T) *playSession {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 640, Height: 480,
		Mission: 1, Play: true, NoMissionScript: true, Actor: "JOAN_OF_ARC", Scheme: "K", NoAI: true,
		Pose: "8200,4950,0,0,25,0,500", SimSeed: 7, CosmeticSeed: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	return eng.preview.play
}

// TestLiveGateStopsHero: a closed gate across the hero's path stops her
// drive step (driveFixups in locomote).
func TestLiveGateStopsHero(t *testing.T) {
	t.Parallel()
	ps := walkStage(t)
	ps.feed(keys(platform.KeyUp))
	ps.tick(33)
	h := float64(ps.heading) * math.Pi / 180
	fx, fy := float32(math.Cos(h)), float32(math.Sin(h))
	o := ps.mp.stage.Origin
	p := &structure.Proto{Class: structure.ClassGate, HP: 1500, Width: 10, Height: 240,
		Levels: []resources.ObjectLevel{{Margin: 0, Kind: 1}}}
	g := structure.New(9999, p, [3]float32{ps.pos[0] + 40*fx + o[0], ps.pos[1] + 40*fy + o[1], ps.pos[2]}, float32(h), 0)
	ps.cb.structs.Add(g)
	start := ps.pos
	for i := 0; i < 30; i++ {
		ps.feed(keys(platform.KeyUp))
		ps.tick(33)
	}
	along := (ps.pos[0]-start[0])*fx + (ps.pos[1]-start[1])*fy
	if along > 40-5-radiusOf(ps.hero.unit)+1 {
		t.Fatalf("hero crossed the closed gate: %.1f units along", along)
	}
}

// TestLiveFollowRiders: an AI unit linked to a horse actor drags it along
// (ai tick -> followRiders).
func TestLiveFollowRiders(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	if len(ps.mp.actors) < 2 {
		t.Skip("too few actors")
	}
	rider, horse := ps.mp.actors[0], ps.mp.actors[1]
	r, _ := ps.mp.ents.Units.Get(rider.recno)
	binary.LittleEndian.PutUint16(r.Raw[unitOffMount:], uint16(horse.recno))
	runTicks(ps, 3)
	if horse.pos != rider.pos || horse.heading != rider.heading {
		t.Fatalf("horse %v/%v rider %v/%v", horse.pos, horse.heading, rider.pos, rider.heading)
	}
}
