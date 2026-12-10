# 08 — Development Roadmap (Phase 7)

> Status: **Phase 7 done** (review fixes applied). Implementation: M1, M4, M6, M2, M5, M7, M3 done (VS1 playable: `game -mission 1 -play`), **M8a done 2026-12-09** (script parser/VM, 34 core built-ins), **M8b done 2026-12-10 with remaining gaps** (all 407 built-ins registered, 109 implemented in the last batch and 6 documented stubs; i8 population and cut-scene rules applied; script playthrough harness; guesses [H] remain), **M11 second slice 2026-12-10** (i9/i10 applied; brief, victory, buy, letter, menu, options and save/load pages, RTS cursor layer; UI wired in windowed `-play`), **M12 parts 1-2 2026-12-10** (fresh-save synthesis of all 20 sections and the save/load backend; manual acceptance in the original still pending), **M10 done 2026-12-09** (audio, with [H] gaps Q1.18-Q1.22). Milestone numbers M1–M13 equal the deep dives S01–S13 (`00-plan.md` §2). The **build order** follows dependencies (doc 07 §12), so the milestone numbers are not built in numeric order.
> Architecture and package names: doc 07. Test methods: doc 09 (Phase 8). Implementation starts only after this roadmap and doc 09 are reviewed (`00-plan.md` §3 rule 1).

## 1. Shape of the plan
```
M1 core ─► M4 resources ─► M6 entities ─► M2 renderer ─► M5 animation ─► M7 world ─► M3 input/camera
                                                                                        │
            VS1 "walk the stage" ◄──────────────────────────────────────────────────────┘
M8a script VM + core built-ins ─► M9 combat/AI ─► VS2 "a fight" ─► M8b campaign built-ins ─► M10 audio ─► M11 UI
                                                                    VS3 "Mission 1 playable" ◄────────────┘
M12 savecompat ─► VS4 "campaign + saves" ─► M13 compatibility/parity campaign ─► 1.0
```
Each arrow means "needs". Work that does not depend on an arrow may run in parallel: format codecs (M1/M4) feed everything, and `savecompat` snapshot codecs (M12) can start as soon as M1 exists, because their schemas are already validated by the spikes.

## 2. Vertical slices (playable checkpoints)
| Slice | After | What a tester can do | Parity bar |
|-------|-------|----------------------|------------|
| **VS1 Walk the stage** | M3 | Load Mission 1's stage from the user's install, see terrain/sky/lighting, walk Joan around with the follow camera, collide with walls, path-find a click target | screenshots at the RT5.4 poses match in layout (camera, FOV, light stage); terrain heights exact |
| **VS2 A fight** | M9 | Spawn enemies from the `.uni` placements, fight with combos, blocks and energy attacks; AI engages, strafes and attacks | damage numbers equal the S09 formulas for scripted inputs; AI decisions equal the reference rolls for a fixed `Sim` seed |
| **VS3 Mission 1 playable** | M11 | Start from the main menu, play Mission 1 with its script, objectives, dialogue, HUD, music and sounds, win or lose | script trace matches the reference execution model; UI layouts match screenshots on the 1024×768 canvas |
| **VS4 Campaign + saves** | M12 | Play any mission, save/load, continue a retail save, and load a Go save in the original | byte-exact round-trip on all sample saves; Go-written saves load in the original |
| **1.0** | M13 | Full campaign at parity, with enhancement rules available but off by default | doc 09 release gates |

## 3. Milestones in build order
Every `format/*` package and every spike has exactly one owning milestone (the "Codecs & spikes retired" bullets): `res`, `dbf`, `text` M1 · `image` M4 · `light`, `level` (static), `mesh` (smo) M2 · `mesh` (am*) M5 · `level` (pfd) M7 · `script` M8a · `wave` M10 · `font` M11 · `sav` M6 (partial) and M12.

Size is a rough relative estimate in **ideal engineer-weeks** for one experienced Go developer. Treat it as a planning aid, not a commitment; doc 09 adds test effort inside each milestone.

