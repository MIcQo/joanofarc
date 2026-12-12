# i29 - Inventory screen and F1 character card: full behaviour, and what the Go port lacks

Sources: text dump (`dq.py`) of `0x6D65D0` (inventory ctor), `0x6D6740` (draw), `0x6D8AC0` (per-frame input), `0x6DDF10/0x6DE060/0x6DE200/0x6DE4D0/0x6DE590/0x6DEA60` (helpers), `0x6F7780` (card input), `0x6F7E90/0x6F7F20` (close / page select), `0x6EF3D0/0x6EF9E0/0x6F0A90/0x6F0FE0/0x6F1460` (combo page), `0x6B8DB0` (tooltip), `0x4A0160` (item loader, for field names). Already [C] and not re-derived: card geometry (i2 3.1), zone geometry (i2 3.2), icon files and tooltip text fields (i9 Q4), fonts (i9 Q1.3), equipment object layout (i16 Q5.1), potions (i16 Q5.4), page dispatcher and pause (FACTS 460-463).

All coordinates are absolute 1024x768 pixels (the inventory is NOT centred; only the "outside the panel" test uses a fixed 800x600 rect). Mouse = virtual cursor `DAT_00A516C4/C8`.

## 0. Surprises and corrections (read first)

1. **There is one page toggle button, not two.** A single button at (246,19) is re-created on each switch: while the inventory is shown (`this+0x21 = 1`) it carries `CB_OT/CB_DW/CB_OV` ("go to combos"); while the combo page is shown (`+0x21 = 0`) it carries `WP_OT/WP_DW/WP_OV`. Go draws two buttons (246 and 298) - the second is invented (`charcard.go:127` [H]).
2. **`#M` is the hovered variant, not the held one** (corrects i2 3.2 and i9 Q4). The held item is drawn with the plain icon; the item under the cursor (when nothing is held) gets `<Code>#M`.
3. **The numbers on items are not all stack counts** (corrects i2 3.2 "`4DCE00(quantity - maxStack + 1)`"): bag items show the count when `count >= 2` or the item is ammunition; otherwise enhancers (class 9) show `INVENT 1` "Lv%1d" with `level - MinLevel + 1`. The enhancer belt always shows the Lv text.
4. **The second list of the combo page is the learnable-skill list with LEARN buttons and costs**, not "equipped-item stats" (corrects i9 Q4); the red text in a combo row is the bound key name(s), not damage multipliers and not a "not enough points" colour (corrects i22 sec 5).
5. **The Go card has no inventory at all**: `cardModel` (`internal/engine/hud.go:252`) never fills `CardModel.Inventory`, and the card's only input is Esc (`hud.go:429`). Every interaction below is missing.
6. Two interaction modes exist: **drag** (hold >= 500 ms, release drops) and **click-carry** (click <= 200 ms picks up, the next click places). The card cannot be closed or switched while an item is on the cursor.
7. Using an armour item consumes it even when it is not better than the worn one.
8. Drop highlight colour is white alpha 0x40 (`0x6D6570`: `0x42A260(0xFF,0xFF,0xFF,0x40)` -> `DAT_00A6A550`).

---

## 1. Inventory

### 1.1 Object, load, open/close, pause

**ANSWER [C].** The inventory object (ctor `0x6D65D0`) holds:

| off | meaning |
|---|---|
| +0x00 | `INVENT` table handle (load `0x6D6680`, release `0x6D66F0`) |
| +0x04 | pointer to the card's table (`IUNITATT`; `PANEL` is drawn with `DAT_00A563A0`) |
| +0x08 u8 | hold state: 0 none, 1 pressed, 2 carried (click mode), 3 dragging, 4 place-on-release |
| +0x09 i32 | ms the button has been held; +0x0D i32 press timestamp |
| +0x11 u8 | origin zone of the held item (0xFF none); +0x14/+0x15 origin col/row |
| +0x12 i16 | held item id (0 = nothing) |
| +0x16 i8 | held count; +0x17 i32 held level; +0x1B/+0x1F/+0x23 the entry's three extra dwords (entry +6/+0xA/+0xE) |
| +0x27 i16 | hovered item id; +0x29 i32 its level; +0x2D i16 hovered zone; +0x2F i16 hovered container index |
| +0x31/+0x33 i16, +0x35 i32 | last cursor position and the time it last moved (tooltip delay) |

