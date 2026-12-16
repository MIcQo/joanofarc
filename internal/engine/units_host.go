package engine

import (
	"encoding/binary"
	"math"
	"strings"
	"sync"
	"unicode/utf8"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
	fscript "joanofarc/internal/format/script"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
	"joanofarc/internal/world"
)

// unitsHost is the engine side of the script unit built-ins (M8b part A,
// gameplay/script/builtins_units.go). It implements gscript.UnitHost and the
// core unit methods of gscript.Host over the packed entity records
// (entities.WorldEntities), so a script sees the same recnos, names, teams and
// nation relations that the rest of the engine reads. State with no record in
// this port (inventories, gate/wall objects, globals) lives in side.
type unitsHost struct {
	WorldHost // clock, scenario/world state (world_host.go) and the Host defaults

	ents     *entities.WorldEntities
	side     gscript.SideState
	utypes   *entities.UnitTypeTable
	typeInfo []gscript.UnitTypeInfo // precomputed UnitTypeInfo indexed by unit type ID
	// TrackIDOf resolves a unit track code (the stage .trk set).
	TrackIDOf func(name string) int
	// equipDirty lists units whose equipment a script changed (give_item.go).
	equipDirty map[int]bool
	items      *resources.ItemCatalogue
	sells      *resources.SellLists // item\sellitem.res shop lists (nil without data)

	// Spawn drop roll (0x4F8550, i23 section 7.1): drops are item\dropitem.res,
	// the chances GAMEPLAY.RES *_DI; DropRand (0..n-1) enables the roll, nil
	// leaves every unit without a rolled treasure.
	drops            *resources.DropLists
	dropInf, dropCap [7]int
	// strHP / defHP are GAMEPLAY STR_HP / DEF_HP as the i16 globals
	// DAT_00A3CC1C / DAT_00A3CCBA (C atoi, 0x51C680) the upgrade row apply
	// 0x4949F0 multiplies (unit_autoupgrade.go).
	strHP, defHP int16
	DropRand     func(n int) int
	// SearchRand is the shared simulation stream search_for_unit draws from
	// (0..n-1); nil makes every re-roll of the search fail. IdleHook runs
	// set_idle's 0x508B90 body.
	SearchRand func(n int) int
	IdleHook   func(u int)
	// SearchHook answers search_for_unit before the record search when it
	// reports ok (the AI runtime: 'E', 'S', 'T' on its units, search_unit.go).
	SearchHook func(u int, filter string, rng, fromLeader, place, a1, a2 int) (int, bool)
	// TargetHook runs after set_unit_target_unit_recno stored +0x2D7, so the
	// AI runtime's target follows the script write.
	TargetHook func(u, t int)
	// DeadHook runs set_unit_dead 0x656410 in the combat sim (fade, collision,
	// shadow, HP); it reports whether it handled the unit.
	DeadHook func(u int) bool
	// UniqueGot is the unique item registry B+0x71C (list A, unique_drop.go).
	UniqueGot []uint16
	// ArmoryGot is the armory registry B+0x728 / count +0x72C (list B):
	// ShowArmoryInterface item types already shown (0x472A90 tests, 0x4729C0
	// appends); copied from the profile P+0x30 at mission start (0x472C40)
	// and back at the mission end (0x472B00 from 0x720CA0).
	ArmoryGot []uint16
	// Carry is the campaign profile (carry_over.go): load_unit and the
	// create paths restore stored heroes from it; nil = a new game's.
	Carry *carryOver
	// deadHeroes are the ranking > 3 records copied at death (0x4CDA10).
	deadHeroes []deadHero
	// TaskSet runs after a task was stored (0x527FB0 tail: order queue
	// dropped, task 15 forces a think); the AI runtime installs it.
	TaskSet func(u, task int)
	// Orders is the AI order queue behind give_order / stop_all_order and
	// the give_order completion test; the AI runtime installs it (nil: no
	// orders, every give_order is done at once).
	Orders orderHooks
	// ItemHook is the item search 0x503680 of search_for_item; the AI runtime
	// installs it (nil finds nothing).
	ItemHook func(u int, filter string, r, flag int) int

	// main is the controlled hero as the play session selected it; the script's
	// set_main_character (DAT_00A47C36, WorldState.Main[1]) takes precedence.
	// CharMove is DAT_00A5B9F8.
	main   int
	seeded bool
	// epoch advances once per script tick; synced[recno] == epoch+1 means the
	// record's raw shadow already holds this tick's typed fields (Rec only
	// re-packs a unit once a tick: scripts walk every unit many times a tick).
	epoch  uint32
	synced []uint32
	// Placed holds the .uni Task/Range of the map units (0x558A60 gives them an
	// initial task order, 0x4E4520); the AI reads it when it takes over.
	Placed   map[int]PlacedTask
	CharMove int
	// Hooks the play session can fill in; nil = defaults.
	OnQuitRTS func()
	// Game are the live-game services of the Q4.27 built-ins (GameHost); a nil
	// field keeps the original's "no such object" answer.
	Game    gameHooks
	OrderOf func(u int) int
	// OnXP / OnLevelUp report an XP award and the levels it gained (the
	// "EXPUP" / "LEVELUP" messages of 0x5229A0 / 0x522C40); nil = ignored.
	OnXP      func(u, xp int)
	OnLevelUp func(u, gained int)
	// LevelUpQuiet is the quiet byte param_4 of 0x5229A0, handed to 0x522C40
	// as param_1 (no flash.txt when set): only SetLevel (0x523190) pushes 1;
	// the kill (0x7C6240), reward (0x471620) and script (0x65C9E0) awards
	// push 0 [C: dis 0x5231E0, 0x7C6F5D, 0x47198B, 0x65CA10]. It is true
	// while OnLevelUp runs for a SetLevel award.
	LevelUpQuiet bool
	// structs are the stage's destructible structures (destructible.go); the
	// gate and wall built-ins read and write them.
	structs *structure.Set

	fsys *vfs.FS
	// Levels supplies the STD.SET LEVEL table; the default loads it on first
	// use from the mounted data (an engine shares one copy).
	Levels func() *entities.LevelTable
	levels *entities.LevelTable
	// std holds the STD.SET UPGRADE/UPITEM lists, loaded on first use. The
	// skill tables themselves are per unit (unitSkills).
	std    *resources.STDSet
	stdTry bool
}

// upRows is the resolved UPGRADE list of a unit type: unit.res UpgradeList
// names an UPGRADE CODE (unit type +0x169 = 0x531DF0, case-insensitive), for
// troops too (i46 3: the M1 autosave holds troop lists). nil without data or
// when the name resolves to no list [H: 0x531DF0 returns 0 and 0x531E70 then
// reads the record before the table; the port gives such a type no list].
// A type without the key uses its own code [PORT]: unreachable, every shipped
// unit.res type carries UpgradeList (i50 r135, i57 row 51).
func (h *unitsHost) upRows(code string) []entities.UpRow {
	list := code
	if ut, ok := h.utypes.ByCode(code); ok && ut.Def.Raw["upgradelist"] != "" {
		list = ut.Def.Raw["upgradelist"]
	}
	if h.std == nil && !h.stdTry && h.fsys != nil {
		h.stdTry = true
		h.std, _ = resources.LoadSTDSet(h.fsys)
	}
	if h.std == nil {
		return nil
	}
	rows, ok := h.std.UpgradeTableByCode(list)
	if !ok {
		return nil
	}
	return entities.ResolveUpRows(h.std, rows)
}

