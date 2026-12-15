package engine

import (
	"strconv"
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/script"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
)

// Developer console of the release executable [C: docs/ghidra/i33 §4,
// i36 §3.13, i40 §6.3; dq 0x70A370, 0x52F930, 0x45B8B0, 0x45B930, 0x45BC10,
// 0x45BE60, 0x454560, 0x454C80 and its executors].
//
//   - Unlock: on the main menu (0x70A370), with neither the options page
//     (0xA4FEF8 +0x122) nor the save menu (0xA411D0 +0x4B05) open and the
//     flag still clear, every typed character 0x41..0x7A is appended to a
//     buffer; when the buffer stops being a case-insensitive prefix of
//     "coronation" it is cleared (the character that broke it is dropped);
//     a full match sets DAT_00A59A6C (no other writer, not saved) and plays
//     OBJECTIVE_ADD.
//   - When that branch is not taken (flag set, a page open, or another
//     character) and the rows rest (+0x341E == 0) with no difficulty choice
//     pending (+0x3419..+0x341C), 'S' (0x53) starts mission 1 as a new game
//     (0x70D670, 0x41CC80(1,1,0), mode 12) without the profile reset and
//     difficulty store of the New Campaign path (0x70ACB0 l.440-460).
//   - In a mission (0x52F930 l.40), with the flag set, '~' (0x7E) opens the
//     prompt (0x45B8B0): pause through the shared DAT_00A500D2 / D0 pair.
//     While open, 0x45BC10 takes the whole input frame: Esc closes (0x45B930,
//     the saved speed comes back as float(int)), Enter stores the line in the
//     ten-entry history (0x45BE60: the oldest drops when full), runs it
//     (0x454560) and clears the field; Up / Down walk the history; any other
//     key resets the history cursor. The text box (0x62DD10) inserts
//     0x20..0xFF except '~', at most 63 characters (buffer 0x40).

// devState is the console unlock, prompt and debug overlay state.
type devState struct {
	unlocked bool   // DAT_00A59A6C
	buf      []byte // main menu +0x342E, length +0x344E

	open    bool     // prompt +0
	fogOff  bool     // DAT_00A4F3AE: toggle_fog_of_war state (no other reader or writer)
	line    []byte   // the text field (prompt +0x290, 0x40 bytes)
	caret   int      // text box caret +0x87
	history []string // prompt +0x10, ten 0x40-byte entries, count +8
	hist    int      // history cursor +0xC (-1 none)
	saved   int32    // DAT_00A500D0: the speed as ftol'd at the open
	holds   bool     // this prompt cleared DAT_00A500D2

	ov overlayState // debug_overlay.go

	gp      *resources.GameplayConfig // GAMEPLAY.RES for STR_HP, loaded once
	gpTried bool
}

const (
	devUnlockWord   = "coronation"
	devHistoryMax   = 10 // 0x45BE60: count < 10
	devLineMax      = 63 // 0x45B590 passes a 0x40 buffer; 0x62DD10 refuses len == max-1
	keyCodeEnter    = 0x0D
	keyCodeEsc      = 0x1B
	keyCodeBack     = 0x08
	keyCodeUp       = 0x4800
	keyCodeDown     = 0x5000
	keyCodeLeft     = 0x4B00
	keyCodeRight    = 0x4D00
	keyCodeDelete   = 0x5300
	keyCodeHome     = 0x4700
	keyCodeTilde    = 0x7E
	keyCodeEquals   = 0x3D
	keyCodeStartM1  = 0x53 // 'S'
	devInvincibleOn = 999999999
)

// shiftedChars maps punctuation keys to their unshifted / shifted ASCII
// (US layout, the WM_CHAR codes DAT_00A51D5E carries).
var shiftedChars = map[platform.Key][2]byte{
	platform.KeyMinus: {'-', '_'}, platform.KeyEqual: {'=', '+'}, platform.KeyApostrophe: {'\'', '"'},
	platform.KeyGraveAccent: {'`', '~'}, platform.KeyComma: {',', '<'}, platform.KeyPeriod: {'.', '>'},
	platform.KeySlash: {'/', '?'}, platform.KeySemicolon: {';', ':'}, platform.KeyLeftBracket: {'[', '{'},
	platform.KeyRightBracket: {']', '}'}, platform.KeyBackslash: {'\\', '|'},
}

var shiftedDigits = [10]byte{')', '!', '@', '#', '$', '%', '^', '&', '*', '('}

