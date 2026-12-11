package image

import (
	"encoding/binary"
	"testing"
)

// A 16-bit sheet with flags 0x41 and alpha mask 0xF000 is A4R4G4B4 whatever
// the header colour masks say (original 0x788229, i28 Q1).
func TestDDSA4R4G4B4MalformedMasks(t *testing.T) {
	b := make([]byte, 128+2)
	copy(b, "DDS ")
	h := b[4:]
	binary.LittleEndian.PutUint32(h[0:], 124)
	binary.LittleEndian.PutUint32(h[8:], 1)
	binary.LittleEndian.PutUint32(h[12:], 1)
	pf := h[72:]
	binary.LittleEndian.PutUint32(pf[0:], 32)
	binary.LittleEndian.PutUint32(pf[4:], 0x41)
	binary.LittleEndian.PutUint32(pf[12:], 16)
	binary.LittleEndian.PutUint32(pf[16:], 0xF000) // bad: R == alpha mask
	binary.LittleEndian.PutUint32(pf[20:], 0x00F0)
	binary.LittleEndian.PutUint32(pf[24:], 0x000F)
	binary.LittleEndian.PutUint32(pf[28:], 0xF000)
	binary.LittleEndian.PutUint32(h[104:], 0x1000)
	binary.LittleEndian.PutUint16(b[128:], 0xF0F0) // A=F R=0 G=F B=0
	tex, err := DecodeDDS(b)
	if err != nil {
		t.Fatal(err)
	}
	p := tex.Mips[0].Data
	if len(p) < 4 || p[0] != 0 || p[1] != 0xFF || p[2] != 0 || p[3] != 0xFF {
		t.Fatalf("pixel = %v, want RGBA 0,255,0,255", p)
	}
}
