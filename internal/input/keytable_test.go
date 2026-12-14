package input

import (
	"os"
	"reflect"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

func testKeyTable() *KeyTable {
	rows := []resources.DefaultKeyRow{
		{KeyAction: "Head"}, // 1: every cell empty
		{KeyAction: "Move forward", KKey: "C8", JKey: "", JJoypad: "", FPSKey: "11", FPSMouse: "0"},  // 2
		{KeyAction: "Defend", KKey: "12", JKey: "0", JJoypad: "2", FPSKey: "10", FPSMouse: "0"},      // 3
		{KeyAction: "Light attack", KKey: "10", JKey: "0", JJoypad: "4", FPSKey: "0", FPSMouse: "1"}, // 4
		{KeyAction: "Jump", KKey: "39", JKey: "0", JJoypad: "1", FPSKey: "39", FPSMouse: "0"},        // 5
	}
	desc := []resources.KeyDescRow{
		{Device: "0", Event: "1", String: "Escape"}, {Device: "0", Event: "10", String: "Q"},
		{Device: "0", Event: "11", String: "W"}, {Device: "0", Event: "12", String: "E"},
		{Device: "0", Event: "39", String: "Spacebar"}, {Device: "0", Event: "C8", String: "Up"},
		{Device: "0", Event: "2A", String: "Shift"}, {Device: "0", Event: "FFFF", String: "Not Available"},
		{Device: "1", Event: "1", String: "JOYPAD1"}, {Device: "1", Event: "2", String: "JOYPAD2"},
		{Device: "1", Event: "4", String: "JOYPAD4"}, {Device: "1", Event: "FF", String: "Not Available"},
		{Device: "2", Event: "1", String: "Left mouse button"}, {Device: "2", Event: "2", String: "Right mouse button"},
		{Device: "2", Event: "FF", String: "Not Available"},
	}
	return NewKeyTable(rows, desc)
}

// The loader 0x4CAE70: empty cells become 0xFFFF / 0xFF, "0" stays 0.
func TestKeyTableLoad(t *testing.T) {
	kt := testKeyTable()
	if r, _ := kt.Row(1); r.KKey != 0xFFFF || r.JKey != 0xFFFF || r.FKey != 0xFFFF || r.JPad != 0xFF || r.FMouse != 0xFF {
		t.Fatalf("empty row: %+v", r)
	}
	if r, _ := kt.Row(4); r.KKey != 0x10 || r.JKey != 0 || r.JPad != 4 || r.FKey != 0 || r.FMouse != 1 {
		t.Fatalf("light attack: %+v", r)
	}
	for _, c := range []struct {
		method, id int
		want       string
	}{{0, 1, "Not Available"}, {0, 2, "Up"}, {1, 3, "JOYPAD2"}, {1, 2, "Not Available"}, {3, 4, "Left mouse button"}, {3, 3, "Q"}} {
		if n, _ := kt.KeyName(c.method, c.id); n != c.want {
			t.Errorf("KeyName(%d, %d) = %q, want %q", c.method, c.id, n, c.want)
		}
	}
	if _, ok := kt.KeyName(2, 2); ok {
		t.Error("method 2 has no column")
	}
}

// 0x4CBA40: the displaced row takes the setter's old input when its own
// default is in use, else its default; unknown inputs and row 0x22 are refused.
func TestKeyTableSet(t *testing.T) {
	kt := testKeyTable()
	// Keyboard: Jump (Space) takes Q; Light attack held Q and its default Q is
	// now Jump's, so it gets Jump's old Space.
	if !kt.Set(MethodKeyboard, 5, KindKey, 0x10) {
		t.Fatal("set refused")
	}
	if a, _ := kt.Row(5); a.KKey != 0x10 {
		t.Fatalf("jump %+v", a)
	}
	if a, _ := kt.Row(4); a.KKey != 0x39 {
		t.Fatalf("light attack must take Space, has %#x", a.KKey)
	}
	// Jump moves on to W (free): nothing else changes.
	kt.Set(MethodKeyboard, 5, KindKey, 0x11)
	// Defend (E) takes Space from Light attack: Light attack's default Q is
	// free now, so it returns to Q.
	kt.Set(MethodKeyboard, 3, KindKey, 0x39)
	if a, _ := kt.Row(4); a.KKey != 0x10 {
		t.Fatalf("light attack must return to its default Q, has %#x", a.KKey)
	}
	// Mouse method: Defend (Q) takes the left button; Light attack (key 0,
	// left button) gets Defend's old (Q, 0) since its default button is taken.
	kt.Set(MethodMouse, 3, KindMouse, 0)
	d, _ := kt.Row(3)
	l, _ := kt.Row(4)
	if d.FKey != 0 || d.FMouse != 1 || l.FKey != 0x10 || l.FMouse != 0 {
		t.Fatalf("mouse swap: defend %+v light %+v", d, l)
	}
	// Joypad: Jump takes button index 1 (JOYPAD2) from Defend; Defend's
	// default JOYPAD2 is in use, so Defend takes Jump's old JOYPAD1.
	kt.Set(MethodJoypad, 5, KindPad, 1)
	d, _ = kt.Row(3)
	j, _ := kt.Row(5)
	if j.JPad != 2 || j.JKey != 0 || d.JPad != 1 {
		t.Fatalf("pad swap: jump %+v defend %+v", j, d)
	}
	before := kt.Fields()
	if kt.Set(MethodKeyboard, 2, KindKey, 0x77) || kt.Set(MethodJoypad, 2, KindPad, 9) || kt.Set(MethodKeyboard, 0x22, KindKey, 0x10) {
		t.Fatal("an input without a KEYDESC row and row 0x22 must be refused")
	}
	if !reflect.DeepEqual(before, kt.Fields()) {
		t.Fatal("a refused set changed the table")
	}
}

// 0x4CB410 resets one method; 0x4CC380 / 0x4CC220 store and restore.
func TestKeyTableDefaultAndRestore(t *testing.T) {
	kt := testKeyTable()
	def := kt.Fields()
	kt.Set(MethodKeyboard, 2, KindKey, 0x11)
	kt.Set(MethodMouse, 2, KindKey, 0x2A)
	stored := kt.Fields()
	kt.Default(MethodKeyboard)
	if r, _ := kt.Row(2); r.KKey != 0xC8 || r.FKey != 0x2A {
		t.Fatalf("default of the keyboard method only: %+v", r)
	}
	kt.Restore(stored)
	if !reflect.DeepEqual(kt.Fields(), stored) {
		t.Fatal("restore from the stored copy")
	}
	kt.Restore(nil)
	if !reflect.DeepEqual(kt.Fields(), def) {
		t.Fatal("restore without a stored copy gives the defaults")
	}
}

// The shipped tables: the category lists of 0x7478A0, and the bindings built
// from the key table equal the DEFAULTK ones.
func TestKeyTableShipped(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	std, err := resources.LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	kt := NewKeyTable(std.DefaultK, std.KeyDesc)
	if kt.Len() != 55 {
		t.Fatalf("%d rows", kt.Len())
	}
	want := map[[2]int][]int{
		{MethodKeyboard, 0}: {3, 4, 5, 8, 9},
		{MethodMouse, 0}:    {4, 5, 6, 7, 10},
		{MethodJoypad, 0}:   {2},
		{MethodKeyboard, 1}: {12, 13, 14, 15, 16, 17, 18, 19, 20},
		{MethodKeyboard, 2}: {23, 24, 25, 26, 27, 28, 29, 30, 31},
		{MethodKeyboard, 3}: {35, 37, 38, 39, 40, 41}, // 34 (Escape) is outside the range
		{MethodKeyboard, 4}: {43, 44, 45, 46},
		{MethodKeyboard, 5}: {48, 49, 50, 51},
		{MethodKeyboard, 6}: {53, 54, 55},
	}
	for k, w := range want {
		if got := kt.CategoryRows(k[0], k[1]); !reflect.DeepEqual(got, w) {
			t.Errorf("method %d category %d: %v, want %v", k[0], k[1], got, w)
		}
	}
	for _, m := range []int{MethodKeyboard, MethodJoypad, MethodMouse} {
		for c := 0; c < 7; c++ {
			if n := len(kt.CategoryRows(m, c)); n > 10 {
				t.Errorf("method %d category %d lists %d rows, the page has 10", m, c, n)
			}
		}
	}
	if all := kt.CategoryRows(MethodKeyboard, 7); len(all) == 0 || all[len(all)-1] != 55 {
		t.Errorf("another category value scans every row: %v", all)
	}
	b, _ := FromDefaultK(std.DefaultK)
	fromTable, _ := FromDefaultK(std.DefaultK)
	fromTable.LoadTable(kt)
	if !reflect.DeepEqual(b.m, fromTable.m) {
		t.Fatal("LoadTable of the default key table must equal FromDefaultK")
	}
	// A remap reaches the bindings, and only its scheme.
	kt.Set(MethodKeyboard, 16, KindKey, 0x2D) // Jump -> X
	fromTable.LoadTable(kt)
	if got := fromTable.Get(SchemeK, ActJump); len(got) != 1 || got[0] != (Binding{DeviceKeyboard, 0x2D}) {
		t.Fatalf("K jump %v", got)
	}
	if got := fromTable.Get(SchemeFPS, ActJump); len(got) != 1 || got[0].Code != 0x39 {
		t.Fatalf("FPS jump %v", got)
	}
	if len(fromTable.Overrides()) == 0 {
		t.Fatal("the remap must show as an override of DEFAULTK")
	}
}
