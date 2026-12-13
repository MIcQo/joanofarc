package ui

import "strings"

// Inventory input (0x6D8AC0) [C: i29 sec 1.4-1.8]: the hold state machine,
// pick-up, drop, return to origin, right-click use and hover. Times are the
// real-time clock (DAT_00A500B2), which keeps running while the card pauses
// the game; every decision compares absolute timestamps, so the outcome does
// not depend on the frame length (only on the frame that crosses a boundary).

// Hold states of the inventory object (+8).
const (
	HoldNone    = 0
	HoldPressed = 1 // left pressed on an item, not yet decided
	HoldCarried = 2 // short click: the item follows the cursor (click mode)
	HoldDrag    = 3 // held >= 500 ms: dragging, release drops
	HoldPlace   = 4 // carried and clicked again: release places
)

// Hold timings [C 0x6D8AC0 / 0x594D30].
const (
	InvDragMs  = 500 // held ms that turn a press into a drag
	InvClickMs = 200 // longest press-to-release of a short click
)

// InvInput is one frame of mouse state in canvas pixels.
type InvInput struct {
	X, Y        int
	NowMs       int64 // real-time clock
	LeftDown    bool  // 0x595AA0
	LeftPress   bool  // press edge (click count 1)
	LeftRelease bool  // release edge
	RightPress  bool
	// Gate is the handler's input gate: 0x432B90() == 0, unit +0x2F == 0 and
	// the unit inside the zoom-0 minimap window around the hero (0x717A90).
	Gate bool
}

// InvHost performs what the inventory cannot do on InvData alone.
type InvHost interface {
	// Sound plays a UI sound by SOUND code (IE_SWORD, IE_BOW, IE_ARROW).
	Sound(code string)
	// Drink is the potion handler of item it (0x50B4F0 red, 0x50BA00 blue,
	// 0x50BCD0 all); ignoreFull is the blue potion's fourth argument. False =
	// refused (the stack is kept).
	Drink(it ItemInfo, ignoreFull bool) bool
	// WearArmour is the class 0x10 right-click: when the unit's armour
	// defence +0x15D is below the item Defense, take it, the model variant
	// (0x511060) and the armour id +0x15F. The entry is consumed either way.
	WearArmour(it ItemInfo)
	// ViewLetter opens the letter view of a mission letter (0x6E0B70, 0x6E0900).
	ViewLetter(it ItemInfo)
	// Socketed reports a cross combined into the Saint-Catherine-de-Fierbois
	// sword: the attention message 0x4AD710(0x4DD5E0(cross name)).
	Socketed(cross ItemInfo)
	// GiveTo is a release at canvas (x, y) outside the panel rects: hit = a
	// valid unit is under the cursor (0x6FFD90), stored = it has +0x104 > 3,
	// passes the input gate and 0x495F40 accepted the item.
	GiveTo(x, y int, e InvEntry) (hit, stored bool)
	// DropGround is 0x512830: spawn the item on the ground near the unit.
	DropGround(e InvEntry) bool
}

// InvState is the inventory object's per-card state (ctor 0x6D65D0).
type InvState struct {
	Hold    uint8
	HeldMs  int64 // +0x09
	PressMs int64 // +0x0D
	// Held is the item on the cursor (+0x12 id, +0x16 count, +0x17 level,
	// +0x1B.. extras); ID 0 = nothing. Origin is its zone (+0x11),
	// OriginCol/Row the cell it came from (+0x14/+0x15).
	Held                 InvEntry
	Origin               int
	OriginCol, OriginRow int
	// Hover (+0x27/+0x29/+0x2D/+0x2F): the item under the cursor while
	// nothing is held; HoverIdx is the container entry (-1 for slots).
	HoverID, HoverLevel, HoverZone, HoverIdx int
	// LastX/LastY/MovedMs: the cursor and when it last moved (+0x31..+0x35).
	LastX, LastY int
	MovedMs      int64

	mousePressMs int64 // press time of the mouse system (short-click test)
}

// Holding reports an item on the cursor or a pending press (0x6DE1D0 is
// "hold state == 0"); the card ignores close, page switch and attribute
// clicks while it is true.
func (s *InvState) Holding() bool { return s.Hold != HoldNone }

func (s *InvState) clearHeld() {
	s.Held = InvEntry{}
	s.Origin, s.OriginCol, s.OriginRow = InvZoneNone, 0, 0
}

