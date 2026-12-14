package ui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// fakeRemap is a RemapStore that records the calls of the page.
type fakeRemap struct {
	keys  map[int]string
	calls []string
}

func (f *fakeRemap) Rows(method, category int) []int {
	f.calls = append(f.calls, fmt.Sprintf("rows %d %d", method, category))
	return []int{category*10 + 1, category*10 + 2, category*10 + 3}
}
func (f *fakeRemap) ActionName(id int) string { return fmt.Sprintf("Action %d", id) }
func (f *fakeRemap) KeyName(method, id int) string {
	if k, ok := f.keys[id]; ok {
		return k
	}
	return fmt.Sprintf("Key %d/%d", method, id)
}
func (f *fakeRemap) Set(method, id, kind int, code uint32) {
	f.calls = append(f.calls, fmt.Sprintf("set %d %d %d %#x", method, id, kind, code))
}
func (f *fakeRemap) Default(method int) { f.calls = append(f.calls, fmt.Sprintf("default %d", method)) }
func (f *fakeRemap) Confirm()           { f.calls = append(f.calls, "confirm") }
func (f *fakeRemap) Cancel()            { f.calls = append(f.calls, "cancel") }

func (f *fakeRemap) take() []string { c := f.calls; f.calls = nil; return c }

func remapModel(method float64) (*OptionsModel, *fakeRemap) {
	r := &fakeRemap{}
	return &OptionsModel{Page: OptInput, Store: memStore{"InputMethod": method}, Remap: r}, r
}

// The REMAP KEYS button opens page 5 with the spinner's category listed; the
// page buttons sit where 0x7435E0 / 0x748540 put them; CONFIRM, DEFAULT,
// CANCEL and Esc call 0x4CC380, 0x4CB410, 0x4CC220.
func TestRemapPageFlow(t *testing.T) {
	a := newFake()
	m, r := remapModel(3)
	for _, b := range OptionButtons(a, m) {
		if b.ID == OptRemap && b.Disabled {
			t.Fatal("REMAP KEYS must be live with a key table")
		}
	}
	OptionClick(a, m, OptRemap, 0)
	if m.Page != OptRemapPage || !reflect.DeepEqual(r.take(), []string{"rows 3 0"}) {
		t.Fatalf("open: page %d", m.Page)
	}
	want := map[string]Rect{
		"rk0": {116, 300, 464, 30}, "rk2": {116, 380, 464, 30},
		"rc_l": {116, 236, 232, 52}, "rc_r": {348, 236, 232, 52},
		OptConfirm: {212, 712, 150, 30}, OptDefault: {437, 712, 150, 30}, OptCancel: {662, 712, 150, 30},
	}
	got := map[string]Rect{}
	for _, b := range OptionButtons(a, m) {
		got[b.ID] = b.Rect
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s at %v, want %v", id, got[id], w)
		}
	}
	if _, ok := got["rk3"]; ok {
		t.Error("only listed rows have buttons")
	}
	m.Shift = MissionShift
	if b := OptionButtons(a, m)[0]; b.Rect.Y != 300-48 {
		t.Errorf("mission layout row y %d", b.Rect.Y)
	}
	m.Shift = 0

	// The spinner wraps like the type-2 widget and rebuilds the list.
	OptionClick(a, m, "rc_l", 0)
	if m.remapCat() != 7 || !reflect.DeepEqual(r.take(), []string{"rows 3 6"}) {
		t.Fatalf("left from 1 wraps to 7: %d", m.remapCat())
	}
	OptionClick(a, m, "rc_r", 0)
	OptionClick(a, m, "rc_r", 0)
	if m.remapCat() != 2 || !reflect.DeepEqual(r.take(), []string{"rows 3 0", "rows 3 1"}) {
		t.Fatalf("category %d", m.remapCat())
	}
	// DEFAULT resets the method and stays (no list rebuild).
	OptionClick(a, m, OptDefault, 0)
	if m.Page != OptRemapPage || !reflect.DeepEqual(r.take(), []string{"default 3"}) {
		t.Fatal("default")
	}
	OptionClick(a, m, OptConfirm, 0)
	if m.Page != OptInput || !reflect.DeepEqual(r.take(), []string{"confirm"}) {
		t.Fatal("confirm returns to the input page")
	}
	// The category survives the round trip (same widget).
	OptionClick(a, m, OptRemap, 0)
	if !reflect.DeepEqual(r.take(), []string{"rows 3 1"}) {
		t.Fatal("reopen lists the kept category")
	}
	OptionClick(a, m, OptCancel, 0)
	if m.Page != OptInput || !reflect.DeepEqual(r.take(), []string{"cancel"}) {
		t.Fatal("cancel")
	}
	OptionClick(a, m, OptRemap, 0)
	r.take()
	if OptionEsc(m) || m.Page != OptInput || !reflect.DeepEqual(r.take(), []string{"cancel"}) {
		t.Fatal("Esc is CANCEL's hotkey")
	}
	// Without a key table the button does nothing.
	m.Remap = nil
	OptionClick(a, m, OptRemap, 0)
	if m.Page != OptInput {
		t.Fatal("no key table, no page")
	}
}

