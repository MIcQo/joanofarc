package engine

import (
	"testing"

	"joanofarc/internal/animation"
)

// Mission 1 start (i46 section 3): AAAA is open in the original for two
// independent reasons: the JOAN ATTACK row "AAAA" has COMBOAVAIL 'Y'
// (0x416ED0 with ECX = the row, 0x43733F), and NEW_COMBO_AAAA is a level-0
// JOANUP row that unit creation unlocks and takes (0x4F8550: 0x523240(0),
// then 0x531520 per entry), so 0x50D170 finds it learned. AAAAA ('N',
// level 14) is the first locked light step; BB ('N', level 1) the first
// locked heavy one. The special attacks follow 0x500D40 / the skill readers.
func TestMission1SkillGates(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	row := func(combo string) *animation.Action {
		a, ok := ps.actions.Find(animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: combo})
		if !ok {
			t.Fatalf("no ATTACK %s row", combo)
		}
		return a
	}
	for _, c := range []string{"AA", "AAA", "AAAA", "AAAB", "AB"} {
		if !rowAvailable(row(c)) || !ps.comboLearned(c) || !ps.comboStepAllowed(row(c)) {
			t.Fatalf("%s: avail %v learned %v", c, rowAvailable(row(c)), ps.comboLearned(c))
		}
	}
	for _, c := range []string{"AAAAA", "BB", "BBB"} {
		if ps.comboStepAllowed(row(c)) {
			t.Fatalf("%s open at mission 1 start", c)
		}
	}
	if ps.energySkillTaken() != 0 || ps.skillTakenAny(skillRushAttack) || !ps.skillTakenAny(skillDownAttack) ||
		ps.skillValue(skillJumpAttackB) != 0 || ps.skillValue(skillHorseAttackB) != 0 {
		t.Fatalf("special skills: energy %d rush %v down %v jumpB %d horseB %d", ps.energySkillTaken(),
			ps.skillTakenAny(skillRushAttack), ps.skillTakenAny(skillDownAttack),
			ps.skillValue(skillJumpAttackB), ps.skillValue(skillHorseAttackB))
	}
	if ps.downAttackRow() == nil {
		t.Fatal("DOWNATK ('Y') gated")
	}
	// The airborne heavy attack (row 'E' is 'N', JUMP_ATTACK_B never learnable).
	ps.jumpPhase = true
	if ps.heroJumpAttack(true) {
		t.Fatal("jump heavy attack without JUMP_ATTACK_B")
	}
	ps.jumpPhase = false
}
