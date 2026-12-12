# i41 - UI leftovers: strategic command page, workshop mode 2, credits / ending / main menu re-read, skim-only functions

Scope: the items i32 and i37 left open, a re-read of credits, ending and the main menu intro against
`internal/ui`, the `[H]` markers of `internal/ui/*.go`, and the 56 "skim-only" functions of i36 section 6.
Sources: text dump (`dq.py`), raw disassembly (`dis.sh`) for every hidden `ECX` and x87 argument, bytes of
`joan.exe` for tables, and the shipped `des\*.txt`, `t_interf.txr`, `map\*.pla` (read-only).
Confidence marks: [C] read from code with constants resolved, [S] strongly supported, [H] inferred, [U] unknown.

## 0. Surprises first

1. **The bad ending does show "Fin".** `0x6D0B74` (bad branch of state 14, after `cmpl $1, +0x233`) is
   `C.alpha(1, 0.5)`. i22 addendum B1 ("C is never raised in the bad ending, teardown on the first frame")
   is wrong; Go `ending.go:392` ends at once.
2. **Ending fade thresholds: i22 mapped several to the wrong widget** (it guessed by call order). With `ECX`
   read: good3 never fades its text (it stays over good4), good4 fades text at 6750 and picture at 8750
   (Go has them swapped), bad2 fades the *picture* at 18900 and the text at 23900 (Go: text at 18900,
   picture never), bad1 text fade rate is 0.2 (not 0.3), `END_GOOD_6` plays on the first frame of state 13.
3. **Ending draw order is black, picture, `mask_t`, `mask_b`, text, Fin.** The text is drawn over the
   letterbox bars. Go draws the masks last.
4. **The main menu has leave animations.** i22 said "no slide-out"; `0x70ACB0` has them: rows always leave
   first; Load / Options fade Joan and the stripe out and open the page over the remaining decor; Credits
   and a difficulty choice run the whole intro cascade backwards before the mode change. `MENU_SLIDE_OUT`
   is played by the difficulty choice, not by Cancel.
