package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
)

// victoryEngine boots mission 1 with the HUD and the AI runtime, so the
// victory screen opens through the live modal path (hudRuntime.modalInput).
func victoryEngine(t *testing.T) (*Engine, *platform.HeadlessWindow, *playSession) {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 1, Play: true, HUD: true, Scheme: "K", SimSeed: 1, CosmeticSeed: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	win := eng.Window.(*platform.HeadlessWindow)
	win.EnqueueInput(platform.InputSnapshot{Focused: true})
	eng.StepFrame(33 * time.Millisecond)
	ps := eng.preview.play
	if ps == nil || ps.ai == nil || eng.preview.hud == nil || ps.mp.script == nil {
		t.Fatal("play session, AI runtime, HUD or mission script missing")
	}
	return eng, win, ps
}

type victoryRun struct {
	ps      *playSession
	ordered int // the AI unit given a long move order before the win
	order   int
	walker  int // an AI unit left in the WALK action (10, not ready) before the win
}

// winMission gives one live AI unit a long move order, puts the hero in the
// bow draw, then sets the result to won and steps frames until the victory
// screen is open.
func winMission(t *testing.T, scenario int) victoryRun {
	t.Helper()
	eng, win, ps := victoryEngine(t)
	ps.scenario = scenario
	r := victoryRun{ps: ps, order: ai.OrderMoveToTarget}
	for _, rec := range ps.ai.order {
		if en := ps.ai.ents[rec]; en != nil && en.act != nil && !en.dead && rec != int(ps.recno) {
			r.ordered = rec
			break
		}
	}
	if r.ordered == 0 {
		t.Fatal("no live AI unit")
	}
	for _, rec := range ps.ai.order {
		if en := ps.ai.ents[rec]; en != nil && en.act != nil && !en.dead && rec != int(ps.recno) && rec != r.ordered {
			r.walker = rec
			break
		}
	}
	if r.walker == 0 {
		t.Fatal("no second live AI unit")
	}
	ps.ai.ents[r.walker].action = 10 // WALK: 0x508AB0 is false, so 0x508B90 idles it
	en := ps.ai.ents[r.ordered]
	o := ai.Order{ID: r.order, Prio: 99, P: [4]int{1, 0, 0, 0}, Deadline: 1 << 30}
	en.queue.Clear()
	en.queue.Add(o)
	en.cur, en.started = &o, true
	// The hero is drawing the bow (0x42B3C0): range mode, aim camera.
	ps.bow.phase = bowLoad
	ps.cam.Mode = input.CameraAim
	ws := ps.mp.script.State()
	ws.Result, ws.MissionOver = gscript.ResultWon, true
	for i := 0; i < 5 && !eng.preview.hud.sc.victoryOn; i++ {
		win.EnqueueInput(platform.InputSnapshot{Focused: true})
		eng.StepFrame(33 * time.Millisecond)
	}
	if !eng.preview.hud.sc.victoryOn {
		t.Fatal("victory screen did not open")
	}
	return r
}

func idleTaskSet(ps *playSession, rec int) bool {
	u, ok := ps.mp.ents.Units.Get(int32(rec))
	if !ok {
		return false
	}
	return rdI32(u.Raw[:], entities.UnitOffTask) == ai.TaskIdle && int8(u.Raw[unitOffTaskPrio]) == 0x7F &&
		rdI32(u.Raw[:], entities.UnitOffTaskP1) == 1
}

// 0x6E7900 outside mission 5: every valid record, the main character
// included, has its running order cancelled and gets the task block
// 0x4E4520(7, 0x7F, 1, 0, 0, 0) through 0x527FB0; the range mode ends
// (0x42B6E0 by the controller mode, scheme K = mode 0 -> (1)).
func TestVictoryOpenCancelsOrders(t *testing.T) {
	t.Parallel()
	r := winMission(t, 1)
	ps := r.ps
	en := ps.ai.ents[r.ordered]
	if en.cur != nil || en.queue.Has(r.order) {
		t.Fatalf("rec %d: order kept (cur %v)", r.ordered, en.cur != nil)
	}
	n := 0
	for rec := ps.unitSlots(); rec >= 1; rec-- {
		if _, ok := ps.mp.ents.Units.Get(int32(rec)); !ok {
			continue
		}
		n++
		if !idleTaskSet(ps, rec) {
			t.Fatalf("rec %d: no IDLE 7 / 0x7F / 1 task block", rec)
		}
	}
	if n < 2 || !idleTaskSet(ps, int(ps.recno)) {
		t.Fatalf("%d records, hero task set %v", n, idleTaskSet(ps, int(ps.recno)))
	}
	if ps.bow.phase != bowOff || ps.cam.Mode != input.CameraFollow {
		t.Fatalf("range mode not left: phase %d camera %v", ps.bow.phase, ps.cam.Mode)
	}
}

// 0x6E7900 in mission 5 (DAT_00A58FA7 == 5, dis 0x6E79E5): the order cancel
// and the task store are skipped for every record; 0x508B90 and the
// controller release still run.
func TestVictoryOpenMission5KeepsOrders(t *testing.T) {
	t.Parallel()
	r := winMission(t, 5)
	ps := r.ps
	en := ps.ai.ents[r.ordered]
	if !en.queue.Has(r.order) {
		t.Fatalf("rec %d: mission 5 order dropped", r.ordered)
	}
	for rec := ps.unitSlots(); rec >= 1; rec-- {
		if idleTaskSet(ps, rec) {
			t.Fatalf("rec %d: mission 5 got the IDLE task block", rec)
		}
	}
	if a := ps.ai.ents[r.walker].action; a != actIdle {
		t.Fatalf("rec %d: 0x508B90(0, 1) skipped in mission 5 (action %d)", r.walker, a)
	}
	if ps.bow.phase != bowOff || ps.cam.Mode != input.CameraFollow {
		t.Fatalf("range mode not left: phase %d camera %v", ps.bow.phase, ps.cam.Mode)
	}
}
