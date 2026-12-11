package ui

import "strings"

// Letter interface (show_letter_interface -> i_letter.cpp, ctor 0x6E04C0, text
// loader 0x6E0B70, draw 0x6E05A0) [C]. The parchment is the LETTER "bg"
// sprite at ((W-628)/2, (H-742)/2); the seal is picked by the language of the
// item's description (English -> e_seal at (+52,+88), French -> f_seal at
// (+448,+556)); the text is ITEM_DES\<file> wrapped in the box
// (+60,+177)-(+560,+626), layer 6. The interface closes on a click, Enter,
// Space or Esc (the script's WAIT ends with it).

// Seal selects the wax seal.
type Seal int

const (
	SealNone Seal = iota
	SealEnglish
	SealFrench
)

// SealFor maps the item's description nation ("English" / "French") to a seal.
func SealFor(nation string) Seal {
	switch {
	case strings.EqualFold(nation, "English"):
		return SealEnglish
	case strings.EqualFold(nation, "French"):
		return SealFrench
	}
	return SealNone
}

// LetterModel is the letter to show.
type LetterModel struct {
	Text string
	Seal Seal
}

// Letter geometry [C].
const (
	letterPanelW, letterPanelH = 628, 742 // (W-628)/2, (H-742)/2
	letterTextX1, letterTextY1 = 0x3C, 0xB1
	letterTextX2               = 0x230
	letterTextGap              = 2 // WRAP spacing argument [S]
	letterESealX, letterESealY = 52, 88
	letterFSealX, letterFSealY = 448, 556
)

// FontLetter is the letter's text font (i28 Q4, 0x6E0795): Goudy12(18) black with a white tint; the call site keeps the font in
// ECX behind a pointer.
const FontLetter = FontScreenBlack

// BuildLetter draws the letter.
func BuildLetter(a Assets, l Layout, m *LetterModel) *DrawList {
	out := &DrawList{}
	x, y := (l.W-letterPanelW)/2, (l.H-letterPanelH)/2
	out.Sprite(6, TableLetter, "bg", x, y)
	switch m.Seal {
	case SealEnglish:
		out.Sprite(6, TableLetter, "e_seal", x+letterESealX, y+letterESealY)
	case SealFrench:
		out.Sprite(6, TableLetter, "f_seal", x+letterFSealX, y+letterFSealY)
	}
	out.TextBoxEx(6, FontLetter, m.Text, x+letterTextX1, y+letterTextY1, letterTextX2-letterTextX1+1, AlignLeft, White, letterTextGap, 0)
	return out
}
