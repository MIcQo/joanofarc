package engine

import (
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// TestMission1PortraitSwitchInventory reproduces Playtest Batch 2 item 4:
// clicking a party hero's portrait on the HUD hero strip while the F1
// character card is open switches the card's shown unit (0x6F7780 -> 0x6FFD90
// over the 0x6FF950 strip list).
func TestMission1PortraitSwitchInventory(t *testing.T) {
	t.Parallel()
	eng, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	slots := ps.holdSlots()
	if len(slots) < 2 {
		t.Fatalf("expected >= 2 party heroes in Mission 1 strip, got %v", slots)
	}
	otherIdx := -1
	for k, rec := range slots {
		if int32(rec) != ps.recno {
			otherIdx = k
			break
		}
	}
	if otherIdx < 0 {
		t.Fatalf("no companion hero found in Mission 1 strip %v", slots)
	}
	otherRec := int32(slots[otherIdx])

	// Open the F1 character card; initially it shows the controlled hero (Joan).
	h.pages.Press(ui.PageCard)
	if h.cardRec(ps) != ps.recno {
		t.Fatalf("initial cardRec = %d, want %d", h.cardRec(ps), ps.recno)
	}

	// Click the companion's portrait centre on the hero strip (0x6FFD90).
	l := ui.Default
	portraitCenter := func(k int) (float64, float64) {
		i := 8 - len(slots) + k
		return float64(115 + 92*i - 800 + l.W), float64(l.H - 58)
	}
	fw, fh := eng.Window.FramebufferSize()
	canvasToWin := func(cx, cy float64) (float64, float64) {
		return cx * float64(fw) / float64(l.W), cy * float64(fh) / float64(l.H)
	}

	ox, oy := portraitCenter(otherIdx)
	wx, wy := canvasToWin(ox, oy)
	eng.Clock.RealTimeMS += 50
	clickIn := platform.InputSnapshot{MouseDown: map[platform.MouseButton]bool{}}
	clickIn.MouseX, clickIn.MouseY = wx, wy
	clickIn.MouseDown[platform.MouseLeft] = true
	h.cardInput(clickIn, ps)
	if h.cardRec(ps) != otherRec {
		t.Fatalf("after clicking companion portrait (%v,%v): cardRec = %d, want %d", ox, oy, h.cardRec(ps), otherRec)
	}
	otherUnit, _ := sc.ents.Units.Get(otherRec)
	if want := cString(otherUnit.Raw[0x3D:]); want != "" && h.cardModel(ps).Name != want {
		t.Fatalf("card name = %q, want %q", h.cardModel(ps).Name, want)
	}

	// Release, then click back on Joan's portrait.
	eng.Clock.RealTimeMS += 50
	clickIn.MouseDown[platform.MouseLeft] = false
	h.cardInput(clickIn, ps)

	joanIdx := 0
	for k, rec := range slots {
		if int32(rec) == ps.recno {
			joanIdx = k
			break
		}
	}
	jx, jy := portraitCenter(joanIdx)
	wx, wy = canvasToWin(jx, jy)
	eng.Clock.RealTimeMS += 50
	clickIn.MouseX, clickIn.MouseY = wx, wy
	clickIn.MouseDown[platform.MouseLeft] = true
	h.cardInput(clickIn, ps)
	if h.cardRec(ps) != ps.recno {
		t.Fatalf("after clicking Joan portrait: cardRec = %d, want %d", h.cardRec(ps), ps.recno)
	}
}

// TestMission1TroopInventoryPlaceItem reproduces Playtest Batch 2 item 5:
// heroes/commanders spawned in Mission 1 (ranking > 2, 0x4F8550 -> 0x495B40)
// must have all three containers allocated so items can be placed into the
// Troop Inventory grid (rectTroop, 6x4) via the inventory UI.
func TestMission1TroopInventoryPlaceItem(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	u := h.hero(ps)
	if u == nil || u.Equipment == nil {
		t.Fatal("hero missing equipment")
	}
	for ci := range u.Equipment.Containers {
		if u.Equipment.Containers[ci] == nil {
			t.Fatalf("hero Equipment.Containers[%d] is nil (0x495B40 not allocated)", ci)
		}
	}

	// Put a potion in Joan's bag, then pick it up and drop it into Troop Inventory.
	potID := sc.items.IDByCode("SMALLRED")
	if potID == 0 {
		t.Fatal("SMALLRED not in item catalogue")
	}
	d := h.invData(ps, u)
	if !d.HasTroop || !d.HasBelt {
		t.Fatalf("HasTroop=%v HasBelt=%v, want true/true", d.HasTroop, d.HasBelt)
	}
	if d.AddItem(potID, 1, 1, [3]uint32{}) == 0 {
		t.Fatal("AddItem SMALLRED failed")
	}
	h.applyInventory(ps, u, d)

	// Re-decode and drive ui.InvState: short-click cell (0,0) of Bag (558, 82),
	// then short-click cell (0,0) of Troop Inventory (558, 442).
	d = h.invData(ps, u)
	if len(d.Bag) == 0 {
		t.Fatal("bag empty after AddItem")
	}
	bagCol, bagRow := d.Bag[0].Col, d.Bag[0].Row
	bagX, bagY := 538+40*bagCol+20, 62+40*bagRow+20
	troopX, troopY := 538+20, 422+20

	var st ui.InvState
	st.HoverIdx = -1
	host := &cardHost{h: h, ps: ps, u: u, d: d}
	// Press on bag item.
	st.Frame(ui.InvInput{X: bagX, Y: bagY, NowMs: 100, LeftDown: true, LeftPress: true, Gate: true}, d, host)
	if st.Held.ID != potID {
		t.Fatalf("held ID after bag press = %d, want %d", st.Held.ID, potID)
	}
	// Release within 200 ms -> carried.
	st.Frame(ui.InvInput{X: bagX, Y: bagY, NowMs: 150, LeftRelease: true, Gate: true}, d, host)
	if st.Hold != ui.HoldCarried {
		t.Fatalf("hold state = %d, want HoldCarried", st.Hold)
	}
	// Press + release over Troop Inventory -> placed into Troop.
	st.Frame(ui.InvInput{X: troopX, Y: troopY, NowMs: 250, LeftDown: true, LeftPress: true, Gate: true}, d, host)
	st.Frame(ui.InvInput{X: troopX, Y: troopY, NowMs: 300, LeftRelease: true, Gate: true}, d, host)
	if st.Held.ID != 0 {
		t.Fatalf("item still held (%d) after dropping on troop inventory", st.Held.ID)
	}
	if len(d.Troop) != 1 || d.Troop[0].ID != potID {
		t.Fatalf("troop bag = %+v, want 1 entry of %d", d.Troop, potID)
	}
	h.applyInventory(ps, u, d)
	if got := u.Equipment.Containers[2].Items.LiveCount(); got != 1 {
		t.Fatalf("Equipment.Containers[2].LiveCount() = %d, want 1", got)
	}
	d2 := h.invData(ps, u)
	if len(d2.Troop) != 1 || d2.Troop[0].ID != potID {
		t.Fatalf("re-decoded troop bag = %+v, want 1 entry of %d", d2.Troop, potID)
	}
}

// TestMission1EquipWeaponUpdates3DMesh reproduces Playtest Batch 2 item 6:
// equipping, swapping, or unequipping a weapon in inventory immediately
// updates the 3-D weapon model attached to the character's hand (0x50C4F0 /
// 0x50C430 -> 0x50A480).
func TestMission1EquipWeaponUpdates3DMesh(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	if ps.hero == nil {
		t.Skip("no hero actor preview")
	}
	sc := ps.mp.script
	u := h.hero(ps)
	initMesh := ps.hero.weapon
	if initMesh == nil {
		t.Fatal("hero has no initial 3-D weapon mesh")
	}

	newSwordID := sc.items.IDByCode("JOAN_SWORD_LV2")
	if newSwordID == 0 {
		t.Fatal("JOAN_SWORD_LV2 not in item catalogue")
	}

	// Swap JOAN_SWORD_LV2 into InvSlotA and apply inventory.
	d := h.invData(ps, u)
	d.Slots[ui.InvSlotA] = &ui.InvEntry{ID: newSwordID, Count: 1, Level: 1}
	d.Dirty, d.WeaponsChanged = true, true
	h.applyInventory(ps, u, d)
	if ps.hero.weapon == nil {
		t.Fatal("hero weapon mesh is nil after equipping JOAN_SWORD_LV2")
	}
	if ps.hero.weapon == initMesh {
		t.Fatal("hero 3-D weapon mesh did not change after swapping sword in inventory")
	}
	flambergeMesh := ps.hero.weapon

	// Unequip InvSlotA -> 3-D weapon mesh must clear.
	d = h.invData(ps, u)
	d.Slots[ui.InvSlotA] = nil
	d.Dirty, d.WeaponsChanged = true, true
	h.applyInventory(ps, u, d)
	if ps.hero.weapon != nil {
		t.Fatal("hero 3-D weapon mesh was not cleared after unequipping weapon")
	}

	// Re-equip JOAN_SWORD_LV2 + a shield in InvSlotB -> both 3-D meshes present
	// and preserved across a hero switch round-trip (swapControlled / takeBody).
	d = h.invData(ps, u)
	d.Slots[ui.InvSlotA] = &ui.InvEntry{ID: newSwordID, Count: 1, Level: 1}
	var shieldID int
	for _, it := range sc.items.Items {
		if ui.ItemTypeID(it.ItemType) == ui.ItemTypeID("SHIELD") {
			if _, _, ok := attachedModel(it); ok {
				shieldID = sc.items.IDByCode(it.Code)
				break
			}
		}
	}
	if shieldID > 0 {
		d.Slots[ui.InvSlotB] = &ui.InvEntry{ID: shieldID, Count: 1, Level: 1}
	}
	d.Dirty, d.WeaponsChanged = true, true
	h.applyInventory(ps, u, d)
	if ps.hero.weapon != flambergeMesh {
		t.Fatal("hero 3-D weapon mesh not restored on re-equip")
	}
	if shieldID > 0 && ps.hero.weaponB == nil {
		t.Fatal("hero slot B shield 3-D mesh not attached on equip")
	}
	wantShield := ps.hero.weaponB

	// Companion (missionActor): swapping weapon updates actor.weapons immediately,
	// and switching to companion and back preserves Joan's slot B mesh.
	for _, rec := range ps.holdSlots() {
		if int32(rec) == ps.recno {
			continue
		}
		a := ps.mp.actorByRecno(int32(rec))
		cu, ok := sc.ents.Units.Get(int32(rec))
		if a == nil || !ok || cu.Equipment == nil {
			continue
		}
		cd := h.invData(ps, cu)
		cd.Slots[ui.InvSlotA] = nil
		cd.Dirty, cd.WeaponsChanged = true, true
		encodeInventory(cu.Equipment, cd)
		ps.refreshEquipment(rec)
		for _, w := range a.weapons {
			if !w.slotB {
				t.Fatal("companion slot A 3-D weapon mesh not cleared on unequip")
			}
		}
		joanRec := int(ps.recno)
		ps.switchTo(rec)
		if joanAI := ps.mp.actorByRecno(int32(joanRec)); joanAI != nil && wantShield != nil {
			hasB := false
			for _, w := range joanAI.weapons {
				if w.slotB && w.mesh == wantShield {
					hasB = true
				}
			}
			if !hasB {
				t.Fatal("Joan's slot B shield 3-D mesh was dropped when switching away")
			}
		}
		ps.switchTo(joanRec)
		if wantShield != nil && ps.hero.weaponB != wantShield {
			t.Fatal("Joan's slot B shield 3-D mesh was dropped when switching back")
		}
		break
	}
}

// TestMission1SwordPickupRotating3DOverlay reproduces Playtest Batch 2 item 7:
// picking up a new ShowArmoryInterface sword on the ground in Mission 1 opens
// the armory overlay with a rotating 3-D weapon SubView rendered over the
// armory 2-D underlay (0x49DA30 -> 0x6BBC90 -> 0x6BA4B0 -> 0x6BA8B0 / 0x6BBC50).
func TestMission1SwordPickupRotating3DOverlay(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	swordID := sc.items.IDByCode("JOAN_SWORD_LV2")
	if swordID == 0 {
		t.Fatal("JOAN_SWORD_LV2 not in item catalogue")
	}

	// Spawn JOAN_SWORD_LV2 on the floor at Joan's world position and pick it up.
	o := ps.mp.stage.Origin
	worldPos := [3]float32{o[0] + ps.pos[0], o[1] + ps.pos[1], ps.pos[2]}
	if rec := sc.spawnFloorItem(swordID, 1, 1, worldPos, 0, 0); rec == 0 {
		t.Fatal("spawnFloorItem failed")
	}
	ps.pickupScan()
	h.input(keys(), sc, ps)

	e := &h.sc.econ
	if e.ar == nil {
		t.Fatal("armory overlay did not open on Mission 1 sword pickup")
	}
	if e.arView == nil {
		t.Fatal("armory 3-D weapon preview is nil on Mission 1 sword pickup")
	}
	if e.arView.anim == nil {
		t.Fatal("armory 3-D sword has no 'default' rotation animation clip")
	}

	// Verify the 3-D sword actually rotates over time.
	pose0 := append([]animation.Affine(nil), e.arView.anim.Pose()...)
	h.econAdvance(500)
	pose1 := e.arView.anim.Pose()
	rotated := false
	for i := range pose0 {
		if i < len(pose1) && pose0[i] != pose1[i] {
			rotated = true
			break
		}
	}
	if !rotated {
		t.Fatal("armory 3-D sword pose did not rotate after 500 ms")
	}

	// Settle slide-in, draw frame, and verify SubView + underlay ordering.
	econSettle(h, ps)
	h.draw(ps, sc, 16)
	sv := h.subViews()
	if sv == nil || len(*sv) != 1 {
		t.Fatalf("expected 1 armory SubView, got %v", sv)
	}
	v := (*sv)[0]
	if v.X1 != 512 || v.Y1 != 192 || v.X2 != 991 || v.Y2 != 671 {
		t.Fatalf("unexpected armory viewport: %+v", v)
	}
	if len(v.Planes) == 0 || v.Planes[0].Diffuse[3] <= 0 {
		t.Fatalf("armory SubView has no visible planes: %d", len(v.Planes))
	}
	if !h.e.preview.stage.Scene.UI2D.HasUnderlay() {
		t.Fatal("UI2D underlay not marked before armory SubView")
	}
}
