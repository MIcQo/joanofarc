package ui

import (
	"strings"
	"testing"

	"joanofarc/internal/ui/minimap"
)

// i10 Q6: bars are W*55/640*alpha/255 high, black, layer 10, never in state 6;
// the colour alpha is forced to 255 in states 7 and 8.
func TestLetterboxBars(t *testing.T) {
	if LetterboxHeight(1024, 255) != 88 || LetterboxHeight(1024, 0) != 0 || LetterboxHeight(1024, 127.5) != 44 {
		t.Fatalf("heights %d %d %d", LetterboxHeight(1024, 255), LetterboxHeight(1024, 0), LetterboxHeight(1024, 127.5))
	}
	l := BuildWipe(Default, WipeModel{Bars: true, BarState: 2, BarAlpha: 255})
	if l.String() != "rect L10 @0,0 1024x88 rgba=0,0,0,255\nrect L10 @0,680 1024x88 rgba=0,0,0,255\n" {
		t.Fatalf("bars:\n%s", l)
	}
	l = BuildWipe(Default, WipeModel{Bars: true, BarState: 1, BarAlpha: 128})
	if !strings.Contains(l.String(), "1024x44 rgba=0,0,0,128") {
		t.Fatalf("half alpha:\n%s", l)
	}
	if n := len(BuildWipe(Default, WipeModel{Bars: true, BarState: 6, BarAlpha: 255}).Cmds); n != 0 {
		t.Fatalf("state 6 draws no bars, got %d", n)
	}
	if n := len(BuildWipe(Default, WipeModel{BarState: 2, BarAlpha: 255}).Cmds); n != 0 {
		t.Fatal("inactive object draws no bars")
	}
	if n := len(BuildWipe(Default, WipeModel{Bars: true, BarState: 2, BarAlpha: 2}).Cmds); n != 0 {
		t.Fatal("h <= 1 draws nothing")
	}
	l = BuildLetterbox(Default, WipeModel{Bars: true, BarState: 8, BarAlpha: 100, BarOpaque: true})
	if l.Cmds[0].Color.A != 255 || l.Cmds[0].H != 34 { // 88*100/255 = 34.5 -> 34, colour alpha forced
		t.Fatalf("opaque bars:\n%s", l)
	}
}

// i10 Q6: state 8 fills black left of the sweep, state 6 right of it; the flip
// flag mirrors the texture.
func TestWipeSidesAndFlip(t *testing.T) {
	l := BuildWipe(Default, WipeModel{Visible: true, Sweep: true, State: 8, Offset: 300, TexW: WipeTexW, Flip: true})
	want := "image L10 cut_scene_texture src 0,0 512x1024 @300,0 512x768 flip\nrect L10 @0,0 300x768 rgba=0,0,0,255\n"
	if l.String() != want {
		t.Fatalf("state 8:\n%s\nwant\n%s", l, want)
	}
	q, _ := l.Expand(newFake())
	if !q[0].FlipX {
		t.Fatal("flip must reach the quad")
	}
	// Fully ahead of the sweep (offset <= 0): no left fill.
	if l = BuildWipe(Default, WipeModel{Visible: true, Sweep: true, State: 8, Offset: -100, TexW: WipeTexW}); strings.Contains(l.String(), "rect") {
		t.Fatalf("no black left of an offscreen sweep:\n%s", l)
	}
}

// A flipped sweep partly off the left edge crops the mirrored source range.
func TestWipeFlipCropsOppositeEdge(t *testing.T) {
	for _, tc := range []struct {
		flip bool
		src  int
	}{{false, 100}, {true, 0}} {
		l := BuildWipe(Default, WipeModel{Visible: true, Sweep: true, State: 8, Offset: -100, TexW: WipeTexW, Flip: tc.flip})
		if c := l.Cmds[0]; c.SrcX != tc.src || c.CropW != 412 {
			t.Fatalf("flip=%v: SrcX %d CropW %d, want %d 412", tc.flip, c.SrcX, c.CropW, tc.src)
		}
	}
}

func TestDialogGateOpen(t *testing.T) {
	if !DialogGateOpen(2, 255) || DialogGateOpen(2, 254.9) || DialogGateOpen(1, 255) || DialogGateOpen(0, 0) {
		t.Fatal("gate is state 2 with alpha 255")
	}
	a := newFake()
	if n := len(BuildDialog(a, Default, &DialogModel{Text: "hi", Shown: -1}).Cmds); n != 0 {
		t.Fatal("ungated dialog draws nothing")
	}
	l := BuildDialog(a, Default, &DialogModel{BarState: 2, BarAlpha: 255, Text: "hi", Shown: -1})
	for _, c := range l.Cmds {
		if c.Kind == CmdRect {
			t.Fatal("the dialog has no fill of its own")
		}
	}
}

