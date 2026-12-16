package engine

import (
	"encoding/binary"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
)

// TestLiveJoanJumpApexHeight verifies that JOAN_OF_ARC's full-hold jump uses
// JUMP_HUM GravityLevel=6 (0x419320/0x504010) and 0x6A45A0 air drag (0.3),
// producing a realistic ~0.94 m (~43 unit) apex rather than the old gLevel=1
// 8.53 m (~393 unit) apex.
func TestLiveJoanJumpApexHeight(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)

	up := ps.heroRow(animation.ActionKey{Movement: "UP"})
	if up == nil || up.Hit == nil {
		t.Fatal("JOAN missing JUMP/UP row or hit script")
	}
	if up.Hit.GravityLevel != 6 {
		t.Fatalf("JUMP_HUM GravityLevel = %v, want 6", up.Hit.GravityLevel)
	}

	startZ := ps.body.Z
	if !ps.heroJumpStart(ps.cb.jumpMaxD) {
		t.Fatal("heroJumpStart failed")
	}
	var peak float32
	for ms := 0; ms < 2000 && ps.jumpPhase; ms += 16 {
		ps.stepBody(startZ, 16)
		if dz := ps.body.Z - startZ; dz > peak {
			peak = dz
		}
	}
	if ps.jumpPhase {
		t.Fatal("hero did not land within 2 s")
	}
	// At hold=JUMPMAXD (fz=10000, 80 ms, mass=60, gLevel=6, drag=0.3),
	// apex is ~0.94 m (~43 world units), far below the old gLevel=1 8.53 m bug.
	if peak < 0.7 || peak > 1.3 {
		t.Fatalf("JOAN max-hold jump apex = %.3f m (%.1f units), want ~0.94 m", peak, peak*physics.UnitsPerMetre)
	}
}

// TestLiveWeaponRangeFromEquippedItem verifies that melee hit reach uses the
// actively equipped weapon's Range (+0x32 in item.res, 0x5048B0/0x501190) even
// after swapping equipment at runtime, and that unwrapped headings still hit.
func TestLiveWeaponRangeFromEquippedItem(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)

	h := ps.heroCU()
	if h == nil {
		t.Fatal("missing hero combat unit")
	}
	if wr := ps.cb.weaponRange(h); wr != 41 {
		t.Fatalf("initial JOAN_SWORD_LV1 weaponRange = %v, want 41", wr)
	}

	// Equip a poleaxe (PA_Gothic, Range=86) in eqSlot0.
	paIdx := 0
	for i, it := range ps.cb.items.Items {
		if it.Code == "pa_Gothic" || it.Code == "PA_Gothic" {
			paIdx = i + 1
			break
		}
	}
	if paIdx == 0 {
		t.Fatal("pa_Gothic not found in item.res")
	}
	u, ok := ps.mp.ents.Units.Get(ps.recno)
	if !ok {
		t.Fatal("hero unit record missing")
	}
	if u.Equipment == nil {
		u.Equipment = entities.NewHeroEquipment()
	}
	if u.Equipment.Equipped[eqSlot0] == nil {
		u.Equipment.Equipped[eqSlot0] = &[entities.EquippedItemRecSize]byte{}
	}
	binary.LittleEndian.PutUint16(u.Equipment.Equipped[eqSlot0][:], uint16(paIdx))
	ps.cb.refreshStats(h)
	if wr := ps.cb.weaponRange(h); wr != 86 {
		t.Fatalf("equipped pa_Gothic weaponRange = %v, want 86", wr)
	}

	// Place a hostile enemy at distance 150 (outside JOAN_ATK_A 74+41=115,
	// inside 74+86=160) and verify the swing connects with an unwrapped heading.
	var enemy *cunit
	for _, rec := range ps.cb.order {
		c := ps.cb.units[rec]
		if c != h && ps.cb.alive(c) && ps.cb.hostile(c, h) {
			enemy = c
			break
		}
	}
	if enemy == nil {
		t.Fatal("no hostile enemy in mission 1")
	}
	ps.heading = 360 // unwrapped 0° (+X)
	hPos := ps.cb.pos(h)
	ps.cb.setPos(enemy, [3]float32{hPos[0] + 150, hPos[1], hPos[2]})
	hpBefore := enemy.hp

	ps.heroPress('A')
	for ms := 0; ms < 600; ms += 33 {
		ps.hero.anim.Advance(33)
		ps.cb.tick(33)
	}
	if enemy.hp >= hpBefore {
		t.Fatalf("enemy at dist 150 not hit with pa_Gothic (range 74+86=160): hp %d -> %d", hpBefore, enemy.hp)
	}
}