// keyCode is the frame's key event as the original's DAT_00A51D5E: the ASCII
// character of a typed key (Shift applied), the control characters of Enter,
// Esc and Backspace, or DIK<<8 for the navigation keys; 0 without a press.
func keyCode(in platform.InputSnapshot) int {
	shift := in.KeysDown[platform.KeyLeftShift] || in.KeysDown[platform.KeyRightShift]
	pick := func(p [2]byte) int {
		if shift {
			return int(p[1])
		}
		return int(p[0])
	}
	for k := platform.KeyA; k <= platform.KeyZ; k++ {
		if in.IsKeyPressed(k) {
			return pick([2]byte{byte('a' + k - platform.KeyA), byte('A' + k - platform.KeyA)})
		}
	}
	for k := platform.Key0; k <= platform.Key9; k++ {
		if in.IsKeyPressed(k) {
			return pick([2]byte{byte('0' + k - platform.Key0), shiftedDigits[k-platform.Key0]})
		}
	}
	for k, p := range shiftedChars {
		if in.IsKeyPressed(k) {
			return pick(p)
		}
	}
	for _, c := range [...]struct {
		k    platform.Key
		code int
	}{{platform.KeySpace, ' '}, {platform.KeyEnter, keyCodeEnter}, {platform.KeyEscape, keyCodeEsc},
		{platform.KeyBackspace, keyCodeBack}, {platform.KeyUp, keyCodeUp}, {platform.KeyDown, keyCodeDown},
		{platform.KeyLeft, keyCodeLeft}, {platform.KeyRight, keyCodeRight}, {platform.KeyDelete, keyCodeDelete},
		{platform.KeyHome, keyCodeHome}} {
		if in.IsKeyPressed(c.k) {
			return c.code
		}
	}
	return 0
}

// menuKey is the cheat part of the main menu handler 0x70A370 for one key
// code; pageOpen is the options / save menu test, rest the rows-at-rest and
// no-difficulty-pending test. It reports whether mission 1 must start.
func (d *devState) menuKey(code int, pageOpen, rest bool) (startMission1 bool, unlockedNow bool) {
	if !pageOpen && !d.unlocked && code > 0x40 && code < 0x7B {
		d.buf = append(d.buf, byte(code))
		if len(d.buf) > len(devUnlockWord) || !strings.EqualFold(devUnlockWord[:len(d.buf)], string(d.buf)) {
			d.buf = d.buf[:0]
		}
		if strings.EqualFold(devUnlockWord, string(d.buf)) {
			d.unlocked, d.buf = true, d.buf[:0]
			return false, true
		}
		return false, false
	}
	return rest && code == keyCodeStartM1, false
}

// devMenuInput runs menuKey on the main menu's input frame.
func (mm *menuMode) devMenuInput(in platform.InputSnapshot) {
	e := mm.fe.e
	start, unlocked := e.dev.menuKey(keyCode(in), mm.page != ui.PageNone, mm.m != nil && mm.m.CheatRest())
	if unlocked {
		e.Audio.playCode("OBJECTIVE_ADD")
	}
	if start {
		mm.fe.requestLoad(1, ui.LoadKindNew, nil) // 0x41CC80(1, 1, 0) + mode 12
	}
}

// devInput is the console part of the in-mission input 0x52F930: it reports
// whether the frame belongs to the prompt (the rest of the input step is
// skipped, as 0x45BC10 returning 1 does).
func (e *Engine) devInput(in platform.InputSnapshot, sc *missionScript, ps *playSession) bool {
	code := keyCode(in)
	d := &e.dev
	if d.unlocked && code == keyCodeTilde && !d.open {
		d.openPrompt(e)
	}
	if d.open {
		if line, run := d.promptKey(e, code); run {
			e.runConsole(line, sc, ps)
		}
		return true
	}
	d.ov.key(e, code, in)
	return false
}

// openPrompt is 0x45B8B0.
func (d *devState) openPrompt(e *Engine) {
	d.open, d.hist = true, -1
	if !e.Paused() { // DAT_00A500D2 != 0: nothing else paused
		d.saved, d.holds = int32(e.Clock.TimeScale), true
		e.SetSpeed(0)
	}
}

// closePrompt is 0x45B930.
func (d *devState) closePrompt(e *Engine) {
	d.open = false
	if d.holds {
		d.holds = false
		e.SetSpeed(float32(d.saved))
	}
}

