package ui

// Open / close slides of the barrack and workshop screens (0x6BFE00 /
// 0x6ECE80) and the row hover slide (0x6BF630 / 0x6EC480) [C: i52 rows
// armory/barrack/workshop, decompile of those functions].
//
// Both screens own a fixed number of row slots (6 barrack, 4 workshop; the
// loops run over every slot, not only the rows shown), the detail pane and a
// few fading widgets. Opening (state 0) slides the slots from y -100 to
// 104 + 100*i, the bottom slot first (delay 30 ms per slot above it), fades
// them and the other widgets in at 6.0/s and slides the pane from x 1024 to
// 635; everything moves at 3500 px/s with -1500 px/s² (0x61E020). The screen
// takes input (state 1) once slot 0 is at y 104 with alpha 1. Closing (state
// 2) slides the slots back to y -100, the top slot first, fades everything out
// and slides the pane to 1024; when the last slot is at y -100 with alpha 0
// the screen closes (state 3) and the world resumes.
//
// Hover: in state 1 the hovered row's portrait frame (ia_ov) and its two
// arrows slide 76 px right (x 472 -> 548, 492 -> 568) at 300 px/s with
// -200 px/s² and fade in at 10.0/s; the other rows' slide back and fade out.
// The ctors create these widgets with alpha 0 (0x61F1B0(0, 1.0, .., instant)),
// so a row that was never hovered shows neither frame nor arrows [C: 0x6BC530
// l.125-162, 0x6E8F40]. The hover widgets keep their y (they are not the slot
// widgets).

// Slide constants.
const (
	BarrackSlots  = 6
	WorkshopSlots = 4

	facSlideSpeed = 3500.0  // 0x455AC000
	facSlideAccel = -1500.0 // 0xC4BB8000
	facFadeRate   = 6.0     // 0x40C00000
	facRowDelayMs = 30      // 0x1E per slot
	facRowOffY    = -100
	facPaneOffX   = 1024
	facHoverSpeed = 300.0  // 0x43960000
	facHoverAccel = -200.0 // 0xC3480000
	facHoverFade  = 10.0   // 0x41200000
)

// FacState is the screen state +0x33 (barrack) / +0x37 (workshop).
type FacState int

const (
	FacOpening FacState = iota // 0: sliding in, no input
	FacOpen                    // 1: interactive
	FacClosing                 // 2: sliding out, no input
	FacClosed                  // 3: closed (the world resumes)
)

// FacSlide is the animation state of an open barrack or workshop screen.
type FacSlide struct {
	State FacState
	// Rows are the slot widgets (Y and Alpha; X stays 36).
	Rows []Tween
	// Pane is the detail pane (X and Alpha); its alpha also fades the
	// screen's other widgets (title, buttons) [S: which five / six widgets
	// 0x6BFE00 / 0x6ECE80 fade besides the slots was not mapped].
	Pane Tween
	// Port, Add and Del are the hover widgets of each slot: the ia_ov frame
	// and the aw_r / aw_l arrows (X and Alpha).
	Port, Add, Del []Tween
	hover          int
	closeIssued    bool
}

// NewFacSlide is the open (0x6C0310(1) / 0x6ED3E0(1)) of a screen with the
// given slot count: every widget starts off-screen and transparent, and the
// slide-in starts at once.
func NewFacSlide(slots int) *FacSlide {
	s := &FacSlide{hover: -1, Rows: make([]Tween, slots), Port: make([]Tween, slots), Add: make([]Tween, slots), Del: make([]Tween, slots)}
	s.Pane = Tween{X: facPaneOffX, Y: facPaneY}
	for i := 0; i < slots; i++ {
		s.Rows[i] = Tween{X: facRowX, Y: facRowOffY}
		y := facRowY0 + facRowPitch*i
		s.Port[i] = Tween{X: facPortraitX, Y: y}
		s.Add[i] = Tween{X: facArrowX, Y: y + facAddDY}
		s.Del[i] = Tween{X: facArrowX, Y: y + facDelDY}
	}
	for i := slots - 1; i >= 0; i-- {
		s.Rows[i].Move(facRowX, facRowY0+facRowPitch*i, facSlideSpeed, facSlideAccel, false, facRowDelayMs*(slots-1-i))
		s.Rows[i].Fade(1, facFadeRate, false, 0)
	}
	s.Pane.Fade(1, facFadeRate, false, 0)
	s.Pane.Move(facPaneX, facPaneY, facSlideSpeed, facSlideAccel, false, 0)
	return s
}