// unlockSkill marks the first UPITEM entry of the given kind as learned
// (Taken == Slots, Learned >= 1) in the hero's skill table.
func unlockSkill(t *testing.T, ps *playSession, kind int) {
	t.Helper()
	uh := ps.mp.script.unitsHost
	if uh.std == nil {
		var err error
		uh.std, err = resources.LoadSTDSet(uh.fsys)
		if err != nil {
			t.Fatalf("LoadSTDSet: %v", err)
		}
	}
	u, ok := uh.ents.Units.Get(ps.recno)
	if !ok {
		t.Fatal("hero record missing")
	}
	st := unitSkills(u)
	if st == nil {
		st = &entities.SkillTable{}
	}
	for i := range st.Entries {
		e := &st.Entries[i]
		if e.Item >= 1 && e.Item <= len(uh.std.UpItem) && upKind(uh.std.UpItem[e.Item-1].Type) == kind {
			if e.Slots == 0 {
				e.Slots = 1
			}
			e.Taken = e.Slots
			if e.Learned == 0 {
				e.Learned = 1
			}
			storeUnitSkills(u, st)
			return
		}
	}
	// Append if not already in the unit's table.
	for i, r := range uh.std.UpItem {
		if upKind(r.Type) == kind {
			st.Entries = append(st.Entries, entities.SkillEntry{Item: i + 1, Slots: 1, Taken: 1, Learned: 1})
			storeUnitSkills(u, st)
			return
		}
	}
	t.Fatalf("skill kind %d not found in UPITEM", kind)
}

// TestLiveEnergyAttackMultiStageRadius verifies 0x7C7AB0's 0x1E -> 0x1F -> 0x20
// energy attack stage chaining and full AoE radius (animscr.Range + weaponRange).
func TestLiveEnergyAttackMultiStageRadius(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)

	unlockSkill(t, ps, skillEnergyAttack)
	h := ps.heroCU()
	h.ep, h.maxE = 500, 500
	h.hp, h.maxH = 500, 500
	ps.cb.syncRecord(h)

	var enemy *cunit
	for _, rec := range ps.cb.order {
		c := ps.cb.units[rec]
		if c != h && ps.cb.alive(c) && ps.cb.hostile(c, h) {
			enemy = c
			break
		}
	}
	if enemy == nil {
		t.Fatal("no hostile enemy in mission 1")
	}
	enemy.hp, enemy.maxH = 5000, 5000
	ps.cb.syncRecord(enemy)
	// Place behind Joan at dist 105: inside 360° AoE of all 3 stages
	// (stage 1: 120+41=161, stage 2: 80+41=121, stage 3: 80+41=121).
	hPos := ps.cb.pos(h)
	ps.heading = 0
	ps.cb.setPos(enemy, [3]float32{hPos[0] - 105, hPos[1], hPos[2]})

	if !ps.heroEnergyAttack() {
		t.Fatal("heroEnergyAttack refused with ENERGY_ATTACK unlocked")
	}
	seen := map[int]bool{}
	hitsBefore := ps.cb.Hits
	for ms := 0; ms < 4000; ms += 33 {
		seen[h.action] = true
		ps.hero.anim.Advance(33)
		ps.cb.tick(33)
		if h.sw == nil && ms > 1500 {
			break
		}
	}
	for _, act := range []int{0x1E, 0x1F, 0x20} {
		if !seen[act] {
			t.Fatalf("energy attack stage 0x%X never executed; seen=%v", act, seen)
		}
	}
	if ps.cb.Hits-hitsBefore < 3 {
		t.Fatalf("expected 3 multi-stage AoE hits, got %d", ps.cb.Hits-hitsBefore)
	}
}

