package platform

import (
	"context"
	"fmt"
	"math"
)

// PlayPCM plays interleaved signed 16-bit mono or stereo samples on the default
// output device. It waits for the clip to finish or ctx to be canceled.
func PlayPCM(ctx context.Context, samples []int16, channels int, rate uint32) error {
	if channels != 1 && channels != 2 {
		return fmt.Errorf("audio: expected mono or stereo, got %d channels", channels)
	}
	if rate == 0 || rate > math.MaxInt32 {
		return fmt.Errorf("audio: unsupported sample rate %d Hz", rate)
	}
	if len(samples)%channels != 0 || len(samples) > math.MaxInt32/2 {
		return fmt.Errorf("audio: invalid sample count %d for %d channels", len(samples), channels)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(samples) == 0 {
		return nil
	}
	return playPCM(ctx, samples, channels, rate)
}
