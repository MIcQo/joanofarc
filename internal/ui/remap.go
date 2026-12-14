package ui

import (
	"image/color"
	"strconv"
	"strings"
)

// REMAP KEYS page (options page 5; widgets built by the input page ctor
// 0x7435E0, drawn by 0x745720, handled by the page == 5 branch of 0x745B10,
// slid in by 0x748540). Widgets at rest, 1024 x 768 main-menu layout (48 px
// higher in a mission):
//   - category spinner +0x100 at (116,236), type 2, OPTMENU 40 41 42 43 44 50 56;
//   - ten action rows +0x104[i] (draw 0x73F490), 464 x 30 at (116, 300 + 40 i);
//   - ten key boxes +0x108[i] (draw 0x73FDE0), 326 x 40 at (580, 300 + 40 i);
//   - CONFIRM +0xF8 (212,712), DEFAULT +0xF4 (437,712), CANCEL +0xFC
//     (662,712, hotkey Esc), 150 x 30.

// OptRemapPage is the remap page number (+0x121 == 5).
const OptRemapPage = 5

// Remap page button ids.
const (
	OptConfirm  = "confirm"
	OptCancel   = "cancel"
	optRemapRow = "rk" // "rk<row>"
	optRemapCat = "rc" // "rc_l" / "rc_r"
)

// Remap page geometry [C 0x7435E0, 0x748540].
const (
	remapX        = 116 // 0x74: spinner and action rows
	remapCatY     = 236 // 0xEC
	remapRowY0    = 300
	remapRowPitch = 40
	remapRowW     = 464 // rect (0x74,0x46)-(0x244,100)
	remapRowH     = 30
	remapKeyX     = 580 // 0x244
	remapKeyW     = 326 // rect (0x400,y)-(0x546,y+40)
	remapKeyH     = 40
	remapRows     = 10 // widget arrays +0x104 / +0x108
	remapTextDY   = -2 // text box (x1, y1-2)-(x2, y2-2), inclusive in 0x626130
	remapMarkDY   = 8  // MARK at y1 + 8
	// MARK x: ftol((x1 + x2 - textW) * 0.5 - 20.0 - 4.0) and
	// ftol((x1 + x2 + textW) * 0.5 + 6.0) [dis 0x73F82C, 0x73F8C3].
	remapMarkLeft  = 24
	remapMarkRight = 6
)

// remapCategories are the spinner entries (OPTMENU ids).
var remapCategories = [...]int{40, 41, 42, 43, 44, 50, 56}

// Modifier bits of the keyboard state word (input object +0x150, 0x598BD0).
const (
	ModLShift = 1 << iota
	ModRShift
	ModLCtrl
	ModRCtrl
	ModLAlt
	ModRAlt
)

// Device kinds of RemapStore.Set (0x4CBA40 argument 3).
const (
	RemapKey   = 0
	RemapPad   = 1
	RemapMouse = 2
)

// RemapStore is the key table 0xA48820 as the remap page uses it. Methods
// are the CONFIG +0x6B numbers (0 keyboard, 1 joypad, 3 keyboard and mouse);
// row ids are 1-based DEFAULTK rows.
type RemapStore interface {
	Rows(method, category int) []int       // 0x7478A0
	ActionName(id int) string              // record name (0x4CB580)
	KeyName(method, id int) string         // 0x4CB5B0, "" when it has none
	Set(method, id, kind int, code uint32) // 0x4CBA40
	Default(method int)                    // 0x4CB410
	Confirm()                              // 0x4CC380: copy to CONFIG +0xB5, +0xB4 = 1
	Cancel()                               // 0x4CC220: back to the stored copy or the defaults
}

// RemapInput is one frame of the inputs the capture branch of 0x745B10
// reads.
type RemapInput struct {
	Key        int      // scancode of the frame's key event (DAT_00A51D5A), 0 = none; 1 is Esc
	Mods       uint16   // modifier word now (DAT_00A51800)
	PrevMods   uint16   // modifier word of the frame before (DAT_00A51802)
	PadPresent bool     // *DAT_00A51806 != 0
	Pad        [14]bool // 0x597ED0(i): joypad buttons 0..13
	MouseL     bool     // 0x594700(0): left button press
	MouseR     bool     // 0x594700(1): right button press
}

// remapMethod is the method the page works on: the Input Method spinner
// selection mapped 1 -> 0, 2 -> 3, 3 -> 1.
func remapMethod(m *OptionsModel) int {
	r := OptionRows(OptInput)[0]
	return int(r.Value(r.Selection(m.Store.Get(r.Key))))
}

