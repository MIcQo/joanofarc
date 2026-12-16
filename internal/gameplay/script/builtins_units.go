package script

import (
	"encoding/binary"
	"errors"
	"math"
	"strings"

	fscript "joanofarc/internal/format/script"
)

// Unit, team, place, item, facility, nation and miscellaneous built-ins (roadmap
// M8b part A). Each handler is a port of the case in the dispatcher 0x649920;
// the comment on every registration names the original handler address. The
// handlers work on the packed original records through UnitHost.Rec, with the
// original byte offsets, so the logic is shared by the engine (entities.*) and
// by the in-memory MemUnits used in tests.

// ErrUnimplemented makes the VM treat a call as an unimplemented built-in
// (logged once, zero of the table's result type). The unit built-ins return it
// when the host has no UnitHost.
var ErrUnimplemented = errors.New("built-in not implemented by this host")

// Table selects one of the original's record arrays (all read through 0x41B3F0:
// 1-based recno, nil when the slot is free or out of range).
type Table uint8

// The record arrays the unit built-ins reach.
const (
	TabUnit     Table = iota // unit_array, 0x432-byte records
	TabItem                  // item_array, 0xBE
	TabPlace                 // place_array, 0x1F6
	TabFacility              // facility_array, 0x75
	TabNation                // nation_array, 0x1545
)

// RecSize is the packed record size of a table.
var RecSize = [...]int{TabUnit: 0x432, TabItem: 0xBE, TabPlace: 0x1F6, TabFacility: 0x75, TabNation: 0x1545}

// UnitTypeInfo is the part of a unit type record (0x42D0A0, 0x203 bytes) the
// handlers read.
type UnitTypeInfo struct {
	Class int // +2: 0 citizen .. 8 siege, 9 cart
	Kind  int // +0x118
	Flags int // +0x11C hit-target mask (bit 0 tested by kill_team)
	// Ranking is +0x149 (KING 5 ... INFANTRY 0, see rankingID).
	Ranking int
	// Attach are the crew slots of a siege engine (+0x1AD count with the
	// +0x1B1 positions, +0x1B5 facings, +0x1B9 gender masks and +0x1BD weapon
	// item types); empty for every other unit.
	Attach []AttachPoint
}

// AttachPoint is one crew slot of a unit type.
type AttachPoint struct {
	Mask    int     // +0x1B9: 1 pusher "M", 2 operator "F"
	X, Y, Z float32 // +0x1B1, in the engine's local frame
	Dir     float32 // +0x1B5 facing in degrees, relative to the engine
	Weapon  int     // +0x1BD item type id of the weapon the crew member holds, 0 none
}

// ItemTypeInfo is the part of an item type record (0x425CE0, 0x2BF bytes) the
// handlers read.
type ItemTypeInfo struct {
	Class int    // +0: STD.SET ITEMCLASS index (1 GATE .. 20 PTERRAIN)
	Sub   int    // +2
	Code  string // +0x10 name
	Name  string // item.res Name (not in the type record's +0x18)
	// MessageName is +0x18, the item.res MessageName pointer (0x4A0160
	// l.1040-1045) [C i56 row 28]: the text the give SMS formats with the
	// quantity (%1j / %1p selectors, 0x5A6660).
	MessageName string
	MinLevel    int // +0x36
	MaxLevel    int // +0x3A
}

// MessageFormatter is the optional host side of 0x5A6660: tmpl formatted
// with the integer arguments (the UI text formatter).
type MessageFormatter interface {
	FormatMessage(tmpl string, args ...int) string
}

// ItemSearcher is the optional host side of search_for_item: 0x503680
// (unit, filter, range, flag) returning the item recno (0 none).
type ItemSearcher interface {
	SearchItem(u int, filter string, r, flag int) int
}

// UnitKiller is the optional host side of set_unit_dead (0x656410).
type UnitKiller interface {
	SetUnitDead(u int) bool // false: not handled, the built-in falls back to HP 0
}

// viewAngleK is the float32 constant 0x9CF884 (0x3C8EFA35) of 0x6547A0/0x6547E0.
const viewAngleK = float32(0.017453292)

// UnitHost is the world the unit built-ins act on. The engine implements it
// over entities.WorldEntities; MemUnits is a plain in-memory implementation.
// Hosts that do not implement it make these built-ins "unimplemented".
type UnitHost interface {
	Slots(t Table) int         // 0x417AD0: highest recno of the array
	Rec(t Table, n int) []byte // 0x41B3F0: record bytes or nil
	Touch(t Table, n int)      // called after a handler wrote into a record

	Side() *SideState // script-visible state with no record (globals, gate/wall objects, ...)

	UnitTypeID(code string) int // 0x5270B0: 1-based, 0 unknown (case-insensitive)
	UnitTypeInfo(id int) UnitTypeInfo
	ItemTypeID(code string) int // 0x4A36C0
	ItemTypeInfo(id int) ItemTypeInfo
	NationID(name string) int // 0x4B91A0+0x4B67E0: nation slot of a name, 0 unknown
	Hostile(a, b int) bool    // 0x4B6860 (nation slots)

	// Team returns the 0x58-byte team struct of a leader (+0x33 pointer):
	// {i16 leader; u8 count; i16 members[]}; with create it makes one (0x528660).
	Team(u int, create bool) []byte
	DropTeam(u int) // frees the struct (+0x33 = 0)

	DeleteUnit(u int)           // 0x51E1F0: frees the slot
	NewItem(typeID int) int     // 0x49EA90: creates an item entity, returns its recno
	DeleteItem(i int)           // 0x49F370
	AddExperience(u, xp int)    // 0x5229A0
	SetLevel(u, level int) bool // 0x523190
	MainUnit() int              // DAT_00A5B9E8 (the controlled hero)
	CurrOrder(u int) int        // order id of the current order (+0x2A1 object, +0x1D)
	TrackID(name string) int    // 0x4EC320 (.cm track id)
	CharMoveMode() int          // DAT_00A5B9F8
	QuitRTSMode()               // 0x42E040(DAT_00A5B9FC, 0)
	SellListID(code string) int // 0x4CE900
}

// SideState holds script-visible state that has no packed record in this
// port: the integer globals of the original (DAT_00A591A9, ...), gate/wall
// objects hanging off item records, territory fields, inventories and the
// like. Keys are documented where they are written.
type SideState struct {
	// Attach holds the crew arrays of every siege engine (unit +0x378/+0x37C).
	Attach map[int]*AttachSlots
	N      map[string]int
	S      map[string]string
	L      map[string][]string
}

// Get returns the integer under key (0 when unset).
func (s *SideState) Get(key string) int { return s.N[key] }

// Has reports whether the integer key is set.
func (s *SideState) Has(key string) bool { _, ok := s.N[key]; return ok }

// Set stores an integer.
func (s *SideState) Set(key string, v int) {
	if s.N == nil {
		s.N = map[string]int{}
	}
	s.N[key] = v
}

// Append adds to a string list.
func (s *SideState) Append(key, v string) {
	if s.L == nil {
		s.L = map[string][]string{}
	}
	s.L[key] = append(s.L[key], v)
}

// ---- record access ---------------------------------------------------------

type rec []byte

func (r rec) u8(o int) int   { return int(r[o]) }
func (r rec) i16(o int) int  { return int(int16(binary.LittleEndian.Uint16(r[o:]))) }
func (r rec) i32(o int) int  { return int(int32(binary.LittleEndian.Uint32(r[o:]))) }
func (r rec) u32(o int) uint { return uint(binary.LittleEndian.Uint32(r[o:])) }
func (r rec) f32(o int) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(r[o:]))
}
func (r rec) s8(o, v int)  { r[o] = byte(v) }
func (r rec) s16(o, v int) { binary.LittleEndian.PutUint16(r[o:], uint16(v)) }
func (r rec) s32(o, v int) { binary.LittleEndian.PutUint32(r[o:], uint32(v)) }
func (r rec) sf32(o int, v float32) {
	binary.LittleEndian.PutUint32(r[o:], math.Float32bits(v))
}

