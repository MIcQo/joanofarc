package engine

import (
	"encoding/binary"
	"math"
	"path"
	"strings"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/ui"
)

// Ground items: the treasure drop at death (0x50AFE0, docs/ghidra/i23 7.4,
// i14 Q1.7), the box content (0x48A1F0 at level 0, i31 4.6) and the
// walk-over pick-up scan 0x49DA30 (i24, i10).
//
// 0x49DA30 runs from the per-unit update 0x52C490 (param_2 == 0, l.47-50)
// for every unit with ranking +0x104 > 3, +0x22 < 4, a world cell and a
// model (l.17-25): AI generals and kings pick items up too. Every item lying
// on the floor (+0xA2 record) whose type is pickable (+0x1C4) and within
// reach (planar distance <= item model radius * scale + unit radius *
// scale, |dz| <= the unit model height +0xF4) is handled by its type /
// class (l.61-199):
//   - type 0x15 (Red Potion) while the missing HP exceeds the potion value
//     (type +0x4E): drunk at once (0x50B4F0), item removed;
//   - class 0xF named S7_food*: refused with MESSAGE 3 while the script flag
//     (set_food_can_be_picked) is clear, else removed and FoodPicked++;
//   - class 0xF with the type code S7_GOLDBAR (barrel of gold): removed, the
//     barrel counter DAT_00A591B6 goes up, SMS 11 / 12 for any picker;
//   - class 8 (GOLD): the player's gold += (count ? count : 1) * Price
//     (T+0x2E) whoever picks, SMS 3 for the controlled hero, item removed;
//   - anything else: 0x495F40 (inventory add of the picker); a non-zero
//     result removes it and posts SMS 3 for the controlled hero; a
//     ShowArmoryInterface (+0x1E8) type not yet registered is registered
//     (0x4729C0) for any picker and opens the armory (0x6BBC90) for the
//     controlled hero only.
//
// The reach is the item's collision sphere radius (model +0xC8, set by
// 0x41E850: 10 for the ammunition types 0xD..0x12, else the bounding sphere
// of the item's world model; itemPickRadius) plus the unit cylinder radius.
//
// Collision 0x6A1BB0 multiplies the sizes by model +0x28: 1 for units (no
// scale key), the .stg CreateObject Scale for stage items (0x4F3DF0
// l.264-268) and 1 for items spawned at run time [C i53, i55 Q8]. The unit
// radius and height (+0xF0 / +0xF4) are the unit.res CylinderRadius / Height
// (80 when missing). Only pickers of the controlled hero's nation scan:
// 0x41B3F0 on the unit array 0xA47C08 with DAT_00A5B9E8 (the controlled
// hero) must exist and its +2 equal the picker's +2 (dis 0x49DA91-0x49DAC0)
// [C i57 PORT r13]. [PORT] the pickers run in recno
// order and dead units do not scan; the item level of a floor item the port did not
// spawn is its MinLevel and its count 1; the "new item" pop-up flow
// (0x6BBC90) is not shown. Every successful pickup plays "PICKUP" at the
// picker's position (0x49DA30 -> 0x494810).

const (
	pickupAmmoR    = 10 // 0x41E850: item types 0xD..0x12 get a sphere of radius 10 at the origin
	pickupHeight   = 80 // model +0xF4 = unit.res CylinderHeight, 80 for the heroes [C: 0x49DA30 l.33-71, i53]; used only when the type has none
	itemOffNation  = 0x08
	itemTypeRedPot = ai.PotionRed
	itemClassGold  = 8
	itemClassMiss  = 0xF
	smsPickedUp    = 3
	// barrelItemCode is the quest item of the barrel-of-gold branch.
	barrelItemCode = "S7_GOLDBAR"
)