Zone ids (origin `+0x11` and hover `+0x2D`): 1 = weapon slot B (`equip+6`), 2 = weapon slot A (`equip+2`), 7 = bow (`+0x0A`), 8 = ammo (`+0x0E`), 9 = enhancer belt (`+0x12`), 10 = personal bag (`+0x16`), 11 = troop bag (`+0x1A`). (3..6 = weapon sets 2 and 3 of `0x50C4F0`, handled only by the return-to-origin switch, never produced by the UI.)

Open: F1 = page 2 of the dispatcher `0x6F5A70` -> `0x6F7F20(1)` selects the **inventory** page (`+0x21 = 1`, button `CB_*`). Close `0x6F7E90`: clears the open flag `+0x6AE`, restores the game speed saved in `DAT_00A500D0` when `DAT_00A500D2 == 0` (the card pauses the game, FACTS 460), clears the shown unit `+0x6AF`. Close/switch/attribute clicks in `0x6F7780` run only when `0x6DE1D0()` is true, i.e. **inventory hold state `+8 == 0`**; Esc is `DAT_00A51D5E == 0x1B`.

Unit shown = card `+0x6AF`; a left press inside the world rect `DAT_00A48868..74` on a unit whose `+0x104 > 3` switches the card to that unit (`0x6FFD90(x,y)` picker; **correction 2026-12-12 (i54): 0x6FFD90 is the HUD hero-strip portrait picker, not a world picker**), and forces the inventory page when `0x42FF90(unit) == 0`.

Input gate of the whole inventory handler: `0x432B90() == 0`, `unit+0x2F == 0` and `0x717A90(unit pos)` true [corrected by i32 3.1: `0x717A90` = the point lies inside the minimap window around the hero (zoom-0 extents), C].

**Go spec.** One `invState{hold uint8; heldID, heldCount, heldLevel; origin zone,col,row; hoverID, hoverZone, hoverIdx; lastMoveMs}` per card. `closePage` and the toggle must be ignored while `hold != 0`. Go today: `hud.go:429` only Esc; nothing else.

### 1.2 Grids, cell mapping, footprints, capacity

**ANSWER [C].** Cell pitch 40 px. An entry in a container is `{+0 i16 id, +2 i16 count, +4 i16 level, +6/+0xA/+0xE dwords, +0x12 i8 w, +0x13 i8 h, +0x15 i8 col, +0x16 i8 row}`; the footprint comes from the item record `+0x24` (`Width`) / `+0x26` (`Height`) of `item.res` and is copied into the entry when it is placed (`0x4576F0`). `MaxQuantity` = item `+0x2C`.

| zone | container | cells | hit rect (inclusive) | cell (0,0) hit origin | icon origin |
|---|---|---|---|---|---|
| weapon area (2 slots) | `equip+2`, `equip+6` | - | (351,60)-(511,220) | - | slot A (343,52), slot B (423,52) |
| bow | `equip+0x0A` | - | (351,298)-(431,460) | - | (343,290) |
| ammo | `equip+0x0E` | - | (468,304)-(508,464) | - | (460,296); count text (468,304) |
| enhancer belt | `equip+0x12` | 4x1 | (351,544)-(510,583) | (351,544) | (343 + 40c, 536 + 40r) |
| personal bag | `equip+0x16` | 6x8 | (538,62)-(778,382) | (538,62) | (530 + 40c, 54 + 40r) |
| troop bag | `equip+0x1A` | 6x4 | (538,422)-(778,582) | (538,422) | (530 + 40c, 414 + 40r) |

Icons are drawn 8 px up-left of the hit cell. Cell under the cursor for a click: `col = (mx - x0)/40`, `row = (my - y0)/40`; the entry covering a cell is found by `0x458170(col,row)` (last index first: `col in [e.col, e.col+e.w-1]`, same for rows).

