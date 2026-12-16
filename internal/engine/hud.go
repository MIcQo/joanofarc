package engine

import (
	"bytes"
	"encoding/binary"
	"log/slog"
	"path"
	"strconv"
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/format/mapmarker"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/rules"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
	"joanofarc/internal/ui/minimap"
	"joanofarc/internal/world"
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
	// edges turns each frame's poll into the page hotkey actions 0x22..0x29
	// of the play session's bindings and scheme (pageKeys).
	edges input.EdgePoll

	// msgLog is the persistent message log: only add_dialog lines and attention
	// pop-ups, de-duplicated by (mission, text) [C i10 Q1a]. sms is the separate,
	// unlogged ticker of pickups / area notices / "Loading map..." (i10 Q1c).
	msgLog ui.MsgLog
	sms    ui.SMSTicker
	// arrowStamp are the level-up arrow stamps of the eight strip positions
	// (HUD +0xD5, level_arrow.go).
	arrowStamp [8]uint32
	// qs is the quick save / quick load interface (quicksave.go).
	qs ui.QuickSave
	// hireRefused is DAT_00A591B5: MESSAGE 2 posts once per game/load.
	hireRefused bool
	banner      ui.LevelBanner // level-up banner (0x6FFED0), game-time driven
	xp          ui.XPOdometer  // +XP odometer (0x6FE520 / 0x6FE660), game-time driven
	bannerPrev  int64
	logSpread   int
	seenDialog  map[int]bool
	seenAttn    map[int]bool
	// scenario is DAT_00A58FA7, the mission the log files its records under
	// (0 = fall back to the campaign step number).
	scenario int

	sc screens // full-screen pages, buy, letter and victory models

	card cardState // F1 card: inventory object, page toggle, combo page (card_inventory.go)

	tw       ui.Typewriter // dialog reveal on the real frame clock
	twDialog int           // dialog id the typewriter is revealing (0 = none)
	// playerCuts enables the player's cut-scene input: dialog lines wait for
	// a click (0x63C1C0) and Esc ends a cut scene (0x6CA5C0). On for a real
	// window; a headless run has no player, so its dialogs keep the
	// deterministic per-character timer and Esc opens the menu [H: port
	// harness rule, not an original one].
	playerCuts bool

	// save binds the running mission to the save code; ps is the play session
	// of the current frame; autoSaveDone latches the mission-start auto-save
	// (taken once per new mission start, never after a load).
	save         *saveSession
	ps           *playSession
	autoSaveDone bool

	// scene is the mission scene the HUD draws on; the options page re-applies
	// the CONFIG shadow level to it live (render_config.go).
	scene *rendering.Scene
}

// saveSess returns the mission's save binding (nil outside a campaign mission).
func (h *hudRuntime) saveSess(sc *missionScript, ps *playSession) *saveSession {
	if h.save != nil || sc == nil {
		return h.save
	}
	var cmd *rules.CommandPoints
	if ps != nil {
		cmd = &ps.cmd
	}
	s, err := newSaveSession(sc, &h.msgLog, cmd)
	if err != nil {
		return nil
	}
	if e := h.e; e != nil {
		s.held = func() int16 { return e.heldSpeed } // sys+0x48 (DAT_00A500D0)
		s.loadSys = e.loadSysSpeed
	}
	if ps != nil && ps.pv != nil {
		s.minute = func() float32 { return ps.pv.minute }
		s.setMinute = func(m float32) { ps.pv.setDayMinute(sc.State(), m) } // daytime.go: snap the light stage
		s.lightRec, s.setLightRec = ps.pv.weatherRecord, ps.pv.restoreWeatherRecord
		s.reseed = func(c [3]float32) ([]*world.Stage, bool) {
			if st := ps.mp.stream; st != nil {
				return st.reseed(c), true
			}
			return nil, false
		}
		s.dropActors = ps.dropAllActors
		s.afterLoad = ps.afterLoad
		if !h.e.Config.DevFlags.NoSavePreviewPict { // no_save_preview_pict.sys skips 0x4731E0
			s.preview = savePreviewFor(h.e, ps.pv)
		}
		s.scheme = configSchemeNumber(ps.scheme) // the live scheme (DAT_00A5B9F8)
		if ps.cam != nil {
			s.camera = func() (input.Pose, bool) { return ps.cam.Pose, true }
		}
		if ps.rts != nil {
			s.rts = func() bool { return ps.rts.Active }
		}
		s.ride, s.setRide = ps.ctlRideView, ps.restoreCtlRide
		s.throwsOut = func() *savecompat.ThrowItemArraySnapshot {
			if ps.cb == nil {
				return nil
			}
			return ps.cb.exportShotSlots()
		}
		s.throwsIn = func(ents *entities.WorldEntities) {
			if ps.cb != nil {
				ps.cb.loadShotSlots(ents)
			}
		}
	}
	h.save = s
	return s
}

