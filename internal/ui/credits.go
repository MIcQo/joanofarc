package ui

import "image/color"

// Credits (mode 15: enter 0x6B56B0, exit 0x6B5880, update 0x6B5900, draw
// 0x6B5E60) [C docs/ghidra/i15-frontend.md Q8c]. The text is baked into five
// images t1..t5 (510 px wide, heights 632 536 616 632 616) stacked from y = 768
// and scrolled up at 60 px/s; each stops at y = 136 - height [C]. The four
// background pictures bg1..bg4 cross-fade on a 16.021 s period (13 s delay + 3.021 s fade) [C i41 2.1];
// each bgN_mask is drawn over the scrolling text [C 0x6B5E60]. Esc skips to the fade-out; the end of the scroll
// ends the mode; the exit goes to mode 3.

const (
	creditsSpeed   = 60.0 // px/s
	creditsFadeMS  = 250  // 0x61F1B0(1|0, 4.0): alpha rate 4 per second
	creditsStartMS = 250  // the scroll starts when the fade-in has finished [C i41 2.1]
	creditsBGDelay = 13000
	creditsBGFade  = 1000 / 0.331 // 0x3EA978D5 = 0.331 /s: 3021.15 ms; the next delay chains on it
	creditsStopY   = 136
	creditsX       = 257 // (W - 510) / 2
)

var creditsH = [5]int{632, 536, 616, 632, 616}

// CreditsModel is the mode 15 object.
type CreditsModel struct {
	TimeMS int64
	// Esc / end of scroll: the widget W fades out from outA (name outW) at 4/s.
	out     bool
	outAt   int64
	outA    float64
	outW    int // background number shown by W
	frames  int // updates since the fade-out started
	escaped bool
}

// NewCredits starts the scroll.
func NewCredits() *CreditsModel { return &CreditsModel{} }

// creditsEndMS is when the last strip has arrived: 3664 px at 60 px/s after the
// 250 ms fade-in.
func creditsEndMS() int64 {
	sum := 0
	for _, h := range creditsH {
		sum += h
	}
	dist := 768 + sum - creditsH[4] - (creditsStopY - creditsH[4]) // t5 start - its stop
	return creditsStartMS + int64(float64(dist)/creditsSpeed*1000)
}

// fadeStart is the start (ms) of the fade-in of background n+1, n = 1..3:
// 250 ms + n * 13000 ms + (n-1) fades (period 16021 ms) [C i41 2.1].
func fadeStart(n int) float64 {
	return creditsStartMS + float64(n)*creditsBGDelay + float64(n-1)*creditsBGFade
}

// wState returns the show state 0..4 and the widget W: its background number
// and alpha (0..1) at the current time.
func (c *CreditsModel) wState() (state, bg int, alpha float64) {
	t := float64(c.TimeMS)
	if t < creditsStartMS {
		return 0, 1, t / creditsStartMS
	}
	for n := 1; n <= 3; n++ {
		st := fadeStart(n)
		if t < st+creditsBGFade {
			if t < st {
				return n, n + 1, 0
			}
			return n, n + 1, (t - st) * 0.331 / 1000
		}
	}
	return 4, 4, 1
}

// Advance adds dtMS and starts the fade-out when the scroll has finished.
func (c *CreditsModel) Advance(dtMS int64) {
	c.TimeMS += dtMS
	if c.out {
		c.frames++
	} else if c.TimeMS >= creditsEndMS() {
		_, bg, _ := c.wState()
		c.startOut(bg, 1)
	}
}

func (c *CreditsModel) startOut(bg int, alpha float64) {
	c.out, c.outAt, c.outA, c.outW = true, c.TimeMS, alpha, bg
}

// Esc hides the strips and fades W out from its current alpha: duration
// alpha / 4 s, nothing at all (the mode ends on the next frame) when it is 0.
func (c *CreditsModel) Esc() {
	if !c.out {
		_, bg, a := c.wState()
		c.startOut(bg, a)
		c.escaped = true
	}
}

