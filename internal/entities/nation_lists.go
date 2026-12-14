package entities

import (
	"encoding/binary"
	"sort"
)

// The two sorted unit lists of a nation record (nation2.cpp): list 0 at
// +0x1531 (count i16 +0x152D, capacity i16 +0x152F) holds the nation's units
// that own a team object (unit +0x33 != 0, 0x44A660), list 1 at +0x1539
// (count +0x1535, capacity +0x1537) the nation's units that have neither a
// leader (+0x37) nor a team object (0x4B62B0 == 0). Both are ascending i16
// recno arrays searched with 0x5911A0 (compare 0x4B5E10).
const (
	nationOffLeadCount = 0x152D
	nationOffLeadCap   = 0x152F
	nationOffLeadPtr   = 0x1531
	nationOffFreeCount = 0x1535
	nationOffFreeCap   = 0x1537
	nationOffFreePtr   = 0x1539
)

var nationListOffs = [2][3]int{
	{nationOffLeadCount, nationOffLeadCap, nationOffLeadPtr},
	{nationOffFreeCount, nationOffFreeCap, nationOffFreePtr},
}

// setNationList keeps recno in (want) or out of list li of n.
func setNationList(n *Nation, li int, recno uint16, want bool) {
	l := n.ExtraLists[li]
	i := sort.Search(len(l), func(k int) bool { return int16(l[k]) >= int16(recno) })
	has := i < len(l) && l[i] == recno
	o := nationListOffs[li]
	switch {
	case want && !has:
		// 0x43FC10: capacity grows to count + 7 + count/2 when it is short.
		cnt := int16(len(l) + 1)
		if int16(binary.LittleEndian.Uint16(n.Raw[o[1]:])) < cnt {
			binary.LittleEndian.PutUint16(n.Raw[o[1]:], uint16(cnt+7+cnt/2))
			if binary.LittleEndian.Uint32(n.Raw[o[2]:]) == 0 {
				binary.LittleEndian.PutUint32(n.Raw[o[2]:], 1) // pointer as presence flag
			}
		}
		l = append(l, 0)
		copy(l[i+1:], l[i:])
		l[i] = recno
	case !want && has:
		l = append(l[:i], l[i+1:]...)
	default:
		return
	}
	n.ExtraLists[li] = l
	binary.LittleEndian.PutUint16(n.Raw[o[0]:], uint16(len(l)))
}

// RefreshNationLists is 0x4B5E40 for unit rec on its own nation (every caller
// passes the nation of unit +2 and skips an invalid one, 0x484870): the unit
// is in list 0 exactly when it has a team object and in list 1 exactly when
// it has no leader and no team object.
func (w *WorldEntities) RefreshNationLists(rec int32) {
	if w == nil || w.Nations == nil || w.Units == nil {
		return
	}
	u, ok := w.Units.Get(rec)
	if !ok {
		return
	}
	n, ok := w.Nations.Get(int32(int16(binary.LittleEndian.Uint16(u.Raw[UnitOffNationID:]))))
	if !ok {
		return
	}
	team := u.Sub33 != nil
	leader := int16(binary.LittleEndian.Uint16(u.Raw[UnitOffLeader:])) != 0
	setNationList(n, 0, uint16(rec), team)
	setNationList(n, 1, uint16(rec), !leader && !team)
}

// RemoveFromNationLists is 0x4B5CC0: unit rec leaves both lists of nation
// (the unit destructor 0x461F10 and the old-nation half of 0x509250).
func (w *WorldEntities) RemoveFromNationLists(rec, nation int32) {
	if w == nil || w.Nations == nil {
		return
	}
	if n, ok := w.Nations.Get(nation); ok {
		setNationList(n, 0, uint16(rec), false)
		setNationList(n, 1, uint16(rec), false)
	}
}
