# 02 — Engine and Game Architecture (Phase 2, part 1)

> Status: **Phase 2, revised after reviews 1–2** (threading, Present/latency, render feature list, tick boundary, cross-cutting rules). Confidence tags as in doc 01: **[C]** confirmed, **[S]** strong inference, **[H]** hypothesis, **[?]** unknown. Phase/doc mapping and deep dives: `00-plan.md`.
> Per-subsystem details are in `03-game-systems.md`. Addresses are for re-verification only. No decompiled code is reproduced.

## 1. One-paragraph summary

*Joan of Arc* is a **data-driven 3D action game with a real-time-tactics (RTS) layer**, built on Enlight Software's in-house C++ engine. **Threading [C]:** simulation, scripts, AI, UI and rendering all run on the main thread. The game creates exactly two extra threads, the overlapped-I/O workers of the async file-streaming system (doc 01 §9). OpenAL/EAX, DirectSound and Windows Media Format may run their own internal media threads [S]. A Win32 idle loop (doc 01 §6) drives a **game-mode state machine** (menu, loading, mission, movies, credits). Inside a mission, the frame has three parts:
1. An **ordered list of world-system updates**: units, AI, projectiles, items, weather, flocking, sound and others.
2. A **scripting VM** that runs per-scenario scripts.
3. A **UI layer** of modal "interfaces" (armory, workshop, barracks, letters, and so on).

Most game content is **external data** rather than code: dBase tables packed in `STD.SET`, text tuning in `GAMEPLAY.RES`, text level descriptions (`Create*{}` blocks), scenario scripts (`.sce`), particle scripts and item property files (`.pro`). This strongly favours a reimplementation that **loads the original data files** and reimplements the engine around them.

## 2. Layered architecture **[C] layers / [S] boundaries**

```
┌────────────────────────────────────────────────────────────────────────────┐
│ GAME LAYER  (D:\ww\*.cpp, 0x401000–~0x572000, alphabetical object order)    │
│  game · gameplay · scenario · battle · world · world_s · unit* · nation     │
│  itemres · ditemres · f_shop · flocksys · dyngrass · lightsys · plasma      │
│  camres/camman/trackres · gamefile/gamefila/gamefil2/gfile3 · profile       │
│  speech_s · musicres · msglog · help · remapkey · levelres · raceres …      │
├────────────────────────────────────────────────────────────────────────────┤
│ UI LAYER  (D:\ww\interfac\*.cpp, ~0x690000–0x763000)                        │
│  objmenu(b,w) · optmenui · i_buy · i_barr · i_work · i_letter · i_sms        │
│  list · combobox · minires (minimap)                                        │
├───────────────────────────────┬────────────────────────────────────────────┤
│ 3D ENGINE  en3d\ (0x5AA–0x613)│ 2D ENGINE  en2d\ (0x620–0x631)              │
│  actor/actordef/animdef       │  font2d · image2d · bmpres · popupwin       │
│  bonetree/skin/morph          │  txtbox2d · widget2d                         │
│  plane/plane_sh/pshader       ├────────────────────────────────────────────┤
│  scene_s/reorder/sysen        │ 3D UTILITIES  uti3d\ (0x637–0x690)          │
│  texdir/texturea/vgabuf/lock  │  pathsp · spindex · blkarrb · dlgres        │
│                               │  lflare · esstate2 · video · videocap       │
├───────────────────────────────┴────────────────────────────────────────────┤
│ CORE LIBRARY  ilib\ (0x57A–0x5A3) + elib\                                   │
│  Mem · dynarr/dynarrb · filemem/filetxt/gfile · resx/reslx/resdb/db/gameset │
│  txtres · audio · se · sound3d · mousecr · bitmap* · blob · flc · vqueue    │
│  elib: jpeg                                                                 │
├────────────────────────────────────────────────────────────────────────────┤
│ PLATFORM / THIRD PARTY                                                      │
│  Win32 · D3D8 (+static D3DX8) · DirectInput8 · DirectSound · OpenAL/EAX     │
│  WMF (wmvcore) · V3D math DLL · zlib · libpng · libjpeg                     │
└────────────────────────────────────────────────────────────────────────────┘
```

Evidence: about 119 `__FILE__` strings anchor ≈375 functions to their source files. Because VC6 links object files in project order, which here is alphabetical within each folder, every function can be placed in a module by address (see §6).

