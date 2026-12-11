# i32 - UI leftovers: missing screens, remaining `[H]` markers, inventory, minimap, banner

Sources: text dump (`dq.py`), raw disassembly (`dis.sh`) for hidden ECX / x87 operands, and a read-only
parse of the shipped `Resource/INTERFAC.SET` directory (table of 13-byte entries: name[9] + u32 offset)
to find which table holds a sprite name. Confidence tags: [C] read from code with constants resolved,
[S] strongly supported, [H] inferred, [U] unknown.

**Scope actually covered.** The task listed about 60 `[H]` markers plus five groups of screens. This
session settled the items below from code. Items that were not walked are listed explicitly in
section 2 ("not settled") with the function that would settle them; nothing in that list was guessed.
Facts already [C] in i2/i9/i10/i22/i28/i29/i30 are referenced, not re-derived.

## 0. Surprises first

1. **The save menu has no page arrows at fixed positions.** Paging is a *spinner widget*
   (`0x6B29B0`, type 2) that rests at (116,236): a 464x52 bar `PAGE_OT`/`PAGE_OV` with the text
   "PAGE n OF m" centred, `aw_l_*` at (151,247) and `aw_r_*` at (506,247). Go draws the text at
   (168,266) and arrows at (120,652)/(420,652) `[H]`; all three are wrong.
2. **Save menu bottom buttons** are eight separate widgets, not three: load page shows only BACK at
   x 437; save page shows SAVE NEW at 262 and BACK at 612. Go puts BACK at 237.
3. **The description entry lifts 52 px, not 60** (712 -> 660 at 500 px/s).
4. **Level-up banner cross-fade and fade-out are 300 ms**, not 500; sprites are in table `MGEXP`
   (not `MAINGAME`), digits are sprites `L<digit>_<1|2|3>`, 80 px pitch.
5. **Joan's dialog portrait is `FLINF`** by code: `0x639B40` has no JOAN entry and its last `else`
   writes `FLINF` for every non-empty unknown unit code. The `MESSAGE` table does contain
   `joan1/joan2/joan3` (corrected by i37: the sprites are `F_JOAN1..3`), but no string in the executable names them.
6. **The SMS bar `QLC_BAR` lives in table `QSAVE`**; there is no `SMS` table in `INTERFAC.SET`.
7. **The territory ping means "intruder inside the territory"**: writer found at `0x4E4BB0`.
8. **`0x717A90` is "inside the minimap window"**, not "alive / reachable".
9. **The buy screen's "detail text" is the hover tooltip `0x6B8DB0`**, not a text block under the bag.
10. **The generic popup positions its buttons in absolute screen x** (centred on 512), independent of
    the popup's own x.

---

## 1. Missing screens (Q4.26)

### 1.1 Status per screen

| Screen | Status | Where |
|---|---|---|
| upgrade (`0x6E60F0`) | debug overlay, unreachable in normal play [S]; skip | i22 sec 5 |
| kill (`0x6DF180`) | script-driven goal counter, fully interpreted [C]; font Celtic 10pt English | i22 sec 5, i28 |
| help box (`0x6B8DB0`) | = item tooltip, fully interpreted [C] | i29 1.3 |
| military balance (`0x4AF4C0`) | stub, nothing draws [C] | i22 sec 0 |
| strategic command | the `campaign/strategy` h5 class = brief sub-pages (townships `0x7370B0`, commanders `0x738340`, siege detail `0x739540`); only the help popups were read here (1.3) | h5 appendix, i30d |
| armory, barrack, workshop | geometry [C] in h5 4.1 / i2 3.6, logic in i30d G3 and FACTS 681-682; additions in 1.3, 1.4 | |
| generic popup (`0x6D3940`) | settled here (1.2) | |
| credits, intro, ending | i15 / i22 sec 4; not re-read. No leftover was opened this session [U] | |

