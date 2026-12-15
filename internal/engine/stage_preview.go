package engine

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
	"joanofarc/internal/world"
)

// actorPivotHeight lifts the camera pivot above the -actor's feet.
const actorPivotHeight = 40

// stagePreview holds the M2 interactive static-stage renderer and orbit camera
// state attached to Engine when -stage is passed on the command line.
type stagePreview struct {
	stage   *rendering.StaticStage
	pose    rendering.Pose
	minute  float32
	weather rendering.WeatherOverride
	actor   *actorPreview   // M5: optional animated character (-actor)
	mission *missionPreview // M7: populated units (-mission)
	play    *playSession    // M3/VS1: player control (-play)
	voice   *dialogVoice
	caption *ui.Caption
	hud     *hudRuntime   // M11 in-mission UI (-hud, default on for windowed play)
	flow    *missionFlow  // game over, ending, quit fade and the front-end hooks
	objs    *worldObjects // structures, ground items, grass (world_objects.go)
	// cull is the frame's view-frustum cull of the actor planes (render_cull.go);
	// off unless refreshActorsFor armed it for the frame's camera.
	cull viewCull
	// day is the mission time of day (daytime.go); nil in a plain stage
	// preview. lightOverride: -light-stage pins the scene's stage.
	day           *dayClock
	lightOverride bool
	// fx is the frame's actor effect context (render_actor_fx.go).
	fx actorFX
}

// refreshActors hands the populated units and the -actor to the scene, all
// of them (captures and previews whose camera differs from the window's).
func (pv *stagePreview) refreshActors() {
	pv.cull.reset(false, rendering.Camera{}, 0, 0)
	pv.syncActorFX(false)
	pv.buildActors()
}

// refreshActorsFor is refreshActors for a frame rendered with cam into a
// winW x winH target: actors outside its view frustum are not posed or drawn.
func (pv *stagePreview) refreshActorsFor(cam rendering.Camera, winW, winH int) {
	pv.cull.reset(true, cam, winW, winH)
	pv.syncActorFX(true) // the frame's trail step
	pv.buildActors()
}

func (pv *stagePreview) buildActors() {
	// The list is rebuilt every frame into last frame's backing array: the
	// scene reads it only while drawing that frame.
	if pv.play != nil {
		pv.play.nodeScenes.sync() // node_scene.go: the loaded neighbour nodes
	}
	planes := pv.stage.Scene.Actors[:0]
	if pv.mission != nil {
		pv.mission.fx = &pv.fx
		planes = pv.mission.culledPlanes(planes, &pv.cull)
	}
	if pv.actor != nil {
		first := len(planes)
		planes = pv.actor.planes(planes)
		planes = pv.heroFX(planes, first)
	}
	planes = pv.objs.planes(planes)
	pv.stage.Scene.Actors = planes
}

// advanceActors runs dtMs of animation and movement; the camera pivot follows
// a walking -actor.
func (pv *stagePreview) advanceActors(dtMs int) {
	if pv.actor != nil && (pv.mission == nil || pv.mission.walker == nil) {
		pv.actor.advance(dtMs)
	}
	if pv.mission != nil {
		if wk := pv.mission.walker; wk != nil {
			wk.ap.anim.Advance(dtMs)
		}
		pv.mission.advance(dtMs)
		if wk := pv.mission.walker; wk != nil {
			p := wk.mover.Pos
			pv.pose.PivotX, pv.pose.PivotY, pv.pose.PivotZ = p[0], p[1], p[2]+actorPivotHeight
		}
	}
}

// attachStagePreview is the boot-time shortcut (-stage, -mission, -play): it
// builds the scene and the play session, registers them as mode 9 and requests
// it, bypassing the movies and the main menu.
func (e *Engine) attachStagePreview(opts BootOptions) error {
	return e.attachMission(opts, true)
}

// attachMission builds the stage preview / play session for opts and registers
// it as the mode 9 handler (ModeMission). request selects whether mode 9 is
// requested at once (the boot shortcut) or left to the loading screen (mode 12,
// phase 8). The previous mission must have been torn down (closePreview).
func (e *Engine) attachMission(opts BootOptions, request bool) error {
	phases, err := e.attachMissionPhases(opts, request)
	if err != nil {
		return err
	}
	for _, ph := range phases {
		if err := ph.run(); err != nil {
			return err
		}
	}
	return nil
}

