package ui

import (
	"strings"

	"joanofarc/internal/resources"
)

// Inventory panel of the F1 card (draw 0x6D6740, input 0x6D8AC0, helpers
// 0x6DDF10/0x6DE060/0x6DE200/0x6DE4D0/0x6DE590) [C: docs/ghidra/i29-inventory-card.md
// sec 1]. All coordinates are absolute 1024x768 canvas pixels (the panel is not
// centred). The engine decodes the unit's equipment into an InvData every
// frame, InvState.Frame mutates it (Dirty) and the engine writes it back.

// Inventory zone ids (origin +0x11 / hover +0x2D of the inventory object).
const (
	InvZoneNone    = 0
	InvZoneWeaponB = 1  // equipment +6
	InvZoneWeaponA = 2  // equipment +2
	InvZoneBow     = 7  // equipment +0x0A
	InvZoneAmmo    = 8  // equipment +0x0E
	InvZoneBelt    = 9  // equipment +0x12, 4x1
	InvZoneBag     = 10 // equipment +0x16, 6x8
	InvZoneTroop   = 11 // equipment +0x1A, 6x4
)

// Equipped slot indices of InvData.Slots (the order of the equipment record's
// +2/+6/+0xA/+0xE pointers).
const (
	InvSlotA = iota
	InvSlotB
	InvSlotBow
	InvSlotAmmo
)

// Item class / type ids: the 1-based row of STD.SET ITEMCLAS / ITEMTYPE
// (the type word T+0/T+2 of an item record) [C FACTS i31, potions 0x15..0x19].
const (
	ItemClassPotion   = 7
	ItemClassEnhancer = 9
	ItemClassMission  = 0xF
	ItemClassArmor    = 0x10
	ItemClassCross    = 0x13

	ItemTypeLeftHand  = 8
	ItemTypeRightHand = 9
	ItemTypeTwoHand   = 10
	ItemTypeBow       = 0xB
	ItemTypeCrossbow  = 0xC
	ItemTypeArrowMin  = 0xD // 0xD..0xF arrows (bow 0xB), 0x10..0x12 bolts (crossbow 0xC)
	ItemTypeBoltMin   = 0x10
	ItemTypeAmmoMax   = 0x12
	ItemTypePotionRed = 0x15
	ItemTypePotionBlu = 0x17
	ItemTypePotionAll = 0x19
	ItemTypeLetter    = 0x23
)

// itemClassNames / itemTypeNames are STD.SET ITEMCLAS / ITEMTYPE in row order
// (read from the shipped STD.SET). item.res spells them case-insensitively;
// names absent here ("Normal Arrow 2", "Normal Rock", "Normal Weapon") map to
// 0 [H: the original's loader would reject or default them].
var itemClassNames = []string{"", "GATE", "OBSTACLE", "HOUSE", "WALL", "TERRAIN", "WEAPON", "POTION", "GOLD",
	"ENHANCER", "BOX", "LADDER", "WAVE", "SWITCH", "PATH", "MISSION", "ARMOR", "MISC", "KEG", "CROSS", "PTERRAIN"}

var itemTypeNames = []string{"", "Castle Gate", "Obstacle", "House", "Castle Wall", "Normal Terrain Object",
	"Grass Terrain object", "Permanent Terrain Object", "Normal Left Hand Weapon", "Normal Right Hand Weapon",
	"Normal Two Hand Weapon", "Normal Range Weapon", "Normal Crossbow Weapon", "Normal Arrow", "Projectile Arrow",
	"Explosive Arrow", "Normal Bolt", "Projectile Bolt", "Explosive Bolt", "Cannonball", "Normal Stone",
	"Red Potion", "Green Potion", "Blue Potion", "Yellow Potion", "All Potion", "Gold", "Amulet", "Gemstone",
	"Ring", "Box", "Normal Ladder", "Switch", "Path", "Mission item", "Mission Letter", "Armor",
	"Miscellaneous Object", "Keg", "Cross"}

