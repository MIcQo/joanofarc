# 07 — Go Architecture (Phase 6)

> Status: **Phase 6 done** (review fixes applied). This is the design for the Go reimplementation, derived from docs 01–06 and deep dives S01–S13. No production code exists yet (`00-plan.md` §3 rule 1); the spikes in `src/tools/spikes` are the only Go code and are throw-away validators.
> Settles **ADR-001** (platform stack) and **ADR-002** (WMA/WMV). ADR-003 (byte-exact saves) was accepted earlier.

## 1. Principles
1. **Parity first.** Default behaviour reproduces the original, including its quirks (`DEF_RAT` truncation, the unread `*_B` difficulty keys, hard light-stage switches, z-pass shadows). Every deviation is an **opt-in rule** in `internal/rules` (§9). Parity tests run with all rules off.
2. **Clean room.** Go code is written from the behavioural documents, never translated from decompiled code. Addresses in the docs are evidence pointers, not specifications of code structure.
3. **User-supplied data.** The game reads the user's own install directory **read-only**. Nothing proprietary is shipped or copied into the repository. Converted media (ADR-002) go to a per-user cache outside the install.
4. **Data formats, not engines.** The port depends on file formats (doc 04), never on D3D8, D3DX, NVLink, DirectSound or WMF.
5. **Idiomatic inside, exact at the edges.** Internal state uses Go types. Exactness is enforced at the boundaries: file codecs (`internal/format/...`), save compatibility (`internal/savecompat`) and the RNG.

## 2. Settled decisions
### ADR-001 — Platform stack — **Accepted**
| Concern | Choice | Why |
|---------|--------|-----|
| Window, context, input devices | **GLFW 3.3** via `github.com/go-gl/glfw/v3.3/glfw` (CGO) | Mature; keyboard, mouse (raw motion for mouse-look), gamepad mappings; Windows/Linux/macOS |
| 3D API | **OpenGL 3.3 core** via `github.com/go-gl/gl/v3.3-core/gl` | Covers every feature in doc 06: depth-stencil (z-pass shadow volumes), render-to-texture (water reflection, save preview), GLSL ports of the NVLink fragments, S3TC/DXT textures (`EXT_texture_compression_s3tc`), instancing for batched actors |
| Math | `github.com/go-gl/mathgl/mgl32` | Standard vector/matrix types; the D3D row-vector convention is converted once at the data boundary (doc 06 §2a) |
| Audio | **OpenAL Soft** through a small **in-repo CGO binding** (`internal/platform/al`, ~25 functions) | Same model as the original (sources, buffers, listener, min/max distance, roll-off, streaming queues). Stereo assets play as 2D sources and mono as 3D, matching the data rule in S10 §3.1. A tiny own binding avoids unmaintained third-party wrappers. **Go status (M10):** the device sits behind `platform.Device` with a recording fake for tests; the shipped backend is `internal/platform/openal_device_darwin.go` (system OpenAL framework via CGO, macOS only); the Windows and Linux OpenAL Soft backends are pending |
| Rejected | Ebitengine (no depth buffer or general 3D pipeline); WebGPU (immature in Go today) | Both stay possible later behind `render.Device` (§5) |

**CGO is accepted.** Windows (MSVC-free: MinGW-w64) is the first target; Linux and macOS (OpenGL 4.1 core profile covers 3.3) follow. The renderer and audio device sit behind interfaces, so a no-CGO backend (SDL3 via `purego`) can be added without touching game code.

