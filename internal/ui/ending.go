package ui

import (
	"image/color"
	"math"
)

// Tween is the widget animator shared by every UI element that slides, zooms
// or fades (0x61E020 move, 0x61EA80 scale, 0x61F1B0 alpha) [C i22 section 1].
// Positions and sizes are whole pixels (int16 in the original); motion is a
// closed form of the time since the call, so it is the same at any frame
// length. The sub-pixel accumulators of the original apply whole pixels only,
// which is a truncation of the travelled distance.
type Tween struct {
	X, Y, W, H int
	Alpha      float32

	mv  *twMove
	sc  *twScale
	alp *twAlpha
}

type twMove struct {
	x0, y0, tx, ty int
	speed, accel   float64
	delay, t       float64 // ms
}

type twScale struct {
	x0, y0, w0, h0 int
	tw, th         int
	speed          float64
	anchor         int
	delay, t       float64
}

type twAlpha struct {
	a0, target float32
	rate       float64 // per second
	delay, t   float64
}

// Move is 0x61E020: slide the top-left to (x, y). instant teleports. Otherwise
// the velocity vector is speed along the delta, speed changing by accel per
// second; delayMs elapses first. A speed <= 0 without a positive accel cancels.
func (w *Tween) Move(x, y int, speed, accel float64, instant bool, delayMs int) {
	w.mv = nil
	if instant {
		w.X, w.Y = x, y
		return
	}
	if (x == w.X && y == w.Y) || speed < 0 || (speed == 0 && accel <= 0) {
		return
	}
	w.mv = &twMove{x0: w.X, y0: w.Y, tx: x, ty: y, speed: speed, accel: accel, delay: float64(delayMs)}
}

// Scale is 0x61EA80: the new size is trunc(factor * the current size); anchor
// says which corner or edge stays put (0 bottom-right, 1 centre, 2 top-left, 3
// top-right, 4 bottom-left, 5 x centred + top, 6 x centred + bottom). Factors
// of 1 or less than 0 and anchors outside 0..6 do nothing.
func (w *Tween) Scale(factor, speed float64, anchor int, instant bool, delayMs int) {
	if factor == 1 || factor < 0 || anchor < 0 || anchor > 6 {
		return
	}
	tw, th := int(factor*float64(w.W)), int(factor*float64(w.H))
	if instant {
		w.sc = nil
		w.X, w.Y = anchored(anchor, w.X, w.Y, w.W, w.H, tw, th)
		w.W, w.H = tw, th
		return
	}
	w.sc = &twScale{x0: w.X, y0: w.Y, w0: w.W, h0: w.H, tw: tw, th: th, speed: speed, anchor: anchor, delay: float64(delayMs)}
}

// Fade is 0x61F1B0: alpha moves to target at rate units per second.
func (w *Tween) Fade(target float32, rate float64, instant bool, delayMs int) {
	w.alp = nil
	if instant {
		w.Alpha = target
		return
	}
	if w.Alpha == target {
		return
	}
	w.alp = &twAlpha{a0: w.Alpha, target: target, rate: rate, delay: float64(delayMs)}
}

// Resize sets the size without moving the top-left (0x61E370 with instant).
func (w *Tween) Resize(width, height int) { w.W, w.H = width, height }

// Idle reports that nothing is animating.
func (w *Tween) Idle() bool { return w.mv == nil && w.sc == nil && w.alp == nil }

// anchored returns the top-left of a w0 x h0 rect at (x, y) resized to nw x nh
// with the given fixed anchor.
func anchored(anchor, x, y, w0, h0, nw, nh int) (int, int) {
	x2, y2 := x+w0, y+h0
	switch anchor {
	case 0:
		return x2 - nw, y2 - nh
	case 1:
		return x + (w0-nw)/2, y + (h0-nh)/2
	case 3:
		return x2 - nw, y
	case 4:
		return x, y2 - nh
	case 5:
		return x + (w0-nw)/2, y
	case 6:
		return x + (w0-nw)/2, y2 - nh
	}
	return x, y
}