func nameIndex(names []string, s string) int {
	s = strings.TrimSpace(s)
	for i := 1; i < len(names); i++ {
		if strings.EqualFold(names[i], s) {
			return i
		}
	}
	return 0
}

// ItemClassID is the class id of an item.res ItemClass name (0 unknown).
func ItemClassID(name string) int { return nameIndex(itemClassNames, name) }

// ItemTypeID is the type id of an item.res ItemType name (0 unknown).
func ItemTypeID(name string) int { return nameIndex(itemTypeNames, name) }

// IsAmmo reports an ammunition type (0xD..0x12).
func IsAmmo(t int) bool { return t >= ItemTypeArrowMin && t <= ItemTypeAmmoMax }

// ammoFits is the bow/ammo pairing: arrows need bow 0xB, bolts crossbow 0xC.
func ammoFits(bowType, ammoType int) bool {
	if ammoType >= ItemTypeBoltMin {
		return bowType == ItemTypeCrossbow
	}
	return bowType == ItemTypeBow
}

// InvEntry is one item of a slot or container: {+0 id, +2 count, +4 level,
// +6/+0xA/+0xE extras, +0x12 w, +0x13 h, +0x15 col, +0x16 row}.
type InvEntry struct {
	ID, Count, Level int
	Extra            [3]uint32
	W, H             int // stored footprint (0 = take the item's Width/Height)
	Col, Row         int
	// Index is the engine's container record number (0 = not stored yet).
	Index int
}

// InvData is a unit's equipment as the card sees it.
type InvData struct {
	Slots             [4]*InvEntry // InvSlotA, InvSlotB, InvSlotBow, InvSlotAmmo
	Belt, Bag, Troop  []InvEntry   // container entries in index order
	HasBelt, HasTroop bool         // container present (+0x12 / +0x1A != 0); the bag is always assumed
	UnitType          string       // unit type code, compared with UsableUnit
	Items             *resources.ItemCatalogue
	Dirty             bool // the frame changed something the engine must write back
	WeaponsChanged    bool // a weapon / bow / ammo slot changed (refresh reach and models)
	// Removed* list the Index of container entries taken out this frame.
	RemovedFromBelt  []int
	RemovedFromBag   []int
	RemovedFromTroop []int
}

// invGrid is one container's geometry.
type invGrid struct {
	X0, Y0     int // cell (0,0) hit origin
	Cols, Rows int
}

var (
	gridBelt  = invGrid{351, 544, 4, 1}
	gridBag   = invGrid{538, 62, 6, 8}
	gridTroop = invGrid{538, 422, 6, 4}
)

func gridOf(zone int) invGrid {
	switch zone {
	case InvZoneBelt:
		return gridBelt
	case InvZoneTroop:
		return gridTroop
	}
	return gridBag
}

func (g invGrid) contains(x, y int) bool {
	return x >= g.X0 && y >= g.Y0 && x <= g.X0+40*g.Cols && y <= g.Y0+40*g.Rows
}

// Hit rectangles, inclusive (0x5940F0 / 0x594900 / 0x593980 rects).
type irect struct{ x1, y1, x2, y2 int }

func (r irect) in(x, y int) bool { return x >= r.x1 && y >= r.y1 && x <= r.x2 && y <= r.y2 }

var (
	rectWeapon = irect{351, 60, 511, 220}
	rectBow    = irect{351, 298, 431, 460}
	rectAmmo   = irect{468, 304, 508, 464}
	rectBelt   = irect{351, 544, 510, 583}
	rectBag    = irect{538, 62, 778, 382}
	rectTroop  = irect{538, 422, 778, 582}
	rectScreen = irect{0, 0, 800, 600} // "outside the panel" test of the ground drop
)

// Info resolves an item id against the catalogue.
func (d *InvData) Info(id int) (ItemInfo, bool) { return LookupItem(d.Items, id) }

// ItemInfo is the part of an item record the card uses.
type ItemInfo struct {
	Def         resources.ItemDef
	ID          int
	Class, Type int
}

