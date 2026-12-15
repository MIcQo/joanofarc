package engine

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/rules"
	"joanofarc/internal/savecompat"
)

// carryOver is the campaign profile, the current record of the profile array
// 0xA47CA8 (0x4CA290) plus the "heroes available" flag DAT_00A58F95:
//   - the character table (P+0x20 count, P+0x24 entries of stride 0x77: code
//     char[0x21], +0x21 the stored hero, +0x25 follower count, +0x27.. the
//     followers) = ProfileView.Characters;
//   - gold P+0x38, total play ms P+0x3C, command points P+0x40 and the two
//     id lists P+0x28 / P+0x30 (B+0x71C lists A and B).
//
// The front end owns it, so it outlives the mission teardown: NEXT MISSION
// stores the mission into it (0x720CA0 case 2), the next mission start copies
// it back (0x41C810, load_unit 0x655200), New Campaign clears it (0x4C9F00 and
// DAT_00A58F95 = 0) and Restart leaves it alone [C: i8 Q1, i11 sec 9].
type carryOver struct {
	avail bool // DAT_00A58F95: load_unit may restore (mission >= 2)
	prof  savecompat.ProfileView
	// fileRead: the profile file SAVE\<name>.dat has been looked for
	// (0x4C9CD0 runs once, at start).
	fileRead bool
	// head is the profile struct as the file held it (0x4C8BB0 reads the
	// 0x48 bytes straight into the profile), zero for a new profile; the
	// write keeps its bytes that play does not rewrite.
	head [savecompat.ProfileSize]byte
}

// profileFileName is the file of a profile: SAVE\<name>.dat (0x4C8810 /
// 0x4C8BB0 build "SAVE\" + the profile's name + ".dat").
func profileFileName(name string) string { return name + ".dat" }

// loadProfileFile is the start-up profile read 0x4C9CD0 -> 0x4C8BB0: the
// current profile is the one named by CONFIG.DAT +0x17 (DAT_00A57FCF), and
// when its file exists the character table, the id lists, gold, play time and
// command points come from it. DAT_00A58F95 is not in the file, so load_unit
// still restores nobody until a mission is stored. The user save directory is
// read first, then the install's SAVE folder (as for CONFIG.DAT). It runs
// once, from the main menu's first update, so a session that boots straight
// into a mission (tools, tests) starts from the new-game profile.
func (fe *frontEnd) loadProfileFile() {
	if fe.carry == nil {
		fe.carry = newCarryOver()
	}
	c := fe.carry
	if c.fileRead {
		return
	}
	c.fileRead = true
	e := fe.e
	if e.FS == nil && e.Config.SaveDir == "" {
		return
	}
	name := e.configDat().ProfileName()
	if name == "" {
		return
	}
	var b []byte
	if dir := e.Config.SaveDir; dir != "" {
		b, _ = os.ReadFile(filepath.Join(dir, profileFileName(name)))
	}
	if b == nil && e.FS != nil {
		b, _ = e.FS.ReadFile("SAVE/" + profileFileName(name))
	}
	if b == nil {
		c.prof.Name = name // 0x4CA050: a new profile of that name
		return
	}
	p, err := savecompat.ParsePlayerDat(b)
	if err != nil {
		e.Logger.Warn("profile file not read", "name", name, "err", err)
		c.prof.Name = name
		return
	}
	c.prof = savecompat.ViewFromPlayerDat(p)
	c.prof.Name = name
	c.head = p.P
}

// writeProfileFile is 0x4C8810: the current profile goes to SAVE\<name>.dat
// in the user save directory. The struct copy at the head of the file is the
// header that was read with the played fields rewritten
// (savecompat.PlayerDatFromViewHead): its pointer fields keep the file's
// stale values where the original writes its own heap addresses (the reader
// overwrites them), so an unchanged profile is written back byte for byte.
func (fe *frontEnd) writeProfileFile() {
	e := fe.e
	if fe.carry == nil || e.Config.SaveDir == "" {
		return
	}
	v := fe.carry.prof
	if v.Name == "" {
		return
	}
	p, err := savecompat.PlayerDatFromViewHead(v, &fe.carry.head)
	var b []byte
	if err == nil {
		b, err = savecompat.MarshalPlayerDat(p)
	}
	if err == nil {
		if err = os.MkdirAll(e.Config.SaveDir, 0o755); err == nil {
			err = os.WriteFile(filepath.Join(e.Config.SaveDir, profileFileName(v.Name)), b, 0o644)
		}
	}
	if err != nil {
		e.Logger.Warn("profile file not written", "name", v.Name, "err", err)
	}
}

func newCarryOver() *carryOver { return &carryOver{prof: savecompat.NewGameProfile("Player")} }

