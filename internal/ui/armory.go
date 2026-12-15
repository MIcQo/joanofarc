package ui

// Armory screen (ctor 0x6B9870, open 0x6BA4B0 -> 0x6BA8B0, input 0x6BB420,
// item set 0x6BBC90) [C: h5 armory rows, i30d 0x6BA8B0, decompile]: shown
// when the controlled hero first acquires a ShowArmoryInterface item (script
// give 0x65C5F0, ground pickup 0x49DA30). Table ARMORY: bg1 / bg2 (0,0),
// frame_bg / frame (28,248), title centred at y 7 with ARMORY 1 between the
// l_arrow / r_arrow, fancybar (156,236) with ARMORY 4 (Goudy12 Bold Black),
// LONGBAR (0,712) and the BACK TO MISSION button ((W-250)/2, 712) 250 x 31.
// Texts (all black): ARMORY 2 at y 64 (Goudy_bold_18), the item name at y 100
// (Goudy_bold_48), the ITEM_DES\<DetailDescriptionFileName> text in
// (52,292)-(459,451) (Goudy_20) and the expanded Description in
// (52,464)-(459,595) (Goudy_18). The 3500 px/s slides are ArmorySlide
// (facslide.go). The two centred lines use the canvas width as their box.
// The 3-D item preview in camera +0x18's viewport (512,192)-(991,671)
// (0x6BA8B0, 0x6BB750, 0x6BBC50) is engine/armory_preview.go.

// Armory table, fonts and button id.
const (
	TableArmory    = "ARMORY"
	FontArmoryHead = "Goudy_bold_18"
	FontArmoryName = "Goudy_bold_48"
	FontArmoryDesc = "Goudy_20"
	FontArmoryEff  = "Goudy_18"
	ArmoryBack     = "armory_back"

	armoryBtnW, armoryBtnH = 250, 31
)

// ArmoryModel is the open armory.
type ArmoryModel struct {
	Name   string // item Name (+0x14)
	Desc   string // ITEM_DES\ file text, " " when none
	Effect string // ItemDescText at the item's level
	Hover  string
	// Slide is the open / close animation; nil draws every widget at rest.
	Slide *ArmorySlide
}

// ArmoryButtons is the BACK TO MISSION button (Esc closes too) at rest.
func ArmoryButtons(a Assets, l Layout) []Button {
	return []Button{{ID: ArmoryBack, Rect: Rect{(l.W - armoryBtnW) / 2, 712, armoryBtnW, armoryBtnH}, Label: a.String("ARMORY", 3)}}
}

// BuildArmory draws the screen.
func BuildArmory(a Assets, l Layout, m *ArmoryModel) *DrawList {
	out := &DrawList{}
	left, bottom, alpha := m.Slide.offsets()
	out.Sprite(3, TableArmory, "bg1", 0, 0)
	out.Sprite(3, TableArmory, "bg2", 0, 0)
	s := len(out.Cmds)
	out.Sprite(3, TableArmory, "frame_bg", 28, 248)
	out.Sprite(3, TableArmory, "frame", 28, 248)
	out.adjust(s, len(out.Cmds), left, 0, alpha)
	s = len(out.Cmds)
	tw, aw := 396, 68
	if r, ok := a.Sprite(TableArmory, "title"); ok {
		tw = r.Width
	}
	if r, ok := a.Sprite(TableArmory, "l_arrow"); ok {
		aw = r.Width
	}
	tx := (l.W - tw) / 2
	out.Sprite(3, TableArmory, "title", tx, 7)
	title := a.String("ARMORY", 1)
	w := 0
	if f, err := a.Font(FontScreenBody); err == nil && f != nil {
		w = MeasureText(f, title)
	}
	x := tx + (tw-w)/2
	out.Text(3, FontScreenBody, title, x, 11, facBlack)
	out.Sprite(3, TableArmory, "l_arrow", x-2-aw, 13)
	out.Sprite(3, TableArmory, "r_arrow", x+2+w, 13)
	out.adjust(s, len(out.Cmds), 0, 0, alpha)
	s = len(out.Cmds)
	out.Sprite(3, TableArmory, "longbar", 0, 712)
	out.adjust(s, len(out.Cmds), bottom, 0, alpha)
	s = len(out.Cmds)
	out.Sprite(3, TableArmory, "fancybar", 156, 236)
	out.BoxText(3, FontScreenBoldBlack, a.String("ARMORY", 4), 156, 236, 355, 271, facBlack)
	out.adjust(s, len(out.Cmds), left, 0, alpha)
	s = len(out.Cmds)
	out.TextBox(3, FontArmoryHead, a.String("ARMORY", 2), 0, 64, l.W, AlignCenter, facBlack)
	out.TextBox(3, FontArmoryName, m.Name, 0, 100, l.W, AlignCenter, facBlack)
	out.adjust(s, len(out.Cmds), 0, 0, alpha)
	s = len(out.Cmds)
	out.TextBoxEx(3, FontArmoryDesc, m.Desc, 52, 292, 459-52, AlignLeft, facBlack, 0, 0)
	out.TextBoxEx(3, FontArmoryEff, m.Effect, 52, 464, 459-52, AlignLeft, facBlack, 0, 0)
	out.adjust(s, len(out.Cmds), left, 0, alpha)
	s = len(out.Cmds)
	for _, b := range ArmoryButtons(a, l) {
		c := White
		if b.ID == m.Hover {
			c = facGrey // [PORT] the hit widget has no sprite, so the port picks a hover tint
		}
		out.BoxText(3, FontScreenBody, b.Label, b.Rect.X, b.Rect.Y, b.Rect.X+b.Rect.W-1, b.Rect.Y+b.Rect.H-1, c)
	}
	out.adjust(s, len(out.Cmds), bottom, 0, alpha)
	return out
}
