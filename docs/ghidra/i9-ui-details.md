# i9 - UI details: fonts, minimap world size, XP/level, item icons, dialog box, cut-scene wipe

Scope: the six open UI questions left by h5/i2/i8. All addresses are VAs in `joan.exe`. Method: text dump (`dq.py`) for decompiles, plus a **capstone disassembly of the read-only exe** (no Ghidra project exists on this machine; the font handles live in ECX, which the decompiler hides). Helper scripts are in the session scratchpad only (not committed); the key technique is reproducible: for every `call` to a text thunk, take the last `mov ecx, 0xA5xxxx` before it and look the address up in the font registry of section 1.1.
Confidence tags: [C] read from code with constants resolved, [S] strong inference, [H] hypothesis, [U] unknown.

## Surprises (read first)
1. Every Go font constant marked [H] in `internal/ui` is wrong except `FontTarget`. HUD numbers are `verdana_12_regular_black_outline`, not `Goudy12(18) yellow`; dialog text is `Goudy14(22) white`, not `Goudy_bold_18`; F1 hero name is `Goudy_Bold_Gold_24`; message-log text is `Times_10`.
2. The HUD number at (242, H-23) is the **XP percentage of the current level "NN%"** (`ftol((xp-prev)/(next-prev)*100)`), not `xp/next`.
3. The HUD's two boxed counters are (A) the quick-use item **count** and (B) the hero **level**; "Items" in `PlayerStats` belongs to the *first* box, the *second* box is the level.
4. Typewriter rate = **40 chars/s** (dialog manager ctor `0x63C000` stores `0x42200000` at +2). Dialog panel is **892 x 105 at (104, H-105)**.
5. Minimap world size = `.wor` file `CreateGrid X:/Y:` times 2048 (S1L1: 8x8 -> 16384). Hero marker does **not** pulse (only `.map` markers with flag +0xA0 pulse).
6. Cut-scene wipe texture is `int8x6/cut_scene_texture.dds`, a **512 x 1024 DXT5 image** (so `texW = 512`, not 1024). `cut_scene_move` is the 15-key track in `Resource/cutscene.cm` (0..5200 ms).
7. There is no stat gain at level-up besides two point pools: `ATT_POINT` -> unit+0x12C ("available XP points") and `SKI_POINT` -> unit+0x12A ("available combo points"). Level table lives in `STD.SET` section `LEVEL` with 30 rows; the Go loader should double check rows 20..30 (see Q3).

---------------------------------------------------------------------------------------------------
## Q1. Font selection per interface

### 1.1 How fonts are chosen [C]
The text routines are `__thiscall` methods of a **font object**; ECX is the font. Font objects are 47 (corrected by i28: 30 grid + 17 `.fin`, not 62) fixed globals created once in `0x4D6FE0` (engine init) with
`0x623E90(this=object, name, a, b, c, firstChar, lastChar, 1, flag, 0)` (bitmap font, texture `int8x6\<name>.dds`) or `0x624810(this, name, 1, 0)` (file font `FONT\<name>`). The decompile shows `thunk_FUN_006255d0(x,y,...)` without the object. Registry (address -> name), taken from the `mov ecx, imm` before each registration call:

| object | name | object | name |
|---|---|---|---|
| 0xA48EC8 | font_verdana_10 | 0xA58AC0 | Goudy12(18) yellow |
| 0xA505C0 | font_verdana_10_bold | 0xA489C8 | Goudy12(18) black |
| 0xA5B9A8 | font_verdana_12 | 0xA50788 | Goudy12(18) inner emboss |
| 0xA53F28 | font_verdana_12_bold | 0xA56DA0 | Goudy12(18) target unit |
| 0xA507C8 | verdana_10_regular | 0xA5D3C8 | Goudy12 Bold Black |
| **0xA50048** | **verdana_12_regular_black_outline** | 0xA46060 | Goudy18(27) white |
| 0xA52888 | font_perrygothic_10_gold | **0xA51608** | **Goudy14(22) white** |
| 0xA47D18 | font_verdana_10_gold | 0xA5CDC0 | verdana12_reg_outline |
| 0xA52848 | verdana_12_gold_black_outline | 0xA48F70 / 0xA506A0 | Celtic 10pt English / French |
| 0xA460E8 | 24pt large text | 0xA48A68 | Celtic 18pt Black |
| 0xA56AD8 / 0xA40420 | 18pt attribute numbers out / over | 0xA596D8 / 0xA52808 | Verdana 12 English / french |
| 0xA5CD20 / 0xA55A48 | 18pt dark numbers / light numbers | 0xA5D140 | testfont |
| 0xA56DE0 / 0xA57F40 | 24pt large numbers gold / light | | |
| 0xA48D08 | Goudy_bold_24 | 0xA48D48 | Goudy_bold_18 |
| 0xA56F60 | Goudy_Bold_Gold_24 | 0xA4D518 | Goudy_bold_10 |
| 0xA47DC8 | Goudy_bold_20 | 0xA56FF0 | Times_10 |
| 0xA59738 | Goudy_10 | 0xA4D558 | Goudy_bold_48 |
| 0xA48FB0 / 0xA47CD8 | Goudy_18 / Goudy_20 | 0xA47D88 | goudy_bold_14 |
| 0xA4D4D8 / 0xA56E30 / 0xA56E70 | goudy_bold_italic_12 / 18 / 24 | 0xA48C80 / 0xA45F48 | goudy_12 / goudy_italic_12 |
| 0xA52768 | dauphin_14_bold | | |

