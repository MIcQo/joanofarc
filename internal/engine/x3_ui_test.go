package engine

import (
	"testing"
	"time"

	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// A window close during the credits runs the quit fade before the exit (the
// fade start 0x6E4C00(1) has no mode test) [C: i56 row 2]; the fade takes the
// same real time at 2 ms and 33 ms frames.
func TestCreditsCloseFadesFrameLength(t *testing.T) {
	quitMs := func(dt time.Duration) int64 {
		r := newFERig(t)
		r.until("main menu", 20, r.mode(ModeMainMenu))
		m := r.eng.fe.menu
		r.until("rows", 300, func() bool { return m.m.Active() })
		r.click(256, 452+36) // Credits
		r.until("credits", 200, r.mode(ModeCredits))
		r.frames(5)
		r.frame(platform.InputSnapshot{CloseRequested: true})
		if r.eng.QuitRequested || r.eng.fe.quit == nil {
			t.Fatalf("credits quit at once (fade %v)", r.eng.fe.quit)
		}
		var ms int64
		for !r.eng.QuitRequested && ms < 10000 {
			r.win.EnqueueInput(platform.InputSnapshot{Focused: true})
			r.eng.StepFrame(dt)
			ms += dt.Milliseconds()
		}
		if !r.eng.QuitRequested {
			t.Fatal("the fade never ended")
		}
		return ms
	}
	// The alpha tween is time based; states 1, 2, 4 and 5 of 0x6E4A20 last one
	// frame each and the state tests run after the tween [C: i39 2.9], so the
	// lengths may differ by those frames (6 x 33 ms) and no more.
	a, b := quitMs(2*time.Millisecond), quitMs(33*time.Millisecond)
	if a < 900 || b-a > 6*33 || a-b > 6*33 {
		t.Fatalf("fade length 2 ms: %d ms, 33 ms: %d ms", a, b)
	}
}

// The quit tail closes the armory at once and the F1 card [C: i56 row 1].
func TestQuitTailClosesArmoryAndCard(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 2)
	sc := ps.mp.script
	id := 0
	for i, d := range sc.items.Items {
		if d.ShowArmoryInterface {
			id = i + 1
			break
		}
	}
	if id == 0 {
		t.Skip("no armory item")
	}
	sc.GiveItem(sc.MainUnit(), id, 2, 1, false)
	h.input(keys(), sc, ps)
	if h.sc.econ.ar == nil {
		t.Fatal("armory not open")
	}
	h.pages.Current = ui.PageCard
	h.quitCloses()
	if h.sc.econ.isOpen() || h.pages.Current == ui.PageCard {
		t.Fatalf("armory %v card %v", h.sc.econ.ar, h.pages.Current)
	}
}

// A request for both facilities opens both screens and both slide in; while
// the barrack is open it takes the input alone (0x6BF630 returns 1 before
// the workshop 0x6EC480 in the chain 0x52F930, i57 row 39), so the first Esc
// closes the barrack and the next one the workshop.
func TestFacilityBothScreensOpen(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 7)
	sc := ps.mp.script
	ws := facilityByRec(t, ps, 196, facClassWorkshop)
	var rc *liveFacility
	for _, f := range sc.fac.list {
		if f.Class == facClassRecruit {
			rc = f
			break
		}
	}
	if ws.ws == nil || rc == nil {
		t.Skip("no workshop and recruit facility")
	}
	sc.fac.open = &facilityOpen{Barrack: rc.Recno, Workshop: ws.Recno, Leader: ps.recno}
	h.input(keys(), sc, ps)
	e := &h.sc.econ
	if e.bk == nil || e.ws == nil || e.bk.Slide == nil || e.ws.Slide == nil || !h.modalOpen(sc) {
		t.Fatalf("both screens: bk %v ws %v", e.bk != nil, e.ws != nil)
	}
	facKey(h, ps, platform.KeyEscape) // not polled during the slide-in
	if e.bk.Slide.State != ui.FacOpening || e.ws.Slide.State != ui.FacOpening {
		t.Fatal("Esc during the slide-in")
	}
	econSettle(h, ps)
	facKey(h, ps, platform.KeyEscape)
	if e.bk.Slide.State != ui.FacClosing || e.ws.Slide.State == ui.FacClosing || !h.modalOpen(sc) {
		t.Fatal("Esc reaches the barrack only, which stays modal while sliding out")
	}
	econSettle(h, ps)
	if e.bk != nil || e.ws == nil {
		t.Fatal("the barrack closed, the workshop stays")
	}
	facKey(h, ps, platform.KeyEscape)
	econSettle(h, ps)
	if e.isOpen() {
		t.Fatal("both closed")
	}
}

// Through the real frame loop only: the barrack slides in while the world is
// paused, takes Esc in state 1, slides out and the world resumes.
func TestBarrackSlideFrameLoop(t *testing.T) {
	t.Parallel()
	eng, ps, h := bootHUD(t, 5)
	sc := ps.mp.script
	f := facilityByRec(t, ps, 3, facClassRecruit)
	win := eng.Window.(*platform.HeadlessWindow)
	step := func(in platform.InputSnapshot) {
		in.Focused = true
		win.EnqueueInput(in)
		eng.StepFrame(33 * time.Millisecond)
	}
	sc.fac.open = &facilityOpen{Barrack: f.Recno, Leader: ps.recno}
	step(platform.InputSnapshot{})
	m := h.sc.econ.bk
	if m == nil || m.Slide == nil || !eng.Paused() {
		t.Fatal("barrack open and the world paused")
	}
	for i := 0; i < 40 && m.Slide.State != ui.FacOpen; i++ {
		step(platform.InputSnapshot{})
	}
	if m.Slide.State != ui.FacOpen {
		t.Fatalf("slide-in did not settle: state %d", m.Slide.State)
	}
	step(platform.InputSnapshot{KeysDown: map[platform.Key]bool{platform.KeyEscape: true}, KeysPressed: map[platform.Key]bool{platform.KeyEscape: true}})
	for i := 0; i < 40 && h.sc.econ.isOpen(); i++ {
		step(platform.InputSnapshot{})
	}
	step(platform.InputSnapshot{})
	if h.sc.econ.isOpen() || eng.Paused() || h.pages.Current != ui.PageNone {
		t.Fatalf("closed %v paused %v page %v", h.sc.econ.isOpen(), eng.Paused(), h.pages.Current)
	}
}
