package ai

// Potion kinds of the auto-heal (item type ids of STD.SET ITEMTYPE).
const (
	PotionRed  = 0x15
	PotionBlue = 0x17
	PotionAll  = 0x19
)

// Potion is one bag entry offered to the best-fit scan.
type Potion struct {
	Index  int // position in the bag (list order)
	Kind   int
	Amount int // item value (+0x4E)
}

// BestPotion is the scan of 0x4FD980 / 0x43B490: from the last bag entry to
// the first, among potions of the kind, the one whose amount is closest to the
// missing HP (ties go to the lower index, the "<=" replaces). ok is false when
// the bag holds none.
func BestPotion(bag []Potion, kind, missing int) (best Potion, ok bool) {
	bestD := 0
	for i := len(bag) - 1; i >= 0; i-- {
		p := bag[i]
		if p.Kind != kind {
			continue
		}
		d := p.Amount - missing
		if d < 0 {
			d = -d
		}
		if !ok || d <= bestD {
			best, bestD, ok = p, d, true
		}
	}
	return best, ok
}

// HealChoice picks the potion of the AI auto-heal: Red, else All. Source is
// where it was found.
func HealChoice(bag []Potion, missing int) (Potion, bool) {
	if p, ok := BestPotion(bag, PotionRed, missing); ok {
		return p, true
	}
	return BestPotion(bag, PotionAll, missing)
}

// InDanger is the trigger of 0x4FD980: hp / baseMaxHP < INDANGER.
func InDanger(hp, baseMaxHP int, threshold float32) bool {
	if baseMaxHP <= 0 {
		return false
	}
	return float32(hp)/float32(baseMaxHP) < threshold
}
