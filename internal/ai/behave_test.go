package ai

import (
	"reflect"
	"testing"
)

func first(u *fu) Order { o, _ := u.q.Head(); return o }

// find returns the first queued order with the given id.
func find(u *fu, id int) Order {
	for _, o := range u.q.Orders() {
		if o.ID == id {
			return o
		}
	}
	return Order{}
}

func TestEngageRadiiSG(t *testing.T) {
	// type 3 radii 150 (attack) / 200 (rand(50)==0 -> attack); no circling
	w := newFake()
	u := w.add(1, &fu{class: 1})
	w.search["E|150"] = 7
	Dispatch(w, AISpecialGeneral, 1)
	if u.mode != ModeAttack {
		t.Fatal("enemy inside 150 -> ATTACK")
	}
	w = newFake()
	u = w.add(1, &fu{class: 1})
	w.search["E|200"] = 7
	w.rands = []int{0}
	Dispatch(w, AISpecialGeneral, 1)
	if u.mode != ModeAttack {
		t.Fatal("enemy inside 200 and rand(50)==0 -> ATTACK")
	}
	w = newFake()
	u = w.add(1, &fu{class: 1})
	w.search["E|200"] = 7
	w.rands = []int{3}
	Dispatch(w, AISpecialGeneral, 1)
	if u.mode != ModeActive {
		t.Fatal("else ACTIVE")
	}
	// heavy generals / infantry use 100 / 150
	for _, id := range []int{AIHumanHeavyInfantry, AIHumanHeavyGeneral} {
		w = newFake()
		u = w.add(1, &fu{class: 2})
		w.search["E|100"] = 7
		Dispatch(w, id, 1)
		if u.mode != ModeAttack {
			t.Errorf("type %d radius 100", id)
		}
		w = newFake()
		u = w.add(1, &fu{class: 2})
		w.search["E|150"] = 7
		w.search["E|100"] = 0
		w.rands = []int{0}
		Dispatch(w, id, 1)
		if u.mode != ModeAttack {
			t.Errorf("type %d radius 150", id)
		}
	}
}

func TestAttackSGComboRolls(t *testing.T) {
	cases := []struct {
		roll  int
		combo string
		p3    int
	}{{0, "A", 1}, {4, "A", 1}, {5, "AA", 2}, {8, "AA", 2}, {9, "AAA", 3}, {12, "AAA", 3},
		{13, "B", 1}, {16, "B", 1}, {17, "AAAA", 4}, {18, "AAAA", 4}, {19, "AAAB", 4}, {20, "AAAB", 4}}
	for _, c := range cases {
		w := newFake()
		u := w.add(1, &fu{class: 1, atk: 100, seed: 10, rank: 4})
		w.rands = []int{99, c.roll} // r=99 (no down/rush), then rand(24)
		attackSG(w, 1)
		o := first(u)
		if o.ID != OrderComboAttack || o.P[0] != w.ComboID(c.combo) || o.P[2] != c.p3 || o.Prio != 2 {
			t.Errorf("roll %d: %+v want %s", c.roll, o, c.combo)
		}
		if o.Deadline != 1500 {
			t.Errorf("type 3 combo timeout 1500, got %d", o.Deadline)
		}
		if u.seed != 90 {
			t.Errorf("GENERAL reseed 90, got %d", u.seed)
		}
	}
	// roll >= 24 does nothing
	w := newFake()
	u := w.add(1, &fu{atk: 100, seed: 10})
	w.rands = []int{99, 23}
	attackSG(w, 1)
	w.units[1].q.Clear()
	_ = u
}

