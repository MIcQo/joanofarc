package engine

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"time"

	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
)

// The front end (docs/ui-flow-audit.md section 4 tranche 2, docs/ghidra/
// i15-frontend.md): launch -> mode 14 movies -> 1 -> mode 3 main menu -> New
// Campaign + difficulty -> mode 12 loading screen -> mode 9 mission; the
// in-game menu and the game over screen go back through modes 12 / 13 / 3 /
// 15. The mission itself is built by attachMission (stage_preview.go); it is
// re-entrant: closePreview tears the previous one down when mode 9 is left.

const lastMission = 8 // NEXT MISSION on mission 8 raises the good ending [C 0x720CA0]

// frontEnd is the state shared by the front-end modes.
type frontEnd struct {
	e  *Engine
	cv *canvas

	menu    *menuMode
	loading *loadingMode
	credits *creditsMode

	// base are the boot options a mission launched from the menu inherits
	// (headless, HUD, AI, control scheme); the shortcut flags that pick a
	// stage, pose or script are cleared.
	base BootOptions

	// cur is DAT_00A58FA7, the running mission (0 = none).
	cur int
	// difficulty is DAT_00A57FC2 as chosen in the New Campaign sub-menu; until
	// one is chosen the mission reads the profile's CONFIG.DAT value.
	difficulty int
	diffSet    bool

	// The pending mode 12 request: mission, kind (ui.LoadKind*) and, for a
	// load, the save file to apply once the mission is up.
	loadMission int
	loadKind    int
	loadSave    *savecompat.SAVFile

	quit *ui.QuitFadeModel // the quit fade in progress (0x6E4C00), nil = none
	// ending is the slide show in progress over the paused mission, nil = none.
	ending *ui.EndingModel

	cfg *savecompat.ConfigDat // CONFIG.DAT (+0x0A difficulty, options)

	// keys is the key table 0xA48820 (remap_keys.go); remapMods the modifier
	// word of the last options-menu frame (input object +0x152).
	keys      *input.KeyTable
	remapMods uint16

	// optWidgets is the option menu's widget state that outlives an opening
	// (slider hold timers, remap category spinner): the original builds the
	// menu once at start-up (0x73BA80 from 0x46F3A0) and both the main-menu
	// and the in-mission options use it.
	optWidgets ui.OptionWidgets

	// carry is the campaign profile the missions share (carry_over.go).
	carry *carryOver
}

func (e *Engine) registerFrontEnd() {
	fe := &frontEnd{e: e, cv: &canvas{e: e}, carry: newCarryOver()}
	e.fe = fe
	fe.menu = &menuMode{fe: fe}
	fe.loading = &loadingMode{fe: fe}
	fe.credits = &creditsMode{fe: fe}
	e.Modes.Register(ModeMainMenu, fe.menu)
	e.Modes.Register(ModeScenarioLoad, fe.loading)
	e.Modes.Register(ModeCredits, fe.credits)
	// WM_CLOSE (0x4D7EF0) only sets sys+0x151; 0x4E5FC0 then runs the quit to
	// Windows fade (closeGate). No confirm popup exists.
	e.OnCloseRequest = func() {
		// The fade start 0x6E4C00(1) has no mode test and the credits (mode
		// 0xF, 0x6B5900) run inside 0x4E5FC0, so they fade too [C: i56 row 2].
		// Movies and loading fade only if their loops pump 0x4E5FC0, which
		// was not read [S]: they still quit at once.
		switch e.Modes.Current() {
		case ModeMainMenu, ModeMission, ModeCredits:
		default:
			e.QuitRequested = true
		}
	}
	// Mode 13 has no render and no update: its input loads mission+1 and
	// requests mode 12 (0x755D80); kind 2 has no writer, so it is a normal load [C: i37 sec 5].
	e.Modes.Register(ModeNextMissionHop, ModeFuncs{
		OnRender: func(w platform.Window) { w.Clear(0, 0, 0, 1) },
		OnEnter: func(Mode) {
			fe.loadKind = ui.LoadKindNew
			fe.loadSave = nil
			e.Modes.Request(ModeScenarioLoad)
		},
	})
}

func (fe *frontEnd) close() {
	if fe != nil {
		fe.cv.close()
	}
}

