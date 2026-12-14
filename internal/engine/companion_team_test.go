package engine

import (
	"testing"

	"joanofarc/internal/entities"
)

// i61: 0x558A60 runs 0x5089E0(type ranking) for every placed unit, so a map unit
// of rank > 2 owns a team object even with Group none. Shipped data has 10
// such units in missions 4, 5 and 7 (S4L1_1..4, S5L1_5, S7L1_1, S7L1_5).
func TestPlacedRankedUnitsOwnTeamObject(t *testing.T) {
	t.Parallel()
	for _, mission := range []int{4, 5, 7} {
		_, ps := bootPlay(t, mission, true)
		ranked := 0
		ps.mp.ents.Units.ForEachLive(func(recno int32, u *entities.Unit) {
			if rdI32(u.Raw[:], entities.UnitOffTier) > 2 {
				ranked++
				if !teamLeader(u) {
					t.Errorf("mission %d: unit %d rank > 2 has no team object", mission, recno)
				}
			}
		})
		if ranked == 0 {
			t.Errorf("mission %d: no ranked unit seeded", mission)
		}
	}
}
