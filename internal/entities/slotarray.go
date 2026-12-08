// Package entities implements the game's core entity storage and domain models:
// SlotArray[T] (reproducing DynArrayB's 1-based recno space, LIFO free list,
// 0xEEEEEEEE poison filler, and zeroed deleted slots), Unit, Equipment/Container,
// Item, Facility, Nation, Place, and Projectile
// (docs/subsystems/S01-engine-foundation.md §2, docs/subsystems/S06-entity-system.md).
package entities

// FreeListPoison is the memory-manager fill value left in the unwritten second
// dword of every DynArrayB free-list entry (S01 §2, Q3.13 resolved).
const FreeListPoison uint32 = 0xEEEEEEEE

// FreeEntry is one 8-byte entry on a SlotArray's LIFO free-slot stack.
type FreeEntry struct {
	Recno  int32
	Poison uint32
}

// SlotEntry represents one 1-based slot when importing or exporting a SlotArray.
type SlotEntry[T any] struct {
	Live  bool
	Value T
}

// SlotArray reproduces Enlight's DynArrayB container (S01 §2, S12 §3.2):
//   - 1-based record numbers (recno 1..Slots())
//   - Add pops the most recently freed recno (LIFO) or appends at Slots()+1
//   - Delete zeroes the slot value and pushes {recno, 0xEEEEEEEE} onto the free stack
//
// Preserving exact slot positions and LIFO free-list order guarantees stable
// script handles (e.g. joan_recno) and byte-exact save round-trips.
type SlotArray[T any] struct {
	slots    []T
	live     []bool
	freeList []FreeEntry
	liveCnt  int
}

// NewSlotArray creates an empty SlotArray with optional initial slot capacity.
func NewSlotArray[T any](capHint int) *SlotArray[T] {
	if capHint < 0 {
		capHint = 0
	}
	return &SlotArray[T]{
		slots: make([]T, 0, capHint),
		live:  make([]bool, 0, capHint),
	}
}

// RestoreSlotArray reconstructs a SlotArray with exact slot states and free-list
// contents (bottom to top in file order, matching S12 §3.2a).
func RestoreSlotArray[T any](entries []SlotEntry[T], freeList []FreeEntry) *SlotArray[T] {
	sa := &SlotArray[T]{
		slots:    make([]T, len(entries)),
		live:     make([]bool, len(entries)),
		freeList: make([]FreeEntry, len(freeList)),
	}
	for i, e := range entries {
		if e.Live {
			sa.slots[i] = e.Value
			sa.live[i] = true
			sa.liveCnt++
		}
	}
	copy(sa.freeList, freeList)
	return sa
}

// Add inserts v into the most recently deleted slot (LIFO) if the free list is
// non-empty, or appends a new slot at Slots()+1. Returns the 1-based recno.
func (a *SlotArray[T]) Add(v T) int32 {
	if n := len(a.freeList); n > 0 {
		top := a.freeList[n-1]
		a.freeList = a.freeList[:n-1]
		idx := int(top.Recno) - 1
		if idx >= 0 && idx < len(a.slots) && !a.live[idx] {
			a.slots[idx] = v
			a.live[idx] = true
			a.liveCnt++
			return top.Recno
		}
	}
	a.slots = append(a.slots, v)
	a.live = append(a.live, true)
	a.liveCnt++
	return int32(len(a.slots))
}

// Delete removes the element at 1-based recno, zeroes its slot storage, and
// pushes {recno, FreeListPoison} onto the LIFO free list (S01 §2).
// Returns false if recno is out of range or already deleted.
func (a *SlotArray[T]) Delete(recno int32) bool {
	idx := int(recno) - 1
	if idx < 0 || idx >= len(a.slots) || !a.live[idx] {
		return false
	}
	var zero T
	a.slots[idx] = zero
	a.live[idx] = false
	a.liveCnt--
	a.freeList = append(a.freeList, FreeEntry{
		Recno:  recno,
		Poison: FreeListPoison,
	})
	return true
}

// Get returns a pointer to the element at 1-based recno if the slot is live.
func (a *SlotArray[T]) Get(recno int32) (*T, bool) {
	idx := int(recno) - 1
	if idx < 0 || idx >= len(a.slots) || !a.live[idx] {
		return nil, false
	}
	return &a.slots[idx], true
}

// IsLive reports whether 1-based recno currently holds a live element.
func (a *SlotArray[T]) IsLive(recno int32) bool {
	idx := int(recno) - 1
	return idx >= 0 && idx < len(a.slots) && a.live[idx]
}

// Slots returns the total number of allocated 1-based slots (live + deleted).
func (a *SlotArray[T]) Slots() int {
	return len(a.slots)
}

// LiveCount returns the number of live elements.
func (a *SlotArray[T]) LiveCount() int {
	return a.liveCnt
}

// FreeList returns a copy of the LIFO free-slot stack (bottom to top, matching
// the exact serialisation order in S12 §3.2a).
func (a *SlotArray[T]) FreeList() []FreeEntry {
	if len(a.freeList) == 0 {
		return nil
	}
	out := make([]FreeEntry, len(a.freeList))
	copy(out, a.freeList)
	return out
}

// Snapshot returns a slice of all slots (1..Slots()) and a copy of the free list.
func (a *SlotArray[T]) Snapshot() ([]SlotEntry[T], []FreeEntry) {
	entries := make([]SlotEntry[T], len(a.slots))
	for i := range a.slots {
		entries[i] = SlotEntry[T]{
			Live:  a.live[i],
			Value: a.slots[i],
		}
	}
	return entries, a.FreeList()
}

// ForEachLive visits every live slot in ascending 1-based recno order.
func (a *SlotArray[T]) ForEachLive(fn func(recno int32, v *T)) {
	for i := range a.slots {
		if a.live[i] {
			fn(int32(i+1), &a.slots[i])
		}
	}
}
