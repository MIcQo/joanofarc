//go:build !darwin || !cgo

package platform

import "fmt"

// OpenOpenALDevice is only available on macOS builds with CGO enabled.
func OpenOpenALDevice() (Device, error) {
	return nil, fmt.Errorf("audio: OpenAL output requires a macOS build with CGO enabled")
}
