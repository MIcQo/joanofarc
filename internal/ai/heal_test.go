package ai

import "testing"

func TestBestPotionClosestAmountLowerIndexWins(t *testing.T) {
	bag := []Potion{
		{Index: 0, Kind: PotionRed, Amount: 30},
		{Index: 1, Kind: PotionAll, Amount: 50},
		{Index: 2, Kind: PotionRed, Amount: 70},
		{Index: 3, Kind: PotionRed, Amount: 30},
	}
	if p, ok := BestPotion(bag, PotionRed, 40); !ok || p.Index != 0 { // 30 and 30 tie: lower index
		t.Errorf("tie: %+v", p)
	}
	if p, _ := BestPotion(bag, PotionRed, 65); p.Index != 2 {
		t.Errorf("closest: %+v", p)
	}
	if _, ok := BestPotion(bag, PotionBlue, 10); ok {
		t.Error("no blue potion")
	}
	// Red preferred; All is the fallback.
	if p, _ := HealChoice(bag, 50); p.Kind != PotionRed {
		t.Errorf("red first: %+v", p)
	}
	if p, ok := HealChoice(bag[1:2], 50); !ok || p.Kind != PotionAll {
		t.Errorf("fallback: %+v", p)
	}
	if !InDanger(19, 100, 0.2) || InDanger(20, 100, 0.2) || InDanger(5, 0, 0.2) {
		t.Error("InDanger")
	}
}