// autoSave is the first game frame of a new mission (0x4D48F0 -> 0x472D10).
func (h *hudRuntime) autoSave(sc *missionScript, ps *playSession) {
	if h.autoSaveDone || sc == nil || h.e.Config.SaveDir == "" {
		return
	}
	s := h.saveSess(sc, ps)
	if s == nil || sc.driver.VM.State().Stage < 1 { // wait for the first driver tick (stage value 1)
		return
	}
	h.autoSaveDone = true
	b := newSaveDirBackend(h.e.Config.SaveDir, h.e.saveKLookup())
	b.host = s
	if err := b.AutoSave(s.mission); err != nil {
		h.log.Warn("mission auto-save skipped", "mission", s.mission, "err", err)
	}
}

// worldGridUnits is the .wor grid cell in world units: size = CreateGrid << 11.
const worldGridShift = 11

func newHUD(e *Engine, scene *rendering.Scene, mp *missionPreview) (*hudRuntime, error) {
	assets, err := resources.OpenUIAssets(e.FS, e.textureQuality())
	if err != nil {
		return nil, err
	}
	h := &hudRuntime{assets: assets, renderer: ui.NewRenderer(scene, assets), log: e.Logger, e: e,
		levels: e.LevelTable(), seenDialog: map[int]bool{}, seenAttn: map[int]bool{}, scene: scene}
	if _, headless := e.Window.(*platform.HeadlessWindow); !headless {
		h.playerCuts = true
	}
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
	h.sms.Measure = func(text string) int { // 0x624F00 in the SMS font
		if f, err := h.assets.Font(ui.FontSMS); err == nil && f != nil {
			return ui.MeasureText(f, text)
		}
		return 0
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
	m := &ui.HUDModel{Show: true, Scenario: ps.scenario, RTSBack: ps.rts != nil && ps.rts.Active}
	hero := h.hero(ps)
	hx, hy := ps.pos[0], ps.pos[1]
	if hero != nil {
		lvl := max(1, entities.UnitLevel(hero))
		prev, next, _ := h.levels.Bounds(lvl)
		m.Player = ui.PlayerStats{
			Portrait: h.heroPortrait(ps, hero),
			HP:       int(hero.HP), MaxHP: int(hero.BaseMaxHP),
			EP: int(hero.Energy), MaxEP: int(hero.MaxEnergy),
			Level: lvl, XP: int(hero.XP), XPPrev: prev, XPNext: next,
			Ammo: h.heroAmmo(ps),
		}
		if !m.RTSBack && h.pages.Current == ui.PageNone && ps.mp.script != nil && !ps.cutActive() && hero.HP > 0 && !ps.mp.script.State().Buy.Open {
			view, candidates := ps.interactView()
			if talkTarget(view, candidates) != 0 {
				keys := h.keyTables()
				for i, row := range keys.rows {
					if act, ok := input.ActionOfLabel(row.KeyAction); ok && act == input.ActInteract {
						m.TalkKey = keys.name(ps, i+1)
						break
					}
				}
			}
		}
		m.Slots = h.strip(ps) // rebuilt every frame (0x6FF950, hud_strip.go)
		for k := range m.Slots {
			if sl := &m.Slots[k]; sl.Controlled { // the hit alert follows the played hero
				if n, icon := ps.alert.step(ps.mm.clock, sl.HP, sl.MaxHP); n > 0 {
					sl.Alert, sl.AlertIcon = n, icon // hud_alert.go
				}
			}
		}
	}
	alpha := minimap.PulseAlpha(&h.phase, dtMs) // flag-0 marker pulse
	wx, wy := h.worldW, h.worldH
	if wx == 0 || wy == 0 { // no .wor grid: fall back to the stage size
		wx, wy = ps.mp.stage.Size[0], ps.mp.stage.Size[1]
	}
	mm := &ui.MinimapModel{Stage: h.stage, WorldW: wx, WorldH: wy, HeroX: hx, HeroY: hy, PulseAlpha: alpha}
	for _, mk := range h.markers {
		mm.Markers = append(mm.Markers, ui.MinimapMarker{Name: mk.Name, Icon: mk.Icon, Type: mk.Type,
			X: float32(mk.X), Y: float32(mk.Y), Pulse: mk.Pulsing(), Enabled: h.enabled.Get(mk.Name), Heading: float32(mk.W)})
	}
	// The "Cursor" record (type 2) follows the controlled hero: position and
	// body heading (+0x97 = +0x1A in degrees, written every frame by 0x716010).
	mm.Markers = append(mm.Markers, ui.MinimapMarker{Name: "Cursor", Icon: "cursor", Type: 2, X: hx, Y: hy, Enabled: true,
		Heading: ps.heading})
	if h.assets != nil {
		ps.mm.fill(ps, mm, h.assets) // zoom, fog of war, gold markers, territory pings (minimap_play.go)
	}
	if sc := ps.scriptHost(); sc != nil { // set_minimap_rotation, mod 4
		mm.Rotation = ((sc.State().MinimapRotation % 4) + 4) % 4
	}
	m.Minimap = mm
	m.Target = ps.targetInfo()
	m.Names = ps.overheadNames() // 0x5215F0 name labels (overhead_names.go)
	return m
}

// heroPortrait is the HUD portrait: the unit type's CFileName + "1" (0x6F9B60);
// a missing type falls back to the heroine's JOAN.
func (h *hudRuntime) heroPortrait(ps *playSession, hero *entities.Unit) string {
	name := "JOAN"
	if sc := ps.mp.script; sc != nil && hero != nil {
		id := int(hero.Raw[entities.UnitOffType]) | int(hero.Raw[entities.UnitOffType+1])<<8
		if t, ok := sc.utypes.ByID(id); ok {
			if cf := strings.TrimSpace(t.Def.Raw["cfilename"]); cf != "" && !strings.EqualFold(cf, "none") {
				name = cf
			}
		}
	}
	return ui.HUDPortrait(name)
}

// ammoKey is the script side-state key of a unit's ranged ammo count
// (get_unit_arrow_quantity reads the same value).
func ammoKey(recno int32) string { return "arrows:" + strconv.Itoa(int(recno)) }

// heroAmmo is HUD box A: the remaining ammo of the controlled hero's ranged weapon.
func (h *hudRuntime) heroAmmo(ps *playSession) int {
	if ps.cb != nil {
		if cu := ps.heroCU(); cu != nil {
			return ps.cb.ammoLeft(cu) // the equipped ammo stack, else the script counter
		}
	}
	if sc := ps.mp.script; sc != nil {
		return max(sc.Side().Get(ammoKey(ps.recno)), 0)
	}
	return 0
}

// strip is the hero strip list of the current frame.
func (h *hudRuntime) strip(ps *playSession) []ui.HeroSlot {
	ents, types := ps.mp.ents, (*entities.UnitTypeTable)(nil)
	if sc := ps.mp.script; sc != nil {
		ents, types = sc.ents, sc.utypes
	}
	if ents == nil {
		return nil
	}
	slots, recs := heroStripRecs(ents, types, ps.recno, armourCode(ents, h.cardItems(ps)), func(rec int32) bool { return h.minimapWindow(ps, h.unitPos(ps, rec)) })
	h.levelArrows(ps, ents, slots, recs) // 0x704260 (level_arrow.go)
	return slots
}

// unitPos is the position of unit rec (the hero's own for the controlled one).
func (h *hudRuntime) unitPos(ps *playSession, rec int32) [3]float32 {
	if rec != ps.recno && ps.cb != nil {
		if cu := ps.cb.get(int(rec)); cu != nil {
			return ps.cb.pos(cu)
		}
	}
	return ps.pos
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
	u := h.cardUnit(ps)
	if u == nil {
		return c
	}
	if n := cString(u.Raw[0x3D : 0x3D+0x40]); n != "" {
		c.Name = savecompat.DecodeCP1252([]byte(n))
	}
	c.Level = max(1, entities.UnitLevel(u))
	c.XP = int(u.XP)
	c.XPPrev, c.XPNext, _ = h.levels.Bounds(c.Level)
	c.HP, c.MaxHP, c.EP, c.MaxEP = int(u.HP), int(u.BaseMaxHP), int(u.Energy), int(u.MaxEnergy)
	c.Strength, c.Dexterity = i16At(u.Raw[:], offStrength), i16At(u.Raw[:], offDexterity)
	c.Defense, c.Leader = int(u.Defense), int(u.Leadership)
	c.Kills = [4]int{i16At(u.Raw[:], offKills), i16At(u.Raw[:], offGenerals), int(u.CritCount), int(u.CritKills)}
	c.XPPoints, c.ComboPoints = entities.UnitXPPoints(u), entities.UnitComboPoints(u)
	h.cardFill(ps, u, c)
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
	h.sms.Advance(int(realDtMs))
	h.quickAdvance(realDtMs, sc) // 0x6E3A90, also while paused
	h.levelArrowExpire(sc)       // 0x52C490: LEVELARR ms after the level-up
	h.siegeAdvance(realDtMs)     // 0x721270 -> 0x73B040
	h.cmdrAdvance(realDtMs)      // page 4 preview clip
	h.townAdvance(realDtMs)      // 0x721270 -> 0x738340
	h.briefTextAdvance(realDtMs) // 0x724210: page 1 arrow hold repeat
	h.econAdvance(realDtMs)      // facility / armory slides run on the real clock (the world is paused)
	h.critFire(h.ps)
	h.pickupNotices(h.ps) // food refusal MESSAGE 3 (ground_pickup.go)
	h.hireNotices(h.ps)   // bribe gold refusal MESSAGE 2 (attention_hooks.go)
	h.syncGivenItems()
	gt := h.e.Clock.GameTimeMS
	h.banner.Advance(max(0, gt-h.bannerPrev))
	h.xp.Advance(max(0, gt-h.bannerPrev))
	h.bannerPrev = gt
	d := currentDialog(sc)
	// 0x63B830 (i9 Q5): the reveal only runs while the letterbox gate is open
	// (state 2 and alpha 255); before that the text waits at zero characters.
	gate := sc != nil && sc.State().Cut.Letterbox().DialogGate()
	switch {
	case d == nil:
		h.twDialog = 0
	case d.ID != h.twDialog:
		h.twDialog = d.ID
		h.tw.Reset()
		if gate {
			h.tw.Advance(realDtMs)
		}
	default:
		if gate {
			h.tw.Advance(realDtMs)
		}
	}
	if sc == nil {
		return
	}
	ws := sc.State()
	// With the HUD the dialog waits follow the player (0x63C1C0): a line is
	// done (+0x334) when the typewriter has revealed it (0x63B830), and the
	// script moves on only after a click (dialogInput).
	ws.DialogClickMode = h.playerCuts
	if d != nil && gate && h.tw.Done(len([]rune(dialogBody(d.Text)))) {
		ws.FinishDialog(d.ID)
	}
	applyIcons(h.enabled, ws.Icons)
	if h.sc.victory != nil {
		h.sc.victory.AgeMs += realDtMs
	}
	for _, dl := range ws.Dialogs {
		if !h.seenDialog[dl.ID] {
			h.seenDialog[dl.ID] = true
			h.post(ui.LogDialog, h.portrait(sc, dl), dialogBody(dl.Text))
		}
	}
	for _, a := range ws.Attention {
		if !h.seenAttn[a.ID] {
			h.seenAttn[a.ID] = true
			portrait, text := "", a.Text
			if a.ByUnit { // 0x4AB330: the unit's type -> portrait, its name +0x3D -> "_name:_ " prefix
				portrait, text = h.attentionUnit(sc, a.Unit, text)
			} else if a.Speaker != "" { // 0x4AA3C0: speaker display name -> portrait and "_name:_ " prefix
				portrait = ui.AttentionPortrait(a.Speaker, sc.heroArmour)
				text = ui.AttentionText(a.Speaker, text)
			}
			h.postAttention(a.ID, portrait, text) // the script's pop-up (0x4AD710 / 0x4AD9A0)
		}
	}
	// SMS ticker lines raised by built-ins (give_item_to_unit: SMS 4).
	for _, n := range ws.Notices {
		h.postNotice(n)
	}
	ws.Notices = ws.Notices[:0]
}

// post appends a record to the message log (append 0x4B2D30): dialog lines and
// attention pop-ups only, duplicates of (mission, text) are suppressed.
func (h *hudRuntime) post(kind uint8, portrait, text string) {
	mission := h.scenario
	if mission == 0 {
		mission = h.e.missionNumber()
	}
	h.msgLog.AddAt(uint32(h.e.Clock.GameTimeMS), mission, kind, text, portrait)
}

// postNotice formats a queued notice from its text table and pushes it with
// its 0x6E5700 kind and flag.
func (h *hudRuntime) postNotice(n gscript.SMSNotice) {
	table := n.Table
	if table == "" {
		table = "SMS"
	}
	text := h.assets.String(table, n.Row)
	if n.HasNum {
		text = ui.Format(text, n.Num)
	} else {
		text = ui.Format(text, n.Arg)
	}
	if n.Retext { // 0x6298C0 on the text widget: the shown line changes text
		h.sms.SetHeadText(text)
		return
	}
	kind := n.Kind
	if n.KindFromHead {
		kind = 0
		if h.sms.HeadKind() == 1 { // 0x6E6010
			kind = 1
		}
	}
	h.Notice(text, kind, n.Flag)
}

// Notice queues a line on the unlogged SMS ticker (pickups, map loading; the original never posts "entering/leaving" rows 1/2); kind 1/2 interrupt the line being shown.
func (h *hudRuntime) Notice(text string, kind, flag int) { h.sms.Push(text, kind, flag) }

// attentionMessage posts t_interf MESSAGE row n as an attention pop-up that is
// also logged (kind 1), the producer path of 0x4AD710 for the engine refusals:
// 1 bribe gold, 2 gold from enemy locations, 3 produce for villagers, 4 sword
// socketed (%1s = arg). The conditions live in attention_hooks.go; the socket
// message is posted by cardHost.Socketed (the inventory UI tests the Fierbois
// sword).
func (h *hudRuntime) attentionMessage(n int, arg string) {
	text := h.assets.String("MESSAGE", n)
	if arg != "" {
		text = ui.Format(text, arg)
	}
	h.postAttention(0, "", text)
}

// postAttention is the tail of 0x4AD710 / 0x4AD9A0: the record joins the
// pop-up list (attention.go; a text equal to a live pop-up's is dropped) and
// only then is logged (0x4B2D30, kind 1), M0000 logged as M0009. Without a
// play session there is no pop-up list and the line is only logged.
func (h *hudRuntime) postAttention(id int, portrait, text string) {
	if portrait == "" {
		portrait = "M0000" // no speaker / invalid unit (0x4AA3C0, 0x4AB330)
	}
	if h.ps != nil && !h.ps.attn.push(uint32(h.ps.mm.clock), ui.Default.H, id, portrait, text) {
		return
	}
	h.post(ui.LogAttention, logPortrait(portrait), text)
}

// missionNumber is the campaign step the log groups its entries under.
func (e *Engine) missionNumber() int {
	if e.preview != nil && e.preview.mission != nil && e.preview.mission.world != nil && e.preview.mission.world.Step != nil {
		if n := e.preview.mission.world.Mission; n > 0 {
			return n // the campaign mission (DAT_00A58FA7), not the stage index
		}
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
	return ui.PortraitFor(unitCode(sc, u), sc.heroArmour)
}

// attentionUnit is the record ctor 0x4AB330 for the unit form of
// attention_call_message_2: the MESSAGE sprite by the unit's type name and
// the text prefixed with the unit's name (the C string at +0x3D, 0x40 bytes);
// an invalid recno (0x428B70) gives M0000 and the bare text.
func (h *hudRuntime) attentionUnit(sc *missionScript, rec int, text string) (portrait, out string) {
	u, ok := sc.ents.Units.Get(int32(rec))
	if !ok {
		return ui.AttentionUnitPortrait("", false, nil), ui.AttentionUnitText("", text, false)
	}
	name := u.Raw[0x3D : 0x3D+0x40]
	if i := bytes.IndexByte(name, 0); i >= 0 {
		name = name[:i]
	}
	return ui.AttentionUnitPortrait(unitCode(sc, u), true, sc.heroArmour), ui.AttentionUnitText(savecompat.DecodeCP1252(name), text, true)
}

// heroArmour is the hero lookup of 0x639B40: the type id by name (0x5270B0),
// the highest live recno of that type (0x51FD50) and its armour item code
// (+0x15F -> item +0x10).
func (m *missionScript) heroArmour(hero string) (string, bool) {
	rec := m.highestUnitOfType(hero)
	if rec == 0 {
		return "", false
	}
	if m.items == nil {
		return "", true
	}
	t, _ := m.utypes.ByCode(hero)
	return armourCode(m.ents, m.items)(rec, t), true
}

// input handles one frame's polled input. It returns true when the UI took the
// frame (a page or modal is open), so the world must not see it. Pages are the
// hotkey screens of 0x6F5A70: Esc opens the ingame menu, F1 the character card,
// M the message log; opening any of them pauses the world (SetPaused), the
// pause key toggles the pause alone, and the script's brief, buy and letter
// interfaces close with a click, Enter, Space or Esc (CloseBrief/CloseBuy/CloseLetter).
func (h *hudRuntime) input(in platform.InputSnapshot, sc *missionScript, ps *playSession) bool {
	down := in.MouseDown[platform.MouseLeft]
	click := in.MouseClicked(platform.MouseLeft, h.mouseDown) // the latch keeps short taps
	h.mouseDown = down
	pressed := in.IsKeyPressed
	h.ps = ps
	var bind *input.Bindings
	scheme := input.SchemeFPS
	if ps != nil {
		ps.uiTakenButtons, ps.uiTakenKeys = ps.uiTakenButtons[:0], ps.uiTakenKeys[:0]
		bind, scheme = ps.bindings, ps.scheme
	}
	// The page hotkeys are DEFAULTK actions 0x22..0x29 of the active scheme,
	// polled every frame (also while a page pauses the world).
	act := h.edges.Poll(bind, scheme, in)
	h.autoSave(sc, ps)

	quick := h.quickPopupInput(in, click) // the quick-load confirmation owns its frames
	modal := !quick && h.modalInput(in, click, sc, ps) && h.modalOpen(sc)
	if !modal && !quick {
		if pressed(platform.KeyPause) {
			h.userPause = !h.userPause
		}
		cutEsc := false
		if h.pages.Current == ui.PageNone {
			var took bool
			cutEsc, took = h.dialogInput(in, click, sc)
			if took && ps != nil {
				// The click (or Space / Enter) went to the dialog line; the
				// play input must not also start an attack or jump with it.
				ps.uiTakenButtons = append(ps.uiTakenButtons, platform.MouseLeft)
				ps.uiTakenKeys = append(ps.uiTakenKeys, platform.KeySpace, platform.KeyEnter)
			}
		}
		// With no page open the page keys (0x6F5A70, Esc included) and the
		// quick keys are reached only through 0x42E1A0, behind its gate; an
		// open page calls 0x6F5A70 from its own handler, ungated.
		blocked := h.pages.Current == ui.PageNone && h.hotkeysBlocked(sc, ps)
		wasBrief := h.pages.Current == ui.PageBrief
		if act.IsPressed(input.ActMainMenu) && h.pages.Current == ui.PageNone && !cutEsc && !blocked {
			h.pages.Press(ui.PageMenu)
		}
		// 0x6F7780: with an item on the cursor (0x6DE1D0) the card ignores
		// Esc and every page key.
		locked := h.cardLocked()
		// 0x73D830: while a remap row waits for its key (+0x114 >= 0) the
		// options handler skips the page-key dispatcher 0x6F5A70.
		capturing := h.pages.Current == ui.PageOptions && h.sc.opt != nil && ui.RemapCapturing(h.sc.opt)
		if !locked && !capturing && !blocked {
			h.pageKeys(&act)
		}
		switch h.pages.Current {
		case ui.PageLog:
			if pressed(platform.KeyEscape) {
				h.closePage()
			} else {
				h.logInput(in, click)
			}
		case ui.PageCard:
			if pressed(platform.KeyEscape) && !locked {
				h.closePage()
			} else {
				h.cardInput(in, ps)
			}
		case ui.PageNone:
			h.holdInput(in, click, ps) // HOLD / RESUME strip buttons (hud_hold.go)
			if !blocked {
				h.quickKeys(&act, sc, ps) // F5 / F6 need no menu open (0x42E1A0)
			}
		default:
			h.pageInput(in, click, sc)
		}
		if wasBrief && h.pages.Current != ui.PageBrief {
			// 0x720CA0: Esc on the hub and an accepted page key close the
			// brief through 0x722950 -> 0x721A60(6), whose leave step stops
			// the text page's voice.
			h.briefLeave()
		}
	}
	if h.pages.Current == ui.PageNone {
		h.sc.page = ui.PageNone // the next opening rebuilds the page model (and counts as fresh)
	}
	if h.pages.Current != ui.PageCard {
		h.cardClosed(ps)
	}
	want := modal || h.userPause || h.pages.Current != ui.PageNone || h.qs.Pausing()
	if want && h.ps != nil && h.ps.cursor != nil {
		// Menus, pages and modals need the free, visible OS cursor; the play tick
		// (updateCapture) re-captures it on resume.
		h.ps.cursor.SetCursorCaptured(false)
	}
	if want != h.held {
		h.held = want
		h.e.SetPaused(want)
	}
	return want
}

// hotkeysBlocked is the gate at the head of the hotkey step 0x42E1A0 (dq and
// dis 0x42E1AF-0x42E26F), which returns before the page keys 0x6F5A70 and the
// quick keys when any of these holds:
//
//   - DAT_00A596AB, the byte of set_stop_unit_process_flag (0x65C500);
//   - 0x4301C0(0xA58F90), the cut-scene control lock ctl+0x744, or
//     0x42CED0(0xA5D380), the cut-scene object's active byte +4 (cutActive);
//   - ctl+0x81, a control scheme switch waiting for its enter step: the
//     port's switch is immediate (setScheme), so it is never set;
//   - ctl+0x7C and DAT_00A48CE0: no code sets either (0x432300 only writes
//     DAT_00A48CE0 = 0; no writer of ctl+0x7C in the decompile);
//   - 0x42D160(0xA59A98) the ingame menu's +0x24, 0x4303D0(0xA53CB0) the
//     brief's open byte, 0x4303F0(0xA55AD0) the message log's: an open page,
//     which the caller tests (the gate is asked only with no page open);
//   - DAT_00A48CEF == 2, the training mode no shipped scenario sets.
//
// The quick keys then test 0x42D160, 0x430340 (card +0x6AE), 0x430370 (save
// menu +0x4B05), 0x4303A0 (options +0x122) and 0x4303D0 again: no page open.
// The pause is not in the list: the step runs while the game is paused.
//
// The cut-scene test follows playerCuts, the existing harness rule of that
// field: a headless run has no player to end a cut scene with Esc, so there
// Esc and the page keys keep working during one.
func (h *hudRuntime) hotkeysBlocked(sc *missionScript, ps *playSession) bool {
	if sc != nil && sc.Side().Get("stop_unit_process") != 0 {
		return true
	}
	return h.playerCuts && ps != nil && ps.cutActive()
}

// dialogInput is the in-game part of 0x52F930 before the pages: Esc during
// a cut scene ends it (0x6CA5C0; it reports true so the menu stays shut), then
// the dialog input 0x63C1C0: a left click or a fresh Space / Enter press
// either reveals the current line at once (the typewriter jumps to the end)
// or, when every line is done, lets the dialog wait advance. The original
// ignores 0x63C1C0's result for the pages, so an open page still takes Esc
// and the page keys (with no page open the gate of 0x42E1A0 decides,
// hotkeysBlocked); took reports that the click / Space / Enter went to a dialog line,
// and the caller keeps that press out of the play input so it does not also
// start a hero attack or jump [H: in the original the cut scene's control
// lock (ctl+0x744) covers this; the port also drops the press so a sampler
// latch cannot outlive the cut scene].
func (h *hudRuntime) dialogInput(in platform.InputSnapshot, click bool, sc *missionScript) (cutEsc, took bool) {
	if sc == nil || !h.playerCuts {
		return false, false
	}
	ws := sc.State()
	if in.IsKeyPressed(platform.KeyEscape) && ws.EscapeCut(sc.Clock()) {
		return true, false
	}
	d := currentDialog(sc)
	if d == nil || !(click || in.IsKeyPressed(platform.KeySpace) || in.IsKeyPressed(platform.KeyEnter)) {
		return false, false
	}
	if ws.ClickDialog() && d.ID == h.twDialog {
		h.tw.Reveal(len([]rune(dialogBody(d.Text))))
	}
	return false, true
}

// logInput is the message-log book's own input: page keys (PageUp/PageDown or
// Left/Right) and clicks on the arrows and BACK.
func (h *hudRuntime) logInput(in platform.InputSnapshot, click bool) {
	last := max(0, (len(ui.PaginateLog(h.msgLog.Entries()))+1)/2-1)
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
				h.closePage()
			case arrow("aw_l_ot", 120):
				h.logSpread--
			case arrow("aw_r_ot", 868):
				h.logSpread++
			}
		}
	}
	h.logSpread = min(max(h.logSpread, 0), last)
}