// cstr reads the NUL-terminated string at o (at most n bytes).
func (r rec) cstr(o, n int) string {
	b := r[o:]
	if len(b) > n {
		b = b[:n]
	}
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// eqCstr compares the NUL-terminated string at o (at most n bytes) against s
// case-insensitively without allocating for ASCII names.
func (r rec) eqCstr(o, n int, s string) bool {
	b := r[o:]
	if len(b) > n {
		b = b[:n]
	}
	end := len(b)
	for i, c := range b {
		if c == 0 {
			end = i
			break
		}
	}
	b = b[:end]
	if len(b) != len(s) {
		for _, c := range b {
			if c >= 0x80 {
				return strings.EqualFold(string(b), s)
			}
		}
		for i := 0; i < len(s); i++ {
			if s[i] >= 0x80 {
				return strings.EqualFold(string(b), s)
			}
		}
		return false
	}
	for i := 0; i < len(b); i++ {
		cb, cs := b[i], s[i]
		if cb == cs {
			continue
		}
		if cb >= 0x80 || cs >= 0x80 {
			return strings.EqualFold(string(b), s)
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if cs >= 'A' && cs <= 'Z' {
			cs += 'a' - 'A'
		}
		if cb != cs {
			return false
		}
	}
	return true
}

// Unit record offsets used here (S06 section 2 and the handler decompiles).
const (
	uNation     = 0x02  // i16
	uPlace      = 0x04  // i16 parking place (is_unit_parked)
	uSpawned    = 0x102 // i16 1 for every spawned unit, 0 for the main character (0x558A60, 0x655150, 0x658F70)
	uPos        = 0x0E  // f32 x,y,z
	uHeading    = 0x1E  // f32 (set_unit_degree 0x50ABD0)
	uCanProcess = 0x2E  // u8
	uControl    = 0x2F  // u8: set_team_control_flag stores (arg == 0)
	uHideCmd    = 0x30  // u8
	uTeam       = 0x31  // i16 team id
	uTeamPtr    = 0x33  // u32 pointer-as-flag: unit is a team leader
	uLeader     = 0x37  // i16 leader recno
	uJoinFlag   = 0x39  // i16 (set 1 when its team was dissolved)
	uType       = 0x3B  // i16
	uName       = 0x3D  // char[0x40]
	uTier       = 0x104
	uRetreat    = 0x114
	uStateFlag  = 0x120
	uLevel      = 0x124 // i16
	uXP         = 0x126
	uHP         = 0x135
	uHPMirror   = 0x139
	uBaseMaxHP  = 0x13D
	uArmorID    = 0x15F // i16
	uEquip      = 0x1C1 // u32 pointer-as-flag
	uDropItem   = 0x1C5 // i16
	uDropLevel  = 0x1C7
	uRiding     = 0x1E2 // i32
	uCartRider  = 0x1F5
	uCartCart   = 0x1F9
	uAction     = 0x215 // i16
	uTask       = 0x2A5 // i32
	uPrisoner   = 0x2E1 // u8
	uPrisoner2  = 0x2E2 // u8
	uInteractU  = 0x2E3 // i16
	uInteractI  = 0x2E5 // i16
	uInterStage = 0x2E7 // i16 set_interact_stage (0x655D80)
	uCanTalk    = 0x2E9 // i16 set_can_interact_flag (0x655E30)
	uBribe      = 0x2EB // i16 (2 = bribed)
	uRegion     = 0x335 // u32 (same value = same world region)
	uPrisonAtk  = 0x358 // u8
	uVision     = 0x3C1
	uTrackID    = 0x3C9
)

// Place record offsets (0x1F6 bytes).
const (
	pName    = 0x05 // char[0x40]
	pNation  = 0x26 // i32
	pBox     = 0x3A // f32 min xyz, max xyz
	pSpawn   = 0x1CA
	pCapture = 0x1CE
	pView    = 0x1D2 // f32 radians

	pActive = 0x1DE // u32 (unit grid; searches need it)
)

// Item record offsets (0xBE bytes).
const (
	iNation   = 0x08 // i16
	iType     = 0x0A // i16
	iName     = 0x0C // char[0x40]
	iCanInter = 0x7E
	iPos      = 0x56 // f32 x,y,z
)

const degToRad = 0.017453292 // 0x9CF884

// ---- helpers ---------------------------------------------------------------

func s16(v int) int { return int(int16(v)) }

func unitRec(h UnitHost, u int) rec {
	if b := h.Rec(TabUnit, u); len(b) >= RecSize[TabUnit] {
		return rec(b)
	}
	return nil
}

func tabRec(h UnitHost, t Table, n int) rec {
	if b := h.Rec(t, n); len(b) >= RecSize[t] {
		return rec(b)
	}
	return nil
}

func (r rec) dead() bool { return r.i32(uHP) < 1 && r.i32(uStateFlag) == 0 } // 0x42D0E0

func (r rec) isLeader() bool { return r.u32(uTeamPtr) != 0 } // 0x44A660

// maxHP is 0x523320 without the equipment bonus (no equipment model yet).
func (r rec) maxHP() int { return r.i32(uBaseMaxHP) }

// setHP is 0x4FE510: clamp to 0..max; a unit that reaches 0 with state-flag
// lives left spends one and returns at full HP.
func setHP(r rec, v int) {
	mx := r.maxHP()
	if v < 0 {
		v = 0
	}
	if v > mx {
		v = mx
	}
	r.s32(uHP, v)
	if v == 0 && r.i32(uStateFlag) != 0 {
		r.s32(uStateFlag, r.i32(uStateFlag)-1)
		r.s32(uHP, mx)
		r.s32(uHPMirror, mx)
	}
}

// teamMembers lists the member recnos of a leader's struct (count at +2,
// shorts from +3).
func teamMembers(t []byte) []int {
	if len(t) < 3 {
		return nil
	}
	n := int(int8(t[2]))
	var out []int
	for i := 0; i < n && 3+2*i+2 <= len(t); i++ {
		out = append(out, int(int16(binary.LittleEndian.Uint16(t[3+2*i:]))))
	}
	return out
}

func inBox(box rec, boxOff int, pos rec, posOff int) bool { // 0x60D5F0
	b := boxOf(box, boxOff)
	return b.has(pos, posOff)
}

// aabb is a decoded min/max box (min x,y,z then max x,y,z), so a walker that
// tests every unit against one place reads the box once.
type aabb [6]float32

func boxOf(box rec, boxOff int) aabb {
	var b aabb
	for i := range b {
		b[i] = box.f32(boxOff + 4*i)
	}
	return b
}

// has is the 0x60D5F0 test of the position at posOff of pos.
func (b *aabb) has(pos rec, posOff int) bool {
	for i := 0; i < 3; i++ {
		if p := pos.f32(posOff + 4*i); !(b[i] <= p && p <= b[3+i]) {
			return false
		}
	}
	return true
}

func nationOf(h UnitHost, n int) rec { return tabRec(h, TabNation, n) }

// NationListHost is the optional host side of the nation unit lists (nation
// +0x1531 team owners, +0x1539 free units): RefreshNationLists is 0x4B5E40 on
// the unit's own nation, RemoveFromNationLists 0x4B5CC0 on the given one.
type NationListHost interface {
	RefreshNationLists(u int)
	RemoveFromNationLists(u, nation int)
}

// refreshLists is the "nation valid -> 0x4B5E40(unit)" tail of the team
// routines (0x42FCB0, 0x42DD70, 0x438F80, 0x447600, 0x5089E0).
func refreshLists(h UnitHost, u int) {
	if l, ok := h.(NationListHost); ok {
		l.RefreshNationLists(u)
	}
}

// setNation is the list half of the nation setter 0x509250: nothing when the
// nation is unchanged; else the unit leaves both lists of the old nation
// (0x4B5CC0), +2 is written and the new nation's lists take it (0x4B5E40).
func setNation(h UnitHost, u int, r rec, n int) {
	old := r.i16(uNation)
	if old == n {
		return
	}
	l, ok := h.(NationListHost)
	if ok {
		l.RemoveFromNationLists(u, old)
	}
	r.s16(uNation, n)
	if ok {
		l.RefreshNationLists(u)
	}
}

// relSub is 0x4B42E0: the relation sub-record of nation a toward nation b.
func relSub(a rec, b int) int { return 0x55 + (b-1)*0xF4 }

// leaveTeam is 0x42FCB0 (unit leaves its leader's team).
func leaveTeam(h UnitHost, u int, r rec) {
	if r.i16(uLeader) == 0 {
		return
	}
	if t := h.Team(r.i16(uLeader), false); t != nil {
		removeMember(t, u, r, h)
	}
	r.s16(uLeader, 0)
	r.s16(uTeam, 0)
	refreshLists(h, u)
	r.s8(uControl, 0)
}

// removeMember is 0x5288F0.
func removeMember(t []byte, u int, r rec, h UnitHost) {
	n := int(int8(t[2]))
	for i := 0; i < n; i++ {
		if int(int16(binary.LittleEndian.Uint16(t[3+2*i:]))) == u {
			copy(t[3+2*i:], t[3+2*(i+1):3+2*n])
			t[3+2*(n-1)], t[3+2*(n-1)+1] = 0, 0
			t[2] = byte(n - 1)
			tier := r.i32(uTier)
			if o := 0x2B + tier*2; tier >= 0 && o+2 <= len(t) {
				binary.LittleEndian.PutUint16(t[o:], binary.LittleEndian.Uint16(t[o:])-1)
			}
			return
		}
	}
}

// addMember is 0x5287D0.
func addMember(t []byte, u int, r rec) {
	n := int(int8(t[2]))
	for i := 0; i < n; i++ {
		if int(int16(binary.LittleEndian.Uint16(t[3+2*i:]))) == u {
			return
		}
	}
	if 3+2*n+2 > len(t) {
		return
	}
	binary.LittleEndian.PutUint16(t[3+2*n:], uint16(u))
	t[2] = byte(n + 1)
	tier := r.i32(uTier)
	if o := 0x2B + tier*2; tier >= 0 && o+2 <= len(t) {
		binary.LittleEndian.PutUint16(t[o:], binary.LittleEndian.Uint16(t[o:])+1)
	}
}

// makeLeader is 0x447600.
func makeLeader(h UnitHost, u int, r rec) {
	t := h.Team(u, true)
	if t == nil {
		return
	}
	binary.LittleEndian.PutUint16(t[0:], uint16(u))
	t[0x37] = 1
	refreshLists(h, u)
	// Two copies of the unit's pose (+0x0E..+0x1A) at +0x38 and +0x48.
	copy(t[0x38:0x48], r[uPos:uPos+16])
	copy(t[0x48:0x58], r[uPos:uPos+16])
}

// dissolve is 0x42DD70: a leader's struct is freed and its members detached.
func dissolve(h UnitHost, u int, r rec) {
	if !r.isLeader() {
		return
	}
	for _, m := range reverse(teamMembers(h.Team(u, false))) {
		if mr := unitRec(h, m); mr != nil {
			leaveTeam(h, m, mr)
			mr.s16(uJoinFlag, 1)
		}
	}
	h.DropTeam(u)
	refreshLists(h, u)
}

// DissolveTeam is 0x42DD70 on u for the engine (the undying hold of the death
// routine 0x7C6240): a leader's team object is freed and every member leaves
// with its join flag +0x39 set. A unit without a team object is left alone.
func DissolveTeam(h UnitHost, u int) {
	if r := unitRec(h, u); r != nil && r.isLeader() {
		dissolve(h, u, r)
		h.Touch(TabUnit, u)
	}
}

func reverse(s []int) []int {
	out := make([]int, len(s))
	for i, v := range s {
		out[len(s)-1-i] = v
	}
	return out
}

// teamCap is 0x448080 (no equipment term).
func teamCap(r rec, t []byte) int {
	lead := int(r.i16(0x15B)) // 0x523920 without equipment: leadership
	c := (lead - 0x14) / 5
	if c < 0 {
		c = 0
	}
	c += 9
	if n := int(int8(t[2])); c < n {
		c = n
	}
	if c > 0x14 {
		c = 0x14
	}
	return c
}

// teamCapOf is teamCap with the engine's equipment term when it has one.
func teamCapOf(h UnitHost, leader int, r rec, t []byte) int {
	if g, ok := h.(GameHost); ok {
		if c, ok := g.TeamCapacity(leader, int(int8(t[2]))); ok {
			return c
		}
	}
	return teamCap(r, t)
}

// joinTeam is 0x438F80(member, leaderRecno).
func joinTeam(h UnitHost, u int, r rec, leader int) {
	if leader == 0 {
		leaveTeam(h, u, r)
		return
	}
	dissolve(h, u, r)
	lr := unitRec(h, leader)
	if lr == nil {
		return
	}
	t := h.Team(leader, false)
	if t == nil {
		return
	}
	if int(int8(t[2])) < 0x14 && (lr.i16(uNation) == 0 || r.i16(uNation) == 0 || r.i16(uNation) == lr.i16(uNation)) {
		r.s16(uLeader, leader)
		r.s16(uJoinFlag, 0)
		r.s16(uTeam, lr.i16(uTeam))
		addMember(t, u, r)
		refreshLists(h, u)
		// 0x523190(leader's level): raise the member to the leader's level.
		if lv := lr.i16(uLevel); lv > r.i16(uLevel) {
			h.SetLevel(u, lv)
		}
	}
}

// MakeTeam is 0x447600 on u: the unit gets (or keeps) its team object.
// load_unit's 0x4C91C0 runs it on every restored hero, whatever its ranking.
func MakeTeam(h UnitHost, u int) {
	if r := unitRec(h, u); r != nil {
		makeLeader(h, u, r)
		h.Touch(TabUnit, u)
	}
}

// JoinTeam is 0x438F80 for an explicit leader: u leaves any team of its own,
// joins leader's (when it has room and the nations agree) and is raised to the
// leader's level. Recruiting uses it so a new soldier joins the recruiting
// leader, not the first leader that carries the same team id.
func JoinTeam(h UnitHost, u, leader int) {
	if r := unitRec(h, u); r != nil {
		joinTeam(h, u, r, leader)
		h.Touch(TabUnit, u)
	}
}

// setRanking is 0x5089E0.
func setRanking(h UnitHost, u int, r rec, rank int) {
	if rank == r.i32(uTier) {
		return
	}
	if rank > 2 && r.i16(uLeader) != 0 {
		leaveTeam(h, u, r)
	}
	r.s32(uTier, rank)
	if rank > 2 && !r.isLeader() {
		makeLeader(h, u, r)
	}
	refreshLists(h, u)
}

// setUnitTeam is 0x657FD0: a non-leader joins the first leader that carries the
// team id (returns 1) or just takes the id (0); a leader keeps its struct and
// gathers every unit that already has the id.
func setUnitTeam(h UnitHost, u, t int) int {
	r := unitRec(h, u)
	if r == nil {
		return 0
	}
	defer h.Touch(TabUnit, u)
	if !r.isLeader() {
		for n := h.Slots(TabUnit); n >= 1; n-- {
			if v := unitRec(h, n); v != nil && v.i16(uTeam) == t && v.isLeader() {
				joinTeam(h, u, r, n)
				return 1
			}
		}
		r.s16(uTeam, t)
		return 0
	}
	makeLeader(h, u, r)
	r.s16(uTeam, t)
	for n := h.Slots(TabUnit); n >= 1; n-- {
		if v := unitRec(h, n); v != nil && n != u && v.i16(uTeam) == t {
			joinTeam(h, n, v, u)
		}
	}
	return 1
}

// SeedUnitTeam gives a freshly placed unit its ranking tier and team id the
// way set_unit_ranking followed by set_unit_team would (stage placements).
func SeedUnitTeam(h UnitHost, u, tier, team int) {
	if r := unitRec(h, u); r != nil {
		setRanking(h, u, r, tier)
		if team != 0 {
			setUnitTeam(h, u, team)
		}
		h.Touch(TabUnit, u)
	}
}

// SeedTeamUnit is one placed unit of a sector for SeedSectorTeams.
type SeedTeamUnit struct{ Recno, Tier, Group int }

// SeedSectorTeams is the team post-pass of 0x558890 (i18): per sector, a first
// pass turns every unit with rank >= 3 and a nonzero group into a team leader
// (0x447600), then a second pass over the same sector list gives every unit
// with rank < 3 and a nonzero group to the first leader of that sector and
// group (0x44A660 / 0x438F80). Groups repeated in another sector do not mix,
// and followers placed before their leader still join it. The caller has set
// the units' levels first, so a follower is raised to its leader's level.
func SeedSectorTeams(h UnitHost, sector []SeedTeamUnit) {
	for _, su := range sector {
		if r := unitRec(h, su.Recno); r != nil && su.Group != 0 {
			r.s16(uTeam, su.Group)
			if su.Tier >= 3 && !r.isLeader() {
				makeLeader(h, su.Recno, r)
			}
			h.Touch(TabUnit, su.Recno)
		}
	}
	for _, su := range sector {
		r := unitRec(h, su.Recno)
		if r == nil || su.Group == 0 || su.Tier >= 3 {
			continue
		}
		for _, lu := range sector {
			if lu.Group != su.Group || lu.Tier < 3 || lu.Recno == su.Recno {
				continue
			}
			if lr := unitRec(h, lu.Recno); lr != nil && lr.isLeader() {
				joinTeam(h, su.Recno, r, lu.Recno) // no break: 0x558890 joins every same-group leader [C: i61]
			}
		}
		h.Touch(TabUnit, su.Recno)
	}
}

// rankingID is 0x527130.
func rankingID(s string) int {
	switch strings.ToUpper(s) {
	case "KING":
		return 5
	case "GENERAL":
		return 4
	case "CAPTAIN":
		return 3
	case "ARCHER":
		return 1
	case "INFANTRY":
		return 0
	case "CAVALRY":
		return 2
	}
	return 0
}

// teamLeaderByID is 0x6581F0: nations from the last down, each nation's leader
// list (units of the nation that own a team struct, recno descending) and the
// first one whose team id matches.
//
// One descending unit pass that keeps the match of the highest live nation
// (the first, i.e. highest recno, within it) gives the same unit as the
// nested walk.
func teamLeaderByID(h UnitHost, tid int) int {
	nations := h.Slots(TabNation)
	best, bestN := 0, 0
	for u := h.Slots(TabUnit); u >= 1; u-- {
		r := unitRec(h, u)
		if r == nil || r.i16(uTeam) != tid || !r.isLeader() {
			continue
		}
		if n := r.i16(uNation); n > bestN && n <= nations && nationOf(h, n) != nil {
			best, bestN = u, n
		}
	}
	return best
}

func eqName(a, b string) bool { return strings.EqualFold(a, b) }

// teamOf lists the members of a leader (struct) or, without one, the units
// whose +0x31 equals the leader's team id (set_unit_team_vision_range style).
func unitsOfTeam(h UnitHost, tid int) []int {
	var out []int
	for u := h.Slots(TabUnit); u >= 1; u-- {
		if r := unitRec(h, u); r != nil && r.i16(uTeam) == tid {
			out = append(out, u)
		}
	}
	return out
}

// deleteUnit is 0x655420 (del_unit).
func deleteUnit(h UnitHost, u int) int {
	r := unitRec(h, u)
	if r == nil {
		return 0
	}
	if rd := r.i32(uRiding); rd > 0 && unitRec(h, rd) != nil {
		h.DeleteUnit(rd)
	}
	if r.i32(uTier) > 3 { // 0x655420: level +0x104 > 3 runs 0x50B390 before the free
		scriptUniqueDrop(h, u, r)
	}
	// Leaving a leader's team keeps the list consistent (the original frees
	// the unit through 0x51E1F0 which the team code observes).
	if r.i16(uLeader) != 0 {
		leaveTeam(h, u, r)
	}
	h.DeleteUnit(u)
	return 1
}

// UniqueDropper is the optional UnitHost extension of the script delete's
// unique drop: the i14 death drop 0x50AFE0 of the unit's unique item
// (+0x1C5), which itself skips game type 2.
type UniqueDropper interface {
	DropUnique(u int)
}

// ItemGiver is the optional UnitHost extension that stores a script-given item
// into the unit's real equipment (0x495F40), so the F1 card shows it. The
// side counter ("inv:<unit>:<type>") stays the script-visible quantity.
type ItemGiver interface {
	GiveItem(u, typeID, level, qty int, troop bool)
}

// scriptUniqueDrop is 0x50B390 (docs/ghidra/i41 G1): when no live item lying
// on the floor (+0xA2 != 0) has the unit's unique type +0x1C5, the death drop
// runs with +0x114 forced to 0 (restored after). The original also shows the
// model (0x42CF20(1), item +0x10A) of the matching items and of every floor
// item of class 0xF [S: visibility only]; that write is not ported.
func scriptUniqueDrop(h UnitHost, u int, r rec) {
	want := r.i16(uDropItem)
	for i := h.Slots(TabItem); i >= 1; i-- {
		if it := tabRec(h, TabItem, i); it != nil && it.u32(0xA2) != 0 && it.i16(iType) == want {
			return
		}
	}
	d, ok := h.(UniqueDropper)
	if !ok {
		return
	}
	saved := r.i32(uRetreat)
	r.s32(uRetreat, 0)
	h.Touch(TabUnit, u)
	d.DropUnique(u)
	if r = unitRec(h, u); r != nil {
		r.s32(uRetreat, saved)
		h.Touch(TabUnit, u)
	}
}

// ---- registration ----------------------------------------------------------

// registerUnits adds the unit/team/place/item/nation built-ins to r.
func registerUnits(r Registry) {
	ru := func(name string, f func(h UnitHost, c *Ctx, a Args) (Value, error)) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) {
			h, ok := c.Host.(UnitHost)
			if !ok {
				return Value{}, ErrUnimplemented
			}
			return f(h, c, a)
		})
	}
	unitsDefs(ru)
	teamDefs(ru)
	placeDefs(ru)
	itemDefs(ru)
	miscDefs(ru)
	// 0x65B0E0: cutsceneObj+4 == 0 || state == 7 (the same test as the WAIT
	// predicate 0x12F); it needs no unit table.
	r.reg("is_cut_scene_status_black_screen", func(c *Ctx, a Args) (Value, error) {
		return Bool(!c.Host.CutsceneBusy() || c.Host.CutState() == 7), nil
	})
}

