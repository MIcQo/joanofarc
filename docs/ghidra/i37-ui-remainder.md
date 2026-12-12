# i37 - UI remainder: what i32 left open

Sources: text dump (`dq.py`), raw disassembly (`dis.sh`) for hidden ECX / x87 / integer-division
operands, read-only parse of `joan.exe` data tables, of `Resource/INTERFAC.SET` (which table holds
a sprite name), of `Resource/t_interf.txr` and of `script/scenario/*.sce`.
Confidence tags: [C] read from code with constants resolved, [S] strongly supported, [H] inferred,
[U] unknown. Nothing settled by i32 is repeated; conflicts with i32 / h5 are stated explicitly.

## 0. Surprises first

1. **Joan never speaks through the dialog panel.** Of 757 `add_dialog` calls in the shipped
   scenario scripts, the only two with the hero as speaker are commented out
   (`S2L1_cut_scene_1.sce:137`). The code path would give `FLINF`; the question is moot and needs
   no runtime capture. The orphan sprites in `MESSAGE` are named `F_JOAN1..3` (i32 wrote
   `joan1..3`); no string in the executable or in any data file names them.
2. **The victory screen has one button, not four.** Only "Mission De-brief" (`VICT` 1, row +520)
   is ever shown. The other three widgets need stage byte `+0xD29 == 8`, which no code writes.
3. **Victory and game over share one 50 ms tick state machine** (15 ticks, 750 ms to the button).
   The Go 150 ms / 8 stage table is wrong.
4. **The grade formula is in `0x72A620`** (not a precomputed index): four 25-point parts (time,
   kill percentage, side goals, hero level) with per-mission tables at `0x9DF1A8..0x9DF264`.
   The time interpolation uses an **integer** division, so it is a step, not a ramp.
5. **The debrief page has no rewards block.** `REWARDS:` / `reward_b` / `goldicon` / `expicon`
   are a hover panel of the *objectives* page (`0x732C70`).
6. **`icon_f / icon_e / icon_m` are nation icons of the commanders page** (`0x725870`). Objective
   rows use the status boxes `box_p / box_c / box_f`.
7. **Options controls are 464 x 52 at (448, y), not 448 x 62.** `0x1C0, 0x3E` in the widget init
   calls are the initial *position* (448, 62). "Radios" are the i32 spinner (one value, two
   arrows), not side-by-side choices.
8. **`%N,Md` is a format mode, not a column width**: default = thousands separators, 2 = `$`,
   3 = `%`, 4 = plain digits. Negative numbers are printed in parentheses.
9. **HOLD / RESUME is always drawn** for every strip hero that is not the controlled one; the
   sprite set is chosen by the hold state, not by "idle".
10. **Buy screen: only `o_out` exists at runtime** (close, Enter hotkey). `c_out` is built and
    never enabled, drawn or polled.
11. **Autosaves are not protected in the save menu**: no test of the autosave flag before
    overwrite or delete; overwriting clears the flag.
12. **Loading "kind 2" (transition) has no writer** in the executable; the 5000 ms branch is dead.
13. `0x716010` is the MINIINFO marker draw, not background tiling (i32 named the wrong function).
14. Main menu: typing `coronation` sets a cheat flag (`DAT_00A59A6C`, sound `OBJECTIVE_ADD`);
    afterwards `S` starts mission 1 directly.

---

## 1. Victory screen (`vict`, object `0xA40470`)

**ANSWER.**
- Widgets (stride `0x346`, visible flag `+8`), all 200 x 24 at `x = origin + 300`:

| Widget | Row (origin +) | Label | Shown when |
|---|---|---|---|
| `+0x9D2` | 520 | `VICT` 1 "Mission De-brief" | `+0xD29 == 4` |
| `+0x000` | 530 | `VICT` 2 | `+0xD29 == 8` (never) |
| `+0x346` | 570 | `VICT` 3 | `+0xD29 == 8` (never) |
| `+0x68C` | 610 | `VICT` 4 | `+0xD29 == 8` (never) |

  `VICT` 5 "CONTINUE" is not bound to any widget of this class.
- Input `0x6E7880`: polls only `+0x9D2`; a click calls `0x7226A0(2)` (objective menu, debrief)
  and closes the screen (`0x6E7B20`: `+0xD32 = 0`, releases tables `VICT` and `COMMELE`).
  No keyboard shortcut.
- Tick `0x6E7CF0` (from `0x4E5FC0`): runs when `+0xD32 != 0` and `clock (DAT_00A500B2) - stamp
  (+0xD2A) > 50` ms. Pair (`+0xD28` flash, `+0xD29` text stage) per tick, starting from (0, 0):

  `(1,0) (3,0) (7,0) (0xF,0) (0x1F,0) (0x1E,0) (0x1C,0) (0x18,0) (0x20,0) (0x40,0) (0x60,0)
  (0x40,1) (0x20,2) (0x10,3) (0x10,4)` and then it stays.
- Draw `0x6E6DC0` (layer 1; table `VICT`; white tint):
  - `+0xD28 == 0x10`: `G50` at `((W-512)/2, (H-128)/2)`.
  - bit 8: `G100` stretched to 614 x 153 centred, alpha `0xCC`; bit 4: 716 x 179, `0xB2`;
    bit 2: 819 x 204, `0x99`; bit 1: 921 x 230, **`0x7F`** (Go has `0xE6`).
  - `== 0x20 / 0x40 / 0x60`: `GGLOW` at the `G50` position with alpha `0x7F / 0xBF / 0xFF`
    (blend argument 2), then `G50` opaque.
  - `+0xD29` not 0 and not 8: sentence in box `origin + (60,366)-(740,502)`, white, full alpha.
  - Note the exact compares: `G50` is not drawn in stages `0x1F..0x18` (rings only).
- Open `0x6E7900`: i30d G6 [C]. Cue `0x4E4520(7, 0x7F, 1, 0, 0, 0)`.
- Button art: `MBUT_OT / OV / DW` (table `COMMELE`, `DAT_00A41194`), `MBUT_CON` at (-4,-4), label
  tint `0xFF003366`, `MBUT_MOT` on hover at `x1 + (w - textW)/2 - 25` and `+ textW + 25`, `y1 + 1`.

**CONFIDENCE.** [C].

**EVIDENCE.** `0x6E7CF0` lines 6-71; `0x6E6DC0` (`0xD29 == 4` sets `+0x9DA`, `== 8` sets `+8`,
`+0x34E`, `+0x694`); ctor ECX: `0x6E6998 add ecx,0x9D2` (first rect, `VICT` 1), `0x6E6B0C 0x346`,
`0x6E6BCC 0x68C`; `0x6E78AD add ecx,0x9D2` before the click poll. Writers of `+0xD28/+0xD29`:
only `0x6E7B80` (reset) and `0x6E7CF0`; no access through the global address either.