5. **Credits backgrounds change every 16.02 s, not 13 s** (13 s delay plus a 1/0.331 = 3.02 s fade, chained
   on the fade's completion); the scroll starts after the 0.25 s fade-in; a strip stops being drawn the
   moment it arrives; the masks cross-fade through a second texture stage.
6. **Strategic command page is a small help browser**: per-line markup `/S`, `/T`, `/N` selects one of three
   fonts, `~` is a blank line, `_text_` is drawn red, entries 1 and 2 substitute the bound key names, and
   1 or 2 pictures `ST<n>_<k>` sit left of the text.
7. **`_text_` red highlight is a feature of the wrapped text draw `0x626320`** (flag argument 16), colour
   `0x9DA69C` = (255, 51, 51) with the caller's alpha. Not in FACTS, not in Go.
8. **Workshop mode 2 (wood) uses the same cost field as mode 1 (iron)**, unit type `+0x165`; only the unit
   word and the icon differ.
9. Skim-only functions: 4 gaps. A script delete of a unit of level > 3 drops its unique item; the minimap
   toggle key (action 0x2D, sound `MAP_BUTTON`); the THROW / THROWN hit (event 0x10); a static-object glow
   light.

---

## 1. Strategic command page and workshop mode 2

### 1.1 Strategic command page (objective menu page 8)

**ANSWER.** Functions: open `0x7365E0`, close `0x736770`, input `0x736120`, draw `0x735930`, row labels
`0x736520(offset)`, arrows ctor `0x735680`, resource load `0x736880` (`STRATEGY`), release `0x736900`.

Widgets (all from the objective menu ctor `0x71D2D0`, shared with the other pages):

| widget | offset | rest geometry | art / text |
|---|---|---|---|
| list frame | `+0x4C` | (25,184), slides from (-356,184), speed 3500, accel -1500 | `TXT_FV` |
| 10 rows | `+0x50[i]` | hit (23, 220+40i)-(383, 259+40i) | label `OBJMENU` 45 + offset + i, font `Goudy12 Bold Black` (`0xA5D3C8`), tint white |
| up arrow | `+0x211` | (169,194) | `aw_u_ot / aw_u_dw / aw_u_ov` (table `0xA48F60`), drawn and polled only when offset > 0 |
| down arrow | `+0x215` | (169,620) | `aw_d_ot / aw_d_dw / aw_d_ov`, only when offset < 6 |
| BACK | `+0x70` | (462,664)-(562,694) | `OBJMENU` 9 |

Open: selection `+0x21D = -1`, offset `+0x219 = 0`; BACK alpha 1 at 6.0 /s after 200 ms; frame alpha 1 at
6.0 /s and slide; arrows and rows alpha 1 at 4.0 /s after 200 ms. Close: all alpha 0 at 6.0 /s, frame back to
x -356.

Input: up arrow -> offset - 1; down arrow -> offset + 1 (0..6, 16 entries); Esc -> `0x721A60(0)`; a row click
sets `+0x21D = row + offset`, configures the generic popup object `0xA52DF8` (size 611 x 468, no title, no
body, flags 0, resource `GPOPUP`) and opens the text file `DES\strategic_<n>.txt`, n = entry + 1, kept open in
`+0x221`. No sound call in the handler.

Draw (only when `+0x21D != -1`), all at fixed screen coordinates:

1. Popup frame `0x6D3CB0(layer 3, x 388, y 184)`: nine-patch 611 x 468, i.e. (388,184)-(999,652).
2. Title: `OBJMENU` 45 + entry in box (432,196)-(954,272), font `Goudy_bold_20` (`0xA47DC8`), default colour,
   layer 3.
3. `GOLDBAR` (table `GPOPUP`, `0xA57F10`) at (432,272), clipped to width 523 (right edge 954), layer 3.
4. Body: the file is read line by line (500 byte buffer) every frame, `y = 284`, font = `goudy_bold_14`:
   - line starting `~`: `y += lineHeight(goudy_12) + 2` (`DAT_00A48CB4` = `0xA48C80 + 0x34`);
   - line starting `/`: second character selects the font: `N`/`n` `goudy_italic_12` (`0xA45F48`), `S`/`s`
     `goudy_bold_14` (`0xA47D88`), `T`/`t` `goudy_12` (`0xA48C80`); any other letter keeps the current font;
     the text is the rest of the line from index 2;
   - entry 0: text = `0x5A6660(text, keyName(action 0x17))`; entry 1: text = `0x5A6660(text, keyName(0x30),
     keyName(0x31), keyName(0x32), keyName(0x33))` (`%1s`..`%4s`); `keyName = 0x4CB5B0(scheme, action)` with
     scheme `DAT_00A5B9F8`, or `DAT_00A5B9FC` when the scheme is 4 (RTS);
   - draw `0x626320` wrapped in box (564, y)-(954, 675), layer 2, white, highlight flag 1 (section 1.3), then
     measure with `0x627D80` and advance `y += lines * font.lineHeight - 2 + lines * 2`;
   - every other line is ignored.
5. Pictures: for k = 1..count(entry): sprite `ST<entry+1>_<k>` (table `STRATEGY`, `0xA48A18`) at
   (432, 284 + 132 (k-1)), layer 2. Count table, 16 bytes at `0x9DF500`:
   `2 2 1 1 1 2 1 2 1 2 1 1 2 2 1 1`.

**CONFIDENCE.** [C] geometry, fonts, text sources, markup, key substitution, picture table. [S] that
`ST<n>_<k>` exist for every entry (only `ST1_1` was found by name in `INTERFAC.SET`).

**EVIDENCE.** `0x735930`: `0x6D3CB0(3,0x184,0xB8)` with `ECX = 0xA52DF8`; `0x626E00(0x1B0,0xC4,0x3BA,0x110,3,
0x4DC2F0(entry), ...)` with `ECX = 0xA47DC8`; `0x4DC2F0(i)` = `0x5A3090("OBJMENU", i + 0x2D)`;
`0x633500(0x1B0,0x110,3,"GOLDBAR",0xA57F10, ..., 0x20B, ..., 0x3BA)`; body loop `local_208 = 0x11C`,
`case 0x4E/0x6E -> 0xA45F48`, `0x53/0x73 -> 0xA47D88`, `0x54/0x74 -> 0xA48C80`; text call at `0x735D93`
with `ECX = -0x200(%ebp)` (the selected font) and arguments `(0x234, y, 0x3BA, 0x2A3, 2, text, white, 2, 1, 1,
1, 2, 0, 1.0, 1.0, 1, -1)`; picture name `"ST"` (`0x9DF514`) + n + `"_"` + k, position
`(0x1B0, k*0x84 + 0x11C)`. `0x736120`: `0x6D50E0(0x263,0x1D4)`, `0x6D5230(0,0)`, `0x6D52C0(0,0)`,
`0x6D5340(0)`, `"DES\\strategic_"`. Data: the 16 files hold only `/S`, `/T`, `/N` and `~` lines (10 / 23 / 7
`/` lines); `strategic_1.txt` holds `%1s`, `strategic_2.txt` `%1s`, `%2s`; `OBJMENU` 45..60 are the 16
titles ("Switching between Action and RTS modes" ... "Using natural resources to build siege weapons").

**Go spec.** No Go counterpart exists (`internal/ui` has no strategic page). Add page 8 to the objective menu:
list of 16 titles (10 visible, offset 0..6, arrows as above), selection opens the frame; parse the file as
latin-1 lines with the rules of step 4; draw order frame, title, bar, text lines, pictures. Key names come
from the remap table (actions 0x17, 0x30..0x33) of the active scheme.

### 1.2 Workshop mode 2

**ANSWER [C].** Mode = place `+0x79` (0 gold, 1 iron, 2 wood). Mode 2 is identical to mode 1 except for the
unit word and the icon:

| | mode 0 | mode 1 | mode 2 |
|---|---|---|---|
| unit cost | type `+0x161` | type `+0x165` | type `+0x165` |
| budget on open (`0x6EA020`) | global gold `DAT_00A596C4` | place `+0x2F0A` | place `+0x2F0A` |
| write-back on confirm (`0x6EA1A0`) | global gold | place `+0x2F0A` | place `+0x2F0A` |
| unit word (row text `"%s (%d %s)"`, totals `"%d %s"`) | `WORKSHOP` 3 "GOLD" | `WORKSHOP` 4 "IRON" | `WORKSHOP` 5 "WOOD" |
| heading at panel + (23,480) | `WORKSHOP` 3 | `WORKSHOP` 15 "RESOURCE" | `WORKSHOP` 15 |
| icon at panel + (256,388) and + (256,468) | `gold` | `iron` | `wood` |

Add is refused when `place+0x7D <= pending(+0x49)` or `budget(+0x41) < pendingCost(+0x45) + cost`; remove
needs `wanted[i] >= 1`. Pending cost text box panel + (22,436)-(338,464), budget text box panel +
(22,516)-(338,544). `WORKSHOP` 13 / 14 getters (`0x4DDF30`, `0x4DDF60`) are not called by the draw.

**EVIDENCE.** `0x6EC480:131..152` and `:164..172`; `0x6EA310:64..75`, `:295..306`, `:324..470` (icons
`0x9DDC38 "gold"`, `0x9DE3BC "iron"`, `0x9DE3B4 "wood"`, table `0xA5CF88`); getters `0x4DDD50/80/B0` =
`WORKSHOP` 3/4/5, `0x4DDF90` = `WORKSHOP` 15. Data: `S5L5_wood_workshop`, `S5L8_wood_workshop`,
`S6L3_wood_workshop` recruit lists exist, so mode 2 is reachable.

**Go spec.** One code path for modes 1 and 2 with `{word, icon}` = `{WORKSHOP 4, "iron"}` /
`{WORKSHOP 5, "wood"}`. Closes the [U] of i32 1.4 and i37 section 12.

### 1.3 `_text_` highlight in the wrapped text draw `0x626320`

**ANSWER [C].** When argument 16 (the flag before the last `-1`) is non-zero, the character `_` is not
drawn: it advances the pen by the font's character spacing only and switches the colour. First `_`: colour
= RGB of `DAT_009DA69C` (bytes FF 33 33 = red 255, 51, 51) with the alpha byte of the caller's colour.
Second `_`: marker counter 2; the first later character restores the caller's colour.

**EVIDENCE.** `0x626320:149..158`; `0x6265BA: mov ecx,[0x9DA69C]; mov [ebp+0x20],ecx; mov dl,[ebp-0x31];
mov [ebp+0x23],dl`. Colour layout from `0x42A260` (bytes r, g, b, a).

**Go spec.** `internal/ui/text.go` has no such markup. Add a `Highlight` option to the wrapped text command;
the strategic page sets it. Other callers pass 0 unless shown otherwise (not surveyed).

---

## 2. Credits, ending, main menu

### 2.1 Credits (mode 15; enter `0x6B56B0`, update `0x6B5900`, draw `0x6B5E60`)

**ANSWER.** Object layout (`ECX` read): fade widget W at `+0x32` (alpha `+0x43`, alpha tween active `+0x90`,
sprite name `+0xA8`), strips `t1..t5` at `+0xE9 + i*0xB7` (move active flag `+0x11E + i*0xB7`).

Timeline (real clock; `r = 0.331` /s = `0x3EA978D5`, fade length 1/r = 3.021 s):

| time (s) | state `+1` | event |
|---|---|---|
| 0 | 0 | W = `bg1`, alpha 0 -> 1 at 4.0 /s; strips placed at x (W-510)/2, y 768 + sum of heights, target y 136 - h, 60 px/s, **not ticked yet** |
| 0.25 | 1 | W alpha == 1: W = `bg2`, alpha 0, fade to 1 at `r` after 13000 ms; strips start to scroll |
| 13.25 - 16.27 | 1 | `bg2` fades in over `bg1`; `bg2` textures are loaded while the tween is active |
| 16.27 | 2 | W = `bg3`, same call; `bg1` textures released |
| 29.27 - 32.29 | 2 | `bg3` fades in |
| 32.29 | 3 | W = `bg4` |
| 45.29 - 48.31 | 3 | `bg4` fades in |
| 48.31 | 4 | static `bg4` |
| 61.32 | 4 -> 5 | `t5` arrived (move flag 0): W alpha -> 0 at 4.0 /s |
| 61.57 | 5 -> 6 | tween over: `0x4D7E70(3)` main menu |

Strips arrive (and stop being drawn) at 0.25 + travel / 60: t1 21.32 s (1264 px), t2 30.25 s (1800), t3
40.52 s (2416), t4 51.05 s (3048), t5 61.32 s (3664). Motion is whole pixels from a per-frame accumulator
(`0x61F450`, frame ms `DAT_00A500B6`).

Esc: clears the five move flags (strips vanish) and sets state 4; the next update starts the fade to 0. If W
alpha is exactly 0 at that moment (during a 13 s delay) the fade call is a no-op, the tween is inactive and
the mode ends on the following frame.

Draw order, all layer 1:
- state 0 and 5 / 6: black rectangle, W (alpha), [strips while moving], `border`, `logo` (372,24), `bar`
  (316,112), title `CREDITS` 1, each tinted white with alpha `ftol(255 * W.alpha)`. **No mask.**
- state 1..3: `bg<n>` opaque, W (`bg<n+1>`, alpha), strips while moving, `bg<n>_mask` (opaque when W.alpha
  == 0; otherwise alpha `ftol(255 * W.alpha)`, last material combine mode 0x11 and texture stage 1 = the
  `bg<n+1>` mask texture: a cross-fade of the two masks), `border`, `logo`, `bar`, title `CREDITS` 2.
- state 4: `bg4`, strips, `bg4_mask`, `border`, `logo`, `bar`, title.
- Title box (316,112)-(707,135), font `goudy_bold_14` (i28), default colour.

**CONFIDENCE.** [C] states, rates, delays, draw order, alpha arguments (`0x9CFB68` = 255.0). [S] the visual
result of the two-stage mask blend.

**EVIDENCE.** `0x6B56B0`: `0x61F1B0(0,1.0,0,1,0)` then `(1,4.0,0,0,0)` on `ECX = this+0x32`; strip moves
`0x61E020(x, y, 60.0, 0, 1, 0)` then `(x, 0x88 - h, 60.0, 0, 0, 0)`. `0x6B5900`: strips ticked only
`if (0 < state)`; `if (W.alpha == 1.0 && state < 4) { state++; name = "bg2"/"bg3"/"bg4";
0x61F1B0(0,1.0,0,1,0); 0x61F1B0(1,0x3EA978D5,0,0,13000) }`; `state 4 && this[0x3FA] == 0 ->
0x61F1B0(0,4.0,0,1,0); state 5`; `state 5 && this[0x90] == 0 -> state 6`; `state 6 -> 0x4D7E70(3)`.
`0x6B5E60`: strip draw guarded by `this[i*0xB7 + 0x11E] != 0`; mask branch `flds 0x9CFB68; fmuls 0x43(%edx)`.
`0x61F1B0`: target equal to the current value -> `0x61F340` (stop).

**Go spec / divergence (`internal/ui/credits.go`).**
- `:16-17`, `:76-87` cadence: replace "13 s * n, 3 s fade" by fade windows [13.25, 16.271], [29.271, 32.292],
  [45.292, 48.313] s (period 13000 ms + 1000/0.331 ms, chained).
- `:36-44`, `:64-71` scroll: starts at 250 ms; end of scroll 61 317 ms; a strip is not drawn once it has
  arrived (Go clamps it at 136 - h and keeps drawing).
- `:105-108` masks: none in state 0 and during the fade-out; during a background fade the mask is one quad
  blending mask n and n+1 by the fade alpha.
- `:112` title: `goudy_bold_14`; `CREDITS` 2 in states 1..4, `CREDITS` 1 in the fades (both read "CREDITS").
- `:114-121` fades: not a black overlay; black fill plus background, border, logo, bar, title at W.alpha.
  Visually close; the difference is that the strips are not dimmed (they are off screen or hidden).
- Esc: fade from the current W.alpha (duration alpha / 4 s), immediate when it is 0.

### 2.2 Ending (`0x6CE450` update + draw, widgets ticked by `0x6D1980`)

**ANSWER.** Every animator call of `0x6CE450` was listed with its `ECX` (A = `+0x08` picture, B = `+0xBF`
text, C = `+0x176` Fin). Motion, offsets, zoom factors, text boxes, scroll speeds and sound gates of
`ending.go` match, except the rows below. Timer = state timer `+0x22D` in ms; rates per second.

| state | original [C] | Go now |
|---|---|---|
| good 5 (good3) | A fade (0.2) at 8750 and state 6; **B is not faded**; state 6 waits for A alpha == 0 only | `ending.go:243` `bFade: 8750` |
| good 7 (good4) | while T < 8750: at T >= 6750 and B alpha tween idle (`+0x11D == 0`) **B fade (0.3)**; at T >= 8750 **A fade (0.2)**, state 8 | `:245` `aFade: 6750, bFade: 8750` (swapped) |
| good 13 (good7) | `END_GOOD_6` on the first frame (no timer test); A fade at 17200; B fade (0.3) at T >= 22200 once the B tween is idle | `:250` `sndAt: 17200` |
| good 16 (Fin) | `if A.alpha == 0: C.fade(0, 0.2)`; no timer. A started fading at 19500 of state 15 (5 s), state 16 began at 21500, so C fades from about 3000 ms of state 16 | `:197`, `:471` 4000 ms hold |
| bad 1 (bad1) | A fade (0.2) at 22200; **B fade at rate 0.2** at 25700 | `:259` + `:426` rate 0.3 |
| bad 3 (bad2) | **A fade (0.2) at 18900; B fade (0.3) at 23900**, state 4 | `:261` `bFade: 18900`, no A fade |
| bad 5 (text 11) | shown on black (A is already 0); B fade (0.3) at 14200 | picture stays |
| bad 7 (bad3) | after the pan, whenever A is neither moving (`+0x3D`) nor scaling (`+0x47`): `A.scale(0.615, 33, anchor 0)` (repeats: each call scales the current size again); A (0.2) and B (0.3) fade at 38600 | `:264` no zoom |
| bad 14 -> 15 | B alpha == 0: state 15, **`C.fade(1, 0.5)`**, T = 0 | no Fin |
| bad 15 | at T >= 4000 `C.fade(0, 0.2)`; teardown when C alpha == 0 (after about 9 s) | `:392` teardown at once |

Unchanged and confirmed [C]: state 0 3000 ms; good 1 19000 / 21000; good 3 19800 / 21800; good 9 14700 /
17700; good 11 17800 / 20800; good 14 text 7 + `END_GOOD_7` when B is 0, `good8` set up while A is 0 (the
3000 ms fade delay restarts every frame of state 14, so it counts from the start of state 15); good 15 at
19500 A (0.2) and B (0.5) fade, C (1, 0.5) when B is 0; bad 9 20000 / 25000; bad 11 B at 16100 only; bad 13
A at 7700 (when the A alpha tween is idle), B at 10700; sound gates 2000 / 2500 / 500 / 1500 as in Go.

Draw order (all layer 1): black rectangle (0,0)-(1024,768), A, `mask_t` (0,0), `mask_b` (0,640) (both
tinted (0,0,0,255), table `0xA45D00`), then **B, then C**.

Caveat [S]: the teardown tests `C.alpha == 0.0` on every frame of bad state 15 and good state 16. The fade-in
is issued one frame earlier and the widgets are ticked every frame with the real frame time in whole ms; a
frame of 0 ms right after the transition would end the show at once.

**EVIDENCE.** Call list from `dis.sh 0x6CE450`: `0x6CE871 B.alpha(0,0.2)` after `fcomps 0x9DDF94` (25700);
`0x6CEEAA A.alpha(0,0.2)` after `fcomps 0x9DDF54` (18900), `0x6CEE4D B.alpha(0,0.3)` after `0x9DDF58`
(23900); `0x6CF23E A.alpha(0,0.2)` after `0x9DDF3C` (8750) with no B call in good state 5 and state 6 testing
only `+0x19`; `0x6CF754 B.alpha(0,0.3)` after `0x9DDF08` (6750) and `cmp byte +0x11D, 0`; `0x6CF6E4
A.alpha(0,0.2)`; `0x6CF82F A.scale(0.615, 33, 0, 0, 0, 0)` guarded by `+0x3D == 0 && +0x47 == 0`; `0x6D0835`
sound with only the `+0x235` test; `0x6D0B37 cmpl $1; ... 0x6D0B74 C.alpha(1,0.5)`; `0x6D0CC0 fcomps 0x9DDE34`
(4000) -> `0x6D0CE3 C.alpha(0,0.2)`; `0x6D0D46` (`A.alpha == 0`) -> `0x6D0D69 C.alpha(0,0.2)`; draw tail
`0x6D0E00` (A), `0x6D0E54` `mask_t`, `0x6D0EAB` `mask_b`, `0x6D0EBD` (B), `0x6D0ECF` (C).

**Conflicts.** Corrects i22 section 4 ("thresholds map to A then B by call order", "masks drawn last") and
i22 addendum B1; restores i15 Q8b for the bad ending (4000 ms).

**Go spec (`internal/ui/ending.go`).** Table edits: good3 `bFade: 0`; good4 `aFade: 8750, bFade: 6750`;
good7 `sndAt: 0`; bad1 B fade rate 0.2 (make the B rate a slide field, default 0.3); bad2 `aFade: 18900,
bFade: 23900`; bad3 add the idle zoom `Scale(0.615, 33, 0)` issued whenever A has no move and no scale
running; bad state 15: `C.Fade(1, 0.5)` on entry, `C.Fade(0, 0.2)` at 4000 ms, done when C is 0; good state
16: `C.Fade(0, 0.2)` when `A.Alpha == 0`, drop `endingFinHold`. `BuildEnding`: masks before the text and Fin,
tinted black.

### 2.3 Main menu intro and leave (`0x70ACB0`, input `0x70A370`)

**ANSWER.** The intro cascade of `mainmenu.go:347-380` matches the code predicate for predicate (hold 1000
ms; `main` 3.0 /s + `MENU_SLIDE_IN`; `alab` 1200; `lea` 1600; `alab_s`, `gold`, `logo`, `sphere` 4.0 /s;
`logo_bar` 7680; `joan` 1.0 /s; `stripe` 2.0 /s when `sphere == 1` and `joan > 0.7`; rows 3500 / -1500,
next row at x > -301, brake -4000 in [-409.6, 0)). It runs while no Load / Options / Credits flag and no
difficulty flag is set, so it also restores the screen after a page returns.

What Go lacks is the leave side. A click sets `+0x3412 = 1` and a target flag; the main rows always leave
first (first row when it rests at x 0, next row when the previous is at x <= -51.2, target -512, speed 10,
accel 12000, `BUTTON_SLIDE_MANY` when the first row starts). Then, once the bottom row (y 528) is at -512:

| choice | sequence |
|---|---|
| Load (`+0x3415`) | if `joan == 1` and its tween is idle: `joan` and `stripe` alpha 0 at 4.0 /s; when `joan == 0`: `DAT_00A45CCB = 1`, `0x74DA40(0,0)`; when the save menu has closed (`0x430370() == 0`) clear the flags: the intro predicates fade `joan` (1.0 /s) and `stripe` back in and the rows return |
| Options (`+0x3416`) | the same with `0x73C9D0(0)` and `0x4303A0()` |
| Credits (`+0x3417`) | `joan`, `stripe` out at 4.0 /s; then the reverse cascade below; when `main == 0`: `0x70D670()` reset, mode 15 |
| Quit (`+0x3418`) | `0x6E4C00(1)` and `0x70D670()` as soon as the rows are gone |
| difficulty (`+0x3419..+0x341C`) | sub rows leave in a chain (same motion, `BUTTON_SLIDE_MANY`); when the fourth sub row (y 380) is at -512 and `stripe == 1` and `joan == 1`: `stripe` out at 4.0 /s, `joan` out at 1.0 /s, sound `MENU_SLIDE_OUT`; reverse cascade; when `main == 0`: `DAT_00A57FC2 = 0..3`, `0x70D670()`, `0x4C9F00()`, `0x4C9CD0(0)`, `0x596DB0(2)`, `DAT_00A58F95 = 0`, `0x41CC80(1,1,0)`, mode 12 |

Reverse cascade (each line fires in the first frame its predicate holds; alpha rates 4.0 /s):
1. `stripe == 0 && joan < 0.3 (0x9DECA0) && sphere == 1` -> `sphere` out.
2. `sphere == 0 && logo == 1` -> `logo` out.
3. `logo == 0 && logo_bar.x == 0` -> `logo_bar` to (1024,16) at 7680.
4. `logo_bar.x == 1024 && gold_l == 1 && gold_r == 1` -> both out.
5. `gold == 0 && alab_s == 1` -> `lea_l` to (-264,0), `lea_r` to (1024,0) at 1600, `alab_s` out.
6. `lea` pair out `&& alab_s == 0 && alab_l.x == 0` -> `alab_l` to (-188,0), `alab_r` to (1024,0) at 1200.
7. `alab` pair out `&& main == 1` -> `main` out.

`MENU_SLIDE_OUT` has one call site in `0x70ACB0` (the difficulty branch). Cancel / Esc only sets `+0x341D`
and the request flags; the returning rows play `BUTTON_SLIDE_MANY`.

**CONFIDENCE.** [C] (decompile plus `ECX` of the alpha calls: `0x335B` joan, `0x3136` stripe, `0x307F`
sphere, `0x32A4` logo, `0x2DA3 / 0x2E5A` gold, `0x2CEC` alab_s, `0x2AC7` main).

**EVIDENCE.** `0x70ACB0:29..120` (Load / Options / Credits / Quit blocks), `:300..455` (difficulty branch,
`"MENU_SLIDE_OUT"` after the `+0x20FE == -0x200` test), `0x70A370:47..97` (flag writes only).

**Conflicts.** Corrects i22 section 2 "Leave ... There is no slide-out animation [C]" and its [S] on where
`MENU_SLIDE_OUT` plays; agrees with the i15 Q6 table ("slide-out choreography").

**Go spec (`internal/ui/mainmenu.go`).** `:412-419` and `leave` (`:426`): do not return the action at the
click. Add a pending action; run the row leave chain, then the per-choice sequence above, and report the
action at its last step (Load / Options: when `joan` reaches 0, keeping the decor; clear the pending action
when the page closes so the intro predicates bring Joan, the stripe and the rows back). `:387`, `:402`: drop
`MENU_SLIDE_OUT` from Cancel / Esc; play it at the difficulty step.

---

## 3. `[H]` markers in `internal/ui/*.go`

`grep -n "\[H" internal/ui/*.go | grep -v _test` gives 66 lines. Every one is settled by i28, i29, i32 or
i37 (their tables name the same file:line); the markers are stale comments, not open questions. Nothing was
left for this report to settle. Cross-check:

| Go file:line | [H] item | settled value |
|---|---|---|
| buy.go:12, :36, :158 | detail text, click scheme | i32 section 2 (tooltip only; drag and drop) |
| buy.go:30 | which of o / c closes | i37 section 8 (`o_out`) |
| brief.go:78, :89, :91 | body block, tab row | i32 section 2 |
| brief.go:165, :173 | art centring, icons | i37 section 3 |
| charcard.go:127 | second page button | i29 2.2 (none) |
| hud.go:69, :70 | HOLD / RESUME | i37 section 7 |
| gameover.go:11, :12, :54, :78 | tick, stretch, dim | i37 section 4 |
| letter.go:49, screens.go:119 | letter font / ink | i28, i32 |
| loading.go:15, :118, :153 | phases, ramps | i37 section 5 |
| mainmenu.go:68 | hover tint | i32 (none) |
| mainmenu.go:286 | sub-menu start predicate | i37 11.2 |
| levelbanner.go:18, :22, :23, :81, :124 | timings, table, digits | i32 section 2 (x of `LEVELn` still [S]) |
| menu.go:5, :87 | row order, confirm popup | i37 11.1, i32 1.2 |
| minimap_draw.go:80, :152 | background, neighbours | i37 11.3, i24 / i38 |
| options.go:11, :156, :164, :212, :291 | controls, labels, title, slots | i37 section 6 |
| rtscmd.go:16, :39, :111, :135, :143 | read-out, classes, cursor | i37 section 10 |
| saveload.go:12, :51, :56, :63 | paging, buttons, lift | i32 section 2 |
| saveload.go:22 | autosave protection | i37 section 9 (none) |
| sms.go:44 | bar table | i32 (`QSAVE`) |
| text.go:119 | `%N,Wd` | i37 11.4 |
| screens.go:9, :30, :35-39 | menu fonts | i28 Q4 |
| screens.go:114, :123 | stand-in fills, row helper | Go-only, no original |
| victory.go:28-262 | stages, rows, grade, rewards | i37 sections 1-3 |

New divergences found by this report in files without a marker:

| Go file:line | item | settled value |
|---|---|---|
| credits.go:16-17, :76 | background cadence | 16.021 s period, section 2.1 |
| credits.go:36, :64 | scroll start, strip visibility | starts at 250 ms; hidden on arrival |
| credits.go:105 | mask | none in fades; two-texture cross-fade |
| credits.go:112 | title font | `goudy_bold_14` |
| ending.go:243, :245, :250, :259, :261, :264 | fade thresholds and widgets | table in 2.2 |
| ending.go:197, :471 | Fin hold | until `A.alpha == 0`, no 4000 ms |
| ending.go:392 | bad ending end | Fin 2 s in, fade from 4000 ms |
| ending.go:520 | mask order | before text and Fin, black tint |
| mainmenu.go:387, :402 | `MENU_SLIDE_OUT` | difficulty choice only |
| mainmenu.go:412-426 | leave | animated, section 2.3 |

---

## 4. The 56 skim-only functions of i36

All 56 were read to the end. Classes: **plumbing** (no rule a port needs), **covered** (rule already in a
report or in Go), **dead** (no caller, not virtual), **gap**.

| addr | what it does | class |
|---|---|---|
| 0x41A740 | effect instance start: start / end stamps, position, offset rotated by heading, optional attach | plumbing |
| 0x41AF80 | signed yaw difference in degrees from own heading to a point, wrapped to +-180, 0 at equal x, y | plumbing (callers `0x4D6320`, `0x428600`, `0x48E430` covered) |
| 0x41BC60 | per-frame pass over the effect list (skip type 2 and `0x41AB50`) | plumbing |
| 0x41D280, 0x46B600, 0x46CA50, 0x48F8D0, 0x7294B0 | remaining ms of a clip: `len - elapsed` (elapsed mod len when looping), 0 when over | plumbing |
| 0x425B90 | wrap-around lerp for the camera blend `0x4237A0` (formula below) | plumbing (formula recorded) |
| 0x427BE0 | point to line distance | dead |
| 0x428910 | timed order setter | dead |
| 0x4457E0, 0x5479A0 | sector list difference tests for `0x44C800` | plumbing (render culling) |
| 0x44CDD0 | delete list objects owned by a unit or inside a box (world reset `0x42AC40`) | plumbing |
| 0x452320 | four screen corners projected to the ground (`0x442EF0`) | covered (h4 / i2 view quad) |
| 0x452610 | first place of kind 3 or 0x10 whose box holds a point (RTS click `0x44AC60`) | covered (h4, i30d) |
| 0x452BE0, 0x4EAD00 | cut-scene start: hide the selection rings of the active RTS group, flag list objects of other unit types as ended; `0x6CC6A0` shows the rings again | plumbing (corrects i39 2.2, see FACTS) |
| 0x453CE0 | nation target validity (caller `0x4B96F0`) | legacy |
| 0x4575A0 | bag first fit | covered (i32 3.2) |
| 0x467DD0 | place leader set (script `0x6548F0`) | covered (i31) |
| 0x467FD0 | place spawn point: rectangle centre, z = terrain `0x4C7B70` or the place z | covered (i31) |
| 0x468600 | barrack tick | covered (FACTS 831) |
| 0x46B080 | place rectangle holds no unit (inclusive bounds) | covered (i31) |
| 0x4723F0 | scenario event flag bank 3 bit write | covered (FACTS 37) |
| 0x477360, 0x478B40 | object box collision tests (`0x6AFB10`) | plumbing |
| 0x479270 | message 0x200 handler spawning an effect | plumbing |
| 0x492180 | unit attachment `+0x319` follows the unit; z = platform z + offset when standing on an object | plumbing |
| 0x4956F0 | one-shot unit effect `+0x321` deleted at clip end | plumbing |
| 0x4978F0 | equipped item count by type flag | dead |
| 0x4985F0, 0x4987D0 | count items by class / by type id over hands, slots and bags (`0x510120`, `0x510170`) | plumbing |
| 0x498D30 | object refresh after a flag (`+0x82`) | plumbing |
| 0x49C710 | static object glow light | **gap G4** (cosmetic) |
| 0x49C970 | four-key wildcard table lookup | dead |
| 0x4BBAC0 | pack 12 characters into three big-endian dwords (`0x6511F0`) | covered (h3) |
| 0x4C6CD0, 0x4C6E40, 0x4C6FB0 | height grid derivatives for the slope query `0x4C7100` (formula below) | covered (i39 uses `0x4C7100`; stencil recorded) |
| 0x4CC3D0 | key state with merged modifiers (rule below) | plumbing |
| 0x4CDC40 | `remove_scenario_general` list removal | covered (Go `builtins_m8b.go:417`) |
| 0x4EC480 | nearest track nodes to two points | covered (i30b track path) |
| 0x505BA0 | pitch to a point in degrees (`0x505B50`) | covered (i4 / i21 aim) |
| 0x509D90 | damage of the THROWN hit | **gap G3** |
| 0x50A9E0 | attach an item to hand bone 2 (arg 0) or 3 (arg 1) from the clip state machine | plumbing |
| 0x50B390 | unique item drop before a script delete | **gap G1** |
| 0x514B80, 0x5156D0 | interact prompt: place of kind 3 / 0x10 of the hero's nation containing the hero | covered (h1 `0x43BFE0`, `0x43C080`) |
| 0x528C60 | order to at most N team members of one rank (`0x459720`) | covered (i30a) |
| 0x54A2C0 | walk mesh polygon location (current, neighbours, search) | plumbing (h2) |
| 0x6C9C40 | buy screen: the single item under a footprint, 0 when none or several | covered (i29 1.6 drop rule) |
| 0x6E29A0 | message log: n-th entry over the nine lists | plumbing |
| 0x6E4360 | quit / quick-save confirm open and pause | covered (i38) |
| 0x70EB20 | minimap toggle key | **gap G2** |
| 0x729120 | commanders page: first idle clip of the selected unit type | plumbing |

Recorded formulas (no gap, for reference):
- `0x425B90(a, b, t, lo, hi)`: `range = hi - lo`, `d = b - a`; `d > range/2`: `r = a + (d - range) t`,
  `r += range` when `r < lo`; `-d > range/2`: `r = a + (d + range) t`, `r -= range` when `r >= hi`; else
  `r = a + d t`.
- `0x4C6CD0 / 0x4C6E40` (x / y derivative of the height grid, heights are int16): index < 1:
  `(4 h[i+1] - h[i+2] - 3 h[i]) / 2`; index < size: `(h[i+1] - h[i-1]) / 2`; last:
  `(h[i-2] - 4 h[i-1] + 3 h[i]) / 2`. `0x4C6FB0` applies the same stencil to the x derivative along y.
- `0x4CC3D0(code)`: 0x1C / 0x9C either Enter; 0x1D / 0x9D `DAT_00A51800 & 0xC`; 0x2A / 0x36 `& 3`; 0x38 /
  0xB8 `& 0x30`; 0x3A, 0x45, 0x46, 0xFFFF always 0; else the key table `0xA51700[code]`.

### G1. Script delete of a level > 3 unit drops its unique item (`0x655420`, `0x50B390`)

**ANSWER.** `del_unit_team` (id 159, `0x659080`), `del_unit_team_member` (id 160, `0x659210`) and the
shared delete `0x655420` call `0x50B390` for a unit whose level `+0x104 > 3` before `0x51E1F0` frees it:

```
found = false
for every live ground item with a model record (+0xA2 != 0), highest index first:
    if item.type == unit+0x1C5:            item+0x10A = 1 (if it has a model); found = true
    else if class(item.type) == 0xF:       item+0x10A = 1 (if it has a model)
if not found: save unit+0x114; unit+0x114 = 0; 0x50AFE0(unit); restore unit+0x114
```

`0x50AFE0` is the death drop of i14 (unique item `+0x1C5`, skipped in game type 2). `0x655420` also deletes
the mount (`+0x1E2`) first and calls `0x528300`.

**CONFIDENCE.** [C] control flow. [S] meaning of item `+0x10A` (set by `0x42CF20(1)`) and of unit `+0x114`.

**EVIDENCE.** `0x655420:14..16`, `0x659080` (both paths), `0x659210`, `0x50B390`.

**Go spec.** `internal/gameplay/script/builtins_units.go:607 deleteUnit`: when the unit level is above 3 and
no ground item of its unique type exists, run the i14 unique drop before deleting. What would settle the two
[S] fields: writers / readers of item `+0x10A` and unit `+0x114`.

### G2. Minimap toggle key (`0x70EB20`, from the HUD input `0x6FD670`)

**ANSWER [C].** (corrected during Go tranche, 2026-12-12): action id 0x2D is minimap ZOOM (`minimap+0xF`; DEFAULTK row "Zoom Minimap", Tab; seen in `0x714040`), not an on/off toggle; earlier text said: toggles the minimap on / off flag (`minimap+0xF`), plays `MAP_BUTTON` and
recomputes the view window (`0x714040`). Ignored while Alt is held (`DAT_00A51800 & 0x30`). Scheme 1
(joypad): level read `0x4CB6D0(1, 0x2D)` with a manual rising edge (`+0x29` = previous state). Other
schemes: pressed edge `0x4CB820(scheme, 0x2D)`. Scheme 4 (RTS): no toggle; the call goes to the minimap
click `0x717240`.

**Go spec.** No toggle exists in Go (no `MAP_BUTTON` reference). Add action 0x2D -> minimap zoom step (not `Enabled = !Enabled`; (corrected during Go tranche, 2026-12-12)),
cue `MAP_BUTTON`, gate on Alt.

### G3. THROW / THROWN (action 0x3A posts event 0x10; victim `0x75D540`, damage `0x509D90`)

**ANSWER.** Starting action 0x3A (`THROW`) in `0x501190` posts event kind 0x10, sub 1, target = the unit's
enemy `+0x2D7`, at the unit's position, radius 50.0 (or delay / radius from the action's event record `+0x28`
/ `+0x30` when the unit has an animation object). Victim side (`0x75D540`, event 0x10):

