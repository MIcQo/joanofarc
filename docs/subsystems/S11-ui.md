# S11 — UI (deep dive, milestone M11)

> Phase 4B (**flows and data**); drawing and layout coordinates follow in Phase 5. Confidence: [C]/[S]/[H]/[?].
> **Ghidra pass (`docs/ghidra/g8-ui.md`, authoritative):** corrects the pause mechanism (§2.1), adds the hotkey dispatcher, action ids, draw order, extracted coordinates (§7.1) and the `.map` record layout (§9). Q4.8 resolved; Q4.9 partial.
> **Wave 2 (`docs/ghidra/h5-ui.md`):** `DAT_00A500C2` is the game mode (§2.1), Esc handling and the identities of the pause-capable interfaces (§2.1), the options widgets and the full CONFIG.DAT offset map (§7.2), per-interface coordinate summary and the raw appendix pointer (§7.3), `.map` markers are script-addressable minimap icons (§9).
> Size: ≈1,900 functions (`interfac\*` `0x690000–0x763000`, `en2d\*` `0x620000–0x632000`), ≈20% of the game code.

## 1. Screen inventory [C] (init log `0x46F3A0`, "Loading …")
| Group | Interfaces (engine names) |
|-------|---------------------------|
| Front end | `intro_interface`, `main_menu_interface`, `scenario_start_interface`, `scenario_end_interface`, `save_menu_interface`, `quick_save_interface`, `credits_interface`, `ending_interface`, `game_over_interface`, `vict_interface` / `victory_interface` |
| In mission (HUD) | `main_game_interface` (HUD; saved in `.SAV` section 17), `attack_combo_interface`, `critical attack control interface`, `kill_interface`, `message_array_interface`, `message_log_interface`, `generic_message_interface`, `short_message_interface`, `popup_window`, `generic_popup_interface`, `help_box`, `command_prompt`, `military_balance_interface`, `cut_scene_interface` |
| In-game menus | `ingame_menu_interface`, `in_game_menu_background`, `option_menu_interface`, `quit_interface`, `objective_menu_interface`, `unit_attribute_interface` (character details, F1), `upgrade_interface` |
| Economy and progression | `armory_interface`, `workshop_interface`, `barrack_interface`, `buy_interface` (shop), `inventory_interface`, `letter_interface` |
| Input | `remap_key_system` |

## 2. Top-level flow [C] modes / [S] transitions
```
mode 14 logo movies ──► mode 3 main menu ──(new game/load)──► mode 12 scenario loading (SL_BG1/SL_COM, LD800*/LD1024*)
      ▲                    │  options · load · credits (mode 15) · quit
      │                    ▼
      └── credits/ending ◄─ mode 9 MISSION ◄──────────────────────────────┘
                              │  Esc → ingame_menu (save F7 / load F8 / options F9 / objectives O / message log M / quit)
                              │  F1 character details · armory/workshop/barracks/shop (via interaction or script) · letters
                              │  RTS toggle F2 (RTS icons: RTSICON table)
                              └► victory / game over → scenario_end (debrief: DEBRIEF table) → next step or main menu
```
Popups are requested and applied deferred (like game modes) [S]. While a modal interface is open the world update is paused by setting **game speed to 0** (§2.1), but interfaces keep updating. **`sys+0x151` is NOT the pause flag** (correction of doc 01/02 [C, Ghidra]).

