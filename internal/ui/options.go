package ui

import (
	"math"
	"strconv"
	"strings"
)

// Options menu (F9, page 5; option_menu class 0x73BA80 and its four sub pages)
// [C: h5 sec 2 -- every row, control, range and slider mapping; geometry from
// sec 2.2 and 4.1; the controls' art (slider track, radio highlight) is settled [C: i37 sec 6]:
// they are drawn with the COMMELE scroll-bar pieces and the COMMELE2 highlight
// mark, since the widget classes use sprites the draw rows do not name]. The
// values are CONFIG.DAT fields written live through OptionsStore.

// OptionsStore reads and writes the CONFIG.DAT fields by their
// savecompat.ConfigOptions name. The engine implements it over the live
// config object.
type OptionsStore interface {
	Get(key string) float64
	Set(key string, v float64)
	Default(key string) float64
}

// Option pages (+0x121).
const (
	OptMain  = 0
	OptVideo = 1
	OptAudio = 2
	OptInput = 3
	OptGame  = 4
)

// OptKind is the control type of a row.
type OptKind int

const (
	OptSlider OptKind = iota
	OptRadio
)

// OptRow is one labelled control.
type OptRow struct {
	Label   int // OPTMENU string index
	Kind    OptKind
	Key     string // savecompat.ConfigOptions name
	Steps   int    // slider: 0..Steps
	Choices []int  // radio: OPTMENU string index per choice, in display order
	// toValue/toSel convert between the slider step / 1-based radio selection
	// and the stored value.
	toValue func(sel int) float64
	toSel   func(v float64) int
}

// Value is the CONFIG value of a slider step or radio selection.
func (r OptRow) Value(sel int) float64 { return r.toValue(sel) }

// Selection is the slider step / radio selection of a stored value.
func (r OptRow) Selection(v float64) int { return r.toSel(v) }

func radioMinus1(choices ...int) OptRow {
	return OptRow{Kind: OptRadio, Choices: choices,
		toValue: func(s int) float64 { return float64(s - 1) },
		toSel:   func(v float64) int { return int(v) + 1 }}
}

func slider(label int, key string, steps int, toV func(int) float64, toS func(float64) int) OptRow {
	return OptRow{Label: label, Kind: OptSlider, Key: key, Steps: steps, toValue: toV, toSel: toS}
}

func radio(label int, key string, r OptRow) OptRow { r.Label, r.Key = label, key; return r }

// ContrastValue and GammaValue are the piecewise slider mappings of 0x74A700.
func ContrastValue(s int) float64 {
	if s <= 50 {
		return float64(s)*0.01 + 0.5
	}
	return float64(s-50)*0.04 + 1.0
}

// GammaValue maps the slider (0..100) to the gamma 0.5..6.0.
func GammaValue(s int) float64 {
	switch {
	case s <= 50:
		return float64(s)*0.01 + 0.5
	case s <= 75:
		return float64(s-50)*0.08 + 1.0
	}
	return float64(s-75)*0.12 + 3.0
}

func invert(f func(int) float64, steps int) func(float64) int {
	return func(v float64) int {
		best, bd := 0, math.MaxFloat64
		for s := 0; s <= steps; s++ {
			if d := math.Abs(f(s) - v); d < bd {
				best, bd = s, d
			}
		}
		return best
	}
}

