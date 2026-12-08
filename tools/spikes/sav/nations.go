package sav

import (
	"encoding/binary"
	"fmt"
)

// Section 7 (nation_array, writer 0x47FA50, element 0x47F660):
// put_long(header) put_long(size) slots{u16 flag; element} free-list.
// element: rec[0x1545]; 20 × rec[0xF4] (0x47F5E0); then three optional raw u16 lists
// (pointer, count) = (+0x1531,+0x152D), (+0x1539,+0x1535), (+0x1541,+0x153D) inside the 0x1545 record.
type NationStats struct{ Header, Slots, Live int }

func ParseNations(raw []byte) (*NationStats, error) {
	c := &cur{b: raw}
	st := &NationStats{}
	var err error
	if st.Header, err = c.u32(); err != nil {
		return st, err
	}
	if st.Slots, err = c.u32(); err != nil {
		return st, err
	}
	for i := 1; i <= st.Slots; i++ {
		f, err := c.u16()
		if err != nil {
			return st, err
		}
		if f == 0 {
			continue
		}
		if f != 1 {
			return st, fmt.Errorf("slot %d flag %d", i, f)
		}
		st.Live++
		n, err := c.rec(0x1545)
		if err != nil {
			return st, err
		}
		for k := 0; k < 20; k++ {
			if _, err := c.rec(0xF4); err != nil {
				return st, fmt.Errorf("nation %d sub %d: %w", i, k, err)
			}
		}
		for _, pc := range [][2]int{{0x1531, 0x152D}, {0x1539, 0x1535}, {0x1541, 0x153D}} {
			if le32(n, pc[0]) != 0 {
				cnt := int(int16(binary.LittleEndian.Uint16(n[pc[1]:])))
				for k := 0; k < cnt; k++ {
					if _, err := c.u16(); err != nil {
						return st, err
					}
				}
			}
		}
	}
	if err := c.freeList(); err != nil {
		return st, err
	}
	if c.p != len(raw) {
		return st, fmt.Errorf("section 7 consumed %d of %d", c.p, len(raw))
	}
	return st, nil
}
