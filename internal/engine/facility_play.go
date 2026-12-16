package engine

import (
	"encoding/binary"
	"math"
	"strings"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/world"
)

// Live facilities (docs/ghidra/i31 4.2-4.4, i36 3.2, i40 2): the per-frame
// place / facility passes of the world update 0x4E5FC0. The original keeps
// two arrays: the places (0x456C70; the port's entities.Places, the recruit
// pool and the parking slots of 0x4C3330) and the facilities (0x43C450:
// barracks, shops, recruit posts and workshops with the garrison spawner
// 0x467590, the barrack pending list and the workshop queue). The port has no
// live facility records (entities.Facilities is filled only by a save), so
// the facility runtime is built from the CreateFacility blocks of the stage
// .pla files when the mission script is created and the names are registered
// for search_facility_by_name.

// Place record fields of the recruit pool (0x433EA0 constructor, 0x4C3330).
const (
	placeOffPool      = 0x52 // i32 pool (getter 0x469360, setter 0x469330)
	placeOffPoolMax   = 0x56 // i32 pool max (getter 0x4693B0, setter 0x469380)
	placeOffPoolTimer = 0x5A // u32 regen timer (ms)
	placeOffSlotCount = 0xC2 // i32 assigned-unit slot count
	placeOffSlots     = 0x192
	placeOffSpawnCnt  = 0x1CA // i32 owner counter (+0x1CA) the barrack set-up adds to
	placeOffBox       = 0x3A
	placePoolDefault  = 400 // 0x433EA0: pool and max start at 400
	garrisonMaxQueue  = 4   // 0x467EA0 refuses a fifth entry
	unitOffAIFlag     = 0x102
	unitOffShortName  = 0x7F
	unitOffLongName   = 0x3D
	unitOffGroupID    = 0x31
)

// garrisonEntry is one queue entry of 0x467EA0: type +0x124[i], count
// +0x12C[i], level +0x134[i].
type garrisonEntry struct{ Type, Count, Level int }

// garrison is the facility block +0x79..+0x13B that 0x467F90 clears.
type garrison struct {
	LeaderType, LeaderRecno, Group, Level int
	Name, Short                           string
	Queue                                 []garrisonEntry
	// Rally is the order template +0x101..+0x11E: id +0x101, prio byte
	// +0x105, p1..p4 +0x106..+0x112, time-out +0x11E (ms after the spawn).
	// Written by facility_barrack_add_leader_order 0x654D70 and by the
	// linked barrack's tick 0x468600 (0x4BB950 on link+0x101).
	Rally garrisonOrder
}

// garrisonOrder is the +0x101 order template of a garrison block.
type garrisonOrder struct {
	ID, Prio int
	P        [4]int
	Timeout  int
}

// pendingRecruit is one 10-byte record of the barrack pending list +0x89
// (0x468CD0): type, group, count.
type pendingRecruit struct{ Type, Group, N int }

// Rec exposes fresh mission shops to shop_set_sell_item_list. The entity
// table is populated by saved games only. Preserve its records when present.
func (m *missionScript) Rec(t gscript.Table, n int) []byte {
	if t == gscript.TabFacility && m.ents.Facilities.Slots() == 0 {
		if f := m.fac.get(n); f != nil && f.shop != nil {
			return f.shop.Raw[:]
		}
	}
	return m.unitsHost.Rec(t, n)
}

// liveFacility is one facility of the 0x43C450 array.
type liveFacility struct {
	shop  *savecompat.FacilitySnapshot
	Recno int
	Name  string
	Class uint16
	// Place is the recno of the PLACE_NAME place (+0x6D owner): its nation
	// (+0x26) is the nation of every spawned unit (0x509250).
	Place int
	// follow is +0x13C (set_facility_follow_unit_recno): every garrison
	// member gets the task FOLLOW_UNIT on it while it is a valid unit.
	follow int
	// Box is the facility volume +0x39..+0x49 in world units: min x, min y,
	// min z, max x, max y, max z (savecompat.NewFacility layout).
	Box        [6]float32
	X, Y, Z    float32
	HeadingDeg float32

	g garrison
	// Barrack part (0x468600): pending list +0x89, recruit level +0x98 (1
	// by default, set_recruit_level overrides), linked facility +0x91.
	pending []pendingRecruit
	link    int
	ws      *workshopQueue
	// listID is the recruit list of a RECRUIT facility (barrack +0x81, set
	// by barrack_set_recruit_list) or of a workshop (+0xEC); listSeen is the
	// list whose Level / Population were last applied (facility_screens.go).
	listID, listSeen int
}

