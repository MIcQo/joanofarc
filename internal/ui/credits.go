package ui

import "image/color"

// Credits (mode 15: enter 0x6B56B0, exit 0x6B5880, update 0x6B5900, draw
// 0x6B5E60) [C docs/ghidra/i15-frontend.md Q8c]. The text is baked into five
// images t1..t5 (510 px wide, heights 632 536 616 632 616) stacked from y = 768
// and scrolled up at 60 px/s; each stops at y = 136 - height [C]. The four
// background pictures bg1..bg4 cross-fade on a 13 s cadence with a 3 s fade [S];
// each bgN_mask (the picture's opaque top and bottom fringe, window in the middle) is drawn over the scrolling text [C 0x6B5E60]. Esc skips to the fade-out; the end of the scroll
// ends the mode; the exit goes to mode 3.

const (
	creditsSpeed   = 60.0 // px/s
	creditsFadeMS  = 250  // 0x61F1B0(1|0, 4.0): alpha rate 4 per second
	creditsBGEvery = 13000
	creditsBGFade  = 3000
	creditsStopY   = 136
	creditsX       = 257 // (W - 510) / 2
)

var creditsH = [5]int{632, 536, 616, 632, 616}

// CreditsModel is the mode 15 object.
type CreditsModel struct {
	TimeMS int64
	// outAt is the time the fade-out started (0 = not yet).
	outAt   int64
	escaped bool
}

// NewCredits starts the scroll.
func NewCredits() *CreditsModel { return &CreditsModel{} }

// creditsEndMS is when the last strip has arrived: 3664 px at 60 px/s.
func creditsEndMS() int64 {
	sum := 0
	for _, h := range creditsH {
		sum += h
	}
	dist := 768 + sum - creditsH[4] - (creditsStopY - creditsH[4]) // t5 start - its stop
	return int64(float64(dist) / creditsSpeed * 1000)
}

// Advance adds dtMS and starts the fade-out when the scroll has finished.
func (c *CreditsModel) Advance(dtMS int64) {
	c.TimeMS += dtMS
	if c.outAt == 0 && c.TimeMS >= creditsEndMS() {
		c.outAt = c.TimeMS
	}
}

// Esc hides the strips and fades out.
func (c *CreditsModel) Esc() {
	if c.outAt == 0 {
		c.outAt, c.escaped = max(c.TimeMS, 1), true
	}
}

// Done is the end of the fade-out (state 6 -> setter(3)).
func (c *CreditsModel) Done() bool { return c.outAt != 0 && c.TimeMS-c.outAt >= creditsFadeMS }

// StripY is the y of strip i (0-based) now.
func (c *CreditsModel) StripY(i int) int {
	y := 768
	for j := 0; j < i; j++ {
		y += creditsH[j]
	}
	y -= int(creditsSpeed * float64(c.TimeMS) / 1000)
	return max(y, creditsStopY-creditsH[i])
}

// Background is the current picture 1..4 and the blend alpha of the next one
// (0 = no fade): picture n+1 fades in during 3 s starting 13 s * n into the
// scroll [S].
func (c *CreditsModel) Background() (cur int, nextAlpha uint8) {
	for n := 3; n >= 1; n-- {
		if start := int64(n) * creditsBGEvery; c.TimeMS >= start {
			if into := c.TimeMS - start; into < creditsBGFade {
				return n, uint8(into * 255 / creditsBGFade)
			}
			return n + 1, 0
		}
	}
	return 1, 0
}

// BuildCredits draws the screen.
func BuildCredits(a Assets, l Layout, c *CreditsModel) *DrawList {
	out := &DrawList{}
	out.Rect(1, 0, 0, l.W, l.H, color.NRGBA{0, 0, 0, 255})
	bg, na := c.Background()
	names := [...]string{"", "bg1", "bg2", "bg3", "bg4"}
	out.Sprite(1, "CREDITS", names[bg], 0, 0)
	if na > 0 {
		out.SpriteTint(1, "CREDITS", names[bg+1], 0, 0, color.NRGBA{255, 255, 255, na})
	}
	if !c.escaped {
		for i := 0; i < 5; i++ {
			out.Sprite(2, "CREDITS", "t"+string(rune('1'+i)), creditsX, c.StripY(i))
		}
	}
	// bgN_mask hides the text outside the window, then border, logo and the
	// title bar [C 0x6B5E60 order: bg, t1..t5, mask, border, logo, bar, title].
	out.Sprite(3, "CREDITS", names[bg]+"_mask", 0, 0)
	if na > 0 {
		out.SpriteTint(3, "CREDITS", names[bg+1]+"_mask", 0, 0, color.NRGBA{255, 255, 255, na})
	}
	out.Sprite(3, "CREDITS", "border", 0, 0)
	out.Sprite(3, "CREDITS", "logo", 372, 24)
	out.Sprite(3, "CREDITS", "bar", 316, 112)
	out.BoxText(3, FontScreenBold14, a.String("CREDITS", 1), 316, 112, 707, 135, White)
	// fade in (rate 4/s) and out
	var al int
	switch {
	case c.outAt != 0:
		al = int(c.TimeMS-c.outAt) * 255 / creditsFadeMS
	case c.TimeMS < creditsFadeMS:
		al = 255 - int(c.TimeMS)*255/creditsFadeMS
	}
	if al = max(0, min(255, al)); al > 0 {
		out.Rect(9, 0, 0, l.W, l.H, color.NRGBA{0, 0, 0, uint8(al)})
	}
	return out
}
