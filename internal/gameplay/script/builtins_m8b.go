package script

import (
	"encoding/binary"
	"math"
	"strings"

	"joanofarc/internal/gameplay/structure"
)

// M8b part C: the 115 built-ins that were left without a handler after parts A
// (builtins_units.go) and B (builtins_world.go). Every registration names the
// original wrapper address (dispatcher 0x649920 case = table id) and keeps the
// original's argument order, result type and side effects. Systems the port
// has no model of (animation tables, physics/model matrices, inventories,
// time-of-day, the minimap UI) are recorded as script-visible state or are
// documented stubs that still return the original's result type; the comment on
// each says which. Evidence: docs/ghidra decompiles of the wrappers, queried
// with dq.py; confidence tags follow the repository convention.

// MiscState is the script-visible state of the part C built-ins that has no
// packed record in the port: the original's globals (DAT_00A47Bxx calendar,
// DAT_00A5919x counters, the challenge block at 0xA5922F) and UI requests.
type MiscState struct {
	// Challenge is the memory block 0xA5922F..0xA59297 of the original:
	// flags (bytes, 5 per stat) at +0 and restart durations (int32, 5 per stat)
	// at +0x11 overlap exactly as in the original; the challenge duration int
	// is at +0x65 (0xA59294).
	Challenge [0x69]byte

	Generals     [31]int // 0x4CDD40/0x4CDC40 scenario general list (shorts at +0x235)
	GeneralCount int     // i16 at +0x275

	StepRequest    int // DAT_00A58FAF (change_scenario_step)
	RideMode       int // 0x51C4B0: byte at +0xC4 of the unit manager
	SnowLevel      int // 0x652A10: short at +0x20 of the weather object
	WeatherStart   [3]int
	WeatherStarted [3]bool
	FCitizenKilled int // DAT_00A59199
	HouseBurnt     int // DAT_00A591A5
	InventoryOpen  bool
	RealStart      int64 // DAT_00A5916D: battle clock at scenario start

	CanRecruit     map[int]int // set_can_recruit_flag: facility recno -> byte at +0x97
	AttentionVoice map[int]int // set_attention_call_message_voice: message id -> voice id
	ItemOwner      map[int]int // set_item_path_item_owner: item -> owner
	SwitchRequests []int       // switch_controllable_unit arguments, in order
}

// bitsAsFloat reproduces the original quirk of the float-typed built-ins whose
// dispatcher case stores an integer: the script engine later reads the stored
// bits as a float, so the script sees a denormal (about 0.0). Used only by
// get_game_minute (case 0xD4, ftol).
func bitsAsFloat(i int) Value {
	return Float(float64(math.Float32frombits(uint32(i))))
}

// genderMask is the M/F argument of the attach built-ins: 'M' = 1, 'F' = 2 and
// anything else matches no slot (is_all_attached 0x656BB0 starts from 0).
func genderMask(s string) int {
	switch {
	case strings.HasPrefix(s, "M"):
		return 1
	case strings.HasPrefix(s, "F"):
		return 2
	}
	return 0
}

// ---- attach model ----------------------------------------------------------

// Unit record offsets of the crew/attach state (S06 section 2, h3 section 6).
const (
	uTaskUnit   = 0x2AA // i32 first task parameter (attach: the engine recno)
	uTaskState  = 0x2BA // i32 current task state (get/set_curr_task_state)
	uTarget     = 0x2D7 // i16 current target recno
	uTrainMode  = 0x10C // i32 training mode flag
	uTrainSaved = 0x110 // i32 saved state flag while training
	uMaxEnergy  = 0x149
	uEnergy     = 0x145
	uWeaponGet  = 0x374 // i32 getting-weapon flag
	uAttCache   = 0x380 // i32 cached slot index, -1 none
	uAttEngine  = 0x384 // i32 engine recno this unit is attached to
	uAttIndex   = 0x388 // i32 slot index on that engine
	uAttCan     = 0x38C // i16 engine has crew slots
	uTower      = 0x3B4 // i32 siege-tower mount state
	uCanRided   = 0x3C0 // u8
	uActive     = 0x2ED // u8 unit is active (processed)
	uMedals     = 0x1AE // i16
	uKillsA     = 0x1B0 // i16
	uKillsB     = 0x1B2 // i16
	uMode       = 0x167 // i32 AI mode (0 ...; 1 attack; >1 idle-ish)
	uAnimSpec   = 0x21D // i16 special animation / crew pose
	uHandA      = 0x1BD // i16 item recno in hand slot A
	uHandB      = 0x1BF // i16 item recno in hand slot B (shield or bow)
	uFormOffset = 0x412 // f32 x,y,z formation offset from the leader
	uAction16   = 0x215 // i16 action id (same field as uAction)
)

// AttachSlots are the two per-engine arrays of the original (unit +0x378
// occupants and +0x37C reservations), one entry per crew slot of the type.
type AttachSlots struct {
	Occ []int
	Res []int
}

func attachSlots(h UnitHost, u int, n int) *AttachSlots {
	s := h.Side()
	if s.Attach == nil {
		s.Attach = map[int]*AttachSlots{}
	}
	a := s.Attach[u]
	if a == nil {
		a = &AttachSlots{}
		s.Attach[u] = a
	}
	for len(a.Occ) < n {
		a.Occ = append(a.Occ, 0)
		a.Res = append(a.Res, 0)
	}
	return a
}

// typeOf returns the unit type info of a unit record.
func typeOf(h UnitHost, r rec) UnitTypeInfo { return h.UnitTypeInfo(r.i16(uType)) }

// slotWorld is the crew slot position transformed by the engine's pose: the
// matrix of 0x60BC50 is the Z rotation [c s; -s c] by the heading in radians
// (0x767085) followed by a translation to the engine position (0xE..0x16).
// The branch through the model's bone matrix (+0x2F5 != 0, 0x60EF80) needs the
// skinned model and is not modelled.
func slotWorld(c *Ctx, e int, er rec, p AttachPoint) (x, y, z float64) {
	th := c.Host.UnitDir(e)
	sn, cs := math.Sincos(float64(float32(th)))
	px, py := float64(p.X), float64(p.Y)
	x = float64(float32(px*cs-py*sn)) + float64(er.f32(uPos))
	y = float64(float32(px*sn+py*cs)) + float64(er.f32(uPos+4))
	z = float64(p.Z) + float64(er.f32(uPos+8))
	return
}

func (a *AttachSlots) clear(i int) {
	if i >= 0 && i < len(a.Occ) {
		a.Occ[i], a.Res[i] = 0, 0
	}
}

// attachableAction is 0x508AB0 (unit +0x215 in {1..6, 8, 0x43, 0x59, 0x5A}).
func attachableAction(r rec) bool {
	switch r.i16(uAction16) {
	case 1, 2, 3, 4, 5, 6, 8, 0x43, 0x59, 0x5A:
		return true
	}
	return false
}

// crewPose is the switch on the engine's Special kind (type +0x118) that picks
// the attached unit's pose word (+0x21D) in 0x657670/0x65F160. Kinds: 4 cannon,
// 5 fauconneau, 6 crossbow, 8 siege tower, 9 bombard, 10 trebuchet (pose by
// slot), 11 battering ram (pose by gender and side).
func crewPose(kind, slot, mask int, py float32) (int, bool) {
	switch kind {
	case 4:
		return 5, true
	case 5:
		return 6, true
	case 6:
		return 8, true
	case 8:
		return 9, true
	case 9:
		return 7, true
	case 10:
		switch slot {
		case 0:
			return 10, true
		case 1:
			return 11, true
		case 2:
			return 12, true
		}
	case 11:
		if mask == 1 {
			return 13, true
		} else if mask == 2 {
			if py < 0 {
				return 15, true
			}
			return 14, true
		}
	}
	return 0, false
}

// occupy writes the shared success path of attach_unit and move_and_attach_unit.
func occupy(h UnitHost, c *Ctx, u int, ur rec, e int, er rec, ti UnitTypeInfo, i, mask int) {
	at := attachSlots(h, e, len(ti.Attach))
	at.Occ[i], at.Res[i] = u, 0
	ur.s32(uAttEngine, e)
	ur.s32(uAttIndex, i)
	// 0x50ABD0: heading of the crew member = engine heading + slot facing.
	c.Host.SetUnitDir(u, c.Host.UnitDir(e)/degToRad+float64(ti.Attach[i].Dir))
	// 0x50A480(item or 0, 2, 0, 0) (dis 0x6579F6): hand slot A (+0x1BD) takes
	// a new item (0x49EA90) of the slot's weapon type, or nothing; a valid
	// item it held is deleted (0x49F370).
	if old := ur.i16(uHandA); old != 0 && tabRec(h, TabItem, old) != nil {
		h.DeleteItem(old)
	}
	held := 0
	if w := ti.Attach[i].Weapon; w != 0 {
		held = h.NewItem(w)
	}
	ur.s16(uHandA, held)
	if p, ok := crewPose(ti.Kind, i, mask, ti.Attach[i].Y); ok {
		ur.s16(uAnimSpec, p)
	}
	h.Touch(TabUnit, u)
	h.Touch(TabUnit, e)
}

