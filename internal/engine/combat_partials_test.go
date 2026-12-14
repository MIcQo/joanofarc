package engine

import (
	"encoding/binary"
	"testing"
	"time"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// heroSwing gives the controlled hero a plain melee swing that fires on the
// next combat tick.
func heroSwing(cb *combatSim) *cunit {
	h := cb.units[cb.hero]
	h.sw, h.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 2, done: map[int]bool{}}, 0x1C
	h.anim.Play(nil, animation.Clip{Name: "ATTACK", EndMs: 700}, animation.PlayOptions{})
	cb.ps.oneShot = true // the attack clip still plays (heroClipBusy)
	return h
}

func crit16(r *entities.Unit, off int) int { return rdI16(r.Raw[:], off) }

// The tail of 0x509950 through the live combat tick: a landed melee hit of
// the controlled hero with the critical flag +0x1B4 counts +0x1B5; a hit that
// leaves the victim with HP 0 and Life 0 counts +0x1B7 as well. No flag, a
// victim revived by its Life count, an AI attacker and an arrow count nothing.
func TestCriticalCountersLiveMelee(t *testing.T) {
	cb, a, v := synthetic(t)
	hr, _ := cb.ps.mp.ents.Units.Get(cb.ps.recno)
	ar, _ := cb.ps.mp.ents.Units.Get(int32(a.rec))
	v.act.pos = [3]float32{0, 900, 0} // the friendly unit stays out of the swing
	counts := func() [2]int {
		return [2]int{crit16(hr, entities.UnitOffCritCount), crit16(hr, entities.UnitOffCritKills)}
	}

	heroSwing(cb) // no critical flag
	cb.tick(33)
	if cb.Hits != 1 || a.hp >= 50 || counts() != [2]int{} {
		t.Fatalf("plain hit: hits %d hp %d counters %v", cb.Hits, a.hp, counts())
	}

	hr.Raw[entities.UnitOffCritFlag] = 1
	a.hp = 50
	heroSwing(cb)
	cb.tick(33)
	if cb.Hits != 2 || !cb.alive(a) || counts() != [2]int{1, 0} {
		t.Fatalf("critical hit, victim alive: hits %d hp %d counters %v", cb.Hits, a.hp, counts())
	}
	if hr.CritCount != 1 || hr.CritKills != 0 {
		t.Fatalf("typed fields (F1 card): %d %d", hr.CritCount, hr.CritKills)
	}

	// The victim has one Life left: 0x4FE510 revives it, so no critical kill.
	a.hp = 1
	binary.LittleEndian.PutUint32(ar.Raw[entities.UnitOffStateFlag:], 1)
	heroSwing(cb)
	cb.tick(33)
	if cb.Hits != 3 || a.hp != cb.effMaxH(a) || counts() != [2]int{2, 0} {
		t.Fatalf("revived victim: hits %d hp %d counters %v", cb.Hits, a.hp, counts())
	}

	a.hp = 1
	heroSwing(cb)
	cb.tick(33)
	if cb.Hits != 4 || cb.alive(a) || counts() != [2]int{3, 1} {
		t.Fatalf("critical kill: hits %d hp %d counters %v", cb.Hits, a.hp, counts())
	}
	if hr.CritCount != 3 || hr.CritKills != 1 || cb.ps.crit.meleeHit {
		t.Fatalf("typed fields %d %d, marker %v", hr.CritCount, hr.CritKills, cb.ps.crit.meleeHit)
	}
	if !cb.ps.crit.killBanner {
		t.Fatal("0x509D70: the critical kill raises the CK banner byte")
	}
}

// The CK banner byte ends with the banner timeline of the last completion
// (0x45FAE0), on the live HUD frame.
func TestCriticalKillBannerClearsLive(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	c := ps.critical()
	c.banner.Start = eng.Clock.GameTimeMS
	c.killBanner = true
	frames(eng, win, 15, 33*time.Millisecond)
	if !c.killBanner {
		t.Fatal("cleared before the timeline's end")
	}
	frames(eng, win, 20, 33*time.Millisecond)
	if c.killBanner {
		t.Fatalf("still set %d ms after the completion", eng.Clock.GameTimeMS-c.banner.Start)
	}
}