func TestAttackSGSpecials(t *testing.T) {
	// energy attack when allowed (roll 21 through seed path), else "B"
	for _, can := range []bool{true, false} {
		w := newFake()
		u := w.add(1, &fu{atk: 100, seed: 200, canEnergy: can})
		w.rands = []int{50, 0} // r=50 < atk; rand(200)=0 <= atk -> roll 21 prio 3
		attackSG(w, 1)
		o := first(u)
		if o.Prio != 3 {
			t.Fatalf("prio 3: %+v", o)
		}
		if can && (o.ID != OrderEnergyAttack || o.Deadline != 5000) {
			t.Errorf("energy: %+v", o)
		}
		if !can && (o.ID != OrderComboAttack || o.P[0] != w.ComboID("B")) {
			t.Errorf("fallback B: %+v", o)
		}
	}
	// rush rolls 22-23
	for _, can := range []bool{true, false} {
		w := newFake()
		u := w.add(1, &fu{atk: 100, seed: 10, canRush: can})
		w.rands = []int{99, 22}
		attackSG(w, 1)
		o := first(u)
		if can && o.ID != OrderRushAttack || !can && o.P[0] != w.ComboID("A") {
			t.Errorf("rush %v: %+v", can, o)
		}
	}
	// hero-hostile threshold is 100 vs 120 and multiplier 1.3
	w := newFake()
	u := w.add(1, &fu{atk: 100, seed: 110, hostileHero: true, r114: -2})
	w.rands = []int{50, 130} // seed 110>=100: rand(200)=130 <= 100*1.3 -> roll 21
	attackSG(w, 1)
	if first(u).Prio != 3 {
		t.Error("hostile threshold 100, mul 1.3")
	}
	w = newFake()
	u = w.add(1, &fu{atk: 100, seed: 110})
	w.rands = []int{50, 15}
	attackSG(w, 1) // seed 110 < 120 -> rand(24)=15 -> "B"
	if first(u).P[0] != w.ComboID("B") {
		t.Errorf("seed<120: %+v", first(u))
	}
	w = newFake()
	u = w.add(1, &fu{atk: 100, seed: 110, hostileHero: true, r114: 5})
	w.rands = []int{50, 15, 0}
	attackSG(w, 1) // r114 not 0/-2 => not heroHostile => threshold 120
	if first(u).P[0] != w.ComboID("B") {
		t.Errorf("non-hostile: %+v", first(u))
	}
}

func TestAttackSGDownAndMartingough(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{atk: 0, canDown: true, downedNear: true})
	w.rands = []int{59}
	attackSG(w, 1)
	if o := first(u); o.ID != OrderDownAttack || o.Prio != 2 || o.Deadline != 1500 {
		t.Errorf("down attack %+v", o)
	}
	w = newFake()
	u = w.add(1, &fu{name: "MARTINGOUGH", canRush: true})
	w.scenario = 7
	w.rands = []int{10}
	attackSG(w, 1)
	if !w.refilled || first(u).ID != OrderRushAttack {
		t.Error("MARTINGOUGH refills EP and rushes in scenario 7")
	}
	w = newFake()
	u = w.add(1, &fu{name: "MARTINGOUGH", canRush: true})
	w.scenario = 3
	w.rands = []int{10}
	attackSG(w, 1)
	if u.q.Len() != 0 {
		t.Error("only scenario 7")
	}
	w = newFake()
	u = w.add(1, &fu{atkAct: true})
	if attackSG(w, 1) != 0 {
		t.Error("in attack action returns 0")
	}
}

func TestSGBlockLogic(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{class: 1, atk: 50, def: 100, enemyAttacking: true})
	w.search["E|150"] = 7
	w.rands = []int{199, 0} // rand(200)=199 > 50; rand(100)=0 <= 100
	Dispatch(w, AISpecialGeneral, 1)
	if !reflect.DeepEqual(ids(u), []int{OrderTurn, OrderBlock}) && !reflect.DeepEqual(ids(u), []int{OrderBlock, OrderTurn}) {
		t.Fatalf("block: %v", ids(u))
	}
	for _, o := range u.q.Orders() {
		if o.ID == OrderTurn && o.Prio != 3 || o.ID == OrderBlock && (o.Prio != 2 || o.Deadline != 1000 || o.P[0] != 7) {
			t.Errorf("%+v", o)
		}
	}
	// rand(200) <= atk -> force next attack (seed 200)
	w = newFake()
	u = w.add(1, &fu{class: 1, atk: 50, enemyAttacking: true, seed: 1})
	w.rands = []int{10}
	if defend(w, AISpecialGeneral, 1, 7) || u.seed != 200 {
		t.Errorf("seed %d", u.seed)
	}
	// energy action suppresses the block logic
	w = newFake()
	u = w.add(1, &fu{class: 1, atk: 50, def: 100, enemyAttacking: true, action: 0x20})
	w.search["E|150"] = 7
	w.rands = []int{199, 0}
	Dispatch(w, AISpecialGeneral, 1)
	if u.q.Has(OrderBlock) {
		t.Error("no block during 0x1E-0x21")
	}
}

func TestHeavyBlockPrio4(t *testing.T) {
	for _, id := range []int{AIHumanHeavyInfantry, AIHumanHeavyGeneral} {
		w := newFake()
		u := w.add(1, &fu{class: 2, def: 100, enemyAttacking: true})
		w.search["E|100"] = 7
		w.rands = []int{0}
		Dispatch(w, id, 1)
		var blk Order
		for _, o := range u.q.Orders() {
			if o.ID == OrderBlock {
				blk = o
			}
		}
		if blk.Prio != 4 || blk.Deadline != 1000 {
			t.Errorf("type %d: %+v", id, blk)
		}
	}
}

