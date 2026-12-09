package level

import (
	"encoding/binary"
	"fmt"
	"sort"
	"time"
)

// PLNVertexStride maps the .PLN vertex-format code to bytes per vertex (doc 04 §7).
var PLNVertexStride = map[int]int{
	1: 36, 2: 60, 3: 28, 4: 24, 5: 72, 6: 20, 7: 72, 8: 40,
}

const (
	tagPMAT = 0x54414D50
	tagPVTX = 0x58545650
	tagPTRI = 0x49525450
	tagPSTP = 0x50545350
	tagPEX1 = 0x31584550
	tagPEX2 = 0x32584550
	tagPEND = 0x444E4550
)

// PLNSector summarizes one precompiled terrain sector mesh in a .PLN cache file
// (used as a validation oracle against .gri heights; doc 04 §7, S07 §2).
type PLNSector struct {
	Name        string
	Index       int
	Format      int
	Verts       int
	Tris        int
	Mats        int
	BadTriIndex int
	VtxOff      int
	Stride      int
}

// ParsePLN decodes a .PLN terrain cache file (doc 04 §7).
func ParsePLN(b []byte) ([]PLNSector, error) {
	if v, err := readI32(b, 4); err != nil || v != 3 {
		return nil, fmt.Errorf("level/pln: format %d, expected 3", v)
	}
	n, err := readI32(b, 8)
	if err != nil || n <= 0 || n > 4096 || 16+40*(n+1) > len(b) {
		return nil, fmt.Errorf("level/pln: bad entry count %d", n)
	}
	type ent struct {
		idx, off int
		name     string
	}
	es := make([]ent, n+1)
	for i := range es {
		o := 16 + 40*i
		es[i] = ent{
			idx:  int(int16(binary.LittleEndian.Uint16(b[o+34 : o+36]))),
			off:  int(binary.LittleEndian.Uint32(b[o+36 : o+40])),
			name: cstr(b[o : o+34]),
		}
	}
	if es[n].off != len(b) {
		return nil, fmt.Errorf("level/pln: sentinel %d != file size %d", es[n].off, len(b))
	}
	ends := make([]int, 0, n+1)
	for _, e := range es {
		ends = append(ends, e.off)
	}
	sort.Ints(ends)
	nextOff := func(off int) int {
		i := sort.SearchInts(ends, off+1)
		if i < len(ends) {
			return ends[i]
		}
		return len(b)
	}

	var out []PLNSector
	for _, e := range es[:n] {
		if e.idx < 1 {
			continue
		}
		s, end, err := parsePLNSector(b, e.off)
		if err != nil {
			return nil, fmt.Errorf("level/pln sector %s: %w", e.name, err)
		}
		if end != nextOff(e.off) {
			return nil, fmt.Errorf("level/pln sector %s: ended at %d, next at %d", e.name, end, nextOff(e.off))
		}
		s.Index = e.idx
		out = append(out, s)
	}
	return out, nil
}

func parsePLNSector(b []byte, p int) (PLNSector, int, error) {
	var s PLNSector
	get := func() (int, error) {
		v, err := readI32(b, p)
		p += 4
		return v, err
	}
	expect := func(tag int, name string) error {
		v, err := get()
		if err != nil {
			return err
		}
		if v != tag {
			return fmt.Errorf("expected %s at %d", name, p-4)
		}
		return nil
	}

	if v, err := get(); err != nil || v != 1 {
		return s, p, fmt.Errorf("lead value %d", v)
	}
	if p+33 > len(b) {
		return s, p, fmt.Errorf("eof in sector name")
	}
	s.Name = cstr(b[p : p+33])
	p += 33

	var err error
	if s.Format, err = get(); err != nil {
		return s, p, err
	}
	stride, ok := PLNVertexStride[s.Format]
	if !ok {
		return s, p, fmt.Errorf("unknown vertex format %d", s.Format)
	}
	nMat, err := get()
	if err != nil || nMat < 0 || p+64*nMat > len(b) {
		return s, p, fmt.Errorf("bad matrix count %d", nMat)
	}
	p += 64 * nMat

	if err := expect(tagPMAT, "PMAT"); err != nil {
		return s, p, err
	}
	if s.Mats, err = get(); err != nil || s.Mats < 0 || s.Mats > 4096 {
		return s, p, fmt.Errorf("bad PMAT count %d", s.Mats)
	}
	for m := 0; m < s.Mats; m++ {
		p += 0x54
		for l := 0; l < 4; l++ {
			f, err := get()
			if err != nil {
				return s, p, err
			}
			if f != 0 {
				p += 33
			}
		}
	}

	if err := expect(tagPVTX, "PVTX"); err != nil {
		return s, p, err
	}
	p += 4
	if s.Verts, err = get(); err != nil || s.Verts < 0 || p+s.Verts*stride > len(b) {
		return s, p, fmt.Errorf("bad vertex count %d", s.Verts)
	}
	s.VtxOff, s.Stride = p, stride
	p += s.Verts * stride

	if err := expect(tagPTRI, "PTRI"); err != nil {
		return s, p, err
	}
	p += 4
	if s.Tris, err = get(); err != nil || s.Tris < 0 || p+8*s.Tris > len(b) {
		return s, p, fmt.Errorf("bad triangle count %d", s.Tris)
	}
	for i := 0; i < 3*s.Tris; i++ {
		if int(binary.LittleEndian.Uint16(b[p+2*i:p+2*i+2])) >= s.Verts {
			s.BadTriIndex++
		}
	}
	p += 8 * s.Tris

	if err := expect(tagPSTP, "PSTP"); err != nil {
		return s, p, err
	}
	flag, err := get()
	if err != nil {
		return s, p, err
	}
	if flag != 0 {
		p += 4 + 2*s.Mats
		m, err := get()
		if err != nil || m < 0 {
			return s, p, fmt.Errorf("bad PSTP count %d", m)
		}
		p += 2*m + 4
	}
	if err := expect(tagPEX1, "PEX1"); err != nil {
		return s, p, err
	}
	p += 4
	if err := expect(tagPEX2, "PEX2"); err != nil {
		return s, p, err
	}
	p += 4
	if err := expect(tagPEND, "PEND"); err != nil {
		return s, p, err
	}
	return s, p, nil
}

// UsePLN reports whether the stage loader takes terrain from the .PLN cache
// instead of building from the .GRI (joan.exe FUN_004F2F80; flag 0xA0B6AC is a
// constant 1): the .GRI must exist, the .PLN must be strictly newer than it
// (FUN_00590E20 > 0) and must parse (plnOK).
func UsePLN(griExists bool, plnMod, griMod time.Time, plnExists, plnOK bool) bool {
	return griExists && plnExists && plnMod.After(griMod) && plnOK
}
