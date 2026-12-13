# i36 - triage of small undocumented functions (150-399 bytes)

Input: `gap_small.tsv`, 403 functions of 150-399 bytes in game and interface code (below 0x560000 or 0x6B8000-0x760000) whose address was not cited in `docs/` when the list was built.
Method: every function was skimmed in the text dump (`dq.py f`, first 12-22 body lines); about 90 candidates were read in full; constants were resolved from the dump, 8-byte doubles and short strings were read from the executable image, one x87 compare was checked with `dis.sh`.
Confidence tags: [C] read from code with constants resolved, [S] strong inference (usually the role of a field or a hidden `this`/x87 argument), [H] hypothesis.
"Go status" is grep-based (address or rule keyword in `internal/`); "not found" means no citation and no keyword hit, not a proof of absence.

## 1. Counts per class

| class | count | meaning |
|---|---|---|
| plumbing | 202 | ctors/dtors, intrusive-list unlink, resource load/free, texture slot load/free, widget slide-in/out batches, save/load record I/O, Win32 video-mode dialog, plasma height-map generator, string helpers |
| covered | 41 | 37 addresses are now cited by the i30a-i30e reports written in parallel (list in section 5), plus 0x508880 (Go already cites it), 0x527220 (FACTS unit-class line), 0x48C4D0 and 0x48C670 (gate state machine, FACTS i30a gate line) |
| legacy | 37 | Seven Kingdoms heritage: nation reputation/diplomacy/news text ("Fryhtans", "All High", treaty and war messages, `d:\ww\nation.cpp`). No Joan gameplay effect found [S]; not specified further |
| gap | 67 | undocumented rule or behaviour: 49 gameplay/UI, 10 developer console commands, 8 flock steering (cosmetic) |
| skim-only | 56 | looked like possible rules in the skim but were not read in full (list in section 6) |

Surprises:
- A large block (0x480FF0-0x4E3F00) is leftover Seven Kingdoms nation/diplomacy code. It reads the game day `DAT_00A47BB0` and nation records `0x47B600`/`0x4B42E0`; nothing in the Joan mission flow was seen to depend on it.
- Three hero "interact" searches use different radii and filters (100 talk, 200 hire with a height limit of 100, 100 free prisoner), all restricted to the front half-plane (+-90 degrees).
- Facility recruit pool regenerates by one every 60000 ms of game time and the timer is zeroed even when the pool is full.
- RECRUIT_LIST carries a payment keyword NORMAL / IRON / WOOD that changes which budget the recruit screen shows.

## 2. GAP table

Priority: P1 visible gameplay rule, P2 secondary rule or UI behaviour, P3 cosmetic, dead (0 callers) or developer-only.

