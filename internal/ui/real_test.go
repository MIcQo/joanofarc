package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

func realAssets(t *testing.T) *resources.UIAssets {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	a, err := resources.OpenUIAssets(fsys, resources.QualityHigh)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// golden compares got with testdata/<name>.golden; UPDATE_GOLDEN=1 rewrites it.
func golden(t *testing.T, name, got string) {
	t.Helper()
	p := filepath.Join("testdata", name+".golden")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("missing golden %s (run with UPDATE_GOLDEN=1): %v", p, err)
	}
	if string(want) != got {
		t.Errorf("%s differs from golden %s; run with UPDATE_GOLDEN=1 to accept.\n--- got ---\n%s", name, p, firstDiff(string(want), got))
	}
}

func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(w) && i < len(g); i++ {
		if w[i] != g[i] {
			return "line " + itoa(i+1) + ":\n want " + w[i] + "\n  got " + g[i]
		}
	}
	return "length " + itoa(len(w)) + " vs " + itoa(len(g))
}

func itoa(n int) string { return strconv.Itoa(n) }

// dump writes the rasterised list to $JOA_UI_DUMP/<name>.png for eyeballing.
func dump(t *testing.T, a Assets, name string, l *DrawList) {
	t.Helper()
	dir := os.Getenv("JOA_UI_DUMP")
	if dir == "" {
		return
	}
	quads, _ := l.Expand(a)
	img, _ := Rasterize(quads, a, Default.W, Default.H)
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func checkResolved(t *testing.T, a Assets, l *DrawList) []Quad {
	t.Helper()
	quads, missing := l.Expand(a)
	if len(missing) != 0 {
		t.Errorf("unresolved resources: %s", JoinMissing(dedupe(missing)))
	}
	img, miss := Rasterize(quads, a, Default.W, Default.H)
	if len(miss) != 0 || img == nil {
		t.Errorf("rasterise: missing atlases %v", miss)
	}
	return quads
}

func quadDump(quads []Quad) string {
	var b strings.Builder
	for _, q := range quads {
		b.WriteString(q.String())
		b.WriteByte('\n')
	}
	return b.String()
}

func testHUD() *HUDModel {
	return &HUDModel{
		Show: true,
		Player: PlayerStats{Portrait: "Joan1", HP: 340, MaxHP: 500, EP: 60, MaxEP: 120,
			Level: 4, XP: 1300, XPPrev: 1000, XPNext: 1600, Items: 2},
		Slots: []HeroSlot{
			{Portrait: "JOANC1", HP: 400, MaxHP: 500, Morale: 80, Squad: 6, Controlled: true, Active: true},
			{Portrait: "alencoc1", HP: 100, MaxHP: 400, Morale: 100, Squad: 12, Active: true, Holding: true},
			{Portrait: "lahirec1", HP: 0, MaxHP: 400, Morale: 20, Squad: 0},
		},
		Target:   &TargetInfo{Icon: "", Name: "English Soldier", HP: 30, MaxHP: 100},
		Scenario: 1,
		Minimap: &MinimapModel{Stage: "S1L1", WorldW: 16384, WorldH: 16384, Zoom: 0, HeroX: 8200, HeroY: 4950,
			PulseAlpha: 128,
			Markers: []MinimapMarker{
				{Name: "fcastle_s1l1", Icon: "fcastle", X: 8116, Y: 726, Enabled: true},
				{Name: "fcampS1L1", Icon: "fcamp", X: 12000, Y: 14000, Enabled: false},
				{Name: "pulse", Icon: "e_camp", X: 8400, Y: 5200, Pulse: true, Enabled: true},
				{Name: "Cursor", Icon: "cursor", Type: 2, X: 8200, Y: 4950, Enabled: true},
			}},
	}
}

func TestRealHUD(t *testing.T) {
	a := realAssets(t)
	l := BuildHUD(a, Default, testHUD())
	quads := checkResolved(t, a, l)
	dump(t, a, "hud", l)
	golden(t, "hud_s1l1", l.String())
	golden(t, "hud_s1l1_quads", quadDump(quads))

	// Spot checks of the extracted geometry (g8 sec 7.1) on the expanded quads.
	find := func(sprite string) (Quad, bool) {
		row, ok := a.Sprite(TableMainGame, sprite)
		if !ok {
			return Quad{}, false
		}
		for _, q := range quads {
			if q.Atlas == row.Texture && q.SX1 == row.SrcX1 && q.SY1 == row.SrcY1 {
				return q, true
			}
		}
		return Quad{}, false
	}
	if q, ok := find("PANEL"); !ok || q.X != 0 || q.Y != 660 {
		t.Errorf("PANEL at %+v, want (0,660)", q)
	}
	if q, ok := find("PHPBAR"); !ok || q.X != 141 || q.Y != 710 || q.W != 68 { // 100 * 340/500
		t.Errorf("PHPBAR %+v", q)
	}
	if q, ok := find("PEPBAR"); !ok || q.Y != 726 || q.W != 50 {
		t.Errorf("PEPBAR %+v", q)
	}
	if q, ok := find("PLVLBAR"); !ok || q.Y != 748 || q.W != 50 { // 100 * 300/600
		t.Errorf("PLVLBAR %+v", q)
	}
}

func TestRealHUDHiddenAndScaling(t *testing.T) {
	a := realAssets(t)
	m := testHUD()
	m.Show = false
	if l := BuildHUD(a, Default, m); len(l.Cmds) != 0 {
		t.Fatal("hidden HUD drew commands")
	}
	// A different canvas moves the bottom-anchored elements with H and the
	// right-anchored ones with W (no hard-coded 768/1024).
	m.Show = true
	m.Minimap = nil
	big := BuildHUD(a, Layout{W: 1280, H: 800}, m)
	if !strings.Contains(big.String(), "MAINGAME/PANEL @0,692") {
		t.Fatalf("PANEL must follow H:\n%s", big.String())
	}
}

func TestRealCardAndLog(t *testing.T) {
	a := realAssets(t)
	card := &CardModel{
		Name: "Joan of Arc", Level: 4, XP: 1300, XPPrev: 1000, XPNext: 1600, Gold: 2500,
		HP: 340, MaxHP: 500, EP: 60, MaxEP: 120, Strength: 14, Defense: 9, Dexterity: 11, Leader: 8,
		Kills: [4]int{3, 2, 0, 1}, XPPoints: 5, ComboPoints: 1, HoverRow: 2, Right: RightInventory,
		Inventory: &InventoryModel{Items: []InvItem{{Table: "INVENT", Sprite: "despanel", Zone: ZoneTroop, Col: 0, Row: 0}}},
	}
	l := BuildCard(a, Default, card)
	checkResolved(t, a, l)
	dump(t, a, "card", l)
	golden(t, "card_f1", l.String())
	if CoinsSprite(1999) != "coins1" || CoinsSprite(2000) != "coins2" || CoinsSprite(5999) != "coins3" || CoinsSprite(6000) != "coins4" {
		t.Fatal("coin thresholds")
	}
	maxed := *card
	maxed.Level = MaxLevel
	if s := BuildCard(a, Default, &maxed).String(); strings.Contains(s, "EXPBAR") || !strings.Contains(s, `"MAX"`) {
		t.Fatalf("level 30 hides the XP bar and shows MAX:\n%s", s)
	}

	pages := PaginateLog([]LogEntry{
		{Mission: 1, Portrait: "f_joan1", Text: "We must hurry to Orleans."},
		{Mission: 1, Portrait: "charles", Text: "God be with you."},
		{Mission: 1, Text: "a"}, {Mission: 1, Text: "b"}, {Mission: 1, Text: "c"},
		{Mission: 2, Portrait: "lux", Text: "A new mission."},
	})
	if len(pages) != 3 || len(pages[0].Entries) != 4 || pages[2].Mission != 2 {
		t.Fatalf("pagination = %+v", pages)
	}
	log := BuildMessageLog(a, Default, pages, 0)
	checkResolved(t, a, log)
	dump(t, a, "log", log)
	golden(t, "msglog", log.String())
	if s := BuildMessageLog(a, Default, pages, 1).String(); strings.Contains(s, "aw_r_ot") || !strings.Contains(s, "aw_l_ot") {
		t.Fatalf("last spread: only the previous arrow:\n%s", s)
	}
}

func TestRealDialog(t *testing.T) {
	a := realAssets(t)
	l := BuildDialog(a, Default, "Follow the path to the river and do not look back.")
	if len(l.Cmds) < 2 || l.Cmds[0].Kind != CmdRect {
		t.Fatalf("dialog = %s", l.String())
	}
	checkResolved(t, a, l)
	dump(t, a, "dialog", l)
	box := l.Cmds[0]
	if box.X+box.W/2 != Default.W/2 || box.Y+box.H != Default.H-dialogBottomGap {
		t.Fatalf("dialog box not bottom-centred: %+v", box)
	}
	if len(BuildDialog(a, Default, "").Cmds) != 0 {
		t.Fatal("empty text must draw nothing")
	}
}
