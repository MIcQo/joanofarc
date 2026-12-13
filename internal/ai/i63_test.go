package ai

import "testing"

// i63 Q4: the ATTACK-mode search radius stays 150 (no port-side shrink to the
// swing reach) and the melee approach ring is APPROACH_ENEMY 60/60.
func TestMeleeAttackRadiusIsOriginal(t *testing.T) {
	if p := profileFor(AIHumanLightInfantry); p.attackR != 150 || p.activeR != 200 {
		t.Fatalf("type 1 radii %d/%d, want 150/200", p.attackR, p.activeR)
	}
	w := newFake()
	w.add(1, &fu{})
	w.add(2, &fu{})
	approach(w, 1, 2, 60, 60, 1, false)
	o, ok := w.units[1].q.Head()
	if !ok || o.ID != OrderApproachEnemy || o.P[1] != 60 || o.P[2] != 60 {
		t.Fatalf("approach order %+v, want APPROACH_ENEMY p2 = p3 = 60", o)
	}
}