Bitmap font registration args (name, a, b, c, first, last, 1, flag, 0): e.g. verdana_12_regular_black_outline (0xE,0xE,0x22,0x21,0x7E), verdana_12_gold_black_outline (0xE,0xE,0x22,0x21,0x7E), Goudy12(18) * (0x11,0x11,0xE,0x21,0xFF), Goudy14(22)/Goudy18(27) white (0x1A,0x1A,0x12,0x21,0xFF), 18pt numbers (0x17,0x17,0x19,0x22,0x39 = chars '"'..'9'), 24pt numbers (0x1F,0x1F,0x19,0x21,0x39).

### 1.2 Draw primitives (what the other args mean) [C]
- `0x6255D0` TEXT `(x, y, layer, str, colourRGBA, maxX(-1), upper(0/1), q1,q2,q3 (0), scaleX(1.0), scaleY(1.0))`: left aligned, y = top of the line. Glyph quad advance = `round(glyph.advance(rec+10)*scale) + round(font+0x38*scale)`; space = `font+0x36`; tab = 8 spaces; unknown glyph = `font+0x36`. Truncates with "..." when `maxX` is hit. `upper=1` upper-cases (`0x58E380`).
- `0x626080` NUM: right-aligned **at x** (`x - width + 1`), otherwise as TEXT.
- `0x626130` BOX (x1,y1,x2,y2,layer,str,colour,...): text **centred both ways** in the rect: `x = x1 + ((x2-x1+1) - w)/2` (clamped >= x1 and >= 0), `y = y1 + ((y2-y1+1) - round(font.h(+0x34)*scale))/2`.
- `0x626E00` BOX2 / `0x626320` WRAP: multi-line word wrap boxes (`0x626E00` centres, `0x626320` is left aligned with 4 colour/alpha args).
- `0x6253F0(n, scale)` LINEH(font, spacing): block height of `n` lines `= round(font.h*scale)*n + round(spacing*scale)*(n-1)`. Spacing argument: 2 (log), 4 (dialog).
- `0x624F00` measure(str, maxChars(-1), wrapWidth, upper, scale).
- There is **no shadow/outline parameter**: shadows/outlines are baked into the font sheet (`..._black_outline`, `Goudy12 Bold Black`). The colour argument is a vertex tint multiplied with the sheet: `Goudy14(22) white` + colour (0,0,0,0xBB) yields dark text; colour (255,255,255,255) = untinted. Alignment is decided by the primitive (TEXT left, NUM right, BOX centred, WRAP left).

