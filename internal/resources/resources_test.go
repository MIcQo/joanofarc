package resources

import (
	"os"
	"strings"
	"testing"

	"joanofarc/internal/format/dbf"
	"joanofarc/internal/format/res"
	"joanofarc/internal/resources/vfs"
)

func mustMarshalDBF(t *testing.T, tb *dbf.Table) []byte {
	t.Helper()
	b, err := dbf.Marshal(tb)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSTDSetAndActionTableVariants(t *testing.T) {
	animateDBF := mustMarshalDBF(t, &dbf.Table{
		Fields: []dbf.Field{
			{Name: "CODE", Type: 'C', Len: 12},
			{Name: "DBFNAME", Type: 'C', Len: 10},
		},
		Rows: [][]string{
			{"JOAN_OF_ARC", "JOAN"},
			{"ENG_INF", "ELINFANT"},
		},
	})

	// Variant 1: SOUND / SOUND_TIME columns
	joanAct := mustMarshalDBF(t, &dbf.Table{
		Fields: []dbf.Field{
			{Name: "ANIM_CODE", Type: 'C', Len: 12},
			{Name: "DAMAGE", Type: 'N', Len: 5},
			{Name: "BLEND_TIME", Type: 'N', Len: 5},
			{Name: "UPPERFILE", Type: 'C', Len: 16},
			{Name: "UPPERNAME", Type: 'C', Len: 12},
			{Name: "SOUND", Type: 'C', Len: 12},
			{Name: "SOUND_TIME", Type: 'N', Len: 5},
		},
		Rows: [][]string{
			{"F_ATKA", "100", "10", "joan_of_arc", "F_ATKA", "SWING1", "120"},
		},
	})

	// Variant 2: SOUND1 / SOUNDTIME1 columns (S04 §4.2)
	infAct := mustMarshalDBF(t, &dbf.Table{
		Fields: []dbf.Field{
			{Name: "ANIM_CODE", Type: 'C', Len: 12},
			{Name: "DAMAGE", Type: 'N', Len: 5},
			{Name: "SOUND1", Type: 'C', Len: 12},
			{Name: "SOUNDTIME1", Type: 'N', Len: 5},
		},
		Rows: [][]string{
			{"F_ATKA", "80", "HIT2", "90"},
		},
	})

	soundDBF := mustMarshalDBF(t, &dbf.Table{
		Fields: []dbf.Field{
			{Name: "SOUND_CODE", Type: 'C', Len: 12},
			{Name: "WAVE_FILE", Type: 'C', Len: 16},
			{Name: "WF_RANDMAX", Type: 'N', Len: 4},
			{Name: "GAIN", Type: 'N', Len: 6, Decimals: 2},
			{Name: "MIN_DIST", Type: 'N', Len: 6},
			{Name: "MAX_DIST", Type: 'N', Len: 6},
		},
		Rows: [][]string{
			{"SWING1", "SWORD_SWING", "1", "0.85", "100", "1500"},
		},
	})

	upItemDBF := mustMarshalDBF(t, &dbf.Table{
		Fields: []dbf.Field{
			{Name: "TYPE", Type: 'C', Len: 8},
			{Name: "CODE", Type: 'C', Len: 16},
			{Name: "DESC", Type: 'C', Len: 24},
			{Name: "PARA1", Type: 'C', Len: 8},
			{Name: "PARA12", Type: 'C', Len: 8}, // [sic]
			{Name: "COST", Type: 'N', Len: 6},
		},
		Rows: [][]string{
			{"COMBO", "NEW_COMBO_A", "Orléans Strike", "10", "20", "1"},
		},
	})

	stdRaw, err := res.Marshal(res.RES13, []res.RawEntry{
		{Name: "ANIMATE", Payload: animateDBF},
		{Name: "JOAN", Payload: joanAct},
		{Name: "ELINFANT", Payload: infAct},
		{Name: "SOUND", Payload: soundDBF},
		{Name: "UPITEM", Payload: upItemDBF},
	})
	if err != nil {
		t.Fatal(err)
	}

	std, err := ParseSTDSet(stdRaw)
	if err != nil {
		t.Fatalf("ParseSTDSet: %v", err)
	}
	rows1, ok := std.ActionTableByCode("joan_of_arc")
	if !ok || len(rows1) != 1 || rows1[0].Sound1 != "SWING1" || rows1[0].SoundTime1 != 120 || rows1[0].Damage != 100 {
		t.Fatalf("JOAN action table mismatch: ok=%v rows=%+v", ok, rows1)
	}
	rows2, ok := std.ActionTableByCode("ENG_INF")
	if !ok || len(rows2) != 1 || rows2[0].Sound1 != "HIT2" || rows2[0].SoundTime1 != 90 {
		t.Fatalf("ELINFANT action table (SOUND1 variant) mismatch: ok=%v rows=%+v", ok, rows2)
	}
	snd, ok := std.SoundByCode("swing1")
	if !ok || snd.WaveFile != "SWORD_SWING" || snd.Gain != float32(0.85) || snd.MaxDist != 1500 {
		t.Fatalf("SoundByCode mismatch: ok=%v snd=%+v", ok, snd)
	}
	up, ok := std.UpItemByCode("new_combo_a")
	if !ok || up.Desc != "Orléans Strike" || up.Para12 != "20" || up.Cost != 1 {
		t.Fatalf("UpItemByCode mismatch: ok=%v up=%+v", ok, up)
	}
}

func TestInterfacSetAndBanks(t *testing.T) {
	spriteDBF := mustMarshalDBF(t, &dbf.Table{
		Fields: []dbf.Field{
			{Name: "BITMAP", Type: 'C', Len: 12},
			{Name: "TEXTURE", Type: 'C', Len: 16},
			{Name: "SRC_X1", Type: 'N', Len: 5},
			{Name: "SRC_Y1", Type: 'N', Len: 5},
			{Name: "SRC_X2", Type: 'N', Len: 5},
			{Name: "SRC_Y2", Type: 'N', Len: 5},
			{Name: "WIDTH", Type: 'N', Len: 5},
			{Name: "HEIGHT", Type: 'N', Len: 5},
		},
		Rows: [][]string{
			{"HP_BAR", "hud_main.dds", "10", "20", "110", "40", "100", "20"},
		},
	})
	miniDBF := mustMarshalDBF(t, &dbf.Table{
		Fields: []dbf.Field{
			{Name: "BITMAP", Type: 'C', Len: 12},
			{Name: "CODE", Type: 'C', Len: 8},
			{Name: "ZOOM_LEVEL", Type: 'N', Len: 4},
			{Name: "WORLD_X2", Type: 'N', Len: 6},
		},
		Rows: [][]string{
			{"M_S1L1", "S1L1", "1", "16384"},
		},
	})
	ifRaw, err := res.Marshal(res.RES13, []res.RawEntry{
		{Name: "MAINGAME", Payload: spriteDBF},
		{Name: "MINIINFO", Payload: miniDBF},
	})
	if err != nil {
		t.Fatal(err)
	}
	ifSet, err := ParseInterfacSet(ifRaw)
	if err != nil {
		t.Fatalf("ParseInterfacSet: %v", err)
	}
	sp, ok := ifSet.Sprite("maingame", "hp_bar")
	if !ok || sp.Texture != "hud_main.dds" || sp.SrcX2 != 110 || sp.Width != 100 {
		t.Fatalf("Sprite mismatch: ok=%v sp=%+v", ok, sp)
	}
	if len(ifSet.MiniInfo) != 1 || ifSet.MiniInfo[0].WorldX2 != 16384 {
		t.Fatalf("MiniInfo mismatch: %+v", ifSet.MiniInfo)
	}

	// item.res
	itemRaw, err := res.Marshal(res.RES38, []res.RawEntry{
		{
			Name: "JOAN_SWORD",
			Payload: []byte("VERSION 1.0\r\n" +
				"ItemClass : WEAPON\r\n" +
				"ItemType : RIGHT_HAND\r\n" +
				"Damage : 45\r\n" +
				"AttachBoneName : bip01 R Hand\r\n" +
				"CanSell : 1\r\n" +
				"END\r\n"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	items, err := ParseItems(itemRaw)
	if err != nil {
		t.Fatalf("ParseItems: %v", err)
	}
	it, ok := items.ByCode("joan_sword")
	if !ok || it.Damage != 45 || it.AttachBoneName != "bip01 R Hand" || !it.CanSell || items.IDByCode("JOAN_SWORD") != 1 {
		t.Fatalf("Item mismatch: ok=%v it=%+v", ok, it)
	}

	// unit.res
	unitRaw, err := res.Marshal(res.RES38, []res.RawEntry{
		{
			Name: "JOAN_OF_ARC",
			Payload: []byte("VERSION 1.0\r\n" +
				"WalkSpeed : 3\r\n" +
				"RunSpeed : 5\r\n" +
				"CylinderRadius : 15\r\n"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	units, err := ParseUnits(unitRaw)
	if err != nil {
		t.Fatalf("ParseUnits: %v", err)
	}
	u, ok := units.ByCode("JOAN_OF_ARC")
	if !ok || u.WalkSpeed != 3 || u.RunSpeed != 5 || u.CylinderRadius != 15 {
		t.Fatalf("Unit mismatch: ok=%v u=%+v", ok, u)
	}

	// animscr.res
	animRaw, err := res.Marshal(res.RES38, []res.RawEntry{
		{
			Name: "JOAN_A",
			Payload: []byte("VERSION 1.0\r\n" +
				"Code : JOAN_A\r\n" +
				"StartTime : 150\r\n" +
				"EndTime : 350\r\n" +
				"Range : 95.5\r\n" +
				"StartHorizontalAngle : -45\r\n" +
				"EndHorizontalAngle : 45\r\n" +
				"END\r\n"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	animScr, err := ParseAnimScripts(animRaw)
	if err != nil {
		t.Fatalf("ParseAnimScripts: %v", err)
	}
	as, ok := animScr.ByCode("JOAN_A")
	if !ok || as.StartTime != 150 || as.EndTime != 350 || as.Range != float32(95.5) || as.StartHorizontalAngle != -45 {
		t.Fatalf("AnimScript mismatch: ok=%v as=%+v", ok, as)
	}

	// scenario_01.scr
	step, err := ParseScenarioStep([]byte("" +
		"code : S1\r\n" +
		"StepNo : 1\r\n" +
		"WorldFileName : map\\scenario1\\S1L1w.wor\r\n" +
		"ScriptFileName : script\\scenario\\S1L1.sce\r\n"))
	if err != nil {
		t.Fatalf("ParseScenarioStep: %v", err)
	}
	if step.Code != "S1" || step.StepNo != 1 || step.WorldFileName != `map\scenario1\S1L1w.wor` {
		t.Fatalf("ScenarioStep mismatch: %+v", step)
	}
}

// TestLoadAllCataloguesFromInstall is the T1 M4 acceptance test verifying every
// catalogue loads cleanly from JOA_DATA_DIR and GAMEPLAY.RES effective values
// match S09 §1. Skips when JOA_DATA_DIR is not set.
func TestLoadAllCataloguesFromInstall(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 catalogue test")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}

	std, err := LoadSTDSet(fsys)
	if err != nil {
		t.Fatalf("LoadSTDSet: %v", err)
	}
	if len(std.RawTables) != 140 {
		t.Errorf("STD.SET table count = %d, want 140", len(std.RawTables))
	}
	if len(std.Sound) != 505 {
		t.Errorf("SOUND rows = %d, want 505", len(std.Sound))
	}
	if len(std.Music) != 42 {
		t.Errorf("MUSIC rows = %d, want 42", len(std.Music))
	}

	ifSet, err := LoadInterfacSet(fsys)
	if err != nil {
		t.Fatalf("LoadInterfacSet: %v", err)
	}
	if len(ifSet.RawTables) != 81 {
		t.Errorf("INTERFAC.SET table count = %d, want 81", len(ifSet.RawTables))
	}

	gp, err := LoadGameplay(fsys, false)
	if err != nil {
		t.Fatalf("LoadGameplay: %v", err)
	}
	if gp.DefRat != 0 || gp.DexDam != 1 || gp.StrDam != 3 {
		t.Errorf("GAMEPLAY.RES parity values: DEF_RAT=%v DEX_DAM=%v STR_DAM=%v, want 0, 1, 3",
			gp.DefRat, gp.DexDam, gp.StrDam)
	}

	if _, err := LoadItems(fsys); err != nil {
		t.Errorf("LoadItems: %v", err)
	}
	if _, err := LoadUnits(fsys); err != nil {
		t.Errorf("LoadUnits: %v", err)
	}
	if _, err := LoadAnimScripts(fsys); err != nil {
		t.Errorf("LoadAnimScripts: %v", err)
	}
	if _, err := LoadScenarioStep(fsys, "scenario/scenario_01.scr"); err != nil {
		t.Errorf("LoadScenarioStep(scenario_01.scr): %v", err)
	}
}

func TestAsciiFoldLessAndWaveKey(t *testing.T) {
	// '_' (0x5F) sorts after digits and before letters once folded to lower case.
	if !asciiFoldLess("HIT_MACE", "HIT_MACE10") || !asciiFoldLess("HIT_MACE10", "HIT_MACE2") || !asciiFoldLess("hit_mace9", "HIT_MACEa") {
		t.Fatal("comparator order wrong")
	}
	if got := (SoundRow{WaveFile: "HitMaceMan5"}).WaveKey(); got != "HITMACEMAN5" {
		t.Fatalf("WaveKey = %q", got)
	}
}

func TestSoundVariantFromInstall(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	std, err := LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	base, ok := std.SoundByCode("HIT_MACE")
	if !ok || base.ID != 98 || base.WFRandMax != 12 {
		t.Fatalf("HIT_MACE = %+v", base)
	}
	want := []string{"HIT_MACE", "HIT_MACE10", "HIT_MACE11", "HIT_MACE12", "HIT_MACE2", "HIT_MACE3", "HIT_MACE4", "HIT_MACE5", "HIT_MACE6", "HIT_MACE7", "HIT_MACE8", "HIT_MACE9"}
	for u, code := range want {
		v, ok := std.SoundVariant(base.ID, int16(u))
		if !ok || !strings.EqualFold(v.SoundCode, code) {
			t.Errorf("unit %d: got %q want %s", u, v.SoundCode, code)
		}
	}
	if v, _ := std.SoundVariant(base.ID, 13); !strings.EqualFold(v.SoundCode, "HIT_MACE10") {
		t.Errorf("unit 13 wraps to %q", v.SoundCode)
	}
	if h, _ := std.SoundByCode("HIT_H"); h.ID != 89 || h.WFRandMax != 5 {
		t.Errorf("HIT_H = %+v", h)
	}
}

// TestMorphRowsOnePerModel: 0x4B18D0 (l.90-113) appends every MORPH row whose
// MODEL_NAME matches (stricmp); the port keeps one row per model, which is
// the same only while no shipped model has two rows.
func TestMorphRowsOnePerModel(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	std, err := LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, r := range std.Morph {
		k := strings.ToLower(strings.TrimSpace(r.ModelName))
		if seen[k] {
			t.Fatalf("model %q has two MORPH rows; the port must keep both", k)
		}
		seen[k] = true
	}
	if len(seen) == 0 {
		t.Fatal("no MORPH rows")
	}
}
