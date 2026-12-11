package savecompat

import (
	"encoding/binary"
	"math"
)

// CONFIG.DAT layout (g6 Q1.4): a raw dump of the options object at 0xA57FB8,
// bytes [0, 0xB05). File offset == object offset.
const (
	ConfigSize        = 0xB05
	ConfigOffBindFlag = 0xB4 // "use stored key bindings"
	ConfigOffBindings = 0xB5
	KeyBindingCount   = 55
	KeyBindingSize    = 0x30
)

// Confirmed / strong-inference field offsets.
const (
	ConfigOffDifficulty   = 0x0A // u8 0..3
	ConfigOffProfileName  = 0x17 // char[21], Windows-1252 NUL-terminated
	ConfigOffProfileIdx   = 0x2E
	ConfigOffTooltip      = 0x37 // u8 tooltip mode, default 2 (i39 1.6)
	ConfigOffSFXMaster    = 0x40 // u8 sound-effects master switch, default 1
	ConfigOffAdapter      = 0x7E // i32 preferred D3D adapter ordinal, default 0
	ConfigOffTextureLevel = 0x92 // u8 texture detail = texture folder search order, default 1
	ConfigOffMipFilter    = 0x96 // u8 mip filter, default 1
	ConfigOffViewDist     = 0x98 // i32, 1025..16385
	ConfigOffQuality      = 0x9C
	ConfigOffGrassOn      = 0x9F
	ConfigOffGrassDist    = 0xA0 // i32 0..2000 (slider*20); 0 forces grass off
	ConfigOffGrassDensity = 0xA4 // i32 0..100
	ConfigOffWidth        = 0x82
	ConfigOffHeight       = 0x86
	ConfigOffDepth        = 0x8A
	ConfigOffRefresh      = 0x8E
)

// ConfigDat is the raw options object. Unknown bytes round-trip verbatim.
type ConfigDat struct {
	Raw [ConfigSize]byte
}

// KeyBinding holds the only bytes of a 0x30-byte entry the game restores
// (0x4CC220); bytes +0..0x21 are stale name/pointers and ignored.
type KeyBinding struct {
	B22, B23      uint8
	U24, U28, U2C uint32
}

func (c *ConfigDat) u32(off int) uint32 { return binary.LittleEndian.Uint32(c.Raw[off:]) }
func (c *ConfigDat) put32(off int, v uint32) {
	binary.LittleEndian.PutUint32(c.Raw[off:], v)
}
func (c *ConfigDat) put16(off int, v uint16) {
	binary.LittleEndian.PutUint16(c.Raw[off:], v)
}

func (c *ConfigDat) Difficulty() uint8        { return c.Raw[ConfigOffDifficulty] }
func (c *ConfigDat) ViewDistance() int32      { return int32(c.u32(ConfigOffViewDist)) }
func (c *ConfigDat) Width() int32             { return int32(c.u32(ConfigOffWidth)) }
func (c *ConfigDat) Height() int32            { return int32(c.u32(ConfigOffHeight)) }
func (c *ConfigDat) GrassEnabled() bool       { return c.Raw[ConfigOffGrassOn] != 0 }
func (c *ConfigDat) GrassDrawDistance() int32 { return int32(c.u32(ConfigOffGrassDist)) }
func (c *ConfigDat) GrassDensity() int32      { return int32(c.u32(ConfigOffGrassDensity)) }
func (c *ConfigDat) ProfileIndex() uint16 {
	return binary.LittleEndian.Uint16(c.Raw[ConfigOffProfileIdx:])
}
func (c *ConfigDat) BindingsStored() bool { return c.Raw[ConfigOffBindFlag] != 0 }
func (c *ConfigDat) Gamma() (b, ct, g float32) {
	f := func(o int) float32 { return math.Float32frombits(c.u32(o)) }
	return f(0xA8), f(0xAC), f(0xB0)
}

// ProfileName returns the current profile name (Windows-1252 decoded).
func (c *ConfigDat) ProfileName() string {
	b := c.Raw[ConfigOffProfileName : ConfigOffProfileName+21]
	for i, v := range b {
		if v == 0 {
			b = b[:i]
			break
		}
	}
	return DecodeCP1252(b)
}

