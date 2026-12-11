package engine

import "testing"

func TestAttentionHooks(t *testing.T) {
	eng, _ := uiEngine(t)
	h := eng.preview.hud
	n := len(h.msgLog.Entries())
	if h.hireGoldRefused(10, 5) || len(h.msgLog.Entries()) != n {
		t.Fatal("enough gold: no refusal")
	}
	if !h.hireGoldRefused(1, 5) || !h.hireGoldRefused(1, 5) {
		t.Fatal("hire must fail while gold < price")
	}
	if len(h.msgLog.Entries()) > n+1 {
		t.Fatal("MESSAGE 2 posts once")
	}
	if h.foodPickupRefused("S7_food_apple", true) || h.foodPickupRefused("sword", false) || !h.foodPickupRefused("S7_food_apple", false) {
		t.Fatal("food gate")
	}
	if h.swordSocketed("Other", "Ruby") || !h.swordSocketed("saint-catherine-de-fierbois", "Ruby") {
		t.Fatal("socket gate")
	}
}
