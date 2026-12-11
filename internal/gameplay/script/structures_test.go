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