### ADR-002 — WMA music and WMV video — **Accepted: option (a)**
- **Import step**, run once by the user: `joa-import` (§3) calls the **user's own FFmpeg** to convert the user's own files into a per-user cache (`%LOCALAPPDATA%\joa\media` / `$XDG_CACHE_HOME/joa/media`):
  - music and ambience `.wma` → **Ogg Vorbis** (`.ogg`), decoded in pure Go (`github.com/jfreymuth/oggvorbis`);
  - movies `.wmv` → **MPEG-1 program stream** (`.mpg`), decoded in pure Go (`github.com/gen2brain/mpeg`, a port of `pl_mpeg`). The decoder accepts only MPEG-1 video + MP2 audio in an MPEG-PS container, so `joa-import` uses exactly:
    `ffmpeg -i in.wmv -f mpeg -c:v mpeg1video -pix_fmt yuv420p -bf 0 -q:v 3 -c:a mp2 -b:a 192k -ar 44100 out.mpg`
    (no MPEG-2 headers, no B-frames). Music: `ffmpeg -i in.wma -c:a libvorbis -q:a 6 out.ogg`. The importer verifies each output by opening it with the same Go decoders before marking it valid.
- The cache is never redistributed and is keyed by the source file's size and hash, so stale conversions are detected.
- **Without converted media the game still runs**: no music, ambience falls back to silence, movies are skipped (mode 14 ends at once). A one-line notice points to `joa-import`.
- Option (b), linking FFmpeg libraries at run time, is **not** pursued (licensing and build weight). Option (c), Windows Media Foundation, is unnecessary given (a).

### ADR-003 — Byte-exact saves — **Accepted (c)** (unchanged; implemented by `internal/savecompat`, §8)

## 3. Repository layout (Go module `joanofarc`, `src/go.mod`, Go 1.25)
```
src/
  cmd/
    game/            the game executable (replaces the placeholder main.go at M1)
    joa-import/      media importer (ADR-002), validates the install, writes the media cache
    joa-tools/       inspectors and validators (format dumps, save diff, parity capture helpers); grows out of tools/spikes
  internal/
    engine/          S01: main loop, optional fixed tick, game modes (deferred switch), clock, rng, devflags, config, logging
    platform/        window+GL context (glfw), input devices, audio device (al); the only CGO packages
    format/          byte-exact codecs, one package per format family (S04 and doc 04):
      res/ dbf/ text/ (Key:value, Create{}) mesh/ (smo, am1, am2, am3) level/ (gri, pln, pfd, por, stg)
      light/ (day, lgt, sca) font/ (fin: `.fin` bitmap fonts, landed with M11 slice) image/ (dds, tga, bmp) wave/ (PCM WAV clips from `WAVE.RES` and voice RES entries) script/ (sce lexer/parser/AST + the 407-entry built-in table: `internal/format/script`) mapmarker/ (`.MAP` minimap markers)
    resources/       S04: VFS over the install dir (case-insensitive, Windows-1252 names) + media cache; typed
                     catalogues (STD.SET, INTERFAC.SET, GAMEPLAY.RES, item.res, unit.res) and asset loading/caching;
                     UI assets (`ui_assets.go`: INTERFAC.SET sprite tables, fonts, minimap tiles, quality-selected variants; `banks.go` wiring); M10 banks: `SoundBank` (`WAVE.RES`), `VoiceBank` (per-scenario voice RES, ids 0x4001+), `.stg` stage sound triggers, music decode from the media cache
    rendering/       S02: device abstraction, scene/sectors/anti-portals, pass order, materials, GLSL permutations,
                     lighting stages, shadows, water, particles, render-to-texture, 2D batcher (`batch2d.go`) and `atlas2d.go` (atlas textures for UI sprites and fonts)
    animation/       S05: skeletons, clip sampling, blend, skinning palettes, attachments, hit scripts
    entities/        S06: SlotArray (recno, LIFO free list), unit/item/facility/nation/place/projectile state
    world/           S07: stage loading, terrain from .gri, navigation (.pfd, A*), collision, weather, day cycle
    physics/         S07: movement integration, projectiles (ballistic solver), knock-back
    gameplay/        S08/S09: scenario steps and objectives, triggers, economy/progression, combat formulas
      script/        script VM (AST interpreter, 407 built-ins registered by name, WAIT continuations)
    ai/              S09: native AI (unit-type dispatch, task handlers, order queue); imports only rules (wired into engine play mode via `engine/ai_play.go`)
    input/           S03: bindings (DEFAULTK table + CONFIG.DAT), actions, camera control, RTS selection
    audio/           S10 (M10 done): `System` (SOUND-row play, `WF_RANDMAX` variants, 0x800 event queue, footsteps, stage triggers, voices) over `platform.Mixer` (12 SFX slots, music, 3 env sources, OpenAL device on macOS), music `Director` (8 s fades, battle hysteresis) and `EnvDirector` (5 s fades)
    ui/              S11 (M11 second slice done 2026-12-10; wired by `engine/hud.go`, `engine/screens.go`, `engine/progress_play.go`): original fonts (i9), letterbox-only dialog and SMS ticker (`sms.go`, i10), screens `brief`, `victory`, `buy`, `letter`, `menu`, `options`, `saveload`, `rtscmd` (RTS cursor layer; the original has no clickable command bar), `screens.go` shared sprite tables and fonts, `wipe` (wipe and letterbox bars), `minimap/tiles.go` (tile transform); first slice: draw-list framework (`element`, `layout`, `drawlist`, `raster`, `renderer` into the shared 2D batch), `text` (font text, `%N` formats), HUD, minimap (`ui/minimap`, `minimap_draw`), F1 card and inventory (`charcard`), message log, hotkey `Pages`, dialog captions (`dialog.go`); 1024×768 virtual canvas; golden draw lists in `testdata/`
    savecompat/      S12: .SAV / Player.dat / CONFIG.DAT schemas, byte-exact read/write, preview BMP
    rules/           parity vs enhancement switches (§9)
  pkg/               (empty at first) only game-agnostic code that proves stable may move here later
  tests/             S13: golden files, replay and parity harnesses, screenshot comparison tools
  tools/spikes/      Phase 3–5 validators; each one retires when its internal/format package lands
  docs/
```
The spec's suggested names map as: `engine` → `internal/engine`; `rendering` → `internal/rendering`; `audio`, `input`, `animation`, `entities`, `world`, `physics`, `resources` → same names; `gameplay` → `internal/gameplay` (with `script/`); the AI is its own top-level `internal/ai` package.