**Go spec.**
```go
const victTickMs = 50
var victSeq = [15][2]uint8{{1,0},{3,0},{7,0},{0xF,0},{0x1F,0},{0x1E,0},{0x1C,0},{0x18,0},
    {0x20,0},{0x40,0},{0x60,0},{0x40,1},{0x20,2},{0x10,3},{0x10,4}}
// state at age ms: i := min(ms/50, 15); i == 0 -> (0,0); else victSeq[i-1]
// rings {bit, w, h, alpha}: {8,614,153,0xCC},{4,716,179,0xB2},{2,819,204,0x99},{1,921,230,0x7F}
// button: only {VictDebrief, row 520}, visible when text stage == 4
```
Remove `Continue`, `VictRestart`, `VictLoad`, `VictNext` from the victory screen. The tick is
gated on elapsed > 50 ms, so at low frame rates a stage lasts one frame.

---

## 2. Debrief page (`0x72A620`, objective menu page 7) and grade

**ANSWER.** Layer 7, table `DEBRIEF` (`DAT_00A57BF8`). Up to four hero tabs (`this+0x245[4]`,
selected `+0x265`); `U` = selected hero unit.

| Element | Position | Content |
|---|---|---|
| `fancybar` | (528,164) | box (528,164)-(816,204): **hero name** `U+0x3D` upper-cased, black, centred (Go draws `OBJMENU` 16) |
| `largebar` | (484,204) | label `OBJMENU` 35 black at y 206, centred on the bar; value `"%d:%02d:%02d"` of mission ms `DAT_00A59181` (h, min, s) white at y 217 |
| `largebar` | (484,244) | label `OBJMENU` 36 at y 246; value = hero kills `U+0x1B0` (i16) at y 255 |
| `largebar` | (484,284) | only when side goals exist: label `OBJMENU` 37 at y 286; value = **number done** (not "done/total") at y 295 |
| ornaments | | `large_la` at `textX - laW - 4`, `large_ra` at `textX + textW + 4`, both at `barY + 4` |
| `goldbar` | (488,327), (488,436) | |
| `smallbar` + `small_a` | (484,336) + (488,348) | `OBJMENU` 41 in box (504,336)-(684,368); value `U+0x1BB` right at (854,338) |
| | (484,368) + (488,380) | `OBJMENU` 42 at (504,377); value = squad size (`*(U+0x33)+2`, 0 without a squad) at (854,370) |
| | (484,400) + (488,412) | `OBJMENU` 43 at (504,409); value `U+0x1B9` at (854,402) |
| grade | | `OBJMENU` 38 black at (568,468); sprite at (672,448) |

Centring: `x = 484 + (largebarW - textW)/2`. Numbers go through `0x58FCA0(v, 4)` (plain digits).
Counters: `+0x1B0` is incremented per kill by the killer (`0x7C6240`, `local_c[0xD8]`); `+0x1BB`
on the killer's leader, `+0x1B9` on the victim's leader.

**Grade.** `m` = mission `DAT_00A58FA7` (1..8), `T` = mission ms:

| m | slow (ms) | fast (ms) | killLo % | killHi % | lvlLo | lvlHi |
|---|---|---|---|---|---|---|
| 1 | 1800000 | 1620000 | 80 | 95 | 3 | 5 |
| 2 | 3000000 | 2700000 | 50 | 70 | 7 | 9 |
| 3 | 3600000 | 3240000 | 40 | 60 | 11 | 13 |
| 4 | 9000000 | 8100000 | 30 | 50 | 16 | 18 |
| 5 | 9000000 | 8100000 | 12 | 19 | 20 | 22 |
| 6 | 12600000 | 11340000 | 14 | 22 | 24 | 26 |
| 7 | 12600000 | 11340000 | 25 | 40 | 27 | 29 |
| 8 | 9000000 | 8100000 | 25 | 40 | 29 | 30 |

```
ts = T < fast ? 1.0
   : T < slow ? 0.9 + 0.1 * float((slow - T) / (slow - fast))   // unsigned INTEGER division: 1 only at T == fast, else 0
   : max(0, (2.0 - T/slow) * 0.9)
pct = total == 0 ? 0 : kills*100.0/total
ks = pct > killHi ? 1.0 : pct <= killLo ? pct/killLo*0.9 : 0.9 + 0.1*(pct-killLo)/(killHi-killLo)
ss = done == sideTotal ? 1.0 : done/sideTotal*0.5 + 0.5          // 0 of 0 counts as 1.0
lv = level + (xp - exp(level-1)) / (exp(level) - exp(level-1))   // exp(0) = 0, table 0x4A4E60
ls = lv > lvlHi ? 1.0 : lv <= lvlLo ? lv/lvlLo*0.9 : 0.9 + 0.1*(lv-lvlLo)/(lvlHi-lvlLo)
score = 25 * (ts + ks + ss + ls)
grade: score > 95 grade_ap; > 90 grade_a; > 80 grade_b; > 70 grade_c; > 60 grade_d; else grade_f
```
- `kills` = `U+0x1B0`, `level` = `U+0x124`, `xp` = `U+0x126`.
- Side goals: objective records (stride `0x1A`, count `DAT_00A59299`) with kind byte 2, a non-null
  pointer and a non-zero id; `done` = those with status 1.
- `total` = sum, over every nation `n` that either has no relation record towards the hero's
  nation or whose relation byte `+3 < 2`, of the nation record's member counter `+0x10`
  (table `0xA57F80`). The counter is changed by the set-nation routine `0x509250`.

**CONFIDENCE.** [C] formula, tables, thresholds, layout. [S] that `+0x10` still counts dead units
(no decrement on death was found, which is what makes "kills / total" a percentage). [S] the
upper-casing helper `0x7B1800`.

**EVIDENCE.** `0x72A620` lines 595-787; tables read from the image at `0x9DF194`:
`95 90 80 70 60 | 1800000 .. | 1620000 .. | 80 50 40 30 12 14 25 25 | 95 70 60 50 19 22 40 40 |
3 7 11 16 20 24 27 29 | 5 9 13 18 22 26 29 30`; `0x72B889 sub ecx,[0x9DF1C4+m*4]; 0x72B892 div ecx`;
constants `0x9D5344 = 0.01`, `0x9CF9C4 = 100.0`, `0x9D525C = 0.25`, `0x9CF794 = 2.0`,
`0x9CF77C = 0.5`.

**Go spec.** Replace `DebriefGrade(won, sideDone, sideTotal)` by the formula; add `Kills`,
`EnemyTotal`, `Level`, `XP`, `XPPrev`, `XPNext`, `MissionMs`, `Mission` inputs; print the side row
as the done count and only when `sideTotal > 0`; header = upper-cased hero name; delete the
rewards block (`debRewardY`, section 3).

---

## 3. Objectives page (`0x732C70`), commanders page (`0x725870`), tab button (`0x722990`)