// facilityRuntime holds the live facilities of a mission.
type facilityRuntime struct {
	list  []*liveFacility
	clock uint32
	// Spawned counts the units the garrison spawner created.
	Spawned int
	// spawn creates one unit (nil: the play session is not attached yet).
	spawn func(f *liveFacility, typ, level, leader int) int
	// gateSeen is the number of AI GATE_OPEN events already posted.
	gateSeen int
	// stats are the interact counters (interact_play.go); UniqueDrops counts
	// the script-delete unique drops (unique_drop.go).
	stats       interactStats
	UniqueDrops int
	// recruits is unit\recruit.res (nil without data); open is the facility
	// screen the INTERACT key asked for, armory the armory request (the
	// registry 0x472A90 / 0x4729C0 is unitsHost.ArmoryGot, list B).
	recruits *resources.RecruitLists
	open     *facilityOpen
	armory   *armoryOpen
}

func (fr *facilityRuntime) get(recno int) *liveFacility {
	if fr == nil || recno < 1 || recno > len(fr.list) {
		return nil
	}
	return fr.list[recno-1]
}

// seedFacilities builds the live facilities of w in .pla order (one recno
// per CreateFacility block of a known FACILITY_CLASS [H: the original's
// creation order; the fresh-save builder skips the classes it cannot write]),
// registers their names for search_facility_by_name and gives every place
// the 0x433EA0 pool defaults.
func (m *missionScript) seedFacilities(w *world.World) {
	fr := &facilityRuntime{}
	m.fac = fr
	if m.unitsHost != nil && m.fsys != nil {
		fr.recruits, _ = resources.LoadRecruitLists(m.fsys)
	}
	if w == nil {
		return
	}
	placeRec := map[string]int{}
	for i := 1; i <= m.ents.Places.Slots(); i++ {
		if p, ok := m.ents.Places.Get(int32(i)); ok {
			name := placeKey(cString(p.Raw[0x05 : 0x05+0x40]))
			if _, dup := placeRec[name]; !dup {
				placeRec[name] = i
			}
			if rdI32(p.Raw[:], placeOffPool) == 0 && rdI32(p.Raw[:], placeOffPoolMax) == 0 {
				wrI32(p.Raw[:], placeOffPool, placePoolDefault)
				wrI32(p.Raw[:], placeOffPoolMax, placePoolDefault)
			}
		}
	}
	for _, st := range w.Stages {
		for _, pd := range st.Places {
			if !pd.Facility {
				continue
			}
			class, ok := savecompat.FacilityClassID(pd.FacilityClass)
			if !ok {
				continue
			}
			x := float32(float64(pd.X) + float64(int32(st.Origin[0])))
			y := float32(float64(pd.Y) + float64(int32(st.Origin[1])))
			hw, hl := pd.Width/2, pd.Length/2
			f := &liveFacility{
				Recno: len(fr.list) + 1, Name: pd.FacilityName, Class: class,
				Place: placeRec[placeKey(pd.Name)],
				Box:   [6]float32{x - hw, y - hl, pd.Z - 64, x + hw, y + hl, pd.Z + pd.Height + 64},
				X:     x, Y: y, Z: pd.Z, HeadingDeg: pd.HD,
			}
			// +0x91 starts 0 (ctor 0x468300 memsets +0x79..+0x98); only
			// barrack_set_recruit_list 0x654F10 writes it [C: i53].
			f.link = 0
			if class == 2 {
				shop, err := savecompat.NewFacility(savecompat.FacilitySpec{Class: class, Recno: f.Recno, Name: f.Name, X: x, Y: y, Z: pd.Z, HD: float64(pd.HD), Width: pd.Width, Length: pd.Length, Height: pd.Height, Place: uint16(f.Place)})
				if err == nil {
					f.shop = &shop
				}
			}
			if class == 16 {
				f.ws = &workshopQueue{}
				// 0x46B840: the token after RECRUIT_LIST is the fund mode, the
				// next one the workshop fund +0x2F0A.
				if k, ok := parsePayKind(strings.TrimSuffix(strings.TrimSpace(pd.WorkshopType), ";")); ok {
					f.ws.FundMode = k
				}
				f.ws.Fund = atoiC(strings.TrimSpace(pd.WorkshopRes))
				m.applyWorkshopList(f, strings.TrimSuffix(strings.TrimSpace(pd.RecruitList), ";"))
			}
			fr.list = append(fr.list, f)
			if f.Name != "" {
				m.RegisterFacility(f.Name, f.Recno)
			}
		}
	}
}