// Advance moves the widget by dtMS.
func (w *Tween) Advance(dtMS int64) {
	d := float64(dtMS)
	if m := w.mv; m != nil {
		if m.delay > 0 {
			use := math.Min(m.delay, d)
			m.delay -= use
			m.t += d - use
		} else {
			m.t += d
		}
		dx, dy := float64(m.tx-m.x0), float64(m.ty-m.y0)
		length := math.Hypot(dx, dy)
		t := m.t / 1000
		if m.accel < 0 && m.speed > 0 { // the speed cannot go below 0: the move stalls there
			t = math.Min(t, m.speed/-m.accel)
		}
		s := m.speed*t + m.accel*t*t/2
		if s >= length || (m.accel > 0 && m.speed == 0 && s <= 0 && m.t > 0 && length == 0) {
			w.X, w.Y, w.mv = m.tx, m.ty, nil
		} else if s > 0 {
			w.X, w.Y = m.x0+int(s*dx/length), m.y0+int(s*dy/length)
		}
	}
	if c := w.sc; c != nil {
		if c.delay > 0 {
			use := math.Min(c.delay, d)
			c.delay -= use
			c.t += d - use
		} else {
			c.t += d
		}
		dw, dh := float64(c.tw-c.w0), float64(c.th-c.h0)
		length := math.Hypot(dw, dh)
		s := c.speed * c.t / 1000
		if length == 0 || s >= length {
			w.W, w.H = c.tw, c.th
			w.X, w.Y = anchored(c.anchor, c.x0, c.y0, c.w0, c.h0, c.tw, c.th)
			w.sc = nil
		} else if s > 0 {
			nw, nh := c.w0+int(s*dw/length), c.h0+int(s*dh/length)
			w.W, w.H = nw, nh
			w.X, w.Y = anchored(c.anchor, c.x0, c.y0, c.w0, c.h0, nw, nh)
		}
	}
	if a := w.alp; a != nil {
		if a.delay > 0 {
			use := math.Min(a.delay, d)
			a.delay -= use
			a.t += d - use
		} else {
			a.t += d
		}
		step := float32(a.rate * a.t / 1000)
		cur := a.a0
		if a.target > a.a0 {
			cur = min(a.a0+step, a.target)
		} else {
			cur = max(a.a0-step, a.target)
		}
		w.Alpha = cur
		if cur == a.target {
			w.alp = nil
		}
	}
}

// ---- the ending slide show (0x6CE100 ctor, 0x6D19E0 show, 0x6CE450 update) ----

// Ending kinds.
const (
	EndingGood = 0 // NEXT MISSION on mission 8
	EndingBad  = 1 // show_ending(1), Joan captured
)

// Ending constants [C i22 section 4].
const (
	endingZoom     = 1.779 // 0x3FE3B646: every picture is first enlarged to 177.9 %
	endingFadeA    = 0.2   // picture fade rate per second
	endingFadeB    = 0.3   // text fade-out rate
	endingHeadMS   = 3000  // state 0: black before the first picture
	endingFinHold  = 4000  // bad ending: Fin fades out from this state time
	endingLastFade = 19500 // good ending, show state 15: the Fin picture fades
	FontEnding     = "dauphin_14_bold"
)

// endMove is a B scroll: B.move(x, y, speed, accel, delay).
type endMove struct {
	x, y  int
	speed float64
	accel float64
	delay int
}

// endSlide is one picture + text step. Its show state is the odd state it
// belongs to; the swap into it runs when both widgets have faded out.
type endSlide struct {
	state  int // show state (1, 3, ...)
	sprite string
	// A: start offset of the 1.779x picture, an optional second instant scale
	// (0 = none), then a zoom (zoomF != 0) or a pan, and the fade-in delay.
	pre            float64
	x0, y0         int
	zoomF, zoomV   float64
	zoomAnchor     int
	panX, panY     int
	panV           float64
	aDelay         int
	keepA          bool // the picture of the previous slide stays: only the text changes
	text           []int
	bx, by, bw, bh int
	scroll         *endMove
	bRate          float64 // static text fade-in rate per second
	bDelay         int
	bFadeRate      float64 // text fade-out rate per second (0 = endingFadeB)
	idleZoom       bool    // 0x6CF82F: A.Scale(0.615, 33, 0) whenever A neither moves nor scales
	aFade, bFade   int     // ms of the state timer at which A / B start to fade out (0 = never)
	sndAt          int
	snd            string
}

