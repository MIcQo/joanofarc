package engine

import (
	"hash/fnv"
	"log/slog"
	"strings"

	"joanofarc/internal/audio"
	"joanofarc/internal/format/wave"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/resources"
)

// overrideVoiceBase offsets the voice ids of override-WAV fallbacks away from
// the 0x4001+ ids of the scenario voice RES.
const overrideVoiceBase = 0x10000

// dialogVoice plays the voice of each dialog once when it first shows
// (0x63B5E0: dialog +0x340 SOUND id via 0x4CF0F0, played flag +0x342) and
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
		for _, d := range state.Dialogs {
			live[d.ID] = true
			if d.Voice == "" {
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

func (v *dialogVoice) start(d gscript.Dialog) audio.Voice {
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
	id, ok := a.Voice.Find(resources.LineID(d.Voice))
	if !ok {
		v.log.Debug("dialog voice line not in voice bank", "dialog", d.ID, "arg", d.Voice)
		return audio.Voice{}
	}
	if a.Sys.VoiceCached(id) { // prewarmed on the loading screen
		row, _ := a.Voice.Row(id)
		voice, _ := a.Sys.PlayVoice(id, nil, row)
		return voice
	}
	pcm, err := a.Voice.Decode(id)
	if err != nil {
		v.log.Warn("dialog voice undecodable", "id", id, "err", err)
		return audio.Voice{}
	}
	row, _ := a.Voice.Row(id)
	voice, _ := a.Sys.PlayVoice(id, pcm, row)
	return voice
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
