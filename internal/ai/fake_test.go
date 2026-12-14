package ai

import "strings"

type fu struct {
	name                string
	class, rank         int
	dead, hit, atkAct   bool
	action              int
	x, y, z             float32
	task, rawTask       int
	para                [4]int
	leader, target      int
	mode                Mode
	seed, atk, def      int
	q                   OrderQueue
	behaviour, state    string
	cachedSlot          int
	engine              int
	canDown, downedNear bool
	canEnergy, canRush  bool
	hostileHero         bool
	enemyAttacking      bool
	blocked             bool
	r114                int
	canCut              bool
	cur                 int     // running order id
	heading             float32 // degrees
	seat                int
}

type fakeWorld struct {
	PushHost
	units      map[int]*fu
	rands      []int // scripted rand results (consumed in order); then 0
	randCalls  []int // n of each call
	clock      uint32
	search     map[string]int // key "u|filter|range" or "filter|*"
	slots      map[string]int
	scenario   int
	cut        bool
	ended      []int
	given      [][7]int // GiveTask calls: u, task, prio, p1, p2, p3, timeout
	refilled   bool
	projectile int
	rotProj    int
	aim        float32
	itemClass  int
	reached    bool
	dead       []int
	gone       bool
	big        bool
	dist       float32
	// push host
	engSlots          []Slot
	valid             bool
	reserved          [][3]int
	occupied          int
	pushReach         float32
	engGone           bool
	released, updated bool
	dismissed         [][2]int
	slotDist          float32
	stopped           []int
	followR           int
	searchEx          [][7]int // u, rng, fromLeader, place, ang1, ang2, result
	searchExF         []string // filter of each SearchEx call
	searchItem        []string // "filter|range" of each SearchItem call
	itemDist          int
	itClass           int
	itemHP            int
	itemSize          int
	rotItem           int
	relItem           int
	gate              int
}

func newFake() *fakeWorld {
	return &fakeWorld{units: map[int]*fu{}, search: map[string]int{}, slots: map[string]int{}, pushReach: 50}
}

func (w *fakeWorld) add(id int, f *fu) *fu { f.cachedSlot = -1; w.units[id] = f; return f }