### M1 — Engine core (S01) · ~4 weeks
> **Ghidra update (g2, i5):** the original loop is variable-timestep at ~500 Hz (30 fps limiter dead, `docs/ghidra/g2-engine.md`). **Go status (2026-12-09):** the variable-step loop is now the default, verified against the original in `docs/ghidra/i5-loop-verify.md` (wall-time clock seeding, 2 ms limiter remainder, event pump before frame work, speed-0 pause via `SetPaused`, `FrameInfo` with real and scaled dt). The fixed 30 Hz accumulator (`-fixed-tick 30`) and `-synthetic-clock` remain opt-in for deterministic tests and captures; the deliverable text below describes the fixed loop that was built first.
- **Depends on:** nothing.
- **Inputs:** doc 01 §5–9, doc 02 §3, S01, S04 §2, S12 §2, doc 07 §3–4.
- **Deliverables:** `internal/engine` (fixed 30 Hz loop with ≤ 5 catch-up ticks, integer-ms clocks 33/33/34, deferred game-mode FSM, devflags from `*.SYS`, slog logging); `engine/rng` (bit-exact LCG, `Sim` + `Cosmetic`); `resources/vfs` (case-insensitive, Windows-1252, read-only install + user dirs + media overlay); `format/res`, `format/dbf`, `format/text` promoted from the spikes; `platform` window + GL context + input devices; `cmd/game` boots to a blank window and `cmd/joa-tools validate` checks an install. Repository hygiene: `src/.gitignore` (local captures in `tests/testdata-local/`, binaries, caches, copies of game files) is in place, created during Phase 8 already.
- **Codecs & spikes retired:** `format/res`, `format/dbf`, `format/text` (retires spikes `res`, `dbf`).
- **Acceptance:** RNG matches recorded sequences from the original algorithm (property tests for `n ≥ 65,536` wrap); clocks advance exactly 1,000 ms per 30 ticks; all spike tests for res/dbf pass against the new packages; CI import-rule check is active (doc 07 §3).
- **Closes:** nothing open is required. Q1.1/Q1.6/Q1.9 are noted where modes are added.
- **Risks:** CGO toolchain on Windows (MinGW-w64), mitigated by a documented setup script and CI on Windows.

### M4 — Resource loading and catalogues (S04) · ~3 weeks
- **Depends on:** M1.
- **Inputs:** doc 04, S04, doc 03.
- **Deliverables:** typed catalogues for `STD.SET` (140 tables) and `INTERFAC.SET` (81), `GAMEPLAY.RES` with **per-key atoi/atof typing** (S09 §1), `item.res`, `unit.res`, `animscr.res`, `.scr` steps; texture loading (DDS/TGA/BMP/PNG/JPEG, quality search order); asset cache and async streaming (2 workers); `joa-import` (ADR-002, exact FFmpeg profile, verification by decoding).
- **Codecs & spikes retired:** `format/image` (DDS, TGA, BMP; PNG/JPEG via stdlib).
- **Acceptance:** every catalogue loads from the reference install; `GAMEPLAY.RES` effective values equal the S09 §1 table (`DEF_RAT` 0, `DEX_DAM` 1, …); `joa-import` produces media the Go decoders accept.
- **Closes:** Q3.7 (name case sensitivity, by test), the remainder of Q2.9 (encoding).
- **Risks:** FFmpeg availability on user machines, so the game must run without media (ADR-002).

### M6 — Entities (S06) · ~3 weeks
- **Depends on:** M4.
- **Inputs:** S06, S01 §2, S12 §3.5.
- **Deliverables:** `entities.SlotArray[T]` (1-based recno, LIFO free list, `0xEEEEEEEE` filler, zeroed deleted slots); `Unit` (typed known fields + raw 0x432 shadow), `Item` (class + extra record table), `Facility`, `Nation`, `Place`, `Projectile`; unit-type definitions; equipment/containers with the fixed dimensions (1,4,1)/(1,6,8)/(1,6,4). **`savecompat` bootstrap:** record-mode primitives (`write_rec`/`put_*`), the `.SAV` header and 20-section splitter, and the snapshot DTOs for the entity sections **7 (nations), 9 (facilities), 10 (items), 13 (units)**, so the acceptance round-trip below is possible.
- **Codecs & spikes retired:** partial `sav` (framing + entity-section DTOs move into `internal/savecompat`; the spike stays for the other sections until M12).
- **Acceptance:** randomized create/delete sequences reproduce the original free-list order; round-trip of entity snapshots taken from the sample saves through `savecompat` DTOs.
- **Closes:** part of Q4.5 (field map grows with each subsystem).
- **Risks:** unknown unit-record fields. Mitigation: the raw shadow keeps them byte-exact.

