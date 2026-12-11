# i23: combat, hero, mounted/siege, drops, save leftovers (Batch B)

Method: text dump (`dq.py`), raw disassembly (`dis.sh`) for `__ftol` arguments, and a read-only PE reader on the cached copy of `joan.exe` for data strings and vtables. Nothing was run. The game data folder was not mounted during this pass, so values that live in `GAMEPLAY.RES` or `DROPITEM.RES` are given by key name only and marked [U-data].
Tags: [C] read from code with constants resolved, [S] strongly supported, [H] inferred, [U] unresolved. `U` = unit record, offsets are record offsets. Notation `x@A` = address.

Skipped on purpose (already closed, see FACTS): kill handler, XP, EP refill, nation strength, summoner/crew cascade, JOAN swap, death sound, hero game over (`call_gameover_msg`), all in i14 G1/G2; energy attack, rush, jump attack, down attack, potion handlers, ring requirement flow in i16 G4/G5; knock-down variants in i4/i21.

## 0. Corrections and surprises (read first)

1. **Ranged and explosive force scales were swapped in earlier docs.** In `0x75D540`: melee (event 1) multiplies the knock-back vector by **2.0** when the victim is in action `0x4E` (`0x40000000`), **arrow/bolt (events 2 and 0x40) by 2.5** (`0x40200000`), **explosive (event 0x2000) by 3.0** (`0x40400000`). All three use **0.7** (`0x3F333333`) for action `0x29`. i4 §2 / FACTS 334 say "x3.0 for 0x4E, x2.5 on 0x2000": wrong order. Only the arrow/bolt branch lowers stability (`ARR_FALL`). Related correction: an arrow or bolt hit on a mounted victim only plays the flinch; the victim reaches `0x4E` solely when stability hits 0 (ARR_FALL accumulates) or, for event 0x2000, through the clear-space probe. i4 §2.6 / FACTS 334 ('mounted victim -> 0x4E') overstate it.
2. **The ranged force is `0x5051E0`-independent.** `0x5051E0` only computes damage (pierce 0/20/40 by `|angle|` in whole degrees: < 46 -> 0, < 136 -> 20, else 40; guard block with `BLOCKANG`). The reaction vector lives in `0x75D540`.
3. **Unit drop items are rolled at spawn, not only set by `.UNI`/script.** `0x4F8550` (unit init) rolls the unit type's drop list when the type has a list (`type+0x179 != 0`), with a per-class, per-rank chance (§7). The kill handler then drops `U+0x1C5` unconditionally (i14 Q1.7 stays right).
4. **Facility class ids are now complete** (`0x46D820`, §9): RECRUIT = 3, WORKSHOP = 0x10 (16). The Go skip comment in `savegame.go` can go.
5. **Weather/RNG seed is known**: `time(NULL)` seconds at process start (§9.3). Not bit-reproducible across runs, but it is not "process state of unknown origin".
6. **A mounted rider never dismounts on a fall.** Action `0x4E` (H_DROP) and the stand-up (`0x3C`) do not touch the mount link `+0x1E2` (§5).
7. **Corpse fade is linear 255 -> 0 over 10 s** and the formula is exact (§8).

---

## 1. `0x505DD0` return codes

**ANSWER [S for names, C for control flow].** `0x505DD0(this = unit U, x, y, z, speed, shareFlag, guideRecno)`, a path request toward `(x,y,z)` or, in share mode, toward the leader's path. Return value (unsigned char):

| ret | when |
|---|---|
| 0 | not issued: ground probe `0x60CED0` failed; or the unit is not in AI move state `U+0x2A5 == 0xE` and its path list already has nodes (keep following the old path); in share mode when the unit already sits exactly on the target x/y |
| 1 | `U+0x3B8 != 0` (unit is in a busy/attached state): it only stores the target in `+0x3CD..+0x3D5` and turns toward it (atan2 `0x577B90`, `0x50ABD0`), returns 1 immediately; also the direct-steer case where a path was issued for a vehicle-class unit (`type+2 == 9` or `type+0x118 == 0xB` BATTERING_RAM, calls `0x4EB810`) or ordinary (`0x4EB760`) |
| 2 | the nav planner produced no path (`path node count 0x66E8A0 == 0` after planning) or no nav object (`U+0x339 == 0`) |
| 3 | share mode only (`shareFlag != 0`, guide alive, guide dist^2 <= 102400.0 = 320^2, `_DAT_009D7510`): guide path list empty (guide standing) or `U+0x339 == 0`; or after planning a path that reached the guide's route: `(-(n != 0) & 0xFE) + 3` = 1 when nodes remain, 3 when empty |

Path-planned result generally is `2 - (n != 0)` = **1 if a path now exists, 2 if not**. On a planned path the unit's total path length is stored at `U+0x40E` (sum of segment lengths `0x4256D0` = sqrt).
Distance gate: `length_sq(U - guide) > 102400.0` also drops share mode (returns through the non-share branch). `0x4BE770` (FOLLOW_FORMATION, i16 Q3.2) treats 3 and 0 as "keep sharing", anything else clears `+0x32`.
**Go spec:** `type PathStatus uint8 {Pending=0, Ready=1, NoRoute=2, Following=3}`; the AI executor must only use `r==3||r==0` to keep `shareFlag`; anything else resets it. Return Ready when the planner yields >= 1 node, NoRoute when 0 nodes.
**CONFIDENCE:** control flow C, field meanings of `+0x3B8`, `+0x2A5` S.

