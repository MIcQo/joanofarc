package input

import (
	"math"
	"slices"
	"sort"
)

// RTS task ids (S09 sec 4, h4 sec 3.4).
const (
	TaskRTSMoveTo         = 12
	TaskRTSAttackUnit     = 13
	TaskRTSAttackItem     = 17
	TaskRTSMoveToCtrl     = 19 // ctrl-held "move" variant (internal task 0x535e30)
	TaskFollowUnit        = 10
	TaskLargeWeaponPush   = 15
	MaxSelection          = 100 // selection and group capacity
	MaxGroups             = 9
	formationBlockSpacing = 400
	formationUnitSpacing  = 80
	formationLargeSpacing = 200
)

// UnitDest is one unit's own destination of a formation move.
type UnitDest struct {
	Unit  int32
	Point [3]float32
}

// OrderRequest is an RTS order for the selected units.
type OrderRequest struct {
	Task   int
	Units  []int32    // unit slot numbers (recno), ascending
	Point  [3]float32 // world target point (move) or the target's position
	Target int32      // target unit or item recno (attack orders)
	// Dests holds the per-unit formation slots of a group move (nil for a
	// single unit or when no roster is available: everyone goes to Point).
	Dests []UnitDest
	// Deadline is how long the order lasts: 180 s [C, 0x44cfb0].
	DeadlineMs int
	// Kind is the 0x44AC60 classification of the right click (RTSKind*).
	Kind int
	// Arg is the task argument a of kind 6 (task 15): 1 when the engine's
	// crew rows are full (mask-1 test of 0x44F750), filled by the engine.
	Arg int
}

// Right-click kinds of 0x44AC60 / 0x440B30 (ctl +0x7D) [C: i56 Q4].
const (
	RTSKindGround = 0  // ground / ctl-move (task 12 / 19)
	RTSKindAttack = 1  // hostile unit (task 13)
	RTSKindItem   = 2  // attackable item (task 17)
	RTSKindCrew   = 6  // crew a siege engine (task 15 per light infantry)
	RTSKindJoin   = 7  // join the target leader's squad (0x44F750 squad branch)
	RTSKindFollow = 8  // escort / follow (task 10)
	RTSKindNone   = 9  // no order: cursor CASSTO00 and a refusal voice only
	RTSKindWeapon = 10 // interactive large weapon (task 15)
	// RTSKindFacility shares kind 10 in the original (0x44AC60 l.566-690):
	// a barrack or workshop under the cursor; no task (Task 0), the click
	// opens the facility screen.
	RTSKindFacility = 10
	RTSKindTalk     = 0xB // talk event 0x4EEF00(0x200, radius 100) at the hero
)

// RTSTalkRange is _DAT_009CF9C4 = 100.0, the kind 0xB reach.
const RTSTalkRange float32 = 100

// RTSUnitInfo is what the 0x44AC60 classifier reads of a unit. The zero value
// makes every kind test fail (a dead, unknown unit).
type RTSUnitInfo struct {
	Alive         bool  // !0x42D0E0 (HP +0x135 >= 1 or +0x120 != 0)
	Leader        bool  // 0x44A660 != 0: the unit leads a squad
	Level         int   // +0x104
	Side          int   // 0x509400
	Talk          bool  // +0x2E9 != 0
	Crew          bool  // +0x38C != 0: a siege engine that takes a crew
	CrewOpen      bool  // 0x50D550(1) == 0 || 0x50D550(2) == 0 (a crew row not full) [S polarity]
	LightInfantry bool  // +0x3B is ENGLISH_ / FRENCH_ / MER_LIGHT_INFANTRY (0x5270B0)
	Class         int   // type +2 (0x42D0A0)
	Group         int16 // +0x31
	Pos           [3]float32
}

