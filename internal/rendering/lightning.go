package rendering

import "joanofarc/internal/resources"

// Lightning reproduces the thunder-bolt system of the weather object (i39
// 2.5, i40 5.3/5.4): trigger 0x68A170, burst 0x68C600, bolt 0x68BBB0, draw
// 0x68C440, tick 0x68C2A0 and shutdown 0x68C6C0. Every random draw uses the
// gameplay generator 0xA45FA8 (Go rng.Streams.Sim). Times are the game clock
// DAT_00A500BA in ms (frozen while paused).
type Lightning struct {
	P resources.LightningParams
	// Bolts are the live bolts in creation order.
	Bolts []LightningBolt
	// lastTex is obj+0x1C: the previous texture number (1..4), never repeated.
	// [H] (i57 r17) its constructor value is taken as 0 (any first texture allowed).
	lastTex int32
	// Gamma is the screen gamma the flash overrides (DAT_00A52717). The engine
	// seeds it with the options gamma; GammaChanged reports writes.
	Gamma        float32
	GammaChanged bool
}

// LightningBolt is the 0x1A-byte bolt record plus its billboard.
type LightningBolt struct {
	Tex        int32      // thunder<Tex> (01..04)
	S          float32    // size and timing scale randf(1-V/2, 1+V/2)
	Pos        [3]float32 // billboard centre
	Start      uint32     // +0x08
	End        uint32     // +0x0C: Start + trunc(LG_T * s)
	FlashEnd   uint32     // +0x10: Start + trunc(LG_LT * s)
	SavedGamma float32    // +0x14
	Flashing   bool       // +0x18
}

// Size is the billboard size: texture size * s * 0.5 (0x68BBB0).
func (b *LightningBolt) Size(texW, texH int) (w, h float32) {
	return float32(texW) * b.S * 0.5, float32(texH) * b.S * 0.5
}

// TextureName is the bolt texture: "thunder" + two-digit number.
func (b *LightningBolt) TextureName() string {
	return "thunder0" + string(rune('0'+b.Tex))
}

// LightningCamera is the camera pose the bolt position is built from
// (0x6140A0 pose copy): Focus is the look-at point, Fwd and Right the pose
// axes (0x60C220 / 0x60C180), Dist the eye distance pose[7].
type LightningCamera struct {
	Focus, Fwd, Right [3]float32
	Dist              float32
}

// Trigger is the per-frame roll of 0x68A170: rand01 > 0.999 starts a burst of
// randInt(2, 5) bolts. The original runs it every frame while raining with
// the weather object enabled, a hero body present and the hero outside every
// kind 4 area; the caller applies that gate. Returns the bolt count started.
// The roll is per call, not per second ([C]); Go calls it once per sim tick,
// so the strike rate per second is tied to the 30 Hz tick. [H] call rate (i57 r18).
func (l *Lightning) Trigger(now uint32, cam LightningCamera, g Rand15) int {
	if !(rand01(g) > float64(float32(0.999))) {
		return 0
	}
	n := randInt(g, 2, 5)
	l.Burst(now, int(n), cam, g)
	return int(n)
}

// Burst is 0x68C600(n): bolts chained by LG_ITV; the gap randf is drawn after
// every bolt, the last one included.
func (l *Lightning) Burst(now uint32, n int, cam LightningCamera, g Rand15) {
	t := now
	half := l.P.Var / 2
	for ; n > 0; n-- {
		b := l.newBolt(t, cam, g)
		r := randF(g, 1-half, half+1)
		t = b.End + uint32(ftol(r*float64(float32(l.P.Interval))))
	}
}

// newBolt is 0x68BBB0(start).
func (l *Lightning) newBolt(start uint32, cam LightningCamera, g Rand15) LightningBolt {
	var tex int32
	for {
		tex = randInt(g, 1, 4)
		if tex != l.lastTex {
			break
		}
	}
	l.lastTex = tex
	half := l.P.Var / 2
	s := float32(randF(g, 1-half, half+1))
	b := LightningBolt{Tex: tex, S: s, Start: start}

	// Eye = focus - fwd * dist (i40 5.4); pos = eye + fwd * (LG_R*s + LG_MND).
	var pos [3]float32
	d := float32(l.P.Range)*s + float32(l.P.MinDist)
	for i := 0; i < 3; i++ {
		eye := cam.Focus[i] - cam.Fwd[i]*cam.Dist
		pos[i] = eye + cam.Fwd[i]*d
	}
	if randInt(g, 0, 1) == 0 {
		off := float32(randInt(g, 1, int32(l.P.Range)))
		for i := 0; i < 3; i++ {
			pos[i] -= cam.Right[i] * off
		}
	} else {
		off := float32(randInt(g, 1, int32(l.P.Range)))
		for i := 0; i < 3; i++ {
			pos[i] += cam.Right[i] * off
		}
	}
	pos[2] = float32(l.P.MaxH-l.P.MinH)*s + float32(l.P.MinH) + cam.Focus[2]
	b.Pos = pos
	b.End = start + uint32(ftol(float64(float32(l.P.Life))*float64(s)))
	b.FlashEnd = start + uint32(ftol(float64(float32(l.P.Flash))*float64(s)))
	l.Bolts = append(l.Bolts, b)
	return b
}

// Flashing is 0x68C570: any bolt flashing.
func (l *Lightning) Flashing() bool {
	for i := range l.Bolts {
		if l.Bolts[i].Flashing {
			return true
		}
	}
	return false
}

// Draw is the scene-pass walk 0x68C440 (last bolt first): it returns the
// bolts to draw (Start <= now) and starts the gamma flash of the first such
// bolt found while none flashes and now <= FlashEnd.
func (l *Lightning) Draw(now uint32, out []*LightningBolt) []*LightningBolt {
	for i := len(l.Bolts) - 1; i >= 0; i-- {
		b := &l.Bolts[i]
		if b.Start > now {
			continue
		}
		out = append(out, b)
		if !l.Flashing() && now <= b.FlashEnd {
			b.SavedGamma = l.Gamma
			l.Gamma = l.P.Gamma
			l.GammaChanged = true
			b.Flashing = true
		}
	}
	return out
}

// Tick is the world-update step 0x68C2A0 (last bolt first): a flashing bolt
// whose flash ended restores the saved gamma and plays Thunder<rand(3)+1>
// (0x590540 on the gameplay generator; the numbers are returned in play
// order); a bolt past End is deleted.
func (l *Lightning) Tick(now uint32, g Rand15) (thunders []int) {
	for i := len(l.Bolts) - 1; i >= 0; i-- {
		b := &l.Bolts[i]
		if b.Flashing && b.FlashEnd < now {
			l.Gamma = b.SavedGamma
			l.GammaChanged = true
			b.Flashing = false
			thunders = append(thunders, int(randRange(g, 3))+1)
		}
		if b.End < now {
			l.Bolts = append(l.Bolts[:i], l.Bolts[i+1:]...)
		}
	}
	return thunders
}

// Shutdown is 0x68C6C0: restore the gamma of every flashing bolt and delete
// them.
func (l *Lightning) Shutdown() {
	for i := len(l.Bolts) - 1; i >= 0; i-- {
		if l.Bolts[i].Flashing {
			l.Gamma = l.Bolts[i].SavedGamma
			l.GammaChanged = true
			l.Bolts = append(l.Bolts[:i], l.Bolts[i+1:]...)
		}
	}
}

// ThunderSound is the sample name of Tick's thunder number.
func ThunderSound(n int) string { return "Thunder" + string(rune('0'+n)) }
