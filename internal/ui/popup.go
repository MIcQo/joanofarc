package ui

import (
	"image/color"
	"math/bits"
)

// Generic popup (ctor 0x6D3940, draw 0x6D3CB0, input 0x6D5120) [C: i32 sec 1.2].
// Nine-patch frame of the GPOPUP table, optional title, body and up to three
// buttons (flags bit 0 OK, bit 1 Cancel, bit 2 third; texts G_POPUP 1..3).

// Popup button ids (results 1, 2, 4 of the original).
const (
	PopupOK     = "ok"
	PopupCancel = "cancel"
	PopupThird  = "third"
)

// Popup geometry constants [C: i32 1.2].
const (
	popupDefaultW = 456
	popupCorner   = 48
	popupBtnPitch = 189
	popupBtnW     = 172
	popupMinSize  = 96
	popupWrapTit  = 360
)

// Popup is the generic popup state.
type Popup struct {
	Flags     uint8
	Title     string
	Body      string
	W, H      int // fixed size; 0 (or -1) = automatic
	TitleFont string
	BodyFont  string
	X, Y      int // position when HasPos, else centred
	HasPos    bool
	Layer     int
	Hover     string
	Pressed   bool
}

// popupBtnX is the absolute x (the (l.W-1024)/2 shift for other canvases is [PORT]: the original canvas is 1024x768 only) of button i of n [C]: (473 - n*189)/2 + 284 + i*189 (n=1: 426; n=2: 331, 520; n=3: 237, 426, 615).
func popupBtnX(n, i int) int { return (473-n*popupBtnPitch)/2 + 284 + i*popupBtnPitch }

func (p *Popup) fonts() (title, body string) {
	title, body = p.TitleFont, p.BodyFont
	if title == "" {
		title = FontScreenBody
	}
	if body == "" {
		body = FontScreenBody
	}
	return
}

func (p *Popup) buttons() []string {
	var ids []string
	for i, id := range [...]string{PopupOK, PopupCancel, PopupThird} {
		if p.Flags&(1<<i) != 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

// Size is the popup's width, height and the title box height: fixed values win, the rest follows the auto rules of 0x6D3CB0.
func (p *Popup) Size(a Assets) (w, h, titleH int) {
	tf, bf := p.fonts()
	n := bits.OnesCount8(p.Flags & 7)
	btnRow := 0
	if n > 0 {
		btnRow = n*popupBtnPitch - 17
	}
	titleW := 0
	if f, err := a.Font(tf); err == nil && f != nil {
		if p.Title != "" {
			lines := WrapText(f, p.Title, popupWrapTit)
			for _, ln := range lines {
				titleW = max(titleW, MeasureText(f, ln))
			}
			titleH = len(lines) * f.LineHeight() // title box height = wrapped lines (0x6D3CB0, 0x6253F0) [i55]
		}
	}
	w = p.W
	if w > 0 {
		w = max(w, btnRow+96) // only a fixed width is raised to the button row
	} else {
		w = popupDefaultW
		if p.Title != "" {
			w = titleW + 96
		}
	}
	h = p.H
	if h <= 0 {
		h = 48
		if p.Title != "" {
			h += titleH + 20
		}
		if p.Body != "" {
			if f, err := a.Font(bf); err == nil && f != nil {
				lines := len(WrapText(f, p.Body, w-96))
				h += lines*f.LineHeight() - 2 + 2*lines
				if p.Flags&7 != 0 {
					h += 20
				}
			}
		}
		if p.Flags&7 != 0 {
			h += 36
		}
	}
	return max(w, popupMinSize), max(h, popupMinSize), titleH
}

// Rect is the screen rectangle of the popup.
func (p *Popup) Rect(a Assets, l Layout) Rect {
	w, h, _ := p.Size(a)
	if p.HasPos {
		return Rect{p.X, p.Y, w, h}
	}
	return Rect{(l.W - w) / 2, (l.H - h) / 2, w, h}
}

// PopupButtons are the hit rectangles: 172 x 36 at y + h - 60, x absolute (shifted with the canvas width) [C].
func PopupButtons(a Assets, l Layout, p *Popup) []Button {
	r := p.Rect(a, l)
	ids := p.buttons()
	var bs []Button
	for i, id := range ids {
		str := 1
		switch id {
		case PopupCancel:
			str = 2
		case PopupThird:
			str = 3
		}
		bs = append(bs, Button{ID: id, Rect: Rect{popupBtnX(len(ids), i) + (l.W-1024)/2, r.Y + r.H - 60, popupBtnW, 36}, Label: a.String("G_POPUP", str)})
	}
	return bs
}

// popupFrame draws the nine-patch frame at r with 48 px corners. Edges and
// centre are cropped to the span (the crop is clamped to the sprite, so a span
// longer than the sprite stretches it), 0x6D3CB0 [C i32 1.2 clip, S i55 stretch].
// FRAME_L / FRAME_R are stored sideways (ROTATION 1, 48 x 272).
func popupFrame(out *DrawList, layer int, r Rect) {
	c := popupCorner
	midW, midH := max(0, r.W-2*c), max(0, r.H-2*c)
	patch := func(name string, x, y, w, h int) {
		if w > 0 && h > 0 {
			out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: layer, Table: TableGPopup, Sprite: name, X: x, Y: y, CropW: w, CropH: h, DstW: w, DstH: h, Color: White})
		}
	}
	patch("frame_tl", r.X, r.Y, c, c)
	patch("frame_t", r.X+c, r.Y, midW, c)
	patch("frame_tr", r.X+r.W-c, r.Y, c, c)
	patch("frame_l", r.X, r.Y+c, c, midH)
	patch("frame_c", r.X+c, r.Y+c, midW, midH)
	patch("frame_r", r.X+r.W-c, r.Y+c, c, midH)
	patch("frame_bl", r.X, r.Y+r.H-c, c, c)
	patch("frame_b", r.X+c, r.Y+r.H-c, midW, c)
	patch("frame_br", r.X+r.W-c, r.Y+r.H-c, c, c)
}

