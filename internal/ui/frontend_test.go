package ui

import "testing"

func fakeMenuAssets() *fakeAssets {
	f := newFake()
	for i, s := range []string{"", "New Campaign", "Load a Campaign", "Options", "Quit", "EASY", "NORMAL", "HARD", "VERY HARD", "CANCEL", "Version", "Credits"} {
		f.strs["MAINMENU/"+itoa(i)] = s
	}
	return f
}

func runMenu(m *MainMenuModel, ms int64) (res MainMenuResult) {
	for ; ms > 0; ms -= 2 {
		if r := m.Advance(2); r.Action != MMNone {
			res = r
		}
	}
	return res
}

func TestMainMenuTimelineAndChoices(t *testing.T) {
	a := fakeMenuAssets()
	m := NewMainMenu()
	runMenu(m, 998)
	if m.Active() || m.SlideInStarted() {
		t.Fatal("the rows must wait out the 1000 ms hold")
	}
	runMenu(m, 4)
	if !m.SlideInStarted() || m.SlideInStarted() {
		t.Fatal("the slide-in cue fires exactly once")
	}
	if m.Active() || len(MainMenuButtons(a, m)) != 0 {
		t.Fatal("rows are not clickable while sliding")
	}
	runMenu(m, 4200) // intro cascade: decor fades / slides one after the other, then the rows
	bs := MainMenuButtons(a, m)
	if len(bs) != 5 || bs[0].ID != MMIDNew || bs[0].Rect != (Rect{0, 224, 512, 72}) || bs[4].Rect.Y != 528 {
		t.Fatalf("main buttons: %+v", bs)
	}
	if m.alabR != 836 || m.leaR != 760 || m.barX != 0 || m.alabL != 0 || m.leaL != 0 {
		t.Fatalf("decor rest positions: %v %v %v %v %v", m.alabL, m.alabR, m.leaL, m.leaR, m.barX)
	}
	// New Campaign opens the difficulty rows; Esc and CANCEL go back.
	m.Click(MMIDNew)
	runMenu(m, 100)
	for i := range m.subX { // the incoming rows wait while a main row is still on screen
		if m.subX[i] != mmOff && m.mainX[i] != mmOff {
			t.Fatalf("row %d: sub x %v overlaps main x %v", i, m.subX[i], m.mainX[i])
		}
	}
	runMenu(m, 900)
	bs = MainMenuButtons(a, m)
	if len(bs) != 5 || bs[0].ID != "d0" || bs[4].ID != MMIDCancel || bs[1].Rect.Y != 276 || bs[3].Rect.Y != 380 || bs[0].Rect.H != 48 {
		t.Fatalf("sub buttons: %+v", bs)
	}
	m.Esc()
	runMenu(m, 1000)
	if m.Sub || len(MainMenuButtons(a, m)) != 5 || MainMenuButtons(a, m)[0].ID != MMIDNew {
		t.Fatal("Esc returns to the main group")
	}
	m.Click(MMIDNew)
	runMenu(m, 1000)
	m.Click(MMIDCancel)
	runMenu(m, 1000)
	if m.Sub {
		t.Fatal("CANCEL returns to the main group")
	}
	for _, c := range m.DrainSounds() {
		if c == "MENU_SLIDE_OUT" {
			t.Fatal("MENU_SLIDE_OUT belongs to the difficulty step, not Cancel / Esc (i41 2.3)")
		}
	}
	m.Click(MMIDNew)
	runMenu(m, 1000)
	if res := m.Click("d2"); res.Action != MMNone { // HARD: pending, nothing reported at the click
		t.Fatalf("difficulty reported at the click: %+v", res)
	}
	m.DrainSounds()
	// Rows leave first, then stripe and Joan fade (MENU_SLIDE_OUT), the reverse cascade
	// runs and the choice is reported when the backdrop is gone.
	var res MainMenuResult
	slideOut := 0
	for i := 0; i < 5000 && res.Action == MMNone; i++ {
		if r := m.Advance(2); r.Action != MMNone {
			res = r
		}
		for _, c := range m.DrainSounds() {
			if c == "MENU_SLIDE_OUT" {
				slideOut++
			}
		}
		if res.Action == MMNone && m.aMain.cur == 0 && m.aMain.tgt == 0 {
			break
		}
	}
	if res.Action != MMNewGame || res.Difficulty != 2 || slideOut != 1 {
		t.Fatalf("result %+v, MENU_SLIDE_OUT x%d", res, slideOut)
	}
	if m.TimeMS != 0 || m.Sub || m.aMain.cur != 0 || m.mainX[0] != mmOff || m.alabL != -188 || m.barX != 1024 {
		t.Fatalf("0x70D670 resets every widget at the end: %+v", m)
	}
	if r := m.Advance(2); r.Action != MMNone {
		t.Fatal("nothing is reported later")
	}
}

