package engine

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
)

// errSaveUnsupported is what the save backend answers to Save and Load when no
// mission is bound to it (the menus open outside a running mission).
var errSaveUnsupported = errors.New("saving and loading needs a running mission")

// manualSaveBase is the file name prefix of manual saves ("joan0000.SAV").
const manualSaveBase = "joan"

// saveHost is the running mission as the save backend sees it.
type saveHost interface {
	SaveBytes(now time.Time, desc string, auto bool) ([]byte, error)
	Load(sf *savecompat.SAVFile) (loadReport, error)
}

// screenHooks are the mission-flow actions the engine cannot perform itself.
// A nil hook is logged and ignored.
type screenHooks struct {
	Restart  func()
	QuitMenu func()
	Next     func()
}

// screens holds the models of the open full-screen pages and modals.
type screens struct {
	hooks screenHooks

	page ui.Page // the page the models below belong to

	menu  *ui.MenuModel
	opt   *ui.OptionsModel
	sl    *ui.SaveLoadModel
	brief *ui.BriefModel

	cfg   *savecompat.ConfigDat
	store *configStore
	saves *saveDirBackend

	buy       *ui.BuyState
	buyKey    [2]int
	buyBag    *heroBag
	buyOpen   bool
	letter    *ui.LetterModel
	letterKey int
	econ      econScreens // barrack / workshop / armory (facility_screens.go)

	victory       *ui.VictoryModel
	victoryOn     bool
	victoryDismis bool
	debrief       *ui.BriefModel
	debriefStats  *ui.DebriefModel

	hover   string
	pressed string

	rtsAttack ui.AttackClass // last attack cursor family (type id 7 keeps it)
	keys      keyTables
	nav       briefNav // objective menu hub and sub pages (brief_nav.go)
	// siegeSeen is the siege page's +0x1AD row flags: set when a unit of the
	// row's type exists, never cleared during the mission (brief_siege.go).
	siegeSeen [6]bool
	// mapScene is the map page's scene +0x1C8 and camera +0x1CC, loaded on
	// the first menu open and kept for the mission (brief_map.go).
	mapScene *briefMap
	// editRep is the held-key repeat of the save description box.
	editRep editRepeat
}

// ---- options store over CONFIG.DAT ----

// configStore adapts CONFIG.DAT to the options page; mhz is the CPU clock
// the hardware defaults (quality, grass) are chosen by (Engine.cpuMHz,
// measured once and cached).
type configStore struct {
	c   *savecompat.ConfigDat
	mhz float64
}

func (s *configStore) Get(k string) float64 {
	if o, ok := savecompat.ConfigOptionByName(k); ok {
		return s.c.Get(o)
	}
	return 0
}

func (s *configStore) Set(k string, v float64) {
	if o, ok := savecompat.ConfigOptionByName(k); ok {
		s.c.Set(o, v)
	}
}

func (s *configStore) Default(k string) float64 {
	o, ok := savecompat.ConfigOptionByName(k)
	if !ok {
		return 0
	}
	return savecompat.DefaultConfig(s.mhz).Get(o)
}

func (h *hudRuntime) config() *savecompat.ConfigDat {
	if h.sc.cfg == nil {
		h.sc.cfg = h.e.configDat() // shared with the main menu's options page
		h.sc.store = &configStore{c: h.sc.cfg, mhz: h.e.cpuMHz()}
	}
	return h.sc.cfg
}

// persistConfig writes the options to CONFIG.DAT in the user save directory.
func (h *hudRuntime) persistConfig() {
	if h.sc.cfg != nil {
		h.e.saveConfigDat()
		h.e.applyAudioConfig()
		// +0x96 is read live by 0x5FEC90 and +0x9C live by 0x5F1CC0 (written
		// at once by the options page 0x74A700): re-apply both (render_config.go).
		h.e.applyMipFilter()
		if h.ps != nil {
			applyLiveShadowLevel(h.scene, h.sc.cfg)
		}
		if h.ps != nil {
			// 0x73D830 -> 0x73CA80 (scheme) and 0x745B10 -> 0x432250 (sens)
			// apply the input page live.
			h.ps.applyInputOptions(h.sc.cfg)
		}
	}
}

// ---- save directory backend ----

type saveDirBackend struct {
	dir   string
	files []string
	slots []ui.SaveSlot
	host  saveHost // nil = no mission bound
	// OnLoaded runs after a successful load (the HUD resets its auto-save latch).
	OnLoaded func()
	// kLookup is the crew slot count of a unit record's type (save_crew.go).
	kLookup func([]byte) int
}

func newSaveDirBackend(dir string, kLookup func([]byte) int) *saveDirBackend {
	b := &saveDirBackend{dir: dir, kLookup: kLookup}
	b.refresh()
	return b
}

func fileTimeToTime(ft uint64) time.Time {
	const epochDiff = 11644473600
	return time.Unix(int64(ft/10_000_000)-epochDiff, 0).UTC()
}

func (b *saveDirBackend) refresh() {
	b.files, b.slots = nil, nil
	if b.dir == "" {
		return
	}
	ents, _ := os.ReadDir(b.dir)
	type item struct {
		file string
		slot ui.SaveSlot
		ft   uint64 // header slot +0x108: FILETIME UTC, the sort key
	}
	var items []item
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".sav") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(b.dir, e.Name()))
		if err != nil {
			continue
		}
		f, err := parseLoadableSAV(data, b.kLookup) // 0x4770A0 drops a 0x477440 reject (0x477520)
		if err != nil {
			continue
		}
		items = append(items, item{e.Name(), ui.SaveSlot{Name: f.Header.SaveName(), Mission: int(f.Header.MissionNumber),
			Saved: fileTimeToTime(f.Header.SaveTimeLocal), Auto: f.Header.AutoSaveFlag != 0}, f.Header.SaveTimeUTC})
	}
	sortSaveItems(items, func(i int) uint64 { return items[i].ft })
	for _, it := range items {
		b.files = append(b.files, it.file)
		b.slots = append(b.slots, it.slot)
	}
}