### M2 — Renderer (S02, doc 06) · ~7 weeks
- **Depends on:** M1, M4 (M6 only for draw-data types, not imports).
- **Inputs:** doc 06, S02, S07 §2 (terrain data), S05 §3b (palettes).
- **Deliverables:** `rendering` device (GL 3.3), state cache, scene with sectors and anti-portals, the original pass order, GLSL permutations from the NVLink fragment vocabulary (transform, lights, fog incl. height fog, scattering, clip plane, skin), terrain from `.gri` (height `int16(p8:p7)`, layers, holes, vertex RGB), static meshes (`.SMO`), sky/clouds, light stages (`.day` → `common.lgt`/`.sca`, `special.*`), hard stage switches, z-pass stencil shadows, water levels 0/1/2 + EMBM, 512×256 save-preview render, 2D batcher, 1024×768 virtual canvas. **Self-contained static scene for captures:** loads static scene geometry from `.stg` (sectors), `.gri` (terrain) and `.por` (anti-portals) without gameplay entities; a static camera that evaluates a pose or a single `.cm` keyframe; and a headless **frame-capture command** (`cmd/joa-tools render-pose --stage … --pose …`, also `cmd/game -capture`). **Particles and grass rendering:** billboard/particle plane types and the dynamic-grass renderer (generation from terrain planes, distance alpha). Their simulation lands in M7.
- **Codecs & spikes retired:** `format/light` (`.day`, `.lgt`, `.sca`), `format/level` (`.gri`, `.pln`, `.por`, `.stg`), `format/mesh` (`.smo`) (retires spike `render`).
- **Acceptance:** terrain geometry equals `.PLN` reference vertices (spike rule); screenshot comparison per light stage at fixed poses, produced by the capture command (doc 09); water and shadow options reproduce RT5.1/RT5.3 captures.
- **Ghidra update (wave 2, h7):** Q5.7/Q5.8 are closed by decompilation: per-pass render states for sky, clouds, sun/moon, flares, particles (pairs 5/2, 5/6, 5/7), trails, markers, glows, health bars, UI, text and cursor; pass key `material+0x40` (1 opaque, 2 transparent); clear values (z 1.0, stencil 0, colour = fog colour on vertex-shader HW; per-light shadow pass stencil 1); vertex linear fog formulas; ZBIAS 1 = RS 47 -> `glPolygonOffset(-1,-1)` [scale H]; RS `0xF` dead; light stages snap at load (`0x4A5630`) and blend linearly over `Duration` at runtime (`0x4A7F70`). **Go status:** `rendering/passes.go` and `material.go` implement the builders, `FogDistance`, clear constants and polygon offset (`platform.SetPolygonOffset`); remaining M2 work is wiring the combine tables to shaders, the scatter-derived fog colour, and capture comparison.
- **Closes:** Q5.4 (texture stages, by capture), Q5.7/Q5.8 (wave 2), Q2.13 remainder (FOV, up-axis; RT5.4), Q3.18 if possible.
- **Risks:** largest single milestone. GLSL port of scattering and EMBM looks; driver differences. Mitigation: capture-based comparison, rules switches for fallbacks.

### M5 — Animation and skinning (S05) · ~4 weeks
- **Depends on:** M2, M4, M6.
- **Inputs:** S05 (§3a keys, §3b palettes, §3c data binding), doc 04 §6.
- **Deliverables:** `.AM1/.AM2/.AM3` runtime (affine key sampling in ms), `BLEND_TIME` cross-fades, action tables (`UPPERFILE`/`UPPERNAME`, `START_TIME`/`END_TIME`), hit scripts (`animscr.res`), bone-name attachments (`bip01 R/L Hand`, named nodes), GPU skinning with uniform-buffer palettes (≥ 133 bones), morph targets if needed (Q3.4).
- **Codecs & spikes retired:** `format/mesh` (`.am1`, `.am2`, `.am3`) (retires spike `mesh`).
- **Acceptance:** sampled bone matrices equal reference keys at key times; the hit window and cone tests match `animscr.res`; visual check of combos against captures.
- **Ghidra update (wave 2, h6):** no mount socket exists (rider and horse share one skeleton in the `.AM3`); AM2 effects fire once at clip start (file-order walk, window `[start,end]`, +5 s expiry) and alpha/colour bytes are `(int)(v*255)`; MDA 3rd/4th vec3 unused; `0x5C8360` normal-blend bug documented (S05 §3d). **Go status:** `animation/effects.go` (`EffectsForClip`, `ColourByte`) done and tested; wiring into the animator and particle scheduler is open.
- **Closes:** Q2.17 remainder (mount socket: none; layering: none), Q3.4 (`.MDA`/`.MA`/`.AMT`/`.NOD` if any shipped asset needs them), Q3.12.
- **Risks:** blend curve shape [S], resolved by captures.

