package engine

import (
	"testing"
	"time"

	"joanofarc/internal/platform"
)

func TestAttentionHooks(t *testing.T) {
	eng, win := uiEngine(t)
	t.Run("bribe", func(t *testing.T) { bribeGoldRefusalPostsMessage2(t, eng) })
	t.Run("pause", func(t *testing.T) { pauseRunsMusicDirectorOnly(t, eng, win) })
	eng.SetPaused(false)
	h := eng.preview.hud
	n := len(h.msgLog.Entries())
	if h.hireGoldRefused(10, 5) || len(h.msgLog.Entries()) != n {
		t.Fatal("enough gold: no refusal")
	}
	if !h.hireGoldRefused(1, 5) || !h.hireGoldRefused(1, 5) {
		t.Fatal("hire must fail while gold < price")
	}
	if len(h.msgLog.Entries()) > n+1 {
		t.Fatal("MESSAGE 2 posts once")
	}
	if h.foodPickupRefused("S7_food_apple", true) || h.foodPickupRefused("sword", false) || !h.foodPickupRefused("S7_food_apple", false) {
		t.Fatal("food gate")
	}
	if h.swordSocketed("Other", "Ruby") || !h.swordSocketed("saint-catherine-de-fierbois", "Ruby") {
		t.Fatal("socket gate")
	}
}

// A bribe refused for gold reaches the HUD as MESSAGE 2, once.
func bribeGoldRefusalPostsMessage2(t *testing.T, eng *Engine) {
	h := eng.preview.hud
	ps := h.ps
	if ps == nil || ps.mp == nil || ps.mp.script == nil {
		t.Skip("no play session")
	}
	n := len(h.msgLog.Entries())
	ps.stats().goldShort = true
	h.hireNotices(ps)
	if len(h.msgLog.Entries()) != n+1 || ps.stats().goldShort {
		t.Fatalf("MESSAGE 2 not posted: %d -> %d", n, len(h.msgLog.Entries()))
	}
	ps.stats().goldShort = true
	h.hireNotices(ps)
	if len(h.msgLog.Entries()) != n+1 {
		t.Fatal("MESSAGE 2 posts once")
	}
}

// Speed 0 skips the world (no play tick, frozen game clock) but the music /
// ambience directors keep running on the real dt (0x4E5FC0 -> 0x4E6FE0) and
// make their sim-stream draws.
func pauseRunsMusicDirectorOnly(t *testing.T, eng *Engine, win *platform.HeadlessWindow) {
	ps := eng.preview.play
	if ps.silent == nil {
		t.Skip("no silent directors (no music table)")
	}
	eng.SetPaused(true)
	ticks, gt, seed := ps.Ticks, eng.Clock.GameTimeMS, *eng.RNG.Sim
	for i := 0; i < 2400; i++ { // 79 s of real time: past the 30000 + rand ambience timer
		win.EnqueueInput(platform.InputSnapshot{Focused: true})
		eng.StepFrame(33 * time.Millisecond)
	}
	if ps.Ticks != ticks || eng.Clock.GameTimeMS != gt {
		t.Fatalf("world advanced while paused: ticks %d -> %d, clock %d -> %d", ticks, ps.Ticks, gt, eng.Clock.GameTimeMS)
	}
	if *eng.RNG.Sim == seed {
		t.Fatal("the directors made no draw during the pause")
	}
}