// RTSWorld answers the classifier's unit queries; the engine implements it.
type RTSWorld interface {
	// RTSUnit reports a unit by recno (false: invalid, 0x428B70 != 0).
	RTSUnit(recno int32) (RTSUnitInfo, bool)
	// ControlledHero is ctl[0], the unit under player control.
	ControlledHero() int32
}

// FacilityVerdict is the kind-10 facility test of 0x44AC60.
type FacilityVerdict int

const (
	FacilityNone FacilityVerdict = iota // no facility order: fall through to the ground move
	FacilityOpen                        // kind 10 on the facility
	FacilityStop                        // the classifier returns 0: no order at all
)

// RTSFacilityWorld is an optional RTSWorld extension: the barrack / workshop
// under the ground point p (stage-local) for the selection sel.
type RTSFacilityWorld interface {
	RTSFacility(p [3]float32, sel []int32) (facility int32, v FacilityVerdict)
}

// RTSActionSink receives the kinds that are not task orders: 0xB (talk), 7
// (join squad) and 9 (refusal). OrderSink implementations may also implement
// it; Update never routes these kinds through IssueOrder.
type RTSActionSink interface {
	RTSAction(OrderRequest) bool
}

// OrderDeadlineMs is the order lifetime of a move order (now + 180000).
const OrderDeadlineMs = 180000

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
	// TypeID is the unit type id (type+2: unit class 1 infantry .. 9 cart) that
	// picks the RTS attack cursor family (i37 sec 10); 0 = unknown.
	TypeID  int
	Neutral bool // diplomacy protects units outside the player's control
	Pos     [3]float32
	// Squad lists the member recnos pulled in when this unit, as a squad
	// leader, is selected (h4 sec 3.1); empty for non-leaders.
	Squad []int32
	// Leader marks a squad leader (follow-unit order target).
	Leader bool
}

