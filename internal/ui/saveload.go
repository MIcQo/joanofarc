package ui

import (
	"strconv"
	"strings"
	"time"
)

// Save / load menu (F7 = page 3, F8 = page 4; save_menu ctor 0x74CB10,
// per-frame 0x751750) [C geometry: i2 sec 3.7 and h5 sec 4.1; texts SAVEMENU;
// the button row, paging arrows and the delete confirmation positions are
// settled [C: i32 sec 2, i41]]. Ten slot rows per page at (116, 300+40i); the right pane shows the
// file information of the selected slot. Everything that touches files goes
// through SaveBackend (the engine adapts internal/savecompat); the model never
// restores a game itself.

// SaveSlot describes one save file.
type SaveSlot struct {
	Name    string // the player's description (the .SAV header's save name)
	Mission int    // header mission number
	Saved   time.Time
	Auto    bool // an autosave; the original does not protect it from load, delete or overwrite [C: i37 sec 9]
}

// SaveBackend is the file side of the menu.
type SaveBackend interface {
	// Slots lists the saves, newest first.
	Slots() []SaveSlot
	// Save writes slot i (i < 0 = a new slot) with the description.
	Save(i int, desc string) error
	// Load restores slot i; the engine decides what restoring means.
	Load(i int) error
	// Delete removes slot i.
	Delete(i int) error
}

// SavePerPage is the number of slot rows (SLOT_OT widgets 0x346 bytes each).
const SavePerPage = 10

// Geometry [C].
const (
	saveSlotX, saveSlotY0, saveSlotPitch = 116, 300, 40
	saveFrameX, saveFrameY               = 128, 152
	saveBarTopY, saveBarBottomY          = 180, 712
	saveInfoX, saveInfoY                 = 612, 360
	savePicX, savePicY                   = 580, 232
	saveInFrameX, saveInFrameY           = 228, 712 // description entry
	saveInBgX, saveInBgY                 = 286, 722
	saveDescX1, saveDescY1               = 612, 657 // description wrap box (612,657)-(912,713)
	saveDescX2, saveDescY2               = 912, 713
	// Button row: all 150x30 at y 712 [C: i32 sec 2; sets per i37 sec 9].
	saveBtnW, saveBtnH = 150, 30
	saveBackLoadX      = 437 // BACK on the load page
	saveBackSaveX      = 612 // BACK on the save page
	saveNewX           = 262 // SAVE NEW (save page, nothing selected)
	saveActX           = 237 // SAVE / LOAD (a slot selected)
	saveDelX           = 437 // DELETE
	saveCancelX        = 637 // CANCEL (deselect)
	saveConfirmOKX     = 262 // CONFIRM (delete confirmation)
	saveConfirmCancelX = 612 // CANCEL (delete confirmation)
	// Spinner (116,236): bar PAGE_OT / PAGE_OV 464x52, arrows aw_l at (151,247)
	// and aw_r at (506,247) [C: i32 sec 2].
	saveSpinX, saveSpinY, saveSpinW, saveSpinH = 116, 236, 464, 52
	saveArrowLX, saveArrowRX, saveArrowY       = 151, 506, 247
	saveDateY, saveTimeY                       = 560, 600 // label y; the value follows 14 px below
	saveMissionY                               = 640
	saveTitleY                                 = 100
	saveEntryLift                              = 52 // IN_FRAME (228,712)->(228,660) [C: i32 sec 2]
)

// SaveLoadModel is the menu state.
type SaveLoadModel struct {
	Save    bool // true = SAVE page (3), false = LOAD page (4)
	Shift   int  // 0 or MissionShift
	Backend SaveBackend
	Page    int // 0-based
	// Selected is the slot index in the backend list (-1 none).
	Selected int
	Desc     string // description being typed (save mode)
	Confirm  bool   // delete confirmation open (sub-state 1)
	// Naming is sub-state 2 of the handler 0x74F230: the description entry is
	// lifted and takes keys. NewSlot tells SAVE NEW (a new file) from SAVE on a
	// selected row (overwrite) [C: i37 sec 9].
	// While naming, SAVE NEW and the 437 button hide and CONFIRM (+0x3C12,
	// 262,712; Enter) and CANCEL (+0x3F58, 612,712; Esc) show [C i57 row 7].
	Naming  bool
	NewSlot bool
	lastRow string // double click tracking
	lastMs  int64
	Err     string
	Hover   string
	Pressed bool
}