Target cell for a carried item in a bag (`0x6DE200(w,h,&c,&r,bag)`): outside the bag rect -> (-1,-1); else
`c = (mx - ((w-1)*40)/2 - 538)/40`, `r = (my - ((h-1)*40)/2 - y0)/40` (C integer division, truncating toward zero); `c < 0 -> 0`, else `c + w > 5 -> c = 6 - w`; `r < 0 -> 0`, else `r + h > rows-1 -> r = rows - h` (rows 8 / 4). The belt uses the plain `(mx-351)/40, (my-544)/40` (no centring).

Fit test `0x4574A0(w,h,_,c,r,ignoreIdx)`: inside the container's cols/rows (`+0x36/+0x3A`) and every covered cell empty (or owned by `ignoreIdx`). Single-overlap test `0x6DE060`: returns the index of the one entry overlapped by the footprint, 0 when none or when two different entries are overlapped.

**Go spec.** Go's `invZones` icon origins are right; add the hit origins (icon + 8). `InvItem` needs `W,H,Level,Count,ID` and the zone enum must distinguish weapon A/B. Use the entry's stored w/h when present, item `Width/Height` otherwise.

### 1.3 Draw order (`0x6D6740`)

**ANSWER [C].**
1. `PANEL` (324,8) layer 1, `INVENTBG` (340,32) layer 1.
2. Weapon A icon (343,52), weapon B icon (423,52), bow (343,290), ammo (460,296), then belt, personal bag, troop bag entries (each container iterated from the last index down to 1, skipping empty slots).
3. Icon = whole texture `ITEM\<Code>` (`0x6DDF10`: `"ITEM\\" + name`, loaded and released per draw, white tint, layer 1; files per i9 Q4). `Code` = item `+0x10`. If the item's Name (`+0x14`) equals `Saint-Catherine-de-Fierbois` the icon is `JOAN_SWORD_LV10`, plus `_<d>` where `d = strlen(Code) - strlen("JOAN_SWORD_LV10")` as a digit when non-zero (applied to weapon A, both bags and the held item; not to weapon B, bow, ammo, belt).
4. Hover variant: append `#M` when `hover id != 0` and the hover zone matches (weapon A: zone 2; weapon B: zone 1; bow 7; ammo 8; belt 9 / bag 10 / troop 11 with `hover index == entry index`).
5. If an item is held (`+0x12 != 0`): drop highlights (filled rect `0x632A70`, colour white alpha 0x40, layer 1), then the held icon at `(mx - (w*40)/2, my - (h*40)/2)`:
   - weapon area (351,60)-(511,220) when the cursor is strictly inside (350..512, 59..221 exclusive) - no item-type test;
   - bow rect (351,298)-(431,460) when inside and held type is 0xB/0xC;
   - ammo rect (468,304)-(508,464) when inside and held type is 0xD..0x12;
   - personal / troop bag: the footprint rect `(538 + 40c, y0 + 40r)-(538 + 40(c+w), y0 + 40(r+h))` when the target cell is valid and either the footprint is free or exactly one entry is overlapped;
   - belt: footprint rect at the cursor cell when held class is 9.
6. Texts (layer 1, font per i9 Q1.3 = `font_verdana_10_gold`, drawn after the held icon):
   - ammo slot: `count` at (468,304);
   - personal and troop bag entries at the hit-cell origin `(538 + 40c, y0 + 40r)`: if `count >= 2` or item type is 0xD..0x12 -> the count (`0x4E1360`); else if item class (`+0`) is 9 -> `INVENT 1` "Lv%1d" with `level - MinLevel(+0x36) + 1`; else nothing;
   - belt entries at `(351 + 40c, 544 + 40r)`: always the Lv text.
7. Item tooltip, when something is hovered and nothing is held (no delay): `0x6B8DB0(mx, my, title = item Name(+0x14), body, layer 1)`. Body: if `Description (+0x20)` is null -> only the hint (below), or `" "` when there is none; otherwise `0x5A4C30(Description, vals)` with `vals = [0x4A41C0(item, hoverLevel), each secondary effect value + inc*(hoverLevel - MinLevel), each requirement V + I*(hoverLevel - MinLevel)]`, then `"\n\n" + hint`. Hint by item: class 7 -> `INVENT 12` (eat); class 0x10 -> `INVENT 13` (equip); class 0x13 -> `INVENT 14` (insert cross); type 0x23 -> `INVENT 15` (view).
8. Heading tooltips, when nothing is hovered or held and the cursor has been still for more than 250 ms: (342,26)-(520,46) `INVENT 2/3`; (342,272)-(520,292) `4/5`; (342,511)-(520,531) `6/7`; (539,35)-(799,55) `8/9`; (539,395)-(799,415) `10/11`.

