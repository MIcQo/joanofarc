package engine

import (
	"reflect"
	"testing"
	"time"

	"joanofarc/internal/entities"
	"joanofarc/internal/platform"
)

func press(k platform.Key, shift bool) platform.InputSnapshot {
	s := keys()
	s.KeysPressed[k] = true
	s.KeysDown[k] = true
	if shift {
		s.KeysDown[platform.KeyLeftShift] = true
	}
	return s
}

func TestKeyCode(t *testing.T) {
	for _, c := range []struct {
		k     platform.Key
		shift bool
		want  int
	}{{platform.KeyS, false, 's'}, {platform.KeyS, true, 'S'}, {platform.KeyGraveAccent, true, '~'},
		{platform.KeyMinus, true, '_'}, {platform.KeyApostrophe, true, '"'}, {platform.Key5, false, '5'},
		{platform.KeyEqual, false, '='}, {platform.KeyEnter, false, 0x0D}, {platform.KeyHome, false, 0x4700},
		{platform.KeyUp, false, 0x4800}, {platform.KeyBackspace, false, 8}} {
		if got := keyCode(press(c.k, c.shift)); got != c.want {
			t.Errorf("key %v shift %v: %#x, want %#x", c.k, c.shift, got, c.want)
		}
	}
	if keyCode(keys()) != 0 {
		t.Fatal("no press must be 0")
	}
}

// 0x70A370: prefix buffer, reset (dropping the breaking character) on a
// mismatch, case-insensitive; 'S' starts mission 1 only once unlocked and
// only when the rows rest.
func TestMenuUnlockWord(t *testing.T) {
	var d devState
	typeWord := func(s string) (unlocked bool) {
		for _, c := range []byte(s) {
			if _, u := d.menuKey(int(c), false, true); u {
				unlocked = true
			}
		}
		return
	}
	if typeWord("corox") || d.unlocked || len(d.buf) != 0 {
		t.Fatal("a broken prefix must reset the buffer")
	}
	if start, _ := d.menuKey('S', false, true); start {
		t.Fatal("'S' before the unlock goes to the buffer")
	}
	d.buf = d.buf[:0]
	if typeWord("CoRoNaTiOn"); !d.unlocked {
		t.Fatal("case-insensitive word must unlock")
	}
	if start, _ := d.menuKey('s', false, true); start {
		t.Fatal("only 0x53 starts the mission")
	}
	if start, _ := d.menuKey('S', false, false); start {
		t.Fatal("rows moving: no start")
	}
	if start, _ := d.menuKey('S', true, true); !start {
		t.Fatal("unlocked 'S' must start mission 1")
	}
	var e devState
	if start, _ := e.menuKey('S', true, true); !start {
		t.Fatal("with a page open the unlock branch is skipped and 'S' falls through (0x70A370)")
	}
	if _, u := e.menuKey('c', true, true); u || len(e.buf) != 0 {
		t.Fatal("no typing into the buffer while a page is open")
	}
}

func TestParseConsole(t *testing.T) {
	s := func(v string) *string { return &v }
	for _, c := range []struct {
		line string
		ok   bool
		want consoleCmd
	}{
		{"  add_command_point  ", true, consoleCmd{name: "add_command_point"}},
		{"INVINCIBLE 1", true, consoleCmd{name: "invincible", arg1: s("1")}},
		{`invincible 1 "english"`, true, consoleCmd{name: "invincible", arg1: s("1"), arg2: s("english")}},
		{"unit_level_up 5 joan", true, consoleCmd{name: "unit_level_up", arg1: s("5")}},
		{`unit_add_hp 100 "Jean de Metz"`, true, consoleCmd{name: "unit_add_hp", arg1: s("100"), arg2: s("Jean de Metz")}},
		{"unit_level_up", false, consoleCmd{name: "unit_level_up"}},
		{`del_item "sword"`, true, consoleCmd{name: "del_item", arg1: s("sword")}},
		{"del_item sword", false, consoleCmd{name: "del_item"}},
		{`del_item "sword`, false, consoleCmd{name: "del_item"}},
		{"enable_fog_of_war 0", true, consoleCmd{name: "enable_fog_of_war", arg1: s("0")}},
		{"enable_fog_of_war", false, consoleCmd{name: "enable_fog_of_war"}},
		{"bogus 1", false, consoleCmd{name: "bogus"}},
	} {
		got, ok := parseConsole(c.line)
		if ok != c.ok || (ok && !reflect.DeepEqual(got, c.want)) {
			t.Errorf("%q: %+v %v, want %+v %v", c.line, got, ok, c.want, c.ok)
		}
	}
	if consoleAtoi(s(" 12abc")) != 12 || consoleAtoi(s("x")) != 0 || consoleAtoi(nil) != 0 {
		t.Fatal("atoi")
	}
}