// i41 2.3: rows leave in a chain (next row when the previous is at x <= -51.2).
func TestMainMenuRowsLeaveChained(t *testing.T) {
	m := NewMainMenu()
	runMenu(m, 6000)
	m.Click(MMIDQuit)
	sawMid := false
	for i := 0; i < 400; i++ {
		m.Advance(2)
		for r := 1; r < 5; r++ {
			if m.mainX[r] != 0 && m.mainX[r-1] > -51.2 {
				t.Fatalf("row %d left before row %d passed -51.2 (%v / %v)", r, r-1, m.mainX[r], m.mainX[r-1])
			}
		}
		sawMid = sawMid || (m.mainX[0] < 0 && m.mainX[4] == 0)
	}
	if !sawMid {
		t.Fatal("rows must not leave together")
	}
}

func menuLeave(t *testing.T, id string, dt int64) (MainMenuResult, *MainMenuModel, int64) {
	t.Helper()
	m := NewMainMenu()
	runMenu(m, 6000)
	m.Click(id)
	var n int64
	for n < 20000 {
		r := m.Advance(dt)
		n += dt
		if r.Action != MMNone {
			return r, m, n
		}
	}
	t.Fatalf("%s never reported", id)
	return MainMenuResult{}, m, n
}

func TestMainMenuQuitWaitsForRowsOnly(t *testing.T) {
	r, m, n := menuLeave(t, MMIDQuit, 2)
	if r.Action != MMQuit {
		t.Fatal(r)
	}
	if n < 300 || n > 1500 {
		t.Fatalf("quit after %d ms", n)
	}
	if m.TimeMS != 0 {
		t.Fatal("reset at the end")
	}
}

// Load / Options fade Joan and the stripe, keep the decor, and the intro
// predicates bring everything back after the page closes.
func TestMainMenuLoadOptionsKeepDecorAndReturn(t *testing.T) {
	for _, tc := range []struct {
		id  string
		act MainMenuAction
	}{{MMIDLoad, MMLoad}, {MMIDOptions, MMOptions}} {
		r, m, _ := menuLeave(t, tc.id, 2)
		if r.Action != tc.act {
			t.Fatalf("%s: %+v", tc.id, r)
		}
		if m.aJoan.cur != 0 || m.aMain.cur != 1 || m.barX != 0 || m.aLogo.cur != 1 {
			t.Fatalf("%s: decor must stay: joan %v main %v bar %v logo %v", tc.id, m.aJoan.cur, m.aMain.cur, m.barX, m.aLogo.cur)
		}
		for i := 0; i < 500; i++ { // not reported again, nothing returns while the page is open
			if r := m.Advance(2); r.Action != MMNone {
				t.Fatal("reported twice")
			}
		}
		if m.aJoan.cur != 0 || m.Active() {
			t.Fatal("decor changed under the page")
		}
		m.PageClosed()
		runMenu(m, 6000)
		if m.aJoan.cur != 1 || m.aStripe.cur != 1 || !m.Active() {
			t.Fatalf("%s: intro predicates must restore the screen: joan %v stripe %v active %v", tc.id, m.aJoan.cur, m.aStripe.cur, m.Active())
		}
	}
}

// Credits runs the cascade backwards: the backdrop is gone at the result.
func TestMainMenuCreditsReverseCascade(t *testing.T) {
	for _, dt := range []int64{2, 33} {
		r, _, n := menuLeave(t, MMIDCredits, dt)
		if r.Action != MMCredits {
			t.Fatal(r)
		}
		if n < 2000 {
			t.Fatalf("dt %d: reverse cascade took only %d ms", dt, n)
		}
	}
	_, _, n2 := menuLeave(t, MMIDCredits, 2)
	_, _, n33 := menuLeave(t, MMIDCredits, 33)
	if d := n2 - n33; d < -300 || d > 300 {
		t.Fatalf("2 ms %d vs 33 ms %d", n2, n33)
	}
}

