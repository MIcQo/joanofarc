package engine

import (
	"encoding/binary"
	"math"

	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
)

// mirrorRecruitFacilities writes the live RECRUIT (class 3) state into the
// section 9 records of snap (rec[0x20] at obj+0x79, writer 0x480690, i64
// F5): list A / B presence flags and rows (rebuilt by 0x468790 only when list
// A has rows), the list ids +0x81 / +0x85, the linked spawner +0x91, the pool
// figure +0x93 = trunc(place pool - place max * 0.95), the recruit level
// +0x98 and the pending list +0x89 (always present after init 0x468410). The
// list A record field +0x8D (list record +0x27) is not modelled and stays 0
// [H]. The fresh builder numbers facilities in .pla order, the same order
// the live list uses, so slot i is live facility i+1.
func (m *missionScript) mirrorRecruitFacilities(snap *savecompat.FacilityArraySnapshot) {
	if m == nil || m.fac == nil || snap == nil {
		return
	}
	for i := range snap.Slots {
		sl := &snap.Slots[i]
		f := m.fac.get(i + 1)
		if !sl.Live || sl.Facility.Class != facClassRecruit || f == nil || f.Class != facClassRecruit ||
			sl.Facility.WriterKind != savecompat.FacilityWriterExtra20 || len(sl.Facility.Extra) != 0x20 {
			continue
		}

		ex := sl.Facility.Extra
		lists := [][][]byte{nil, nil, {}}
		if len(sl.Facility.SubLists) == 3 {
			lists = sl.Facility.SubLists
		}
		fs := m.State().Facilities[f.Recno]
		le := binary.LittleEndian
		if la, ok := m.fac.recruits.ByID(fs.Recruit[1]); ok && fs.Recruit[1] != 0 && len(la.Rows) > 0 {
			le.PutUint32(ex[0x08:], uint32(fs.Recruit[1]))
			le.PutUint32(ex[0x00:], 1)
			lists[0] = m.recruitListRows(la.Rows)
			if lb, ok := m.fac.recruits.ByID(fs.Recruit[2]); ok && fs.Recruit[2] != 0 {
				le.PutUint32(ex[0x0C:], uint32(fs.Recruit[2]))
				le.PutUint32(ex[0x04:], 1)
				lists[1] = m.recruitListRows(lb.Rows)
			}
			if la.Level > 0 {
				ex[0x1F] = byte(la.Level)
			}
		}
		if fs.RecruitLevel > 0 {
			ex[0x1F] = byte(fs.RecruitLevel)
		}
		le.PutUint16(ex[0x18:], uint16(f.link))
		if p, ok := m.ents.Places.Get(int32(f.Place)); ok && f.Place != 0 {
			pool, mx := rdI32(p.Raw[:], placeOffPool), rdI32(p.Raw[:], placeOffPoolMax)
			le.PutUint32(ex[0x1A:], uint32(int32(math.Trunc(float64(pool)-float64(mx)*0.95))))
		}
		le.PutUint32(ex[0x10:], 1)
		lists[2] = lists[2][:0]
		for _, r := range f.pending {
			row := make([]byte, 0xA)
			le.PutUint16(row[0:], uint16(r.Type))
			le.PutUint32(row[2:], uint32(r.Group))
			le.PutUint32(row[6:], uint32(r.N))
			lists[2] = append(lists[2], row)
		}
		sl.Facility.SubLists = lists
	}
}

// recruitListRows encodes RECRUIT.RES rows as the 10-byte save rows {i16
// type, f32 F, i32 N}; rows whose code names no unit type keep type 0 [H].
func (m *missionScript) recruitListRows(rows []resources.RecruitRow) [][]byte {
	out := make([][]byte, 0, len(rows))
	for _, r := range rows {
		row := make([]byte, 0xA)
		if m.utypes != nil {
			if ut, ok := m.utypes.ByCode(r.Code); ok {
				binary.LittleEndian.PutUint16(row[0:], uint16(ut.ID))
			}
		}
		binary.LittleEndian.PutUint32(row[2:], math.Float32bits(r.F))
		binary.LittleEndian.PutUint32(row[6:], uint32(int32(r.N)))
		out = append(out, row)
	}
	return out
}