**Dependency rules** (enforced in CI by an import-graph check; "A → B" means A may import B; anything not listed is forbidden):

| Package | May import (internal) |
|---------|-----------------------|
| `rules`, `engine/rng` | — (leaves) |
| `format/*` | — (stdlib + `golang.org/x/text` only) |
| `resources` | `format/*` |
| `platform` | — (CGO; glfw, gl, al) |
| `entities` | `resources`, `rules` |
| `animation` | `resources`, `entities` |
| `world` | `resources`, `entities`, `rules`, `engine/rng` (weather rolls on `Sim`) |
| `physics` | `world`, `entities`, `resources`, `rules`, `engine/rng` |
| `input` | `resources` (bindings), `platform` (devices). Command points are **not** in `input`; they live in `gameplay` (doc 08 M3/M9) |
| `audio` | `resources`, `platform`, `engine/rng`. It imports no `format/*` (decoded PCM crosses as the `resources.PCM` alias) and no simulation package; the engine feeds it the listener, the situation and the posted action sounds. `gameplay` may import `audio` (edge allowed, unused so far). Track choice uses a cosmetic-stream LCG [H] so it cannot shift combat determinism |
| `rendering` | `resources`, `platform`, `rules`. It **never imports `entities`, `world`, `animation` or `gameplay`**: it consumes plain draw-data types defined in `rendering` (meshes, instances, bone palettes, lights, 2D sprites) that `engine` fills each frame |
| `ui` | `resources`, `rendering` (2D batcher types only), `rules` |
| `ai` (`internal/ai`) | `rules` only. Handlers talk to the world through a small `ai.World` interface that `engine`/`gameplay` implement; enforced by `tests/arch/import_rules_test.go` |
| `gameplay` (+ `script`) | `format` (script AST from `format/script`; **the `gameplay` -> `format` edge is allowed in the layer table**), `entities`, `world`, `physics`, `animation`, `audio`, `resources`, `rules`, `engine/rng` (and `ai`) |
| `savecompat` | `format/*` only. It reads and writes **snapshot DTOs** (plain structs mirroring each `.SAV` section and `Player.dat`/`CONFIG.DAT`) and knows nothing about live subsystems |
| `engine` | everything above (including `ai`). It owns the loop, maps live subsystem state ↔ `savecompat` snapshots (sys/calendar, battle and scenario state, controller, triggers, light stage/weather, HUD and message log), and assembles render draw data |
| `cmd/*` | `engine` (game), or `format`/`resources`/`savecompat` (tools) |