// skillListMark is the value written to the unit's skill list pointer
// (+0x1AA, saved as SubPtr4) once the list exists. The original stores a heap
// pointer; its loader only tests it for zero (0x47E640 writes the count and
// entries only when it is non-zero) [H: any non-zero value].
const skillListMark = 1

// unitSkills decodes the skill table of a unit: the list object at unit
// +0x1AA (0x531360 count, 0x5313A0 entry), saved per unit by 0x47E640 as the
// SubPtr4 pointer plus 8-byte entries {i16 item (UPITEM index, 1-based),
// slots, taken, learned} (i46 3). The table is a copy; storeUnitSkills writes
// it back.
func unitSkills(u *entities.Unit) *entities.SkillTable {
	t := &entities.SkillTable{}
	if u == nil || binary.LittleEndian.Uint32(u.SubPtr4[:]) == 0 {
		return t
	}
	for _, e := range u.SubPtr4Arr {
		t.Entries = append(t.Entries, skillEntry(e))
	}
	return t
}

func skillEntry(e [8]byte) entities.SkillEntry {
	g := func(o int) int { return int(int16(binary.LittleEndian.Uint16(e[o:]))) }
	return entities.SkillEntry{Item: g(0), Slots: g(2), Taken: g(4), Learned: g(6)}
}

// storeUnitSkills writes t into the unit's saved skill list. An empty table
// leaves a unit without a list untouched (0x5313D0 allocates on the first
// entry).
func storeUnitSkills(u *entities.Unit, t *entities.SkillTable) {
	if u == nil || t == nil {
		return
	}
	if len(t.Entries) == 0 && binary.LittleEndian.Uint32(u.SubPtr4[:]) == 0 {
		return
	}
	binary.LittleEndian.PutUint32(u.SubPtr4[:], skillListMark)
	u.SubPtr4Arr = u.SubPtr4Arr[:0]
	for _, e := range t.Entries {
		var b [8]byte
		for i, v := range [4]int{e.Item, e.Slots, e.Taken, e.Learned} {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(int16(v)))
		}
		u.SubPtr4Arr = append(u.SubPtr4Arr, b)
	}
}

// levelTable is the LEVEL table (nil without game data: XP then never levels).
func (h *unitsHost) levelTable() *entities.LevelTable {
	if h.Levels != nil {
		return h.Levels()
	}
	if h.levels == nil && h.fsys != nil {
		if std, err := resources.LoadSTDSet(h.fsys); err == nil {
			h.levels = entities.NewLevelTable(std.Level)
		}
	}
	return h.levels
}

// nationSlots are the nation slots the missions use (world.NationForKingdom).
var nationSlots = map[string]int{"ENGLISH": 1, "FRENCH": 2, "MERCEN": 3}

type unitsHostCatalogues struct {
	utypes           *entities.UnitTypeTable
	typeInfo         []gscript.UnitTypeInfo
	items            *resources.ItemCatalogue
	sells            *resources.SellLists
	drops            *resources.DropLists
	dropInf, dropCap [7]int
	strHP, defHP     int16
}

type unitsCataloguesEntry struct {
	once sync.Once
	val  *unitsHostCatalogues
	err  error
}

var (
	unitsCataloguesMu    sync.Mutex
	unitsCataloguesByDir = map[string]*unitsCataloguesEntry{}
)

func buildUnitsHostCatalogues(fsys *vfs.FS) (*unitsHostCatalogues, error) {
	units, err := resources.LoadUnits(fsys)
	if err != nil {
		return nil, err
	}
	c := &unitsHostCatalogues{utypes: entities.BuildUnitTypeTable(units, nil)}
	c.items, _ = resources.LoadItems(fsys)
	c.sells, _ = resources.LoadSellLists(fsys)
	c.drops, _ = resources.LoadDropLists(fsys, c.items)
	if gp, err := resources.LoadGameplay(fsys, false); err == nil {
		c.dropInf, c.dropCap = gp.DropInf, gp.DropCap
		c.strHP, c.defHP = int16(cAtoi(gp.Raw["STR_HP"])), int16(cAtoi(gp.Raw["DEF_HP"]))
	}
	maxID := 0
	for i := range c.utypes.Types {
		if id := c.utypes.Types[i].ID; id > maxID {
			maxID = id
		}
	}
	c.typeInfo = make([]gscript.UnitTypeInfo, maxID+1)
	for i := range c.utypes.Types {
		ut := &c.utypes.Types[i]
		if ut.ID < 0 || ut.ID >= len(c.typeInfo) {
			continue
		}
		c.typeInfo[ut.ID] = computeUnitTypeInfo(ut, c.items)
	}
	return c, nil
}

func loadUnitsHostCatalogues(fsys *vfs.FS) (*unitsHostCatalogues, error) {
	if fsys.OverrideDir() != "" {
		return buildUnitsHostCatalogues(fsys)
	}
	root := fsys.Root()
	unitsCataloguesMu.Lock()
	ent := unitsCataloguesByDir[root]
	if ent == nil {
		ent = &unitsCataloguesEntry{}
		unitsCataloguesByDir[root] = ent
	}
	unitsCataloguesMu.Unlock()
	ent.once.Do(func() {
		ent.val, ent.err = buildUnitsHostCatalogues(fsys)
	})
	return ent.val, ent.err
}

func computeUnitTypeInfo(ut *entities.UnitType, items *resources.ItemCatalogue) gscript.UnitTypeInfo {
	c := unitClassID(ut.Def.Raw["unitclass"])
	info := gscript.UnitTypeInfo{Class: c, Kind: specialKind(ut.Def.Raw["special"]), Ranking: rankingID(ut.Def.Raw["ranking"])}
	for _, p := range ut.Def.AttachPoints {
		ap := gscript.AttachPoint{X: p.X, Y: p.Y, Z: p.Z, Dir: p.Dir}
		switch strings.ToUpper(p.Usage) {
		case "M":
			ap.Mask = 1
		case "F":
			ap.Mask = 2
		}
		if !strings.EqualFold(p.Weapon, "none") && items != nil && p.Weapon != "" {
			ap.Weapon = items.IDByCode(p.Weapon)
		}
		info.Attach = append(info.Attach, ap)
	}
	// +0x11C hit-target mask: the OR of the TriggerType tokens (0x525080
	// l.219-250).
	info.Flags = int(ut.Def.TriggerMask)
	return info
}