// 0x45B8B0 / 0x45BC10 / 0x45BE60: the prompt pauses, takes the whole
// frame, keeps ten history lines and restores the speed on Esc.
func TestPromptKeysAndPause(t *testing.T) {
	e, _ := newTestEngine(t, DefaultConfig())
	e.SetSpeed(2)
	d := &e.dev
	d.unlocked = true
	if e.devInput(press(platform.KeyGraveAccent, true), nil, nil) != true || !d.open || !e.Paused() {
		t.Fatal("'~' must open the prompt and pause")
	}
	if len(d.line) != 0 {
		t.Fatal("'~' is never typed into the field")
	}
	for i := 0; i < 12; i++ {
		for _, c := range []byte("hp") {
			d.promptKey(e, int(c))
		}
		d.promptKey(e, '0'+i%10)
		if _, run := d.promptKey(e, keyCodeEnter); !run {
			t.Fatal("Enter runs the line")
		}
	}
	if len(d.history) != devHistoryMax || d.history[0] != "hp2" || d.history[9] != "hp1" {
		t.Fatalf("history %q", d.history)
	}
	d.promptKey(e, keyCodeUp)
	d.promptKey(e, keyCodeUp)
	if string(d.line) != "hp0" {
		t.Fatalf("Up Up = %q", d.line)
	}
	d.promptKey(e, keyCodeDown)
	d.promptKey(e, keyCodeDown)
	if string(d.line) != "" || d.hist != -1 {
		t.Fatalf("Down past the newest clears: %q %d", d.line, d.hist)
	}
	for i := 0; i < 70; i++ {
		d.promptKey(e, 'a')
	}
	if len(d.line) != devLineMax {
		t.Fatalf("field length %d", len(d.line))
	}
	d.promptKey(e, keyCodeLeft)
	d.promptKey(e, keyCodeBack)
	if len(d.line) != devLineMax-1 || d.caret != devLineMax-2 {
		t.Fatal("backspace at the caret")
	}
	if !e.devInput(press(platform.KeyW, false), nil, nil) {
		t.Fatal("the prompt owns every frame")
	}
	e.devInput(press(platform.KeyEscape, false), nil, nil)
	if d.open || e.Clock.TimeScale != 2 {
		t.Fatalf("Esc closes and restores float(int(speed)): %v %v", d.open, e.Clock.TimeScale)
	}
}

// The frame-rate window (0x58AB10) measures the same rate at any frame
// length.
func TestOverlayFrameRateFrameLengthIndependent(t *testing.T) {
	for _, ms := range []int{2, 33} {
		var d devState
		for i := 0; i < 3000/ms; i++ {
			d.loopFrame(time.Duration(ms) * time.Millisecond)
		}
		want := 1000 / float32(ms)
		if diff := d.ov.fps - want; diff > want*0.05 || diff < -want*0.05 {
			t.Errorf("%d ms frames: fps %v, want ~%v", ms, d.ov.fps, want)
		}
		if d.ov.frameMS != float64(ms) {
			t.Errorf("frame time %v", d.ov.frameMS)
		}
	}
}

func TestOverlayToggles(t *testing.T) {
	e, w := newTestEngine(t, DefaultConfig())
	o := &e.dev.ov
	o.key(e, keyCodeHome, press(platform.KeyHome, false))
	if o.cheat {
		t.Fatal("Home needs super_cheat_mode.sys")
	}
	e.DevFlags.SuperCheatMode = true
	o.key(e, keyCodeHome, press(platform.KeyHome, true))
	if o.cheat {
		t.Fatal("Shift + Home must not toggle")
	}
	o.key(e, keyCodeEquals, press(platform.KeyEqual, false))
	if o.on {
		t.Fatal("'=' needs the cheat byte")
	}
	o.key(e, keyCodeHome, press(platform.KeyHome, false))
	o.key(e, keyCodeEquals, press(platform.KeyEqual, false))
	if !o.cheat || !o.on {
		t.Fatal("Home then '=' shows the overlay")
	}
	o.fps, o.frameMS = 487.5, 2.051
	dev := w.RenderDevice().(*platform.NullRenderDevice)
	o.countTriangles(w)
	dev.Triangles += 12345
	o.countTriangles(w)
	got := o.lines(4296, 1)
	want := map[string]bool{"487.50": true, "2.05": true, "4,296": true, "1.00": true, "12,345": true, "Far clip:": true}
	for _, l := range got {
		delete(want, l.text)
	}
	if len(want) != 0 || got[9].x != 450 || got[9].y != 100 {
		t.Fatalf("overlay lines %+v, missing %v", got, want)
	}
}

