package animation

import (
	"strconv"
	"strings"
)

// actionNames is the action-name -> id table of 0x415820 (i33 7); the id is
// the value stored at unit+0x215.
var actionNames = map[string]int{
	"DEFAULT": 0, "IDLE": 1, "IDLE2": 2, "IDLE3": 3, "IDLE_BAT": 4, "IDLEUP": 5, "IDLEDN": 6, "IDLE_T": 7,
	"JATTBI": 8, "TIPTOE": 9, "WALK": 0xA, "RUN": 0xB, "T_LEFT": 0xC, "T_RIGHT": 0xD, "MOVE_L": 0xE,
	"MOVE_R": 0xF, "MOVE_B": 0x10, "MOVE_FL": 0x11, "MOVE_FR": 0x12, "MOVE_BL": 0x13, "MOVE_BR": 0x14,
	"JUMP_B": 0x15, "JUMP_R": 0x16, "JUMP_L": 0x17, "DOWN": 0x18, "JATTBD": 0x19, "UP": 0x1A, "CHAIN": 0x1B,
	"ATTACK": 0x1C, "JATTACKB": 0x1D, "ENGATK": 0x1E, "ENGATK2": 0x1F, "ENGATK3": 0x20, "ENGATK4": 0x21,
	"DOWNATK": 0x22, "ATTACKED": 0x23, "ATTKED2": 0x24, "ATTKEDR": 0x25, "BATTKED": 0x26, "LATTKED": 0x27,
	"RATTKED": 0x28, "DNATKED": 0x29, "DIE": 0x2A, "GUARD1": 0x2B, "GUARD2": 0x2C, "GUARDR": 0x2D,
	"BACK": 0x2E, "CLIMB": 0x2F, "SHTLOAD": 0x30, "SHTLOADC": 0x31, "SHTLOAD2": 0x32, "SHTOUT": 0x33,
	"SHTOUT2": 0x34, "SHTOUTC": 0x35, "SHTIDLE": 0x36, "SHTIDLEC": 0x37, "SHTOUTH": 0x38, "SHTIDLEH": 0x39,
	"THROW": 0x3A, "THROWN": 0x3B, "STANDUP": 0x3C, "DIZZY": 0x3D, "STOP": 0x3E, "STOP_B": 0x3F,
	"KNOCKDN": 0x40, "KNOCKDN2": 0x41, "KNOCKDN3": 0x42, "H_IDLE": 0x43, "H_WALK": 0x44, "H_BACK": 0x45,
	"H_RUN": 0x46, "H_STOP_B": 0x47, "H_STOP": 0x48, "H_ATTACK": 0x49, "H_HITED": 0x4A, "H_BHITED": 0x4B,
	"H_LHITED": 0x4C, "H_RHITED": 0x4D, "H_DROP": 0x4E, "H_MNT_L": 0x4F, "H_MNT_R": 0x50, "H_DMNT_L": 0x51,
	"H_DMNT_R": 0x52, "RUSH": 0x53, "PUSH": 0x54, "PUSH2": 0x55, "PUSH_L": 0x56, "PUSH_R": 0x57,
	"BATTER_C": 0x58, "C_IDLE_A": 0x59, "C_IDLE_B": 0x5A, "C_DN_AB": 0x5B, "C_DN_AS": 0x5C, "C_DN_BA": 0x5D,
	"C_DN_CA": 0x5E, "C_DN_CB": 0x5F, "C_DN_SC": 0x60, "C_UP_AB": 0x61, "C_UP_AC": 0x62, "C_UP_BA": 0x63,
	"C_UP_BC": 0x64, "C_UP_CS": 0x65, "C_UP_SA": 0x66, "C_DROP": 0x67, "CA_IDLE": 0x68, "CA_RUN": 0x69,
	"CA_WALK": 0x6A,
}

// ActionNames returns the action-name -> id table (read only).
func ActionNames() map[string]int { return actionNames }

// ActionID maps an action name (the MOVEMENT column, 0x415820) to its id.
// The original compares case-sensitively; this accepts any case. ok is false
// for names outside the table.
func ActionID(name string) (int, bool) {
	n := strings.ToUpper(strings.TrimSpace(name))
	if id, ok := actionNames[n]; ok {
		return id, true
	}
	// Any other name containing EXTRA maps to 0x6B + atoi(name + 5) (strstr
	// 0x7B1800); anything else is -1.
	if strings.Contains(n, "EXTRA") {
		v := 0
		if len(n) > 5 {
			v, _ = strconv.Atoi(strings.TrimLeft(n[5:], " "))
		}
		return 0x6B + v, true
	}
	return -1, false
}

func inRange(id, lo, hi int) bool { return id >= lo && id <= hi }

// LoopForAction is the loop flag the clip starter 0x4FF9F0 passes to 0x5ABE30
// for an action id (i40 3.1 [C]): loop for 1, 4, 7, 9..0xD, 0x10, 0x43..0x46,
// 0x54..0x57, 0x59, 0x5A, 0x68..0x6A; every other id (KNOCKDN family, 0x29,
// H_DROP included) does not loop.
func LoopForAction(id int) bool {
	switch {
	case id == 1, id == 4, id == 7, inRange(id, 9, 0xD), id == 0x10,
		inRange(id, 0x43, 0x46), inRange(id, 0x54, 0x57), id == 0x59, id == 0x5A,
		inRange(id, 0x68, 0x6A):
		return true
	}
	return false
}

// BlendForAction is the default blend flag of 0x4FF9F0 for action id given the
// previous action prev (unit+0x219) (i40 3.1 [C]). Weapon-model blends
// (0 for 9..0x10, 0x54..0x57) are not part of this flag.
func BlendForAction(id, prev int) bool {
	switch {
	case id == 1, id == 4, id == 7:
		return !(prev == 0x3A || inRange(prev, 0x4F, 0x52) || prev == 0x65)
	case inRange(id, 9, 0xD), id == 0x10:
		return false
	case inRange(id, 0x43, 0x46), id == 0x59, id == 0x5A, inRange(id, 0x68, 0x6A):
		return !inRange(prev, 0x4F, 0x52)
	case inRange(id, 0x54, 0x57):
		return true
	case inRange(id, 0x4F, 0x52), id == 0x60:
		return false
	}
	return true
}

// IdleStartOffsetMs is the start-time offset of the looping idles (ids 1, 4,
// 7): rand(5) * 200 ms, 0 for the main character (0x4FF9F0), so idle loops of
// a crowd desynchronise. rnd5 is the draw in [0,5).
func IdleStartOffsetMs(rnd5 int, hero bool) int {
	if hero || rnd5 < 0 {
		return 0
	}
	return (rnd5 % 5) * 200
}

// IdleVariant is 0x429EC0: r = rand01; r <= idle2Ch -> IDLE2 (2); r <=
// idle3Ch -> IDLE3 (3); else IDLE (1). Thresholds are absolute (0.2 / 0.4
// give 20 / 20 / 60 %).
func IdleVariant(r, idle2Ch, idle3Ch float32) int {
	switch {
	case r <= idle2Ch:
		return 2
	case r <= idle3Ch:
		return 3
	}
	return 1
}

// LoopsForMovement is LoopForAction for a MOVEMENT name; unknown names do not
// loop.
func LoopsForMovement(movement string) bool {
	id, ok := ActionID(movement)
	return ok && LoopForAction(id)
}
