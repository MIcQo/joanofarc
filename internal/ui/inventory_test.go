package ui

import (
	"strings"
	"testing"

	"joanofarc/internal/resources"
)

// testCatalogue: 1 sword (right hand 1x4), 2 shield-hand dagger (left hand
// 1x4), 3 arrows (ammo, max 99), 4 bow, 5 red potion (max 5), 6 ring
// (enhancer), 7 crossbow, 8 Joan-only sword.
func testCatalogue() *resources.ItemCatalogue {
	return &resources.ItemCatalogue{Items: []resources.ItemDef{
		{Code: "SWORD", ItemClass: "WEAPON", ItemType: "Normal Right Hand Weapon", Width: 1, Height: 4, MaxQuantity: 1, CanDrop: true},
		{Code: "DAGGER", ItemClass: "WEAPON", ItemType: "Normal Left Hand Weapon", Width: 1, Height: 4, MaxQuantity: 1},
		{Code: "ARROW", ItemClass: "WEAPON", ItemType: "Normal Arrow", Width: 1, Height: 4, MaxQuantity: 99},
		{Code: "BOW", ItemClass: "WEAPON", ItemType: "Normal Range Weapon", Width: 2, Height: 4, MaxQuantity: 1},
		{Code: "RED", ItemClass: "POTION", ItemType: "Red Potion", Width: 1, Height: 1, MaxQuantity: 5, Damage: 50},
		{Code: "RING", ItemClass: "ENHANCER", ItemType: "Ring", Width: 1, Height: 1, MaxQuantity: 1, MinLevel: 2},
		{Code: "XBOW", ItemClass: "WEAPON", ItemType: "Normal Crossbow Weapon", Width: 2, Height: 4, MaxQuantity: 1},
		{Code: "JSWORD", ItemClass: "WEAPON", ItemType: "Normal Right Hand Weapon", Width: 1, Height: 4, MaxQuantity: 1, UsableUnit: "JOAN_OF_ARC"},
	}}
}

func testData() *InvData {
	return &InvData{Items: testCatalogue(), UnitType: "JOAN_OF_ARC", HasBelt: true, HasTroop: true}
}

type fakeHost struct {
	sounds []string
	drunk  int
}

func (f *fakeHost) Sound(c string) { f.sounds = append(f.sounds, c) }
func (f *fakeHost) Drink(it ItemInfo, ignoreFull bool) bool {
	f.drunk++
	return true
}
func (f *fakeHost) WearArmour(ItemInfo)                    {}
func (f *fakeHost) ViewLetter(ItemInfo)                    {}
func (f *fakeHost) Socketed(ItemInfo)                      {}
func (f *fakeHost) GiveTo(int, int, InvEntry) (bool, bool) { return false, false }
func (f *fakeHost) DropGround(InvEntry) bool               { return false }

// driver feeds InvState frames of a fixed length.
type driver struct {
	s       *InvState
	d       *InvData
	h       *fakeHost
	now     int64
	frameMs int64
	down    bool
	x, y    int
}

func newDriver(frameMs int64) *driver {
	return &driver{s: &InvState{HoverIdx: -1}, d: testData(), h: &fakeHost{}, frameMs: frameMs}
}

func (r *driver) frame(in InvInput) {
	in.X, in.Y, in.NowMs, in.Gate = r.x, r.y, r.now, true
	in.LeftDown = r.down
	r.s.Frame(in, r.d, r.h)
}

func (r *driver) press()   { r.down = true; r.frame(InvInput{LeftPress: true}) }
func (r *driver) release() { r.down = false; r.frame(InvInput{LeftRelease: true}) }
func (r *driver) rclick()  { r.frame(InvInput{RightPress: true}) }

// wait advances to now+ms in fixed frames (the last frame may be shorter).
func (r *driver) wait(ms int64) {
	end := r.now + ms
	for r.now < end {
		r.now = min(r.now+r.frameMs, end)
		r.frame(InvInput{})
	}
}

func (r *driver) at(x, y int) { r.x, r.y = x, y; r.frame(InvInput{}) }