## 2. Aim assist (`0x42C260`, `0x42C7C0`, `0x42C830`, `0x42CB20`)

**ANSWER [C structure and arithmetic, constants from i16/doc 03].** Constants from `{CHARMOVE}` via `0x454090`: `AIM_R` (`DAT_A3373C`) = 25.0, `AIM_MXD` (`DAT_A33758`) = 2500.0, `AIM_HA` (`DAT_A33754`) = 60.0 (degrees), values per doc 03 line 115 (data file not mounted now). `_DAT_A336AC` = pi (`atan(1)*4` computed by `0x42CF70`).

**Target search `0x42C260(ctl)` -> recno or 0.** Called each frame from `0x42AD50` when `ctl+0xB9 == 0` (no manual aim change), result stored by `0x42C7C0` into `ctl+0xBB` and `U+0x2DB`, then `0x42C830` validates it.
```
best = AIM_MXD(2500); res = 0
cam = camera slot 1 pose (0x563C80(1), 0x423FE0): h = cam.h_dir (rad), v = cam.v_dir, pos = cam eye
normalise h into [aimH*pi/180 - pi, aimH*pi/180 + pi] (aimH = ctl+0xB1 degrees)
dh = |h/(pi/180) - ctl+0xB1| ; dv = |v/(pi/180) - ctl+0xB5|       // 0x427D60 = fabs
if !(scheme(ctl+0x10) == 3 || dh <= AIM_HA) || dv > AIM_HA: return 0   // scheme 3 = FPS (default) has no heading limit; K (0) and J (1) are limited to +-AIM_HA (h1 0.1)
ray = unit forward vector of (h, v)  (0x60BD00 + 0x60C220)
eye = camera slot-1 position (second 0x563C80(1)/0x423FE0 call)
for each unit n (count 0x417AD0 down to 1): n != self, hostile 0x5094D0(self, n), alive (0x42D0E0 false),
    type(n).+0x118 not 2 (HORSE) and not 7 (ANIMAL):      // Special column codes from 0x525080
    p = pos(n); p.z += (int16 type(n).+0x109) * 0.5       // body half height (0x9CF77C = 0.5)
    e = p - eye ; d2 = |e|^2 ; proj2 = dot(e, ray)^2 / |ray|^2 ; perp = sqrt(d2 - proj2)    // 0x428810 = pow(x,2), 0x4256D0 = sqrt
    if perp <= |e|/100.0 + AIM_R  and  |e| < best: res = n ; best = |e|
return res
```
Cone: the accepted perpendicular distance from the aim ray is `AIM_R + distance/100` (25 units plus 1 % of range), the winner is the NEAREST candidate, no front/back test (`dot` is squared; the heading gate stops targets behind in practice).
**Lock maintenance `0x42C830`:** if `ctl+0xBB` is alive: `len(self pos - target pos) > AIM_MXD` or (`scheme != 3`, i.e. K or J, and `dh > AIM_HA`) or `dv > AIM_HA` -> clear `ctl+0xBB` and `U+0x2DB`; else the camera pose is re-installed unchanged (`0x423F40`).
**Camera aim placement `0x42CB20`** (range mode, hero with controller): pivot = hero pos with z + 70.0 (`_DAT_009CFA0C`), offset built from the camera right/forward vectors (scale 10.0 `0x41200000`); same heading/pitch gates; installs pose via `0x423EC0` only when inside the gate. [S: not fully expanded].
**Fire `0x42BA40`** uses `ctl+0xBB` (target + 60.0 z, i16 Q4.4). Look math `0x42BCD0` is already in FACTS line 122.
**Go spec:** implement `findAimTarget(h, v, aimH, aimV, camPos)` exactly as above (nearest within cone `25 + d/100`, max 2500, pitch within 60 deg of the controller aim angle always, heading within 60 deg only for the K and J schemes; FPS has no heading limit); drop the lock when beyond 2500 or outside 60 deg. Class filter: `Special` HORSE (2) and ANIMAL (7) excluded, hostile only, dead excluded.
**CONFIDENCE:** C (structure/numbers, kind 2 = HORSE and 7 = ANIMAL from the `0x525080` token table), S (0x42CB20 details).

## 3. Hero action set: status