// floorItem is what the port knows about an item it put on the floor.
type floorItem struct {
	level, count, owner int
	// hidden: the item model was hidden at the drop (0x42CF20(0) in
	// 0x50AFE0, placeUniqueDrop); the floor draw skips it.
	hidden bool
	// boxSpawn: a box content spawn (0x48A1F0 l.110-119 / 0x48BA70
	// l.50-58), whose shape is the mesh-bounds sphere for every item type
	// (itemRecPickRadius) [C: i71 Q1].
	boxSpawn bool
	// spawnClock is DAT_00A500BA when the floor item model was created, used
	// as the start stamp for its looping "default" clip (0x42F210 -> 0x5ABE30).
	spawnClock uint32
}

// floorAfterLoad is the load's view of the floor records: the item models
// are rebuilt by the actor constructor 0x5AAB20 (+0x10A visible = 1) after
// the section 10 fix-up 0x481ED0 zeroes the model pointer +0x86, and the
// item record holds no hidden flag (0x50AFE0 hides only the model, dis
// 0x50B2A9-0x50B2B4), so a hidden unique drop shows again after a load.
// Records of items the load did not bring back are dropped.
func (m *missionScript) floorAfterLoad() {
	for rec, fl := range m.floor {
		if _, ok := m.ents.Items.Get(rec); !ok {
			delete(m.floor, rec)
			continue
		}
		fl.hidden = false
		m.floor[rec] = fl
	}
}

// spawnFloorItem creates item type id at the world position pos with the
// 0x52 pick-up data (level, count, owner) and the nation at +8; the tail
// record makes it lie on the floor (+0xA2). Returns the item recno.
func (m *missionScript) spawnFloorItem(id, level, count int, pos [3]float32, nation, owner int) int {
	if m == nil || m.unitsHost == nil || id <= 0 {
		return 0
	}
	rec := m.NewItem(id)
	it, ok := m.ents.Items.Get(int32(rec))
	if !ok {
		return 0
	}
	for k, v := range pos {
		binary.LittleEndian.PutUint32(it.Raw[uniqueDropPos+4*k:], math.Float32bits(v))
	}
	binary.LittleEndian.PutUint16(it.Raw[itemOffNation:], uint16(nation))
	it.Tail = new(uint16)
	it.SyncToRaw()
	if m.floor == nil {
		m.floor = map[int32]floorItem{}
	}
	m.floor[int32(rec)] = floorItem{level: level, count: count, owner: owner, spawnClock: uint32(m.Clock())}
	return rec
}

// attachDrops wires the death treasure and the box content to the floor.
func (cb *combatSim) attachDrops() {
	sc := cb.ps.mp.script
	if sc == nil {
		return
	}
	o := cb.ps.mp.stage.Origin
	// 0x50AFE0's floor z for every drop (combat kill and script delete):
	// the hero's stored body polygon lives in the combat sim.
	sc.bodyFloor = cb.bodyFloorOf
	cb.dropTreasure = func(v *cunit, id, level int, pos [3]float32) {
		if sc.scenarioMode() == scenarioTrainingMode {
			return // 0x50AFE0: no drop in scenario mode 2 (0x4CD510)
		}
		nation := 0
		r := cb.record(v)
		if r != nil {
			nation = int(r.NationID)
		}
		// 0x50AFE0: a unique treasure already handed out is re-rolled
		// (unique_drop.go); the result is written back to +0x1C5 / +0x1C7.
		if nid, nlvl := sc.rerollUnique(id, level); nid != id || nlvl != level {
			id, level = nid, nlvl
			if r != nil {
				putU16(r.Raw[:], unitOffTreasure, uint16(id))
				putU16(r.Raw[:], unitOffTreasureV, uint16(level))
			}
			if id <= 0 {
				// [C: 0x50AFE0, 0x464030, 0x425CE0] the original would create
				// item 0, whose type record is base-0x2BF, memory before the
				// type table (undefined). Unreachable with shipped data: the
				// unique list never draws 0 (TestRealDropData). Drop nothing.
				return
			}
		}
		// The 0x50AFE0 placement (unique_drop.go); count = the type's
		// Quantity (itemQuantity).
		var heading float32
		var u114 int32
		if r != nil {
			heading, u114 = r.Heading, int32(rdI32(r.Raw[:], unitOffNoDelete))
		}
		if sc.placeUniqueDrop(v.rec, id, level, [3]float32{o[0] + pos[0], o[1] + pos[1], pos[2]}, heading, nation, v.rec, u114) != 0 {
			cb.TreasureDrops++
		}
	}
	if cb.structs != nil {
		cb.structs.Drop = func(s *structure.Structure) {
			cb.BoxDrops++
			// The content item at the box position with the box nation
			// (boxContent).
			if !sc.boxContent(s) {
				return
			}
			if rec := sc.spawnFloorItem(s.Content, s.ContentLevel, sc.itemQuantity(s.Content), s.Pos, s.Nation, 0); rec != 0 {
				fl := sc.floor[int32(rec)]
				fl.boxSpawn = true
				sc.floor[int32(rec)] = fl
				cb.BoxContents++
			}
		}
	}
}