// promptKey is 0x45BC10 with the text box 0x62DD10 for one key code; it
// returns the line to run on Enter.
func (d *devState) promptKey(e *Engine, code int) (string, bool) {
	switch {
	case code == 0:
		return "", false
	case code == keyCodeEsc:
		d.closePrompt(e)
		return "", false
	case code == keyCodeEnter:
		line := string(d.line)
		if len(d.history) < devHistoryMax {
			d.history = append(d.history, line)
		} else {
			copy(d.history, d.history[1:])
			d.history[devHistoryMax-1] = line
		}
		d.line, d.caret, d.hist = d.line[:0], 0, -1
		return line, true
	case code == keyCodeUp:
		switch {
		case d.hist < 0:
			// With an empty history the original copies from before the ring
			// (index -1); the port leaves the field as it is.
			d.hist = len(d.history) - 1
			if d.hist >= 0 {
				d.setLine(d.history[d.hist])
			}
		case d.hist >= 1:
			d.hist--
			d.setLine(d.history[d.hist])
		}
		return "", false
	case code == keyCodeDown:
		switch {
		case d.hist >= 0 && d.hist < len(d.history)-1:
			d.hist++
			d.setLine(d.history[d.hist])
		case d.hist == len(d.history)-1:
			d.hist = -1
			d.setLine("")
		}
		return "", false
	}
	d.edit(code)
	d.hist = -1
	return "", false
}

func (d *devState) setLine(s string) {
	d.line = append(d.line[:0], s...)
	d.caret = len(d.line)
}

// edit is the text box key handling 0x62DD10.
func (d *devState) edit(code int) {
	switch {
	case code >= 0x20 && code < 0x100:
		if len(d.line) == devLineMax || code == keyCodeTilde {
			return
		}
		d.line = append(d.line, 0)
		copy(d.line[d.caret+1:], d.line[d.caret:])
		d.line[d.caret] = byte(code)
		d.caret++
	case code == keyCodeBack:
		if d.caret > 0 {
			d.line = append(d.line[:d.caret-1], d.line[d.caret:]...)
			d.caret--
		}
	case code == keyCodeDelete:
		if d.caret < len(d.line) {
			d.line = append(d.line[:d.caret], d.line[d.caret+1:]...)
		}
	case code == keyCodeLeft:
		d.caret = max(d.caret-1, 0)
	case code == keyCodeRight:
		d.caret = min(d.caret+1, len(d.line))
	}
}

// consoleCmd is one parsed prompt line (0x454560): the command word and up
// to two arguments; a nil argument is the executor's NULL.
type consoleCmd struct {
	name       string
	arg1, arg2 *string
}

// argWord is 0x4542F0: the token from off up to the next space; next is
// the index of that space (or the end), 0 when nothing is there.
func argWord(s string, off int) (string, int) {
	if off >= len(s) {
		return "", 0
	}
	t := s[off:]
	if i := strings.IndexByte(t, ' '); i >= 0 {
		return t[:i], off + i
	}
	return t, off + len(t)
}

// argQuoted is 0x4543C0: a "quoted" string at off; next is the index after
// the closing quote, 0 when off holds no complete quoted string.
func argQuoted(s string, off int) (string, int) {
	if off >= len(s) {
		return "", 0
	}
	t := s[off:]
	if len(t) < 2 || t[0] != '"' {
		return "", 0
	}
	if i := strings.IndexByte(t[1:], '"'); i >= 0 {
		return t[1 : 1+i], off + 2 + i
	}
	return "", 0
}

// skipSpaces is 0x4544C0: the index of the first non-space at or after off,
// 0 when none.
func skipSpaces(s string, off int) int {
	for i := off; i < len(s); i++ {
		if s[i] != ' ' {
			return i
		}
	}
	return 0
}

