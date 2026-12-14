package engine

import (
	"encoding/binary"
	"testing"

	"joanofarc/internal/entities"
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
