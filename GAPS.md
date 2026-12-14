# Doc-vs-Go gap audit (2026-12-13, tree at 799f25c)

This report compares the reverse-engineering record (`docs/`, `docs/ghidra/`, with `docs/ghidra/FACTS.md` and `docs/ghidra/REMAINING.md` as the settled summaries) against the Go port in `internal/`, `cmd/` and `tools/`. Paths in the tables are relative to the repository root; `internal/` is omitted where the package path is unambiguous (`engine/play.go` means `internal/engine/play.go`).

## 1. Executive Summary

| Category | Count | Exact or estimated |
|---|---|---|
| Researched & Wired | about 3,300 item-group hits (3,307 gross) | Estimated, with heavy overlap (see below) |
| Implemented but Unwired (dead code) | 49 rows in section 2 (21 with no caller, 28 called only from tests), covering 292 Go symbols (162 unreferenced plus 130 test-only) | Exact: deduped rows and symbol lines in this report |
| Stubbed / Partial | 93 rows in section 3 (81 functional gaps, 12 deliberate port deviations) | Exact: deduped rows in this report |
| Researched in Docs but Missing in Go | 36 rows in section 4 | Exact: deduped rows in this report |
| In Go but Missing from Docs | 10 rows in section 4.1 | Exact, but taken from the Go-side pass without rechecking |
| Open / unverified (section 5) | 83 rows (78 open in the docs, 5 parity-audit residue) | Exact: deduped rows in this report |

**How the wired total was obtained.** It is the sum of the WIRED counts that the 12 doc-chunk workers reported. Each worker counted item groups (one researched rule or function family), not individual constants. The same rule is often counted three times: once in its report, once in FACTS.md and once in REMAINING.md. The sum is therefore an upper bound and is not deduplicated. The figures per source are:

| Source | WIRED | Method |
|---|---|---|
| R1 (g3..h7 reports) | 165 | per group, grep plus non-test caller |
| R2 (h6, h7, i1, i10..i16) | 144 | per group |
| R3 (i18..i30e) | 159 | per group, spot-checked |
| R4 (i31..i38) | 120 | per group |
| R5 (i39..i52) | 150 | estimated (sampled) |
| R6 (i53..i65) | 232 | estimated; about 70 % of items checked |
| R7 (i66..i69, i7) | 175 | per group |
| F1 (FACTS.md 1-724) | 643 | address cited in non-test Go; callers opened for about 40 |
| F2 (FACTS.md 725-1448) | 585 | address or keyword hit; callers not traced for every line |
| D1 (docs 00-09, 11) | 112 | estimated (sampled) |
| D2 (docs/subsystems) | 162 | estimated (sampled) |
| D3 (doc 10, m9-audit, ui-flow-audit, parity-audit, REMAINING.md) | 660 | estimated (sampled) |
| Reclassified to wired by this audit | +6 | order cancel bodies, scenario list cap 31, max-EP raise-by-delta, RTS cursor kind 2, sound variant by unit id, AM2 clip effects |

By domain (worker sums): combat 536, ai 468, script 263, ui 669, render 312, audio 146, save 252, formats 163, world 279, other 245.

**Method and coverage.**
- I read all 14 worker outputs in full. I deduplicated their lines by address, symbol and Go file:line. Where chunks disagreed, I opened the Go code and the doc, and the later doc won.
- Each of the 274 UNWIRED, PARTIAL or MISSING worker lines was checked by a script. The script confirmed that the cited Go file and line exist; all 274 citations resolved, with no missing file and no line past the end of a file. It also checked whether the cited window contains a TODO, `[H]`, `[PORT]`, "not ported" or a stub return: 129 did, 107 did not, and 38 cite no Go code (MISSING lines). I opened every line in the "did not" group that I kept, except the low-value UI art rows marked "not opened" in section 3.
- Dead-code detection used grep only. There is no reachability tool (no `deadcode`, no call graph). For each of the 294 DEAD_UNWIRED or TEST_ONLY lines in the Go-side pass, I counted whole-word, non-comment occurrences of the symbol name in non-test `.go` files under `internal/`, `cmd/`, `tools/` and `tests/`, excluding `.claude/worktrees/`. A symbol was kept when the only occurrence was its definition.
- The 11 symbols with more occurrences than their definition were opened by hand. Three were dropped: `BaseHost` is embedded in `engine/world_host.go:17` and `engine/spawn.go:30`, and `ModeSkipToMission` and `ModeNextMissionHop` are used in `engine/mode.go:60,99` and `engine/frontend.go:88,392`. Eight were kept because their other hits are string labels or comments, not calls.
- There is no reflection (`reflect.` or `MethodByName`) in non-test code.
- Interface satisfaction: grep for a method name also finds interface declarations in the repo, so a count of 1 rules out an in-repo interface. None of the kept method names matches a standard-library interface.
- Build tags: only `internal/platform` has tagged files, and none of the kept symbols lives in a tagged file.
- Lines dropped as false positives or NA: 13 (list in section 5.3).
- From the 2026-12 parity audit, a further 12 claims that D3 had left unverified were found fixed by commit a75c53e. They were removed from the unverified list.

**Not rechecked by me:**
- The ~3,300 wired item groups. They were taken from the workers, and F1 and F2 rest mostly on address citations.
- The 10 UNDOCUMENTED rows of section 4.1.
- The `[H]` or `[PORT]` comment rows in section 3 whose Go citation the script matched to a guess or not-ported marker. I accepted those from the comment text and opened only a sample: `workshop.go:113`, `facility_play.go:440-446`, `hero_actions.go:199-221`, `nits.go:78-80`, `brief_nav.go:12-16`, `hud_hold.go:38-41`, `ride_play.go:88-95`, `unique_drop.go:12-20`, `daytime.go:196-199`, `particles_hooks.go:236-239`, `armory.go:12-16`, `cutscene_camera.go:234-240`, `play.go:970-985`, `particles.go:434-438`, `blockers.go:3-9`, `path_share.go:118-126`.
- The OPEN rows in section 5. The workers had grepped FACTS.md and REMAINING.md for them. I re-grepped 24 keywords, which settled two items (0x42A2B0 moved to section 4, 0x6CD720 moved to section 3).
- About 30 of the 80 parity-audit claims, which neither D3 nor I rechecked one by one (section 5.2).

## 2. Implemented but Unwired (Dead Code)

### 2.1 No caller at all

