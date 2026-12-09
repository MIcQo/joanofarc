# 00 — Master Plan

> Governs every document in `src/docs/`. Updated 2026-12-08.
> **Ghidra pass (2026-12):** headless decompilation results live in `docs/ghidra/` (g1–g9) and are authoritative where they contradict earlier inference; see doc 11 §3b.
> Confidence tags used everywhere: **[C]** confirmed · **[S]** strong inference · **[H]** hypothesis · **[?]** unknown.

## 1. Phase ↔ document alignment

Phase numbers are fixed below. A primary document belongs to exactly one phase.
**Single source of truth for deep-dive scheduling: the "Written in phase" column of §2.** The deep-dive column below is *derived* from §2. If the two ever disagree, §2 wins and this table must be corrected.

| Phase | Name | Primary document(s) | Deep-dive work in this phase (derived from §2) | Status |
|-------|------|---------------------|--------------------------------------------------|--------|
| 0 | Planning and governance | `00-plan.md` | — | this file |
| 1 | Executable analysis | `01-executable-overview.md` | — | done, revised after reviews 1–2 |
| 2 | Game architecture | `02-architecture.md`, `03-game-systems.md` (summary index) | — | done, revised after reviews 1–2 |
| 3 | File-format analysis | `04-file-formats.md` | **S04** (full); S01 (start); S05 (formats); S07 (formats); S10 (banks); S12 (`CONFIG.DAT`, `Player.dat`, `.SAV` layout + round-trip spike); S13 (start) | **done** (spikes in `src/tools/spikes`, all passing) |
| 3B | High-impact binary formats (inserted after review 3) | `04-file-formats.md` (§6.4, §7, §9) | S05 (`.AM2` keys), S07 (`.PLN`/`.gri`/`.pfd`), S11 (`.fin`), S12 (owners of all 20 `.SAV` sections) | **done** |
| 4 | Gameplay analysis | `05-gameplay-mechanics.md` | **S03, S06, S08, S09** (written: S08/S09 core complete, S03/S06 partial); S12 (element record map + 9/20 sections typed; 13/20 after 4B) | **done** |
| 4B | Gameplay remainder | (updates to 05) | **Done:** S11 flows/data, S12 + S06 (13/20 sections, 93–95% of bytes; `Player.dat` fully validated), S09 combat + AI core rules, S08 expression semantics + **VM state not saved (Q2.18)**, S03 camera model + command points, S10 stereo/variants + **device roles and music director (Q1.14)**, S07 terrain/navigation + **projectile solver**, S06 **items/enhancers (Q2.19)**. **Carried forward (non-blocking):** character movement integrator (Q2.11, RT4.6), secondary AI handlers (Q4.10), camera tuning (Q2.6), Q3.18 | **done** (wrap-up complete; carried items listed) |
| 5 | Rendering analysis | `06-rendering-pipeline.md` | **S02** (full); S05 (runtime); S11 (drawing) | **done** (doc 06, S02; S05 §3b–3c; S11 §7; spikes `render`, `font`) |
| 6 | Go implementation design | `07-go-architecture.md` (settles the ADRs in §4) | S01 (finish) | **done** (doc 07; ADR-001/002 accepted; S01 finished; review fixes applied) |
| 7 | Reimplementation roadmap | `08-development-roadmap.md` (milestones M1–M13 = S01–S13) | — | **done** (doc 08; review fixes applied) |
| 8 | Testing and validation | `09-testing-strategy.md` | **S13** (finish) | **done** (doc 09; S13 finished; review fixes applied) |
| all | Open-question register | `10-unresolved-questions.md` (sections per phase) | — | living |

`03-game-systems.md` stays a **summary index**. Each subsystem summary there links to its deep dive. A deep dive is the authoritative description.

## 2. Crucial subsystems → deep-dive documents

All deep dives live in `src/docs/subsystems/`. Their numbering **equals the roadmap milestone numbering** (M1–M13 in doc 08), so analysis, implementation and testing all use one key.

