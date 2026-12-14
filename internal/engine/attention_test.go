package engine

import (
	"testing"
	"time"

	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// One pop-up through 0x4ACE90 with 2 ms frames on a 768 px screen: it waits
// at H-274, takes the free slot, slides to H-194, plays ATTENTION_CALL once,
// fades in while the M000n icon steps to M0009, types its text at 0.04
// chars/ms, plays the voice once, holds Len*33 ms, fades out at 1/ms and is
// deleted.
func TestAttentionStepSequence(t *testing.T) {
	var s attentionStack
	if !s.push(1000, 768, 7, "", "hello") {
		t.Fatal("not posted")
	}
	p := s.pops[0]
	if p.State != attnNew || p.X != 38 || p.Y != 414 || p.Target != 494 || p.Alpha != 255 || p.Portrait != "M0000" || p.Len != 5 {
		t.Fatalf("ctor %+v", *p)
	}
	var cues []string
	var voices []int
	k := attnHooks{
		voice: func(id int) int {
			if id == 7 {
				return 0x4005
			}
			return 0
		},
		play:    func(v int) { voices = append(voices, v) },
		playing: func(int) bool { return false },
		cue:     func(c string) { cues = append(cues, c) },
	}
	now := uint32(1000)
	seen := map[int]uint32{}
	for i := 0; i < 5000 && len(s.pops) > 0; i++ {
		now += 2
		s.update(now, 2, 768, k)
		if len(s.pops) > 0 {
			if _, ok := seen[s.pops[0].State]; !ok {
				seen[s.pops[0].State] = now
			}
			if s.pops[0].State == attnSlide && s.pops[0].Y > 574 {
				t.Fatalf("slid past the slot: %v", s.pops[0].Y)
			}
		}
		if p.State == attnShown && seen[attnShown] == now && p.Portrait != attnIconLast {
			t.Fatalf("icon frame %q at state 4", p.Portrait)
		}
	}
	if len(s.pops) != 0 {
		t.Fatalf("pop-up not deleted, state %d", p.State)
	}
	if len(cues) != 1 || cues[0] != "ATTENTION_CALL" || len(voices) != 1 || voices[0] != 0x4005 {
		t.Fatalf("cues %v voices %v", cues, voices)
	}
	if p.Y != 574 || p.Typed != 5 || s.busy {
		t.Fatalf("y %v typed %v busy %v", p.Y, p.Typed, s.busy)
	}
	// 160 px at 3 px/ms is about 54 ms; the text is out 125 ms after state 4
	// and held 5*33 ms more; the fade-out takes 255 ms.
	if d := seen[attnArrive] - seen[attnSlide]; d < 50 || d > 60 {
		t.Fatalf("slide %d ms", d)
	}
	if d := seen[attnHold] - seen[attnShown]; d < 125+165 || d > 125+165+6 {
		t.Fatalf("shown %d ms", d)
	}
	if d := seen[attnClosing] - seen[attnHold]; d < 255 || d > 260 {
		t.Fatalf("fade out %d ms", d)
	}
}

// Only the oldest pop-up takes the slot (0x4AE710); the next waits at
// H-274 until the first one releases it in state 6 (0x499E40).
func TestAttentionQueue(t *testing.T) {
	var s attentionStack
	s.push(10, 768, 0, "", "one")
	s.push(10, 768, 0, "", "two")
	if s.pops[0].Stamp != 10 || s.pops[1].Stamp != 11 || s.last != 11 {
		t.Fatalf("stamps %d %d", s.pops[0].Stamp, s.pops[1].Stamp)
	}
	if s.push(10, 768, 0, "x", "ONE") {
		t.Fatal("a text equal to a live pop-up's must be dropped")
	}
	now := uint32(20)
	for i := 0; i < 100; i++ {
		now += 2
		s.update(now, 2, 768, attnHooks{})
	}
	a, b := s.pops[0], s.pops[1]
	if a.State != attnFadeIn || b.State != attnSlide || b.Y != 494 || !s.busy {
		t.Fatalf("a %d %v, b %d %v", a.State, a.Y, b.State, b.Y)
	}
	a.State = attnHold
	a.Alpha = 0
	s.update(now+2, 2, 768, attnHooks{}) // a -> 6, slot released
	s.update(now+4, 2, 768, attnHooks{}) // b steps first (a still older), then a is deleted
	s.update(now+6, 2, 768, attnHooks{}) // b claims
	if len(s.pops) != 1 || s.pops[0] != b || b.Target != 574 || !s.busy {
		t.Fatalf("queue %d pops, b target %d", len(s.pops), b.Target)
	}
}

// 0x49AB70 changes only the newest pop-up in state 3, 4 or 5 and stops:
// state 3 shows its whole text in state 4; 4 / 5 close and free the slot.
func TestAttentionDismissFirstHit(t *testing.T) {
	var s attentionStack
	s.push(0, 768, 0, "", "older")
	s.push(0, 768, 0, "", "newer")
	s.pops[0].State, s.pops[1].State = attnShown, attnFadeIn
	s.busy = true
	s.dismiss()
	if s.pops[1].State != attnShown || s.pops[1].Typed != float32(len("newer")) || s.pops[0].State != attnShown || !s.busy {
		t.Fatalf("first press %+v %+v", *s.pops[0], *s.pops[1])
	}
	s.dismiss()
	if s.pops[1].State != attnClosing || s.pops[0].State != attnShown || s.busy || s.Dismissals != 2 {
		t.Fatalf("second press %d %d", s.pops[0].State, s.pops[1].State)
	}
	s.pops[0].State = attnSlide
	s.pops[1].State = attnNew
	s.dismiss()
	if s.Dismissals != 2 {
		t.Fatal("states 0..2 are not dismissed")
	}
}

func TestAttentionIconFrames(t *testing.T) {
	for in, want := range map[string]string{"M0000": "M0001", "M0008": "M0009"} {
		if got := nextIconFrame(in); got != want {
			t.Fatalf("%s -> %s", in, got)
		}
	}
	if logPortrait("m0000") != "M0009" || logPortrait("FLINF") != "FLINF" {
		t.Fatal("log portrait")
	}
}

// Live path: an engine attention message posts a pop-up that the world
// step advances to state 4, the CLOSE ATTENTION MESSAGE action closes it,
// and the HUD draws it (not hidden, the renderer list holds its frame).
func TestAttentionLive(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	h.attentionMessage(3, "")
	if len(ps.attn.pops) == 0 || ps.attn.pops[len(ps.attn.pops)-1].State != attnNew {
		t.Fatal("no pop-up")
	}
	p := ps.attn.pops[len(ps.attn.pops)-1]
	for i := 0; i < 120 && p.State != attnShown; i++ {
		frames(eng, win, 1, 33*time.Millisecond)
	}
	if p.State != attnShown {
		t.Fatalf("pop-up state %d after 4 s", p.State)
	}
	ws := eng.preview.mission.script.State()
	if ps.cutActive() != h.attentionHidden(ps, eng.preview.mission.script) {
		t.Fatal("the mission's opening cut scene must hide the pop-ups (0x4301C0 / 0x42CED0)")
	}
	ws.Cut.Busy, ws.Cut.Active = false, false
	if h.attentionHidden(ps, eng.preview.mission.script) {
		t.Fatalf("pop-up hidden in plain play: cut %v over %v vict %v title %d clock %d", ps.cutActive(), ps.over, h.sc.victoryOn, ws.TitleUntil, eng.preview.mission.script.Clock())
	}
	dl := ui.BuildAttention(h.assets, ui.Default, ps.attn.views())
	panel := false
	for _, c := range dl.Cmds {
		if c.Kind == ui.CmdSprite && c.Sprite == "PANEL" && c.X == 12 && c.Y == 548 && c.Layer == 9 {
			panel = true
		}
	}
	if !panel {
		t.Fatal("no PANEL drawn")
	}
	var key platform.Key
	found := false
	for _, b := range ps.bindings.Get(ps.scheme, input.ActCloseMessage) {
		if b.Device == input.DeviceKeyboard {
			key, found = input.KeyOf(input.Scancode(b.Code))
			if found {
				break
			}
		}
	}
	if !found {
		t.Skip("CLOSE ATTENTION MESSAGE has no keyboard key")
	}
	win.EnqueueInput(platform.InputSnapshot{Focused: true, KeysDown: map[platform.Key]bool{key: true}, KeysPressed: map[platform.Key]bool{key: true}})
	eng.StepFrame(33 * time.Millisecond)
	if p.State != attnClosing && !containsPop(ps.attn.pops, p) {
		return // closed and already deleted
	}
	if p.State != attnClosing {
		t.Fatalf("not closed: state %d", p.State)
	}
}

func containsPop(ps []*attnPopup, p *attnPopup) bool {
	for _, q := range ps {
		if q == p {
			return true
		}
	}
	return false
}