### 1.2 Generic popup (`0x6D3940` ctor, `0x6D3CB0` draw, `0x6D5120` input)

**ANSWER.**
- Resource: table `GPOPUP` loaded on open (`0x6D3BE0`), released on close (`0x6D3C60`).
- State: `+0` flags (bit 0 OK, bit 1 Cancel, bit 2 third button), `+4` title char[0x40],
  `+0x44` body char[0x400], `+0x444` result, `+0x44C/+0x44E` fixed width / height (i16, -1 = auto),
  `+0x450` title font, `+0x454` body font.
- API: `0x6D52C0(title, font)`, `0x6D5230(body, font)` (font 0 = default), `0x6D50E0(w, h)`,
  `0x6D5340(flags)`, `0x6D5080` = reset (width 456, body font default, title cleared).
- **Default font for title, body and the three buttons: `Goudy14(22) white` (`0xA51608`), white.**
  This closes the "popup font (caller-specific)" item: only two callers pass fonts (1.3).
- Button texts: `G_POPUP` 1, 2, 3. Button sprites `b_ot` / `b_dw` / `b_ov` (table `GPOPUP`).
- Input: Enter = result 1 when bit 0; Esc = result 2 when bit 1; click on the widgets gives 1 / 2 / 4.
- Size, with `n` = number of flag bits set:
  - `btnRow = n == 0 ? 0 : n*189 - 17`; a fixed width smaller than `btnRow + 96` is raised to it.
  - Auto width: no title -> **456**; with a title -> `textWidth(title, wrap 360) + 96`.
  - Auto height: `48 + (title ? titleH + 20 : 0) + (body ? lines*lineH - 2 + 2*lines + (flags ? 20 : 0) : 0) + (flags ? 36 : 0)`;
    `lineH` = body font object `+0x34`; body wrapped to `W - 96`. Minimum 96 x 96.
  - Position: centred `((W - w)/2, (H - h)/2)` unless the caller passes x / y.