| addr | size | rule | constants | callers | prio | Go status |
|---|---|---|---|---|---|---|
| 0x46C1F0 | 367 | nearest talk target in front of the hero | radius arg 100; +-90.0 deg; mask 0x200; flag +0x2E9 | 0x43BD40, 0x6D3590 | P1 | not found |
| 0x46FA80 | 388 | nearest hireable unit in front of the hero | radius arg 200; abs(dz) <= 100.0 (double 0x9D03C0); +-90.0; flag +0x2EB==1 | 0x43BE40, 0x6D3590 | P1 | hire gold gate 0x4E8500 cited in `engine/attention_hooks.go`; target search not found |
| 0x471C80 | 366 | nearest prisoner to free in front of the hero | radius arg 100; +-90.0; +0x2E9==0 | 0x43BEF0, 0x6D3590 | P1 | script path `free_team_prisoner` exists; hero search not found |
| 0x4C3330 | 296 | facility tick: release slots of units that left, pool +1 per 60 s | 60000 ms (`> 59999`), timer +0x5A, pool +0x52 / max +0x56 | 0x4C55D0 | P1 | not found |
| 0x505820 | 251 | interaction event (0x200, sub 1) acceptance | d^2 <= 10000.0 (0x9D74F8); +-90.0; flag +0x2ED | 0x75D540 | P1 | not found |
| 0x49AB70 | 243 | attention pop-up dismiss key | action id 0x2B; states 3 -> 4 -> 6 | 0x52F930 | P2 | not found |
| 0x4AEAC0 | 156 | dismiss newest shown attention pop-up (no key test) | states 3/4/5 -> 6 | none | P3 | - |
| 0x499E40 | 371 | attention pop-up reflow after a dismiss | +0x28 (40) px, once (+0x44 latch) | 0x49AB70, 0x4ACE90, 0x4AEAC0 | P2 | not found |
| 0x50C2D0 | 279 | buy item: gold gate, bag placement, pay | gold DAT_00A596C4 | none (thunk only) | P3 | - |
| 0x50D550 | 192 | "has only unlearned skills of kind mask" predicate | mask 1 / 2; counts type +0x1AD, flags +0x1B9, levels unit +0x378 | 0x70FBE0 (x5), 0x44AC60, 0x44EB80, 0x52DAA0 | P2 | not found |
| 0x6FFB40 | 199 | squad average morale for the HUD | integer mean incl. leader, +0x163 | 0x6F9B60 | P2 | not found |
| 0x6FFC40 | 267 | squad majority unit class for the HUD | 10 class buckets | 0x6F9B60 | P2 | not found |
| 0x6FF950 | 390 | HUD hero list (up to 8 portraits) | table DAT_00A6A570[8], +0x104 > 3 | 0x6F9B60 | P2 | not found |
| 0x75F3C0 | 243 | loading progress percentage | base + (100-base)*(step-1)/steps (+ sub-step term), clamp 0..100 | 0x41C810, 0x547630, 0x4329E0 | P2 | not found |
| 0x46B840 | 379 | facility RECRUIT_LIST parser | NORMAL=0, IRON=1, WOOD=2 -> +0x79 | none found (table/virtual) | P2 | key read in `resources/world_assets.go`; payment keyword not found |
| 0x46B730 | 209 | set facility recruit list | rows reset, list id +0xEC | 0x46B840, 0x654FA0 | P2 | `barrack_set_recruit_list` stores args only |
| 0x6EA020 | 304 | recruit screen open: budget source by payment kind | 0 -> gold; 1 or 2 -> facility +0x2F0A | 0x6ED3E0 | P2 | not found |
| 0x46A6F0 | 337 | recruit rows upsert | max 4 rows | 0x46B730 | P2 | not found |
| 0x467EA0 | 187 | reinforcement queue push | max 4 entries | 2 | P3 | not found |
| 0x46A8A0 / 0x46A980 | 171 / 359 | garrison id list add / remove | max 8 | none | P3 | - |
| 0x4360D0 | 168 | aim heading from physics body pitch | 46.1 (0x42386666), pi/180 | 0x52DAA0 | P3 | not found |
| 0x43A580 | 160 | scheme-2 controller move request | refuses in actions 0x3D, 0x3B; arg 100 | 0x438B30, 0x43A7D0, 0x43A650, 0x43A9E0 | P2 | not found |
| 0x43A650 / 0x43A9E0 | 157 / 325 | scheme-2 approach item / approach target | state +0xDD = 4 / 3 | 0x438B30, 0x43ACB0 | P2 | not found |
| 0x43A3B0 | 371 | ground pick ray against nearby sectors | box +-5000 xy, +-1000 z | 0x438B30 | P3 | not found |
| 0x43EF30 | 158 | "still turning" test | heading deg * 0.017453292 vs ctl+0xC5 | 0x43DAB0 | P3 | not found |
| 0x459970 | 368 | linked unit mirrors the rider order as an action | 10 -> 0x6A; 11, 12, 13 -> 0x69; 1 -> 0x68 | 0x501190 | P2 | not found |
| 0x51A8A0 | 338 | link / unlink a unit pair (+0x1F9) | body kind 6; +0x102 copied | 0x51A250, 0x461F10 | P2 | not found |
| 0x5102A0 | 222 | script: freeze unit in place / restore body | 60.0 (0x42700000) | 0x65D070 | P3 | not found |
| 0x510030 | 183 | script: toggle mode +0x10C, swap +0x110/+0x120 | - | 0x65C870 | P3 | not found |
| 0x4C1670 | 238 | order-interrupt helper | actions 0x44, 0x45, 0x46 | 0x4BB660 (x2), 0x4BFA10 | P3 | not found |
| 0x416910 | 316 | animation weapon-class name table | DEFAULT 0 .. SHIELD 9, else -1 | 0x414A30 | P2 | not found |
| 0x41C5E0 | 290 | point inside item footprint plus margin | footprint shorts type +0x24, +0x26 | 0x4EF090, 0x49A010 | P2 | not found |
| 0x6E0830 | 157 | kill panel dismiss input | keys 0x1B, 0x20, mouse | 0x52F930 | P3 | not found |
| 0x6E00B0 / 0x6E01D0 | 227 / 345 | kill panel slot 2 show / hide side effect | types 0, 1, 4; class 0 units +0x31D -> +0x52 | 0x65E8C0 / 0x65E900, 0x471010 | P3 | not found |
| 0x6C8C00 / 0x6C9130 | 199 / 342 | preview models fall back to F_IDLE | blend 500.0 (0x43FA0000) | 0x4E5FC0 | P3 | not found |
| 0x73B040 | 195 | brief screen model spin | +1.0 deg every 50 ms | 0x721270 | P3 | not found |
| 0x753060 | 391 | save/load list page count | ceil(n/10) | 0x74F230 (x3) | P3 | not found |
| 0x48B900 / 0x48E270 / 0x4902C0 | 200 / 356 / 184 | item "idle and usable" predicates | type +0x97 kinds 0, 1, 2; 1000.0/abs(rate) ms | none | P3 | - |
| 0x49CC30 | 291 | siege item follows operator state | +0x3B4: 1 -> 2, 3 -> 0 | none | P3 | - |
| 0x4D1340 | 151 | periodic clean-up every 400 calls | 400 | none | P3 | - |
| 0x42D450 | 211 | controller ladder/attach attempt | 0x4FAB10(target,0,2) | none | P3 | - |
| 0x432100 / 0x434F70 | 261 / 305 | direction angle from mouse delta / key bits | 0, 90, 180, 270, -1 = none | 0x430480 / none | P3 | not found |
| 0x455630 .. 0x456B90 (10) | 155-338 | developer console commands | caps 9999 HP, 999 EP/stats, 999999999 invincibility | 0x454C80 | P3 | not found (dev console absent) |
| 0x420690 .. 0x422D80 (8) | 169-388 | flock (butterfly) steering rules | 999999.0 sentinel, 1.570795 | flock update | P3 | not checked |

## 3. Details

### 3.1 Hero interact searches (0x46C1F0, 0x46FA80, 0x471C80)

