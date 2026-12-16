package engine

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
	"joanofarc/internal/world"
)

// playSession is VS1 "walk the stage": the -actor hero driven by the player
// through the DEFAULTK bindings, the follow camera, F2 RTS mode with
// selection and path-found move orders, and optional .cm track playback.
type playSession struct {
	// devHand is the JOA_HAND developer override (particles_dev.go).
	devHand *devHandArrow

	pv *stagePreview
	mp *missionPreview
	// nodeScenes are the loaded neighbour nodes drawn with the stage in
	// play (node_scene.go); nil without a node stream.
	nodeScenes *nodeScenes
	// parked are the hidden units' simulation states by recno
	// (node_stream.go parkActor / unpark).
	parked map[int32]*parkedUnit
	hero   *actorPreview
	recno  int32
	scheme input.Scheme

	bindings *input.Bindings
	sampler  *input.Sampler
	// inputCfg is the shared CONFIG.DAT options object the input options come
	// from (input_options.go); schemeFromCfg is true when the scheme follows
	// its +0x6B (no -scheme / joa.toml override), padCheck while the J
	// scheme's no-joystick fallback waits for the first poll.
	inputCfg      *savecompat.ConfigDat
	schemeFromCfg bool
	padCheck      bool
	// uiTakenButtons and uiTakenKeys are this frame's presses the HUD took
	// (hudRuntime.dialogInput); feed drops them from the play input.
	uiTakenButtons []platform.MouseButton
	uiTakenKeys    []platform.Key
	cam            *input.Camera
	cutCam         *cutCamera              // script cut-scene camera blend, nil when cut or idle
	stageCam       []resources.CameraTrack // the stage .cm tracks (start_cut_scene_camera)
	tracks         *world.TrackSet         // the stage .trk unit tracks (unit_tracks.go)
	cutTpl         *resources.CameraTrack  // Resource/cutscene.cm cut_scene_move template (nil: moves cut at once)
	cutSaved       input.Pose              // gameplay camera pose when the cut scene took the camera (slot +0x30)
	cutSavedOK     bool
	cutSlot        input.CameraMode // camera mode active when the cut scene took the camera (slot +0x30, 0x6CB9E0)
	rts            *input.RTS
	crit           *criticalStrip // CRITICAL combo strip (critical_play.go)
	// rtsUnits, rtsPick and rtsCur are the last RTS frame's projected units, pick
	// and cursor (window pixels) for the order-cursor overlay.
	rtsUnits     []input.ScreenUnit
	rtsPick      input.Pick
	rtsCX, rtsCY float32

	pos     [3]float32 // stage-local feet position
	heading float32

	anims    map[string]*animation.Action
	current  *animation.Action
	queued   byte                 // accepted combo press ('A' light, 'B' heavy) waiting for END_TIME; 0 = none
	combo    string               // combo string of the attack chain in progress (max 6 letters)
	actions  *animation.ActionSet // hero action table the next combo row is looked up in
	rootClip bool                 // the playing attack clip carries root motion applied to the body (0x417F20)
	oneShot  bool                 // an attack is playing; return to locomotion when it ends

	mouseDown bool
	cursor    platform.CursorCapturer // nil when the window cannot capture
	focused   func() bool
	fbW, fbH  int

	// Orders counts RTS orders issued (by task id), for tests and logging.
	Orders map[int]int
	// Ticks counts simulation steps (frames) processed.
	Ticks int

	// scenario is the scenario index (DAT_00A58FA7); RTS needs >= 5 unless
	// rtsAllow (ctl+0x79) is set. The -actor walk preview allows it.
	scenario int
	rtsAllow bool

	// ai runs the native unit AI for the population (nil with -no-ai).
	ai *aiRuntime
	// cb resolves combat (M9): hits, HP, knock-down, death, arrows.
	cb *combatSim
	// audio is the M10 sound runtime (nil = silent).
	audio *AudioRuntime
	// silent are the device-less music / ambience directors (audio_play.go).
	silent *silentDirectors
	// camWorld is the camera collision geometry (camera_collide.go).
	camWorld *cameraWorld
	// glows are the static object glows (glow_play.go).
	glows *glowSet
	// terrOrder caches territoryOrderOf for the audio place query (the
	// mission's territory list does not change during play).
	terrOrder []resources.TerritoryDef
	// cmd are the command points: +XP of the controlled hero, capped at MAX_COM.
	cmd rules.CommandPoints
	// body is the hero's vertical state (physics.Body, metres) over the nav
	// ground height.
	body physics.Body
	// ClipEffects are the AM2 effects scheduled by the hero's last clip start
	// (recorded only: pscript emitters are not rendered).
	ClipEffects []animation.ScheduledEffect

	// Hero action state (hero_actions.go): the bow range mode, the forward
	// double-tap clock that arms the rush chord, and the airborne time.
	bow       heroBow
	fwdEdgeAt uint32              // ctl+0x86: clock of the last keyboard-event frame
	tapKey    input.Action        // ctl+0x82: first edge-pressed of keys 4..7 on that frame (0 none)
	dodgeTap  int                 // this frame's completed double tap 5..7 (0x430480 local_60), 0 none
	flick     input.FlickDetector // J stick double flick (0x432D30): ctl+0x82/+0x86/+0x8A for the pad
	rushUntil uint32
	airMs     int
	// jumpPhase is U+0x213 == 1: only a hero jump sets it, and the port has no
	// hero jump yet, so a knock hop does not count as airborne.
	jumpPhase bool
	jump      heroJump
	// SwitchRequests counts 0x432300 calls; SwitchTarget is the last resolved
	// hero unit and rebind (nil: not implemented) rebinds the live controller.
	SwitchRequests int
	SwitchTarget   int
	rebind         func(rec int)
	onMap          func(p [3]float32) bool // 0x717A90 (hudRuntime.minimapWindow); nil: true
	bodyStepped    bool                    // locomote stepped the vertical body this tick
	navZ           float32                 // ground height under the hero for navmesh queries (navPos)
	over           bool                    // game over interface shown (+0x9EC)
	target         hudTarget               // HUD target panel state (hud_target.go)
	alert          hudAlert                // hero-strip hit alert (hud_alert.go)
	mm             minimapState            // minimap zoom, fog and territory pings (minimap_play.go)
	shot           screenCapture           // action 0x37 capture queued for the next frame (screen_capture.go)

	// switchRTS: the switch runs inside the RTS exit 0x4404C0, where ctl[4]
	// is still 4, so 0x432300 takes its RTS branch (rebindState).
	switchRTS bool

	// drift/moveAngle carry this tick's K/J camera-drift request to cam.Update.
	drift     bool
	moveAngle float32

	ride rideState // mounted hero movement (ride_play.go)
	// ctlMounted is the controller's MOUNTED flag ctl+0xC4 (ride_fps.go);
	// rideCtl holds ctl+0xC9 / ctl+0xC5 and this tick's mounted FPS call.
	ctlMounted bool
	rideCtl    rideCtl
	// overhead holds the F11 flags of the overhead bars / names (0xA48CC0
	// +0x23/+0x27/+0x2B, on at every mission start; overhead_bars.go).
	overhead overheadFlags
	climb    climbState      // ladder climbing (ladder_play.go)
	mstats   mountStats      // mount / dismount counters (mount_play.go)
	pick     pickupState     // ground pick-up scan (ground_pickup.go)
	attn     attentionStack  // attention pop-ups (nits.go)
	auto     autoTargetState // melee auto-target (auto_target.go)
	// lightning is the rain thunder-bolt state (render_lightning.go); nil
	// when GAMEPLAY.RES could not be read.
	lightning *lightningRT
}

