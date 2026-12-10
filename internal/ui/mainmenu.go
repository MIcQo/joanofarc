package ui

import (
	"image/color"
	"strconv"
)

// Main menu (mode 3: widgets built by 0x709090, input 0x70A370, state machine
// 0x70ACB0, slide-out 0x70D670) [C docs/ghidra/i15-frontend.md Q6, g8-ui.md
// "Main menu"]. Five text rows (New Campaign, Load a Campaign, Options,
// Credits, Quit; MAINMENU rows 1, 2, 3, 11, 4) slide in from x = -512 after a
// 1000 ms hold; New Campaign swaps them for the difficulty sub-menu (rows 5..9:
// EASY, NORMAL, HARD, VERY HARD, CANCEL; Esc = CANCEL). There is no Continue
// entry. The decor sprites of table MENU1024 slide in with the speeds read in
// 0x70ACB0 [C]; which sprite each speed belongs to follows the SLIDE target
// pairs (alab 0 / 836, lea 0 / 760, logo_bar (0,16)) [S]; the two title sprites
// at (288,26) and (-45,150) are unresolved raw data (DAT_009dd9fc/009dec18):
// "logo" at (288,26) is [H] and the second one is not drawn.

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
	mmAlabSpeed    = 1200.0 // alab_l / alab_r
	mmLeaSpeed     = 1600.0 // lea_l / lea_r
	mmBarSpeed     = 7680.0 // logo_bar
	mmRowStaggerMS = 44     // [H] same step as the ingame menu rows
	mmOff          = -512.0
)

// Geometry [C].
const (
	mmMainX, mmMainW, mmMainH      = 0, 512, 72
	mmMainY0, mmMainPitch          = 224, 76
	mmSubW, mmSubH                 = 512, 48
	mmSubY0, mmSubPitch            = 224, 52
	mmVersionY                     = 744 // [H] drawn over the stripe at (240,744)
	FontMenuMain, FontMenuSub      = "Goudy_bold_24", "Goudy_bold_20"
	menuHoverR, menuHoverG, menuHB = 255, 214, 96 // [H] hover tint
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
	Leaving        bool // a choice was made, the groups slide out
	Hover, Pressed string

	// Slid positions (x; y is fixed per row).
	alabL, alabR, leaL, leaR, barX float32
	mainX, subX                    [5]float32
	sentIn                         bool // the slide-in cue fired (MENU_SLIDE_IN)
	pending                        MainMenuResult
	finished                       bool
}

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

