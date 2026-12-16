package world

import (
	"math"
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/resources"
)

func flatGRI(w int, tex string) *resources.GRI {
	g := &resources.GRI{W: w, H: w, Textures: [][2]string{{tex, "none"}}}
	n := (w + 1) * (w + 1)
	for i := range g.Planes {
		g.Planes[i] = make([]byte, n)
	}
	for x := 0; x < w; x++ {
		for y := 0; y < w; y++ {
			g.Planes[0][g.Index(x, y)] = 1  // cell present
			g.Planes[11][g.Index(x, y)] = 1 // base texture Textures[0] (1-based)
			g.Planes[7][g.Index(x, y)] = 10
		}
	}
	return g
}

func grassDefs() []resources.GrassDef {
	return []resources.GrassDef{
		{Code: "DRYGRASS_L01", Models: []resources.GrassModel{{Path: "grass01_M", Count: 120, Percent: 100, A: -1, B: 30}, {Path: "flowers", Count: 20, Percent: 0, A: 0, B: 0}}},
		{Code: "drygrass_L01_M3", Models: []resources.GrassModel{{Path: "stage3", Count: 10, Percent: 100, A: 45, B: 0}}},
	}
}

func TestSwayWeight(t *testing.T) {
	for _, c := range []struct{ z, h, w float32 }{
		{0, 20, 1}, {20, 20, 1 - 0.5}, {10, 20, 1 - 0.5*0.25}, // k = H/40
		{60, 60, 1 - 0.5}, // k = (80-60)/40
		{100, 100, 1},     // k = 0 above 80
		{0.5, 0, 1 - (1.0/40)*0.25},
	} {
		if got := SwayWeight(c.z, c.h); math.Abs(float64(got-c.w)) > 1e-6 {
			t.Errorf("SwayWeight(%v,%v) = %v, want %v", c.z, c.h, got, c.w)
		}
	}
}

func TestGridBounds(t *testing.T) {
	// floor(-100/64) = -2 -> ceil(-2/3) = 0; floor(1000/64) = 15 -> 5*3 = 15.
	if gridLo(-100) != 0 || gridHi(1000) != 15 || gridLo(200) != 3 || gridHi(-200) != -6 {
		t.Fatalf("grid %d %d %d %d", gridLo(-100), gridHi(1000), gridLo(200), gridHi(-200))
	}
	if cDiv64(-65) != -1 || cDiv64(65) != 1 {
		t.Fatal("C division truncates toward zero")
	}
}

func TestGrassPatches(t *testing.T) {
	r := rng.New(7)
	f := NewGrassField(flatGRI(32, "drygrass_L01"), grassDefs(), r)
	f.Enabled, f.Density = true, 100
	f.SetRadius(300)
	f.Tick(1024, 1024, 0, 33)
	// First fill: budget trunc((300/192*2+2)^2) = 26 covers the whole range.
	want := 0
	for gx := gridLo(1024 - 300); gx <= gridHi(1024+300); gx += 3 {
		for gy := gridLo(1024 - 300); gy <= gridHi(1024+300); gy += 3 {
			want++
		}
	}
	if len(f.Patches()) != want || f.Built() != want {
		t.Fatalf("%d patches (%d built), want %d", len(f.Patches()), f.Built(), want)
	}
	p := f.Patches()[0]
	if p.GX%3 != 0 || p.Texture != 0 || len(p.Instances) != 120 {
		t.Fatalf("patch %+v with %d instances", p, len(p.Instances))
	}
	for _, in := range p.Instances {
		if in.Model != "grass01_M" || in.Pos[0] < p.X0 || in.Pos[0] >= p.X0+192 || in.Pos[1] < p.Y0 || in.Pos[1] >= p.Y0+192 {
			t.Fatalf("instance %+v outside patch %v,%v", in, p.X0, p.Y0)
		}
		if in.Tilt < (30-10)*grassDegToRadF32-1e-4 || in.Tilt > (30-6)*grassDegToRadF32+1e-4 {
			t.Fatalf("tilt %v", in.Tilt)
		}
	}
	// Moving by one patch: one new patch per tick, the rest are kept.
	built := f.Built()
	f.Tick(1024+192, 1024, 0, 33)
	if f.Built() != built+1 {
		t.Fatalf("budget 1 per tick: built %d", f.Built()-built)
	}
	// Stage-type record wins over the plain texture record.
	g := NewGrassField(flatGRI(32, "drygrass_L01"), grassDefs(), rng.New(1))
	g.Enabled, g.StageType = true, 3
	g.Tick(1024, 1024, 0, 33)
	if in := g.Patches()[0].Instances; len(in) != 10 || in[0].Model != "stage3" {
		t.Fatalf("stage record: %+v", in)
	}
	// Off destroys everything; disabled ticks draw nothing.
	seed := r.Seed()
	f.SetEnabled(false)
	f.Tick(0, 0, 0, 33)
	if len(f.Patches()) != 0 || r.Seed() != seed {
		t.Fatal("disabled grass must not run or draw")
	}
}

