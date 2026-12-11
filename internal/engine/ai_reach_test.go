package engine

import (
	"testing"

	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
)

// The executors' last radius follows the 0x52DAA0 table [C: i34 1.8].
func TestAIReachTable(t *testing.T) {
	rt := &aiRuntime{}
	if r := rt.reach(&aiEnt{class: 1}); r != 15 {
		t.Fatalf("foot near the hero: %v", r)
	}
	if r := rt.reach(&aiEnt{class: 8}); r != 30 {
		t.Fatalf("class 8: %v", r)
	}
	if r := rt.reachTask15(&aiEnt{class: 8}); r != 15 {
		t.Fatalf("task 15: %v", r)
	}
	// A planned walk gets the turner of its Special kind, the AI stall and the
	// node radii.
	a := &missionActor{unit: resources.UnitDef{Raw: map[string]string{"special": "CROSSBOW", "unitclass": "SIEGE_WEAPON"}}, mover: &physics.Mover{}}
	rt.tuneMover(a)
	m := a.mover
	if m.ShapeRate != 5 || m.TurnCapDeg != 25 || !m.StallWhileTurning || m.ReachMid != 75 || m.ReachLast != 0 {
		t.Fatalf("tuned mover %+v", m)
	}
}