// TestLiveJumpHeavyAttackDiveAndLandingSlam verifies the full 0x1D (JATTACKB)
// -> 0x08 (JATTBI) -> 0x19 (JATTBD) airborne heavy/energy attack lifecycle
// (0x4367C0, 0x501190 lines 469-482) and proves the landing AoE slam deals
// damage to an enemy 100 units away (JOAN_ATK_JUMP_B_END Range=70 + 41=111).
func TestLiveJumpHeavyAttackDiveAndLandingSlam(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)

	unlockSkill(t, ps, skillJumpAttackB)
	h := ps.heroCU()
	h.ep, h.maxE = 200, 200
	ps.cb.syncRecord(h)

	var enemy *cunit
	for _, rec := range ps.cb.order {
		c := ps.cb.units[rec]
		if c != h && ps.cb.alive(c) && ps.cb.hostile(c, h) {
			enemy = c
			break
		}
	}
	if enemy == nil {
		t.Fatal("no hostile enemy in mission 1")
	}
	hPos := ps.cb.pos(h)
	ps.cb.setPos(enemy, [3]float32{hPos[0] - 100, hPos[1], hPos[2]})
	hpBefore := enemy.hp

	startZ := ps.body.Z
	if !ps.heroJumpStart(ps.cb.jumpMaxD) {
		t.Fatal("heroJumpStart failed")
	}
	// Step past the 50 ms UP delay so Joan is airborne, then press light+heavy
	// chord while airMs <= 50: light fails its >50 ms gate and heavy fires 0x1D.
	ps.stepBody(startZ, 33)
	var f input.Frame
	f.Pressed[input.ActLightAttack] = true
	f.Pressed[input.ActHeavyAttack] = true
	if !ps.heroControls(&f, 33) {
		t.Fatal("airborne light+heavy chord not consumed")
	}
	if h.action != 0x1D {
		t.Fatalf("hero action = 0x%X, want 0x1D (JATTACKB)", h.action)
	}

	sawLandSlam := false
	for ms := 0; ms < 2000; ms += 16 {
		ps.hero.anim.Advance(16)
		ps.stepBody(startZ, 16)
		ps.cb.tick(16)
		if h.action == 0x19 {
			sawLandSlam = true
		}
		if !ps.jumpPhase && sawLandSlam && h.sw == nil {
			break
		}
	}
	if !sawLandSlam {
		t.Fatal("landing from 0x1D did not trigger 0x19 (JATTBD) ground slam")
	}
	if enemy.hp >= hpBefore {
		t.Fatalf("enemy at dist 100 not damaged by JATTBD AoE slam (range 70+41=111): hp %d -> %d", hpBefore, enemy.hp)
	}

	// Regression: high-ledge dive through ps.locomote where JATTBI (0x08)
	// finishes mid-air before landing must stay in 0x08, land into 0x19
	// (JATTBD) without locomote overwriting it with IDLE, and finish cleanly
	// with ps.oneShot == false (no soft-lock).
	ps.body.Z = startZ + 12.0
	ps.body.VZ = 0
	ps.body.OnGround = false
	ps.jump.airborne = true
	ps.jumpPhase = true
	ps.jump.pending = false
	ps.jump.forceMs = 0
	if !ps.heroJumpAttackDive() {
		t.Fatal("heroJumpAttackDive failed")
	}
	sawDiveRepeat := false
	sawLandViaLocomote := false
	finishedCleanly := false
	for ms := 0; ms < 4000; ms += 33 {
		prevMs := ps.hero.anim.ElapsedMs()
		ps.bodyStepped = false
		ps.locomote(input.Intent{}, 33)
		if !ps.bodyStepped {
			ps.stepBody(startZ, 33)
		}
		ps.cb.tick(33)
		if ps.jumpPhase && h.action == 0x08 && ps.hero.anim.ElapsedMs() < prevMs {
			sawDiveRepeat = true
		}
		if !ps.jumpPhase && h.action == 0x19 {
			sawLandViaLocomote = true
		}
		if sawLandViaLocomote && !ps.oneShot && h.sw == nil {
			finishedCleanly = true
			break
		}
	}
	if !sawDiveRepeat {
		t.Fatal("JATTBI (0x08) did not stay active/repeat while airborne on a long fall")
	}
	if !sawLandViaLocomote {
		t.Fatal("landing via locomote after JATTBI did not trigger 0x19 (JATTBD)")
	}
	if !finishedCleanly {
		t.Fatalf("JATTBD did not finish cleanly after locomote landing (oneShot=%v, action=0x%X)", ps.oneShot, h.action)
	}
}