### 1.3 Per interface (font object, call site, geometry) [C unless noted]
| interface | element | font | primitive / geometry |
|---|---|---|---|
| HUD `0x6F9B60` | HP "cur/max" | **verdana_12_regular_black_outline** (0xA50048), white | NUM right edge x=242 (0xF2), y=H-0x3D (`6FABAC`) |
| | EP "cur/max" | same | NUM x=242, y=H-0x2D (`6FADCD`) |
| | **XP "NN%"** (not xp/next) | same | NUM x=242, y=H-0x17 (`6FAD1E`) |
| | quick-use item count (box A) | same | BOX (0x68,H-0x18)-(0x7B,H-0xD) (`6FAE50`/`6FAEA9`); text = `4E1360(item.+2)` of `0x497580(equip(unit+0x1C1))`, "0" (string 0x9CFCF8) when none |
| | **hero level (box B)** | **verdana_12_gold_black_outline** (0xA52848) | BOX (0x69,H-0x38)-(0x7B,H-0x2D) (`6FAF13`), text `4E1360(unit+0x124)` |
| | hero-slot squad count (tbl6E4 box) | verdana_12_gold_black_outline | BOX (`6FCA5E`) |
| | mission-8 counter | Goudy12 Bold Black (0xA5D3C8) | TEXT (823,220) layer 9 (`0x6F9A60`, `6F9B18`) |
| Target panel (in `0x6F9B60`) | unit/building name | **Goudy12(18) target unit** (0xA56DA0) | TEXT (8,130) layer 9 (`6FA159`) |
| F1 card `0x6F6280` | hero name | **Goudy_Bold_Gold_24** (0xA56F60) | measure+BOX2 in (0x24,0x1F)-(0x108,0x66) |
| | level number | Goudy_Bold_Gold_24 | BOX (0x1A,0x7B)-(0x44,0xAD) |
| | Experience (264,122), Next Level (264,143) | **18pt dark numbers** | NUM, x=0x108 |
| | gold (264,210) | **24pt large numbers gold** | NUM |
| | HP/EP/STR/DEF/DEX/LDS values | **18pt attribute numbers out** (hover row: **... over**) | NUM x=262-ish, y per `cardValueY` |
| | troop boxes (216..283, y 418/446/474/501) | 18pt dark numbers | BOX |
| | available XP points (264,540), combo points (264,560) | **18pt light numbers** | NUM |
| F1 tooltip `0x6B8DB0` | title / body | Goudy12(18) yellow / Goudy12(18) black | BOX2 (`6B9257` / `6B92C3`), LINEH spacing 2 |
| Inventory `0x6D6740` | stack counts | font_verdana_10_gold | TEXT layer 1 |
| Combo panel `0x6EF9E0` | skill rows, numbers | Goudy12(18) black (+ `Celtic 18pt Black` header) | TEXT x=0x160, y=0x6E+0x1C*i, layer 2 |
| Message log `0x6E22E0` | left/right header title | **Goudy_bold_18** | TEXT (124,160) / NUM right x=900,y=160 |
| | page numbers | **Goudy14(22) white**, colour (0,0,0,0xBB) | TEXT (164,652) / NUM right x=857 |
| | entry text | **Times_10** (file font) | WRAP layer 2 (`6E275D`) |
| Dialog `0x63B830` | speech text | **Goudy14(22) white** (0xA51608) | WRAP; colour white (255,255,255,alpha) if entry+0x335!=0, else red (255,0,0) |
| Mission brief `0x71D2D0` family | list rows (10) | Goudy_bold_18 | BOX (`71FF6F`..`7205EB`) |
| | frame titles | Goudy12 Bold Black / Goudy14(22) white | BOX (`71F812`..`71FBCA`) |
| | later pages | Goudy14(22) white (`722A9E`..) and Goudy12 Bold Black (`72594E`..), goudy_bold_italic_18 for numbers (`72AA42`..) | |
| Victory `0x6E6DC0` | heading | Goudy18(27) white | BOX2 (`6E7594`) |
| | result text | Goudy12(18) black | BOX (`6E8443`,`6E8640`,`6E8714`) |
| Workshop/barracks `0x6E8F40` | all | **Goudy14(22) white** | TEXT/WRAP/LINEH (`6EA5EE`..`6EE0EA`) |
| Load/save menu `0x74CB10`, `0x753250` | slot text | Goudy14(22) white | BOX (`753DEE`,`753F2C`,`754023`); Goudy12 Bold for details (`7537B5`) |
| Minimap `0x70E500` | no text of its own | | `font_verdana_10_bold` appears only in the objective-menu overlay |
| Popup `0x62A670` | | uses a font passed in (BOX2 with a pointer) | [U] caller-specific |

Colours are almost always `0x42A260(255,255,255,255)` / `0x5E9640(0xFFFFFFFF)` (white tint). Exceptions: (0,0,0,0xBB) message-log page text, (0xFF,0x33,0x33,0xFF) six calls in the combo panel (red = cannot upgrade / requirement not met [S]), (255,0,0,255) dialog choice lines, (0,0,0,0xFF) one workshop text, (255,255,255, 0xBF/0x7F) victory fades.

### Go verdict (Q1)
| Go constant | verdict | replace with |
|---|---|---|
| `FontHUDNumbers` "Goudy12(18) yellow" | WRONG | `verdana_12_regular_black_outline` (white) |
| `FontHUDSmall` "Goudy12 Bold Black" | WRONG for slot counts | `verdana_12_gold_black_outline` (Goudy12 Bold Black is the mission-8 counter) |
| `FontTarget` | RIGHT | |
| `FontCardName` Goudy_bold_18 | WRONG | `Goudy_Bold_Gold_24` |
| `FontCardLabel` Goudy_12 | no such text | labels are sprites; numbers use the 18pt/24pt bitmap numbers above |
| `FontCardNumber` | WRONG | per element above |
| `FontDialog` Goudy_bold_18 | WRONG | `Goudy14(22) white` |
| `FontLogTitle` Goudy_bold_24 | WRONG | `Goudy_bold_18` |
| `FontLogText` Goudy12(18) black | WRONG | `Times_10` |
| `FontLogPage` Goudy_12 | WRONG | `Goudy14(22) white` tinted (0,0,0,0xBB) |
| `lineGap = 0` in text.go | WRONG for wrapped boxes | spacing arg 2 (log, tooltip) / 4 (dialog) as in LINEH |

---------------------------------------------------------------------------------------------------
## Q2. Minimap world size, scale, rotation, markers

**ANSWER [C].**
- The "stage record" is the **world_array** record (`DAT_A45F08`, getter `0x420240(stageId)` -> `0x41B3F0`). Its `+0x54` / `+0x58` are **floats** written by `0x44E8C0` (world file loader, called from `0x41BF40` with the stage name): the loader opens `\MAP\<name>.WOR` (".WOR" at 0x9D8014), skips tokens, reads `CreateGrid { X:n; Y:m; }` and stores
  `rec+0x54 = (float)(X << 11)` (disasm `44EA80: shl 5; shl 6; fild; fstp [rec+0x54]`, X read first, at `[ebp-0x448]`) and `rec+0x58 = (float)(Y << 11)`; also `+0x48=0`, `+0x4C=0`, `+0x50=-5000.0 (0xC59C4000)`, `+0x5C=+5000.0 (0x459C4000)`. Units = world units (same as unit positions). Shipped values (`map/scenarioN/*w.wor`): S1 8x8 -> 16384 x 16384; S2 16x8 -> 32768 x 16384; S3 8x16; S4 16x16; S5 16x40 -> 32768 x 81920; S6 48x24 -> 98304 x 49152; S7 32x16.
