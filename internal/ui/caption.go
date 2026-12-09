package ui

import (
	"image"
	"image/color"
	"image/draw"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"joanofarc/internal/rendering"
)

const (
	captionMaxWidth = 720
	captionMaxLines = 10
	captionInsetX   = 24
	captionInsetY   = 14
	captionBottom   = 48
)

// Caption draws authored text in a responsive bottom-center panel. Text stays
// in one cached sprite until the dialogue changes.
type Caption struct {
	face   font.Face
	sprite *rendering.Sprite2D
	text   string
	width  int
	height int
}

func NewCaption() (*Caption, error) {
	regular, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(regular, &opentype.FaceOptions{Size: 24, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	return &Caption{face: face}, nil
}

func (c *Caption) Draw(scene *rendering.Scene, text string) {
	text = strings.TrimSpace(text)
	if text != c.text {
		if c.sprite != nil {
			c.sprite.Close()
			c.sprite = nil
		}
		c.text = text
		if text != "" {
			img := c.rasterize(text)
			c.width, c.height = img.Bounds().Dx(), img.Bounds().Dy()
			c.sprite = rendering.NewSprite2D(scene, img)
		}
	}
	if c.sprite != nil {
		x := float32(rendering.VirtualWidth-c.width) / 2
		y := float32(rendering.VirtualHeight - captionBottom - c.height)
		c.sprite.Draw(scene.UI2D, x, y)
	}
}

func (c *Caption) Close() {
	if c.sprite != nil {
		c.sprite.Close()
		c.sprite = nil
	}
	_ = c.face.Close()
}

func (c *Caption) rasterize(text string) *image.NRGBA {
	lines := wrapCaption(c.face, text, captionMaxWidth-2*captionInsetX)
	metrics := c.face.Metrics()
	lineHeight := metrics.Height.Ceil() + 4
	width := 0
	for _, line := range lines {
		width = max(width, font.MeasureString(c.face, line).Ceil())
	}
	img := image.NewNRGBA(image.Rect(0, 0, width+2*captionInsetX, len(lines)*lineHeight+2*captionInsetY))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.NRGBA{R: 18, G: 23, B: 30, A: 235}), image.Point{}, draw.Src)
	drawer := font.Drawer{Dst: img, Src: image.NewUniform(color.NRGBA{R: 248, G: 249, B: 251, A: 255}), Face: c.face}
	for i, line := range lines {
		x := captionInsetX + (width-drawer.MeasureString(line).Ceil())/2
		y := captionInsetY + metrics.Ascent.Ceil() + i*lineHeight
		drawer.Dot = fixed.P(x, y)
		drawer.DrawString(line)
	}
	return img
}

func wrapCaption(face font.Face, text string, width int) []string {
	fits := func(s string) bool { return font.MeasureString(face, s).Ceil() <= width }
	var lines []string
	for paragraph := range strings.SplitSeq(text, "\n") {
		line := ""
		for word := range strings.FieldsSeq(paragraph) {
			if line != "" {
				candidate := line + " " + word
				if fits(candidate) {
					line = candidate
					continue
				}
				lines = append(lines, line)
				if len(lines) == captionMaxLines {
					return append(lines[:captionMaxLines-1], "…")
				}
			}
			for !fits(word) {
				cut := 0
				for i := range word {
					if !fits(word[:i]) {
						break
					}
					cut = i
				}
				lines = append(lines, word[:cut])
				if len(lines) == captionMaxLines {
					return append(lines[:captionMaxLines-1], "…")
				}
				word = word[cut:]
			}
			line = word
		}
		if len(lines) == captionMaxLines {
			return append(lines[:captionMaxLines-1], "…")
		}
		lines = append(lines, line)
	}
	return lines
}