// sortSaveItems is the save list order of 0x4770A0: entries are read in
// reverse directory order (the loop runs from the last file found down) and
// sorted by the CRT qsort 0x7B2D55 (via 0x5850B0) with the comparator
// 0x477BD0: descending on the 64-bit header FILETIME UTC at slot +0x108
// (high dword +0x10C first), and -1 (never 0) for equal stamps. The key is
// the full 100 ns value, not the local time in seconds. Because the
// comparator never reports a tie, the order of equal stamps is the one the
// MSVC qsort produces, so the sort itself is reproduced (msvcQsort).
func sortSaveItems[T any](items []T, key func(i int) uint64) {
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	keys := make([]uint64, len(items))
	for i := range items {
		keys[i] = key(i)
	}
	idx := make([]int, len(items))
	for i := range idx {
		idx[i] = i
	}
	msvcQsort(idx, func(a, b int) int { return saveCompare(keys[a], keys[b]) })
	out := make([]T, len(items))
	for i, k := range idx {
		out[i] = items[k]
	}
	copy(items, out)
}

// saveCompare is 0x477BD0 on two FILETIME keys: -1 when a is newer, 1 when
// older, -1 when equal.
func saveCompare(a, b uint64) int {
	if a > b {
		return -1
	}
	if a < b {
		return 1
	}
	return -1
}

// msvcQsort is the MSVC CRT qsort of the original (0x7B2D55, shortsort
// 0x7B2EA9, swap 0x7B2EF7), step for step, so elements the comparator does
// not separate end up where the original puts them: partitions of at most
// 8 elements are selection-sorted by moving the maximum (first one found
// with cmp > 0) to the end; larger ones swap the middle element to the
// front as pivot, scan up while cmp(x, pivot) <= 0 and down while
// cmp(x, pivot) >= 0, then push the larger side and loop on the smaller.
func msvcQsort[T any](a []T, cmp func(x, y T) int) {
	if len(a) < 2 {
		return
	}
	var loStk, hiStk [30]int
	sp := 0
	lo, hi := 0, len(a)-1
	for {
		if n := hi - lo + 1; n <= 8 {
			for h := hi; h > lo; h-- { // shortsort 0x7B2EA9
				m := lo
				for p := lo + 1; p <= h; p++ {
					if cmp(a[p], a[m]) > 0 {
						m = p
					}
				}
				a[m], a[h] = a[h], a[m]
			}
		} else {
			mid := lo + n/2
			a[mid], a[lo] = a[lo], a[mid]
			loguy, higuy := lo, hi+1
			for {
				for loguy++; loguy <= hi && cmp(a[loguy], a[lo]) <= 0; loguy++ {
				}
				for higuy--; higuy > lo && cmp(a[higuy], a[lo]) >= 0; higuy-- {
				}
				if higuy < loguy {
					break
				}
				a[loguy], a[higuy] = a[higuy], a[loguy]
			}
			a[lo], a[higuy] = a[higuy], a[lo]
			if higuy-1-lo >= hi-loguy {
				if lo+1 < higuy {
					loStk[sp], hiStk[sp] = lo, higuy-1
					sp++
				}
				if loguy < hi {
					lo = loguy
					continue
				}
			} else {
				if loguy < hi {
					loStk[sp], hiStk[sp] = loguy, hi
					sp++
				}
				if lo+1 < higuy {
					hi = higuy - 1
					continue
				}
			}
		}
		sp--
		if sp < 0 {
			return
		}
		lo, hi = loStk[sp], hiStk[sp]
	}
}

func (b *saveDirBackend) Slots() []ui.SaveSlot { return b.slots }

func (b *saveDirBackend) exists(name string) bool {
	_, err := os.Stat(filepath.Join(b.dir, name))
	return err == nil
}

// Save writes the running mission: a new manual slot (SAVE\joanNNNN.SAV, first
// free 0..9999) for i < 0, else over slot i (auto-saves cannot be overwritten).
// It fails with savecompat.ErrWorldSynthUnavailable while section 3 has no
// recipe: no partial or guessed file is ever written.
func (b *saveDirBackend) Save(i int, desc string) error {
	if b.host == nil || b.dir == "" {
		return errSaveUnsupported
	}
	name := ""
	if i < 0 {
		name = savecompat.NextManualSaveName(manualSaveBase, b.exists)
	} else if i < len(b.files) {
		if b.slots[i].Auto {
			return errors.New("an auto-save cannot be overwritten")
		}
		name = b.files[i]
	} else {
		return errors.New("no such save")
	}
	data, err := b.host.SaveBytes(time.Now(), desc, false)
	if err != nil {
		return err
	}
	return b.write(name, data)
}

// AutoSave writes SAVE\Mission<N>-AutoSave.SAV (0x472D10; names are the
// t_interf AUTOSAVE formats) with the auto flag set.
func (b *saveDirBackend) AutoSave(mission int) error {
	if b.host == nil || b.dir == "" {
		return errSaveUnsupported
	}
	data, err := b.host.SaveBytes(time.Now(), savecompat.AutoSaveDescription("", mission), true)
	if err != nil {
		return err
	}
	return b.write(savecompat.AutoSaveFileName("", mission), data)
}

