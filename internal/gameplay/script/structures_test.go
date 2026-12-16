package script

import (
	"testing"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/resources"
)

// memStructs is memUnits plus a structure set (the stage structures are not
// in the item table).
type memStructs struct {
	*memUnits
	set *structure.Set
}

func (m *memStructs) Structure(i int) *structure.Structure { return m.set.Get(i) }
func (m *memStructs) StructureByName(n string) *structure.Structure {
	return m.set.ByName(n)
}

func TestStructureBuiltins(t *testing.T) {
	set := structure.NewSet()
	gp := &structure.Proto{Class: structure.ClassGate, HP: 1500, NeedKey: 1, Levels: []resources.ObjectLevel{{Kind: 1}}}
	wp := &structure.Proto{Class: structure.ClassWall, HP: 1000, Levels: []resources.ObjectLevel{{Kind: 1}}}
	g := structure.New(1, gp, [3]float32{}, 0, 0)
	g.Name = "castle_gate"
	w := structure.New(2, wp, [3]float32{}, 0, 0)
	set.Add(g)
	set.Add(w)
	m := &memStructs{memUnits: newMem(), set: set}
	vm := run(t, m, "INT id INT nk INT st INT hp INT wh INT wm INT op INT whg", `
		id = FUNC("search_item_by_name", "Castle_Gate")
		nk = FUNC("get_gate_need_key", 1)
		FUNC("set_gate_need_key", 1, 0)
		FUNC("set_gate_invincible", 1, 1)
		FUNC("set_gate_hp", 1, 900)
		hp = FUNC("get_gate_hp", 1)
		st = FUNC("get_gate_state", 1)
		op = FUNC("gate_open")
		FUNC("set_wall_hp", 2, 400)
		FUNC("set_wall_invincible", 2, 1)
		wh = FUNC("get_wall_hp", 2)
		wm = FUNC("get_wall_max_hp", 2)
		whg = FUNC("get_wall_hp", 1)`)
	ints(t, vm, map[string]int{"id": 1, "nk": 1, "hp": 900, "st": 0, "op": 0, "wh": 400, "wm": 1000, "whg": 0})
	if g.NeedKey != 0 || !g.Invulnerable || g.HP != 900 || !w.Invulnerable || w.HP != 400 {
		t.Fatalf("structure fields not written: gate %+v wall %+v", g, w)
	}
	// set_gate_invincible blocks damage; the damage shows in get_gate_hp.
	set.Post(g, structure.Event{Kind: structure.EvSiege, Sub: 2, ProjDamage: 100})
	if g.HP != 900 || !g.Attacked {
		t.Fatalf("invincible gate: hp %d attacked %v", g.HP, g.Attacked)
	}
	g.Invulnerable = false
	set.Post(g, structure.Event{Kind: structure.EvSiege, Sub: 2, ProjDamage: 100})
	vm = run(t, m, "INT hp INT atk", `
		hp = FUNC("get_gate_hp", 1)
		atk = FUNC("get_gate_attacked", 1)`)
	ints(t, vm, map[string]int{"hp": 800, "atk": 1})
}

// set_item_can_interact_flag 0x65E930 writes item +0x7E, the field the gate
// handler and the interact search read: the live structure follows.
func TestCanInteractFlagReachesStructure(t *testing.T) {
	set := structure.NewSet()
	g := structure.New(1, &structure.Proto{Class: structure.ClassGate, HP: 100}, [3]float32{}, 0, 0)
	set.Add(g)
	m := &memStructs{memUnits: newMem(), set: set}
	run(t, m, "INT a", `
		a = FUNC("add_item", "gate", "FRENCH")
		FUNC("set_item_can_interact_flag", 1, 0)`)
	if g.Trigger != 0 {
		t.Fatalf("flag 0: +0x7E = %#x", g.Trigger)
	}
	op := &structure.Operator{ID: 1, Shown: true}
	if set.Post(g, structure.Event{Kind: structure.EvInteract, Sub: 1, Op: op}); g.State != structure.GateClosed {
		t.Fatal("a gate with the flag cleared opened")
	}
	run(t, m, "", `FUNC("set_item_can_interact_flag", 1, 5)`)
	if g.Trigger != structure.EvInteract {
		t.Fatalf("flag 1: +0x7E = %#x", g.Trigger)
	}
	if set.Post(g, structure.Event{Kind: structure.EvInteract, Sub: 1, Op: op}); g.State == structure.GateClosed {
		t.Fatal("a gate with the flag set stayed closed")
	}
}

// Stage structures (not in TabItem) must still resolve in
// is_item_deleted_by_name, set_item_can_interact_flag and set_item_nation.
func TestStageStructureItemBuiltins(t *testing.T) {
	set := structure.NewSet()
	g := structure.New(42, &structure.Proto{Class: structure.ClassGate, HP: 1500}, [3]float32{}, 0, 1)
	g.Name = "Castle Gate"
	set.Add(g)
	m := &memStructs{memUnits: newMem(), set: set}

	vm := run(t, m, "INT id INT del INT delBad INT f0 INT f1 INT nat", `
		id = FUNC("search_item_by_name", "Castle Gate")
		del = FUNC("is_item_deleted_by_name", id, "Castle Gate")
		delBad = FUNC("is_item_deleted_by_name", id, "Other Gate")
		f0 = FUNC("set_item_can_interact_flag", id, 0)
		nat = FUNC("set_item_nation", id, "ENGLISH")
		f1 = FUNC("set_item_can_interact_flag", id, 1)`)
	ints(t, vm, map[string]int{"id": 42, "del": 0, "delBad": 1, "f0": 1, "f1": 1, "nat": 1})
	if g.Trigger != structure.EvInteract || g.Nation != 1 {
		t.Fatalf("gate after builtins: trigger=%#x nation=%d", g.Trigger, g.Nation)
	}
	g.Removed = true
	vm = run(t, m, "INT del", `del = FUNC("is_item_deleted_by_name", 42, "Castle Gate")`)
	ints(t, vm, map[string]int{"del": 1})
}