## 3. Runtime flow

### 3.1 Process lifetime **[C]** (details in doc 01 §5)
`WinMain` → math DLL check → `CONFIG.DAT` → system init (window, D3D, file streaming, textures, input, cursor) → game data init → **main loop** → shutdown.

### 3.2 Game-mode state machine **[C]**
- Current mode at `sys+0x3A`, previous at `+0x3B`, requested at `+0x3C`. Requests are applied at the start of the next frame by `0x499540`, which calls `exit(old)` and then `enter(new)`.
- Modes **[C, Ghidra g2]**: 1 one-frame return-to-menu hop (input requests 3) · 3 Main menu · 9 **Mission** · 12 Scenario loading · 13 next-mission transition stub (entered only by an *immediate* `0x499540(0xD)` from the in-game menu; requests 12 for mission+1) · 14 Logo movies (boot) · 15 Credits · **2 (debug sample scene) and 11 (skip-to-mission stub) are dead, never requested** · 4–8 and 10 unused. Direct `0x499540` calls (shutdown, `0x751750`->12, `0x720CA0`->13) re-run exit and enter even when new == old. Full table and graph: doc 01 §8.1.
- Active/suspend **[C]**: `sys+0x0C` = app active (`WM_ACTIVATEAPP` only), `+0x0D` = its exact mirror (suspend); render/update/present run only while `+0x0C && !+0x0D`. `WM_CLOSE` sets paused (`+0x151`) and raises the quit confirm instead of closing.

### 3.3 One frame **[C]** order / **[S]** subsystem names

```
main loop tick (frame due)
├── apply pending mode switch
├── RENDER          0x4D48F0   scene + UI (+ debug overlay)
├── INPUT           0x52F930   DirectInput poll, hotkeys, debug keys
├── post-input      0x4D8560
├── compute dt (ms, ≤1000) and speed factor k = dt·30/1000 (≤5)
├── UPDATE          0x4E5FC0
│   ├─ advance game clock (if mission running)
│   ├─ if not paused and the world is loaded:
│   │    WORLD SYSTEM UPDATES (fixed order):
│   │     0x476BB0 · 0x4B0780 · 0x4AFB20 · 0x51E280 (characters/terrain sounds)
│   │     0x487960 · 0x547030 · 0x431F20 · 0x464740 (world objects/animation/grass)
│   │     0x4913C0 (projectiles & explosions) · 0x4EF090 (units: movement/combat)
│   │     0x4C55D0 · 0x46D4A0 · 0x4E4BB0 · 0x471620 (scenario/battle/script)
│   │     0x63C650 (speech/subtitles)
│   ├─ if mode == MISSION:
│   │    UI-world sync (0x6FD8B0, 0x6CA660, 0x761630, 0x6D3590, 0x721270, 0x6B7F20, 0x6E7CF0)
│   │    conditional popups (armory, letter, workshop …)
│   │    weather / lightning / clouds (0x68A170, 0x68C2A0, 0x68A010)
│   │    environment effects (rain, snow, ripples 0x5634E0; surface FX 0x6AD660)
│   ├─ mode == 14 → movie player (0x6D6370);  mode == 15 → credits (0x6B5900)
│   ├─ MISSION UI update (when not paused): ~11 interface objects
│   ├─ MAIN-MENU UI update (mode 3)
│   ├─ always: message boxes, cursor
│   └─ sound (0x470F80) and music/video streaming (0x4E6FE0)
└── PRESENT        0x603AF0   (only in frames that rendered, and only when the flag at 0xA526FB is set; that is the D3D wrapper's "device created and initialised" flag, base 0xA52420 +0x2DB)
                              → 0x5FF0E0: IDirect3DDevice8::Present(NULL,NULL,NULL,NULL), rotate back-buffer index
                              then optional video-capture grab 0x4D7F80
```