Tooltip box `0x6B8DB0` [C]: width 248; height = wrapped body height (wrap width 221, line spacing 2) + 60; x = `mx`, or `W - 248` when `mx + 248 > W`; y = `my`, or `H - height` when it would cross the bottom; nine-patch `des_p_ul/u/ur/l/c/r/bl/b/br` (edges stretched between corners); title box `(x+20, y+8)-(x+228, y+40)`, body box `(x+13, y+44)-(x+235, y+44+bodyH+3)`; fonts Goudy12(18) yellow / black (i9 Q1).

**Go spec.** `buildInventory` must: use the `ITEM\<Code>` textures (not `INVENT` sprites), draw the count/Lv text at icon+8 with the rule of step 6 (Go: only `Stack > 1`, at the icon origin, `charcard.go:207`), apply `#M` to the hovered item (Go has no hover), draw the highlights and tooltips. Gold is not part of the inventory panel; it is the card's `coins*` + number at (264,210) (already built).

### 1.4 Mouse model (`0x6D8AC0` head)

**ANSWER [C].** Event predicates: `0x5940F0(rect,0)` = left press, click count 1, inside rect; `0x594900(rect,0)` = left release inside rect; `0x594A10(0)` = left release (anywhere); `0x594D30(0)` = left release that ends a short click (release - press <= 200 ms, count 1); `0x595AA0(0)` = left button currently down; `0x594700(1)` / `0x5945D0(rect,1)` = right press (inside rect).

Per frame: if left is down and state == 1, `held ms = now - pressTime`, else 0; `held ms >= 500 -> state 3` (drag); state 1 + short-click release -> state 2 (carried); state 2 + short-click release -> state 4 (place now). Hover fields are reset every frame. When nothing is held at the end of the left-press phase the state returns to 0.

**Go spec.** Implement exactly this small state machine with the real-time clock (`DAT_00A500B2`, runs while paused).

### 1.5 Pick-up (left press, nothing held)

**ANSWER [C].** Each press sets state 1 and the press time, then:
- weapon area: slot B present -> take it (origin 1, count 1, level/extras from the entry, `0x50C430(1,1)` unequips); then slot A present and `mx <= 351 + A.w*40` -> take it (origin 2, `0x50C430(1,0)`). (The UI never lets both slots be filled, see 1.6.)
- bow rect: bow present and `mx <= 351 + bow.w*40` -> take (origin 7, count = entry count, `0x497350`).
- ammo rect: ammo present -> take (origin 8, count = entry count, `0x497440`).
- personal bag / troop bag / belt: entry under the cursor cell -> take it whole (origin 10 / 11 / 9, origin col/row remembered), remove it from the container (`0x457EC0`).
Every pick-up calls the sound helper `0x6DE4D0(id)`.

### 1.6 Drop (item held, state 3 or 4, left release inside a rect)

**ANSWER [C].** `type` = item `+2`, `class` = item `+0`, `usable` = item `+0x255` (`UsableUnit`, 0 = anyone) compared with the unit type `unit+0x3B`.

