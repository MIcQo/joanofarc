# h5-ui: UI coordinates (Q4.13), Esc/pause (Q4.14), `.map` markers (Q3.21), options widgets (Q1.17/Q1.16)

Method: Ghidra headless on `joan.exe` (read-only project), all UI classes `0x6B4000..0x761FFF` bulk-decompiled (1037 functions) and the draw/ctor calls regex-extracted (extractor derived from g8 `ext2.py`, extended with the rect-button `0x621540`, popup `0x62A670` and slide `0x61E020` calls). Text labels come from `Resource/t_interf.txr` (`SECTION|id|text` table, looked up by `thunk_FUN_005a3090(buf,"OPTMENU",id)`). All coordinates are 1024x768 virtual-canvas values; `W`/`H` = `DAT_00a4885c`/`DAT_00a48860` (1024/768). Everything below is confirmed-by-code unless marked [S] (strong inference) or [?].

## 0. Class map (constructor addresses from the init list `0x46F3A0`; the "Loading X" string precedes the constructor)

| Interface | ctor | | Interface | ctor |
|---|---|---|---|---|
| main_game (HUD) | 0x6F94F0 | | message_log | 0x6E0E40 |
| option_menu | 0x73BA80 | | upgrade | 0x6E6080 |
| save_menu (save+load) | 0x74CB10 | | scenario_start | 0x75F580 |
| game_over | 0x6B6C10 | | scenario_end | 0x755840 |
| objective_menu (mission brief) | 0x71D2D0 | | buy | 0x6C2120 |
| ingame_menu | 0x6F2D70 | | kill | 0x6DF0F0 |
| main_menu | 0x628B00 (widget) / 0x709090 | | quick_save | 0x6E33E0 |
| critical attack | 0x45F860 | | quit | 0x6E4650 |
| popup_window | 0x62A670 (centered 311x150: `((W-0x137)/2,(H-0x96)/2)`) | | ending | 0x6CE100 |
| inventory | 0x6D65D0 | | short_message | 0x6E4F10 |
| unit_attribute (F1) | 0x6F5FE0 | | letter | 0x6E04C0 |
| attack_combo | 0x6EF3D0 | | victory / vict | 0x6E89A0 / 0x6E68F0 |
| military_balance | 0x4AF4C0 | | intro | 0x6D5A70 |
| cut_scene | 0x6CA090 (draw 0x6CA230) | | generic_message | 0x6D2330 |
| message_array | 0x46C360 | | barrack / workshop / armory | 0x6BC530 / 0x6E8F40 / 0x6B9870 |
| command_prompt | 0x45B590 | | remap_key | 0x4CAE70 |
| help_box | 0x6B8D50 | | in_game_menu_bg | 0x6F1940 |
| generic_popup | 0x6D3940 | | credits | 0x6B4F30 |
| minimap | 0x70E1D0 (draw 0x70E500) | | | |

**Important correction:** `0x6CA230` (listed in g8/the task as "minimap") is the **cut_scene** interface draw (letterbox/blit), and `0x6C4070` is the **buy/shop** window. The minimap is the class at `0x70E1D0` (draw `0x70E500`).

---

## 1. Q4.14 (Esc, `DAT_00A500C2`, pause-capable interfaces)

### 1.1 `DAT_00A500C2` = `sys+0x3A` = current game mode  [CONFIRMED]
- `sys` object is at `0xA50088` (`FUN_0042F930` and the pause code read `sys+0x44` at `0xA500CC`, saved speed `sys+0x48` = `0xA500D0`, running flag `sys+0x4A` = `0xA500D2`).
- The only writer is the mode switch `0x499540` (`MOV byte ptr [ECX+0x3A],DL` at `0x499625`); there is no direct store, which is why xrefs only show reads. Docs 01/02 already name the field; g8's "no writer found" is resolved.
- Readers and what they test: `0x4E5FC0` world update runs only when mode `!= 5` (5 is never entered, so this is always true); `0x4CF0F0` (play 3D sound) returns 0 when mode == 12 (loading); `0x751750`/options/save pages use `mode == 9` (in-mission) to shift every layout up by **48 px** (`local_c = -0x30`) and `mode != 1` guards (mode 1 is only a one-frame hop). So **the options/save/objective screens have two layouts: main-menu (y as listed) and in-mission (all y - 48)**.

### 1.2 Esc handling  [CONFIRMED]
Esc is tested as virtual key **0x1B** with `FUN_006218C0(0x1B, 0, -1, 0, 0, 0)` (key/widget hit test, argument 1 = VK code) inside each interface's own per-frame handler. Interfaces with an Esc test (count of tests): armory `0x6BB420`, barrack `0x6BF630`, generic_popup `0x6D5120` (the Yes/No confirm), message_log `0x6E1250`, workshop `0x6EC480`, **ingame_menu `0x6F3C90`**, main_menu `0x70A370`, objective_menu `0x720CA0 / 0x724210 / 0x7277A0 / 0x72C740 / 0x730150`, campaign/strategy screens `0x734120 / 0x736120 / 0x7380B0 / 0x73A320`, options `0x73D830 / 0x7413E0 / 0x742C80 / 0x745B10 (x2) / 0x74A700`, save/load `0x74F230` (7 tests).
- **Ingame menu (`0x6F3C90`, the g8 open point):** `if (FUN_006218C0(0x1B,...) != 0 || FUN_006F5A70() != 0) { +0x1AE2 = 0; FUN_006F38A0(); return 1 }` = Esc, or the toggle result of the page dispatcher (same hotkey again), closes the menu. Other buttons set `DAT_00A52934` = requested page (4 = load, 3 = save, 6 = brief, 7 = log) then run the same close `0x6F38A0` (which opens the requested page after close).
- **Options (`0x73CC00` page switcher):** on any sub-page (video/audio/input/game/remap) Esc calls `FUN_0073CC00(0)` = back to the options main page; on the main page Esc closes the menu (`0x73D830`). Remap page Esc calls `0x4CC220` (cancel remap) then returns to the input page (`0x73CC00(3)`).

### 1.3 Pause rule and the pause-capable interfaces
Pause = `SetSpeed(0)` with the single saved slot `DAT_00A500D0/D2`, as in g8. Identity of the six unidentified open/close functions (nearest class constructor):

| Fn | Interface | Evidence |
|---|---|---|
| `0x6C0310` | **barrack** (ctor `0x6BC530`; `i_barr` source, 100 px row pitch, `att_r/y/b` sprites) | class range 0x6BC530..0x6C2120 |
| `0x6ED3E0` | **workshop** (`i_work.cpp`, `workshop_*_help.txt`) | class range 0x6E8F40..0x6EF3D0 |
| `0x6BA4B0/0x6BA810` | **armory** (`armory_b/armory_f`) | range 0x6B9870..0x6BC530 |
| `0x6C8D00` | **buy / shop** window (`i_buy.cpp`, drawn by `0x6C4070`) | range 0x6C2120..0x6CA090 |
| `0x6E3890` | **quick_save / quit confirmation** (QSAVE; Yes/No via generic_popup `0x6D5120/0x6D5370`, resumes with the `DAT_00A500D2` pattern) | range 0x6E33E0..0x6E4650 **Correction 2026-12-13 (i55 Q4):** 0x6E3890 is the quick-LOAD confirmation only (QSAVE|1 popup); the in-game menu quit confirm is in 0x6F3C90 and WM_CLOSE has none. See [i55](i55-open-rules.md). |
| `0x73DB40`, `0x73C9D0` | **options menu** (per-frame / open) | option_menu class |
| `0x751750` | **save/load menu per-frame** (class `0x74CB10`; 10 slot widgets of 0x346 bytes, `+0x4B05` open flag, mode-9 `-0x30` shift) - not scenario end | decompile |
| `0x45B8B0/0x45B930` | **command_prompt** (ctor `0x45B590`) | class |
| `0x6E09D0/0x6E0900` | letter | class `0x6E04C0` |
| `0x7226A0 (+0x721270, 0x724E00)` | mission brief (objective_menu) | g8 |
| `0x6E19B0 (+0x6E13C0)` | message log | g8 |
| `0x6F7E90 (+0x6F7F20)` | unit_attribute (F1) | g8 |
| `0x6F3C90 / 0x6F43E0` | ingame menu | g8 |

Not pausing (no `0xA500D2` touch): HUD, minimap, kill panel, short_message, generic_message, military balance, attack combo/critical windows, "In Game Objective" overlay (key id 0x2E).

---

## 2. Q1.17 / Q1.16: options widgets -> CONFIG.DAT object (`CFG` = `0xA57FB8`, file offset == object offset)

### 2.1 Page structure (`FUN_0073CC00(page)` = close current + open requested; `+0x121` = current page, `0x73CA80` = Esc/close handler)

| Page | Title (OPTMENU id) | open / close / update-apply | Widgets |
|---|---|---|---|
| 0 main | OPTIONS (34) | ctor `0x73BA80` | 4 buttons VIDEO(35) AUDIO(36) INPUT(37) GAME(38) hit rect `(256,62)-(768,126)` each, BACK(39) at (462,712)-(562,742) |
| 1 video | VIDEO OPTIONS | `0x74BC50` / `0x74C2E0` / apply `0x74A700`, ctor `0x748B10` | see 2.3 |
| 2 audio | AUDIO OPTIONS | `0x741CD0` / `0x7420E0` / `0x7413E0`, ctor `0x740440` | see 2.2 |
| 3 input | INPUT OPTIONS | `0x747BC0` / `0x7480E0` / `0x745B10`, ctor `0x7435E0` | see 2.4 |
| 4 game | GAME OPTIONS | `0x743170` / `0x7433D0` / `0x742C80`, ctor `0x742470` | see 2.5 |
| 5 remap keys | REMAP KEYS | `0x748540` / `0x748830` / `0x745B10` page==5 | 7-way category combo + 10 key rows |

All pages have DEFAULT(33) / BACK(39) (some pages CONFIRM 31 / CANCEL 32). Changes are **applied live** (each handler writes the CFG byte and calls the engine setter immediately); there is no deferred "apply"; CONFIRM/CANCEL on the remap page only. The main-page close handler `0x73CA80` writes the input method (`CFG+0x6B`) and calls `FUN_0042E040(mode,0)` to switch the control scheme (when not in RTS mode `DAT_00A5B9F8 == 4`, else it writes `DAT_00A5B9FC`).

### 2.2 Audio (ctor `0x740440`), widget rect labels slide to x = -100 / controls x = 448 (0x1C0), y list below is the label hit rect (x1,y1) at the 1024x768 main-menu layout (subtract 48 in mission)

| Label (id) | Control | CFG offset | Type / range | Default | Live effect |
|---|---|---|---|---|---|
| Music Volume (3) y=243 | slider `0x75FAB0` (101 steps, 0..100) at (448, 236) | **+0x3A** (u16) | 0..100 | **77 (0x4D)** | `0x59B150(v)` -> `AL gain = v * 0.01` (`_DAT_009D5344 = 0.01f`) on the music source |
| Environmental Volume (30) y=295 | slider at (448, 288) | **+0x3C** (u16) | 0..100 | **39 (0x27)** | `0x586620(v)` 3 environmental sources, gain v*0.01 |
| Sound Volume (4) y=347 | slider at (448, 340) | **+0x41** (u16) | 0..100 | **100** | `0x45F6B0(v)` loops 12 SFX slots (`1..12`), gain v*0.01; also re-applied when pause ends (`SetSpeed`) |
| 3D Sound (5) y=399 | 2-way radio Off(2)/On(1) at (448, 392) | **+0x43** (u8) | sel1 = Off -> 0, sel2 = On -> 1 | **1** | `0x454000(2)` -> `alDistanceModel(AL_LINEAR_DISTANCE_CLAMPED 0xD002)`; Off -> `alDistanceModel(0)` (AL_NONE) |
| DEFAULT (33) rect (387,712)-(487,742) | resets 0x3A=77, 0x3C=39, 0x41=100, 0x43=1 | | | | |
| BACK (39) (537,712)-(637,742) | | | | | |

`+0x3E` (u16, default 100) has **no widget and no reader** (Q1.16: dead, "voice volume" slot).

### 2.3 Video (ctor `0x748B10`, apply `0x74A700`): label x -612..-100 slide to -100; controls at x=448

| Label (id) y | Control | CFG | Mapping | Default | Effect |
|---|---|---|---|---|---|
| Brightness (22) 243 | slider 0..100 | **+0xA8** f32 | `(s - 50) * 0.02` (`0x3F947AE147AE147B`) -> -1.0..+1.0; init slider from stored value | **-0.2** (`0xBE4CCCCD`) | `0x602A50` gamma ramp |
| Contrast (23) 295 | slider 0..100 | **+0xAC** f32 | `s <= 50: s*0.01 + 0.5` (`_DAT_009D8C38 = 0.01`, `_DAT_009D3E18 = 0.5`); `s > 50: (s-50)*0.04 + 1.0` (`9DF770 = 0.04`, `9CF5E8 = 1.0`) -> 0.5..3.0 | **1.1** (`0x3F8CCCCD`) | `0x602AD0` |
| Gamma (24) 347 | slider 0..100 | **+0xB0** f32 | `s<=50: s*0.01+0.5`; `51..75: (s-50)*0.08 + 1.0` (`9DF7A0`); `>=76: (s-75)*0.12 + 3.0` (`9DF750 = 0.12`, `9D0758 = 3.0`) -> 0.5..6.0 | **1.0** | `0x602B50`; clamp thresholds `_DAT_009CF784 = 1.0`, `9CF798 = 3.0` select the ramp branch |
| Draw Distance (25) 399 | slider 0..20 (21 steps) | **+0x98** i32 | `v = s * 0x3C00 / 20 + 0x401` (1025..16385); init slider = `(v - 0x401) * 20 / 0x3C00` | **0x2001 (8193)** | also stored to `_DAT_00A48CD4` (float view distance) unless mode == 1 |
| Dynamic Grass (28) 451 | radio Off(2)/On(1) | **+0x9F** u8 | sel -> (sel==2) | by CPU (see below) | |
| Dynamic Grass Draw Distance (26) 503 | slider 0..100 | **+0xA0** i32 | `v = s * 20` (0..2000); `v == 0` forces grass off (`+0x9F = 0`), `v > 0` after being 0 turns it on | 500 / `((mhz-700)*11/0x514+5)*100` / 1600 by CPU speed (corrected by i38: the 800 written first is always overwritten) | |
| Dynamic Grass Draw Density (27) 555 | slider 0..100 | **+0xA4** i32 | raw | 50 / 30 / `((mhz-700)*5/0x514+3)*10` / 80 | |
| Shadow (29) 607 | 4-way radio No/Low/Medium/High Shadow (18..21) | **+0x9C** u8 | sel-1 -> 0..3 | 1 (<1000 MHz), 2 (<1501), else 3 | `0x5EE140(level != 0)` |

CPU-dependent defaults are in `0x45A010` (`mhz = DAT_00A485EC:F0 / 1e6`): shadows `<1001 -> 1`, `<1501 -> 2`, else 3; water reflection `+0x9D` = `mhz >= 1001`; bump water `+0x9E` = 1; grass on `+0x9F = mhz >= 701`.

### 2.4 Input (ctor `0x7435E0`, apply `0x745B10`)

| Label (id) y | Control | CFG | Mapping | Default |
|---|---|---|---|---|
| Input Method (15) 243 | 3-way radio Keyboard(12) / Keyboard & Mouse(13) / Gamepad-Joystick(14, only if a joystick is present `*DAT_00A51806 != 0`) | **+0x6B** i32 | sel1 -> **0**, sel2 -> **3**, sel3 -> **1** | **3** (keyboard+mouse) |
| Mouse Sensitivity (16) 295 | slider 21 steps (0..20), `0x75FAB0` | **+0x6F** f32 | `sens = (s - 10) / 10.0` (`_DAT_009CFC20 = 10.0`), stored through `Input::SetSens(0x432250)` into **input object `+0xE1`**, clamped to **[-1.0, +1.0]** | **0.0** (slider 10) |
| Invert Mouse (17) 347 | radio Normal(47) / Inverted(48) | **+0x73** u8 | sel-1 (0 normal, 1 inverted); in 3rd-person mouse look the pitch sign is `local_50 = (+0x73 == 0) ? 1 : -1` | 0 |
| Riding Camera Rotation Angle (49) 399 | slider 0..180 (0xB4+? 181 steps) | **+0x76** f32 | slider value directly (degrees) | **90.0** (`0x42B40000`) |
| Riding Mode (52) 451 | radio Mode A(53) / Mode B(54) | **+0x74** u8 | sel-1 | 0 |
| (remap category combo) | 7 entries Movement(40) Control(41) Command(42) Menus(43) Onscreen Indicators(44) Camera Control(50) Miscellaneous(56) | UI-only | | 0 |
| REMAP KEYS (11) button (212,712)-(362,742) | opens page 5 | | | |

**Mouse sensitivity math (settles most of Q2.30):** `sens = Input+0xE1 in [-1,1]`, default **0.0**.
- Third-person/fps mouse yaw+pitch (`0x42BCD0`): `k = ((sens + 1.0) * 0.7 + 0.2) * 0.08` (doubles `0x9CFA00 = 0.7`, `0x9CF9F0 = 0.2`, float `0x9CF9E8 = 0.08`), i.e. k = 0.016 (sens -1) .. 0.072 (sens 0) .. 0.128 (sens +1) per mouse count, then times `DAT_00A516F8/F4` (mouse dx/dy) and `_DAT_009CF884` (about 0.0174533, deg to rad: bytes `35 FA 8E 3C`).
- Camera-turn mouse path (`0x43F000`): `k = ((sens + 1.0) * 0.7 + 0.2) * 0.005 * dt_ms` (floats `0x9CFC7C = 0.7`, `0x9CFBB4 = 0.2`, `0x9CFC78 = 0.005`, `dt = DAT_00A500B6` ms), applied as `__ftol(mouse_dx(DAT_00A516DC) * k)` (truncated per poll).
So the Go default Sens 0.5 [H] should be **0.0** with this scale and the multiplier `(sens+1)*0.7+0.2`.