func newUnitsHost(fsys *vfs.FS, ents *entities.WorldEntities) (*unitsHost, error) {
	cat, err := loadUnitsHostCatalogues(fsys)
	if err != nil {
		return nil, err
	}
	h := &unitsHost{
		ents:     ents,
		fsys:     fsys,
		utypes:   cat.utypes,
		typeInfo: cat.typeInfo,
		items:    cat.items,
		sells:    cat.sells,
		drops:    cat.drops,
		dropInf:  cat.dropInf,
		dropCap:  cat.dropCap,
		strHP:    cat.strHP,
		defHP:    cat.defHP,
	}
	h.seedNations()
	return h, nil
}

// seedNations creates the three nation records. Relation sub-records start
// hostile (+1 = 1) between different nations; scripts then call
// set_relation_status / set_nation_friendship.
func (h *unitsHost) seedNations() {
	for i := 1; i <= len(nationSlots); i++ {
		n := entities.Nation{}
		rec := h.ents.Nations.Add(n)
		if np, ok := h.ents.Nations.Get(rec); ok {
			putU16(np.Raw[:], 0, uint16(rec))
			putU16(np.Raw[:], 2, uint16(rec)) // name index = slot
			for b := 1; b <= 20; b++ {
				if b != i {
					np.Raw[0x55+(b-1)*0xF4+1] = 1
				}
			}
		}
	}
}

