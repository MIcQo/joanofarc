package engine

import (
	"strings"
	"testing"
	"time"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/ui"
)

// firstItem finds an item id by a predicate on the catalogue.
func firstItem(sc *missionScript, f func(class, typ int, code string) bool) int {
	for i := range sc.unitsHost.items.Items {
		d := &sc.unitsHost.items.Items[i]
		if d.Pickable && f(ui.ItemClassID(d.ItemClass), ui.ItemTypeID(d.ItemType), d.Code) {
			return i + 1
		}
	}
	return 0
}

// Live path: gold and an inventory item spawned at the hero's feet are picked
// up on the next tick; food is refused while the script flag is clear; a
// dead unit's treasure and an opened box's content land on the floor.
func TestGroundPickupLive(t *testing.T) {
	eng, win := uiEngine(t)
	ps := eng.preview.play
	sc := ps.mp.script
	frames(eng, win, 1, 33*time.Millisecond)
	o := ps.mp.stage.Origin
	feet := [3]float32{o[0] + ps.pos[0], o[1] + ps.pos[1], ps.pos[2]}

	gold := firstItem(sc, func(c, _ int, _ string) bool { return c == itemClassGold })
	if gold == 0 {
		t.Skip("no gold item")
	}
	ws := sc.State()
	g0 := ws.Gold
	rec := sc.spawnFloorItem(gold, 1, 3, feet, 0, 0)
	frames(eng, win, 1, 33*time.Millisecond)
	if _, ok := sc.ents.Items.Get(int32(rec)); ok || ws.Gold != g0+3*atoi(sc.itemDef(gold).Raw["price"]) {
		t.Fatalf("gold not picked: gold %d -> %d", g0, ws.Gold)
	}

	// Out of reach: stays.
	far := feet
	far[0] += 500
	rec = sc.spawnFloorItem(gold, 1, 1, far, 0, 0)
	frames(eng, win, 1, 33*time.Millisecond)
	if _, ok := sc.ents.Items.Get(int32(rec)); !ok {
		t.Fatal("far item picked")
	}

	if food := firstItem(sc, func(c, _ int, code string) bool {
		return c == itemClassMiss && strings.HasPrefix(strings.ToLower(code), "s7_food")
	}); food != 0 {
		ws.FoodCanBePicked = false
		rec = sc.spawnFloorItem(food, 1, 1, feet, 0, 0)
		frames(eng, win, 1, 33*time.Millisecond)
		if _, ok := sc.ents.Items.Get(int32(rec)); !ok {
			t.Fatal("food picked without the script flag")
		}
		ws.FoodCanBePicked = true
		fp := ws.FoodPicked
		frames(eng, win, 1, 33*time.Millisecond)
		if _, ok := sc.ents.Items.Get(int32(rec)); ok || ws.FoodPicked != fp+1 {
			t.Fatal("food not picked with the flag")
		}
	}

	// Death treasure and box content go to the floor.
	cb := ps.cb
	var victim *cunit
	for _, r := range cb.order {
		if cu := cb.units[r]; cu != nil && !cu.hero {
			victim = cu
			break
		}
	}
	cb.dropTreasure(victim, gold, 1, [3]float32{ps.pos[0] + 900, ps.pos[1], ps.pos[2]})
	if cb.TreasureDrops != 1 {
		t.Fatal("treasure not spawned")
	}
	if cb.structs != nil {
		box := &structure.Structure{Content: gold, ContentLevel: 1, Pos: far}
		cb.structs.Drop(box)
		if cb.BoxContents != 1 {
			t.Fatal("box content not spawned")
		}
	}
}