// reset is 0x4C9F00 + DAT_00A58F95 = 0 (New Campaign) followed by the
// 0x4C9CD0(0) that makes the current profile again under the same name; the
// caller writes the old profile's file first (frontEnd.resetCarryOver).
func (c *carryOver) reset() {
	name, read := c.prof.Name, c.fileRead
	*c = *newCarryOver()
	if name != "" {
		c.prof.Name = name
	}
	c.fileRead = read
}

// profile is the record a mission starts from: the carried one, else a new
// game's (gold 100, nobody stored).
func (c *carryOver) profile() savecompat.ProfileView {
	if c == nil {
		return savecompat.NewGameProfile("Player")
	}
	return c.prof
}

// find is 0x4C81A0: the entry whose code matches (stricmp 0x7C07B0).
func (c *carryOver) find(code string) *savecompat.ProfileCharacter {
	if c == nil {
		return nil
	}
	for i := range c.prof.Characters {
		if strings.EqualFold(profileCode(c.prof.Characters[i].Code), code) {
			return &c.prof.Characters[i]
		}
	}
	return nil
}

func profileCode(b [savecompat.ProfileNameSize]byte) string {
	if i := bytes.IndexByte(b[:], 0); i >= 0 {
		return string(b[:i])
	}
	return string(b[:])
}

// store is 0x4C90A0: the entry of the hero's type code (0x4C81A0, else a new
// zeroed one appended by 0x4C80C0) gets the 0x4C96F0 copy of the unit. Only
// the hero slot +0x21 is written; no writer of the follower list exists
// besides the profile file reader, so stored entries keep their followers.
func (c *carryOver) store(code string, hero savecompat.HeroSnapshot) {
	ch := c.find(code)
	if ch == nil {
		var e savecompat.ProfileCharacter
		copy(e.Code[:], code) // strncpy 0x21 into the 0x77 record
		c.prof.Characters = append(c.prof.Characters, e)
		ch = &c.prof.Characters[len(c.prof.Characters)-1]
	}
	ch.Hero = hero
}

// carryRanges are the record bytes 0x4C96F0 copies besides the type, the skill
// list (+0x1AA, 0x531230) and the equipment (+0x1C1, 0x497A10): team +0x31,
// the two names +0x3D (0x42) / +0xC1 (0x41), ranking +0x104, +0x108, +0x10A,
// the stats block +0x11C (0x53: level, XP, point pools, HP/EP and maxima,
// attributes, morale), the +0x16F block (14 dwords + short + byte = 0x3B) and
// +0x3C5.
var carryRanges = [...][2]int{
	{entities.UnitOffTeam, 2}, {0x3D, 0x42}, {0xC1, 0x41}, {entities.UnitOffTier, 4},
	{0x108, 2}, {0x10A, 2}, {0x11C, 0x53}, {0x16F, 0x3B}, {0x3C5, 4},
}

// copyCarried is the field copy of 0x4C96F0 (src -> dst) after dst was
// created for its type. Position, nation, actions and timers are not copied.
func copyCarried(dst, src *entities.Unit) {
	src.SyncToRaw()
	dst.SyncToRaw()
	for _, r := range carryRanges {
		copy(dst.Raw[r[0]:r[0]+r[1]], src.Raw[r[0]:r[0]+r[1]])
	}
	dst.SubPtr4 = src.SubPtr4
	dst.SubPtr4Arr = append([][8]byte(nil), src.SubPtr4Arr...)
	if src.Equipment != nil {
		dst.Equipment = cloneEquipment(src.Equipment)
	}
	dst.SyncFromRaw()
}

// cloneEquipment is the deep copy of 0x497A10 (slots, containers, items).
func cloneEquipment(e *entities.Equipment) *entities.Equipment {
	tmp := entities.Unit{Equipment: e}
	s := exportUnit(&tmp)
	return importUnit(&s).Equipment
}

// heroSnapshot is the profile copy of unit u: a fresh record holding the type
// and the 0x4C96F0 fields.
func heroSnapshot(u *entities.Unit) savecompat.HeroSnapshot {
	u.SyncToRaw()
	var tmp entities.Unit
	copy(tmp.Raw[entities.UnitOffType:entities.UnitOffType+2], u.Raw[entities.UnitOffType:])
	copyCarried(&tmp, u)
	s := exportUnit(&tmp)
	return savecompat.HeroSnapshot{Raw: s.Raw, Sub3B: s.Sub3B, SubPtr4: s.SubPtr4, SubPtr4Arr: s.SubPtr4Arr, Equipment: s.Equipment}
}

// heroUnit decodes a stored hero.
func heroUnit(hs *savecompat.HeroSnapshot) entities.Unit {
	return importUnit(&savecompat.UnitSnapshot{Raw: hs.Raw, Sub3B: hs.Sub3B, SubPtr4: hs.SubPtr4, SubPtr4Arr: hs.SubPtr4Arr, Equipment: hs.Equipment})
}