Fully specified by i16 Q4.1-Q4.5 and i4 §6; nothing in this pass contradicts it. The numbers a Go implementer needs in one place:
- Energy attack (`0x437910`): `costEP = ftol(epConsume * (float)(maxEP*EGATK_MP)/100.0 / 100.0)`, `costHP = ftol(maxHP*EGATK_HP/100.0)`; EGATK_MP=40, EGATK_HP=20 (gameplay.res); EP >= costEP and HP > costHP (strict); `epConsume = 0x497E10(0x15)` starts at 100.
- Heavy B, rush (0x53), jump heavy (0x1D): `cost = ENERGY_PT * epConsume/100` (int), need `cost <= EP`.
- Hit multipliers per action kind (`0x510750`, exact): base `f = (0x50D3D0(n, combo..) + 10.0) / 11.0`, then if equipment: `f *= (enh + 100) * 0.01` with enh index: action `0x1C` -> 0xB if the current combo letter is 'A' else 0xC (uses `0x50D3D0(9, comboString)`); `0x22` down -> 0xF (`0x50D3D0(0xB,0)`); `0x1D/8/0x19` jump -> 0xD (`0x50D3D0(10,0)`); `0x53` rush -> 0xE (`0x50D3D0(0xC,0)`); `0x1E-0x21` energy -> no enhancer (`0x50D3D0(0xD,0)`); `0x49` mounted lance -> 0xB (A, `0x50D3D0(0xF,..)`) or 0xC (B, `0x50D3D0(0x10,..)`). Other actions return 1.0.
- Aim/bow: §2. Ammo is `item+2` (`0x497490`), drawn at `0x30`, ready `0x36`, shoot `0x33`.
**Go spec:** wire `0x510750` as `actionDamageFactor(action, comboString, equip)` exactly; `0x50D3D0(n, ...)` is the per-kind counter from the combo-skill table (i16 Q4.5 context) [S].

## 4. Enhancer pipeline wiring (`0x497E10` callers)

**ANSWER [C].** The complete caller set of `0x497E10(type, recno)` (no cache, queried live; i16 Q5.2 for the fold rules): `0x42AD50` (0x11), `0x4367C0`/`0x437910`/`0x43CA90`/`0x4BCA60`/`0x4BCDB0`/`0x652C10` (0x15), `0x448080` (0x17), `0x4FE8C0` (0x12, 0x13), `0x507FC0` (0x10), `0x509950` (0x14), `0x5104F0` (7, 8), `0x510750` (0xB-0xF), `0x510BF0` (7, 8), `0x510E80` (9 and 0x16), `0x510F10` (0x16), `0x523320`/`0x523700`/`0x5237E0`/`0x523860`/`0x5238C0`/`0x523920` (1-6), `0x75D540` (0xA).
Exact consumer formulas:
```
maxHP(U)  = U.+0x13D + (equip ? q(1) : 0)                 // 0x523320 (+0x13D is base max HP, int)
maxEP(U)  = U.+0x149 + (equip ? q(2) : 0)                 // 0x523700
STR       = i16 U.+0x155 + q(3) ; DEF = i16 U.+0x159 + q(5) ; DEX/LEAD: 0x523860 (4) / 0x523920 (6) same shape
meleeReduce k2 = equip ? (100 - q(9)) * (100 - q(0x16)) * 1e-4 : 1.0     // 0x510E80
rangedReduce   = equip ? (100 - q(0x16)) * 0.01 : 1.0                      // 0x510F10
weapon (melee) = sum(slot value) * (100 + q(7)) * 0.01 ; ranged *(100 + q(8)) * 0.01   // 0x5104F0 / 0x510BF0
bow range      = 0x507FC0 uses q(0x10) ; rate of fire: draw time = base*100/(q(0x11)+100)   // 0x42AD50 compares elapsed with  duration*100/(q(0x11)+100)
instant kill   = 0x509950 q(0x14) ; arrow deflect = rand(100) < q(10) (0x75D540 events 2/0x2000 when equip) ; troop size q(0x17) in 0x448080
morale         = 0x4FE8C0 q(0x13) (blocks drop when != 0 handled in fold) and q(0x12) (floor)
EP cost scaler = q(0x15) in every EP spend (energy, B, rush, jump heavy, mounted heavy, AI order 21/0x4BCDB0, script 0x652C10)
```
`q(t)` = `equip.0x497E10(t, recno)` (i16 Q5.2: fold over weapon slots, bow slot, rings with `0x4A42F0` requirement gate). Since `maxHP` recomputes every call, ring bonuses toggle live with HP/EP (i16 §0 item 2). **Go spec:** one method `(*Unit).Enh(t)` that folds equipment on demand; replace every raw stat read in combat by the six stat getters above; add the recursion guard for `maxHP -> Enh(1) -> requirement -> maxHP`.

## 5. Mounted fall and knock-back (Q4.21)

**ANSWER [C].** Resolution order for a hit on a victim V (`0x75D540`):
1. **Melee (event 1)**: stability `-= (F+V)/F_FALLR` (int) if `F+V < T_FALLF && V < V_FALLF`, else `= 0` (i4 §2); `0x4FEA80` clamps 0..100 and, at 0: unmounted -> `0x509000(0)` knock-down; **mounted (`0x430190 = U+0x1E2 != 0`) -> `0x501190(0x4E,0,1)`, `0x4FF9F0(0x504010(), now, -1)` restart the action clock, `U+0x356 = 0`**. F, V = hit-script AttackForce/VerticalAttackForce (`row+0x4C/+0x50` of the attacker action; override id in the event; defaults 3000 / 500).
2. **Impulse (all event kinds)** only if V alive and V's type name is not `AUTOBOW`: bearing `t = heading_deg(V) - 0x505960(attacker)` -> byte angle `0x5762C0`; `vec = (cos(t)*Fm, sin(t)*Fm, Vz)` with table cos/sin `0x576AC0/0x5768D0`:
   - melee: `Fm = F`, `Vz = V` (script values), scale 2.0 if V now in `0x4E`, 0.7 if `0x29`;
   - arrow/bolt (events 2, 0x40): `Fm = 3000.0` (`_DAT_009CFB64`), `Vz = 500.0` (`0x43FA0000`), scale **2.5** if `0x4E`, 0.7 if `0x29`; stability `-= ARR_FALL` (via `0x4FEA80(stab - ARR_FALL)`, at 0 the mounted path above);
   - explosive (event 0x2000): same `3000/500`, scale **3.0** if `0x4E`, 0.7 if `0x29`; no stability change;
   applied with `0x6B11A0(vec, now, 100)`: a FORCE slot held 100 ms on body mass 60 (`dv = F/60*0.1 s`: 3000 -> 5.0 units/s horizontal, 500 -> 0.83 vertical; Go `physics.ForceVelocity`). The vertical component is therefore a real third component, not dropped.