// The per-slide table of i22 section 4 / appendix A. A thresholds follow the
// call order of the fcomps (first threshold = A, second = B) [S]; one
// threshold fades both.
var goodSlides = []endSlide{
	{state: 1, sprite: "good1", x0: -745, y0: -53, zoomF: 0.63, zoomV: 33, zoomAnchor: 3, text: []int{1},
		bx: 40, by: 20, bw: 590, bh: 220, bRate: 0.5, bDelay: 2000, aFade: 19000, bFade: 21000, sndAt: 2000, snd: "END_GOOD_1"},
	{state: 3, sprite: "good2", x0: -745, y0: -453, panX: -45, panY: -53, panV: 33, text: []int{2},
		bx: 450, by: 768, bw: 1000, bh: 968, scroll: &endMove{450, 460, 45, -3, 2000}, aFade: 19800, bFade: 21800, sndAt: 2000, snd: "END_GOOD_2"},
	{state: 5, sprite: "good3", x0: -399, y0: -53, panX: -399, panY: -453, panV: 32, text: []int{3},
		bx: 450, by: 768, bw: 1000, bh: 968, scroll: &endMove{450, 460, 45, -3, 2000}, aFade: 8750, sndAt: 2000, snd: "END_GOOD_3"},
	{state: 7, sprite: "good4", x0: -58, y0: -53, zoomF: 0.63, zoomV: 50, zoomAnchor: 2, aFade: 8750, bFade: 6750},
	{state: 9, sprite: "good5", x0: -745, y0: -53, zoomF: 0.562, zoomV: 44, zoomAnchor: 3, text: []int{4},
		bx: 450, by: 768, bw: 1000, bh: 968, scroll: &endMove{450, 460, 50, -4, 1500}, aFade: 14700, bFade: 17700, sndAt: 1500, snd: "END_GOOD_4"},
	{state: 11, sprite: "good6", x0: -740, y0: -277, panX: -58, panY: -277, panV: 30, text: []int{5},
		bx: 50, by: 460, bw: 600, bh: 660, bRate: 0.5, bDelay: 2000, aFade: 17800, bFade: 20800, sndAt: 2000, snd: "END_GOOD_5"},
	{state: 13, sprite: "good7", pre: 0.615, x0: -53, y0: -70, zoomF: 1.627, zoomV: 37, zoomAnchor: 5, aDelay: 3000, text: []int{6},
		bx: 237, by: 0, bw: 787, bh: 768, bRate: 0.5, aFade: 17200, bFade: 22200, sndAt: 0, snd: "END_GOOD_6"},
}

// good8 is the Fin art (show state 15): text 7 stays up from the swap.
var good8 = endSlide{state: 15, sprite: "good8", x0: -399, y0: -530, zoomF: 0.617, zoomV: 30, zoomAnchor: 6, aDelay: 3000,
	text: []int{7}, bx: 237, by: 0, bw: 787, bh: 768, bRate: 0.5, snd: "END_GOOD_7"}

