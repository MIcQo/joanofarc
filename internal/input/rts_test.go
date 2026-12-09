package input

import "testing"

type sinkFunc func(OrderRequest) bool

func (s sinkFunc) IssueOrder(o OrderRequest) bool { return s(o) }

func TestRTSSelectionAndOrders(t *testing.T) {
	units := []ScreenUnit{
		{Recno: 3, X: 100, Y: 100, Radius: 10, Depth: 50, Friendly: true, Pos: [3]float32{10, 10, 0}},
		{Recno: 1, X: 200, Y: 100, Radius: 10, Depth: 60, Friendly: true, Pos: [3]float32{20, 10, 0}},
		{Recno: 7, X: 300, Y: 300, Radius: 10, Depth: 40, Friendly: false, Pos: [3]float32{30, 30, 0}},
		{Recno: 9, X: 104, Y: 100, Radius: 10, Depth: 20, Friendly: true, Pos: [3]float32{11, 10, 0}}, // in front of 3
	}
	items := []ScreenItem{{Recno: 4, X: 500, Y: 500, Radius: 30, Depth: 10, Pos: [3]float32{50, 50, 0}}}
	r := NewRTS()
	ground := [3]float32{70, 80, 5}

	// Nearest unit under the cursor wins the pick.
	if p := PickAt(102, 100, units, items, ground, true); p.Unit == nil || p.Unit.Recno != 9 {
		t.Fatalf("pick = %+v", p.Unit)
	}
	// Orders need RTS mode and a selection.
	f := &Frame{RightClick: true, CursorX: 600, CursorY: 600}
	if _, ok := r.Update(f, false, units, PickAt(600, 600, units, items, ground, true), nil); ok {
		t.Fatal("order outside RTS mode")
	}
	r.Toggle()
	if _, ok := r.Update(f, false, units, PickAt(600, 600, units, items, ground, true), nil); ok {
		t.Fatal("order without selection")
	}

	// Click selects, Shift-click adds, box select.
	r.Click(PickAt(200, 100, units, items, ground, true), false)
	r.Click(PickAt(102, 100, units, items, ground, true), true)
	if sel := r.Selection(); len(sel) != 2 || sel[0] != 1 || sel[1] != 9 {
		t.Fatalf("selection = %v", sel)
	}
	r.Click(PickAt(300, 300, units, items, ground, true), false) // enemy: not selectable → clears
	if len(r.Selection()) != 0 {
		t.Fatal("clicking an enemy must not select it")
	}
	// Drag via Update: press at (90,90), release at (210,110).
	f = &Frame{Click: true, CursorX: 90, CursorY: 90}
	r.Update(f, true, units, PickAt(90, 90, units, items, ground, true), nil)
	f = &Frame{CursorX: 210, CursorY: 110}
	r.Update(f, false, units, PickAt(210, 110, units, items, ground, true), nil)
	if sel := r.Selection(); len(sel) != 3 || sel[0] != 1 || sel[1] != 3 || sel[2] != 9 {
		t.Fatalf("box selection = %v", sel)
	}

	var got []OrderRequest
	sink := sinkFunc(func(o OrderRequest) bool { got = append(got, o); return true })
	order := func(x, y float32, onMap bool) (OrderRequest, bool) {
		f := &Frame{RightClick: true, CursorX: float64(x), CursorY: float64(y)}
		return r.Update(f, false, units, PickAt(x, y, units, items, ground, onMap), sink)
	}
	if o, ok := order(600, 600, true); !ok || o.Task != TaskRTSMoveTo || o.Point != ground || len(o.Units) != 3 {
		t.Fatalf("move order = %+v", o)
	}
	if o, ok := order(300, 300, true); !ok || o.Task != TaskRTSAttackUnit || o.Target != 7 || o.Point != units[2].Pos {
		t.Fatalf("attack order = %+v", o)
	}
	if o, ok := order(510, 505, true); !ok || o.Task != TaskRTSAttackItem || o.Target != 4 {
		t.Fatalf("item order = %+v", o)
	}
	if o, ok := order(200, 100, true); !ok || o.Task != TaskRTSMoveTo || o.Point != units[1].Pos {
		t.Fatalf("order on a friend = %+v", o)
	}
	if _, ok := order(600, 600, false); ok {
		t.Fatal("order off the map")
	}
	if len(got) != 4 {
		t.Fatalf("sink got %d orders", len(got))
	}
	refuse := sinkFunc(func(OrderRequest) bool { return false })
	f = &Frame{RightClick: true}
	if _, ok := r.Update(f, false, units, PickAt(600, 600, units, items, ground, true), refuse); ok {
		t.Fatal("refused order reported as issued")
	}

	// Hero hotkeys select in RTS mode.
	r.Heroes[ActHero1] = 135
	f = &Frame{}
	f.Pressed[ActHero1] = true
	r.Update(f, false, units, Pick{}, nil)
	if sel := r.Selection(); len(sel) != 1 || sel[0] != 135 {
		t.Fatalf("hero hotkey selection = %v", sel)
	}
	r.Quit()
	if r.Active {
		t.Fatal("quit_rts_mode")
	}
}
