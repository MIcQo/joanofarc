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
	Auto    bool // an autosave (original has no protection [C: i37 sec 9])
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
	// Button row: original positions in i32 sec 2 [C]
	saveBtnW, saveBtnH           = 150, 30
	saveBackX, saveActX          = 237, 437 // BACK, SAVE/LOAD
	saveDelX                     = 612      // DELETE
	savePageArrowY               = 652
	saveNextArrowX               = 420      // original spinner at (116,236) [C: i32 sec 2]; Go position, hit rect and sprite now agree
	saveDateY, saveTimeY         = 560, 600 // label y; the value follows 14 px below
	saveMissionY                 = 640
	saveConfirmOKX               = 262
	saveConfirmCancelX           = 462
	saveTitleY                   = 100
	savePageTextX, savePageTextY = 168, 266
	saveEntryLift                = 60 // original lift 52 [C: i32 sec 2]; the description entry sits above the button row
)

// SaveLoadModel is the menu state.
type SaveLoadModel struct {
	Save    bool // true = SAVE page (3), false = LOAD page (4)
	Shift   int  // 0 or MissionShift
	Backend SaveBackend
	Page    int // 0-based
	// Selected is the slot index in the backend list (-1 none); in save mode
	// SelNew selects the "SAVE NEW" row.
	Selected int
	SelNew   bool
	Desc     string // description being typed (save mode)
	Confirm  bool   // delete confirmation open
	Err      string
	Hover    string
	Pressed  bool
}

// NewSaveLoad creates the model; in save mode "SAVE NEW" starts selected.
func NewSaveLoad(save bool, shift int, b SaveBackend) *SaveLoadModel {
	return &SaveLoadModel{Save: save, Shift: shift, Backend: b, Selected: -1, SelNew: save}
}

// rowsOnPage returns the slot indices (backend order, -2 = the SAVE NEW row)
// shown on the current page.
func (m *SaveLoadModel) rows() []int {
	n := len(m.Backend.Slots())
	var all []int
	if m.Save {
		all = append(all, -2)
	}
	for i := 0; i < n; i++ {
		all = append(all, i)
	}
	lo := m.Page * SavePerPage
	if lo >= len(all) {
		return nil
	}
	return all[lo:min(len(all), lo+SavePerPage)]
}

// Pages is the number of pages (at least 1).
func (m *SaveLoadModel) Pages() int {
	n := len(m.Backend.Slots())
	if m.Save {
		n++
	}
	return max(1, (n+SavePerPage-1)/SavePerPage)
}

// Button ids.
const (
	SaveBack    = "back"
	SaveAct     = "act" // SAVE / LOAD
	SaveDelete  = "delete"
	SaveConfirm = "confirm"
	SaveCancel  = "cancel"
	SavePrev    = "prev"
	SaveNext    = "next"
	saveRow     = "slot" // "slot<i>" with i the row on the page
)

// SaveButtons returns the hit rectangles in draw order.
func SaveButtons(a Assets, m *SaveLoadModel) []Button {
	sh := m.Shift
	if m.Confirm {
		return []Button{
			{ID: SaveConfirm, Rect: Rect{saveConfirmOKX, saveBarBottomY + sh, saveBtnW, saveBtnH}, Label: a.String("SAVEMENU", 4)},
			{ID: SaveCancel, Rect: Rect{saveConfirmCancelX, saveBarBottomY + sh, saveBtnW, saveBtnH}, Label: a.String("SAVEMENU", 5)},
		}
	}
	var bs []Button
	for i := range m.rows() {
		bs = append(bs, Button{ID: saveRow + strconv.Itoa(i), Rect: Rect{saveSlotX, saveSlotY0 + saveSlotPitch*i + sh, 464, 36}})
	}
	act := 2
	if m.Save {
		act = 1
	}
	bs = append(bs,
		Button{ID: SaveBack, Rect: Rect{saveBackX, saveBarBottomY + sh, saveBtnW, saveBtnH}, Label: a.String("SAVEMENU", 19)},
		Button{ID: SaveAct, Rect: Rect{saveActX, saveBarBottomY + sh, saveBtnW, saveBtnH}, Label: a.String("SAVEMENU", act), Disabled: !m.canAct()},
		Button{ID: SaveDelete, Rect: Rect{saveDelX, saveBarBottomY + sh, saveBtnW, saveBtnH}, Label: a.String("SAVEMENU", 3), Disabled: !m.canDelete()},
	)
	if m.Page > 0 {
		bs = append(bs, Button{ID: SavePrev, Rect: Rect{120, savePageArrowY + sh, 36, 28}})
	}
	if m.Page+1 < m.Pages() {
		bs = append(bs, Button{ID: SaveNext, Rect: Rect{saveNextArrowX, savePageArrowY + sh, 36, 28}})
	}
	return bs
}