// OptionRows returns the rows of a sub page.
func OptionRows(page int) []OptRow {
	id := func(v int) float64 { return float64(v) }
	idi := func(v float64) int { return int(math.Round(v)) }
	pct := func(label int, key string) OptRow {
		return slider(label, key, 100, func(s int) float64 { return id(s) }, idi)
	}
	onOff := func(label int, key string) OptRow { return radio(label, key, radioMinus1(2, 1)) } // Off(2) / On(1)
	switch page {
	case OptAudio:
		return []OptRow{pct(3, "MusicVolume"), pct(30, "EnvironmentVolume"), pct(4, "SoundVolume"), onOff(5, "Sound3D")}
	case OptVideo:
		bright := slider(22, "Brightness", 100, func(s int) float64 { return float64(s-50) * 0.02 }, func(v float64) int { return int(math.Round(v/0.02)) + 50 })
		dd := slider(25, "DrawDistance", 20, func(s int) float64 { return float64(s*0x3C00/20 + 0x401) },
			func(v float64) int { return (int(v) - 0x401) * 20 / 0x3C00 })
		gd := slider(26, "GrassDrawDistance", 100, func(s int) float64 { return float64(s * 20) }, func(v float64) int { return int(v) / 20 })
		return []OptRow{bright,
			slider(23, "Contrast", 100, ContrastValue, invert(ContrastValue, 100)),
			slider(24, "Gamma", 100, GammaValue, invert(GammaValue, 100)),
			dd, onOff(28, "GrassEnabled"), gd, pct(27, "GrassDensity"),
			radio(29, "ShadowLevel", radioMinus1(18, 19, 20, 21))}
	case OptInput:
		method := OptRow{Kind: OptRadio, Choices: []int{12, 13, 14},
			toValue: func(s int) float64 { return [...]float64{0, 3, 1}[max(1, min(3, s))-1] }, // keyboard 0, +mouse 3, gamepad 1
			toSel: func(v float64) int {
				switch int(v) {
				case 3:
					return 2
				case 1:
					return 3
				}
				return 1
			}}
		return []OptRow{radio(15, "InputMethod", method),
			slider(16, "MouseSensitivity", 20, func(s int) float64 { return float64(s-10) / 10 }, func(v float64) int { return int(math.Round(v*10)) + 10 }),
			radio(17, "InvertMouse", radioMinus1(47, 48)),
			slider(49, "RidingCameraAngle", 180, func(s int) float64 { return float64(s) }, idi),
			radio(52, "RidingMode", radioMinus1(53, 54))}
	case OptGame:
		return []OptRow{radio(46, "GameLevel", radioMinus1(6, 7, 8, 51)),
			radio(55, "MeleeAutoTargetOff", radioMinus1(1, 2))} // On = 0, Off = 1
	}
	return nil
}

// optPageStrings is the OPTMENU title / button string of each page.
// The remap page keeps the main page's title (0x73D2C0 default case).
var optPageStrings = map[int]int{OptMain: 34, OptVideo: 35, OptAudio: 36, OptInput: 37, OptGame: 38, OptRemapPage: 34}

// Geometry [C unless marked].
const (
	optRowY0      = 243 // label rect y of the first row, pitch 52
	optRowPitch   = 52
	optLabelRight = 372 // label rect (-100..412): text right aligned at x2-40 [C: i37 sec 6]
	optCtlX       = 448 // controls start at x = 448, 464 x 52 [C: i37 sec 6]
	optCtlW       = 464
	optCtlH       = 52
	optCtlDY      = -7 // control y = label y - 7
	// Slider/spinner internals relative to the control origin [C: i37 sec 6].
	optArrowLDX, optArrowRDX, optArrowDY = 35, 390, 11
	optDragX0, optDragX1                 = 80, 380 // drag area x range
	optBarDX, optBarDY, optBarH          = 76, 10, 24
	optMarkDX, optMarkDY                 = 74, 8
	optTrackW                            = 300
	optBottomY                           = 712
	optMainBtnX                          = 256
	optMainBtnY0                         = 320 // [S] four 512x64 buttons; which y goes to which button is [S]
	optMainPitch                         = 80
	optTitleY                            = 180 // title box (0,180)-(1024,210) on the top LONGBAR [C: i37 sec 6]
	optTitleH                            = 30
)

// Option button ids.
const (
	OptBack    = "back"
	OptDefault = "default"
	OptRemap   = "remap"
	optPageBtn = "page" // "page1".."page4"
	optSlide   = "sl"   // "sl<row>"
	optChoice  = "ch"   // "ch<row>_<choice>"
)

