package engine

import (
	"log/slog"
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// TestWorkshopSkips008While009Sounds: 0x46A040 plays RTS_SIEGE_008 when a
// build starts only if RTS_SIEGE_009 is not sounding in any slot (0x473140).
func TestWorkshopSkips008While009Sounds(t *testing.T) {
	tab := newSoundRows(resources.SoundRow{SoundCode: "RTS_SIEGE_008", WaveFile: "s8"},
		resources.SoundRow{SoundCode: "RTS_SIEGE_009", WaveFile: "s9"})
	dev := platform.NewFakeDevice()
	a := newAudioRuntime(platform.NewMixer(dev, true), tab, nil, anyBank{}, nil, rng.New(1), slog.Default())
	r8, _ := tab.SoundByCode("RTS_SIEGE_008")
	playing8 := func() bool {
		for s := 1; s <= platform.SFXSlots; s++ {
			if a.Sys.Mixer().SlotPlaying(s) && a.Sys.Mixer().Slot(s).SoundID == r8.ID {
				return true
			}
		}
		return false
	}
	if a.codePlaying("RTS_SIEGE_009") || a.codePlaying("NO_SUCH_CODE") {
		t.Fatal("nothing is sounding yet")
	}
	a.playCode("RTS_SIEGE_009")
	if !a.codePlaying("RTS_SIEGE_009") {
		t.Fatal("009 must report playing")
	}
	w := &workshopQueue{Types: []workshopType{{Type: 5, Need: 1, BuildMs: 100}}, Workers: 10}
	w.enqueue(5, 1, 0, true)
	w.enqueue(5, 1, 0, true)
	w.update(0, nil, a.playCode, a.codePlaying)
	if !(w.Rows[0].Started || w.Rows[1].Started) || playing8() {
		t.Fatal("build must start without 008 while 009 sounds")
	}
	dev.Finish(0)                                 // 009 ends
	w.update(100, nil, a.playCode, a.codePlaying) // first build done
	w.update(100, nil, a.playCode, a.codePlaying) // second starts
	if !playing8() {
		t.Fatal("008 must play once 009 has ended")
	}
}
