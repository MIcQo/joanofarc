package engine

import (
	"encoding/binary"
	"testing"
	"time"

	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
)

func TestOrderCancelBodies(t *testing.T) {
	raw := make([]byte, 0x400)
	binary.LittleEndian.PutUint32(raw[unitOffWaitInit:], 7)
	orderCancelBody(raw, 13)
	if binary.LittleEndian.Uint32(raw[unitOffWaitCur:]) != 7 {
		t.Fatal("order 13 restores +0x3F6")
	}
	raw[unitOffComboLen], raw[unitOffComboStr] = 3, 'A'
	orderCancelBody(raw, 0x16)
	if raw[unitOffComboLen] != 0 || raw[unitOffComboStr] != 0 {
		t.Fatal("order 0x16 clears the combo")
	}
}

func TestLinkedMirror(t *testing.T) {
	for id, want := range map[int]int{1: 0x68, 10: 0x6A, 11: 0x69, 12: 0x69, 13: 0x69} {
		if got, ok := linkedMirrorAction(id); !ok || got != want {
			t.Fatalf("%d -> %#x", id, got)
		}
	}
	if _, ok := linkedMirrorAction(0x1C); ok {
		t.Fatal("attack is not mirrored")
	}
	cb, a, v := synthetic(t)
	r := cb.record(a)
	binary.LittleEndian.PutUint32(r.Raw[unitOffLinkTarget:], uint32(v.rec))
	if !cb.mirrorLinked(a, 10) || v.action != 0x6A {
		t.Fatalf("linked unit action %#x", v.action)
	}
	_ = entities.Unit{}
}

// A state-3 pop-up goes 3 -> 4 -> 6 in one press; 4 and 5 go to 6; movable
// pop-ups move down 40 px once.
func TestAttentionDismissReflow(t *testing.T) {
	var s attentionStack
	s.push(10, 0)
	s.push(20, 0)
	s.pops[1].State = attnHold
	s.pops[1].Fixed = true
	s.dismiss()
	if s.pops[0].State != attnClosing || s.pops[1].State != attnClosing || s.Dismissals != 1 {
		t.Fatalf("states %d %d", s.pops[0].State, s.pops[1].State)
	}
	if s.pops[0].Y != 40 || s.pops[1].Y != 0 {
		t.Fatalf("reflow %d %d", s.pops[0].Y, s.pops[1].Y)
	}
	s.push(30, 0)
	if len(s.pops) != 1 {
		t.Fatal("closed pop-ups are dropped")
	}
}

// Live path: an attention message posts a pop-up; the CLOSE ATTENTION
// MESSAGE action closes it.
func TestAttentionDismissLive(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	h.attentionMessage(3, "")
	if len(ps.attn.pops) == 0 || ps.attn.pops[len(ps.attn.pops)-1].State != attnFadeIn {
		t.Fatal("no pop-up")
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
	frames(eng, win, 1, 33*time.Millisecond)
	if ps.attn.pops[len(ps.attn.pops)-1].State != attnClosing {
		t.Fatal("not closed")
	}
}
