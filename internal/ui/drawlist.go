package ui

import (
	"fmt"
	"image/color"
	"strings"
)

// CmdKind selects what a Cmd draws.
type CmdKind uint8

const (
	CmdSprite CmdKind = iota // an INTERFAC.SET sprite, optionally cropped
	CmdText                  // a string in a registered font
	CmdRect                  // a solid rectangle
	CmdImage                 // a raw int8x6 atlas region stretched to W x H (the cut-scene wipe texture)
)

// Align is the horizontal text alignment inside Cmd.BoxW.
type Align uint8

const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

// White is the neutral tint (255,255,255,255) the original passes through
// 0x42A260 for untinted sprites.
var White = color.NRGBA{255, 255, 255, 255}

// Cmd is one retained draw command in canvas coordinates. The model layer
// emits these and the renderer (GL batch or CPU rasteriser) consumes them, so
// everything above the renderer is testable without a GPU.
type Cmd struct {
	Kind  CmdKind
	Layer int // original draw layer argument (HUD 9, modal 6, menus 1..3); informational, order is call order

	Table, Sprite string // CmdSprite
	X, Y          int
	CropW, CropH  int // CmdSprite: draw only a CropW x CropH part of the sprite (0 = whole), used by bars
	SrcX, SrcY    int // origin of that part inside the sprite (0,0 = top-left)
	// Clip, when Clip.W > 0, restricts a sprite to a canvas rectangle (the
	// minimap panel clips its tiles); the source rectangle is trimmed to match.
	Clip Rect

	W, H int // CmdRect size
	// DstW/DstH, when > 0, stretch a CmdSprite to that destination size (the
	// Ken-Burns pictures of the ending); 0 draws it 1:1.
	DstW, DstH int

	Font, Text string // CmdText
	Align      Align
	BoxW       int // CmdText: wrap width and alignment box (0 = one unbounded line)
	// LineGap is the extra pixel spacing between wrapped lines: the spacing
	// argument of LINEH 0x6253F0 (2 for the log and tooltips, 4 for dialogs).
	LineGap int
	// VBoxH, when > 0, centres the text block vertically in a box of that
	// height starting at Y (the BOX primitive 0x626130 / BOX2 0x626E00).
	VBoxH int

	// Highlight enables the `_text_` red markup of the wrapped text draw
	// 0x626320 (argument 16): the underscores are not drawn and the text
	// between them is red (255,51,51) with the caller's alpha.
	Highlight bool

	// FirstLine, when > 1, is the first-line argument of the wrapped text
	// draw 0x626320: the wrapped lines before it are not drawn and take no
	// space (their `_` markers still switch the colour).
	FirstLine int
	// BoxY2, when > 0, is the inclusive bottom of the 0x626320 box: a line is
	// drawn only while y-1+lineHeight <= BoxY2, and drawing stops at the
	// first line that does not fit.
	BoxY2 int
	// Glyphs, when GlyphCap is set, is the glyph limit of 0x626320 (its last
	// argument): drawn glyphs of the visible lines are counted from 1 and only
	// those with count <= Glyphs are drawn (a typewriter).
	Glyphs   int
	GlyphCap bool

	Color color.NRGBA
	// Turn is the number of clockwise quarter turns a CmdSprite is drawn with
	// (the rotation argument of 0x633500); CropW/CropH/SrcX/SrcY stay in source
	// space and the destination W x H swap for odd turns.
	Turn int
	// Flip mirrors a CmdImage horizontally (the wipe flag +0x3E).
	Flip bool
	// Deg turns an upright, unstretched CmdSprite clockwise by that many
	// degrees about its centre (rotate.go).
	Deg int
}

// DrawList is an ordered list of commands, drawn first to last.
type DrawList struct{ Cmds []Cmd }

// Sprite appends an uncropped sprite.
func (l *DrawList) Sprite(layer int, table, name string, x, y int) {
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdSprite, Layer: layer, Table: table, Sprite: name, X: x, Y: y, Color: White})
}

