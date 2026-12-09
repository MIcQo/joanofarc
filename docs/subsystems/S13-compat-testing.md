# S13 — Compatibility and Testing (deep dive, milestone M13)

> **Finished in Phase 8.** Strategy: doc 09. This file holds the environment facts, assets, fan-patch notes and checklists.

## 1. Test environment facts [C]
- This machine enforces **Windows Application Control**: unsigned executables built in `%TEMP%` are blocked. Go tests work when `GOTMPDIR` points to a folder outside `%TEMP%` (e.g. `C:\Users\<user>\gotmp`). The production build and CI must document this.
- Test data comes only from the user's install via `JOA_DATA_DIR`. Tests skip without it. Nothing is ever written into the install outside `src/`.
- The install contains the 2026 fan patch (`d3d8.dll`, `joan_patch.ini`). Runtime comparisons must be made with and without it (00-plan rule 5).

## 2. Compatibility test assets
| Asset | Use |
|-------|-----|
| `SAVE\Mission1-AutoSave.SAV`, `Mission2-AutoSave.SAV`, `joan0000.SAV` (+ `.BMP`) | Golden byte-exact round-trip (S12), and later "Go-written save loads in the original" checks |
| `SAVE\Player.dat` (3,418 B; an earlier empty 114-byte version was observed) | Profile round-trip; empty-profile grammar |
| `CONFIG.DAT` (2,821 B) | Size rule; raw-dump field map (S12 §4); remaining unknown enums by one-option diffs (RT3.4) |
| All 1,228 `.SMO` / 588 `.AM1` / 944 `.AM3` / 221 DBF / 34 containers | Format regression (spikes) |

## 3. Spike suite (Phases 3–5)
`src/tools/spikes` (README there), module `joaspikes`; all 8 packages pass on the reference install (`JOA_DATA_DIR`, `GOTMPDIR` outside `%TEMP%`):

| Package | Validates |
|---------|-----------|
| `res` | RES13/RES38 containers |
| `dbf` | 221 dBase tables (bounds, decimals, ASCII identifier columns) |
| `mesh` | `.SMO`, `.AM1`, `.AM2`, `.AM3` grammars and invariants |
| `level` | `.gri`, `.PLN`, `.pfd`; `.gri` height and plane-0 semantics against `.PLN` |
| `font` | `.fin` |
| `script` | `.sce` / `unitAI.res` grammar; built-in names vs the exe table |
| `render` | `.pso`, `.nvo`, `.day`/`.lgt`/`.sca` cross-references |
| `sav` | `.SAV` byte-identical round-trip; 13/20 sections schema-validated in the spike (93–95% of bytes) — the other 7 (3, 4, 11, 14, 18, 19, 20) were verified by an independent parser in Ghidra g6 (exact consumption of all 3 samples) and are implemented in Go (below); `Player.dat` fully validated to EOF (3,418 B, `ParseProfileFull`); `CONFIG.DAT` size. Diagnostics (`DIAG=1`): unit-record diff, section sizes |

### Go status and TODO (Ghidra g6/g9)
- `internal/savecompat` `TestRoundTrip` target is 20/20 sections (sections 3, 4, 11, 14, 18, 19, 20 added in `sections_misc.go`; tests in `sections_misc_test.go`), plus `ConfigDat` round-trip of the 2,821-byte layout and auto-save naming (`names.go`). Test traps worth pinning: the section-4 second-string bug (`BuggyStr2` must reproduce the retail bytes), section 14's 4-byte counts vs `Player.dat`'s 2-byte counts, header day-number = date record `+8`, `.sce` decoded as Windows-1252, `WAVE.RES` lookups with upper-cased keys, `SOUND` ids from the `SOUND_CODE`-sorted order (`HIT_MACE` offsets 0..11), AM2 trailer parse of all 357 files with 0 leftover bytes.
- **TODO (needs the original running, T4):** load Go-written fresh saves in the original (zeroed residue words in section 18, `+0x6E`/pointer-flag bytes, `slot+2` flags, section-4 padding), and verify the `sys+0x3B`/trigger `+0x14/+0x18` assumptions; RT3.4 for the unknown `CONFIG.DAT` enums.