**ANSWER.**
- Objectives list, 10 rows, row type byte `this+0x9D+i`, table `OBJMENU` (`DAT_00A57F00`), layer 2:
  - 1 / 2 / 3 = group header: `fancybar` at (103, 220+40i); text `OBJMENU` 17 / 18 / 19
    ("MAIN OBJECTIVES", "SIDE GOALS", "IMPERATIVES") black in box (103, y)-(303, y+36).
  - 4 / 5 / 6 = objective: `box_p` / `box_c` / `box_f` at (31, 217+40i), then `box_bg` at the
    same place. 4 pending, 5 complete, 6 failed (`fc_pend / fc_pass / fc_fail` use the same split).
  - All sprite alphas = `255 * panel alpha` (`*(this+0x95)+0x11`).
- Hover panel (page byte `+0x80 == 2`, cursor inside an objective row whose record index
  `+0xA7[i] >= 0`), record `R` at `0xA5929B + idx*0x1A`:
  - `OBJMENU` 39 "REWARDS:" at (616,496); `goldbar` at (616,522).
  - gold `R+0x11 != 0`: `reward_b` (602,530), `goldicon` (614,534), amount at (742,540).
  - experience `R+0x15 != 0`: row y = 530 when there is no gold row, else 582 (table
    `0x9DF47C = {530, 582}`): `reward_b` (602,y), `expicon` (606,y+10), amount at (742,y+10).
  - amount text: plain number when `R+0x19 == 0`, else `OBJMENU` 40 "%1,4d (rewarded)".
  - when the objective has a unit reference (`R+5`): `fc_pend / fc_pass / fc_fail` at (460,308)
    by row type and the referenced unit type's picture (sprite name at type `+0x3C`) at (399,491).
  - `SCR_FHBG` at the position of widget `+0xD7`.
- Commanders page rows: type 4 `icon_f`, 5 `icon_e`, 6 `icon_m` at (31, 217+40i) with `box_bg`
  after; headers `OBJMENU` 22-24 (ENGLISH, FRENCH, MERCENARY).
- Tab button draw `0x722990`: `CS_OT / CS_OV / CS_DW`, `CS_DS` when disabled, drawn **at the hit
  rect origin** (no centring); label centred in the rect; on hover or press two `DIAMOND` marks at
  `x1 - 32 + (512 - textW)/2` and `x1 + 10 + (512 + textW)/2`.

**CONFIDENCE.** [C] positions, names, record offsets. [S] alignment of the amount text
(`0x6255D0` with align arguments 2, 2) and which of `R+0x11 / R+0x15` is gold (by the icon drawn
next to each).

**Go spec.** `brief.go:173`: objective rows draw `box_p|box_c|box_f` by status, then `box_bg`;
no `icon_*` there. `brief.go:165`: `out.Sprite(2, table, sprite, b.Rect.X, b.Rect.Y)`.
Add the hover reward panel to the objectives page with the coordinates above.

---

## 4. Game over (`0x6B6C10` ctor, `0x6B7F20` tick, `0x6B7160` draw, `0x6B7D50` input)

**ANSWER.**
- Tick: identical sequence and 50 ms gate as section 1 (fields `+0x9E2` flash, `+0x9E3` text
  stage, stamp `+0x9E4`, open flag `+0x9EC`).
- Draw (layer 2, table `GAMEOVER`), bit tests this time:
  - `& 0x10`: `G50` at `((W-600)/2, (H-80)/2)`.
  - bit 8: `G100` stretched 720 x 96 centred, alpha `0xCC`; bit 4: 840 x 112, `0xB2`;
    bit 2: 960 x 128, `0x99`; bit 1: 1080 x 144, `0x7F`.
  - `& 0x20`: `GGLOW` at the `G50` position minus (20,20), alpha `0x7F`, then `G50`.
    `== 0x40`: same with `0xBF`. `== 0x60`: same with `0xFF` (so at `0x60` both the `0x7F` and the
    `0xFF` glow are drawn).
  - text stage != 0: sentence in `origin + (60,366)-(740,502)`, **white at full alpha**. The value
    `min(255, (stage*25+25)*255/100)` is computed and never used (dead store).
  - text stage == 4: the three buttons.
  - No dim rectangle is drawn by this function.
- Buttons, 200 x 24 at `origin + 300`: `+0` row 480 `GAMEOVER` 1, `+0x346` row 520 `GAMEOVER` 2,
  `+0x68C` row 560 `GAMEOVER` 3.
  - Row 480 (restart): only when the mission is not 0. Closes, `0x41CC80(mission, DAT_00A58FAB, 0)`,
    mode 12. In mission 6 it restarts from the autosave `<AUTOSAVE 1 formatted with 6>.SAV`
    (`0x7563F0(record)`), and the button is disabled and not drawn unless that record exists with
    mission `+0x19A == 6` and autosave flag `+0x19E == 1`.
  - Row 520 (load): closes, `DAT_00A45CCB = 1`, opens the load menu `0x74DA40(1, 0)`.
  - Row 560 (quit): `0x6E4C00(0)` (quit fade with `bg_qm`), then closes.
- Open `0x6B8AF0`: cue `0x4E4520(7, 0x7F, 1, 0, 0, 0)`; every other live unit loses its order and
  gets `0x527FB0`.

**CONFIDENCE.** [C].

**EVIDENCE.** `0x6B7F20` lines 9-71; `0x6B7160` lines 33-298; `0x6B78B7..0x6B78FC` computes the
alpha into `[ebp-0x18]`, the following pushes do not use it; ECX at `0x6B7E4D add ecx,0x346`,
`0x6B7E8C add ecx,0x68C`.

**Go spec.** Reuse `victSeq` and the 50 ms tick; rings `{8,720,96,0xCC},{4,840,112,0xB2},
{2,960,128,0x99},{1,1080,144,0x7F}`; text alpha 255 from stage 1; buttons from stage 4;
delete the `0x66` dim rectangle (`gameover.go:78`); mission 6 restart rule as above.

---

## 5. Loading screen (`0x756430` draw, `0x75F180` state machine)

**ANSWER.**
- Phase 1: `title` alpha = `ftol(t / 1000 * 255)`. Phase 2: `name` alpha = the same ramp.
- Phase 3: black rectangle over the picture, alpha = `255 - ftol(t / 2000 * 255)`.
- Phase 4 (load kind != 2): `bg` (408,710), `frame` (410,712) and the caption (450,744) all with
  alpha `ftol(t / 1000 * 255)`; the phase ends after 999 ms and zeroes `+0x6D`, `+0x71`, `+0x8A`.
  **Confirms `loading.go:153`.**
- Phase 5: `bg` is drawn **cropped** to width `ftol(progress / 100 * 200 + 4.0)`, height 28
  (source origin 0,0); `frame` whole; caption opaque; `bar` at `(progress*2 + 405, 708)`.
  The `bar` sprite appears in phase 5 only. Ends when `progress == 100`.
