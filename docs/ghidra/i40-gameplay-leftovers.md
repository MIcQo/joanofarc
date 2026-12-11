# i40 - Gameplay, AI and save leftovers of i31, i33, i34, i35, i37 and i39

Scope: the open lists of [i31](i31-gameplay-systems.md), [i33](i33-string-features.md), [i34](i34-ai-mounted-physics.md), [i35](i35-render-saves-audio.md) (PARTIAL rows), [i37](i37-ui-remainder.md) (nation `+0x10`), [i39](i39-saves-render-leftovers.md) and `REMAINING.md` section B, plus doc 10 rows Q2.32 and Q3.29.

Method: text dump (`dq.py`), `dis.sh` for hidden x87 / stack arguments, one linear `objdump` sweep of the private exe copy for "no reader" claims, and read-only parsing of shipped data (`Resource\GAMEPLAY.RES`, `map\*.pla`, `unit\recruit.res`).

Confidence tags: [C] read from code with constants resolved, [S] strongly supported, [H] inferred, [?] unknown.

Corrections to earlier reports found in this pass (details in the sections):

| Earlier claim | Correction |
|---|---|
| i34#2.4 / FACTS "i34: model anim+0x50 is the cross-fade duration ... not a loop flag" | Wrong. `unit+0x2F5 +0x50` IS the loop flag of the running clip (i1 was right). `0x5C80D0` / `0x5C8360` / `0x5C9350` / `0x5C7FF0` belong to the morph-target object, a different class. |
| i30b#G11 / i39#2.5 "`STD.SET` WEFFECTS, values not read" | `WEFFECTS` and `CLOUDSYS` are sections of the plain-text `Resource\GAMEPLAY.RES`; the values are listed in 5.3. |
| i39#1.5 "`+0x26` ptr (stale)" in the throw-item record | `+0x26` is an i32 recno: the unit or item the projectile hit. |
| i39#1.7 "flag `+0x19` draws `CA` with `CAGLOW01..03`"; "two variants" | Three variants exist in code (`CA`/`GLOW0n`, `CK`/`CKGLOW0n`, `CF`/`CFGLOW0n`), but only `CA` is ever started. |
| FACTS "Manual yaw (',' '.') 0x42BCD0" | The key label is wrong: `0x42BCD0` turns the aim with the movement-key angle. Ids 0x32/0x33 are read only in RTS mode and on the 2-D map page. |

---

## 1. Type-2 task bodies and the reach test

### 1.1 Type-2 (HUMAN_LIGHT_GENERAL) bodies `0x536A40`, `0x5370D0`, `0x5377B0`, `0x537F90`, `0x538140`, `0x538730`, attack routine `0x538340`

**ANSWER.** Helper names used below (all [C] in earlier reports): `search(u, filter, range, fromLeader, place, ang1, ang2)` = `0x6517C0` (7 arguments, verified at `0x537541..0x53756C`: `add esp, 0x1C`); `range(u, k)` = `0x65B280`; `ORDER(u, id, prio, team, p1, p2, p3, p4, timeoutMs)` = `0x661340`; `rot(u, t)` = `0x652EE0`; `mode` setters `0x6515D0`, tests `0x651590` (ATTACK) and `0x651550` (ACTIVE); `rand(n)` = `0x590540`; `p(n)` = `task_para(n)` `0x652190`; `endTask` = `0x652370`.

None of the type-2 bodies has the leader preamble (no `0x4216D0`, no FOLLOW_FORMATION order). Type 2 never blocks.

Common head `H(filter, place)` (tasks 1, 6, 10/18, 19):
```
T = search(u, "T", 0, 0,0,0,0)
e = search(u, filter, 150, 0, place, 0, 0)
if e == 0: mode ACTIVE; e = search(u, filter, 200, 0, place, 0, 0); r = rand(50); if e != 0 && r == 0: mode ATTACK
else:      mode ATTACK
```
Common circling block `C(filter, place)` (run in ACTIVE mode, after `set_behaviour("NEAREST_HIGH_PRIORITY")`):
```
a = search(u, filter, range(u,1),   1, place, 0, 0)
n = search(u, filter, range(u,1)/2, 0, place, 0, 0)
if n > 0 && class(n) not in {5, 6}:              // class = type record +2 (archer, crossbow)
    k = rand(10)
    k == 0:   ORDER(APPROACH_ENEMY 12, prio 1, team 0, a, 60, 60, 0, 30000)
    k 1..4:   ORDER(TURN 10, prio 1, rot(u,a), 0,0,0, 2500); ORDER(SHIFT 6, prio 1, 1, 0,0,0, 1500)
    k 5..8:   same with SHIFT dir 2
    k == 9:   same with SHIFT dir 3
    return 1
if a > 0: ORDER(APPROACH_ENEMY, prio 1, team 0, a, 60, 60, 0, 30000); return 1
```
Note that the circling orders aim at `a` (the nearest within `range1`), not at `n`.

**Task 1 ATTACK_PLACE `0x536A40`:**
```
H("E", 0)
if mode ATTACK: if e == 0 return 1; ORDER(TURN, prio 3, rot(u,e), 2500); return attackLG(u)
if mode ACTIVE:
    C("E", 0)
    set_behaviour("NEAREST_HIGH_PRIORITY")
    e2 = search(u, "E", range(u,2), 1, 0, (T == 0 ? 135 : 0), 0)
    if e2 > 0: ORDER(APPROACH_ENEMY, prio 1, team 0, e2, 60, 60, 0, 30000); return 1
    if T != 0 && dist(u,T) <= range(u,3): ORDER(APPROACH_ENEMY, prio 1, team 1, T, 60, 60, 0, 30000); return 1
    mode IDLE; ORDER(APPROACH_PLACE 14, prio 0, team 1, p(1), 0,0,0, 30000)
return 1
```
**Task 6 DEFEND_PLACE `0x5370D0`:** `place = p(1)`; `0x6547A0(place)` is called first (result unused here). Same as task 1 with filter `"EP"` and `place` passed to every search, plus:
- attack arm: `0x6547E0(place, 0)` before the `e == 0` test; TURN prio **4**;
- the `e2` approach uses team flag **1**;
- the `T` approach additionally needs `0x653F30(place, T) != 0`;
- last line: `mode IDLE; ORDER(APPROACH_PLACE, prio 0, team 1, place, 0,0,0, 30000)`.

**Tasks 10 / 18 FOLLOW_UNIT `0x5377B0`:** `f = p(1)`, `fd = p(2)` (0 -> 180).
```
d = (f gone, 0x428B70) ? 0 : trunc(sqrt(dx*dx + dy*dy))      // planar, unit +0x0E/+0x12
r = 0x6592C0()
if d > r + 200: ORDER(FOLLOW_UNIT 16, prio 0, team 1, f, fd, r, 0, 5000); clearTarget(u) (0x6558D0(u,0)); return 1
H("E", 0)
if mode ATTACK: if e == 0 return 1; TURN prio 3; return attackLG(u)
if mode ACTIVE:
    fT = (f != 0) ? search(f, "T", 0, ...) : 0               // the FOLLOWED unit's target
    C("E", 0)
    if fT != 0:
        set_behaviour("NEAREST_HIGH_PRIORITY")
        e2 = search(u, "E", range(u,2), 0, 0, (T == 0 ? 135 : 0), 0)     // fromLeader 0 here
        if e2 > 0: ORDER(APPROACH_ENEMY, prio 1, team 1, e2, 70, 70, 0, 30000); return 1
        if T != 0 && dist(u,T) <= range(u,3): ORDER(APPROACH_ENEMY, prio 1, team 1, T, 70, 70, 0, 30000); return 1
    mode IDLE
return 1
```
**Task 13 RTS_ATTACK_UNIT `0x537F90`:** `t = p(1)`; hit-reacting (`0x6512D0`), `t` gone (`0x428B70`) or `0x65C8D0(t)` -> `endTask`. `dist(u,t) >= 200` -> `ORDER(APPROACH_ENEMY, prio 1, team 0, t, 100, 100, 0, 30000)`. Else `mode ATTACK`; if ATTACK: `ORDER(TURN, prio 4, rot(u,t), 2500)`, `attackLG`; else if ACTIVE: the same approach order.

