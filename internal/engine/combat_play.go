package engine

import (
	"encoding/binary"
	"math"
	"strconv"
	"strings"

	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/rules"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
	"joanofarc/internal/world"
)

// combatSim resolves fights (M9): melee hit windows on the attack clips,
// damage, HP, stability / knock-down / stand-up, death, and arrows. It owns
// the combat state of every drawn unit and of the hero, independent of the AI
// runtime (so -no-ai still lets the hero hurt idle enemies). All rolls use the
// sim RNG in a fixed order: attackers ascending recno, then victims ascending
// recno, then projectiles in spawn order.
type combatSim struct {
	ps      *playSession
	ladders []ladderItem // class-0xB stage items (ladder_play.go)
	rng     *rng.LCG
	dc      rules.DamageConsts
	cc      rules.CombatConsts
	arw     resources.ProjectileParams
	projs   map[string]resources.ProjectileParams // THROWI rows by family prefix
	items   *resources.ItemCatalogue
	aim     rules.AimConsts
	diffD   float32
	// jumpMaxD is JUMPMAXD (ms of key hold that ends the jump charge).
	jumpMaxD int
	// peffR is PEFF_R and wakes the per-unit water-wake state (water_wake.go).
	peffR int16
	wakes map[int]*waterWake
	// clbIdle is CLB_IDLE: ms after a ladder detach before the unit can act.
	clbIdle int
	// minDexS/maxDexS are MINDEXS/MAXDEXS (dexterity speed bonus range).
	minDexS, maxDexS int
	// DefChance is BLOCKPER * the _B (== _A) difficulty factor, in percent.
	DefChance  int
	AIDifficul float32
	// diff holds the four difficulty tiers and blockPer the BLOCKPER base, so
	// SetDifficulty can re-index them (DAT_00A57FC2).
	diff     resources.DifficultyMultipliers
	blockPer int
	level    int
	// Regen constants (0x52C490 phase 1): RECOV_HP/RECOV_T ms, RECOV_MP, DEF_HP_R.
	recovHP, recovT, recovMP int
	defHPR                   float32
	// onHit is the retaliation hook (0x75D540 step 1 and the +0x2DF bumps),
	// called by the AI runtime owner after a damaging hit on a living victim;
	// retarget is false when the victim is mid-attack (step 1 exemptions), bump
	// is +10 melee, +5 arrow.
	onHit func(victim, attacker *cunit, ranged bool, bump int)
	// onKnockdown doubles the victim's AI attack chance (+0x2DF <<= 1).
	onKnockdown func(victim *cunit)
	// onBlast is the +0x2DF += 10 of 0x505650 (keg blast, event 0x4000 from an
	// item source; no +0x102 gate), installed by the AI runtime.
	onBlast func(victim *cunit)
	clock   uint32
	units   map[int]*cunit
	order   []int
	addUnit func(int, *missionActor, resources.UnitDef, bool, int16)
	hero    int
	shots   []*shot
	// shotSlots is the recno space of throw_item_array 0xA48500 (0x5857A0
	// LIFO reuse) for the live shots; see shot_slots.go.
	shotSlots shotSlotArray
	// sysClock is the engine clock whose GameTimeMS is the game clock
	// DAT_00A500BA (sys+0x32, seeded with timeGetTime, never 0 [C 0x499960])
	// that the launch 0x5133E0 stamps into record +0x14.
	sysClock *Clock

	// T2 kill handler: constants, game type (DAT_00A58FA7, 2 = skip rule),
	// the hero hit-combo counter (DAT_00A5BA62) and the hooks below.
	kc       killConsts
	arrAccu  int // ARR_ACCU: aim noise range (shot_aim.go)
	gameType int
	hitCombo int
	combo    ui.ComboWidget // hit-combo widget 0x702740 (resets hitCombo)
	// grantXP is 0x5229A0's per-recipient part (XP, command points, level-up);
	// wireProgress sets it to the script host's AddExperience.
	grantXP func(rec, xp int)
	// dropTreasure is the item spawn of 0x50AFE0 at the victim's position
	// [H: spawn internals 0x456CD0 / 0x464030 and the unique-random list are
	// unresolved, i14 Q1.7; nil = no drop].
	dropTreasure func(v *cunit, item, variant int, pos [3]float32)
	// heal is the AI auto-heal 0x4FD980 (called when a hit leaves the victim
	// alive); inDanger is INDANGER.
	heal func(v *cunit) bool
	// cancelOrders is 0x528300(unit) (the AI runtime clears the order queue);
	// switchHero is 0x432300(0) for the dead non-JOAN main character (the port
	// controls one hero per session, so it is only counted by SwapRequests).
	cancelOrders func(rec int)
	switchHero   func(dead *cunit)
	SwapRequests int
	inDanger     float32
	Reaped       int

	Hits, Blocks, Kills, Knockdowns, ArrowHits, Shots int
	AreaHits                                          int // units hit by a ground-impact area event (shotAreaUnits)

	// structs are the destructible structures (destructible.go, nil = none);
	// StructHits counts damaging structure events, BoxDrops opened box
	// contents and KegBlasts the unit halves of keg explosions.
	structs *structure.Set
	// animTrigs are the stage PLAY_ANIMATION trigger records (trigger_tick.go).
	animTrigs []*animTrigger
	// scene is the scene sector list of the mission world and unitCell the
	// sector each unit is linked to (unit +0x345, index + 1; scene_cells.go).
	scene    *sceneCells
	unitCell map[int]int
	// shown latches the unit show 0x442820 per recno (showLabels).
	shown map[int]bool
	// itemBodies are the physics bodies of the NeedCollision stage objects
	// outside the structure set (stageItemBodies, struct_nav.go).
	itemBodies []physics.Solid
	// vf / bounds: the data the item aim reads model bounds from (shot_aim.go).
	vf                              *vfs.FS
	bounds                          map[string]float32
	StructHits, BoxDrops, KegBlasts int
	// WakeEmits counts the water-wake scripts spawned (water_wake.go).
	WakeEmits int
	// TreasureDrops / BoxContents count items put on the floor
	// (ground_pickup.go).
	TreasureDrops, BoxContents int
}

// swing is one attack clip's hit resolution state.
type swing struct {
	action int
	hit    *animation.HitScript
	dmg    int          // action row DAMAGE column
	done   map[int]bool // energy attacks only (windowed path)
	prevMs int
	// fired: the one-shot melee event already ran (hit event once per swing at
	// StartTime, EndTime unused [i4 section 3]).
	fired bool
	// light: the swing is a light ('A') combo hit; it cannot hit downed units.
	// The hero's LIGHT clip is 'A'; AI combo letters are undecoded, so AI
	// swings count as 'B' (they may hit downed units).
	light bool
	// letter is the current chain letter: the last letter of the row's combo
	// string (the enhancer index of 0x510750 reads it), 0 for rows without one.
	letter byte
	// rowStart/rowEnd: START_TIME/END_TIME of the action row (hero combo window).
	rowStart, rowEnd int
}

type cunit struct {
	rec int
	act *missionActor // nil for the hero
	// clbStamp is unit+0x20F: game clock ms of the last ladder detach
	// (0x4FAB10 / 0x42D450); 0 = never.
	clbStamp uint32
	hero     bool
	nation   int16
	class    int
	ranking  int
	code     string  // unit type code (AUTOBOW takes no knock-back)
	special  string  // unit.res Special column, upper case (HORSE, ANIMAL, ...)
	name     string  // unit.res Name (type +0xB4)
	trig     uint32  // type +0x11C TriggerType mask (overhead bar filter 0x6443)
	wrange   float32 // weapon range added to the hit range (item +0x32)
	downHit  bool    // already hit by a DOWN attack (+0x1E1)
	radius   float32
	height   float32
	char     *animation.Character
	anim     *animation.Animator
	hp, maxH int
	ep, maxE int
	str, dex int
	def      int
	morale   int
	lead     int
	armour   int
	weapon   int
	ranged   int
	tier     int

	stability int
	stabStamp uint32
	lock      int32
	invinc    int32
	action    int // combat-owned action id; 0 = none
	flag      int32
	sw        *swing

	knock    physics.KnockSlot
	knockDir [2]float32
	knockF   [3]float32 // the force vector of the active knock (0x6B11A0 slot +0x21C)
	// deathKnock is the launch of the death routine, staged by onDeath and
	// applied by die (combat_kill.go deathImpulse).
	deathKnock *deathKnock
	// hop is the actor's vertical knock arc (metres above the ground);
	// hopZ the stage units currently added to the position.
	hop     physics.Body
	hopZ    float32
	hopping bool

	// hpStamp/epStamp are the regen timestamps (+0x118 / +0x151), advanced by
	// whole intervals so regen is independent of the frame length.
	hpStamp, epStamp uint32

	// enhBusy marks the enhancer types being folded (recursion guard).
	enhBusy uint32

	// exp is unit.res Experience (type +0x15D); died/diedAt the OnDeath stamp.
	exp    int
	died   bool
	diedAt uint32
	// noColl, noShadow: collision kind none (+0xB8 = 0) and the stencil shadow
	// caster flag cleared (+0xFD = 0) by set_unit_dead 0x656410 [C i59 Q2].
	// noColl is read by unitSolid (the model overlap 0x6A31D0); the port
	// draws no per-actor stencil shadow.
	noColl, noShadow bool
	// shape is the type's CollisionType block (shot_hits.go), read once.
	shape *unitShape
	// bodyPlaced: the unit's physics body has been awake and holds a walk
	// polygon (+0x20E) on mesh bodyNav (+0x212); bodyPoly is that polygon for
	// the main character and units without a mission actor (stepBodies,
	// struct_nav.go).
	bodyPlaced bool
	bodyNav    *world.NavMesh
	bodyPoly   *world.NavPoly
	bodyFloor  float32 // +0x218: the floor of bodyPoly at the relocation
	bodyEpoch  uint32  // combatSim.bodyEpoch at the placement
	// ghost is the translucent mode of a mount after H_DROP (+0x1EC), until
	// ghostAt (+0x1ED) and a free place; ghosted stays set once it has been
	// (unit_ghost.go).
	ghost, ghosted bool
	ghostAt        uint32
}