// setBase records the boot options launches from the menu inherit.
func (fe *frontEnd) setBase(o BootOptions) {
	o.Stage, o.Pose, o.WalkTo, o.Track, o.CaptureOut, o.MissionScript = "", "", "", "", "", ""
	o.LightStage, o.Actor, o.ActorModel = "", "", ""
	o.AnimMs, o.Mission = 0, 0
	o.Play = true
	fe.base = o
}

func (fe *frontEnd) missionOptions() BootOptions {
	o := fe.base
	o.Mission = fe.loadMission
	return o
}

// ---- canvas: the 2D-only renderer of the screens that have no 3D scene ----

type noAssets struct{}

func (noAssets) Sprite(string, string) (resources.SpriteRow, bool) {
	return resources.SpriteRow{}, false
}
func (noAssets) Font(string) (*resources.UIFont, error) { return nil, errors.New("no assets") }
func (noAssets) String(string, int) string              { return "" }
func (noAssets) Atlas(string) (*image.NRGBA, error)     { return nil, errors.New("no assets") }

// canvas draws ui draw lists over a bare rendering.Scene (its UI batch and
// shaders; no terrain, no actors).
type canvas struct {
	e      *Engine
	assets *resources.UIAssets
	failed bool
	scene  *rendering.Scene
	r      *ui.Renderer
	ramp   rendering.GammaRamp // the screen gamma ramp of this frame
}

// ui returns the asset source (an empty one without game data).
func (c *canvas) ui() ui.Assets {
	if c.assets == nil && !c.failed && c.e.FS != nil {
		a, err := resources.OpenUIAssets(c.e.FS, c.e.textureQuality())
		if err != nil {
			c.failed = true
			c.e.Logger.Warn("front end: interface assets unavailable", "err", err)
		} else {
			c.assets = a
		}
	}
	if c.assets == nil {
		return noAssets{}
	}
	return c.assets
}

// ready creates the scene and the renderer on first use; false when there is no
// game data or no render device (headless without GL).
func (c *canvas) ready() bool {
	if c.r != nil {
		return true
	}
	if _, ok := c.ui().(noAssets); ok {
		return false
	}
	dev := c.e.Window.RenderDevice()
	if dev == nil {
		return false
	}
	c.scene = rendering.NewScene(dev)
	c.r = ui.NewRenderer(c.scene, c.assets)
	return true
}

func (c *canvas) draw(l *ui.DrawList) {
	if c.ready() {
		c.r.Draw(l)
	}
}

func (c *canvas) flush(w platform.Window) {
	if c.r == nil {
		return
	}
	fw, fh := w.FramebufferSize()
	// The CONFIG gamma ramp is on from start-up (0x748B10 -> 0x602CD0) and
	// the video page changes it live (0x74A700), so the front end reads it
	// every frame.
	b, ct, g := c.e.configDat().Gamma()
	c.ramp = rendering.ConfigGammaRamp(b, ct, g)
	c.scene.Ramp = &c.ramp
	if _, err := c.scene.FlushUI(fw, fh, c.e.Rules.WidescreenUI); err != nil {
		c.e.Logger.Warn("front end render failed", "err", err)
	}
}

func (c *canvas) close() {
	if c.r != nil {
		c.r.Close()
		c.r = nil
	}
	if c.scene != nil {
		c.scene.Close()
		c.scene = nil
	}
}

// canvasMouse is the polled mouse position in 1024x768 canvas pixels.
func (e *Engine) canvasMouse(in platform.InputSnapshot) (x, y float32, ok bool) {
	fw, fh := e.Window.FramebufferSize()
	return ui.Default.WindowToCanvas(float32(in.MouseX), float32(in.MouseY), fw, fh, e.Rules.WidescreenUI)
}

// ---- CONFIG.DAT shared by the menu, the options page and the missions ----

// configDat is the profile's options object (CONFIG.DAT): the user save
// directory first, then the install's copy, else the defaults.
func (e *Engine) configDat() *savecompat.ConfigDat {
	fe := e.fe
	if fe.cfg == nil {
		mhz := e.cpuMHz()
		fe.cfg = savecompat.DefaultConfig(mhz)
		var b []byte
		if dir := e.Config.SaveDir; dir != "" {
			b, _ = os.ReadFile(filepath.Join(dir, "CONFIG.DAT"))
		}
		if b == nil && e.FS != nil {
			b, _ = e.FS.ReadFile("CONFIG.DAT")
		}
		if b != nil {
			if c, first := savecompat.LoadConfig(b, mhz); !first {
				fe.cfg = c
			}
		}
	}
	return fe.cfg
}

