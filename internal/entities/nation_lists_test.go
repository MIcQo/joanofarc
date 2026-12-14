package entities

import (
	"encoding/binary"
	"reflect"
	"testing"
)

// 0x4B5E40 / 0x4B5CC0: list 0 holds the nation's team owners, list 1 its
// units with neither a leader nor a team object, both ascending by recno.
func TestNationLists(t *testing.T) {
	w := &WorldEntities{Units: NewSlotArray[Unit](4), Nations: NewSlotArray[Nation](1)}
	nat := w.Nations.Add(Nation{})
	var recs []int32
	for i := 0; i < 4; i++ {
		r := w.Units.Add(Unit{})
		u, _ := w.Units.Get(r)
		binary.LittleEndian.PutUint16(u.Raw[UnitOffNationID:], uint16(nat))
		recs = append(recs, r)
	}
	n, _ := w.Nations.Get(nat)
	for i := len(recs) - 1; i >= 0; i-- { // inserted high to low: the lists sort
		w.RefreshNationLists(recs[i])
	}
	want := []uint16{uint16(recs[0]), uint16(recs[1]), uint16(recs[2]), uint16(recs[3])}
	if len(n.ExtraLists[0]) != 0 || !reflect.DeepEqual(n.ExtraLists[1], want) {
		t.Fatalf("free units: %v / %v", n.ExtraLists[0], n.ExtraLists[1])
	}
	if c := binary.LittleEndian.Uint16(n.Raw[nationOffFreeCount:]); c != 4 {
		t.Fatalf("count +0x1535 = %d", c)
	}
	// 0x43FC10: the first insert sizes the array to 1 + 7 + 0; it holds 4.
	if c := binary.LittleEndian.Uint16(n.Raw[nationOffFreeCap:]); c != 8 || binary.LittleEndian.Uint32(n.Raw[nationOffFreePtr:]) == 0 {
		t.Fatalf("capacity +0x1537 = %d", c)
	}
	// A leader with a member: the leader moves to list 0, the member leaves both.
	lead, _ := w.Units.Get(recs[1])
	lead.Sub33 = new([0x58]byte)
	mem, _ := w.Units.Get(recs[2])
	binary.LittleEndian.PutUint16(mem.Raw[UnitOffLeader:], uint16(recs[1]))
	w.RefreshNationLists(recs[1])
	w.RefreshNationLists(recs[2])
	w.RefreshNationLists(recs[2]) // idempotent
	if !reflect.DeepEqual(n.ExtraLists[0], []uint16{uint16(recs[1])}) || !reflect.DeepEqual(n.ExtraLists[1], []uint16{uint16(recs[0]), uint16(recs[3])}) {
		t.Fatalf("team: %v / %v", n.ExtraLists[0], n.ExtraLists[1])
	}
	// The team is dissolved: both are free again.
	lead.Sub33 = nil
	binary.LittleEndian.PutUint16(mem.Raw[UnitOffLeader:], 0)
	w.RefreshNationLists(recs[1])
	w.RefreshNationLists(recs[2])
	if len(n.ExtraLists[0]) != 0 || !reflect.DeepEqual(n.ExtraLists[1], want) {
		t.Fatalf("dissolved: %v / %v", n.ExtraLists[0], n.ExtraLists[1])
	}
	w.RemoveFromNationLists(recs[0], nat)
	w.RemoveFromNationLists(recs[0], nat)
	if !reflect.DeepEqual(n.ExtraLists[1], want[1:]) || binary.LittleEndian.Uint16(n.Raw[nationOffFreeCount:]) != 3 {
		t.Fatalf("removed: %v", n.ExtraLists[1])
	}
	// A unit of no valid nation is in no list.
	u, _ := w.Units.Get(recs[3])
	w.RemoveFromNationLists(recs[3], nat)
	binary.LittleEndian.PutUint16(u.Raw[UnitOffNationID:], 0)
	w.RefreshNationLists(recs[3])
	if !reflect.DeepEqual(n.ExtraLists[1], want[1:3]) {
		t.Fatalf("no nation: %v", n.ExtraLists[1])
	}
}
