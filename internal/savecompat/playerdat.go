package savecompat

import (
	"fmt"
)

// SAVE\<name>.dat, the profile file (writer 0x4C8810, reader 0x4C8BB0; the
// file object is opened without the record flag, so nothing carries a length
// prefix). Layout, in write order:
//
//	profile[0x48]            the profile struct as it is in memory (its
//	                         pointers +0x24 / +0x2C / +0x34 are heap addresses
//	                         the reader overwrites)
//	profile[0x20]            the first 0x20 bytes again (the name)
//	put_long  n              character count (profile +0x20)
//	n x code[0x20]           0x4C93E0: each entry's first 0x20 bytes
//	n x character            0x4C9460: code[0x20], the hero (0x4C9880:
//	                         rec[0x432], 0x47E5C0, 0x47E640 and the equipment
//	                         0x47E850 when +0x1C1 is set), put_short follower
//	                         count (+0x25) and that many heroes
//	put_short a, a x u16     id list A (profile +0x28 count, +0x2C data)
//	put_short b, b x u16     id list B (profile +0x30 count, +0x34 data)
//	put_short                command points (profile +0x40)
//
// The three counts and the tail are put_short here and put_long in section 14
// of a .SAV (0x4838E0); the hero grammar is the same. The reader allocates the
// list buffers only for a non-zero count, and reads the tail short into the
// dword +0x40 sign-extended.

// ParsePlayerDat decodes a profile file. The Profile's P and Name hold the two
// raw struct copies; CommandPts is the sign-extended tail short.
func ParsePlayerDat(b []byte) (*Profile, error) {
	r := NewReader(b, false)
	p := &Profile{}
	rec, err := r.ReadRec(ProfileSize)
	if err != nil {
		return nil, fmt.Errorf("profile file: %w", err)
	}
	copy(p.P[:], rec)
	if rec, err = r.ReadRec(ProfileNameSize); err != nil {
		return nil, fmt.Errorf("profile file name: %w", err)
	}
	copy(p.Name[:], rec)
	n, err := readSlotCount(r, "profile character")
	if err != nil {
		return nil, err
	}
	if n*ProfileNameSize > r.Remaining() {
		return nil, fmt.Errorf("profile file: %d characters overrun the file", n)
	}
	for i := 0; i < n; i++ {
		c, err := r.ReadRec(ProfileNameSize)
		if err != nil {
			return nil, err
		}
		var a [ProfileNameSize]byte
		copy(a[:], c)
		p.CharCodes = append(p.CharCodes, a)
	}
	for i := 0; i < n; i++ {
		var ch ProfileCharacter
		c, err := r.ReadRec(ProfileNameSize)
		if err != nil {
			return nil, err
		}
		copy(ch.Code[:], c)
		if ch.Hero, err = readHero(r); err != nil {
			return nil, fmt.Errorf("profile file character %d: %w", i+1, err)
		}
		cnt, err := r.ReadI16()
		if err != nil {
			return nil, err
		}
		for k := 0; k < int(cnt); k++ {
			h, err := readHero(r)
			if err != nil {
				return nil, fmt.Errorf("profile file character %d follower %d: %w", i+1, k+1, err)
			}
			ch.Heroes = append(ch.Heroes, h)
		}
		p.Characters = append(p.Characters, ch)
	}
	if p.List1, err = readShortList(r); err != nil {
		return nil, err
	}
	if p.List2, err = readShortList(r); err != nil {
		return nil, err
	}
	cp, err := r.ReadI16()
	if err != nil {
		return nil, err
	}
	p.CommandPts = uint32(int32(cp))
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("profile file left %d trailing bytes", r.Remaining())
	}
	return p, nil
}

