package ui

import (
	"os"
	"strings"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

func realItems(t *testing.T) *resources.ItemCatalogue {
	t.Helper()
	fsys, err := vfs.OpenDir(os.Getenv("JOA_DATA_DIR"))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := resources.LoadItems(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func itemID(t *testing.T, cat *resources.ItemCatalogue, code string) int {
	t.Helper()
	for i, it := range cat.Items {
		if strings.EqualFold(it.Code, code) {
			return i + 1
		}
	}
	t.Fatalf("item %s not in item.res", code)
	return 0
}

// The live inventory of mission 1: Joan's sword in weapon slot A and two
// apples in the personal bag, the apple hovered. Icons are drawn 1:1 at their
// native texture size (0x6DDF10 -> 0x6332B0 with -1 extents) and the tooltip
// texts are centred BOX2 boxes (0x6B8DB0).
func TestRealInventoryIconsAndTooltip(t *testing.T) {
	a := realAssets(t)
	cat := realItems(t)
	apple, sword := itemID(t, cat, "fd_apple"), itemID(t, cat, "JOAN_SWORD_LV1")
	d := &InvData{Items: cat, UnitType: "JOAN_OF_ARC", HasBelt: true, HasTroop: true}
	d.Bag = []InvEntry{{ID: apple, Count: 2, Col: 0, Row: 0}}
	d.Slots[InvSlotA] = &InvEntry{ID: sword, Count: 1, Level: 1}
	s := &InvState{HoverIdx: -1}
	s.Frame(InvInput{X: 545, Y: 70, Gate: true}, d, &fakeHost{})
	if s.HoverID != apple {
		t.Fatalf("hover = %+v", s)
	}
	l := BuildCard(a, Default, &CardModel{Name: "Joan of Arc", Level: 1, Right: RightInventory,
		Inventory: &InventoryModel{Data: d, State: s}})
	checkResolved(t, a, l)
	dump(t, a, "inventory_food", l)
	txt := l.String()
	for _, want := range []string{
		"image L1 item/JOAN_SWORD_LV1 src 0,0 64x256 @343,52 64x256",
		"image L1 item/fd_apple#M src 0,0 64x64 @530,54 64x64",
		`"Apple" font=Goudy12(18) yellow @565,78 box=209 align=1 gap=2 vbox=33`,
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in\n%s", want, txt)
		}
	}
	if !strings.Contains(txt, "font=Goudy12(18) black @558,114 box=223 align=1 gap=2") {
		t.Errorf("tooltip body must be a centred BOX2:\n%s", txt)
	}
	golden(t, "inventory_food", txt)
}