var badSlides = []endSlide{
	{state: 1, sprite: "bad1", pre: 0.682, x0: -109, y0: -67, zoomF: 1.333, zoomV: 19, zoomAnchor: 4, text: []int{9},
		bx: 400, by: 768, bw: 950, bh: 1068, scroll: &endMove{400, -300, 33, 0, 2000}, aFade: 22200, bFade: 25700, bFadeRate: 0.2, sndAt: 2500, snd: "END_BAD_1"},
	{state: 3, sprite: "bad2", x0: -743, y0: -519, zoomF: 0.615, zoomV: 38, zoomAnchor: 0, text: []int{10},
		bx: 60, by: 768, bw: 610, bh: 1068, scroll: &endMove{60, -300, 39, 0, 2000}, aFade: 18900, bFade: 23900, sndAt: 2500, snd: "END_BAD_2"},
	{state: 5, keepA: true, text: []int{11}, bx: 237, by: 0, bw: 787, bh: 768, bRate: 0.3, aFade: 14200, bFade: 14200, sndAt: 500, snd: "END_BAD_3"},
	{state: 7, sprite: "bad3", x0: -53, y0: -53, panX: -745, panY: -502, panV: 50, text: []int{12, 13},
		bx: 237, by: 0, bw: 787, bh: 768, bRate: 0.4, idleZoom: true, aFade: 38600, bFade: 38600, sndAt: 500, snd: "END_BAD_4"},
	{state: 9, sprite: "bad4", x0: -55, y0: -278, panX: -744, panY: -278, panV: 28, text: []int{14, 15},
		bx: 65, by: 768, bw: 615, bh: 1068, scroll: &endMove{65, -300, 35, 0, 1500}, aFade: 20000, bFade: 25000, sndAt: 2000, snd: "END_BAD_5"},
	{state: 11, sprite: "bad5", x0: -399, y0: -514, zoomF: 0.617, zoomV: 30, zoomAnchor: 6, aDelay: 2000, text: []int{16},
		bx: 237, by: 0, bw: 787, bh: 768, bRate: 0.5, bFade: 16100, sndAt: 500, snd: "END_BAD_6"},
	{state: 13, keepA: true, text: []int{17}, bx: 237, by: 0, bw: 787, bh: 768, bRate: 0.5, aFade: 7700, bFade: 10700, sndAt: 500, snd: "END_BAD_7"},
}

// EndingModel is the slide show object. Both endings run in the paused mission
// and finish by handing over to the credits (mode 15).
type EndingModel struct {
	Kind    int
	State   int   // obj+0x231: even = swap, odd = show
	TimeMS  int64 // obj+0x22D, reset at every swap
	A, B, C Tween // picture, text block, "Fin" art
	// Sprite is the picture currently held by A; Text the B text rows
	// concatenated; BX/BY/BW/BH are B's wrap box (B.W/H hold the box too).
	Sprite string
	Texts  []int
	Sounds []string // cues raised since the last Drain
	done   bool

	cur                     *endSlide
	aFaded, bFaded, snd     bool
	cFaded, lastFade, cShow bool
}

// NewEnding starts the show (0x6D19E0): the first picture comes after the black
// 3 s of state 0.
func NewEnding(kind int) *EndingModel {
	e := &EndingModel{Kind: kind}
	e.A.Resize(1024, 744)
	e.C = Tween{X: 365, Y: 291, W: 294, H: 186}
	return e
}

// Done reports the teardown (0x41C780(0), 0x6D1D30, setter(15)): the engine
// then goes to the credits.
func (e *EndingModel) Done() bool { return e.done }

// DrainSounds returns and clears the cues raised since the last call.
func (e *EndingModel) DrainSounds() []string {
	s := e.Sounds
	e.Sounds = nil
	return s
}

func (e *EndingModel) slideFor(state int) *endSlide {
	if e.Kind == EndingGood {
		if state == good8.state {
			return &good8
		}
		for i := range goodSlides {
			if goodSlides[i].state == state {
				return &goodSlides[i]
			}
		}
		return nil
	}
	for i := range badSlides {
		if badSlides[i].state == state {
			return &badSlides[i]
		}
	}
	return nil
}

// pictureSize is the native size of a slide sprite (1024 x 744 for the
// shipped end pictures) [C i15 Q8b]; tests and the engine may override it.
var EndingPictureW, EndingPictureH = 1024, 744

