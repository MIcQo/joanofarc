package entities

import "testing"

func TestSetMorale(t *testing.T) {
	if SetMorale(50, 30, true, 0, 0) != 50 {
		t.Error("drop==0 returns unchanged")
	}
	if SetMorale(50, 30, true, 1, 20) != 50 {
		t.Error("floor < morale: unchanged")
	}
	if SetMorale(50, 30, true, 1, 60) != 60 {
		t.Error("new < floor: morale = floor")
	}
	if SetMorale(50, 130, true, 0, 0) != 100 || SetMorale(50, -5, false, 0, 0) != 0 {
		t.Error("clamp 0..100")
	}
}

func TestUnitOffsetCorrections(t *testing.T) {
	if UnitOffTier != 0x104 || UnitOffHPMirror != 0x139 || UnitOffStability != 0x1CB {
		t.Error("offsets")
	}
}

func TestCutSceneFlag(t *testing.T) {
	var u Unit
	if u.CanProcessInCutScene() {
		t.Fatal("default 0")
	}
	u.SetCanProcessInCutScene(true)
	if !u.CanProcessInCutScene() || u.Raw[0x2E] != 1 {
		t.Fatal("flag at +0x2E")
	}
}