ANSWER: three near-identical scans run on the hero unit (`this`). Each walks the unit list of the hero's world cell (`hero+0x339` must be non-zero, head from `0x54EE10`, next pointer `unit+0x33D`), skips the hero itself, the controlled hero recno `DAT_00A5B9E8` and hidden units (`0x42D0E0`), and keeps the nearest unit whose 3-D distance is `<= best` (best starts at the integer radius argument, so the radius is inclusive and a later equal-distance unit replaces an earlier one) and whose relative angle `0x505960(candidate recno)` lies in [-90.0, 90.0] degrees. Returns the recno or 0.
- 0x46C1F0(100), talk: candidate `+0x2E9 != 0` (short) and type record (`+0x3B` -> `0x42D0A0`) `+0x11C & 0x200`. Caller 0x43BD40 then posts event `0x4EEF00(0x200, 1, target, 1, heroRecno, 1, heroPos, 100.0, 0, clock, clock, 1, 0, 0)` and clears `ctl+0x9E`.
- 0x46FA80(200), hire: `0x5094D0(..) != 0`, candidate `+0x2EB == 1`, and `fabs(dz) <= 100.0` (x87 compare against the double at 0x9D03C0 = 100.0, `test ah,0x41` at 0x46FB5E). No type-mask test. Caller 0x43BE40 calls `0x4E8500(heroRecno)` on the target (mercenary hire with gold gate).
- 0x471C80(100), free prisoner: `0x5094D0(heroRecno) == 0`, `0x432B90() != 0`, candidate `+0x2E9 == 0`. Caller 0x43BEF0 runs `0x5199B0` (if `+0x2E1` is set, re-creates and equips the two stored weapons and clears `+0x2E1`, `+0x2E2`), cancels the order (`0x528300`), sets sight `+0x3C1 = 2000` and increments `DAT_00A591C8`.
- The interact prompt builder 0x6D3590 calls the same three with the same radii and stores the results at `+0x11`, `+0x15`, `+0x19`.

CONFIDENCE: [C] for filters, radii and constants; [S] for the meaning of `+0x2E9` (talkable), `+0x2EB` (hireable) and the hidden arguments of `0x5094D0` in 0x46FA80.
EVIDENCE: 0x46C1F0 `local_24=(float)param_1`, `(*(uint*)(type+0x11c) & 0x200)`, `-90.0 <= ang && ang <= 90.0`; 0x46FB56 `fcompl 0x9d03c0`; 0x43BD40 `thunk_FUN_0046c1f0(100)`, 0x43BE40 `thunk_FUN_0046fa80(200)`, 0x43BEF0 `thunk_FUN_00471c80(100)`.
Go spec: `nearestInFront(hero, radius, pred)`: iterate units of the hero's cell in list order; skip self, hidden; `d = |p - heroPos|` (3-D); accept when `d <= best && pred && -90 <= relAngleDeg <= 90`; `best = d`. Talk: radius 100, pred = talk flag and type mask bit 0x200. Hire: radius 200, pred = hire flag == 1 and `|dz| <= 100`. Prisoner: radius 100, pred = not hostile to hero, prisoner state, talk flag == 0; on success restore weapons, cancel order, sight = 2000, freed counter + 1.

### 3.2 Facility tick (0x4C3330, driver 0x4C55D0)

ANSWER: 0x4C55D0 calls 0x4C3330 for every live facility. For slots `i = 1..fac+0xC2` holding a unit recno at `fac+0x192+4*i`: an invalid unit clears the slot; a valid unit whose position (`unit+0xE`) is no longer inside the facility volume (`0x60D5F0` false) clears the slot and zeroes `unit+4` and `unit+6`. Then `fac+0x5A += DAT_00A500BE` (per-tick delta, ms). When `fac+0x5A > 59999`: if `pool (+0x52, getter 0x469360) < max (+0x56, getter 0x4693B0)` then `0x469330(pool+1)`; the timer is set to 0 in either case (remainder is discarded, and it is also zeroed when the pool is full).
CONFIDENCE: [C]; [S] that `+0x192` slots are garrisoned/assigned units and that `unit+4/+6` are the facility back-links.
EVIDENCE: `if (59999 < *(uint*)(param_1+0x5a)) { max=4693b0(); cur=469360(); if (cur<max) 469330(cur+1); *(param_1+0x5a)=0; }`.
Go spec: per world tick per facility: `timer += dtMs; if timer >= 60000 { if pool < poolMax { pool++ }; timer = 0 }`; release slots whose unit is gone or outside the facility box before the timer step. Go: no match found for a 60000 ms recruit regen.

### 3.3 Interaction event acceptance (0x505820)

ANSWER: called from the trigger dispatcher 0x75D540 for event kind 0x200 with sub-kind (`+0xA`) 1: `0x505820(sourceRecno)` on the receiving unit. Returns 1 only if `source+0x2ED != 0`, the source is the controlled hero (`== DAT_00A5B9E8`), the squared 3-D distance between the two units is `<= 10000.0` (100 units) and `0x505960(receiverRecno)` is within [-90.0, 90.0]. On success the dispatcher stores the receiver recno in `source+0x2E3` (short).
CONFIDENCE: [C] for constants and flow; [S] for which unit is `this` in the angle call (hidden ECX) and for the role of `+0x2ED`.
EVIDENCE: `if (*(char*)(u+0x2ed)==0) return 0; else if (param_1==DAT_00a5b9e8) { ... length_sq <= _DAT_009d74f8 (10000.0) ... if (ang < -90.0 || 90.0 < ang) 0 else 1 }`; 0x75D540 line `*(short*)(src+0x2e3) = *local_8`.
Go spec: `acceptTalk(src, dst) = src.flag2ED && src == controlledHero && dist2(src,dst) <= 10000 && |relAngle| <= 90`; on accept `src.talkTarget = dst.recno`.