// releaseCrew detaches the unit stored in slot i of engine e (0x657CC0 body).
func releaseCrew(h UnitHost, c *Ctx, e int, at *AttachSlots, i int) {
	u := at.Occ[i]
	if ur := unitRec(h, u); ur != nil {
		ur.s32(uAttEngine, 0)
		ur.s32(uAttIndex, 0)
		ur.s32(uAttCache, -1)
		ur.s16(uAnimSpec, 0)
		h.Touch(TabUnit, u)
	}
	at.clear(i)
}

// setHand is 0x50A480(item, bone, slot, 0) on unit record r: slot 0 is hand
// slot A (+0x1BD), any other value slot B (+0x1BF); a different valid item
// the slot held is deleted (0x49F370, no out pointer).
func setHand(h UnitHost, r rec, slot, item int) {
	off := uHandA
	if slot != 0 {
		off = uHandB
	}
	if old := r.i16(off); old != item && old != 0 && tabRec(h, TabItem, old) != nil {
		h.DeleteItem(old)
	}
	r.s16(off, item)
}

// RedrawWeapons is the hand fill of 0x65B9B0 (get_default_weapon, also run
// by 0x657CC0, 0x535020 and the bribe 0x4E8500) for unit u, by the
// weapon-set kind of its equipment (+0x1C1 word 0): kind 0 touches nothing;
// kind 1 fills slot A from the weapon slot 0x4974F0(0) and slot B from
// 0x4974F0(1); kind 2 and above fill only slot B, from the bow slot
// 0x497560 (the record's hand words only). A slot whose item is valid (0x425D50 == 0) keeps it (0x50A480
// with the same item); an invalid or empty slot gets a new item (0x49EA90)
// of the equipment slot's type when that slot holds one, else stays as it
// is. fresh is the inline form of the kill handler 0x7C6240 (dis
// 0x7C67BC..0x7C6952), which always makes the items. It returns false for
// an invalid unit.
func RedrawWeapons(h UnitHost, ws WeaponSetHost, u int, fresh bool) bool {
	r := unitRec(h, u)
	if r == nil {
		return false
	}
	kind, a, b, bow := ws.UnitWeaponSet(u)
	draw := func(slot, off, typ int) {
		if cur := r.i16(off); !fresh && cur != 0 && tabRec(h, TabItem, cur) != nil {
			return
		}
		if typ >= 1 {
			setHand(h, r, slot, h.NewItem(typ))
		}
	}
	switch {
	case kind == 0:
	case kind < 2:
		draw(0, uHandA, a)
		draw(1, uHandB, b)
	default:
		draw(1, uHandB, bow)
	}
	// No Touch: the hand slots are record-only (no struct field to refresh),
	// and a Touch (SyncFromRaw) would drop struct edits the engine has not
	// written to the record yet when the engine runs the fill itself.
	return true
}

// placeGarrisons is the facility list of place p (0x4C48B0) reduced to its
// class-1 garrison blocks; nil when the host has none.
func placeGarrisons(h UnitHost, p int) []PlaceGarrison {
	if g, ok := h.(PlaceGarrisonHost); ok {
		return g.PlaceGarrisons(p)
	}
	return nil
}

// placeNation is the first word of the nation record of place pr (+0x26,
// 0x47B600), ok false when the record does not exist. [PORT] the original
// dereferences the missing record (null); the port skips the facility walk.
func placeNation(h UnitHost, pr rec) (int, bool) {
	nr := nationOf(h, pr.i32(pNation))
	if nr == nil {
		return 0, false
	}
	return nr.i16(0), true
}

// hostilePlace is the place-nation test of 0x4A65D0 / 0x4A8C20: non-zero and
// hostile (0x4B6860) to the nation of unit record ur.
func hostilePlace(h UnitHost, ur rec) func(pn int) bool {
	return func(pn int) bool { return pn != 0 && h.Hostile(pn, ur.i16(uNation)) }
}

// garrisonResult is the facility half of 0x4A65D0 / 0x4A8C20 / 0x4AB020
// (dis 0x4A675D-0x4A6830) for place p, run when match accepts the place
// nation: over the class-1 facilities in list order a leader type (+0x7B
// != 0) adds 1 to the running value n, then each queue entry returns 1 at
// once when n + count != 0 and else sets n to 0. The value left at the end
// is returned, so facilities with a leader type and no queue entry give n
// (above 1 for several of them).
func garrisonResult(h UnitHost, p int, pr rec, match func(pn int) bool) int {
	pn, ok := placeNation(h, pr)
	if pr.u32(pActive) == 0 || !ok || !match(pn) {
		return 0
	}
	n := 0
	for _, g := range placeGarrisons(h, p) {
		if g.Leader != 0 {
			n++
		}
		for _, c := range g.Counts {
			if n+c != 0 {
				return 1
			}
			n = 0
		}
	}
	return n
}

// garrisonCount is the facility half of 0x4B79A0: when the place belongs to
// nation (place nation word == nation) every class-1 facility adds 1 for a
// leader type and the counts of all its queue entries.
func garrisonCount(h UnitHost, p int, pr rec, nation int) int {
	pn, ok := placeNation(h, pr)
	if pr.u32(pActive) == 0 || !ok || pn != nation {
		return 0
	}
	n := 0
	for _, g := range placeGarrisons(h, p) {
		if g.Leader != 0 {
			n++
		}
		for _, c := range g.Counts {
			n += c
		}
	}
	return n
}

// relAngleDeg is 0x505A00 (the helper behind get_rotation and the *_diff
// built-ins): heading MINUS the bearing to (tx, ty), degrees wrapped once each
// way into [-180, 180]; 0 when the target is at the same x,y (i17 q416: an
// east-facing unit with the target due north gives -90). headingRad is unit
// +0x1A. This is the one script-side copy of the helper.
func relAngleDeg(headingRad, ux, uy, tx, ty float64) float64 {
	if ux == tx && uy == ty {
		return 0
	}
	rel := headingRad*180/math.Pi - math.Atan2(ty-uy, tx-ux)*180/math.Pi
	if rel > 180 {
		rel -= 360
	}
	if rel < -180 {
		rel += 360
	}
	return rel
}

// bearing is relAngleDeg for a unit record.
func bearing(c *Ctx, u int, ur rec, tx, ty float64) float64 {
	return relAngleDeg(c.Host.UnitDir(u), float64(ur.f32(uPos)), float64(ur.f32(uPos+4)), tx, ty)
}

func dist3(a, b rec, ao, bo int) float64 {
	var s float64
	for i := 0; i < 3; i++ {
		d := float64(a.f32(ao+4*i)) - float64(b.f32(bo+4*i))
		s += d * d
	}
	return math.Sqrt(s)
}

// targetable is 0x5094D0 without the 0x42D0E0 hidden-hero test: the other
// unit has a nation and it is hostile to the unit's.
func targetable(h UnitHost, u, v rec) bool {
	n := v.i16(uNation)
	return n != 0 && h.Hostile(u.i16(uNation), n)
}

// leaderOf is 0x4216D0: the unit itself when it leads a team, else its leader's
// record, else nil.
func leaderOf(h UnitHost, r rec) (int, rec) {
	if r.isLeader() {
		return int(int16(binary.LittleEndian.Uint16(r[0:]))), r
	}
	if l := r.i16(uLeader); l != 0 {
		if lr := unitRec(h, l); lr != nil {
			return l, lr
		}
	}
	return 0, nil
}

var challengeStats = [...]string{"STRENGTH", "DEXTERITY", "LEADERSHIP", "DEFENSE"}

// challengeStat is the stat-name switch of 0x659F40..0x65A1B0 (stricmp).
func challengeStat(s string) int {
	for i, n := range challengeStats {
		if strings.EqualFold(s, n) {
			return i
		}
	}
	return 0
}

// gregorian is 0x57F990 (calculate_date): a day number from year, month, day,
// or -1 for an invalid date.
func gregorian(y, m, d int) int {
	cum := [...]int{0, 0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334, 365}
	leap := 0
	if (y%4 == 0 && y%100 != 0) || y%400 == 0 {
		leap = 1
	}
	if y < 0 || m < 1 || m > 12 {
		return -1
	}
	ml := cum[m+1] - cum[m]
	if m == 2 {
		ml += leap
	}
	if d < 1 || ml < d {
		return -1
	}
	doy := d + cum[m]
	if m >= 3 {
		doy += leap
	}
	if doy < 1 {
		return -1
	}
	p := y - 1
	return p/400 + p*365 + p/4 - p/100 + doy + 0x1A4451
}

func (w *WorldState) gameMinutes() float64 {
	if w.DayClock { // the live clock DAT_00A47BB4 (advanced by the engine)
		return float64(w.DayMinute)
	}
	s := w.StartDate
	lo, hi, x := float64(s[4]), float64(s[5]), float64(s[3])
	switch { // 0x590B00 clamp
	case x < lo:
		return lo
	case x > hi:
		return hi
	}
	return x
}