func TestInvHoldMachineFrameLength(t *testing.T) {
	for _, tc := range []struct {
		name   string
		holdMs int64
		want   uint8
	}{{"click", 150, HoldCarried}, {"undecided", 499, HoldPressed}, {"drag", 500, HoldDrag}} {
		var got [2]uint8
		var held [2]int
		for k, fm := range []int64{2, 33} {
			r := newDriver(fm)
			r.d.Bag = []InvEntry{{ID: 5, Count: 3, Col: 0, Row: 0, Index: 1}}
			r.at(545, 70)
			r.press()
			r.wait(tc.holdMs)
			if tc.want != HoldDrag {
				r.release() // a drag released over the bag would drop the item again
			}
			got[k], held[k] = r.s.Hold, r.s.Held.ID
		}
		if got[0] != got[1] || got[0] != tc.want || held[0] != 5 || held[1] != 5 {
			t.Errorf("%s: 2 ms -> %d, 33 ms -> %d, want %d (held %v)", tc.name, got[0], got[1], tc.want, held)
		}
	}
}

func TestInvDragReturnsToOrigin(t *testing.T) {
	r := newDriver(16)
	r.d.Bag = []InvEntry{{ID: 5, Count: 3, Col: 2, Row: 1, Index: 7}}
	r.at(538+2*40+5, 62+40+5)
	r.press()
	r.wait(600)
	if r.s.Hold != HoldDrag || len(r.d.Bag) != 0 || r.s.Origin != InvZoneBag {
		t.Fatalf("drag pick-up: hold %d bag %v origin %d", r.s.Hold, r.d.Bag, r.s.Origin)
	}
	r.at(200, 300) // on the card, no rect: drag fallback returns the item
	r.release()
	if r.s.Held.ID != 0 || len(r.d.Bag) != 1 || r.d.Bag[0].Col != 2 || r.d.Bag[0].Row != 1 || r.d.Bag[0].Count != 3 {
		t.Fatalf("returned: held %+v bag %+v", r.s.Held, r.d.Bag)
	}
	if len(r.d.RemovedFromBag) != 1 || r.d.RemovedFromBag[0] != 7 {
		t.Fatalf("removed index %v", r.d.RemovedFromBag)
	}
}

func TestInvClickCarryEquipAndSwap(t *testing.T) {
	r := newDriver(16)
	r.d.Bag = []InvEntry{{ID: 1, Count: 1, Level: 3, Col: 0, Row: 0}, {ID: 8, Count: 1, Col: 1, Row: 0}}
	r.at(545, 70)
	r.press()
	r.wait(50)
	r.release() // short click: carried
	if r.s.Hold != HoldCarried || r.s.Held.ID != 1 {
		t.Fatalf("carry: %d %+v", r.s.Hold, r.s.Held)
	}
	r.at(400, 100) // weapon area
	r.press()
	r.wait(50)
	r.release()
	if r.d.Slots[InvSlotA] == nil || r.d.Slots[InvSlotA].ID != 1 || r.d.Slots[InvSlotA].Level != 3 || r.s.Held.ID != 0 || r.s.Hold != HoldNone {
		t.Fatalf("equip: slot %+v held %+v hold %d", r.d.Slots[InvSlotA], r.s.Held, r.s.Hold)
	}
	if !r.d.WeaponsChanged || len(r.h.sounds) != 2 || r.h.sounds[1] != "IE_SWORD" {
		t.Fatalf("flags/sounds: %v %v", r.d.WeaponsChanged, r.h.sounds)
	}
	// Carry the Joan sword onto slot A: swap, the old sword stays on the cursor (state 4).
	r.at(545+40, 70)
	r.press()
	r.wait(50)
	r.release()
	r.at(400, 100)
	r.press()
	r.wait(50)
	r.release()
	if r.d.Slots[InvSlotA].ID != 8 || r.s.Held.ID != 1 || r.s.Hold != HoldPlace {
		t.Fatalf("swap: slot %+v held %+v hold %d", r.d.Slots[InvSlotA], r.s.Held, r.s.Hold)
	}
	// Close is locked while holding; a right click returns it to its origin (the bag).
	if !r.s.Holding() {
		t.Fatal("holding must lock the card")
	}
	r.at(600, 300)
	r.rclick()
	if r.s.Held.ID != 0 || len(r.d.Bag) != 1 || r.d.Bag[0].ID != 1 {
		t.Fatalf("right-click return: held %+v bag %+v", r.s.Held, r.d.Bag)
	}
}