**Task 17 RTS_ATTACK_ITEM `0x538140`:** `i = p(1)`; hit-reacting, item invalid (`0x65B6A0(i) == 0`) or `0x425D50(i) != 0` -> `endTask`. `0x653060(u,i) > 149` -> `ORDER(APPROACH_ITEM 13, prio 1, team 0, i, 100, 50, 0, 30000)`. Else `mode ATTACK`; if ATTACK: item invalid -> `endTask`; `ORDER(TURN, prio 4, 0x653000(u,i), 2500)`, `attackLG`; else if ACTIVE: the same approach order. (No item-class test, unlike the archers.)

**Task 19 (RTS move with engagement) `0x538730`:**
```
H("E", 0)                                   // T is searched and discarded
if mode ATTACK && e != 0: TURN prio 3; return attackLG(u)
if mode ACTIVE:
    C("E", 0)
    ORDER(MOVE_TO_TARGET 7, prio 0, team 0, p(1), p(2), p(3), 0, 30000)
    if 0x65B800(u, p1, p2, p3) < 201: endTask(u)       // 3-D distance to the point, truncated
    mode IDLE
return 1
```
**Tasks 0, 3, 4 `0x536390`** (read for comparison, i31 did not quote it): head `H("E", 0)`; attack arm as task 1 (TURN prio 3). ACTIVE: `a = search("E", p(1) == 0 ? range1 : range1/2, 1, ...)`, then the circling block on `a`; the `e2` / `T` block (team 0 for `e2`, team 1 for `T`, 60/60) runs only when `p(1) == 0`; no IDLE mode and no place order at the end.

**Attack routine `attackLG` `0x538340`** (type 2 slot of `0x546970`):
```
r = rand(100); canDown = 0x652AA0(u); near = canDown ? 0x652820(u) : 0
if r < 60 && canDown && near: ORDER(DOWN_ATTACK 19, prio 2, 0,0,0,0, 1500); return 1
if r < atkChance(u) (0x511F80):
    u+0x2DF = 0x511E70()
    k = rand(14)
    k 0..2:   combo "A",   n 1
    k 3..4:   combo "AA",  n 2
    k == 5:   combo "AAA", n 3
    k 6..12:  combo "AAB", n 4
    k == 13:  if 0x652C10(u): ORDER(ENERGY_ATTACK 20, prio 2, 0,0,0,0, 1500)      // no SHIFT afterwards
    combo = ORDER(COMBO_ATTACK 1, prio 2, team 0, 0x6511F0(str, 1), 0, n, 0, 1500);
            then rand(100) < 90: ORDER(SHIFT, prio 1, 3, 0,0,0, 1500)
else if r >= 90: ORDER(SHIFT, prio 2, rand(3)+1, 0,0,0, 1500)
return 1
```

**CONFIDENCE.** [C]. Order ids, priorities, radii and timeouts are literal pushes; the argument split between `range()` and `search()` was confirmed by disassembly (`0x537541..0x53756C`: `push 0; push 0x87; push place; push 1; push 2; push u; call range; add esp,8; push eax; push "EP"; push u; call search; add esp,0x1C`) and the combo order by `0x53841B..0x538438` (`push id; push 0; push 2; push 1; push u`, the three earlier pushes being `1500, 0, n, 0`). Strings: `0x9D7DD4` "A", `0x9D7DD0` "AA", `0x9CFC70` "AAA", `0x9D7DD8` "AAB", `0x9D7DCC` "EP", `0x9CFC2C` "E", `0x9D626C` "T". [S] the meaning of `0x6547A0`, `0x6547E0`, `0x653F30` (place helpers, i34 open list).

**Go spec and divergence.** `internal/ai/dispatch.go` `type12Task` routes type-2 tasks 0, 1, 6, 10/18, 19 to `engage` and 13/17 to `rtsAttack`; `internal/ai/melee.go` `profileFor` gives type 2 `preamble = true` and `Attack` uses `attackLight` for type 2 (the TODO at `melee.go:215`). Needed:
1. No leader preamble for type 2 (`profile{150, 200, true, false}`).
2. Per-task idle tails: task 1 ends with `mode IDLE` + `APPROACH_PLACE(p1)` prio 0 team 1; task 6 uses filter `"EP"` with `place = p1`, TURN prio 4, team flag 1 on the `range2` approach and the `0x653F30` gate on `T`; tasks 10/18 need the follow preamble (`d > 0x6592C0() + 200` -> `FOLLOW_UNIT` prio 0 team 1, 5000 ms, clear target), the "followed unit has a target" gate, `fromLeader = 0`, 70/70 approach and `mode IDLE`; task 19 issues `MOVE_TO_TARGET(p1,p2,p3)` prio 0 and ends the task inside 201 units; tasks 0/3/4 halve `range1` and skip the second block when `p1 != 0`.
3. Circling orders target `a` (nearest in `range1`), with `n` (nearest in `range1/2`) used only for the class test. `idleMelee` targets `near`.
4. `ang1 = 135` on the `range2` search when the unit has no target `T` (`World.Search` lacks `fromLeader`, `place`, `ang1`, `ang2`; same gap as REMAINING A.12).
5. Add `attackLG` as above; `ids.go` has no `"AAB"` combo constant (it has `AAAA` and `AAAB`).
6. `rtsAttack` matches tasks 13 and 17 for type 2 once `Attack` dispatches to `attackLG`.

### 1.2 Reach test `0x49A010(item, attackerId, mode)`

**ANSWER.**
```
att = unit(attackerId); if att+0x2ED == 0 (not shown): return 0
row = actionRow(att+0x2F1, att+0x0A); grp = animGroup(0xA5D0F8, row+0x72)
w = 0
if att+0x1BD != 0: w = itemType(item(att+0x1BD)+0x0A) + 0x32
if att+0x1BF != 0: w = itemType(item(att+0x1BF)+0x0A) + 0x32      // second slot overrides the first
if w < 0: w = 0
if !hostile(item+8 nation, att+2 nation) (0x4B6860): return 0
reach = grp+0x30 + w                                                // integers
A = att position (0x4FEDB0); P = item position (0x499930)
if !footprint(item, A.x, A.y, A.z, reach) (0x41C5E0, margin = reach): return 0
if |A.z - P.z| > reach: return 0
a1 = float(grp+0x40); a2 = float(grp+0x44)                          // action angle window, degrees
mode 0: b = 0x5059B0(att, item+4)                                   // bearing of the item from the attacker
        return min(a1,a2) <= b && b <= max(a1,a2)                   // inclusive
mode 1: L = A rotated into item space (rotation -item+0x62 about item+0x56/+0x5A)
        ray(h) = segment L -> itemSpace(A + (cos h, sin h) * reach)
        hit(h) = 0x444A20(L, rayEnd): the segment crosses any of the four edges of the rectangle
                 |x| <= (i16 T+0x24)/2, |y| <= (i16 T+0x26)/2 (integer halves), both parameters in [0, len]
        return hit(H) || hit(H + a1*deg2rad) || hit(H + a2*deg2rad)
            || ((a1 > 90 || a1 < -90) && hit(H + (a1 > 0 ? +pi/2 : -pi/2)))
            || ((a2 > 90 || a2 < -90) && hit(H + (a2 > 0 ? +pi/2 : -pi/2)))
        // H = att+0x1A body heading in radians
```
**CONFIDENCE.** [C] (was [S] in i30a). `dis 0x49A010..0x49A856`: `0x9CF884` = 0.017453292, `0x9CFBA8` = 90.0, `0x9CFC0C` = -90.0, immediates `0x3FC90FDB` / `0xBFC90FDB` = +-1.5707964, `0x9CF5C4` = 0.0; mode-0 compare at `0x49A80B..0x49A854` (swap, `jne` on `0x41` = inclusive upper bound). [S] the exact intersection maths inside `0x664C60` (segment / segment helper, not opened).