Why snapshots: `.SAV` sections 1, 2, 4, 15, 16, 17, 19 and 20 hold state owned by `engine`, `gameplay`, `world`/lighting and `ui` (S12 §3.1). Keeping `savecompat` at the bottom and putting the mapping in `engine` avoids an upward dependency and keeps the byte-exact codec testable on its own.

## 4. Runtime core (`internal/engine`, S01)
- **Default loop.** Pump events and apply deferred mode changes, then render, dispatch input, advance clocks, update and present. Each frame has one variable-length step. The limiter waits for the remainder of a 2 ms period, giving a nominal 500 fps ceiling.
- **Clocks and pause.** The default loop starts from a wall-time-derived millisecond value. It clamps real delta to 0–1,000 ms, truncates scaled delta to integer milliseconds and advances the game clock by that scaled amount. Inactive frames keep advancing the clocks. `SetPaused` sets speed to zero. World handlers need a `Paused()` check when applying gameplay updates.
- **Deterministic stepping.** `-fixed-tick 30` or `fixed_tick = true` selects the optional accumulator with at most five catch-up ticks. Fixed tick *t* advances by `floor((t+1)·1000/30) − floor(t·1000/30)` ms, giving 33/33/34 ms cadence. `-synthetic-clock` supplies virtual time to either loop. Tests must also set `SimSeed` and `CosmeticSeed` explicitly. The renderer draws the latest state. `SmoothRender` enables interpolation.
- **Game modes.** An explicit FSM with the original mode ids (3 menu, 9 mission, 12 loading, 14 movies, 15 credits, …). Switches are requested and applied at the start of the next frame (deferred, as in the original).
- **Threads.** The GL context and the window live on the main OS thread (`runtime.LockOSThread`). The simulation is single-threaded and deterministic. Asset streaming (two workers, like the original), audio streaming and media decoding run in goroutines and hand results over through channels at tick boundaries.
- **Determinism and RNG streams.** `engine/rng.LCG` reproduces the original generator bit-exactly (S01 §3). There are **two instances**, like the original (`0xA45FA8` gameplay, `0xA50490` second instance):
  - **`rng.Sim`**: every simulation roll (combat, AI, weather, drops). It is advanced only inside ticks.
  - **`rng.Cosmetic`**: everything that may run at render rate or depend on settings (particles, grass, render-side effects, audio variant choice when triggered outside the tick).

  Frame rate, `-nosound` or graphics options therefore never perturb the gameplay stream. Replays record the `Sim` seed plus per-tick input.
- **Config.** Go settings live in a TOML file in the user config directory. `CONFIG.DAT` is imported/exported byte-exactly through `savecompat` (2,821 bytes). Marker files (`*.SYS`) map to `devflags`.

