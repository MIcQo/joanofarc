package ui

import "image/color"

// CRITICAL banner (0x45FAE0, object 0xA4F820) [C: i39 sec 1.7, i40 sec 6.2]. It
// starts when the player has entered the whole displayed combo (cue CRITATT).
// Only the CA variant is ever started (sprite CA, glows GLOW01..03 of the
// table "critical"); the CK / CF variants are dead code and not ported. All
// sprites use layer 10, except GLOW02 which the original draws on layer 2.

// TableCritical is the sprite table of the banner.
const TableCritical = "critical"

// Banner timeline in game-clock ms: FADE_IN1, FADE_IN2 and GLOW_IN1..3 are
// 200 each, the flag clears at 1000 ms [C: FACTS i33 8.2, i39 1.7].
const (
	criticalFadeIn1 = 200
	criticalFadeIn2 = 200
	criticalGlow1   = 200
	criticalGlow2   = 200
	criticalGlow3   = 200
	// CriticalDurationMS is when the banner flag clears.
	CriticalDurationMS = criticalFadeIn1 + criticalFadeIn2 + criticalGlow1 + criticalGlow2 + criticalGlow3
)

// CriticalBanner is the banner state; Start is the game clock (ms) of the trigger.
type CriticalBanner struct {
	Active bool
	Start  int64
}

// Trigger starts the banner at the game clock now.
func (c *CriticalBanner) Trigger(now int64) { c.Active, c.Start = true, now }

// BuildCritical draws the banner at game clock now (centre (W/2, H/2-100)).
func BuildCritical(a Assets, l Layout, c *CriticalBanner, now int64) *DrawList {
	out := &DrawList{}
	if c == nil || !c.Active {
		return out
	}
	t := now - c.Start
	if t > CriticalDurationMS {
		c.Active = false
		return out
	}
	cx, cy := l.W/2, l.H/2-100
	size := func(name string) (int, int) {
		r, _ := a.Sprite(TableCritical, name)
		return r.Width, r.Height
	}
	img := func(layer int, name string, alpha int, x1, y1, x2, y2 int) {
		out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: layer, Table: TableCritical, Sprite: name,
			X: x1, Y: y1, DstW: x2 - x1, DstH: y2 - y1, Color: color.NRGBA{255, 255, 255, uint8(alpha)}})
	}
	w, h := size("CA")
	frac := func(v, d int64) float64 { return min(float64(v)/float64(d), 1) }
	switch {
	case t <= criticalFadeIn1:
		p := frac(t, criticalFadeIn1)
		img(10, "CA", int(255*p), int(float64(cx)-p*1.1*float64(w)/2), int(float64(cy)-p*1.1*float64(h)/2),
			int(float64(cx)+p*1.1*float64(w)/2), int(float64(cy)+p*1.1*float64(h)/2))
	case t <= criticalFadeIn1+criticalFadeIn2:
		q := frac(t-criticalFadeIn1, criticalFadeIn2)
		s := 1.1 - q/10
		img(10, "CA", 255, int(float64(cx)-float64(w)*s/2), int(float64(cy)-float64(h)*s/2),
			int(float64(cx)+float64(w)*s/2), int(float64(cy)+float64(h)*s/2))
	default:
		img(10, "CA", 255, cx-w/2, cy-h/2, cx-w/2+w, cy-h/2+h)
	}
	// Glows, centred on (cx, cy); GLOW02 is on layer 2 [C: i40 6.2].
	glow := func(n int, alpha float64) {
		name := "GLOW0" + string(rune('0'+n))
		gw, gh := size(name)
		layer := 10
		if n == 2 {
			layer = 2
		}
		img(layer, name, int(alpha*255), cx-gw/2, cy-gh/2, cx-gw/2+gw, cy-gh/2+gh)
	}
	t0 := int64(criticalFadeIn1 + criticalFadeIn2)
	switch {
	case t > t0 && t <= t0+criticalGlow1:
		glow(1, frac(t-t0, criticalGlow1))
	case t > t0+criticalGlow1 && t <= t0+criticalGlow1+criticalGlow2:
		f := frac(t-t0-criticalGlow1, criticalGlow2)
		glow(1, 1-f)
		glow(2, f)
	case t > t0+criticalGlow1+criticalGlow2:
		f := frac(t-t0-criticalGlow1-criticalGlow2, criticalGlow3)
		glow(2, 1-f)
		glow(3, f)
	}
	return out
}

// Combo input strip of 0x45FAE0 [C: i33 sec 8.2, FACTS l.677]: one sprite per
// combo letter at x = 18 + 45*i, y = H - 161, layer 10; 'A' is LIGHT and 'B'
// is HEAVY. Letters already entered (i < progress) use the lit sprite, the
// pending ones LIGHTOFF / HEAVYOFF.
const (
	criticalStripX    = 18
	criticalStripStep = 45
	criticalStripYOff = 161
)

// BuildCriticalStrip draws the strip for the displayed sequence seq ('A' / 'B'
// letters) with progress letters entered.
func BuildCriticalStrip(l Layout, seq []byte, progress int) *DrawList {
	out := &DrawList{}
	for i, c := range seq {
		name := "LIGHT"
		if c == 'B' {
			name = "HEAVY"
		} else if c != 'A' {
			continue
		}
		if i >= progress {
			name += "OFF"
		}
		out.Sprite(10, TableCritical, name, criticalStripX+criticalStripStep*i, l.H-criticalStripYOff)
	}
	return out
}