// carried is the table lookup of 0x655200 / 0x51DFC0: nil unless the flag is
// set and the code has an entry.
func (h *unitsHost) carried(code string) *savecompat.ProfileCharacter {
	if h.Carry == nil || !h.Carry.avail {
		return nil
	}
	ch := h.Carry.find(code)
	if ch == nil || unitTypeOf(&ch.Hero.Raw) == 0 {
		return nil
	}
	return ch
}

func unitTypeOf(raw *[savecompat.HeroRecSize]byte) int {
	return int(int16(binary.LittleEndian.Uint16(raw[entities.UnitOffType:])))
}

// overlayCarried is 0x4C96F0 onto the created unit u: it is re-made for the
// stored type (0x4F8550), then the stored fields replace the fresh ones.
func (h *unitsHost) overlayCarried(u *entities.Unit, hs *savecompat.HeroSnapshot) bool {
	ut, ok := h.utypes.ByID(unitTypeOf(&hs.Raw))
	if !ok {
		return false
	}
	h.initUnit(u, ut.Code)
	src := heroUnit(hs)
	copyCarried(u, &src)
	return true
}

// spawnCarried allocates a unit and fills it from the stored record (0x4155E0,
// 0x5857A0, 0x4C96F0); 0 when the type is unknown (no slot is left behind).
func (h *unitsHost) spawnCarried(hs *savecompat.HeroSnapshot) int {
	ut, ok := h.utypes.ByID(unitTypeOf(&hs.Raw))
	if !ok {
		return 0
	}
	rec := h.ents.Units.Add(entities.Unit{})
	up, _ := h.ents.Units.Get(rec)
	up.Recno = int16(rec)
	up.SyncToRaw()
	h.initUnit(up, ut.Code)
	src := heroUnit(hs)
	copyCarried(up, &src)
	return int(rec)
}

// refillCarried is the HP / EP refill of 0x655200 / 0x51DFC0 [C i56 D50]:
// 0x4FE510(0x523320()) writes only the current HP +0x135 = max HP +0x13D +
// 0x497E10(1) and 0x4FE5D0(0x523700()) only the current EP +0x145 = max EP
// +0x149 + 0x497E10(2); each bonus only with an equipment object. The max
// fields stay at base (MaxHP mirrors +0x13D), so the combat model's
// read-side bonus is not doubled.
func (h *unitsHost) refillCarried(u *entities.Unit) {
	u.HP, u.MaxHP, u.Energy = u.BaseMaxHP+int32(h.enhBonus(u, rules.EnhMaxHP)), u.BaseMaxHP, u.MaxEnergy+int32(h.enhBonus(u, rules.EnhMaxEP))
	u.SyncToRaw()
}

// enhBonus is 0x497E10(t, unit) for a unit record outside the combat sim:
// the combat fold (enhance.go) over a transient combat view of the record's
// stats; 0 without equipment or item data (0x523320 adds the bonus only
// with an equipment object, l.10).
func (h *unitsHost) enhBonus(u *entities.Unit, t int) int {
	if h.items == nil || h.ents == nil || u.Equipment == nil {
		return 0
	}
	cb := &combatSim{ps: &playSession{mp: &missionPreview{ents: h.ents}}, units: map[int]*cunit{}, items: h.items}
	cu := &cunit{rec: int(u.Recno), hp: int(u.HP), ep: int(u.Energy), morale: int(u.Morale)}
	cb.refreshStats(cu)
	return cb.guarded(cu, t)
}

// LoadUnit is the load_unit built-in 0x655200: 0 while DAT_00A58F95 is clear
// (new game, mission 1) or when the code has no carried entry; otherwise the
// hero is re-created from the profile (0x4C91C0) with one new unit per stored
// follower joined to its team (0x438F80, +0x102 = 1). With a known nation the
// hero and its team members take it (0x509250), +0x102 = 1, and HP / EP are
// refilled; with an unknown one the nation stays 0 [C: dq 0x655200, 0x4C91C0].
func (h *unitsHost) LoadUnit(code, nation string) int {
	ch := h.carried(code)
	if ch == nil {
		return 0
	}
	rec := h.spawnCarried(&ch.Hero)
	if rec == 0 {
		return 0
	}
	// 0x4C91C0 l.31-55: the restored hero (ranking +0x104 copied raw by
	// 0x4C96F0, no 0x5089E0) always gets its team object (0x447600), then
	// the followers join it [C: i58 Q8].
	gscript.MakeTeam(h, rec)
	var team []int
	for i := range ch.Heroes {
		if f := h.spawnCarried(&ch.Heroes[i]); f != 0 {
			gscript.JoinTeam(h, f, rec)
			team = append(team, f)
		}
	}
	nid := h.NationID(nation)
	if nid == 0 {
		return rec
	}
	for _, r := range append([]int{rec}, team...) {
		if u, ok := h.ents.Units.Get(int32(r)); ok {
			h.dropFromNationLists(r) // 0x509250: 0x4B5CC0 on the old nation
			u.NationID = int16(nid)
			h.ents.AddNationMember(int32(nid))
			if r == rec {
				h.refillCarried(u)
			}
			u.SyncToRaw()
			h.ents.RefreshNationLists(int32(r)) // ... 0x4B5E40 on the new one
		}
	}
	return rec
}