### M7 — World, navigation, collision (S07) · ~5 weeks
- **Depends on:** M5, M6.
- **Inputs:** S07, doc 04 §7, S06 (`.uni`/`.pla`/`.ter`).
- **Deliverables:** stage chain (`scenario_0N.scr` → world → stage), entity population from `.uni`/`.pla`/`.ter`, `.pfd` nav mesh with A* (generation stamps, sorted open list, class key, narrow-polygon rule), ground height from nav polygons, collision cylinders, weather and day cycle state; `physics` movement (walk/run/shift speeds, `WK_DIST`, `TURN_ANG`), ballistic projectiles (46.1 u/m, g·GL, 0.2 s lob retries), knock-back. **Particles:** pscript parsing (`script\pscript\*.txt`, 266 files: systems, emitters, event sequences) and particle simulation in the tick (emitter → event sequence → particles; `Cosmetic` RNG stream). **Dynamic grass** generation and update per grid (rendering is M2). M7 adds the gameplay layer on top of M2's static scene: `.uni`/`.pla`/`.ter` entity population and `.pfd` navigation/collision.
- **Codecs & spikes retired:** `format/level` (`.pfd`) and `format/text` (pscript grammar) (retires spike `level`).
- **Acceptance:** A* paths equal reference paths for recorded queries (doc 09); projectile launch vectors equal the solver formula; entity counts/positions after stage load equal the samples' unit sections.
- **Closes:** Q2.11 (movement integrator, with RT4.6), Q3.17 remainder, Q2.14 remainder.
- **Risks:** the movement integrator is not yet decoded. Mitigation: RT4.6 captures plus code reading early in M7.

### M3 — Input and camera (S03) · ~2 weeks → **VS1**
- **Depends on:** M7.
- **Inputs:** S03, `DEFAULTK`, `CONFIG.DAT` bindings, `.cm`.
- **Deliverables:** bindings and remapping, action mapping, interactive follow camera (orbit pose model), **animated** `.cm` track playback (interpolated, unwrapped `h_dir`; M2 only evaluates single keyframes), RTS mode toggle, selection and order actions. **Not in M3:** command-point state, mission-init refill and the 1:1 XP gain belong to `gameplay` (M9), because `input` may not import gameplay (doc 07 §3). M3 only displays and spends through a gameplay interface.
- **Acceptance:** `.cm` playback reproduces the keyframes; RTS selection and order actions produce the expected task/order requests.
- **Closes:** Q2.6 (camera tuning, by captures), Q2.15, Q4.6 remainder (RT4.5).