**Go spec.** Go has no destructible damage path (REMAINING A.22). When it lands: `ReachItem(att, item, mode)` exactly as above; gates use mode 1, OBSTACLE and BOX mode 0 (i31 1.3). The extra +-90 degree rays exist only for actions whose window exceeds +-90 degrees.

---

## 2. Garrison spawner cadence

**ANSWER.** `0x467590` is slot 4 (`vtbl+0x10`) of the place vtable `0x9D0780` (constructor `0x4674C0`; `0x9D0790` holds the incremental-link thunk `0x404DB8`). Its only caller is the place loop `0x46D4A0`: `for i in 1..count (0x417AD0): if !deleted(i) (0x44CF80): place(i).vtbl[4]()`. `0x46D4A0` is called once per world update from `0x4E5FC0` at `0x4E60C7`, inside the world block (speed != 0, `sys+0x151 == 0`, `0x41C7E0()`, `DAT_00A500C2 != 5`), in this order: `0x476BB0`, `0x4B0780`, `0x4AFB20`, `0x51E280`, `0x487960`, `0x547030`, `0x431F20`, `0x464740`, `0x4913C0` (projectiles), `0x4EF090`, `0x4C55D0` (facility tick), **`0x46D4A0`**, `0x4E4BB0` (territory ping), `0x471620` (script VM), `0x63C650`.

So the cadence is every rendered world frame (not paused), every live place, at most one unit per place per frame, with no timer and no dt term. The only throttle is the i31 rule "place rectangle holds no live unit".

**CONFIDENCE.** [C] (xref table: the only reference to `0x467590` is the vtable data word; the only `vtbl+0x10` call on a place is `0x46D4A0:14`).

**Go spec.** No Go counterpart (REMAINING A.24). `World.TickPlaces()` after the facility tick and before the territory ping and the script VM; per place `GarrisonSpawn()` of i31 4.2 once per frame, frame-rate dependent by design (at 500 fps a cleared camp refills in one frame per unit as soon as the rectangle is empty; the rectangle test stops it after the first spawn because the new unit stands inside).

---

## 3. KNOCKDN looping and the horse heading

### 3.1 Clip loop flag (KNOCKDN, i34 2.4)

**ANSWER.** The animation object of a unit (`unit+0x2F5`) is filled by the play call `0x5ABE30(this = unit+0x2F5, animSet, clipName, startMs, loop, blend, blendDur)`:

| Offset | Field |
|---|---|
| `+0x04` | animation set |
| `+0x44` | clip index (from `0x5B4A60`) |
| `+0x48` | sub index (i8) |
| `+0x4C` | start time, game clock ms |
| `+0x50` | **loop flag** (the `loop` argument) |
| `+0x7C`, `+0x80` | blend flag and blend duration (only when `+0x78 != 0`), else `+0x7C = 0` |

The remainder helper `0x5045F0` (the `local_14` of `0x7C7AB0`) is:
```
elapsed = clock - anim+0x4C                       // unsigned
if anim+0x50 != 0: elapsed %= ftol(clipDuration)  // looping clips wrap
rem = (clipDuration <= elapsed) ? 0.0 : clipDuration - elapsed
```
so a looping clip never reports remainder 0 except on the exact wrap frame, and the test `anim+0x50 != 0 -> return` in `0x7C7AB0` is "the current clip loops, there is no clip end to handle". i1 read it correctly; the i34 correction is withdrawn. The functions i34 cited (`0x5C80D0`, `0x5C8360`, `0x5C9350`, `0x5C7FF0`) write `+0x48 / +0x4C / +0x50` of the morph-target object (callers `0x5AE2C0`, `0x5AE360`, `0x4D1BE0`; it owns vertex delta arrays at `+0x58..+0x64` and a 0x44-byte target table at `+0x38`), where `+0x50` is indeed a blend duration.

The loop flag is chosen per ACTION id by the clip starter `0x4FF9F0(unit, row, clock, blend = -1)` (called from `0x7C7AB0` when `unit+0x356` is set), not per data row:

| Action ids (`unit+0x215`) | loop | default blend | Notes |
|---|---|---|---|
| 1, 4, 7 | 1 | 1; 0 when the previous action `+0x219` is 0x3A, 0x4F..0x52 or 0x65 | start = clock + `rand(5) * 200` ms (0 for the main character); `unit+0x223 = 1` |
| 9, 0x0A, 0x0B, 0x0C, 0x0D, 0x10 | 1 | 0 | weapon models: loop 1, blend 0; `+0x223 = 1` |
| 0x43..0x46, 0x59, 0x5A, 0x68, 0x69, 0x6A | 1 | 1; 0 when the previous action is 0x4F..0x52 | `+0x223 = 1` |
| 0x54..0x57 | 1 | 1 | weapon models blend 0; `+0x223 = 1` |
| 0x4F, 0x50, 0x51, 0x52, 0x60 | 0 | 0 | `+0x223 = 0` |
| everything else (default arm) | **0** | 1 | `+0x223 = 0` |

`unit+0x223` mirrors the loop flag. A clip is (re)started only when the row differs from the current one (`unit+0x0A`), or the action is 0x23..0x28 or 0x4A..0x4D, or the remainder is 0. Speed argument: `float(row+0x20)`.

KNOCKDN / KNOCKDN2 / KNOCKDN3 (0x40, 0x41, 0x42), 0x29 and 0x4E (H_DROP) fall in the default arm: **non-looping**, blend on. The stand-up logic of i1 therefore works as specified.

**CONFIDENCE.** [C]. `dis 0x4FFC6B..0x4FFC90` (`ecx = [unit+0x2F5]`, pushes `animSet, row+0x4D, clock, 1, blend, float`), `0x5ABE30` body (`this[0x13] = start`, `this[0x14] = loop`), `0x5045F0` (`0x504664..0x504685`).

**Go spec and divergence.** `internal/animation/actions.go` `LoopsByDefault(movement string)` is an [H] guess by MOVEMENT name used by the preview; the AI runtime passes `loop` by hand (`internal/engine/ai_play.go:650`). Replace both with `animation.LoopForAction(id int) bool` from the table (1, 4, 7, 9..0x0D, 0x10, 0x43..0x46, 0x54..0x57, 0x59, 0x5A, 0x68..0x6A loop; all others do not) and `BlendForAction(id, prev int) bool`. Keep KNOCKDN, KNOCKDN2, KNOCKDN3, H_DROP and DNATKED non-looping (now [C]). Idle start offset `rand(5) * 200` ms for non-hero units is new (it desynchronises idle loops).

### 3.2 Horse heading follows the rider

**ANSWER.** Links: `rider+0x1E2` = mount recno (`0x430190` = "is mounted"), `horse+0x1E6` = rider recno, `rider+0x1EA` = mounted flag. Two mechanisms, both without any turn rate of their own:

1. Body-heading setter `0x4FF870(unit, rad)`: when the unit has a mount (`+0x1E2` valid, mount has a model) and its action is not 0x4F..0x52, the MOUNT's model body is rotated first (`0x6AF190(mount.model, rad, 0, 0)`); if that fails the call returns 0 and the rider is not turned either. Then the unit's own model body is rotated and `unit+0x1A = rad`. The rider's rate-limited body turner `0x4F2190` calls this setter, so the horse model turns with the rider in the same call.
2. Per-tick link maintenance `0x5174E0(horse)` (called from the unit tick `0x52C490` at `0x52CAC5`), when `horse+0x1E6` is a valid rider with `rider+0x1EA != 0` and rider action not 0x4F..0x52:
```
h = rider+0x1A                               // rider body heading, rad
horse.SetBodyHeading(h)                      // 0x4FF870
if horse+0x1A != h:                          // the horse body could not rotate (blocked)
    h = horse+0x1A
    rider.SetBodyHeading(h); rider+0x1E = h / deg2rad     // rider snaps back to the horse
horse+0x1E = h / deg2rad                     // horse desired heading = shared heading
```
So the horse never steers itself: its body heading is a copy of the rider's body heading each tick, its desired heading `+0x1E` is overwritten each tick (its own turner has nothing left to do), and a blocked horse vetoes the rider's turn. The visible turn rate of a mounted hero is the rider's `0x4F2190` rate (FACTS "i30b: unit heading turner").

**CONFIDENCE.** [C] (`dis 0x517755..0x5177B6`: `ecx = rider` for `0x4FF850`, `ecx = horse` for the first setter, `fcomp` on `horse+0x1A`, `ecx = rider` for the fallback setter and `0x50ABD0`, `ecx = horse` for the final `0x50ABD0`; `0x9CF884` = deg2rad).

**Go spec.** No mounted path in Go (REMAINING A.45). `Mounted.Tick`: after the rider's turner, `horse.BodyHeading = rider.BodyHeading`; `horse.Desired = deg(rider.BodyHeading)`; if the horse's rotation is refused by collision, revert the rider's body and desired heading to the horse's. Do not run a separate turner on a ridden horse.

---

## 4. Nation record `+0x10`

**ANSWER.** `nation+0x10` (i32) is a membership counter maintained only by the nation setter `0x509250(unit, newNation)`:
```
if unit+2 == newNation: return
if record(old) exists:  removeMember(old, unit) (0x4B5CC0); old+0x1389 -= maxHP(unit) * typeWeight (0x4B5520, floored at 0); old+0x10 -= 1
unit+2 = newNation
if record(new) exists:  addMember(new, unit) (0x4B5E40);    new+0x1389 += maxHP(unit) * typeWeight;                     new+0x10 += 1
```
A death does NOT decrement it: the kill handler `0x7C6240` only subtracts the strength term (`0x4B5520(-maxHP * typeWeight)` at `0x7C6FA9`), and the unit delete `0x461F10` only removes the unit from the member lists (`0x4B5CC0`). No other function writes the field (the two lines in `0x509250` are the only writes through the nation accessor `0x47B600`; no nation method in `0x4B4000..0x4B7FFF` writes `+0x10`). So `+0x10` = number of units ever given this nation (created, spawned, loaded or converted) minus the units that left it by a nation change. It counts the dead.

Only reader: the debrief `0x72A620`: `enemyTotal = sum of +0x10 over nations hostile to the hero's nation`, `percent = kills * 100 / enemyTotal` (0 when the total is 0). The kill percentage is therefore "kills out of every enemy that ever existed in the mission", as intended.

Callers of `0x509250` (all sources of the count): unit create `0x51DFC0`, `.UNI` loader `0x558A60`, save loaders `0x47DE30` / `0x4797A0`, garrison `0x467590` (2 sites), workshop `0x46A040`, barrack `0x4C09A0`, free prisoner / hire `0x4E8500`, nation merge `0x4B56A0`, script built-ins `0x6542B0`, `0x654560`, `0x655150`, `0x655200` (2), `0x655750`, `0x6584E0`.

**CONFIDENCE.** [C] for the writers and the reader found; [S] for completeness (a write through a raw pointer that the decompile does not show as `+ 0x10` on the accessor result cannot be excluded).

**Go spec.** `Nation.Members int`: `++` when a unit is assigned to the nation, `--` only in `SetNation` for the old nation; never on death or delete. Debrief `enemyTotal` = sum over hostile nations. Go has no such counter (`grep` finds none); the debrief percentage needs it (REMAINING A.34).

---

## 5. Save records, lightning values and the bolt position

### 5.1 Throw-item record (section 12, 0x6C bytes): the gaps

**ANSWER.** Complete layout (i39 1.5 plus the gaps):

| Offset | Type | Field |
|---|---|---|
| `+0x00` | i32 | own recno |
| `+0x04` | ptr | physics body (stale) |
| `+0x08` | i32 | projectile item recno |
| `+0x0C` | i32 | family |
| `+0x10` | i32 | looping `ARROW` sound handle |
| `+0x14` | u32 | launch time; 0 = not launched yet (the per-frame loop skips the record) |
| `+0x18`, `+0x1C`, `+0x20` | f32 | aim vector (z 0) |
| **`+0x24`** | **i16** | **finished flag**: set to 1 by `0x4E6FB0` (after `0x4551F0` released the trail, the item, the sound and zeroed `+4`, `+8`, `+0x10`, `+0x2A`, `+0x2E`); the loop `0x4913C0` deletes a launched record with this flag set on its next pass |
| **`+0x26`** | **i32** | **hit target recno** (not a pointer): unit recno, the unit's `+0x1E6` rider link or an item id written by the hit handlers `0x4FBC90`, `0x514C40`; 0 = still flying. The loop only applies the lifetime / at-rest removal while it is 0; `0x42BC50` returns it. Zeroed on load. |
| `+0x2A` | i32 | attacker recno |
| `+0x2E` | ptr | attacker body (stale) |
| `+0x32`..`+0x52` | | TL, DL, M, MXD, MND, TR, FC, AV, GL (i39) |
| **`+0x56..+0x65`** | 16 bytes | **unused**: no read or write in any function that takes the record (`0x507FC0`, `0x498E90`, `0x5133E0`, `0x4FCC00`, `0x4913C0`, `0x4FBC90`, `0x514C40`, `0x4551F0`, `0x4EA370`, `0x42BC50`, `0x4EAD00`, `0x482DC0`, `0x482E00`); always 0 from the `memset` in `0x420110` |
| `+0x66` | ptr | trail effect object (`0x687500`; freed by `0x4551F0`; stale, zeroed on load) |
| **`+0x6A`** | **i16** | **impact posted flag**: set to 1 in `0x4FCC00` when the ground / wall impact events of families 2, 3, 4 have been posted, so they fire once |

Per-frame loop `0x4913C0` (world update, before the facility tick): for each launched record (`+0x14 != 0`): flag `+0x24` set, item gone or body gone -> delete (`0x4EA9C0`); planar distance from the launch-relative vector `+0x18` exceeds DL (`+0x36`) -> delete; `+0x26 == 0` and (body at rest `body+0x298 != 0` or `clock > +0x14 + TL`) -> delete; else `0x4FCC00`.

**CONFIDENCE.** [C] for `+0x24`, `+0x26`, `+0x6A` and the loop; [S] for "unused" (13 functions searched, no hit; no sample record exists).

**Go spec.** `savecompat.ThrowItem`: add `Finished() bool` (`+0x24`), `HitTarget() int32` (`+0x26`, keep zeroing it on load as the original does), `ImpactPosted() bool` (`+0x6A`); treat `+0x56..+0x65` as zero padding. Runtime projectile: the three removal rules of the loop.

### 5.2 News record (section 6, 0x52 bytes): the gaps