| Domain | Feature/Symbol | `file.go:line` | Missing Call Site / Where It Should Hook In |
|---|---|---|---|
| combat | `HeroCameraTurnDeg` (30), `HeroTurnAngDeg` (TURN_ANG 6) | `physics/movement.go:188-189` | Superseded by `physics.AirSteer` (`physics/mounted.go:46`, used at `engine/hero_t5.go:165`). Use `HeroTurnAngDeg` in the mounted TURN_ANG clamp (section 3, combat) or delete. |
| ai | `playState.rebind` hook field, never assigned | `engine/play.go:122` (read `engine/game_host.go:145`) | The hero switch works through the fallback `swapControlled` / `rebindState` (`game_host.go:149-150`). Delete the field or assign it; no behaviour is missing. |
| script / audio | `AttentionVoice` map (`set_attention_call_message_voice` 0x65CF80), written, never read | `gameplay/script/builtins_m8b.go:45,516-519` | The attention pop-up must play the voice once in state 4 (0x4ACE90 via 0x4CF0F0) and set the +0x1D latch. Hook it in `engine/nits.go` `attentionStack` when a pop-up opens. Pause and resume go through 0x49B5E0 / 0x49C080. |
| script / ui | `WorldState.KillIface`, set by start/end_kill_interface, never read; `FontKillCounter` const unused | `gameplay/script/builtins_world.go:318,1073-1080`; `ui/screens.go:57` | No draw. See the kill-panel row in section 4 (ui). |
| ui | `HeroSlot.Squad` never set (squad count box, average morale 0x6FFB40, majority class 0x6FFC40) | `engine/hud_strip.go:58-64` (literal has no `Squad`); read at `ui/hud.go:409,426` | In `heroStrip`, fill `Squad` = valid members of unit +0x33, mean morale +0x163 and majority class (i36 §3.7). |
| ui | `ui.Pause` single-slot type (DAT_00A500D2 / D0) | `ui/pages.go:82` | Dead. The live pause is `Engine.SetPaused` (`engine/engine.go:171`). Delete. |
| ui | SMS row constants `SMSEntering`..`SMSDestroyed` (rows 1..21) | `ui/sms.go:13-21` | Rows 11-14 and the WORKSHOP and SYSDET notices are missing producers (section 4, ui). The others are posted by literal row numbers elsewhere; switch those to the constants. |
| other: input | `ConfigDat.InputMethod` / `InvertMouse` / `RidingMode` / `RidingCameraAngle` (+0x6B, +0x73, +0x74, +0x76) and `Bindings()` (+0xB4 / +0xB5, 55 x 0x30) | `savecompat/config.go:352-355`, `:99` | The options UI writes these bytes but play never reads them. In `newPlay` (`engine/play.go:187-202`), copy them into the sampler and scheme. Apply stored bindings into `input.Bindings`; it currently comes from `joa.toml`, `engine/play.go:184`. |
| other: input | `Sampler.Sens` and `Sampler.InvertPitch` never assigned (CONFIG +0x6F, +0x73) | `input/frame.go:118,140-142`; read at `engine/bow_aim.go:303-306` | Same hook as the row above: set them from `configDat().MouseSensitivity()` / `InvertMouse()`. |
| other: input | `Sampler.Scoped` (mounted flag ctl+0xC4, look scale x0.4) | `input/frame.go:141` | Set each tick from the hero's mounted state in the play loop (`engine/ride_play.go`). |
| other: input | `Camera.Mounted` (follow pitch 15 deg when hero +0x1E2 != 0) | `input/camera.go:252` | Set from the ride state each frame in `engine/play.go`. Also listed at REMAINING.md:95. |
| other: input | `Camera.Valid`, the RTS validity probe 0x453930 (all four screen corners must see map ground; also gates zoom-out at edges) | `input/camera.go:178` (consumed at `:493`, `:677`) | Never assigned in `internal/engine`. Assign `ps.cam.Valid` in `engine/play.go` with a four-corner pick-ray test against the stage nav or terrain. |
| render | Per-pass material builders with no reference: `MinimapMaterial`, `ParticleQuadMaterial`, `ParticleAdditive`, `ParticleAlpha`, `SkyMaterial`, `LensFlareMaterial`, `MarkerMaterial`, `GlowMaterial`, `LightningFlashMaterial`, `UITextMaterial`, `CursorMaterial` | `rendering/material.go:496`; `rendering/particle_quads.go:244`; `rendering/passes.go:25,26,37,53,65,71,77,112,125` | The live scene uses its own shader keys (`scene.go`, `static_scene.go`, `shaders.go`), so these never feed a draw. Either route the passes through `Material` or delete. Lens flare, sun and moon, and slash trail are features in section 4. |
| render | `ShadowLightClearStencil` = 1 (per-light shadow pass 0x5F1637) | `rendering/passes.go:137` | No reader. `scene.go:427` clears the stencil to 0. Use it in `renderStencilShadows` if per-light clears matter. |
| render | `FogDistance.LOD` = End/4 (view +0xC8) | `rendering/passes.go:270` | Written each update, never read. Hook into model LOD selection. |
| render | Stencil z-pass shadow volumes: `PlacedModel.ShadowMesh` is never assigned, so `renderStencilShadows` never runs in play. CONFIG +0x9C / +0x9D / +0x9E (shadow, water reflection, bump water) never reach `Scene.Shadows.Level` / `Scene.Water.Level`. | `rendering/scene.go:72,484,515,531`; levels only from CLI flags at `engine/boot.go:51-53`, `engine/stage_preview.go:213-215` | The renderer exists. The engine must load `<name>#V.SMO` / `<name>#S.AM1`, assign `ShadowMesh` for casters (0x5F1CC0: level 3 all near casters, level 2 hero only, #V cutoff 2000), and set the levels from `ConfigDat` in the play session. |
| formats | `.pro` keys parsed, never read: `NeedCollision`, `SkipIntersectWithItem`, `HasPath`, `EnlargeSceneSector`, `HasEmitter`, `ItemUsage`, `BlurVertexCtr` | `resources/banks.go:40-48` | `NeedCollision` / `SkipIntersectWithItem` go to the arrow-structure test (`engine/destructible.go:275-283`). `HasPath` goes to the ground click and camera track (0x452830, 0x427D90). `BlurVertexCtr` goes to the slash trail. `ItemUsage` is BOTH for all 49 shipped items (low). |
| formats | `GameplayConfig` keys parsed, never read: `IdleCC` (IDLE_CC), `TurnAng` (TURN_ANG), `HorseWD` (HORSE_WD), `ArwAth` / `ArwTime` (ARW_ATH, ARW_TIME) | `resources/gameplay.go:87,98,109,143-144` | `TurnAng` goes to the mounted clamp (`engine/ride_play.go:88-95`). `HorseWD` goes to the walk/run rule (`physics/movement.go:122` uses WK_DIST for every unit; the rule is unconfirmed). `ArwAth` / `ArwTime` go to stuck arrows (section 4). The `IdleCC` consumer is unknown (section 5). |
| other | `DevFlags` fields (MIXEDVP, SOFTVP, SOFTBONE, FASTFLIP, super_cheat_mode, output_bmp, no_save_preview_pict, free_world_video_memory) are parsed and only logged | `engine/devflags.go:8-16`; logged at `engine/engine.go:407` | `NoSavePreviewPict` should gate the save-preview BMP writer (section 3, save). `OutputBMP` should pick the F10 screenshot format (section 4). `SuperCheatMode` should enable the debug hotkeys. The rest are GL-moot. |
| other (Go-only) | Unreferenced constants and enum members (no feature behind them): `ai/ids.go:67` ActionDownAtk; `ai/type2.go:39` t2TailNone; `engine/ai_play.go:165` aiActionDie; `engine/mode.go:50-53` ModeUnknown1/InitLoading/Unknown11/Unknown13 (aliases of original dead modes); `engine/mount_play.go:46` mountReachElephant; `engine/movies.go:31` movieLayer; `entities/entities.go:31,33,34,35` FacilityExtra*; `entities/unit.go:19,58,61-64,71` UnitOff*; `format/mapmarker/mapmarker.go:34-36`; `format/script/actions.go:11-12`; `format/text/dialogue.go:9`; `gameplay/script/builtins_units.go:236` uTrackObj; `input/scancode.go:24-42` (14 DIK*); `physics/ground.go:13`, `physics/movement.go:190-191`, `physics/projectile.go:53`; `rendering/camera.go:26`; `rendering/material.go:24-50,75,82,87,88,95,98` (25 D3D*/RS*/Combine* consts); `rendering/passes.go:139-140`; `rendering/scene.go:60` Plane2D; `rules/enhancer.go:33`; `savecompat/config.go:229,241,242,247,249,365-367`; `savecompat/names.go:50`; `savecompat/sav.go:13`; `savecompat/sections_h6.go:283`; `savecompat/sections_misc.go:33-35`; `ui/brief.go:90`, `ui/credits.go:15`, `ui/dialog.go:23`, `ui/element.go:7`, `ui/inventory.go:46`, `ui/mainmenu.go:61,71`, `ui/saveload.go:50`, `ui/screens.go:19,21,22,45,55`, `ui/victory.go:57`; `world/grass.go:44`, `world/nav.go:77`, `world/navbody.go:19` | as listed | None needed. These are table-completeness constants. Delete them or keep them as documentation. |
| other (Go-only) | Unreferenced functions and methods: `animation/affine.go:57` Affine.Translation; `audio/movie/player.go:133` Player.Elapsed; `audio/system.go:195` System.ClipCount; `engine/rng/rng.go:31` LCG.SetSeed; `engine/savegame.go:131` missingSaveState; `entities/entities.go:20` NationListPtrCounts; `entities/item.go:20` ItemClassExtraSize; `format/font/font.go:85` SpaceAdvance; `format/image/image.go:49` IsCompressed; `format/res/res.go:323` EntryReaderFold; `gameplay/script/builtins_world.go:448,451,512` DialogAdvancePending/ChooseDialog/DrainEvents; `platform/mixer.go:205` Mixer.Muted; `rendering/lightning.go:41` LightningBolt.TextureName; `rendering/scene.go:353` Scene.WhiteTexture; `resources/cache.go:35,48` Cache.GetOrLoad/Evict; `resources/stdset.go:681,690,699` Music/Model/NationByCode; `savecompat/config.go:66` ProfileIndex; `savecompat/sections_h6.go:208` ThrowItem.Entity; `ui/popup.go:238` SiegeUnits; `ui/screens.go:129` DrawList.BoxTextLeft; `tools/spikes/sav/sav.go:30` SectionWriters | as listed | No doc feature depends on them, except: `missingSaveState` (`savegame.go:131`) duplicates the gap list the save writer reports; `SiegeUnits` (`ui/popup.go:238`) is the row table the missing siege page needs (section 3, ui); `DialogAdvancePending` / `ChooseDialog` (`builtins_world.go:448,451`) look like the choice-dialogue path, which shipped scripts do not use (UNVERIFIED). |

### 2.2 Called only from tests

| Domain | Feature/Symbol | `file.go:line` | Missing Call Site / Where It Should Hook In |
|---|---|---|---|
| combat | `rules.ChainAllowed` / `NextCombo` (Chain key 0x438820, CHAINPRO) | `rules/combat.go:118,126` | Unreachable by design: the Chain key has no binding and the combo level stays 1 (`engine/combat_play.go:608-614`). Leave as is. |
| combat | `rules.CommandPoints.Refill` (add_command_point 0x456960) | `rules/combat.go:146` | Only the developer console calls it in the original (section 4, other). |
| combat | `physics.ClbIdleExpired` (0x518B90: clear unit +0x20F once stamp + CLB_IDLE < now) | `physics/timers.go:14` | Call it from the unit tick next to the clbStamp clear (`engine/hero_actions.go:36`). |
| ai | `leggedPlanStart` (src[0] = 32*trunc(x/32)+16 via 0x66FAA0 / 0x66FA00) | `engine/path_share.go:253` | Needs the coarse /32 planner (section 4, ai). |
| ai | `aiRuntime.Describe`, `AudioRuntime.ShotVoices`, `Clock.DroppedTicks`, `criticalStrip.Arm` (play arms through `armFrom`, `critical_armer.go:82`), `modeEdges` / `immediateEdges` / `ModeFSM.SwitchNow`, `choiceRed`, `unitsHost.ParkUnit` | `engine/ai_play.go:1478`; `engine/audio_runtime.go:417`; `engine/clock.go:168`; `engine/critical_play.go:37`; `engine/mode.go:68,81,238`; `engine/textureq.go:35`; `engine/units_host.go:1139` | Test helpers or introspection. No gameplay hook. |
| script | `WorldState.SkipCutscene`, `BlockingIDs`, `VM.PauseDeadline` | `gameplay/script/builtins_world.go:515`; `gameplay/script/vm.go:35,222` | Test introspection. No gameplay hook. |
| save | `structure.PostLoad`: gate fix-up 0x481540 (+0xD3 / +0xD7 = 0, state 2 -> 0, 3 -> 1) and wall ghost reset 0x481B40 | `gameplay/structure/set.go:825` | Call it per gate after the section-10 restore. The section-10 gate tail 0x481470 (0x19 B) and wall tail 0x481A70 (0x2D B) are not written or restored either (`engine/destructible.go:30`); export live structure state in `engine/snapshot_entities.go`. |
| save | `ConfigDat.TooltipLevelAt` (+0x37: 0 off, 1 = level 1 after 200 ms, 2 = level 2 after 800 ms) | `savecompat/config.go:375` | UI tooltips (e.g. `ui/buy.go` buyTooltip) ignore the option and the delays. |
| save | `ConfigDat.D3DMipFilter` (+0x96), `AdapterOrdinal` (+0x7E), `ProfileName`, `MouseTurnScale`, `SetBindings` | `savecompat/config.go:416,400,76,342,118` | Mip filter goes to the GL sampler. The adapter is NA for GL. SetBindings goes to the remap page (section 4). |
| save | Snapshot helpers `ItemSnapshot.DamageStage/GateHP/GateMaxHP/WallMaxHP/ClearStale`, `FacilitySnapshot.ClearStale`, `ObjectiveListFromHud`, `AutoRotationFileName` (original writer 0x4779E0 has no callers: NA), `Place.SetLinked`, `ViewFromSys` | `savecompat/items.go:249,252,260,285,297`; `savecompat/facilities.go:263`; `savecompat/fresh.go:226`; `savecompat/names.go:55`; `savecompat/sections_h6.go:119`; `savecompat/views.go:136` | GateHP / WallMaxHP / ClearStale belong in the structure section-10 restore (see PostLoad above). |
| render | Material model: `Material.InPass`, `ZBias`, `StateCache.ApplyRS`, `ClassifyCombine`, `SimpleCombine`, `StageFilter`, `MaterialFromTags` (tables +0x38 / +0x34 / +0x3C / +0x20 of 0x5F82E0 / 0x5FA360 / 0x5FEC90 / 0x602750) | `rendering/material.go:132,230,286,313,333,366,408` | The live draw path never builds a `Material`. Either route draws through it (this would give dot3, EMBM and texture-effect combine for free) or delete. |
| render | Material factories `FadeMaterial`, `WaterMaterial`, `TerrainMaterial`, `ShadowVolumeMaterial`, `ShadowQuadMaterial`; pass builders `ParticleBlendPairs`, `ParticleDestAlpha`, `CloudMaterial`, `SunMoonMaterial`, `SlashTrailMaterial`, `HealthBarMaterial`, `UIDefaultMaterial`; `TranslucentOn/Off/Colour` | `rendering/material.go:444,461,476,485,491`; `rendering/passes.go:12,27,31,47,59,83,108`; `rendering/actor_modes.go:41,53,72` | Same as above. |
| render | Mesh-variant probing `VariantNames` (#2..#5 morph, #S, #V), `PortraitName` (_P.AM1, dead in the original), `MinimapPrefix` / `MinimapModelName` (!joan_H / _M rule) | `rendering/material.go:512,523,526,550` | Use `VariantNames` for the #S / #V shadow load (2.1, render). Use the minimap names for the hero marker models (section 3, ui). |
| render | `PerspectiveLH` / `FOVFromPoseParam` (fovY = atan(pose[8])) | `rendering/camera.go:196,211` | Cosmetic. The scene uses `mgl32.Perspective` with 45 deg (`camera.go:21,186`), which gives the same yScale. |
| render | `Scene.IsOccludedByAntiPortal`, `Scene.AddOrdered`, `NewHeadlessScene`, `Batch2D.QuadCount` | `rendering/scene.go:1437,359`; `rendering/atlas2d.go:67`; `rendering/batch2d.go:168` | The anti-portal occlusion helper is not used by the live cull (`engine/render_cull.go`). The rest are test helpers. |
| render | `animation.SkinCPU` (exact 7-influence skinner) | `animation/skin.go:32` | By design (REMAINING.md:97). The GPU path keeps 4 influences (section 3, render). |
| audio | `animation.SpeechWeights` / `SpeechRowTiming` / `Morph.BlendWeights` (0x4D1BE0, 0x5C9350) | `animation/morph.go:269,327,74` | By design: all 1158 shipped dialogue headers are N, none M. Wire only if M entries ever ship. |
| render | `VertexType7Normal`, `SkinnedMorphNormal`, `Library.SampleBone`, `ActionSet.Libraries`, `Action.EventsIn`, `HitScript.InCone`, `Rig.Unbound` | `animation/morph.go:175,179`; `animation/library.go:169`; `animation/actions.go:77,143`; `animation/hitscript.go:44`; `animation/rig.go:51` | Test helpers. `InCone` duplicates logic in the live swing test (UNVERIFIED). |
| audio | `EnvDirector.Channel`, `Director.Playing` / `Fading`, `System.SetLoading` (game mode 12 blocks 2-D players, 0x4CF0F0) | `audio/env.go:75`; `audio/music.go:234,242`; `audio/system.go:103` | `SetLoading` should be called when the loading screen (mode 12) opens and closes. The others are introspection. |
| formats | `ParsePLN` / `UsePLN`, `ParsePSO`, `ParseNVO` | `format/level/pln.go:40,212`; `format/light/light.go:332,365` | Inspection-only readers (REMAINING.md:97). No runtime need. |
| formats | Encoders `MarshalDDS`, `MarshalTGA32`, `MarshalGRI`, `MarshalPFD`, `MarshalAM1`, `MarshalAM2`, `MarshalAM3`, `MarshalSMO`; `AM1.MaxInfluences`; `dbf.Row.IntByName` / `FloatByName`; `res.Container.EntryReader` | `format/image/dds.go:232`, `tga.go:174`; `format/level/gri.go:218`, `pfd.go:217`; `format/mesh/am1.go:69,275`, `am2.go:233`, `am3.go:84`, `smo.go:272`; `format/dbf/dbf.go:252,272`; `format/res/res.go:313` | Round-trip test tools. Keep. |
| formats | Resource helpers `WeaponClassID`, `NewAnimScriptCatalogue`, `NewDropLists`, `SoundBank.DecodeRow`, `STDSet.UpItemByCode`, `TextureLoader.ResolveMaskPath`, `FontGlyph`, `ProportionalFonts`, `ParseWorld` | `resources/banks.go:143,546`; `resources/dropitem.go:93`; `resources/sound_bank.go:98`; `resources/stdset.go:708`; `resources/textures.go:121`; `resources/ui_assets.go:20,80`; `resources/world_assets.go:215` | No feature gap known. `NewDropLists` may be the death-drop table (dropTreasure hook, `engine/combat_kill.go:241-246`) (UNVERIFIED). |
| world | `NavMesh.SetBlocked` (polygon blocked state 1, 0x6AFB10) | `world/nav.go:530` | Closed gates and obstacles should mark their walk polygons blocked. Today `structure/blockers.go:3-9` tests a grown footprint rectangle [H] (section 3, world). |
| world | `particles.System.Billboards` | `world/particles/particles.go:336` | Test helper. |
| other: input | `Bindings.Overrides`, `Camera.CentreState`, `RTS.BoxSelect` (live path calls `boxFrom` at `input/rts.go:641`) | `input/bindings.go:337`; `input/camera.go:202`; `input/rts.go:326` | Test helpers. |
| other | `entities.LevelTable.BarWidth`, `WorldEntities.MoveNationMember`, `SkillTable.Purchasable`, `Unit.SetCanProcessInCutScene` | `entities/level.go:68`; `entities/nation_members.go:28`; `entities/skills.go:99`; `entities/unit.go:290` | `MoveNationMember` is the nation +0x10 counter setter for a unit that changes nation. Check whether a change-nation built-in should call it (ties to the nation +0x10 open question, section 5). |
| other | UI helpers `DrawList.SpriteClip`, `Layout.CanvasToWindow`, `minimap.Fog.HiddenRuns`, `Rasterize`, `JoinMissing` | `ui/drawlist.go:93`; `ui/layout.go:47`; `ui/minimap/fog.go:228`; `ui/raster.go:13,118` | Test helpers. |
| other | Platform test fakes `HeadlessWindow.EnqueueInput` / `SetFocused`, `Mixer.Streaming` / `MusicPlaying`, `NewFakeDevice`, `FakeDevice.StreamedSamples` / `StartsOf`, `NullRenderDevice.Created`; spikes `ParseProfileFull`, `ParseProfile` | `platform/headless.go:48,53`; `platform/mixer.go:370,388`; `platform/mixer_fake.go:49,125,143`; `platform/render_null.go:73`; `tools/spikes/sav/profile_full.go:123`, `sav.go:293` | Test infrastructure. Keep. |

## 3. Stubbed or Partially Implemented

### 3.1 Functional gaps

| Domain | Feature/Symbol | `file.go:line` | Exact Missing Logic / TODOs |
|---|---|---|---|
| combat | F1 card critical counters unit +0x1B5 (critical attacks) and +0x1B7 (critical kills) | `entities/unit.go:53-54,158-159,194-195`; display `engine/hud.go:318` | Only loaded, saved and shown, never incremented. Add writes in the controlled hero's hit and kill path: flag +0x1B4; victim +0x135 == 0 && +0x120 == 0; CRITKILL sound via 0x509D70 (i38 §2.7). |
| combat | Clear-ground / unit overlap by collision kind 0x6A31D0 (1 sphere, 2 box, 3 cylinder) over object list 0xA570AA, no alive filter; units block each other | `engine/combat_play.go:738-752`; `engine/unit_ghost.go:30-36` | A 2-D cylinder test on living units only; "bodies never block". The nine pair tests (0x69D540 etc.) are missing. Sources: FACTS.md:1079,1258,1319,1336; i24 §5. |
| combat | Arrow vs structure shape test 0x68DE40 -> 0x6A1BB0 (CollisionType x model +0x28 scale, planar 1000) | `engine/destructible.go:275-283` (`arrowZBand` = 300 [H]) | Replace the height band with the shape test and honour `.pro` NeedCollision / SkipIntersectWithItem. Blocked on which structure models get the 0x41E850 default sphere (section 5). |
| combat | Crew cascade for non-siege hosts (horse etc.): occupants' weapons re-drawn via 0x4974F0 / 0x50A480 / 0x497560 | `engine/combat_kill.go:273-310` | Slots and orders are released, and crew dies only on siege class 0xB. The weapon re-draw is missing (i14 Q1.6). |
| combat | Siege DismissCrew 0x657CC0 | `engine/siege_push.go:221` | No write of unit state +0x21D, and no weapon re-equip 0x50A480 / 0x65B9B0 for the dismissed crew member (i34 1.4). |
| combat | AI attack-chance seed is a 16-bit field (0x509000 doubling, onHit +10 / +5) | `rules/ai.go:106`; `engine/ai_play.go:651` | `seed << 1` on a native int with no int16 wrap. Wrap to a signed short (i21 Q4.22 / Q4.23). |
| combat | Mounted turning 0x43DAB0: per-call clamp min(\|gap\|, TURN_ANG); scheme-3 horse-locked heading limited to +-15 deg about ctl+0xC9 | `engine/ride_play.go:88-95` | Uses `physics.BodyTurn` at the default shape rate and a +-90 deg strafe heading [H]. Port the i64 §B1 pseudo-code; `TurnAng` is already parsed (`resources/gameplay.go:98`). |
| combat | Idle variants: hero idle 1/4/7 draws rand(5) for IDLE2 / IDLE3 (0x4FF9F0 / 0x429EC0) | `engine/hero_idle.go:5-8` [H] | Plain IDLE only for the hero (FACTS.md:1404). |
| combat | Jump attack heavy 0x1D / jump key | `engine/hero_actions.go:140-143` [H] | No jump key; the airborne branch is reached only from falling (FACTS.md:949-950). |
| combat | Prisoner / ladder gate +0x1FD (0x42D690) on hit events | `engine/combat_play.go:800-803` [H] | Gate not applied (FACTS.md:1074). |
| combat | Non-hero victim turns to the attacker via 0x50ABD0 | `engine/combat_play.go:1096-1099` [H] | Instant turn instead of a desired-facing rotate (FACTS.md:1080). |
| combat | Arrow DL fold 0x497E10 effect 0x10 for spawned units | `engine/combat_play.go:1185-1188` [H] | Spawned units keep an empty equipment header (FACTS.md:903-904). |
| combat | Body polygon relocation 0x6AE8E0 | `world/navbody.go:46` (Relocate) | Radius r = 0 only (types 6/7 need max(+0x27E, +0x282)/3, types 9-0x11 the max). Single record only (no multi-record global drop, 30.0 accept, nearest record 0x6AB1B0). The floor -5000 when world +0xB1C is not modelled (i69 Q1). |
| combat | Relocation cadence | `engine/mission_preview.go:134` (relocateBody) | All bodies take the frame-end cadence [PORT]. Mounts with rider (6/7), vehicles (9-0x11, 0x13) and knocked type-1 units (+0x246 > 0) should check every substep (i69 Q1). |
| ai | `World.TerrainBlocked` 0x5130A0 (grid LOS, node +0x43) | `engine/ai_play.go:664` returns false | Archer and siege shoot gates (`ai/archer.go:111,238,302`; `ai/siege.go:117,154,264,317`) never see terrain. `search_los.go` covers only 0x560D80. |
| ai | `World.NearestHostileProjectile` 0x467C30("E", range2) | `engine/ai_play.go:713` returns 0 | The defensive TURN+BLOCK (`ai/melee.go:207,275`) never triggers. Needs a projectile-list walk (hostile owner, aimed at the current target, return the shooter recno). |
| ai | `World.AimError` 0x652F80 (autobow aim test, \|err\| < 10 deg) | `engine/ai_play.go:714` returns 0 | `ai/siege.go:362` aim gate always passes; the i34 "u+0x2D7 = 0 on failed aim" path is unreachable. |
| ai | `World.HasSlot` 0x656BB0 / `EngineItemClass` (+0x309) | `engine/ai_play.go:752-753` return 0 | Siege task bodies (`ai/siege.go:18,70,97,244,375,398,435,456,470`) run only the uncrewed arm. Bind the slot helpers in `engine/siege_push.go` / `engine/ai_teams.go` to these methods. |
| ai | `World.BigReach` 0x430190 (hero or mounted, or unit +0x22 > 1) and `HeroGateRecno114` (unit +0x114) | `engine/ai_play.go:734,665` return false / 0 | RTS_MOVE_TO x5 radius branch (`ai/civil.go:188`) applies class 8 only; melee hero gate (`ai/melee.go:423`). Inputs exist: `physics.ReachRadii` (`engine/ai_exec_t3.go:28`). |
| ai | `World.ItemSize` = short(item type +0x24) | `engine/ai_search.go:564` returns 0 | Used by `ai/siege.go:189`. Load the item-type width and return it (i55 Q8, i52 #5). |
| ai | Workshop tick 0x46A040: skip RTS_SIEGE_008 while RTS_SIEGE_009 is sounding (0x473140) | `engine/workshop.go:113-116` | Add the `audio.System.VoicePlaying` test (`audio/system.go:512`) before posting 008. |
| ai | Garrison spawner 0x467590 tail | `engine/facility_play.go:440-446` [PORT] | Skill auto-upgrade 0x4A95A0 for ranking < 4 (spends +0x12A / +0x12C, draws the gameplay RNG, so the RNG stream shifts) and 0x4CD510 == 2 mode flags (+0x10C) are missing. |
| ai | Unit +0x3C9 (on-track id) life cycle | `engine/path_share.go:257-263`; writers only at `engine/ai_exec_t3.go:323` and `gameplay/script/builtins_units.go:1033,1051` | Missing: store order 7 / 8 4th param (order +0x2E) before 0x505DD0 (0x4BFA10); clear at order end 0x4C1670 (when +0x2E != 0) and interrupt 0x4C17A0 (always); clear when the action becomes 0x40 / 0x41 / 0x42 / 0x3C / 0x29 / 0x4E in orders 7 / 8 (i67 Q3b). |
| ai | `sectorOf` = unit +0x339 world node, sticky, scene-sector tie-break 0x54A2C0 / 0x4FEE60 / 0x437770 | `engine/path_share.go:87` | Returns `mp.stage` for every unit. Depends on multi-node streaming (section 4, world). |
| ai | Share plan rebuilt on every 0x505DD0 call | `engine/path_share.go:122` | Port re-plans only after a 150-unit goal move [H] (i66 Q2, i68 Q2). |
| ai | Awake / sleeping bodies (+0x2AE, 0x6AD980) and the position-set collision 0x68DE40 (0x4FEDF0 -> 0x6AEE40) | `engine/mission_preview.go:92-105` | Awake taken as mover != nil [H]; 0x68DE40 not ported (always passes) (i69 Q1). |
| ai | Hero stored body polygon for `searchRoomSplit` and `terrainBodySkips` (0x41B640 reads +0x20E, floor +0x218) | `engine/ai_search.go:675`; `engine/particles_hooks.go:417` | Hero falls back to `FindPolygon` / `GridHeight` per call [PORT]. Fix together with the hero per-substep relocation (section 4, world). |
| ai | Bribe rates BRI_COMM 5 / BRI_CAPT 10 hard-coded | `engine/interact_play.go:33-34` | Load from GAMEPLAY.RES {UNIT}. The values match shipped data (low). |
| script | `drop_item_on_floor` 0x65BCE0 | `gameplay/script/builtins_m8b.go:660-669` | Only side state "dropped:<item>". Clone the item from its type, copy the model pose and place it at the unit. |
| script | `get_default_weapon` 0x65B9B0 | `gameplay/script/builtins_m8b.go:670-682` | Equipment containers (+0x1BD / +0x1BF) not modelled; relies on the optional `GameHost.DefaultWeapon`. |
| script | `can_rush_attack` 0x652B00 / `can_energy_attack` 0x652C10 | `gameplay/script/builtins_m8b.go:1396-1412` | Return hostileToHero only. Missing: the animation-table tests 0x50D320 / 0x50D3D0, and for energy the EP >= cost (0x497E10) and HP*1 < 3*max gates. |
| script | `enemy_exist_in_place` family (fightable_..., number_of_people_by_nation_in_place, people_/general_by_nation_exist_in_place) | `gameplay/script/builtins_m8b.go:1119-1122,1134` | Hostile garrisons of place facilities (0x4C48B0 list, +0x7B, +0x122) are not counted; 0x4AB020 must return 0/1 (i30b §G9). |
| script | Victory open 0x6E7900 | `engine/screens.go:937-941` | Opens VictoryModel and leaves bow aim only. Missing: director cue 7 (0x4E4520(7, 0x7F, 1..)), idle + order cancel (0x4BB660 / 0x527FB0) for every live unit except in mission 5, controller release by mode (0x42B6E0) (i30d §G6). |
| script | `enable_unit_physic` 0x5102A0 | `gameplay/script/builtins_m8b.go:952-963` | Writes +0x3B8 and the saved position +0x3CD, but no physics body reads +0x3B8 (no freeze). |
| script | `change_camera_in_cut_scene` unit-target form 0x65B070 -> 0x6CD720 (15-key track, target = unit position, z + 50.0) | `gameplay/script/builtins_world.go:1517-1544` | Only the 7-argument pose form (`HasPose`) is built; the unit form gives a command with no pose. FACTS.md (i30d#G9, [C]) has the rule. |
| script | `change_camera_in_cut_scene` aimed at a stage that is not loaded | `engine/cutscene_camera.go:206` [PORT] | The original renders the neighbouring streamed stage. Needs multi-node streaming. |
| script | `end_cut_scene` camera restore | `engine/cutscene_camera.go:234-240` | Always hands back to the follow slot [H]. The original restores the camera slot +0x30 that was active at `start_cut_scene` (i46 §2). |
| ui | Page hotkeys as DEFAULTK actions 0x22..0x29 (main menu, F1 details, combo window, F7, F8, F9, F12, M) | `engine/hud.go:495-496`; `engine/screens.go:680-684`; actions `input/bindings.go:45-52` never consumed | Hard-coded platform keys, so remaps do not apply. The combo window action 0x24 has no page. Route through `input.Frame` actions. |
| ui | Attention pop-up renderer 0x4D8C10 (PANEL (12,548), CORN_*, ICON_1/2, portrait (28,564), typewriter rect (104,H-204)-(W-28,H-132), last 4 lines) and fade / state durations | `engine/nits.go:78-80` | Manager only; drawing not ported [H]. Fade-alpha `__ftol` arguments are unresolved in the doc (section 5). |
| ui | Save-name edit box 0x62D4F0 / 0x62DD10 / 0x62E490 / 0x62D730 | `ui/saveload.go:302-314`; `engine/screens.go:786` | 40-rune cap instead of 63 chars plus rendered width < 453 px. No caret, selection, Delete, Home / End / Shift, or mouse placement. |
| ui | HUD portrait hold click voice 0x492C40(0x417D90()) for units of ranking > 3 | `engine/hud_hold.go:38-41` | Voice not played (port gap). |
| ui | Brief hub siege page 0x73A320 | `engine/brief_nav.go:12-16`; row table `ui/popup.go:238` SiegeUnits (dead) | Shell, 2D VIEW / HELP and the help popup exist. The six unit rows (BATTERRAM..TREBUCHET), DES text, the 3-D preview with spin 0x73B040 (+1 deg / 50 ms) and the F_IDLE fallback 0x6C8C00 / 0x6C9130 are missing. |
| ui | Objectives hover panel | `ui/brief.go:237-239` | Missing fc_pend / fc_pass / fc_fail (460,308), referenced unit picture (399,491), SCR_FHBG. Needs the unit reference (R+5) in BriefModel. |
| ui | Options label art S_OT (MENU_B) and DIAMOND hover marks; brief tab hover DIAMONDs of 0x722990 | `ui/options.go:330-334`; `ui/brief_hub.go:58` (not opened) | Sprites not drawn (i37 §6, §3). |
| ui | Dialog portrait fallback and armour | `ui/portrait.go:38-44`; `engine/hud.go:458-459` | Unknown or JOAN_OF_ARC codes must give FLINF (Go returns ""). A named hero that is not found gives <NAME>1. Armour must come from the equipped set (fixed 1 today). |
| ui | Armory 3-D item preview, viewport (512,192)-(991,671) (0x6BA4B0, 0x6BB420) | `ui/armory.go:12-16` | Not ported. |
| ui | Minimap hero marker models !joan / !metz / !alen / !lahi / !bast / !flav / !char / !rich with _H / _M suffix; !ENEMY / !siege / !capt models | `engine/minimap_play.go:340-357` | Drawn as quads [H]. Load the .SMO markers (combine 0x20022); `rendering.MinimapModelName` (`material.go:550`) already encodes the suffix rule. |
| ui | Overhead name label (0x520E80 / 0x5215F0): class-0 hide via label +0x52, font size, empty-name fallback | `engine/overhead_bars.go:29-31`; `engine/overhead_names.go:33,59` [H] | Hide not ported; the 2 % smaller font and the fallback are guesses. |
| ui | RTS right-click kind 10 (0x440B30 case 10) | `engine/play.go:970-985` | Port walks to the item. The original gives no task and opens the barrack 0x6C0310(1) (class 3, +0x79 != 0, +0x97 == 1, dist <= 512, level > 3) or the workshop 0x6ED3E0(1) (class 0x10) (i57 Q4 #16). |
| ui | CPU-dependent CONFIG defaults (0x45A010: +0x9C shadow, +0x9D reflection, +0x9F grass, +0xA0 grass distance, +0xA4 density by MHz) | `engine/frontend.go:222,231`; `engine/combat_play.go:366` | `DefaultConfig(0)` / `LoadConfig(b, 0)`: always the lowest CPU tier. No CPU measurement (0x45C8C0). |
| render | Fog / clear colour 0x614760 (scatter c = (1 - exp(-k*(-v)))/v * stageMul * horizon, S+0x0C..0x5C) | `rendering/lighting.go:364-368` | Heuristic 0.45 ambient + 0.55 scatter blend. Some per-term constants are still [S] (section 5). |
| render | Cloud layers 1/2 (0x458720 / 0x459CD0): two 42x42 vertex grids, spacing 50, z +20 / +50, radial per-vertex alpha | `rendering/shaders.go:419-437`; `rendering/scene.go:18` | Port scrolls two textures inside the sky shader instead. |
| render | MaterialColours 0x5B5E40 (per-material colour and alpha tracks) | `engine/mission_preview.go:544` | Applied only in the mission preview. In-play skinned draws (units, watersplash, Joan_AAAA) never apply them (i65 §3). |
| render | IsSmo model particles 0x681070 / 0x662F60 | `engine/particles.go:434-438` | Combine word (seq +0x12C \| 0x20000 \| +0x130) not mapped; velocity offset not rotated by actor yaw (l.74-95). |
| render | Camera boom collision 0x424010 | `engine/camera_collide.go:32,34,363,388` [H] | Object-hit cases on hit-normal z (-0.95 ceiling / middle with second ray / -0.005 floor) missing. Terrain marched in 4-unit steps, structure band 300, distance clamped (the original does not clamp). |
| render | Selection indicator placement (0x52B970 / 0x519250 node transform) | `engine/render_select.go:16` [H] | Drawn with the unit root matrix. |
| render | MORPH row match 0x4B18D0 (model name without ext and dir, stricmp MORPH_NAME) | `engine/render_morph.go:25` [H] | Matches on the SMO file name; per-sector merge start guessed. |
| render | Level-up flash 0x522C40 quiet flag param_1 | `engine/particles_hooks.go:236-239` | Not modelled [H]. |
| render | AM2 effect bone remap (animdef -> +0x14[ref]) and case-insensitive pscript lookup | `animation/effects.go:25`; `engine/particles.go:242` | Bone used unremapped. |
| render | Ripple start rule (rain ripple restart 0x677250, water box byte +2) | `engine/weather_sched.go:245` [H] | Own start rule. |
| audio | Battle-music 'E' search 0x54B480 with keep / 51 % rolls writing +0x2D7 | `engine/audio_play.go:189-191` [H] | Only asks whether a candidate exists. No RNG draw and no target write (FACTS.md:1004). |
| audio | Hostility for music 0x509590 / 0x4B6860 | `engine/audio_play.go:394-396` [H] | Relation record byte +1 read as the hostile flag (unconfirmed). |
| save | Loader rejects a save with header Flags & 0x80 (0x477D80) | `savecompat/sav.go:38-42,175` | Checked only in `ValidateSAV` (`savecompat/synth.go:177`). Runtime loads (`engine/frontend.go:376,653`; `engine/screens.go:160`) accept. Add the reject in `ParseSAV` or in the load paths. |
| save | Save preview 512x256 24-bit .BMP next to every .SAV (0x4731E0, 0x473550) | `engine/screens.go:293-333` (writes .SAV only); renderer `rendering/scene.go:1228` | Only the F12 debug path (`engine/stage_preview.go:661`) and `cmd/joa-tools/render_pose.go:117` render it. Hook `RenderSavePreviewBMP` into `saveDirBackend` and honour `DevFlags.NoSavePreviewPict`. |
| save | Fresh and live save sections 15 / 16 / 17 / 19 and 9-13 (light and weather transition in flight, later streamed and consumed triggers, objective fade / finish / pin, bribed counters, unsupported item classes WALL / LADDER, class-1 tails, script-only inventories, side flags) | `engine/savegame.go:132-140`; `engine/savefresh.go:30-100,339-346`; `savecompat/fresh.go:111-113` (Pinned always 0) | Listed by the writer itself. RECRUIT and WORKSHOP are now done (`engine/save_recruit.go`), so the comment at `savegame.go:133` is stale on that point. |
| save | Section 2 saved speed +0x48 | `engine/savegame.go:137` (comment), writer at `:614-631` | Always 1; write the live speed once a speed-2 control exists. |
| save | Profile list B (B+0x728) | `engine/savegame.go:136` | Changes are carried from the load only; pickup 0x49DA30 / writer 0x4729C0 not mirrored. |
| save | Recno-keyed script side state and territory ownership | `engine/savegame.go:139-140` | Side state has no section (the original keeps it in unit / item / facility records); captured territory owners are not tracked live. |
| save | Day / night on load: restore the saved blend record (+0x198 blend, timer +0x324, weather +0x32C) | `engine/daytime.go:196-199` [PORT] | Port snaps the stage. Also the Gregorian day-tick carry and the float32 per-frame clock (`daytime.go:136-139`; FACTS.md:931-937). |
| save | Recruit facility rows with unknown unit codes; facility numbering in .pla order | `engine/save_recruit.go:18,74` [H] | Type 0 kept for unknown codes; numbering assumed. |
| world | Model footprint records 0x4A2B20 (stride 0x34, writer 0x6AD270 at stage load) for the wall pass-through rule 0x6718C0 / 0x671CB0 / 0x671FB0 | `world/nav.go:97,118-122` (TODO ghidra h2 Q3.25) | `Footprints` never filled outside tests, so `wallPasses` is false and every wall within the radius blocks. |
| world | Walk polygon blocked state (0x6AFB10) and wall nav box +0xE4 (0x478B40, lifted at destruction fade end); walls and houses in `BlocksMoveAt` | `gameplay/structure/blockers.go:3-9` [H]; `world/nav.go:530` (SetBlocked test-only); `gameplay/structure/structure.go:136` (HasBox flag only) | Gates and obstacles test a footprint rectangle grown by r. Walls and houses are not tested (FACTS.md:1290,1386,1388; i64 §C4). |
| world | Path smoothing funnel 0x66ECE0 (unit width x 2.5, lane offset) | `world/path.go:403-409` [H] | Approximation; helpers of 0x66ECE0 not decoded. |
| world | Height / slope sampler 0x4C7100 vertex and edge cases (reject unless \|sx\| < 0.4*cellW; z -= 10 at >= 0.3) | `world/grass.go:433-436` [H] | Affects which grass instances are rejected, and therefore the gameplay RNG order. |
| world | Unique death drop 0x50AFE0 | `engine/unique_drop.go:12-20` [PORT] | Heading 0x499FD0, building floor z (+0x218 + 0.1), the +0x114 tail 0x42CF20 and the "game type 2" skip are not written. |
| world | Mount snap timing (clip end 0x7C7AB0 case 0x4F / 0x50; 0x4FC220 unread) | `engine/mount_play.go:33` [PORT] | Rider snaps at once and the clip plays over it. |
| world | Ground drop 0x512830 Ru / Ri offset | `engine/ground_drop.go:24` [H] | Ru box-min sign and the zero vector are assumed. |
| world | Garrison / facility creation order and rect-centre ground height 0x467FD0 | `engine/facility_play.go:131,435` [H] | Assumed. |
| world | give_item SMS container choice for the troop variant 0x65C770 | `engine/give_item.go:10` [H] | Assumed. |
| other: input | Camera zoom unit and wheel step | `input/camera.go:87-92,103` (TODO ghidra g4 Q2.6) | Wheel ZoomStep 20 is [H]. The original zooms only by action codes 0x30 / 0x31 at 0.6 / ms. h1 settled dt = real ms, so drop the stale TODO and feed the wheel as codes 1 / 2. |
| other: input | Knock-back slot servo (hidden scale argument) | `physics/ground.go:59-66` (TODO ghidra h2 Q2.22) | Modelled as instant; needs a runtime capture. |

### 3.2 Deliberate port deviations (act only if exact parity is wanted)

| Domain | Feature/Symbol | `file.go:line` | Exact Missing Logic / TODOs |
|---|---|---|---|
| combat | Dead unit stops the body through 0x501190(0x2A) | `engine/combat_play.go:1125-1128` [H] | Explicit mover clear instead of the action change. |
| world | Wall slide 0x6A9570 repeat-step scaling (n = 2..99 for steps shorter than eps 0.0217) | `physics/drive.go:175-182` | One step, frame-time independent on purpose. |
| world | FindPolygon 0x66C020 z box +-17 | `world/nav.go:429` [PORT] | z not boxed; callers rely on the NearestPolygon fallback. |
| world | Hero on-foot movement via the velocity servo 0x6A45A0 | `engine/play.go:824` (`physics.DriveDT`) | Kinematic drive; AI movers use the servo-equivalent. Out of scope per REMAINING.md. |
| other | Main loop dt: raw whole-ms dt, no pacer in the original | `engine/loop_pace.go:31,44-52` | Vsync averaging pacer [PORT]. |
| other | Async 2-worker file streamer 0x578D70 (doc S04:90,103 claims "implemented") | no `Streamer` type anywhere; lazy load plus `engine/loadwarm.go` | No gameplay effect. Fix the doc claim or add the streamer. |
| render | Skinned vertices limited to 4 influences (63 shipped vertices have 5-7) | `rendering/skinned.go:59-73` (MaxGPUInfluences) | The 4 heaviest are renormalised; `SkinCPU` keeps the exact path for tests. |
| render | MDA blend 0x5C8360 normal-delta bug (normal delta built from the POSITION array) | `animation/morph.go:105-116`; `format/mesh/mda.go:25` | Not reproduced. The doc marks reproduction optional (invisible on unnormalised flag normals). |
| render | D3D projection `PerspectiveLH` | `rendering/camera.go:196` | GL `mgl32.Perspective`, same yScale. |
| save | CONFIG 0x45B240 hardware downgrade (+0x9D == 2 and adapter test -> +0x9E = 0; shadows need 4 stencil bits) | `savecompat/config.go:206` (TODO g6 Q1.4) | Intentionally not applied. |
| formats | `.map` S2L1w.map: the original reader mis-parses the 162-byte stride (record 0 flag0 = 0x40, record 1 empty) | `format/mapmarker/mapmarker.go:29,111` | Go accepts stride 162. Reproduce only if the zone must stay unloaded. |
| script | Script grammar keywords ID / RESET / SPEAKER / UNIT / OBJECT / CHOICE / GOTO / EVENTSYSTEM | `format/script/parser.go:209-212` | Documented omission; 0 of 353 shipped scripts use them. |

## 4. Researched in Docs/Ghidra but Completely Missing in Go

| Domain | Subsystem/Symbol/Offset | Source Doc | Expected Go Package/Location |
|---|---|---|---|
| combat | Undying hold: victim +0x114 == 1 -> +0x1DD = 0x7FFFFFFF, HP 1 (0x4FE510(1)), push order task 7, +0x114 = -1 / +0x116 = -1, return without the death presentation. +0x114 is set by `set_unit_retreat` 0x656210. | `docs/ghidra/i14-kill-handler.md:120` (Q1.8 item 3) | `engine/combat_kill.go` onDeath; the writer exists at `gameplay/script/builtins_units.go:933` (uRetreat = 0x114); only the voice gate reads it (`combat_kill.go:369`). |
| combat | Death ragdoll impulse 0x6B11A0: vec (cos*mag, sin*mag, 500), mag 3000 or the weapon death-blow +0x4C / +0x50, x3 for H_DROP | `docs/ghidra/i14-kill-handler.md:121` (Q1.8 item 4) | `engine/combat_kill.go` onDeath plus the knock body (`combat_play.go` knockF). |
| combat | Hero dodge taps 5..7 (tasks 0x15..0x17: back / right / left) on keys and J pad button-A flicks, with root motion | `docs/ghidra/i25-hero-control.md` §1, §5; i1 §5; REMAINING.md:7 | `engine/hero_actions.go:199-221`, next to the rush tap 4 (the flick detector at `hero_actions.go:222` already exists). |
| combat | Stuck arrows: ARW_ATH (10 arrows stay attached to a body), ARW_TIME (3000 / 30000 ms) | `docs/03-game-systems.md` §8; S07:111 | `engine/shot_hits.go` / projectile code; the keys are parsed at `resources/gameplay.go:143-144`. The attach and expiry rule is only in doc 03 (not in FACTS), so confirm with Ghidra first. |
| combat | Control scheme 2 ("none" 0x438B30) and scheme-2 click-move 0x43A580 / 0x43A650 / 0x43A9E0 / 0x43A3B0 (ctl+0xDD / +0xD7 / +0xD3) | `docs/ghidra/FACTS.md:110,167` | `input/bindings.go:148-152` (only K / J / FPS). Unreachable from the options UI (sel maps to 0, 3, 1; FACTS.md:633): low. |
| ai | Coarse /32 planner 0x66CB40; normal-branch cut at the first node outside the box or an unloaded node (0x505DD0 l.112, 137, 457, 485); share step 7 returns 2 - (n != 0) | i67 Q1; i68 Q2; i69 Q4 | `engine/path_share.go:158` (plan() only calls moveTo); also enables `leggedPlanStart`. |
| ui | Quick save / quick load F5 / F6: key handler 0x42E1A0 (ids 0x35 / 0x36, only with no menu open), slot lookup 0x477640, refresh 0x477B10, confirm popup QSAVE\|1 (0x6E3890 / 0x6E4360), 3000 ms notice (+0x17C, 0x6E50C0) | `docs/ghidra/FACTS.md:725,1242`; `docs/ghidra/g8-ui.md:71`; S12:19 | Consume `input.ActQuickSave` / `ActQuickLoad` (`input/bindings.go:60-61`) next to the page keys (`engine/hud.go:495`). Save and load through `saveDirBackend` (`engine/screens.go:293-333`). |
| ui | Kill / goal-counter panel: start_kill_interface 0x65E810 / end 0x65E850, draw 0x6DF180, dismiss 0x6E0830, slot-2 side effect 0x6E00B0 / 0x6E01D0 (citizen +0x31D -> +0x52); Celtic 10pt English, rect (500,y+4)-(592,y+28), "cur/target" and type-3 "%d:%d" timer; slots at (428,8) / (428,51), counters 0xA5918D / 99 / A5 | `docs/ghidra/FACTS.md:1240`; `docs/ghidra/i22-ui-geometry.md` §5 and Addendum C; i32 §1.1; i36 §3.14 | New `ui/killpanel.go` draw list fed from `WorldState.KillIface` (`builtins_world.go:318`) in the engine HUD pass; font `ui/screens.go:57`. |
| ui | REMAP KEYS page (options page 5): 7-way category combo (Movement / Control / Command / Menus / Onscreen / Camera / Misc) with row ranges 0x7478A0 (1..10, 11..21, 22..32, 35..41, 42..46, 47..51, 53..55; skip "Not Available" / "Escape"), 10 key rows, CONFIRM / CANCEL, set / default / clear 0x4CBA40 / 0x4CC380 / 0x4CB410, Esc cancel 0x4CC220 | `docs/ghidra/h5-ui.md` §2.1, §2.4; `docs/ghidra/i30d-gaps-690000-760000.md` §G8 | `ui/options.go:224` (button disabled, "remap page not built"); write through `input.Bindings.Set` (`input/bindings.go:308`) and `ConfigDat.SetBindings`. |
| ui | Options slider arrow hold auto-repeat: hold timer +0x95 accumulates real dt to 300 ms, then one step per ftol(2000 / ((max - min) * 0.4)) ms, carry +0x91 (0x760DF0, 0x760F2C) | `docs/ghidra/FACTS.md:1309`; i57 Q1 row 2 | `ui/options.go:259-266` (one step per click). Note REMAINING.md:79 item 61 overstates this as done. |
| ui | Townships page 0x7370B0 and commanders page 0x725870 (icon_f / icon_e / icon_m rows type 4 / 5 / 6, OBJMENU 22-24) | `docs/ghidra/i37-ui-remainder.md:189-190` (§3); i32 | `engine/brief_nav.go:15-16` (hub rows 3, 4 do nothing); new `ui/` pages. |
| ui | Speaker DISPLAY-name -> portrait table for script-less attention messages 0x4AA3C0 (Duke of Alencon -> ALENCON1-3 by armour, Glasdale, Bedford, Charles VII ..., default CITI1); pop-up text "_" + speaker + ":_ " + text | `docs/ghidra/i30b-gaps-4a0000-560000.md` §G6 | Second table next to `ui/portrait.go:13-25`; use it for the 0x4AD710 producers. |
| ui | SMS rows 11 / 12 barrel of gold (0x49DA30 class 0xF quest item, counter DAT_00A591B6); rows 13 / 14 "Loading map..." / "Map loaded." (0x44C800); WORKSHOP row 0x11 build-start via 0x4DDFF0 (0x46A040); SYSDET row 1 via 0x4DAEF0(2,0) on the RTS toggle (action 0x37, 0x52F930) | `docs/ghidra/i24-leftovers.md` §4 (corrected by i30a §3.3) | Post through `WorldState.Notices` with `ui/sms.go:13-21`. Producers: `engine/ground_pickup.go:54` ("not modelled"), the stage load, `engine/workshop.go:138`, the RTS toggle in `engine/play.go`. |
| ui | Level-up arrow: LEVELARR 5000 ms clears unit +0x130 (0x52C490:199); LEVSTEP 300 frame ((clock - stamp)/300) % 4 (0x704260:94); GAMEPLAY {UNIT} keys | `docs/ghidra/i33-string-features.md:262-263` (§8.1) | Load the keys in `resources/gameplay.go`; add the unit flag and stamp, and the HUD arrow draw in `engine/hud.go`. |
| ui | RTS minimap click: hit rect 0x717650 ((W-211,10) size of the window), mapping 0x717700 (wx = lx*mapW/w + originX, wy = originY - ly*mapH/h; tile +0x1F == 0), camera jump 0x717240 (mode 4), order 0x44CFB0(x, y, z, DAT_00A51800 & 0xC) via 0x440B30 | `docs/ghidra/i38-weak-facts-remainder.md:27` (row 182) | `input/rts.go` click handling and `engine/minimap_play.go:48-53` (comment only). The mouse-button gate is still open (section 5). |
| ui | Brief text page: SCRIPT\SCENARIO\<step rec +0x104>.OBJ (SnL1_obj.obj) as page text, objective map .bm, fallback OBJMENU "None" (0x4DBD30) | `docs/04-file-formats.md` §4.3, §7; `docs/ghidra/i30d-gaps-690000-760000.md` §G7 | `ObjectiveFileName` / `ObjectiveMapFileName` are parsed (`resources/banks.go:598-599`) and stored only in saves (`engine/savegame.go:190`). Add the page in `ui/brief.go`. |
| ui | Objective menu per-mission backdrop S<n>_SCR (n 1..8, 0x71EFC0) | `docs/ghidra/i30d-gaps-690000-760000.md` §G9 | `ui/brief.go` backdrop. |
| ui | Message log page-turn render to texture Page2 (0x6E1C60 / 0x6E1EA0) | `docs/ghidra/i30d-gaps-690000-760000.md` §G9 | `ui/msglog.go` (cosmetic). |
| ui | CAPTURE_SCREEN F10, screenshot writer 0x603B20, format by output_bmp.sys | `docs/03-game-systems.md` §3 | Consume `input.ActCaptureScreen` (`input/bindings.go:62`); format from `DevFlags.OutputBMP`. |
| render | texteff.res texture-effect table: parser 0x4DF9F0, record 0xD51, combine 0x01000000 \| id; per-layer U / V shift per second, wrap, cube / bump / env coords (water, rivers, waterfalls, ice) | `docs/ghidra/g7-render.md:116` | Parser in `internal/resources`; per-stage UV uniforms in the `rendering/shaders.go` water path. Only `CombineTexEffectBase` (`material.go:107`) and the cloud V scroll (`scene.go:19-36`) exist. |
| render | Sun / moon billboard 0x4A7980 / 0x4A7BA0: 100x100 at camera + sunDir*1500, RS 4 combine 0x20002, textures moon01 / sun01a, drawn when elevation >= 0 | `docs/ghidra/h7-render-passes.md:66` (§2) | Sky pass after the sky mesh (`rendering/scene.go` pass 1); `SunMoonMaterial` (`passes.go:47`) is test-only. |
| render | Sun lens flare 0x6628A0 / 0x4A5020 / 0x4A7BA0: 5 LFLARE elements (sun01a 220 p1.0, len03a 198 p0.62, len02a 352 p0.37, len03a 462 p0.11, len01a 330 p-0.2), alpha trunc(0x55*k), k = 1 - min(d/100, 1), occlusion test, not while raining | `docs/ghidra/i39-saves-render-leftovers.md:374` (§2.8); h7 §2 | HUD / 2-D pass. FACTS.md:1037 ("already ported") is wrong: no sprite name appears in Go. |
| render | Weapon slash trail: sample list, trim 0x688550, Catmull-Rom (a = 0) 0x6898D0, Hermite ribbon rows 0x6889C0 / 0x688FD0 / 0x6895C0, threshold 2.0, v = row/rows, material 0x687CC0 (RS 7, combine 1, flags 0x102, pass 2), item key BlurVertexCtr (+0xC3, 3 floats at +0xE6) | `docs/ghidra/i30c-gaps-560000-690000.md` §Top gaps 5; `docs/ghidra/i35-render-saves-audio.md:240-246` (§2.9) | New `rendering` trail mesh fed from the attack swing in `engine`; `SlashTrailMaterial` (`passes.go:59`) and `BlurVertexCtr` (`resources/banks.go:48`) exist. |
| render | Sky / cloud planes with +0x100: flag 0x40, scattering shader, no diffuse / specular, no fog fragment, only for combine 0xF / 0x10 (0x5D5F60, 0x6014D0, 0x618E40) | `docs/ghidra/i38-weak-facts-remainder.md:292-299` (§3.1) | `rendering/shaders.go` sky path: skip fog for those planes. |
| render | Stage point lights: day-minute light ramp 0x42A2B0 (two windows stride 0x40: start +0x73, length +0x77, base RGBA +0x3B, slope +0x57; wrap 1440.0; none -> -1), item light 0x49B7A0 (type +0x186 enable, +0x187 type 0..3, +0x189..+0x19D) | `docs/ghidra/FACTS.md` (i30a#Top gaps 10, [C]) | `rendering/lighting.go` plus the light list from `resources/stage_particles.go:56-61` (only CreateLight flicker exists). The port draws no stage point lights (`engine/render_flicker.go:17`), so flicker is invisible too. |
| audio | Brief text page voice-over MISSION_BRIEF_<n> (0x7246F0 start, 0x724BF0 stop; missions 1..8, none for 9) | `docs/ghidra/i30d-gaps-690000-760000.md` §G7 | Play and stop in the brief text page open / close via `audio.System`; depends on the .OBJ page above. |
| save | SAVE\Player.dat raw-mode profile file: profile[0x48], name[0x20], i32 nChars, code[0x20] x n, per-character records and inventories (put_short counts, command points); reader / writer 0x4C8810 / 0x4C8BB0 / 0x4C9CD0 | `docs/04-file-formats.md` §10; `docs/00-plan.md` §4 ADR-003; S12:367-387 | Codec in `internal/savecompat` (the heroes grammar exists in `savecompat/sections_misc.go:646` writeProfile); read at profile select and write at store from `engine/carry_over.go:31` (in-memory only today). |
| save | ThrowItem typed accessors (+0x24 i16 finished, +0x26 i32 hit target, +0x6A i16 impact posted, +0x56..0x65 padding) and NewsSnapshot typed record (kind, nation colours, day stamp, name char[21] at +0x2C, xyz) | `docs/ghidra/i40-gameplay-leftovers.md:278` (§5.1); `docs/ghidra/i39-saves-render-leftovers.md:121` (§1.4) | `savecompat/sections_h6.go:31,208`. No consumer needs them (news count 0 in all samples): low. |
| world | Multi-node stage streaming for scenarios 2..7 (2, 2, 4, 10, 8, 5 nodes): per-node stage records; hysteresis loaded' = overlaps(pivot +-8000) or (loaded and overlaps(pivot +-16000)) (0x547630 / 0x5479A0 / 0x44C800 / 0x41C810); per-node +0x43 state; deferred load / unload behind the loading screen; body polygon clear on unload; stream focus of the hero switch (world +0x339 +0x60) | REMAINING.md:87,93; `docs/ghidra/i67-sector-43-15f.md` Q1; `docs/ghidra/i69-body-polygon-and-share-residue.md` Q7; S07:9-23 | Milestone-sized. Every `mp.stage` reader in `internal/engine` (single stage at `engine/mission_preview.go:76,106,135`; stream focus noted at `engine/game_host.go:124`). |
| world | Runtime trigger tick 0x4EF090 for stage CreateTrigger PLAY_ANIMATION (230 shipped), item TriggerType -> item +0x7E (0x4F3DF0), accept-mask test type +0x11C and the THROW gate | `docs/ghidra/i33-string-features.md:76-100` (§2) | Per-tick trigger step next to the structure event posting (`engine/destructible.go`). Triggers are parsed only (`resources/stage_triggers.go:12`); audio uses PLAY_SOUND / AMB (`audio/system.go:456`). |
| world | Hero (type 0) per-substep relocation from the stored body polygon (0x6A45A0 -> 0x6AE610); restore the saved polygon on reject | i69 Q1, Q2 | `physics/drive.go:100-106` uses the stateless `FindPolygon`. Add a stored polygon plus Relocate per substep in Displace. |
| world | Item class 13 SWITCH (TriggerItemName, handler 0x479270, forwards 0x200 to the named item) and class 14 PATH (invisible walk-mesh gate, state writer 0x477360, siege-tower link, InitState) | `docs/ghidra/i64-residue.md` §C1, §C2, §F2, §F3 | `gameplay/structure`; `resources/stage_objects.go:27` parses InitState only. Unused by shipped data (no .stg places switch.pro), so optional. |
| other | Developer console 0x454C80 / 0x454560 (invincible 0x455630, unit_level_up 0x455CC0, unit_add_hp / ep / str / def / dex / lea, add_command_point 0x456960, enable_fog_of_war, del_item 0x456B90); unlocked by typing "coronation" in the main menu (0x70A370, DAT_00A59A6C), then "~" opens prompt 0x45B8B0 / 0x45BC10; "S" after "coronation" starts mission 1 (0x70ACB0) | `docs/ghidra/FACTS.md:100-102,697`; `docs/01-executable-overview.md` §10 | Debug only. New `engine` console behind `DevFlags.SuperCheatMode`. |
| other | Developer hotkeys in 0x52F930 (GetOpenFileName load .sce / .wor, WMV capture to WW_CAP.WMV with 33 ms fixed dt 0x4D7F80, cpuusage.log / sys3d.log / texture.log) and the debug overlay in 0x4D48F0 (frame rate, frame time, far clip, polygons, "Triangle per frame", "Scene Sector Rendered") | `docs/01-executable-overview.md` §4, §6, §10; `docs/03-game-systems.md` §2 | Debug only. `engine` overlay from `rendering.Stats`. |
| other | Test tooling: joa-tools savediff, replay record / run / bisect with the replay file format (version, fingerprint, rules, Sim seed, per-tick input, state hash every N ticks), trace diff, imgdiff, audiotrace, fuzz corpus | `docs/09-testing-strategy.md` §3.3, §7; `docs/07` §4; S13:66 | `cmd/joa-tools/main.go:36-46` (only validate, dump, play-wave, render-pose, movies-info). |
| other | FMA-contraction fence check in CI (explicit float32(a*b) + c in simulation packages) | `docs/09-testing-strategy.md` §6, §8 | `scripts/verify.sh` or `.github/workflows/ci.yml` (neither has the check). |

### 4.1 In Go but Missing from Docs

Taken from the Go-side pass without rechecking. None of these has an address citation in the file; most are port infrastructure.

| Domain | Go file | What it is | Doc status |
|---|---|---|---|
| render | `engine/render_cull.go:1` (viewCull) | Frustum culling, port optimisation | 0 keyword hits in `docs/` |
| ui | `ui/caption.go:1` | Port-added Go-font caption overlay | Only generic subtitle mentions |
| formats | `resources/interfacset.go:1` | INTERFAC.SET sprite rows | Named only in `docs/ghidra/i22-ui-geometry.md` |
| save | `engine/snapshot_entities.go:1` | Engine entity snapshot (feeds save sections) | 1 keyword hit (UNVERIFIED role) |
| render | `rendering/terrain.go:1` (537 lines) | Terrain renderer | Keyword-level in `docs/06-rendering-pipeline.md` / g7 only |
| render | `rendering/skinned.go:1` (252 lines) | GPU skinned mesh upload | Keyword-level (g9 / h7) only |
| render | `animation/actions.go:1`, `rig.go:1`, `skin.go:1`, `bounds.go:1` | Action set, rig, skinning, bounds | Keyword-level (g9) only |
| world | `engine/spawn.go:1` | Stage spawn | Spawn rules spread across docs/ghidra |
| formats | `resources/sellitems.go:1` | SELLITEM table | Only `docs/ghidra/i30b-gaps-4a0000-560000.md` |
| formats | `format/text/pscript.go:1`, `createblock.go:1`, `gameplay.go:1` | Text-format parsers | `docs/04-file-formats.md`, not per field |

## 5. Unverified / Needs Deeper Ghidra Pass

### 5.1 Open in the docs (unknown logic, unread FUN_*, undecidable without the running original)

| Domain | Item | Source | What is unknown |
|---|---|---|---|
| combat | French-mission special: type class 8 -> SMS 0x6E5700(0x4DD980); Special in {4,5,6,9,10,0xB,0xC} -> 0x511060(1) reveal / alarm | `docs/ghidra/i14-kill-handler.md:125` | Doc [S]; effect of 0x511060 unread. |
| combat | Tier >= 4 stuck-projectile detach (type 0xF owner match 0x512830) and 0x4CDA10 on the victim | `docs/ghidra/i14-kill-handler.md:100` | Purpose [S]. |
| combat | THROW (action 0x3A posts event 0x10, radius 50) / THROWN (0x75D540, damage d = row+0x1C*(atk+100)/100, +pi heading, +60 move, action 0x3B) | `docs/ghidra/i41-ui-leftovers.md:456,497` (§G3, §5); REMAINING.md:44 item 26 | Nothing known starts action 0x3A; owner of the heading in step 5. |
| combat | PEFF_R = 7 hit-particle threshold (0x501190:1046, weaponRec +0x9C / +0xA0, always for actions 0x1A / 0x18) | `docs/ghidra/i33-string-features.md:264` | The compared quantity is [S]. |
| combat | Mouse / RTS command-object energy attack 0x43A7D0 / 0x43ACB0 (state +0xDD, raw EGATK_MP 40) | S09:81 | [S] only; no FACTS entry. |
| combat | Aim-assist cone math 0x42BCD0 / 0x42C260 (AIM_MXD / AIM_HA) | `docs/ghidra/i16-teams-hero-items.md:240` | Doc [U]. |
| combat | Item spawn internals 0x456CD0 / 0x464030 (unique_random_list) and corpse fade alpha scale | `docs/ghidra/i14-kill-handler.md:190-192` | [S]. |
| combat | MAX_HIT_POINT ring recursion guard (0x523320 -> 0x497E10 -> 0x4A42F0) | `docs/ghidra/i16-teams-hero-items.md:8` | Go `engine/enhance.go:123` is [H]; shipped data avoids it. |
| combat | Jump impulse duration D and unit +0x237 take-off delay | `docs/ghidra/h2-physics.md:99-100`; `physics/timers.go:19` TODO | Impulse-to-velocity conversion unread. |
| combat | Wall-slide details of the jump (Q2.11 / Q2.22 remainder) | `docs/ghidra/i18-script-population-follow-up.md` §Q2.22 | "remain open". |
| combat | Skill table junk entry read before a heap array (hero_combo with taken == slots; JUMP_ATTACK_B / HORSE_ATTACK_B) | REMAINING.md:168,265; i51 | Needs a heap dump. |
| combat | Event +0x10 hit-script id at mounted H_ATTACK; siege projectile family (0x507FC0 key); 500-unit impact extension 0x4E5D90 / 0x4E6710 | i51 rows; FACTS.md (i30b, [S]) | Undecidable statically; Go `engine/shot_hits.go:210` has no extension. |
| combat | Gate close refusal state 4, gate interact polarity, x87 24-bit control word (sell price, float chains) | FACTS.md:868,869,1117; i52:15; REMAINING.md:167 | [S]; needs an fnstcw capture. |
| combat | Q4.20 chain-key transition / damage multiplier; Q4.21 mounted fall at stability 0 (0x4FEA80 / 0x430190); Q4.22 / Q4.23 knock-down eligibility | `docs/10-unresolved-questions.md:103-109` | Doc 10 rows look stale (REMAINING.md items 9-15, 20, 45 mark most done); reconcile. |
| combat | __ftol targets of 0x4BB950 (barrack order), 0x432B90, 0x594360 (buy predicate), 0x46CA50 (AddModelName clip test); wall +0xE4 / 0x478B40 internals; relation status 4 | `docs/10-unresolved-questions.md:136` (Q4.38); REMAINING.md:173 | Read with `dis.sh`. |
| ai | Stand-up trigger after knock-down (unit +0x1D1) | `docs/ghidra/h3-ai.md:251-253` | Approximate until a runtime capture (Go models it as clip end). |
| ai | LARGE_WEAPON_PUSH slot geometry key names (+0x1AD..+0x1BD) | `docs/ghidra/h3-ai.md:238` | unit.res key names unresolved; also MaxCom think-interval / AI-id keys (`rules/combat.go:221`, g5 Q4.10). |
| ai | 0x505DD0 return-code semantics (3 lock-step, 2 no route, 0 / 1) | `docs/ghidra/i16-teams-hero-items.md:112` | Go substitutes its own path request (`engine/path_share.go`). |
| ai | Action after a cleared path with no new one (original seems to keep the walk; port idles in `standAfterClear`, `engine/path_share.go:228`) | REMAINING.md:91; i69 Q6 | Watch 0x4BEBE9 (AL == 3, walking follower, guide list non-empty) for 60 frames. |
| ai | FOLLOW_UNIT predicate 0x508AB0() == 0 wait | REMAINING.md:81 item 63 | 0x508AB0 unidentified (`engine/ai_exec_t3.go:635-636`). |
| ai | Which node is src[0] of the guide list in 0x6AC050 (0x66E8D0 indexing) | REMAINING.md:171 (B.0) | Read 0x66E8D0. |
| ai | Path budget = think interval [H] | REMAINING.md:89 | Read the original planner budget. |
| ai | Grid-walk order of the enemy search 0x5EF610 (port uses recno order: `engine/ai_play.go:409-411`, `ai_search.go:209`); interact search cell order 0x46C1F0 (`engine/interact_search.go:66`) | REMAINING.md:168,212,221; FACTS.md:913-914,1092; i51 | Log the visited sequence in the original. |
| ai | SHOOT order held while the shot chain runs; DOWN clip on leaving 0x1A; JUMP_B speed applied twice; 0x501190 missing-row path; IDLE2 / IDLE3 missing-row fallback; jump horizontal force 0x437B60; mounted AI skid 0x4533E0 | REMAINING.md:168,214-217; i50 / i51 rows | Runtime or unread (`engine/ai_play.go:835,892,1171,1185`; `ai_shoot.go:40`). |
| ai | AI horse velocity and horse action as the mount's; horse steady speeds 4.53 / 6.23 m/s (derived); variable key id at 0x430480:96 | REMAINING.md:168,172,245,295; doc 10 Q2.35, Q4.44 | Speed capture. |
| ai | Scheme-2 helpers 0x43A580 / 0x43A650 / 0x43A9E0 / 0x43A3B0 and 0x4C1670, 0x42D450, 0x4D1340, 0x49CC30, 0x432100 / 0x434F70 | `docs/ghidra/i36-small-functions.md:50-71,149` | Roles only [S]. |
| ai | IDLE_CC / STOP_CC idle-change chance (0.01) | `docs/02-architecture.md` §8.1; S07:110 [?] | Consumer never identified; `IdleCC` parsed unused. |
| ai | 0x512750 idle-family test on unit +0x217 {1..6, 8, 0x43, 0x59, 0x5A}; unit +0x217 owner | `docs/ghidra/i42-tiny-functions.md:37`; REMAINING.md:177 | No Go hit; meaning of +0x217 open. |
| script | One-argument end_cut_scene reads an unsupplied wipe byte from saved EDI | `docs/ghidra/i30e-weak-facts-recheck.md:24` | Runtime value. |
| script | Place helpers 0x6547A0, 0x653F30 internals and segment helper 0x664C60 | `docs/ghidra/i40-gameplay-leftovers.md:483` | FACTS i59 names them as built-ins; full bodies not read. |
| script | Built-ins that may still return ErrUnimplemented for unshipped content | `docs/08-development-roadmap.md` header; `gameplay/script/builtins_m8b.go:341,1285`; `vm.go:248-257` | Not enumerated. `engine/units_host_test.go:119` asserts none fires on shipped scripts. |
| ui | Exact RS argument of the ~80 FUN_00633500 UI call sites | `docs/ghidra/h7-render-passes.md:151` | Needs an extractor over call sites. |
| ui | SMS ticker draw geometry and colour; level-up banner per-state durations and LEVELn sprite x | `docs/ghidra/i10-messages-levelup.md:37,70,155`; doc 10 Q4.39 | [U] / [S]. |
| ui | Dialog gate DAT_00A5D38B writer; dialog red speech tint when entry +0x335 == 0 (`ui/dialog.go:139` always white); goal-counter tint 0x6DF180; six minimap edge constants | i10:155; i28 §Q3; REMAINING.md:174; doc 10 Q4.39 | Flags and writers unread. |
| ui | MAINMENU\|10 "Version 1.3 ..." draw site; main-menu decor slide pairing (1200 / 1600 / 7680 px/s); main menu widget 2 (+0xD51); reward amount alignment; nation +0x10 dead-count rule of the grade | `docs/ghidra/i15-frontend.md:81,83`; `docs/ghidra/i37-ui-remainder.md:564-574` | Not located or [S]. |
| ui | game_over: 0x62B660 effect, whether 0x6B8AF0 / 0x42B6E0 pause, load-screen +0x8E | `docs/ghidra/i15-frontend.md:108,114,121` | Doc [?]. |
| ui | Raw interfaces not interpreted: upgrade_interface 0x6E6080, kill panel raw rows, military_balance_interface 0x4AF530, help_box 0x6B8D50, scenario start / end interfaces 0x75F580 / 0x755840 | doc 10 Q4.13, Q4.26; `docs/ui-flow-audit.md:94` row 18; S11:13-14,128 | Interpret the h5 appendix rows before porting. |
| ui | Alpha / scale maths of the CRITICAL banner; attention pop-up fade alpha (hidden __ftol args) | `docs/ghidra/i33-string-features.md:297-299`; i35:113; i30b §G5 | Unread arguments (`ui/critical.go:14` has the timeline only). |
| ui | ST<n>_<k> sprites for all 16 strategic entries; other callers of 0x626320 (highlight flag); item +0x10A and unit +0x114 meaning | `docs/ghidra/i41-ui-leftovers.md:498-502`; doc 10 Q4.45 | `ui/strategic.go:170` highlight is Go-only [H]. |
| ui | 0x72CA30 / 0x73B160 strategy-panel slide start (6.0, 200 ms); 0x43A740 item click type 0x1E; 0x4D1B60 speech state | `docs/ghidra/i42-tiny-functions.md:52,54,57` | Not located in Go by address or keyword. |
| ui | RTS exit trigger +0xF5 = 2, 0x4404C0 rts_aim, minimap order mouse-button gate in 0x440B30 | FACTS.md:851; i38:390-395 | Unresolved. |
| ui | Minimap window extents minires +0x21 / 0x25 / 0x29 / 0x2D; zone +0x44 / +0x48 assumed 0 | FACTS.md:741,853; S11:156 | Go uses the i10 formula (`ui/minimap_draw.go`). |
| ui | Credits mask blend (combine 0x11, two textures) look; zero-length frame after the ending Fin fade-in; ending cFaded first-frame gate | REMAINING.md:168,178; doc 10 Q4.45 | Frame capture (`ui/credits.go`, `ui/ending.go:478`). |
| ui | Hardware / non-RTS cursor presentation (POINT00 etc.) | S11:180 | Not traced whether menu and in-mission cursors are drawn outside RTS. |
| ui | Playtest checks: footsteps after the second dialogue of mission 1, target bar scale 78 (was 94), rain blend, pad axis range and button numbering, digital strafe | REMAINING.md:84,131; FACTS.md:850 | Hardware or playtest. |
| render | Fog-colour per-term constants (k_i, stage vectors S+0x48..0x5C) | `docs/ghidra/h7-render-passes.md:48,150` | Not all decoded; blocks the exact formula in section 3. |
| render | Per-pass states of particles, billboards, sky, lens flares and UI (alpha ref left at 0.15); far-plane rewrite only when it moves >= 1 | `docs/ghidra/g7-render.md:133`; `docs/ghidra/g4-camera-input.md:52` | `rendering/scene.go:1021` TODO g7 Q5.4; `rendering/passes.go:271` TODO h7 1.3. |
| render | .AM3 "Mother" bone on attack-clip root keys (0x417F20); animres pair list "a,b;c,d" (0x4185F0, animres +600); baked per-frame mesh branch (clip +0x34 == 1, 0x5AD060) | `docs/ghidra/i25-hero-control.md` §2; `docs/ghidra/i30a-gaps-401000-4a0000.md` row 4185f0; `docs/ghidra/i30c-gaps-560000-690000.md` §Other notes | [H] / not decoded; no FACTS settlement found by grep. |
| render | Selection model materials model\select*.SMO per-pass state; select-ring attach matrix 0x51DCC0 (+0x70..+0x7C); draw-time owner of select..select4 | `docs/ghidra/h7-render-passes.md:154`; REMAINING.md:165,168,300; i35 §2.8 | Trace 0x51DCC0 (`engine/render_select.go:16`). |
| render | Particle def POSITION (token 0x17, def +0x2C..+0x43) added to the spawn origin? | REMAINING.md:168,361; FACTS.md:1325 | Full disassembly of 0x679300 or a watchpoint on def +0x30 (`rendering/particle_sim.go:73`). |
| render | Lightning +0x1C initial value (0xA502B4), strike roll rate (30 Hz tie), right-vector sign (0x60C180); flicker call rate (0x4B01E0) | REMAINING.md:168,297-298,358-360; FACTS.md:1275 | Runtime watchpoints (`rendering/lightning.go:15,58`; `engine/render_lightning.go:111`; `rendering/flicker.go:23`). |
| render | Mission-preview bow palette and SHTLOAD clip on the bow item actor; hand-slot writes 0x50A480 during SHTLOAD; bow arrow in-hand placement | REMAINING.md:165,166,280,320; FACTS.md:1229,1285 | Capture (`engine/mission_preview.go:175`, `weaponwarm.go:17,42`, `shot_draw.go:22,36`). |
| render | Camera boom constants (terrain march step, structure band, face normal, distance clamp, sector pre-cull); slot-0 smoothing block +0xA4..+0xBC (0.437, 30.0, 100.0, pi/4, 25.0, 10.0) | REMAINING.md:168,235-239; doc 10 Q2.6 | Capture or read 0x424010 sector polygons; trace slot-0 consumers (`engine/camera_collide.go:26`). |
| render | Overhead name label scale (about 1.02), colour order, glyph units | REMAINING.md:96,174 | Needs a world-space text pass or a capture (`engine/overhead_names.go:28-33`). |
| render | Render / audio residue: gust sin / cos order (0x7B24B4 / 0x7B2404), merged class-6 decoration actor, three extra 0x5AE590 callers, height fog; movies (mode 14) not gamma-ramped | doc 10 Q5.10; REMAINING.md:176 (says settled by i64 E / i55 Q5); i49:122 | Reconcile doc 10 with i64 E; the Go side was not re-checked. |
| render | Event-system colour draw, pre-warm, lazy 0x41AB50 period ID*100 + 10000 (0x677730 / 0x67DAA0) | `docs/ghidra/i47-particles-effects.md:14-52` | Present in `rendering/particle_sim.go`; rules not compared line by line. |
| audio | SFX mute flag 0x5A1D80 (inactive window zeroes source gain) | REMAINING.md:168,353; i52 | Undecidable (`platform/mixer.go:185`). |
| audio | Music row start versus fade end; ambience channel rules (rain, city); music-director timing; movie decode underrun / output-queue rule | REMAINING.md:168,178,205,208; doc 10 Q1.22 | Runtime listen tests (`audio/music.go:288-300`; `audio/env.go:20-22`; `audio/movie/player.go:26`). |
| audio | TRIGGER_PLAY_AMB_SOUND 0x1000 consumer; consumer of the -99 sound id (TS_ columns); particle emitter gates 0x4AEDE0 | S10:97,120; REMAINING.md:177; i51 | Not located (`engine/audio_play.go:62` treats both trigger kinds alike). |
| audio | Footstep cadence (SOUNDTIME cooldown checked every frame the walk is requested) | FACTS.md:771 | Assumed (`engine/audio_play.go:69` [H]). |
| audio | WAV parse inside 0x59F0B0 assumed plain PCM | `docs/ghidra/i7-audio.md` §2 | The doc did not read the decoder; `internal/format/wave` not compared. |
| save | Gameplay RNG seed for the rain / snow start roll (0xA46022 / 0xA45FA8); weather start minute (not saved); fresh-save open bytes; gate +0x7B zeros on nation gates in Mission2 | `docs/ghidra/i13-save-remaining.md:36`; REMAINING.md:168,304-306; i56 D37 | FACTS.md (i63) says seeded with time(NULL) and not saved, so exact parity is impossible; capture (`engine/savefresh.go:287`, `savecompat/fresh_entities.go:90`). |
| save | news_array 0x52 record body (+0x00 kind, +0x0C, +0x14 day stamp, +0x18 id); throw-item +0x56..+0x65; item classes 4 / 13 / 14 / 18 and facility 3 / 16 never seen in a shipped save; section 9 / 10 per-class readers | `docs/ghidra/h6-saves-assets.md:26-27`; i35:273,315-317; doc 10 Q3.30 | Go writes count 0 (`savecompat/sections_h6.go:26-35`); needs a save taken during a siege mission. |
| save | Section 5 value 0x0A (ending progress); B+0x00..0x04 flag roles; trigger system rec[1] (+0x1D); node +0x50 = 4 reader; e+0x62; e+0x6E = 0 variant; HD != 0 node bounds and WIDTH / LENGTH axes | `docs/ghidra/i11-save-state.md:44,74,145,218`; `docs/ghidra/i12-save-world.md:154,156`; FACTS.md:845 | Written as retail constants (`savecompat/views.go:477-560`, `synth.go:112-116`, `worldsynth.go:47`). |
| save | Original-runtime acceptance of a Go-written fresh .SAV and Player.dat (load, play 10 s, save, reload) | doc 10 Q3.27; S13:60-68; `docs/ghidra/i20-platform-save-open-questions.md` §Q3.27 | Manual run on a scratch install. |
| save | CONFIG remaining defaults +0x04, +0x05, +0x06, +0x08, +0x09, +0x0F, +0x10, +0x2C.., widget-less bytes; tooltip reader polarity | FACTS.md:465; `savecompat/config.go:360` TODO h5 Q1.17 | Semantics unknown; values round-tripped. |
| save | Nation +0x10 reset on load (0x47DE30 / 0x4797A0, double count?); RECRUIT.RES row numbers (level vs price); 0x596DB0(DAT_00A4860C) on window activation | `docs/ghidra/i40-gameplay-leftovers.md:485,488`; REMAINING.md:173 | Read loader order and the callee. |
| formats | HasAntiPortal (+0x1E2) reader; AntiPortalPercentage | `docs/ghidra/i33-string-features.md:207,224` | No reader found; dead by design (dropped as NA). |
| formats | .AM2 trailer grammar 0x5B5350 (tag loop, effect list stride 0x3C); .trk A* tie order / cost functions 0x4EE2E0 / 0x4EDA90; search LOS gate quads and anti-portal corner order 0,1,3,2 | `docs/ghidra/i38-weak-facts-remainder.md:38`; i53 Unit tracks; i56 Q2 | Not checked against `internal/format/mesh`, `world/unit_track.go`, `engine/search_los.go:19` within budget. |
| world | Animated item event 0x100 handler 0x433670; world-script record parser 0x4749C0 | `docs/ghidra/i30a-gaps-401000-4a0000.md` rows 433670, 4749c0 | Not decoded; no FACTS or REMAINING entry. |
| world | Hero z per C_UP_AB ladder step and the missing climb clip (0x4D6320); world item script offsets rotated by item yaw (0x41A740); writer of model +0xC8 (0x41E850) for the pickup sphere | REMAINING.md:168,262,272-274,324 | Read or trace (`engine/ladder_play.go:32`, `world_objects.go:437`, `ground_pickup.go:246`). |
| world | Place slot count +0xC2 of the shipped .map Sec8 records (is the APPROACH_PLACE slot branch reachable?) | i51 rows ai_exec_t3.go:364, ai_teams.go:276 | Data read pending. |
| world | Item SWITCH (13, 0x107 B, ctor 0x434040) / PATH (14, ctor 0x4352B0) bodies; reach test 0x49A010 internals | `docs/ghidra/i31-gameplay-systems.md:418` | `gameplay/structure/reach.go:25` implements reach as [S]. |
| other: input | RTSTuning.Dist initial value (this +0xED before the first RTS entry) | `docs/ghidra/h4-rts.md:191` | Go assumes 700 (`input/camera.go:109-111`). |
| other: input | RTS edge-scroll angle formula (*3.0, per-edge K); ftol(sqrt) vs ceil in formation columns; scheme argument of the RTS callers of 0x4CB5B0 | `docs/ghidra/h4-rts.md:187-188`; REMAINING.md:168,271 | SI-low / U (`input/camera.go:700`; `input/rts.go:560`; `engine/key_names.go:30`). |
| other: input | DirectInput axis range acquisition (dev+0x5E / 0x86) and button-id to physical-button table for the J pad; h1 open items 0x42D270 modal, 0x43C5C0 mounted set, 0x4384E0 ease step | `docs/ghidra/i1-hero-states.md:182`; FACTS.md:849-850 | Config table, not traced (`input/pad.go:13-88`). |
| other | fastflip.sys meaning; second RNG 0xA50490 users; Seven Kingdoms legacy functions (37) reachability; 56 skim-only small functions (0x41A740 .. 0x7294B0); built-in cases 0xF8 / 0xF9; 0x510220 / 0x4D7CA0 / 0x4699F0 partly read; owners of the 13 / 8 / 2 point lists; two qsort sites of 0x44F6B0 | `docs/ghidra/i20-platform-save-open-questions.md` §Q1.3; S01:28; `docs/ghidra/i36-small-functions.md:223-230`; doc 10 Q4.40, Q4.41, Q4.46; REMAINING.md:177 | No shipped behaviour is known to depend on them. |
| other | 32 of 61 [H] guess rows UNDECIDABLE; 71 [H] markers remain in `internal/**` | FACTS.md:1305-1306,1338; REMAINING.md:168,194-409 | Each needs the capture or watchpoint named in the REMAINING.md Guesses section. |

### 5.2 Parity audit 2026-12 claims (docs/parity-audit-2026-12.md)

Commit a75c53e ("Apply parity audit fixes") addressed most of the 80 claims. D3 confirmed about 35 of them in Go. I confirmed 12 more that D3 had left unverified:
- EnvDirector stops at once (`audio/env.go`)
- ChooseTrack ignores the scenario for type 5 (`audio/music.go`)
- Won / Game Over music skips the fade
- No hero footsteps in RTS (`engine/audio_play.go`)
- Quit fade keeps the art through the fade (`ui/quitfade.go`)
- Ending BoxW = x2 - x1 (`ui/ending.go`)
- Main-menu outgoing rows leave first (`ui/mainmenu.go`)
- GameOver Quit / Restart hides `f.over` (`engine/frontend.go`)
- Esc closes PageMenu (`engine/screens.go:759`)
- Stencil shadows before transparents (`rendering/scene.go`)
- Planar reflection with no fog and a FogColor clear (`rendering/scene.go`)
- Potion stack count as i16 (`engine/potions.go:206`)

Still open:

| Domain | Claim | Go evidence | Status |
|---|---|---|---|
| audio | PostActionSound passes the base row MaxDist instead of the variant's | `audio/system.go:429` (`s.post(v, a.Pos, row.MaxDist, ...)`) | Code still matches the claim; check i7 before changing. |
| save | `BuggyStr2` works on Go string bytes, not Windows-1252 | `savecompat/sections_misc.go:199-203` | Depends on whether callers pass 1252-encoded strings; not traced. |
| other: input | `Sampler.Tick` keeps clamped excess yaw beyond +-45 deg | `input/frame.go:200-203` (code now truncates per poll, no carry) | Probably fixed; not proven against i25. |
| ui | Options / save / brief font mismatches | goldens updated in a75c53e (`ui/testdata/options_*.golden`, `menu_*.golden`) | Probably fixed; not compared with i22. |
| all | The remaining ~30 claims that neither D3 nor I listed one by one | see the doc | Not individually re-checked. |

### 5.3 Lines dropped by this audit (false positives or NA)

| Source line | Why dropped |
|---|---|
| D3 MISSING "order cancel bodies for orders 13 and 0x16" | Implemented in `engine/nits.go:20` (orderCancelBody) and called from `engine/ai_play.go:1507`. |
| D3 MISSING "scenario unit list cap 31" | `gameplay/script/builtins_m8b.go:31` (`Generals [31]int`, 0x4CDD40), add_scenario_general at `:412`. |
| D3 MISSING "max EP raise-by-delta" | `engine/card_inventory.go:528-532` (0x45BBA0 rule in upgradeAttribute). |
| R6 MISSING "RTS cursor kind 2 -> 0x6FE340" | Wired at `engine/screens.go:1040-1044`. |
| R1 UNWIRED "joypad FlickDetector" | Called at `engine/hero_actions.go:222` (`ps.flick.Update`). |
| R1 UNVERIFIED "sound variant unitId % WF_RANDMAX" | `audio/system.go:425` passes `a.Unit` to `SoundVariant`. |
| GO STUB_PARTIAL `EffectsForClip` | Consumed by `clipEffects` at `engine/ai_play.go:989`. The TODO at `animation/effects.go:34` and the comments at `engine/ai_play.go:158,994` are stale. |
| GO TEST_ONLY `BaseHost` | Embedded in `engine/world_host.go:17` and `engine/spawn.go:30`. |
| GO DEAD_UNWIRED `ModeSkipToMission` / `ModeNextMissionHop` | Used in `engine/mode.go:60,99` and `engine/frontend.go:88,392`. |
| GO STUB_PARTIAL `playState.rebind` | Not a functional stub: the hero switch works through `swapControlled` (`engine/game_host.go:149`). Moved to section 2.1 as a dead hook field. |
| R4 PARTIAL "RunExit = 2 naming" | Comment-only, behaviour equivalent. |
| GO STUB_PARTIAL `AutoRotationFileName` | The original writer 0x4779E0 has no callers (g6 Q3.8): NA. |
| D3 UNWIRED "AntiPortal helpers" | Dead in the original (i33 §6): NA. |

Reclassified rather than dropped:
- R3 UNVERIFIED 0x42A2B0 / 0x49B7A0 is settled [C] in FACTS.md and moved to section 4 (render, stage point lights).
- R3 UNVERIFIED 0x6CD720 is settled [C] in FACTS.md and moved to section 3 (script, change_camera unit form).

## 6. Prioritized Execution Order

Pure call-site hookups first. The code exists; only the wiring is missing.
- [x] Input options plumbing: copy CONFIG +0x6B / +0x6F / +0x73 / +0x74 / +0x76 into `Sampler.Sens` / `InvertPitch` and the scheme in `newPlay`. See 2.1 other: input, rows 1-2; this also fixes the bow look in `bow_aim.go:303-306`. +0x74 / +0x76 act in scheme 3 only (`engine/ride_fps.go`).
- [x] Set `Sampler.Scoped` and `Camera.Mounted` from the hero ride state each tick (2.1 other: input).
- [x] Apply CONFIG shadow / water levels to `Scene.Shadows.Level` / `Water.Level` in play (2.1 render, shadow-volume row, level half). Note: applied at stage load only, not on a mid-mission options change.
- [x] Wire `structure.PostLoad` after the section-10 restore (2.2 save). Write and restore the gate and wall tails at the same time.
- [x] Call `physics.ClbIdleExpired` from the unit tick (2.2 combat).
- [x] Fill `HeroSlot.Squad`, morale and class in `heroStrip` (2.1 ui). The 0x6FFC40 result is carried on `HeroSlot.SquadClass` and not drawn: both callers in 0x6F9B60 (0x6FC7B8, 0x6FC987) discard it.
- [x] Play the attention voice from `AttentionVoice` when a pop-up opens (2.1 script / audio).
- [x] Use `TooltipLevelAt` in the UI tooltips; use `D3DMipFilter` for the GL sampler (2.2 save). `TooltipLevelAt` stays uncalled by proof: the only CONFIG +0x37 readers sit under 0x488F00, which has no reference in the retail binary (`savecompat/config.go:361-381`).
- [x] Call `audio.System.SetLoading` on loading-screen enter / exit (2.2 audio).
- [x] Bind the existing slot helpers to `World.HasSlot` / `EngineItemClass`, and implement `ItemSize` from item type +0x24 (3.1 ai). `ItemSize` covers structure items, the only ids task 17 can carry; the non-structure stage item array (getter 0x425D20, array 0xA460A0) is not ported.
- [x] Add the RTS_SIEGE_009 `VoicePlaying` test in the workshop tick (3.1 ai).
- [x] Hook `RenderSavePreviewBMP` into `saveDirBackend` and honour `DevFlags.NoSavePreviewPict` (3.1 save).
- [x] Add the Flags & 0x80 reject to the runtime save-load paths (3.1 save).
- [x] Route page hotkeys through `input.Frame` actions 0x22..0x29 (3.1 ui). Note: 0x24 (combo window) has no action or page; page-close Esc is still hard-coded.
- [x] Delete or document the dead Go-only constants and functions (2.1 other rows); remove the stale `EffectsForClip` TODOs (5.3).

Then partials to finish (the rule is in the docs):
- [x] AI world stubs: `TerrainBlocked` (0x5130A0 grid LOS), `NearestHostileProjectile` (0x467C30), `AimError` (0x652F80), `BigReach` / `HeroGateRecno114` (3.1 ai). Note: the 3.1 wording was wrong in two places, per the disassembly: 0x467C30 filters on shots fired by the unit's own target and returns the flight item recno (`engine/ai_world_query.go`, slot recnos in `engine/shot_slots.go`), and 0x430190 has no hero test (mount +0x1E2, class 8, or stored +0x22 > 1). Open: no record stuck in a target (+0x26); a headless boot without `OriginalLoop` starts the game clock at 0, so a shot launched on the first frame is never swept.
- [x] Unit +0x3C9 on-track writers and clears (3.1 ai). Note: the i67 Q3b "clear when the action becomes 0x40 / 0x41 / 0x42 / 0x3C / 0x29 / 0x4E" branch of 0x4BFA10 is unreachable in the original (0x4BAF80 gates the same set first, dis 0x4BAFE5-0x4BB02D), so the port pauses the executor and keeps the order and the id. End bodies 0x4C1670 / 0x4C17A0 run 0x508B90(0,1) (`engine/ai_set_idle.go`). Open: game over (`engine/hero_actions.go:289-292`) misses the hero's `rand(5)` idle draw and skips corpses (0x6B8AF0 has no death test); `stopSkid` (0x4533E0) is not reachable in live play because AI riders never get actions 0x44-0x46; the mover step is not gated in hit reactions (`engine/mission_preview.go:615`).
- [x] Mounted turning 0x43DAB0 with the TURN_ANG clamp and the scheme-3 +-15 deg window (3.1 combat). The unsourced strafe turn is removed; K/J steer through `rideSteer` / `rideSteerAir` (`engine/ride_fps.go`, `input/mounted.go`). Open: the action 0x18 / 0x1A blocks and the velocity re-point are not ported because 0x43D560 has no caller (FACTS `[C]`).
- [x] Critical counters +0x1B5 / +0x1B7 (3.1 combat). Counters in `engine/combat_kill.go` (`critTally`, melee only; shots do not tally) with the CK banner state of 0x509D70. Open: the CK sprite draw (`ui/critical.go`).
- [x] AI seed 16-bit wrap (3.1 combat).
- [x] Garrison skill auto-upgrade 0x4A95A0, which also fixes the RNG stream order (3.1 ai). Includes the 0x4CD510 == 2 mode flags (+0x10C). `engine/unit_autoupgrade.go`; the uncompacted combo list of the original is kept on purpose (dis 0x4A9841).
- [x] Victory open 0x6E7900 side effects (3.1 script). `engine/victory_open.go`. Per disassembly 0x4E4520(7, 0x7F, 1..) fills the IDLE task block stored by 0x527FB0 (not a director cue); mission 5 skips only the order cancel and task store, 0x508B90(0,1) still runs for every unit.
- [x] Script stubs: `drop_item_on_floor`, `get_default_weapon`, `can_rush_attack` / `can_energy_attack`, the garrison count in `enemy_exist_in_place`, the `enable_unit_physic` reader, the `change_camera` unit form, and the `end_cut_scene` slot restore (3.1 script). `engine/drop_floor.go`, `engine/attack_gates.go`, `engine/body_off.go`, `engine/cutscene_camera.go`. Per disassembly: the energy gate is HP +0x135 > 3 * costHP and EP >= costEP; 0x4AB020 returns a running count, not 0/1; +0x3B8 is a body-less straight walk to +0x3CD, not a freeze. Open: a hero slot-B item has no drawn model, so `drop_item_on_floor` places it at the unit position (`engine/drop_floor.go:116-118`).
- [x] Crew cascade weapon re-draw and DismissCrew re-equip (3.1 combat). `engine/crew_weapons.go`; `ReleaseSlot` is link-only per 0x535020. The dead script `attachweapon:` side key is removed.
- [ ] UI partials: save-name edit box (63 chars, width, caret), dialog portrait FLINF and armour, objectives hover panel, siege page rows (use `ui.SiegeUnits`), RTS right-click kind 10 barrack / workshop, HUD hold voice, attention pop-up renderer 0x4D8C10 (3.1 ui).
- [ ] Render partials: MaterialColours in play draws, IsSmo particle combine and yaw, minimap hero .SMO markers, level-up quiet flag, AM2 bone remap, unique death drop extras (3.1 render / world).
- [x] Clear-ground shape tests 0x6A31D0 and the walk-polygon blocked state via `NavMesh.SetBlocked`, plus the wall nav box +0xE4 (3.1 combat / world). `physics/overlap.go`, `world/navbox.go`, `engine/struct_nav.go`. Open: NeedCollision without CollisionType has no default sphere (0x41E850); `dismountSpotAt` (`engine/mount_play.go:228`) still passes the CollisionType radius; the second 0x693170 site in 0x52C490, the 0x5102A0 writer and hidden units (0x41FCC0) are not ported; no per-sector show / hide.
- [x] Model footprints 0x4A2B20 from the stage loader (writer 0x6AD270), so `wallPasses` can be true (3.1 world).
- [ ] CPU-dependent CONFIG defaults: pass a measured MHz to `DefaultConfig` / `LoadConfig` (3.1 ui).

Then missing features with a complete spec:
- [ ] Quick save / quick load F5 / F6 with popup and 3000 ms notice (4 ui).
- [ ] Kill / goal-counter panel (4 ui; feeds from `WorldState.KillIface`).
- [ ] Options slider hold auto-repeat 0x760DF0 (4 ui).
- [ ] REMAP KEYS page, then CONFIG +0xB4 / +0xB5 binding persistence (4 ui, 2.1 other: input).
- [ ] SMS rows 11-14, WORKSHOP 0x11 and SYSDET 1 producers (4 ui).
- [ ] Level-up arrow LEVELARR / LEVSTEP (4 ui).
- [ ] RTS minimap click 0x717650 / 0x717700 / 0x717240 / 0x44CFB0 (4 ui; the mouse-button gate is still open, so start with the left button).
- [ ] Brief text page (.OBJ) plus the MISSION_BRIEF_<n> voice-over (4 ui, 4 audio).
- [ ] Townships and commanders pages; speaker display-name portrait table 0x4AA3C0 (4 ui).
- [ ] Hero dodge taps 5..7 (4 combat).
- [ ] Undying hold (+0x114 == 1) and the death ragdoll impulse 0x6B11A0 (4 combat).
- [ ] Runtime trigger tick 0x4EF090 for PLAY_ANIMATION triggers (4 world).
- [ ] Render features: stencil shadow volumes (#S / #V load), texteff.res, sun / moon billboard, lens flare, slash trail, sky planes without fog, stage point lights with the 0x42A2B0 ramp (4 render).
- [ ] Player.dat codec and carry-over persistence (4 save).
- [ ] Coarse /32 planner 0x66CB40, then wire `leggedPlanStart` (4 ai, 2.2 ai).
- [ ] Hero per-substep body relocation and the stored hero polygon (4 world; also clears the hero fallbacks in 3.1 ai).
- [ ] Multi-node stage streaming (4 world). This is milestone-sized and unblocks `sectorOf`, `change_camera` on unloaded stages and the section-19 trigger gaps.
- [ ] Test tooling (savediff, replay) and the FMA-fence CI check (4 other).
- [ ] Debug-only extras when wanted: console and "coronation", developer hotkeys and overlay, F10 capture (4 other, 4 ui).
- [ ] Optional: SWITCH / PATH item classes, scheme 2 click-move, ThrowItem / News typed accessors (4 world / combat / save).

Then items that need another Ghidra pass or a runtime capture before coding:
- [ ] Stuck arrows ARW_ATH / ARW_TIME: confirm the attach and expiry rule in Ghidra (4 combat, flagged).
- [ ] Arrow-structure shape test: read 0x41E850 for the default sphere (3.1 combat, 5.1 world).
- [ ] Fog-colour per-term constants, then replace the heuristic fog (5.1 render, 3.1 render).
- [ ] Attention pop-up and CRITICAL banner `__ftol` arguments (5.1 ui).
- [ ] THROW starter, PEFF_R compared quantity, French-mission special, aim-assist cone (5.1 combat).
- [ ] Raw interfaces: military balance, upgrade, help box, scenario start / end (5.1 ui).
- [ ] 0x508AB0, 0x66E8D0 indexing, the path budget, the 0x505DD0 return codes and the step-5 clear watchpoint (5.1 ai).
- [ ] Runtime captures: grid search order, lightning, particle POSITION, camera boom constants, horse speeds, music and ambience timing, save acceptance by the original (5.1).
- [ ] Parity-audit residue: PostActionSound MaxDist, BuggyStr2 encoding and the unlisted claims (5.2).