// missionPhase is one slice of the mission build with the loading-screen
// progress value (0..100) reached once it is done.
type missionPhase struct {
	name string
	pct  int
	run  func() error
}

// attachMissionPhases is attachMission cut into sequential phases (world and
// script, terrain/stage, unit spawn, play session and script init, final
// wiring) that the loading screen runs one per frame. The phases share their
// state through closure variables and run in this fixed order, so the result is
// the same as one blocking call (deterministic, no RNG order change).
func (e *Engine) attachMissionPhases(opts BootOptions, request bool) ([]missionPhase, error) {
	if opts.Stage == "" && opts.Mission == 0 {
		return nil, nil
	}
	if opts.Play && opts.Actor == "" {
		opts.Actor = "JOAN_OF_ARC"
	}
	if e.FS == nil {
		return nil, fmt.Errorf("engine: -stage %q requires a mounted game data directory (-data or JOA_DATA_DIR)", opts.Stage)
	}

	var mw *world.World
	var mst *world.Stage
	var scenario *missionScript
	var scriptedHero *entities.Unit
	var ss *rendering.StaticStage
	var pose rendering.Pose
	var pv *stagePreview
	var phases []missionPhase
	add := func(name string, pct int, run func() error) {
		phases = append(phases, missionPhase{name, pct, run})
	}
	add("world", 12, func() error {
		if opts.Mission > 0 {
			requestedStage := opts.Stage
			var err error
			if mw, mst, err = e.loadMissionWorld(&opts); err != nil {
				return err
			}
			if opts.MissionScript != "" {
				host, err := newUnitsHost(e.FS, entities.NewWorldEntities())
				if err != nil {
					return err
				}
				host.Levels = e.LevelTable
				if e.fe != nil {
					host.Carry = e.fe.carry // the campaign profile (carry_over.go); nil outside the front end
				}
				// 0x590540 on the one global stream (0xA45FA8): the script's
				// random_number and search_for_unit draw from the sim RNG (i21).
				simRand := func(n int) int { return int(e.RNG.Sim.Intn(int32(n))) }
				host.SearchRand = simRand
				// The treasure draws share that stream [C: dis 0x4F8B79 (the
				// 0x4F8550 rand(100) roll), dis 0x464056 (the 0x464030 list
				// draw)]: they run at unit creation (mission seeding, script
				// spawns) and at the death / box re-roll, in sim order.
				host.DropRand = simRand
				scenario, err = newMissionScript(opts.MissionScript, e.FS.ReadFile, mw, host, e.RNG.Sim.Seed(), e.Logger, e.Paused,
					func(c *gscript.Config) { c.Rand = simRand })
				if err != nil {
					return err
				}
				scenario.State().CutMoveMs = cutMoveMs(e.FS)
				scenario.State().CameraTrackMs = stageCameraTrackMs(e.FS, mw)
				// With the UI attached the player closes the brief, buy and letter
				// interfaces (dialog waits keep their deterministic reveal, i8).
				scenario.State().ManualModal = opts.HUD
				scriptedHero, err = scenario.selectHero(opts.Actor)
				if err != nil {
					return err
				}
				if requestedStage == "" {
					if st := mw.StageAt(scriptedHero.X, scriptedHero.Y); st != nil {
						mst = st
						opts.Stage = st.Node.Name
					}
				}
			}
		} else if opts.WalkTo != "" {
			return fmt.Errorf("engine: -walk-to needs -mission")
		}
		return nil
	})

	add("stage", 25, func() error {
		var err error
		// A mission lights the stage from the world's .day (0x4A5020 ->
		// 0x4A7450), not from the stage's own .day.
		var day *resources.DaySchedule
		if mw != nil {
			day = mw.Day
		}
		// A played mission takes the shadow / water levels from CONFIG.DAT
		// +0x9C..+0x9E (render_config.go); -stage alone keeps the flags.
		shadowLv, waterLv, embm := e.missionRenderLevels(opts, mw != nil)
		ss, err = rendering.LoadStaticStage(e.Window.RenderDevice(), e.FS, rendering.StaticStageOptions{
			Stage:          opts.Stage,
			LightStage:     opts.LightStage,
			WaterLevel:     waterLv,
			WaterEMBM:      embm,
			ShadowLevel:    shadowLv,
			EnableGrass:    true,
			TextureQuality: e.textureQuality(), SetTextureQuality: true,
			PropModel: e.stagePropModel(), // world_props.go
			PropDecor: e.stagePropDecor(), // world_props.go: class 6 sector fade
			Day:       day,
		})
		if err != nil {
			return err
		}
		if mw != nil {
			// The mission view (0x5615C0) runs the per-frame fog and far clip
			// machine 0x5634E0 from the CONFIG.DAT view distance.
			ss.Scene.Fog = e.missionFog()
		}

		pose = ss.DefaultPose()
		if opts.Pose != "" {
			pose, err = rendering.ParsePoseString(opts.Pose)
			if err != nil {
				ss.Close()
				return err
			}
		}

		// Play without -pose: start where the mission script puts the hero.
		if scriptedHero != nil && opts.Pose == "" {
			if !mst.Contains(scriptedHero.X, scriptedHero.Y) {
				ss.Close()
				return fmt.Errorf("engine: scripted hero is outside stage %q", mst.Node.Name)
			}
			pose.PivotX, pose.PivotY = mst.ToLocal(scriptedHero.X, scriptedHero.Y)
			pose.PivotZ = scriptedHero.Z
			opts.ActorHeading = scriptedHero.Heading
		} else if opts.Play && opts.Pose == "" && mw != nil {
			if p, h, ok := scriptStart(e.FS, mw, opts.Actor); ok && mst.Contains(p[0], p[1]) {
				lx, ly := mst.ToLocal(p[0], p[1])
				pose.PivotX, pose.PivotY, pose.PivotZ = lx, ly, p[2]
				opts.ActorHeading = h
				e.Logger.Info("play spawn from mission script", "script", mw.Step.ScriptFileName, "unit", opts.Actor,
					"world", fmt.Sprintf("%.0f,%.0f,%.1f", p[0], p[1], p[2]), "heading", h)
			}
		}

		minute := opts.Minute
		if minute <= 0 {
			minute = 720 // noon
		}
		pv = &stagePreview{
			stage:         ss,
			pose:          pose,
			minute:        minute,
			weather:       rendering.WeatherNone,
			lightOverride: opts.LightStage != "",
		}
		if mw != nil {
			// A mission runs the time of day from set_game_start_date
			// (0x659550 -> 0x4A5630 snap; daytime.go).
			var ws *gscript.WorldState
			if scenario != nil {
				ws = scenario.State()
				if opts.Minute <= 0 {
					minute = worldDayMinute(ws)
				}
			}
			var sched *resources.DaySchedule
			if ss.Scene.Lights != nil {
				sched = ss.Scene.Lights.Schedule
			}
			pv.day = newDayClock(sched, minute)
			if ws != nil {
				ws.DaySnap = false
				if ws.DayClock {
					ws.DayMinute = minute
				}
			}
			pv.syncDayLight(ws)
		}
		e.preview = pv
		return nil
	})

	add("units", 36, func() error {
		if opts.Actor != "" {
			ap, err := e.loadActorPreview(ss, opts, pose)
			if err != nil {
				return err
			}
			pv.actor = ap
			// The camera orbits the actor: pivot at its chest height.
			pv.pose.PivotZ = ap.groundZ + actorPivotHeight
		}

		if mw != nil {
			mp, err := e.loadMissionPreview(ss, mw, mst, opts, scenario)
			if err != nil {
				return err
			}
			pv.mission = mp
			if opts.Pose == "" && opts.Actor == "" && len(mp.actors) > 0 {
				// Look at the first placed unit.
				c := mp.actors[0].model.Col(3)
				pv.pose.PivotX, pv.pose.PivotY, pv.pose.PivotZ = c[0], c[1], c[2]+actorPivotHeight
			}
			if opts.WalkTo != "" {
				if pv.actor == nil {
					return fmt.Errorf("engine: -walk-to needs -actor")
				}
				goal, err := parseWalkTo(opts.WalkTo)
				if err != nil {
					return err
				}
				if err := mp.startWalk(pv.actor, pv.actor.unit, goal, e); err != nil {
					return err
				}
			}
			// Warm-up to -anim-ms for idles and the walker (the -actor alone
			// was already warmed up by loadActorPreview).
			for tick, elapsed := uint64(0), 0; elapsed < opts.AnimMs; tick++ {
				dt := int(TickDeltaMS(tick))
				if mp.walker != nil {
					mp.walker.ap.anim.Advance(dt)
				}
				mp.advance(dt)
				elapsed += dt
			}
			if wk := mp.walker; wk != nil {
				p := wk.mover.Pos
				pv.pose.PivotX, pv.pose.PivotY, pv.pose.PivotZ = p[0], p[1], p[2]+actorPivotHeight
			}
		}
		return nil
	})

	add("play", 48, func() error {
		if opts.Play {
			if !opts.Headless && opts.CaptureOut == "" && e.Audio == nil {
				if std, err := resources.LoadSTDSet(e.FS); err == nil {
					e.initAudio(std)
				}
			}
			ps, err := e.startPlay(pv, opts)
			if err != nil {
				return err
			}
			pv.play = ps
			e.applyFrontEndDifficulty(ps)
			ps.fbW, ps.fbH = e.Window.FramebufferSize()
			if opts.HUD {
				if pv.hud, err = newHUD(e, ss.Scene, pv.mission); err != nil {
					return fmt.Errorf("engine: initialize HUD: %w", err)
				}
			}
			if pv.hud != nil {
				pv.hud.scenario = ps.scenario
				e.wireFrontEndHooks(pv.hud)
				warmHUDText(pv.hud.assets)
				hud := pv.hud
				ps.mm.click = func(px, py float64) (float32, float32, bool, bool) { return hud.minimapClickAt(ps, px, py) }
				ps.mm.hasMap = func() bool { return hud.minimapLoaded(ps) }
				ps.mm.window = func(x, y float32) bool { return hud.minimapWindowHolds(ps, x, y) }
			}
			if pv.mission != nil && pv.mission.script != nil {
				ps.wireProgress(pv.mission.script, pv.hud)
				ps.wireGameHooks(pv.mission.script, pv.hud)
			}
			// Warm-up (-anim-ms) with no input, e.g. to capture a cut-scene frame.
			for tick, elapsed := uint64(0), 0; elapsed < opts.AnimMs; tick++ {
				dt := int(TickDeltaMS(tick))
				pv.mission.advanceUnits(dt)
				ps.tick(dt)
				if scenario != nil && scenario.failure != nil {
					return scenario.failure
				}
				elapsed += dt
			}
		} else if opts.Scheme != "" || opts.Track != "" {
			return fmt.Errorf("engine: -scheme and -track need -play")
		}
		return nil
	})

	add("finish", 52, func() error {
		pv.objs = e.newWorldObjects(pv)
		pv.refreshActors()

		e.Logger.Info("loaded M2 static stage preview",
			"stage", ss.Prefix,
			"terrain_batches", len(ss.Scene.Terrain.Batches),
			"props", ss.PropsLoaded,
			"props_missing", ss.PropsMissing,
			"anti_portals", len(ss.Scene.AntiPortals),
			"pose", pose.Format(),
		)

		// One-shot frame capture mode (-capture out.png|out.bmp).
		if opts.CaptureOut != "" {
			w, h := e.Window.FramebufferSize()
			if pv.play != nil && opts.Pose != "" {
				// -play places the camera behind the hero; an explicit -pose
				// still frames the capture (ground checks away from the hero).
				if p, err := rendering.ParsePoseString(opts.Pose); err == nil {
					pv.pose = p
				}
			}
			cam := rendering.NewCamera(pv.pose, w, h)
			if pv.play != nil {
				pv.play.devCapture(cam) // JOA_GLOW_MS / JOA_RTS_GHOST (particles_dev.go)
			}
			pv.refreshActorsFor(cam, w, h) // the frame's cull, as in play
			pv.syncWeather()
			pv.syncSky(e)
			rgba, stats, err := pv.stage.Scene.CaptureRGBA(cam, w, h, pv.renderMinute(), pv.weather, e.Rules)
			if err != nil {
				return fmt.Errorf("engine: capture %s: %w", opts.CaptureOut, err)
			}
			if err := rendering.WriteCaptureFile(opts.CaptureOut, w, h, rgba); err != nil {
				return fmt.Errorf("engine: write capture %s: %w", opts.CaptureOut, err)
			}
			e.Logger.Info("captured stage frame",
				"out", opts.CaptureOut,
				"size", fmt.Sprintf("%dx%d", w, h),
				"light", stats.ActiveLightStage,
				"opaque_draws", stats.OpaqueDraws,
				"actor_draws", stats.ActorDraws,
				"grass_draws", stats.GrassDraws,
				"planes_culled", stats.PlanesCulled,
				"units_culled", pv.cull.units,
			)
			e.QuitRequested = true
			e.Window.SetShouldClose(true)
			return nil
		}
		if scenario != nil {
			if pv.hud == nil { // the UI's own dialog box replaces the plain caption
				caption, err := ui.NewCaption()
				if err != nil {
					return fmt.Errorf("engine: initialize dialog captions: %w", err)
				}
				pv.caption = caption
			}
			if e.Audio != nil {
				pv.voice = newDialogVoice(e.Audio, e.FS.ReadFile, e.Logger)
				if e.Audio.Voice != nil {
					e.Audio.Voice.Close()
					e.Audio.Voice = nil
				}
				if e.Audio.Sys != nil {
					e.Audio.Sys.ClearVoices()
				}
				if vb, err := resources.OpenVoiceBanks(e.FS, scenario.voiceBankNames()); err == nil {
					e.Audio.Voice = vb
				}
			}
		}

		// The mission (or the interactive 3D stage preview) is mode 9. The play
		// flow (game over, ending, quit fade, front-end hooks) hangs off pv.flow.
		pv.flow = e.newMissionFlow(pv, scenario)
		e.Modes.Register(ModeMission, ModeFuncs{
			OnEnter: func(_ Mode) {
				e.SetSpeed(1) // 0x75F180 phase 8: SetSpeed(1.0)
				e.Logger.Info("interactive M2 stage preview active (WASD/Arrows move, Q/E rotate, R/F pitch, Z/X or wheel zoom, RMB drag orbit, 1-4 time-of-day, F12 save 512x256 BMP, Esc quit)")
			},
			OnExit: func(_ Mode) { e.closePreview() },
			OnInput: func(in platform.InputSnapshot) {
				if pv.flow != nil && pv.flow.input(in) {
					return // game over owns the frame
				}
				if pv.play != nil {
					if e.devInput(in, scenario, pv.play) {
						return // the console prompt takes the frame (0x45BC10)
					}
					if pv.hud != nil && pv.hud.input(in, scenario, pv.play) {
						return // a page or modal owns the input; the world is paused
					}
					pv.play.feed(in)
				}
			},
			OnUpdate: func(dtMS int64, in platform.InputSnapshot) {
				if pv.flow != nil {
					pv.flow.update(dtMS)
				}
				if pv.play != nil {
					scenario.stepRealPlay(dtMS) // 0x4E5FC0 l.12-14: before the speed gate
					if e.CloseConfirm {
						return // sys+0x151: world, mission UI and music director stop (0x4E5FC0)
					}
					if pv.hud != nil {
						pv.hud.update(dtMS, scenario) // UI stays alive while paused
					}
					if e.Paused() {
						if pv.play.rts.Active {
							pv.play.rts.CancelDrag() // 0x42F700: ctl+0x1235 = 0 while paused
						}
						// SetPaused (speed 0): 0x4E5FC0 skips the world block, but
						// the music director 0x4E6FE0 and the sound system still
						// run on the real dt (i5 Q5/Q8).
						pv.play.stepAudio(int(dtMS), false)
						return
					}
					pv.mission.advanceUnits(int(dtMS))
					pv.play.tick(int(dtMS))
					if scenario != nil && scenario.failure != nil {
						e.QuitRequested = true
					} else if pv.voice != nil {
						pv.voice.sync(scenario.State(), scenario.Clock())
					}
					return
				}
				pv.updateCamera(float32(dtMS)/1000.0, in, e)
				pv.advanceActors(int(dtMS))
			},
			OnRender: func(w platform.Window) {
				fbW, fbH := w.FramebufferSize()
				culledPose := pv.pose
				pv.refreshActorsFor(rendering.NewCamera(culledPose, fbW, fbH), fbW, fbH)
				if pv.play != nil {
					pv.play.fbW, pv.play.fbH = fbW, fbH
				}
				if pv.hud != nil && pv.play != nil {
					pv.hud.draw(pv.play, scenario, int(e.RenderDT()*1000))
				}
				if pv.caption != nil && pv.hud == nil {
					pv.caption.Draw(pv.stage.Scene, scenario.captionText())
				}
				if pv.flow != nil {
					pv.flow.overlay() // game over panel, quit fade: over the HUD
				}
				if pv.pose != culledPose {
					pv.refreshActors() // the camera moved since the cull: draw every actor
				}
				cam := rendering.NewCamera(pv.pose, fbW, fbH)
				pv.syncWeather()
				pv.syncSky(e)
				if _, err := pv.stage.Scene.RenderFrame(cam, fbW, fbH, e.RenderDT(), pv.renderMinute(), pv.weather, e.Rules); err != nil {
					e.Logger.Error("stage render error", "err", err)
				}
				if pv.play != nil && pv.play.shot.pending {
					// 0x603B20: the queued capture of action 0x37 (screen_capture.go).
					dev := w.RenderDevice()
					if p, err := pv.play.flushScreenshot(func() (int, int, []byte) {
						if dev == nil {
							return 0, 0, nil
						}
						dev.BindFramebuffer(0)
						return fbW, fbH, dev.ReadPixelsRGBA(0, 0, fbW, fbH)
					}); err != nil {
						e.Logger.Warn("screen capture failed", "err", err)
					} else if p != "" {
						e.Logger.Info("screen captured", "file", p)
					}
				}
			},
		})
		if request {
			e.Modes.Request(ModeMission)
		}
		return nil
	})
	return phases, nil
}

