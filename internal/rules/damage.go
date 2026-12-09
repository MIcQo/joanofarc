package rules

// Melee and ranged damage [S09 section 3.2/3.3, 0x5104F0, 0x509950, 0x510BF0,
// 0x509E90]. Pure float32 functions. Hero enhancer bonuses (upgradeBonus[n])
// are not modelled and count as 0, the k1/k2 skill factors default to 1.

// DamageConsts are the effective GAMEPLAY.RES values used by the formulas.
type DamageConsts struct {
	StrDam, DexDam, DefRat float32
	WpDamg, AmrDef, MorNor int
	FAttack, FDefend       int
	FallS, FallE           int
	DistP, AmrExDef        float32
	SieUDam                float32
	BlockAng               int
}

// Fighter is the per-unit input of a hit.
type Fighter struct {
	Strength, Dexterity, Defense, Morale int
	Armour                               int // armour level +0x15D
	WeaponValue                          int // melee weapon Damage
	RangedValue                          int // bow item Damage
	ActionDamage                         int // DAMAGE column of the action row
	OnPlayerNation                       bool
	HostileToPlayer                      bool
	IsMain                               bool // the controlled main character
	Combo                                int  // main character combo level (>= 1)
	Crit                                 bool
	LeaderLeadership                     int // < 0: no other leader
	ClassSiege                           bool
}

// MoraleFactor is (morale + 100 - MOR_NOR) / 100.
func (c DamageConsts) MoraleFactor(m int) float32 {
	return float32(m+100-c.MorNor) / 100
}

// MeleePower is 0x5104F0 steps 2-3: (str*STR_DAM + weapon - WP_DAMG + 100) *
// actionDamage / 100.
func (c DamageConsts) MeleePower(a Fighter) float32 {
	base := float32(a.WeaponValue - c.WpDamg + 100)
	return (float32(a.Strength)*c.StrDam + base) * float32(a.ActionDamage) / 100
}

// RangedPower is 0x510BF0: (dex*DEX_DAM + 100) * item / 100.
func (c DamageConsts) RangedPower(a Fighter) float32 {
	return (float32(a.Dexterity)*c.DexDam + 100) * float32(a.RangedValue) / 100
}

// Defence is the D term: moraleD * (def*(100-pierce)*DEF_RAT/100 + armour*AMR_DEF).
func (c DamageConsts) Defence(d Fighter, pierce int) float32 {
	return c.MoraleFactor(d.Morale) *
		(float32(d.Defense)*float32(100-pierce)*c.DefRat/100 + float32(d.Armour*c.AmrDef))
}

func (c DamageConsts) core(a, dd float32) float32 {
	half := (a - dd) / 2
	if half < 0 {
		half = 0
	}
	return a/2 + half
}

func (c DamageConsts) sides(dmg float32, a, d Fighter) float32 {
	if a.OnPlayerNation {
		dmg *= float32(c.FAttack) / 100
	}
	if d.OnPlayerNation {
		dmg *= float32(c.FDefend) / 100
	}
	if a.LeaderLeadership >= 0 {
		l := a.LeaderLeadership
		if l > 100 {
			l = 100
		}
		dmg *= float32(100+l) / 100
	}
	return dmg
}

// MeleeDamage is 0x509950 steps 2-9; diffD is the difficulty _D factor applied
// to attackers hostile to the player (1 otherwise).
func (c DamageConsts) MeleeDamage(a, d Fighter, diffD float32) int {
	p := c.MeleePower(a)
	if a.HostileToPlayer {
		p *= diffD
	}
	dmg := c.core(p*c.MoraleFactor(a.Morale), c.Defence(d, 0))
	if a.IsMain {
		if a.Crit {
			dmg *= 2
		}
		if a.Combo > 1 {
			dmg *= float32(a.Combo)
		}
	}
	return int(c.sides(dmg, a, d))
}

// Damage kinds of the ranged routine.
const (
	KindArrow     = 2
	KindSiege     = 0x40
	KindExplosive = 0x2000
)

// FallOff is the ranged distance factor (0x509E90 step 4).
func (c DamageConsts) FallOff(dist float32) float32 {
	switch {
	case dist >= float32(c.FallE):
		return c.DistP
	case dist > float32(c.FallS):
		return 1 - (dist-float32(c.FallS))*c.DistP/float32(c.FallE-c.FallS)
	}
	return 1
}

// RangedDamage is 0x509E90. armourLevel 3 vs kinds 0x40/0x2000 uses AMREXDEF.
func (c DamageConsts) RangedDamage(a, d Fighter, dist float32, kind int, diffD float32) int {
	p := c.RangedPower(a)
	if a.HostileToPlayer {
		p *= diffD
	}
	dmg := c.core(p*c.MoraleFactor(a.Morale), c.Defence(d, 0))
	if !d.ClassSiege {
		dmg *= c.FallOff(dist)
	}
	if d.Armour == 3 && (kind == KindSiege || kind == KindExplosive) {
		dmg *= c.AmrExDef
	}
	if kind == KindSiege {
		dmg *= c.SieUDam
	}
	return int(c.sides(dmg, a, d))
}

// IsGuarding reports GUARD1/2/R (0x2B-0x2D).
func IsGuarding(action int) bool { return action >= 0x2B && action <= 0x2D }

// Blocked: a guarding defender blocks when the attacker lies within
// [-BLOCKANG, BLOCKANG] of its facing (0x5048B0). rel is degrees, -180..180.
func (c DamageConsts) Blocked(action int, rel float32) bool {
	return IsGuarding(action) && rel >= -float32(c.BlockAng) && rel <= float32(c.BlockAng)
}

// Invulnerable: invincibility timer > 0 blocks every attack but DOWNATK (0x22).
func Invulnerable(timer int32, attackerAction int) bool {
	return timer > 0 && attackerAction != 0x22
}
