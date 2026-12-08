# S11 — UI (deep dive, milestone M11)

> Phase 4B (**flows and data**); drawing and layout coordinates follow in Phase 5. Confidence: [C]/[S]/[H]/[?].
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
Popups are requested and applied deferred (like game modes) [S]. While a modal interface is open the world update is paused (`sys+0x151`), but interfaces keep updating (doc 02 §3.3) [S].

## 3. Data: `INTERFAC.SET` [C] (81 dBase tables)
- **79 sprite-atlas tables** with one shared schema: `BITMAP` (sprite name), `TEXTURE` (atlas in `int8x6\`), `SRC_X1, SRC_Y1, SRC_X2, SRC_Y2` (source rectangle), `ROTATION`, `WIDTH`, `HEIGHT`. One table per screen or widget group: `MAINMENU`, `MENU_B`, `OPTMENU`, `SAVEMENU`, `QSAVE`, `MAINGAME` (92 sprites), `COMMELE`/`COMMELE2` (common elements), `OBJMENU` (128), `RTSICON` (179), `MAPICON` (48), `MINIMAP`, `MINI_MP`, `MESSAGE` (96), `MSGLOG`, `BUY`, `ARMORY`, `BARRACK`, `BARR_BG`, `DEBRIEF`, `STRATEGY`, `TUI`, `IUNITATT`, `IATTCOMB`, `MGEXP`, `CRITICAL`/`CRITI_F`/`CRITI_K`, `VICTORY*`, `GAMEOVER`, `ENDING`, `CREDITS`, `HELPBOX`, `QUIT`, the per-map strategy/world maps `S1L1W`…`S8L1W`, and the loading screens `SL_BG1`, `SL_BG2`, `SL_COM`, `M1`–`M8`, `LD800*`, `LD1024*` …
- `MINIINFO` (25): `BITMAP, CODE, ZOOM_LEVEL, MAP_ROW, MAP_COL, WORLD_X1, WORLD_Y1, WORLD_X2, WORLD_Y2`, i.e. minimap tiles per zoom level with their world rectangles.
- `HEADER`: set identification.
- **Screen positions are not in the tables** (only source rectangles and sizes). Placement is in code, laid out for 1024×768 (layout globals `0xA016A4`…). Extracted per screen during M11 (Q4.9).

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
- Text boxes and popups: `txtbox2d.cpp`/`popupwin.cpp`. The widget base model (anchor/origin, alpha blending, `#M` highlight overlays, modal stacking) is **still open (Q4.8)**, because 2D render states go through the deferred state cache.
- Minimap: `MINIINFO` tiles per zoom level with world rectangles (§3), drawn by "minimap display".
- Lens flare sprites: table `LFLARE`.
- **Screen coordinates** for each widget are hard-coded for 1024×768 and still to be extracted (Q4.9). Plan: capture them at run time (screenshots) or read the per-interface draw routines.
- **Go:** a 1024×768 virtual canvas scaled to the window (letterboxed), so layouts transfer 1:1.

## 8. Open questions
~~Q1.12~~ ([S] debug only), ~~Q2.16~~ (resolved), ~~Q3.6~~ (resolved), Q4.8 (popup stacking and modal rules), Q4.9 (screen coordinates: per screen in M11).