// TestLiveChainedComboHitsEverySwing verifies that chaining A -> A -> A -> A
// at 30 FPS (33 ms ticks) executes all 4 rows and flushes every swing's hit
// even when StartTime (400 ms) and END_TIME (417 ms) fall in the same frame,
// and that a gated airborne attack press does not start a ground STAND/ATTACK.
func TestLiveChainedComboHitsEverySwing(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)

	h := ps.heroCU()
	var enemy *cunit
	for _, rec := range ps.cb.order {
		c := ps.cb.units[rec]
		if c != h && ps.cb.alive(c) && ps.cb.hostile(c, h) {
			enemy = c
			break
		}
	}
	if enemy == nil {
		t.Fatal("no hostile enemy in mission 1")
	}
	enemy.hp, enemy.maxH = 5000, 5000
	ps.cb.syncRecord(enemy)
	hPos := ps.cb.pos(h)
	ps.heading = 0
	ps.cb.setPos(enemy, [3]float32{hPos[0] + 60, hPos[1], hPos[2]})

	// Start A, then queue A during each swing's combo window up to AAAA.
	hitsBefore := ps.cb.Hits
	ps.heroPress('A')
	wantCombos := []string{"A", "AA", "AAA", "AAAA"}
	reached := map[string]bool{ps.combo: true}
	for ms := 0; ms < 2500; ms += 33 {
		ps.hero.anim.Advance(33)
		if sw := ps.cb.heroSwing(); sw != nil && ps.queued == 0 && len(ps.combo) < 4 {
			if ps.hero.anim.ElapsedMs() >= sw.rowStart && ps.hero.anim.ElapsedMs() < sw.rowEnd {
				ps.heroPress('A')
			}
		}
		ps.heroQueued()
		if ps.combo != "" {
			reached[ps.combo] = true
		}
		ps.cb.tick(33)
		if ps.combo == "" && ps.cb.heroSwing() == nil {
			break
		}
	}
	for _, w := range wantCombos {
		if !reached[w] {
			t.Fatalf("combo %q not reached; reached=%v", w, reached)
		}
	}
	if got := ps.cb.Hits - hitsBefore; got < 4 {
		t.Fatalf("chained A->AA->AAA->AAAA landed %d hits, want 4", got)
	}

	// Airborne light press before 50 ms gate must be consumed and must NOT
	// fall through to a ground STAND/ATTACK.
	ps.combo, ps.queued = "", 0
	ps.jumpPhase, ps.airMs = true, 10
	var f input.Frame
	f.Pressed[input.ActLightAttack] = true
	if !ps.heroControls(&f, 16) {
		t.Fatal("airborne light press inside 50 ms gate was not consumed (would leak to ground attack)")
	}
	if h.action == 0x1C || ps.combo != "" {
		t.Fatalf("gated airborne press started action 0x%X / combo %q", h.action, ps.combo)
	}
	ps.jumpPhase = false
}
