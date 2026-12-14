package ui

import (
	"image/color"
	"math"
	"strconv"
)

// Main menu (mode 3: widgets built by 0x709090, input 0x70A370, state machine
// 0x70ACB0, draw 0x70A8B0, slide-out 0x70D670) [C docs/ghidra/i15-frontend.md
// Q6, g8-ui.md "Main menu"; draw order, button sprites and the intro cascade
// read from 0x70A8B0 / 0x707e30 / 0x708760 / 0x70ACB0]. Five rows (New
// Campaign, Load a Campaign, Options, Credits, Quit; MAINMENU rows 1, 2, 3,
// 11, 4) slide in from x = -512 once the decor has faded in; New Campaign
// swaps them for the difficulty sub-menu (rows 5..9: EASY, NORMAL, HARD, VERY
// HARD, CANCEL; Esc = CANCEL). There is no Continue entry. A click only sets a
// pending choice [C i41 2.3, 0x70ACB0]: the rows leave first (chained, -512),
// then Load / Options fade Joan and the stripe and are reported with the decor
// kept (PageClosed brings everything back), Credits and a difficulty choice
// run the intro cascade backwards and are reported once the backdrop is gone,
// Quit is reported as soon as the rows are gone. Reporting is the Advance
// result; Click returns nothing. The final reset is 0x70D670.
//
// Each row is the bar sprite of table MENU_B (main rows L_OT / L_OV / L_DW +
// L_MARK studs, sub rows M_OT / M_OV / M_DW + M_LA / M_RA arrows) with the
// text on top: black normally, white on hover / pressed (pressed shifts the
// text by (1,1)). The decor of table MENU1024 is drawn in the original order
// main, sphere, joan, lea, gold, [pages], logo_bar, logo, rows, alab_s, alab_l,
// alab_r, stripe, then the MAINMENU|10 line in a box over the stripe.

// MainMenuAction is what the menu asks the engine to do once it is finished.
type MainMenuAction int

const (
	MMNone MainMenuAction = iota
	MMNewGame
	MMLoad
	MMOptions
	MMCredits
	MMQuit
)

// Timing and speeds [C 0x70ACB0 constants].
const (
	MainMenuHoldMS = 1000 // +0x342A intro delay
	mmRowSpeed     = 3500.0
	mmRowAccel     = -1500.0 // main / sub rows sliding in
	mmRowBrake     = -4000.0 // accel overwritten once x is in [-409.6, 0)
	mmRowBrakeX    = -409.6  // 0x9DEC80
	mmLeaveSpeed   = 10.0    // the ease-in of the rows sent back to x = -512
	mmLeaveAccel   = 12000.0 // 0x463B8000
	mmAlabSpeed    = 1200.0  // alab_l / alab_r
	mmLeaSpeed     = 1600.0  // lea_l / lea_r
	mmBarSpeed     = 7680.0  // logo_bar
	mmRowNextX     = -301    // [C 0x70ACB0] the next row starts once this one passed x > -0x12D
	mmOff          = -512.0
)

// Geometry [C].
const (
	mmMainW, mmMainH          = 512, 72
	mmMainY0, mmMainPitch     = 224, 76
	mmSubW, mmSubH            = 512, 48
	mmSubY0, mmSubPitch       = 224, 52
	mmStripeX, mmStripeY      = 240, 744
	mmFooterY1, mmFooterY2    = 743, 763 // [C 0x70A8B0] BOX (0, stripe.y2-8)-(0x400, stripe.y2+12), stripe.y2 = 751
	FontMenuMain, FontMenuSub = "Goudy_bold_24", "Goudy_bold_20"
	fontMenuFooter            = "Goudy12 Bold Black" // 0xA5D3C8 [C 0x70A8B0 ECX]
	tblMenuBtn                = "MENU_B"
	tblMenu                   = "MENU1024"
)

