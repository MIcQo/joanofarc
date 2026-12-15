package engine

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/platform"
)

// TestMission1HeroSwitchLockAndRebind verifies:
//   - Mission 1 (S1L1) starts with scenario == 1 and rtsAllow == false (ctl+0x79 = 0),
//     locking hero-switch hotkeys per 0x42E1A0;
//   - When switching IS enabled (scenario >= 2 or script/direct switchHero), switching
//     Joan -> Jean -> Joan keeps the controlled hero visible with non-empty render
//     planes, keeps pv.actor synced with ps.hero, retargets the follow camera cleanly
//     (including out of bow aim mode), and never desyncs ws.Main[1] if swap fails.
func TestMission1HeroSwitchLockAndRebind(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 1, Play: true, HUD: true, Scheme: "FPS", SimSeed: 7, CosmeticSeed: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	ps := eng.preview.play
	stepPlay(ps, 400, false) // clear intro cutscene

	if ps.scenario != 1 || ps.rtsAllow {
		t.Fatalf("Mission 1 boot: scenario=%d rtsAllow=%v, want 1 and false", ps.scenario, ps.rtsAllow)
	}
	joanRec := ps.recno

	// Mission 1 locks hero-switch hotkeys (0x42E1A0: ctl+0x79 != 0 || DAT_00A58FA7 > 1).
	if ps.canSwitchHeroHotkey() {
		t.Fatal("Mission 1 must lock hero-switch hotkeys")
	}
	tab := keys()
	tab.KeysPressed[platform.KeyTab] = true
	ps.feed(tab)
	ps.mp.advanceUnits(33)
	ps.tick(33)
	if ps.recno != joanRec {
		t.Fatalf("Tab switched hero in Mission 1: recno=%d, want %d", ps.recno, joanRec)
	}

	// Unlock (Mission 2+ rule): hotkey gate allows switching when not in bow aim.
	ps.scenario = 2
	if !ps.canSwitchHeroHotkey() {
		t.Fatal("scenario 2 should allow hero-switch hotkeys")
	}
	ps.bow.phase = bowReady
	if ps.canSwitchHeroHotkey() {
		t.Fatal("bow range mode (ctl+0xAC != 0) must block hero-switch hotkeys")
	}
	ps.bow.phase = bowOff

	// Failed swap must not mutate ws.Main[1].
	ws := ps.mp.script.State()
	mainBefore := ws.Main[1]
	ps.switchTo(999999)
	if ws.Main[1] != mainBefore || ps.recno != joanRec {
		t.Fatalf("failed swap desynced state: ws.Main[1]=%d (want %d) recno=%d", ws.Main[1], mainBefore, ps.recno)
	}

	// Switch from bow aim mode (hidden hero + CameraAim) to Jean de Metz: must
	// restore visibility and CameraFollow on Jean.
	ps.cam.Mode = input.CameraAim
	ps.hero.hidden = true
	ps.bow.phase = bowReady
	jeanRec := ps.switchHero(0)
	if jeanRec == 0 || ps.recno != int32(jeanRec) {
		t.Fatalf("switch to Jean failed: tgt=%d recno=%d", jeanRec, ps.recno)
	}
	if ps.hero.hidden || ps.pv.actor != ps.hero || ps.cam.Mode != input.CameraFollow {
		t.Fatalf("post-switch state: hidden=%v pvSame=%v camMode=%v", ps.hero.hidden, ps.pv.actor == ps.hero, ps.cam.Mode)
	}
	eng.preview.refreshActors()
	if n := len(ps.hero.planes(nil)); n == 0 {
		t.Fatal("switched hero produced 0 render planes")
	}
	if d := math.Hypot(float64(ps.cam.Pose.X-ps.pos[0]), float64(ps.cam.Pose.Y-ps.pos[1])); d > 5 {
		t.Fatalf("camera did not retarget to Jean: cam=(%.1f,%.1f) pos=(%.1f,%.1f)", ps.cam.Pose.X, ps.cam.Pose.Y, ps.pos[0], ps.pos[1])
	}

	// Walk as Jean, then switch back to Joan and verify Joan is visible and camera tracks movement.
	for i := 0; i < 10; i++ {
		ps.feed(keys(platform.KeyW))
		ps.mp.advanceUnits(33)
		ps.tick(33)
	}
	backRec := ps.switchHero(0)
	if int32(backRec) != joanRec || ps.recno != joanRec {
		t.Fatalf("switch back to Joan failed: tgt=%d recno=%d want %d", backRec, ps.recno, joanRec)
	}
	if ps.hero.hidden || ps.pv.actor != ps.hero || ps.cam.Mode != input.CameraFollow {
		t.Fatalf("switch back state: hidden=%v pvSame=%v camMode=%v", ps.hero.hidden, ps.pv.actor == ps.hero, ps.cam.Mode)
	}
	eng.preview.refreshActors()
	if n := len(ps.hero.planes(nil)); n == 0 {
		t.Fatal("Joan produced 0 render planes after switching back")
	}
	startPos := ps.pos
	for i := 0; i < 15; i++ {
		ps.feed(keys(platform.KeyW))
		ps.mp.advanceUnits(33)
		ps.tick(33)
	}
	if moved := math.Hypot(float64(ps.pos[0]-startPos[0]), float64(ps.pos[1]-startPos[1])); moved < 10 {
		t.Fatalf("Joan failed to move after switching back: moved=%.2f", moved)
	}
	if d := math.Hypot(float64(ps.cam.Pose.X-ps.pos[0]), float64(ps.cam.Pose.Y-ps.pos[1])); d > 10 {
		t.Fatalf("camera frozen/detached after switching back: cam=(%.1f,%.1f) pos=(%.1f,%.1f)", ps.cam.Pose.X, ps.cam.Pose.Y, ps.pos[0], ps.pos[1])
	}
}

