package animation

import "math"

// PlayOptions controls how Animator.Play starts a clip.
type PlayOptions struct {
	// Loop wraps the clip time at the clip's end; otherwise the last pose holds
	// and Finished reports true.
	Loop bool
	// BlendMs is the cross-fade into the new clip (the action table's
	// BLEND_TIME). 0 switches immediately.
	BlendMs int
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
	playing bool
	elapsed int // ms since Play (not wrapped)

	from         []Affine // pose captured at the last Play with BlendMs > 0
	blendMs      int
	blendElapsed int

	pose, scratch []Affine
}

// NewAnimator creates an animator for rig. Until a clip plays, the pose is
// Identity for every bone.
func NewAnimator(rig *Rig) *Animator {
	n := rig.Bones()
	a := &Animator{rig: rig, from: make([]Affine, n), pose: make([]Affine, n), scratch: make([]Affine, n)}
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
		copy(a.from, a.Pose())
		a.blendMs, a.blendElapsed = opts.BlendMs, 0
	} else {
		a.blendMs, a.blendElapsed = 0, 0
	}
	a.lib, a.clip, a.loop, a.playing, a.elapsed = lib, clip, opts.Loop, true, 0
}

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
		a.elapsed += dtMs
		if a.blendMs > 0 {
			a.blendElapsed = min(a.blendElapsed+dtMs, a.blendMs)
		}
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
	a.rig.SampleClip(a.lib, a.clip, a.LocalMs(), a.scratch)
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
