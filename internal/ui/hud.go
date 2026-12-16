package ui

import (
	"image/color"
	"strconv"
	"strings"
)

// In-mission HUD (main_game_interface, draw 0x6F9B60 / 0x6F9970 / 0x6F9A60)
// [C: docs/ghidra/g8-ui.md Q4.9, decompile re-read for the slot loop]. All
// positions are functions of the canvas size (W, H); sprites come from
// INTERFAC.SET (MAINGAME for the player panel and hero slots, TUI for the
// target panel). The model is plain data filled by the engine, the builder
// turns it into a DrawList.

// Tables the HUD draws from.
const (
	TableMainGame = "MAINGAME"
	TableTarget   = "TUI" // SWORD, SWORDBG, EHPBAR, EHPTIP, SBASE and the building icons
	TableMapIcon  = "MAPICON"
)

// Draw layers (the argument 3 of 0x633500): HUD 9, minimap icons 9/10.
const (
	LayerHUD = 9
)

// Fonts [C: docs/ghidra/i9-ui-details.md Q1.3]. The original passes the font
// object in ECX of the text primitives; i9 recovered it from the registration
// addresses. Outlines are baked into the font sheets, the colour is only a tint.
const (
	FontHUDNumbers = "verdana_12_regular_black_outline" // HP / EP / XP% labels and the ammo count (0xA50048), white
	FontHUDGold    = "verdana_12_gold_black_outline"    // hero level box and the hero-slot squad counts (0xA52848)
	FontHUDCounter = "Goudy12 Bold Black"               // mission-8 counter at (823, 220) (0xA5D3C8)
	FontTarget     = "Goudy12(18) target unit"          // target name (0xA56DA0)
)

// Hero slot x tables at 0x9DE64C..0x9DE6E4 (verified by memory dump, g8):
// tbl64C = 69 + 92i, tbl66C = 115 + 92i, tbl68C = tbl64C, tbl6AC = 83 + 92i,
// tbl6E4 = 131 + 92i; tbl6CC are the morale pip offsets.
const maxHeroSlots = 8

func tbl64C(i int) int { return 69 + 92*i }
func tbl6AC(i int) int { return 83 + 92*i }
func tbl6E4(i int) int { return 131 + 92*i }

var tbl6CC = [6]int{60, 51, 42, 33, 24, 15}

// PlayerStats are the controlled hero's values shown in the bottom-left panel.
type PlayerStats struct {
	Portrait  string // MAINGAME sprite drawn at (15, H-108): HUDPortrait(CFileName), e.g. "JOAN1"
	HP, MaxHP int    // unit +0x135 and max HP (0x523320)
	EP, MaxEP int    // unit +0x145 and max EP (0x523700)
	Level     int    // unit +0x124, 1..30
	XP        int    // unit +0x126
	XPPrev    int    // rec(level-1).exp (0 at level 1)
	XPNext    int    // rec(level).exp, the XP at which this level ends (table 0x4A4E60)
	Ammo      int    // box A: remaining ammo of the equipped ranged weapon (i16 at equip.item+2, 0x497580); "0" without one [C i10 Q3]
}

// HeroSlot is one entry of the right-aligned hero strip.
type HeroSlot struct {
	Portrait  string // MAINGAME sprite, e.g. "JOANC1"
	HP, MaxHP int
	Morale    int // squad mean morale 0x6FFB40 (hero + valid members): floor(morale*6/100) pips
	Squad     int // team member count byte (+0x33 -> +2), signed: CMBASE / pips / MHIT when > 0, count box when != 0
	// SquadClass is the majority member class 0x6FFC40. The strip draw
	// 0x6F9B60 computes it (calls 0x6FC7B8, 0x6FC987) but no sprite, frame or
	// text depends on it, so BuildHUD does not read it.
	SquadClass int
	Controlled bool // the hero being played: no frame / hold button outside RTS mode
	Active     bool // tint: unit +0x2F == 0 && prisoner +0x2E1 == 0 && view test 0x717A90, else 0x80FFFFFF (dead heroes are not in the list) [C i66]
	// OnHold selects the HOLD sprite set over RESUME: the unit has no task and a
	// saved task exists (unit+0x2A5 == 0 && +0x2AA != 0); the button itself is
	// drawn for every non-controlled slot [C: i37 sec 7].
	OnHold bool
	// Button is the hold button state: 0 out (_OT), 1 over (_OV), 2 down (_DW).
	Button BtnState
	// Alert is the DSWORD frame (1..9) of the 1 s hit alert, 0 = none; AlertIcon
	// draws DICON (blinks in the low-HP branch) [C i58 Q3, 0x6F9B60].
	Alert     int
	AlertIcon bool
	// Arrows is the level-up arrow of 0x704260 as a bit mask: bit 0 ARROW1,
	// bit 1 ARROW2, bit 2 ARROW3 (LevelArrows).
	Arrows uint8
}