// Only the controlled hero counts: an AI attacker whose record carries the
// flag changes neither its own counters nor the hero's, and a hero arrow has
// no counter tail (0x509E90).
func TestCriticalCountersOnlyHeroMelee(t *testing.T) {
	cb, _, a, v := hitSetup(t)
	hr, _ := cb.ps.mp.ents.Units.Get(cb.ps.recno)
	ar, _ := cb.ps.mp.ents.Units.Get(int32(a.rec))
	hr.Raw[entities.UnitOffCritFlag], ar.Raw[entities.UnitOffCritFlag] = 1, 1
	a.sw, a.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 2, done: map[int]bool{}}, 0x1C
	cb.tick(33)
	if cb.Hits != 1 {
		t.Fatal("no hit")
	}
	h := cb.units[cb.hero]
	h.ranged = 60
	v.hp = 500
	cb.arrowHit(&shot{shooter: h.rec}, a)
	for _, r := range []*entities.Unit{hr, ar} {
		if crit16(r, entities.UnitOffCritCount) != 0 || crit16(r, entities.UnitOffCritKills) != 0 {
			t.Fatalf("counted: %d %d", crit16(r, entities.UnitOffCritCount), crit16(r, entities.UnitOffCritKills))
		}
	}
}

// +0x2DF is a signed 16-bit word: the post-damage bump of a live melee hit
// and the knock-down doubling wrap like the original's movw / shlw.
func TestAtkSeedWraps16Live(t *testing.T) {
	if rules.KnockdownAtkSeed(20000) != -25536 || rules.BumpAtkSeed(32760, 10) != -32766 ||
		rules.KnockdownAtkSeed(50) != 100 || rules.BumpAtkSeed(50, 5) != 55 || rules.KnockdownAtkSeed(-20000) != 25536 {
		t.Fatal("16-bit rules")
	}
	cb, rt, a, v := hitSetup(t)
	cb.AIDifficul = 1
	rt.ents[v.rec].seed = 32760
	a.sw, a.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 2, done: map[int]bool{}}, 0x1C
	cb.tick(33)
	if cb.Hits != 1 || rt.ents[v.rec].seed != -32766 {
		t.Fatalf("bump: hits %d seed %d", cb.Hits, rt.ents[v.rec].seed)
	}
	if rt.AtkChance(v.rec) >= 0 {
		t.Fatalf("0x511F80 sign-extends the word: %d", rt.AtkChance(v.rec))
	}
	rt.ents[v.rec].seed = 20000
	v.action, v.lock = 0, 0
	cb.knockDown(v, [3]float32{}, 0)
	if v.action != rules.ActionKnockDn || rt.ents[v.rec].seed != -25536 {
		t.Fatalf("knock-down: action %#x seed %d", v.action, rt.ents[v.rec].seed)
	}
	rt.SetAtkSeed(v.rec, 70000)
	if rt.AtkSeed(v.rec) != 4464 {
		t.Fatalf("store: %d", rt.AtkSeed(v.rec))
	}
}

// Item type ids of the crew fixtures' catalogue.
const (
	tSword, tTorch, tShield, tBow = 1, 2, 3, 4
)