// placeKey is the place-name match key: the record keeps 0x20 characters
// (0x433EA0 strncpy) and the port's nation (+0x26) and box (+0x3A) overlay
// anything longer, so both sides compare the first 0x20 lower-case bytes.
func placeKey(s string) string {
	s = strings.ToLower(s)
	if len(s) > 0x20 {
		s = s[:0x20]
	}
	return s
}

var _ gscript.GarrisonHost = (*missionScript)(nil)

// GarrisonLeader is 0x467DD0 on the facility's garrison: only while no
// leader type is set; the owner place counter +0x1CA grows by one.
func (m *missionScript) GarrisonLeader(fac, typ, group, level int, name, short string) {
	f := m.fac.get(fac)
	if f == nil || f.g.LeaderType != 0 {
		return
	}
	f.g.LeaderType, f.g.Group, f.g.LeaderRecno, f.g.Level = typ, group, 0, level
	f.g.Name, f.g.Short = name, short
	m.addPlaceCount(f, 1)
}

// GarrisonOrder is facility_barrack_add_leader_order 0x654D70: the order
// template +0x101..+0x11E of the facility's garrison block. Script args:
// (fac, order name, prio byte, ignored byte, p1, p2, p3, p4, time-out); the
// fourth argument is pushed (as a byte) but never stored [C: dis
// 0x64ADBC-0x64AE3B, 0x654D70].
func (m *missionScript) GarrisonOrder(fac, id, prio int, p [4]int, timeout int) {
	if f := m.fac.get(fac); f != nil {
		f.g.Rally = garrisonOrder{ID: id, Prio: prio, P: p, Timeout: timeout}
	}
}

// GarrisonFollow is set_facility_follow_unit_recno 0x654AE0: facility +0x13C,
// outside the block 0x467F90 clears.
func (m *missionScript) GarrisonFollow(fac, rec int) {
	if f := m.fac.get(fac); f != nil {
		f.follow = rec
	}
}

// GarrisonMember is 0x467EA0: refused with four entries queued; sets the
// group and adds n to the owner place counter.
func (m *missionScript) GarrisonMember(fac, typ, group, n, level int) {
	if f := m.fac.get(fac); f != nil && f.enqueue(typ, group, n, level) {
		m.addPlaceCount(f, n)
	}
}

func (f *liveFacility) enqueue(typ, group, n, level int) bool {
	if len(f.g.Queue) >= garrisonMaxQueue {
		return false
	}
	f.g.Group = group
	f.g.Queue = append(f.g.Queue, garrisonEntry{Type: typ, Count: n, Level: level})
	return true
}

func (m *missionScript) addPlaceCount(f *liveFacility, n int) {
	if p, ok := m.ents.Places.Get(int32(f.Place)); ok && f.Place != 0 {
		wrI32(p.Raw[:], placeOffSpawnCnt, rdI32(p.Raw[:], placeOffSpawnCnt)+n)
	}
}

// ---- per-frame passes ------------------------------------------------------

