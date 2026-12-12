package engine

import (
	"log/slog"
	"testing"

	"joanofarc/internal/engine/rng"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

func dialogWAV() []byte {
	return []byte("RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00" +
		"\x01\x00\x01\x00\x40\x1f\x00\x00\x80\x3e\x00\x00\x02\x00\x10\x00" +
		"data\x02\x00\x00\x00\x34\x12")
}

// voiceTable is an empty SOUND table.
type voiceTable struct{}

func (voiceTable) SoundByID(int) (resources.SoundRow, bool)      { return resources.SoundRow{}, false }
func (voiceTable) SoundByCode(string) (resources.SoundRow, bool) { return resources.SoundRow{}, false }
func (voiceTable) SoundVariant(int, int16) (resources.SoundRow, bool) {
	return resources.SoundRow{}, false
}

func TestDialogVoiceOverridePlaysOncePerDialogAndStopsOnClose(t *testing.T) {
	fake := platform.NewFakeDevice()
	rt := newAudioRuntime(platform.NewMixer(fake, true), voiceTable{}, nil, nil, nil, rng.New(1), slog.Default())
	v := newDialogVoice(rt, func(string) ([]byte, error) { return dialogWAV(), nil }, slog.Default())
	state := &gscript.WorldState{Dialogs: []gscript.Dialog{{ID: 1, Voice: "voice.wav"}}}
	// 0x63B5E0 plays the voice only once the letterbox bars are full (state 2,
	// alpha 255), when the line first shows.
	state.Cut = gscript.CutScene{Busy: true, Active: true, State: 2, Alpha: 128}
	v.sync(state, 0)
	if len(fake.Starts) != 0 {
		t.Fatal("voice started while the bars were still ramping in")
	}
	state.Cut.Alpha = 255
	v.sync(state, 0)
	v.sync(state, 20) // text timeout must not replay or cancel it
	if n := len(fake.Starts); n != 1 || !fake.Busy(0) {
		t.Fatalf("starts = %d busy = %v, want one running clip", n, fake.Busy(0))
	}
	if fake.Starts[0].Params.Loop || fake.Starts[0].Params.MaxDist != 15000 || fake.Starts[0].Params.RefDist != 10000 {
		t.Fatalf("voice params = %+v, want the 10000/15000 stereo-voice profile", fake.Starts[0].Params)
	}
	// A second dialog starts its own clip while the first is still open.
	state.Dialogs = append(state.Dialogs, gscript.Dialog{ID: 2, Voice: "other.wav"})
	v.sync(state, 20)
	if len(fake.Starts) != 2 {
		t.Fatalf("starts = %d, want a clip per dialog", len(fake.Starts))
	}
	// Closing dialog 1 stops its voice only.
	state.Dialogs = state.Dialogs[1:]
	v.sync(state, 21)
	if fake.Busy(0) || !fake.Busy(1) {
		t.Fatalf("busy = %v %v, want dialog 1 stopped and dialog 2 running", fake.Busy(0), fake.Busy(1))
	}
	state.Cut.Skip = true // skipping a cut scene silences everything
	v.sync(state, 22)
	if fake.Busy(1) {
		t.Fatal("skip left a voice running")
	}
}