// boxContent decides a box's content drop. A unique content already handed
// out: an OpenWithInteract box re-rolls it (0x48BA70, unique_drop.go,
// writing +0xC2/+0xC4); a box broken by an attack drops nothing (0x48A1F0
// l.99-102 tests T+0x25B and 0x472740 and skips the spawn: no re-roll, no
// draw).
func (m *missionScript) boxContent(s *structure.Structure) bool {
	if s.Content <= 0 {
		return false
	}
	if m.unitsHost == nil {
		return true
	}
	if s.Proto != nil && s.Proto.OpenWithInteract {
		s.Content, s.ContentLevel = m.rerollUnique(s.Content, s.ContentLevel)
		return s.Content > 0
	}
	return !m.uniqueItem(s.Content) || !m.uniqueHandedOut(s.Content)
}

// itemQuantity is the type's default count T+0x2A, which the item.res
// loader 0x4A0160 fills with the 4th positional value before Price (Width
// +0x24, Height +0x26, Weight +0x28, Quantity +0x2A, MaxQuantity +0x2C;
// atoi 0x7B15CB) [C]; 0x50AFE0 passes it to the 0x52 record 0x456CD0. Every
// shipped item has Quantity >= 1, so the 1 for a missing type is never used.
func (m *missionScript) itemQuantity(id int) int {
	if d := m.itemDef(id); d != nil {
		if q := atoi(d.Raw["quantity"]); q > 0 {
			return q
		}
	}
	return 1
}

// pickupState is the pick-up scan's HUD hand-off (a food refusal waiting
// for MESSAGE 3) and its counters.
type pickupState struct {
	foodRefused bool
	radius      map[int]float32 // item type id -> collision sphere radius (itemPickRadius)
	boxRadius   map[int]float32 // item type id -> box spawn sphere radius (itemRecPickRadius)
	// Picked counts pick-ups (tests).
	Picked, Gold, Drunk int
}

// pickupScan is 0x49DA30 for every picker (ranking +0x104 > 3, +0x22 < 4),
// once per world tick.
func (ps *playSession) pickupScan() {
	if ps.mp == nil || ps.mp.ents == nil || ps.cb == nil || ps.mp.script == nil || ps.mp.stage == nil {
		return
	}
	sc := ps.mp.script
	o := ps.mp.stage.Origin
	hero, ok := ps.mp.ents.Units.Get(ps.recno)
	if !ok {
		return // 0x41B3F0(controlled hero) == 0: nobody scans
	}
	nation := rdI16(hero.Raw[:], entities.UnitOffNationID)
	for _, rec := range ps.cb.order {
		cu := ps.cb.units[rec]
		if cu == nil || !ps.cb.alive(cu) {
			continue
		}
		r := ps.cb.record(cu)
		if r == nil || rdI32(r.Raw[:], entities.UnitOffTier) <= 3 || rdI32(r.Raw[:], 0x22) >= 4 || rdI16(r.Raw[:], entities.UnitOffNationID) != nation {
			continue
		}
		p := ps.cb.pos(cu)
		if cu.hero {
			p = ps.pos
		}
		ps.pickupFor(sc, cu, [3]float32{o[0] + p[0], o[1] + p[1], p[2]})
	}
}