// armCrew gives crew unit c a kind 1 weapon set (sword in slot A, shield in
// slot B, a bow in the bow slot) and a slot weapon item in hand slot A, as
// the attach 0x657670 leaves it.
func armCrew(t *testing.T, cb *combatSim, c *cunit) int {
	t.Helper()
	h := cb.ps.mp.script.unitsHost
	if h.items == nil {
		h.items = &resources.ItemCatalogue{Items: []resources.ItemDef{{Code: "SWORD", Damage: 40}, {Code: "TORCH"}, {Code: "SHIELD"}, {Code: "BOW"}}}
		cb.items = h.items
	}
	r, _ := cb.ps.mp.ents.Units.Get(int32(c.rec))
	if r.Equipment == nil {
		r.Equipment = &entities.Equipment{}
	}
	for slot, id := range map[int]uint16{eqSlot0: tSword, eqSlot1: tShield, eqBow: tBow} {
		var rec [entities.EquippedItemRecSize]byte
		binary.LittleEndian.PutUint16(rec[0:], id)
		binary.LittleEndian.PutUint16(rec[eqOffCount:], 1)
		r.Equipment.Equipped[slot] = &rec
	}
	binary.LittleEndian.PutUint16(r.Equipment.Raw[0:], 1)
	item := h.NewItem(tTorch)
	putU16(r.Raw[:], unitOffHandA, uint16(item))
	return item
}

// itemsOfType counts the live item records of a type. A freed recno is the
// next one handed out (LIFO free list), so tests count by type instead of
// asking whether a recno is still live.
func itemsOfType(cb *combatSim, typ int) (n int) {
	cb.ps.mp.ents.Items.ForEachLive(func(_ int32, it *entities.Item) {
		if int(binary.LittleEndian.Uint16(it.Raw[itemOffType:])) == typ {
			n++
		}
	})
	return n
}

// handType is the item type in a hand slot of unit rec: 0 for an empty slot,
// -1 when the word names an item that does not exist.
func handType(cb *combatSim, rec, slot int) int {
	r, _ := cb.ps.mp.ents.Units.Get(int32(rec))
	item, valid := handItem(cb.ps.mp.ents, r, slot)
	if item == 0 {
		return 0
	}
	if !valid {
		return -1
	}
	it, _ := cb.ps.mp.ents.Items.Get(int32(item))
	return int(binary.LittleEndian.Uint16(it.Raw[itemOffType:]))
}

