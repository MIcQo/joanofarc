package ui

import "image/color"

// game_over (ctor 0x6B6C10, show 0x6B8AF0, input 0x6B7D50, tick 0x6B7F20,
// draw 0x6B7160) [C docs/ghidra/i15-frontend.md Q8a, i37 sec 4]. Raised by the
// script command call_gameover_msg("text"). Three 200x24 text buttons at
// (ox+300, oy+480/520/560) of the centred 800x600 panel (ox,oy) = (112,84),
// shown at text stage 4. The tick is the 15-step 50 ms sequence shared with the
// victory screen (victSeq); the title layers are G100 rings stretched to
// 720..1080 px and no dim rectangle is drawn.

// Game-over buttons.
const (
	GOIDRestart = "restart"
	GOIDLoad    = "load"
	GOIDQuit    = "quit"
)

// goRings are the stretched G100 rectangles of bits 8/4/2/1 [C i37 4].
var goRings = [4]struct{ bit, w, h, alpha int }{{8, 720, 96, 0xCC}, {4, 840, 112, 0xB2}, {2, 960, 128, 0x99}, {1, 1080, 144, 0x7F}}

// GameOverModel is the interface state.
type GameOverModel struct {
	Text   string
	TimeMS int64
	Hover  string
	// Mission is the running mission (0 = none: no restart button). In mission 6
	// the restart reloads the autosave and is hidden unless that save exists
	// (Autosave) [C: i37 sec 4].
	Mission  int
	Autosave bool
}

// NewGameOver starts the intro animation for mission 1 (the engine sets Mission / Autosave).
func NewGameOver(text string) *GameOverModel {
	return &GameOverModel{Text: text, Mission: 1, Autosave: true}
}

// RestartShown is the row-480 rule: the mission is not 0, and mission 6 needs its autosave.
func (g *GameOverModel) RestartShown() bool {
	return g.Mission != 0 && (g.Mission != 6 || g.Autosave)
}

// Advance adds dtMS.
func (g *GameOverModel) Advance(dtMS int64) { g.TimeMS += dtMS }

// Mask is the +0x9E2 flash bit mask of the current tick.
func (g *GameOverModel) Mask() int { f, _ := seqAt(g.TimeMS); return f }

// Stage is +0x9E3, the text stage 0..4 [C: i37 sec 4].
func (g *GameOverModel) Stage() int { _, t := seqAt(g.TimeMS); return t }

// Ready reports that the buttons are shown and clickable (stage 4).
func (g *GameOverModel) Ready() bool { return g.Stage() == 4 }

func goOrigin(l Layout) (int, int) { return l.Center800() }

// GameOverButtons are the hit rectangles (none before stage 4).
func GameOverButtons(a Assets, l Layout, g *GameOverModel) []Button {
	if !g.Ready() {
		return nil
	}
	ox, oy := goOrigin(l)
	var bs []Button
	for i, id := range []string{GOIDRestart, GOIDLoad, GOIDQuit} {
		if i == 0 && !g.RestartShown() {
			continue
		}
		bs = append(bs, Button{ID: id, Rect: Rect{ox + 300, oy + 480 + 40*i, 200, 24}, Label: a.String("GAMEOVER", i+1)})
	}
	return bs
}

// BuildGameOver draws the overlay (0x6B7160, layer 2, bit tests).
func BuildGameOver(a Assets, l Layout, g *GameOverModel) *DrawList {
	out := &DrawList{}
	mask := g.Mask()
	white := func(al uint8) color.NRGBA { return color.NRGBA{255, 255, 255, al} }
	g50 := func() { out.Sprite(2, "GAMEOVER", "g50", (l.W-600)/2, (l.H-80)/2) }
	if mask&0x10 != 0 {
		g50()
	}
	for _, r := range goRings {
		if mask&r.bit != 0 {
			out.StretchTint(2, "GAMEOVER", "g100", (l.W-r.w)/2, (l.H-r.h)/2, r.w, r.h, white(uint8(r.alpha)))
		}
	}
	glow := func(al uint8) { // GGLOW 20 px up-left of G50, then G50
		out.SpriteTint(2, "GAMEOVER", "gglow", (l.W-600)/2-20, (l.H-80)/2-20, white(al))
		g50()
	}
	if mask&0x20 != 0 {
		glow(0x7F)
	}
	switch mask {
	case 0x40:
		glow(0xBF)
	case 0x60:
		glow(0xFF)
	}
	ox, oy := goOrigin(l)
	if g.Stage() != 0 && g.Text != "" { // white, full alpha: the computed fade is a dead store
		out.TextBoxEx(2, FontScreenResult, g.Text, ox+60, oy+366, 680, AlignCenter, White, 2, 0)
	}
	for _, b := range GameOverButtons(a, l, g) {
		// i28 Q4 (0x6B82D0): same font in every state; hover is the MBUT_MOT marks.
		out.BoxText(2, FontScreenBlack, b.Label, b.Rect.X, b.Rect.Y, b.Rect.X+b.Rect.W-1, b.Rect.Y+b.Rect.H-1, White)
	}
	return out
}
