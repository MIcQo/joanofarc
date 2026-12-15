package engine

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

func bootPlay(t *testing.T, mission int, noAI bool) (*Engine, *playSession) {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 640, Height: 480,
		Mission: mission, Play: true, Scheme: "K", NoAI: noAI, SimSeed: 7, CosmeticSeed: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	return eng, eng.preview.play
}

func runTicks(ps *playSession, n int) {
	for i := 0; i < n; i++ {
		dt := int(TickDeltaMS(uint64(ps.Ticks)))
		ps.feed(keys())
		ps.mp.advanceUnits(dt) // as the interactive OnUpdate does
		ps.tick(dt)
	}
}

// aiEngaged is the "engaged" criterion of i44 section 6: the unit has a
// target, is in ATTACK mode, runs APPROACH_ENEMY / COMBO_ATTACK / TURN, or
// is gone or dead (it fought and died).
func aiEngaged(ps *playSession, rec int) bool {
	en := ps.ai.ents[rec]
	if en == nil || en.dead || en.target != 0 || en.mode == ai.ModeAttack {
		return true
	}
	if en.cur != nil {
		switch en.cur.ID {
		case ai.OrderApproachEnemy, ai.OrderComboAttack, ai.OrderTurn:
			return true
		}
	}
	return false
}

// runTicksEngaged runs n ticks like runTicks and reports which of the
// actors were engaged at any tick (aiEngaged).
func runTicksEngaged(ps *playSession, group []*missionActor, n int) map[int]bool {
	seen := map[int]bool{}
	for i := 0; i < n; i++ {
		runTicks(ps, 1)
		for _, a := range group {
			if aiEngaged(ps, int(a.recno)) {
				seen[int(a.recno)] = true
			}
		}
	}
	return seen
}

// aiDigest fingerprints the population (positions, headings, modes).
func aiDigest(ps *playSession) string {
	h := uint64(14695981039346656037)
	for _, a := range ps.mp.actors {
		for _, v := range []float32{a.pos[0], a.pos[1], a.heading} {
			h = (h ^ uint64(int64(v*8))) * 1099511628211
		}
	}
	return fmt.Sprintf("%016x", h)
}

func TestPlayAIRuns(t *testing.T) {
	t.Parallel()
	for _, m := range []int{1, 2} {
		_, ps := bootPlay(t, m, false)
		if ps.ai == nil || len(ps.ai.order) == 0 {
			t.Fatalf("mission %d: AI not wired (%v)", m, ps.ai)
		}
		before := aiDigest(ps)
		runTicks(ps, 900)
		t.Logf("mission %d: %s", m, ps.ai.Describe())
		if ps.ai.Thinks == 0 {
			t.Fatalf("mission %d: no unit thought in 30 s", m)
		}
		// Think cadence: no unit thinks more often than its interval (the
		// staggered first think plus interval + 1 tick).
		if ps.ai.Thinks > len(ps.ai.order)*(30000/250+1) {
			t.Fatalf("mission %d: %d thinks exceed the cadence bound", m, ps.ai.Thinks)
		}
		_ = before
	}
}

// TestPlayAIDeterministic: same boot, same ticks, same population.
func TestPlayAIDeterministic(t *testing.T) {
	t.Parallel()
	var d [2]string
	var th [2]int
	for i := range d {
		_, ps := bootPlay(t, 1, false)
		runTicks(ps, 600)
		d[i], th[i] = aiDigest(ps), ps.ai.Thinks
	}
	if d[0] != d[1] || th[0] != th[1] {
		t.Fatalf("non-deterministic: %v %v", d, th)
	}
}

func TestPlayNoAI(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	if ps.ai != nil {
		t.Fatal("NoAI must disable the AI")
	}
	before := aiDigest(ps)
	runTicks(ps, 300)
	if aiDigest(ps) != before {
		t.Fatal("units moved without AI or orders")
	}
}

// enemyNearHero moves the first hostile (non-French) actor to dist units east
// of the hero and returns it.
func enemyNearHero(t *testing.T, ps *playSession, dist float32) *missionActor {
	t.Helper()
	for _, a := range ps.mp.actors {
		en := ps.ai.ents[int(a.recno)]
		if a.nation == 1 && ps.ai.Leader(int(a.recno)) == 0 && en.hasRow && en.aiID >= 1 && en.aiID <= 5 && clipFor(a, animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: "A"}) != nil {
			ps.ai.EndTask(int(a.recno))                                // spawn task IDLE(7) has no native engage code; the script wakes it
			a.pos = [3]float32{ps.pos[0] - dist, ps.pos[1], ps.pos[2]} // away from the allied Jean de Metz east of the hero
			a.mover = nil
			a.place()
			return a
		}
	}
	t.Skip("no hostile AI unit in this mission")
	return nil
}