**ANSWER.**
- `+0x2C..+0x40` is one `char[21]` name: `0x58F050(dst, src, 1, 0x14)` copies at most 20 characters and then writes the terminator at `dst[n]`, so `+0x40` is the NUL slot of a 20-character name. It is not a separate field.
- `+0x20..+0x2B` (12 bytes, three i32 slots after the parameter `+0x1C`) have no writer: the static template `0xA39E20` has no reference to `0xA39E40..0xA39E4B`, and no creator (`0x4B9E20..0x4BA270`) or text handler writes `rec+0x20/+0x24/+0x28`. They are always 0 (unused parameter slots of the inherited record).

**CONFIDENCE.** [C] for `+0x40`; [C] "always zero" and [S] "unused parameters" for `+0x20..+0x2B`.

**Go spec.** `NewsSnapshot` record: `Name [21]byte` at `+0x2C`, `Reserved [3]int32` at `+0x20` written as 0.

### 5.3 `LG_*` values

**ANSWER.** The loader `0x547140` reads through the same section accessor as `{CHARMOVE}` (`0x47CBF0(section)`, `0x47C180(key)`), i.e. from the plain-text `Resource\GAMEPLAY.RES`, not from `STD.SET`. Shipped values (lines 258..274 of the file):

| Key | Value | Global | Type | Source comment |
|---|---|---|---|---|
| `LG_MND` | 1500 | `0xA3CDDC` | int | LIGHTNING_MIN_DISTANCE |
| `LG_R` | 800 | `0xA3CDF0` | int | LIGHTNING_RANGE |
| `LG_MNH` | 200 | `0xA3CDD4` | int | LIGHTNING_MIN_HEIGHT |
| `LG_MXH` | 250 | `0xA3CDE0` | int | LIGHTNING_MAX_HEIGHT |
| `LG_T` | 300 | `0xA3CDD8` | int ms | LIGHTNING_DEFAULT_TIME |
| `LG_LT` | 150 | `0xA3CDCC` | int ms | LIGHTNING_DEFAULT_LIGHT_TIME |
| `LG_ITV` | 100 | `0xA3CDEC` | int ms | LIGHTNING_DEFAULT_INTERVAL |
| `LG_V` | 0.6 | `0xA3CDE4` | float | LIGHTNING_VARIATE |
| `LG_G` | 2.0 | `0xA3CDC8` | float | LIGHTNING_GAMMA |
| `CL_SPD` | 0.01 | `0xA3CDF4` | float | dead (i39) |
| `CL_MND` | 100.0 | `0xA3CDD0` | float | dead |
| `CL_MXD` | 2000.0 | `0xA3CDE8` | float | dead |

Derived: `s` in [0.7, 1.3]; bolt lifetime 210..390 ms, gamma flash 105..195 ms, gap between bolts of a burst 70..130 ms.

**CONFIDENCE.** [C] (file read; section and key strings match the loader).

### 5.4 Bolt position scalar in `0x68BBB0`

**ANSWER.** The hidden scalar is `pose[7]` = the camera distance. `0x6140A0` copies the 10-float pose (`camera+0xA0`: `[0]` flag, `[1..3]` focus xyz, `[4]` h_dir, `[5]` v_dir, `[6]` roll, `[7]` dist, ...) to `[ebp-0x1E0]`; the first scale call takes `[ebp-0x1C4]` = `pose[7]` (`0x68BD3D`). Full position:
```
eye  = focus - fwd * dist                             // fwd = 0x60C220(view matrix), right = 0x60C180
pos  = eye + fwd * (float(LG_R) * s + float(LG_MND))
pos += (randInt(0,1) == 0 ? -1 : +1) * right * float(randInt(1, LG_R))
pos.z = float(LG_MXH - LG_MNH) * s + float(LG_MNH) + focus.z      // replaces the computed z; uses the focus z, not the eye z
```
With the shipped values: 2060..2540 units ahead of the eye, 1..800 units to either side, 235..265 units above the camera focus point.

**CONFIDENCE.** [C] (`dis 0x68BCF5..0x68BF3C`: `fild [LG_MND]; fild [LG_R]; fmul s; faddp`; `fild [LG_MNH]; fadd [ebp-0x1D4]` = `pose[3]`). The FACTS i30b position line becomes [C] with "camera" = eye and the z base = focus z.

**Go spec.** `internal/rendering/passes.go` has `LightningFlashMaterial` only. Add the bolt placement above and load the nine `{WEFFECTS}` keys in `GameplayConfig` (none is loaded today).

---

## 6. `HasAntiPortal`, CRITICAL banner, `del_item`

### 6.1 `HasAntiPortal` (`T+0x1E2`)

**ANSWER.** No reader exists. A linear disassembly of the whole image has exactly one byte access at displacement `0x1E2` off a register: the store `0x4A18D1` (`mov [ecx+0x1E2], al`) in the `.pro` loader `0x4A0160`. `AntiPortalPercentage` (`T+0x1E5`, i16) likewise has only its store `0x4A194F` (the other `0x1E5` hits are dword accesses of a UI object in `0x72DF50..0x7308C9`). Both keys are dead.

**CONFIDENCE.** [C] within the limits of a linear sweep (a computed-offset read cannot be excluded; type records are never block-copied to a save).

**Go spec.** Ignore both keys (`internal/resources/banks.go`), comment them as dead.

### 6.2 CRITICAL banner

**ANSWER.** The alpha and scale maths is the i39 1.7 formula set ([C] there, re-used unchanged). What was left:
- **Layers** (`dis`, the `push` before each `0x633500` call): every banner and glow sprite is drawn on layer **10**, except the plain `GLOW02` sprite of the `CA` variant, which is drawn on layer **2** at both of its sites (`0x461C53` fading in during phase 2, `0x461DAE` fading out during phase 3). `CKGLOW02` and `CFGLOW02` use layer 10. It is an original inconsistency, not a decompiler artefact.
- **Variants**: `obj+0x1A` -> sprite `CF`, glows `CFGLOW01..03`, atlas `obj+0x10`; `obj+0x1B` -> `CK`, `CKGLOW01..03`, atlas `obj+0x14`; `obj+0x19` -> `CA`, `GLOW01..03`, atlas `obj+0x0C`. The object is the global `0xA4F820`. Only `+0x19` is ever set: `0x462810` at `0x4628E2`, when the player has entered the whole displayed combo (`+0x1D == +0x25`): sound `CRITATT`, `+0x37 = 1`, `+0x18 = 0` (input strip off), `hero+0x1B4 = 1` (critical armed), start `+0x2F = clock`. The image contains no store of a non-zero value to `+0x1A` or `+0x1B` (register-relative stores in `0x45F000..0x463800` only clear them; no absolute reference to `0xA4F83A` / `0xA4F83B`), so the `CF` and `CK` variants are dead code.

**CONFIDENCE.** [C] layers; [C] "only CA is started" within a linear sweep.

**Go spec.** One banner: sprite `CA` with `GLOW01`, `GLOW02`, `GLOW03` from texture set `CRITICAL`, layer 10 for all sprites and layer 2 for `GLOW02`, trigger = combo completed (`CRITATT`), timeline and maths of i39 1.7 on the game clock. Do not port `CK` / `CF`. Go has no banner yet.

### 6.3 Console `del_item <name>` (`0x456B90`)

**ANSWER.**
```
for i = 1; i < itemCount (0x417AD0); i++:          // strict <: the last recno is never examined
    if item(i) is live (0x425D50 == 0) and equalFold(item+0x0C name, arg) (0x7C07B0):
        if item+0x86 (actor) != 0: 0x5EB590(actor)   // remove from the scene
        0x49F370(i)                                   // delete the item
```
Every item with that instance name is deleted, not only the first.

**CONFIDENCE.** [C].

