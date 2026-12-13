package ui

import (
	"image/color"
	"strconv"
)

// Hit-combo widget 0x702740 (activator 0x7036F0, counter DAT_00A5BA62)
// [C i58 Q2]. The counter counts the controlled hero's landed hits; the hit
// that brings it to 2 or more opens the widget when it is not active:
//
//	1 COMBO0 grows in over 500 ms;
//	2 one frame of COMBO1;
//	3 COMBO1 plus the number c<d>-1 while hits keep coming; 2000 ms after the
//	  last increase seen (or the activation) it closes and zeroes the counter;
//	4 one frame of COMBO0;
//	5 COMBO0 shrinks and fades over 300 ms, then the widget is free again.
//
// There is no other time-based reset of the counter. In RTS mode the widget
// zeroes the counter and its state but stays "active", so it never opens
// again until the mission reloads (HUD init 0x6F94F0) [C: original quirk].
//
// [PORT] the widget runs on the game clock in the combat tick (the counter
// is also the hero's damage bonus, 0x7C6240), not in the HUD draw; the
// one-frame states 2 and 4 take no time.
type ComboWidget struct {
	Active bool   // +0xCC
	State  int    // +0xCD
	Shown  int    // +0xCE
	T0     uint32 // +0xD0
}

const (
	comboRampMs  = 500  // 0x9D5384
	comboHoldMs  = 1999 // clock - +0xD0 > 1999
	comboFadeMs  = 300
	comboBottom  = 0x1C7 // y = H - 0x1C7 (+ S.h/2 - sh/2)
	comboAnchor  = 0x400 // x = 0x400 - S.w/2 - sw/2
	comboDigitX  = 864.0 // 0x9DE95C
	comboDigitW  = 80
	comboDigitHH = 31 // digits span comboY-31..comboY+31 (0x3E tall)
)

// Hit is the increment site of 0x75D540: count is the counter after the
// increment; the widget opens when it is not active and count > 1.
func (c *ComboWidget) Hit(count int, now uint32) {
	if !c.Active && count > 1 {
		*c = ComboWidget{Active: true, State: 1, T0: now, Shown: count}
	}
}

// Step runs the widget's logic at game time now; count is the counter,
// which it may zero.
func (c *ComboWidget) Step(now uint32, rts bool, count *int) {
	if !c.Active {
		return
	}
	if rts {
		c.Shown, *count, c.State = 0, 0, 0
		return
	}
	for {
		switch c.State {
		case 1:
			if comboRampAlpha(now-c.T0) != 255 {
				return
			}
			c.State = 2
		case 2:
			c.State = 3
		case 3:
			if c.Shown < *count {
				c.Shown, c.T0 = *count, now
				return
			}
			if now-c.T0 <= comboHoldMs {
				return
			}
			// [PORT] the fade starts at the exact boundary, not at the
			// tick that noticed it, so the frame length does not shift it.
			c.State, c.T0, c.Shown, *count = 4, c.T0+comboHoldMs+1, 0, 0
		case 4:
			c.State = 5
		case 5:
			if comboFadeAlpha(now-c.T0) != 0 {
				return
			}
			c.Active, c.State = false, 0
			return
		default:
			return
		}
	}
}

func comboRampAlpha(t uint32) int {
	return int(float64(min(t, comboRampMs)) / comboRampMs * 255)
}

func comboFadeAlpha(t uint32) int {
	return int(255 - float64(min(t, comboFadeMs))/comboFadeMs*255)
}

// BuildHitCombo draws the widget at game time now (layer 9, atlas MGEXP). The
// caller skips it without a valid controlled hero.
func BuildHitCombo(a Assets, l Layout, c *ComboWidget, now uint32) *DrawList {
	out := &DrawList{}
	if !c.Active {
		return out
	}
	name, al := "", 255
	switch c.State {
	case 1:
		name, al = "COMBO0", comboRampAlpha(now-c.T0)
	case 2, 3:
		name = "COMBO1"
	case 4:
		name = "COMBO0"
	case 5:
		name, al = "COMBO0", comboFadeAlpha(now-c.T0)
	default:
		return out
	}
	sp, ok := a.Sprite(TableMGEXP, name)
	if !ok {
		return out
	}
	f := float64(al) / 255
	sw, sh := int(float64(sp.Width)*f), int(float64(sp.Height)*f)
	col := color.NRGBA{255, 255, 255, uint8(al)}
	if sw > 0 && sh > 0 {
		out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: 9, Table: TableMGEXP, Sprite: name,
			X: comboAnchor - sp.Width/2 - sw/2, Y: l.H - comboBottom + sp.Height/2 - sh/2, DstW: sw, DstH: sh, Color: col})
	}
	if c.State == 3 {
		s := strconv.Itoa(max(c.Shown, 0))
		y := l.H - comboBottom
		for i := 0; i < len(s); i++ {
			x := int(comboDigitX - float64((i+1)*comboDigitW))
			out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: 9, Table: TableMGEXP, Sprite: "C" + string(s[len(s)-1-i]) + "-1",
				X: x, Y: y - comboDigitHH, DstW: comboDigitW, DstH: 2 * comboDigitHH, Color: col})
		}
	}
	return out
}