// OptionsModel is the options menu state.
type OptionsModel struct {
	Page    int
	Shift   int // 0 or MissionShift
	Store   OptionsStore
	Hover   string
	Pressed bool
	// CursorY is the canvas cursor y and HasCursor whether it is known: a
	// row label is highlighted (+0x8B, set by the page updates 0x7413E0 /
	// 0x742C80 / 0x745B10 / 0x74A700) while the cursor lies in the band
	// (0, y1)-(1024, y2) of its control widget, both ends inclusive.
	CursorY   float32
	HasCursor bool

	// Widgets is the state the option menu's widget objects keep between
	// openings: they are built once by the ctor 0x73BA80, whose only caller
	// is the start-up init list 0x46F3A0, so the slider timers of 0x760DF0
	// and the remap category spinner +0x100 (0x745B10 never resets it)
	// outlive a menu opening. The engine passes one shared OptionWidgets to
	// every model; nil gives the model its own. holdArrow is the arrow
	// button whose pressed flag (+0x8A) is set ("sl<row>" plus "l" or "r"),
	// "" when none.
	Widgets   *OptionWidgets
	holdArrow string

	// Remap is the key table behind the REMAP KEYS page; without one the
	// REMAP KEYS button stays inert. remapIDs are the listed row ids +0x110
	// and capture the row waiting for an input, 1-based (+0x114 plus one,
	// 0 = none); the category spinner selection lives in Widgets.
	Remap    RemapStore
	remapIDs []int
	capture  int
}

// sliderHold is one slider widget's hold timer (+0x95) and repeat carry
// (+0x91), both in real ms. Nothing in 0x760DF0 clears the hold timer, so
// once a slider's arrows were held for 300 ms in total every later hold
// repeats at once.
type sliderHold struct{ held, carry int }

// OptionWidgets is the persistent widget state of the option menu: the
// sliderHold of every slider, keyed by page and row, and the remap category
// spinner selection +0x100 (1-based, 0 = the ctor's 1). The zero value is
// ready to use.
type OptionWidgets struct {
	hold     map[[2]int]*sliderHold
	remapSel int
}

// widgets returns the model's persistent widget state.
func (m *OptionsModel) widgets() *OptionWidgets {
	if m.Widgets == nil {
		m.Widgets = &OptionWidgets{}
	}
	return m.Widgets
}

// Slider arrow auto-repeat [C 0x760DF0: cmp 0x12C at 0x760EF8, doubles
// 0x9DF8A0 = 2000.0 and 0x9DF8B0 = 0.4 at 0x760F38].
const (
	optHoldMs     = 300
	optRepeatNum  = 2000.0
	optRepeatMult = 0.4
)

// sliderArrow reports which arrow of a slider row the canvas x is on:
// -1 left, +1 right, 0 the drag area.
func sliderArrow(x float32) int {
	rel := int(x) - optCtlX
	switch {
	case rel < optDragX0-5:
		return -1
	case rel > optDragX1+5:
		return 1
	}
	return 0
}

func (m *OptionsModel) sliderHold(row int) *sliderHold {
	w := m.widgets()
	if w.hold == nil {
		w.hold = map[[2]int]*sliderHold{}
	}
	k := [2]int{m.Page, row}
	if w.hold[k] == nil {
		w.hold[k] = &sliderHold{}
	}
	return w.hold[k]
}

// OptionHold is the held-arrow branch of the slider input 0x760DF0, run once
// per frame after the click test: while the left button stays down on the
// arrow that was pressed (button +0x8A) and the cursor is inside it, the hold
// timer +0x95 counts real ms up to 300; after that the carry +0x91 counts
// and, when it reaches ftol(2000 / ((max - min) * 0.4)) ms, the slider moves
// one step (clamped) and the carry drops by that interval: one step per
// frame at most, as in the original. down is the left button state, id the
// button under the cursor and x the canvas x.
func OptionHold(m *OptionsModel, id string, x float32, down bool, dtMs int) {
	if !down {
		m.holdArrow = ""
		return
	}
	if m.holdArrow == "" || !strings.HasPrefix(id, optSlide) {
		return
	}
	dir := sliderArrow(x)
	if dir == 0 || id+map[int]string{-1: "l", 1: "r"}[dir] != m.holdArrow {
		return
	}
	i, _ := strconv.Atoi(id[len(optSlide):])
	rows := OptionRows(m.Page)
	if i >= len(rows) || rows[i].Kind != OptSlider {
		return
	}
	r, st := rows[i], m.sliderHold(i)
	if st.held < optHoldMs {
		st.held += dtMs
		return
	}
	st.carry += dtMs
	iv := int(optRepeatNum / (float64(r.Steps) * optRepeatMult))
	if st.carry < iv {
		return
	}
	cur := r.Selection(m.Store.Get(r.Key))
	if next := cur + dir; next >= 0 && next <= r.Steps {
		m.Store.Set(r.Key, r.Value(next))
	}
	st.carry -= iv
}