### 2.5 Game (ctor `0x742470`, apply `0x742C80`)

| Label (id) y | Control | CFG | Mapping | Default |
|---|---|---|---|---|
| Game Level (46) 243 | 4-way radio Easy(6) Normal(7) Hard(8) Very Hard(51) | **+0x0A** u8 | sel-1 = 0..3 | not set in the defaults function (zero -> Easy until the new-game flow sets it) [S] |
| Melee Auto-Targeting (55) 295 | radio On(1) / Off(2) | **+0x75** u8 | sel-1: **On = 0, Off = 1** (raw value 1 means Off; reader `0x434270` enables on 0, confirmed by i30a) | 0 (On) |

### 2.6 Other CONFIG bytes written by the defaults function `0x45A010` (no options widget; final values after helpers `0x45A8B0/0x45A950`)
`+0x33=1, +0x34=5, +0x35(u16)=3, +0x37=2 (tooltip level [S]), +0x38=0, +0x39=1, +0x3E(u16)=100, +0x40=1, +0x44..+0x48=1, +0x49=0, +0x4A..+0x4E=1, +0x4F(u32)=20, +0x53(u32)=0, +0x57=100, +0x5B=100, +0x5F=90, +0x63=100, +0x67=70, +0x7A=0, +0x7E=0, +0x82/0x86/0x8A/0x8E = 1024/768/32/60, +0x92=1, +0x93=2, +0x94=3, +0x95=5, +0x96=1, +0x97=1`. None of these has an options-widget writer (searched every store into `0xA57FB8..0xA58ABC` in `0x6B4000..0x761FFF`); they are HUD/aux toggles changed by hotkeys or never. Not changeable from the UI: keep them at these defaults. `+0xB4/+0xB5` key-binding blob is edited only by the remap page (`0x4CBA40` set binding, `0x4CC380` default, `0x4CB410(device)` clear).

---

## 3. Q3.21: `.map` marker records (PARTIAL)

- **Loader NOT located (historical; corrected by i2 / i35: the loader is `0x71BF10`).** The file is not opened by the stage loader `0x4F2F80` (extensions there: `.PFD .POR .STG .PLN .GRI .cm .trk`), by `minires.cpp` (`0x71B6A0` builds minimap **tile** images named `...z<level>r<row>c<col>` from the `INTERFAC` file, nothing to do with `.map`), nor by any UI class. No `".map"` literal exists; the extension is assembled elsewhere.
- **Meaning [S, strong]:** the records are **script-addressable minimap icons**. `S1L1_tactic.sce` calls `FUNC("set_minimap_icon_display_enable", "fcampS1L1", 1)` / `"ecampS1L1", 0` (camp captured toggles friendly vs enemy icon; script function table entries `{argc=2,id=0x17A,"set_minimap_icon_display_enable"}`, `{argc=1,id=0x17B,"get_minimap_icon_display_enable"}`, 60-byte stride at `0xA1FAA8`). So `name` is the script handle, `icon` is a **MAPICON** sprite name (verified in `INTERFAC.SET`: `Fcamp, e_camp, Fcastle, Fpotion, siege ... mapicon`), the marker is shown only while its enable flag is set.
- Fields: `x, y` = **world coordinates** [S] (the placeholder camp at (12000, 14000) lies outside the S1L1 play area, i.e. "not placed"; the castle is at (8116, 726)); third int `v` = icon radius/size or hit radius in world units (castle 2000, camps 170) [?]. Marker -> screen is the same transform as units on the minimap (`0x70E500`/`0x70FBE0`): minimap panel `FRAME` sprite at **(W-215, 6)**, map render target blitted at **(W-211, 10)** size **199 x 199** (`0xC7`), rotation case 0..3 (`+0x2B`: 0 = north up, 1/2/3 = 90 deg steps with the formulas in `0x716BE0`), zoom factor `(zoomLevel-1)*_DAT_009CF77C` (level 1 = 0.25), scale = tile pixel width / tile world width (`+0x21/+0x25` or `+0x29/+0x2D` per layer). Hero offset from `0x4FEDB0`. Waypoints use sprite `WP_FAR` (`0x718540`, layer 8).
- Unverified: which transform the `.map` icons use and the units of `v`. Needs the script-VM handler for id `0x17A` (jump-table dispatch, not reachable by xrefs); recommend a runtime check or reading the VM dispatch (`0x41xxxx` script call switch).
- 162-byte `*w.map` records: unverified. (i35 3.3: the reader has no 162-byte form; `S2L1w.map` is mis-parsed by the original.)

---

## 4. Q4.13: per-interface coordinates

How to read the appendix (section 6): `SPR | x | y | layer | sprite`, `TXT | x | y | layer | text-source`, `TXTB/TXTW | x1 | y1 | x2 | y2 | layer` (boxed/wrapped text), `HIT | x1 | y1 | x2 | y2 | callback` (clickable rect), `BTN | x | y | atlas | normal | pressed`, `W2 | x | y | sprite | atlas` (static widget sprite), `SLIDE | x | y | speedbits` (target of a slide animation; `0x455AC000` = 1163575296 = 3500.0 px/s, `0x477FFF00` = 65535.0 = instant, `1133903872 = 0x43960000` = 300.0 px/s, `1114636288 = 0x42700000` = 60.0 px/s; the 4th slide argument `0xC4BB8000` = -1500.0 is the deceleration). `local_8[0]/local_c[0]` are the parent widget's resolved x/y (the widget rect from the matching `W2/HIT`); `param_2` = layer. `W` = 1024, `H` = 768. Expressions use the decompiler's literal form, only hex converted to decimal. Layers: HUD 9/8, modal 6, menus 1/2/3.

### 4.1 Key facts distilled (the rest is in the appendix). CONFIDENCE: numbers are exact from code; the role of each slide target / which sprite is which widget is [S]. Q4.13 overall is PARTIAL: ~34 classes extracted as raw rows, only the interfaces below are interpreted; the rest (victory, ending, credits, intro, message log, scenario start/end, upgrade, kill, letter, workshop, inventory, unit_attribute detail, attack combo) need the appendix rows read per class.

**Options menu** (all `y` values minus 48 when `mode == 9`): main page title FRAME at (460,108) (page 0; `0x6C`), LONGBAR decor at (0,180) and (0,712); 4 page buttons at x=256 sliding in with delays 500/550/600/650 ms to y = 560/480/400/320 (target order of the four widgets, button i -> y listed by `0x73CC00 case 0`) [confirmed by i38: VIDEO 320, AUDIO 400, INPUT 480, GAME 560]; BACK to (462,712) (`0x1CE`); button slide speed 3500 px/s, sound `BUTTON_SLIDE_MANY`. Sub-page: title FRAME `0x1CC` = x 460 at y = 108 (video page: `0x6C`), -100/-204/-48/... for the other sub-pages (each page parks it differently), labels slide to x = -100 (rect 512x56) at the y's of 2.2-2.5 (243, 295, 347, 399, 451, 503, 555, 607: pitch 52), controls (sliders/radios, 448 wide start) at x = 448, y = label y - 7 (descending order `0x1BC, 0x188, 0x154, 0x120, 0xEC` = 444, 392, 340, 288, 236 for 5 rows), bottom row DEFAULT/BACK at y = 712 (video/audio: DEFAULT x=387, BACK x=537, 100x30 each; input page: BACK-left CONFIRM (212), DEFAULT (437), CANCEL (662), each 150x30), title bar x=460 (y per page: video 108, audio -100, game -204, input -48; these are the resting y in `0x741CD0/0x743170/0x747BC0/0x74BC50`, i.e. pages 2-4 park it off-screen top, page 1 shows it). Label rects are 512x56 (`x1=-612..-100`), control widgets are 0x1C0 (448) px and 0x3E (62) px tall (corrected by i37 section 6: the controls are 464x52; 448 and 62 are the initial x and y; "radios" are the two-arrow spinner `0x6B29B0`).

**Save/load menu** (ctor `0x74CB10`): FRAME at (128, -648 -> slides down to its resting y), LONGBAR (-1024, 180) and (1024, 712), `IN_BG` (286, 722), `IN_FRAME` (228, 712) = description entry; 10 slot buttons of 0x346 size at x=116, row pitch 40 starting y=300 (`0x12C + i*0x28`), page text "PAGE %1d OF %2d", detail pane at x = 612 (0x264): title text box rows at y = 0x230..0x291 + local_c (file info labels), detail text x2 = 912 (0x390). Texts: SAVE(1) LOAD(2) DELETE(3) CONFIRM(4) CANCEL(5) SAVE A GAME(6) "Are you sure ... delete" (7) "Enter description here" (8) SAVE NEW(9) BACK(19) LOAD A SAVED GAME(20) MISSION:(21) PAGE(22) FILE INFORMATION(23) SAVED DATE(24) SAVED TIME(25).

**Game over** (`0x6B6C10`, `0x6B7160`): three hit rects at ((W-800)/2 + 300, (H-600)/2 + 480/520/560) size 200x24 (= x 412..612, y 564/604/644); text wrap box ((W-800)/2+60, (H-600)/2+366)-(+740, +502); sprite glow `GGLOW`. Buttons `MBUT_OT/OV/DW/CON` drawn by `0x6B82D0`.

**Buy / shop** (`0x6C4070`, centered 800x600 at (112,84)): background sprite at (112,84), gold icon (128, 548), gold number (313, 552), item name boxes (412,100)-(564,140) and (684,100)-(836,140), `portrait` windows (`0x6C3690`) at (120,92) and (120,308); name boxes (172,260)-(276,292) and (172,476)-(276,508); buttons "o" (open) at (188,620), "c" (close) at (215,620).

**Armory** (`0x6B9870/6BA4B0`): frame (28,248), title (centered), arrows at (iVar-2-w, 13) / (x+2+w, 13), `fancybar` (156,236), LONGBAR (0,712), bottom button hit rect ((W-250)/2,712)-(+249,742); slide-in to frame (28,248), (52,292), (52,464), (156,236), (0,712); slide-out targets (-472,248), (-448,292), (-448,464), (-344,236), (1024,712) at 3500 px/s.

**Barrack** (`0x6BC530`): row pitch **100** (`y = 104 + 100*i`, i < 5), unit portraits BTN at x=472 (slide in from 548 at speed 300), arrows `aw_r_ot`/`aw_l_ot` at (492, y+20/+52), detail pane hit (1024,91)-(1384,671) slides to x = 635, list hit (36,-100)-(548,0) slides to (36, 104+100*i), bottom hit rects (651,702)-(807,746) and (814,702)-(970,746) (two buttons 156x44).

**Victory/Vict/Ending/Credits/Intro, message log, scenario start/end, upgrade, kill, letter, minimap, unit_attribute, in_game_menu, main_game**: see the appendix tables; main_game, F1 panel, ingame menu and main menu are fully covered by g8 and are repeated there only as raw rows.

### 4.2 What is NOT here
Text strings for message-log/short-message come from `t_interf.txr` sections `MSGLOG`, `SMS`, `MESSAGE`; fonts are runtime handles (`*puVar` from `0x42A260(r,g,b,a)` colour objects; font object `DAT_00a51608`), not resolvable statically. Slide speeds as floats: `0x455AC000 = 3500.0`, `0x45F00000 = 7680.0`, `0x43960000 = 300.0`, `0x42700000 = 60.0`; the `DELAY` helper `0x61F1B0(idx, 6.0f|4.0f|12.0f, 0, 0, delay_ms)` sets per-widget start delay (500, 550, 600, 650, 700, 750 ms staggering, 50 ms per row).

---

## 5. GO CHANGE summary
1. `internal/ui/options.go`: implement the 4 pages + remap with the exact CFG offsets, ranges, defaults, slider->value formulas of section 2; apply live; `Esc` backs out to the previous page, then closes.
2. Replace Go's `Sens` default 0.5 by 0.0 on the [-1,1] scale and use multiplier `(sens+1)*0.7+0.2` (see 2.4).
3. Add a `GameMode` byte test: in-mission (9) options/save/objective layouts are shifted up by 48 px.
4. Esc = VK 0x1B tested per interface; ingame menu closes on Esc or on the toggle hotkey.
5. Pause-capable interface list per 1.3.
6. `.map` markers: parse as in g8, treat `name` as the script handle for `set_minimap_icon_display_enable`, `icon` as MAPICON sprite; x/y world units [S]; keep markers hidden until the script enables them [S].

---

## 6. Appendix: raw extracted draw/ctor/slide calls (1024x768, `W`=1024, `H`=768), grouped by interface class (nearest preceding constructor); `fn` = containing function


#### ?
```
  fn 006b4700
     SPR | *(undefined2 *)(param_1 + 9) | *(undefined2 *)(param_1 + 11) | param_2 | iVar1
     TXT | (int)*(short *)(param_1 + 9) + (int)*(short *)(param_1 + 822) | (int)*(short *)(param_1 + 11) + (int)*(short *)(param_1 + 824) | param_2 | param_1 + 551
  fn 006b49b0
     SPR | (int)sVar1 + (int)*(short *)(param_1 + 29) | uVar4 + (int)*(short *)(param_1 + 31) | param_2 | param_1 + 84 + local_10 * 19
     SPR | sVar1 | uVar4 & 65535 | param_2 | param_1 + 84
     TXT | (int)*(short *)(param_1 + 9) + (int)*(short *)(param_1 + 29) + (int)*(short *)(param_1 + 174) | (int)*(short *)(param_1 + 11) + (int)*(short *)(param_1 + 31) + local_1c * *(short 
```

#### credits
```
  fn 006b4f30
     W2 | 0 | 0 | &DAT_009dd910 | &DAT_00a54c10
     W2 | 252 | 136 | &DAT_009dd90c | &DAT_00a54c10
     W2 | 252 | 136 | &DAT_009dd908 | &DAT_00a54c10
     W2 | 252 | 136 | &DAT_009dd904 | &DAT_00a54c10
     W2 | 252 | 136 | &DAT_009dd900 | &DAT_00a54c10
     W2 | 252 | 136 | &DAT_009dd8fc | &DAT_00a54c10
  fn 006b56b0
     SLIDE | iVar3 | local_10 | 1114636288 | 
     SLIDE | local_20 | 136 - local_1c | 1114636288 | 
  fn 006b5e60
     SPR | 0 | 0 | 1 | &DAT_009dd910
     SPR | 0 | 0 | 1 | &DAT_009dd9f4
     SPR | 0 | 0 | 1 | &DAT_009dd9f0
     SPR | 0 | 0 | 1 | &DAT_009dd9ec
     SPR | 0 | 0 | 1 | "bg1_mask"
     SPR | 0 | 0 | 1 | "bg2_mask"
     SPR | 0 | 0 | 1 | "bg3_mask"
     SPR | 0 | 0 | 1 | "bg4_mask"
     SPR | 0 | 0 | 1 | "border"
     SPR | 372 | 24 | 1 | &DAT_009dd9fc
     SPR | 316 | 112 | 1 | &DAT_009dd9f8
     TXTB | 316 | 112 | 707 | 135 | 1
```

#### game_over
```
  fn 006b6c10
     HIT | (W + -800) / 2 + 300 | (H + -600) / 2 + 480 | (W + -800) / 2 + 500 | (H + -600) / 2 + 504 | &LAB_00402c6b
     HIT | (W + -800) / 2 + 300 | (H + -600) / 2 + 520 | (W + -800) / 2 + 500 | (H + -600) / 2 + 544 | &LAB_00402c6b
     HIT | (W + -800) / 2 + 300 | (H + -600) / 2 + 560 | (W + -800) / 2 + 500 | (H + -600) / 2 + 584 | &LAB_00402c6b
  fn 006b7160
     SPR | local_c & 65535 | local_14 | 2 | &DAT_009dda4c
     SPR | local_c & 65535 | local_14 | 2 | &DAT_009dda44
     SPR | local_c - 20 | local_14 + -20 | 2 | "GGLOW"
     TXTW | (W + -800) / 2 + 60 | (H + -600) / 2 + 366 | (W + -800) / 2 + 740 | (H + -600) / 2 + 502 | 2
  fn 006b82d0
     SPR | local_8[0] | local_c[0] | param_2 | "MBUT_OV"
     SPR | local_8[0] | local_c[0] | param_2 | "MBUT_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "MBUT_DW"
     SPR | local_8[0] + -4 | local_c[0] + -4 | param_2 | "MBUT_CON"
     TXTB | local_8[0] + local_78 | local_c[0] + local_74 | local_10[0] | local_14[0] | param_2
     SPR | uVar1 & 65535 | *(short *)(param_1 + 11) + 1 | param_2 | "MBUT_MOT"
     SPR | (short)uVar1 + 25 + local_28 | *(short *)(param_1 + 11) + 1 | param_2 | "MBUT_MOT"
     TXTB | local_8[0] + local_88 | local_c[0] + local_84 | local_10[0] | local_14[0] | param_2
     TXTB | local_8[0] + local_80 | local_c[0] + local_7c | local_10[0] | local_14[0] | param_2
```