**Go spec.** Console only (no Go console exists). The script built-ins `del_item` / `del_item_by_name` in `builtins_units.go:1640` are separate functions (`0x651E70`, `0x651EA0`) and are unaffected.

---

## 7. Doc 10 rows and the i35 PARTIAL rows

### 7.1 Q2.32: `,` and `.` outside RTS mode

**ANSWER.** No. Every call of the four key-test functions (`0x4CB5B0`, `0x4CB6D0`, `0x4CB820`, `0x599240`) with action id 0x32 or 0x33:

| Site | Context |
|---|---|
| `0x440B30:192,196` (`0x4CB6D0`) and `:265,269,304,308` (`0x599240`) | RTS controller (`this+0xF5 == 1`), rotate `0x447740` |
| `0x730150:121,123` (`0x4CB6D0`) | 2-D map page of the objective menu |
| `0x735930:128,129` (`0x4CB5B0`) | key-name lookup for a help text (no camera effect) |

The action controllers read other ids only: K `0x4343E0` ids 3, 4, 5, 8, 9, 0x0C..0x14, 0x30, 0x31; FPS `0x430480` ids 4..7, 0x0A, 0x0C..0x15, 0x30, 0x31; J `0x432D30` likewise. The yaw in the range-aim function `0x42BCD0` comes from its `a` argument, the movement-key angle built from those ids. FACTS line "Manual yaw (',' '.') 0x42BCD0" has a wrong key label (the -1 / -2 / -3 degree steps are right, the keys are the turn / strafe keys); the [S] line "',' '.' ... only RTS/map camera" is right and becomes [C].

**CONFIDENCE.** [C] for the constant-id sites. [S] residual: `0x430480:96` passes a variable id (`ctl+0x82`), which is the range toggle id in every writer read so far.

**Go.** `internal/input/camera.go:464` uses `ActRotateCW` / `ActRotateCCW` only in `updateRTS`. Matches; nothing to change.

### 7.2 Q3.29: `CreatePlace` and `RECRUIT.RES` keys

**ANSWER.** `CreatePlace` records live in `map\<scenario>\<level>.pla` (1220 records in the shipped data). The reader `0x55A090` is positional: it skips the key token and reads the value, comparing strings only where listed.

| Order | Key in the data | Reader |
|---|---|---|
| 1 | `MODEL_NAME` | line, 0xFF |
| 2 | `PLACE_NAME` | 0x40, last character stripped |
| 3 | `PLACE_SCALE` | case-insensitive: `VILLAGE` 1, `TOWN` 2, `CASTLE` 3, `UMBRELLA` 4, else 0 (data: 708 town, 334 umbrella, 154 castle, 24 village) |
| 4..6 | `X`, `Y`, `Z` | floats; x and y get the map origin `loader+0x44`, `loader+0x48` added |
| 7 | `HD` | float; multiplied by pi/180 (double `0x3F91DF46A2529D39`) only when the key token equals `HD`, otherwise taken as radians |
| 8..10 | `WIDTH`, `LENGTH`, `HEIGHT` | floats |
| 11 | entrance list | repeated `x, y, z` triples (origin added) until the token `ENTRANCE_END;` (no shipped record has an entrance point) |
| 12 | parking list | repeated `PARKING_X`, `PARKING_Y`, `PARKING_Z`, then a fourth key and value: degrees when the key is `PARKING_DIR`, else radians; until `PARKING_END;` (142 parking points shipped) |
| 13 | nation | key `NATION` -> value is the nation recno; `NATION_ID` -> nation by id (`0x4B67E0`) when non-zero; `Kingdom` (data: `KINGDOM`, case-insensitive) -> nation by name (`0x4B91A0`, then `0x4B67E0`); `UNKNOWN` or no match -> 0 |

`FACILITY_NAME` / `FACILITY_CLASS` (62 records) belong to the facility variant of the block, not to this reader.

`UNIT\RECRUIT.RES` record reader `0x4CA980` (text; record of 0xB4 bytes): `VERSION <n>`; `Code : <name>` -> `rec+0x02` char[32]; optional `Location <line>` -> `rec+0x2B` char[0x80] (default: a copy of the code name); optional `Level <int>` -> `rec+0xAC` (default -1); optional `Population <int>` -> `rec+0xB0` (default -1); `SellingRatio <float>` -> `rec+0x27`; then rows `<UNIT_TYPE> : <float> : <int>` stored as 10-byte entries `{i16 typeId (0x5270B0), f32, i32}` in the list at `rec+0x23` (shipped rows are `: 1 : 50`), until `End`. The optional keys must appear in that order.

**CONFIDENCE.** [C] for keys, order and conversions (`dis 0x55A162..0x55A67F` string pushes `0x9D8460` VILLAGE, `0x9D8458` TOWN, `0x9D8450` CASTLE, `0x9D8444` UMBRELLA, `0x9D4234` "HD", `0x9D8434`, `0x9D8424`, `0x9D8414`, `0x9D53C4` NATION, `0x9D8408` NATION_ID, `0x9D83FC` Kingdom; cross-checked on `S1L1.pla`). [S] for the meaning of the two row numbers of `RECRUIT.RES` (level and price per i36 3.5).

**Go.** `internal/resources/world_assets.go:316` reads the place block by key name through `internal/format/text/createblock.go`, which is equivalent for the shipped files. Differences: `HD` and `PARKING_DIR` must be converted from degrees; `PLACE_SCALE` compare is case-insensitive with 4 kinds; `KINGDOM:UNKNOWN` -> nation 0; `NATION` / `NATION_ID` alternatives are accepted by the original (unused by the data).

### 7.3 i35 PARTIAL rows

| i35 row | FACTS line (current wording) | Verdict | Evidence |
|---|---|---|---|
| 66 | "Graph: boot->14; 14->1 ..." | CONFIRMED | Complete list of mode requests. Setter `0x4D7E70`: `0x42CA90` -> 14; `0x6D6370` -> 1; `0x47B7C0` -> 3; `0x52F930:150` -> 1 (in-game input, world active: `0x41C780(0)` first), `:335` -> 12 (debug char 0x74: `0x41CC80(mission+1, 1, 0)`), `:396` -> 9 (debug load by file name `0x41DFE0`); `0x70A370:105` -> 12; `0x70ACB0:117` -> 15, `:459` -> 12; `0x6CE450:696,707` -> 15; `0x6B5900` -> 3; `0x75F180` -> 9; `0x75FA50` -> 9 (after `0x41C810`); `0x471620:131` -> 9 (script VM, after `0x41CC80` + `0x41C810`); `0x6E4A20` -> 3; `0x720CA0:64` -> 12; `0x6539A0` -> 12 (script built-in, `DAT_00A5027E = arg`, `DAT_00A5027F = 2`); `0x6B7D50:41` -> 12 (restart current mission); `0x6F3C90:135` -> 12; `0x755D80` -> 12 (`0x41CC80(mission+1, 1, 1)`). Direct `0x499540`: `0x4D6CE0` -> 0, `0x720CA0:91` -> 13, `0x751750:289` -> 12, loop `0x499960`. No other site exists. |
| 68 | "Deactivate 0x603EB0 ... Activate 0x603F20 ..." | CONFIRMED, one addition | Deactivate: `+0x0D = 1` (`0x5A1D80`, only when 0), `0x59B150(0)`, `0x586620(0)`, `0x49C080(0)`, `0x63C6D0(0)`, `0x5929F0`. Activate: `0x5A1DB0`, `vtbl+0x1C` (`0x603FD0`: when `0x5FF420() > 0` release `DAT_00A5CC58` and `DAT_00A56EF0`, reset `0x5FF4A0`, `0x60FD70` on `DAT_00A5242C` / `DAT_00A52430`), `0x592AE0`, `0x59B150(DAT_00A57FF2)`, `0x586620(DAT_00A57FF4)`, `0x49C080(1)`, `0x63C6D0(1)`, and new: `if DAT_00A4860C != 0: 0x596DB0(DAT_00A4860C)` (callee not opened). |
| 423 | "Other planes: slash trail ..." | CONFIRMED | Slash `0x687CC0`: texture `SLASH_02` unless a texture is passed, `+0x38 = 7`, `+0x40 = 2`, `flags |= 0x102`. Markers `0x42A050`: `0x635260(..., white, 0, 0.9, 0.9, 0.9, RS 3, combine 0x20021, 2)`. Decals `0x486720`: `0x635260(..., white, 0, 0, 0, 0, RS 0x0B, combine 1, 2)`, `plane+0x6C -> +0x20 = 0x100`, `0x5CDC70(4)`, `0x5D6E80(1)`. The slash "combine 1" is the only value not seen as a literal [S]. |
| 469 | "Main HUD (0x6F9B60 ...)" | CONFIRMED, addition | The HUD also calls `0x45FAE0` (combo strip + CRITICAL banner, section 6.2 and i39 1.7). The table itself was not contradicted. |
| 557 | "Wipe ... step (512+W)*dt/1500" | CONFIRMED | `0x6CA660`: step `uint((texW + W) * DAT_00A500BE) / 0x5DC`; state 7 until `clock - +0x36 > 0x2ED`; on expiry `+0x3E` toggles and the next state is 6 with offset `0xFFFF` or 8 with offset `W`; plain fade branch replaces dt >= 1000. |