// ScreenItem is a targetable item (siege engines, gates, …) on screen.
type ScreenItem struct {
	Recno  int32
	X, Y   float32
	Radius float32
	Depth  float32
	Pos    [3]float32
	// Interactive marks a pushable/usable large weapon (kind 10 -> task 15)
	// rather than an attackable prop (kind 2 -> task 17).
	Interactive bool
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

// UnitInfo is what the formation needs to know about a selected unit.
type UnitInfo struct {
	TypeID int  // unit+0x31, buckets are sorted ascending by it
	Large  bool // type class +2 == 8 (siege/large units): 200 spacing
	Pos    [3]float32
}

// RTS is the action/RTS mode state with the current selection.
type RTS struct {
	Active   bool
	Selected map[int32]bool
	// Heroes maps hero hotkeys (ActHero1 ... ActHero8) to unit recnos present
	// in the mission.
	Heroes map[Action]int32
	// Groups are the Ctrl+digit stored selections 1..9 (index 0 unused);
	// ActiveGroup is the recalled group (0 = free selection).
	Groups      [MaxGroups + 1][]int32
	ActiveGroup int
	// LastHero is ctl+0x1237: the hero index (1..8) whose hotkey made the
	// current selection (0x451530), 0 after any other selection change
	// (0x451430). The RTS exit 0x4404C0 switches control to it.
	LastHero int
	// Lookup resolves a selected unit for formation moves; nil disables
	// formations (every unit goes to the click point).
	Lookup func(int32) (UnitInfo, bool)
	// World feeds the right-click kinds 0xB / 6 / 7 / 8 / 9; nil leaves only
	// the hostile test, and a friendly unit then falls through to the ground.
	World RTSWorld

	dragging     bool
	dragX, dragY float32
	base         map[int32]bool // selection before the current drag (shift keeps it)
}

// NewRTS creates an inactive RTS state.
func NewRTS() *RTS {
	return &RTS{Selected: map[int32]bool{}, Heroes: map[Action]int32{}}
}

// Drag reports the drag-select origin (window pixels) while the button is held.
func (r *RTS) Drag() (x, y float32, ok bool) { return r.dragX, r.dragY, r.dragging }

// CancelDrag clears any active drag-select rectangle (0x440B30 release and
// 0x42F700 UI/pause cancel: ctl+0x1235 = 0).
func (r *RTS) CancelDrag() {
	r.dragging = false
	r.base = nil
}

// Toggle flips action/RTS mode (F2) unconditionally; the engine gates it with
// CanToggle. Scripts force it off with quit_rts_mode (ScriptQuit).
func (r *RTS) Toggle() {
	r.Active = !r.Active
	r.CancelDrag()
}

// RTSMinScenario: RTS is available from scenario index >= 5
// (DAT_00A58FA7 > 4) unless the controller's allow flag (ctl+0x79) is set
// [C: i2 sec 2.1, 0x42E1A0].
const RTSMinScenario = 5

// CanToggle is the F2 gate of 0x42E1A0: scenario index > 4 or allow, and no
// cut-scene freeze (DAT_00A48CEF == 1 or 2 blocks it).
func CanToggle(scenario int, allow, frozen bool) bool {
	return (scenario >= RTSMinScenario || allow) && !frozen
}

// Quit leaves RTS mode (the hero-death trigger and the plain exit).
func (r *RTS) Quit() {
	r.Active = false
	r.CancelDrag()
}

// HeroDeathExit is the control-tick check 0x42F700: in RTS mode with the
// controlled hero dead (HP < 1 and state flag 0, 0x42D0E0) the mode is left.
// It reports whether it did.
func (r *RTS) HeroDeathExit(heroDead bool) bool {
	if r.Active && heroDead {
		r.Quit()
		return true
	}
	return false
}

// ScriptQuit is quit_rts_mode (0x65A320 = 0x42E040(storedScheme)): the exit
// only goes through when the stored on-foot scheme equals the previous mode
// (ctl[5]); otherwise it is a no-op. It reports whether RTS was left.
func (r *RTS) ScriptQuit(storedScheme, prevMode int) bool {
	if !r.Active || storedScheme != prevMode {
		return false
	}
	r.Quit()
	return true
}

// Reset is the hard exit without animation (mission teardown 0x471010, stage
// cleanup, controller reset on mission init/load 0x42DE70): RTS off, drag and
// selection dropped. Ctrl+digit groups are kept: none of 0x42DE70, 0x42DF50 or
// the exit path writes the group counts (i3 §5, medium confidence), so they
// persist for the process lifetime; stale ids are filtered on use.
func (r *RTS) Reset() {
	r.Active, r.dragging = false, false
	r.base = nil
	r.clear()
}

// Forget removes a departing unit's slot from selections and saved groups.
func (r *RTS) Forget(recno int32) {
	delete(r.Selected, recno)
	delete(r.base, recno)
	for i, group := range r.Groups {
		r.Groups[i] = slices.DeleteFunc(group, func(r int32) bool { return r == recno })
	}
}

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

// add selects a unit (cap 100) and, for a squad leader, its members.
func (r *RTS) add(u *ScreenUnit) {
	put := func(id int32) {
		if len(r.Selected) < MaxSelection {
			r.Selected[id] = true
		}
	}
	put(u.Recno)
	for _, m := range u.Squad {
		put(m)
	}
}

func (r *RTS) clear() {
	r.Selected = map[int32]bool{}
	r.ActiveGroup = 0
	r.LastHero = 0
}

// Click selects on press (h4 sec 3.1): the friendly unit under the cursor
// replaces the selection, shift only adds (never toggles/removes); a squad
// leader brings its squad. Empty ground or an enemy clears unless shift.
func (r *RTS) Click(p Pick, shift bool) {
	if shift {
		r.ActiveGroup = 0 // a stored group is flattened into the free selection
	} else {
		r.clear()
	}
	if p.Unit != nil && p.Unit.Friendly {
		r.add(p.Unit)
	}
}

// BoxSelect (re)evaluates a live box selection: with shift the selection held
// before the drag is kept, otherwise it starts empty; every friendly unit whose
// screen position is inside the rectangle is added (cap 100, squads follow
// their leader). There is no drag threshold (h4 sec 3.2).
func (r *RTS) BoxSelect(x0, y0, x1, y1 float32, units []ScreenUnit, shift bool) {
	r.boxFrom(r.base, x0, y0, x1, y1, units, shift)
}

func (r *RTS) boxFrom(base map[int32]bool, x0, y0, x1, y1 float32, units []ScreenUnit, shift bool) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	r.Selected = map[int32]bool{}
	if shift {
		r.ActiveGroup = 0
		for k := range base {
			r.Selected[k] = true
		}
	} else {
		r.ActiveGroup = 0
	}
	for i := range units {
		u := &units[i]
		if u.Friendly && u.X >= x0 && u.X <= x1 && u.Y >= y0 && u.Y <= y1 {
			r.add(u)
		}
	}
}