// LevelArrows is the arrow rule of the hero strip (0x704260) for one slot.
// Without the unit's level-up flag (+0x130) all three arrows show while the
// unit has attribute or combo points to spend (+0x12C / +0x12A) and the
// slot's stamp is cleared. With the flag the slot's stamp takes the game
// clock when it is 0 and the arrow builds up in four LEVSTEP-ms frames:
// ARROW3, ARROW2 + ARROW3, all three, nothing. It returns the mask and the
// new stamp.
func LevelArrows(flag, points bool, clock, stamp uint32, levStep int) (mask uint8, newStamp uint32) {
	if !flag {
		if points {
			mask = 7
		}
		return mask, 0
	}
	if stamp == 0 {
		stamp = clock
	}
	if levStep <= 0 {
		return 0, stamp
	}
	switch (clock - stamp) / uint32(levStep) % 4 {
	case 0:
		mask = 4
	case 1:
		mask = 6
	case 2:
		mask = 7
	}
	return mask, stamp
}

// TargetInfo is the target panel at the top-left (0x6F9B60 first half).
type TargetInfo struct {
	Icon     string // TUI/MGEXP sprite at (8, 60) for buildings, or the unit icon at (0, 21)
	Building bool   // building class: SBASE + second bar position
	Name     string
	HP       int
	MaxHP    int
	Fraction float64 // when MaxHP == 0: display fraction 0..1 (hp ratio scaled by the caller)
	// Item marks the item (building) branch of 0x6F9B60 (hud +0x37 == 0): the
	// bar width ItemW is computed by the caller (ItemBarWidth, it needs the
	// type HP / gate max HP), Icon is the StructionType sprite and no name
	// text is drawn [C i62 Q2.3].
	Item  bool
	ItemW int
}

// NameLabel is one overhead unit name (0x520E80 / 0x5215F0) already projected
// to the 1024x768 canvas: X, Y is the centre of the text box.
type NameLabel struct {
	Text    string
	X, Y    int
	Hostile bool
}

// FontNameLabel is the overhead name font 0xA5CDC0 [C i62 Q1.4].
const FontNameLabel = "verdana12_reg_outline"

// Name label colours 0x42A260 (r,g,b,a): hostile to the controlled hero and
// otherwise [C bytes i62 Q1.4; C channel order i63 Q6.1: 0x5E95B0 packs a
// little-endian D3DCOLOR (B, G, R, A) from the R, G, B, A arguments].
var (
	NameHostile  = color.NRGBA{R: 245, G: 65, B: 33, A: 255}
	NameFriendly = color.NRGBA{R: 76, G: 127, B: 255, A: 255}
)

// nameBoxW / nameLineH size the centring box of a name label (16 px cell font).
const (
	nameBoxW  = 512
	nameLineH = 16
)

// ItemBarScale is the full-bar scale of the SBASE layouts (0x9DE8E0 = 78.0);
// the unit sword layout uses 94.0 (0x9DE8B0) [C i62 Q2.3].
const ItemBarScale = 78.0

// ItemBarWidth is the bar width of the item branch of 0x6F9B60: the float
// quotient shown / max times 78.0 truncated by ftol into a short, 1 when the
// snapshot is non-zero and the width <= 1; not clamped to the maximum.
// [H] a zero or negative divisor gives width 0 (the original's float division
// by zero yields an indefinite ftol result whose low word is 0).
func ItemBarWidth(shown, max int32) int {
	w := int16(0)
	if max > 0 {
		w = int16(int32(float32(shown) / float32(max) * ItemBarScale))
	}
	if shown != 0 && w <= 1 {
		w = 1
	}
	return int(w)
}