type shot struct {
	pr      *physics.Projectile
	shooter int
	// recno is the shot's throw_item_array slot (shot_slots.go), 1-based;
	// launch the game clock at launch (record +0x14).
	recno  int32
	launch uint32
	// noBody marks a record restored from a save: 0x482E00 zeroes its body
	// pointer, so it never moves and the next 0x4913C0 sweep deletes it if
	// launched; raw keeps the loaded record for a re-save (shot_slots.go).
	noBody bool
	raw    *[savecompat.ThrowItemSize]byte
	origin [3]float32
	dead   bool
	fam    int // projectile family (physics.FamARW..FamCAN; shot_hits.go)
	// model is the ammo item's flight model name (shot_draw.go), "" for none.
	model string
	// dir is the launch velocity: families 0, 3, 4, 5 keep this orientation
	// (i58 Q4), families 1 and 2 follow the velocity.
	dir [3]float32
	// trail is the shot's slash trail (shot_draw.go shotTrail), nil for none;
	// trailTex its blur texture name.
	trail    *rendering.SlashTrail
	trailTex string
	// hitC / hitR are the flight item's collision sphere, model-local centre
	// and radius (shotSphere), set by addShot.
	hitC [3]float32
	hitR float32
}

// Fallen-action helpers.
func isReaction(a int) bool {
	switch a {
	case 0x23, 0x26, 0x27, 0x28, rules.ActionStandUp:
		return true
	}
	return false
}