// Fade-in rates in alpha per second [C 0x70ACB0 / 0x61F1B0 arguments].
const (
	mmFadeMain  = 3.0
	mmFadeDecor = 4.0
	mmFadeJoan  = 1.0
	mmFadeStrip = 2.0
)

// Button ids.
const (
	MMIDNew     = "new"
	MMIDLoad    = "load"
	MMIDOptions = "options"
	MMIDCredits = "credits"
	MMIDQuit    = "quit"
	MMIDCancel  = "cancel"
)

// mmMain is the top-down order of the main group: id and MAINMENU row.
var mmMain = [5]struct {
	id  string
	row int
	act MainMenuAction
}{
	{MMIDNew, 1, MMNewGame}, {MMIDLoad, 2, MMLoad}, {MMIDOptions, 3, MMOptions},
	{MMIDCredits, 11, MMCredits}, {MMIDQuit, 4, MMQuit},
}

// mmSub is the sub-menu: id (difficulty ids are "d0".."d3") and MAINMENU row.
var mmSub = [5]struct {
	id  string
	row int
}{{"d0", 5}, {"d1", 6}, {"d2", 7}, {"d3", 8}, {MMIDCancel, 9}}

// MainMenuResult is the finished choice.
type MainMenuResult struct {
	Action     MainMenuAction
	Difficulty int // MMNewGame: DAT_00A57FC2 = 0..3
}

// MainMenuModel is the menu state; all movement is advanced by Advance with
// the frame's dt, so a synthetic clock reproduces it exactly.
type MainMenuModel struct {
	TimeMS         int64
	Sub            bool // the difficulty rows are up
	Hover, Pressed string
	// Sounds are the cues raised since the last DrainSounds: MENU_SLIDE_IN,
	// BUTTON_SLIDE_MANY (rows and sub rows start), MENU_SLIDE_OUT (difficulty step).
	Sounds []string

	// Slid positions (x; y is fixed per row).
	alabL, alabR, leaL, leaR, barX float32
	mainX, subX                    [5]float32
	mainS, subS                    [5]*rowSlide
	// Alphas of the decor sprites, faded in one after the other by the intro
	// cascade (0 until their turn).
	aMain, aAlabS, aGold, aLogo, aSphere, aJoan, aStripe fade
	// Cascade steps already triggered.
	alabGo, leaGo, barGo bool
	rowGo                [5]bool
	sentIn               bool // the slide-in cue fired (MENU_SLIDE_IN)
	// Pending choice (+0x3415..+0x341C), the rows' chained leave flags and the
	// phase of the per-choice sequence.
	pend                MainMenuAction
	pendDiff            int
	leaveMain, leaveSub [5]bool
	fadingJoan, reverse bool
	waitPage            bool // Load / Options reported: waiting for PageClosed
}

// rowSlide is the animator of a menu row (0x61E020 with speed and accel):
// along the 1-D distance s = v0*t + a*t^2/2 until the target; rows sliding in
// switch the accel to -4000 once x is in [-409.6, 0). Closed form per piece, so
// it does not depend on the frame length.
type rowSlide struct {
	x0, target float64
	v0, a      float64
	brake      bool
	t          float64 // seconds since the start
}

// solveDist returns the smallest t >= 0 with v*t + a*t*t/2 = d (d >= 0), or
// ok = false when the motion stalls before covering d.
func solveDist(v, a, d float64) (float64, bool) {
	if d <= 0 {
		return 0, true
	}
	if a == 0 {
		return d / v, v > 0
	}
	disc := v*v + 2*a*d
	if disc < 0 {
		return 0, false
	}
	t := (-v + math.Sqrt(disc)) / a
	return t, t >= 0
}