// LookupItem returns the item of a 1-based id.
func LookupItem(cat *resources.ItemCatalogue, id int) (ItemInfo, bool) {
	d, ok := cat.ByID(id)
	if !ok {
		return ItemInfo{}, false
	}
	return ItemInfo{Def: d, ID: id, Class: ItemClassID(d.ItemClass), Type: ItemTypeID(d.ItemType)}, true
}

// Footprint is the item's Width x Height cells (at least 1x1).
func (it ItemInfo) Footprint() (int, int) { return max(1, it.Def.Width), max(1, it.Def.Height) }

// Usable is the UsableUnit test: empty = anyone, else the unit type code.
func (it ItemInfo) Usable(unitType string) bool {
	u := strings.TrimSpace(it.Def.UsableUnit)
	return u == "" || strings.EqualFold(u, "NONE") || strings.EqualFold(u, strings.TrimSpace(unitType))
}

// footprint of an entry: the stored w/h when set, else the item's.
func (d *InvData) footprint(e InvEntry) (int, int) {
	if e.W > 0 && e.H > 0 {
		return e.W, e.H
	}
	if it, ok := d.Info(e.ID); ok {
		return it.Footprint()
	}
	return 1, 1
}

// list returns the entries of a container zone.
func (d *InvData) list(zone int) *[]InvEntry {
	switch zone {
	case InvZoneBelt:
		return &d.Belt
	case InvZoneTroop:
		return &d.Troop
	case InvZoneBag:
		return &d.Bag
	}
	return nil
}

func (d *InvData) present(zone int) bool {
	switch zone {
	case InvZoneBelt:
		return d.HasBelt
	case InvZoneTroop:
		return d.HasTroop
	}
	return zone == InvZoneBag
}

// EntryAt is 0x458170: the entry covering cell (col,row), last index first;
// -1 when none.
func (d *InvData) EntryAt(zone, col, row int) int {
	l := d.list(zone)
	if l == nil {
		return -1
	}
	for i := len(*l) - 1; i >= 0; i-- {
		e := (*l)[i]
		w, h := d.footprint(e)
		if col >= e.Col && col <= e.Col+w-1 && row >= e.Row && row <= e.Row+h-1 {
			return i
		}
	}
	return -1
}

func overlaps(c0, r0, w0, h0, c1, r1, w1, h1 int) bool {
	return c0 < c1+w1 && c1 < c0+w0 && r0 < r1+h1 && r1 < r0+h0
}

// Fits is 0x4574A0: the w x h block at (c,r) lies inside the grid and covers
// only free cells (or cells of entry ignore, -1 = none).
func (d *InvData) Fits(zone, w, h, c, r, ignore int) bool {
	g := gridOf(zone)
	if c < 0 || r < 0 || c+w > g.Cols || r+h > g.Rows {
		return false
	}
	l := d.list(zone)
	for i, e := range *l {
		if i == ignore {
			continue
		}
		ew, eh := d.footprint(e)
		if overlaps(c, r, w, h, e.Col, e.Row, ew, eh) {
			return false
		}
	}
	return true
}

// SingleOverlap is 0x6DE060: the one entry the block overlaps; -1 when none
// or when two different entries are overlapped.
func (d *InvData) SingleOverlap(zone, w, h, c, r int) int {
	found := -1
	for i, e := range *d.list(zone) {
		ew, eh := d.footprint(e)
		if overlaps(c, r, w, h, e.Col, e.Row, ew, eh) {
			if found >= 0 {
				return -1
			}
			found = i
		}
	}
	return found
}

// TargetCell is 0x6DE200: the cell a carried w x h item lands on in a bag for
// the cursor (mx,my); (-1,-1) outside the bag. The clamps are the original's
// (c+w > 5 -> 6-w, r+h > rows-1 -> rows-h), integer division truncates.
func TargetCell(zone, w, h, mx, my int) (int, int) {
	g := gridOf(zone)
	r := rectBag
	if zone == InvZoneTroop {
		r = rectTroop
	}
	if !r.in(mx, my) {
		return -1, -1
	}
	c := (mx - ((w-1)*40)/2 - g.X0) / 40
	row := (my - ((h-1)*40)/2 - g.Y0) / 40
	if c < 0 {
		c = 0
	} else if c+w > 5 {
		c = 6 - w
	}
	if row < 0 {
		row = 0
	} else if row+h > g.Rows-1 {
		row = g.Rows - h
	}
	return c, row
}