// Advance steps every widget by dtMS of real time, then runs the state test
// of 0x6BFE00 / 0x6ECE80.
func (s *FacSlide) Advance(dtMS int64) {
	if s == nil {
		return
	}
	for i := range s.Rows {
		s.Rows[i].Advance(dtMS)
		s.Port[i].Advance(dtMS)
		s.Add[i].Advance(dtMS)
		s.Del[i].Advance(dtMS)
	}
	s.Pane.Advance(dtMS)
	if s.State == FacClosing {
		s.issueClose()
	}
	n := len(s.Rows)
	switch {
	case n == 0:
		if s.State == FacClosing {
			s.State = FacClosed
		} else if s.State == FacOpening {
			s.State = FacOpen
		}
	case s.State == FacOpening && s.Rows[0].Alpha == 1 && s.Rows[0].Y == facRowY0:
		s.State = FacOpen
	case s.State == FacClosing && s.Rows[n-1].Alpha == 0 && s.Rows[n-1].Y == facRowOffY:
		s.State = FacClosed
	}
}

// Interactive reports state 1 (the only state that takes input).
func (s *FacSlide) Interactive() bool { return s == nil || s.State == FacOpen }

// Done reports the end of the slide-out.
func (s *FacSlide) Done() bool { return s != nil && s.State == FacClosed }

// Close is 0x6C0310(0) / 0x6ED3E0(0): state 2. The slide-out moves are
// issued once the pane is opaque (0x6BFE00 tests its alpha == 1), which it is
// in state 1, the only state whose input calls Close.
func (s *FacSlide) Close() {
	if s == nil || s.State == FacClosing || s.State == FacClosed {
		return
	}
	s.State = FacClosing
	s.SetHover(-1)
	s.issueClose()
}

func (s *FacSlide) issueClose() {
	if s.closeIssued || s.Pane.Alpha != 1 {
		return
	}
	s.closeIssued = true
	for i := range s.Rows {
		s.Rows[i].Move(facRowX, facRowOffY, facSlideSpeed, facSlideAccel, false, facRowDelayMs*i)
		s.Rows[i].Fade(0, facFadeRate, false, 0)
	}
	s.Pane.Fade(0, facFadeRate, false, 0)
	s.Pane.Move(facPaneOffX, facPaneY, facSlideSpeed, facSlideAccel, false, 0)
}

// SetHover is the hover loop of 0x6BF630 / 0x6EC480: row is the hovered row
// (-1 none; outside state 1 no row is hovered). The original re-issues the
// moves every frame, which restarts the speed at 300 px/s each frame; the port
// issues them when the hovered row changes, so the motion is the same at any
// frame length [PORT].
func (s *FacSlide) SetHover(row int) {
	if s == nil {
		return
	}
	if s.State != FacOpen {
		row = -1
	}
	if row == s.hover {
		return
	}
	s.hover = row
	for i := range s.Rows {
		px, ax, a := facPortraitX, facArrowX, float32(0)
		if i == row {
			px, ax, a = facPortraitHover, facArrowHover, 1
		}
		for _, w := range []struct {
			t *Tween
			x int
		}{{&s.Port[i], px}, {&s.Add[i], ax}, {&s.Del[i], ax}} {
			w.t.Move(w.x, w.t.Y, facHoverSpeed, facHoverAccel, false, 0)
			w.t.Fade(a, facHoverFade, false, 0)
		}
	}
}

// slot returns the slot tween of row i, nil when there is none.
func (s *FacSlide) slot(i int) *Tween {
	if s == nil || i < 0 || i >= len(s.Rows) {
		return nil
	}
	return &s.Rows[i]
}

// hoverWidgets returns the x and alpha of row i's ia_ov frame and arrows. A
// nil slide is the settled state: the hovered row's widgets out and opaque,
// the others hidden.
func (s *FacSlide) hoverWidgets(i, hoverRow int) (px, ax int, pa, aa float32) {
	if s == nil || i >= len(s.Rows) {
		if i == hoverRow {
			return facPortraitHover, facArrowHover, 1, 1
		}
		return facPortraitX, facArrowX, 0, 0
	}
	return s.Port[i].X, s.Add[i].X, s.Port[i].Alpha, s.Add[i].Alpha
}

// paneShift is the pane offset from its resting x and its alpha.
func (s *FacSlide) paneShift() (dx int, a float32) {
	if s == nil {
		return 0, 1
	}
	return s.Pane.X - facPaneX, s.Pane.Alpha
}

// rowShift is row i's offset from its resting y and its alpha.
func (s *FacSlide) rowShift(i int) (dy int, a float32) {
	t := s.slot(i)
	if t == nil {
		return 0, 1
	}
	return t.Y - (facRowY0 + facRowPitch*i), t.Alpha
}