// at is the position after the elapsed time and whether the target was reached.
func (r *rowSlide) at() (float64, bool) {
	dir := 1.0
	if r.target < r.x0 {
		dir = -1
	}
	dist := math.Abs(r.target - r.x0)
	type piece struct{ a, upto float64 }
	pieces := []piece{{r.a, dist}}
	if line := (mmRowBrakeX - r.x0) * dir; r.brake && line > 0 && line < dist {
		pieces = []piece{{r.a, line}, {mmRowBrake, dist}}
	}
	t, v, s0 := r.t, r.v0, 0.0
	for _, p := range pieces {
		tp, ok := solveDist(v, p.a, p.upto-s0)
		if !ok { // the speed runs out first: the row stops where it is
			tt := 0.0
			if p.a < 0 && v > 0 {
				tt = math.Min(t, -v/p.a)
			}
			return r.x0 + dir*(s0+v*tt+p.a*tt*tt/2), false
		}
		if t < tp {
			return r.x0 + dir*(s0+v*t+p.a*t*t/2), false
		}
		t -= tp
		v += p.a * tp
		s0 = p.upto
	}
	return r.target, true
}

// fade is an alpha moving to a target at rate per second.
type fade struct {
	cur, tgt float32
	rate     float64
}

func (f *fade) go1(rate float64) { f.tgt, f.rate = 1, rate }
func (f *fade) step(dtMS int64)  { f.cur = approach(f.cur, f.tgt, f.rate, dtMS) }

// NewMainMenu returns the menu in its start state (decor and rows off screen).
func NewMainMenu() *MainMenuModel {
	m := &MainMenuModel{alabL: -188, alabR: 1024, leaL: -264, leaR: 1024, barX: 1024}
	for i := range m.mainX {
		m.mainX[i], m.subX[i] = mmOff, mmOff
	}
	return m
}

// SlideInStarted reports (once) that the 1000 ms hold ended: the engine plays
// MENU_SLIDE_IN then.
func (m *MainMenuModel) SlideInStarted() bool {
	if m.sentIn || m.TimeMS < MainMenuHoldMS {
		return false
	}
	m.sentIn = true
	return true
}

func approach(cur, target float32, speed float64, dtMS int64) float32 {
	step := float32(speed * float64(dtMS) / 1000)
	switch {
	case cur < target:
		return min(cur+step, target)
	case cur > target:
		return max(cur-step, target)
	}
	return cur
}

// Active reports whether the rows can be clicked: slid in.
func (m *MainMenuModel) Active() bool {
	if m.TimeMS < MainMenuHoldMS || m.pend != MMNone {
		return false
	}
	xs := &m.mainX
	if m.Sub {
		xs = &m.subX
	}
	for _, x := range xs {
		if x != 0 {
			return false
		}
	}
	return true
}