// Frame runs one frame of the inventory handler.
func (s *InvState) Frame(in InvInput, d *InvData, host InvHost) {
	now := in.NowMs
	if in.X != s.LastX || in.Y != s.LastY {
		s.LastX, s.LastY, s.MovedMs = in.X, in.Y, now
	}
	if in.LeftPress {
		s.mousePressMs = now
	}
	short := in.LeftRelease && now-s.mousePressMs <= InvClickMs
	if in.LeftDown && s.Hold == HoldPressed {
		s.HeldMs = now - s.PressMs
	} else {
		s.HeldMs = 0
	}
	if s.HeldMs >= InvDragMs {
		s.Hold = HoldDrag
	}
	if s.Hold == HoldPressed && short {
		s.Hold = HoldCarried
	} else if s.Hold == HoldCarried && short {
		s.Hold = HoldPlace
	}
	s.HoverID, s.HoverLevel, s.HoverZone, s.HoverIdx = 0, 0, InvZoneNone, -1
	if in.Gate && s.gated(in, d, host) {
		return
	}
	if s.Held.ID == 0 {
		s.hover(in, d)
	}
}

func (s *InvState) sound(d *InvData, host InvHost, id int) {
	if host == nil {
		return
	}
	if it, ok := d.Info(id); ok {
		if code := ItemSound(it.Type); code != "" {
			host.Sound(code)
		}
	}
}

// gated is the body behind the input gate; true = the handler returned
// before the hover pass.
func (s *InvState) gated(in InvInput, d *InvData, host InvHost) bool {
	x, y := in.X, in.Y
	if in.RightPress {
		if s.Held.ID == 0 {
			switch {
			case rectBag.in(x, y):
				if s.rightUse(d, host, InvZoneBag, (x-gridBag.X0)/40, (y-gridBag.Y0)/40, true) {
					return true
				}
			case rectTroop.in(x, y):
				if s.rightUse(d, host, InvZoneTroop, (x-gridTroop.X0)/40, (y-gridTroop.Y0)/40, false) {
					return true
				}
			}
		} else {
			if !s.returnToOrigin(d, host, true) {
				return true
			}
			s.clearHeld()
		}
	}
	if s.Held.ID != 0 {
		s.held(in, d, host)
		return true
	}
	if in.LeftPress && s.pickUp(in, d, host) {
		return true
	}
	if s.Held.ID == 0 {
		s.Hold = HoldNone
	}
	return false
}

// rightUse is the right click on a bag entry (1.7); true = returned early
// (the potion branches).
func (s *InvState) rightUse(d *InvData, host InvHost, zone, col, row int, personal bool) bool {
	i := d.EntryAt(zone, col, row)
	if i < 0 || host == nil {
		return false
	}
	l := d.list(zone)
	e := &(*l)[i]
	it, ok := d.Info(e.ID)
	if !ok {
		return false
	}
	consume := func() {
		e.Count--
		d.Dirty = true
		if e.Count <= 0 {
			d.remove(zone, i)
		}
	}
	switch it.Type {
	case ItemTypePotionRed, ItemTypePotionAll:
		if host.Drink(it, true) {
			consume()
		}
		return true
	case ItemTypePotionBlu:
		// The personal bag passes ignoreFull = 1, the troop bag 0 (the
		// asymmetry is in the original).
		if host.Drink(it, personal) {
			consume()
		}
		return true
	}
	switch {
	case it.Class == ItemClassArmor:
		if it.Usable(d.UnitType) {
			host.WearArmour(it)
			d.remove(zone, i)
		}
	case it.Class == ItemClassMission && it.Type == ItemTypeLetter:
		host.ViewLetter(it)
	case it.Def.CombineItem != "" && it.Def.ResultItem != "":
		if d.Combine(it) {
			d.remove(zone, i)
			if res, ok := d.Items.ByCode(it.Def.ResultItem); ok && strings.EqualFold(res.Raw["name"], fierbois) {
				host.Socketed(it)
			}
		}
	}
	return false
}

// fierbois is the Name of the sword the crosses socket into (0x6DE590 and
// the icon rule of 0x6D6740).
const fierbois = "Saint-Catherine-de-Fierbois"

