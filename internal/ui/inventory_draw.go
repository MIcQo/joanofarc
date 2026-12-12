package ui

import (
	"image/color"
	"strconv"
	"strings"

	"joanofarc/internal/resources"
)

// Inventory draw (0x6D6740) [C: i29 sec 1.3].

// Tooltip box (0x6B8DB0) [C]: 248 wide, nine-patch HELPBOX des_p_*, title
// box (x+20,y+8)-(x+228,y+40), body from (x+13,y+44), wrap 221, spacing 2.
const (
	TableHelpBox   = "HELPBOX"
	tipW           = 248
	tipWrap        = 221
	tipGap         = 2
	FontTipTitle   = "Goudy12(18) yellow" // [S i9 Q1]
	FontTipBody    = "Goudy12(18) black"
	invTextLayer   = 1
	invHeadingWait = 250 // ms the cursor must rest before a heading tooltip
)

// invHighlight is the drop highlight colour (0x6D6570: white alpha 0x40).
var invHighlight = color.NRGBA{0xFF, 0xFF, 0xFF, 0x40}

// Heading tooltip rects and their INVENT title rows (body = row + 1).
var invHeadings = []struct {
	r   irect
	row int
}{
	{irect{342, 26, 520, 46}, 2},
	{irect{342, 272, 520, 292}, 4},
	{irect{342, 511, 520, 531}, 6},
	{irect{539, 35, 799, 55}, 8},
	{irect{539, 395, 799, 415}, 10},
}

// IconName is the ITEM\<Code> texture of an item (0x6DDF10): the Fierbois
// sword (Name Saint-Catherine-de-Fierbois) uses JOAN_SWORD_LV10, followed by
// "_<d>" when d = len(Code) - len("JOAN_SWORD_LV10") is not 0. fierboisRule
// is false for weapon B, the bow, the ammo and the belt.
func IconName(it ItemInfo, fierboisRule bool) string {
	code := it.Def.Code
	if fierboisRule && strings.EqualFold(it.Def.Raw["name"], fierbois) {
		const base = "JOAN_SWORD_LV10"
		if d := len(code) - len(base); d != 0 {
			return base + "_" + string(rune('0'+d))
		}
		return base
	}
	return code
}

// invIcon draws an item texture at (x, y), 8 px up-left of the hit cell.
// 0x6DDF10 passes every extent of 0x6332B0 as -1, so the whole texture is
// drawn 1:1 at its native size (texture +0x3C/+0x40): the int8x6 item
// textures are padded to powers of two (64x64 for a 1x1 item, 64x256 for a
// 1x4 sword) with the picture in the top-left part, so a 1x1 icon's art
// covers about cell+4..cell+33 [C].
func invIcon(out *DrawList, a Assets, code string, hovered bool, x, y int) {
	name := "item/" + code
	if hovered {
		if img, err := a.Atlas(name + "#M"); err == nil && img != nil {
			name += "#M"
		}
	}
	img, err := a.Atlas(name)
	if err != nil || img == nil {
		return
	}
	b := img.Bounds()
	out.Image(1, name, 0, 0, b.Dx(), b.Dy(), x, y, b.Dx(), b.Dy())
}