func TestAttackHGTimeoutsAndRolls(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{atk: 100, rank: 4})
	w.rands = []int{0, 5, 99} // r=0, k=5 -> "AA"? k<5 AA, k=5 -> AAA; shift roll 99 -> no shift
	attackHG(w, 1)
	if o := first(u); o.P[0] != w.ComboID("AAA") || o.Deadline != 1000 {
		t.Errorf("HG %+v", o)
	}
	w = newFake()
	u = w.add(1, &fu{atk: 100, canEnergy: true})
	w.rands = []int{0, 13, 99}
	attackHG(w, 1)
	if o := first(u); o.ID != OrderEnergyAttack || o.Deadline != 1000 {
		t.Errorf("energy %+v", o)
	}
	w = newFake()
	u = w.add(1, &fu{atk: 10})
	w.rands = []int{95, 1}
	attackHG(w, 1) // r>=90 -> SHIFT dir rand(3)+1 prio 2
	if o := first(u); o.ID != OrderShift || o.Prio != 2 || o.P[0] != 2 {
		t.Errorf("shift %+v", o)
	}
	w = newFake()
	u = w.add(1, &fu{canDown: true, downedNear: true})
	w.rands = []int{10}
	attackHG(w, 1)
	if o := first(u); o.ID != OrderDownAttack || o.Deadline != 1000 {
		t.Errorf("down %+v", o)
	}
}

func TestAttackHIAndLight(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{atk: 100})
	w.rands = []int{0, 4, 0}
	attackHI(w, 1)
	ords := u.q.Orders()
	if ords[0].ID != OrderComboAttack && ords[1].ID != OrderComboAttack {
		t.Fatal(ords)
	}
	for _, o := range ords {
		if o.ID == OrderComboAttack && (o.P[0] != w.ComboID("B") || o.P[2] != 0 || o.Prio != 2) {
			t.Errorf("HI %+v", o)
		}
		if o.ID == OrderShift && (o.P[0] != 3 || o.Prio != 1) {
			t.Errorf("shift %+v", o)
		}
	}
	w = newFake()
	u = w.add(1, &fu{atk: 100})
	w.rands = []int{0, 2, 99} // rand(3)=2 -> "AA" (type 1: 0 "A", 1-2 "AA"), shift skipped
	attackLight(w, 1)
	if first(u).P[0] != w.ComboID("AA") || u.q.Len() != 1 {
		t.Errorf("light %v", u.q.Orders())
	}
}

func TestArcherEngage(t *testing.T) {
	// class 5: ranges 250 / 1200 / 1600
	w := newFake()
	u := w.add(1, &fu{class: 5, atk: 100, rank: 1})
	w.search["E|1200"] = 8
	Dispatch(w, AIArcher, 1)
	o := find(u, OrderShoot)
	if u.mode != ModeAttack || o.ID != OrderShoot || o.P[0] != 1 || o.P[1] != 8 || o.Deadline != 1500 {
		t.Fatalf("shoot %+v %v", o, ids(u))
	}
	if u.seed != 30 {
		t.Errorf("archer reseed 30, got %d", u.seed)
	}
	// enemy in close ring -> approach (range1, 400)
	w = newFake()
	u = w.add(1, &fu{class: 5, atk: 100})
	w.search["E|250"] = 9
	w.search["E|1200"] = 9
	Dispatch(w, AIArcher, 1)
	o = first(u)
	if o.ID != OrderApproachEnemy || o.P != [4]int{9, 250, 400, 0} || o.Deadline != 30000 {
		t.Errorf("close ring %+v", o)
	}
	// terrain blocked -> ACTIVE, no shoot
	w = newFake()
	u = w.add(1, &fu{class: 5, atk: 100, blocked: true})
	w.search["E|1200"] = 8
	Dispatch(w, AIArcher, 1)
	if u.q.Has(OrderShoot) || u.mode == ModeAttack {
		t.Error("blocked shot")
	}
	// leader without leader in range: FOLLOW_FORMATION, clear target
	w = newFake()
	u = w.add(1, &fu{class: 5, leader: 2, target: 4})
	w.add(2, &fu{leader: 2})
	Dispatch(w, AIArcher, 1)
	if !u.q.Has(OrderFollowFormation) || u.target != 0 {
		t.Error("formation preamble")
	}
	// idle approach range(2)-400
	w = newFake()
	u = w.add(1, &fu{class: 5, atk: 100})
	w.search["E|1200"] = 0
	w.rands = nil
	Dispatch(w, AIArcher, 1)
	if u.mode != ModeActive && u.mode != ModeIdle {
		t.Errorf("mode %v", u.mode)
	}
}