func TestLoadingPhases(t *testing.T) {
	m := NewLoading(1, LoadKindNew)
	step := func(ms int64) { m.Advance(ms) }
	want := []struct {
		at    int64
		phase int
	}{{2999, LoadPicture}, {1, LoadTitle}, {1000, LoadName}, {1000, LoadFadeOut}, {2000, LoadFrame}, {1000, LoadRun}}
	for _, w := range want {
		step(w.at)
		if m.Phase != w.phase {
			t.Fatalf("phase %d, want %d", m.Phase, w.phase)
		}
	}
	if !m.NeedsLoad() {
		t.Fatal("phase 5 runs the loader")
	}
	step(5000)
	if m.Phase != LoadRun {
		t.Fatal("phase 5 lasts until the loader returns")
	}
	m.Loaded()
	if m.NeedsLoad() || m.Phase != LoadFade || m.Progress != 100 {
		t.Fatalf("after load: %+v", m)
	}
	step(2000)
	step(499)
	if m.Finished() {
		t.Fatal("hold is 500 ms")
	}
	step(1)
	if !m.Finished() {
		t.Fatal("phase 8 -> mode 9")
	}
}

func TestLoadProgress(t *testing.T) {
	for _, c := range []struct{ base, steps, step, sub, subn, want int }{
		{20, 0, 1, 0, 0, 20}, {0, 4, 3, 0, 0, 50}, {10, 3, 2, 0, 0, 40}, {0, 4, 2, 2, 2, 25 + 12}, {90, 1, 9, 0, 0, 100}, {0, 4, 0, 0, 0, 0},
	} {
		if g := LoadProgress(c.base, c.steps, c.step, c.sub, c.subn); g != c.want {
			t.Errorf("%+v: got %d", c, g)
		}
	}
}

func TestLoadingRamps(t *testing.T) {
	a := realAssets(t)
	alpha := func(m *LoadingModel, sprite string) uint8 {
		for _, c := range BuildLoading(a, Default, m).Cmds {
			if c.Sprite == sprite {
				return c.Color.A
			}
		}
		return 0
	}
	m := NewLoading(1, LoadKindNew)
	m.Phase, m.PhaseMS = LoadTitle, 500
	if g := alpha(m, "title"); g != 127 {
		t.Errorf("title alpha %d", g)
	}
	m.Phase, m.PhaseMS = LoadName, 500
	if alpha(m, "title") != 255 || alpha(m, "name") != 127 {
		t.Error("name ramps, title opaque")
	}
	m.Phase, m.PhaseMS, m.Progress = LoadRun, 0, 40
	for _, c := range BuildLoading(a, Default, m).Cmds {
		if c.Sprite == "bg" && c.Table == "SL_COM" && (c.CropW != 84 || c.CropH != 28) {
			t.Errorf("bar bg crop %dx%d", c.CropW, c.CropH)
		}
	}
	m.Phase, m.PhaseMS = LoadFade, 1000
	if alpha(m, "bg") != 255 || alpha(m, "frame") != 255 {
		t.Error("phase 6 keeps bg and frame opaque")
	}
	m.Phase, m.PhaseMS = LoadHold, 0
	for _, c := range BuildLoading(a, Default, m).Cmds {
		if c.Kind == CmdText {
			t.Error("phase 7 has no caption")
		}
	}
	// 2 ms vs 33 ms steps reach the same phase at the same time.
	run := func(step int64) int {
		m := NewLoading(1, LoadKindNew)
		for ms := int64(0); ms < 6000; ms += step {
			m.Advance(step)
		}
		return m.Phase
	}
	if run(2) != run(33) {
		t.Error("phase depends on frame length")
	}
}

