package entities

// Combat-related unit/item semantics recovered in docs/ghidra/g5-combat-ai.md.

// Potion item sub-types (ITEMTYPE under CLASS POTION). Only Red/Blue/All have
// a use handler; Green and Yellow are inert [C 0x6D8AC0, 0x43B990, 0x4FD980].
const (
	PotionRed    = 0x15 // HP, 0x50B4F0
	PotionGreen  = 0x16 // no handler
	PotionBlue   = 0x17 // EP, 0x50BA00
	PotionYellow = 0x18 // no handler
	PotionAll    = 0x19 // HP+EP, 0x50BCD0
)

// PotionHasHandler reports whether the original has a use handler for the
// potion sub-type. Green/Yellow are consumable but change no stat.
func PotionHasHandler(sub int) bool {
	return sub == PotionRed || sub == PotionBlue || sub == PotionAll
}

// RequirementFlag is the BELOW/OVER word of an enhancer requirement entry
// (loader 0x4A0160: BELOW -> 0, OVER -> 1).
type RequirementFlag int

const (
	ReqBelow RequirementFlag = 0 // active only while current <= threshold
	ReqOver  RequirementFlag = 1 // active only while current >= threshold
)

// Requirement types of an enhancer requirement entry [C 0x4A42F0].
const (
	ReqTypeHP         = 1    // percent of max HP
	ReqTypeEP         = 2    // percent of max EP
	ReqTypeStrength   = 3    // raw
	ReqTypeDexterity  = 4    // raw
	ReqTypeDefense    = 5    // raw
	ReqTypeLeadership = 6    // raw
	ReqTypeMorale     = 0x12 // raw
)

// Requirement is one 16-byte entry {type, V, I, flag} of an enhancer.
type Requirement struct {
	Type int
	V, I int
	Flag RequirementFlag
}

// Threshold returns thr = V + (itemLevel-minLevel)*I.
func (r Requirement) Threshold(itemLevel, minLevel int) int {
	return r.V + (itemLevel-minLevel)*r.I
}

// UnitStats is the subset of unit state compared by requirement checks.
type UnitStats struct {
	HP, MaxHP, EP, MaxEP         int
	Strength, Dexterity, Defense int
	Leadership, Morale           int
}

// RequirementMet evaluates one entry [C 0x4A42F0]. HP/EP compare against
// max*thr/100; other types compare raw values with thr.
func (r Requirement) RequirementMet(s UnitStats, itemLevel, minLevel int) bool {
	thr := r.Threshold(itemLevel, minLevel)
	var cur, lim int
	switch r.Type {
	case ReqTypeHP:
		cur, lim = s.HP, s.MaxHP*thr/100
	case ReqTypeEP:
		cur, lim = s.EP, s.MaxEP*thr/100
	case ReqTypeStrength:
		cur, lim = s.Strength, thr
	case ReqTypeDexterity:
		cur, lim = s.Dexterity, thr
	case ReqTypeDefense:
		cur, lim = s.Defense, thr
	case ReqTypeLeadership:
		cur, lim = s.Leadership, thr
	case ReqTypeMorale:
		cur, lim = s.Morale, thr
	default:
		return true
	}
	if r.Flag == ReqOver {
		return cur >= lim
	}
	return cur <= lim
}

// RequirementsMet requires every entry to pass. Only carried (inventory)
// enhancers are checked; equipped slots and the weapon socket are not
// [C 0x497E10].
func RequirementsMet(reqs []Requirement, s UnitStats, itemLevel, minLevel int) bool {
	for _, r := range reqs {
		if !r.RequirementMet(s, itemLevel, minLevel) {
			return false
		}
	}
	return true
}

// CarriedEnhancer is an inventory enhancer instance considered by 0x497E10.
type CarriedEnhancer struct {
	TypeID   int
	Level    int
	MinLevel int
	Index    int
	Reqs     []Requirement
}

// SelectCarriedEnhancers applies the carried-instance rules of 0x497E10: an
// instance is skipped if another with the same type id has a higher level, or
// an equal level and a higher index; survivors must pass their requirements.
// Returns indexes into in.
func SelectCarriedEnhancers(in []CarriedEnhancer, s UnitStats) []int {
	var out []int
	for i, a := range in {
		skip := false
		for j, b := range in {
			if i == j || a.TypeID != b.TypeID {
				continue
			}
			if b.Level > a.Level || (b.Level == a.Level && b.Index > a.Index) {
				skip = true
				break
			}
		}
		if !skip && RequirementsMet(a.Reqs, s, a.Level, a.MinLevel) {
			out = append(out, i)
		}
	}
	return out
}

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

// CombineMoraleDrop mirrors case 0x13 of 0x497E10: the default is 100 and any
// equipped/enhancer source whose MORALE_DROP value is non-zero makes the result
// 0 (drops blocked). The shipped Gryphon ring has value 0, so it is inert
// (h3 section 5/8.3): the result stays 100 and morale drops are not blocked.
func CombineMoraleDrop(values []int) int {
	for _, v := range values {
		if v != 0 {
			return 0
		}
	}
	return 100
}