// AssignGroup copies the free selection into group n (Ctrl+digit); empty
// selections are ignored.
func (r *RTS) AssignGroup(n int) bool {
	if n < 1 || n > MaxGroups || len(r.Selected) == 0 {
		return false
	}
	r.Groups[n] = r.Selection()
	return true
}

// RecallGroup selects group n (Alt+digit); empty groups do nothing.
func (r *RTS) RecallGroup(n int) bool {
	if n < 1 || n > MaxGroups || len(r.Groups[n]) == 0 {
		return false
	}
	r.Selected = map[int32]bool{}
	for _, id := range r.Groups[n] {
		r.Selected[id] = true
	}
	r.ActiveGroup = n
	return true
}

// HeroHotkey handles the 1-8 keys: in RTS mode the hero becomes the
// selection; the caller switches control in action mode.
func (r *RTS) HeroHotkey(a Action) (int32, bool) {
	rec, ok := r.Heroes[a]
	if !ok {
		return 0, false
	}
	if r.Active {
		r.clear()
		r.Selected[rec] = true
		r.LastHero = int(a-ActHero1) + 1
	}
	return rec, true
}

// Order turns a right-click into an order request for the selection (h4 sec
// 3.4, i56 Q4): a unit under the cursor is classified by unitKind (0xB, 1, 6,
// 8, 9, 7 in that order); an interactive weapon gives task 15, another item
// task 17; otherwise (also a unit no kind matched, LAB_0044C25F) the ground
// under the cursor (the unit's feet when the ray missed [PORT]) gives a move
// 12 (19 with ctrl) with a formation for several units. ok is false without a
// selection or a valid target.
func (r *RTS) Order(p Pick, ctrl bool) (OrderRequest, bool) {
	sel := r.Selection()
	if len(sel) == 0 {
		return OrderRequest{}, false
	}
	move := TaskRTSMoveTo
	if ctrl {
		move = TaskRTSMoveToCtrl
	}
	if p.Unit != nil {
		if o, ok := r.unitKind(p.Unit, sel); ok {
			return o, true
		}
	}
	switch {
	case p.Unit == nil && p.Item != nil && p.Item.Interactive:
		return OrderRequest{Task: TaskLargeWeaponPush, Kind: RTSKindWeapon, Units: sel, Point: p.Item.Pos, Target: p.Item.Recno}, true
	case p.Unit == nil && p.Item != nil:
		return OrderRequest{Task: TaskRTSAttackItem, Kind: RTSKindItem, Units: sel, Point: p.Item.Pos, Target: p.Item.Recno}, true
	case p.OnMap:
		if fw, ok := r.World.(RTSFacilityWorld); ok {
			switch f, v := fw.RTSFacility(p.Ground, sel); v {
			case FacilityOpen:
				return OrderRequest{Kind: RTSKindFacility, Units: sel, Point: p.Ground, Target: f}, true
			case FacilityStop:
				return OrderRequest{}, false
			}
		}
		return r.moveOrder(move, sel, p.Ground), true
	case p.Unit != nil:
		// [PORT] the port's ground ray can miss where a unit stands; the
		// ground under it is its feet.
		return r.moveOrder(move, sel, p.Unit.Pos), true
	}
	return OrderRequest{}, false
}