- `0x71B6A0` (minires.cpp) parses the INTERFAC tile table (name column, 8 chars; the `code` column is ignored): `level = digit after last 'z'`, `row = 2 digits after last 'r'`, `col = 2 digits after last 'c'`; names `z<L>b` mark the border/overview image (flag +0x1F=1) and `TITLE/OBJ01/OBJ02` are skipped. It keeps the max row/col per zoom level: `+0x19 maxRow0, +0x1B maxCol0, +0x1D maxRow1, +0x1F maxCol1` and computes (disasm `71BA9F..71BB2E`, `__ftol` = truncate, `idiv` = signed truncating integer division):
  `+0x21 = ftol(rec.+0x54)/maxCol0` (ex, zoom 0), `+0x25 = ftol(rec.+0x58)/maxRow0` (ey), `+0x29 = ftol(rec.+0x54)/maxCol1`, `+0x2D = ftol(rec.+0x58)/maxRow1`.
  So the window is **one image tile** of world: e.g. S1L1 (z0 1x1, z1 2x2): zoom 0 ex=ey=16384, zoom 1 ex=ey=8192; S5L1 z0 is 2 cols x 5 rows -> 16384 x 16384 per tile. Tile rect (for the blit) `x0 = ex*(c-1)`, `y0 = ey*(maxRow-(r-1))`, right/bottom = `ex*c-1`, `ey*(maxRow-r)-1` clamped >= 0.
  [S]: the code ignores the `code` column, so the table handed to the loader must already be the per-stage one (MINIINFO rows are grouped per stage code); verify by tile counts.
- `0x714040` (per frame): `view.x0 = round(hx - ex/2)`, `view.yTop = round(hy + ey/2)`, where `/2` is the float constant 2.0 (`_DAT_009CF794`) and round = `0x590740` (half away from zero); `zoom` = obj+0xF (0 or 1).
- Marker -> panel as in i2 1.5 (unchanged). Panel 199 x 199 at (W-211,10); clip (W-211..W-11, 10..210).
- **Rotation sign** (`obj+0x2B`, mod 4, switch in `0x70FBE0`/`0x716010`): with `lx = 199*(x-x0)/ex`, `ly = 199*(yTop-y)/ey` (ly grows to the south)
  - r=0: sx=L+lx, sy=10+ly (north up, east right)
  - r=1: sx=L+ly, sy=210-lx: **east points up, north points left** (map rotated 90 deg counter-clockwise)
  - r=2: sx=W-11-lx, sy=210-ly (180 deg)
  - r=3: sx=L+199.5-ly, sy=10+lx: **east points down, north points right** (90 deg clockwise) (`L = W-211`)
  Constants: 10.0 (`009CFC20`), 200.0 (`009CFCA0`), 210.0 (`009DEDDC`), 199.5 (`009DEDD8`).
- **Hero marker** (`0x70FBE0`): sprite `"!"+abbr+"_H"` (hero with `unit+0x2A5==0 && unit+0x2AA!=0`, i.e. alive mounted/healthy) else `"!"+abbr+"_M"` (MAPICON sprite, abbreviations joan, metz, alen, lahi, bast, flav, char, rich, capt, siege, enemy), drawn with sprite `"!outbox"` as a frame, layer 9, only if the 8-px circle is fully inside the clip; **no pulse**. Pulsing (triangle alpha, 1 s period, `phase=(phase+dt*512/1000)%512`, alpha per i2 1.5) applies only to `.map` icon records with flag `+0xA0`, drawn by `0x716010(1)`. Enemy/other units: `"ATTACK_"+id` sprite via `0x718140` or a coloured dot (`0x632A70`) when not in range. (Corrected by i30d and again 2026-12-13: `0x70FBE0` is the marker routine for all units and runs in every mode; only the model-visibility call `0x7190B0` before it is RTS-only, `DAT_00A5B9F8 == 4 || minimap+0x2E == 4` (disasm 0x70E604-0x70E614 skips just the call at 0x70E61D). Every marker is suppressed when its fog-mask cell is 0.)

**CONFIDENCE:** C for +0x54/+0x58 meaning, formulas, rotation; S for per-stage table filtering.

**Go spec.** `minimap.NewView(hx,hy,ex,ey)`: `ex = int(worldX)/maxCol[zoom]` (integer division, truncation), `ey = int(worldY)/maxRow[zoom]`, `worldX = float32(gridX<<11)` from the `.wor` `CreateGrid`. Keep `View`/`Place` as is (already match). Drop the "[H] static icon rotation omitted" for hero marker: no rotation for `!joan_H/_M` sprites, they are upright.

---------------------------------------------------------------------------------------------------
## Q3. XP, levels, level-up, points

