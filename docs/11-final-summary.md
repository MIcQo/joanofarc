# 11 — Final Summary of the Analysis (Phases 1–8)

> Scope: everything learned about *Wars & Warriors: Joan of Arc* (`joan.exe`) that a clean-room Go reimplementation needs, condensed. Details and evidence live in docs 01–10 and the deep dives S01–S13; this file cites them rather than repeating them.
> Confidence tags: **[C]** confirmed from code or data, **[S]** strong inference, **[H]** hypothesis.
> Method: static analysis (Ghidra exports of `joan.exe`), data analysis of the user's install, and Go validation spikes (`src/tools/spikes`, 8 packages, all passing against the install). No original file was modified, no decompiled code was copied into the documents, and no game data was added to the repository.

## 1. Architecture summary
- **Binary** [C]: 32-bit Windows PE built with Visual C++ 6 (build 8168), incremental linking, no RTTI. Source tree `D:\ww\{ilib, elib, en2d, en3d, uti3d, interfac}` plus game modules. The engine lineage is Enlight's Seven Kingdoms library (recno arrays, `DynArrayB`, RES containers, dBase tables, and even leftover diplomacy strings) (doc 01).
- **Platform** [C]: Direct3D 8 fullscreen at **exactly 1024×768**, no vsync; DirectInput 8; OpenAL (+ legacy DirectSound/MCI paths); Windows Media Format for `.wma`/`.wmv`; statically linked D3DX8, zlib 1.1.3, libpng 1.0.5, libjpeg; a swappable V3D math DLL; NVIDIA NVLink for vertex-shader assembly (doc 01, doc 06, S10).
- **Runtime** [C]: one main thread plus two asset-streaming workers. Each frame runs Render → Input → Update → Present; the **shipped game always uses the 500 fps limiter (variable timestep, ~2 ms), the 30 fps branch is dead code** (Ghidra g2; the earlier "30 fps limiter, k = dt·30/1000" description is superseded). A deferred game-mode state machine drives logo movies (14), menu (3), loading (12), mission (9) and credits (15) (doc 01 §6–8, doc 02 §3).
- **Data-driven** [C]: 221 dBase tables in two RES containers drive units, actions, sounds, music, UI sprites and fonts. `GAMEPLAY.RES` holds the balance constants, text `Key : value` and `Create{}` files describe maps and items, and 35 mission scripts (`.sce`) are run by a 407-built-in script VM (doc 04, S04, S08).
- **World** [C]: maps are 1024-unit scene sectors on 64-unit grids. Terrain comes from `.gri` (16 per-vertex planes; height `int16(p8:p7)`), navigation from `.pfd` polygons with A*, and occlusion from `.por` anti-portals. Lighting uses named day stages (snap at mission load, linear `Duration` blend at runtime), with Rayleigh/Mie atmospheric scattering. Stencil shadow volumes use the z-pass method (S07, doc 06).
- **Persistence** [C]: `.SAV` = 189-byte header + 20 marker-separated sections of record-mode data. `Player.dat` is raw-mode, and `CONFIG.DAT` must be exactly 2,821 bytes. all 20 section grammars (13 validated by full parsers at the time of the spike, the rest by exact consumption of the samples) and 100% of `Player.dat` are schema-known, and all samples round-trip byte-for-byte (S12).