| ID | Subsystem | Deep-dive file | Written in phase | Main evidence sources | Code region (doc 02 §6) |
|----|-----------|----------------|------------------|-----------------------|--------------------------|
| S01 | Engine foundation (process lifetime, main loop, timing, game-mode FSM, memory, file I/O, config) | `S01-engine-foundation.md` | 3 (start), 6 (finish) | `0x420EA0`, `0x499960`, `0x499540`, `0x58A830`, `Mem`, `ilib` | `0x57A000–0x5A3000` + `game*.cpp` |
| S02 | Window and rendering | `S02-window-rendering.md` | 5 | D3D8 device `0x5F6C00`, `en3d`, shaders, `.sca`/`.lgt` | `0x5AA000–0x614000` |
| S03 | Input and camera | `S03-input-camera.md` | 4 | DirectInput `0x592380`, `DEFAULTK`/`KEYDESC`, `camres`/`camman`, `.cm`/`.trk` | `0x428000–0x430000`, `0x52F930`, `remapkey` |
| S04 | Resource loading (containers, DBF, text formats, VFS, encodings) | `S04-resource-loading.md` | 3 | `STD.SET`, `INTERFAC.SET`, `*.RES`, `resx`/`reslx`/`resdb`/`db`/`gameset` | `ilib` |
| S05 | Animation and skinning | `S05-animation-skinning.md` | 3 (formats) + 5 (runtime) | `.SMO`, `.AM1–3`, `.MDA/.MA/.AMT`, `.NOD`, V3D `skin_deform`, `animscr.res` | `en3d\actor…morph` |
| S06 | Entity system (units, items, projectiles, recno handles, nations, teams, places) | `S06-entity-system.md` | 4 | `.uni`, `.pla`, `.ter`, unit/item modules | `0x4DF000–0x572000`, `itemres` |
| S07 | World, map, collision and path-finding | `S07-world-collision-pathfinding.md` | 3 (formats) + 4 (behavior) | `.wor/.stg/.gri/.PLN/.pfd/.por/.pth`, `pathsp`, `spindex`, `blkarrb` | `world*`, `uti3d` |
| S08 | Gameplay and scenario scripting (script VM, triggers, objectives, cut-scenes, progression, economy) | `S08-scenario-scripting.md` | 4 | `.sce`, 407-entry built-in table `0xA1A250`, `scenario.cpp` | `scenario`, `battle`, `t_scrres`, `uscrres` |
| S09 | Combat and native C++ AI | `S09-combat-ai.md` | 4 | Action tables, `GAMEPLAY.RES`, task/order enums, unit module | unit module |
| S10 | Audio (SFX, speech, music, ambience, video sound) | `S10-audio.md` | 3 (banks) + 4 (mixing) | `WAVE.RES`, `SOUND`/`MUSIC` tables, OpenAL, WMF | `ilib\audio/se/sound3d`, `musicres`, `speech_s` |
| S11 | UI (≈1,900 functions, ≈20% of the game code) | `S11-ui.md` | 4 (flows) + 5 (drawing) | `interfac\*`, `en2d\*`, `INTERFAC.SET`, `int8x6\`, `.fin` | `0x620000–0x632000`, `0x690000–0x763000` |
| S12 | Save / load (and profile/config): **byte-exact compatibility** (ADR-003 (c)) | `S12-save-load.md` | 3 (`CONFIG.DAT`, `Player.dat`, `.SAV` container/sections + round-trip spike) + 4 (field semantics per subsystem) | `gamefile*`, `gfile3`, `profile`, `CONFIG.DAT`, `Player.dat`, sample `.SAV`/`.BMP` in `SAVE\` | `gamefil*`, `gfile3`, `profile` |
| S13 | Compatibility and testing (fan-patch differences, resolution, timing, regression harness) | `S13-compat-testing.md` | 8 (started in 3) | `joan_patch.ini/log`, debug overlay, `.sys` switches | — |

**Minimum content of every deep dive:** purpose · observable behavior · data inputs (with exact keys/fields) · outputs · state machine(s) · formulas/constants with source citations · code anchors · dependencies · Go mapping notes · validation checks · open questions (linked to doc 10).

## 3. Working rules

1. Incremental work. Each phase ends with review. **No production engine code** (`src/cmd/…`, `src/internal/…`, `src/pkg/…`) is written before the doc set is reviewed. Throw-away validation spikes under `src/tools/spikes/` (§3.1) are allowed: they are analysis instruments, not engine code.
2. Every claim carries a confidence tag and evidence (address, file and key, or observation).
3. No decompiled code and no copied proprietary data in the docs. Short identifiers, keys and constants are cited as facts.
4. **Original game files are never modified.** The project lives in `src/` inside the install folder, and **every file we create stays under `src/`**. Nothing is ever written to the install folder itself or its other sub-folders (`Resource\`, `map\`, `SAVE\`, …). Binary analysis uses read-only copies in a private scratch directory outside the game folder. Tools and tests open game files **read-only**.
5. **The `d3d8.dll` fan patch is not original behavior.** Runtime observations must state whether it was active.
6. **Original spellings are preserved** and marked `[sic]` (e.g. `SEIGE_TOWER`, `TerritroyAreaX`, `C_BOUNS`) because Go code must match the data keys exactly.

### 3.1 Incremental validation rule (applies to Phases 3–5)
Runtime validation is **not** deferred to Phase 8:
- **Parser spikes.** Every format documented in Phases 3–5 gets a small throw-away Go parser test, run against the **user's local game files** (path from the env var `JOA_DATA_DIR`; tests skip when it is absent). Pass criteria: the parser reads all instances of the format without error, and the round-trip/invariant checks listed in the doc hold (counts, offsets end at EOF, field ranges). **Location:** `src/tools/spikes/<format>/` (its own Go module or package; never imported by engine code). Spikes open game files read-only and write nothing outside their own test temp dirs (`t.TempDir()`). Phase 6 decides which spikes are promoted into `src/internal/resources/` and which are deleted.
- **Targeted runtime checks.** Each phase lists 3–10 runtime observations (with and without the fan patch) that confirm or refute its [S]/[H] claims, e.g. frame-rate cap, mode transitions, combo timings, camera distances. Results go back into the doc with the tag changed and the observation cited.
- **Exit criterion for a phase:** no [H] claim that blocks a roadmap milestone may remain without either a scheduled check or an entry in doc 10.

### 3.2 Runtime-check register
IDs `RTp.n` (p = phase). "User" checks need someone at the keyboard. The analyst prepares the protocol and analyses the resulting files. The fan patch state is recorded with each result.

| ID | Check | Status | Result / protocol |
|----|-------|--------|-------------------|
| RT3.1 | `.SAV` header times vs. reality (offline, from the user's 3 saves) | **done** | FILETIME #1 = save time UTC (matches mtime within 20 ms); FILETIME #2 = same, local time (UTC+1); the float steps 900.00 → 902.94 over 29.6 s real time between two Mission 2 saves, so it is in-game minutes [S]; the trailing u32 equals the mission number 1/2/2 [S]. |
| RT3.2 | `Player.dat` grammar on an empty vs. a played profile | **done** | 114 B before play (all counts 0) and 3,418 B after; both match the S12 §5 grammar; round-trip byte-identical. |
| RT3.3 | **User:** in one mission, save twice ≈10 s apart, then once in another mission; copy the 3 `.SAV` files | pending user | Expected: FILETIMEs differ by ≈10 s; the float advances ≈1 game minute per 10 s; the mission number changes; the `09`/`0C` bytes and the trailing byte reveal their meaning (Q3.9). |
| RT3.4 | **User:** options menu: change exactly one option, exit, and copy `CONFIG.DAT`; repeat for each option (start with resolution/quality, volumes, difficulty, key bindings) | pending user | A byte diff per option maps the 2,821-byte struct (Q1.4, Q1.5). Keep the original file as a baseline. Copies go to `src/tests/testdata-local/` (git-ignored, never redistributed). |
| RT4.1 | **User:** damage table: with Joan (known sword level) fight one known enemy type at Easy and at Very hard; note the HP lost per hit on both sides (debug overlay or HP bars, F11) | pending user | Expected from S09 §3 with the effective constants: armour-only defense; ×0.7 vs ×2.0 on enemy damage only. |
| RT4.2 | **User:** count enemy blocks per 20 of Joan's light attacks at Easy and at Very hard | pending user | Expected ≈25% vs ≈100% (S09 §2). If very different, the block-chance interpretation is wrong. |
| RT4.3 | Analyst + user: AI task log, i.e. a test copy of a mission script that logs `get_curr_task` of nearby enemies (scratch copy of the install, never the original) | pending | Confirms the per-task decision rules (Q2.2). |
| RT4.4 | Analyst + user: WAIT semantics. Same scratch-copy approach, with a counter printed before and after a `WAIT{ FUNC("pause_script", n) }` | **superseded** | Q2.1 resolved by decompilation (Ghidra g1): persistent cursors, WAIT polls predicates. Optional confirmation only. |
| RT4.5 | **User:** in RTS mode, watch the command-point bar for 60 s idle and while issuing orders; note values | pending user | Q4.6 (consumption constants are dead, so what changes the bar?). |
| RT4.6 | **User:** walk Joan ≈10 m, turn, and save twice ≈5 s apart (`SAVE\` copies into `src/tests/testdata-local/`) | pending user | Q4.5 (velocity, movement state, order fields of the unit record) |
| RT5.1 | **User (scratch copy):** set water option `0xA58055` to 0 / 1 / 2 and bump `0xA58056` on/off through the options menu; screenshot the same water view | pending user | Q5.2 confirmation; reflection vs env-map look |
| RT5.2 | **User:** save twice and compare the `.BMP` preview to the screen at save time (crop/scale) | pending user | Q1.10 (512×256 preview) |
| RT5.3 | **User:** shadows option levels 0–3; screenshot a unit near a wall | pending user | shadow-volume look, stencil levels |
| RT5.4 | **User:** at 3 spots, screenshot the default follow camera and save immediately (the save records Joan's position and heading, S06 §2). The developer pose-dump key is gated by a debug byte and normally unavailable | pending user | Q2.13 FOV and up-axis sign; parity camera |

## 4. Architecture decision records (to settle in Phase 6, recorded now)

### ADR-001 — Go platform stack (window, 3D, input, audio) — **Accepted** (Phase 6: GLFW 3.3 + OpenGL 3.3 core + in-repo OpenAL Soft binding, CGO accepted; see doc 07 §2)
- **Constraints:** a real 3D renderer (depth buffer, skinned meshes, alpha-tested foliage, fog, many draw calls); Windows first, Linux/macOS desirable; mouse-look and gamepad; 3D positional audio with per-sound min/max distance and roll-off (`SOUND` table).
- **Options:**
  1. *Ebitengine*: excellent for 2D, but it has no depth buffer or general 3D mesh pipeline. Good for UI only, so not sufficient on its own.
  2. *GLFW (go-gl/glfw) + OpenGL 3.3 core (go-gl/gl)*: mature and widely used; needs CGO.
  3. *SDL2/SDL3 + OpenGL*: via CGO (`veandco/go-sdl2`) or `purego` bindings (no CGO). Gives gamepads and audio devices too.
  4. *WebGPU (wgpu-native via CGO)*: modern, but heavier dependencies and less mature in Go.
- **Audio options:** OpenAL Soft (CGO binding; matches the original's model of sources, buffers, distance and roll-off), or a pure-Go mixer on `oto` with our own 3D attenuation.
- **Leaning:** Option 2 or 3 with OpenGL 3.3, plus OpenAL Soft. **CGO is accepted** unless a no-CGO build becomes a hard requirement, in which case use SDL3 via `purego`. Keep the renderer behind an interface so WebGPU stays possible.
- **Decide by:** start of Phase 6, after Phase 5 has listed the required render features.

### ADR-002 — WMA music and WMV video — **Accepted: option (a)** (Phase 6: user-run `joa-import` + user's FFmpeg → Ogg Vorbis / MPEG-1 cache, pure-Go decoders; game runs without media; see doc 07 §2)
- **Facts:** music is 40 `.wma` files; movies are `.wmv` (`intro`, `enlight`, `trevor`). There is **no pure-Go WMA/WMV decoder**. The original uses the Windows Media Format runtime.
- **"Read original files directly" therefore applies to:** DBF tables, RES/SET containers, text level and script files, meshes, animations, textures (DDS/TGA/BMP) and the `WAVE.RES` bank (format to confirm in Phase 3). It **does not** apply to WMA/WMV.
- **Options:** (a) one-time **local import step**: the user's own FFmpeg converts their own WMA/WMV into a local cache (Ogg Vorbis/Opus, WebM/VP9 or image-sequence), which is never redistributed; (b) runtime decoding through FFmpeg libraries (CGO); (c) Windows-only Media Foundation through `syscall`; (d) skip movies and play music only if converted.
- **Leaning:** (a) as the default, with (b) as an optional build tag. The game must run (silently, movies skipped) when no converted media exist.

### ADR-003 — Save / load compatibility scope — **Accepted: option (c)** (decided by the project owner, 2026-12-08)
- **Options considered:** (a) clean, versioned Go save format only; (b) also read retail `CONFIG.DAT` / `Player.dat`; (c) full **byte-exact binary compatibility** with retail `.SAV`, `CONFIG.DAT` and `Player.dat` (read *and* write).
- **Decision:** (c). The Go implementation must load retail saves and write saves the original game can load. Where state is unchanged, a load followed by a save must reproduce the input **byte-for-byte**.
- **Accepted costs and risks:** the original packed on-disk layout of every persisted subsystem must be reproduced (packed structs, recno arrays, script-VM state, padding and "don't care" bytes). Internal Go structures stay idiomatic; a dedicated `savecompat` layer maps between them and the retail byte layout.
- **Consequences for the analysis plan:**
  - **Phase 3 (S12):** decode `CONFIG.DAT`, `Player.dat` and the `.SAV` **container and section layout**, using the sample saves now in `SAVE\` together with the `gamefile*` / `gfile3` / `profile` code. Build a **byte-identical round-trip parser spike** immediately (unknown regions kept as opaque byte spans, so round-trip holds before every field is understood).
  - **Phase 4 (S12, S06, S08, S09):** give every opaque span field-level semantics as the owning subsystem is analysed (units, AI tasks/orders, script VM, items, environment).
  - The save-preview `.BMP` written next to each `.SAV` is part of the compatibility surface too.
  - Q2.8 is reopened as **in progress** (Phase 3). Q2.18 moves to Phase 3/4.

## 5. Document index

| Doc | Title | Content summary |
|-----|-------|-----------------|
| 00 | Master plan | This file |
| 01 | Executable overview | PE facts, toolchain, dependencies, startup, main loop, sys object, memory |
| 02 | Architecture | Layers, frame flow, data-driven pipeline, module map, cross-cutting requirements |
| 03 | Game systems | One-page summary per subsystem, with links to S01–S13 |
| 04 | File formats | Every container and asset format (the related deep-dive work is listed in §1 / §2) |
| 05 | Gameplay mechanics | Controls, movement, combat, AI, progression, difficulty (deep dives: §1 / §2) |
| 06 | Rendering pipeline | Device, passes, shaders, lighting, fog, scattering, timing (deep dives: §1 / §2) |
| 07 | Go architecture | Packages, libraries, ADR decisions, data-access layer |
| 08 | Development roadmap | Milestones M1–M13 (= S01–S13) with acceptance criteria |
| 09 | Testing strategy | Behavioral comparison against the original (deep dives: §1 / §2) |
| 10 | Unresolved questions | Living register |
| 11 | Final summary | Architecture summary, confirmed/unknown systems, recommended Go architecture, implementation order, risks, complexity |
| S01–S13 | Subsystem deep dives | Scope, files and phases: **§2 (single source of truth)** |

### 5.1 Project folder layout (everything we create)
```
<install folder>\src\            ← the only place we write
  docs\                          ← 00–10 + subsystems\S01–S13
  tools\spikes\                  ← throw-away validation parsers (Phases 3–5)
  cmd\, internal\, pkg\, tests\  ← production code, only after doc review (Phase 6+)
  go.mod
```
