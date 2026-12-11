package rules

// Melee and ranged damage [S09 section 3.2/3.3, 0x5104F0, 0x509950, 0x510BF0,
// 0x509E90]. Pure float32 functions. Hero enhancer bonuses (upgradeBonus[n])
// are not modelled and count as 0; k2 defaults to 1 and k1 is per attacker
// action (see MeleeK1) [i4 section 1].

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
	// K1 is the 0x510750 skill factor of the attacker action (MeleeK1); 0 is
	// read as 1 (no factor).
	K1 float32
	// Enhancer terms of a unit with equipment (0 = no factor, read as 1):
	// WeaponMult = (q(7)+100)*0.01 on the slot weapon sum (0x5104F0/0x510BF0),
	// PowerMult = (q(8)+100)*0.01 on the whole power, ReduceMelee (0x510E80) and
	// ReduceRanged (0x510F10) are the victim's damage-sustained factors
	// [C i23 section 4].
	WeaponMult, PowerMult   float32
	ReduceMelee, ReduceRank float32
	// Mods marks the four factors above as set: a genuine 0.0 (for example
	// 100% damage reduction) then stays 0.0 instead of reading as unset [C i23].
	Mods bool
	// RangedAmmo: an ammo item is equipped, the ranged power divides by 200
	// instead of 100 (0x510BF0, RangedValue then is bow + ammo).
	RangedAmmo bool
}

// modOne reads an enhancer factor: unset (0 without Mods) is 1.
func modOne(set bool, f float32) float32 {
	if f == 0 && !set {
		return 1
	}
	return f
}

// RangedK1 is 0x510E40: skill kind 0xE with no learned skills, (0+10)/11. The
// player skill table is global, so every shooter gets it [C].
const RangedK1 = float32(10.0 / 11.0)

// MeleeK1 is 0x510750 for a unit without learned skills (the player skill
// table is global, so enemies get it too): actions whose kind looks up a skill
// give (0+10)/11; every other action gives 1 [i4 section 1, C].
func MeleeK1(action int) float32 {
	switch {
	case action == 0x1C, action == 0x22, action == 0x1D, action == 0x08, action == 0x19,
		action == 0x53, action >= 0x1E && action <= 0x21, action == 0x49:
		return 10.0 / 11.0
	}
	return 1
}

// PierceFor is the "pierce" of the D term [i4 section 1, asm 0x504F30]: 0 for
// |angle| <= 45, 20 up to 135, 40 behind (angle truncated toward zero, degrees
// from the victim's facing). rolled is the DOWNATK (0x22) roll: attackerAction
// 0x22 uses rolled instead (random 50..100, drawn by the caller).
func PierceFor(angle float32, attackerAction, rolled int) int {
	if attackerAction == 0x22 {
		return rolled
	}
	t := int(angle) // trunc
	if t < 0 {
		t = -t
	}
	switch {
	case t <= 45:
		return 0
	case t <= 135:
		return 20
	}
	return 40
}

// MoraleFactor is (morale + 100 - MOR_NOR) / 100.
func (c DamageConsts) MoraleFactor(m int) float32 {
	return float32(m+100-c.MorNor) / 100
}

// MeleePower is 0x5104F0 steps 2-3: (str*STR_DAM + weapon - WP_DAMG + 100) *
// actionDamage / 100.
func (c DamageConsts) MeleePower(a Fighter) float32 {
	base := float32(a.WeaponValue)*modOne(a.Mods, a.WeaponMult) - float32(c.WpDamg) + 100
	return (float32(a.Strength)*c.StrDam + base) * float32(a.ActionDamage) / 100 * modOne(a.Mods, a.PowerMult)
}