## 5. Rendering (`internal/rendering`, S02/doc 06)
- `Device` interface (GL 3.3 implementation) with resources (textures, buffers, programs, framebuffers) and a state cache that mirrors the original's deferred render-state model.
- `Scene` = sectors (1024-unit squares from `.stg`) + anti-portal culling + the **original pass order** (doc 06 §3): sky → lights → opaque sectors front to back (wall, road, water, 2D, actor, billboard, particles, others) → actors (bones, skins, batched) → transparent back to front → stencil shadow volumes (z-pass) → ordered queue → UI → minimap → present.
- **Shaders**: GLSL permutations generated from the NVLink fragment vocabulary (transform, skin, lights, fog incl. height fog via texture lookup, scattering, clip plane) keyed exactly like `0x618E40` (doc 06 §4). Two pixel programs port `clip_am`/`clip_at`.
- **Lighting**: `.day` schedule → `common.lgt`/`common.sca` stages, plus `special.*` weather overrides. Stages **hard-switch** (opt-in `SmoothLightStages`).
- **Water**: the three option levels and EMBM (doc 06 §6). **Save preview**: 512×256 render-to-texture at save time.
- **Coordinates**: data stays in the original's frame (Z-up, heading 0° = +X toward +Y, 46.1 units/m). One documented conversion to GL clip space lives in `rendering/camera` (doc 06 §2a). Bone matrices are uploaded unchanged as GL `mat4` (no transpose).
- **Resolution**: 3D at native resolution; UI on a 1024×768 virtual canvas, letterboxed.