// outAlpha is W's alpha during the fade-out.
func (c *CreditsModel) outAlpha() float64 {
	return max(0, c.outA-4*float64(c.TimeMS-c.outAt)/1000)
}

// Done is the end of the fade-out (state 6 -> setter(3)).
func (c *CreditsModel) Done() bool { return c.out && c.frames >= 1 && c.outAlpha() == 0 }

// StripY is the y of strip i (0-based) now.
func (c *CreditsModel) StripY(i int) int {
	y := 768
	for j := 0; j < i; j++ {
		y += creditsH[j]
	}
	y -= int(creditsSpeed * float64(max(0, c.TimeMS-creditsStartMS)) / 1000)
	return max(y, creditsStopY-creditsH[i])
}

// StripMoving reports that strip i has not arrived yet: it is not drawn
// afterwards (move flag +0x11E clear) [C i41 2.1].
func (c *CreditsModel) StripMoving(i int) bool {
	return !c.escaped && c.StripY(i) > creditsStopY-creditsH[i]
}

// Background is the current picture 1..4 and the blend alpha of the next one
// (0 = no fade).
func (c *CreditsModel) Background() (cur int, nextAlpha uint8) {
	state, _, a := c.wState()
	if state == 0 {
		return 1, 0
	}
	if state == 4 {
		return 4, 0
	}
	return state, uint8(a * 255)
}

// BuildCredits draws the screen [C 0x6B5E60]: state 0 and the fade-out are
// black + W + border / logo / bar / title at W's alpha with no mask; states
// 1..4 draw the opaque background, W, the strips, the masks and the frame.
func BuildCredits(a Assets, l Layout, c *CreditsModel) *DrawList {
	out := &DrawList{}
	out.Rect(1, 0, 0, l.W, l.H, color.NRGBA{0, 0, 0, 255})
	names := [...]string{"", "bg1", "bg2", "bg3", "bg4"}
	state, wbg, wa := c.wState()
	frame := func(al uint8, title int) {
		tint := color.NRGBA{255, 255, 255, al}
		out.SpriteTint(1, "CREDITS", "border", 0, 0, tint)
		out.SpriteTint(1, "CREDITS", "logo", 372, 24, tint)
		out.SpriteTint(1, "CREDITS", "bar", 316, 112, tint)
		out.BoxText(1, FontScreenBold14, a.String("CREDITS", title), 316, 112, 707, 135, tint)
	}
	strips := func() {
		for i := 0; i < 5; i++ {
			if c.StripMoving(i) {
				out.Sprite(1, "CREDITS", "t"+string(rune('1'+i)), creditsX, c.StripY(i))
			}
		}
	}
	if c.out || state == 0 {
		if c.out {
			wbg, wa = c.outW, c.outAlpha()
		}
		al := uint8(wa * 255)
		if al > 0 {
			out.SpriteTint(1, "CREDITS", names[wbg], 0, 0, color.NRGBA{255, 255, 255, al})
		}
		if !c.out {
			strips()
		}
		frame(al, 1)
		return out
	}
	out.Sprite(1, "CREDITS", names[state], 0, 0)
	na := uint8(wa * 255)
	if state < 4 && na > 0 {
		out.SpriteTint(1, "CREDITS", names[wbg], 0, 0, color.NRGBA{255, 255, 255, na})
	}
	strips()
	// bgN_mask is opaque while W is clear, otherwise the two masks cross-fade
	// at W's alpha [S: the original blends them through a second texture stage].
	out.Sprite(1, "CREDITS", names[state]+"_mask", 0, 0)
	if state < 4 && na > 0 {
		out.SpriteTint(1, "CREDITS", names[wbg]+"_mask", 0, 0, color.NRGBA{255, 255, 255, na})
	}
	frame(255, 2)
	return out
}