var heroAnimKeys = map[string]animation.ActionKey{
	"IDLE":  {Position: "STAND", Movement: "IDLE"},
	"RUN":   {Position: "STAND", Movement: "RUN"},
	"WALK":  {Position: "STAND", Movement: "WALK"},
	"BACK":  {Position: "STAND", Movement: "MOVE_B"},
	"LEFT":  {Position: "STAND", Movement: "MOVE_L"},
	"RIGHT": {Position: "STAND", Movement: "MOVE_R"},
	"FL":    {Position: "STAND", Movement: "MOVE_FL"},
	"FR":    {Position: "STAND", Movement: "MOVE_FR"},
	"BL":    {Position: "STAND", Movement: "MOVE_BL"},
	"BR":    {Position: "STAND", Movement: "MOVE_BR"},
	"GUARD": {Position: "STAND", Movement: "GUARD1"},
	"LIGHT": {Position: "STAND", Movement: "ATTACK", Combo: "A"},
	"HEAVY": {Position: "STAND", Movement: "ATTACK", Combo: "B"},
}

func (e *Engine) startPlay(pv *stagePreview, opts BootOptions) (*playSession, error) {
	if pv.mission == nil || pv.actor == nil {
		return nil, fmt.Errorf("engine: -play needs -mission and an -actor")
	}
	std, err := resources.LoadSTDSet(e.FS)
	if err != nil {
		return nil, err
	}
	if !e.levelsLoaded {
		e.levels, e.levelsLoaded = entities.NewLevelTable(std.Level), true
	}
	bind, unknown := input.FromDefaultK(std.DefaultK)
	if len(unknown) > 0 {
		e.Logger.Warn("DEFAULTK rows without an action", "rows", unknown)
	}
	// The key table (DEFAULTK plus the CONFIG +0xB5 remaps, 0x4CAE70) is
	// what the session plays with; the joa.toml overrides come on top.
	if err := e.loadKeyTable(bind); err != nil {
		return nil, err
	}
	// The scheme is CONFIG.DAT +0x6B (0x42DE70 -> 0x42E040, input_options.go);
	// -scheme and joa.toml [controls] scheme are developer overrides, not in the original.
	cfg := e.configDat()
	scheme, fromCfg, err := resolveScheme(opts.Scheme, e.Config.Controls.Scheme, cfg)
	if err != nil {
		return nil, err
	}
	ps := &playSession{
		pv: pv, mp: pv.mission, hero: pv.actor, scheme: scheme, bindings: bind,
		sampler: input.NewSampler(bind, scheme), cam: input.NewCamera(), rts: input.NewRTS(),
		anims: map[string]*animation.Action{}, Orders: map[int]int{},
		scenario: opts.Mission, rtsAllow: pv.mission.script == nil,
		mm:       minimapState{zoom: 1}, // ctor 0x70E1D0 sets zoom 1
		inputCfg: cfg, schemeFromCfg: fromCfg, padCheck: fromCfg && scheme == input.SchemeJ,
	}
	ps.applyLookOptions(cfg) // ctl+0xE1 (0x7435E0 at start-up) and the invert option
	ps.rts.World = ps        // the 0x44AC60 unit kinds (rts_world.go)
	// 0x603B20 capture folder and output_bmp.sys (screen_capture.go).
	ps.shot.cfg = func() (string, bool) {
		if e.Config.SaveDir == "" {
			return "", false
		}
		return filepath.Join(e.Config.SaveDir, screenshotDir), e.Config.DevFlags.OutputBMP
	}
	ps.cutTpl = loadCutTemplate(e.FS)
	if ps.mp != nil && ps.mp.world != nil && ps.mp.stage != nil { // stage .cm (0x4F2F80 -> 0x428E90)
		ps.stageCam, _ = resources.LoadCM(e.FS, "map/"+ps.mp.world.MapDir+"/"+ps.mp.stage.Node.Name+".cm")
	}
	ps.loadStageTracks(e.FS) // stage .trk (0x4F2F80 -> 0x4EBB40)
	ps.cam.ForcePitch = scheme != input.SchemeFPS
	ps.cam.ShiftCentre = scheme != input.SchemeFPS
	ps.cam.ResetPose(scheme == input.SchemeFPS)
	ps.installCameraLimits(e) // boom collision and pitch floor (camera_collide.go)
	ps.initGlows(e)           // 0x49C710 object glows (glow_play.go)
	// RESOURCE\rts.cm holds the RTS entry/exit camera tracks (h4); without
	// them mode switches are instant.
	if tracks, err := resources.LoadCM(e.FS, "resource/rts.cm"); err == nil {
		for i := range tracks {
			switch {
			case strings.EqualFold(tracks[i].TrackName, input.RTSInitTrack):
				ps.cam.RTSInit = &tracks[i]
			case strings.EqualFold(tracks[i].TrackName, input.RTSDeinitTrack):
				ps.cam.RTSDeinit = &tracks[i]
			case strings.EqualFold(tracks[i].TrackName, input.RTSAimTrack):
				ps.cam.RTSAim = &tracks[i] // the exit aim track (0x4404C0); absent: deinit only [H]
			}
		}
	}
	if ps.cam.RTSInit == nil || ps.cam.RTSDeinit == nil {
		ps.cam.RTSInit, ps.cam.RTSDeinit = nil, nil
		e.Logger.Warn("RESOURCE/rts.cm rts_init/rts_deinit tracks not found; RTS switches are instant")
	}
	ps.cursor, _ = e.Window.(platform.CursorCapturer)
	ps.focused = e.Window.Focused
	ps.actions = ps.hero.char.Actions
	for name, k := range heroAnimKeys {
		if a, ok := ps.hero.char.Actions.Find(k); ok && a.HasClip {
			ps.anims[name] = a
		}
	}
	if ps.anims["IDLE"] == nil || ps.anims["RUN"] == nil {
		return nil, fmt.Errorf("engine: %s lacks STAND/IDLE or STAND/RUN", ps.hero.unit.Code)
	}
	p := ps.hero.model.Col(3)
	ps.pos = [3]float32{p[0], p[1], p[2]}
	ps.heading = opts.ActorHeading
	// Never start off the walkable polygons (a -pose in the hills, or a
	// script position on another floor).
	spawn, moved := snapToWalkable(ps.mp.stage.Nav, ps.pos)
	if moved {
		e.Logger.Warn("play spawn was off the walkable polygons; moved to the nearest one",
			"from", fmt.Sprintf("%.0f,%.0f", ps.pos[0], ps.pos[1]), "to", fmt.Sprintf("%.0f,%.0f,%.0f", spawn[0], spawn[1], spawn[2]))
	}
	ps.pos = spawn
	o := ps.mp.stage.Origin
	if sc := ps.mp.script; sc != nil {
		ps.recno = sc.playHero
		sc.OnQuitRTS = ps.ResetRTS
	} else {
		ps.recno = ps.mp.ents.Units.Add(entities.Unit{NationID: 2, HP: 100, X: o[0] + ps.pos[0], Y: o[1] + ps.pos[1], Z: ps.pos[2], Heading: ps.heading})
	}
	ps.rts.Heroes[input.ActHero1] = ps.recno
	ps.setAnim(ps.anims["IDLE"], true)
	ps.placeHero()
	ps.body = physics.Body{Z: ps.pos[2] / physics.UnitsPerMetre, OnGround: true}
	cb, err := e.newCombatSim(ps)
	if err != nil {
		return nil, err
	}
	ps.cb = cb
	ps.startStream() // 0x41C810: the mission-start node stream (node_stream.go)
	if ps.nodeScenes != nil && ps.mp.world != nil && e.Window != nil {
		ps.nodeScenes.load = e.nodeStageLoader(opts, ps.mp.world) // node_scene.go
	}
	if gp, err := resources.LoadGameplay(e.FS, false); err == nil {
		b, c, g := e.configDat().Gamma()
		ps.lightning = newLightningRT(gp, b, c, g) // render_lightning.go
		// The video options apply live (0x74A700).
		ps.lightning.flashGamma = e.Config.Video.LightningFlashGamma
		ps.lightning.cfg = func() (float32, float32, float32) { return e.configDat().Gamma() }
	}
	// CONFIG.DAT MeleeAutoTargetOff (auto_target.go)
	ps.auto.enabled = e.meleeAutoTargetOn
	cb.attachStructures(e.FS) // destructible.go
	ps.attachAudio(e, opts)
	if !opts.NoAI {
		ps.ai = e.newAIRuntime(ps)
		if sc := ps.mp.script; sc != nil {
			sc.OrderOf = func(u int) int {
				if actor := ps.ai.ents[u]; actor != nil && actor.cur != nil {
					return actor.cur.ID // the running order (curr_order)
				}
				return 0
			}
		}
	}
	if sc := ps.mp.script; sc != nil && sc.unitsHost != nil {
		// set_idle 0x657610 -> 0x508B90(0, 1): only the action changes, tasks
		// and orders stay (i58 Q6). The controlled hero drops to IDLE; an AI
		// unit idles and its mover stops [PORT: the port's mover is not
		// driven by the action, so an idle unit would slide on].
		sc.unitsHost.IdleHook = func(u int) {
			if u == int(ps.recno) {
				ps.heroSetIdle()
				return
			}
			if ps.ai != nil {
				ps.ai.StopUnit(u)
			}
		}
	}

	if opts.Track != "" {
		tracks, err := resources.LoadCM(e.FS, "map/"+ps.mp.world.MapDir+"/"+ps.mp.stage.Node.Name+".cm")
		if err != nil {
			return nil, fmt.Errorf("engine: -track: %w", err)
		}
		var found bool
		for _, t := range tracks {
			if t.TrackName == opts.Track {
				ps.cam.PlayTrack(input.NewTrackPlayer(t))
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("engine: track %q not in %s.cm", opts.Track, ps.mp.stage.Node.Name)
		}
	}
	ps.cam.Mounted = ps.heroMounted() // 0x563A20: 15 deg follow pitch on a mount
	ps.cam.Update(&input.Frame{}, ps.pos, ps.heading, 0)
	ps.syncPose()
	e.Logger.Info("VS1 play session",
		"hero", ps.hero.unit.Code, "recno", ps.recno, "scheme", scheme.String(),
		"pos", fmt.Sprintf("%.0f,%.0f,%.0f", ps.pos[0], ps.pos[1], ps.pos[2]),
		"track", opts.Track,
		"controls", controlsHelp(scheme),
	)
	return ps, nil
}

// heroDead is 0x42D0E0 on the controlled hero (HP < 1 and state flag 0). The
// -actor hero starts with HP 100 (spawn) so the preview is not dead on entry.
func (ps *playSession) heroDead() bool {
	u, ok := ps.mp.ents.Units.Get(ps.recno)
	return ok && rules.IsDead(u.HP, u.StateFlag)
}

func (ps *playSession) heroNation() int16 {
	u, ok := ps.mp.ents.Units.Get(ps.recno)
	if !ok {
		return 0
	}
	return u.NationID
}

func (ps *playSession) scriptHost() *missionScript {
	if ps != nil && ps.mp != nil {
		return ps.mp.script
	}
	return nil
}

func (ps *playSession) unitNation(rec int32, fallback int16) int16 {
	if host := ps.scriptHost(); host != nil {
		if unit, ok := host.ents.Units.Get(rec); ok {
			return unit.NationID
		}
	}
	return fallback
}

func (ps *playSession) nationsHostile(a, b int16) bool {
	if host := ps.scriptHost(); host != nil {
		return host.Hostile(int(a), int(b))
	}
	return a != b
}

// ResetRTS is the hard RTS exit without animation (mission teardown / load).
func (ps *playSession) ResetRTS() {
	ps.rts.Reset()
	ps.cam.LeaveRTSInstant() // 0x42DF50(0): no exit tracks
}

// QuitRTSMode is the script builtin quit_rts_mode (0x65A320).
func (ps *playSession) QuitRTSMode(storedScheme, prevMode int) {
	if ps.rts.ScriptQuit(storedScheme, prevMode) {
		ps.cam.SetMode(input.CameraFollow)
		ps.rtsExitReset()
	}
}

// rtsExitReset is the unit part of the animated RTS exit 0x4404C0(1) [C i63
// Q1.2], after the optional control switch: the controlled hero (ctl[0])
// gets +0x102 = 0 and +0x23F = 0, its orders are interrupted and its task
// block +0x2A5 is saved to +0x2BE and cleared; every member of its squad
// (+0x33 list) has its orders and task cleared. The body flag and the
// selection clear (0x451430, RTS.Toggle) need nothing more here.
func (ps *playSession) rtsExitReset() {
	if ps.mp == nil || ps.mp.ents == nil {
		return
	}
	rec := ps.recno
	if sc := ps.mp.script; sc != nil && sc.State().Main[1] != 0 {
		rec = int32(sc.State().Main[1])
	}
	u, ok := ps.mp.ents.Units.Get(rec)
	if !ok {
		return
	}
	const orderOff, orderLen, savedOff = 0x2A5, 0x19, 0x2BE
	u.Raw[0x102], u.Raw[0x103], u.Raw[0x23F] = 0, 0, 0
	if ps.ai != nil {
		ps.ai.interruptOrders(int(rec)) // 0x4BB660 (0x4404C0)
	}
	copy(u.Raw[savedOff:savedOff+orderLen], u.Raw[orderOff:orderOff+orderLen])
	clear(u.Raw[orderOff : orderOff+orderLen])
	if u.Sub33 != nil {
		for _, m := range teamList(u.Sub33[:]) {
			mu, ok := ps.mp.ents.Units.Get(int32(m))
			if !ok {
				continue
			}
			if ps.ai != nil {
				ps.ai.interruptOrders(m) // 0x4BB660 (0x4404C0)
			}
			clear(mu.Raw[orderOff : orderOff+orderLen])
			mu.SyncFromRaw()
		}
	}
	u.SyncFromRaw()
}

func (ps *playSession) setAnim(a *animation.Action, loop bool) {
	if a == nil || a == ps.current {
		return
	}
	ps.current = a
	ps.ClipEffects = effectsOf(a)
	ps.hero.anim.Play(a.Library, a.Clip, clipStart(ps.hero.anim, a, loop, ps.rootClip, ps.simRand(), true))
	ps.audio.actionSounds(int(ps.recno), ps.pos, a, false) // action change only (0x5124B0)
	ps.mirrorAction(int(ps.recno), a)                      // 0x501190 -> 0x459970 (ai_play.go)
	ps.startSlash(ps.recno, a)                             // 0x501190 -> 0x687500 (render_actor_fx.go)
}

func (ps *playSession) placeHero() {
	ps.hero.model = mgl32.Translate3D(ps.pos[0], ps.pos[1], ps.pos[2]).Mul4(mgl32.HomogRotate3DZ(mgl32.DegToRad(ps.heading)))
	ps.hero.groundZ = ps.pos[2]
	if u, ok := ps.mp.ents.Units.Get(ps.recno); ok {
		o := ps.mp.stage.Origin
		u.X, u.Y, u.Z, u.Heading = o[0]+ps.pos[0], o[1]+ps.pos[1], ps.pos[2], ps.heading
		// The record bytes too: a script built-in that touches the hero
		// (Touch -> SyncFromRaw, e.g. the hand fill 0x65B9B0) reads them.
		wrF32(u.Raw[:], entities.UnitOffPosX, u.X)
		wrF32(u.Raw[:], entities.UnitOffPosY, u.Y)
		wrF32(u.Raw[:], entities.UnitOffPosZ, u.Z)
		wrF32(u.Raw[:], entities.UnitOffHeading, u.Heading)
	}
}

func (ps *playSession) syncPose() {
	p := ps.cam.Pose
	ps.pv.pose = rendering.Pose{PivotX: p.X, PivotY: p.Y, PivotZ: p.Z, HDirDeg: p.HDir, VDirDeg: p.VDir, RollDeg: p.Roll, Distance: p.Dist}
}

func controlsHelp(s input.Scheme) string {
	common := "F2 RTS mode (click/drag select, right-click move; arrows pan), numpad +/- or wheel zoom, Esc quit"
	switch s {
	case input.SchemeFPS:
		return "W run (Shift walk), A/S/D strafe/back, mouse turns hero+camera (cursor captured), mouse 1/2 light/heavy attack, E defend; " + common
	default:
		return "arrows move and turn, Q/W light/heavy attack, E defend, Shift centre camera, right-drag orbit camera; " + common
	}
}

// feed hands one frame's input poll to the sampler (every frame, also
// frames without a simulation tick).
func (ps *playSession) feed(in platform.InputSnapshot) {
	// A press the UI took this frame (a dialog line's click) is not also a
	// play press: no attack or jump starts from it.
	ps.joypadFallback(in, ps.inputCfg) // 0x42DE70: J without a joystick -> K
	ps.sampler.Scoped = ps.ctlMounted  // ctl+0xC4 (ride_fps.go)
	ps.sampler.FeedTaken(in, ps.uiTakenButtons, ps.uiTakenKeys)
	if in.IsKeyPressed(platform.KeyF11) {
		ps.overhead.toggle() // 0x562F40: scan 0x57 -> 0x5700, before the cheat gate
	}
	ps.uiTakenButtons, ps.uiTakenKeys = ps.uiTakenButtons[:0], ps.uiTakenKeys[:0]
	ps.mouseDown = in.MouseDown[platform.MouseLeft]
}

// tick runs one simulation step of dtMs game milliseconds: one rendered frame
// of the original loop (about 2 ms) or one fixed 33/33/34 ms tick.
func (ps *playSession) tick(dtMs int) {
	if sc := ps.mp.script; sc != nil {
		if sc.failure != nil {
			return
		}
		if sc.driver.Paused != nil && sc.driver.Paused() {
			if ps.rts.Active {
				ps.rts.CancelDrag() // 0x42F700: ctl+0x1235 = 0 when UI/pause blocks RTS
			}
			ps.stepAudio(dtMs, false) // directors and fades keep running in the pause
			return
		}
		if ps.pv.stepDayClock(sc.State(), dtMs) { // 0x476BB0 runs before the script VM
			ps.weatherRollover() // day tick 0x4953D0 -> 0x45B160
		}
		ps.stepLightFlicker(uint32(ps.mm.clock)+uint32(dtMs), dtMs) // 0x4B0780 next (render_flicker.go)
	} else if ps.pv != nil {
		ps.pv.stepDayClock(nil, dtMs)
		ps.stepLightFlicker(uint32(ps.mm.clock)+uint32(dtMs), dtMs)
		ps.pv.syncDayLight(nil)
	}
	ps.Ticks++
	ps.storeDistClasses() // 0x51E280: unit +0x22 = 0x508880() before each unit's think
	if ps.ai != nil {
		ps.ai.tick(dtMs)
	}
	ps.mm.clock += int64(dtMs)
	ps.target.step(ps, dtMs)           // 0x6FD8B0: 3000 ms clear, HP ease
	ps.tickFacilities(dtMs)            // facility_play.go: 0x4C55D0, 0x46D4A0
	ps.stepTerritoryPings(ps.mm.clock) // 0x4E4BB0: one territory per world tick
	// 0x4E5FC0 l.20-32: the scenario / script step 0x471620 runs after the
	// unit passes, the place pool, the facilities and the territory ping.
	if sc := ps.mp.script; sc != nil {
		if err := ps.runMissionScript(sc, dtMs); err != nil {
			sc.failure = err
			sc.log.Error("mission script stopped", "err", err)
			return
		}
		ps.pv.syncDayLight(sc.State()) // 0x4A7F70 in the camera update
		ps.stepWeatherSched()          // 0x4A7F70 l.140-176 (weather_sched.go)
		ps.stepCutCamera(sc, dtMs)
	}
	f := ps.sampler.Tick()
	if f.IsPressed(input.ActCaptureScreen) {
		ps.captureScreenKey() // 0x52F930 action 0x37: 0x603B20, SYSDET 1 (screen_capture.go)
	}
	ps.mm.zoomKey(&f, ps.rts.Active, ps.audio.playCode) // 0x70EB20, action 0x2D
	if f.IsPressed(input.ActCloseMessage) {
		ps.attn.dismiss() // 0x49AB70, action 0x2B (attention.go)
	}
	ps.attn.update(uint32(ps.mm.clock), dtMs, ui.Default.H, ps.attnHooks()) // 0x46E8D0 -> 0x4ACE90 (attention.go)
	// 0x42E1A0 action 0x2E (IN GAME OBJECTIVE): the banner key, logged for the
	// section 17 replay (ObjectiveList.Key) [C i63 Q3.4]. [H] of the usual
	// hotkey gates only the cut-scene lock is applied.
	if sc := ps.mp.script; sc != nil && f.IsPressed(input.ActObjectives) && !ps.cutActive() {
		ws := sc.State()
		ws.EndLog = append(ws.EndLog, gscript.EndOp{Note: gscript.EndNoteKey, Clock: sc.Clock()})
	}
	if ps.cam.Mode == input.CameraTrack {
		if tp := ps.cam.Track(); tp != nil && tp.Done() {
			ps.cam.SetMode(input.CameraFollow)
		}
	}
	if ps.rts.HeroDeathExit(ps.heroDead()) {
		ps.cam.SetMode(input.CameraFollow)
		ps.rtsExitReset()
	}
	if f.IsPressed(input.ActRTSToggle) && ps.cam.Mode != input.CameraTrack && !ps.cutActive() &&
		input.CanToggle(ps.scenario, ps.rtsAllow, false) {
		ps.rts.Toggle()
		if ps.rts.Active {
			ps.cam.SetMode(input.CameraRTS)
		} else {
			ps.cam.SetMode(input.CameraFollow)
			// 0x4404C0: a hero picked by its hotkey (ctl+0x1237) takes the
			// control (0x432300(idx)); 0x451430 then clears it. Indices 5-8
			// (ORLEAN, charlie7, arthur_de_richemont, FLAVY) are not in the
			// static party table 0x9F861C, so 0x42FF90 refuses them and no
			// switch runs [C i56 row 3].
			if i := ps.rts.LastHero; i >= 1 && i <= 4 {
				ps.switchRTS = true
				ps.switchHero(i)
				ps.switchRTS = false
			}
			ps.rts.LastHero = 0
			ps.rtsExitReset()
		}
	}

	if ps.canSwitchHeroHotkey() {
		// SWITCH CHARACTER cycles (0x432300(0)); SWITCH TO <hero> picks a type
		// (1..4). In RTS the hero keys select instead (0x451530).
		if f.IsPressed(input.ActSwitchCharacter) {
			ps.switchHero(0)
		}
		for i, a := range [...]input.Action{input.ActHero1, input.ActHero2, input.ActHero3, input.ActHero4} {
			if f.IsPressed(a) {
				ps.switchHero(i + 1)
			}
		}
	}
	if ps.rts.Active {
		units, pick := ps.screenPick(&f)
		ps.rtsMinimap(&f, &pick) // minimap_play.go: 0x717650 order / camera jump
		ps.rtsUnits, ps.rtsPick, ps.rtsCX, ps.rtsCY = units, pick, float32(f.CursorX), float32(f.CursorY)
		if o, ok := ps.rts.Update(&f, ps.mouseDown, units, pick, ps); ok {
			ps.Orders[o.Task]++
		}
		ps.locomote(input.Intent{}, dtMs)
	} else if ps.cam.Mode != input.CameraTrack && !ps.cutActive() { // the cut scene takes the controls (ctl+0x744)
		var in input.Intent
		// The controllers test range mode (ctl+0x2B -> 0x42A810) before
		// ctl+0xC4, and 0x42A810 never calls the mounted step; range mode
		// cannot start on a horse (heroBow) and mounting ends it.
		if ps.scheme == input.SchemeFPS && ps.ctlMounted && ps.bow.phase == bowOff {
			in = ps.mountedFPS(&f, dtMs) // 0x430480 ctl+0xC4 branch (ride_fps.go)
		} else if ps.ctlMounted && ps.bow.phase == bowOff {
			in = ps.mountedKJ(&f) // 0x4343E0 / 0x432D30 ctl+0xC4 branch (ride_fps.go)
		} else {
			in = input.MoveIntent(&f, ps.scheme)
		}
		ps.locomote(in, dtMs)
		ps.rideCtl.call = nil
		if !ps.climbing() && !ps.cb.heroLocked() && !ps.cb.dead(int(ps.recno)) {
			consumed := ps.heroControls(&f, dtMs)
			if !consumed && f.IsPressed(input.ActInteract) {
				ps.interact() // interact_play.go: action 0x11 chain of 0x4343E0
			}
			switch {
			case consumed:
			case f.IsPressed(input.ActLightAttack) && ps.anims["LIGHT"] != nil:
				ps.heroPress('A')
			case f.IsPressed(input.ActHeavyAttack) && ps.anims["HEAVY"] != nil:
				ps.heroPress('B')
			}
			// The dodge block (0x430480 l.219-262) sits behind the guard
			// handler 0x436250 in the chain, which returns 1 whenever the
			// defend key is held, 0x500BA0 passes and the hero is not in the
			// jump phase: with those the block is never reached. The block
			// itself returns 1, so nothing after it runs on that frame.
			dodged := false
			if !consumed && !(f.IsDown(input.ActDefend) && ps.heroCanAct() && !ps.jumpPhase) {
				dodged = ps.heroDodge() // double taps 5..7, after the attack chain (hero_actions.go)
			}
			if !dodged {
				ps.heroQueued()
				guard := f.IsDown(input.ActDefend) && ps.anims["GUARD"] != nil && !ps.oneShot && ps.bow.phase == bowOff
				if guard && ps.cb.actionOf(int(ps.recno)) == 0 {
					// GUARD 0x2B does not loop (0x4FF9F0): it plays once and holds
					// its last frame while the key is held (0x7C7AB0 returns for 0x2B).
					ps.setAnim(ps.anims["GUARD"], false)
				}
				ps.cb.setGuard(int(ps.recno), guard)
			}
		} else {
			ps.queued, ps.combo = 0, "" // hit, down or dead: the chain ends
		}
	} else if !ps.rts.Active {
		// Cut scene: no input reaches the hero, but its unit tick goes on, so
		// the clip advances (an IDLE from set_idle blends in) and a hero left
		// running stops as with no movement keys (0x437ED0 g == 0 stops a
		// moving hero) [H: whether the controller step runs during ctl+0x744].
		ps.locomote(input.Intent{}, dtMs)
	}
	ps.autoTarget() // melee auto-target 0x434270 (auto_target.go)
	// With a free cursor, right-drag orbits the follow camera.
	if ps.cam.Mode == input.CameraFollow && f.RightDown && !ps.captured() {
		ps.cam.YawOffset -= f.MouseDX * 0.25
	}
	ps.cam.StrafeDrift, ps.cam.MoveAngle = ps.drift, ps.moveAngle
	ps.cam.Mounted = ps.heroMounted() // 0x563A20: hero +0x1E2 != 0 -> 15 deg pitch
	if eq1, _ := ps.ridingMode(); eq1 && ps.scheme == input.SchemeFPS && ps.ctlMounted &&
		ps.cam.Mode == input.CameraFollow && !ps.cutActive() {
		ps.cam.LockToHero() // 0x4384E0: scheme 3, ctl+0xC4, CONFIG +0x74 == 1
	}
	ps.cam.Update(&f, ps.pos, ps.heading, dtMs)
	ps.bowCamera() // range mode: first-person slot 1 (bow_aim.go)
	ps.drift = false
	ps.stepBodyAlone(dtMs)
	ps.cb.tick(dtMs)
	ps.critHeroFrame() // 0x416680 CRITICAL armer (critical_armer.go)
	ps.terrainFX()     // 0x416680 terrain emitter (particles_hooks.go)
	ps.pickupScan()    // 0x49DA30 walk-over pick-up (ground_pickup.go)
	ps.syncPose()
	ps.streamFrame()          // 0x44C800: node stream around the camera pivot (node_stream.go)
	ps.stepRTSTranslucency()  // 0x452D20 in camera slot 4 (camera_collide.go)
	ps.stepGlows()            // 0x487960 glow fades (glow_play.go)
	ps.updateHandArrows()     // shot arrow in the hand, 0x7C7AB0 (hero_shot_swap.go)
	ps.tickWorldObjects(dtMs) // grass, weather and bolts, particles (world_objects.go)
	ps.updateCapture()
	ps.updateAudio(dtMs)
}

// maxComboLen is the combo string capacity (+0x227.., i4 section 6).
const maxComboLen = 6

// nextComboRow is the chain lookup of 0x4367C0/0x438820: the STAND/ATTACK row
// whose COMBO equals the current combo string plus the queued letter, nil when
// the table has none (the chain ends).
func nextComboRow(set *animation.ActionSet, combo string, letter byte) *animation.Action {
	if set == nil || len(combo) >= maxComboLen {
		return nil
	}
	a, ok := set.Find(animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: combo + string(letter)})
	if !ok || !a.HasClip {
		return nil
	}
	return a
}

