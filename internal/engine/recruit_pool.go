package engine

import "strings"

// Recruit facility runtime (docs/ghidra/i36 sections 3.2 and 3.5).
//
// The original keeps these fields on the facility object: pool +0x52 (getter
// 0x469360, setter 0x469330), pool max +0x56 (0x4693B0), regen timer +0x5A,
// pay kind +0x79, the four recruit rows +0xA4.. and the assigned-unit slots
// +0x192 (count +0xC2). Most of them lie past the 0x75-byte saved base record
// (entities.Facility.Raw), so the port holds them in recruitFacility. In
// play the tick runs on the raw place records every world frame
// (facility_play.go tickPlacePools: 0x4C3330 takes ECX = the place, so pool,
// max, timer and slots are fields of the 0x456C70 place).

// Recruit facility constants [C 0x4C3330, 0x46A6F0].
const (
	recruitRegenMs  = 60000 // pool +1 when the timer exceeds 59999 ms
	recruitMaxRows  = 4     // 0x46A6F0 refuses a fifth row
	recruitUnassign = 9999  // barrack confirm group when no leader is bound (i30d G3)
)

// PayKind is the facility's payment kind (+0x79), parsed from the token after
// the recruit code on the RECRUIT_LIST line (0x46B840).
type PayKind int

const (
	PayNormal PayKind = iota // gold (DAT_00A596C4)
	PayIron                  // the facility resource counter +0x2F0A [S: meaning]
	PayWood                  // the facility resource counter +0x2F0A [S: meaning]
)

// recruitRow is one recruit row: the type id (+0xA4), two shorts (+0xAC =
// typeRecord+0x161 Gold, +0xB4 = the list row's int column; dis 0x46A6F0
// stack order) and +0xBC = ftol(row float * 1000.0) (dis 0x46B7AB: the
// build time in ms of a workshop row).
type recruitRow struct {
	Type, A, B int
	Count      int
}

// recruitFacility is the per-facility recruit state.
type recruitFacility struct {
	Pool, PoolMax int
	TimerMs       uint32 // +0x5A, unsigned compare (59999 < timer)
	PayKind       PayKind
	ListID        int // +0xEC
	Rows          []recruitRow
	// Slots are the assigned units (+0x192 + 4*i, i = 1..+0xC2); 0 = free.
	Slots []int
	// Resource is +0x2F0A, the budget of the IRON / WOOD pay kinds.
	Resource int
}

// recruitTickHost answers the unit questions of the slot release pass.
type recruitTickHost interface {
	// UnitValid is 0x428B70 == 0 (the recno holds a live unit record).
	UnitValid(u int) bool
	// InsideBox is 0x60D5F0 on the facility box (facility +0x3A, min x/y/z
	// then max x/y/z, inclusive on every axis) for the unit position +0xE.
	InsideBox(u int) bool
	// ReleaseUnit zeroes the unit's facility back-links +4 and +6 [S].
	ReleaseUnit(u int)
}

// tick is 0x4C3330, run once per world tick for every live facility (driver
// 0x4C55D0 from the world update 0x4E5FC0). First the slot pass: an invalid
// unit only clears its slot, a valid unit that left the facility box clears
// the slot and its back-links. Then the regen timer: timer += dtMs; once it
// exceeds 59999 the pool grows by one when below the max, and the timer is
// zeroed in either case. The remainder is discarded [C], so the regen period
// is the first frame boundary at or past 60000 ms: exactly 60000 at 2 ms
// frames, 60027 at 33 ms frames (the original is frame-length dependent here).
func (f *recruitFacility) tick(dtMs int, h recruitTickHost) {
	for i, u := range f.Slots {
		if u == 0 {
			continue
		}
		if h == nil || !h.UnitValid(u) {
			f.Slots[i] = 0
			continue
		}
		if !h.InsideBox(u) {
			f.Slots[i] = 0
			h.ReleaseUnit(u)
		}
	}
	f.TimerMs += uint32(dtMs)
	if f.TimerMs > recruitRegenMs-1 {
		if f.Pool < f.PoolMax {
			f.Pool++
		}
		f.TimerMs = 0
	}
}

// parsePayKind is the payment token of 0x46B840 (compared with the
// case-insensitive 0x7C07B0): NORMAL 0, IRON 1, WOOD 2; any other text leaves
// the field unchanged (ok = false).
func parsePayKind(tok string) (PayKind, bool) {
	switch strings.ToUpper(strings.TrimSpace(tok)) {
	case "NORMAL":
		return PayNormal, true
	case "IRON":
		return PayIron, true
	case "WOOD":
		return PayWood, true
	}
	return 0, false
}

// applyRecruitDef is 0x46B840 on a CreateFacility block whose RECRUIT_LIST
// is set: the value (trailing ';' stripped) is the recruit code, looked up
// with 0x4CAD00 (one based, 0 = unknown) and applied with setList; the value
// of the next line (WORKSHOP_TYPE in every shipped .pla) is the pay kind and
// the value two lines on (WORKSHOP_RESOURCE) is atoi'd into +0x2F0A [S: the
// original reads "the next item" positionally, not by key; every shipped
// facility orders the three lines this way].
func (f *recruitFacility) applyRecruitDef(recruitList, payTok, resource string,
	lookup func(code string) int, entries func(listID int) []recruitRow) {
	if recruitList == "" {
		return
	}
	code := strings.TrimSuffix(strings.TrimSpace(recruitList), ";")
	if id := lookup(code); id != 0 {
		f.setList(id, entries(id))
	}
	if k, ok := parsePayKind(strings.TrimSuffix(strings.TrimSpace(payTok), ";")); ok {
		f.PayKind = k
	}
	f.Resource = atoiC(strings.TrimSuffix(strings.TrimSpace(resource), ";"))
}

// atoiC is C atoi: optional sign, leading digits, 0 when none.
func atoiC(s string) int {
	n, i, neg := 0, 0, false
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		neg = s[i] == '-'
		i++
	}
	for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		n = n*10 + int(s[i]-'0')
	}
	if neg {
		return -n
	}
	return n
}

// setList is 0x46B730: an empty list record changes nothing; else the list
// id is stored, the rows are cleared and every entry is added with addRow.
// The entry's Count is passed through (the caller supplies ftol(F * 1000)).
func (f *recruitFacility) setList(listID int, entries []recruitRow) {
	if len(entries) == 0 {
		return
	}
	f.ListID = listID
	f.Rows = f.Rows[:0]
	for _, e := range entries {
		f.addRow(e.Type, e.A, e.B, e.Count)
	}
}

// addRow is 0x46A6F0: four rows refuse any call (even an overwrite) and type
// 0 is refused; an already listed type has its row overwritten, otherwise the
// row is appended.
func (f *recruitFacility) addRow(typ, a, b, n int) bool {
	if len(f.Rows) >= recruitMaxRows || typ == 0 {
		return false
	}
	for i := range f.Rows {
		if f.Rows[i].Type == typ {
			f.Rows[i] = recruitRow{Type: typ, A: a, B: b, Count: n}
			return true
		}
	}
	f.Rows = append(f.Rows, recruitRow{Type: typ, A: a, B: b, Count: n})
	return true
}

// budget is the recruit screen budget of 0x6EA020: the player's gold for
// PayNormal, the facility resource counter (+0x2F0A) otherwise.
func (f *recruitFacility) budget(gold int) int {
	if f.PayKind == PayNormal {
		return gold
	}
	return f.Resource
}