- Phase 6: `bg` and `frame` **stay opaque**; only the caption fades, alpha =
  `255 - ftol(t / 2000 * 255)`. Ends after 1999 ms. (Go fades all three.)
- Phase 7: `bg` and `frame` opaque, no caption; black rectangle (0,0)-(1024,768) with alpha
  `ftol(t / 500 * 255)` **rising**; after 499 ms phase 8. **Confirms `loading.go:118`.**
- Load kind 2: read in `0x75F180` (phase 4 for 5000 ms, then phase 7) and in the draw, but **no
  instruction writes 2** to `obj+0x8F` (writers: `0x75F180` = 0, `0x7563F0` = 1), and nothing
  starts the object in phase 4. The branch is unreachable.

**CONFIDENCE.** [C] ramps and constants; [S] unreachability (search covers every decompiled
write of `+0x8F` and every reference to `0xA5901F` / `0xA59015`).

**EVIDENCE.** x87: `0x756A1F fild; fdiv [0x9CF778 = 1000.0]; fmul [0x9CFB68 = 255.0]` (phase 1),
`0x7573CA` (phase 2), `0x7582F0 fdiv [0x9CFB6C = 2000.0]` (phase 3), `0x759235` (phase 4, 1000),
`0x75974A fild [ecx+0x6D]; fdiv [0x9CF9C4 = 100.0]; fmul [0x9CFCA0 = 200.0]; fadd [0x9CF79C = 4.0]`
pushed as the crop width with `push 0x1C` (phases 4, 5), `0x75B31A` (phase 6, 2000),
`0x75C359 fdiv [0x9D5384 = 500.0]` (phase 7).

**Go spec.** `bg` in phase 5 = `SpriteCrop(..., w = progress*2+4, h = 28)`; phase 6 tints only the
caption; phase 7 has no caption; delete `LoadKindTransition` and `loadTransitionWaitMS`.

---

## 6. Options menu

**ANSWER.**
- **Title** (`0x73D2C0`): text box `(bx, by)-(bx+1024, by+30)`, centred, layer 2, white, where
  `(bx, by)` is the live position of the top `LONGBAR` widget (`this+0x2C`, rest (0,180); 132 in
  mission). Text `OPTMENU` 34 on page 0 and on the remap page, 35 / 36 / 37 / 38 on pages 1-4.
  Font `Goudy_bold_18` (i28). The `FRAME` sprite at (460,108) is a separate widget.
- **Row label** (draw callback `0x73E990`): sprite `S_OT` (table `MENU_B`) at the rect origin,
  alpha `255 * widget alpha`; text **right-aligned at `x2 - 40`, `y1 + 8`**, `Goudy14(22) white`;
  when the row is highlighted (`+0x8B`): `DIAMOND` at `(x2 - 35, y1 + 14)` and at
  `(x2 - textW - 67, y1 + 14)`. Rect at rest (-100, y)-(412, y+56), so the text ends at x 372.
  All four sub-pages build their labels this way (8 video, 4 audio, 5 input, 2 game), so the
  labels are text on every page (i22 "sprite labels" does not hold).
- **Slider** (ctor `0x75FAB0`, init `0x760050(x, y, steps, 0, 1, 1)`): rect **464 x 52** at
  (448, labelY - 7); table `COMMELE2`:
  - backdrop `PAGE_OT`, `PAGE_OV` while hovered or pressed;
  - `aw_l_ot/dw/ov` at (x+35, y+11), `aw_r_ot/dw/ov` at (x+390, y+11);
  - drag area (x+80, y+12)-(x+380, y+36);
  - `hl_bar` at (x+76, y+10) cropped to width `ftol(v / (max-min) * 300 + 3.0)`, height 24;
  - `hl_mark` at (x + 74 + `ftol(v * 300 / (max-min))`, y+8);
  - alphas `255 * widget alpha`. `max - min = steps - 1` (100 for 101 steps).
  Step counts: 101 (volumes, most video sliders), 21 (one video, one input), 180 (one input).
- **"Radio"** = spinner `0x6B29B0(448, 62, type 2, 1, 1)` with entries added by `0x6B3930` and
  selected by `0x6B44E0(index)`: i32 section 2 geometry (464 x 52, text centred, arrows at +35 and
  +390). Remap category spinner sits at x 116.
- **Bottom rows** (y 712):

| Page | Buttons |
|---|---|
| main | BACK (39) (462,712) 100 x 30 |
| video, audio | DEFAULT (33) (387,712), BACK (39) (537,712), 100 x 30 |
| game | BACK (39) (462,712) only |
| input | REMAP KEYS (11) (212,712), DEFAULT (33) (437,712), BACK (39) (662,712), 150 x 30 |
| remap | CONFIRM (31) (212,712), DEFAULT (33) (437,712), CANCEL (32) (662,712), 150 x 30 |

**CONFIDENCE.** [C]. Conflict: h5 4.1 and Go read `0x1C0, 0x3E` as size 448 x 62; `0x760050`
stores them into `+9 / +0xB` (x, y) and sets `x2 = x + 0x1D0`, `y2 = y + 0x34`.

**EVIDENCE.** `0x760050` lines 20-23, 66-78; `0x760C47 fild [+0x81]; fidiv (max-min);
fmul [0x9D7280 = 300.0]; fadd [0x9CF798 = 3.0]`; `0x760AB2..0x760AD8`; `0x73E990` lines 61-131;
`0x73D2C0`; `0x7435E0` rect / string pairs (`0xD4`, `0x1B5`, `0x296`).

**Go spec.**
```go
const optCtlW, optCtlH = 464, 52
const optLabelTextRight, optLabelTextDY = 372, 8   // x2 - 40, y1 + 8
const optTitleY, optTitleH = 180, 30               // follows the top LONGBAR
// slider: fillW = v*300/(steps-1) + 3 (truncate); markX = x + 74 + v*300/(steps-1)
```
Replace per-choice buttons by the spinner; bottom rows per the table.

---

## 7. HUD HOLD / RESUME (`0x6F9B60` draw, `0x6FD670` input, `0x5121C0` toggle)

**ANSWER.**
- For each strip slot `i` of `n` heroes, when the controller mode is 4 or the hero is not the
  controlled one: `HR_FRAME` at `(slotX[8-n+i] - 800 + W, H - 90)` and the button widget, always.
  `slotX = {69, 161, 253, 345, 437, 529, 621, 713}` (`0x9DE64C`).
- Sprite set: `HOLD_OT / HOLD_DW / HOLD_OV` when `unit+0x2A5 == 0 && unit+0x2AA != 0` (the unit is
  on hold: no task, a saved task exists); otherwise `RESUMEOT / RESUMEDW / RESUMEOV`.
  Same predicate as the minimap `_H` / `_M` marker models.
- Slot tint: white when the unit is not hidden (`+0x2F == 0`), not dead and inside the minimap
  window (`0x717A90`); else `0x80FFFFFF`.