func putU16(b []byte, o int, v uint16) { b[o], b[o+1] = byte(v), byte(v>>8) }
func putU32(b []byte, o int, v uint32) {
	b[o], b[o+1], b[o+2], b[o+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}

// PlacedTask is the .uni Task and Range of a map unit.
type PlacedTask struct {
	Task  int // 0x4E4610 task id, 0 = none
	Name  string
	Range int
}

// SeedMission is the .UNI pass of the mission load (0x558890 per node, before
// the script's first pass): units in .WOR node order then file order get the
// recnos 1..N, places follow, and the script's add_unit continues at N+1.
// Names (+0x3D), team ids (the .uni Group), ranking tiers, +0x102 = 1, level,
// treasure (+0x1C5/+0x1C7) and the initial task go through the same code the
// built-ins use, so teams and leaders exist before the script. It runs once.
func (h *unitsHost) SeedMission(w *world.World) {
	if h.seeded {
		return
	}
	h.seeded = true
	spawns := w.Populate(h.ents, h.utypes)
	var sector []gscript.SeedTeamUnit
	flush := func() {
		gscript.SeedSectorTeams(h, sector)
		sector = sector[:0]
	}
	for i, sp := range spawns {
		if i > 0 && sp.Stage != spawns[i-1].Stage {
			flush()
		}
		u, ok := h.ents.Units.Get(sp.Recno)
		if !ok {
			continue
		}
		u.SyncToRaw()
		h.initUnit(u, sp.Placement.UnitFile)
		h.restoreOnCreate(u, sp.Placement.UnitFile) // 0x558A60 -> 0x51DFC0 (carry_over.go)
		copyName(u.Raw[:], 0x3D, sp.Placement.Name)
		h.initPlaced(u, sp.Placement)
		u.SyncFromRaw()
		tier := 0
		if sp.Type != nil {
			tier = rankingID(sp.Type.Def.Raw["ranking"])
		}
		// 0x558A60 sets the type ranking after the spawn (0x5089E0 with type
		// +0x149); the team objects come from SeedSectorTeams below [C: dq
		// 0x558A60 l.70].
		gscript.SeedUnitTeam(h, int(sp.Recno), tier, 0) // 0x5089E0: rank > 2 gets a team object even with Group none [C: i61]
		h.SetLevel(int(sp.Recno), levelOr1(sp.Placement.UnitLevel))
		sector = append(sector, gscript.SeedTeamUnit{Recno: int(sp.Recno), Tier: tier, Group: sp.Placement.Group})
		if t := fscript.TaskID(sp.Placement.Task); t != 0 {
			if h.Placed == nil {
				h.Placed = map[int]PlacedTask{}
			}
			h.Placed[int(sp.Recno)] = PlacedTask{Task: t, Name: sp.Placement.Task, Range: sp.Placement.Range}
			// 0x558A60 (i16 Q3.5): TOWER_ATTACK (8) takes only the Range; every
			// other task takes the spawn point (ftol X, Y) and the Range.
			p := [3]int{int(u.X), int(u.Y), sp.Placement.Range}
			if t == 8 {
				p = [3]int{sp.Placement.Range}
			}
			h.storeTask(int(sp.Recno), t, 1, p, 0) // priority 1 [C: 0x558A60 l.171-181, 0x4E4520], no deadline
		}
	}
	flush()
	h.seedPlaces(w)
}

// GiveTask is the script verb give_task 0x6619D0 / give_team_task 0x661B40:
// the arguments after the task name are (priority, p1, p2, p3, timeout ms)
// [C: 0x4E4520 builds id, prio byte, p1, p2, p3, deadline]. The task goes to
// the unit through 0x527FB0; give_team_task, and RETREAT (11) with p2 == 1,
// also give it to every member of the unit's leader's team.
func (h *unitsHost) GiveTask(u, task int, p [5]int, team bool) {
	deadline := 0
	if p[4] != 0 {
		deadline = int(h.Now) + p[4]
	}
	params := [3]int{p[1], p[2], p[3]}
	if !h.storeTask(u, task, p[0], params, deadline) {
		return
	}
	if !team && !(task == 11 && p[2] == 1) {
		return
	}
	up, ok := h.ents.Units.Get(int32(u))
	if !ok {
		return
	}
	lead := up
	if up.Sub33 == nil {
		l := int(int16(binary.LittleEndian.Uint16(up.Raw[entities.UnitOffLeader:])))
		if lead, ok = h.ents.Units.Get(int32(l)); l == 0 || !ok || lead.Sub33 == nil {
			return
		}
	}
	list := teamList(lead.Sub33[:])
	for i := len(list) - 1; i >= 0; i-- { // 0x6619D0 walks the list backwards
		h.storeTask(list[i], task, p[0], params, deadline)
	}
}

// SearchItem is gscript.ItemSearcher: search_for_item's 0x503680.
func (h *unitsHost) SearchItem(u int, filter string, r, flag int) int {
	if h.ItemHook == nil {
		return 0
	}
	return h.ItemHook(u, filter, r, flag)
}

// storeTask is 0x527FB0: the validator 0x527F10 accepts the task when the
// unit has none, its current priority (signed byte +0x2A9) is lower, or its
// current deadline (+0x2B6) passed; the order queue is then dropped (0x528300)
// and the task stored: id +0x2A5, priority, p1..p3 +0x2AA..+0x2B2, deadline
// +0x2B6. 0x527F10 first refuses every task while the prisoner byte
// +0x2E1 (0x432B90) is non-zero. TaskSet runs the AI side (order cancel,
// task 15 forced think).
func (h *unitsHost) storeTask(u, task, prio int, p [3]int, deadline int) bool {
	up, ok := h.ents.Units.Get(int32(u))
	if !ok {
		return false
	}
	b := up.Raw[:]
	if b[unitOffPrisoner] != 0 {
		return false
	}
	if cur := rdI32(b, entities.UnitOffTask); cur != 0 {
		dl := uint32(rdI32(b, unitOffTaskP4))
		if !(int8(b[unitOffTaskPrio]) < int8(prio) || (dl != 0 && dl < uint32(h.Now))) {
			return false
		}
	}
	putU32(b, entities.UnitOffTask, uint32(int32(task)))
	b[unitOffTaskPrio] = byte(prio)
	for i, off := range []int{entities.UnitOffTaskP1, entities.UnitOffTaskP2, entities.UnitOffTaskP3} {
		putU32(b, off, uint32(int32(p[i])))
	}
	putU32(b, unitOffTaskP4, uint32(int32(deadline)))
	if h.TaskSet != nil {
		h.TaskSet(u, task)
	}
	return true
}

// unitOffTaskSaved is the saved task block (+0x2BE, 25 bytes like the current
// one at +0x2A5) [C: i35, dis 0x5283E4].
const (
	unitOffTaskSaved = 0x2BE
	taskBlockLen     = 0x19
)

// StopCurrTask is stop_curr_task 0x652370 -> 0x528300 on the unit itself (no
// leader fallback): a LARGE_WEAPON_PUSH (15) crew unit with a cached slot
// (+0x380 >= 0) frees that slot of the engine in p1 and its crew link; then
// the current (+0x2A5) and saved (+0x2BE) task blocks are zeroed
// (0x4E4520(0,...) twice). The order queue is untouched, so the next
// give_task of any priority is accepted (0x527F10 sees task 0) [C: dq
// 0x652370, 0x528300; i58 Q6].
func (h *unitsHost) StopCurrTask(u int) {
	up, ok := h.ents.Units.Get(int32(u))
	if !ok {
		return
	}
	b := up.Raw[:]
	if rdI32(b, entities.UnitOffTask) == ai.TaskLargeWeaponPush {
		if slot := rdI32(b, unitOffAttCache); slot >= 0 {
			eng := rdI32(b, entities.UnitOffTaskP1)
			if arr := h.side.Attach[eng]; arr != nil {
				if slot < len(arr.Occ) {
					arr.Occ[slot] = 0
				}
				if slot < len(arr.Res) {
					arr.Res[slot] = 0
				}
			}
			putU32(b, unitOffAttEngine, 0)
			putU32(b, unitOffAttIndex, 0)
			putU32(b, unitOffAttCache, 0xFFFFFFFF)
		}
	}
	for i := 0; i < taskBlockLen; i++ {
		b[entities.UnitOffTask+i] = 0
		b[unitOffTaskSaved+i] = 0
	}
}

// orderHooks are the AI order-queue services of the script order verbs.
type orderHooks struct {
	// Give is give_order 0x661340 (p = prio, team, p1..p4, timeout ms).
	Give func(u, id int, p [7]int)
	// StopAll is stop_all_order 0x6618F0.
	StopAll func(u int)
	// Pending reports the order running or queued on u (0x4BB8D0).
	Pending func(u, id int) bool
	// Skip is the cut-scene shortcut of 0x661CA0 (units_order_skip.go).
	Skip func(u, id int) bool
}

// GiveOrder is the give_order verb: arguments after the order name are
// (priority, team flag, p1, p2, p3, p4, timeout ms) [C: FACTS g1#Q4.4 args
// 3..9, i31 0x546050; the S1L1 TURN calls pass prio 3, team 0, rotation,
// 0, 0, 0, 2500].
func (h *unitsHost) GiveOrder(u, order int, p [7]int) {
	if h.Orders.Give != nil && h.UnitValid(u) {
		h.Orders.Give(u, order, p)
	}
}

// StopAllOrder is stop_all_order 0x6618F0.
func (h *unitsHost) StopAllOrder(u int) {
	if h.Orders.StopAll != nil && h.UnitValid(u) {
		h.Orders.StopAll(u)
	}
}

// OrderDone is the tail of 0x661CA0: done when the order is neither running
// nor queued (an invalid unit is done; core.go tests validity and the
// cut-scene skip first).
func (h *unitsHost) OrderDone(u, order int) bool {
	if h.Orders.Pending == nil {
		return true
	}
	return !h.Orders.Pending(u, order)
}

// CurrTaskPara is get_curr_task_para 0x652190: parameter n of the unit's task,
// else of its leader's.
func (h *unitsHost) CurrTaskPara(u, n int) int {
	offs := []int{entities.UnitOffTaskP1, entities.UnitOffTaskP2, entities.UnitOffTaskP3, unitOffTaskP4}
	if n < 1 || n > 4 {
		return 0
	}
	up, ok := h.ents.Units.Get(int32(u))
	if !ok {
		return 0
	}
	if rdI32(up.Raw[:], entities.UnitOffTask) == 0 {
		lead := int(int16(binary.LittleEndian.Uint16(up.Raw[entities.UnitOffLeader:])))
		lr, ok := h.ents.Units.Get(int32(lead))
		if lead == 0 || !ok {
			return 0
		}
		up = lr
	}
	return rdI32(up.Raw[:], offs[n-1])
}

func levelOr1(l int) int {
	if l < 1 {
		return 1
	}
	return l
}

// initPlaced writes the .uni treasure: the item type (by code) into +0x1C5 and
// its level into +0x1C7; TreasureLevel -1 (or unset) takes the item's default
// level (0x4A36C0 / item record +0x36).
//
// 0x558A60:142-198 resolves the name as a DROPITEM.RES list first (0x463ED0,
// case-insensitive 0x7C07B0): a list draws the treasure and its level with
// 0x464030 (game stream 0xA45FA8; TreasureLevel is then ignored). Only a name
// that is no list is looked up as an item code (0x4A36C0). A name that is
// neither (S5L1_4.stg "fd_bread_meat") writes nothing, so the spawn roll of
// rollDrop stays (i48 8). "none" is no list and no item either.
func (h *unitsHost) initPlaced(u *entities.Unit, pl resources.UnitPlacement) {
	if pl.Treasure == "" || strings.EqualFold(pl.Treasure, "none") {
		return
	}
	if l := h.drops.Index(pl.Treasure); l != 0 {
		if h.DropRand == nil {
			return // no draw stream: no list draw [PORT]
		}
		id, lvl := h.drops.Draw(l, h.DropRand)
		putU16(u.Raw[:], 0x1C5, uint16(id)) // 0x464030 writes 0 when nothing is drawn
		if id != 0 {
			putU16(u.Raw[:], 0x1C7, uint16(lvl))
		}
		return
	}
	id := h.ItemTypeID(pl.Treasure)
	if id == 0 {
		return
	}
	lvl := pl.TreasureLevel
	if lvl < 0 {
		lvl = h.ItemTypeInfo(id).MinLevel
	}
	putU16(u.Raw[:], 0x1C5, uint16(id))
	putU16(u.Raw[:], 0x1C7, uint16(lvl))
}

// Advance moves the script clock and starts a new record-sync epoch.
func (h *unitsHost) Advance(dtMs int) {
	h.epoch++
	h.WorldHost.Advance(dtMs)
}

// Place slot table (0x438420, 0x45E620, 0x4C2470, 0x4C24B0, 0x4C2540):
// count +0xC2 (placeOffSlotCount), occupant of slot i (1-based) at +0x192 +
// 4*i (placeOffSlots).
const (
	placeMaxSlots   = 13
	placeOffSlotPos = 0xC6  // 12 bytes per slot, slot i at +0xC6 + 12*(i-1)
	placeOffSlotDir = 0x162 // float radians, slot i at +0x15E + 4*i
)

func (h *unitsHost) seedPlaces(w *world.World) {
	// Places: the +0x3A box of 0x55A090 [C: l.199-258, dis 0x55A710; i53].
	// HD == 0: world box (X +- W/2, Y +- L/2, Z - 64 .. Z + H + 64). HD != 0:
	// the box is stored local (-W/2, -L/2, -64)..(W/2, L/2, H + 64) and the
	// readers (0x4C3330 -> 0x60D5F0) compare raw world points with it, so a
	// rotated place only holds points near the world origin: an original
	// quirk, ported as is.
	for _, st := range w.Stages {
		for _, pd := range st.Places {
			if pd.Facility {
				continue
			}
			rec := h.ents.Places.Add(entities.Place{})
			p, _ := h.ents.Places.Get(rec)
			putU16(p.Raw[:], 0, uint16(rec))
			copyName(p.Raw[:], 0x05, pd.Name)
			putU32(p.Raw[:], 0x26, uint32(world.NationForKingdom(pd.Kingdom)))
			putU32(p.Raw[:], 0x1DE, 1)
			cx, cy := st.Origin[0]+pd.X, st.Origin[1]+pd.Y
			// Byte +4 is the PLACE_SCALE kind, +0x2A the position, +0x36 the
			// HD in radians (0x55A090) [C i57 D48; FACTS i40].
			p.Raw[placeOffKind] = byte(placeScaleKind(pd.Scale))
			for i, f := range [3]float32{cx, cy, pd.Z} {
				putU32(p.Raw[:], placeOffPos+4*i, f32bits(f))
			}
			putU32(p.Raw[:], placeOffHD, f32bits(float32(float64(pd.HD)*0.017453292519943295)))
			box := placeBox(cx, cy, pd)
			for i, f := range box {
				putU32(p.Raw[:], 0x3A+4*i, f32bits(f))
			}
			// Parking slots (0x55A090 -> 0x438420, at most 13): count +0xC2,
			// points +0xC6 + 12*i (x, y + the map origin), headings +0x162 +
			// 4*i in radians (PARKING_DIR * 0.017453292).
			for i, pk := range pd.Parkings {
				if i >= placeMaxSlots {
					break
				}
				off := placeOffSlotPos + 12*i
				putU32(p.Raw[:], off, f32bits(st.Origin[0]+pk.Pos[0]))
				putU32(p.Raw[:], off+4, f32bits(st.Origin[1]+pk.Pos[1]))
				putU32(p.Raw[:], off+8, f32bits(pk.Pos[2]))
				putU32(p.Raw[:], placeOffSlotDir+4*i, f32bits(float32(float64(pk.Dir)*0.017453292519943295)))
				putU32(p.Raw[:], placeOffSlotCount, uint32(i+1))
			}
		}
	}
}

// Place record fields of 0x55A090 read by the shelter test 0x68A170.
const (
	placeOffKind  = 0x04 // byte: PLACE_SCALE kind
	placeOffPos   = 0x2A // 3 floats: world position (X, Y + the map origin, Z)
	placeOffHD    = 0x36 // float: HD in radians
	placeUmbrella = 4
)

// placeScaleKind is the PLACE_SCALE string of 0x55A090 (case-insensitive):
// VILLAGE 1, TOWN 2, CASTLE 3, UMBRELLA 4 (strings 0x9D8460 / 58 / 50 / 44)
// [C]; anything else 0 [S].
func placeScaleKind(s string) int {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "VILLAGE":
		return 1
	case "TOWN":
		return 2
	case "CASTLE":
		return 3
	case "UMBRELLA":
		return placeUmbrella
	}
	return 0
}

