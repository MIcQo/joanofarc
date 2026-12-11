# i42: triage of tiny undocumented functions (60-149 bytes)

Input: `gap_tiny.tsv`, 495 functions of 60-149 bytes in game code (< 0x560000) and interface code
(0x6B8000-0x760000) that no doc cites. All 495 were skimmed from the text dump (`dq.py f`); the ones
that looked like rules were then read in full together with their callers. Raw references for
functions with no call xref were checked read-only in the executable (E8/E9 rel32 scan plus a dword
scan for the incremental-link thunk address), so "dead" below means: the thunk exists but nothing
calls it and no table holds its address.

Confidence tags: [C] read from code with constants resolved, [S] strongly supported, [H] inferred.

## 1. Counts per class

The split is a hand classification made during the skim; the per-class numbers are approximate
(+-5), the total is exact.

| class | count | note |
|---|---|---|
| SEH unwind wrappers, constructors, destructors, vtable-setting dtors | ~95 | `ExceptionList` frames around member ctors/dtors |
| Resource release / lazy load (`0x58ED70` free with `d:\ww\*.cpp` tag, `0x60A550` bitmap free, `0x6099C0` bitmap load "QSAVE", "LETTER", "STRATEGY", ...) | ~75 | no rule |
| Container plumbing (find-by-name loops, delete-all loops, remove-at, linked-list clears, grow arrays) | ~115 | no rule |
| Getters, setters, field resets, struct copies | ~70 | no rule |
| Forwarding wrappers and UI glue (widget triples `0x61F1B0`/`0x61F3B0`, save/load record wrappers `0x5872E0`/`0x5873A0`) | ~55 | no rule |
| Seven Kingdoms heritage (nation yearly projections `0x4B4D90`..`0x4B52F0`, reputation cooldown `0x4B8D60`, news text `0x4BA4A0`..`0x4BA9D0`, talk messages `0x46AD90`, `0x470920`, `0x4E4430`, troop strength `0x509710`) | ~30 | already covered as a block by FACTS line "i36: 0x480FF0-0x4E3F00 ... heritage" |
| Dead code (no reference at all) | 17 | list in section 4 |
| Math / comparator helpers without game constants (lerp `0x459B20` = `0x54A8A0` = `0x5513F0`, axis comparators `0x549C30`/`0x549DC0`/`0x549F90`, rect overlap `0x45C7F0`, profiler ratios `0x45D170`..`0x45D2B0`) | ~14 | no rule |
| **Kept: encodes a gameplay / presentation rule** | 24 | section 2 |

## 2. Kept rules

`+0x215` is the unit's current action id (FACTS action names, `0x415820`). "clip remaining" is
`0x5045F0()` (ms left of the current clip, 0.0 when finished). "clock" is `DAT_00A500BA` (ms).