// SetProfileName stores name (Windows-1252, max 20 bytes + NUL).
func (c *ConfigDat) SetProfileName(name string) {
	dst := c.Raw[ConfigOffProfileName : ConfigOffProfileName+21]
	clear(dst)
	enc := EncodeCP1252(name)
	if len(enc) > 20 {
		enc = enc[:20]
	}
	copy(dst, enc)
}

// Bindings returns the stored key bindings, or nil when +0xB4 == 0.
func (c *ConfigDat) Bindings() []KeyBinding {
	if !c.BindingsStored() {
		return nil
	}
	out := make([]KeyBinding, KeyBindingCount)
	for i := range out {
		e := c.Raw[ConfigOffBindings+i*KeyBindingSize:]
		out[i] = KeyBinding{
			B22: e[0x22], B23: e[0x23],
			U24: binary.LittleEndian.Uint32(e[0x24:]),
			U28: binary.LittleEndian.Uint32(e[0x28:]),
			U2C: binary.LittleEndian.Uint32(e[0x2C:]),
		}
	}
	return out
}

// SetBindings writes up to 55 entries and sets +0xB4 = 1; stale bytes
// +0..0x21 of each entry are written as 0.
func (c *ConfigDat) SetBindings(b []KeyBinding) {
	clear(c.Raw[ConfigOffBindings:])
	c.Raw[ConfigOffBindFlag] = 1
	for i := 0; i < len(b) && i < KeyBindingCount; i++ {
		e := c.Raw[ConfigOffBindings+i*KeyBindingSize:]
		e[0x22], e[0x23] = b[i].B22, b[i].B23
		binary.LittleEndian.PutUint32(e[0x24:], b[i].U24)
		binary.LittleEndian.PutUint32(e[0x28:], b[i].U28)
		binary.LittleEndian.PutUint32(e[0x2C:], b[i].U2C)
	}
}

// DefaultConfig applies the constructor defaults 0x459EC0, 0x459F30, 0x459FB0,
// 0x45A010. cpuMHz selects the CPU-dependent quality/grass defaults.
func DefaultConfig(cpuMHz float64) *ConfigDat {
	c := &ConfigDat{}
	r := &c.Raw
	m := cpuMHz
	c.put32(0x00, 1)
	r[0x04], r[0x05] = 1, 1
	c.put16(0x06, 0x2D)
	r[0x08], r[0x09], r[0x0A], r[0x0F] = 1, 2, 1, 0
	c.put32(0x10, 0x14)
	c.SetProfileName("Player")
	r[0x2D] = 1
	c.put32(0x2E, 1)
	r[0x33], r[0x34] = 1, 5
	c.put16(0x35, 3)
	r[0x37], r[0x39] = 2, 1
	c.put16(0x3A, 0x4D)
	c.put16(0x3C, 0x27)
	c.put16(0x3E, 100)
	r[0x40] = 1
	c.put16(0x41, 100)
	r[0x43] = 1
	copy(r[0x44:], []byte{1, 1, 1, 1, 1, 0, 1, 1, 1, 1, 1})
	c.put32(0x4F, 0x14)
	c.put32(0x57, 100)
	c.put32(0x5B, 100)
	c.put32(0x5F, 0x5A)
	c.put32(0x63, 100)
	c.put32(0x67, 0x46)
	c.put32(0x6B, 3)
	c.put32(0x76, math.Float32bits(90))
	// Mouse sensitivity +0x6F default 0.0 (zero bytes), invert +0x73 = 0,
	// riding mode +0x74 = 0, melee auto-target +0x75 = 0 (On).
	c.put32(ConfigOffWidth, 1024)
	c.put32(ConfigOffHeight, 768)
	c.put32(ConfigOffDepth, 32)
	c.put32(ConfigOffRefresh, 60)
	copy(r[0x92:], []byte{1, 2, 3, 5, 1, 1})
	c.put32(ConfigOffViewDist, 0x2001)
	switch {
	case m < 1001:
		r[ConfigOffQuality] = 1
	case m < 1501:
		r[ConfigOffQuality] = 2
	default:
		r[ConfigOffQuality] = 3
	}
	if m >= 1001 {
		r[0x9D] = 1
	}
	r[0x9E] = 1
	if m >= 701 {
		r[ConfigOffGrassOn] = 1
	}
	count, rng := int32(800), int32(0x32)
	switch {
	case m < 701:
		count, rng = 500, 30
	case m < 2000:
		count = (int32((m-700)*11)/0x514 + 5) * 100
		rng = (int32((m-700)*5)/0x514 + 3) * 10
	default:
		count, rng = 1600, 80
	}
	c.put32(ConfigOffGrassDist, uint32(count))
	c.put32(ConfigOffGrassDensity, uint32(rng))
	c.put32(0xA8, math.Float32bits(-0.2))
	c.put32(0xAC, math.Float32bits(1.1))
	c.put32(0xB0, math.Float32bits(1.0))
	return c
}

