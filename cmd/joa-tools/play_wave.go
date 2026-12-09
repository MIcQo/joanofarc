package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"joanofarc/internal/format/wave"
	"joanofarc/internal/platform"
)

func runPlayWave(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: joa-tools play-wave <file.wav>")
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	pcm, err := wave.Parse(data)
	if err != nil {
		return fmt.Errorf("%s: %w", args[0], err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	return platform.PlayPCM(ctx, pcm.Samples, pcm.Channels, pcm.SampleRate)
}
