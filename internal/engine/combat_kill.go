package engine

import (
	"encoding/binary"
	"math"
	"strings"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
	"joanofarc/internal/ui"
)

// M9 tranche T2: the kill handler 0x7C6240 (Unit::OnDeath(victim, killer)),
// team XP sharing 0x5229A0, the morale ripple and the corpse lifetime
// [C: docs/ghidra/i14-kill-handler.md G1, G2].

const (
	// corpseLifeMs is 1000 / |0.1| ms: a dead unit is deleted once the fade
	// stamp (+0x38) is older than this [C i14 G2].
	corpseLifeMs = 10000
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
// DAT_00A5BA62 hit-combo counter, events 0x400 and 1 of 0x75D540) and opens
// the combo widget from the second hit (0x7036F0) [C i58 Q2]. Only the widget
// resets the counter (stepCombo).
func (cb *combatSim) noteHeroHit(a *cunit) {
	if a.rec == cb.hero {
		cb.hitCombo++
		cb.combo.Hit(cb.hitCombo, cb.clock)
		if cb.ps != nil {
			cb.ps.critical().meleeHit = true // 0x509950 runs: critTally follows its HP write
		}
	}
}

// critTally is the tail of the melee damage function 0x509950 (dis
// 0x509C6F..0x509CD1), right after its HP write 0x4FE510 [C: i38 2.7]: when
// the attacker is the controlled hero (*attacker == DAT_00A5B9E8) and its
// critical flag +0x1B4 is set, the critical-attack counter +0x1B5 goes up;
// when in addition the victim's HP +0x135 and Life +0x120 are both 0 after
// the write, the cue CRITKILL plays (0x492C40, 2D like CRITATT), the call
// 0x509D70 raises the critical-kill banner byte (criticalStrip.killBanner)
// and the critical-kill counter +0x1B7 goes up. 0x509950 is the only writer
// of the two counters and its only caller is the melee hit 0x5048B0: shots
// (0x5051E0 -> 0x509E90) and the 0x4000 damage path (0x505650) do not
// count. The F1 card reads both counters (hud.go).
func (cb *combatSim) critTally(a, v *cunit) {
	if a == nil || v == nil || a.rec != cb.hero {
		return
	}
	r := cb.record(a)
	if r == nil || r.Raw[entities.UnitOffCritFlag] == 0 {
		return
	}
	r.CritCount++
	binary.LittleEndian.PutUint16(r.Raw[entities.UnitOffCritCount:], uint16(r.CritCount))
	if v.hp != 0 || v.flag != 0 {
		return
	}
	cb.ps.audio.playCode("CRITKILL")
	cb.ps.critical().killBanner = true // 0x509D70 (dis 0x509CB6, ECX = 0xA4F820): +0x1B = 1
	r.CritKills++
	binary.LittleEndian.PutUint16(r.Raw[entities.UnitOffCritKills:], uint16(r.CritKills))
}

// stepCombo runs the hit-combo widget 0x702740 on the game clock: it zeroes
// the counter 2000 ms after the last increase it saw, and in RTS mode
// (with the original's quirk of staying dead until the mission reloads).
func (cb *combatSim) stepCombo() {
	rts := cb.ps != nil && cb.ps.rts != nil && cb.ps.rts.Active
	cb.combo.Step(cb.clock, rts, &cb.hitCombo)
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
		} else if sub := ur.Sub33; sub != nil { // [C: 0x5229A0 l.29-44] list layout: count at +2, i16 recnos from +3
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
//
// It reports whether the death presentation follows (the caller's DIE
// request): false for the game type 2 exemption and for the undying hold.
func (cb *combatSim) onDeath(v, k *cunit) bool {
	if v == nil || v.died {
		return false
	}
	vr, kr := cb.record(v), cb.record(k)
	if cb.gameType == 2 && vr != nil && kr != nil &&
		int32(binary.LittleEndian.Uint32(vr.Raw[unitOff10C:])) == 1 &&
		binary.LittleEndian.Uint32(kr.Raw[unitOff10C:]) != 0 {
		return false
	}
	v.died, v.diedAt = true, cb.clock
	// 0x7C6240 l.98-104: a bribed killer (+0x2EB == 2) of a unit whose nation
	// is named "English" counts B+0x221 (get_bribed_enemy_kill_count) [C i63
	// Q3.5; S: the port's nation 1 is the English record (nationSlots)].
	if kr != nil && vr != nil && rdI16(kr.Raw[:], unitOffBribeFlag) == 2 && vr.NationID != 0 &&
		int(vr.NationID) == nationSlots["ENGLISH"] && cb.ps != nil && cb.ps.mp != nil && cb.ps.mp.script != nil {
		side := cb.ps.mp.script.Side()
		side.Set("bribed_kills", side.Get("bribed_kills")+1)
	}
	if vr != nil {
		cb.missionDrop(v, vr) // 0x7C6240 l.106-152, then 0x4CDA10
	}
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
	if vr != nil && rdI32(vr.Raw[:], unitOffNoDelete) == 1 {
		cb.undyingHold(v, vr)
		return false
	}
	cb.siegeWreck(v)
	cb.deathImpulse(v, k)
	dropLabel(vr)           // 0x7C6240 l.570-575: the label object +0x31D is deleted
	cb.citizenKilled(v, vr) // 0x7C6240 dis 0x7C7A52..0x7C7A9A, 0x64F320 dis 0x65024C..0x650294
	return true
}

// citizenKilled is the tail of 0x7C6240 (dis 0x7C7A52..0x7C7A9A) and
// 0x64F320 (dis 0x65024C..0x650294): when a CITIZEN (type +2 == 0,
// rules.ClassCitizen) dies and is not hostile to the controlled hero
// (0x5094D0(victim, DAT_00A5B9E8) == 0), DAT_00A5918D (CitizenKilled)
// increments, and if type +0x117 (Sex) == 'F' (0x46), DAT_00A59199
// (FCitizenKilled) also increments.
func (cb *combatSim) citizenKilled(v *cunit, vr *entities.Unit) {
	if v == nil || vr == nil || v.class != rules.ClassCitizen {
		return
	}
	if cb.ps == nil || cb.ps.mp == nil || cb.ps.mp.script == nil {
		return
	}
	hero := cb.units[cb.hero]
	if hero != nil && cb.hostile(v, hero) {
		return
	}
	sc := cb.ps.mp.script
	ws := sc.State()
	ws.CitizenKilled++
	if t, ok := sc.utypes.ByID(rdI16(vr.Raw[:], entities.UnitOffType)); ok {
		if sex := strings.TrimSpace(t.Def.Raw["sex"]); len(sex) > 0 && sex[0] == 'F' {
			ws.Misc.FCitizenKilled++
		}
	}
}

// missionDrop is the ranking > 3 block of 0x7C6240 (l.106-152), run right
// after the bribe counter [C: i71 Q3b]: when the dead unit's ranking +0x104
// is above 3 and it has an equipment block, both inventory containers
// (equipment +0x16 and +0x1A) are walked from the last slot to the first;
// every used entry whose item class is MISSION (15) is dropped into the world
// by 0x512830 (dropBeside: 10 tries around the unit, the gameplay
// generator) and then every entry of that item type is removed from the
// container (0x458430(id, 0)). A dropped item whose unit has +0x114 of 1 or
// -2 gets its model hidden (0x42CF20(0)). Then, with or without equipment,
// 0x4CDA10 appends the copy of the unit to the battle-state list
// (noteDeadHero, kept for NEXT MISSION).
func (cb *combatSim) missionDrop(v *cunit, vr *entities.Unit) {
	if rdI32(vr.Raw[:], entities.UnitOffTier) <= 3 {
		return
	}
	if eq := vr.Equipment; eq != nil && cb.items != nil {
		hide := rdI32(vr.Raw[:], unitOffNoDelete)
		for _, ci := range [2]int{1, 2} { // +0x16, +0x1A
			c := eq.Containers[ci]
			if c == nil {
				continue
			}
			for i := c.Items.Slots(); i >= 1; i-- {
				rec, ok := c.Items.Get(int32(i))
				if !ok {
					continue
				}
				e := decodeEntry(rec[:])
				d, ok := cb.items.ByID(e.ID)
				if !ok || ui.ItemClassID(d.ItemClass) != ui.ItemClassMission {
					continue
				}
				if cb.ps != nil {
					if it, ok := cb.ps.dropBeside(v.rec, cb.pos(v), cb.heading(v), int(cb.nation(v)), e, cb.rng); ok && it != 0 && (hide == 1 || hide == -2) {
						if sc := cb.ps.mp.script; sc != nil {
							if fl, ok := sc.floor[int32(it)]; ok {
								fl.hidden = true
								sc.floor[int32(it)] = fl
							}
						}
					}
				}
				var same []int32
				c.Items.ForEachLive(func(r int32, x *[entities.ContainerItemRecSize]byte) {
					if decodeEntry(x[:]).ID == e.ID {
						same = append(same, r)
					}
				})
				for _, r := range same {
					c.Items.Delete(r)
				}
			}
		}
	}
	if cb.ps != nil && cb.ps.mp != nil && cb.ps.mp.script != nil {
		cb.ps.mp.script.noteDeadHero(v.code, vr) // 0x4CDA10
	}
}

// siegeWreck is the siege block of 0x7C6240 (l.468-484) on the normal death
// path, before the death launch and the DIE request [C: i71 Q3a]: a
// SIEGE_WEAPON (UnitClass 8) of the nation named "French" queues SMS row 15
// "The %1s has been destroyed." with the type Name (0x4DD980 -> 0x6E5700(text,
// 0, 0)); independently of the nation, Special CANNON, FAUCONNEAU, CROSSBOW,
// BOMBARD, TREBUCHET, BATTERING_RAM or AUTOBOW switches the unit to model
// variant 1 (0x511060(1): unit.res ModelLevel 1, the wreck model). The
// nation name test uses the port's nation slots (nationSlots, as the bribe
// counter above).
func (cb *combatSim) siegeWreck(v *cunit) {
	if v.class != rules.ClassSiege {
		return
	}
	if int(cb.nation(v)) == nationSlots["FRENCH"] && cb.ps != nil && cb.ps.mp != nil && cb.ps.mp.script != nil {
		ws := cb.ps.mp.script.State()
		ws.Notices = append(ws.Notices, gscript.SMSNotice{Row: ui.SMSDestroyed, Arg: v.name})
	}
	switch specialKind(v.special) {
	case 4, 5, 6, 9, 10, 11, 12:
		cb.swapModelVariant(v, 1)
	}
}

// undyingHold is the +0x114 == 1 branch of 0x7C6240 (l.459-467; +0x114 is
// written by set_unit_retreat 0x656210): the invincibility timer +0x1DD
// becomes 0x7FFFFFFF, HP is set to 1 (0x4FE510(1)), the unit's team object is
// dissolved (0x42DD70), it is given task 7 with the priority of its current
// task plus one (0x4E4520(7, (char)+0x2A9 + 1, 0, 0, 0, 0) through 0x527FB0)
// and the two words +0x114 / +0x116 become -1. The routine then returns: no
// impulse, no DIE request and no fade. The kill counters, rewards, cascades
// and the drop above have already run. 0x42DD70 also refreshes the nation unit
// lists (0x4B5E40, nation +0x1531 / +0x1539) for each released member and for
// the leader; gscript.DissolveTeam does that through the host
// (entities/nation_lists.go).
func (cb *combatSim) undyingHold(v *cunit, vr *entities.Unit) {
	v.died = false
	v.invinc = math.MaxInt32
	v.hp = min(1, cb.effMaxH(v))
	prio := int(int8(vr.Raw[unitOffTaskPrio])) + 1
	if cb.ps != nil && cb.ps.mp != nil && cb.ps.mp.script != nil && cb.ps.mp.script.unitsHost != nil {
		h := cb.ps.mp.script.unitsHost
		gscript.DissolveTeam(h, v.rec)
		h.GiveTask(v.rec, ai.TaskIdle, [5]int{int(int8(prio)), 0, 0, 0, 0}, false)
	}
	wrI32(vr.Raw[:], unitOffNoDelete, -1)
	cb.syncRecord(v)
}

// deathKnock is the force the death routine staged for the DIE request.
type deathKnock struct {
	dir   [2]float32
	f, vf float32
}

// deathImpulse is the launch of the normal death path of 0x7C6240 (l.409-424,
// l.486-501; dis 0x7C7157-0x7C7218): the direction is the killer's heading
// minus 0x505960(K, V), as a byte angle (0x5762C0), and the force is
// (cos * F, sin * F, V) with F = 3000 and V = 500 or, when the killer has an
// action list and its current action row (+0x0A) names a hit script (row
// +0x72), that script's AttackForce (+0x4C) and VerticalAttackForce (+0x50).
// A victim in H_DROP (0x4E) gets three times the vector; a victim in THROWN
// (0x3B) gets none. The slot is filled by 0x6B11A0(vec, clock, 100). The
// force is staged here, where the victim's action is still the one it died
// in, and die applies it.
func (cb *combatSim) deathImpulse(v, k *cunit) {
	v.deathKnock = nil
	if k == nil || v.action == 0x3B || !k.hero && k.act == nil || !v.hero && v.act == nil {
		// 0x7C6240 l.496-500 launches only a victim that has an actor
		// (+0x2F5) with a body (+0x5C) and is not THROWN; in the port an
		// actor always has its body. The killer supplies the heading, which
		// the port reads from its actor.
		return
	}
	f, vf := float32(3000), float32(500)
	if hit := cb.currentHit(k); hit != nil {
		f, vf = float32(int(hit.AttackForce)), float32(int(hit.VerticalAttackForce))
	}
	if v.action == 0x4E {
		f, vf = f*3, vf*3
	}
	b := knockByteAngle(cb.heading(k) - cb.relAngle(k, v))
	v.deathKnock = &deathKnock{dir: [2]float32{byteCos(b), byteSin(b)}, f: f, vf: vf}
}

// currentHit is the hit script of the unit's current action row (action list
// +0x2F1, row index +0x0A, row +0x72): the swing's row while one runs, else
// the row of the clip the unit plays. Nil when the row has no script.
func (cb *combatSim) currentHit(u *cunit) *animation.HitScript {
	if u.sw != nil {
		return u.sw.hit
	}
	if u.char == nil || u.char.Actions == nil || u.anim == nil {
		return nil
	}
	lib, clip, ok := u.anim.Clip()
	if !ok {
		return nil
	}
	for _, a := range u.char.Actions.Actions {
		if a.HasClip && a.Library == lib && a.Clip == clip {
			return a.Hit
		}
	}
	return nil
}

// Attach-state fields of a crew unit and the cart / summon link
// (+0x1F5 = host, host +0x1F9 = linked unit) [C i14 Q1.6].
const (
	unitOffLinkHost   = 0x1F5
	unitOffLinkTarget = 0x1F9
	unitOffAnimSpec   = 0x21D
)

// siegeKindRam is the Special kind (type +0x118) 0xB of the battering ram
// (0x7C6240 dis 0x7C6762: movswl 0x118, cmpl $0xb).
const siegeKindRam = 11

// releaseCrewSlot frees the slot V held on its engine: host V +0x384, index
// V +0x388 (dis 0x7C657C..0x7C6623; the decompiler's "+0x1C2 / +0x1C4" are
// word-pointer offsets of the same fields); when host +0x378[index] is V both
// host arrays are zeroed at that index.
func (cb *combatSim) releaseCrewSlot(v *cunit, vr *entities.Unit) {
	w, i := rdI32(vr.Raw[:], unitOffAttEngine), rdI32(vr.Raw[:], unitOffAttIndex)
	if w == 0 || cb.ps.mp.script == nil {
		return
	}
	if arr := cb.ps.mp.script.Side().Attach[w]; arr != nil && i >= 0 && i < len(arr.Occ) && arr.Occ[i] == v.rec {
		arr.Occ[i], arr.Res[i] = 0, 0
	}
}

// crewCascade is the slot loop of the kill handler 0x7C6240 for a dying
// engine V (dis 0x7C6630..0x7C6C80): slots from the last (type +0x1AD - 1)
// down to 0; in each the unit reserved for the slot (V +0x37C[i]) is released
// first, then the seated unit (V +0x378[i]), both through cascadeCrew.
//
// The two branches differ in one place: for the reserved unit the +0x21D
// clear and the idle request 0x508B90(0, 1) address that unit (dis 0x7C6747:
// -0x3C(%ebp)), for the seated unit they address the killer's record (dis
// 0x7C6A5D..0x7C6A70: -0x8(%ebp), the 0x41B3C0(killer) of the function
// entry), so the seated unit keeps its crew pose +0x21D and its action, and
// the killer returns to idle. Both branches end by zeroing V +0x37C[i]; the
// original never zeroes V +0x378[i]. [PORT] the port clears the occupant
// entry too: its slot arrays are keyed by recno and outlive the record.
func (cb *combatSim) crewCascade(v *cunit, vr *entities.Unit, killer *cunit) {
	sc := cb.ps.mp.script
	if sc == nil {
		return
	}
	arr := sc.Side().Attach[v.rec]
	if arr == nil {
		return
	}
	ram, roles := false, []string(nil)
	if t, ok := sc.utypes.ByID(rdI16(vr.Raw[:], entities.UnitOffType)); ok {
		ram = specialKind(t.Def.Raw["special"]) == siegeKindRam
		for _, ap := range t.Def.AttachPoints {
			roles = append(roles, ap.Usage)
		}
	}
	krec := 0
	if killer != nil {
		krec = killer.rec
	}
	for i := len(arr.Occ) - 1; i >= 0; i-- {
		if i < len(arr.Res) {
			if c := arr.Res[i]; c != 0 {
				cb.cascadeCrew(c, i, c, ram, roles, killer)
			}
			arr.Res[i] = 0
		}
		if c := arr.Occ[i]; c != 0 {
			cb.cascadeCrew(c, i, krec, ram, roles, killer)
		}
		arr.Occ[i] = 0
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
			if cb.onDeath(lu, killer) {
				cb.die(lu)
			}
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

// deathSound is item 1 of Q1.8: a tier >= 4 unit (+0x104 > 3, not 1/-2
// undying) whose type has a voice name plays "RTS_OTHER" + voice name + a
// variant "010", "011" or "012" (DAT_009D7C58 / 009D7C70 / 009D0044) at its
// position. The variant is random(3) on the gameplay generator 0xA45FA8
// (0x590540), drawn after the name lookup (0x7C6240 l.430-444, i50).
func (cb *combatSim) deathSound(v *cunit, vr *entities.Unit) {
	if code, ok := cb.deathVoice(v, vr); ok {
		cb.ps.audio.playCodeAt(code, cb.pos(v))
	}
}

// deathVoiceSuffix is the variant table of 0x7C6240.
var deathVoiceSuffix = [...]string{"010", "011", "012"}

// deathVoice rolls the death voice of v (the one random(3) draw) and returns
// its sound code; false when v has none (no draw).
func (cb *combatSim) deathVoice(v *cunit, vr *entities.Unit) (string, bool) {
	if v.tier < 4 {
		return "", false
	}
	if u := int32(binary.LittleEndian.Uint32(vr.Raw[unitOffNoDelete:])); u == 1 || u == -2 {
		return "", false
	}
	name, ok := voiceNames[strings.ToUpper(v.code)]
	if !ok {
		return "", false
	}
	n := 0
	if cb.rng != nil {
		n = int(cb.rng.Range(3))
	}
	return "RTS_OTHER" + name + deathVoiceSuffix[n], true
}

func (cb *combatSim) rewardKiller(v, k *cunit, vr, kr *entities.Unit) {
	vl, kl := entities.UnitLevel(vr), entities.UnitLevel(kr) // raw (i16) +0x124, no clamp [C: dis 0x7C6E57-0x7C6F5D, i53]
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
// d, d = max(1, (w(V)+w2(K)) * MOR_CH_T), truncated per unit. No radius. The
// loop visits every unit record from the highest recno down (0x417AD0 count,
// 0x41B3F0), drawn or not, with no alive filter (0x7C6240 l.392-407, i50);
// a drawn unit changes its combat copy, any other its record.
func (cb *combatSim) moraleRipple(v, k *cunit, vr, kr *entities.Unit) {
	s := rankWeight(v.ranking) + rankWeight2(k.ranking, k.code)
	d := max(1, float32(s)*cb.kc.MorChT)
	kTeam, vTeam := kr.NationID, vr.NationID
	kGrp := rdI16(kr.Raw[:], entities.UnitOffTeam)
	vGrp := rdI16(vr.Raw[:], entities.UnitOffTeam)
	units := cb.ps.mp.ents.Units
	for rec := units.Slots(); rec >= 1; rec-- {
		ur, ok := units.Get(int32(rec))
		if !ok {
			continue
		}
		u := cb.units[rec]
		cur := int(ur.Morale)
		if u != nil {
			cur = u.morale
		}
		grp := rdI16(ur.Raw[:], entities.UnitOffTeam)
		next := 0
		switch {
		case kTeam != 0 && ur.NationID == kTeam:
			if kGrp == 0 || grp != kGrp {
				continue
			}
			next = int(float32(cur) + d)
		case vTeam != 0 && ur.NationID == vTeam:
			if vGrp == 0 || grp != vGrp {
				continue
			}
			next = int(float32(cur) - d)
		default:
			continue
		}
		m := cb.moraleAfter(rec, ur, cur, next)
		if u == nil {
			ur.Morale = int16(m)
			continue
		}
		u.morale = m
		cb.syncRecord(u)
	}
}

// setUnitDead is 0x656410 (set_unit_dead, builtin 121) [C i59 Q2]: the fade
// and cleanup half of the death routine plus HP 0, with no death clip, kill
// XP, counters, drop or death script event. Collision and shadow go off (the
// hero too); a non-hero restarts the corpse fade (diedAt = clock) and, when HP
// really reaches 0 (0x4FE510: an extra life is spent and HP refilled), is
// marked dead so reapCorpses removes it after corpseLifeMs. The weapon/shield
// item models fade with the body in the original; the port has no separate
// item-model fade [H]. False when the unit is unknown.
func (cb *combatSim) setUnitDead(rec int) bool {
	cu := cb.units[rec]
	if cu == nil {
		return false
	}
	cu.noColl, cu.noShadow = true, true
	if !cu.hero {
		cu.diedAt = cb.clock
	}
	if r := cb.record(cu); r != nil {
		dropLabel(r) // 0x656410 l.81-84
		cu.flag = int32(binary.LittleEndian.Uint32(r.Raw[entities.UnitOffStateFlag:]))
		cu.hp = 0
		if cu.flag != 0 {
			cu.flag--
			cu.hp = cb.effMaxH(cu)
			binary.LittleEndian.PutUint32(r.Raw[entities.UnitOffStateFlag:], uint32(cu.flag))
		}
	} else {
		cu.hp = 0
	}
	if !cb.alive(cu) {
		cu.died = true
	}
	cb.syncRecord(cu)
	return true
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

// heroMount reports a horse ridden by the controlled hero: 0x482930 copies
// the rider's +0x102 (0 for the hero) onto the mount, and 0x51E280 deletes
// only +0x102 != 0, so such a corpse fades but stays [C i55 Q2]. [PORT] the
// port's AI records do not all carry +0x102 = 1, so the rider link stands in
// for the copied flag.
func (cb *combatSim) heroMount(cu *cunit) bool {
	if cb.ps == nil || cb.ps.recno == 0 {
		return false
	}
	r := cb.record(cu)
	return r != nil && rdI16(r.Raw[:], unitOffRider) == int(cb.ps.recno)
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
		if cu.died && !cb.alive(cu) && !cb.corpseProtected(cu) && !cb.heroMount(cu) && cb.clock-cu.diedAt > corpseLifeMs {
			gone = append(gone, cu)
		}
	}
	for _, cu := range gone {
		cb.unhookMount(cu.rec)
		cb.leaveTeam(cu.rec)
		if vr, ok := cb.ps.mp.ents.Units.Get(int32(cu.rec)); ok { // 0x461F10: 0x4B5CC0 on the unit's nation
			cb.ps.mp.ents.RemoveFromNationLists(int32(cu.rec), int32(rdI16(vr.Raw[:], entities.UnitOffNationID)))
		}
		cb.ps.mp.ents.Units.Delete(int32(cu.rec)) // 0x51E1F0 -> 0x471530 free
		cb.ps.removeMissionActor(cu.act)
		cb.Reaped++
	}
}

// unhookMount is 0x461F10 l.141-150 for a deleted unit [C i55 Q2]: a rider's
// horse is freed (0x482930(mount, 0): mount +0x1E6 = 0 and +0x102 = 1, so it
// can be mounted again), and a horse's rider is dismounted (0x4FC220(0)).
// The hero's horse copies +0x102 = 0 from the hero and is never reaped while
// ridden, so the dismounted rider is always an AI unit; 0x4FC220(0) then runs
// its side probe and the clip 0x51 / 0x52, whose end moves it 30 units aside
// (aiDismount, i57 D32).
func (cb *combatSim) unhookMount(rec int) {
	if cb.ps == nil || cb.ps.mp == nil || cb.ps.mp.ents == nil {
		return
	}
	units := cb.ps.mp.ents.Units
	u, ok := units.Get(int32(rec))
	if !ok {
		return
	}
	if m := rdI16(u.Raw[:], unitOffMount); m != 0 {
		if mu, ok := units.Get(int32(m)); ok {
			putU16(mu.Raw[:], unitOffRider, 0)
			putU16(mu.Raw[:], unitOffAIFlag, 1)
		}
		putU16(u.Raw[:], unitOffMount, 0)
		u.Raw[unitOffMountFlag] = 0
	}
	if r := rdI16(u.Raw[:], unitOffRider); r != 0 {
		if ru, ok := units.Get(int32(r)); ok && rdI16(ru.Raw[:], unitOffMount) == rec {
			cb.ps.linkMount(r, 0)
			cb.aiDismount(cb.units[r])
		}
		putU16(u.Raw[:], unitOffRider, 0)
	}
}

// aiDismount is the side half of 0x4FC220(0) for an AI rider: the probe 30
// units (45 for LAHIRE / ALENCON) along the left axis, then the other side;
// the rider stays on its spot and plays H_DMNT_L (0x51) / H_DMNT_R (0x52);
// both sides blocked leaves it standing [C i57 D32]. A missing clip ends at
// once [PORT]; the AI step is not gated on action 0x51 / 0x52, so a clip it
// starts meanwhile moves the shift to that clip's end [PORT].
func (cb *combatSim) aiDismount(cu *cunit) {
	if cu == nil || cu.hero || cu.act == nil || !cb.alive(cu) {
		return
	}
	w := float32(dismountSide)
	if c := strings.ToUpper(cu.code); c == "LAHIRE" || c == "ALENCON" {
		w = dismountSideWider
	}
	pos, hd := cb.pos(cu), cb.heading(cu)
	act := actHDmntL
	if !cb.ps.dismountSpotAt(pos, hd, 1, w, cu.radius) {
		if !cb.ps.dismountSpotAt(pos, hd, -1, w, cu.radius) {
			return
		}
		act = actHDmntR
	}
	cu.action = act
	if cb.play(cu, map[int]string{actHDmntL: "H_DMNT_L", actHDmntR: "H_DMNT_R"}[act], false) == nil {
		cb.aiDismountEnd(cu)
	}
}

// aiDismountEnd is 0x7C7AB0 case 0x51 / 0x52 for an AI unit: the 30-unit
// shift, the heading change and idle [C i57 D32].
func (cb *combatSim) aiDismountEnd(cu *cunit) {
	p, hd := dismountShift(cu.action, cb.pos(cu), cb.heading(cu))
	cu.act.heading = hd
	cb.setPos(cu, p)
	cb.toIdle(cu)
}

// moraleAfter is 0x4FE8C0 for unit record rec (morale cur): a drop of a unit
// in a group whose leader carries equipment goes through the leader's
// MORALE_DROP / MORALE_BASE enhancers (0x497E10 0x13 / 0x12). The leader's
// equipment is read from its unit record, drawn or not (i50).
func (cb *combatSim) moraleAfter(rec int, ur *entities.Unit, cur, next int) int {
	has, drop, base := false, 0, 0
	if next < cur && rdI16(ur.Raw[:], entities.UnitOffTeam) != 0 {
		lr := rec
		if !teamLeader(ur) {
			lr = rdI16(ur.Raw[:], entities.UnitOffLeader)
		}
		if l := cb.statUnit(lr); l != nil && cb.equipment(l) != nil {
			has, drop, base = true, cb.guarded(l, rules.EnhMoraleDrop), cb.guarded(l, rules.EnhMoraleBase)
		}
	}
	return entities.SetMorale(cur, next, has, drop, base)
}

// statUnit is the stat view of unit record rec for the enhancer folds: the
// combat copy when the unit is drawn, else a copy built from its record
// (strength and dexterity, which the record does not type, read 0 [PORT]).
func (cb *combatSim) statUnit(rec int) *cunit {
	if cu := cb.units[rec]; cu != nil {
		return cu
	}
	r, ok := cb.ps.mp.ents.Units.Get(int32(rec))
	if !ok || rec == 0 {
		return nil
	}
	return &cunit{rec: rec, hp: int(r.HP), maxH: int(r.BaseMaxHP), ep: int(r.Energy), maxE: int(r.MaxEnergy),
		def: int(r.Defense), lead: int(r.Leadership), morale: int(r.Morale)}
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
				cb.ps.mp.ents.RefreshNationLists(int32(m)) // 0x42FCB0 tail: 0x4B5E40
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
