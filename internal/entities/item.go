package entities

import (
	"bytes"
	"encoding/binary"
)

// ItemBaseSize is the base item record size written by 0x481BA0 (S12 §3.5).
const (
	ItemBaseSize       = 0xBE
	ItemOffSub9EPtr    = 0x9E // u32 -> rec[0x12] + rec[0x40] + (rec40[+0x24] != 0 -> u16)
	ItemOffTailA2Ptr   = 0xA2 // u32 -> u16
	ItemSub40Size      = 0x40
	ItemSub40OffTail24 = 0x24 // u32 -> u16
)

// ItemClassExtraSize maps item class tags to the byte length of their derived
// extra record in .SAV section 10 (S12 §3.5). -1 indicates base-only (no extra
// record).
var ItemClassExtraSize = map[uint16]int{
	1:  0x19,
	2:  0xC,
	3:  0xC,
	6:  -1,
	10: 0xB,
	17: -1,
	20: -1,
}

// Item represents an entity in item_array (.SAV section 10, S06 §3.1, S12 §3.5).
type Item struct {
	Class        uint16
	Raw          [ItemBaseSize]byte
	ModelPath    string // decoded path without trailing NUL
	ModelPathRaw []byte // exact raw bytes incl. NUL when loaded from a save
	SubHead      *[EquippedItemRecSize]byte
	SubRec       *[ItemSub40Size]byte
	SubTail      *uint16
	Tail         *uint16
	Extra        []byte // derived per-class extra record (nil when base-only)
}

// SyncToRaw updates pointer-as-flag fields on freshly constructed items without
// overwriting retail pointers.
func (it *Item) SyncToRaw() {
	if it.SubHead != nil && it.SubRec != nil && binary.LittleEndian.Uint32(it.Raw[ItemOffSub9EPtr:]) == 0 {
		binary.LittleEndian.PutUint32(it.Raw[ItemOffSub9EPtr:], 1)
	}
	if it.SubRec != nil && it.SubTail != nil && binary.LittleEndian.Uint32(it.SubRec[ItemSub40OffTail24:]) == 0 {
		binary.LittleEndian.PutUint32(it.SubRec[ItemSub40OffTail24:], 1)
	}
	if it.Tail != nil && binary.LittleEndian.Uint32(it.Raw[ItemOffTailA2Ptr:]) == 0 {
		binary.LittleEndian.PutUint32(it.Raw[ItemOffTailA2Ptr:], 1)
	}
	if len(it.ModelPathRaw) == 0 && it.ModelPath != "" {
		it.ModelPathRaw = append([]byte(it.ModelPath), 0)
	}
}

// SyncFromRaw derives ModelPath from ModelPathRaw.
func (it *Item) SyncFromRaw() {
	if len(it.ModelPathRaw) > 0 {
		raw := it.ModelPathRaw
		if idx := bytes.IndexByte(raw, 0); idx >= 0 {
			raw = raw[:idx]
		}
		it.ModelPath = string(raw)
	}
}

// EnhancerEffect identifies one of the 23 upgradeBonus[n] indices from S06 §3.1.
type EnhancerEffect int

const (
	EffectMaxHitPoint            EnhancerEffect = 1
	EffectMaxEnergyPoint         EnhancerEffect = 2
	EffectStrength               EnhancerEffect = 3
	EffectDexterity              EnhancerEffect = 4
	EffectDefense                EnhancerEffect = 5
	EffectLeadership             EnhancerEffect = 6
	EffectWeaponDamage           EnhancerEffect = 7
	EffectWeaponDamageMultiplier EnhancerEffect = 8
	EffectReduceMeleeDamage      EnhancerEffect = 9
	EffectArrowDeflectOff        EnhancerEffect = 10
	EffectAttackADamage          EnhancerEffect = 11
	EffectAttackBDamage          EnhancerEffect = 12
	EffectJumpBDamage            EnhancerEffect = 13
	EffectRushAttackDamage       EnhancerEffect = 14
	EffectDownAttackDamage       EnhancerEffect = 15
	EffectRangeDistance          EnhancerEffect = 16
	EffectRateOfFire             EnhancerEffect = 17
	EffectMoraleBase             EnhancerEffect = 18
	EffectMoraleDrop             EnhancerEffect = 19
	EffectFatalKill              EnhancerEffect = 20
	EffectEPConsume              EnhancerEffect = 21
	EffectDamageSustained        EnhancerEffect = 22
	EffectTroopSize              EnhancerEffect = 23
)

// EnhancerValue computes the per-item bonus value for an enhancer at itemLevel:
//
//	value = baseVal + (itemLevel - minLevel) * incVal   (S06 §3.1, 0x4A4200)
func EnhancerValue(baseVal, incVal, itemLevel, minLevel int) int {
	return baseVal + (itemLevel-minLevel)*incVal
}

// EnhancerBonus is a single active effect contribution to combine.
type EnhancerBonus struct {
	Effect EnhancerEffect
	Value  int
}

// CombineEnhancerBonuses aggregates equipped enhancer effects into the
// 24-element upgradeBonus table using the exact combine rules documented in
// S06 §3.1 (0x497E10): add, compound, diminishing, max, multiply.
func CombineEnhancerBonuses(bonuses []EnhancerBonus) [24]int {
	var total [24]int
	total[EffectMoraleDrop] = 100
	total[EffectEPConsume] = 100

	for _, b := range bonuses {
		if b.Effect < 1 || b.Effect > 23 {
			continue
		}
		v := b.Value
		c := total[b.Effect]
		switch b.Effect {
		case EffectMaxHitPoint, EffectMaxEnergyPoint,
			EffectStrength, EffectDexterity, EffectDefense, EffectLeadership,
			EffectFatalKill:
			total[b.Effect] = c + v
		case EffectWeaponDamage, EffectWeaponDamageMultiplier, EffectArrowDeflectOff,
			EffectAttackADamage, EffectAttackBDamage, EffectJumpBDamage,
			EffectRushAttackDamage, EffectDownAttackDamage,
			EffectRangeDistance, EffectRateOfFire, EffectTroopSize:
			// compound: c += (c + 100) * v / 100
			total[b.Effect] = c + (c+100)*v/100
		case EffectReduceMeleeDamage, EffectDamageSustained:
			// diminishing: c += (100 - c) * v / 100
			total[b.Effect] = c + (100-c)*v/100
		case EffectMoraleBase:
			if v > c {
				total[b.Effect] = v
			}
		case EffectMoraleDrop:
			// 0x497E10 combine for 0x13: start 100, becomes 0 as soon as any
			// active enhancer has a non-zero value (protection flag) [C g5 Q2.19].
			if v != 0 || c == 0 {
				total[b.Effect] = 0
			}
		case EffectEPConsume:
			// starts at 100; multiply c * v / 100
			total[b.Effect] = c * v / 100
		}
	}
	return total
}