| addr | size | rule | constants | callers | documented? | Go status |
|---|---|---|---|---|---|---|
| `0x4C0C40`, `0x4C0D90`, `0x4C0F30`, `0x4C0EE0`, `0x4C0F90`, `0x4C1090`, `0x4C10F0`, `0x4C1150`, `0x4C0D40`, `0x4C0C90` | 67-140 | Per-order "may this running order be pre-empted now" predicates, dispatched by `0x4BB3E0` on the current order id (`order+0x1D`). Full table in 2.1. [C] | action sets, see 2.1 | `0x4BB3E0` <- `0x4BAF80` (queue tick) and `0x75D540` (hit event router) | No. S09/g5 only say "`0x4BB3E0` allows" | Missing: `internal/ai/queue.go` sorts by priority only; no per-order gate found (grep `preempt`) |
| `0x512750` | 73 | Same idle-family test as `0x508AB0` ("can move"), but on `unit+0x217` instead of `+0x215`: true for {1,2,3,4,5,6,8,0x43,0x59,0x5A}. Used when the caller's third argument is non-zero. [C] for the set, [H] for what `+0x217` holds (action-table column next to `+0x215`; not labelled in any doc) | ids above | `0x50F570` (two sites), `0x50DB80` (action start) | `0x508AB0` cited in i16 as "can-move" without the id set; `0x512750` no | Not checked |
| `0x429EC0` | 91 | Idle clip variant on return to idle: `r = rand01()` (`0x590660`); `r <= IDLE2_CH` -> action 2 IDLE2; else `r <= IDLE3_CH` -> action 3 IDLE3; else action 1 IDLE; started with `0x501190(action, 0, 1)`. With shipped values: 20 % IDLE2, 20 % IDLE3, 60 % IDLE. [C] | `DAT_00A3CC94` = GAMEPLAY.RES `[IDLE2_CH]` 0.2, `DAT_00A3CC30` = `[IDLE3_CH]` 0.4 (loader `0x51C680`; values read from the shipped file) | `0x508B90` (return to idle; also applied to the mount `unit+0x1E2` after action 0x43) | No (`IDLE2_CH`/`IDLE3_CH` appear in no doc) | Missing: `internal/resources/gameplay.go` loads `IDLE_CC` but not these two keys |
| `0x473140` | 134 | `isSoundPlaying(name)`: id = `0x4D12F0(name)`; true if any of the 12 voice slots (1..12, `0x4CF690`, 0x18 bytes each) is allocated, holds that sound id (`slot+4`) and its OpenAL state is not STOPPED (`0x59FC90` != 4; mapping 0x1011..0x1014 -> 1 initial, 2 playing, 3 paused, 4 stopped). [C] | 12 slots, state 4 | `0x440B30` (RTS command voices), `0x46A040` (workshop tick) | No | Not checked |
| `0x4CFEE0` | 136 | Same test by sound id instead of name. [C] | 12, 4 | `0x4AA340`, `0x4ACE90`, `0x63B390` | No | Not checked |
| `0x470C90` / `0x4CED90` | 130 / 130 | Pause (`0x59F650`) every slot holding sound id whose state is not paused (3) / resume (`0x59F620`) every slot holding it whose state is paused. Used to freeze and restore looping trigger sounds (`trigger+0x19`). [C] | 12, state 3 | `0x49B5E0`, `0x49C080`, `0x4ACE90`, `0x63C6D0` | No | Not checked |
| `0x4D1470` | 76 | Sound-name prefix test `strnicmp(name, "TS_", 3) == 0`. In the animation-group loader a sound column starting with `TS_` is not resolved to a sound id; the field is set to -99 (0xFFFFFF9D) instead. [C] for the encoding, [H] meaning (deferred / per-unit "troop sound" lookup; settle by reading the consumer of `row+0x76 == -99`) | "TS_", -99 | `0x414A30` (anim group loader, both sound columns `row+0x76` and the next) | No | Not found (grep `TS_`) |
| `0x4157C0` | 76 | Animation-group state column parser: "STAND" -> 0, "JUMP" -> 1, anything else -> 0. Confirms that action-table column 0 (`unit+0x213`) has only these two values. [C] | 0, 1 | `0x414A30` | Value meaning yes (FACTS "+0x213 ... ==1 in a jump"); parser no | Consistent |
| `0x4BBA00` | 127 | Combo letters of order 1 (combo attack): letter i (0-based) is byte `(i % 4)` of order param `(i / 4) + 1`, most significant byte first: `(param[k] >> ((4 - j) * 8)) & 0xFF`, k = 1..3 (`order+0x22`, `+0x26`, `+0x2A`), j = 1..4. Up to 12 letters, 0 terminates. [C] | shifts 24/16/8/0 | `0x4BBF20` (order 1 executor; compares with the unit's typed combo `unit+0x227`, length `+0x233`) | No | Abstracted (`w.ComboID(s)` in `internal/ai/melee.go`); equivalent as long as strings <= 12 letters |
| `0x45BBA0` | 92 | Set base max EP (`unit+0x149`): when the new value is larger, current EP (`+0x145`) is raised by the same delta through `0x4FE5D0`; when smaller or equal only the maximum is stored (no clamp here). [C] | - | `0x455F50` (script `unit_add_ep`: delta clamped to 999, result clamped 1..999, then EP set to the new max), `0x50D640` case 7 (skill ADD / undo, step `DAT_00A3CC4C`) | Partly (level-up refill is in FACTS; this raise-by-delta is not) | Not checked |
| `0x469710` | 111 | Shop facility tick (vtable `0x9D08F8` slot 4): while `+0x81 != 0` or `+0x8D == 0`, accumulate frame dt (`DAT_00A500BE`) in `+0x85`; at >= 3,600,000 ms call restock `0x4699F0(+0x89)` if `+0x89 > 0`, then subtract 3,600,000. [C] code, [H] that shop facilities are ever instantiated in a shipped mission | 3600000 ms | vtable only (`0x9D0908`) | No | Not found |
| `0x4CDD40` / `0x4CDDC0` | 119 / 86 | Scenario unit list (`scenario+0x235`, int16 ids, count `+0x275`): append ignores ids <= 0 and silently drops entries once 31 are stored; clear zeroes it. `0x728A90` rebuilds it from every live unit with `unit+0x104 > 3`; script builtin case 0xF9 of `0x649920` (`0x659DE0`) appends one. [C] | cap 31 (0x1F) | `0x659DE0`, `0x728A90`; removal `0x4CDC40` <- `0x659E10`, `0x721A60` | No | Not checked |
| `0x438420`, `0x4C22B0`, `0x46D750` | 135 / 113 / 113 | Fixed capacities of point lists filled by the stage object loaders; extra points are dropped without error: 13 points + per-point value (`obj+0xC6`, values `+0x162`), 8 points (`obj+0x62`), 2 points (`obj+0x55`). [C] caps, [H] which object kinds (loaders `0x55A090`, `0x55AE40` carry no key strings) | 13, 8, 2 | `0x55A090`, `0x55A090`, `0x55AE40` | No | Not checked |
| `0x477BD0` | 111 | Save-list comparator: descending by 64-bit file time (`entry+0x10C` high, `+0x108` low, unsigned); equal times return -1 (unstable, never 0). [C] | - | qsort sites `0x42E4A7`, `0x47732A`, `0x65BFE0` | No | Not checked |
| `0x44F6B0` | 110 | Comparator on {int id, float score}: descending score; on equal score ascending id, but the "greater" branch compares `*p2 < *p2` (always false), so it returns -1 or 0, never 1. [C] | - | qsort sites `0x450341`, `0x4506B0` | No | Not checked |
| `0x42A4D0` | 107 | Mount permission by class (corrected during Go tranche, 2026-12-12): `0x4FC220` passes the mount's kind, not the rider's [S] pending decompile re-read. Earlier text, by rider class: hidden unit (`0x42D0E0`) -> no; rider type class (`type+0x118`) 2 needs mount field `+0x173 != 0`, class 3 needs `+0x17B != 0`; every other class -> no. [C] code, [S] that the two fields are the per-class rider animation sets | classes 2, 3 | `0x4FC220` (mount) | No (FACTS mount line has no class gate) | Not checked |
| `0x43A740` | 127 | Control scheme 2 item click: if the item is alive and its type id (`item+0x4E`) is 0x1E, call `0x43AC60` then `0x43A7D0(item, 1, 1)` and report handled. [C] | type 0x1E | `0x438B30` | No | Not checked |
| `0x509670` | 142 | "Friendly" test used by target filter letter 'F': true when the other unit belongs to the same nation record, or the relation value `0x4B4360(nation)` is > 3. [C] | 3 | `0x503680` (filter 'F'), `0x438B30` | No | Not checked |
| `0x4D1B60` | 71 | Speech state test: state (`+0x130`) is 2 or 3. If false the caller forces state 2 unless it is 4 (`0x4D1B20`), then runs the speech script `0x4D1BE0`. [C] | 2, 3, 4 | `0x63B5E0` | No | Not checked |
| `0x4C1390` / `0x4C18F0` | 70 / 69 | Order cancel bodies used by `0x4BB660`: order 13 restores `unit+0x3F6 = unit+0x3FA` and returns to idle (`0x508B90(0,1)`); order 0x16 clears the typed combo (`unit+0x233 = 0`, `+0x227 = 0`) and returns to idle. Both zero `order+0x1D`. [C] | - | `0x4BB660`, `0x4BDBC0` | No | Not checked |
| `0x6E50C0` / `0x6E5EC0` | 108 / 89 | Quick-save notice ("QSAVE" bitmap widget): display timer `+0x17C` reset to 3000 ms on close and on reset. [C] | 3000 ms | `0x41C710`, `0x470630` | No | Not checked |
| `0x72CA30` / `0x73B160` | 71 / 86 | Two strategy-screen panels start their slide with `0x61F1B0(1, 6.0f, 0, 0, 200)`: widget 1, speed class 6.0, 200 ms delay; selection index reset to -1. [C] | 6.0 (0x40C00000), 200 ms | `0x721A60` | Helper documented (FACTS DELAY helper), these two calls not | Not checked |
| `0x4B03E0` | 109 | Light attenuation keyword: "NONE" -> 0, "RANDOM_ATTENUATION" -> 1, anything else -> 0. [C] | 0 / 1 | `0x49B970` (world light parser), `0x4A0160` (item loader, `item+0xC4`) | No | Not found (grep `RANDOM_ATTENUATION`) |
| `0x6FE280` | 149 | HUD target tracker: stamps `+0x38 = clock`; id 0 clears target and stored value; a new id (or first use) on a live unit stores the id and snapshots `unit+0x135`. [C] code, [H] that `+0x135` is the HP used for the delayed bar | - | `0x4450F0`, `0x5048B0`, `0x5051E0`, `0x6FD8B0`, `0x75D540` | No | Not checked |

### 2.1 Order pre-emption table (`0x4BB3E0`)

**ANSWER.** `0x4BB3E0(order, unit)` returns 1 when the running order may be replaced. By order id
(`order+0x1D`):

| id | allowed when | function |
|---|---|---|
| 0 | always | inline |
| 1 (combo attack) | action not in {0x1C, 0x49} | `0x4C0C40` |
| 2 | action not in {0x30, 0x32, 0x33, 0x34, 0x36, 0x38, 0x39} | `0x4C0D90` |
| 3 | `unit+0x213 != 1` (not airborne), or clip remaining == 0 | `0x4C0F30` |
| 4 | action not in {0x2B, 0x2D} | `0x4C0EE0` |
| 5 | action not in {9, 0x0A, 0x0B} | `0x4C0F90` |
| 6, 7, 8, 9, 0x0C, 0x0D, 0x0E, 0x0F, 0x10, 0x16 | always | `return 1` stubs |
| 0x0A | `order+0x3A < clock` (deadline passed) | `0x433A90` |
| 0x0B, 0x11, 0x12 | `order+0x3A < clock`, or clip remaining == 0 | `0x4C1090`, `0x4C10F0`, `0x4C1150` |
| 0x13 | action not in {0x1C, 0x49} | `0x4C0D40` |
| 0x14 (energy attack) | action not in {0x1E, 0x1F, 0x20, 0x21} | `0x4C0C90` |
| 0x15 (rush) | action != 0x53 | `0x43BBC0` |
| other | never | default |

**CONFIDENCE.** [C] for the table. [S] that `order+0x3A` is the order's own deadline (it is compared
unsigned with the clock in three predicates; the queue record layout in S09 does not name the
offset).

