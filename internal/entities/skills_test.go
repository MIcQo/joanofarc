package entities

import (
	"testing"

	"joanofarc/internal/resources"
)

func TestSkillUnlock(t *testing.T) {
	std := &resources.STDSet{UpItem: []resources.UpItemRow{{Code: "NEW_COMBO_BB"}, {Code: "RUSH_ATTACK"}}}
	rows := ResolveUpRows(std, []resources.UpgradeRow{{Level: 0, Code: "rush_attack"}, {Level: 1, Code: "NEW_COMBO_BB"}, {Level: 8, Code: "JUMP_ATTACK_B"}})
	if rows[2].Item != 0 || rows[0].Item != 2 {
		t.Fatalf("%v", rows)
	}
	var s SkillTable
	s.Unlock(0, rows)
	s.AutoTake()
	if v, ok := s.Value(2); !ok || v != 1 {
		t.Fatal("level 0 learned at creation")
	}
	s.Unlock(1, rows)
	if s.Purchasable(1) != 1 || s.Entries[1].Item != 1 {
		t.Fatalf("%v", s.Entries)
	}
	s.Unlock(8, rows) // JUMP_ATTACK_B: idx 0 ignored
	if len(s.Entries) != 2 {
		t.Fatal("junk entry")
	}
	s.Unlock(1, rows)
	if s.Purchasable(1) != 2 {
		t.Fatal("slots++")
	}
	if _, ok := s.Value(1); ok {
		t.Fatal("taken != slots")
	}
}