// unitKind is the unit branch of 0x44AC60 (scene node type 0xB) [C: i56 Q4,
// dq 0x44AC60 l.386-512]. The selection is walked in slot order; units the
// world does not know (0x428B70 != 0) are skipped.
func (r *RTS) unitKind(t *ScreenUnit, sel []int32) (OrderRequest, bool) {
	hostile := !t.Friendly && !t.Neutral // 0x5094D0
	if r.World == nil {
		if hostile {
			return OrderRequest{Task: TaskRTSAttackUnit, Kind: RTSKindAttack, Units: sel, Point: t.Pos, Target: t.Recno}, true
		}
		return OrderRequest{}, false
	}
	w := r.World
	tgt, ok := w.RTSUnit(t.Recno)
	if !ok {
		return OrderRequest{}, false
	}
	type selUnit struct {
		id int32
		u  RTSUnitInfo
	}
	var units []selUnit
	for _, id := range sel {
		if u, ok := w.RTSUnit(id); ok {
			units = append(units, selUnit{id, u})
		}
	}
	// 0xB: exactly one squad leader selected (0x4524C0 == 1), alive and the
	// controlled hero; the target talks (+0x2E9), lives and is within 100.
	leaders, leader := 0, selUnit{}
	for _, s := range units {
		if s.u.Leader {
			leaders++
			leader = s
		}
	}
	if leaders == 1 && leader.u.Alive && leader.id == w.ControlledHero() && tgt.Talk && tgt.Alive &&
		dist3(tgt.Pos, leader.u.Pos) <= RTSTalkRange {
		return OrderRequest{Kind: RTSKindTalk, Units: []int32{leader.id}, Point: tgt.Pos, Target: t.Recno}, true
	}
	if hostile {
		return OrderRequest{Task: TaskRTSAttackUnit, Kind: RTSKindAttack, Units: sel, Point: t.Pos, Target: t.Recno}, true
	}
	// 6: a siege engine with a free crew row and a selected live non-leader
	// light infantry. 0x44F750 then orders every selected live light
	// infantry onto it and drops them from the selection.
	if tgt.Crew && tgt.CrewOpen {
		var crew []int32
		for _, s := range units {
			if s.u.Alive && !s.u.Leader && s.u.LightInfantry {
				crew = append(crew, s.id)
			}
		}
		if len(crew) > 0 {
			for _, id := range crew {
				delete(r.Selected, id)
			}
			return OrderRequest{Task: TaskLargeWeaponPush, Kind: RTSKindCrew, Units: crew, Point: tgt.Pos, Target: t.Recno}, true
		}
	}
	hero, _ := w.RTSUnit(w.ControlledHero())
	same := tgt.Side == hero.Side // 0x509400(target) == 0x509400(ctl unit)
	// 8: same side, target level >= 4 and another selected live unit of level
	// >= 3; every selected live unit above level 2 follows (task 10).
	if same && tgt.Level > 3 {
		found := false
		for _, s := range units {
			if s.u.Alive && s.u.Level > 2 && s.id != t.Recno {
				found = true
				break
			}
		}
		if found {
			var f []int32
			for _, s := range units {
				// No != target test: a selected target above level 2 gets task
				// 10 too (0x44F750 l.340-372) [C i57 row 10].
				if s.u.Alive && s.u.Level > 2 {
					f = append(f, s.id)
				}
			}
			return OrderRequest{Task: TaskFollowUnit, Kind: RTSKindFollow, Units: f, Point: tgt.Pos, Target: t.Recno}, true
		}
	}
	// 9: another side, or the target leads no squad.
	if !same || !tgt.Leader {
		return OrderRequest{Kind: RTSKindNone, Target: t.Recno}, true
	}
	// 7: walking the selection, a unit above level 2 refuses; the first live
	// non-leader other than the target, of class not 8/9 and another group,
	// accepts. The candidates (0x44F750 count) are every such unit [S].
	ok7 := false
	for _, s := range units {
		if s.u.Level > 2 {
			break
		}
		if joinable(s.id, s.u, t.Recno, tgt) {
			ok7 = true
			break
		}
	}
	if ok7 {
		var c []int32
		for _, s := range units {
			if s.u.Level <= 2 && joinable(s.id, s.u, t.Recno, tgt) {
				c = append(c, s.id)
			}
		}
		return OrderRequest{Kind: RTSKindJoin, Units: c, Point: tgt.Pos, Target: t.Recno}, true
	}
	return OrderRequest{}, false
}