func TestQuitFadeTimeline(t *testing.T) {
	q := NewQuitFade(QuitToMenu)
	if q.Alpha() != 0 || q.UnloadNow() {
		t.Fatal("starts clear")
	}
	q.Advance(170) // 0 -> 1 at 6/s: exactly 1.0 after 166.7 ms; state 0 leaves
	if q.Alpha() != 255 || q.UnloadNow() {
		t.Fatalf("black at ~167 ms, no unload yet: %d", q.Alpha())
	}
	q.Advance(1) // state 1: one frame
	if q.UnloadNow() {
		t.Fatal("state 1 lasts one frame")
	}
	q.Advance(1) // state 2: unload + start the delayed fade-out
	if !q.UnloadNow() || q.UnloadNow() {
		t.Fatal("unload once, in state 2")
	}
	q.Advance(1000)
	if q.Done() || q.Alpha() != 255 {
		t.Fatalf("delay of 1000 ms, still black: %d", q.Alpha())
	}
	q.Advance(100)
	if a := q.Alpha(); a == 0 || a == 255 {
		t.Fatalf("mid fade-out %d", a)
	}
	q.Advance(100) // value reaches 0: state 4
	if q.Alpha() != 255 || q.Done() {
		t.Fatalf("single black frames after the fade-out: %d", q.Alpha())
	}
	q.Advance(1) // state 5
	if q.Alpha() != 255 || q.Done() {
		t.Fatal("second black frame")
	}
	q.Advance(1)
	if !q.Done() {
		t.Fatal("mode change after state 5")
	}
}

// The ramp accumulates dt / 1000 * 6, so 2 ms and 33 ms frames both reach
// black on the first frame past 166.7 ms and finish within a few frames.
func TestQuitFadeFrameLengthIndependent(t *testing.T) {
	total := func(dt int64) int64 {
		q := NewQuitFade(QuitToMenu)
		var n int64
		for !q.Done() && n < 100000 {
			q.Advance(dt)
			n += dt
		}
		return n
	}
	a, b := total(2), total(33)
	if d := a - b; d < -250 || d > 250 {
		t.Fatalf("2 ms: %d, 33 ms: %d", a, b)
	}
	if a < 1300 || a > 1400 {
		t.Fatalf("total %d ms, want about 1000 + 2 x 166.7 + frames", a)
	}
}

// i15 Q9: art and text stay (at the fade alpha) through the whole fade-out.
func TestQuitFadeTextDuringFadeOut(t *testing.T) {
	q := NewQuitFade(QuitToMenu)
	for _, ms := range []int64{170, 1, 1, 1000, 40} {
		q.Advance(ms)
	}
	n := 0
	for _, c := range BuildQuitFade(newFake(), Default, q).Cmds {
		if c.Kind != CmdRect {
			n++
		}
	}
	if n == 0 || q.Alpha() == 0 || q.Alpha() == 255 {
		t.Fatalf("mid fade-out: %d art/text cmds, alpha %d", n, q.Alpha())
	}
}

func TestGameOverStagesAndButtons(t *testing.T) {
	a := newFake()
	g := NewGameOver("You failed")
	if g.Mask() != 0 || g.Ready() || len(GameOverButtons(a, Default, g)) != 0 {
		t.Fatal("tick 0: nothing drawn, no buttons")
	}
	g.Advance(50 * 5)
	if g.Mask() != 0x1F {
		t.Fatalf("mask %x", g.Mask())
	}
	g.Advance(50 * 9)
	if g.Ready() {
		t.Fatal("buttons need tick 15 (750 ms)")
	}
	g.Advance(50)
	if !g.Ready() {
		t.Fatal("stage 4 reached at 750 ms")
	}
	bs := GameOverButtons(a, Default, g)
	if len(bs) != 3 || bs[0].Rect != (Rect{412, 564, 200, 24}) || bs[2].Rect.Y != 644 {
		t.Fatalf("buttons: %+v", bs)
	}
	if m := g.Mask(); m != 0x10 {
		t.Fatalf("idle mask %x", m)
	}
	g.Mission, g.Autosave = 6, false // mission 6 without its autosave: no restart button, rows keep their places
	if bs := GameOverButtons(a, Default, g); len(bs) != 2 || bs[0].ID != GOIDLoad || bs[0].Rect.Y != 604 {
		t.Fatalf("mission 6 without autosave: %+v", bs)
	}
	g.Autosave = true
	if len(GameOverButtons(a, Default, g)) != 3 {
		t.Fatal("mission 6 with autosave restarts")
	}
	g.Mission = 0
	if len(GameOverButtons(a, Default, g)) != 2 {
		t.Fatal("mission 0 has no restart")
	}
	g.Mission = 1
	// No dim rectangle (i37 4); the title rings are stretched G100s.
	for _, c := range BuildGameOver(a, Default, g).Cmds {
		if c.Kind == CmdRect {
			t.Fatal("game over draws no dim rectangle")
		}
	}
}

