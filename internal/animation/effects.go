package animation

import "strings"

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
	Bone      int // library bone index (EffectBone maps it to the mesh), or -1 = world
	Flag      uint8
}

// EffectsForClip mirrors the consumer 0x5ABE30: effects fire once at clip
// start (not polled). Iteration is in file order and stops at the first effect
// with time > clipEnd; an effect fires iff clipStart <= time <= clipEnd.
// clipStart/clipEnd are clip descriptor +0x38/+0x3C (ms-like units). Unknown
// script names are skipped silently by the caller.
// The engine consumes the result in clipEffects (engine/particles.go).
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

// EffectBoneMap is the actordef bone table +0x14 that 0x5B0620 builds when a
// skinned model is loaded: mesh is the model's own skeleton (model +0x44,
// its .AM3, or a copy of lib's when it has none) and lib the skeleton
// (+0x144) of the library of the unit's first action row (0x4168D0(1) +0x6E).
// Bones are matched by tag, the bone-name registry id (0x5BA8B0, names
// compared by the case-insensitive 0x7C07B0), so a tag is the bone name and
// tag 0 is an anonymous bone (a rig built without a .AM3). nil means no
// table (0x5BA1D0 == 0): mesh has at least as many bones and lib's tags are
// all 0, or every non-zero lib tag equals the mesh tag at the same index, or
// the mesh tags are all 0. Otherwise (0x5BA300) entry i is i (for i < mesh
// bones, else EffectWorldRef) when either side has only 0 tags, else the
// first mesh bone whose tag is lib bone i's (0x5BA160), EffectWorldRef for
// none [C: dq 0x5B0620, 0x5BA1D0, 0x5BA300, 0x5BA160, 0x5BA8B0; dis
// 0x5B076D ecx = model +0x44].
func EffectBoneMap(mesh, lib *Skeleton) []int {
	if mesh == nil || lib == nil {
		return nil
	}
	meshZero, libZero := untagged(mesh), untagged(lib)
	if mesh.Len() >= lib.Len() {
		same := true
		for i, n := range lib.Names {
			if n != "" && !strings.EqualFold(mesh.Names[i], n) {
				same = false
				break
			}
		}
		if libZero || same || meshZero {
			return nil
		}
	}
	t := make([]int, lib.Len())
	for i, n := range lib.Names {
		t[i] = EffectWorldRef
		switch {
		case libZero || meshZero:
			if i < mesh.Len() {
				t[i] = i
			}
		case n != "":
			for j, m := range mesh.Names {
				if strings.EqualFold(m, n) {
					t[i] = j
					break
				}
			}
		}
	}
	return t
}

// untagged reports a skeleton whose bones all have tag 0 (no names).
func untagged(s *Skeleton) bool {
	for _, n := range s.Names {
		if n != "" {
			return false
		}
	}
	return true
}

// EffectBone is the bone an AM2 effect attaches to in 0x5ABE30: table[ref]
// when the actordef has a bone table (EffectBoneMap), else ref itself; -1 for
// a world effect. A ref outside the table or a table entry EffectWorldRef
// has no mesh bone (the original then indexes the node array 0x5CF8F0 with
// that value; every shipped AM2 effect ref is inside its library skeleton)
// and returns -1.
func EffectBone(table []int, ref int) int {
	if ref < 0 || table == nil {
		return ref
	}
	if ref >= len(table) || table[ref] == EffectWorldRef {
		return -1
	}
	return table[ref]
}

// ColourByte converts a 0..1 interpolated colour/alpha value to the material
// byte exactly as 0x5B5E40 does: (int)(v*255.0f), truncating (ghidra h6 Q3.19).
func ColourByte(v float32) uint8 {
	i := int32(v * 255.0)
	return uint8(i)
}
