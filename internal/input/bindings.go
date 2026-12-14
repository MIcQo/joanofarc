package input

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"joanofarc/internal/resources"
)

// Action is a game action a binding triggers (one per DEFAULTK row that
// carries keys).
type Action int

const (
	ActNone Action = iota
	ActCenterCamera
	ActMoveForward
	ActMoveBack
	ActStrafeLeft
	ActStrafeRight
	ActTurnLeft
	ActTurnRight
	ActWalk
	ActDefend
	ActLightAttack
	ActHeavyAttack
	ActEnergyAttack
	ActJump
	ActInteract
	ActRangeToggle
	ActUseHPItem
	ActUseEPItem
	ActRTSToggle
	ActSwitchCharacter
	ActHero1 // Joan of Arc
	ActHero2 // Jean de Metz
	ActHero3 // La Hire
	ActHero4 // Duke of Alençon
	ActHero5 // Bastard of Orléans
	ActHero6 // Arthur de Richemont
	ActHero7 // Charles VII
	ActHero8 // Guillaume de Flavy (no default key)
	ActMainMenu
	ActCharacterDetails
	ActSaveMenu
	ActLoadMenu
	ActOptionsMenu
	ActMissionBrief
	ActMessageLog
	ActCloseMessage
	ActHPBars
	ActZoomMinimap
	ActObjectives
	ActZoomIn
	ActZoomOut
	ActRotateCW
	ActRotateCCW
	ActQuickSave
	ActQuickLoad
	ActCaptureScreen
	actionCount
)

var actionNames = [...]string{
	"NONE", "CENTER_CAMERA", "MOVE_FORWARD", "MOVE_BACK", "STRAFE_LEFT", "STRAFE_RIGHT",
	"TURN_LEFT", "TURN_RIGHT", "WALK", "DEFEND", "LIGHT_ATTACK", "HEAVY_ATTACK", "ENERGY_ATTACK",
	"JUMP", "INTERACT", "RANGE_TOGGLE", "USE_HP_ITEM", "USE_EP_ITEM", "RTS_TOGGLE",
	"SWITCH_CHARACTER", "HERO_1", "HERO_2", "HERO_3", "HERO_4", "HERO_5", "HERO_6", "HERO_7",
	"HERO_8", "MAIN_MENU", "CHARACTER_DETAILS", "SAVE_MENU", "LOAD_MENU", "OPTIONS_MENU",
	"MISSION_BRIEF", "MESSAGE_LOG", "CLOSE_MESSAGE", "HP_BARS", "ZOOM_MINIMAP", "OBJECTIVES",
	"ZOOM_IN", "ZOOM_OUT", "ROTATE_CW", "ROTATE_CCW", "QUICK_SAVE", "QUICK_LOAD", "CAPTURE_SCREEN",
}

// String returns the action's stable name (used in joa.toml).
func (a Action) String() string {
	if a >= 0 && int(a) < len(actionNames) {
		return actionNames[a]
	}
	return "ACTION_" + strconv.Itoa(int(a))
}

// ActionByName parses a stable action name.
func ActionByName(s string) (Action, bool) {
	s = strings.ToUpper(strings.TrimSpace(s))
	for i, n := range actionNames {
		if n == s && i != 0 {
			return Action(i), true
		}
	}
	return ActNone, false
}

