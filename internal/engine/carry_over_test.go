package engine

import (
	"encoding/binary"
	"os"
	"reflect"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/ui"
)

func newTestUnitsHost(t *testing.T) *unitsHost {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newUnitsHost(fsys, entities.NewWorldEntities())
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// copyCarried moves only the 0x4C96F0 fields: position, nation, recno and
// action stay the destination's.
func TestCopyCarriedFieldsOnly(t *testing.T) {
	var src, dst entities.Unit
	src.Recno, src.NationID, src.X, src.Y, src.ActionID = 7, 3, 100, 200, 5
	src.XP, src.HP, src.BaseMaxHP = 1234, 50, 300
	binary.LittleEndian.PutUint16(src.Raw[entities.UnitOffLevel:], 6)
	copy(src.Raw[0x3D:], "Joan")
	src.SubPtr4 = [4]byte{1}
	src.SubPtr4Arr = [][8]byte{{1, 0, 2, 0, 1, 0, 1, 0}}
	src.Equipment = entities.NewHeroEquipment()
	src.SyncToRaw()
	dst.Recno, dst.NationID, dst.X, dst.ActionID = 9, 1, -5, 0
	dst.SyncToRaw()
	copyCarried(&dst, &src)
	if dst.Recno != 9 || dst.NationID != 1 || dst.X != -5 || dst.ActionID != 0 {
		t.Fatalf("non-carried fields leaked: recno %d nation %d x %v action %d", dst.Recno, dst.NationID, dst.X, dst.ActionID)
	}
	if dst.XP != 1234 || dst.BaseMaxHP != 300 || entities.UnitLevel(&dst) != 6 || string(dst.Raw[0x3D:0x41]) != "Joan" {
		t.Fatalf("carried fields: xp %d max %d level %d", dst.XP, dst.BaseMaxHP, entities.UnitLevel(&dst))
	}
	if !reflect.DeepEqual(dst.SubPtr4Arr, src.SubPtr4Arr) || dst.Equipment == nil || dst.Equipment == src.Equipment {
		t.Fatal("skills / equipment not deep-copied")
	}
	// The stored snapshot round-trips the same fields.
	hs := heroSnapshot(&src)
	back := heroUnit(&hs)
	if back.XP != 1234 || entities.UnitLevel(&back) != 6 || back.NationID != 0 || back.X != 0 {
		t.Fatalf("snapshot: xp %d level %d nation %d x %v", back.XP, entities.UnitLevel(&back), back.NationID, back.X)
	}
}

// A carried profile without the flag answers 0, as in mission 1.
func TestLoadUnitNeedsFlag(t *testing.T) {
	h := newTestUnitsHost(t)
	c := newCarryOver()
	h.Carry = c
	j := h.AddUnit("JOAN_OF_ARC", "FRENCH")
	u, _ := h.ents.Units.Get(int32(j))
	c.store("JOAN_OF_ARC", heroSnapshot(u))
	if h.LoadUnit("JOAN_OF_ARC", "FRENCH") != 0 {
		t.Fatal("load_unit restored while DAT_00A58F95 is clear")
	}
	c.avail = true
	if h.LoadUnit("JEAN_DE_METZ", "FRENCH") != 0 {
		t.Fatal("a code without an entry must answer 0")
	}
	if r := h.LoadUnit("joan_of_arc", "FRENCH"); r == 0 {
		t.Fatal("stricmp lookup missed")
	}
}

// Headless campaign: Joan levelled, given an item and gold in mission 1 comes
// back in mission 2 through load_unit; Restart keeps the carry, New Campaign
// clears it.
func TestCarryOverMission1To2(t *testing.T) {
	t.Parallel()
	r := newFERig(t)
	eng := r.eng
	r.until("main menu", 20, r.mode(ModeMainMenu))
	r.frames(5)
	r.newGame(1)
	r.until("mission 1", 800, r.mode(ModeMission))
	sc := eng.preview.mission.script
	joan := sc.SearchUnitByCode("JOAN_OF_ARC")
	if joan == 0 {
		t.Fatal("no Joan in mission 1")
	}
	sc.AddExperience(joan, 5000)
	item := 0
	for i, d := range sc.items.Items {
		if d.ItemType == "RED_POTION" || d.ItemClass == "POTION" {
			item = i + 1
			break
		}
	}
	if item == 0 {
		item = 1
	}
	sc.GiveItem(joan, item, 1, 1, false)
	sc.State().Gold = 4321
	ju, _ := sc.ents.Units.Get(int32(joan))
	wantLevel, wantXP := entities.UnitLevel(ju), ju.XP
	wantSkills := append([][8]byte(nil), ju.SubPtr4Arr...)
	wantEq := exportUnit(ju).Equipment
	if wantLevel < 2 || len(wantSkills) == 0 {
		t.Fatalf("setup: level %d, %d skills", wantLevel, len(wantSkills))
	}
	r.frames(3)

	eng.preview.hud.sc.hooks.Next()
	if !eng.fe.carry.avail || eng.fe.carry.find("JOAN_OF_ARC") == nil || eng.fe.carry.prof.Gold != 4321 {
		t.Fatal("NEXT MISSION did not store Joan and the gold")
	}
	check := func(what string) {
		t.Helper()
		sc := eng.preview.mission.script
		if sc.State().Gold != 4321 {
			t.Fatalf("%s: gold %d", what, sc.State().Gold)
		}
		j := sc.SearchUnitByCode("JOAN_OF_ARC")
		u, ok := sc.ents.Units.Get(int32(j))
		if !ok {
			t.Fatalf("%s: no Joan", what)
		}
		if entities.UnitLevel(u) != wantLevel || u.XP != wantXP {
			t.Fatalf("%s: level %d xp %d, want %d %d", what, entities.UnitLevel(u), u.XP, wantLevel, wantXP)
		}
		if !reflect.DeepEqual(u.SubPtr4Arr, wantSkills) {
			t.Fatalf("%s: skills %v, want %v", what, u.SubPtr4Arr, wantSkills)
		}
		if got := exportUnit(u).Equipment; !reflect.DeepEqual(got, wantEq) {
			t.Fatalf("%s: equipment differs", what)
		}
		if u.HP != u.BaseMaxHP || u.NationID == 0 {
			t.Fatalf("%s: HP %d/%d nation %d (load_unit refills, sets the nation)", what, u.HP, u.BaseMaxHP, u.NationID)
		}
	}
	r.until("mission 2", 1200, func() bool { return eng.Modes.Current() == ModeMission && eng.fe.cur == 2 })
	check("mission 2")

	eng.preview.hud.sc.hooks.Restart()
	r.until("loading (restart)", 5, r.mode(ModeScenarioLoad))
	r.until("mission 2 again", 1200, r.mode(ModeMission))
	check("restart")

	eng.preview.hud.sc.hooks.QuitMenu()
	r.until("main menu again", 300, r.mode(ModeMainMenu))
	r.frames(5)
	r.newGame(1)
	r.until("mission 1 again", 800, func() bool { return eng.Modes.Current() == ModeMission && eng.fe.cur == 1 })
	if eng.fe.carry.avail || len(eng.fe.carry.prof.Characters) != 0 || eng.fe.carry.prof.Gold != 100 {
		t.Fatal("New Campaign must clear the profile")
	}
	if eng.preview.mission.script.LoadUnit("JOAN_OF_ARC", "FRENCH") != 0 {
		t.Fatal("load_unit restored after New Campaign")
	}

	// The window close button (WM_CLOSE) starts the quit to Windows fade with
	// the mission frozen; there is no confirm popup (0x4D7EF0, 0x4E5FC0 tail).
	ticks := eng.preview.play.Ticks
	r.frame(platform.InputSnapshot{CloseRequested: true})
	if !eng.CloseConfirm || eng.fe.quit == nil || eng.fe.quit.Kind != ui.QuitToWindows || eng.QuitRequested {
		t.Fatalf("close: confirm %v quit %+v requested %v", eng.CloseConfirm, eng.fe.quit, eng.QuitRequested)
	}
	r.frames(3)
	if eng.preview != nil && eng.preview.play != nil && eng.preview.play.Ticks != ticks {
		t.Fatal("the world kept running after WM_CLOSE")
	}
	r.until("quit", 400, func() bool { return eng.QuitRequested })
}

// set_unit_level goes through the XP award (0x523190 -> 0x5229A0), so the
// level-up loop unlocks the skills of every level passed.
func TestSetLevelUnlocksSkills(t *testing.T) {
	h := newTestUnitsHost(t)
	j := h.AddUnit("JOAN_OF_ARC", "FRENCH")
	before := len(h.skillsOf(j).Entries)
	gained := 0
	h.OnLevelUp = func(u, g int) { gained += g }
	if !h.SetLevel(j, 8) {
		t.Fatal("SetLevel refused")
	}
	u, _ := h.ents.Units.Get(int32(j))
	if entities.UnitLevel(u) != 8 || gained == 0 {
		t.Fatalf("level %d gained %d", entities.UnitLevel(u), gained)
	}
	if r, _ := h.levelTable().Rec(7); int(u.XP) != r.Experience {
		t.Fatalf("xp %d, want rec(7) %d", u.XP, r.Experience)
	}
	if len(h.skillsOf(j).Entries) <= before {
		t.Fatalf("no skill unlocked by SetLevel (%d entries)", before)
	}
	if h.SetLevel(j, 3) {
		t.Fatal("a lower level must not change the unit")
	}
}