// i10 Q1a: dedupe by (mission, case-insensitive text), no cap, per-mission clear.
func TestMsgLogDedupe(t *testing.T) {
	var l MsgLog
	if !l.Add(1, LogDialog, "Hello", "ALENCON1") || l.Add(1, LogAttention, "HELLO", "") || !l.Add(2, LogDialog, "Hello", "") {
		t.Fatal("duplicate rule: same mission and text (case-insensitive) is refused, another mission is not")
	}
	if l.Add(1, LogDialog, "", "") {
		t.Fatal("empty text")
	}
	for i := 0; i < 500; i++ {
		l.Add(1, LogDialog, strings.Repeat("x", i+1), "")
	}
	if len(l.Entries()) != 502 {
		t.Fatalf("no cap: %d", len(l.Entries()))
	}
	l.ClearMission(1)
	if e := l.Entries(); len(e) != 1 || e[0].Mission != 2 {
		t.Fatalf("clear: %+v", e)
	}
}

// i10 Q1c: the SMS queue.
func TestSMSTicker(t *testing.T) {
	var s SMSTicker
	s.Push("a", 0, 0)
	s.Push("b", 0, 0)
	if s.Head() != "a" {
		t.Fatal("append at the tail")
	}
	s.Push("urgent", 1, 0) // interrupts: dismisses the head, inserted first
	if s.Head() != "urgent" || len(s.Nodes) != 2 || s.Nodes[1].Text != "b" {
		t.Fatalf("interrupt: %+v", s.Nodes)
	}
	s.Push("f1", 0, 1)
	s.Push("f2", 0, 1)
	s.Push("f3", 0, 1) // flag 1 drops the queued flag-1 nodes first
	if len(s.Nodes) != 3 || s.Nodes[2].Text != "f3" {
		t.Fatalf("flag 1: %+v", s.Nodes)
	}
	// The 3000 ms hold starts once the line has slid in (fade 1.5/s: 0.67 s),
	// and the line pops after it has slid out again.
	ms := 0
	for ; s.Head() == "urgent" && ms < 20000; ms += 2 {
		s.Advance(2)
	}
	if s.Head() != "b" || ms < 3000+660 || ms > 3000+660+1500 {
		t.Fatalf("popped %q after %d ms", s.Head(), ms)
	}
}

// i22 addendum B3: slide-in at 2700 px/s (accel -1000), hold, text out with
// +1600, the bar after the text passed 20 % of its width; frame length does
// not matter.
func TestSMSSlideTimeline(t *testing.T) {
	run := func(dt int) (arrived, popped int, barLate bool) {
		s := SMSTicker{Measure: func(string) int { return 300 }}
		s.Push("You have picked up a sword.", 0, 0)
		s.Advance(dt)
		if s.W1.X >= 0 || s.W2.X >= 0 || s.W1.Alpha > 0.1 {
			t.Fatalf("starts off screen: %d %d", s.W1.X, s.W2.X)
		}
		ms := dt
		for ; s.Head() != "" && ms < 20000; ms += dt {
			s.Advance(dt)
			if arrived == 0 && s.W1.X == 0 && s.W1.Alpha == 1 && s.W2.X == 0 {
				arrived = ms
			}
			if s.state == smsOutBar && s.W1.X > -60 {
				barLate = true // the bar may only leave once the text is 60 px (20 %) out
			}
		}
		return arrived, ms, barLate
	}
	a2, p2, late := run(2)
	a33, p33, _ := run(33)
	if late {
		t.Fatal("the bar left before the text passed 20 % of its width")
	}
	if a2 < 660 || a2 > 700 { // alpha 1.5/s dominates the 0.1 s slide
		t.Fatalf("arrival %d ms", a2)
	}
	if d := a2 - a33; d < -34 || d > 34 {
		t.Fatalf("arrival differs: %d vs %d", a2, a33)
	}
	if d := p2 - p33; d < -100 || d > 100 {
		t.Fatalf("pop differs: %d vs %d", p2, p33)
	}
	if p2 < a2+3000+400 {
		t.Fatalf("popped too early: %d (arrived %d)", p2, a2)
	}
}

func TestBuildSMSDrawsBarAndBlackText(t *testing.T) {
	s := SMSTicker{Measure: func(string) int { return 300 }}
	s.Push("Map loaded.", 0, 0)
	for i := 0; i < 400; i++ {
		s.Advance(2)
	}
	out := BuildSMS(newFake(), Default, &s).String()
	if !strings.Contains(out, "QSAVE/QLC_BAR @0,516") || !strings.Contains(out, `text L9 "Map loaded." font=Goudy14(22) white @0,518`) || !strings.Contains(out, "rgba=0,0,0,255") {
		t.Fatalf("draw list:\n%s", out)
	}
}

func TestHUDAmmoAndPortrait(t *testing.T) {
	if HUDPortrait("joan") != "JOAN1" || HUDPortrait("") != "" {
		t.Fatal("portrait = CFileName + 1")
	}
	a := newFake().add(TableMainGame, "PLVLBAR", 100, 8, 0, 0)
	s := BuildHUD(a, Default, &HUDModel{Show: true, Player: PlayerStats{Level: 1, Ammo: -4, XPNext: 1000}}).String()
	if !strings.Contains(s, `text L9 "0" font=verdana_12_regular_black_outline @104,744`) {
		t.Fatalf("no ammo shows 0:\n%s", s)
	}
}

