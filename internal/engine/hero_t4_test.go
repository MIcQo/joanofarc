package engine

import (
	"encoding/binary"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// catalogue is a hand-built item table: 1 STR ring gated on HP, 2 MAX_HP ring
// gated on MAX_HP (the recursion case), 3 a sword, 4 a Red potion, 5 a Blue
// potion, 6 an EP_CONSUME ring.
func testCatalogue() *resources.ItemCatalogue {
	return &resources.ItemCatalogue{Items: []resources.ItemDef{
		{Code: "STRRING", MinLevel: 1,
			Effects:      []resources.ItemEffect{{}, {Type: rules.EnhStrength, Value: 5}},
			Requirements: []resources.ItemRequirement{{Type: 1, Value: 50, Over: true}}},
		{Code: "HPRING", MinLevel: 1,
			Effects:      []resources.ItemEffect{{}, {Type: rules.EnhMaxHP, Value: 10}},
			Requirements: []resources.ItemRequirement{{Type: 1, Value: 50, Over: true}}},
		{Code: "SWORD", MinLevel: 1, Damage: 40, IncDamage: 5, Effects: []resources.ItemEffect{{Value: 40, Inc: 5}}},
		{Code: "RED", ItemType: "Red Potion", Damage: 50},
		{Code: "BLUE", ItemType: "Blue Potion", Damage: 30},
		{Code: "EPRING", MinLevel: 1, Effects: []resources.ItemEffect{{}, {Type: rules.EnhEPConsume, Value: 50}}},
	}}
}

func putItem(c *entities.Container, id, count, level int) int32 {
	var r [entities.ContainerItemRecSize]byte
	binary.LittleEndian.PutUint16(r[0:], uint16(id))
	binary.LittleEndian.PutUint16(r[2:], uint16(count))
	binary.LittleEndian.PutUint16(r[4:], uint16(level))
	return c.Items.Add(r)
}

// heroWithEquipment gives the synthetic hero an equipment object and the table.
func heroWithEquipment(t *testing.T) (*combatSim, *cunit, *entities.Equipment) {
	cb, _, _ := synthetic(t)
	cb.items = testCatalogue()
	h := cb.units[cb.hero]
	h.maxH, h.hp, h.maxE, h.ep, h.str = 100, 100, 50, 50, 10
	u, _ := cb.ps.mp.ents.Units.Get(int32(cb.hero))
	u.Equipment = entities.NewHeroEquipment()
	return cb, h, u.Equipment
}

// A ring is evaluated live: it switches off when HP falls below its requirement
// and the stat getters never touch the stored base values.
func TestEnhancerRingGatedLiveByHP(t *testing.T) {
	cb, h, eq := heroWithEquipment(t)
	putItem(eq.Containers[0], 1, 1, 1)
	if got := cb.effStr(h); got != 15 {
		t.Fatalf("ring on: %d", got)
	}
	h.hp = 40 // below 50% of max HP: the requirement fails
	if got := cb.effStr(h); got != 10 {
		t.Fatalf("ring off: %d", got)
	}
	if h.str != 10 || h.maxH != 100 {
		t.Fatal("base stats were modified")
	}
	// A MAX_HP ring whose requirement reads max HP must not recurse.
	eq.Containers[0].Items.Delete(1)
	putItem(eq.Containers[0], 2, 1, 1)
	h.hp = 80
	if got := cb.effMaxH(h); got != 110 {
		t.Fatalf("max hp ring: %d", got)
	}
}

func TestEnhancerWeaponSlotsAndEpConsume(t *testing.T) {
	cb, h, eq := heroWithEquipment(t)
	if cb.epConsume(h) != 100 {
		t.Fatal("epConsume starts at 100")
	}
	putItem(eq.Containers[0], 6, 1, 1)
	if cb.epConsume(h) != 50 {
		t.Fatalf("epConsume %d", cb.epConsume(h))
	}
	binary.LittleEndian.PutUint16(eq.Raw[:], 1) // weapon-set kind 1
	var rec [entities.EquippedItemRecSize]byte
	binary.LittleEndian.PutUint16(rec[0:], 3)
	binary.LittleEndian.PutUint16(rec[2:], 1)
	binary.LittleEndian.PutUint16(rec[4:], 3)
	eq.Equipped[eqSlot0] = &rec
	f := cb.fighter(h, 4)
	if f.WeaponValue != 40+2*5 { // Damage + (level-MinLevel)*IncDamage
		t.Fatalf("weapon value %d", f.WeaponValue)
	}
	if f.WeaponMult != 1 || f.PowerMult != 1 {
		t.Fatalf("mults %v %v", f.WeaponMult, f.PowerMult)
	}
}

func TestHitK1UsesActionEnhancer(t *testing.T) {
	cb, h, _ := heroWithEquipment(t)
	if cb.hitK1(h, 0x1C, true) != rules.MeleeK1(0x1C) {
		t.Fatal("no ring: plain k1")
	}
	cb2, _, _ := synthetic(t)
	if cb2.hitK1(cb2.units[cb2.hero], 0x22, false) != rules.MeleeK1(0x22) {
		t.Fatal("no equipment: plain k1")
	}
}

func TestPotionsHPEPAndStack(t *testing.T) {
	cb, h, eq := heroWithEquipment(t)
	bag := eq.Containers[1]
	putItem(bag, 4, 2, 1)
	putItem(bag, 5, 1, 1)
	h.hp, h.ep = 10, 5
	if !cb.usePotion(h, true) || h.hp != 60 {
		t.Fatalf("red: hp %d", h.hp)
	}
	if !cb.usePotion(h, false) || h.ep != 35 {
		t.Fatalf("blue: ep %d", h.ep)
	}
	if cb.usePotion(h, false) {
		t.Fatal("blue stack is used up")
	}
	if !cb.usePotion(h, true) || h.hp != 100 {
		t.Fatalf("second red: hp %d", h.hp)
	}
	if cb.usePotion(h, true) {
		t.Fatal("refused at full HP / empty bag")
	}
	n := 0
	bag.Items.ForEachLive(func(int32, *[entities.ContainerItemRecSize]byte) { n++ })
	if n != 0 {
		t.Fatalf("%d stacks left", n)
	}
}

func TestPotionOverflowAndLeaderShare(t *testing.T) {
	cb, h, _ := heroWithEquipment(t)
	cb.drink(h, ai.PotionRed, 500)
	if h.hp != 100 {
		t.Fatalf("capped at max: %d", h.hp)
	}
	if cb.drink(cb.units[cb.hero], 0x16, 10) { // Green is inert
		t.Fatal("green potion has a handler")
	}
}

// A rider that is knocked down (stability 0) takes H_DROP and stays mounted.
func TestMountedFallIsHDropAndKeepsRider(t *testing.T) {
	cb, a, v := synthetic(t)
	vr, _ := cb.ps.mp.ents.Units.Get(int32(v.rec))
	binary.LittleEndian.PutUint32(vr.Raw[unitOffMount:], 9)
	cb.knockDown(v, cb.pos(a), 0)
	if v.action != rules.ActionHDrop || !cb.mounted(v) {
		t.Fatalf("action %#x mounted %v", v.action, cb.mounted(v))
	}
	if v.lock <= 0 || v.stability != 0 {
		t.Fatalf("lock %d stability %d", v.lock, v.stability)
	}
	// stand-up does not touch the mount link
	for i := 0; i < 400 && v.action != 0; i++ {
		cb.tick(33)
	}
	if !cb.mounted(v) {
		t.Fatal("the rider was dismounted")
	}
	// An unmounted unit gets the knock-down variant instead.
	_, _, u := synthetic(t)
	cb2, _, u2 := synthetic(t)
	_ = u
	cb2.knockDown(u2, [3]float32{}, 0)
	if u2.action == rules.ActionHDrop {
		t.Fatal("unmounted unit took H_DROP")
	}
}

func TestArrowFallDropsMountedRider(t *testing.T) {
	cb, a, v := synthetic(t)
	vr, _ := cb.ps.mp.ents.Units.Get(int32(v.rec))
	binary.LittleEndian.PutUint32(vr.Raw[unitOffMount:], 9)
	a.ranged, a.dex = 50, 10 // non-zero damage: stability only runs on a real hit
	v.stability = 20         // one ARR_FALL (25) from zero
	cb.arrowHit(&shot{shooter: a.rec, origin: cb.pos(a), pr: &physics.Projectile{}}, v)
	if v.action != rules.ActionHDrop {
		t.Fatalf("action %#x", v.action)
	}
}

// The vertical component of the knock-back is applied: the hero's body gains
// vertical speed, an actor hops, and the hop does not depend on the frame
// length.
func TestVerticalKnockbackHeroAndHopFrameLength(t *testing.T) {
	cb, a, _ := synthetic(t)
	cb.ps.body = physics.Body{OnGround: true}
	h := cb.units[cb.hero]
	cb.knockBack(h, [3]float32{-10, 0, 0}, 3000, 500, 1)
	if cb.ps.body.VZ <= 0 || cb.ps.body.OnGround {
		t.Fatalf("hero body %+v", cb.ps.body)
	}
	run := func(dt int) float32 {
		cb, _, v := synthetic(t)
		cb.knockBack(v, [3]float32{0, 0, 0}, 3000, 500, 1)
		if !v.hopping {
			t.Fatal("no hop")
		}
		var peak float32
		for ms := 0; ms < 120; ms += dt {
			cb.stepHops(dt)
			peak = max(peak, v.hop.Z)
		}
		return peak
	}
	_ = a
	p2, p33 := run(2), run(33)
	if p2 < 0.01 || p33 < 0.01 {
		t.Fatalf("hop peaks %v %v", p2, p33)
	}
	d := p2 - p33
	if d < 0 {
		d = -d
	}
	if d > 0.02 { // 33 ms steps sample the arc coarsely, the integration itself is exact
		t.Fatalf("hop differs by frame length: %v vs %v", p2, p33)
	}
}

// The summoned / carried unit linked at +0x1F9 dies with its host.
func TestSummonCascade(t *testing.T) {
	cb, a, v := synthetic(t)
	vr, _ := cb.ps.mp.ents.Units.Get(int32(v.rec))
	ar, _ := cb.ps.mp.ents.Units.Get(int32(a.rec))
	wrI32(vr.Raw[:], unitOffLinkTarget, a.rec)
	wrI32(ar.Raw[:], unitOffLinkHost, v.rec)
	cb.onDeath(v, nil)
	if !a.died || a.hp != 0 {
		t.Fatalf("linked unit survived: died %v hp %d", a.died, a.hp)
	}
	if rdI32(vr.Raw[:], unitOffLinkTarget) != 0 || rdI32(ar.Raw[:], unitOffLinkHost) != 0 {
		t.Fatal("link not cleared")
	}
}

// The death voice rolls its variant with one random(3) on the gameplay
// stream (0x590540 in 0x7C6240, i50) and plays "010" / "011" / "012"; the
// dead main character that is not JOAN asks for a hero swap.
func TestDeathVoiceUsesSimStreamAndJoanSwap(t *testing.T) {
	cb, _, v := synthetic(t)
	v.tier, v.code = 4, "ALENCON"
	want := rng.New(7)
	vr := cb.record(v)
	code, ok := cb.deathVoice(v, vr)
	if n := want.Range(3); !ok || code != "RTS_OTHER_ALENCON_"+[...]string{"010", "011", "012"}[n] {
		t.Fatalf("voice %q %v, want variant %d", code, ok, n)
	}
	if cb.rng.Range(100) != want.Range(100) {
		t.Fatal("the death voice must make exactly one sim draw")
	}
	seen := map[string]bool{}
	for i := 0; i < 64; i++ {
		c, _ := cb.deathVoice(v, vr)
		seen[c[len(c)-3:]] = true
	}
	if len(seen) != 3 || !seen["010"] || !seen["011"] || !seen["012"] {
		t.Fatalf("suffixes %v", seen)
	}
	v.tier = 3
	before := rng.New(cb.rng.Seed())
	if _, ok := cb.deathVoice(v, vr); ok || cb.rng.Range(100) != before.Range(100) {
		t.Fatal("tier 3: no voice, no draw")
	}
	h := cb.units[cb.hero]
	h.code = "ALENCON"
	cb.onDeath(h, nil)
	if cb.SwapRequests != 1 {
		t.Fatalf("swap requests %d", cb.SwapRequests)
	}
	h2cb, _, _ := synthetic(t)
	h2 := h2cb.units[h2cb.hero]
	h2.code = "JOAN_OF_ARC"
	h2cb.onDeath(h2, nil)
	if h2cb.SwapRequests != 0 {
		t.Fatal("JOAN does not swap")
	}
}

func TestAimCandidatesSkipHorsesAndAnimals(t *testing.T) {
	cb, a, v := synthetic(t)
	h := cb.units[cb.hero]
	if got := cb.aimCandidates(h); len(got) != 1 || got[0].ID != a.rec {
		t.Fatalf("candidates %+v", got)
	}
	a.special = "HORSE"
	if got := cb.aimCandidates(h); len(got) != 0 {
		t.Fatalf("horse targeted: %+v", got)
	}
	_ = v
}

// 0x42C260 scans units by descending recno (i71 Q3e).
func TestAimCandidatesRecnoDescending(t *testing.T) {
	cb, a, v := synthetic(t)
	v.nation = a.nation
	got := cb.aimCandidates(cb.units[cb.hero])
	if len(got) != 2 || got[0].ID <= got[1].ID {
		t.Fatalf("candidates %+v, want recno descending", got)
	}
}
