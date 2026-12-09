package engine

import (
	"context"
	"log/slog"
	"strings"

	"joanofarc/internal/format/wave"
	gscript "joanofarc/internal/gameplay/script"
)

type dialogClip struct {
	id   int
	path string
}

// dialogVoice plays one authored dialog clip at a time. The frame loop owns
// its selection and cancellation state. File reads and playback run off-thread.
type dialogVoice struct {
	read func(string) ([]byte, error)
	play func(context.Context, []int16, int, uint32) error
	log  *slog.Logger

	started dialogClip
	cancel  context.CancelFunc
	done    <-chan struct{}
}

func (v *dialogVoice) sync(state *gscript.WorldState, now int64) {
	var next dialogClip
	if len(state.Dialogs) > 0 && !state.Cut.Skip {
		d := state.Dialogs[len(state.Dialogs)-1]
		if strings.HasSuffix(strings.ToLower(d.Voice), ".wav") {
			clip := dialogClip{id: d.ID, path: d.Voice}
			if now < d.End || clip == v.started {
				next = clip
			}
		}
	}
	if v.done != nil {
		select {
		case <-v.done:
			v.cancel()
			v.cancel, v.done = nil, nil
		default:
			if next != v.started {
				v.cancel()
			}
			return
		}
	}
	if next == v.started {
		return
	}
	v.started = next
	if next.path == "" {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	v.cancel, v.done = cancel, done
	go func() {
		defer close(done)
		data, err := v.read(next.path)
		if err == nil {
			var pcm wave.PCM
			pcm, err = wave.Parse(data)
			if err == nil {
				err = v.play(ctx, pcm.Samples, pcm.Channels, pcm.SampleRate)
			}
		}
		if err != nil && ctx.Err() == nil {
			v.log.Warn("dialog voice playback failed", "path", next.path, "err", err)
		}
	}()
}

func (v *dialogVoice) close() {
	if v.done != nil {
		v.cancel()
		<-v.done
		v.cancel, v.done = nil, nil
	}
}
