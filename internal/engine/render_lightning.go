package engine

import (
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// lightningRT is the thunder-bolt state of a play session (weather object
// 0x68A170 / 0x68C2A0 / 0x68C440, i39 2.5, i40 5.3/5.4). Every random draw
// uses the gameplay stream (the original's 0xA45FA8 = e.RNG.Sim).
type lightningRT struct {
	l rendering.Lightning
	// Visible are the bolts the last draw step returned (start <= now), for
	// a billboard pass. [H] not drawn yet: no thunder billboard pass and no
	// gamma ramp exist in the Go renderer, so only the timing, the gamma
	// value (l.Gamma) and the thunder sounds are live.
	Visible []*rendering.LightningBolt
}

// newLightningRT seeds the flash restore value with gamma. [H] 1.0 (the
// CONFIG gamma is not applied by the Go renderer either).
func newLightningRT(gp *resources.GameplayConfig, gamma float32) *lightningRT {
	return &lightningRT{l: rendering.Lightning{P: gp.Lightning, Gamma: gamma}}
}

// lightningCamera converts the session camera pose to the bolt placement
// input: Focus = pivot, Fwd = the view direction, Right = fwd x up on the
// ground plane, Dist = pose distance. [H] the sign of the original right
// vector (0x60C180) is taken as the viewer's right.
func lightningCamera(p rendering.Pose) rendering.LightningCamera {
	cam := rendering.Camera{Pose: p}
	f := cam.Forward()
	r := f.Cross([3]float32{0, 0, 1})
	if l := r.Len(); l > 1e-6 {
		r = r.Mul(1 / l)
	}
	return rendering.LightningCamera{
		Focus: [3]float32{p.PivotX, p.PivotY, p.PivotZ},
		Fwd:   [3]float32{f[0], f[1], f[2]},
		Right: [3]float32{r[0], r[1], r[2]},
		Dist:  p.Distance,
	}
}

// stepLightning runs the weather roll, the bolt tick and the scene-pass
// flash start in the original's frame order, once per simulation tick. [H]
// the original runs them once per rendered frame; Go folds them into the
// 30 Hz tick so the Sim stream stays frame-rate independent (the 0.001 roll
// is per call, so the strike rate per second follows the tick rate). [H] the kind 4 shelter area gate of
// 0x68A170 is not applied (no area kinds in the Go stage data yet).
func (ps *playSession) stepLightning() {
	lt := ps.lightning
	if lt == nil || ps.mp == nil || ps.pv == nil || ps.cb == nil || ps.cb.rng == nil {
		return
	}
	now := uint32(ps.mm.clock)
	// World update 0x4E5FC0 calls the weather roll (0x4E624D) before the bolt
	// tick (0x4E6257); the scene pass 0x5EBAC0 draws afterwards. Visible
	// points into the bolt slice and stays valid until the next step.
	if ps.raining() && !ps.heroDead() {
		lt.l.Trigger(now, lightningCamera(ps.pv.pose), ps.cb.rng)
	}
	for _, n := range lt.l.Tick(now, ps.cb.rng) {
		ps.audio.playCode(rendering.ThunderSound(n)) // 0x492C40("Thunder<n>"): Thunder1..3 are SOUND codes
	}
	lt.Visible = lt.l.Draw(now, lt.Visible[:0])
}