// The slot loop of 0x7C6240 through a live kill: the hero's swing destroys a
// crewed engine. The reserved unit loses its link, its +0x21D and returns to
// idle; for the seated unit the original addresses the killer's record
// instead, so the seated unit keeps its crew pose and the killer's swing
// ends. Both get new items of their own weapons in both hands (0x49EA90 /
// 0x50A480); the slot weapon they held is deleted.
func TestCrewCascadeLiveKillRedrawsWeapons(t *testing.T) {
	cb, eng, crew, er := crewFixture(t, "TREBUCHET", "F", "F")
	seated, reserved := crew[0], crew[1]
	cb.ps.cb = cb // as in play: heroSetIdle ends the hero's swing through it
	arr := cb.ps.mp.script.Side().Attach[eng.rec]
	arr.Occ[1], arr.Res[1] = 0, reserved.rec // crew[1] is still walking to its slot
	sr, _ := cb.ps.mp.ents.Units.Get(int32(seated.rec))
	rr, _ := cb.ps.mp.ents.Units.Get(int32(reserved.rec))
	hr, _ := cb.ps.mp.ents.Units.Get(cb.ps.recno)
	for _, r := range []*entities.Unit{sr, rr, hr} {
		putU16(r.Raw[:], unitOffAnimSpec, 9)
		putU16(r.Raw[:], unitOffAnimSpec+2, 0x7777) // the neighbouring word must survive
	}
	seated.action, reserved.action = 0x55, 0x0B
	armCrew(t, cb, seated)
	armCrew(t, cb, reserved)
	if !ownHandAHidden(cb.ps.mp.ents, int32(seated.rec)) {
		t.Fatal("a seated unit does not hold its own slot A weapon")
	}
	for _, c := range crew {
		c.nation, c.act.pos = 2, [3]float32{0, 900, 0} // friendly, out of the swing
	}
	for _, rec := range cb.order {
		if u := cb.units[rec]; u != eng && u != seated && u != reserved && !u.hero {
			u.act.pos = [3]float32{0, -900, 0}
		}
	}
	eng.nation, eng.hp, eng.radius, eng.height = 1, 1, 15, 78
	er.NationID = 1
	er.SyncToRaw()
	binary.LittleEndian.PutUint16(er.Raw[entities.UnitOffType:], 1)
	eng.act.pos = [3]float32{50, 0, 0}
	eng.act.unit.TriggerMask = 1 // TRIGGER_ATTACK: the engine takes melee hits
	h := heroSwing(cb)
	cb.tick(33)
	if cb.Hits != 1 || !eng.died {
		t.Fatalf("engine not killed: hits %d hp %d died %v", cb.Hits, eng.hp, eng.died)
	}
	for i := range arr.Occ {
		if arr.Occ[i] != 0 || arr.Res[i] != 0 {
			t.Fatalf("slot %d not freed: %v %v", i, arr.Occ, arr.Res)
		}
	}
	for _, r := range []*entities.Unit{sr, rr} {
		if rdI32(r.Raw[:], unitOffAttEngine) != 0 || rdI32(r.Raw[:], unitOffAttIndex) != 0 || rdI32(r.Raw[:], unitOffAttCache) != -1 {
			t.Fatal("crew link not cleared")
		}
	}
	if rdI16(rr.Raw[:], unitOffAnimSpec) != 0 || reserved.action != 0 {
		t.Fatalf("reserved unit: +0x21D %d action %#x", rdI16(rr.Raw[:], unitOffAnimSpec), reserved.action)
	}
	if rdI16(sr.Raw[:], unitOffAnimSpec) != 9 || seated.action != 0x55 {
		t.Fatalf("seated unit keeps pose and action: +0x21D %d action %#x", rdI16(sr.Raw[:], unitOffAnimSpec), seated.action)
	}
	if rdI16(hr.Raw[:], unitOffAnimSpec) != 0 || h.sw != nil || h.action != 0 {
		t.Fatalf("killer: +0x21D %d swing %v action %#x", rdI16(hr.Raw[:], unitOffAnimSpec), h.sw, h.action)
	}
	for _, r := range []*entities.Unit{sr, rr, hr} {
		if rdI16(r.Raw[:], unitOffAnimSpec+2) != 0x7777 {
			t.Fatal("+0x21D is a word: +0x21F was overwritten")
		}
	}
	if n := itemsOfType(cb, tTorch); n != 0 {
		t.Fatalf("the slot weapons must be deleted by the re-draw: %d left", n)
	}
	if s, b := itemsOfType(cb, tSword), itemsOfType(cb, tShield); s != 2 || b != 2 {
		t.Fatalf("item records after the cascade: %d swords, %d shields, want 2 / 2", s, b)
	}
	for _, c := range []*cunit{seated, reserved} {
		if a, b := handType(cb, c.rec, 0), handType(cb, c.rec, 1); a != tSword || b != tShield {
			t.Fatalf("unit %d hands: slot A type %d, slot B type %d, want sword / shield items", c.rec, a, b)
		}
		if ownHandAHidden(cb.ps.mp.ents, int32(c.rec)) {
			t.Fatal("own slot A weapon must be back in the hand")
		}
	}
	if seated.died || reserved.died {
		t.Fatal("crew of a non-ram engine must survive")
	}
}