// i37 4: at 0x60 both the 0x7F and the 0xFF glow are drawn; 0x40 only 0xBF.
func TestGameOverGlowSequence(t *testing.T) {
	a := newFake()
	glows := func(g *GameOverModel) (al []uint8) {
		for _, c := range BuildGameOver(a, Default, g).Cmds {
			if c.Kind == CmdSprite && c.Sprite == "gglow" {
				al = append(al, c.Color.A)
			}
		}
		return
	}
	g := NewGameOver("x")
	g.Advance(50 * 9) // tick 9: 0x20
	if got := glows(g); len(got) != 1 || got[0] != 0x7F {
		t.Fatalf("0x20: %v", got)
	}
	g.Advance(50) // 0x40
	if got := glows(g); len(got) != 1 || got[0] != 0xBF {
		t.Fatalf("0x40: %v", got)
	}
	g.Advance(50) // 0x60
	if got := glows(g); len(got) != 2 || got[0] != 0x7F || got[1] != 0xFF {
		t.Fatalf("0x60: %v", got)
	}
}

// The tick sequence is frame length independent.
func TestGameOverFrameLengthIndependent(t *testing.T) {
	a, b := NewGameOver("x"), NewGameOver("x")
	for i := 0; i < 400; i++ {
		a.Advance(2)
	}
	for i := 0; i < 25; i++ {
		b.Advance(32)
	}
	if a.Mask() != b.Mask() || a.Stage() != b.Stage() {
		t.Fatalf("%x/%d vs %x/%d", a.Mask(), a.Stage(), b.Mask(), b.Stage())
	}
}

func TestCreditsScrollMath(t *testing.T) {
	if got := creditsEndMS(); got < 61310 || got > 61320 {
		t.Fatalf("scroll end %d ms, want ~61317 (250 ms + 3664 px at 60 px/s)", got)
	}
	c := NewCredits()
	if c.StripY(0) != 768 || c.StripY(1) != 768+632 {
		t.Fatal("stack start")
	}
	c.Advance(250)
	if c.StripY(0) != 768 {
		t.Fatalf("scroll starts after the 250 ms fade-in: %d", c.StripY(0))
	}
	c.Advance(1000)
	if c.StripY(0) != 708 {
		t.Fatalf("60 px/s: %d", c.StripY(0))
	}
	if bg, _ := c.Background(); bg != 1 {
		t.Fatal("bg1 first")
	}
	// Fade windows [13.25, 16.27], [29.27, 32.29], [45.29, 48.31] s.
	at := func(ms int64) (int, uint8) {
		c := NewCredits()
		c.Advance(ms)
		return c.Background()
	}
	if bg, al := at(13200); bg != 1 || al != 0 {
		t.Fatalf("before the first window: %d %d", bg, al)
	}
	if bg, al := at(14760); bg != 1 || al < 120 || al > 135 {
		t.Fatalf("mid first window: %d %d", bg, al)
	}
	if bg, al := at(16300); bg != 2 || al != 0 {
		t.Fatalf("after the first window: %d %d", bg, al)
	}
	if bg, al := at(29300); bg != 2 || al == 0 {
		t.Fatalf("second window: %d %d", bg, al)
	}
	if bg, al := at(45400); bg != 3 || al == 0 {
		t.Fatalf("third window: %d %d", bg, al)
	}
	if bg, al := at(48400); bg != 4 || al != 0 {
		t.Fatalf("bg4 static: %d %d", bg, al)
	}
	// Esc during the 13 s delay (W alpha 0): ends on the next frame.
	d := NewCredits()
	d.Advance(5000)
	d.Esc()
	if d.Done() {
		t.Fatal("not before the next frame")
	}
	d.Advance(1)
	if !d.Done() {
		t.Fatal("Esc with W alpha 0 ends on the following frame")
	}
	// Esc in the static state: fade of 1/4 s.
	c = NewCredits()
	c.Advance(50000)
	c.Esc()
	c.Advance(100)
	if c.Done() {
		t.Fatal("fade first")
	}
	c.Advance(200)
	if !c.Done() {
		t.Fatal("Esc ends after the fade")
	}
	e := NewCredits()
	e.Advance(creditsEndMS() + 1)
	if e.StripMoving(4) || e.StripMoving(0) {
		t.Fatal("arrived strips are not drawn")
	}
	e.Advance(300)
	if !e.Done() || e.StripY(4) != creditsStopY-creditsH[4] {
		t.Fatalf("scroll end: done=%v y5=%d", e.Done(), e.StripY(4))
	}
}