// RangedPower is 0x510BF0: (dex*DEX_DAM + 100) * item / 100.
func (c DamageConsts) RangedPower(a Fighter) float32 {
	div := float32(100)
	if a.RangedAmmo {
		div = 200
	}
	return (float32(a.Dexterity)*c.DexDam + 100) * (float32(a.RangedValue) * modOne(a.Mods, a.WeaponMult)) / div * modOne(a.Mods, a.PowerMult)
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
// to attackers hostile to the player (1 otherwise). A = k1 * moraleA * power;
// pierce is the share of DEF ignored (PierceFor).
func (c DamageConsts) MeleeDamage(a, d Fighter, diffD float32, pierce int) int {
	p := c.MeleePower(a)
	if a.HostileToPlayer {
		p *= diffD
	}
	k1 := a.K1
	if k1 == 0 {
		k1 = 1
	}
	dmg := c.core(k1*c.MoraleFactor(a.Morale)*p, c.Defence(d, pierce)) * modOne(d.Mods, d.ReduceMelee)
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

// InstantKill is the FATAL_KILL branch of 0x509950: the damage is the victim's
// current HP (skipping power, defence, crit and combo), then the side and
// leader modifiers still apply [C 0x509950 LAB_00509af4].
func (c DamageConsts) InstantKill(a, d Fighter, hp int) int {
	return int(c.sides(float32(hp), a, d))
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
func (c DamageConsts) RangedDamage(a, d Fighter, dist float32, kind int, diffD float32, pierce int) int {
	p := c.RangedPower(a)
	if a.HostileToPlayer {
		p *= diffD
	}
	dmg := c.core(p*c.MoraleFactor(a.Morale)*RangedK1, c.Defence(d, pierce)) * modOne(d.Mods, d.ReduceRank)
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

// IsGuarding reports the blocking actions: exactly 0x2B and 0x2D, not 0x2C
// [i4 section 1, C 0x5048B0].
func IsGuarding(action int) bool { return action == 0x2B || action == 0x2D }

// Blocked: a guarding defender blocks when the attacker lies within
// [-BLOCKANG, BLOCKANG] of its facing (0x5048B0), inclusive, with no chance
// roll (BLOCKPER only drives the AI's decision to guard). rel is degrees.
func (c DamageConsts) Blocked(action int, rel float32) bool {
	return IsGuarding(action) && rel >= -float32(c.BlockAng) && rel <= float32(c.BlockAng)
}

// Invulnerable: invincibility timer > 0 blocks every attack but DOWNATK (0x22).
func Invulnerable(timer int32, attackerAction int) bool {
	return timer > 0 && attackerAction != 0x22
}

// ComboPressAccepted is the hero combo window [i4 section 6, 0x4367C0]: a
// press during an attack counts only when START_TIME <= dt < END_TIME of the
// current action row, dt being ms since the attack started.
func ComboPressAccepted(dt, startTime, endTime int) bool {
	return dt >= startTime && dt < endTime
}

// UntouchableAction lists victim actions no melee/arrow can hit: energy
// attacks 0x1E-0x21, rush 0x53 and mount bumps 0x4F-0x52 [i4 section 1].
func UntouchableAction(a int) bool {
	return a >= 0x1E && a <= 0x21 || a == 0x53 || a >= 0x4F && a <= 0x52
}

// KnockScale is the knock-back force multiplier by the victim's action after
// the reaction: x2 for H_DROP (0x4E), x0.7 for DNATKED (0x29) [i4 section 2].
func KnockScale(action int) float32 { return KnockScaleFor(action, ForceMelee) }

// ForceKind is the hit-event family that launches the victim (0x75D540).
type ForceKind int

// Force families: melee (event 1), arrow/bolt (events 2, 0x40), explosive
// (event 0x2000).
const (
	ForceMelee ForceKind = iota
	ForceArrow
	ForceExplosive
)

// KnockScaleFor is the launch scale of the victim's action by force family
// [C i23 section 5]: H_DROP (0x4E) 2.0 melee / 2.5 arrow / 3.0 explosive,
// DNATKED (0x29) 0.7 for every family.
func KnockScaleFor(action int, k ForceKind) float32 {
	switch action {
	case 0x4E:
		switch k {
		case ForceArrow:
			return 2.5
		case ForceExplosive:
			return 3
		}
		return 2
	case 0x29:
		return 0.7
	}
	return 1
}

// Knock-back body mass and force-hold time [i4 section 2, 0x6B11A0].
const (
	KnockMass = 60
	KnockMs   = 100
)
