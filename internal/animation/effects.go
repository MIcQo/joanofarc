package animation

// EffectDef is the layer-neutral form of an AM2 effect record (callers map
// from mesh.AM2Effect: Time, Ref, Script, Flag).
type EffectDef struct {
	Time   float32
	Ref    int32
	Script string
	Flag   uint8
}

// EffectLifetimeMs is how long a spawned AM2 effect emitter lives after its
// scheduled start (0x41BAF0: endTime = delay + 5000; ghidra h6 Q3.19).
const EffectLifetimeMs = 5000

// EffectWorldRef is the in-memory ref value for a world-positioned effect
// (file -1 becomes -999 = 0xFFFFFC19 in the original).
const EffectWorldRef = -999

// ScheduledEffect is one AM2 effect scheduled when a clip starts.
type ScheduledEffect struct {
	Script    string
	DelayMs   int // int(time - clip.start), truncated, relative to clip start
	ExpiresMs int // DelayMs + EffectLifetimeMs
	Bone      int // bone index (before the optional animdef remap), or -1 = world
	Flag      uint8
}

// EffectsForClip mirrors the consumer 0x5ABE30: effects fire once at clip
// start (not polled). Iteration is in file order and stops at the first effect
// with time > clipEnd; an effect fires iff clipStart <= time <= clipEnd.
// clipStart/clipEnd are clip descriptor +0x38/+0x3C (ms-like units). Unknown
// script names are skipped silently by the caller.
// TODO(ghidra h6 Q3.19): wire into the animator/particle system once the
// particle emitter scheduler exists.
func EffectsForClip(fx []EffectDef, clipStart, clipEnd float32) []ScheduledEffect {
	var out []ScheduledEffect
	for _, e := range fx {
		if e.Time > clipEnd {
			break
		}
		if e.Time < clipStart {
			continue
		}
		bone := int(e.Ref)
		if e.Ref == -1 || e.Ref == EffectWorldRef {
			bone = -1
		}
		d := int(e.Time - clipStart)
		out = append(out, ScheduledEffect{Script: e.Script, DelayMs: d, ExpiresMs: d + EffectLifetimeMs, Bone: bone, Flag: e.Flag})
	}
	return out
}

// ColourByte converts a 0..1 interpolated colour/alpha value to the material
// byte exactly as 0x5B5E40 does: (int)(v*255.0f), truncating (ghidra h6 Q3.19).
func ColourByte(v float32) uint8 {
	i := int32(v * 255.0)
	return uint8(i)
}