3. **Reaction animation** (gated by `0x432B90()` = byte `U+0x2E1` == 0, the same gate as in melee; its writer was not traced [U]) for events 2/0x40/0x2000: `0x40` and `0x2000` on an unmounted victim -> `0x509000(0)`; otherwise the 4-way flinch by `a = 0x505960(shooter)`: `|a| <= 45` -> 0x23, `-135 <= a < -45` -> 0x27, `45 < a < 135` -> 0x28, else 0x26; the victim also turns to face (`0x50ABD0(heading_deg - a)`) unless it is mainChar, in 0x29, or type kind `0xC/0xD`. Event 0x2000: if mounted and the physics probe `0x693170(anim, unit+0x102)` is true (clear space) -> action `0x4E` directly instead of the flinch [S for the probe meaning]. Event `0x4000` (kind-2 object hitting a unit, e.g. a ram): unmounted -> `0x509000(0)`, mounted -> `0x4E`. Event `0x2000` on a victim already knocked down (`0x508FB0`: action 0x40-0x42) -> action `0x29` (DNATKED), `U+0x1E1 = 1`, `U+0x371 = 1` (arrows never reach a downed unit, `0x5051E0` gate).
4. **No dismount.** Clip end of 0x29/0x40/0x41/0x42/0x4E in `0x7C7AB0` (two copies): `U+0x1D1 -= dt`, when the lock `<= 0` (hero under direct control: when the clip finished) -> `0x4FEA80(100)`; alive -> `0x501190(0x3C)` (stand/recover), `U+0x1E1 = 0`; dead -> action `0x2A`. `+0x1E2` is never cleared there. Dismount only through the interact key (i1).
**Go spec:** extend `combatSim.knockBack` to return `(horizontal dir*Fm, Vz)`; add a `forceKind {melee, arrow, explosive}` with scales `{2.0, 2.5, 3.0}` for `H_DROP` and 0.7 for `DNATKED`; mounted + stability 0 -> `H_DROP` (not knock-down) and keep the rider mounted; ARR_FALL only for events 2/0x40.
**CONFIDENCE:** C for constants and branch structure, S for `0x693170`.

## 6. Siege push geometry (LARGE_WEAPON_PUSH, `0x535020`)

**ANSWER [C].** Crew slots come from `unit.res` (loader `0x525080`, tail): `slotCount` (type `+0x1AD`), then for each slot `i` six positional fields: local offset `X, Y, Z` (ints stored as float, type `+0x1B1 + i*12`), facing angle (float, `+0x1B5 + i*4`), role letter (`+0x1B9 + i`: `'M'` = 1 pusher, `'F'` = 2 operator, `'B'` = 3 either), and an item code (`+0x1BD + i*2`, a short from `0x4A36C0`, the weapon attached to the slot). Slot world position `P_i = M * offset_i` where `M` = the engine's model matrix (`0x60EF80` if it has an anim controller `+0x2F5`, else `RotZ(engine.+0x1A) * Translate(engine.pos)`); components are `ftol`-truncated to integers (`0x657110/0x657240/0x657370` for x/y/z). Choosing a slot (`0x656DC0(unit, engine, "M"|"F")`): among slots with matching mask, free (`occupant +0x378[i] < 1`, reservation `+0x37C[i] < 1`), take the one with the smallest squared integer xy distance to the unit; reserve it (`+0x37C[i] = unit recno`) and free the previous candidate's reservation.
`0x535020` (type 1, task 15): `w = task_para(1)`; if the unit has no engine (`0x656AF0 < 1`) and `0x656B50(w)` ok: pref letter = `task_para(2) == 0 ? 'M' : 'F'`, try preferred then the other letter (the fall-back writes `U+0x2AE`-flag fields `param_1[0x157] = 1/0`), cache the slot in `U+0x380` (`-1` = none); issue `0x661340(unit, 7 MOVE_TO_TARGET, prio 10, 0, x, y, z, 0, 10000 ms)` to the slot position, then `0x657670` attaches when `dist^2 <= REACH_DT^2` (REACH_DT = `DAT_A3CC28` = 15, key `REACH_DT` in gameplay.res; written once by `0x51C680`). Arrival is tested by `0x65DDB0` (xy distance from the unit to its slot, `-1.0` if no slot): `<= REACH_DT` -> done: clears `+0x380/+0x384/+0x388`, drops the order queue (`0x528300`) and runs `0x65B9B0`. (Corrected by i34 section 1.4: the seated branch is the reverse. `> REACH_DT` dismisses the crew member through `0x657CC0` and clears the queue; `<= REACH_DT` clears the three fields only when the engine is invalid or dead.)
`DAT_A3CC90` is `BLOCKPER` (50): chance of a defensive block in `0x512070` (i14 Q8.1), unrelated to siege.
**Go spec:** store `Slots []struct{Off Vec3; Ang float32; Role byte(1,2,3); Item int16}` per siege type from `unit.res` (tokens in file order; keys are read positionally, names in the file); `slotWorldPos(engine, i)` = rotate by engine heading and add engine position (truncate to int); `pickSlot` = nearest free by squared int xy distance; push order = MOVE_TO_TARGET prio 10, 10 s, success radius `REACH_DT`.
**CONFIDENCE:** C (data flow), S (the attach step `0x657670` effects), U (key names of the slot fields; data not mounted).