// TestPlayAIEngagesHero: a hostile soldier placed near the hero sees her
// (Search E), approaches through the mover and attacks with an ATTACK clip.
func TestPlayAIEngagesHero(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	a := enemyNearHero(t, ps, 120)
	en := ps.ai.ents[int(a.recno)]
	start := a.pos
	runTicks(ps, 600)
	t.Logf("%s class %d ai %d: target %d mode %d executed %v effects %d", en.typeName, en.class, en.aiID, en.target, en.mode, ps.ai.Executed, len(en.Effects))
	if ps.ai.Executed[ai.OrderComboAttack] == 0 {
		t.Fatalf("no attack executed (%v), moved %v -> %v", ps.ai.Executed, start, a.pos)
	}
}

// TestAIOrderExecution drives the executors directly: an ApproachEnemy order
// walks the actor toward its target; a ComboAttack plays the ATTACK clip and
// records the clip's AM2 effects.
func TestAIOrderExecution(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	a := enemyNearHero(t, ps, 600)
	en := ps.ai.ents[int(a.recno)]
	en.hasRow = false // drive the queue by hand
	rt := ps.ai
	ai.Issue(rt, int(a.recno), ai.OrderApproachEnemy, 1, false, rt.hero, 100, 100, 0, 30000)
	d0 := rt.Dist(int(a.recno), rt.hero)
	for i := 0; i < 60; i++ {
		ps.mp.advanceUnits(33)
		rt.tick(33)
	}
	if d1 := rt.Dist(int(a.recno), rt.hero); d1 >= d0-50 {
		t.Fatalf("approach did not close the distance: %.0f -> %.0f", d0, d1)
	}
	// Teleport into the ring p1 < d <= p1+p2 (100..200) around her: 0x4BD420
	// ends the order there (the old port stopped at d <= p1 instead).
	a.pos = [3]float32{ps.pos[0] + 150, ps.pos[1], ps.pos[2]}
	a.mover = nil
	for i := 0; i < 5; i++ {
		ps.mp.advanceUnits(33)
		rt.tick(33)
	}
	// Other units of the script-driven population (the hero's companions) may
	// complete approaches of their own, so only this actor's queue is exact.
	if rt.Executed[ai.OrderApproachEnemy] < 1 || en.queue.Len() != 0 {
		t.Fatalf("approach not completed: %v len %d", rt.Executed, en.queue.Len())
	}
	if rt.ComboID(ai.ComboAA) == 0 {
		t.Fatal("combo id")
	}
	ai.Issue(rt, int(a.recno), ai.OrderComboAttack, 2, false, rt.ComboID(ai.ComboA), 0, 0, 0, 1500)
	rt.tick(33)
	if !en.attacking || en.action != aiActionAttack {
		t.Fatal("combo order did not start an attack")
	}
	for i := 0; i < 90 && en.attacking; i++ {
		ps.mp.advanceUnits(33)
		rt.tick(33)
	}
	if en.attacking || rt.Executed[ai.OrderComboAttack] < 1 {
		t.Fatalf("attack never finished: %v", rt.Executed)
	}
}

// TestPlayRTSTransitionTracks: rts.cm's rts_init/rts_deinit are installed and
// F2 plays them in both directions; without the tracks the switch is instant.
func TestPlayRTSTransitionTracks(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	runTicks(ps, 400) // the mission-1 intro cut scene (about 10 s) locks the controls
	if ps.cam.RTSInit == nil || ps.cam.RTSDeinit == nil {
		t.Fatal("rts.cm tracks not installed")
	}
	ps.rtsAllow = true // Mission 1 locks F2 by default (0x42E1A0: scenario > 4 || ctl+0x79)
	f2 := keys()
	f2.KeysPressed[platform.KeyF2] = true
	toggle := func() {
		ps.feed(f2)
		ps.tick(33)
	}
	toggle()
	if ps.cam.Mode != input.CameraTrack {
		t.Fatal("entry must play rts_init")
	}
	runTicks(ps, 60)
	if ps.cam.Mode != input.CameraRTS {
		t.Fatalf("after rts_init mode = %v", ps.cam.Mode)
	}
	toggle()
	if ps.cam.Mode != input.CameraTrack || ps.rts.Active {
		t.Fatal("exit must play rts_deinit")
	}
	runTicks(ps, 60)
	if ps.cam.Mode != input.CameraFollow {
		t.Fatalf("after rts_deinit mode = %v", ps.cam.Mode)
	}
	// Fallback: no tracks -> instant.
	ps.cam.RTSInit, ps.cam.RTSDeinit = nil, nil
	toggle()
	if ps.cam.Mode != input.CameraRTS {
		t.Fatal("without tracks F2 must switch instantly")
	}
}

