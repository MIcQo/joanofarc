# i28 - UI font / colour audit (original joan.exe vs Go port)

Scope: why the Go port draws text in red where the original does not; the complete font registry of `0x4D6FE0` with the real colour of every sheet; the font and tint of every text call per interface; the Go draws that differ.

Method: text dump (`dq.py`) for decompiles; one linear disassembly of a private copy of the exe (`objdump -d`, kept in the session scratchpad) to recover the font object in ECX (`mov ecx, 0xA4xxxx/0xA5xxxx` before each call, thunks followed) for every text call; the shipped `int8x6\*.dds` font sheets parsed read-only (header + pixel histogram). Colour of a call = the nearest preceding `0x42A260(r,g,b,a)` / `0x5E9640(0xAARRGGBB)` in the decompile.

## Summary (surprises first)

1. **The red text is a DDS decoding bug in Go, not a wrong font or a wrong condition.** 44 of the 47 registered font sheets (48 files in `int8x6\`, all of them fonts, nothing else in the game) are 16-bit `A4R4G4B4` files whose header carries a **malformed red mask**: `R=0xF000, G=0x00F0, B=0x000F, A=0xF000` (red mask equals the alpha mask; it should be `0x0F00`). `internal/format/image/dds.go` trusts the masks (`convertUncompressedDDS` -> `extractChannel(px, rMask)`), so **red = the alpha nibble**: every opaque pixel gets R=255. Black glyphs/outlines become pure red, brown/gold become red-orange, grey becomes pink, and white fonts get cyan anti-aliasing fringes. The original never reads the RGB masks for this case.
2. No font object in the original is "red" as a whole. Only two sheets contain real red pixels: `Celtic 10pt English` (black outline, red `F00` fill; the goal/kill counter) and `Verdana 12 English` (unused). Red *tints* exist in exactly two places: dialog text `(255,0,0,255)` when `entry+0x335 == 0`, and `(0xFF,0x33,0x33)` on the key names of the combo panel, where it is multiplied into a black sheet (so it is not visibly red, [S]).
3. The registry has **47** font objects (30 grid + 17 `.fin`), not 62 as i9 §1.1 says (conflict noted; the 47 `mov ecx, imm` / call pairs of `0x4D6FE0` are listed below).
4. Independent of the decode bug, several Go `[H]` screen fonts are wrong (letter, game over / victory sentence and buttons, debrief labels, objective rows, quit text, save info panel, options number). They are listed in the final table; none of them is the cause of red.

---

## Q1. Cause of the red text

**ANSWER.** `internal/format/image/dds.go:57-60,182-212` decodes uncompressed DDS by the header bit masks. The font sheets declare `flags=0x41 (RGB|ALPHAPIXELS), bitCount=16, R=0xF000, G=0xF0, B=0xF, A=0xF000`. With those masks Go computes `R = alpha`, `G`, `B` correct. The original loads the same files as `D3DFMT_A4R4G4B4` (R = bits 8..11) because its DDS reader classifies the format from `flags`, `bitCount` and **the alpha mask only**.

**CONFIDENCE.** [C] for the file headers, the Go behaviour and the original classifier; [S] that every `.dds` goes through that classifier (it is the only function in the image that tests the `"DDS "` magic).

**EVIDENCE.**
- Original: statically linked D3DX8 DDS reader `0x788229` (only `0x20534444` compare in the dump; called from `0x78856C`). `param_2` is the file as `int*`: `[0x14]` = pixel-format flags (file offset 0x50), `[0x15]` = FourCC, `[0x16]` = bit count, `[0x18]` = G mask, `[0x1A]` = A mask. Decision chain (lines 56-90):
  - FourCC DXT1..DXT5 -> that format;
  - `flags==0x41 && bits==0x20 && aMask==0xFF000000` -> `0x15` (A8R8G8B8);
  - `flags==0x40 && bits==0x20` -> `0x16` (X8R8G8B8);
  - `flags==0x40 && bits==0x10 && gMask==0x7E0` -> `0x17` (R5G6B5);
  - `flags==0x40 && bits==0x10 && gMask==0x3E0` -> `0x18` (X1R5G5B5);
  - `flags==0x41 && bits==0x10 && aMask==0x8000` -> `0x19` (A1R5G5B5);
  - `flags==0x41 && bits==0x10 && aMask==0xF000` -> `0x1A` (**A4R4G4B4**);
  - anything else -> `0x80004005` (E_FAIL). The R and B masks are never read.
- Files (read-only survey of all 4344 `.dds` under the game folder): uncompressed 16-bit = 48 files, all in `int8x6\`, all fonts, all with masks `f000/f0/f/f000`; uncompressed 32-bit = 73 files with correct masks `ff0000/ff00/ff/ff000000` (`verdana_12_regular_black_outline`, `verdana_10_regular`, `testfont`, `Goudy_18`, `critical`, `texture\misc\*`); the rest DXT1/3/5.
- Pixel proof: `Goudy12(18) black` holds `0xF000` (opaque black) x1300, `0x7000`, `0xB000`... -> real colour 000000; Go decodes `0xF000` as (255,0,0,255). `Goudy12(18) yellow` is the same glyph set with `0xFEA3` -> EEAA33. `verdana_12_gold_black_outline` has 7837 px of `0xF000`, exactly the 7837 px of `0xFF000000` in the correctly-masked 32-bit twin `verdana_12_regular_black_outline`: the outline is black, Go draws it red.
- Go: `UIAssets.Font` -> `UIAssets.Atlas` -> `Textures.Load(name,"INT8X6")` -> `tex.RGBA()` -> `convertUncompressedDDS`; no other fix-up exists (`grep 4444|0xf000` finds only a test that builds a *correct* 0x0F00 header). Tint is multiplied into the texel (`ui/raster.go:72-76`, `renderer.go:39`), as in the original, so a white tint shows the wrong sheet colour directly; draws tinted `(0,0,0,a)` are unaffected (that is why the message-log page numbers, SMS and main-menu idle rows look right).
- Glyph metrics are not affected (`MeasureGridFont` uses alpha, and the alpha mask is right).

**Go spec.** In `internal/format/image/dds.go`, for non-FourCC files classify exactly like `0x788229` instead of trusting the masks:

| flags (hdr+0x50) | bits | test | layout to use |
|---|---|---|---|
| 0x41 | 32 | aMask == 0xFF000000 | A8R8G8B8: R 0x00FF0000, G 0x0000FF00, B 0x000000FF, A 0xFF000000 |
| 0x40 | 32 | - | X8R8G8B8, alpha 255 |
| 0x40 | 16 | gMask == 0x07E0 | R5G6B5 |
| 0x40 | 16 | gMask == 0x03E0 | X1R5G5B5 |
| 0x41 | 16 | aMask == 0x8000 | A1R5G5B5 |
| 0x41 | 16 | aMask == 0xF000 | **A4R4G4B4: R 0x0F00, G 0x00F0, B 0x000F, A 0xF000** |

Minimal equivalent fix: when `bits==16 && aMask==0xF000`, force `rMask=0x0F00, gMask=0xF0, bMask=0xF`. Nibble expansion `v*17` (0xF -> 255). The existing test header in `image_test.go:84` (R=0x0F00) stays valid; add a test with the shipped malformed header (R=0xF000) expecting pixel `0xF000` -> (0,0,0,255) and `0xFEA3` -> (238,170,51,255). The 4x4 magenta (`0xFF0F` / `0xDF0F`) pixels of the number and Celtic sheets are the 1 px cell grid lines (margin = 1); they lie outside the cells walked by `0x623E90` and are never drawn, no colour key is needed.

Visible effect per font in Go today (true -> as decoded by Go, dominant opaque pixel): see the last two columns of the table in Q2. Every "RED" row is a place where the user sees red text.

---

## Q2. Font registry of 0x4D6FE0

**ANSWER.** 47 font objects. Grid fonts: `0x623E90(this, name, cellW, cellH, perRow, first, last, margin=1, spacing, 0)`, texture `int8x6\<name>.dds`. File fonts: `0x624810(this, name, 1, 0)`, metrics `FONT\<name>.fin`, texture `int8x6\<name>.dds`. There is **no colour, shadow or outline parameter**: colour, outline and emboss are painted in the sheet; the per-call colour argument is a vertex tint multiplied with the sheet (i9 §1.2). "Size" below is the cell size (grid) or the name's point size (.fin).

**CONFIDENCE.** [C] addresses, names, arguments (ECX immediates and pushes in `0x4D6FE0`), sheet colours (pixel histograms of the shipped files, decoded as A4R4G4B4 / A8R8G8B8). Column "true colour" = alpha-weighted mean of the glyph pixels plus the dominant opaque values.

| # | global | name | kind, cell/perRow, chars, spacing | sheet fmt | true colour (dominant opaque pixels) | Go today |
|---|---|---|---|---|---|---|
| 1 | 0xA5D140 | testfont | grid 16x16/37, 21-7E, 1 | 32 | black 000000 | ok |
| 2 | 0xA48EC8 | font_verdana_10 | grid 12x12/39, 21-FF, 1 | 16 | white | ok |
| 3 | 0xA505C0 | font_verdana_10_bold | grid 12x12/39, 21-FF, 1 | 16 | white | ok |
| 4 | 0xA5B9A8 | font_verdana_12 | grid 14x14/34, 21-FF, 1 | 16 | white | ok |
| 5 | 0xA53F28 | font_verdana_12_bold | grid 14x14/34, 21-FF, 1 | 16 | white | ok |
| 6 | 0xA507C8 | verdana_10_regular | grid 12x12/39, 21-7E, 1 | 32 | white | ok |
| 7 | 0xA50048 | verdana_12_regular_black_outline | grid 14x14/34, 21-7E, 1 | 32 | white FFFFFF fill, black 000000 outline | ok |
| 8 | 0xA52888 | font_perrygothic_10_gold | grid 20x20/37, 21-FF, 0 | 16 | gold EECC77 on black shadow | **RED** shadow (unused) |
| 9 | 0xA47D18 | font_verdana_10_gold | grid 20x20/37, 21-FF, 1 | 16 | gold EECC77 (all semi-transparent) | gold, red channel = alpha (greenish) |
| 10 | 0xA460E8 | 24pt large text | grid 41x41/24, 21-7A, 1 | 16 | black 000000 + brown | **RED** (unused) |
| 11 | 0xA56AD8 | 18pt attribute numbers out | grid 23x23/25, 22-39, 1 | 16 | grey-brown 7D7163, black soft shadow | reddish B07163 |
| 12 | 0xA40420 | 18pt attribute numbers over | grid 23x23/25, 22-39, 1 | 16 | light EEEECC (cream) | slightly red |
| 13 | 0xA5CD20 | 18pt dark numbers | grid 23x23/25, 22-39, 1 | 16 | dark brown 4E453F | **RED-brown** B0453F |
| 14 | 0xA55A48 | 18pt light numbers | grid 23x23/25, 22-39, 1 | 16 | cream FFFFCC | slightly red |
| 15 | 0xA56DE0 | 24pt large numbers gold | grid 31x31/25, 21-39, 1 | 16 | gold-brown 75684B | **RED-orange** BF684B |
| 16 | 0xA57F40 | 24pt large numbers light | grid 31x31/25, 21-39, 1 | 16 | cream FFEECC | reddish |
| 17 | 0xA50788 | Goudy12(18) inner emboss | grid 17x17/14, 21-FF, 0 | 16 | grey 979797 with black soft shadow | shadow turns dark red |
| 18 | 0xA489C8 | Goudy12(18) black | grid 17x17/14, 21-FF, 0 | 16 | **black 000000** | **RED FF0000** |
| 19 | 0xA58AC0 | Goudy12(18) yellow | grid 17x17/14, 21-FF, 0 | 16 | yellow EEAA33 | FFAA33 (edges redder) |
| 20 | 0xA52848 | verdana_12_gold_black_outline | grid 14x14/34, 21-7E, 1 | 16 | gold FFAA33..FFEE99 fill, **black outline** | **RED outline** |
| 21 | 0xA48F70 | Celtic 10pt English | grid 17x17/28, 21-7A, 0 | 16 | black outline + **red FF0000 fill** (genuinely red) | all red |
| 22 | 0xA506A0 | Celtic 10pt French | grid 17x17/28, 21-7A, 0 | 16 | black outline + blue 00AAEE fill | red outline / pink |
| 23 | 0xA48A68 | Celtic 18pt Black | grid 31x31/32, 21-7A, 0 | 16 | black | **RED** |
| 24 | 0xA596D8 | Verdana 12 English | grid 14x14/34, 21-FF, 0 | 16 | black outline + red FF0000 fill (unused) | red |
| 25 | 0xA52808 | Verdana 12 french | grid 14x14/34, 21-FF, 0 | 16 | black outline + blue 0099FF (unused) | red |
| 26 | 0xA46060 | Goudy18(27) white | grid 26x26/18, 21-FF, 0 | 16 | white with black soft shadow | shadow dark red |
| 27 | 0xA5CDC0 | verdana12_reg_outline | grid 16x16/60, 21-FF, 1 | 16 | white fill, black outline | **RED outline** |
| 28 | 0xA51608 | Goudy14(22) white | grid 26x26/18, 21-FF, 0 | 16 | white | cyan fringe (R=alpha on AA pixels) |
| 29 | 0xA5D3C8 | Goudy12 Bold Black | grid 17x17/14, 21-FF, 0 | 16 | **black 000000** (pixel-identical to #18) | **RED** |
| 30 | 0xA56DA0 | Goudy12(18) target unit | grid 17x17/14, 21-FF, 0 | 16 | grey 777777 with black soft shadow | **pink-RED FF7777** |
| 31 | 0xA48D08 | Goudy_bold_24 | .fin | 16 | white | cyan fringe |
| 32 | 0xA56F60 | Goudy_Bold_Gold_24 | .fin | 16 | dark gold/brown 553311..886644 (mean 5F442B) | **RED-orange** EE442B |
| 33 | 0xA47DC8 | Goudy_bold_20 | .fin | 16 | white | cyan fringe |
| 34 | 0xA48D48 | Goudy_bold_18 | .fin | 16 | white | cyan fringe |
| 35 | 0xA4D518 | Goudy_bold_10 | .fin | 16 | white | cyan fringe |
| 36 | 0xA56FF0 | Times_10 | .fin | 16 | white (1-bit alpha) | ok |
| 37 | 0xA59738 | Goudy_10 | .fin | 16 | white | ok |
| 38 | 0xA4D558 | Goudy_bold_48 | .fin | 16 | white | cyan fringe |
| 39 | 0xA48FB0 | Goudy_18 | .fin | 32 | white | ok |
| 40 | 0xA47CD8 | Goudy_20 | .fin | 16 | white | cyan fringe |
| 41 | 0xA47D88 | goudy_bold_14 | .fin | 16 | white | cyan fringe |
| 42 | 0xA4D4D8 | goudy_bold_italic_12 | .fin | 16 | white | ok |
| 43 | 0xA56E30 | goudy_bold_italic_18 | .fin | 16 | white | cyan fringe |
| 44 | 0xA56E70 | goudy_bold_italic_24 | .fin | 16 | white | cyan fringe |
| 45 | 0xA48C80 | goudy_12 | .fin | 16 | white | ok |
| 46 | 0xA45F48 | goudy_italic_12 | .fin | 16 | white | ok |
| 47 | 0xA52768 | dauphin_14_bold | .fin | 16 | white | cyan fringe |

Notes: `0x4D7890` walks all 47 objects (`0x624DC0`, release/reload); `0x5649C0..0x566B90` are per-font accessor pairs (`0x623DC0`/`0x623E70`). Sheets present in `int8x6\` but never registered: `12pt small text`, `Celtic 12pt Black/Yellow`, `Goudy_bold_italic_36`, `TNR_24_SILVER`. Conflict with i9 §1.1 ("62 globals"): the function contains 30 + 17 registrations; trust 47.

**Go spec.** `resources.GridFonts` / `ProportionalFonts` already match the 47 registrations and arguments; nothing to change there. An unregistered name falls to the `.fin` path and returns an error (`ui_assets.go:247`), and `text.go:82` then drops the text; there is no fallback font, so no red comes from a fallback.

---

## Q3. Text calls per interface (font, tint, condition)

Primitive names: TEXT `0x6255D0`, NUM `0x626080`, BOX `0x626130`, BOX2 `0x626E00`, WRAP `0x626320`, measure `0x624F00`/`0x627D80`. "white" = `0x42A260(255,255,255,a)` or `0x5E9640(0xFFFFFFFF)`. Widget constructors pass the font as a pushed pointer to `0x623CE0`/`0x62D4F0` (button label / edit box); those are listed as "ctor".

**CONFIDENCE.** [C] font and primitive of every row (ECX immediate at the listed site); [C] tints where a constant is quoted; [S] where the tint comes from a variable alpha (`uVar`) or the row is a ctor push whose widget I did not match to a label one by one.

| interface (function) | element | font | tint / condition |
|---|---|---|---|
| HUD `0x6F9B60` | target name TEXT (8,130) `6FA159` | Goudy12(18) target unit | white |
| | HP `6FABAC`, EP `6FADCD`, XP% `6FAD1E` NUM x=0xF2 | verdana_12_regular_black_outline | white |
| | box A ammo BOX (0x68,H-0x18)-(0x7B,H-0xD) `6FAE50`/`6FAEA9` | verdana_12_regular_black_outline | white |
| | box B level BOX (0x69,H-0x38) `6FAF13` | verdana_12_gold_black_outline | white |
| | hero-slot squad counts BOX `6FCA5E` | verdana_12_gold_black_outline | white (alpha per slot) |
| HUD counter `0x6F9A60` | TEXT (0x337,0xDC) | Goudy12 Bold Black | white (black text) |
| RTS / balance bars `0x704810` | TEXT (5, 0x97+0x14*i) `705548`,`706304` | Goudy12 Bold Black | white, alpha `local_c`; bars use (0xF2,0xD5,0x31), (255,0,0), (0,255,0) as *sprite* tints (LIGHTBAR/DARKBAR), not text |
| Waypoint labels `0x718540` | TEXT layer 8 | font_verdana_10_bold | white |
| F1 card `0x6F6280` | name BOX2 (0x24,0x1F)-(0x108,0x66), level BOX (0x1A,0x7B)-(0x44,0xAD) | Goudy_Bold_Gold_24 | white |
| | XP `6F68D1`, next level `6F6926`/`6F6989`, troop boxes x4 | 18pt dark numbers | white |
| | gold NUM (0x108,0xD2) | 24pt large numbers gold | white |
| | 6 attribute values NUM | 18pt attribute numbers out | white |
| | hovered attribute row `6F6DDD` (row index `this+0x1D`) | 18pt attribute numbers over | white; drawn over the "out" value only for the hovered row |
| | XP points / combo points NUM (0x108,0x21C/0x230) | 18pt light numbers | white |
| Inventory `0x6D6740` | stack counts TEXT x6 | font_verdana_10_gold | white |
| Combo panel `0x6EF9E0` | skill name TEXT (0x160, 0x6E+0x1C*i), " (", "+", ")" | Goudy12(18) black | white -> black text |
| | key names inside the parentheses (`0x4CB5B0(profile, action)` / `0x4DABA0()`), 8 sites, skill types 0xB..0xE only | Goudy12(18) black | **(0xFF,0x33,0x33,0xFF), unconditional**; multiplied into a black sheet => still black [S]. It is not a "cannot upgrade" state (corrects the i9 guess) |
| | level BOX (0x269..0x2E4), stat NUM (0x2C2) | Goudy12(18) black | white |
| | equipped item name TEXT (0x160, 0x1D6+0x28*i) `6F0647` | Celtic 18pt Black | white |
| Message log `0x6E22E0` | title TEXT (0x7C,0xA0) / NUM (900,0xA0) | Goudy_bold_18 | white |
| | page numbers (0xA4,0x28C) / (0x359,0x28C) | Goudy14(22) white | (0,0,0,0xBB) |
| | entry WRAP | Times_10 | white |
| | BACK button (ctor `0x6E0E40`) | Goudy14(22) white | [S] |
| SMS ticker (ctor `0x6E4F10`) | text widget | Goudy14(22) white | (0,0,0,255) |
| Dialog `0x63B830` | speech WRAP `63BAEA` / `63BB9E` | Goudy14(22) white | **red (255,0,0,255) when `entry+0x335 == 0`, white otherwise** |
| Subtitle/caption `0x4D8C10` | WRAP (0x68,H-0xCC)-(W-0x1C,H-0x84) layer 9 | Goudy14(22) white | (255,255,255,alpha) |
| Objective menu frame `0x71F690` | clock labels BOX (8,0x18)-(0x94,0x32) and (0x36C,0x18)-(0x3F8,0x32) | Goudy12 Bold Black | white (black text) |
| | clock values BOX (8,0x2C)-(0x94,0x50), (0x36C,0x2C)-(0x3F8,0x50) | Goudy14(22) white | white |
| | page title BOX on widget `this+0x44` (10 title variants) | Goudy_bold_18 | white |
| | tab / BACK buttons (ctor `0x71D2D0`, 14 pushes) | Goudy14(22) white | [S] |
| Brief / objective list `0x725870` (and reward page `0x732C70`) | objective rows BOX (0x67, 0xDC+0x28*i)-(0x12F, 0x100+0x28*i) | Goudy12 Bold Black | (0,0,0,alpha) |
| | BOX (0x226,0x1F6)-(0x38A,0x228) | Goudy14(22) white | white |
| | TEXT (0x276,0x26E) + NUM (0x33A,0x26E); widget `this+0x111` BOX | Goudy12 Bold Black | white (black text) |
| | reward page: TEXT (0x268,0x1F0) Goudy14(22) white; TEXT (0x2E6, tbl[0x9DF47C+4i]+10) | goudy_bold_italic_24 | white |
| Debrief `0x72A620` | bar labels TEXT y 0xCE/0xF6/0x11E; heading BOX (0x210,0xA4)-(0x330,0xCC); row labels WRAP (0x1F8,0x150) / TEXT (0x1F8,0x179/0x199) | Goudy12 Bold Black | (0,0,0,255) |
| | bar values TEXT y 0xD9/0xFF/0x127; row values NUM (0x356, 0x152/0x172/0x192) | goudy_bold_italic_18 | white |
| | TEXT (0x238,0x1D4) | goudy_bold_14 | (0,0,0,255) |
| Victory `0x6E6DC0`, game over `0x6B7160` | result sentence BOX2 (+0x3C,+0x16E)-(+0x2E4,+0x1F6) | **Goudy18(27) white** | white |
| | buttons `0x6E80B0` / `0x6B82D0` (MBUT_*), also generic `0x754A80` (MBUT) / `0x755120` (SBUT) | **Goudy12(18) black** | `0x5E9640(0xFF003366)` in all three states (normal / hover / pressed); hover adds two `MBUT_MOT` marks, no colour change |
| Buy `0x6C3690`, `0x6C4070` | names, titles | Goudy12(18) inner emboss | white |
| | gold NUM | 24pt large numbers gold | white |
| | stack counts | font_verdana_10_gold | white |
| Letter `0x6E05A0` | WRAP (+0x3C,+0xB1)-(+0x230,+0x272) layer 6 | **Goudy12(18) black** | white (black ink from the sheet) |
| In-game menu (ctor `0x6F2D70`, `0x6F3330`) | button labels | Goudy12(18) black (8 pushes), one Goudy14(22) white | [S] |
| Command buttons `0x6F4C40` (CM_OT/OV/DW) | label BOX | Goudy14(22) white | (0,0,0,255) when not hovered (or `DAT_00A59ABE/F` set); white when hovered |
| Options main `0x73D2C0` | 4 page buttons + 2 bars | Goudy_bold_18 | white |
| Options audio `0x73E130..0x73FDE0` | labels BOX, value NUM `0x73E990` | Goudy14(22) white | white (one (0,0,0,a) shadow copy per label) |
| Save/load `0x74E170` | title bar BOX | Goudy_bold_18 | white |
| | info labels BOX (0x264..0x390, y+0x230/+0x258/+0x280) | Goudy12 Bold Black | white (black text) |
| | info values BOX (y+0x23E/+0x266), mission name BOX2 (y+0x291..0x2C9) | Goudy14(22) white | white |
| | slot names `0x7538B0`, page widgets `0x753440` (Goudy12 Bold Black) | Goudy14(22) white | white |
| | 8 bottom buttons (ctor `0x74CB10`, `0x623CE0`) | Goudy_bold_18 | white |
| | name edit box `0x62D4F0(0x11E,0x2D3,...)` | Goudy14(22) white | white |
| Main menu `0x707E30` / `0x708760` | main rows / difficulty rows TEXT | Goudy_bold_24 / Goudy_bold_20 | (0,0,0,255) idle; white when hovered or pressed |
| | footer BOX `0x70A8B0` | Goudy12 Bold Black | (0,0,0,alpha) |
| Credits `0x6B5E60` | heading BOX (0x13C,0x70)-(0x2C3,0x87) | goudy_bold_14 | white |
| Quit text `0x6E47B0` | NUM (1000,0x290) | **Goudy_Bold_Gold_24** | (255,255,255,alpha) |
| Loading `0x756430` | TEXT (0x1C2,0x2E8) layer 5 | Goudy_bold_18 | white (alpha ramps) |
| Ending `0x6CE100` | subtitle block | dauphin_14_bold | white |
| Goal / kill counter `0x6DF180` | BOX (500,0xC)-(0x250,0x24) | Celtic 10pt English | nearest colour ctor is (0xFF,0,0,0) [U: may belong to a sprite]; the sheet itself is red-filled |
| generic_message `0x6D23B0` | BOX2 (0x188,0x6A)-(0x28C,0xA2), WRAP (0x334,0xDC) | Goudy12(18) yellow | white |
| generic_popup ctor `0x6D3940` | OK / Cancel | Goudy14(22) white | white |
| Help box / tooltip `0x6B8DB0` | title BOX2 | Goudy12(18) yellow | white |
| | body BOX2 | Goudy12(18) black | white (black text) |
| Armory `0x6B9870`.. `0x6C1C70` | list text `0x6BDEA0` TEXT/WRAP Goudy14(22) white; one WRAP Goudy12 Bold Black; rows `0x6C0C00` Goudy12 Bold Black (white / (0x20,0x20,0x20) sprite tints); `0x6C1180` Goudy14(22) white; ctor also registers Goudy_bold_18, Goudy_bold_48, Goudy_20, Goudy_18 for widgets | | white |
| Workshop `0x6E8F40`.. `0x6EEE90` | `0x6EA310` TEXT/WRAP Goudy14(22) white; `0x6EE210` Goudy12 Bold Black; `0x6EE790` Goudy14(22) white | | white |
| Siege / barrack `0x739540` | Goudy12 Bold Black BOX/BOX2/TEXT, Goudy14(22) white TEXT x3; `0x735930` Goudy_bold_20 BOX2 + goudy_bold_14 / goudy_12 / goudy_italic_12 help text | | white; (0x15,0x15,0x15) sprite tint |
| Level-up banner | no text call (digits are sprites, i10) | - | - |
| Minimap `0x70E500` | no text | - | - |
| Debug overlay `0x4D48F0`, `0x6E60F0`, `0x7558C0`, `0x75F600` | testfont | black | not shipped UI |

**Go spec.** Use the rows above as the font constants; see Q4 for the concrete differences.

---

## Q4. Go differences

**ANSWER.** How Go maps a font: a name string -> `resources.UIAssets.Font(name)`; grid names load `int8x6\<name>.dds` and measure cells, other names load `font\<name>.fin`; the atlas of the same name is drawn with `Cmd.Color` multiplied in. Face and colour are therefore one thing (the sheet); `[H]` constants are ordinary registered names. An unknown name returns an error and the text is skipped (no fallback).

All red text comes from the sheet decode (Q1). After that fix, the HUD, card, inventory, log, dialog, buy, main menu, loading and options-audio fonts already match the original. Remaining face/colour differences:

| Go file:line | text | Go font | original font | fix |
|---|---|---|---|---|
| internal/format/image/dds.go:57-60, 182-212 | **every 16-bit font sheet (root cause of red)** | masks from header (R=0xF000 = alpha) | A4R4G4B4 chosen from flags 0x41 + 16 bit + aMask 0xF000 (`0x788229`) | classify like `0x788229`; R mask 0x0F00 |
| internal/ui/hud.go:183 | target name | Goudy12(18) target unit (shows pink-red) | same, grey 777777 | decode fix only |
| internal/ui/hud.go:217, 264; rtscmd.go:167 | hero level, squad counts, RTS panel | verdana_12_gold_black_outline (red outline) | same, black outline | decode fix only |
| internal/ui/hud.go:222 | mission counter | Goudy12 Bold Black (red) | same, black | decode fix only |
| internal/ui/charcard.go:84-85 | card name, level | Goudy_Bold_Gold_24 (red-orange) | same, dark gold | decode fix only |
| internal/ui/charcard.go:97,102,122 | XP, next, troop boxes | 18pt dark numbers (red-brown) | same, dark brown | decode fix only |
| internal/ui/charcard.go:105; buy.go:296 | gold | 24pt large numbers gold (red-orange) | same | decode fix only |
| internal/ui/dialog.go:139 | speech text | Goudy14(22) white, always White | same font; tint (255,0,0,255) when `entry+0x335==0` | add the flag to the model if the red variant is wanted; today never red (not a cause) |
| internal/ui/letter.go:51,64 | letter body | Goudy14(22) white tinted (0,0,0,0xBB) | Goudy12(18) black, white tint (`0x6E0795`) | `FontLetter = "Goudy12(18) black"`, colour White |
| internal/ui/gameover.go:97 | result sentence | Goudy14(22) white | Goudy18(27) white (`0x6B7994`) | new const, keep alpha |
| internal/ui/victory.go:141 | result sentence | Goudy14(22) white | Goudy18(27) white (`0x6E7594`) | same const |
| internal/ui/gameover.go:100-104 | buttons | Goudy_bold_18, White / hover (255,214,96) [H] | Goudy12(18) black, tint 0xFF003366 in every state (`0x6B82D0`) | font `Goudy12(18) black`, no hover colour (hover = MBUT_MOT marks) |
| internal/ui/screens.go:100 (victory / generic MBUT, SBUT buttons) | button label | Goudy_bold_18 White | Goudy12(18) black (`0x6E80B0`, `0x754A80`, `0x755120`) | per-button-class font: MBUT/SBUT -> Goudy12(18) black |
| internal/ui/menu.go:178,183 | in-game menu buttons | Goudy_bold_18 | Goudy12(18) black [S] (ctor `0x6F2D70`/`0x6F3330`) | Goudy12(18) black |
| internal/ui/brief.go:140; victory.go:228 | page title | Goudy_bold_24 | Goudy_bold_18 (`0x71FF6F..0x7205EB`, widget +0x44) | FontScreenLabel |
| internal/ui/brief.go:166 | tab / BACK buttons | Goudy_bold_18 | Goudy14(22) white [S] (ctor `0x71D2D0`) | Goudy14(22) white |
| internal/ui/brief.go:180 | objective rows | Goudy_bold_18 White, box 103..303 | Goudy12 Bold Black, tint (0,0,0,a), BOX (0x67,0xDC+0x28*i)-(0x12F,0x100+0x28*i) (`0x725B22`) | font + black tint; box 103..303 x 220+40i..256+40i already equal |
| internal/ui/victory.go:231 | debrief heading (528,164)-(816,204) | Goudy_bold_18 White | Goudy12 Bold Black, (0,0,0,255) (`0x72B250`) | font + tint |
| internal/ui/victory.go:244 | bar labels | Goudy_bold_18, BOX | Goudy12 Bold Black, (0,0,0,255), TEXT y 0xCE/0xF6/0x11E | font + tint |
| internal/ui/victory.go:256 | statistic row labels | Goudy12(18) inner emboss | Goudy12 Bold Black, (0,0,0,255) (WRAP (0x1F8,0x150)-(0x2AC,0x170), TEXT (0x1F8,0x179), (0x1F8,0x199)) | font + tint |
| internal/ui/victory.go:260 | OBJMENU 38 at (568,468) | Goudy_bold_18 White | goudy_bold_14, (0,0,0,255) (`0x72BD72`) | font + tint |
| internal/ui/quitfade.go:79 | quit text NUM (1000,656) | Goudy_bold_24 | Goudy_Bold_Gold_24 (`0x6E48CF`) | FontCardName |
| internal/ui/options.go:276 | page title bar | Goudy_bold_24 | Goudy_bold_18 [S] (`0x73D2C0` bars) | FontScreenLabel |
| internal/ui/options.go:301 | slider value | 18pt dark numbers | Goudy14(22) white NUM (`0x73E990`) | FontScreenBody |
| internal/ui/saveload.go:267 | title bar | Goudy_bold_24 | Goudy_bold_18 (`0x74E319`) | FontScreenLabel |
| internal/ui/saveload.go:296,299,301 | info labels | Goudy_bold_18 / inner emboss, left | Goudy12 Bold Black, BOX centred in (0x264..0x390) | font; centre |
| internal/ui/saveload.go:300,302,303,304 | info values, mission name | Goudy12(18) inner emboss | Goudy14(22) white BOX / BOX2 | FontScreenBody |
| internal/ui/saveload.go:285 | page text | Goudy12(18) inner emboss | Goudy12 Bold Black [S] (`0x753440`) | font |
| internal/ui/saveload.go:313 | name entry | Goudy12(18) inner emboss | Goudy14(22) white (edit box `0x62D4F0`) | FontScreenBody |
| internal/ui/msglog.go:173 | BACK button | Goudy_bold_18 | Goudy14(22) white [S] (ctor `0x6E0E40`) | Goudy14(22) white |
| internal/ui/credits.go:112 | heading (316,112)-(707,135) | Goudy_bold_24 | goudy_bold_14 (`0x6B671C`) | goudy_bold_14 |
| internal/ui/levelbanner.go:124 | level digits | 18pt dark numbers [H] | sprites, no text call | unchanged ([H] stays); colour correct after decode fix |

Not implemented in Go (no draw to compare): combo panel text, tooltip/help box, armory / workshop / siege pages, waypoint labels, RTS balance bars, generic_message body.

**CONFIDENCE.** [C] for the root cause and for rows citing a call-site address; [S] for ctor-derived button fonts.

**Open.** Tint of the goal counter text (`0x6DF180`); which flag is `dialog entry+0x335` (red speech) at the script level; whether the text pipeline uses plain MODULATE (assumed from the black/yellow twin sheets and the (0,0,0,0xBB) log tint) so that the combo panel's FF3333 stays invisible on the black sheet.
