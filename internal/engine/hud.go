package engine

import (
	"encoding/binary"
	"log/slog"
	"path"
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/format/mapmarker"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/ui"
)

// hudRuntime is the in-mission UI (S11 §7): the HUD, the F1 character card, the
// message log, the dialog box, the ingame-menu pause and the cut-scene wipe,
// all fed from the live play session. It is on by default for windowed play and
// opt-in for headless runs and captures (BootOptions.HUD).
type hudRuntime struct {
	assets   *resources.UIAssets
	renderer *ui.Renderer
	log      *slog.Logger
	e        *Engine

	markers []mapmarker.Marker
	enabled mapmarker.Enabled
	phase   int
	stage   string // INTERFAC tile table stem, e.g. S1L1
	// worldW/worldH are the world_array +0x54/+0x58 floats: the .wor CreateGrid
	// X/Y times 2048 (0x44E8C0, i9 Q2).
	worldW, worldH float32

	levels *entities.LevelTable

	pages     ui.Pages
	userPause bool // the pause key's toggle (SetPaused without a page)
	held      bool // this runtime currently holds the engine pause
	mouseDown bool // previous left-button state, for the press edge

	msgLog     []ui.LogEntry
	logSpread  int
	seenDialog map[int]bool
	seenAttn   map[int]bool

	tw       ui.Typewriter // dialog reveal on the real frame clock
	twDialog int           // dialog id the typewriter is revealing (0 = none)
}

// worldGridUnits is the .wor grid cell in world units: size = CreateGrid << 11.
const worldGridShift = 11

func newHUD(e *Engine, scene *rendering.Scene, mp *missionPreview) (*hudRuntime, error) {
	assets, err := resources.OpenUIAssets(e.FS, resources.QualityHigh)
	if err != nil {
		return nil, err
	}
	h := &hudRuntime{assets: assets, renderer: ui.NewRenderer(scene, assets), log: e.Logger, e: e,
		levels: e.LevelTable(), seenDialog: map[int]bool{}, seenAttn: map[int]bool{}}
	if mp != nil && mp.world != nil && mp.stage != nil {
		if d := mp.world.Def; d != nil {
			h.worldW, h.worldH = float32(d.GridX<<worldGridShift), float32(d.GridY<<worldGridShift)
		}
		name := mp.stage.Node.Name
		if len(name) >= 4 {
			h.stage = strings.ToUpper(name[:4])
		}
		// map\<scenarioN>\<stage>.map; a missing file simply means no markers.
		if b, err := e.FS.ReadFile(path.Join("map", mp.world.MapDir, name+".map")); err == nil {
			if f, err := mapmarker.Parse(b); err == nil {
				h.markers = f.Markers
				h.enabled = mapmarker.NewEnabled(f)
			} else {
				e.Logger.Warn("minimap markers unreadable", "stage", name, "err", err)
			}
		}
	}
	e.UIOwnsEscape = true
	return h, nil
}

func i16At(b []byte, off int) int { return int(int16(binary.LittleEndian.Uint16(b[off:]))) }

// Unit record offsets of the F1 card values [i2 3.1/S].
const (
	offStrength  = 0x155
	offDexterity = 0x157
	offKills     = 0x1B0 // enemy units killed
	offGenerals  = 0x1B2 // enemy generals killed
)