// cpuMHz is the clock the CONFIG.DAT hardware defaults use (0x45A010):
// [engine] cpu_mhz when set, else the boot measurement of 0x45C040.
func (e *Engine) cpuMHz() float64 {
	if e.Config.CPUMHz > 0 {
		return float64(e.Config.CPUMHz)
	}
	return float64(platform.CPUMHz())
}

// saveConfigDat writes CONFIG.DAT to the user save directory.
func (e *Engine) saveConfigDat() {
	if e.fe.cfg == nil || e.Config.SaveDir == "" {
		return
	}
	if err := os.MkdirAll(e.Config.SaveDir, 0o755); err == nil {
		if err := os.WriteFile(filepath.Join(e.Config.SaveDir, "CONFIG.DAT"), e.fe.cfg.Marshal(), 0o644); err != nil {
			e.Logger.Warn("options not saved", "err", err)
		}
	}
}

// ---- mission start and teardown ----

// resetCarryOver is 0x4C9F00 (clear the profile) / 0x4C9CD0(0) and
// DAT_00A58F95 = 0, run by a new campaign (carry_over.go).
func (fe *frontEnd) resetCarryOver() {
	if fe.carry == nil {
		fe.carry = newCarryOver()
	}
	fe.writeProfileFile() // 0x4C9F00 l.9-12: the current profile is written before it is freed
	fe.carry.reset()
}

// newGame is the New Campaign choice: store the difficulty (DAT_00A57FC2 = CONFIG
// +0x0A), clear the carry-over, load mission 1 through the loading screen.
func (fe *frontEnd) newGame(difficulty int) {
	e := fe.e
	fe.difficulty, fe.diffSet = min(max(difficulty, 0), 3), true
	if e.FS != nil || e.Config.SaveDir != "" {
		e.configDat().Raw[savecompat.ConfigOffDifficulty] = uint8(fe.difficulty)
		e.saveConfigDat()
	}
	fe.resetCarryOver()
	fe.requestLoad(1, ui.LoadKindNew, nil)
}

func (fe *frontEnd) requestLoad(mission, kind int, sf *savecompat.SAVFile) {
	fe.loadMission, fe.loadKind, fe.loadSave = mission, kind, sf
	fe.e.Modes.Request(ModeScenarioLoad)
}

// applySave restores a save into the freshly attached mission.
func (fe *frontEnd) applySave(sf *savecompat.SAVFile) error {
	pv := fe.e.preview
	if pv == nil || pv.hud == nil || pv.mission == nil || pv.mission.script == nil {
		return errors.New("loading a save needs the in-mission UI (HUD) and a mission script")
	}
	s := pv.hud.saveSess(pv.mission.script, pv.play)
	if s == nil {
		return errors.New("no save session")
	}
	if _, err := s.Load(sf); err != nil {
		return err
	}
	pv.hud.autoSaveDone = true // a loaded mission is never auto-saved at its start
	return nil
}

// closePreview tears the running mission down (0x41C780(0)): GPU stage, UI,
// voices, cursor capture, pause and the Esc ownership. The audio runtime and
// the window stay.
func (e *Engine) closePreview() {
	pv := e.preview
	if pv == nil {
		return
	}
	if pv.play != nil && pv.play.cursor != nil {
		pv.play.cursor.SetCursorCaptured(false)
	}
	if pv.play != nil {
		pv.play.shutdownLightning() // 0x68C6C0 on leaving the mission: gamma restored
	}
	if pv.voice != nil {
		pv.voice.close()
	}
	if pv.caption != nil {
		pv.caption.Close()
	}
	pv.hud.close()
	pv.objs.close()
	if pv.play != nil {
		pv.play.nodeScenes.close() // node_scene.go: before the scene goes
	}
	if pv.stage != nil {
		pv.stage.Close()
	}
	e.preview = nil
	e.SetSpeed(1)
	e.UIOwnsEscape = false
	e.Audio.leaveMission() // music, ambience and projectile loops stop (audio_runtime.go)
}

// applyFrontEndDifficulty gives a mission started through the New Campaign
// sub-menu the chosen difficulty (the -play shortcut keeps the profile value).
func (e *Engine) applyFrontEndDifficulty(ps *playSession) {
	if e.fe != nil && e.fe.diffSet && ps.cb != nil {
		ps.cb.SetDifficulty(e.fe.difficulty)
	}
}