// i10 Q7: window, crop and the verified destination table of the hero tile.
func TestMinimapTileTransform(t *testing.T) {
	// Hero at the middle of a 200x200 tile whose world rect is 0..1000.
	w := minimap.TileWindow(500, 500, 0, 1000, 1000, 0, 200, 200)
	if w != (minimap.Window{U4: 0, U5: 0, U6: 199, U7: 199}) {
		t.Fatalf("window %+v", w)
	}
	// Hero near the tile's top-left: u4/u5 negative.
	w = minimap.TileWindow(100, 900, 0, 1000, 1000, 0, 200, 200) // cx = 20, cy = 20
	if w != (minimap.Window{U4: -80, U5: -80, U6: 119, U7: 119}) {
		t.Fatalf("window %+v", w)
	}
	sx0, sy0, sx1, sy1, ok := w.Crop(200, 200)
	if !ok || sx0 != 0 || sy0 != 0 || sx1 != 119 || sy1 != 119 {
		t.Fatalf("crop %d,%d..%d,%d", sx0, sy0, sx1, sy1)
	}
	const L = 813
	for r, want := range [4][2]int{{L + 80, 10 + 80}, {L + 80, 10}, {L, 10}, {L, 10 + 80}} {
		if x, y := w.Dest(r, L); x != want[0] || y != want[1] {
			t.Errorf("r=%d dest (%d,%d), want %v", r, x, y, want)
		}
	}
	w = minimap.Window{U4: 30, U5: 40, U6: 229, U7: 239}
	for r, want := range [4][2]int{{L, 10}, {L, 40}, {L + 30, 50}, {L + 40, 10}} {
		if x, y := w.Dest(r, L); x != want[0] || y != want[1] {
			t.Errorf("u4>=0 r=%d dest (%d,%d), want %v", r, x, y, want)
		}
	}
	if minimap.TurnCW(0) != 0 || minimap.TurnCW(1) != 3 || minimap.TurnCW(2) != 2 || minimap.TurnCW(3) != 1 || minimap.TurnCW(-1) != 1 {
		t.Fatal("r counter-clockwise quarter turns = (4-r)%4 clockwise")
	}
	// Neighbours are needed only on the sides the window leaves.
	w = minimap.Window{U4: -80, U5: 10, U6: 119, U7: 209}
	need := func(n minimap.Neighbour) bool { return w.Needed(n, 200, 200) }
	if !need(minimap.Neighbour{DCol: -1}) || need(minimap.Neighbour{DCol: 1}) || need(minimap.Neighbour{DRow: -1}) ||
		!need(minimap.Neighbour{DRow: 1}) || !need(minimap.Neighbour{DCol: -1, DRow: 1}) || need(minimap.Neighbour{DCol: 1, DRow: 1}) {
		t.Fatal("neighbour selection")
	}
}

// A rotated tile keeps its source crop and swaps the destination size.
func TestSpriteTurnQuad(t *testing.T) {
	a := newFake().add("S1L1W", "z0r01c01", 200, 200, 0, 0)
	l := &DrawList{Cmds: []Cmd{{Kind: CmdSprite, Table: "S1L1W", Sprite: "z0r01c01", X: 10, Y: 10, SrcX: 0, SrcY: 0, CropW: 120, CropH: 60, Turn: 3, Color: White}}}
	q, miss := l.Expand(a)
	if len(miss) != 0 || len(q) != 1 || q[0].Rot != 3 || q[0].W != 60 || q[0].H != 120 || q[0].SX2-q[0].SX1 != 119 {
		t.Fatalf("quad %+v (%v)", q, miss)
	}
}

// The original tests left, up, down, right, then UL, UR, DL, DR [C i24 s3].
func TestNeighbourOrder(t *testing.T) {
	want := [8]minimap.Neighbour{{DCol: -1}, {DRow: -1}, {DRow: 1}, {DCol: 1}, {DCol: -1, DRow: -1}, {DCol: 1, DRow: -1}, {DCol: -1, DRow: 1}, {DCol: 1, DRow: 1}}
	if minimap.NeighbourTable != want {
		t.Fatalf("%v", minimap.NeighbourTable)
	}
}

// i10 Q1a: an attention record's popup name M0000 is logged as M0009.
func TestMsgLogAttentionPortraitRemap(t *testing.T) {
	l := &MsgLog{}
	l.Add(1, LogAttention, "a", "M0000")
	l.Add(1, LogDialog, "b", "M0000")
	e := l.Entries()
	if e[0].Portrait != "M0009" || e[1].Portrait != "M0000" {
		t.Fatalf("portraits %q %q", e[0].Portrait, e[1].Portrait)
	}
}
