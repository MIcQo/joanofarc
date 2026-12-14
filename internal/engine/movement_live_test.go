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
	"joanofarc/internal/world"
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

// TestLiveGateStopsHero: a closed gate blocks the walk polygon under it
// (0x48D4B0 -> 0x6AF710) and the hero's drive step never enters it
// (driveFixups in locomote); without the gate the same walk crosses it.
func TestLiveGateStopsHero(t *testing.T) {
	t.Parallel()
	walk := func(gate bool) (entered bool, blocked bool) {
		ps := walkStage(t)
		ps.feed(keys(platform.KeyUp))
		ps.tick(33)
		nav := ps.mp.stage.Nav
		own := nav.GlobalPolygon(ps.pos[0], ps.pos[1], ps.pos[2])
		if own == nil {
			t.Fatal("hero off the walk mesh")
		}
		// The first camera-relative direction (camera heading 0) with
		// another polygon within reach, and a point 3 units into it.
		var target *world.NavPoly
		var at [3]float32
		var h float64
		var fx, fy float32
		key := platform.KeyUp
		dirs := []struct {
			deg float32
			key platform.Key
		}{{0, platform.KeyUp}, {180, platform.KeyDown}, {90, platform.KeyLeft}, {270, platform.KeyRight}}
		for _, dir := range dirs {
			deg := dir.deg
			h = float64(deg) * math.Pi / 180
			fx, fy = float32(math.Cos(h)), float32(math.Sin(h))
			for d := float32(10); d < 400 && target == nil; d += 2 {
				at = [3]float32{ps.pos[0] + d*fx, ps.pos[1] + d*fy, ps.pos[2]}
				if q := nav.GlobalPolygon(at[0], at[1], at[2]+200); q != nil && q != own {
					target = q
					at = [3]float32{at[0] + 3*fx, at[1] + 3*fy, at[2]}
				}
			}
			if target != nil {
				key = dir.key
				break
			}
		}
		if target == nil {
			t.Fatal("no other polygon ahead of the hero")
		}
		// A polygon a unit body stands on cannot be blocked (0x6AF710): the
		// units on it step behind the hero, and the frame end relocates
		// their bodies.
		n := 0
		for _, rec := range ps.cb.order {
			if u := ps.cb.units[rec]; u != nil && !u.hero && u.act != nil && ps.cb.bodyPolygon(u, nav) == target {
				n++
				back := 60 + 40*float32(n)
				u.act.pos = [3]float32{ps.pos[0] - back*fx, ps.pos[1] - back*fy, ps.pos[2]}
			}
		}
		ps.feed(keys())
		ps.tick(33)
		if ps.cb.navOccupied(target, 0) || ps.cb.navOccupied(target, 1) {
			t.Fatal("fixture: the polygon ahead is still occupied")
		}
		if gate {
			o := ps.mp.stage.Origin
			p := &structure.Proto{Class: structure.ClassGate, HP: 1500, Width: 10, Height: 240,
				Levels: []resources.ObjectLevel{{Margin: 0, Kind: 1}}}
			g := structure.New(9999, p, [3]float32{at[0] + o[0], at[1] + o[1], at[2]}, float32(h), 0)
			ps.cb.structs.Add(g)
			ps.cb.structs.SyncNav() // show path of the new item
			blocked = target.State == world.PolyBlocked && g.Blockers
		}
		for i := 0; i < 120; i++ {
			ps.feed(keys(key))
			ps.tick(33)
			if nav.GroundProbe(ps.pos[0]+ps.mp.stage.Origin[0], ps.pos[1]+ps.mp.stage.Origin[1], ps.pos[2]+200) == target {
				entered = true
			}
		}
		return entered, blocked
	}
	if entered, _ := walk(false); !entered {
		t.Fatal("control walk never reached the polygon ahead")
	}
	entered, blocked := walk(true)
	if !blocked {
		t.Fatal("closed gate did not block its walk polygon")
	}
	if entered {
		t.Fatal("hero walked onto the closed gate's polygon")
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