## 2. Confirmed systems (what is known well enough to implement)
| System | Key confirmed facts | Where |
|--------|--------------------|-------|
| Containers and tables | RES13/RES38, dBase III, Windows-1252, case-insensitive names | doc 04 §1–4, S04 |
| Meshes and animation | `.SMO` v500, skinned `.AM1`, skeleton `.AM3`, `.AM2` 3×4 affine keys in ms; GPU palette c(17+3b); `BLEND_TIME` cross-fades; `UPPERFILE`/`UPPERNAME` = clip references; hit scripts (`animscr.res`) | doc 04 §6, S05 |
| Terrain, navigation, occlusion | `.gri` plane semantics (height exact vs `.PLN`), `.pfd` polygons/portals, A* with narrow-polygon rule, `.por` anti-portals; 46.1 units = 1 m; heading 0° = +X toward +Y | S07, doc 06 §2a |
| Rendering | device and present model, pass order, NVLink fragment vocabulary and link lists, `ps.1.0` clip shaders, light/scatter stages (load-time snap, runtime linear blend) incl. weather overrides, z-pass stencil shadows, water levels 0/1/2 + EMBM, 512×256 save preview, texture quality search order, LH projection with row vectors | doc 06, S02 |
| Combat | effective constants (atoi truncation: `DEF_RAT` 0, `DEX_DAM` 1; `*_B` keys never read), melee and ranged formulas with exact term order, combo level, block ±70°, energy cost, difficulty factors, enhancer effect table and combine rules | S09, S06 §3.1, 05 |
| AI | 18 unit-type dispatch, task table, orders 1–22, engage/attack/group handlers (attack chance 50/30/90 × `_A`, combo `A`/`AA`, strafing) | S09 §4 |
| Scripting | grammar, C-like precedence, `&&` short-circuit only inside expressions, condition-level split, `int/int → float`, per-tick driver, built-ins by name; VM state **not** saved (stage and flags live in section 4) | S08 |
| Entities | recno slot arrays with a **LIFO** free list and `0xEEEEEEEE` filler; unit record field map (position, heading, HP/EP, XP, defense, action, …); items/facilities polymorphic writers | S01 §2, S06, S12 §3.5 |
| Audio | OpenAL (device `DirectSound3D`, linear-clamped distance model, doppler off, 12 SFX slots, steal-farthest); stereo = 2D, mono = 3D; variants `unit.id % WF_RANDMAX` over sorted rows; combat sound = action-row `SOUND`/`SOUND2` posted at action start (`0x41B640` is a particle spawner); footsteps by terrain suffix; stage `.stg` sound triggers; voice RES ids `0x4001+`; `MUSIC` director (8 s fades, battle hysteresis, ambience). **Implemented in Go (M10)** | S10, i7 |
| UI data | screen inventory and flow, `INTERFAC.SET` sprite atlases, grid fonts vs `.fin` fonts (glyph record decoded), 800×600 tables dead | S11 |
| Foundation | RNG (`seed·0x15A4E35 + 1`, 32-bit semantics, two instances), marker-file switches, integer-ms clocks | S01 |
| Saves | header, 20 section owners, all 20 schemas, `Player.dat` grammar (dense heroes), container dimensions, `CONFIG.DAT` option map, preview writer | S12 |

Question register (doc 10): of 116 tracked questions (recounted by script after i12), **75 resolved, 16 mostly resolved, 2 in progress, 23 open**, plus 26 resolved review entries (the 68-question figures 21 / 9 / 11 / 27 were the pre-Ghidra state). **No open question blocks implementation**; the decisive open item is the manual proof that a Go-written save loads in the original (Q3.27). Each is triaged in doc 10 (*Triage at the end of analysis*): **A** needs a user runtime check (8 groups), **B** is closed by code reading at its milestone, **C** is low priority (8 questions, likely irrelevant).