- Click (`0x6FD670`, enabled in mode 4 or when the hero is not the controlled one and flag
  `0x430340()` is set) calls `0x5121C0(1)`:
  - on hold: copies the 25 saved bytes `+0x2BE` back to the task `+0x2A5`;
  - otherwise: saves the task to `+0x2BE`, sets `+0x2AA = 1`, `+0x2AC = 0`;
  - both: cue `0x4E4520(0, 0, 1, 0, 0, 0)`, cancel the current order, and (argument 1, unit is a
    leader) repeat for every living squad member.

**CONFIDENCE.** [C]. **Go spec.** `HeroSlot.OnHold bool` (= `task == 0 && savedTask`) selects the
sprite set; draw the button for every non-controlled slot; drop `Holding` / `Paused`.

---

## 8. Buy screen buttons (`0x6C2120` ctor, `0x6C4070` draw, `0x6C6550` input)

**ANSWER [C].** `this[2]` = `o_out / o_down / o_over` at panel + (76,536); `this[3]` = `c_out / ...`
at panel + (103,536). Both start disabled. The draw enables and draws only `this[2]` (layer 6);
the input polls only `this[2]`, with hotkey Enter: `0x6C3540()` then `0x6C8D00(0)` (close).
Esc does the same. Both only when nothing is carried (`+0x231 == 0`). Table `BUY`.

**Go spec.** `buyCloseX, buyCloseY = 76, 536`, sprite `o_out`; remove `c_out`.

---

## 9. Save / load menu handler (`0x74F230`)

**ANSWER.** State: `+0x4AFB` page (1 load, else save), `+0x4AFC` selected row 1..10 (0 none),
`+0x4AFD` page number, `+0x4B04` sub-state (0 list, 1 delete confirmation, 2 name entry).
Shows and hides use fade speed 6.0.

| Event | Effect |
|---|---|
| spinner changed | deselect; BACK (and SAVE NEW on the save page) shown, the rest hidden; entry back to rest; list rebuilt `0x753250(page)` |
| click on a row past the last save | deselect, base buttons |
| click on a save row, load page | BACK hidden; LOAD, DELETE, CANCEL shown |
| click on a save row, save page | BACK, SAVE NEW hidden; SAVE, DELETE, CANCEL shown |
| **double click** on a save row, load page | loads at once (`0x7563F0(record)`, `+0x4B08 = 1`, close) |
| LOAD | `0x7563F0(record)`, close |
| DELETE | sub-state 1: CONFIRM, CANCEL shown |
| CONFIRM (Enter) in sub-state 1 | deletes the save file and its companion file, removes the record (`0x477520`), rebuilds the list |
| SAVE (selected row) or SAVE NEW | entry lifts 52 px (i32), edit buffer = the row's description (SAVE) ; sub-state 2 |
| Enter in sub-state 2 | new: file name `joan` + unique suffix (`0x477770`), new record; overwrite: the selected record. Record `+0x11A` = description, `+0x19A` = mission, **`+0x19E` = 0**; written by `0x478180` |
| Esc | sub-state 2 or 1: back to the list; row selected: deselect; nothing selected: close (`0x74DBC0`) |

**Autosave.** The handler never tests `+0x19E` (autosave flag): an autosave row can be loaded,
deleted and overwritten like any other, and an overwrite turns it into a normal save. The list
builders (`0x753060`, `0x753250`, draw `0x74E170`) do not test it either.

**CONFIDENCE.** [C] (129 show / hide calls mapped by ECX offset).

**Go spec.** Drop the `Auto` restriction (`saveload.go:22`); add double-click load; button sets
per the table (positions from i32 section 2).

---

## 10. RTS overlay (`0x4450F0`)

**ANSWER.**
- Cursor: sprite named by `this+0x1258`, table `RTSICON`, layer 1, white. Names starting with
  `POINT` are drawn with their top-left corner at the mouse; **every other cursor is centred**:
  `(mx - w/2, my - h/2)` with the sprite's own width and height.
- Hover kind `+0x1248` when no order kind is latched (`+0x1254 == 0`): 0 `POINT00`; 1 and 2 =
  attack; 6 `ASSTO_00`; 7 `ASSIGN01`; 8 `FOLLOW01`.
- Attack cursor family from the first selected unit's type id (`type+2`): 1 `INFATT00`;
  2, 3, 4 `HVYATT00`; 5, 6 `ARCATT00`; 7 keeps the previous name; anything else `INFATT00`;
  no valid selected unit `INFATT00`. There is **no `AXEATT`** family in the executable.
  Animation frames: `INFATT00..08`, `HVYATT00..08`, `ARCATT00..08`, `MOVTO00..10`, `CMOVTO00..10`,
  `POINT00..05` (`0x442EF0`).
> 2026-12-12 correction: i53 corrects the cursor family: the unit type is used only when the current group's count `+0xF9+g == 1`; with two or more selected the cursor is `INFATT00` (0x4450F0).
- Drag rectangle (`+0x1235 != 0`): 1 px outline (`0x633070`, four filled rects), colour
  **white, alpha `0xCC`** (`DAT_00A33724`, set by `0x43F780`), corners = min / max of the drag
  start (`+0x123C`, `+0x1240`) and the mouse; no fill.
- Nothing else is drawn by the RTS 2-D layer: no selection read-out, no 2-D selection marks.

**CONFIDENCE.** [C].

**Go spec.** `cursorHot`: `strings.HasPrefix(upper(name), "POINT")` -> (0,0), else (-w/2, -h/2).
Attack families `InfAtt / HvyAtt / ArcAtt` by type id as above; remove `AttackAxe`; add
`ASSTO_00`. Drag: outline `NRGBA{255,255,255,0xCC}`, no fill. Remove the read-out panel and the
2-D marks.

---

## 11. In-game menu, main menu, minimap, text formatter

### 11.1 In-game menu rows (`0x6F3330`, `0x6F43E0`, ctor `0x6F2D70`) [C]

Top to bottom: `IGAMEMNU` 1 (y 114), 2 (182), 3 (250), 13 (318), 4 (386), 5 (454), 6 (522),
7 (590). **The Go order is correct.** Slide-in: every row to x 256 at 3500 px/s, accel -1500,
with delays 352, 308, 264, 220, 176, 132, 88, 44 ms from the top row down (the bottom row starts
first); title sprite to (292,110) with no delay; bar to (0,712); BACK fades in after 200 ms;
sound `BUTTON_SLIDE_MANY`.

### 11.2 Main menu sub-menu switch (`0x70A370` input, `0x70ACB0` update)

**ANSWER [C].**
- A click sets the request `+0x3412 = 1`, `+0x3413 = 0` and one target flag (`+0x3414` sub-menu,
  `+0x3415..+0x3418` the other rows, `+0x341D` back from the sub-menu on Esc).