// wireFrontEndHooks connects the in-game menu and victory screen actions to
// mode transitions: Restart -> 12, Next Mission -> 13 -> 12, Quit to Menu ->
// the quit fade -> 3.
func (e *Engine) wireFrontEndHooks(h *hudRuntime) {
	fe := e.fe
	if fe == nil {
		return
	}
	h.sc.hooks = screenHooks{
		Restart:  fe.restart,
		QuitMenu: func() { fe.startQuit(ui.QuitToMenu) },
		Next:     fe.nextMission,
	}
}

// restart reloads the running mission. i15 Q8a: load kind 0 (a fresh start);
// mission 6 reloads its autosave through kind 1 [S].
func (fe *frontEnd) restart() {
	cur := fe.cur
	if cur < 1 {
		return
	}
	kind, sf := ui.LoadKindNew, (*savecompat.SAVFile)(nil)
	if cur == 6 {
		if f := fe.autoSave(cur); f != nil {
			kind, sf = ui.LoadKindSave, f
		}
	}
	fe.requestLoad(cur, kind, sf)
}

// errSaveRejected is a save whose header flags byte (slot+2) has bit 0x80.
var errSaveRejected = errors.New("the save is marked as not loadable")

// parseLoadableSAV parses a save for a runtime load and refuses one whose
// header flags byte has bit 0x80 (0x477D80 returns 0 for it) [C g6 Q3.9].
// kLookup is the crew slot count of a unit record's type (save_crew.go): a
// unit of a type with crew slots carries their arrays in section 13.
func parseLoadableSAV(data []byte, kLookup func([]byte) int) (*savecompat.SAVFile, error) {
	sf, err := savecompat.ParseSAV(data, savecompat.ParseOptions{UnitKLookup: kLookup})
	if err != nil {
		return nil, err
	}
	if sf.Header.Flags&0x80 != 0 {
		return nil, errSaveRejected
	}
	return sf, nil
}

func (fe *frontEnd) autoSave(mission int) *savecompat.SAVFile {
	dir := fe.e.Config.SaveDir
	if dir == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(dir, savecompat.AutoSaveFileName("", mission)))
	if err != nil {
		return nil
	}
	sf, err := parseLoadableSAV(b, fe.e.saveKLookup())
	if err != nil || int(sf.Header.MissionNumber) != mission {
		return nil
	}
	return sf
}

// nextMission is NEXT MISSION (0x720CA0): mode 13 -> 12 with mission+1; on the
// last mission the good ending.
func (fe *frontEnd) nextMission() {
	cur := fe.cur
	if cur <= 0 && fe.e.preview != nil && fe.e.preview.play != nil {
		cur = fe.e.preview.play.scenario
	}
	if cur >= lastMission {
		fe.startEnding(0) // 0x720CA0: mission 8 goes to the ending, nothing is stored
		return
	}
	fe.e.storeCarryOver() // 0x51FF00 / 0x4CDBC0 / profile fields, DAT_00A58F95 = 1
	fe.loadMission = cur + 1
	fe.e.Modes.Request(ModeNextMissionHop)
}

// startEnding is 0x6D19E0(type): 0 good ending (NEXT MISSION on mission 8),
// 1 bad ending (script verb show_ending(1)). The slide show (ui.EndingModel)
// runs over the paused mission and ends in the credits (state 16 / the first
// frame of the bad ending's state 15: setter(15)).
func (fe *frontEnd) startEnding(kind int) {
	if fe.ending != nil {
		return
	}
	fe.ending = ui.NewEnding(kind)
	fe.e.SetPaused(true) // the modal pause of 0x6D19E0 (DAT_00A500D2)
}

// tickEnding advances the slide show on the real frame dt and plays its cues;
// at its end the scenario is released and the credits start.
func (fe *frontEnd) tickEnding(dtMS int64) {
	en := fe.ending
	if en == nil {
		return
	}
	en.Advance(dtMS)
	for _, s := range en.DrainSounds() {
		fe.e.Audio.playCode(s)
	}
	if en.Done() {
		fe.ending = nil
		fe.e.SetPaused(false)
		fe.e.Modes.Request(ModeCredits)
	}
}

// startQuit is 0x6E4C00: arg QuitToMenu / QuitToWindows.
func (fe *frontEnd) startQuit(kind int) {
	if fe.quit == nil {
		fe.quit = ui.NewQuitFade(kind)
	}
}