// pickupFor scans the floor items around one picker at world position at.
func (ps *playSession) pickupFor(sc *missionScript, cu *cunit, at [3]float32) {
	uR, uH := cu.radius, cu.height
	if cu.hero {
		uR = ps.heroRadius()
	}
	if uH <= 0 {
		uH = pickupHeight
	}
	items := ps.mp.ents.Items
	for i := items.Slots(); i >= 1; i-- {
		it, ok := items.Get(int32(i))
		if !ok || it.Tail == nil {
			continue
		}
		id := rdI16(it.Raw[:], 0x0A)
		d := sc.itemDef(id)
		if d == nil || !d.Pickable {
			continue
		}
		x := math.Float32frombits(binary.LittleEndian.Uint32(it.Raw[uniqueDropPos:]))
		y := math.Float32frombits(binary.LittleEndian.Uint32(it.Raw[uniqueDropPos+4:]))
		z := math.Float32frombits(binary.LittleEndian.Uint32(it.Raw[uniqueDropPos+8:]))
		reach := float64(ps.itemRecPickRadius(sc, int32(i), id)*ps.itemModelScale(id) + uR)
		if math.Hypot(float64(at[0]-x), float64(at[1]-y)) > reach || math.Abs(float64(at[2]-z)) > float64(uH) {
			continue
		}
		ps.pickupOne(sc, cu, int32(i), id)
	}
}

// itemPickRadius is the collision sphere radius of item type id's world model
// (model +0xC8 as the first show 0x4227C0 -> 0x41E850 sets it) [C: i71 Q1]:
// 10 for the ammunition types 0xD..0x12, else the radius of the model's
// geometry sphere (modelBoundSphere), unscaled: the caller multiplies by
// itemModelScale. No item.res row carries a CollisionType override (+0x1E9).
// Missing models give 0. Cached per type. A box content spawn takes
// itemRecPickRadius instead.
func (ps *playSession) itemPickRadius(id int) float32 {
	if r, ok := ps.pick.radius[id]; ok {
		return r
	}
	var r float32
	if sc := ps.mp.script; sc != nil && sc.unitsHost != nil {
		if d := sc.itemDef(id); d != nil {
			if t := ui.ItemTypeID(d.ItemType); t >= 0xD && t <= 0x12 {
				r = pickupAmmoR
			} else {
				r = modelSphereRadius(sc.unitsHost.fsys, itemWorldModel(d))
			}
		}
	}
	if ps.pick.radius == nil {
		ps.pick.radius = map[int]float32{}
	}
	ps.pick.radius[id] = r
	return r
}

// itemRecPickRadius is itemPickRadius for floor record rec: a box content
// spawn (0x48A1F0 / 0x48BA70) writes the mesh-bounds sphere of its model
// (geometry +0x34..+0x40) with no ammo case and no CollisionType, so an ammo
// type from a box has its model's radius, not 10 [C: i71 Q1].
func (ps *playSession) itemRecPickRadius(sc *missionScript, rec int32, id int) float32 {
	if sc == nil || !sc.floor[rec].boxSpawn {
		return ps.itemPickRadius(id)
	}
	if r, ok := ps.pick.boxRadius[id]; ok {
		return r
	}
	var r float32
	if d := sc.itemDef(id); d != nil && sc.unitsHost != nil {
		r = modelSphereRadius(sc.unitsHost.fsys, itemWorldModel(d))
	}
	if ps.pick.boxRadius == nil {
		ps.pick.boxRadius = map[int]float32{}
	}
	ps.pick.boxRadius[id] = r
	return r
}