// tickFacilities runs the facility passes of one world frame in the order of
// 0x4E5FC0: the place pool tick (0x4C55D0 -> 0x4C3330), then every
// facility's per-frame method (0x46D4A0: barrack tick, garrison spawner,
// workshop update). The script VM runs after these passes and the territory
// ping (0x4E5FC0 l.29-32, playSession.tick).
func (ps *playSession) tickFacilities(dtMs int) {
	sc := ps.mp.script
	if sc == nil || sc.fac == nil {
		return
	}
	fr := sc.fac
	ps.attachGateOrders(fr)
	ps.tickPlacePools(sc, dtMs)
	fr.clock += uint32(dtMs)
	if fr.spawn == nil {
		fr.spawn = ps.garrisonSpawn
	}
	for _, f := range fr.list {
		if f.Class == facClassRecruit {
			sc.syncRecruitFacility(f) // barrack_set_recruit_list: link +0x91, list +0x81
		}
		ps.barrackTick(sc, f)
		fr.garrisonTick(sc, f)
		if f.ws != nil {
			f.ws.update(fr.clock, func(typ, group int) {
				if rec := fr.spawn(f, typ, 1, 0); rec != 0 {
					gscript.SetupGarrisonUnit(sc, rec, group, 0)
					// 0x46A040 l.139-143 (the unit got its spot): the ticker
					// shows WORKSHOP row 0x11 (0x4DDFF0, kind 0, flag 0) and
					// RTS_SIEGE_009 plays (0x4CEEF0).
					ws := sc.State()
					ws.Notices = append(ws.Notices, gscript.SMSNotice{Table: "WORKSHOP", Row: workshopBuiltRow})
					ps.audioCode("RTS_SIEGE_009")
				}
			}, ps.audioCode, ps.audioCodePlaying)
		}
	}
}

func (ps *playSession) audioCode(code string) {
	if ps.audio != nil {
		ps.audio.playCode(code)
	}
}

// audioCodePlaying is 0x473140(code): the SOUND_CODE is sounding in a slot.
func (ps *playSession) audioCodePlaying(code string) bool {
	return ps.audio.codePlaying(code)
}

// placeRecruit adapts a place record to the recruit tick host.
type placeRecruit struct {
	ents *entities.WorldEntities
	box  [6]float32
}

func (h placeRecruit) UnitValid(u int) bool { return h.ents.Units.IsLive(int32(u)) }

func (h placeRecruit) InsideBox(u int) bool {
	up, ok := h.ents.Units.Get(int32(u))
	if !ok {
		return false
	}
	p := [3]float32{up.X, up.Y, up.Z}
	for i := 0; i < 3; i++ {
		if p[i] < h.box[i] || p[i] > h.box[3+i] {
			return false
		}
	}
	return true
}

func (h placeRecruit) ReleaseUnit(u int) {
	if up, ok := h.ents.Units.Get(int32(u)); ok {
		putU16(up.Raw[:], 0x04, 0)
		putU16(up.Raw[:], 0x06, 0)
		up.SyncFromRaw()
	}
}

// tickPlacePools is 0x4C55D0: 0x4C3330 for every live place, on the raw
// record (pool +0x52, max +0x56, timer +0x5A, slots +0x192).
func (ps *playSession) tickPlacePools(sc *missionScript, dtMs int) {
	ents := sc.ents
	for i := 1; i <= ents.Places.Slots(); i++ {
		p, ok := ents.Places.Get(int32(i))
		if !ok {
			continue
		}
		b := p.Raw[:]
		n := rdI32(b, placeOffSlotCount)
		f := recruitFacility{Pool: rdI32(b, placeOffPool), PoolMax: rdI32(b, placeOffPoolMax),
			TimerMs: binary.LittleEndian.Uint32(b[placeOffPoolTimer:])}
		for k := 1; k <= n && placeOffSlots+4*k+4 <= len(b); k++ {
			f.Slots = append(f.Slots, rdI32(b, placeOffSlots+4*k))
		}
		var h placeRecruit
		h.ents = ents
		for k := range h.box {
			h.box[k] = rdF32(b, placeOffBox+4*k)
		}
		f.tick(dtMs, h)
		wrI32(b, placeOffPool, f.Pool)
		binary.LittleEndian.PutUint32(b[placeOffPoolTimer:], f.TimerMs)
		for k, u := range f.Slots {
			wrI32(b, placeOffSlots+4*(k+1), u)
		}
	}
}