// add stores e at (e.Col, e.Row) of a container (0x4976E0 / 0x4975D0), with
// the item footprint copied into the entry (0x4576F0).
func (d *InvData) add(zone int, e InvEntry) {
	e.W, e.H = d.footprint(InvEntry{ID: e.ID})
	e.Index = 0
	l := d.list(zone)
	*l = append(*l, e)
	if zone == InvZoneBelt {
		d.HasBelt = true
	}
	if zone == InvZoneTroop {
		d.HasTroop = true
	}
	d.Dirty = true
}

// remove deletes entry i of a container (0x457EC0) and returns it.
func (d *InvData) remove(zone, i int) InvEntry {
	l := d.list(zone)
	e := (*l)[i]
	*l = append((*l)[:i:i], (*l)[i+1:]...)
	if e.Index != 0 {
		switch zone {
		case InvZoneBelt:
			d.RemovedFromBelt = append(d.RemovedFromBelt, e.Index)
		case InvZoneBag:
			d.RemovedFromBag = append(d.RemovedFromBag, e.Index)
		case InvZoneTroop:
			d.RemovedFromTroop = append(d.RemovedFromTroop, e.Index)
		}
	}
	d.Dirty = true
	return e
}

func (d *InvData) setSlot(slot int, e *InvEntry) {
	if e != nil {
		c := *e
		c.Index, c.W, c.H, c.Col, c.Row = 0, 0, 0, 0, 0
		e = &c
	}
	d.Slots[slot] = e
	d.Dirty, d.WeaponsChanged = true, true
}

func (d *InvData) slotItem(slot int) (ItemInfo, bool) {
	if d.Slots[slot] == nil {
		return ItemInfo{}, false
	}
	return d.Info(d.Slots[slot].ID)
}

// zoneSlot maps a slot zone to its InvData.Slots index (-1 for containers).
func zoneSlot(zone int) int {
	switch zone {
	case InvZoneWeaponA:
		return InvSlotA
	case InvZoneWeaponB:
		return InvSlotB
	case InvZoneBow:
		return InvSlotBow
	case InvZoneAmmo:
		return InvSlotAmmo
	}
	return -1
}

// ItemSound is 0x6DE4D0: the UI sound of moving an item (types 8..10
// IE_SWORD, 0xB/0xC IE_BOW, ammunition IE_ARROW, others silent).
func ItemSound(t int) string {
	switch {
	case t >= ItemTypeLeftHand && t <= ItemTypeTwoHand:
		return "IE_SWORD"
	case t == ItemTypeBow || t == ItemTypeCrossbow:
		return "IE_BOW"
	case IsAmmo(t):
		return "IE_ARROW"
	}
	return ""
}