**ANSWER [C].**
- **Level table** = `STD.SET` table `LEVEL` (columns LEVEL 2 chars, EXPERIENCE 9, ATT_POINT 2, SKI_POINT 2; DBF-like records of 16 bytes incl. a 1-byte flag), loaded by `0x4A4CA0` into 7-byte records `{i8 level, i32 exp, i8 att, i8 ski}`, global object `0xA5D868`, lookup `0x4A4E60(level)` (linear scan on byte 0). 30 rows, cap **30** (`0x1E`). Raw text: `20  110888010 2` is level 20, exp **1108880**, att 10, ski 2 (the 9-char exp field runs into the att column in a naive split; verify the Go parser reads fixed widths 2/9/2/2 from the record start). Rows (level, exp, att, ski):
  1 1000 5 1; 2 3200 5 1; 3 5800 5 1; 4 10400 6 1; 5 17800 6 1; 6 28500 6 1; 7 45600 6 1; 8 73000 7 1; 9 109600 7 1; 10 161070 7 1; 11 209470 7 1; 12 272260 8 1; 13 326830 8 1; 14 392170 8 1; 15 485870 8 1; 16 573300 9 2; 17 676600 9 2; 18 784870 9 2; 19 910440 9 2; 20 1108880 10 2; 21 1347470 10 2; 22 1536160 10 2; 23 1735850 10 2; 24 1961480 11 2; 25 2306660 11 2; 26 2583550 11 2; 27 2893510 11 2; 28 3240780 12 2; 29 3629740 12 2; 30 4065260 12 2.
  (Field widths confirmed from the loader: `strncpy(2)`, `(+2, 9)`, `(+11, 2)`, `(+13, 2)`.)
- **Meaning**: `rec(L).exp` is the XP at which a level-L hero advances to L+1 (cumulative XP). Level-up (`0x522C40`, called after every XP add): `if xp < rec(level).exp or rec(level+1)==nil: return`; loop: `level++`, flag +0x130=1, timestamp, `unit+0x12C (points) += rec(oldLevel).att` and `unit+0x12A += rec(oldLevel).ski` (shorts), repeat while `xp >= rec(newLevel).exp`. Level 30 never advances (rec(31) = nil); XP keeps accumulating. Afterwards max HP/EP are recomputed (`0x523320`/`0x523700`), the "LEVELUP" message is posted for the player hero (`0x494810("LEVELUP",...)`), a "flash.txt" particle plays, and troop buffs refresh (RTS).
- **XP add** `0x5229A0(unit, amount, propagate, ...)`: skipped in game-type 2 or for a unit whose type has `+2 == 8`; `unit+0x126 (i32 xp) += amount`; for the controlled hero also `0x6FE520(amount)` (floating +XP number) and, if control mode != 4, command points `0xA5B9F0 += amount` capped at `MAX_COM` (2000, GAMEPLAY.RES, same file as `DAT_A3CC64`); "EXPUP" message; propagates to the leader's team when called with the flag.
- **HUD bar fill** (`0x6F9B60`): `w = PLVLBAR.width * (xp - prev) / (next - prev)` integer division, `prev = level==1 ? 0 : rec(level-1).exp`, `next = rec(level).exp`, drawn as PLVLBAR cropped to `w` x full height at (141, H-0x14); not drawn at level 30. HP/EP bars: `PHPBAR.w * hp / maxHP` (141,H-0x3A), `PEPBAR.w * ep / maxEP` (141,H-0x2A), integer division.
  HUD labels: HP `"%s/%s"` (`0x58FCA0(n,1)` = decimal with thousand commas) right-aligned at x=242; level-bar label `ftol(float(xp-prev)/float(next-prev)*100.0)` formatted with mode 3 (digits + '%'), hidden at level 30 (only the HP/EP labels). F1 card EXPBAR (74,168) uses the same formula; "Next Level" shows `rec(level).exp` or UNITATT 21 "MAX" at 30.
- **Stat gains**: none automatic. Spending (F1 `ADD` widgets, `0x50D640(unit, attr, refund)`): each point consumes 1 of `unit+0x12C`; Strength(+0x155) += STR_PER (1) and maxHP += STR_PER*STR_HP (0); Dexterity(+0x157) += DEX_PER (1); Defense(+0x159) += DEF_PER (1) and maxHP += DEF_PER*DEF_HP (0); Leadership(+0x15B) += LDS_PER (1); HP (case 6) maxHP += HP_PER (4 in shipped GAMEPLAY.RES, comment says 20); EP (case 7) maxEP += EP_PER (3). (GAMEPLAY.RES constants STR_PER 1, DEF_PER 1, DEX_PER 1, LDS_PER 1, HP_PER 4, EP_PER 3, STR_HP 0, DEF_HP 0, MAX_COM 2000.) Combo points (+0x12A) are spent in the combo panel (Q4).
- **Command points display**: `0xA5B9F0` has **no UI reader** (xrefs: profile load/store `0x41C810`/`0x720CA0`, `0x456960` max refill, add-XP); nothing draws it. "Available XP points / Available Combo Points" on the F1 card (unit+0x12C / +0x12A, NUM at (264,540)/(264,560), font 18pt light numbers) are the visible counters.

