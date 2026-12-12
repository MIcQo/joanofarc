package engine

// Small rules of REMAINING item 52 (docs/ghidra/i36 3.4, 3.10; i42 2).

// Unit fields of the order cancel bodies.
const (
	unitOffWaitCur   = 0x3F6 // blocked-path wait counter
	unitOffWaitInit  = 0x3FA // its reload value
	unitOffComboStr  = 0x227 // typed combo string (6 bytes)
	unitOffComboLen  = 0x233 // its length
	orderCancelWait  = 13
	orderCancelCombo = 0x16
)

// orderCancelBody is the cancel body of 0x4BB660 for the cancelled current
// order: order 13 (0x4C1390) restores the wait counter +0x3F6 from +0x3FA,
// order 0x16 (0x4C18F0) clears the typed combo (+0x233 = 0, +0x227 = 0);
// both return the unit to idle [C i42 2] (the idle return is the caller's
// queue clear in the port).
func orderCancelBody(raw []byte, id int) {
	switch id {
	case orderCancelWait:
		copy(raw[unitOffWaitCur:unitOffWaitCur+4], raw[unitOffWaitInit:unitOffWaitInit+4])
	case orderCancelCombo:
		raw[unitOffComboLen] = 0
		raw[unitOffComboStr] = 0
	}
}

// linkedMirrorAction is the table of 0x459970 (called from 0x501190): when a
// unit with a link (+0x1F9) enters action id, the linked unit gets the
// returned action (0x68 CA_IDLE, 0x69 CA_RUN, 0x6A CA_WALK) [C values, S
// that the pair is a puller and its cart, i36 3.10].
func linkedMirrorAction(id int) (int, bool) {
	switch id {
	case 1:
		return 0x68, true
	case 10:
		return 0x6A, true
	case 11, 12, 13:
		return 0x69, true
	}
	return 0, false
}

// mirrorLinked applies linkedMirrorAction to the unit linked to owner.
func (cb *combatSim) mirrorLinked(owner *cunit, id int) bool {
	r := cb.record(owner)
	if r == nil {
		return false
	}
	l := cb.units[rdI32(r.Raw[:], unitOffLinkTarget)]
	act, ok := linkedMirrorAction(id)
	if l == nil || !ok {
		return false
	}
	l.action = act
	return true
}

// Attention pop-up states (+4): 3 fading in, 4 shown, 5 holding, 6 closing.
const (
	attnFadeIn  = 3
	attnShown   = 4
	attnHold    = 5
	attnClosing = 6
	attnReflowY = 40 // 0x499E40 step
)

// attnPopup is one attention pop-up record.
type attnPopup struct {
	State int
	Y     int  // +0x15 [S: screen y]
	Fixed bool // +8 != 0: not moved by the reflow
	Stamp int  // +0x3F
}

// attentionStack is the pop-up manager of 0x4AE390 / 0x49AB70 (the drawing
// 0x4D8C10 is not ported) [H: a new pop-up starts fading in; closed pop-ups
// are dropped on the next post].
type attentionStack struct {
	pops []*attnPopup
	// Dismissals counts key presses that changed a pop-up (tests).
	Dismissals int
}

// push posts a new pop-up.
func (s *attentionStack) push(stamp int) {
	keep := s.pops[:0]
	for _, p := range s.pops {
		if p.State != attnClosing {
			keep = append(keep, p)
		}
	}
	s.pops = append(keep, &attnPopup{State: attnFadeIn, Stamp: stamp})
}

// dismiss is 0x49AB70 on the CLOSE ATTENTION MESSAGE action (0x2B): from the
// highest record down, state 3 jumps to 4 and, because the second test has
// no else, on to 6 in the same call; 4 and 5 go to 6. Then the reflow
// 0x499E40 runs once.
func (s *attentionStack) dismiss() {
	changed := false
	for i := len(s.pops) - 1; i >= 0; i-- {
		p := s.pops[i]
		if p.State == attnFadeIn {
			p.State = attnShown // 0x4AF140(fade) then state 4
			changed = true
		}
		if p.State == attnShown || p.State == attnHold {
			p.State = attnClosing
			changed = true
		}
	}
	if changed {
		s.Dismissals++
	}
	s.reflow()
}

// reflow is 0x499E40: with the oldest pop-up (smallest stamp) movable, every
// movable pop-up moves down 40 px [H: the record the +8 test reads].
func (s *attentionStack) reflow() {
	var oldest *attnPopup
	for _, p := range s.pops {
		if oldest == nil || p.Stamp < oldest.Stamp {
			oldest = p
		}
	}
	if oldest == nil || oldest.Fixed {
		return
	}
	for _, p := range s.pops {
		if !p.Fixed {
			p.Y += attnReflowY
		}
	}
}