- Rows leave in a chain: the first row starts when it rests at x 0 with speed 0; each next row
  starts when the previous one has reached **x <= -51.2** (`0x9DEC90`) and it rests at 0. Motion:
  target -512, start speed 10, accel +12000.
- The switch completes (`+0x3412 = 0`, `+0x3413 = 1`, the incoming group may start) when the
  **last row of the chain, the shared bottom row (y 528, widget 10), reaches x == -512**; for the
  way back also the last sub-menu row (y 432, widget 9).
- Rows enter in a chain: next row when the previous one passed x > -301 (already in Go); speed
  3500, accel -1500, replaced by -4000 inside [-409.6, 0).
- Row y: main 224, 300, 376, 452, 528; sub-menu 224, 276, 328, 380, 432 plus the shared 528 row.
- Extra input: keys A..z are appended to a 32-byte buffer and compared with `coronation`
  (case-insensitive prefix match, reset on mismatch); a full match sets `DAT_00A59A6C = 1` and
  plays `OBJECTIVE_ADD`. With the flag set, `S` (0x53) runs `0x70D670()`, `0x596DB0(2)`,
  `0x41CC80(1, 1, 0)`, mode 12.

**Go spec.** The Go predicate "every outgoing row has left" equals the original one because the
shared bottom row leaves last; add the -51.2 stagger for leaving rows if it is not there.

### 11.3 Minimap background (`0x7141A0`, lookup `0x71B520`) [S]

No background fill exists. `0x71B520(zoom, x, y)` returns the tile containing the hero, or the
border record `z<L>b` when none does; the function then blits that one tile and its neighbours
(i24 section 3). `minimap_draw.go:80` should not tile `z<n>b` under the map.
`0x716010` is the MINIINFO marker loop (records of `0xAE` bytes), not tiling.

### 11.4 String formatter (`0x5A4C30`, integer helper `0x5A2BF0`)

**ANSWER.** Code `%N` or `%N,M` followed by a letter; `N` = argument 1..9:
- `d`: integer through `0x5A2BF0(v, M)`, `M` default 1. Mode 1: digits grouped by `,` every three;
  mode 2: `$` prefix + grouping; mode 3: grouping + `%` suffix; **mode 4: no grouping**.
  Negative values print as `(123)`.
- `z`: as `d`, printed only when the value is non-zero. `f`: double through `0x5A29A0(v, M)`.
- `s`: string argument. `r`: `0x5A2D70(v)` (not read).
- `p{a|b}`: `a` when the value is **0 or 1**, else `b`. `q{...}`: three-way on 0 / 1 / other.
  `j{a|b|...}`: alternative chosen by index. `?{a|b}`: two-way on value == 0.
- A `%` not followed by a digit is copied.

**CONFIDENCE.** [C] for `d`, modes, `p`; [S] for the order of alternatives in `?`, `q`, `j`.

**Go spec.** `%N,Md` = `formatInt(v, M)`; no zero padding. `"%1,4d (rewarded)"` -> `1500 (rewarded)`;
`%1d` -> `1,500`.

---

## 12. Missing screens of Q4.26