// Row label widget 0x73E990 [C: dq 0x73E990; rect from 0x748B10 /
// 0x74BC50: (-612, y)-(-100, y+56) sliding to x1 = -100, so x2 = 412]:
// S_OT (MENU_B) at the rect origin, the text right aligned at (x2 - 40,
// y1 + 8); while highlighted (+0x8B) two DIAMOND (MENU_B) at (x2 - 35,
// y1 + 14) and (x2 - textW - 67, y1 + 14), textW the label's width in the
// label font.
const (
	optLabelX1      = -100
	optLabelX2      = optLabelRight + 40
	optLabelTextDY  = 8
	optDiamondDY    = 14
	optDiamondRight = 35
	optDiamondLeft  = 67
)

// optLabel queues one row label of 0x73E990 at rect y.
func optLabel(out *DrawList, a Assets, text string, y int, lit bool) {
	out.Sprite(1, tblMenuBtn, "S_OT", optLabelX1, y)
	out.Num(1, FontScreenBody, text, optLabelRight, y+optLabelTextDY, White)
	if !lit {
		return
	}
	w := 0
	if f, err := a.Font(FontScreenBody); err == nil && f != nil {
		w = MeasureText(f, text)
	}
	out.Sprite(1, tblMenuBtn, "DIAMOND", optLabelX2-optDiamondRight, y+optDiamondDY)
	out.Sprite(1, tblMenuBtn, "DIAMOND", optLabelX2-w-optDiamondLeft, y+optDiamondDY)
}

// OptionButtons returns the hit rectangles in draw order. Slider rows are one
// rectangle (the click position picks the step); radio rows one per choice.
func OptionButtons(a Assets, m *OptionsModel) []Button {
	sh := m.Shift
	if m.Page == OptMain {
		var bs []Button
		for p := OptVideo; p <= OptGame; p++ {
			bs = append(bs, Button{ID: optPageBtn + strconv.Itoa(p), Rect: Rect{optMainBtnX, optMainBtnY0 + optMainPitch*(p-1) + sh, 512, 64}, Label: a.String("OPTMENU", optPageStrings[p])})
		}
		return append(bs, Button{ID: OptBack, Rect: Rect{462, optBottomY + sh, 100, 30}, Label: a.String("OPTMENU", 39)})
	}
	if m.Page == OptRemapPage {
		return remapButtons(a, m)
	}
	var bs []Button
	for i, r := range OptionRows(m.Page) {
		y := optRowY0 + optRowPitch*i + optCtlDY + sh
		if r.Kind == OptSlider {
			bs = append(bs, Button{ID: optSlide + strconv.Itoa(i), Rect: Rect{optCtlX, y, optCtlW, optCtlH}})
			continue
		}
		// "Radio" = spinner: one value, two arrows [C: i37 sec 6].
		bs = append(bs,
			Button{ID: optChoice + strconv.Itoa(i) + "_l", Rect: Rect{optCtlX, y, optCtlW / 2, optCtlH}},
			Button{ID: optChoice + strconv.Itoa(i) + "_r", Rect: Rect{optCtlX + optCtlW/2, y, optCtlW / 2, optCtlH}})
	}
	by := optBottomY + sh
	switch m.Page {
	case OptGame:
		bs = append(bs, Button{ID: OptBack, Rect: Rect{462, by, 100, 30}, Label: a.String("OPTMENU", 39)})
	case OptInput:
		// REMAP KEYS / DEFAULT / BACK at 212 / 437 / 662, 150 x 30 [C: i37 sec 6].
		bs = append(bs,
			Button{ID: OptRemap, Rect: Rect{212, by, 150, 30}, Label: a.String("OPTMENU", 11), Disabled: m.Remap == nil},
			Button{ID: OptDefault, Rect: Rect{437, by, 150, 30}, Label: a.String("OPTMENU", 33)},
			Button{ID: OptBack, Rect: Rect{662, by, 150, 30}, Label: a.String("OPTMENU", 39)})
	default: // video, audio: DEFAULT 387, BACK 537
		bs = append(bs,
			Button{ID: OptDefault, Rect: Rect{387, by, 100, 30}, Label: a.String("OPTMENU", 33)},
			Button{ID: OptBack, Rect: Rect{537, by, 100, 30}, Label: a.String("OPTMENU", 39)})
	}
	return bs
}