#### help_box
```
  fn 006b8db0
     SPR | local_90 | param_3 | param_6 | "des_p_ul"
     SPR | sVar6 | param_3 | param_6 | "des_p_u"
     SPR | sVar7 | param_3 | param_6 | "des_p_ur"
     SPR | local_90 | sVar8 | param_6 | "des_p_l"
     SPR | sVar6 | sVar8 | param_6 | "des_p_c"
     SPR | sVar7 | sVar8 | param_6 | "des_p_r"
     SPR | local_90 | sVar2 | param_6 | "des_p_bl"
     SPR | sVar6 | sVar2 | param_6 | "des_p_b"
     SPR | sVar7 | sVar2 | param_6 | "des_p_br"
     TXTW | local_90 + 20 | local_94 + 8 | local_90 + 228 | local_94 + 40 | param_6
     TXTW | local_90 + 13 | local_94 + 44 | local_90 + 235 | local_94 + 44 + (int)(short)(sVar1 + 3) | param_6
```

#### armory
```
  fn 006b9870
     W2 | 28 | 248 | "frame" | &DAT_00a45d10
     W2 | 28 | 248 | "frame_bg" | &DAT_00a45d10
     W2 | local_1c | 7 | "title" | &DAT_00a45d10
     W2 | (iVar4 + -2) - (int)*(short *)(iVar2 + 52) | 13 | "l_arrow" | &DAT_00a45d10
     W2 | local_24 + 2 + (int)local_20 | 13 | "r_arrow" | &DAT_00a45d10
     W2 | 0 | 0 | &DAT_009dd910 | &DAT_00a45d10
     W2 | 0 | 0 | &DAT_009dd9f4 | &DAT_00a45d10
     W2 | 0 | 712 | "LONGBAR" | &DAT_00a45d10
     HIT | (W + -250) / 2 | 712 | (W + -250) / 2 + 249 | 742 | &LAB_00404f11
     W2 | 156 | 236 | "fancybar" | &DAT_00a45d10
  fn 006ba4b0
     SLIDE | 28 | 248 | 1163575296 | 
     SLIDE | 52 | 292 | 1163575296 | 
     SLIDE | 52 | 464 | 1163575296 | 
     SLIDE | 156 | 236 | 1163575296 | 
     SLIDE | 0 | 712 | 1163575296 | 
     SLIDE | (W + -250) / 2 | 712 | 1163575296 | 
  fn 006bb160
     SLIDE | -472 | 248 | 1163575296 | 
     SLIDE | -448 | 292 | 1163575296 | 
     SLIDE | -448 | 464 | 1163575296 | 
     SLIDE | -344 | 236 | 1163575296 | 
     SLIDE | 1024 | 712 | 1163575296 | 
     SLIDE | (W + -250) / 2 + 1024 | 712 | 1163575296 | 
  fn 006bb420
     SLIDE | -472 | 248 | 1163575296 | 
     SLIDE | -448 | 292 | 1163575296 | 
     SLIDE | -448 | 464 | 1163575296 | 
     SLIDE | -344 | 236 | 1163575296 | 
     SLIDE | 1024 | 712 | 1163575296 | 
     SLIDE | (W + -250) / 2 + 1024 | 712 | 1163575296 | 
  fn 006bbcd0
     SPR | __ftol(iVar4,param_2,&DAT_009ddb9c,&DAT_00a45d10,uVar2) | iVar4 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_80 | local_c[0] + -1 + local_7c | local_10[0] | local_14[0] + -1 | param_2
     TXTB | local_8[0] + local_88 | local_c[0] + -1 + local_84 | local_10[0] | local_14[0] + -1 | param_2
     SPR | (((int)local_8[0] + (int)local_10[0]) - (int)sVar1) / 2 + -20 | local_c[0] + 8 | param_2 | &DAT_009ddb9c
     SPR | ((int)local_10[0] + (int)sVar1 + (int)local_8[0]) / 2 + 6 | local_c[0] + 8 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_70 | local_c[0] + -1 + local_6c | local_10[0] | local_14[0] + -1 | param_2
```

#### barrack
```
  fn 006bc530
     W2 | 0 | 0 | &DAT_009ddbcc | &DAT_00a5cf88
     HIT | 1024 | 91 | 1384 | 671 | &LAB_00406901
     HIT | 312 | 7 | 708 | 35 | &LAB_004034ef
     HIT | 36 | -100 | 548 | 0 | &LAB_0040657d
     BTN | 472 | local_18 * 100 + 104 | &DAT_00a5cf88 | "ia_ov" | "ia_ov"
     BTN | 492 | local_18 * 100 + 124 | &DAT_00a48f60 | "aw_r_ot" | "aw_r_dw"
     BTN | 492 | local_18 * 100 + 156 | &DAT_00a48f60 | "aw_l_ot" | "aw_l_dw"
     HIT | 651 | 702 | 807 | 746 | &LAB_0040986d
     HIT | 814 | 702 | 970 | 746 | &LAB_0040986d
  fn 006bdea0
     TXT | *(short *)(*(int *)(*(int *)(local_8 + 12) + local_12c * 4) + 9) + 96 | *(short *)(*(int *)(*(int *)(local_8 + 12) + local_12c * 4) + 11) + 16 | 3 | local_110
     SPR | sVar1 | local_13c | 3 | "att_r"
     SPR | sVar1 | *(short *)(*(int *)(*(int *)(local_8 + 12) + local_12c * 4)  | 3 | "att_y"
     SPR | sVar1 | local_13c | 3 | "att_b"
     TXT | local_138 | local_13c | 3 | thunk_FUN_004ddac0()
     SPR | local_138 | local_13c | 3 | "ICON_1"
     SPR | local_138 | local_13c | 3 | local_120
     SPR | local_138 | *(short *)(*(int *)(*(int *)(local_8 + 12) + local_12c * 4)  | 3 | "ICON_2"
     SPR | *(short *)(*(int *)(local_8 + 40) + 9) + 256 | *(short *)(*(int *)(local_8 + 40) + 11) + 412 | 3 | &DAT_009ddc38
     SPR | *(short *)(*(int *)(local_8 + 40) + 9) + 256 | *(short *)(*(int *)(local_8 + 40) + 11) + 472 | 3 | &DAT_009ddc38
     SPR | sVar9 | sVar1 | 3 | "CITIZEN"
     SPR | sVar9 | sVar1 | 3 | local_110
  fn 006bf630
     SLIDE | 548 | local_18 * 100 + 104 | 1133903872 | 
     SLIDE | 568 | local_18 * 100 + 124 | 1133903872 | 
     SLIDE | 568 | local_18 * 100 + 156 | 1133903872 | 
     SLIDE | 472 | local_18 * 100 + 104 | 1133903872 | 
     SLIDE | 492 | local_18 * 100 + 124 | 1133903872 | 
     SLIDE | 492 | local_18 * 100 + 156 | 1133903872 | 
  fn 006bfe00
     SLIDE | 36 | local_14 * 100 + 104 | 1163575296 | 
     SLIDE | 635 | 91 | 1163575296 | 
     SLIDE | 36 | -100 | 1163575296 | 
     SLIDE | 1024 | 91 | 1163575296 | 
  fn 006c0570
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009ddc8c
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009ddc94
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009ddc9c
     SPR | local_8[0] + 5 | local_c[0] + 8 | param_2 | "CHECK"
     SPR | local_8[0] + 5 | local_c[0] + 8 | param_2 | "CROSS"
     TXT | local_8[0] + 40 + local_68 | local_c[0] + 10 + local_64 | param_2 | param_1 + 551
  fn 006c0c00
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009ddcb0
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009ddcb8
     SPR | local_8[0] + 92 | local_c[0] + 40 | param_2 | "graybar"
     TXT | local_8[0] + 96 | local_c[0] + 48 | param_2 | thunk_FUN_004ddb30(uVar1)
     TXT | local_8[0] + 200 | local_c[0] + 48 | param_2 | thunk_FUN_004ddb60(uVar1)
     TXT | local_8[0] + 304 | local_c[0] + 48 | param_2 | thunk_FUN_004ddb90(uVar1)
     TXT | local_8[0] + 408 | local_c[0] + 48 | param_2 | thunk_FUN_004ddbc0()
  fn 006c1180
     SPR | local_8[0] | local_c[0] | param_2 | "FRAME"
     SPR | local_8[0] + 19 | local_c[0] + 15 | param_2 | "titlebar"
     TXT | local_8[0] + 23 | local_c[0] + 17 | param_2 | thunk_FUN_004ddbf0(uVar1)
     SPR | local_8[0] + 19 | local_c[0] + 115 | param_2 | "goldbar"
     SPR | local_8[0] + 19 | local_c[0] + 127 | param_2 | "titlebar"
     TXT | local_8[0] + 23 | local_c[0] + 129 | param_2 | thunk_FUN_004ddc20(uVar1)
     SPR | local_8[0] + 19 | local_c[0] + 247 | param_2 | "goldbar"
     SPR | local_8[0] + 19 | local_c[0] + 259 | param_2 | "titlebar"
     TXT | local_8[0] + 23 | local_c[0] + 261 | param_2 | iVar2 + 61
     SPR | local_8[0] + 19 | local_c[0] + 287 | param_2 | "titlebar"
     TXT | local_8[0] + 23 | local_c[0] + 289 | param_2 | thunk_FUN_004ddc50(local_b0)
     SPR | local_8[0] + 19 | local_c[0] + 410 | param_2 | "goldbar"
     SPR | local_8[0] + 19 | local_c[0] + 422 | param_2 | "titlebar"
     TXT | local_8[0] + 23 | local_c[0] + 424 | param_2 | thunk_FUN_004ddc90(uVar1)
     SPR | local_8[0] + 19 | local_c[0] + 470 | param_2 | "goldbar"
     SPR | local_8[0] + 19 | local_c[0] + 482 | param_2 | "titlebar"
     TXT | local_8[0] + 23 | local_c[0] + 484 | param_2 | thunk_FUN_004dda60(uVar1)
  fn 006c1c70
     SPR | local_8[0] | local_c[0] | param_2 | "TITLE"
     SPR | (((int)local_8[0] + (int)local_10[0]) - (int)sVar1) / 2 + -72 | local_c[0] + 4 | param_2 | "L_ARROW"
     SPR | ((int)local_10[0] + (int)sVar1 + (int)local_8[0]) / 2 + 4 | local_c[0] + 4 | param_2 | "R_ARROW"
     TXTB | local_8[0] | local_c[0] + -1 | local_10[0] | local_14[0] + -5 | param_2
```

#### buy
```
  fn 006c2120
     BTN | (W + -800) / 2 + 76 | (H + -600) / 2 + 536 | local_14[1] | "o_out" | "o_down"
     BTN | (W + -800) / 2 + 103 | (H + -600) / 2 + 536 | local_14[1] | "c_out" | "c_down"
  fn 006c3690
     SPR | (W + -800) / 2 + 8 | (H + -600) / 2 + 8 | 6 | "portrait"
     SPR | (W + -800) / 2 + 8 | (H + -600) / 2 + 224 | 6 | "portrait"
     TXTB | (W + -800) / 2 + 60 | (H + -600) / 2 + 176 | (W + -800) / 2 + 164 | (H + -600) / 2 + 208 | 6
     TXTB | (W + -800) / 2 + 60 | (H + -600) / 2 + 392 | (W + -800) / 2 + 164 | (H + -600) / 2 + 424 | 6
  fn 006c4070
     SPR | (W + -800) / 2 | (H + -600) / 2 | 6 | &DAT_009dddc0
     SPR | (W + -800) / 2 + 16 | (H + -600) / 2 + 464 | 6 | thunk_FUN_00417d90(uVar10,uVar9,uVar12,uVar13,uVar14,uVar15,
     NUM | (W + -800) / 2 + 201 | (H + -600) / 2 + 468 | 6 | thunk_FUN_0058fca0(*(undefined4 *)(local
     TXTW | (W + -800) / 2 + 300 | (H + -600) / 2 + 16 | (W + -800) / 2 + 452 | (H + -600) / 2 + 56 | 6
     TXTW | (W + -800) / 2 + 572 | (H + -600) / 2 + 16 | (W + -800) / 2 + 724 | (H + -600) / 2 + 56 | 6
     TXT | local_1c8 | local_1cc | 6 | thunk_FUN_004dce00(((int)sVar1 - *(int *
     TXT | local_1c8 | local_1cc & 65535 | 6 | thunk_FUN_004e1360(local_1c4[1]),1
     TXT | local_264 & 65535 | local_268 | 6 | thunk_FUN_004dce00(((int)sVar1 - *(int *
     TXT | local_264 | local_268 | 6 | thunk_FUN_004e1360(local_260[1]),1
```

#### ending
```
  fn 006ce100
     W2 | -745 | -53 | "good1" | &DAT_00a45d00
     SLIDE | -745 | -53 | 1065353216 | 
     SLIDE | 40 | 20 | 1065353216 | 
     W2 | 365 | 291 | &DAT_009dde18 | &DAT_00a45d00
  fn 006ce450
     SLIDE | -745 | -53 | 1065353216 | 
     SLIDE | -109 | -67 | 1065353216 | 
     SLIDE | 400 | -300 | 1107558400 | 
     SLIDE | -745 | -453 | 1065353216 | 
     SLIDE | -45 | -53 | 1107558400 | 
     SLIDE | 450 | 768 | 1065353216 | 
     SLIDE | 450 | 460 | 1110704128 | 
     SLIDE | -743 | -519 | 1065353216 | 
     SLIDE | 60 | 768 | 1065353216 | 
     SLIDE | 60 | -300 | 1109131264 | 
     SLIDE | -399 | -53 | 1065353216 | 
     SLIDE | -399 | -453 | 1107296256 | 
     SLIDE | 237 | 0 | 1065353216 | 
     SLIDE | -58 | -53 | 1065353216 | 
     SLIDE | -53 | -53 | 1065353216 | 
     SLIDE | -745 | -502 | 1112014848 | 
     SLIDE | 450 | 460 | 1112014848 | 
     SLIDE | -55 | -278 | 1065353216 | 
     SLIDE | -744 | -278 | 1105199104 | 
     SLIDE | 65 | 768 | 1065353216 | 
     SLIDE | 65 | -300 | 1108082688 | 
     SLIDE | -740 | -277 | 1065353216 | 
     SLIDE | -58 | -277 | 1106247680 | 
     SLIDE | 50 | 460 | 1065353216 | 
     SLIDE | -399 | -514 | 1065353216 | 
     SLIDE | -53 | -70 | 1065353216 | 
     SLIDE | -399 | -530 | 1065353216 | 
     SPR | 0 | 0 | 1 | "mask_t"
     SPR | 0 | 640 | 1 | "mask_b"
  fn 006d19e0
     SLIDE | -745 | -53 | 1065353216 | 
     SLIDE | 40 | 20 | 1065353216 | 
     SLIDE | -109 | -67 | 1065353216 | 
     SLIDE | 400 | 768 | 1065353216 | 
  fn 006d1d30
     SLIDE | -745 | -53 | 1065353216 | 
     SLIDE | 40 | 20 | 1065353216 | 
```

#### generic_message
```
  fn 006d23b0
     SPR | 384 | 100 | 6 | &DAT_009de028
     SPR | 384 | 100 | 6 | "BORDER"
     TXTW | 392 | 106 | 652 | 162 | 6
```

#### generic_popup
```
  fn 006d3940
     BTN | 0 | 0 | &DAT_00a57f10 | &DAT_009de02c | &DAT_009de034
  fn 006d3cb0
     SPR | param_3 | short)param_4 | param_2 | "FRAME_TL"
     SPR | param_3 + 48 | short)param_4 | param_2 | "FRAME_T"
     SPR | param_3 + -48 + (int)local_14 | short)param_4 | param_2 | "FRAME_TR"
     SPR | param_3 | param_4 + 48 | param_2 | "FRAME_L"
     SPR | param_3 + 48 | param_4 + 48 | param_2 | "FRAME_C"
     SPR | param_3 + -48 + (int)local_14 | param_4 + 48 | param_2 | "FRAME_R"
     SPR | param_3 | param_4 + -48 + (int)local_18 | param_2 | "FRAME_BL"
     SPR | param_3 + 48 | param_4 + -48 + (int)local_18 | param_2 | "FRAME_B"
     SPR | param_3 + -48 + (int)local_14 | param_4 + -48 + (int)local_18 | param_2 | "FRAME_BR"
     TXTW | param_3 + 48 | local_38 | param_3 + -48 + (int)local_14 | (int)local_38 + (int)local_1c | param_2
     SPR | param_3 + 48 | local_38 + 8 | param_2 | "GOLDBAR"
     TXTW | param_3 + 48 | local_38 | param_3 + -48 + (int)local_14 | ((param_4 + local_18) - (-(uint)(*local_8 != 0) & 20)) + -60 | param_2
     SPR | param_3 + 48 | sVar1 + -12 | param_2 | "GOLDBAR"
  fn 006d53a0
     SPR | local_8[0] | local_c[0] | param_2 | "CBUT_OV"
     SPR | local_8[0] + -4 | local_c[0] + -4 | param_2 | "CBUT_CON"
     SPR | local_8[0] | local_c[0] | param_2 | "CBUT_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "CBUT_DW"
     TXTB | local_8[0] + local_64 | local_c[0] + local_60 | local_10[0] | local_14[0] | param_2
     TXTB | local_8[0] + local_6c | local_c[0] + local_68 | local_10[0] | local_14[0] | param_2
```

#### inventory
```
  fn 006d6740
     SPR | 324 | 8 | 1 | "PANEL"
     SPR | 340 | 32 | 1 | "INVENTBG"
     TXT | 468 | 304 | 1 | thunk_FUN_004e1360(*(undefined2 *)(*(int
     TXT | local_4a0 | local_4a4 & 65535 | 1 | thunk_FUN_004dce00(((int)sVar1 - *(int *
     TXT | local_4a0 & 65535 | local_4a4 | 1 | thunk_FUN_004e1360(local_49c[1]),1
     TXT | local_4b0 | local_4b4 | 1 | thunk_FUN_004dce00(((int)sVar1 - *(int *
     TXT | local_4b0 | local_4b4 & 65535 | 1 | thunk_FUN_004e1360(local_4ac[1]),1
     TXT | local_4c0 | local_4c4 & 65535 | 1 | thunk_FUN_004dce00(((int)sVar1 - *(int *
```