// setup is the swap: the picture and text of the next show state are built
// with the recipe of i22 section 4 and the state advances.
func (e *EndingModel) setup(next int) {
	s := e.slideFor(next)
	e.State, e.TimeMS, e.cur = next, 0, s
	e.aFaded, e.bFaded, e.snd = false, false, false
	if s == nil {
		return
	}
	if !s.keepA {
		e.Sprite = s.sprite
		e.A.Resize(EndingPictureW, EndingPictureH)
		e.A.Fade(0, 0, true, 0)
		e.A.Fade(1, endingFadeA, false, s.aDelay)
		e.A.Scale(endingZoom, 1, 0, true, 0)
		if s.pre != 0 {
			e.A.Scale(s.pre, 1, 0, true, 0)
		}
		e.A.Move(s.x0, s.y0, 1, 0, true, 0)
		switch {
		case s.zoomF != 0:
			e.A.Scale(s.zoomF, s.zoomV, s.zoomAnchor, false, 0)
		case s.panV != 0:
			e.A.Move(s.panX, s.panY, s.panV, 0, false, 0)
		}
	}
	if len(s.text) > 0 {
		e.Texts = s.text
		e.B.Move(s.bx, s.by, 1, 0, true, 0)
		// T4074a0 (0x6299B0) sets the rect's x2/y2 (+0xD/+0xF): bw/bh are bottom-right
		// coordinates, so the wrap box is (bw-bx) x (bh-by) = 550 wide on every slide.
		e.B.Resize(s.bw-s.bx, s.bh-s.by)
		if s.scroll != nil {
			e.B.Fade(1, 1, true, 0)
			e.B.Move(s.scroll.x, s.scroll.y, s.scroll.speed, s.scroll.accel, false, s.scroll.delay)
		} else {
			e.B.Fade(0, 1, true, 0)
			e.B.Fade(1, s.bRate, false, s.bDelay)
		}
	}
}

// Advance runs the state machine by dtMS of real time.
func (e *EndingModel) Advance(dtMS int64) {
	if e.done {
		return
	}
	e.A.Advance(dtMS)
	e.B.Advance(dtMS)
	e.C.Advance(dtMS)
	e.TimeMS += dtMS
	switch {
	case e.State == 0:
		if e.TimeMS >= endingHeadMS {
			e.setup(1)
		}
	case e.Kind == EndingBad && e.State >= 15:
		e.finBad()
	case e.Kind == EndingGood && e.State == 15:
		e.finGood()
	case e.Kind == EndingGood && e.State == 16:
		e.finHold()
	case e.State%2 == 0:
		e.swap()
	default:
		e.show()
	}
}

// show is an odd state: the cue, then the picture and text fade-outs at their
// thresholds; the swap follows when both are invisible.
func (e *EndingModel) show() {
	s := e.cur
	if s == nil {
		e.State++
		return
	}
	if !e.snd && s.snd != "" && e.TimeMS >= int64(s.sndAt) {
		e.snd = true
		e.Sounds = append(e.Sounds, s.snd)
	}
	if s.aFade > 0 && !e.aFaded && e.TimeMS >= int64(s.aFade) {
		e.aFaded = true
		e.A.Fade(0, endingFadeA, false, 0)
	}
	if s.bFade > 0 && !e.bFaded && e.TimeMS >= int64(s.bFade) {
		e.bFaded = true
		rate := endingFadeB
		if s.bFadeRate != 0 {
			rate = s.bFadeRate
		}
		e.B.Fade(0, rate, false, 0)
	}
	if s.idleZoom && e.A.mv == nil && e.A.sc == nil {
		e.A.Scale(0.615, 33, 0, false, 0)
	}
	aGone := s.aFade == 0 || (e.aFaded && e.A.Alpha == 0) // 0x6CF8A0: only the alpha is tested, a running pan/scroll never stalls the swap
	bGone := s.bFade == 0 || (e.bFaded && e.B.Alpha == 0)
	if e.aFaded || e.bFaded {
		if aGone && bGone {
			e.State++
			e.TimeMS = 0
		}
	}
}

// swap is an even state: both widgets are 0, so the next picture is loaded.
func (e *EndingModel) swap() {
	if e.Kind == EndingGood && e.State == 14 {
		// n = 7 goes up and good8 (the Fin art) is loaded; END_GOOD_7 plays.
		e.setup(15)
		e.Sounds = append(e.Sounds, good8.snd)
		e.snd = true
		return
	}
	if e.Kind == EndingBad && e.State == 14 {
		// The last text is gone: state 15, Fin fades in (0x6D0B74 C.alpha(1, 0.5)).
		e.State, e.TimeMS = 15, 0
		e.C.Fade(1, 0.5, false, 0)
		return
	}
	e.setup(e.State + 1)
}