// OptionClick applies a click at canvas x on button id; it reports whether
// the options menu should close (BACK on the main page).
func OptionClick(a Assets, m *OptionsModel, id string, x float32) (closed bool) {
	if m.Page == OptRemapPage {
		remapClick(m, id)
		return false
	}
	switch {
	case id == OptRemap:
		// 0x745B10 page 3: list the spinner's category (0x7478A0), open page 5.
		if m.Remap != nil {
			remapRebuild(m)
			m.capture = 0
			m.Page = OptRemapPage
		}
	case id == OptBack:
		if m.Page == OptMain {
			return true
		}
		m.Page = OptMain // Esc / BACK on a sub page: back to the main page
	case id == OptDefault:
		for _, r := range OptionRows(m.Page) {
			m.Store.Set(r.Key, m.Store.Default(r.Key))
		}
	case strings.HasPrefix(id, optPageBtn):
		if p, err := strconv.Atoi(id[len(optPageBtn):]); err == nil {
			m.Page = p
		}
	case strings.HasPrefix(id, optSlide):
		i, _ := strconv.Atoi(id[len(optSlide):])
		if rows := OptionRows(m.Page); i < len(rows) {
			r := rows[i]
			cur := r.Selection(m.Store.Get(r.Key))
			rel := int(x) - optCtlX
			m.holdArrow = ""
			switch sliderArrow(x) {
			case -1: // left arrow: one step, clamped; the press clears the repeat carry +0x91 [C 0x760DF0, dis 0x760E7F]
				cur--
				m.holdArrow = id + "l"
				m.sliderHold(i).carry = 0
			case 1: // right arrow: one step, clamped; the carry is kept [C 0x760DF0, dis 0x760FE8-0x761017]
				cur++
				m.holdArrow = id + "r"
			default:
				cur = int(math.Round(float64(rel-optDragX0) / float64(optDragX1-optDragX0) * float64(r.Steps)))
			}
			m.Store.Set(r.Key, r.Value(max(0, min(r.Steps, cur))))
		}
	case strings.HasPrefix(id, optChoice): // "ch<row>_l" / "ch<row>_r": spinner arrows
		parts := strings.SplitN(id[len(optChoice):], "_", 2)
		if len(parts) == 2 {
			i, _ := strconv.Atoi(parts[0])
			if rows := OptionRows(m.Page); i < len(rows) {
				r := rows[i]
				// The type-2 spinner 0x6B4280 wraps at both ends, 1-based
				// [C i57 row 4]: left at 1 goes to the count, right at the
				// count goes to 1.
				m.Store.Set(r.Key, r.Value(spinStep(r.Selection(m.Store.Get(r.Key)), len(r.Choices), parts[1] == "l")))
			}
		}
	}
	return false
}

// spinStep is one arrow click on the type-2 spinner 0x6B4280 (1-based
// index sel of n entries): left below 2 wraps to n, right at n or more wraps
// to 1 [C i57 row 4].
func spinStep(sel, n int, left bool) int {
	if left {
		if sel < 2 {
			return n
		}
		return sel - 1
	}
	if sel >= n {
		return 1
	}
	return sel + 1
}

// OptionEsc is the Esc rule: a sub page returns to the main page, the main
// page closes the menu.
func OptionEsc(m *OptionsModel) (closed bool) {
	if m.Page == OptMain {
		return true
	}
	if m.Page == OptRemapPage { // CANCEL's hotkey: restore (0x4CC220), back to the input page
		m.Remap.Cancel()
		m.Page = OptInput
		return false
	}
	m.Page = OptMain
	return false
}