// heroPress is an attack press ('A' light, 'B' heavy) [i4 section 6,
// 0x4367C0]: with no attack playing it starts the first row of the chain; while
// an attack plays it is accepted only when START_TIME <= dt < END_TIME of the
// current action row (dt = ms since the attack started) and is then queued; it
// starts once dt >= END_TIME, as the row looked up by combo string.
func (ps *playSession) heroPress(letter byte) {
	ps.critPress(letter)
	if ps.climbing() {
		return // the climb handler takes the controls (0x42D270)
	}
	sw := ps.cb.heroSwing()
	if sw == nil {
		ps.combo = ""
		ps.startCombo(letter)
		return
	}
	if rules.ComboPressAccepted(ps.hero.anim.ElapsedMs(), sw.rowStart, sw.rowEnd) {
		ps.queued = letter
	}
}

// startCombo starts the row for combo+letter; no row, no energy for a heavy
// hit (ENERGY_PT) or a missing clip end the chain.
func (ps *playSession) startCombo(letter byte) bool {
	a := nextComboRow(ps.actions, ps.combo, letter)
	if a != nil && ps.combo != "" && !ps.comboStepAllowed(a) {
		a = nil // a chain step not yet learned (hero_combo.go)
	}
	if a == nil {
		ps.combo = ""
		return false
	}
	if letter == 'B' && a.Row.EnergyPt > 0 {
		if cu := ps.cb.get(int(ps.recno)); cu != nil {
			// Heavy B: ENERGY_PT * epConsume / 100 for a unit with equipment
			// [C i23 section 3], at most the current EP.
			cost := rules.RushCost(a.Row.EnergyPt, ps.cb.epConsume(cu), ps.cb.equipment(cu) != nil)
			if cu.ep < cost {
				ps.combo = ""
				return false
			}
			cu.ep -= cost
			ps.cb.syncRecord(cu)
		}
	}
	ps.combo += string(letter)
	ps.heroAttack(a)
	return true
}

