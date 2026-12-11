# i22 - UI geometry leftovers (Q4.9 / Q4.13 / Q4.25 remainder)

Scope: raw interface rows still open after i2/i9/i10/i15: ending slideshow, main-menu choreography, loading-screen alpha, options/menu fonts, kill / upgrade / military-balance / attack-combo / "scenario start/end" classes, menu sounds and music. Method: text dump (`dq.py`) plus raw disassembly (`dis.sh`, then a small throw-away script that rebuilt every `ecx`/pushed-argument list of the animator calls, because the decompile hides `this`). Tags: [C] read from code with constants resolved, [S] strongly supported, [H] inferred, [U] unknown. Addresses are VAs.

## 0. Surprises first
1. **`scenario_end` and `scenario_start` in the h5 appendix are not screens.** h5 groups rows by "nearest preceding constructor". The `scenario_end` rows (`0x756430`) are the **loading screen** (mode 12, i15 Q7); the `scenario_start` rows (`0x75FBA0/0x760050/0x760B70/0x761340`) are a generic paged-list widget (`PAGE_OT/OV`, `aw_l/aw_r` arrows, `hl_bar`, `hl_mark`) and the **full-screen black caption fade** already in Go (`caption.go`). No separate "scenario start/end" interface exists [S].
2. **`military_balance` (0x4AF4C0) is a stub**: its constructor only sets a flag and a pointer; the only other references to its global (`0xA411C0`) are atexit stubs. Nothing draws it. [C]
3. **`0x70D670` is an instant reset, not a slide-out.** Every call in it has the `instant` flag set, so leaving the main menu is a teleport of all widgets to their start positions (no leave choreography exists) (corrected by i41#2.3: `0x70D670` is instant, but `0x70ACB0` runs leave animations before it: rows leave first, Load / Options fade Joan and the stripe, Credits and a difficulty choice run the intro cascade backwards); i15 Q10 described it as "slides out at 705..7680 px/s" - the speeds are arguments that are ignored when `instant=1`. [C]
4. The decor intro is a **chain triggered by widget state** (alpha == 1.0, x == target), not by timers; the "Joan fade" is a 1.0/s alpha (1 s) started after the logo. §2.
5. The ending slides are **Ken-Burns pans built from the UI animator** (scale factor relative to the *current* size, speed in px/s along the size-change vector). The pan table is in §4 and the raw call dump in Appendix A. [C]
6. Kill panel (0x6DF180) is the **script-driven mission-goal counter** (script verbs `0x65E810` show / `0x65E850` hide), not a combat "kill" screen. The "upgrade" overlay (0x6E60F0/0x6E6490) is a debug combo list. §5.

## 1. The widget animator (`0x61E020`, `0x61EA80`, `0x61F1B0`, `0x61E370`) [C]
All UI elements that slide/zoom/fade share one base object: rect `x1,y1,x2,y2` = `+9,+0xB,+0xD,+0xF` (int16), alpha float `+0x11`. Call sites hide `this` (ECX). Thunks: `0x403454` = move, `0x401dde` = scale, `0x4034e0` = alpha, `0x407987`/others unrelated.

| call | args (after `this`) | meaning |
|---|---|---|
| `0x61E020` move | `(x, y, speed, accel, instant, delay_ms)` | move the **top-left** to (x,y). `instant!=0` teleports (keeps size). Else velocity vector = speed * unit(dx,dy) (atan2 of the delta), `speed += accel*dt` every frame (`0x61F930`), `delay_ms` counts down first. No-op if already there. `speed < 0` or (`speed==0 && accel<=0`) cancels. |
| `0x61EA80` scale | `(factor, speed, accel, anchor, instant, delay_ms)` | **new size = trunc(factor * current w), trunc(factor * current h)** (factor is relative to the current rect, not the sprite). `instant` resizes at once, else the width/height change at `speed` px/s along the vector (dw,dh) (`0x61F980`: `acc += dt/1000*speed*(sin,cos)` of atan(dw/dh); whole pixels are applied each frame). Anchor = which corner/edge stays fixed (cases of `0x61EA80`): 0 = bottom-right (x2,y2), 1 = centre, 2 = top-left (x1,y1), 3 = top-right, 4 = bottom-left, 5 = x centred + top edge (y1) kept, 6 = x centred + bottom edge (y2) kept; anchors > 6 or < 0 do nothing. Factor 1.0 or < 0 is a no-op. |
| `0x61F1B0` alpha | `(target 0/1, rate_per_s, accel, instant, delay_ms)` | alpha moves to target at `rate` units per second (`0x61F2E0/0x61F310`), `instant` sets it. Alpha is 0..1; the widgets draw it as `255*alpha`. |
| `0x61E370` resize | `(w, h, speed, accel, anchor, instant, delay)` | same as scale but absolute pixel size. Slide setup calls it with `instant=1` and the sprite size from `0x620B40(name)+0x34/+0x36` (sprite w/h). |

Constants: slide `accel` is usually 0; the menu rows use `accel -1500.0` (§2). Time unit is the frame real-ms `DAT_00A500B6`. In Go this is one `Tween` struct per widget; keep integer rect rounding (int16, truncation) because the ending pan is driven by sub-pixel accumulators that apply whole pixels.

## 2. Main menu (mode 3), class `0x709090`, update `0x70ACB0`, reset `0x70D670`
Widgets (decor): the ctor creates 13 sprite widgets with stride `0xB7` starting at object offset `0x2AC7`. Mapping by creation order, confirmed against the move targets in `0x70D670` [C for the movers (alab/lea/logo_bar), S for the alpha-only ones]:

| idx | offset | sprite (INTERFAC.SET MENU1024) | start state (0x70D670) | intro action |
|---|---|---|---|---|
| 0 | 0x2AC7 | `main` (menu1024 1024x768 backdrop) | alpha 0 | alpha -> 1 at 3.0/s |
| 1 | 0x2B7E | `alab_l` 188x768 | x=-188,y=0 | -> (0,0) at 1200 px/s |
| 2 | 0x2C35 | `alab_r` | x=1024 | -> (836 (0x344),0) at 1200 |
| 3 | 0x2CEC | `alab_s` (0,0) | alpha 0 | alpha -> 1 at 4.0/s |
| 4/5 | 0x2DA3/0x2E5A | `gold_l` (45,0) / `gold_r` (755,0) | alpha 0 | alpha -> 1 at 4.0/s |
| 6 | 0x2F11 | `lea_l` 264x768 | x=-264 | -> (0,0) at 1600 px/s |
| 7 | 0x2FC8 | `lea_r` | x=1024 | -> (760 (0x2F8),0) at 1600 |
| 8 | 0x307F | `sphere` (32,0) | alpha 0 | alpha -> 1 at 4.0/s |
| 9 | 0x3136 | `stripe` (240,744) | alpha 0 | alpha -> 1 at **2.0/s** |
| 10 | 0x31ED | `logo_bar` 1024x172 | x=1024,y=16 | -> (0,16) at **7680** px/s |
| 11 | 0x32A4 | `logo` | alpha 0 | alpha -> 1 at 4.0/s |
| 12 | 0x335B | `joan` 1024x768 (the Joan portrait) | alpha 0 | alpha -> **1** at **1.0/s** (1 s fade) |

Rows (5 main + 5 sub-menu) at object offsets `0x6C5,0xA0B,0x13DD,0x1097,0x2781` and `0x1723,0x1A69,0x1DAF,0x20F5,0x243B` (+9 for x); start x = -512 at y 224/300/376/452/528 (main) and 224/276/328/380/432 (sub), reset exactly like this in `0x70D670` (instant). [C]

**Intro timeline** (`0x70ACB0`, runs while no button flag is set; every step is a state predicate, evaluated every frame, so they fire in the first frame the condition holds) [C]:
0. Hold 1000 ms (`+0x342A += DAT_00A500B6` until >= 1000).
1. idx0 alpha == 0 and not animating -> idx0 alpha(1, rate 3.0), play `MENU_SLIDE_IN`.
2. idx0 alpha == 1 and `alab_l.x == -188` -> `alab_l` to (0,0) and `alab_r` to (836,0), speed 1200.
3. `alab_l.x==0 && alab_r.x==836 && lea_l.x==-264` -> `lea_l` (0,0), `lea_r` (760,0), speed 1600 (starts as soon as the alab pair arrived).
4. `alab` pair arrived and `alab_s` alpha == 0 -> `alab_s` alpha 1 at 4.0.
5. `lea` pair arrived and `alab_s` alpha == 1 and `gold_l` alpha == 0 -> `gold_l`,`gold_r` alpha 1 at 4.0.
6. `gold_l`,`gold_r` alpha == 1 and `logo_bar.x == 1024` -> `logo_bar` to (0,16) at 7680.
7. `logo_bar.x == 0` and `logo` alpha == 0 -> `logo` alpha 1 at 4.0.
8. `logo` alpha == 1 and `sphere` alpha == 0 -> `sphere` alpha 1 at 4.0.
9. `logo` alpha == 1 and `joan` alpha == 0 -> `joan` alpha 1 at **1.0/s** (this is the "Joan fade", 1.0 s).
10. `sphere` alpha == 1 and `joan` alpha > 0.7 (double `0x9CFA00` = 0.7) and `stripe` alpha == 0 -> `stripe` alpha 1 at 2.0.
11. Rows: when `stripe` alpha == 1 and row0.x == -512 -> row0 move to (0,224) speed **3500**, accel **-1500** and sound `BUTTON_SLIDE_MANY`; each next row starts the frame the previous row's x > -301 (`-0x12D`) (so a ~0.06 s ripple: 3500t - 750t^2 = 211 px); when a row's x is within [-409.6, 0) (double `0x9DEC80` = -409.6) its accel is overwritten with **-4000.0** (`0xC57A0000`, brake near the end; the row still arrives, the speed at arrival is ~3000 px/s). Targets y = 224,300,376,452,528.
Total intro length is therefore dominated by the 1000 ms hold plus roughly 0.15 s (alab) + 0.2 s (lea, in parallel) + alpha chains of 0.25 s each + 1 s joan; Go can simply run the predicates.

**Sub-menu** (New Campaign): rows 5..9 slide the same way (to x=0 at y 224/276/328/380/432, 3500/-1500/delay 0, sound `BUTTON_SLIDE_MANY`), the main rows are first sent back **to x=-512 at speed 10 px/s with accel +12000.0** (`0xC1200000...`: `0x41200000`=10.0, `0x463B8000`=12000.0), an ease-in leave (512 px in sqrt(2*512/12000) = 0.29 s). Cancel/Esc reverses it: sub rows leave with the same (10, +12000), then main rows slide in again (3500, -1500); sound `MENU_SLIDE_OUT` is played at the cancel (`0x70B94A`) [S for which of the two branches plays it].
**Leave (Start/Credits/Quit/Load/Options)**: `0x70D670` (instant reset of all 13 decor + 10 rows, clears the nine flags `+0x3412..0x341D`, `+0x342A = 0`) then the mode setter. There is no slide-out animation. [C] (corrected by i41#2.3: the leave is animated in `0x70ACB0`; the reset and the mode setter run only after the rows, and for Credits / difficulty the reversed cascade, have finished.)
**Sounds [C]:** `MENU_SLIDE_IN` (step 1), `BUTTON_SLIDE_MANY` (rows, sub rows, every options/save/ingame-menu page slide), `MENU_SLIDE_OUT` (cancel) (corrected by i41#2.3: played once by the difficulty choice, not by Cancel / Esc), `OBJECTIVE_ADD` (cheat `coronation`). **No hover/click sound exists in the menu code** (the only sound strings referenced from `0x70A370`/`0x70ACB0` are these four; buttons are generic widgets without audio) [S]. **Music:** director type 3 in modes 0,1,3,15 (FACTS "Music director 0x4E6FE0", i7); the menu does not start music itself.
**Fonts [C]:** main rows `Goudy_bold_24`, difficulty rows `Goudy_bold_20` (i15 Q6; both confirmed in the registry).
**Go spec:** `ui/mainmenu.go`: replace any timed slide with the predicate chain above; keep `Tween` semantics of §1; speed/accel numbers exactly as listed; reset is instant.

## 3. Loading screen (mode 12) visuals - additions to i15 Q7 [C]
Alpha formulas (disassembly of `0x756430`; `255.0` = `0x9CFB68`, `1000.0` = `0x9CF778`, `2000.0` = `0x9CFB6C`, `500.0` = `0x9D5384`): with `e = DAT_00A500B2 - obj+0x86` (ms in the phase):
- phase 0: no fade, `scr` (0,194), `bg` (0,0) and the three black bars `0x632A70(0,0,0x3FF,0xC1)`, `(0,0xC2,0x3FF,0x245)`, `(0,0x246,0x3FF,0x307)` layer 5, colour `0x42A260(0xFF,0xFF,0xFF,0xFF)` vertex tint [fills are drawn with the fill primitive's own colour; treat them as opaque black bars at alpha 255 - the colour object of the fill is the tint of the first sprite `0x42A260(255,255,255,255)`, so [S] bars are opaque].
- phase 1: `a = ftol(min(e,1000)/1000*255)`: `title` fades in (picture + bg stay opaque).
- phase 2: same formula over 1000 ms: `name` (+ `s5-partN` on M5) fades in.
- phase 3: `a = 255 - ftol(min(e,2000)/2000*255)`: picture, title, name fade out together (2000 ms).
- phase 4: `a = ftol(min(e,1000)/1000*255)`: SL_COM `bg`/`frame`/`LOADING` fade in. Kind 2 waits to `e >= 5000`.
- phase 5: the progress bar is drawn at x = progress*2+405 (progress 0..100, smoothing `obj+0x71`); two `ftol` uses (`0x9CF9C4`, `0x9CFCA0`) scale the smoothed value; Go: draw the bar at `405 + 2*p`, y=708.
- phase 6: `a = 255 - ftol(min(e,2000)/2000*255)` (everything fades out, 2000 ms).
- phase 7: `a = ftol(min(e,500)/500*255)` for 500 ms, then mode 9 (`setter(9)`), speed 1.0.
Black backdrop is the engine clear colour (no dedicated quad). Mission index and picture selection as in i15 Q7.

## 4. Ending slideshow (`0x6CE100` ctor, `0x6D19E0(type)` show, `0x6CE450` update+draw, `0x6D1F20` load texture, `0x6D2280` release)
i15 Q8b has the state machine and trigger sites; this section adds the per-slide visuals. [C unless noted]

**Widgets:** A = obj+0x08 (slide image), B = obj+0xBF (subtitle text block), C = obj+0x176 (the "Fin" sprite, good ending only), each with the §1 animator. Text blocks are wrapped by `0x6299B0(w, h, 10, 1, 1, 0, -1)` with the text set by `0x6298C0(ENDING|n)`; font object `0xA52768` = `dauphin_14_bold` (`obj+0x53C` set at show). Image textures: `0x6D1F20` loads **`G_END1..G_END8` / `B_END1..B_END5`** (the INTERFAC.SET tables of the same names, sprites `good1..good8` / `bad1..bad5`): states 1-2 -> G_END1, 3-4 -> G_END2, 5-6 -> G_END3, 7-8 -> G_END4, 9-10 -> G_END5, 11-12 -> G_END6, 13-14 -> G_END7, 15-16 -> G_END8 (bad: 1-2 B_END1, 3-4 B_END2, 5-8 B_END3, 9-10 B_END4, 11+ B_END5; the `ENDING` table texture with `mask_t/mask_b/fin` is loaded alongside); `0x6D2280` releases the previous texture at every even-state swap. Letterbox masks `mask_t` (0,0) and `mask_b` (0,640) drawn last every frame.

**Opening (`0x6D19E0`):** good: A alpha 0 instant; A resized to sprite `good1`; A at (-745,-53); B alpha 0; B at (40,20), wrap (590 x 220) = `0x24E,0xDC`. Bad: sprite `bad1`; A at (-109 (0xFFFFFF93),-67 (0xFFFFFFBD)); B at (400,768), wrap (950 x 1068) = `0x3B6,0x42C`. Both: obj+0x231 = 0, timer 0, modal pause (`DAT_00A500D2` cleared and speed restored at hide via `0x42F930(0)`).

**Slide recipe.** At every swap (even state) A is resized to the new sprite size, then:
1. `A.alpha(1, 0.2/s)` (5 s fade in; 1.0 = full),
2. `A.scale(1.779 [0x3FE3B646], instant)`: the picture is first enlarged to **177.9 %** (1822 x 1323 for a 1024 x 744 sprite),
3. `A.move(x0,y0, instant)` (the start offset, always negative: the enlarged picture is positioned so that the window shows one corner),
4. then either a **zoom-out** `A.scale(f, speed, 0, anchor)` (relative to the 177.9 % size, so the end size is 1.779*f of the sprite, always >= 1.0 of the screen) or a **pan** `A.move(x1,y1, speed)` (size stays 177.9 %).
Fade-outs: `A.alpha(0, 0.2/s)` at the first threshold of the show state, `B.alpha(0, 0.3/s)` at the second; the swap happens when both are 0.

Per-slide table. `W = 1024`. Columns: sprite, start offset of the 177.9 % picture (x,y), motion, text. "zoom f @v/anchor a" = `A.scale(f, v, 0, a)`; "pan (x,y) @v" = `A.move(x,y,v)`. Text rows: B at start (x,y) with wrap box (w x h), alpha 1 instant, then scroll `B.move(tx,ty,v,accel,delay)`; "static" = B placed, alpha 1 at the given rate. Timers are ms of the state timer (state number = the *show* state after the swap).

| show state | image | start offset | motion | text (ENDING n) |
|---|---|---|---|---|
| G1 | good1 | (-745,-53) | zoom 0.63 @33 / 3 | n=1 static (40,20) wrap 590x220, B alpha 1 at 0.5/s delay 2000 |
| G3 | good2 | (-745,-453) | pan (-45,-53) @33 | n=2 (450,768) wrap 1000x968 -> (450,460) @45 accel -3.0 delay 2000 |
| G5 | good3 | (-399,-53) | pan (-399,-453) @32 | n=3 same box/scroll as n=2 (450,768)->(450,460) @45 accel -3.0 delay 2000 |
| G7 | good4 | (-58,-53) | zoom 0.63 @50 / 2 | none (silent slide) |
| G9 | good5 | (-745,-53) | zoom 0.562 @44 / 3 | n=4 (450,768) wrap 1000x968 -> (450,460) @50 accel -4.0 delay 1500 |
| G11 | good6 | (-740,-277) | pan (-58,-277) @30 | n=5 static (50,460) wrap 600x660 alpha 1 at 0.5/s delay 2000 |
| G13 | good7 | A scaled 1.779 then 0.615 (instant) = 1.094x, offset (-53,-70), A alpha delay 3000 | zoom 1.627 @37 / 5 | n=6 static (237,0) wrap 787x768 alpha 1 at 0.5/s; at the second threshold n=7 same box (state 14, plays END_GOOD_7) |
| G15 | good8 (Fin art) | 1.779x offset (-399,-530), A alpha 1 at 0.2 delay 3000 | zoom 0.617 @30 / 6 | none; at t>=19500 A alpha 0 (0.2/s) and B alpha 0 (0.5/s); when B == 0 widget C (`fin` 294x186) alpha 1 at 0.5/s; hold until timer >= 4000 then C alpha 0 at 0.2/s; when C == 0 teardown |
| B1 | bad1 | scale 1.779 then 0.682 (instant, 1.213x), offset (-109,-67) | zoom 1.333 @19 / 4 | n=9: B at (400,768) wrap 950x1068 -> (400,-300) @33 delay 2000, alpha 1 instant |
| B3 | bad2 | (-743,-519) | zoom 0.615 @38 / 0 | n=10 (60,768) wrap 610x1068 -> (60,-300) @39 delay 2000 |
| B5 | (bad2 stays) | - | - | n=11 static (237,0) wrap 787x768 alpha 1 at 0.3/s |
| B7 | bad3 | (-53,-53) | pan (-745,-502) @50; later (state 7 branch) extra `A.scale(0.615, 33, 0, anchor 0)` | n=12 + n=13 (two strings concatenated) static (237,0) wrap 787x768 alpha 1 at 0.4/s |
| B9 | bad4 | (-55,-278) | pan (-744,-278) @28 | n=14 + n=15 (65,768) wrap 615x1068 -> (65,-300) @35 delay 1500 |
| B11 | bad5 | 1.779x offset (-399,-514), A alpha delay 2000 | zoom 0.617 @30 / 6 | n=16 static (237,0) wrap 787x768 alpha 1 at 0.5/s |
| B13 | (bad5 stays) | - | - | n=17 static, alpha 1 at 0.5/s |
Fades per show state (A alpha 0 at 0.2/s when the first threshold is reached; B alpha 0 at 0.3/s at the second; swap when both are 0): good G1 19000/21000, G3 19800/21800, G5 8750 (A only; B at the same time), G7 6750/8750, G9 14700/17700, G11 17800/20800, G13 17200/22200 (A at 17200, B at 22200 then n=7 swap); bad B1 22200/25700, B3 18900/23900, B5 14200, B7 38600, B9 20000/25000, B11 16100, B13 7700/10700. (All from the `fcomps` constants `0x9DDF90`, `0x9DDF94`, `0x9DDF54`, `0x9DDF58`, ... in Appendix A; thresholds are exact, which threshold maps to A or B is [S] by call order.) (corrected by i41#2.2, which read `ECX` at every call: good3 fades A only at 8750 and its text stays over good4; good4 fades B at 6750 and A at 8750; bad1 text rate is 0.2; bad2 fades A at 18900 and B at 23900; bad text 11 B at 14200; bad3 A and B at 38600; bad5 B at 16100; `END_GOOD_6` plays on the first frame of state 13. Use the i41 table.)
Conflict with i15 Q8b: i15 says bad state 15 "waits 4000 ms". The code (state 0xF bad branch) tests widget C's alpha (`obj+0x187`) == 0.0 and C is never raised in the bad ending (it is set to 0 instantly by `0x6D19E0`), so the teardown (`0x41C780(0)`, `0x6D1D30`, `setter(15)`) fires on the first frame of state 15; the 4000 ms only drives an A alpha fade that is never seen [S, from decompile; confirm by trace]. Good ending: C alpha 1 at 0.5/s; the 4000 ms hold is real there. (corrected by i41#2.2: the bad branch of state 14 at `0x6D0B74` raises C, so the bad ending shows Fin, fades it from 4000 ms and tears down when C is 0, about 9 s; the good ending fades C when A alpha is 0, with no 4000 ms hold.)

**Sounds [C]** (`X4050d3` = play; string at the listed address; played once, `obj+0x235` flag, gated by the state timer):
good: `END_GOOD_1` G1 t>=2000, `END_GOOD_2` G3 t>=2000, `END_GOOD_3` G5 t>=2000, none in G7, `END_GOOD_4` G9 t>=1500, `END_GOOD_5` G11 t>=2000, `END_GOOD_6` G13 at the A fade (t>=17200), `END_GOOD_7` when n=7 is placed (state 14 -> 15);
bad: `END_BAD_1` B1 t>=2500, `END_BAD_2` B3 t>=2500, `END_BAD_3` B5 t>=500, `END_BAD_4` B7 t>=500, `END_BAD_5` B9 t>=2000, `END_BAD_6` B11 t>=500, `END_BAD_7` B13 t>=500 (index = (state+1)/2).
**Teardown:** good: after the Fin hold C alpha 0 -> `0x41C780(0)`, `0x6D1D30`, mode 15 (credits); bad: immediately on entering state 15 (see conflict above). **NEXT MISSION on mission 8** (`0x720CA0`: `DAT_00A58FA7 == 8` -> `0x6D19E0(0)`).
**Go spec:** `internal/ui/ending.go`: struct with state/timer/type, three `Tween` widgets, a slide list built from the appendix, same thresholds; 1024x744 textures `g_end1..8.dds` / `b_end1..5.dds`; draw order A, B, (C), masks. (corrected by i41#2.2: the order is black, A, `mask_t`, `mask_b`, B text, C Fin; the text is drawn over the letterbox bars.)

## 5. Raw interface classes
- **Kill panel (`kill`, class 0x6DF0F0, draw 0x6DF180, show verb `0x65E810(type)` via `0x6DFE10`, hide verb `0x65E850` via `0x6DFF10`)** [C]: two independent slots, slot 1 (flag `+8`, type `+0x12`) at panel (428,8); slot 2 (`+9`, type `+0x13`) at (428,8) or (428,51) when slot 1 is shown. Each: `panel` sprite (layer 6, tint `0x5E9640(-1)` = white) at (428,y), the type icon at the same origin (`icon`/`ficon`/`hicon`/`ticon`/`gold`; type 0 icon, 1 ficon, 2 hicon, 3 ticon (timer), 4 icon, 5 gold) and the text centred (`0x626130` BOX) in (500,y+4)-(592,y+28): `"<current>/<target>"` (current from globals `0xA5918D` (type 0), `0xA59199` (1), `0xA591A5` (2); target `obj+0xA`, both via the 4-digit formatter `0x58FCA0(n,4)`); type 3 shows `"%d:%d"` = (remaining/60 % 60 : remaining % 60) with `remaining = obj+0xE - DAT_00A59171/1000` (a count-down timer). Showing hides the units' overhead flag (`unit+0x31D -> +0x52`) for player units; hiding re-enables it. Font [U] (ECX not recoverable).
- **Upgrade (`0x6E60F0` draw, `0x6E6490` click)**: a debug overlay: half-screen translucent fill `0x80C86400` on (W/2,0)-(W-1,H-1), layer 5, with the hero's combo skills (name at x=W/2+40, level at +300, white if `unit+0x12A` >= requirement, 20 px rows from y=40). The click handler is called only from the debug key handler `0x52F930`. Not reachable in normal play [S]; skip in Go.
- **Attack combo (right panel of F1, `0x6EF9E0`)** [C geometry]: `PANEL` (324,8), `SRBAR` (744,105), layer 2; ten rows at y = 110 + 28 i (`0x6E + 0x1C*i`): skill name at x=352 (`0x160`), then for the damage-type skills (`type` 0xB..0xE) `" ("` + value text appended after the name width (`0x624F00`), `+` and the second value (`0x4CB5B0(level,n)` / `0x4DABA0`), description `TXTB` (617,105+28 i)-(740,127+28 i); skill points / selected-row cursor drawn at (0x2B7, i*0x1C+0x6C); buttons `+` hit rects at `local_8+0x9EB+10*0x346`; counters at (352, 470 + 40 k) with numbers at (706, 473+40 k); icon (344,32). Fonts `Goudy12(18) black` (+ `Celtic 18pt Black` header) per i9; the red (0xFF,0x33,0x33) text is the bound key name(s) of the combo (corrected by i29; was read as a "not enough points" colour). Value-text ids `0x4CB5B0(.,{4,12,13,14,15,18})` are the combo string table (t_interf SKILL rows) [U which row].
- **Military balance**: stub (§0). **Help box 0x6B8D50** = the tooltip window of i9 (`0x6B8DB0`). **Generic popup / short message / generic message**: caller-specific text (i9 [U] remains: font passed by the caller). **Letter, workshop, inventory detail, victory, scenario start/end**: interpreted by i2 §3 / i15 Q7; nothing further found - "scenario start/end" are loading screen + caption (§0).
- **Credits / intro**: i15.

## 6. Fonts still [H] in `internal/ui/screens.go` (menu, brief, buy, options)
[C] from `mov ecx, imm` scans (script run over the option / buy ranges; see FACTS font note):
- **Options main page** (`0x73CC00` family, `0x73D3B8..0x73D65F`, 6 text sites): **`Goudy_bold_18`** (four page buttons + two bars).
- **Options sub-pages** audio (`0x73E229..0x740200`, 23 text sites): **`Goudy14(22) white`**. The video/input/game pages (`0x741000..0x74B000`) take their font from a register/stack pointer the scan cannot follow [H]: use `Goudy14(22) white`, same as audio (same widget template).
- **Buy** (`0x6C3884/0x6C390B/0x6C43BD/0x6C4454`): `Goudy12(18) inner emboss` (item), `24pt large numbers gold` (gold, `0x6C432D`), `font_verdana_10_gold` (counts, `0x6C4757/0x6C47F4/0x6C4AD0/0x6C4B6D`) - Go already has the first two as [C]; add the verdana counts.
- **Main menu**: `Goudy_bold_24` / `Goudy_bold_20` (i15). **Brief/objective**: i9 §1.3 (list `Goudy_bold_18`, titles `Goudy12 Bold Black`/`Goudy14(22) white`, numbers `goudy_bold_italic_18`).
- **Loading**: `LOADING` text font object ECX behind `0x4DE470` [U] (use `Goudy_bold_18`? not verified).
- Popup (`0x62A670`): [U] caller-specific.

## 7. Register recommendations (not applied)
Q4.9/Q4.13: all rows are now interpreted or classified: kill (counter), upgrade (debug), military balance (stub), scenario start/end (misattributed), attack combo (geometry above); only the ending per-slide motion table (appendix) and ending text/audio wiring need Go work, and the loading-screen `LOADING` font + video/input/game option fonts remain [H]. Q4.25: options/buy fonts settled as above; popup font and SMS slide geometry stay open.

## Appendix A - ending animator calls, grouped by slide swap (`0x6CE450`)
Legend: `A.`/`B.`/`C.` = widget obj+0x08 / +0xBF / +0x176; `alpha(target,rate,accel,instant,delay)`, `scale(factor,speed,accel,anchor,instant,delay)`, `move(x,y,speed,accel,instant,delay)` (accel `-1069547520` = `0xC0400000` = -3.0, `-1065353216` = `0xC0800000` = -4.0), `T4074a0(w,h,10,1,1,0,-1)` = text wrap box, `0x40xxxx()` on `ecx=$0xa57c08` = ENDING text getter (see §4), `X4050d3(decimal addr)` = sound (10346392 = `END_GOOD_1`, 10346372 = `END_BAD_1`, 10346332 `END_GOOD_2`, 10346312 `END_BAD_2`, 10346284 `END_GOOD_3`, 10346268 `END_BAD_3`, 10346232 `END_BAD_4`, 10346192 `END_GOOD_4`, 10346172 `END_BAD_5`, 10346132 `END_GOOD_5`, 10346116 `END_BAD_6`, 10346088 `END_GOOD_6`, 10346068 `END_BAD_7`, 10346052 `END_GOOD_7`), `movw $n,0x231` = new state. Each `##` header is the sprite copied by the swap; the ops after it run until the next header and include the fade code of the following show state (good branch first, then bad). The good1 swap (state 0->1) is: `A.alpha(1,0.2)`, `A.scale(1.779,instant)`, `A.move(-745,-53,instant)`, `A.scale(0.63,33,0,anchor 3)`, `B.alpha(1,0.5,delay 2000)`; bad1 is the first block below (its sprite string is `bad1`).
```
## bad1 0x6ce60a
0x6ce62b A.alpha(1, 0.2, 0, 0, 0)
0x6ce648 A.scale(1.779, 1, 0, 0, 1, 0)
0x6ce665 A.scale(0.682, 1, 0, 0, 1, 0)
0x6ce67f A.move(-0x6d, -0x43, 1, 0, 1, 0)
0x6ce69c A.scale(1.333, 19, 0, 4, 0, 0)
0x6ce6b7 B.alpha(1, 1, 0, 1, 0)
0x6ce6dd B.move(400, -300, 33, 0, 0, 2000)
0x6ce77d B.alpha(0, 0.3, 0, 0, 0)
0x6ce792 movw $0x2, 0x231(%ecx)
0x6ce7dc A.alpha(0, 0.2, 0, 0, 0)
0x6ce808 ecx=$0xa5cf98 X4050d3(10346392)
0x6ce871 B.alpha(0, 0.2, 0, 0, 0)
0x6ce886 movw $0x2, 0x231(%ecx)
0x6ce8ce A.alpha(0, 0.2, 0, 0, 0)
0x6ce8fa ecx=$0xa5cf98 X4050d3(10346372)
0x6ce967 movw $0x3, 0x231(%edx)

## good2 0x6ce98c
0x6ce9e7 A.alpha(1, 0.2, 0, 0, 0)
0x6cea04 A.scale(1.779, 1, 0, 0, 1, 0)
0x6cea24 A.move(-745, -453, 1, 0, 1, 0)
0x6cea3e A.move(-0x2d, -0x35, 33, 0, 0, 0)
0x6cea48 ecx=$0xa57c08 0x401168()
0x6cea7a B.move(450, 768, 1, 0, 1, 0)
0x6cea9c B.T4074a0(1000, 968, 10, 1, 1, 0, -0x1)
0x6ceab7 B.alpha(1, 1, 0, 1, 0)
0x6ceae0 B.move(450, 460, 45, -1069547520, 0, 2000)
0x6ceb48 movw $0x3, 0x231(%eax)

## bad2 0x6ceb6d
0x6cebc8 A.alpha(1, 0.2, 0, 0, 0)
0x6cebe5 A.scale(1.779, 1, 0, 0, 1, 0)
0x6cec05 A.move(-743, -519, 1, 0, 1, 0)
0x6cec22 A.scale(0.615, 38, 0, 0, 0, 0)
0x6cec2c ecx=$0xa57c08 0x403ce7()
0x6cec5b B.move(60, 768, 1, 0, 1, 0)
0x6cec7d B.T4074a0(610, 1068, 10, 1, 1, 0, -0x1)
0x6cec98 B.alpha(1, 1, 0, 1, 0)
0x6cecbb B.move(60, -300, 39, 0, 0, 2000)
0x6ced5b B.alpha(0, 0.3, 0, 0, 0)
0x6ced70 movw $0x4, 0x231(%ecx)
0x6cedb8 A.alpha(0, 0.2, 0, 0, 0)
0x6cede4 ecx=$0xa5cf98 X4050d3(10346332)
0x6cee4d B.alpha(0, 0.3, 0, 0, 0)
0x6cee62 movw $0x4, 0x231(%ecx)
0x6ceeaa A.alpha(0, 0.2, 0, 0, 0)
0x6ceed6 ecx=$0xa5cf98 X4050d3(10346312)
0x6cef43 movw $0x5, 0x231(%edx)

## good3 0x6cef68
0x6cefc3 A.alpha(1, 0.2, 0, 0, 0)
0x6cefe0 A.scale(1.779, 1, 0, 0, 1, 0)
0x6ceffd A.move(-399, -0x35, 1, 0, 1, 0)
0x6cf01d A.move(-399, -453, 32, 0, 0, 0)
0x6cf027 ecx=$0xa57c08 0x404d81()
0x6cf059 B.move(450, 768, 1, 0, 1, 0)
0x6cf07b B.T4074a0(1000, 968, 10, 1, 1, 0, -0x1)
0x6cf096 B.alpha(1, 1, 0, 1, 0)
0x6cf0bf B.move(450, 460, 45, -1069547520, 0, 2000)
0x6cf127 movw $0x5, 0x231(%eax)
0x6cf135 ecx=$0xa57c08 0x402658()
0x6cf164 B.move(237, 0, 1, 0, 1, 0)
0x6cf186 B.T4074a0(787, 768, 10, 1, 1, 0, -0x1)
0x6cf1a1 B.alpha(1, 0.3, 0, 0, 0)
0x6cf23e A.alpha(0, 0.2, 0, 0, 0)
0x6cf253 movw $0x6, 0x231(%ecx)
0x6cf283 ecx=$0xa5cf98 X4050d3(10346284)
0x6cf2ec B.alpha(0, 0.3, 0, 0, 0)
0x6cf301 movw $0x6, 0x231(%edx)
0x6cf331 ecx=$0xa5cf98 X4050d3(10346268)
0x6cf384 movw $0x7, 0x231(%eax)

## good4 0x6cf3a9
0x6cf404 A.alpha(1, 0.2, 0, 0, 0)
0x6cf421 A.scale(1.779, 1, 0, 0, 1, 0)
0x6cf43b A.move(-0x3a, -0x35, 1, 0, 1, 0)
0x6cf458 A.scale(0.63, 50, 0, 2, 0, 0)
0x6cf4b6 movw $0x7, 0x231(%eax)

## bad3 0x6cf4db
0x6cf536 A.alpha(1, 0.2, 0, 0, 0)
0x6cf553 A.scale(1.779, 1, 0, 0, 1, 0)
0x6cf56d A.move(-0x35, -0x35, 1, 0, 1, 0)
0x6cf58d A.move(-745, -502, 50, 0, 0, 0)
0x6cf597 ecx=$0xa57c08 0x407b58()
0x6cf5c5 ecx=$0xa57c08 0x406203()
0x6cf60a B.move(237, 0, 1, 0, 1, 0)
0x6cf62c B.T4074a0(787, 768, 10, 1, 1, 0, -0x1)
0x6cf647 B.alpha(1, 0.4, 0, 0, 0)
0x6cf6e4 A.alpha(0, 0.2, 0, 0, 0)
0x6cf6f9 movw $0x8, 0x231(%edx)
0x6cf754 B.alpha(0, 0.3, 0, 0, 0)
0x6cf7c8 A.alpha(0, 0.2, 0, 0, 0)
0x6cf7e3 B.alpha(0, 0.3, 0, 0, 0)
0x6cf7f8 movw $0x8, 0x231(%eax)
0x6cf82f A.scale(0.615, 33, 0, 0, 0, 0)
0x6cf85b ecx=$0xa5cf98 X4050d3(10346232)
0x6cf8c8 movw $0x9, 0x231(%eax)

## good5 0x6cf8ed
0x6cf948 A.alpha(1, 0.2, 0, 0, 0)
0x6cf965 A.scale(1.779, 1, 0, 0, 1, 0)
0x6cf982 A.move(-745, -0x35, 1, 0, 1, 0)
0x6cf99f A.scale(0.562, 44, 0, 3, 0, 0)
0x6cf9a9 ecx=$0xa57c08 0x40227a()
0x6cf9db B.move(450, 768, 1, 0, 1, 0)
0x6cf9fd B.T4074a0(1000, 968, 10, 1, 1, 0, -0x1)
0x6cfa18 B.alpha(1, 1, 0, 1, 0)
0x6cfa41 B.move(450, 460, 50, -1065353216, 0, 1500)
0x6cfaa9 movw $0x9, 0x231(%ecx)

## bad4 0x6cface
0x6cfb29 A.alpha(1, 0.2, 0, 0, 0)
0x6cfb46 A.scale(1.779, 1, 0, 0, 1, 0)
0x6cfb63 A.move(-0x37, -278, 1, 0, 1, 0)
0x6cfb83 A.move(-744, -278, 28, 0, 0, 0)
0x6cfb8d ecx=$0xa57c08 0x40335a()
0x6cfbbb ecx=$0xa57c08 0x405605()
0x6cfc00 B.move(65, 768, 1, 0, 1, 0)
0x6cfc22 B.T4074a0(615, 1068, 10, 1, 1, 0, -0x1)
0x6cfc3d B.alpha(1, 1, 0, 1, 0)
0x6cfc60 B.move(65, -300, 35, 0, 0, 1500)
0x6cfcfa movw $0xa, 0x231(%eax)
0x6cfd19 B.alpha(0, 0.3, 0, 0, 0)
0x6cfd5d A.alpha(0, 0.2, 0, 0, 0)
0x6cfd89 ecx=$0xa5cf98 X4050d3(10346192)
0x6cfe04 movw $0xa, 0x231(%eax)
0x6cfe23 B.alpha(0, 0.3, 0, 0, 0)
0x6cfe67 A.alpha(0, 0.2, 0, 0, 0)
0x6cfe93 ecx=$0xa5cf98 X4050d3(10346172)
0x6cff00 movw $0xb, 0x231(%ecx)

## good6 0x6cff25
0x6cff80 A.alpha(1, 0.2, 0, 0, 0)
0x6cff9d A.scale(1.779, 1, 0, 0, 1, 0)
0x6cffbd A.move(-740, -277, 1, 0, 1, 0)
0x6cffda A.move(-0x3a, -277, 30, 0, 0, 0)
0x6cfff5 B.alpha(0, 1, 0, 1, 0)
0x6d0015 B.move(50, 460, 1, 0, 1, 0)
0x6d0037 B.T4074a0(600, 660, 10, 1, 1, 0, -0x1)
0x6d0041 ecx=$0xa57c08 0x402cfc()
0x6d006e B.alpha(1, 0.5, 0, 0, 2000)
0x6d00d6 movw $0xb, 0x231(%edx)

## bad5 0x6d00fb
0x6d0159 A.alpha(1, 0.2, 0, 0, 2000)
0x6d0176 A.scale(1.779, 1, 0, 0, 1, 0)
0x6d0196 A.move(-399, -514, 1, 0, 1, 0)
0x6d01b3 A.scale(0.617, 30, 0, 6, 0, 0)
0x6d01ce B.alpha(0, 1, 0, 1, 0)
0x6d01ee B.move(237, 0, 1, 0, 1, 0)
0x6d0210 B.T4074a0(787, 768, 10, 1, 1, 0, -0x1)
0x6d021a ecx=$0xa57c08 0x408148()
0x6d0244 B.alpha(1, 0.5, 0, 0, 0)
0x6d02de movw $0xc, 0x231(%eax)
0x6d02fd B.alpha(0, 0.3, 0, 0, 0)
0x6d0341 A.alpha(0, 0.2, 0, 0, 0)
0x6d036d ecx=$0xa5cf98 X4050d3(10346132)
0x6d03ee B.alpha(0, 0.3, 0, 0, 0)
0x6d0403 movw $0xc, 0x231(%eax)
0x6d0433 ecx=$0xa5cf98 X4050d3(10346116)
0x6d04a0 movw $0xd, 0x231(%edx)

## good7 0x6d04c5
0x6d0525 A.scale(1.779, 1, 0, 0, 1, 0)
0x6d0542 A.scale(0.615, 1, 0, 0, 1, 0)
0x6d055c A.move(-0x35, -0x46, 1, 0, 1, 0)
0x6d0577 A.alpha(1, 0.2, 0, 0, 3000)
0x6d0594 A.scale(1.627, 37, 0, 5, 0, 0)
0x6d05af B.alpha(0, 1, 0, 1, 0)
0x6d05cf B.move(237, 0, 1, 0, 1, 0)
0x6d05f1 B.T4074a0(787, 768, 10, 1, 1, 0, -0x1)
0x6d05fb ecx=$0xa57c08 0x404e99()
0x6d0625 B.alpha(1, 0.5, 0, 0, 0)
0x6d0676 movw $0xd, 0x231(%edx)
0x6d0695 B.alpha(0, 1, 0, 1, 0)
0x6d06b5 B.move(237, 0, 1, 0, 1, 0)
0x6d06d7 B.T4074a0(787, 768, 10, 1, 1, 0, -0x1)
0x6d06e1 ecx=$0xa57c08 0x4035e9()
0x6d070b B.alpha(1, 0.5, 0, 0, 0)
0x6d07b9 B.alpha(0, 0.3, 0, 0, 0)
0x6d07ce movw $0xe, 0x231(%edx)
0x6d0818 A.alpha(0, 0.2, 0, 0, 0)
0x6d0835 ecx=$0xa5cf98 X4050d3(10346088)
0x6d08b6 B.alpha(0, 0.3, 0, 0, 0)
0x6d08cb movw $0xe, 0x231(%ecx)
0x6d091e A.alpha(0, 0.2, 0, 0, 0)
0x6d094a ecx=$0xa5cf98 X4050d3(10346068)
0x6d09b8 B.move(237, 0, 1, 0, 1, 0)
0x6d09da B.T4074a0(787, 768, 10, 1, 1, 0, -0x1)
0x6d09e4 ecx=$0xa57c08 0x4052ea()
0x6d0a0e B.alpha(1, 0.5, 0, 0, 0)
0x6d0a1d ecx=$0xa5cf98 X4050d3(10346052)
0x6d0a32 movw $0xf, 0x231(%ecx)

## good8 0x6d0a6e
0x6d0ace A.scale(1.779, 1, 0, 0, 1, 0)
0x6d0aee A.move(-399, -530, 1, 0, 1, 0)
0x6d0b0b A.scale(0.617, 30, 0, 6, 0, 0)
0x6d0b26 A.alpha(1, 0.2, 0, 0, 3000)
0x6d0b55 movw $0xf, 0x231(%eax)
0x6d0b74 C.alpha(1, 0.5, 0, 0, 0)
0x6d0c07 A.alpha(0, 0.2, 0, 0, 0)
0x6d0c22 B.alpha(0, 0.5, 0, 0, 0)
0x6d0c53 C.alpha(1, 0.5, 0, 0, 0)
0x6d0c68 movw $0x10, 0x231(%ecx)
0x6d0ce3 C.alpha(0, 0.2, 0, 0, 0)
0x6d0d69 C.alpha(0, 0.2, 0, 0, 0)
```

## Addendum B - Q4.25 remainder closed (second pass)

### B1. Bad ending state 15: immediate teardown confirmed [C, disassembly] (corrected by i41#2.2: wrong, the bad ending shows Fin)
**Correction (i41#2.2):** `0x6D0B74` is in the bad branch of state 14 (after `cmpl $1, +0x233`) and is `C.alpha(1, 0.5)`, so C is raised in the bad ending. State 15 bad: C alpha 0 at 0.2/s from 4000 ms, teardown when C is 0. The text below is kept for the record.
`0x6D0CF1`: `flds 0x187(%eax); fcomps 0x9CF5C4 (0.0); fnstsw; testb $0x40,%ah; je skip` followed by `0x406CF3(0)`, `0x40A894`, `0x4027FC(15)` (= `0x41C780(0)`, hide `0x6D1D30`, `setter(15)`): when C's alpha equals 0.0 the teardown runs in the same frame. C (`fin` sprite at (365,291), `0x6CE2C4`) is created with `alpha(0, instant)` in the constructor and is only ever raised in the good branch (`0x6D0B74/0x6D0C53`), the bad branch of state 15 (type check `cmpl $1,0x233` at `0x6D0C80`) only calls `C.alpha(0,0.2)` once the timer reaches 4000 (`fcomps 0x9DDE34` at `0x6D0CC0`; this call never has an effect). Therefore **i15 Q8b "bad: wait 4000 ms" is wrong; the bad ending ends on the first frame of state 15** (that is, after the state-14 fade of the last text, `B == 0`). The good ending is unchanged (Fin shown, hold until timer >= 4000 then C fade, teardown when C == 0).
Go spec: bad branch `case 15: teardown()` with no timer. [C] (corrected by i41#2.2: Fin fades in over 2 s, fades out from 4000 ms, teardown when its alpha is 0.)

### B2. Fonts
- **LOADING text (mode 12)**: `Goudy_bold_18` (`0xA48D48`), loaded into ECX at `0x75987D` (phase 4), `0x75A86E` (phase 5), `0x75B947` (phase 6) in `0x756430`. [C] (position (450,744) layer 5 as in i15).
- **Options pages**: text draw calls exist only in the main page (`0x73D2C0`, 6 sites, `Goudy_bold_18`) and in the audio page functions (`0x73E130`, `0x73EE40`, `0x73F490`, `0x73FDE0`; `Goudy14(22) white`, 23 sites). The **video, input and game page draw functions (`0x741960`.. `0x74B550`) contain no text calls at all** (`0x6255D0`/`0x626130`/wrap callers: none): their labels are the sliding sprite labels (512x56 rects) and the controls are sprites/sliders. So there is **no font for those pages** [C]; Go must draw only sprites there (any value text on the video/input/game pages that Go draws is invented; the slider values live in the config only). Save/load (`0x74E170`) is the i9 case (`Goudy14(22) white`, `Goudy_bold_18` for 4 headings, `Goudy12 Bold Black` for details; fonts at `0x74E314,0x74E3A5,0x74ED23,0x74EDB3` / `0x74E6E9..0x74EC10` / `0x74E74B,0x74E81A,0x74EC72`).
- **Popup (`0x62A670` frame class, `PopUpOk`/`PopUpCan` buttons)**: the frame (`0x62A9A0`: `TopLe/TopCe/...` sprites) and buttons draw **no text**; `+0x6A5` is a text *pointer* (set by `0x62B460`), not a font. Text is drawn by the owner: `generic_message` (`0x6D2330`, sites `0x6D2629,0x6D2D39,0x6D30B3`) uses `Goudy12(18) yellow` (`0xA58AC0`); `generic_popup` (`0x6D3940`) has no font immediate in its range [U]; `short_message`/SMS see B3. The popup-font question is thus: **Goudy12(18) yellow for generic messages, no other popup font exists** [C for generic_message, U for generic_popup].

### B3. SMS ticker geometry and timing (`i_sms.cpp`, ctor `0x6E4F10`, queue `0x6E5700`, state `0x6E5280`, pop `0x6E5D00`) [C]
Widgets (animator base, §1): **W1 = obj+0x08** text widget, font `Goudy14(22) white` (`0xA51608`), vertex tint `0x42A260(0,0,0,255)` (black), created at (0,518=0x206) with text `"tmp"`; **W2 = obj+0xBF** sprite `QLC_BAR` created at (0,516=0x204) with the same black tint argument. Queue node (0x14 bytes): `{char* text, kind, flag, prev(+0xC), next(+0x10)}`; show time `obj+0x17C` (default 3000, `0x6E5E60(ms)`; ms <= 0 -> 3000); width `obj+0x180` = `0x624F00(text, scale 1.0)` (text pixel width, font above); state `obj+0x176`.
Per frame (`0x6E5280`, skipped while `DAT_00A5D384` letterbox/cut-scene active, `DAT_00A4FCA8`, `DAT_00A48950`, `DAT_00A48564` are non-zero):
- Queue push (`0x6E5700`, head setup): W1/W2 `alpha(0, instant)`, W1 moved instantly to (-width, 518), W2 to (-width, 516); state 0.
- state 0: W2 `alpha(1, 1.5/s)`, W2 move to (0,516) speed **2700.0**, accel **-1000.0**; W1 `alpha(1, 1.5/s)`, W1 move to (0,518) same speed/accel; -> state 1 -> 2 (next frame).
- state 2 -> 3 when W1.x == 0, W1.alpha == 1.0, W2.x == 0, W2.alpha == 1.0: timer `obj+0x178 = 0`.
- state 3: timer += real dt; at `timer >= show ms`: W1 `alpha(0,1.5/s)`, W1 move to (-width, 518) speed 0, accel **+1600.0** (ease-in); -> state 4.
- state 4: when `W1.x <= width * -0.2` (double `0x9DE2A8` = -0.2): W2 `alpha(0,1.5/s)`, W2 move to (-width,516) speed 0, accel +1600; -> state 5.
- state 5: when W1.x == W2.x == -width: pop the node (`0x6E5D00`), state 0, and if more nodes: set text (`0x6298C0`), remeasure width (start positions are applied when the next node is promoted by the "kind 1/2 interrupt" path, otherwise the widgets are still at -width).
- Interrupt rule (`0x6E5700`/`0x6E5140`): kind 1/2 nodes become the head immediately (state reset, instant offscreen start as above); kind 1 also deletes queued kind-1 nodes; while a node is shown and `DAT_00A500D2` (modal pause) is set, or the head's kind is 1/2, `0x61F3B0` advances both widgets (speeds up the animation) [S].
Go spec (`sms.go`): x positions as above in pixels at 1024x768 (the bar sits at the *bottom*: y 516..., i.e. 252 px above the bottom edge of the 768 canvas, **not** scaled with H [C: absolute constants]); alpha fade 1.5/s both ways; slide-in ease-out `v0=2700, a=-1000` (distance = width, ends about 0.1 s after start for a 300 px string), slide-out ease-in `v0=0, a=+1600` (t = sqrt(2 w / 1600), 0.43 s for 300 px) with the second widget (bar) starting when the text has moved 20 % of its width out. Sprite `QLC_BAR` (INTERFAC.SET) behind, text black-tinted `Goudy14(22) white` at y=518. Text colour tint (0,0,0,255) means the vertex tint of the sprite is black; since the sheet font is white this renders black text on the light bar [S].

### B4. Status
Closed [C]: bad-ending state 15; LOADING font; video/input/game option fonts (none); popup frame (no font); SMS slide geometry/colour/timing. Still [U]: font of `generic_popup` (0x6D3940) text, the exact `QLC_BAR` sprite size (read it from INTERFAC.SET `QLC_BAR`), the kill-panel text font.

## Addendum C - last Q4.25 fonts/sprite sizes

- **Kill (goal counter) panel font [C]**: `0x6DF180` loads ECX = `0xA48F70` (`Celtic 10pt English`) at `0x6DF612` (slot 1) and `0x6DFB10` (slot 2) before the centred `0x626130` BOX. The registry has a French twin `0xA506A0` (`Celtic 10pt French`); like the other `English/French` pairs (Verdana 12 `0xA596D8`/`0xA52808`) it is a locale choice, so for the English install use `Celtic 10pt English`. Go: `FontKillCounter = "Celtic 10pt English"`, white tint (`0x42A260` not passed: default white), text box (500,y+4)-(592,y+28), y = 8 (slot 1) / 8 or 51 (slot 2).
- **generic_popup (`0x6D3940`) font [C]**: its constructor builds the OK / Cancel button labels with `0xA51608` (`Goudy14(22) white`, white tint `0x42A260(255,255,255,255)`) through `0x4DE4A0`/`0x4DE4D0` + `0x623CE0`; there is no other text call in the class range. The body text is drawn by the caller of the popup (message owner), so the generic popup's own font = **Goudy14(22) white**; `generic_message` body stays `Goudy12(18) yellow` (Addendum B2).
- **`QLC_BAR` sprite size [U]**: the sprite size lives only in `INTERFAC.SET` (table `INTERFAC`/`SMS` group; the exe stores just the name at `0x9DE29C`); the install directory is not mounted in this session, so it could not be read. The Go importer already parses `INTERFAC.SET` (`internal/resources/interfacset.go`): read `QLC_BAR` width/height from it at load time instead of hard-coding. Constraint from code: the bar is placed at (0,516) and the text widget at (0,518) with the text width measured separately, and the slide uses the *text* width (`obj+0x180`), not the bar width, so the bar is drawn at its native size; if it is narrower than the text the bar slides with the text but is shorter (check the sprite when the data is available; a 1024-wide bar would make the whole row visible on screen at x=0).
