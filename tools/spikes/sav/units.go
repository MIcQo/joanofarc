package sav

import (
	"encoding/binary"
	"fmt"
)

// Phase 4B: schema for .SAV section 13 (unit_array, writer 0x47D7A0, element 0x47DBE0).
// See src/docs/subsystems/S12-save-load.md §3.5.

// ContainerDims are the (rows, cellSize, cols) of the three hero equipment
// containers, in pointer order +0x12, +0x16, +0x1A of the 0x1E equipment record.
// They are not stored in the file: constructor 0x457290 is called with literals
// (1,4,1), (1,6,8), (1,6,4) [S, order]. Exact consumption validates the order.
var ContainerDims = [3][3]int{{1, 4, 1}, {1, 6, 8}, {1, 6, 4}}

type cur struct {
	b []byte
	p int
}

func (c *cur) rec(n int) ([]byte, error) {
	r, np, err := readRec(c.b, c.p, n)
	if err != nil {
		return nil, err
	}
	c.p = np
	return r, nil
}
func (c *cur) u32() (int, error) {
	if c.p+4 > len(c.b) {
		return 0, fmt.Errorf("eof at %d", c.p)
	}
	v := int(int32(binary.LittleEndian.Uint32(c.b[c.p:])))
	c.p += 4
	return v, nil
}
func (c *cur) u16() (int, error) {
	if c.p+2 > len(c.b) {
		return 0, fmt.Errorf("eof at %d", c.p)
	}
	v := int(binary.LittleEndian.Uint16(c.b[c.p:]))
	c.p += 2
	return v, nil
}
func le32(b []byte, o int) int { return int(int32(binary.LittleEndian.Uint32(b[o:]))) }

// counted: rec(head) + u32 n + n × rec(elem)
func (c *cur) counted(head, elem int) error {
	if _, err := c.rec(head); err != nil {
		return err
	}
	n, err := c.u32()
	if err != nil {
		return err
	}
	if n < 0 || n > 100000 {
		return fmt.Errorf("bad count %d", n)
	}
	for i := 0; i < n; i++ {
		if _, err := c.rec(elem); err != nil {
			return err
		}
	}
	return nil
}

func (c *cur) container(d [3]int) error {
	for i := 0; i < d[0]*d[2]; i++ { // rows × cols cells of cellSize
		if _, err := c.rec(d[1]); err != nil {
			return fmt.Errorf("cell %d: %w", i, err)
		}
	}
	n, err := c.u32()
	if err != nil {
		return err
	}
	for i := 0; i < n; i++ {
		f, err := c.u16()
		if err != nil {
			return err
		}
		if f == 1 {
			if _, err := c.rec(0x18); err != nil {
				return err
			}
		} else if f != 0 {
			return fmt.Errorf("container slot flag %d", f)
		}
	}
	return c.freeList()
}

func (c *cur) freeList() error {
	e, err := c.u32()
	if err != nil {
		return err
	}
	if e > 0 {
		_, err = c.rec(e * 8)
	}
	return err
}

func (c *cur) equipment() error {
	eq, err := c.rec(0x1E)
	if err != nil {
		return err
	}
	for _, off := range []int{2, 6, 0xA, 0xE} { // item pointers → rec 0x12 each (0x47ED60)
		if le32(eq, off) != 0 {
			if _, err := c.rec(0x12); err != nil {
				return err
			}
		}
	}
	for k, off := range []int{0x12, 0x16, 0x1A} { // containers (0x47EDE0)
		if le32(eq, off) != 0 {
			if err := c.container(ContainerDims[k]); err != nil {
				return fmt.Errorf("container %d: %w", k, err)
			}
		}
	}
	return nil
}

// UnitStats summarises section 13.
type UnitStats struct {
	Slots, Live int
	K           map[int]int // per-unit-type long-run length (from unit definition) → count
	Records     [][]byte    // the 0x432-byte unit records of live units, in recno order
}

// parseUnit consumes one element; it discovers K (2×K raw longs whose length
// comes from the unit type definition) by requiring the next record prefix to be 0x24.
func (c *cur) unit(st *UnitStats) error {
	u, err := c.rec(0x432)
	if err != nil {
		return err
	}
	st.Records = append(st.Records, u)
	if le32(u, 0x33) != 0 {
		if _, err := c.rec(0x58); err != nil {
			return err
		}
	}
	if _, err := c.rec(0x3B); err != nil {
		return err
	}
	p, err := c.rec(4)
	if err != nil {
		return err
	}
	if le32(p, 0) != 0 {
		n, err := c.u32()
		if err != nil {
			return err
		}
		for i := 0; i < n; i++ {
			if _, err := c.rec(8); err != nil {
				return err
			}
		}
	}
	if le32(u, 0x1C1) != 0 {
		if err := c.equipment(); err != nil {
			return fmt.Errorf("equipment: %w", err)
		}
	}
	if le32(u, 0x2A1) != 0 {
		if err := c.counted(0x21, 0x21); err != nil {
			return err
		}
	}
	k := -1
	for cand := 0; cand <= 64; cand++ {
		q := c.p + 8*cand
		if q+2 <= len(c.b) && binary.LittleEndian.Uint16(c.b[q:]) == 0x24 {
			k = cand
			break
		}
	}
	if k < 0 {
		return fmt.Errorf("could not locate the 2K-long run")
	}
	st.K[k]++
	c.p += 8 * k
	for i := 0; i < 2; i++ {
		if err := c.counted(0x24, 0x24); err != nil {
			return err
		}
	}
	if le32(u, 0x335) != 0 {
		if _, err := c.u16(); err != nil {
			return err
		}
	}
	return nil
}

// ParseUnits validates section 13 completely.
func ParseUnits(raw []byte) (*UnitStats, error) {
	c := &cur{b: raw}
	st := &UnitStats{K: map[int]int{}}
	for i := 0; i < 9; i++ { // put_short(+0x2E); 4 × put_short(+0x30…); 4 × put_short(+0x38…)
		if _, err := c.u16(); err != nil {
			return st, err
		}
	}
	n, err := c.u32()
	if err != nil {
		return st, err
	}
	st.Slots = n
	for i := 1; i <= n; i++ {
		f, err := c.u16()
		if err != nil {
			return st, err
		}
		switch f {
		case 0:
		case 1:
			st.Live++
			if err := c.unit(st); err != nil {
				return st, fmt.Errorf("unit recno %d: %w", i, err)
			}
		default:
			return st, fmt.Errorf("recno %d: slot flag %d at %d", i, f, c.p-2)
		}
	}
	if err := c.freeList(); err != nil {
		return st, err
	}
	if c.p != len(raw) {
		return st, fmt.Errorf("section 13 consumed %d of %d bytes", c.p, len(raw))
	}
	return st, nil
}