// NewSaveLoad creates the model; nothing is selected.
func NewSaveLoad(save bool, shift int, b SaveBackend) *SaveLoadModel {
	return &SaveLoadModel{Save: save, Shift: shift, Backend: b, Selected: -1}
}

// rows returns the slot indices (backend order) shown on the current page.
func (m *SaveLoadModel) rows() []int {
	n := len(m.Backend.Slots())
	lo := m.Page * SavePerPage
	if lo >= n {
		return nil
	}
	hi := min(n, lo+SavePerPage)
	all := make([]int, 0, hi-lo)
	for i := lo; i < hi; i++ {
		all = append(all, i)
	}
	return all
}

// Pages is ceil(count/10), at least 1 ("PAGE i OF n", i32 sec 2).
func (m *SaveLoadModel) Pages() int {
	n := len(m.Backend.Slots())
	return max(1, (n+SavePerPage-1)/SavePerPage)
}

// Button ids.
const (
	SaveBack    = "back"
	SaveNew     = "new" // SAVE NEW
	SaveAct     = "act" // SAVE / LOAD
	SaveDelete  = "delete"
	SaveConfirm = "confirm"
	SaveCancel  = "cancel"
	SavePrev    = "prev"
	SaveNext    = "next"
	saveRow     = "slot" // "slot<i>" with i the row on the page
)

// SaveButtons returns the hit rectangles in draw order. The button sets follow
// the handler 0x74F230 [C: i37 sec 9]: nothing selected = BACK (+ SAVE NEW on
// the save page); a slot selected = SAVE / LOAD, DELETE, CANCEL; delete
// confirmation = CONFIRM, CANCEL.
func SaveButtons(a Assets, m *SaveLoadModel) []Button {
	y := saveBarBottomY + m.Shift
	btn := func(id string, x, str int) Button {
		return Button{ID: id, Rect: Rect{x, y, saveBtnW, saveBtnH}, Label: a.String("SAVEMENU", str)}
	}
	if m.Naming || m.Confirm {
		// Sub-state 2 (naming) and the delete confirmation both show CONFIRM
		// and CANCEL at 262 / 612 [C i57 row 7: 0x74F230]; text ids 4 / 5 [S].
		return []Button{btn(SaveConfirm, saveConfirmOKX, 4), btn(SaveCancel, saveConfirmCancelX, 5)}
	}
	var bs []Button
	for i := range m.rows() {
		bs = append(bs, Button{ID: saveRow + strconv.Itoa(i), Rect: Rect{saveSlotX, saveSlotY0 + saveSlotPitch*i + m.Shift, 464, 36}})
	}
	// Spinner arrows: the hit rect is the sprite's size.
	arrow := func(id, sprite string, x int) Button {
		w, h := 36, 28
		if r, ok := a.Sprite(TableCommon2, sprite); ok {
			w, h = r.Width, r.Height
		}
		return Button{ID: id, Rect: Rect{x, saveArrowY + m.Shift, w, h}}
	}
	bs = append(bs, arrow(SavePrev, "aw_l_ot", saveArrowLX), arrow(SaveNext, "aw_r_ot", saveArrowRX))
	act := 2
	if m.Save {
		act = 1
	}
	switch {
	case m.Selected >= 0:
		bs = append(bs, btn(SaveAct, saveActX, act), btn(SaveDelete, saveDelX, 3), btn(SaveCancel, saveCancelX, 5))
	case m.Save:
		bs = append(bs, btn(SaveBack, saveBackSaveX, 19), btn(SaveNew, saveNewX, 9))
	default:
		bs = append(bs, btn(SaveBack, saveBackLoadX, 19))
	}
	return bs
}

func (m *SaveLoadModel) slot(i int) SaveSlot {
	s := m.Backend.Slots()
	if i < 0 || i >= len(s) {
		return SaveSlot{}
	}
	return s[i]
}