// Advance moves the menu by dtMS. The return value is the finished choice, set
// once at the last step of its leave sequence (see the file comment).
func (m *MainMenuModel) Advance(dtMS int64) MainMenuResult {
	m.TimeMS += dtMS
	if m.TimeMS < MainMenuHoldMS {
		return MainMenuResult{}
	}
	if m.pend == MMNone {
		m.cascade() // the intro predicates run while no leave flag is set
	}
	decor := func(cur *float32, go1 bool, start, rest float32, speed float64) {
		target := start
		if go1 {
			target = rest
		}
		*cur = approach(*cur, target, speed, dtMS)
	}
	decor(&m.alabL, m.alabGo, -188, 0, mmAlabSpeed)
	decor(&m.alabR, m.alabGo, 1024, 836, mmAlabSpeed)
	decor(&m.leaL, m.leaGo, -264, 0, mmLeaSpeed)
	decor(&m.leaR, m.leaGo, 1024, 760, mmLeaSpeed)
	decor(&m.barX, m.barGo, 1024, 0, mmBarSpeed)
	for _, f := range []*fade{&m.aMain, &m.aAlabS, &m.aGold, &m.aLogo, &m.aSphere, &m.aJoan, &m.aStripe} {
		f.step(dtMS)
	}
	// The rows start one after the other once the stripe is up: row 0 when the
	// stripe alpha is 1, row i when row i-1 passed x > -301 [C 0x70ACB0].
	if !m.rowGo[0] && m.aStripe.cur == 1 && m.mainX[0] == mmOff {
		m.rowGo[0] = true
	}
	for i := 1; i < len(m.rowGo); i++ {
		if !m.rowGo[i] && m.rowGo[i-1] && m.mainX[i-1] > mmRowNextX {
			m.rowGo[i] = true
		}
	}
	// The outgoing group is sent back first, row by row, and the incoming group
	// slides in once every outgoing row has left (i22 section 2 sub-menu; i41
	// 2.3: first row when it rests at x 0, the next when the previous is at
	// x <= -51.2) [C: i37 11.2, shared bottom row at x == -512].
	mainGone, subGone := true, true
	for i := range m.mainX {
		mainGone = mainGone && m.mainX[i] == mmOff
		subGone = subGone && m.subX[i] == mmOff
	}
	mainWant, subWant := float32(0), float32(mmOff)
	if m.Sub {
		mainWant, subWant = mmOff, 0
	}
	if m.pend != MMNone {
		mainWant, subWant = mmOff, mmOff
	}
	if subWant == 0 && !mainGone {
		subWant = mmOff
	}
	if mainWant == 0 && !subGone {
		mainWant = mmOff
	}
	for i := range m.mainX {
		if m.rowGo[i] {
			m.driveRow(i, &m.mainX, &m.mainS[i], &m.leaveMain, mainWant, dtMS)
		}
		m.driveRow(i, &m.subX, &m.subS[i], &m.leaveSub, subWant, dtMS)
	}
	return m.pendStep(mainGone && (subGone || m.pend == MMNewGame))
}

// driveRow applies the chained leave gate and moves row i of a group.
func (m *MainMenuModel) driveRow(i int, xs *[5]float32, s **rowSlide, leave *[5]bool, want float32, dtMS int64) {
	if want == 0 {
		leave[i] = false
	} else if !leave[i] && xs[i] != mmOff {
		open := (i == 0 && xs[0] == 0) || (i > 0 && xs[i-1] <= -51.2)
		if open {
			leave[i] = true
		} else { // keep the running slide-in, otherwise stay
			want = xs[i]
			if *s != nil {
				want = float32((*s).target)
			}
		}
	}
	m.slideRow(i, &xs[i], s, want, dtMS)
}

// pendStep is the per-choice sequence of 0x70ACB0 once the rows are gone.
func (m *MainMenuModel) pendStep(rowsGone bool) MainMenuResult {
	if m.pend == MMNone || !rowsGone || m.waitPage {
		return MainMenuResult{}
	}
	switch m.pend {
	case MMQuit:
		return m.leave(MainMenuResult{Action: MMQuit})
	case MMLoad, MMOptions:
		if !m.fadingJoan {
			if m.aJoan.cur == 1 && m.aJoan.tgt == 1 {
				m.fadingJoan = true
				m.aJoan.tgt, m.aJoan.rate = 0, mmFadeDecor
				m.aStripe.tgt, m.aStripe.rate = 0, mmFadeDecor
			}
		} else if m.aJoan.cur == 0 {
			m.waitPage = true
			return MainMenuResult{Action: m.pend}
		}
	case MMCredits, MMNewGame:
		if !m.fadingJoan {
			if m.pend == MMCredits {
				if m.aJoan.cur == 1 && m.aJoan.tgt == 1 {
					m.fadingJoan = true
					m.aJoan.tgt, m.aJoan.rate = 0, mmFadeDecor
					m.aStripe.tgt, m.aStripe.rate = 0, mmFadeDecor
				}
			} else if m.subX[3] == mmOff && m.aStripe.cur == 1 && m.aJoan.cur == 1 && m.aJoan.tgt == 1 {
				m.fadingJoan = true
				m.aStripe.tgt, m.aStripe.rate = 0, mmFadeDecor
				m.aJoan.tgt, m.aJoan.rate = 0, mmFadeJoan
				m.Sounds = append(m.Sounds, "MENU_SLIDE_OUT")
			}
			return MainMenuResult{}
		}
		m.reverseCascade()
		if m.aMain.cur == 0 && m.aMain.tgt == 0 {
			return m.leave(MainMenuResult{Action: m.pend, Difficulty: m.pendDiff})
		}
	}
	return MainMenuResult{}
}

