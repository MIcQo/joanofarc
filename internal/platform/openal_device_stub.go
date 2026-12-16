//go:build !windows && !(darwin && cgo) && !(linux && cgo)

package platform

import "fmt"

// OpenOpenALDevice is available on Windows and on macOS/Linux builds with CGO enabled.
func OpenOpenALDevice() (Device, error) {
	return nil, fmt.Errorf("audio: output requires Windows, or a macOS/Linux build with CGO enabled")
}
