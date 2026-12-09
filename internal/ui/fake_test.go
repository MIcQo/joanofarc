package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"joanofarc/internal/resources"
)

// fakeAssets is a tiny in-memory Assets: sprites registered by (table, name),
// one 64x64 white atlas "atlas", and a monospace-ish font.
type fakeAssets struct {
	sprites map[string]resources.SpriteRow
	strs    map[string]string
	font    *resources.UIFont
}

func newFake() *fakeAssets {
	f := &resources.Font{Name: "fake", First: 32, Last: 126, M1: 10, M2: 12, M3: 4, Spacing: 1}
	for c := f.First; c <= f.Last; c++ {
		f.Glyphs = append(f.Glyphs, resources.FontGlyph{YOffset: 2, X1: (c - 32) % 16 * 4, Y1: (c - 32) / 16 * 8, X2: (c-32)%16*4 + 5, Y2: (c-32)/16*8 + 6, Width: 6, Height: 7})
	}
	return &fakeAssets{sprites: map[string]resources.SpriteRow{}, strs: map[string]string{},
		font: &resources.UIFont{Font: f, Atlas: "fontatlas"}}
}

func (f *fakeAssets) add(table, name string, w, h, sx, sy int) *fakeAssets {
	f.sprites[strings.ToUpper(table+"/"+name)] = resources.SpriteRow{Bitmap: name, Texture: "atlas", SrcX1: sx, SrcY1: sy, SrcX2: sx + w - 1, SrcY2: sy + h - 1, Width: w, Height: h}
	return f
}

func (f *fakeAssets) Sprite(table, name string) (resources.SpriteRow, bool) {
	r, ok := f.sprites[strings.ToUpper(table+"/"+name)]
	return r, ok
}
func (f *fakeAssets) Font(name string) (*resources.UIFont, error) { return f.font, nil }
func (f *fakeAssets) String(section string, index int) string {
	return f.strs[fmt.Sprintf("%s/%d", strings.ToUpper(section), index)]
}
func (f *fakeAssets) Atlas(name string) (*image.NRGBA, error) {
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 200, 100, 50, 255
	}
	return img, nil
}

var _ = color.White

func color_NRGBA(r, g, b uint8) color.NRGBA { return color.NRGBA{r, g, b, 255} }

// markedAtlas paints texel (0,1) red on every atlas it serves.
type markedAtlas struct{ *fakeAssets }

func (m markedAtlas) Atlas(name string) (*image.NRGBA, error) {
	img, _ := m.fakeAssets.Atlas(name)
	img.SetNRGBA(0, 1, color.NRGBA{255, 0, 0, 255})
	return img, nil
}