// reverseCascade is the intro chain backwards (i41 2.3), each step firing in
// the first frame its predicate holds.
func (m *MainMenuModel) reverseCascade() {
	out := func(f *fade) { f.tgt, f.rate = 0, mmFadeDecor }
	if m.aStripe.cur == 0 && m.aJoan.cur < 0.3 && m.aSphere.cur == 1 {
		out(&m.aSphere)
	}
	if m.aSphere.cur == 0 && m.aLogo.cur == 1 {
		out(&m.aLogo)
	}
	if m.aLogo.cur == 0 && m.barX == 0 {
		m.barGo = false
	}
	if m.barX == 1024 && m.aGold.cur == 1 {
		out(&m.aGold)
	}
	if m.aGold.cur == 0 && m.aAlabS.cur == 1 {
		m.leaGo = false
		out(&m.aAlabS)
	}
	if m.leaL == -264 && m.leaR == 1024 && m.aAlabS.cur == 0 && m.alabL == 0 {
		m.alabGo = false
	}
	if m.alabL == -188 && m.alabR == 1024 && m.aMain.cur == 1 {
		out(&m.aMain)
	}
}

// PageClosed is called when the Load / Options page opened by the menu has
// closed: the pending flags clear and the intro predicates fade Joan and the
// stripe back in and return the rows.
func (m *MainMenuModel) PageClosed() {
	if !m.waitPage {
		return
	}
	m.pend, m.waitPage, m.fadingJoan = MMNone, false, false
	m.rowGo = [5]bool{}
}

// slideRow moves one row toward target: a new target starts a slide at 3500 px/s
// with accel -1500 (-4000 inside [-409.6, 0)) when going in, or the ease-in
// (10 px/s, +12000) when going back to x = -512 [C 0x70ACB0 / 0x70B94A].
func (m *MainMenuModel) slideRow(i int, x *float32, s **rowSlide, target float32, dtMS int64) {
	if *s == nil || (*s).target != float64(target) {
		if *x == target {
			*s = nil
			return
		}
		sl := &rowSlide{x0: float64(*x), target: float64(target)}
		if target == 0 {
			sl.v0, sl.a, sl.brake = mmRowSpeed, mmRowAccel, true
		} else {
			sl.v0, sl.a = mmLeaveSpeed, mmLeaveAccel
		}
		if i == 0 {
			m.Sounds = append(m.Sounds, "BUTTON_SLIDE_MANY")
		}
		*s = sl
	}
	sl := *s
	sl.t += float64(dtMS) / 1000
	pos, done := sl.at()
	if done {
		*x = target
		return
	}
	*x = float32(math.Trunc(pos))
}

// DrainSounds returns and clears the cues raised since the last call.
func (m *MainMenuModel) DrainSounds() []string {
	s := m.Sounds
	m.Sounds = nil
	return s
}

// cascade is the intro chain of 0x70ACB0: each decor piece starts when the
// previous one has arrived.
func (m *MainMenuModel) cascade() {
	if m.aMain.cur == 0 && m.aMain.tgt == 0 {
		m.aMain.go1(mmFadeMain)
	}
	if m.aMain.cur == 1 && m.alabL == -188 {
		m.alabGo = true
	}
	alabDone := m.alabL == 0 && m.alabR == 836
	if alabDone && m.leaL == -264 {
		m.leaGo = true
	}
	if alabDone && m.aAlabS.cur == 0 {
		m.aAlabS.go1(mmFadeDecor)
	}
	if m.leaL == 0 && m.leaR == 760 && m.aAlabS.cur == 1 && m.aGold.cur == 0 {
		m.aGold.go1(mmFadeDecor)
	}
	if m.aGold.cur == 1 && m.barX == 1024 {
		m.barGo = true
	}
	if m.barX == 0 && m.aLogo.cur == 0 {
		m.aLogo.go1(mmFadeDecor)
	}
	if m.aLogo.cur == 1 && m.aSphere.cur == 0 {
		m.aSphere.go1(mmFadeDecor)
	}
	if m.aLogo.cur == 1 && m.aJoan.cur == 0 {
		m.aJoan.go1(mmFadeJoan)
	}
	if m.aSphere.cur == 1 && m.aJoan.cur > 0.7 && m.aStripe.cur == 0 {
		m.aStripe.go1(mmFadeStrip)
	}
}

