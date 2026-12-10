package ui

import (
	"strconv"
)

// F1 character details (unit_attribute, draw 0x6F6280, ctor 0x6F5FE0)
// [C numbers, S labels: docs/ghidra/i2-map-rts-ui.md sec 3.1/3.2]. The left
// card is always shown; the right panel is the inventory (0x6D6740) or the
// attack-combo page (0x6EF9E0, [U] not extracted), chosen by the CB/WP toggle.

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
// Dexterity, Leadership; rows 2..5 (index 2..5) are upgradable.
var cardRowY = [6]int{233, 257, 292, 318, 342, 366}
var cardValueY = [6]int{241, 265, 306, 332, 356, 380}
var cardKillY = [4]int{418, 446, 474, 501}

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

	// Page toggles at (246,19) [C]; the second button sits right of the first [H].
	cb, wp := "cb_ot", "wp_dw"
	if m.Right == RightCombo {
		cb, wp = "cb_dw", "wp_ot"
	}
	out.Sprite(1, TableCard, cb, 246, 19)
	out.Sprite(1, TableCard, wp, 298, 19)

	if m.Right == RightInventory {
		out.Append(buildInventory(a, m.Inventory))
	}
	return out
}

// Inventory zones: hit-grid origin, icon origin and grid size in 40 px cells
// [C: i2 sec 3.2].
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

// InvItem is one item sprite in a zone, positioned in cell units.
type InvItem struct {
	Table, Sprite string // [U] item icon source (named by itemType+0x10, not in INTERFAC.SET tables we resolve)
	Zone          int
	Col, Row      int
	Stack         int // >1 draws the count at the cell origin
}

// InventoryModel is the right panel of the card.
type InventoryModel struct {
	Items []InvItem
	// Heading is drawn with INVENT strings; Held is the item following the cursor.
	HeldSprite, HeldTable string
	CursorX, CursorY      int
	HeldW, HeldH          int // sprite size for centring (cursor - w*20, cursor - h*20 [C])
}

func buildInventory(a Assets, m *InventoryModel) *DrawList {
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
			out.Text(2, FontCardStack, strconv.Itoa(it.Stack), x, y, White)
		}
	}
	if m.HeldSprite != "" {
		table := m.HeldTable
		if table == "" {
			table = TableInventory
		}
		out.Sprite(3, table, m.HeldSprite, m.CursorX-m.HeldW*20, m.CursorY-m.HeldH*20)
	}
	return out
}