### M8a — Script VM and core built-ins (S08) · ~4 weeks · **DONE 2026-12-09**
- **Depends on:** M6, M7.
- **Inputs:** S08 (§2 grammar, §2.1 semantics, §3 execution), the built-in table.
- **Deliverables:** lexer/AST from the spike, interpreter with the original's precedence and short-circuit rules (`&&` short-circuits inside expressions, `||` never, condition-level split), `WAIT` continuations, file-local variables, `SCRIPT()` includes, per-tick driver with timers and end conditions; the **core built-ins** that native AI and mission set-up use (`search_for_unit`, `set_unit_mode`, `set_unit_attack_behaviour`, `get_unit_range`, `get_curr_task_para`, `give_task`/`give_order`, spawn and placement, stage and flag access, …).
- **Codecs & spikes retired:** `format/script` (`.sce`, `unitAI.res`) (retires spike `script`).
- **Acceptance:** all 35 `.sce` and 18 `unitAI.res` scripts parse; expression semantics tests from S08 §2.1; per-tick traces of Mission 1's first minutes match the reference model.
- **Closes:** Q2.1 (with RT4.4), Q4.3, Q4.4, Q4.7.
- **Go status:** `internal/format/script` supplies the parser and built-in metadata. `internal/gameplay/script` supplies the VM, core handlers and per-tick driver. See [S08 §9](subsystems/S08-scenario-scripting.md#9-go-status) for M8b coverage.
- **Ghidra update (g1):** Q2.1, Q4.3, Q4.4, Q4.7 and Q2.7 are already **resolved by decompilation**; RT4.4 is optional. Build to the spec in S08 §2.1/§2.3/§3: persistent cursors with run codes 1/0/2/-1, `WAIT` poll-only-after-first-entry (11 blocking FUNC ids + `give_order`), global `pause_script` deadline, `init{}` re-run after load, `ResultType` instead of `argClass`, ACTION names resolved at parse time (`SPECIALn` = 100+n), operator −0x2E = pow (no `%`), training mode unreachable.

### M9 — Combat and AI (S09) · ~5 weeks → **VS2**
- **Status:** play mode runs AI, combat and combo chains. In authored missions, scripted changes to alliances and unit nations reach hit checks, AI enemy searches and RTS attack orders. See [the question register](10-unresolved-questions.md#phase-4--gameplay) for remaining combat and AI details.
- **Depends on:** M8a, M5, M7.
- **Inputs:** S09, S06 §3.1 (enhancers), 05.
- **Deliverables:** melee and ranged damage (exact term order, `k1`/`k2`/combo level), block (±70°, chance × `_A`), knock-down and invincibility, energy attacks (`EGATK_MP`), XP and **command points** (state at controller `+0x08`, refill to `MAX_COM` at mission init, 1:1 gain with the main character's XP, cap; S03 §4), difficulty factors, enhancer combine rules; native AI: unit-type dispatch, engage/attack/group handlers, orders 1–22, then the secondary handlers.
- **Acceptance:** formula tests against hand-computed tables; RT4.1/RT4.2 statistics within tolerance; AI decision traces for fixed seeds.
- **Closes:** Q4.10, Q2.12 remainder, Q2.19 remainder.

### M8b — Campaign built-ins (S08) · ~4 weeks
- **Status (done 2026-12-10 with remaining gaps):** all 407 built-ins have registered handlers (`internal/gameplay/script/builtins_world.go`, `builtins_units.go`, `builtins_m8b.go`; hosts in `internal/engine/world_host.go`, `units_host.go`). 109 of the last batch are implemented; 6 are documented stubs that return the zero value: `is_facing_enemy`, `can_attack_down`, `unit_dist_to_track`, `get_default_weapon`, `get_minimap_icon_display_enable`, `switch_controllable_unit` (Q4.27). **i8 applied** (`docs/ghidra/i8-population.md`, Q4.24): `SeedMission` runs the `.UNI` pass (recnos 1..N) before the script's first pass, `-play` runs the mission's own script by default (`-no-mission-script` populates from map objects only; `-mission-script <VFS path>` still overrides), cut-scene wipe states 6/7/8 with the original timings, brief/buy/letter closed by the player (`ManualClose` plus `CloseBuy/CloseBrief/CloseLetter`, `FinishDialog`, `ChooseDialog`; without a UI the harness dismisses them on the next tick), dialogs as a typewriter, and case-insensitive name lookups. **Harness:** `engine/script_playthrough.go` and `gameplay/script/end_conditions.go` (the original end-condition driver `0x471620`) run all 35 shipped scenario scripts on a synthetic clock (`game -script-playthrough`, `TestScenarioScriptPlaythrough` with `JOA_DATA_DIR`). No call of the 35 scripts reaches an unimplemented built-in. Result: with the primary goals forced to WIN halfway **13 of 35** scripts end in a win; **plain and oracle modes reach 0 of 35**, as expected because nothing plays the mission. **Gaps:** the guesses [H] in S08 §9 (typewriter rate, `cut_scene_move` key times, capture width, Q4.28), the 6 stubs, live consumers for gates, walls, inventory, territory and barracks state, and a real playthrough (a bot that fights and walks) that reaches the end conditions without forcing.
- **Depends on:** M9.
- **Deliverables:** the remaining built-ins used by content (262 FUNC + 4 DIALOG in use; then the rest of the 407 by priority): cut scenes, dialogue, camera commands, economy, objectives, letters, UI hooks.
- **Acceptance:** every built-in used by shipped scripts is implemented; each mission's script runs to its end conditions in an automated playthrough harness (doc 09).

### M10 — Audio (S10) · ~3 weeks
- **Status (done 2026-12-09, original-driven per `docs/ghidra/i7-audio.md`):** `internal/format/wave` (PCM WAV); `internal/resources` sound and voice banks (`WAVE.RES`, scenario voice RES ids `0x4001+`), stage `.stg` sound triggers and the media-cache music decoder; `internal/platform/mixer*.go` (12 SFX slots with steal-farthest, linear-clamped distance model from the 3D option, 1 music and 3 environment sources, option volumes, mute on focus loss; OpenAL device on macOS CGO, recording fake for tests); `internal/audio` (action-row sounds with the `WF_RANDMAX` variant rule, the delayed `0x800` event queue with range cull and duplicate skip, terrain footsteps, stage triggers, voices, the music director with 8 s fades and battle hysteresis, three environment channels with 5 s fades); engine wiring in `internal/engine/audio_*.go` and `dialog_voice.go` (`set_dialog_voice` line key `atoi(arg+1)`, override `.wav` hook). **Gaps:** footstep terrain/water/rain and church/city inputs are not exposed by the world layer (Q1.18), the `0x1000` ambient handler (Q1.19), the ranged `0x33/0x38` target gate (Q1.20), block-action sound (Q1.21), music only from the `joa-import` media cache and ambience channel choices [H] (Q1.22), and the Mode 14 media stream player (not started). Only macOS has an OpenAL device so far; Windows and Linux devices are pending.
- **Depends on:** M4, M7 (positions), M8b (script-triggered sounds).
- **Deliverables:** `WAVE.RES` bank, `SOUND` table (2D stereo / 3D mono, distances, roll-off, variants by `unit.id % WF_RANDMAX` over sorted rows), music director (types, scenario ranges, 8 s fades, battle hysteresis), ambience by time and weather, speech/barks, streaming from the media cache. **Media stream player** for Mode 14 movies: MPEG-1 video + MP2 audio from the `joa-import` cache (`gen2brain/mpeg`), audio routed through OpenAL, frames handed to the renderer as a texture; a clean skip when the movie is not cached or on a key press. Legacy marker behaviour is irrelevant.
- **Codecs & spikes retired:** `format/wave` (`WAVE.RES`).
- **Acceptance:** music-state traces for scripted situations; distance attenuation curves equal OpenAL parameters from the table.
- **Closes:** Q3.2 remainder (variant selection on missing files; closed: `HIT_MACE` has no missing files). **Opens:** Q1.18-Q1.22.

### M11 — UI (S11) · ~8 weeks → **VS3**
- **Status (first slice 2026-12-10):** `internal/ui` (draw-list framework: elements, layout on the 1024×768 canvas, text with `%N` formats, raster, renderer into the 2D batch), `internal/format/font` (`.fin` fonts), `internal/rendering/atlas2d.go` (atlas textures for the 2D batch), `internal/resources/ui_assets.go` (INTERFAC.SET sprites, font and tile loading). Built: HUD (player panel, hero slots, target panel), minimap (tiles, markers, pulse), F1 character card and inventory, message log book with pagination, hotkey page dispatcher (`ui.Pages`) and dialog caption draw lists, each with golden draw-list tests (`internal/ui/testdata/*.golden`). *(first-slice wiring and [H] list superseded by the second slice below.)* GLFW cursor snapshots use framebuffer coordinates for picking on HiDPI displays.
- **Status (second slice 2026-12-10):** **i9 applied** (commit a300dbe): original fonts per interface (verdana_12 outline HUD numbers, `Goudy14(22) white` dialog, `Times_10` log, `Goudy_Bold_Gold_24` card name), XP percentage label and the 30-row `LEVEL` table from `STD.SET` (`entities/level.go`, level-up loop with ATT/SKI points), typewriter at 40 chars/s on the real clock, dialog 892x105, wipe texture 512 wide, `cut_scene_move` times from `cutscene.cm`, minimap extents by integer division of the `.wor` grid; HUD, F1 card, message log and pause are wired into `-play` (windowed play shows the UI by default, `-hud` forces it; off with `-headless`/`-capture`). **i10 applied** (eb532ba): the dialog has no panel of its own and draws on the letterbox bar only (gate = cut-scene state 2, alpha 255; bar height `W*55/640*alpha/255` = 88 px), the message log is deduplicated by (mission, text) and fed only by dialog lines and attention messages, the SMS ticker (`ui/sms.go`) carries pickups and area names, level-up refills HP/EP and plays the sounds `EXPUP`/`LEVELUP` (not messages; `engine/progress_play.go`), HUD box A is ranged ammo, the F3/F4 potion item types and best-fit pick rule (`|amount - missing|`) are coded (key wiring into play not confirmed), HUD portrait = unit-type `CFileName` + `1`, minimap tile transform with the `[H]` neighbour table (`ui/minimap/tiles.go`). **Second slice proper** (ca09ada): mission brief (F12) and debrief, victory, buy (`resources/sellitems.go`), letter, ingame menu (Esc), options (five pages over `CONFIG.DAT`), save/load pages (F9 menu, F7/F8) and the RTS layer (`ui/rtscmd.go`), all with golden draw lists in `internal/ui/testdata/` and wiring in `engine/screens.go`. **RTS layer finding:** the original has **no clickable command bar**; `RTSICON` holds the cursor frames and `0x44A690/0x44A430` are siege-crew and gate handlers, so the layer is order cursor, drag rectangle, selection marks and a count readout [H]. **Still missing:** title screen, game-over screen, intro/ending/credits and Mode 14 movies, upgrade, kill, help box, military balance, strategic command (Q4.13 raw rows), tooltips beyond the F1 card, popup fonts, the level-up banner timing, the SMS ticker visuals, the real cursor (Q4.25/Q4.26). The menu and options fonts are `[H]` picks from the font registry.

- **Depends on:** M2 (2D batcher), M8b, M10.
- **Inputs:** S11, `INTERFAC.SET`, fonts.
- **Deliverables:** screen FSM and popups (deferred), every interface in S11 §1, sprite tables, grid and `.fin` fonts (space advance from `m3` to confirm), text and message log, minimap (`MINIINFO`), HUD, armory/workshop/barracks/shop, options (graphics options mapped to `0xA58054–56` semantics), save/load menu with previews. **Mode 14 presentation** (fullscreen movie quad, skip handling, sequencing logo movies → main menu) and **Mode 15 credits** (credits interface and scroll, `CREDITS` sprite table, ending music types 9/10).
- **Codecs & spikes retired:** `format/font` (`.fin`; grid fonts are code tables) (retires spike `font`; landed in the first slice).
- **Acceptance:** per-screen screenshot comparison on the 1024×768 canvas; full navigation of menus by an automated UI script. **Today:** golden draw lists and flow tests only (doc 09); screenshots of the original and the navigation bot are still manual.
- **Closes:** Q4.9 (coordinates, per screen), Q1.5 (options widgets).
- **Ghidra update (g8):** Q4.8 (modal rules) and Q2.7 are resolved; the spec is S11 §2.1 (speed-0 pause with one saved speed, hotkey dispatcher pages 1–7, action id = DEFAULTK row + 1), §7.1 (draw order and extracted coordinates for HUD, F1 panel, ingame menu and main menu; ~25 interfaces remain) and §9 (`.map` records). `sys+0x151` must not be used as a pause.
- **Risks:** the UI is ≈20% of the original code; the largest effort after the renderer. Mitigation: per-screen capture-driven work.

### M12 — Save compatibility (S12) · ~7 weeks → **VS4**
- **Status (parts 1-2, 2026-12-10, commits b562670 and 39db2c1; findings i11 and i12):** `internal/savecompat/synth.go` and `views.go` synthesize **all 20 sections** of a fresh `.SAV` from typed views (calendar, sys, world, battle B and stage records, flag banks, units, items, facilities, nations, places, news, throws, profile, territories, triggers, message log, modify-item index); `worldsynth.go` builds **section 3 from the `.wor` and node `.stg` files, byte-exact against the three retail saves** (`WorldSource`/`WorldTemplate` for retail loads, `ErrWorldSynthUnavailable` when files are missing); `lightstage.go` builds the section-16 stage record from the `.day/.lgt/.sca`. `internal/engine/savegame.go` binds a running mission to the views (`saveSession`: save, load with `0x41EA60` semantics, mission check, shadow of what the engine cannot model), and `engine/screens.go` serves the save/load pages (`saveDirBackend`: `SAVE\joanNNNN.SAV`, `Mission<N>-AutoSave.SAV`, delete). Recipes applied from i11/i12: stage value (`+0x19A`) non-zero after the first tick so `init{}` does not re-create Joan, `B+5` (heroes available) 0 for mission 1, section 20 header `+0x36` = current mission, section 11 = item recnos with `item rec[+2]` = slot, territory records sorted by name, initial gold 100 from the profile, ambient (0x800/0x1000) triggers from the node `.stg`, load re-parses the scripts without running the main VM and re-runs `_des`. **Still differs from retail (documented in `missingSaveState()`):** section 16 (the 16 dwords and the weather records are carried or defaulted), section 17 (written as zeros), section 19 (0x100 animation triggers and script-posted ones, consumption), section 15 beyond mode/main character/command points/camera, B bribed counters, calendar roll-over, and the entity sections (4/7-13) are exact only where the engine models items and facilities; recno-keyed script side state is lost. **Nothing written by Go has been loaded in the original yet**, so acceptance stays manual (doc 09, Q3.27).
- **Depends on:** M1 (codecs can start early), M6, M8b, M9, M11 (all mapped state).
- **Deliverables:** `savecompat` snapshot DTOs for all 20 sections. **Fresh-save synthesis is mandatory, not a cleanup:** shadows exist only for saves first loaded from the original, so for saves of games started in Go, `savecompat` must **write all seven remaining sections (3, 4, 11, 14, 18, 19, 20) from typed state**. At minimum that needs their record-mode framing and every field the original's loader checks or uses. **Section 4** (battle/scenario state, which holds the scenario stage and the bit flags, S08 Q2.18) has full field semantics. Unknown bytes in fresh sections use documented deterministic fillers verified to load in the original. Also: `Player.dat` (dense hero arrays), `CONFIG.DAT` (exact 2,821 bytes); `engine` mappers live state ↔ snapshots; exact class → writer tables from constructors (no peeking); preview BMP; retail-save import and Go-save export.
- **Codecs & spikes retired:** the remaining `savecompat` sections plus `Player.dat`/`CONFIG.DAT` (retires spike `sav`).
- **Acceptance (still manual, not yet run):** byte-exact round-trip on every available sample (done for the retail trio); **a save of a game started fresh in Go loads and plays in the original** (each mission at least once); load → play 10 s → save → load in the original (manual compatibility runs, doc 09).
- **Closes:** Q2.8, Q3.8, Q3.9, Q3.11, Q1.4 (with RT3.4), the remaining 7 opaque sections.
- **Ghidra update (g6):** Q2.8, Q3.8, Q3.9, Q3.11 and most of Q1.4 are resolved by decompilation (all 7 section writers/readers, auto-save naming, header checks, `CONFIG.DAT` field map in `docs/ghidra/g6-saves-config.md`); the input-side physics constants (m/s speeds, ×46.1 metres-to-units, real-ms velocity servo; `g3-movement.md`) change the M7 numbers.
- **Ghidra update (wave 2, h6/h5):** sections 6/8/12 grammars and writers (`0x483130/0x47FE80/0x482EA0`) are exact; territory residue words are uninitialised stack residue (write 0 in unused slots); trigger `+0x14/+0x18` are f32 coordinates; names are raw ANSI; the `CONFIG.DAT` option map covers every options-menu widget (S12 §4a). **Go status:** `savecompat/sections_h6.go` (news/place/throw-item, territory, trigger) and `config.go` (`ConfigOptions`, defaults, slider math) with `sections_h6_test.go`. **Left for M12 (updated):** a Go-written fresh save loading in the original (manual), news record body, preview BMP writer, and the differences listed in the status above (Q3.26).
- **Risks:** opaque sections (3, 4, 11, 14, 18, 19, 20). Mitigation: shadows keep them exact until each is decoded (all 20 grammars are now known).

### M13 — Compatibility and parity campaign (S13) · ~4 weeks + continuous
- **Depends on:** all.
- **Deliverables:** full-campaign automated playthroughs, parity dashboards (screens, traces, saves), fan-patch differences documented, performance and resolution matrix, release packaging (no assets; `joa-import`; install detection).
- **Acceptance:** doc 09 release gates.

## 4. Totals and staffing
| Block | Milestones | Ideal weeks |
|-------|------------|-------------|
| Foundation | M1, M4, M6 | ~10 |
| Presentation core | M2, M5 | ~11 |
| World and control | M7, M3 | ~7 |
| Gameplay | M8a, M9, M8b | ~13 |
| Audio and UI | M10, M11 | ~11 |
| Saves and release | M12, M13 | ~11 |
| **Total** | | **~63 ideal weeks** (one developer); about 12–15 calendar months with testing, captures and review overhead. With 2–3 developers the critical path (M1 → M4 → M6 → M2 → M5 → M7 → M8a → M9 → M8b → M11 → M12) shortens to roughly 7–9 months |

## 5. Cross-cutting tracks (run through all milestones)
- **CI:** Windows + Linux runners; unit tests without CGO; GL/audio smoke tests on Windows; import-rule check; a data-dependent test stage that runs only where `JOA_DATA_DIR` points to a licensed install (never in public CI).
- **Tools (`cmd/joa-tools`):** format dumps, save diff (section-aware), trace recorder/comparer, screenshot comparer. Spikes retire into these as their formats land.
- **Captures from the original:** the RT checks in `00-plan.md` §3.2 are scheduled at the start of the milestone that needs them, always on a **scratch copy** of the install.
- **Documentation:** each milestone updates its deep dive (decisions, resolved questions) and doc 10.

## 6. Definition of done (every milestone)
1. Packages respect doc 07's import rules; no decompiled code; no assets in the repo.
2. Format codecs carry their spike invariants as tests; parity tests for the milestone are green with all rules off.
3. The milestone's open questions are closed or explicitly carried forward with a reason.
4. Deep dive and doc 10 updated; demo build of the current slice runs from a clean checkout plus a user install.

## 7. Top risks
| Risk | Impact | Mitigation |
|------|--------|------------|
| Undecoded integrators (movement) and UI widget model | behaviour drift | early RT captures; code reading scheduled at milestone start |
| Byte-exact saves for still-opaque sections | M12 slip; fresh Go saves rejected by the original | decode all seven remaining sections' framing and loader-checked fields early in M12 (section 4 fully); shadows only cover round-trips; manual compatibility runs per mission |
| Renderer look parity (scattering, EMBM, shadows) | visual differences | capture-based comparison, tolerances per pass, rules fallbacks |
| FFmpeg dependency for media | missing music/movies | game runs without media; clear importer UX |
| CGO/GL driver variance | crashes, look differences | GL 3.3 core only, Windows-first CI, conservative extensions (S3TC only) |
| Scope of 407 built-ins | long tail | implement by content usage; unused built-ins are stubs that log |