// closeGate is the sys+0x151 tail of 0x4E5FC0 after a window close: every
// frame without a quit fade in progress (0x6E4D30) starts the quit to
// Windows fade 0x6E4C00(1); the world, the mode UI blocks and the music
// director stay stopped meanwhile (CloseConfirm) [C: dq 0x4E5FC0 l.101-135].
// The same tail closes the armory (0x6BA890 -> 0x6BA810, at once) and the F1
// card window (0x430340 -> 0x6F7E90) [C: i56 row 1]; the mission flow does
// that through hudRuntime.quitCloses.
func (fe *frontEnd) closeGate() bool {
	if !fe.e.CloseConfirm {
		return false
	}
	if fe.quit == nil {
		fe.startQuit(ui.QuitToWindows)
	}
	return true
}

// tickQuit runs the fade (0x6E4A20): at its end mode 3 is requested or the
// engine exits.
func (fe *frontEnd) tickQuit(dtMS int64) {
	q := fe.quit
	if q == nil {
		return
	}
	q.Advance(dtMS)
	q.UnloadNow() // 0x41C780(0): the scenario is unloaded by the mode 9 exit
	if !q.Done() {
		return
	}
	fe.quit = nil
	if q.Kind == ui.QuitToMenu {
		fe.e.Modes.Request(ModeMainMenu)
		return
	}
	fe.e.QuitRequested = true // DAT_A50098 = 1
	fe.e.Window.SetShouldClose(true)
}

// ---- mode 3: main menu ----

type menuMode struct {
	fe       *frontEnd
	m        *ui.MainMenuModel
	page     ui.Page // ui.PageNone, PageOptions or PageLoad over the menu
	opt      *ui.OptionsModel
	sl       *ui.SaveLoadModel
	down     bool
	prevOwns bool
}

func (mm *menuMode) Enter(Mode) {
	e := mm.fe.e
	mm.m, mm.page, mm.down = ui.NewMainMenu(), ui.PageNone, false
	mm.fe.quit = nil
	e.ensureAudio()                                    // menu track and UI cues (audio_runtime.go)
	mm.prevOwns, e.UIOwnsEscape = e.UIOwnsEscape, true // Esc backs out of the sub-menu
	if e.FS == nil {
		e.Logger.Info("mode 3 (main menu): no game data directory (-data or JOA_DATA_DIR), nothing to show")
	}
}

func (mm *menuMode) Exit(Mode) { mm.fe.e.UIOwnsEscape = mm.prevOwns }

func (mm *menuMode) Input(in platform.InputSnapshot) {
	fe := mm.fe
	e := fe.e
	down := in.MouseDown[platform.MouseLeft]
	click := in.MouseClicked(platform.MouseLeft, mm.down) // the latch keeps short taps
	mm.down = down
	if mm.m == nil || e.FS == nil || fe.quit != nil {
		return
	}
	mm.devMenuInput(in) // 0x70A370 cheat word and 'S' (dev_console.go)
	a := fe.cv.ui()
	esc := in.IsKeyPressed(platform.KeyEscape)
	x, y, ok := e.canvasMouse(in)
	hit := func(bs []ui.Button) string {
		if !ok {
			return ""
		}
		id, _ := ui.HitButton(bs, x, y)
		if click && id != "" {
			// 0x6218C0: a pressed button whose +0x90 flag is set plays
			// IF_BUTTON_MOUSE_DOWN; the main, options and save menu
			// constructors create every button with the flag 1 (0x621540
			// argument 12) [H: press edge, all hit buttons of the page].
			e.Audio.playCode("IF_BUTTON_MOUSE_DOWN")
		}
		return id
	}
	switch mm.page {
	case ui.PageOptions:
		id := hit(ui.OptionButtons(a, mm.opt))
		mm.opt.Hover = id
		mm.opt.CursorY, mm.opt.HasCursor = y, ok // label highlight band (+0x8B)
		prev, closed := mm.opt.Page, false
		if ui.OptionCapture(mm.opt, e.remapInput(in)) {
			// 0x745B10 with +0x114 >= 0: the frame belongs to the remap capture
		} else if esc {
			closed = ui.OptionEsc(mm.opt)
		} else if click && id != "" {
			closed = ui.OptionClick(a, mm.opt, id, x)
		} else {
			ui.OptionHold(mm.opt, id, x, down, int(e.Frame.RealDTMS)) // 0x760DF0 held slider arrow
		}
		e.Audio.optionPageCues(prev, mm.opt.Page, closed) // audio_runtime.go
		if closed {
			e.saveConfigDat()
			e.applyMipFilter() // +0x96 is read live by 0x5FEC90 (render_config.go)
			mm.closePage()
		}
	case ui.PageLoad:
		id := hit(ui.SaveButtons(a, mm.sl))
		mm.sl.Hover = id
		// Enter commits the delete confirmation (sub-state 1) as in the in-mission page.
		if (esc && ui.SaveEsc(mm.sl)) || (in.IsKeyPressed(platform.KeyEnter) && ui.SaveEnter(mm.sl)) ||
			(click && id != "" && ui.SaveClickAt(mm.sl, id, time.Now().UnixMilli())) {
			e.Audio.playCode("BUTTON_SLIDE_MANY") // the page slides out (0x74DBC0) [H: condition]
			mm.closePage()
		}
	default:
		id := hit(ui.MainMenuButtons(a, mm.m))
		mm.m.Hover = id
		mm.m.Pressed = ""
		if down && id != "" {
			mm.m.Pressed = id // held button: the DW bar sprite
		}
		if esc {
			mm.m.Esc()
		}
		if click && id != "" {
			mm.act(mm.m.Click(id))
		}
	}
}