// parseConsole is 0x454560. It returns ok = false when the line runs nothing.
func parseConsole(line string) (consoleCmd, bool) {
	s := strings.TrimRight(strings.TrimLeft(line, " "), " ") // 0x58F680, 0x58F610
	name := s
	if i := strings.IndexByte(s, ' '); i >= 0 {
		name = s[:i]
	}
	rest := strings.TrimLeft(s[len(name):], " ")
	is := func(ns ...string) bool {
		for _, n := range ns {
			if strings.EqualFold(name, n) { // 0x7C07B0 is stricmp
				return true
			}
		}
		return false
	}
	c := consoleCmd{name: strings.ToLower(name)}
	one := func(v string) *string { return &v }
	switch {
	case is("ep", "hp", "add_command_point", "toggle_fog_of_war"):
		return c, true
	case is("kill_team", "kill_unit_recno", "objective_finish", "enable_fog_of_war"):
		v, n := argWord(rest, 0)
		if n == 0 {
			return c, false
		}
		c.arg1 = one(v)
		return c, true
	case is("kill_all", "kill_unit_in_place", "capture_place", "del_item", "kill_unit"):
		v, n := argQuoted(rest, 0)
		if n == 0 {
			return c, false
		}
		c.arg1 = one(v)
		return c, true
	case is("unit_level_up", "unit_add_all_att", "unit_add_strength", "unit_add_hp", "unit_add_ep", "unit_add_str",
		"unit_add_def", "unit_add_dex", "unit_add_lea", "unit_add_gold", "invincible"):
		v, n := argWord(rest, 0)
		if n == 0 {
			return c, false
		}
		c.arg1 = one(v)
		if n = skipSpaces(rest, n); n != 0 {
			if w, m := argQuoted(rest, n); m != 0 {
				c.arg2 = one(w)
			}
		}
		return c, true
	case is("unit_add_item"):
		v, n := argQuoted(rest, 0)
		if n == 0 {
			return c, false
		}
		c.arg1 = one(v)
		if n = skipSpaces(rest, n); n != 0 {
			if w, m := argWord(rest, n); m != 0 {
				c.arg2 = one(w)
			}
		}
		return c, true
	}
	return c, false
}

// atoi is the CRT atoi of the executors (0x7B15CB).
func consoleAtoi(s *string) int {
	if s == nil {
		return 0
	}
	t := strings.TrimLeft(*s, " \t")
	end := 0
	if end < len(t) && (t[end] == '-' || t[end] == '+') {
		end++
	}
	for end < len(t) && t[end] >= '0' && t[end] <= '9' {
		end++
	}
	v, _ := strconv.ParseInt(t[:end], 10, 32)
	return int(v)
}

// runConsole parses and runs a prompt line (0x45BF30 -> 0x454560 ->
// 0x454C80, every command of the dispatcher).
func (e *Engine) runConsole(line string, sc *missionScript, ps *playSession) {
	c, ok := parseConsole(line)
	if !ok || ps == nil {
		return
	}
	cs := &consoleExec{e: e, sc: sc, ps: ps}
	pos := consoleAtoi(c.arg1) > 0 // the executor's atoi(arg) > 0 gate
	switch c.name {
	case "invincible":
		cs.invincible(c.arg1, c.arg2)
	case "unit_level_up":
		if pos {
			cs.levelUp(consoleAtoi(c.arg1), c.arg2)
		}
	case "unit_add_hp", "unit_add_ep", "unit_add_str", "unit_add_def", "unit_add_dex", "unit_add_lea":
		if pos {
			cs.addStat(c.name, consoleAtoi(c.arg1), c.arg2)
		}
	case "add_command_point":
		ps.cmd.Refill() // 0x456960: DAT_00A5B9F0 = MAX_COM
	case "enable_fog_of_war":
		cs.fog(c.arg1)
	case "del_item":
		cs.delItem(*c.arg1)
	case "ep":
		cs.refill(false) // 0x455550
	case "hp":
		cs.refill(true) // 0x4555C0
	case "toggle_fog_of_war":
		cs.toggleFog() // 0x456A40
	case "unit_add_all_att":
		if pos {
			n := consoleAtoi(c.arg1)
			for _, st := range [...]string{"unit_add_hp", "unit_add_ep", "unit_add_str", "unit_add_def", "unit_add_dex", "unit_add_lea"} {
				cs.addStat(st, n, c.arg2) // 0x455D90: the six executors in this order
			}
		}
	case "unit_add_gold":
		if pos {
			cs.addGold(consoleAtoi(c.arg1)) // 0x4566A0
		}
	case "kill_all":
		cs.killAll(*c.arg1) // 0x455340
	case "kill_team":
		if pos {
			cs.killTeam(consoleAtoi(c.arg1)) // 0x4557E0
		}
	case "kill_unit_in_place":
		cs.killInPlace(*c.arg1) // 0x4558F0
	case "kill_unit":
		if rec, u := cs.target(c.arg1); u != nil {
			cs.kill(rec, true) // 0x455A60: 0x51FDD0 name lookup
		}
	case "kill_unit_recno":
		if pos {
			cs.kill(int32(consoleAtoi(c.arg1)), true) // 0x455B30
		}
	case "objective_finish":
		if pos {
			cs.objectiveFinish(consoleAtoi(c.arg1)) // 0x455C00
		}
	case "unit_add_item":
		// 0x454C80: a present level word must be atoi > 0.
		if c.arg2 == nil || consoleAtoi(c.arg2) > 0 {
			cs.addItem(*c.arg1, c.arg2) // 0x456780
		}
	case "capture_place":
		cs.capturePlace(*c.arg1) // 0x456AE0
	}
}