1. Sub must be 1; the attacker must be valid and hostile (`0x5094D0`), else return.
2. Attacker is the controlled hero -> `0x6FE280(victim)`.
3. Victim's enemy `+0x2D7` = attacker when it has none and its action is not one of 0x1C, 0x49, 0x30, 0x32,
   0x36, 0x33, 0x39, 0x38. The attacker's enemy = victim unless its enemy is valid and alive.
4. `0x509D90(attacker)`: `d = float(row+0x1C) * (attack + 100) / 100`, `row` = the attacker's action row
   (`0x4168D0`-style getter on `attacker+0x2F1`, index `attacker+0xA`), `attack = +0x155` plus the equipment
   bonus `0x497E10(3)` when `+0x1C1 != 0`; `HP = ftol(HP(+0x135) - (d/2 + max(0, d/2)))`, applied with
   `0x4FE510`. No defence term.
5. Heading `h` -> `h + pi`, desired heading `h deg + 180`, position += (cos h, sin h) * 60.0, action 0x3B
   (`THROWN`), order queue deadline cleared, `0x4FD980(1)`; if dead `0x7C6240(attacker)`.

**CONFIDENCE.** [C] the damage arithmetic (`dis.sh 0x509D90`: `fild [row+0x1C]; (atk + 100); fmul; fdiv 100.0;
... fild [+0x135]; fsub; ftol`) and the event call. [S] which unit `h` belongs to and the row lookup (hidden
`ECX`). [U] who starts action 0x3A: no call site passes the constant; it must come from data (action rows)
or an order.