// closePage returns from the Options / Load page: Joan, the stripe and the
// rows come back through the intro predicates (0x70ACB0).
func (mm *menuMode) closePage() {
	mm.page = ui.PageNone
	mm.m.PageClosed()
}

// act performs a finished choice.
func (mm *menuMode) act(r ui.MainMenuResult) {
	fe := mm.fe
	e := fe.e
	switch r.Action {
	case ui.MMNewGame:
		fe.newGame(r.Difficulty)
	case ui.MMCredits:
		e.Modes.Request(ModeCredits)
	case ui.MMQuit:
		fe.startQuit(ui.QuitToWindows) // no confirm: the fade only [C Q9]
	case ui.MMOptions:
		e.configDat()
		mm.opt = &ui.OptionsModel{Shift: 0, Store: &configStore{c: fe.cfg, mhz: e.cpuMHz()}, Remap: e.remapStore(nil), Widgets: &fe.optWidgets}
		mm.page = ui.PageOptions
	case ui.MMLoad:
		b := &menuSaves{saveDirBackend: newSaveDirBackend(e.Config.SaveDir, e.saveKLookup()), fe: fe}
		mm.sl = ui.NewSaveLoad(false, 0, b)
		mm.page = ui.PageLoad
	}
}

func (mm *menuMode) Update(dtMS int64, _ platform.InputSnapshot) {
	fe := mm.fe
	fe.loadProfileFile() // 0x4C9CD0: once (carry_over.go)
	if fe.closeGate() {
		fe.tickQuit(dtMS) // 0x70ACB0 and 0x4E6FE0 are skipped while sys+0x151 is set
		return
	}
	fe.e.Audio.menuTick(int(dtMS)) // menu track, ambience off, cue slots reaped
	if fe.quit != nil {
		fe.tickQuit(dtMS)
		return
	}
	if mm.m == nil {
		return
	}
	mm.act(mm.m.Advance(dtMS))
	// The cues of 0x70ACB0 / 0x70B94A (no hover sound exists; the button
	// click is IF_BUTTON_MOUSE_DOWN, played from Input).
	if mm.m.SlideInStarted() {
		fe.e.Audio.playCode("MENU_SLIDE_IN")
	}
	for _, c := range mm.m.DrainSounds() {
		fe.e.Audio.playCode(c)
	}
}

func (mm *menuMode) Render(w platform.Window) {
	fe := mm.fe
	w.Clear(0, 0, 0, 1)
	if mm.m == nil || w.RenderDevice() == nil || !fe.cv.ready() {
		return
	}
	a := fe.cv.ui()
	switch mm.page {
	case ui.PageOptions:
		fe.cv.draw(ui.BuildMainMenu(a, ui.Default, mm.m)) // the page opens over the remaining decor
		fe.cv.draw(ui.BuildOptions(a, ui.Default, mm.opt))
	case ui.PageLoad:
		fe.cv.draw(ui.BuildMainMenu(a, ui.Default, mm.m))
		fe.cv.draw(ui.BuildSaveLoad(a, ui.Default, mm.sl))
	default:
		fe.cv.draw(ui.BuildMainMenu(a, ui.Default, mm.m))
	}
	if fe.quit != nil {
		fe.cv.draw(ui.BuildQuitFade(a, ui.Default, fe.quit))
	}
	fe.cv.flush(w)
}