type consoleExec struct {
	e  *Engine
	sc *missionScript
	ps *playSession
}

// target resolves the executors' unit: the controlled hero (DAT_00A5B9E8)
// without a name, else 0x51FDD0 (highest recno whose name +0x3D matches);
// nil when the record is not valid (0x428B70).
func (c *consoleExec) target(name *string) (int32, *entities.Unit) {
	if c.ps.mp == nil || c.ps.mp.ents == nil {
		return 0, nil
	}
	ents := c.ps.mp.ents
	if name == nil {
		u, ok := ents.Units.Get(c.ps.recno)
		if !ok {
			return 0, nil
		}
		return c.ps.recno, u
	}
	u := mapUnitByName(ents, *name)
	if u == nil {
		return 0, nil
	}
	for rec := int32(ents.Units.Slots()); rec > 0; rec-- {
		if v, ok := ents.Units.Get(rec); ok && v == u {
			return rec, u
		}
	}
	return 0, nil
}

// sync copies the record's stats into the combat unit, which owns them
// during play (combatSim.syncRecord writes them back every tick).
func (c *consoleExec) sync(rec int32, u *entities.Unit) {
	if c.ps.cb == nil {
		return
	}
	if cu := c.ps.cb.get(int(rec)); cu != nil {
		c.ps.cb.refreshStats(cu)
		cu.hp, cu.ep, cu.invinc = int(u.HP), int(u.Energy), u.InvincibilityTimer
	}
}

// invincible is 0x455630: arg "1" sets +0x1DD to 999999999, "0" to 0
// (first character only), for the hero or every valid unit whose nation
// +2 is the named nation (0x4B91A0 / 0x4B67E0), recnos descending.
func (c *consoleExec) invincible(arg, nation *string) {
	if arg == nil || *arg == "" || ((*arg)[0] != '1' && (*arg)[0] != '0') {
		return
	}
	v := int32(0)
	if (*arg)[0] == '1' {
		v = devInvincibleOn
	}
	set := func(rec int32, u *entities.Unit) {
		u.InvincibilityTimer = v
		c.sync(rec, u)
	}
	if nation == nil {
		if rec, u := c.target(nil); u != nil {
			set(rec, u)
		}
		return
	}
	if c.ps.mp == nil || c.ps.mp.ents == nil || c.sc == nil {
		return
	}
	id := c.sc.NationID(*nation)
	ents := c.ps.mp.ents
	for rec := int32(ents.Units.Slots()); rec > 0; rec-- {
		if u, ok := ents.Units.Get(rec); ok && int(u.NationID) == id {
			set(rec, u)
		}
	}
}

// levelUp is 0x455CC0: 0x523190(clamp(n, 1, 30)) on the unit.
func (c *consoleExec) levelUp(n int, name *string) {
	rec, u := c.target(name)
	if u == nil || c.sc == nil {
		return
	}
	c.sc.SetLevel(int(rec), min(max(n, 1), 30))
	c.sync(rec, u)
}

// addStat runs unit_add_hp (0x455E30), _ep (0x455F50), _str (0x4561D0),
// _def (0x456330), _dex (0x456480) and _lea (0x456590): only when the
// stat is below its cap + 1 (HP 10000, others 1000); n is capped (9999 /
// 999) and the result clamped to 1..cap. HP and EP raise the maximum
// (0x45B720 / 0x45BBA0: a raise also adds the delta to the current value)
// and then refill the current value to it (0x4FE510 / 0x4FE5D0, clamped to
// the effective maximum). Strength also raises max HP by n * STR_HP
// (0x45B720(clamp(maxHP + n*STR_HP, 1, 9999))); defence computes the same
// with DEF_HP and discards it.
func (c *consoleExec) addStat(cmd string, n int, name *string) {
	rec, u := c.target(name)
	if u == nil {
		return
	}
	clamp := func(v, hi int) int { return min(max(v, 1), hi) }
	switch cmd {
	case "unit_add_hp":
		if u.BaseMaxHP >= 10000 {
			return
		}
		c.setMaxHP(rec, u, clamp(int(u.BaseMaxHP)+min(n, 9999), 9999))
		c.setHP(rec, u, int(u.BaseMaxHP))
	case "unit_add_ep":
		if u.MaxEnergy >= 1000 {
			return
		}
		c.setMaxEP(rec, u, clamp(int(u.MaxEnergy)+min(n, 999), 999))
		c.setEP(rec, u, int(u.MaxEnergy))
	case "unit_add_str", "unit_add_dex":
		off := offStrength
		if cmd == "unit_add_dex" {
			off = offDexterity
		}
		cur := i16At(u.Raw[:], off)
		if cur >= 1000 {
			return
		}
		n = min(n, 999)
		putU16(u.Raw[:], off, uint16(clamp(cur+n, 999)))
		if cmd == "unit_add_str" {
			c.setMaxHP(rec, u, clamp(int(u.BaseMaxHP)+n*c.unitKey("STR_HP"), 9999))
		}
	case "unit_add_def":
		if u.Defense >= 1000 {
			return
		}
		u.Defense = int16(clamp(int(u.Defense)+min(n, 999), 999))
	case "unit_add_lea":
		if u.Leadership >= 1000 {
			return
		}
		u.Leadership = int16(clamp(int(u.Leadership)+min(n, 999), 999))
	}
	u.SyncToRaw()
	c.sync(rec, u)
}

