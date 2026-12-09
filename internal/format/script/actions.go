package script

import (
	"strconv"
	"strings"
)

// Built-in ids with parse-time name resolution (g1 Q4.4).
const (
	IDGiveOrder    = 0x143
	IDStopAllOrder = 0x144
	IDGetCurrOrder = 0x145
	IDGiveTask     = 0x146
	IDGiveTeamTask = 0x147
)

var orderNames = map[string]int{
	"COMBO_ATTACK": 1, "SHOOT": 2, "JUMP": 3, "BLOCK": 4, "MOVE": 5, "SHIFT": 6,
	"MOVE_TO_TARGET": 7, "MOVE_TO_RELATIVE_TARGET": 8, "MOVE_ON_TRACK": 9, "TURN": 10,
	"IDLE": 11, "APPROACH_ENEMY": 12, "APPROACH_ITEM": 13, "APPROACH_PLACE": 14,
	"FOLLOW_FORMATION": 15, "FOLLOW_UNIT": 16, "GATE_OPEN": 17, "RECRUIT_TROOP": 18,
	"DOWN_ATTACK": 19, "ENERGY_ATTACK": 20, "RUSH_ATTACK": 21, "SPECIAL_MOVEMENT": 22,
}

var taskNames = map[string]int{
	"ATTACK_PLACE": 1, "ATTACK_UNIT": 2, "RECRUIT_TROOP": 3, "HELP_TROOP": 4, "FLEE": 5,
	"DEFEND_PLACE": 6, "IDLE": 7, "TOWER_ATTACK": 8, "SCOUT": 9, "FOLLOW_UNIT": 10,
	"RETREAT": 11, "RTS_MOVE_TO": 12, "RTS_ATTACK_UNIT": 13, "APPROACH_PLACE": 14,
	"LARGE_WEAPON_PUSH": 15, "RTS_ATTACK_ITEM": 17, "DEFEND_UNIT": 18,
}

// OrderID resolves a give_order name (0x4BBBC0 compares with 0x7C07B0, which
// folds case); unknown is 0.
func OrderID(name string) int { return orderNames[strings.ToUpper(name)] }

// TaskID resolves a give_task/give_team_task name (0x4E4610). Every compare
// uses 0x7C07B0, which is case-insensitive (i8 5.2), so "none"/"Idle" work: a name
// containing SPECIAL gives 100 + atoi(name+7), so SPECIAL1..5 are 101..105.
// Unknown names give 0.
func TaskID(name string) int {
	if id, ok := taskNames[strings.ToUpper(name)]; ok {
		return id
	}
	u := strings.ToUpper(name)
	if i := strings.Index(u, "SPECIAL"); i >= 0 {
		return 100 + atoiPrefix(name[7:])
	}
	return 0
}

// atoiPrefix is C atoi: optional sign, leading digits, 0 otherwise.
func atoiPrefix(s string) int {
	s = strings.TrimLeft(s, " \t\n\r")
	end := 0
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || end == 0 && (s[end] == '-' || s[end] == '+')) {
		end++
	}
	n, err := strconv.Atoi(s[:end])
	if err != nil {
		return 0
	}
	return n
}

var builtinByName = func() map[string]*Builtin {
	m := make(map[string]*Builtin, len(Builtins))
	for i := range Builtins {
		m[Builtins[i].Name] = &Builtins[i]
	}
	return m
}()

// Lookup finds a built-in by name; the call parser's lookup (0x661E10) uses
// 0x7C07B0, which folds case.
func Lookup(name string) (*Builtin, bool) {
	b, ok := builtinByName[name]
	if !ok {
		b, ok = builtinByName[strings.ToLower(name)]
	}
	return b, ok
}

// ByID returns the built-in with the given id (1..407).
func ByID(id int) (*Builtin, bool) {
	if id < 1 || id > len(builtinByID) {
		return nil, false
	}
	return builtinByID[id-1], true
}

var builtinByID = func() []*Builtin {
	m := make([]*Builtin, len(Builtins))
	for i := range Builtins {
		m[Builtins[i].ID-1] = &Builtins[i]
	}
	return m
}()