// model fills the HUD model from the controlled hero.
func (h *hudRuntime) model(ps *playSession, dtMs int) *ui.HUDModel {
	m := &ui.HUDModel{Show: true, Scenario: ps.scenario, RTSBack: ps.rts.Active}
	hero := h.hero(ps)
	hx, hy := ps.pos[0], ps.pos[1]
	if hero != nil {
		lvl := max(1, entities.UnitLevel(hero))
		prev, next, _ := h.levels.Bounds(lvl)
		m.Player = ui.PlayerStats{
			Portrait: "Joan1", // [H] "<unit type name>1"; only the heroine is playable here
			HP:       int(hero.HP), MaxHP: int(hero.BaseMaxHP),
			EP: int(hero.Energy), MaxEP: int(hero.MaxEnergy),
			Level: lvl, XP: int(hero.XP), XPPrev: prev, XPNext: next,
			// Items: the quick-use item count (0x497580 over the equipment) is not
			// extracted; "0" is what the original shows without one.
		}
		m.Slots = []ui.HeroSlot{{Portrait: "JOANC1", HP: int(hero.HP), MaxHP: int(hero.BaseMaxHP),
			Morale: int(hero.Morale), Controlled: true, Active: true}}
	}
	h.phase = (h.phase + dtMs*512/1000) % 512
	alpha := uint8(0)
	if h.phase <= 256 {
		alpha = uint8(min(h.phase, 255))
	} else {
		alpha = uint8(-h.phase)
	}
	wx, wy := h.worldW, h.worldH
	if wx == 0 || wy == 0 { // no .wor grid: fall back to the stage size
		wx, wy = ps.mp.stage.Size[0], ps.mp.stage.Size[1]
	}
	mm := &ui.MinimapModel{Stage: h.stage, WorldW: wx, WorldH: wy, HeroX: hx, HeroY: hy, PulseAlpha: alpha}
	for _, mk := range h.markers {
		mm.Markers = append(mm.Markers, ui.MinimapMarker{Name: mk.Name, Icon: mk.Icon, Type: mk.Type,
			X: float32(mk.X), Y: float32(mk.Y), Pulse: mk.Pulsing(), Enabled: h.enabled.Get(mk.Name)})
	}
	mm.Markers = append(mm.Markers, ui.MinimapMarker{Name: "Cursor", Icon: "cursor", Type: 2, X: hx, Y: hy, Enabled: true})
	m.Minimap = mm
	return m
}

func (h *hudRuntime) hero(ps *playSession) *entities.Unit {
	ents := ps.mp.ents
	if ps.mp.script != nil {
		ents = ps.mp.script.ents
	}
	u, _ := ents.Units.Get(ps.recno)
	return u
}

// cardModel fills the F1 character card.
func (h *hudRuntime) cardModel(ps *playSession) *ui.CardModel {
	c := &ui.CardModel{Name: "Joan of Arc", Level: 1, HoverRow: -1, Right: ui.RightInventory}
	if ps.mp.script != nil {
		c.Gold = ps.mp.script.State().Gold
	}
	u := h.hero(ps)
	if u == nil {
		return c
	}
	c.Level = max(1, entities.UnitLevel(u))
	c.XP = int(u.XP)
	c.XPPrev, c.XPNext, _ = h.levels.Bounds(c.Level)
	c.HP, c.MaxHP, c.EP, c.MaxEP = int(u.HP), int(u.BaseMaxHP), int(u.Energy), int(u.MaxEnergy)
	c.Strength, c.Dexterity = i16At(u.Raw[:], offStrength), i16At(u.Raw[:], offDexterity)
	c.Defense, c.Leader = int(u.Defense), int(u.Leadership)
	c.Kills = [4]int{i16At(u.Raw[:], offKills), i16At(u.Raw[:], offGenerals), int(u.CritCount), int(u.CritKills)}
	c.XPPoints, c.ComboPoints = entities.UnitXPPoints(u), entities.UnitComboPoints(u)
	return c
}

// currentDialog is the dialog the box shows: the newest one, until the script
// deletes it; none while the cut scene is skipped (as the caption path did).
func currentDialog(sc *missionScript) *gscript.Dialog {
	if sc == nil {
		return nil
	}
	ws := sc.State()
	if ws.Cut.Skip || len(ws.Dialogs) == 0 {
		return nil
	}
	return &ws.Dialogs[len(ws.Dialogs)-1]
}

// dialogBody drops the "[0014N]" voice-line prefix some texts carry.
func dialogBody(s string) string {
	if len(s) >= 7 && s[0] == '[' && s[6] == ']' {
		return s[7:]
	}
	return s
}

