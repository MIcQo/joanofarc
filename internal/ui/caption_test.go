package ui

import (
	"strings"
	"testing"

	"golang.org/x/image/font"
)

func TestCaptionWrapAndRasterize(t *testing.T) {
	caption, err := NewCaption()
	if err != nil {
		t.Fatal(err)
	}
	defer caption.Close()
	width := captionMaxWidth - 2*captionInsetX
	lines := wrapCaption(caption.face, "Café by the river.\n"+strings.Repeat("é", 120), width)
	if len(lines) < 3 || lines[0] != "Café by the river." || strings.Join(lines[1:], "") != strings.Repeat("é", 120) {
		t.Fatalf("unexpected wrapping: %q", lines)
	}
	for _, line := range lines {
		if font.MeasureString(caption.face, line).Ceil() > width {
			t.Fatalf("line exceeds width: %q", line)
		}
	}
	overflow := wrapCaption(caption.face, strings.Repeat("A line\n", 20), width)
	if len(overflow) != captionMaxLines || overflow[len(overflow)-1] != "…" {
		t.Fatalf("unexpected overflow handling: %q", overflow)
	}
	img := caption.rasterize("Café by the river.")
	if img.Bounds().Dx() <= 2*captionInsetX || img.Bounds().Dx() > captionMaxWidth {
		t.Fatalf("unexpected caption bounds: %v", img.Bounds())
	}
	for y := captionInsetY; y < img.Bounds().Dy()-captionInsetY; y++ {
		for x := captionInsetX; x < img.Bounds().Dx()-captionInsetX; x++ {
			if img.NRGBAAt(x, y).R > 200 {
				return
			}
		}
	}
	t.Fatal("caption contains no visible text pixels")
}
