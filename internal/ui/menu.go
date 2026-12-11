package ui

// In-game menu (Esc, page 1: ingame_menu ctor 0x6F2D70, slide-in 0x6F43E0,
// background 0x6F1940, button draw 0x6F4C40) [C geometry: h5 sec 6
// "ingame_menu" / "in_game_menu_bg"; order of the eight buttons confirmed [C: i37 11.1]
// from the page-request comment of 0x6F3C90 (4 load, 3 save, 6 brief, 7 log)
// followed by the remaining IGAMEMNU strings]. Choosing a page closes the
// menu and opens that page; Restart, Quit To Main Menu and Quit To Windows ask
// for confirmation (IGAMEMNU 10..12, OK / Cancel) first.

// MenuAction is one entry of the menu.
type MenuAction int

const (
	MenuNone MenuAction = iota
	MenuLoad
	MenuSave
	MenuBrief
	MenuLog
	MenuRestart
	MenuOptions
	MenuQuitMenu
	MenuQuitWindows
)

// menuEntries is the top-down order, its IGAMEMNU label and the hotkey page
// whose key name fills the "(%1s)" placeholder.
var menuEntries = [8]struct {
	act   MenuAction
	str   int
	page  Page
	label string
}{
	{MenuLoad, 1, PageLoad, "F8"},
	{MenuSave, 2, PageSave, "F7"},
	{MenuBrief, 3, PageBrief, "F12"},
	{MenuLog, 13, PageLog, "M"},
	{MenuRestart, 4, PageNone, ""},
	{MenuOptions, 5, PageOptions, "F9"},
	{MenuQuitMenu, 6, PageNone, ""},
	{MenuQuitWindows, 7, PageNone, ""},
}

// Geometry [C].
const (
	menuBtnX     = 256
	menuBtnY0    = 114 // resting y of the first button
	menuBtnPitch = 68
	menuBtnW     = 512 // hit (256,y)-(767,y+63)
	menuBtnH     = 64
	menuFrameX   = 292 // FRAME resting (292,110)
	menuFrameY   = 110
	menuBarY     = 712 // LONGBAR rest (0,712); BACK hit (462,712) 100x30
	menuBackX    = 462
	menuBackW    = 100
	menuBackH    = 30
)

// Button ids of the menu.
const (
	MenuBack   = "back"
	MenuOK     = "ok"
	MenuCancel = "cancel"
	menuPrefix = "m"
)

// MenuModel is the menu state.
type MenuModel struct {
	Hover, Pressed string // hovered button id (Pressed: the id held down, "" none)
	// Confirm is the action awaiting OK / Cancel (0 = none).
	Confirm MenuAction
	// Keys maps a page to its key name for the "(%1s)" captions; nil uses the defaults.
	Keys map[Page]string
}

// MenuID is the button id of an action.
func MenuID(a MenuAction) string { return menuPrefix + string(rune('0'+int(a))) }

// MenuActionOf reverses MenuID.
func MenuActionOf(id string) MenuAction {
	if len(id) == 2 && id[0] == menuPrefix[0] && id[1] >= '1' && id[1] <= '8' {
		return MenuAction(id[1] - '0')
	}
	return MenuNone
}

// confirmRect is the confirmation popup: the original is the generic popup, flags 3, auto size, width 456 [C: i32 1.2];
// Go keeps the 404x216 sprite centred on the canvas.
func confirmRect(l Layout) Rect { return Rect{(l.W - 404) / 2, (l.H - 216) / 2, 404, 216} }

// MenuButtons are the hit rectangles in draw order. With a confirmation open
// only its OK and Cancel are active.
func MenuButtons(a Assets, l Layout, m *MenuModel) []Button {
	if m.Confirm != MenuNone {
		r := confirmRect(l)
		return []Button{
			{ID: MenuOK, Rect: Rect{r.X + 60, r.Y + 150, 110, 24}, Label: a.String("IGAMEMNU", 8)},
			{ID: MenuCancel, Rect: Rect{r.X + 234, r.Y + 150, 110, 24}, Label: a.String("IGAMEMNU", 9)},
		}
	}
	var bs []Button
	for i, e := range menuEntries {
		label := a.String("IGAMEMNU", e.str)
		if e.page != PageNone {
			key := e.label
			if m.Keys != nil && m.Keys[e.page] != "" {
				key = m.Keys[e.page]
			}
			label = Format(label, key)
		}
		bs = append(bs, Button{ID: MenuID(e.act), Rect: Rect{menuBtnX, menuBtnY0 + menuBtnPitch*i, menuBtnW, menuBtnH}, Label: label})
	}
	bs = append(bs, Button{ID: MenuBack, Rect: Rect{menuBackX, menuBarY, menuBackW, menuBackH}, Label: a.String("IGAMEMNU", 14)})
	return bs
}

