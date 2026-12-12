package engine

import "strings"

// The three MESSAGE attention hooks of 0x4AD710 [C i24 s2] (MESSAGE row 1,
// "bribe the enemy", is dead text and is never posted).

// hireGoldRefused is the gold gate of 0x4E8500: gold < price fails the hire
// (returns true); the MESSAGE 2 text is posted only the first time
// (DAT_00A591B5, never cleared except by a new game/load).
func (h *hudRuntime) hireGoldRefused(gold, price int) bool {
	if gold >= price {
		return false
	}
	if !h.hireRefused {
		h.hireRefused = true
		h.attentionMessage(2, "")
	}
	return true
}

// hireNotices posts the bribe's gold refusal (interact_play.go) through the
// one-time MESSAGE 2 gate.
func (h *hudRuntime) hireNotices(ps *playSession) {
	if ps == nil || ps.mp == nil || ps.mp.script == nil || ps.mp.script.fac == nil || !ps.mp.script.fac.stats.goldShort {
		return
	}
	ps.mp.script.fac.stats.goldShort = false
	h.hireGoldRefused(0, 1)
}

// foodPickupRefused is the S7_food branch of 0x49DA30 (item class 0xF): with
// the script flag (set_food_can_be_picked, 0x659CE0) clear the item stays and
// MESSAGE 3 is posted; true = pickup refused.
func (h *hudRuntime) foodPickupRefused(itemName string, foodCanBePicked bool) bool {
	if len(itemName) < 7 || !strings.EqualFold(itemName[:7], "S7_food") || foodCanBePicked {
		return false
	}
	h.attentionMessage(3, "")
	return true
}

// swordSocketed is the tail of the socket UI 0x6DE590: after a successful
// socket into the weapon named Saint-Catherine-de-Fierbois (case-insensitive)
// MESSAGE 4 names the socketed item.
func (h *hudRuntime) swordSocketed(weaponName, itemName string) bool {
	if !strings.EqualFold(weaponName, "Saint-Catherine-de-Fierbois") {
		return false
	}
	h.attentionMessage(4, itemName)
	return true
}