// A kind 2 (bow) unit gets only slot B back, from the bow slot, so its slot
// A item stays; a unit without a weapon set gets nothing; the fresh form
// replaces a valid slot B item.
func TestCrewCascadeRedrawByWeaponKind(t *testing.T) {
	cb, eng, crew, er := crewFixture(t, "TREBUCHET", "F", "F", "F")
	bow, none, melee := crew[0], crew[1], crew[2]
	armCrew(t, cb, bow)
	armCrew(t, cb, none)
	armCrew(t, cb, melee)
	br, _ := cb.ps.mp.ents.Units.Get(int32(bow.rec))
	nr, _ := cb.ps.mp.ents.Units.Get(int32(none.rec))
	mr, _ := cb.ps.mp.ents.Units.Get(int32(melee.rec))
	binary.LittleEndian.PutUint16(br.Equipment.Raw[0:], 2)
	binary.LittleEndian.PutUint16(nr.Equipment.Raw[0:], 0)
	oldB := cb.ps.mp.script.unitsHost.NewItem(tShield)
	putU16(mr.Raw[:], unitOffHandB, uint16(oldB))
	cb.crewCascade(eng, er, nil)
	if handType(cb, bow.rec, 0) != tTorch || handType(cb, bow.rec, 1) != tBow {
		t.Fatalf("kind 2: slot A %d slot B %d", handType(cb, bow.rec, 0), handType(cb, bow.rec, 1))
	}
	if handType(cb, none.rec, 0) != tTorch || handType(cb, none.rec, 1) != 0 {
		t.Fatal("kind 0 must keep its hands as they are")
	}
	if itemsOfType(cb, tShield) != 1 || handType(cb, melee.rec, 1) != tShield || rdI16(mr.Raw[:], unitOffHandB) == oldB {
		t.Fatal("the fresh form makes a new slot B item and deletes the old one")
	}
}

// Ram operators die from the last slot down (0x7C6240 counts the slot index
// down from type +0x1AD - 1).
func TestCrewCascadeRamOrderDescending(t *testing.T) {
	cb, ram, crew, er := crewFixture(t, "BATTERING_RAM", "F", "M", "F")
	var order []int
	cb.cancelOrders = func(rec int) { order = append(order, rec) }
	cb.crewCascade(ram, er, nil)
	want := []int{crew[2].rec, crew[2].rec, crew[1].rec, crew[0].rec, crew[0].rec}
	if len(order) != len(want) {
		t.Fatalf("order %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order %v, want %v", order, want)
		}
	}
	if !crew[0].died || !crew[2].died || crew[1].died {
		t.Fatal("operators die, the pusher lives")
	}
}