// TestMission1DestructibleBoxBreakKeepsOtherBoxesIntact reproduces the bug
// where breaking the first squbox.am1 box in Mission 1 overwrote the shared
// structAnim bone palette and made remaining unbroken boxes render with the
// broken/collapsed pose.
func TestMission1DestructibleBoxBreakKeepsOtherBoxesIntact(t *testing.T) {
	eng, ps := bootPlay(t, 1, false)
	stepPlay(ps, 400, false)

	wo := eng.preview.objs
	wo.matchStructures()
	var boxes []*structDraw
	for _, d := range wo.structs {
		if d.s.Proto.Class == structure.ClassBox {
			boxes = append(boxes, d)
		}
	}
	if len(boxes) < 2 {
		t.Fatalf("expected >= 2 boxes in Mission 1, got %d", len(boxes))
	}
	b0, b1 := boxes[0], boxes[1]
	m0 := wo.model(b0.s.Model(), b0.s.Proto.Dir)
	a0 := wo.anims[m0]
	if m0 == nil || m0.skinned == nil || a0 == nil {
		t.Fatalf("expected skinned box model with animation, got model=%v anim=%v", m0 != nil, a0 != nil)
	}

	// Render before breaking b0 and snapshot b1's bone palette.
	v1Before := b1.s.Views(ps.cb.structs.Clock, nil)
	if len(v1Before) == 0 {
		t.Fatal("b1 has no initial view")
	}
	pal1Before := append([][16]float32(nil), a0.palette(v1Before[0], ps.cb.structs.Clock, b1.pal[0])...)

	// Break b0 via melee event.
	ps.cb.structs.Clock = 10000
	ps.cb.structs.HeroNation = int(ps.heroNation())
	ps.cb.structs.Post(b0.s, structure.Event{
		Kind: structure.EvMelee, Sub: 1, Pos: b0.s.Pos,
		Att: &structure.Attacker{
			ID: int(ps.recno), Nation: ps.cb.structs.HeroNation, Valid: true,
			MeleePower: 999, Main: true, Reach: func(*structure.Structure, int) bool { return true },
		},
	})
	if b0.s.Level != 0 || b0.s.Clip == "" {
		t.Fatalf("b0 did not break: level=%d clip=%q", b0.s.Level, b0.s.Clip)
	}

	// Advance past b0's break animation and build structure planes for the stage.
	ps.cb.structs.Clock = 12000
	wo.palArena = wo.palArena[:0]
	planes := wo.structurePlanes(nil)
	if len(planes) == 0 {
		t.Fatal("no structure planes drawn")
	}

	// b1 is still intact; its sampled palette must match its intact pre-break palette.
	v1After := b1.s.Views(ps.cb.structs.Clock, nil)
	if len(v1After) == 0 {
		t.Fatal("b1 lost its view after b0 broke")
	}
	pal1After := a0.palette(v1After[0], ps.cb.structs.Clock, b1.pal[0])
	if len(pal1After) != len(pal1Before) {
		t.Fatalf("b1 palette length changed: %d -> %d", len(pal1Before), len(pal1After))
	}
	for i := range pal1Before {
		if pal1After[i] != pal1Before[i] {
			t.Fatalf("b1 bone %d corrupted after b0 broke: got %v, want %v", i, pal1After[i], pal1Before[i])
		}
	}
}