// readShortList is the list read of 0x4C8BB0: get_short count, then count
// u16 values as one raw block (0x587650) when the count is not zero.
func readShortList(r *Reader) ([]uint16, error) {
	n, err := r.ReadI16()
	if err != nil {
		return nil, err
	}
	if n < 0 || int(n)*2 > r.Remaining() {
		return nil, fmt.Errorf("profile file: invalid id list count %d", n)
	}
	var out []uint16
	for i := 0; i < int(n); i++ {
		v, err := r.ReadU16()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// MarshalPlayerDat encodes a profile file (0x4C8810).
func MarshalPlayerDat(p *Profile) ([]byte, error) {
	if len(p.CharCodes) != len(p.Characters) {
		return nil, fmt.Errorf("profile file: %d char codes vs %d characters", len(p.CharCodes), len(p.Characters))
	}
	if len(p.List1) > 0x7FFF || len(p.List2) > 0x7FFF {
		return nil, fmt.Errorf("profile file: id list too long (%d / %d)", len(p.List1), len(p.List2))
	}
	w := NewWriter(false)
	w.WriteRec(p.P[:])
	w.WriteRec(p.Name[:])
	w.PutI32(int32(len(p.CharCodes)))
	for i := range p.CharCodes {
		w.WriteRec(p.CharCodes[i][:])
	}
	for i := range p.Characters {
		ch := &p.Characters[i]
		w.WriteRec(ch.Code[:])
		if err := writeHero(w, &ch.Hero); err != nil {
			return nil, err
		}
		if len(ch.Heroes) > 0x14 {
			return nil, fmt.Errorf("profile file: character %d has %d followers (20 slots)", i+1, len(ch.Heroes))
		}
		w.PutI16(int16(len(ch.Heroes)))
		for k := range ch.Heroes {
			if err := writeHero(w, &ch.Heroes[k]); err != nil {
				return nil, err
			}
		}
	}
	for _, l := range [2][]uint16{p.List1, p.List2} {
		w.PutI16(int16(len(l)))
		for _, v := range l {
			w.PutU16(v)
		}
	}
	w.PutI16(int16(p.CommandPts))
	return w.Bytes(), nil
}

// PlayerDatFromView builds the profile file of a profile view: the struct
// copy carries the name, the counts, gold (+0x38), play time (+0x3C) and
// command points (+0x40); its pointer fields are written as zero.
func PlayerDatFromView(v ProfileView) (*Profile, error) {
	s, err := ProfileFromView(v)
	if err != nil {
		return nil, err
	}
	p := s.Slots[0].Profile
	return &p, nil
}

// PlayerDatFromViewHead is PlayerDatFromView over the struct bytes of the
// profile as it was read (head, the file's first 0x48 bytes): 0x4C8810 writes
// the live struct, and after 0x4C8BB0 that struct is the file's header with
// the character pointer +0x24 zeroed for an empty table and the other fields
// rewritten by play. So the header bytes nobody writes (the name's tail after
// its NUL, the list pointers +0x2C / +0x34, the dword +0x44) are kept, the
// table pointer +0x24 keeps its file value only while characters exist (the
// reader's heap addresses cannot be reproduced; any value is overwritten on
// the next read), and the counts, gold, play time and command points come
// from the view. An unchanged profile re-encodes byte for byte.
func PlayerDatFromViewHead(v ProfileView, head *[ProfileSize]byte) (*Profile, error) {
	p, err := PlayerDatFromView(v)
	if err != nil || head == nil {
		return p, err
	}
	fresh := p.P
	p.P = *head
	if cstr(head[:ProfileNameSize]) != v.Name {
		copy(p.P[:ProfileNameSize], fresh[:ProfileNameSize])
	}
	for _, off := range [...]int{0x20, 0x28, 0x30, 0x38, 0x3C, 0x40} {
		put32(p.P[:], off, get32(fresh[:], off))
	}
	if len(v.Characters) == 0 {
		put32(p.P[:], 0x24, 0) // 0x4C8BB0: +0x24 = 0 for a zero count
	}
	copy(p.Name[:], p.P[:ProfileNameSize]) // the second block is the same memory
	return p, nil
}

// ViewFromPlayerDat decodes the profile view of a parsed profile file.
func ViewFromPlayerDat(p *Profile) ProfileView {
	return ProfileView{Name: cstr(p.Name[:]), Gold: int32(get32(p.P[:], 0x38)), PlayMs: int32(get32(p.P[:], 0x3C)),
		CommandPoints: int32(p.CommandPts), Characters: append([]ProfileCharacter(nil), p.Characters...),
		ListA: append([]uint16(nil), p.List1...), ListB: append([]uint16(nil), p.List2...)}
}
