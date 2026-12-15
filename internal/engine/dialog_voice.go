package engine

import (
	"hash/fnv"
	"log/slog"
	"strings"

	"joanofarc/internal/audio"
	"joanofarc/internal/format/wave"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// overrideVoiceBase offsets the voice ids of override-WAV fallbacks away from
// the 0x4001+ ids of the scenario voice RES.
const overrideVoiceBase = 0x10000

// dialogVoice plays the voice of each dialog once when it first shows
// (0x63B5E0: dialog +0x340 SOUND id via 0x4CF0F0, played flag +0x342, only
// with the letterbox gate open) and
// stops it when the dialog closes (0x63B390 -> 0x4CECD0).
//
// set_dialog_voice(dialog, "[0014N]text...") resolves the line number
// atoi(arg+1) in the scenario voice RES (resources.VoiceBank, ids 0x4001+).
// An argument ending in ".wav" is the mod hook of the earlier port: the clip
// is read from the VFS (override dir) and played through the same voice slot.
type dialogVoice struct {
	audio *AudioRuntime
	read  func(string) ([]byte, error) // override-WAV fallback
	log   *slog.Logger

	voices map[int]audio.Voice // by dialog id; ID 0 = tried and unavailable
}

func newDialogVoice(a *AudioRuntime, read func(string) ([]byte, error), log *slog.Logger) *dialogVoice {
	return &dialogVoice{audio: a, read: read, log: log, voices: map[int]audio.Voice{}}
}

func (v *dialogVoice) sync(state *gscript.WorldState, now int64) {
	if v == nil || v.audio == nil {
		return
	}
	live := map[int]bool{}
	if !state.Cut.Skip {
		// 0x63B5E0 starts the voice at the first draw of the line, which needs
		// the bars fully on (DAT_00A5D38F == 2, alpha 255) like the text.
		gate := state.Cut.Letterbox().DialogGate()
		for _, d := range state.Dialogs {
			live[d.ID] = true
			if !gate || dialogVoiceKey(d) == "" {
				continue
			}
			if _, tried := v.voices[d.ID]; tried {
				continue
			}
			v.voices[d.ID] = v.start(d)
		}
	}
	for id, voice := range v.voices {
		if !live[id] {
			v.audio.Sys.StopVoice(voice)
			delete(v.voices, id)
		}
	}
}

// dialogVoiceKey is the voice of a dialog: the set_dialog_voice argument, or
// else the dialog's own "[0013N]..." text: add_dialog (0x65FD70) already
// looks the voice up from atoi(text+1) (0x639380) and stores it at +0x340
// [C; S: only when the scenario text table exists, which every shipped
// mission has].
func dialogVoiceKey(d gscript.Dialog) string {
	if d.Voice != "" {
		return d.Voice
	}
	if len(d.Text) > 1 && d.Text[0] == '[' {
		return d.Text
	}
	return ""
}

func (v *dialogVoice) start(d gscript.Dialog) audio.Voice {
	voiceScript := d.VoiceScript
	if d.Voice == "" {
		voiceScript = d.Script
	}
	d.Voice = dialogVoiceKey(d)
	a := v.audio
	if strings.HasSuffix(strings.ToLower(d.Voice), ".wav") {
		data, err := v.read(d.Voice)
		if err != nil {
			v.log.Warn("dialog voice override unreadable", "path", d.Voice, "err", err)
			return audio.Voice{}
		}
		pcm, err := wave.Parse(data)
		if err != nil {
			v.log.Warn("dialog voice override invalid", "path", d.Voice, "err", err)
			return audio.Voice{}
		}
		h := fnv.New32a()
		h.Write([]byte(strings.ToLower(d.Voice)))
		id := overrideVoiceBase + int(h.Sum32()&0xFFFF)
		row := resources.SoundRow{ID: id, WFRandMax: 1, Gain: 1, MinPitch: 1, MaxPitch: 2, MinDist: 10000, MaxDist: 15000, Rolloff: 1}
		voice, _ := a.Sys.PlayVoice(id, &pcm, row)
		return voice
	}
	if a.Voice == nil {
		return audio.Voice{}
	}
	id, ok := a.Voice.FindIn(resources.ScriptBaseName(voiceScript), resources.LineID(d.Voice))
	if !ok {
		v.log.Debug("dialog voice line not in voice bank", "dialog", d.ID, "script", voiceScript, "arg", d.Voice)
		return audio.Voice{}
	}
	return a.playVoiceRecord(id, v.log)
}

// playVoiceRecord plays voice-bank record id (0x4001+) 2D at the listener,
// from the loading-screen cache when prewarmed, else decoded now.
func (a *AudioRuntime) playVoiceRecord(id int, log *slog.Logger) audio.Voice {
	if a == nil || a.Sys == nil || a.Voice == nil {
		return audio.Voice{}
	}
	if a.Sys.VoiceCached(id) { // prewarmed on the loading screen
		row, _ := a.Voice.Row(id)
		voice, _ := a.Sys.PlayVoice(id, nil, row)
		return voice
	}
	pcm, err := a.Voice.Decode(id)
	if err != nil {
		if log != nil {
			log.Warn("voice record undecodable", "id", id, "err", err)
		}
		return audio.Voice{}
	}
	row, _ := a.Voice.Row(id)
	voice, _ := a.Sys.PlayVoice(id, pcm, row)
	return voice
}

// playSoundID is the one-shot player 0x4CF0F0 by sound id: ids up to 0x4000
// (signed) are SOUND table rows (0x4D0820), larger ids voice-bank records
// (0x4D0860), both looked up by the low 16 bits; 0 plays nothing.
func (a *AudioRuntime) playSoundID(id int) {
	switch {
	case a == nil || a.Sys == nil || id == 0:
	case int32(id) < 0x4001:
		if a.tab != nil {
			if row, ok := a.tab.SoundByID(id & 0xFFFF); ok {
				a.Sys.PlayRow2D(row)
			}
		}
	default:
		a.playVoiceRecord(id&0xFFFF, a.log)
	}
}

// soundIDPlaying is 0x4CFEE0: one of the 12 SFX slots holds sound id id and
// is not stopped; id 0 is never playing.
func (a *AudioRuntime) soundIDPlaying(id int) bool {
	if a == nil || a.Sys == nil || id == 0 {
		return false
	}
	for slot := 1; slot <= platform.SFXSlots; slot++ {
		if a.Sys.VoicePlaying(audio.Voice{Slot: slot, ID: id}) {
			return true
		}
	}
	return false
}

func (v *dialogVoice) close() {
	if v == nil || v.audio == nil {
		return
	}
	for id, voice := range v.voices {
		v.audio.Sys.StopVoice(voice)
		delete(v.voices, id)
	}
}