## 3.1 Runtime checks (register in 00-plan §3.2)
RT3.1, RT3.2 (done); RT3.3 (two saves ≈10 s apart; Section 1 `+0x3C` is wall-clock `time()`, `+0x40` accumulated seconds), RT3.4 (`CONFIG.DAT` one-option diffs against the S12 §4 table), RT4.1 (damage table Easy vs Very hard), RT4.2 (block frequency), RT4.3/RT4.4 (scratch-copy script mods; resume semantics), RT4.5 (command-point bar), RT4.6 (walk-and-save unit diff). Outputs go to `src/tests/testdata-local/` (git-ignored). The original install is never modified.

## 3.2 Rendering parity
Screenshot comparison at fixed camera poses, reproduced from saves taken at the moment of capture (RT5.4; the developer pose-dump key is gated by a debug byte). One capture per light stage of `common.lgt` and per graphics option level. Compare the Go renderer (`joa-tools render-pose`) against the captures by SSIM per region; UI on the 1024×768 virtual canvas (doc 09 §3.4).

## 4. Fan patch (third-party, 2026) [C] files / [H] described original behaviours
- **Files:** `d3d8.dll` (a Direct3D 8 proxy, MSVC 14.36), `joan_patch.ini`, `joan_patch.log`. Not original; never a parity target (doc 01 §2).
- **What it changes:** borderless/windowed modes at any size (`[Display]`), DPI awareness, a UI scale for the 2D layer (the game lays out a virtual screen of window/UiScale and the DLL scales it up), cursor fixes (`[Input]`), scaled/centred 1024×768 screens (`[Menu]`), HUD text fixes (`[HUD]`), debug test keys and logging (`[Debug]`).
- **Original behaviours its notes describe** (to verify without the patch, doc 09 §5): mouse look rounded to whole degrees per frame; incremental 2D drawing (no back-buffer clear); message-box text anchored to the screen bottom while the box sits at fixed 1024×768 positions; fixed cut-scene portrait positions.
- **Log evidence:** `joan_patch.log` names interfaces as the 2D layer first draws them (`Armory::draw`, `ObjectiveMenu::draw`, `IngameMenu::draw`, `SaveMenu::draw`, `QuitPopup::draw`). It records "render to texture" exactly when the save menu saves, consistent with the save-preview render (Q1.10). These class names are useful anchors for M11 [C as logged strings].
- **Disabling for references:** rename `d3d8.dll` in the scratch copy only, then run at 1024×768.

## 5. Compatibility matrix
| Axis | Values |
|------|--------|
| Patch | original (no `d3d8.dll`) · fan patch on |
| Graphics options | shadows 0–3 · water 0/1/2 · bump on/off · texture quality low/medium/high |
| Vertex processing | hardware · `MIXEDVP.SYS` · `SOFTVP.SYS` · `SOFTBONE.SYS` (original only; Go is always GPU) |
| Difficulty | Easy … Very hard (nation `+0x42`) |
| Saves | retail → Go · Go (continued) → original · Go (fresh) → original |
| Media | cache present · absent |

## 6. Checklists
**T4 compatibility run (per milestone/release):**
1. Copy the install to a scratch folder.
2. Copy the Go-written saves into the scratch `SAVE\`.
3. Start the original without the patch.
4. Load each save and check the mission, position, health, inventory and objectives.
5. Play 30 s and save.
6. Load the original's save in Go and run `joa-tools savediff`.
7. Copy a Go-written `Player.dat` (fresh, and progressed with inventory, command points and a secondary hero) into the scratch `SAVE\`. Select the profile in the original and start the next mission.
8. Open the original's load menu and check that every Go-written preview `.BMP` shows the right image, upright, with correct colours.

**RT capture session:** note the install fingerprint and patch state; scratch copy only; outputs to `src/tests/testdata-local/` with a metadata file (RT id, date, options, Go commit if relevant).

## 7. Planned execution
Behaviour comparisons as in doc 09 §3–4: frame timing, mode transitions, combo timings, damage, AI, camera; fan-patch on/off matrix (§5).

