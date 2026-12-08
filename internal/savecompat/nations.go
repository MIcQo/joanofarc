package savecompat

import (
	"encoding/binary"
	"fmt"
)

const (
	NationRecordSize     = 0x1545
	NationSubRecordCount = 20
	NationSubRecordSize  = 0xF4
)

var nationListPtrCounts = [3][2]int{
	{0x1531, 0x152D},
	{0x1539, 0x1535},
	{0x1541, 0x153D},
}

// NationSnapshot mirrors one live element written by 0x47F660 in .SAV section 7 (S12 §3.5).
type NationSnapshot struct {
	Raw        [NationRecordSize]byte
	SubRecords [NationSubRecordCount][NationSubRecordSize]byte
	ExtraLists [3][]uint16
}

// NationSlotSnapshot is one 1-based slot in section 7 (nation_array).
type NationSlotSnapshot struct {
	Live   bool
	Nation NationSnapshot
}

// NationArraySnapshot mirrors .SAV section 7 (nation_array, writer 0x47FA50).
type NationArraySnapshot struct {
	Header   uint32
	Slots    []NationSlotSnapshot
	FreeList []FreeEntry
}

// ParseNationSection decodes .SAV section 7 into a NationArraySnapshot.
func ParseNationSection(raw []byte) (*NationArraySnapshot, error) {
	r := NewReader(raw, true)
	hdr, err := r.ReadU32()
	if err != nil {
		return nil, err
	}
	nSlots, err := r.ReadI32()
	if err != nil {
		return nil, err
	}
	if nSlots < 0 || nSlots > 100000 {
		return nil, fmt.Errorf("invalid nation slot count %d", nSlots)
	}

	snap := &NationArraySnapshot{
		Header: hdr,
		Slots:  make([]NationSlotSnapshot, nSlots),
	}

	for i := 0; i < int(nSlots); i++ {
		flag, err := r.ReadU16()
		if err != nil {
			return nil, fmt.Errorf("slot %d flag: %w", i+1, err)
		}
		switch flag {
		case 0:
			continue
		case 1:
			rec, err := r.ReadRec(NationRecordSize)
			if err != nil {
				return nil, fmt.Errorf("slot %d base: %w", i+1, err)
			}
			var n NationSnapshot
			copy(n.Raw[:], rec)
			for k := 0; k < NationSubRecordCount; k++ {
				sub, err := r.ReadRec(NationSubRecordSize)
				if err != nil {
					return nil, fmt.Errorf("slot %d sub %d: %w", i+1, k, err)
				}
				copy(n.SubRecords[k][:], sub)
			}
			for li, pc := range nationListPtrCounts {
				if le32(n.Raw[:], pc[0]) != 0 {
					cnt := int(int16(binary.LittleEndian.Uint16(n.Raw[pc[1] : pc[1]+2])))
					if cnt < 0 || cnt > 100000 {
						return nil, fmt.Errorf("slot %d list %d bad count %d", i+1, li, cnt)
					}
					if cnt > 0 {
						vals := make([]uint16, cnt)
						for k := 0; k < cnt; k++ {
							v, err := r.ReadU16()
							if err != nil {
								return nil, fmt.Errorf("slot %d list %d[%d]: %w", i+1, li, k, err)
							}
							vals[k] = v
						}
						n.ExtraLists[li] = vals
					}
				}
			}
			snap.Slots[i] = NationSlotSnapshot{Live: true, Nation: n}
		default:
			return nil, fmt.Errorf("slot %d: unexpected presence flag %d", i+1, flag)
		}
	}

	fl, err := r.ReadFreeList()
	if err != nil {
		return nil, err
	}
	snap.FreeList = fl
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 7 consumed %d of %d bytes", r.Offset(), len(raw))
	}
	return snap, nil
}

// MarshalNationSection encodes snap into exact .SAV section 7 bytes.
func MarshalNationSection(snap *NationArraySnapshot) ([]byte, error) {
	w := NewWriter(true)
	w.PutU32(snap.Header)
	w.PutI32(int32(len(snap.Slots)))

	for i, slot := range snap.Slots {
		if !slot.Live {
			w.PutU16(0)
			continue
		}
		w.PutU16(1)
		n := &slot.Nation
		w.WriteRec(n.Raw[:])
		for k := 0; k < NationSubRecordCount; k++ {
			w.WriteRec(n.SubRecords[k][:])
		}
		for li, pc := range nationListPtrCounts {
			if le32(n.Raw[:], pc[0]) != 0 {
				cnt := int(int16(binary.LittleEndian.Uint16(n.Raw[pc[1] : pc[1]+2])))
				if len(n.ExtraLists[li]) != cnt {
					return nil, fmt.Errorf("nation slot %d list %d len %d != record count %d", i+1, li, len(n.ExtraLists[li]), cnt)
				}
				for _, v := range n.ExtraLists[li] {
					w.PutU16(v)
				}
			}
		}
	}
	w.WriteFreeList(snap.FreeList)
	return w.Bytes(), nil
}
