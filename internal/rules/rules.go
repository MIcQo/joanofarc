// Package rules defines opt-in enhancement switches versus original-game parity
// behaviour (docs/07-go-architecture.md §9).
//
// In parity mode every switch is false. Parity tests always run with Parity().
package rules

// Rules configures optional deviations from original-game behaviour.
// All fields default to false (strict parity).
type Rules struct {
	// FixOriginalQuirks enables fixes for documented original bugs:
	// DEF_RAT 0.3, DEX_DAM 1.5 (atof), reading *_B difficulty keys,
	// and removing the /250 scenario-mode quirk (S09).
	FixOriginalQuirks bool

	// SmoothLightStages interpolates light and atmospheric-scattering stages
	// over time instead of hard-switching.
	SmoothLightStages bool

	// SmoothRender interpolates rendered state between fixed 30 Hz ticks.
	SmoothRender bool

	// ShadowMaps uses shadow maps instead of z-pass stencil shadow volumes.
	ShadowMaps bool

	// WidescreenUI anchors UI elements to screen edges instead of the
	// letterboxed 1024x768 virtual canvas.
	WidescreenUI bool

	// FreeResolution allows arbitrary 3D rendering resolution.
	FreeResolution bool
}

// Parity returns the strict parity configuration (all enhancements off).
func Parity() Rules {
	return Rules{}
}

// IsParity reports whether all enhancement rules are disabled.
func (r Rules) IsParity() bool {
	return r == Rules{}
}