- **Weapon area**: needs type 8, 9 or 10 and `usable` ok, else nothing happens (item stays on the cursor). Types 9 and 10 go to slot A (`0x50C4F0(1,0,...)`), type 8 to slot B (`0x50C4F0(1,1,...)`). Own slot filled and the other empty -> swap (old weapon becomes the held item, state 4). Both empty -> equip, clear. Any other combination (the other slot filled) -> nothing. So at most one of the two slots is ever filled through the UI.
- **Bow**: needs type 0xB or 0xC, `usable` ok; if ammo is equipped it must match (bow 0xB with ammo 0xD/0xE/0xF, bow 0xC with ammo 0x10/0x11/0x12). Empty -> equip (`0x497270`); filled -> swap (state 4).
- **Ammo**: needs type 0xD..0x12; if a bow is equipped it must match (0xD..0xF need bow 0xB; 0x10..0x12 need bow 0xC). Empty -> equip (`0x4973A0`). Different id -> swap (state 4). Same id -> merge: if `held + slot > MaxQuantity`, `held -= MaxQuantity - slot`, slot = MaxQuantity, state 4 (rest stays held); else slot += held, clear. (`UsableUnit` is not tested for ammo; level is ignored in the merge.)
- **Personal bag / troop bag**: target cell from `0x6DE200`; invalid -> return. Footprint free -> place (`0x4976E0(..., c, r, bag)`), clear. Else exactly one overlapped entry: same id and same level -> merge up to `MaxQuantity` (rest stays held, state 4), otherwise swap (remove it, place the held item at the target cell, the removed entry becomes held, state 4). Two or more overlapped -> nothing.
- **Belt**: needs class 9 and `usable` ok. Cell = cursor cell; fits -> place (`0x4975D0`), clear; else an entry under that cell -> swap (state 4). The enhancer requirement gate `0x4A42F0` is not applied here (only in the effect query, i16 Q5.2).
- **Another unit** (release anywhere, checked after the rects): `0x6FFD90(releaseX, releaseY)` picks a unit (**correction 2026-12-12 (i54): 0x6FFD90 is the HUD hero-strip portrait picker (this = 0xA4D618); a portrait hits within radius 36 of its centre (115 + 92*i - 800 + W, H - 58), i = 8 - n + k**); it must have `+0x104 > 3`, pass the same gate as 1.1, and `0x495F40(id, level, count, unit, ...)` must accept the item -> sound, clear. If a unit was hit but refused: in state 3 the item returns to its origin, otherwise it stays held.
- **Ground**: release outside the rect (0,0)-(800,600), no unit hit, item `CanDrop (+0x25C) != 0` and `0x512830(id, level, count, ...)` succeeds (spawns the world item near the unit) -> clear.
- **Anything else**: in state 3 (drag) the item returns to its origin zone (`origin 1/2` re-equip, 7 bow, 8 ammo, 9/10/11 back to the origin col/row if it still fits, otherwise it stays held); in state 4 it simply stays on the cursor.

Successful placements call `0x6DE4D0(id)` (sound).

### 1.7 Right click

**ANSWER [C].**
- **Item held**: return it to its origin zone (same rules as the drag fallback: `usable` must still match; bow/ammo compatibility is re-tested for origins 7/8; bag/belt origins need the origin cell free), then clear. Works in any state.
- **Nothing held, inside the personal bag or the troop bag** (the belt and the equipment slots have no right-click action), entry under the cursor:
  - type 0x15 (red): `0x50B4F0(unit, item, 0, 1)`; on success HUD refresh `0x703750(hero)`, `count--`, remove at 0.
  - type 0x17 (blue): `0x50BA00(unit, item, 0, ignoreFull)` with `ignoreFull = 1` from the personal bag and `0` from the troop bag (asymmetry is in the code); EP mirror `_DAT_00A4D63C = unit EP`; `count--`.
  - type 0x19 (all): `0x50BCD0(unit, item, 0, 1)`; `count--`.
  - class 0x10 (armour): if `usable` is 0 or equals the unit type: when `unit+0x15D < item+0x56` (Defense) set `+0x15D = item+0x56`, call `0x511060(item+0x4E)` (model variant) and `+0x15F = item+4`; the entry is removed in both cases.
  - class 0xF and type 0x23 (letter): `0x6E0B70(id)` then `0x6E0900()` open the letter view.
  - `CombineItem (+0x257) != 0` and `ResultItem (+0x259) != 0`: `0x6DE590(unit, item+4)`; when it succeeds the entry is removed. `0x6DE590`: the combine target (looked up by `0x6DEA60`, for the Fierbois sword any carried copy) is replaced by the result item at its MinLevel wherever it is (equipped weapon slot A/B, personal bag, troop bag, same cell); for the Fierbois sword a message `0x4AD710(0x4DD5E0(name))` is shown.

### 1.8 Hover (nothing held)

**ANSWER [C].** Weapon area: slot B if present, else slot A, hovered when the cursor is inside `(351,60)-(351 + w*40, 220)` (zone 1 / 2); bow inside `(351,298)-(351 + w*40, 460)` (zone 7); ammo rect (zone 8); bags and belt: the entry under the cursor cell (zones 10, 11, 9, with its index).