// update runs once per frame on the real dt (also while paused): the dialog
// typewriter and the message-log feed.
func (h *hudRuntime) update(realDtMs int64, sc *missionScript) {
	d := currentDialog(sc)
	switch {
	case d == nil:
		h.twDialog = 0
	case d.ID != h.twDialog:
		h.twDialog = d.ID
		h.tw.Reset()
		h.tw.Advance(realDtMs)
	default:
		h.tw.Advance(realDtMs)
	}
	if sc == nil {
		return
	}
	ws := sc.State()
	for _, dl := range ws.Dialogs {
		if !h.seenDialog[dl.ID] {
			h.seenDialog[dl.ID] = true
			h.post(ui.LogEntry{Portrait: h.portrait(sc, dl), Text: dialogBody(dl.Text)})
		}
	}
	for _, a := range ws.Attention {
		if !h.seenAttn[a.ID] {
			h.seenAttn[a.ID] = true
			h.post(ui.LogEntry{Text: a.Text})
		}
	}
}

// post appends a message to the log (the message_array feed of 0x6E0E40).
func (h *hudRuntime) post(e ui.LogEntry) {
	if e.Text == "" {
		return
	}
	if e.Mission == 0 {
		e.Mission = h.e.missionNumber()
	}
	h.msgLog = append(h.msgLog, e)
}

// PostMessage adds a system or combat message to the message log.
func (h *hudRuntime) PostMessage(text string) { h.post(ui.LogEntry{Text: text}) }

// missionNumber is the campaign step the log groups its entries under.
func (e *Engine) missionNumber() int {
	if e.preview != nil && e.preview.mission != nil && e.preview.mission.world != nil && e.preview.mission.world.Step != nil {
		return e.preview.mission.world.Step.StepNo
	}
	return 0
}

// portrait is the MESSAGE sprite of a dialog's speaker (0x639B40), "" for none.
func (h *hudRuntime) portrait(sc *missionScript, d gscript.Dialog) string {
	u, ok := sc.ents.Units.Get(int32(d.Unit))
	if !ok {
		return ""
	}
	return ui.PortraitFor(unitCode(sc, u), 1) // armour level 1 [S]: the equipped set is not read
}

// input handles one frame's polled input. It returns true when the UI took the
// frame (a page or modal is open), so the world must not see it. Pages are the
// hotkey screens of 0x6F5A70: Esc opens the ingame menu, F1 the character card,
// M the message log; opening any of them pauses the world (SetPaused), the
// pause key toggles the pause alone, and the script's brief, buy and letter
// interfaces close with a click, Enter, Space or Esc (CloseBrief/CloseBuy/CloseLetter).
func (h *hudRuntime) input(in platform.InputSnapshot, sc *missionScript) bool {
	down := in.MouseDown[platform.MouseLeft]
	click := down && !h.mouseDown
	h.mouseDown = down
	pressed := in.IsKeyPressed

	modal := false
	if sc != nil {
		ws := sc.State()
		if ws.Brief.Open || ws.Buy.Open || ws.Letter.Open {
			modal = true
			if click || pressed(platform.KeyEnter) || pressed(platform.KeySpace) || pressed(platform.KeyEscape) {
				ws.CloseBrief()
				ws.CloseBuy()
				ws.CloseLetter()
				modal = ws.Brief.Open || ws.Buy.Open || ws.Letter.Open
			}
		}
	}
	if !modal {
		if pressed(platform.KeyPause) {
			h.userPause = !h.userPause
		}
		if pressed(platform.KeyEscape) {
			if h.pages.Current != ui.PageNone {
				h.pages.Close()
			} else {
				h.pages.Press(ui.PageMenu)
			}
		}
		if pressed(platform.KeyF1) {
			h.pages.Press(ui.PageKey(ui.KeyF1))
		}
		if pressed(platform.KeyM) {
			h.pages.Press(ui.PageKey(ui.KeyM))
		}
		if h.pages.Current == ui.PageLog {
			h.logInput(in, click)
		}
	}
	want := modal || h.userPause || h.pages.Current != ui.PageNone
	if want != h.held {
		h.held = want
		h.e.SetPaused(want)
	}
	return want
}