// drawInventory emits the item layer of the panel: icons, held item with
// its drop highlights, numbers and tooltips.
func drawInventory(out *DrawList, a Assets, l Layout, m *InventoryModel) {
	d, s := m.Data, m.State
	if d == nil {
		return
	}
	if s == nil {
		s = &InvState{HoverIdx: -1}
	}
	hov := func(zone, idx int) bool {
		return s.HoverID != 0 && s.HoverZone == zone && (idx < 0 || s.HoverIdx == idx)
	}
	slot := func(i, zone, x, y int, fierboisRule bool) {
		e := d.Slots[i]
		if e == nil {
			return
		}
		it, ok := d.Info(e.ID)
		if !ok {
			return
		}
		invIcon(out, a, IconName(it, fierboisRule), hov(zone, -1), x, y)
	}
	slot(InvSlotA, InvZoneWeaponA, 343, 52, true)
	slot(InvSlotB, InvZoneWeaponB, 423, 52, false)
	slot(InvSlotBow, InvZoneBow, 343, 290, false)
	slot(InvSlotAmmo, InvZoneAmmo, 460, 296, false)
	grid := func(zone int, fierboisRule bool) {
		g := gridOf(zone)
		list := *d.list(zone)
		for i := len(list) - 1; i >= 0; i-- { // last index down to the first
			e := list[i]
			it, ok := d.Info(e.ID)
			if !ok {
				continue
			}
			invIcon(out, a, IconName(it, fierboisRule), hov(zone, i), g.X0-8+40*e.Col, g.Y0-8+40*e.Row)
		}
	}
	grid(InvZoneBelt, false)
	grid(InvZoneBag, true)
	grid(InvZoneTroop, true)

	mx, my := s.LastX, s.LastY
	if s.Held.ID != 0 {
		if it, ok := d.Info(s.Held.ID); ok {
			w, h := it.Footprint()
			highlights(out, d, it, mx, my)
			invIcon(out, a, IconName(it, true), false, mx-(w*40)/2, my-(h*40)/2)
		}
	}

	// Numbers (font_verdana_10_gold) after the held icon.
	if e := d.Slots[InvSlotAmmo]; e != nil {
		out.Text(invTextLayer, FontCardStack, strconv.Itoa(e.Count), 468, 304, White)
	}
	lvText := func(it ItemInfo, level int) string {
		return Format(a.String(TableInventory, 1), level-it.Def.MinLevel+1)
	}
	for _, zone := range []int{InvZoneBag, InvZoneTroop} {
		g := gridOf(zone)
		for _, e := range *d.list(zone) {
			it, ok := d.Info(e.ID)
			if !ok {
				continue
			}
			x, y := g.X0+40*e.Col, g.Y0+40*e.Row
			switch {
			case e.Count >= 2 || IsAmmo(it.Type):
				out.Text(invTextLayer, FontCardStack, strconv.Itoa(e.Count), x, y, White)
			case it.Class == ItemClassEnhancer:
				out.Text(invTextLayer, FontCardStack, lvText(it, e.Level), x, y, White)
			}
		}
	}
	for _, e := range d.Belt {
		if it, ok := d.Info(e.ID); ok {
			out.Text(invTextLayer, FontCardStack, lvText(it, e.Level), gridBelt.X0+40*e.Col, gridBelt.Y0+40*e.Row, White)
		}
	}

	// Tooltips: the hovered item at once, the headings after 250 ms still.
	switch {
	case s.HoverID != 0 && s.Held.ID == 0:
		if it, ok := d.Info(s.HoverID); ok {
			Tooltip(out, a, l, mx, my, it.Def.Raw["name"], ItemTooltipBody(a, it, s.HoverLevel))
		}
	case s.Held.ID == 0 && m.NowMs-s.MovedMs > invHeadingWait:
		for _, hd := range invHeadings {
			if hd.r.in(mx, my) {
				Tooltip(out, a, l, mx, my, a.String(TableInventory, hd.row), a.String(TableInventory, hd.row+1))
				break
			}
		}
	}
}

// highlights are the drop targets of the held item (1.3 step 5).
func highlights(out *DrawList, d *InvData, it ItemInfo, mx, my int) {
	fill := func(x1, y1, x2, y2 int) { out.Rect(invTextLayer, x1, y1, x2-x1, y2-y1, invHighlight) }
	if mx > 350 && mx < 512 && my > 59 && my < 221 {
		fill(351, 60, 511, 220)
	}
	if rectBow.in(mx, my) && (it.Type == ItemTypeBow || it.Type == ItemTypeCrossbow) {
		fill(351, 298, 431, 460)
	}
	if rectAmmo.in(mx, my) && IsAmmo(it.Type) {
		fill(468, 304, 508, 464)
	}
	w, h := it.Footprint()
	for _, zone := range []int{InvZoneBag, InvZoneTroop} {
		c, r := TargetCell(zone, w, h, mx, my)
		if c < 0 {
			continue
		}
		if d.Fits(zone, w, h, c, r, -1) || d.SingleOverlap(zone, w, h, c, r) >= 0 {
			g := gridOf(zone)
			fill(g.X0+40*c, g.Y0+40*r, g.X0+40*(c+w), g.Y0+40*(r+h))
		}
	}
	if rectBelt.in(mx, my) && it.Class == ItemClassEnhancer {
		c, r := (mx-gridBelt.X0)/40, (my-gridBelt.Y0)/40
		fill(gridBelt.X0+40*c, gridBelt.Y0+40*r, gridBelt.X0+40*(c+w), gridBelt.Y0+40*(r+h))
	}
}

// ItemDescText is the item's Description (+0x20) expanded at a level with
// [weapon value 0x4A41C0, each secondary effect value, each requirement]
// (0x5A4C30, shared by the tooltip and the armory 0x6BA8B0); "" without one.
func ItemDescText(d resources.ItemDef, level int) string {
	desc := d.Raw["description"]
	if desc == "" {
		return ""
	}
	dl := level - d.MinLevel
	vals := []any{d.WeaponValue(level)}
	for i, e := range d.Effects {
		if i > 0 {
			vals = append(vals, e.Value+e.Inc*dl)
		}
	}
	for _, r := range d.Requirements {
		vals = append(vals, r.Value+r.Inc*dl)
	}
	// item.res writes line breaks as the two characters '\' 'n' [H: 0x5A4C30 expands them].
	return strings.ReplaceAll(Format(desc, vals...), `\n`, "\n")
}