type regFn = func(name string, f func(h UnitHost, c *Ctx, a Args) (Value, error))

// valid wraps the common "invalid unit returns bad" shape.
func withUnit(ru regFn, name string, bad int, f func(h UnitHost, r rec, u int, a Args) int) {
	ru(name, func(h UnitHost, c *Ctx, a Args) (Value, error) {
		u := a.Int(0)
		r := unitRec(h, u)
		if r == nil {
			return Int(bad), nil
		}
		v := f(h, r, u, a)
		h.Touch(TabUnit, u)
		return Int(v), nil
	})
}

func unitsDefs(ru regFn) {
	// 0x65B240 -> 0x51FDD0: recnos descending, name at +0x3D.
	ru("search_unit_by_name", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		name := a.Str(0)
		if name == "" {
			return Int(0), nil
		}
		for u := h.Slots(TabUnit); u >= 1; u-- {
			if r := unitRec(h, u); r != nil && r.eqCstr(uName, 0x40, name) {
				return Int(u), nil
			}
		}
		return Int(0), nil
	})
	// 0x65B160 -> 0x5270B0
	ru("unit_code_to_id", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(h.UnitTypeID(a.Str(0))), nil })
	// 0x65B190: preloads the type's resources, returns 1 (also for unknown codes).
	ru("add_unit_ref", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(1), nil })
	// 0x65C8D0: invalid -> 0.
	ru("is_unit_dead", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		if r := unitRec(h, a.Int(0)); r != nil && r.dead() {
			return Int(1), nil
		}
		return Int(0), nil
	})
	// 0x65C930 (recno, name): invalid or a different name -> 1, else dead.
	ru("is_unit_dead_by_name", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		r := unitRec(h, a.Int(0))
		if r == nil || !r.eqCstr(uName, 0x40, a.Str(1)) || r.dead() {
			return Int(1), nil
		}
		return Int(0), nil
	})
	// 0x655420
	ru("del_unit", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(deleteUnit(h, s16(a.Int(0)))), nil })
	// 0x656410: fade, collision and shadow off, then HP to 0 (a unit with
	// state-flag lives is revived by 0x4FE510) [C i59 Q2]. A host with the
	// combat sim (UnitKiller) does all of it; otherwise HP only.
	withUnit(ru, "set_unit_dead", 0, func(h UnitHost, r rec, u int, a Args) int {
		if k, ok := h.(UnitKiller); ok && k.SetUnitDead(u) {
			return 1
		}
		setHP(r, 0)
		return 1
	})

	// 0x653590: recno 0 = every unit; invalid -> 0; sets +0x2E.
	ru("set_unit_can_process_in_cut_scene", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		u, f := s16(a.Int(0)), a.Int(1)
		if u == 0 {
			for n := h.Slots(TabUnit); n >= 1; n-- {
				if r := unitRec(h, n); r != nil {
					r.s8(uCanProcess, f)
					h.Touch(TabUnit, n)
				}
			}
			return Int(1), nil
		}
		r := unitRec(h, u)
		if r == nil {
			return Int(0), nil
		}
		r.s8(uCanProcess, f)
		h.Touch(TabUnit, u)
		return Int(1), nil
	})
	// 0x653640: as above plus the leader's members; no validity test.
	ru("set_unit_team_can_process_in_cut_scene", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		u, f := s16(a.Int(0)), a.Int(1)
		if u == 0 {
			for n := h.Slots(TabUnit); n >= 1; n-- {
				if r := unitRec(h, n); r != nil {
					r.s8(uCanProcess, f)
					h.Touch(TabUnit, n)
				}
			}
			return Int(1), nil
		}
		if r := unitRec(h, u); r != nil {
			r.s8(uCanProcess, f)
			h.Touch(TabUnit, u)
			if r.isLeader() {
				for _, m := range reverse(teamMembers(h.Team(u, false))) {
					if mr := unitRec(h, m); mr != nil {
						mr.s8(uCanProcess, f)
						h.Touch(TabUnit, m)
					}
				}
			}
		}
		return Int(1), nil
	})

	withUnit(ru, "set_unit_name", 0, func(h UnitHost, r rec, u int, a Args) int { // 0x656350: strncpy(+0x3D, s, 0x40), returns 0
		if s := a.Str(1); s != "" {
			for i := 0; i < 0x40; i++ {
				r[uName+i] = 0
			}
			copy(r[uName:uName+0x40], s)
		}
		return 0
	})
	ru("get_unit_name", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6563B0
		if r := unitRec(h, a.Int(0)); r != nil {
			return Str(r.cstr(uName, 0x40)), nil
		}
		return Str(""), nil
	})
	withUnit(ru, "set_unit_ranking", 0, func(h UnitHost, r rec, u int, a Args) int { // 0x6556E0 returns the recno
		setRanking(h, u, r, rankingID(a.Str(1)))
		return u
	})
	ru("set_unit_nation", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x655750 returns the nation slot
		u := s16(a.Int(0))
		r := unitRec(h, u)
		if r == nil {
			return Int(0), nil
		}
		n := h.NationID(a.Str(1))
		if n == 0 {
			r.s16(uNation, 0) // unknown name: +2 = 0 written directly, no 0x509250
		} else {
			setNation(h, u, r, n)
		}
		h.Touch(TabUnit, u)
		return Int(n), nil
	})
	withUnit(ru, "set_unit_degree", 0, func(h UnitHost, r rec, u int, a Args) int { // 0x655620: +0x1E = float(arg)
		r.sf32(uHeading, float32(a.Int(1)))
		return 1
	})
	ru("get_unit_dist", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x653150: 3D length, __ftol
		r1, r2 := unitRec(h, s16(a.Int(0))), unitRec(h, s16(a.Int(1)))
		if r1 == nil || r2 == nil {
			return Int(0), nil
		}
		d := 0.0
		for i := 0; i < 3; i++ {
			x := float64(r1.f32(uPos+4*i) - r2.f32(uPos+4*i))
			d += x * x
		}
		return Int(int(math.Sqrt(d))), nil
	})
	ru("get_unit_hp_percentage", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65B500: hp*100/max
		r := unitRec(h, a.Int(0))
		if r == nil || r.maxHP() == 0 {
			return Int(0), nil
		}
		return Int(r.i32(uHP) * 100 / r.maxHP()), nil
	})
	ru("get_unit_level", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65C1A0: invalid -> -1
		if r := unitRec(h, a.Int(0)); r != nil {
			return Int(r.i16(uLevel)), nil
		}
		return Int(-1), nil
	})
	ru("set_unit_level", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65C250 (bool: unit valid)
		u := a.Int(0)
		r := unitRec(h, u)
		if r == nil {
			return Int(0), nil
		}
		h.SetLevel(u, a.Int(1))
		h.Touch(TabUnit, u)
		return Int(1), nil
	})
	ru("add_unit_experience", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65C9E0 -> 0x5229A0(xp, 0, 0)
		u := a.Int(0)
		if unitRec(h, u) == nil {
			return Int(0), nil
		}
		h.AddExperience(u, a.Int(1))
		h.Touch(TabUnit, u)
		return Int(1), nil
	})
	withUnit(ru, "set_unit_retreat", 1, func(h UnitHost, r rec, u int, a Args) int { // 0x656210 (returns 1 always)
		r.s32(uRetreat, a.Int(1))
		return 1
	})
	withUnit(ru, "get_unit_retreat", 0, func(h UnitHost, r rec, u int, a Args) int { return r.i32(uRetreat) }) // 0x656260
	withUnit(ru, "set_interact_unit_recno", 1, func(h UnitHost, r rec, u int, a Args) int {                    // 0x655C20
		r.s16(uInteractU, a.Int(1))
		return 1
	})
	withUnit(ru, "get_interact_unit_recno", 0, func(h UnitHost, r rec, u int, a Args) int { return r.i16(uInteractU) }) // 0x655BD0
	withUnit(ru, "set_interact_item_recno", 1, func(h UnitHost, r rec, u int, a Args) int {                             // 0x655CD0
		r.s16(uInteractI, a.Int(1))
		return 1
	})
	withUnit(ru, "get_interact_item_recno", 0, func(h UnitHost, r rec, u int, a Args) int { return r.i16(uInteractI) }) // 0x655C80
	withUnit(ru, "set_unit_vision_range", 0, func(h UnitHost, r rec, u int, a Args) int {                               // 0x65F980 (bool valid)
		r.s32(uVision, a.Int(1))
		return 1
	})
	withUnit(ru, "set_unit_hide_in_command_interface", 0, func(h UnitHost, r rec, u int, a Args) int { // 0x65FB50 (bool valid)
		r.s8(uHideCmd, a.Int(1))
		return 1
	})
	withUnit(ru, "set_prisoner_can_be_attacked_flag", 0, func(h UnitHost, r rec, u int, a Args) int { // 0x65FD10 (bool valid)
		r.s8(uPrisonAtk, a.Int(1))
		return 1
	})
	withUnit(ru, "get_unit_armor_id", 0, func(h UnitHost, r rec, u int, a Args) int { return r.i16(uArmorID) }) // 0x656300
	withUnit(ru, "set_unit_armor_id", 1, func(h UnitHost, r rec, u int, a Args) int {                           // 0x6562B0
		r.s16(uArmorID, a.Int(1))
		return 1
	})
	withUnit(ru, "set_unit_drop_item_level", 0, func(h UnitHost, r rec, u int, a Args) int { // 0x6532A0 (bool valid)
		r.s32(uDropLevel, a.Int(1))
		return 1
	})
	ru("set_unit_drop_item_id", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x653210
		u := s16(a.Int(0))
		r := unitRec(h, u)
		if r == nil {
			return Int(0), nil
		}
		id := s16(a.Int(1))
		r.s16(uDropItem, id)
		if id != 0 {
			r.s32(uDropLevel, h.ItemTypeInfo(id).MinLevel) // +0x1C7 = type+0x36
		}
		h.Touch(TabUnit, u)
		return Int(1), nil
	})
	withUnit(ru, "is_unit_bribed", 0, func(h UnitHost, r rec, u int, a Args) int { // 0x6561B0
		if r.i16(uBribe) == 2 {
			return 1
		}
		return 0
	})
	withUnit(ru, "get_unit_riding_recno", 0, func(h UnitHost, r rec, u int, a Args) int { return r.i32(uRiding) }) // 0x655990
	// 0x655930 -> 0x4FC220 (mounting animation not modelled): +0x1E2 = horse.
	withUnit(ru, "set_unit_ride_horse", 0, func(h UnitHost, r rec, u int, a Args) int {
		r.s32(uRiding, s16(a.Int(1)))
		return u
	})
	// 0x6559E0 -> 0x51A250: +0x1F5 = cart, cart +0x1F9 = rider (no re-attach checks).
	withUnit(ru, "set_unit_ride_cart", 0, func(h UnitHost, r rec, u int, a Args) int {
		cart := s16(a.Int(1))
		if cart == u {
			return u
		}
		r.s32(uCartRider, cart)
		if cr := unitRec(h, cart); cr != nil {
			cr.s32(uCartCart, u)
			h.Touch(TabUnit, cart)
		}
		return u
	})
	// 0x655A40
	withUnit(ru, "set_unit_ride_off_cart", 0, func(h UnitHost, r rec, u int, a Args) int {
		if c := r.i32(uCartRider); c != 0 {
			if cr := unitRec(h, c); cr != nil {
				cr.s32(uCartCart, 0)
				h.Touch(TabUnit, c)
			}
			r.s32(uCartRider, 0)
		}
		return 1
	})
	// 0x6520D0: own task, else the leader's (unless 0xC).
	withUnit(ru, "get_curr_task", 0, func(h UnitHost, r rec, u int, a Args) int {
		if t := r.i32(uTask); t != 0 {
			return t
		}
		var lead rec // 0x4216D0
		if r.isLeader() {
			lead = r
		} else if lr := unitRec(h, r.i16(uLeader)); lr != nil {
			lead = lr
		}
		if lead == nil || lead.i32(uTask) == 0xC {
			return 0
		}
		r.s32(uTrackID, lead.i32(uTrackID))
		return lead.i32(uTask)
	})
	withUnit(ru, "get_curr_order", 0, func(h UnitHost, r rec, u int, a Args) int { return h.CurrOrder(u) }) // 0x651260
	// 0x6512D0: the unit's action id is one of the hit/knock actions.
	withUnit(ru, "is_attacked", 0, func(h UnitHost, r rec, u int, a Args) int {
		switch r.i16(uAction) {
		case 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x40, 0x41, 0x42, 0x29, 0x2A:
			return 1
		}
		return 0
	})
	// 0x653300 -> 0x427B50: +0x3C9 = track id. The +0x339 / +0x5C gate is the
	// unit's stage object and its track set, present for every placed unit
	// (i53 row builtins_m8b.go:1018); the port has no +0x339 pointer, so a
	// valid unit passes and an absent track set resolves to id 0.
	withUnit(ru, "set_unit_track", 0, func(h UnitHost, r rec, u int, a Args) int {
		if name := a.Str(1); name != "" {
			r.s32(uTrackID, h.TrackID(name))
		}
		return 1
	})
	withUnit(ru, "unit_track_to_id", 0, func(h UnitHost, r rec, u int, a Args) int { // 0x653360
		if a.Str(1) == "" {
			return 0
		}
		return h.TrackID(a.Str(1)) // 0x4EC320: stricmp on the code
	})
	// 0x653400: 1 when any loaded stage (worlds 0x420240, their stage list
	// +0x7A with +0x43 set and a track set +0x5C) has a track of that code;
	// the port loads one stage, so it is the 0x4EC320 lookup.
	ru("is_unit_track_exist", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		name := a.Str(0)
		if name == "" {
			return Int(0), nil
		}
		if h.TrackID(name) != 0 {
			return Int(1), nil
		}
		return Int(0), nil
	})
	// 0x652DE0: needs the hit-point-bar object (+0x31D); stored as side state.
	withUnit(ru, "set_unit_hide_hit_point_bar_flag", 0, func(h UnitHost, r rec, u int, a Args) int {
		if r.u32(0x31D) == 0 {
			return 0
		}
		h.Side().Set("hpbarhide:"+itoa(u), a.Int(1)&0xFF)
		return 1
	})
	// 0x65C3A0 reads the arrow count of the equipment's ammo slot; side key "arrows:<u>".
	ru("get_unit_arrow_quantity", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		if unitRec(h, a.Int(0)) == nil {
			return Int(0), nil
		}
		return Int(h.Side().Get("arrows:" + itoa(a.Int(0)))), nil
	})
	// 0x656A60-like bounding volume toggles (0x65D0D0): the render bounds object
	// (+0x2F5) does not exist here, so only validity is observable.
	withUnit(ru, "enable_unit_bounding_volume", 0, func(h UnitHost, r rec, u int, a Args) int { return 1 })
	ru("enable_unit_team_bounding_volume", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65D350
		if unitRec(h, a.Int(0)) == nil {
			return Int(0), nil
		}
		return Int(1), nil
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func teamDefs(ru regFn) {
	ru("set_unit_team", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x657FD0
		return Int(setUnitTeam(h, s16(a.Int(0)), s16(a.Int(1)))), nil
	})
	ru("get_unit_team_leader_by_team_id", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6581F0
		return Int(teamLeaderByID(h, s16(a.Int(0)))), nil
	})
	ru("get_team_size", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65D8A0: first leader of the team with a struct
		tid := a.Int(0)
		for n := h.Slots(TabNation); n >= 1; n-- {
			if nationOf(h, n) == nil {
				continue
			}
			for u := h.Slots(TabUnit); u >= 1; u-- {
				if r := unitRec(h, u); r != nil && r.i16(uNation) == n && r.isLeader() && r.i16(uTeam) == tid {
					if t := h.Team(u, false); t != nil {
						return Int(int(int8(t[2]))), nil
					}
				}
			}
		}
		return Int(0), nil
	})
	withUnit(ru, "get_unit_team_size", 0, func(h UnitHost, r rec, u int, a Args) int { // 0x658160
		if r.i16(uLeader) == 0 && !r.isLeader() { // 0x4B62B0
			return 0
		}
		lead := u // 0x4216D0
		if !r.isLeader() {
			lead = r.i16(uLeader)
			if unitRec(h, lead) == nil {
				return 0
			}
		}
		if t := h.Team(lead, false); t != nil {
			return int(int8(t[2]))
		}
		return 0
	})
	ru("set_team_nation", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6582F0
		l := teamLeaderByID(h, a.Int(0))
		r := unitRec(h, l)
		if r == nil {
			return Int(0), nil
		}
		n := h.NationID(a.Str(1))
		if n < 1 {
			return Int(0), nil
		}
		r.s16(uNation, n) // 0x6582F0 writes +2 directly, the nation lists are not touched
		h.Touch(TabUnit, l)
		for _, m := range teamMembers(h.Team(l, false)) {
			if mr := unitRec(h, m); mr != nil {
				mr.s16(uNation, n)
				h.Touch(TabUnit, m)
			}
		}
		return Int(1), nil
	})
	ru("del_unit_team", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x659080
		tid := a.Int(0) & 0xFFFF
		l := teamLeaderByID(h, tid)
		if unitRec(h, l) != nil {
			for _, m := range reverse(teamMembers(h.Team(l, false))) {
				if unitRec(h, m) != nil {
					deleteUnit(h, m)
				}
			}
			deleteUnit(h, l)
			return Int(1), nil
		}
		for _, u := range unitsOfTeam(h, tid) {
			deleteUnit(h, u)
		}
		return Int(1), nil
	})
	ru("del_unit_team_member", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x659210: non-leaders of the team id
		tid := a.Int(0)
		for _, u := range unitsOfTeam(h, tid) {
			if r := unitRec(h, u); r != nil && !r.isLeader() {
				deleteUnit(h, u)
			}
		}
		return Int(1), nil
	})
	ru("kill_team", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x658AD0
		kill := func(u int) {
			r := unitRec(h, u)
			if r != nil && !r.dead() && h.UnitTypeInfo(r.i16(uType)).Flags&1 != 0 {
				r.s32(uStateFlag, 0)
				setHP(r, 0)
				h.Touch(TabUnit, u)
			}
		}
		tid := a.Int(0) & 0xFFFF
		if l := teamLeaderByID(h, tid); unitRec(h, l) != nil {
			for _, m := range reverse(teamMembers(h.Team(l, false))) {
				if unitRec(h, m) != nil {
					kill(m)
				}
			}
			kill(l)
			return Int(1), nil
		}
		for _, u := range unitsOfTeam(h, tid) {
			kill(u)
		}
		return Int(1), nil
	})
	ru("set_team_prisoner", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65DC20 (team, flag, arg)
		for _, u := range unitsOfTeam(h, a.Int(0)) {
			if r := unitRec(h, u); r != nil && r.u8(uPrisoner) == 0 {
				r.s8(uPrisoner, a.Int(1)) // 0x519800 (+ animation/state changes not modelled)
				r.s8(uPrisoner2, a.Int(2))
				h.Touch(TabUnit, u)
			}
		}
		return Int(1), nil
	})
	ru("free_team_prisoner", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65DCF0 -> 0x5199B0
		for _, u := range unitsOfTeam(h, a.Int(0)) {
			if r := unitRec(h, u); r != nil && r.u8(uPrisoner) != 0 {
				r.s8(uPrisoner, 0)
				r.s8(uPrisoner2, 0)
				h.Touch(TabUnit, u)
			}
		}
		return Int(1), nil
	})
	ru("set_team_control_flag", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x658E10: +0x2F = (arg == 0)
		v := 0
		if a.Int(1) == 0 {
			v = 1
		}
		for _, u := range unitsOfTeam(h, a.Int(0)) {
			unitRec(h, u).s8(uControl, v)
			h.Touch(TabUnit, u)
		}
		return Int(1), nil
	})
	ru("disable_team_drop_item", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x658D90
		for _, u := range unitsOfTeam(h, a.Int(0)) {
			unitRec(h, u).s16(uDropItem, 0)
			h.Touch(TabUnit, u)
		}
		return Int(1), nil
	})
	ru("contain_team_member", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x656A60
		for _, u := range unitsOfTeam(h, a.Int(0)) {
			if unitRec(h, u).i16(uBribe) != 2 {
				return Int(1), nil
			}
		}
		return Int(0), nil
	})
	ru("set_units_can_bribe_flag", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x655F80: ascending, skips bribed
		ty, v := s16(a.Int(0)), a.Int(1)
		for u := 1; u <= h.Slots(TabUnit); u++ {
			if r := unitRec(h, u); r != nil && r.i16(uType) == ty && r.i16(uBribe) != 2 {
				r.s16(uBribe, v)
				h.Touch(TabUnit, u)
			}
		}
		return Int(1), nil
	})
	ru("set_unit_team_vision_range", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65F9E0
		u, v := a.Int(0), a.Int(1)
		r := unitRec(h, u)
		if r == nil {
			return Int(0), nil
		}
		r.s32(uVision, v)
		if !r.isLeader() {
			for _, n := range unitsOfTeam(h, r.i16(uTeam)) {
				unitRec(h, n).s32(uVision, v)
				h.Touch(TabUnit, n)
			}
		} else {
			for _, m := range teamMembers(h.Team(u, false)) {
				if mr := unitRec(h, m); mr != nil {
					mr.s32(uVision, v)
					h.Touch(TabUnit, m)
				}
			}
		}
		h.Touch(TabUnit, u)
		return Int(1), nil
	})
	ru("share_team_member", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65EF40 (to, from, count)
		to, from, n := a.Int(0), a.Int(1), a.Int(2)
		tr, fr := unitRec(h, to), unitRec(h, from)
		if tr == nil || fr == nil {
			return Int(0), nil
		}
		dst, src := h.Team(to, false), h.Team(from, false)
		if dst == nil || src == nil {
			return Int(0), nil
		}
		// The index keeps advancing while leaveTeam shifts the source list
		// (original quirk: every other member moves).
		for i := 0; i < int(int8(src[2])) && n != 0 && int(int8(dst[2])) < teamCapOf(h, to, tr, dst); i++ {
			m := int(int16(binary.LittleEndian.Uint16(src[3+2*i:])))
			if mr := unitRec(h, m); mr != nil {
				leaveTeam(h, m, mr)
				joinTeam(h, m, mr, int(int16(binary.LittleEndian.Uint16(dst[0:]))))
				h.Touch(TabUnit, m)
				n--
			}
		}
		return Int(1), nil
	})
	ru("is_enemy_exist_for_unit_team", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x651830 (unit, range)
		u, rng := s16(a.Int(0)), a.Int(1)
		r := unitRec(h, u)
		if r == nil {
			return Int(0), nil
		}
		hit := func(n int) bool { return c.Host.SearchForUnit(n, "E", rng) != 0 }
		if r.i16(uLeader) == 0 && !r.isLeader() {
			return Bool(hit(u)), nil
		}
		lead := u
		if !r.isLeader() {
			lead = r.i16(uLeader)
		}
		if unitRec(h, lead) != nil && hit(lead) {
			return Int(1), nil
		}
		for _, m := range teamMembers(h.Team(lead, false)) {
			if unitRec(h, m) != nil && hit(m) {
				return Int(1), nil
			}
		}
		return Int(0), nil
	})
}