**CONFIDENCE.** [C] for rows 66, 68, 557; [C] with one [S] term for 423; row 469 is an addition, not a re-read of the 41 sprite calls.

---

## 8. FACTS lines to add / correct

Add:
- i40: type-2 bodies have no leader preamble; head: "E"@150 -> ATTACK else ACTIVE + "E"@200 and rand(50)==0 -> ATTACK; circling block targets a=search(range1, fromLeader 1) while the class 5/6 test uses n=search(range1/2); search 0x6517C0 has 7 args (u, filter, range, fromLeader, place, ang1, ang2); range2 search uses ang1=135 when the unit has no "T" target | 0x536390,0x536A40,0x5370D0,0x5377B0,0x538730 | C | i40#1.1
- i40: type-2 task 1 0x536A40: attack TURN prio 3; idle tail e2@range2 approach 60/60 team 0, T within range3 approach team 1, else mode IDLE + APPROACH_PLACE(14) prio 0 team 1 p1 30000; task 6 0x5370D0: filter "EP" place=p1 in every search, 0x6547E0(place,0) on attack, TURN prio 4, e2 approach team 1, T approach needs 0x653F30(place,T), tail APPROACH_PLACE(place) | 0x536A40,0x5370D0 | C | i40#1.1
- i40: type-2 FOLLOW_UNIT 0x5377B0: planar d > 0x6592C0()+200 -> FOLLOW_UNIT(16) prio 0 team 1 (f, p2 default 180, r) 5000 + clear target; else head; idle: circling, then only if the followed unit has a "T" target: e2@range2 (fromLeader 0, ang1 135 without T) approach 70/70 team 1, T within range3 approach 70/70 team 1; mode IDLE | 0x5377B0 | C | i40#1.1
- i40: type-2 task 19 0x538730: attack only with an enemy (TURN prio 3); idle: circling, then MOVE_TO_TARGET(7) prio 0 (p1,p2,p3) 30000, end task when 0x65B800 < 201, mode IDLE; tasks 13 0x537F90 / 17 0x538140 = type-1 bodies (200 / >149, approach 100/100 and 100/50 prio 1, TURN prio 4) with attackLG; task 17 has no item-class test | 0x538730,0x537F90,0x538140 | C | i40#1.1
- i40: attackLG 0x538340 (type 2): r=rand(100); r<60 && canDown && downedNear -> DOWN_ATTACK prio 2 1500; r<atkChance: reseed +0x2DF, k=rand(14): 0-2 "A" n1, 3-4 "AA" n2, 5 "AAA" n3, 6-12 "AAB" n4 (COMBO prio 2 (id,0,n,0) 1500, then 90%: SHIFT 3 prio 1 1500), 13 ENERGY_ATTACK prio 2 1500 if 0x652C10; else r>=90: SHIFT rand(3)+1 prio 2 1500 | 0x538340 | C | i40#1.1
- i40: reach test 0x49A010: reach = animGroup+0x30 + weapon itemType+0x32 (slot +0x1BF overrides +0x1BD); needs shown, hostile, footprint 0x41C5E0 with margin reach, |dz| <= reach; mode 0: bearing 0x5059B0 inside [min,max] of animGroup +0x40/+0x44 inclusive; mode 1: rays of length reach at heading, heading+a1, heading+a2 and, for |a| > 90, heading +- pi/2, each tested against the four edges of the T+0x24 x T+0x26 rectangle (0x444A20) | 0x49A010,0x444A20 | C | i40#1.2
- i40: garrison spawner cadence: 0x467590 = slot 4 of place vtable 0x9D0780, called for every live place by 0x46D4A0 once per world update (0x4E5FC0 at 0x4E60C7, after facility tick 0x4C55D0, before territory ping 0x4E4BB0 and the script VM); one unit per place per frame, no timer | 0x46D4A0,0x467590 | C | i40#2
- i40: unit anim object (+0x2F5) play 0x5ABE30(set, clip, start, loop, blend, dur): +0x44 clip, +0x48 sub, +0x4C start ms, +0x50 LOOP flag, +0x7C/+0x80 blend; remainder 0x5045F0 = dur - ((clock-start) mod dur when looping), 0 when elapsed >= dur | 0x5ABE30,0x5045F0 | C | i40#3.1
- i40: clip starter 0x4FF9F0 loop flag by action id: loop for 1,4,7 (start + rand(5)*200 ms, not the main character), 9,0xA-0xD,0x10, 0x43-0x46, 0x54-0x57, 0x59,0x5A, 0x68-0x6A; every other action incl. 0x40/0x41/0x42 KNOCKDN, 0x29, 0x4E non-looping; unit+0x223 mirrors the flag; blend off for 9..0x10, 0x4F-0x52, 0x60 and after previous action 0x3A/0x4F-0x52/0x65 | 0x4FF9F0 | C | i40#3.1
- i40: mounted links: rider+0x1E2 mount recno, horse+0x1E6 rider recno, rider+0x1EA mounted; 0x4FF870 rotates the mount body before the rider's (refusal blocks the rider); horse tick 0x5174E0: horse body heading = rider+0x1A, horse+0x1E = same in degrees; if the horse cannot rotate the rider's +0x1A/+0x1E are reset to the horse's | 0x5174E0,0x4FF870 | C | i40#3.2
- i40: nation +0x10 = member counter written only by set-nation 0x509250 (old -1, new +1, with strength +0x1389 -+ maxHP*typeWeight); death 0x7C6240 and delete 0x461F10 do not decrement it; only reader debrief 0x72A620 (kills*100/sum over hostile nations) | 0x509250,0x72A620 | C (completeness S) | i40#4
- i40: throw-item gaps: +0x24 i16 finished flag (0x4E6FB0 after cleanup 0x4551F0; loop 0x4913C0 deletes), +0x26 i32 hit target recno (0 = flying; not a pointer), +0x6A i16 impact-posted flag (0x4FCC00), +0x56..+0x65 unused; loop removal rules: planar travel > DL, or no hit and (body at rest or clock > launch + TL) | 0x4913C0,0x4E6FB0,0x4FCC00 | C (unused S) | i40#5.1
- i40: news record: name is char[21] at +0x2C..+0x40 (0x58F050 writes the terminator), +0x20..+0x2B never written (always 0) | 0x4B9A90,0x58F050 | C | i40#5.2
- i40: {WEFFECTS} / {CLOUDSYS} are GAMEPLAY.RES sections: LG_MND 1500, LG_R 800, LG_MNH 200, LG_MXH 250, LG_T 300, LG_LT 150, LG_ITV 100, LG_V 0.6, LG_G 2.0; CL_SPD 0.01, CL_MND 100.0, CL_MXD 2000.0 | 0x547140 | C data | i40#5.3
- i40: bolt position 0x68BBB0: eye = focus - fwd*pose[7] (dist); pos = eye + fwd*(LG_R*s+LG_MND) +- right*randInt(1,LG_R) (sign by randInt(0,1)); z = focus.z + LG_MNH + (LG_MXH-LG_MNH)*s | 0x68BBB0 | C | i40#5.4
- i40: HasAntiPortal (T+0x1E2) and AntiPortalPercentage (T+0x1E5) have no reader in the image (only the loader stores 0x4A18D1, 0x4A194F) | 0x4A0160 | C (linear sweep) | i40#6.1
- i40: CRITICAL banner: all sprites layer 10 except GLOW02 of variant CA (layer 2 at 0x461C53, 0x461DAE); variants CA/GLOW0n (+0x19, atlas +0x0C), CK/CKGLOW0n (+0x1B, +0x14), CF/CFGLOW0n (+0x1A, +0x10) on object 0xA4F820; only +0x19 is ever set (0x462810 on combo completion: CRITATT, hero+0x1B4=1, +0x2F=clock); CK and CF are dead | 0x45FAE0,0x462810 | C | i40#6.2
- i40: console del_item 0x456B90: for recno 1..count-1 (last skipped), live item with name +0x0C equal (case-insensitive) -> 0x5EB590(actor) and 0x49F370(recno); deletes all matches | 0x456B90 | C | i40#6.3
- i40: key ids 0x32/0x33 are read only by the RTS controller 0x440B30, the 2-D map page 0x730150 and the key-name lookup 0x735930 | 0x440B30,0x730150 | C | i40#7.1
- i40: CreatePlace (.pla, 0x55A090) is positional: MODEL_NAME, PLACE_NAME, PLACE_SCALE (VILLAGE 1, TOWN 2, CASTLE 3, UMBRELLA 4, case-insensitive), X, Y (+ map origin), Z, HD (degrees when the key is HD), WIDTH, LENGTH, HEIGHT, entrance xyz triples until ENTRANCE_END;, parking x,y,z + PARKING_DIR (degrees) until PARKING_END;, then NATION recno | NATION_ID id | KINGDOM name | 0x55A090 | C | i40#7.2
- i40: RECRUIT.RES record 0x4CA980 (0xB4): Code +0x02 char[32], optional Location +0x2B (default code), Level +0xAC (default -1), Population +0xB0 (default -1), SellingRatio +0x27 float, rows {i16 type, f32, i32} at +0x23 until End | 0x4CA980 | C (row meaning S) | i40#7.2
- i40: mode requests, complete: 0x42CA90->14, 0x6D6370->1, 0x47B7C0->3, 0x52F930->1/12/9, 0x70A370->12, 0x70ACB0->15/12, 0x6CE450->15, 0x6B5900->3, 0x75F180->9, 0x75FA50->9, 0x471620->9, 0x6E4A20->3, 0x720CA0->12 and direct 13, 0x6539A0->12, 0x6B7D50->12, 0x6F3C90->12, 0x755D80->12, 0x751750 direct 12, 0x4D6CE0 direct 0 | 0x4D7E70,0x499540 | C | i40#7.3
- i40: activate 0x603F20 also calls 0x596DB0(DAT_00A4860C) when DAT_00A4860C != 0 | 0x603F20 | C (callee U) | i40#7.3