// Combine is 0x6DE590 for cross: the first carried CombineItem (weapon slots
// A then B, then the personal bag, then the troop bag) is replaced by the
// ResultItem at its MinLevel, in the same place [C; the "any carried copy of
// the Fierbois sword" lookup of 0x6DEA60 is reduced to the CombineItem id H].
func (d *InvData) Combine(cross ItemInfo) bool {
	target := d.Items.IDByCode(cross.Def.CombineItem)
	result := d.Items.IDByCode(cross.Def.ResultItem)
	res, ok := d.Info(result)
	if target == 0 || !ok {
		return false
	}
	for _, slot := range []int{InvSlotA, InvSlotB} {
		if e := d.Slots[slot]; e != nil && e.ID == target {
			d.setSlot(slot, &InvEntry{ID: result, Count: 1, Level: res.Def.MinLevel})
			return true
		}
	}
	for _, z := range []int{InvZoneBag, InvZoneTroop} {
		for i, e := range *d.list(z) {
			if e.ID == target {
				d.remove(z, i)
				d.add(z, InvEntry{ID: result, Count: 1, Level: res.Def.MinLevel, Col: e.Col, Row: e.Row})
				return true
			}
		}
	}
	return false
}

// returnToOrigin puts the held item back where it came from. The right-click
// variant re-tests UsableUnit and the bow/ammo pairing; both variants need the
// origin cell free for containers. False = refused (the item stays held).
func (s *InvState) returnToOrigin(d *InvData, host InvHost, rightClick bool) bool {
	h := s.Held
	it, ok := d.Info(h.ID)
	if !ok {
		return true
	}
	if rightClick && !it.Usable(d.UnitType) && s.Origin != InvZoneNone {
		return false
	}
	switch s.Origin {
	case InvZoneWeaponA, InvZoneWeaponB, InvZoneBow, InvZoneAmmo:
		slot := zoneSlot(s.Origin)
		if rightClick {
			if s.Origin == InvZoneBow {
				if am, ok := d.slotItem(InvSlotAmmo); ok && !ammoFits(it.Type, am.Type) {
					return false
				}
			}
			if s.Origin == InvZoneAmmo {
				if bow, ok := d.slotItem(InvSlotBow); ok && !ammoFits(bow.Type, it.Type) {
					return false
				}
			}
		}
		if d.Slots[slot] != nil {
			return false // [PORT] the original re-equips without testing; the port refuses and keeps the slot's item
		}
		d.setSlot(slot, &h)
	case InvZoneBelt, InvZoneBag, InvZoneTroop:
		w, hh := it.Footprint()
		if !d.Fits(s.Origin, w, hh, s.OriginCol, s.OriginRow, -1) {
			return false
		}
		h.Col, h.Row = s.OriginCol, s.OriginRow
		d.add(s.Origin, h)
	default:
		return true // no origin: the original drops the item
	}
	s.sound(d, host, h.ID)
	return true
}

// held is the item-on-cursor branch: drops on a left release in state 3/4.
func (s *InvState) held(in InvInput, d *InvData, host InvHost) {
	x, y := in.X, in.Y
	placing := (s.Hold == HoldDrag || s.Hold == HoldPlace) && in.LeftRelease
	it, ok := d.Info(s.Held.ID)
	if !ok {
		s.clearHeld()
		return
	}
	if placing {
		switch {
		case rectWeapon.in(x, y):
			s.dropWeapon(d, host, it)
			return
		case rectBow.in(x, y):
			s.dropBow(d, host, it)
			return
		case rectAmmo.in(x, y):
			s.dropAmmo(d, host, it)
			return
		case rectBag.in(x, y):
			s.dropBag(in, d, host, it, InvZoneBag)
			return
		case rectTroop.in(x, y):
			s.dropBag(in, d, host, it, InvZoneTroop)
			return
		case rectBelt.in(x, y):
			s.dropBelt(in, d, host, it)
			return
		}
	}
	unitHit := false
	if placing && host != nil {
		hit, stored := host.GiveTo(x, y, s.Held)
		if stored {
			s.sound(d, host, s.Held.ID)
			s.clearHeld()
			return
		}
		if hit {
			if s.Hold != HoldDrag {
				return
			}
			unitHit = true
		}
	}
	if placing && !rectScreen.in(x, y) && !unitHit && it.Def.CanDrop && host != nil && host.DropGround(s.Held) {
		s.clearHeld()
		return
	}
	if !(s.Hold == HoldDrag && in.LeftRelease) && !unitHit {
		return
	}
	// A drag released nowhere useful: back to the origin zone.
	if s.returnToOrigin(d, host, false) {
		s.clearHeld()
	}
}

// take makes e the held item (from slot or container), keeping the origin.
func (s *InvState) take(e InvEntry) {
	s.Held = InvEntry{ID: e.ID, Count: e.Count, Level: e.Level, Extra: e.Extra}
}

func (s *InvState) placed(d *InvData, host InvHost) {
	s.sound(d, host, s.Held.ID)
	s.clearHeld()
	s.Hold = HoldNone
}