### 2.1 Pause, modality and the hotkey dispatcher [C, Ghidra Q4.8]
- **`sys+0x151` is a dead flag**: every `MOV [reg+0x151]` in the exe is a read; it is never written and is always 0. So `0x4D48F0` (mission render) always renders, and the "mission UI update" block of `0x4E5FC0` always runs, as do sound (`0x470F80`) and music streaming (`0x4E6FE0`).
- **Real pause = `FUN_0042F930(sys, 0.0)`** which stores `sys+0x44` (scaled game speed; `0x4E5FC0` skips the whole world block while it is 0.0, along with `DAT_00a500c2 == 5` or the clock not started). Opening a modal (`0x6F3C90`, `0x6C0310`, `0x6ED3E0`, `0x6C8D00`, `0x45B8B0`, ...) does `if (DAT_00a500d2 != 0) { DAT_00a500d2 = 0; DAT_00a500d0 = (int)speed; SetSpeed(0) }`; closing does `if (DAT_00a500d2 == 0) { DAT_00a500d2 = 1; SetSpeed((float)DAT_00a500d0) }`. There is a **single saved speed, no stack**: pause is idempotent and non-nesting, any close resumes. `DAT_00a500d2 == 0` means paused (the mission render then draws the paused overlay `0x68C6C0`). Speed 0 also calls `0x45F6B0(0)`, `0x49C080(0)`, `0x63C6D0(0)` (listeners / subtitle or audio pause).
- No generic interface manager or modal stack exists: each interface is a global singleton with its own open byte; interfaces are mutually exclusive because the dispatcher switches pages. Pause-capable interfaces [C]: options `0x73C9D0`/`0x73DB40`, save/load `0x74DA40` and per-frame `0x751750` (class `0x74CB10`, 10 slot widgets; not scenario end), mission brief `0x7226A0`, message log `0x6E19B0`, unit attribute `0x6F7E90`, ingame menu `0x6F3C90`/`0x6F43E0`, letter `0x6E09D0`/`0x6E0900`, command prompt `0x45B8B0`/`0x45B930`. **Identities resolved by h5 §1.3:** `0x6C0310` = barracks (ctor `0x6BC530`), `0x6ED3E0` = workshop (`0x6E8F40`), `0x6BA4B0`/`0x6BA810` = armory (`0x6B9870`), `0x6C8D00` = buy/shop (`0x6C2120`, drawn by `0x6C4070`), `0x6E3890` = quick-save / quit confirmation (QSAVE, Yes/No through generic popup `0x6D5120/0x6D5370`). **Not pausing:** HUD, minimap, kill panel, short and generic message, military balance, attack combo / critical windows and the objective overlay (O, id 0x2E). Correction: `0x6CA230` (listed earlier as the minimap) is the **cut-scene** interface draw, `0x6C4070` is the buy window, and the minimap is the class at `0x70E1D0` (draw `0x70E500`).
- **`DAT_00A500C2` = `sys+0x3A` = the current game mode [C, h5 §1.1]** (`sys` = `0xA50088`; saved speed `sys+0x48` = `0xA500D0`, running flag `sys+0x4A` = `0xA500D2`). Its only writer is the mode switch `0x499540` (`MOV [ECX+0x3A],DL`), which is why xrefs show only reads. Readers: `0x4E5FC0` runs the world update only when mode != 5 (never entered), `0x4CF0F0` returns 0 for 3D sound in mode 12 (loading), and the options / save / objective pages use **mode == 9 (in mission) to shift every layout up by 48 px** (`local_c = -0x30`; mode 1 is a one-frame hop). So those screens have two layouts: main menu (listed y) and in-mission (all y − 48).
- **Esc [C, h5 §1.2]:** tested as virtual key **0x1B** (`FUN_006218C0(0x1B,…)`) inside each interface's own per-frame handler (armory, barracks, generic popup (Yes/No), message log, workshop, ingame menu, main menu, objective menu, strategy screens, options pages, save/load). **Ingame menu `0x6F3C90`:** `if (Esc || FUN_006F5A70() != 0) { close (0x6F38A0) }`, i.e. Esc or the toggle result of the page dispatcher (the same hotkey again) closes it; its buttons set `DAT_00A52934` (requested page: 4 load, 3 save, 6 brief, 7 log) and run the same close, which opens the page afterwards. **Options:** on any sub-page Esc calls `0x73CC00(0)` (back to the options main page); on the main page it closes the menu; on the remap page Esc first cancels the remap (`0x4CC220`) and returns to the input page (`0x73CC00(3)`).
- **Action ids = DEFAULTK row index + 1**, as passed to `FUN_004CB820(device, id)` (55 rows in `STD.SET` at offset 282586, 47-byte records, header 225); verified on 6 ids. The Go `internal/input/bindings.go` enum must be renumbered or mapped. The in-game controller `0x430480` reads actions **4, 5, 6, 7 = forward, back, left, right**.
- **Hotkey page dispatcher `FUN_006F5A70`** (`*this` current page, `this[1]` requested, `this[2]` "opened from page 1"), called from the mission command handler `FUN_0042E1A0`:

  | Action id | DEFAULTK row | Key | Page | Opener (`FUN_006F5CC0`) |
  |-----------|--------------|-----|------|-------------------------|
  | 0x22 | Main Game Menu | Esc | 1 | `0x6F3730` ingame_menu (only if no other interface is open) |
  | 0x23 | View Character Details | F1 | 2 | `0x6F7F20(1)` + `0x6F7D80(hero)` (RTS: `0x6F5ED0()` if that unit is alive) |
  | 0x24 | Combo Window (no key) | – | 2 | same as page 2 |
  | 0x25 | Save Game Menu | F7 | 3 | `0x74DA40(0, fromMenu)` with `DAT_00a45ccb = 0` |
  | 0x26 | Load Game Menu | F8 | 4 | `0x74DA40(0, fromMenu)` with `DAT_00a45ccb = 1` |
  | 0x27 | Options Menu | F9 | 5 | `0x73C9D0(fromMenu)` |
  | 0x28 | Mission Brief | F12 | 6 | `0x7226A0(fromMenu)` |
  | 0x29 | Message Log | M | 7 | `0x6E19B0(1, fromMenu)` |

  Ids are tested 0x22..0x29 in order and later overwrite earlier, so the **highest id pressed in one frame wins**. Rules: no page open -> open it (consumed); the **same page** open -> `this[1] = 0`, return 2 (caller closes: the key toggles); a **different page** open -> direct page switch (F9 while F1 is open goes straight to options). `fromMenu = (prev page == 1)`, passed to the sub-screen as "return to ingame menu on close". Other ids: 0x2E (DEFAULTK row 0x2D, O) toggles the timed objective overlay (`DAT_00a4d767`: 0 off, 1 showing, 2 hidden, 3 pending; timestamp = game clock `0xA500BA`); 0x35/0x36 quick save/load (F5/F6, only with no menu open); 0x19..0x20 hero switch; 0x18 switch character; 0x17 action/RTS toggle.
- **Input gate** of `FUN_0042E1A0`: all hotkeys (incl. Esc) are ignored while any of `DAT_00a596ab`, `0x4301C0()`, `0x42CED0()`, `this+0x81`, `this+0x7C`, `DAT_00a48ce0`, `0x42D160()`, `0x4303D0()` (interface open), `0x4303F0()` (ingame menu active) or `DAT_00a48cef == 2` holds; the dispatcher is tried first. An open ingame menu is closed by its own per-frame code `0x6F43E0` (clears `+0x24`, un-pauses, then `0x6F5E90()` or applies the requested page `DAT_00a52934`); the Esc test is the per-interface `0x1B` check above [C].

