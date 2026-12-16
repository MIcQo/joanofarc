package engine

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestMission1GroundItemGlareAndPickupFX verifies 0x42F210, 0x4A0160,
// 0x419950, and 0x49DA30 in a live Mission 1 play session:
//  1. Dropping a gold item spawns its .AM2 "default" glare emitter
//     (gold_heal) and produces live particles.
//  2. Dropping a potion (SMALLRED) spawns its item.res HasEmitter slot 0
//     emitter (BigGreen).
//  3. Picking up the item removes its persistent glare emitter (0x419950)
//     and spawns its HasEmitter slot 2 pickup burst (0x49DA30, e.g. gold_eaten).
func TestMission1GroundItemGlareAndPickupFX(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	sc := ps.mp.script
	frames(eng, win, 1, 33*time.Millisecond)
	fx := ps.fx()
	if fx == nil {
		t.Fatal("nil particleFX")
	}
	o := ps.mp.stage.Origin
	away := [3]float32{o[0] + ps.pos[0] + 400, o[1] + ps.pos[1], ps.pos[2]}

	// 1. Gold coin: .AM2 "default" clip glare (gold_heal) + slot 2 pickup burst.
	gold := firstItem(sc, func(c, _ int, code string) bool {
		return c == itemClassGold && strings.EqualFold(code, "GOLDCOIN")
	})
	if gold == 0 {
		gold = firstItem(sc, func(c, _ int, _ string) bool { return c == itemClassGold })
	}
	if gold == 0 {
		t.Fatal("no gold item in item.res")
	}
	goldRec := sc.spawnFloorItem(gold, 1, 1, away, 0, 0)
	frames(eng, win, 5, 33*time.Millisecond)
	goldTag := "item:" + strconv.Itoa(goldRec)
	if !fx.tagged(goldTag) {
		t.Fatalf("expected glare emitter with tag %q for dropped gold item", goldTag)
	}
	liveGoldParticles := 0
	for _, s := range fx.systems {
		if s.tag == goldTag {
			for _, q := range s.sys.Seqs {
				liveGoldParticles += q.Live()
			}
		}
	}
	if liveGoldParticles == 0 {
		t.Fatalf("expected live glare particles on dropped gold item, got 0")
	}

	// 2. Small red potion: HasEmitter slot 0 = BigGreen (0x42F210 / 0x4A0160).
	pot := firstItem(sc, func(_, _ int, code string) bool {
		return strings.EqualFold(code, "SMALLRED")
	})
	if pot == 0 {
		t.Fatal("SMALLRED not found in item.res")
	}
	potPos := [3]float32{away[0] + 80, away[1], away[2]}
	potRec := sc.spawnFloorItem(pot, 1, 1, potPos, 0, 0)
	frames(eng, win, 5, 33*time.Millisecond)
	potTag := "item:" + strconv.Itoa(potRec)
	if !fx.tagged(potTag) {
		t.Fatalf("expected HasEmitter slot 0 emitter with tag %q for SMALLRED potion", potTag)
	}

	// 3. Spawn a gold coin at Joan's feet -> picked up on next tick:
	//    glare emitter removed, slot 2 pickup burst spawned (0x49DA30).
	feet := [3]float32{o[0] + ps.pos[0], o[1] + ps.pos[1], ps.pos[2]}
	beforeCount := len(fx.systems)
	pickRec := sc.spawnFloorItem(gold, 1, 1, feet, 0, 0)
	frames(eng, win, 1, 33*time.Millisecond)
	pickTag := "item:" + strconv.Itoa(pickRec)
	if _, ok := sc.ents.Items.Get(int32(pickRec)); ok {
		t.Fatalf("expected gold item at hero feet to be picked up")
	}
	if fx.tagged(pickTag) {
		t.Fatalf("glare emitter %q still active after item pickup", pickTag)
	}
	// Check if gold has a slot 2 pickup emitter; if so, a new untagged burst
	// emitter must spawn with dur=5000ms (0x49DA30: 0x1388) and clean up
	// once its duration elapses.
	if slots, ok := fx.itemEmitters[strings.ToUpper(sc.itemDef(gold).Code)]; ok && slots[2].name != "" {
		if len(fx.systems) <= beforeCount {
			t.Fatalf("expected pickup burst emitter %q to spawn on pickup (systems %d -> %d)", slots[2].name, beforeCount, len(fx.systems))
		}
		frames(eng, win, 170, 35*time.Millisecond)
		if len(fx.systems) > beforeCount {
			t.Fatalf("pickup burst emitter %q leaked after 5000ms duration (systems %d, expected <= %d)", slots[2].name, len(fx.systems), beforeCount)
		}
	}
}
