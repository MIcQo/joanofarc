package resources

import (
	"strings"

	"joanofarc/internal/format/text"
)

// Item enhancer effects and requirements (item.res). An item lists its effects
// as repeated AdditionalEffectType/Value/IncValue groups: the first group is
// the primary effect (type record +0x4A/+0x4E/+0x52), the following ones the
// secondary list (+0x251, 12-byte {type, value, inc}). Requirements are the
// repeated EffectiveRequirementType/Value/IncValue/EffectiveWhen groups
// (+0x249, 16-byte {type, V, I, flag}) [C i16 Q5.1-Q5.3].

// ItemEffect is one enhancer effect of an item.
type ItemEffect struct {
	Type       int // 0x4A45F0 enhancer id, 0 = unknown / NONE
	Value, Inc int
}

// ItemRequirement is one EffectiveRequirement group; Over is the flag of
// EffectiveWhen: OVER (the unit's value must be at least the threshold),
// otherwise the value must not exceed it.
type ItemRequirement struct {
	Type       int // 1 HP, 2 EP, 3 STR, 4 DEX, 5 DEF, 6 LEAD, 0x12 morale base
	Value, Inc int
	Over       bool
}

// enhancerNames is the name table of 0x4A45F0 (index = effect id).
var enhancerNames = []string{
	"", "MAX_HIT_POINT", "MAX_ENERGY_POINT", "STRENGTH", "DEXTERITY", "DEFENSE", "LEADERSHIP",
	"WEAPON_DAMAGE", "WEAPON_DAMAGE_MULTIPLIER", "REDUCE_MELEE_DAMAGE_SUSTAINED", "ARROW_DEFLECT_OFF",
	"A_ATTACK_DAMAGE", "B_ATTACK_DAMAGE", "JUMP_ATTACK_B_DAMAGE", "RUSH_ATTACK_DAMAGE", "DOWN_ATTACK_DAMAGE",
	"RANGE_DISTANCE", "RATE_OF_FIRE", "MORALE_BASE", "MORALE_DROP", "FATAL_KILL", "EP_CONSUME",
	"DAMAGE_SUSTAINED", "TROOP_SIZE",
}

// EnhancerTypeByName resolves an item.res effect/requirement type name; 0 when
// unknown (0x18 "NONE" also reads as 0).
func EnhancerTypeByName(name string) int {
	name = strings.ToUpper(strings.TrimSpace(name))
	for i := 1; i < len(enhancerNames); i++ {
		if enhancerNames[i] == name {
			return i
		}
	}
	return 0
}

// itemEffectsFrom walks the ordered pairs of an item payload and groups the
// repeated effect and requirement keys. Effects[0] is always the primary
// effect: DamageType (parsed by the enhancer-name parser 0x4A45F0), Damage and
// IncDamage (type record +0x4A/+0x4E/+0x52, also the weapon value of 0x4A41C0);
// every AdditionalEffect group follows as the secondary list [C 0x4A0160].
func itemEffectsFrom(pairs []text.KeyValuePair, damage, incDamage int, damageType string) (fx []ItemEffect, rq []ItemRequirement) {
	fx = []ItemEffect{{Type: EnhancerTypeByName(damageType), Value: damage, Inc: incDamage}}
	for _, p := range pairs {
		switch strings.ToLower(p.Key) {
		case "additionaleffecttype":
			fx = append(fx, ItemEffect{Type: EnhancerTypeByName(p.Value)})
		case "additionaleffectvalue":
			if n := len(fx); n > 0 {
				fx[n-1].Value = cAtoi(p.Value)
			}
		case "additionaleffectincvalue":
			if n := len(fx); n > 0 {
				fx[n-1].Inc = cAtoi(p.Value)
			}
		case "effectiverequirementtype":
			rq = append(rq, ItemRequirement{Type: EnhancerTypeByName(p.Value)})
		case "effectiverequirementvalue":
			if n := len(rq); n > 0 {
				rq[n-1].Value = cAtoi(p.Value)
			}
		case "effectiverequirementincvalue":
			if n := len(rq); n > 0 {
				rq[n-1].Inc = cAtoi(p.Value)
			}
		case "effectivewhen":
			if n := len(rq); n > 0 {
				rq[n-1].Over = strings.EqualFold(strings.TrimSpace(p.Value), "OVER")
			}
		}
	}
	return
}

// EffectValue is 0x4A4200: the value of enhancer type t of the item at level
// (primary effect first, then the secondary list), ok false when absent.
func (d ItemDef) EffectValue(t, level int) (int, bool) {
	for _, e := range d.Effects {
		if e.Type == t {
			return e.Value + (level-d.MinLevel)*e.Inc, true
		}
	}
	return 0, false
}

// ByID is the 1-based item type lookup (0x425CE0).
func (c *ItemCatalogue) ByID(id int) (ItemDef, bool) {
	if c == nil || id < 1 || id > len(c.Items) {
		return ItemDef{}, false
	}
	return c.Items[id-1], true
}

// WeaponValue is 0x4A41C0: Damage + (level - MinLevel) * IncDamage.
func (d ItemDef) WeaponValue(level int) int {
	return d.Damage + (level-d.MinLevel)*d.IncDamage
}
