package engine

import (
	"encoding/binary"
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// Constants of the auto-upgrade 0x4A95A0 (strength / dexterity are hud.go
// offStrength / offDexterity, setters 0x4FE6E0 / 0x4FE710).
const (
	skillLearnCap  = 10 // 0x4A95A0: a NEW_COMBO entry leaves the draw list at learned >= 10 (dis 0x4A98A8)
	upKindNewCombo = 9  // 0x531BA0 NEW_COMBO
)

// upIsCombo is 0x531ED0: kinds 8..0x10 pay from the combo points +0x12A,
// every other kind (1..7 and 0) from the attribute points +0x12C.
func upIsCombo(kind int) bool { return kind >= 8 && kind <= 0x10 }

// cAtoi is C atoi on an UPITEM field (0x7B15CB): leading white space, an
// optional sign, then digits.
func cAtoi(s string) int { return atoiC(strings.TrimLeft(s, " \t\n\v\f\r")) }

func rdU16i(b []byte, off int) int16 { return int16(binary.LittleEndian.Uint16(b[off:])) }
func wrU16i(b []byte, off int, v int16) {
	binary.LittleEndian.PutUint16(b[off:], uint16(v))
}
func rdI32r(b []byte, off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
func wrI32r(b []byte, off int, v int32) {
	binary.LittleEndian.PutUint32(b[off:], uint32(v))
}

// recMaxHP is 0x523320 on the record: max HP +0x13D plus the equipment bonus
// 0x497E10(1) when the unit has an equipment object (+0x1C1).
func (h *unitsHost) recMaxHP(u *entities.Unit) int32 {
	u.SyncFromRaw()
	return rdI32r(u.Raw[:], entities.UnitOffBaseMaxHP) + int32(h.enhBonus(u, rules.EnhMaxHP))
}

// recSetHP is 0x4FE510 on the record: HP +0x135 = clamp(v, 0, 0x523320())
// (0x590AA0); at 0 with lives (+0x120) one life is spent, HP is refilled and
// the mirror +0x139 takes it.
func (h *unitsHost) recSetHP(u *entities.Unit, v int32) {
	m := h.recMaxHP(u)
	b := u.Raw[:]
	switch {
	case v < 0:
		v = 0
	case v > m:
		v = m
	}
	wrI32r(b, entities.UnitOffHP, v)
	if v == 0 && rdI32r(b, entities.UnitOffStateFlag) != 0 {
		wrI32r(b, entities.UnitOffStateFlag, rdI32r(b, entities.UnitOffStateFlag)-1)
		wrI32r(b, entities.UnitOffHP, m)
		wrI32r(b, entities.UnitOffHPMirror, m)
	}
	u.SyncFromRaw()
}

// recRaiseMaxHP is 0x45B720: max HP +0x13D = v; a raise adds the delta to
// the current HP through 0x4FE510.
func (h *unitsHost) recRaiseMaxHP(u *entities.Unit, v int32) {
	b := u.Raw[:]
	old := rdI32r(b, entities.UnitOffBaseMaxHP)
	wrI32r(b, entities.UnitOffBaseMaxHP, v)
	u.SyncFromRaw()
	if old < v {
		h.recSetHP(u, rdI32r(b, entities.UnitOffHP)+(v-old))
	}
}

// applyUpgradeRow is 0x4949F0 for entry e: when the row's cost (UPITEM
// +0x5B) is covered by the pool of its kind (+0x12A combo kinds, +0x12C the
// rest) and taken < slots (0x5315A0: taken++), the cost is paid and the
// attribute kinds apply v = atoi(Para1, UPITEM +0x46): STRENGTH +0x155 += v
// and max HP += v*STR_HP; DEXTERITY +0x157 += v; DEFENSE +0x159 += v and max
// HP += v*DEF_HP; LEADERSHIP +0x15B += v; HIT_POINT max HP += v, HP =
// 0x523320() through 0x4FE510 and the mirror +0x139 = 0x523320(). Other
// kinds (ENERGY_POINT 7 and the combo kinds) only pay and take [C: dq
// 0x4949F0; STR_HP / DEF_HP are the i16 DAT_00A3CC1C / DAT_00A3CCBA read
// with movswl, dis 0x494B46].
func (h *unitsHost) applyUpgradeRow(u *entities.Unit, e *entities.SkillEntry, row resources.UpItemRow) {
	b := u.Raw[:]
	kind := upKind(row.Type)
	pool := entities.UnitOffXPPoints
	if upIsCombo(kind) {
		pool = entities.UnitOffComboPoints
	}
	cost := int16(row.Cost)
	if cost > rdU16i(b, pool) || e.Taken >= e.Slots {
		return
	}
	e.Taken++
	wrU16i(b, pool, rdU16i(b, pool)-cost)
	v := int32(cAtoi(row.Para1))
	maxHP := func() int32 { return rdI32r(b, entities.UnitOffBaseMaxHP) }
	switch kind {
	case 1:
		wrU16i(b, offStrength, rdU16i(b, offStrength)+int16(v))
		h.recRaiseMaxHP(u, maxHP()+v*int32(h.strHP))
	case 2:
		wrU16i(b, offDexterity, rdU16i(b, offDexterity)+int16(v))
	case 3:
		wrU16i(b, entities.UnitOffDefense, rdU16i(b, entities.UnitOffDefense)+int16(v))
		h.recRaiseMaxHP(u, maxHP()+v*int32(h.defHP))
	case 5:
		wrU16i(b, entities.UnitOffLeadership, rdU16i(b, entities.UnitOffLeadership)+int16(v))
	case 6:
		h.recRaiseMaxHP(u, maxHP()+v)
		h.recSetHP(u, h.recMaxHP(u))
		wrI32r(b, entities.UnitOffHPMirror, h.recMaxHP(u))
	}
	u.SyncFromRaw()
}

// autoUpgrade is 0x4A95A0 (the troop auto-upgrade the garrison spawner
// 0x467590 runs for ranking +0x104 < 4) on the unit's own skill table
// (+0x1AA) [C: dq 0x4A95A0, dis 0x4A95A0-0x4A990E]:
//
//  1. Entries i = count down to 1. An entry with taken < slots runs
//     0x4949F0 (slots - taken) times; a combo kind stops when +0x12A <
//     cost and applies only when its prerequisite (UPITEM +0x5D) is empty
//     or some entry with taken != 0 has that Para1 code (+0x46, stricmp
//     0x7C07B0); any other kind stops when +0x12C < cost. An entry with
//     taken >= slots, of kind NEW_COMBO (9) and learned < 10 joins the draw
//     list (descending index order). After each entry the walk ends when
//     both pools are < 1.
//  2. n = +0x12A; while n >= 1 and the list count c != 0: r = rand(c) on the
//     gameplay generator (ECX = 0xA45FA8, dis 0x4A981F); the first c list
//     slots are scanned and the r-th non-zero one gets learned++ and +0x12A
//     -1; at learned >= 10 the slot is zeroed and c-1 (the list is not
//     compacted, so the scan bound c can leave a later live slot out of
//     reach: then that draw spends nothing); n-1.
//
// rnd is the gameplay generator (0..n-1); nil (no session generator) skips
// the draws. Without the UPITEM table the record is left unchanged.
func (h *unitsHost) autoUpgrade(u *entities.Unit, rnd func(int) int) {
	if u == nil {
		return
	}
	if h.std == nil && !h.stdTry && h.fsys != nil {
		h.stdTry = true
		h.std, _ = resources.LoadSTDSet(h.fsys)
	}
	if h.std == nil {
		return
	}
	rows := h.std.UpItem
	st := unitSkills(u)
	b := u.Raw[:]
	// 0x50D240 indexes UPITEM by the 1-based item; entries only hold items
	// resolved from that table (ResolveUpRows, AddSlot ignores 0).
	row := func(item int) (resources.UpItemRow, bool) {
		if item < 1 || item > len(rows) {
			return resources.UpItemRow{}, false
		}
		return rows[item-1], true
	}
	var list []int
	for i := len(st.Entries); i > 0; i-- {
		e := &st.Entries[i-1]
		def, ok := row(e.Item)
		if ok {
			kind := upKind(def.Type)
			if e.Taken < e.Slots {
				for t := e.Taken; t < e.Slots; t++ {
					if upIsCombo(kind) {
						if rdU16i(b, entities.UnitOffComboPoints) < int16(def.Cost) {
							break
						}
						req := strings.TrimSpace(def.Require)
						met := false
						for k := range st.Entries {
							e2 := st.Entries[k]
							d2, ok2 := row(e2.Item)
							if req == "" || (e2.Taken != 0 && ok2 && strings.EqualFold(strings.TrimSpace(d2.Para1), req)) {
								met = true
							}
						}
						if met {
							h.applyUpgradeRow(u, e, def)
						}
					} else {
						if rdU16i(b, entities.UnitOffXPPoints) < int16(def.Cost) {
							break
						}
						h.applyUpgradeRow(u, e, def)
					}
				}
			} else if kind == upKindNewCombo && e.Learned < skillLearnCap {
				list = append(list, i)
			}
		}
		if rdU16i(b, entities.UnitOffXPPoints) < 1 && rdU16i(b, entities.UnitOffComboPoints) < 1 {
			break
		}
	}
	c := len(list)
	for n := int(rdU16i(b, entities.UnitOffComboPoints)); n >= 1 && c != 0 && rnd != nil; n-- {
		r := rnd(c)
		for j := 0; j < c; j++ {
			if r == 0 && list[j] != 0 {
				e := &st.Entries[list[j]-1]
				e.Learned++
				wrU16i(b, entities.UnitOffComboPoints, rdU16i(b, entities.UnitOffComboPoints)-1)
				if e.Learned >= skillLearnCap {
					list[j] = 0
					c--
				}
				break
			}
			if list[j] != 0 {
				r--
			}
		}
	}
	storeUnitSkills(u, st)
	u.SyncFromRaw()
}