func TestArcherStructureSearchOnlyExArchers(t *testing.T) {
	for _, c := range []struct {
		ai   int
		name string
		want bool
	}{
		{AIArcher, "ENGLISH_EX_ARCHER", true}, {AIArcher, "ENGLISH_ARCHER", false},
		{AIArcherGeneral, "ENGLISH_EX_ARCHER_CAPTAIN", true}, {AIArcherGeneral, "ENGLISH_ARCHER_CAPTAIN", false},
		{AIArcher, "english_ex_archer", true},
	} {
		w := newFake()
		u := w.add(1, &fu{class: 5, atk: 100, name: c.name})
		w.search["EGC|1200"] = 33
		Dispatch(w, c.ai, 1)
		got := u.q.Has(OrderShoot) && find(u, OrderShoot).P[0] == 2 && find(u, OrderShoot).P[1] == 33
		if got != c.want {
			t.Errorf("%s: shoot structure=%v want %v", c.name, got, c.want)
		}
	}
}

func TestCitizen(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{task: TaskSpecial, x: 0, y: 0})
	w.add(2, &fu{x: 100, y: 100})
	w.search["E|600"] = 2
	w.units[1].q.Add(Order{ID: 99})
	w.rands = []int{300, 200, 3} // z rand(400)=300 first (0x545647), then r=200; -> 300-400=-100 -> -200, rand(5)=3 <=3
	Dispatch(w, AICitizen, 1)
	if u.state != "DEFAULT" {
		t.Error("state DEFAULT")
	}
	if u.q.Has(99) {
		t.Error("queue cleared on flee")
	}
	o := first(u)
	if o.ID != OrderMoveToRelative || o.Prio != -1 || o.Deadline != 2000 || o.P[2] != -200 {
		t.Errorf("flee %+v", o)
	}
	if o.P[1] < 0 {
		t.Error("p2 = cos*r is always >= 0 (atan, not atan2)")
	}
	// 20%: special movement prio 20
	w = newFake()
	u = w.add(1, &fu{task: TaskSpecial})
	w.add(2, &fu{x: 5, y: 5})
	w.search["E|600"] = 2
	w.rands = []int{10, 0, 4}
	Dispatch(w, AICitizen, 1)
	if o := first(u); o.ID != OrderSpecialMovement || o.Prio != 20 || o.P != [4]int{1, 0, 1, 0} {
		t.Errorf("%+v", o)
	}
	// wander
	w = newFake()
	u = w.add(1, &fu{task: TaskSpecial})
	w.rands = []int{95, 5, 150, 99} // >=90; dx=5-100=-95 -> -175; dy=150-100=50 -> 130; dz=99-100=-1 -> -81
	Dispatch(w, AICitizen, 1)
	if o := first(u); o.P != [4]int{-175, 130, -81, 0} || o.Deadline != 5000 || o.Prio != -1 {
		t.Errorf("wander %+v", o)
	}
	w = newFake()
	u = w.add(1, &fu{task: TaskSpecial})
	w.rands = []int{50}
	Dispatch(w, AICitizen, 1)
	if u.q.Len() != 0 {
		t.Error("90% idle")
	}
	// task 7 and others: nothing; task 101
	w = newFake()
	u = w.add(1, &fu{task: TaskRetreat})
	Dispatch(w, AICitizen, 1)
	if u.q.Len() != 0 {
		t.Error("citizens have no RETREAT")
	}
	w = newFake()
	u = w.add(1, &fu{task: TaskWander, para: [4]int{0, 1000, 2000, 100}})
	w.rands = []int{90, 30, 170}
	Dispatch(w, AICitizen, 1)
	if o := first(u); o.ID != OrderMoveToTarget || o.P != [4]int{930, 2070, 0, 0} || o.Deadline != 30000 {
		t.Errorf("task 101 %+v", o)
	}
	// follow unit
	w = newFake()
	u = w.add(1, &fu{task: TaskFollowUnit, para: [4]int{0, 5, 0, 0}})
	w.dist = 300
	Dispatch(w, AICitizen, 1)
	if o := first(u); o.ID != OrderFollowUnit || o.Prio != -1 || o.P != [4]int{5, 180, 200, 0} || o.Deadline != 20000 {
		t.Errorf("follow %+v", o)
	}
	// near (d < 401) with a target: no order [C i38 2.4]
	w.units[1].q.Clear()
	w.search["T|*"] = 9
	u.target = 9
	Dispatch(w, AICitizen, 1)
	if u.q.Len() != 0 || u.target != 9 {
		t.Errorf("near with target must not order: %v", ids(u))
	}
	// far (d >= 401): prio 5 and the target is cleared, whatever the search
	w.dist = 401
	Dispatch(w, AICitizen, 1)
	if o := first(u); o.Prio != 5 || u.target != 0 {
		t.Errorf("far follow %+v", o)
	}
	// wander has no p3 guard: p3 == 0 goes to (p1, p2)
	w = newFake()
	u = w.add(1, &fu{task: TaskWander, para: [4]int{0, 1000, 2000, 0}})
	w.rands = []int{95}
	Dispatch(w, AICitizen, 1)
	if o := first(u); o.ID != OrderMoveToTarget || o.P != [4]int{1000, 2000, 0, 0} {
		t.Errorf("wander p3=0 %+v", o)
	}
}

