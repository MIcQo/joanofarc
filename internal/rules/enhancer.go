package rules

// The per-query enhancer fold of 0x497E10(type, recno) [C i16 Q5.2]. There is
// no cached array: every query folds the weapon slots, the bow slot and the
// carried rings again, so a ring whose requirement (0x4A42F0) tests live
// HP/EP switches on and off with them.

// Enhancer type ids (0x4A45F0).
const (
	EnhMaxHP          = 1
	EnhMaxEP          = 2
	EnhStrength       = 3
	EnhDexterity      = 4
	EnhDefense        = 5
	EnhLeadership     = 6
	EnhWeaponDamage   = 7
	EnhWeaponMult     = 8
	EnhReduceMelee    = 9
	EnhArrowDeflect   = 0xA
	EnhAAttack        = 0xB
	EnhBAttack        = 0xC
	EnhJumpB          = 0xD
	EnhRush           = 0xE
	EnhDown           = 0xF
	EnhRange          = 0x10
	EnhRateOfFire     = 0x11
	EnhMoraleBase     = 0x12
	EnhMoraleDrop     = 0x13
	EnhFatalKill      = 0x14
	EnhEPConsume      = 0x15
	EnhDamageSustain  = 0x16
	EnhTroopSize      = 0x17
	enhSlotKindCutoff = 2
)

// EnhRing is one entry of the ring container: the item id and level (for the
// highest-level dedupe), the effect value of the queried type (Has false when
// the item has no such effect) and the 0x4A42F0 requirement gate.
type EnhRing struct {
	ID, Level int
	Value     int
	Has       bool
	Gate      func() bool // nil = no requirement
}

// enhFold applies one effect value to the running total; ok false = the fold
// returns 0 immediately (type 0x13 with a non-zero value).
func enhFold(t, c, v int) (int, bool) {
	switch t {
	case 1, 2, 3, 4, 5, 6, 0x14:
		return c + v, true
	case 7, 8, 0xA, 0xB, 0xC, 0xD, 0xE, 0xF, 0x10, 0x11, 0x17:
		return c + (c+100)*v/100, true
	case 9, 0x16:
		return c + (100-c)*v/100, true
	case 0x12:
		if c < v {
			c = v
		}
		return c, true
	case 0x13:
		return c, v == 0
	case 0x15:
		return c * v / 100, true
	}
	return c, true
}

// FoldEnhancer is 0x497E10. slotVals are the effect values of the equipped
// weapon slots in fold order (slot 0, slot 1 when it differs from the bow, the
// bow), already filtered to the items that have the effect; the caller passes
// nil unless the weapon-set kind is 1. rings are the ring container entries in
// index order; they are visited last to first and only the highest-level entry
// of an item id counts (ties: the later index).
func FoldEnhancer(t int, slotVals []int, rings []EnhRing) int {
	c := 0
	if t == EnhMoraleDrop || t == EnhEPConsume {
		c = 100
	}
	ok := true
	for _, v := range slotVals {
		if c, ok = enhFold(t, c, v); !ok {
			return 0
		}
	}
	for i := len(rings) - 1; i >= 0; i-- {
		r := rings[i]
		dup := false
		for j := range rings {
			o := rings[j]
			if j != i && o.ID == r.ID && (o.Level > r.Level || o.Level == r.Level && j > i) {
				dup = true
				break
			}
		}
		if dup || !r.Has {
			continue
		}
		if r.Gate != nil && !r.Gate() {
			continue
		}
		if c, ok = enhFold(t, c, r.Value); !ok {
			return 0
		}
	}
	return c
}

// ActionDamageFactor is the enhancer part of 0x510750: the hit multiplier of
// an attack action. enh is the per-type query; letterA is true when the current
// combo letter is 'A' (action 0x1C and the mounted lance 0x49). Actions with no
// enhancer (the energy attacks 0x1E-0x21, everything else) give 1.0 [C i23 s3].
func ActionDamageFactor(action int, letterA bool, enh func(t int) int) float32 {
	t := 0
	switch {
	case action == 0x1C || action == 0x49:
		t = EnhBAttack
		if letterA {
			t = EnhAAttack
		}
	case action == 0x22:
		t = EnhDown
	case action == 0x1D || action == 8 || action == 0x19:
		t = EnhJumpB
	case action == 0x53:
		t = EnhRush
	}
	if t == 0 || enh == nil {
		return 1
	}
	return float32(enh(t)+100) * 0.01
}

// MeleeReduce is 0x510E80 (k2): the melee damage taken is multiplied by
// (100-q(9))*(100-q(0x16))*1e-4 for a unit with equipment, else 1.
func MeleeReduce(q9, q16 int) float32 { return float32((100-q9)*(100-q16)) * 1e-4 }

// RangedReduce is 0x510F10: (100-q(0x16)) * 0.01.
func RangedReduce(q16 int) float32 { return float32(100-q16) * 0.01 }

// TroopCapacity is 0x448080: the team capacity of a leader, 9 + max(0,
// (lead*(q(0x17)+100)/100 - 20)/5), at least the current member count and at
// most 20. hasEquip false reads the plain leadership.
func TroopCapacity(lead, q17 int, hasEquip bool, members int) int {
	l := lead
	if hasEquip {
		l = (q17 + 100) * lead / 100
	}
	n := (l - 0x14) / 5
	if n < 0 {
		n = 0
	}
	c := n + 9
	if c < members {
		c = members
	}
	return min(c, 0x14)
}