func registerM8b(r Registry) {
	ru := func(name string, f func(h UnitHost, c *Ctx, a Args) (Value, error)) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) {
			h, ok := c.Host.(UnitHost)
			if !ok {
				return Value{}, ErrUnimplemented
			}
			return f(h, c, a)
		})
	}
	misc := func(c *Ctx) *MiscState { return &c.Host.World().Misc }

	// ---- world, calendar and counters ----------------------------------------

	r.reg("set_snow_level", func(c *Ctx, a Args) (Value, error) { // 0x651100 -> 0x652A10: short at +0x20
		misc(c).SnowLevel = s16(a.Int(0))
		return Int(1), nil
	})
	r.reg("start_weather_effect", func(c *Ctx, a Args) (Value, error) { // 0x651130 (kind 1 = rain, 2 = snow)
		// When the effect is not already running (0x41BF10) the start stamp is
		// set to DAT_00A47BB4, the game time of day.
		m, k := misc(c), a.Int(0)
		if k >= 1 && k <= 2 && !m.WeatherStarted[k] {
			m.WeatherStarted[k] = true
			m.WeatherStart[k] = int(c.Host.World().gameMinutes())
		}
		return Int(1), nil
	})
	r.reg("calculate_date", func(c *Ctx, a Args) (Value, error) { // 0x6596F0 -> 0x57F990 (year, month, day)
		return Int(gregorian(a.Int(0), a.Int(1), a.Int(2))), nil
	})
	date := func(name string, f func(w *WorldState) Value) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) { return f(c.Host.World()), nil })
	}
	started := func(w *WorldState) bool { return w.StartDate != [6]int{} }
	date("get_game_date", func(w *WorldState) Value { // 0x659720: DAT_00A47BB0 = 0x57F990(start date)
		if !started(w) {
			return Int(0)
		}
		return Int(gregorian(w.StartDate[0], w.StartDate[1], w.StartDate[2]))
	})
	// The time of day (DAT_00A47BB4, minutes) is set by set_game_start_date
	// (clamped to its min/max, 0x590B00) and advanced by the engine (0x476BB0,
	// engine/daytime.go).
	date("get_game_hour", func(w *WorldState) Value { return Float(w.gameMinutes() / 60) }) // 0x659740: minutes / 60.0 (float)
	date("get_game_minute", func(w *WorldState) Value {                                     // 0x659790: ftol(fmod(minutes, 60)) stored into the float slot
		return bitsAsFloat(ftol(math.Mod(w.gameMinutes(), 60)))
	})
	date("get_game_day", func(w *WorldState) Value { return Int(w.StartDate[2]) })   // 0x6597D0: DAT_00A47BB8
	date("get_game_month", func(w *WorldState) Value { return Int(w.StartDate[1]) }) // 0x6597F0: DAT_00A47BBC
	date("get_game_year", func(w *WorldState) Value { return Int(w.StartDate[0]) })  // 0x659810: DAT_00A47BC0
	r.reg("change_scenario_step", func(c *Ctx, a Args) (Value, error) {              // 0x659830: DAT_00A58FAF = step
		misc(c).StepRequest = a.Int(0)
		return Int(1), nil
	})
	r.reg("set_ride_mode", func(c *Ctx, a Args) (Value, error) { // 0x659860 -> 0x51C4B0: byte at +0xC4
		misc(c).RideMode = a.Int(0) & 0xFF
		return Int(1), nil
	})
	r.reg("get_objective_count_time", func(c *Ctx, a Args) (Value, error) { // 0x6598F0: DAT_00A591CC
		return Int(c.Host.World().ObjectiveCountTime), nil
	})
	r.reg("set_fcitizen_killed_count", func(c *Ctx, a Args) (Value, error) { // 0x659EA0: DAT_00A59199 = 0 (the argument is ignored)
		misc(c).FCitizenKilled = 0
		return Int(1), nil
	})
	r.reg("get_fcitizen_killed_count", func(c *Ctx, a Args) (Value, error) { return Int(misc(c).FCitizenKilled), nil }) // 0x659ED0
	r.reg("set_house_burnt_count", func(c *Ctx, a Args) (Value, error) {                                                // 0x659EF0: DAT_00A591A5 = 0
		misc(c).HouseBurnt = 0
		return Int(1), nil
	})
	r.reg("get_house_burnt_count", func(c *Ctx, a Args) (Value, error) { return Int(misc(c).HouseBurnt), nil }) // 0x659F20
	ru("set_enemy_bribed_count", func(h UnitHost, c *Ctx, a Args) (Value, error) {                              // 0x659B30: DAT_00A591A9 = 0
		h.Side().Set("bribed_count", 0) // the key get_enemy_bribed_count reads
		return Int(1), nil
	})
	r.reg("add_scenario_general", func(c *Ctx, a Args) (Value, error) { // 0x659DE0 -> 0x4CDD40
		m, id := misc(c), s16(a.Int(0))
		if id > 0 && m.GeneralCount < 0x1F {
			if m.GeneralCount >= 0 {
				m.Generals[m.GeneralCount] = id
			}
			m.GeneralCount++
		}
		return Int(1), nil
	})
	r.reg("remove_scenario_general", func(c *Ctx, a Args) (Value, error) { // 0x659E10 -> 0x4CDC40
		// Quirk kept: the last entry is cleared and the count drops even when
		// the id is not in the list.
		m, id := misc(c), s16(a.Int(0))
		if id > 0 {
			found := false
			for i := 0; i < m.GeneralCount && i < len(m.Generals); i++ {
				if m.Generals[i] == id {
					found = true
				}
				if found && i < m.GeneralCount-1 {
					m.Generals[i] = m.Generals[i+1]
				}
			}
			if l := m.GeneralCount - 1; l >= 0 && l < len(m.Generals) {
				m.Generals[l] = 0
			}
			m.GeneralCount--
		}
		return Int(1), nil
	})
	chIdx := func(name string, off func(stat, idx int) int, size int, write bool) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) {
			m := misc(c)
			o := off(challengeStat(a.Str(0)), a.Int(1))
			if o < 0 || o+size > len(m.Challenge) {
				return Int(0), nil // outside the modelled block
			}
			b := m.Challenge[o:]
			if write {
				if size == 1 {
					b[0] = byte(a.Int(2))
				} else {
					binary.LittleEndian.PutUint32(b, uint32(a.Int(2)))
				}
				return Int(1), nil
			}
			if size == 1 {
				return Int(int(int8(b[0]))), nil
			}
			return Int(int(int32(binary.LittleEndian.Uint32(b)))), nil
		})
	}
	flagOff := func(stat, idx int) int { return stat*5 + idx }
	durOff := func(stat, idx int) int { return 0x11 + stat*0x14 + idx*4 }
	chIdx("set_challenge_restart_duration", durOff, 4, true)              // 0x659F40: int at 0xA59240 + stat*0x14 + idx*4
	chIdx("get_challenge_restart_duration", durOff, 4, false)             // 0x65A010
	chIdx("set_challenge_flag", flagOff, 1, true)                         // 0x65A0E0: byte at 0xA5922F + stat*5 + idx
	chIdx("get_challenge_flag", flagOff, 1, false)                        // 0x65A1B0 (signed char)
	r.reg("set_challenge_duration", func(c *Ctx, a Args) (Value, error) { // 0x65A2A0: DAT_00A59294
		binary.LittleEndian.PutUint32(misc(c).Challenge[0x65:], uint32(a.Int(0)))
		return Int(1), nil
	})
	r.reg("get_challenge_duration", func(c *Ctx, a Args) (Value, error) { // 0x65A280
		return Int(int(int32(binary.LittleEndian.Uint32(misc(c).Challenge[0x65:])))), nil
	})
	r.reg("switch_controllable_unit", func(c *Ctx, a Args) (Value, error) { // 0x65A2F0 -> 0x432300 (0 = next hero)
		// The cycling over the four hero types (JOAN_OF_ARC ...) and the
		// camera/HUD hand-over belong to the controller, which the script host
		// does not own: the request is recorded and the original's result (1)
		// returned. The target selection is the engine's switchTarget
		// (hero_t5.go), the 0x432300 gates of i53 r54 [C i57 row 15].
		m := misc(c)
		m.SwitchRequests = append(m.SwitchRequests, a.Int(0))
		if g, ok := c.Host.(GameHost); ok {
			g.SwitchControllable(a.Int(0)) // 0x432300 resolves and rebinds the controller
		}
		return Int(1), nil
	})
	r.reg("del_end_condition", func(c *Ctx, a Args) (Value, error) { // 0x65A370 -> 0x471EF0
		w := c.Host.World()
		if w.EndCount < 1 {
			return Int(0), nil
		}
		w.EndCond[w.EndCount-1] = EndCondition{}
		w.EndCount--
		return Int(w.EndCount), nil
	})
	r.reg("get_cut_scene_status", func(c *Ctx, a Args) (Value, error) { // 0x65AFD0 -> 0x65AFB0 (cut-scene state byte)
		return Int(c.Host.CutState()), nil
	})
	r.reg("close_inventory_interface", func(c *Ctx, a Args) (Value, error) { // 0x653930: closes the inventory screen if open (0x430340)
		misc(c).InventoryOpen = false
		return Int(1), nil
	})
	r.reg("get_scenario_passed_real_time", func(c *Ctx, a Args) (Value, error) { // 0x65C9B0: clock - DAT_00A5916D
		return Int(int(c.Host.Clock() - misc(c).RealStart)), nil
	})
	r.reg("set_attention_call_message_voice", func(c *Ctx, a Args) (Value, error) { // 0x65CF80 (message id, voice)
		// 0x4AF300 tests the message slot; the stored voice (+0x19) is played
		// by the attention UI. Messages are known by id in Attention.
		w, m := c.Host.World(), misc(c)
		for _, msg := range w.Attention {
			if msg.ID == a.Int(0) {
				if m.AttentionVoice == nil {
					m.AttentionVoice = map[int]int{}
				}
				m.AttentionVoice[msg.ID] = a.Int(1)
				return Int(1), nil
			}
		}
		return Int(0), nil
	})
	r.reg("get_minimap_icon_display_enable", func(c *Ctx, a Args) (Value, error) { // 0x65ECF0
		// 0 without a minimap (0x44CF30/0x44CF10); else the display byte of
		// the marker of that name, 0 on a miss (0x71D1E0).
		if g, ok := c.Host.(GameHost); ok {
			if on, present := g.MinimapIconEnabled(a.Str(0)); present && on {
				return Int(1), nil
			}
		}
		return Int(0), nil
	})
	r.reg("set_can_recruit_flag", func(c *Ctx, a Args) (Value, error) { // 0x654BC0 (facility, flag): byte +0x97
		m := misc(c)
		if m.CanRecruit == nil {
			m.CanRecruit = map[int]int{}
		}
		m.CanRecruit[s16(a.Int(0))] = a.Int(1) & 0xFF
		return Int(1), nil
	})
	r.reg("string_to_order_para", func(c *Ctx, a Args) (Value, error) { // 0x6511F0 (text, 1..3) -> 0x4BBAC0
		// The string is cut in three big-endian 4-character words; the
		// argument picks one (any other value gives 0).
		s, w := a.Str(0), [3]uint32{}
		for i := 0; i < len(s) && i < 12; i++ {
			w[i/4] |= uint32(int32(int8(s[i]))) << uint((3-i%4)*8)
		}
		if n := a.Int(1); n >= 1 && n <= 3 {
			return Int(int(int32(w[n-1]))), nil
		}
		return Int(0), nil
	})

	// ---- items ---------------------------------------------------------------

	item := func(h UnitHost, id int) rec { return tabRec(h, TabItem, s16(id)) }
	itemClass := func(name string, class int) {
		ru(name, func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65B6A0 box, 0x65B700 gate, 0x65B760 wall
			it := item(h, a.Int(0))
			return Bool(it != nil && h.ItemTypeInfo(it.i16(iType)).Class == class), nil
		})
	}
	itemClass("is_item_box", 10)
	itemClass("is_item_gate", 1)
	itemClass("is_item_wall", 4)
	ru("get_item_dist", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x653060 (unit, item): 3-D length, 0 when invalid
		ur, it := unitRec(h, a.Int(0)), item(h, a.Int(1))
		if ur == nil || it == nil {
			return Int(0), nil
		}
		return Int(ftol(dist3(ur, it, uPos, iPos))), nil
	})
	itemAngle := func(name string) {
		ru(name, func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x653000 get_item_rotation, 0x65F0F0 get_item_angle_diff (unit, item)
			ur, it := unitRec(h, a.Int(0)), item(h, a.Int(1))
			if ur == nil || it == nil {
				return Int(0), nil
			}
			return Int(ftol(bearing(c, a.Int(0), ur, float64(it.f32(iPos)), float64(it.f32(iPos+4))))), nil
		})
	}
	itemAngle("get_item_rotation") // 0x653000: the original does not validate the unit; a missing record gives 0
	itemAngle("get_item_angle_diff")
	ru("get_angle_diff", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x652F80 (unit, unit): same helper as get_rotation (0x652EE0)
		ur, vr := unitRec(h, a.Int(0)), unitRec(h, a.Int(1))
		if ur == nil || vr == nil {
			return Int(0), nil
		}
		return Int(ftol(bearing(c, a.Int(0), ur, float64(vr.f32(uPos)), float64(vr.f32(uPos+4))))), nil
	})
	ru("set_item_dir", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x651FA0 (item, degrees) -> 0x499FD0: +0x62 = radians
		it := item(h, a.Int(0))
		if it == nil {
			return Int(0), nil
		}
		it.sf32(0x62, float32(float64(a.Int(1))*degToRad))
		h.Touch(TabItem, a.Int(0))
		return Int(1), nil
	})
	ru("is_item_on_floor", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65EA00: the floor-object pointer at +0xA2 (0 = none)
		if it := item(h, a.Int(0)); it != nil {
			return Int(int(int32(it.u32(0xA2)))), nil
		}
		return Int(0), nil
	})
	itemPos := func(name string, k int) {
		ru(name, func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65EA50/0x65EAD0/0x65EB50: floor object position, else the item's
			it := item(h, a.Int(0))
			if it == nil {
				return Float(0), nil
			}
			return Float(float64(it.f32(iPos + 4*k))), nil
		})
	}
	itemPos("get_item_pos_x", 0)
	itemPos("get_item_pos_y", 1)
	itemPos("get_item_pos_z", 2)
	ru("set_item_path_item_owner", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65DFF0 (item, owner) -> vcall +0x64, 0x491C40
		if item(h, a.Int(0)) == nil {
			return Int(0), nil
		}
		m := misc(c)
		if m.ItemOwner == nil {
			m.ItemOwner = map[int]int{}
		}
		m.ItemOwner[a.Int(0)] = a.Int(1)
		return Int(1), nil
	})
	ru("search_for_item", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6519D0 (unit, filter, range, flag) -> 0x503680
		// 0x6519D0 checks the unit and calls 0x503680(this = unit, filter,
		// range, flag): the item search over gates, walls and kegs by the
		// filter letters (E/F + G/C/W/K/O), first in range then a nearer one
		// on rand(100) < 51, and for 'E' the 51% write to the item target
		// +0x2D9 (shipped: search_for_item(u, "EW", 6000, 0)). The search runs
		// on the engine's structures through ItemSearcher; a host without one
		// finds nothing.
		if unitRec(h, a.Int(0)) == nil {
			return Int(0), nil
		}
		if s, ok := h.(ItemSearcher); ok {
			return Int(s.SearchItem(a.Int(0), a.Str(1), a.Int(2), a.Int(3))), nil
		}
		return Int(0), nil
	})
	ru("get_item_class_quantity_in_unit_inventory", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65CA40 (class name, unit)
		// 0x49FAB0 finds the item type by name, 0x510120 counts it in the
		// inventory (0 for a unit without equipment).
		r := unitRec(h, a.Int(1))
		if r == nil || r.u32(uEquip) == 0 {
			return Int(0), nil
		}
		t := h.ItemTypeID(a.Str(0))
		if t == 0 {
			return Int(0), nil
		}
		return Int(h.Side().Get("inv:" + itoa(a.Int(1)) + ":" + itoa(t))), nil
	})
	ru("drop_item_on_floor", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65BCE0 (unit, item, slot)
		// A new item of the item's type (0x49EA90 with item +0x0A) is put on
		// the floor at the world pose of the model of the item argument
		// (FloorDropHost; the slot argument plays no part in it), then
		// 0x50A480(0, 0, slot, 0) empties hand slot A (slot 0) or B of the
		// unit, deleting the item it held. 0 for an invalid unit or item.
		u := s16(a.Int(0))
		ur, it := unitRec(h, u), item(h, a.Int(1))
		if ur == nil || it == nil {
			return Int(0), nil
		}
		slot := int(byte(a.Int(2)))
		clone := h.NewItem(it.i16(iType))
		if fd, ok := h.(FloorDropHost); ok {
			fd.PlaceDroppedItem(clone, s16(a.Int(1)), u)
		}
		setHand(h, ur, slot, 0)
		h.Touch(TabUnit, u)
		return Int(1), nil
	})
	ru("get_default_weapon", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65B9B0 (unit)
		// The hand fill of the equipment (RedrawWeapons) for a valid unit, then
		// the host's refresh (GameHost.DefaultWeapon); 1 for a valid unit.
		u := s16(a.Int(0))
		if unitRec(h, u) == nil {
			return Bool(false), nil
		}
		if ws, ok := h.(WeaponSetHost); ok {
			RedrawWeapons(h, ws, u, false)
		}
		if g, ok := h.(GameHost); ok {
			g.DefaultWeapon(u)
		}
		return Bool(true), nil
	})
	r.reg("get_gate_need_key", func(c *Ctx, a Args) (Value, error) { // 0x652590 (item): the gate object's byte at +0xCE
		if a.Int(0) == 0 {
			return Int(-1), nil
		}
		if s := structOf(c.Host)(a.Int(0)); s != nil {
			if s.Proto.Class != structure.ClassGate {
				return Int(-1), nil
			}
			return Int(s.NeedKey), nil
		}
		if h, ok := c.Host.(UnitHost); ok && item(h, a.Int(0)) == nil {
			return Int(-1), nil
		}
		return Int(c.Host.World().Gates[a.Int(0)].NeedKey), nil
	})
	r.reg("gate_open", func(c *Ctx, a Args) (Value, error) { // 0x652440: the byte at +0xD1 of the gate object of record 1; -1 when it does not exist
		if s := structOf(c.Host)(1); s != nil {
			if s.Proto.Class != structure.ClassGate {
				return Int(-1), nil
			}
			return Int(int(s.State)), nil
		}
		if h, ok := c.Host.(UnitHost); ok && item(h, 1) == nil {
			return Int(-1), nil
		}
		return Int(c.Host.World().Gates[1].Open), nil
	})
	r.reg("set_wall_hp", func(c *Ctx, a Args) (Value, error) { // 0x650DB0 (item, hp): int at +0xC6 of the wall object; always 0
		if a.Int(0) == 0 {
			return Int(0), nil
		}
		w := c.Host.World()
		w.WallHP[a.Int(0)] = a.Int(1)
		if s := structOf(c.Host)(a.Int(0)); s != nil && s.Proto.Class == structure.ClassWall {
			s.HP = int32(a.Int(1)) // no level step, no fire test
		}
		// get_wall_hp reads the wall object's field (+0xC6), the same storage.
		if h, ok := c.Host.(UnitHost); ok {
			h.Side().Set("wall:"+itoa(a.Int(0))+":hp", a.Int(1))
		}
		return Int(0), nil
	})
	ru("break_wall", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x650E70 (unit, item): always 0
		// Queues the wall-break effect (0x4EEF00, type 0x40) at the wall's
		// position when both exist; the effect itself belongs to the combat
		// effects subsystem and is recorded as a request.
		if unitRec(h, a.Int(0)) != nil && item(h, a.Int(1)) != nil {
			w := c.Host.World()
			w.event(c.Host.Clock(), "BREAK_WALL", "", a.Int(0), a.Int(1))
		}
		return Int(0), nil
	})

	// ---- unit fields ----------------------------------------------------------

	ru("is_idle_mode", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x651550: unit +0x167 > 1
		r := unitRec(h, a.Int(0))
		return Bool(r != nil && r.i32(uMode) > 1), nil
	})
	ru("is_attack_mode", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x651590: unit +0x167 == 1
		r := unitRec(h, a.Int(0))
		return Bool(r != nil && r.i32(uMode) == 1), nil
	})
	ru("get_character_recno", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x653130: first short of the controller = the hero recno
		return Int(h.MainUnit()), nil
	})
	ru("get_unit_medal_number", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65C0D0: short +0x1AE, -1 invalid
		if r := unitRec(h, a.Int(0)); r != nil {
			return Int(r.i16(uMedals)), nil
		}
		return Int(-1), nil
	})
	ru("get_unit_killed_number", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65C130: +0x1B0 + +0x1B2, -1 invalid
		if r := unitRec(h, a.Int(0)); r != nil {
			return Int(r.i16(uKillsA) + r.i16(uKillsB)), nil
		}
		return Int(-1), nil
	})
	ru("set_unit_id", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65C2E0 (unit, type id): +0x3B = id
		// An active unit (+0x2ED) is also moved between the per-nation type
		// counters (0x527520/0x527690), which the port does not keep.
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		r.s16(uType, a.Int(1))
		h.Touch(TabUnit, a.Int(0))
		return Int(1), nil
	})
	ru("get_unit_horse_recno", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x655B20: +0x1E2
		if r := unitRec(h, a.Int(0)); r != nil {
			return Int(r.i32(uRiding)), nil
		}
		return Int(0), nil
	})
	ru("set_unit_target_unit_recno", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6558D0 (unit, target): short +0x2D7; returns the unit
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		r.s16(uTarget, a.Int(1))
		h.Touch(TabUnit, a.Int(0))
		if ts, ok := h.(TargetSetter); ok {
			ts.SetUnitTarget(a.Int(0), int(s16(a.Int(1))))
		}
		return Int(s16(a.Int(0))), nil
	})
	ru("reset_unit_hp", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6568D0: HP = +0x13D (the base maximum); always 1
		if r := unitRec(h, a.Int(0)); r != nil {
			r.s32(uHP, r.i32(uBaseMaxHP))
			h.Touch(TabUnit, a.Int(0))
		}
		return Int(1), nil
	})
	ru("get_unit_hp", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x656940: +0x135
		if r := unitRec(h, a.Int(0)); r != nil {
			return Int(r.i32(uHP)), nil
		}
		return Int(0), nil
	})
	ru("set_unit_hp", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x656990 (unit, hp): raw store, no clamp (unlike 0x4FE510)
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		r.s32(uHP, a.Int(1))
		h.Touch(TabUnit, a.Int(0))
		return Int(1), nil
	})
	ru("get_leader_recno", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6569F0: 0x4216D0 leader, 0 when the unit leads itself
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		if l, _ := leaderOf(h, r); l != 0 && l != a.Int(0) {
			return Int(l), nil
		}
		return Int(0), nil
	})
	ru("get_control_flag", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6575C0: +0x2F == 0, -1 invalid
		if r := unitRec(h, a.Int(0)); r != nil {
			return Bool(r.u8(uControl) == 0), nil
		}
		return Int(-1), nil
	})
	ru("get_follow_unit_distance", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6592C0: 200 + 100 * band of the team size
		if a.Int(0) == 0 {
			return Int(0), nil
		}
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		t := h.Team(a.Int(0), false)
		if !r.isLeader() || len(t) < 0x38 {
			return Int(200), nil
		}
		band := 0
		if t[0x37] == 1 {
			switch n := int(int8(t[2])); {
			case n < 2:
				band = 1
			case n < 5:
				band = 2
			case n < 10:
				band = 3
			case n < 17:
				band = 4
			case n < 26:
				band = 5
			}
		}
		return Int(band*100 + 200), nil
	})
	ru("get_two_unit_distance", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x659400: 3-D length, -1 invalid
		ur, vr := unitRec(h, a.Int(0)), unitRec(h, a.Int(1))
		if ur == nil || vr == nil {
			return Int(-1), nil
		}
		return Int(ftol(dist3(ur, vr, uPos, uPos))), nil
	})
	ru("get_curr_task_state", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x652280: own +0x2BA, or the leader's when the unit has no task
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		if r.i32(uTask) != 0 {
			return Int(r.i32(uTaskState)), nil
		}
		if _, lr := leaderOf(h, r); lr != nil {
			return Int(lr.i32(uTaskState)), nil
		}
		return Int(0), nil
	})
	ru("set_curr_task_state", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6522F0 (unit, state): writes the unit's own +0x2BA
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		if r.i32(uTask) == 0 {
			if _, lr := leaderOf(h, r); lr == nil {
				return Int(0), nil
			}
		}
		r.s32(uTaskState, a.Int(1))
		h.Touch(TabUnit, a.Int(0))
		return Int(1), nil
	})
	ru("set_unit_can_rided_flag", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65E9A0: byte +0x3C0
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		r.s8(uCanRided, a.Int(1))
		h.Touch(TabUnit, a.Int(0))
		return Int(1), nil
	})
	ru("set_getting_weapon_flag", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65B8C0 (unit, flag): +0x374; pose +0x21D = flag ? 4 : 0
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		r.s32(uWeaponGet, a.Int(1))
		if a.Int(1) == 0 {
			r.s16(uAnimSpec, 0)
		} else {
			r.s16(uAnimSpec, 4)
		}
		h.Touch(TabUnit, a.Int(0))
		return Int(1), nil
	})
	ru("is_getting_weapon", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65B950: +0x374
		if r := unitRec(h, a.Int(0)); r != nil {
			return Int(r.i32(uWeaponGet)), nil
		}
		return Int(0), nil
	})
	animSpecial := map[string]int{"DEFAULT": 0, "TIRED": 1, "HAPPY": 2, "POISON": 3, "CAMP": 4, "CANNON": 5, "FAUCONN": 6, "BOMBARD": 7, "CROSSBOW": 8}
	ru("change_animation_special", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65C050 (unit, name) -> 0x416AA0: +0x21D
		// The name table (strcmp, case-sensitive) continues past CROSSBOW in
		// the original (0x416AA0 +0x70..); unknown names give its default.
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		r.s16(uAnimSpec, animSpecial[a.Str(1)])
		h.Touch(TabUnit, a.Int(0))
		return Int(1), nil
	})
	ru("set_unit_training_mode", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65C870 (unit, flag) -> 0x510030
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		v := a.Int(1)
		if r.i32(uTrainMode) != v {
			r.s32(uTrainMode, v)
			if v == 0 {
				r.s32(uStateFlag, r.i32(uTrainSaved))
			} else {
				r.s32(uTrainSaved, r.i32(uStateFlag))
				r.s32(uStateFlag, 1)
			}
			r.s32(uHP, r.maxHP())
			r.s32(uEnergy, r.i32(uMaxEnergy))
		}
		h.Touch(TabUnit, a.Int(0))
		return Int(1), nil
	})
	ru("enable_unit_physic", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65D070 (unit, flag) -> 0x5102A0
		// Flag 0 switches the unit's physics off (+0x3B8 = 1, body asleep,
		// position saved at +0x3CD as the walk goal); flag 1 switches it back
		// on (+0x3B8 = 0, body awake). The engine's walk reads both
		// (engine/body_off.go, stepBodies).
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		if a.Int(1) == 0 {
			r.s32(0x3B8, 1)
			copy(r[0x3CD:0x3D9], r[uPos:uPos+12])
		} else {
			r.s32(0x3B8, 0)
		}
		h.Touch(TabUnit, a.Int(0))
		return Int(1), nil
	})
	ru("switch_unit_model", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65CFD0 (unit, 0|1) -> 0x50C8A0 / 0x50CBC0
		// Swaps the normal / alternative skinned model; recorded as side state
		// (the renderer owns the models).
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		if m := a.Int(1); m == 0 || m == 1 {
			h.Side().Set("model:"+itoa(a.Int(0)), m)
		}
		return Int(1), nil
	})
	ru("mount_siege_tower_to_wall", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65D450 (unit, item, flag)
		// State +0x3B4: 0 <-> 1 and 2 <-> 3 follow the flag (0x4633E0 first
		// resolves the wall object, which the port does not need).
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		on := a.Int(2) != 0
		switch r.i32(uTower) {
		case 0:
			if on {
				r.s32(uTower, 1)
			}
		case 1:
			if !on {
				r.s32(uTower, 0)
			}
		case 2:
			if !on {
				r.s32(uTower, 3)
			}
		case 3:
			if on {
				r.s32(uTower, 2)
			}
		}
		h.Touch(TabUnit, a.Int(0))
		return Int(1), nil
	})
	ru("get_unit_cur_track_recno", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65D850: +0x3C9 converted to float (case 0x162)
		if r := unitRec(h, a.Int(0)); r != nil {
			return Float(float64(r.i32(uTrackID))), nil
		}
		return Float(0), nil
	})
	ru("unit_dist_to_track", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65D6F0 (unit, track, 0|1): float
		// Distance in x,y from the unit to the first (0) or last (nonzero) key
		// of the track; 0.0 for an unknown unit or track. The original's
		// +0x339 / +0x5C gate is the unit's stage object and its track set,
		// present for every placed unit [C: 0x65D6F0, i53], so only the track
		// lookup can fail.
		r := unitRec(h, a.Int(0))
		g, ok := h.(GameHost)
		if r == nil || !ok {
			return Float(0), nil
		}
		first, last, ok := g.TrackEnds(a.Int(1) & 0xFFFF)
		if !ok {
			return Float(0), nil
		}
		end := first
		if a.Int(2) != 0 {
			end = last
		}
		dx, dy := float64(end[0]-r.f32(uPos)), float64(end[1]-r.f32(uPos+4))
		return Float(math.Sqrt(dx*dx + dy*dy)), nil
	})
	ru("is_unit_parked", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65D560: unit +4 = place recno, +6 = parking slot (1-based)
		r := unitRec(h, a.Int(0))
		if r == nil || r.i16(uPlace) == 0 || r.i16(6) == 0 {
			return Int(0), nil
		}
		pr := tabRec(h, TabPlace, r.i16(uPlace))
		if pr == nil {
			return Int(0), nil
		}
		slot := r.i16(6)
		if slot <= 0 || slot > pr.i32(0xC2) {
			return Int(0), nil
		}
		// Slot position at place +0xC6 + (slot-1)*12, facing at +0x15E + slot*4
		// (the original's off-by-one is kept). Parked: closer than 10 units and
		// heading within 0.1 rad (the double at 0x9D7270) of the facing.
		o := 0xC6 + (slot-1)*12
		var d2 float64
		for i := 0; i < 3; i++ {
			d := float64(r.f32(uPos+4*i)) - float64(pr.f32(o+4*i))
			d2 += d * d
		}
		face := float64(pr.f32(0x15E + slot*4))
		if math.Sqrt(d2) < 10 && math.Abs(c.Host.UnitDir(a.Int(0))-face) < 0.1 {
			return Int(1), nil
		}
		return Int(0), nil
	})
	ru("set_units_in_place_can_bribe_flag", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x656030 (unit type id, place, flag)
		// Every live unit of that type inside the place box (and the units
		// sharing its grid cell, which the port treats as the same set) that is
		// not already bribed (+0x2EB != 2) gets +0x2EB = flag. 0 when the place
		// does not exist or has no unit grid.
		pr := tabRec(h, TabPlace, s16(a.Int(1)))
		if pr == nil || pr.u32(pActive) == 0 {
			return Int(0), nil
		}
		for n := h.Slots(TabUnit); n >= 1; n-- {
			v := unitRec(h, n)
			if v == nil || v.i16(uType) != s16(a.Int(0)) || !inBox(pr, pBox, v, uPos) || v.i16(uBribe) == 2 {
				continue
			}
			v.s16(uBribe, a.Int(2))
			h.Touch(TabUnit, n)
		}
		return Int(1), nil
	})
	ru("is_inside_facility", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x653CA0 (unit, facility)
		// Facility +0x6D points at its place; the unit must share the place's
		// region (+0x1DE == unit +0x335) and be inside its box (0x60D5F0). The
		// port stores the place recno at facility +0x6D.
		r, f := unitRec(h, a.Int(0)), tabRec(h, TabFacility, s16(a.Int(1)))
		if r == nil || f == nil {
			return Int(0), nil
		}
		pr := tabRec(h, TabPlace, f.i32(0x6D))
		if pr == nil {
			return Int(0), nil
		}
		return Bool(pr.i32(pActive) == r.i32(uRegion) && inBox(pr, pBox, r, uPos)), nil
	})
	ru("get_place_unit_view_angle", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6547A0 (place): truncated degrees: +0x1D2 (float32 radians) / float32 0.017453292 [C i59 Q1]
		if pr := tabRec(h, TabPlace, s16(a.Int(0))); pr != nil {
			return Int(ftol(float64(pr.f32(pView)) / float64(viewAngleK))), nil
		}
		return Int(0), nil
	})
	inPlace := func(h UnitHost, pr rec, pred func(v rec) bool) bool {
		if pr.u32(pActive) == 0 {
			return false
		}
		for n := h.Slots(TabUnit); n >= 1; n-- {
			v := unitRec(h, n)
			if v == nil || (v.i32(uHP) < 1 && v.i32(uStateFlag) == 0) || !inBox(pr, pBox, v, uPos) {
				continue
			}
			if pred(v) {
				return true
			}
		}
		return false
	}
	ru("enemy_exist_in_place", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x654060 (place, unit) -> 0x4A65D0
		// 1 at the first live unit in the place whose nation is hostile to the
		// unit's; else the garrison walk of the place's facilities when the
		// place nation is hostile to the unit's (garrisonResult).
		pr, ur := tabRec(h, TabPlace, s16(a.Int(0))), unitRec(h, s16(a.Int(1)))
		if pr == nil || ur == nil {
			return Int(0), nil
		}
		if inPlace(h, pr, func(v rec) bool {
			return v.i16(uNation) != 0 && h.Hostile(ur.i16(uNation), v.i16(uNation))
		}) {
			return Int(1), nil
		}
		return Int(garrisonResult(h, s16(a.Int(0)), pr, hostilePlace(h, ur))), nil
	})
	ru("number_of_people_by_nation_in_place", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6540E0 (place, nation name) -> 0x4AB020
		// Not a full count: the unit walk returns 1 at the first match (a
		// live unit of that nation that is not a citizen, siege weapon or
		// cart and not of kind 2, 3 or 7); with none, the result of the
		// garrison walk when the place belongs to that nation
		// (garrisonResult, a count that leader-only facilities lift above
		// 1).
		pr := tabRec(h, TabPlace, s16(a.Int(0)))
		n := h.NationID(a.Str(1))
		if pr == nil || a.Str(1) == "" || n < 1 {
			return Int(0), nil
		}
		if inPlace(h, pr, func(v rec) bool {
			ti := typeOf(h, v)
			if ti.Class == 0 || ti.Class == 8 || ti.Class == 9 {
				return false
			}
			if ti.Kind == 7 || ti.Kind == 2 || ti.Kind == 3 {
				return false
			}
			return v.i16(uNation) == n
		}) {
			return Int(1), nil
		}
		return Int(garrisonResult(h, s16(a.Int(0)), pr, func(pn int) bool { return pn == n })), nil
	})

	// ---- units and teams ------------------------------------------------------

	setActive := func(r rec, on bool) { // 0x41FCC0 / 0x442820, the flag part (+0x2ED); the model/physics parts are the renderer's
		if on {
			r.s8(uActive, 1)
		} else {
			r.s8(uActive, 0)
		}
	}
	ru("activate_unit", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x655870: returns the recno
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		setActive(r, true)
		h.Touch(TabUnit, a.Int(0))
		return Int(s16(a.Int(0))), nil
	})
	ru("deactivate_unit", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x655810
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		setActive(r, false)
		h.Touch(TabUnit, a.Int(0))
		return Int(s16(a.Int(0))), nil
	})
	// stopUnit is 0x528300: a unit that is crewing an engine (task 0xF) first
	// frees its slot, then its task and order are cleared (0x4E4520 x2).
	stopUnit := func(h UnitHost, c *Ctx, n int, r rec) {
		if r.i32(uTask) == 0xF && r.i32(uAttCache) > -1 {
			e := r.i32(uTaskUnit)
			if er := unitRec(h, e); er != nil {
				at := attachSlots(h, e, len(typeOf(h, er).Attach))
				at.clear(r.i32(uAttCache))
				r.s32(uAttEngine, 0)
				r.s32(uAttIndex, 0)
				r.s32(uAttCache, -1)
			}
		}
		c.Host.StopCurrTask(n)
		c.Host.StopAllOrder(n)
	}
	ru("activate_all_unit", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x652E60: every valid unit goes through 0x528300 (see stopUnit); returns 1
		for n := h.Slots(TabUnit); n >= 1; n-- {
			if r := unitRec(h, n); r != nil {
				stopUnit(h, c, n, r)
				h.Touch(TabUnit, n)
			}
		}
		return Int(1), nil
	})
	ru("stop_all_team_task", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6523C0 (team id): 0x528300 on every unit with +0x31 == id
		for n := h.Slots(TabUnit); n >= 1; n-- {
			if r := unitRec(h, n); r != nil && r.i16(uTeam) == s16(a.Int(0)) {
				stopUnit(h, c, n, r)
				h.Touch(TabUnit, n)
			}
		}
		return Int(1), nil
	})
	teamMembersOf := func(h UnitHost, r rec) []int {
		// 0x4B62B0 (has a leader or a team) then 0x4216D0 (the leader), then the
		// leader's member list.
		if r.i16(uLeader) == 0 && !r.isLeader() {
			return nil
		}
		l, lr := leaderOf(h, r)
		if lr == nil || !lr.isLeader() {
			return nil
		}
		return teamMembers(h.Team(l, false))
	}
	teamActive := func(name string, on bool) {
		ru(name, func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x658650 / 0x658730 (unit): always 0
			if r := unitRec(h, a.Int(0)); r != nil {
				for _, m := range reverse(teamMembersOf(h, r)) {
					if mr := unitRec(h, m); mr != nil {
						setActive(mr, on)
						h.Touch(TabUnit, m)
					}
				}
			}
			return Int(0), nil
		})
	}
	teamActive("deactivate_team_member", false)
	teamActive("activate_team_member", true)
	ru("set_team_member_pos", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x658920 (unit): always 0
		// Every member goes to the leader's position plus its own formation
		// offset (+0x412) in the leader's region, with the leader's heading.
		r := unitRec(h, a.Int(0))
		if r == nil {
			return Int(0), nil
		}
		l, lr := leaderOf(h, r)
		if lr == nil {
			return Int(0), nil
		}
		deg := c.Host.UnitDir(l) / degToRad
		for _, m := range teamMembersOf(h, r) {
			mr := unitRec(h, m)
			if mr == nil {
				continue
			}
			for i := 0; i < 3; i++ {
				mr.sf32(uPos+4*i, lr.f32(uPos+4*i)+mr.f32(uFormOffset+4*i))
			}
			mr.s32(uRegion, lr.i32(uRegion))
			h.Touch(TabUnit, m)
			c.Host.SetUnitDir(m, deg)
		}
		return Int(0), nil
	})
	ru("set_team_nation2", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x658420 (team id, nation name): 0 when the nation is unknown
		n := h.NationID(a.Str(1))
		if n < 1 {
			return Int(0), nil
		}
		for u := h.Slots(TabUnit); u >= 1; u-- {
			if r := unitRec(h, u); r != nil && r.i16(uTeam) == s16(a.Int(0)) {
				r.s16(uNation, n) // 0x658420 writes +2 directly
				h.Touch(TabUnit, u)
			}
		}
		return Int(1), nil
	})
	ru("recruit_team_member", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6584E0 (leader unit, type code, count)
		// Spawns up to count units of the type (0x51DFC0) into the leader's
		// team until it holds 0x14, each with the type's ranking (+0x149), the
		// leader's nation and region, and +0x102 = 1.
		sp, ok := h.(UnitSpawner)
		if !ok {
			return Value{}, ErrUnimplemented
		}
		t := h.UnitTypeID(a.Str(1))
		ur := unitRec(h, a.Int(0))
		if ur == nil {
			return Int(0), nil
		}
		l, lr := leaderOf(h, ur)
		if lr == nil {
			return Int(0), nil
		}
		for i := 0; i < a.Int(2); i++ {
			tm := h.Team(l, false)
			if len(tm) < 3 || int(int8(tm[2])) == 0x14 {
				break
			}
			n := sp.SpawnUnitByType(t, ur.i16(uNation))
			nr := unitRec(h, n)
			if nr == nil {
				break
			}
			setRanking(h, n, nr, h.UnitTypeInfo(t).Ranking)
			nr.s32(uRegion, ur.i32(uRegion))
			joinTeam(h, n, nr, l)
			nr.s16(0x102, 1)
			h.Touch(TabUnit, n)
		}
		return Int(1), nil
	})

	// ---- unit combat queries --------------------------------------------------

	ru("will_be_attacked", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x651430 (unit, attacker)
		// The attacker is in an attack action (+0x215 in 0x1C, 0x1E..0x21,
		// 0x53) and faces the unit within +-90 degrees (exclusive).
		ur, br := unitRec(h, a.Int(0)), unitRec(h, a.Int(1))
		if ur == nil || br == nil {
			return Int(0), nil
		}
		switch br.i16(uAction16) {
		case 0x1C, 0x1E, 0x1F, 0x20, 0x21, 0x53:
		default:
			return Int(0), nil
		}
		ang := bearing(c, a.Int(1), br, float64(ur.f32(uPos)), float64(ur.f32(uPos+4)))
		return Bool(ang > -90 && ang < 90), nil
	})
	ru("is_facing_knock_down_enemy", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x652820 (unit)
		// A hostile unit lying down (action 0x40..0x42) within 60 units
		// (3600 squared) of the unit and within +-90 degrees of its heading.
		ur := unitRec(h, a.Int(0))
		if ur == nil {
			return Int(0), nil
		}
		for n := h.Slots(TabUnit); n >= 1; n-- {
			v := unitRec(h, n)
			if v == nil || n == a.Int(0) {
				continue
			}
			if ac := v.i16(uAction16); ac != 0x40 && ac != 0x41 && ac != 0x42 {
				continue
			}
			if !targetable(h, ur, v) {
				continue
			}
			ang := bearing(c, a.Int(0), ur, float64(v.f32(uPos)), float64(v.f32(uPos+4)))
			if ang < -90 || ang > 90 {
				continue
			}
			var d2 float64
			for i := 0; i < 3; i++ {
				d := float64(v.f32(uPos+4*i)) - float64(ur.f32(uPos+4*i))
				d2 += d * d
			}
			if d2 <= 3600 {
				return Int(1), nil
			}
		}
		return Int(0), nil
	})
	ru("is_facing_enemy", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x6526E0 (unit, other)
		// 0x6526E0: the bearing from the first to the second unit goes through
		// the byte angle (rad * 40.74366543152521, low byte of the truncation;
		// degrees = byte * 1.40625) and is compared with the first unit's
		// desired heading float (+0x1E) for exact equality. No nation test.
		u, o := unitRec(h, a.Int(0)), unitRec(h, a.Int(1))
		if u == nil || o == nil {
			return Int(0), nil
		}
		return Bool(FacingEquals(o.f32(uPos)-u.f32(uPos), o.f32(uPos+4)-u.f32(uPos+4), u.f32(uHeading))), nil
	})
	ru("can_attack_down", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x652AA0 (unit): 0x500D40(0x22)
		// Asks the unit's animation object whether the 0x22 attack exists in
		// its action list; 0 for a unit without one. The downed-enemy scan is
		// 0x652820, not this call.
		if unitRec(h, a.Int(0)) == nil {
			return Int(0), nil
		}
		if g, ok := h.(GameHost); ok && g.UnitCanAttackDown(a.Int(0)) {
			return Int(1), nil
		}
		return Int(0), nil
	})
	hostileToHero := func(h UnitHost, n int) bool { // 0x5094D0 from the main character
		m := h.MainUnit()
		if m == 0 || m == n {
			return false
		}
		hr, ur := unitRec(h, m), unitRec(h, n)
		return hr != nil && ur != nil && targetable(h, hr, ur)
	}
	ru("can_rush_attack", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x652B00 (unit)
		// 1 when the unit is hostile to the valid main character; else the
		// RUSH row (0x416DC0(0x53)) of its animation object must exist and be
		// open: COMBOAVAIL 'Y' (0x416ED0) or a RUSH_ATTACK skill entry taken
		// (0x50D320(0xC)). The row and skill half is the host's
		// (AttackGateHost); without one it is 0.
		u := s16(a.Int(0))
		if unitRec(h, u) == nil {
			return Int(0), nil
		}
		if hostileToHero(h, u) {
			return Int(1), nil
		}
		g, ok := h.(AttackGateHost)
		return Bool(ok && g.RushAttackGate(u)), nil
	})
	ru("can_energy_attack", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x652C10 (unit)
		// 1 when hostile to the main character; else (dis 0x652C85-0x652D6C)
		// EP +0x145 >= ftol(epConsume * (float)(maxEP * EGATK_MP / 100.0) /
		// 100.0), HP +0x135 > 3 * ftol(maxHP * EGATK_HP / 100.0), and the
		// ENGATK row (0x416DC0(0x1E)) exists and is open: COMBOAVAIL 'Y' or
		// 0x50D3D0(0xD, 0) >= 1. Those gates are the host's (AttackGateHost);
		// without one it is 0.
		u := s16(a.Int(0))
		if unitRec(h, u) == nil {
			return Int(0), nil
		}
		if hostileToHero(h, u) {
			return Int(1), nil
		}
		g, ok := h.(AttackGateHost)
		return Bool(ok && g.EnergyAttackGate(u)), nil
	})

	// ---- siege crews (attach model) -------------------------------------------

	ru("get_attaching_unit_recno", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x656AF0: +0x384, -1 invalid
		if r := unitRec(h, a.Int(0)); r != nil {
			return Int(r.i32(uAttEngine)), nil
		}
		return Int(-1), nil
	})
	ru("can_attach", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x656B50: short +0x38C, -1 invalid
		if r := unitRec(h, a.Int(0)); r != nil {
			return Int(r.i16(uAttCan)), nil
		}
		return Int(-1), nil
	})
	ru("get_attaching_index", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65DFA0: +0x388
		if r := unitRec(h, a.Int(0)); r != nil {
			return Int(r.i32(uAttIndex)), nil
		}
		return Int(0), nil
	})
	ru("is_all_attached", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x656BB0 (engine, "M"|"F")
		// -1 invalid; 0 when the engine has no crew slots, or when a slot of
		// that gender is empty or its occupant is gone / attached elsewhere
		// (such a stale slot is cleared); 1 when every slot of the gender is
		// crewed. A gender that is neither M nor F matches no slot.
		e := a.Int(0)
		er := unitRec(h, e)
		if er == nil {
			return Int(-1), nil
		}
		ti := typeOf(h, er)
		mask := genderMask(a.Str(1))
		if er.i16(uAttCan) == 0 || len(ti.Attach) < 1 {
			return Int(0), nil
		}
		at := attachSlots(h, e, len(ti.Attach))
		for i := len(ti.Attach) - 1; i >= 0; i-- {
			if ti.Attach[i].Mask&mask == 0 {
				continue
			}
			o := at.Occ[i]
			if o < 1 {
				return Int(0), nil
			}
			or := unitRec(h, o)
			if or == nil || or.i32(uAttEngine) != e {
				at.clear(i)
				return Int(0), nil
			}
		}
		return Int(1), nil
	})
	ru("get_nearest_attach_point", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x656DC0 (unit, engine, "M"|"F")
		// The free, unreserved slot of the gender whose point is nearest to the
		// unit (squared x,y distance of the truncated coordinates); it is
		// reserved for the unit and its index returned, -1 when none.
		u, e := a.Int(0), a.Int(1)
		ur, er := unitRec(h, u), unitRec(h, e)
		if ur == nil || er == nil || er.i16(uAttCan) == 0 {
			return Int(-1), nil
		}
		ti := typeOf(h, er)
		mask := genderMask(a.Str(2))
		at := attachSlots(h, e, len(ti.Attach))
		best, bd := -1, -1.0
		for i, p := range ti.Attach {
			if p.Mask&mask == 0 || at.Occ[i] >= 1 || at.Res[i] >= 1 {
				continue
			}
			wx, wy, _ := slotWorld(c, e, er, p)
			dx, dy := float64(ftol(wx-float64(ur.f32(uPos)))), float64(ftol(wy-float64(ur.f32(uPos+4))))
			if d := dx*dx + dy*dy; bd == -1 || d < bd {
				if best != -1 {
					at.Res[best] = 0
				}
				best, bd = i, d
				at.Res[i] = u
			}
		}
		return Int(best), nil
	})
	attachCoord := func(name string, k int) {
		ru(name, func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x657110/0x657240/0x657370 (engine, slot index): -1 invalid
			e := a.Int(0)
			er := unitRec(h, e)
			if er == nil {
				return Int(-1), nil
			}
			ti := typeOf(h, er)
			if i := a.Int(1); i >= 0 && i < len(ti.Attach) {
				x, y, z := slotWorld(c, e, er, ti.Attach[i])
				return Int(ftol([3]float64{x, y, z}[k])), nil
			}
			return Int(0), nil // the original reads past the array here
		})
	}
	attachCoord("get_nearest_attach_point_x", 0)
	attachCoord("get_nearest_attach_point_y", 1)
	attachCoord("get_nearest_attach_point_z", 2)
	ru("dist_to_attaching_point", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65DDB0 (unit): float
		// Planar distance from the unit to the slot it is attached to; 0.0 for an
		// invalid unit, -1.0 when the engine is gone or the slot index invalid.
		ur := unitRec(h, a.Int(0))
		if ur == nil {
			return Float(0), nil
		}
		e := ur.i32(uAttEngine)
		er := unitRec(h, e)
		if er == nil {
			return Float(-1), nil
		}
		ti := typeOf(h, er)
		i := ur.i32(uAttIndex)
		if i < 0 || i >= len(ti.Attach) {
			return Float(-1), nil
		}
		wx, wy, _ := slotWorld(c, e, er, ti.Attach[i])
		dx, dy := float64(ur.f32(uPos))-wx, float64(ur.f32(uPos+4))-wy
		return Float(math.Sqrt(dx*dx + dy*dy)), nil
	})
	ru("attach_unit", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x657670 (unit, engine, "M"|"F", distance)
		// -1 invalid unit/engine or gender; 0 when the unit cannot take the
		// post (action not in 0x508AB0's set), has no free slot of the gender
		// within `distance` (x,y) whose facing is within 2 degrees of the
		// unit's own heading (0x577770); 1 on success. dis 0x657860-0x6578A7:
		// the first 0x4FF850 reads the unit's heading, the second the engine's.
		u, e := a.Int(0), a.Int(1)
		ur, er := unitRec(h, u), unitRec(h, e)
		if ur == nil || er == nil {
			return Int(-1), nil
		}
		mask := genderMask(a.Str(2))
		if mask == 0 {
			return Int(-1), nil
		}
		if !attachableAction(ur) {
			return Int(0), nil
		}
		ti := typeOf(h, er)
		at := attachSlots(h, e, len(ti.Attach))
		for i, p := range ti.Attach {
			if p.Mask&mask == 0 || at.Occ[i] >= 1 {
				continue
			}
			wx, wy, _ := slotWorld(c, e, er, p)
			dy, dx := float64(ur.f32(uPos+4))-wy, float64(ur.f32(uPos))-wx
			if dy*dy+dx*dx > float64(a.Int(3)*a.Int(3)) {
				continue
			}
			ua := math.Mod(c.Host.UnitDir(u)/(2*math.Pi), 1)
			ea := math.Mod((c.Host.UnitDir(e)+float64(p.Dir)*degToRad)/(2*math.Pi), 1)
			if ua < 0 {
				ua++
			}
			if ea < 0 {
				ea++
			}
			d := math.Abs(ua - ea)
			if d > 0.5 {
				d = 1 - d
			}
			if d > 2.0/360 {
				continue
			}
			occupy(h, c, u, ur, e, er, ti, i, mask)
			return Int(1), nil
		}
		return Int(0), nil
	})
	ru("move_and_attach_unit", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x65F160 (unit, engine, "M"|"F")
		// As attach_unit without the distance and facing tests: the first free
		// slot of the gender takes the unit and the unit is moved onto it.
		u, e := a.Int(0), a.Int(1)
		ur, er := unitRec(h, u), unitRec(h, e)
		if ur == nil || er == nil {
			return Int(-1), nil
		}
		mask := genderMask(a.Str(2))
		if mask == 0 {
			return Int(-1), nil
		}
		if !attachableAction(ur) {
			return Int(0), nil
		}
		ti := typeOf(h, er)
		at := attachSlots(h, e, len(ti.Attach))
		for i, p := range ti.Attach {
			if p.Mask&mask == 0 || at.Occ[i] >= 1 {
				continue
			}
			wx, wy, wz := slotWorld(c, e, er, p)
			c.Host.SetUnitPos(u, wx, wy, wz)
			occupy(h, c, u, ur, e, er, ti, i, mask)
			return Int(1), nil
		}
		return Int(0), nil
	})
	ru("detach_unit", func(h UnitHost, c *Ctx, a Args) (Value, error) { // 0x657CC0 (engine, slot or -1 for all)
		// -1 invalid engine; 0 for a slot index past the type's count; else the
		// crew member(s) are released (attach fields cleared, pose reset) and 1
		// returned.
		e := a.Int(0)
		er := unitRec(h, e)
		if er == nil {
			return Int(-1), nil
		}
		n := len(typeOf(h, er).Attach)
		at := attachSlots(h, e, n)
		if i := a.Int(1); i < 0 {
			for j := n - 1; j >= 0; j-- {
				releaseCrew(h, c, e, at, j)
			}
		} else if i < n {
			releaseCrew(h, c, e, at, i)
		} else {
			return Int(0), nil
		}
		return Int(1), nil
	})
}