// BuildOptions draws the current page.
func BuildOptions(a Assets, l Layout, m *OptionsModel) *DrawList {
	out := &DrawList{}
	sh := m.Shift
	out.Sprite(1, TableIngameB, "woodtex", 0, 0)
	out.Sprite(1, TableCommon2, "longbar", 0, optTitleY+sh)
	out.Sprite(1, TableCommon2, "longbar", 0, optBottomY+sh)
	out.BoxText(1, FontScreenLabel, a.String("OPTMENU", optPageStrings[m.Page]), 0, optTitleY+sh, l.W-1, optTitleY+sh+optTitleH-1, White)
	hover := m.Hover
	if m.Page == OptMain {
		for _, b := range OptionButtons(a, m) {
			if b.ID == OptBack {
				mbutton(out, 1, b, stateOf(b.ID, hover, m.Pressed))
				continue
			}
			out.Sprite(1, TableCommon2, "cm"+stateOf(b.ID, hover, m.Pressed).suffix(), b.Rect.X, b.Rect.Y)
			out.BoxText(1, FontScreenLabel, b.Label, b.Rect.X, b.Rect.Y, b.Rect.X+b.Rect.W-1, b.Rect.Y+b.Rect.H-1, White)
		}
		return out
	}
	if m.Page == OptRemapPage {
		buildRemap(out, a, m)
		return out
	}
	// Labels are text on every page, Goudy14(22) white, right aligned at x2-40 [C: i37 sec 6].
	rowFont := FontScreenBody
	for i, r := range OptionRows(m.Page) {
		y := optRowY0 + optRowPitch*i + sh
		cur := r.Selection(m.Store.Get(r.Key))
		cx, cy := optCtlX, y+optCtlDY
		optLabel(out, a, a.String("OPTMENU", r.Label), y, m.HasCursor && m.CursorY >= float32(cy) && m.CursorY <= float32(cy+optCtlH))
		lb, rb := optChoice+strconv.Itoa(i)+"_l", optChoice+strconv.Itoa(i)+"_r"
		over := hover == optSlide+strconv.Itoa(i) || hover == lb || hover == rb
		bar := "PAGE_OT"
		if over {
			bar = "PAGE_OV"
		}
		out.Sprite(1, TableCommon2, bar, cx, cy)
		if r.Kind == OptSlider {
			out.Sprite(1, TableCommon2, "aw_l_ot", cx+optArrowLDX, cy+optArrowDY)
			out.Sprite(1, TableCommon2, "aw_r_ot", cx+optArrowRDX, cy+optArrowDY)
			// fill width ftol(v/(max-min)*300 + 3), mark x + 74 + ftol(v*300/(max-min)) [C].
			fill := int(float64(cur)/float64(max(1, r.Steps))*optTrackW + 3.0)
			out.SpriteCrop(1, TableCommon2, "hl_bar", cx+optBarDX, cy+optBarDY, fill, optBarH)
			out.Sprite(1, TableCommon2, "hl_mark", cx+optMarkDX+int(float64(cur)*optTrackW/float64(max(1, r.Steps))), cy+optMarkDY)
			continue
		}
		out.Sprite(1, TableCommon2, "aw_l"+stateOf(lb, hover, m.Pressed).suffix(), cx+optArrowLDX, cy+optArrowDY)
		out.Sprite(1, TableCommon2, "aw_r"+stateOf(rb, hover, m.Pressed).suffix(), cx+optArrowRDX, cy+optArrowDY)
		if cur >= 1 && cur <= len(r.Choices) {
			out.BoxText(1, rowFont, a.String("OPTMENU", r.Choices[cur-1]), cx, cy, cx+optCtlW-1, cy+optCtlH-1, White)
		}
	}
	for _, b := range OptionButtons(a, m) {
		if b.ID == OptBack || b.ID == OptDefault || b.ID == OptRemap {
			st := stateOf(b.ID, hover, m.Pressed)
			if b.Disabled {
				st = BtnOut
			}
			mbutton(out, 1, b, st)
		}
	}
	return out
}