## 7. Treasure drop and item spawn internals (`cb.dropTreasure`)

**ANSWER [C]** (extends i14 Q1.7; chances [U-data]).
**7.1 At spawn (`0x4F8550`).** If the unit type has a drop list (`type+0x179 != 0`): roll `rand(100) <= chance` (`0x590540(100)`, non-strict, so `chance+1` of 100) where the chance depends on rank `type+0x149` and class `type+2`:
- rank >= 4: always true.
- rank 3 ("CAP"): class 1 `LCAP_DI`, 2 `HCAP_DI`, 3 `PCAP_DI`, 4 `MCAP_DI`, 5 `ACAP_DI`, 6 `CCAP_DI`.
- rank < 3 ("INF"): class 1 `LINF_DI`, 2 `HINF_DI`, 3 `POLE_DI`, 4 `MACE_DI`, 5 `ARC_DI`, 6 `CRO_DI`.
Globals (loader `0x51C680`): LINF `A3CCD4`, HINF `A3CC5C`, POLE `A3CCB8`, MACE `A3CCA2`, ARC `A3CD18`, CRO `A3CC7C`, LCAP `A3CC1A`, HCAP `A3CBE8`, PCAP `A3CCA0`, MCAP `A3CC38`, ACAP `A3CCCA`, CCAP `A3CBCC` (all small ints, percent). On success `0x464100(listIndex)` selects the list and `0x464030(&U+0x1C5, &U+0x1C7)` draws one entry into the unit (item id, level); a `.UNI` `Treasure`/`TreasureLevel` key then overrides it.
**7.2 `DROPITEM.RES` list format** (`0x463AA0`, record `0x2B` = 43 B, 1-based index): `+0 i16 index`, `+2 char name[0x20]` (list code), `+0x23 ptr` to a DynArray of entries `{i16 itemId, i16 level, i32 weight}`, `+0x27 i32 totalWeight`. Parse per list: tokens skip, name, then repeated `<ItemCode> <weight>[,<level>]` until the token `End`; itemId = `0x4A36C0(code)`; level omitted -> item `MinLevel` (`item+0x36`).
**7.3 Draw `0x464030`:** `list.total == 0` -> id 0 (nothing); else `r = rand(total) + 1`; iterate the entries from LAST to FIRST (`i = count .. 1`): `r -= weight_i; if r < 1 { id = e.id; level = e.level; return }`; fall through -> id 0.
**7.4 At death (`0x50AFE0`)**, skipped when the game type is 2 (`0x4CD510`): if `U+0x1C5 != 0`: if item type `+0x25B` ("unique") is set and the id is already in the profile list A (`0x472740`, see i11 §6) then substitute with a draw from the list named `unique_random_list` (`0x463ED0` finds it by name, `0x464030`). Then `item = 0x49EA90(id)` (factory), item region `0x4994B0(U.+0x335)`, position `(U.x, U.y, z)` with `z = bodyTop(+0x218) + 0.2` (double `_DAT_009CF9F0`) when the ragdoll body exists else `U.z` (`0x41FF50`), heading `0x499FD0(U.+0x1A)`, **`item.+8 = U.nation(+2)`** (u16), and a 0x52-byte sub-record (`0x456EB0` zeroes `+0x12..+0x51`; `0x456CD0`): `+0 i16 itemId`, `+2 i16 = itemType.+0x2A` (stack/ammo count), `+4 i16 = U.+0x1C7` (level), `+0x32 i16 = U.recno` (owner stamp), `+0x34 i16 = item.+4`; position/heading/region copied by `0x456FE0/0x4571B0/0x457120`; pointer stored at `item.+0xA2`. If the item has a model object (`item.+0x86`) its `+0xB8` (alpha/fade) is 0; for undying corpses (`U.+0x114` 1 or -2) `0x42CF20(0)`.
**Go spec:** `dropTreasure(v)`: (1) at spawn `if v.type.dropList != 0 && (rank>=4 || rand(100) <= chance[class][rankGroup]) { v.treasure = drawList(list) }`; (2) at death `if v.treasure != 0 { id,lvl := v.treasure, v.treasureLevel; if item.unique && seenUnique[id] { id,lvl = drawList("unique_random_list") }; spawn item at (v.x, v.y, bodyTop+0.2 or v.z) with count = itemType.StackDefault, level lvl, owner = v.recno, nation = v.nation }`. Add `DropItem` list to the type loader (name, weighted entries).
**CONFIDENCE:** C structure, [U-data] chance values (read `GAMEPLAY.RES` keys `LINF_DI`... and `DROPITEM.RES`), S for the meaning of `+0x25B`/list A.

