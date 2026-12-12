package rendering

import "math"

// GammaRamp is the renderer's gamma state (renderer +0x2EF brightness,
// +0x2F3 contrast, +0x2F7 gamma, +0x2FB/+0x2FF/+0x303 per-channel index
// offsets) that 0x602CD0 turns into the 3 x 256 16-bit table handed to
// IDirect3DDevice8::SetGammaRamp (vtable +0x48). The table applies to the
// whole presented frame, UI included.
type GammaRamp struct {
	Bright, Contrast, Gamma float32
	Off                     [3]int32
}

// DefaultGammaRamp is the state the device creation 0x5F6C00 writes:
// brightness 0, contrast 1, gamma 1, offsets R 20, G 15, B 7.
func DefaultGammaRamp() GammaRamp {
	return GammaRamp{Bright: 0, Contrast: 1, Gamma: 1, Off: [3]int32{20, 15, 7}}
}

// ConfigGammaRamp is the ramp after the start-up load: the option page
// constructor 0x748B10 (built by 0x73BA80 from the resource load 0x46F3A0)
// applies the CONFIG video values (+0xA8 brightness, +0xAC contrast, +0xB0
// gamma) through 0x602A50 / 0x602AD0 / 0x602B50 and builds the table
// (0x602CD0), keeping the device offsets.
func ConfigGammaRamp(bright, contrast, gamma float32) GammaRamp {
	r := DefaultGammaRamp()
	r.Bright, r.Contrast, r.Gamma = ClampBrightness(bright), ClampContrast(contrast), ClampGamma(gamma)
	return r
}

// ClampBrightness is 0x602A50: outside -1..1 -> -1 / 1.
func ClampBrightness(b float32) float32 {
	switch {
	case !(b >= -1):
		return -1
	case b > 1:
		return 1
	}
	return b
}

// ClampContrast is 0x602AD0: below 0 -> 0.5, above 3 -> 3.
func ClampContrast(c float32) float32 {
	switch {
	case !(c >= 0):
		return 0.5
	case c > 3:
		return 3
	}
	return c
}

// ClampGamma is the gamma setter 0x602B50: below 0 -> 0.5, above 6 -> 6.
func ClampGamma(g float32) float32 {
	switch {
	case g < 0:
		return 0.5
	case g > 6:
		return 6
	}
	return g
}

// Entry is the table value of channel ch (0 R, 1 G, 2 B) at index i of
// 0x602CD0: x = 128 * bright + (i + off) * contrast, clamped to >= 0;
// v = 65535 * pow(x / 255, 1 / gamma), clamped to 0..65535 and truncated.
func (r GammaRamp) Entry(ch, i int) uint16 {
	x := float32(128.0*float64(r.Bright)) + float32(i+int(r.Off[ch]))*r.Contrast
	if x < 0 {
		x = 0
	}
	p := float32(math.Pow(float64(x/255.0), float64(float32(1.0)/r.Gamma)))
	v := float32(65535) * p
	switch {
	case v < 0:
		return 0
	case v > 65535:
		return 65535
	}
	return uint16(int32(v))
}

// Identity reports whether the table maps every index i to i * 257 within
// one 8-bit step (no visible change, the post pass can be skipped).
func (r GammaRamp) Identity() bool {
	for ch := 0; ch < 3; ch++ {
		for i := 0; i < 256; i++ {
			d := int(r.Entry(ch, i)>>8) - i
			if d < -1 || d > 1 {
				return false
			}
		}
	}
	return true
}
