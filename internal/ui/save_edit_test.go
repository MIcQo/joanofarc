package ui

import (
	"strings"
	"testing"

	"joanofarc/internal/resources"
)

// wideFont is a font whose every glyph advances 20 + 1 px.
func wideFont() *resources.UIFont {
	f := &resources.Font{Name: "wide", First: 32, Last: 255, M1: 18, M2: 22, M3: 20, Spacing: 1}
	for c := f.First; c <= f.Last; c++ {
		f.Glyphs = append(f.Glyphs, resources.FontGlyph{Width: 20, Height: 18})
	}
	return &resources.UIFont{Font: f}
}

func namingModel(font *resources.UIFont) *SaveLoadModel {
	m := NewSaveLoad(true, 0, testSaves())
	m.Font = font
	SaveClick(m, SaveNew)
	return m
}

// 0x62DD10: at most capacity - 1 = 63 characters, '~' and control codes
// refused, and an insert that would reach the box width 453 is undone.
func TestSaveEditCapAndWidth(t *testing.T) {
	m := namingModel(newFake().font) // 7 px per glyph: the cap binds first
	for i := 0; i < 80; i++ {
		m.TypeRune('a')
	}
	if n := len([]rune(m.Desc)); n != 63 || m.Caret != 63 {
		t.Fatalf("cap: %d chars, caret %d", n, m.Caret)
	}
	m = namingModel(wideFont()) // 21n - 1 < 453 allows 21 characters
	m.TypeRune('~')
	m.TypeRune('\n')
	for i := 0; i < 40; i++ {
		m.TypeRune('b')
	}
	if n := len([]rune(m.Desc)); n != 21 {
		t.Fatalf("width: %d chars, want 21", n)
	}
	m.TypeRune('é') // 0xE9 is a printable code
	if strings.ContainsRune(m.Desc, 'é') {
		t.Fatal("a full box takes nothing")
	}
}

// Caret keys, Shift selection, Backspace / Delete over a selection.
func TestSaveEditCaretKeys(t *testing.T) {
	m := namingModel(newFake().font)
	for _, r := range "abcdef" {
		m.TypeRune(r)
	}
	m.MoveCaret(EditHome, false)
	m.MoveCaret(EditRight, false)
	m.TypeRune('X') // insert at 1
	if m.Desc != "aXbcdef" || m.Caret != 2 || m.Anchor != 2 {
		t.Fatalf("insert: %q caret %d", m.Desc, m.Caret)
	}
	m.DeleteKey() // the character at the caret
	if m.Desc != "aXcdef" || m.Caret != 2 {
		t.Fatalf("delete: %q caret %d", m.Desc, m.Caret)
	}
	m.MoveCaret(EditEnd, true) // select 2..6
	if lo, hi := m.selRange(); lo != 2 || hi != 6 {
		t.Fatalf("shift+end selection %d..%d", lo, hi)
	}
	m.TypeRune('Z') // replaces the selection
	if m.Desc != "aXZ" || m.Caret != 3 || m.Anchor != 3 {
		t.Fatalf("replace: %q caret %d anchor %d", m.Desc, m.Caret, m.Anchor)
	}
	m.MoveCaret(EditLeft, true)
	m.MoveCaret(EditLeft, true)
	m.Backspace() // cuts the selection 1..3
	if m.Desc != "a" || m.Caret != 1 || m.Anchor != 1 {
		t.Fatalf("backspace selection: %q caret %d", m.Desc, m.Caret)
	}
	m.Backspace()
	m.Backspace()
	if m.Desc != "" || m.Caret != 0 {
		t.Fatalf("backspace: %q caret %d", m.Desc, m.Caret)
	}
}

// 0x62E490: a press places the caret at the click (0x62E9A0), a drag selects,
// a second press within 300 ms and 5 px selects everything.
func TestSaveEditMouse(t *testing.T) {
	m := namingModel(newFake().font) // caret x(i) = 286 + 7i - 1
	for _, r := range "hello" {
		m.TypeRune(r)
	}
	y := saveEditY + 5
	if !m.EditMouse(286+14, y, true, true, 1000) || m.Caret != 2 || m.Anchor != 2 {
		t.Fatalf("click caret %d anchor %d", m.Caret, m.Anchor)
	}
	m.EditMouse(286+33, y, false, true, 1050) // drag right
	if m.Caret != 4 || m.Anchor != 2 {
		t.Fatalf("drag caret %d anchor %d", m.Caret, m.Anchor)
	}
	m.EditMouse(286+33, y, false, false, 1100) // release ends the drag
	if m.drag {
		t.Fatal("release ends the drag")
	}
	m.EditMouse(286+33, y, true, true, 1200)
	m.EditMouse(286+33, y, false, false, 1220)
	if !m.EditMouse(286+34, y, true, true, 1300) || m.Caret != 5 || m.Anchor != 0 {
		t.Fatalf("double click: caret %d anchor %d", m.Caret, m.Anchor)
	}
	m.EditMouse(286+34, y, false, false, 1310)
	if m.EditMouse(100, 100, true, true, 2000) {
		t.Fatal("a press outside the box is not taken")
	}
	l := BuildSaveLoad(newFake(), Default, m)
	if !strings.Contains(l.String(), `"hello"`) {
		t.Fatalf("the box draws its text:\n%s", l)
	}
}

// The caret blinks 200 ms off / 200 ms on whatever the frame length; input
// shows it at once.
func TestSaveEditBlinkFrameLength(t *testing.T) {
	for _, step := range []int64{2, 33} {
		m := namingModel(newFake().font)
		m.TypeRune('a')
		m.Tick(10000)
		if !m.caretOn {
			t.Fatalf("step %d: input shows the caret", step)
		}
		on, total := 0, 0
		for now := int64(10000); now < 14000; now += step {
			m.Tick(now)
			total++
			if m.caretOn {
				on++
			}
		}
		if frac := float64(on) / float64(total); frac < 0.45 || frac > 0.6 {
			t.Fatalf("step %d: caret on %.2f of the time", step, frac)
		}
	}
}