// TestPlayGroundPhysics: the hero's z rides physics.Body over the nav ground
// and stays on the walkable polygons while running over the stage; a hero
// lifted above the ground falls back under gravity.
func TestPlayGroundPhysics(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	nav := ps.mp.stage.Nav
	for i := 0; i < 120; i++ {
		ps.feed(keys(platform.KeyUp))
		ps.tick(33)
		if gz := nav.GroundHeight(ps.pos[0], ps.pos[1], ps.pos[2]); ps.pos[2] < gz-0.5 || ps.pos[2] > gz+60 {
			t.Fatalf("tick %d: z %.1f vs ground %.1f", i, ps.pos[2], gz)
		}
	}
	ps.body.Z += 100 / physics.UnitsPerMetre // 100 units up
	z0 := ps.pos[2] + 100
	ps.feed(keys())
	ps.tick(33)
	if ps.pos[2] >= z0 {
		t.Fatalf("airborne hero did not fall: %.2f", ps.pos[2])
	}
	for i := 0; i < 120 && !ps.body.OnGround; i++ {
		ps.feed(keys())
		ps.tick(33)
	}
	if !ps.body.OnGround {
		t.Fatal("hero never landed")
	}
}

// TestClipEffectsRecorded: effectsOf maps a clip's library effect list through
// animation.EffectsForClip, and starting the hero's clip stores the result.
func TestClipEffectsRecorded(t *testing.T) {
	t.Parallel()
	lib := &animation.Library{Effects: []resources.AM2Effect{
		{Time: 10, Ref: 3, Script: "a.txt"}, {Time: 200, Ref: -1, Script: "b.txt"}, {Time: 900, Script: "late.txt"}}}
	act := &animation.Action{Library: lib, HasClip: true, Clip: animation.Clip{Name: "x", StartMs: 0, EndMs: 500}}
	got := effectsOf(act)
	if len(got) != 2 || got[0].Script != "a.txt" || got[0].Bone != 3 || got[1].Bone != -1 || got[1].DelayMs != 200 || got[1].ExpiresMs != 5200 {
		t.Fatalf("effects = %+v", got)
	}
	if effectsOf(nil) != nil || effectsOf(&animation.Action{}) != nil {
		t.Fatal("no library, no effects")
	}
	// The shipped Joan clips run through the same path without panicking.
	_, ps := bootPlay(t, 1, true)
	for name, a := range ps.anims {
		ps.current = nil
		ps.setAnim(a, false)
		if len(ps.ClipEffects) != len(effectsOf(a)) {
			t.Fatalf("%s: recorded %d effects, want %d", name, len(ps.ClipEffects), len(effectsOf(a)))
		}
	}
}

// TestPlayAIManyEngageHero: several hostile soldiers placed around the hero all
// notice and engage her, not only the first one (playtest: one reacts).
func TestPlayAIManyEngageHero(t *testing.T) {
	t.Parallel()
	for _, m := range []int{1, 2, 3} {
		_, ps := bootPlay(t, m, false)
		var group []*missionActor
		for _, a := range ps.mp.actors {
			en := ps.ai.ents[int(a.recno)]
			if a.nation != 1 || en == nil || ps.ai.Leader(int(a.recno)) != 0 || !en.hasRow || en.aiID < 1 || en.aiID > 5 ||
				clipFor(a, animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: "A"}) == nil {
				continue
			}
			ps.ai.EndTask(int(a.recno)) // spawn task IDLE(7) does not engage until woken
			ang := float64(len(group)) * 0.9
			d := float32(250 + 40*len(group))
			a.pos = [3]float32{ps.pos[0] + d*float32(math.Cos(ang)), ps.pos[1] + d*float32(math.Sin(ang)), ps.pos[2]}
			a.mover = nil
			a.place()
			group = append(group, a)
			if len(group) == 5 {
				break
			}
		}
		if len(group) < 2 {
			t.Logf("mission %d: only %d hostile AI units", m, len(group))
			continue
		}
		// i44 section 6: "target != 0 at the last tick" is not an invariant of
		// the original (each think can end with the target cleared), so a unit
		// counts as engaged when it engaged at any tick of the run.
		seen := runTicksEngaged(ps, group, 900)
		engaged := 0
		for _, a := range group {
			if en := ps.ai.ents[int(a.recno)]; en != nil {
				t.Logf("mission %d %s ai %d target %d mode %d queue %d", m, en.typeName, en.aiID, en.target, en.mode, en.queue.Len())
			}
			if seen[int(a.recno)] {
				engaged++
			}
		}
		if engaged < len(group) {
			t.Errorf("mission %d: only %d of %d enemies engaged (%v)", m, engaged, len(group), ps.ai.Executed)
		}
	}
}

// TestMissionActorsCarryWeapons: enemies spawn with their default item.res
// weapon and the weapon planes are drawn at the hand bone.
func TestMissionActorsCarryWeapons(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	armed := 0
	for _, a := range ps.mp.actors {
		if len(a.weapons) > 0 {
			armed++
		}
	}
	if armed == 0 {
		t.Fatalf("no actor carries a weapon among %d", len(ps.mp.actors))
	}
	n := 0
	for _, p := range ps.mp.planes(nil) {
		if p.Name == "weapon" && p.Mesh != 0 {
			n++
		}
	}
	if n < armed {
		t.Fatalf("%d weapon planes for %d armed actors", n, armed)
	}
}
