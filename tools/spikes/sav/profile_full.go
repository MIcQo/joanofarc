package sav

import (
	"encoding/binary"
	"fmt"
)

// Full Player.dat grammar (raw mode, writer 0x4C8810; S12 §5). Raw mode = no length prefixes.
type rawCur struct {
	b []byte
	p int
}

func (c *rawCur) take(n int) ([]byte, error) {
	if n < 0 || c.p+n > len(c.b) {
		return nil, fmt.Errorf("eof at %d (+%d)", c.p, n)
	}
	r := c.b[c.p : c.p+n]
	c.p += n
	return r, nil
}
func (c *rawCur) i32() (int, error) {
	r, err := c.take(4)
	if err != nil {
		return 0, err
	}
	return int(int32(binary.LittleEndian.Uint32(r))), nil
}
func (c *rawCur) i16() (int, error) {
	r, err := c.take(2)
	if err != nil {
		return 0, err
	}
	return int(int16(binary.LittleEndian.Uint16(r))), nil
}

func (c *rawCur) container(d [3]int) error {
	if _, err := c.take(d[0] * d[2] * d[1]); err != nil {
		return err
	}
	n, err := c.i32()
	if err != nil || n < 0 || n > 10000 {
		return fmt.Errorf("container count %d %v", n, err)
	}
	for i := 0; i < n; i++ {
		f, err := c.i16()
		if err != nil {
			return err
		}
		if f == 1 {
			if _, err := c.take(0x18); err != nil {
				return err
			}
		} else if f != 0 {
			return fmt.Errorf("container slot flag %d", f)
		}
	}
	e, err := c.i32()
	if err != nil || e < 0 || e > 10000 {
		return fmt.Errorf("free-list count %d %v", e, err)
	}
	_, err = c.take(8 * e)
	return err
}

// hero() = 0x4C9880: raw[0x432] + raw[0x3B] + raw[4] p (p≠0 → i32 n + n×raw[8]) + equipment if [+0x1C1]≠0.
func (c *rawCur) hero() error {
	u, err := c.take(0x432)
	if err != nil {
		return err
	}
	if _, err := c.take(0x3B); err != nil {
		return err
	}
	p, err := c.take(4)
	if err != nil {
		return err
	}
	if le32(p, 0) != 0 {
		n, err := c.i32()
		if err != nil || n < 0 || n > 10000 {
			return fmt.Errorf("list count %d %v", n, err)
		}
		if _, err := c.take(8 * n); err != nil {
			return err
		}
	}
	if le32(u, 0x1C1) != 0 {
		eq, err := c.take(0x1E)
		if err != nil {
			return err
		}
		for _, o := range []int{2, 6, 0xA, 0xE} { // 4 item pointers → raw[0x12] each
			if le32(eq, o) != 0 {
				if _, err := c.take(0x12); err != nil {
					return err
				}
			}
		}
		for k, o := range []int{0x12, 0x16, 0x1A} { // 3 container pointers
			if le32(eq, o) != 0 {
				if err := c.container(ContainerDims[k]); err != nil {
					return fmt.Errorf("container %d: %w", k, err)
				}
			}
		}
	}
	return nil
}

// ProfileStats reports the fully validated structure.
type ProfileStats struct {
	Chars      int
	HeroesPer  []int // heroes present after each character's main hero
	Declared   []int // the i16 count written before them (always equal: the reader requires it)
	TailShorts [3]int
}

// ParseProfileFull validates Player.dat to EOF. The reader twin of 0x4C9460 (0x4C9530, called from
// 0x4C8BB0 / 0x483430) reads the i16 count and then exactly that many hero() records, allocating any
// null slot, so the file always holds `count` heroes; the writer's null-skip would desync the original's
// own loader. A Go writer must therefore emit exactly `count` heroes (dense array).
func ParseProfileFull(b []byte) (*ProfileStats, error) {
	c := &rawCur{b: b}
	head, err := c.take(0x48)
	if err != nil {
		return nil, err
	}
	if _, err := c.take(0x20); err != nil {
		return nil, err
	}
	n, err := c.i32()
	if err != nil || n < 0 || n > 64 || n != le32(head, 0x20) {
		return nil, fmt.Errorf("character count %d (head says %d)", n, le32(head, 0x20))
	}
	if _, err := c.take(0x20 * n); err != nil {
		return nil, err
	}
	st := &ProfileStats{Chars: n}
	for ch := 0; ch < n; ch++ {
		if _, err := c.take(0x20); err != nil {
			return st, err
		}
		if err := c.hero(); err != nil {
			return st, fmt.Errorf("character %d main hero: %w", ch, err)
		}
		cnt, err := c.i16()
		if err != nil || cnt < 0 || cnt > 64 {
			return st, fmt.Errorf("character %d hero count %d %v", ch, cnt, err)
		}
		for h := 0; h < cnt; h++ {
			if err := c.hero(); err != nil {
				return st, fmt.Errorf("character %d hero %d: %w", ch, h, err)
			}
		}
		st.HeroesPer = append(st.HeroesPer, cnt)
		st.Declared = append(st.Declared, cnt)
	}
	for k := 0; k < 3; k++ {
		v, err := c.i16()
		if err != nil {
			return st, err
		}
		st.TailShorts[k] = v
		if k < 2 {
			if _, err := c.take(2 * v); err != nil {
				return st, err
			}
		}
	}
	if c.p != len(b) {
		return st, fmt.Errorf("ended at %d of %d", c.p, len(b))
	}
	return st, nil
}
