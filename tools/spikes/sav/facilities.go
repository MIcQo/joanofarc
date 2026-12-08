package sav

import "fmt"

// Section 9 (facility_array, writer 0x480C00): put_long(size); per recno u16 class (0 = empty)
// then the class's virtual writer (vtable +0x54); then the DynArrayB free list (0x585B40).
//
//	base 0x4800A0: rec[0x75] (object +4); if rec[+0x69] (object +0x6D) ≠ 0: put_short.
//	0x480200: + rec[0xC7]
//	0x4802F0: + rec[0x2E9B]
//	0x480410: + rec[0x15]; if rec15[+0] ≠ 0: put_long(n) + n × rec[0xE]
//	0x480690: + rec[0x20]; for each of rec20[+0], [+4], [+0x10] ≠ 0: put_long(n) + n × rec[0xA]
//
// The class → writer map is not in the file. The writer is identified by the distinct length
// prefix of its extra record; FacilityKinds records the class → length seen [S].
var FacilityKinds = map[int]int{}

type FacilityStats struct {
	Slots, Live int
	ByClass     map[int]int
}

func (c *cur) list(elem int) error {
	n, err := c.u32()
	if err != nil {
		return err
	}
	if n < 0 || n > 100000 {
		return fmt.Errorf("bad list count %d", n)
	}
	for i := 0; i < n; i++ {
		if _, err := c.rec(elem); err != nil {
			return err
		}
	}
	return nil
}

func ParseFacilities(raw []byte) (*FacilityStats, error) {
	c := &cur{b: raw}
	st := &FacilityStats{ByClass: map[int]int{}}
	n, err := c.u32()
	if err != nil {
		return st, err
	}
	st.Slots = n
	for i := 1; i <= n; i++ {
		cls, err := c.u16()
		if err != nil {
			return st, err
		}
		if cls == 0 {
			continue
		}
		st.Live++
		st.ByClass[cls]++
		base, err := c.rec(0x75)
		if err != nil {
			return st, fmt.Errorf("facility %d class %d: %w", i, cls, err)
		}
		if le32(base, 0x69) != 0 {
			if _, err := c.u16(); err != nil {
				return st, err
			}
		}
		if c.p+2 > len(c.b) {
			return st, fmt.Errorf("eof")
		}
		l := int(c.b[c.p]) | int(c.b[c.p+1])<<8
		if prev, ok := FacilityKinds[cls]; ok && prev != l {
			if !(prev == -1 && !isFacExtra(l)) {
				return st, fmt.Errorf("facility %d class %d: extra length %#x, earlier %#x", i, cls, l, prev)
			}
		}
		switch l {
		case 0xC7, 0x2E9B:
			if _, err := c.rec(l); err != nil {
				return st, err
			}
		case 0x15:
			r, err := c.rec(0x15)
			if err != nil {
				return st, err
			}
			if le32(r, 0) != 0 {
				if err := c.list(0xE); err != nil {
					return st, err
				}
			}
		case 0x20:
			r, err := c.rec(0x20)
			if err != nil {
				return st, err
			}
			for _, o := range []int{0, 4, 0x10} {
				if le32(r, o) != 0 {
					if err := c.list(0xA); err != nil {
						return st, fmt.Errorf("facility %d list +%#x: %w", i, o, err)
					}
				}
			}
		default:
			l = -1 // base writer only
		}
		FacilityKinds[cls] = l
	}
	if err := c.freeList(); err != nil {
		return st, err
	}
	if c.p != len(raw) {
		return st, fmt.Errorf("section 9 consumed %d of %d", c.p, len(raw))
	}
	return st, nil
}

func isFacExtra(l int) bool { return l == 0xC7 || l == 0x2E9B || l == 0x15 || l == 0x20 }