// worldCount is 0x65CB80 / 0x65CD00: the units of the caller's region.
func worldCount(h UnitHost, u int, friend bool) int {
	r := unitRec(h, u)
	if r == nil || r.u32(uRegion) == 0 {
		return 0
	}
	n := 0
	for k := h.Slots(TabUnit); k >= 1; k-- {
		o := unitRec(h, k)
		if o == nil || o.dead() || o.u32(uRegion) != r.u32(uRegion) {
			continue
		}
		ti := h.UnitTypeInfo(o.i16(uType))
		if ti.Kind != 0 && ti.Kind != 1 || ti.Class == 0 {
			continue
		}
		if friend {
			if o.u8(uControl) == 0 && ti.Class != 8 && ti.Class != 9 && r.i16(uNation) == o.i16(uNation) {
				n++
			}
		} else if h.Hostile(r.i16(uNation), o.i16(uNation)) {
			n++
		}
	}
	return n
}

func placeDefs(ru regFn) {
	ru("search_place_by_name", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x653EB0 -> 0x4C54A0 (ascending)
		name := a.Str(0)
		if name == "" {
			return Int(0), nil
		}
		for n := 1; n <= h.Slots(TabPlace); n++ {
			if p := tabRec(h, TabPlace, n); p != nil && p.eqCstr(pName, 0x40, name) {
				return Int(n), nil
			}
		}
		return Int(0), nil
	})
	ru("get_place_captured", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x654280 -> +0x1CE
		if p := tabRec(h, TabPlace, a.Int(0)); p != nil {
			return Int(p.i32(pCapture)), nil
		}
		return Int(0), nil
	})
	ru("get_spawn_unit_count_in_place", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6541A0 -> +0x1CA
		if p := tabRec(h, TabPlace, s16(a.Int(0))); p != nil {
			return Int(p.i32(pSpawn)), nil
		}
		return Int(0), nil
	})
	ru("set_place_unit_view_angle", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6547E0
		if p := tabRec(h, TabPlace, a.Int(0)); p != nil {
			p.sf32(pView, float32(float64(a.Int(1))*float64(viewAngleK)))
			h.Touch(TabPlace, a.Int(0))
		}
		return Int(1), nil
	})
	ru("is_unit_inside_place", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x653F30 (place, unit)
		p, u := tabRec(h, TabPlace, a.Int(0)), unitRec(h, a.Int(1))
		if p == nil || u == nil {
			return Int(0), nil
		}
		return Bool(inBox(p, pBox, u, uPos)), nil
	})
	ru("search_for_unit_in_place", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x653EF0 -> 0x49C240 (place, filter)
		p := tabRec(h, TabPlace, s16(a.Int(0)))
		f := a.Str(1)
		if p == nil || p.u32(pActive) == 0 || f == "" {
			return Int(0), nil
		}
		box := boxOf(p, pBox)
		filter := f[0]
		if filter == 'P' {
			u := h.MainUnit()
			if u < 1 || u > h.Slots(TabUnit) {
				return Int(0), nil
			}
			r := unitRec(h, u)
			if r == nil || r.dead() || !box.has(r, uPos) {
				return Int(0), nil
			}
			return Int(u), nil
		}
		if filter != 'E' && filter != 'F' {
			return Int(0), nil
		}
		pn := p.i32(pNation)
		if filter == 'F' && nationOf(h, pn) == nil {
			return Int(0), nil
		}
		// The original walks a spatial grid; the visit order is ascending recno here.
		slots := h.Slots(TabUnit)
		for u := 1; u <= slots; u++ {
			r := unitRec(h, u)
			if r == nil || r.dead() || !box.has(r, uPos) {
				continue
			}
			if h.UnitTypeInfo(r.i16(uType)).Flags&0x2443 == 0 {
				continue
			}
			un := r.i16(uNation)
			if filter == 'E' {
				if h.Hostile(pn, un) {
					return Int(u), nil
				}
			} else if nationOf(h, un) != nil && (pn == un || !h.Hostile(pn, un)) {
				return Int(u), nil
			}
		}
		return Int(0), nil
	})
	// Counting walkers (0x49C470 / 0x49E500 / 0x4A8C20 / 0x4B79A0 / 0x4C2B50).
	count := func(h UnitHost, p rec, fightable bool, match func(r rec) bool, first bool) int {
		n := 0
		if p.u32(pActive) == 0 {
			return 0
		}
		box := boxOf(p, pBox)
		for u := 1; u <= h.Slots(TabUnit); u++ {
			r := unitRec(h, u)
			if r == nil || r.dead() || !box.has(r, uPos) {
				continue
			}
			if fightable {
				ti := h.UnitTypeInfo(r.i16(uType))
				if ti.Class == 0 || ti.Class == 8 || ti.Class == 9 || ti.Kind == 7 || ti.Kind == 2 || ti.Kind == 3 {
					continue
				}
			}
			if match(r) {
				n++
				if first {
					return n
				}
			}
		}
		return n
	}
	enemyOf := func(h UnitHost, u rec) func(r rec) bool {
		return func(r rec) bool { return r.i16(uNation) != 0 && h.Hostile(u.i16(uNation), r.i16(uNation)) }
	}
	enemyDefs := []struct {
		name      string
		fightable bool
		first     bool
	}{
		{"number_of_enemy_in_place", false, false},          // 0x653FE0 -> 0x49C470
		{"number_of_fightable_enemy_in_place", true, false}, // 0x654020 -> 0x49E500
		{"fightable_enemy_exist_in_place", true, true},      // 0x6540A0 -> 0x4A8C20
	}
	for _, d := range enemyDefs {
		d := d
		ru(d.name, func(h UnitHost, c *Ctx, a Args) (Value, error) { // (place, unit)
			p, u := tabRec(h, TabPlace, s16(a.Int(0))), unitRec(h, s16(a.Int(1)))
			if p == nil || u == nil {
				return Int(0), nil
			}
			n := count(h, p, d.fightable, enemyOf(h, u), d.first)
			if d.first && n == 0 {
				// 0x4A8C20 then walks the place's facilities like 0x4A65D0.
				n = garrisonResult(h, s16(a.Int(0)), p, hostilePlace(h, u))
			}
			return Int(n), nil
		})
	}
	byNation := func(name string, general bool) {
		ru(name, func(h UnitHost, c *Ctx, a Args) (Value, error) { // (place, nation name)
			p := tabRec(h, TabPlace, s16(a.Int(0)))
			if p == nil || a.Str(1) == "" {
				return Int(0), nil
			}
			n := h.NationID(a.Str(1))
			v := count(h, p, true, func(r rec) bool { return r.i16(uNation) == n && (!general || r.i32(uTier) >= 4) }, false)
			if !general {
				// 0x4B79A0 adds the place's garrisons when the place belongs to
				// the nation. 0x4C2B50 calls 0x4C48B0 and compares the place
				// nation, but both arms return the unit count (dis
				// 0x4C2D48-0x4C2D66): no garrison term.
				v += garrisonCount(h, s16(a.Int(0)), p, n)
			}
			return Int(v), nil
		})
	}
	byNation("people_by_nation_exist_in_place", false) // 0x654120 -> 0x4B79A0
	byNation("general_by_nation_exist_in_place", true) // 0x654160 -> 0x4C2B50 (tier >= 4; the unit count only, whoever owns the place)

	// 0x6542B0 / 0x654560: ownership of class-8 units and gate/wall items inside a place.
	retake := func(h UnitHost, p rec, to int) {
		for u := h.Slots(TabUnit); u >= 1; u-- {
			r := unitRec(h, u)
			if r != nil && r.i16(uNation) != to && !r.dead() && h.UnitTypeInfo(r.i16(uType)).Class == 8 && inBox(p, pBox, r, uPos) {
				setNation(h, u, r, to)
				h.Touch(TabUnit, u)
			}
		}
		for i := h.Slots(TabItem); i >= 1; i-- {
			it := tabRec(h, TabItem, i)
			if it == nil {
				continue
			}
			if cl := h.ItemTypeInfo(it.i16(iType)).Class; (cl == 4 || cl == 1) && inBox(p, pBox, it, iPos) {
				it.s16(iNation, to)
				h.Touch(TabItem, i)
			}
		}
	}
	ru("set_place_captured", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		pn, flag := a.Int(0), a.Int(1)
		p := tabRec(h, TabPlace, pn)
		if p == nil {
			return Int(1), nil
		}
		p.s32(pCapture, flag) // 0x4C46F0
		fr, en := h.NationID("FRENCH"), h.NationID("ENGLISH")
		to := en
		switch p.i32(pNation) {
		case fr:
			if flag == 0 {
				to = fr
			}
		case en:
			if flag != 0 {
				to = fr
			}
		default:
			return Int(1), nil
		}
		retake(h, p, to)
		h.Touch(TabPlace, pn)
		return Int(1), nil
	})
	ru("set_place_nation_by_code", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x654560
		p := tabRec(h, TabPlace, a.Int(0))
		if n := h.NationID(a.Str(1)); p != nil && n != 0 {
			retake(h, p, n)
		}
		return Int(1), nil
	})
	ru("change_all_item_in_place", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x654240 -> 0x4C4440 (place, oldType, newType)
		p := tabRec(h, TabPlace, s16(a.Int(0)))
		if p == nil {
			return Int(1), nil
		}
		from, to := a.Int(1), a.Int(2)
		for i := h.Slots(TabItem); i >= 1; i-- {
			it := tabRec(h, TabItem, i)
			if it == nil || it.i16(iType) != from || !inBox(p, pBox, it, iPos) {
				continue
			}
			pos := [3]float32{it.f32(iPos), it.f32(iPos + 4), it.f32(iPos + 8)}
			h.DeleteItem(i)
			if n := h.NewItem(to); n != 0 {
				if ni := tabRec(h, TabItem, n); ni != nil {
					for k := range pos {
						ni.sf32(iPos+4*k, pos[k])
					}
					ni.s16(iNation, p.i32(pNation))
					h.Touch(TabItem, n)
				}
			}
		}
		return Int(1), nil
	})
	// 0x65F850: the territory is found by name (0x4E4B20: descending recno,
	// stricmp on the record name +4), then territory +0x38 = nation (-1 for
	// "Neutral") and +0x46 = 0. Territories have no record here; side keys
	// "terr:<recno>:nation" and "terr:<recno>:flag46". An unknown name makes
	// 0x420FF0 return 0 and the original writes through a null record; the
	// port writes nothing.
	ru("set_territory_nation", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		n := h.NationID(a.Str(1))
		if n == 0 && eqName(a.Str(1), "Neutral") {
			n = -1
		}
		recno := 0
		if th, ok := h.(TerritoryHost); ok {
			recno = th.TerritoryRecno(a.Str(0))
		}
		if recno < 1 {
			return Int(1), nil
		}
		id := itoa(recno)
		h.Side().Set("terr:"+id+":nation", n)
		h.Side().Set("terr:"+id+":flag46", 0)
		return Int(1), nil
	})
}