// menuSaves is the Load Game page's backend: choosing a save starts a mode 12
// load (kind 1) of the save's mission instead of restoring into a running one.
type menuSaves struct {
	*saveDirBackend
	fe *frontEnd
}

func (b *menuSaves) Load(i int) error {
	if i < 0 || i >= len(b.files) {
		return errors.New("no such save")
	}
	data, err := os.ReadFile(filepath.Join(b.dir, b.files[i]))
	if err != nil {
		return err
	}
	sf, err := parseLoadableSAV(data, b.kLookup)
	if err != nil {
		return err
	}
	m := int(sf.Header.MissionNumber)
	if m < 1 || m > lastMission {
		return fmt.Errorf("the save belongs to mission %d", m)
	}
	b.fe.requestLoad(m, ui.LoadKindSave, sf)
	return nil
}

// ---- mode 12: scenario loading screen ----

type loadingMode struct {
	fe *frontEnd
	m  *ui.LoadingModel
	// skip drops the next frame's dt: it carries the blocking load time and
	// would jump the 2000 ms fade [PORT].
	skip bool
	// steps is the phase 5 work; one runs per frame so the loading screen
	// keeps drawing (and events keep pumping) between them.
	steps []loadStep
	next  int
}

func (lm *loadingMode) Enter(Mode) {
	fe := lm.fe
	fe.quit = nil
	lm.m = ui.NewLoading(fe.loadMission, fe.loadKind)
	lm.steps, lm.next = fe.loadSteps(), 0
	fe.e.Audio.leaveMission() // game mode 12 stops the music (0x4E6FE0)
	fe.e.UIOwnsEscape = true  // Esc must not quit while loading
	fe.e.SetSpeed(1)
}

func (lm *loadingMode) Exit(next Mode) {
	if next != ModeMission { // the mission keeps the Esc ownership its HUD set
		lm.fe.e.UIOwnsEscape = false
	}
}

func (lm *loadingMode) Update(dtMS int64, _ platform.InputSnapshot) {
	fe := lm.fe
	m := lm.m
	if m == nil {
		return
	}
	if lm.skip {
		lm.skip, dtMS = false, 0
	}
	m.Advance(dtMS)
	if m.NeedsLoad() {
		st := lm.steps[lm.next]
		if err := fe.runStep(st); err != nil {
			fe.e.Logger.Error("mission load failed, back to the main menu", "mission", fe.loadMission, "step", st.name, "err", err)
			fe.cur = 0
			fe.e.Modes.Request(ModeMainMenu)
			return
		}
		lm.next++
		m.Progress = st.pct
		lm.skip = true
		if lm.next >= len(lm.steps) {
			m.Loaded()
		}
	}
	if m.Finished() {
		fe.e.Modes.Request(ModeMission)
	}
}

func (lm *loadingMode) Render(w platform.Window) {
	fe := lm.fe
	w.Clear(0, 0, 0, 1)
	if lm.m == nil || w.RenderDevice() == nil || !fe.cv.ready() {
		return
	}
	fe.cv.draw(ui.BuildLoading(fe.cv.ui(), ui.Default, lm.m))
	fe.cv.flush(w)
}

// ---- mode 15: credits ----

type creditsMode struct {
	fe *frontEnd
	m  *ui.CreditsModel
}

func (cm *creditsMode) Enter(Mode) {
	cm.fe.e.ensureAudio()
	cm.m = ui.NewCredits()
	cm.fe.e.UIOwnsEscape = true // Esc skips the credits
}

func (cm *creditsMode) Exit(Mode) { cm.fe.e.UIOwnsEscape = false }

func (cm *creditsMode) Input(in platform.InputSnapshot) {
	if cm.m != nil && in.IsKeyPressed(platform.KeyEscape) {
		cm.m.Esc()
	}
}

func (cm *creditsMode) Update(dtMS int64, _ platform.InputSnapshot) {
	if cm.fe.closeGate() {
		cm.fe.tickQuit(dtMS) // the credits and the music director stop while sys+0x151 is set
		return
	}
	cm.fe.e.Audio.menuTick(int(dtMS)) // mode 15 plays the menu track (0x4E6FE0)
	if cm.m == nil {
		return
	}
	cm.m.Advance(dtMS)
	if cm.m.Done() {
		cm.fe.e.Modes.Request(ModeMainMenu)
	}
}

