package engine

import (
	"strings"
	"testing"
	"time"

	"joanofarc/internal/ui"
)

// TestBarrelOfGoldPickup: the class 0xF S7_GOLDBAR quest item is removed on
// pick-up, raises the barrel counter (get_gold_crates_get) and posts SMS 11
// for the first barrel and SMS 12 with the count afterwards (0x49DA30).
func TestBarrelOfGoldPickup(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	sc := ps.mp.script
	h := eng.preview.hud
	frames(eng, win, 1, 33*time.Millisecond)
	bar := firstItem(sc, func(c, _ int, code string) bool { return c == itemClassMiss && strings.EqualFold(code, barrelItemCode) })
	if bar == 0 {
		t.Skip("no S7_GOLDBAR item type")
	}
	o := ps.mp.stage.Origin
	feet := [3]float32{o[0] + ps.pos[0], o[1] + ps.pos[1], ps.pos[2]}
	ws := sc.State()
	n0 := ws.GoldCratesGot
	texts := func() string {
		var b strings.Builder
		for _, n := range h.sms.Nodes {
			b.WriteString(n.Text + "|")
		}
		return b.String()
	}
	for i := 1; i <= 2; i++ {
		rec := sc.spawnFloorItem(bar, 1, 1, feet, 0, 0)
		frames(eng, win, 2, 33*time.Millisecond)
		if _, ok := sc.ents.Items.Get(int32(rec)); ok || ws.GoldCratesGot != n0+i {
			t.Fatalf("barrel %d not collected: counter %d", i, ws.GoldCratesGot)
		}
	}
	if n0 == 0 {
		// Flag 1 drops the queued flag-1 line: only the newest count stays.
		want := ui.Format(h.assets.String("SMS", ui.SMSBarrels), 2)
		if got := texts(); !strings.Contains(got, want) || strings.Contains(want, "%") {
			t.Fatalf("ticker %q, want %q", got, want)
		}
	}
}