// TestMission1StationaryAIUnitReturnsToIdle verifies that when an AI unit's
// mover clears via stopWalk or when it is stationary on a blocked mover, it
// transitions cleanly to IDLE (0x508B90) instead of looping a walk/run clip.
func TestMission1StationaryAIUnitReturnsToIdle(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	stepPlay(ps, 400, false)

	jean := actorByType(ps, "JEAN_DE_METZ")
	if jean == nil {
		t.Fatal("missing JEAN_DE_METZ in S1L1")
	}
	en := ps.ai.ents[int(jean.recno)]
	if en == nil {
		t.Fatal("missing AI entry for JEAN_DE_METZ")
	}

	// Start a walk/run path on Jean.
	goal := [3]float32{jean.pos[0] + 200, jean.pos[1], jean.pos[2]}
	if !ps.mp.orderPath(jean, [][3]float32{jean.pos, goal}) {
		t.Fatal("failed to start path on JEAN_DE_METZ")
	}
	if !ps.ai.locomotionPlaying(jean) {
		t.Fatal("expected locomotion clip while moving")
	}

	// Case 1: stopWalk clears the mover and transitions immediately to IDLE.
	ps.ai.stopWalk(en)
	if jean.mover != nil || jean.walkAct != 0 {
		t.Fatalf("stopWalk did not clear mover/walkAct: mover=%v walkAct=%d", jean.mover != nil, jean.walkAct)
	}
	if !ps.ai.idlePlaying(jean) {
		_, c, _ := jean.anim.Clip()
		t.Fatalf("expected IDLE after stopWalk, got clip %q", c.Name)
	}

	// Case 2: Blocked mover with zero displacement transitions to IDLE instead of walking in place.
	jean.heading = 0 // face +x toward goal so StepDT steps immediately rather than turning
	if !ps.mp.orderPath(jean, [][3]float32{jean.pos, goal}) {
		t.Fatal("failed to restart path on JEAN_DE_METZ")
	}
	jean.mover.Move = func(from [3]float32, _ [2]float32) physics.MoveResult {
		return physics.MoveResult{Pos: from, Blocked: true}
	}
	ps.mp.stepOrders(33)
	if !jean.blockedIdle || !ps.ai.idlePlaying(jean) {
		_, c, _ := jean.anim.Clip()
		t.Fatalf("expected IDLE on zero-displacement blocked step, blockedIdle=%v clip=%q", jean.blockedIdle, c.Name)
	}

	// Once movement resumes, locomotion clip resumes cleanly.
	jean.mover.Move = nil
	ps.mp.stepOrders(33)
	if jean.blockedIdle || !ps.ai.locomotionPlaying(jean) {
		_, c, _ := jean.anim.Clip()
		t.Fatalf("expected locomotion clip to resume after unblocking, blockedIdle=%v clip=%q", jean.blockedIdle, c.Name)
	}
}