// placeBox is the 0x55A090 place box for a place centred at world (cx, cy)
// (64.0 = 0x9D0748, 2.0 = 0x9CF794).
func placeBox(cx, cy float32, pd resources.PlaceDef) [6]float32 {
	w2, l2 := pd.Width/2, pd.Length/2
	if pd.HD != 0 {
		return [6]float32{-pd.Width * 0.5, -pd.Length * 0.5, -64, pd.Width * 0.5, pd.Length * 0.5, pd.Height + 64}
	}
	return [6]float32{cx - w2, cy - l2, pd.Z - 64, cx + w2, cy + l2, pd.Height + 64 + pd.Z}
}

// initUnit fills the type-derived fields of a unit record.
func (h *unitsHost) initUnit(u *entities.Unit, code string) {
	putU16(u.Raw[:], 0x102, 1) // every spawned unit; set_main_character clears it for the hero
	ut, ok := h.utypes.ByCode(code)
	if !ok {
		return
	}
	r := ut.Def.Raw
	putU16(u.Raw[:], entities.UnitOffType, uint16(ut.ID))
	// 0x4F8550 l.68-69: strcpy of the type's Name (type +0xB4, at most 0x28
	// characters, 0x525080 l.95) into +0x3D and of its ShortName (type +0xDE,
	// at most 0x20, l.98) into +0x7F. The map placement 0x558A60 writes the
	// .uni name over +0x3D afterwards (SeedMission).
	copyTypeName(u.Raw[:], 0x3D, r["name"], 0x28)
	copyTypeName(u.Raw[:], 0x7F, r["shortname"], 0x20)
	u.HP = int32(atoi(r["hp"]))
	u.BaseMaxHP, u.MaxHP = u.HP, u.HP
	u.Energy = int32(atoi(r["ep"]))
	u.MaxEnergy = u.Energy
	// 0x51DFC0 -> 0x4F8550 allocates the equipment object of every spawned
	// unit (+0x1C1); when the unit type's ranking (+0x149) > 2 (0x4F88B5),
	// 0x495B40 allocates all three containers: bag (6x8), troop (6x4), and
	// belt (4x1).
	if u.Equipment == nil {
		if rankingID(r["ranking"]) > 2 {
			u.Equipment = entities.NewHeroEquipment()
		} else {
			u.Equipment = &entities.Equipment{}
		}
		spawnEquipment(u.Equipment, h.items, r) // the type's default weapons (spawn_equipment.go)
	}
	// 0x4F8550 l.85: armour level +0x15D = type +0x16D, unit.res EArmorId read
	// by 0x525080 through atol (leading blanks, sign, digits; "NONE" -> 0)
	// [C i68 Q6]. The carry-over restore 0x4C96F0 overrides it later.
	u.ArmorLevel = int16(atoiC(strings.TrimLeft(r["earmorid"], " \t\r\n")))
	// 0x4F8550 l.244-250: unit level +0x124 = type +0x199 (unit.res Level);
	// XP +0x126 = 0 for level < 2, else levelTable.Rec(level-1).Experience.
	lvl := atoi(r["level"])
	putU16(u.Raw[:], entities.UnitOffLevel, uint16(int16(lvl)))
	u.XP = 0
	if lvl >= 2 {
		if lt := h.levelTable(); lt != nil {
			if row, ok := lt.Rec(lvl - 1); ok {
				u.XP = int32(row.Experience)
			}
		}
	}
	u.SyncToRaw()
	// 0x4F8550: +0x15F = type +0x16F, the 1-based item index of EArmorCode
	// (0x525080 via 0x4A36C0, case-insensitive); 0 when the key is absent or
	// the code is unknown [C i67 Q2].
	if h.items != nil {
		putU16(u.Raw[:], entities.UnitOffArmorID, uint16(int16(h.items.IDByCode(strings.TrimSpace(r["earmorcode"])))))
	}
	// 0x4F8550 l.70 writes ranking +0x104 = 0: the type ranking comes later
	// (map placement 0x558A60, set_unit_ranking), through 0x5089E0, so a
	// script's set_unit_ranking(hero, "GENERAL") creates the team object.
	putU32(u.Raw[:], entities.UnitOffTier, 0)
	putU32(u.Raw[:], 0x335, 1) // one world region
	// 0x4F8550: sight +0x3C1 = DAT_00A3CC44, GAMEPLAY.RES {MINIMAP} VISION_R
	// (shipped 2000; the port uses the constant, the key is not read).
	putU32(u.Raw[:], unitOffVision, visionR)
	// Crew state (S06 +0x380..+0x38C): no cached slot, and a type with attach
	// points (siege engines) has +0x38C set, which is_all_attached and the other
	// attach built-ins test first. Nothing else in the port writes it [PORT].
	putU32(u.Raw[:], 0x380, 0xFFFFFFFF)
	if len(ut.Def.AttachPoints) > 0 {
		putU16(u.Raw[:], 0x38C, 1)
	}
	u.SyncFromRaw()
	h.rollDrop(u, r)
	// 0x4F8550: 0x523240(0) makes the level-0 upgrades of the type's list
	// slots on the unit's own table (+0x1AA), then every entry is taken once
	// (0x531520 -> 0x5315A0), so they are learned at creation (i46 3).
	if rows := h.upRows(code); rows != nil {
		st := unitSkills(u)
		st.Unlock(0, rows)
		st.AutoTake()
		storeUnitSkills(u, st)
	}
}

