# UI and game-flow audit: original vs Go port

Date 2026-12-10. Read-only audit; no code changed. Evidence tags: [C] read from decompiled code this session or in a cited report, [S] strong inference, [H] guess, [?] unknown. Addresses are in `joan.exe`. Data-dependent facts (movie resolution, `MAINMENU` label text) could not be checked because `JOA_DATA_DIR` is not set on this machine.

## 0. Verdict

The user is right on both counts. The Go binary `cmd/game` boots, requests Mode 14, and skips straight to a mode 3 that only clears the window. Everything built in M11 is an **in-mission** UI that is reachable only through `-play -mission N` (a developer preview path), never through a front end.

Why the initial movies cannot play (all four are independently true):

1. **No movie player exists.** `github.com/gen2brain/mpeg` is in `go.mod` but is imported only by `cmd/joa-import/main.go` (verification of converted files). No file under `internal/` or `cmd/game` imports it. There is no video texture path, no frame-timing code and no movie-audio path (`docs/subsystems/S10-audio.md:124`: "Movies (Mode 14, the media stream player) are not implemented").
2. **Mode 14 is a stub that leaves at once.** `internal/engine/engine.go:216-221` registers `ModeMovies` with an `OnEnter` that logs "no converted media player in M1; skipping to main menu" and calls `Modes.Request(ModeMainMenu)`. It has no state machine, no render, no input handler. The boot request is correct: `Engine.New` asks for `ModeMovies` (`engine.go:193`), as the original does (`0x42CA90` -> setter(14)).
3. **Mode 3 is a blank clear.** `engine.go:222-231` registers `ModeMainMenu` with a log line ("UI lands in M9") and a `Clear`. Under `-stage` / `-play`, `stage_preview.go:302` replaces it with the 3D preview. `ModeReturnToMenu` (1), `ModeScenarioLoad` (12), `ModeNextMissionHop` (13), `ModeCredits` (15) and `ModeMission` (9) have no registered handler at all (grep for `Register(` finds only 14, 3 and the preview override). Mode 12 is never entered, so a scenario load screen cannot appear.
4. **The cache question is secondary but real.** The movie file would be `movie/<name>.mpg` in the per-user media cache, and `vfs` does mount the cache as a layer (`vfs.go:116`, `LayerMediaCache`). Nothing in the repo tells us whether the user ran `joa-import -dry-run=false` on `MOVIE\*.WMV`; `Boot` only logs a notice when the cache directory is missing (`boot.go:131`). Even with a perfect cache there is no consumer. The importer itself is complete (`ffmpegVideoArgs`, `verifyMPEGPS`, `media.ConvertedRelPath` maps `.wmv` to `.mpg`).

## 1. Original boot and mode flow

### 1.1 Mode table [C: g2-engine.md "Per-mode handler table", `FACTS.md:61-64`]

| Mode | Role | Enter / exit | Render | Input | Update |
|---|---|---|---|---|---|
| 0 | boot value | none | none | none | none |
| 14 | **logo / intro movies** | `0x6D61D0` / `0x6D6230` | `0x47BEF0` -> `0x6D5AE0` | `0x47BF40` -> `0x6D6130` (skip) | `0x6D6370` (state machine) |
| 1 | one-frame hop | none | empty | `0x47B7C0` -> setter(3) | none |
| 3 | **main menu** | none | `0x47B830` | `0x405231` | `0x70ACB0`, `0x751750`, `0x73DB40`, `0x6E5280` |
| 12 | **scenario loading screen** | `0x755E30` / `0x756190` | `0x756430` | `0x47BD40` -> `0x75F180` | none |
| 9 | **in mission** | none | `0x44C800` | `0x40774D` | huge mission block |
| 13 | next-mission hop | `0x755840` / `0x755860` | empty | `0x47BE30` -> `0x755D80` (loads mission+1, setter(12)) | none |
| 15 | **credits** | `0x6B56B0` / `0x6B5880` | `0x47BFD0` | `0x408DD2` | `0x6B5900` |
| 2, 11 | dead (debug sample world; skip-to-mission stub) | | | | |
| 4-8, 10 | unused | | | | |

