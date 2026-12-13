package ui

import (
	"strings"
	"testing"
)

// runSlide advances a slide in dt steps up to totalMs and records every
// widget at each multiple of 66 ms.
func runFac(s *FacSlide, dt, totalMs int64, snap func(ms int64)) {
	for ms := int64(0); ms < totalMs; ms += dt {
		s.Advance(dt)
		if (ms+dt)%66 == 0 {
			snap(ms + dt)
		}
	}
}

// The barrack / workshop slide-in reaches state 1 with every slot at rest,
// the slide-out reaches state 3 with every slot at y -100 [C: 0x6BFE00,
// 0x6ECE80].
func TestFacSlideStates(t *testing.T) {
	for _, n := range []int{BarrackSlots, WorkshopSlots} {
		s := NewFacSlide(n)
		if s.State != FacOpening || s.Interactive() || s.Rows[0].Y != -100 || s.Pane.X != 1024 || s.Rows[0].Alpha != 0 {
			t.Fatalf("%d slots: start %+v", n, s)
		}
		// The bottom slot starts first: after 30 ms slot n-1 has moved, slot 0 not.
		s.Advance(30)
		if s.Rows[n-1].Y == -100 || s.Rows[0].Y != -100 {
			t.Fatalf("%d slots: delays %d %d", n, s.Rows[n-1].Y, s.Rows[0].Y)
		}
		s.Advance(2000)
		if s.State != FacOpen || s.Pane.X != 635 || s.Pane.Alpha != 1 {
			t.Fatalf("%d slots: open %+v", n, s.State)
		}
		for i := range s.Rows {
			if s.Rows[i].Y != 104+100*i || s.Rows[i].Alpha != 1 {
				t.Fatalf("slot %d at %d a %v", i, s.Rows[i].Y, s.Rows[i].Alpha)
			}
		}
		s.SetHover(1)
		s.Advance(1000)
		if s.Port[1].X != 548 || s.Add[1].X != 568 || s.Add[1].Alpha != 1 || s.Port[0].Alpha != 0 || s.Port[0].X != 472 {
			t.Fatalf("hover %d %d %v", s.Port[1].X, s.Add[1].X, s.Add[1].Alpha)
		}
		s.Close()
		if s.State != FacClosing || s.Interactive() {
			t.Fatal("close starts the slide-out")
		}
		// The top slot leaves first.
		s.Advance(30)
		if s.Rows[0].Y == 104 || s.Rows[n-1].Y != 104+100*(n-1) {
			t.Fatalf("close delays %d %d", s.Rows[0].Y, s.Rows[n-1].Y)
		}
		if s.Port[1].Alpha == 1 && s.Port[1].X == 548 {
			t.Fatal("the hover widgets leave with the close")
		}
		s.Advance(2000)
		if !s.Done() || s.Rows[n-1].Y != -100 || s.Pane.X != 1024 {
			t.Fatalf("closed %+v", s.State)
		}
	}
}

// The slide is a closed form of the elapsed time: 2 ms and 33 ms frames agree
// at common timestamps (multiples of 66 ms), and both settle in the same state.
func TestFacSlideFrameLengthIndependent(t *testing.T) {
	type pos struct{ y0, y5, px int }
	record := func(dt int64) map[int64]pos {
		out := map[int64]pos{}
		s := NewFacSlide(BarrackSlots)
		runFac(s, dt, 1980, func(ms int64) { out[ms] = pos{s.Rows[0].Y, s.Rows[5].Y, s.Pane.X} })
		if s.State != FacOpen {
			t.Fatalf("dt %d: not open", dt)
		}
		s.SetHover(2)
		s.Close() // hover is dropped by the close
		runFac(s, dt, 1980, func(ms int64) { out[2000+ms] = pos{s.Rows[0].Y, s.Rows[5].Y, s.Pane.X} })
		if !s.Done() {
			t.Fatalf("dt %d: not closed", dt)
		}
		return out
	}
	a, b := record(2), record(33)
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("snapshots %d vs %d", len(a), len(b))
	}
	for k, v := range a {
		if b[k] != v {
			t.Fatalf("at %d ms: 2 ms %+v, 33 ms %+v", k, v, b[k])
		}
	}
	// Armory: same property.
	arm := func(dt int64) map[int64][2]int {
		out := map[int64][2]int{}
		s := NewArmorySlide()
		for ms := int64(0); ms < 990; ms += dt {
			s.Advance(dt)
			if (ms+dt)%66 == 0 {
				out[ms+dt] = [2]int{s.Left.X, s.Bottom.X}
			}
		}
		if s.State != ArmoryOpen {
			t.Fatalf("armory dt %d state %d", dt, s.State)
		}
		return out
	}
	x, y := arm(2), arm(33)
	for k, v := range x {
		if y[k] != v {
			t.Fatalf("armory at %d ms: %v vs %v", k, v, y[k])
		}
	}
}

// Armory: the widgets snap off, slide in (state 2), Esc slides them out and
// the armory closes; the draw follows the offsets [C: 0x6BA4B0, 0x6BB160,
// 0x6BB420, 0x6BB750].
func TestArmorySlide(t *testing.T) {
	s := NewArmorySlide()
	if s.State != ArmoryOpening || s.Left.X != -500 || s.Bottom.X != 1024 || s.Interactive() {
		t.Fatalf("start %+v", s)
	}
	m := &ArmoryModel{Name: "X", Slide: s}
	l := BuildArmory(&fakeAssets{}, Default, m)
	if !strings.Contains(l.String(), "ARMORY/frame @-472,248") || !strings.Contains(l.String(), "ARMORY/longbar @1024,712") {
		t.Fatalf("off positions:\n%s", l.String())
	}
	s.Close()
	if s.State != ArmoryOpening {
		t.Fatal("Esc is polled only in state 2")
	}
	s.Advance(1000)
	if s.State != ArmoryOpen || s.Left.X != 0 || s.Bottom.X != 0 || s.Left.Alpha != 1 {
		t.Fatalf("open %+v", s)
	}
	if !strings.Contains(BuildArmory(&fakeAssets{}, Default, m).String(), "ARMORY/frame @28,248") {
		t.Fatal("rest position")
	}
	s.Close()
	s.Advance(1000)
	if !s.Done() || s.Left.X != -500 || s.Bottom.X != 1024 {
		t.Fatalf("closed %+v", s)
	}
}