### 1.9 Sounds, keys, pause, heading buttons

**ANSWER [C].** `0x6DE4D0`: UI sound by name (`0x4CEEF0`): types 8/9/10 `IE_SWORD`, 0xB/0xC `IE_BOW`, 0xD..0x12 `IE_ARROW`; every other item is silent. Potions play their own sound inside the handlers (item `+0x231`, i16 Q5.4). Keys: F1 toggles the card (opens on the inventory page), Esc closes; there is no key for the page toggle and no keyboard use of items inside the card (F3/F4 are the in-game quick-use keys). The game is paused while the card is open. The "weapon heading" rects are tooltip areas only (1.3 step 8); they are not buttons or tabs.

**CONFIDENCE.** C for everything read from `0x6D6740/0x6D8AC0` and helpers; S for the names of item classes/types (numeric ids are C; names follow the STD.SET `ITEMTYPE`/`ITEMCLASS` order and the `INVENT` hint texts), for the container behind each hidden-ECX loop (matched by its pixel origin), and for the meaning of the `0x432B90/0x717A90` gate. U: the internals of give-to-unit `0x495F40` beyond "fits or merges" and the ground-drop placement search of `0x512830`.

---

## 2. Combo page (`0x6EF9E0` draw, `0x6F0A90` input, `0x6F0FE0` list build, ctor `0x6EF3D0`) and the rest of the card

### 2.1 Combo page

**ANSWER [C structure and geometry, S table attribution].** Tables: `IATTCOMB` and `COMMELE` (load `0x6EF8D0`). Layer 2.

Lists are rebuilt every draw (`0x6F0FE0`) from the global skill table (`0x531360` count, `0x5313A0(i)` entry `{item, slots +2, taken +4, learned +6}`, definition `0x50D240(item)`: `+0` kind, `+0x25` display name, `+0x46` code, `+0x5B` cost, `+0x5D` prerequisite code), first sorted by display name (`0x6F1460`, ascending `strcmp`). Only kinds 9..0x10 are listed:
- **Known list** (10 visible rows, scroll offset `+0x427F` driven by the scroll-bar widget): entries with `slots == taken`.
- **Learnable list** (3 visible rows, scroll offset `+0x44E0`, total `+0x44E2`, arrows enabled when total >= 4): entries with `slots > 0 && slots != taken` whose prerequisite is empty or is the code of an entry with `slots == taken`.

Widgets (ctor): per learnable row i (0..2) a `LEARN_OT/DW/OV` button at (726, 471 + 40i) and an `ATT_OT/ATT_OV` row backdrop at (348, 468 + 40i); per known row i (0..9) a `LIST_OT/LIST_OV` backdrop at (349, 105 + 28i); one `ADD_OT/DW/OV` button (placed at (695, 108 + 28i) on the hovered known row); `SBUP_OUT/DW/OV` at (448,420) and `SBDW_OUT/DW/OV` at (648,420) (learnable-list scroll); a scroll bar for the known list (`SRBAR` at (744,105)).

Draw: `PANEL` (324,8); `SRBAR` (744,105); row backdrops; heading sprite `BG` (344,32) (`DAT_009DE028` = "BG") drawn last. Known row i: name at (352, 110 + 28i) in the default tint; for kinds 0xB..0xE the name is followed by `" ("`, the bound key name(s) in red (255,51,51) and `")"`, each piece placed after the measured width of the previous one. Keys come from `0x4CB5B0(device, action)` with `device = DAT_00A5B9F8` (or `DAT_00A5B9FC` when it is 4): kind 0xB -> action 0xC; kind 0xC -> device 1: `ATTCOMB 2` text, otherwise action 4, `"+"`, action 4 again; kind 0xD -> device 1: action 0xD, `"+"`, action 0xE, otherwise action 0xF; kind 0xE -> action 0x12. The level (`learned`, entry `+6`) is centred in the box (617, 105 + 28i)-(740, 127 + 28i). Learnable row k: name at (352, 470 + 40k), cost text `ATTCOMB 1` formatted with `def+0x5B` right-aligned at (706, 473 + 40k).