// itemWorldModel is the model an item lies on the floor with (as the world
// drawer: Model, else ModelName).
func itemWorldModel(d *resources.ItemDef) string {
	name := strings.TrimSpace(d.Raw["model"])
	if name == "" || strings.EqualFold(name, "none") {
		name = strings.TrimSpace(d.Raw["modelname"])
	}
	if strings.EqualFold(name, "none") {
		return ""
	}
	return name
}

// modelSphereRadius is the radius of modelBoundSphere.
func modelSphereRadius(fsys *vfs.FS, name string) float32 {
	_, r, _ := modelBoundSphere(fsys, name)
	return r
}

// modelBoundSphere is the geometry sphere of a model file, model-local
// (model definition +0xC, +0x34..+0x40, written by 0x5C51B0 at load): for a
// rigid .SMO the box-midpoint centre and largest vertex distance over all
// its vertices (rigidSphere) [C: i71 Q1]. A skinned .AM1 never reaches
// 0x5C51B0: the loader 0x5C0EF0 copies the header sphere with the radius
// halved (mesh.AM1.ModelSphere) [C: dis 0x5C0EF0 / 0x5DC420]. ok is false
// when the file is missing.
func modelBoundSphere(fsys *vfs.FS, name string) ([3]float32, float32, bool) {
	if fsys == nil || name == "" {
		return [3]float32{}, 0, false
	}
	if strings.EqualFold(path.Ext(name), ".am1") {
		if m, err := resources.LoadSkinnedModel(fsys, name, "item"); err == nil && m.Mesh != nil {
			c, r := m.Mesh.ModelSphere()
			return c, r, true
		}
		return [3]float32{}, 0, false
	}
	if smo, _, err := resources.LoadSMO(fsys, name, "item"); err == nil {
		c, r := rigidSphere(smo)
		return c, r, true
	}
	return [3]float32{}, 0, false
}

// pickupOne handles one item in reach.
func (ps *playSession) pickupOne(sc *missionScript, cu *cunit, rec int32, id int) {
	d := sc.itemDef(id)
	fl, known := sc.floor[rec]
	if !known {
		fl = floorItem{level: max(1, d.MinLevel), count: 1}
	}
	class, typ := ui.ItemClassID(d.ItemClass), ui.ItemTypeID(d.ItemType)
	ws := sc.State()
	take := func(sms bool) {
		if it, ok := sc.ents.Items.Get(rec); ok {
			p := itemPos(it)
			yaw := math.Float32frombits(binary.LittleEndian.Uint32(it.Raw[itemOffYaw:]))
			ps.fx().spawnItemPickupFX(ps, rec, d, p, yaw)
		}
		// 0x49DA30 calls 0x494810("PICKUP", unit.x, unit.y, unit.z) on every
		// successful pickup branch (potion drink, barrel, food, gold, inventory).
		pos := ps.cb.pos(cu)
		if cu.hero {
			pos = ps.pos
		}
		ps.audio.playCodeAt("PICKUP", pos)
		sc.DeleteItem(int(rec))
		delete(sc.floor, rec)
		ps.pick.Picked++
		if sms && cu.hero { // SMS 3 only for the controlled hero
			ws.Notices = append(ws.Notices, gscript.SMSNotice{Row: smsPickedUp, Arg: d.Raw["name"]})
		}
	}
	switch {
	case typ == itemTypeRedPot && d.Damage < ps.cb.effMaxH(cu)-cu.hp:
		ps.cb.drink(cu, ai.PotionRed, d.Damage)
		ps.pick.Drunk++
		take(false)
	case class == itemClassMiss && strings.EqualFold(d.Code, barrelItemCode):
		// 0x49DA30 l.90-117 (dis 0x49DE47-0x49DE6C: class 0xF and stricmp
		// 0x7C07B0 of the type code with "S7_GOLDBAR" 0x9D74E0): any picker;
		// the counter DAT_00A591B6 (get_gold_crates_get) goes up and the
		// ticker shows SMS 11 for the first barrel, SMS 12 with the count
		// afterwards, kind = (head kind == 1), flag 1.
		ws.GoldCratesGot++
		row := ui.SMSBarrels
		if ws.GoldCratesGot == 1 {
			row = ui.SMSBarrel
		}
		ws.Notices = append(ws.Notices, gscript.SMSNotice{Row: row, Num: ws.GoldCratesGot, HasNum: true, KindFromHead: true, Flag: 1})
		take(false)
	case class == itemClassMiss && len(d.Code) >= 7 && strings.EqualFold(d.Code[:7], "S7_food"):
		if !ws.FoodCanBePicked {
			ps.pick.foodRefused = true
			return
		}
		ws.FoodPicked++
		take(false)
	case class == itemClassGold:
		n := fl.count
		if n == 0 {
			n = 1
		}
		amount := n * atoi(d.Raw["price"])
		ws.Gold += amount
		ps.pick.Gold += amount
		take(true)
	default:
		if ps.addToUnit(cu.rec, id, fl.level, fl.count) != 0 {
			take(true)
			if ui.IsAmmo(ui.ItemTypeID(d.ItemType)) {
				n := ps.cb.ammoLeft(cu)
				sc.Side().Set(ammoKey(int32(cu.rec)), n)
				if cu.hero && ps.bow.phase == bowIdle && n > 0 && ps.cb.hasBow(cu) {
					ps.bowDraw(cu)
				}
			}
			// 0x49DA30 l.174-199: a +0x1E8 type not in the unique registry is
			// registered for any picker; the controlled hero also gets the
			// armory (0x6BBC90 + 0x6BA4B0).
			sc.armoryRegister(id, fl.level, cu.hero)
		}
	}
}