// unitKey is a GAMEPLAY.RES {UNIT} integer (atoi) such as STR_HP.
func (c *consoleExec) unitKey(k string) int {
	if c.e.FS == nil {
		return 0
	}
	d := &c.e.dev
	if d.gp == nil && !d.gpTried {
		d.gpTried = true
		d.gp, _ = resources.LoadGameplay(c.e.FS, false)
	}
	if d.gp == nil {
		return 0
	}
	return atoi(d.gp.Raw[k])
}

// setMaxHP is 0x45B720.
func (c *consoleExec) setMaxHP(rec int32, u *entities.Unit, v int) {
	if old := int(u.BaseMaxHP); old < v {
		u.BaseMaxHP = int32(v)
		c.setHP(rec, u, int(u.HP)+v-old)
		return
	}
	u.BaseMaxHP = int32(v)
}

// setHP is 0x4FE510: clamp to [0, effective max HP (0x523320)].
func (c *consoleExec) setHP(rec int32, u *entities.Unit, v int) {
	eff := int(u.BaseMaxHP)
	if c.ps.cb != nil {
		if cu := c.ps.cb.get(int(rec)); cu != nil {
			cu.maxH = int(u.BaseMaxHP)
			eff = c.ps.cb.effMaxH(cu)
		}
	}
	u.HP = int32(min(max(v, 0), eff))
}

// setMaxEP is 0x45BBA0.
func (c *consoleExec) setMaxEP(rec int32, u *entities.Unit, v int) {
	if old := int(u.MaxEnergy); old < v {
		u.MaxEnergy = int32(v)
		c.setEP(rec, u, int(u.Energy)+v-old)
		return
	}
	u.MaxEnergy = int32(v)
}

// setEP is 0x4FE5D0: clamp to [0, effective max EP (0x523700)].
func (c *consoleExec) setEP(rec int32, u *entities.Unit, v int) {
	eff := int(u.MaxEnergy)
	if c.ps.cb != nil {
		if cu := c.ps.cb.get(int(rec)); cu != nil {
			cu.maxE = int(u.MaxEnergy)
			eff = c.ps.cb.effMaxE(cu)
		}
	}
	u.Energy = int32(min(max(v, 0), eff))
}

// fog is 0x456990: an argument of 0 reveals the world bounding box (world
// +0x48: 0, 0 .. CreateGrid << 11) as minimap vision slot 10 (0x7196E0);
// anything else clears slot 10 (0x7198D0). The parser always passes the
// integer argument.
func (c *consoleExec) fog(arg *string) {
	if arg != nil && consoleAtoi(arg) == 0 {
		c.revealWorld()
		return
	}
	c.clearReveal()
}

// toggleFog is 0x456A40: with DAT_00A4F3AE clear it is set and slot 10 is
// cleared (0x7198D0(10)); with it set it is cleared and the world box is
// revealed as slot 10 (0x7196E0(10, ftol min x, min y, max x, max y), dis
// 0x456A71..0x456A9C: the same box words as 0x456990).
func (c *consoleExec) toggleFog() {
	d := &c.e.dev
	if !d.fogOff {
		d.fogOff = true
		c.clearReveal()
		return
	}
	d.fogOff = false
	c.revealWorld()
}

// revealWorld is 0x7196E0(10, world +0x48 box).
func (c *consoleExec) revealWorld() {
	if c.sc == nil {
		return
	}
	var w, h float64
	if mp := c.ps.mp; mp != nil && mp.world != nil && mp.world.Def != nil {
		w, h = float64(mp.world.Def.GridX<<worldGridShift), float64(mp.world.Def.GridY<<worldGridShift)
	}
	c.sc.State().Vision[10] = script.VisionArea{Kind: "rect", Coords: []float64{0, 0, w, h}}
}