// adjust moves the commands cmds[from:to] by (dx, dy) and scales their alpha
// by a (the widget alpha of 0x61F1B0 applied to everything the widget draws).
func (l *DrawList) adjust(from, to, dx, dy int, a float32) {
	if dx == 0 && dy == 0 && a >= 1 {
		return
	}
	for i := from; i < to && i < len(l.Cmds); i++ {
		c := &l.Cmds[i]
		c.X += dx
		c.Y += dy
		if c.Clip.W > 0 {
			c.Clip.X += dx
			c.Clip.Y += dy
		}
		if a < 1 {
			c.Color.A = uint8(float32(c.Color.A) * max(a, 0))
		}
	}
}

// ---- armory -------------------------------------------------------------------

// Armory slide (open 0x6BA4B0, reset 0x6BB160, input 0x6BB420, update
// 0x6BB750) [C]: the open first snaps the eight widgets instantly to their
// off positions and transparent (0x6BB160), then slides them in at
// 3500 px/s with -1500 px/s² and fades them in at 6.0/s: frame, frame_bg
// (-472 -> 28, y 248), the description box (-448 -> 52, y 292), the effect
// box (-448 -> 52, y 464), the fancybar and its label (-344 -> 156, y 236),
// LONGBAR (1024 -> 0, y 712) and the BACK TO MISSION button ((W-250)/2 + 1024
// -> (W-250)/2, y 712). Every left widget travels 500 px and both bottom
// widgets 1024 px, so two offsets describe them. State 1 (sliding in) turns 2
// when nothing moves and the alpha is 255; Esc / BACK in state 2 slide
// everything back out and fade it (state 3); when that ends the armory closes
// (0x6BA810). The texts the draw adds (title, heading, item name) take the
// same alpha [S: 0x6BB750 sets the text alpha from a widget alpha].

// Armory states (+1).
const (
	ArmoryOpening = 1
	ArmoryOpen    = 2
	ArmoryClosing = 3
	ArmoryClosed  = 0
)

const (
	armoryLeftOff   = -500 // 28 -> -472, 52 -> -448, 156 -> -344
	armoryBottomOff = 1024
)

// ArmorySlide is the armory's widget animation.
type ArmorySlide struct {
	State int
	// Left is the frame widget (x offset from its rest = Left.X); Bottom the
	// LONGBAR (offset Bottom.X). Left.Alpha is the shared widget alpha.
	Left, Bottom Tween
}

// NewArmorySlide is 0x6BB160 + 0x6BA4B0: snap off, then slide in.
func NewArmorySlide() *ArmorySlide {
	s := &ArmorySlide{State: ArmoryOpening, Left: Tween{X: armoryLeftOff}, Bottom: Tween{X: armoryBottomOff}}
	s.Left.Move(0, 0, facSlideSpeed, facSlideAccel, false, 0)
	s.Bottom.Move(0, 0, facSlideSpeed, facSlideAccel, false, 0)
	s.Left.Fade(1, facFadeRate, false, 0)
	return s
}

// Advance steps the widgets and runs the 0x6BB750 state test.
func (s *ArmorySlide) Advance(dtMS int64) {
	if s == nil {
		return
	}
	s.Left.Advance(dtMS)
	s.Bottom.Advance(dtMS)
	idle := s.Left.mv == nil && s.Bottom.mv == nil
	switch {
	case s.State == ArmoryOpening && idle && s.Left.Alpha == 1:
		s.State = ArmoryOpen
	case s.State == ArmoryClosing && idle && s.Left.Alpha == 0:
		s.State = ArmoryClosed
	}
}

// Interactive reports state 2 (Esc / BACK are polled only then).
func (s *ArmorySlide) Interactive() bool { return s == nil || s.State == ArmoryOpen }

// Done reports the end of the slide-out (0x6BA810 ran).
func (s *ArmorySlide) Done() bool { return s != nil && s.State == ArmoryClosed }

// Close is the Esc / BACK branch of 0x6BB420 (state 2 only).
func (s *ArmorySlide) Close() {
	if s == nil || s.State != ArmoryOpen {
		return
	}
	s.State = ArmoryClosing
	s.Left.Move(armoryLeftOff, 0, facSlideSpeed, facSlideAccel, false, 0)
	s.Bottom.Move(armoryBottomOff, 0, facSlideSpeed, facSlideAccel, false, 0)
	s.Left.Fade(0, facFadeRate, false, 0)
}

func (s *ArmorySlide) offsets() (left, bottom int, a float32) {
	if s == nil {
		return 0, 0, 1
	}
	return s.Left.X, s.Bottom.X, s.Left.Alpha
}
