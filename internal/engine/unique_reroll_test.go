package engine

import (
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/resources"
)

func uniqueHost() *unitsHost {
	return &unitsHost{
		ents: entities.NewWorldEntities(),
		items: &resources.ItemCatalogue{Items: []resources.ItemDef{
			{Code: "plain"}, {Code: "uniq", UniqueItem: true}, {Code: "subst"},
		}},
		drops: resources.NewDropLists([]resources.DropList{
			{Name: "unique_random_list", Entries: []resources.DropEntry{{Item: 3, Level: 4, Weight: 10}}, Total: 10},
		}),
		DropRand: func(n int) int { return 0 },
	}
}

// TestUniqueRegistryAndReroll: 0x472620 lists a unique type once, only for
// UniqueItem types; 0x472740 tests it; the death drop re-rolls a handed-out
// unique treasure through unique_random_list and writes it back (0x50AFE0).
func TestUniqueRegistryAndReroll(t *testing.T) {
	h := uniqueHost()
	h.noteUnique(1) // not unique
	h.noteUnique(2)
	h.noteUnique(2)
	if len(h.UniqueGot) != 1 || h.UniqueGot[0] != 2 || !h.uniqueHandedOut(2) || h.uniqueHandedOut(1) {
		t.Fatalf("registry %v", h.UniqueGot)
	}
	if id, lvl := h.rerollUnique(1, 7); id != 1 || lvl != 7 {
		t.Fatal("a plain item is never re-rolled")
	}
	if id, lvl := h.rerollUnique(2, 7); id != 3 || lvl != 4 {
		t.Fatalf("handed-out unique: got %d/%d want 3/4", id, lvl)
	}
	fresh := uniqueHost()
	if id, _ := fresh.rerollUnique(2, 7); id != 2 {
		t.Fatal("a unique not yet handed out stays")
	}

	m := &missionScript{unitsHost: h}
	rec := h.ents.Units.Add(entities.Unit{NationID: 3})
	up, _ := h.ents.Units.Get(rec)
	putU16(up.Raw[:], unitOffTreasure, 2)
	putU16(up.Raw[:], unitOffTreasureV, 7)
	m.DropUnique(int(rec))
	if rdI16(up.Raw[:], unitOffTreasure) != 3 || rdI16(up.Raw[:], unitOffTreasureV) != 4 {
		t.Fatalf("treasure not rewritten: %d/%d", rdI16(up.Raw[:], unitOffTreasure), rdI16(up.Raw[:], unitOffTreasureV))
	}
	found := false
	for n := 1; n <= h.ents.Items.Slots(); n++ {
		if it, ok := h.ents.Items.Get(int32(n)); ok && rdI16(it.Raw[:], 0x0A) == 3 {
			found = true
			// 0x50AFE0: item nation +8 = unit nation, 0x52 record (level
			// +0x1C7) at +0xA2.
			if rdI16(it.Raw[:], itemOffNation) != 3 || it.Tail == nil || m.floor[int32(n)].level != 4 {
				t.Fatalf("drop record: nation %d tail %v floor %+v", rdI16(it.Raw[:], itemOffNation), it.Tail != nil, m.floor[int32(n)])
			}
		}
	}
	if !found {
		t.Fatal("the substitute was not dropped")
	}
}

// TestPlacedTreasureListFirst: a .uni Treasure name is a DROPITEM.RES list
// first (draw, TreasureLevel ignored), an item code second; a name that is
// neither leaves the spawn roll (0x558A60, i48 8).
func TestPlacedTreasureListFirst(t *testing.T) {
	h := uniqueHost()
	h.drops = resources.NewDropLists([]resources.DropList{
		{Name: "fd_meat", Entries: []resources.DropEntry{{Item: 3, Level: 2, Weight: 100}}, Total: 100},
	})
	draws := 0
	h.DropRand = func(n int) int { draws++; return 0 }
	var u entities.Unit
	h.initPlaced(&u, resources.UnitPlacement{Treasure: "FD_MEAT", TreasureLevel: 9})
	if rdI16(u.Raw[:], 0x1C5) != 3 || rdI16(u.Raw[:], 0x1C7) != 2 || draws != 1 {
		t.Fatalf("list draw: %d/%d draws %d", rdI16(u.Raw[:], 0x1C5), rdI16(u.Raw[:], 0x1C7), draws)
	}
	var v entities.Unit
	putU16(v.Raw[:], 0x1C5, 1) // spawn roll
	h.initPlaced(&v, resources.UnitPlacement{Treasure: "fd_bread_meat", TreasureLevel: -1})
	if rdI16(v.Raw[:], 0x1C5) != 1 || draws != 1 {
		t.Fatal("an unknown name must keep the spawn roll and draw nothing")
	}
}

// TestBoxContentUniqueRule: an OpenWithInteract box re-rolls a handed-out
// unique content (0x48BA70); a box broken by an attack skips it without a
// draw (0x48A1F0 l.99-102).
func TestBoxContentUniqueRule(t *testing.T) {
	h := uniqueHost()
	draws := 0
	h.DropRand = func(n int) int { draws++; return 0 }
	h.noteUnique(2)
	m := &missionScript{unitsHost: h}
	broken := &structure.Structure{Proto: &structure.Proto{Class: structure.ClassBox}, Content: 2, ContentLevel: 7}
	if m.boxContent(broken) || draws != 0 || broken.Content != 2 {
		t.Fatalf("broken box: dropped a handed-out unique or drew (%d draws)", draws)
	}
	open := &structure.Structure{Proto: &structure.Proto{Class: structure.ClassBox, OpenWithInteract: true}, Content: 2, ContentLevel: 7}
	if !m.boxContent(open) || draws != 1 || open.Content != 3 || open.ContentLevel != 4 {
		t.Fatalf("interact box: content %d/%d draws %d, want the re-roll 3/4", open.Content, open.ContentLevel, draws)
	}
	plain := &structure.Structure{Proto: &structure.Proto{Class: structure.ClassBox}, Content: 2, ContentLevel: 7}
	if !(&missionScript{unitsHost: uniqueHost()}).boxContent(plain) {
		t.Fatal("a unique not yet handed out is dropped")
	}
}