**Key properties:**
- The simulation is **variable-step**, scaled by `k` relative to a 30 Hz reference, and the frame limiter is in fact the **500 fps (2 ms) configuration**, always (`sys+0x18` is always 1; the 30 fps branch is dead code), with no frame skipping or catch-up (doc 01 §6.1) **[C]**: the loop is a pure variable-timestep loop at roughly 500 Hz, with `k` scaled to the 30 Hz baseline.
- The order is **Render → Input → Update → Present** **[C]**. The frame presented at the end of tick *N* was drawn before update *N*, so the display lags the simulation by one loop iteration (≈2 ms in the real 500 Hz configuration; ≈33 ms only if run at 30 Hz as the Go port does), plus the swap-chain depth [S]. Cursor and overlay drawing happen inside the render step (`0x4D48F0`), not in Present [S]. A reimplementation that wants identical input feel should keep the same order. One that wants lower latency may update before rendering (record the choice in doc 07).

## 4. Data-driven design: content pipeline **[C]**

| Layer | Container | Content |
|-------|-----------|---------|
| **Core database** | `Resource\STD.SET`: index of 140 **dBase III `.DBF`** tables | Models, races, nations, item classes/types, **per-character action tables** (combos, energy, damage, hit windows, animation, sounds, particle FX), level/XP table, upgrade trees, 505 sound definitions, 42 music tracks, key bindings, calendar dates |
| **UI database** | `Resource\INTERFAC.SET` (same index, 81 tables) | Interface layouts and assets |
| **Gameplay constants** | `Resource\GAMEPLAY.RES` (index + text `[KEY]value` sections) | Projectile physics, unit constants, damage/morale/blocking rules, drop rates, stat ratios, XP shares, weather, **difficulty multipliers** |
| **Level geometry and placement** | `map\scenarioN\*`: text `Create*{}` blocks plus binary meshes | World graph (`.wor`), scene sectors (`.stg`), units (`.uni`), places (`.pla`), territories (`.ter`), paths (`.pth`), anti-portals (`.por`), day/weather cycle (`.day`), lights (`.lgt`), camera tracks (`.cm`, `.trk`), **terrain grid (`.gri`, the terrain source: 16 RLE byte planes per grid vertex)**, optional precompiled terrain cache (`.PLN`), **path-finding data (`.pfd`: navigation polygons + lookup grid, i.e. walkability)**; corrected in Phase 3B, see 04 §7 / S07 |
| **Scenario logic** | `scenario\scenario_0N.scr` → `script\scenario\*.sce` | Mission flow, triggers, cut-scenes, objectives, win/lose, rewards |
| **Dialogue / voice** | `*EX.res` (text, keyed `[0001N]`) and `Resource\SnL1_*.RES` (voice banks) | Subtitles and speech |
| **Effects** | `script\pscript\*.txt` (`ParticleSystem{EventSequence{…}}`) | Particle effects for combos, hits, weather, item pick-ups |
| **Items** | `item\Object\**\*.pro` (text properties) and `item\item.res` | Item definitions, models, behaviour flags |
| **Assets** | `.SMO` meshes, `.AM1/.AM2/.AM3` animation, `.MDA/.MA/.AMT` morph/vertex animation, `.NOD` hierarchy, `.dds/.tga/.bmp` textures, `.fin` fonts, `.wma` music, `WAVE.RES` sound bank, `.wmv` movies | Formats: doc 04 |

## 5. Major architectural patterns **[S]**