// defaultKLabels maps DEFAULTK KEY_ACTION texts to actions. Heading rows
// ("Movement Keys", "Menus", …) and rows without keys ("Chain", "Combo
// Window") map to nothing.
var defaultKLabels = map[string]Action{
	"CENTER CAMERA ON MAIN CHARACTER": ActCenterCamera,
	"MOVE FORWARD":                    ActMoveForward,
	"MOVE BACK":                       ActMoveBack,
	"STRAFE LEFT":                     ActStrafeLeft,
	"STRAFE RIGHT":                    ActStrafeRight,
	"TURN LEFT":                       ActTurnLeft,
	"TURN RIGHT":                      ActTurnRight,
	"WALK":                            ActWalk,
	"DEFEND":                          ActDefend,
	"LIGHT ATTACK":                    ActLightAttack,
	"HEAVY ATTACK":                    ActHeavyAttack,
	"ENERGY ATTACK":                   ActEnergyAttack,
	"JUMP":                            ActJump,
	"INTERACT":                        ActInteract,
	"RANGE MODE TOGGLE":               ActRangeToggle,
	"USE HP RECOVERY ITEM":            ActUseHPItem,
	"USE EP RECOVERY ITEM":            ActUseEPItem,
	"ACTION/RTS MODE TOGGLE":          ActRTSToggle,
	"SWITCH CHARACTER":                ActSwitchCharacter,
	"SWITCH TO JOAN OF ARC":           ActHero1,
	"SWITCH TO JEAN DE METZ":          ActHero2,
	"SWITCH TO LA HIRE":               ActHero3,
	"SWITCH TO THE DUKE OF ALENCON":   ActHero4,
	"COMMAND THE BASTARD OF ORLÉANS":  ActHero5,
	"COMMAND SIR ARTHUR DE RICHEMONT": ActHero6,
	"COMMAND KING CHARLES VII":        ActHero7,
	"COMMAND GUILLAUME DE FLAVY":      ActHero8,
	"MAIN GAME MENU":                  ActMainMenu,
	"VIEW CHARACTER DETAILS":          ActCharacterDetails,
	"SAVE GAME MENU":                  ActSaveMenu,
	"LOAD GAME MENU":                  ActLoadMenu,
	"OPTIONS MENU":                    ActOptionsMenu,
	"MISSION BRIEF":                   ActMissionBrief,
	"MESSAGE LOG":                     ActMessageLog,
	"CLOSE ATTENTION MESSAGE":         ActCloseMessage,
	"SHOW HIT POINT BAR":              ActHPBars,
	"ZOOM MINIMAP":                    ActZoomMinimap,
	"IN GAME OBJECTIVE":               ActObjectives,
	"ZOOM CAMERA IN":                  ActZoomIn,
	"ZOOM CAMERA OUT":                 ActZoomOut,
	"ROTATE CAMERA CLOCKWISE":         ActRotateCW,
	"ROTATE CAMERA COUNTERCLOCKWISE":  ActRotateCCW,
	"QUICK SAVE":                      ActQuickSave,
	"QUICK LOAD":                      ActQuickLoad,
	"CAPTURE SCREEN":                  ActCaptureScreen,
}

// Scheme is one of the three DEFAULTK control schemes.
type Scheme int

const (
	SchemeK   Scheme = iota // keyboard: arrows move and turn
	SchemeJ                 // joypad buttons + keyboard hotkeys
	SchemeFPS               // keyboard + mouse: WASD, mouse look, mouse attacks
	schemeCount
)

var schemeNames = [...]string{"K", "J", "FPS"}

func (s Scheme) String() string {
	if s >= 0 && s < schemeCount {
		return schemeNames[s]
	}
	return "?"
}

// SchemeByName parses "K", "J" or "FPS" (case-insensitive).
func SchemeByName(n string) (Scheme, bool) {
	for i, s := range schemeNames {
		if strings.EqualFold(strings.TrimSpace(n), s) {
			return Scheme(i), true
		}
	}
	return SchemeK, false
}

// Binding is one physical input that triggers an action.
type Binding struct {
	Device Device
	Code   int // scancode, joypad button (1-based) or mouse button (1 left, 2 right, 3 middle)
}

func (b Binding) String() string {
	dev := map[Device]string{DeviceKeyboard: "key", DeviceJoypad: "pad", DeviceMouse: "mouse"}[b.Device]
	return fmt.Sprintf("%s:%X", dev, b.Code)
}

