package entities

// Combat-related unit/item semantics recovered in docs/ghidra/g5-combat-ai.md.

// SetMorale mirrors 0x4FE8C0. moraleDrop and moraleBase are the leader
// equipment's combined 0x13 / 0x12 values; hasTeamLeaderEquip is true when the
// unit has a team and its leader exists with equipment. Returns new morale.
func SetMorale(cur, next int, hasTeamLeaderEquip bool, moraleDrop, moraleBase int) int {
	if next < cur && hasTeamLeaderEquip {
		if moraleDrop == 0 {
			return cur // MORALE_DROP protection blocks all drops
		}
		// Literal 0x4FE8C0 order: floor < morale -> no change (odd, but as decoded).
		if moraleBase < cur {
			return cur
		}
		if next < moraleBase {
			return moraleBase // MORALE_BASE is a floor
		}
	}
	if next < 0 {
		return 0
	}
	if next > 100 {
		return 100
	}
	return next
}