**CONFIDENCE:** C (table loader, level-up loop, bar formula, spending offsets); the meaning of `+0x12C` (att) vs `+0x12A` (ski) is C by the F1 card rows in i2 3.1.

**Go spec.**
```go
// rec(L).Exp = cumulative XP needed to leave level L.
func LevelUp(u *Unit, tbl []LevelRow) {
  for u.Level < 30 && u.XP >= tbl[u.Level-1].Exp {      // rec(level).exp; level 30 stops (rec(31) nil)
     r := tbl[u.Level-1]; u.Level++
     u.AttPoints += r.Att; u.SkiPoints += r.Ski          // +0x12C, +0x12A
  }
  // then recompute maxHP/maxEP, post LEVELUP
}
func BarW(spriteW, xp, level int) int { prev := 0; if level>1 { prev = tbl[level-2].Exp }; return spriteW*(xp-prev)/(tbl[level-1].Exp-prev) }
func XPPercent(xp, level int) int { prev...; return int(float32(xp-prev)/float32(next-prev)*100) } // label "NN%"
```
Go today: `hud.go` draws `xp/next` text at (0xF2,H-0x17): replace with the percent label and fix `XPNext = rec(level).Exp`.

---------------------------------------------------------------------------------------------------
## Q4. Item icons, tooltips, combo panel

**ANSWER.**
- **Icon rule [C/S]**: the inventory draws `sprite = itemRecord+0x10` (string read by the item loader `0x4A0160` as the **`Code` field** of `item\item.res`, e.g. `fd_bread_L`, `Gryphon`, `ALENCON_ARMOR_LV1`, `Joan_sword_Lv1`); the image is `int8x6\item\<Code>.dds` (case-insensitive; 323 files) and the **hovered variant is `<Code>#M.dds`** (corrected by i29: the held item is drawn with the plain icon) (also `.tga` duplicates). `Saint-Catherine-de-Fierbois` is drawn as `JOAN_SWORD_LV10`+suffix (i2). Cell size 40 px; icon size = item `Width`/`Height` cells (item.res `Width`,`Height`) x 40. Slots/geometry: i2 3.2 (unchanged, [C]). Note: these are **not** INTERFAC.SET sprites (INVENT has only INVENTBG, PANEL...); they are whole DDS files in `int8x6\item\`.
- **Tooltip text [C]**: `0x6B8DB0(mouseX, mouseY, title, body, flag)`; title = item record `+0x14` (string: the item.res `Name`), body = `+0x20` (string from the `Description` field; `item_des\<Code>.txt` files hold long descriptions for 81 items). When body exists the text is expanded with a value array `[weaponValue(0x4A41C0), AdditionalEffect values..., requirement thresholds ...]` through `0x5A4C30` (positional `%1..` substitution) and for item classes 7/0x10/0x13/type 0x23 an extra "\n\n"+requirement paragraph is appended (`DAT_009DE168` = 0x0A0A). Level text `INVENT 1` "Lv%1d", hints `INVENT 12..15`. Tooltip fonts in Q1.
- **Combo panel `0x6EF9E0` [C structure, S labels]**: it is the **learned-skill list**, not combos typed by the player: up to 10 rows (scrollable via +0x44E0/+0x44E2/+0x44E4) of the global skill table `0x531360` (`0x5313A0(slot)` -> `{skillType i16, ..., level i16 at +6}`); each row at y = 0x6E + 0x1C*i draws at x=0x160 the skill name (`0x50D240(type)+0x25` string) in Goudy12(18) black, then for weapon-class skills types 0xB..0xE an " (" + detail "...)" (the bound key names in red, corrected by i29; not damage/energy multipliers), the level at x=0x269.. (BOX (0x269,y)-(0x2E4,y+0x16)), the scroll bar `SRBAR` at (0x2E8,0x69), panel `PANEL` (0x144,8), heading sprite (0x158,0x20). The hovered row shows an add button at (0x2B7, 0x6C+0x1C*i) when `skill.level < 10` and `unit+0x12A (combo points) != 0`; clicking spends one point. Second list (y = 0x1D6 + 0x28*i) = the learnable-skill list with LEARN buttons and costs at x=0x2C2 (corrected by i29; was read as equipped-item stats). Source data: the `SKILL`-style tables in STD.SET (skill name table of `0x50D240`).

**CONFIDENCE:** C for icon rule (loader field + file listing), tooltip fields; S for combo-panel semantics.

**Go spec.** icon path `int8x6/item/` + Code + `.dds` (hovered: `#M`, corrected by i29), fall back to nothing when missing; tooltip title = Name, body = Description with positional values; combo panel = list of learned skills with level and `+` when combo points remain.

---------------------------------------------------------------------------------------------------
## Q5. Dialog box geometry, typewriter, portrait name, boxed counters

