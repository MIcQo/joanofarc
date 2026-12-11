package engine

import "math"

// byteSinTable is the quarter-wave table built by 0x576CB0: entry i is
// sin(i * pi/128) stored as float32 for i in 0..63, entry 64 is 1.0.
var byteSinTable = func() (t [65]float32) {
	for i := 0; i < 64; i++ {
		t[i] = float32(math.Sin(float64(i) * math.Pi / 128))
	}
	t[64] = 1
	return t
}()

// knockByteAngle is 0x5762C0: the low byte of __ftol(deg * 256/360)
// (constant 0x9D865C, truncation toward zero, negative angles wrap).
func knockByteAngle(deg float32) uint8 {
	return uint8(int32(math.Trunc(float64(deg) * float64(float32(256.0/360.0)))))
}

// byteCos is 0x576AC0 (quadrant switch on the top two bits).
func byteCos(b uint8) float32 {
	i := int(b & 0x3F)
	switch b & 0xC0 {
	case 0x00:
		return byteSinTable[0x40-i]
	case 0x40:
		return -byteSinTable[i]
	case 0x80:
		return -byteSinTable[0x40-i]
	default:
		return byteSinTable[i]
	}
}

// byteSin is 0x5768D0.
func byteSin(b uint8) float32 {
	i := int(b & 0x3F)
	switch b & 0xC0 {
	case 0x00:
		return byteSinTable[i]
	case 0x40:
		return byteSinTable[0x40-i]
	case 0x80:
		return -byteSinTable[i]
	default:
		return -byteSinTable[0x40-i]
	}
}