func (cm *creditsMode) Render(w platform.Window) {
	fe := cm.fe
	w.Clear(0, 0, 0, 1)
	if cm.m == nil || w.RenderDevice() == nil || !fe.cv.ready() {
		return
	}
	fe.cv.draw(ui.BuildCredits(fe.cv.ui(), ui.Default, cm.m))
	if fe.quit != nil {
		fe.cv.draw(ui.BuildQuitFade(fe.cv.ui(), ui.Default, fe.quit))
	}
	fe.cv.flush(w)
}

// ---- mode 9 extras: game over, ending, quit fade ----

// missionFlow hangs off the running mission (stagePreview.flow).
type missionFlow struct {
	e      *Engine
	pv     *stagePreview
	sc     *missionScript
	over   *ui.GameOverModel
	down   bool
	ending bool
}

func (e *Engine) newMissionFlow(pv *stagePreview, sc *missionScript) *missionFlow {
	return &missionFlow{e: e, pv: pv, sc: sc}
}

func (f *missionFlow) assets() ui.Assets {
	if f.pv.hud != nil {
		return f.pv.hud.assets
	}
	return noAssets{}
}

// update polls the script's game over and ending requests and ticks the
// animations on the real frame dt.
func (f *missionFlow) update(dtMS int64) {
	fe := f.e.fe
	if fe.closeGate() && f.pv.hud != nil {
		f.pv.hud.quitCloses()
	}
	fe.tickQuit(dtMS)
	fe.tickEnding(dtMS)
	if f.over != nil {
		f.over.Advance(dtMS)
	}
	if f.sc == nil {
		return
	}
	ws := f.sc.State()
	if ws.GameOverMsg != "" && f.over == nil {
		// call_gameover_msg (0x65EBD0 -> 0x6B8AF0): the world pauses behind it.
		f.over = ui.NewGameOver(ws.GameOverMsg)
		f.over.Mission = fe.cur
		f.over.Autosave = fe.cur != 6 || fe.autoSave(6) != nil // mission 6 restarts from its autosave only [C: i37 sec 4]
		ws.GameOverMsg = ""
		if f.pv.play != nil {
			f.pv.play.gameOver()
		}
		f.e.SetPaused(true)
	}
	if ws.Ending >= 0 && !f.ending {
		f.ending = true
		kind := ws.Ending
		ws.Ending = -1
		fe.startEnding(kind) // show_ending (0x65FCC0)
	}
}

// input feeds the game over buttons; it reports whether it took the frame.
func (f *missionFlow) input(in platform.InputSnapshot) bool {
	fe := f.e.fe
	down := in.MouseDown[platform.MouseLeft]
	click := in.MouseClicked(platform.MouseLeft, f.down) // the latch keeps short taps
	f.down = down
	if fe.quit != nil || fe.ending != nil {
		return true
	}
	if f.over == nil {
		return false
	}
	if f.pv.play != nil && f.pv.play.cursor != nil {
		f.pv.play.cursor.SetCursorCaptured(false) // 0x6B7160 -> 0x592C30: keep cursor visible on game over
	}
	var id string
	if x, y, ok := f.e.canvasMouse(in); ok {
		id, _ = ui.HitButton(ui.GameOverButtons(f.assets(), ui.Default, f.over), x, y)
	}
	f.over.Hover = id
	if !click || id == "" {
		return true
	}
	switch id {
	case ui.GOIDRestart:
		f.over = nil // 0x6B8CF0: the panel hides before the reload
		fe.restart()
	case ui.GOIDLoad:
		f.over = nil
		if f.pv.hud != nil {
			f.pv.hud.pages.Press(ui.PageLoad)
		}
	case ui.GOIDQuit:
		f.over = nil                // 0x6B7D50 hides the panel, then 0x6E4C00(0)
		fe.startQuit(ui.QuitToMenu) // no confirm [C Q9]
	}
	return true
}

// overlay queues the game over panel and the quit fade over the HUD.
func (f *missionFlow) overlay() {
	h := f.pv.hud
	if h == nil {
		return
	}
	if f.over != nil {
		h.renderer.Draw(ui.BuildGameOver(h.assets, ui.Default, f.over))
	}
	if en := f.e.fe.ending; en != nil {
		h.renderer.Draw(ui.BuildEnding(h.assets, ui.Default, en))
	}
	if q := f.e.fe.quit; q != nil {
		h.renderer.Draw(ui.BuildQuitFade(h.assets, ui.Default, q))
	}
}