// heroQueued starts the queued press once the window has closed or the clip
// ended, flushing any due hit on the current swing before replacing it.
func (ps *playSession) heroQueued() {
	if ps.queued == 0 {
		return
	}
	cu := ps.cb.get(int(ps.recno))
	if sw := ps.cb.heroSwing(); sw != nil && ps.hero.anim.ElapsedMs() < sw.rowEnd && !ps.cb.clipDone(cu) {
		return
	}
	if cu != nil && cu.sw != nil {
		ps.cb.resolveSwing(cu)
	}
	l := ps.queued
	ps.queued = 0
	ps.startCombo(l)
}

// heroAttack starts a hero attack clip and its hit resolution (the same swing
// resolver the AI uses).
func (ps *playSession) heroAttack(a *animation.Action) {
	ps.current = nil // a chained row is a new clip even when the pointer repeats
	ps.rootClip = true
	ps.setAnim(a, false)
	ps.rootClip = false
	ps.oneShot = true
	ps.cb.beginSwing(int(ps.recno), 0x1C, a)
}

func (ps *playSession) captured() bool { return ps.cursor != nil && ps.cursor.CursorCaptured() }

// updateCapture locks the cursor for FPS mouse look in action mode and frees
// it for RTS selection, cut scenes and when the window loses focus.
func (ps *playSession) updateCapture() {
	if ps.cursor == nil {
		return
	}
	want := ps.scheme == input.SchemeFPS && !ps.rts.Active && ps.cam.Mode != input.CameraTrack && !ps.over
	if ps.focused != nil && !ps.focused() {
		want = false
	}
	ps.cursor.SetCursorCaptured(want)
}