// The capture branch of 0x745B10 per input method.
func TestRemapCapture(t *testing.T) {
	a := newFake()
	open := func(method float64, cat int) (*OptionsModel, *fakeRemap) {
		m, r := remapModel(method)
		m.widgets().remapSel = cat
		OptionClick(a, m, OptRemap, 0)
		OptionClick(a, m, "rk1", 0)
		if !RemapCapturing(m) {
			t.Fatal("a row click starts the capture")
		}
		r.take()
		return m, r
	}
	// Row 1 of the fake list is id 2 in category 1 and 12 in category 2.
	for _, c := range []struct {
		name   string
		method float64
		cat    int
		in     RemapInput
		want   []string
		stays  bool
	}{
		{"idle frame keeps waiting", 0, 1, RemapInput{}, nil, true},
		{"Esc ends without a bind", 3, 1, RemapInput{Key: 1}, nil, false},
		{"keyboard key", 0, 1, RemapInput{Key: 0x10}, []string{"set 0 2 0 0x10"}, false},
		{"keyboard Shift goes to method 3", 0, 1, RemapInput{Mods: ModRShift}, []string{"set 3 2 0 0x2a"}, false},
		{"held Shift is no press", 0, 1, RemapInput{Mods: ModLShift, PrevMods: ModLShift}, nil, true},
		{"Ctrl", 3, 1, RemapInput{Mods: ModRCtrl}, []string{"set 3 2 0 0x1d"}, false},
		{"Alt", 1, 1, RemapInput{Mods: ModLAlt}, []string{"set 3 2 0 0x38"}, false},
		{"key event wins over a modifier press", 3, 1, RemapInput{Key: 0x1E, Mods: ModLShift}, []string{"set 3 2 0 0x1e"}, false},
		{"joypad button", 1, 1, RemapInput{PadPresent: true, Pad: [14]bool{3: true, 5: true}}, []string{"set 1 2 1 0x3"}, false},
		{"joypad button before the key", 1, 1, RemapInput{PadPresent: true, Pad: [14]bool{0: true}, Key: 0x10}, []string{"set 1 2 1 0x0"}, false},
		{"no joystick, button ignored", 1, 1, RemapInput{Pad: [14]bool{0: true}}, nil, true},
		{"joypad method key", 1, 1, RemapInput{Key: 0x10}, []string{"set 1 2 0 0x10"}, false},
		{"mouse outside Control", 3, 1, RemapInput{MouseL: true}, nil, true},
		{"left mouse in Control", 3, 2, RemapInput{MouseL: true}, []string{"set 3 12 2 0x0"}, false},
		{"right mouse in Control", 3, 2, RemapInput{MouseR: true}, []string{"set 3 12 2 0x1"}, false},
		{"mouse is not read by the keyboard method", 0, 2, RemapInput{MouseL: true}, nil, true},
	} {
		m, r := open(c.method, c.cat)
		if !OptionCapture(m, c.in) {
			t.Fatalf("%s: the capture must take the frame", c.name)
		}
		got := r.take()
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if RemapCapturing(m) != c.stays {
			t.Errorf("%s: capturing %v, want %v", c.name, RemapCapturing(m), c.stays)
		}
	}
	m, _ := remapModel(0)
	if OptionCapture(m, RemapInput{Key: 0x10}) {
		t.Fatal("no capture outside the remap page")
	}
}

// The page draw 0x745720: SLOT bar and TB box per row, the waiting row with
// OPTMENU 45 between MARK sprites, title OPTMENU 34.
func TestRemapDraw(t *testing.T) {
	a := realAssets(t)
	m, r := remapModel(0)
	r.keys = map[int]string{3: ""}
	OptionClick(a, m, OptRemap, 0)
	l := BuildOptions(a, Default, m)
	checkResolved(t, a, l)
	s := l.String()
	for _, w := range []string{"OPTIONS", "Movement", "Action 1", "Key 0/2", "CONFIRM", "DEFAULT", "CANCEL", "SLOT_OT", "TB_OT"} {
		if !strings.Contains(s, w) {
			t.Errorf("draw misses %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, "MARK") || strings.Contains(s, "TB_OV") {
		t.Error("no marks without a waiting row")
	}
	if n := strings.Count(s, "TB_OT"); n != 2 {
		t.Errorf("a row without a key name draws no box: %d boxes", n)
	}
	var rowText, keyText *Cmd
	for i, c := range l.Cmds {
		switch c.Text {
		case "Action 1":
			rowText = &l.Cmds[i]
		case "Key 0/1":
			keyText = &l.Cmds[i]
		}
	}
	if rowText == nil || rowText.X != 116 || rowText.Y != 298 || rowText.BoxW != 465 || rowText.VBoxH != 31 || rowText.Color != remapBlack {
		t.Fatalf("row text %+v", rowText)
	}
	if keyText == nil || keyText.X != 580 || keyText.Y != 298 || keyText.BoxW != 327 || keyText.VBoxH != 41 || keyText.Color != White {
		t.Fatalf("key text %+v", keyText)
	}
	// Hover: SLOT_OV and white text.
	m.Hover = "rk0"
	if s := BuildOptions(a, Default, m).String(); !strings.Contains(s, "SLOT_OV") {
		t.Error("hovered row")
	}
	m.Hover = ""
	OptionClick(a, m, "rk1", 0)
	l = BuildOptions(a, Default, m)
	checkResolved(t, a, l)
	s = l.String()
	if !strings.Contains(s, "Press a valid key or button") || strings.Count(s, "MARK") != 4 || !strings.Contains(s, "TB_OV") || !strings.Contains(s, "SLOT_OV") {
		t.Fatalf("waiting row:\n%s", s)
	}
	f, err := a.Font(FontScreenBody)
	if err != nil {
		t.Fatal(err)
	}
	w := MeasureText(f, "Action 2")
	var marks []Cmd
	for _, c := range l.Cmds {
		if strings.EqualFold(c.Sprite, "MARK") {
			marks = append(marks, c)
		}
	}
	if len(marks) != 4 || marks[0].X != int(float64(116+580-w)*0.5-24) || marks[1].X != int(float64(116+580+w)*0.5+6) || marks[0].Y != 340+8 {
		t.Fatalf("marks %+v (text width %d)", marks, w)
	}
}