**EVIDENCE.** `0x4BB3E0` switch; `0x4BAF80` line "`*(char*)(order+0x21) < *(char*)(head+4) &&
0x4BB3E0(unit) != 0` -> `0x4BB660(unit)`; `0x4BAF10()`" (signed char priorities, strict); `0x75D540`:
"current order id == 0xC or 0xF and `0x4BB3E0` != 0 -> `0x4BB660`" on a hit event.

**Go spec.** In the order tick, before pre-empting for a strictly higher-priority queue head, call
`canPreempt(orderID, unit, order)` implementing the table; also on a hit event cancel a running
order 0x0C or 0x0F when `canPreempt` is true (both are "always", so the hit always cancels them).
Go today pre-empts on priority alone.

### 2.2 Idle variant (`0x429EC0`)

**Go spec.** Add `Idle2Ch`, `Idle3Ch` (float32, keys `IDLE2_CH`, `IDLE3_CH`) to the GAMEPLAY loader.
When `0x508B90` falls through to plain idle: `r := rand01(); switch { case r <= Idle2Ch: start(2);
case r <= Idle3Ch: start(3); default: start(1) }`. The thresholds are absolute (0.4 is not added to
0.2). The same pick is applied to a ridden mount.

### 2.3 Workshop voice (`0x46A040`), conflict with an earlier report

`0x46A040` does `if (0x473140("RTS_SIEGE_009") == 0) 0x4CEEF0("RTS_SIEGE_008")`. `0x473140` only
tests whether the named sound is playing; it does not play anything. So when a queued build starts
the game plays `RTS_SIEGE_008`, and only if `RTS_SIEGE_009` is not currently sounding. i24/i30a and
the FACTS line describe this as "voice RTS_SIEGE_009 (fallback RTS_SIEGE_008)", which reverses the
roles: 009 is never started here. [C]

## 3. FACTS lines to add / correct

Add:

- i42: order pre-empt gate 0x4BB3E0(order,unit) by order+0x1D: 0 yes; 1 and 0x13 action not in {0x1C,0x49}; 2 not in {0x30,0x32,0x33,0x34,0x36,0x38,0x39}; 3 unit+0x213!=1 or clip remaining 0x5045F0==0; 4 not in {0x2B,0x2D}; 5 not in {9,0x0A,0x0B}; 0x0A order+0x3A<clock; 0x0B,0x11,0x12 order+0x3A<clock or clip remaining==0; 0x14 not in {0x1E..0x21}; 0x15 action!=0x53; 6-9,0x0C-0x10,0x16 always; else never. Used by 0x4BAF80 (head prio > current prio, signed char, strict) and 0x75D540 (hit cancels running order 0x0C/0x0F) | 0x4BB3E0,0x4C0C40,0x4C0D90,0x4C1090 | C (S order+0x3A = deadline) | i42#2.1
- i42: idle variant 0x429EC0 (from 0x508B90, also for mount unit+0x1E2): r=rand01 0x590660; r<=IDLE2_CH (DAT_00A3CC94, GAMEPLAY.RES 0.2) -> action 2; r<=IDLE3_CH (DAT_00A3CC30, 0.4) -> action 3; else action 1; 0x501190(a,0,1) | 0x429EC0,0x51C680 | C | i42#2.2
- i42: 12 voice slots (0x4CF690, 0x18 B, ids 1..12): 0x473140(name)/0x4CFEE0(id) = sound playing (slot sound id slot+4 matches, AL state 0x59FC90 != 4 stopped; 1 initial 2 playing 3 paused 4 stopped); 0x470C90(id) pauses non-paused slots of id, 0x4CED90(id) resumes paused ones | 0x473140,0x4CFEE0,0x470C90,0x4CED90 | C | i42#2
- i42: anim-group loader 0x414A30: state column "STAND"->0, "JUMP"->1, else 0 (0x4157C0); sound columns starting "TS_" (0x4D1470) are stored as -99 instead of a sound id | 0x414A30,0x4157C0,0x4D1470 | C (H meaning of -99) | i42#2
- i42: order 1 combo letters packed in order params 1..3 (order+0x22/+0x26/+0x2A), letter i = byte (param[i/4] >> ((3 - i%4)*8)) & 0xFF, max 12, 0 ends (0x4BBA00, read by 0x4BBF20 against unit+0x227/+0x233) | 0x4BBA00 | C | i42#2
- i42: set base max EP 0x45BBA0(new): raise -> current EP += delta (0x4FE5D0); lower -> only max stored; unit_add_ep 0x455F50 clamps delta <=999, max 1..999 then EP=max; skill ADD 0x50D640 case 7 uses step DAT_00A3CC4C | 0x45BBA0 | C | i42#2
- i42: scenario unit list scenario+0x235 (int16 x31, count +0x275): append 0x4CDD40 ignores id<=0 and drops beyond 31; rebuilt by 0x728A90 from live units with unit+0x104>3; script case 0xF9 (0x659DE0) appends, 0x659E10 removes (0x4CDC40) | 0x4CDD40,0x728A90 | C | i42#2
- i42: save list sort 0x477BD0: descending 64-bit file time (entry+0x10C:+0x108), ties -1 (qsort at 0x42E4A7, 0x47732A, 0x65BFE0) | 0x477BD0 | C | i42#2
- i42: mount gate 0x42A4D0(riderClass) in 0x4FC220: hidden -> 0; class (type+0x118) 2 needs mount+0x173!=0, class 3 needs +0x17B!=0, other classes 0 | 0x42A4D0 | C (S field meaning) | i42#2
- i42: light attenuation keyword 0x4B03E0: "NONE" 0, "RANDOM_ATTENUATION" 1, else 0 (world light 0x49B970, item+0xC4 0x4A0160) | 0x4B03E0 | C | i42#2
- i42: shop facility tick 0x469710 (vtable 0x9D08F8 slot 4): accumulates dt, every 3,600,000 ms restock 0x4699F0(+0x89) | 0x469710 | C (H live in shipped missions) | i42#2
- i42: quick-save notice timer +0x17C = 3000 ms (0x6E50C0, 0x6E5EC0) | 0x6E50C0 | C | i42#2
- i42: dead (unreferenced) tiny functions: 0x416D10 letter->id map, 0x45AD00, 0x4CF8C0, 0x4C6620, 0x4DA3C0, 0x48ED60, 0x48EDF0, 0x4B4F70, 0x46EF50, 0x4CFFA0, 0x4D9DC0, 0x707230, 0x4715A0, 0x428A20; flock helpers 0x421BA0, 0x422BD0, 0x422C30 (dead via 0x420890) | | C | i42#4

Correct:

- FACTS line "i30a ... 0x46A040 ... voice RTS_SIEGE_009 (fallback RTS_SIEGE_008) when a build STARTS" -> "plays RTS_SIEGE_008 unless RTS_SIEGE_009 is currently playing (0x473140 is an is-playing test); 009 is not started here" | 0x46A040,0x473140 | C | i42#2.3. The same wording is in i24 line 88, i30a lines 242/293 and doc 10 line 97.
- FACTS "Open h1: ... 0x5045F0 heroVal" -> 0x5045F0 is the remaining clip time in ms (already used that way in i16 and g5); the open item can be closed.

## 4. Dead code found (no caller, no table entry)

`0x416D10` (letter A/B/C -> 0x1C, E -> 0x1E, J -> 0x1A, else 0xFF; an unused combo-letter to action
map), `0x45AD00` (random pick of 8 from tables `0x9FB1CC`/`0x9FB1DC`), `0x4CF8C0`, `0x4C6620`
(plasma add with clamp 1..255), `0x4DA3C0` (seconds to mm:ss), `0x48ED60`, `0x48EDF0` (0.5 x attack
value; the live copies are the documented `0x451F20`/`0x492B10` paths), `0x4B4F70`, `0x46EF50`,
`0x4CFFA0`, `0x4D9DC0`, `0x707230` (camera at hero z + 40.0), `0x4715A0`, `0x428A20`, and the flock
helpers `0x421BA0`, `0x422BD0`, `0x422C30` (15-neighbour cap, range sentinel 999999.0), dead because
their only caller `0x420890` is dead (i33).

## 5. Addresses not reached / limits

- All 495 addresses were skimmed. The skim showed the first 15-26 lines of each body; functions of
  this size fit, but a handful of longer ones were judged from the visible part only: `0x510220`,
  `0x4D7CA0`, `0x4699F0` (callee, not in the list).
- "Go status: Not checked" means no cheap grep target existed; only the pre-empt gate, the idle
  chances, `TS_`, `RANDOM_ATTENUATION` and the combo packing were grepped in `internal/`.
- Open, each settled by one more decompile: what `unit+0x217` holds (`0x512750`); consumer of the
  -99 sound id (`TS_`); which object kinds own the 13/8/2 point lists (`0x55A090`, `0x55AE40`);
  what the two qsort sites of `0x44F6B0` rank (`0x450341`, `0x4506B0`); whether a shop facility
  (`0x9D08F8`) exists in any shipped stage; the script names of builtin cases 0xF8/0xF9.