## 3. Data: `INTERFAC.SET` [C] (81 dBase tables)
- **79 sprite-atlas tables** with one shared schema: `BITMAP` (sprite name), `TEXTURE` (atlas in `int8x6\`), `SRC_X1, SRC_Y1, SRC_X2, SRC_Y2` (source rectangle), `ROTATION`, `WIDTH`, `HEIGHT`. One table per screen or widget group: `MAINMENU`, `MENU_B`, `OPTMENU`, `SAVEMENU`, `QSAVE`, `MAINGAME` (92 sprites), `COMMELE`/`COMMELE2` (common elements), `OBJMENU` (128), `RTSICON` (179), `MAPICON` (48), `MINIMAP`, `MINI_MP`, `MESSAGE` (96), `MSGLOG`, `BUY`, `ARMORY`, `BARRACK`, `BARR_BG`, `DEBRIEF`, `STRATEGY`, `TUI`, `IUNITATT`, `IATTCOMB`, `MGEXP`, `CRITICAL`/`CRITI_F`/`CRITI_K`, `VICTORY*`, `GAMEOVER`, `ENDING`, `CREDITS`, `HELPBOX`, `QUIT`, the per-map strategy/world maps `S1L1W`…`S8L1W`, and the loading screens `SL_BG1`, `SL_BG2`, `SL_COM`, `M1`–`M8`, `LD800*`, `LD1024*` …
- `MINIINFO` (25): `BITMAP, CODE, ZOOM_LEVEL, MAP_ROW, MAP_COL, WORLD_X1, WORLD_Y1, WORLD_X2, WORLD_Y2`, i.e. minimap tiles per zoom level with their world rectangles.
- `HEADER`: set identification.
- **Screen positions are not in the tables** (only source rectangles and sizes). Placement is in code, mostly **relative to W/H** (`W = DAT_00a4885c`, `H = DAT_00a48860`, fixed 1024×768), so Go should compute layouts from W/H (§7.1). Main HUD, F1 panel, ingame menu and main menu are extracted [C]; the remaining ~25 interfaces are still open (Q4.9).

## 4. 800×600 vs 1024×768 (Q2.16) [C] data / [S] interpretation
`INTERFAC.SET` contains **paired resolution-specific tables**: `MENU800` (1 sprite) vs `MENU1024` (13), `LD800BG` vs `LD1024BG`, `LD800CP` vs `LD1024CP` (20 each). So the loading and menu screens kept an 800×600 variant, while the shipped executable lays out for 1024×768 (doc 01). The folder name `int8x6` is a remnant of that 800×600 lineage. Whether any code path still selects the `*800*` tables: Q2.16 (narrowed; check the users of the `MENU800`/`LD800*` names).

## 5. Text [S]
UI text uses `.fin` bitmap fonts with DDS atlases (doc 04 §9); text tables `T_BASIC.TXR`/`T_INTERF.TXR`; help text `help.res`; dialogue `*EX.res`. GDI text only appears in the debug overlay (Q1.12).

## 6. Persistence touch points [C]
`main_game_interface` state (`.SAV` section 17), the message log (section 20), news (section 6), and objectives/scenario timers (section 4). Key bindings live in `CONFIG.DAT` [S].

## 7. Drawing (Phase 5) [C] structure / [?] coordinates
- The UI is drawn in `view2d render`, after the 3D `EndScene` and before the minimap and flip (doc 06 §3).
- Sprites: `INTERFAC.SET` rows give the atlas (`TEXTURE`, in `int8x6\`), source rectangle, rotation and size (§3). Rendering is by `en2d\image2d.cpp`/`bmpres.cpp` as textured screen-space quads [S].
- **Fonts (Phase 5 follow-up, Q3.6 resolved) [C]**, registered in `0x4D6FE0` after loading `RESOURCE\CODEPAGE.RES`:
  - **Grid fonts** (`0x623E90(name, cellW, cellH, perRow, firstChar, lastChar, …)`): fixed-cell atlases with **no `.fin`**, e.g. `Goudy12(18) yellow/black/inner emboss/target unit` (cell 17×17, chars 0x21–0xFF), `Goudy14(22)`/`Goudy18(27) white` (26×26), Verdana/Celtic/Perry Gothic sets, numeric "18pt/24pt numbers". The style variants are separate pre-coloured atlases.
  - **Proportional fonts** (`0x624810(name)`): `font\<name>.fin` + `int8x6\<name>.dds` (Goudy family, `Times_10`, `dauphin_14_bold`).
  - **`.fin` glyph record** = `{yOffset, x1, y1, x2, y2, width = x2−x1+1, height = y2−y1+1}`, the rectangle being in atlas pixels. Validated on all 4,238 glyphs (spike `font`, `TestGlyphFields`; 1 glyph lies outside its atlas). **Empty-glyph exception:** each font has exactly one empty glyph, the **space** (`x1 = x2 = 0`). Its record still says width 1 (`x2−x1+1`), so it carries **no real advance**. Do not render a 1-px space: the advance most likely comes from header metric `m3`, which scales with point size (3 at 10 pt, 4 at 12 pt, 9 at 24 pt, 17 at 48 pt) [H]. Confirm on a screenshot in M11.
- **GDI text (Q1.12) [S]:** `0x5BAAE0` follows the DirectX 8 SDK `CD3DFont` pattern (GDI `CreateFontA` + `ExtTextOut` into a DIB, then a texture atlas; the exe contains "DX8SDK Samples Path"). It has no direct callers, consistent with the debug/profiler overlay only.
- **800×600 (Q2.16 resolved) [C]:** the main menu loads `MENU1024` on **both** branches (`MENU800` is never loaded). The loading screen picks `LD800BG`/`LD800CP` only when the screen width (`0xA4885C`) is 800, which device creation never allows (1024×768 only), so it is dead [S].
- Text boxes and popups: `txtbox2d.cpp`/`popupwin.cpp`. Modal stacking is resolved (§2.1: speed-0 pause, page dispatcher; no stack). The widget base model (anchor/origin, alpha blending, `#M` highlight overlays) is still open, because 2D render states go through the deferred state cache.
- Minimap: `MINIINFO` tiles per zoom level with world rectangles (§3), drawn by "minimap display".
- Lens flare sprites: table `LFLARE`.
- **Go:** a 1024×768 virtual canvas scaled to the window (letterboxed); `internal/ui/layout.go` with `Layout{W,H}` and each position as a function of (W,H); sprite sizes from `INTERFAC.SET` (`WIDTH`,`HEIGHT`).

### 7.1 Draw order and extracted coordinates (Ghidra Q4.8/Q4.9) [C]
**Draw order in mission mode (`0x4D48F0`)**, after the 3D scene: HUD group (`0x6F9970/0x6F9B60/0x6F9A60/0x62A9A0`, only when `DAT_00a3a30c == 0` (debug hide-UI) and none of `0x4303F0/0x430370/0x6C03E0/0x6ED4C0/0x6BA890` is true; each also hidden during cutscenes) -> `0x6E5140(1)`, `0x6E39A0`, `0x68C6C0` (paused overlay), `0x6F6280` (F1 panel), `0x6E6DC0(4)`, `0x6E8C10`, `0x6E05A0` (letter), `0x6BBAC0` -> if no interface open: military balance `0x4AF530`, `0x4AE390`, kill panel `0x6DF180`, generic message `0x6D23B0` -> `0x42F620`, `0x6CA230`, `0x761340`, `0x73D2C0(0)`, `0x6E1130`, `0x71F690(1,0)`, `0x6F3AF0(0)`, `0x74E170(0)`, `0x6B7160`, `0x6E60F0`, `0x6C4070`, `0x6BDEA0`, `0x6EA310`, subtitles `0x63C8A0(7)`, cursor -> **modal layer** `0x720BC0`, `0x71F690(2,0)`, `0x727740`, `0x6C3690`, `0x6E5140(2)`, `0x6BBC50`, `0x6E47B0`, `0x6CE450` (letterbox masks `mask_t` (0,0), `mask_b` (0,640)), cursor again. Main menu (mode 3) draws only `0x628DF0(7)`, `0x6E5140(1)`, `0x6E47B0`, `0x6E8C10`, `0x6B5E60`, `0x6CE450`, cursor. Frame-rate debug overlay: labels x=300/500, values 400/600, y=20..100 (debug only).

**Primitives:** sprite `0x633500(x, y, layer, "SPRITE", atlas, color, …)` (top-left origin, size from `INTERFAC.SET` `+0x34/+0x36`, optional crop for partial bars); text `0x6255D0` (line), `0x626080` (number), `0x626130`/`0x626E00` (boxed). Layer arg: HUD 9, centred panels 6/5/3, menu 1. Many modal panels are **centred 800×600**, origin ((W−800)/2, (H−600)/2) = **(112, 84)**.

**Main HUD** (atlas `MAINGAME`, 92 sprites; y values at H=768): `PANEL` (0, H−0x6C = 660); `PHPBAR` (141, 710), `PEPBAR` (141, 726), `PLVLBAR` (141, 748) (widths crop with the ratio); HP/EP/level numbers at x=242, y=707/723/745; `BACK` (18, 691); mission-8 counter text (823, 220) when scenario = 8; hero slots right-aligned using `tbl64C[i] = 69 + 92i` (+ W−800): `HR_FRAME` y=678, portrait y=668, small icon (`tbl66C = 115+92i`) y=628, `CMBASE` y=743, morale pips `CMORAL` y=755 with `tbl6CC = {60,51,42,33,24,15}`, `CPTOP` y=668; target panel at (0, 21), `SWORD` (0, 104), `SWORDBG`/`EHPBAR`+`EHPTIP` (46/47, 114), second bar (67, 114), `SBASE` (0, 80), type icon (8, 60), name text (8, 130).
**F1 panel `0x6F6280`:** backdrop (8, 8), `EXPBAR` (74, 168) cropped by XP, `coins1..4` (24, 204) by gold < 2000/4000/6000, six hit slots from table `0xA277D8` (stride 0x10), numbers at (264, 122) and (264, 143).
**Ingame menu `0x6F43E0`:** backdrop slides to (292, 110); eight buttons slide to x=256, y = 114, 182, 250, 318, 386, 454, 522, 590 (step 68) with start delays 44 ms × k, plus a 9th element to (0, 712); slide speed 3500 px/s, sound `BUTTON_SLIDE_MANY`.
**Main menu `0x709090`/`0x70D670`/`0x70ACB0`:** buttons rest off-screen at x = −512 and slide to x = 0 (3500 px/s); main group (MAINMENU rows 1, 2, 3, 11, 4) y = 224/300/376/452/528 (height 72, step 76); submenu (rows 5..9) y = 224/276/328/380/432 (height 48, step 52); decor sprites (`MENU1024`): `alab_s` (0,0), `alab_l` (−188,0), `alab_r` (1024,0), `gold_l` (45,0), `gold_r` (755,0), `lea_l` (−264,0), `lea_r` (1024,0), `sphere` (32,0), `stripe` (240,744), `logo_bar` (1024,16) sliding to (0,16) at 7,680 px/s, titles (288,26) and (−45,150) (start/target pairing [S]); intro delay 1,000 ms, then slide-in (`MENU_SLIDE_IN`).
**Other panels:** letter `0x6E05A0` 628×742 at (198, 13) with seals `e_seal` +(52,88), `f_seal` +(448,556); generic message `0x6D23B0` `BORDER` (384, 100); kill panel `0x6DF180` (428, 8); shop `0x6C4070` backdrop (112, 84), gold text (112+201, 84+468); portrait window `0x6C3690` portraits at (120, 92) and (120, 308).
**Not extracted in g8:** see §7.3 (wave 2 added the rest as raw rows; only some are interpreted).

### 7.2 Options widgets and the `CONFIG.DAT` offset map [C, Ghidra h5 §2]
The options object is `CFG` = `0xA57FB8`; **file offset == object offset** (2,821-byte `CONFIG.DAT`). Pages (`0x73CC00(page)` closes the current page and opens the requested one; `+0x121` = current page): 0 main (ctor `0x73BA80`: VIDEO, AUDIO, INPUT, GAME buttons with hit rect (256,62)-(768,126), BACK at (462,712)-(562,742)), 1 video (ctor `0x748B10`, apply `0x74A700`), 2 audio (`0x740440`, `0x7413E0`), 3 input (`0x7435E0`, `0x745B10`), 4 game (`0x742470`, `0x742C80`), 5 remap keys (`0x748540`, 7-way category combo + 10 key rows). Changes are **applied live** (each handler writes the CFG byte and calls the engine setter immediately; there is no deferred apply; CONFIRM/CANCEL exist on the remap page only). The main-page close (`0x73CA80`) writes the input method and calls `0x42E040(mode, 0)` to switch the control scheme (writes `DAT_00A5B9FC` instead while in RTS). Widget rows sit at y = 243, 295, 347, 399, 451, 503, 555, 607 (pitch 52; subtract 48 in mission), labels slide to x = −100, controls at x = 448; bottom row at y = 712.

| Page | Widget (OPTMENU text id) | CFG offset | Type / mapping | Default |
|---|---|---|---|---|
| Audio | Music Volume (3) | `+0x3A` u16 | slider 0..100, gain `v × 0.01` on the music source (`0x59B150`) | 77 |
| Audio | Environmental Volume (30) | `+0x3C` u16 | 0..100, 3 environmental sources (`0x586620`) | 39 |
| Audio | Sound Volume (4) | `+0x41` u16 | 0..100, 12 SFX slots (`0x45F6B0`), re-applied when pause ends | 100 |
| Audio | 3D Sound (5) | `+0x43` u8 | Off 0 / On 1; `alDistanceModel(AL_LINEAR_DISTANCE_CLAMPED)` or `AL_NONE` | 1 |
| Audio | (none) | `+0x3E` u16 | dead voice-volume slot, no widget and no reader | 100 |
| Video | Brightness (22) | `+0xA8` f32 | slider `(s − 50) × 0.02` -> −1..+1 (gamma ramp `0x602A50`) | −0.2 |
| Video | Contrast (23) | `+0xAC` f32 | `s <= 50: s × 0.01 + 0.5`, else `(s − 50) × 0.04 + 1.0` -> 0.5..3.0 | 1.1 |
| Video | Gamma (24) | `+0xB0` f32 | `s <= 50: s × 0.01 + 0.5`; 51..75 `(s − 50) × 0.08 + 1`; >= 76 `(s − 75) × 0.12 + 3` -> 0.5..6.0 | 1.0 |
| Video | Draw Distance (25) | `+0x98` i32 | slider 0..20, `v = s × 0x3C00 / 20 + 0x401` (1025..16385), also stored to the float view distance `DAT_00A48CD4` | 8193 |
| Video | Dynamic Grass (28) | `+0x9F` u8 | Off/On | CPU: `mhz >= 701` |
| Video | Grass Draw Distance (26) | `+0xA0` i32 | slider `s × 20` (0 forces grass off) | 800 / 500 / `((mhz−700)×11/0x514+5)×100` / 1600 by CPU |
| Video | Grass Draw Density (27) | `+0xA4` i32 | raw slider 0..100 | 50 / 30 / `((mhz−700)×5/0x514+3)×10` / 80 by CPU |
| Video | Shadow (29) | `+0x9C` u8 | 4-way No/Low/Medium/High -> 0..3 (`0x5EE140(level != 0)`) | 1 (<1001 MHz), 2 (<1501), else 3 |
| Video | (CPU defaults `0x45A010`) | `+0x9D`, `+0x9E` | water reflection = `mhz >= 1001`, bump water = 1 | - |
| Input | Input Method (15) | **`+0x6B`** i32 | radio Keyboard (12) -> 0, Keyboard & Mouse (13) -> **3**, Gamepad (14, only with a joystick) -> 1 | **3** |
| Input | Mouse Sensitivity (16) | **`+0x6F`** f32 | 21-step slider, `sens = (s − 10) / 10`, stored through `Input::SetSens` (`0x432250`) into the input object `+0xE1`, clamped to [−1, +1] | **0.0** (slider 10) |
| Input | Invert Mouse (17) | `+0x73` u8 | Normal 0 / Inverted 1 | 0 |
| Input | Riding Camera Rotation Angle (49) | `+0x76` f32 | slider 0..180 degrees | 90.0 |
| Input | Riding Mode (52) | `+0x74` u8 | Mode A 0 / Mode B 1 (1 = camera locked to horse heading, S03 §3) | 0 |
| Game | Game Level (46) | `+0x0A` u8 | Easy/Normal/Hard/Very Hard -> 0..3 (not set by the defaults function) | 0 [S] |
| Game | Melee Auto-Targeting (55) | `+0x75` u8 | **On = 0, Off = 1** (verify the reader's polarity) | 0 |
| Remap | key-binding blob | `+0xB4/+0xB5` | edited only by `0x4CBA40` (set), `0x4CC380` (default), `0x4CB410(device)` (clear) | - |
| (none) | defaults written by `0x45A010` without widgets | `+0x33=1, +0x34=5, +0x35(u16)=3, +0x37=2, +0x38=0, +0x39=1, +0x40=1, +0x44..+0x48=1, +0x49=0, +0x4A..+0x4E=1, +0x4F(u32)=20, +0x53(u32)=0, +0x57=100, +0x5B=100, +0x5F=90, +0x63=100, +0x67=70, +0x7A=0, +0x7E=0, +0x82/+0x86/+0x8A/+0x8E = 1024/768/32/60, +0x92=1, +0x93=2, +0x94=3, +0x95=5, +0x96=1, +0x97=1` | HUD/aux toggles with no options writer: keep at these values |

Mouse-sensitivity math (settles Q2.30): input `+0xE1` in [−1, 1], default **0.0**; on-foot look `k = ((sens+1)×0.7+0.2) × 0.2` deg/count (S03 §3); range-mode look uses `× 0.08` (0.072 deg/count at 0); mounted look `((sens+1)×0.7+0.2) × 0.005 × dt_ms`. The DEFAULT button of each page resets its rows to the defaults above.

### 7.3 Interface coordinate tables (Q4.13) [C numbers, S roles]
All coordinates are 1024×768 virtual-canvas values (`W` = `DAT_00A4885C`, `H` = `DAT_00A48860`); layers: HUD 9/8, modal 6, menus 1/2/3. **The raw extraction (about 1,500 lines: per-class `SPR` sprite, `TXT`/`TXTB`/`TXTW` text, `HIT` click rectangles, `BTN`, `W2` static widgets, `SLIDE` targets with speeds 3500.0 / 7680.0 / 300.0 / 60.0 px/s, for 34+ classes) is in `docs/ghidra/h5-ui.md` §6 (appendix); read the class block there when implementing an interface.** Interpreted in h5 §4.1 and summarised here:
- Class constructors (init list `0x46F3A0`): main_game `0x6F94F0`, option_menu `0x73BA80`, save_menu `0x74CB10`, game_over `0x6B6C10`, objective_menu `0x71D2D0`, ingame_menu `0x6F2D70`, main_menu `0x628B00`/`0x709090`, critical attack `0x45F860`, popup_window `0x62A670` (centred 311×150 at `((W−0x137)/2, (H−0x96)/2)`), inventory `0x6D65D0`, unit_attribute `0x6F5FE0`, attack_combo `0x6EF3D0`, military_balance `0x4AF4C0`, cut_scene `0x6CA090`, message_array `0x46C360`, command_prompt `0x45B590`, help_box `0x6B8D50`, generic_popup `0x6D3940`, minimap `0x70E1D0`, message_log `0x6E0E40`, upgrade `0x6E6080`, scenario_start `0x75F580`, scenario_end `0x755840`, buy `0x6C2120`, kill `0x6DF0F0`, quick_save `0x6E33E0`, quit `0x6E4650`, ending `0x6CE100`, short_message `0x6E4F10`, letter `0x6E04C0`, victory/vict `0x6E89A0`/`0x6E68F0`, intro `0x6D5A70`, generic_message `0x6D2330`, barrack/workshop/armory `0x6BC530`/`0x6E8F40`/`0x6B9870`, remap_key `0x4CAE70`, in_game_menu_bg `0x6F1940`, credits `0x6B4F30`.
- **Options menu:** FRAME title at (460, 108) on the main and video pages (other pages park it off-screen), LONGBAR decor at (0, 180) and (0, 712); the four page buttons slide in at x = 256 with 50 ms stagger (500/550/600/650 ms) to y = 320..560; BACK (462, 712); label rects 512×56 (x −612 → −100), controls 448 wide × 62 tall at x = 448, y = label y − 7; bottom row y = 712: video/audio DEFAULT x = 387 and BACK x = 537 (100×30), input page CONFIRM 212 / DEFAULT 437 / CANCEL 662 (150×30). Slide speed 3500 px/s, sound `BUTTON_SLIDE_MANY`. Mission layout = all y − 48.
- **Save/load menu (`0x74CB10`):** FRAME slides down from (128, −648), LONGBAR (−1024, 180) and (1024, 712), `IN_BG` (286, 722), `IN_FRAME` (228, 712) (description entry), **10 slot buttons** 0x346 wide at x = 116, y = 300 + 40·i, page text "PAGE %1d OF %2d", detail pane at x = 612..912.
- **Game over (`0x6B6C10`/`0x6B7160`):** three 200×24 hit rects at x = (W−800)/2 + 300 and y = (H−600)/2 + 480 / 520 / 560, text box ((W−800)/2+60, (H−600)/2+366)-(+740, +502), glow sprite `GGLOW`, buttons `MBUT_OT/OV/DW/CON`.
- **Buy/shop (`0x6C4070`):** centred 800×600 at (112, 84); gold icon (128, 548), gold number (313, 552), item name boxes (412,100)-(564,140) and (684,100)-(836,140), portraits (`0x6C3690`) at (120, 92) and (120, 308), open/close buttons (188, 620) / (215, 620).
- **Armory (`0x6B9870`/`0x6BA4B0`):** frame (28, 248), `fancybar` (156, 236), LONGBAR (0, 712), bottom button hit rect ((W−250)/2, 712)-(+249, 742); slide-in targets (28,248), (52,292), (52,464), (156,236), (0,712); slide-out (−472,248), (−448,292), (−448,464), (−344,236), (1024,712) at 3500 px/s.
- **Barracks (`0x6BC530`):** row pitch 100 (y = 104 + 100·i, i < 5), unit portrait buttons at x = 472 (slide from 548 at 300 px/s), arrows at (492, y+20 / y+52), detail pane slides to x = 635, list hit (36, 104+100·i), two 156×44 bottom buttons at (651,702) and (814,702).
- **Minimap (`0x70E1D0`, draw `0x70E500`):** panel `FRAME` at (W−215, 6), render target blitted at (W−211, 10) size 199×199, rotation cases 0..3 (north up + 90° steps, `0x716BE0`), zoom `(level−1) × 0.5` (level 1 = 0.25), waypoints use `WP_FAR` (layer 8).
- Other classes (victory, ending, credits, intro, message log, scenario start/end, upgrade, kill, letter, workshop, inventory, unit_attribute detail, attack combo, help box) are only in the raw appendix. Fonts are runtime handles, text strings come from `t_interf.txr` sections (`OPTMENU`, `MSGLOG`, `SMS`, `MESSAGE`, …; `SECTION|id|text`).

## 9. `.map` marker records (Ghidra i2, Q3.5/Q3.21) [C] (loader found; supersedes the g8/h5 [S] text)
**Loader [C]:** `FUN_0071BF10(stageId)` in `d:\ww\interfac\minires.cpp`, called by `0x71B020` at stage start (`0x71B080` frees). The extension literal `".MAP"` is 4 bytes at `0x9DEE60` (below the string-search floor, which is why earlier searches found nothing). One file per **zone** of the stage: path = stage directory + `zone+0x20` + `.MAP`; zone origin ints at `zone+0x44/+0x48` (assumed 0). Pass 1 sums the counts, pass 2 allocates `total * 0xAE` bytes and reads every record with a length-prefixed string reader; a synthetic `"Cursor"` record (type 2) is appended.

**File format [C]** (all 37 shipped files validated): `u32 count`, then `count` records of stride 164 (`*w.map`: only `S2L1w.map` has 2 records with stride 162, `S1L1w/S3L1w/S5L1w` have count 0). Take the stride as `(len-4)/count`.
| Offset | Type | Field |
|---|---|---|
| +0 | `u16 0x40` + `char[64]` | `name`: script handle (matched with `stricmp` by `set_minimap_icon_display_enable`) |
| +66 | `u16 8` + `char[8]` | `icon`: MAPICON sprite (fcamp, e_camp, e_town, fcastle, fpotion, fweapon, ftown, fbarrack, e_castle, ironmill, sawmill, workshop, siege; case varies) and the model `MODEL\<icon>.SMO` on the big map |
| +76 | `i32` | `type`: 0 fixed point, 1 follows the unit whose handle is `label`, 2 follows the controlled hero |
| +80 | `u16 0x40` + `char[64]` | `label` (unit handle for type 1; empty otherwise) |
| +146 | `i32` | `x`: world X (unit-position units) + zone origin |
| +150 | `i32` | `y`: world Y + zone origin |
| +154 | `i32` | `v`: the third world coordinate **Z** (not a radius): the minimap ignores it; the big-map 3-D marker pass uses `(x,y,v)*0.01220703125` and probes the terrain at `v +/- 1000` |
| +158 | `i32` | `w`: runtime heading in degrees for types 1/2 (file value ignored; 0 in `*w.map`) |
| +162 | `u8, u8` | `flag0` (non-zero = pulsing icon, always 0 in shipped files), `flag1`; present only when stride is 164 [S: the reader would take 3 bytes each, the files hold 2] |
Runtime-only: `+0x9F` enabled flag (**default 1**: markers are visible until a script disables them, e.g. S1L1 switches `ecampS1L1` off; `0x17A` set / `0x17B` get via `FUN_0071D150`), radius `+0x9B` = `spriteW/2 - 3` (type 0) or `sqrt(w^2+h^2)/2` for the cull test, per-icon quad (alpha `0x33`).

**Minimap placement [C]** (panel `0x70E500` -> `0x716010`, called with pulsing icons first): panel rect `(W-211, 10)` size 199 x 199 (frame sprite at `(W-215, 6)`); the view window is centred on the controlled hero, `ex, ey` world units per window (zoom level 0: `minires+0x21/+0x25`, level 1: `+0x29/+0x2D`), `x0 = round(hx - ex/2)`, `yTop = round(hy + ey/2)`; `lx = 199*(round(x)-x0)/ex`, `ly = 199*(yTop-round(y))/ey`; rotation `r = minires+0x2B mod 4` (set_minimap_rotation): r0 `(W-211+lx, 10+ly)`, r1 `(W-211+ly, 210-lx)`, r2 `(W-11-lx, 210-ly)`, r3 `(W-211+199.5-ly, 10+lx)`; an icon is drawn only if its circle lies fully inside the clip rect `(W-211..W-11, 10..210)`. Static icon rotation `(-w-180)` deg; pulsing icons: `phase = (phase + dt*512/1000) % 512`, alpha = triangle (1 s period). The big map (`0x72E480`, objective-menu page 5) draws the same records in screen space and `0x730BE0` instantiates the SMO models.
**Open [U]:** the values of `minires+0x21/0x25/0x29/0x2D` (computed in `0x71B6A0` from the INTERFAC tile table: world size / tile counts) and the zone origins. **Go:** `internal/format/mapmarker` (`Parse`, `Marker`, `Pulsing`, `Enabled` map with case-insensitive `Set`/`Get`, default enabled) and `internal/ui/minimap` (`View`, `NewView`, `Place`, `Inside`, `Radius`, `PulseAlpha`), both tested; `ui.BuildMinimap` now draws them (M11 slice, §10).

## 8. Open questions
~~Q1.12~~, ~~Q2.16~~, ~~Q3.6~~, ~~Q4.8~~, ~~Q1.5 / Q1.16 / Q1.17~~ (options widgets and CONFIG offsets, §7.2), ~~meaning of `DAT_00A500C2`~~ (game mode, §2.1), ~~identity of the 6 pause-capable interfaces~~ (§2.1), Q4.13/Q4.9 (coordinates: raw rows for all classes in `docs/ghidra/h5-ui.md` §6; **i2 interpreted at 1024x768** the F1 card, inventory, message log, objective menu, victory/scenario end, workshop and load/save menu (`docs/ghidra/i2-map-rts-ui.md` §3); still raw: attack combo, upgrade, kill, letter, intro/ending/credits, help box, military balance, strategic command), ~~Q3.21 / Q3.5~~ (`.map` loader, units and `v`: resolved by Ghidra i2, §9; only the minimap window extents remain [U]), `CONFIG.DAT` key blob `+0xB4` layout, the polarity of auto-targeting `+0x75`.

## 10. Go status

**M11 first slice (2026-12-10).** Packages: `internal/ui` (draw-list framework: `element`, `layout`, `drawlist` with `Sprite/SpriteCrop/SpriteClip/SpriteTint/Rect/Text/TextBox` commands expanded to quads, `raster`, `renderer` feeding the scene's 2D batch; `text.go` text layout with `%d`, `%Ns` and `%Np{one|many}` formats), `internal/format/font` (`.fin` fonts), `internal/rendering/atlas2d.go` and `batch2d.go` (atlas textures, 2D batch), `internal/resources/ui_assets.go` (INTERFAC.SET tables, fonts, minimap tiles by quality) and `banks.go`.

| Drawn (draw list plus golden test) | Where |
|---|---|
| In-mission HUD: player panel (portrait, HP/EP bars, level, XP), hero slots with morale pips and HOLD/RESUME, target panel (`MAINGAME`, `TUI`) | `ui/hud.go`, §7.1 |
| Minimap: tile grid, markers with pulse and enable flags, hero cursor | `ui/minimap_draw.go`, `ui/minimap`, §7.3, §9 |
| F1 character card and inventory | `ui/charcard.go` |
| Message log book (4 entries per page, grouped by mission) | `ui/msglog.go` |
| Hotkey page dispatcher `0x6F5A70` (toggle, switch) | `ui/pages.go` |
| Dialog caption box | `ui/dialog.go` |

**Wiring state.** Only the HUD is attached to the game: `game -mission N -play -hud` draws it through `engine/hud.go` (the hero, the stage's `.map` markers and the pulse phase feed the model). The F1 card, message log, pages and dialog builders are not called by the engine yet (authored dialogue still uses the earlier caption path), and there is no widget input, menu, popup or cursor.

**[H] constants in code** (listed in doc 10 Q4.25): fonts (`FontHUDNumbers`, `FontHUDSmall`, `FontDialog`, `FontCardName`, `FontCardLabel` and the message-log fonts are registered names chosen by cell height because the original uses runtime font handles), text spacing beyond `m1` (`0x626130`), dialog box geometry, HUD portrait name `"<unit type name>1"`, the second boxed counter, HOLD/RESUME state, the F1 card's second page toggle, omitted static minimap icon rotation, XP bar thresholds (level table `0x4A4E60`, no bar drawn), minimap world extents taken from the stage size, the sprite tight-box alpha rule.

**Missing:** engine wiring and input for the builders above; main menu, options, save/load, popups, buy/brief/letter, title screen, cut-scene wipe overlay (`engine.BlackOverlay` exists, S08 §9), game over, victory, scenario start/end, upgrade, kill, workshop, armory, barracks, the ~14 interfaces still raw (Q4.13), Mode 14 movies, Mode 15 credits, tooltips and the cursor (doc 10 Q4.26).

Authored `-mission-script` dialogue appears in a bottom-center caption with Go Regular text and a dark background. Captions wrap to the canvas, preserve explicit line breaks, and disappear when the dialog expires, closes or is skipped. Headless rendering exercises the same caption path. The sprite is cached while the text stays the same and freed when the dialogue clears.

`internal/input` reads the sensitivity (`Sampler.Sens`, default 0.0) and control scheme (`joa.toml` `[controls] scheme`, default FPS). `SetPaused` applies the game-speed pause described in §2.1. `internal/format/mapmarker` parses `.MAP` files and `internal/ui/minimap` computes marker placement. Interactive menu and choice widgets still need rendering and input wiring.