## 3. Unknown or partially known systems
| Area | What is missing | Plan to close |
|------|-----------------|---------------|
| Character movement integration | acceleration, turning, slope handling (Q2.11) | RT4.6 capture + code reading at the start of M7 |
| UI widget model and layout | anchor/origin, blending, `#M` overlays; per-screen coordinates for ~25 interfaces (Q4.9; modal rules Q4.8 resolved by Ghidra); first and second slices built (HUD, F1, log, dialog, brief, victory, buy, letter, menu, options, save/load, RTS cursor layer; i9/i10 fonts and geometry applied); menu/option fonts and the raw interfaces remain (Q4.25, Q4.13) | capture-driven work per screen in M11; the fan-patch log names the interface classes |
| Fresh-save acceptance | all 20 grammars are known and a fresh save is synthesized for every section (M12 parts 1-2); section 3 is byte-exact from `.wor`/`.stg`; remaining: sections 16/17/19 and entity details (Q3.26) and, decisively, a Go-written fresh save loading in the original (T4, Q3.27), news record body | M12 manual compatibility runs |
| Secondary AI handlers | `RETREAT`, `FLEE`, RTS and type-specific handlers, `SHIFT` codes, range kinds (Q4.10); citizen flee direction, relation integration and knock direction (Q4.15–Q4.17) | M9 follow-up (M9 itself built 2026-12-09) |
| Fixed-function texture stages | per-pass states are resolved (Q5.4, Q5.7 via h7); remaining: wiring combine tables to shaders, fog colour constants, particle quad orientation | L3 captures in M2 |
| Camera details | default FOV, up-axis sign, follow tuning (Q2.13 remainder, Q2.6), mouse-look rounding (Q2.15) | RT5.4, captures with the fan patch disabled |
| Script runtime | The VM, all 407 handlers (6 stubs) and engine hosts are available; i8 settled population order, cut-scene wipe and modal rules. Remaining: [H] timings, live consumers, an unaided playthrough (13 of 35 scripts win only with forced goals). See [S08 §9](subsystems/S08-scenario-scripting.md#9-go-status). | M8b follow-up and M12 |
| `CONFIG.DAT` field map | resolved for all widget-backed options (h5); only unwidgeted aux bytes remain (keep defaults) | none needed |
| Minor/legacy | modes 1/2/11/13, 500 fps mode, TFAnimation, `.MDA/.MA/.AMT/.NOD`, `S3L1_2.PLN` stale cache, space-glyph advance [H] | at the milestones that touch them; several may prove unused |

## 3b. Ghidra pass results (`docs/ghidra/g1`–`g9`, wave 2 `h5`–`h7`)
A headless decompilation pass of `joan.exe` resolved most of §3 and corrected earlier inferences. Main corrections [C] unless noted:
- **Loop:** variable-timestep ~500 Hz always; the 30 fps limiter and catch-up are dead (g2). Go defaults to variable steps (audited in i5: wall-time clock seeding, 2 ms limiter remainder, speed-0 pause, real and scaled dt) and offers fixed 30 Hz for deterministic tests.
- **Script audit (i6) and audio (i7):** `is_died`, `get_distance`, `get_rotation`, count timers, inventory removal and the hostility byte (Q4.15) are decoded; the original sound system is specified (S10 §3.3) and implemented in Go as M10. Corrections: `0x41B640` spawns particle emitters (not sounds), sound triggers live in stage `.stg` files, `set_dialog_voice` is built-in 322. Five [H] audio items stay open (Q1.18-Q1.22).
- **Population, cut scenes and modals (i8):** the loader runs each node's `.UNI` before the script's first pass (S1L1: 71 map units, Joan 72, Jean 73); cut-scene states 6/7/8 (wipe 1.5 s, black hold >= 750 ms, wipe 1.5 s), dialogs as a typewriter, brief/buy/letter closed by the player; name lookups are case-insensitive. Applied in Go (doc 10 Q4.24).
- **Movement and physics:** a rigid-body-style integrator exists (`0x6AD660`); speeds are m/s, positions in metres ×46.1, time is real ms, velocity-servo with no acceleration phase (g3). Camera zoom clamp is 80..350 (g4).
- **Script VM (S08):** persistent per-block cursors (not re-run from the top), `WAIT` runs its body once then polls predicates, run codes 1/0/2/-1, global `pause_script` deadline `0xA6A254`, `init{}` re-runs after load, `argClass` is the result type (1 int / 2 float / 3 string, 12 non-int entries), ACTION verbs share the built-in table with parse-time name resolution (`SPECIALn` = 100+n), operator −0x2E is pow and there is no `%`, training mode is unreachable.
- **UI (S11):** `sys+0x151` is a dead flag; the real pause is game speed 0 with one saved speed; hotkey dispatcher `0x6F5A70` pages 1–7 with toggle and direct switch; action ids are DEFAULTK row + 1 (controller `0x430480` reads actions 4–7 = forward/back/left/right); mission draw order and the HUD, F1, ingame-menu and main-menu coordinates are extracted; `.map` records are 164 bytes (world maps 162).
- **Saves and config (g6):** the 7 opaque `.SAV` sections, auto-save naming, header checks and the `CONFIG.DAT` field map are decoded; options and graphics defaults in g2.
- **Wave 2 (h5/h6/h7) [C unless tagged]:** sections 6/8/12 have exact grammars (writers `0x483130/0x47FE80/0x482EA0`; the g6 addresses were the readers); territory `0x77xxxxxx` words are uninitialised stack residue and trigger `+0x14/+0x18` are f32 coordinates; names are raw ANSI; **every options-menu widget maps to a `CONFIG.DAT` byte** (`+0x76` is the riding camera angle, not FOV; `+0x3A/+0x3C/+0x41` music/environment/sound volume). AM2 effects fire once at clip start (5 s expiry), alpha/colour bytes are `(int)(v*255)`, there is no mount socket (rider and horse share one `.AM3` skeleton), MDA's 3rd/4th vec3 are unused, and `0x5C8360` has a normal-blend bug. Rendering: no separate particle/UI pipeline, pass key `material+0x40` (1 opaque, 2 transparent), particle blends 5/2 5/6 5/7, clear colour = fog colour, vertex linear fog formulas, ZBIAS 1 -> `glPolygonOffset(-1,-1)` [scale H], RS `0xF` unused, light stages snap at load and **blend linearly over `Duration` at runtime** (this corrects the earlier "hard switch" claim). Go: `savecompat`, `rendering/passes.go`, `animation/effects.go` implement these.
- **Still open:** coordinates of ~25 interfaces, AI secondary handlers, `DAT_00a500c2` meaning.

## 4. Recommended Go architecture (doc 07)
- **Stack (ADR-001, accepted):** GLFW 3.3 + OpenGL 3.3 core (`go-gl`), `mathgl`, and a small in-repo CGO binding to OpenAL Soft. CGO is confined to `internal/platform`.
- **Media (ADR-002, accepted):** the user runs `joa-import`, which uses their own FFmpeg to convert their own `.wma` → Ogg Vorbis and `.wmv` → MPEG-1 program streams into a per-user cache, decoded in pure Go. The game runs without them.
- **Saves (ADR-003, accepted):** byte-exact `.SAV`, `Player.dat` and `CONFIG.DAT`, read and write. `internal/savecompat` reads and writes snapshot DTOs, and `engine` maps live state to and from them.
- **Packages:** `engine`, `platform`, `format/*` (10 codec families), `resources`, `rendering`, `animation`, `entities`, `world`, `physics`, `gameplay` (+ `script`, `ai`), `input`, `audio`, `ui`, `savecompat`, `rules`, with an explicit import-rule table checked in CI. `rendering` never imports simulation packages.
- **Core rules:**
  - the original variable-timestep loop is the default; a fixed 30 Hz tick with k = 1 and ≤ 5 catch-up ticks is the opt-in deterministic mode (`-fixed-tick 30`);
  - integer-ms clocks (stepped 33/33/34 in the fixed mode);
  - bit-exact RNG in two streams (`Sim`, `Cosmetic`);
  - FMA-fenced float math;
  - parity by default, with every deviation an opt-in rule (`FixOriginalQuirks`, `SmoothLightStages`, `SmoothRender`, `ShadowMaps`, `WidescreenUI`).
- **Data access:** read-only VFS over the user's install (`JOA_DATA_DIR`), case-insensitive, Windows-1252 aware. Nothing is copied into the repository.

## 5. Implementation order (doc 08)
1. **M1** engine core and VFS
2. **M4** resources and catalogues
3. **M6** entities and the save bootstrap
4. **M2** renderer
5. **M5** animation
6. **M7** world, navigation, physics and particles
7. **M3** input and camera → **VS1 "walk the stage"**
8. **M8a** script VM and core built-ins (**done 2026-12-09**: `format/script`, `gameplay/script`, 34 core built-ins at M8a)
9. **M9** combat and AI → **VS2 "a fight"** (**done 2026-12-09**, play mode; gaps Q4.19-Q4.23)
10. **M8b** mission built-ins and script-driven population (**done 2026-12-10 with gaps**: all 407 registered, 109 implemented in the last batch and 6 stubs, `.UNI` population before the script, script-driven `-play` by default, playthrough harness: forced win 13 of 35, plain and oracle 0 of 35; guesses [H])
11. **M10** audio and movies (**audio done 2026-12-09**; the movie player is pending)
12. **M11** UI and credits → **VS3 "Mission 1 playable"** (**second slice 2026-12-10**: `internal/ui` with original fonts, HUD, minimap, F1 card, message log, letterbox dialog, brief, victory, buy, letter, menu, options, save/load pages and the RTS cursor layer, wired into windowed `-play`; title, game over, credits/movies and ~14 raw interfaces pending, doc 10 Q4.25/Q4.26)
13. **M12** save compatibility → **VS4 "campaign + saves"** (**parts 1-2 2026-12-10**: fresh-save synthesis of all 20 sections, section 3 byte-exact from `.wor`/`.stg`, save/load backend and pages; a Go-written save has not yet been loaded in the original, doc 10 Q3.26/Q3.27)
14. **M13** compatibility and parity campaign → 1.0

Each milestone has deliverables, acceptance tests, the questions it must close, the spikes it retires, and a definition of done (doc 08 §3, §6). Testing follows five parity levels (L0 formats … L4 exchange with the original), five tiers (T0 public CI … T4 manual runs in the original), replays with state hashes, a save → load → continue split replay, screenshot parity, and release gates (doc 09).

## 6. Major risks
| Risk | Why it matters | Mitigation |
|------|----------------|------------|
| Byte-exact saves (ADR-003 c) | all grammars are known and fresh saves are synthesized for every section (section 3 byte-exact), but no Go-written save has been loaded in the original yet (not proven; manual run needed) | write deterministic fillers (S12 §3.5a), manual exchange runs per mission |
| UI scale (≈20% of the original code) | many screens with hard-coded 1024×768 layouts, unknown widget model | capture-driven per-screen work, a 1024×768 virtual canvas, interface class names from the fan-patch log |
| Undecoded behaviour (movement, secondary AI, `WAIT` resume) | gameplay feel and mission flow | RT captures scheduled at milestone start; replay and trace tests |
| Visual parity of the renderer | scattering, EMBM water, stencil shadows, texture-stage combines | headless captures vs reference screenshots per light stage and option level; rules fallbacks |
| Float determinism | x87 extended precision in the original; FMA in Go | round to `float32` at documented store points; fence FMA; pinned `GOAMD64=v1` hash gates |
| Media pipeline | no pure-Go WMA/WMV decoder | user-side FFmpeg import with a fixed profile; game runs without media |
| CGO / GL drivers | Windows toolchain, vendor differences | MinGW-w64 setup, GL 3.3 core only, Windows-first CI |
| Legal hygiene | proprietary assets and code | clean-room documents, user-supplied data only, `src/.gitignore`, captures outside the repo |

## 7. Complexity estimate
- **Overall: high.** A complete 3D action/RTS hybrid with a scripting VM, native AI, a large UI layer and byte-exact persistence.
- **Effort:** about **63 ideal engineer-weeks** for one experienced Go developer, roughly **12–15 calendar months** with testing, captures and reviews. With 2–3 developers the critical path is about **7–9 months** (doc 08 §4).
- **Hardest parts, in order:** UI (M11, ~8 weeks), renderer (M2, ~7 weeks), save compatibility (M12, ~7 weeks), combat/AI and scripting together (M8a/M9/M8b, ~13 weeks).
- **Lowest risk:** file formats (all major grammars validated over every shipped file), combat formulas and the RNG (exact), and data access.

## 8. Readiness
The analysis documentation is complete (docs 00–11, S01–S13). ADRs 001–003 are accepted. Every format the port reads has a validated grammar, and the roadmap and test strategy are defined. **Implementation can begin with M1 once you have reviewed the final documents** (`00-plan.md` §3 rule 1). Before any production code, the remaining user-side runtime checks (RT3.3, RT3.4, RT4.1–RT4.6, RT5.1–RT5.4) can be scheduled at the start of the milestones that need them. None is required to begin M1.