#### kill
```
  fn 006df180
     SPR | 428 | 8 | 6 | "panel"
     SPR | 428 | 8 | 6 | &DAT_009de1b8
     SPR | 428 | 8 | 6 | "ficon"
     SPR | 428 | 8 | 6 | "hicon"
     SPR | 428 | 8 | 6 | "ticon"
     SPR | 428 | 8 | 6 | &DAT_009ddc38
     TXTB | 500 | 12 | 592 | 36 | 6
     SPR | 428 | local_20 | 6 | "panel"
     SPR | 428 | local_20 | 6 | &DAT_009de1b8
     SPR | 428 | local_20 | 6 | "ficon"
     SPR | 428 | local_20 | 6 | "hicon"
     SPR | 428 | local_20 | 6 | "ticon"
     SPR | 428 | local_20 | 6 | &DAT_009ddc38
     TXTB | 500 | local_24 | 592 | local_24 + 24 | 6
```

#### letter
```
  fn 006e05a0
     SPR | (W + -628) / 2 | (H + -742) / 2 | 6 | &DAT_009ddbcc
     SPR | (W + -628) / 2 + 52 | (H + -742) / 2 + 88 | 6 | "e_seal"
     SPR | (W + -628) / 2 + 448 | (H + -742) / 2 + 556 | 6 | "f_seal"
```

#### message_log
```
  fn 006e0e40
     W2 | 1024 | 712 | "LONGBAR" | &DAT_00a48f60
     HIT | 462 | 712 | 561 | 742 | &LAB_00408c92
  fn 006e1130
     SPR | 72 | 136 | 2 | "cover"
  fn 006e1570
     BTN | 120 | 652 | *(undefined4 *)(param_1 + 21) | "aw_l_ot" | "aw_l_dw"
     BTN | 868 | 652 | *(undefined4 *)(param_1 + 21) | "aw_r_ot" | "aw_r_dw"
  fn 006e19b0
     SLIDE | 1024 | 712 | 1163575296 | 
     SLIDE | 0 | 712 | 1163575296 | 
  fn 006e22e0
     SPR | 104 | 152 | 2 | "page_l"
     TXT | 164 | 652 | 2 | thunk_FUN_004de120(param_2,local_68)
     SPR | 512 | 152 | 2 | "page_r"
     NUM | 857 | 652 | 2 | thunk_FUN_004de120(param_2,local_68)
     TXT | 124 | 160 | 2 | thunk_FUN_004de160((int)*local_20)
     NUM | 900 | 160 | 2 | thunk_FUN_004de160((int)*local_20)
     SPR | local_28 | sVar10 | 2 | "ICON_1"
     SPR | local_28 + 10 | sVar10 + 10 | 2 | *(undefined4 *)((int)local_20 + 27)
     SPR | local_28 | sVar10 | 2 | *(undefined4 *)((int)local_20 + 27)
     SPR | local_28 | sVar10 | 2 | "ICON_2"
  fn 006e2ab0
     SPR | __ftol(iVar4,param_2,&DAT_009ddb9c,&DAT_00a48f60,uVar2) | iVar4 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_80 | local_c[0] + -1 + local_7c | local_10[0] | local_14[0] + -1 | param_2
     TXTB | local_8[0] + local_88 | local_c[0] + -1 + local_84 | local_10[0] | local_14[0] + -1 | param_2
     SPR | (((int)local_8[0] + (int)local_10[0]) - (int)sVar1) / 2 + -20 | local_c[0] + 8 | param_2 | &DAT_009ddb9c
     SPR | ((int)local_10[0] + (int)sVar1 + (int)local_8[0]) / 2 + 6 | local_c[0] + 8 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_70 | local_c[0] + -1 + local_6c | local_10[0] | local_14[0] + -1 | param_2
```

#### quick_save
```
  fn 006e33e0
     W2 | -220 | 516 | "qs_bar" | param_1[1]
     W2 | -248 | 516 | "qlc_bar" | param_1[1]
     W2 | -248 | 516 | "ql_bar" | param_1[1]
  fn 006e3a90
     SLIDE | 0 | 516 | 1143930880 | 
     SLIDE | -220 | 516 | 0 | 
     SLIDE | -248 | 516 | 0 | 
```

#### quit
```
  fn 006e4650
     W2 | 0 | 128 | "bg_qm" | &DAT_00a47c98
  fn 006e47b0
     NUM | 1000 | 656 | 1 | thunk_FUN_004de0c0(uVar1)
     NUM | 1000 | 656 | 1 | thunk_FUN_004de0f0(uVar1)
```

#### short_message
```
  fn 006e4f10
     W2 | 0 | 516 | "QLC_BAR" | param_1[1]
  fn 006e5280
     SLIDE | 0 | 516 | 1160298496 | 
     SLIDE | 0 | 518 | 1160298496 | 
     SLIDE | -*(int *)(param_1 + 384) | 518 | 0 | 
     SLIDE | -*(int *)(param_1 + 384) | 516 | 0 | 
  fn 006e5700
     SLIDE | -*(int *)(param_1 + 384) | 518 | 1065353216 | 
     SLIDE | -*(int *)(param_1 + 384) | 516 | 1065353216 | 
```

#### upgrade
```
  fn 006e60f0
     TXT | local_18 | local_1c | 5 | local_5c
     TXT | local_18 + 300 | local_1c | 5 | local_5c
     TXT | local_18 | local_1c | 5 | iVar2 + 37
  fn 006e6490
     TXT | local_c | local_10 | 5 | iVar5 + 37
     TXT | local_c + 300 | local_10 | 5 | local_58
```

#### vict(ory-b)
```
  fn 006e68f0
     HIT | (W + -800) / 2 + 300 | (H + -600) / 2 + 520 | (W + -800) / 2 + 500 | (H + -600) / 2 + 544 | &LAB_0040984f
     HIT | (W + -800) / 2 + 300 | (H + -600) / 2 + 530 | (W + -800) / 2 + 500 | (H + -600) / 2 + 554 | &LAB_0040984f
     HIT | (W + -800) / 2 + 300 | (H + -600) / 2 + 570 | (W + -800) / 2 + 500 | (H + -600) / 2 + 594 | &LAB_0040984f
     HIT | (W + -800) / 2 + 300 | (H + -600) / 2 + 610 | (W + -800) / 2 + 500 | (H + -600) / 2 + 634 | &LAB_0040984f
  fn 006e6dc0
     SPR | iVar2 / 2 & 65535 | local_14 | 1 | &DAT_009dda4c
     SPR | uVar5 & 65535 | local_14 | 1 | &DAT_009dda44
     SPR | uVar5 & 65535 | local_14 | 1 | "GGLOW"
     SPR | uVar5 & 65535 | local_14 | 1 | &DAT_009dda4c
     TXTW | (W + -800) / 2 + 60 | (H + -600) / 2 + 366 | (W + -800) / 2 + 740 | (H + -600) / 2 + 502 | 1
  fn 006e80b0
     SPR | local_8[0] | local_c[0] | param_2 | "MBUT_OV"
     SPR | local_8[0] | local_c[0] | param_2 | "MBUT_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "MBUT_DW"
     SPR | local_8[0] + -4 | local_c[0] + -4 | param_2 | "MBUT_CON"
     TXTB | local_8[0] + local_78 | local_c[0] + local_74 | local_10[0] | local_14[0] | param_2
     SPR | uVar1 & 65535 | *(short *)(param_1 + 11) + 1 | param_2 | "MBUT_MOT"
     SPR | (short)uVar1 + 25 + local_28 | *(short *)(param_1 + 11) + 1 | param_2 | "MBUT_MOT"
     TXTB | local_8[0] + local_88 | local_c[0] + local_84 | local_10[0] | local_14[0] | param_2
     TXTB | local_8[0] + local_80 | local_c[0] + local_7c | local_10[0] | local_14[0] | param_2
```

#### victory
```
  fn 006e89a0
     BTN | 888 | 720 | param_1[7] | "ENEXT_OT" | 0
     BTN | 888 | 720 | param_1[7] | "1NEXT_OT" | 0
     BTN | 888 | 720 | param_1[7] | "2QUIT_OT" | 0
     BTN | 28 | 680 | param_1[7] | "2ES_OT" | 0
     BTN | 316 | 696 | param_1[7] | "2JOA_OT" | 0
```

#### workshop
```
  fn 006e8f40
     W2 | 0 | 0 | &DAT_009ddbcc | &DAT_00a5cf88
     HIT | 1024 | 91 | 1384 | 671 | &LAB_00405d53
     HIT | 312 | 7 | 708 | 35 | &LAB_0040897c
     HIT | 36 | -100 | 548 | 0 | &LAB_0040a3e4
     BTN | 472 | local_18 * 100 + 104 | &DAT_00a5cf88 | "ia_ov" | "ia_ov"
     BTN | 492 | local_18 * 100 + 124 | &DAT_00a48f60 | "aw_r_ot" | "aw_r_dw"
     BTN | 492 | local_18 * 100 + 156 | &DAT_00a48f60 | "aw_l_ot" | "aw_l_dw"
     HIT | 651 | 702 | 807 | 746 | &LAB_0040934f
     HIT | 814 | 702 | 970 | 746 | &LAB_0040934f
     HIT | 38 | 702 | 194 | 746 | &LAB_004074fa
  fn 006ea310
     TXT | *(short *)(*(int *)(*(int *)(local_8 + 12) + local_128 * 4) + 9) + 96 | *(short *)(*(int *)(*(int *)(local_8 + 12) + local_128 * 4) + 11) + 16 | 3 | local_10c
     SPR | local_130 | local_134 | 3 | "ICON_1"
     SPR | local_130 | local_134 | 3 | local_11c
     SPR | local_130 | local_134 | 3 | "ICON_2"
     SPR | sVar8 | *(short *)(*(int *)(*(int *)(local_8 + 12) + local_128 * 4)  | 3 | "att_r"
     SPR | sVar8 | local_134 | 3 | "att_y"
     SPR | sVar8 | *(short *)(*(int *)(*(int *)(local_8 + 12) + local_128 * 4)  | 3 | "att_b"
     TXT | local_130 | local_134 | 3 | thunk_FUN_004dde10()
     TXT | *(short *)(*(int *)(local_8 + 44) + 9) + 23 | *(short *)(*(int *)(local_8 + 44) + 11) + 480 | 3 | thunk_FUN_004ddd50(uVar3)
     SPR | *(short *)(*(int *)(local_8 + 44) + 9) + 256 | *(short *)(*(int *)(local_8 + 44) + 11) + 388 | 3 | &DAT_009ddc38
     SPR | *(short *)(*(int *)(local_8 + 44) + 9) + 256 | *(short *)(*(int *)(local_8 + 44) + 11) + 468 | 3 | &DAT_009ddc38
     TXT | *(short *)(*(int *)(local_8 + 44) + 9) + 23 | *(short *)(*(int *)(local_8 + 44) + 11) + 480 | 3 | thunk_FUN_004ddf90(uVar3)
     SPR | *(short *)(*(int *)(local_8 + 44) + 9) + 256 | *(short *)(*(int *)(local_8 + 44) + 11) + 388 | 3 | &DAT_009de3bc
     SPR | *(short *)(*(int *)(local_8 + 44) + 9) + 256 | *(short *)(*(int *)(local_8 + 44) + 11) + 468 | 3 | &DAT_009de3bc
     SPR | *(short *)(*(int *)(local_8 + 44) + 9) + 256 | *(short *)(*(int *)(local_8 + 44) + 11) + 388 | 3 | &DAT_009de3b4
     SPR | *(short *)(*(int *)(local_8 + 44) + 9) + 256 | *(short *)(*(int *)(local_8 + 44) + 11) + 468 | 3 | &DAT_009de3b4
     SPR | sVar8 | sVar7 | 3 | "ICON_1"
     SPR | sVar8 | sVar7 | 3 | local_11c
     SPR | sVar8 | sVar7 | 3 | "ICON_2"
  fn 006ec480
     SLIDE | 548 | local_20 * 100 + 104 | 1133903872 | 
     SLIDE | 568 | local_20 * 100 + 124 | 1133903872 | 
     SLIDE | 568 | local_20 * 100 + 156 | 1133903872 | 
     SLIDE | 472 | local_20 * 100 + 104 | 1133903872 | 
     SLIDE | 492 | local_20 * 100 + 124 | 1133903872 | 
     SLIDE | 492 | local_20 * 100 + 156 | 1133903872 | 
  fn 006ece80
     SLIDE | 36 | local_14 * 100 + 104 | 1163575296 | 
     SLIDE | 635 | 91 | 1163575296 | 
     SLIDE | 36 | -100 | 1163575296 | 
     SLIDE | 1024 | 91 | 1163575296 | 
  fn 006ed650
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009ddc8c
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009ddc94
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009ddc9c
     SPR | local_8[0] + 5 | local_c[0] + 8 | param_2 | "CHECK"
     SPR | local_8[0] + 5 | local_c[0] + 8 | param_2 | "CROSS"
     TXT | local_8[0] + 40 + local_68 | local_c[0] + 10 + local_64 | param_2 | param_1 + 551
  fn 006edce0
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009de438
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009de440
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009de448
     TXT | local_8[0] + 40 + local_58 | local_c[0] + 10 + local_54 | param_2 | param_1 + 551
  fn 006ee210
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009ddcb0
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009ddcb8
     SPR | local_8[0] + 92 | local_c[0] + 40 | param_2 | "graybar"
     TXT | local_8[0] + 96 | local_c[0] + 48 | param_2 | thunk_FUN_004dde40(uVar1)
     TXT | local_8[0] + 200 | local_c[0] + 48 | param_2 | thunk_FUN_004dde70(uVar1)
     TXT | local_8[0] + 304 | local_c[0] + 48 | param_2 | thunk_FUN_004ddea0(uVar1)
     TXT | local_8[0] + 408 | local_c[0] + 48 | param_2 | thunk_FUN_004dded0()
  fn 006ee790
     SPR | local_8[0] | local_c[0] | param_2 | "FRAME"
     SPR | local_8[0] + 19 | local_c[0] + 15 | param_2 | "titlebar"
     TXT | local_8[0] + 23 | local_c[0] + 17 | param_2 | thunk_FUN_004ddf00(uVar1)
     SPR | local_8[0] + 19 | local_c[0] + 115 | param_2 | "goldbar"
     SPR | local_8[0] + 19 | local_c[0] + 127 | param_2 | "titlebar"
     TXT | local_8[0] + 23 | local_c[0] + 129 | param_2 | thunk_FUN_004ddf30(uVar1)
     SPR | local_8[0] + 19 | local_c[0] + 386 | param_2 | "goldbar"
     SPR | local_8[0] + 19 | local_c[0] + 398 | param_2 | "titlebar"
     TXT | local_8[0] + 23 | local_c[0] + 400 | param_2 | thunk_FUN_004ddf60(uVar1)
     SPR | local_8[0] + 19 | local_c[0] + 466 | param_2 | "goldbar"
     SPR | local_8[0] + 19 | local_c[0] + 478 | param_2 | "titlebar"
  fn 006eee90
     SPR | local_8[0] | local_c[0] | param_2 | "TITLE"
     SPR | (((int)local_8[0] + (int)local_10[0]) - (int)sVar1) / 2 + -72 | local_c[0] + 4 | param_2 | "L_ARROW"
     SPR | ((int)local_10[0] + (int)sVar1 + (int)local_8[0]) / 2 + 4 | local_c[0] + 4 | param_2 | "R_ARROW"
     TXTB | local_8[0] | local_c[0] + -1 | local_10[0] | local_14[0] + -5 | param_2
```

#### attack_combo
```
  fn 006ef3d0
     BTN | 
  fn 006ef9e0
     SPR | 324 | 8 | 2 | "PANEL"
     SPR | 744 | 105 | 2 | "SRBAR"
     TXT | 352 | local_24 * 28 + 110 | 2 | (int)local_2c + 37
     TXT | local_34 | local_24 * 28 + 110 | 2 | &DAT_009d0540
     TXT | local_34 | local_24 * 28 + 110 | 2 | thunk_FUN_004cb5b0(local_30,12)
     TXT | local_34 | local_24 * 28 + 110 | 2 | thunk_FUN_004daba0()
     TXT | local_34 | local_24 * 28 + 110 | 2 | thunk_FUN_004cb5b0(local_30,4)
     TXT | local_34 | local_24 * 28 + 110 | 2 | &DAT_009dbb50
     TXT | local_34 | local_24 * 28 + 110 | 2 | thunk_FUN_004cb5b0(1,13)
     TXT | local_34 | local_24 * 28 + 110 | 2 | thunk_FUN_004cb5b0(local_30,14)
     TXT | local_34 | local_24 * 28 + 110 | 2 | thunk_FUN_004cb5b0(local_30,15)
     TXT | local_34 | local_24 * 28 + 110 | 2 | thunk_FUN_004cb5b0(local_30,18)
     TXT | local_34 | local_24 * 28 + 110 | 2 | &DAT_009d7a84
     TXTB | 617 | local_24 * 28 + 105 | 740 | local_24 * 28 + 127 | 2
     TXT | 352 | local_24 * 40 + 470 | 2 | local_5c + 37
     NUM | 706 | local_24 * 40 + 473 | 2 | local_15c
     SPR | 344 | 32 | 2 | &DAT_009de028
```