// UnitSpawner is the optional UnitHost extension recruit_team_member needs:
// create a unit of a type id for a nation slot (0x51DFC0).
type UnitSpawner interface {
	SpawnUnitByType(typeID, nation int) int
}

// FacingEquals is the comparison of is_facing_enemy (0x6526E0): the bearing of
// (dx, dy) quantised through the 0..255 byte angle (0x576240: x40.743665..., low
// byte of the truncation; 0x576300: x1.40625 degrees) and truncated to an
// integer, compared exactly with the desired heading in degrees.
func FacingEquals(dx, dy, desiredDeg float32) bool {
	rad := math.Atan2(float64(dy), float64(dx))
	b := byte(int32(rad * 40.74366543152521))
	return float32(int32(float64(b)*1.40625)) == desiredDeg
}

// RelAngleDeg is the script-side 0x505A00/0x505960 helper (heading minus
// bearing, degrees, [-180, 180]) for hosts that need the same angle in a
// search filter.
func RelAngleDeg(headingRad, ux, uy, tx, ty float64) float64 {
	return relAngleDeg(headingRad, ux, uy, tx, ty)
}

// TargetSetter is an optional UnitHost extension: the host mirrors a
// set_unit_target_unit_recno write (+0x2D7) into its AI state, which reads
// the target from there (i44 W4).
type TargetSetter interface {
	SetUnitTarget(u, t int)
}