// ItemIcon is the StructionType (T+0x1C) -> TUI sprite switch of 0x6F9B60:
// 1 TOWER, 2 WALL, 3 GATE, 4 WOODGATE, 5 DOOR (keyword WOODDOOR), 6 TRUNK; any
// other value draws no icon [C i62 Q2.3].
func ItemIcon(kind int) string {
	switch kind {
	case 1:
		return "TOWER"
	case 2:
		return "WALL"
	case 3:
		return "GATE"
	case 4:
		return "WOODGATE"
	case 5:
		return "DOOR"
	case 6:
		return "TRUNK"
	}
	return ""
}

// HUDModel is everything the main HUD shows.
type HUDModel struct {
	TalkKey  string
	Show     bool // false = DAT_00A3A30C / cutscene / modal open: draw nothing
	Player   PlayerStats
	Slots    []HeroSlot
	Target   *TargetInfo
	Names    []NameLabel // overhead unit names (drawn under the HUD)
	Scenario int         // DAT_00A58FA7
	Counter  string      // mission-8 text at (823, 220)
	RTSBack  bool        // the BACK button sprite at (18, H-77) (param & 1 branch)
	Minimap  *MinimapModel
}

// HUDPortrait is the player-panel portrait sprite: the unit type's CFileName
// (unit.res, e.g. JOAN) followed by "1" (0x6F9B60); no armour or mode
// dependence [C i10 Q5]. The sprite lookup is case-insensitive.
func HUDPortrait(cFileName string) string {
	n := strings.ToUpper(strings.TrimSpace(cFileName))
	if n == "" {
		return ""
	}
	return n + "1"
}

// StripPortrait is the hero-strip slot sprite name of 0x6F9B60 [C i66 Q1]: a
// case-insensitive chain on the type CFileName, then the armour item code
// (<HERO>_ARMOR_LV1..3). Joan swaps 1 and 2: LV1 gives JOANC2, LV2 gives
// JOANC1. No match, or an armour code outside LV1..3, gives "": no portrait is
// drawn (0x633500 returns on an empty name) while the rest of the slot is.
// The _P.AM1 portrait model (0x6FE480 is an empty stub) and the HUD face state
// (hud +0x30, every branch appends "1") are dead in the original and not
// ported [C i66].
func StripPortrait(cFileName, armourCode string) string {
	code := strings.ToUpper(strings.TrimSpace(armourCode))
	lv := func(hero string) int {
		for n := 1; n <= 3; n++ {
			if code == hero+"_ARMOR_LV"+strconv.Itoa(n) {
				return n
			}
		}
		return 0
	}
	cf := strings.ToUpper(strings.TrimSpace(cFileName))
	switch cf {
	case "JOAN":
		switch lv(cf) {
		case 1:
			return "JOANC2"
		case 2:
			return "JOANC1"
		case 3:
			return "JOANC3"
		}
	case "JEAN", "LAHIRE":
		if n := lv(cf); n > 0 {
			return cf + "C" + strconv.Itoa(n)
		}
	case "ALENCON":
		if n := lv(cf); n > 0 {
			return "ALENCOC" + strconv.Itoa(n)
		}
	case "RICHEMON", "CHARLES", "FLAVY", "BASTARD":
		return cf
	}
	return ""
}

// XPPercent is the HUD level-bar label: ftol(float(xp-prev)/float(next-prev)*100)
// [C 0x6F9B60, i9 Q3].
func XPPercent(xp, prev, next int) int {
	if next <= prev {
		return 0
	}
	return int(float32(xp-prev) / float32(next-prev) * 100)
}