// remapCat is the category spinner selection, 1-based (the ctor selects 1).
func (m *OptionsModel) remapCat() int {
	sel := m.widgets().remapSel
	if sel < 1 || sel > len(remapCategories) {
		return 1
	}
	return sel
}

// remapRebuild is the 0x7478A0 call of the handlers: the visible row list
// for the current method and category.
func remapRebuild(m *OptionsModel) {
	m.remapIDs = m.Remap.Rows(remapMethod(m), m.remapCat()-1)
}

// remapVisible is the number of rows that have widgets: the list count
// +0x10C, bounded by the ten widgets of each array (no shipped category
// lists more).
func remapVisible(m *OptionsModel) int { return min(len(m.remapIDs), remapRows) }

// RemapCapturing reports whether a row waits for an input (+0x114 >= 0).
func RemapCapturing(m *OptionsModel) bool { return m.Page == OptRemapPage && m.capture > 0 }

func remapButtons(a Assets, m *OptionsModel) []Button {
	sh := m.Shift
	var bs []Button
	for i := 0; i < remapVisible(m); i++ {
		bs = append(bs, Button{ID: optRemapRow + strconv.Itoa(i), Rect: Rect{remapX, remapRowY0 + remapRowPitch*i + sh, remapRowW, remapRowH}})
	}
	by := optBottomY + sh
	return append(bs,
		Button{ID: optRemapCat + "_l", Rect: Rect{remapX, remapCatY + sh, optCtlW / 2, optCtlH}},
		Button{ID: optRemapCat + "_r", Rect: Rect{remapX + optCtlW/2, remapCatY + sh, optCtlW / 2, optCtlH}},
		Button{ID: OptConfirm, Rect: Rect{212, by, 150, 30}, Label: a.String("OPTMENU", 31)},
		Button{ID: OptDefault, Rect: Rect{437, by, 150, 30}, Label: a.String("OPTMENU", 33)},
		Button{ID: OptCancel, Rect: Rect{662, by, 150, 30}, Label: a.String("OPTMENU", 32)})
}

// remapClick is the page == 5 click chain of 0x745B10: a row starts its
// capture, the spinner rebuilds the list, CONFIRM stores and CANCEL restores
// before going back to the input page, DEFAULT resets the method's bindings
// (the list is not rebuilt).
func remapClick(m *OptionsModel, id string) {
	switch {
	case strings.HasPrefix(id, optRemapRow):
		if i, err := strconv.Atoi(id[len(optRemapRow):]); err == nil && i < remapVisible(m) {
			m.capture = i + 1
		}
	case id == optRemapCat+"_l", id == optRemapCat+"_r":
		m.widgets().remapSel = spinStep(m.remapCat(), len(remapCategories), id == optRemapCat+"_l")
		remapRebuild(m)
	case id == OptConfirm:
		m.Remap.Confirm()
		m.Page = OptInput
	case id == OptDefault:
		m.Remap.Default(remapMethod(m))
	case id == OptCancel:
		m.Remap.Cancel()
		m.Page = OptInput
	}
}

// OptionCapture is the capture branch of 0x745B10 (+0x114 >= 0), run before
// any other options input; it reports whether it consumed the frame. Esc
// ends the capture without a change. Otherwise the frame's key event binds
// the key for the method; without one, a Shift, Ctrl or Alt press (those
// keys send no key event, 0x598BD0) binds 0x2A, 0x1D or 0x38, always into
// the keyboard-and-mouse columns (the original passes method 3 on every
// path). The joypad method takes the first held button 0..13 before the
// keys; the keyboard-and-mouse method also takes a left or right mouse press
// while the Control category is shown. The capture ends with the bind call,
// accepted or not.
func OptionCapture(m *OptionsModel, in RemapInput) bool {
	if !RemapCapturing(m) {
		return false
	}
	row := m.capture - 1
	if in.Key == 1 || row >= len(m.remapIDs) {
		m.capture = 0
		return true
	}
	id := m.remapIDs[row]
	set := func(method, kind int, code uint32) {
		if m.capture == 0 { // the row index is gone after the first bind of the frame
			return
		}
		m.Remap.Set(method, id, kind, code)
		m.capture = 0
	}
	keys := func(method int) {
		rose := func(mask uint16) bool { return in.PrevMods&mask == 0 && in.Mods&mask != 0 }
		switch {
		case in.Key != 0:
			set(method, RemapKey, uint32(in.Key))
		case rose(ModLShift | ModRShift):
			set(3, RemapKey, 0x2A)
		case rose(ModLCtrl | ModRCtrl):
			set(3, RemapKey, 0x1D)
		case rose(ModLAlt | ModRAlt):
			set(3, RemapKey, 0x38)
		}
	}
	switch method := remapMethod(m); method {
	case 0:
		keys(0)
	case 1:
		if in.PadPresent {
			for i, held := range in.Pad {
				if held {
					set(1, RemapPad, uint32(i))
					break
				}
			}
		}
		keys(1)
	case 3:
		keys(3)
		if in.MouseL && m.remapCat() == 2 {
			set(3, RemapMouse, 0)
		}
		if in.MouseR && m.remapCat() == 2 {
			set(3, RemapMouse, 1)
		}
	}
	return true
}

