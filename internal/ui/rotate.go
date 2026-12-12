package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"sync"
)

// Sprites turned by an arbitrary angle (the minimap markers drawn through
// 0x6349B0 with a rotation). The 2D back ends only draw axis-aligned quads,
// so a turned sprite becomes an upright square quad over a pre-rotated copy
// of its source rectangle: the synthetic atlas "@rot/<deg>/<x1>,<y1>,<x2>,<y2>/<atlas>",
// built on the CPU and cached (one per whole degree and sprite) [H: the
// original rotates the quad's vertices; the angle is rounded to whole degrees
// so the cache stays small, the arrow keeps 1-degree steps].

const rotPrefix = "@rot/"

// SpriteDeg appends a sprite turned clockwise by deg degrees about its centre.
func (l *DrawList) SpriteDeg(layer int, table, name string, x, y int, c color.NRGBA, deg int) {
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdSprite, Layer: layer, Table: table, Sprite: name, X: x, Y: y, Color: c, Deg: deg})
}

func normDeg(d int) int { return ((d % 360) + 360) % 360 }

// rotSize is the side of the square that holds a w x h sprite at any angle.
func rotSize(w, h int) int { return int(math.Ceil(math.Hypot(float64(w), float64(h)))) }

// rotQuad turns an upright, unscaled sprite quad into the square quad of its
// rotated copy, centred on the same point.
func rotQuad(q Quad, deg int) Quad {
	deg = normDeg(deg)
	if deg == 0 {
		return q
	}
	s := rotSize(q.W, q.H)
	cx2, cy2 := 2*q.X+q.W, 2*q.Y+q.H // doubled centre keeps odd sizes exact
	return Quad{Atlas: fmt.Sprintf("%s%d/%d,%d,%d,%d/%s", rotPrefix, deg, q.SX1, q.SY1, q.SX2, q.SY2, q.Atlas),
		SX2: s - 1, SY2: s - 1, X: (cx2 - s) / 2, Y: (cy2 - s) / 2, W: s, H: s, Color: q.Color}
}

var rotCache sync.Map // name -> *image.NRGBA

// atlasImage resolves an atlas name, building the pre-rotated copies of
// rotQuad on demand.
func atlasImage(a Assets, name string) (*image.NRGBA, error) {
	if !strings.HasPrefix(name, rotPrefix) {
		return a.Atlas(name)
	}
	if img, ok := rotCache.Load(name); ok {
		return img.(*image.NRGBA), nil
	}
	var deg, x1, y1, x2, y2 int
	rest := name[len(rotPrefix):]
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) != 3 {
		return nil, fmt.Errorf("bad rotated atlas %q", name)
	}
	if _, err := fmt.Sscanf(parts[0]+" "+parts[1], "%d %d,%d,%d,%d", &deg, &x1, &y1, &x2, &y2); err != nil {
		return nil, fmt.Errorf("bad rotated atlas %q: %w", name, err)
	}
	src, err := a.Atlas(parts[2])
	if err != nil {
		return nil, err
	}
	img := rotateRegion(src, x1, y1, x2, y2, deg)
	rotCache.Store(name, img)
	return img, nil
}

// rotateRegion returns the inclusive source rectangle turned clockwise by
// deg degrees (screen y down) into a transparent square, bilinear sampled.
func rotateRegion(src *image.NRGBA, x1, y1, x2, y2, deg int) *image.NRGBA {
	w, h := x2-x1+1, y2-y1+1
	s := rotSize(w, h)
	out := image.NewNRGBA(image.Rect(0, 0, s, s))
	rad := float64(deg) * math.Pi / 180
	cs, sn := math.Cos(rad), math.Sin(rad)
	cx, cy := float64(s)/2, float64(s)/2
	hw, hh := float64(w)/2, float64(h)/2
	at := func(x, y int) [4]float64 {
		if x < 0 || y < 0 || x >= w || y >= h {
			return [4]float64{}
		}
		c := src.NRGBAAt(x1+x, y1+y)
		a := float64(c.A)
		return [4]float64{float64(c.R) * a, float64(c.G) * a, float64(c.B) * a, a} // premultiplied
	}
	for oy := 0; oy < s; oy++ {
		for ox := 0; ox < s; ox++ {
			// Inverse turn of the pixel centre into source space.
			dx, dy := float64(ox)+0.5-cx, float64(oy)+0.5-cy
			sx := dx*cs + dy*sn + hw - 0.5
			sy := -dx*sn + dy*cs + hh - 0.5
			fx, fy := math.Floor(sx), math.Floor(sy)
			tx, ty := sx-fx, sy-fy
			ix, iy := int(fx), int(fy)
			var acc [4]float64
			for k, wgt := range [4]float64{(1 - tx) * (1 - ty), tx * (1 - ty), (1 - tx) * ty, tx * ty} {
				p := at(ix+k%2, iy+k/2)
				for i := range acc {
					acc[i] += p[i] * wgt
				}
			}
			if acc[3] <= 0 {
				continue
			}
			out.SetNRGBA(ox, oy, color.NRGBA{
				R: uint8(math.Round(acc[0] / acc[3])), G: uint8(math.Round(acc[1] / acc[3])),
				B: uint8(math.Round(acc[2] / acc[3])), A: uint8(math.Round(acc[3])),
			})
		}
	}
	return out
}