### 3.4 Attention pop-up dismiss and reflow (0x49AB70, 0x4AEAC0, 0x499E40)

ANSWER: 0x49AB70 (from the input block 0x52F930) tests `0x4CB820(mode, 0x2B)` where mode is `DAT_00A5B9F8`, or `DAT_00A5B9FC` when the control scheme is 4 (RTS). On a press it walks all pop-ups from the highest recno: state (`+4`) 3 -> `0x4AF140((float)(short)pop+0x17)` then state 4; state 4 or 5 -> state 6. It then calls 0x499E40 on the manager. 0x4AEAC0 is the no-key variant: the first pop-up (highest recno) in state 3, 4 or 5 gets the same `0x4AF140` call and state 6, then the reflow.
0x499E40 runs once per manager (`+0x44` latch): it finds the smallest and second smallest stamp (`pop+0x3F`, getter 0x4AEF10) and, if the selected pop-up has `+8 == 0`, adds 0x28 (40) to the short `+0x15` of every pop-up with `+8 == 0`.
CONFIDENCE: [C] for state numbers, key id and the 40 px step; [S] that `+0x15` is the screen y and `+0x17` the fade/height value; [H] for the exact selection in the second loop (decompile is ambiguous about which record feeds the `+8` test).
EVIDENCE: `iVar1 = thunk_FUN_004cb820(local_18,0x2b)`; `if (*(int*)(p+4)==3) { 4af140(...); *(p+4)=4; } if (4 or 5) *(p+4)=6;`; `*(short*)(p+0x15) += 0x28`.
Go spec: action 0x2B pressed: every pop-up in state 3 jumps to 4 (fully shown), every pop-up in state 4/5 goes to 6 (closing); then shift the remaining stacked pop-ups by 40 px once. Note that a state-3 pop-up goes 3 -> 4 -> 6 in the same call because the second test follows the first without `else`.

### 3.5 Recruit list and budget (0x46B840, 0x46B730, 0x46A6F0, 0x467EA0, 0x6EA020)

ANSWER:
- 0x46B840 parses a facility line whose key is `RECRUIT_LIST`: next token (trailing character stripped) is looked up with `0x4CAD00` (recruit code -> one-based row) and, if found, applied with 0x46B730; the following token selects the payment kind at `fac+0x79`: `NORMAL` 0, `IRON` (0x9CFD40) 1, `WOOD` (0x9CFD20) 2; unknown text leaves the field unchanged.
- 0x46B730(listId): only if the list record (`0x469520(listId)+0x23`) is non-zero: `fac+0xEC = listId`, row count `+0xA2 = 0`, then every entry of the list is added with 0x46A6F0(type, entry[3], typeRecord+0x161, ftol(..)), then `fac+0x112 = 0`.
- 0x46A6F0(type, a, b, n): refuses when 4 rows exist or type is 0; if the type is already listed its row is overwritten, otherwise appended. Row arrays: types `+0xA4` (short), `+0xAC` (short), `+0xB4` (short), counts `+0xBC` (int).
- 0x467EA0: queue at `+0x122` (max 4): `+0x124[i]` type, `+0x12C[i]` count, `+0x134[i]`, and the owning object `(+0x6D)+0x1CA += count`.
- 0x6EA020 (recruit screen open, from 0x6ED3E0): copies the per-row stock `fac+0xDC[i]` to `ui+0x52[i]`, sums it in `ui+0x49`, zeroes the selection `ui+0x62[i]`, and sets the budget `ui+0x41` to gold `DAT_00A596C4` when `fac+0x79 == 0`, else to `fac+0x2F0A`.
CONFIDENCE: [C] for layout and limits; [S] for the meaning of payment kinds 1/2 (a per-facility resource counter at `+0x2F0A`); the x87 argument of the `ftol` in 0x46B730 was not disassembled.
Go spec: facility gets `PayKind` (0 gold, 1 iron, 2 wood) parsed from the token after the recruit code; recruit rows are capped at 4 with upsert-by-type; the recruit screen budget is gold for kind 0, otherwise the facility resource counter. Go currently stores only the three script arguments of `barrack_set_recruit_list`.

### 3.6 Skill predicate (0x50D550)

ANSWER: `0x50D550(mask)` on a unit: returns 0 if `unit+0x38C == 0` or the type has no skill rows (`type+0x1AD <= 0`). Otherwise scans rows from last to first; rows whose flag byte `type+0x1B9[i] & mask` is non-zero are counted; if any such row has `unit+0x378[i] > 0` (int level) the result is 0 immediately; after the scan the result is 1 when at least one row matched. So it is true when the unit has skills of that kind and none of them is learned.
Used by the command-panel builder 0x70FBE0 for type class 8 (SIEGE_WEAPON): a button is suppressed when both `0x50D550(1) == 0 && 0x50D550(2) == 0` fail to hold (five call pairs), and by 0x44AC60, 0x44EB80, 0x52DAA0.
CONFIDENCE: [C] for the logic; [S] for the meaning of the mask bits and of `+0x38C`.

