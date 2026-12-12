package engine

import (
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

func TestKnockScaleByForceKind(t *testing.T) {
	cases := []struct {
		action int
		kind   rules.ForceKind
		want   float32
	}{
		{0x4E, rules.ForceMelee, 2}, {0x4E, rules.ForceArrow, 2.5}, {0x4E, rules.ForceExplosive, 3},
		{0x29, rules.ForceMelee, 0.7}, {0x29, rules.ForceArrow, 0.7}, {0x29, rules.ForceExplosive, 0.7},
		{0x40, rules.ForceArrow, 1}, {0, rules.ForceExplosive, 1},
	}
	for _, c := range cases {
		if got := rules.KnockScaleFor(c.action, c.kind); got != c.want {
			t.Errorf("KnockScaleFor(%#x, %v) = %v want %v", c.action, c.kind, got, c.want)
		}
	}
}

func TestCorpseFadeAlphaCurve(t *testing.T) {
	for _, c := range []struct {
		ms   uint32
		want int
	}{{0, 255}, {1000, 230}, {5000, 128}, {9999, 1}, {10000, 0}, {20000, 0}} {
		if got := corpseFadeAlpha(c.ms); got != c.want {
			t.Errorf("corpseFadeAlpha(%d) = %d want %d", c.ms, got, c.want)
		}
	}
}

func TestCorpseAlphaWiredToDeadUnit(t *testing.T) {
	cb, _, v := synthetic(t)
	cb.ps.mp.corpseAlpha = func(rec int) int { return cb.corpseAlpha(cb.units[rec]) }
	if cb.ps.mp.corpseAlpha(v.rec) != 255 {
		t.Fatal("living unit fades")
	}
	v.died, v.diedAt = true, cb.clock
	cb.clock += 5000
	if got := cb.ps.mp.corpseAlpha(v.rec); got != 128 {
		t.Fatalf("5 s corpse alpha %d", got)
	}
}

// swingAt starts a melee swing of a on the victim in the next tick.
func swingAt(cb *combatSim, a *cunit) {
	hs := &animation.HitScript{}
	hs.StartTime, hs.EndTime, hs.Range = 0, 1000, 100
	hs.StartHorizontalAngle, hs.EndHorizontalAngle = -90, 90
	hs.StartVerticalAngle, hs.EndVerticalAngle = -90, 90
	hs.AttackForce, hs.VerticalAttackForce = 100, 100
	a.sw, a.action = &swing{action: 0x1C, hit: hs, dmg: 2, done: map[int]bool{}}, 0x1C
}

// +0x2E1 with set_prisoner_can_be_attacked_flag (+0x358) set: damage still
// applies, the flinch is skipped. Without +0x358 the top gate of 0x75D540
// (l.60-68) refuses the hit (TestPrisonerRefusesHits).
func TestIdleModeSkipsFlinchOnly(t *testing.T) {
	for _, idle := range []bool{false, true} {
		cb, a, v := synthetic(t)
		if idle {
			r, _ := cb.ps.mp.ents.Units.Get(int32(v.rec))
			r.Raw[unitOffIdleMode] = 1
			r.Raw[unitOffPrisonAtk] = 1
		}
		swingAt(cb, a)
		cb.tick(33)
		if v.hp >= 50 {
			t.Fatalf("idle=%v: no damage", idle)
		}
		if flinched := v.action == 0x23; flinched == idle {
			t.Fatalf("idle=%v: action %#x", idle, v.action)
		}
	}
}

// 0x75D540 l.60-68: a victim with +0x2E1 set and +0x358 clear takes no hit
// (melee or arrow), and an arrow draws no deflect roll.
func TestPrisonerRefusesHits(t *testing.T) {
	cb, a, v := synthetic(t)
	r, _ := cb.ps.mp.ents.Units.Get(int32(v.rec))
	r.Raw[unitOffIdleMode] = 2
	swingAt(cb, a)
	cb.tick(33)
	if v.hp != 50 || cb.Hits != 0 {
		t.Fatalf("prisoner took a melee hit: hp %d hits %d", v.hp, cb.Hits)
	}
	before := *cb.rng
	cb.arrowHit(&shot{shooter: a.rec, origin: cb.pos(a)}, v)
	if v.hp != 50 || rngDraws(before, *cb.rng) != 0 {
		t.Fatalf("prisoner took an arrow: hp %d draws %d", v.hp, rngDraws(before, *cb.rng))
	}
}

func TestAutoHealUsesLeaderBagBelowTier3(t *testing.T) {
	cb, a, v := synthetic(t)
	items := &resources.ItemCatalogue{Items: []resources.ItemDef{{Code: "SMALLRED", ItemType: "Red Potion", Damage: 30}}}
	rt := &aiRuntime{ps: cb.ps, cb: cb, ents: map[int]*aiEnt{a.rec: {rec: a.rec}, v.rec: {rec: v.rec}}, items: items}
	cb.inDanger = 0.2
	ents := cb.ps.mp.ents
	lr, _ := ents.Units.Get(int32(a.rec))
	mr, _ := ents.Units.Get(int32(v.rec))
	lr.Sub33 = new([0x58]byte)
	lr.Sub33[teamOffCount] = 1
	binary16(lr.Sub33[:], 3, v.rec)
	binary16(mr.Raw[:], entities.UnitOffLeader, a.rec)
	mr.BaseMaxHP = 50
	lr.Equipment = entities.NewHeroEquipment()
	red := 1
	var rec [entities.ContainerItemRecSize]byte
	rec[itRecType], rec[itRecType+1], rec[itRecStack] = byte(red), byte(red>>8), 2
	lr.Equipment.Containers[2].Items.Add(rec)

	v.hp, v.maxH = 5, 50 // 10% < INDANGER
	if !rt.autoHeal(v) || v.hp <= 5 {
		t.Fatalf("no heal: hp %d", v.hp)
	}
	if got := lr.Equipment.Containers[2].Items.LiveCount(); got != 1 {
		t.Fatalf("stack of 2 should keep one record, live %d", got)
	}
	v.hp = 40 // healthy: no potion
	if rt.autoHeal(v) {
		t.Fatal("healed a healthy unit")
	}
}

func TestSpawnDropRoll(t *testing.T) {
	d := resources.NewDropLists([]resources.DropList{{Name: "Light_inf", Total: 5, Entries: []resources.DropEntry{{Item: 3, Level: 2, Weight: 5}}}})
	draws, roll := 0, 0
	h := &unitsHost{drops: d, dropInf: [7]int{0, 10, 12, 10, 8, 8, 8}, dropCap: [7]int{0, 100, 100, 100, 100, 100, 100}}
	h.DropRand = func(n int) int { draws++; return min(roll, n-1) }
	type tc struct {
		ranking, class string
		roll           int
		want           bool
		draws          int
	}
	for i, c := range []tc{
		{"INFANTRY", "HEAVY_INFANTRY", 12, true, 2}, // rand <= 12 passes (non-strict), then the list draw
		{"INFANTRY", "HEAVY_INFANTRY", 13, false, 1},
		{"INFANTRY", "", 10, true, 2}, // class 1: 10%
		{"INFANTRY", "", 11, false, 1},
		{"CAPTAIN", "", 99, true, 2},         // captains 100%
		{"GENERAL", "", 99, true, 1},         // rank >= 4 always, only the list draw
		{"INFANTRY", "CAVALRY", 0, false, 0}, // class 7: no roll, no random draw
	} {
		draws, roll = 0, c.roll
		u := &entities.Unit{}
		h.rollDrop(u, map[string]string{"dropitemlist": "light_inf", "ranking": c.ranking, "unitclass": c.class})
		got := int(u.Raw[unitOffTreasure])|int(u.Raw[unitOffTreasure+1])<<8 == 3 && u.Raw[unitOffTreasureV] == 2
		if got != c.want || draws != c.draws {
			t.Errorf("case %d %+v: dropped=%v draws=%d", i, c, got, draws)
		}
	}
	// No list, "NONE" or no hook: nothing happens.
	u := &entities.Unit{}
	h.rollDrop(u, map[string]string{"dropitemlist": "NONE", "ranking": "GENERAL"})
	h.DropRand = nil
	h.rollDrop(u, map[string]string{"dropitemlist": "light_inf", "ranking": "GENERAL"})
	if u.Raw[unitOffTreasure] != 0 {
		t.Error("rolled without a list or hook")
	}
}