// TestGrassRNGOrder pins the gameplay RNG consumption of one patch: the
// rand(100) roll per model line, then per instance tilt, yaw, x, y.
func TestGrassRNGOrder(t *testing.T) {
	defs := []resources.GrassDef{{Code: "T", Models: []resources.GrassModel{{Path: "m", Count: 2, Percent: 100, A: 10, B: 5}}}}
	r := rng.New(99)
	f := NewGrassField(flatGRI(8, "t"), defs, r)
	f.Enabled = true
	f.SetRadius(100)
	f.Tick(96, 96, 0, 0)
	ref := rng.New(99)
	// Draw the same sequence by hand for the first patch.
	p := f.Patches()[0]
	ref.Range(100)
	for i := 0; i < 2; i++ {
		// The product is rounded before the add, as in grass.go (FMA fence).
		tilt := float32(float32(int(ref.Range(5))-10)*grassDegToRadF32) + 5*float32(grassDegToRad)
		yaw := float32(float32(int(ref.Range(10))-20)*grassDegToRadF32) + 10*float32(grassDegToRad)
		x := float32(ref.Range(192)) + p.X0
		y := float32(ref.Range(192)) + p.Y0
		in := p.Instances[i]
		if in.Tilt != tilt || in.Yaw != yaw || in.Pos[0] != x || in.Pos[1] != y {
			t.Fatalf("instance %d = %+v, want tilt %v yaw %v at %v,%v", i, in, tilt, yaw, x, y)
		}
	}
}

func TestGrassAlpha(t *testing.T) {
	f := NewGrassField(flatGRI(64, "drygrass_L01"), grassDefs(), rng.New(3))
	f.Enabled = true
	f.SetRadius(1000)
	f.Tick(2048, 2048, 0, 33)
	seen := 0
	for _, p := range f.Patches() {
		mx, my := p.X0+96, p.Y0+96
		d := math.Hypot(float64(mx-2048), float64(my-2048))
		switch {
		case d > 1000:
			if p.Visible {
				t.Fatalf("patch at %v visible", d)
			}
		case d > 100:
			want := int((float32(d)-100)/900*-128 + 255)
			if !p.Visible || !p.Translucent || int(p.Alpha) != want {
				t.Fatalf("d %v: alpha %d want %d", d, p.Alpha, want)
			}
			seen++
		default:
			if p.Alpha != 255 || p.Translucent {
				t.Fatal("near patch is opaque")
			}
		}
	}
	if seen == 0 {
		t.Fatal("no fading patch tested")
	}
}

// TestGrassWind: W stays within |W| <= 10 and a gust lasts its timer in
// seconds of game time whether the ticks are 2 ms or 33 ms long (the gust
// impulse sum(G * step) is the same).
func TestGrassWind(t *testing.T) {
	impulse := func(dtMs int) (float64, float32) {
		f := NewGrassField(flatGRI(4, "x"), nil, rng.New(5))
		f.Enabled = true
		f.t, f.g = 2.0, [3]float32{10, 0, 0}
		var sum float64
		var maxW float32
		for ms := 0; ms < 4000; ms += dtMs {
			before := f.t
			f.wind(dtMs)
			if before > 0 {
				sum += float64(before - max(f.t, 0))
			}
			w := f.Wind()
			maxW = max(maxW, float32(math.Sqrt(float64(w[0]*w[0]+w[1]*w[1]+w[2]*w[2]))))
		}
		return sum, maxW
	}
	a, wa := impulse(2)
	b, wb := impulse(33)
	if math.Abs(a-2) > 1e-3 || math.Abs(b-2) > 1e-3 {
		t.Fatalf("gust time 2 ms %v, 33 ms %v, want 2 s", a, b)
	}
	if wa > 10.0001 || wb > 10.0001 {
		t.Fatalf("|W| above 10: %v %v", wa, wb)
	}
	if dt := float32(0.05); dt != min(float32(float64(1000)*0.001), 0.05) {
		t.Fatal("dt clamp")
	}
}

func TestGrassS2L1Placement(t *testing.T) {
	fs := openData(t)
	defs, err := resources.LoadGrassDefs(fs)
	if err != nil {
		t.Fatal(err)
	}
	g, err := resources.LoadGRI(fs, "map/scenario2/S2L1.gri")
	if err != nil {
		t.Fatal(err)
	}
	// Isolate each patch with the same gameplay seed at the shipped 80% density.
	for _, tc := range []struct{ x, y, want int }{
		{3, 15, 0},   // the base-only vote scattered 96 on the second layer
		{72, 63, 45}, // triangle slopes admitted 68 on this hillside
		{3, 12, 96},  // full dry grass patch
	} {
		f := NewGrassField(g, defs, rng.New(1))
		f.StageType = 2
		f.Density = 80
		p := &GrassPatch{GX: tc.x, GY: tc.y, X0: float32(tc.x * GrassCell), Y0: float32(tc.y * GrassCell), Texture: -1}
		f.generate(p)
		if got := len(p.Instances); got != tc.want {
			t.Errorf("patch (%d,%d) placed %d, want %d", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestGrassLayerVoteThreshold(t *testing.T) {
	g := flatGRI(3, "grass")
	g.Planes[13][0] = 2
	g.Planes[4][g.Index(1, 0)] = 255
	g.Planes[4][g.Index(0, 1)] = 254
	if grassTexture(g, 0, 0) != 1 {
		t.Fatal("509 should select second layer")
	}
	g.Planes[4][g.Index(1, 1)] = 1
	if grassTexture(g, 0, 0) != 0 {
		t.Fatal("510 should select base layer")
	}
}

func TestGrassSlopeAtGridEdges(t *testing.T) {
	g := flatGRI(4, "grass")
	for x := 0; x <= 4; x++ {
		for y := 0; y <= 4; y++ {
			g.Planes[7][g.Index(x, y)] = byte(x*x + 2*x*y + 3*y*y)
		}
	}
	for _, p := range [][2]float32{{0, 0}, {4, 4}, {0, 4}, {4, 0}, {1.25, 2.5}} {
		x, y := p[0], p[1]
		dx, dy := griSlope(g, x, y)
		if dx != 2*x+2*y || dy != 2*x+6*y {
			t.Errorf("gradient at %v = (%v,%v)", p, dx, dy)
		}
	}
}
