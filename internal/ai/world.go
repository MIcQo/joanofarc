package ai

// World is everything the AI handlers need from the game. Units are addressed
// by recno (0 = none). The engine implements it; tests use a fake.
type World interface {
	Rand(n int) int // 0..n-1 (0x590540)
	Clock() uint32

	// Unit state.
	Dead(u int) bool
	Action(u int) int
	InHitAction(u int) bool    // 0x6512D0: {0x23-0x28,0x40-0x42,0x29,0x2A}
	InAttackAction(u int) bool // 0x510F80: {8,0x19,0x1C-0x22,0x46,0x49,0x53}
	TypeName(u int) string     // unit-type name, e.g. MARTINGOUGH
	Class(u int) int           // type +2
	Ranking(u int) int         // type +0x149
	Pos(u int) (x, y, z float32)
	Dist(a, b int) float32 // 0x653150
	// Tasks.
	Task(u int) int    // get_curr_task: own task, else leader's (0x6520D0)
	RawTask(u int) int // unit +0x2A5
	TaskPara(u, n int) int
	EndTask(u int) // 0x652370
	// GiveTask is give_task 0x6619D0(u, task, prio, p1, p2, p3, timeout ms):
	// stored through 0x527FB0 when 0x527F10 accepts it (the order queue is
	// dropped on acceptance).
	GiveTask(u, task, prio, p1, p2, p3, timeoutMs int)
	Leader(u int) int // 0x4216D0 (0 none)
	TeamMembers(leader int) []int
	Target(u int) int
	SetTarget(u, t int)

	// Natives.
	Search(u int, filter string, rng int) int // 0x6517C0
	// SearchEx is 0x6517C0 with all seven arguments (i40 1.1).
	SearchEx(u int, filter string, rng, fromLeader, place, ang1, ang2 int) int
	// CurrentOrder is the id of the running order (unit queue +0x1D), 0 none.
	CurrentOrder(u int) int
	// FollowRadius is 0x6592C0(f): 0 for no or a gone unit, 200 without a
	// team object, else 200 + 100*k by the team size.
	FollowRadius(f int) int
	// StopUnit is 0x657610: a living unit stops (0x508B90(0,1)).
	StopUnit(u int)
	// SetTaskPara writes parameter n (1..4) of the unit's own task.
	SetTaskPara(u, n, v int)
	SetMode(u int, m Mode)
	Mode(u int) Mode
	SetBehaviour(u int, b string)
	SetState(u int, s string) // 0x65C050: "DEFAULT", "CAMP"
	Range(u, kind int) int    // 0x65B280
	RotationTo(u, target int) int
	ComboID(s string) int // 0x6511F0
	Queue(u int) *OrderQueue

	// Combat numbers.
	AtkChance(u int) int // ftol(+0x2DF * difficulty)
	AtkSeed(u int) int
	SetAtkSeed(u, v int)
	// 0x512070: BLOCKPER * difficulty factor (i38); the engine supplies it (combat_play.go).
	DefChance(u int) int
	EnemyAttackingMe(u, e int) bool // 0x651430
	TerrainBlocked(u, t int) bool   // 0x5130A0
	HostileToHero(u int) bool       // 0x5094D0 vs main character
	HeroAlive(u int) bool           // hero exists, alive and is not u
	HeroGateRecno114(u int) int     // u's own i32 +0x114 (0x53ABD0 hero gate)
	CanDownAttack(u int) bool       // 0x652AA0
	DownedEnemyNear(u int) bool     // 0x652820
	CanEnergyAttack(u int) bool     // 0x652C10
	CanRush(u int) bool             // 0x652B00
	RefillEnergy(u int)             // 0x523700
	ScenarioIndex() int             // DAT_A58FA7: the campaign mission number 1..8
	// NearestHostileProjectile is 0x467C30("E", rng): the nearest flight
	// item within rng shot by a hostile living shooter (only by u's target
	// when u has one); 0 none. The id is for RotationToProjectile.
	NearestHostileProjectile(u, rng int) int
	RotationToProjectile(u, p int) int // 0x653000 on that flight item (TURN argument)
	AimError(u, e int) float32         // 0x652F80: trunc relative angle to e (degrees), 0 when either is gone

	PlaceReached(place, u int) bool   // 0x653F30 (RETREAT arrival)
	SetUnitDead(u int)                // 0x656410 (RETREAT end)
	TargetGone(t int, item bool) bool // unit: 0x428B70 / 0x65C8D0; item: 0x425D50 (no item record)
	BigReach(u int) bool              // 0x430190 mounted (+0x1E2), or unit +0x22 > 1 (RTS_MOVE_TO x5 radius)

	// Cut scene.
	CutSceneActive() bool            // 0x4301C0 byte +0x744
	CanProcessInCutScene(u int) bool // unit +0x2E

	// Items (gates, walls, siege targets; i34 1.1 / 1.2).
	SearchItem(u int, filter string, rng int) int // 0x6519D0 ("EC", "EGC", "EK"), third argument 0
	ItemDist(u, i int) int                        // 0x653060: 3-D distance to item +0x56, truncated; 0 invalid
	ItemClass(i int) int                          // item +0x4E (1 gate, 4 wall, 10 ...), 0 invalid
	ItemHP(i int) int                             // class 1: +0xC2, class 4: +0xC6 of the item's sub-record
	ItemSize(i int) int                           // short(item type +0x24)
	RotationToItem(u, i int) int                  // 0x653000: bearing to the item (TURN argument)
	AimDiffItem(u, i int) int                     // 0x544690 aim test: round((bearing - heading) mod 360), 0..360
	RelAngleItem(u, i int) int                    // 0x65F0F0: relative angle to the item, truncated
	GateState(i int) int                          // 0x6524A0: gate +0xD1 (0 closed), -1 not a gate

	// Siege.
	HasSlot(u int, kind string) int // 0x656BB0: -1 gone, 0 not crewed, 1 crewed
	EngineItemClass(u int) int      // body type 0x6AF310(unit+0x309 model +0x5C)+4 (0xB CROSSBOW), 0x543800
	PushHost
}

