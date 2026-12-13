package ui

import (
	"strconv"
)

// F1 character details (unit_attribute, draw 0x6F6280, ctor 0x6F5FE0, input
// 0x6F7780) [C numbers, S labels: docs/ghidra/i2-map-rts-ui.md sec 3.1/3.2,
// i29]. The left card is always shown; the right panel is the inventory
// (0x6D6740) or the attack-combo page (0x6EF9E0), switched by the single
// toggle button at (246,19).

// Tables of the card.
const (
	TableCard      = "IUNITATT"
	TableInventory = "INVENT"
)

// Fonts [C: i9 Q1.3]. The card's numbers are grid fonts of digits only
// (glyphs '"'..'9'); labels are part of the IUNITATT art.
const (
	FontCardName     = "Goudy_Bold_Gold_24"          // hero name and level number
	FontCardExp      = "18pt dark numbers"           // Experience, Next Level and the troop boxes
	FontCardGold     = "24pt large numbers gold"     // gold amount
	FontCardAttr     = "18pt attribute numbers out"  // HP/EP/STR/DEF/DEX/LDS values
	FontCardAttrOver = "18pt attribute numbers over" // the hovered row
	FontCardPoints   = "18pt light numbers"          // available XP / combo points
	FontCardStack    = "font_verdana_10_gold"        // inventory stack counts
)

// Attribute rows of the card: y of the hit/highlight sprite and the y of the
// value text (numY+8), x = 8 / 262 [C]. Order HP, Energy, Strength, Defense,
// Dexterity, Leadership; all six rows are upgradable (0x6F7780, i29 2.3).
var cardRowY = [6]int{233, 257, 292, 318, 342, 366}
var cardValueY = [6]int{241, 265, 306, 332, 356, 380}
var cardKillY = [4]int{418, 446, 474, 501}

// cardAddY is the y of a row's ADD button: the row record's +0xA short of
// DAT_00A277D8 plus 8 (x = numX 254 + 12 = 266) [C: .data dump].
var cardAddY = [6]int{246, 271, 306, 332, 356, 380}

const cardAddX = 266

// CardUpgradeID maps a card row to the 0x50D640 attribute id: HP 6, Energy 7,
// Strength 1, Defense 3, Dexterity 2, Leadership 5 [C 0x6F7780].
var CardUpgradeID = [6]int{6, 7, 1, 3, 2, 5}

// Card tooltip rects (0x6F6280, after 250 ms still, nothing hovered) and
// their UNITATT title rows (body = row + 1); a hovered row r shows UNITATT
// 2r+1 / 2r+2.
var cardTips = []struct {
	r   irect
	row int
}{
	{irect{73, 126, 168, 137}, 13},
	{irect{73, 150, 168, 161}, 15},
	{irect{24, 546, 221, 556}, 17},
	{irect{24, 566, 221, 576}, 19},
}

// The page toggle (one button, re-created on each switch) [C 0x6F7780].
const (
	CardToggleX, CardToggleY = 246, 19
	cardToggleW, cardToggleH = 44, 44
	cardBlinkMs              = 500
)

// CardToggleRect is the toggle button's hit rectangle.
var CardToggleRect = Rect{CardToggleX, CardToggleY, cardToggleW, cardToggleH}

// CardAddRect is the ADD button of attribute row r.
func CardAddRect(r int) Rect { return Rect{cardAddX, cardAddY[r], 19, 19} }

// CardRowAt is the attribute row whose highligh sprite contains the cursor
// (hit = sprite rect at (x+8,y+8), tested with the cursor minus 8), -1 none.
func CardRowAt(a Assets, mx, my int) int {
	hl, ok := a.Sprite(TableCard, "highligh")
	if !ok {
		return -1
	}
	x, y := mx-8, my-8
	for i, ry := range cardRowY {
		if x >= 8 && x <= 8+hl.Width && y >= ry && y <= ry+hl.Height {
			return i
		}
	}
	return -1
}

// MaxLevel is the level cap (0x1E).
const MaxLevel = 30

// CardRight selects the right-hand panel.
type CardRight int

const (
	RightInventory CardRight = iota
	RightCombo
)

// CardModel is the F1 character card state.
type CardModel struct {
	Name                                 string
	Level, XP, XPPrev, XPNext            int
	Gold                                 int
	HP, MaxHP, EP, MaxEP                 int
	Strength, Defense, Dexterity, Leader int
	// Kills are the four counters of the lower box: Enemy Units Killed, Enemy
	// Generals Killed, Critical Attacks, Critical Kills (unit +0x1B0/0x1B2/0x1B5/0x1B7 [S]).
	Kills                 [4]int
	XPPoints, ComboPoints int // unit +0x12C / +0x12A
	HoverRow              int // 0..5 highlighted attribute row, -1 none
	Right                 CardRight
	Inventory             *InventoryModel
	Combo                 *ComboModel

	// Cursor in canvas pixels, the left button, the real clock and the time
	// the cursor last moved (tooltip delay, card +0x10).
	MouseX, MouseY int
	MouseDown      bool
	NowMs, MovedMs int64
	// ToggleGlow selects the CB_*G art of the toggle (the 500 ms blink of
	// unspent combo points on the inventory page).
	ToggleGlow bool
}

