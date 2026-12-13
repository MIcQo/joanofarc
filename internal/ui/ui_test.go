package ui

import (
	"strings"
	"testing"

	"joanofarc/internal/rendering"
)

func TestLayoutWindowToCanvas(t *testing.T) {
	l := Default
	// Letterboxed 4:3 inside a 1600x900 window: 1200x900 viewport at x=200.
	x, y, ok := l.WindowToCanvas(200+600, 450, 1600, 900, false)
	if !ok || x != 512 || y != 384 {
		t.Fatalf("centre = %v,%v ok=%v", x, y, ok)
	}
	if _, _, ok := l.WindowToCanvas(100, 450, 1600, 900, false); ok {
		t.Fatal("pillarbox bar must not hit")
	}
	// Widescreen stretches the canvas over the whole window.
	x, _, ok = l.WindowToCanvas(1600, 0, 1600, 900, true)
	if ok && x < 1023 {
		t.Fatalf("widescreen right edge = %v", x)
	}
	px, py := l.CanvasToWindow(512, 384, 1600, 900, false)
	if px != 800 || py != 450 {
		t.Fatalf("round trip = %v,%v", px, py)
	}
	if cx, cy := l.Center800(); cx != 112 || cy != 84 {
		t.Fatalf("Center800 = %d,%d", cx, cy)
	}
	if rendering.VirtualWidth != Default.W {
		t.Fatal("layout and renderer canvas disagree")
	}
}

func TestTreeHitFocusModal(t *testing.T) {
	tr := NewTree(Default)
	var clicks []string
	mk := func(id string, r Rect) *Element {
		e := NewElement(id, r)
		e.OnClick = func() { clicks = append(clicks, id) }
		e.Focusable = true
		return e
	}
	a, b := mk("a", Rect{0, 0, 100, 100}), mk("b", Rect{50, 50, 100, 100}) // b overlaps a, drawn later = on top
	tr.Root.Add(a, b)
	if h := tr.HitTest(60, 60); h != b {
		t.Fatalf("overlap should hit the later sibling, got %v", h)
	}
	if h := tr.HitTest(10, 10); h != a {
		t.Fatal("a not hit")
	}
	if tr.HitTest(500, 500) != nil {
		t.Fatal("empty space hit")
	}
	// Click = press and release on the same element.
	tr.MouseButton(10, 10, true)
	tr.MouseButton(60, 60, false)
	tr.MouseButton(10, 10, true)
	tr.MouseButton(10, 10, false)
	if strings.Join(clicks, ",") != "a" || tr.Focus != a {
		t.Fatalf("clicks=%v focus=%v", clicks, tr.Focus)
	}
	b.Enabled = false
	if h := tr.HitTest(60, 60); h != a {
		t.Fatalf("disabled element must fall through, got %v", h)
	}
	b.Enabled = true

	// Tab order and Enter.
	tr.Focus = nil
	if tr.FocusNext(false) != a || tr.FocusNext(false) != b || tr.FocusNext(false) != a || tr.FocusNext(true) != b {
		t.Fatal("focus cycling wrong")
	}
	clicks = nil
	if !tr.KeyDown(KeyEnter, false) || strings.Join(clicks, ",") != "b" {
		t.Fatalf("enter clicks = %v", clicks)
	}
	// OnKey on an ancestor sees keys of a focused child.
	got := Key(0)
	a.OnKey = func(k Key) bool { got = k; return k == KeyEscape }
	a.Add(NewElement("child", Rect{0, 0, 10, 10}))
	child := a.Find("child")
	child.Focusable = true
	tr.Focus = child
	if !tr.KeyDown(KeyEscape, false) || got != KeyEscape {
		t.Fatal("ancestor did not receive the key")
	}

	// Modal capture: everything outside the modal is unreachable.
	m := NewElement("modal", Rect{400, 300, 200, 200})
	m.Modal = true
	btn := mk("ok", Rect{410, 310, 50, 20})
	m.Add(btn)
	tr.Root.Add(m)
	if tr.HitTest(10, 10) != nil || tr.HitTest(420, 315) != btn {
		t.Fatal("modal must capture hits")
	}
	if tr.FocusNext(false) != btn {
		t.Fatal("focus must stay inside the modal")
	}
	m.Visible = false
	if tr.HitTest(10, 10) != a {
		t.Fatal("hidden modal must release input")
	}

	hover := 0
	a.OnHover = func(in bool) {
		if in {
			hover++
		} else {
			hover += 10
		}
	}
	tr.MouseMove(30, 30)
	tr.MouseMove(31, 31)
	tr.MouseMove(900, 700)
	if hover != 11 {
		t.Fatalf("hover transitions = %d", hover)
	}
}

