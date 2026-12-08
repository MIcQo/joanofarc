# 10 — Unresolved Questions

A living register of open questions, grouped by the phase that raised them. IDs are stable and never reused.
**Status:** `open` · `in progress` · `resolved` (with resolution and evidence) · `won't fix` (with reason).
**Target:** the deep dive (`00-plan.md` §2) or phase that should close the question.

## Triage at the end of analysis (after Phase 8)
68 questions tracked: **21 resolved**, **9 mostly resolved**, **11 in progress**, **27 open** (plus 26 resolved review entries `R*`). **None blocks starting M1.** Each unresolved question is assigned below to the milestone that first needs it (doc 08) and to the cheapest way to close it.

### A. Needs a runtime check by the user (scratch copy of the install; `00-plan.md` §3.2)
| Question | Check | Needed by |
|----------|-------|-----------|
| Q1.4 `CONFIG.DAT` field map | RT3.4 one-option diffs | M12 (and M11 options) |
| Q2.1 `WAIT` resume semantics | RT4.4 | M8a |
| Q2.11 movement integrator | RT4.6 walk-and-save (plus code reading) | M7 |
| Q2.6 camera tuning, Q2.13 FOV and up-axis | RT5.4 | M2 / M3 |
| Q2.15 mouse-look rounding | capture with the fan patch disabled (doc 09 §5) | M3 |
| Q4.6 remainder (command-point spending) | RT4.5 | M9 |
| Q2.12 remainder (knock-down constants), Q2.5 remainder | RT4.1 / RT4.2 statistics | M9 |
| Q5.4 texture stages per plane type | frame capture of the original | M2 |

### B. Closed by code reading when the milestone starts
| Milestone | Questions |
|-----------|-----------|
| M1 engine | Q1.1 (modes 1/2/11/13), Q1.6 (500 fps mode), Q1.9 (active/suspend flags) |
| M2 renderer | Q1.11 (Present gate) |
| M4 resources | Q2.9 (encodings of `.sce`/saves), Q3.7 (name case sensitivity; also settled by test) |
| M5 animation | Q2.17 remainder (mount socket, layering), Q3.3 (`.AM2` trailers), Q3.4 (`.MDA/.MA/.AMT/.NOD` if any shipped asset needs them), Q3.12 (mesh variants `#S/#V/!_H/!_M`), Q5.6 remainder (>26-bone fallback) |
| M7 world | Q2.14 / Q3.17 remainders (`.pfd` polygon ints, class key, lookup grid) |
| M8a/M8b scripting | Q4.3 (`argClass`), Q4.4 (`ACTION` verb resolution), Q4.7 (operator −0x2E), Q2.7 (training scenario reachability) |
| M9 combat/AI | Q4.10 (secondary AI handlers), Q2.19 remainder (green/yellow potions, ring thresholds, MORALE_DROP) |
| M10 audio | Q3.2 remainder (variant choice when a file is missing) |
| M11 UI | Q4.8 (widget model, popups), Q4.9 (screen coordinates, per screen), Q1.5 remainder (options UI), Q3.5 (`.map` minimap markers) |
| M12 saves | Q2.8 (7 remaining sections, needed for fresh saves), Q3.8 (auto-save naming), Q3.9 (header bytes), Q3.11 (ignored stale bytes), Q4.5 (unit-record field map) |

### C. Low priority; likely irrelevant to the port (close only if they turn out to matter)
Q1.2 (TFAnimation decoder), Q1.3 (`fastflip.sys`), Q1.7 (`GlobalMemoryStatus` use), Q1.8 (similarity to the public Seven Kingdoms code; the docs never rely on it), Q1.13 (`.X`/d3dxof), Q1.15 (launcher V3D install), Q3.14 (`.PLN` preference flag; Go never uses `.PLN`), Q3.18 (`S3L1_2.PLN` stale cache).

**Highest-impact unresolved items** (they shape gameplay feel or compatibility): Q2.8 (fresh saves), Q4.8/Q4.9 (UI), Q2.11 (movement), Q4.10 (AI), Q2.1 (`WAIT` resume), Q5.4 (texture stages).

## Phase 1 — Executable