// Slot is one crew slot of a siege engine (type +0x1AD arrays).
type Slot struct {
	Kind        uint8 // 1 = M (pusher), 2 = F (operator)
	Occupant    int   // recno, <1 free
	Reservation int   // recno, <1 free
	X, Y, Z     float32
	Dir         float32 // slot facing, degrees from the engine heading (type +0x1B5)
}

// PushHost carries the LARGE_WEAPON_PUSH data.
type PushHost interface {
	EngineValid(w int) bool // 0x656B50
	EngineOf(u int) int     // 0x656AF0: engine crewed by u, <1 none
	EngineGone(w int) bool
	EngineSlots(w int) []Slot
	CachedSlot(u int) int // unit +0x380, -1 none
	SetCachedSlot(u, i int)
	Reserve(w, slot, u int)
	Occupy(u, w, slot int) // 0x657670 success path
	// ReleaseSlot clears the crew link of u (+0x384/+0x388 = 0, +0x380 = -1)
	// and its slot (0x535020 dead engine; the caller clears the queue; the
	// weapon unequip / re-equip 0x50A480 / 0x65B9B0 are cosmetic and not
	// modelled; confirmed against 0x535020).
	ReleaseSlot(u int)
	// SeatIndex is u+0x388, the slot u occupies.
	SeatIndex(u int) int
	// SlotDist is 0x65DDB0: planar distance from u to its slot's world
	// position, -1 when the engine is gone or the index is out of range.
	SlotDist(u int) float32
	// DismissCrew is 0x657CC0(engine, slot): the slot's occupant leaves it.
	DismissCrew(w, slot int)
	// Heading / SetHeading are the unit heading in degrees (+0x1E).
	Heading(u int) float32
	SetHeading(u int, deg float32)
	// PushReach is REACH_DT (DAT_A3CC28 = 15 [C i34 1.4]).
	PushReach() float32
}
