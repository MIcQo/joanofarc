package animation

// MaterialColour is one material's diffuse ARGB as the skinned pose evaluator
// 0x5B5E40 writes it (mat +0x1C), and whether an alpha track switched the
// material to alpha blending (mat +0x40 = 2, +0x20 |= 0x100, +0x38 mapped).
type MaterialColour struct {
	R, G, B, A uint8
	Blend      bool
}

// MaterialColours evaluates the per-material colour and alpha tracks of lib at
// library time t (ms; the clip time of the bones: clip start + the clamped or
// wrapped local time) [C i65 3]. Every material of the library starts white
// and opaque, so a material without a track is white; a colour track sets R,
// G, B and an alpha track sets A and Blend, each channel through ColourByte.
// A single key is constant; between keys the value is a linear blend; outside
// the keys it holds the nearest key [S: the x87 arguments of the
// interpolation helpers 0x5B8B40 / 0x5B8960 / 0x5B9020 are hidden in the
// dump]. It returns nil when the library has no material tracks.
func MaterialColours(lib *Library, t float32, out []MaterialColour) []MaterialColour {
	if lib == nil || len(lib.Materials) == 0 {
		return nil
	}
	out = out[:0]
	for _, m := range lib.Materials {
		c := MaterialColour{R: 255, G: 255, B: 255, A: 255}
		if k := m.Colour; len(k) > 0 {
			i, w := lerpBracket(len(k), func(i int) float32 { return k[i].T }, t)
			r, g, b := k[i].R, k[i].G, k[i].B
			if w != 0 {
				n := k[i+1]
				r, g, b = r+float32((n.R-r)*w), g+float32((n.G-g)*w), b+float32((n.B-b)*w)
			}
			c.R, c.G, c.B = ColourByte(r), ColourByte(g), ColourByte(b)
		}
		if k := m.Alpha; len(k) > 0 {
			i, w := lerpBracket(len(k), func(i int) float32 { return k[i].T }, t)
			a := k[i].A
			if w != 0 {
				a += float32((k[i+1].A - a) * w)
			}
			c.A, c.Blend = ColourByte(a), true
		}
		out = append(out, c)
	}
	return out
}

// lerpBracket finds the keys around t among n keys with times at(i): the
// lower index and the blend weight toward the next key.
func lerpBracket(n int, at func(int) float32, t float32) (int, float32) {
	if n == 1 || t <= at(0) {
		return 0, 0
	}
	if t >= at(n-1) {
		return n - 1, 0
	}
	for i := 0; i+1 < n; i++ {
		t0, t1 := at(i), at(i+1)
		if t < t1 {
			if t1 <= t0 {
				return i + 1, 0
			}
			return i, (t - t0) / (t1 - t0)
		}
	}
	return n - 1, 0
}

// MaterialColours evaluates the material tracks of the playing clip at the
// clip time of the bones (0x5B5E40 runs them after the bones) [C i65 3]; nil
// when nothing plays or the library has no material tracks.
func (a *Animator) MaterialColours(out []MaterialColour) []MaterialColour {
	if !a.playing || a.lib == nil || len(a.lib.Materials) == 0 {
		return nil
	}
	return MaterialColours(a.lib, a.clip.StartMs+a.LocalMs(), out)
}
