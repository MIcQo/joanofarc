package engine

import (
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/ui"
)

func dataFS(t *testing.T) *vfs.FS {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.New(vfs.Options{InstallDir: root})
	if err != nil {
		t.Skip(err)
	}
	return fsys
}

func TestHeroBagAddRemove(t *testing.T) {
	fsys := dataFS(t)
	items, err := resources.LoadItems(fsys)
	if err != nil {
		t.Fatal(err)
	}
	u := &entities.Unit{}
	bag := newHeroBag(u, items)
	if bag == nil {
		t.Fatal("no bag")
	}
	it := ui_bag("fd_bread_S", items)
	if !bag.Add(it) || !bag.Add(it) {
		t.Fatal("add")
	}
	got := bag.Items()
	if len(got) != 2 || got[0].Code == "" || got[0].Col == got[1].Col && got[0].Row == got[1].Row {
		t.Fatalf("two items need two cells: %+v", got)
	}
	if !bag.Remove(0, 1) || len(bag.Items()) != 1 {
		t.Fatal("remove")
	}
}

func TestSellListID(t *testing.T) {
	fsys := dataFS(t)
	sl, err := resources.LoadSellLists(fsys)
	if err != nil || len(sl.Lists) == 0 {
		t.Skip("no sell lists")
	}
	h := &unitsHost{sells: sl}
	if h.SellListID(sl.Lists[0].Code) != 1 || h.SellListID("NO_SUCH_LIST") != 0 {
		t.Fatal("SellListID is the 1-based index")
	}
}

func TestSaveBackendEmptyDirAndUnsupported(t *testing.T) {
	b := newSaveDirBackend(filepath.Join(t.TempDir(), "none"), nil)
	if len(b.Slots()) != 0 || b.Load(0) == nil || b.Save(-1, "x") == nil || b.Delete(0) == nil {
		t.Fatal("empty backend; save and load report unsupported")
	}
}

func ui_bag(code string, items *resources.ItemCatalogue) ui.BagItem {
	d, _ := items.ByCode(code)
	return ui.BagItem{Code: d.Code, W: max(1, d.Width), H: max(1, d.Height), Stack: 1}
}

// A bought item takes its level from the shop stock entry (0x6C5A00 ->
// 0x456CD0 +4 = entry +0xA); a -1 entry is the type's level (loader 0x4CE630).
func TestShopPurchaseLevelFromStock(t *testing.T) {
	fsys := dataFS(t)
	items, err := resources.LoadItems(fsys)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := items.ByCode("Bkstar")
	if !ok {
		t.Skip("no Bkstar")
	}
	for _, tc := range []struct{ stock, want int }{{7, 7}, {-1, d.MinLevel}} {
		bag := newHeroBag(&entities.Unit{}, items)
		b := &ui.BuyState{Gold: 1 << 20, Bag: bag, Stock: []ui.ShopItem{{Code: d.Code, Price: 1, Qty: -1, Level: tc.stock, W: max(1, d.Width), H: max(1, d.Height), Stack: 1}}}
		if !b.Buy(0) {
			t.Fatal("buy refused")
		}
		if got := bag.Items(); len(got) != 1 || got[0].Level != tc.want {
			t.Fatalf("stock level %d: bag %+v, want level %d", tc.stock, got, tc.want)
		}
	}
}
