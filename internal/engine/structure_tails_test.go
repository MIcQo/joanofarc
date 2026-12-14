package engine

import (
	"testing"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
)

// tailFixture: a keg (no section 10 record in the fresh save) built before a
// gate and a wall, so structure ids (build order 1, 2, 3) and item slots
// (1, 2) differ.
func tailFixture(t *testing.T) (*structure.Set, *savecompat.ItemArraySnapshot) {
	t.Helper()
	set := structure.NewSet()
	keg := structure.NewProto(resources.ObjectType{ID: 30}, structure.ClassKeg)
	gate := structure.NewProto(resources.ObjectType{ID: 31}, structure.ClassGate)
	gate.HP = 400
	wall := structure.NewProto(resources.ObjectType{ID: 32}, structure.ClassWall)
	wall.HP = 900
	wall.Levels = make([]resources.ObjectLevel, 3)
	set.Add(structure.New(1, keg, [3]float32{10, 20, 0}, 0, 0))
	set.Add(structure.New(2, gate, [3]float32{100, 200, 5}, 0, 0))
	set.Add(structure.New(3, wall, [3]float32{300, 400, 0}, 0, 0))
	items := &savecompat.ItemArraySnapshot{}
	for i, sp := range []savecompat.ObjectItemSpec{
		{Recno: 1, Type: 31, Class: savecompat.ItemClassGate, X: 100, Y: 200, Z: 5, HP: 400},
		{Recno: 2, Type: 32, Class: savecompat.ItemClassWall, X: 300, Y: 400, HP: 900, ModelLevel: 3},
	} {
		it, err := savecompat.NewObjectItem(sp)
		if err != nil {
			t.Fatalf("item %d: %v", i, err)
		}
		items.Slots = append(items.Slots, savecompat.ItemSlotSnapshot{Live: true, Item: it})
	}
	return set, items
}

// TestStructureTailsRoundTrip: live gate / wall state is written into the
// section 10 tails, read back into fresh structures and fixed up by
// structure.PostLoad (opening gate loads open, wall ghost dropped).
func TestStructureTailsRoundTrip(t *testing.T) {
	set, fresh := tailFixture(t)
	g, w := set.Get(2), set.Get(3)
	g.HP, g.State, g.Attacked, g.Invulnerable, g.FinalState = 150, structure.GateOpening, true, true, structure.GateOpen
	w.HP, w.Level, w.Invulnerable, w.GhostLevel = 333, 2, true, 3
	w.NavApplied = true // +0xE4, inside the raw wall tail

	out := exportStructureTails(fresh, set)
	if hp, _ := fresh.Slots[0].Item.GateHP(); hp != 400 {
		t.Fatalf("export mutated the fresh cache: gate HP %d", hp)
	}
	if hp, _ := out.Slots[0].Item.GateHP(); hp != 150 {
		t.Fatalf("gate HP %d, want 150", hp)
	}
	if st, _ := out.Slots[0].Item.GateState(); st != uint8(structure.GateOpening) {
		t.Fatalf("gate state %d", st)
	}
	if hp, _ := out.Slots[1].Item.WallHP(); hp != 333 || out.Slots[1].Item.DamageStage() != 2 {
		t.Fatalf("wall HP %d level %d", hp, out.Slots[1].Item.DamageStage())
	}

	// Through the file format and back.
	raw, err := savecompat.MarshalItemSection(out)
	if err != nil {
		t.Fatal(err)
	}
	back, err := savecompat.ParseItemSection(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	set2, _ := tailFixture(t)
	w2 := set2.Get(3)
	w2.Ghost, w2.AddLevel = structure.Fade{Active: true, Rate: 0.5}, 1
	set2.Get(2).Removed = true // removed in the live session, alive in the save
	restoreStructureTails(back, set2)
	g2 := set2.Get(2)
	if g2.Removed || g2.HP != 150 || g2.MaxHP != 400 || !g2.Attacked || !g2.Invulnerable || g2.FinalState != structure.GateOpen {
		t.Fatalf("gate restore %+v", g2)
	}
	if g2.State != structure.GateOpen || g2.Clip != "f_opened" || g2.Blockers {
		t.Fatalf("opening gate must load open: state %d clip %q blockers %v", g2.State, g2.Clip, g2.Blockers)
	}
	if w2.HP != 333 || w2.MaxHP != 900 || w2.Level != 2 || !w2.Invulnerable || !w2.NavApplied {
		t.Fatalf("wall restore %+v", w2)
	}
	if e := out.Slots[1].Item.Extra; e[wallTailNav] != 1 || e[wallTailNav+1] != 0 {
		t.Fatalf("wall +0xE4 word % x", e[wallTailNav:wallTailNav+2])
	}
	w.NavApplied = false
	if e := exportStructureTails(fresh, set).Slots[1].Item.Extra; e[wallTailNav] != 0 {
		t.Fatal("cleared +0xE4 saved as set")
	}
	if w2.GhostLevel != -1 || w2.AddLevel != -1 || w2.Ghost != (structure.Fade{}) || w2.Clip != "" || w2.Blockers {
		t.Fatalf("wall fix-up: ghost %d add %d clip %q blockers %v", w2.GhostLevel, w2.AddLevel, w2.Clip, w2.Blockers)
	}
	if k := set2.Get(1); k.HP != 0 || k.Level != 0 {
		t.Fatalf("keg touched: %+v", k)
	}
}

// TestStructureTailsMatchRetail: every gate and wall of the mission build
// finds its record in the retail auto-save, so a load restores it.
func TestStructureTailsMatchRetail(t *testing.T) {
	fsys, root := saveTestFS(t)
	for _, c := range []struct {
		n    int
		file string
	}{{1, "Mission1-AutoSave.SAV"}, {2, "Mission2-AutoSave.SAV"}} {
		s := bringUp(t, fsys, c.n)
		sf := retailSave(t, root, c.file)
		n, miss := 0, 0
		for _, st := range s.m.structs.All() {
			if st.Proto.Class != structure.ClassGate && st.Proto.Class != structure.ClassWall {
				continue
			}
			n++
			if structureTailItem(sf.Sections[9].Items, st) == nil {
				miss++
				t.Errorf("%s: %s %d (type %d at %v) has no record", c.file, st.Name, st.ID, st.Proto.TypeID, st.Pos)
			}
		}
		t.Logf("%s: %d gates / walls, %d unmatched", c.file, n, miss)
		// The retail tail carries the navigation flag +0xE4 as a 0 / 1 word.
		walls, set := 0, 0
		for _, sl := range sf.Sections[9].Items.Slots {
			if !sl.Live || sl.Item.Class != savecompat.ItemClassWall || len(sl.Item.Extra) != wallTailSize {
				continue
			}
			walls++
			switch v := uint16(sl.Item.Extra[wallTailNav]) | uint16(sl.Item.Extra[wallTailNav+1])<<8; v {
			case 0:
			case 1:
				set++
			default:
				t.Errorf("%s: wall +0xE4 = %d", c.file, v)
			}
		}
		t.Logf("%s: %d walls, +0xE4 set on %d", c.file, walls, set)
	}
}