## 8. Corpse alpha (exact)

**ANSWER [C].** Per-frame draw `0x5AB6E0` (anim object `O`, rate `O+0x30` float, start alpha `O+0x34` int, stamp `O+0x38`): drawn only while `rate == 0 || (now - O+0x38) <= 1000.0/|rate|` (and the frame has dt, `DAT_00A500BE != 0`). Disassembly `0x5AB871..0x5AB8C3` (`__ftol` argument):
```
t   = now - O.stamp                                  // ms, int64
d   = ftol( float(t) / 1000.0 * float(O.start) * O.rate )      // _DAT_009CF778 = 1000.0f; ftol truncates toward zero
rate >= 0:  a = (rate > 0) ? min(d, O.start) : d       // grows
rate <  0:  a = O.start + d ; if a < 1 { a = 0 }       // fades
alpha = clamp(a, 0, O.start)  (byte); vertex colour (255,255,255,alpha)  via 0x42A260
```
For a dead unit (`0x7C6240`): `rate = -0.1f` (`0xBDCCCCCD`), `start = 255` (or the current alpha when `U+0x114 == -1`), `stamp = death time`, so `alpha = 255 + trunc(-0.0255 * t_ms)`: 255 at death, 128 at 5 s, 0 at 10 s; the record is deleted at `t > 1000/0.1 = 10000 ms` (i14 G2). Weapon/shield objects use the same values. The main character gets no fade.
**Go spec:** `corpseAlpha(t) = clamp(255 + int(float32(t)/1000*255*(-0.1)), 0, 255)` with `int` truncating toward zero; remove at `t > 10000`.

## 9. Save leftovers

### 9.1 Facility class ids (RECRUIT, WORKSHOP and the rest) [C]
`0x46D820(name)` (called by `0x55AE40` CreateFacility, stored as the record class at `+0`): string compare `FUN_007C07B0` in this order (first match wins):
`BARRACK` 1, `WORKSHOP` **16 (0x10)**, `SHOP` 2, `RECRUIT` **3**, `STABLE` 4, `WEAPON` 5, `GRANARY` 6, `HOUSE` 7, `PUB` 8, `CHAPEL` 9, `POST` 10, `GUARD` 11, `KING` 12, `PRISON` 13, `HALL` 14, `MONASTERY` 15, unknown 0. Strings verified from the exe (`HALL`, `KING`, `POST`, `PUB`, `SHOP` sit in 4-byte slots at `0x9D0B00..0x9D0B5C`). The record is built by the vtable factory `0x43C450` (`vtbl+4(class, name)`), name from `FACILITY_NAME`, position `X,Y,Z` plus node offset, `WIDTH/LENGTH/HEIGHT`, `HD` degrees (`0x3F91DF46A2529D39` = 0.017453292519943295 when `HD` key present), and the `ENTRANCE_END` point list. **Go:** `DefaultFacilityWriters` must register ids 3 and 16 (same writer shape as 1/2 unless a sample shows otherwise); until then synthesising them stays blocked only by the per-class extra bytes, not by the id.

### 9.2 WALL and LADDER item records (section 10) [C layout, S semantics]
Item factory `0x49EA90` classes and heap sizes: 1 `0xDB`, 2/3/0xE `0xCE`, 10 `0xCD`, 4 (**WALL**, source file `i_wall.cpp`) `0xEF`, 0xD `0x107`, 0x11/0x12/0xF/0x13 `0xC2`, default (incl. 0xB **LADDER**) `0xC2` = `0xBE` base record + vtable.
- **LADDER (class 0xB)**: base item record only (vtable `0x9D3D78`, writer `0x481BA0`: `0xBE` bytes at obj+4, then the model path string (type `+0x10`, length-prefixed), optional sub-record and optional pointer-list as the base class); no extra bytes. After construction the factory writes the int32 `0x200` at `obj+0x7E` (derived from code, no retail LADDER inspected): record bytes `+0x7A..+0x7D` = `00 02 00 00`, so `+0x7B == 2` and the other three are 0 (class-10 boxes also show `+0x7B == 2` from their own init). It is in the modify-slot list (`0x4A4050` true for class 0xB).
- **WALL (class 4)**: base record plus **45 raw bytes `0x2D` at obj+0xC2** (`0x481A70` writes them after the base via `0x5872E0(obj+0xC2, 0x2D)`; reader `0x481AD0` + vtbl `+0x78` fixup). Initialisation (`0x449A30`, vtbl `+8`): `+0xCA = maxHP = type+0x5E`, `+0xC6 = HP = maxHP`, `+0xCE = type+0x67`, `+0xE6 = 0` (byte), `+0x52 = type+0x62`; `+0xD2/+0xDA` are effect-object pointers (and `+0xD6/+0xDE` their ids, `+0xE2` i16 flag) and `+0xE7/+0xEB` is a pointer + array (i_wall.cpp allocation): all pointers are stale heap garbage in saves, the loader zeroes them (write 0). HP at `+0xC6` is what the siege handler `0x5450B0` reads (limit 400, h3).
**Go:** add class 4 (`extra[45]`: `[0..3]` = 0, `[4..7]` HP, `[8..11]` maxHP, `[12..15]` type+0x67, rest 0, byte `+0x24` (obj+0xE6) = 0) and class 0xB (no extra, `rec[0x7B] = 2`) templates. The per-field copy of type `+0x5E/+0x62/+0x67` needs the object `.pro` fields (`HP`, ...) [S]; unseen offsets default 0.

