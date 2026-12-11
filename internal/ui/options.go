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
var optPageStrings = map[int]int{OptMain: 34, OptVideo: 35, OptAudio: 36, OptInput: 37, OptGame: 38}

// Geometry [C unless marked].
const (
	optRowY0      = 243 // label rect y of the first row, pitch 52
	optRowPitch   = 52
	optLabelRight = 412 // label rect (-100..412) is 512 wide; text right aligned at x2-40 [C: i37 sec 6]
	optCtlX       = 448 // controls start at x = 448, 448 wide
	optCtlW       = 448
	optCtlDY      = -7 // control y = label y - 7
	optBottomY    = 712
	optMainBtnX   = 256
	optMainBtnY0  = 320 // [S] four 512x64 buttons; which y goes to which button is [S]
	optMainPitch  = 80
	optTitleY     = 100 // original box (0,180)-(1024,210) [C: i37 sec 6]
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
	var bs []Button
	for i, r := range OptionRows(m.Page) {
		y := optRowY0 + optRowPitch*i + optCtlDY + sh
		if r.Kind == OptSlider {
			bs = append(bs, Button{ID: optSlide + strconv.Itoa(i), Rect: Rect{optCtlX, y, optCtlW, 62}})
			continue
		}
		w := optCtlW / len(r.Choices)
		for c := range r.Choices {
			bs = append(bs, Button{ID: optChoice + strconv.Itoa(i) + "_" + strconv.Itoa(c), Rect: Rect{optCtlX + w*c, y, w, 62}, Label: a.String("OPTMENU", r.Choices[c])})
		}
	}
	by := optBottomY + sh
	if m.Page == OptInput {
		// REMAP KEYS (212,712)-(362,742) [C h5-ui 2.4]; DEFAULT and BACK keep the
		// shared bottom-row slots of every sub page (387 / 537, 100x30) [i37 sec 6 has the original slots 212/437/662; the
		// earlier 437/662 150-wide row was the remap page's CONFIRM/CANCEL row].
		bs = append(bs, Button{ID: OptRemap, Rect: Rect{212, by, 150, 30}, Label: a.String("OPTMENU", 11), Disabled: true}) // remap page not built
	}
	return append(bs,
		Button{ID: OptDefault, Rect: Rect{387, by, 100, 30}, Label: a.String("OPTMENU", 33)},
		Button{ID: OptBack, Rect: Rect{537, by, 100, 30}, Label: a.String("OPTMENU", 39)})
}

// OptionClick applies a click at canvas x on button id; it reports whether
// the options menu should close (BACK on the main page).
func OptionClick(a Assets, m *OptionsModel, id string, x float32) (closed bool) {
	switch {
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
			step := int(math.Round(float64(x-optCtlX) / optCtlW * float64(r.Steps)))
			m.Store.Set(r.Key, r.Value(max(0, min(r.Steps, step))))
		}
	case strings.HasPrefix(id, optChoice):
		var i, c int
		parts := strings.SplitN(id[len(optChoice):], "_", 2)
		if len(parts) == 2 {
			i, _ = strconv.Atoi(parts[0])
			c, _ = strconv.Atoi(parts[1])
			if rows := OptionRows(m.Page); i < len(rows) {
				m.Store.Set(rows[i].Key, rows[i].Value(c+1))
			}
		}
	}
	return false
}

// OptionEsc is the Esc rule: a sub page returns to the main page, the main
// page closes the menu.
func OptionEsc(m *OptionsModel) (closed bool) {
	if m.Page == OptMain {
		return true
	}
	m.Page = OptMain
	return false
}

// BuildOptions draws the current page.
func BuildOptions(a Assets, l Layout, m *OptionsModel) *DrawList {
	out := &DrawList{}
	sh := m.Shift
	out.Sprite(1, TableIngameB, "woodtex", 0, 0)
	out.Sprite(1, TableCommon2, "longbar", 0, 180+sh)
	out.Sprite(1, TableCommon2, "longbar", 0, optBottomY+sh)
	out.BoxText(1, FontScreenLabel, a.String("OPTMENU", optPageStrings[m.Page]), 0, optTitleY+sh, l.W-1, optTitleY+sh+38, White)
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
	// i22 section 6: the audio page (23 text sites) draws Goudy14(22) white. The
	// video/input/game pages draw no text in the original (sprite labels); the Go
	// rows keep text there [C: i37 sec 6, original has text on every page] and use the same font.
	rowFont := FontScreenBody
	for i, r := range OptionRows(m.Page) {
		y := optRowY0 + optRowPitch*i + sh
		out.Num(1, rowFont, a.String("OPTMENU", r.Label), optLabelRight, y, White)
		cur := r.Selection(m.Store.Get(r.Key))
		if r.Kind == OptSlider {
			cy := y + optCtlDY
			out.SpriteCrop(1, TableCommon, "sbhb_ce", optCtlX, cy+29, optCtlW, 4)
			out.Sprite(1, TableCommon, "sb_bull", optCtlX+cur*(optCtlW-24)/max(1, r.Steps), cy+19)
			out.Num(1, FontScreenBody, strconv.Itoa(cur), optCtlX+optCtlW+60, y, White)
			continue
		}
		w := optCtlW / len(r.Choices)
		for c, str := range r.Choices {
			x := optCtlX + w*c
			if c+1 == cur {
				out.Rect(1, x, y+optCtlDY+15, w, 32, selRow)
				out.Sprite(1, TableCommon2, "hl_mark", x, y+optCtlDY+15)
			}
			out.BoxText(1, rowFont, a.String("OPTMENU", str), x, y+optCtlDY+15, x+w-1, y+optCtlDY+46, White)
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