Hover: the known row whose stored rect contains the cursor becomes `+0x44DE`; the ADD button is shown on it only when `learned < 10` and `unit+0x12A` (combo points) `!= 0`.

Input: ADD click -> `0x50D640(8, 0, entryIndex)`: `learned++`, `unit+0x12A--`. LEARN click on row k -> `0x4949F0(unit, entry)`: cost `def+0x5B` is paid from combo points `+0x12A` when `0x531ED0(item)` is 1 (combo kinds) or from XP points `+0x12C` otherwise, only when affordable and `taken < slots` (`0x5315A0` does `taken++`); the learnable offset resets to 0. Arrow clicks move the learnable offset by one (down only while `total - offset > 3`).

Fonts: per i9 (Goudy12(18) black rows) [S, not re-verified here].

**Go spec.** New `ComboModel{Known []ComboRow{Name, Keys []string, Level}, Learnable []LearnRow{Name, Cost}, KnownScroll, LearnScroll, Hover}` built from `entities.SkillTable` (`Slots/Taken/Learned` already exist; `Buy` = the ADD action; add `Learn` = `0x4949F0`). Go draws nothing for `RightCombo` today.

### 2.2 Page toggle and its blink

**ANSWER [C].** One button at (246,19) (table `IUNITATT`). Click: inventory -> combo page installs `WP_*`; combo -> inventory installs `CB_*`. While the inventory page is shown, the card flag `+0x370` is set, `unit+0x12A != 0` and `DAT_00A4D4D6 == 0`, the button art alternates every 500 ms between `CB_OT/CB_DW/CB_OV` and the glowing `CB_OTG/CB_DWG/CB_OVG` (unspent combo points hint).

### 2.3 Attribute upgrade click

**ANSWER [C].** The hovered row index `+0x1D` (0..5, hit = `highligh` sprite rect, i2 3.1) shows the ADD button only when `unit+0x12C != 0`; clicking it calls `0x50D640(id, 0, 0)` with row -> id: 0 (HP) -> 6, 1 (Energy) -> 7, 2 (Strength) -> 1, 3 (Defense) -> 3, 4 (Dexterity) -> 2, 5 (Leadership) -> 5 (amounts per FACTS 552). **All six rows are upgradable**; Go's comment "rows 2..5 are upgradable" (`charcard.go:31`) is wrong, and Go has no click handling.

---

## 3. `[H]` markers in `internal/ui/*.go`

Settled here:
- `charcard.go:127` "the second button sits right of the first [H]": **wrong, there is no second button** (2.2). Draw one button at (246,19): `cb_*` when the inventory is shown, `wp_*` when the combo page is shown, with the 500 ms `cb_otg` blink.
- `charcard.go:31` (not marked, but guessed): all six rows upgradable (2.3).
- `charcard.go:170` `[U] item icon source`: `ITEM\<Code>` texture, `#M` for the hovered item (1.3).

Already answered by earlier reports and only waiting for code: the fonts of `screens.go:35-39` (i22 sec 6); `buy.go` count font (i22 sec 6). The buy screen has both `o_out` (76,536) and `c_out` (103,536) buttons (h5 appendix); which closes needs the click handler of class `0x6C2120` - not read.

Skipped (each needs its own function walk, not quick): `brief.go` 78/89/165/173, `buy.go` 12/36/158, `hud.go` 69/70, `levelbanner.go`, `menu.go` 5/87, `minimap_draw.go` 80/152, `gameover.go`, `letter.go` 49, `mainmenu.go` 68/286, `options.go`, `loading.go`, `rtscmd.go`, `victory.go`, `sms.go` 44, `text.go` 119, `saveload.go`.

---

## 4. Checklist