1. **Global singletons.** Each subsystem is one global object (sys, config, world, unit array, item array, interfaces …) accessed directly. There is no dependency injection. Evidence: hundreds of `DAT_00a5xxxx` globals passed as `this` to subsystem methods.
2. **Record arrays with integer handles (`recno`).** Scripts and the engine refer to units and items by **record number** (`joan_recno = FUNC("load_unit", …)`). Storage is the `DynArray`/`DynArrayB` family with deleted-slot reuse.
3. **Code-keyed lookup.** Everything has a string **code** (`JOAN_OF_ARC`, `ENGLISH_ARCHER`, `F_ATKAAB` …) that is resolved to an id at load time (`unit_code_to_id`, `item_code_to_id`).
4. **Layered unit control:** *Task* (high-level goal, chosen by AI or script) → *Order* (low-level action queue) → *Action/animation state* (looked up in the character's action table). See doc 03 §6–§8.
5. **Deferred state transitions:** both game modes and UI popups are requested, then applied on the next frame.
6. **Text-driven tooling formats.** Level files are human-readable editor exports (`CreateX { key:value; }`), which makes level loading straightforward to reimplement.
7. **Developer instrumentation left in:** CPU profiler (`cpuusage`), render stats, `.sys` marker-file switches, debug hotkeys.

## 6. Module address map **[C] anchors / [S] extents**

| Range (approx.) | Module group | Anchored source files (examples) |
|-----------------|--------------|----------------------------------|
| `0x401000–0x41F000` | Animation and battle | `animgrp`, `animres`, `animscr`, `battle` |
| `0x428000–0x430000` | Camera | `camres` (+ `camman`, unanchored) |
| `0x45C000–0x467000` | Profiler, dropped items, grass | `cpuusage`, `ditemres`, `dyngrass` |
| `0x469000–0x47D000` | Shop, flocking, game core, save files | `f_shop`, `flocksys`, `game`, `gamefil2`, `gamefila`, `gamefile`, `gameplay` |
| `0x47D000–0x48E000` | File system, help, gates/walls | `gfile3`, `help`, `i_gate`, `i_wall` |
| `0x499000–0x4B4000` | Nations, items, levels, lights, models, logs, music | `nation`, `itemres`, `levelres`, `lightsys`, `modelres`, `msglog`, `musicres` |
| `0x4C5000–0x4DF000` | Plasma FX, profile, race, recruit, key remap, scenario, speech | `plasma`, `profile`, `raceres`, `recrures`, `remapkey`, `scenario`, `sdateres`, `sitemres`, `speech_s`, `t_scrres` |
| `0x4DF000–0x572000` | **Units and world** (largest block) | `unit`, `unitlvl`, `unitres`, `unitures`, `upgrares`, `uscrres`, `world`, `world_s` |
| `0x57A000–0x5A3000` | `ilib` core library | `audio`, `bitmap*`, `blob`, `db`, `dynarr*`, `filemem`, `filetxt`, `flc`, `gameset`, `mousecr`, `resdb`, `reslx`, `resx`, `se`, `sound3d`, `txtres`, `vqueue` |
| `0x5A3000–0x5AA000` | `elib` | `jpeg` (+ "TFAnimation" decoder [H]) |
| `0x5AA000–0x614000` | `en3d` 3D engine | `actor`, `animdef`, `bonetree`, `morph`, `plane`, `pshader`, `reorder`, `scene_s`, `skin`, `sysen`, `texdir`, `texturea`, `vgabuf`, `vgalock` |
| `0x620000–0x632000` | `en2d` 2D engine | `bmpres`, `font2d`, `image2d`, `popupwin`, `txtbox2d`, `widget2d` |
| `0x637000–0x690000` | `uti3d` utilities | `blkarrb`, `dlgres`, `esstate2`, `lflare`, `pathsp`, `spindex`, `video`, `videocap` (corrected by i30c/i30d: `0x662F60–0x67F380` is navigation and the particle simulation, `0x687000–0x68D760` the weapon slash trail and 2D clip helpers; no lens-flare or capture code of note there) |
| `0x690000–0x763000` | `interfac` UI (corrected by i30d: `0x690000–0x6B8000` is the collision-primitive and rigid-body library, the UI classes start at `0x6B23B0`) | `combobox`, `i_barr`, `i_buy`, `i_letter`, `i_sms`, `i_work`, `list`, `minires`, `objmenu*`, `optmenui` |
| `0x763000–0x7B1000` | Third-party static libs | D3DX8, zlib, libpng, libjpeg |
| `0x7B1000–` | MSVC CRT | — |

Rough function counts: game layer ≈ 4,800 · UI ≈ 1,900 · engine/library ≈ 2,800 (excluding ILT thunks).

## 7. Subsystem dependency graph **[S]**

```
            ┌──────────── Scenario script VM (.sce, 407 built-ins) ─────────────┐
            │ controls                                                            │
            ▼                                                                     ▼
  Game-mode FSM ──► World ──► Units ◄──► AI (tasks/orders) ◄── Battle/Nation/Team
     │               │  │        │  ▲            │
     │               │  │        │  └── Combat ◄─┘   ◄── STD.SET action tables
     │               │  │        ▼                       ◄── GAMEPLAY.RES constants
     │               │  │   Character movement ──► Collision grid / path-finding
     │               │  │        │
     │               │  └──► Items / projectiles / drops / gates
     │               ▼
     │        Environment: terrain sectors · grass · weather · day cycle · lights · flocking
     │               │
     ▼               ▼
  UI interfaces ◄── Camera ──► Renderer (en3d/en2d → D3D8)
     │
     ├──► Save/Load (gamefile*)   Profile/Config
     └──► Audio: SFX (OpenAL, WAVE.RES) · speech · music (WMA) · video (WMV)
  Input (DirectInput, remappable K/J/FPS schemes) ──► UI, Camera, Player character
```

## 8. Architectural implications for the Go rewrite (preview of doc 07)

| Original trait | Recommendation |
|----------------|----------------|
| Variable-step simulation | Use variable timestep by default. Select fixed 30 Hz and explicit seeds for deterministic tests. See [doc 07 §4](07-go-architecture.md#4-runtime-core-internalengine-s01). |
| Global singletons | Explicit `World`, `Session` and `Services` structs passed down, while keeping the same update order. |
| dBase/RES/text data | Write loaders that read the **user-supplied original files** directly: DBF tables, RES/SET containers, text level and script files, meshes, animations, DDS/TGA/BMP textures, and the `WAVE.RES` bank (format to confirm in Phase 3). **Exception: WMA music and WMV movies.** No pure-Go decoder exists, so they need a user-side conversion or FFmpeg-backed decoding (ADR-002 in doc 00). No asset is ever shipped or converted by us. |
| Integer `recno` handles | Keep stable integer handles (scripts depend on them). Use generational IDs internally. |
| Native AI plus script hooks | Reimplement the task→order→action pipeline in Go. Implement the 407-function script VM progressively, driven by the functions the shipped `.sce` files actually use (262 distinct `FUNC` + 4 `DIALOG` = 266; S08 §2). |
| D3D8 renderer | Modern GPU backend (ADR-001). Required feature list (doc 06/S02): fixed-function-equivalent lighting and fog; **vertex-shader fragments** (`transform`, `lighting`, `fog`, `hardware_skin`, `scatter`, `clip_plane`, `default_shader` `.nvo`); **pixel shaders** `clip_am.pso` / `clip_at.pso` (alpha-clip variants [H]); **offscreen targets**: a 512×256 render-target texture and an optional 1024×1024 depth-stencil (purposes: Q1.10); **atmospheric scattering** (Rayleigh / in-scattering; two shared presets `map\common.sca` and `map\special.sca`, selection per map [H]); anti-portal occlusion; lens flare; dynamic grass; weather particles. Matched visually against reference captures. |

### 8.1 Fixed-tick vs. render-rate boundary (proposed for the Go rewrite)

Rationale: the original runs one logic update per rendered frame (about 500 per second in the shipped configuration, with motion scaled by `k` against a 30 Hz baseline; Ghidra g2 showed the "30 fps cap" is dead code). Many rules are **counted in frames**, so they are only correct at 30 Hz. Examples: idle-change chance 1%/frame (`IDLE_CC`), blocked-path waits of 5–30 frames (`INIT_W_C`/`MAX_W_C`), and possibly climb idle `CLB_IDLE=20` (unit unknown, Q2.12).

| Runs at the **simulation step** | Runs at **render rate** (interpolated or purely visual) |
|----------------------------------------|----------------------------------------------------------|
| Unit movement and physics integration, projectiles | Camera *visual* smoothing (render-rate interpolation of the view) [H] |
| **Player yaw/pitch snapshot** for the tick. In the FPS scheme, mouse look turns the hero and drives aiming (`AIM_*`), so it is *simulation* input: mouse deltas accumulate between ticks, and each 30 Hz tick consumes one snapshot of the hero's yaw/pitch. The renderer may show the camera ahead of the last snapshot, but simulation, replays and determinism only ever see snapshotted values. | Mouse-delta accumulation (per OS event / render frame) feeding the next tick's snapshot |
| AI tasks and orders, target selection, formations | Skeletal pose evaluation between ticks (animation time = tick time + interpolation alpha) |
| Combat: hit windows (ms-based, evaluated on ticks), damage, knock-down, invincibility | Particle simulation (visual only; seeded from tick events) |
| Script VM (`.sce`), triggers, timers, game clock and calendar | Weather and cloud *visuals*, lightning flashes, grass sway |
| Frame-counted probabilities and waits (idle 1%/frame, repath 5–30 frames) | UI animations (menu and button slides, fades) and cursor |
| Morale, XP, gold, command points, day-cycle stage changes | 3D audio listener position (from the interpolated camera) |
| Random number generation (to keep runs replayable) | Debug overlay |

**Go status:** `internal/engine` defaults to variable steps and supplies an optional fixed 30 Hz accumulator. Deferred mode transitions and active/suspended gates apply in both modes.

Validation (doc 09): at a steady 30 fps the Go tick must reproduce the original frame-for-frame order of events. Below 30 fps the original scales per-frame motion by `k` (≤5×). The Go version runs multiple ticks instead. The difference is accepted, but must be documented.

## 9. Cross-cutting requirements for the Go rewrite

### 9.1 Coordinate system and math conventions
| Item | Finding | Conf. |
|------|---------|-------|
| Up axis | **Z is up.** Level files place units at `X,Y` on the ground plane with `Z` as height (S1L1: Z −241…1777). Scene sectors use `X1/X2, Y1/Y2` ground extents and `Z1/Z2 = −1000/2000` vertical extents. | [C] |
| World units | Map stages span 0…16384 (256 cells) or 0…14080 (S3/S5, 220 cells); cells are 64 units everywhere (S07 §4, corrected in Phase 4B). Unit body radius 32. Archer bounding box 32×39×77 (W×L×H) in `.uni`. Scale ≈ 1 unit ≈ 2.2–2.3 cm if a soldier is about 1.75 m tall. | [C] numbers / [H] real-world scale |
| Angles | **Degrees** in data and scripts (`.uni HD:0…270`, `set_unit_dir` −180…295; `AIMING_HALF_ANGLE 60`, `BLOCK_ANGLE 70`). Internal radians where `.por` stores `HDir 1.57`. | [C] |
| 0° heading direction and rotation sense (CW/CCW) | Not yet determined | [?] Q2.13 |
| Handedness | D3D8 convention (left-handed) expected; projection setup not yet traced | [H] Q2.13 |
| Matrix layout | `D3DMATRIX` (row-major, **row-vector** convention `v' = v·M`), as used by V3D exports (`point_transform(D3DVECTOR&, D3DMATRIX&)`) | [S] |
| Go rule | One documented convention in `pkg/mathx`; conversion happens only at the GPU boundary. Never mix degrees and radians across APIs. | — |

### 9.2 Text encoding
- Dialogue/subtitle files (`*EX.res`) are **Windows-1252**: bytes `0xE9` (é, "Orléans") and `0x92` (’) **[C]**.
- DBF headers carry language-driver byte `0x00` (130 tables) or `0x03` (10 tables, i.e. Windows ANSI) **[C]**. Treat all as Windows-1252 unless a table proves otherwise [S].
- `.sce` files contain 146 high-bit bytes in total. Treat them as Windows-1252 [S]. Saves and `Player.dat` hold names entered by the player (default `Player`), Windows-1252 [H].
- **Go rule:** decode every original text file from Windows-1252 into UTF-8 **at load time** and use UTF-8 **everywhere in memory**, including keys and comparisons. No raw legacy bytes are kept. This is safe because every identifier column in all 221 DBF tables is plain ASCII (identical in both encodings) **[C]** (spike `dbf`, Phase 3). Display-text columns may contain Windows-1252 characters (e.g. `DEFAULTK.KEY_ACTION` "Command the Bastard of Orléans"), which the load-time conversion handles, and Windows-1252 ↔ UTF-8 is a 1:1 invertible mapping for the defined code points. If legacy byte output is ever needed (e.g. ADR-003(b) import/export), re-encode at that boundary.

### 9.3 File-system access
- The game mixes cases freely: code says `RESOURCE\PAL_STD.RES`, `INT8X6\`, `MOVIE\ENLIGHT.WMV`; the disk has `Resource\pal_std.res`, `int8x6\`, `movie\enlight.wmv`. File names use inconsistent extension casing: some files use `.SMO` while others use `.smo`, likewise `.AM3`/`.am3`, `.AM1`/`.am1`, `.RES`/`.res` **[C]**.
- **Go rule:** a **case-insensitive virtual file system** rooted at the user's game directory. It normalizes `\` to `/`, indexes the directory tree once, and resolves names case-insensitively, with a deterministic tie-break if two files differ only by case. This is required on Linux/macOS and harmless on Windows.

### 9.4 Media decoding caveat
See ADR-002 (doc 00 §4). Everything except WMA/WMV is read in its original form.
