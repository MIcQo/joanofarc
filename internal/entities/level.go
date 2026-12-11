package entities

import (
	"encoding/binary"

	"joanofarc/internal/resources"
)

// Unit record offsets of the level/XP block (i9 Q3).
const (
	UnitOffLevel       = 0x124 // i16 hero level, 1..MaxLevel
	UnitOffComboPoints = 0x12A // i16 available combo points (SKI_POINT)
	UnitOffXPPoints    = 0x12C // i16 available XP points (ATT_POINT)
)

// MaxLevel is the level cap: rec(31) does not exist (the table has 30 rows).
const MaxLevel = 30

// LevelTable is the STD.SET LEVEL table (0x4A4CA0 loads it into 7-byte records
// {i8 level, i32 exp, i8 att, i8 ski} at global 0xA5D868; lookup 0x4A4E60 is a
// linear scan on the level byte). Exp of row L is the cumulative XP at which a
// level-L hero advances to L+1.
type LevelTable struct {
	rows []resources.LevelRow
}

// NewLevelTable wraps the decoded LEVEL rows (STDSet.Level, fixed widths 2/9/2/2).
func NewLevelTable(rows []resources.LevelRow) *LevelTable {
	return &LevelTable{rows: append([]resources.LevelRow(nil), rows...)}
}

// Rec is 0x4A4E60(level): the row of that level number.
func (t *LevelTable) Rec(level int) (resources.LevelRow, bool) {
	if t != nil {
		for _, r := range t.rows {
			if r.Level == level {
				return r, true
			}
		}
	}
	return resources.LevelRow{}, false
}

// Len is the number of rows.
func (t *LevelTable) Len() int {
	if t == nil {
		return 0
	}
	return len(t.rows)
}

// Bounds are the HUD/F1 bar thresholds of a level: prev = rec(level-1).exp (0 at
// level 1), next = rec(level).exp. ok is false at/above the cap or without a row.
func (t *LevelTable) Bounds(level int) (prev, next int, ok bool) {
	r, found := t.Rec(level)
	if !found || level >= MaxLevel {
		return 0, 0, false
	}
	if level > 1 {
		p, _ := t.Rec(level - 1)
		prev = p.Experience
	}
	return prev, r.Experience, true
}

// BarWidth is the bar crop width spriteW*(xp-prev)/(next-prev) with integer
// division (PLVLBAR / EXPBAR); 0 at the cap.
func (t *LevelTable) BarWidth(spriteW, xp, level int) int {
	prev, next, ok := t.Bounds(level)
	if !ok || next <= prev {
		return 0
	}
	return spriteW * (xp - prev) / (next - prev)
}

// LevelUp is 0x522C40, run after every XP add: while xp >= rec(level).exp and
// rec(level+1) exists, level++ and the old level's ATT_POINT / SKI_POINT are
// added to the point pools (+0x12C / +0x12A, shorts). Level 30 never advances;
// XP keeps accumulating. There are no automatic attribute gains, but after the
// loop max HP/EP are recomputed (0x523320 / 0x523700: base + equipment bonus,
// the bonus is not modelled) and current HP and EP are set to the new maxima
// (0x4FE510 / 0x4FE5D0, i10 Q2): a level-up is a full heal. It returns the
// number of levels gained. The skill unlock of 0x523240 (SkillTable.Unlock with the OLD level of each
// step) is applied by the engine host after this returns.
func (t *LevelTable) LevelUp(u *Unit) int {
	gained := t.advance(u)
	if gained > 0 {
		u.refill()
	}
	return gained
}

// advance is the do-while of 0x522C40 (levels and point pools only).
func (t *LevelTable) advance(u *Unit) int {
	gained := 0
	for {
		level := int(int16(binary.LittleEndian.Uint16(u.Raw[UnitOffLevel:])))
		level = max(level, 1) // a freshly spawned record may not have its level set yet
		cur, ok := t.Rec(level)
		if !ok || int(u.XP) < cur.Experience {
			return gained
		}
		if _, ok := t.Rec(level + 1); !ok {
			return gained
		}
		att := int16(binary.LittleEndian.Uint16(u.Raw[UnitOffXPPoints:])) + int16(cur.AttPoint)
		ski := int16(binary.LittleEndian.Uint16(u.Raw[UnitOffComboPoints:])) + int16(cur.SkiPoint)
		binary.LittleEndian.PutUint16(u.Raw[UnitOffLevel:], uint16(level+1))
		binary.LittleEndian.PutUint16(u.Raw[UnitOffXPPoints:], uint16(att))
		binary.LittleEndian.PutUint16(u.Raw[UnitOffComboPoints:], uint16(ski))
		gained++
	}
}

// UnitLevel reads the level field of a unit record.
func UnitLevel(u *Unit) int { return int(int16(binary.LittleEndian.Uint16(u.Raw[UnitOffLevel:]))) }

// UnitXPPoints reads the available XP points (+0x12C).
func UnitXPPoints(u *Unit) int {
	return int(int16(binary.LittleEndian.Uint16(u.Raw[UnitOffXPPoints:])))
}

// UnitComboPoints reads the available combo points (+0x12A).
func UnitComboPoints(u *Unit) int {
	return int(int16(binary.LittleEndian.Uint16(u.Raw[UnitOffComboPoints:])))
}

// refill sets current HP and EP to their maxima (0x4FE510(max) / 0x4FE5D0(max):
// clamp(v, 0, max)) and keeps the raw record in step. The HP mirror +0x139 takes
// the new maximum as well.
func (u *Unit) refill() {
	u.HP, u.MaxHP, u.Energy = u.BaseMaxHP, u.BaseMaxHP, u.MaxEnergy
	binary.LittleEndian.PutUint32(u.Raw[UnitOffHP:], uint32(u.HP))
	binary.LittleEndian.PutUint32(u.Raw[UnitOffMaxHP:], uint32(u.MaxHP))
	binary.LittleEndian.PutUint32(u.Raw[UnitOffEnergy:], uint32(u.Energy))
}

// Recovery item types of the potion quick-use keys (item type +2): Red = HP
// (F3, action 0x13), Blue = EP (F4, action 0x14) [C i10 Q3].
const (
	ItemTypeHPPotion = 0x15
	ItemTypeEPPotion = 0x17
)

// PickRecoveryItem is the selection of 0x43B490 / 0x43B990: among candidates
// (the amount each potion restores, in list order) it returns the index whose
// |amount - missing| is smallest, scanning the list downward with <= so a tie
// goes to the lower index. It returns -1 for an empty list.
func PickRecoveryItem(amounts []int, missing int) int {
	best, bestScore := -1, 0
	for i := len(amounts) - 1; i >= 0; i-- {
		score := amounts[i] - missing
		if score < 0 {
			score = -score
		}
		if best < 0 || score <= bestScore {
			best, bestScore = i, score
		}
	}
	return best
}