#### in_game_menu_bg
```
  fn 006f1940
     W2 | -512 | 0 | &DAT_009de534 | &DAT_00a460d8
     W2 | 1024 | 0 | "right" | &DAT_00a460d8
     W2 | 0 | -184 | &DAT_009de528 | &DAT_00a460d8
     W2 | 0 | 768 | "bottom" | &DAT_00a460d8
     W2 | 0 | 0 | "woodtex" | &DAT_00a460d8
     W2 | 40 | 24 | "sphere" | &DAT_00a460d8
     W2 | 0 | 0 | &DAT_009de504 | &DAT_00a460d8
     W2 | 0 | 0 | "titlebar" | &DAT_00a460d8
     W2 | 312 | 48 | "title" | &DAT_00a460d8
     W2 | 0 | 0 | "l_arrow" | &DAT_00a460d8
     W2 | 0 | 0 | "r_arrow" | &DAT_00a460d8
  fn 006f24d0
     SLIDE | 0 | 0 | 1168113664 | 
     SLIDE | 512 | 0 | 1168113664 | 
     SLIDE | 0 | 0 | 1147535360 | 
     SLIDE | 0 | 704 | 1134559232 | 
  fn 006f26e0
     SLIDE | -512 | 0 | 1168113664 | 
     SLIDE | 1024 | 0 | 1168113664 | 
     SLIDE | 0 | -184 | 1147535360 | 
     SLIDE | 0 | 768 | 1134559232 | 
  fn 006f28c0
     SLIDE | -512 | 0 | 1168113664 | 
     SLIDE | 1024 | 0 | 1168113664 | 
     SLIDE | 0 | -184 | 1147535360 | 
     SLIDE | 0 | 768 | 1134559232 | 
  fn 006f2ac0
     SLIDE | local_14 | 54 | 1065353216 | 
     SLIDE | local_18 | 54 | 1065353216 | 
```

#### ingame_menu
```
  fn 006f2d70
     HIT | 256 | -486 | 767 | -423 | &LAB_00407658
     HIT | 256 | -418 | 767 | -355 | &LAB_00407658
     HIT | 256 | -350 | 767 | -287 | &LAB_00407658
     HIT | 256 | -282 | 767 | -219 | &LAB_00407658
     HIT | 256 | -214 | 767 | -151 | &LAB_00407658
     HIT | 256 | -146 | 767 | -83 | &LAB_00407658
     HIT | 256 | -78 | 767 | -15 | &LAB_00407658
     HIT | 256 | -10 | 767 | 53 | &LAB_00407658
     W2 | 292 | -490 | "FRAME" | param_1[8]
     W2 | 1024 | 712 | "LONGBAR" | param_1[8]
     HIT | 462 | 712 | 561 | 742 | &LAB_0040607d
  fn 006f38a0
     SLIDE | 256 | -486 | 1163575296 | 
     SLIDE | 256 | -418 | 1163575296 | 
     SLIDE | 256 | -350 | 1163575296 | 
     SLIDE | 256 | -282 | 1163575296 | 
     SLIDE | 256 | -214 | 1163575296 | 
     SLIDE | 256 | -146 | 1163575296 | 
     SLIDE | 256 | -78 | 1163575296 | 
     SLIDE | 256 | -10 | 1163575296 | 
     SLIDE | 292 | -490 | 1163575296 | 
     SLIDE | 1024 | 712 | 1163575296 | 
  fn 006f43e0
     SLIDE | 292 | 110 | 1163575296 | 
     SLIDE | 256 | 590 | 1163575296 | 
     SLIDE | 256 | 522 | 1163575296 | 
     SLIDE | 256 | 454 | 1163575296 | 
     SLIDE | 256 | 386 | 1163575296 | 
     SLIDE | 256 | 318 | 1163575296 | 
     SLIDE | 256 | 250 | 1163575296 | 
     SLIDE | 256 | 182 | 1163575296 | 
     SLIDE | 256 | 114 | 1163575296 | 
     SLIDE | 0 | 712 | 1163575296 | 
  fn 006f4a10
     SLIDE | 256 | -486 | 1163575296 | 
     SLIDE | 256 | -418 | 1163575296 | 
     SLIDE | 256 | -350 | 1163575296 | 
     SLIDE | 256 | -282 | 1163575296 | 
     SLIDE | 256 | -214 | 1163575296 | 
     SLIDE | 256 | -146 | 1163575296 | 
     SLIDE | 256 | -78 | 1163575296 | 
     SLIDE | 256 | -10 | 1163575296 | 
     SLIDE | 292 | -490 | 1163575296 | 
     SLIDE | 1024 | 712 | 1163575296 | 
  fn 006f4c40
     SPR | local_8[0] | local_c[0] | param_2 | "CM_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "CM_OV"
     SPR | local_8[0] | local_c[0] | param_2 | "CM_DW"
     TXTB | local_8[0] + local_58 | local_c[0] + -2 + local_54 | local_10[0] | local_14[0] + -2 | param_2
     TXTB | local_8[0] + local_50 | local_c[0] + -2 + local_4c | local_10[0] | local_14[0] + -2 | param_2
  fn 006f5200
     SPR | __ftol(iVar4,param_2,&DAT_009ddb9c,&DAT_00a48f60,uVar2) | iVar4 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_80 | local_c[0] + -1 + local_7c | local_10[0] | local_14[0] + -1 | param_2
     TXTB | local_8[0] + local_88 | local_c[0] + -1 + local_84 | local_10[0] | local_14[0] + -1 | param_2
     SPR | (((int)local_8[0] + (int)local_10[0]) - (int)sVar1) / 2 + -20 | local_c[0] + 8 | param_2 | &DAT_009ddb9c
     SPR | ((int)local_10[0] + (int)sVar1 + (int)local_8[0]) / 2 + 6 | local_c[0] + 8 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_70 | local_c[0] + -1 + local_6c | local_10[0] | local_14[0] + -1 | param_2
```

#### unit_attribute
```
  fn 006f5fe0
     BTN | 0 | 0 | &DAT_00a57f30 | "ADD_OT" | "ADD_DW"
     BTN | 246 | 19 | param_1[2] | "CB_OT" | "CB_DW"
  fn 006f6280
     SPR | *local_34c + 8 | local_34c[1] + 8 | 1 | "highligh"
     SPR | 8 | 8 | 1 | &DAT_009de028
     SPR | 74 | 168 | 1 | "EXPBAR"
     SPR | 24 | 204 | 1 | thunk_FUN_00417d90(uVar5,uVar4,uVar7,uVar8,uVar9,uVar10,uVar
     TXTW | 36 | 31 | 264 | 102 | 1
     TXTB | 26 | 123 | 68 | 173 | 1
     NUM | 264 | 122 | 1 | thunk_FUN_004d69a0(*(undefined4 *)(local
     NUM | 264 | 143 | 1 | thunk_FUN_004dd520(local_504,0,0,0,0,106
     NUM | 264 | 143 | 1 | thunk_FUN_004d69a0(*(undefined4 *)(iVar2
     NUM | 264 | 210 | 1 | thunk_FUN_004d69a0(DAT_00a596c4,4)
     NUM | DAT_00a277dc + 8 | DAT_00a277de + 8 | 1 | thunk_FUN_00417d90(local_504,0,0,0,0,106
     NUM | DAT_00a277ec + 8 | DAT_00a277ee + 8 | 1 | thunk_FUN_00417d90(local_504,0,0,0,0,106
     NUM | DAT_00a277fc + 8 | DAT_00a277fe + 8 | 1 | thunk_FUN_0058fca0(uVar5,uVar6)
     NUM | DAT_00a2780c + 8 | DAT_00a2780e + 8 | 1 | thunk_FUN_0058fca0(uVar5,uVar6)
     NUM | DAT_00a2781c + 8 | DAT_00a2781e + 8 | 1 | thunk_FUN_0058fca0(uVar5,uVar6)
     NUM | DAT_00a2782c + 8 | DAT_00a2782e + 8 | 1 | thunk_FUN_0058fca0(uVar5,uVar6)
     NUM | (&DAT_00a277dc)[*(int *)(local_8 + 29) * 8] + 8 | (&DAT_00a277de)[*(int *)(local_8 + 29) * 8] + 8 | 1 | thunk_FUN_00417d90(local_504,0,0,0,0,106
     TXTB | 216 | 418 | 283 | 439 | 1
     TXTB | 216 | 446 | 283 | 469 | 1
     TXTB | 216 | 474 | 283 | 497 | 1
     TXTB | 216 | 501 | 283 | 524 | 1
     NUM | 264 | 540 | 1 | thunk_FUN_004e1360(*(undefined2 *)(local
     NUM | 264 | 560 | 1 | thunk_FUN_004e1360(*(undefined2 *)(local
  fn 006f7780
     BTN | 246 | 19 | *(undefined4 *)(param_1 + 8) | "CB_OT" | "CB_DW"
     BTN | 246 | 19 | *(undefined4 *)(param_1 + 8) | "WP_OT" | "WP_DW"
     BTN | 246 | 19 | *(undefined4 *)(param_1 + 8) | "CB_OTG" | "CB_DWG"
  fn 006f7f20
     BTN | 246 | 19 | *(undefined4 *)(param_1 + 8) | "WP_OT" | "WP_DW"
     BTN | 246 | 19 | *(undefined4 *)(param_1 + 8) | "CB_OT" | "CB_DW"
  fn 006f8970
     SPR | sVar1 | uVar4 & 65535 | param_2 | param_1 + 84
     SPR | (int)sVar1 + (int)*(short *)(param_1 + 29) | uVar4 + (int)*(short *)(param_1 + 31) | param_2 | param_1 + 84 + local_18 * 19
     TXT | (int)*(short *)(param_1 + 9) + (int)*(short *)(param_1 + 29) + (int)*(short *)(param_1 + 174) | (int)*(short *)(param_1 + 11) + (int)*(short *)(param_1 + 31) + local_24 * *(short 
```

#### main_game
```
  fn 006f94f0
     BTN | *(int *)(&DAT_009de64c + local_c * 4) + -800 + W | H + -90 | param_1[4] | "RESUMEOT" | "RESUMEDW"
  fn 006f9970
     SPR | 18 | H + -77 | 9 | &DAT_009cf2c4
  fn 006f9a60
     TXT | 823 | 220 | 9 | thunk_FUN_004dcb60(DAT_00a591d8)
  fn 006f9b60
     SPR | 0 | 21 | 9 | thunk_FUN_00703880(*(undefined4 *)(local_8 + 51))
     SPR | 0 | 104 | 9 | "SWORD"
     SPR | 46 | 114 | 9 | "SWORDBG"
     SPR | 47 | 114 | 9 | "EHPBAR"
     SPR | (short)local_1c + 47 | 114 | 9 | "EHPTIP"
     SPR | 67 | 114 | 9 | "EHPBAR"
     SPR | (short)local_18 + 67 | 114 | 9 | "EHPTIP"
     SPR | 0 | 80 | 9 | "SBASE"
     SPR | 8 | 60 | 9 | thunk_FUN_00703880(*(undefined4 *)(local_8 + 51))
     TXT | 8 | 130 | 9 | local_5c
     SPR | (short)local_64 + 67 | 114 | 9 | "EHPTIP"
     SPR | 8 | 60 | 9 | "TOWER"
     SPR | 8 | 60 | 9 | &DAT_009d4464
     SPR | 8 | 60 | 9 | &DAT_009d445c
     SPR | 8 | 60 | 9 | "WOODGATE"
     SPR | 8 | 60 | 9 | &DAT_009de8a8
     SPR | 8 | 60 | 9 | "TRUNK"
     SPR | 0 | H + -108 | 9 | "PANEL"
     SPR | 15 | H + -108 | 9 | thunk_FUN_00417d90(uVar12,uVar11,uVar14,uVar15,uVar16,uVar17
     SPR | 141 | H + -58 | 9 | "PHPBAR"
     SPR | 141 | H + -42 | 9 | "PEPBAR"
     SPR | 141 | H + -20 | 9 | "PLVLBAR"
     NUM | 242 | H + -61 | 9 | local_270
     NUM | 242 | H + -23 | 9 | local_270
     NUM | 242 | H + -45 | 9 | local_270
     TXTB | 104 | H + -24 | 123 | H + -13 | 9
     TXTB | 105 | H + -56 | 123 | H + -45 | 9
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(local_8 + 325)) + local_280) * 4) + -800 + W | H + -90 | 9 | "HR_FRAME"
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(local_8 + 325)) + local_280) * 4) + -780 + W | H + -140 | 9 | thunk_FUN_00417d90(uVar11,local_288,3,0,2,0,-1,-1, -1,-1,0,-
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(local_8 + 325)) + local_280) * 4) + -800 + W | H + -100 | 9 | thunk_FUN_00417d90(uVar11,local_288,3,0,2,0,-1,-1, -1,-1,0,-
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(local_8 + 325)) + local_280) * 4 ) + -794 + W | H + -21 | 9 | thunk_FUN_00417d90(uVar11,local_288,3,0,2,0,-1,-1, -1,-1,0,-
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(local_8 + 325)) + local_280) * 4) + -800 + W | H + -100 | 9 | thunk_FUN_00417d90(uVar11,local_288,3,0,2,0,-1,-1,-1, -1,0,-
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(local_8 + 325)) + local_280) * 4) + -780 + W | H + -140 | 9 | thunk_FUN_00417d90(uVar11,local_288,3,0,2,0,-1,-1,-1, -1,0,-
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(local_8 + 325)) + local_280) * 4) + -794 + W | H + -21 | 9 | thunk_FUN_00417d90(uVar11,local_288,3,0,2,0,-1,-1, -1,-1,0,-
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(local_8 + 325)) + local_280) * 4) + -798 + W | H + -25 | 9 | "CMBASE"
     SPR | *(int *)(&DAT_009de6cc + local_5c0 * 4) + *(int *)(&DAT_009de64c + ((8 - *(short *)(local_8 + 325)) + local_280) * 4) + -800 + W | H + -13 | 9 | "CMORAL"
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(local_8 + 325)) + local_280) * 4) + -800 + W | H + -100 | 9 | "CPTOP"
     SPR | *(int *)(&DAT_009de6ac + ((8 - *(short *)(local_8 + 325)) + local_280) * 4) + -800 + W + (int)sVar10 | H + -29 | 9 | &DAT_009de808
     SPR | *(int *)(&DAT_009de68c + ((8 - *(short *)(local_8 + 325)) + local_280) * 4) + -800 + W | H + -120 | 9 | thunk_FUN_00417d90(uVar11,local_288,3,0,2,0,-1,-1,-1, -1,0,-
     TXTB | *(int *)(&DAT_009de6e4 + ((8 - *(short *)(local_8 + 325)) + local_5ec) * 4) + -800 + W | H + -35 | *(int *)(&DAT_009de6e4 + ((8 - *(short *)(local_8 + 325)) + local_5ec) * 4) + -
  fn 006fe660
     SPR | __ftol() | H + -260 | 9 | "EXPTEXT2"
     SPR | __ftol() | H + -260 | 9 | "EXPTEXT"
     SPR | -(125 - sVar9) | H + -260 | 9 | "EXPTEXT2"
     SPR | sVar10 | sVar9 | 9 | thunk_FUN_00417d90(uVar12,uVar11,uVar14,uVar15,uVar16,uVar17
     SPR | sVar4 | sVar9 | 9 | thunk_FUN_00417d90(uVar12,uVar11,uVar16,uVar17,uVar18,uVar19
     SPR | sVar9 + -80 + (short)local_1dc * -80 | sVar10 + -320 | 9 | thunk_FUN_00417d90(uVar12,uVar11,uVar14,uVar15,uVar16,uVar17
  fn 006ffed0
     SPR | sVar14 | sVar15 | 9 | "LEVELUP0"
     SPR | sVar14 | sVar15 | 9 | "LEVELUP1"
     SPR | sVar14 | sVar15 | 9 | "LEVELUP2"
     SPR | sVar14 | sVar15 | 9 | "LEVELUP3"
     SPR | sVar8 | sVar14 | 9 | "LEVEL1"
     SPR | uVar6 | sVar14 | 9 | thunk_FUN_00417d90(uVar17,uVar13,uVar21,uVar22,uVar23,uVar24
     SPR | sVar5 | sVar14 | 9 | "LEVEL2"
     SPR | sVar5 | sVar14 | 9 | "LEVEL3"
  fn 00702740
     SPR | sVar10 | sVar11 | 9 | "COMBO0"
     SPR | sVar10 | sVar11 | 9 | "COMBO1"
     SPR | uVar4 | sVar11 + -31 | 9 | thunk_FUN_00417d90(uVar12,uVar9,uVar16,uVar17,uVar18,uVar19,
  fn 00704260
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(param_1 + 325)) + local_c) * 4) + -729 + W | H + -100 | 9 | "ARROW1"
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(param_1 + 325)) + local_c) * 4) + -729 + W | H + -92 | 9 | "ARROW2"
     SPR | *(int *)(&DAT_009de64c + ((8 - *(short *)(param_1 + 325)) + local_c) * 4) + -729 + W | H + -84 | 9 | "ARROW3"
  fn 00704810
     SPR | 0 | local_14 * 20 + 148 | 9 | "LIGHTBAR"
     SPR | 0 | local_14 * 20 + 148 | 9 | "DARKBAR"
     TXT | 5 | local_14 * 20 + 151 | 9 | thunk_FUN_00417d90(uVar4,-1,0,1,2,1,1065
     SPR | 0 | local_14 * 20 + 147 | 9 | &DAT_009deba4
  fn 00707e30
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009debd0
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009debd8
     SPR | (((int)local_8[0] + ((int)local_10[0] - (int)local_8[0]) / 2) - local_24 / 2) + -40 | local_c[0] + 12 | param_2 | "L_MARK"
     SPR | (int)local_8[0] + ((int)local_10[0] - (int)local_8[0]) / 2 + local_24 / 2 | local_c[0] + 12 | param_2 | "L_MARK"
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009debe8
     TXT | (((int)local_8[0] + ((int)local_10[0] - (int)local_8[0]) / 2) - local_24 / 2) + local_88 | local_c[0] + 11 + local_84 | param_2 | param_1 + 551
     TXT | (((int)local_8[0] + ((int)local_10[0] - (int)local_8[0]) / 2) - local_24 / 2) + local_80 | local_c[0] + 11 + local_7c | param_2 | param_1 + 551
  fn 00708760
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009debf0
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009debf8
     SPR | (((int)local_8[0] + ((int)local_10[0] - (int)local_8[0]) / 2) - local_24 / 2) + -73 | local_c[0] + 14 | param_2 | &DAT_009dec08
     SPR | (int)local_8[0] + ((int)local_10[0] - (int)local_8[0]) / 2 + 5 + local_24 / 2 | local_c[0] + 14 | param_2 | &DAT_009dec00
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009dec10
     TXT | (((int)local_8[0] + ((int)local_10[0] - (int)local_8[0]) / 2) - local_24 / 2) + local_88 | local_c[0] + 5 + local_84 | param_2 | param_1 + 551
     TXT | (((int)local_8[0] + ((int)local_10[0] - (int)local_8[0]) / 2) - local_24 / 2) + local_80 | local_c[0] + 5 + local_7c | param_2 | param_1 + 551
```