// ParseBinding parses "key:1E", "pad:4" or "mouse:1".
func ParseBinding(s string) (Binding, error) {
	dev, code, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok {
		return Binding{}, fmt.Errorf("input: binding %q: want device:code", s)
	}
	v, err := strconv.ParseUint(code, 16, 16)
	if err != nil {
		return Binding{}, fmt.Errorf("input: binding %q: %w", s, err)
	}
	b := Binding{Code: int(v)}
	switch strings.ToLower(dev) {
	case "key":
		b.Device = DeviceKeyboard
	case "pad":
		b.Device = DeviceJoypad
	case "mouse":
		b.Device = DeviceMouse
	default:
		return Binding{}, fmt.Errorf("input: binding %q: unknown device %q", s, dev)
	}
	return b, nil
}

// Bindings holds the bindings of all three schemes.
type Bindings struct {
	m [schemeCount]map[Action][]Binding
	// defaults keeps the DEFAULTK state for Overrides and Reset.
	defaults [schemeCount]map[Action][]Binding
}

func newBindings() *Bindings {
	b := &Bindings{}
	for s := range b.m {
		b.m[s] = map[Action][]Binding{}
		b.defaults[s] = map[Action][]Binding{}
	}
	return b
}

func hexCode(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 16)
	if err != nil || v == 0 {
		return 0, false
	}
	return int(v), true
}

// FromDefaultK builds the default bindings from STD.SET DEFAULTK. Per row:
// K_KEY is the keyboard scheme's scancode; J_KEY a keyboard hotkey and
// J_JOYPAD a joypad button for the joypad scheme; FPS_KEY a scancode and
// FPS_MOUSE a mouse button for the mouse scheme (0 or empty = none). The
// returned list names rows that carry keys but no known action.
func FromDefaultK(rows []resources.DefaultKeyRow) (*Bindings, []string) {
	b := newBindings()
	var unknown []string
	for _, r := range rows {
		label := strings.ToUpper(strings.Join(strings.Fields(r.KeyAction), " "))
		act, ok := defaultKLabels[label]
		if !ok {
			act, ok = defaultKLabels[strings.ReplaceAll(label, "É", "E")]
		}
		has := strings.TrimSpace(r.KKey+r.JKey+r.JJoypad+r.FPSKey+r.FPSMouse) != ""
		if !ok {
			if has && hasNonZero(r) {
				unknown = append(unknown, r.KeyAction)
			}
			continue
		}
		add := func(s Scheme, d Device, field string) {
			if c, ok := hexCode(field); ok {
				b.defaults[s][act] = append(b.defaults[s][act], Binding{d, c})
			}
		}
		add(SchemeK, DeviceKeyboard, r.KKey)
		add(SchemeJ, DeviceKeyboard, r.JKey)
		add(SchemeJ, DeviceJoypad, r.JJoypad)
		add(SchemeFPS, DeviceKeyboard, r.FPSKey)
		add(SchemeFPS, DeviceMouse, r.FPSMouse)
	}
	b.Reset()
	return b, unknown
}

func hasNonZero(r resources.DefaultKeyRow) bool {
	for _, f := range []string{r.KKey, r.JKey, r.JJoypad, r.FPSKey, r.FPSMouse} {
		if _, ok := hexCode(f); ok {
			return true
		}
	}
	return false
}

// Reset restores every scheme to its DEFAULTK bindings.
func (b *Bindings) Reset() {
	for s := range b.m {
		b.m[s] = map[Action][]Binding{}
		for a, bs := range b.defaults[s] {
			b.m[s][a] = append([]Binding(nil), bs...)
		}
	}
}

// Get returns the bindings of action a in scheme s.
func (b *Bindings) Get(s Scheme, a Action) []Binding { return b.m[s][a] }