// rollDrop is the treasure roll of 0x4F8550: a type with a drop list (the
// DropItemList key resolves) rolls rand(100) <= chance by ranking and class
// (ranking >= 4 always; 3 captains; below 3 infantry; a class outside 1..6
// never rolls and draws no random number) and on success draws one entry of
// the list into +0x1C5 / +0x1C7. A .UNI Treasure key overrides it afterwards.
func (h *unitsHost) rollDrop(u *entities.Unit, r map[string]string) {
	if h.DropRand == nil || h.drops == nil {
		return
	}
	list := h.drops.Index(r["dropitemlist"])
	if list == 0 {
		return
	}
	rank, class := rankingID(r["ranking"]), unitClassID(r["unitclass"])
	ok := rank >= 4
	if !ok && class >= 1 && class <= 6 {
		chance := h.dropInf[class]
		if rank == 3 {
			chance = h.dropCap[class]
		}
		ok = h.DropRand(100) <= chance
	}
	if !ok {
		return
	}
	if id, lvl := h.drops.Draw(list, h.DropRand); id != 0 {
		putU16(u.Raw[:], unitOffTreasure, uint16(id))
		putU16(u.Raw[:], unitOffTreasureV, uint16(lvl))
	}
}

// toCP1252 converts valid UTF-8 strings (from decoded .uni/.res files) to
// single-byte Windows-1252 bytes matching joan.exe's C-string unit records
// (+0x3D/+0x7F) and raw Windows-1252 .sce script literals; strings already
// containing raw non-UTF-8 Windows-1252 bytes are preserved as-is.
func toCP1252(s string) []byte {
	if !utf8.ValidString(s) {
		return []byte(s)
	}
	return savecompat.EncodeCP1252(s)
}

func copyName(b []byte, o int, s string) {
	for i := 0; i < 0x40; i++ {
		b[o+i] = 0
	}
	copy(b[o:o+0x40], toCP1252(s))
}

// copyTypeName is the strcpy of a unit type string of at most n characters
// (the loader's strncpy bound) with its terminator.
func copyTypeName(b []byte, o int, s string, n int) {
	raw := toCP1252(s)
	if len(raw) > n {
		raw = raw[:n]
	}
	copy(b[o:], raw)
	b[o+len(raw)] = 0
}

func f32bits(f float32) uint32 { return math.Float32bits(f) }

// ---- gscript.Host (core unit methods) --------------------------------------

func (h *unitsHost) UnitValid(u int) bool { return h.ents.Units.IsLive(int32(u)) }

// SearchUnitByCode returns the highest recno whose type code matches
// (descending, like the by-name search).
func (h *unitsHost) SearchUnitByCode(code string) int {
	ut, ok := h.utypes.ByCode(code)
	if !ok {
		return 0
	}
	for n := h.ents.Units.Slots(); n >= 1; n-- {
		if u, ok := h.ents.Units.Get(int32(n)); ok && int(u.Raw[entities.UnitOffType])|int(u.Raw[entities.UnitOffType+1])<<8 == ut.ID {
			return n
		}
	}
	return 0
}

func (h *unitsHost) AddUnit(code, nation string) int {
	if _, ok := h.utypes.ByCode(code); !ok {
		return 0 // 0x5270B0 finds no type: add_unit makes no unit (i8)
	}
	u := entities.Unit{NationID: int16(h.NationID(nation))}
	rec := h.ents.Units.Add(u)
	h.ents.AddNationMember(int32(u.NationID))
	up, _ := h.ents.Units.Get(rec)
	up.Recno = int16(rec)
	up.SyncToRaw()
	h.ents.RefreshNationLists(rec) // 0x509250 -> 0x4B5E40
	h.initUnit(up, code)
	h.restoreOnCreate(up, code) // 0x51DFC0: a carried hero of this code (carry_over.go)
	return int(rec)
}

func (h *unitsHost) SetUnitPos(u int, x, y, z float64) {
	if up, ok := h.ents.Units.Get(int32(u)); ok {
		up.X, up.Y, up.Z = float32(x), float32(y), float32(z)
		up.SyncToRaw()
	}
}

func (h *unitsHost) SetUnitDir(u int, deg float64) {
	if up, ok := h.ents.Units.Get(int32(u)); ok {
		// 0x655590: the radians go to +0x1A (0x4FF870) and the raw degrees to
		// +0x1E (0x50ABD0); the typed Heading is the +0x1E field the sim drives.
		up.Heading = float32(deg)
		up.AnimPhase = float32(deg * 0.0174533)
		up.SyncToRaw()
	}
}

// UnitDir is the heading in radians. The sim drives the degrees at +0x1E and
// never refreshes the cached radians at +0x1A, so the radians are derived from
// +0x1E (the original's +0x1A is the actual heading, +0x1E the desired one;
// the port's sim stores its actual heading at +0x1E) [C: 0x655680, 0x4FF850,
// 0x50AC00; i53]; get_unit_dir truncates (core.go). set_unit_dir and the .UNI
// seed write both fields.
func (h *unitsHost) UnitDir(u int) float64 {
	if up, ok := h.ents.Units.Get(int32(u)); ok {
		return float64(up.Heading) * 0.017453292
	}
	return 0
}