// AddItem is 0x495F40 (give / add an item to a unit): 1 stored, 0 refused,
// negative = -(count left over). Order: stackables (class 7, 0xF, 0x10, 0x13)
// top up same-id stacks then take free bag cells; ammunition equips into an
// empty, compatible ammo slot, tops up a same-id slot, then bag stacks; melee
// weapons equip into the empty hand slot when usable, else the first free bag
// cell; bows likewise into the bow slot; enhancers into a free belt cell, else
// the bag. Any other item returns 1 without storing [C structure, S container
// identity: i32 sec 3.2]. The free-cell search is rows top to bottom, then
// columns (0x4575A0); the second container tried is the troop bag [S].
func (d *InvData) AddItem(id, level, count int, extra [3]uint32) int {
	it, ok := d.Info(id)
	if !ok {
		return 0
	}
	w, h := it.Footprint()
	maxQ := max(1, it.Def.MaxQuantity)
	free := func(zone int) (int, int, bool) {
		if !d.present(zone) {
			return 0, 0, false
		}
		g := gridOf(zone)
		for r := 0; r < g.Rows; r++ {
			for c := 0; c < g.Cols; c++ {
				if d.Fits(zone, w, h, c, r, -1) {
					return c, r, true
				}
			}
		}
		return 0, 0, false
	}
	place := func(n int) bool {
		for _, z := range []int{InvZoneBag, InvZoneTroop} {
			if c, r, ok := free(z); ok {
				d.add(z, InvEntry{ID: id, Count: n, Level: level, Extra: extra, Col: c, Row: r})
				return true
			}
		}
		return false
	}
	stack := func(n int) int { // tops up same-id stacks, returns the rest
		for _, z := range []int{InvZoneBag, InvZoneTroop} {
			l := d.list(z)
			for i := range *l {
				if n <= 0 {
					return 0
				}
				e := &(*l)[i]
				if e.ID == id && e.Count < maxQ {
					add := min(maxQ-e.Count, n)
					e.Count += add
					n -= add
					d.Dirty = true
				}
			}
		}
		return n
	}
	newStacks := func(n int) int {
		for n > 0 {
			k := min(n, maxQ)
			if !place(k) {
				return n
			}
			n -= k
		}
		return 0
	}
	switch {
	case it.Class == ItemClassPotion || it.Class == ItemClassMission || it.Class == ItemClassArmor || it.Class == ItemClassCross:
		room := 0
		_, _, cell := free(InvZoneBag)
		if !cell {
			_, _, cell = free(InvZoneTroop)
		}
		for _, z := range []int{InvZoneBag, InvZoneTroop} {
			for _, e := range *d.list(z) {
				if e.ID == id {
					room += max(0, maxQ-e.Count)
				}
			}
		}
		if !cell && room < count {
			return 0
		}
		if left := newStacks(stack(count)); left > 0 {
			return -left
		}
		return 1
	case IsAmmo(it.Type):
		n := count
		if n < 0 {
			return 1 // placed directly [S]
		}
		if d.Slots[InvSlotAmmo] == nil {
			bow, hasBow := d.slotItem(InvSlotBow)
			if !hasBow || ammoFits(bow.Type, it.Type) {
				k := min(n, maxQ)
				d.setSlot(InvSlotAmmo, &InvEntry{ID: id, Count: k, Level: level, Extra: extra})
				n -= k
			}
		} else if a := d.Slots[InvSlotAmmo]; a.ID == id && a.Count < maxQ {
			k := min(maxQ-a.Count, n)
			a.Count += k
			n -= k
			d.Dirty, d.WeaponsChanged = true, true
		}
		n = newStacks(stack(n))
		switch {
		case n == count && n > 0:
			return 0 // nothing fitted
		case n > 0:
			return -n
		}
		return 1
	case it.Type >= ItemTypeLeftHand && it.Type <= ItemTypeTwoHand:
		slot := InvSlotA
		if it.Type == ItemTypeLeftHand {
			slot = InvSlotB
		}
		if it.Usable(d.UnitType) && d.Slots[slot] == nil {
			d.setSlot(slot, &InvEntry{ID: id, Count: 1, Level: level, Extra: extra})
			return 1
		}
		if place(count) {
			return 1
		}
		return 0
	case it.Type == ItemTypeBow || it.Type == ItemTypeCrossbow:
		if it.Usable(d.UnitType) && d.Slots[InvSlotBow] == nil {
			am, hasAmmo := d.slotItem(InvSlotAmmo)
			if !hasAmmo || ammoFits(it.Type, am.Type) {
				d.setSlot(InvSlotBow, &InvEntry{ID: id, Count: count, Level: level, Extra: extra})
				return 1
			}
		}
		if place(count) {
			return 1
		}
		return 0
	case it.Class == ItemClassEnhancer:
		if it.Usable(d.UnitType) {
			if c, r, ok := free(InvZoneBelt); ok {
				d.add(InvZoneBelt, InvEntry{ID: id, Count: count, Level: level, Extra: extra, Col: c, Row: r})
				return 1
			}
		}
		if place(count) {
			return 1
		}
		return 0
	}
	return 1
}