// locomote moves the hero for one tick: an RTS move order (the hero's mover)
// or direct control, and picks the locomotion clip.
func (ps *playSession) locomote(in input.Intent, dtMs int) {
	prevMs := ps.hero.anim.ElapsedMs()
	ps.hero.anim.Advance(dtMs)
	if ps.climbLocomote(in, dtMs) { // on a ladder: the climb handler takes all movement (ladder_play.go)
		return
	}
	if ps.cb.heroLocked() || ps.cb.dead(int(ps.recno)) {
		return // reacting, down, standing up or dead: no control
	}
	if ps.dismountHold() {
		return // H_DMNT_L / H_DMNT_R plays (mount_play.go)
	}
	if rules.IsGuarding(ps.cb.actionOf(int(ps.recno))) {
		return // guarding: stand and block
	}
	aiming := ps.bow.phase != bowOff
	if aiming {
		// Range mode: movement tasks through 0x5124B0, no turning (bow_aim.go).
		if in = ps.bowIntent(in); in.Forward == 0 && in.Strafe == 0 {
			ps.bowStand()
			return
		}
		ps.bow.moving = true
	}
	if ps.oneShot && !aiming {
		ps.attackMotion(in, prevMs, ps.hero.anim.ElapsedMs())
		if !ps.hero.anim.Finished() {
			return
		}
		ps.oneShot = false
		ps.current = nil
		if ps.queued == 0 {
			ps.combo = ""
		}
	}
	if wk := ps.mp.walker; wk != nil && wk.moving {
		if in.Forward == 0 && in.Strafe == 0 && in.TurnDeg == 0 {
			bodyLess := ps.heroBodyOffWalk(wk, dtMs) // +0x3B8: the body-less walk to +0x3CD (body_off.go)
			ground := ps.mp.groundFunc()             // an unloaded node has no mesh: the height stays
			if !bodyLess && wk.mover.StepDT(ground, dtMs) {
				wk.moving = false
			}
			ps.pos, ps.heading = wk.mover.Pos, wk.mover.Heading
			ps.body = physics.Body{Z: ps.pos[2] / physics.UnitsPerMetre, OnGround: true}
			ps.placeHero()
			if wk.moving {
				ps.setAnim(ps.anims["RUN"], true)
			} else {
				ps.setAnim(ps.anims["IDLE"], true)
			}
			return
		}
		wk.moving = false // the player took over
	}
	// Heading (FUN_004352f0 then FUN_00431790): face the camera-relative
	// direction first (integer degrees; the camera keeps its yaw, so the offset
	// absorbs the change), then the mouse yaw turns hero and camera together
	// (the offset is unchanged).
	// In a jump (hero+0x213 == 1) only the eased air steer turns the hero
	// (hero_t5.go airSteer) and mouse look is gated off (0x431790).
	if in.FaceCamera && ps.cam.Mode == input.CameraFollow {
		camH := ps.cam.Pose.HDir
		if target := input.CamHeadingFor(camH, in.MoveAngle); !ps.jumpPhase {
			ps.heading = target
		} else {
			ps.airSteer(target)
		}
		ps.cam.YawOffset = wrap180(camH - ps.heading)
	}
	if in.TurnDeg != 0 && !ps.jumpPhase {
		ps.heading = input.MouseTurnHeading(ps.heading, in.TurnDeg)
	}
	ps.drift, ps.moveAngle = in.Drift, in.MoveAngle
	if ps.rideLocomote(in, dtMs) { // mounted hero (ride_play.go)
		return
	}
	others := ps.nearbyCylinders()
	// An unloaded node has no mesh record (0x6AD450 cleared the body's mesh):
	// the move runs without a world, not against the stale stage mesh.
	// The mesh records are those of the loaded nodes (playWorld).
	var w *world.World
	if nav, _ := ps.mp.navAt(ps.pos); nav != nil {
		w = ps.mp.playWorld()
	}
	body := ps.heroBody() // type 0: relocated on every substep (0x6AE610)
	var saved physics.BodyPoly
	if body != nil {
		saved = *body
	}
	r := physics.DriveDT(w, ps.hero.unit, ps.navPos(), ps.heading,
		physics.DriveInput{Forward: in.Forward, Strafe: in.Strafe, Walk: in.Walk, DexFactor: ps.heroDexFactor(), Body: body},
		world.Cylinder{Radius: radiusOf(ps.hero.unit), Height: 78}, others, dtMs)
	// Vertical: the hero rides the physics body (gravity + ground snap,
	// 0x6A45A0); Drive's snapped height is the ground under the new xy.
	r = ps.driveFixups(r) // blockers and the wall-slide turn (ride_play.go)
	if body != nil && !r.Moving {
		*body = saved // a refused move restores the saved polygon
	}
	ps.storeHeroBody(body, r.Pos)
	ps.pos, ps.heading = r.Pos, r.Heading
	ps.navZ = r.Pos[2]
	ps.stepBody(r.Pos[2]/physics.UnitsPerMetre, dtMs)
	ps.pos[2] = ps.body.Z * physics.UnitsPerMetre
	ps.bodyStepped = true
	ps.placeHero()
	switch {
	case ps.jumpPhase:
		// the UP clip plays on; the jump has no locomotion clip [PORT]
	case ps.oneShot:
		// stepBody may start a landing one-shot (e.g. JATTBD 0x19); keep it
		// instead of overwriting with a looping locomotion clip.
	case !r.Moving && in.Forward == 0 && in.Strafe == 0:
		ps.setAnim(ps.anims["IDLE"], true)
	case r.Gait == physics.Walk && ps.anims["WALK"] != nil:
		ps.setAnim(ps.anims["WALK"], true)
	case r.Gait == physics.Diagonal && ps.diagonalAnim(in) != nil:
		ps.setAnim(ps.diagonalAnim(in), true)
	case r.Gait == physics.ShiftBack && ps.anims["BACK"] != nil:
		ps.setAnim(ps.anims["BACK"], true)
	case r.Gait == physics.ShiftLeft && ps.anims["LEFT"] != nil:
		ps.setAnim(ps.anims["LEFT"], true)
	case r.Gait == physics.ShiftRight && ps.anims["RIGHT"] != nil:
		ps.setAnim(ps.anims["RIGHT"], true)
	default:
		ps.setAnim(ps.anims["RUN"], true)
	}
}