> Correction 2026-12-13 (i56 Q4 note, verified in the decompile): the polarity above is inverted. A matching row with `unit+0x378[i] <= 0` makes the function return 0; it returns 1 only when matching rows exist and all of them have `+0x378[i] > 0` (every skill of that kind learned, or crew rows full for siege engines).
Go spec: `allUnlearned(u, mask) = u.f38C != 0 && any(row.flags&mask) && all(matching rows have level <= 0)`.

### 3.7 HUD squad helpers (0x6FFB40, 0x6FFC40, 0x6FF950)

ANSWER:
- 0x6FFB40(unit): if the team (`unit+0x33`) has no members (`team+2 == 0`) returns 0; else integer mean of morale `+0x163` over the unit itself and every valid member recno (`team+3+2*i`, shorts): `sum / (1 + validMembers)`, truncating integer division.
- 0x6FFC40(unit): counts valid members by type class (`type+2`, 10 buckets) and returns the class with the highest count; ties keep the class met first (strict `<`); starts at class 0.
- 0x6FF950: clears the list, scans all units from the highest recno down: same nation (`+2`) as the controlled hero, `+0x104 > 3`, `+0x30 == 0`, type id (`+0x3B`) equal to one of the 8 entries of table `DAT_00A6A570` (shorts), not hidden. The unit recno is stored in the slot of its table index (a lower recno overwrites a higher one). Non-empty slots are then compacted in table order into `hud+0x125[i]` (ints), count `hud+0x145` (max 8).
CONFIDENCE: [C]; [S] that `+0x104` is the rank (FACTS uses `+0x104 > 3` for hero-grade units) and that the table holds the hero unit types.
Go spec: as above; order of portraits is the table order, not recno order.

### 3.8 Loading progress (0x75F3C0)

ANSWER: `pct(+0x6D)` from base `+0x69`, steps `+0x75`, current step `+0x79`, sub-steps `+0x7D`, current sub-step `+0x81`, all ints, integer division: if steps == 0: `pct = base`; else `rem = 100 - base`; `pct = base + rem*(step-1)/steps`; if sub-steps != 0 add `((rem/steps)*(sub-1))/subSteps`; clamp to [0,100] with `0x590AA0`.
CONFIDENCE: [C].
Go spec: exactly the integer formula above; called from the mission loader 0x41C810 (twice), 0x547630 and 0x4329E0 after each step.

### 3.9 Scheme-2 controller helpers (0x43A580, 0x43A650, 0x43A9E0, 0x43A3B0)

ANSWER: handler 0x438B30 (control scheme 2) issues moves through 0x43A580(x,y,z): unit must be valid; calls `0x422F10()`; refuses (returns 0) while the unit action `+0x215` is 0x3D or 0x3B; otherwise returns `0x505DD0(x,y,z,100,0,0) != 0`. 0x43A650(item): valid item -> its position (`0x499930`) -> 0x43A580; on success `ctl+0xDD = 4`, `ctl+0xD7 = 1`, `ctl+0xD3 = item`. 0x43A9E0(target, kind): kind 0 = unit (valid and not hidden, position `0x4FEDB0`), kind 1 = item; on success `ctl+0xD3 = target`, `ctl+0xD7 = kind`, `ctl+0xDD = 3`. 0x43A3B0(sx, sy, x, y, z, out): builds a box x+-5000, y+-5000, z+-1000 (0x9CFC34, 0x9CF778), collects sectors (`0x5EF610`), unprojects the screen point (`0x6152B0`, `0x6154D0`) and returns the nearest mesh hit point.
CONFIDENCE: [C] for code; [S] for the scheme role.
Go spec: click-to-move style helper: a move request is refused in actions 0x3B/0x3D; approach states are 3 (target) and 4 (item).

### 3.10 Linked unit pair (0x51A8A0, 0x459970)

ANSWER: 0x51A8A0(other): with other == 0 and a link present (`+0x1F9 != 0`): clear the link, reset action (`0x508B90(0,1)`), restore the body: `model+0xB8 = type+0x1C3`, re-create the physics body with kind 6 (`0x6AF370(body, body+0x27A, 6, 0, 2, 1)`), set `+0x102 = 1`, return 1. With a valid other and no link: `+0x1F9 = other`, reset action, copy `other+0x102` into `+0x102`, `+0x3F6 = +0x3FA` (blocked-path wait reset), return 1. Otherwise 0.
> **Correction (2026-12-12, i48 3):** the argument `0x501190` passes to `0x459970` is its own first argument (`lea 0x8(%ebp)`, `dis 0x5011C0..0x5011C7`), i.e. the new ACTION id, not an order id. The ids below are action ids (IDLE 1, WALK 0xA, RUN 0xB, T_LEFT 0xC, T_RIGHT 0xD), and "order" in this section and in the table row for 0x459970 is wrong.

0x459970(order record) from 0x501190: when the unit has a link, the linked unit gets `0x501190(action, 0, 1)`: order id 10 -> 0x6A, 11 -> 0x69, 12 or 13 -> 0x69, 1 -> 0x68.
CONFIDENCE: [C] for values; [S] that the pair is rider and mount (the function was not traced to the mount code).
Go spec: mirror table {1: 0x68, 10: 0x6A, 11: 0x69, 12: 0x69, 13: 0x69} applied to the linked unit when the owner enters the listed id.

### 3.11 Animation weapon-class names (0x416910)