| Screen | Status after i37 |
|---|---|
| upgrade, kill, help box, military balance, generic popup | closed by i32 1.1 / 1.2 |
| strategic command | page 8 of the objective menu, input `0x736120` [C]: 16 entries, 10 rows, scroll offset `+0x219` in 0..6 with up / down buttons; a row click selects entry `row + offset`, opens an empty generic popup of fixed size 611 x 468 (flags 0, no title, no body = frame only) and loads `DES\strategic_<n>.txt` (n = entry + 1, 1..16) into `+0x221`; Esc = `0x721A60(0)`. The draw that puts the text inside the frame was not read [U] |
| armory, barrack, workshop | unchanged since i32 (workshop mode 2 cost branch settled by i41#1.2: same as mode 1) |
| credits, intro, ending | not re-read: `internal/ui` has no `[H]` marker left in `credits.go`, `ending.go` or the intro code, and i15 / i22 section 4 are [C] |

---

## 13. Joan's dialog portrait

**ANSWER.** Data path, fully static:
1. `add_dialog` / `add_choice_dialog` -> `0x63CDC0(unit, text, ...)`. It builds a local message
   record (ctor `0x639AF0`, zero-filled 0x357 bytes) and stores the speaker's unit **type code**
   (`type+4`, `0x63CEC3`) in the string at record `+0`.
2. `0x639B40(record)` (`0x63CFE9`): returns at once for an empty code; otherwise a `stricmp` chain
   on the code writes the sprite name to record `+0x337`. No entry for `JOAN_OF_ARC`; the last
   `else` writes `FLINF`.
3. `0x63B830` draws `ICON_1`, `ICON_2` and the name at (28,689), layer 5, table `MESSAGE`, when
   the code is non-empty and the name is not `!NONE`.
4. Data: `STD.SET` has one hero row with code `JOAN_OF_ARC`. `INTERFAC.SET` table `MESSAGE` holds
   `F_JOAN1`, `F_JOAN2`, `F_JOAN3`; the string `F_JOAN` occurs in no other file of the game and
   nowhere in the executable, and no code builds sprite names by concatenation here.
5. Scripts: 757 `add_dialog` and 1 `add_choice_dialog` calls. The hero variables (`joan_recno`,
   `main_character_recno`, `main_recno`) are the speaker in two lines only, both commented out
   (`S2L1_cut_scene_1.sce:137` and the next line).

So Joan's portrait is never requested in the shipped game; if a script did, the result would be
`FLINF`. **CONFIDENCE.** [C] (code and data); the only thing not provable statically is a script
supplied from outside the shipped set.

**Go spec.** `PortraitFor("JOAN_OF_ARC")` -> `"FLINF"`; unknown non-empty codes -> `"FLINF"`;
empty code -> no portrait block at all (neither `ICON_1` nor `ICON_2`). Correct i32: the orphan
sprites are `F_JOAN1..3`.

---

## 14. Marker table

| Go file:line | [H] item | settled value |
|---|---|---|
| victory.go:28 | stage time 150 ms | **50 ms tick** (`> 50` on the real clock) [C] |
| victory.go:32 | stage order | 15-step pair sequence of section 1 [C] |
| victory.go:48 (ring table) | last ring alpha `0xE6` | **`0x7F`**; sizes 614x153, 716x179, 819x204, 921x230 [C] |
| victory.go:72 | which id takes which row | 520 `VICT` 1, 530 `VICT` 2, 570 `VICT` 3, 610 `VICT` 4 [C]; only row 520 is ever visible |
| victory.go:92, :104 | CONTINUE form, restart row | neither exists: one button, De-brief, from text stage 4 [C] |
| victory.go:152 | ring as rectangle | `G100` sprite stretched to the ring rectangle, white, ring alpha [C] |
| victory.go:177 | grade formula | section 2 [C] |
| victory.go:209, :262 | rewards placement | not on the debrief page; hover panel of the objectives page, section 3 [C] |
| gameover.go:11, :54 | stage tick | same 50 ms sequence; text from stage 1, buttons at stage 4 [C] |
| gameover.go:12 | title stretch | `G100` 720x96, 840x112, 960x128, 1080x144; `G50` at ((W-600)/2,(H-80)/2); `GGLOW` at that minus (20,20) [C] |
| gameover.go:78 | dim rectangle | none [C] |
| loading.go:15 | transition from phase 4 | unreachable, no writer of kind 2 [S] |
| loading.go:118 | phase 7 ramp | rising, `t/500*255` [C] |
| loading.go:153 | frame fade-in | yes, `t/1000*255` on bg, frame, caption [C]; phase 6 fades the caption only; `bg` cropped to `2p+4` in phase 5 |
| options.go:11 | control art | slider: `PAGE_OT/OV`, `aw_l_*`, `aw_r_*`, `hl_bar`, `hl_mark` (`COMMELE2`); choices: spinner; size 464x52 [C] |
| options.go:156 | label alignment | right-aligned at `x2 - 40` = 372, `y1 + 8`, over `S_OT` (`MENU_B`), `DIAMOND` marks when highlighted [C] |
| options.go:164 | title y 100 | box (0,180)-(1024,210) on the top bar (132 in mission) [C] |
| options.go:212 | bottom slots | table in section 6 (input: 212 / 437 / 662, 150 wide) [C] |
| options.go:291 | rows keep text | text on every page, `Goudy14(22) white` [C] |
| rtscmd.go:16 | read-out and marks | none in the 2-D layer [C] |
| rtscmd.go:39 | attack class | type id 1 INF; 2-4 HVY; 5-6 ARC; 7 unchanged; else INF; no AXE [C] |
| rtscmd.go:111 | hot spot | `POINT*` top-left; others centred on w/2, h/2 [C] |
| rtscmd.go:135 | drag look | 1 px outline, white alpha `0xCC`, no fill [C] |
| rtscmd.go:143 | read-out geometry | delete [C] |
| hud.go:69, :70 | HOLD / RESUME | always drawn for non-controlled slots; HOLD art when `task == 0 && +0x2AA != 0` [C] |
| buy.go:30 | which of o / c closes | `o_out` at (76,536), Enter and Esc; `c_out` unused [C] |
| brief.go:165 | 512x48 art centring | drawn at the rect origin [C] |
| brief.go:173 | icon per group | status boxes `box_p / box_c / box_f` + `box_bg`; `icon_*` belong to the commanders page [C] |
| saveload.go:22 | autosave protected | no protection [C] |
| saveload.go:51-61 (S in i32) | which state shows the second group | table in section 9 [C] |
| menu.go:5 | order of the eight buttons | Go order confirmed [C] |
| mainmenu.go:286 | sub-menu start predicate | shared bottom row at x == -512 (equals the Go rule); leaving rows staggered at x <= -51.2 [C] |
| minimap_draw.go:80 | background tiling | none; `z<n>b` replaces the hero tile when the hero is on no tile [S] |
| minimap_draw.go:152 | neighbour crop | i24 section 3 (unchanged; six edge constants still [U] there) |
| text.go:119 | `%N,Wd` width | format mode: 1 grouped, 2 `$`, 3 `%`, 4 plain; negatives in parentheses [C] |
| portrait.go:41 | Joan / unknown names | `FLINF`; never requested by shipped scripts [C] |
| screens.go:30-39, letter.go:49, mainmenu.go:68, levelbanner.go, sms.go, charcard.go | | settled by i28 / i32; nothing to add |

---

## 15. Still unsettled

- Nation record `+0x10` (enemy total of the grade): whether a death decrements it. Would be
  settled by walking the unit delete path (`0x49F370` callers of `0x509250`).
- Formatter: alternative order of `%N?`, `%Nq`, `%Nj`; meaning of `%Nr` (`0x5A2D70`).
- Alignment arguments of the reward amount text (`0x6255D0(…, 2, 2, …)`).
- Strategic page draw (text placement inside the 611 x 468 frame); workshop mode 2 costs. (both settled by i41#1.1, #1.2.)
- Main menu widget 2 (`+0xD51`), which the row chains skip.
- Level-up banner: exact x of the `LEVELn` sprite (i32 [S]); overhead name colours and attention
  pop-up alpha (i32 4.5); dialog gate `DAT_00A5D38B`; six minimap edge constants (i24).
- Credits / intro / ending were not re-read (no open marker in Go).

---

## 16. FACTS lines to add / correct

- i37: victory vict (obj 0xA40470) tick 0x6E7CF0 every >50 ms: (+0xD28,+0xD29) = (1,0)(3,0)(7,0)(0xF,0)(0x1F,0)(0x1E,0)(0x1C,0)(0x18,0)(0x20,0)(0x40,0)(0x60,0)(0x40,1)(0x20,2)(0x10,3)(0x10,4); rings G100 bit8 614x153 a0xCC, bit4 716x179 0xB2, bit2 819x204 0x99, bit1 921x230 0x7F; G50 only at ==0x10; GGLOW 0x7F/0xBF/0xFF at 0x20/0x40/0x60; text when +0xD29 in 1..4 | 0x6E7CF0,0x6E6DC0 | C | i37#1
- i37: victory buttons: +0x9D2 row 520 VICT 1 (shown at +0xD29==4, click 0x6E7880 -> 0x7226A0(2) + close); +0 row 530 VICT 2, +0x346 row 570 VICT 3, +0x68C row 610 VICT 4 need +0xD29==8 which is never written; VICT 5 unbound (corrects FACTS 534 'four buttons') | 0x6E68F0,0x6E7880 | C | i37#1
- i37: debrief grade 0x72A620: score = 25*(ts+ks+ss+ls); ts: T<fast 1, T<slow 0.9+0.1*uint((slow-T)/(slow-fast)), else max(0,(2-T/slow)*0.9); ks/ls piecewise 0.9 at lo, 1.0 above hi; ss = done==total ? 1 : done/total*0.5+0.5; grades >95 A+, >90 A, >80 B, >70 C, >60 D, else F; tables per mission 1..8 at 0x9DF1A8 slow ms, 0x9DF1C8 fast ms, 0x9DF1E8 killLo, 0x9DF208 killHi, 0x9DF228 lvlLo, 0x9DF248 lvlHi | 0x72A620 | C | i37#2
- i37: debrief inputs: kills hero+0x1B0 (++ per kill in 0x7C6240), +0x1BB killer's leader, +0x1B9 victim's leader; enemy total = sum of nation +0x10 over nations hostile (relation +3 < 2 or no record) to the hero's nation (table 0xA57F80); header = upper-cased hero name; side row shows the done count and only when side goals exist; no rewards on this page | 0x72A620 | C (S dead units) | i37#2
- i37: objectives page 0x732C70 rows: type 1-3 headers fancybar (103,220+40i) OBJMENU 17-19; 4/5/6 box_p/box_c/box_f + box_bg at (31,217+40i); hover panel REWARDS: (616,496), goldbar (616,522), reward_b (602,y) y=530 then 582, goldicon (614,y+4), expicon (606,y+10), amount (742,y+10) plain or OBJMENU 40 when rewarded (rec+0x19); record 0xA5929B+idx*0x1A gold +0x11, xp +0x15 | 0x732C70 | C | i37#3
- i37: icon_f/icon_e/icon_m are the commanders page (0x725870) row icons for types 4/5/6 (headers OBJMENU 22-24), not objective icons; CS_* tab art is drawn at the rect origin with DIAMOND marks on hover | 0x725870,0x722990 | C | i37#3
- i37: game over tick 0x6B7F20 = victory sequence, 50 ms; rings 720x96 0xCC, 840x112 0xB2, 960x128 0x99, 1080x144 0x7F; G50 ((W-600)/2,(H-80)/2) on bit 0x10; GGLOW at -20,-20; text full alpha from stage 1 (computed alpha unused); buttons at stage 4: +0 row 480 GAMEOVER 1 restart (mission 6: from autosave, hidden without it), +0x346 row 520 load menu, +0x68C row 560 quit 0x6E4C00(0); no dim rect | 0x6B7160,0x6B7D50 | C | i37#4
- i37: loading draw 0x756430 ramps: title/name t/1000*255; picture cover 255-t/2000*255; phase 4 bg+frame+caption t/1000*255; phase 5 bg cropped to ftol(progress/100*200+4) x 28, bar at 405+2p; phase 6 caption only 255-t/2000*255; phase 7 full-screen black t/500*255 rising; load kind 2 has no writer (dead) | 0x756430,0x75F180 | C (S dead) | i37#5
- i37: options slider 0x75FAB0/0x760050(x,y,steps): rect 464x52 (corrects 448x62: 0x1C0,0x3E are x,y); PAGE_OT/OV, aw_l (x+35,y+11), aw_r (x+390,y+11), drag (x+80,y+12)-(x+380,y+36), hl_bar (x+76,y+10) width ftol(v/(steps-1)*300+3) h 24, hl_mark at x+74+ftol(v*300/(steps-1)), y+8; table COMMELE2; choices are spinner 0x6B29B0 type 2 | 0x760050,0x760B70 | C | i37#6
- i37: options label draw 0x73E990: S_OT (MENU_B) at rect origin, text right-aligned at x2-40,y1+8 Goudy14(22) white, DIAMOND at (x2-35,y1+14) and (x2-textW-67,y1+14) when highlighted; title 0x73D2C0 box (bar.x,bar.y)-(+1024,+30) on the top LONGBAR, OPTMENU 34 / 35-38; bottom rows: input REMAP 212, DEFAULT 437, BACK 662 (150x30); remap CONFIRM 212, DEFAULT 437, CANCEL 662; game BACK 462 only | 0x73E990,0x73D2C0,0x7435E0 | C | i37#6
- i37: HUD hold button 0x6F9B60: drawn for every non-controlled strip hero (or mode 4) with HR_FRAME at (slotX-800+W, H-90), slotX {69,161,253,345,437,529,621,713}; HOLD_* when unit+0x2A5==0 && +0x2AA!=0 else RESUME*; click 0x5121C0(1) swaps task +0x2A5 with saved +0x2BE (25 bytes), cue 0x4E4520(0,...), cancels the order, recurses over the squad | 0x6F9B60,0x6FD670,0x5121C0 | C | i37#7
- i37: buy screen: only o_out (panel+76,536) is enabled, drawn and polled (Enter hotkey, Esc too) -> 0x6C3540 + 0x6C8D00(0); c_out (panel+103,536) is never enabled | 0x6C2120,0x6C4070,0x6C6550 | C | i37#8
- i37: save menu 0x74F230: +0x4AFB page, +0x4AFC row, +0x4AFD page no, +0x4B04 sub-state 0/1 delete/2 name; row click shows LOAD|SAVE, DELETE, CANCEL; double click loads on the load page; new save file 'joan'+unique; record +0x11A description, +0x19A mission, +0x19E autosave flag set 0 on every menu save; no autosave protection | 0x74F230 | C | i37#9
- i37: RTS 2-D layer 0x4450F0: cursor POINT* top-left at mouse, others centred (w/2,h/2), table RTSICON layer 1; attack family by first selected unit type id 1 INFATT, 2-4 HVYATT, 5-6 ARCATT, 7 unchanged, else INFATT; hover kinds 6 ASSTO_00, 7 ASSIGN01, 8 FOLLOW01; drag = 1 px outline white alpha 0xCC (DAT_00A33724), no fill; no read-out | 0x4450F0 | C | i37#10
- i37: in-game menu rows top-down IGAMEMNU 1,2,3,13,4,5,6,7 at y 114..590 pitch 68; slide delays 352..44 ms (bottom first), title to (292,110) | 0x6F3330,0x6F43E0 | C | i37#11.1
- i37: main menu 0x70ACB0: leaving rows chain at previous x <= -51.2 (0x9DEC90), v0 10, accel 12000; switch completes when the shared bottom row (y 528, widget 10) is at -512 (plus widget 9 on the way back); cheat: typing 'coronation' sets DAT_00A59A6C (sound OBJECTIVE_ADD), then 'S' starts mission 1 | 0x70A370,0x70ACB0 | C | i37#11.2
- i37: text formatter 0x5A4C30: %N,Md -> 0x5A2BF0(v,M): M default 1 = thousands commas, 2 = '$' prefix, 3 = '%' suffix, 4 = plain; negative as (n); %Nz non-zero only, %Nf float, %Ns string, %Np{a|b} a when 0 or 1 | 0x5A4C30,0x5A2BF0 | C | i37#11.4
- i37: strategic page (objective menu page 8) 0x736120: 16 entries, 10 rows, offset +0x219 0..6; row click opens an empty 611x468 generic popup and loads DES\strategic_<n>.txt (n 1..16) into +0x221; Esc 0x721A60(0) | 0x736120 | C (draw U) | i37#12
- i37: dialog portrait: record+0 = speaker unit type code (0x63CDC0), 0x639B40 maps it, JOAN_OF_ARC -> FLINF; shipped scripts never use the hero as add_dialog speaker (2 commented lines in S2L1_cut_scene_1.sce); MESSAGE orphans are F_JOAN1..3 (corrects i32 'joan1..3') | 0x63CDC0,0x639B40 | C | i37#13
- Correct FACTS 534: the victory screen shows one button (VICT 1); rows 530/570/610 are dead.
- Correct FACTS 615 / Go: z<L>b is a substitute hero tile, not a background fill; 0x716010 is the MINIINFO marker loop.
- Correct h5 4.1 (options): control widgets are 464x52 at (448, y); 448 and 62 are the initial x and y.
