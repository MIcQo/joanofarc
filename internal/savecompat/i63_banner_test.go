package savecompat

import "testing"

// i63 Q3.4: 0x707960 / 0x707B20 notification semantics.
func TestObjectiveNotify(t *testing.T) {
	var o ObjectiveList
	o.Add(1)
	o.Add(2)
	o.Notify(2, NoteWin, 7, 500) // hidden -> fade-in
	if o.State != BannerFadeIn || o.Visible != 1 || o.Stamp != 500 || o.Kind[1] != NoteWin || o.TextLen[1] != 7 || o.Time[1] != 500 {
		t.Fatalf("hidden: %+v", o)
	}
	o.Notify(1, NoteLose, 3, 1500) // fade-in: stamp restarts, state kept
	if o.State != BannerFadeIn || o.Stamp != 1500 || o.Kind[0] != NoteLose {
		t.Fatalf("fade-in: state %d stamp %d", o.State, o.Stamp)
	}
	o.Settle(1500 + ObjectiveShownMs + 100) // fading out
	if o.State != BannerFadeOut {
		t.Fatalf("want fade-out, got %d", o.State)
	}
	now := uint32(1500 + ObjectiveShownMs + 200)
	o.Pinned = 1
	o.Notify(2, NoteWin, 7, now)
	if o.State != BannerFadeIn || o.Stamp != int32(now)-ObjectiveFadeInMs || o.Pinned != 0 {
		t.Fatalf("fade-out: state %d stamp %d pinned %d", o.State, o.Stamp, o.Pinned)
	}
	o.Settle(now) // full alpha: shown at once
	if o.State != BannerShown {
		t.Fatalf("full alpha: state %d", o.State)
	}
}

// i63 Q3.4: the banner key (action 0x2E) pins and reverses keeping alpha.
func TestObjectiveKey(t *testing.T) {
	var o ObjectiveList
	o.Key(1000) // hidden -> fade-in, pinned
	if o.State != BannerFadeIn || o.Visible != 1 || o.Stamp != 1000 || o.Pinned != 1 {
		t.Fatalf("hidden: %+v", o)
	}
	o.Key(1500) // fade-in at alpha 63.75 -> fade-out at the same alpha
	// stamp = 1500 - (255 - 500/2000*255)/255*3000 = 1500 - 2250
	if o.State != BannerFadeOut || o.Stamp != -750 {
		t.Fatalf("fade-in reverse: state %d stamp %d", o.State, o.Stamp)
	}
	o.Key(1500) // back: age 2250 -> stamp = 1500 - (255 - 2250/3000*255)*2000/255 = 1000
	if o.State != BannerFadeIn || o.Stamp != 1000 {
		t.Fatalf("fade-out reverse: state %d stamp %d", o.State, o.Stamp)
	}
	o.Settle(1000 + ObjectiveShownMs + 5000) // pinned: holds shown
	if o.State != BannerShown {
		t.Fatalf("pinned: state %d", o.State)
	}
	o.Key(20000)
	if o.State != BannerFadeOut || o.Stamp != 20000 || o.Pinned != 1 {
		t.Fatalf("shown: state %d stamp %d", o.State, o.Stamp)
	}
}

// TestObjectiveEnableKeepsPin: the enable insert 0x707400 restarts only a
// hidden or fading-out banner; a pinned shown banner keeps its state, stamp
// and pin, and a fading-out one returns to fade-in at the same alpha.
func TestObjectiveEnableKeepsPin(t *testing.T) {
	var o ObjectiveList
	o.Add(1)
	o.Add(2)
	o.Key(1000) // pinned fade-in
	o.SetEnabled(3, true, 5, 4000)
	if o.State != BannerShown || o.Pinned != 1 || o.Stamp != 1000 || o.Recno[0] != 3 {
		t.Fatalf("shown pinned: %+v", o)
	}
	o.Key(5000) // shown -> fade-out, stamp 5000
	// age 1500: stamp = 6500 - (255 - 1500/3000*255)*2000/255 = 5500
	o.SetEnabled(4, true, 5, 6500)
	if o.State != BannerFadeIn || o.Pinned != 0 || o.Visible != 1 || o.Stamp != 5500 {
		t.Fatalf("fade-out: state %d pin %d stamp %d", o.State, o.Pinned, o.Stamp)
	}
	var h ObjectiveList
	h.SetEnabled(1, true, 5, 700)
	if h.State != BannerFadeIn || h.Visible != 1 || h.Stamp != 700 || h.Pinned != 0 {
		t.Fatalf("hidden: %+v", h)
	}
}