ANSWER: case-sensitive `strcmp` table used by the animation resource loader 0x414A30: DEFAULT 0, 1SWORD 1, 2SWORD 2, 2HAMMER 3, 2SPEAR 4, 2STAFF 5, 2FLAIL 6, BOW 7, CROSSBOW 8, SHIELD 9, anything else -1 (0xFFFFFFFF).
CONFIDENCE: [C].
Go spec: map with exact-case keys; unknown -> -1. Go: no such table found (grep `2HAMMER`, `2FLAIL`).

### 3.12 Point in item footprint (0x41C5E0)

ANSWER: `0x41C5E0(x, y, _, margin)` on an item: translate by the item position (`+0x56`, `+0x5A`), rotate by `-item+0x62` (heading), then test `-w/2 - margin <= lx <= w/2 + margin` and `-h/2 - margin <= ly <= h/2 + margin` with `w = (short)type+0x24`, `h = (short)type+0x26`, integer halves (`/2` on ints, margin int), inclusive bounds.
CONFIDENCE: [C] for the bounds; the sin/cos pairing was read from the decompile only.
Callers: 0x4EF090 and the reach test 0x49A010.
Go spec: oriented-rectangle containment with integer half extents and inclusive comparison.

### 3.13 Developer console commands (0x454C80 dispatcher)

ANSWER: command -> handler: `invincible` 0x455630, `unit_level_up` 0x455CC0, `unit_add_hp` 0x455E30, `unit_add_ep` 0x455F50, `unit_add_str` 0x4561D0, `unit_add_def` 0x456330, `unit_add_dex` 0x456480, `unit_add_lea` 0x456590, `del_item` 0x456B90 (0x456070 is an unreferenced copy of add_str). Second argument 0 = controlled hero, otherwise a name resolved with `0x51FDD0` (for `invincible`: a nation, all its units).
- invincible "1": `unit+0x1DD = 999999999`; "0": `= 0`.
- unit_level_up n: `0x523190(clamp(n,1,30))`.
- unit_add_hp n: only if n > 0 and base max HP `+0x13D < 10000`; n capped 9999; `0x45B720(clamp(+0x13D + n, 1, 9999))` then `0x4FE510(+0x13D)` (current HP to max).
- unit_add_ep n: same with `+0x149 < 1000`, cap 999, then `0x4FE5D0(+0x149)`.
- unit_add_str n: `+0x155 < 1000`, cap 999, `0x4FE6E0(clamp(str+n,1,999))` and max HP raised by `n * DAT_00A3CC1C`, clamp 1..9999.
- unit_add_def: `+0x159`, setter 0x4FE740, plus `n * DAT_00A3CCBA` on `+0x13D` (result of the clamp is discarded in this one). unit_add_dex: `+0x157`. unit_add_lea: `+0x15B`.
- del_item name: deletes every item whose name (`item+0xC`) matches, case-insensitive; the loop stops one short of the last recno (`i < count`).
CONFIDENCE: [C]. Priority P3 (developer console, parser 0x454560).

### 3.14 Small UI rules

- 0x6E0830 (kill panel, from 0x52F930) [C]: while slot 1 is shown (`+8`), a key 0x1B or 0x20 in `DAT_00A51D5E`, `0x594700(2)` (mouse), or `0x63E420()` with `DAT_00A51D6B` in 0..3 closes it via 0x6E09D0 and copies `+0xD` to `+0x19`.
- 0x6E00B0 / 0x6E01D0 (script verbs 0x65E8C0 / 0x65E900) [C code, S role]: showing kill-panel slot 2 with type 0, 1 or 4 writes 0 to `(+0x31D)+0x52` of every unit of class 0 (CITIZEN) that has an object at `+0x31D`, and loads texture `KILL` if slot 1 is not shown; hiding writes 1 back.
- 0x6C8C00 / 0x6C9130 [C]: two preview models (`+0x138`, `+0x221`) are switched to clip `F_IDLE` (loop, blend 500.0) when their current clip has no time left; 0x6C9130 returns the remaining clip time in ms (0 when finished, modulo the clip length when looping).
- 0x73B040 [C]: brief-screen model: accumulates real-time delta `DAT_00A500B6`; every 50 ms adds 1.0 degree to the model yaw, wrapping at 360.
- 0x753060 [C]: save/load list: pages = ceil(count/10) (`count/10`, plus 1 when `count % 10 >= 1`); 0 pages shows one empty label; current page = clamp(requested, 1, pages).
- 0x432100 [C]: FPS scheme: direction from mouse delta (`DAT_00A516DC`, `-DAT_00A516E0`): both 0 -> -1.0; axis cases 0, 90, 180, 270; otherwise atan(dy/dx) in degrees.

### 3.15 Flock steering (0x420690 .. 0x422D80), cosmetic

[C] for the listed constants, roles [S]: 0x420690 boid init (nearest-distance fields `+0x46`, `+0x4A` = 999999.0); 0x422CA0 perceived distance (999999.0 when the other boid is itself or beyond the perception range `+0xE`, unless the type flag `+0x2F` is set); 0x421A50 neighbour scan over the other flocks (count `+0x3C`, nearest `+0x42`/`+0x4A`); 0x421730 flee vector only when the nearest foreign boid is closer than type `+0x23`; 0x421810 keep-distance steering: ratio = dist/type+0x27 clamped to [type+0x13, type+0x17], towards when farther, away when nearer, zero when equal; 0x421C50 cohesion: unit vector to the centroid of visible flock mates times type `+0x13`; 0x422D80 pitch from velocity (1.570795 offset).
Go spec: only needed if butterflies are ported beyond the i30a file keys.