// TerritoryHost resolves a territory name to its recno (0x4E4B20), 0 if none.
type TerritoryHost interface {
	TerritoryRecno(name string) int
}

// relation flags (0x499770, 0x4B44E0): nation a's view of nation b.
func setRelation(h UnitHost, a, b, status, clock int, reverseCall bool) {
	na := nationOf(h, a)
	if na == nil || b < 1 || b > 20 || a == b {
		return
	}
	s := relSub(na, b)
	if !reverseCall && na.u8(s+3) == 1 && status == 0 && na.i32(s+4)+5 > clock {
		return
	}
	na.s8(s+3, status)
	na.s32(s+4, clock)
	if status*0x14 < na.i16(s+0x12) {
		na.s16(s+0x12, status*0x14)
	}
	switch status {
	case 4, 3, 1:
		na.s8(s+1, 0)
	case 0:
		na.s8(s+1, 1)
	}
	if !reverseCall {
		if status == 0 {
			na.s8(s+2, 0)
			if nb := nationOf(h, b); nb != nil {
				nb.s8(relSub(nb, a)+2, 0)
			}
		}
		setRelation(h, b, a, status, clock, true)
	}
	h.Touch(TabNation, a)
}

func itemDefs(ru regFn) {
	// Gate/wall objects hang off the item record (vtable +0x4C / +0x58); their
	// fields live in side state "gate:<item>:<key>" / "wall:<item>:<key>". The
	// gate getters need an item whose type class is 1, the setters do not check.
	gateFn := func(name, kind, key string, bad int, set, needGate bool) {
		ru(name, func(h UnitHost, c *Ctx, a Args) (Value, error) {
			i := a.Int(0)
			if s := structOf(c.Host, h)(i); s != nil { // a live structure holds the fields itself
				return structGate(s, kind, key, bad, set, a.Int(1)), nil
			}
			it := tabRec(h, TabItem, i)
			if it == nil || (needGate && h.ItemTypeInfo(it.i16(iType)).Class != 1) {
				return Int(bad), nil
			}
			k := kind + ":" + itoa(i) + ":" + key
			if set {
				h.Side().Set(k, a.Int(1))
				return Int(0), nil
			}
			return Int(h.Side().Get(k)), nil
		})
	}
	gateFn("get_gate_state", "gate", "state", -1, false, true)       // 0x6524A0 (+0xD1)
	gateFn("get_gate_hp", "gate", "hp", 0, false, true)              // 0x650B90 (+0xC2)
	gateFn("get_gate_max_hp", "gate", "maxhp", 0, false, true)       // 0x650C10 (+0xC6)
	gateFn("set_gate_hp", "gate", "hp", 0, true, false)              // 0x650C90, returns 0
	gateFn("set_gate_max_hp", "gate", "maxhp", 0, true, false)       // 0x650CF0, returns 0
	gateFn("get_gate_attacked", "gate", "attacked", -1, false, true) // 0x652660 (+0xD0), -1 without a gate object
	gateFn("get_wall_hp", "wall", "hp", 0, false, false)             // 0x650D50 (+0xC6)
	gateFn("get_wall_max_hp", "wall", "maxhp", 0, false, false)      // 0x650E10 (+0xCA)

	ru("search_item_by_name", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65B570 -> 0x49F420 (descending, +0xC)
		if a.Str(0) == "" {
			return Int(0), nil
		}
		for i := h.Slots(TabItem); i >= 1; i-- {
			if it := tabRec(h, TabItem, i); it != nil && it.eqCstr(iName, 0x40, a.Str(0)) {
				return Int(i), nil
			}
		}
		// Stage structures are not in the Go item table: search them after it
		// [H: one array in the original, so the order between the two is a guess].
		for _, x := range []any{c.Host, h} {
			if sh, ok := x.(StructureHost); ok {
				if s := sh.StructureByName(a.Str(0)); s != nil {
					return Int(s.ID), nil
				}
			}
		}
		return Int(0), nil
	})
	ru("search_item_by_code", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65B5B0 -> 0x49F4B0
		if a.Str(0) == "" {
			return Int(0), nil
		}
		for i := h.Slots(TabItem); i >= 1; i-- {
			if it := tabRec(h, TabItem, i); it != nil && eqName(h.ItemTypeInfo(it.i16(iType)).Code, a.Str(0)) {
				return Int(i), nil
			}
		}
		return Int(0), nil
	})
	ru("item_code_to_id", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(h.ItemTypeID(a.Str(0))), nil }) // 0x651A30
	ru("search_item_sell_list_by_code", func(h UnitHost, c *Ctx, a Args) (Value, error) {                              // 0x65B5F0 -> 0x4CE900
		if a.Str(0) == "" {
			return Int(0), nil
		}
		return Int(h.SellListID(a.Str(0))), nil
	})
	ru("add_item_ref", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(1), nil }) // 0x651A60
	// 0x651AD0: creates the item entity, sets its nation (+8); returns the recno.
	ru("add_item", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		t := h.ItemTypeID(a.Str(0))
		if t == 0 {
			return Int(0), nil
		}
		n := h.NewItem(t)
		if it := tabRec(h, TabItem, n); it != nil {
			it.s16(iNation, h.NationID(a.Str(1)))
			h.Touch(TabItem, n)
		}
		return Int(n), nil
	})
	// 0x651C90 (code, name, x, y, z, dir, content): a box with a name, a pose and
	// one content item type (+level) kept in side state "box:<i>:item/level".
	ru("add_item_box", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		t := h.ItemTypeID(a.Str(0))
		if t == 0 {
			return Int(0), nil
		}
		n := h.NewItem(t)
		it := tabRec(h, TabItem, n)
		if it == nil {
			return Int(0), nil
		}
		for i := 0; i < 0x40; i++ {
			it[iName+i] = 0
		}
		copy(it[iName:iName+0x40], a.Str(1))
		it.sf32(iPos, float32(a.Float(2)))
		it.sf32(iPos+4, float32(a.Float(3)))
		it.sf32(iPos+8, float32(a.Float(4)))
		it.sf32(0x62, float32(float64(a.Int(5))*degToRad)) // heading 0x499FD0 (+0x62, as set_item_dir; +0x1E is inside the name)
		if h.ItemTypeInfo(t).Class == 10 {
			if ct := h.ItemTypeID(a.Str(6)); ct != 0 {
				h.Side().Set("box:"+itoa(n)+":item", ct)
				h.Side().Set("box:"+itoa(n)+":level", h.ItemTypeInfo(ct).MinLevel)
			}
		}
		h.Touch(TabItem, n)
		return Int(n), nil
	})
	ru("del_item", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x651E70
		if i := s16(a.Int(0)); tabRec(h, TabItem, i) != nil {
			h.DeleteItem(i)
		}
		return Int(1), nil
	})
	ru("del_item_by_name", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x651EA0: while found, delete
		name := a.Str(0)
		for guard := h.Slots(TabItem) + 1; name != "" && guard > 0; guard-- {
			var found int
			for i := h.Slots(TabItem); i >= 1; i-- {
				if it := tabRec(h, TabItem, i); it != nil && it.eqCstr(iName, 0x40, name) {
					found = i
					break
				}
			}
			if found == 0 {
				break
			}
			h.DeleteItem(found)
		}
		return Int(1), nil
	})
	ru("set_item_pos", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x651F00: returns the recno
		i := s16(a.Int(0))
		it := tabRec(h, TabItem, i)
		if it == nil {
			return Int(0), nil
		}
		for k := 0; k < 3; k++ {
			it.sf32(iPos+4*k, float32(a.Float(1+k)))
		}
		h.Touch(TabItem, i)
		return Int(i), nil
	})
	ru("set_item_nation", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x652010: +8 = nation slot, returns it
		i := s16(a.Int(0))
		it := tabRec(h, TabItem, i)
		st := structOf(c.Host, h)(i)
		if it == nil && (st == nil || st.Removed) {
			return Int(0), nil
		}
		n := h.NationID(a.Str(1))
		if it != nil {
			it.s16(iNation, n)
			h.Touch(TabItem, i)
		}
		if st != nil && !st.Removed {
			st.Nation = n
		}
		return Int(n), nil
	})
	ru("is_item_deleted_by_name", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65B630 (recno, name)
		if it := tabRec(h, TabItem, a.Int(0)); it != nil && it.eqCstr(iName, 0x40, a.Str(1)) {
			return Int(0), nil
		}
		if st := structOf(c.Host, h)(a.Int(0)); st != nil && !st.Removed && eqName(st.Name, a.Str(1)) {
			return Int(0), nil
		}
		return Int(1), nil
	})
	ru("set_item_can_interact_flag", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65E930
		it := tabRec(h, TabItem, a.Int(0))
		st := structOf(c.Host, h)(a.Int(0))
		if it == nil && (st == nil || st.Removed) {
			return Int(0), nil
		}
		v := 0
		if a.Int(1) != 0 {
			v = 0x200
		}
		if it != nil {
			it.s32(iCanInter, v)
			h.Touch(TabItem, a.Int(0))
		}
		// item +0x7E is the field the interact search 0x4D6320, the gate
		// handler 0x48CAF0 and the switch relay 0x479270 read: the live
		// structure of the item follows the record.
		if st != nil && !st.Removed {
			st.Trigger = uint32(v)
		}
		return Int(1), nil
	})

	// Inventories: the equipment containers are not modelled; counts live in
	// side state "inv:<unit>:<type>". Units without equipment (+0x1C1 == 0)
	// have no inventory, as in the original.
	give := func(name string, troop bool) {
		ru(name, func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65C5F0 / 0x65C770 (code, level, qty, unit)
			u := a.Int(3)
			r := unitRec(h, u)
			if r == nil {
				return Int(0), nil
			}
			t := h.ItemTypeID(a.Str(0))
			if t == 0 || r.u32(uEquip) == 0 {
				return Int(0), nil
			}
			info := h.ItemTypeInfo(t)
			lv, qty := a.Int(1), s16(a.Int(2))
			if info.Class != 7 && (lv < info.MinLevel || lv > info.MaxLevel) {
				return Int(0), nil
			}
			k := "inv:" + itoa(u) + ":" + itoa(t)
			h.Side().Set(k, h.Side().Get(k)+qty)
			if g, ok := h.(ItemGiver); ok && qty > 0 {
				g.GiveItem(u, t, lv, qty, troop)
			}
			// SMS 4 "You have been given %1s!" (0x65C770 l.25-33): the
			// argument is the type's MessageName (+0x18) formatted with the
			// quantity by 0x5A6660(+0x18, qty, 0, 0) [C i56 rows 27-28], e.g.
			// "%1j{a|%1d} arrow%1p{|s}". [PORT] a type without MessageName (a
			// null +0x18 in the original) shows its Name, else its code.
			if w := c.Host.World(); w != nil && qty > 0 && u == h.MainUnit() { // only the controlled hero (DAT_00A5B9E8) is told
				name := info.MessageName
				if f, ok := h.(MessageFormatter); ok && name != "" {
					name = f.FormatMessage(name, qty)
				}
				if name == "" {
					name = info.Name
				}
				if name == "" {
					name = a.Str(0)
				}
				w.Notices = append(w.Notices, SMSNotice{Row: 4, Arg: name})
			}
			return Int(1), nil
		})
	}
	give("give_item_to_unit", false)
	give("give_item_to_unit_troop", true)
	ru("get_item_quantity_in_unit_inventory", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65CAC0 (type, unit)
		r := unitRec(h, a.Int(1))
		if r == nil || r.u32(uEquip) == 0 {
			return Int(0), nil
		}
		return Int(h.Side().Get("inv:" + itoa(a.Int(1)) + ":" + itoa(a.Int(0)))), nil
	})
	ru("remove_item_from_unit_inventory", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65CB20 (type, unit[, qty])
		r := unitRec(h, a.Int(1))
		if r == nil || r.u32(uEquip) == 0 {
			return Int(0), nil
		}
		// The two-argument form pushes 0 as the quantity [C: dis 0x64E4FE
		// push 0; 0x65CB20 takes 3 arguments; i52]; 0x458430 deletes every
		// matching entry when the quantity is < 1. 0x5101C0 -> 0x498970
		// returns 1 whenever the unit has its equipment block.
		qty := 0
		if len(a) >= 3 {
			qty = a.Int(2)
		}
		k := "inv:" + itoa(a.Int(1)) + ":" + itoa(a.Int(0))
		have := h.Side().Get(k)
		if qty < 1 || qty > have {
			qty = have
		}
		h.Side().Set(k, have-qty)
		return Int(1), nil
	})
	ru("set_unit_curr_item", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x658EA0 (unit, itemType, bone, slot)
		u := s16(a.Int(0))
		if unitRec(h, u) == nil {
			return Int(0), nil
		}
		it, slot := s16(a.Int(1)), a.Int(3)&0xFF
		if it != 0 {
			ok := false // 0x423220: bone name table (10 entries)
			for _, b := range []string{"bip01_head", "bip01 r hand", "bip01 l hand", "bip01 r forearm", "bip01 l forearm", "bip01 spine", "bip01 pelvis", "bip01 r thigh", "bip01 l thigh", "bip01 neck"} {
				if eqName(b, a.Str(2)) {
					ok = true
				}
			}
			if !ok {
				return Int(0), nil
			}
		}
		h.Side().Set("curritem:"+itoa(u)+":"+itoa(slot), it)
		return Int(1), nil
	})
}