// ToggleGlowAt is the blink phase of the toggle at real time now: the art
// swaps every 500 ms while the inventory page shows and combo points remain
// (DAT_00A4D4D6 has no writer, so it stays clear [S: i56 D39]; card +0x370
// is set: every CB_ / WP_ toggle build passes 1 to +8 of the widget at card
// +0x368 [C i57 row 1]).
func ToggleGlowAt(right CardRight, comboPoints int, openMs, nowMs int64) bool {
	if right != RightInventory || comboPoints == 0 || nowMs < openMs {
		return false
	}
	return ((nowMs-openMs)/cardBlinkMs)%2 == 1
}

// CoinsSprite is the gold pile by amount: coins1 < 2000 <= coins2 < 4000 <=
// coins3 < 6000 <= coins4.
func CoinsSprite(gold int) string {
	switch {
	case gold < 2000:
		return "coins1"
	case gold < 4000:
		return "coins2"
	case gold < 6000:
		return "coins3"
	}
	return "coins4"
}

// BuildCard draws the F1 card and its right panel.
func BuildCard(a Assets, l Layout, m *CardModel) *DrawList {
	out := &DrawList{}
	str := func(i int) string { return a.String("UNITATT", i) }
	out.Sprite(1, TableCard, "BG", 8, 8)
	// Hero name: BOX2 in (0x24,0x1F)-(0x108,0x66); level: BOX (0x1A,0x7B)-(0x44,0xAD).
	out.BoxText(1, FontCardName, m.Name, 0x24, 0x1F, 0x108, 0x66, White)
	out.BoxText(1, FontCardName, strconv.Itoa(m.Level), 0x1A, 0x7B, 0x44, 0xAD, White)
	if m.Level < MaxLevel {
		// EXPBAR at (74,168): same integer formula as the HUD bar.
		if span := m.XPNext - m.XPPrev; span > 0 {
			bar, _ := a.Sprite(TableCard, "EXPBAR")
			if w := bar.Width * (m.XP - m.XPPrev) / span; w > 0 {
				out.SpriteCrop(1, TableCard, "EXPBAR", 74, 168, min(w, bar.Width), 0)
			}
		}
	}
	// The attribute / Experience / Next Level / Available ... captions are part
	// of the IUNITATT BG art; UNITATT 1..20 are the hover tooltip titles/bodies.
	out.Num(1, FontCardExp, strconv.Itoa(m.XP), 0x108, 122, White)
	next := str(21) // "MAX" at the level cap
	if m.Level < MaxLevel {
		next = strconv.Itoa(m.XPNext)
	}
	out.Num(1, FontCardExp, next, 0x108, 143, White)

	out.Sprite(1, TableCard, CoinsSprite(m.Gold), 24, 204)
	out.Num(1, FontCardGold, strconv.Itoa(m.Gold), 0x108, 210, White)

	vals := [6]string{
		strconv.Itoa(m.HP) + "/" + strconv.Itoa(m.MaxHP),
		strconv.Itoa(m.EP) + "/" + strconv.Itoa(m.MaxEP),
		strconv.Itoa(m.Strength), strconv.Itoa(m.Defense), strconv.Itoa(m.Dexterity), strconv.Itoa(m.Leader),
	}
	for i := range vals {
		font := FontCardAttr
		if m.HoverRow == i {
			out.Sprite(1, TableCard, "highligh", 8, cardRowY[i])
			font = FontCardAttrOver
		}
		out.Num(1, font, vals[i], 262, cardValueY[i], White)
	}
	// Troop boxes (216..283, y 418/446/474/501): BOX, centred.
	for i, n := range m.Kills {
		out.TextBox(1, FontCardExp, strconv.Itoa(n), 216, cardKillY[i], 283-216+1, AlignCenter, White)
	}
	out.Num(1, FontCardPoints, strconv.Itoa(m.XPPoints), 0x108, 540, White)
	out.Num(1, FontCardPoints, strconv.Itoa(m.ComboPoints), 0x108, 560, White)

	// The hovered row's ADD button while attribute points remain.
	if m.HoverRow >= 0 && m.HoverRow < len(cardAddY) && m.XPPoints != 0 {
		out.Sprite(1, TableCommonEle, buttonArt("add", CardAddRect(m.HoverRow), m, "ot", "ov", "dw"), cardAddX, cardAddY[m.HoverRow])
	}

	// One page toggle at (246,19): CB_* (go to combos) while the inventory is
	// shown, WP_* on the combo page; the CB art glows (CB_*G) on the blink.
	prefix, glow := "cb", ""
	if m.Right == RightCombo {
		prefix = "wp"
	} else if m.ToggleGlow {
		glow = "g"
	}
	out.Sprite(1, TableCard, buttonArt(prefix, CardToggleRect, m, "ot"+glow, "ov"+glow, "dw"+glow), CardToggleX, CardToggleY)

	if m.Right == RightInventory {
		out.Append(buildInventory(a, l, m.Inventory))
	} else {
		out.Append(BuildCombo(a, m.Combo))
	}
	cardTooltip(out, a, l, m)
	return out
}