func TestInvUsableAndLeftHand(t *testing.T) {
	d := testData()
	d.UnitType = "LA_HIRE"
	s := &InvState{Held: InvEntry{ID: 8, Count: 1}, Hold: HoldPlace}
	s.dropWeapon(d, nil, mustInfo(t, d, 8))
	if d.Slots[InvSlotA] != nil || s.Held.ID != 8 {
		t.Fatal("UsableUnit must refuse the Joan-only sword")
	}
	// A left-hand weapon goes to slot B; with slot A filled nothing happens.
	d.Slots[InvSlotA] = &InvEntry{ID: 1, Count: 1}
	s = &InvState{Held: InvEntry{ID: 2, Count: 1}, Hold: HoldPlace}
	s.dropWeapon(d, nil, mustInfo(t, d, 2))
	if d.Slots[InvSlotB] != nil || s.Held.ID != 2 {
		t.Fatal("the other slot filled: nothing")
	}
	d.Slots[InvSlotA] = nil
	s.dropWeapon(d, nil, mustInfo(t, d, 2))
	if d.Slots[InvSlotB] == nil || s.Held.ID != 0 {
		t.Fatal("type 8 equips into slot B")
	}
}

func mustInfo(t *testing.T, d *InvData, id int) ItemInfo {
	t.Helper()
	it, ok := d.Info(id)
	if !ok {
		t.Fatalf("item %d", id)
	}
	return it
}

func TestInvAmmoMergeAndBowPairing(t *testing.T) {
	d := testData()
	d.Slots[InvSlotAmmo] = &InvEntry{ID: 3, Count: 90}
	s := &InvState{Held: InvEntry{ID: 3, Count: 20}, Hold: HoldPlace}
	s.dropAmmo(d, nil, mustInfo(t, d, 3))
	if d.Slots[InvSlotAmmo].Count != 99 || s.Held.Count != 11 || s.Hold != HoldPlace {
		t.Fatalf("merge: slot %d held %d", d.Slots[InvSlotAmmo].Count, s.Held.Count)
	}
	// Arrows equipped: a crossbow does not fit the bow slot.
	s = &InvState{Held: InvEntry{ID: 7, Count: 1}, Hold: HoldPlace}
	s.dropBow(d, nil, mustInfo(t, d, 7))
	if d.Slots[InvSlotBow] != nil {
		t.Fatal("crossbow with arrows equipped must be refused")
	}
	s = &InvState{Held: InvEntry{ID: 4, Count: 1}, Hold: HoldPlace}
	s.dropBow(d, nil, mustInfo(t, d, 4))
	if d.Slots[InvSlotBow] == nil || s.Held.ID != 0 {
		t.Fatal("bow equips")
	}
}

func TestInvBagMergeSwapAndCells(t *testing.T) {
	d := testData()
	d.Bag = []InvEntry{{ID: 5, Count: 4, Col: 0, Row: 0}, {ID: 1, Count: 1, Col: 3, Row: 0}}
	s := &InvState{Held: InvEntry{ID: 5, Count: 3}, Hold: HoldPlace}
	s.dropBag(InvInput{X: 545, Y: 70}, d, nil, mustInfo(t, d, 5), InvZoneBag)
	if d.Bag[0].Count != 5 || s.Held.Count != 2 || s.Hold != HoldPlace {
		t.Fatalf("merge to MaxQuantity: %+v held %+v", d.Bag[0], s.Held)
	}
	// Different item over one entry: swap.
	s = &InvState{Held: InvEntry{ID: 2, Count: 1}, Hold: HoldPlace}
	s.dropBag(InvInput{X: 538 + 3*40 + 5, Y: 62 + 60}, d, nil, mustInfo(t, d, 2), InvZoneBag)
	if s.Held.ID != 1 || d.EntryAt(InvZoneBag, 3, 1) < 0 || d.Bag[d.EntryAt(InvZoneBag, 3, 1)].ID != 2 {
		t.Fatalf("swap: held %+v bag %+v", s.Held, d.Bag)
	}
	// 0x6DE200 clamps: a 1x4 item at the bottom row lands on row 4 of 8.
	if c, r := TargetCell(InvZoneBag, 1, 4, 770, 380); c != 5 || r != 4 {
		t.Fatalf("target cell %d,%d", c, r)
	}
	if c, r := TargetCell(InvZoneBag, 2, 4, 540, 64); c != 0 || r != 0 {
		t.Fatalf("target cell top-left %d,%d", c, r)
	}
	if c, _ := TargetCell(InvZoneTroop, 1, 1, 100, 100); c != -1 {
		t.Fatal("outside the bag")
	}
	if !d.Fits(InvZoneBag, 1, 1, 5, 7, -1) || d.Fits(InvZoneBag, 2, 1, 5, 7, -1) || d.Fits(InvZoneBag, 1, 1, 0, 0, -1) {
		t.Fatal("fit test")
	}
	if d.SingleOverlap(InvZoneBag, 6, 4, 0, 0) != -1 {
		t.Fatal("two entries overlapped -> none")
	}
}