func miscDefs(ru regFn) {
	// Facility sub-objects (+0x18 / +0x20 vtable getters): side state per facility.
	ru("facility_barrack_add_leader", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6548F0 (fac, type, leaderId, flag, name, short)
		h.Side().Append("barrack:"+itoa(s16(a.Int(0))), itoa(s16(a.Int(1)))+","+itoa(s16(a.Int(2)))+","+itoa(a.Int(3))+","+a.Str(4)+","+a.Str(5))
		if g, ok := h.(GarrisonHost); ok { // 0x467DD0: type +0x7B, group +0x7F, level +0x7D (i31 4.2)
			g.GarrisonLeader(s16(a.Int(0)), s16(a.Int(1)), s16(a.Int(2)), s16(a.Int(3)), a.Str(4), a.Str(5))
		}
		return Int(1), nil
	})
	// 0x654D70 (fac, order, prio, -, p1, p2, p3, p4, time-out): +0x101 order
	// id, +0x105 prio byte, +0x106..+0x112 p1..p4 from args 5..8, +0x11E the
	// time-out from arg 9; arg 4 is pushed but not stored (dis 0x64ADBC).
	ru("facility_barrack_add_leader_order", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		k := "barrack_order:" + itoa(s16(a.Int(0)))
		id, prio := fscript.OrderID(a.Str(1)), int(int8(a.Int(2)))
		p := [4]int{a.Int(4), a.Int(5), a.Int(6), a.Int(7)}
		h.Side().Set(k, id)
		h.Side().Set(k+":flag", prio&0xFF)
		if g, ok := h.(GarrisonHost); ok {
			g.GarrisonOrder(s16(a.Int(0)), id, prio, p, a.Int(8))
		}
		return Int(1), nil
	})
	ru("set_facility_follow_unit_recno", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x654AE0: facility +0x13C
		h.Side().Set("facility_follow:"+itoa(a.Int(0)), a.Int(1))
		if g, ok := h.(GarrisonHost); ok {
			g.GarrisonFollow(a.Int(0), a.Int(1))
		}
		return Int(1), nil
	})
	ru("get_unit_facility_distance", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6549C0 (unit, facility); 0xFFFF when invalid
		f, u := tabRec(h, TabFacility, a.Int(1)), unitRec(h, a.Int(0))
		if f == nil || u == nil {
			return Int(0xFFFF), nil
		}
		d := 0.0
		for i := 0; i < 3; i++ {
			x := float64(u.f32(uPos+4*i) - f.f32(0x29+4*i))
			d += x * x
		}
		return Int(int(math.Sqrt(d))), nil
	})
	ru("is_unit_inside_facility", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x653D60: the unit inside the facility's place box
		fp := tabRec(h, TabPlace, h.Side().Get("facplace:"+itoa(a.Int(0))))
		if fp == nil || tabRec(h, TabFacility, a.Int(0)) == nil {
			return Int(0), nil
		}
		for u := h.Slots(TabUnit); u >= 1; u-- {
			if r := unitRec(h, u); r != nil && inBox(fp, pBox, r, uPos) {
				return Int(u), nil
			}
		}
		return Int(0), nil
	})
	ru("shop_set_sell_item_list", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x654E30 (bool facility valid)
		f := s16(a.Int(0))
		if tabRec(h, TabFacility, f) == nil {
			return Int(0), nil
		}
		h.Side().Set("selllist:"+itoa(f), a.Int(1))
		return Int(1), nil
	})
	ru("set_can_regen_sell_item", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x654EA0 (bool facility valid)
		f := s16(a.Int(0))
		if tabRec(h, TabFacility, f) == nil {
			return Int(0), nil
		}
		h.Side().Set("regensell:"+itoa(f), a.Int(1))
		return Int(1), nil
	})
	ru("minimap_set_way_point_follow_unit", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x653A50 -> 0x7180F0
		h.Side().Set("waypoint:unit", a.Int(1))
		h.Side().Set("waypoint:slot", s16(a.Int(0)))
		h.Side().Set("waypoint:flag", a.Int(2)&0xFF)
		return Int(1), nil
	})

	// Nations. 0x653DF0: friendship of nation 1 toward nation 2 at +0x5D+(n2-1)*0xF4.
	ru("set_nation_friendship", func(h UnitHost, c *Ctx, a Args) (Value, error) {
		n1, n2 := h.NationID(a.Str(0)), h.NationID(a.Str(1))
		na := nationOf(h, n1)
		if n1 == 0 || n2 == 0 || na == nil || n2 > 20 {
			return Int(0), nil
		}
		na.s32(0x5D+(n2-1)*0xF4, a.Int(2))
		h.Touch(TabNation, n1)
		return Int(1), nil
	})
	ru("set_relation_status", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x655010 (a, b, status)
		n1, n2 := h.NationID(a.Str(0)), h.NationID(a.Str(1))
		if n1 == 0 || n2 == 0 {
			return Int(0), nil
		}
		setRelation(h, n1, n2, a.Int(2)&0xFF, int(c.Host.Clock()/60000), false)
		return Int(1), nil
	})
	ru("set_nation_military_strength", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6550D0 -> 0x4B5580 (empty body)
		if n := h.NationID(a.Str(0)); n == 0 {
			return Int(0), nil
		}
		return Int(1), nil
	})
	ru("number_of_enemy_in_world", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(worldCount(h, a.Int(0), false)), nil }) // 0x65CB80
	ru("number_of_friend_in_world", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(worldCount(h, a.Int(0), true)), nil }) // 0x65CD00

	// Globals.
	ru("set_end_condition_experience_award", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65A840: DAT_00A592B0[(n-1)*0x1A] = v
		h.Side().Set("endxp:"+itoa(a.Int(0)), a.Int(1))
		if n := a.Int(0); n >= 1 && n <= MaxEndConditions {
			c.Host.World().EndCond[n-1].ExpAward = a.Int(1)
		}
		return Int(a.Int(1)), nil
	})
	ru("get_enemy_bribed_cost", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(h.Side().Get("bribed_cost")), nil })        // DAT_00A591AD
	ru("get_enemy_bribed_count", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(h.Side().Get("bribed_count")), nil })      // DAT_00A591A9
	ru("get_bribed_enemy_kill_count", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(h.Side().Get("bribed_kills")), nil }) // DAT_00A591B1
	ru("get_unit_gold", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(c.Host.World().Gold), nil })                        // DAT_00A596C4 = B+0x734, the field add_gold changes
	ru("set_critical_attack_enabled", func(h UnitHost, c *Ctx, a Args) (Value, error) {                                                  // 0x65EE30: DAT_00A4F858 (byte)
		h.Side().Set("critical_attack", a.Int(0)&0xFF)
		return Int(1), nil
	})
	ru("set_stop_unit_process_flag", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65C500: DAT_00A596AB (byte)
		h.Side().Set("stop_unit_process", a.Int(0)&0xFF)
		return Int(1), nil
	})
	ru("get_charmove_mode", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Int(h.CharMoveMode()), nil }) // 0x65ED50
	ru("is_rts_mode", func(h UnitHost, c *Ctx, a Args) (Value, error) { return Bool(h.CharMoveMode() == 4), nil }) // 0x65ED70
	ru("quit_rts_mode", func(h UnitHost, c *Ctx, a Args) (Value, error) {                                          // 0x65A320
		h.QuitRTSMode()
		return Int(1), nil
	})
}