// SpriteCrop appends a sprite cropped to its top-left cw x ch pixels.
func (l *DrawList) SpriteCrop(layer int, table, name string, x, y, cw, ch int) {
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdSprite, Layer: layer, Table: table, Sprite: name, X: x, Y: y, CropW: cw, CropH: ch, Color: White})
}

// SpriteClip appends a sprite restricted to the clip rectangle.
func (l *DrawList) SpriteClip(layer int, table, name string, x, y int, clip Rect) {
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdSprite, Layer: layer, Table: table, Sprite: name, X: x, Y: y, Clip: clip, Color: White})
}

// SpriteTint appends an uncropped sprite with a tint (alpha fades it).
func (l *DrawList) SpriteTint(layer int, table, name string, x, y int, c color.NRGBA) {
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdSprite, Layer: layer, Table: table, Sprite: name, X: x, Y: y, Color: c})
}

// Rect appends a solid rectangle.
func (l *DrawList) Rect(layer, x, y, w, h int, c color.NRGBA) {
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdRect, Layer: layer, X: x, Y: y, W: w, H: h, Color: c})
}

// Text appends a left-aligned single line.
func (l *DrawList) Text(layer int, font, text string, x, y int, c color.NRGBA) {
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdText, Layer: layer, Font: font, Text: text, X: x, Y: y, Color: c})
}

// TextBox appends text wrapped and aligned inside a box boxW wide.
func (l *DrawList) TextBox(layer int, font, text string, x, y, boxW int, a Align, c color.NRGBA) {
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdText, Layer: layer, Font: font, Text: text, X: x, Y: y, BoxW: boxW, Align: a, Color: c})
}

// TextBoxEx is TextBox with the wrapped-line spacing and an optional vertical
// centring height (see Cmd.LineGap / Cmd.VBoxH).
func (l *DrawList) TextBoxEx(layer int, font, text string, x, y, boxW int, a Align, c color.NRGBA, lineGap, vBoxH int) {
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdText, Layer: layer, Font: font, Text: text, X: x, Y: y, BoxW: boxW, Align: a, Color: c, LineGap: lineGap, VBoxH: vBoxH})
}

// Num is the right-aligned NUM primitive 0x626080: the text ends at pixel
// rightX, i.e. it starts at rightX - width + 1 (the box is rightX+1 wide from 0).
func (l *DrawList) Num(layer int, font, text string, rightX, y int, c color.NRGBA) {
	l.TextBox(layer, font, text, 0, y, rightX+1, AlignRight, c)
}

// BoxText is the BOX primitive 0x626130 for the inclusive rectangle
// (x1,y1)-(x2,y2): the text is centred both ways.
func (l *DrawList) BoxText(layer int, font, text string, x1, y1, x2, y2 int, c color.NRGBA) {
	l.TextBoxEx(layer, font, text, x1, y1, x2-x1+1, AlignCenter, c, 0, y2-y1+1)
}

// Image appends a raw atlas region (source rectangle sw x sh at (sx, sy)) drawn
// stretched into a w x h rectangle at (x, y).
func (l *DrawList) Image(layer int, atlas string, sx, sy, sw, sh, x, y, w, h int) {
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdImage, Layer: layer, Sprite: atlas, SrcX: sx, SrcY: sy, CropW: sw, CropH: sh, X: x, Y: y, W: w, H: h, Color: White})
}

// Append adds another list's commands.
func (l *DrawList) Append(o *DrawList) {
	if o != nil {
		l.Cmds = append(l.Cmds, o.Cmds...)
	}
}

