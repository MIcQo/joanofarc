package ui

import (
	"strconv"
	"strings"
)

// Strategic command page (objective menu page 8; open 0x7365E0, input
// 0x736120, draw 0x735930, row labels 0x736520) [C: i41 sec 1.1]. Sixteen
// titles (OBJMENU 45..60), ten visible rows scrolled by up / down arrows
// (offset 0..6); a click opens the 611 x 468 frame with the title, a GOLDBAR,
// the text of DES\strategic_<n>.txt and the STRATEGY pictures ST<n>_<k>.

// Strategic page fonts and geometry.
const (
	TableStrategy      = "STRATEGY"
	FontStrategyTitle  = "Goudy_bold_20"
	FontStrategyBold   = "goudy_bold_14"   // /S
	FontStrategyNormal = "goudy_12"        // /T
	FontStrategyItalic = "goudy_italic_12" // /N

	StrategicEntries = 16
	strategicRows    = 10
	strategicMaxOff  = StrategicEntries - strategicRows // 6

	strategicFrameX, strategicFrameY = 388, 184
	strategicFrameW, strategicFrameH = 611, 468
	strategicTextX, strategicTextW   = 564, 954 - 564
	strategicTextY0                  = 284
	strategicPicX, strategicPicY0    = 432, 284
	strategicPicPitch                = 132
	strategicRowX, strategicRowY0    = 23, 220
	strategicRowW, strategicRowH     = 360, 40
	strategicUpX, strategicUpY       = 169, 194
	strategicDownX, strategicDownY   = 169, 620
)

// strategicPics is the picture count per entry (table 0x9DF500).
var strategicPics = [StrategicEntries]int{2, 2, 1, 1, 1, 2, 1, 2, 1, 2, 1, 1, 2, 2, 1, 1}

// Strategic button ids.
const (
	StrategicBack = "back"
	StrategicUp   = "up"
	StrategicDown = "down"
	strategicRow  = "srow" // "srow0".."srow9"
)

// StrategicModel is the page state.
type StrategicModel struct {
	Shift    int
	Offset   int // +0x219, 0..6
	Selected int // +0x21D, -1 none, else entry 0..15
	// Text is the selected entry's DES\strategic_<n>.txt (the caller reads it as latin-1).
	Text string
	// Keys are the key names of actions 0x17 (entry 0) and 0x30..0x33 (entry 1) of the active scheme.
	Keys           []string
	Hover, Pressed string
}

// NewStrategic opens the page: nothing selected, offset 0.
func NewStrategic(shift int) *StrategicModel { return &StrategicModel{Shift: shift, Selected: -1} }

// StrategicFile is the description file name of an entry (n = entry + 1).
func StrategicFile(entry int) string { return `DES\strategic_` + strconv.Itoa(entry+1) + ".txt" }

// StrategicButtons are the hit rectangles: the ten rows, the arrows (only
// while they can scroll) and BACK.
func StrategicButtons(a Assets, m *StrategicModel) []Button {
	sh := m.Shift
	var bs []Button
	for i := 0; i < strategicRows; i++ {
		bs = append(bs, Button{ID: strategicRow + strconv.Itoa(i), Rect: Rect{strategicRowX, strategicRowY0 + 40*i + sh, strategicRowW, strategicRowH}})
	}
	arrow := func(id, sprite string, x, y int) Button {
		w, h := 36, 28
		if r, ok := a.Sprite(TableCommon2, sprite); ok {
			w, h = r.Width, r.Height
		}
		return Button{ID: id, Rect: Rect{x, y + sh, w, h}}
	}
	if m.Offset > 0 {
		bs = append(bs, arrow(StrategicUp, "aw_u_ot", strategicUpX, strategicUpY))
	}
	if m.Offset < strategicMaxOff {
		bs = append(bs, arrow(StrategicDown, "aw_d_ot", strategicDownX, strategicDownY))
	}
	bs = append(bs, Button{ID: StrategicBack, Rect: Rect{briefBackX, briefBarBottomY + sh, 100, briefTabH}, Label: a.String("OBJMENU", 9)})
	return bs
}

// StrategicClick applies a click; it reports that the page should close
// (BACK). A row click selects entry row + offset; the caller then loads
// StrategicFile(Selected) into Text.
func StrategicClick(m *StrategicModel, id string) (closed bool) {
	switch {
	case id == StrategicBack:
		return true
	case id == StrategicUp:
		m.Offset = max(0, m.Offset-1)
	case id == StrategicDown:
		m.Offset = min(strategicMaxOff, m.Offset+1)
	case strings.HasPrefix(id, strategicRow):
		if i, err := strconv.Atoi(id[len(strategicRow):]); err == nil && i >= 0 && i < strategicRows {
			m.Selected = i + m.Offset
			m.Text = ""
		}
	}
	return false
}