## 4. FACTS lines to add/correct

- i36: hero interact searches (this = hero, units of the hero's cell, skip self/hidden, nearest with dist <= best (inclusive, starts at radius), relative angle 0x505960 in [-90,90]): talk 0x46C1F0(100) needs +0x2E9!=0 and type+0x11C&0x200 -> 0x43BD40 posts event 0x200 radius 100.0; hire 0x46FA80(200) needs 0x5094D0!=0, +0x2EB==1, abs(dz)<=100.0 (double 0x9D03C0) -> 0x4E8500; free prisoner 0x471C80(100) needs 0x5094D0(hero)==0, 0x432B90, +0x2E9==0 -> 0x43BEF0: 0x5199B0 re-arm, 0x528300, sight +0x3C1=2000, DAT_00A591C8++ | 0x46C1F0,0x46FA80,0x471C80,0x43BD40,0x43BE40,0x43BEF0 | C (flag roles S) | i36#3.1
- i36: facility tick 0x4C3330 (all facilities from 0x4C55D0): slots 1..+0xC2 at +0x192: invalid unit or unit outside the facility volume (0x60D5F0) -> slot 0 (and unit+4, unit+6 = 0); timer +0x5A += DAT_00A500BE; at > 59999: pool(+0x52) < max(+0x56) -> pool+1 (0x469330); timer = 0 in either case | 0x4C3330,0x4C55D0 | C | i36#3.2
- i36: interaction event 0x200 sub 1 accepted by 0x505820(source): source+0x2ED!=0, source == controlled hero, dist^2 <= 10000.0 (0x9D74F8), angle 0x505960 in [-90,90]; then source+0x2E3 = receiver recno | 0x505820,0x75D540 | C (roles S) | i36#3.3
- i36: attention dismiss 0x49AB70 (input block 0x52F930): action 0x2B edge (mode DAT_00A5B9F8, or DAT_00A5B9FC in RTS): pop-up state 3 -> 0x4AF140 + state 4, state 4/5 -> 6 (a state-3 pop-up reaches 6 in the same call); then reflow 0x499E40 (once, latch +0x44): pop-ups with +8==0 get +0x15 += 40 | 0x49AB70,0x499E40,0x4AEAC0 | C (reflow selection H) | i36#3.4
- i36: RECRUIT_LIST line 0x46B840: code -> 0x4CAD00 -> 0x46B730(list) (rows reset, +0xEC=list, each entry via 0x46A6F0, max 4 rows, upsert by type); next token NORMAL/IRON/WOOD -> fac+0x79 = 0/1/2; recruit screen 0x6EA020 budget = gold DAT_00A596C4 when 0, else fac+0x2F0A; reinforcement queue 0x467EA0 max 4 | 0x46B840,0x46B730,0x46A6F0,0x6EA020,0x467EA0 | C (payment meaning S) | i36#3.5
- i36: 0x50D550(mask): unit+0x38C!=0 and type skill rows (+0x1AD count, flags +0x1B9) matching mask exist and none has unit+0x378[i] > 0; used for class 8 command buttons in 0x70FBE0 with masks 1 and 2 (polarity inverted here, see the 2026-12-13 correction in 3.6: returns 1 iff all matching rows have +0x378 > 0) | 0x50D550,0x70FBE0 | C (mask meaning S) | i36#3.6
- i36: HUD squad morale 0x6FFB40 = (leader +0x163 + sum of valid members) / (1 + valid members), integer, 0 when the team has no members; majority class 0x6FFC40 (10 buckets, first maximum wins); hero list 0x6FF950: hero nation, +0x104 > 3, +0x30 == 0, type in DAT_00A6A570[8], not hidden, portraits in table order, max 8 at hud+0x125, count +0x145 | 0x6FFB40,0x6FFC40,0x6FF950 | C | i36#3.7
- i36: loading percentage 0x75F3C0: steps(+0x75)==0 -> base(+0x69); else base + (100-base)*(step(+0x79)-1)/steps + (sub(+0x7D)!=0 ? ((100-base)/steps)*(substep(+0x81)-1)/sub : 0), integer math, clamp 0..100 -> +0x6D | 0x75F3C0 | C | i36#3.8
- i36: scheme-2 controller move 0x43A580(x,y,z): refused in actions 0x3D/0x3B, else 0x505DD0(x,y,z,100,0,0); approach item 0x43A650 -> ctl+0xDD=4, +0xD7=1, +0xD3=item; approach target 0x43A9E0(target, kind 0 unit / 1 item) -> +0xDD=3; ground pick 0x43A3B0 searches sectors in a +-5000/+-5000/+-1000 box | 0x43A580,0x43A650,0x43A9E0,0x43A3B0 | C (role S) | i36#3.9
- i36: linked unit +0x1F9: set/clear 0x51A8A0 (clear: body kind 6 re-created, +0x102=1; set: +0x102 copied from the other unit, +0x3F6=+0x3FA); 0x459970 mirrors order ids onto the linked unit as actions: 1 -> 0x68, 10 -> 0x6A, 11/12/13 -> 0x69 | 0x51A8A0,0x459970 | C (rider/mount role S) | i36#3.10
- i36: animation weapon-class names 0x416910 (strcmp, case-sensitive): DEFAULT 0, 1SWORD 1, 2SWORD 2, 2HAMMER 3, 2SPEAR 4, 2STAFF 5, 2FLAIL 6, BOW 7, CROSSBOW 8, SHIELD 9, else -1 | 0x416910,0x414A30 | C | i36#3.11
- i36: item footprint test 0x41C5E0(x,y,_,margin): point rotated into item space (pos +0x56/+0x5A, heading +0x62), inside when |lx| <= (short)type+0x24/2 + margin and |ly| <= (short)type+0x26/2 + margin (integer halves, inclusive); used by reach test 0x49A010 | 0x41C5E0 | C | i36#3.12
- i36: distance class 0x508880 (unit+0x22, written by 0x51E280): 1 hero or d^2 <= 4e6, 2 <= 1.6e7, 3 <= 6.4e7, else 4 (0x9D751C/18/14); no hero -> 4; in RTS scheme the reference point is the camera (0x6140A0), not the hero | 0x508880 | C | i36#2 (Go `physics/movement.go` DistanceClass matches the thresholds)
- i36: developer console 0x454C80 (parser 0x454560): invincible 0x455630 (+0x1DD = 999999999 or 0), unit_level_up 0x455CC0 (clamp 1..30), unit_add_hp 0x455E30 (cap 9999), unit_add_ep 0x455F50 (cap 999), unit_add_str/def/dex/lea 0x4561D0/0x456330/0x456480/0x456590 (cap 999), del_item 0x456B90 | 0x454C80 | C | i36#3.13
- i36: 0x480FF0-0x4E3F00 nation reputation / diplomacy / news text functions are Seven Kingdoms heritage ("Fryhtans", "All High", treaty messages); no Joan gameplay dependency found | 0x4B4790,0x4BA540,0x4E0030 | S | i36#1
- i36: unit class loader 0x527220 maps an unknown UnitClass string to 1 (LIGHT_INFANTRY); CART (0x9D7B3C) = 9 | 0x527220 | C | i36#1 (Go `engine/ai_play.go` unitClassID matches)

## 5. Addresses now covered by other reports (37)

0x425720 0x429A60 0x433F40 0x434080 0x434270 0x43B890 0x4574A0 0x458170 0x46DA90 0x48A070 0x48C8C0 0x4975D0 0x4976E0 0x4C5A70 0x4C67E0 0x50C4F0 0x6C3540 0x6C9D20 0x6C9F10 0x6DDF10 0x6DE060 0x6E7B80 0x6EA1A0 0x6F26E0 0x6FE340 0x717F40 0x7240F0 0x724BF0 0x728290 0x7353A0 0x735550 0x735680 0x7365E0 0x736770 0x738B50 0x738D00 0x742F90

## 6. Not fully read (skim only, may still hold rules)

All 403 functions were skimmed; these 56 looked like possible predicates, formulas or state changes but were not read to the end, so no rule is claimed for them:
0x41A740 0x41AF80 0x41BC60 0x41D280 0x425B90 0x427BE0 0x428910 0x4457E0 0x44CDD0 0x452320 0x452610 0x452BE0 0x453CE0 0x4575A0 0x467DD0 0x467FD0 0x468600 0x46B080 0x46B600 0x46CA50 0x4723F0 0x477360 0x478B40 0x479270 0x48F8D0 0x492180 0x4956F0 0x4978F0 0x4985F0 0x4987D0 0x498D30 0x49C710 0x49C970 0x4BBAC0 0x4C6CD0 0x4C6E40 0x4C6FB0 0x4CC3D0 0x4CDC40 0x4EAD00 0x4EC480 0x505BA0 0x509D90 0x50A9E0 0x50B390 0x514B80 0x5156D0 0x528C60 0x5479A0 0x54A2C0 0x6C9C40 0x6E29A0 0x6E4360 0x70EB20 0x729120 0x7294B0

Notes from the skim for the more likely ones: 0x514B80 / 0x5156D0 are two further interact-prompt searches in 0x6D3590 (world object kind 3 of the hero nation, and kind 0x10, containing the hero position); 0x41AF80 returns a signed heading difference to a point in degrees (wrap +-180); 0x425B90 is a wrap-around interpolation used by the camera manager 0x4237A0; 0x4CC3D0 is a key-code translation switch for the remap table; 0x4EC480 returns the nearest track nodes to two points (999999.0 sentinel); 0x50A9E0 attaches an item to hand bone 2 (arg 0) or 3 (arg 1); 0x528C60 applies an order to at most N team members whose `+0x104` equals a given rank; 0x452BE0 applies `0x519250(flag)` to every unit of the current RTS selection group.

The 37 legacy functions (not specified): 0x480FF0 0x486C40 0x48E7F0 0x48F290 0x492720 0x4944C0 0x494CC0 0x498460 0x498B70 0x499380 0x4AF5F0 0x4B4790 0x4B4920 0x4B5420 0x4B5990 0x4B5A90 0x4B5CC0 0x4B6530 0x4B6640 0x4B8360 0x4B8A10 0x4B9000 0x4B9A90 0x4B9F70 0x4BA040 0x4BA540 0x4BA670 0x4BA750 0x4C2D90 0x4C3040 0x4E0030 0x4E0680 0x4E1390 0x4E28C0 0x4E3450 0x4E3BB0 0x4E3F00. Caveat: 0x4B9000 (NATION resource loader) and 0x4B6530 (nation array teardown) are live plumbing; the claim "no gameplay effect" covers the reputation, treaty and news functions and was not proven by a full reachability trace.