// The barrack / workshop draw: slots and pane follow the slide; the hover
// widgets of a row never hovered stay hidden (created with alpha 0).
func TestFacSlideDraw(t *testing.T) {
	rows := []BarrackRow{{Code: "FRENCH_LIGHT_INFANTRY", Name: "Light"}, {Code: "FRENCH_ARCHER", Name: "Archer"}}
	m := NewBarrack("Here", 5, 100, rows, false, "", [6]int{}, 0)
	m.Slide = NewFacSlide(BarrackSlots)
	l := BuildBarrack(&fakeAssets{}, Default, m).String()
	if !strings.Contains(l, "BARRACK/i_ot @36,-100") || !strings.Contains(l, "BARRACK/frame @1024,91") || strings.Contains(l, "ia_ov") {
		t.Fatalf("opening frame:\n%s", l)
	}
	m.Slide.Advance(2000)
	m.HoverRow = 1
	m.Slide.SetHover(1)
	m.Slide.Advance(1000)
	l = BuildBarrack(&fakeAssets{}, Default, m).String()
	for _, want := range []string{"BARRACK/i_ot @36,104", "BARRACK/i_ov @36,204", "BARRACK/frame @635,91", "BARRACK/ia_ov @548,204", "aw_r_ot @568,224"} {
		if !strings.Contains(l, want) {
			t.Fatalf("settled lacks %q:\n%s", want, l)
		}
	}
	if strings.Contains(l, "ia_ov @472,104") || strings.Contains(l, "aw_r_ot @492,124") {
		t.Fatal("row 0's hover widgets are hidden")
	}
	bs := BarrackButtons(&fakeAssets{}, m)
	if bs[2].Rect.X != 568 || bs[0].Rect.X != 492 {
		t.Fatalf("arrow hit rects %+v", bs[:4])
	}
}

// Combo page [C: i56 rows 40-42]: the scroll widget geometry, the thumb and
// pointer mapping of the 0x62C750 slider, rows drawn only when filled.
func TestComboScrollWidgetAndRows(t *testing.T) {
	m := &ComboModel{}
	for i := 0; i < 25; i++ {
		m.Known = append(m.Known, ComboRow{Name: "x"})
	}
	if m.KnownScrollAt(0) != 0 || m.KnownScrollAt(10000) != 15 {
		t.Fatalf("clamps %d %d", m.KnownScrollAt(0), m.KnownScrollAt(10000))
	}
	// ((214 + (y-136)*25*2)/214)/2: y 245 -> (214+5450)/214 = 26 -> 13.
	if v := m.KnownScrollAt(245); v != 13 {
		t.Fatalf("y 245 -> %d", v)
	}
	if v := m.KnownScrollAt(136); v != 0 {
		t.Fatalf("y 136 -> %d", v)
	}
	m.KnownScroll = 15
	if y := m.knownThumbY(); y != 136+15*214/25 {
		t.Fatalf("thumb %d", y)
	}
	if ComboKnownTrack(nil) != (Rect{748, 136, 20, 214}) {
		t.Fatal("band")
	}
	m.KnownScroll = 0
	m.Learnable = []LearnRow{{Name: "a"}}
	l := BuildCombo(&fakeAssets{}, m).String()
	for _, want := range []string{"COMMELE/sbup_out @748,109", "COMMELE/sbdw_out @748,356", "COMMELE/sbvb_top @758,136",
		"COMMELE/sbvb_dw @758,350", "COMMELE/sb_bull @748,136", "IATTCOMB/att_ot @348,468", "learn_ot @726,471"} {
		if !strings.Contains(l, want) {
			t.Fatalf("combo lacks %q:\n%s", want, l)
		}
	}
	if strings.Contains(l, "att_ot @348,508") || strings.Contains(l, "att_ot @348,548") {
		t.Fatal("empty learn rows draw no backdrop")
	}
	// Known arrows step one row.
	m.ComboClick(750, 360)
	if m.KnownScroll != 1 {
		t.Fatalf("down arrow %d", m.KnownScroll)
	}
	m.ComboClick(750, 112)
	if m.KnownScroll != 0 {
		t.Fatalf("up arrow %d", m.KnownScroll)
	}
	// Hovered and pressed backdrops both show ATT_OV.
	m.MouseX, m.MouseY, m.MouseDown = 400, 470, true
	if !strings.Contains(BuildCombo(&fakeAssets{}, m).String(), "att_ov @348,468") {
		t.Fatal("pressed backdrop")
	}
}

// 0x6C0310(0) during the slide-in: state 2 at once, the slide-out moves wait
// until the pane is opaque, then the screen closes.
func TestFacSlideCloseWhileOpening(t *testing.T) {
	s := NewFacSlide(WorkshopSlots)
	s.Advance(33)
	s.Close()
	if s.State != FacClosing {
		t.Fatal("state 2")
	}
	for ms := 0; ms < 4000; ms += 33 {
		s.Advance(33)
	}
	if !s.Done() || s.Rows[WorkshopSlots-1].Y != -100 {
		t.Fatalf("closed %+v", s.State)
	}
}
