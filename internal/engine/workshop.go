package engine

// Workshop production queue (docs/ghidra/i30a top gap 5, i31 4.3, i41 1.2):
// enqueue 0x46AB40, cancel 0x46AE20, per-frame update 0x46A040 and the UI
// confirm 0x6EA1A0. The workshop's buildable types come from its RECRUIT_LIST
// (0x46B840 -> 0x46B730); the recruit-list table (0x4CAD00 / 0x469520)
// is unit\recruit.res (resources.RecruitLists, applied by applyWorkshopList
// in facility_screens.go).

const (
	workshopMaxRows    = 80 // +0x112 capacity 0x50
	workshopMaxPerType = 20 // counter +0xCC+4i limit 0x14
	workshopUnassigned = recruitUnassign
)

// workshopType is one buildable type i: id +0xA4+2i, required attached
// workers +0xB4+2i (Need, RECRUIT.RES column N [C i63 Q3.1]), build time
// +0xBC+4i (ms, low i16), counter +0xCC+4i (queued + building).
type workshopType struct {
	Type, Need, BuildMs int
	Count               int
	// Built is the per-type built counter +0xDC (0x46A040 increments it on
	// completion; the screen's slot total starts from it). It is never
	// decremented: 0x46A040 l.137 is the only writer (a destroyed engine
	// keeps its slot).
	Built int
}

// workshopRow is one 0x93-byte queue row: type, started byte, stamp, start
// clock, duration and group (+0x91).
type workshopRow struct {
	Type     int
	Started  bool
	Stamp    uint32
	StartMs  uint32
	Duration int
	Group    int
}

// workshopQueue is the workshop part of a facility.
type workshopQueue struct {
	Types []workshopType
	Rows  []workshopRow
	// Workers is +0xF0 (i16): the count of units attached to the workshop
	// (recnos at +0xF2, 0x46A8A0 adds one, max 8; 0x46A980 removes one and
	// cancels every type whose requirement +0xB4 (Need, the RECRUIT.RES row's
	// N column) it no longer meets) [C i63 Q3.1]; it is not funds (corrects
	// i30a / FACTS "funds +0xF0"). FundMode is +0x79 (0 gold, 1 iron, 2 wood)
	// and Fund the workshop fund +0x2F0A.
	// In the original nothing ever writes +0xF0: 0x46A8A0 / 0x46A980 are
	// dead (thunks 0x401E38 / 0x401104 have no call or pointer), so it stays
	// 0, and every shipped workshop recruit row has N = 0, so the gate never
	// refuses. Workers stays 0 here too; the gate is kept [C i65 10].
	Workers  int
	FundMode PayKind
	Fund     int
	// Capacity is the screen's slot count +0x7D (12, set by the workshop
	// init 0x469FA0); Location the list's Location text (+0x2B).
	Capacity int
	Location string
	last     uint32 // +0x2F06
}

func (w *workshopQueue) typeIndex(typ int) int {
	for i := range w.Types {
		if w.Types[i].Type == typ {
			return i
		}
	}
	return -1
}

// enqueue is 0x46AB40(type, group): refused when the queue is full, the main
// character is gone (mainOK false), the type is not offered, the attached
// workers +0xF0 < the type's Need +0xB4 [C i63 Q3.1] or 20 of the type are
// queued or building. The stamp is clock, or last+1 when
// last <= clock (i31 4.3: in practice a sequence counter). The cost is not
// subtracted here.
func (w *workshopQueue) enqueue(typ, group int, clock uint32, mainOK bool) bool {
	i := w.typeIndex(typ)
	if len(w.Rows) >= workshopMaxRows || !mainOK || i < 0 || w.Workers < w.Types[i].Need || w.Types[i].Count >= workshopMaxPerType {
		return false
	}
	stamp := clock
	if w.last <= clock {
		stamp = w.last + 1
	}
	w.last = stamp
	w.Rows = append(w.Rows, workshopRow{Type: typ, Stamp: stamp, Duration: int(int16(w.Types[i].BuildMs)), Group: group})
	w.Types[i].Count++
	return true
}

// cancel is 0x46AE20(type): the row of that type with the largest stamp goes
// [S]; its counter drops.
func (w *workshopQueue) cancel(typ int) bool {
	best := -1
	for k := range w.Rows {
		if w.Rows[k].Type == typ && (best < 0 || w.Rows[k].Stamp > w.Rows[best].Stamp) {
			best = k
		}
	}
	if best < 0 {
		return false
	}
	w.Rows = append(w.Rows[:best], w.Rows[best+1:]...)
	if i := w.typeIndex(typ); i >= 0 && w.Types[i].Count > 0 {
		w.Types[i].Count--
	}
	return true
}

// workshopBuiltRow is the WORKSHOP text row of the "built" ticker line
// (0x4DDFF0).
const workshopBuiltRow = 0x11

// update is 0x46A040: idle -> start the row with the smallest stamp (ties:
// the last index) and play RTS_SIEGE_008 unless RTS_SIEGE_009 is sounding
// (0x473140 is an is-playing test, playing(code)); running -> at clock >=
// start + duration the unit is created (spawn(type, group)), the row removed
// and the counter decremented. The completion also pushes WORKSHOP row 0x11
// to the ticker and plays RTS_SIEGE_009 (0x46A040 l.139-143, 0x4CEEF0); the
// engine's spawn callback does both (facility_play.go), since they follow the
// unit getting its spot.
// Clock-based, so the completion time differs between frame lengths by at
// most one frame.
func (w *workshopQueue) update(clock uint32, spawn func(typ, group int), voice func(string), playing func(string) bool) {
	if len(w.Rows) == 0 {
		return
	}
	run := -1
	for k := range w.Rows {
		if w.Rows[k].Started {
			run = k
			break
		}
	}
	if run < 0 {
		for k := range w.Rows {
			if run < 0 || w.Rows[k].Stamp <= w.Rows[run].Stamp {
				run = k
			}
		}
		w.Rows[run].Started, w.Rows[run].StartMs = true, clock
		if voice != nil && (playing == nil || !playing("RTS_SIEGE_009")) {
			voice("RTS_SIEGE_008")
		}
		return
	}
	r := w.Rows[run]
	if clock < r.StartMs+uint32(max(r.Duration, 0)) {
		return
	}
	w.Rows = append(w.Rows[:run], w.Rows[run+1:]...)
	if i := w.typeIndex(r.Type); i >= 0 {
		if w.Types[i].Count > 0 {
			w.Types[i].Count--
		}
		w.Types[i].Built++
	}
	if spawn != nil {
		spawn(r.Type, r.Group)
	}
}

// confirm is 0x6EA1A0: every wanted[i] of type i is enqueued with group 9999,
// then the screen's pending cost is paid from the global gold (fund mode 0)
// or the workshop fund (modes 1 and 2). Returns the new global gold.
func (w *workshopQueue) confirm(wanted []int, pendingCost, gold int, clock uint32, mainOK bool) int {
	for i, n := range wanted {
		if i >= len(w.Types) {
			break
		}
		for k := 0; k < n; k++ {
			w.enqueue(w.Types[i].Type, workshopUnassigned, clock, mainOK)
		}
	}
	if w.FundMode == PayNormal {
		return gold - pendingCost
	}
	w.Fund -= pendingCost
	return gold
}