// finGood is good-ending state 15: the Fin picture fades at 19.5 s and then
// widget C (the "Fin" sprite) is raised.
func (e *EndingModel) finGood() {
	if !e.lastFade && e.TimeMS >= endingLastFade {
		e.lastFade = true
		e.A.Fade(0, endingFadeA, false, 0)
		e.B.Fade(0, 0.5, false, 0)
	}
	if e.lastFade && e.B.Alpha == 0 && e.B.Idle() {
		e.C.Fade(1, 0.5, false, 0)
		e.State, e.TimeMS = 16, 0
	}
}

// finBad is bad-ending state 15: Fin fades in, at 4000 ms it fades out and the
// teardown follows when C is 0 again (0x6D0CC0). The cFaded gate keeps a 0 ms
// first frame from ending the show at once [H] (i57 r5).
func (e *EndingModel) finBad() {
	if !e.cFaded && e.TimeMS >= endingFinHold {
		e.cFaded = true
		e.C.Fade(0, endingFadeA, false, 0)
	}
	if e.cFaded && e.C.Alpha == 0 && e.C.Idle() {
		e.done = true
	}
}

// finHold is good-ending state 16: C fades out as soon as A is 0 (0x6D0D46,
// no hold) and the teardown follows when C reaches 0.
func (e *EndingModel) finHold() {
	if !e.cFaded && e.A.Alpha == 0 {
		e.cFaded = true
		e.C.Fade(0, endingFadeA, false, 0)
	}
	if e.cFaded && e.C.Alpha == 0 && e.C.Idle() {
		e.done = true
	}
}

// ---- drawing ----

// endingTable is the INTERFAC.SET table of a picture sprite (G_END1..8,
// B_END1..5: two show states per table, bad 5-8 share B_END3).
func endingTable(sprite string) string {
	if len(sprite) < 4 {
		return ""
	}
	switch {
	case len(sprite) > 4 && sprite[:4] == "good":
		return "G_END" + sprite[4:]
	case sprite[:3] == "bad":
		return "B_END" + sprite[3:]
	}
	return ""
}

func alphaByte(a float32) uint8 {
	return uint8(max(0, min(255, int(a*255))))
}

// BuildEnding draws the show: black, picture A (scaled), text B (clipped by the
// wrap box), Fin C and the letterbox masks last [C 0x6CE450].
func BuildEnding(a Assets, l Layout, e *EndingModel) *DrawList {
	out := &DrawList{}
	out.Rect(1, 0, 0, l.W, l.H, color.NRGBA{0, 0, 0, 255})
	if e.Sprite != "" && e.A.Alpha > 0 {
		out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: 1, Table: endingTable(e.Sprite), Sprite: e.Sprite,
			X: e.A.X, Y: e.A.Y, DstW: e.A.W, DstH: e.A.H, Color: color.NRGBA{255, 255, 255, alphaByte(e.A.Alpha)}})
	}
	// Order is black, A, mask_t, mask_b, text, Fin; masks tinted black (0x6D0E54).
	black := color.NRGBA{0, 0, 0, 255}
	out.SpriteTint(1, "ENDING", "mask_t", 0, 0, black)
	out.SpriteTint(1, "ENDING", "mask_b", 0, 640, black)
	if e.B.Alpha > 0 && len(e.Texts) > 0 {
		txt := ""
		for _, n := range e.Texts {
			txt += a.String("ENDING", n)
		}
		out.TextBox(1, FontEnding, txt, e.B.X, e.B.Y, e.B.W, AlignLeft, color.NRGBA{255, 255, 255, alphaByte(e.B.Alpha)})
	}
	if e.C.Alpha > 0 {
		out.SpriteTint(1, "ENDING", "fin", e.C.X, e.C.Y, color.NRGBA{255, 255, 255, alphaByte(e.C.Alpha)})
	}
	return out
}