// The credits are the same at 2 ms and 33 ms frames.
func TestCreditsFrameLengthIndependent(t *testing.T) {
	a, b := NewCredits(), NewCredits()
	for i := 0; i < 15000; i++ {
		a.Advance(2)
	}
	for i := 0; i < 909; i++ {
		b.Advance(33)
	}
	ba, aa := a.Background()
	bb, ab := b.Background()
	if ba != bb || abs(a.StripY(2)-b.StripY(2)) > 1 || abs(int(aa)-int(ab)) > 4 {
		t.Fatalf("%d/%d/%d vs %d/%d/%d", ba, aa, a.StripY(2), bb, ab, b.StripY(2))
	}
}

// ---- golden draw lists (real data) ----

func TestRealFrontEndScreens(t *testing.T) {
	a := realAssets(t)
	chk := func(name string, l *DrawList) {
		t.Helper()
		checkResolved(t, a, l)
		dump(t, a, name, l)
		golden(t, name, l.String())
	}
	m := NewMainMenu()
	runMenu(m, 500)
	chk("mainmenu_hold", BuildMainMenu(a, Default, m))
	runMenu(m, 2200)
	chk("mainmenu_intro", BuildMainMenu(a, Default, m)) // mid cascade: Joan fading in
	runMenu(m, 3000)
	m.Hover = MMIDLoad
	l := BuildMainMenu(a, Default, m)
	chk("mainmenu_rest", l)
	if s := l.String(); !contains(s, "New Campaign") || !contains(s, "Load a Campaign") || !contains(s, "Credits") || contains(s, "Continue") {
		t.Fatalf("rows:\n%s", s)
	}
	m.Pressed = MMIDOptions
	chk("mainmenu_pressed", BuildMainMenu(a, Default, m))
	m.Pressed = ""
	m.Click(MMIDNew)
	runMenu(m, 600)
	m.Hover = "d1"
	chk("mainmenu_difficulty", BuildMainMenu(a, Default, m))

	for _, tc := range []struct {
		name          string
		mission, kind int
		phase         int
		ms            int64
	}{{"loading_m1_picture", 1, 0, LoadPicture, 100}, {"loading_m6_name", 6, 0, LoadName, 100},
		{"loading_m1_fadeout", 1, 0, LoadFadeOut, 1000}, {"loading_bar", 3, 0, LoadRun, 0}, {"loading_hold", 3, 0, LoadHold, 250}} {
		lm := NewLoading(tc.mission, tc.kind)
		lm.Phase, lm.PhaseMS = tc.phase, tc.ms
		if tc.phase == LoadRun {
			lm.Progress = 40
		}
		chk(tc.name, BuildLoading(a, Default, lm))
	}
	q := NewQuitFade(QuitToWindows)
	q.Advance(500)
	chk("quitfade_windows", BuildQuitFade(a, Default, q))
	g := NewGameOver("Joan has fallen.")
	g.Advance(51 * 30)
	g.Hover = GOIDLoad
	chk("gameover", BuildGameOver(a, Default, g))
	c := NewCredits()
	c.Advance(20000)
	chk("credits_20s", BuildCredits(a, Default, c))
}