// rectEmpty is 0x46DA90: no unit record (any nation, dead or alive) stands
// with x in [min x, max x] and y in [min y, max y] of the facility.
func (f *liveFacility) rectEmpty(ents *entities.WorldEntities) bool {
	for i := ents.Units.Slots(); i >= 1; i-- {
		u, ok := ents.Units.Get(int32(i))
		if !ok {
			continue
		}
		if f.Box[0] <= u.X && u.X <= f.Box[3] && f.Box[1] <= u.Y && u.Y <= f.Box[4] {
			return false
		}
	}
	return true
}

// garrisonTick is 0x467590 (i31 4.2): at most one unit per call, only while
// the facility rectangle is empty; no timer.
func (fr *facilityRuntime) garrisonTick(sc *missionScript, f *liveFacility) {
	g := &f.g
	if g.LeaderType == 0 && len(g.Queue) == 0 {
		return
	}
	ents := sc.ents
	if g.LeaderType != 0 {
		if g.LeaderRecno == 0 {
			if !f.rectEmpty(ents) {
				return
			}
			if rec := fr.spawn(f, g.LeaderType, g.Level, -1); rec != 0 {
				g.LeaderRecno = rec
				fr.Spawned++
			}
			return
		}
		if !ents.Units.IsLive(int32(g.LeaderRecno)) {
			*g = garrison{} // 0x467F90
			return
		}
	}
	switch {
	case len(g.Queue) == 0:
		*g = garrison{} // the leader is alive and nothing is queued: the block is forgotten
	case g.Queue[0].Count == 0:
		if len(g.Queue) < 2 {
			*g = garrison{}
		} else {
			g.Queue = g.Queue[1:]
		}
	case f.rectEmpty(ents):
		e := &g.Queue[0]
		leader := g.LeaderRecno
		if leader == 0 || !ents.Units.IsLive(int32(leader)) {
			leader = groupLeader(ents, g.Group) // 0x51FE60
		}
		if rec := fr.spawn(f, e.Type, e.Level, leader); rec != 0 {
			fr.Spawned++
		}
		e.Count--
	}
}

// groupLeader is 0x51FE60: the first team leader carrying the group id.
func groupLeader(ents *entities.WorldEntities, group int) int {
	for i := 1; i <= ents.Units.Slots(); i++ {
		if u, ok := ents.Units.Get(int32(i)); ok && u.Sub33 != nil && rdI16(u.Raw[:], unitOffGroupID) == group {
			return i
		}
	}
	return 0
}