// pageUsesMenuBackdrop reports whether p opens the shared menu backdrop
// (0xA55AD0 / 0x4303F0) or save menu (0x430370), which gates the HUD pass
// (0x6F9B60: HUD, XP odometer 0x6FE660, level banner 0x6FFED0, combo meter
// 0x702740) and kill panel in 0x4D48F0, and gates normal SMS pass 1 in
// 0x6E5140(1).
func pageUsesMenuBackdrop(p ui.Page) bool {
	switch p {
	case ui.PageMenu, ui.PageOptions, ui.PageSave, ui.PageLoad, ui.PageBrief:
		return true
	}
	return false
}

// draw queues the UI into the scene's UI batch for this frame: HUD and its
// layer 5..9 overlays (suppressed during cut scenes and menu-backdrop pages,
// 0x4D48F0 / 0x6E5140), dialog box, the open page (layers 1..3, overlaying any
// HUD widgets), pass-2 SMS / quick-save (layer 1), modal, and cut-scene wipe.
func (h *hudRuntime) draw(ps *playSession, sc *missionScript, dtMs int) {
	if sv := h.subViews(); sv != nil {
		*sv = (*sv)[:0] // the menu cameras are queued again by this frame's pages
	}
	var ws *gscript.WorldState
	if sc != nil {
		ws = sc.State()
	}
	cutActive := ws != nil && ws.Cut.Active
	menuBackdrop := pageUsesMenuBackdrop(h.pages.Current)
	m := h.model(ps, dtMs)
	m.Show = !menuBackdrop && !cutActive
	h.renderer.Draw(ui.BuildHUD(h.assets, ui.Default, m))
	if !menuBackdrop && !h.attentionHidden(ps, sc) { // 0x4D48F0 -> 0x4AE390 -> 0x4D8C10 (attention.go)
		h.renderer.Draw(ui.BuildAttention(h.assets, ui.Default, ps.attn.views()))
	}
	if m.Show && !ps.rts.Active {
		h.renderer.Draw(ui.BuildCrosshair(h.assets, ui.Default, ps.crosshair())) // 0x42A8A0 (bow_aim.go)
	}
	if ps.rts.Active && h.pages.Current == ui.PageNone {
		h.renderer.Draw(ui.BuildRTS(h.assets, ui.Default, h.rtsModel(ps)))
	}
	if !ps.rts.Active && m.Show { // 0x6F9B60 -> 0x6FE660: layer 9, skipped in RTS/cutscene/menu backdrop
		h.renderer.Draw(ui.BuildXPOdometer(h.assets, ui.Default, &h.xp))
	}
	if !ps.rts.Active && m.Show && ps.cb != nil && !ps.cb.dead(int(ps.recno)) { // 0x6F9B60 -> 0x6FFED0: layer 9
		h.renderer.Draw(ui.BuildLevelBanner(h.assets, ui.Default, &h.banner))
	}
	if ps.cb != nil && ps.cb.units[ps.cb.hero] != nil && m.Show { // 0x6F9B60 -> 0x702740: layer 9, needs a valid hero (0x428B70)
		h.renderer.Draw(ui.BuildHitCombo(h.assets, ui.Default, &ps.cb.combo, ps.cb.clock))
	}
	if ps.crit != nil && ps.crit.armed && !ps.rts.Active && m.Show && ps.critSwitchOn() {
		h.renderer.Draw(ui.BuildCriticalStrip(ui.Default, ps.crit.seq, ps.crit.progress)) // 0x45FAE0 input strip
	}
	if ps.crit != nil && ps.crit.killBanner && h.e.Clock.GameTimeMS-ps.crit.banner.Start > ui.CriticalDurationMS {
		// 0x45FAE0 l.423-428: the CK variant ends on the same five timers as
		// CA, counted from the last completion (+0x2F), and clears +0x1B.
		ps.crit.killBanner = false
	}
	if ps.crit != nil && ps.crit.banner.Active && m.Show {
		h.renderer.Draw(ui.BuildCritical(h.assets, ui.Default, &ps.crit.banner, h.e.Clock.GameTimeMS))
	}
	if !menuBackdrop && ws != nil {
		h.renderer.Draw(ui.BuildKillPanel(h.assets, ui.Default, killPanelModel(ws))) // 0x4D48F0 -> 0x6DF180
	}
	smsOK := ws == nil || !ui.SMSSuppressed(cutActive)
	if smsOK && !menuBackdrop && h.sms.HeadKind() != 2 { // 0x6E5140(1): layer 5, gated on DAT_00A55AD0 == 0
		h.renderer.Draw(ui.BuildSMS(h.assets, ui.Default, &h.sms))
	}

	var wm ui.WipeModel
	if ws != nil {
		wm = wipeModel(ws.Cut)
		h.renderer.Draw(ui.BuildLetterbox(ui.Default, wm)) // the bottom bar is the dialog's backdrop
	}
	if d := currentDialog(sc); d != nil {
		lb := ws.Cut.Letterbox() // the dialog only draws with the bars fully on
		h.renderer.Draw(ui.BuildDialog(h.assets, ui.Default, &ui.DialogModel{
			BarState: lb.State, BarAlpha: lb.Alpha, Text: dialogBody(d.Text), Shown: h.tw.Shown(), Portrait: h.portrait(sc, *d)}))
	}
	switch h.pages.Current {
	case ui.PageCard:
		h.renderer.Draw(ui.BuildCard(h.assets, ui.Default, h.cardModel(ps)))
	case ui.PageLog:
		h.renderer.Draw(ui.BuildMessageLog(h.assets, ui.Default, ui.PaginateLog(h.msgLog.Entries()), h.logSpread))
	default:
		h.drawPage(ps)
	}
	if smsOK && h.sms.HeadKind() == 2 { // 0x6E5140(2): layer 1 interrupt notice ("Loading map...")
		h.renderer.Draw(ui.BuildSMS(h.assets, ui.Default, &h.sms))
	}
	h.renderer.Draw(ui.BuildQuickSave(h.assets, ui.Default, &h.qs)) // 0x6E39A0
	if ws != nil {
		h.drawModal(ws, ps)
		wm.Bars = false
		h.renderer.Draw(ui.BuildWipe(ui.Default, wm))
	}
	h.drawDev() // console prompt and debug overlay (debug_overlay.go)
}

// wipeModel converts the script's cut-scene object to the draw model: the
// overlay plus the letterbox bars.
func wipeModel(c gscript.CutScene) ui.WipeModel {
	o, lb := c.Overlay(), c.Letterbox()
	return ui.WipeModel{Visible: o.Visible, Alpha: o.Alpha, Sweep: o.Sweep, Offset: o.Offset, TexW: o.TexW,
		State: o.State, Flip: o.Flip,
		Bars: lb.Active, BarState: lb.State, BarAlpha: lb.Alpha, BarOpaque: lb.Opaque}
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

// subViews is the stage scene's extra camera list (nil without a stage).
func (h *hudRuntime) subViews() *[]rendering.SubView {
	if h.e == nil || h.e.preview == nil || h.e.preview.stage == nil || h.e.preview.stage.Scene == nil {
		return nil
	}
	return &h.e.preview.stage.Scene.SubViews
}

// addSubView queues a menu camera for this frame.
func (h *hudRuntime) addSubView(v rendering.SubView) {
	if sv := h.subViews(); sv != nil {
		*sv = append(*sv, v)
	}
}
