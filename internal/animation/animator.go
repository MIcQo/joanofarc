package animation

import "math"

// PlayOptions controls how Animator.Play starts a clip.
type PlayOptions struct {
	// Loop wraps the clip time at the clip's end; otherwise the last pose holds
	// and Finished reports true.
	Loop bool
	// PinRoot keeps the root bone's x/y at its first key for the whole clip
	// (the original rewrites the Bip01 keys in place, 0x417F20, and applies the
	// removed travel to the unit body as root motion; see RootDelta). The same
	// offset is removed from every bone, because .AM2 keys are model-space.
	PinRoot bool
	// BlendMs is the cross-fade into the new clip (the action table's
	// BLEND_TIME). 0 switches immediately.
	BlendMs int
	// StartOffsetMs puts the clip start this many ms after the Play (the
	// clip starter 0x4FF9F0 plays the looping idles 1/4/7 at clock +
	// rand(5)*200, IdleStartOffsetMs) [C i65 8]. Until the start the clip
	// holds its first frame [H: the original's elapsed time is unsigned and
	// the phase of a start in the future is not settled]; the blend runs
	// from the Play.
	StartOffsetMs int
	// Action is the action id of the clip (unit +0x215), kept so the next
	// start can read it as the previous action +0x219 (Animator.Action);
	// -1 when the row has no known id.
	Action int
}

// Animator plays one clip at a time on a rig, in integer milliseconds driven
// by the simulation clock (33/33/34 ms per tick, doc 07 §4).
//
// BLEND_TIME (S05 §3c) is a linear cross-fade [S]: when a clip starts, the
// current (possibly still blending) pose is captured, and over BlendMs the
// output moves linearly from that snapshot to the new clip, which plays from
// its start. Capturing the pose means an interrupted blend restarts from what
// is on screen, with no blend stack.
type Animator struct {
	rig *Rig

	lib     *Library
	clip    Clip
	loop    bool
	pinRoot bool
	playing bool
	elapsed int // ms since the clip start (not wrapped)
	delay   int // ms left before the clip starts (PlayOptions.StartOffsetMs)
	action  int // PlayOptions.Action of the last Play (-1 before any)

	from         []Affine // pose captured at the last Play with BlendMs > 0
	blendMs      int
	blendElapsed int

	pose, scratch []Affine
	sc            sampleScratch

	// fromReach/fromScale bound the pose captured in from (see Reach).
	fromReach, fromScale float32
	fromReachOK          bool
}

// NewAnimator creates an animator for rig. Until a clip plays, the pose is
// Identity for every bone.
func NewAnimator(rig *Rig) *Animator {
	n := rig.Bones()
	a := &Animator{rig: rig, from: make([]Affine, n), pose: make([]Affine, n), scratch: make([]Affine, n), fromScale: 1, fromReachOK: true, action: -1}
	for i := range a.pose {
		a.pose[i] = Identity
	}
	return a
}

// Rig returns the animator's rig.
func (a *Animator) Rig() *Rig { return a.rig }

// Play starts clip of lib from its beginning.
func (a *Animator) Play(lib *Library, clip Clip, opts PlayOptions) {
	if a.playing && opts.BlendMs > 0 {
		r, sc, ok := a.Reach()
		copy(a.from, a.Pose())
		a.fromReach, a.fromScale, a.fromReachOK = r, sc, ok
		a.blendMs, a.blendElapsed = opts.BlendMs, 0
	} else {
		a.blendMs, a.blendElapsed = 0, 0
	}
	a.lib, a.clip, a.loop, a.pinRoot, a.playing, a.elapsed = lib, clip, opts.Loop, opts.PinRoot, true, 0
	a.delay, a.action = max(opts.StartOffsetMs, 0), opts.Action
}

// Action is the PlayOptions.Action of the last Play: the unit's current
// action id, which a new start reads as its previous action (+0x219); -1
// before the first Play.
func (a *Animator) Action() int { return a.action }

// Clip returns the playing clip and its library.
func (a *Animator) Clip() (*Library, Clip, bool) { return a.lib, a.clip, a.playing }

// Step is the clip-local time span one Advance covered.
type Step struct {
	FromMs, ToMs int // elapsed ms since Play before and after the advance (not wrapped)
	DurationMs   float32
	Loop         bool
}

