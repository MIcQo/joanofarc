package engine

import (
	"strconv"
	"strings"

	"joanofarc/internal/ui"
)

// Attention pop-ups: record constructors 0x4AA3C0 / 0x4AB330 (posted by
// 0x4AD710 / 0x4AD9A0), per-frame step 0x4ACE90 (walk 0x46E8D0), dismiss
// 0x49AB70, slot release 0x499E40 and the renderer 0x4D8C10 (walk 0x4AE390,
// ui.BuildAttention). Manager object 0xA55A88.

// Attention pop-up states (+4).
const (
	attnNew     = 0 // posted; the next step stamps +0x43 and enters 1
	attnSlide   = 1 // the portrait slides down to its slot
	attnArrive  = 2 // plays ATTENTION_CALL, then 3
	attnFadeIn  = 3
	attnShown   = 4 // typewriter, voice
	attnHold    = 5 // fades out (+0x57)
	attnClosing = 6 // deleted by the next step walk
)

// Constants of 0x4AA3C0 / 0x4AD710 / 0x4ACE90 (dq, values from consts).
const (
	attnStartX      = 38.0  // +9 = 0x42180000
	attnStartY      = 414.0 // +0xD = 0x43CF0000
	attnWaitAbove   = 0x112 // +0x15 = H - 274 at post
	attnSlotAbove   = 0xC2  // the shown slot: y = H - 194
	attnSlideRate   = 0.3   // px per ms, 0x9CFC4C
	attnSlideFixed  = 10.0  // x10 when +8 is set, 0x9CFC20
	attnTypeRate    = 0.04  // characters per ms, 0x9D51D4
	attnHoldPerChar = 0x21  // ms of hold per character after the text is out
	attnFadeOutRate = 1.0   // +0x57 per ms in state 5, 0x9CF784
	attnIconStepMs  = 0x1E  // M000n frame step (strictly more than 30 ms)
	attnIconLast    = "M0009"
	attnSound       = "ATTENTION_CALL"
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

// attnPopup is one attention pop-up record (0x5B bytes, zeroed by 0x4AA2E0).
// Both constructors set +8, so the +8 == 0 branches of 0x4ACE90 (slow slide),
// 0x499E40 (40 px shift) and 0x4D8C10 never run; the slide always uses the
// x10 rate.
type attnPopup struct {
	State    int
	X, Y     float32 // +9, +0xD
	Target   int     // +0x15 (short): the y the slide stops at
	Len      int     // +0x17 strlen of the text
	Played   bool    // +0x1D: the voice +0x19 has been started
	Text     string  // +0x21
	Portrait string  // +0x2E
	Typed    float32 // +0x3B typewriter progress (characters)
	Stamp    uint32  // +0x3F unique post stamp (manager +0x32 keeps the last)
	Tick     uint32  // +0x43 step stamp
	// fade holds the state 3 fade-in floats +0x4F, +0x53, +0x47, +0x4B.
	fade  [4]float32
	Alpha float32 // +0x57
	// ID is the script message id the voice +0x19 is looked up by
	// (set_attention_call_message_voice); 0 for the engine's own pop-ups.
	ID int
}

// attentionStack is the pop-up manager 0xA55A88: the record list in post
// order, the slot latch +0x44 (1 at init 0x46C360) and the last stamp +0x32.
type attentionStack struct {
	pops []*attnPopup
	// busy is the inverse of +0x44: a pop-up holds the shown slot.
	busy bool
	last uint32
	// Dismissals counts key presses that changed a pop-up (tests).
	Dismissals int
}

// push is 0x4AD710 / 0x4AD9A0 after the constructor: a pop-up whose text
// equals a live one (0x7C07B0, ASCII case folded) is dropped (false, nothing
// logged); else it waits at y H-274 (+0x15; the count of +8 == 0 pop-ups that
// would lower it is always 0) and the caller logs it. now is the game clock
// DAT_00A500BA, h the screen height DAT_00A48860.
func (s *attentionStack) push(now uint32, h, id int, portrait, text string) bool {
	for _, p := range s.pops {
		if asciiFoldEqual(p.Text, text) {
			return false
		}
	}
	if portrait == "" {
		portrait = "M0000" // no speaker (0x4AA3C0 / 0x4AB330)
	}
	p := &attnPopup{State: attnNew, X: attnStartX, Y: attnStartY, Alpha: attnFadeMax,
		Portrait: portrait, Text: text, Len: len([]rune(text)), Tick: now, ID: id,
		Target: h - attnWaitAbove}
	switch { // stamp rule of the constructors (manager +0x32 = DAT_00A55ABA)
	case s.last == now:
		p.Stamp = now + 1
	case now < s.last:
		p.Stamp = s.last + 1
	default:
		p.Stamp = now
	}
	s.last = p.Stamp
	s.pops = append(s.pops, p)
	return true
}

// asciiFoldEqual is 0x7C07B0 == 0: equal with A..Z folded to a..z.
func asciiFoldEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// logPortrait is the portrait 0x4AD710 logs (0x4B2D30): M0000 is logged as
// M0009, the last frame of the animated icon.
func logPortrait(portrait string) string {
	if asciiFoldEqual(portrait, "M0000") {
		return attnIconLast
	}
	return portrait
}

// attnHooks are the sound calls of the step.
type attnHooks struct {
	voice   func(id int) int  // the +0x19 voice of a message id (0 none)
	play    func(v int)       // 0x4CF0F0
	playing func(v int) bool  // 0x4CFEE0
	cue     func(code string) // 0x4CEEF0
}

// update is the step walk 0x46E8D0 (from the highest record down): a record
// in state 6 is deleted (0x463120), any other is stepped by 0x4ACE90.
func (s *attentionStack) update(now uint32, dtMs, h int, k attnHooks) {
	for i := len(s.pops) - 1; i >= 0; i-- {
		if p := s.pops[i]; p.State == attnClosing {
			s.pops = append(s.pops[:i], s.pops[i+1:]...)
		} else {
			s.step(p, now, dtMs, h, k)
		}
	}
}

// step is 0x4ACE90 for one record (dt = DAT_00A500BE, now = DAT_00A500BA).
// Not ported: the 0x4ACE90 head that pauses (0x470C90) or resumes (0x4CED90)
// the record's voice at game speed 0; the mixer has no per-slot pause and
// tick returns before step while paused (GAPS.md 3.1 ui).
func (s *attentionStack) step(p *attnPopup, now uint32, dtMs, h int, k attnHooks) {
	dt := float32(dtMs)
	switch p.State {
	case attnNew:
		p.State, p.Tick = attnSlide, now
	case attnSlide:
		slot := float32(h - attnSlotAbove)
		if p.Y >= slot {
			p.State, p.Tick = attnArrive, now
			return
		}
		if float32(p.Target) <= p.Y {
			if !s.claim(p) { // 0x4AF2B0 latch, then 0x4AE710
				p.Tick = now
				return
			}
			p.Target = h - attnSlotAbove
		}
		p.Y += dt * attnSlideRate * attnSlideFixed
		p.Y = min(p.Y, float32(p.Target), slot)
		p.Tick = now
	case attnArrive:
		p.State = attnFadeIn
		if k.cue != nil {
			k.cue(attnSound)
		}
	case attnFadeIn:
		if p.fade[3] >= attnFadeMax {
			p.State = attnShown
			return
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
		if !asciiFoldEqual(p.Portrait, attnIconLast) && strings.HasPrefix(p.Portrait, "M000") &&
			p.Tick+attnIconStepMs < now {
			p.Portrait = nextIconFrame(p.Portrait)
			p.Tick = now
		}
	case attnShown:
		v := 0
		if k.voice != nil {
			v = k.voice(p.ID)
		}
		if v != 0 && !p.Played {
			if k.play != nil {
				k.play(v)
			}
			p.Played = true
		}
		if float32(p.Len) <= p.Typed {
			if p.Tick+uint32(p.Len*attnHoldPerChar) < now && (k.playing == nil || !k.playing(v)) {
				p.State = attnHold
			}
			return
		}
		p.Tick = now
		p.Typed += dt * attnTypeRate
		if float32(p.Len) <= p.Typed {
			p.Typed = float32(p.Len)
		}
	case attnHold:
		if p.Alpha <= 0 {
			p.State = attnClosing
			s.release()
		}
		p.Alpha -= dt * attnFadeOutRate
		if p.Alpha < 0 {
			p.Alpha = 0
		}
	}
}

// nextIconFrame is the M000n animation of state 3: the number after the
// last 'M' (0x590270) plus one, appended to "M000" (0x5A15D0), 8 chars kept.
func nextIconFrame(name string) string {
	i := strings.LastIndexByte(name, 'M')
	n, _ := strconv.Atoi(name[i+1:])
	out := "M000" + strconv.Itoa(n+1)
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

// claim is 0x4AE710: with the slot free, p takes it when no other live
// record has an older stamp (or the same stamp lower on screen).
func (s *attentionStack) claim(p *attnPopup) bool {
	if s.busy {
		return false
	}
	for _, q := range s.pops {
		if q == p {
			continue
		}
		if q.Stamp < p.Stamp || (q.Stamp == p.Stamp && q.Y > p.Y) {
			return false
		}
	}
	s.busy = true
	return true
}

// release is 0x499E40: the slot latch +0x44 is set again (once). Its 40 px
// shift applies to +8 == 0 records only, which never exist.
func (s *attentionStack) release() { s.busy = false }

// dismiss is 0x49AB70 on the CLOSE ATTENTION MESSAGE press (action 0x2B),
// from the highest record down, stopping at the first hit (dis
// 0x49AC04-0x49AC5C): state 3 gets its whole text (+0x3B = +0x17) and
// state 4; state 4 or 5 goes to 6 and releases the slot.
func (s *attentionStack) dismiss() {
	for i := len(s.pops) - 1; i >= 0; i-- {
		p := s.pops[i]
		switch p.State {
		case attnFadeIn:
			p.Typed = float32(p.Len)
			p.State = attnShown
			s.Dismissals++
			return
		case attnShown, attnHold:
			p.State = attnClosing
			s.release()
			s.Dismissals++
			return
		}
	}
}

// views are the records in the renderer walk order of 0x4AE390.
func (s *attentionStack) views() []ui.AttentionPopup {
	out := make([]ui.AttentionPopup, 0, len(s.pops))
	for i := len(s.pops) - 1; i >= 0; i-- {
		p := s.pops[i]
		out = append(out, ui.AttentionPopup{State: p.State, Portrait: p.Portrait, X: p.X, Y: p.Y,
			Text: p.Text, Typed: p.Typed, Fade: p.fade, Alpha: p.Alpha})
	}
	return out
}

// attentionHidden is the gate at the head of 0x4D8C10: no pop-up is drawn
// during a cut scene (0x4301C0 ctl+0x744, 0x42CED0 cut-scene object +4),
// while a display_title_screen card is up (DAT_00A48A38 byte 0, set by
// 0x761680), with the victory interface open (0x6E7B50, +0xD32) or after the
// game over interface (0x4AF410, +0x9EC).
func (h *hudRuntime) attentionHidden(ps *playSession, sc *missionScript) bool {
	if ps == nil || ps.cutActive() || ps.over || h.sc.victoryOn {
		return true
	}
	if sc != nil {
		if ws := sc.State(); ws.TitleUntil != 0 && ws.TitleUntil >= sc.Clock() {
			return true
		}
	}
	return false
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

// attentionVoicePlaying is 0x4CFEE0: a slot holds sound id v and is not
// stopped; 0 is never playing.
func (ps *playSession) attentionVoicePlaying(v int) bool {
	return v != 0 && ps.audio != nil && ps.audio.soundIDPlaying(v)
}

// attentionCue plays ATTENTION_CALL through 0x4CEEF0.
func (ps *playSession) attentionCue(code string) {
	if ps.audio != nil {
		ps.audio.playCode(code)
	}
}

// attnHooks binds the step's sound calls to the session.
func (ps *playSession) attnHooks() attnHooks {
	return attnHooks{voice: ps.attentionVoice, play: ps.playAttentionVoice,
		playing: ps.attentionVoicePlaying, cue: ps.attentionCue}
}
