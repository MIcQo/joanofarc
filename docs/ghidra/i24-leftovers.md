# i24 - Batch C leftovers (level-up skills, MESSAGE hooks, minimap neighbours, SMS, probe, gates, hero switch, water)

Method: text dump (`dq.py`), raw disassembly (`dis.sh`) for two call-site checks, and the read-only install at `/Volumes/WDBLACK/Wars and Warriors - Joan of Arc` (`joa-tools dump dbf Resource/STD.SET <section>`). No game run. Tags: [C] code/data with constants read, [S] strong, [H] inferred, [U] unknown. Already in FACTS/i10/i19/i21/i22/i23 and not repeated: level-up loop and banner state machine, footstep row code, 0x2000 force scales, SMS geometry, message-log record layout.

## 1. Level-up skill unlock

**ANSWER [C structure, S entry semantics].** The table is the `UPGRADE` / `UPITEM` pair in `Resource/STD.SET` (loader `0x531650` -> `0x531790` UPITEM, `0x5319a0` UPGRADE, object in `upgrares.cpp`; called as "Loading upgrade_res" from `0x46F3A0`).

* `UPGRADE` (43 rows, `CODE(C32)`, `DBFNAME(C8)`) maps a unit-type name to a per-type list section (JOAN -> `JOANUP`, LA_HIRE -> `LAHIREUP`, JEAN -> `JEANUP`, ALENCON -> `ALENUP`, ORLEAN -> `ORLEANUP`, ..., DEFAULT -> `DEFUP`). Each unit type stores its row index at unit-type `+0x169` (`0x531E70(idx)` = record `0x35` bytes, `+0x2C` row count, `+0x30` array of 4-byte rows `{i16 level, i16 upitemIdx}`; row loader `0x530D70` reads `LEVEL(N2)` then `CODE` and maps CODE to the UPITEM index with `0x531B20`, case-insensitive; **0 when the CODE is absent from UPITEM**).
* `UPITEM` (72 rows, 100-byte records: `+0 i16 type id` from the TYPE column via `0x531BA0` (STRENGTH=1, DEXTERITY=2, DEFENSE=3, CHARISMA=4, LEADERSHIP=5, then combo/attack/HP/EP kinds), `+2 i16 index`, `+4 CODE`, `+0x25 DESC`, `+0x46 PARA1..3 (3x7)`, `+0x5B i16 COST`, `+0x5D REQUIRE`).
* Level-up step `0x523240(L)` (called from `0x522C40` with the OLD level L, and from unit creation `0x4F8550` with 0): for every row of the hero's list with `row.level == L` call `0x5313D0(row.upitemIdx)` on the hero's skill table (**correction 2026-12-12, [i46](i46-clock-glide-skills.md#3-skill-gates): the table is per unit, a list object at unit `+0x1AA`, not global; this text first called it the global player table**) (`0x531360` count, entry `0x5313A0(i)`, 8 bytes `{i16 item, i16 slots, i16 taken, i16 learned}`): if an entry for that item exists `slots++`, otherwise append `{item, 1, 0, 1}`. So level-up only makes a skill purchasable; it is not learned yet.
* Unit creation `0x4F8550`: `0x523240(0)` (all level-0 rows) then for every table entry `0x531520(item)` = `0x5315A0`: `if taken < slots { taken++ }` - level-0 skills are learned automatically at creation. Purchase: `0x50D640(8,..)` (menu `0x6F0A90`) does `entry.learned++` and `combo points (+0x12A) -= 1`; the upgrade page shows `slots - taken` copies (`0x6E60F0`, `0x6F0FE0`); `0x50D3D0` (skill value) requires `taken == slots` and returns `learned`; `0x50D320`/`0x50D270` test `taken > 0`.
* Which skills at which level (shipped data):
  * **JOAN_OF_ARC (JOANUP) and JEAN_DE_METZ (JEANUP)** (identical, 22 rows): level 0: DOWN_ATTACK, HORSE_ATTACK_A, NEW_COMBO_A, AA, AAA, AAAA, AAAB, AAB, AB, B, RANGE_ATTACK; level 1 NEW_COMBO_BB; 3 RUSH_ATTACK; 6 NEW_COMBO_BBB; 8 JUMP_ATTACK_B; 10 NEW_COMBO_BBBB; 12 HORSE_ATTACK_B; 14 NEW_COMBO_AAAAA; 17 NEW_COMBO_AAAAB; 19 ENERGY_ATTACK_UP; 22 NEW_COMBO_BBBBB; 24 NEW_COMBO_AAAAAB.
  * **LA_HIRE (LAHIREUP, 77 rows) and ALENCON (ALENUP, 77 rows)**: the same level-0 set, then per level 1..13 the stat rows `HP+4`, `STRENGTH+n`, `DEXTERITY+n`, `DEFENSE+n`, `LEADERSHIP+n` (n varies per level, e.g. LaHire level 1: HP+4, STRENGTH+1, DEXTERITY+1, DEFENSE+1), and the combo rows NEW_COMBO_BB (1), BBB (6), JUMP_ATTACK_B (8); ALENUP continues with BBBB (10), HORSE_ATTACK_B (12), AAAAA (14); LAHIREUP's list ends at JUMP_ATTACK_B (8).
  * ORLEAN (ORLEANUP, 147 rows) and the troop types (E_INFUP etc.): level 0 combos A/AA(..) then per-level `HP+n/STRENGTH+n/DEXTERITY+n/DEFENSE+n/LEADERSHIP+n` rows. DEFUP has one row (level 1 STRENGTH+1). Full lists: `joa-tools dump dbf Resource/STD.SET <DBFNAME>`; Go must load them, not hard-code (the UPGRADE section names every list).
* Quirks [S]: `JUMP_ATTACK_B` and `HORSE_ATTACK_B` do not exist in UPITEM, so their rows resolve to index 0 and `0x5313D0(0)` appends a junk entry `{0,1,0,1}`; readers that compute `0x50D240(entry.item)` then index `table - 100`. Treat idx 0 as "no such upgrade" in Go (skip, never learnable). Stat rows (HP/STRENGTH ...) also enter the table; the visible spend rules for attributes remain the i9 `0x50D640` cases 1..7 (`STR_PER` ...), so they are not applied automatically at level-up (no change vs FACTS "no stat gain at level-up").
* Banner [C, i10]: no localized text; sprites `LEVELUP0..3` then `LEVEL1/2/3` number sprites (`hud+0xC3` = new level byte, `0x703680` sets `hud+0xC1=1, +0xC2=1, +0xC4=now`). The only level-up *text* is `CHARMOVE|2/3` for a non-controlled hero in control mode 4 (i10).

**CONFIDENCE:** C for tables, loader, step order and level lists; S for the slots/taken/learned meaning of entry words 1..3 (settled by `0x6F0FE0/0x6E60F0` reading `[1]-[2]` and `0x50D640` case 8 writing `[3]`); U for per-level mission-specific overrides (none seen).

**Go spec.**
```go
type SkillEntry struct{ Item int; Slots, Taken, Learned int } // per unit (unit+0x1AA); i24 wrongly said global per player, corrected 2026-12-12 by i46#3
func (p *Player) Unlock(L int, list []UpRow) { for _, r := range list { if r.Level == L { p.addSlot(r.Item) } } } // addSlot: item==0 -> ignore; existing -> Slots++; else append {item,1,0,1}
// unit create: Unlock(0), then for every entry: if Taken < Slots { Taken++ }
// level-up (0x522C40 loop step 1): Unlock(oldLevel) before unit.level++
// purchase: Learned++, ComboPoints--; skill value valid only when Taken == Slots
```
List rows come from STD.SET `UPGRADE` (unit type -> DBFNAME at unit-type +0x169) and `UPITEM`; hero lists are identical for Joan/Jean.

## 2. The three MESSAGE attention hooks (all via `0x4AD710(text, speaker=0, voice=0)`, logged as kind 1)

**ANSWER [C].**

| t_interf `MESSAGE` row | Wrapper | Poster | Condition |
| --- | --- | --- | --- |
| 2 "You must first acquire some gold from enemy locations first!" | `0x4DD580` | `0x4E8500` (hire/recruit a soldier into a slot; this = recruiting unit, requires `unit+0x2EB == 1`) | `gold (DAT_00A596C4) < price` AND byte `DAT_00A591B5 == 0`; then `DAT_00A591B5++` and the hire fails (returns 0). Only one posting until `DAT_00A591B5` is cleared (its only writer in the dump is this `++`, so once per process/profile load [S]). Price = `__ftol` of a unit-level formula (args hidden; the MER_EX_ARCHER(_CAPTAIN) types use a different ftol; not decoded [U]). When gold is enough the price is deducted and the hire proceeds. |
| 3 "The produce is intended for the villagers - you cannot pick these items up." | `0x4DD5B0` | `0x49DA30` pickup scan, branch item class `0xF` whose name starts `S7_food` (`_strncmp(name,"S7_food",7)`) | flag `DAT_00A591C6 == 0`. `DAT_00A591C6` is written only by script built-in `0x659CE0` (sets it from its arg), so the mission script enables food pickup; with the flag set the item is picked up normally (SMS pickup / `0x4DD6A0`, PICKUP sound). No SMS in the refused case. |
| 4 "You have socketed %1s to the St-Catherine-de-Fierbois sword." | `0x4DD5E0(itemName)` | `0x6DE590` (socket UI), at its end | a socket succeeded (`cVar4 != 0`, an equipped slot `+0x16/+0x1A` item found and applied) AND the target weapon record name equals `"Saint-Catherine-de-Fierbois"` (case-insensitive compare of record `+0x14`); text arg = the socketed item's name (`record+0x14` of the item). |
| 1 "You do not have enough gold to bribe the enemy!" | `0x4DD550` | none (no caller in the dump) | dead text [C]. |

Also `0x522C40` (non-controlled hero level-up CHARMOVE 2/3, i10) and the script wrappers `0x65CEA0/0x65CF00` call `0x4AD710/0x4AD9A0`.

**Go spec.** Add three hooks calling the existing attention-message path with the exact condition above; hire hook keeps a once-latch `RefusedGold bool` (reset only on new game/load). Food hook reads a world flag `ProduceAllowed` set by the script built-in that maps to `0x659CE0` (`set_produce_enable`-like; find its name by id). Do not post MESSAGE 1.

## 3. Minimap neighbour branches (Q4.29) and marker rules

**ANSWER [C for conditions and branch structure; S for four else-branches that the dump shows only through filtering].** `0x7141A0` draws the hero's tile then up to 8 neighbours. Let `u4,u5,u6,u7` be the 200x200 window in the hero tile (`cx-100, cy-100, cx+99, cy+99`), `tw,th` the hero tile size (`+0x34,+0x36`), `(s1,s2) = (row?, col)` the hero tile indices read from the tile record (`+0xB,+0xD`), `L = W-211`, `r = obj+0x2B & 3`. Neighbour lookup `0x71B3B0(zoom, a, b)`; a missing neighbour (0) draws nothing here (border is only for the hero tile). (Corrected by i38 section 3.3: `0x71B3B0` returns the border record of the zoom level for a missing neighbour, and it is drawn.)

Order in the original (differs from Go `NeighbourTable`, which has right before down):
1. left: `u4 < 0`, lookup `(s1, s2-1)`.
2. up: `u5 < 0`, `(s1-1, s2)`.
3. down: `th <= u7`, `(s1+1, s2)`.
4. right: `tw <= u6`, `(s1, s2+1)`.
5. up-left: `u4<0 && u5<0`, `(s1-1, s2-1)`.
6. up-right: `u5<0 && tw<=u6`, `(s1-1, s2+1)`.
7. down-left: `th<=u7 && u4<0`, `(s1+1, s2-1)`.
8. down-right: `th<=u7 && tw<=u6`, `(s1+1, s2+1)`.

Source crop = the shifted window clipped to the neighbour tile (`max(.,0)` .. `min(., size-1)`) exactly as Go `Window.Shift/Crop` with: left `u4+ntw`, up `u5+nth`, right `u4-tw`, down `u5-th` (neighbour size on the left/up side, hero tile size on the right/down side); diagonals combine both. The draw call is `0x633500(x,y,layer 10, tile, ..., crop4, rotation, -1,-1)`.

Destination (x,y) per neighbour and rotation r; `u4,u5` are the hero-tile window values (not the shifted ones):
* left: r0 `(L, 10-min(u5,0))`; r1 `(L-min(u5,0), u4+210)`; r2 `(L+200+u4, u5<0 ? 10 : u5+10)`; r3 `(u5<0 ? L : L+u5, 10)`.
* up: r0 `(L-min(u4,0), 10)`; r1 `(L, u4<0 ? 10 : u4+10)`; r2 `(u4<0 ? L : L+u4, u5+210)`; r3 `(L+200+u5, u4<0 ? 10-u4 : 10)`.
* down: r0 `(L-min(u4,0), 10-min(u5,0)+th-u5)`; r1 `(L+th-u5, u4<0 ? 10 : u4+10)`; r2 `(u4<0 ? L : L+u4, 10)`; r3 `(L, u4<0 ? 10-u4 : 10)`.
* right: r0 `(L-min(u4,0)+tw-u4, 10-min(u5,0))`; r1 `(u5<0 ? L-u5 : L, 10)`; r2 `(L, u5<0 ? 10 : u5+10)`; r3 `(u5<0 ? L : L+u5, tw+10-u4)`.
* up-left: r0 `(L,10)`; r1 `(L, u4+210)`; r2 `(L+200+u4, u5+210)`; r3 `(L+200+u5, 10)`.
* up-right: r0 `(L+tw-u4, 10)`; r1 `(tw-u4 [S: panel-left base hidden by dump], 10)`; r2 `(L, u5+210)`; r3 `(L+200+u5, 210-u4)`.
* down-left: r0 `(L-min(u4,0), 10-min(u5,0)+th-u5)`; r1 `(L+th-u5, u4+210)`; r2 `(L+200+u4, 10)`; r3 `(L, 10)`.
* down-right: r0 `(L-min(u4,0)+tw-u4, 10-min(u5,0)+th-u5)`; r1 `(L+th-u5, 10)`; r2 `(base hidden [S], 10)`; r3 `(L [S], tw-u4+10)`.

Verdict: the generic Go rule "destination of the hero-tile formula applied to the shifted window" reproduces every case whose neighbour is 200 px in the shifted axis; the original **hard-codes 200 (0xC8; constants `0xD2 = 210`, `0xB = 11`)** where the generic rule would use the neighbour size (left/up/diagonal r1/r2/r3 terms) and uses the real `tw/th` on the right/down side. Minimap tiles are 200x200 except the last row/column, so the two agree except for narrow edge tiles on the left/up side. **Go change:** implement the table above (or generic + the 200 hard-codes) and reorder neighbours (left, up, down, right, UL, UR, DL, DR). Residual [U]: the exact `else` bases of the up-right/down-right r1..r3 `x` values (6 numbers) were only partially visible; confirm with `dis.sh 0x714C20 200` (second half of the function) if pixel-exact edge tiles matter.

Marker rules: hero and unit markers, `.map` icons, pulse, rotation and `+0x9F` enable are already in FACTS (Minimap section, lines for 0x730BE0, 0x716010, 0x70FBE0, 0x71D150). Nothing new found; no neighbour-tile logic applies to markers.

## 4. SMS push sources (queue `0x6E5700(text, kind, flag)`; `SMS` rows via wrappers `0x4DD620..`)

**ANSWER [C], and a correction.** Complete caller list of `0x6E5700`: `0x49DA30`, `0x44C800`, `0x46A040`, `0x65C5F0`, `0x65C770`, `0x52F930` (+ the `0x7C6240` startup thunk). Rows:

| Source | Row / text | kind, flag | Condition |
| --- | --- | --- | --- |
| `0x49DA30` pickup of gold item (item class 8) | row 3 via `0x5A6660(itemName, amount)` -> `0x4DD6A0` "You have picked up %1s." | `kind=0, flag=0` | picker `== DAT_00A5B9E8` (controlled hero). Gold added to `DAT_00A596C4`: `amount = (count==0 ? 1 : count) * item.+0x2E`. The SMS text shows `amount`, not the count. |
| `0x49DA30` other pickup (`0x495F40` succeeded) | row 3 with `(name, count word)` | `0, 0` | controlled hero only; additionally the "new item" flow `0x6BBC90/0x6BA4B0` when the item def byte `+0x1E8` and `0x472A90==0`. |
| `0x49DA30` barrel of gold (class `0xF` matching the quest item, counter `DAT_00A591B6`) | row 11 "...%1d barrel of gold" when the counter becomes 1 (`0x4DD8A0(1)`), row 12 "...%1d barrels of gold" afterwards (`0x4DD8E0(count)`) | `kind = (0x6E6010 == 1)` (head node kind 1), `flag = 1` | no controlled-hero test. |
| `0x65C5F0` / `0x65C770` script give-item | `0x4DD6E0(name)` = row 4 "You have been given %1s!" | `0, 0` | `0x50FD90(...)` succeeded AND receiver `== DAT_00A5B9E8`. |
| `0x44C800` map load | row 13 "Loading map..." via `0x4DD920`; row 14 "Map loaded." via `0x4DD950` set directly on the ticker text (`0x6298C0`) | row 13 posted `kind=1, flag=0`, row 14 set when state `DAT_00A48C5E == 3` | during the load state machine. |
| `0x46A040` workshop production tick, a queued build starts (plays `RTS_SIEGE_008` unless `RTS_SIEGE_009` is currently playing; corrected by i42#2.3, earlier text said "`RTS_SIEGE_009` sound, fallback `RTS_SIEGE_008`") (corrected by i30a; was labelled "siege weapon placed/destroyed") | `0x4DDFF0` = `WORKSHOP` row 0x11 | `0, 0` | workshop build-start path (corrected by i30a; not a destroy path); text is a WORKSHOP row, not SMS 15. |
| `0x52F930` input handler | `SYSDET` row 1 via `0x4DAEF0(2,0)` | `kind=2` | action 0x37 (RTS toggle) when `0x4CB820(device, 0x37)` fires. |

**Correction [C]:** SMS rows 1 and 2 ("entering / leaving %1s") are never posted. Their wrappers `0x4DD620/0x4DD660` have no callers, and `0x4E4BB0` (the per-frame place check, i10 listed it as the "enter/leave" producer) builds the place-type name (`0x4DD720..0x4DD860`, SMS rows 5-10 by place type at `place+0x26`) into a local that is discarded (disasm `0x4E4F93..0x4E5012`: result stored to `[ebp-0x28]`, then only `sys+0x21 = now`). Its real effects: for each place, inside test (rect/circle/quad by `place+0x48+i`), a 4000 ms throttle on `sys+0x21` and state byte `place+0x47 = inside`; `unit+8 = place index` of the controlled hero when inside; `+0xDC` timestamp on enter. So the Go port must not draw any "You are now entering" ticker; rows 5-10 and 15 are unused text.

**Go spec.** Post exactly the table above; skip SMS 1, 2, 5-10, 15. Flag/kind semantics as in i10/i22 (kind 1/2 interrupt; flag 1 drops queued flag-1 nodes).

## 5. Explosive 0x2000 probe `0x693170`

**ANSWER [C structure, S purpose].** `0x693170(this = world/collision object, p1 = unit model pointer (unit+0x2F5), p2 = i16 (unit +0x102 word `local_8[0x81]`))`: gets the model position (`0x404520`), truncates x,y,z to ints (`__ftol`), calls `0x6AAE70(world+4, +0x580, x, y, z, 0, p2, &polyOut, &flagOut, 1)`; if either output is 0 return 0. Otherwise loop every unit slot (count `0x417AD0`, descending, record `0x41B3F0`): skip the model itself (`rec[2] == p1`) and null entries; for each other record with `rec[0] != 0` call `0x6A31D0(p1, rec[2])` (model-vs-model overlap test); if any overlaps return 0. Else return 1 = "ground poly found and nothing overlapping".

Use in `0x75D540` hit reaction (events 2/0x40/0x2000, FACT i23 section on reaction): the flinch/knock path is taken when `0x430190() == 0` (this+0x1E2 word zero = not mounted) **or** the probe returns 0; if the victim is mounted (`+0x1E2 != 0`) **and** the probe returns 1 (free ground) the victim gets `0x501190(0x4E,0,1)` (action 0x4E fall/knock-down) instead. Other callers of the probe (`0x51A250`, `0x4FC220`, `0x52C490`, `0x5174E0`, `0x4762C0`) are placement/spawn checks of the same kind. For events `0x40` and `0x2000` on an unmounted victim the result is `0x509000(0)` (i23).

**Go spec.** `ClearGround(model) = hasGroundPoly(pos) && no other live model overlaps`. In the hit reaction: `if mounted && ClearGround(...) { startAction(0x4E) } else { flinch/0x509000 }`. The overlap test is the per-model collision shape test (use the existing unit-vs-unit body overlap in Go).

## 6. When `RangedBodyGate` is called

**ANSWER [C].** The gate lives inside `0x50DB80` (play action sound columns) and is evaluated each time that function resolves a nonzero sound code for the SOUND column of an action whose current action word (`unit+0x215`) is `0x33` or `0x38`. `0x50DB80` is invoked (a) from `0x501190` (start an action: after the action row `0x504010` is found, i.e. at every action start including `0x33/0x38` ranged attack starts) with `param_3 = 0`, and (b) from `0x5124B0` (animation-event/effect keyframe of the current action) with `param_3 = 1`. Order per column: resolve code (id via `0x4D14C0` terrain-footstep -99 case first, MAIN_CHAR row gate, then `+id % WF_RANDMAX` variant) -> **if action in {0x33,0x38}**: `special = unitType.+0x118`; if `special in {4,5,6,9,10,12}` post; else if `unit+0x1C1 != 0` (an equipment record exists) and the equipped item (`0x497560` slot, `0x425CE0` def) has class `+2 == 0x0B` post; else post nothing. Other actions post unconditionally. SOUND2 (`+0x87`) uses class `0x0C` (i17 Q1.20).

**Go spec.** Call `RangedBodyGate(special)` (extend to also take `hasEquipment` and bow class: `pass = special in {4,5,6,9,10,12} || (equipped != nil && class(equipped) == 0x0B)`) from `PostActionSound` for actions 0x33/0x38 on both call paths (action start and keyframe). Note the existing Go gate tests only the Special names and omits the `unit+0x1C1`/bow-class fallback, and the other six Special codes (4,5,6,9,10,12) must map to the names CANNON, FAUCONNEAU, CROSSBOW, BOMBARD, TREBUCHET, AUTOBOW as i17 states.

## 7. Hero rebind on `switch_controllable_unit` (`0x65A2F0` -> `0x432300(controller, arg)`)

**ANSWER [C].** The four switchable hero type names are the table at `0x9F8B10` (stride `0x104`): `JOAN_OF_ARC`, `JEAN_DE_METZ`, `LAHIRE`, `ALENCON` (indices 0..3 = F-key rows 0x19..0x1C). `controller = this` (object with `[0]` = controlled unit id, `[4]` = device/mode: 3 = FPS, 4 = RTS).

1. Current unit's type name must be one of the four (else nothing happens).
2. arg 0: cycle `i = (cur+1)&3` until back at `cur`: target = live unit of that type (`0x5270B0(name)`->`0x51FD50(typeId)`). Eligible when the unit exists and: not mounted-state `0x42D0E0()==0`, `+0x2F == 0` (not dead), `0x432B90 (byte +0x2E1) == 0`, `+0x114 != -1`, and (`0x42D0E0 != 0` or `0x717A90(+0xE,+0x12,+0x16)` = inside the minimap/world window (true if `+0xE==0`, or `0x561320` hit, or |x|,|y| half-extent test)). First eligible wins.
3. arg n>0: target = hero type `n-1` (`!= cur`, id differs from current). Eligibility is weaker: `0x42D0E0()==0`, `+0x2F == 0`, `+0x114 != -1` (no `0x432B90` or window test). Fails silently.
4. Rebind sequence (`0x42B6E0(1)` first; `controller+0xC4 = (0x430190 != 0)` mounted flag; then):
   * `0x42F9C0(newId)`: `controller[0] = newId`, `DAT_00A47C36 = newId` (camera/target short), HUD `0x703750(newId)` copies HP/EP/XP and HP-state to the HUD object, loads portrait names `<model>_P.AM1` via `0x6FE480`, old unit gets `+0x102 = 1` (AI-driven) and its animation/camera links refreshed; if the new unit's body record has a `+0x60` object `0x428B00(newId)`.
   * `DAT_00A57FAE = newUnit.+2` (current main-character type record), `0x703750(newId)` again for the HUD, `0x70FB70(DAT_00A5B9E8)` re-points the minimap hero (`minimap+0x13 = id`, `+0x15 = unit record`, `+0x19 = 0x509400()` rotation class), `0x5639F0(DAT_00A47C36)` sets the camera follow target (`camera+8`).
   * mode 3: `0x436190(1)` makes the controller start a camera swing (state byte `+0x1D` 0/1 -> 2, `+0x75 =` new unit's facing in degrees); mode 4 (RTS): return right after the AI/state copies (no swing, no action reset).
   * non-RTS: if the new unit has a mount (`+0x2A1`) `0x4BB660`/`0x584580(1)` (mount cleanup); `0x508B90(0,1)` restarts the new unit's idle/stand action; copy the 0x19-byte order record `+0x2A5 -> +0x2BE` (save the order) and `0x4E4520(0,0,0,0,0,0)` (re-issue/clear orders) when it has an order or no order block; for each follower in the squad list (`+0x33`: count `+2`, ids `+3+2i`) with a mount do the same cleanup + `0x4E4520`; finally restore the OLD unit's saved order (`+0x2BE -> +0x2A5`, then `0x4E4520(0,0,1,0,0,0)`) unless it has none and its own saved block is nonzero.
   * `DAT_00A48CE2 = 1; DAT_00A48CE0 = 0` after success (cycle-complete latch consumed elsewhere).

State swapped therefore: controller unit id, camera target and swing, HUD/portrait/bars, minimap hero reference, `DAT_00A57FAE` (current main-char record id), AI/control flag of both units (old one becomes AI controlled, new one directly controlled; their saved order records exchanged), mount/follower cleanup. Input mapping does not change (same device); `DAT_00A5B9E8` (the controlled id used by SMS/XP/etc. gates) changes inside `0x42F9C0` (via the `*local_8` write: `*this = newId` and `DAT_00A5B9E8` mirrors it).

**CONFIDENCE:** C for the order and eligibility conditions; S for what `0x4E4520`/`0x4BB660` do (order issue and mount cleanup).

**Go spec.**
```go
heroTypes := [4]string{"JOAN_OF_ARC","JEAN_DE_METZ","LAHIRE","ALENCON"}
func (c *Controller) Switch(arg int) {
  cur := indexOf(heroTypes, c.Unit.TypeName); if cur < 0 { return }
  try := func(t int, strict bool) *Unit { u := world.UnitOfType(heroTypes[t]); if u==nil||u.Dead||u.Slot114==-1 {return nil}
     if strict && (u.Flag2E1 || !(u.Mounted || inWindow(u))) { return nil }; return u }
  if arg == 0 { for i := (cur+1)%4; i != cur; i = (i+1)%4 { if u := try(i,true); u != nil { c.rebind(u); return } } ; return }
  if arg-1 != cur { if u := try(arg-1,false); u != nil && u.ID != c.UnitID { c.rebind(u) } }
}
// rebind: old.AIControlled = true; swap saved order records; c.UnitID = new; camera.Target = new; HUD/portrait/minimap hero = new;
//   FPS mode: camera swing to new.facing; RTS: skip action reset; new stands up (idle action).
```
The script built-in always returns 1; Go stub `SwitchRequests` can call `Switch(arg)` directly.

## 8. Water-region data source for footsteps

**ANSWER [C].** Regions come from the stage world file: each `CreateWater { ... }` block in `map/scenarioN/*w.wor` (parsed by `0x4F5210`, "water.cpp") creates one record in the global water list (`0x474DF0` registers it; list count `0x417AD0`, record `0x42B/0x425D90` = `0x41B3F0` slot). Fields used: `WaterName` (BumpEnvWaterSea/NormalWater/waterpool/...), `WaterSoundCode` (`"none"` -> 0 else sound id via `0x4D12F0`), `X`, `Y` (centre), `Z` (height), `WIDTH` (x extent), `LENGTH` (y extent), `ParticleEffect1/2`. Region bounds `0x4F5210` stores: `minX = X + world.+0x44 - WIDTH/2`, `minY = Y + world.+0x48 - LENGTH/2`, `z = Z`, `maxX = X + world.+0x44 + WIDTH/2`, `maxY = Y + world.+0x48 + LENGTH/2` (`_DAT_009CF794 = 2.0`; `world.+0x44/+0x48` are the stage origin offsets, the same offsets used by object placement). Record layout read by `0x469D10(posXY, margin)`: `+4 minX, +8 minY, +0xC z, +0x10 maxX, +0x14 maxY`; it scans slots from last to first, skips destroyed slots (`0x42D8D0`), returns the first region with `minX-m <= x <= maxX+m` and `minY-m <= y <= maxY+m` (margin 0 for footsteps; other callers use a margin). The footstep branch uses water when the unit's z `<` region z (strict).

Example from `S2L1w.wor`: `CreateWater { WaterName:BumpEnvWaterRiver; X:16384; Y:10900; Z:-150; WIDTH:32768; LENGTH:6200; ParticleEffect1:watersplash }`.

**Go spec.** At stage load keep every `CreateWater` block as `WaterRegion{MinX,MinY,MaxX,MaxY,Z,SoundCode}` using the formulas above; `FootEnv.Water = unit.Z < z` for the last region (highest slot first) whose XY box contains the unit. The same `WaterRegion` list already feeds rendering (`world` water data) - reuse it, do not read a map-wide level. [S] that the `world.+0x44/+0x48` offsets are the same origin used by the `.wor` object placement (`0x4F3DF0`); confirm against a stage where the `.wor` and rendered water align.