func TestInvRightClickPotion(t *testing.T) {
	r := newDriver(16)
	r.d.Bag = []InvEntry{{ID: 5, Count: 1, Col: 0, Row: 0, Index: 3}}
	r.at(545, 70)
	r.rclick()
	if r.h.drunk != 1 || len(r.d.Bag) != 0 {
		t.Fatalf("potion: drunk %d bag %+v", r.h.drunk, r.d.Bag)
	}
}

func TestInvAddItem(t *testing.T) {
	d := testData()
	if d.AddItem(3, 1, 150, [3]uint32{}) != 1 || d.Slots[InvSlotAmmo] == nil || d.Slots[InvSlotAmmo].Count != 99 {
		t.Fatalf("ammo equips up to MaxQuantity: %+v", d.Slots[InvSlotAmmo])
	}
	if len(d.Bag) != 1 || d.Bag[0].Count != 51 {
		t.Fatalf("rest goes to the bag: %+v", d.Bag)
	}
	if d.AddItem(1, 1, 1, [3]uint32{}) != 1 || d.Slots[InvSlotA] == nil {
		t.Fatal("sword equips into the empty hand")
	}
	if d.AddItem(6, 2, 1, [3]uint32{}) != 1 || len(d.Belt) != 1 {
		t.Fatal("ring goes to the belt")
	}
	if d.AddItem(5, 1, 7, [3]uint32{}) != 1 {
		t.Fatal("potions stack")
	}
}

func TestInvDrawCountsAndHover(t *testing.T) {
	a := newFake()
	d := testData()
	d.Bag = []InvEntry{{ID: 5, Count: 3, Col: 0, Row: 0}, {ID: 1, Count: 1, Col: 2, Row: 0}}
	d.Belt = []InvEntry{{ID: 6, Count: 1, Level: 4, Col: 1, Row: 0}}
	d.Slots[InvSlotAmmo] = &InvEntry{ID: 3, Count: 42}
	s := &InvState{HoverIdx: -1}
	s.Frame(InvInput{X: 545, Y: 70, Gate: true}, d, &fakeHost{})
	if s.HoverID != 5 || s.HoverZone != InvZoneBag || s.HoverIdx != 0 {
		t.Fatalf("hover %+v", s)
	}
	out := &DrawList{}
	drawInventory(out, a, Default, &InventoryModel{Data: d, State: s})
	txt := out.String()
	for _, want := range []string{`"3" font=font_verdana_10_gold @538,62`, `"42" font=font_verdana_10_gold @468,304`, `font=font_verdana_10_gold @391,544`} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %s in\n%s", want, txt)
		}
	}
	if strings.Contains(txt, `@618,62`) {
		t.Error("a single sword shows no count")
	}
}

func TestToggleGlowBlink(t *testing.T) {
	if ToggleGlowAt(RightInventory, 0, 0, 700) || ToggleGlowAt(RightCombo, 2, 0, 700) {
		t.Fatal("no blink without points or on the combo page")
	}
	if ToggleGlowAt(RightInventory, 2, 0, 499) || !ToggleGlowAt(RightInventory, 2, 0, 500) || ToggleGlowAt(RightInventory, 2, 0, 1000) {
		t.Fatal("500 ms phases")
	}
}

func TestIconNameFierbois(t *testing.T) {
	it := ItemInfo{Def: resources.ItemDef{Code: "JOAN_SWORD_LV10C", Raw: map[string]string{"name": "Saint-Catherine-de-Fierbois"}}}
	if IconName(it, true) != "JOAN_SWORD_LV10_1" || IconName(it, false) != "JOAN_SWORD_LV10C" {
		t.Fatal(IconName(it, true))
	}
	if ItemClassID("cross") != ItemClassCross || ItemTypeID("MISSION LETTER") != ItemTypeLetter || ItemTypeID("Red Potion") != ItemTypePotionRed {
		t.Fatal("class/type ids")
	}
}
