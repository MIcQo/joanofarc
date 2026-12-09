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
	EndTask(u int)    // 0x652370
	Leader(u int) int // 0x4216D0 (0 none)
	TeamMembers(leader int) []int
	Target(u int) int
	SetTarget(u, t int)

	// Natives.
	Search(u int, filter string, rng int) int // 0x6517C0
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
	// TODO(ghidra h3 0x512070): defence-chance body not dumped; engine supplies it.
	DefChance(u int) int
	EnemyAttackingMe(u, e int) bool          // 0x651430
	TerrainBlocked(u, t int) bool            // 0x5130A0
	HostileToHero(u int) bool                // 0x5094D0 vs main character
	HeroAlive(u int) bool                    // hero exists, alive and is not u
	HeroGateRecno114(u int) int              // unit +0x114
	CanDownAttack(u int) bool                // 0x652AA0
	DownedEnemyNear(u int) bool              // 0x652820
	CanEnergyAttack(u int) bool              // 0x652C10
	CanRush(u int) bool                      // 0x652B00
	RefillEnergy(u int)                      // 0x523700
	ScenarioIndex() int                      // DAT_A58FA7 (unresolved global)
	NearestHostileProjectile(u, rng int) int // 0x467C30
	AimError(u, e int) float32               // 0x652F80 (degrees)

	PlaceReached(place, u int) bool   // 0x653F30 (RETREAT arrival)
	TargetGone(t int, item bool) bool // 0x428B70 / 0x65C8D0 (RTS attack targets)
	BigReach(u int) bool              // 0x430190 hero/mounted, or unit +0x22 > 1 (RTS_MOVE_TO x5 radius)

	// Cut scene.
	CutSceneActive() bool            // 0x4301C0 byte +0x744
	CanProcessInCutScene(u int) bool // unit +0x2E

	// Siege.
	HasSlot(u int, kind string) int // 0x656BB0: -1 gone, 0 not crewed, 1 crewed
	EngineItemClass(u int) int      // weapon item class (+0x309)
	PushHost
}

// Slot is one crew slot of a siege engine (type +0x1AD arrays).
type Slot struct {
	Kind        uint8 // 1 = M (pusher), 2 = F (operator)
	Occupant    int   // recno, <1 free
	Reservation int   // recno, <1 free
	X, Y, Z     float32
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
	ReleaseSlot(u int)
	UpdateEngineFromCrew(u, w int) // 0x657CC0
	// PushReach is DAT_A3CC28 from the gameplay config (TODO(ghidra h3 8.10): value unresolved).
	PushReach() float32
}