- Draw (origin `x, y`, layer = caller's): nine-patch `FRAME_TL/T/TR/L/C/R/BL/B/BR`, 48 px corners,
  edges clipped to the inner size. Title box `(x+48, y+24)-(x+w-48, y+24+titleH)` centred;
  `GOLDBAR` at `(x+48, titleBottom+8)` when buttons exist [S on that condition]; body starts 20 px
  below the title bottom, box to `y + h - 60 - (flags ? 20 : 0)`; with buttons a second `GOLDBAR` at
  `(x+48, y+h-72)`; buttons at `y + h - 60`, **screen x = (473 - n*189)/2 + 284 + i*189**
  (n=1: 426; n=2: 331, 520; n=3: 237, 426, 615), 172 px wide.

**CONFIDENCE.** [C] (decompile lines 52-103, 371-500 of `0x6D3CB0`; ctor; setters).

**Go spec.**
```go
type Popup struct{ Flags uint8; Title, Body string; W, H int; TitleFont, BodyFont string }
const popupDefaultW, popupCorner, popupBtnPitch, popupBtnW = 456, 48, 189, 172
func popupBtnX(n, i int) int { return (473-n*189)/2 + 284 + i*189 }
```
`menu.go:87 confirmRect` (404x216 `[H]`) is wrong: the in-game menu confirmations (`0x6F3C90`)
use no title, flags 3, auto size, so width 456 and the height formula above.

### 1.3 Help popups (siege and workshop)

**ANSWER [C].** Both are the generic popup with flags 4 (one button, `G_POPUP` 3), auto height,
body font **`Goudy12 Bold Black`** (`0xA5D3C8`), title font **`goudy_bold_14`** (`0xA47D88`), body =
whole text file from `DES\`:

| Caller | File | Title | Width |
|---|---|---|---|
| siege page `0x73A320` | `DES\siege_help.txt` | `OBJMENU` 74 | 607 |
| workshop `0x6EC480` | `DES\workshop_normal_help.txt` when place `+0x79 == 0`, else `DES\workshop_resource_help.txt` | `WORKSHOP` 19 | 610 |

Siege page rows (`0x73A320`): row index -> unit type and description file (`DES\`): 0 `BATTERRAM` /
`battering_ram.txt`, 1 `CROSSBOW` / `crossbow.txt`, 2 `BOMBARD` / `bombard.txt`, 3 `CANNON` /
`cannon.txt`, 4 `FAUCONNEAU` / `fauconneau.txt`, 5 `TREBUCHET` / `trebuchet.txt`. Selecting a row
loads the text into `+0x1C3` and rebuilds the 3-D preview actor. All nine files exist in the shipped
`des` folder (also `strategic_1..16.txt`, whose reader was not traced [U]).
A third caller, `0x736120`, opens an empty popup of fixed size 611 x 468 (townships page) [C size, U purpose].

**Go spec.** Read the files as latin-1 text; show with the popup of 1.2.

### 1.4 Workshop input (`0x6EC480`) additions

[C] Esc closes (`0x6ED3E0(0)`); Enter confirms (`0x6EA1A0`) then closes; the help button opens 1.3.
Adding a unit is refused when the queue is full (`place+0x7D <= pending +0x49`) or
`funds (+0x41) < pending cost (+0x45) + unit cost`, with cost = unit type `+0x161` in mode 0 and
`+0x165` in mode 1 (mode = place `+0x79`; mode 2 branch not read [U]; corrected by i41#1.2: mode 2 (wood) uses the same cost field `+0x165` as mode 1, only the unit word and icon differ [C]).

---

## 2. Remaining `[H]` markers in `internal/ui/*.go`

| Go file:line | [H] item | settled value |
|---|---|---|
| saveload.go:12, :55, :56, :62 | paging arrows / page text | **Spinner at (116,236)** (+mode-9 shift): bar `PAGE_OT` (hover `PAGE_OV`), table `COMMELE2`, rect 464x52; text centred in it, `Goudy14(22) white`; `aw_l_ot/dw/ov` at (151,247), `aw_r_*` at (506,247). Entries "PAGE i OF n" (`SAVEMENU` 22), `n = ceil(count/10)`; with no saves one entry from `0x4DCA00(0,0)` [C] |
| saveload.go:51-61 | button row | All 150x30 at y 712. BACK (`SAVEMENU` 19) at **437** on the load page (`+0x4AFB == 1`), at **612** on the save page; SAVE NEW (9) at **262** (save page only) [C]. Slot selected: SAVE (1) or LOAD (2) at 237, DELETE (3) at 437, CANCEL (5) at 637; delete confirmation: CONFIRM (4) at 262, CANCEL (5) at 612 [S: ctor rects, the handler that shows them was not walked] |
| saveload.go:63 | `saveEntryLift = 60` | **52**: `IN_FRAME` (228,712)->(228,660), `IN_BG` (286,722)->(286,670), edit box (286,723)->(286,671), speed 500 px/s (`0x43FA0000`) [C] |
| saveload.go:22 | autosave cannot be overwritten | not settled: needs the slot click handler `0x74F230` |
| levelbanner.go:22 | `levelBannerSwapMs = 500` | **300** (state 5: `t = min(now-stamp, 300)`; `LEVELUP3` alpha = scale = `255 - t/300*255`, `LEVEL1` alpha = scale = `t/300*255`, next state when it is 255) [C] |
| levelbanner.go:23 | `levelBannerFadeMs = 500` | **300** (state 9, `LEVEL1` alpha = scale = `255 - t/300*255`, ends at 0, clears `+0xC1`, `+0xC2`) [C] |
| levelbanner.go:18 | sprite stack in holds | 1 `LEVELUP0` ramp 500 ms; 2 `LEVELUP1` one frame; 3 `LEVELUP2` one frame; 4 `LEVELUP3` until elapsed > 2199; 5 cross-fade; 6 `LEVEL2` one frame; 7 `LEVEL3` until elapsed > 2199; 8 `LEVEL2` one frame; 9 fade. States 5-9 draw the digits [C] |
| levelbanner.go:81 | table `MAINGAME` | **`MGEXP`** (data: `levelup0..3`, `level1..3`, `l0_1..l9_3` are all in `MGEXP`) [C data, S that `hud+0x14` is that table] |
| levelbanner.go:124 | level digits as text | sprites **`L<digit>_<n>`**, n = 1/2/3 matching `LEVEL1/2/3`; digit i (0 = units) at `x = ftol(1024.0 - (i+1)*80*scale)`, same y and alpha as the `LEVELn` sprite, which is shifted left by `digits*80*scale` [C names and pitch, S exact x of the `LEVELn` sprite] |
| sms.go:44 | table of `QLC_BAR` | **`QSAVE`** [C data] |
| menu.go:87 | confirm popup 404x216 | generic popup, flags 3, no title, auto size: width 456 (1.2) [C] |
| menu.go:5 | order of the eight buttons | partly: ctor `0x6F2D70` makes 8 rows (256,y)-(767,y+63) at pitch 68 and labels only rows 5, 7, 8 with `IGAMEMNU` 4, 6, 7; BACK = `IGAMEMNU` 14 at (462,712)-(561,742). Other labels are set at open (`0x6F43E0`), not read |
| buy.go:12, :36 | where the detail text goes | no text block: the two `0x6B8DB0` calls in `0x6C4070` are the hover tooltip (i29 1.3 geometry) [C] |
| buy.go:158 | click scheme | drag-and-drop, i30d G2 [C]; replace `Click` |
| buy.go:30 | which of o / c closes | not settled: `o_out` at P+(76,536), `c_out` at P+(103,536) [C]; roles need the button callbacks registered by `0x62B660`. Esc and Enter close (i30d G2) |
| charcard.go:127 | second page button | there is none (i29 2.2) [C] |
| screens.go:35-39, :30 | menu fonts | i28 Q4 table [C]/[S]; popup: `Goudy14(22) white` (1.2) |
| letter.go:49, screens.go:119 | letter font / ink | `Goudy12(18) black`, white tint (i28) [C] |
| gameover.go:100 region, mainmenu.go:68 | hover tint | none: `Goudy12(18) black`, tint 0xFF003366 in every state (i28) [C] |
| hud.go:69, :70 | HOLD / RESUME condition | not settled: sprites `HOLD_OT/OV/DW`, `RESUMEOT/OV/DW` are drawn by `0x6F9B60` (ctor `0x6F94F0` builds the RESUME button); the branch was not read |
| brief.go:78, :89, :91 | body text block; tab row | body: text box (262,210)-(788,610) with scroll bar (i30d G7) [C]; the tab selector is a Go invention (comment already says so) |
| brief.go:165, :173 | 512x48 art centring; icon per group | not settled: `0x723020` / `0x732C70` rows not walked (sprites `icon_f/m/e` are in `OBJMENU`) |
| gameover.go:11, :12, :54, :78 | text stage tick, stretch, dim rect | not settled: needs `0x6B7160` (stage byte `+0x9E3`) |
| loading.go:15, :118, :153 | phase 4 entry, alpha ramps | not settled: needs `0x756430` x87 operands (`dis.sh`) |
| mainmenu.go:286 | sub-menu start predicate | not settled: needs `0x70A370` |
| minimap_draw.go:80, :152 | background tiling, neighbour crop | not settled: `0x716010` (corrected by i37: that is the MINIINFO marker loop and there is no background tiling; neighbours settled by i38) (7 of 8 neighbour tables still open in FACTS 624) |
| options.go:11, :156, :164, :212, :291 | control art, label align, title y, bottom slots | not settled this session; title bar font is `Goudy_bold_18` (i28). Remap category ranges: i30d G8 [C] |
| rtscmd.go:16, :39, :111, :135, :143 | readout, classes, cursor hot spot | not settled: cursor sprites `Point00..05` exist in data; draw site not walked |
| text.go:119 | `%Nd` column width | not settled: formatter `0x5A4C30` not read |
| victory.go:28-262 (9 markers) | stage timer, row ids, grade, rewards | not settled except the open rule (i30d G6 [C]) and fonts (i28) |
| screens.go:114, :123 | stand-in fills, row helper | Go-only helpers; no original counterpart |

---

## 3. Inventory leftovers

### 3.1 `0x717A90` gate

**ANSWER [C].** `0x717A90(x, y, z)` on the minimap object: returns 1 when the minimap is off
(`+0xE == 0`) or the stage is invalid; 0 when the bound hero (`+0x13`) is invalid; otherwise
`|ftol(x - heroX)| < ex/2 && |ftol(y - heroY)| < ey/2` with `ex, ey` = the zoom-0 window extents
(`info+0x21`, `info+0x25`). So the inventory handler (and callers `0x6F9B60`, `0x432300`) require
the unit to be inside the zoom-0 minimap window around the hero.

**EVIDENCE.** Disassembly `0x717AEE..0x717B5A`: `fld [x]; fsub [hero.x]; ftol; abs; cmp (ex - sign)>>1`.

**Go spec.** `func (m *Minimap) InWindow(x, y float32) bool` with the rule above; use it in the
inventory input gate.

### 3.2 `0x495F40` give / add item to a unit

**ANSWER [C structure, S container identity (hidden ECX)].**
`0x495F40(itemId, level, count, unit, a5, a6, a7, noMerge)` returns 0 = refused, 1 = stored,
negative = `-(count left over)`. By item record (`[0]` class, `[1]` type):
- class 7, 0xF, 0x10, 0x13 (stackables): room = free bag cell (two containers tried) or the sum over
  same-id stacks of `MaxQuantity - quantity`; refused when there is no cell and room < count;
  otherwise stacks are topped up, then new stacks made (`0x4577A0`, twice).
- type 0xD..0x12 (ammunition): count < 0 -> placed directly, return 1. Else, when the ammo slot
  (`+0xE`) is empty and the bow slot (`+0xA`) is empty or holds the matching bow (0xB for 0xD-0xF,
  0xC for 0x10-0x12): equip `min(count, MaxQuantity)` (`0x4973A0`), remainder continues; a same-id
  ammo slot is topped up (`0x456D60`); the rest goes to bag stacks; refused when nothing fits.
- type 8, 9, 10 (melee): `UsableUnit (+0x255)` is 0 or the unit's type and the hand slot is empty ->
  equip (`0x4970C0`, flag 1 for type 8) and attach the model (`0x50A480`); otherwise first free bag
  cell (`0x4976E0`), second container as fallback; else 0.
- type 0xB, 0xC (bow): usable, bow slot empty and ammo slot empty or compatible -> equip
  (`0x497270`); otherwise bag; else 0.
- class 9 (belt): usable and a belt cell is free -> `0x4975D0`; otherwise bag; else 0.
- any other item: returns 1 without storing.
- `item+0x25B != 0` (unique): `0x472620(itemId)` on success.

Free-cell search `0x4575A0(w, h, ...)`: pages, then rows top to bottom, then columns left to right;
first position where the `w x h` block is empty (`0x4574A0`).

**Go spec.** Port as `Inventory.Add(item, level, count) (left int, ok bool)` with the order above.

### 3.3 `0x512830` drop to ground

**ANSWER [C].** Up to **10** attempts. Each: offset `x = -(unit radius) - (item model radius) - 15.0`
(unit radius by shape kind `type+0x1C3`: 1 `+0x1D3`, 2 `+0x1D7`, 3 `+0x1FB`; item model radius by
`model+0xB8`: 1 `+0xC8`, 2 the larger box extent, 3 `+0xF0`), rotated by a random whole angle
`rand(360)` degrees, transformed by the unit's matrix, then tested on the walk mesh (`0x6AE8E0`).
First success: `z = ground height + 0.2`, the world item takes the unit's heading and nation, a
0x52-byte pickup record is attached; returns the item id. All 10 fail: the spawned item is deleted
(`0x49F370`), returns 0.

**Go spec.** `for i := 0; i < 10; i++ { a := rand.Intn(360); p := unit.Transform(rotZ(a) * vec(-(ru+ri+15),0,0)); if nav.On(p) { place(p, groundZ+0.2); return true } }; return false`.

---

## 4. i30d items

### 4.1 Minimap gold marker (`0x71ABA0`)

**ANSWER [C].** A filled quad of 2x2 px, corners `(px - 1.0, py - 1.0)-(px + 1.0, py + 1.0)`
(`0x9CF784 = 1.0`), layer 10, colour **(255,255,0, alpha 0xCC)** (`DAT_00A6A5A4`, set at
`0x70E0F0`). Sibling colours: `DAT_00A6A5A0` = (255,255,255,0xCC), `DAT_00A6A5A8` = (255,0,0,0xCC).
Position per rotation `r = +0x2B & 3`, with `mx, my` the window pixel coordinates:
0 `(W-211 + mx, 10 + my)`; 1 `(W-211 + my, 210 - mx)`; 2 `(W-11 - mx, 210 - my)`;
3 `(W-211 - my + 199.5, 10 + mx)`. Gates as in i30d G4.

### 4.2 Territory ping stamp writer (`0x4E4BB0`, caller `0x4E5FC0`)

**ANSWER [C].** One territory per call, round robin (`this+0x1D`, wraps at the territory count).
For a territory with owner `+0x38 != -1` and `+0x45 == 0`: `intruded` = some live unit with
`+0x22 < 4`, nation different from the owner, type class `+0x118` not 2 or 7, type `+2` not 0, 8, 9,
not dead (`0x432B90`), not hidden (`0x42D0E0`), standing inside one of the territory shapes
(rectangle, circle, convex quad, the same shapes as the fog reveal). Non-neutral intruders are
ignored when the owner's controller record has kind 4. On the rising edge (`+0x46` was 0) the stamp
`+0xDC = game clock`; then `+0x46 = intruded`.
The first half of the same function handles the hero entering / leaving a territory (flag `+0x47`,
messages by settlement kind `+0x26` through `0x4DD720..0x4DD860`, at most one per 4000 ms).

**Go spec.** `Territory.Intruded bool; PingStamp int64`; scan one territory per tick; minimap ping
is active while `Intruded && clock - PingStamp < 60001` (i30d G4 animation).

### 4.3 Victory open, brief voice-over, remap ranges

Settled [C] by i30d G6, G7, G8; nothing to add. Not re-derived.

### 4.4 Edit box (save name entry)

**ANSWER [C].** Created by the save menu ctor: `0x62D4F0(x1 = 286, y = 723, x2 = 738, buffer = menu+0x449D, capacity = 64, font = Goudy14(22) white)`.
It moves with the entry frame (4 lines above: 723 -> 671). Behaviour: i30c gap 6 (keys, width limit
`textWidth < x2 - x1 + 1 = 453`, Shift selection).

**Go spec.** Name limit = 63 characters **and** rendered width < 453 px.

### 4.5 Overhead HP bar / name, attention pop-up

Geometry and colours are [C] in i30b G4 / G5 (FACTS 538-540). Not re-read; the open sub-items stay
open: name label text colours (argument order of `0x5215F0`), and the pop-up's computed alpha.

---

## 5. SMS ticker, level-up banner, Joan's portrait, popup font

- **SMS ticker.** Geometry and motion are [C] in i22 addendum B3 (bar (0,516), text y 518, in-speed
  2700). New: the bar sprite's table is `QSAVE` (section 2). Text font and tint unchanged (i28).
- **Level-up banner.** Section 2 rows; all per-state timings are now [C].
- **Joan's dialog portrait.** `0x639B40` (called from `0x63CDC0` after the speaker's unit code
  `unitType+4` is copied): empty code -> no portrait name; a code matching no entry -> **`FLINF`**.
  No entry and no string for Joan exists in that function; draw `0x63B830` puts `ICON_1`, `ICON_2`
  and then the portrait at (28,689), layer 5, table `MESSAGE`, unless the name is `!NONE`.
  [C] for the code path. [S] for the visible result: confirm with a frame capture, because the data
  holds unused-looking `joan1..3` sprites in `MESSAGE`. Go returns "" for unknown names
  (`portrait.go:41`); the original returns `FLINF`.
- **Popup font.** `Goudy14(22) white` by default; the two help popups override (1.3). [C]

---

## 6. Not settled (and what settles it)

- Save menu: which handler shows SAVE / LOAD / DELETE / CANCEL / CONFIRM (walk `0x74F230` with the
  ECX filter; widget offsets: BACK `+0x38CC`, SAVE NEW `+0x286E`, LOAD `+0x2EFA`, SAVE `+0x2BB4`,
  DELETE `+0x3240`, CANCEL `+0x3586`, CONFIRM `+0x3C12`, CANCEL `+0x3F58`, spinner `+0x20E8`,
  slots `+0x2C + i*0x346`).
- In-game menu row labels set at open (`0x6F43E0`).
- Buy `o_out` / `c_out` roles; selling path.
- HUD HOLD / RESUME branch in `0x6F9B60`.
- Game over stage timing (`0x6B7160`), loading alpha ramps (`0x756430`), victory stage timer and
  grade (`0x72A620`), options control art, RTS cursor hot spot, `text.go` `%Nd` width, minimap
  background tiling.
- Readers of `des\strategic_1..16.txt`; purpose of the 611x468 popup of `0x736120`.
- Credits / intro / ending leftovers: none examined.

---

## 7. FACTS lines to add / correct

- i32: generic popup 0x6D3940/0x6D3CB0: table GPOPUP; flags bit0 OK (Enter) bit1 Cancel (Esc) bit2 third, result +0x444; title +4 [0x40], body +0x44 [0x400], size +0x44C/+0x44E (-1 auto), fonts +0x450/+0x454 default Goudy14(22) white; auto W 456 or titleW(wrap 360)+96, min btnRow n*189-17+96; H = 48 + title(h+20) + body(lines*lineH-2+2*lines, +20 with buttons) + 36 with buttons; 48 px nine-patch FRAME_*; buttons b_ot/b_dw/b_ov 172 wide at y+h-60, screen x (473-n*189)/2+284+i*189; texts G_POPUP 1-3 | 0x6D3CB0 | C | i32#1.2
- i32: help popups: siege 0x73A320 DES\siege_help.txt title OBJMENU 74 width 607; workshop 0x6EC480 DES\workshop_normal_help.txt (place+0x79==0) or workshop_resource_help.txt, title WORKSHOP 19, width 610; flags 4, body Goudy12 Bold Black, title goudy_bold_14; siege rows 0..5 BATTERRAM, CROSSBOW, BOMBARD, CANNON, FAUCONNEAU, TREBUCHET -> DES\battering_ram/crossbow/bombard/cannon/fauconneau/trebuchet.txt | 0x73A320,0x6EC480 | C | i32#1.3
- i32: save menu paging = spinner 0x6B29B0 type 2 at rest (116,236): PAGE_OT/PAGE_OV 464x52 (COMMELE2), text centred Goudy14(22) white, aw_l_* (151,247), aw_r_* (506,247); entries 'PAGE i OF n' (corrects Go arrows at y 652) | 0x6B29B0,0x6B23B0,0x751750 | C | i32#2
- i32: save menu buttons 150x30 y 712: BACK(19) 437 load page / 612 save page, SAVE NEW(9) 262; SAVE(1)/LOAD(2) 237, DELETE(3) 437, CANCEL(5) 637; CONFIRM(4) 262, CANCEL(5) 612; description entry lifts 52 px (712->660) at 500 px/s; edit box 0x62D4F0(286,723,738, cap 64, Goudy14(22) white) | 0x74CB10,0x751750,0x74F230 | C positions, S which state shows the second group | i32#2
- i32: level-up banner 0x6FFED0 timings: state 5 cross-fade 300 ms (LEVELUP3 out, LEVEL1 in), state 9 fade-out 300 ms, states 2/3/6/8 one frame, 4/7 hold > 2199 ms; digits sprites L<d>_<1|2|3> 80 px pitch from x 1024; sprites in table MGEXP (corrects Go 500/500 and MAINGAME) | 0x6FFED0 | C | i32#2
- i32: SMS bar QLC_BAR is in INTERFAC.SET table QSAVE (no SMS table exists) | 0x6E4F10 | C data | i32#2
- i32: dialog portrait 0x639B40: empty unit code -> none; unknown code -> FLINF (Joan has no entry); drawn at (28,689) layer 5 after ICON_1, ICON_2 unless '!NONE'; MESSAGE holds joan1..3 that no exe string names | 0x639B40,0x63B830 | C code, S visible result | i32#5
- i32: 0x717A90(x,y) = minimap off or stage invalid -> 1; hero invalid -> 0; else |x-heroX| < ex0/2 and |y-heroY| < ey0/2 (zoom-0 extents) (corrects i29 'alive / reachable') | 0x717A90 | C | i32#3.1
- i32: 0x495F40 add item to unit: returns 0 refused, 1 stored, -(left over); stackable classes 7/0xF/0x10/0x13 merge then new stacks; ammo 0xD..0x12 equips to an empty ammo slot when the bow matches, tops up, rest to bag; melee 8/9/10 equips an empty hand else bag; bows 0xB/0xC likewise; class 9 belt then bag; free cell 0x4575A0 = page, row, column first fit; unique +0x25B -> 0x472620 | 0x495F40 | C structure, S containers | i32#3.2
- i32: 0x512830 ground drop: 10 tries, offset -(unit radius + item radius + 15.0) rotated rand(360) deg in unit space, walk-mesh test 0x6AE8E0, z = ground + 0.2; all fail -> item deleted, returns 0 | 0x512830 | C | i32#3.3
- i32: minimap gold marker = 2x2 px quad (centre +-1.0) layer 10 colour (255,255,0,0xCC) DAT_00A6A5A4; sibling colours A6A5A0 white, A6A5A8 red, alpha 0xCC | 0x71ABA0,0x70E0F0 | C | i32#4.1
- i32: territory ping stamp writer 0x4E4BB0 (caller 0x4E5FC0): one territory per call round robin (+0x1D); +0x46 = a live foreign unit (class not 2/7, type not 0/8/9, not hidden) stands inside a shape; rising edge stamps +0xDC = clock; first half = hero enter/leave messages, 4000 ms throttle, flag +0x47 | 0x4E4BB0 | C | i32#4.2
- Correct FACTS 624 (Open i9/i10): popup font, level-up banner timing, Joan's portrait entry and SMS table are closed by i32; still open: dialog gate DAT_00A5D38B, 7 of 8 minimap neighbour tables, MINIINFO filtering.
- Correct FACTS 631: the 0x717A90 gate meaning is C (inside the minimap window), see i32#3.1.
- Correct FACTS 633: 0x495F40 and 0x512830 internals are no longer U, see i32#3.2, 3.3.