// LoadConfig mirrors 0x45AAF0: a file whose size is not exactly 0xB05 yields
// DefaultConfig and firstRun = true; otherwise the bytes are copied and
// +0x14..+0x16 are zeroed.
// TODO(ghidra g6 Q1.4): the 0x45B240 hardware downgrade is intentionally not applied.
func LoadConfig(b []byte, cpuMHz float64) (cfg *ConfigDat, firstRun bool) {
	if len(b) != ConfigSize {
		return DefaultConfig(cpuMHz), true
	}
	c := &ConfigDat{}
	copy(c.Raw[:], b)
	c.Raw[0x14], c.Raw[0x15], c.Raw[0x16] = 0, 0, 0
	return c, false
}

// Marshal returns the 0xB05 raw bytes (no prefixes).
func (c *ConfigDat) Marshal() []byte {
	out := make([]byte, ConfigSize)
	copy(out, c.Raw[:])
	return out
}

// Options-menu fields (docs/ghidra/h5-ui.md Q1.17/Q1.16). All edits are applied
// live by the original; file offset == object offset.
const (
	ConfigOffMusicVol    = 0x3A // u16 0..100, default 77
	ConfigOffEnvVol      = 0x3C // u16 0..100, default 39
	ConfigOffDeadVoice   = 0x3E // u16 default 100, no widget and no reader
	ConfigOffSoundVol    = 0x41 // u16 0..100, default 100
	ConfigOffSound3D     = 0x43 // u8 0/1, default 1
	ConfigOffInputMethod = 0x6B // i32: 0 keyboard, 3 keyboard+mouse, 1 gamepad
	ConfigOffMouseSens   = 0x6F // f32 [-1,1], default 0.0
	ConfigOffInvertMouse = 0x73 // u8 0 normal, 1 inverted
	ConfigOffRidingMode  = 0x74 // u8 0 = Mode A, 1 = Mode B
	ConfigOffMeleeAuto   = 0x75 // u8 raw 0 = On, 1 = Off [polarity of reader unverified]
	ConfigOffRidingAngle = 0x76 // f32 degrees 0..180, default 90
	ConfigOffBrightness  = 0xA8 // f32 -1..1 = (slider-50)*0.02, default -0.2
	ConfigOffContrast    = 0xAC // f32 0.5..3.0, default 1.1
	ConfigOffGamma       = 0xB0 // f32 0.5..6.0, default 1.0
	ConfigOffWaterRefl   = 0x9D // u8
	ConfigOffBumpWater   = 0x9E // u8
)

// Input methods stored at +0x6B.
const (
	InputKeyboard      = 0
	InputKeyboardMouse = 3
	InputGamepad       = 1
)

// ConfigOptionKind is the storage type of an option.
type ConfigOptionKind uint8

const (
	OptU8 ConfigOptionKind = iota
	OptU16
	OptI32
	OptF32
)

// ConfigOption describes one options-widget field. Default is the value left
// by 0x45A010 and its callees for a CPU-independent field (CPU-dependent ones
// are produced by DefaultConfig).
type ConfigOption struct {
	Name     string
	Offset   int
	Kind     ConfigOptionKind
	Min, Max float64
	Default  float64
}