| feature | original (addr, constants) | Go status | spec to implement |
|---|---|---|---|
| Inventory model filled from the unit | `unit+0x1C1`: `+2/+6` weapons, `+0x0A` bow, `+0x0E` ammo, `+0x12` belt 4x1, `+0x16` bag 6x8, `+0x1A` troop bag 6x4 | missing (`engine/hud.go:252` never sets `Inventory`) | build `InventoryModel` from `u.Equipment` every frame |
| Item icons | `0x6DDF10` texture `ITEM\<Code>`; Fierbois -> `JOAN_SWORD_LV10[_d]` | missing (`ui/charcard.go:170` [U], falls back to `INVENT`) | 1.3 step 3 |
| Hover `#M` icon | `0x6D6740`, hover `+0x27/+0x2D/+0x2F` | missing | 1.3 step 4, 1.8 |
| Count / Lv text | count if `>= 2` or ammo; class 9 `INVENT 1` `level-MinLevel+1`; at icon+8; belt always Lv; ammo slot count (468,304) | partial (`charcard.go:207`: only `Stack > 1`, at icon origin) | 1.3 step 6 |
| Held item on cursor | `(mx - w*20, my - h*20)` | partial (draw only, `charcard.go:211`; never set) | 1.3 step 5 |
| Drop highlights | `0x632A70`, white alpha 0x40, rects of 1.3 step 5 | missing | 1.3 step 5 |
| Item tooltip | `0x6B8DB0`, Name + `0x5A4C30(Description, vals)` + hint `INVENT 12..15`; box 248 wide, `des_p_*` | missing | 1.3 step 7 |
| Heading tooltips | 5 rects, `INVENT 2..11`, 250 ms | missing | 1.3 step 8 |
| Card attribute tooltips | `UNITATT 1..20` (i2 3.1) | missing | i2 3.1 |
| Click / drag state machine | `+8` states 0..4, 500 ms drag, 200 ms click | missing | 1.4 |
| Pick up | `0x6D8AC0` tail | missing | 1.5 |
| Equip / unequip / swap weapons | types 8 -> slot B, 9/10 -> slot A, `0x50C4F0/0x50C430`, `UsableUnit` | missing | 1.6 |
| Bow and ammo slots, compatibility, ammo merge | `0x497270/0x4973A0`, `MaxQuantity +0x2C` | missing | 1.6 |
| Bag placement, merge, swap | `0x6DE200`, `0x4574A0`, `0x6DE060`, `0x4976E0` | missing | 1.2, 1.6 |
| Enhancer belt | class 9, `0x4975D0` | missing | 1.6 |
| Give to another unit | `0x6FFD90`, `0x495F40`, target `+0x104 > 3` | missing | 1.6 |
| Drop to ground | outside (0,0)-(800,600), `CanDrop +0x25C`, `0x512830` | missing | 1.6 |
| Return to origin / right-click cancel | origin switch on `+0x11` | missing | 1.6, 1.7 |
| Right-click use: potions | `0x50B4F0/0x50BA00/0x50BCD0` | missing in the card (handlers exist: `engine/potions.go`) | 1.7 |
| Right-click use: armour | `+0x15D/+0x15F`, `0x511060` | missing | 1.7 |
| Right-click view letter | class 0xF type 0x23, `0x6E0B70/0x6E0900` | missing | 1.7 |
| Right-click combine (cross into sword) | `+0x257/+0x259`, `0x6DE590` | missing | 1.7 |
| Sounds | `IE_SWORD`, `IE_BOW`, `IE_ARROW` (`0x6DE4D0`) | missing | 1.9 |
| Close blocked while holding | `0x6DE1D0` | missing (`hud.go:429`) | 1.1 |
| Page toggle button | single button (246,19), `CB_*`/`WP_*` | wrong (`charcard.go:127-133`: two buttons, no click) | 2.2 |
| Combo-points blink | `CB_OTG`, 500 ms | missing | 2.2 |
| Combo page | `0x6EF9E0/0x6F0A90/0x6F0FE0` | missing (`RightCombo` draws nothing) | 2.1 |
| Learn / add combo level | `0x4949F0`, `0x50D640(8)` | partial (`entities/skills.go` `Buy`; no learn, no UI) | 2.1 |
| Attribute upgrade | ADD button when `+0x12C != 0`, `0x50D640` ids 6,7,1,3,2,5 | missing | 2.3 |
| Switch card to another unit | world click, `+0x104 > 3` | missing | 1.1 |
| Card backdrop, numbers, bars, coins, gold | i2 3.1 | done (`charcard.go:79-125`) | - |
| Pause while open, F1/Esc | FACTS 460-463 | done (`hud.go:395-431`) | - |