// Esc backs out of the sub-menu (the CANCEL row's hot key). No sound:
// MENU_SLIDE_OUT belongs to the difficulty step [C i41 2.3].
func (m *MainMenuModel) Esc() {
	if m.Active() && m.Sub {
		m.Sub = false
	}
}

// Click applies a click on a row. New Campaign opens the difficulty rows;
// every other choice only becomes the pending action, reported later by
// Advance. The returned value is always empty (kept for callers).
func (m *MainMenuModel) Click(id string) MainMenuResult {
	if !m.Active() {
		return MainMenuResult{}
	}
	if m.Sub {
		switch id {
		case MMIDCancel:
			m.Sub = false
		case "d0", "d1", "d2", "d3":
			d, _ := strconv.Atoi(id[1:])
			m.pend, m.pendDiff = MMNewGame, d
		}
		return MainMenuResult{}
	}
	switch id {
	case MMIDNew:
		m.Sub = true
	case MMIDLoad:
		m.pend = MMLoad
	case MMIDOptions:
		m.pend = MMOptions
	case MMIDCredits:
		m.pend = MMCredits
	case MMIDQuit:
		m.pend = MMQuit
	}
	return MainMenuResult{}
}

// leave is 0x70D670: every widget is teleported to its start position, the
// flags and the intro timer are cleared, then the mode changes.
func (m *MainMenuModel) leave(r MainMenuResult) MainMenuResult {
	*m = *NewMainMenu()
	return r
}

// MainMenuButtons are the hit rectangles of the visible group at its current
// position (none until the menu can be clicked).
func MainMenuButtons(a Assets, m *MainMenuModel) []Button {
	if !m.Active() {
		return nil
	}
	var bs []Button
	if m.Sub {
		for i, r := range mmSub {
			bs = append(bs, Button{ID: r.id, Rect: Rect{int(m.subX[i]), mmSubY0 + mmSubPitch*i, mmSubW, mmSubH}, Label: a.String("MAINMENU", r.row)})
		}
		return bs
	}
	for i, r := range mmMain {
		bs = append(bs, Button{ID: r.id, Rect: Rect{int(m.mainX[i]), mmMainY0 + mmMainPitch*i, mmMainW, mmMainH}, Label: a.String("MAINMENU", r.row)})
	}
	return bs
}

