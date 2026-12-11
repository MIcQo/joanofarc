package ui

import "image/color"

// Shared pieces of the modal screens of the second M11 slice (mission brief,
// victory and debrief, buy, letter, ingame menu, options, save/load) and the
// RTS cursor. Geometry is from docs/ghidra/h5-ui.md sec 6 and
// docs/ghidra/i2-map-rts-ui.md sec 3; every value that was not recovered is a
// named constant with an [H] comment.

// Sprite tables of the screens.
const (
	TableObjMenu  = "OBJMENU"
	TableDebrief  = "DEBRIEF"
	TableVict     = "VICT"
	TableBuy      = "BUY"
	TableLetter   = "LETTER"
	TableCommon   = "COMMELE"
	TableIGameMnu = "IGAMEMNU"
	TableIngameB  = "INGAME_B"
	TableOptMenu  = "OPTMENU"
	TableOptMenuB = "OPTMENUB"
	TableSaveMenu = "SAVEMENU"
	TableGPopup   = "GPOPUP"
	TableQuit     = "QUIT"
	TableRTSIcon  = "RTSICON"
)

// Fonts of the screens. i9 resolved only the HUD, card, log and dialog fonts;
// the menu fonts below are [H] picked from the registry by size and by the
// sprite heights (the call sites keep the font object in ECX behind a pointer
// the disassembly cannot follow). Buy uses the two fonts that were read at the
// call sites (0x6C3884 / 0x6C432D).
const (
	FontScreenTitle  = "Goudy_bold_24"     // [H] page titles
	FontScreenLabel  = "Goudy_bold_18"     // [H] buttons, bars, headings
	FontScreenBody   = "Goudy14(22) white" // [H] running text (brief, letter, results)
	FontScreenSmall  = "Goudy12(18) inner emboss"
	FontScreenNumber = "18pt dark numbers" // [H] result numbers
	// FontDebriefNumber is the debrief statistics page (0x72A620) value font: it has
	// letters and ":" for TimeText and "(rewarded)" (i9 1.3, 0xA56E30).
	FontDebriefNumber = "goudy_bold_italic_18"
	FontBuyGold       = "24pt large numbers gold"
	FontBuyItem       = "Goudy12(18) inner emboss" // [C] 0x6C3884 / 0x6C43BD

	// i22 addenda B/C [C]: generic_message body (0x6D2330), generic_popup OK /
	// Cancel labels (0x6D3940, white tint) and the goal-counter (kill) panel
	// (0x6DF180, English install, white, box (500,y+4)-(592,y+28)).
	FontGenericMessage = "Goudy12(18) yellow"
	FontPopupButton    = "Goudy14(22) white"
	FontKillCounter    = "Celtic 10pt English"
)

// Button is one clickable rectangle of a screen. Hit tests run against the
// same list the draw code is built from, so drawing and input cannot drift.
type Button struct {
	ID       string
	Rect     Rect
	Label    string
	Disabled bool
}

// HitButton returns the id of the topmost enabled button under the point
// (later entries are drawn on top).
func HitButton(bs []Button, x, y float32) (string, bool) {
	for i := len(bs) - 1; i >= 0; i-- {
		if !bs[i].Disabled && bs[i].Rect.Contains(x, y) {
			return bs[i].ID, true
		}
	}
	return "", false
}

// BtnState selects the sprite of a state-drawn button (_OT out, _OV over, _DW down).
type BtnState int

const (
	BtnOut BtnState = iota
	BtnOver
	BtnDown
)

func (s BtnState) suffix() string {
	switch s {
	case BtnOver:
		return "_ov"
	case BtnDown:
		return "_dw"
	}
	return "_ot"
}

// mbutton draws a MBUT button (200x24, COMMELE) with its label centred, and
// the MBUT_CON outline 4 px outside it while hovered (0x6E80B0).
func mbutton(out *DrawList, layer int, b Button, st BtnState) {
	out.Sprite(layer, TableCommon, "mbut"+st.suffix(), b.Rect.X, b.Rect.Y)
	if st != BtnOut {
		out.Sprite(layer, TableCommon, "mbut_con", b.Rect.X-4, b.Rect.Y-4)
	}
	out.BoxText(layer, FontScreenLabel, b.Label, b.Rect.X, b.Rect.Y, b.Rect.X+b.Rect.W-1, b.Rect.Y+b.Rect.H-1, White)
}

// stateOf maps the hover/press ids of a screen to a button state.
func stateOf(id, hover string, pressed bool) BtnState {
	switch {
	case id != hover:
		return BtnOut
	case pressed:
		return BtnDown
	}
	return BtnOver
}

// Fill colours of the [H] stand-ins for art that is not extracted.
var (
	dimBack   = color.NRGBA{0, 0, 0, 150} // world dim behind a popup
	selRow    = color.NRGBA{200, 170, 80, 70}
	popupBack = color.NRGBA{20, 16, 10, 235}
	letterInk = color.NRGBA{0, 0, 0, 0xBB} // [H] dark ink on the parchment, as the message log pages (i9 Q1.2)
)

// BoxTextLeft draws left-aligned text clipped to a w px wide box starting at
// (x, y) [H helper for list rows].
func (l *DrawList) BoxTextLeft(layer int, font, text string, x, y, w int) {
	l.TextBoxEx(layer, font, text, x, y+3, w, AlignLeft, White, 0, 0)
}