// MenuResult is the outcome of a click.
type MenuResult struct {
	Page    Page       // open this page (the menu closes first)
	Confirm MenuAction // an action to confirm was requested
	Do      MenuAction // a confirmed action to perform (restart / quit)
	Close   bool       // close the menu
}

// MenuClick applies a click on button id.
func MenuClick(m *MenuModel, id string) MenuResult {
	if m.Confirm != MenuNone {
		switch id {
		case MenuOK:
			act := m.Confirm
			m.Confirm = MenuNone
			return MenuResult{Do: act, Close: act == MenuRestart}
		case MenuCancel:
			m.Confirm = MenuNone
		}
		return MenuResult{}
	}
	if id == MenuBack {
		return MenuResult{Close: true}
	}
	switch act := MenuActionOf(id); act {
	case MenuNone:
	case MenuRestart, MenuQuitMenu, MenuQuitWindows:
		m.Confirm = act
		return MenuResult{Confirm: act}
	default:
		for _, e := range menuEntries {
			if e.act == act {
				return MenuResult{Page: e.page, Close: true}
			}
		}
	}
	return MenuResult{}
}

// BuildMenu draws the menu at rest.
func BuildMenu(a Assets, l Layout, m *MenuModel) *DrawList {
	out := &DrawList{}
	// Background (0x6F1940): wood, the four slid-in frames, the sphere ornament
	// and the title bar.
	out.Sprite(1, TableIngameB, "woodtex", 0, 0)
	out.Sprite(1, TableIngameB, "left", 0, 0)
	out.Sprite(1, TableIngameB, "right", 512, 0)
	out.Sprite(1, TableIngameB, "top", 0, 0)
	out.Sprite(1, TableIngameB, "bottom", 0, 704)
	out.Sprite(1, TableIngameB, "sphere", 40, 24)
	out.Sprite(1, TableIngameB, "titlebar", 0, 0)
	out.Sprite(1, TableIngameB, "title", 312, 48)
	out.BoxText(1, FontScreenTitle, a.String("IGAMEMNU", 15), 312, 48, 312+396-1, 48+28-1, White)
	out.Sprite(1, TableCommon2, "frame", menuFrameX, menuFrameY)
	out.Sprite(1, TableCommon2, "longbar", 0, menuBarY)
	for _, b := range MenuButtons(a, l, &MenuModel{Keys: m.Keys}) {
		if b.ID == MenuBack {
			// BACK is a bare text widget (IGAMEMNU 14, 0x6F2D70 tail) on the LONGBAR
			// inside its 100x30 hit rect (462,712)-(561,742): the ctor makes no
			// button sprite for it (only CM_* rows are drawn by 0x6F4C40), so the
			// MBUT sprite (200 wide) must not be drawn here [C].
			out.BoxText(1, FontScreenBlack, b.Label, b.Rect.X, b.Rect.Y, b.Rect.X+b.Rect.W-1, b.Rect.Y+b.Rect.H-1, White)
			continue
		}
		st := "cm" + stateOf(b.ID, m.Hover, m.Pressed == b.ID).suffix()
		out.Sprite(1, TableCommon2, st, b.Rect.X, b.Rect.Y)
		out.BoxText(1, FontScreenBlack, b.Label, b.Rect.X, b.Rect.Y, b.Rect.X+b.Rect.W-1, b.Rect.Y+b.Rect.H-1, White)
	}
	if m.Confirm != MenuNone {
		out.Rect(2, 0, 0, l.W, l.H, dimBack)
		r := confirmRect(l)
		out.Sprite(2, TableCommon, "popup", r.X, r.Y)
		out.TextBoxEx(2, FontScreenBody, confirmText(a, m.Confirm), r.X+24, r.Y+40, r.W-48, AlignCenter, White, 2, 0)
		for _, b := range MenuButtons(a, l, m) {
			out.Sprite(2, TableCommon, "cbut"+stateOf(b.ID, m.Hover, m.Pressed == b.ID).suffix(), b.Rect.X, b.Rect.Y)
			out.BoxText(2, FontPopupButton, b.Label, b.Rect.X, b.Rect.Y, b.Rect.X+b.Rect.W-1, b.Rect.Y+b.Rect.H-1, White)
		}
	}
	return out
}

func confirmText(a Assets, act MenuAction) string {
	if act == MenuRestart {
		return a.String("IGAMEMNU", 12)
	}
	return a.String("IGAMEMNU", 10) + "\n" + a.String("IGAMEMNU", 11)
}