// ConfigOptions is the table of named options (ranges from the widget code).
var ConfigOptions = []ConfigOption{
	{"MusicVolume", ConfigOffMusicVol, OptU16, 0, 100, 77},
	{"EnvironmentVolume", ConfigOffEnvVol, OptU16, 0, 100, 39},
	{"SoundVolume", ConfigOffSoundVol, OptU16, 0, 100, 100},
	{"Sound3D", ConfigOffSound3D, OptU8, 0, 1, 1},
	{"Brightness", ConfigOffBrightness, OptF32, -1, 1, -0.2},
	{"Contrast", ConfigOffContrast, OptF32, 0.5, 3, 1.1},
	{"Gamma", ConfigOffGamma, OptF32, 0.5, 6, 1},
	{"DrawDistance", ConfigOffViewDist, OptI32, 0x401, 0x4001, 0x2001},
	{"GrassEnabled", ConfigOffGrassOn, OptU8, 0, 1, 0},            // CPU dependent
	{"GrassDrawDistance", ConfigOffGrassDist, OptI32, 0, 2000, 0}, // CPU dependent
	{"GrassDensity", ConfigOffGrassDensity, OptI32, 0, 100, 0},    // CPU dependent
	{"ShadowLevel", ConfigOffQuality, OptU8, 0, 3, 0},             // CPU dependent
	{"InputMethod", ConfigOffInputMethod, OptI32, 0, 3, InputKeyboardMouse},
	{"MouseSensitivity", ConfigOffMouseSens, OptF32, -1, 1, 0},
	{"InvertMouse", ConfigOffInvertMouse, OptU8, 0, 1, 0},
	{"RidingCameraAngle", ConfigOffRidingAngle, OptF32, 0, 180, 90},
	{"RidingMode", ConfigOffRidingMode, OptU8, 0, 1, 0},
	{"MeleeAutoTargetOff", ConfigOffMeleeAuto, OptU8, 0, 1, 0},
	{"GameLevel", ConfigOffDifficulty, OptU8, 0, 3, 1},
}

// ConfigOptionByName looks an option up by name.
func ConfigOptionByName(name string) (ConfigOption, bool) {
	for _, o := range ConfigOptions {
		if o.Name == name {
			return o, true
		}
	}
	return ConfigOption{}, false
}

// Get reads option o as a float64.
func (c *ConfigDat) Get(o ConfigOption) float64 {
	switch o.Kind {
	case OptU8:
		return float64(c.Raw[o.Offset])
	case OptU16:
		return float64(binary.LittleEndian.Uint16(c.Raw[o.Offset:]))
	case OptI32:
		return float64(int32(c.u32(o.Offset)))
	default:
		return float64(math.Float32frombits(c.u32(o.Offset)))
	}
}

// Set clamps v to the option's range and stores it.
func (c *ConfigDat) Set(o ConfigOption, v float64) {
	v = max(o.Min, min(o.Max, v))
	switch o.Kind {
	case OptU8:
		c.Raw[o.Offset] = uint8(v)
	case OptU16:
		c.put16(o.Offset, uint16(v))
	case OptI32:
		c.put32(o.Offset, uint32(int32(v)))
	default:
		c.put32(o.Offset, math.Float32bits(float32(v)))
	}
}

// MouseSensitivity returns +0x6F in [-1,1] (default 0.0).
func (c *ConfigDat) MouseSensitivity() float32 {
	return max(-1, min(1, math.Float32frombits(c.u32(ConfigOffMouseSens))))
}

// MouseTurnScale is the per-count multiplier (sens+1)*0.7+0.2 used by both
// mouse paths (h5 Q1.17); sens -1 -> 0.2, 0 -> 0.9, +1 -> 1.6.
func (c *ConfigDat) MouseTurnScale() float64 { return (float64(c.MouseSensitivity())+1)*0.7 + 0.2 }

func (c *ConfigDat) MusicVolume() uint16 {
	return binary.LittleEndian.Uint16(c.Raw[ConfigOffMusicVol:])
}
func (c *ConfigDat) EnvVolume() uint16 { return binary.LittleEndian.Uint16(c.Raw[ConfigOffEnvVol:]) }
func (c *ConfigDat) SoundVolume() uint16 {
	return binary.LittleEndian.Uint16(c.Raw[ConfigOffSoundVol:])
}
func (c *ConfigDat) Sound3D() bool      { return c.Raw[ConfigOffSound3D] != 0 }
func (c *ConfigDat) InputMethod() int32 { return int32(c.u32(ConfigOffInputMethod)) }
func (c *ConfigDat) InvertMouse() bool  { return c.Raw[ConfigOffInvertMouse] != 0 }
func (c *ConfigDat) RidingMode() uint8  { return c.Raw[ConfigOffRidingMode] }
func (c *ConfigDat) RidingCameraAngle() float32 {
	return math.Float32frombits(c.u32(ConfigOffRidingAngle))
}