Transitions [C]: boot -> 14 -> 1 -> 3; 3 -> 12 (new game `0x70ACB0`, load `0x751750` immediate) or 15 (credits); 12 -> 9 (`0x75F180` state 8); 9 -> 3 (end fade `0x6E4A20`, or `0x70D670`), 9 -> 12 (restart), 9 -> 13 -> 12 (next mission, immediate switch), 9 -> 15 (ending states `END_GOOD_7` / `END_BAD_7` via `0x6CE450`); 15 -> 3.

### 1.2 Mode 14 in detail [C, new this session; extends g2 and i7#7]

Object at `this`: `+8` state byte, `+9` flag, `+0xB` timestamp, `+10` active flag.

- Enter `0x6D61D0`: state = 0, active = 1, then `0x6D62A0` loads the **static texture "TREVOR"** (`0x6099C0("TREVOR",1,0)`). Exit `0x6D6230` stops any movie (`0x686160`), frees the texture and restores music volume `DAT_00A57FF2` (`0x59B150`).
- Update `0x6D6370` state machine (states advance in a `while state < 4` loop; 4 or more calls `setter(1)`, i.e. leave to mode 1 -> 3):
  - state 1: if no movie is playing (`DAT_00A5D2F0 == 0`) and `MOVIE\ENLIGHT.WMV` exists (`0x590B80` = `FindFirstFileA`), start it with `0x684650(path, DAT_00A5CF9C)`, set music volume to 0x4D, return. A missing file falls through (timestamp stored, state advances).
  - state 2: wait until 4001 ms (`DAT_00A500B2 - +0xB < 0xFA1`) on the game clock.
  - state 3: same as state 1 for `MOVIE\INTRO.WMV` (table stride 0x20: `ENLIGHT` at `0x9DE0EC`, `TREVOR` at `0x9DE10C`, `INTRO` at `0x9DE12C`; index = state - 1).
- Render `0x6D5AE0`:
  - states 1 and 3 with a movie playing: `0x685A80(elapsed ms)` pumps the decoder and returns a status. On 2 or 4 the frame is blitted **centered** at `((W - w)/2, (H - h)/2)` via `0x6332B0` (layer 10, white tint) with black bars (`0x632A70` fills of the margins). Otherwise a full-screen black fill. When the status is 3 or 4 (end of stream) the player is stopped, state++ and the timestamp is stored.
  - state 2: black full-screen plus the **TREVOR logo texture at (0x100, 0x140) = (256, 320), alpha ramp 0..255 over 2000 ms** (`alpha = min(255, (now - t0) * 255 / 2000)`), shown for the 4 s state.