// hitSet is 0x6512D0: {0x23-0x28, 0x40-0x42, 0x29, 0x2A}.
func inHitSet(a int) bool {
	return (a >= 0x23 && a <= 0x28) || (a >= 0x40 && a <= 0x42) || a == 0x29 || a == 0x2A
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func (e *Engine) newCombatSim(ps *playSession) (*combatSim, error) {
	gp, err := resources.LoadGameplay(e.FS, e.Config.Rules.FixOriginalQuirks)
	if err != nil {
		return nil, err
	}
	items, _ := resources.LoadItems(e.FS)
	cb := &combatSim{
		ps: ps, rng: e.RNG.Sim, units: map[int]*cunit{}, hero: int(ps.recno), AIDifficul: 1, diffD: 1, sysClock: e.Clock,
	}
	cb.dc = rules.DamageConsts{
		StrDam: gp.StrDam, DexDam: gp.DexDam, DefRat: gp.DefRat, WpDamg: gp.WpDamg, AmrDef: gp.AmrDef,
		MorNor: gp.MorNor, FAttack: gp.FAttack, FDefend: gp.FDefend, FallS: gp.FallS, FallE: gp.FallE,
		DistP: gp.DistP, AmrExDef: gp.AmrExDef, SieUDam: gp.SieUDam, BlockAng: gp.BlockAng,
	}
	cb.cc = rules.CombatConsts{
		EgAtkMP: gp.EgAtkMP, EgAtkHP: gp.EgAtkHP, TFallF: gp.TFallF, VFallF: gp.VFallF, FFallR: gp.FFallR,
		ArrFall: gp.ArrFall, FellDur: gp.FellDur, InvcDur: gp.InvcDur, ChainPro: gp.ChainPro, MaxCom: gp.MaxCom,
		DefFall: gp.DefFall,
	}
	cb.arw = gp.Projectiles["ARW"]
	cb.projs = gp.Projectiles
	cb.jumpMaxD = gp.JumpMaxD
	cb.peffR = gp.PeffR
	cb.clbIdle = gp.ClbIdle
	cb.minDexS, cb.maxDexS = gp.MinDexS, gp.MaxDexS
	cb.items = items
	cb.aim = rules.AimConsts{R: gp.AimR, MaxDist: gp.AimMxD, HalfAngle: gp.AimHA}
	cb.kc = killConstsOf(gp)
	cb.arrAccu = gp.ArrAccu
	cb.inDanger = gp.InDanger
	cb.diff, cb.blockPer = gp.Difficulty, gp.BlockPer
	cb.recovHP, cb.recovT, cb.recovMP, cb.defHPR = gp.RecovHP, gp.RecovT, gp.RecovMP, gp.DefHPR
	cb.SetDifficulty(e.loadDifficulty())
	weaponOf := func(code string) int {
		if items == nil || code == "" {
			return 0
		}
		d, ok := items.ByCode(code)
		if !ok {
			return 0
		}
		return d.Damage
	}
	// weaponRange is the item range (+0x32, "Range"); 0 for most items.
	weaponRange := func(code string) float32 {
		if items == nil || code == "" {
			return 0
		}
		d, ok := items.ByCode(code)
		if !ok {
			return 0
		}
		f, _ := strconv.ParseFloat(strings.TrimSpace(d.Raw["range"]), 32)
		return float32(f)
	}
	cb.addUnit = func(rec int, act *missionActor, def resources.UnitDef, hero bool, nation int16) {
		r := def.Raw
		cu := &cunit{
			rec: rec, act: act, hero: hero, nation: nation, char: nil,
			class: unitClassID(r["unitclass"]), ranking: rankingID(r["ranking"]),
			radius: radiusOf(def), height: def.Height,
			hp: atoi(r["hp"]), ep: atoi(r["ep"]), str: atoi(r["strength"]), dex: atoi(r["dexterity"]),
			def: atoi(r["defense"]), morale: atoi(r["morale"]), lead: atoi(r["leadership"]),
			armour: atoi(r["earmorid"]), weapon: weaponOf(r["pweaponid"]) + weaponOf(r["sweaponid"]), ranged: weaponOf(r["prangeweaponid"]),
			stability: 100, code: def.Code, special: strings.ToUpper(strings.TrimSpace(r["special"])), exp: atoi(r["experience"]),
			name:   strings.TrimSpace(r["name"]),
			wrange: max(weaponRange(r["pweaponid"]), weaponRange(r["sweaponid"])),
			trig:   def.TriggerMask,
		}
		if cu.height <= 0 {
			cu.height = 78
		}
		cu.maxH, cu.maxE = cu.hp, cu.ep
		if ps.mp.script != nil {
			if u, ok := ps.mp.ents.Units.Get(int32(rec)); ok {
				cu.hp = int(u.HP)
				if u.BaseMaxHP > 0 { // +0x13D is max HP; +0x139 is an HP mirror [C i23]
					cu.maxH = int(u.BaseMaxHP)
				}
				cu.ep, cu.maxE = int(u.Energy), int(u.MaxEnergy)
				// The damage formula 0x509E90 reads the unit's armour level
				// +0x15D at hit time (l.36, l.70), so the record (spawn seed,
				// equip upgrade, carry-over) wins over the type's EArmorId,
				// which stays the fallback without a record [C i69 Q8].
				cu.armour = int(u.ArmorLevel)
			}
		}
		// tier (+0x104) = type Ranking (KING 5, GENERAL 4, CAPTAIN 3, CAVALRY 2,
		// ARCHER 1, else 0) [i4 section 4]; only >= 4 gets INVC_DUR.
		cu.tier = cu.ranking
		if hero {
			cu.char, cu.anim = ps.hero.char, ps.hero.anim
		} else {
			cu.char, cu.anim = act.char, act.anim
		}
		cb.units[rec] = cu
		cb.order = append(cb.order, rec)
		cb.syncRecord(cu)
	}
	for _, a := range ps.mp.actors {
		cb.addUnit(int(a.recno), a, a.unit, false, a.nation)
	}
	cb.addUnit(int(ps.recno), nil, ps.hero.unit, true, ps.heroNation())
	sortInts(cb.order)
	ps.mp.corpseAlpha = func(rec int) int { return cb.corpseAlpha(cb.units[rec]) }
	ps.mp.ghost = cb.ghostState      // unit_ghost.go
	ps.mp.shadowHero = cb.shadowHero // render_actor_fx.go
	return cb, nil
}

// SetDifficulty selects the difficulty tier (DAT_00A57FC2: 0 Easy, 1 Normal,
// 2 Hard, 3 Very hard; written by the options menus into CONFIG +0x0A). It
// re-indexes the _D damage, _A attack-chance and _B block factors. Values
// outside 0..3 clamp (the original's switch default leaves the base value).
func (cb *combatSim) SetDifficulty(level int) {
	level = min(max(level, 0), 3)
	cb.level = level
	cb.diffD = cb.diff.Damage[level]
	cb.AIDifficul = cb.diff.AI[level]
	cb.DefChance = int(float32(cb.blockPer) * cb.diff.Block[level])
}

// loadDifficulty reads the profile difficulty (CONFIG.DAT GameLevel, 0..3);
// Normal when the file is missing.
func (e *Engine) loadDifficulty() int {
	if e.FS != nil {
		if b, err := e.FS.ReadFile("CONFIG.DAT"); err == nil {
			if c, first := savecompat.LoadConfig(b, e.cpuMHz()); !first {
				return int(min(c.Difficulty(), 3))
			}
		}
	}
	return 1
}

func sortInts(s []int) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// refreshStats mirrors the hero's record attributes into the combat unit
// (strength +0x155, dexterity +0x157, defense +0x159, leadership +0x15B, max
// HP/EP): level-up and attribute-point spending (0x50D640) write the record,
// the damage formula reads cunit. Zero record values (never populated) are
// ignored; current HP/EP are untouched.
func (cb *combatSim) refreshStats(cu *cunit) {
	u, ok := cb.ps.mp.ents.Units.Get(int32(cu.rec))
	if !ok {
		return
	}
	le := func(off int) int { return int(binary.LittleEndian.Uint16(u.Raw[off:])) }
	if v := le(0x155); v > 0 {
		cu.str = v
	}
	if v := le(0x157); v > 0 {
		cu.dex = v
	}
	if u.Defense > 0 {
		cu.def = int(u.Defense)
	}
	if u.Leadership > 0 {
		cu.lead = int(u.Leadership)
	}
	if u.BaseMaxHP > 0 {
		cu.maxH = int(u.BaseMaxHP)
	}
	if u.MaxEnergy > 0 {
		cu.maxE = int(u.MaxEnergy)
	}
	cu.armour = int(u.ArmorLevel) // +0x15D, read at hit time by 0x509E90 [C i69 Q8]
	cu.wrange = cb.weaponRange(cu)
}

// weaponRange mirrors 0x5048B0 (lines 92-106) and 0x501190 (lines 684-706):
// the max Range (+0x32 in item.res) of the unit's active equipped melee weapon
// slots (eqSlot0, eqSlot1), falling back to cu.wrange when the unit has no
// equipment record or no melee weapon in those slots [C 0x5048B0, 0x501190].
func (cb *combatSim) weaponRange(cu *cunit) float32 {
	if cu == nil {
		return 0
	}
	eq := cb.equipment(cu)
	if eq == nil || cb.items == nil || weaponKind(eq) == 2 {
		return cu.wrange
	}
	var best float32
	found := false
	for _, slot := range [2]int{eqSlot0, eqSlot1} {
		id := slotType(eq, slot)
		if id == 0 {
			continue
		}
		if d, ok := cb.items.ByID(id); ok {
			found = true
			if f, err := strconv.ParseFloat(strings.TrimSpace(d.Raw["range"]), 32); err == nil && float32(f) > best {
				best = float32(f)
			}
		}
	}
	if !found {
		return cu.wrange
	}
	return best
}

// syncRecord mirrors the stats into the entity record.
func (cb *combatSim) syncRecord(cu *cunit) {
	if u, ok := cb.ps.mp.ents.Units.Get(int32(cu.rec)); ok {
		u.HP, u.BaseMaxHP, u.Energy, u.MaxEnergy = int32(cu.hp), int32(cu.maxH), int32(cu.ep), int32(cu.maxE)
		// ArmorLevel (+0x15D) is not written back: the sim never changes it,
		// the record is its source [C i69 Q8].
		u.Defense, u.Morale, u.Leadership = int16(cu.def), int16(cu.morale), int16(cu.lead)
		u.ActionID, u.InvincibilityTimer = int16(cu.action), cu.invinc
	}
}

func (cb *combatSim) pos(cu *cunit) [3]float32 {
	if cu.hero {
		return cb.ps.pos
	}
	return cu.act.pos
}

func (cb *combatSim) heading(cu *cunit) float32 {
	if cu.hero {
		return cb.ps.heading
	}
	return cu.act.heading
}

func (cb *combatSim) setPos(cu *cunit, p [3]float32) {
	if cu.hero {
		cb.ps.pos = p
		cb.ps.body.Z = p[2] / physics.UnitsPerMetre
		cb.ps.placeHero()
		return
	}
	cu.act.pos = p
	if cu.act.mover != nil {
		cu.act.mover.Pos = p
		cu.act.mover.Pos[2] -= cu.hopZ
	}
	cu.act.place()
}

// ---- queries ----------------------------------------------------------------

func (cb *combatSim) get(rec int) *cunit { return cb.units[rec] }

// dead is 0x42D0E0.
func (cb *combatSim) dead(rec int) bool {
	cu := cb.units[rec]
	return cu != nil && rules.IsDead(int32(cu.hp), cu.flag)
}

func (cb *combatSim) alive(cu *cunit) bool { return !rules.IsDead(int32(cu.hp), cu.flag) }

func (cb *combatSim) nation(u *cunit) int16 {
	return cb.ps.unitNation(int32(u.rec), u.nation)
}

// hostile is 0x5094D0(a, b): b's nation is non-zero and hostileNations. Used
// for AI targeting, arrow hits (hostile(victim, shooter): nation-0 shooters
// cannot shoot) and the hostile-to-player difficulty factor.
func (cb *combatSim) hostile(a, b *cunit) bool {
	nation := cb.nation(b)
	return nation != 0 && cb.ps.nationsHostile(cb.nation(a), nation)
}

// busy: the unit is in a hit/knock/stand-up/die action owned by combat.
func (cb *combatSim) busy(rec int) bool {
	cu := cb.units[rec]
	return cu != nil && (inHitSet(cu.action) || cu.action == rules.ActionStandUp)
}

func (cb *combatSim) actionOf(rec int) int {
	if cu := cb.units[rec]; cu != nil {
		return cu.action
	}
	return 0
}

func (cb *combatSim) aiControlled(cu *cunit) bool { return !cu.hero }

// relAngle is 0x505960: heading minus bearing to other, degrees -180..180
// [C i17 Q4.16] (a target to the left, CCW, gives a negative value).
func (cb *combatSim) relAngle(cu, other *cunit) float32 {
	a, b := cb.pos(cu), cb.pos(other)
	return wrap180(cb.heading(cu) - physics.HeadingTo(a, b))
}

// ---- actions ----------------------------------------------------------------

func (cb *combatSim) clip(cu *cunit, movement string) *animation.Action {
	if cu.char == nil || cu.char.Actions == nil {
		return nil
	}
	if a, ok := cu.char.Actions.Find(animation.ActionKey{Movement: movement}); ok && a.HasClip {
		return a
	}
	return nil
}

func (cb *combatSim) play(cu *cunit, movement string, loop bool) *animation.Action {
	a := cb.clip(cu, movement)
	if a == nil {
		return nil
	}
	cu.anim.Play(a.Library, a.Clip, clipStart(cu.anim, a, loop, false, cb.ps.simRand(), cu.hero))
	cb.ps.audio.actionSounds(cu.rec, cb.pos(cu), a, false) // SOUND columns at action start
	if cu.hero {
		cb.ps.current, cb.ps.oneShot = nil, false
	}
	return a
}

// clipDone is 0x5045F0 == 0: the clip finished (or there is none).
func (cb *combatSim) clipDone(cu *cunit) bool {
	if _, _, ok := cu.anim.Clip(); !ok {
		return true
	}
	return cu.anim.Finished()
}

func (cb *combatSim) toIdle(cu *cunit) {
	cu.action = 0
	if cu.hero {
		cb.ps.current = nil
		return
	}
	if a := cu.act; a != nil && a.idle != nil {
		a.anim.Play(a.idle.Library, a.idle.Clip, clipStart(a.anim, a.idle, true, false, cb.ps.simRand(), cb.ps.isMain(a.recno)))
	}
}

// BeginSwing starts hit resolution for an attack clip the caller started.
func (cb *combatSim) beginSwing(rec, action int, act *animation.Action) {
	cu := cb.units[rec]
	if cu == nil {
		return
	}
	sw := &swing{action: action, done: map[int]bool{}}
	if act != nil {
		sw.hit, sw.dmg = act.Hit, act.Row.Damage
		sw.rowStart, sw.rowEnd = act.Row.StartTime, act.Row.EndTime
		if c := strings.ToUpper(strings.TrimSpace(act.Row.Combo)); c != "" {
			sw.letter = c[len(c)-1]
		}
		// Any chain whose current letter is 'A' (A, AA .. AAAAA) is light, for
		// every attacker [C: 0x5048B0 l.61-72 reads buf[+0x226 + +0x233];
		// 0x501190 l.436-438 appends the letter for every unit; i53].
		sw.light = sw.letter == 'A'
	}
	cu.sw, cu.action = sw, action
	cb.actionStartFX(cu, act) // emitter slots 0 and 1 (particles_hooks.go)
}

func (cb *combatSim) endAttack(rec int) {
	if cu := cb.units[rec]; cu != nil && cu.sw != nil {
		cu.sw = nil
		if !inHitSet(cu.action) && cu.action != rules.ActionStandUp {
			cu.action = 0
		}
	}
}

func (cb *combatSim) setGuard(rec int, on bool) {
	cu := cb.units[rec]
	if cu == nil || inHitSet(cu.action) {
		return
	}
	switch {
	case on && cu.action == 0:
		cu.action = 0x2B
	case !on && rules.IsGuarding(cu.action):
		cu.action = 0
	}
}

// unitOffMount is the mount link +0x1E2 (0x430190 = nonzero): the unit rides a
// horse. A fall never clears it; only the interact key dismounts [C i23 s5].
const unitOffMount = 0x1E2

// mounted is 0x430190 [H: read as an i16 recno].
func (cb *combatSim) mounted(v *cunit) bool {
	r := cb.record(v)
	return r != nil && rdI16(r.Raw[:], unitOffMount) != 0
}

// heroLocked: the hero cannot act (reaction, down, stand-up or dead).
func (cb *combatSim) heroLocked() bool { return cb.busy(cb.hero) }

// heroSwing is the hero's attack in progress (nil when none).
func (cb *combatSim) heroSwing() *swing {
	if cu := cb.units[cb.hero]; cu != nil {
		return cu.sw
	}
	return nil
}

// ---- hits -------------------------------------------------------------------

// fighter builds the damage inputs of unit cu. Combo is the controller's combo
// level (ctl+0x9D, 0x509D40). Only the Chain key (controller key 21, 0x438820)
// raises it, and that key can never be pressed in the shipped game: the
// DEFAULTK "Chain" row has no key in any column, so the loader 0x4CAE70 stores
// 0xFFFF / 0xFF ("Not Available"), and the remap page 0x7478A0 skips the
// "Not Available" rows. 0x501190 resets it to 1 on every other main-character
// action, so the level is always 1 [C].
func (cb *combatSim) fighter(cu *cunit, actionDmg int) rules.Fighter {
	f := rules.Fighter{
		Strength: cb.effStr(cu), Dexterity: cb.effDex(cu), Defense: cb.effDef(cu), Morale: cu.morale, Armour: cu.armour,
		WeaponValue: cu.weapon, RangedValue: cu.ranged, ActionDamage: actionDmg,
		OnPlayerNation:  cb.nation(cu) == cb.nation(cb.units[cb.hero]),
		HostileToPlayer: cb.hostile(cu, cb.units[cb.hero]),
		IsMain:          cu.hero, Combo: 1, LeaderLeadership: -1,
		ClassSiege: cu.class == rules.ClassSiege,
	}
	if r := cb.record(cu); r != nil && cu.hero { // critical-attack flag +0x1B4 (i4, i16 Q4.5); no Go writer yet
		f.Crit = r.Raw[entities.UnitOffCritFlag] != 0
	}
	cb.weaponTerms(cu, &f)
	cb.reduceTerms(cu, &f)
	return f
}

// hitK1 is 0x510750: the skill factor of the attacker action times, for a unit
// with equipment, the per-action enhancer (A/B attack, jump, rush, down).
func (cb *combatSim) hitK1(a *cunit, action int, letterA bool) float32 {
	k := rules.MeleeK1(action)
	if cb.equipment(a) == nil {
		return k
	}
	return k * rules.ActionDamageFactor(action, letterA, func(t int) int { return cb.guarded(a, t) })
}

// instantKill is the FATAL_KILL draw of 0x509950: rolled for every attacker
// with an equipment object (every unit in the original), true when
// rand(100) < q(0x14).
func (cb *combatSim) instantKill(a *cunit) bool {
	r := int(cb.rng.Range(100))
	return cb.equipment(a) != nil && r < cb.guarded(a, rules.EnhFatalKill)
}

func (cb *combatSim) applyDamage(v *cunit, dmg int) {
	if dmg < 0 {
		dmg = 0
	}
	// 0x4FE510 "set HP": clamp to 0..maxHP; at 0 with +0x120 (Life) != 0 the
	// unit revives with full HP and the count drops [C i14 section 1 item 5].
	var raw []byte
	if r := cb.record(v); r != nil {
		raw = r.Raw[:]
		v.flag = int32(binary.LittleEndian.Uint32(raw[entities.UnitOffStateFlag:]))
	}
	v.hp = min(max(v.hp-dmg, 0), cb.effMaxH(v))
	if v.hp == 0 && v.flag != 0 {
		v.flag--
		v.hp = cb.effMaxH(v)
		if raw != nil {
			binary.LittleEndian.PutUint32(raw[entities.UnitOffStateFlag:], uint32(v.flag))
		}
	}
	cb.syncRecord(v)
}

// requestAction applies the 0x501190 down-state filter; returns false when
// the request is discarded.
func (cb *combatSim) requestAllowed(v *cunit, req int) (int, bool) {
	if !rules.InDownState(v.action) {
		return req, true
	}
	return rules.FilterDownRequest(req, v.lock, cb.aiControlled(v))
}

func (cb *combatSim) knockDown(v *cunit, from [3]float32, force float32) {
	if _, ok := cb.requestAllowed(v, rules.ActionKnockDn); !ok {
		return
	}
	if rules.InDownState(v.action) {
		return
	}
	if v.class == rules.ClassSiege || v.class == 9 { // 0x509000 skips siege and carts
		return
	}
	if cb.mounted(v) {
		cb.hDrop(v)
		return
	}
	cb.Knockdowns++
	v.sw = nil
	// 0x509000: n = 1 + (row 0x41 exists) + (row 0x42 exists), random(n) picks
	// 0x40 / 0x41 / 0x42; then the AI attack chance doubles (+0x2DF <<= 1).
	names := []string{"KNOCKDN"}
	for _, nm := range []string{"KNOCKDN2", "KNOCKDN3"} {
		if cb.clip(v, nm) != nil {
			names = append(names, nm)
		}
	}
	variant := int(cb.rng.Range(uint32(len(names))))
	v.action = rules.ActionKnockDn + variant
	if cb.onKnockdown != nil {
		cb.onKnockdown(v)
	}
	v.lock = int32(rules.FellLock(cb.cc, func(n int) int { return int(cb.rng.Range(uint32(n))) }))
	v.invinc = rules.InvincibilityOnKnockdown(cb.cc, v.tier, v.invinc)
	v.stability = 0
	v.downHit = false
	if cb.play(v, names[variant], false) == nil {
		cb.play(v, "DNATKED", false)
	}
}

// hDrop is the mounted fall: stability 0 on a rider requests H_DROP (0x4E)
// directly (0x501190(0x4E,0,1)) instead of the knock-down variants. The mount
// link +0x1E2 is left alone, so the rider stays mounted: the stand-up (0x3C)
// does not touch it either [C i23 section 5]. No variant roll and no attack
// chance doubling (those belong to 0x509000; 0x501190 entering 0x4E sets
// only the action, confirmed).
func (cb *combatSim) hDrop(v *cunit) {
	cb.Knockdowns++
	v.sw = nil
	v.action = rules.ActionHDrop
	v.lock = int32(rules.FellLock(cb.cc, func(n int) int { return int(cb.rng.Range(uint32(n))) }))
	v.invinc = rules.InvincibilityOnKnockdown(cb.cc, v.tier, v.invinc)
	v.stability = 0
	v.downHit = false
	if cb.play(v, "H_DROP", false) == nil {
		cb.play(v, "DNATKED", false)
	}
	cb.ghostMount(v) // 0x48B460 action 0x4E: the mount turns translucent (unit_ghost.go)
}

// clearGround is the probe 0x693170(model, unit +0x102) [C: dq.py f /
// dis.sh 0x693170, 0x6A31D0]: a walk polygon under the model's truncated
// position (0x6AAE70, groundUnder) and no other entry of the physics body
// list overlapping it (0x6A31D0 by the two collision kinds +0xB8: 1 sphere,
// 2 box, 3 cylinder through the pair tests of physics.Overlap; no alive
// filter). A model of kind 0 never overlaps, on either side: a ghosted mount
// and a killed unit do not block (struct_nav.go).
func (cb *combatSim) clearGround(v *cunit) bool {
	return cb.groundUnder(v) && !cb.bodiesOverlap(v, cb.unitSolid(v, false), nil)
}

// explosiveReaction is the 0x2000 branch of 0x75D540 [C i24 s5]: a mounted
// victim on clear ground falls (0x501190(0x4E,0,1) = H_DROP); a mounted victim
// with the probe blocked takes the angle flinch (0x75D540 l.278-313: the
// 0x509000 arm needs an unmounted victim); an unmounted one takes the
// 0x509000 knock-down.
func (cb *combatSim) explosiveReaction(v *cunit, from [3]float32, force float32) {
	if cb.mounted(v) {
		if cb.clearGround(v) {
			if _, ok := cb.requestAllowed(v, rules.ActionHDrop); ok && !rules.InDownState(v.action) {
				cb.hDrop(v)
			}
		} else if !rules.InDownState(v.action) {
			cb.angleFlinch(v, from)
		}
		return
	}
	cb.knockDown(v, from, force)
}

// angleFlinch is the flinch arm of 0x75D540 (l.278-313 / l.407-440): the
// reaction by the source's relative angle a = 0x505960 (|a| <= 45 0x23,
// -135 <= a < -45 0x27, 45 < a < 135 0x28, else 0x26), then a victim that
// is not the main character, not in 0x29 and whose type kind is not 12/13
// turns to face the source (0x50ABD0(heading - a)).
func (cb *combatSim) angleFlinch(v *cunit, from [3]float32) {
	p := cb.pos(v)
	rel := wrap180(cb.heading(v) - physics.HeadingTo(p, from))
	cb.react(v, rules.HitReactionAction(rel))
	if k := specialKind(v.special); v.hero || v.action == rules.ActionDownAttacked || k == 12 || k == 13 || v.act == nil {
		return
	}
	v.act.heading = physics.HeadingTo(p, from)
	v.act.place()
}

// hitRefused is the top gate of 0x75D540 (l.60-68): a victim whose prisoner
// byte +0x2E1 (0x432B90) is set takes no hit event other than 0x200 unless
// set_prisoner_can_be_attacked_flag set +0x358. The +0x1FD gate (ladder link,
// 0x42D690) is not applied [H: only the hero climbs; the port keeps the
// climb state outside the record].
func (cb *combatSim) hitRefused(v *cunit) bool {
	r := cb.record(v)
	return r != nil && r.Raw[unitOffIdleMode] != 0 && r.Raw[unitOffPrisonAtk] == 0
}

// unitOffPrisonAtk is +0x358, set_prisoner_can_be_attacked_flag (0x65FD10).
const unitOffPrisonAtk = 0x358

// attackAction is 0x510F80: the actions that count as an attack in progress.
func attackAction(a int) bool {
	switch {
	case a == 0x08, a == 0x19, a >= 0x1C && a <= 0x22, a == 0x46, a == 0x49, a == 0x53:
		return true
	}
	return false
}

// knockBack is the launch force of 0x75D540 step 5: (cos(t)*F, sin(t)*F, V)
// held 100 ms on a body of mass 60, so the horizontal speed is F/600 m/s
// (F=3000 -> 5.0, V=500 -> 0.83 vertical). The victim must be alive and not an
// AUTOBOW. t is the bearing from the source to the victim (away from the
// source, i17 Q4.16), quantised to a byte angle. The vertical part is not
// applied (actors have no vertical body here).
func (cb *combatSim) knockBack(v *cunit, from [3]float32, f, vf float32, scale float32) {
	p := cb.pos(v)
	if p[0] == from[0] && p[1] == from[1] {
		return
	}
	cb.knockBackDir(v, physics.HeadingTo(from, p), f, vf, scale)
}

// meleeKnockBack is the event-1 impulse of 0x75D540 (dis 0x75DAF4..0x75DC28,
// i34 1.6). With rel = 0x505960(A, V) = A.heading - bearing(A -> V), the
// ordinary direction is A.heading - rel (the bearing to the victim). The
// side-on branch (H_RUN trample 0x46, or a mounted attack 0x49 with an event
// item while the horse runs 0x0B) throws the victim sideways out of the
// horse's path: A.heading + 90 when rel < 0, else A.heading - 90.
func (cb *combatSim) meleeKnockBack(a, v *cunit, f, vf float32, scale float32) {
	rel := cb.relAngle(a, v)
	h := cb.heading(a)
	dir := h - rel
	if cb.sideKnock(a) {
		if rel < 0 {
			dir = h + 90
		} else {
			dir = h - 90
		}
	}
	cb.knockBackDir(v, dir, f, vf, scale)
}

// sideKnock is the side-on branch condition of 0x75D540: the attacker is in
// H_RUN (0x46), or it attacks (0x49) mounted with an event item
// (event+0x10 != 0) while its horse runs (mount action 0x0B). Event +0x10
// is the hit-script id, read as "the swing has an item hit script"
// (sw.hit != nil). [H] (i57 r43) the horse's action as the mount cunit's action (no
// combat unit for the horse -> not running).
func (cb *combatSim) sideKnock(a *cunit) bool {
	if a.action == 0x46 {
		return true
	}
	if a.action != 0x49 || a.sw == nil || a.sw.hit == nil || !cb.mounted(a) {
		return false
	}
	r := cb.record(a)
	if r == nil {
		return false
	}
	m := cb.units[int(rdI16(r.Raw[:], unitOffMount))]
	return m != nil && m != a && m.action == 0x0B
}

// knockBackDir applies the knock-back along dirDeg (0 = +X, CCW), converted
// to a byte angle by 0x5762C0 (trunc(deg * 256/360), low byte) and looked up
// in the 256-step cos/sin tables 0x576AC0 / 0x5768D0.
func (cb *combatSim) knockBackDir(v *cunit, dirDeg, f, vf float32, scale float32) {
	if !cb.alive(v) || strings.EqualFold(v.code, "AUTOBOW") {
		return
	}
	b := knockByteAngle(dirDeg)
	cb.applyKnock(v, [2]float32{byteCos(b), byteSin(b)}, f*scale, vf*scale)
}

// applyKnock fills the force slot of v: horizontal force f along dir, vertical
// vf, held 100 ms.
func (cb *combatSim) applyKnock(v *cunit, dir [2]float32, f, vf float32) {
	v.knockDir = dir
	v.knockF = [3]float32{f, 0, vf}
	vel := physics.ForceVelocity([3]float32{f, 0, vf}, rules.KnockMass, rules.KnockMs)
	v.knock = physics.NewKnockSlot([2]float32{vel[0], 0}, rules.KnockMs)
	cb.launchVertical(v, vel[2])
}

// launchVertical gives the victim the vertical component of the force slot
// (V = 500 on mass 60 for 100 ms: 0.83 m/s up). The hero rides its physics
// body; an actor gets a hop above the nav ground that gravity returns to zero
// [H: actors have no vertical body in the port, the hop is cosmetic].
func (cb *combatSim) launchVertical(v *cunit, vz float32) {
	if vz <= 0 {
		return
	}
	if v.hero {
		cb.ps.body.VZ += vz
		cb.ps.body.OnGround = false
		return
	}
	// A unit still in the air keeps its height: each hit restarts the climb
	// from where it is (a fresh body at Z 0 would let stepHops bake the
	// current height into the ground level).
	z := float32(0)
	if v.hopping {
		z = v.hop.Z
	}
	v.hop = physics.Body{Z: z, VZ: vz}
	v.hopping = true
}

// stepHops integrates the actors' knock hops (exact for constant gravity, so
// the arc does not depend on the frame length).
func (cb *combatSim) stepHops(dt int) {
	for _, rec := range cb.order {
		u := cb.units[rec]
		if !u.hopping {
			continue
		}
		u.hop.Step(0, 1, float32(dt)/1000)
		p := cb.pos(u)
		base := p[2] - u.hopZ
		u.hopZ = u.hop.Z * physics.UnitsPerMetre
		if u.hop.OnGround {
			u.hopZ, u.hopping = 0, false
		}
		p[2] = base + u.hopZ
		cb.setPos(u, p)
	}
}

// melee resolves one swing hit of attacker a on victim v (0x5048B0 gates,
// 0x509950 damage, 0x75D540 reaction).
func (cb *combatSim) melee(a, v *cunit) {
	sw := a.sw
	// 0x4EF090: a unit takes a hit event only when its type mask +0x11C has
	// the event's bit; the attack actions post TRIGGER_ATTACK (1) and the
	// DOWN attack 0x22 posts TRIGGER_DOWN_ATTACK (0x400) (0x501190 l.677-935).
	bit := uint32(resources.TriggerAttack)
	if sw.action == 0x22 {
		bit = resources.TriggerDownAttack
	}
	if cb.trigMask(v)&bit == 0 {
		return
	}
	if cb.hitRefused(v) {
		return
	}
	if rules.UntouchableAction(v.action) {
		return
	}
	down := rules.InDownState(v.action)
	if down && sw.action != 0x22 && sw.light { // light hits cannot hit downed units
		return
	}
	if sw.action == 0x22 && (!down || v.downHit) {
		return
	}
	if rules.Invulnerable(v.invinc, sw.action) {
		return
	}
	rel := cb.relAngle(v, a)
	if cb.dc.Blocked(v.action, rel) {
		cb.Blocks++
		cb.blockFX(v)                              // DEFEND slot 5 (particles_hooks.go)
		cb.ps.audio.playCodeAt("GUARD", cb.pos(v)) // 0x504E68 (i17 Q1.21)
		cb.blockReact(v)
		return
	}
	cb.hitFX(a, v) // attacker script slot 4 on the victim, 0x5048B0 (particles_hooks.go)
	rolled := 0
	if sw.action == 0x22 {
		rolled = 50 + int(cb.rng.Range(51)) // random(50..100) pierce of a DOWN attack
	}
	pierce := rules.PierceFor(rel, sw.action, rolled)
	instant := cb.instantKill(a)
	af := cb.fighter(a, sw.dmg)
	af.K1 = cb.hitK1(a, sw.action, sw.letter == 'A')
	vfi := cb.fighter(v, 0)
	dmg := cb.dc.MeleeDamage(af, vfi, cb.diffD, pierce)
	if instant {
		dmg = cb.dc.InstantKill(af, vfi, v.hp)
	}
	cb.Hits++
	cb.noteHeroHit(a)
	if down {
		cb.applyDamage(v, dmg)
		cb.targetHit(a, v)                 // 0x5048B0: HUD target 0x6FE280 (after the HP write)
		cb.retaliate(v, a, dmg, 10, false) // 0x75D540 l.511-540: before the death test
		if cb.afterDamage(v, a) {
			return
		}
		// A hit on a downed unit rewrites its action to DNATKED (0x29) via the
		// 0x501190 filter (the lock is not reset; the DOWN attack zeroes it)
		// and the launch is scaled x0.7 [C i1 section 1, i4 steps 5/8].
		if sw.action == 0x22 || (sw.action == 0x1C || sw.action == 0x49) && !cb.idleMode(v) {
			act, ok := rules.FilterDownRequest(rules.HitReactionAction(rel), max(v.lock, 1), cb.aiControlled(v))
			if sw.action == 0x22 || ok && act == rules.ActionDownAttacked {
				v.action = rules.ActionDownAttacked
				cb.play(v, "DNATKED", false)
			}
		}
		if sw.action == 0x22 {
			v.lock = rules.DownAttackLock
			v.downHit = true
		}
		f, vf := 3000, 500
		if sw.hit != nil {
			f, vf = int(sw.hit.AttackForce), int(sw.hit.VerticalAttackForce)
		}
		cb.meleeKnockBack(a, v, float32(f), float32(vf), rules.KnockScale(v.action))
		return
	}
	cb.applyDamage(v, dmg)
	cb.targetHit(a, v)                 // 0x5048B0: HUD target 0x6FE280 (after the HP write)
	cb.retaliate(v, a, dmg, 10, false) // 0x75D540 l.511-540: before the death test
	died := cb.afterDamage(v, a)
	if died || dmg == 0 {
		return // reactions need non-zero damage and a live victim
	}
	f, vf := 3000, 500
	if sw.hit != nil {
		f, vf = int(sw.hit.AttackForce), int(sw.hit.VerticalAttackForce)
	}
	// Step 2: energy/rush attacks knock down on a coin flip; only the plain
	// melee actions 0x1C/0x49 flinch; every other action does stability only.
	// i4 unresolved: the energy-attack event path (0x200) is not verified.
	energy := sw.action >= 0x1E && sw.action <= 0x21 || sw.action == 0x53
	// 0x509000 skips mounted victims (no H_DROP from this path) and the whole
	// step needs +0x2E1 == 0, so idle/prisoner units draw no RNG [C i4 step 2].
	if energy && !cb.idleMode(v) && cb.rng.Range(2) == 1 && !cb.mounted(v) {
		cb.knockDown(v, cb.pos(a), 0)
	}
	if !rules.InDownState(v.action) { // step 3: stability for every attacker action
		v.stability = rules.StabilityAfterMelee(cb.cc, v.stability, f, vf)
		if v.stability <= 0 {
			cb.knockDown(v, cb.pos(a), float32(f))
		} else if (sw.action == 0x1C || sw.action == 0x49) && !cb.idleMode(v) {
			cb.react(v, rules.HitReactionAction(rel))
			cb.faceAttacker(v, a)
		}
	}
	cb.meleeKnockBack(a, v, float32(f), float32(vf), rules.KnockScale(v.action))
}

// unitOffIdleMode is the byte +0x2E1 "idle mode" flag of set_idle_mode: while
// set, 0x75D540 skips the reaction animation and facing (damage, stability and
// the impulse still apply) [C i23 A1]. The script host writes it as
// uPrisoner; the record is the source of truth.
const unitOffIdleMode = 0x2E1

// idleMode is 0x432B90.
func (cb *combatSim) idleMode(v *cunit) bool {
	r := cb.record(v)
	return r != nil && r.Raw[unitOffIdleMode] != 0
}

// blockReact is the block tail of 0x5048B0 (l.194-216) and 0x5051E0
// (l.64-73) [C: i53]: when the victim has a GUARDR row (0x416DC0(0x2D)) it
// requests action 0x2D, its row sounds included; a victim already in 0x2D
// re-requests it only when its clip has finished (0x5045F0 == 0.0). 0x2D
// plays once and holds its last frame like 0x2B (0x7C7AB0 returns for both),
// and it still blocks (rules.IsGuarding).
func (cb *combatSim) blockReact(v *cunit) {
	if cb.clip(v, "GUARDR") == nil {
		return
	}
	if v.action == 0x2D && !cb.clipDone(v) {
		return
	}
	v.sw = nil
	v.action = 0x2D
	cb.play(v, "GUARDR", false)
}

// noRetargetAction lists the victim actions that keep their own target when
// hit (0x75D540 step 1): ATTACK, lance, and the shoot/load family.
func noRetargetAction(a int) bool {
	switch a {
	case 0x1C, 0x49, 0x30, 0x32, 0x36, 0x33, 0x39, 0x38:
		return true
	}
	return false
}

// retaliate is 0x75D540 step 1 plus the attack-chance bump (aiRuntime.onHit:
// target writes by hit kind, i44 W5-W9); ranged marks a projectile hit. It
// runs for every hit that did damage, a killing blow included: the writes
// follow 0x5048B0 / 0x5051E0 != 0 with no death test (0x75D540 l.369-395,
// l.511-540), so callers run it before afterDamage.
func (cb *combatSim) retaliate(v, a *cunit, dmg, bump int, ranged bool) {
	if dmg == 0 || cb.onHit == nil {
		return
	}
	cb.onHit(v, a, ranged, bump)
}

// faceAttacker is 0x50ABD0 as used by the reaction step: a non-hero victim
// turns to face its attacker [H: instant, the original sets the desired
// facing and lets the locomotion rotate].
func (cb *combatSim) faceAttacker(v, a *cunit) {
	if v.hero || v.act == nil || !cb.alive(v) || v.class == 9 {
		return
	}
	v.act.heading = physics.HeadingTo(cb.pos(v), cb.pos(a))
	v.act.place()
}

// afterDamage handles death; returns true when the victim died.
func (cb *combatSim) afterDamage(v, a *cunit) bool {
	if cb.alive(v) {
		if cb.heal != nil {
			cb.heal(v)
		}
		return false
	}
	cb.Kills++
	if cb.onDeath(v, a) {
		cb.die(v)
	}
	return true
}

// die starts the DIE action. A fallen AI unit under the lock refuses DIE and
// dies at stand-up (0x501190 / 0x7C7AB0, i1 section 1).
func (cb *combatSim) die(v *cunit) {
	// A dead body does not walk on: without this a unit killed mid-walk kept
	// its mover, slid on and played IDLE on arrival (mission_preview.go
	// stepOrders), fading out standing. [H: the original's 0x501190(0x2A)
	// stops the body through the action change; the AI skips the dead.]
	if v.act != nil {
		v.act.mover = nil
	}
	// The death launch staged by onDeath (0x6B11A0 in 0x7C6240) precedes the
	// DIE request and does not depend on it being accepted.
	dk := v.deathKnock
	v.deathKnock = nil
	if _, ok := cb.requestAllowed(v, rules.ActionDie); ok {
		v.sw, v.knock = nil, physics.KnockSlot{}
		v.action = rules.ActionDie
		// DIE blocks subsequent actions. A pending climb transition would
		// replace the clip and make updateUnit restart DIE from frame zero.
		if v.hero && cb.ps != nil {
			cb.ps.climb.active = false
		}
		if cb.play(v, "DIE", false) == nil {
			v.anim.Advance(0)
		}
		cb.syncRecord(v) // ActionID 0x2A
	}
	if dk != nil {
		cb.applyKnock(v, dk.dir, dk.f, dk.vf)
	}
}

func (cb *combatSim) react(v *cunit, action int) {
	name := map[int]string{0x23: "ATTACKED", 0x26: "BATTKED", 0x27: "LATTKED", 0x28: "RATTKED"}[action]
	v.sw = nil
	v.action = action
	if cb.ps != nil && v.rec == cb.hero {
		cb.ps.alert.hit(cb.ps.mm.clock) // event 1 of 0x75D540: hero-strip alert (hud_alert.go)
	}
	if cb.play(v, name, false) == nil {
		cb.play(v, "ATTACKED", false)
	}
}

// ---- arrows -----------------------------------------------------------------

// shoot launches an arrow from shooter at target (stage-local frame).
func (cb *combatSim) shoot(shooter, target int) bool {
	s, t := cb.units[shooter], cb.units[target]
	if s == nil || t == nil || s.ranged == 0 {
		return false
	}
	if fam := cb.shotFamily(s); fam != physics.FamARW {
		return cb.launchShot(s, fam, cb.aimAtUnit(s, t, fam)) // siege and fire families (shot_hits.go, shot_aim.go)
	}
	to := cb.pos(t)
	to[2] += 40
	cb.launchArrow(s, to)
	return true
}

// ArrowDistanceLimit is the 0x507FC0 rewrite of an arrow's DL from the
// RANGE_DISTANCE fold rng: rng*dl/100 with integer division, unconditionally
// (dis 0x50808B..0x5080B6: imul, cltd, idiv 100) [C i33 1.4]. A fold of 0
// gives DL 0.
func ArrowDistanceLimit(dl, rng int) int { return rng * dl / 100 }

// launchArrow fires an arrow from s toward the point to. For family 0,
// 0x507FC0 rewrites the travel-distance limit with the shooter's
// RANGE_DISTANCE fold (0x497E10(0x10), start 0, c += (c+100)*v/100):
// DL = fold * DL / 100 [C i33 1.4]. The fold has no fallback in the original:
// a plain bow (no effect 0x10, e.g. BOW, ENGLISH_BOW) gives DL 0, but DL
// never removes an arrow (the sweep measures from obj+0x56, fixed at launch;
// i43 [S+]): arrows end on a hit or TL; a plain bow with a
// Bkstar gem (20) gets 600, LONGBOW 2400. The original reads the equipment
// with no null check because every unit carries its unit.res items in the
// slots; the port's spawned units keep an empty equipment header (weapon-set
// kind 0, no rings), so for them the plain DL stays [H: port gap, not an
// original rule].
func (cb *combatSim) launchArrow(s *cunit, to [3]float32) {
	prm := cb.arw
	if eq := cb.equipment(s); eq != nil && (weaponKind(eq) != 0 || len(cb.ringItems(eq)) > 0) {
		prm.DL = ArrowDistanceLimit(prm.DL, cb.guarded(s, rules.EnhRange))
	}
	from := physics.LaunchPoint(prm, cb.pos(s))
	l := physics.ArrowLaunch(prm, from, to)
	pr := physics.NewProjectile("ARW", prm, from, l)
	sh := &shot{pr: pr, shooter: s.rec, origin: cb.pos(s), model: cb.shotModelName(s), dir: pr.Velocity}
	cb.addShot(sh)
	cb.shotTrail(s, sh)
	cb.Shots++
	if s.hero {
		cb.useAmmo(s) // 0x497490(1): only the controlled hero's shots use up the ammo
	}
	cb.ps.audio.startShotSound(sh, from) // family 0: looping "ARROW" held by the shot until removal (0x5133E0, audio_runtime.go)
}

func (cb *combatSim) stepShots(dt int) {
	gf := cb.ps.mp.groundFunc() // the mesh of the loaded node under each point
	ground := func(x, y float32) (float32, bool) {
		return gf(x, y, 1e4)
	}
	// The sweep 0x4913C0 runs in the world update after the unit loop
	// 0x51E280 (AI think and launches) and before the physics step 0x6AD660
	// [C FACTS i5 Q8, i56 Q5]. For each launched record (+0x14 != 0), from the
	// top recno down, it deletes one that is finished (+0x24, set by 0x4E6FB0
	// on a contact in the previous physics step), whose body is gone (a
	// record restored from a save), that came to rest (body +0x298) or that
	// is past its lifetime (+0x26 == 0 in the port: no record stays stuck in
	// a target) [C i40 5.1]. A record never launched is skipped and keeps its
	// slot. So a shot that hit or landed stays in its slot until this sweep in
	// the next frame, and a landed one stays visible to 0x467C30 until then.
	cb.dropShots(func(s *shot) bool {
		return s.launch != 0 && (s.dead || s.noBody || s.pr.Landed || s.pr.Swept())
	})
	// Physics 0x6AD660 -> 0x6A8060 for the records left.
	for _, sh := range cb.shots {
		if sh.dead || sh.noBody || sh.pr.Landed || sh.pr.Swept() {
			continue
		}
		from, to := sh.pr.Step(int32(dt), ground)
		// 0x68DE40 walks the unit list first and returns on the first unit
		// hit in list order (not the nearest); only a step that hit no unit
		// tests the items [C dq 0x68DE40].
		var best *cunit
		for _, rec := range cb.order {
			v := cb.units[rec]
			if rec == sh.shooter || !cb.alive(v) {
				continue
			}
			if _, ok := cb.shotHitsUnit(v, from, to); ok { // shot_hits.go
				best = v
				break
			}
		}
		// A contact finishes the record (0x4E6FB0: the flight item, sound and
		// trail are released at once, +0x08 = 0, so 0x467C30 no longer sees
		// it); the slot is freed by the next sweep.
		if best == nil && cb.shotStructure(sh, from, to) { // the item loop (shot_hits.go)
			sh.dead = true
			continue
		}
		if best != nil {
			cb.arrowHit(sh, best)
			sh.dead = true
			continue
		}
		if sh.pr.Landed {
			cb.shotLanded(sh, to) // at rest: deleted by the next sweep
		}
	}
}

func (cb *combatSim) arrowHit(sh *shot, v *cunit) {
	a := cb.units[sh.shooter]
	if a == nil {
		// 0x514C40 l.40-45: the attacker +0x2A has no record (0x428B70), so
		// the record is finished (0x4E6FB0) before any event: no deflect draw.
		// 0x6A8060 l.468 applies its pass-through filter only for a valid
		// attacker, so a gone attacker's arrow stops on any unit it touches.
		return
	}
	if cb.hitRefused(v) {
		return
	}
	// 0x75D540 l.225-229: every unit has an equipment object (0x4F8550
	// always allocates +0x1C1), so every victim of event 2 draws rand(100)
	// and deflects when it is < 0x497E10(10) (0 with no equipped items).
	if int(cb.rng.Range(100)) < cb.guarded(v, rules.EnhArrowDeflect) {
		return
	}
	// 0x5051E0 gates: 0x5094D0(victim, shooter) must hold (no friendly fire,
	// nation-0 shooters cannot hurt anyone); the arrow is consumed regardless.
	if !cb.hostile(v, a) || rules.UntouchableAction(v.action) || rules.InDownState(v.action) || rules.Invulnerable(v.invinc, 0) { // arrows never hit a downed unit [C i4 step 5]
		return
	}
	rel := cb.relAngle(v, a)
	if cb.dc.Blocked(v.action, rel) { // "GUARDARR": no damage, arrow consumed
		cb.Blocks++
		cb.ps.audio.playCodeAt("GUARDARR", cb.pos(v)) // 0x505441 (i17 Q1.21)
		cb.blockReact(v)                              // 0x5051E0 l.64-73
		return
	}
	p := cb.pos(v)
	dist := float32(math.Hypot(float64(p[0]-sh.origin[0]), float64(p[1]-sh.origin[1])))
	dmg := cb.dc.RangedDamage(cb.fighter(a, 0), cb.fighter(v, 0), dist, rules.KindArrow, cb.diffD, rules.PierceFor(rel, 0, 0))
	cb.ArrowHits++
	cb.applyDamage(v, dmg)
	cb.targetHit(a, v)               // 0x5051E0: HUD target 0x6FE280 (after the HP write)
	cb.retaliate(v, a, dmg, 5, true) // 0x75D540 l.369-395: before the death test
	if cb.afterDamage(v, a) {
		return
	}
	if dmg == 0 {
		return // like melee: stability, reactions and launch need damage
	}
	v.stability = rules.StabilityAfterArrow(cb.cc, v.stability)
	if v.stability <= 0 {
		cb.knockDown(v, sh.origin, 0)
	} else if dmg != 0 && !cb.idleMode(v) {
		cb.react(v, rules.HitReactionAction(rel)) // ordinary arrows flinch, never knock down
		cb.faceAttacker(v, a)
	}
	if dmg != 0 {
		// Fixed F=3000, V=500 (0x9CFB64 / 0x43FA0000), x0.7 on DNATKED, x2.5 on
		// H_DROP [C i23 section 5].
		cb.knockBack(v, sh.origin, 3000, 500, rules.KnockScaleFor(v.action, rules.ForceArrow))
	}
}

// ---- tick -------------------------------------------------------------------

// tick advances combat by dtMs: timers, stand-up, hit windows, arrows, knock-back.
func (cb *combatSim) tick(dt int) {
	cb.clock += uint32(dt)
	if h := cb.units[cb.hero]; h != nil {
		cb.refreshStats(h)
	}
	for _, rec := range cb.order {
		cb.updateUnit(cb.units[rec], dt)
	}
	for _, rec := range cb.order { // attackers ascending
		a := cb.units[rec]
		if a.sw == nil || inHitSet(a.action) || a.action == rules.ActionStandUp || !cb.alive(a) {
			continue
		}
		cb.resolveSwing(a)
	}
	for _, rec := range cb.order { // end/chain finished attack clips after their swing resolves
		cb.finishAttack(cb.units[rec])
	}
	cb.stepShots(dt)
	cb.stepBodies() // awake bodies take their walk polygon (struct_nav.go)
	cb.tickStructures()
	cb.showLabels()   // 0x4FEE60 -> 0x442820 -> 0x52B970: label objects (overhead_bars.go)
	cb.tickTriggers() // 0x4EF090: stage PLAY_ANIMATION records (trigger_tick.go)
	cb.stepKnock(dt)
	cb.stepHops(dt)
	cb.stepWaterWakes() // 0x501190 water wake (water_wake.go)
	cb.stepCombo()      // hit-combo widget 0x702740 (combat_kill.go)
	cb.reapCorpses()
}

// clbIdleClear is 0x518B90, called by the per-unit update 0x52C490
// (param_2 == 0): the ladder-detach stamp +0x20F is cleared once
// stamp + CLB_IDLE < now [C g3 Q2.12].
func (cb *combatSim) clbIdleClear(u *cunit) {
	if u.clbStamp != 0 && physics.ClbIdleExpired(int(cb.clock), int(u.clbStamp), cb.clbIdle) {
		u.clbStamp = 0
	}
}

// regen is 0x52C490 phase 1: every RECOV_HP ms a living unit gains
// max(1.0, defense*DEF_HP_R) HP (hp = __ftol(hp + gain), the sum truncated:
// dis 0x52CEBB-0x52CF26, i50) and every
// RECOV_T ms RECOV_MP energy. The stamps advance by whole intervals (the
// original stamps the clock, which drifts by up to one frame), so the totals do
// not depend on the frame length.
func (cb *combatSim) regen(u *cunit) {
	if !cb.alive(u) || u.action == rules.ActionDie {
		u.hpStamp, u.epStamp = cb.clock, cb.clock
		return
	}
	changed := false
	if cb.recovHP > 0 {
		for cb.clock-u.hpStamp >= uint32(cb.recovHP) {
			u.hpStamp += uint32(cb.recovHP)
			if mh := cb.effMaxH(u); u.hp < mh {
				gain := max(1, int(float32(u.def)*cb.defHPR))
				u.hp = min(u.hp+gain, mh)
				changed = true
			}
		}
	}
	if cb.recovT > 0 {
		for cb.clock-u.epStamp >= uint32(cb.recovT) {
			u.epStamp += uint32(cb.recovT)
			if me := cb.effMaxE(u); u.ep < me {
				u.ep = min(u.ep+cb.recovMP, me)
				changed = true
			}
		}
	}
	if changed {
		cb.syncRecord(u)
	}
}

func (cb *combatSim) updateUnit(u *cunit, dt int) {
	cb.regen(u)
	cb.clbIdleClear(u)
	cb.stepGhost(u) // 0x5174E0 (unit_ghost.go)
	u.invinc = rules.TickInvincibility(u.invinc, int32(dt))
	if rules.StabilityRegenDue(u.stability, u.stabStamp, cb.clock) {
		u.stability = rules.StabilityRegen(cb.cc, u.stability, u.action == 0x40 || u.action == 0x41 || u.action == 0x42 || u.action == 0x29, cb.effDef(u))
		u.stabStamp = cb.clock
	}
	switch {
	case rules.InDownState(u.action):
		switch rules.StepDown(&u.lock, int32(dt), cb.clipDone(u), !cb.alive(u), cb.aiControlled(u)) {
		case rules.DownStandUp:
			u.stability = 100
			u.downHit = false // +0x1E1 := 0 at stand-up [C i1]
			u.action = rules.ActionStandUp
			if cb.play(u, "STANDUP", false) == nil {
				cb.toIdle(u)
			}
		case rules.DownDie:
			u.action = rules.ActionDie
			cb.play(u, "DIE", false)
			cb.syncRecord(u) // ActionID 0x2A
		}
	case u.action == rules.ActionDie:
	case !cb.alive(u):
		cb.die(u) // e.g. the directly controlled hero
	case isReaction(u.action) && cb.clipDone(u):
		cb.toIdle(u)
	case !u.hero && u.act != nil && (u.action == actHDmntL || u.action == actHDmntR) && cb.clipDone(u):
		cb.aiDismountEnd(u) // 0x7C7AB0 case 0x51 / 0x52 (combat_kill.go)
	}
}

func (cb *combatSim) finishAttack(u *cunit) {
	if u.sw == nil || rules.InDownState(u.action) || u.action == rules.ActionDie || !cb.alive(u) || isReaction(u.action) {
		return
	}
	switch {
	case u.hero && (cb.clipDone(u) || !cb.heroClipBusy()):
		// 0x7C7AB0 lines 976-1035: multi-stage energy attack 0x1E -> 0x1F ->
		// 0x20 -> 0x21; 0x501190 lines 479-482: airborne JATTACKB (0x1D) ->
		// JATTBI (0x08) dive.
		if cb.chainEnergyNext(u) {
			return
		}
		if (u.action == 0x1D || u.action == 0x08) && cb.ps != nil && cb.ps.jumpPhase && cb.ps.heroJumpAttackDive() {
			return
		}
		// The hero's locomotion replaces a finished attack clip with IDLE/RUN
		// in the same tick (play.go locomote), before this runs; testing the
		// clip alone then never saw it end, the swing and action 0x1C stuck,
		// and later clicks were refused outside a stale combo window.
		cb.endAttack(u.rec)
	case !u.hero && u.anim != nil:
		// 0x7C7AB0 returns any finished AI attack clip (0x1C, 0x1E..0x22, 0x53)
		// to idle (0x508B90) even if the order queue was cleared mid-swing;
		// energy attacks 0x1E..0x20 chain to the next stage first.
		if _, _, ok := u.anim.Clip(); ok && u.anim.Finished() {
			if cb.chainEnergyNext(u) {
				return
			}
			cb.endAttack(u.rec)
			cb.toIdle(u)
		}
	}
}

// chainEnergyNext is 0x7C7AB0 lines 784-835 (AI) and 976-1035 (hero): when an
// energy attack stage 0x1E (ENGATK), 0x1F (ENGATK2), or 0x20 (ENGATK3) ends,
// it chains into the next stage (0x1F ENGATK2, 0x20 ENGATK3, 0x21 ENGATK4)
// when that row exists and is open (COMBOAVAIL 'Y' or ENERGY_ATTACK learned).
func (cb *combatSim) chainEnergyNext(u *cunit) bool {
	var nextAct int
	var nextMove string
	switch u.action {
	case 0x1E:
		nextAct, nextMove = 0x1F, "ENGATK2"
	case 0x1F:
		nextAct, nextMove = 0x20, "ENGATK3"
	case 0x20:
		nextAct, nextMove = 0x21, "ENGATK4"
	default:
		return false
	}
	if u.hero && cb.ps != nil {
		row := cb.ps.heroRow(animation.ActionKey{Position: "STAND", Movement: nextMove})
		if row == nil {
			return false
		}
		if !rowAvailable(row) && cb.ps.skillValue(skillEnergyAttack) == 0 {
			return false
		}
		cb.ps.heroStart(row, nextAct)
		return true
	}
	row := cb.clip(u, nextMove)
	if row == nil {
		return false
	}
	if !rowAvailable(row) && (cb.ps == nil || cb.ps.skillValueOf(int32(u.rec), skillEnergyAttack) == 0) {
		return false
	}
	cb.play(u, nextMove, false)
	cb.beginSwing(u.rec, nextAct, row)
	return true
}

// heroClipBusy reports whether the controlled hero still plays its attack
// (one-shot) clip; nil-safe for the synthetic sims.
func (cb *combatSim) heroClipBusy() bool { return cb.ps == nil || cb.ps.oneShot }

// resolveSwing runs the one-shot hit event of an attack action [i4 section 3]:
// at StartTime (EndTime is unused) every hostile unit inside Range plus the
// weapon range (3D sphere, then the horizontal cone only) is hit once; a unit
// out of range at that instant is never hit by this swing. The attacker must
// still be in an attack action. Energy attacks (0x1E-0x21, EndTime 0) keep the
// windowed per-victim resolution: i4 unresolved (event 0x200 path).
func (cb *combatSim) resolveSwing(a *cunit) {
	sw := a.sw
	if !attackAction(a.action) {
		return // interrupted swings deal nothing
	}
	ms := a.anim.ElapsedMs()
	hs := sw.hit
	if hs == nil {
		// The original has no fallback window [C i53]: with a body 0x501190
		// reads the hit script record unchecked (a missing script reads
		// garbage), without a body it posts the unit event at clock now with
		// radius weaponRange + 50. [PORT] the undefined read is replaced by
		// that bodiless event: start 0, sphere Range 50 (+ weapon range), no
		// horizontal cone.
		hs = &animation.HitScript{}
		hs.StartTime, hs.EndTime, hs.Range = 0, 0, 50
		hs.StartHorizontalAngle, hs.EndHorizontalAngle = -180, 180
		hs.StartVerticalAngle, hs.EndVerticalAngle = -90, 90
	}
	// Every hit action, the energy attacks 0x1E-0x21 included, posts the same
	// one-shot event at StartTime (EndTime unused) [C i16 Q4.1].
	if sw.fired || ms < hs.StartTime {
		return
	}
	sw.fired = true
	cb.meleeStructures(a, hs)
	wrange := cb.weaponRange(a)
	for _, rec := range cb.order { // victims ascending
		v := cb.units[rec]
		if v == a || !cb.alive(v) || !cb.hostile(v, a) {
			continue
		}
		if !hs.InSwingVolume(cb.pos(a), cb.heading(a), cb.pos(v), wrange) {
			continue
		}
		if cb.gateBlocksMelee(cb.pos(a), cb.pos(v)) {
			continue
		}
		cb.melee(a, v)
		if a.sw == nil || inHitSet(a.action) {
			return
		}
	}
}

// gateBlocksMelee reports whether any closed, solid gate lies on the segment
// between attacker and victim (blocking melee hits through a closed gate).
func (cb *combatSim) gateBlocksMelee(aPos, vPos [3]float32) bool {
	if cb.structs == nil {
		return false
	}
	from := [3]float32{aPos[0], aPos[1], aPos[2] + 30}
	to := [3]float32{vPos[0], vPos[1], vPos[2] + 30}
	for _, s := range cb.structs.All() {
		if s.Proto.Class != structure.ClassGate || s.Removed || s.Destroyed() || s.Proto.NotBlock || s.State == structure.GateOpen {
			continue
		}
		shape := s.HitShape
		if shape.Kind == physics.ShapeNone && s.Proto.HasShape {
			shape = s.Proto.Shape
		}
		if shape.Kind == physics.ShapeNone && s.Proto.HasBox {
			shape = physics.Shape{
				Kind: physics.ShapeBox,
				Min:  [3]float32{s.Proto.NavBox[0], s.Proto.NavBox[1], s.Proto.NavBox[2]},
				Max:  [3]float32{s.Proto.NavBox[3], s.Proto.NavBox[4], s.Proto.NavBox[5]},
			}
		}
		if shape.Kind == physics.ShapeNone {
			continue
		}
		p := cb.structLocal(s.Pos)
		if math.Abs(float64(from[0]-p[0])) > 1000 && math.Abs(float64(to[0]-p[0])) > 1000 {
			continue
		}
		if math.Abs(float64(from[1]-p[1])) > 1000 && math.Abs(float64(to[1]-p[1])) > 1000 {
			continue
		}
		scale := s.Scale
		if scale == 0 {
			scale = 1
		}
		solid := physics.Solid{Shape: shape, Pose: physics.Pose{Pos: p, Yaw: s.Yaw, Scale: scale}}
		if _, hit := physics.SweptSphere(solid, from, to, 0); hit {
			return true
		}
	}
	return false
}

func (cb *combatSim) stepKnock(dt int) {
	for _, rec := range cb.order {
		u := cb.units[rec]
		if !u.knock.Active() {
			continue
		}
		// Only the time the slot still has counts, so the knock-back distance
		// is velocity*duration at any frame length (no overshoot of up to dt).
		eff := min(float32(dt), u.knock.RemainingMs)
		vel := u.knock.Step([2]float32{}, float32(dt))
		p := cb.pos(u)
		dist := vel[0] * eff / 1000 * physics.UnitsPerMetre
		if dist <= 0 {
			continue
		}
		// The move is made on the ground under the unit: an actor's hop
		// height is taken out for the floor search (the nav polygon window is
		// +-16 units) and put back after, so a hop never becomes ground level.
		g := p
		if !u.hero {
			g[2] -= u.hopZ
		}
		// [PORT] The knock moves the body through the wall / slide rules of
		// walking, with the unit's cylinder radius as clearance. The
		// original sets an AI body's knock position directly, without nav or
		// wall checks (0x6A45A0 l.1063/1137, i58 Q10 [S]); the port keeps the
		// check because its actors take their z from the nav polygon and
		// would otherwise be knocked off the map. Other units do not block
		// the knocked unit but receive its force (knockChain).
		step := [2]float32{u.knockDir[0] * dist, u.knockDir[1] * dist}
		np := physics.Displace(cb.ps.mp.playWorld(), g, step, world.Cylinder{Radius: cb.radius(u), Height: 78}, nil).Pos
		if u.hero {
			np[2] = p[2] // the hero's z rides the physics body: keep the vertical hop [C i23 5.2]
		} else {
			np[2] += u.hopZ
		}
		cb.setPos(u, np)
		if u.knock.Active() {
			cb.knockChain(u, np)
		}
	}
}

// A live force transfers along the normal from source to contacted body.
// An overlap behind a departing unit is not a new collision. Treating every
// overlap as contact let a pair refresh each other's expired slot indefinitely.
func (cb *combatSim) knockChain(u *cunit, np [3]float32) {
	f := u.knockF
	mag := float32(math.Sqrt(float64(f[0]*f[0] + f[2]*f[2])))
	if mag <= 0 {
		return
	}
	ru := cb.radius(u)
	for _, rec := range cb.order {
		w := cb.units[rec]
		if w == u || w.hero || !cb.alive(w) || w.knock.Active() || cb.mounted(w) || strings.EqualFold(w.code, "AUTOBOW") {
			continue
		}
		q := cb.pos(w)
		dx, dy := q[0]-np[0], q[1]-np[1]
		r := ru + cb.radius(w)
		if dx*dx+dy*dy >= r*r || math.Abs(float64(q[2]-np[2])) >= 78 {
			continue
		}
		if dx*u.knockDir[0]+dy*u.knockDir[1] <= 0 {
			continue
		}
		dz := q[2] - np[2]
		xy := float32(math.Hypot(float64(dx), float64(dy)))
		length := float32(math.Hypot(float64(xy), float64(dz)))
		cb.applyKnock(w, [2]float32{dx / xy, dy / xy}, mag*(xy/length), mag*(dz/length))
		switch {
		case mag >= 6000 || f[2] >= 3000:
			cb.knockDown(w, np, mag)
		case mag > 3000:
			if _, ok := cb.requestAllowed(w, 0x23); ok && !rules.InDownState(w.action) {
				cb.react(w, 0x23)
			}
		}
	}
}

// radius is the unit's cylinder radius (unit.res CylinderRadius, 15 when
// unset).
func (cb *combatSim) radius(u *cunit) float32 {
	switch {
	case u.act != nil:
		return radiusOf(u.act.unit)
	case u.hero && cb.ps != nil && cb.ps.hero != nil:
		return radiusOf(cb.ps.hero.unit)
	}
	return 15
}
