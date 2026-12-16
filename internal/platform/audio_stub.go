//go:build !windows && !(darwin && cgo) && !(linux && cgo)

package platform

import (
	"context"
	"fmt"
)

func playPCM(_ context.Context, _ []int16, _ int, _ uint32) error {
	return fmt.Errorf("audio: PCM playback requires Windows, or a macOS/Linux build with CGO enabled")
}