// String is the stable text form used by golden tests: one line per command.
func (l *DrawList) String() string {
	var b strings.Builder
	for _, c := range l.Cmds {
		switch c.Kind {
		case CmdSprite:
			fmt.Fprintf(&b, "sprite L%d %s/%s @%d,%d", c.Layer, c.Table, c.Sprite, c.X, c.Y)
			if c.CropW != 0 || c.CropH != 0 {
				fmt.Fprintf(&b, " crop %dx%d", c.CropW, c.CropH)
				if c.SrcX != 0 || c.SrcY != 0 {
					fmt.Fprintf(&b, " from %d,%d", c.SrcX, c.SrcY)
				}
			}
			if c.Clip.W > 0 {
				fmt.Fprintf(&b, " clip %d,%d %dx%d", c.Clip.X, c.Clip.Y, c.Clip.W, c.Clip.H)
			}
			if c.DstW > 0 && c.DstH > 0 {
				fmt.Fprintf(&b, " dst %dx%d", c.DstW, c.DstH)
			}
			if d := normDeg(c.Deg); d != 0 {
				fmt.Fprintf(&b, " deg %d", d)
			}
		case CmdRect:
			fmt.Fprintf(&b, "rect L%d @%d,%d %dx%d", c.Layer, c.X, c.Y, c.W, c.H)
		case CmdImage:
			fmt.Fprintf(&b, "image L%d %s src %d,%d %dx%d @%d,%d %dx%d", c.Layer, c.Sprite, c.SrcX, c.SrcY, c.CropW, c.CropH, c.X, c.Y, c.W, c.H)
			if c.Flip {
				b.WriteString(" flip")
			}
		case CmdText:
			fmt.Fprintf(&b, "text L%d %q font=%s @%d,%d", c.Layer, c.Text, c.Font, c.X, c.Y)
			if c.BoxW != 0 {
				fmt.Fprintf(&b, " box=%d align=%d", c.BoxW, c.Align)
			}
			if c.LineGap != 0 {
				fmt.Fprintf(&b, " gap=%d", c.LineGap)
			}
			if c.VBoxH != 0 {
				fmt.Fprintf(&b, " vbox=%d", c.VBoxH)
			}
			if c.Highlight {
				b.WriteString(" hl")
			}
		}
		if c.Color != White {
			fmt.Fprintf(&b, " rgba=%d,%d,%d,%d", c.Color.R, c.Color.G, c.Color.B, c.Color.A)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// Quad is one textured (or solid, Atlas == "") rectangle ready for a back end:
// the inclusive source pixel rectangle of an atlas drawn into a destination
// rectangle, the source turned Rot quarter turns clockwise.
type Quad struct {
	Atlas      string
	SX1, SY1   int
	SX2, SY2   int
	Rot        int
	FlipX      bool // mirrored horizontally (CmdImage with Flip)
	X, Y, W, H int
	Color      color.NRGBA
}

func (q Quad) String() string {
	return fmt.Sprintf("%s src(%d,%d,%d,%d) rot%d -> %d,%d %dx%d", q.Atlas, q.SX1, q.SY1, q.SX2, q.SY2, q.Rot, q.X, q.Y, q.W, q.H)
}

// Expand resolves sprites and text against the assets and returns the quads in
// draw order. Names that cannot be resolved are returned in missing (and
// skipped), so tests can assert a screen uses only real sprites and fonts.
func (l *DrawList) Expand(a Assets) (quads []Quad, missing []string) {
	if len(l.Cmds) > 0 {
		quads = make([]Quad, 0, len(l.Cmds)) // one quad per command except text
	}
	for _, c := range l.Cmds {
		switch c.Kind {
		case CmdRect:
			quads = append(quads, Quad{X: c.X, Y: c.Y, W: c.W, H: c.H, Color: c.Color})
		case CmdImage:
			quads = append(quads, Quad{Atlas: c.Sprite, SX1: c.SrcX, SY1: c.SrcY, SX2: c.SrcX + c.CropW - 1, SY2: c.SrcY + c.CropH - 1,
				X: c.X, Y: c.Y, W: c.W, H: c.H, Color: c.Color, FlipX: c.Flip})
		case CmdSprite:
			q, ok := spriteQuad(a, c)
			if !ok {
				missing = append(missing, "sprite "+c.Table+"/"+c.Sprite)
				continue
			}
			if q.W > 0 && q.H > 0 {
				quads = append(quads, q)
			}
		case CmdText:
			tq, ok := textQuads(a, c)
			if !ok {
				missing = append(missing, "font "+c.Font)
				continue
			}
			quads = append(quads, tq...)
		}
	}
	return quads, missing
}

func spriteQuad(a Assets, c Cmd) (Quad, bool) {
	row, ok := a.Sprite(c.Table, c.Sprite)
	if !ok {
		return Quad{}, false
	}
	w, h := row.Width, row.Height
	sx2, sy2 := row.SrcX2, row.SrcY2
	q := Quad{Atlas: row.Texture, SX1: row.SrcX1 + c.SrcX, SY1: row.SrcY1 + c.SrcY, X: c.X, Y: c.Y, Color: c.Color}
	if row.Rotation%4 != 0 {
		// Stored sideways: the source rectangle is h wide and w high.
		// ROTATION = 1 sprites (INVENTBG) are stored turned 90 degrees clockwise;
		// drawing them upright takes a counter-clockwise turn, verified by eye
		// against the shipped INVENT atlas (headings read upright).
		q.Rot = (4 - row.Rotation%4) % 4
	}
	dw, dh := w, h
	if c.CropW > 0 {
		dw = min(c.CropW, w-c.SrcX)
	}
	if c.CropH > 0 {
		dh = min(c.CropH, h-c.SrcY)
	}
	if dw <= 0 || dh <= 0 {
		return Quad{}, true
	}
	if q.Rot == 0 && c.Turn%4 != 0 {
		// Upright sprite drawn turned: the source rectangle (crop) is kept in
		// source space and the destination swaps width and height.
		q.Rot = ((c.Turn % 4) + 4) % 4
		sx2, sy2 = q.SX1+dw-1, q.SY1+dh-1
		if q.Rot%2 == 1 {
			dw, dh = dh, dw
		}
	} else if q.Rot == 0 {
		sx2, sy2 = q.SX1+dw-1, q.SY1+dh-1
	} else {
		// Stored sideways: the source rectangle is h wide and w high. A logical
		// crop (lx,ly,dw,dh) maps to the stored axes by the inverse turn [H: the
		// original crops rotated sprites the same way; sbvb_ce is the user].
		if c.CropW == 0 && c.CropH == 0 && c.SrcX == 0 && c.SrcY == 0 {
			dw, dh = w, h
		} else {
			x0, y0 := row.SrcX1, row.SrcY1
			switch q.Rot {
			case 3: // drawn counter-clockwise: logical y runs against stored x
				q.SX1, q.SX2 = x0+h-c.SrcY-dh, x0+h-c.SrcY-1
				q.SY1, q.SY2 = y0+c.SrcX, y0+c.SrcX+dw-1
			default: // 1: drawn clockwise: logical x runs against stored y
				q.SX1, q.SX2 = x0+c.SrcY, x0+c.SrcY+dh-1
				q.SY1, q.SY2 = y0+w-c.SrcX-dw, y0+w-c.SrcX-1
			}
			sx2, sy2 = q.SX2, q.SY2
		}
	}
	q.SX2, q.SY2, q.W, q.H = sx2, sy2, dw, dh
	if c.DstW > 0 && c.DstH > 0 && (q.Rot == 0 || row.Rotation%4 != 0) {
		q.W, q.H = c.DstW, c.DstH // stretched: the source rectangle is unchanged (sideways-stored sprites too: GPOPUP FRAME_L / FRAME_R)
	}
	if c.Clip.W > 0 && q.Rot == 0 {
		q = clipQuad(q, c.Clip)
	}
	if q.Rot == 0 && c.DstW == 0 && c.Clip.W == 0 {
		q = rotQuad(q, c.Deg)
	}
	return q, true
}

// clipQuad trims an upright quad to r, trimming the source rectangle by the
// same amount (the sprite is drawn 1:1).
func clipQuad(q Quad, r Rect) Quad {
	x1, y1 := max(q.X, r.X), max(q.Y, r.Y)
	x2, y2 := min(q.X+q.W, r.X+r.W), min(q.Y+q.H, r.Y+r.H)
	if x2 <= x1 || y2 <= y1 {
		q.W, q.H = 0, 0
		return q
	}
	q.SX1 += x1 - q.X
	q.SY1 += y1 - q.Y
	q.SX2 = q.SX1 + (x2 - x1) - 1
	q.SY2 = q.SY1 + (y2 - y1) - 1
	q.X, q.Y, q.W, q.H = x1, y1, x2-x1, y2-y1
	return q
}
