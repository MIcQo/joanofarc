package engine

import (
	"encoding/binary"
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// M9 tranche T2: the kill handler 0x7C6240 (Unit::OnDeath(victim, killer)),
// team XP sharing 0x5229A0, the morale ripple and the corpse lifetime
// [C: docs/ghidra/i14-kill-handler.md G1, G2].

const (
	// corpseLifeMs is 1000 / |0.1| ms: a dead unit is deleted once the fade
	// stamp (+0x38) is older than this [C i14 G2].
	corpseLifeMs = 10000
	// hitComboResetMs: the HUD widget 0x702740 zeroes DAT_00A5BA62 after this
	// long without a new landed hit [C i14 section 0.3].
	hitComboResetMs = 2000

	// Unit record offsets used by the handler [C i14].
	unitOff10C       = 0x10C // int: skip-rule flag (game type 2)
	unitOffKillScore = 0x1AE // i16: weighted kill score
	unitOffKills     = 0x1B0 // i16: total kills
	unitOffEliteKill = 0x1B2 // i16: kills of tier >= 3
	unitOffTeamLoss  = 0x1B9 // i16: leader's team losses
	unitOffTeamKills = 0x1BB // i16: leader's team kills
	unitOffTreasure  = 0x1C5 // i16: treasure item id
	unitOffTreasureV = 0x1C7 // i16: treasure variant
	unitOffNoDelete  = 0x114 // i32: -2 = corpse is never removed

	// minKillXP is _DAT_009CFC20 (10.0): the smallest award.
	minKillXP = 10
)

// killConsts are the GAMEPLAY.RES values the handler reads.
type killConsts struct {
	CritExp, MorChT, MemExp, LdExp float32
	CBonusL, EBonusL, MBonusL      int
	EPNor, EPCap, EPGen            int
	CriDiff, CriTime               int // CRI_DIFF / CRI_TIME of the CRITICAL armer (critical_armer.go)
}

func killConstsOf(gp *resources.GameplayConfig) killConsts {
	return killConsts{
		CritExp: gp.CritExp, MorChT: gp.MorChT, MemExp: gp.MemExp, LdExp: gp.LdExp,
		CBonusL: gp.CBonusL, EBonusL: gp.EBonusL, MBonusL: gp.MBonusL,
		EPNor: gp.EPNor, EPCap: gp.EPCap, EPGen: gp.EPGen,
		CriDiff: gp.CriDiff, CriTime: gp.CriTime,
	}
}

func rdI16(b []byte, off int) int { return int(int16(binary.LittleEndian.Uint16(b[off:]))) }

func addI16(b []byte, off, d int) {
	binary.LittleEndian.PutUint16(b[off:], uint16(int16(rdI16(b, off)+d)))
}

// record is the entity record of a combat unit (nil when it has none).
func (cb *combatSim) record(cu *cunit) *entities.Unit {
	if cu == nil || cb.ps == nil || cb.ps.mp == nil || cb.ps.mp.ents == nil {
		return nil
	}
	u, _ := cb.ps.mp.ents.Units.Get(int32(cu.rec))
	return u
}

// teamLeader is 0x44A660: the +0x33 list pointer is set.
func teamLeader(u *entities.Unit) bool {
	return u.Sub33 != nil || binary.LittleEndian.Uint32(u.Raw[entities.UnitOffSub33Ptr:]) != 0
}

// deadRec is 0x42D0E0 for a record that may not be drawn: HP < 1 and no extra
// life; an invalid record counts as dead.
func (cb *combatSim) deadRec(rec int) bool {
	if cu := cb.units[rec]; cu != nil {
		return cb.dead(rec)
	}
	u, ok := cb.ps.mp.ents.Units.Get(int32(rec))
	return !ok || u.HP < 1
}

// rankWeight is 0x527DD0 (Ranking: 0,1,2 -> 1; 3 -> 2; 4,5 -> 3).
func rankWeight(r int) int {
	switch {
	case r <= 2 && r >= 0:
		return 1
	case r == 3:
		return 2
	case r == 4 || r == 5:
		return 3
	}
	return 0
}

// rankWeight2 is 0x527E60 (0,1,2 -> 1; 3 -> 2; 4 -> 4 for JOAN_OF_ARC else 3;
// 5 -> 0).
func rankWeight2(r int, code string) int {
	switch {
	case r >= 0 && r <= 2:
		return 1
	case r == 3:
		return 2
	case r == 4:
		if strings.EqualFold(code, "JOAN_OF_ARC") {
			return 4
		}
		return 3
	}
	return 0
}

// noteHeroHit counts one landed melee hit of the controlled hero (the
// DAT_00A5BA62 hit-combo counter, events 0x400 and 1 of 0x75D540).
func (cb *combatSim) noteHeroHit(a *cunit) {
	if a.hero {
		cb.hitCombo++
		cb.hitComboAt = cb.clock
	}
}

// killXP is the XP formula of 0x7C6E39..0x7C6F70.
func (cb *combatSim) killXP(v, k *cunit, vLevel, kLevel int, crit bool) int {
	m := float32(1)
	if crit {
		m = cb.kc.CritExp
	}
	if vLevel < kLevel {
		m *= 1 / float32(int64(1)<<(uint(kLevel-vLevel)&31))
	}
	if k.hero && !(cb.ps.rts != nil && cb.ps.rts.Active) && cb.kc.CBonusL > 0 {
		n := min(cb.hitCombo/cb.kc.CBonusL, cb.kc.MBonusL)
		m *= float32(cb.kc.EBonusL)*0.01*float32(n) + 1
	}
	x := float32(v.exp*vLevel) * m
	if x <= minKillXP {
		return minKillXP
	}
	return int(x)
}

// awardXP is 0x5229A0 (propagating part): a plain member passes LD_EXP of the
// award to its leader, a leader splits MEM_EXP of it between the members
// (integer division by the list count, dead or invalid members skipped); the
// recipient itself always gets the full amount. Siege killers get nothing.
func (cb *combatSim) awardXP(rec, xp int, propagate bool) {
	if cb.gameType == 2 {
		return
	}
	if cu := cb.units[rec]; cu != nil && cu.class == 8 {
		return
	}
	ur, ok := cb.ps.mp.ents.Units.Get(int32(rec))
	if !ok {
		return
	}
	if propagate {
		if !teamLeader(ur) {
			l := rdI16(ur.Raw[:], entities.UnitOffLeader)
			if l != 0 && l != rec && !cb.deadRec(l) {
				cb.awardXP(l, int(float32(xp)*cb.kc.LdExp), false)
			}
		} else if sub := ur.Sub33; sub != nil { // [H] list layout: count at +2, i16 recnos from +3
			count := int(sub[2])
			share := int(float32(xp) * cb.kc.MemExp)
			for i := 0; i < count && 3+2*i+2 <= len(sub); i++ {
				m := rdI16(sub[:], 3+2*i)
				if m != 0 && !cb.deadRec(m) {
					cb.awardXP(m, share/count, false)
				}
			}
		}
	}
	if cb.grantXP != nil {
		cb.grantXP(rec, xp)
		return
	}
	ur.XP += int32(xp) // no script host: XP only, no level-up or command points
	ur.SyncToRaw()
}

// onDeath is Unit::OnDeath(this = victim, killer) 0x7C6240: rewards, counters,
// morale ripple, the crew and summon cascades, treasure, the death voice, the
// JOAN swap request and the corpse stamp. It does not play DIE (see die) and
// does not delete the unit. Runs once per victim. Nation strength is not
// ported.
func (cb *combatSim) onDeath(v, k *cunit) {
	if v == nil || v.died {
		return
	}
	vr, kr := cb.record(v), cb.record(k)
	if cb.gameType == 2 && vr != nil && kr != nil &&
		int32(binary.LittleEndian.Uint32(vr.Raw[unitOff10C:])) == 1 &&
		binary.LittleEndian.Uint32(kr.Raw[unitOff10C:]) != 0 {
		return
	}
	v.died, v.diedAt = true, cb.clock
	if k != nil && kr != nil && vr != nil {
		cb.rewardKiller(v, k, vr, kr)
		cb.moraleRipple(v, k, vr, kr)
	}
	if vr != nil {
		cb.releaseCrewSlot(v, vr)
		cb.crewCascade(v, vr, k)
		cb.summonCascade(v, vr, k)
	}
	if vr != nil && cb.gameType != 2 {
		if id := rdI16(vr.Raw[:], unitOffTreasure); id != 0 && cb.dropTreasure != nil {
			cb.dropTreasure(v, id, rdI16(vr.Raw[:], unitOffTreasureV), cb.pos(v))
		}
	}
	if vr != nil {
		cb.deathSound(v, vr)
	}
	// 0x7C6240: the dead main character that is not JOAN_OF_ARC hands the
	// control to another hero (0x432300(0)).
	if v.hero && !strings.EqualFold(v.code, "JOAN_OF_ARC") {
		cb.SwapRequests++
		if cb.switchHero != nil {
			cb.switchHero(v)
		}
	}
	if cb.cancelOrders != nil {
		cb.cancelOrders(v.rec) // 0x528300(V): the current order is cancelled
	}
}

// Attach-state fields of a crew unit and the cart / summon link
// (+0x1F5 = host, host +0x1F9 = linked unit) [C i14 Q1.6].
const (
	unitOffLinkHost   = 0x1F5
	unitOffLinkTarget = 0x1F9
	unitOffAnimSpec   = 0x21D
)

// siegeKindRam is the Special kind (type +0x118) 0xB of the battering ram
// [H: i14 reads "0xB siege/engine class"].
const siegeKindRam = 11

// releaseCrewSlot frees the slot V held on its engine (the original reads the
// host from V +0x1C2/+0x1C4; the port keeps the crew link at +0x384/+0x388,
// where the attach built-ins write it [H]).
func (cb *combatSim) releaseCrewSlot(v *cunit, vr *entities.Unit) {
	w, i := rdI32(vr.Raw[:], unitOffAttEngine), rdI32(vr.Raw[:], unitOffAttIndex)
	if w == 0 || cb.ps.mp.script == nil {
		return
	}
	if arr := cb.ps.mp.script.Side().Attach[w]; arr != nil && i >= 0 && i < len(arr.Occ) && arr.Occ[i] == v.rec {
		arr.Occ[i], arr.Res[i] = 0, 0
	}
}

// crewCascade: the units crewing a dying engine are released (cached slot,
// attach link and pose cleared, orders cancelled, back to idle); on a
// battering ram the operators (slot role flag & 2) that are alive die with it.
func (cb *combatSim) crewCascade(v *cunit, vr *entities.Unit, killer *cunit) {
	sc := cb.ps.mp.script
	if sc == nil {
		return
	}
	arr := sc.Side().Attach[v.rec]
	if arr == nil {
		return
	}
	kind, roles := 0, []string(nil)
	if t, ok := sc.utypes.ByID(rdI16(vr.Raw[:], entities.UnitOffType)); ok {
		kind = specialKind(t.Def.Raw["special"])
		for _, ap := range t.Def.AttachPoints {
			roles = append(roles, ap.Usage)
		}
	}
	for i := range arr.Occ {
		c := arr.Occ[i]
		arr.Occ[i], arr.Res[i] = 0, 0
		cr, ok := cb.ps.mp.ents.Units.Get(int32(c))
		if c < 1 || !ok {
			continue
		}
		wrI32(cr.Raw[:], unitOffAttCache, -1)
		wrI32(cr.Raw[:], unitOffAttEngine, 0)
		wrI32(cr.Raw[:], unitOffAttIndex, 0)
		wrI32(cr.Raw[:], unitOffAnimSpec, 0)
		if cb.cancelOrders != nil {
			cb.cancelOrders(c)
		}
		cu := cb.units[c]
		if cu == nil {
			continue
		}
		if cb.alive(cu) {
			cb.toIdle(cu)
		}
		if kind == siegeKindRam && i < len(roles) && slotKind(roles[i])&2 != 0 && cb.alive(cu) {
			cu.flag, cu.hp = 0, 0 // 0x4FE510(0) and +0x120 = 0: the crew dies with it
			cb.syncRecord(cu)
			cb.onDeath(cu, killer)
			cb.die(cu)
		}
	}
}

// summonCascade: the unit linked at V +0x1F9 whose +0x1F5 names V dies with it
// (recursively); the link is cleared.
func (cb *combatSim) summonCascade(v *cunit, vr *entities.Unit, killer *cunit) {
	l := rdI32(vr.Raw[:], unitOffLinkTarget)
	if l < 1 {
		return
	}
	lr, ok := cb.ps.mp.ents.Units.Get(int32(l))
	if ok && rdI32(lr.Raw[:], unitOffLinkHost) == v.rec {
		wrI32(lr.Raw[:], unitOffLinkHost, 0)
		if lu := cb.units[l]; lu != nil && !lu.died {
			lu.flag, lu.hp = 0, 0
			cb.syncRecord(lu)
			cb.onDeath(lu, killer)
			cb.die(lu)
		}
	}
	wrI32(vr.Raw[:], unitOffLinkTarget, 0)
}

// voiceNames is 0x453DA0 for the tier >= 4 units: the hero type code to the
// voice name.
var voiceNames = map[string]string{
	"JOAN_OF_ARC": "_JOAN_", "JEAN_DE_METZ": "_METZ_", "LAHIRE": "_LAHIRE_", "CHARLIE7": "_CHARLES_",
	"ALENCON": "_ALENCON_", "ORLEAN": "_ORLEANS_", "ARTHUR_DE_RICHEMONT": "_RICHEMONT_",
}

// deathSound is item 1 of Q1.8: a tier >= 4 unit (not 1/-2 undying) plays
// "RTS_OTHER" + voice name + a rand(3) variant ("010", "110", "210") at its
// position. The variant roll uses the cosmetic stream, not the sim stream [H].
func (cb *combatSim) deathSound(v *cunit, vr *entities.Unit) {
	if v.tier < 4 {
		return
	}
	if u := int32(binary.LittleEndian.Uint32(vr.Raw[unitOffNoDelete:])); u == 1 || u == -2 {
		return
	}
	name, ok := voiceNames[strings.ToUpper(v.code)]
	if !ok {
		return
	}
	n := 0
	if cb.cosmetic != nil {
		n = int(cb.cosmetic.Range(3))
	}
	cb.ps.audio.playCodeAt("RTS_OTHER"+name+[...]string{"010", "110", "210"}[n], cb.pos(v))
}

func (cb *combatSim) rewardKiller(v, k *cunit, vr, kr *entities.Unit) {
	vl, kl := max(entities.UnitLevel(vr), 1), max(entities.UnitLevel(kr), 1) // [H] unset level reads as 1
	hp0, ep0 := kr.HP, kr.Energy
	cb.awardXP(k.rec, cb.killXP(v, k, vl, kl, kr.Raw[entities.UnitOffCritFlag] != 0), true)
	// Level-ups may have changed the record: keep the combat copy in step,
	// including the level-up heal (syncRecord would overwrite it) [C i14].
	cb.refreshStats(k)
	if kr.HP != hp0 {
		k.hp = int(kr.HP)
	}
	if kr.Energy != ep0 {
		k.ep = int(kr.Energy)
	}
	tier := v.tier
	ep := cb.kc.EPNor
	switch {
	case tier == 3:
		ep = cb.kc.EPCap
	case tier >= 4:
		ep = cb.kc.EPGen
	}
	k.ep = max(0, min(k.ep+ep, cb.effMaxE(k))) // 0x4FE5D0
	score := 1
	if tier >= 3 {
		score = 10
	}
	addI16(kr.Raw[:], unitOffKillScore, score)
	addI16(kr.Raw[:], unitOffKills, 1)
	if tier >= 3 {
		addI16(kr.Raw[:], unitOffEliteKill, 1)
	}
	if !teamLeader(kr) {
		if l, ok := cb.ps.mp.ents.Units.Get(int32(rdI16(kr.Raw[:], entities.UnitOffLeader))); ok {
			addI16(l.Raw[:], unitOffTeamKills, 1)
		}
	}
	if !teamLeader(vr) {
		if l, ok := cb.ps.mp.ents.Units.Get(int32(rdI16(vr.Raw[:], entities.UnitOffLeader))); ok {
			addI16(l.Raw[:], unitOffTeamLoss, 1)
		}
	}
	cb.syncRecord(k)
}

// moraleRipple is 0x7C6FD2..0x7C7147: every unit of the killer's team and
// group gains d morale, else every unit of the victim's team and group loses
// d, d = max(1, (w(V)+w2(K)) * MOR_CH_T), truncated per unit. No radius. Only
// drawn units are visited [H]; leader MORALE_DROP/BASE equipment is not
// consulted (no equipment in the combat sim) [H].
func (cb *combatSim) moraleRipple(v, k *cunit, vr, kr *entities.Unit) {
	s := rankWeight(v.ranking) + rankWeight2(k.ranking, k.code)
	d := max(1, float32(s)*cb.kc.MorChT)
	kTeam, vTeam := kr.NationID, vr.NationID
	kGrp := rdI16(kr.Raw[:], entities.UnitOffTeam)
	vGrp := rdI16(vr.Raw[:], entities.UnitOffTeam)
	for _, rec := range cb.order {
		u := cb.units[rec]
		ur := cb.record(u)
		if ur == nil {
			continue
		}
		grp := rdI16(ur.Raw[:], entities.UnitOffTeam)
		next := 0
		switch {
		case kTeam != 0 && ur.NationID == kTeam:
			if kGrp == 0 || grp != kGrp {
				continue
			}
			next = int(float32(u.morale) + d)
		case vTeam != 0 && ur.NationID == vTeam:
			if vGrp == 0 || grp != vGrp {
				continue
			}
			next = int(float32(u.morale) - d)
		default:
			continue
		}
		cb.setMorale(u, ur, next)
		cb.syncRecord(u)
	}
}

// corpseProtected: heroes (the controlled slot has +0x102 == 0) and units with
// +0x114 == -2 are never removed.
func (cb *combatSim) corpseProtected(cu *cunit) bool {
	if cu.hero || cu.act == nil {
		return true
	}
	if r := cb.record(cu); r != nil && int32(binary.LittleEndian.Uint32(r.Raw[unitOffNoDelete:])) == -2 {
		return true
	}
	return false
}

// corpseFadeAlpha is the per-frame fade of 0x5AB6E0 for a dead unit (rate
// -0.1, start alpha 255): a = 255 + ftol(t/1000 * 255 * -0.1), below 1 -> 0,
// clamped to a byte [C i23 section 8]. 255 at death, 128 at 5 s, 0 at 10 s.
func corpseFadeAlpha(tMs uint32) int {
	d := int(float32(tMs) / 1000 * 255 * float32(-0.1)) // ftol truncates toward zero
	a := 255 + d
	if a < 1 {
		return 0
	}
	return min(a, 255)
}

// corpseAlpha is the draw alpha (0..255) of a unit: 255 for the living and
// for protected corpses (the main character gets no fade).
func (cb *combatSim) corpseAlpha(cu *cunit) int {
	if cu == nil || !cu.died || cb.corpseProtected(cu) {
		return 255
	}
	return corpseFadeAlpha(cb.clock - cu.diedAt)
}

// reapCorpses is the removal test of 0x51E280: dead (HP <= 0, no extra life)
// and older than corpseLifeMs. The check is against the death stamp, so the
// removal moment does not depend on the frame length beyond one frame.
func (cb *combatSim) reapCorpses() {
	var gone []*cunit
	for _, rec := range cb.order {
		cu := cb.units[rec]
		if cu.died && !cb.alive(cu) && !cb.corpseProtected(cu) && cb.clock-cu.diedAt > corpseLifeMs {
			gone = append(gone, cu)
		}
	}
	for _, cu := range gone {
		cb.leaveTeam(cu.rec)
		cb.ps.mp.ents.Units.Delete(int32(cu.rec)) // 0x51E1F0 -> 0x471530 free
		cb.ps.removeMissionActor(cu.act)
		cb.Reaped++
	}
}

// setMorale is 0x4FE8C0: a drop of a unit in a group whose leader carries
// equipment goes through the leader's MORALE_DROP / MORALE_BASE enhancers
// (0x497E10 0x13 / 0x12). A leader the combat sim does not draw counts as
// having no equipment [H].
func (cb *combatSim) setMorale(u *cunit, ur *entities.Unit, next int) {
	has, drop, base := false, 0, 0
	if next < u.morale && rdI16(ur.Raw[:], entities.UnitOffTeam) != 0 {
		lr := u.rec
		if !teamLeader(ur) {
			lr = rdI16(ur.Raw[:], entities.UnitOffLeader)
		}
		if l := cb.units[lr]; l != nil && cb.equipment(l) != nil {
			has, drop, base = true, cb.guarded(l, rules.EnhMoraleDrop), cb.guarded(l, rules.EnhMoraleBase)
		}
	}
	u.morale = entities.SetMorale(u.morale, next, has, drop, base)
}

// leaveTeam is the leader bookkeeping of the record removal (0x5288F0 via
// 0x42FCB0, i14 G2 / i16 Q3.1): a member leaves its leader's list (count
// drops, later entries shift down) and the formation is re-dealt; a leader
// that is removed releases every member (leader and team fields cleared) so
// a recycled recno never inherits a slot.
func (cb *combatSim) leaveTeam(rec int) {
	vr, ok := cb.ps.mp.ents.Units.Get(int32(rec))
	if !ok {
		return
	}
	if vr.Sub33 != nil { // disband (0x42DD70): every member leaves
		sub := vr.Sub33[:]
		for _, m := range teamList(sub) {
			if mr, ok := cb.ps.mp.ents.Units.Get(int32(m)); ok && m != rec {
				binary.LittleEndian.PutUint16(mr.Raw[entities.UnitOffLeader:], 0)
				binary.LittleEndian.PutUint16(mr.Raw[entities.UnitOffTeam:], 0)
			}
		}
		sub[teamOffCount] = 0
		return
	}
	l := rdI16(vr.Raw[:], entities.UnitOffLeader)
	lr, ok := cb.ps.mp.ents.Units.Get(int32(l))
	if !ok || l == rec || lr.Sub33 == nil {
		return
	}
	sub := lr.Sub33[:]
	n := int(int8(sub[teamOffCount]))
	for i := 0; i < n && 3+2*i+2 <= len(sub); i++ {
		if int(int16(binary.LittleEndian.Uint16(sub[3+2*i:]))) != rec {
			continue
		}
		for j := i; j+1 < n && 3+2*j+4 <= len(sub); j++ {
			copy(sub[3+2*j:3+2*j+2], sub[3+2*(j+1):3+2*(j+1)+2])
		}
		if 3+2*(n-1)+2 <= len(sub) {
			binary.LittleEndian.PutUint16(sub[3+2*(n-1):], 0)
		}
		sub[teamOffCount] = byte(n - 1)
		break
	}
	binary.LittleEndian.PutUint16(vr.Raw[entities.UnitOffLeader:], 0)
	binary.LittleEndian.PutUint16(vr.Raw[entities.UnitOffTeam:], 0)
	if cb.ps.ai != nil {
		cb.ps.ai.updateFormation(l, true) // 0x5288F0 ends in 0x4FA0F0(1,1)
	}
}
