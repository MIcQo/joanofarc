package ui

import (
	"image"
	"image/color"
	"strings"
)

// Rasterize composites quads onto a w x h canvas on the CPU (source-over,
// tint multiplied into the texel). It is the headless capture path and the
// reference the GL back end is checked against: same quads, same pixels, no
// GPU. Unresolvable atlases are skipped and reported by name.
func Rasterize(quads []Quad, a Assets, w, h int) (*image.NRGBA, []string) {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	var missing []string
	for _, q := range quads {
		if q.Atlas == "" {
			fillRect(dst, q)
			continue
		}
		src, err := atlasImage(a, q.Atlas)
		if err != nil {
			missing = append(missing, "atlas "+q.Atlas)
			continue
		}
		blit(dst, src, q)
	}
	return dst, dedupe(missing)
}

func fillRect(dst *image.NRGBA, q Quad) {
	for y := max(q.Y, 0); y < min(q.Y+q.H, dst.Rect.Dy()); y++ {
		for x := max(q.X, 0); x < min(q.X+q.W, dst.Rect.Dx()); x++ {
			over(dst, x, y, q.Color)
		}
	}
}

func blit(dst, src *image.NRGBA, q Quad) {
	sw, sh := q.SX2-q.SX1+1, q.SY2-q.SY1+1
	for dy := 0; dy < q.H; dy++ {
		y := q.Y + dy
		if y < 0 || y >= dst.Rect.Dy() {
			continue
		}
		for dx := 0; dx < q.W; dx++ {
			x := q.X + dx
			if x < 0 || x >= dst.Rect.Dx() {
				continue
			}
			var sx, sy int
			// u, v: position in the upright (logical) source, stretched to the
			// destination when the sizes differ.
			lw, lh := sw, sh
			if q.Rot%2 == 1 {
				lw, lh = sh, sw
			}
			u, v := dx, dy
			if q.W != lw || q.H != lh {
				u, v = dx*lw/q.W, dy*lh/q.H
			}
			switch q.Rot % 4 {
			case 1:
				sx, sy = v, sh-1-u
			case 2:
				sx, sy = sw-1-u, sh-1-v
			case 3:
				sx, sy = sw-1-v, u
			default:
				sx, sy = u, v
			}
			if q.FlipX {
				sx = sw - 1 - sx
			}
			if sx < 0 || sy < 0 || sx >= sw || sy >= sh {
				continue
			}
			c := src.NRGBAAt(q.SX1+sx, q.SY1+sy)
			over(dst, x, y, color.NRGBA{
				R: uint8(int(c.R) * int(q.Color.R) / 255),
				G: uint8(int(c.G) * int(q.Color.G) / 255),
				B: uint8(int(c.B) * int(q.Color.B) / 255),
				A: uint8(int(c.A) * int(q.Color.A) / 255),
			})
		}
	}
}

func over(dst *image.NRGBA, x, y int, s color.NRGBA) {
	if s.A == 0 {
		return
	}
	d := dst.NRGBAAt(x, y)
	sa, da := int(s.A), int(d.A)
	oa := sa + da*(255-sa)/255
	if oa == 0 {
		return
	}
	mix := func(sc, dc uint8) uint8 {
		return uint8((int(sc)*sa*255 + int(dc)*da*(255-sa)) / (oa * 255))
	}
	dst.SetNRGBA(x, y, color.NRGBA{R: mix(s.R, d.R), G: mix(s.G, d.G), B: mix(s.B, d.B), A: uint8(oa)})
}

func dedupe(s []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// JoinMissing formats a missing-resource list for test messages.
func JoinMissing(m []string) string { return strings.Join(m, ", ") }