// Active reports whether the rows can be clicked: slid in, nothing leaving.
func (m *MainMenuModel) Active() bool {
	if m.Leaving || m.TimeMS < MainMenuHoldMS {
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

// Advance moves the menu by dtMS. It returns the choice once the slide-out of
// a New Campaign / Credits / Quit choice has finished (exactly once).
func (m *MainMenuModel) Advance(dtMS int64) MainMenuResult {
	m.TimeMS += dtMS
	if m.TimeMS < MainMenuHoldMS {
		return MainMenuResult{}
	}
	t := m.TimeMS - MainMenuHoldMS
	decor := func(cur *float32, rest, off float32, speed float64) {
		target := rest
		if m.Leaving {
			target = off
		}
		*cur = approach(*cur, target, speed, dtMS)
	}
	decor(&m.alabL, 0, -188, mmAlabSpeed)
	decor(&m.alabR, 836, 1024, mmAlabSpeed)
	decor(&m.leaL, 0, -264, mmLeaSpeed)
	decor(&m.leaR, 760, 1024, mmLeaSpeed)
	decor(&m.barX, 0, 1024, mmBarSpeed)
	for i := range m.mainX {
		mainT, subT := float32(0), float32(mmOff)
		switch {
		case m.Leaving:
			mainT = mmOff
		case m.Sub:
			mainT, subT = mmOff, 0
		}
		// the first slide-in staggers the main rows
		if !m.Sub && !m.Leaving && t < int64(mmRowStaggerMS*i) {
			continue
		}
		m.mainX[i] = approach(m.mainX[i], mainT, mmRowSpeed, dtMS)
		m.subX[i] = approach(m.subX[i], subT, mmRowSpeed, dtMS)
	}
	if m.Leaving && !m.finished && m.slidOut() {
		m.finished = true
		return m.pending
	}
	return MainMenuResult{}
}

func (m *MainMenuModel) slidOut() bool {
	if m.alabL != -188 || m.alabR != 1024 || m.leaL != -264 || m.leaR != 1024 || m.barX != 1024 {
		return false
	}
	for i := range m.mainX {
		if m.mainX[i] != mmOff || m.subX[i] != mmOff {
			return false
		}
	}
	return true
}

// Esc backs out of the sub-menu (the CANCEL row's hot key).
func (m *MainMenuModel) Esc() {
	if m.Active() && m.Sub {
		m.Sub = false
	}
}

// Click applies a click on a row. Load and Options act at once (their pages
// open over the menu); the others start the slide-out and report through
// Advance.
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
			m.Leaving, m.pending = true, MainMenuResult{Action: MMNewGame, Difficulty: d}
		}
		return MainMenuResult{}
	}
	switch id {
	case MMIDNew:
		m.Sub = true
	case MMIDLoad:
		return MainMenuResult{Action: MMLoad}
	case MMIDOptions:
		return MainMenuResult{Action: MMOptions}
	case MMIDCredits:
		m.Leaving, m.pending = true, MainMenuResult{Action: MMCredits}
	case MMIDQuit:
		m.Leaving, m.pending = true, MainMenuResult{Action: MMQuit}
	}
	return MainMenuResult{}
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

// BuildMainMenu is the mode 3 draw list: backdrop, decor, the two row groups at
// their slid positions and the version line.
func BuildMainMenu(a Assets, l Layout, m *MainMenuModel) *DrawList {
	out := &DrawList{}
	const tbl = "MENU1024"
	out.Sprite(1, tbl, "main", 0, 0)
	out.Sprite(1, tbl, "alab_l", int(m.alabL), 0)
	out.Sprite(1, tbl, "alab_r", int(m.alabR), 0)
	out.Sprite(1, tbl, "alab_s", 0, 0)
	out.Sprite(1, tbl, "gold_l", 45, 0)
	out.Sprite(1, tbl, "gold_r", 755, 0)
	out.Sprite(1, tbl, "lea_l", int(m.leaL), 0)
	out.Sprite(1, tbl, "lea_r", int(m.leaR), 0)
	out.Sprite(1, tbl, "sphere", 32, 0)
	out.Sprite(1, tbl, "stripe", 240, 744)
	out.Sprite(1, tbl, "logo_bar", int(m.barX), 16)
	out.Sprite(1, tbl, "logo", 288, 26) // [H] title A
	if v := a.String("MAINMENU", 10); v != "" {
		out.BoxText(1, FontScreenLabel, v, 0, mmVersionY-8, l.W-1, mmVersionY+12, White) // [H] 0x70A8B0 text box
	}
	row := func(font, id, text string, x, y, w, h int) {
		c := White
		if id != "" && (m.Hover == id) {
			c = color.NRGBA{menuHoverR, menuHoverG, menuHB, 255}
		}
		out.BoxText(2, font, text, x, y, x+w-1, y+h-1, c)
	}
	for i, r := range mmMain {
		if x := int(m.mainX[i]); x > int(mmOff) {
			row(FontMenuMain, r.id, a.String("MAINMENU", r.row), x, mmMainY0+mmMainPitch*i, mmMainW, mmMainH)
		}
	}
	for i, r := range mmSub {
		if x := int(m.subX[i]); x > int(mmOff) {
			row(FontMenuSub, r.id, a.String("MAINMENU", r.row), x, mmSubY0+mmSubPitch*i, mmSubW, mmSubH)
		}
	}
	return out
}
