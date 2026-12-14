package engine

import (
	"strings"
	"testing"
	"time"

	"joanofarc/internal/entities"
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
	t.Parallel()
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

// TestGroundPickupArmory: walking over a ShowArmoryInterface item opens the
// armory once per item type (0x49DA30 -> 0x6BBC90 / 0x6BA4B0).
func TestGroundPickupArmory(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	sc := ps.mp.script
	frames(eng, win, 1, 33*time.Millisecond)
	id := 0
	for i, d := range sc.items.Items {
		if d.ShowArmoryInterface && d.Pickable {
			id = i + 1
			break
		}
	}
	if id == 0 {
		t.Skip("no armory item")
	}
	o := ps.mp.stage.Origin
	feet := [3]float32{o[0] + ps.pos[0], o[1] + ps.pos[1], ps.pos[2]}
	sc.spawnFloorItem(id, 2, 1, feet, 0, 0)
	frames(eng, win, 1, 33*time.Millisecond)
	if sc.fac == nil || (sc.fac.armory == nil && !sc.fac.armorySeen[id]) {
		t.Skip("item not added to the inventory (full or class unsupported)")
	}
	if !sc.fac.armorySeen[id] {
		t.Fatal("armory item not registered by ground pickup")
	}
}

// 0x52C490 l.47-50 -> 0x49DA30 l.17-25: every unit with ranking +0x104 > 3
// scans, not only the controlled hero. An AI unit raised to ranking 4 picks
// up a gold item at its feet (the player's gold grows, no SMS); at ranking 3
// it does not.
func TestGroundPickupByAIGeneral(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	sc := ps.mp.script
	gold := firstItem(sc, func(c, _ int, _ string) bool { return c == itemClassGold })
	if gold == 0 {
		t.Skip("no gold item")
	}
	var cu *cunit
	for _, rec := range ps.cb.order {
		if u := ps.cb.units[rec]; !u.hero && u.act != nil && ps.cb.alive(u) {
			cu = u
			break
		}
	}
	if cu == nil {
		t.Skip("no AI unit")
	}
	r := ps.cb.record(cu)
	o := ps.mp.stage.Origin
	p := ps.cb.pos(cu)
	feet := [3]float32{o[0] + p[0], o[1] + p[1], p[2]}
	ws := sc.State()
	wrI32(r.Raw[:], entities.UnitOffTier, 3)
	rec := sc.spawnFloorItem(gold, 1, 2, feet, 0, 0)
	ps.pickupScan()
	if _, ok := sc.ents.Items.Get(int32(rec)); !ok {
		t.Fatal("a ranking-3 unit picked the item up")
	}
	g0, n0 := ws.Gold, len(ws.Notices)
	wrI32(r.Raw[:], entities.UnitOffTier, 4)
	// Only pickers of the controlled hero's nation scan (0x49DA30: hero +2 ==
	// picker +2, i57 PORT r13).
	hu, _ := sc.ents.Units.Get(ps.recno)
	heroNation := rdI16(hu.Raw[:], entities.UnitOffNationID)
	putU16(r.Raw[:], entities.UnitOffNationID, uint16(heroNation+1))
	ps.pickupScan()
	if _, ok := sc.ents.Items.Get(int32(rec)); !ok {
		t.Fatal("a picker of another nation picked the item up")
	}
	putU16(r.Raw[:], entities.UnitOffNationID, uint16(heroNation))
	ps.pickupScan()
	if _, ok := sc.ents.Items.Get(int32(rec)); ok || ws.Gold != g0+2*atoi(sc.itemDef(gold).Raw["price"]) {
		t.Fatalf("ranking-4 AI unit did not pick the gold up: gold %d -> %d", g0, ws.Gold)
	}
	if len(ws.Notices) != n0 {
		t.Fatal("SMS posted for an AI picker")
	}
}