// swapped leaves the old item of a slot or cell on the cursor (state 4); the
// origin stays the one of the item that was placed (as the original).
func (s *InvState) swapped(old InvEntry) {
	s.take(old)
	s.Hold = HoldPlace
}

func (s *InvState) dropWeapon(d *InvData, host InvHost, it ItemInfo) {
	if it.Type < ItemTypeLeftHand || it.Type > ItemTypeTwoHand || !it.Usable(d.UnitType) {
		return
	}
	own, other := InvSlotA, InvSlotB // 9 and 10 go to slot A (+2), 8 to slot B (+6)
	if it.Type == ItemTypeLeftHand {
		own, other = InvSlotB, InvSlotA
	}
	h := s.Held
	switch {
	case d.Slots[own] != nil && d.Slots[other] == nil:
		old := *d.Slots[own]
		d.setSlot(own, &h)
		s.sound(d, host, h.ID)
		s.swapped(old)
	case d.Slots[own] == nil && d.Slots[other] == nil:
		d.setSlot(own, &h)
		s.placed(d, host)
	}
}

func (s *InvState) dropBow(d *InvData, host InvHost, it ItemInfo) {
	if (it.Type != ItemTypeBow && it.Type != ItemTypeCrossbow) || !it.Usable(d.UnitType) {
		return
	}
	if am, ok := d.slotItem(InvSlotAmmo); ok && !ammoFits(it.Type, am.Type) {
		return
	}
	h := s.Held
	if old := d.Slots[InvSlotBow]; old != nil {
		o := *old
		d.setSlot(InvSlotBow, &h)
		s.sound(d, host, h.ID)
		s.swapped(o)
		return
	}
	d.setSlot(InvSlotBow, &h)
	s.placed(d, host)
}

func (s *InvState) dropAmmo(d *InvData, host InvHost, it ItemInfo) {
	if !IsAmmo(it.Type) {
		return
	}
	if bow, ok := d.slotItem(InvSlotBow); ok && !ammoFits(bow.Type, it.Type) {
		return
	}
	h := s.Held
	cur := d.Slots[InvSlotAmmo]
	switch {
	case cur == nil:
		d.setSlot(InvSlotAmmo, &h)
		s.placed(d, host)
	case cur.ID != h.ID:
		o := *cur
		d.setSlot(InvSlotAmmo, &h)
		s.sound(d, host, h.ID)
		s.swapped(o)
	default: // same id: merge up to MaxQuantity, the level is ignored
		maxQ := it.Def.MaxQuantity
		s.sound(d, host, h.ID)
		d.Dirty, d.WeaponsChanged = true, true
		if h.Count+cur.Count > maxQ {
			s.Held.Count -= maxQ - cur.Count
			cur.Count = maxQ
			s.Hold = HoldPlace
			return
		}
		cur.Count += h.Count
		s.clearHeld()
		s.Hold = HoldNone
	}
}

func (s *InvState) dropBag(in InvInput, d *InvData, host InvHost, it ItemInfo, zone int) {
	w, hh := it.Footprint()
	c, r := TargetCell(zone, w, hh, in.X, in.Y)
	if c < 0 || !d.present(zone) {
		return
	}
	h := s.Held
	h.Col, h.Row = c, r
	if d.Fits(zone, w, hh, c, r, -1) {
		d.add(zone, h)
		s.placed(d, host)
		return
	}
	i := d.SingleOverlap(zone, w, hh, c, r)
	if i < 0 {
		return
	}
	l := d.list(zone)
	e := &(*l)[i]
	s.sound(d, host, h.ID)
	if e.ID == h.ID && e.Level == h.Level {
		maxQ := it.Def.MaxQuantity
		d.Dirty = true
		if h.Count+e.Count > maxQ {
			s.Held.Count -= maxQ - e.Count
			e.Count = maxQ
			s.Hold = HoldPlace
			return
		}
		e.Count += h.Count
		s.clearHeld()
		s.Hold = HoldNone
		return
	}
	old := d.remove(zone, i)
	d.add(zone, h)
	s.swapped(old)
}

func (s *InvState) dropBelt(in InvInput, d *InvData, host InvHost, it ItemInfo) {
	if it.Class != ItemClassEnhancer || !it.Usable(d.UnitType) {
		return
	}
	c, r := (in.X-gridBelt.X0)/40, (in.Y-gridBelt.Y0)/40
	w, hh := it.Footprint()
	h := s.Held
	h.Col, h.Row = c, r
	if d.Fits(InvZoneBelt, w, hh, c, r, -1) {
		d.add(InvZoneBelt, h)
		s.placed(d, host)
		return
	}
	if i := d.EntryAt(InvZoneBelt, c, r); i >= 0 {
		old := d.remove(InvZoneBelt, i)
		d.add(InvZoneBelt, h)
		s.sound(d, host, h.ID)
		s.swapped(old)
	}
}