// SaveClick applies a click on button id; closed reports that the menu should
// close (BACK, or after a successful load / save).
func SaveClick(m *SaveLoadModel, id string) (closed bool) {
	m.Err = ""
	switch {
	case id == SaveBack:
		return true
	case id == SavePrev:
		// The page spinner is the type-2 widget 0x6B4280: it wraps at both
		// ends [C i57 row 8].
		m.Page = spinStep(m.Page+1, m.Pages(), true) - 1
		m.Selected = -1
	case id == SaveNext:
		m.Page = spinStep(m.Page+1, m.Pages(), false) - 1
		m.Selected = -1
	case id == SaveDelete:
		if m.Selected >= 0 {
			m.Confirm = true
		}
	case id == SaveConfirm && m.Naming:
		return SaveEnter(m)
	case id == SaveCancel && m.Naming:
		m.Naming = false
	case id == SaveCancel:
		if m.Confirm {
			m.Confirm = false
		} else {
			m.Selected = -1
		}
	case id == SaveConfirm:
		if err := m.Backend.Delete(m.Selected); err != nil {
			m.Err = err.Error()
		}
		m.Confirm, m.Selected = false, -1
	case id == SaveNew:
		m.Naming, m.NewSlot, m.Desc = true, true, "" // the entry lifts, empty buffer
	case id == SaveAct:
		if m.Selected < 0 {
			return false
		}
		if m.Save {
			m.Naming, m.NewSlot, m.Desc = true, false, m.slot(m.Selected).Name // edit buffer = the row's description
			return false
		}
		if err := m.Backend.Load(m.Selected); err != nil {
			m.Err = err.Error()
			return false
		}
		return true
	case strings.HasPrefix(id, saveRow):
		i, _ := strconv.Atoi(id[len(saveRow):])
		if rows := m.rows(); i < len(rows) {
			m.Selected = rows[i]
		} else {
			m.Selected = -1 // a click past the last save deselects
		}
	}
	return false
}

// doubleClickMs is the double click interval [H: the Windows default; the
// original asks the OS].
const doubleClickMs = 500

// SaveClickAt is SaveClick with the double click rule: a second click on the
// same save row of the load page loads it at once (0x7563F0) [C: i37 sec 9].
func SaveClickAt(m *SaveLoadModel, id string, nowMs int64) (closed bool) {
	dbl := strings.HasPrefix(id, saveRow) && id == m.lastRow && nowMs-m.lastMs <= doubleClickMs
	m.lastRow, m.lastMs = "", 0
	if strings.HasPrefix(id, saveRow) {
		m.lastRow, m.lastMs = id, nowMs
	}
	closed = SaveClick(m, id)
	if dbl && !m.Save && m.Selected >= 0 && !closed {
		m.lastRow = ""
		return SaveClick(m, SaveAct)
	}
	return closed
}

// SaveEnter is the Enter key: it commits the name entry (a new file for SAVE
// NEW, the selected record otherwise) or confirms a delete [C: i37 sec 9].
func SaveEnter(m *SaveLoadModel) (closed bool) {
	switch {
	case m.Naming:
		i := m.Selected
		if m.NewSlot {
			i = -1
		}
		if err := m.Backend.Save(i, m.Desc); err != nil {
			m.Err = err.Error()
			m.Naming = false
			return false
		}
		m.Naming = false
		return true
	case m.Confirm:
		SaveClick(m, SaveConfirm)
	}
	return false
}

// SaveEsc is Esc: sub-state 2 or 1 back to the list, a selected row is
// deselected, otherwise the menu closes [C: i37 sec 9].
func SaveEsc(m *SaveLoadModel) (closed bool) {
	switch {
	case m.Naming:
		m.Naming = false
	case m.Confirm:
		m.Confirm = false
	case m.Selected >= 0:
		m.Selected = -1
	default:
		return true
	}
	return false
}

// TypeRune appends a typed character to the description (save mode).
func (m *SaveLoadModel) TypeRune(r rune) {
	if m.Save && m.Naming && r >= 32 && len([]rune(m.Desc)) < 40 {
		m.Desc += string(r)
	}
}

// Backspace deletes the last description character.
func (m *SaveLoadModel) Backspace() {
	if rs := []rune(m.Desc); len(rs) > 0 {
		m.Desc = string(rs[:len(rs)-1])
	}
}

// missionName is SAVEMENU 10 ("Free Mission") for 0 and 11..18 for missions 1..8.
func missionName(a Assets, mission int) string {
	if mission < 0 || mission > 8 {
		return ""
	}
	return a.String("SAVEMENU", 10+mission)
}

