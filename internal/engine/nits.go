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

// Fade-in rates (per game ms) and thresholds of state 3 in 0x4ACE90.
const (
	attnFadeMax    = 255.0 // 0x9CFB68
	attnFadeRateA  = 0.5   // +0x4F, 0x9CF77C
	attnFadeRateB  = 0.7   // +0x53 once +0x4F >= 200, 0x9CFC7C
	attnFadeRateCD = 1.3   // +0x47 once +0x53 >= 230, +0x4B once +0x47 >= 255, 0x9D51E8
	attnFadeGateB  = 200.0 // 0x9CFCA0
	attnFadeGateC  = 230.0 // 0x9D51EC
)

// attnPopup is one attention pop-up record (0x5B bytes, zeroed by 0x4AA2E0;
// the fade fields start at 0 in 0x4AA3C0).
type attnPopup struct {
	State int
	Y     int  // +0x15 [S: screen y]
	Fixed bool // +8 != 0: not moved by the reflow
	Stamp int  // +0x3F
	// ID is the script message id the voice is looked up by
	// (set_attention_call_message_voice); 0 for the engine's own pop-ups.
	ID int
	// Played is the +0x1D latch: the voice (+0x19) has been started.
	Played bool
	// fade holds the state 3 fade-in floats +0x4F, +0x53, +0x47, +0x4B.
	fade [4]float32
}

// attentionStack is the pop-up manager of 0x4AE390 / 0x49AB70 (the drawing
// 0x4D8C10 is not ported) [H: a new pop-up starts fading in; closed pop-ups
// are dropped on the next post].
type attentionStack struct {
	pops []*attnPopup
	// Dismissals counts key presses that changed a pop-up (tests).
	Dismissals int
}

// push posts a new pop-up for message id (0: an engine pop-up).
func (s *attentionStack) push(stamp, id int) {
	keep := s.pops[:0]
	for _, p := range s.pops {
		if p.State != attnClosing {
			keep = append(keep, p)
		}
	}
	s.pops = append(keep, &attnPopup{State: attnFadeIn, Stamp: stamp, ID: id})
}

// update is the per-record step 0x4ACE90 run by 0x46E8D0 every world frame
// for states 3 and 4 (dtMs = game-clock step DAT_00A500BE):
//   - state 3 fades in: +0x4F rises at 0.5/ms; from 200 on, +0x53 at
//     0.7/ms; from 230 on, +0x47 at 1.3/ms; from 255 on, +0x4B at 1.3/ms
//     (each clamped to 255, each test in the same call); when +0x4B has
//     reached 255 the next call enters state 4;
//   - state 4 plays a non-zero voice (+0x19) once through 0x4CF0F0 and
//     sets the +0x1D latch, whether or not the sound started.
//
// voice returns the voice of a message id (0 = none); play starts it.
func (s *attentionStack) update(dtMs int, voice func(id int) int, play func(v int)) {
	dt := float32(dtMs)
	for _, p := range s.pops {
		switch p.State {
		case attnFadeIn:
			if p.fade[3] >= attnFadeMax {
				p.State = attnShown
				continue
			}
			f := &p.fade
			f[0] = min(f[0]+dt*attnFadeRateA, attnFadeMax)
			if f[0] >= attnFadeGateB {
				f[1] = min(f[1]+dt*attnFadeRateB, attnFadeMax)
			}
			if f[1] >= attnFadeGateC {
				f[2] = min(f[2]+dt*attnFadeRateCD, attnFadeMax)
			}
			if f[2] >= attnFadeMax {
				f[3] = min(f[3]+dt*attnFadeRateCD, attnFadeMax)
			}
		case attnShown:
			if v := voice(p.ID); v != 0 && !p.Played {
				play(v)
				p.Played = true
			}
		}
	}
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

// attentionVoice is the voice +0x19 of an attention message: the value
// stored by set_attention_call_message_voice (0x65CF80) for its id, 0 none.
func (ps *playSession) attentionVoice(id int) int {
	if ps.mp == nil || ps.mp.script == nil || id == 0 {
		return 0
	}
	return ps.mp.script.State().Misc.AttentionVoice[id]
}

// playAttentionVoice starts a pop-up voice through 0x4CF0F0.
func (ps *playSession) playAttentionVoice(v int) {
	if ps.audio != nil {
		ps.audio.playSoundID(v)
	}
}
