package entities

import (
	"strings"

	"joanofarc/internal/resources"
)

// SkillEntry is one 8-byte entry of the global player skill table (0x531360):
// {i16 item, i16 slots, i16 taken, i16 learned} [C i24 s1].
type SkillEntry struct{ Item, Slots, Taken, Learned int }

// UpRow is one resolved row of a per-type UPGRADE list: level and UPITEM index.
// Item 0 = the CODE is absent from UPITEM (JUMP_ATTACK_B, HORSE_ATTACK_B) and
// means "no such upgrade": it is skipped and never learnable [S].
type UpRow struct{ Level, Item int }

// SkillTable is the player-wide skill table, not per hero.
type SkillTable struct{ Entries []SkillEntry }

// ResolveUpRows maps UPGRADE rows to UPITEM indices (1-based position, 0 when
// absent; case-insensitive as 0x531B20). [H: the original index is the UPITEM
// +2 value, only its identity matters here.]
func ResolveUpRows(std *resources.STDSet, rows []resources.UpgradeRow) []UpRow {
	idx := map[string]int{}
	if std != nil {
		for i, it := range std.UpItem {
			k := strings.ToUpper(strings.TrimSpace(it.Code))
			if _, dup := idx[k]; !dup {
				idx[k] = i + 1
			}
		}
	}
	out := make([]UpRow, len(rows))
	for i, r := range rows {
		out[i] = UpRow{Level: r.Level, Item: idx[strings.ToUpper(strings.TrimSpace(r.Code))]}
	}
	return out
}

func (t *SkillTable) find(item int) *SkillEntry {
	for i := range t.Entries {
		if t.Entries[i].Item == item {
			return &t.Entries[i]
		}
	}
	return nil
}

// AddSlot is 0x5313D0: an existing entry gets slots++, otherwise {item,1,0,1}
// is appended. Item 0 is ignored.
func (t *SkillTable) AddSlot(item int) {
	if item == 0 {
		return
	}
	if e := t.find(item); e != nil {
		e.Slots++
		return
	}
	t.Entries = append(t.Entries, SkillEntry{Item: item, Slots: 1, Learned: 1})
}

// Unlock is 0x523240(L): every row of the list at level L becomes purchasable.
func (t *SkillTable) Unlock(level int, rows []UpRow) {
	for _, r := range rows {
		if r.Level == level {
			t.AddSlot(r.Item)
		}
	}
}

// AutoTake is the unit-creation loop (0x531520/0x5315A0): taken++ while below slots.
func (t *SkillTable) AutoTake() {
	for i := range t.Entries {
		if e := &t.Entries[i]; e.Taken < e.Slots {
			e.Taken++
		}
	}
}

// Buy is 0x50D640 case 8: learned++ (the caller pays one combo point).
func (t *SkillTable) Buy(item int) bool {
	if e := t.find(item); e != nil {
		e.Learned++
		return true
	}
	return false
}

// Value is 0x50D3D0: valid only when taken == slots; returns learned.
func (t *SkillTable) Value(item int) (int, bool) {
	if e := t.find(item); e != nil && e.Taken == e.Slots {
		return e.Learned, true
	}
	return 0, false
}

// Purchasable is slots-taken, the copies the upgrade page shows (0x6E60F0).
func (t *SkillTable) Purchasable(item int) int {
	if e := t.find(item); e != nil {
		return e.Slots - e.Taken
	}
	return 0
}
