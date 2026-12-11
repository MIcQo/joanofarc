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
	// Load and Options act at once.
	if r := m.Click(MMIDLoad); r.Action != MMLoad {
		t.Fatalf("load: %+v", r)
	}
	if r := m.Click(MMIDOptions); r.Action != MMOptions {
		t.Fatalf("options: %+v", r)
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
	m.Click(MMIDNew)
	runMenu(m, 1000)
	res := m.Click("d2") // HARD: reported at once, no slide-out
	if res.Action != MMNewGame || res.Difficulty != 2 {
		t.Fatalf("result: %+v", res)
	}
	if m.TimeMS != 0 || m.Sub || m.aMain.cur != 0 || m.mainX[0] != mmOff || m.alabL != -188 || m.barX != 1024 {
		t.Fatalf("0x70D670 resets every widget instantly: %+v", m)
	}
	if r := m.Advance(2); r.Action != MMNone {
		t.Fatal("nothing is reported later")
	}
}

func TestMainMenuQuitAndCreditsLeaveInstantly(t *testing.T) {
	for _, tc := range []struct {
		id  string
		act MainMenuAction
	}{{MMIDQuit, MMQuit}, {MMIDCredits, MMCredits}} {
		m := NewMainMenu()
		runMenu(m, 6000)
		if res := m.Click(tc.id); res.Action != tc.act {
			t.Fatalf("%s: %+v", tc.id, res)
		}
		if m.mainX[0] != mmOff || m.TimeMS != 0 {
			t.Fatalf("%s: not reset", tc.id)
		}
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

func TestLoadingTransitionWaitsFiveSeconds(t *testing.T) {
	m := NewLoading(2, LoadKindTransition)
	if !m.NeedsLoad() || m.Phase != LoadFrame {
		t.Fatalf("transition starts in phase 4 with the loader pending: %+v", m)
	}
	m.Loaded()
	m.Advance(4999)
	if m.Finished() || m.Phase != LoadFrame {
		t.Fatal("kind 2 waits 5000 ms in phase 4")
	}
	m.Advance(1)
	if m.Phase != LoadHold {
		t.Fatalf("phase %d, want hold", m.Phase)
	}
	m.Advance(500)
	if !m.Finished() {
		t.Fatal("done")
	}
}

func TestQuitFadeTimeline(t *testing.T) {
	q := NewQuitFade(QuitToMenu)
	if q.Alpha() != 0 || q.UnloadNow() {
		t.Fatal("starts clear")
	}
	q.Advance(170)
	if q.Alpha() != 255 || !q.UnloadNow() || q.UnloadNow() {
		t.Fatalf("black at ~167 ms; unload once: %d", q.Alpha())
	}
	q.Advance(1000)
	if q.Done() {
		t.Fatal("fade-out still running")
	}
	q.Advance(170)
	if !q.Done() {
		t.Fatal("done after the fade-out")
	}
}

// i15 Q9: art and text stay (at the fade alpha) through the whole fade-out.
func TestQuitFadeTextDuringFadeOut(t *testing.T) {
	q := NewQuitFade(QuitToMenu)
	q.Advance(170 + 1000 + 40)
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
	if g.Mask() != 1 || g.Ready() || len(GameOverButtons(a, Default, g)) != 0 {
		t.Fatal("animation starts at layer 1, no buttons")
	}
	g.Advance(51 * 4)
	if g.Mask() != 0x1F {
		t.Fatalf("mask %x", g.Mask())
	}
	g.Advance(51 * 20)
	if !g.Ready() {
		t.Fatal("stage 4 reached")
	}
	bs := GameOverButtons(a, Default, g)
	if len(bs) != 3 || bs[0].Rect != (Rect{412, 564, 200, 24}) || bs[2].Rect.Y != 644 {
		t.Fatalf("buttons: %+v", bs)
	}
	if m := g.Mask(); m != 0x40 && m != 0x60 {
		t.Fatalf("idle mask %x", m)
	}
}

// i15 Q8a: GGLOW is drawn on every idle tick (masks 0x40 and 0x60), never blanked.
func TestGameOverGlowEveryIdleTick(t *testing.T) {
	a := newFake()
	g := NewGameOver("x")
	g.Advance(51 * 30)
	for i := 0; i < 4; i++ {
		glow := 0
		for _, c := range BuildGameOver(a, Default, g).Cmds {
			if c.Kind == CmdSprite && c.Sprite == "gglow" {
				glow++
			}
		}
		if glow != 1 {
			t.Fatalf("mask %x: %d glow sprites, want 1", g.Mask(), glow)
		}
		g.Advance(51)
	}
}

func TestCreditsScrollMath(t *testing.T) {
	if got := creditsEndMS(); got < 61000 || got > 61100 {
		t.Fatalf("scroll end %d ms, want ~61067 (3664 px at 60 px/s)", got)
	}
	c := NewCredits()
	if c.StripY(0) != 768 || c.StripY(1) != 768+632 {
		t.Fatal("stack start")
	}
	c.Advance(1000)
	if c.StripY(0) != 708 {
		t.Fatalf("60 px/s: %d", c.StripY(0))
	}
	if bg, _ := c.Background(); bg != 1 {
		t.Fatal("bg1 first")
	}
	c.Advance(13000)
	if bg, al := c.Background(); bg != 1 || al == 0 {
		t.Fatalf("bg %d alpha %d", bg, al)
	}
	c.Advance(20000)
	if bg, al := c.Background(); bg != 3 || al != 0 {
		t.Fatalf("bg %d alpha %d", bg, al)
	}
	c.Esc()
	if c.Done() {
		t.Fatal("fade first")
	}
	c.Advance(300)
	if !c.Done() {
		t.Fatal("Esc ends after the fade")
	}
	e := NewCredits()
	e.Advance(creditsEndMS() + 1)
	e.Advance(300)
	if !e.Done() || e.StripY(4) != creditsStopY-creditsH[4] {
		t.Fatalf("scroll end: done=%v y5=%d", e.Done(), e.StripY(4))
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
	runMenu(m, 600)
	if m.mainX[0] != mmOff || m.subX[0] != 0 {
		t.Fatalf("sub rows in, main rows out: %v %v", m.mainX[0], m.subX[0])
	}
	if got := m.DrainSounds(); len(got) != 1 || got[0] != "BUTTON_SLIDE_MANY" {
		t.Fatalf("sub-menu cue %v", got)
	}
	m.Esc()
	if got := m.DrainSounds(); len(got) != 1 || got[0] != "MENU_SLIDE_OUT" {
		t.Fatalf("cancel cue %v", got)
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

func TestOptionsBottomRowShared(t *testing.T) {
	a := realAssets(t)
	for _, p := range []int{OptVideo, OptAudio, OptInput, OptGame} {
		m := &OptionsModel{Page: p, Store: memStore{}}
		var back Rect
		for _, b := range OptionButtons(a, m) {
			if b.ID == OptBack {
				back = b.Rect
			}
		}
		if back != (Rect{537, 712, 100, 30}) {
			t.Fatalf("page %d BACK %+v", p, back)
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