#### main_menu
```
  fn 00709090
     HIT | local_c + -512 | 224 | 500 | local_c + 296 | &LAB_0040a33f
     HIT | local_c + -512 | 300 | local_c | local_c + 372 | &LAB_0040a33f
     HIT | local_c + -512 | 376 | local_c | local_c + 448 | &LAB_0040a33f
     HIT | local_c + -512 | 452 | local_c | local_c + 524 | &LAB_0040a33f
     HIT | local_c + -512 | 528 | local_c | local_c + 600 | &LAB_0040a33f
     HIT | local_c + -512 | 224 | local_c | local_c + 272 | &LAB_004066e5
     HIT | local_c + -512 | 276 | local_c | local_c + 324 | &LAB_004066e5
     HIT | local_c + -512 | 328 | local_c | local_c + 376 | &LAB_004066e5
     HIT | local_c + -512 | 380 | local_c | local_c + 428 | &LAB_004066e5
     HIT | local_c + -512 | 432 | local_c | local_c + 480 | &LAB_004066e5
     W2 | 0 | 0 | &DAT_009dddc0 | *(undefined4 *)(param_1 + 49)
     W2 | -188 | 0 | "alab_l" | *(undefined4 *)(param_1 + 49)
     W2 | 1024 | 0 | "alab_r" | *(undefined4 *)(param_1 + 49)
     W2 | 0 | 0 | "alab_s" | *(undefined4 *)(param_1 + 49)
     W2 | 45 | 0 | "gold_l" | *(undefined4 *)(param_1 + 49)
     W2 | 755 | 0 | "gold_r" | *(undefined4 *)(param_1 + 49)
     W2 | -264 | 0 | "lea_l" | *(undefined4 *)(param_1 + 49)
     W2 | 1024 | 0 | "lea_r" | *(undefined4 *)(param_1 + 49)
     W2 | 32 | 0 | "sphere" | *(undefined4 *)(param_1 + 49)
     W2 | 240 | 744 | "stripe" | *(undefined4 *)(param_1 + 49)
     W2 | 1024 | 16 | "logo_bar" | *(undefined4 *)(param_1 + 49)
     W2 | 288 | 26 | &DAT_009dd9fc | *(undefined4 *)(param_1 + 49)
     W2 | -45 | 150 | &DAT_009dec18 | *(undefined4 *)(param_1 + 49)
  fn 0070a8b0
     TXTB | 0 | *(short *)(param_1 + 12613) + -8 | 1024 | *(short *)(param_1 + 12613) + 12 | 10
  fn 0070acb0
     SLIDE | 1024 | 16 | 1173356544 | 
     SLIDE | -264 | 0 | 1153957888 | 
     SLIDE | 1024 | 0 | 1153957888 | 
     SLIDE | -188 | 0 | 1150681088 | 
     SLIDE | 1024 | 0 | 1150681088 | 
     SLIDE | 0 | 0 | 1150681088 | 
     SLIDE | 836 | 0 | 1150681088 | 
     SLIDE | 0 | 0 | 1153957888 | 
     SLIDE | 760 | 0 | 1153957888 | 
     SLIDE | 0 | 16 | 1173356544 | 
     SLIDE | 0 | 224 | 1163575296 | 
     SLIDE | 0 | 300 | 1163575296 | 
     SLIDE | 0 | 376 | 1163575296 | 
     SLIDE | 0 | 452 | 1163575296 | 
     SLIDE | 0 | 528 | 1163575296 | 
     SLIDE | 0 | 276 | 1163575296 | 
     SLIDE | 0 | 328 | 1163575296 | 
     SLIDE | 0 | 380 | 1163575296 | 
     SLIDE | 0 | 432 | 1163575296 | 
     SLIDE | -512 | 224 | 1092616192 | 
     SLIDE | -512 | 300 | 1092616192 | 
     SLIDE | -512 | 376 | 1092616192 | 
     SLIDE | -512 | 452 | 1092616192 | 
     SLIDE | -512 | 528 | 1092616192 | 
     SLIDE | -512 | 276 | 1092616192 | 
     SLIDE | -512 | 328 | 1092616192 | 
     SLIDE | -512 | 380 | 1092616192 | 
     SLIDE | -512 | 432 | 1092616192 | 
  fn 0070d670
     SLIDE | -188 | 0 | 1144012800 | 
     SLIDE | 1024 | 0 | 1144012800 | 
     SLIDE | -264 | 0 | 1148682240 | 
     SLIDE | 1024 | 0 | 1148682240 | 
     SLIDE | 1024 | 16 | 1164967936 | 
     SLIDE | -512 | 224 | 1143930880 | 
     SLIDE | -512 | 300 | 1143930880 | 
     SLIDE | -512 | 376 | 1143930880 | 
     SLIDE | -512 | 452 | 1143930880 | 
     SLIDE | -512 | 528 | 1143930880 | 
     SLIDE | -512 | 276 | 1143930880 | 
     SLIDE | -512 | 328 | 1143930880 | 
     SLIDE | -512 | 380 | 1143930880 | 
     SLIDE | -512 | 432 | 1143930880 | 
```

#### minimap
```
  fn 0070e500
     SPR | W + -215 | 6 | 8 | "FRAME"
  fn 0070fbe0
     SPR | __ftol(uVar14) | __ftol(9,"!outbox",uVar12,uVar16,uVar24,uVar25,uVar26,uVar27 | 9 | "!outbox"
     SPR | __ftol(uVar21) | __ftol(9,uVar15) | 9 | thunk_FUN_00417d90(uVar12,uVar16,uVar27,uVar28,uVar29,uVar30
     SPR | __ftol(uVar15) | __ftol(9,uVar14) | 9 | thunk_FUN_00417d90(uVar12,uVar16,uVar26,uVar27,uVar28, uVar2
     SPR | __ftol(uVar15) | __ftol(9,uVar14) | 9 | thunk_FUN_00417d90(uVar12,uVar16,uVar26,uVar27,uVar28,uVar29
  fn 007141a0
     SPR | local_50 | local_54 | 10 | iVar12
     SPR | local_50 | local_54 | 10 | iVar9
  fn 00716010
     SPR | local_4c | local_50 & 65535 | 10 | iVar2
  fn 00718140
     SPR | __ftol(uVar10) | __ftol(9,uVar9) | 9 | thunk_FUN_00417d90(uVar21,uVar5,uVar16,uVar17,uVar18,uVar19,
  fn 00718540
     SPR | __ftol() | local_1d8 | 8 | "WP_FAR"
     TXT | local_1d4 | __ftol() | 8 | thunk_FUN_0058fca0(*param_6,1)
     SPR | __ftol(uVar12) | __ftol(9,uVar10) | 9 | thunk_FUN_00417d90(uVar22,uVar4,uVar20,uVar23,uVar11,uVar13,
     TXT | __ftol(uVar9) | __ftol(8,uVar22,uVar4,uVar14,uVar15,uVar16,uVar17,uVar18,uVa | 8 | thunk_FUN_0058fca0(*param_6,1)
  fn 0071a3b0
     SPR | local_1f0 + -211 + W | local_1f4 + 10 | 8 | thunk_FUN_00417d90(&DAT_00a528c8,uVar2,uVar11,uVar12,uVar13,
```

#### objective_menu
```
  fn 0071d2d0
     W2 | 0 | 132 | "LONGBAR" | &DAT_00a48f60
     SLIDE | -1024 | 132 | 1065353216 | 
     W2 | 0 | 664 | "LONGBAR" | &DAT_00a48f60
     SLIDE | 1024 | 664 | 1065353216 | 
     W2 | 25 | 184 | "TXT_FV" | &DAT_00a57f00
     SLIDE | -356 | 184 | 1065353216 | 
     HIT | 23 | local_18 * 40 + 220 | 383 | local_18 * 40 + 259 | &LAB_00402293
     HIT | 256 | 62 | 768 | 110 | &LAB_00404cbe
     HIT | 462 | 664 | 562 | 694 | &LAB_0040ac54
     HIT | 162 | 664 | 362 | 694 | &LAB_0040ac54
     HIT | 412 | 664 | 612 | 694 | &LAB_0040ac54
     HIT | 662 | 664 | 862 | 694 | &LAB_0040ac54
     HIT | 387 | 664 | 487 | 694 | &LAB_0040ac54
     HIT | 537 | 664 | 637 | 694 | &LAB_0040ac54
  fn 0071f690
     SPR | 8 | 24 | 2 | &DAT_009def44
     TXTB | 8 | 24 | 148 | 50 | 2
     TXTB | 8 | 44 | 148 | 80 | 2
     SPR | 876 | 24 | 2 | &DAT_009def44
     TXTB | 876 | 24 | 1016 | 50 | 2
     TXTB | 876 | 44 | 1016 | 80 | 2
     TXTB | *(undefined2 *)(*(int *)(local_8 + 68) + 9) | *(undefined2 *)(*(int *)(local_8 + 68) + 11) | iVar3 | *(short *)(*(int *)(local_8 + 68) + 11) + 30 | 2
  fn 007215f0
     SLIDE | -1024 | 132 | 1065353216 | 
     SLIDE | 1024 | 664 | 1065353216 | 
     SLIDE | -356 | 184 | 1065353216 | 
     SLIDE | 256 | 62 | 1065353216 | 
     SLIDE | 462 | 664 | 1065353216 | 
     SLIDE | 162 | 664 | 1065353216 | 
     SLIDE | 412 | 664 | 1065353216 | 
     SLIDE | 662 | 664 | 1065353216 | 
  fn 00721a60
     SLIDE | 256 | 62 | 1163575296 | 
     SLIDE | 462 | 664 | 1163575296 | 
     SLIDE | 256 | 588 | 1163575296 | 
     SLIDE | 256 | 525 | 1163575296 | 
     SLIDE | 256 | 462 | 1163575296 | 
     SLIDE | 256 | 399 | 1163575296 | 
     SLIDE | 256 | 336 | 1163575296 | 
     SLIDE | 256 | 273 | 1163575296 | 
     SLIDE | 256 | 210 | 1163575296 | 
     SLIDE | 0 | 132 | 1163575296 | 
     SLIDE | 0 | 664 | 1163575296 | 
     SLIDE | 162 | 664 | 1199570688 | 
     SLIDE | 412 | 664 | 1199570688 | 
     SLIDE | 662 | 664 | 1199570688 | 
     SLIDE | 537 | 664 | 1163575296 | 
     SLIDE | -1024 | 132 | 1163575296 | 
     SLIDE | 1024 | 664 | 1163575296 | 
     SLIDE | 387 | 664 | 1163575296 | 
  fn 00722990
     SPR | local_8[0] | local_c[0] | param_2 | "CS_DS"
     SPR | local_8[0] | local_c[0] | param_2 | "CS_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "CS_OV"
     SPR | local_8[0] | local_c[0] | param_2 | "CS_DW"
     TXTB | *(undefined2 *)(param_1 + 9) | *(undefined2 *)(param_1 + 11) | *(undefined2 *)(param_1 + 13) | *(short *)(param_1 + 15) + -8 | param_2
     SPR | *(short *)(param_1 + 9) + -32 + (512 - local_20) / 2 | *(short *)(param_1 + 11) + 17 | param_2 | "DIAMOND"
     SPR | *(short *)(param_1 + 9) + 10 + (local_20 + 512) / 2 | *(short *)(param_1 + 11) + 17 | param_2 | "DIAMOND"
  fn 00723020
     SPR | __ftol(iVar5,param_2,&DAT_009ddb9c,&DAT_00a48f60,uVar2) | iVar5 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_84 | local_c[0] + -1 + local_80 | local_10[0] | local_14[0] + -1 | param_2
     TXTB | local_8[0] + local_8c | local_c[0] + -1 + local_88 | local_10[0] | local_14[0] + -1 | param_2
     TXTB | local_8[0] + local_74 | local_c[0] + -1 + local_70 | local_10[0] | local_14[0] + -1 | param_2
  fn 00723870
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009debf0
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009debf8
  fn 00723c80
     BTN | 478 | 192 | &DAT_00a48f60 | "aw_u_ot" | "aw_u_dw"
     BTN | 478 | 609 | &DAT_00a48f60 | "aw_d_ot" | "aw_d_dw"
  fn 007240f0
     SPR | 0 | 0 | 6 | &DAT_009defbc
  fn 00724e00
     W2 | 1024 | 182 | "IMG_F" | &DAT_00a57f00
     W2 | 1024 | 482 | "TXT_FH" | &DAT_00a57f00
     BTN | 169 | 194 | &DAT_00a48f60 | "aw_u_ot" | "aw_u_dw"
     BTN | 169 | 620 | &DAT_00a48f60 | "aw_d_ot" | "aw_d_dw"
  fn 00725870
     TXTB | *(undefined2 *)(*(int *)(local_8 + 273) + 9) | *(undefined2 *)(*(int *)(local_8 + 273) + 11) | *(undefined2 *)(*(int *)(local_8 + 273) + 13) | iVar4 | 2
     SPR | 103 | local_c * 40 + 220 | 2 | "fancybar"
     TXTB | 103 | local_c * 40 + 220 | 303 | local_c * 40 + 256 | 2
     SPR | 31 | local_c * 40 + 217 | 2 | "icon_f"
     SPR | 31 | local_c * 40 + 217 | 2 | "box_bg"
     SPR | 31 | local_c * 40 + 217 | 2 | "icon_e"
     SPR | 31 | local_c * 40 + 217 | 2 | "icon_m"
     SPR | 570 | 202 | 2 | &DAT_009df150
     SPR | 570 | 202 | 2 | &DAT_009df148
     SPR | 570 | 202 | 2 | &DAT_009df140
     TXTB | 550 | 502 | 906 | 552 | 2
     SPR | local_20 | local_24 | 2 | local_98
     SPR | local_20 + 13 | local_24 + 44 | 2 | "hp_bg"
     SPR | local_20 + 15 | local_24 + 46 | 2 | &DAT_009d02f4
     TXT | 630 | 622 | 2 | local_88
     NUM | 826 | 622 | 2 | local_88
  fn 00728290
     SLIDE | 1024 | 182 | 1065353216 | 
     SLIDE | 1024 | 482 | 1065353216 | 
  fn 00728a90
     SLIDE | 25 | 184 | 1163575296 | 
     SLIDE | 550 | 182 | 1163575296 | 
     SLIDE | 550 | 482 | 1163575296 | 
  fn 00728d20
     SLIDE | -356 | 184 | 1163575296 | 
     SLIDE | 1024 | 182 | 1163575296 | 
     SLIDE | 1024 | 482 | 1163575296 | 
  fn 0072a180
     W2 | 444 | 180 | "frame" | &DAT_00a57bf8
     W2 | 0 | 160 | "joan_1" | &DAT_00a57bf8
     HIT | *(undefined2 *)(&DAT_009df184 + local_1c * 4) | 536 | *(int *)(&DAT_009df184 + local_1c * 4) + -1 + (int)*(short *)(iVar3 + 52) | *(short *)(iVar3 + 54) + 535 | &LAB_004017c6
  fn 0072a620
     SPR | 484 | 204 | 7 | "largebar"
     SPR | ((int)local_24 - (int)local_14) + -4 | local_1c + 206 | 7 | "large_la"
     TXT | (short)(((int)local_10 - (int)local_20) / 2) + 484 | 206 | 7 | thunk_FUN_004dc100(uVar10,uVar12,uVar13,
     SPR | local_24 + 4 + (int)local_20 | local_1c + 206 | 7 | "large_ra"
     TXT | local_24 | 217 | 7 | local_68
     SPR | 484 | 244 | 7 | "largebar"
     SPR | ((int)local_24 - (int)local_14) + -4 | local_1c + 246 | 7 | "large_la"
     TXT | local_24 | 246 | 7 | thunk_FUN_004dc130(uVar10,uVar12,uVar13,
     SPR | local_24 + 4 + (int)local_20 | local_1c + 246 | 7 | "large_ra"
     TXT | (short)(((int)local_10 - (int)local_20) / 2) + 484 | 255 | 7 | thunk_FUN_0058fca0(iVar9,4)
     SPR | 484 | 284 | 7 | "largebar"
     SPR | ((int)local_24 - (int)local_14) + -4 | local_1c + 286 | 7 | "large_la"
     TXT | (short)(((int)local_10 - (int)local_20) / 2) + 484 | 286 | 7 | thunk_FUN_004dc160(uVar10,uVar12,uVar13,
     SPR | local_24 + 4 + (int)local_20 | local_1c + 286 | 7 | "large_ra"
     TXT | local_24 | 295 | 7 | thunk_FUN_0058fca0(local_9c,4)
     SPR | 528 | 164 | 7 | "fancybar"
     TXTB | 528 | 164 | 816 | 204 | 7
     SPR | 488 | 327 | 7 | "goldbar"
     SPR | 488 | 436 | 7 | "goldbar"
     SPR | 484 | 336 | 7 | "smallbar"
     SPR | 488 | 348 | 7 | "small_a"
     NUM | 854 | 338 | 7 | thunk_FUN_004e1360(*(undefined2 *)(iVar2
     SPR | 484 | 368 | 7 | "smallbar"
     SPR | 488 | 380 | 7 | "small_a"
     TXT | 504 | 377 | 7 | thunk_FUN_004dc260(uVar10,uVar12,uVar13,
     NUM | 854 | 370 | 7 | thunk_FUN_0058fca0(local_a4,4)
     SPR | 484 | 400 | 7 | "smallbar"
     SPR | 488 | 412 | 7 | "small_a"
     TXT | 504 | 409 | 7 | thunk_FUN_004dc290(uVar10,uVar12,uVar13,
     NUM | 854 | 402 | 7 | thunk_FUN_004e1360(*(undefined2 *)(iVar2
     TXT | 568 | 468 | 7 | thunk_FUN_004dc190(uVar10,uVar12,uVar13,
     SPR | 672 | 448 | 7 | "grade_f"
     SPR | 672 | 448 | 7 | "grade_d"
     SPR | 672 | 448 | 7 | "grade_c"
     SPR | 672 | 448 | 7 | "grade_b"
     SPR | 672 | 448 | 7 | "grade_a"
     SPR | 672 | 448 | 7 | "grade_ap"
  fn 0072d120
     SPR | local_8[0] | local_c[0] | param_2 | param_1 + 151
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009df3e0
     SPR | local_8[0] | local_c[0] | param_2 | "sm_fh"
  fn 0072e480
     SPR | 0 | 0 | 7 | thunk_FUN_0071b3b0(local_18 & 255,0,0)
     SPR | 0 | local_58 + 1 | 7 | thunk_FUN_0071b3b0(local_18 & 255,0,0)
     SPR | 0 | local_50 | 7 | thunk_FUN_0071b3b0(local_18 & 255,0,0)
     SPR | local_54 + 1 | local_50 | 7 | thunk_FUN_0071b3b0(local_18 & 255,0,0)
     SPR | local_80 & 65535 | local_84 | 7 | thunk_FUN_0071b3b0(local_18 & 255,local_94 & 65535,local_98 
     SPR | local_dc | local_e0 | 7 | "!outbox"
     SPR | local_dc | local_e0 | 7 | local_c8
```