// syncWeather picks the special.lgt stage of the frame: the Lightning stage
// while a bolt flashes (0x614760 swaps the fog / scatter record on 0x68C570,
// and the fog colour is the clear colour, so the sky lights up), else the
// Rain / Snow stage of the day cycle's weather. The stage blends in over
// 60 game minutes at weight Percentage/100 (0x4C02B0, rendering/lighting_weather.go),
// (i58 Q9: the Lightning stage swaps only the fog colour and scatter, the
// sun and ambient stay; rendering.Evaluate does that). A preview without a play session keeps its weather.
func (pv *stagePreview) syncWeather() {
	ps := pv.play
	if ps == nil {
		return
	}
	switch {
	case ps.lightning != nil && ps.lightning.l.Flashing():
		pv.weather = rendering.WeatherLightning
	case ps.raining():
		pv.weather = rendering.WeatherRain
	case ps.snowing():
		pv.weather = rendering.WeatherSnow
	default:
		pv.weather = rendering.WeatherNone
	}
}

func (pv *stagePreview) updateCamera(dt float32, in platform.InputSnapshot, e *Engine) {
	if dt <= 0 {
		return
	}
	speed := float32(360.0)
	if in.IsKeyDown(platform.KeyLeftShift) || in.IsKeyDown(platform.KeyRightShift) {
		speed *= 3.0
	}

	// Heading 0° = +X, 90° = +Y.
	rad := float64(pv.pose.HDirDeg) * math.Pi / 180.0
	fx, fy := float32(math.Cos(rad)), float32(math.Sin(rad))
	rx, ry := fy, -fx

	if in.IsKeyDown(platform.KeyW) || in.IsKeyDown(platform.KeyUp) {
		pv.pose.PivotX += fx * speed * dt
		pv.pose.PivotY += fy * speed * dt
	}
	if in.IsKeyDown(platform.KeyS) || in.IsKeyDown(platform.KeyDown) {
		pv.pose.PivotX -= fx * speed * dt
		pv.pose.PivotY -= fy * speed * dt
	}
	if in.IsKeyDown(platform.KeyD) || in.IsKeyDown(platform.KeyRight) {
		pv.pose.PivotX += rx * speed * dt
		pv.pose.PivotY += ry * speed * dt
	}
	if in.IsKeyDown(platform.KeyA) || in.IsKeyDown(platform.KeyLeft) {
		pv.pose.PivotX -= rx * speed * dt
		pv.pose.PivotY -= ry * speed * dt
	}

	rotSpeed := float32(90.0)
	if in.IsKeyDown(platform.KeyQ) {
		pv.pose.HDirDeg += rotSpeed * dt
	}
	if in.IsKeyDown(platform.KeyE) {
		pv.pose.HDirDeg -= rotSpeed * dt
	}
	if in.IsKeyDown(platform.KeyR) {
		pv.pose.VDirDeg += rotSpeed * 0.6 * dt
	}
	if in.IsKeyDown(platform.KeyF) {
		pv.pose.VDirDeg -= rotSpeed * 0.6 * dt
	}
	if in.MouseDown[platform.MouseRight] {
		pv.pose.HDirDeg -= float32(in.MouseDX) * 0.25
		pv.pose.VDirDeg += float32(in.MouseDY) * 0.25
	}
	if pv.pose.VDirDeg < -80 {
		pv.pose.VDirDeg = -80
	}
	if pv.pose.VDirDeg > 85 {
		pv.pose.VDirDeg = 85
	}

	if in.IsKeyDown(platform.KeyZ) {
		pv.pose.Distance -= speed * dt
	}
	if in.IsKeyDown(platform.KeyX) {
		pv.pose.Distance += speed * dt
	}
	if in.ScrollY != 0 {
		pv.pose.Distance -= float32(in.ScrollY) * 60.0
	}
	if pv.pose.Distance < 50 {
		pv.pose.Distance = 50
	}
	if pv.pose.Distance > 3500 {
		pv.pose.Distance = 3500
	}

	// Quick time-of-day hotkeys (1=dawn, 2=noon, 3=dusk, 4=night).
	switch {
	case in.IsKeyPressed(platform.Key1):
		pv.minute = 360
		pv.stage.Scene.ForcedLightStage = ""
		pv.jumpDay()
	case in.IsKeyPressed(platform.Key2):
		pv.minute = 720
		pv.stage.Scene.ForcedLightStage = ""
		pv.jumpDay()
	case in.IsKeyPressed(platform.Key3):
		pv.minute = 1080
		pv.stage.Scene.ForcedLightStage = ""
		pv.jumpDay()
	case in.IsKeyPressed(platform.Key4):
		pv.minute = 1400
		pv.stage.Scene.ForcedLightStage = ""
		pv.jumpDay()
	case in.IsKeyPressed(platform.KeyF12):
		pv.refreshActors() // the last frame's list is culled for the window's aspect
		cam := rendering.NewCamera(pv.pose, rendering.SavePreviewWidth, rendering.SavePreviewHeight)
		pv.syncWeather()
		bmp, err := pv.stage.Scene.RenderSavePreviewBMP(cam, pv.renderMinute(), pv.weather, e.Rules)
		if err == nil {
			out := filepath.Join(e.Config.SaveDir, "preview.bmp")
			_ = os.MkdirAll(e.Config.SaveDir, 0o755)
			if err := os.WriteFile(out, bmp, 0o644); err == nil {
				e.Logger.Info("saved 512x256 preview BMP", "path", out, "bytes", len(bmp))
			}
		}
	}
}

// missionFog is the mission view's fog and far clip state (0x5615C0 sets the
// clamp flag; 0x5634E0 reads the CONFIG.DAT view distance each frame).
func (e *Engine) missionFog() *rendering.FogDistance {
	return rendering.NewFogDistance(float32(e.configDat().ViewDistance()))
}