func (w *fakeWorld) Rand(n int) int {
	w.randCalls = append(w.randCalls, n)
	if len(w.rands) == 0 {
		return 0
	}
	v := w.rands[0]
	w.rands = w.rands[1:]
	if v >= n {
		v = n - 1
	}
	return v
}
func (w *fakeWorld) Clock() uint32             { return w.clock }
func (w *fakeWorld) Dead(u int) bool           { return w.units[u].dead }
func (w *fakeWorld) Action(u int) int          { return w.units[u].action }
func (w *fakeWorld) InHitAction(u int) bool    { return w.units[u].hit }
func (w *fakeWorld) InAttackAction(u int) bool { return w.units[u].atkAct }
func (w *fakeWorld) TypeName(u int) string     { return w.units[u].name }
func (w *fakeWorld) Class(u int) int           { return w.units[u].class }
func (w *fakeWorld) Ranking(u int) int         { return w.units[u].rank }
func (w *fakeWorld) Pos(u int) (float32, float32, float32) {
	f := w.units[u]
	return f.x, f.y, f.z
}
func (w *fakeWorld) Dist(a, b int) float32 { return w.dist }
func (w *fakeWorld) Task(u int) int        { return w.units[u].task }
func (w *fakeWorld) RawTask(u int) int     { return w.units[u].rawTask }
func (w *fakeWorld) TaskPara(u, n int) int { return w.units[u].para[n] }
func (w *fakeWorld) EndTask(u int)         { w.ended = append(w.ended, u); w.units[u].task = 0 }
func (w *fakeWorld) GiveTask(u, task, prio, p1, p2, p3, timeout int) {
	w.given = append(w.given, [7]int{u, task, prio, p1, p2, p3, timeout})
	f := w.units[u]
	f.task, f.rawTask, f.para = task, task, [4]int{0, p1, p2, p3}
	f.q.Clear() // 0x527FB0 drops the order queue (0x528300)
}
func (w *fakeWorld) Leader(u int) int { return w.units[u].leader }
func (w *fakeWorld) TeamMembers(l int) []int {
	var out []int
	for id, f := range w.units {
		if f.leader == l || id == l {
			out = append(out, id)
		}
	}
	// deterministic
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}
func (w *fakeWorld) Target(u int) int   { return w.units[u].target }
func (w *fakeWorld) SetTarget(u, t int) { w.units[u].target = t }
func (w *fakeWorld) Search(u int, f string, r int) int {
	if v, ok := w.search[strings.Join([]string{f, itoa(r)}, "|")]; ok {
		return v
	}
	return w.search[f+"|*"]
}
func (w *fakeWorld) SearchEx(u int, f string, r, fl, pl, a1, a2 int) int {
	v := w.Search(u, f, r)
	w.searchEx = append(w.searchEx, [7]int{u, r, fl, pl, a1, a2, v})
	w.searchExF = append(w.searchExF, f)
	return v
}
func (w *fakeWorld) SearchItem(u int, f string, r int) int {
	w.searchItem = append(w.searchItem, f+"|"+itoa(r))
	return w.Search(u, f, r)
}
func (w *fakeWorld) ItemDist(u, i int) int                 { return w.itemDist }
func (w *fakeWorld) ItemClass(i int) int                   { return w.itClass }
func (w *fakeWorld) ItemHP(i int) int                      { return w.itemHP }
func (w *fakeWorld) ItemSize(i int) int                    { return w.itemSize }
func (w *fakeWorld) RotationToItem(u, i int) int           { return w.rotItem }
func (w *fakeWorld) AimDiffItem(u, i int) int              { return ((w.rotItem % 360) + 360) % 360 }
func (w *fakeWorld) RelAngleItem(u, i int) int             { return w.relItem }
func (w *fakeWorld) GateState(i int) int                   { return w.gate }
func (w *fakeWorld) CurrentOrder(u int) int                { return w.units[u].cur }
func (w *fakeWorld) FollowRadius(f int) int                { return w.followR }
func (w *fakeWorld) StopUnit(u int)                        { w.stopped = append(w.stopped, u) }
func (w *fakeWorld) SetTaskPara(u, n, v int)               { w.units[u].para[n] = v }
func (w *fakeWorld) SetMode(u int, m Mode)                 { w.units[u].mode = m }
func (w *fakeWorld) Mode(u int) Mode                       { return w.units[u].mode }
func (w *fakeWorld) SetBehaviour(u int, b string)          { w.units[u].behaviour = b }
func (w *fakeWorld) SetState(u int, s string)              { w.units[u].state = s }
func (w *fakeWorld) Range(u, kind int) int                 { return rangeFor(w.units[u].class, kind) }
func (w *fakeWorld) RotationTo(u, t int) int               { return 90 }
func (w *fakeWorld) ComboID(s string) int                  { return 100 + len(s) + int(s[len(s)-1]-'A')*10 }
func (w *fakeWorld) Queue(u int) *OrderQueue               { return &w.units[u].q }
func (w *fakeWorld) AtkChance(u int) int                   { return w.units[u].atk }
func (w *fakeWorld) AtkSeed(u int) int                     { return w.units[u].seed }
func (w *fakeWorld) SetAtkSeed(u, v int)                   { w.units[u].seed = v }
func (w *fakeWorld) DefChance(u int) int                   { return w.units[u].def }
func (w *fakeWorld) EnemyAttackingMe(u, e int) bool        { return w.units[u].enemyAttacking }
func (w *fakeWorld) TerrainBlocked(u, t int) bool          { return w.units[u].blocked }
func (w *fakeWorld) HostileToHero(u int) bool              { return w.units[u].hostileHero }
func (w *fakeWorld) HeroAlive(u int) bool                  { return true }
func (w *fakeWorld) HeroGateRecno114(u int) int            { return w.units[u].r114 }
func (w *fakeWorld) CanDownAttack(u int) bool              { return w.units[u].canDown }
func (w *fakeWorld) DownedEnemyNear(u int) bool            { return w.units[u].downedNear }
func (w *fakeWorld) CanEnergyAttack(u int) bool            { return w.units[u].canEnergy }
func (w *fakeWorld) CanRush(u int) bool                    { return w.units[u].canRush }
func (w *fakeWorld) RefillEnergy(u int)                    { w.refilled = true }
func (w *fakeWorld) ScenarioIndex() int                    { return w.scenario }
func (w *fakeWorld) NearestHostileProjectile(u, r int) int { return w.projectile }
func (w *fakeWorld) AimError(u, e int) float32             { return w.aim }
func (w *fakeWorld) RotationToProjectile(u, p int) int     { return w.rotProj }
func (w *fakeWorld) PlaceReached(p, u int) bool            { return w.reached }
func (w *fakeWorld) SetUnitDead(u int)                     { w.dead = append(w.dead, u) }
func (w *fakeWorld) TargetGone(t int, item bool) bool      { return w.gone }
func (w *fakeWorld) BigReach(u int) bool                   { return w.big }
func (w *fakeWorld) CutSceneActive() bool                  { return w.cut }
func (w *fakeWorld) CanProcessInCutScene(u int) bool       { return w.units[u].canCut }
func (w *fakeWorld) HasSlot(u int, k string) int           { return w.slots[k] }
func (w *fakeWorld) EngineItemClass(u int) int             { return w.itemClass }

func (w *fakeWorld) EngineValid(int) bool   { return w.valid }
func (w *fakeWorld) EngineOf(u int) int     { return w.units[u].engine }
func (w *fakeWorld) EngineGone(int) bool    { return w.engGone }
func (w *fakeWorld) EngineSlots(int) []Slot { return w.engSlots }
func (w *fakeWorld) CachedSlot(u int) int   { return w.units[u].cachedSlot }
func (w *fakeWorld) SetCachedSlot(u, i int) { w.units[u].cachedSlot = i }
func (w *fakeWorld) Reserve(e, s, u int)    { w.reserved = append(w.reserved, [3]int{e, s, u}) }
func (w *fakeWorld) Occupy(u, e, s int)     { w.occupied++ }
func (w *fakeWorld) ReleaseSlot(u int)      { w.released = true }
func (w *fakeWorld) SeatIndex(u int) int    { return w.units[u].seat }
func (w *fakeWorld) SlotDist(u int) float32 { return w.slotDist }
func (w *fakeWorld) DismissCrew(e, s int) {
	w.dismissed = append(w.dismissed, [2]int{e, s})
	w.updated = true
}
func (w *fakeWorld) Heading(u int) float32 {
	if f, ok := w.units[u]; ok {
		return f.heading
	}
	return 0
}
func (w *fakeWorld) SetHeading(u int, d float32) { w.units[u].heading = d }
func (w *fakeWorld) PushReach() float32          { return w.pushReach }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func rangeFor(class, kind int) int {
	return rulesUnitRange(class, kind)
}

// ids returns the queued order ids in queue order.
func ids(u *fu) []int {
	var out []int
	for _, o := range u.q.Orders() {
		out = append(out, o.ID)
	}
	return out
}