// StrategicLine is one parsed line of a strategic text file.
type StrategicLine struct {
	Font  string // "" for a blank (~) line
	Text  string
	Blank bool
}

// ParseStrategic reads the markup of the text files: `~` = blank line, `/S`,
// `/T`, `/N` + text select goudy_bold_14, goudy_12, goudy_italic_12 (any other
// letter keeps the font, the text starts at index 2), every other line is
// ignored. keys fill %1s..%4s. The `_` highlight markers stay in the text:
// BuildStrategic draws it with Cmd.Highlight, which recolours the text between
// them red (255,51,51) [C: i41 sec 1.3].
func ParseStrategic(body string, keys []string) []StrategicLine {
	var out []StrategicLine
	font := FontStrategyBold
	args := make([]any, len(keys))
	for i, k := range keys {
		args[i] = k
	}
	for _, ln := range strings.Split(strings.ReplaceAll(body, "\r", ""), "\n") {
		switch {
		case strings.HasPrefix(ln, "~"):
			out = append(out, StrategicLine{Blank: true})
		case strings.HasPrefix(ln, "/") && len(ln) >= 2:
			switch ln[1] {
			case 'N', 'n':
				font = FontStrategyItalic
			case 'S', 's':
				font = FontStrategyBold
			case 'T', 't':
				font = FontStrategyNormal
			}
			txt := ""
			if len(ln) > 2 {
				txt = ln[2:]
			}
			if len(args) > 0 {
				txt = Format(txt, args...)
			}
			out = append(out, StrategicLine{Font: font, Text: txt})
		}
	}
	return out
}

// BuildStrategic draws the page: shell (bars, list frame), rows, arrows, BACK
// and, when an entry is selected, the 611 x 468 frame with title, GOLDBAR,
// text lines and pictures (0x735930; those are at fixed screen coordinates).
func BuildStrategic(a Assets, l Layout, m *StrategicModel) *DrawList {
	out := &DrawList{}
	sh := m.Shift
	out.Sprite(2, TableCommon2, "longbar", 0, briefBarTopY+sh)
	out.Sprite(2, TableCommon2, "longbar", 0, briefBarBottomY+sh)
	out.Sprite(2, TableObjMenu, "txt_fv", briefListX, briefListY+sh)
	for i := 0; i < strategicRows; i++ {
		y := strategicRowY0 + 40*i + sh
		if m.Offset+i == m.Selected {
			out.Rect(2, strategicRowX, y, strategicRowW, strategicRowH, selRow) // [PORT] Go-only highlight
		}
		out.BoxText(2, FontScreenBoldBlack, a.String("OBJMENU", 45+m.Offset+i), strategicRowX, y, strategicRowX+strategicRowW-1, y+strategicRowH-1, White)
	}
	for _, b := range StrategicButtons(a, m) {
		switch b.ID {
		case StrategicUp:
			out.Sprite(2, TableCommon2, "aw_u"+stateOf(b.ID, m.Hover, m.Pressed != "").suffix(), b.Rect.X, b.Rect.Y)
		case StrategicDown:
			out.Sprite(2, TableCommon2, "aw_d"+stateOf(b.ID, m.Hover, m.Pressed != "").suffix(), b.Rect.X, b.Rect.Y)
		case StrategicBack:
			mbutton(out, 2, b, stateOf(b.ID, m.Hover, m.Pressed != ""))
		}
	}
	if m.Selected < 0 || m.Selected >= StrategicEntries {
		return out
	}
	e := m.Selected
	popupFrame(out, 3, Rect{strategicFrameX, strategicFrameY, strategicFrameW, strategicFrameH})
	out.BoxText(3, FontStrategyTitle, a.String("OBJMENU", 45+e), 432, 196, 954, 272, White)
	out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: 3, Table: TableGPopup, Sprite: "goldbar", X: 432, Y: 272, CropW: 523, Color: White})
	y := strategicTextY0
	for _, ln := range ParseStrategic(m.Text, m.Keys) {
		if ln.Blank {
			if f, err := a.Font(FontStrategyNormal); err == nil && f != nil {
				y += f.LineHeight() + 2
			}
			continue
		}
		out.TextBoxEx(2, ln.Font, ln.Text, strategicTextX, y, strategicTextW, AlignLeft, White, 2, 0)
		out.Cmds[len(out.Cmds)-1].Highlight = true
		if f, err := a.Font(ln.Font); err == nil && f != nil {
			n := len(WrapTextHighlight(f, ln.Text, strategicTextW))
			y += n*f.LineHeight() - 2 + n*2
		}
	}
	for k := 1; k <= strategicPics[e]; k++ {
		out.Sprite(2, TableStrategy, "ST"+strconv.Itoa(e+1)+"_"+strconv.Itoa(k), strategicPicX, strategicPicY0+strategicPicPitch*(k-1))
	}
	return out
}