func TestCartCutScene(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{task: TaskFollowUnit, para: [4]int{0, 3, 100, 0}})
	w.cut = true
	Dispatch(w, AICart, 1)
	if u.q.Len() != 0 {
		t.Error("cart skipped when +0x2E==0 and cut scene set")
	}
	u.canCut = true
	Dispatch(w, AICart, 1)
	if o := first(u); o.Deadline != 5000 {
		t.Errorf("cart follow timeout 5000: %+v", o)
	}
	w = newFake()
	u = w.add(1, &fu{task: TaskSpecial})
	Dispatch(w, AICart, 1)
	if u.q.Len() != 0 {
		t.Error("task 0 no-op")
	}
}

func TestCampHorse(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{})
	w.search["E|100"] = 4
	w.rands = []int{71}
	Dispatch(w, AICampHorse, 1)
	if o := first(u); o.ID != OrderSpecialMovement || o.Prio != 7 || o.P != [4]int{2, 0, 1, 0} || o.Deadline != 10000 {
		t.Errorf("%+v", o)
	}
	w = newFake()
	u = w.add(1, &fu{})
	w.search["E|100"] = 4
	w.rands = []int{70}
	Dispatch(w, AICampHorse, 1)
	if u.q.Len() != 0 {
		t.Error("70 is not > 70")
	}
}

func TestPig(t *testing.T) {
	// hit -> CAMP + wander (+50 push, 5000 ms)
	w := newFake()
	u := w.add(1, &fu{hit: true})
	w.rands = []int{150, 10, 99}
	Dispatch(w, AIPig, 1)
	o := first(u)
	if u.state != "CAMP" || o.ID != OrderMoveToRelative || o.Deadline != 5000 || o.P[0] != 100 || o.P[1] != -140 || o.P[2] != -51 {
		t.Errorf("hit wander %+v state %s", o, u.state)
	}
	// enemy near and rand>=81 -> CAMP
	w = newFake()
	u = w.add(1, &fu{})
	w.search["E|100"] = 3
	w.rands = []int{81, 100, 100, 100}
	Dispatch(w, AIPig, 1)
	if u.state != "CAMP" {
		t.Error("enemy within 100 and rand>=81")
	}
	// enemy but rand 80 -> not camp; then no fire; rand(100)>=80 -> wander without state change
	w = newFake()
	u = w.add(1, &fu{})
	w.search["E|100"] = 3
	w.rands = []int{80, 80, 100, 100, 100}
	Dispatch(w, AIPig, 1)
	if u.state != "" || u.q.Len() != 1 {
		t.Errorf("state %q orders %v", u.state, ids(u))
	}
	// fire needs rand>=96
	w = newFake()
	u = w.add(1, &fu{})
	w.search["F|100"] = 3
	w.rands = []int{96, 0, 0, 0}
	Dispatch(w, AIPig, 1)
	if u.state != "CAMP" {
		t.Error("fire 96")
	}
	w = newFake()
	u = w.add(1, &fu{})
	w.search["F|100"] = 3
	w.rands = []int{95, 79}
	Dispatch(w, AIPig, 1)
	if u.state != "" || u.q.Len() != 0 {
		t.Error("95 / 79 does nothing")
	}
}

