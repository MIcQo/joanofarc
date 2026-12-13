package ui

// Key is a layer-neutral keyboard key; the engine maps platform keys to these.
type Key int

const (
	KeyNone Key = iota
	KeyEscape
	KeyEnter
	KeyTab
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyF1
	KeyF2
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF12
	KeyM
	KeyO
)