// ---- gscript.UnitHost ------------------------------------------------------

func (h *unitsHost) Slots(t gscript.Table) int {
	switch t {
	case gscript.TabUnit:
		return h.ents.Units.Slots()
	case gscript.TabItem:
		return h.ents.Items.Slots()
	case gscript.TabPlace:
		return h.ents.Places.Slots()
	case gscript.TabFacility:
		return h.ents.Facilities.Slots()
	case gscript.TabNation:
		return h.ents.Nations.Slots()
	}
	return 0
}

func (h *unitsHost) Rec(t gscript.Table, n int) []byte {
	r := int32(n)
	switch t {
	case gscript.TabUnit:
		if u, ok := h.ents.Units.Get(r); ok {
			if n >= len(h.synced) {
				h.synced = append(h.synced, make([]uint32, n+1-len(h.synced)+64)...)
			}
			if n >= 0 && h.synced[n] != h.epoch+1 {
				u.SyncToRaw() // typed fields (position, HP) may have moved since the last tick
				h.synced[n] = h.epoch + 1
			}
			return u.Raw[:]
		}
	case gscript.TabItem:
		if it, ok := h.ents.Items.Get(r); ok {
			return it.Raw[:]
		}
	case gscript.TabPlace:
		if p, ok := h.ents.Places.Get(r); ok {
			return p.Raw[:]
		}
	case gscript.TabFacility:
		if f, ok := h.ents.Facilities.Get(r); ok {
			return f.Raw[:]
		}
	case gscript.TabNation:
		if p, ok := h.ents.Nations.Get(r); ok {
			return p.Raw[:]
		}
	}
	return nil
}

func (h *unitsHost) Touch(t gscript.Table, n int) {
	if t == gscript.TabUnit {
		if u, ok := h.ents.Units.Get(int32(n)); ok {
			u.SyncFromRaw()
		}
	}
}

func (h *unitsHost) Side() *gscript.SideState { return &h.side }

func (h *unitsHost) UnitTypeID(code string) int {
	if ut, ok := h.utypes.ByCode(code); ok {
		return ut.ID
	}
	return 0
}

func (h *unitsHost) UnitTypeInfo(id int) gscript.UnitTypeInfo {
	if id >= 0 && id < len(h.typeInfo) {
		return h.typeInfo[id]
	}
	if h.utypes == nil {
		return gscript.UnitTypeInfo{}
	}
	ut, ok := h.utypes.ByID(id)
	if !ok {
		return gscript.UnitTypeInfo{}
	}
	return computeUnitTypeInfo(&ut, h.items)
}

// specialKind maps the unit.res Special key to the type record's +0x118 kind
// (0x525080, h3 section 1 / i24 6: NORMAL 0, HORSE 2, ELEPHANT 3, CANNON 4,
// FAUCONNEAU 5, CROSSBOW 6, ANIMAL 7, SEIGE_TOWER 8, BOMBARD 9, TREBUCHET 10,
// BATTERING_RAM 11, AUTOBOW 12, any other key 13). MAIN is 1 and SPECIAL 14
// (0x525080 l.105-200, i50); the original leaves +0x118 unchanged for any
// other key, and has no SIEGE_TOWER alias, neither of which shipped data
// reaches. The attach built-ins switch on this value (0x657670).
func specialKind(s string) int {
	k := strings.ToUpper(strings.TrimSpace(s))
	for i, n := range []string{"NORMAL", "MAIN", "HORSE", "ELEPHANT", "CANNON", "FAUCONNEAU", "CROSSBOW", "ANIMAL", "SEIGE_TOWER", "BOMBARD", "TREBUCHET", "BATTERING_RAM", "AUTOBOW"} {
		if k == n {
			return i
		}
	}
	if k == "SIEGE_TOWER" {
		return 8
	}
	if k == "" {
		return 0
	}
	return 13
}

// SpawnUnitByType creates a unit of a type id for a nation slot (0x51DFC0,
// used by recruit_team_member).
func (h *unitsHost) SpawnUnitByType(typeID, nation int) int {
	ut, ok := h.utypes.ByID(typeID)
	if !ok {
		return 0
	}
	rec := h.ents.Units.Add(entities.Unit{NationID: int16(nation)})
	h.ents.AddNationMember(int32(nation))
	up, _ := h.ents.Units.Get(rec)
	up.Recno = int16(rec)
	up.SyncToRaw()
	h.ents.RefreshNationLists(rec) // 0x509250 -> 0x4B5E40
	h.initUnit(up, ut.Def.Code)
	// The garrison and barrack spawners follow 0x51DFC0 with 0x5089E0(type
	// +0x149), the type ranking [C: dq 0x467590 l.54/137, 0x46A040 l.85]; the
	// team set-up is theirs. recruit_team_member's 0x4C09A0 passes 0 instead,
	// which the port does not split out [H: a recruit keeps its type ranking].
	putU32(up.Raw[:], entities.UnitOffTier, uint32(rankingID(ut.Def.Raw["ranking"])))
	return int(rec)
}

var _ gscript.UnitSpawner = (*unitsHost)(nil)
var _ gscript.UnitHost = (*unitsHost)(nil)

func (h *unitsHost) ItemTypeID(code string) int {
	if h.items == nil || code == "" {
		return 0
	}
	return h.items.IDByCode(code)
}

func (h *unitsHost) ItemTypeInfo(id int) gscript.ItemTypeInfo {
	if h.items == nil || id < 1 || id > len(h.items.Items) {
		return gscript.ItemTypeInfo{}
	}
	d := h.items.Items[id-1]
	return gscript.ItemTypeInfo{Class: itemClassID(d.ItemClass), Code: d.Code, Name: strings.TrimSpace(d.Raw["name"]),
		MessageName: strings.TrimSpace(d.Raw["messagename"]), MinLevel: d.MinLevel, MaxLevel: d.MaxLevel}
}

// FormatMessage is 0x5A6660 for the script SMS: the UI text formatter with
// integer arguments (%1d, %1j{..}, %1p{..}).
func (h *unitsHost) FormatMessage(tmpl string, args ...int) string {
	a := make([]any, len(args))
	for i, v := range args {
		a[i] = v
	}
	return ui.Format(tmpl, a...)
}

// itemClassID maps the item.res ItemClass to the type record's +0 class tag:
// the STD.SET ITEMCLASS index, compared case-insensitively (0x49EA90,
// 0x4A0160) [C i53 row 21]; an unknown name is 0.
func itemClassID(s string) int {
	return ui.ItemClassID(s)
}

func (h *unitsHost) NationID(name string) int {
	return nationSlots[strings.ToUpper(strings.TrimSpace(name))]
}