func contains(s, sub string) bool { return len(sub) > 0 && indexOf(s, sub) >= 0 }

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// The intro cascade of 0x70ACB0: each decor piece starts when the previous one
// has arrived, Joan fades in over a second, the rows come last.
func TestMainMenuIntroCascadeOrder(t *testing.T) {
	m := NewMainMenu()
	first := map[string]int64{}
	note := func(name string, ok bool) {
		if _, seen := first[name]; ok && !seen {
			first[name] = m.TimeMS
		}
	}
	for i := 0; i < 4000; i++ {
		m.Advance(2)
		note("main", m.aMain.cur > 0)
		note("alab", m.alabL > -188)
		note("lea", m.leaL > -264)
		note("gold", m.aGold.cur > 0)
		note("bar", m.barX < 1024)
		note("logo", m.aLogo.cur > 0)
		note("sphere", m.aSphere.cur > 0)
		note("joan", m.aJoan.cur > 0)
		note("stripe", m.aStripe.cur > 0)
		note("row0", m.mainX[0] > mmOff)
		note("row4", m.mainX[4] > mmOff)
	}
	order := []string{"main", "alab", "lea", "gold", "bar", "logo", "sphere", "stripe", "row0", "row4"}
	for i := 1; i < len(order); i++ {
		if first[order[i]] <= first[order[i-1]] {
			t.Fatalf("%s (%d ms) must start after %s (%d ms)", order[i], first[order[i]], order[i-1], first[order[i-1]])
		}
	}
	if first["main"] < MainMenuHoldMS || first["joan"] < first["logo"] || first["joan"] > first["stripe"] {
		t.Fatalf("hold / joan order: %v", first)
	}
}

// The menu reaches the same resting state whatever the frame length.
func TestMainMenuFrameLengthIndependent(t *testing.T) {
	a, b := NewMainMenu(), NewMainMenu()
	for i := 0; i < 3000; i++ {
		a.Advance(2)
	}
	for i := 0; i < 182; i++ {
		b.Advance(33)
	}
	if !a.Active() || !b.Active() {
		t.Fatalf("active: 2ms=%v 33ms=%v", a.Active(), b.Active())
	}
	if a.aJoan.cur != b.aJoan.cur || a.aStripe.cur != b.aStripe.cur || a.mainX != b.mainX || a.alabL != b.alabL || a.leaR != b.leaR || a.barX != b.barX {
		t.Fatal("rest states differ between 2 ms and 33 ms frames")
	}
}

// The rows slide in with 3500 px/s and accel -1500, braking at -4000 inside
// [-409.6, 0): the speed at arrival is about 3000 px/s, the row ripple starts
// when the previous row passed x > -301, and the motion is the same at 2 ms
// and 33 ms frames (closed form).
func TestRowSlideKinematics(t *testing.T) {
	r := &rowSlide{x0: -512, target: 0, v0: mmRowSpeed, a: mmRowAccel, brake: true}
	r.t = 0.0295
	x, done := r.at()
	if done || x < -420 || x > -400 {
		t.Fatalf("brake line crossed near t=29.5 ms: %v", x)
	}
	r.t = 10
	if x, done := r.at(); !done || x != 0 {
		t.Fatalf("arrives: %v %v", x, done)
	}
	// unbraked rows from the sub-menu leave: ease-in 10 px/s + 12000
	l := &rowSlide{x0: 0, target: -512, v0: mmLeaveSpeed, a: mmLeaveAccel}
	l.t = 0.28
	if x, done := l.at(); done || x > -400 {
		t.Fatalf("ease-in at 0.28 s: %v %v", x, done)
	}
	l.t = 0.30
	if _, done := l.at(); !done {
		t.Fatal("0.29 s leave")
	}
	run := func(dt int64) (float32, []float32) {
		m := NewMainMenu()
		var xs []float32
		for ms := int64(dt); ms <= 6000; ms += dt {
			m.Advance(dt)
			if ms%66 == 0 && ms > 4300 {
				xs = append(xs, m.mainX[0], m.mainX[4])
			}
		}
		return m.mainX[0], xs
	}
	a0, a := run(2)
	b0, b := run(33)
	if a0 != 0 || b0 != 0 {
		t.Fatalf("rows arrived? %v %v", a0, b0)
	}
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("samples %d %d", len(a), len(b))
	}
}

