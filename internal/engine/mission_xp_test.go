package engine

import (
	"testing"

	"joanofarc/internal/entities"
)

// 0x471620 l.50-72: an objective's XP goes to every record of ranking > 3
// whose type is a party hero (0x42FF90), alive or not; other units get none.
func TestObjectiveXPPaysPartyHeroes(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	sc := ps.mp.script
	hero, ok := sc.ents.Units.Get(ps.recno)
	if !ok {
		t.Fatal("no hero")
	}
	var other *entities.Unit
	for i := sc.ents.Units.Slots(); i >= 1; i-- {
		if u, ok := sc.ents.Units.Get(int32(i)); ok && heroTypeIndex(unitCode(sc, u)) < 0 {
			other = u
			break
		}
	}
	if other == nil {
		t.Skip("no non-hero unit")
	}
	wrI32(other.Raw[:], entities.UnitOffTier, 4)
	wrI32(hero.Raw[:], entities.UnitOffTier, 4)
	h0, o0 := hero.XP, other.XP
	sc.payObjectiveXP(7)
	if hero.XP != h0+7 || other.XP != o0 {
		t.Fatalf("hero xp %d -> %d, other %d -> %d", h0, hero.XP, o0, other.XP)
	}
	wrI32(hero.Raw[:], entities.UnitOffTier, 3)
	sc.payObjectiveXP(5)
	if hero.XP != h0+7 {
		t.Fatal("ranking-3 party hero paid")
	}
}