// MeleeAutoTarget reports whether melee auto-targeting is on (raw 0 = On).
// TODO(ghidra h5 Q1.17): reader polarity unverified.
func (c *ConfigDat) MeleeAutoTarget() bool { return c.Raw[ConfigOffMeleeAuto] == 0 }

// SliderToBrightness etc. map the 0..100 options sliders to stored values.
func SliderToBrightness(s int) float32 { return float32(s-50) * 0.02 }
func SliderToContrast(s int) float32 {
	if s <= 50 {
		return float32(s)*0.01 + 0.5
	}
	return float32(s-50)*0.04 + 1.0
}
func SliderToGamma(s int) float32 {
	switch {
	case s <= 50:
		return float32(s)*0.01 + 0.5
	case s <= 75:
		return float32(s-50)*0.08 + 1.0
	default:
		return float32(s-75)*0.12 + 3.0
	}
}

// SliderToDrawDistance maps the 0..20 slider to the stored view distance.
func SliderToDrawDistance(s int) int32 { return int32(s)*0x3C00/20 + 0x401 }

// Tooltip modes of +0x37 (readers 0x488C00, 0x489400).
const (
	TooltipOff    = 0 // no tooltips
	TooltipLevel1 = 1 // level 1 after 200 ms hover
	TooltipFull   = 2 // level 1 after 200 ms, level 2 after 800 ms
)

// TooltipMode is CONFIG +0x37 (0 off, 1 level 1, 2 levels 1 and 2).
func (c *ConfigDat) TooltipMode() uint8 { return c.Raw[ConfigOffTooltip] }

// TooltipLevelAt is the tooltip level shown after hoverMs of hovering under
// the current mode: 0 none, 1 after 200 ms, 2 after 800 ms (mode 2 only).
func (c *ConfigDat) TooltipLevelAt(hoverMs int) int {
	switch c.TooltipMode() {
	case 0:
		return 0
	case 1:
		if hoverMs >= 200 {
			return 1
		}
		return 0
	}
	switch {
	case hoverMs >= 800:
		return 2
	case hoverMs >= 200:
		return 1
	}
	return 0
}

// SFXEnabled is the sound-effects master switch +0x40: 0 stops the SFX queue
// and makes every play call return 0 (0x490EB0, 0x59EBD0, 0x59E400, 0x59E460).
func (c *ConfigDat) SFXEnabled() bool { return c.Raw[ConfigOffSFXMaster] != 0 }

// AdapterOrdinal is +0x7E: the D3D adapter preferred by the mode search
// (0x5F6C00, with the refresh rate at +0x8E).
func (c *ConfigDat) AdapterOrdinal() int32 { return int32(c.u32(ConfigOffAdapter)) }

// TextureDetail is +0x92 (0 low, 1 medium, 2 high), the search order of the
// texture folders (0x608E10): 0 TEXTUREL, TEXTURE, TEXTUREH; 1 TEXTURE,
// TEXTUREL, TEXTUREH; 2 TEXTUREH, TEXTURE, TEXTUREL. The values equal
// resources.TextureQuality, so SearchDirs gives the order. Values above 2
// read as medium [H: the original's default arm].
func (c *ConfigDat) TextureDetail() uint8 {
	if v := c.Raw[ConfigOffTextureLevel]; v <= 2 {
		return v
	}
	return 1
}

// D3DMipFilter is the D3DTSS_MIPFILTER value of +0x96 (0x5FEC90):
// (value != 0) + 1, so 1 = point and 2 = linear (trilinear).
func (c *ConfigDat) D3DMipFilter() int {
	if c.Raw[ConfigOffMipFilter] != 0 {
		return 2
	}
	return 1
}