// Thousands is decimal formatting with thousand commas (0x58FCA0 mode 1), the
// format of the HP/EP labels.
func Thousands(n int) string {
	s := strconv.Itoa(n)
	neg := ""
	if n < 0 {
		neg, s = "-", s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return neg + s
}

func barWidth(full, val, max int) int {
	if max <= 0 || val <= 0 {
		return 0
	}
	return full * min(val, max) / max
}

// BuildHUD emits the draw list for the in-mission HUD in the original order:
// target panel, player panel and bars, numbers, hero slots, minimap.
func BuildHUD(a Assets, l Layout, m *HUDModel) *DrawList {
	out := &DrawList{}
	if m == nil || !m.Show {
		return out
	}
	W, H := l.W, l.H
	spriteW := func(table, name string) int {
		r, _ := a.Sprite(table, name)
		return r.Width
	}

	if m.TalkKey != "" {
		out.BoxText(LayerHUD, FontTarget, "("+m.TalkKey+")", W/2-80, H*2/3, W/2+80, H*2/3+24, White)
	}
	// Overhead names: a world text pass in the original, drawn here as screen
	// text at native size centred on the projected anchor [H: the original
	// scales the text by about 1.02 at 768 lines, see i62 Q1.5].
	for _, n := range m.Names {
		c := NameFriendly
		if n.Hostile {
			c = NameHostile
		}
		out.TextBoxEx(LayerHUD, FontNameLabel, n.Text, n.X-nameBoxW/2, n.Y-nameLineH/2, nameBoxW, AlignCenter, c, 0, nameLineH)
	}

	if t := m.Target; t != nil && t.Item {
		// Item branch of 0x6F9B60 (pass 1): EHPBAR crop, EHPTIP, SBASE, icon;
		// no text [C i62 Q2.3].
		if w := t.ItemW; w != 0 {
			out.SpriteCrop(LayerHUD, TableTarget, "EHPBAR", 67, 114, w, 8)
			out.Sprite(LayerHUD, TableTarget, "EHPTIP", 67+w, 114)
		}
		out.Sprite(LayerHUD, TableTarget, "SBASE", 0, 80)
		if t.Icon != "" {
			out.Sprite(LayerHUD, TableTarget, t.Icon, 8, 60)
		}
	} else if t != nil {
		hpw := 0
		full := spriteW(TableTarget, "EHPBAR")
		if t.Building {
			full = ItemBarScale // the unit-building layout scales by 78.0 [C i62 Q2.3]
		}
		switch {
		case t.MaxHP > 0 && t.Building:
			hpw = ItemBarWidth(int32(t.HP), int32(t.MaxHP))
		case t.MaxHP > 0:
			hpw = barWidth(full, t.HP, t.MaxHP)
		default:
			hpw = int(float64(full) * t.Fraction)
		}
		if t.HP > 0 || t.Fraction > 0 {
			hpw = max(hpw, 1) // `if (alive && w < 2) w = 1` keeps a sliver visible
		}
		if !t.Building {
			if t.Icon != "" {
				out.Sprite(LayerHUD, TableTarget, t.Icon, 0, 21)
			}
			out.Sprite(LayerHUD, TableTarget, "SWORD", 0, 104)
			out.Sprite(LayerHUD, TableTarget, "SWORDBG", 46, 114)
			barX := 47
			if hpw > 0 {
				out.SpriteCrop(LayerHUD, TableTarget, "EHPBAR", barX, 114, hpw, 0)
				out.Sprite(LayerHUD, TableTarget, "EHPTIP", barX+hpw, 114)
			}
		} else {
			barX := 67
			if hpw > 0 {
				out.SpriteCrop(LayerHUD, TableTarget, "EHPBAR", barX, 114, hpw, 0)
				out.Sprite(LayerHUD, TableTarget, "EHPTIP", barX+hpw, 114)
			}
			out.Sprite(LayerHUD, TableTarget, "SBASE", 0, 80)
			if t.Icon != "" {
				out.Sprite(LayerHUD, TableTarget, t.Icon, 8, 60)
			}
		}
		out.Text(LayerHUD, FontTarget, t.Name, 8, 130, White)
	}

	p := m.Player
	out.Sprite(LayerHUD, TableMainGame, "PANEL", 0, H-0x6C)
	if p.Portrait != "" {
		out.Sprite(LayerHUD, TableMainGame, p.Portrait, 15, H-0x6C)
	}
	bar := func(name string, y, w int) {
		if w > 0 { // a zero crop would mean "whole sprite" to the list
			out.SpriteCrop(LayerHUD, TableMainGame, name, 0x8D, y, w, 0)
		}
	}
	bar("PHPBAR", H-0x3A, barWidth(spriteW(TableMainGame, "PHPBAR"), p.HP, p.MaxHP))
	bar("PEPBAR", H-0x2A, barWidth(spriteW(TableMainGame, "PEPBAR"), p.EP, p.MaxEP))
	if p.Level != 30 {
		// 0x4A4E60(level-1) / (level): width = barW * (xp - prev) / (next - prev), integer math.
		w := 0
		if span := p.XPNext - p.XPPrev; span > 0 {
			w = spriteW(TableMainGame, "PLVLBAR") * (p.XP - p.XPPrev) / span
		}
		bar("PLVLBAR", H-0x14, w)
	}
	// Numbers (NUM 0x626080, right edge x = 242, white). Labels are "%s/%s" with
	// thousand commas; the level-bar label is "NN%" and absent at level 30.
	out.Num(LayerHUD, FontHUDNumbers, Thousands(p.HP)+"/"+Thousands(p.MaxHP), 0xF2, H-0x3D, White)
	out.Num(LayerHUD, FontHUDNumbers, Thousands(p.EP)+"/"+Thousands(p.MaxEP), 0xF2, H-0x2D, White)
	if p.Level != 30 {
		out.Num(LayerHUD, FontHUDNumbers, strconv.Itoa(XPPercent(p.XP, p.XPPrev, p.XPNext))+"%", 0xF2, H-0x17, White)
	}
	// Boxed counters (BOX 0x626130, centred both ways): A = ranged ammo count
	// (0x68,H-0x18)-(0x7B,H-0xD), B = hero level (0x69,H-0x38)-(0x7B,H-0x2D).
	// The HUD shows neither the armour level nor a potion counter [C i10 Q3/Q4].
	out.BoxText(LayerHUD, FontHUDNumbers, strconv.Itoa(max(p.Ammo, 0)), 0x68, H-0x18, 0x7B, H-0xD, White)
	out.BoxText(LayerHUD, FontHUDGold, strconv.Itoa(p.Level), 0x69, H-0x38, 0x7B, H-0x2D, White)
	if m.RTSBack {
		out.Sprite(LayerHUD, TableMainGame, "BACK", 18, H-0x4D)
	}
	if m.Scenario == 8 && m.Counter != "" {
		out.Text(LayerHUD, FontHUDCounter, m.Counter, 0x337, 0xDC, White)
	}

	// Hero strip: n slots right-aligned into the last n of 8 positions.
	n := min(len(m.Slots), maxHeroSlots)
	shift := W - 800
	for k := 0; k < n; k++ {
		s := m.Slots[k]
		i := maxHeroSlots - n + k
		tint := color.NRGBA{255, 255, 255, 0x80}
		if s.Active {
			tint = White
		}
		x := tbl64C(i) + shift
		// The frame and the HOLD / RESUME button: every non-controlled slot, and
		// every slot in RTS mode (controller mode 4) [C: i37 sec 7].
		if !s.Controlled || m.RTSBack {
			out.SpriteTint(LayerHUD, TableMainGame, "HR_FRAME", x, H-0x5A, tint)
			out.SpriteTint(LayerHUD, TableMainGame, holdSprite(s.OnHold, s.Button), x, H-90, tint)
		}
		// CMBASE and the squad morale pips: team +0x33 != 0 (0x6FBE81) and the
		// signed count byte +2 > 0 (movsbl, jle at 0x6FBE9A), then 0x6FFB40 at
		// 0x6FBEAD. The test sits at slot level, after the HR_FRAME branch
		// (0x6FB024..0x6FB043 skips only to 0x6FB2B6), so the controlled
		// hero's slot draws them too.
		if s.Squad > 0 {
			out.SpriteTint(LayerHUD, TableMainGame, "CMBASE", x-0x31E+800, H-0x19, tint)
			for pip := 0; pip < s.Morale*6/100 && pip < len(tbl6CC); pip++ {
				out.SpriteTint(LayerHUD, TableMainGame, "CMORAL", tbl6CC[pip]+x, H-0xD, tint)
			}
		}
		out.SpriteTint(LayerHUD, TableMainGame, "CPTOP", x, H-100, tint)
		if s.Alert > 0 {
			// DICON (B-780+W, H-140), DSWORD<n> on the same point, CHIT<n> over the
			// frame and MHIT<n> (squad leaders) for n in 1..3 [C i58 Q3].
			if s.AlertIcon {
				out.SpriteTint(LayerHUD, TableMainGame, "DICON", x+20, H-140, tint)
			}
			out.SpriteTint(LayerHUD, TableMainGame, "DSWORD"+strconv.Itoa(s.Alert), x+20, H-140, tint)
			if s.Alert <= 3 {
				out.SpriteTint(LayerHUD, TableMainGame, "CHIT"+strconv.Itoa(s.Alert), x, H-100, tint)
				if s.Squad > 0 { // team count > 0: jle at 0x6FB5F4 / 0x6FBAAF
					out.SpriteTint(LayerHUD, TableMainGame, "MHIT"+strconv.Itoa(s.Alert), x+6, H-21, tint)
				}
			}
		}
		// Slot HP gauge: the right-hand part of CHP, shifted so it grows from the right.
		if s.MaxHP > 0 {
			full := spriteW(TableMainGame, "CHP")
			cur := barWidth(full, s.HP, s.MaxHP)
			if cur > 0 {
				out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: LayerHUD, Table: TableMainGame, Sprite: "CHP",
					X: tbl6AC(i) + shift + (full - cur), Y: H - 0x1D, SrcX: full - cur, CropW: cur, Color: tint})
			}
		}
		if s.Portrait != "" {
			out.SpriteTint(LayerHUD, TableMainGame, s.Portrait, tbl64C(i)+shift, H-0x78, tint)
		}
		// Count box: team +0x33 != 0 and count byte != 0 (je at 0x6FC99D /
		// 0x6FC9B2), so a negative count is boxed too.
		if s.Squad != 0 {
			out.TextBox(LayerHUD, FontHUDGold, strconv.Itoa(s.Squad), tbl6E4(i)+shift, H-0x23, 0x10, AlignCenter, tint)
		}
	}

	// Level-up arrows (0x704260, after the slots): slot x table 0x9DE64C
	// - 729 + W, ARROW1 / 2 / 3 at H - 100 / 92 / 84, white.
	for k := 0; k < n; k++ {
		x := tbl64C(maxHeroSlots-n+k) - 729 + W
		for bit, y := range [3]int{H - 100, H - 0x5C, H - 0x54} {
			if m.Slots[k].Arrows&(1<<bit) != 0 {
				out.Sprite(LayerHUD, TableMainGame, "ARROW"+strconv.Itoa(bit+1), x, y)
			}
		}
	}

	if m.Minimap != nil {
		out.Append(BuildMinimap(a, l, m.Minimap))
	}
	return out
}