// ItemTooltipBody is the body text of an item tooltip: Description (+0x20)
// expanded with [weapon value 0x4A41C0, each secondary effect value, each
// requirement threshold] at the hover level, then "\n\n" + the use hint
// (INVENT 12 eat, 13 equip, 14 insert cross, 15 view); only the hint (or " ")
// without a description.
func ItemTooltipBody(a Assets, it ItemInfo, level int) string {
	hint := ""
	switch {
	case it.Class == ItemClassPotion:
		hint = a.String(TableInventory, 12)
	case it.Class == ItemClassArmor:
		hint = a.String(TableInventory, 13)
	case it.Class == ItemClassCross:
		hint = a.String(TableInventory, 14)
	case it.Type == ItemTypeLetter:
		hint = a.String(TableInventory, 15)
	}
	body := ItemDescText(it.Def, level)
	if body == "" {
		if hint == "" {
			return " "
		}
		return hint
	}
	if hint != "" {
		body += "\n\n" + hint
	}
	return body
}

// Tooltip is the help box 0x6B8DB0 at the cursor, kept on the canvas.
func Tooltip(out *DrawList, a Assets, l Layout, mx, my int, title, body string) {
	bodyH := 0
	if f, err := a.Font(FontTipBody); err == nil && f != nil {
		n := len(WrapText(f, body, tipWrap))
		bodyH = n*f.LineHeight() + (n-1)*tipGap
	}
	h := bodyH + 60
	x, y := mx, my
	if x+tipW > l.W {
		x = l.W - tipW
	}
	if y+h > l.H {
		y = l.H - h
	}
	// Nine-patch: corners ul 41x41, ur 47x41, bl 41x21, br 47x21; the edges
	// and the centre stretch between them.
	const lw, rw, th, bh = 41, 47, 41, 21
	midW, midH := tipW-lw-rw, max(0, h-th-bh)
	// The stretched pieces sample their INTERFAC.SET source rectangle: des_p_l
	// is the single texel row 68 although its Height says 3, and the two rows
	// below it are transparent, so sampling Width x Height left a see-through
	// band in the left edge [S: 0x633500 samples SrcX1..SrcX2, SrcY1..SrcY2].
	patch := func(name string, px, py, w, hh int) {
		c := Cmd{Kind: CmdSprite, Layer: invTextLayer, Table: TableHelpBox, Sprite: name,
			X: px, Y: py, DstW: w, DstH: hh, Color: White}
		if row, ok := a.Sprite(TableHelpBox, name); ok {
			sw, sh := row.SrcX2-row.SrcX1+1, row.SrcY2-row.SrcY1+1
			if sw > 0 && sh > 0 && (sw < row.Width || sh < row.Height) {
				c.CropW, c.CropH = min(sw, row.Width), min(sh, row.Height)
			}
		}
		out.Cmds = append(out.Cmds, c)
	}
	xs, ws := [3]int{x, x + lw, x + tipW - rw}, [3]int{lw, midW, rw}
	ys, hs := [3]int{y, y + th, y + h - bh}, [3]int{th, midH, bh}
	names := [3][3]string{{"des_p_ul", "des_p_u", "des_p_ur"}, {"des_p_l", "des_p_c", "des_p_r"}, {"des_p_bl", "des_p_b", "des_p_br"}}
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			if ws[c] > 0 && hs[r] > 0 {
				patch(names[r][c], xs[c], ys[r], ws[c], hs[r])
			}
		}
	}
	// Both texts are BOX2 0x626E00 calls with spacing 2 and alignment 2: every
	// line is centred horizontally and the block vertically in its box [C].
	// The body box is (x+13, y+44)-(x+235, y+44+bodyH+3).
	tipBox(out, FontTipTitle, title, x+20, y+8, x+228, y+40)
	tipBox(out, FontTipBody, body, x+13, y+44, x+235, y+44+bodyH+3)
}

// tipBox is BOX2 with the tooltip's spacing: centred lines in an inclusive box.
func tipBox(out *DrawList, font, text string, x1, y1, x2, y2 int) {
	out.TextBoxEx(invTextLayer, font, text, x1, y1, x2-x1+1, AlignCenter, White, tipGap, y2-y1+1)
}