func joinable(id int32, u RTSUnitInfo, tid int32, t RTSUnitInfo) bool {
	return u.Alive && !u.Leader && id != tid && u.Class != 8 && u.Class != 9 && u.Group != t.Group
}

func dist3(a, b [3]float32) float32 {
	dx, dy, dz := float64(a[0]-b[0]), float64(a[1]-b[1]), float64(a[2]-b[2])
	return float32(math.Sqrt(dx*dx + dy*dy + dz*dz))
}

func (r *RTS) moveOrder(task int, sel []int32, pt [3]float32) OrderRequest {
	o := OrderRequest{Task: task, Units: sel, Point: pt, DeadlineMs: OrderDeadlineMs}
	if len(sel) > 1 && r.Lookup != nil {
		o.Dests = r.formation(sel, pt)
	}
	return o
}

// formationCols is the column count for n items: ceil(sqrt(n)) [C: i2 sec
// 2.4, FUN_00590740(sqrt n, 0, mode 2) = ceil]: 1:1, 2:2, 4:2, 5:3, 10:4.
// Always at least 1.
func formationCols(n int) int {
	return max(1, int(math.Ceil(math.Sqrt(float64(n)))))
}

// formation lays the selection out as in 0x44cfb0: units bucketed by type id
// (ascending), buckets in a block grid (spacing 400), units in a grid inside
// each bucket (80, or 200 for large units), the pattern rotated toward the
// click from the selection centroid.
func (r *RTS) formation(sel []int32, click [3]float32) []UnitDest {
	type bucket struct {
		id    int
		large bool
		units []int32
	}
	var bs []bucket
	var cx, cy float32
	n := 0
	for _, id := range sel {
		ui, ok := r.Lookup(id)
		if !ok {
			continue
		}
		cx += ui.Pos[0]
		cy += ui.Pos[1]
		n++
		i := sort.Search(len(bs), func(i int) bool { return bs[i].id >= ui.TypeID })
		if i == len(bs) || bs[i].id != ui.TypeID {
			bs = append(bs, bucket{})
			copy(bs[i+1:], bs[i:])
			bs[i] = bucket{id: ui.TypeID, large: ui.Large}
		}
		bs[i].units = append(bs[i].units, id)
	}
	if n == 0 {
		return nil
	}
	cx, cy = cx/float32(n), cy/float32(n)
	h := math.Atan2(float64(click[1]-cy), float64(click[0]-cx))
	sn, cs := float32(math.Sin(h)), float32(math.Cos(h))
	cols := formationCols(len(bs))
	var out []UnitDest
	for j, b := range bs {
		bx := float32((cols-1)*formationBlockSpacing)/2 - float32(j%cols*formationBlockSpacing)
		by := -float32(j / cols * formationBlockSpacing)
		sp := float32(formationUnitSpacing)
		if b.large {
			sp = formationLargeSpacing
		}
		uc := formationCols(len(b.units))
		for k, id := range b.units {
			ox := bx + (float32(uc-1)*sp)/2 - float32(k%uc)*sp
			oy := by - float32(k/uc)*sp
			out = append(out, UnitDest{Unit: id, Point: [3]float32{
				click[0] + cs*ox - sn*oy, click[1] + sn*ox + cs*oy, click[2]}})
		}
	}
	return out
}