// BuildSaveLoad draws the menu.
func BuildSaveLoad(a Assets, l Layout, m *SaveLoadModel) *DrawList {
	out := &DrawList{}
	sh := m.Shift
	out.Sprite(1, TableIngameB, "woodtex", 0, 0)
	out.Sprite(1, TableCommon2, "frame", saveFrameX, saveFrameY+sh)
	out.Sprite(1, TableCommon2, "longbar", 0, saveBarTopY+sh)
	out.Sprite(1, TableCommon2, "longbar", 0, saveBarBottomY+sh)
	title := a.String("SAVEMENU", 20)
	if m.Save {
		title = a.String("SAVEMENU", 6)
	}
	out.BoxText(1, FontScreenLabel, title, 0, saveTitleY+sh, l.W-1, saveTitleY+sh+38, White)

	slots := m.Backend.Slots()
	for i, r := range m.rows() {
		y := saveSlotY0 + saveSlotPitch*i + sh
		id := saveRow + strconv.Itoa(i)
		sel := r == m.Selected
		st := stateOf(id, m.Hover, m.Pressed)
		if sel {
			st = BtnDown
		}
		out.Sprite(1, TableCommon2, "slot"+st.suffix(), saveSlotX, y)
		out.BoxText(1, FontScreenBody, slots[r].Name, saveSlotX, y, saveSlotX+463, y+35, White)
	}
	// Page spinner (116,236): PAGE_OT / PAGE_OV bar, text centred, arrows.
	spin := m.Hover == SavePrev || m.Hover == SaveNext
	bar := "PAGE_OT"
	if spin {
		bar = "PAGE_OV"
	}
	out.Sprite(1, TableCommon2, bar, saveSpinX, saveSpinY+sh)
	out.BoxText(1, FontScreenBody, Format(a.String("SAVEMENU", 22), m.Page+1, m.Pages()), saveSpinX, saveSpinY+sh, saveSpinX+saveSpinW-1, saveSpinY+sh+saveSpinH-1, White)
	for _, ar := range [...]struct{ id, side string }{{SavePrev, "aw_l"}, {SaveNext, "aw_r"}} {
		x := saveArrowLX
		if ar.id == SaveNext {
			x = saveArrowRX
		}
		out.Sprite(1, TableCommon2, ar.side+stateOf(ar.id, m.Hover, m.Pressed).suffix(), x, saveArrowY+sh)
	}

	// File information of the selected slot.
	out.Sprite(1, TableSaveMenu, "pic", savePicX, savePicY+sh)
	out.Sprite(1, TableSaveMenu, "info", saveInfoX, saveInfoY+sh)
	out.BoxText(1, FontScreenBoldBlack, a.String("SAVEMENU", 23), saveInfoX, saveInfoY+sh-28, saveInfoX+299, saveInfoY+sh-1, White)
	if m.Selected >= 0 && m.Selected < len(slots) {
		s := slots[m.Selected]
		out.TextBox(1, FontScreenBoldBlack, a.String("SAVEMENU", 24), saveInfoX, saveDateY+sh, 300, AlignLeft, White)
		out.TextBox(1, FontScreenBody, s.Saved.Format("2006-01-02"), saveInfoX, saveDateY+14+sh, 300, AlignLeft, White)
		out.TextBox(1, FontScreenBoldBlack, a.String("SAVEMENU", 25), saveInfoX, saveTimeY+sh, 300, AlignLeft, White)
		out.TextBox(1, FontScreenBody, s.Saved.Format("15:04"), saveInfoX, saveTimeY+14+sh, 300, AlignLeft, White)
		out.TextBox(1, FontScreenBody, a.String("SAVEMENU", 21)+" "+missionName(a, s.Mission), saveInfoX, saveMissionY+sh, 300, AlignLeft, White)
		out.TextBoxEx(1, FontScreenBody, s.Name, saveDescX1, saveDescY1+sh, saveDescX2-saveDescX1, AlignLeft, White, 2, 0)
	}
	if m.Save && m.Naming {
		out.Sprite(1, TableSaveMenu, "in_frame", saveInFrameX, saveInFrameY-saveEntryLift+sh)
		out.Sprite(1, TableSaveMenu, "in_bg", saveInBgX, saveInBgY-saveEntryLift+sh)
		text := m.Desc
		if text == "" {
			text = a.String("SAVEMENU", 8)
		}
		out.TextBox(1, FontScreenBody, text, saveInBgX+4, saveInBgY-saveEntryLift+sh+6, 440, AlignLeft, White)
	}
	if m.Err != "" {
		out.TextBox(1, FontScreenSmall, m.Err, saveInfoX, 280+sh, 300, AlignLeft, White)
	}
	if m.Confirm {
		out.TextBoxEx(2, FontScreenBody, a.String("SAVEMENU", 7), 262, 330+sh, 500, AlignCenter, White, 2, 0)
	}
	for _, b := range SaveButtons(a, m) {
		if b.Label == "" {
			continue
		}
		st := stateOf(b.ID, m.Hover, m.Pressed)
		if b.Disabled {
			st = BtnOut
		}
		mbutton(out, 1, b, st)
	}
	return out
}