// clearReveal is 0x7198D0(10).
func (c *consoleExec) clearReveal() {
	if c.sc != nil {
		delete(c.sc.State().Vision, 10)
	}
}

// refill is "hp" 0x4555C0 (0x4FE510(0x523320()): HP to the effective
// maximum) and "ep" 0x455550 (0x4FE5D0(0x523700()): EP to the effective
// maximum) on the controlled hero DAT_00A5B9E8 when it is valid (0x428B70).
func (c *consoleExec) refill(hp bool) {
	rec, u := c.target(nil)
	if u == nil {
		return
	}
	if hp {
		c.setHP(rec, u, 1<<30) // clamped to the effective maximum
	} else {
		c.setEP(rec, u, 1<<30)
	}
	u.SyncToRaw()
	c.sync(rec, u)
}

// addGold is 0x4566A0 (the optional unit name is looked up through
// 0x51FDD0 and not used): with gold DAT_00A596C4 below 100000000, n is
// capped to 99999999 and added when the sum stays below 100000000 or the
// gold is already above 99999998 (the original's test, which lets gold
// 99999999 grow past the cap); otherwise gold becomes 99999999.
func (c *consoleExec) addGold(n int) {
	if c.sc == nil || n <= 0 {
		return
	}
	ws := c.sc.State()
	if ws.Gold >= 100000000 {
		return
	}
	n = min(n, 99999999)
	if ws.Gold+n < 100000000 || ws.Gold > 99999998 {
		ws.Gold += n
		return
	}
	ws.Gold = 99999999
}

// kill is the kill block shared by the kill executors (0x455340, 0x4557E0,
// 0x4558F0, 0x455A60, 0x455B30): a valid (0x428B70) unit that is not dead
// (0x42D0E0) and, when trig is set, whose type mask +0x11C has
// TRIGGER_ATTACK (bit 0) gets +0x120 = 0, HP 0 (0x4FE510(0)) and the kill
// handler 0x7C6240 with the controlled hero DAT_00A5B9E8 as the killer.
func (c *consoleExec) kill(rec int32, trig bool) {
	cb := c.ps.cb
	if cb == nil || rec <= 0 {
		return
	}
	cu := cb.get(int(rec))
	if cu == nil || !cb.alive(cu) || (trig && cb.trigMask(cu)&uint32(resources.TriggerAttack) == 0) {
		return
	}
	cu.flag, cu.hp = 0, 0
	cb.syncRecord(cu)
	if cb.onDeath(cu, cb.get(int(c.ps.recno))) {
		cb.die(cu)
	}
}

// eachUnit visits the valid unit records from the highest recno down to 1
// (0x417AD0 count, 0x428B70, 0x41B3C0).
func (c *consoleExec) eachUnit(fn func(rec int32, u *entities.Unit)) {
	if c.ps.mp == nil || c.ps.mp.ents == nil {
		return
	}
	units := c.ps.mp.ents.Units
	for rec := int32(units.Slots()); rec > 0; rec-- {
		if u, ok := units.Get(rec); ok {
			fn(rec, u)
		}
	}
}

// killAll is 0x455340: "others" (stricmp) kills every unit whose nation +2
// is neither the "english" nor the "french" nation (0x4B91A0 / 0x4B67E0),
// without the TRIGGER_ATTACK test; any other name kills the units of that
// nation that have TRIGGER_ATTACK, and an unknown nation (id 0) kills
// nothing.
func (c *consoleExec) killAll(name string) {
	if c.sc == nil {
		return
	}
	id := c.sc.NationID(name)
	en, fr := c.sc.NationID("english"), c.sc.NationID("french")
	others := strings.EqualFold(name, "others")
	if !others && id == 0 {
		return
	}
	c.eachUnit(func(rec int32, u *entities.Unit) {
		n := int(u.NationID)
		switch {
		case others && n != en && n != fr:
			c.kill(rec, false)
		case !others && n == id:
			c.kill(rec, true)
		}
	})
}

// killTeam is 0x4557E0: every unit whose team id +0x31 equals n.
func (c *consoleExec) killTeam(n int) {
	c.eachUnit(func(rec int32, u *entities.Unit) {
		if int(rdI16(u.Raw[:], unitOffGroupID)) == n {
			c.kill(rec, true)
		}
	})
}