var remapBlack = color.NRGBA{0, 0, 0, 255}

// remapMarks draws the two MARK sprites around a centred text of a widget
// rect x1..x2 (selected state of 0x73F490 / 0x73FDE0).
func remapMarks(out *DrawList, a Assets, text string, x1, x2, y1 int) {
	f, err := a.Font(FontScreenBody)
	if err != nil || f == nil {
		return
	}
	w := MeasureText(f, text)
	out.Sprite(1, TableCommon2, "MARK", int(float64(x1+x2-w)*0.5-remapMarkLeft), y1+remapMarkDY)
	out.Sprite(1, TableCommon2, "MARK", int(float64(x1+x2+w)*0.5+remapMarkRight), y1+remapMarkDY)
}

// buildRemap draws the page widgets (0x745720 with +0x121 == 5): per listed
// row the action name on a SLOT bar and its key name in a TB box; the row
// being captured shows OPTMENU 45 between marks.
func buildRemap(out *DrawList, a Assets, m *OptionsModel) {
	sh := m.Shift
	hover := m.Hover
	// Category spinner (type 2, 0x6B29B0(0x74, 0x3E, 2, 1, 1)).
	lb, rb := optRemapCat+"_l", optRemapCat+"_r"
	bar := "PAGE_OT"
	if hover == lb || hover == rb {
		bar = "PAGE_OV"
	}
	cy := remapCatY + sh
	out.Sprite(1, TableCommon2, bar, remapX, cy)
	out.Sprite(1, TableCommon2, "aw_l"+stateOf(lb, hover, m.Pressed).suffix(), remapX+optArrowLDX, cy+optArrowDY)
	out.Sprite(1, TableCommon2, "aw_r"+stateOf(rb, hover, m.Pressed).suffix(), remapX+optArrowRDX, cy+optArrowDY)
	out.BoxText(1, FontScreenBody, a.String("OPTMENU", remapCategories[m.remapCat()-1]), remapX, cy, remapX+optCtlW-1, cy+optCtlH-1, White)

	method := remapMethod(m)
	for i := 0; i < remapVisible(m); i++ {
		id := m.remapIDs[i]
		y := remapRowY0 + remapRowPitch*i + sh
		sel := m.capture == i+1 // +0x8B of both widgets
		bid := optRemapRow + strconv.Itoa(i)
		over, down := hover == bid, hover == bid && m.Pressed // +0x8A
		// Action row 0x73F490: nothing without a text.
		if name := m.Remap.ActionName(id); name != "" {
			x1, x2 := remapX, remapX+remapRowW
			spr := "SLOT_OT"
			switch {
			case down:
				spr = "SLOT_DW"
			case over || sel:
				spr = "SLOT_OV"
			}
			out.Sprite(1, TableCommon2, spr, x1, y)
			d := 0
			if down {
				d = 1 // pressed text offset round(1.0 * scale)
			}
			c := remapBlack
			if sel {
				remapMarks(out, a, name, x1, x2, y)
				c = White
			} else if over && !down {
				c = White
			}
			out.BoxText(1, FontScreenBody, name, x1+d, y+remapTextDY+d, x2, y+remapRowH+remapTextDY, c)
		}
		// Key box 0x73FDE0.
		text := m.Remap.KeyName(method, id)
		if sel {
			text = a.String("OPTMENU", 45)
		}
		if text == "" {
			continue
		}
		x1, x2 := remapKeyX, remapKeyX+remapKeyW
		if sel {
			out.Sprite(1, TableCommon2, "TB_OV", x1, y)
			remapMarks(out, a, text, x1, x2, y)
		} else {
			out.Sprite(1, TableCommon2, "TB_OT", x1, y)
		}
		out.BoxText(1, FontScreenBody, text, x1, y+remapTextDY, x2, y+remapKeyH+remapTextDY, White)
	}
	for _, b := range remapButtons(a, m) {
		if b.ID == OptConfirm || b.ID == OptDefault || b.ID == OptCancel {
			mbutton(out, 1, b, stateOf(b.ID, hover, m.Pressed))
		}
	}
}