#### campaign/strategy?
```
  fn 00732580
     W2 | 390 | 482 | "SCR_FH" | &DAT_00a57f00
     BTN | 169 | 194 | &DAT_00a48f60 | "aw_u_ot" | "aw_u_dw"
     BTN | 169 | 620 | &DAT_00a48f60 | "aw_d_ot" | "aw_d_dw"
  fn 00732c70
     SPR | 103 | local_c * 40 + 220 | 2 | "fancybar"
     TXTB | 103 | local_c * 40 + 220 | 303 | local_c * 40 + 256 | 2
     SPR | 31 | local_c * 40 + 217 | 2 | "box_p"
     SPR | 31 | local_c * 40 + 217 | 2 | "box_bg"
     SPR | 31 | local_c * 40 + 217 | 2 | "box_c"
     SPR | 31 | local_c * 40 + 217 | 2 | "box_f"
     SPR | *(undefined2 *)(*(int *)(param_1 + 215) + 9) | *(undefined2 *)(*(int *)(param_1 + 215) + 11) | 2 | "SCR_FHBG"
     TXT | 616 | 496 | 2 | thunk_FUN_004dc1c0(uVar2)
     SPR | 616 | 522 | 2 | "goldbar"
     SPR | 602 | _DAT_009df47c | 2 | "reward_b"
     SPR | 614 | _DAT_009df47c + 4 | 2 | "goldicon"
     TXT | 742 | _DAT_009df47c + 10 | 2 | thunk_FUN_0058fca0(*(undefined4 *) (&DAT
     TXT | 742 | _DAT_009df47c + 10 | 2 | thunk_FUN_004dc1f0(*(undefined4 *) (&DAT
     SPR | 602 | *(undefined2 *)(&DAT_009df47c + local_24 * 4) | 2 | "reward_b"
     SPR | 606 | *(int *)(&DAT_009df47c + local_24 * 4) + 10 | 2 | "expicon"
     TXT | 742 | *(int *)(&DAT_009df47c + local_24 * 4) + 10 | 2 | thunk_FUN_0058fca0(*(undefined4 *) (&DAT
     TXT | 742 | *(int *)(&DAT_009df47c + local_24 * 4) + 10 | 2 | thunk_FUN_004dc1f0(*(undefined4 *) (&DAT
     SPR | 460 | 308 | 2 | "fc_pend"
     SPR | 460 | 308 | 2 | "fc_pass"
     SPR | 460 | 308 | 2 | "fc_fail"
     SPR | 399 | 491 | 2 | iVar4 + 60
  fn 007353a0
     SLIDE | 25 | 184 | 1163575296 | 
  fn 00735550
     SLIDE | -356 | 184 | 1163575296 | 
  fn 00735680
     BTN | 169 | 194 | &DAT_00a48f60 | "aw_u_ot" | "aw_u_dw"
     BTN | 169 | 620 | &DAT_00a48f60 | "aw_d_ot" | "aw_d_dw"
  fn 00735930
     TXTW | 432 | 196 | 954 | 272 | 3
     SPR | 432 | 272 | 3 | "GOLDBAR"
     SPR | 432 | local_228 * 132 + 284 | 2 | local_224
  fn 007365e0
     SLIDE | 25 | 184 | 1163575296 | 
  fn 00736770
     SLIDE | -356 | 184 | 1163575296 | 
  fn 007369c0
     W2 | 390 | 482 | "SCR_FH" | &DAT_00a57f00
     BTN | 169 | 194 | &DAT_00a48f60 | "aw_u_ot" | "aw_u_dw"
     BTN | 169 | 620 | &DAT_00a48f60 | "aw_d_ot" | "aw_d_dw"
  fn 007370b0
     SPR | 31 | local_c * 40 + 217 | 2 | "f_camp"
     SPR | 31 | local_c * 40 + 217 | 2 | "e_camp"
     SPR | 31 | local_c * 40 + 217 | 2 | "i_camp"
     SPR | 31 | local_c * 40 + 217 | 2 | "box_bg"
     SPR | 31 | local_c * 40 + 217 | 2 | "f_town"
     SPR | 31 | local_c * 40 + 217 | 2 | "e_town"
     SPR | 31 | local_c * 40 + 217 | 2 | "i_town"
     SPR | 31 | local_c * 40 + 217 | 2 | "f_castle"
     SPR | 31 | local_c * 40 + 217 | 2 | "e_castle"
     SPR | 31 | local_c * 40 + 217 | 2 | "i_castle"
     SPR | 31 | local_c * 40 + 217 | 2 | "i_other"
     SPR | 460 | 308 | 2 | "fc_fre"
     SPR | 460 | 308 | 2 | "fc_eng"
     SPR | 460 | 308 | 2 | "fc_neu"
     SPR | *(undefined2 *)(*(int *)(local_8 + 215) + 9) | *(undefined2 *)(*(int *)(local_8 + 215) + 11) | 2 | "SCR_FHBG"
     SPR | 399 | 491 | 2 | local_2c
  fn 00738b50
     SLIDE | 25 | 184 | 1163575296 | 
  fn 00738d00
     SLIDE | -356 | 184 | 1163575296 | 
  fn 00738e30
     W2 | 444 | 180 | "frame" | &DAT_00a57bf8
     HIT | *(undefined2 *)(&DAT_009df5a4 + local_20 * 4) | 536 | *(int *)(&DAT_009df5a4 + local_20 * 4) + -1 + (int)*(short *)(iVar2 + 52) | *(short *)(iVar2 + 54) + 535 | &LAB_0040a506
  fn 00739540
     SPR | 528 | 164 | 3 | "fancybar"
     TXTB | 528 | 164 | 816 | 204 | 3
     TXTW | 464 | 204 | 854 | 390 | 3
     SPR | 488 | 392 | 3 | "goldbar"
     SPR | 488 | 436 | 3 | "goldbar"
     TXT | 488 | 397 | 3 | thunk_FUN_004dc360(uVar4,uVar6,uVar7,uVa
     TXT | 624 | 397 | 3 | thunk_FUN_004dc390()
     TXT | 776 | 397 | 3 | thunk_FUN_004dc3c0()
     SPR | sVar3 | 417 | 3 | "att_r"
     SPR | sVar3 | 417 | 3 | "att_y"
     SPR | sVar3 | 417 | 3 | "att_b"
     SPR | sVar3 | 432 | 3 | &DAT_009df5c8
     TXT | 465 | 482 | 3 | local_108
     TXTB | 465 | 496 | 880 | 510 | 3
  fn 0073b770
     SPR | local_8[0] + 5 | local_c[0] + 5 | param_2 | param_1 + 151
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009df3e0
     SPR | local_8[0] | local_c[0] | param_2 | "sm_fh"
```

#### option_menu
```
  fn 0073ba80
     W2 | 460 | 108 | "FRAME" | param_1[9]
     SLIDE | 460 | -448 | 1065353216 | 
     W2 | 0 | 180 | "LONGBAR" | param_1[9]
     SLIDE | -1024 | 180 | 1065353216 | 
     W2 | 0 | 712 | "LONGBAR" | param_1[9]
     SLIDE | 1024 | 712 | 1065353216 | 
     HIT | 256 | 62 | 768 | 126 | &LAB_00409c19
     HIT | 462 | 712 | 562 | 742 | &LAB_00405dda
  fn 0073cc00
     SLIDE | 256 | local_c + 62 | 1163575296 | 
     SLIDE | 256 | local_c + 560 | 1163575296 | 
     SLIDE | 256 | local_c + 480 | 1163575296 | 
     SLIDE | 256 | local_c + 400 | 1163575296 | 
     SLIDE | 256 | local_c + 320 | 1163575296 | 
     SLIDE | 462 | local_c + 712 | 1199570688 | 
     SLIDE | 0 | local_c + 180 | 1163575296 | 
     SLIDE | 0 | local_c + 712 | 1163575296 | 
     SLIDE | -1024 | local_c + 180 | 1163575296 | 
     SLIDE | 1024 | local_c + 712 | 1163575296 | 
  fn 0073d2c0
     TXTB | *(undefined2 *)(*(int *)(param_1 + 44) + 9) | *(undefined2 *)(*(int *)(param_1 + 44) + 11) | iVar4 | *(short *)(*(int *)(param_1 + 44) + 11) + 30 | 2
  fn 0073ded0
     SLIDE | -1024 | local_c + 180 | 1065353216 | 
     SLIDE | 1024 | local_c + 712 | 1065353216 | 
     SLIDE | 460 | local_c + -448 | 1065353216 | 
     SLIDE | 256 | local_c + 62 | 1065353216 | 
     SLIDE | 462 | local_c + 712 | 1065353216 | 
  fn 0073e130
     SPR | __ftol(iVar5,param_2,&DAT_009ddb9c,DAT_00a4ff1c,uVar2) | iVar5 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_84 | local_c[0] + -1 + local_80 | local_10[0] | local_14[0] + -1 | param_2
     TXTB | local_8[0] + local_8c | local_c[0] + -1 + local_88 | local_10[0] | local_14[0] + -1 | param_2
     TXTB | local_8[0] + local_74 | local_c[0] + -1 + local_70 | local_10[0] | local_14[0] + -1 | param_2
  fn 0073e990
     SPR | local_8[0] | local_c[0] | param_2 | &DAT_009df6c4
     NUM | *(short *)(param_1 + 13) + -40 | *(short *)(param_1 + 11) + 8 | param_2 | param_1 + 551
     SPR | *(short *)(param_1 + 13) + -35 | *(short *)(param_1 + 11) + 14 | param_2 | "DIAMOND"
     SPR | ((int)sVar1 - (int)sVar2) + -67 | iVar5 | param_2 | "DIAMOND"
  fn 0073ee40
     SPR | local_8[0] | local_c[0] | param_2 | "CS_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "CS_OV"
     SPR | local_8[0] | local_c[0] | param_2 | "CS_DW"
     TXTB | *(undefined2 *)(param_1 + 9) | *(short *)(param_1 + 11) + -5 | *(undefined2 *)(param_1 + 13) | *(short *)(param_1 + 15) + -20 | param_2
     SPR | *(short *)(param_1 + 9) + -32 + (512 - local_24) / 2 | *(short *)(param_1 + 11) + 17 | param_2 | "DIAMOND"
     SPR | *(short *)(param_1 + 9) + 10 + (local_24 + 512) / 2 | *(short *)(param_1 + 11) + 17 | param_2 | "DIAMOND"
  fn 0073f490
     SPR | local_8[0] | local_c[0] | param_2 | "SLOT_OV"
     SPR | local_8[0] | local_c[0] | param_2 | "SLOT_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "SLOT_DW"
     TXTB | local_8[0] + local_88 | local_c[0] + -2 + local_84 | local_10[0] | local_14[0] + -2 | param_2
     TXTB | local_8[0] + local_90 | local_c[0] + -2 + local_8c | local_10[0] | local_14[0] + -2 | param_2
     SPR | __ftol(iVar4,param_2,&DAT_009ddb9c,DAT_00a4ff1c,uVar2) | iVar4 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_80 | local_c[0] + -2 + local_7c | local_10[0] | local_14[0] + -2 | param_2
  fn 0073fde0
     SPR | local_8[0] | local_c[0] | param_2 | "TB_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "TB_OV"
     TXTB | local_8[0] + local_70 | local_c[0] + -2 + local_6c | local_10[0] | local_14[0] + -2 | param_2
     SPR | __ftol(iVar4,param_2,&DAT_009ddb9c,DAT_00a4ff1c,uVar2) | iVar4 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_68 | local_c[0] + -2 + local_64 | local_10[0] | local_14[0] + -2 | param_2
  fn 00740440
     HIT | 387 | 712 | 487 | 742 | &LAB_00405dda
     HIT | 537 | 712 | 637 | 742 | &LAB_00405dda
     HIT | -612 | 399 | -100 | 455 | &LAB_00403cdd
     HIT | -612 | 243 | -100 | 299 | &LAB_00403cdd
     HIT | -612 | 295 | -100 | 351 | &LAB_00403cdd
     HIT | -612 | 347 | -100 | 403 | &LAB_00403cdd
  fn 00741a70
     SLIDE | 448 | local_c + 62 | 1065353216 | 
     SLIDE | -612 | local_c + 243 | 1065353216 | 
     SLIDE | -612 | local_c + 347 | 1065353216 | 
     SLIDE | -612 | local_c + 295 | 1065353216 | 
     SLIDE | -612 | local_c + 399 | 1065353216 | 
     SLIDE | 537 | local_c + 712 | 1065353216 | 
     SLIDE | 387 | local_c + 712 | 1065353216 | 
  fn 00741cd0
     SLIDE | -100 | local_c + 399 | 1163575296 | 
     SLIDE | -100 | local_c + 243 | 1163575296 | 
     SLIDE | -100 | local_c + 347 | 1163575296 | 
     SLIDE | -100 | local_c + 295 | 1163575296 | 
     SLIDE | 387 | local_c + 712 | 1199570688 | 
     SLIDE | 537 | local_c + 712 | 1199570688 | 
     SLIDE | 460 | local_c + -100 | 1163575296 | 
     SLIDE | 448 | local_c + 392 | 1163575296 | 
     SLIDE | 448 | local_c + 340 | 1163575296 | 
     SLIDE | 448 | local_c + 288 | 1163575296 | 
     SLIDE | 448 | local_c + 236 | 1163575296 | 
  fn 007420e0
     SLIDE | -612 | local_c + 399 | 1163575296 | 
     SLIDE | -612 | local_c + 243 | 1163575296 | 
     SLIDE | -612 | local_c + 347 | 1163575296 | 
     SLIDE | -612 | local_c + 295 | 1163575296 | 
     SLIDE | 448 | local_c + 62 | 1163575296 | 
     SLIDE | 460 | local_c + -448 | 1163575296 | 
  fn 00742470
     HIT | 462 | 712 | 562 | 742 | &LAB_00405dda
     HIT | -612 | 243 | -100 | 299 | &LAB_00403cdd
     HIT | -612 | 295 | -100 | 351 | &LAB_00403cdd
  fn 00742f90
     SLIDE | 448 | local_c + 62 | 1065353216 | 
     SLIDE | -612 | local_c + 243 | 1065353216 | 
     SLIDE | 462 | local_c + 712 | 1065353216 | 
     SLIDE | -612 | local_c + 295 | 1065353216 | 
  fn 00743170
     SLIDE | -100 | local_c + 243 | 1163575296 | 
     SLIDE | -100 | local_c + 295 | 1163575296 | 
     SLIDE | 462 | local_c + 712 | 1199570688 | 
     SLIDE | 460 | local_c + -204 | 1163575296 | 
     SLIDE | 448 | local_c + 288 | 1163575296 | 
     SLIDE | 448 | local_c + 236 | 1163575296 | 
  fn 007433d0
     SLIDE | -612 | local_c + 243 | 1163575296 | 
     SLIDE | -612 | local_c + 295 | 1163575296 | 
     SLIDE | 448 | local_c + 62 | 1163575296 | 
     SLIDE | 460 | local_c + -448 | 1163575296 | 
  fn 007435e0
     HIT | 437 | 712 | 587 | 742 | &LAB_00405dda
     HIT | 662 | 712 | 812 | 742 | &LAB_00405dda
     HIT | 212 | 712 | 362 | 742 | &LAB_00405dda
     HIT | -612 | 295 | -100 | 351 | &LAB_00403cdd
     HIT | -612 | 347 | -100 | 403 | &LAB_00403cdd
     HIT | -612 | 451 | -100 | 507 | &LAB_00403cdd
     HIT | -612 | 399 | -100 | 455 | &LAB_00403cdd
     HIT | -612 | 243 | -100 | 299 | &LAB_00403cdd
     HIT | 116 | 70 | 580 | 100 | &LAB_00407b44
     HIT | 1024 | local_1c * 40 + 300 | 1350 | local_1c * 40 + 340 | &LAB_00401f19
  fn 00747200
     SLIDE | 448 | local_c + 62 | 1065353216 | 
     SLIDE | -612 | local_c + 243 | 1065353216 | 
     SLIDE | -612 | local_c + 295 | 1065353216 | 
     SLIDE | -612 | local_c + 347 | 1065353216 | 
     SLIDE | -612 | local_c + 451 | 1065353216 | 
     SLIDE | -612 | local_c + 399 | 1065353216 | 
     SLIDE | 662 | local_c + 712 | 1065353216 | 
     SLIDE | 437 | local_c + 712 | 1065353216 | 
     SLIDE | 212 | local_c + 712 | 1065353216 | 
     SLIDE | 116 | local_c + 62 | 1065353216 | 
     SLIDE | 116 | local_c + 70 | 1065353216 | 
     SLIDE | 1024 | local_c + 300 + local_10 * 40 | 1065353216 | 
  fn 00747bc0
     SLIDE | -100 | local_c + 399 | 1163575296 | 
     SLIDE | -100 | local_c + 347 | 1163575296 | 
     SLIDE | -100 | local_c + 451 | 1163575296 | 
     SLIDE | -100 | local_c + 295 | 1163575296 | 
     SLIDE | -100 | local_c + 243 | 1163575296 | 
     SLIDE | 437 | local_c + 712 | 1199570688 | 
     SLIDE | 662 | local_c + 712 | 1199570688 | 
     SLIDE | 212 | local_c + 712 | 1199570688 | 
     SLIDE | 460 | local_c + -48 | 1163575296 | 
     SLIDE | 448 | local_c + 444 | 1163575296 | 
     SLIDE | 448 | local_c + 392 | 1163575296 | 
     SLIDE | 448 | local_c + 340 | 1163575296 | 
     SLIDE | 448 | local_c + 288 | 1163575296 | 
     SLIDE | 448 | local_c + 236 | 1163575296 | 
  fn 007480e0
     SLIDE | -612 | local_c + 399 | 1163575296 | 
     SLIDE | -612 | local_c + 347 | 1163575296 | 
     SLIDE | -612 | local_c + 451 | 1163575296 | 
     SLIDE | -612 | local_c + 295 | 1163575296 | 
     SLIDE | -612 | local_c + 243 | 1163575296 | 
     SLIDE | 448 | local_c + 62 | 1163575296 | 
     SLIDE | 460 | local_c + -448 | 1163575296 | 
  fn 00748540
     SLIDE | 437 | local_c + 712 | 1199570688 | 
     SLIDE | 212 | local_c + 712 | 1199570688 | 
     SLIDE | 662 | local_c + 712 | 1199570688 | 
     SLIDE | 116 | local_c + 300 + local_14 * 40 | 1163575296 | 
     SLIDE | 580 | local_c + 300 + local_14 * 40 | 1163575296 | 
     SLIDE | 116 | local_c + 236 | 1163575296 | 
  fn 00748830
     SLIDE | 437 | local_c + 712 | 1199570688 | 
     SLIDE | 212 | local_c + 712 | 1199570688 | 
     SLIDE | 662 | local_c + 712 | 1199570688 | 
     SLIDE | 116 | local_c + 62 | 1163575296 | 
     SLIDE | 116 | local_c + 70 | 1163575296 | 
     SLIDE | 1024 | local_c + 300 + local_14 * 40 | 1163575296 | 
  fn 00748b10
     HIT | 387 | 712 | 487 | 742 | &LAB_00405dda
     HIT | 537 | 712 | 637 | 742 | &LAB_00405dda
     HIT | -612 | 243 | -100 | 299 | &LAB_00403cdd
     HIT | -612 | 295 | -100 | 351 | &LAB_00403cdd
     HIT | -612 | 347 | -100 | 403 | &LAB_00403cdd
     HIT | -612 | 399 | -100 | 455 | &LAB_00403cdd
     HIT | -612 | 503 | -100 | 559 | &LAB_00403cdd
     HIT | -612 | 555 | -100 | 611 | &LAB_00403cdd
     HIT | -612 | 451 | -100 | 507 | &LAB_00403cdd
     HIT | -612 | 607 | -100 | 663 | &LAB_00403cdd
  fn 0074b6b0
     SLIDE | 448 | local_c + 62 | 1065353216 | 
     SLIDE | -612 | local_c + 243 | 1065353216 | 
     SLIDE | -612 | local_c + 295 | 1065353216 | 
     SLIDE | -612 | local_c + 347 | 1065353216 | 
     SLIDE | -612 | local_c + 399 | 1065353216 | 
     SLIDE | -612 | local_c + 451 | 1065353216 | 
     SLIDE | -612 | local_c + 503 | 1065353216 | 
     SLIDE | -612 | local_c + 555 | 1065353216 | 
     SLIDE | -612 | local_c + 607 | 1065353216 | 
     SLIDE | 537 | local_c + 712 | 1065353216 | 
     SLIDE | 387 | local_c + 712 | 1065353216 | 
  fn 0074bc50
     SLIDE | 387 | local_c + 712 | 1199570688 | 
     SLIDE | 537 | local_c + 712 | 1199570688 | 
     SLIDE | -100 | local_c + 243 | 1163575296 | 
     SLIDE | -100 | local_c + 295 | 1163575296 | 
     SLIDE | -100 | local_c + 347 | 1163575296 | 
     SLIDE | -100 | local_c + 399 | 1163575296 | 
     SLIDE | -100 | local_c + 451 | 1163575296 | 
     SLIDE | -100 | local_c + 503 | 1163575296 | 
     SLIDE | -100 | local_c + 555 | 1163575296 | 
     SLIDE | -100 | local_c + 607 | 1163575296 | 
     SLIDE | 460 | local_c + 108 | 1163575296 | 
     SLIDE | 448 | local_c + 600 | 1163575296 | 
     SLIDE | 448 | local_c + 548 | 1163575296 | 
     SLIDE | 448 | local_c + 496 | 1163575296 | 
     SLIDE | 448 | local_c + 444 | 1163575296 | 
     SLIDE | 448 | local_c + 392 | 1163575296 | 
     SLIDE | 448 | local_c + 340 | 1163575296 | 
     SLIDE | 448 | local_c + 288 | 1163575296 | 
     SLIDE | 448 | local_c + 236 | 1163575296 | 
  fn 0074c2e0
     SLIDE | -612 | local_c + 243 | 1163575296 | 
     SLIDE | -612 | local_c + 295 | 1163575296 | 
     SLIDE | -612 | local_c + 347 | 1163575296 | 
     SLIDE | -612 | local_c + 399 | 1163575296 | 
     SLIDE | -612 | local_c + 451 | 1163575296 | 
     SLIDE | -612 | local_c + 503 | 1163575296 | 
     SLIDE | -612 | local_c + 555 | 1163575296 | 
     SLIDE | -612 | local_c + 607 | 1163575296 | 
     SLIDE | 448 | local_c + 62 | 1163575296 | 
     SLIDE | 460 | local_c + -448 | 1163575296 | 
```