Correct:
- "i34: model anim+0x50 is the cross-fade duration ... not a loop flag ... KNOCKDN looping not settled | C (looping S)": replace with "0x5C80D0 / 0x5C8360 / 0x5C9350 / 0x5C7FF0 act on the morph-target object (+0x48 start, +0x4C end, +0x50 duration); the unit anim object +0x50 is the loop flag; KNOCKDN is non-looping [C] | i40#3.1".
- "Directly controlled hero ... if anim+0x50 (cross-fade duration, corrected by i34#2.4: not a loop flag) != 0 return": restore "anim+0x50 (loop flag, i40#3.1)".
- "Open i1: KNOCKDN non-looping assumption (still S ...)" (both copies): drop the KNOCKDN clause.
- "i34: mounted TURN_ANG ... C (horse follow S)": horse follow is C, see i40#3.2.
- "i31: garrison spawner 0x467590 ... C (cadence S)": plain C, cadence i40#2.
- "i30a: reach test 0x49A010 ... S": C, superseded by the i40 line.
- "i37: debrief inputs ... C (S dead units)": C; dead units stay counted (i40#4).
- "i39: throw-item record 0x6C ... +0x26 ptr": `+0x26` is the hit target recno; add `+0x24`, `+0x6A`.
- "i30b: STD.SET WEFFECTS (0x547140) ... bolt position formula S": the source file is GAMEPLAY.RES; position C with eye = focus - fwd*dist and z based on the focus z (i40#5.3, #5.4).
- "i33: item .pro flags ... HasAntiPortal +0x1E2 ... AntiPortalPercentage +0x1E5 (no reader) ... C (consumers S)": HasAntiPortal has no reader either.
- "i33: debug prompt ... del_item": executor read (i40#6.3).
- "Manual yaw (',' '.') 0x42BCD0 via 0x42A810 ...": remove "(',' '.')"; the yaw is driven by the movement-key angle. "',' '.' (ids 0x32/0x33 ...) NOT read by action-mode controllers ... | S": C.
- "Deactivate 0x603EB0 ... Activate 0x603F20 ...": add the `0x596DB0` call.
- Doc 10: Q2.32 and Q3.29 resolved; Q2.35 loses KNOCKDN looping and horse heading; Q4.38 loses the reach test, the six type-2 bodies and the `0x467590` cadence; Q3.30 loses the throw-item and news gaps; Q5.10 loses the lightning scalar, the `LG_*` values and the banner glow layer; Q4.39 loses nation `+0x10`.

---

## 9. Still unsettled

- `0x6547A0`, `0x6547E0`, `0x653F30` (place helpers used by DEFEND_PLACE) and `0x664C60` (segment intersection helper of the reach test): called, not opened.
- Hidden `__ftol` target of the barrack order `0x4BB950`, relation status 4, `0x432B90`, `0x594360`, wall `+0xE4`, `0x46CA50`, item classes SWITCH (13) and PATH (14): not in this task's list, untouched.
- Nation `+0x10`: completeness of the writer search is [S]; a save loaded through `0x47DE30` / `0x4797A0` calls the setter per unit, so whether the stored counter is first reset was not traced (it decides whether a loaded game double counts).
- Throw-item `+0x56..+0x65` "unused" and every "dead" claim of section 6 rest on a linear disassembly and on the decompiled functions; no sample save holds a live throw-item or news record.
- `RECRUIT.RES` row numbers (`: 1 : 50`): which is level and which is price is taken from i36, not re-derived.
- `0x596DB0(DAT_00A4860C)` on window activation: purpose unknown.
- `0x430480:96` variable key id (`ctl+0x82`): assumed to be the range toggle.
- Horse steady speeds (4.53 / 6.23 m/s) still need a runtime capture; scheme 3 target angle, `unit+0x2D7`, `0x42D690` were not part of this pass.
- i35 row 423: the slash trail "combine 1" value was not seen as a literal.