func (b *saveDirBackend) write(name string, data []byte) error {
	if err := os.MkdirAll(b.dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(b.dir, name+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(b.dir, name)); err != nil {
		return err
	}
	b.writePreview(name)
	b.refresh()
	return nil
}

// Load restores slot i into the running mission (0x41EA60 semantics, see
// savegame.go); a save of another mission is refused.
func (b *saveDirBackend) Load(i int) error {
	if b.host == nil {
		return errSaveUnsupported
	}
	if i < 0 || i >= len(b.files) {
		return errors.New("no such save")
	}
	data, err := os.ReadFile(filepath.Join(b.dir, b.files[i]))
	if err != nil {
		return err
	}
	sf, err := parseLoadableSAV(data, b.kLookup)
	if err != nil {
		return err
	}
	if _, err := b.host.Load(sf); err != nil {
		return err
	}
	if b.OnLoaded != nil {
		b.OnLoaded()
	}
	return nil
}
func (b *saveDirBackend) Delete(i int) error {
	if i < 0 || i >= len(b.files) {
		return errors.New("no such save")
	}
	if err := os.Remove(filepath.Join(b.dir, b.files[i])); err != nil {
		return err
	}
	b.refresh()
	return nil
}

// ---- hero bag over Equipment.Containers[1] ----

// heroBag adapts the personal container's 0x18-byte item records to ui.Inventory.
type heroBag struct {
	c     *entities.Container
	items *resources.ItemCatalogue
	recs  []int32 // recno of each listed item, in list order
	// bought runs after a purchase stored an item (the list B tail of
	// 0x6C5A00 / 0x6C5F10); nil outside the buy screen.
	bought func(id int)
}

const (
	bagCols, bagRows = 6, 8
	itRecType        = 0
	itRecStack       = 2 // count (real saves: id@0, count@2, level@4 [C sample Mission2-AutoSave])
	itRecLevel       = 4
	itRecCol         = 0x15
	itRecRow         = 0x16
)

func newHeroBag(u *entities.Unit, items *resources.ItemCatalogue) *heroBag {
	if u == nil || items == nil {
		return nil
	}
	if u.Equipment == nil {
		u.Equipment = entities.NewHeroEquipment()
	}
	c := u.Equipment.Containers[1]
	if c == nil {
		return nil
	}
	return &heroBag{c: c, items: items}
}

func (b *heroBag) def(rec *[entities.ContainerItemRecSize]byte) (resources.ItemDef, bool) {
	id := int(rec[itRecType]) | int(rec[itRecType+1])<<8
	if id < 1 || id > len(b.items.Items) {
		return resources.ItemDef{}, false
	}
	return b.items.Items[id-1], true
}

func (b *heroBag) Items() []ui.BagItem {
	var out []ui.BagItem
	b.recs = b.recs[:0]
	b.c.Items.ForEachLive(func(recno int32, rec *[entities.ContainerItemRecSize]byte) {
		d, ok := b.def(rec)
		if !ok {
			return
		}
		out = append(out, ui.BagItem{Code: d.Code, Name: itemName(d), Price: d.Price, Stack: max(1, int(rec[itRecStack])),
			CanSell: d.CanSell, W: max(1, d.Width), H: max(1, d.Height), Col: int(rec[itRecCol]), Row: int(rec[itRecRow]),
			Level: int(rec[itRecLevel]), MinLevel: d.MinLevel, MaxQty: d.MaxQuantity, ItemType: ui.ItemTypeID(d.ItemType)})
		b.recs = append(b.recs, recno)
	})
	return out
}

func itemName(d resources.ItemDef) string {
	if n := d.Raw["name"]; n != "" {
		return n
	}
	return d.Code
}

func (b *heroBag) free(col, row, w, h int) bool {
	if col < 0 || row < 0 || col+w > bagCols || row+h > bagRows {
		return false
	}
	free := true
	b.c.Items.ForEachLive(func(_ int32, rec *[entities.ContainerItemRecSize]byte) {
		d, ok := b.def(rec)
		if !ok {
			return
		}
		c0, r0, w0, h0 := int(rec[itRecCol]), int(rec[itRecRow]), max(1, d.Width), max(1, d.Height)
		if col < c0+w0 && c0 < col+w && row < r0+h0 && r0 < row+h {
			free = false
		}
	})
	return free
}

func (b *heroBag) Add(it ui.BagItem) bool {
	id := b.items.IDByCode(it.Code)
	if id == 0 {
		return false
	}
	for r := 0; r < bagRows; r++ {
		for c := 0; c < bagCols; c++ {
			if b.free(c, r, it.W, it.H) {
				var rec [entities.ContainerItemRecSize]byte
				rec[itRecType], rec[itRecType+1] = byte(id), byte(id>>8)
				rec[itRecStack] = byte(max(1, it.Stack))
				// Level of the shop stock entry (0x6C5A00 -> 0x456CD0 +4 = entry
				// +0xA); -1 in sellitem.res is the type's level +0x36, as the
				// loader 0x4CE630 resolves it [C: i52].
				lv := it.Level
				if lv < 0 {
					lv = b.items.Items[id-1].MinLevel
				}
				rec[itRecLevel] = byte(lv)
				rec[itRecCol], rec[itRecRow] = byte(c), byte(r)
				b.c.Items.Add(rec)
				if b.bought != nil {
					b.bought(id)
				}
				return true
			}
		}
	}
	return false
}

func (b *heroBag) Remove(i, n int) bool {
	b.Items()
	if i < 0 || i >= len(b.recs) {
		return false
	}
	rec, ok := b.c.Items.Get(b.recs[i])
	if !ok {
		return false
	}
	if st := int(rec[itRecStack]); st > n {
		rec[itRecStack] = byte(st - n)
		return true
	}
	return b.c.Items.Delete(b.recs[i])
}

// ---- model construction from the script state ----

func (h *hudRuntime) text(ws *gscript.WorldState, s string) string {
	if t, ok := ws.Texts[s]; ok {
		return t
	}
	return s
}

func (h *hudRuntime) briefModel(ws *gscript.WorldState, debrief bool) *ui.BriefModel {
	// The objective menu has no mode-9 shift: its pages draw at fixed y
	// (0x721A60 BACK y 0x298, 0x732C70 rows 0xDC + 40i, 0x738E30 rows y 0x218).
	m := &ui.BriefModel{Debrief: debrief, Title: h.text(ws, ws.ScenarioName),
		Background: h.text(ws, ws.ScenarioDesc), Tab: ui.TabObjectives, Selected: -1}
	for _, e := range ws.EndCond {
		if !e.DescSet || e.Desc == "" {
			continue
		}
		o := ui.Objective{Text: h.text(ws, e.Desc), Gold: e.GoldAward, Exp: e.ExpAward, Paid: e.Paid}
		if e.TerritoryLink != "" {
			o.PlacePic, o.Place = h.territoryPic(e.TerritoryLink)
			o.PlacePic = h.scrPic(o.PlacePic) // S<n>_SCR atlas gate, 0x71EFC0
		}
		switch e.Type {
		case gscript.EndBonus:
			o.Kind = ui.ObjSide
		case gscript.EndFail:
			o.Kind = ui.ObjImperative
		}
		switch e.Finish {
		case 1:
			o.State = ui.ObjDone
		case 2:
			o.State = ui.ObjFailed
		}
		m.Objectives = append(m.Objectives, o)
	}
	return m
}

// territoryPic is 0x4E4B20 on the territory array (0xA52940) followed by the
// record's ScrName (+0x3C, at most 8 bytes): the highest recno (sorted-name
// order, 0x547590) whose name matches case-insensitively (_stricmp).
func (h *hudRuntime) territoryPic(name string) (pic string, found bool) {
	if h.ps == nil || h.ps.mp == nil || h.ps.mp.world == nil {
		return "", false
	}
	defs := territoryOrderOf(h.ps.mp.world.Territories)
	want := savecompat.EncodeCP1252(name)
	for i := len(defs) - 1; i >= 0; i-- {
		if !stricmp1252(savecompat.EncodeCP1252(defs[i].Name), want) {
			continue
		}
		b := savecompat.EncodeCP1252(defs[i].ScrName)
		if len(b) > 8 {
			b = b[:8]
		}
		return string(b), true
	}
	return "", false
}

// stricmp1252 is _stricmp in the C locale: only A..Z fold.
func stricmp1252(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	low := func(c byte) byte {
		if c >= 'A' && c <= 'Z' {
			return c + 'a' - 'A'
		}
		return c
	}
	for i := range a {
		if low(a[i]) != low(b[i]) {
			return false
		}
	}
	return true
}

func (h *hudRuntime) buyState(sc *missionScript, ps *playSession) *ui.BuyState {
	ws := sc.State()
	b := ui.NewBuyState()
	b.PlayerName, b.SellerName = "Joan of Arc", h.assets.String("BUY", 1)
	b.Gold = ws.Gold
	if id := sc.side.Get("selllist:" + strconv.Itoa(ws.BuyShop)); id > 0 && sc.sells != nil {
		if l, ok := sc.sells.ByID(id); ok {
			b.Ratio = float32(l.SellingRatio)
			b.Quote = buyQuote(l)
			var stock []ui.ShopItem
			for _, e := range l.Entries {
				if !e.Enabled {
					continue
				}
				d, ok := sc.items.ByCode(e.Code)
				if !ok {
					continue
				}
				if sc.unitsHost != nil && shopSkipsUnique(sc.unitsHost, sc.items.IDByCode(e.Code)) {
					continue
				}
				stock = append(stock, ui.ShopItem{Code: d.Code, Name: itemName(d), Price: d.Price, Qty: e.Quantity,
					Level: e.Level, W: max(1, d.Width), H: max(1, d.Height), Stack: max(1, d.Quantity)})
			}
			b.Stock = ui.PackStock(stock)
		}
	}
	if bag := newHeroBag(h.hero(ps), sc.items); bag != nil {
		// 0x6C5A00 l.108-111 / 0x6C5F10: a bought ShowArmoryInterface (+0x1E8)
		// type not yet in list B (0x472A90) is appended (0x4729C0); the
		// armory does not open.
		bag.bought = func(id int) { sc.armoryRegister(id, 0, false) }
		b.Bag = bag
		h.sc.buyBag = bag
	}
	return b
}

// shopSkipsUnique is the stock filter of 0x4697C0 (shop_set_sell_item_list
// 0x654E30) and of the hourly restock 0x4699F0: a list entry whose item type
// is unique (+0x25B) and already handed out (0x472740, unique_drop.go) is not
// stocked. The original (0x469710) filters when the list is set and at each restock
// (every 3,600,000 ms of game time while the shop may regenerate) and keeps
// the stock between visits; the port rebuilds the stock from the list each
// time the buy screen opens, so it filters at every opening. Buying does not
// register a unique (0x495F40 has no buy-screen caller, i48 4).
func shopSkipsUnique(h *unitsHost, id int) bool {
	return h.uniqueItem(id) && h.uniqueHandedOut(id)
}

func (h *hudRuntime) letterModel(sc *missionScript) *ui.LetterModel {
	ws := sc.State()
	m := &ui.LetterModel{}
	if sc.items == nil || ws.LetterItem <= 0 || ws.LetterItem > len(sc.items.Items) {
		return m
	}
	d := sc.items.Items[ws.LetterItem-1]
	m.Seal = ui.SealFor(d.Raw["detaildescriptionnation"])
	if f := d.Raw["detaildescriptionfilename"]; f != "" && h.e.FS != nil {
		for _, name := range []string{f, f + ".txt"} {
			if b, err := h.e.FS.ReadFile("item_des/" + name); err == nil {
				m.Text = strings.ReplaceAll(strings.TrimRight(string(b), "\x00\r\n"), "\r\n", "\n")
				break
			}
		}
	}
	return m
}

func (h *hudRuntime) debriefModel(sc *missionScript, ps *playSession) *ui.DebriefModel {
	ws := sc.State()
	d := &ui.DebriefModel{TimeText: ui.FormatMissionTime(sc.Clock()), HeroName: "Joan of Arc"}
	gi := ui.GradeInput{Mission: ps.scenario, MissionMs: sc.Clock()}
	if u := h.hero(ps); u != nil {
		d.Slain = i16At(u.Raw[:], offKills)
		gi.Kills = d.Slain
		gi.Level = max(1, entities.UnitLevel(u))
		gi.XP = int(u.XP)
		gi.XPPrev, gi.XPNext, _ = h.levels.Bounds(gi.Level)
	}
	for _, e := range ws.EndCond {
		if e.DescSet && e.Type == gscript.EndBonus {
			d.SideTotal++
			if e.Finish == 1 {
				d.SideDone++
			}
		}
	}
	// EnemyTotal = sum of the member counters (+0x10, never decremented on
	// death) of the nations hostile to the hero's [C i40 sec 4]: hostile here
	// is the relation status byte R+3 < 2 (war or tense) or no record, not
	// the hostility byte R+1 (status 2 keeps R+1) [C i64 C3].
	if hn := ps.heroNation(); ps.mp != nil && ps.mp.ents != nil {
		for n := int32(1); n <= int32(len(nationSlots)); n++ {
			if int16(n) != hn && debriefEnemy(ps.mp.script, int(hn), int(n)) {
				gi.EnemyTotal += ps.mp.ents.NationMembers(n)
			}
		}
	}
	gi.SideDone, gi.SideTotal = d.SideDone, d.SideTotal
	d.Grade = ui.DebriefGrade(gi)
	return d
}

// debriefEnemy is the nation filter of 0x72A620: relation status R+3 of the
// hero's nation toward n below 2, or no relation record [C i37, i64 C3].
func debriefEnemy(sc *missionScript, hero, n int) bool {
	if sc == nil || sc.ents == nil {
		return hero != n
	}
	return relationStatus(sc, hero, n) < 2
}

// ---- per-frame input ----

func (h *hudRuntime) canvasMouse(in platform.InputSnapshot) (float32, float32, bool) {
	fw, fh := h.e.Window.FramebufferSize()
	return ui.Default.WindowToCanvas(float32(in.MouseX), float32(in.MouseY), fw, fh, h.e.Rules.WidescreenUI)
}

func typedRune(in platform.InputSnapshot) (rune, bool) {
	shift := in.KeysDown[platform.KeyLeftShift] || in.KeysDown[platform.KeyRightShift]
	for k := platform.KeyA; k <= platform.KeyZ; k++ {
		if in.IsKeyPressed(k) {
			r := rune('a' + int(k-platform.KeyA))
			if shift {
				r -= 32
			}
			return r, true
		}
	}
	for k := platform.Key0; k <= platform.Key9; k++ {
		if in.IsKeyPressed(k) {
			return rune('0' + int(k-platform.Key0)), true
		}
	}
	if in.IsKeyPressed(platform.KeySpace) {
		return ' ', true
	}
	return 0, false
}

// pageActions maps the DEFAULTK page actions to the pages of the mission
// command handler 0x6F5A70: rows 0x23 (VIEW CHARACTER DETAILS, F1), 0x25..0x28
// (SAVE / LOAD / OPTIONS MENU, MISSION BRIEF: F7, F8, F9, F12) and 0x29
// (MESSAGE LOG, M). Row 0x22 (MAIN GAME MENU, Esc) opens the ingame menu only
// with no page open (hudRuntime.input); row 0x24 (Combo Window) carries no
// key in DEFAULTK and has no action.
var pageActions = [...]struct {
	a input.Action
	p ui.Page
}{
	{input.ActCharacterDetails, ui.PageCard},
	{input.ActSaveMenu, ui.PageSave},
	{input.ActLoadMenu, ui.PageLoad},
	{input.ActOptionsMenu, ui.PageOptions},
	{input.ActMissionBrief, ui.PageBrief},
	{input.ActMessageLog, ui.PageLog},
}

// pageKeys opens (or toggles, or switches to) the pages whose action was
// pressed in this frame's poll f (EdgePoll over the session's bindings).
func (h *hudRuntime) pageKeys(f *input.Frame) {
	for _, pa := range pageActions {
		if f.IsPressed(pa.a) {
			h.pages.Press(pa.p)
		}
	}
}

func (h *hudRuntime) closePage() {
	if h.pages.FromMenu {
		h.pages.Current, h.pages.FromMenu = ui.PageMenu, false
		return
	}
	h.pages.Close()
}

// pageInput drives the open full-screen page; click is the left-button press edge.
func (h *hudRuntime) pageInput(in platform.InputSnapshot, click bool, sc *missionScript) {
	s := &h.sc
	fresh := false
	if h.pages.Current != s.page { // a page was opened or switched: build its model
		fresh = true
		s.page = h.pages.Current
		s.hover, s.pressed = "", ""
		switch s.page {
		case ui.PageMenu:
			s.menu = &ui.MenuModel{}
		case ui.PageOptions:
			h.config()
			s.opt = &ui.OptionsModel{Shift: ui.MissionShift, Store: s.store, Remap: h.e.remapStore(h.ps), Widgets: &h.e.fe.optWidgets}
		case ui.PageSave, ui.PageLoad:
			s.saves = newSaveDirBackend(h.e.Config.SaveDir, h.e.saveKLookup())
			if ss := h.saveSess(sc, h.ps); ss != nil {
				s.saves.host = ss
				s.saves.OnLoaded = func() {
					h.autoSaveDone = true
					clear(h.seenDialog)
					clear(h.seenAttn)
				}
			}
			s.sl = ui.NewSaveLoad(s.page == ui.PageSave, ui.MissionShift, s.saves)
			if f, err := h.assets.Font(ui.FontScreenBody); err == nil {
				s.sl.Font = f // the description box measures with Goudy14(22) white
			}
		case ui.PageBrief:
			if sc != nil {
				s.brief = h.briefModel(sc.State(), false)
			} else {
				s.brief = &ui.BriefModel{}
			}
			h.briefOpen()      // F12 opens the objective menu hub (brief_nav.go)
			h.mapSceneLoad(sc) // 0x71EFC0 -> 0x72D6F0: the map page scene (brief_map.go)
			h.townOpen(sc)     // 0x71EFC0 -> 0x736F30: the townships camera (brief_towns.go)
		}
	}
	x, y, ok := h.canvasMouse(in)
	esc := in.IsKeyPressed(platform.KeyEscape) && !fresh // the Esc that opened the page must not close it
	var id string
	var hit bool
	switch s.page {
	case ui.PageMenu:
		id, hit = ui.HitButton(ui.MenuButtons(h.assets, ui.Default, s.menu), x, y)
	case ui.PageOptions:
		id, hit = ui.HitButton(ui.OptionButtons(h.assets, s.opt), x, y)
	case ui.PageSave, ui.PageLoad:
		id, hit = ui.HitButton(ui.SaveButtons(h.assets, s.sl), x, y)
	case ui.PageBrief:
		id, hit = ui.HitButton(h.briefButtons(), x, y)
	}
	if !ok {
		id, hit = "", false
	}
	if !hit {
		id = ""
	}
	s.hover = id
	switch s.page {
	case ui.PageMenu:
		s.menu.Hover = id
		if esc && s.menu.Confirm != ui.MenuNone {
			s.menu.Confirm = ui.MenuNone
			esc = false
		}
		if esc { // 0x6F3C90: Esc (like the hotkey) closes the in-game menu
			h.pages.Close()
			esc = false
			return
		}
		if click && id != "" {
			r := ui.MenuClick(s.menu, id)
			h.menuResult(r)
		}
	case ui.PageOptions:
		s.opt.Hover = id
		s.opt.CursorY, s.opt.HasCursor = y, ok // label highlight band (+0x8B)
		if ui.OptionCapture(s.opt, h.e.remapInput(in)) {
			// 0x745B10 with +0x114 >= 0: the frame belongs to the remap capture
		} else if esc {
			if ui.OptionEsc(s.opt) {
				h.persistConfig()
				h.closePage()
			}
		} else if click && id != "" {
			if ui.OptionClick(h.assets, s.opt, id, x) {
				h.persistConfig()
				h.closePage()
			}
		} else {
			// 0x760DF0: a held slider arrow repeats on the real frame dt (DAT_00A500B6).
			ui.OptionHold(s.opt, id, x, in.MouseDown[platform.MouseLeft], int(h.e.Frame.RealDTMS))
		}
		esc = false
	case ui.PageSave, ui.PageLoad:
		s.sl.Hover = id
		h.saveEditInput(in, x, y, ok)
		if esc {
			esc = false
			if ui.SaveEsc(s.sl) {
				h.closePage()
				return
			}
		}
		if in.IsKeyPressed(platform.KeyEnter) && ui.SaveEnter(s.sl) {
			h.closePage()
			return
		}
		if click && id != "" && ui.SaveClickAt(s.sl, id, time.Now().UnixMilli()) {
			h.closePage()
		}
	case ui.PageBrief:
		if h.briefInput(in, id, click, esc, sc) {
			h.closePage()
		}
		esc = false // Esc / Enter / BACK step back inside briefInput
	}
	if esc && s.page != ui.PageCard && s.page != ui.PageLog {
		h.closePage()
	}
}

// saveEditInput feeds the save description box (0x62DC70 order: keys
// 0x62DD10 first, the mouse 0x62E490 only when no key was handled) and
// advances its caret blink. A held key repeats (editRepeat).
func (h *hudRuntime) saveEditInput(in platform.InputSnapshot, x, y float32, ok bool) {
	sl := h.sc.sl
	now := time.Now().UnixMilli()
	shift := in.KeysDown[platform.KeyLeftShift] || in.KeysDown[platform.KeyRightShift]
	key := false
	if k, r, fire := h.sc.editRep.step(in, now); fire {
		key = applyEditKey(sl, k, r, shift)
	}
	if !key && ok {
		sl.EditMouse(int(x), int(y), in.MousePressed[platform.MouseLeft], in.MouseDown[platform.MouseLeft], now)
	}
	sl.Tick(now)
}

// applyEditKey is the 0x62DD10 key handling of one key (new or repeated):
// a printable character is inserted, Backspace / Delete erase, the caret
// keys move (Shift extends the selection). False: the key does nothing in
// the box.
func applyEditKey(sl *ui.SaveLoadModel, k platform.Key, r rune, shift bool) bool {
	switch {
	case r != 0:
		sl.TypeRune(r)
	case k == platform.KeyBackspace:
		sl.Backspace()
	case k == platform.KeyDelete:
		sl.DeleteKey()
	case k == platform.KeyLeft:
		sl.MoveCaret(ui.EditLeft, shift)
	case k == platform.KeyRight:
		sl.MoveCaret(ui.EditRight, shift)
	case k == platform.KeyHome:
		sl.MoveCaret(ui.EditHome, shift)
	case k == platform.KeyEnd:
		sl.MoveCaret(ui.EditEnd, shift)
	default:
		return false
	}
	return true
}

// Key repeat of the input object (ctor 0x5922D0): delay +0x65A = 500 ms,
// period +0x65E = 100 ms.
const (
	editRepeatDelay  = 500
	editRepeatPeriod = 100
)

// editRepeat is the held-key state the edit box reads: the input object's
// held key +0x701 and its character +0x705, set by every key-down message
// and cleared by every key-up (0x5932E0 cases 2 and 6), the press time
// +0x709, and the box's repeat counter +0x8F (0x62DD10).
type editRepeat struct {
	key   platform.Key
	r     rune
	held  bool
	since int64
	n     int
	prev  map[platform.Key]bool
}

// editHeldCount is 0x595FB0: 0 with no held key, 1 for the first
// editRepeatDelay ms, then one more per editRepeatPeriod ms (timeGetTime).
func editHeldCount(held bool, elapsed int64) int {
	switch {
	case !held:
		return 0
	case elapsed < editRepeatDelay:
		return 1
	}
	return int((elapsed-editRepeatDelay)/editRepeatPeriod) + 2
}

// step returns the key the box handles this frame: a key pressed now (the
// counter restarts at 1), else the held key once more when 0x595FB0's count
// passed the counter (at most one repeat per frame, as 0x62DD10 adds 1).
func (e *editRepeat) step(in platform.InputSnapshot, now int64) (platform.Key, rune, bool) {
	for k := range e.prev { // any key-up clears the held key (case 6)
		if !in.KeysDown[k] {
			e.held = false
			break
		}
	}
	e.prev = maps.Clone(in.KeysDown)
	if k, r, ok := editKeyPressed(in); ok {
		e.key, e.r, e.held, e.since, e.n = k, r, true, now, 1
		return k, r, true
	}
	if len(in.KeysPressed) > 0 { // a key the box ignores is held now (case 2)
		e.held, e.since, e.n = true, now, 1
		e.key, e.r = 0, 0
		return 0, 0, false
	}
	if e.key != 0 && editHeldCount(e.held, now-e.since) > e.n {
		e.n++
		return e.key, e.r, true
	}
	return 0, 0, false
}

// editKeyPressed is the key pressed this frame that the box handles: a
// character (typedRune) or an edit key.
func editKeyPressed(in platform.InputSnapshot) (platform.Key, rune, bool) {
	if r, ok := typedRune(in); ok {
		lr := r
		if lr >= 'A' && lr <= 'Z' {
			lr += 'a' - 'A'
		}
		switch {
		case lr >= 'a' && lr <= 'z':
			return platform.KeyA + platform.Key(lr-'a'), r, true
		case lr >= '0' && lr <= '9':
			return platform.Key0 + platform.Key(lr-'0'), r, true
		}
		return platform.KeySpace, r, true
	}
	for _, k := range [...]platform.Key{platform.KeyBackspace, platform.KeyDelete, platform.KeyLeft,
		platform.KeyRight, platform.KeyHome, platform.KeyEnd} {
		if in.IsKeyPressed(k) {
			return k, 0, true
		}
	}
	return 0, 0, false
}

func (h *hudRuntime) menuResult(r ui.MenuResult) {
	switch r.Do {
	case ui.MenuRestart:
		h.hook("restart mission", h.sc.hooks.Restart)
	case ui.MenuQuitMenu:
		h.clearMissionLog() // 0x6F3C90 state 3: 0x4B31F0(DAT_00A58FA7) before the fade
		h.hook("quit to main menu", h.sc.hooks.QuitMenu)
	case ui.MenuQuitWindows:
		if h.e.fe != nil {
			h.e.fe.startQuit(ui.QuitToWindows) // 0x6E4C00(1): fade, then exit
		} else {
			h.e.QuitRequested = true
		}
	}
	if r.Page != ui.PageNone {
		h.pages.Current, h.pages.FromMenu = ui.PageNone, false
		h.pages.Press(r.Page)
		h.pages.FromMenu = true
		return
	}
	if r.Close {
		h.pages.Close()
	}
}

// clearMissionLog deletes the current mission's message-log group (0x4B31F0),
// done when the player confirms leaving the mission to the main menu.
func (h *hudRuntime) clearMissionLog() {
	mission := h.scenario
	if mission == 0 {
		mission = h.e.missionNumber()
	}
	if mission != 0 {
		h.msgLog.ClearMission(mission)
	}
}

func (h *hudRuntime) hook(what string, f func()) {
	if f == nil {
		h.log.Info("screen action has no handler", "action", what)
		return
	}
	f()
}

// modalInput drives the script's buy and letter windows and the victory
// screen. It returns whether one is open.
func (h *hudRuntime) modalInput(in platform.InputSnapshot, click bool, sc *missionScript, ps *playSession) bool {
	if sc == nil {
		return false
	}
	ws := sc.State()
	s := &h.sc
	x, y, ok := h.canvasMouse(in)
	esc := in.IsKeyPressed(platform.KeyEscape)
	hit := func(bs []ui.Button) string {
		if !ok {
			return ""
		}
		id, _ := ui.HitButton(bs, x, y)
		return id
	}
	if h.econInput(in, click, sc, ps) {
		return true
	}
	switch {
	case ws.Buy.Open:
		key := [2]int{ws.BuyShop, ws.BuySeller}
		if !s.buyOpen || s.buyKey != key {
			s.buy, s.buyKey, s.buyOpen = h.buyState(sc, ps), key, true
		}
		id := hit(ui.BuyButtons(h.assets, ui.Default, s.buy))
		s.hover = id
		if ok {
			s.buy.MouseX, s.buy.MouseY = int(x), int(y)
		}
		if click && id != "" {
			if id == ui.BuyClose {
				ws.CloseBuy()
			} else if id == ui.BuyOK {
				s.buy.DismissMessage()
			} else if side, i, ok := ui.ParseBuyRow(id); ok {
				s.buy.PickUp(side, i) // drag and drop: the drop happens on release [C: i30d G2]
			}
		}
		h.buyRightClick(in, id)
		if s.buy.Carry != nil && !in.MouseDown[platform.MouseLeft] {
			s.buy.Drop(ui.Default, int(x), int(y))
		}
		ws.Gold = s.buy.Gold
		if esc || in.IsKeyPressed(platform.KeyEnter) {
			if s.buy.Msg != 0 {
				s.buy.DismissMessage()
			} else if s.buy.CanClose() { // Esc and Enter close only when nothing is carried
				ws.CloseBuy()
			}
		}
		if !ws.Buy.Open {
			s.buyOpen = false
		}
		return true
	case ws.Letter.Open:
		if s.letter == nil || s.letterKey != ws.LetterItem {
			s.letter, s.letterKey = h.letterModel(sc), ws.LetterItem
		}
		// 0x6E0830 (letter view 0xA46040, from 0x52F930): Esc, Space or a
		// left or right mouse press (0x594700(2)) closes it via 0x6E09D0.
		// Enter does not. The joypad press of buttons 0..3 (0x63E420,
		// DAT_00A51D6B) is not ported.
		if click || in.MousePressed[platform.MouseRight] || esc || in.IsKeyPressed(platform.KeySpace) {
			ws.CloseLetter()
			s.letter = nil
		}
		return true
	case ws.Brief.Open:
		abortCutScene(ws) // 0x6CDFA0: an open pause interface ends a running cut scene
		if s.brief == nil || s.page != ui.PageNone {
			s.brief = h.briefModel(ws, false)
			s.page = ui.PageNone
		}
		id := hit(ui.BriefButtons(h.assets, s.brief))
		s.brief.Hover = id
		if (click && id != "" && ui.ClickBrief(s.brief, id)) || esc || in.IsKeyPressed(platform.KeyEnter) {
			ws.CloseBrief()
			s.brief = nil
		}
		return true
	case ws.MissionOver && ws.Result == gscript.ResultWon && !s.victoryDismis:
		if !s.victoryOn {
			s.victoryOn = true
			ps.victoryOpen() // 0x6E7900: units idled, orders cancelled (not mission 5), bow aim left
			s.victory = &ui.VictoryModel{Scenario: ps.scenario}
			s.debriefStats = h.debriefModel(sc, ps)
		}
		if s.debrief != nil { // the de-brief page: BACK returns
			// The one victory button closed the victory screen; the debrief page
			// carries BACK and the brief page's RESTART / LOAD / NEXT [C i37 1, 3].
			bs := append(ui.DebriefButtons(h.assets, s.debriefStats), ui.BriefButtons(h.assets, s.debrief)...)
			id := hit(bs)
			s.debrief.Hover = id
			if click && id != "" {
				switch id {
				case ui.BriefBack:
					s.victoryDismis = true
				case ui.BriefRestart:
					h.hook("restart mission", s.hooks.Restart)
				case ui.BriefLoad:
					s.victoryDismis = true
					h.pages.Press(ui.PageLoad)
				case ui.BriefNext:
					h.hook("next mission", s.hooks.Next)
				}
			} else if esc {
				s.victoryDismis = true
			}
			return true
		}
		id := hit(ui.VictoryButtons(h.assets, ui.Default, s.victory))
		s.victory.Hover = id
		if click && id == ui.VictDebrief {
			s.debrief = h.briefModel(ws, true)
		}
		return true
	}
	s.buyOpen = false
	return false
}

// ---- drawing ----

func (h *hudRuntime) drawPage(ps *playSession) bool {
	s := &h.sc
	switch h.pages.Current {
	case ui.PageMenu:
		if s.menu != nil {
			h.renderer.Draw(ui.BuildMenu(h.assets, ui.Default, s.menu))
		}
	case ui.PageOptions:
		if s.opt != nil {
			h.renderer.Draw(ui.BuildOptions(h.assets, ui.Default, s.opt))
		}
	case ui.PageSave, ui.PageLoad:
		if s.sl != nil {
			h.renderer.Draw(ui.BuildSaveLoad(h.assets, ui.Default, s.sl))
		}
	case ui.PageBrief:
		h.briefDraw()
	default:
		return false
	}
	return true
}

func (h *hudRuntime) drawModal(ws *gscript.WorldState, ps *playSession) {
	s := &h.sc
	if h.econDraw() {
		return
	}
	switch {
	case ws.Buy.Open && s.buy != nil:
		h.renderer.Draw(ui.BuildBuy(h.assets, ui.Default, s.buy, s.hover))
	case ws.Letter.Open && s.letter != nil:
		h.renderer.Draw(ui.BuildLetter(h.assets, ui.Default, s.letter))
	case ws.Brief.Open && s.brief != nil:
		h.renderer.Draw(ui.BuildBrief(h.assets, ui.Default, s.brief))
	case s.victoryOn && !s.victoryDismis && s.victory != nil:
		if s.debrief != nil {
			h.renderer.Draw(ui.BuildBrief(h.assets, ui.Default, s.debrief))
			h.renderer.Draw(ui.BuildDebrief(h.assets, ui.Default, s.debriefStats))
			return
		}
		h.renderer.Draw(ui.BuildVictory(h.assets, ui.Default, s.victory))
	}
}

// ---- RTS layer ----

// rtsModel builds the order cursor, drag rectangle and selection marks. The
// original has no icon bar (0x44A690 / 0x44A430 only dismiss a siege crew and
// toggle a gate): the order is shown by the animated RTSICON cursor, chosen
// from what is under the pointer.
func (h *hudRuntime) rtsModel(ps *playSession) *ui.RTSModel {
	fw, fh := h.e.Window.FramebufferSize()
	conv := func(x, y float32) (int, int, bool) {
		cx, cy, ok := ui.Default.WindowToCanvas(x, y, fw, fh, h.e.Rules.WidescreenUI)
		return int(cx), int(cy), ok
	}
	m := &ui.RTSModel{ElapsedMs: time.Now().UnixMilli()}
	m.CursorX, m.CursorY, _ = conv(ps.rtsCX, ps.rtsCY)
	switch u := ps.rtsPick.Unit; {
	case u == nil && ps.rtsPick.Item != nil && len(ps.rts.Selection()) > 0:
		// Kind 2 (rts_items.go): 0x4450F0 sets the attack cursor and calls
		// 0x6FE340(item) every frame, refreshing the item target panel [C i63 Q6.5].
		m.Order = ui.OrderAttack
		ps.target.setItem(ps, ps.rtsPick.Item.Recno)
		m.Attack = h.attackClass(ps)
	case u == nil:
		if ps.rtsPick.OnMap && len(ps.rts.Selection()) > 0 {
			m.Order = ps.rtsGroundCursor(ps.rtsPick.Ground)
		}
	case u.Friendly:
		m.Order = ui.OrderNone
	case !u.Neutral && len(ps.rts.Selection()) > 0:
		m.Order = ui.OrderAttack
		ps.target.set(ps, u.Recno) // 0x4450F0: the attack cursor over a unit sets the HUD target
		m.Attack = h.attackClass(ps)
	}
	if x0, y0, ok := ps.rts.Drag(); ok {
		a, b, _ := conv(x0, y0)
		if r := ui.DragRect(a, b, m.CursorX, m.CursorY); r != nil {
			m.Drag = r
		}
	}
	return m
}

// modalOpen reports whether a script modal or the victory screen is still up
// after this frame's input (a closing click must not pause one more frame).
func (h *hudRuntime) modalOpen(sc *missionScript) bool {
	if sc == nil {
		return false
	}
	ws := sc.State()
	return h.sc.econ.modal() || ws.Brief.Open || ws.Buy.Open || ws.Letter.Open ||
		(ws.MissionOver && ws.Result == gscript.ResultWon && !h.sc.victoryDismis)
}