func TestPagesAndPause(t *testing.T) {
	var p Pages
	if p.Press(PageNone) != PageIgnored {
		t.Fatal("none")
	}
	if p.Press(PageCard) != PageOpened || p.Current != PageCard || p.FromMenu {
		t.Fatal("open F1")
	}
	// F9 while F1 is open: direct switch, not from the menu.
	if p.Press(PageOptions) != PageOpened || p.Current != PageOptions || p.FromMenu {
		t.Fatal("direct switch")
	}
	if p.Press(PageOptions) != PageClosed || p.Current != PageNone {
		t.Fatal("same key closes")
	}
	p.Press(PageMenu)
	p.Press(PageLoad)
	if !p.FromMenu || p.Current != PageLoad {
		t.Fatal("opened from the ingame menu must set FromMenu")
	}
	if PageFromAction(0x22, 0x29, 0x25) != PageLog || PageFromAction(0x24) != PageCard || PageFromAction(0x30) != PageNone {
		t.Fatal("highest action id must win")
	}
	if PageKey(KeyF12) != PageBrief || PageKey(KeyM) != PageLog {
		t.Fatal("page keys")
	}

	var ps Pause
	if sp := ps.Open(1.75); sp != 0 || !ps.Paused() {
		t.Fatal("open")
	}
	if sp := ps.Open(0); sp != 0 { // idempotent: the saved speed is not overwritten with 0
		t.Fatal("reopen")
	}
	if sp := ps.Close(0); sp != 1 { // saved speed is truncated to int (__ftol)
		t.Fatalf("restored speed = %v, want 1", sp)
	}
	if sp := ps.Close(2); sp != 2 || ps.Paused() {
		t.Fatal("close without pause must keep the speed")
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		in   string
		args []any
		want string
	}{
		{"Mission %1d", []any{3}, "Mission 3"},
		{"Page %1d/%2d", []any{1, 4}, "Page 1/4"},
		{"%1s's Inventory", []any{"Joan"}, "Joan's Inventory"},
		{" (Time left: %1d %1p{minute|minutes})", []any{1}, " (Time left: 1 minute)"},
		{" (Time left: %1d %1p{minute|minutes})", []any{5}, " (Time left: 5 minutes)"},
		{"%1,4d (rewarded)", []any{12}, "12 (rewarded)"}, // style 4 = no grouping, no padding (i37 11.4)
		{"100%% sure %3d", []any{1}, "100% sure %3d"},
	}
	for _, c := range cases {
		if got := Format(c.in, c.args...); got != c.want {
			t.Errorf("Format(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTextLayoutAndWrap(t *testing.T) {
	a := newFake()
	f := a.font
	// Every glyph advances 6+1; a space 4+1.
	if got := MeasureText(f, "ab c"); got != 7+7+5+7 {
		t.Fatalf("measure = %d", got)
	}
	lines := WrapText(f, "aa bb cc dd", 30) // each word 14, "aa bb" = 14+5+14 = 33 > 30
	if len(lines) != 4 {
		t.Fatalf("wrap = %q", lines)
	}
	if got := WrapText(f, "a\nb", 100); len(got) != 2 {
		t.Fatalf("explicit break = %q", got)
	}
	if got := WrapText(f, "supercalifragilistic", 30); len(got) != 1 {
		t.Fatalf("an over-wide word stays on its own line: %q", got)
	}
	// Non-ASCII goes through Windows-1252: é = 0xE9 is outside the fake font range -> m3 advance.
	if MeasureText(f, "é") != 5 {
		t.Fatal("missing glyph must advance by m3 + spacing")
	}

	l := &DrawList{}
	l.TextBox(1, "f", "ab", 100, 50, 40, AlignRight, White)
	quads, missing := l.Expand(a)
	if len(missing) != 0 || len(quads) != 2 {
		t.Fatalf("quads=%v missing=%v", quads, missing)
	}
	// Right aligned in a 40 px box: starts at 100 + 40 - 14 = 126; y = 50 + yOffset 2.
	if quads[0].X != 126 || quads[0].Y != 52 || quads[1].X != 133 {
		t.Fatalf("placement %+v %+v", quads[0], quads[1])
	}
	c := &DrawList{}
	c.TextBox(1, "f", "ab", 100, 50, 40, AlignCenter, White)
	if q, _ := c.Expand(a); q[0].X != 100+(40-14)/2 {
		t.Fatalf("centre = %d", q[0].X)
	}
}

func TestExpandCropClipRotate(t *testing.T) {
	a := newFake().add("T", "bar", 100, 8, 10, 20).add("T", "rot", 30, 50, 0, 100)
	r := a.sprites["T/ROT"]
	r.Rotation = 1
	r.SrcX2, r.SrcY2 = r.SrcX1+49, r.SrcY1+29 // stored 50 wide x 30 high
	a.sprites["T/ROT"] = r

	l := &DrawList{}
	l.SpriteCrop(1, "T", "bar", 5, 5, 40, 0)
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdSprite, Table: "T", Sprite: "bar", X: 0, Y: 0, SrcX: 60, CropW: 40, Color: White})
	l.SpriteClip(1, "T", "bar", 90, 100, Rect{100, 100, 50, 50})
	l.Sprite(1, "T", "rot", 0, 0)
	l.Sprite(1, "T", "nope", 0, 0)
	l.SpriteCrop(1, "T", "bar", 0, 0, 1000, 0)
	q, missing := l.Expand(a)
	if len(missing) != 1 || missing[0] != "sprite T/nope" {
		t.Fatalf("missing = %v", missing)
	}
	if q[0].SX2 != 10+39 || q[0].W != 40 || q[0].H != 8 {
		t.Fatalf("crop = %+v", q[0])
	}
	if q[1].SX1 != 70 || q[1].SX2 != 109 || q[1].X != 0 {
		t.Fatalf("offset crop = %+v", q[1])
	}
	if q[2].X != 100 || q[2].SX1 != 20 || q[2].W != 50 {
		t.Fatalf("clip = %+v", q[2])
	}
	if q[3].Rot != 3 || q[3].W != 30 || q[3].H != 50 {
		t.Fatalf("rot = %+v", q[3])
	}
	if q[4].W != 100 {
		t.Fatalf("oversized crop must clamp: %+v", q[4])
	}
}

func TestRasterizeRotation(t *testing.T) {
	a := newFake()
	// A 3x2 source region rotated clockwise becomes 2x3 with the old bottom-left at the top-left.
	img, _ := a.Atlas("atlas")
	img.SetNRGBA(0, 1, color_NRGBA(255, 0, 0)) // BL marker of the region at (0,0)-(2,1)
	_ = img
	q := Quad{Atlas: "atlas", SX1: 0, SY1: 0, SX2: 2, SY2: 1, Rot: 1, X: 0, Y: 0, W: 2, H: 3, Color: White}
	// fakeAssets returns a fresh atlas each call, so mark through a wrapper asset.
	out, missing := Rasterize([]Quad{q}, markedAtlas{a}, 4, 4)
	if len(missing) != 0 {
		t.Fatal(missing)
	}
	if c := out.NRGBAAt(0, 0); c.R != 255 || c.G != 0 {
		t.Fatalf("clockwise rotation must move BL to TL, got %+v", c)
	}
	if c := out.NRGBAAt(1, 0); c.G == 0 {
		t.Fatalf("neighbour must be background texel, got %+v", c)
	}
}

func TestRendererHeadless(t *testing.T) {
	sc, dev := rendering.NewHeadlessScene()
	defer sc.Close()
	a := newFake().add("T", "bar", 100, 8, 10, 20)
	r := NewRenderer(sc, a)
	before := len(dev.Textures)
	l := &DrawList{}
	l.Rect(1, 0, 0, 10, 10, White)
	l.SpriteCrop(1, "T", "bar", 5, 5, 40, 0)
	l.Text(1, "f", "ab", 0, 0, White)
	l.Sprite(1, "T", "missing", 0, 0)
	r.Draw(l)
	r.Draw(l) // second frame reuses the cached atlas textures
	if sc.UI2D.QuadCount() != 2*(1+1+2) {
		t.Fatalf("quads = %d", sc.UI2D.QuadCount())
	}
	if got := len(dev.Textures) - before; got != 2 { // "atlas" and "fontatlas"
		t.Fatalf("uploaded %d atlases, want 2", got)
	}
	if !r.Missing["sprite T/missing"] {
		t.Fatalf("missing not recorded: %v", r.Missing)
	}
	r.Close()
	if len(dev.Textures) != before {
		t.Fatal("atlases not freed")
	}
}

// A cropped Rotation:1 sprite (sbvb_ce, stored 100 wide x 4 high, logical 4x100)
// crops along the logical y, which is the stored x axis.
func TestSpriteQuadRotatedCrop(t *testing.T) {
	a := newFake().add("T", "ce", 4, 100, 10, 20)
	r := a.sprites["T/CE"]
	r.Rotation = 1
	r.SrcX2, r.SrcY2 = r.SrcX1+99, r.SrcY1+3
	a.sprites["T/CE"] = r
	l := &DrawList{}
	l.SpriteCrop(1, "T", "ce", 0, 0, 4, 30)
	q, _ := l.Expand(a)
	if len(q) != 1 || q[0].W != 4 || q[0].H != 30 || q[0].Rot != 3 {
		t.Fatalf("quad = %+v", q)
	}
	// Rot 3: the logical top is the stored right edge.
	if q[0].SX1 != 10+70 || q[0].SX2 != 10+99 || q[0].SY1 != 20 || q[0].SY2 != 23 {
		t.Fatalf("source = %v", q[0])
	}
}

func TestBuildCriticalStrip(t *testing.T) {
	l := BuildCriticalStrip(Default, []byte("ABA"), 1)
	want := []struct {
		name string
		x    int
	}{{"LIGHT", 18}, {"HEAVYOFF", 63}, {"LIGHTOFF", 108}}
	if len(l.Cmds) != 3 {
		t.Fatalf("cmds %d", len(l.Cmds))
	}
	for i, w := range want {
		c := l.Cmds[i]
		if c.Sprite != w.name || c.X != w.x || c.Y != Default.H-161 || c.Layer != 10 || c.Table != TableCritical {
			t.Fatalf("cmd %d = %+v want %v", i, c, w)
		}
	}
}