- Skip input `0x6D6130`: any key (`DAT_00A51D5E != 0`), or `0x594700(2)` (a mouse button [S]), or `DAT_00A51D1D != 0` stops the current movie and advances the state (state 2 is skipped straight to 3 during the key press). So Esc/any key skips ENLIGHT and the TREVOR card goes by; a second press skips INTRO.
- Net sequence: **ENLIGHT.WMV -> black + TREVOR logo fade (4 s) -> INTRO.WMV -> main menu.** `MOVIE\TREVOR.WMV` is a table slot that the state machine never reaches (state 2 draws the texture instead); treat it as unused unless the install ships it and a Ghidra check finds another reader (xrefs on `0x9DE10C` are empty).
- Audio: movies play their own sound through WMF (`i7-audio.md` section 7; FACTS:541). `0x684650` also pauses/handles the music stream (`0x59F680`, `0x59FD20`, `0x59F4B0`: the OpenAL stream used for the movie's decoded audio is the same helper family as music). Music volume is forced to 77 for the movie and restored on exit.
- Other movie use: `WW_CAP.WMV` is a **debug capture** (hotkey VK 0x6D in `0x52F930`, `uti3d\videocap.cpp`), not content. There are **no outro or ending movies**: only three `MOVIE\` strings exist in the binary (`dq.py s 'movie|\.wmv'`), all read by `0x6D6370`. Endings and credits are interfaces (section 2).
- API: `wmvcore.dll` `WMCreateSyncReader` (`0x684650`, error text in `0x686350`); decoded frames go to a texture that `0x6D5AE0` draws. Not DirectShow, Bink or MPEG.

### 1.3 Main menu (mode 3) [C: g8-ui.md "Main menu", FACTS:471, plus `0x70ACB0`/`0x70A370` read this session]

- Render `0x47B830` draws: `0x628DF0(7)` (main-menu widget group), `0x6E5140(1)`, `0x6E47B0`, `0x6E8C10`, `0x6B5E60`, `0x6CE450` (letterbox masks), cursor. Atlas table `MAINMENU` (`MENU1024` sprites: `alab_s/l/r`, `gold_l/r`, `lea_l/r`, `sphere`, `stripe`, `logo_bar`, two title sprites). Resources: `INTERFAC.SET` tables, `t_interf.txr` section `MAINMENU`, sounds `MENU_SLIDE_IN`, `BUTTON_SLIDE_MANY`.
- Behaviour (`0x70ACB0` state machine, 1000 ms intro delay, slide-in at 3500 px/s, decor slides 705 / 1000 / 1280 / 7680 px/s):
  - **Main group, five buttons** (rows 1, 2, 3, 11, 4; y 224/300/376/452/528, h 72): flags `+0x3414` new game (opens the sub-menu), `+0x3415` **Load** (`0x74DA40(0,0)`, the save/load page at main-menu layout without the mission-mode -48 shift), `+0x3416` **Options** (`0x73C9D0(0)`), `+0x3417` **Credits** (slides out, `0x70D670`, `setter(15)`), `+0x3418` **Quit** (`0x6E4C00(1)` quit confirm). Flag-to-row pairing and the label text are [S]/[?].
  - **Sub-menu after New Game, rows 5..9** (y 224/276/.../432, h 48): four difficulty entries (flags `+0x3419..0x341C` write `DAT_00A57FC2 = 0..3`, the difficulty table index of FACTS:321, CONFIG +0x0A) and a back entry (`+0x341D`) [S]. Choosing one runs `0x70D670` (slide out), `0x4C9F00`, `0x4C9CD0(0)` (reset carry-over / profile), `0x596DB0(2)`, `DAT_00A58F95 = 0`, **`0x41CC80(1,1,0)` (load mission 1 scripts) and `setter(12)`**.
  - There is **no Continue entry, no character/campaign select and no name entry** in this function [S]; the nation and hero are fixed by mission 1's script (`set_main_character`). Esc handler `0x70A370` backs out of the sub-menu or exits it.
- Quick save (F5) / quick load (F6) are in-mission hotkeys (`0x42E1A0`).

### 1.4 Loading screen (mode 12) [C: FACTS:63, g2]

Enter `0x755E30` loads `SL_BG1`, `SL_COM` and one of eight per-mission pictures (`DAT_00A58FA7`, or the save record `+0x19A` for a loaded game). Render `0x756430` draws the picture at (0, 0xC2), layer 5, with the sprite named at `0x9DF87C` per mission 1..8. The state machine `0x75F180` (object `0xA58F90`): state 4 waits at least 5000 ms when load kind is 2 (transition), state 5 runs the loader (`0x41C810` new mission, `0x41EA60` load save), state 8 -> `setter(9)`. The same code is the only place that hides load latency: a loading screen is **required** to host `Load` and `Next Mission`.

### 1.5 Mission end, victory, defeat, between missions

- There is **no strategic map and no separate mission-selection screen**. Missions advance one at a time: new game -> mission 1 (via mode 12); NEXT MISSION from the victory/objective flow (`0x720CA0` kind 2 -> immediate mode 13 -> 12) loads mission+1. Mission selection exists only as the debug hotkey (key 0x74).
- Workshop, barracks, armory, buy and letter are **in-mission interfaces** opened by script/world interaction (pause-capable list in h5 1.3), not between-mission screens. Victory (`0x6E89A0` / `0x6E68F0`) -> debrief (objective_menu with "Mission De-brief") -> NEXT MISSION or menu. Defeat -> `game_over` (`0x6B6C10`, three 200x24 buttons at y = 480 / 520 / 560 relative to the 800x600 centered panel, glow sprite `GGLOW`). End of campaign -> `ending` (`0x6CE100`, draw `0x6CE450`) -> mode 15 credits (`0x6B4F30`) -> mode 3.

## 2. Feature and screen matrix

Status legend: done = drawn and behaviour wired into the running game; partial = drawn/wired only in the `-play` developer path or with gaps; model-only = coordinates/model/draw-list in `internal/ui` but no runtime consumer; missing = nothing in Go. Effort: S <= 1 day, M 2-4 days, L > 1 week. Impact: for "launch to mission 1 like the original".

| # | Feature | Original (addr, resources) | Go status | Effort | Impact |
|---|---|---|---|---|---|
| 1 | Mode 14 movie player (decode) | `0x684650`/`0x685A80`, WMF sync reader; `MOVIE\ENLIGHT.WMV`, `INTRO.WMV` | **missing** (importer done; decoder library vendored but unused) | M | critical |
| 2 | Mode 14 state machine, skip, TREVOR logo fade | `0x6D6370`, `0x6D6130`, `0x6D5AE0`; texture "TREVOR" | **missing** (stub that requests mode 3) | S (after 1) | critical |
| 3 | Mode 1 hop | `0x47B7C0` | partial (edge in `modeEdges`; handler absent, Go skips from 14 to 3 directly) | S | low |
| 4 | Main menu (mode 3) shell: decor, slide-in, 5 buttons | `0x709090`, `0x70ACB0`, `0x70D670`; `MAINMENU`, `MENU1024` | **missing** (coordinates in g8/S11 only; Go `ui/menu.go` is the *in-game* Esc menu) | M-L | critical |
| 5 | New-game sub-menu (4 difficulties + back) -> mission 1 | `0x70ACB0` lines for `+0x3419..341D`; `DAT_00A57FC2`, `0x41CC80` | **missing** (difficulty exists as config; no entry point except `-mission 1 -play`) | S (after 4, 8) | critical |
| 6 | Main-menu Load | `0x74DA40(0,0)` main-menu layout | partial: `ui/saveload.go` `NewSaveLoad(save, shift, backend)` and `engine/screens.go` backend exist, wired only in `-play` | S | high |
| 7 | Main-menu Options | `0x73C9D0(0)`; main-menu layout (no -48 shift) | partial: `ui/options.go` + config store wired only in `-play` | S | medium |
| 8 | Loading screen (mode 12) | `0x755E30`, `0x756430`, `0x75F180`; `SL_BG1`, `SL_COM`, 8 mission pictures | **missing** (mode never entered; mission start is `attachStagePreview` direct) | M | high |
| 9 | Credits (mode 15) | `0x6B56B0`..`0x6B5900`, `credits` ctor `0x6B4F30`, raw appendix only | **missing** | M | low |
| 10 | Quit confirm | `0x6E4C00(1)`, quit class `0x6E4650`, generic_popup `0x6D5120` | partial (in-game Quit-to-Windows confirm exists in `ui/menu.go`; main-menu variant not wired) | S | low |
| 11 | In-mission HUD, F1 card, inventory, log, dialog, wipe, brief/debrief, victory, buy, letter | `0x6F9B60`, `0x6F6280`, ... | partial/done in windowed `-play` (Q4.26) | - | - |
| 12 | In-game menu (Esc), options, save/load (in mission) | `0x6F43E0`, `0x73C9D0`, `0x74CB10` | done in `-play` | - | - |
| 13 | Restart / Next mission / Quit to menu actions | `0x720CA0`, modes 12/13/3 | partial (menu buttons exist, results go to `hudRuntime.menuResult` hooks; no mode transitions because modes 12/13/3 have no handlers) | M | high |
| 14 | game_over | `0x6B6C10`/`0x6B7160`; `GGLOW`, `MBUT_*` | **missing** (headless harness only checks LOSE) | M | high (defeat is a dead end) |
| 15 | ending interface | `0x6CE100`, `0x6CE450`, `END_GOOD_7/END_BAD_7` | **missing**, raw only | M | medium |
| 16 | intro interface (mode 14 class) | `0x6D5A70` ctor, `0x6D5AE0` draw | **missing** (row 2) | - | - |
| 17 | scenario_start / scenario_end | `0x75F580` (mode 11 stub), `0x755840` (mode 13 stub) | missing; both are near-empty stubs [C g2], so low value | S | low |
| 18 | upgrade, kill, help_box, military_balance, command_prompt, message_array, popup_window, generic_popup/short_message, unit_attribute detail, attack_combo right panel, critical attack | raw rows in h5 appendix | missing/model-only (Q4.13 "still raw") | M each | medium (in-mission polish) |
| 19 | workshop, armory, barrack | `0x6E8F40`, `0x6B9870`, `0x6BC530` | **model-only at best**: i2 3.6 coordinates; no `ui` file for them | L | medium-high for missions that open them |
| 20 | strategic command / RTS cursor layer | `0x734120..0x73A320` family; `ui/rtscmd.go` | partial (order cursor and selection readout only) | M | medium |
| 21 | Original software cursor | per-interface cursor | missing (RTS cursor only) | S | low |
| 22 | Media cache for movies | ADR-002, `joa-import`, `media.ConvertedRelPath`, `vfs.LayerMediaCache` | done (tooling); **cache population is a user step** | S (docs) | critical dependency |
| 23 | Movie audio path | WMF decoder -> OpenAL stream | missing; mixer has `PlayMusic(clip)` only for pre-uploaded clips | S-M | critical |
| 24 | Dynamic video texture / blit | `0x6332B0` at layer 10 | missing; `RenderDevice` has textures and dynamic meshes, `sprite2d`/`batch2d` exist; no streaming texture update API confirmed [?] | S-M | critical |

Counts of the ~28 interface classes (h5 section 0 class map plus main_menu/intro): done or wired = ingame_menu, option_menu, save_menu, objective_menu (brief/debrief), main_game, unit_attribute (F1), inventory, message_log, victory/vict, buy, letter, minimap, cut_scene (letterbox/wipe), generic dialog; missing = main_menu, intro, game_over, ending, credits, quit, quick_save, scenario_start/end, upgrade, kill, help_box, military_balance, barrack/workshop/armory, attack_combo panel, message_array, command_prompt, popup_window, generic_popup/short_message, remap_key.

## 3. Movies: what exists in Go and what is needed

Existing, per ADR-002 (`docs/07-go-architecture.md:25-33`, status "Accepted: option (a)"):

- `cmd/joa-import`: `ffmpeg -i in.wmv -f mpeg -c:v mpeg1video -pix_fmt yuv420p -bf 0 -q:v 3 -c:a mp2 -b:a 192k -ar 44100 out.mpg`, verified by opening with `gen2brain/mpeg` and decoding the first frame; manifest with SHA-256 freshness (`internal/resources/media.go`).
- VFS layer order override > media cache > install (`vfs.go`). A lookup of `movie\ENLIGHT.mpg` through the VFS would resolve to the cache. The engine passes `MediaCacheDir` (default per-user dir) at boot.
- ADR statement that without converted media "movies are skipped (mode 14 ends at once)". This is why the stub exists and why, even with a cache, nothing plays: the stub implements the *fallback* branch only.

Library choice (decision already made; no new library needed):

| Candidate | Status |
|---|---|
| `github.com/gen2brain/mpeg v0.7.0` (pure-Go port of `pl_mpeg`; MPEG-1 video + MP2 audio in program stream; API: `New(io.Reader)`, `Width/Height/Framerate/Samplerate/Channels`, `Decode(tick)`, `SetVideoCallback`/`SetAudioCallback`, `Done()`, `HasEnded()`, `Duration()`, `Time()`) | **chosen, in go.mod**, used only by `joa-import` |
| `jfreymuth/oggvorbis` | chosen for music; already used by `internal/engine/audio_runtime.go` |
| FFmpeg libs at run time (option b) | rejected in ADR-002 (licensing, build weight) |
| Windows Media Foundation (option c) | rejected as unnecessary |
| Other pure-Go MPEG decoders (`pl_mpeg`-style forks) | not needed |

Integration sketch (no new dependency):
- `mpeg.SetVideoCallback` delivers YUV/RGB frames; upload into one dynamic RGBA (or three-plane YUV) texture; draw centered with black margins at layer 10 using the existing 2D batch, as `0x6D5AE0` does. Drive `Decode(dt)` from the engine's game clock, since the original passes elapsed ms from `DAT_00A5D874` (first-frame timestamp).
- Audio: decode MP2 samples (`SetAudioCallback`, float32 or int16 per `AudioFormat`), push into an OpenAL stream. Mixer currently exposes `PlayMusic(ClipID, loop)` on pre-uploaded PCM, so either upload the whole decoded track at start (INTRO may be minutes: tens of MB) or add a queued-buffer stream method to `platform.Device`. Set music volume to 77 during the movie and restore (`0x59B150`).
- Sync: the original has no A/V sync code (decoder-internal); use the audio clock if streaming, otherwise wall clock.
- Missing file or missing media cache: fall through exactly like the original's `FindFirstFile` test (state advances), preserving the one-line `joa-import` notice. No other fallback is needed.

## 4. Prioritized plan

**Tranche 0 (S): resolve flow-shaped unknowns** (Ghidra questions in section 5; no code).

**Tranche 1: logos and intro movies (M)** - goal: launch shows ENLIGHT -> TREVOR -> INTRO and lands on mode 3.
1. `internal/media` (or `internal/video`): a `Player` wrapping `gen2brain/mpeg` (open from VFS, `Update(dtMS)`, `Frame()`, audio samples, `Done()`), with a unit test that decodes a synthetic fixture and the `joa-import` verification path reused.
2. Add a streaming texture update to the 2D renderer (or reuse a dynamic texture) and a queued PCM stream to the platform device/mixer.
3. Replace the mode 14 stub with a real state machine: states 0..3 as in `0x6D6370`, black + TREVOR fade (2000 ms ramp, 4001 ms hold, position (256, 320), texture from `INTERFAC.SET` or loose file once located), skip on any key / mouse button, music volume 77 and restore. Register mode 1 as a one-frame hop to 3.
4. Add a `-skip-movies` flag/config for tests and keep the missing-file fall-through. Document `joa-import` in the README-level docs because the cache is a user step.

**Tranche 2: front end that starts mission 1 (M-L)** - goal: Mode 3 menu -> New Game -> difficulty -> loading screen -> mission 1.
5. `ui/mainmenu.go` model + draw list from the g8 table (decor sprites, 5 buttons at the listed rects, slide-in at 3500 px/s, 1000 ms intro delay, sub-menu rows 5..9, Esc back); golden-file tests like the other screens. Fonts and `MAINMENU` text need the `t_interf.txr` lookup (`Assets.String("MAINMENU", id)`).
6. `engine`: register mode 3 as the front end, mode 12 as the loading screen (SL_BG1/SL_COM + per-mission picture, min 5 s for load kind 2, then `setter(9)`), and a real mode 9 handler that calls the existing play path (`attachStagePreview` / `playSession`) with `Mission=1`, difficulty from the sub-menu (`DAT_00A57FC2`), `0x4C9F00` / `0x4C9CD0(0)` reset of carry-over. Today the play path is a boot-time option; it must become re-entrant (enter and exit mission without restarting the process) - this is the main engineering cost.
7. Main-menu Load and Options: reuse `ui/saveload.go` and `ui/options.go` with shift 0; Quit confirm via the existing menu confirmation model.

**Tranche 3: leave-mission and end-of-game paths (M)**
8. Wire the existing in-game menu actions to mode transitions: Restart -> 12 (kind 1), Next Mission -> immediate 13 -> 12, Quit to Menu -> 3, Quit to Windows -> exit.
9. `game_over` interface (`0x6B6C10`), `ending` (`0x6CE100`) and `credits` (mode 15, text from `t_interf.txr`; scroll timing needs Ghidra).

**Tranche 4: in-mission interfaces still raw (L)**: workshop/armory/barrack, upgrade, kill, help box, military balance, popup/generic_popup, original cursor (see row 18-21).

## 5. Ghidra questions to answer first

1. **Movie geometry and scaling** (`0x6D5AE0`): what are `iVar2`/`iVar3` (`__ftol` results): native stream size, or aspect-fit scale to 1024x768? Does the loop pass `DAT_00A5D2F4` as a video texture and at which size? Read live disassembly (`gq.sh a:0x6D5AE0`) because `__ftol` args are hidden. Also confirm status codes of `0x685A80` (2/4 = frame ready, 3/4 = ended).
2. What is `DAT_00A5D2F0`/`DAT_00A5D2F4`/`DAT_00A5D300/304` (playing flag, video texture, video size) and the exact meaning of the 2nd argument `DAT_00A5CF9C` of `0x684650` (the audio device / music object)? Does `0x684650` leave the music stream paused or ducked beyond `0x59B150(0x4D)`?
3. `0x594700(2)` and `DAT_00A51D1D` in the skip test: which mouse button and which flag? Is Esc special? (Any key code `DAT_00A51D5E != 0` is already known.)
4. Where is the "TREVOR" texture stored (`0x6099C0` lookup path: `INTERFAC.SET` entry or a loose TGA/DDS) and its size? It decides how the Go port loads it.
5. Is `MOVIE\TREVOR.WMV` ever played (xrefs on `0x9DE10C` are empty; check any computed `+0x20` indexing from `0x9DE0EC` in other functions)? Also check whether the installed `MOVIE` folder contains it (needs `JOA_DATA_DIR`).
6. Main-menu specifics: exact row-to-flag mapping and the `MAINMENU` string for rows 1..11 (needs `t_interf.txr`); does a Continue/last-save button exist anywhere (h5 and g8 list five entries; `0x70A370` may add one)? Which fonts does the menu use (Q4.25 [H])? Does `0x70ACB0` read the profile/name at boot (`0x4C9CD0`)?
7. Loading screen: the 8 per-mission picture names, whether a progress bar or "Loading..." text is drawn by `0x756430` (the visible sprite call has layer 5 at (0, 0xC2)), and the timing of states 0-8 in `0x75F180` (only 4 and 5 read this session).
8. game_over (`0x6B7160`) triggers and button targets (retry from autosave? to menu?), `ending` (`0x6CE450`) timing/assets, and credits scroll speed/text source (`0x6B5900`). h5 section 6 has raw draw calls but no interpretation.
9. Quit flow `0x6E4C00(1)` and quit class `0x6E4650`: exact text ids and what runs on confirm (WM_CLOSE path sets only a paused flag, FACTS g2#Q1.9).
10. Fade between modes: does mode 3 -> 12 -> 9 use an explicit fade (`0x6E5140(1)`/`0x6E47B0`), and what does the screen-fade between movie states look like beyond state 2's alpha ramp?

## 6. Risks and notes

- Mode 9 and the in-mission UI currently run under `ModeMainMenu` (`audio_runtime.go:29` comment, `stage_preview.go:302`). Introducing a real mode 3 front end and mode 9 requires re-entrant mission setup and teardown; headless tests (`TestPlay*`, `script_playthrough`) rely on the current path and must keep working through a `-play` back door.
- Without `JOA_DATA_DIR`, movie sizes, `t_interf.txr` text and the TREVOR texture could not be verified; a data-bearing run of `joa-import -dry-run` and `dq.py`-assisted lookups should come before tranche 1 sign-off.
- Doc drift: `docs/07-go-architecture.md:137,185` and Q4.26 already state "title, game over, credits/movies pending"; this audit adds that the **main menu is the largest missing screen** (the "title" in those notes is the main menu) and that Mode 14's missing piece is a player, not a cache.
