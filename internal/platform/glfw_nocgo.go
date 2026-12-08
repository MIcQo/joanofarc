//go:build !cgo

package platform

// NewWindow returns ErrNoCGO when the binary was built with CGO_ENABLED=0.
func NewWindow(_ WindowConfig) (Window, error) {
	return nil, ErrNoCGO
}