// restoreOnCreate is the 0x51DFC0 branch for a unit made by type (add_unit,
// the .UNI pass): with the flag set and the code stored, the record is
// restored instead of freshly made, HP / EP refilled and +0x1B9 / +0x1BB
// zeroed; the nation is the caller's [S: 0x51DFC0 restores on every create
// path while DAT_00A58F95 != 0].
func (h *unitsHost) restoreOnCreate(u *entities.Unit, code string) bool {
	ch := h.carried(code)
	if ch == nil {
		return false
	}
	nation := u.NationID
	if !h.overlayCarried(u, &ch.Hero) {
		return false
	}
	u.NationID = nation
	h.refillCarried(u)
	putU16(u.Raw[:], 0x1B9, 0)
	putU16(u.Raw[:], 0x1BB, 0)
	u.SyncFromRaw()
	return true
}

// deadHero is a hero record copied at its death (0x7C6240 -> 0x4CDA10, ranking
// > 3, kept in scenario +0x283) so NEXT MISSION stores it after the live ones.
type deadHero struct {
	code string
	hero savecompat.HeroSnapshot
}

// noteDeadHero is 0x4CDA10.
func (h *unitsHost) noteDeadHero(code string, u *entities.Unit) {
	if u == nil || int32(binary.LittleEndian.Uint32(u.Raw[entities.UnitOffTier:])) <= 3 {
		return
	}
	h.deadHeroes = append(h.deadHeroes, deadHero{code: code, hero: heroSnapshot(u)})
}

// storeCarryOver is the NEXT MISSION store of 0x720CA0 case 2: 0x51FF00 every
// unit record with ranking > 3 (recno high to low), 0x4CDBC0 the heroes copied
// at their death, 0x4727B0 / 0x472B00 the id lists, gold B+0x734 -> P+0x38,
// total play ms B+0x740 -> P+0x3C, command points -> P+0x40, then
// the profile file write 0x4C8810, then DAT_00A58F95 = 1. Not modelled: the
// class-0xF ground item deletion of 0x51FF00 (the world is torn down next).
func (e *Engine) storeCarryOver() {
	fe := e.fe
	if fe == nil {
		return
	}
	if fe.carry == nil {
		fe.carry = newCarryOver()
	}
	c := fe.carry
	defer func() { c.avail = true }()
	pv := e.preview
	if pv == nil || pv.mission == nil || pv.mission.script == nil {
		return
	}
	sc := pv.mission.script
	ps := pv.play
	if ps != nil && ps.cb != nil {
		for _, cu := range ps.cb.units {
			ps.cb.syncRecord(cu)
		}
	}
	for n := sc.ents.Units.Slots(); n >= 1; n-- {
		u, ok := sc.ents.Units.Get(int32(n))
		if !ok || int32(binary.LittleEndian.Uint32(u.Raw[entities.UnitOffTier:])) <= 3 {
			continue
		}
		c.store(unitCode(sc, u), heroSnapshot(u))
	}
	for _, d := range sc.deadHeroes {
		c.store(d.code, d.hero)
	}
	c.prof.ListA = append([]uint16(nil), sc.UniqueGot...)
	c.prof.ListB = append([]uint16(nil), sc.ArmoryGot...) // 0x472B00 (0x720CA0)
	c.prof.Gold = int32(sc.State().Gold)
	if pv.hud != nil {
		if s := pv.hud.saveSess(sc, ps); s != nil {
			c.prof.PlayMs = int32(s.totalPlayMs(sc.Clock()))
		}
	}
	if ps != nil {
		c.prof.CommandPoints = int32(ps.cmd.Cur)
	}
	fe.writeProfileFile() // 0x720CA0 l.87: 0x4C8810
}

// cloneProfile copies the lists and the character table of a profile view.
func cloneProfile(v savecompat.ProfileView) savecompat.ProfileView {
	v.ListA = append([]uint16(nil), v.ListA...)
	v.ListB = append([]uint16(nil), v.ListB...)
	v.Characters = append([]savecompat.ProfileCharacter(nil), v.Characters...)
	return v
}