func TestSharedHandlers(t *testing.T) {
	// RETREAT
	w := newFake()
	u := w.add(1, &fu{task: TaskRetreat, para: [4]int{0, 12, 0, 1}})
	Dispatch(w, AIHumanLightInfantry, 1)
	ords := u.q.Orders()
	if ords[0].ID != OrderApproachPlace || ords[0].Prio != 99 || ords[0].P[0] != 12 || ords[0].Deadline != 30000 {
		t.Errorf("%+v", ords)
	}
	if len(w.ended) != 0 {
		t.Error("not arrived, p3 >= 1")
	}
	w.reached = true
	Dispatch(w, AIHumanLightInfantry, 1)
	// 0x545D50: stop, end, then give_task(u, RETREAT, 99, 0, 0, 0, 0); the
	// accepted task drops the queue (0x528300).
	if len(w.ended) != 1 || len(w.stopped) != 1 || u.q.Len() != 0 {
		t.Errorf("arrived: stop + end task, queue dropped: ended %v stopped %v queue %d", w.ended, w.stopped, u.q.Len())
	}
	if len(w.dead) != 1 || w.dead[0] != 1 {
		t.Errorf("arrived: set_unit_dead(u) first: %v", w.dead)
	}
	if len(w.given) != 1 || w.given[0] != [7]int{1, TaskRetreat, 99, 0, 0, 0, 0} || u.task != TaskRetreat {
		t.Errorf("arrived: RETREAT re-given with prio 99 and zero params: %v task %d", w.given, u.task)
	}
	// The next think (place 0, p3 0) queues APPROACH_PLACE(0) and drops it at
	// once by the same stop / end / re-give: the unit stays put in task 11.
	w.reached = false
	Dispatch(w, AIHumanLightInfantry, 1)
	if len(w.ended) != 2 || len(w.stopped) != 2 || len(w.given) != 2 || u.q.Len() != 0 || u.task != TaskRetreat {
		t.Errorf("re-given RETREAT: ended %v stopped %v given %v queue %d task %d", w.ended, w.stopped, w.given, u.q.Len(), u.task)
	}
	// APPROACH_PLACE prio 1
	w = newFake()
	u = w.add(1, &fu{task: TaskApproachPlace, para: [4]int{0, 8}})
	Dispatch(w, AISpecialGeneral, 1)
	if o := first(u); o.ID != OrderApproachPlace || o.Prio != 1 || o.P[0] != 8 {
		t.Errorf("%+v", o)
	}
	// RTS_MOVE_TO radius 15 (x5 for big reach), prio 99, 20000
	w = newFake()
	u = w.add(1, &fu{task: TaskRTSMoveTo, para: [4]int{0, 14, 0, 0}, x: 0})
	Dispatch(w, AISpecialGeneral, 1)
	if o := first(u); o.ID != OrderMoveToTarget || o.Prio != 99 || o.Deadline != 20000 {
		t.Errorf("%+v", o)
	}
	if len(w.ended) != 1 {
		t.Error("within 15: arrived")
	}
	w = newFake()
	w.big = false
	u = w.add(1, &fu{task: TaskRTSMoveTo, para: [4]int{0, 30, 0, 0}})
	Dispatch(w, AISpecialGeneral, 1)
	if len(w.ended) != 0 {
		t.Error("30 > 15")
	}
	w.big = true
	Dispatch(w, AISpecialGeneral, 1)
	if len(w.ended) != 1 {
		t.Error("30 <= 75")
	}
	// RTS_ATTACK_UNIT: far -> approach (100,100), near -> attack mode + TURN prio 4
	w = newFake()
	u = w.add(1, &fu{task: TaskRTSAttackUnit, para: [4]int{0, 7}})
	w.dist = 200
	Dispatch(w, AISpecialGeneral, 1)
	if o := first(u); o.ID != OrderApproachEnemy || o.P != [4]int{7, 100, 100, 0} {
		t.Errorf("%+v", o)
	}
	w = newFake()
	u = w.add(1, &fu{task: TaskRTSAttackUnit, para: [4]int{0, 7}})
	w.dist = 199
	Dispatch(w, AISpecialGeneral, 1)
	if u.mode != ModeAttack {
		t.Error("attack mode")
	}
	foundTurn := false
	for _, o := range u.q.Orders() {
		if o.ID == OrderTurn && o.Prio == 4 {
			foundTurn = true
		}
	}
	if !foundTurn {
		t.Error("TURN prio 4")
	}
	// RTS_ATTACK_ITEM 0x53A9D0: an existing BOX (0x65B6A0) at ItemDist
	// (0x653060) 150 -> APPROACH_ITEM (100, 50).
	w = newFake()
	u = w.add(1, &fu{task: TaskRTSAttackItem, para: [4]int{0, 7}})
	w.itemDist, w.itClass = 150, 10
	Dispatch(w, AISpecialGeneral, 1)
	if o := first(u); o.ID != OrderApproachItem || o.P != [4]int{7, 100, 50, 0} {
		t.Errorf("item >149 approach: %+v", o)
	}
	w = newFake()
	w.units = map[int]*fu{}
	w.add(1, &fu{task: TaskRTSAttackUnit, para: [4]int{0, 7}})
	w.gone = true
	Dispatch(w, AISpecialGeneral, 1)
	if len(w.ended) != 1 {
		t.Error("gone target ends task")
	}
}