**ANSWER [C].**
- Dialog manager global `0xA51298` (ctor `0x63C000`): panel origin **x = 0x68 = 104, y = H-0x69 = H-105**, size **0x37C x 0x69 = 892 x 105** (fields +0x35D,+0x35F,+0x361,+0x363, "visible" byte +6 = 0), **typewriter rate float at +2 = `0x42200000` = 40.0 chars/s**.
- Layout `0x63DA60`: each entry's text rect = offset (+0x328,+0x32A) = **(15, 30)** inside the panel, width `+0x32C = panelW - 15 - 29 = 848`, height `+0x32E = LINEH(nLines of wrapped text, spacing 4)`; entries stack with `+4` px gaps. Grow loop: while the total height `> panelH - 0x20`: if `panelW < W-100` widen panel and entries by 10 (and every choice child), else move the panel up 10 and add 10 to its height.
- Draw `0x63B830(x=panel.x, y=panel.y, rate, flags)` (called from `0x63C8A0` for every non-free entry when flags&4): while `DAT_A5D38F==2` and panel alpha (`DAT_A5D38B`) `== 255.0`: unvoiced text progress `+0x330 += DAT_A500B6(real dt ms) * 40.0 / 1000` ; entry finishes when `ftol(progress) >= strlen` (`+0x334=1`); voiced entries finish with the voice. Shown prefix = first `ftol(progress)` characters (`0x626320` receives the substring/limit). Speaker portrait: sprites `ICON_1`, `ICON_2` (frame/background) then the speaker sprite named in the entry (+0x337) at **(0x1C, 0x2B1) = (28, 689) absolute, layer 5**, skipped when the name is "!NONE". Text: `0x626320(x = panel.x + 15, y = panel.y + 30, x2 = panel.x + 15 - 1 + 848, y2 = y1 - 1 + height, layer = 5, str, colour white (alpha from fade), spacing 4,...)` in font Goudy14(22) white. A blinking "next" marker `0x63CC80`: frame index cycles 1..3 every 500 ms (string "dot"+index, `_p` when hovered, `_` otherwise).
- **Portrait name rule** (`0x639B40`, picks the MESSAGE-table sprite from the speaker's unit-type name, compared case-insensitively with `FUN_007C07B0` = stricmp; the key is the unit resource name `unitRes+4`): ALENCON -> `ALENCON1/2/3` by the armour item of the main character (`ALENCON_ARMOR_LV1/2/3` equipped -> 1/2/3, default 1); LAHIRE -> `LAHIRE1/2/3` (`LAHIRE_ARMOR_LV1..3`); JEAN_DE_METZ and JEAN_DE_METZ_2 -> `METZ1/2/3` (`JEAN_ARMOR_LV1..3`); ORLEAN -> `BASTARD`; FLAVY/BEGLEY -> `FLAVY`; BEDFORD -> `BEDFORD`; ARTHUR_DE_RICHEMONT -> `RICHEMON`; CHARLIE7 -> `CHARLES`; DUNOIS/DLLLIER -> `FHINFCAP`; LORD_SCALES -> `SCALES`; JOHN_FASTOLF -> `FASTOLF`; LORD_TALBOT -> `TALBOT`; WILLIAM_GLASDALE -> `GLASDALE`; PRIEST_01 -> `C_PRIEST`; POTION_SHOPKEEPER(_2) -> `SHOPPE`; WEAPON_SHOPKEEPER(_2) -> `BLACKSM`; william_de_la_pole -> `WILLIAM`; ALEXANDER -> `ALEXDLP`; John_de_la_pole -> `JOHNDLP`; MATTHEWGOUGH/MARTINGOUGH -> `GOUGH`; Perrinet -> `GRESSART`; Philip_the_good -> `phillp`; WANDOMME/HUDLEG -> `WANDOMME`; CITIZEN_01(_2),PRISONER_01,COUNCIL_01 -> `CITI1`; CITIZEN_02B -> `CITI1A`; CITIZEN_02A -> `CITI2B`; CITIZEN_03 -> `CITI3A`; CITIZEN_04A -> `CITI4`; CITIZEN_04B -> `CITI4B`; ENGLISH_*: POLEMAN_CAPTAIN `EPOLECAP`, LIGHT_INFANTRY_CAPTAIN `ELINFCAP`, LIGHT_INFANTRY/SPY `ELINF`, HEAVY_INFANTRY_CAPTAIN `EHINFCAP`, MACEMAN_CAPTAIN `EMACECAP`, MACEMAN `EMACE`, ARCHER_CAPTAIN/EX_ARCHER_CAPTAIN `EARCCAP`; BUR_LIGHTINFANTRY `BLINF`, BUR_LIGHTINFANTRY_CAPTAIN/BUR_ARCHER_CAPTAIN `BLINFC`; FRENCH_*: ARCHER_CAPTAIN `F_ARCCAP`, CROSSBOW_MAN_CAPTAIN `FCROSSC`, HEAVY_INFANTRY_CAPTAIN `FHINFCAP`, LIGHT_INFANTRY_CAPTAIN `FLINFCAP`, POLEMAN_CAPTAIN `FPOLECAP`, ARCHER `F_ARCH`, CROSSBOW_MAN `FCROSS`, HEAVY_INFANTRY `FHINF`, LIGHT_INFANTRY `FLINF` (also the tail default), POLEMAN `FPOLE`, MACEMAN_CAPTAIN `FMACECAP`, MACEMAN `FMACE`; MER_LIGHT_INFANTRY `mltinf`, ..._CAPTAIN `mltinfc`, MER_POLEMAN `mpole`, ..._CAPTAIN `mpolecap`. Joan of Arc is **not** in the list: her entry keeps the zero-filled name (no speaker sprite beyond ICON_1/ICON_2) [S]. The unit-type name is the `+4` string of the type record (`0x42D0A0(unit+0x3B)`).
- **The two boxed HUD counters** (bottom-left panel, layer 9): A = quick-use item count at (104..123, H-24..H-13), B = hero level at (105..123, H-56..H-45), see Q1. Go's `Items` field is box A; box B is the level.

**CONFIDENCE:** C for geometry, rate, layout loop, portrait rule; S for Joan's missing entry and "dot" marker details.

**Go spec.** `Dialog{X:104, Y:H-105, W:892, H:105}`; text rect `(X+15, Y+30)` width 848, wrap with `Goudy14(22) white`, spacing 4; typewriter `shown = int(progressMs*40/1000)` using **real** (unscaled) ms; portrait at (28,689) layer 5; entries finish at `shown >= len(text)`.

---------------------------------------------------------------------------------------------------
## Q6. Cut-scene wipe and `cut_scene_move`

**ANSWER.**
- The wipe image is the named texture **`cut_scene_texture`** = `int8x6/cut_scene_texture.dds` (loaded with `0x6099C0("cut_scene_texture",1,0)`). Header read from the shipped file: **width 512, height 1024, DXT5** (524416 bytes). The draw `0x6CA230` uses `*(tex+0x3C)` as the width and `*(tex+0x40)` as the height (`src = (0,0)-(w-1,h-1)`, destination x from `+0x34`, stretched vertically to `H-1`; to the right of the sprite a black fill `0xFF000000` (0,...,W-1,H-1) at layer 10), so **`texW = 512`** [S: that `+0x3C` is the width of the loaded DDS is inferred from its use, not from the texture ctor]. With i8's formula: `step = uint32((512 + 1024) * dt) / 1500`, closing wipe goes from +1024 to -512 in `1536*dt/1500` ms ~ 1.5 s; state 7 = full-screen black quad (0,0,W-1,H-1) alpha 255 layer 10; `+0x3E` toggles the horizontal flip flag (`-(flag!=0) & 2` argument).
  A plain black quad is **not** what the original draws: it draws the soft-edged 512-wide gradient sprite sweeping across, followed by solid black. If the Go port keeps a quad, use the sweep with a 512 px soft edge.
- Also in `0x6CA230` (every state): two letterbox bars `0..ftol(x)-1` and `H-ftol(x)..H-1` with colour alpha = `local_10` (cinematic bars; the height is an x87 value hidden by the decompile) [U: bar height formula].
- **`cut_scene_move`** (used by `0x6CB9E0`/`0x6CAD50` via `0x429C70("cut_scene_move")`) is a camera track in `Resource/cutscene.cm` (15 points; `cut_scene_play` is the live copy, also 15). Key times (ms): **0, 500, 800, 1200, 1600, 1800, 2200, 2600, 3000, 3400, 3600, 4000, 4400, 4700, 5200**; per-key (h_dir 0 everywhere) v_dir / cam_dist: 25/200, 25/400, 30/550, 40/700, 45/700, 45/800, 45/800, 45/800, 40/800, 45/800, 45/700, 40/700, 30/550, 25/400, 25/200 (x,y,z all 0 = offsets added to the hero/target position). The function copies the template's times (`+0x9E + k*0x2C`) and z/distance offsets into the playing track, then rewrites position, heading (h_dir/v_dir/rot via `0x6CDF70` interpolation over k/4 steps for keys 5..9 and over the tail), and the last key's dist/v from the call arguments. Total duration 5.2 s; `0x428AA0()` goes false when the track ends.
  (`cut_scene_play`: times 0,200,300,...,1500 are placeholders overwritten with the template times.)

**CONFIDENCE:** C for times and texture file; S for `texW` (width field identity); U for the letterbox bar height.

**Go spec.** `texW = 512` in the wipe step; read `cut_scene_move` times from `cutscene.cm` (do not hard-code), 15 keys, 5200 ms.

---------------------------------------------------------------------------------------------------
## Appendix: Go [H]/[?] constants checklist
Right: `FontTarget`, hero-slot x tables, card geometry (`cardRowY`, `cardValueY`, `cardKillY`), `MaxLevel = 30`, minimap `Place` formulas, message-log coordinates (124,160)/(900,160)/(164,652)/(857,652).
Wrong or incomplete: all fonts listed in Q1; `PlayerStats.XP/XPNext` text (percent label); `PlayerStats.Items` (is box A, add `Level` box B); dialog geometry (720 wide, 24 inset, 48 gap -> 892x105 at (104,H-105), text inset (15,30), width 848); dialog timing (use 40 cps); `lineGap`; minimap `ex/ey` parameters (now derivable); cut-scene `texW` (512); item icon source (`int8x6/item/<Code>.dds`).
Still open: popup window font (caller-specific), exact letterbox bar height, Joan's dialog portrait, whether the per-stage MINIINFO table is pre-filtered by stage code, the red (0xFF,0x33,0x33) combo-panel colour meaning.