// The console executors on the Mission 1 population (needs the game data).
func TestConsoleCommandsOnMission(t *testing.T) {
	e, ps := bootPlay(t, 1, true)
	sc := ps.scriptHost()
	if sc == nil {
		t.Skip("no mission script")
	}
	hero, _ := ps.mp.ents.Units.Get(ps.recno)
	cu := ps.cb.get(int(ps.recno))

	e.runConsole("invincible 1", sc, ps)
	if hero.InvincibilityTimer != devInvincibleOn || cu.invinc != devInvincibleOn {
		t.Fatalf("invincible: %d %d", hero.InvincibilityTimer, cu.invinc)
	}
	e.runConsole("invincible 0", sc, ps)
	if cu.invinc != 0 {
		t.Fatal("invincible 0")
	}

	maxHP := hero.BaseMaxHP
	e.runConsole("unit_add_hp 50", sc, ps)
	if hero.BaseMaxHP != maxHP+50 || cu.maxH != int(hero.BaseMaxHP) || cu.hp != ps.cb.effMaxH(cu) {
		t.Fatalf("unit_add_hp: max %d->%d hp %d", maxHP, hero.BaseMaxHP, cu.hp)
	}
	e.runConsole("unit_add_hp 0", sc, ps) // atoi <= 0: nothing
	if hero.BaseMaxHP != maxHP+50 {
		t.Fatal("non-positive amount must be ignored")
	}
	str := i16At(hero.Raw[:], offStrength)
	maxHP = hero.BaseMaxHP
	e.runConsole("unit_add_str 2000", sc, ps)
	if i16At(hero.Raw[:], offStrength) != 999 || cu.str != 999 || hero.BaseMaxHP < maxHP {
		t.Fatalf("unit_add_str: %d -> %d", str, i16At(hero.Raw[:], offStrength))
	}
	def := hero.Defense
	e.runConsole("unit_add_def 3", sc, ps)
	if hero.Defense != def+3 || cu.def != int(def+3) {
		t.Fatal("unit_add_def")
	}
	ep := hero.MaxEnergy
	e.runConsole("unit_add_ep 5", sc, ps)
	if hero.MaxEnergy != ep+5 || cu.ep != ps.cb.effMaxE(cu) {
		t.Fatal("unit_add_ep")
	}
	lea := hero.Leadership
	e.runConsole("unit_add_lea 1", sc, ps)
	dex := i16At(hero.Raw[:], offDexterity)
	e.runConsole("unit_add_dex 1", sc, ps)
	if hero.Leadership != lea+1 || i16At(hero.Raw[:], offDexterity) != dex+1 {
		t.Fatal("unit_add_lea / dex")
	}

	lvl := entities.UnitLevel(hero)
	e.runConsole("unit_level_up 99", sc, ps) // clamped to 30
	if got := entities.UnitLevel(hero); got <= lvl {
		t.Fatalf("unit_level_up: level %d -> %d", lvl, got)
	}

	ps.cmd.Cur = 1
	e.runConsole("add_command_point", sc, ps)
	if ps.cmd.Cur != ps.cmd.Max {
		t.Fatal("add_command_point must refill to MAX_COM")
	}

	e.runConsole("enable_fog_of_war 0", sc, ps)
	v, ok := sc.State().Vision[10]
	if !ok || v.Kind != "rect" || v.Coords[2] <= 0 {
		t.Fatalf("fog off reveals slot 10: %+v", v)
	}
	e.runConsole("enable_fog_of_war 1", sc, ps)
	if _, ok := sc.State().Vision[10]; ok {
		t.Fatal("fog on clears slot 10")
	}

	// del_item: every live item of that name except at the last recno.
	items := ps.mp.ents.Items
	var recs []int32
	for i := 0; i < 3; i++ {
		recs = append(recs, int32(sc.NewItem(1)))
	}
	last := int32(items.Slots())
	if recs[2] != last {
		t.Fatalf("new items %v, slots %d", recs, last)
	}
	named := []int32{recs[0], recs[1], last}
	for _, rec := range named {
		it, _ := items.Get(rec)
		copy(it.Raw[0x0C:0x4C], append([]byte("Console_Test"), make([]byte, 0x40)...))
	}
	before := items.LiveCount()
	e.runConsole(`del_item "CONSOLE_TEST"`, sc, ps)
	if items.LiveCount() != before-2 || items.IsLive(recs[0]) || items.IsLive(recs[1]) || !items.IsLive(last) {
		t.Fatalf("del_item: %d -> %d", before, items.LiveCount())
	}
}