func (m *SaveLoadModel) canAct() bool {
	if m.Save {
		return m.SelNew || (m.Selected >= 0 && !m.slot(m.Selected).Auto)
	}
	return m.Selected >= 0
}

func (m *SaveLoadModel) canDelete() bool {
	return m.Selected >= 0 && !m.slot(m.Selected).Auto
}

func (m *SaveLoadModel) slot(i int) SaveSlot {
	s := m.Backend.Slots()
	if i < 0 || i >= len(s) {
		return SaveSlot{}
	}
	return s[i]
}

// SaveClick applies a click on button id; closed reports that the menu should
// close (BACK, or after a successful load).
func SaveClick(m *SaveLoadModel, id string) (closed bool) {
	m.Err = ""
	switch {
	case id == SaveBack:
		return true
	case id == SavePrev:
		m.Page--
	case id == SaveNext:
		m.Page++
	case id == SaveDelete:
		m.Confirm = true
	case id == SaveCancel:
		m.Confirm = false
	case id == SaveConfirm:
		if err := m.Backend.Delete(m.Selected); err != nil {
			m.Err = err.Error()
		}
		m.Confirm, m.Selected = false, -1
	case id == SaveAct:
		if !m.canAct() {
			return false
		}
		if m.Save {
			target := m.Selected
			if m.SelNew {
				target = -1
			}
			if err := m.Backend.Save(target, m.Desc); err != nil {
				m.Err = err.Error()
				return false
			}
			return true
		}
		if err := m.Backend.Load(m.Selected); err != nil {
			m.Err = err.Error()
			return false
		}
		return true
	case strings.HasPrefix(id, saveRow):
		i, _ := strconv.Atoi(id[len(saveRow):])
		if rows := m.rows(); i < len(rows) {
			if rows[i] == -2 {
				m.Selected, m.SelNew = -1, true
			} else {
				m.Selected, m.SelNew = rows[i], false
				if m.Save {
					m.Desc = m.slot(rows[i]).Name
				}
			}
		}
	}
	return false
}

// TypeRune appends a typed character to the description (save mode).
func (m *SaveLoadModel) TypeRune(r rune) {
	if m.Save && r >= 32 && len([]rune(m.Desc)) < 40 {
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
		sel := (r == -2 && m.SelNew) || (r >= 0 && r == m.Selected)
		st := stateOf(id, m.Hover, m.Pressed)
		if sel {
			st = BtnDown
		}
		out.Sprite(1, TableCommon2, "slot"+st.suffix(), saveSlotX, y)
		name := a.String("SAVEMENU", 9)
		if r >= 0 {
			name = slots[r].Name
		}
		out.BoxText(1, FontScreenBody, name, saveSlotX, y, saveSlotX+463, y+35, White)
	}
	out.TextBox(1, FontScreenBoldBlack, Format(a.String("SAVEMENU", 22), m.Page+1, m.Pages()), savePageTextX, savePageTextY+sh, 200, AlignLeft, White)
	if m.Page > 0 {
		out.Sprite(1, TableCommon2, "aw_l_ot", 120, savePageArrowY+sh)
	}
	if m.Page+1 < m.Pages() {
		out.Sprite(1, TableCommon2, "aw_r_ot", saveNextArrowX, savePageArrowY+sh)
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
	if m.Save {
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