// killInPlace is 0x4558F0: the first place (0x4C54A0, ascending) whose name
// +5 matches (stricmp); every unit whose position +0xE lies in the place
// box +0x3A (0x60D5F0, inclusive) and whose nation +2 differs from the
// controlled hero's is killed.
func (c *consoleExec) killInPlace(name string) {
	if c.ps.mp == nil || c.ps.mp.ents == nil {
		return
	}
	place := c.placeByName(name)
	if place == nil {
		return
	}
	hero, _ := c.ps.mp.ents.Units.Get(c.ps.recno)
	c.eachUnit(func(rec int32, u *entities.Unit) {
		p := [3]float32{u.X, u.Y, u.Z}
		if cu := c.ps.cb.get(int(rec)); cu != nil && (cu.hero || cu.act != nil) {
			p = c.ps.cb.pos(cu)
		}
		for i := 0; i < 3; i++ {
			if p[i] < rdF32(place.Raw[:], 0x3A+4*i) || p[i] > rdF32(place.Raw[:], 0x46+4*i) {
				return
			}
		}
		if hero != nil && u.NationID == hero.NationID {
			return
		}
		c.kill(rec, true)
	})
}

// placeByName is 0x4C54A0: the first live place, ascending, whose name +5
// equals name case-insensitively (0x456AE0 walks the place list 0xA484D0
// the same way, dis 0x456AFE..0x456B2E).
func (c *consoleExec) placeByName(name string) *entities.Place {
	places := c.ps.mp.ents.Places
	for rec := int32(1); rec <= int32(places.Slots()); rec++ {
		if p, ok := places.Get(rec); ok && strings.EqualFold(cString(p.Raw[0x05:0x45]), name) {
			return p
		}
	}
	return nil
}

// capturePlace is 0x456AE0: the first valid place (0x456CA0) whose name +5
// matches gets captured +0x1CE = 1 (get_place_captured reads it).
func (c *consoleExec) capturePlace(name string) {
	if c.ps.mp == nil || c.ps.mp.ents == nil {
		return
	}
	if p := c.placeByName(name); p != nil {
		putU32(p.Raw[:], 0x1CE, 1)
	}
}

// objectiveFinish is 0x455C00: objective n (1-based, n <= count
// DAT_00A59299) gets its finish state +0x09 (0xA592A4 + (n-1)*0x1A) set to
// 1; then, when every objective's state is 1 (also with no objectives), the
// mission result DAT_00A59298 becomes 1 (won).
func (c *consoleExec) objectiveFinish(n int) {
	if c.sc == nil {
		return
	}
	ws := c.sc.State()
	if n <= ws.EndCount {
		ws.EndCond[n-1].Finish = 1
	}
	for i := 0; i < ws.EndCount; i++ {
		if ws.EndCond[i].Finish != 1 {
			return
		}
	}
	ws.Result = 1
}

// addItem is 0x456780: with the controlled hero valid, the item type named
// code (0x4A36C0, case-insensitive) is made as a world item (0x49EA90, which
// the routine never places or deletes; nothing happens when it fails) and
// added to the hero (0x495F40 on the hero's equipment +0x1C1) with the
// type's Quantity +0x2A and level clamp(MinLevel + atoi(level) - 1, MinLevel,
// MaxLevel) (0x590AA0; MinLevel +0x36 without a level word).
func (c *consoleExec) addItem(code string, level *string) {
	rec, u := c.target(nil)
	if u == nil || c.sc == nil || c.sc.items == nil {
		return
	}
	id := c.sc.ItemTypeID(code)
	if id <= 0 || c.sc.NewItem(id) <= 0 {
		return
	}
	info := c.sc.ItemTypeInfo(id)
	lv := info.MinLevel
	if level != nil {
		lv = consoleAtoi(level) - 1 + info.MinLevel
	}
	lv = min(max(lv, info.MinLevel), info.MaxLevel)
	c.ps.addToUnit(int(rec), id, lv, c.sc.items.Items[id-1].Quantity)
}

// delItem is 0x456B90: every live item of recno 1..count-1 (the last recno
// is never examined) whose name +0x0C matches case-insensitively is deleted
// (0x5EB590 drops its model, 0x49F370 the record).
func (c *consoleExec) delItem(name string) {
	if c.sc == nil || c.ps.mp == nil || c.ps.mp.ents == nil {
		return
	}
	items := c.ps.mp.ents.Items
	for rec := int32(1); rec < int32(items.Slots()); rec++ {
		it, ok := items.Get(rec)
		if !ok || !strings.EqualFold(cString(it.Raw[0x0C:0x4C]), name) {
			continue
		}
		c.sc.DeleteItem(int(rec))
		delete(c.sc.floor, rec)
	}
}