// garrisonSpawn creates one garrison unit (0x51DFC0 + the set-up of
// 0x467590): AI driven (+0x102 = 1), the owner place's nation, the rect
// centre on the ground (0x467FD0 [H: the walk-mesh height when the stage
// holds the point, else the facility z]), the facility heading, the group.
// leader < 0 marks the garrison leader (names +0x7F / +0x3D, team set-up);
// leader > 0 is the team a member joins. When the block's order id +0x101 is
// set, both get that order (0x4BAC60, prio +0x105, p1..p4, deadline clock +
// +0x11E); a member then gets the task FOLLOW_UNIT (10, prio 5, p1 = +0x13C)
// when +0x13C is a valid unit (0x4E4520 + 0x527FB0) [C: 0x467590 l.78-105,
// 150-181]. Then the level (0x523190), the skill auto-upgrade 0x4A95A0 when
// ranking +0x104 < 4 (autoUpgrade, drawing the gameplay generator) and full
// HP 0x4FE510(0x523320()). In scenario mode 2 (0x4CD510 == 2, TRAINING) the
// dword +0x10C = 2: the leader before its order (dis 0x4677A2), a member
// after its HP refill (dis 0x467B61).
func (ps *playSession) garrisonSpawn(f *liveFacility, typ, level, leader int) int {
	sc := ps.mp.script
	nation := 0
	if p, ok := sc.ents.Places.Get(int32(f.Place)); ok && f.Place != 0 {
		nation = rdI32(p.Raw[:], 0x26)
	}
	rec := sc.SpawnUnitByType(typ, nation)
	if rec == 0 {
		return 0
	}
	u, _ := sc.ents.Units.Get(int32(rec))
	cx, cy := (f.Box[0]+f.Box[3])/2, (f.Box[1]+f.Box[4])/2
	z := f.Z
	if st := ps.mp.stage; st != nil {
		px, py := st.ToLocal(cx, cy) // play frame
		if nav, nd := ps.mp.navAt([3]float32{px, py, z}); nav != nil {
			lx, ly := nd.ToLocal(px, py)
			if nav.FindPolygon(lx, ly, z, 0) != nil {
				z = nav.GroundHeight(lx, ly, z)
			}
		}
	}
	u.X, u.Y, u.Z = cx, cy, z
	u.Heading = f.HeadingDeg
	u.AnimPhase = float32(float64(f.HeadingDeg) * math.Pi / 180)
	u.SyncToRaw()
	putU16(u.Raw[:], unitOffAIFlag, 1)
	if leader < 0 {
		copyName(u.Raw[:], unitOffShortName, f.g.Short)
		copyName(u.Raw[:], unitOffLongName, f.g.Name)
	}
	u.SyncFromRaw()
	gscript.SetupGarrisonUnit(sc, rec, f.g.Group, max(leader, 0))
	training := sc.scenarioMode() == scenarioTrainingMode // 0x4CD510() == 2
	if leader < 0 && training {
		garrisonModeFlags(sc.ents, rec)
	}
	if o := f.g.Rally; o.ID != 0 && ps.ai != nil {
		ps.ai.postOrder(rec, ai.Order{ID: o.ID, Prio: o.Prio, P: o.P, Deadline: ps.ai.clock + uint32(o.Timeout)})
	}
	if leader >= 0 && f.follow != 0 && sc.ents.Units.IsLive(int32(f.follow)) && sc.unitsHost != nil {
		sc.unitsHost.GiveTask(rec, ai.TaskFollowUnit, [5]int{5, f.follow, 0, 0, 0}, false)
	}
	sc.SetLevel(rec, level)
	if u, ok := sc.ents.Units.Get(int32(rec)); ok && sc.unitsHost != nil {
		if rdI32(u.Raw[:], entities.UnitOffTier) < 4 {
			rnd := ps.simRand()
			if rnd == nil {
				rnd = sc.unitsHost.DropRand // the same stream 0xA45FA8 (stage_preview.go)
			}
			sc.unitsHost.autoUpgrade(u, rnd)
		}
		sc.unitsHost.recSetHP(u, sc.unitsHost.recMaxHP(u))
	}
	if leader >= 0 && training {
		garrisonModeFlags(sc.ents, rec)
	}
	sc.changes[int32(rec)] = true // the next script pass creates the actor
	return rec
}

// scenarioTrainingMode is SCENARIO_TRAINING_MODE of set_scenario_mode, the
// value 0x4CD510 returns (FACTS: 0x65AAD0).
const scenarioTrainingMode = 2

// scenarioMode is 0x4CD510: the set_scenario_mode value of the running step
// (0 without a script VM).
func (m *missionScript) scenarioMode() int {
	if m == nil || m.driver.VM == nil || m.driver.VM.State() == nil {
		return 0
	}
	return m.driver.VM.State().Mode
}

// garrisonModeFlags is the 0x4CD510 == 2 store of 0x467590: dword +0x10C = 2
// (movl $2, 0x10C(unit) on both paths, dis 0x4677A2 / 0x467B61).
func garrisonModeFlags(ents *entities.WorldEntities, rec int) {
	if u, ok := ents.Units.Get(int32(rec)); ok {
		putU32(u.Raw[:], unitOff10C, 2)
	}
}

// ---- barrack recruit (i31 4.4, i30d G3) -------------------------------------

