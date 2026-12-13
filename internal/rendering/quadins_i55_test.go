package rendering

import "testing"

// 0x67FAF0 l.258 walks the particles 1..count ascending (i55 Q8).
func TestQuadInsAscendingI55(t *testing.T) {
	m := NewPEmitter(&PEmitterDef{MaxLive: 3})
	for i := range m.slots {
		m.slots[i] = Particle{live: true, Size: float32(i)}
	}
	ins := m.QuadIns(nil)
	if len(ins) != 3 || ins[0].Size != 0 || ins[1].Size != 1 || ins[2].Size != 2 {
		t.Fatalf("order %+v", ins)
	}
}
