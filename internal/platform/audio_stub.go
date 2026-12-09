//go:build !darwin || !cgo

package platform

import (
	"context"
	"fmt"
)

func playPCM(_ context.Context, _ []int16, _ int, _ uint32) error {
	return fmt.Errorf("audio: PCM playback requires a macOS build with CGO enabled")
}
