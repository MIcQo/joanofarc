package entities

import "encoding/binary"

// NationOffMembers is the nation record's membership counter (+0x10, i32) of
// the nation setter 0x509250 [C: i40 sec 4]. It counts every unit ever given
// the nation; a death or a delete never decrements it, only a nation change.
const NationOffMembers = 0x10

// NationMembers returns the counter of a nation record (0 when it is missing).
func (w *WorldEntities) NationMembers(nation int32) int {
	if w == nil || w.Nations == nil {
		return 0
	}
	n, ok := w.Nations.Get(nation)
	if !ok {
		return 0
	}
	return int(int32(binary.LittleEndian.Uint32(n.Raw[NationOffMembers:])))
}

// AddNationMember is the "+1" half of 0x509250: a unit was assigned to the
// nation (created, placed, spawned). A missing nation record is ignored.
func (w *WorldEntities) AddNationMember(nation int32) { w.bumpNationMembers(nation, 1) }

// MoveNationMember is the whole setter for a unit that changes nation: the
// old nation loses one, the new one gains one; same nation is a no-op.
func (w *WorldEntities) MoveNationMember(from, to int32) {
	if from == to {
		return
	}
	w.bumpNationMembers(from, -1)
	w.bumpNationMembers(to, 1)
}

func (w *WorldEntities) bumpNationMembers(nation int32, d int) {
	if w == nil || w.Nations == nil {
		return
	}
	if n, ok := w.Nations.Get(nation); ok {
		v := int32(binary.LittleEndian.Uint32(n.Raw[NationOffMembers:])) + int32(d)
		binary.LittleEndian.PutUint32(n.Raw[NationOffMembers:], uint32(v))
	}
}
