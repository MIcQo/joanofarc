package engine

import (
	"testing"

	"joanofarc/internal/resources"
)

// TestItemAttachBoneTable: the live weapon / ammo attach paths resolve
// AttachBoneName through the 10-entry bone table (0x9F7488): a name outside
// it ("box04", NONE) is never attached, and the draw uses the table spelling.
func TestItemAttachBoneTable(t *testing.T) {
	it := resources.ItemDef{AttachBoneName: "Box05", Raw: map[string]string{"model": "x.smo"}}
	if b, m, ok := attachedModel(it); !ok || b != "box05" || m != "x.smo" {
		t.Fatalf("Box05: %q %q %v", b, m, ok)
	}
	it.AttachBoneName = "box04"
	if _, _, ok := attachedModel(it); ok {
		t.Fatal("box04 is not in the table: never attached")
	}
	it.AttachBoneName = "NONE"
	if _, _, ok := shotHandModel(it, false); ok {
		t.Fatal("NONE is not attached")
	}
	it.AttachBoneName = "BIP01 r hand"
	if _, b, ok := shotHandModel(it, false); !ok || b != "bip01 R Hand" {
		t.Fatalf("hand bone %q %v", b, ok)
	}
}

// TestMissionFogFromConfig: the mission scene gets the 0x5634E0 fog state from
// the CONFIG.DAT view distance; the default 0x2001 (8193) clips far at
// min(8193, 4096+200).
func TestMissionFogFromConfig(t *testing.T) {
	e, _ := newTestEngine(t, DefaultConfig())
	f := e.missionFog()
	if f.ViewDist != float32(e.configDat().ViewDistance()) || !f.ClampFar || f.Far != 4296 {
		t.Fatalf("%+v", f)
	}
}

// TestClbIdleGate: a ladder detach stamps the hero (+0x20F) and 0x500BA0
// refuses actions until CLB_IDLE ms of game clock have passed.
func TestClbIdleGate(t *testing.T) {
	ps := jumpSession(t)
	ps.cb.clbIdle = 20
	ps.cb.clock = 1000
	if !ps.heroCanAct() {
		t.Fatal("fresh hero cannot act")
	}
	ps.leaveLadder()
	ps.cb.clock = 1019
	if ps.heroCanAct() {
		t.Fatal("acts 19 ms after the detach")
	}
	ps.cb.clock = 1020
	if !ps.heroCanAct() {
		t.Fatal("still locked at CLB_IDLE")
	}
}