// pickUp is the left press with nothing held (1.5); true = a press inside a
// zone (the handler returns).
func (s *InvState) pickUp(in InvInput, d *InvData, host InvHost) bool {
	x, y := in.X, in.Y
	press := func() {
		s.Hold, s.PressMs, s.HeldMs = HoldPressed, in.NowMs, 0
	}
	fromSlot := func(slot, zone int) {
		e := *d.Slots[slot]
		s.take(e)
		s.Origin = zone
		d.setSlot(slot, nil)
		s.sound(d, host, e.ID)
	}
	slotW := func(slot int) int {
		if it, ok := d.slotItem(slot); ok {
			w, _ := it.Footprint()
			return w
		}
		return 1
	}
	switch {
	case rectWeapon.in(x, y):
		press()
		if d.Slots[InvSlotB] != nil {
			fromSlot(InvSlotB, InvZoneWeaponB)
			s.Held.Count = 1
		}
		if s.Held.ID == 0 && d.Slots[InvSlotA] != nil && x <= rectWeapon.x1+slotW(InvSlotA)*40 {
			fromSlot(InvSlotA, InvZoneWeaponA)
			s.Held.Count = 1
		}
		return true
	case rectBow.in(x, y):
		press()
		if d.Slots[InvSlotBow] != nil && x <= rectBow.x1+slotW(InvSlotBow)*40 {
			fromSlot(InvSlotBow, InvZoneBow)
		}
		return true
	case rectAmmo.in(x, y):
		press()
		if d.Slots[InvSlotAmmo] != nil {
			fromSlot(InvSlotAmmo, InvZoneAmmo)
		}
		return true
	}
	for _, z := range []struct {
		zone int
		r    irect
	}{{InvZoneBag, rectBag}, {InvZoneTroop, rectTroop}, {InvZoneBelt, rectBelt}} {
		if !z.r.in(x, y) {
			continue
		}
		press()
		g := gridOf(z.zone)
		if i := d.EntryAt(z.zone, (x-g.X0)/40, (y-g.Y0)/40); i >= 0 {
			e := d.remove(z.zone, i)
			s.take(e)
			s.Origin, s.OriginCol, s.OriginRow = z.zone, e.Col, e.Row
			s.sound(d, host, e.ID)
		}
		return true
	}
	return false
}

// hover is 1.8: the item under the cursor while nothing is held.
func (s *InvState) hover(in InvInput, d *InvData) {
	x, y := in.X, in.Y
	set := func(e *InvEntry, zone, idx int) {
		s.HoverID, s.HoverLevel, s.HoverZone, s.HoverIdx = e.ID, e.Level, zone, idx
	}
	width := func(e *InvEntry) int {
		if it, ok := d.Info(e.ID); ok {
			w, _ := it.Footprint()
			return w
		}
		return 1
	}
	if rectWeapon.in(x, y) {
		if b := d.Slots[InvSlotB]; b != nil {
			if (irect{351, 60, 351 + width(b)*40, 220}).in(x, y) {
				set(b, InvZoneWeaponB, -1)
			}
		} else if a := d.Slots[InvSlotA]; a != nil {
			if (irect{351, 60, 351 + width(a)*40, 220}).in(x, y) {
				set(a, InvZoneWeaponA, -1)
			}
		}
	}
	if b := d.Slots[InvSlotBow]; b != nil && rectBow.in(x, y) && (irect{351, 298, 351 + width(b)*40, 460}).in(x, y) {
		set(b, InvZoneBow, -1)
	}
	if a := d.Slots[InvSlotAmmo]; a != nil && rectAmmo.in(x, y) {
		set(a, InvZoneAmmo, -1)
	}
	for _, z := range []struct {
		zone int
		r    irect
	}{{InvZoneBag, rectBag}, {InvZoneTroop, rectTroop}, {InvZoneBelt, rectBelt}} {
		if !z.r.in(x, y) {
			continue
		}
		g := gridOf(z.zone)
		if i := d.EntryAt(z.zone, (x-g.X0)/40, (y-g.Y0)/40); i >= 0 {
			set(&(*d.list(z.zone))[i], z.zone, i)
			return
		}
		s.HoverID = 0
	}
}
