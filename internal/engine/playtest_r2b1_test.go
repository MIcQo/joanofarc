package engine

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"joanofarc/internal/animation"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// TestVictoryContinueAdvancesToMission2 reproduces Mission 1 Victory -> click
// De-brief -> click NEXT MISSION and proves it transitions through
// ModeNextMissionHop -> ModeScenarioLoad -> ModeMission with Mission 2 loaded.
func TestVictoryContinueAdvancesToMission2(t *testing.T) {
	r := newFERig(t)
	eng := r.eng
	r.until("main menu", 20, r.mode(ModeMainMenu))
	r.frames(5)
	r.newGame(1) // NORMAL
	r.until("loading mission 1", 200, r.mode(ModeScenarioLoad))
	r.until("mission 1", 800, r.mode(ModeMission))
	if eng.fe.cur != 1 || eng.preview == nil || eng.preview.hud == nil || eng.preview.mission == nil {
		t.Fatalf("mission 1 did not boot cleanly: cur=%d", eng.fe.cur)
	}

	// Trigger Mission 1 Victory.
	ws := eng.preview.mission.script.State()
	ws.Result, ws.MissionOver = gscript.ResultWon, true
	h := eng.preview.hud
	r.until("victory button visible", 60, func() bool {
		return h.sc.victoryOn && h.sc.victory != nil && len(ui.VictoryButtons(h.assets, ui.Default, h.sc.victory)) == 1
	})

	// Click VICT 1 ("De-brief").
	vbtn := ui.VictoryButtons(h.assets, ui.Default, h.sc.victory)[0]
	r.click(float32(vbtn.Rect.X+vbtn.Rect.W/2), float32(vbtn.Rect.Y+vbtn.Rect.H/2))
	if h.sc.debrief == nil || h.sc.victoryDismis {
		t.Fatalf("debrief hub did not open: debrief=%v dismissed=%v", h.sc.debrief != nil, h.sc.victoryDismis)
	}

	// Esc must NOT dismiss the debrief hub (0x720CA0 param_1[1]==1 has no BACK/Esc close).
	r.key(platform.KeyEscape)
	if h.sc.victoryDismis || h.sc.debrief == nil {
		t.Fatal("Esc dismissed debrief hub; player would be stranded in finished mission")
	}

	// Locate and click NEXT MISSION on the debrief bottom bar.
	var nextBtn *ui.Button
	for _, b := range ui.BriefButtons(h.assets, h.sc.debrief) {
		if b.ID == ui.BriefNext {
			cp := b
			nextBtn = &cp
			break
		}
	}
	if nextBtn == nil {
		t.Fatal("NEXT MISSION button missing from debrief hub")
	}
	r.click(float32(nextBtn.Rect.X+nextBtn.Rect.W/2), float32(nextBtn.Rect.Y+nextBtn.Rect.H/2))

	r.until("hop or load", 10, func() bool {
		return eng.Modes.Current() == ModeNextMissionHop || eng.Modes.Current() == ModeScenarioLoad
	})
	r.until("loading mission 2", 10, r.mode(ModeScenarioLoad))
	if eng.fe.loadMission != 2 {
		t.Fatalf("loadMission=%d, want 2", eng.fe.loadMission)
	}
	r.until("mission 2 running", 1200, func() bool {
		return eng.Modes.Current() == ModeMission && eng.fe.cur == 2
	})
	if eng.preview == nil || eng.preview.play == nil || eng.preview.play.scenario != 2 {
		t.Fatalf("mission 2 not active after victory continue: preview=%v", eng.preview)
	}
}

