package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"joanofarc/internal/ui/minimap"
)

// The cursor arrow (type 2) points along the hero heading and turns with the
// map; fixed icons stay upright (0x716010 angles, see MarkerTurn).
func TestMarkerTurn(t *testing.T) {
	cases := []struct {
		typ  int32
		w    float32
		rot  int
		want int
	}{
		{2, 0, 0, 90},    // east: arrow right
		{2, 90, 0, 0},    // north: arrow up
		{2, 180, 0, 270}, // west: arrow left
		{2, 270, 0, 180}, // south: arrow down
		{2, 0, 1, 0},     // rotation 1 shows east at the top
		{2, 45.4, 0, 45},
		{0, 0, 3, 0}, // fixed icons upright in every rotation
		{1, 30, 2, 330},
	}
	for _, c := range cases {
		if got := MarkerTurn(c.typ, c.w, c.rot); got != c.want {
			t.Errorf("MarkerTurn(%d, %v, %d) = %d, want %d", c.typ, c.w, c.rot, got, c.want)
		}
	}
}

// rotateRegion turns clockwise on screen: an arrow drawn pointing up points
// right after 90 degrees.
func TestRotateRegionClockwise(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 9, 9))
	for y := 0; y < 4; y++ { // the shaft above the centre: "up"
		src.SetNRGBA(4, y, color.NRGBA{255, 255, 255, 255})
	}
	out := rotateRegion(src, 0, 0, 8, 8, 90)
	s := out.Bounds().Dx()
	left, right, up, down := 0, 0, 0, 0
	for y := 0; y < s; y++ {
		for x := 0; x < s; x++ {
			a := int(out.NRGBAAt(x, y).A)
			switch {
			case x > s/2+1:
				right += a
			case x < s/2-1:
				left += a
			}
			switch {
			case y < s/2-1:
				up += a
			case y > s/2+1:
				down += a
			}
		}
	}
	if right == 0 || left != 0 || up > right/4 || down > right/4 {
		t.Fatalf("90 deg turn: left %d right %d up %d down %d", left, right, up, down)
	}
}

// The cursor marker is drawn turned; the rotated copy resolves and keeps the
// sprite centred.
func TestMinimapCursorTurned(t *testing.T) {
	a := newFake().add(TableMapIcon, "cursor", 24, 24, 53, 27)
	m := &MinimapModel{Stage: "S1L1", WorldW: 16384, WorldH: 16384, HeroX: 8200, HeroY: 4950,
		Markers: []MinimapMarker{{Name: "Cursor", Icon: "cursor", Type: 2, X: 8200, Y: 4950, Enabled: true, Heading: 0}}}
	view := minimap.View{X0: 8200 - 1000, YTop: 4950 + 1000, Ex: 2000, Ey: 2000}
	l := markers(a, Default, m, view)
	if len(l.Cmds) != 1 || l.Cmds[0].Deg != 90 || !strings.Contains(l.String(), "deg 90") {
		t.Fatalf("cursor = %s", l.String())
	}
	quads, missing := l.Expand(a)
	if len(missing) != 0 || len(quads) != 1 {
		t.Fatalf("expand %v %v", quads, missing)
	}
	q := quads[0]
	c := l.Cmds[0]
	if q.W != 34 || q.H != 34 || 2*q.X+q.W != 2*c.X+24 || 2*q.Y+q.H != 2*c.Y+24 || !strings.HasPrefix(q.Atlas, rotPrefix+"90/") {
		t.Fatalf("rotated quad %+v for %+v", q, c)
	}
	if img, err := atlasImage(a, q.Atlas); err != nil || img.Bounds().Dx() != 34 {
		t.Fatalf("rotated atlas: %v", err)
	}
}