// Hostile is 0x4B6860: same nation never, nation 0 always, else the relation
// byte of nation a's sub-record for b.
func (h *unitsHost) Hostile(a, b int) bool {
	if a == b {
		return false
	}
	if a == 0 || b == 0 {
		return true
	}
	if na, ok := h.ents.Nations.Get(int32(a)); ok && b >= 1 && b <= 20 {
		return na.Raw[0x55+(b-1)*0xF4+1] != 0
	}
	return true
}

func (h *unitsHost) Team(u int, create bool) []byte {
	up, ok := h.ents.Units.Get(int32(u))
	if !ok {
		return nil
	}
	if up.Sub33 == nil {
		if !create {
			return nil
		}
		up.Sub33 = new([0x58]byte)
		putU32(up.Raw[:], entities.UnitOffSub33Ptr, 1)
	}
	return up.Sub33[:]
}

// RefreshNationLists / RemoveFromNationLists make the host a
// gscript.NationListHost (0x4B5E40 / 0x4B5CC0, entities/nation_lists.go).
func (h *unitsHost) RefreshNationLists(u int) { h.ents.RefreshNationLists(int32(u)) }

func (h *unitsHost) RemoveFromNationLists(u, nation int) {
	h.ents.RemoveFromNationLists(int32(u), int32(nation))
}

// dropFromNationLists is the list step of the unit destructor 0x461F10: the
// unit leaves both lists of its nation (0x4B5CC0).
func (h *unitsHost) dropFromNationLists(u int) {
	if up, ok := h.ents.Units.Get(int32(u)); ok {
		h.ents.RemoveFromNationLists(int32(u), int32(rdI16(up.Raw[:], entities.UnitOffNationID)))
	}
}

func (h *unitsHost) DropTeam(u int) {
	if up, ok := h.ents.Units.Get(int32(u)); ok {
		up.Sub33 = nil
		putU32(up.Raw[:], entities.UnitOffSub33Ptr, 0)
	}
}

func (h *unitsHost) DeleteUnit(u int) {
	h.dropFromNationLists(u)
	h.ents.Units.Delete(int32(u))
	if h.main == u {
		h.main = 0
	}
}

func (h *unitsHost) NewItem(typeID int) int {
	class := 0
	if h.items != nil && typeID >= 1 && typeID <= len(h.items.Items) {
		class = itemClassID(h.items.Items[typeID-1].ItemClass)
	}
	rec := h.ents.Items.Add(entities.Item{Class: uint16(class)})
	it, _ := h.ents.Items.Get(rec)
	putU16(it.Raw[:], 0, uint16(rec))
	putU16(it.Raw[:], 0x0A, uint16(typeID))
	return int(rec)
}

func (h *unitsHost) DeleteItem(i int) { h.ents.Items.Delete(int32(i)) }

// AddExperience adds to the XP counter and runs the level-up of 0x522C40
// (0x5229A0 also shares XP with the team and feeds the command points, neither
// is modelled). Level-ups add the LEVEL row's ATT/SKI points to the unit.
func (h *unitsHost) AddExperience(u, xp int) {
	if up, ok := h.ents.Units.Get(int32(u)); ok {
		up.XP += int32(xp)
		up.SyncToRaw()
		if h.OnXP != nil {
			h.OnXP(u, xp)
		}
		before := entities.UnitLevel(up)
		gained := h.levelTable().LevelUp(up)
		if gained > 0 {
			// 0x523240 runs with the OLD level of every step of the loop.
			if ut, ok := h.utypes.ByID(int(up.Raw[entities.UnitOffType]) | int(up.Raw[entities.UnitOffType+1])<<8); ok {
				if rows := h.upRows(ut.Code); rows != nil {
					st := unitSkills(up)
					for l := max(before, 1); l < max(before, 1)+gained; l++ {
						st.Unlock(l, rows) // the unit's own table (i46 3)
					}
					storeUnitSkills(up, st)
				}
			}
			if h.OnLevelUp != nil {
				h.OnLevelUp(u, gained)
			}
		}
	}
}

// SetLevel is 0x523190: a living unit below the level gains the XP that
// reaches it (0x5229A0(rec(level-1).exp - XP, no propagation)), so the
// level-up loop 0x522C40 runs with its point pools, refill and the skill
// unlock 0x523240 of every old level [C: dq 0x523190]. 0x4A95A0, the
// auto-upgrade the garrison spawner runs after it, is autoUpgrade
// (unit_autoupgrade.go). Without a level table the level field is written
// directly.
func (h *unitsHost) SetLevel(u, level int) bool {
	up, ok := h.ents.Units.Get(int32(u))
	if !ok || up.HP < 1 { // 0x42D0E0 on the record
		return false
	}
	if entities.UnitLevel(up) >= level {
		return false
	}
	if lt := h.levelTable(); lt != nil {
		r, ok := lt.Rec(level - 1)
		if !ok {
			return false
		}
		h.LevelUpQuiet = true // 0x5229A0(xp, 0, 1)
		h.AddExperience(u, r.Experience-int(up.XP))
		h.LevelUpQuiet = false
		return true
	}
	putU16(up.Raw[:], entities.UnitOffLevel, uint16(level))
	up.SyncFromRaw()
	return true
}

func (h *unitsHost) MainUnit() int {
	if m := h.State().Main[1]; m != 0 {
		return m
	}
	return h.main
}

func (h *unitsHost) CurrOrder(u int) int {
	if h.OrderOf != nil {
		return h.OrderOf(u)
	}
	return 0
}

// TrackID is 0x4EC320 on the stage track set (unit_tracks.go): the id of the
// track whose code matches name (stricmp), 0 when none.
func (h *unitsHost) TrackID(name string) int {
	if h.TrackIDOf == nil {
		return 0
	}
	return h.TrackIDOf(name)
}

func (h *unitsHost) CharMoveMode() int { return h.CharMove }

func (h *unitsHost) QuitRTSMode() {
	if h.OnQuitRTS != nil {
		h.OnQuitRTS()
	}
}

// SellListID is search_item_sell_list_by_code (0x4CE900): the 1-based index of
// the list in sellitem.res, 0 when there is none.
func (h *unitsHost) SellListID(code string) int {
	if h.sells == nil {
		return 0
	}
	for i, l := range h.sells.Lists {
		if strings.EqualFold(l.Code, code) {
			return i + 1
		}
	}
	return 0
}

// ParkUnit is 0x4C2540, the parking-slot claim of a place: slot (1-based) of
// place records unit at place +0x192+slot*4 and the unit's +4 (place recno) and
// +6 (slot) fields, which is_unit_parked (0x65D560) reads. In the original the
// place AI (0x4BDF90, via 0x45E620) makes the claim as units gather; that AI is
// not ported, so only the play/AI code or tests call this.
func (h *unitsHost) ParkUnit(place, slot, unit int) bool {
	pl, ok := h.ents.Places.Get(int32(place))
	u, uok := h.ents.Units.Get(int32(unit))
	if !ok || !uok || slot < 1 {
		return false
	}
	putU32(pl.Raw[:], 0x192+slot*4, uint32(unit))
	putU16(u.Raw[:], 0x04, uint16(place))
	putU16(u.Raw[:], 0x06, uint16(slot))
	u.SyncFromRaw()
	return true
}