// popupGoldbar draws GOLDBAR (540 px) clipped to the inner width [C: i41, the
// strategic popup clips it to its right edge].
func popupGoldbar(out *DrawList, layer int, r Rect, y int) {
	if w := r.W - 2*popupCorner; w > 0 {
		out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: layer, Table: TableGPopup, Sprite: "goldbar", X: r.X + popupCorner, Y: y, CropW: w, Color: White})
	}
}

// BuildPopup draws the popup (0x6D3CB0): frame, title, GOLDBAR, body, second GOLDBAR and buttons.
func BuildPopup(a Assets, l Layout, p *Popup) *DrawList {
	out := &DrawList{}
	layer := p.Layer
	if layer == 0 {
		layer = 2
	}
	r := p.Rect(a, l)
	_, _, titleH := p.Size(a)
	tf, bf := p.fonts()
	popupFrame(out, layer, r)
	flags := p.Flags&7 != 0
	top := r.Y + 24
	if p.Title != "" {
		out.BoxText(layer, tf, p.Title, r.X+48, r.Y+24, r.X+r.W-48, r.Y+24+titleH, White)
		top = r.Y + 24 + titleH
		if flags {
			popupGoldbar(out, layer, r, top+8) // [S] condition
		}
		top += 20
	}
	if p.Body != "" {
		out.TextBoxEx(layer, bf, p.Body, r.X+48, top, r.W-96, AlignLeft, White, 2, 0)
	}
	if flags {
		popupGoldbar(out, layer, r, r.Y+r.H-72)
	}
	for _, b := range PopupButtons(a, l, p) {
		spr := "b" + stateOf(b.ID, p.Hover, p.Pressed).suffix()
		out.Sprite(layer, TableGPopup, spr, b.Rect.X, b.Rect.Y)
		out.BoxText(layer, FontPopupButton, b.Label, b.Rect.X, b.Rect.Y, b.Rect.X+b.Rect.W-1, b.Rect.Y+b.Rect.H-1, color.NRGBA{255, 255, 255, 255})
	}
	return out
}

// Help popups (siege page 0x73A320, workshop 0x6EC480) [C: i32 sec 1.3]: flags 4
// (one button, G_POPUP 3), auto height, title font goudy_bold_14, body font
// Goudy12 Bold Black, body = the whole DES text file.
const (
	SiegeHelpFile            = `DES\siege_help.txt`
	WorkshopNormalHelpFile   = `DES\workshop_normal_help.txt`
	WorkshopResourceHelpFile = `DES\workshop_resource_help.txt`
)

// SiegeHelpPopup is the siege page help; text is DES\siege_help.txt.
func SiegeHelpPopup(a Assets, text string) *Popup {
	return &Popup{Flags: 4, Title: a.String("OBJMENU", 74), Body: text, W: 607, TitleFont: FontScreenBold14, BodyFont: FontScreenBoldBlack, Layer: 3}
}

// WorkshopHelpFile picks the file by the place mode (+0x79 == 0: normal).
func WorkshopHelpFile(mode int) string {
	if mode == 0 {
		return WorkshopNormalHelpFile
	}
	return WorkshopResourceHelpFile
}

// WorkshopHelpPopup is the workshop help; text is the file named by WorkshopHelpFile.
func WorkshopHelpPopup(a Assets, text string) *Popup {
	return &Popup{Flags: 4, Title: a.String("WORKSHOP", 19), Body: text, W: 610, TitleFont: FontScreenBold14, BodyFont: FontScreenBoldBlack, Layer: 3}
}

// SiegeUnits are the siege page rows (0x73A320): unit type and description file under DES\.
// Not used yet: the siege page (not built) draws its rows from this table.
var SiegeUnits = [6]struct{ Type, File string }{
	{"BATTERRAM", "battering_ram.txt"}, {"CROSSBOW", "crossbow.txt"}, {"BOMBARD", "bombard.txt"},
	{"CANNON", "cannon.txt"}, {"FAUCONNEAU", "fauconneau.txt"}, {"TREBUCHET", "trebuchet.txt"},
}