## 6. Data access (`internal/resources`, `internal/format`, S04)
- `vfs.FS` over the user's install root (flag `-data`, env `JOA_DATA_DIR`, or the config file) with **case-insensitive** lookup and Windows-1252 → UTF-8 name mapping. An overlay holds the media cache (ADR-002) and, for mods/tests, an optional override directory. The install is never written to; the game's own runtime files (saves, `CONFIG.DAT`, `.PLN` caches) go to a user directory, with an explicit option to use the original `SAVE\` for interchange.
- `format/*` packages are pure, allocation-conscious codecs with `Parse` + `Marshal` where the original writes the format. Each carries the invariant tests proven by the spikes.
- Text is decoded from Windows-1252 at load (`golang.org/x/text/encoding/charmap`); identifier columns are ASCII.
- Textures: DDS (DXT1/3/5 uploaded compressed, uncompressed formats converted), TGA (own decoder), BMP (`golang.org/x/image/bmp`), PNG/JPEG (stdlib). The texture search order follows the quality setting (doc 06 §6).

## 7. Simulation subsystems
| Package | Key types / responsibilities | Source docs |
|---------|-----------------------------|-------------|
| `entities` | `SlotArray[T]` (1-based recno, LIFO free list, `0xEEEEEEEE` filler, deleted slots zeroed); `Unit` (idiomatic fields plus a retained `raw [0x432]byte` shadow for unknown bytes), `Item` (class + extra record), `Facility`, `Nation`, `Place`, `Projectile` | S01 §2, S06, S12 §3.5 |
| `world` | stage chain (`scenario_0N.scr` → world → stage), terrain build from `.gri` (height `int16(p8:p7)`, texture layers, holes), nav mesh from `.pfd` with A* (generation stamps, sorted open list, narrow-polygon rule), weather | S07 |
| `physics` | unit movement (walk/run/shift speeds from `unit.res`), ballistic projectile solver (46.1 u/m, g·GL, 0.2 s lob retries), knock-back | S07 §4.1 |
| `gameplay` | effective `GAMEPLAY.RES` constants (atoi/atof per key), damage formulas, difficulty, XP/command points, items/enhancer combine rules, scenario timers and end conditions | S09, S06 §3.1, 05 |
| `gameplay/script` | Parser and built-in metadata in `format/script`. The VM handles persistent cursors, typed results and `WAIT` continuations. Core, unit and world registries dispatch through the engine host interfaces. The VM keeps execution state in memory. Scenario fields are available to the save mapping. | [S08 §9](subsystems/S08-scenario-scripting.md#9-go-status) |
| `gameplay/ai` | unit-type dispatch, task handlers (engage, attack routine with the 50/30/90 × `_A` chance, group/place), orders 1–22 queued with timeouts | S09 §4 |
| `animation` | clip sampling (affine keys, ms), `BLEND_TIME` cross-fades, action tables (`UPPERFILE`/`UPPERNAME`), hit scripts (`animscr.res`), bone-name attachments, GPU palettes in a uniform buffer | S05 |
| `audio` | `SOUND` table (2D for stereo data, 3D for mono, variants `unit.id % WF_RANDMAX` over `SOUND_CODE`-sorted rows), 12-slot mixer, action-row sounds, footsteps, stage sound triggers, voice RES, music director (types N/B/M/C/W/G/endings, 8 s fades, battle hysteresis), ambience by time and weather, `WAVE.RES` bank | S10 (done, M10) |
| `ui` | screen FSM, popups (deferred), sprite atlas tables, grid and `.fin` fonts, 1024×768 layouts, minimap (second slice done: draw lists, original fonts, HUD, minimap, F1 card, message log, dialog, brief, victory, buy, letter, menu, options, save/load, RTS cursor layer, wired into play; title, game over, credits/movies, popups and ~14 raw interfaces pending) | S11 |
| `input` | `DEFAULTK` bindings, mouse-look, RTS selection and command points, camera modes and `.cm` tracks | S03 |

## 8. Save compatibility (`internal/savecompat`, S12)
- Declarative schemas per section: fixed records, recno arrays (with LIFO free lists), polymorphic elements (exact class → writer tables extracted from constructors, **not** the spikes' peeking heuristics; S12 §3.5), conditional sub-records keyed on stored bytes, raw spans for still-opaque regions.
- `Load(raw) → (state, shadow)` and `Save(state, shadow) → raw`. The shadow keeps unknown and "don't care" bytes, so an unchanged load → save reproduces the input byte-for-byte; new objects use deterministic fillers (0, or `0xEEEEEEEE` where the original's poison shows).
- `Player.dat`: raw mode; the hero array is always dense (the original's reader reads exactly `count` heroes).
- `CONFIG.DAT`: exactly 2,821 bytes.
- Preview `.BMP` (512×256, 24-bit) is written beside each `.SAV`.
- **Fresh-save synthesis (M12, landed).** `synth.go` (`SynthesizeSAV` from a `SynthInput` of typed views), `views.go` (the views and `ViewFrom*`/`*FromView` mappers for calendar, sys, battle B and stage records, profile, territories, triggers, message log, controller, light and HUD), `worldsynth.go` (`SynthesizeWorldSection` from `WorldSpec`; `WorldSource` and `WorldTemplate`; `ErrWorldSynthUnavailable` means a save is never written with a guessed world) and `lightstage.go` (section 16 stage record from `.day/.lgt/.sca`). The engine supplies the `.wor`/`.stg` data and owns the mapping (`engine/savegame.go`, `saveSession`); `savecompat` still imports `format/*` only and reads no files itself.
- Golden tests: all sample saves round-trip byte-exactly, and the retail section recipes are tested byte-exact against the three retail saves (doc 09 M12). Go-written saves are loaded by the original in the Phase 8 compatibility runs (S13); none has been yet.

## 9. Rules: parity vs enhancements (`internal/rules`)
A single struct loaded from config, **all false in parity mode**:

| Rule | Effect when on |
|------|----------------|
| `FixOriginalQuirks` | `DEF_RAT` 0.3, `DEX_DAM` 1.5 (atof), `*_B` difficulty keys used, `/250` scenario-mode quirk removed (S09) |
| `SmoothLightStages` | interpolate light/scatter stages over time |
| `SmoothRender` | render-time interpolation between ticks |
| `ShadowMaps` | shadow maps instead of stencil volumes |
| `WidescreenUI` | anchor UI to screen edges instead of the 1024×768 letterbox |
| `FreeResolution` | already default for 3D; listed for completeness |

## 10. Error handling, logging, diagnostics
- `log/slog` with per-subsystem loggers. Format errors carry the file, offset and the doc section of the grammar.
- Missing optional data (media cache, `.PLN`) degrades gracefully. Missing required data (`STD.SET`, `GAMEPLAY.RES`, maps) aborts start-up with a clear message naming the expected install layout.
- A debug overlay (profiler sections named like the original's, doc 06 §3) behind a dev flag.

## 11. Build and dependencies
- Go 1.25 (`src/go.mod`). CGO for `platform` only, so all other packages build and test without CGO (`go test ./...` with `CGO_ENABLED=0` skips `platform` via build tags).
- External modules: `go-gl/glfw`, `go-gl/gl`, `go-gl/mathgl`, `golang.org/x/text`, `golang.org/x/image`, `jfreymuth/oggvorbis`, `gen2brain/mpeg`. OpenAL Soft is a runtime DLL/shared object found next to the executable or on the system.
- License hygiene: no original assets or decompiled code in the repo; test data comes from `JOA_DATA_DIR` at run time.

## 12. Milestone order (detail in doc 08)
Milestone **numbers** stay tied to the deep dives (M*n* = S*n*, `00-plan.md` §2). The **build order** respects dependencies:

1. **M1** engine core (loop, modes, clocks, RNG streams, VFS, `format/*` codecs).
2. **M4** resources and catalogues.
3. **M6** entities: `SlotArray` and core entity types. Stage population needs them, as do camera/RTS targets and AI.
4. **M2** renderer (terrain from `.gri`, static meshes, lighting stages).
5. **M5** animation and skinning.
6. **M7** world: stage loading and entity population from `.uni`/`.pla`/`.ter`, navigation and collision.
7. **M3** input and camera.
8. **M8a** script VM: lexer/AST, expression semantics, `WAIT` continuations, and the **core query/spawn/task built-ins** used by native AI and mission set-up (`search_for_unit`, `set_unit_mode`, `get_unit_range`, `give_task`, …).
9. **M9** combat and AI (**done 2026-12-09**: `internal/engine/combat_play.go` over `rules/damage.go`, AI driven from `engine/ai_play.go`; gaps in doc 10 Q4.19-Q4.23).
10. **M8b** the remaining campaign built-ins (cut scenes, dialogue, economy, UI hooks) (**done 2026-12-10 with gaps**: all 407 registered, 6 stubs, i8 population applied, playthrough harness `engine/script_playthrough.go`, end-condition driver `gameplay/script/end_conditions.go`).
11. **M10** audio (**done 2026-12-09**: `internal/audio`, `platform/mixer*.go`, resources banks; gaps Q1.18-Q1.22).
12. **M11** UI (**second slice 2026-12-10**: `internal/ui`, `format/font`, `rendering/atlas2d.go`, `resources/ui_assets.go`, `resources/sellitems.go`; i9/i10 applied; HUD, F1 card, log, dialog, wipe and the modal screens wired into windowed `-play` (`-hud` forces, `-headless`/`-capture` default off); title, game over, credits/movies pending, doc 10 Q4.25/Q4.26).
13. **M12** savecompat (**parts 1-2 2026-12-10**: `savecompat/synth.go`, `views.go`, `worldsynth.go`, `lightstage.go` synthesize all 20 sections, section 3 byte-exact from `.wor`/`.stg`; `engine/savegame.go` maps live state to the views and back; manual acceptance in the original pending, doc 10 Q3.26/Q3.27).
14. **M13** compatibility and parity campaign.

Each milestone ends with its spike retired into `internal/format` and its parity tests green.

## 13. Open items carried into implementation
Q2.11 (movement integrator; RT4.6), Q4.10 (secondary AI handlers), Q2.6 (camera tuning), Q4.8/Q4.9 (UI widget model and coordinates), Q5.4 (texture stages), Q2.13 (FOV, up-axis; RT5.4), Q3.18. Each is tied to the milestone that needs it and resolved there by code reading or the RT checks in `00-plan.md` §3.2.
