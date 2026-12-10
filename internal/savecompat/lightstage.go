package savecompat

import (
	"math"

	"joanofarc/internal/format/light"
)

// LightStageSize is one record of the light-system stage array (0x4A5BF0,
// d:\ww\lightsys.cpp): section 16 saves the current one.
const LightStageSize = 0x18C

// lightStageDefaults is what 0x617EE0 writes into +0x12C..+0x18B of a stage
// before the parser overwrites part of it (24 dwords of code constants).
var lightStageDefaults = [24]uint32{
	0x3c621965, 0x3c3923a3, 0x3c03126f, 0x36e9340c, 0x3745f89d, 0x37ccae9a,
	0x37a7c5ac, 0x37fba882, 0x3827c5ac, 0x381b3073, 0x38388ca4, 0x3888509c,
	0, 0x3d809d49, 0xbf7f7cee, 0x3f605bc0, 0x3f553261, 0x3f3ccccd,
	0x42c80000, 0x3e4ccccd, 0x3c23d70a, 0x3e99999a, 0x3f4ccccd, 0x3f800000,
}

const degToRad = 0.017453292519943295 // _DAT_009d37a8 (double pi/180)

// LightStageRec builds the 0x18C stage record the way 0x4A5BF0 parses a stage
// out of the .lgt (lights) and .sca (scattering) tables:
//
//	+0x00 char[0x40] stage name        +0x40 i16 light count (LightNum)
//	+0x42+0x1A*j  u8 type, u8 on, f32 red green blue alpha, f32 vdir hdir (rad)
//	+0x12C..      24 default dwords (0x617EE0), then
//	+0x15C f32[3] sun direction normalized, +0x168 f32[3] colour, +0x174 = 100.0,
//	+0x178 f32[5] Rayleigh, Mie, Inscattering, G, DistanceModifier
//
// A light that is off keeps only its flag byte (0).
func LightStageRec(name string, lightNum int, lights []light.LightEntry, sc light.ScatterStage) []byte {
	b := make([]byte, LightStageSize)
	copy(b[:0x3F], EncodeCP1252(name))
	put16(b, 0x40, uint16(lightNum))
	for j := 0; j < lightNum && j < len(lights); j++ {
		l := lights[j]
		base := 0x42 + 0x1A*j
		if !l.IsOn {
			continue
		}
		b[base+1] = 1
		b[base] = byte(l.Type)
		putF32(b, base+2, float32(int32(l.Red)))
		putF32(b, base+6, float32(int32(l.Green)))
		putF32(b, base+10, float32(int32(l.Blue)))
		putF32(b, base+14, float32(int32(l.Alpha)))
		putF32(b, base+0x12, float32(float64(l.VDir)*degToRad))
		putF32(b, base+0x16, float32(float64(l.HDir)*degToRad))
	}
	for i, v := range lightStageDefaults {
		put32(b, 0x12C+4*i, v)
	}
	for i, v := range [5]float32{sc.Rayleigh, sc.Mie, sc.Inscattering, sc.G, sc.DistanceModifier} {
		putF32(b, 0x178+4*i, v)
	}
	putF32(b, 0x168, sc.Red)
	putF32(b, 0x16C, sc.Green)
	putF32(b, 0x170, sc.Blue)
	putF32(b, 0x174, 100)
	d := sc.Direction
	if n := float32(math.Sqrt(float64(d[0]*d[0] + d[1]*d[1] + d[2]*d[2]))); n != 0 {
		d = [3]float32{d[0] / n, d[1] / n, d[2] / n}
	}
	for i, v := range d {
		putF32(b, 0x15C+4*i, v)
	}
	return b
}