**Go spec.** Not in Go (no THROW / THROWN handling). Low priority until a starter of action 0x3A is found;
then implement steps 1-5.

### G4. Static object glow light (`0x49C710`, caller `0x42F210`)

**ANSWER [C].** For an object with a loaded model (`+0x86`), no light yet (`+0x94 == 0`) and type flag
`+0x1B1 != 0`: create the decal `glow2dlight` (`0x4877E0`, render state in FACTS 496) at
`(x + cos(yaw) ox - sin(yaw) oy, y + sin(yaw) ox + cos(yaw) oy, z + oz)` with offset `(ox, oy, oz)` = type
`+0x1B6, +0x1BA, +0x1BE`, colour `DAT_00A69CD8..E0`, size `float(int type+0x1B2)`; the handle goes to
`+0x94`.

**Go spec.** Cosmetic; add when item glow decals are rendered. The type fields are loaded with the item type
record (loader not re-read).
> 2026-12-12 correction: i50 section 2(b) corrects G4: the key is `HasLight2d` (+ `Light2dRange`, X, Y, Z read positionally by 0x4A0160), and the decal is white with alpha trunc(fade*255). `DAT_00A69CD8..E0` are stored but never read by the draw.

---

## 5. Still unsettled

- Starter of action 0x3A (`THROW`); owner of the heading in G3 step 5.
- Item `+0x10A` and unit `+0x114` (G1).
- Whether sprites `ST<n>_<k>` exist for all 16 entries (parse table `STRATEGY` of `INTERFAC.SET`).
- Which other callers of `0x626320` pass the highlight flag.
- The visual result of the credits mask blend (combine mode 0x11 with two textures): needs a capture.
- Zero-length frame right after the Fin fade-in is issued (2.2 caveat): needs a capture.
- Carried over from i37, not touched: exact x of the `LEVELn` banner sprite, nation `+0x10` on death,
  formatter `%N?`, `%Nq`, `%Nj`, `%Nr`, reward text alignment, main menu widget 2, overhead name colours,
  dialog gate `DAT_00A5D38B`, six minimap edge constants.

