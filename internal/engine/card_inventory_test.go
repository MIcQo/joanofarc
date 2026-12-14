package engine

import (
	"encoding/binary"
	"testing"
	"time"

	"joanofarc/internal/entities"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
)

func cardTestItems() *resources.ItemCatalogue {
	return &resources.ItemCatalogue{Items: []resources.ItemDef{
		{Code: "SWORD", ItemClass: "WEAPON", ItemType: "Normal Right Hand Weapon", Width: 1, Height: 4, MaxQuantity: 1},
		{Code: "RED", ItemClass: "POTION", ItemType: "Red Potion", Width: 1, Height: 1, MaxQuantity: 5},
		{Code: "RING", ItemClass: "ENHANCER", ItemType: "Ring", Width: 1, Height: 1, MaxQuantity: 1},
	}}
}

func TestCardInventoryDecodeEncode(t *testing.T) {
	eq := entities.NewHeroEquipment()
	var sword [entities.EquippedItemRecSize]byte
	binary.LittleEndian.PutUint16(sword[0:], 1)
	binary.LittleEndian.PutUint16(sword[2:], 1)
	binary.LittleEndian.PutUint16(sword[4:], 3)
	binary.LittleEndian.PutUint32(sword[6:], 0xDEADBEEF)
	eq.Equipped[eqSlot0] = &sword
	var pot [entities.ContainerItemRecSize]byte
	binary.LittleEndian.PutUint16(pot[0:], 2)
	binary.LittleEndian.PutUint16(pot[2:], 300) // i16 count, not a byte
	pot[eqOffCol], pot[eqOffRow] = 4, 6
	recno := eq.Containers[1].Items.Add(pot)

	d := decodeInventory(eq, cardTestItems(), "JOAN_OF_ARC")
	if d.Slots[ui.InvSlotA] == nil || d.Slots[ui.InvSlotA].Level != 3 || d.Slots[ui.InvSlotA].Extra[0] != 0xDEADBEEF {
		t.Fatalf("slot A: %+v", d.Slots[ui.InvSlotA])
	}
	if len(d.Bag) != 1 || d.Bag[0].Count != 300 || d.Bag[0].Col != 4 || d.Bag[0].Row != 6 || d.Bag[0].Index != int(recno) {
		t.Fatalf("bag: %+v", d.Bag)
	}

	// Move the sword from slot A into the bag and the potion to the belt.
	s := d.Slots[ui.InvSlotA]
	d.Slots[ui.InvSlotA] = nil
	d.Bag[0].Count = 2
	d.Bag = append(d.Bag, ui.InvEntry{ID: s.ID, Count: 1, Level: s.Level, Extra: s.Extra, W: 1, H: 4, Col: 0, Row: 0})
	d.Belt = append(d.Belt, ui.InvEntry{ID: 3, Count: 1, Level: 1, W: 1, H: 1, Col: 2})
	encodeInventory(eq, d)
	if eq.Equipped[eqSlot0] != nil || binary.LittleEndian.Uint32(eq.Raw[entities.EquippedSlotPtrOffsets[eqSlot0]:]) != 0 {
		t.Fatal("cleared slot keeps its record or pointer flag")
	}
	back := decodeInventory(eq, cardTestItems(), "")
	if len(back.Bag) != 2 || back.Bag[0].Count != 2 || back.Bag[1].ID != 1 || back.Bag[1].Extra[0] != 0xDEADBEEF || back.Bag[1].H != 4 {
		t.Fatalf("bag after: %+v", back.Bag)
	}
	if len(back.Belt) != 1 || back.Belt[0].Col != 2 {
		t.Fatalf("belt after: %+v", back.Belt)
	}
	d = back
	d.RemovedFromBag = []int{d.Bag[0].Index}
	d.Bag = d.Bag[1:]
	encodeInventory(eq, d)
	if eq.Containers[1].Items.LiveCount() != 1 {
		t.Fatalf("removed entry still live: %d", eq.Containers[1].Items.LiveCount())
	}
}

func TestCardComboKinds(t *testing.T) {
	if upKind("NEW_COMBO") != 9 || upKind("horse_attack_b") != 0x10 || upKind("STRENGTH") != 1 || upKind("x") != 0 {
		t.Fatal("UPITEM kinds (0x531BA0)")
	}
}