### 9.3 Weather / process RNG seed [C]
The game RNG object is the global at `0xA45FA8` (state at `+0x7A`, LCG `s = s*0x015A4E35 + 1`, `rand(n) = n * ((s >> 16) & 0x7FFF) >> 15`, i21). It is constructed zeroed (`0x5919A0` memset, ctor `0x4155E0`) and **seeded exactly once at process start**: `0x420EA0` calls `0x5904E0` with `ECX = 0xA45FA8` (and a second RNG object `0xA50490`, render/effects), which does `state = time(NULL)` (`FUN_007B33BF(0)` = CRT `time`, seconds since the Unix epoch). Checked: the only setter reaching this object is `0x590510`, called solely from `0x5904E0`, which has a single caller (`0x420EA0`, twice: `0xA45FA8` and `0xA50490`); the other `+0x7A` setter `0x67CA60` belongs to another class (callers `0x679300/0x678320`), and the remaining `0xA45FA8` data references (`0x4E3740`, `0x67EF90`, `0x4155E0`) are constructor memset helpers (`0x5919A0`), not seeds. No mission-load reseed exists. So the sequence differs on every launch and is not saved; mission start rolls (weather `0x4A5020/0x4A5630/0x45B160`, AI, script `random`) all consume this single stream. **Go:** seed `engine/rng` with `time.Now().Unix()`; for repeatable tests inject a seed. Save files never contain it (section 16 words are rolls, not state).

### 9.4 Class-6 weapons [C, i13 stands]
No new work needed: class 6 items (`0x4A4050` true for 6) are unit equipment created in `0x4F8550` (slot 0/1 `0x4970C0/0x497270`, bow `0x4973A0`, ammo), they are in the modify-slot list after the placed gameplay items; dense recno assignment `N+1..` is acceptable (units reference equipment by recno), as i13 §4.1 specifies.

## 10. Remaining gaps

- `GAMEPLAY.RES` values for the 12 drop chances (`LINF_DI`.. `CCAP_DI`) and the slot field key names in `unit.res` need the game folder mounted (parse read-only with `joa-tools dump kv`).
- `0x693170` (clear-space probe used by event 0x2000 on mounted victims) and `0x657670` attach effects are [S].
- `0x42CB20` camera placement beyond the gate and the numerical meaning of `type+0x109` (body half height, short) are [S].
- Facility per-class record extras (beyond class 1/2) and WALL field-to-property mapping need a retail sample containing those classes; none of the three samples has RECRUIT/WORKSHOP/WALL [U].

## Addendum (follow-up request)

### A1. `U+0x2E1` writer (hit-reaction gate) [C]
`0x432B90` reads byte `U+0x2E1` = "idle mode" flag, the same one the script builtin `is_idle_mode` reports. Writers: `0x519800(unit, flag, anim)` sets `+0x2E1 = flag`, `+0x2E2 = (byte)anim`, requests idle (`0x501190(1)`, or the scripted idle clip `0x501190(7)` when the unit has an action table and `anim != 0` and row 7 exists), then re-draws weapon slots (`0x50A480`); it does nothing if `+0x2E1` is already set and the action is already 7. Callers `0x65DAF0` (single unit: builtin case `0x166`, returns 1 early when already in idle mode with action 7) and `0x65DC20` (all units of a team id `U+0x31 == arg`, skipping units already in idle mode: builtin case `0x99`); the names `set_idle` / `is_idle_mode` come from the builtin string table, the id-to-name pairing is [S]. Clearer `0x5199B0` (`+0x2E1 = +0x2E2 = 0`, weapon re-draw, `0x508B90(0,1)` back to idle action), called from `0x43BEF0` (hero interact), `0x65DBA0`, `0x65DCF0` (single and team "clear idle").
Effect in `0x75D540`: while `+0x2E1 != 0` neither the melee nor the arrow/explosive paths run the flinch/knock-down block (damage, stability and impulse still apply). **Go spec [C]:** add `idleMode bool` + `idleAnim byte` to the unit; `set_idle(unit|team, anim)` as above; skip the reaction-animation selection (not damage, not stability, not impulse) while `idleMode`.