---

## 6. FACTS lines to add / correct

- i41: strategic page draw 0x735930 (only when +0x21D != -1): popup frame 611x468 at (388,184) layer 3 (obj 0xA52DF8); title OBJMENU 45+entry box (432,196)-(954,272) Goudy_bold_20; GOLDBAR (GPOPUP) at (432,272) clipped to x 954; body from DES\strategic_<n>.txt read per frame: y0 284, '~' line y += lineH(goudy_12)+2, '/N' goudy_italic_12, '/S' goudy_bold_14, '/T' goudy_12, text from index 2 wrapped in (564,y)-(954,675) layer 2, y += lines*lineH-2+2*lines; other lines ignored | 0x735930 | C | i41#1.1
- i41: strategic page key substitution: entry 0 text through 0x5A6660 with key name of action 0x17; entry 1 with actions 0x30,0x31,0x32,0x33 (%1s..%4s); key name 0x4CB5B0(scheme DAT_00A5B9F8, or DAT_00A5B9FC when 4); pictures ST<n>_<k> (table STRATEGY 0xA48A18) at (432,284+132(k-1)) layer 2, counts at 0x9DF500 = 2,2,1,1,1,2,1,2,1,2,1,1,2,2,1,1 | 0x735930 | C (S sprite set) | i41#1.1
- i41: strategic page widgets: rows +0x50[i] hit (23,220+40i)-(383,259+40i), labels OBJMENU 45+offset+i Goudy12 Bold Black (0x736520); arrows aw_u_* (169,194) shown when offset>0, aw_d_* (169,620) when offset<6 (ctor 0x735680); open 0x7365E0 sets +0x21D=-1, offset 0; resource STRATEGY 0x736880 | 0x7365E0,0x735680,0x736520 | C | i41#1.1
- i41: wrapped text draw 0x626320 arg 16 != 0 enables '_text_' highlight: '_' not drawn (advances by char spacing), colour = RGB of DAT_009DA69C (255,51,51) with the caller's alpha until the first char after the second '_' | 0x626320 | C | i41#1.3
- i41: workshop mode 2 (wood) = mode 1 (iron): cost type+0x165, budget place+0x2F0A; unit word WORKSHOP 3/4/5 (GOLD/IRON/WOOD) by mode, heading WORKSHOP 3 (mode 0) or 15 RESOURCE (modes 1,2) at panel+(23,480), icon gold/iron/wood at panel+(256,388) and (256,468) | 0x6EC480,0x6EA310 | C | i41#1.2
- i41: credits 0x6B5900: fade widget +0x32 (alpha +0x43, active +0x90, name +0xA8); state 0 bg1 in at 4.0/s; each time alpha==1 and state<4: state++, name bg(state+1), alpha 0, fade to 1 at 0.331/s (0x3EA978D5) after 13000 ms (period 16.021 s: fades at 13.25-16.27, 29.27-32.29, 45.29-48.31 s); strips ticked only in state>0, drawn only while their move flag (+0x11E+i*0xB7) is set; state 4 and t5 arrived (61.32 s) -> alpha 0 at 4.0/s -> mode 3 (corrects i15 '13 s cadence') | 0x6B5900,0x6B56B0 | C | i41#2.1
- i41: credits draw 0x6B5E60 layer 1: states 0,5,6 black + widget + border/logo(372,24)/bar(316,112)/title CREDITS 1 at alpha 255*widget alpha, no mask; states 1-3 bg n, widget (bg n+1), strips, bg n mask (during a fade alpha 255*a with combine 0x11 and stage 1 = mask n+1), border, logo, bar, title CREDITS 2 goudy_bold_14 box (316,112)-(707,135) | 0x6B5E60 | C (S mask blend) | i41#2.1
- i41: ending fades with ECX read (A picture 0.2/s, B text 0.3/s unless noted): good1 A19000 B21000; good2 A19800 B21800; good3 A8750 only (B stays, state 6 waits for A only); good4 B6750 (when B tween idle) A8750; good5 A14700 B17700; good6 A17800 B20800; good7 A17200 B22200, END_GOOD_6 on the first frame; bad1 A22200 B25700 at 0.2; bad2 A18900 B23900; bad text 11 B14200 on black; bad3 A+B 38600 plus A.scale(0.615,33,anchor 0) whenever A is idle; bad4 A20000 B25000; bad5 B16100; bad text 17 A7700 B10700 (corrects i22#4 mapping) | 0x6CE450 | C | i41#2.2
- i41: ending Fin: bad state 14->15 raises C (alpha 1 at 0.5/s, 0x6D0B74); bad 15: C alpha 0 at 0.2/s from 4000 ms, teardown when C==0 (about 9 s); good 16: C alpha 0 at 0.2/s when A.alpha==0 (no 4000 ms hold) (corrects i22 addendum B1) | 0x6CE450 | C (S zero-ms frame) | i41#2.2
- i41: ending draw order layer 1: black (0,0)-(1024,768), A, mask_t (0,0), mask_b (0,640) tinted (0,0,0,255), then B text, then C Fin (corrects i22 'masks drawn last') | 0x6CE450 | C | i41#2.2
- i41: main menu leave 0x70ACB0: main rows always leave first (BUTTON_SLIDE_MANY); Load/Options: joan and stripe alpha 0 at 4.0/s, page opens when joan==0 (0x74DA40(0,0) / 0x73C9D0(0)), flags cleared when it closes and the intro predicates restore joan, stripe, rows; Credits and difficulty: reverse cascade sphere, logo, logo_bar to (1024,16) 7680, gold, lea out 1600 + alab_s, alab out 1200, main (alpha 4.0/s), then reset 0x70D670 and mode 15 / mission 1 load mode 12; Quit: 0x6E4C00(1) when rows are gone (corrects i22 'no slide-out') | 0x70ACB0 | C | i41#2.3
- i41: MENU_SLIDE_OUT is played once by the difficulty branch of 0x70ACB0 (fourth sub row at -512, stripe==1, joan==1: stripe out 4.0/s, joan out 1.0/s), not by Cancel/Esc; reverse cascade step 1 needs joan < 0.3 (0x9DECA0) | 0x70ACB0 | C | i41#2.3
- i41: script delete 0x655420 (del_unit_team 159 0x659080, del_unit_team_member 160 0x659210): unit level +0x104 > 3 -> 0x50B390: ground items of type unit+0x1C5 or class 0xF get +0x10A=1; when none of the unique type exists the death drop 0x50AFE0 runs with unit+0x114 zeroed for the call; mount +0x1E2 deleted first | 0x655420,0x50B390 | C (S fields) | i41#G1
- i41: minimap toggle 0x70EB20 (HUD input 0x6FD670): action 0x2D flips minimap+0xF, sound MAP_BUTTON, view refresh 0x714040; ignored with Alt (DAT_00A51800 & 0x30); scheme 1 uses level 0x4CB6D0(1,0x2D) with manual edge +0x29, others 0x4CB820(scheme,0x2D); scheme 4 -> 0x717240 | 0x70EB20 | C | i41#G2
- i41: action 0x3A THROW (0x501190) posts event 0x10 sub 1 at the unit's enemy +0x2D7 (radius 50.0 or the action event record); victim 0x75D540: hostile attacker required, HP -= row+0x1C * (attack+100)/100 (0x509D90, no defence), heading +pi, moved 60.0 along the heading, action 0x3B THROWN, kill handler when dead | 0x501190,0x75D540,0x509D90 | C damage, S roles, U starter | i41#G3
- i41: static object glow 0x49C710: type+0x1B1 != 0, model loaded, +0x94==0 -> decal glow2dlight at pos + rotZ(yaw)*(type+0x1B6,+0x1BA), z + type+0x1BE, colour DAT_00A69CD8..E0, size int type+0x1B2 | 0x49C710 | C | i41#G4
- i41: 0x452BE0(show) = 0x519250 on every unit of the active RTS group; called with 0 by start_cut_scene 0x6CB9E0 / 0x6CAD50 and with 1 by the cut-scene end 0x6CC6A0 (corrects i39 'called from RTS selection code only') | 0x452BE0 | C | i41#4
- i41: i36 skim-only list closed: 56 read; 4 gaps (G1-G4), 4 dead (0x427BE0, 0x428910, 0x4978F0, 0x49C970), rest plumbing or covered | | C | i41#4
- Correct FACTS 669 (i37 strategic page): draw is no longer U, see i41#1.1.
- Correct i32#1.4 / i37#12: workshop mode 2 branch is C, see i41#1.2.
- Correct i22#4 and addendum B1 (ending thresholds per widget, mask order, bad ending Fin) and i22#2 (main menu leave), see i41#2.2, 2.3.