// Update processes one tick in RTS mode: left press selects, holding with the
// cursor moved box-selects live, right click orders through sink, Ctrl+digit
// assigns and Alt+digit recalls groups. units and items are this frame's
// screen projections and pick is what lies under the cursor. It returns the
// issued order, if any.
func (r *RTS) Update(f *Frame, mouseDown bool, units []ScreenUnit, pick Pick, sink OrderSink) (OrderRequest, bool) {
	if !r.Active {
		return OrderRequest{}, false
	}
	x, y := float32(f.CursorX), float32(f.CursorY)
	if f.Click {
		r.Click(pick, f.Shift)
		r.dragging, r.dragX, r.dragY = true, x, y
		r.base = make(map[int32]bool, len(r.Selected))
		for k := range r.Selected {
			r.base[k] = true
		}
	}
	if r.dragging {
		if !mouseDown {
			r.dragging = false
		} else if x != r.dragX || y != r.dragY {
			r.boxFrom(r.base, r.dragX, r.dragY, x, y, units, f.Shift)
		}
	}
	for a := ActHero1; a <= ActHero8; a++ {
		if f.IsPressed(a) {
			r.HeroHotkey(a)
		}
	}
	switch {
	case f.Digit != 0 && f.Ctrl:
		r.AssignGroup(f.Digit)
	case f.Digit != 0 && f.Alt:
		r.RecallGroup(f.Digit)
	}
	if !f.RightClick {
		return OrderRequest{}, false
	}
	o, ok := r.Order(pick, f.Ctrl)
	if !ok {
		return OrderRequest{}, false
	}
	switch o.Kind {
	case RTSKindTalk, RTSKindJoin, RTSKindNone: // not task orders: never a move
		if as, ok := sink.(RTSActionSink); ok && as.RTSAction(o) {
			return o, true
		}
		return OrderRequest{}, false
	}
	if sink != nil && !sink.IssueOrder(o) {
		return OrderRequest{}, false
	}
	return o, true
}

// RTS camera constants [C] (docs/ghidra/h4-rts.md sec 2.2).
const (
	// RTSPitchDeg: pose[5] = pi/4 forced every frame (no pitch control).
	RTSPitchDeg float32 = 45
	// RTSRotateDegPerMs: pose[4] += dt*0.15*(pi/180).
	RTSRotateDegPerMs float32 = 0.15
	// RTSZoomPerMs: dist -/+= 2*dt.
	RTSZoomPerMs float32 = 2
	// RTSZoomMax: _DAT_009cff30 = 2500.0. The minimum is the shared follow
	// distance (DAT_00a0bbf0, Camera.Follow.Dist), not a constant.
	RTSZoomMax float32 = 2500
	// RTSPanPerMs: pos += dt*(5.0*dir)/10.
	RTSPanPerMs float32 = 0.5
	// RTSEdgeMargin is the edge-scroll border in pixels.
	RTSEdgeMargin float32 = 10
	// RTSEdgeSpeedScale/Base: speed = ftol(dist/2500*35+5); pos += dt*speed*dir/10.
	RTSEdgeSpeedScale float32 = 35
	RTSEdgeSpeedBase  float32 = 5
	// RTSStepDivisor is the /10 in pos += dt*v/10.
	RTSStepDivisor float32 = 10
	// RTSEntryStepDist is the final-distance probe step (_DAT_009cfca0 = 200).
	RTSEntryStepDist float32 = 200
	// RTSInitTrack / RTSDeinitTrack name the rts.cm transition tracks (1.6 s each).
	RTSInitTrack   = "rts_init"
	RTSDeinitTrack = "rts_deinit"
	// RTSAimTrack is the template of the RTS exit's first track (0x4404C0,
	// 1.6 s, played only when the hero is more than 200 from the pivot).
	RTSAimTrack = "rts_aim"
)