### A2. Drop chances and slot keys: data not available [U-data]
`/Volumes/WDBLACK/Wars and Warriors - Joan of Arc` is still not mounted (checked again), so real `GAMEPLAY.RES`, `unit.res` and `DROPITEM.RES` could not be read; no value is invented. What is settled from code:
- The 12 chance keys are the `GAMEPLAY.RES` `[DROP]`-style entries named `LINF_DI, LCAP_DI, HINF_DI, HCAP_DI, ARC_DI, ACAP_DI, CRO_DI, CCAP_DI, POLE_DI, PCAP_DI, MACE_DI, MCAP_DI` (loader `0x51C680`, all read as ints, percent).
- unit.res slot keys: the loader reads `key value` pairs positionally and discards the key text (every second token via `0x589C70`), so the key names are not in the executable; read them with `joa-tools dump kv unit.res <siege type>`: expect six pairs per slot in this order: X, Y, Z (int), angle (float), role letter (`M`/`F`/`B`), item code. Count key precedes the first slot.
- Per-unit `DropItem`: type `+0x179` is the list index; read it from the unit.res row (field order per `0x525080`, not re-decoded here) [U].
**Go spec:** `DropChance[class 1..6][infantry|captain]` parsed from the 12 keys; map `rank>=4 -> 100`; `rand(100) <= chance`. To fill actual values run, once the drive is mounted: `joa-tools dump kv GAMEPLAY.RES | grep _DI` and the same on `unit.res` for rows with a non-empty drop list.

### A3. Drop data read from the mounted install (resolves A2) [C data, C code]
Read with `strings` on the shipped files (`joa-tools dump gameplay` rejects the RES13 wrapper of `Resource/GAMEPLAY.RES`; `dump res` only lists its entries) and confirmed by a Go test over `resources.LoadGameplay` / `LoadDropLists` (`TestRealDropData`, needs `JOA_DATA_DIR`).
- `GAMEPLAY.RES` keys (percent ints, written as `[KEY]value`): `LINF_DI` 10, `HINF_DI` 12, `POLE_DI` 10, `MACE_DI` 8, `ARC_DI` 8, `CRO_DI` 8 (infantry, ranking < 3); `LCAP_DI`, `HCAP_DI`, `PCAP_DI`, `MCAP_DI`, `ACAP_DI`, `CCAP_DI` all 100 (captains, ranking 3). Roll is `rand(100) <= chance` (non-strict), so 10 means 11 of 100.
- `unit.res` key: `DropItemList : <list name>` (117 rows; `NONE` on 34, `DEFAULT` on 48, the rest name a type list: Light_inf, Light_inf_cap, Heavy_inf(_cap), Poleman(_cap), Maceman(_cap), Archer(_cap), CrossbowMan, Crossbow_cap, Bur_inf(_cap), Bur_Archer(_cap), Bur_Heavy_inf(_cap), S2B1_ALEX). `NONE` or an unknown name gives `type+0x179 == 0`: no roll (`S2B1_ALEX` matches no list in `item/dropitem.res`, so that type never rolls).
- The lists are `item/dropitem.res` (the exe string is `ITEM\DROPITEM.RES`, `0x463AA0`), not `Resource/dropitem.res` (a different 9-list file). 37 RES38 entries, text payload `Code : NAME` then `<item code> : <weight>[,<level>]` lines up to `END`; `DEFAULT` has one entry of weight 0 (total 0: rolls, draws nothing), `UNIQUE_RANDOM_LIST` is entry 37 (12 gem/ring codes, weight 10 each), `Light_inf` is 5 entries totalling 40.
- `0x4F8550` has no `default` in either class switch: a class outside 1..6 never rolls and consumes no random number; ranking >= 4 never rolls either (always true), only the list draw consumes one.
- Go: `resources.GameplayConfig.DropInf/DropCap`, `resources.LoadDropLists/Draw`, `unitsHost.rollDrop` (hook `DropRand`; the stage preview feeds it a stream derived from SimSeed so the sim RNG order does not move [H]).

### A4. Correction of A1: `is_idle_mode` is `+0x167`, not `+0x2E1` [C, verified in the dispatcher `0x649920`]
- Builtin case `0x33` (table id 51 `is_idle_mode`) calls `0x651550`, which returns `*(int*)(U+0x167) > 1`; case `0x34` (52 `is_attack_mode`) calls `0x651590`, `+0x167 == 1`. The Go builtins (`uMode = 0x167`) are right; no offset change.
- The byte `+0x2E1` read by `0x432B90` is written by `0x519800`, reached from dispatcher cases `0x166` (table id 358 `set_prisoner`, via `0x65DAF0`) and `0x99` (153 `set_team_prisoner`, via `0x65DC20`); the clearers `0x65DBA0`/`0x65DCF0` are `free_prisoner` (359) / `free_team_prisoner` (154). So `+0x2E1` is the **prisoner / set_prisoner flag**, not `set_idle` (140) or `is_idle_mode`. Go already stores it as `uPrisoner`; the hit-reaction skip in `combat_play.go` (`unitOffIdleMode`) reads that same byte.
- Also corrected by the same read: item records in saves are `{i16 id @0, i16 count @2, i16 level @4}` (checked on `Mission2-AutoSave.SAV`, the hero's equipped slots and bags), so the bag stack count is `+2`, not `+4`; the primary item effect is `DamageType/Damage/IncDamage` (type `+0x4A/+0x4E/+0x52`), every `AdditionalEffect*` group is in the secondary list (`+0x251`), so the Gryphon ring (`DamageType NONE`) carries MORALE_DROP only as a secondary effect with value 0.
- New in `0x509E90`: every ranged hit also multiplies by `0x510E40` = `(skill(0xE) + 10) / 11` (10/11 with no learned skills), like the melee k1.