// TableCommonEle holds the shared ADD / scroll buttons.
const TableCommonEle = "COMMELE"

// buttonArt picks the out / over / down sprite of a button (0x6211D0).
func buttonArt(prefix string, r Rect, m *CardModel, ot, ov, dw string) string {
	if !r.Contains(float32(m.MouseX), float32(m.MouseY)) {
		return prefix + "_" + ot
	}
	if m.MouseDown {
		return prefix + "_" + dw
	}
	return prefix + "_" + ov
}

// cardTooltip is the attribute help of 0x6F6280: after 250 ms still, the
// hovered row's UNITATT pair, or one of the four caption rects.
func cardTooltip(out *DrawList, a Assets, l Layout, m *CardModel) {
	if m.NowMs-m.MovedMs <= invHeadingWait {
		return
	}
	str := func(i int) string { return a.String("UNITATT", i) }
	if m.HoverRow >= 0 {
		Tooltip(out, a, l, m.MouseX, m.MouseY, str(2*m.HoverRow+1), str(2*m.HoverRow+2))
		return
	}
	for _, t := range cardTips {
		if t.r.in(m.MouseX, m.MouseY) {
			Tooltip(out, a, l, m.MouseX, m.MouseY, str(t.row), str(t.row+1))
			return
		}
	}
}

// Inventory zones of the legacy InvItem sprites (icon origin and grid size
// in 40 px cells) [C: i2 sec 3.2].
type invZone struct {
	IconX, IconY int
	Cols, Rows   int
}

// Zone ids of InvItem.Zone.
const (
	ZoneWeapon   = iota // 4x4 area, two slot icons at (343,52)/(423,52)
	ZoneRange           // 2x4, icon (343,290)
	ZoneAmmo            // 1x4, icon (460,296)
	ZoneEnhancer        // 4x1, icon (343,536)
	ZonePersonal        // 6x8, icon (530 + 40c, 54 + 40r)
	ZoneTroop           // 6x4, icon (530 + 40c, 414 + 40r)
)

var invZones = [...]invZone{
	ZoneWeapon:   {343, 52, 4, 4},
	ZoneRange:    {343, 290, 2, 4},
	ZoneAmmo:     {460, 296, 1, 4},
	ZoneEnhancer: {343, 536, 4, 1},
	ZonePersonal: {530, 54, 6, 8},
	ZoneTroop:    {530, 414, 6, 4},
}

// cellSize is the inventory cell pitch (40 px).
const cellSize = 40

// InvItem is an extra INTERFAC sprite placed in a zone (kept for callers that
// draw fixed art; the live items come from InventoryModel.Data).
type InvItem struct {
	Table, Sprite string
	Zone          int
	Col, Row      int
	Stack         int // >1 draws the count at the cell origin
}

// InventoryModel is the right panel of the card: the unit's equipment
// (Data) and the inventory object's state (State: held item, hover, cursor).
type InventoryModel struct {
	Data  *InvData
	State *InvState
	NowMs int64 // real clock, for the heading tooltip delay
	Items []InvItem
}

func buildInventory(a Assets, l Layout, m *InventoryModel) *DrawList {
	out := &DrawList{}
	out.Sprite(1, TableCard, "panel", 324, 8)
	out.Sprite(1, TableInventory, "inventbg", 340, 32)
	// The zone headings (Weapon, Range Weapon, Enhancers, Personal / Troop
	// Inventory) are part of the INVENTBG art; INVENT 2..11 are their tooltips.
	if m == nil {
		return out
	}
	for _, it := range m.Items {
		if it.Zone < 0 || it.Zone >= len(invZones) {
			continue
		}
		z := invZones[it.Zone]
		x, y := z.IconX+cellSize*it.Col, z.IconY+cellSize*it.Row
		table := it.Table
		if table == "" {
			table = TableInventory
		}
		out.Sprite(2, table, it.Sprite, x, y)
		if it.Stack > 1 {
			out.Text(2, FontCardStack, strconv.Itoa(it.Stack), x+8, y+8, White)
		}
	}
	drawInventory(out, a, l, m)
	return out
}