// ActionFor returns the lowest-numbered action bound to binding in scheme s
// (actions are scanned in ascending id order, so the result does not depend
// on map iteration). The shipped DEFAULTK binds no input to two actions of
// one scheme; Set keeps it that way. Press edges use ActionsFor.
func (b *Bindings) ActionFor(s Scheme, bind Binding) (Action, bool) {
	for a := Action(1); a < actionCount; a++ {
		for _, x := range b.m[s][a] {
			if x == bind {
				return a, true
			}
		}
	}
	return ActNone, false
}

// ActionsFor returns every action bound to binding in scheme s, in ascending
// id order. The original has no reverse lookup: the press test 0x4CB820(dev,
// id) reads the key, joypad and mouse fields of DEFAULTK row id itself
// (0x30-byte rows at +0x24 key, +0x22 / +0x28 joypad and J key, +0x2C / +0x23
// FPS key and mouse), so an input bound to two rows presses both actions.
func (b *Bindings) ActionsFor(s Scheme, bind Binding) []Action {
	var out []Action
	for a := Action(1); a < actionCount; a++ {
		for _, x := range b.m[s][a] {
			if x == bind {
				out = append(out, a)
				break
			}
		}
	}
	return out
}

// Set remaps action a in scheme s to the single binding bind. A binding can
// trigger only one action per scheme: if another action had it, that action
// loses it and its name is returned [H: the original remap UI's conflict
// handling was not traced].
func (b *Bindings) Set(s Scheme, a Action, bind Binding) (displaced Action) {
	if prev, ok := b.ActionFor(s, bind); ok && prev != a {
		out := b.m[s][prev][:0]
		for _, x := range b.m[s][prev] {
			if x != bind {
				out = append(out, x)
			}
		}
		b.m[s][prev] = out
		displaced = prev
	}
	// Keep bindings of other devices (a joypad button and a hotkey can coexist).
	keep := b.m[s][a][:0]
	for _, x := range b.m[s][a] {
		if x.Device != bind.Device {
			keep = append(keep, x)
		}
	}
	b.m[s][a] = append(keep, bind)
	return displaced
}

// Overrides lists the bindings that differ from DEFAULTK as
// "SCHEME.ACTION=dev:code[,dev:code]" lines ("SCHEME.ACTION=" = unbound),
// sorted for stable output.
func (b *Bindings) Overrides() []string {
	var out []string
	for s := range b.m {
		seen := map[Action]bool{}
		for a := range b.m[s] {
			seen[a] = true
		}
		for a := range b.defaults[s] {
			seen[a] = true
		}
		for a := range seen {
			if equalBindings(b.m[s][a], b.defaults[s][a]) {
				continue
			}
			var parts []string
			for _, x := range b.m[s][a] {
				parts = append(parts, x.String())
			}
			out = append(out, fmt.Sprintf("%s.%s=%s", Scheme(s), a, strings.Join(parts, ",")))
		}
	}
	sort.Strings(out)
	return out
}

func equalBindings(a, b []Binding) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ApplyOverrides applies lines produced by Overrides.
func (b *Bindings) ApplyOverrides(lines []string) error {
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		key, val, ok := strings.Cut(ln, "=")
		if !ok {
			return fmt.Errorf("input: override %q: want SCHEME.ACTION=bindings", ln)
		}
		sn, an, ok := strings.Cut(key, ".")
		if !ok {
			return fmt.Errorf("input: override %q: want SCHEME.ACTION", ln)
		}
		s, ok1 := SchemeByName(sn)
		a, ok2 := ActionByName(an)
		if !ok1 || !ok2 {
			return fmt.Errorf("input: override %q: unknown scheme or action", ln)
		}
		var bs []Binding
		for _, part := range strings.Split(val, ",") {
			if strings.TrimSpace(part) == "" {
				continue
			}
			bind, err := ParseBinding(part)
			if err != nil {
				return err
			}
			bs = append(bs, bind)
		}
		b.m[s][a] = bs
	}
	return nil
}
