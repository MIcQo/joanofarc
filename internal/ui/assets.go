package ui

import (
	"image"

	"joanofarc/internal/resources"
)

// Assets is everything the UI model needs from the original resources. The
// production implementation is *resources.UIAssets; tests use small fakes so
// draw lists can be built and checked without GL or an install.
type Assets interface {
	// Sprite resolves a sprite row of an INTERFAC.SET table (names are
	// case-insensitive).
	Sprite(table, name string) (resources.SpriteRow, bool)
	// Font resolves a registered font (FONT\*.fin or a grid font).
	Font(name string) (*resources.UIFont, error)
	// String is t_interf.txr text for (section, index); "" when absent.
	String(section string, index int) string
	// Atlas decodes an int8x6 atlas texture by name.
	Atlas(name string) (*image.NRGBA, error)
}

var _ Assets = (*resources.UIAssets)(nil)