// The windowed card path end to end: F1, a short click picks a crossbow out
// of the bag (click-carry), F1 is ignored while it is on the cursor, a second
// click on the bow rect equips it into the live equipment object.
func TestCardInventoryLiveInput(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	u := h.hero(ps)
	items := h.cardItems(ps)
	if u == nil || items == nil {
		t.Fatal("hero or items missing")
	}
	xbow := items.IDByCode("CROSSBOW")
	if xbow == 0 {
		t.Fatal("CROSSBOW not in item.res")
	}
	u.Equipment = entities.NewHeroEquipment()
	var rec [entities.ContainerItemRecSize]byte
	binary.LittleEndian.PutUint16(rec[0:], uint16(xbow))
	binary.LittleEndian.PutUint16(rec[2:], 1)
	binary.LittleEndian.PutUint16(rec[4:], 1)
	u.Equipment.Containers[1].Items.Add(rec)

	pressKey(eng, win, platform.KeyF1)
	if h.pages.Current != ui.PageCard {
		t.Fatalf("F1 page %v", h.pages.Current)
	}
	mouse := func(x, y float64, down bool) {
		win.EnqueueInput(platform.InputSnapshot{Focused: true, MouseX: x, MouseY: y,
			MouseDown: map[platform.MouseButton]bool{platform.MouseLeft: down}})
		eng.StepFrame(33 * time.Millisecond)
	}
	mouse(545, 70, false)
	mouse(545, 70, true)
	mouse(545, 70, false) // 33 ms press: a short click carries the item
	if h.card.inv.Held.ID != xbow || h.card.inv.Hold != ui.HoldCarried {
		t.Fatalf("carry: held %+v hold %d", h.card.inv.Held, h.card.inv.Hold)
	}
	if u.Equipment.Containers[1].Items.LiveCount() != 0 {
		t.Fatal("the picked item must leave the bag")
	}
	pressKey(eng, win, platform.KeyF1)
	if h.pages.Current != ui.PageCard {
		t.Fatal("F1 must not close the card while an item is held")
	}
	mouse(380, 350, false)
	mouse(380, 350, true)
	mouse(380, 350, false)
	if u.Equipment.Equipped[eqBow] == nil || int(binary.LittleEndian.Uint16(u.Equipment.Equipped[eqBow][0:])) != xbow {
		t.Fatalf("crossbow not equipped; held %+v hold %d", h.card.inv.Held, h.card.inv.Hold)
	}
	if h.card.inv.Holding() {
		t.Fatal("hold state must return to 0")
	}
	pressKey(eng, win, platform.KeyF1)
	if h.pages.Current == ui.PageCard {
		t.Fatal("F1 closes the card again once nothing is held")
	}
}

// A short tap (press and release between two polls, seen only through the
// MousePressed latch) is a click on the card too: it is the press on its own
// frame and the release on the next, so it carries and then equips the item
// like the two-frame click of TestCardInventoryLiveInput.
func TestCardInventoryTap(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	u := h.hero(ps)
	items := h.cardItems(ps)
	if u == nil || items == nil {
		t.Fatal("hero or items missing")
	}
	xbow := items.IDByCode("CROSSBOW")
	u.Equipment = entities.NewHeroEquipment()
	var rec [entities.ContainerItemRecSize]byte
	binary.LittleEndian.PutUint16(rec[0:], uint16(xbow))
	binary.LittleEndian.PutUint16(rec[2:], 1)
	binary.LittleEndian.PutUint16(rec[4:], 1)
	u.Equipment.Containers[1].Items.Add(rec)
	pressKey(eng, win, platform.KeyF1)
	if h.pages.Current != ui.PageCard {
		t.Fatalf("F1 page %v", h.pages.Current)
	}
	tap := func(x, y float64) {
		win.EnqueueInput(platform.InputSnapshot{Focused: true, MouseX: x, MouseY: y})
		eng.StepFrame(33 * time.Millisecond)
		win.EnqueueInput(platform.InputSnapshot{Focused: true, MouseX: x, MouseY: y,
			MousePressed: map[platform.MouseButton]bool{platform.MouseLeft: true}})
		eng.StepFrame(33 * time.Millisecond)
		win.EnqueueInput(platform.InputSnapshot{Focused: true, MouseX: x, MouseY: y})
		eng.StepFrame(33 * time.Millisecond)
	}
	tap(545, 70)
	if h.card.inv.Held.ID != xbow || h.card.inv.Hold != ui.HoldCarried {
		t.Fatalf("tap carry: held %+v hold %d", h.card.inv.Held, h.card.inv.Hold)
	}
	tap(380, 350)
	if u.Equipment.Equipped[eqBow] == nil || int(binary.LittleEndian.Uint16(u.Equipment.Equipped[eqBow][0:])) != xbow {
		t.Fatalf("tap: crossbow not equipped; held %+v hold %d", h.card.inv.Held, h.card.inv.Hold)
	}
	if h.card.inv.Holding() {
		t.Fatal("hold state must return to 0")
	}
}

// The known-list scroll bar drag latches on a press inside the band and keeps
// following the mouse outside it until the release (0x62C930).
func TestCardKnownScrollDragLatch(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	if h.hero(ps) == nil {
		t.Fatal("hero missing")
	}
	pressKey(eng, win, platform.KeyF1)
	h.card.right = ui.RightCombo
	mouse := func(x, y float64, down bool) {
		win.EnqueueInput(platform.InputSnapshot{Focused: true, MouseX: x, MouseY: y,
			MouseDown: map[platform.MouseButton]bool{platform.MouseLeft: down}})
		eng.StepFrame(33 * time.Millisecond)
	}
	mouse(300, 300, true) // press outside the band: no latch
	mouse(300, 300, false)
	if h.card.knownDrag {
		t.Fatal("press outside the band must not latch")
	}
	mouse(758, 200, false)
	mouse(758, 200, true)
	if !h.card.knownDrag {
		t.Fatal("press inside the band must latch")
	}
	mouse(400, 340, true) // far outside in x: still dragging
	if !h.card.knownDrag {
		t.Fatal("drag must survive leaving the band")
	}
	mouse(400, 340, false)
	if h.card.knownDrag {
		t.Fatal("release must clear the drag")
	}
}