// barrackSlotTypes are the six recruit slots of the barrack screen confirm
// 0x6BDC00 (French only, hard-coded).
var barrackSlotTypes = [6]string{"FRENCH_LIGHT_INFANTRY", "FRENCH_HEAVY_INFANTRY", "FRENCH_MACEMAN",
	"FRENCH_POLEMAN", "FRENCH_ARCHER", "FRENCH_CROSSBOW_MAN"}

// barrackRecruit is 0x468CD0: one {type, group, n} record appended to the
// barrack's pending list.
func (f *liveFacility) barrackRecruit(typ, group, n int) {
	if typ != 0 && n > 0 {
		f.pending = append(f.pending, pendingRecruit{Type: typ, Group: group, N: n})
	}
}

// barrackConfirm is 0x6BDC00: every slot with a wanted amount queues its type
// for the leader's group (recruitUnassign without a leader); the gold and the
// pool are charged with the screen's pending totals. [PORT] the barrack
// screen that fills wanted / cost is not reachable in play yet.
//
// group is the leader's +0x31 group, even 0; the caller passes
// recruitUnassign (9999) only without a valid leader [C: 0x6BDC00 l.13-16,
// 45-52; i53].
func (m *missionScript) barrackConfirm(f *liveFacility, wanted [6]int, group int, cost int) {
	total := 0
	for i, n := range wanted {
		if n == 0 {
			continue
		}
		if ut, ok := m.utypes.ByCode(barrackSlotTypes[i]); ok {
			f.barrackRecruit(ut.ID, group, n)
		}
		total += n
	}
	m.State().Gold -= cost
	if p, ok := m.ents.Places.Get(int32(f.Place)); ok && f.Place != 0 {
		wrI32(p.Raw[:], placeOffPool, rdI32(p.Raw[:], placeOffPool)-total)
	}
}

// barrackTick is 0x468600: when the linked facility's spawn queue is empty
// and a record is pending, one unit of record 1 moves into that queue
// (0x467EA0(type, group, 1, level)); the record is deleted at 0. It also
// writes the linked block's order template (0x4BB950 on link+0x101, dis
// 0x468700): MOVE_TO_TARGET 7, prio 5, p = ftol of this barrack's
// position +0x29/+0x2D/+0x31, time-out 5000 ms.
func (ps *playSession) barrackTick(sc *missionScript, f *liveFacility) {
	if len(f.pending) == 0 {
		return
	}
	link := sc.fac.get(f.link)
	if link == nil || len(link.g.Queue) != 0 {
		return
	}
	r := &f.pending[0]
	level := 1
	if fs, ok := sc.State().Facilities[f.Recno]; ok && fs.RecruitLevel > 0 {
		level = fs.RecruitLevel
	}
	link.enqueue(r.Type, r.Group, 1, level)
	link.g.Rally = garrisonOrder{ID: ai.OrderMoveToTarget, Prio: 5,
		P: [4]int{int(int32(f.X)), int(int32(f.Y)), int(int32(f.Z)), 0}, Timeout: 5000}
	sc.addPlaceCount(link, 1)
	r.N--
	if r.N <= 0 {
		f.pending = f.pending[1:]
	}
}

// ---- AI GATE_OPEN -----------------------------------------------------------

// attachGateOrders hooks the GATE_OPEN executor (ai_exec_t3.go) to the
// structures: its state reads the gate state byte +0xD1 and every toggle
// event it posted becomes event 0x20 on the gate (set.Order).
func (ps *playSession) attachGateOrders(fr *facilityRuntime) {
	rt, set := ps.ai, ps.cb.structs
	if rt == nil || set == nil {
		return
	}
	if rt.gates == nil {
		rt.gates = func(id int) int {
			if s := set.Get(id); s != nil {
				return int(s.State)
			}
			return 0
		}
	}
	for ; fr.gateSeen < len(rt.GateEvents); fr.gateSeen++ {
		if s := set.Get(rt.GateEvents[fr.gateSeen].Gate); s != nil {
			set.Clock = ps.cb.clock
			set.Order(s)
		}
	}
}
