package engine

import (
	"testing"

	"joanofarc/internal/entities"
)

// TestDebriefEnemyRelationStatus: the debrief enemy filter of 0x72A620 reads
// the relation status R+3 (< 2 is enemy), not the hostility byte R+1; status
// 2 (neutral) keeps R+1, so a status-2 nation with R+1 = 1 is not counted
// [C i64 C3].
func TestDebriefEnemyRelationStatus(t *testing.T) {
	ents := entities.NewWorldEntities()
	a := ents.Nations.Add(entities.Nation{})
	ents.Nations.Add(entities.Nation{})
	sc := &missionScript{unitsHost: &unitsHost{ents: ents}}
	n, _ := ents.Nations.Get(a)
	rec := 0x55 + (2-1)*0xF4
	for _, c := range []struct {
		status, hostile byte
		want            bool
	}{{0, 1, true}, {1, 0, true}, {2, 1, false}, {3, 0, false}, {4, 0, false}} {
		n.Raw[rec+3], n.Raw[rec+1] = c.status, c.hostile
		if got := debriefEnemy(sc, 1, 2); got != c.want {
			t.Errorf("status %d (R+1 %d): enemy %v, want %v", c.status, c.hostile, got, c.want)
		}
	}
	if !debriefEnemy(sc, 1, 7) {
		t.Error("a nation without a relation record is an enemy")
	}
}