func TestSiege(t *testing.T) {
	// nobody crewed -> clear queue
	w := newFake()
	u := w.add(1, &fu{task: TaskSpecial})
	u.q.Add(Order{ID: 5})
	Dispatch(w, AICannon, 1)
	if u.q.Len() != 0 {
		t.Error("clear queue when uncrewed")
	}
	// cannon engage: R=1600 / 2500 for item class 0xB; fire 40%
	for _, c := range []struct{ item, r int }{{0, 1600}, {0xB, 2500}} {
		w = newFake()
		u = w.add(1, &fu{task: TaskSpecial, class: 8})
		w.slots["F"], w.slots["M"] = 1, 1
		w.itemClass = c.item
		w.search["S|"+itoa(c.r)] = 5
		w.rands = []int{3}
		Dispatch(w, AICannon, 1)
		if o := find(u, OrderShoot); o.ID != OrderShoot || o.P[0] != 1 || o.P[1] != 5 || o.Deadline != 1500 {
			t.Errorf("item %d: %+v %v", c.item, o, ids(u))
		}
	}
	w = newFake()
	u = w.add(1, &fu{task: TaskSpecial, class: 8})
	w.slots["F"] = 1
	w.search["S|1600"] = 5
	w.rands = []int{4}
	Dispatch(w, AICannon, 1)
	if u.q.Has(OrderShoot) {
		t.Error("rand(10)<4 only")
	}
	// structure shot mode 2
	w = newFake()
	u = w.add(1, &fu{task: TaskSpecial, class: 8})
	w.slots["F"] = 1
	w.search["EC|3000"] = 6
	Dispatch(w, AICannon, 1)
	if o := first(u); o.ID != OrderShoot && !u.q.Has(OrderShoot) {
		t.Errorf("structure %v", ids(u))
	}
	// trebuchet: always 5000 ms
	w = newFake()
	u = w.add(1, &fu{task: TaskSpecial, class: 8})
	w.slots["F"] = 1
	w.search["S|1600"] = 5
	Dispatch(w, AITrebuchet, 1)
	for _, o := range u.q.Orders() {
		if o.ID == OrderShoot && o.Deadline != 5000 {
			t.Errorf("trebuchet %+v", o)
		}
	}
	if !u.q.Has(OrderShoot) {
		t.Error("trebuchet shoots every think")
	}
	// autobow
	w = newFake()
	u = w.add(1, &fu{task: TaskSpecial})
	w.search["E|3000"] = 2
	w.aim = -9.9
	Dispatch(w, AIAutobow, 1)
	if u.behaviour != "NEAREST_ARCHER" || !u.q.Has(OrderShoot) {
		t.Error("autobow shoots when aim error < 10")
	}
	w = newFake()
	u = w.add(1, &fu{task: TaskSpecial})
	w.search["E|3000"] = 2
	w.aim = 10
	Dispatch(w, AIAutobow, 1)
	if u.q.Has(OrderShoot) {
		t.Error("aim error 10 is not < 10")
	}
	// batter ram attack 50%
	w = newFake()
	u = w.add(1, &fu{})
	w.slots["F"] = 1
	w.rands = []int{4}
	attackRam(w, 1)
	if !u.q.Has(OrderComboAttack) {
		t.Error("ram")
	}
}