// holdSprite is the HOLD_xx / RESUMExx sprite of a slot's button by state [C: i37 sec 7].
func holdSprite(onHold bool, st BtnState) string {
	suffix := [...]string{"OT", "OV", "DW"}[max(0, min(2, int(st)))]
	if onHold {
		return "HOLD_" + suffix
	}
	return "RESUME" + suffix
}

// HoldButtonRect is the click rectangle of slot k's button for n strip heroes
// (0x6FD670): the sprite is 24 x 28 at (slotX - 800 + W, H - 90).
func HoldButtonRect(l Layout, n, k int) Rect {
	i := maxHeroSlots - min(n, maxHeroSlots) + k
	return Rect{tbl64C(i) + l.W - 800, l.H - 90, 24, 28}
}

// HeroPortraitHit is the slot test of the hero-strip picker 0x6FFD90: slot k
// of n (strip order) is hit when the canvas point lies within 36 px (float
// sqrt <= 36.0, 0x9DE900) of its centre (tbl66C(i) - 800 + W, H - 58), with
// i = 8 - n + k and tbl66C = 0x9DE66C = 115 + 92i.
func HeroPortraitHit(l Layout, n, k, x, y int) bool {
	n = min(n, maxHeroSlots)
	if k < 0 || k >= n {
		return false
	}
	i := maxHeroSlots - n + k
	dx, dy := 115+92*i-800+l.W-x, l.H-58-y
	return dx*dx+dy*dy <= 36*36
}