// diagonalAnim is the MOVE_FL/FR/BL/BR clip of tasks 0x11-0x14 [C: FACTS
// strafe table 0x438110]; nil when the unit has none (the run clip plays).
func (ps *playSession) diagonalAnim(in input.Intent) *animation.Action {
	key := "F"
	if in.Forward < 0 {
		key = "B"
	}
	if in.Strafe < 0 {
		key += "L"
	} else {
		key += "R"
	}
	return ps.anims[key]
}

// heroDexFactor is the dexterity speed bonus of the hero (0x4F0B50).
func (ps *playSession) heroDexFactor() float32 {
	cu := ps.heroCU()
	if cu == nil {
		return 1
	}
	return physics.DexSpeedFactor(cu.dex, ps.cb.minDexS, ps.cb.maxDexS)
}

// navPos is the hero position the navmesh move queries with: x, y and the
// ground height under the body, not the body height. The body falls under
// gravity (stepBody), so going down a slope or in a jump it is above the
// ground; a query at the body height misses the +-16 same-floor window of
// FindPolygon once the gap passes 16 units, which blocked the move and then
// held the body at that height for good (the Watchtower01 ramps of S1L1 could
// be climbed but not left). [PORT] the original keeps the body's current
// polygon instead of searching by height (0x6AE8E0 / 0x6ADFD0).
func (ps *playSession) navPos() [3]float32 {
	if ps.body.OnGround {
		ps.navZ = ps.pos[2]
	}
	return [3]float32{ps.pos[0], ps.pos[1], ps.navZ}
}

