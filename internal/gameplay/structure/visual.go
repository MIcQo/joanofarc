package structure

import (
	"math"
	"path"
	"strings"
)

// Visual state of a structure (what the renderer draws): the model of the
// current damage level, the wall's fading ghost and add-model, their alphas and
// the tower fire. Everything is a function of the absolute game clock, so the
// picture does not depend on how the frames were cut.

// protoDir is the VFS directory of an object type code
// ("object\models_items\buildings\door\woodgate" -> "item/object/models_items/buildings/door").
func protoDir(code string) string {
	c := strings.ReplaceAll(strings.TrimSpace(code), "\\", "/")
	if c == "" {
		return ""
	}
	return path.Join("item", path.Dir(c))
}

// FadeAlpha is the alpha the model draw 0x5AB6E0 gives a fading model at
// clock: a = 0xFF + trunc(elapsed/1000 * 0xFF * rate) for a negative rate,
// clamped to 0..0xFF (model +0x34 = 0xFF is the start alpha; dis 0x5AB87B:
// fild elapsed, fdiv 1000.0, fimul +0x34, fmul +0x30, ftol). An inactive fade
// or rate 0 draws opaque (the draw skips the fade branch). visible is false
// once the fade is done (the item is deleted by its per-frame method; until
// then the last alpha is near 0) [H: drawn as hidden].
func FadeAlpha(f Fade, clock uint32) (alpha uint8, visible bool) {
	if !f.Active || f.Rate == 0 {
		return 0xFF, true
	}
	if f.Done(clock) {
		return 0, false
	}
	elapsed := float64(clock - f.Start)
	d := int64(elapsed / 1000.0 * 255 * float64(f.Rate)) // ftol truncates toward zero
	var a int64
	if f.Rate < 0 {
		a = d + 0xFF
		if a < 1 {
			a = 0
		}
	} else {
		a = min(d, 0xFF)
	}
	a = max(0, min(a, 0xFF))
	return uint8(a), true
}

// ModelAt is the model of a damage level (0x4A3F20): level 0 or an empty
// entry is the base Model.
func (p *Proto) ModelAt(level int) string {
	if level >= 1 && level <= len(p.Levels) {
		if m := p.Levels[level-1].Model; m != "" {
			return m
		}
	}
	return p.Model
}

// View is one model of a structure to draw.
type View struct {
	Model string
	// Alpha is 0..255 (255 opaque).
	Alpha uint8
	// Clip is the clip playing on the model and ClipStart its start stamp.
	Clip      string
	ClipStart uint32
	// Part: 0 the item model (+0x86), 1 the wall ghost (+0xD2), 2 the wall
	// add-model (+0xDA).
	Part int
}

// Views lists the models of s visible at clock, in draw order: the item
// model, then the wall ghost, then the wall add-model.
func (s *Structure) Views(clock uint32, out []View) []View {
	if s.Removed {
		return out
	}
	if a, ok := FadeAlpha(s.Fade, clock); ok {
		out = append(out, View{Model: s.Model(), Alpha: a, Clip: s.Clip, ClipStart: s.ClipStart})
	}
	if s.GhostLevel >= 0 {
		if a, ok := FadeAlpha(s.Ghost, clock); ok {
			out = append(out, View{Model: s.Proto.ModelAt(s.GhostLevel), Alpha: a, Part: 1})
		}
	}
	if s.AddLevel >= 0 {
		clip := "default"
		if s.AddFade.Active {
			clip = "f_idle" // 0x4A9180: switched to f_idle when the fade starts
		}
		if a, ok := FadeAlpha(s.AddFade, clock); ok {
			out = append(out, View{Model: s.Proto.ModelAt(s.AddLevel), Alpha: a, Clip: clip, ClipStart: s.AddStart, Part: 2})
		}
	}
	return out
}

// Tower fire emitter scripts (0x490110): towerfire.txt (+0x96) and
// towerfiresmoke.txt (+0x98), at the item position with the item yaw.
const (
	FireEmitter  = "towerfire"
	SmokeEmitter = "towerfiresmoke"
)

// YawDeg is the item yaw in degrees.
func (s *Structure) YawDeg() float32 { return float32(float64(s.Yaw) * 180 / math.Pi) }
