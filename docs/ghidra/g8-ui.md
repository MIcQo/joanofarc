# g8-ui: UI (S11) Ghidra findings

Scope: Q4.8 (modal/popup rules), Q4.9 (screen coordinates), Q3.5 (`.map` markers), Q1.5 (options UI). All addresses are VAs in `joan.exe`.
Resolution is fixed at 1024x768 (W = `DAT_00a4885c`, H = `DAT_00a48860`). Most layouts are written relative to W/H, not as absolute 1024x768 numbers, so the Go port should compute them from W/H.
Note: there is no `internal/ui` package yet, so every "GO CHANGE" below describes new code, not an edit.

## Contradictions with existing docs (read first)

1. **`sys+0x151` is NOT the modal pause flag.** A scan of every `MOV [reg+0x151]` finds only reads (`0x4D48F0`, `0x4E5FC0`, ...). The byte is never written (`w:151` shows no byte store). It is a dead flag that is always 0. (Corrected by i30e: g2 is right; `0x4D7F02` in the WM_CLOSE handler `0x4D7EF0` writes it, and `0x4E5FC0` reads it as a world-update gate.)
   - Doc 01 §sys+0x151 and S11 §2 ("modal open => world paused via `sys+0x151`") are wrong.
   - The real pause is **game speed = 0** (see Q4.8 below).
   - Consequence: `0x4D48F0` always renders, and the "MISSION UI update" block in `0x4E5FC0` always runs, even while a modal is open. This matches the old statement "interfaces keep updating", but for a different reason.
2. `0x4E5FC0` gates the world update on `*(float*)(sys+0x44) != 0.0f` and `DAT_00a500c2 != 5` and `0x41C7E0()` (`9 < *DAT_00a500b2`, i.e. the game clock has started). So `sys+0x44` is the **scaled game speed**, and the field list in doc 01 (`+0x40` speed factor) should note that `+0x44` is the pause-controlled speed.
3. The Go enum `internal/input/bindings.go` uses its own action numbering. The original uses **DEFAULTK row index + 1** as the action id passed to `FUN_004CB820(device, id)`. Verified on 6 independent ids (see Q4.8 "Esc / hotkeys").

---

## Q4.8: popup stacking and modal rules

### ANSWER (confidence: confirmed-by-code unless marked)

There is **no generic interface manager or modal stack**. Each interface is a global singleton object with its own `open`/`visible` byte and its own open/close functions. Modality emerges from three mechanisms:

**1. World pause = game speed to 0 (single saved slot, not a stack).**
Opening a modal runs this pattern (`FUN_006F3C90`, `FUN_006C0310`, `FUN_006ED3E0`, `FUN_006C8D00`, `FUN_0045B8B0`, and the open halves of the others):
```
if (DAT_00a500d2 != 0) {            // 1 = "running"
    DAT_00a500d2 = 0;
    DAT_00a500d0 = (int)sys.speed;  // __ftol of sys+0x44
    sys.SetSpeed(0.0f);             // FUN_0042F930
}
```
Closing runs the inverse (`FUN_006E09D0`, `FUN_006F43E0`, `FUN_006ED3E0`'s close, `FUN_006BA810`, `FUN_006F7E90`, `FUN_0073C9D0`, `FUN_0074DA40`, `FUN_007226A0` (corrected by i38 2.6: these three are openers, they clear `DAT_00A500D2`), `FUN_00751750`, ...):
```
if (DAT_00a500d2 == 0) {
    DAT_00a500d2 = 1;
    sys.SetSpeed((float)DAT_00a500d0);
}
```
- `FUN_0042F930(this=sys, speed)` stores `sys+0x44 = speed`. With speed == 0 it also calls `FUN_0045F6B0(0)`, `FUN_0049C080(0)` and `FUN_0063C6D0(0)` (the last is also called with 0/1 around the cutscene blit in `0x44C800`, so it is probably the subtitle or audio pause). With speed != 0 it calls `FUN_0045F6B0((int)DAT_00a57ff9)`, `FUN_0049C080(1)` and `FUN_0063C6D0(1)`.
- Pause is **idempotent and non-nesting**: only one saved speed exists, and any close resumes (the code never checks whether another modal is still open). In practice the interfaces are mutually exclusive, because the hotkey dispatcher (below) switches pages instead of stacking.
- `DAT_00a500d2 == 0` is the "paused" state. While it is 0, the mission render calls `FUN_0068C6C0()` (paused overlay) in `0x4D48F0`.
- `0x4E5FC0` skips the whole world block while `sys+0x44 == 0.0`. That block covers all world systems, the UI-world sync `0x6FD8B0...0x6E7CF0`, weather, and environment effects. Only the "always" blocks keep running. Those are the mission UI update `0x6BFE00, 0x6ECE80, 0x6F2340, 0x6E3A90, 0x751750, 0x6E5280, 0x6F43E0, 0x73DB40, 0x721270, 0x6E13C0, 0x6BB750`, the `0x6E4A20`/`0x6D1980` tail, and the message boxes. Sound (`0x470F80`) and music streaming (`0x4E6FE0`) are also gated by `sys+0x151`, so they always run.

**2. Hotkey page dispatcher: `FUN_006F5A70` (this = ingame-menu object `*this` = current page, `this[1]` = requested page, `this[2]` = "opened from page 1" flag). It is called from the mission command handler `FUN_0042E1A0` and is the "deferred popup request".**

Action id (DEFAULTK row + 1) to requested page:

| Action id | DEFAULTK row | Page | Opened by `FUN_006F5CC0` |
|---|---|---|---|
| 0x22 | Main Game Menu (Esc, K_KEY=1) | 1 | `FUN_006F3730` (ingame_menu; only if `!0x430370 && !0x4303A0 && !0x4303D0 && DAT_00a56fa0 == 0`) |
| 0x23 | View Character Details (F1) | 2 | `FUN_006F7F20(1)` then `FUN_006F7D80(hero)` (unit_attribute). `hero = DAT_00a5b9e8`, or `FUN_006F5ED0()` when `DAT_00a5b9f8 == 4` (RTS) and that unit is alive |
| 0x24 | Combo Window (no key) | 2 | same as page 2 (both write `local_10 = 2`) |
| 0x25 | Save Game Menu (F7) | 3 | `DAT_00a45ccb = 0; FUN_0074DA40(0, fromMenu)` |
| 0x26 | Load Game Menu (F8) | 4 | `DAT_00a45ccb = 1; FUN_0074DA40(0, fromMenu)` |
| 0x27 | Options Menu (F9) | 5 | `FUN_0073C9D0(fromMenu)` |
| 0x28 | Mission Brief (F12) | 6 | `FUN_007226A0(fromMenu)` |
| 0x29 | Message Log (M) | 7 | `FUN_006E19B0(1, fromMenu)` |

Order of evaluation: ids are tested 0x22, 0x23, 0x24, 0x25, ..., 0x29 and later ones overwrite, so if several are pressed in the same frame, the highest id wins.

Rules in `FUN_006F5A70` (guarded by `DAT_00a45cd1 == 0`, `0x41C7E0() != 0`, `DAT_00a45ccf == 0`; the input device is `DAT_00a5b9f8`, or `DAT_00a5b9fc` when that is 4):
- No page open (`*this == 0`): `this[1] = req`, call `FUN_006F5CC0`, return 1 (consumed).
- The same page already open (`*this == req`): `this[1] = 0`, return 2 (the caller closes it, so the same key toggles).
- A different page open: `this[1] = req`, return 1, with no close in between. This is a **direct page switch** (e.g. F9 while F1 is open goes straight to options).
- `FUN_006F5CC0`: `this[2] = (this[1] != 0 && *this == 1) ? 1 : 0` (i.e. "previous page was the main menu"), then `*this = this[1]; this[1] = 0`, then it dispatches to the opener. The flag is passed as the sub-screen's "return to main menu on close" parameter, so Esc/close from a sub-screen opened from the ingame menu goes back to the ingame menu.

**3. Input gate in `FUN_0042E1A0` (top of the mission hotkey processing).** All hotkeys, including Esc, return 0 (ignored) when any of these is true:
`DAT_00a596ab`, `FUN_004301C0()`, `FUN_0042CED0()`, `*(char*)(this+0x81)`, `*(char*)(this+0x7C)`, `DAT_00a48ce0`, `FUN_0042D160()`, `FUN_004303D0()` (an interface open flag), `FUN_004303F0()` (ingame menu active flag), or `DAT_00a48cef == 2`.
- Then `FUN_006F5A70` is tried first. If it returns non-zero the key is consumed.
- Other ids that need "no menu" (checks `0x42D160`, `0x430340`, `0x430370`, `0x4303A0`, `0x4303D0` all false): id 0x35 quick save (F5; builds `SAVE\` path and calls `0x477640/0x477B10`), id 0x36 quick load (F6).
- Id 0x2E = DEFAULTK row 0x2D "In Game Objective" (O key). It toggles a timed overlay with state byte `DAT_00a4d767` (0 off, 1 showing, 2 hidden, 3 pending) and timestamp `_DAT_00a4d76B = game clock (0xA500BA)`. This is **not a pause interface** (no `DAT_00a500d2` change).

**Esc handling.** Esc is "Main Game Menu" (action 0x22). It opens the ingame menu (page 1). Pressing it again while page 1 is open **would** close it via the toggle rule, but note `FUN_0042E1A0` returns early when `FUN_004303F0()` (menu active) is true. The close path for an open menu is therefore inside the ingame-menu per-frame code `FUN_006F43E0` (it checks `FUN_004303F0()` and runs the close sequence: clears flag `+0x24`, `FUN_006F2AC0`, un-pauses via the `DAT_00a500d2` pattern, then `FUN_006F5E90()` when `DAT_00a52934 == 0` else `FUN_006F5CC0()` (apply requested page `DAT_00a52934`)). I did not decompile the exact Esc test inside the menu interface (it sits behind the widget callbacks), so the "Esc closes the ingame menu" detail is **strong-inference**.

**Draw rules (from `0x4D48F0`, confirmed).** In mission mode, the layers are drawn in this order. "HUD group" means `0x6F9970/0x6F9B60/0x6F9A60/0x62A9A0(1, mask)` for mask in {1, 2}. The loop is `for (m = 1; m < 5; m <<= 1)`, i.e. masks 1, 2 and 4; each sub-function draws only when `(mask & 1)` is set, so effectively only mask 1 draws these three elements (`0x62A9A0` takes the mask itself).
- Preconditions for the HUD group: `DAT_00a3a30c == 0` (global "hide UI" debug toggle), and none of `FUN_004303F0()`, `FUN_00430370()`, `FUN_006C03E0()`, `FUN_006ED4C0()`, `FUN_006BA890()` is true. Each sub-function also checks `FUN_004301C0() == 0`, `FUN_0042CED0() == 0`, `DAT_00a48a38 == 0`, `DAT_00a46048 == 0` (cutscene or hide-HUD flags).
- Draw order after the HUD group: `0x6E5140(1)`, `0x6E39A0`, `0x68C6C0` (only if running), `0x6F6280` (F1 character-details panel), `0x6E6DC0(4)`, `0x6E8C10`, `0x6E05A0` (letter), `0x6BBAC0`; then, if none of the open flags above is set: `0x4AF530` (if `FUN_004AF5D0()`, military balance), `0x4AE390` (if `FUN_004D6A10()`), `0x6DF180` (kill panel, if `FUN_006E0380()`), `0x6D23B0` (generic message, if `FUN_006D34B0()`); then `0x42F620`, `0x6CA230`, `0x761340`, `0x73D2C0(0)`, `0x6E1130`, `0x71F690(1,0)`, `0x6F3AF0(0)`, `0x74E170(0)`, `0x6B7160`, `0x6E60F0`, `0x6C4070`, `0x6BDEA0`, `0x6EA310`, `0x63C8A0(7)` (subtitles), cursor (`0x631DC0` or `0x631D80`), optional debug blits; then the modal layer `0x720BC0`, `0x71F690(2,0)`, `0x727740`, `0x6C3690`, `0x6E5140(2)`, `0x6BBC50`, `0x6E47B0`, `0x6CE450` (letterbox masks `mask_t` at (0,0) and `mask_b` at (0,640)), cursor again.
- Mode 3 (main menu) draws only `0x628DF0(7)` (main-menu widgets), `0x6E5140(1)`, `0x6E47B0`, `0x6E8C10`, `0x6B5E60`, `0x6CE450`, cursor.

**Which interfaces pause the world** (open/close functions that run the `DAT_00a500d2` pattern, from xrefs to `0xA500D2`):

| Open/close fns | Identity | Basis |
|---|---|---|
| `0x73C9D0` | options menu | `FUN_006F5CC0` page 5, [confirmed] |
| `0x74DA40` | save/load menu | page 3/4, [confirmed] |
| `0x7226A0` (+`0x721270`, `0x724E00`) | mission brief / objectives | page 6, [confirmed] |
| `0x6E19B0` (+`0x6E13C0`) | message log | page 7, [confirmed] |
| `0x6F7E90` (+`0x6F7F20`) | unit_attribute (F1) | page 2, [confirmed] |
| `0x6F3C90` / `0x6F43E0` | ingame menu | page 1, [confirmed] |
| `0x6E09D0`/`0x6E0900` | letter (`letter_interface`) | probable: `0x6E05A0` is the letter panel with seals |
| `0x6C0310` (class with `+0x30`), `0x6ED3E0` (class with `+0x34`), `0x6BA4B0`/`0x6BA810` (class `+0` flag, armory), `0x6C8D00`, `0x6E3890`, `0x73DB40`, `0x751750` (scenario end), `0x45B8B0`/`0x45B930` (command prompt?) | shop/barracks/armory/workshop/inventory/etc. | pause-capable, identity [?] |

### EVIDENCE
`FUN_0042F930`, `FUN_006F5A70`, `FUN_006F5CC0`, `FUN_006F43E0`, `FUN_004D48F0`, `FUN_004E5FC0`, `FUN_0042E1A0`; xrefs to `DAT_00a500d2` (83 refs); DEFAULTK rows from `Resource/STD.SET` (record offset 282586, 55 records of 47 bytes).

### GO CHANGE
New package `internal/ui`:
- `type Pause struct{ running bool; saved float32 }`, with `Open()` (if running {running=false; saved=int(speed); speed=0}) and `Close()` (if !running {running=true; speed=float32(saved)}). Truncate the saved speed to int (the `__ftol` / `(float)(int)` round trip).
- World update must be skipped when `speed == 0`. UI update, rendering and cursor keep running.
- Implement the page dispatcher exactly as in the table (page 1..7, toggle on same page, direct switch otherwise, `fromMenu` flag = `prev == 1`).
- Remove any code that treats `sys+0x151` as a pause.
- Map actions to DEFAULTK row + 1: ids above (Esc=0x22, F1=0x23, Combo=0x24, F7=0x25, F8=0x26, F9=0x27, F12=0x28, M=0x29, O=0x2E, F5=0x35, F6=0x36).

### Unresolved within Q4.8
- Exact Esc test inside the ingame menu (strong-inference only).
- Meaning of `DAT_00a500c2` (the `0xA500B2` struct, `+0x10`): read as `!= 5` for the world update and `== 9` in `0x751750`; **no writer found** (only read via the struct pointer).
- Which of the 6 remaining pause-capable interfaces is which (ids above).

---

## Q4.9: screen coordinates (1024x768)

### Conventions (confirmed)
- Sprite draw: `FUN_00633500(x, y, layer, "SPRITE", atlasTexture, color, ...)` places the sprite's top-left at (x, y) with the sprite's own size from `INTERFAC.SET` (`+0x34` width, `+0x36` height). Optional crop args let a bar be drawn at partial width.
- Text draw: `FUN_006255d0(x, y, layer, str, font, color, maxX, align, ...)` (single line, returns the end x), `FUN_00626080(x, y, layer, str, font, ...)` (number), `FUN_00626130` / `FUN_00626e00(x1, y1, x2, y2, ...)` (boxed text).
- Third argument = draw layer or state (HUD = 9, centered panels = 6/5/3, menu = 1, letterbox = 1).
- Many modal panels are **centered 800x600**: origin = ((W-800)/2, (H-600)/2) = **(112, 84)** at 1024x768.
- All of these live in the interface draw functions listed in Q4.8's draw order. I extracted the main HUD (`0x6F9B60`, `0x6F9970`, `0x6F9A60`), the F1 panel (`0x6F6280`), the ingame menu slide targets (`0x6F43E0`), the main-menu widget creation (`0x709090`) and slide targets (`0x70D670`, `0x70ACB0`). The remaining ~25 interfaces are **not extracted** (see "Not done").

### Main HUD (mission), function `0x6F9B60`/`0x6F9970`/`0x6F9A60`
Texture/atlas: sprites come from table `MAINGAME` (92 sprites); target panel from `MGEXP`/`MAINGAME` second texture (`param+0x1C`). Font handles are runtime values, not resolved.

| Element | x | y | Sprite | Notes |
|---|---|---|---|---|
| Player panel | 0 | H-0x6C = **660** | `PANEL` | |
| Player HP bar | 0x8D = **141** | H-0x3A = **710** | `PHPBAR` | width crops with HP ratio |
| Player EP bar | 141 | H-0x2A = **726** | `PEPBAR` | |
| Player level/XP bar | 141 | H-0x14 = **748** | `PLVLBAR` | |
| HP number | 0xF2 = **242** | H-0x3D = **707** | text, `FUN_00626080` | |
| EP number | 242 | H-0x2D = **723** | text | |
| Level number | 242 | H-0x17 = **745** | text | |
| Boxed text (name) | 0x68..0x7B, 0x?, y = H-0x18..H-0xD = **744..755** | | `FUN_00626130` | hero name box |
| Boxed text | x 0x69, y H-0x38..H-0x2D = **712..723** | | `FUN_00626130` | |
| "BACK" sprite | 0x12 = **18** | H-0x4D = **691** | `BACK` | only if `param & 1`, HUD not hidden |
| Mission-8 counter text | 0x337 = **823** | 0xDC = **220** | text via `FUN_004DCB60(DAT_00a591d8)` | only when `DAT_00a58fa7 == 8` |
| Hero slot frame k | tbl64C[8-n+k] + W - 800 | H-0x5A = **678** | `HR_FRAME` | k = 0..n-1 slots right-aligned; `tbl64C[i] = 0x45 + 0x5C*i` = **69, 161, 253, 345, 437, 529, 621, 713**, so for W=1024 x = **293 + 92*(8-n+k)** shifted as `tbl + 224` |
| Hero portrait (large) | tbl64C + W - 800 | H-0x64 = **668** | per-hero sprite | |
| Hero small icon | tbl64C + W - 0x30C = + 244 | H-0x8C = **628** | sprite | |
| Hero bottom icon | tbl64C + W - 0x31A | H-0x15 = **747** | sprite | |
| Command base | tbl64C + W - 0x31E | H-0x19 = **743** | `CMBASE` | |
| Morale pips | tbl64C + W - 800 + tbl6CC[i], tbl6CC = {60,51,42,33,24,15} | H-0xD = **755** | `CMORAL` | 9 px apart |
| Top of portrait | tbl64C + W - 800 | H-0x64 = **668** | `CPTOP` | |
| Target (enemy/building) panel | 0 | 0x15 = **21** | per-target icon | atlas `param+0x1C` |
| Target sword frame | 0 | 0x68 = **104** | `SWORD` | |
| Target HP bg / bar | 0x2E = **46** / 0x2F = **47** | 0x72 = **114** | `SWORDBG` / `EHPBAR` + `EHPTIP` | tip at x+0x2F+len |
| Second target bar | 0x43 = **67** | 114 | `EHPBAR` + `EHPTIP` | |
| Target base | 0 | 0x50 = **80** | `SBASE` | |
| Target type icon | 8 | 0x3C = **60** | `TOWER`/`WOODGATE`/`TRUNK`/... | by building type |
| Target name text | 8 | 0x82 = **130** | text | |

Table values at `0x9DE64C..0x9DE6E0` (verified by `m:` dump): `tbl64C = 69+92i`, `tbl66C = 115+92i`, `tbl68C = tbl64C`, `tbl6AC = 83+92i`, `tbl6CC = {60,51,42,33,24,15}`, `tbl6E4 = 131+92i`.
`HR_FRAME` rows use `tbl64C`; large portraits use `tbl64C`; small icon overlays use `tbl66C`/`tbl6AC`. The exact assignment of the other tables to sprites is [strong-inference] from the pattern above.

### F1 character-details panel `0x6F6280` (selected hero card)
`highligh` hit areas are 6 slots from table `DAT_00a277D8` (stride 0x10, hit rect = slot origin to size of `highligh`, offset by -8 from the mouse). Drawn items: sprite at (8, 8) (backdrop), `EXPBAR` at (0x4A=74, 0xA8=168) cropped to the XP ratio, `coins1..4` at (0x18=24, 0xCC=204) chosen by gold < 2000 / 4000 / 6000, text box (0x24, 0x1F, 0x108, 0x66), level text (0x1A, 0x7B, 0x44, 0xAD), numbers at (0x108=264, 0x7A=122), (264, 0x8F=143).

### Ingame menu (Esc) `0x6F43E0` slide targets
Title/backdrop slides to (0x124, 0x6E) = (**292, 110**). Eight buttons slide to **x = 0x100 = 256**, y = **114, 182, 250, 318 (0x13E), 386, 454, 522, 590 (0x24E)** (step 68), with start delays 0x2C, 0x58, 0x84, 0xB0, 0xDC, 0x108, 0x134, 0x160 ms (44 ms steps), plus a 9th element to (0, 0x2C8 = 712). Slide speed 3500.0 px/s (`0x455AC000`) with sound `BUTTON_SLIDE_MANY`.

### Main menu `0x709090` (widget creation) + `0x70D670`/`0x70ACB0` (slide targets)
Layout uses `local_c = 0` (the branch with `DAT_00a48858 != 0` uses 500; unused at 1024x768). Initial resting positions are **off-screen to the left at x = -512** and slide to x = 0.

Text-button hit rectangles (x1, y1, x2, y2) before sliding (`FUN_00621540`):

| Group | Buttons (MAINMENU row ids) | y1..y2 |
|---|---|---|
| Main (5, row ids 1,2,3,11?,4) | rows 1, 2, 3, **11 (0xB)**, 4 | 224..296, 300..372 (0x174), 376..448 (0x1C0), 452..524 (0x20C), 528..600 (0x258); x -512..0 (height 72, step 76) |
| Submenu (5, row ids 5..9) | rows 5, 6, 7, 8, 9 | 224..272 (0x110), 276..324 (0x144), 328..376 (0x178), 380..428 (0x1AC), 432..480 (0x1E0); x -512..0 (height 48, step 52) |

Slide-in targets (`FUN_0061E020(x, y, speed, ...)`): main buttons to x=0 at y = 224 / 300 / 376 / 452 / 528 (0xE0, 0x12C, 0x178, 0x1C4, 0x210), speed 3500.0; submenu to x=0 at y = 224 / 276 / 328 / 380 / 432 (0xE0, 0x114, 0x148, 0x17C, 0x1B0).

Decor sprites (`FUN_00629660`, atlas `MENU1024`), initial position then slide target:

| Sprite | start (x, y) | slide target |
|---|---|---|
| `alab_s` | (0, 0) | static |
| `alab_l` | (-188, 0) | (0, 0)? `0x70ACB0` moves group to x=0 / -188 (0xFFFFFF44) |
| `alab_r` | (1024, 0) | x=1024 |
| `gold_l` | (45, 0) | |
| `gold_r` | (755, 0) | |
| `lea_l` | (-264, 0) | |
| `lea_r` | (1024, 0) | |
| `sphere` | (32, 0) | |
| `stripe` | (240, 744) | |
| `logo_bar` | (1024, 16) | slides to (0, 16), speed 0x45F00000 = 7680 px/s |
| title A | (288, 26) | |
| title B | (-45, 150) | |

The exact start/target pairing of each decor sprite is **strong-inference**: the group-move calls in `0x70D670` use targets x = -188 (0xFFFFFF44), 1024, -264 (0xFFFFFEF8), 1024, ... with speeds 705.0, 1000.0 (0x44304000, 0x44778000) and y = 0 / 16, which matches the sprite list but I did not tie each move to a widget index.
State machine in `0x70ACB0`: intro delay 1000 ms (`+0x342A`), slide-in (`MENU_SLIDE_IN` sound), then the 5 main buttons; selecting a button sets one of the byte flags at `+0x3415..+0x341C`; `+0x3414` toggles main vs submenu, `+0x3412/+0x3413` busy/done. Start New Game, Load (`FUN_0074DA40(0,0)`), Options (`FUN_0073C9D0(0)`), Quit are among them.

### Other centered panels seen (origin (112, 84) = ((W-800)/2, (H-600)/2))
- `0x6C4070` (shop/buy-type window): backdrop at (112, 84); gold text (112+0xC9, 84+0x1D4); item text boxes (112+300, 84+0x10, ...), (112+0x23C, 84+0x10, ...).
- `0x6C3690` (portrait window): `portrait` at (112+8, 84+8) and (112+8, 84+0xE0); name text boxes at (112+0x3C, 84+0xB0) and (112+0x3C, 84+0x188).
- `0x6E05A0` (letter): panel at ((W-0x274)/2, (H-0x2E6)/2) = **(198, 13)**, size 628x742; seals `e_seal` at +(0x34, 0x58), `f_seal` at +(0x1C0, 0x22C).
- `0x6D23B0` (generic message): `BORDER` at (0x180 = 384, 100), text box (0x188, 0x6A, 0x28C, 0xA2).
- `0x6DF180` (kill panel): `panel` at (0x1AC = 428, 8) with `ficon`/`hicon`/`ticon`.
- `0x6CE450`: letterbox masks `mask_t` (0, 0) and `mask_b` (0, 640) drawn last.
- Frame-rate debug overlay in `0x4D48F0`: labels at x = 300 / 500, values at 400 / 600, y = 20, 40, 60, 80, 100 (`DAT_00a3a2ac` toggle, debug only).

### Not done
Per-widget screen coordinates for the remaining interfaces (option menu, save menu, objectives/mission brief, inventory, barracks, armory, workshop, buy, scenario start/end, game over, victory, credits, intro, help box, minimap, message array/log, military balance, kill, attack combo, critical attack, RTS icons). The extraction method is the same (decompile the interface's draw function, regex the `FUN_00633500`/`FUN_006255d0`/`FUN_00626080`/`FUN_00626130`/`FUN_00626E00`/`FUN_00621540`/`FUN_00629660` calls, resolve `DAT_00a4885c`/`DAT_00a48860` relative terms). I left a reusable extractor at `/private/tmp/claude-501/s/253830098305/scratchpad/agent8/ext2.py` and `Q2.java`/`gq2.sh` (adds `dall:<start>:<end>` and `w:<hex>` commands). Confidence: Q4.9 is **partial**: main HUD, F1 panel, ingame menu and main menu confirmed-by-code, everything else unresolved.

### GO CHANGE (Q4.9)
Create `internal/ui/layout.go` with a `Layout{W,H}` computed from the window (1024x768 virtual canvas) and implement the above as functions of (W,H), for example `playerPanel = (0, H-0x6C)`, `heroFrame(k) = (tbl64C[8-n+k]+W-800, H-0x5A)`, `center800 = ((W-800)/2, (H-600)/2)`. Sprite sizes come from `INTERFAC.SET` (`WIDTH`,`HEIGHT`). Keep the 3500 px/s slide speed for menu buttons.

---

## Q3.5: `.map` marker records

### ANSWER (confidence: strong-inference from data, loader NOT found)
Format of `map\scenarioN\*.map` (verified on all 40+ files; `size = 4 + 164*count` exactly, except `S2L1w.map` where records are **162** bytes):
```
u32  count
record[count]  (164 bytes each; world maps *w.map: 162)
  +0   u16  = 0x0040      (capacity of the next string field)
  +2   char name[64]      marker id, e.g. "fcastle_s1l1", "fcampS1L1", "ecampS1L1"
  +66  u16  = 0x0008      (capacity of the next field)
  +68  char icon[8]       icon sprite name: fcamp, e_camp, e_town, fcastle, fpotion, fweapon, ftown/Ftown, fbarrack, e_castle, ironmill, sawmill, workshop, siege (case varies)
  +76  4 bytes            zero in all samples
  +80  u16  = 0x0040      (capacity of the next string field)
  +82  char label[64]     empty in all samples (probable localized text key)
  +146 i32  x             e.g. 8116 (castle S1L1), 12000 (camps)
  +150 i32  y             e.g. 726, 14000
  +154 i32  v             e.g. 2000 (castle), 170 (camps)    (radius/size? [?])
  +158 6 bytes            zero
```
`S1L1w.map`, `S3L1w.map`, `S5L1w.map` contain `count = 0`. The `*w.map` world-strategy maps have 162-byte records (2 bytes shorter, field layout unverified).
The icon names look like sprite names (`MAPICON` table, 48 sprites).
I could not locate the loader (the 0xA4 stride hits in `0x4B0A10..0x4B1D94` belong to `modelres.cpp`, unrelated). The semantic of `x`, `y`, `v` (world units vs minimap pixels, `v` = radius) is therefore unconfirmed.

### GO CHANGE
Add a parser in `internal/format` (or `world`): read `u32 count`, then `count` records using the layout above; derive the record size as `(len-4)/count` (164 normal, 162 for `*w.map`) and fail on any other. Expose `Name`, `Icon`, `X`, `Y`, `V`. Mark `X/Y/V` units as [?] until the minimap draw (`0x6CA230`/`0x6C4070`, MAPICON) is read.

---

## Q1.5 remainder (options UI to option bytes)
**Not done.** The options menu is opened by `FUN_0073C9D0` (page 5); its widget handlers (`0x73xxxx`) were not read within the budget. Unresolved.

---

## New discoveries (extend or contradict docs)
1. `sys+0x151` never written: dead flag (contradiction, see top).
2. Pause = `FUN_0042F930(speed=0)` + `DAT_00a500d2` (running flag) + `DAT_00a500d0` (saved speed, stored as int). Speed 0 also silences/pauses listeners via `FUN_0045F6B0/0049C080/0063C6D0`.
3. Action ids in the original = DEFAULTK row index + 1 (ids 0x22..0x29 = menu pages; 0x2E objectives; 0x35/0x36 quick save/load; 0x19..0x20 hero switch rows 0x18..0x1F; 0x18 switch character; 0x17 action/RTS toggle). The DEFAULTK table has 55 rows (index 0..54, headings included) at STD.SET offset 282586 (record 47 bytes, header 225).
4. The ingame-menu hotkey dispatcher (`0x6F5A70`) implements direct page switching and a toggle-close rule; sub-screens receive a "came from ingame menu" flag.
5. Interface init order and shutdown list are in `0x46F3A0` / `0x470630` (the latter lists the ~35 interface destructors).
6. The mission render order (Q4.8) fixes the z-order of every HUD layer; modals (`0x720BC0 ... 0x6CE450`) are drawn above the HUD and letterbox masks last.
7. Most modal panels are 800x600 centered at (112, 84); the letter is 628x742 at (198, 13).
8. `.map` marker record layout (Q3.5), 164-byte records with 3 int32 fields at +146.
