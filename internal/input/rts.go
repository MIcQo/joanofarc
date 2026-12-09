package input

import (
	"math"
	"sort"
)

// RTS task ids (S09 §4).
const (
	TaskRTSMoveTo     = 12
	TaskRTSAttackUnit = 13
	TaskRTSAttackItem = 17
)

// OrderRequest is an RTS order for the selected units.
type OrderRequest struct {
	Task   int
	Units  []int32    // unit slot numbers (recno), ascending
	Point  [3]float32 // world target point (move) or the target's position
	Target int32      // target unit or item recno (attack orders)
}

// OrderSink receives RTS orders; gameplay implements it (M9) and may refuse
// an order (e.g. not enough command points).
type OrderSink interface {
	IssueOrder(OrderRequest) bool
}

// CommandPoints exposes the RTS command points for display; gameplay owns
// them (M9: refilled to MAX_COM at mission start, +1 per hero XP point).
type CommandPoints interface {
	CommandPoints() (current, max int)
}

// ScreenUnit is a unit as the engine sees it on screen this frame.
type ScreenUnit struct {
	Recno    int32
	X, Y     float32 // projected position (window pixels)
	Radius   float32 // pick radius in pixels
	Depth    float32 // distance to the camera (nearer wins)
	Friendly bool    // controllable by the player
	Pos      [3]float32
}

// ScreenItem is a targetable item (siege engines, gates, …) on screen.
type ScreenItem struct {
	Recno  int32
	X, Y   float32
	Radius float32
	Depth  float32
	Pos    [3]float32
}

// Pick describes what lies under the cursor: the nearest unit or item whose
// pick circle contains it, else the ground point.
type Pick struct {
	Unit   *ScreenUnit
	Item   *ScreenItem
	Ground [3]float32
	OnMap  bool // Ground is valid
}

// PickAt resolves the cursor against units, items and the ground point the
// engine found under the cursor (onMap = false when the ray missed).
func PickAt(x, y float32, units []ScreenUnit, items []ScreenItem, ground [3]float32, onMap bool) Pick {
	p := Pick{Ground: ground, OnMap: onMap}
	best := float32(math.MaxFloat32)
	for i := range units {
		u := &units[i]
		if hit(x, y, u.X, u.Y, u.Radius) && u.Depth < best {
			best, p.Unit = u.Depth, u
		}
	}
	for i := range items {
		it := &items[i]
		if hit(x, y, it.X, it.Y, it.Radius) && it.Depth < best {
			best, p.Item, p.Unit = it.Depth, it, nil
		}
	}
	return p
}

func hit(x, y, cx, cy, r float32) bool {
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= r*r
}

// RTS is the action/RTS mode state with the current selection.
type RTS struct {
	Active   bool
	Selected map[int32]bool
	// Heroes maps hero hotkeys (ActHero1 … ActHero8) to unit recnos present
	// in the mission.
	Heroes map[Action]int32
	// dragStart is the box-selection anchor while the button is held.
	dragging     bool
	dragX, dragY float32
}

// NewRTS creates an inactive RTS state.
func NewRTS() *RTS {
	return &RTS{Selected: map[int32]bool{}, Heroes: map[Action]int32{}}
}

// Toggle flips action/RTS mode (F2). Scripts force it off with quit_rts_mode.
func (r *RTS) Toggle() { r.Active = !r.Active }

// Quit leaves RTS mode (quit_rts_mode).
func (r *RTS) Quit() { r.Active = false }

// Selection returns the selected recnos in ascending order.
func (r *RTS) Selection() []int32 {
	out := make([]int32, 0, len(r.Selected))
	for k, v := range r.Selected {
		if v {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Click selects the friendly unit under the cursor (Shift adds or removes it);
// a click on empty ground clears the selection unless Shift is held.
func (r *RTS) Click(p Pick, shift bool) {
	if p.Unit != nil && p.Unit.Friendly {
		if shift {
			r.Selected[p.Unit.Recno] = !r.Selected[p.Unit.Recno]
			return
		}
		r.Selected = map[int32]bool{p.Unit.Recno: true}
		return
	}
	if !shift {
		r.Selected = map[int32]bool{}
	}
}

// BoxSelect selects every friendly unit whose screen position lies in the
// rectangle (x0,y0)–(x1,y1); Shift adds to the selection.
func (r *RTS) BoxSelect(x0, y0, x1, y1 float32, units []ScreenUnit, shift bool) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if !shift {
		r.Selected = map[int32]bool{}
	}
	for _, u := range units {
		if u.Friendly && u.X >= x0 && u.X <= x1 && u.Y >= y0 && u.Y <= y1 {
			r.Selected[u.Recno] = true
		}
	}
}

// HeroHotkey handles the 1–8 keys: in RTS mode the hero becomes the
// selection; the caller switches control in action mode.
func (r *RTS) HeroHotkey(a Action) (int32, bool) {
	rec, ok := r.Heroes[a]
	if !ok {
		return 0, false
	}
	if r.Active {
		r.Selected = map[int32]bool{rec: true}
	}
	return rec, true
}

// Order turns a right-click into an order request for the selection:
// an enemy unit → RTS_ATTACK_UNIT (13), an item → RTS_ATTACK_ITEM (17), the
// ground → RTS_MOVE_TO (12). A friendly unit counts as ground at its feet.
// ok is false without a selection or a valid target.
func (r *RTS) Order(p Pick) (OrderRequest, bool) {
	sel := r.Selection()
	if len(sel) == 0 {
		return OrderRequest{}, false
	}
	switch {
	case p.Unit != nil && !p.Unit.Friendly:
		return OrderRequest{Task: TaskRTSAttackUnit, Units: sel, Point: p.Unit.Pos, Target: p.Unit.Recno}, true
	case p.Item != nil:
		return OrderRequest{Task: TaskRTSAttackItem, Units: sel, Point: p.Item.Pos, Target: p.Item.Recno}, true
	case p.Unit != nil:
		return OrderRequest{Task: TaskRTSMoveTo, Units: sel, Point: p.Unit.Pos}, true
	case p.OnMap:
		return OrderRequest{Task: TaskRTSMoveTo, Units: sel, Point: p.Ground}, true
	}
	return OrderRequest{}, false
}

// Update processes one tick in RTS mode: left click / drag selects, right
// click orders through sink. units and items are this frame's screen
// projections and pick is what lies under the cursor. It returns the issued
// order, if any.
func (r *RTS) Update(f *Frame, mouseDown bool, units []ScreenUnit, pick Pick, sink OrderSink) (OrderRequest, bool) {
	if !r.Active {
		return OrderRequest{}, false
	}
	x, y := float32(f.CursorX), float32(f.CursorY)
	switch {
	case f.Click:
		r.dragging, r.dragX, r.dragY = true, x, y
	case r.dragging && !mouseDown:
		r.dragging = false
		if math.Abs(float64(x-r.dragX)) < 4 && math.Abs(float64(y-r.dragY)) < 4 {
			r.Click(pick, f.Shift)
		} else {
			r.BoxSelect(r.dragX, r.dragY, x, y, units, f.Shift)
		}
	}
	for a := ActHero1; a <= ActHero8; a++ {
		if f.IsPressed(a) {
			r.HeroHotkey(a)
		}
	}
	if !f.RightClick {
		return OrderRequest{}, false
	}
	o, ok := r.Order(pick)
	if !ok {
		return OrderRequest{}, false
	}
	if sink != nil && !sink.IssueOrder(o) {
		return OrderRequest{}, false
	}
	return o, true
}
