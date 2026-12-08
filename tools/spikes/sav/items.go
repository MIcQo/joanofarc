package sav

import "fmt"

// Section 10 (item_array, writer 0x481FB0).
// put_long(size); per recno: u16 class (0 = empty/not saved) then the class's virtual writer:
//
//	base 0x481BA0: rec[0xBE] (object +4); put_short(n) + rec[n] model path incl. NUL (n = 0 → no rec);
//	               if rec[+0x9E] (object +0xA2) ≠ 0: sub-writer 0x4810B0 = rec[0x12] (0x47ED60) + rec[0x40] + (rec40[+0x24] ≠ 0 ? put_short);
//	               if rec[+0xA2] (object +0xA6) ≠ 0: put_short.
//	derived (0x481290…0x481A70): one more rec of a per-class size (0, 0xB, 0xC, 0x18, 0x19, 0x2D, 0x45).
//
// The class → extra-size map is not in the file; ItemExtra records the sizes observed with
// consistent, exact consumption of all sample saves [S].
// −1 = the class uses the base writer only.
var ItemExtra = map[int]int{1: 0x19, 2: 0xC, 3: 0xC, 6: -1, 10: 0xB, 17: -1, 20: -1}

type ItemStats struct {
	Slots, Live int
	ByClass     map[int]int
}

func ParseItems(raw []byte, learn map[int]int) (*ItemStats, error) {
	c := &cur{b: raw}
	st := &ItemStats{ByClass: map[int]int{}}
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
		base, err := c.rec(0xBE)
		if err != nil {
			return st, fmt.Errorf("item %d class %d: %w", i, cls, err)
		}
		sl, err := c.u16()
		if err != nil {
			return st, err
		}
		if sl > 0 {
			if _, err := c.rec(sl); err != nil {
				return st, fmt.Errorf("item %d model path: %w", i, err)
			}
		}
		if le32(base, 0x9E) != 0 {
			if _, err := c.rec(0x12); err != nil { // 0x47ED60 (same 0x12 record as equipped items in units)
				return st, fmt.Errorf("item %d sub head: %w", i, err)
			}
			sub, err := c.rec(0x40)
			if err != nil {
				return st, fmt.Errorf("item %d sub: %w", i, err)
			}
			if le32(sub, 0x24) != 0 {
				if _, err := c.u16(); err != nil {
					return st, err
				}
			}
		}
		if le32(base, 0xA2) != 0 {
			if _, err := c.u16(); err != nil {
				return st, err
			}
		}
		// extra per-class record
		want, known := ItemExtra[cls]
		if learn != nil {
			want, known = learn[cls]
		} else if !known {
			return st, fmt.Errorf("item %d: class %d not in ItemExtra (extend the map from the class's writer)", i, cls)
		}
		if !known {
			if c.p+2 > len(c.b) {
				return st, fmt.Errorf("eof")
			}
			l := int(c.b[c.p]) | int(c.b[c.p+1])<<8
			switch l {
			case 0, 0xB, 0xC, 0x18, 0x19, 0x2D, 0x45:
				want = l
			default:
				want = -1 // base-only class
			}
			learn[cls] = want
		}
		if want >= 0 {
			if _, err := c.rec(want); err != nil {
				return st, fmt.Errorf("item %d class %d extra %#x: %w", i, cls, want, err)
			}
		}
	}
	if c.p != len(raw) {
		return st, fmt.Errorf("section 10 consumed %d of %d", c.p, len(raw))
	}
	return st, nil
}