#### save_menu
```
  fn 0074cb10
     HIT | 116 | 70 | 580 | 106 | &LAB_0040aa29
     W2 | 128 | -648 | "FRAME" | param_1[10]
     W2 | 580 | -168 | &DAT_009df7c8 | param_1[6]
     HIT | 612 | 480 | 912 | 508 | &LAB_0040745f
     W2 | 612 | 360 | &DAT_009df7c0 | param_1[6]
     W2 | -1024 | 180 | "LONGBAR" | param_1[10]
     W2 | 1024 | 712 | "LONGBAR" | param_1[10]
     HIT | 437 | 712 | 587 | 742 | &LAB_00402630
     HIT | 262 | 712 | 412 | 742 | &LAB_00402630
     HIT | 237 | 712 | 387 | 742 | &LAB_00402630
     HIT | 637 | 712 | 787 | 742 | &LAB_00402630
     HIT | 612 | 712 | 762 | 742 | &LAB_00402630
     W2 | 286 | 722 | "IN_BG" | param_1[6]
     W2 | 228 | 712 | "IN_FRAME" | param_1[6]
  fn 0074dbc0
     SLIDE | 437 | local_c + 712 | 1065353216 | 
     SLIDE | 612 | local_c + 712 | 1065353216 | 
     SLIDE | 116 | local_c + 62 | 1163575296 | 
     SLIDE | 116 | local_c + 70 | 1163575296 | 
     SLIDE | 612 | local_c + 480 | 1163575296 | 
     SLIDE | 612 | local_c + 360 | 1163575296 | 
     SLIDE | 580 | local_c + -168 | 1163575296 | 
     SLIDE | 128 | local_c + -648 | 1163575296 | 
     SLIDE | -1024 | local_c + 180 | 1163575296 | 
     SLIDE | 1024 | local_c + 712 | 1163575296 | 
  fn 0074e170
     TXTB | *(undefined2 *)(local_8 + 9993) | *(undefined2 *)(local_8 + 9995) | *(short *)(local_8 + 9993) + 1024 | *(short *)(local_8 + 9995) + 30 | 2
     TXTB | 612 | local_c + 614 | 912 | local_c + 642 | 2
     TXTB | 612 | local_c + 600 | 912 | local_c + 628 | 2
     TXTB | 612 | local_c + 574 | 912 | local_c + 602 | 2
     TXTB | 612 | local_c + 560 | 912 | local_c + 588 | 2
     TXTW | 612 | local_c + 657 | 912 | local_c + 713 | 2
     TXTB | 612 | local_c + 640 | 912 | local_c + 668 | 2
  fn 0074f230
     SLIDE | 286 | local_18 + 722 | 1140457472 | 
     SLIDE | 228 | local_18 + 712 | 1140457472 | 
     SLIDE | 286 | local_18 + 723 | 1140457472 | 
     SLIDE | 286 | local_18 + 670 | 1140457472 | 
     SLIDE | 228 | local_18 + 660 | 1140457472 | 
     SLIDE | 286 | local_18 + 671 | 1140457472 | 
  fn 00751750
     SLIDE | 128 | local_c + 152 | 1163575296 | 
     SLIDE | 0 | local_c + 180 | 1163575296 | 
     SLIDE | 0 | local_c + 712 | 1163575296 | 
     SLIDE | 116 | local_c + 660 | 1163575296 | 
     SLIDE | 116 | local_c + 300 + (local_10 + -1) * 40 | 1163575296 | 
     SLIDE | 580 | local_c + 232 | 1163575296 | 
     SLIDE | 612 | local_c + 520 | 1163575296 | 
     SLIDE | 612 | local_c + 560 | 1163575296 | 
     SLIDE | 116 | local_c + 236 | 1163575296 | 
     SLIDE | 437 | local_c + 712 | 1065353216 | 
     SLIDE | 612 | local_c + 712 | 1065353216 | 
     SLIDE | 262 | local_c + 712 | 1065353216 | 
  fn 00752970
     SLIDE | 116 | local_c + 70 | 1065353216 | 
     SLIDE | 116 | local_c + 62 | 1065353216 | 
     SLIDE | 128 | local_c + -648 | 1065353216 | 
     SLIDE | 580 | local_c + -168 | 1065353216 | 
     SLIDE | 612 | local_c + 480 | 1065353216 | 
     SLIDE | 612 | local_c + 360 | 1065353216 | 
     SLIDE | -1024 | local_c + 180 | 1065353216 | 
     SLIDE | 1024 | local_c + 712 | 1065353216 | 
     SLIDE | 262 | local_c + 712 | 1065353216 | 
     SLIDE | 237 | local_c + 712 | 1065353216 | 
     SLIDE | 437 | local_c + 712 | 1065353216 | 
     SLIDE | 637 | local_c + 712 | 1065353216 | 
     SLIDE | 612 | local_c + 712 | 1065353216 | 
     SLIDE | 286 | local_c + 723 | 1065353216 | 
     SLIDE | 286 | local_c + 722 | 1065353216 | 
     SLIDE | 228 | local_c + 712 | 1065353216 | 
  fn 00753440
     SPR | local_8[0] | local_c[0] | param_2 | "INFOBAR"
     SPR | __ftol(iVar4,param_2,"DIAMOND",DAT_00a411e8,uVar2) | iVar4 | param_2 | "DIAMOND"
     TXTB | local_8[0] + local_54 | local_c[0] + -2 + local_50 | local_10[0] | local_14[0] + -2 | param_2
  fn 007538b0
     SPR | local_8[0] | local_c[0] | param_2 | "SLOT_OV"
     SPR | local_8[0] | local_c[0] | param_2 | "SLOT_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "SLOT_DW"
     TXTB | local_8[0] + local_88 | local_c[0] + -2 + local_84 | local_10[0] | local_14[0] + -2 | param_2
     TXTB | local_8[0] + local_90 | local_c[0] + -2 + local_8c | local_10[0] | local_14[0] + -2 | param_2
     SPR | __ftol(iVar4,param_2,&DAT_009ddb9c,DAT_00a411f8,uVar2) | iVar4 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_80 | local_c[0] + -2 + local_7c | local_10[0] | local_14[0] + -2 | param_2
  fn 00754220
     SPR | __ftol(iVar5,param_2,&DAT_009ddb9c,DAT_00a411f8,uVar2) | iVar5 | param_2 | &DAT_009ddb9c
     TXTB | local_8[0] + local_84 | local_c[0] + -1 + local_80 | local_10[0] | local_14[0] + -1 | param_2
     TXTB | local_8[0] + local_8c | local_c[0] + -1 + local_88 | local_10[0] | local_14[0] + -1 | param_2
     TXTB | local_8[0] + local_74 | local_c[0] + -1 + local_70 | local_10[0] | local_14[0] + -1 | param_2
  fn 00754a80
     SPR | local_8[0] | local_c[0] | param_2 | "MBUT_OV"
     SPR | local_8[0] + -4 | local_c[0] + -4 | param_2 | "MBUT_CON"
     SPR | local_8[0] | local_c[0] | param_2 | "MBUT_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "MBUT_DW"
     TXTB | local_8[0] + local_68 | local_c[0] + local_64 | local_10[0] | local_14[0] | param_2
     TXTB | local_8[0] + local_70 | local_c[0] + local_6c | local_10[0] | local_14[0] | param_2
  fn 00755120
     SPR | local_8[0] | local_c[0] | param_2 | "SBUT_OV"
     SPR | local_8[0] + -4 | local_c[0] + -4 | param_2 | "SBUT_CON"
     SPR | local_8[0] | local_c[0] | param_2 | "SBUT_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "SBUT_DW"
     TXTB | local_8[0] + local_70 | local_c[0] + local_6c | local_10[0] | local_14[0] | param_2
     TXTB | local_8[0] + local_78 | local_c[0] + local_74 | local_10[0] | local_14[0] | param_2
```

#### scenario_end
```
  fn 00756430
     SPR | 0 | 194 | 5 | &DAT_009df87c
     SPR | 0 | 0 | 5 | &DAT_009ddbcc
     SPR | 416 | 72 | 5 | "title"
     SPR | 276 | 352 | 5 | &DAT_009df874
     SPR | 320 | 428 | 5 | "s5-part1"
     SPR | 320 | 428 | 5 | "s5-part2"
     SPR | 320 | 428 | 5 | "s5-part3"
     SPR | 320 | 428 | 5 | "s5-part4"
     SPR | 152 | 352 | 5 | &DAT_009df874
     SPR | 408 | 710 | 5 | &DAT_009ddbcc
     SPR | 410 | 712 | 5 | "frame"
     TXT | 450 | 744 | 5 | thunk_FUN_004de470(uVar8,uVar10,uVar11,u
     SPR | *(int *)(param_1 + 109) * 2 + 405 | 708 | 5 | &DAT_009dd9f8
```

#### scenario_start
```
  fn 0075fba0
     SPR | local_8[0] | local_c[0] | param_2 | "PAGE_OT"
     SPR | local_8[0] | local_c[0] | param_2 | "PAGE_OV"
  fn 00760050
     HIT | *(undefined2 *)(param_1 + 9) | *(undefined2 *)(param_1 + 11) | *(undefined2 *)(param_1 + 13) | *(undefined2 *)(param_1 + 15) | &LAB_00404a48
     BTN | *(short *)(param_1 + 9) + 35 | *(short *)(param_1 + 11) + 11 | *(undefined4 *)(param_1 + 120) | "aw_l_ot" | "aw_l_dw"
     BTN | *(short *)(param_1 + 9) + 390 | *(short *)(param_1 + 11) + 11 | *(undefined4 *)(param_1 + 120) | "aw_r_ot" | "aw_r_dw"
  fn 00760b70
     SPR | *(short *)(param_1 + 9) + 76 | *(short *)(param_1 + 11) + 10 | param_2 | "hl_bar"
     SPR | sVar1 + 74 + iVar2 | iVar6 | param_2 | "hl_mark"
  fn 00761340
     TXT | short)(iVar5 / 2) | short)(iVar7 / 2) | 1 | param_1 + 17

```