// Spans returns the covered clip-local intervals [from, to) in ms, split at
// loop wraps (non-looping clips are not clamped, so events past the end of
// the clip are still reported once).
func (s Step) Spans() [][2]float32 {
	from, to := float32(s.FromMs), float32(s.ToMs)
	if !s.Loop || s.DurationMs <= 0 || to <= from {
		return [][2]float32{{from, to}}
	}
	d := float64(s.DurationMs)
	var out [][2]float32
	for cycle := math.Floor(float64(from) / d); cycle*d < float64(to); cycle++ {
		lo := math.Max(float64(from), cycle*d) - cycle*d
		hi := math.Min(float64(to), (cycle+1)*d) - cycle*d
		if hi > lo {
			out = append(out, [2]float32{float32(lo), float32(hi)})
		}
	}
	return out
}

// Advance moves the playback and the blend forward by dtMs.
func (a *Animator) Advance(dtMs int) Step {
	st := Step{FromMs: a.elapsed, DurationMs: a.clip.DurationMs(), Loop: a.loop}
	if dtMs > 0 && a.playing {
		if a.blendMs > 0 {
			a.blendElapsed = min(a.blendElapsed+dtMs, a.blendMs)
		}
		d := dtMs
		if a.delay > 0 { // a start in the future: the clip waits first
			w := min(a.delay, d)
			a.delay -= w
			d -= w
		}
		a.elapsed += d
	}
	st.ToMs = a.elapsed
	return st
}

// ElapsedMs returns the ms since Play (not wrapped).
func (a *Animator) ElapsedMs() int { return a.elapsed }

// LocalMs returns the clip-local time: wrapped for looping clips, clamped to
// the clip end otherwise.
func (a *Animator) LocalMs() float32 {
	d := a.clip.DurationMs()
	t := float32(a.elapsed)
	if a.loop && d > 0 {
		return float32(math.Mod(float64(a.elapsed), float64(d)))
	}
	return clampF(t, 0, d)
}

// Looping reports whether the playing clip wraps at its end.
func (a *Animator) Looping() bool { return a.loop }

// Finished reports whether a non-looping clip has reached its end.
func (a *Animator) Finished() bool {
	return a.playing && !a.loop && float32(a.elapsed) >= a.clip.DurationMs()
}

// BlendWeight returns the weight of the playing clip in the output pose
// (1 when no cross-fade is running).
func (a *Animator) BlendWeight() float32 {
	if a.blendMs <= 0 || a.blendElapsed >= a.blendMs {
		return 1
	}
	return float32(a.blendElapsed) / float32(a.blendMs)
}

// Pose evaluates the current pose, indexed by rig bone. The returned slice is
// owned by the animator and valid until the next Pose call.
func (a *Animator) Pose() []Affine {
	if !a.playing {
		return a.pose
	}
	a.rig.sampleClip(a.lib, a.clip, a.LocalMs(), a.scratch, &a.sc)
	if a.pinRoot {
		if dx, dy := a.RootOffset(a.LocalMs()); dx != 0 || dy != 0 {
			for i := range a.scratch {
				a.scratch[i][0][3] -= dx
				a.scratch[i][1][3] -= dy
			}
		}
	}
	w := a.BlendWeight()
	if w >= 1 {
		copy(a.pose, a.scratch)
		return a.pose
	}
	for i := range a.pose {
		a.pose[i] = LerpAffine(&a.from[i], &a.scratch[i], w)
	}
	return a.pose
}

// rootTrack returns the library track of the root bone "Bip01".
func (a *Animator) rootTrack() (*Track, bool) {
	if a.lib == nil {
		return nil, false
	}
	j, ok := a.lib.Skeleton.BoneIndex("Bip01")
	if !ok || j >= len(a.lib.Tracks) {
		return nil, false
	}
	return &a.lib.Tracks[j], true
}

// RootOffset is the root bone's x/y travel (model space) from the clip's first
// key to clip-local time localMs (clamped to the clip) [C: 0x417F20 builds the
// cumulative table, 0x418A00 interpolates it linearly].
func (a *Animator) RootOffset(localMs float32) (dx, dy float32) {
	tr, ok := a.rootTrack()
	if !ok {
		return 0, 0
	}
	t0 := tr.Sample(a.clip.StartMs)
	t1 := tr.Sample(a.clip.StartMs + clampF(localMs, 0, a.clip.DurationMs()))
	return t1[0][3] - t0[0][3], t1[1][3] - t0[1][3]
}

// RootDelta is the root travel between two elapsed times since Play (ms, not
// wrapped; clamped to the clip), in the unit's model frame (x forward).
func (a *Animator) RootDelta(fromMs, toMs int) (dx, dy float32) {
	x0, y0 := a.RootOffset(float32(fromMs))
	x1, y1 := a.RootOffset(float32(toMs))
	return x1 - x0, y1 - y0
}

// Pinned reports whether the playing clip was started with PinRoot.
func (a *Animator) Pinned() bool { return a.playing && a.pinRoot }