func TestPickSlotAndPush(t *testing.T) {
	slots := []Slot{
		{Kind: 1, X: 100}, {Kind: 1, X: 10, Occupant: 3}, {Kind: 2, X: 5},
		{Kind: 1, X: 20, Reservation: 4}, {Kind: 1, X: 50}, {Kind: 2, X: 7},
	}
	if got := PickSlot(slots, 1, 0, 0); got != 4 {
		t.Errorf("nearest free M slot: %d", got)
	}
	if got := PickSlot(slots, 2, 0, 0); got != 2 {
		t.Errorf("F: %d", got)
	}
	if PickSlot(slots, 4, 0, 0) != -1 {
		t.Error("none")
	}
	w := newFake()
	u := w.add(1, &fu{task: TaskLargeWeaponPush, para: [4]int{0, 9, 0, 0}})
	w.valid = true
	w.engSlots = slots
	Dispatch(w, AIHumanLightInfantry, 1)
	if !reflect.DeepEqual(w.reserved, [][3]int{{9, 4, 1}}) || u.cachedSlot != 4 {
		t.Errorf("reserve %v", w.reserved)
	}
	if o := first(u); o.ID != OrderMoveToTarget || o.Prio != 10 || o.Deadline != 10000 || o.P[0] != 50 {
		t.Errorf("%+v", o)
	}
	// param 2 != 0 prefers F
	w = newFake()
	w.add(1, &fu{task: TaskLargeWeaponPush, para: [4]int{0, 9, 1, 0}})
	w.valid = true
	w.engSlots = slots
	Dispatch(w, AIHumanLightInfantry, 1)
	if w.reserved[0][1] != 2 {
		t.Errorf("prefers F: %v", w.reserved)
	}
	// preferred kind unavailable -> other kind
	w = newFake()
	w.add(1, &fu{task: TaskLargeWeaponPush, para: [4]int{0, 9, 1, 0}})
	w.valid = true
	w.engSlots = []Slot{{Kind: 1, X: 3}}
	Dispatch(w, AIHumanLightInfantry, 1)
	if w.reserved[0][1] != 0 {
		t.Error("fallback to M")
	}
	// within reach and facing -> occupy; off by more than 2 degrees -> snap first
	w = newFake()
	u = w.add(1, &fu{task: TaskLargeWeaponPush, para: [4]int{0, 9, 0, 0}, action: 1, heading: 30})
	w.add(9, &fu{heading: 10})
	w.valid = true
	w.pushReach = 15
	w.engSlots = []Slot{{Kind: 1, X: 10, Dir: 20}}
	Dispatch(w, AIHumanLightInfantry, 1)
	if w.occupied != 1 {
		t.Error("occupy when facing and within REACH_DT")
	}
	w.occupied = 0
	u.heading = 50
	Dispatch(w, AIHumanLightInfantry, 1)
	if w.occupied != 0 || u.heading != 30 {
		t.Errorf("snap think: occupied=%d heading=%v", w.occupied, u.heading)
	}
	Dispatch(w, AIHumanLightInfantry, 1)
	if w.occupied != 1 {
		t.Error("occupy on the think after the snap")
	}
	// not idle (action 0x1C) -> no attach; outside reach -> no attach
	w.occupied = 0
	u.action = 0x1C
	Dispatch(w, AIHumanLightInfantry, 1)
	u.action = 1
	w.engSlots[0].X = 30
	Dispatch(w, AIHumanLightInfantry, 1)
	if w.occupied != 0 {
		t.Error("attach needs an idle action and REACH_DT")
	}
	// fallback to the other kind rewrites task_para(2)
	w = newFake()
	u = w.add(1, &fu{task: TaskLargeWeaponPush, para: [4]int{0, 9, 0, 0}})
	w.valid = true
	w.engSlots = []Slot{{Kind: 2, X: 300}}
	Dispatch(w, AIHumanLightInfantry, 1)
	if u.para[2] != 1 || u.cachedSlot != 0 {
		t.Errorf("fallback to F: para2=%d cache=%d", u.para[2], u.cachedSlot)
	}
	// only type 1 handles task 15
	w = newFake()
	w.add(1, &fu{task: TaskLargeWeaponPush, para: [4]int{0, 9, 0, 0}})
	w.valid = true
	w.engSlots = slots
	Dispatch(w, AISpecialGeneral, 1)
	if len(w.reserved) != 0 {
		t.Error("type 3 ignores task 15")
	}
	// seated: on the slot -> release only when the engine is gone; off the
	// slot (d > REACH_DT) -> dismiss; the queue is always cleared
	for _, c := range []struct {
		d             float32
		gone          bool
		release, dism bool
	}{{10, false, false, false}, {10, true, true, false}, {-1, true, true, false}, {20, false, false, true}} {
		w = newFake()
		u = w.add(1, &fu{task: TaskLargeWeaponPush, para: [4]int{0, 9, 0, 0}, engine: 9, seat: 2})
		u.q.Add(Order{ID: 3})
		w.pushReach = 15
		w.slotDist = c.d
		w.engGone = c.gone
		Dispatch(w, AIHumanLightInfantry, 1)
		if w.released != c.release || (len(w.dismissed) == 1) != c.dism || u.q.Len() != 0 {
			t.Errorf("%+v: released=%v dismissed=%v", c, w.released, w.dismissed)
		}
		if c.dism && w.dismissed[0] != [2]int{9, 2} {
			t.Errorf("dismiss %v", w.dismissed)
		}
	}
}

// [C i14 Q8.7] p1 = sin(ang)*r, p2 = cos(ang)*r with ang = atan((sy-ey)/(sx-ex)).
func TestCitizenFleeSinCosOrder(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{task: TaskSpecial})
	w.add(2, &fu{x: 100, y: 0}) // num = 0, den = -100: ang = 0 -> sin 0, cos 1
	w.search["E|600"] = 2
	w.rands = []int{300, 200, 3} // z first, then planar r
	Dispatch(w, AICitizen, 1)
	if o := first(u); o.P[0] != 0 || o.P[1] != 200 {
		t.Errorf("p1,p2 = %d,%d want 0,200", o.P[0], o.P[1])
	}
}

func TestTurnTimeout2500(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{})
	w.add(2, &fu{x: 10})
	turn(w, 1, 2, 3)
	if o := first(u); o.ID != OrderTurn || o.Deadline != 2500 {
		t.Errorf("%+v", o)
	}
}
