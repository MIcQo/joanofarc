package ui

import (
	"image/color"
	"strconv"
)

// Level-up banner (0x6FFED0, started by 0x703680; i10 Q2, i19 Q4.29).
// Layer 9, hidden in RTS mode and while the hero is dead (the caller gates it).
//
// States [C i19]: 1 ramps to full alpha over 500 ms (LEVELUP0, alpha = scale =
// min(t,500)/500); 2 and 3 advance one state per draw; 4 holds until elapsed
// game time is strictly greater than 2199 ms; 5 composites the first number
// panel while the previous graphic leaves; 6 advances; 7 holds the same 2199 ms
// rule; 8 advances; 9 clears the banner when the final alpha reaches 0.
// The two holds (and the 500 ms ramp) are [C]; the interpolation operands of
// states 5 and 9 are 300 ms and the sprite stack is settled [C: i32 sec 2, i41];
// Go still uses 500 ms for the two below.
const (
	LevelBannerRampMs = 500
	LevelBannerHoldMs = 2200 // elapsed > 2199
	levelBannerSwapMs = 500  // original 300 [C: i32 sec 2]
	levelBannerFadeMs = 500  // original 300 [C: i32 sec 2]
	levelBannerAnchor = 1024 // 0x400: x anchor of the scaled sprite
	levelBannerBottom = 400  // H - 0x190
)

// BannerPhase is the coarse state of the banner.
type BannerPhase int

const (
	BannerOff BannerPhase = iota
	BannerRamp
	BannerHold1
	BannerSwap
	BannerHold2
	BannerFade
)

// LevelBanner is the banner object (hud+0xC1 active, +0xC2 state, +0xC3 level).
type LevelBanner struct {
	Active  bool
	Level   int
	elapsed int64 // ms since the start stamp (+0xC4)
}

// Start is 0x703680: it (re)starts the banner for level.
func (b *LevelBanner) Start(level int) { *b = LevelBanner{Active: true, Level: level} }

// Advance adds game-time milliseconds; the banner clears itself at the end.
func (b *LevelBanner) Advance(dtMs int64) {
	if !b.Active {
		return
	}
	b.elapsed += dtMs
	if b.elapsed > levelBannerTotal {
		b.Active = false
	}
}

const levelBannerTotal = LevelBannerRampMs + LevelBannerHoldMs + levelBannerSwapMs + LevelBannerHoldMs + levelBannerFadeMs

// Phase reports the phase and the elapsed ms inside it.
func (b *LevelBanner) Phase() (BannerPhase, int64) {
	if !b.Active {
		return BannerOff, 0
	}
	t := b.elapsed
	for _, p := range [...]struct {
		ph BannerPhase
		ms int64
	}{{BannerRamp, LevelBannerRampMs}, {BannerHold1, LevelBannerHoldMs}, {BannerSwap, levelBannerSwapMs}, {BannerHold2, LevelBannerHoldMs}, {BannerFade, levelBannerFadeMs}} {
		if t < p.ms {
			return p.ph, t
		}
		t -= p.ms
	}
	return BannerFade, levelBannerFadeMs
}

// BuildLevelBanner draws the banner. The sprites live in MGEXP in the original [C data: i32 sec 2].
func BuildLevelBanner(a Assets, l Layout, b *LevelBanner) *DrawList {
	out := &DrawList{}
	ph, t := b.Phase()
	if ph == BannerOff {
		return out
	}
	frac := func(ms int64) float64 { return float64(min(t, ms)) / float64(ms) }
	stack := func(f float64, names ...string) {
		al := uint8(max(0, min(255, int(f*255))))
		for _, n := range names {
			sp, ok := a.Sprite(TableMainGame, n)
			if !ok {
				continue
			}
			sw, sh := int(float64(sp.Width)*f), int(float64(sp.Height)*f)
			x := levelBannerAnchor - sp.Width/2 - sw/2
			y := l.H - levelBannerBottom + sp.Height/2 - sh/2
			out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: 9, Table: TableMainGame, Sprite: n, X: x, Y: y,
				DstW: sw, DstH: sh, Color: color.NRGBA{255, 255, 255, al}})
		}
	}

	switch ph {
	case BannerRamp:
		stack(frac(LevelBannerRampMs), "LEVELUP0")
	case BannerHold1:
		stack(1, "LEVELUP0", "LEVELUP1", "LEVELUP2", "LEVELUP3")
	case BannerSwap:
		stack(1-frac(levelBannerSwapMs), "LEVELUP0", "LEVELUP1", "LEVELUP2", "LEVELUP3")
		stack(frac(levelBannerSwapMs), "LEVEL1", "LEVEL2", "LEVEL3")
	case BannerHold2:
		stack(1, "LEVEL1", "LEVEL2", "LEVEL3")
	case BannerFade:
		stack(1-frac(levelBannerFadeMs), "LEVEL1", "LEVEL2", "LEVEL3")
	}
	if ph >= BannerSwap {
		al := uint8(255)
		if ph == BannerSwap {
			al = uint8(frac(levelBannerSwapMs) * 255)
		} else if ph == BannerFade {
			al = uint8((1 - frac(levelBannerFadeMs)) * 255)
		}
		out.Text(9, FontScreenNumber, strconv.Itoa(b.Level), levelBannerAnchor-120, l.H-levelBannerBottom+40, color.NRGBA{255, 255, 255, al}) // original: sprites L<digit>_<n> [C: i32 sec 2], x of LEVELn [S]
	}
	return out
}