// BuildMainMenu is the mode 3 draw list in the order of 0x70A8B0: backdrop,
// sphere, Joan, the lea / gold frames, the logo bar and logo, the two row
// groups at their slid positions (bar sprite + text), the stone side pieces
// and stripe, and the MAINMENU|10 line over the stripe. All draws use layer 10.
func BuildMainMenu(a Assets, l Layout, m *MainMenuModel) *DrawList {
	out := &DrawList{}
	const layer = 10
	sprite := func(name string, x, y int, alpha float32) {
		if alpha <= 0 {
			return
		}
		if alpha >= 1 {
			out.Sprite(layer, tblMenu, name, x, y)
			return
		}
		out.SpriteTint(layer, tblMenu, name, x, y, color.NRGBA{255, 255, 255, uint8(alpha * 255)})
	}
	sprite("main", 0, 0, m.aMain.cur)
	sprite("sphere", 32, 0, m.aSphere.cur)
	sprite("joan", -45, 150, m.aJoan.cur) // [C 0x709090: DAT_009dec18 = "joan" at (-45,150)]
	sprite("lea_l", int(m.leaL), 0, 1)
	sprite("lea_r", int(m.leaR), 0, 1)
	sprite("gold_l", 45, 0, m.aGold.cur)
	sprite("gold_r", 755, 0, m.aGold.cur)
	sprite("logo_bar", int(m.barX), 16, 1)
	sprite("logo", 288, 26, m.aLogo.cur) // [C 0x709090: DAT_009dd9fc = "logo"]
	for i, r := range mmMain {
		if x := int(m.mainX[i]); x > int(mmOff) {
			m.row(a, out, layer, false, r.id, a.String("MAINMENU", r.row), x, mmMainY0+mmMainPitch*i)
		}
	}
	for i, r := range mmSub {
		if x := int(m.subX[i]); x > int(mmOff) {
			m.row(a, out, layer, true, r.id, a.String("MAINMENU", r.row), x, mmSubY0+mmSubPitch*i)
		}
	}
	sprite("alab_s", 0, 0, m.aAlabS.cur)
	sprite("alab_l", int(m.alabL), 0, 1)
	sprite("alab_r", int(m.alabR), 0, 1)
	sprite("stripe", mmStripeX, mmStripeY, m.aStripe.cur)
	if v := a.String("MAINMENU", 10); v != "" && m.aStripe.cur > 0 {
		c := color.NRGBA{0, 0, 0, uint8(m.aStripe.cur * 255)}
		out.BoxText(layer, fontMenuFooter, v, 0, mmFooterY1, 1024, mmFooterY2, c)
	}
	return out
}

// row draws one button of the main (sub = false, 0x707e30) or difficulty
// (sub = true, 0x708760) group at its slid x: the bar sprite for the state,
// the centred text and the stud / arrow marks.
func (m *MainMenuModel) row(a Assets, out *DrawList, layer int, sub bool, id, text string, x, y int) {
	pressed := id != "" && m.Pressed == id
	hover := id != "" && m.Hover == id
	pre, font, ty, my, markL, markR := "L_", FontMenuMain, 11, 12, "L_MARK", "L_MARK"
	if sub {
		pre, font, ty, my, markL, markR = "M_", FontMenuSub, 5, 14, "M_LA", "M_RA"
	}
	state := "OT"
	switch {
	case pressed:
		state = "DW"
	case hover:
		state = "OV"
	}
	out.Sprite(layer, tblMenuBtn, pre+state, x, y)
	if text == "" {
		return
	}
	tw := 0
	if f, err := a.Font(font); err == nil && f != nil {
		tw = MeasureText(f, text)
	}
	cx := x + mmMainW/2 // widget x1 + (x2 - x1) / 2, width 512
	tx, ty := cx-tw/2, y+ty
	col := color.NRGBA{0, 0, 0, 255}
	if pressed || hover {
		col = White
		if pressed {
			tx, ty = tx+1, ty+1 // pressed offset (1 * scale)
		}
		lx := cx - tw/2 - 40 // the marks do not move with the pressed nudge
		if sub {
			lx = cx - tw/2 - 73
		}
		rx := cx + tw/2
		out.Sprite(layer, tblMenuBtn, markL, lx, y+my)
		out.Sprite(layer, tblMenuBtn, markR, rx, y+my)
	}
	out.Text(layer, font, text, tx, ty, col)
}

// CheatRest is the 'S' cheat gate of 0x70A370: the rows rest (+0x341E == 0,
// set by 0x70ACB0 when the main or the sub row pair is at x 0) and no
// difficulty choice is pending (+0x3419..+0x341C).
func (m *MainMenuModel) CheatRest() bool {
	atRest := func(xs *[5]float32) bool {
		for _, x := range xs {
			if x != 0 {
				return false
			}
		}
		return true
	}
	return (atRest(&m.mainX) || atRest(&m.subX)) && m.pend != MMNewGame
}