// nearbyCylinders are the unit cylinders within reach of the hero.
func (ps *playSession) nearbyCylinders() []world.Cylinder {
	var others []world.Cylinder
	for _, a := range ps.mp.actors {
		dx, dy := a.pos[0]-ps.pos[0], a.pos[1]-ps.pos[1]
		if dx*dx+dy*dy < 200*200 {
			others = append(others, world.Cylinder{X: a.pos[0], Y: a.pos[1], Z: a.pos[2], Radius: radiusOf(a.unit), Height: 78})
		}
	}
	return others
}

// attackMotion runs while an attack clip plays [C: 0x52DAA0 first branch,
// 0x417F20]: the mouse still turns the hero in the light and heavy attack
// states (0x1C/0x1D, +-45 deg per frame in 0x1C), and the clip's root travel
// between the previous and this elapsed time, rotated by the heading, moves the
// body through the same wall/slide/push-out collision as walking. The clip is
// rendered in place (Animator PinRoot), so the hero no longer slides through
// walls while swinging. Applies once per tick, any frame length.
func (ps *playSession) attackMotion(in input.Intent, prevMs, nowMs int) {
	act := ps.cb.actionOf(int(ps.recno))
	turned := false
	if in.TurnDeg != 0 && (act == 0x1C || act == 0x1D) {
		turned = true
		turn := in.TurnDeg
		if act == 0x1C { // [C: 0x431790 state 0x1C clamp]
			turn = max(-45, min(45, turn))
		}
		ps.heading = input.MouseTurnHeading(ps.heading, turn)
	}
	if !ps.hero.anim.Pinned() {
		if turned {
			ps.placeHero() // the mouse turn must reach the model [C i25]
		}
		return
	}
	dx, dy := ps.hero.anim.RootDelta(prevMs, nowMs)
	if dx == 0 && dy == 0 {
		if turned {
			ps.placeHero()
		}
		return
	}
	rad := float64(ps.heading) * math.Pi / 180
	c, sn := float32(math.Cos(rad)), float32(math.Sin(rad))
	step := [2]float32{dx*c - dy*sn, dx*sn + dy*c}
	w := ps.mp.playWorld()
	body := ps.heroBody()
	r := physics.DisplaceBody(w, ps.navPos(), step, world.Cylinder{Radius: radiusOf(ps.hero.unit), Height: 78}, ps.nearbyCylinders(), body)
	ps.storeHeroBody(body, r.Pos)
	ps.pos = r.Pos
	ps.navZ = r.Pos[2]
	ps.stepBody(r.Pos[2]/physics.UnitsPerMetre, nowMs-prevMs)
	ps.pos[2] = ps.body.Z * physics.UnitsPerMetre
	ps.bodyStepped = true
	ps.placeHero()
}