// logInput is the message-log book's own input: page keys (PageUp/PageDown or
// Left/Right) and clicks on the arrows and BACK.
func (h *hudRuntime) logInput(in platform.InputSnapshot, click bool) {
	last := max(0, (len(ui.PaginateLog(h.msgLog))+1)/2-1)
	if in.IsKeyPressed(platform.KeyPageUp) || in.IsKeyPressed(platform.KeyLeft) {
		h.logSpread--
	}
	if in.IsKeyPressed(platform.KeyPageDown) || in.IsKeyPressed(platform.KeyRight) {
		h.logSpread++
	}
	if click {
		fw, fh := h.e.Window.FramebufferSize()
		if x, y, ok := ui.Default.WindowToCanvas(float32(in.MouseX), float32(in.MouseY), fw, fh, h.e.Rules.WidescreenUI); ok {
			arrow := func(name string, x0 int) bool {
				r, ok := h.assets.Sprite(ui.TableCommon2, name)
				return ok && ui.Rect{X: x0, Y: 652, W: r.Width, H: r.Height}.Contains(x, y)
			}
			switch {
			case ui.LogBackRect.Contains(x, y):
				h.pages.Close()
			case arrow("aw_l_ot", 120):
				h.logSpread--
			case arrow("aw_r_ot", 868):
				h.logSpread++
			}
		}
	}
	h.logSpread = min(max(h.logSpread, 0), last)
}

// draw queues the UI into the scene's UI batch for this frame: HUD (hidden in
// cut scenes), dialog box, the open page or modal, then the cut-scene wipe on top.
func (h *hudRuntime) draw(ps *playSession, sc *missionScript, dtMs int) {
	var ws *gscript.WorldState
	if sc != nil {
		ws = sc.State()
	}
	m := h.model(ps, dtMs)
	m.Show = ws == nil || !ws.Cut.Active
	h.renderer.Draw(ui.BuildHUD(h.assets, ui.Default, m))

	if d := currentDialog(sc); d != nil {
		h.renderer.Draw(ui.BuildDialog(h.assets, ui.Default, &ui.DialogModel{
			Text: dialogBody(d.Text), Shown: h.tw.Shown(), Portrait: h.portrait(sc, *d)}))
	}
	switch h.pages.Current {
	case ui.PageCard:
		h.renderer.Draw(ui.BuildCard(h.assets, ui.Default, h.cardModel(ps)))
	case ui.PageLog:
		h.renderer.Draw(ui.BuildMessageLog(h.assets, ui.Default, ui.PaginateLog(h.msgLog), h.logSpread))
	case ui.PageMenu:
		h.renderer.Draw(ui.BuildNotice(ui.Default, "", h.assets.String("VICT", 5)))
	}
	if ws != nil {
		switch {
		case ws.Brief.Open:
			h.renderer.Draw(ui.BuildNotice(ui.Default, h.assets.String("OBJMENU", 2), h.assets.String("VICT", 5)))
		case ws.Buy.Open:
			h.renderer.Draw(ui.BuildNotice(ui.Default, h.assets.String("BUY", 1), h.assets.String("VICT", 5)))
		case ws.Letter.Open:
			h.renderer.Draw(ui.BuildNotice(ui.Default, "", h.assets.String("VICT", 5)))
		}
		h.renderer.Draw(ui.BuildWipe(ui.Default, wipeModel(ws.Cut.Overlay())))
	}
}

// wipeModel converts the script's cut-scene overlay to the draw model.
func wipeModel(o gscript.BlackOverlay) ui.WipeModel {
	return ui.WipeModel{Visible: o.Visible, Alpha: o.Alpha, Sweep: o.Sweep, Offset: o.Offset, TexW: o.TexW}
}

func (h *hudRuntime) close() {
	if h != nil && h.renderer != nil {
		h.renderer.Close()
	}
}

// cutMoveMs is the length of the cut_scene_move camera track: the last key time
// of Resource/cutscene.cm (15 keys, 0..5200 ms, i9 Q6); the script's default
// when the file or track is missing.
func cutMoveMs(fsys *vfs.FS) int {
	tracks, err := resources.LoadCM(fsys, "Resource/cutscene.cm")
	if err != nil {
		return gscript.DefaultCutMoveMs
	}
	for _, t := range tracks {
		if strings.EqualFold(t.TrackName, "cut_scene_move") && len(t.Keyframes) > 0 {
			return int(t.Keyframes[len(t.Keyframes)-1].FrameTimeMS)
		}
	}
	return gscript.DefaultCutMoveMs
}