| ID | Question | Status | Target | Suggested resolution |
|----|----------|--------|--------|----------------------|
| Q1.1 | Meaning of game modes 1, 2, 11 and 13 (doc 01 §8.1). | open (carried forward from M1) | S01 | Trace the call sites of the mode-request setter `0x4D7E70` and the enter handlers of modes 11/13 (`0x75F580`, `0x755840`). Watch `sys+0x3A` at runtime. Mode IDs are preserved in `internal/engine/mode.go`. |
| Q1.2 | Identity of the "TFAnimation" decoder, and which assets use it. | open | S04 | Cross-reference `TFAnimation_*` callers to the file extensions they open. |
| Q1.3 | Purpose of the empty `fastflip.sys` (not referenced by `joan.exe`, the launcher or the patch DLL). | open (low) | S13 | Check other DLLs and retail media. It may be a leftover. Detected in `DevFlags.FastFlip`. |
| Q1.4 | `CONFIG.DAT` field layout. (The `0xB05` "version code" is resolved: it is a **file-size check**, see R3.a.) | in progress | S12 | Diff `CONFIG.DAT` after changing one option at a time. Correlate with the reader `0x45ADC0` and the `sys+0x9C…` options (Q1.5). |
| Q1.5 | Which graphics options drive `sys+0x9C/0x9D/0x9E` and the config byte `0xA58055` (1024×1024 depth-stencil path); why "geforce3" is special-cased. | in progress (narrowed) | S02 | Phase 5: read `0x45B240` together with the options menu. **Phase 5:** config bytes `0xA58054–56` are shadows / water reflection / bump water, validated in `0x45B240`; "geforce3" disables bump water with reflection level 2 (doc 06 §2). |
| Q1.6 | Is the 500 fps limiter mode (`sys+0x18`) user-reachable? | open (carried forward from M1) | S01 | Find the writers of `sys+0x18`. Tracked as `Config.HighFPSLimit` in `internal/engine/config.go`. |
| Q1.7 | What does the `GlobalMemoryStatus` result influence (low/high texture set?). | open | S01 | Follow the stored result after WinMain step 3. |
| Q1.8 | How closely do the `.RES`/`.SET`/`DynArray` layouts match the publicly released Seven Kingdoms library? | open | S04 | Verify every format **independently** against these files. The public code is a hint only. |
| Q1.9 | Exact semantics of `sys+0x0C/0x0D/0x11` (active / suspend / force-render). | open (carried forward from M1) | S01 | Runtime: alt-tab and minimize while watching the flags. Wired as `Active`, `Suspended`, and `ForceRenderOnce` on `engine.Engine`. |
| Q1.10 | Purpose of the 1024×1024 depth-stencil surface (only when config byte `0xA58055 == 2`) and the 512×256 render-target texture. | **resolved [C]** (Phase 6) | S02 | Phase 5: find users of the `+0x317` / `+0x323` surface handles (shadow map? reflection? glow/blur?). **Phase 5:** the 512×256 texture is a D3DX render target (`0x603400`, always created). The 1024×1024 depth surface exists only when `0xA58055 == 2`. A generic render-to-texture path exists (`0x5D8650`); the consumer of the 512×256 target is still [?]. **Follow-up:** the 1024² depth surface belongs to reflection level 2; the 512×256 RT matches the 512×256 24-bit save-preview `.BMP` next to every `.SAV` [S], later confirmed below. **Resolved:** `0x4731E0` (called from every save path) switches the render target to the 512×256 texture, renders the current view (`0x614760`), copies it to a 512×256 surface (`CopyRects`) and writes the `.BMP` (`0x473550`). It is skipped when the marker file `no_save_preview_pict.sys` exists. The 1024² depth surface belongs to water reflection level 2. |
| Q1.11 | Exact meaning of the Present gate flag `0xA526FB` (device ready, not lost, or rendering enabled?). | open | S02 | Find its writers (device reset / lost-device handling). |
| Q1.12 | Which screens use GDI-rasterized text (`0x5BAAE0`, D3DX `ID3DXFont`) and which use `.fin` bitmap fonts? | **resolved [S]** | S11 | Find the users of `0x5BAAE0` (indirect calls) and of the `font2d` module. **Resolved:** `0x5BAAE0` is a DX8-SDK `CD3DFont`-style GDI → texture builder with no direct callers (debug overlay); all game text uses `.fin`/grid fonts. |
| Q1.13 | Is `d3dxof.dll` / `.X` loading (incl. progressive-mesh templates) used by any shipped asset, or only linked in? | open | S04 / S05 | Search the data for `xof ` headers. Trace the callers of the D3DX file loader. |
| Q1.14 | Roles of `DSOUND.dll` vs `OpenAL32.dll` vs the WINMM mixer/MCI. Are EAX effects required for correct sound, or optional? | **resolved [C]/[S]** (Phase 4B wrap-up) | S10 | Trace `DirectSoundCreate` (`0x57A740`) usage and the EAX property calls. Listen with and without `eax.dll`. **Resolved:** OpenAL = all SFX plus streamed music/ambience; WMF decodes `.wma`; DirectSound = legacy `ilib/audio` path, used only when option byte `0xA57FF8` = 0 (RT3.4 to confirm); MCI = legacy CD audio (unused); WINMM mixer = system volume; no EAX calls. Music director rules in S10 §3.2. |
| Q1.15 | Does the launcher run the same V3D slot install before `WinExec("JOAN.EXE")`? | open (low) | S13 | Decompile `JoanofArc.exe` if it ever matters (no impact on the rewrite). |

### Resolved in Phase 1 review
| ID | Question | Resolution |
|----|----------|------------|
| R1.a | How can `joan.exe` "select" a V3D variant when `V3D_87.DLL` is statically imported? | **Resolved [C].** `V3D_87.DLL` is the *active slot*. At startup `0x447150` tests the candidates SSE → K3D → X87. If a passing candidate differs from the slot, the game renames the slot to `V3D_OLD.DLL`, copies the candidate over `V3D_87.DLL`, asks for a restart and exits. Hence `v3d_87.dll` ≡ `v3d_sse.dll`. (doc 01 §5.1.1, §5.2) |
| R1.b | Are the sys-object int fields at `+0x22…+0x36` really misaligned? | **Resolved [C].** Yes: the struct is byte-packed. The disassembly stores dwords at `[obj+0x22]`/`[obj+0x26]`. (doc 01 §8.1) |
| R1.c | What does `0x603AF0` do? | **Resolved [C].** It is the gated Present: `0x5FF0E0` calls `IDirect3DDevice8::Present` and rotates the back-buffer index. (doc 01 §6) |
| R1.d | How many threads does the game create? | **Resolved [C].** Two, both in the file streamer `0x578D70`. (doc 01 §9) |