func wrap180(a float32) float32 {
	return float32(math.Mod(float64(a)+540, 360) - 180)
}

func radiusOf(def resources.UnitDef) float32 {
	if def.CylinderRadius > 0 {
		return def.CylinderRadius
	}
	return 15
}

// localStage is the stage seen in stage-local coordinates (origin 0), so
// physics can work in the renderer's frame.
func localStage(s *world.Stage) *world.Stage {
	c := *s
	c.Origin = [2]float32{0, 0}
	return &c
}

// IssueOrder executes RTS orders (input.OrderSink) by task. Move orders (12 /
// 19) path-find each selected unit to the point [PORT: no task record]. The
// task orders give each selected unit other than the controlled hero a task
// record (rts_world.go rtsTask): 13 / 17 attack the target, 10 follows it,
// 15 crews the engine (rtsCrew). The p1 of 13 / 17 is the target recno, as
// rtsAttack reads it [S: the 0x440B30 sites of kinds 1 / 2 not read]. Kind 10
// on a facility (no task) gives no task and no walk: 0x440B30 case 10 opens
// the barrack or workshop screen (rts_facility.go). [PORT] the controlled
// hero, whose controls the port keeps direct, walks to the order point of
// the other orders instead.
func (ps *playSession) IssueOrder(o input.OrderRequest) bool {
	if o.Kind == input.RTSKindFacility && o.Task == 0 {
		return ps.rtsFacilityOpen(o)
	}
	n := 0
	for _, rec := range o.Units {
		task := rec != ps.recno && ps.mp.script != nil && ps.mp.script.unitsHost != nil
		switch {
		case !task || o.Task == input.TaskRTSMoveTo || o.Task == input.TaskRTSMoveToCtrl || o.Kind == input.RTSKindWeapon:
		case o.Task == input.TaskLargeWeaponPush && o.Kind == input.RTSKindCrew:
			if ps.rtsCrew(rec, o.Target) {
				n++
			}
			continue
		default:
			if ps.rtsTask(rec, o.Task, int(o.Target), 0) {
				n++
			}
			continue
		}
		if rec == ps.recno {
			if err := ps.mp.startWalk(ps.hero, ps.hero.unit, [2]float32{o.Point[0], o.Point[1]}, nil); err == nil {
				ps.mp.walker.ap.chain = nil
				if ps.mp.recBodyOff(ps.recno) {
					// 0x505DD0 with +0x3B8 set (l.661-670): no path, the goal
					// goes to +0x3CD and the walk heads straight for it.
					ps.mp.setRecBodyGoal(ps.recno, o.Point)
					ps.mp.walker.mover.Follow([][3]float32{o.Point})
					ps.mp.walker.moving = true
				}
				n++
			}
			continue
		}
		if a := ps.mp.actorByRecno(rec); a != nil && ps.mp.orderMove(a, o.Point) {
			n++
		}
	}
	return n > 0
}

// screenPick projects units and finds the ground under the cursor.
func (ps *playSession) screenPick(f *input.Frame) ([]input.ScreenUnit, input.Pick) {
	w, h := ps.fbW, ps.fbH
	if w <= 0 || h <= 0 {
		w, h = 1024, 768
	}
	cam := rendering.NewCamera(ps.pv.pose, w, h)
	vp := cam.ViewProj()
	eye := cam.EyePosition()
	var units []input.ScreenUnit
	add := func(rec int32, pos [3]float32, friendly, neutral bool) {
		center := mgl32.Vec3{pos[0], pos[1], pos[2] + 40}
		x, y, ok := project(vp, center, w, h)
		if !ok {
			return
		}
		d := center.Sub(eye).Len()
		units = append(units, input.ScreenUnit{Recno: rec, X: x, Y: y, Radius: float32(h) * 40 / d, Depth: d, Friendly: friendly, Neutral: neutral, Pos: pos})
	}
	add(ps.recno, ps.pos, true, false)
	nation := ps.heroNation()
	for _, a := range ps.mp.actors {
		other := ps.unitNation(a.recno, a.nation)
		friendly := other == nation
		add(a.recno, a.pos, friendly, !friendly && !ps.nationsHostile(nation, other))
	}
	ps.fillTypeIDs(units)
	ground, onMap := ps.groundUnder(cam, float32(f.CursorX), float32(f.CursorY), w, h)
	items := ps.rtsScreenItems(vp, eye, w, h) // kind 2 candidates (rts_items.go)
	return units, input.PickAt(float32(f.CursorX), float32(f.CursorY), units, items, ground, onMap)
}

func project(vp mgl32.Mat4, p mgl32.Vec3, w, h int) (float32, float32, bool) {
	c := vp.Mul4x1(p.Vec4(1))
	if c[3] <= 0 {
		return 0, 0, false
	}
	nx, ny := c[0]/c[3], c[1]/c[3]
	return (nx + 1) / 2 * float32(w), (1 - ny) / 2 * float32(h), true
}

// groundUnder marches the cursor ray against the stage's ground height.
func (ps *playSession) groundUnder(cam rendering.Camera, x, y float32, w, h int) ([3]float32, bool) {
	if nav, _ := ps.mp.navAt(ps.pos); nav == nil {
		return [3]float32{}, false
	}
	inv := cam.ViewProj().Inv()
	nx, ny := 2*x/float32(w)-1, 1-2*y/float32(h)
	near := inv.Mul4x1(mgl32.Vec4{nx, ny, -1, 1})
	far := inv.Mul4x1(mgl32.Vec4{nx, ny, 1, 1})
	if near[3] == 0 || far[3] == 0 {
		return [3]float32{}, false
	}
	a := near.Vec3().Mul(1 / near[3])
	b := far.Vec3().Mul(1 / far[3])
	dir := b.Sub(a)
	length := dir.Len()
	if length == 0 {
		return [3]float32{}, false
	}
	dir = dir.Mul(1 / length)
	above := func(t float32) bool {
		p := a.Add(dir.Mul(t))
		h, _ := ps.mp.gridHeightAt(p[0], p[1])
		return p[2] > h
	}
	const step = 16
	prev := float32(0)
	for t := float32(step); t <= length; t += step {
		if !above(t) {
			lo, hi := prev, t
			for i := 0; i < 20; i++ {
				mid := (lo + hi) / 2
				if above(mid) {
					lo = mid
				} else {
					hi = mid
				}
			}
			p := a.Add(dir.Mul(hi))
			g, ok := ps.mp.groundFunc()(p[0], p[1], p[2])
			if !ok {
				return [3]float32{}, false
			}
			return [3]float32{p[0], p[1], g}, true
		}
		prev = t
	}
	return [3]float32{}, false
}