// TestMission2OrleansCityGateOpensForSiegeWave boots Mission 2 (S3L1, Orléans)
// and proves that:
//  1. S3L1_tactic.sce's is_item_deleted_by_name(gate_door_recno, "Castle Gate")
//     does NOT zero gate_door_recno on tick 1.
//  2. set_item_can_interact_flag(gate_door_recno, 0/1) updates the live gate's
//     Trigger field.
//  3. When the 1st siege wave fires add_gate_trigger(gate_door_recno, 0),
//     "Castle Gate" opens (GateClosed -> GateOpening -> GateOpen), clears its
//     navmesh blocker, and disables its collision body (CollisionOff=true).
func TestMission2OrleansCityGateOpensForSiegeWave(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 2, Play: true, HUD: true, NoAI: true, SimSeed: 1, CosmeticSeed: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	win := eng.Window.(*platform.HeadlessWindow)
	step := func(n int) {
		for i := 0; i < n; i++ {
			win.EnqueueInput(platform.InputSnapshot{Focused: true})
			eng.StepFrame(33 * time.Millisecond)
		}
	}

	pv := eng.preview
	sc := pv.mission.script
	cb := pv.play.cb
	gate := cb.structs.ByName("Castle Gate")
	if gate == nil {
		t.Fatal("Castle Gate structure not found in Mission 2 (S3L1)")
	}
	if gate.State != structure.GateClosed {
		t.Fatalf("Castle Gate initial state = %v, want GateClosed", gate.State)
	}
	if gate.Trigger != 0 {
		t.Fatalf("Castle Gate initial Trigger = %#x, want 0 (set_item_can_interact_flag(..., 0) in init)", gate.Trigger)
	}

	// Advance past the stage-1 intro cutscene/brief so S3L1_tactic.sce reaches
	// active play (stage 2) and runs is_item_deleted_by_name(gate_door_recno,
	// "Castle Gate") every tick without zeroing gate_door_recno.
	ws := sc.State()
	ws.DialogClickMode = false // auto-advance opening dialog line
	for i := 0; i < 400 && sc.driver.VM.State().Stage < 2; i++ {
		if ws.Brief.Open {
			ws.CloseBrief()
		}
		step(1)
	}
	if got := sc.driver.VM.State().Stage; got < 2 {
		t.Fatalf("S3L1 did not finish stage-1 intro: stage=%d", got)
	}
	// Run a few active stage-2 ticks so is_item_deleted_by_name runs repeatedly.
	step(5)

	// Enter Stage 3 (1st siege wave): S3L1_tactic.sce spawns John de la Pole
	// at Gate Spawn Point 1, then on count_time > 5000 runs lines 1507-1511:
	//   if( get_gate_state(gate_door_recno) == 0 ) { add_gate_trigger(gate_door_recno, 0) }
	//   set_item_can_interact_flag(gate_door_recno, 1)
	sc.driver.VM.State().Stage = 3
	ws.CountTime[0] = 6000
	step(200)
	if gate.State != structure.GateOpen {
		t.Fatalf("Castle Gate state after S3L1 wave-1 trigger = %v, want GateOpen", gate.State)
	}
	if gate.Trigger != structure.EvInteract {
		t.Fatalf("Castle Gate Trigger after wave-1 = %#x, want %#x", gate.Trigger, structure.EvInteract)
	}
	if gate.Blockers || len(gate.NavPolys) != 0 {
		t.Fatalf("Castle Gate still blocking navmesh after opening: blockers=%v polys=%v", gate.Blockers, gate.NavPolys)
	}
	if !gate.CollisionOff {
		t.Fatal("Castle Gate CollisionOff = false after opening (0x48D4B0 must clear collision kind)")
	}
}

// TestClosedGateBlocksMeleeAttacksAndOpenAllows places Joan and a hostile enemy
// on opposite sides of Orléans's Castle Gate (Mission 2 / S3L1) and proves that
// melee attacks are blocked while the gate is closed and land once it opens.
func TestClosedGateBlocksMeleeAttacksAndOpenAllows(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 2, Play: true, HUD: true, NoAI: true, SimSeed: 1, CosmeticSeed: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	pv := eng.preview
	cb := pv.play.cb
	gate := cb.structs.ByName("Castle Gate")
	if gate == nil {
		t.Fatal("Castle Gate not found in Mission 2 (S3L1)")
	}
	if gate.State != structure.GateClosed {
		t.Fatalf("Castle Gate state = %v, want GateClosed", gate.State)
	}

	hero := cb.units[cb.hero]
	if hero == nil {
		t.Fatal("hero combat unit missing")
	}
	var enemy *cunit
	for _, rec := range cb.order {
		u := cb.units[rec]
		if u != nil && u != hero && cb.alive(u) && cb.hostile(u, hero) && cb.trigMask(u)&1 != 0 {
			enemy = u
			break
		}
	}
	if enemy == nil {
		t.Fatal("no hostile enemy unit found in Mission 2")
	}

	// Place hero and enemy 30 units on opposite sides of the gate along its normal
	// (total separation 60 units, well within melee range).
	gPos := cb.structLocal(gate.Pos)
	nx, ny := float32(math.Cos(float64(gate.Yaw))), float32(math.Sin(float64(gate.Yaw)))
	heroPos := [3]float32{gPos[0] - nx*30, gPos[1] - ny*30, gPos[2]}
	enemyPos := [3]float32{gPos[0] + nx*30, gPos[1] + ny*30, gPos[2]}
	cb.setPos(hero, heroPos)
	cb.setPos(enemy, enemyPos)
	cb.ps.heading = float32(math.Atan2(float64(enemyPos[1]-heroPos[1]), float64(enemyPos[0]-heroPos[0])))
	enemy.action = 1 // IDLE
	enemy.invinc = 0
	enemy.hp = 500
	enemy.maxH = 500

	fireSwing := func() {
		hs := &animation.HitScript{}
		hs.StartTime = 0
		hs.EndTime = 500
		hs.Range = 100
		hs.StartHorizontalAngle = -180
		hs.EndHorizontalAngle = 180
		hs.StartVerticalAngle = -90
		hs.EndVerticalAngle = 90
		hero.action = 0x1C // ATTACK
		hero.sw = &swing{
			action: 0x1C,
			dmg:    50,
			hit:    hs,
		}
		cb.resolveSwing(hero)
	}

	// 1. Closed gate: melee swing must be blocked.
	hpBefore := enemy.hp
	fireSwing()
	if enemy.hp != hpBefore {
		t.Fatalf("closed gate failed to block melee attack: enemy HP %d -> %d", hpBefore, enemy.hp)
	}

	// 2. Open gate: exact same melee swing must land.
	cb.structs.Order(gate)
	cb.clock += 30000
	cb.structs.Tick(cb.clock)
	if gate.State != structure.GateOpen {
		t.Fatalf("Castle Gate did not open: state=%v", gate.State)
	}
	fireSwing()
	if enemy.hp >= hpBefore {
		t.Fatalf("open gate blocked melee attack: enemy HP stayed at %d", enemy.hp)
	}
}
