package engine

import (
	"context"
	"testing"
	"time"

	gscript "joanofarc/internal/gameplay/script"
)

func dialogWAV() []byte {
	return []byte("RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00" +
		"\x01\x00\x01\x00\x40\x1f\x00\x00\x80\x3e\x00\x00\x02\x00\x10\x00" +
		"data\x02\x00\x00\x00\x34\x12")
}

func TestDialogVoiceReplacesAndStopsClip(t *testing.T) {
	started := make(chan struct{}, 2)
	voice := &dialogVoice{
		read: func(string) ([]byte, error) { return dialogWAV(), nil },
		play: func(ctx context.Context, _ []int16, _ int, _ uint32) error {
			started <- struct{}{}
			<-ctx.Done()
			return ctx.Err()
		},
	}
	defer voice.close()
	wait := func(ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(time.Second):
			t.Fatal("dialog voice did not reach expected playback state")
		}
	}
	state := &gscript.WorldState{Dialogs: []gscript.Dialog{{ID: 1, Voice: "voice.wav", End: 10}}}
	voice.sync(state, 0)
	wait(started)
	first := voice.done
	voice.sync(state, 20)
	select {
	case <-first:
		t.Fatal("text timeout canceled the clip")
	default:
	}

	state.Dialogs[0] = gscript.Dialog{ID: 2, Voice: "voice.wav", End: 40}
	voice.sync(state, 20)
	wait(first)
	voice.sync(state, 20)
	wait(started)
	second := voice.done
	if first == second {
		t.Fatal("new dialog did not play its own clip")
	}
	state.Dialogs = nil
	voice.sync(state, 21)
	wait(second)
	voice.sync(state, 21)
	if voice.done != nil {
		t.Fatal("closed dialog still owns a playback worker")
	}
}