## Phase 2 — Architecture and systems

| ID | Question | Status | Target | Suggested resolution |
|----|----------|--------|--------|----------------------|
| Q2.1 | Script execution model. | **in progress (narrowed)** | S08 | **Resolved [C]:** scripts are parsed once into an AST; the battle/scenario object calls the active script's `run(0)` every mission tick (`0x471620`). **Open:** exact WAIT resume semantics (re-execute from the top vs. resume at the pending WAIT); runtime check RT4.4. |
| Q2.2 | Unit AI decision logic. | **in progress (core rules resolved)** | S09 | **Resolved [C]:** dispatcher on AI type (`unit+0x26`, 18 types) → per-type handler → switch on the task id (full table in S09 §4). **Open:** the per-task decision rules inside the handlers (`0x534090`, `0x534880`, …); RT4.3. **Phase 4B:** engage handler, attack routine (chance 50/30/90 × `_A`, combo `"A"`/`"AA"`, strafing via `SHIFT`) and group/place handler decoded (S09 §4.1). Remaining handlers: Q4.10. |
| Q2.3 | Meaning of difficulty multipliers `_D`, `_A`, `_B`. | **resolved [C]/[S]** | S09 | `_D` = attack power of units hostile to the player; `_A` = AI combat parameter `unit+0x2DF`; `_B` is **never read** (the loader re-reads the `_A` keys), so the third set (AI block chance) uses the `_A` values. Difficulty byte = `nation_array+0x42`. |
| Q2.4 | Exact damage formula. | **resolved [C]** (Phase 4B) | S09 | Melee formula in S09 §3 (with effective constants: `DEF_RAT` = 0, `DEX_DAM` = 1). Open helpers: `0x510750` (action factor), `0x510E80` (hit factor), `0x509D40` (combo factor), `0x5238C0` (defense stat, irrelevant while `DEF_RAT` = 0); ranged details Q4.1; RT4.1. **Phase 4B:** helpers resolved: `k1` skill factor, `k2` hero resistance, combo level = controller `+0x9D`, single `/100` on `DEF_RAT` (S09 §3.2). Ranged order resolved (S09 §3.3). |
| Q2.5 | **Energy/HP costs:** does `[EGATK_MP]=40` or the per-action `ENERGY_PT` column (e.g. `JOAN` `ENGATK` 10, `B` 5) apply? What is `[EGATK_HP]=20`: an HP cost, an HP threshold, or energy-attack damage? How does `[HATK_MP]=6` relate to `ENERGY_PT` 5 on heavy attacks? | **mostly resolved [C]** (Phase 4B) | S09 | Trace the consumers of these keys and of the `ENERGY_PT` column. Observe the MP/HP bars when using energy and heavy attacks. **Phase 4B:** `EGATK_MP` 40 is the energy-attack cost (checked by `0x43ACB0`, subtracted by `0x43A7D0` from energy `+0x145`). **`EGATK_HP` is dead** (loaded, never read). Remaining: how `ENERGY_PT` per action combines with it [S]. |
| Q2.6 | Camera follow distance, height, damping and collision behavior. | in progress (narrowed) | S03 | Runtime measurement. Read the `camman` module. **Phase 4B:** camera pose model resolved [C]: pivot x/y/z + `h_dir`/`v_dir`/roll (radians internally, degrees in data) + distance (`.cm` tracks; debug pose dump in `0x42E1A0`). Follow distance, damping and collision are still [?] (S03 §5). |
| Q2.7 | Is a training scenario (`SCENARIO_TRAINING_MODE`) reachable from the menu? | open | S08 | Inspect the main-menu code. Play the game. |
| Q2.8 | Retail `.SAV` binary layout (byte-exact, ADR-003 (c) accepted). | in progress | S12 | **Phase 3 done:** primitives, header, 20-section map, 6 sections typed, byte-identical round-trip spike on 3 samples (R3.j). **Phase 4:** sections 6, 8, 12 validated as arrays (9 of 20). **Phase 4B:** 13 of 20 sections schema-validated (units, items, nations, facilities added), 93–95% of each sample's bytes; see R3.j and S12 §3.5. |
| Q2.9 | Character encoding of `.sce`, `Player.dat`, saves. | in progress | S04 | **Resolved for DBF [C]:** identifier columns are ASCII in all 221 tables; display columns are Windows-1252 (spike `dbf`). Remaining: decode `.sce` (146 high bytes) and the save/profile name fields with the Phase 4 tokenizers. |
| Q2.11 | Integration details: character-movement integration (acceleration, turn rates, slope handling); collision and path-finding algorithms (`pathsp`, `spindex`, `blkarrb`); projectile ballistics integration using the `{THROWI}` parameters. | in progress (narrowed) | S07 / S09 | Phase 4 code reading plus trajectory measurements. **Phase 4B:** path search resolved structurally (A* over `.pfd` polygons, generation-stamped visits, goal-first routes; S07 §3.2). Movement integration (acceleration, turn rates, slopes, projectile flight) still open. **Wrap-up:** unit speed fields, projectile families (`THROWI`) and the ballistic launch solver `0x496D40` decoded (46.1 units/m, g = 9.81·`GL`, lob retry +0.2 s; S07 §4.1). Character movement integrator still open (RT4.6). |
| Q2.12 | Units/semantics of ambiguous `GAMEPLAY.RES` keys. | **in progress** | S03 / S09 | **Resolved [C]:** `COM_LIM`/`COM_TIME`/`COM_CONS`/`HATK_MP` are dead (never read); every key's in-memory type is known (S09 §1). Still open: `CLB_IDLE`, `CHAINPRO`, `JUMP*` units; `INVC_DUR` semantics (user `0x501190`); `BLOCKANG` full vs. half angle (users `0x5048B0`, `0x5051E0`); `LD_FM_DT`. **Phase 4B:** `BLOCKANG` = ±70° half-angle; `INVC_DUR` = invincibility timer on knock-down; `CLB_IDLE` = after-climb idle vs game clock (unit [H]); `CHAINPRO` = combo window 0.2 × duration ÷ level; `EGATK_HP` dead (S09 §3.4). |
| Q2.13 | World coordinate conventions: direction of 0° heading, rotation sense, handedness, projection setup. (Already known: Z-up, degrees in data, `D3DMATRIX` row-vector convention [S].) | **mostly resolved [C]** (Phase 5 follow-up) | S02 / S07 | Trace view/projection setup in `en3d`. Place a test unit with known `HD` via a script and observe its facing. **Resolved:** LH perspective, row vectors, near 4 / far 4096 in missions, heading 0° = +X increasing toward +Y (from `.por`), camera basis forward = +X (doc 06 §2a). Open: FOV default and up-axis sign (RT5.4). |
| Q2.14 | Where does walkability/collision data live? | **mostly resolved [S] (Phase 3B)** | S07 | **`.pfd` = path-finding data** (navigation polygons with vertex-index lists and portal edges, corrected in Phase 4B, + a 64-unit lookup grid; all 38 files validated). Terrain comes from `.gri` (terrain grid; `.PLN` is a cache). Remaining: the S5 grid mismatch (220 vs 196) and the polygon/edge field semantics (Q3.17). |
| Q2.15 | Mouse look: does the original really round to whole degrees per frame (claim taken from the fan patch)? RTS-mode mouse selection and command mechanics (click/box select, orders). | open | S03 | Trace the mouse → camera path in the input module. Observe slow mouse movement with the patch's `SmoothMouse=0`. **Phase 8:** the fan patch's own notes (`SmoothMouse`) state the original rounds per-frame mouse movement to whole degrees; verify without the patch (doc 09 §5). |
| Q2.16 | UI coordinate space: `INT8X6\` (suggesting 800×600) vs. the 1024×768 layout globals. Is any screen authored for 800×600 and scaled? | **resolved [C]/[S]** | S11 | Check the `INTERFAC.SET` layout coordinates. Check the screens at 1024×768 without the patch. **Phase 4B:** `INTERFAC.SET` has paired `MENU800`/`MENU1024`, `LD800BG`/`LD1024BG`, `LD800CP`/`LD1024CP` tables. Whether any code path still selects the 800 set is open (S11 §4). **Resolved:** `MENU800` is never loaded; `LD800*` only when the width is 800, which the device never allows (S11 §7). |
| Q2.17 | Animation details: `Resource\animscr.res` event timing; how the upper/lower body split masks bones; weapon/shield/horse attachment sockets; root motion vs. code-driven movement. | **mostly resolved [C]/[S]** | S05 | Phase 3 format work on `.AM*`/`animscr.res`, then Phase 5 runtime. **Phase 5:** `UPPERFILE`/`UPPERNAME` = clip file + clip name (not a body mask); `BLEND_TIME` = cross-fade in ms; `animscr.res` = hit windows/cones; attachments by bone name; no root motion (S05 §3c). Open: mount socket, layering [H]. |
| Q2.18 | How is scenario-script VM state (variables, stage, timers, mid-`WAIT{}` position) serialized in saves? | **resolved [C]/[S]** (Phase 4B wrap-up) | S12 / S08 | Diff saves taken before and after script events. Read the VM save routine. **Q2.18 (Phase 4B wrap-up) [C] storage / [S] consequence:** all 20 `.SAV` writers are mapped, and none serialises the script-VM object (AST, `INT` variables, `WAIT` position). Script-visible persistent state lives in built-in-backed fields that *are* saved in section 4: the scenario stage (battle `+0x1C5`, `0x65AA20`) and the scenario bit flags (battle `+0x1B5`/`+0x1BD`, `0x472000`/`0x4722A0`), or the per-step 0x1B2-byte records (`0x483B90`, at `+0x19A`/`+0x18A`/`+0x192`). The `pause_script` deadline (`0xA6A254`) is **not** saved. Consequence for the Go VM: after load, the script is re-parsed and starts fresh, re-deriving its position from stage and flags. Whether `init{}` re-runs after load is to be confirmed in RT4.4. |
| Q2.19 | Exact stat effects of consumables and gems (alexandrite, citrine, diamond, quartz, malachite, empire, dragon, gryphon …). | **mostly resolved [C]/[S]** (Phase 4B wrap-up) | S06 | Phase 4B: parse `.pro` files and item tables. Verify in game. **Phase 4B:** `item.res` data plus the effect table `0x4A45F0` and the combine rules `0x497E10` (value = V + (level − MinLevel)·I; add / compound / diminishing / max / multiply per effect; S06 §3.1). Potions: Red = HP, Blue = EP, All = both. Remaining: Green/Yellow potions, the ring requirement check, MORALE_DROP. |

### Resolved in Phase 2 review
| ID | Question | Resolution |
|----|----------|------------|
| Q2.10 | Does campaign map/script "S8" exist? | **Resolved [C]/[S].** No `scenario8` map, `S8L1` script or `scenario8.res` exists. "S8" occurs only in UI art (`S8L1–4.dds`, `keyS8_*` icons) and the `S8_SCR` string, which are named by **campaign step**. Step 8 runs on world map S6 with script `S6L1`. (doc 03 §12) |
| R2.a | `.gri`/`.stg` grid: per sector or stage-wide? | **Resolved [C].** Stage-wide: S1/S7 have 256×256 cells of **64 units = 2 × `BODY_R`**. (The S5 anomaly is tracked as Q2.14.) |
| R2.b | UI layout resolution in the original. | **Resolved [C].** 1024×768 (layout globals at `0xA016A4`/`A8`, rects at `0xA016B8`/`D0`). The `INT8X6` naming question is tracked as Q2.16. |
| R2.c | Text encoding of dialogue files. | **Resolved [C].** `*EX.res` is Windows-1252. The other files are tracked as Q2.9. |

## Phase 3 — File formats

| ID | Question | Status | Target | Suggested resolution |
|----|----------|--------|--------|----------------------|
| Q3.1 | Texture search order between `TEXTURE\`, `TEXTUREL\`, `TEXTUREH\` (only `texture\` is shipped) and how the quality setting selects it. | **resolved [C]** (Phase 5) | S04 / S02 | Read `en3d\texdir` (`0x604110`, `0x608E10`). **Resolved:** `0x608E10` search order by quality `0xA5804A`: low L,T,H; medium T,L,H; high H,T,L. Only `TEXTURE\` ships (doc 06 §6). |
| Q3.2 | `SOUND.WF_RANDMAX` random variants: how are the variant entries named inside `WAVE.RES`? | **mostly resolved [C] data** | S10 | Cross-reference `WAVE_FILE` values against the bank entry names (Phase 4 spike). **Phase 4B:** 502 of 505 rows have `WF_RANDMAX` 1. In the 3 multi-variant rows the variants are named by **incrementing the trailing number** of `WAVE_FILE` (`HITMACEMAN5` → 5…8, `64-SWORDHITHEAVYARMOR2` → 2…6). `HIT_MACE` claims 12 variants but only `CLOTHANDMETAL1…4` exist (data bug; engine behaviour on a missing variant [?]). The selecting code was not located. |
| Q3.3 | `.AM2` effect-trailer variants (6 files: `Joan_AAAA`, `watersplash` with timed float pairs; `LC_g3_door`, `nd_door`, `paris_watergate`, `bur_heavy_inf_capt#2` shorter). **Key streams are resolved (R3.f).** | open (narrowed, low) | S05 | Read the AM2 loader's trailer branch in `en3d\animdef`. |
| Q3.4 | `.MDA`, `.MA`, `.AMT`, `.NOD` layouts (headers only so far). | open | S05 | Find their loaders (`morph.cpp`, node/texture-animation code). Validate with spikes. |
| Q3.5 | `.map` marker records (minimap/places). **`.PLN`, `.gri`, `.pfd` resolved in Phase 3B (R3.g).** | open (deferred, secondary) | S07 / S11 | Read the marker loader when doing the minimap (S11). |
| Q3.6 | Font-atlas binding for fonts without a same-named DDS (Goudy/Times families); `I_CURSOR.RES`, `pal_std.res` header, `.TXR` semantics. **`.fin` grammar resolved (R3.h).** | **resolved [C]** | S11 / S04 | Trace `font2d` users (texture name passed with the font). Read `ilib\mousecr`, `ilib\txtres`. **Resolved:** grid fonts (cell sizes in `0x4D6FE0`) vs `.fin` proportional fonts; glyph record decoded and validated (S11 §7, spike `font`). `I_CURSOR.RES`/`pal_std.res`/`.TXR` remain minor. |
| Q3.7 | Are RES13/RES38 entry-name lookups case-sensitive? | in progress (M4) | S04 | Read `ilib\resx`/`reslx` comparison calls. `internal/format/res` exposes both exact (`Entry`) and ASCII case-insensitive (`EntryFold`) lookup; `internal/resources` catalogues normalize codes case-insensitively. |
| Q3.8 | Auto-save naming: `_AUTO%03d.SAV` (string in code) vs the observed `MissionN-AutoSave.SAV`. | open | S12 | Read the callers of `0x478180`. |
| Q3.9 | Remaining `.SAV` header fields: the bytes `09`/`0C`, the `0x223A26` stamp, the trailing byte. **Resolved [C]:** FILETIME #1 = save time UTC, FILETIME #2 = the same in local time. **[S]:** the float is in-game time of day in minutes; the trailing u32 is the mission number (runtime observation RT3.1). | in progress | S12 | Read the loader's header checks (`0x478520`). User protocol RT3.3 (two saves ≈10 s apart, plus a save in another mission). |
| Q3.10 | Inventory/container grid dimensions and cell sizes (not stored in files). Needed to tokenise `Player.dat` and inventory sections. | **resolved [C]** (Phase 4B) | S12 / S06 | Find container construction per type (item module). **Resolved:** constructor `0x457290` literals (rows, cellSize, cols) = (1,4,1), (1,6,8), (1,6,4) for the three equipment containers; exact consumption of all saves (S12 §3.5). |
| Q3.11 | Which stale-pointer and garbage bytes in saved structs the loader ignores (so Go can write deterministic values). | open | S12 | Per-field review of the loaders. Load test with zeroed fields in the original game. |
| Q3.12 | Usage of mesh variants `#S` / `#V` / `!…_H` / `!…_M` (LOD, RTS view, portraits?). | open | S05 | Trace `MODEL`/`ANIMATE` table usage and file-name construction. |
| Q3.13 | `DynArrayB` free-slot reuse order (LIFO/FIFO), which byte-exact saves need after objects are created and destroyed. | **resolved [C]** (Phase 6) | S01 / S12 | Read `ilib\dynarrb` add/delete. Verify with a save diff after deleting and adding units. **Resolved:** LIFO. Delete (`0x5858C0`) pushes the recno and zeroes the slot; add (`0x5857A0`) pops the last-freed recno, else appends. Free-list entries are 8 bytes: `{i32 recno, u32 0xEEEEEEEE}` (the second dword is the memory manager's poison fill, never written, so it is deterministic) (S01 §2). |
| Q3.14 | Terrain-cache flag `0xA0B6AC` (when is `.PLN` preferred) and the probed `m`+`.PFD` variant file. | open (low) | S07 | Find the writers of `0xA0B6AC`; check the file-name construction in `0x4F2F80`. |
| Q3.15 | Stereo sounds and 3D: all 234 stereo `WAVE.RES` entries are `RTS_*` barks, and voice banks are stereo. OpenAL does not spatialise stereo. Do any stereo sounds carry meaningful `MIN_DIST`/`MAX_DIST`/`ROLLOFF`, or does the game downmix or use DirectSound 2D for them? | **resolved [C] data** | S10 | Cross-reference `SOUND.WAVE_FILE` with channel counts (Phase 4 spike). Listen for distance attenuation on RTS barks in game. **Phase 4B:** all 234 `SOUND` rows whose data is stereo use `MIN_DIST` 10000 / `MAX_DIST` 15000, i.e. effectively un-attenuated 2D playback. All positional profiles (100/1500, 100/5000, …) use mono data. **Rule for Go: stereo → 2D source, mono → 3D source.** No downmix is needed (S10 §3). |
| Q3.16 | Meaning of the 16 per-vertex byte planes in `.gri` (height encoding? texture indices/weights? flags; plane 0 is binary). | **resolved [C]/[S]** (Phase 4B) | S07 / S02 | Read the terrain builder `0x55B720` and the per-cell 0x54-byte records. Compare against the S1/S3 `.PLN` caches. **Resolved:** column-major; height = `int16(p8<<8|p7)` (exact against 125,513 `.PLN` vertices); p0 cell/hole flag; p1–3 RGB; p9 sector number; p11/p13 texture indices; p4 blend weight [H]; p10 [?] (S07 §2). |
| Q3.17 | `.pfd` record semantics: points (f32×3), polygons (8 ints + neighbour list), edges (4 ints), lookup-grid values. | **mostly resolved [C]/[S]** (Phase 4B) | S07 / S09 | Read `0x670980` consumers (`uti3d\pathsp`, `spindex`). **Phase 4B:** the polygon list holds vertex point indices (not neighbours); edges are polygon portals; polygons with average edge length < 170 are "narrow" (blocked for units with radius); A* over polygons (S07 §3). Remaining: the 6 polygon ints, the class key `+0x66`, the lookup-grid values. |
| Q3.18 | `S3L1_2.PLN` does not follow `S3L1_2.gri` heights (227 grid-aligned vertices, all different; mostly non-grid mesh), while `S1L1`/`S3L1_1` caches match exactly. Stale cache, different source, or a non-grid sector builder? Note: the game rewrites `.PLN` at run time. | open (low) | S07 | Delete-and-regenerate test in a **scratch copy** of the install; compare the regenerated file. |

### Resolved in Phase 3
| ID | Question | Resolution |
|----|----------|------------|
| R3.a | What is the `0xB05` "version code" checked for `CONFIG.DAT` (Q1.4, part)? | **Resolved [C].** `0x587F30` is `GetFileSize`. The loader accepts `CONFIG.DAT` only if it is exactly 2,821 (`0xB05`) bytes. |
| R3.b | Container formats of the `.res`/`.set` files. | **Resolved [C].** RES13 (`u16` count, 9-byte names) and RES38 (`u32` count, 34-byte names), count+1 offsets with a sentinel at EOF; validated on all 34 containers. |
| R3.c | Mesh, skinned-mesh and skeleton formats (`.SMO`, `.AM1`, `.AM3`). | **Resolved [C].** Grammars validated on 1,228 / 588 / 944 files (doc 04 §6). |
| R3.d | Is `.gri` the collision grid (doc 03 §10, Phase 2)? | **Resolved [C] (Phase 3B, supersedes the Phase 3 "grass" note).** `.gri` is the **terrain grid** (header, sector names, terrain textures, 16 RLE byte planes per vertex); terrain geometry is built from it. `.PLN` is an optional cache, and walkability is in `.pfd` (Q2.14). |
| R3.e | Are identifier keys ASCII (doc 02 §9.2)? | **Resolved [C].** All 2,590 non-display columns of all 221 DBF tables (codes, file and path names, numbers) are pure ASCII. Only the display columns `NAME`, `ADJECTIVE`, `DES`, `DESC`, `KEY_ACTION`, `STRING` may contain Windows-1252. |
| R3.f | `.AM2` key-stream layout (Q3.3 main part). | **Resolved [C].** One track per bone: `i32 nKeys` + keys of `f32 timeMs` + row-major 3×4 affine matrix (52 B). All 357 files; times are monotonic; keys include scale/shear. |
| R3.g | `.PLN`, `.gri`, `.pfd` payloads (Q3.5 main part). | **Resolved [C] grammar.** `.PLN`: chunked sector meshes (`PMAT/PVTX/PTRI/PSTP/PEX1/PEX2/PEND`), 354 sectors exact. `.gri`: header + 16 RLE planes, 32 files exact. `.pfd`: navigation data, 38 files exact. |
| R3.h | `.fin` glyph table and bitmap (Q3.6 main part). | **Resolved [C].** Name, first/last char, 4 metrics, a u32, then 7 × u16 per glyph; no bitmap (the atlas is a DDS in `int8x6\`). All 19 files exact. |
| R3.i | `.SMO`/`.AM1` vertex field order and index ranges. | **Resolved [C]** by invariants: all 843,923 `.SMO` normals unit length; `.AM1` weights sum to 1; all bone, strip and texture indices in range; 416 `0xCDCDCDCD` exporter-garbage normals identified. |
| R3.j | Owners of all 20 `.SAV` sections. | **Resolved [C]/[S]** (S12 §3.1): 13 matched by name in the engine's init log, 7 inferred. |

## Phase 4 — Gameplay

| ID | Question | Status | Target | Suggested resolution |
|----|----------|--------|--------|----------------------|
| Q4.1 | Ranged/siege/explosive damage term order in `0x509E90` (fall-off, `AMREXDEF`, `SIE_UDAM`). | **resolved [C]** | S09 | Read `0x509E90`. Check against RT4.1 measurements with arrows and cannon. **Resolved (Phase 4B):** S09 §3.3. |
| Q4.2 | Combat helper factors: `0x510750` (action/combo), `0x510E80` (hit direction/block), `0x509D40` (combo multiplier), instant-kill upgrade index `0x14`. | **resolved [C]** | S09 | Read the helpers. Cross-check with the action tables' `DAMAGE` column. **Resolved (Phase 4B):** S09 §3.2 steps 3, 5 and 6. |
| Q4.3 | Meaning of the built-in table's `argClass` (1 for 395 entries, 2 for 8, 3 for 4). | open | S08 | List the 12 non-1 entries and compare their call sites. |
| Q4.4 | Where the `ACTION` verbs (`give_task`, `give_order`, …) and order names are resolved. | open | S08 | Search for the `give_task` string users. |
| Q4.5 | Full field map of the 0x432-byte unit record. | in progress | S06 / S12 | Diff unit records across the 3 saves (same units, different times). Read the unit methods. **Phase 4B:** position `+0x0E/+0x12`, heading `+0x1E`, timestamps, HP/energy, defense `+0x159`, XP `+0x126`, action `+0x215` and more (S06 §2). Joan did not move between the sample saves; needs **RT4.6**. |
| Q4.6 | What consumes or regenerates RTS command points, given that the consumption constants are dead. | **mostly resolved [C]** | S03 | Trace the users of `MAX_COM` (`0x456960`). Observe the command bar in RTS mode (RT4.5). **Phase 4B:** command points are controller `+0x08` (`0xA5B9F0`), refilled to `MAX_COM` at mission init (`0x456960`), **increased 1:1 by the main character's XP gains** (`0x5229A0`, capped at `MAX_COM`, not in controller mode 4), and carried in the profile (`+0x40`). The spending path is not a direct write: RT4.5. |
| Q4.7 | Identity of script operator token −0x2E (priority 6, CRT call `0x7B2719`; `^`/power or `%`?). | open (low) | S08 | Read the lexer's operator table. Unused by shipped scripts. |
| Q4.8 | UI popup stacking and modal rules (which interfaces pause the world, nesting, Esc handling). | open | S11 | Read the interface manager and deferred popup requests (Phase 5 alongside drawing). |
| Q4.9 | Screen coordinates of UI elements (not in `INTERFAC.SET`; in code, laid out for 1024×768). | open | S11 | Phase 5: extract from the interface draw routines. |
| Q4.10 | Per-task AI decision rules inside the task handlers (`0x534090`, `0x534880`, …). | in progress | S09 | Read the handlers of the most-used tasks first (`give_task` usage counts, S08 §2). **Phase 4B:** general (`0x534090`), attack (`0x535C20`) and group (`0x534880`) handlers done. Open: type-specific/RTS/`RETREAT`/`FLEE` handlers, `SHIFT` direction codes, `get_unit_range` kinds, AI cadence. |

### Resolved in Phase 4
| ID | Question | Resolution |
|----|----------|------------|
| R4.a | How are `GAMEPLAY.RES` values typed in memory? | **Resolved [C].** `atoi` vs `atof` per key (S09 §1): `STR_DAM`→3, `DEX_DAM`→1, `DEF_RAT`→0 (truncated). |
| R4.b | Task names → ids. | **Resolved [C].** `0x4E4610` (S09 §4). |
| R4.c | Scenario-script grammar. | **Resolved [C].** Validated on all 35 `.sce` and 18 `unitAI.res` scripts (S08 §2). |
| R4.d | Ranged damage order (Q4.1) and combat helpers (Q4.2). | **Resolved [C].** S09 §3.2–3.3. |
| R4.e | Script expression precedence, associativity and short-circuiting. | **Resolved [C].** C-like priorities, left-associative; `&&` short-circuits inside expressions, `||` never; condition-level split evaluates both sides (S08 §2.1). |
| R4.f | Container dimensions (Q3.10). | **Resolved [C].** S12 §3.5. |


## Phase 5 — Rendering

| ID | Question | Status | Target | Suggested resolution |
|----|----------|--------|--------|----------------------|
| Q5.1 | How light/scatter stages blend over time (linear over `Duration`? smoothstep? hard switch?). | **resolved [C]** | S02 | Read `lightsys.cpp` (`0x4A5970`…); or screenshots at stage boundaries. **Resolved:** hard switch. The last stage with StartTime ≤ now is copied wholesale (`0x4A5630` → `0x42E160`); no interpolation (doc 06 §5). |
| Q5.2 | Water rendering technique (scrolling layers vs reflection into the 512×256 target with the clip-plane shaders). | **resolved [C]/[S]** | S02 | Capture a frame (PIX-style) in a scratch install, or read the "render plane (water)" path. Best settled by a frame capture of the original in a scratch install (Phase 8 parity tooling). **Resolved:** option `0xA58055` 0 static `waterpool` / 1 env-map / 2 real-time planar reflection (1024² RT + 1024² depth, clip shaders); `0xA58056` EMBM bump water (V8U8 256²) (doc 06 §6). |
| Q5.3 | Shadow volumes: z-pass or z-fail; light direction (sun stage vs fixed); which actors cast. | **resolved [C]** | S02 | Read "create/render shadow volume" users; check stencil ops. **Resolved:** z-pass. Front faces INCRSAT with cull CW, back faces DECRSAT with cull CCW, z-bias 1, then a 50%-alpha full-screen quad where stencil > ref (doc 06 §7). |
| Q5.4 | Texture-stage setup per plane type (terrain layer combine, alpha test/blend states). | open | S02 / S07 | Read `plane set stage / apply stage` and the render-state cache. Best settled by a frame capture of the original in a scratch install (Phase 8 parity tooling). |
| Q5.5 | Which NVLink fragment lists are linked per material permutation. | **resolved [C]** | S02 | Read the link calls into `nvlinker.dll` (or log at run time). **Resolved:** `0x618E40` builds the fragment list from shader kind, flags, light counts and types (doc 06 §4). |
| Q5.6 | Hardware skinning bone-palette size per batch. | **mostly resolved [C]/[H]** | S05 | Read the hardware-skin submit path / constant upload. **Resolved:** c(17+3b), 4×3 matrices, chunks of 24; vs_1_1 limit 26 bones; 92 models exceed it, so their fallback is [H] (S05 §3b). |

### Resolved in Phase 5
| ID | Question | Resolution |
|----|----------|------------|
| R5.a | Device and presentation model. | **Resolved [C].** Fullscreen 1024×768 only, no vsync, 1 back buffer, auto depth-stencil, HW/mixed/SW vertex processing with the `*.SYS` marker overrides (S02 §2). |
| R5.b | Shader technology. | **Resolved [C].** NVLink vertex-shader fragments (`.nvo`) + `ps.1.0` clip-plane pixel shaders (doc 06 §4, §7). |
| R5.c | Lighting/atmosphere data. | **Resolved [C].** `.day` schedules → `common.lgt` (directional + ambient) and `common.sca` (scattering) stages; validated by spike `render`. |