// Attach and release through the AI world calls. 0x657670 (Occupy) puts a
// new item of the slot's weapon type in hand slot A, or empties it. 0x657CC0
// (slot form, DismissCrew) clears link, +0x21D and both slot entries and runs
// 0x65B9B0: a valid slot A item stays, missing items are made. The
// dead-engine release of 0x535020 (ReleaseSlot) leaves the engine's arrays
// alone and empties slot A first, so the unit's own weapon is made.
func TestCrewAttachDismissReleaseHands(t *testing.T) {
	cb, eng, crew, _ := crewFixture(t, "BATTERING_RAM", "M", "F", "F")
	h := cb.ps.mp.script.unitsHost
	rt := &aiRuntime{ps: cb.ps, cb: cb, ents: map[int]*aiEnt{}, hero: cb.hero}
	rt.ents[eng.rec] = &aiEnt{rec: eng.rec, act: eng.act}
	var recs []*entities.Unit
	for _, c := range crew {
		rt.ents[c.rec] = &aiEnt{rec: c.rec, act: c.act}
		cb.ps.mp.ents.Items.Delete(int32(armCrew(t, cb, c))) // start unattached with empty hands
		r, _ := cb.ps.mp.ents.Units.Get(int32(c.rec))
		putU16(r.Raw[:], unitOffHandA, 0)
		wrI32(r.Raw[:], unitOffAttEngine, 0)
		recs = append(recs, r)
	}
	arr := cb.ps.mp.script.Side().Attach[eng.rec]
	for i := range arr.Occ {
		arr.Occ[i] = 0
	}
	ut, _ := h.utypes.ByID(1)
	ut.Def.AttachPoints[0].Weapon, ut.Def.AttachPoints[1].Weapon = "TORCH", "none"

	// An unattached unit shows its own weapon; 0x65B9B0 makes the records.
	if ownHandAHidden(cb.ps.mp.ents, int32(crew[1].rec)) {
		t.Fatal("unattached: own weapon")
	}
	cb.redrawWeapons(crew[1].rec, false)
	own := rdI16(recs[1].Raw[:], unitOffHandA)
	if handType(cb, crew[1].rec, 0) != tSword || handType(cb, crew[1].rec, 1) != tShield {
		t.Fatal("0x65B9B0 makes the missing items")
	}
	cb.redrawWeapons(crew[1].rec, false)
	if rdI16(recs[1].Raw[:], unitOffHandA) != own {
		t.Fatal("0x65B9B0 keeps a valid item")
	}

	rt.Occupy(crew[0].rec, eng.rec, 0) // slot weapon TORCH
	rt.Occupy(crew[1].rec, eng.rec, 1) // no slot weapon: slot A emptied
	if handType(cb, crew[0].rec, 0) != tTorch {
		t.Fatalf("attach with a slot weapon: slot A type %d", handType(cb, crew[0].rec, 0))
	}
	if handType(cb, crew[1].rec, 0) != 0 || itemsOfType(cb, tSword) != 0 || handType(cb, crew[1].rec, 1) != tShield {
		t.Fatal("attach without a slot weapon empties slot A (own item deleted), slot B stays")
	}
	if !ownHandAHidden(cb.ps.mp.ents, int32(crew[0].rec)) || !ownHandAHidden(cb.ps.mp.ents, int32(crew[1].rec)) {
		t.Fatal("crew do not hold their own slot A weapon")
	}

	putU16(recs[0].Raw[:], unitOffAnimSpec, 5)
	torch := rdI16(recs[0].Raw[:], unitOffHandA)
	rt.DismissCrew(eng.rec, 0)
	if arr.Occ[0] != 0 || rdI32(recs[0].Raw[:], unitOffAttEngine) != 0 || rdI32(recs[0].Raw[:], unitOffAttCache) != -1 || rdI16(recs[0].Raw[:], unitOffAnimSpec) != 0 {
		t.Fatalf("dismiss: occ %v engine %d pose %d", arr.Occ, rdI32(recs[0].Raw[:], unitOffAttEngine), rdI16(recs[0].Raw[:], unitOffAnimSpec))
	}
	if rdI16(recs[0].Raw[:], unitOffHandA) != torch || handType(cb, crew[0].rec, 0) != tTorch || handType(cb, crew[0].rec, 1) != tShield {
		t.Fatal("0x65B9B0 keeps the valid slot A item and makes slot B")
	}
	if !ownHandAHidden(cb.ps.mp.ents, int32(crew[0].rec)) {
		t.Fatal("the slot weapon is still in the hand")
	}
	rt.DismissCrew(eng.rec, 1)
	if handType(cb, crew[1].rec, 0) != tSword || ownHandAHidden(cb.ps.mp.ents, int32(crew[1].rec)) {
		t.Fatal("dismiss with an empty slot A makes the unit's own weapon")
	}

	rt.Occupy(crew[2].rec, eng.rec, 0)
	torches := itemsOfType(cb, tTorch)
	rt.ReleaseSlot(crew[2].rec)
	if arr.Occ[0] != crew[2].rec {
		t.Fatalf("0x535020 does not write the engine's arrays: %v", arr.Occ)
	}
	if rdI32(recs[2].Raw[:], unitOffAttEngine) != 0 || rdI32(recs[2].Raw[:], unitOffAttCache) != -1 || itemsOfType(cb, tTorch) != torches-1 || handType(cb, crew[2].rec, 0) != tSword {
		t.Fatalf("release: engine %d torches %d -> %d slot A %d", rdI32(recs[2].Raw[:], unitOffAttEngine), torches, itemsOfType(cb, tTorch), handType(cb, crew[2].rec, 0))
	}
	// The bribe / RTS form clears the engine's entries too.
	rt.Occupy(crew[2].rec, eng.rec, 0)
	rt.releaseSlotLink(crew[2].rec)
	rt.rearm(crew[2].rec)
	if arr.Occ[0] != 0 || handType(cb, crew[2].rec, 0) != tSword {
		t.Fatal("bribe release")
	}
}