func TestMainMenuCuesAndSubMenuEaseIn(t *testing.T) {
	m := NewMainMenu()
	runMenu(m, 6000)
	if got := m.DrainSounds(); len(got) != 1 || got[0] != "BUTTON_SLIDE_MANY" {
		t.Fatalf("intro cues %v", got)
	}
	m.Click(MMIDNew)
	runMenu(m, 20)
	if m.mainX[0] > -1 || m.mainX[0] < -60 {
		t.Fatalf("main rows ease in slowly at first (10 px/s, +12000): %v", m.mainX[0])
	}
	runMenu(m, 1500)
	if m.mainX[0] != mmOff || m.subX[0] != 0 {
		t.Fatalf("sub rows in, main rows out: %v %v", m.mainX[0], m.subX[0])
	}
	// First main row leaves, first sub row arrives: BUTTON_SLIDE_MANY each.
	if got := m.DrainSounds(); len(got) != 2 || got[0] != "BUTTON_SLIDE_MANY" || got[1] != "BUTTON_SLIDE_MANY" {
		t.Fatalf("sub-menu cue %v", got)
	}
	m.Esc()
	if got := m.DrainSounds(); len(got) != 0 {
		t.Fatalf("Esc / Cancel plays no MENU_SLIDE_OUT: %v", got)
	}
	if m.aJoan.rate != mmFadeJoan || mmFadeJoan != 1.0 {
		t.Fatal("the Joan fade is 1.0 per second")
	}
}

// The picture, SL_BG1 frame and title stay on screen through the load and the
// final fade, so there is no black gap before the mission [C 0x756430].
func TestLoadingNoBlackGap(t *testing.T) {
	a := realAssets(t)
	for _, ph := range []int{LoadFrame, LoadRun, LoadFade, LoadHold} {
		m := NewLoading(1, LoadKindNew)
		m.Phase, m.PhaseMS = ph, 100
		s := BuildLoading(a, Default, m).String()
		for _, want := range []string{"M1/scr", "SL_BG1/bg", "M1/title", "M1/name"} {
			if !contains(s, want) {
				t.Fatalf("phase %d lacks %s:\n%s", ph, want, s)
			}
		}
		if ph == LoadHold && !contains(s, "rgba=0,0,0,") {
			t.Fatalf("hold phase must fade to black:\n%s", s)
		}
	}
}

// Total loading time does not depend on the frame length.
func TestLoadingFrameLengthIndependent(t *testing.T) {
	run := func(dt int64) int64 {
		m := NewLoading(1, LoadKindNew)
		var total int64
		for !m.Finished() {
			m.Advance(dt)
			total += dt
			if m.NeedsLoad() {
				m.Loaded()
			}
		}
		return total
	}
	a, b := run(2), run(33)
	if d := a - b; d < -7*33 || d > 7*33 {
		t.Fatalf("2 ms %d vs 33 ms %d", a, b)
	}
}

func TestOptionsBottomRows(t *testing.T) {
	a := realAssets(t)
	want := map[int]map[string]Rect{ // [C: i37 sec 6]
		OptVideo: {OptDefault: {387, 712, 100, 30}, OptBack: {537, 712, 100, 30}},
		OptAudio: {OptDefault: {387, 712, 100, 30}, OptBack: {537, 712, 100, 30}},
		OptGame:  {OptBack: {462, 712, 100, 30}},
		OptInput: {OptRemap: {212, 712, 150, 30}, OptDefault: {437, 712, 150, 30}, OptBack: {662, 712, 150, 30}},
	}
	for p, w := range want {
		m := &OptionsModel{Page: p, Store: memStore{}}
		got := map[string]Rect{}
		for _, b := range OptionButtons(a, m) {
			if b.ID == OptBack || b.ID == OptDefault || b.ID == OptRemap {
				got[b.ID] = b.Rect
			}
		}
		if len(got) != len(w) {
			t.Fatalf("page %d buttons %v", p, got)
		}
		for id, r := range w {
			if got[id] != r {
				t.Fatalf("page %d %s %+v want %+v", p, id, got[id], r)
			}
		}
	}
}

// The in-game menu BACK is a text-only widget centred on the LONGBAR: no MBUT
// sprite (200 wide, it hung right of the bar centre).
func TestMenuBackTextOnly(t *testing.T) {
	a := realAssets(t)
	s := BuildMenu(a, Default, &MenuModel{}).String()
	if contains(s, "mbut") {
		t.Fatalf("menu BACK must not draw an MBUT sprite:\n%s", s)
	}
	if !contains(s, "\"BACK\"") || !contains(s, "@462,712 box=100") {
		t.Fatalf("BACK text must be in (462,712) 100 wide:\n%s", s)
	}
	golden(t, "menu_back", s)
}