// addToUnit is 0x495F40 on unit rec's equipment.
func (ps *playSession) addToUnit(rec, id, level, count int) int {
	sc := ps.mp.script
	u, ok := sc.ents.Units.Get(int32(rec))
	if !ok || u.Equipment == nil || sc.unitsHost.items == nil {
		return 0
	}
	code := ""
	if ut, ok := sc.unitsHost.utypes.ByID(unitTypeID(u)); ok {
		code = ut.Code
	}
	inv := decodeInventory(u.Equipment, sc.unitsHost.items, code)
	if inv == nil {
		return 0
	}
	r := inv.AddItem(id, level, count, [3]uint32{})
	if r != 0 {
		sc.noteUnique(id) // 0x495F40 -> 0x472620 (unique_drop.go)
		encodeInventory(u.Equipment, inv)
		ps.refreshEquipment(rec)
	}
	return r
}

// pickupNotices turns a food refusal into the MESSAGE 3 attention pop-up.
func (h *hudRuntime) pickupNotices(ps *playSession) {
	if ps == nil || !ps.pick.foodRefused {
		return
	}
	ps.pick.foodRefused = false
	h.foodPickupRefused("S7_food", false)
}

// itemDef is the item.res row of type id (nil when unknown).
func (h *unitsHost) itemDef(id int) *resources.ItemDef {
	if h == nil || h.items == nil || id < 1 || id > len(h.items.Items) {
		return nil
	}
	return &h.items.Items[id-1]
}

// itemModelScale is model +0x28 of a floor item of type id: the .stg
// CreateObject Scale for stage-placed items, 1.0 for items created at run
// time [C i53, i55 Q8]. CreateObject types come from the object table
// (0x4A36C0, ids 251 and up). The 9 shipped CreateObject blocks with a
// Scale other than 1.00 (brokenwall01, _rock02/03/04, irongate_s) have no
// Pickable key in their .pro, so every pickable floor item has scale 1.0
// with the shipped data. [PORT] the port's pick-up only takes item.res types
// (ids 1..250, itemDef), not Pickable object types.
func (ps *playSession) itemModelScale(id int) float32 { return 1 }
