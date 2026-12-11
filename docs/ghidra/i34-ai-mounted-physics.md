# i34: AI, mounted and physics leftovers (REMAINING.md B0, B4, B6, B7, B12 parts; doc 10 Q2.31-Q2.34, Q4.16, Q4.35)

Source: text dump (`dq.py`), raw disassembly (`dis.sh`), static data read from the exe, shipped `unit/unit.res`, `item/**/*.pro`, `map/**/*.pfd` and `SCRIPT/scenario` (read-only). Confidence: [C] read from code with constants resolved, [S] strongly supported, [H] inferred, [?] unknown.

Conventions used below: `ORDER(u, id, prio, team, p1, p2, p3, p4, timeoutMs)` = `0x661340`; `search(u, filter, range, fromLeader, place, ang1, ang2)` = `0x6517C0` (settled, FACTS 365/366); `search2` = `0x6519D0` (items); `range(u,k)` = `0x65B280`; `mode` = `0x6515D0`; `is_attack` = `0x651590`; `is_idle` = `0x651550`; `blocked` = `0x5130A0`; `angU`/`angI` = `0x652EE0`/`0x653000` (bearing to unit / item, last argument 2500); `TURN(prio, a)` = `ORDER(u,10,prio,0,a,0,0,0,2500)`.

## 0. Surprises (read first)

1. The capped horse servo does **not** drive toward the cap. While `speed < cap` it re-aims the velocity along the move direction and adds a constant acceleration (40 or 55 m/s^2); ground friction then limits the speed to `accel / (0.9 * 9.81)` = **4.53 m/s walking and 6.23 m/s galloping** on flat ground. The caps 5.0 and 10.0 are never reached on flat ground (section 2.1).
2. LARGE_WEAPON_PUSH second branch is the reverse of the Go port: a seated crew member is **dismissed when it drifts farther than REACH_DT from its slot**; inside REACH_DT nothing happens unless the engine is dead or gone (section 1.4).
3. The collision shape is not in the model file. It is the `CollisionType` block of `unit.res` / `.pro` (`Cylinder`, `Box3d`, `Sphere`, `None`), copied to model `+0xB8`. `unit type +0x1C3` is the collision kind, not a "default model state" (section 3.6).
4. Melee auto-target is off while mounted (`ctl+0xC4` is the mounted flag), so the `0x49` trigger is dead; when it fires it **snaps** the hero heading to the target if the target is within 150 units (section 4).
5. Archer handlers differ in several places the Go port merges: the idle re-search is centred on the leader, DEFEND_PLACE uses filter `"EP"`, task 8 shoots unit and structure in one think, type 7 RTS_ATTACK_ITEM shoots without a chance roll, type 7 has no leader preamble (section 1.1).
6. `anim+0x50`, labelled "loop flag" in FACTS 328, is the blend duration of the running cross-fade, not a loop flag (section 2.4). (corrected by i40#3.1: this was wrong. The functions named in 2.4 act on the morph-target object, a different class; the unit anim object `+0x50` is the loop flag, as i1 said.)
7. The wall slide first slides along the blocking edge with speed `|v| * |cos|`; the rotating fan (already documented) is only the fallback (section 3.1).

## 1. AI

### 1.1 Archer task handlers (types 6 and 7)

**ANSWER.** All ten handlers were read in full. Common pieces: `e`-searches use `ang2 = 0x41` (65 degrees elevation limit, `0x505B50`), `shoot(mode, t)` = `0x541270` (type 6) / `0x5432A0` (type 7): `if rand(10) < atkChance(): +0x2DF = reseed; ORDER(u,2,2,0,mode,t,0,0,1500)`. `SS` = structure search, run only by `ENGLISH_EX_ARCHER` (type 6) / `ENGLISH_EX_ARCHER_CAPTAIN` (type 7): `s = search2("EGC", range2, 0)`, then `search2("EK", range2, 0)` when 0. `APPR(t, team)` = `ORDER(u,12,1,team,t, range2-400, 400, 0, 30000)`.

Engage `0x540070` (type 6, tasks 0/1/9/18/other, and 10 when the unit has a leader):
```
t = search("T",0,0,0,0,0)
if leader(u) > 0:
    if search("L",1000,0,0,0,0) == 0: ORDER(u,15,2,1,0,0,0,0,10000); set_target(0); return
    if t == 0: ORDER(u,15,-2,1,0,0,0,0,10000)
e  = search("E", range2, 0,0,0,65);  nr = search("E", range1, 0,0,0,65);  s = SS
if nr != 0: ORDER(u,12,1,0,nr, range1, 400, 0, 30000); return
if e || s: mode ATTACK;  if !e && !s: mode ACTIVE
if is_attack:
    if e: if !blocked(e): TURN(3, angU(e)); shoot(1,e); return
          mode ACTIVE
    if s: TURN(3, angI(s)); shoot(2,s); return
if is_idle:
    if task_para(1) == 0:
        e2 = search("E", range2, fromLeader=1, 0,0,65)
        if e2 > 0: APPR(e2, 0); return
        if t != 0 && dist(u,t) <= range3: APPR(t, 1); return
    mode IDLE
```
Type 7 engage `0x541600` is the same with **no leader block** at all.

| Task | Type 6 | Type 7 | Body |
|---|---|---|---|
| 1 ATTACK_PLACE | `0x540070` | `0x5420A0` | type 7: `p = task_para(1)`; searches pass `place = p` (no effect with filter `"E"`); no leader block; idle: `e2 = search("E", range2, 0,0,0,65)`; `e2 > 0` -> `APPR(e2,0)`; else `t` within `range3` -> `APPR(t,1)`, return; else `ORDER(u,14,0,1,p,0,0,0,30000)` (APPROACH_PLACE prio 0, team); the mode is not set to IDLE |
| 6 DEFEND_PLACE | `0x540640` | `0x541B10` | `p = task_para(1)`; `0x6547A0(p)` result unused; leader block reduced to `if leader > 0 && t == 0: ORDER(u,15,-2,1,..,10000)` (type 6 only; the `"L"` search runs but its result is discarded; type 7 has none); `e`, `nr` use filter **`"EP"`** with `place = p`; `SS` as engage; on `is_attack`: `0x6547E0(p, 0)` (place `+0x1D2 = 0.0`) before the shots; idle (no `task_para` test): `e2 = search("EP", range2, 1, p, 0, 65)`; `e2 > 0` -> `APPR(e2,0)`; else if `t != 0 && 0x653F30(p, t)` (target inside the place) `&& dist <= range3` -> `APPR(t,1)`, return; else mode IDLE; type 7 then adds `ORDER(u,14,0,1,p,0,0,0,30000)` when `e2 == 0` |
| 8 TOWER_ATTACK | `0x540C10` | `0x5425D0` | behaviour `NEAREST_ARCHER` (`+0x16B = 4`); `r = task_para(1)`; `e = search("E", r, 0,0,0,65)` (0 means 1600); structure search type 6: `SS` with `range2`; type 7: `search2("EGC", r, 0)` then `search2("EK", r, 0)`; modes as engage; on `is_attack`: `if e && !blocked(e): TURN(3); shoot(1,e)` **and then** `if s: TURN(3); shoot(2,s)`; no return between them, no ACTIVE on a blocked shot, no approach, no idle branch |
| 10 FOLLOW_UNIT | `0x542820` when no leader | `0x542820` | `p1 = task_para(1)`, `p2 = task_para(2)` (0 -> 180); `d = trunc(sqrt(dx^2+dy^2))` to `p1` (0 when gone); `R = 0x6592C0(p1)`; `d > R + 150` -> `ORDER(u,16,-1,0,p1,p2,R,0,5000); set_target(0); return`; else the engage body with the string `ENGLISH_EX_ARCHER_CAPTAIN`, shots by `0x5432A0`, and the DEFEND-style idle without place: `e2 = search("E", range2, 1,0,0,65)`; `> 0` -> `APPR(e2,0)`; else `t` within `range3` -> `APPR(t,1)`; else IDLE |
| 13 RTS_ATTACK_UNIT | `0x540E80` | `0x542E60` | `t = task_para(1)`; in hit action (`0x6512D0`) or `t` invalid or dead -> `end_task`; `dist >= range2` -> `APPR(t,0)`; else mode ATTACK; `is_attack`: `!blocked(t)` -> `TURN(4, angU(t)); shoot(1,t)` else mode ACTIVE; then `is_idle` -> `APPR(t,0)` |
| 17 RTS_ATTACK_ITEM | `0x5410B0` | `0x543090` | `i = task_para(1)`; hit action -> `end_task`; `d = 0x653060(u,i)` (3-D distance to item `+0x56`, truncated); `d >= range2` -> `ORDER(u,13,1,0,i, range2-400, 400, 0, 30000)`; else mode ATTACK; `is_attack`: item class `+0x4E != 10` (`0x65B6A0`) -> `end_task; return`; type 6: `shoot(2,i)` (no TURN); **type 7: `TURN(4, angI(i)); ORDER(u,2,3,0,2,i,0,0,1500)` (no roll, no reseed)**; then `is_idle` -> the same APPROACH_ITEM order |
| 19 internal | `0x541300` | `0x543330` | `e`, `nr` as engage (no leader block, no `SS`; the structure shot in `0x543330` is dead code); `nr` -> approach as engage; `e` -> ATTACK else ACTIVE; `is_attack && e`: `!blocked` -> `TURN(3); shoot(1,e); return`, else ACTIVE; `is_idle`: `ORDER(u,7,0,0,p1,p2,p3,0,30000)`; `0x65B800(u,p1,p2,p3) < 201` (3-D distance, truncated) -> `end_task`; mode IDLE |

`0x6592C0(unit)`: 0 for unit 0 or gone; 200 when the unit has no team (`+0x33 == 0`); else `200 + 100*k`, `k = 0` unless team `+0x37 == 1`, then by team size byte `+2`: `<2` 1, `<5` 2, `<10` 3, `<17` 4, `<26` 5, else 0.

`range(u,k)` by class `+2` (k = 1, 2, 3, 4): 1: 800/1600/2500; 2: 600/1200/2500; 3: 600/800/2500; 4: 1000/2000/2500; 5: 250/1200/1600; 6: 250/1400/1800; 8: 400/1600/1600/3200; other 0.

**CONFIDENCE.** [C] (every argument above was read from the push order; `0x6547A0` result unused [C], its meaning [?]).

**EVIDENCE.** Decompiles of the twelve functions; `0x9D7DCC` = `"EP"`, `0x9D7E00` = `"EGC"`, `0x9D7DFC` = `"EK"`, `0x9D4CBC` = `"ENGLISH_EX_ARCHER_CAPTAIN"` (pushed at `0x542A0D`); dis `0x542820..0x542958` (follow preamble: `add eax,0x96`, `jle`); dis `0x5434EA` (dead item shot in `0x543330`).

**Go spec and divergences** (`internal/ai/archer.go`, `dispatch.go`):
- `meleeFamily` routes every archer task except 11/12/13/14/17 to `engageArcher`, and 13/17 to the generic `rtsAttack` (melee distances 200/149, `Attack`). Needed: one function per row of the table.
- `engageArcher` applies the leader block to type 7 (original: none) and drops `fromLeader = 1` in the idle re-search. `World.Search` has no `fromLeader`, `place`, `ang1`, `ang2` arguments; archers need `ang2 = 65`.
- In `engageArcher` the `t`-approach is tried even when `task_para(1) != 0`; the original nests it under `task_para(1) == 0`.
- Type 6 RTS_ATTACK_ITEM never turns; type 7 turns with prio 4 and always shoots with prio 3.

### 1.2 Siege sub-handlers (types 8, 9, 10, 14)

**ANSWER.** Dispatchers `0x533170` (cannon), `0x533920` (trebuchet): behaviour WEAKEST; return when dead **or in a hit action**; `m = has_slot("M")`, `f = has_slot("F")` tested as `!= 0` (so `-1` counts as crewed); both 0 -> clear queue; task 7 -> return.

| | Cannon type 8 | Trebuchet type 14 |
|---|---|---|
| `m`, task 12 | `0x545EA0` | `0x545EA0` |
| `m`, task 19 | `0x543C10` | `0x545EA0` |
| `m`, task 14 | `0x546050` | `0x546050` |
| `f`, task 0 / 11 | `0x543800` | `0x543FD0` |
| `f`, task 1 | `0x543800` | `0x545B80` |
| `f`, task 13 | `0x5442D0` | `0x544500` |
| `f`, task 17 | `0x544690` | `0x544AA0` |

Cannon:
- `0x543800`: `t = search("T")` (unused); `if leader > 0 && search("L",1000) == 0: ORDER(u,15,2,1,..,10000); set_target(0); return` (there is **no** prio -2 order); `R = 1600`, or 2500 when `u+0x309 != 0` and `0x6AF310(item+0x5C)+4 == 0xB`; needs `f`; `tgt = search("S",R,0,0,0,65)`, else `search("E",R,0,0,0,65)`; `ec = search2("EC",3000,0)`; either -> ATTACK else ACTIVE; `is_attack`: `ec` -> `TURN(3, angI(ec)); ORDER(u,2,2,0,2,ec,0,0,1500); return`; `tgt`: `!blocked` -> `TURN(3, angU); fire(1,tgt); return`, else ACTIVE; `is_idle`: `task_para(1) == 0 && (c = search2("EC",4000,0)) > 0` -> `ORDER(u,13,1,0,c,800,400,0,30000)` else IDLE. `fire` = `0x544C40`: `rand(10) < 4` -> `ORDER(u,2,2,0,mode,t,0,0,1500)`.
- `0x543C10` (task 19): the same without the leader block; idle: `ORDER(u,7,0,0,p1,p2,p3,0,30000)`; 3-D distance `< 201` -> `end_task`; IDLE.
- `0x5442D0` (task 13): end on hit action / invalid / dead target; `dist >= range2 (1600)` -> `ORDER(u,12,1,0,t, range2-2000, 2000, 0, 30000)` (so p2 = **-400**); else ATTACK; `is_attack`: `!blocked` -> `TURN(4); return fire(1,t)`, else ACTIVE; `is_idle` -> the same approach.
- `0x544690` (task 17): end on hit action or invalid item; `hp = 999`; class 1 -> `+0xC2`, class 4 -> `+0xC6`; `hp < 1` -> end; `k = trunc(short(itemType+0x24) / 2.0)` (`0x9CF794`); `d = 0x653060`; `d >= range2` -> `ORDER(u,13,1,0,i, range2 + k, 400, 0, 30000); return`; else ATTACK; `is_attack`: class not in {10, 1, 4} -> `end_task; return`; `a = angI(u,i)`; `diff = round((a - headingDeg) mod 360)` (`0x590A20` rounds half away from zero); `diff <= 1 || diff >= 359` -> `ORDER(u,2,3,0,2,i,0,0,1500)` else `ORDER(u,10,3,0,a,0,0,0,2500)`; `is_idle` -> the same APPROACH_ITEM.

Trebuchet:
- `0x543FD0`: the `"L"` search runs but nothing follows; `R = 1600` fixed; `tgt = search("S",1600,0,0,0,65)` else `search("E",1600,0,0,**90**,65)` (heading limit 90 degrees); `ec = search2("EC",**3200**,0)`; `is_attack`: `ec` -> `ORDER(u,2,2,0,2,ec,0,0,5000); return` (**no TURN**); `tgt && !blocked` -> `0x545D00(1,tgt)` = `ORDER(u,2,2,0,1,tgt,0,0,5000)` (no TURN, no roll); blocked -> ACTIVE; idle as the cannon.
- `0x545B80` (task 1): `p = task_para(1)`; `e = search("EP",0x4000,0,p,0,65)`; ATTACK / ACTIVE; `is_attack && e` -> `TURN(3, angU(e)); 0x545D00(1,e)`; not attacking and `is_idle` -> IDLE.
- `0x544500` (task 13): end as the cannon; `dist >= 3*range4 (9600)` -> return (no approach); ATTACK; `!blocked` -> `TURN(4); 0x545D00(1,t)` else ACTIVE.
- `0x544AA0` (task 17): hit action -> end; `d < 3*range4`: ATTACK; `is_attack`: class not in {10,1,4} -> end, else `TURN(4, angI); ORDER(u,2,3,0,2,i,0,0,1500)`; no HP test, no approach.

Autobow `0x544CB0`: after a failed aim test (`|0x652F80| >= 10`) it writes `u+0x2D7 (short) = 0`.

Battering ram `0x533440`: returns when action is `0x2A` (`0x653C60`) or in a hit action; `m == 0 && f == 0` -> clear queue; task 12/19 -> `0x545EA0` if `m`; task 17 && `f` -> `0x5450B0`; task 101 -> `0x544E50`.
- `0x5450B0`: item invalid -> end; mode IDLE; class 1: gate state `+0xD1 != 0` (open, `0x6524A0`) -> return; `hp = +0xC2`, `lim = 300`; class 4: `hp = +0xC6`, `lim = 400`; else `hp = 999`, `lim = 0`; `hp < 1` -> end; `d = 0x653060 < lim`: if `m == 0`: `a = 0x65F0F0(u,i)`, return when `a < -30 || a > 30`; else `TURN(4, angI)`; mode ATTACK; `0x545380`. Else if `m`: mode ACTIVE; `ORDER(u,13,1,0,i,100,100,0,30000)`.
- `0x544E50` (task 101): `g = task_para(3)`; mode IDLE; `g` not a gate or gate open -> mode ACTIVE, `ORDER(u,9,1,0,task_para(1),task_para(2),0,0,30000)`, return; `d >= 300`: needs `m`, then the same MOVE_ON_TRACK order; else facing test as above (`m == 0`: within +-30, else `TURN(4)`), mode ATTACK, `0x545380`.
- `0x545380`: `f != 0 && rand(10) < 5` -> `ORDER(u,1,2,0,comboId("A",1),0,0,0,1500)`.

**CONFIDENCE.** [C].

**EVIDENCE.** dis `0x5446xx..0x544997` (`fdiv [0x9CF794]` = 2.0; `cmp 1` / `cmp 0x167`); thunks `0x404C23 -> 0x65B6A0` (class 10), `0x40A439 -> 0x65B700` (class 1), `0x4053FD -> 0x65B760` (class 4); `0x9D7E30` = `"EC"`, `0x9D7E34` = `"S"`, `0x9D7DD4` = `"A"`.

**Go divergences** (`internal/ai/siege.go`): `engageSiege` uses `leaderPreamble` (adds the prio -2 order, absent here) and is shared with the trebuchet (which has no follow order, no TURN, fixed 1600 / 3200 and `ang1 = 90`); the trebuchet `fire` must not roll; cannon task 19, tasks 13/17, trebuchet task 1 and ram tasks 17/101 are TODO stubs; `HasSlot != 1` should be `== 0`; the dispatchers miss the hit-action gate; the autobow `+0x2D7 = 0` write is missing; the cannon unit shot goes through `Attack` (check that it resolves to `fire` with 40 percent).

### 1.3 Citizen flee operand order (i30e R3)

**ANSWER [C], unchanged.** `ang = atan((self.y - enemy.y) / (self.x - enemy.x))`, `p3 = rand(400) - 400` drawn first (then `-100`), `r = rand(400)`, `p1 = trunc(sin(ang)*r)`, `p2 = trunc(cos(ang)*r)`. `internal/ai/civil.go citizenIdle` matches, including the draw order. One nit: the original subtracts in x87 precision; use `float64(uy) - float64(ey)` (the Go code subtracts in float32 first). `self.x == enemy.x` gives `atan(+-inf)`; `0/0` gives NaN and `ftol` then returns `0x80000000` (Go `int(NaN)` is undefined).

### 1.4 LARGE_WEAPON_PUSH (`0x535020`), slot geometry, `DAT_A3CC28`, `DAT_A3CC90`

**ANSWER.**
- `DAT_00A3CC28` = `REACH_DT` = 15 (int). `DAT_00A3CC90` = `BLOCKPER` = 50 (int): `0x512070` returns `trunc(BLOCKPER * mult[difficulty])` with floats `0xA391A4`, `0xA39188`, `0xA391A0`, `0xA39198` for difficulty 0..3 (loaded by `0x472EE0`), else the raw value. Unrelated to siege. [C]
- Slot world position (`0x657110` x, `0x657240` y, `0x657370` z): `M` = engine model matrix (`0x60EF80` of `engine+0x2F5 -> +0x8C`) when `engine+0x2F5 != 0`, else `RotZ(engine+0x1A) * Translate(engine+0x0E)`; `out_k = trunc(off.x*M[0][k] + off.y*M[1][k] + off.z*M[2][k] + M[3][k])`, `off` = type `+0x1B1 + i*12`. [C]
- First branch (`0x656AF0(u) < 1` and `short engine+0x38C == 1`): preferred kind `task_para(2) == 0 ? M : F`; `slot = u+0x380`, or `pickSlot` when `-1` (result cached, also when negative). If negative and the cache was `-1`: pick the other kind and write `task_para(2)` (`u+0x2AE` = 1 when falling back to F, 0 when falling back to M; `u+0x2B0 = 0`). `slot >= 0`: `ORDER(u,7,10,0,x,y,z,0,10000)` then `0x657670(u, engine, kind, REACH_DT)`. [C]
- Attach `0x657670`: needs the unit in an idle action (`0x508AB0`: 1-6, 8, 0x43, 0x59, 0x5A). For every slot of the kind with `occupant < 1` (reservations are not tested): float slot position (not truncated); `(u.y-s.y)^2 + (u.x-s.x)^2 <= float(REACH_DT^2)`; then `want = engineHeading + slotAng*deg2rad`; if `|unitHeading - want|` (shorter way) `> 2.0` degrees: `u+0x1E = engineHeadingDeg + slotAng` (heading snap) and continue; else occupy: `engine+0x378[i] = u`, `engine+0x37C[i] = 0`, `u+0x384 = engine`, `u+0x388 = i`, heading snap as above, equip the slot item (`type+0x1BD[i]` -> `0x49EA90` -> `0x50A480(item,2,0,0)`), unit state `u+0x21D` by engine BodyShape `+0x118`: 4 -> 5, 5 -> 6, 6 -> 8, 8 -> 9, 9 -> 7, 10 -> slot 0/1/2 -> 10/11/12, 0xB -> M: 13, F: 15 when the slot local Y `< 0` else 14; restart the current action (`0x501190(action,0,1)`); return 1. So the attach takes two thinks: snap, then occupy. [C]
- Second branch (`0x656AF0(u) >= 1`, already seated): `d = 0x65DDB0(u)` = planar distance from the unit to its slot world position (`-1.0` when the engine is gone or the slot index is out of range).
  - `d <= REACH_DT`: only when the engine is invalid or dead: `u+0x384 = 0`, `u+0x388 = 0`, `u+0x380 = -1`, `0x528300()`, `0x50A480(0,0,0,0)`, `0x65B9B0(u)` (re-equip own weapons). Always `clear_queue`.
  - `d > REACH_DT`: `0x657CC0(engine, u+0x388)` = dismiss the occupant of that slot (heading kept, `+0x384 = 0`, `+0x388 = 0`, `+0x380 = -1`, stop `0x508B90(0,1)`, engine occupant and reservation 0, `+0x21D = 0`, `0x65B9B0`); `clear_queue`. [C]

**CONFLICT with i23 section 6 / FACTS 265:** "done when weapon dist <= REACH_DT, clears +0x380.." is wrong. The fields are cleared at `d <= REACH_DT` only for a dead or missing engine; a crew member that is off its slot (`d > REACH_DT`) is dismissed.

**Go divergences** (`internal/ai/push.go`): the seated branch is inverted and uses `Dist(u, engine)` instead of the distance to the slot; `Occupy` is called on distance alone (needs the idle-action gate and the 2-degree facing test with the snap think); the attach loop ignores the cached slot and takes the first free slot of the kind inside the radius; the `+0x2AE` rewrite is missing; `PickSlot` result must be cached when negative too.

### 1.5 `DAT_00A58FA7 == 7` (MARTINGOUGH)

**ANSWER [C].** `DAT_00A58FA7` is the current mission number (1..8; already used as `MISSION_BRIEF_<n>` and the RTS gate `> 4`). `MARTINGOUGH` occurs in exactly one shipped script, `SCRIPT/scenario/S7L1_tactic.sce`, so the test is "mission 7". `attackSG 0x53ABD0`: `r < 60 && mission == 7 && typeName == "MARTINGOUGH"` -> refill EP (`0x523700` -> `0x4FE5D0`), then `canRush` -> `ORDER(u,21,2,0,0,0,0,0,5000)`.

**Go divergence.** `aiRuntime.ScenarioIndex()` returns 0 (`internal/engine/ai_play.go:534`), so the branch never runs. Return the mission number.

### 1.6 Exceptional side-on knock-back (Q4.16, REMAINING B0)

**ANSWER [C].** Only in the melee branch (event 1) of `0x75D540`, after the stability step. Let `A` = attacker, `V` = victim, `mount` = unit `A+0x1E2` when valid. The branch runs when
`A.action == 0x46` (H_RUN: trample), or `(event+0x10 (short item id) != 0 && mount != nil && A.action == 0x49 && mount.action == 0x0B)` (mounted attack while the horse runs).
Then `rel = 0x505960(A, V)` = `A.heading - bearing(A -> V)` in (-180, 180];
`dirDeg = A.headingDeg + 90` when `rel < 0`, else `A.headingDeg - 90` (`rel == 0` goes right).
Otherwise the ordinary `dirDeg = A.headingDeg - rel`. In both cases `vec = (cos(dir)*F, sin(dir)*F, Vz)` with the byte-angle tables, `F`/`Vz` = 3000/500 or the event item's `+0x4C`/`+0x50`, scale 2.0 in action `0x4E`, 0.7 in `0x29`, `0x6B11A0(vec, now, 100)`, skipped for `AUTOBOW` or a victim without a body. Because `rel < 0` means the victim is on the attacker's left (bearing greater than heading), the victim is thrown sideways out of the horse's path, to its own side.

**EVIDENCE.** dis `0x75DAF4..0x75DC28`: `cmp 0x46 / je 0x75DB74`; `cmp word [event+0x10]`; `cmp 0x49`; `cmp [mount+0x215], 0xB`; `fcomp [0x9CF5C4]` (0.0), `test ah,1`, `jne` -> `fadd qword [0x9D3970]`, else `fsub qword [0x9D3970]`; `0x9D3970` = 90.0 (double), `0x9CFBF8` = pi (double), `0x9CFA10` = 180.0.

**Go divergence** (`internal/engine/combat_play.go knockBack`): always away from the source, no side branch, no byte-angle quantisation. Add `side bool` (conditions above) and use `heading +- 90`.

### 1.7 AI attack chance increments (i30e R6)

**ANSWER [C], confirmed.** `+0x2DF += 10` in `0x5048B0` (melee) and `+= 5` in `0x5051E0` (arrow) when `dmg != 0 && victim+0x102 != 0`; `+= 10` in `0x505650` (event 0x4000) when `dmg != 0`, with no `+0x102` test.

**Go divergence** (`ai_play.go onHit`): the gate is `!v.hero && ev.hasRow && ev.aiID != 0` for every path. The original gate is the AI-run flag `+0x102` (a hero that is AI-run is bumped; a type without an AI row is bumped too), and the 0x4000 path has no gate. No Go caller passes the 0x4000 path yet.

### 1.8 Waypoint arrival radius (i30e R1)

**ANSWER [C], confirmed** by re-reading `0x52DAA0:403-432`. `M` = mounted (`0x430190`) or class 8; `S` = int `unit+0x22`.

| Case | Intermediate | Last |
|---|---|---|
| not M, S <= 1 | 15 | 15 |
| not M, S >= 2 | 75 | 30 |
| M, S <= 1 | 75 | 30 |
| M, S >= 2 | 150 | 30 |
| task `+0x2A5 == 15` | as above | 15 |

Advance when `dist2 <= float(r*r)`. The meaning of `unit+0x22` stays [?].

**Go divergence.** `physics.Mover` has no radius table (`ReachMidFactor`/`ReachLastFactor`/`ReachPlayerFactor` are unused and the "player" split does not exist); `aiRuntime.reach` returns 15, or 30 for class 8. `rtsMoveTo` still tests a 3-D distance; the original is `abs(trunc(float(p3) - z)) <= 30 && planar dist2 <= r*r` (i30e R2).

## 2. Mounted / horse

### 2.1 Capped servo force line (`0x6A45A0`, `0x6A5728..0x6A5873`)

**ANSWER [C].** `c = body+0x142`: `c+0x00` velocity (m/s), `c+0x10E` walk-slot velocity, `c+0x11E` remaining ms, `c+0x126` active flag. Per substep, while the walk slot has time left, no knock slot ran this substep and the ground normal z `> 0.9`:

```
if anim+0x2A2 == 0:                      # ordinary servo
    acc = (slotVel - vel) / dt;  acc.z = 0
else:                                    # capped (horse forward)
    s   = |vel|                          # 3-D length
    dir = normalize(slotVel);  dir.z = normalize(c+0x00).z;  dir = normalize(dir)
    if cap - s > 0:
        vel = dir * s                    # velocity is re-aimed, magnitude kept
        acc = dir * accel                # z is NOT cleared
    # else: vel and acc unchanged (no servo push at or above the cap)
slot.active = 1;  slot.remaining -= dt*1000
```
Then the common integration (also [C] now): `acc.z += -9.81 * g_level`; `d = 0.5 * mu * |n.z * 9.81| * dt * onGround`, clamped to 1 (`mu` = 0.9 when any velocity component exceeds 1.5e-4, else 1.0, for surface kinds 1 and 2; 0 otherwise; the 9.81 here is not scaled by `g_level`); `A = acc*dt - onGround * n * (g.n) * dt`; `vel' = ((1-d)*vel + A) / (1+d)`; `pos' = pos + (vel + vel') * 0.5 * dt`.
When the slot expires the ordinary servo zeroes `vel.x`, `vel.y` (`0x6A5489`), but not when `anim+0x2A2 != 0`: a capped horse coasts and decays by friction.

Derived [S]: steady speed `s* = accel / (mu * 9.81 * n.z)` = 40/8.829 = **4.53 m/s** (walk) and 55/8.829 = **6.23 m/s** (gallop) on flat ground, time constant `1/(mu*9.81)` = 0.113 s. The caps (5.0, 10.0) only bite when friction is absent (surface kind not 1/2) or on slopes near the 0.9 normal limit (walk: 40/7.95 = 5.03). A runtime speed capture would confirm.

**EVIDENCE.** dis `0x6A5728` (`movsx [anim+0x2A2]`), `0x6A573A` length, `0x6A579D fld [anim+0x2A4]; fsub s; fcomp 0.0`, `0x6A57BA..` `scale(dir, s)` -> `[ebp-0x11C]` (vel), `0x6A5815..` `scale(dir, [anim+0x2A8])` -> `[ebp-0xE8]` (acc), `jmp 0x6A5920` (skipping the `acc.z = 0` at `0x6A5916`); integration `0x6A5DD0..0x6A6029` (`0.5` `0x9CF77C`, `fdivr 1.0` on `1+d`, `0x3F000000` push). `0x6AA9E0` friction 0.9 / 1.0 / 0. **Corrects i1 2.3 / FACTS 248** ("servoVel' = dir*(cap-s)").

**Go spec.** Add to `internal/physics/mounted.go` a `HorseServo(vel [3]float32, dir [2]float32, cap, accel, dt float32, nz float32) [3]float32` implementing the block and the friction update; the horse speed must come from it, not from the cap constants. Go has no consumer yet (`HorseMove.Step` returns cap and accel only).

### 2.2 `DAT_00A3CCE4` stop skid (`0x4533E0`)

**ANSWER [C], confirmed.** Runs only for mount action in {0x0B, 9, 0x0A, 0x10}; clears `hero+0x1F1`; `r = 0x590660()` in [0,1) is drawn before the action test.
- Mount action `0x0A` / `0x10` (walk, back): hero `0x43`, horse `1`; when `hero+0x2F5 != 0` the horse body velocity `body+0x142..0x14A = 0` and walk slot remaining `body+0x260 = -1.0` (instant stop).
- Mount action `0x0B` / `9`: `STOP_CC (0.3) < r` -> hero `0x47` + horse `0x3F` (70 percent); else hero `0x48` + horse `0x3E` (30 percent). The velocity is not cleared, so the horse coasts with the friction of 2.1.
- Both: `hero+0x356 = 1`, `mount+0x356 = 1`.

**Go.** Not implemented (no mounted hero). Spec as above.

### 2.3 `TURN_ANG` on the horse (`0x43DAB0`)

**ANSWER.** [C] for the moving branch: the clamp acts on the **hero's** desired heading `hero+0x1E` (the heading is read with `0x4FF850` and written with `0x50ABD0`, both with `this = hero`). `target` = the key angle mapped to a world heading (`0x42FE30`; in FPS-free mode `heading + key - 90` for `key <= 180`, `heading + key - 270` otherwise); `diff = (heading - target) mod 360`; `0 < diff < 180` -> `heading -= min(diff, TURN_ANG)`; `180 <= diff < 360` -> `heading += min(360 - diff, TURN_ANG)`. One step per controller call (per rendered frame), `TURN_ANG` = `DAT_00A33740` = 6.0 degrees, so the desired heading reaches the target almost at once; the visible turn rate is the body turner `0x4F2190` (FACTS 144). The camera-yaw follow term (`DAT_00A500B6 * 3.4906585e-5 * (key - 90 | 270 - key)`, clamped to `+-TURN_ANG*deg2rad` by `0x590B00`) is unchanged from i1. The same clamp runs in the FPS horse-locked idle branch, followed by a `+-15` degree limit around `ctl+0xC9`. [S] How the horse's own `+0x1E` follows the rider was not traced.

**EVIDENCE.** dis `0x43E4EE..0x43E685`: `fcomp 180.0`, `fcomp [0xA33740]`, `fsub`/`fadd` then `call 0x40A911` with `ecx = [ebp-8]` (hero).

**Go.** `physics.HeroTurnAngDeg = 6.0` exists for foot control; no mounted path. Apply the same clamp to the rider and drive the horse heading through the body turner.

### 2.4 KNOCKDN clip looping

**(corrected by i40#3.1: the paragraph below is wrong. `0x5C80D0`, `0x5C8360`, `0x5C9350` and `0x5C7FF0` belong to the morph-target object (`+0x48` start, `+0x4C` end, `+0x50` duration). The unit anim object `unit+0x2F5` is played by `0x5ABE30(set, clip, start, loop, blend, dur)` and its `+0x50` IS the loop flag; the clip starter `0x4FF9F0` passes loop = 0 for actions 0x40 / 0x41 / 0x42, so KNOCKDN is non-looping [C].)**

**ANSWER [S], not settled from code.** The flag tested before the clip-end cases in `0x7C7AB0` (`anim+0x50 != 0 -> return`) is **not** a loop flag: `0x5C80D0`, `0x5C8360`, `0x5C9350` write the blend duration (ms) of the running cross-fade there (`+0x48` start, `+0x4C = start + dur`, `+0x50 = dur`) and `0x5C7FF0` clears it. So the stand-up logic waits for the blend to end and then for clip remainder 0; whether a row loops is decided inside the clip player, which was not traced. The stand-up path only works with non-looping KNOCKDN rows, so the assumption stands. Settle with the remainder computation of the clip player or a runtime capture.

**Go.** No change; keep KNOCKDN, KNOCKDN2, KNOCKDN3, H_DROP, DNATKED non-looping.

### 2.5 `rand(FELL_DUR)` range

**ANSWER [C], confirmed (i30e).** `+0x1D1 = FELL_DUR/5 + rand(FELL_DUR)`, `rand(n)` in `[0, n)`: 500..2999 ms at 2500. `rules/combat.go:98` matches. `physics.FellTimerMs` returns only the fixed part; use the `rules` function.

## 3. Physics

### 3.1 Wall slide (`0x6A9570`)

**ANSWER [C].** Arguments: body, poly pair, `from` (metres, in/out), `to` (x,y,z), force out, `dt`. Returns 1 when a position was accepted.
1. `from.xy == to.xy` -> store the poly pair, return 1. No footprint record (`0x4A2B20`) -> 0.
2. Radius `R`: body kinds 9, 10, 0xB, 0xE, 0xF, 0x11 -> `max(body+0x27E, body+0x282) / 1.0`; kinds 6, 7 -> `max / 3.0`; else 0. `R == 0`: test the segment (world units, minus the stage offset) against every nav-poly edge with `0x664C60`, keep the farthest accepted hit; `R != 0`: `0x671FB0(from, to, .., R, 0)`, a false result = blocked. Both give the blocking edge `P1`, `P2`.
3. Edge slide: `m = normalize(to - from)` (z = 0); `e = normalize(P2 - P1)` (z = 0); `c = dot(m, e)`; `c < 0` -> `e = -e`; `speed = |walkSlotVel|` when the walk slot is non-zero and has time left, else `|knockSlotVel|` when non-zero, else `|walkSlotVel|`; `v = e * speed * |c|`. If `v != 0`: `cand = from + v*dt`; while `|cand.x - from.x| < eps && |cand.y - from.y| < eps && n < 100` (`eps` = 0.0216919746 m = one world unit, `n` from 2): `cand = from + v*dt*n`. If `0x6AE610` accepts `cand`: walk slot velocity `= v`, force out `= 0`, cell `= trunc(cand*46.1)`, `body+0x2AC = 1` (refresh the ground height), `from = cand`; when `|c| > 0.707` the unit's desired heading `+0x1E` is set to the slide direction (and the FPS camera yaw follows for the controlled hero); return 1.
4. Fan fallback: `a = 0.01`; loop: `a = -a; if a > 0: a += 0.2` (sequence -0.01, +0.21, -0.21, +0.41, ...); `a > pi/2` -> return 0; `v = RotZ(a) * (walkSlotVel, else knockSlotVel, else 0)`; retry while `dot(m, normalize(v)) < 0` or `v` is zero; `n = trunc(eps / max(|v.x*dt|, |v.y*dt|))`; `cand.xy = from.xy + v.xy*dt*n`, `cand.z = from.z + v.z*dt`; repeat until `0x6AE610` accepts; then the same commit as step 3 (no heading change), return 1.

**EVIDENCE.** `0x9DD780` = 0.021691974687620966 (double), `0x9DD770` = 0.707 (double), `0x9CFBB4` = 0.2, `0x9CF794` = 2.0, `DAT_00A6A4E8` = `atan(1)*4` = pi (`0x6AAA80`); dis `0x6AA38A..0x6AA436` (`fdivr [0x9DD780]`, compare, `ftol`, `fimul`). **Extends FACTS 224**, which described only step 4.

**Go divergence** (`internal/physics/drive.go Displace`): the blocked move is retried along x alone and y alone. Spec: slide along the blocking edge with `speed * |cos|`, then the fan in 0.2 rad steps up to 90 degrees; turn the unit when `|cos| > 0.707`.

### 3.2 `dirVec` normalisation (`0x431480`)

**ANSWER [C].** `0x431480(shooter, item, dx, dy, dz, ex, ey, ez)` only finds the shooter's unlaunched projectile record (`+0x2A == shooter`, `+0x14 == 0`) and calls `0x5133E0`. The direction is `unit+0x365..+0x36D`, already unit length, and `0x5133E0` family 0 uses it as is: `force = dir * ARW_FC`. Writers:
- AI, `0x50ACA0` (called in `0x7C7AB0` for actions 0x33/0x38 when the unit is not the main character): target unit `+0x2DB` valid -> `normalize(target.pos - self.pos)` (unit positions `+0x0E`, feet to feet, 3-D); else target item `+0x2DD` -> `normalize(item+0x56 - self.pos)`; else model matrix row 0 (forward), with `z += 0.15` for BodyShape 4 and 5, normalised.
- Hero, `0x42BA40` (release from action 0x36): locked target `ctl+0xBB` valid -> `normalize((target.pos + (0,0,60)) - cameraPos)`; else the camera forward vector from the camera angles.
- `(ex,ey,ez)` is added to the muzzle position: `(5.337, 0, 7.5)` when the unit's `+0x1BF` item has `+0x50 == 0xC`, else 0.

**Go.** `internal/physics/projectile.go:236` notes the normalisation as unread; the launch takes a unit vector, so no change there. The engine must build it as above (AI: feet-to-feet, so arrows at long range aim at the ground under the target; hero: camera to target + 60).

### 3.3 Footprint record writer (`world+0x58E`)

**ANSWER [C].** `0x6AD270(world, idA, idB, offX, offY, bounds*)`: no duplicate `(idA, idB)`; record (0x34 bytes): `+0x00 idA`, `+0x04 idB`, `+0x08 i32 offX`, `+0x0C i32 offY`, `+0x10 f32 offX`, `+0x14 f32 offY`, `+0x18 = 0`, `+0x1C` 6 floats (AABB min xyz, max xyz); count `world+0xB0A` += 1; then `0x68DBF0`. Removal `0x6AD450(idA, idB)` (clears body `+0x212`/`+0x20E` references, `0x68DD80`, compacts); reset `0x6AD5D0`.
Callers: stage loader `0x4F2F80`: `idA` = nav object of `MAP\<dir><stage>.PFD` (stage `+0x54`), `idB` = nav object of `MAP\<dir><stage>m.PFD`, or `idA` when that file is missing; offsets = stage `+0x44`/`+0x48`; bounds = stage `+0x08..+0x1C`. Test world `0x4797A0`: `map\sample.pfd`, `idB = 0`, bounds +-1000. `0x6AAC10(flag)`: flag 0 prefers B, else A.
Data check: none of the 38 shipped `.pfd` files is an `m` variant, so `idB == idA` everywhere.

**Go.** One nav mesh per stage is correct; the record is the stage origin plus the stage AABB. No change.

### 3.4 Ladder attach (`0x4AC910`)

**ANSWER [C], i30b G7 confirmed.** Names are compared with the case-sensitive `_strcmp`. `axis` = vec3 at `(ladderModel+0x8C)+0x58`; heading (body rad `0x4FF870` and desired deg `0x50ABD0`) = `ladderYaw - pi`.

| | default | LAHIRE | ALENCON | JEAN_DE_METZ |
|---|---|---|---|---|
| `d` (along axis) | 22.405 | 33.754 | 22.761 | 22.761 |
| `top` | 66.877 | 78.083 | 83.589 | 85.0 |
| `k` even / odd | 10.668 | 5.572 / 5.946 | 3.097 / 2.949 | 1.638 |

`odd` = `(short(type+0x26) / 22) & 1`. Top entry (`dir == 0`): body put to sleep (`0x6AD980(h,0)`), `unit+0x201 = 1`, `pos = ladderPos + axis*d`, `pos.z += type+0x26 - top - k`, saved at `unit+0x203..+0x20B`, action 0x60. Bottom entry: `pos = ladderPos + axis*d`, action 0x66, position saved. Both unequip both hands (`0x50A480(0,0,0,0)`, `0x50A480(0,0,1,0)`).

**Go.** No ladder code found in `internal` (grep `4AC910`, `22.405`). Spec: the table above.

### 3.5 Interact target search (`0x4D6320(radius)`, `this` = hero)

**ANSWER [C].** Items from the highest index down; `best = radius`.
1. Candidate: `item+0x7E == 0x200` or class `+0x4E == 0xB` (ladder).
2. Nation (`item+8`): 0 or the hero's -> pass. Otherwise class 1 (gate) passes only when the hero is behind it (`a = 0x41AF80(item, heroPos)`, `a <= -90 || a >= 90`), its `+0xC6 > 0` and item type `+0x1C != 5`; class 0xB passes; others are skipped.
3. Class 1: needs state `+0xD1 < 2`, and `< 1` when type `+0x66 != 0`. Class 0xB: needs `0x42D690() == 0`.
4. Ladder: `L` = (1,0,0) rotated by the ladder angles, `H` = hero forward (`RotZ(hero+0x1A)`). Bottom: `|item - hero| <= 90` and `dot(L, hero - item) >= 0` and `dot(L, H) <= 0` -> return the item at once. Top: `item.z += type+0x26`; `|top - hero| <= 90` and `dot(L, hero - top) <= 0` and `dot(L, H) > 0` -> return at once.
5. Others: `d = |item - hero|` (3-D); `d <= best` and `abs(trunc(dz)) <= radius / 3` (integer division) -> `best = d`, result = item. [S] `dz` is the z difference (the `ftol` argument is hidden).

**Go.** No counterpart found (grep `4D6320`, `interactTarget`). Spec as above; note the facing conditions for ladders, which FACTS 148 lacks.

### 3.6 Collision shapes (`0x6A1BB0`) and the shipped data

**ANSWER [C].** The shape block is 0x40 bytes: `+0x00` kind (0 none, 1 sphere, 2 box, 3 cylinder), `+0x04` sphere centre, `+0x10` sphere radius, `+0x14` box min, `+0x20` box max, `+0x2C` cylinder centre, `+0x38` cylinder radius, `+0x3C` cylinder height. It sits at model `+0xB8` (so sphere `+0xBC`/`+0xC8`, box `+0xCC`/`+0xD8`, cylinder `+0xE4`/`+0xF0`/`+0xF4`), at item type `+0x1E9` and at unit type `+0x1C3`. Values are integers in the file, stored as floats, scaled by model `+0x28` in the tests. Source keys (`0x4A0160` items, `0x525080` units; name parser `0x4A4540` / `0x527D20`): `CollisionType : None | Sphere | Box3d | Cylinder` followed positionally by 4 (`Sphere`: centre x, y, z, radius), 6 (`Box3dInfX/Y/Z`, `Box3dSupX/Y/Z`) or 5 (`CylinderCenterX/Y/Z`, `CylinderRadius`, `CylinderHeight`) values. Dispatch: sphere-sphere `0x6A0D80`, sphere-box `0x697140` (sphere moved into box space), sphere-cylinder `0x699A20`, the rest as FACTS 249.

Data check (read-only): `unit/unit.res` has 100 `Cylinder` blocks (foot units `(0,0,40)`, radius 15, height 80; a few height 50; tall ones 300 and 583) and `Box3d` blocks for horses (`(-15,-12,0)..(80,12,70)`) and engines (for example `(-204,-116,0)..(204,116,335)`); the loose `.pro` files have 49 `Box3d` blocks (for example `(-10,-10,0)..(10,10,42)`); there is no `Sphere` in the shipped data. The key order in the files equals the read order.

**CORRECTION.** FACTS 320 calls unit type `+0x1C3` "default model state"; it is the collision kind. The task's "model file" premise does not hold: nothing is read from `.AM*` / `.SMO` for the shape.

**Go.** `resources` already parses `CollisionType` and `CylinderRadius`; `internal/world/collision.go` uses the cylinder. For projectile hits (Q2.33) use the unit shape: cylinder (centre z 40, radius 15, height 80) for foot units and the oriented `Box3d` for horses and engines, earliest `t` in [0,1] (`0x68DE40`). Whether the Go hit test handles `Box3d` was not checked in depth.

## 4. Melee auto-target (`0x434270`, `0x433C20`, `0x433F40`, `0x434080`)

**ANSWER [C].** Nothing is left at [S].
- `0x434270` per frame: option off -> `ctl+0xA2 = 0`. Hero action in {0x1C, 0x1E, 0x49, 0x53}: when the previous action `+0x219` is not in the set: `ctl+0xA2 = 0x433C20()`, then `if 0x433F40(): 0x434080()`. Hero action outside the set: `ctl+0xA2 = 0`.
- `0x433C20`: a still valid `ctl+0xA2` is kept. Otherwise it needs `ctl+0xC4 == 0` (**not mounted**) and `ctl+0xAC == 0`, and a hero model (`+0x2F5`). `fwd` = model matrix row 0 (3-D, not flattened). For units from the highest recno down: not the hero, hostile (`0x5094D0`), nation `!= 0`; `v = (pos - heroPos)` with z = 0; `|v|^2 <= 22500.0`; `dot(fwd, normalize(v)) > 0`; `score = sqrt(|v|^2 - dot(v, fwd)^2)`; strictly smaller than the best (start 99999.0) wins, so ties keep the higher recno. There is no explicit dead test in the scan.
- `0x433F40`: hero and target valid, both alive (`0x42D0E0`), 3-D distance `<= 150.0` (`0x9CFBE0`).
- `0x434080`: `old = trunc(hero desired heading)`; `hero+0x1E = atan2(dy, dx)` of `normalize(target - hero)` in degrees (a snap); in FPS mode (`ctl+0x10 == 3`) with camera state `0x563DC0() == 0` the camera pose yaw `+= (newHeading - old) * deg2rad` (note the truncated old heading).
- Because `ctl+0xC4` is set while mounted (i1 2.2), the `0x49` trigger never finds a target.

**Go.** Only the option exists (`savecompat.MeleeAutoTarget`); no behaviour. Spec as above (Q2.34).

## 5. Still open

- KNOCKDN looping (2.4): clip player remainder or runtime capture. (corrected by i40#3.1: settled, non-looping [C].)
- Horse terminal speeds 4.53 / 6.23 m/s (2.1): derived; confirm with a runtime speed capture.
- How the horse's desired heading follows the rider (2.3).
- Meaning of `unit+0x22` (1.8), `0x6547A0` (1.1), `unit+0x2D7` (autobow), `0x42D690` (ladder gate).
- Whether the Go projectile hit handles `Box3d` shapes (3.6).

## 6. FACTS lines to add / correct

Add:
- i34: archer handlers types 6/7 read in full: type 7 engage 0x541600 has no leader block; idle re-search is search("E",range2,fromLeader=1,0,0,65); DEFEND_PLACE 0x540640/0x541B10 uses filter "EP" with place=task_para(1), 0x6547E0(place,0) on attack, target approach needs 0x653F30(place,t), type 7 adds APPROACH_PLACE(14) prio 0 team 1 30000 when idle; type 7 ATTACK_PLACE 0x5420A0 ends idle with the same APPROACH_PLACE and no IDLE mode; task 8 0x540C10/0x5425D0 NEAREST_ARCHER, range=task_para(1), shoots unit and structure in one think, no approach | 0x540640,0x540C10,0x5420A0,0x541B10,0x5425D0 | C | i34#1.1
- i34: archer RTS tasks: 13 (0x540E80/0x542E60) approach range2-400/400 when dist>=range2, TURN prio 4 + shoot(1); 17 (0x5410B0/0x543090) item class must be 10 else end task, type 6 shoot(2) without TURN, type 7 TURN prio 4 + ORDER(SHOOT prio 3, 2, item, 1500) with no roll; 19 (0x541300/0x543330) MOVE_TO_TARGET prio 0 30000, end task when 3-D dist < 201; FOLLOW_UNIT 0x542820: d > 0x6592C0(p1)+150 -> FOLLOW_UNIT(16) prio -1 (p1, p2 default 180, R, 0, 5000) + clear target; 0x6592C0 = 200 + 100*k by team size (<2:1,<5:2,<10:3,<17:4,<26:5) when team+0x37==1 | 0x540E80,0x5410B0,0x541300,0x542820,0x543090,0x6592C0 | C | i34#1.1
- i34: range table 0x65B280 (class: k1/k2/k3[/k4]): 1 800/1600/2500; 2 600/1200/2500; 3 600/800/2500; 4 1000/2000/2500; 5 250/1200/1600; 6 250/1400/1800; 8 400/1600/1600/3200 | 0x65B280 | C | i34#1.1
- i34: cannon 0x543800 has only the FOLLOW_FORMATION prio 2 leader order (no prio -2); task 19 0x543C10 = engage + MOVE_TO_TARGET prio 0, end at 3-D dist < 201; task 13 0x5442D0 approach (range2-2000, 2000), TURN prio 4 + fire; task 17 0x544690: HP gate +0xC2 class 1 / +0xC6 class 4 else 999, approach range2+trunc(short(itemType+0x24)/2.0), classes 10/1/4 only, aligned within 1 degree -> SHOOT prio 3 mode 2 1500 else TURN prio 3 | 0x543800,0x543C10,0x5442D0,0x544690 | C | i34#1.2
- i34: trebuchet dispatcher 0x533920: m: 12/19 -> 0x545EA0, 14 -> 0x546050; f: 0/11 -> 0x543FD0, 1 -> 0x545B80, 13 -> 0x544500, 17 -> 0x544AA0; 0x543FD0: no follow order, R 1600, "E" search ang1=90, "EC" 3200, SHOOT 5000 ms with no TURN and no roll; 0x545B80 search("EP",0x4000,place); 0x544500/0x544AA0 act inside 3*range4 (9600), no approach; cannon and trebuchet dispatchers also return in a hit action and test has_slot != 0 | 0x533920,0x543FD0,0x545B80,0x544500,0x544AA0 | C | i34#1.2
- i34: ram 0x5450B0: gate open (+0xD1 != 0) -> return; limit 300 gate / 400 wall; m==0 needs |0x65F0F0| <= 30 else TURN prio 4; attack 0x545380 = f && rand(10)<5 -> COMBO(1) prio 2 comboId("A",1) 1500; far and m -> APPROACH_ITEM prio 1 (item,100,100,0,30000); 0x544E50 task 101: gate p3 missing/open or dist >= 300 (needs m) -> MOVE_ON_TRACK(9) prio 1 (p1,p2,0,0,30000); autobow 0x544CB0 writes u+0x2D7=0 when the aim test fails | 0x5450B0,0x544E50,0x545380,0x544CB0 | C | i34#1.2
- i34: slot attach 0x657670: unit idle action (0x508AB0), slot kind match and occupant<1, float planar dist^2 <= REACH_DT^2, facing within 2.0 degrees of engineHeading+slotAng else heading snap (u+0x1E) and retry next think; occupy: engine+0x378[i]=u, +0x37C[i]=0, u+0x384=engine, u+0x388=i, slot item equipped, u+0x21D by engine BodyShape (4->5, 5->6, 6->8, 8->9, 9->7, 10->10/11/12 by slot, 0xB->13 M, 14/15 F by slot local Y sign) | 0x657670 | C | i34#1.4
- i34: 0x535020 seated branch: d=0x65DDB0 (planar distance to own slot, -1 engine gone); d<=REACH_DT: clear +0x380/+0x384/+0x388 only when the engine is invalid or dead, clear queue; d>REACH_DT: dismiss 0x657CC0(engine, slot) and clear queue (corrects i23 section 6 and the "done when dist<=REACH_DT" line) | 0x535020,0x65DDB0,0x657CC0 | C | i34#1.4
- i34: DAT_00A58FA7==7 in attackSG 0x53ABD0 = mission 7; MARTINGOUGH exists only in SCRIPT/scenario/S7L1_tactic.sce | 0x53ABD0 | C | i34#1.5
- i34: side-on knock-back (0x75D540 melee, 0x75DB2A): attacker action 0x46, or event+0x10 item != 0 with attacker action 0x49 and its mount (+0x1E2) in action 0x0B: dir = attackerHeading + 90 when 0x505960(attacker,victim) < 0 else - 90 (0x9D3970 = 90.0 double); force, scale and slot as the ordinary branch | 0x75D540 | C | i34#1.6
- i34: capped servo 0x6A45A0 (anim+0x2A2 != 0): s=|vel|; dir=normalize(walkSlotVel) with z of normalize(vel), renormalised; if cap-s>0: vel=dir*s, acc=dir*accel (z kept); else unchanged; expiry does not zero the velocity; integration vel'=((1-d)*vel+acc*dt-onGround*n*(g.n)*dt)/(1+d), d=0.5*mu*|g.n|*dt clamped 1, pos'=pos+(vel+vel')*0.5*dt; steady speed accel/(0.9*9.81) = 4.53 m/s walk, 6.23 m/s gallop on flat ground (derived) (corrects "servoVel'=dir*(cap-s)") | 0x6A45A0 | C (steady speed S) | i34#2.1
- i34: stop 0x4533E0 for mount actions 0x0A/0x10 zeroes horse body velocity (body+0x142) and sets walk slot remaining body+0x260=-1.0; skid clips (0x0B/9) keep the velocity; both set +0x356=1 on hero and mount | 0x4533E0 | C | i34#2.2
- i34: mounted TURN_ANG (0x43DAB0 moving branch): clamp on the hero's desired heading +0x1E: diff=(heading-target) mod 360; <180 -> heading-=min(diff,TURN_ANG) else heading+=min(360-diff,TURN_ANG); once per controller call | 0x43DAB0 | C (horse follow S) | i34#2.3
- i34: model anim+0x50 is the cross-fade duration set by 0x5C80D0/0x5C8360/0x5C9350 (+0x48 start, +0x4C end), cleared by 0x5C7FF0; not a loop flag (corrects the 0x7C7AB0 line); KNOCKDN looping not settled | 0x5C80D0,0x7C7AB0 | C (looping S) | i34#2.4 (corrected by i40#3.1: morph-target object only; the unit anim +0x50 is the loop flag and KNOCKDN is non-looping [C])
- i34: wall slide 0x6A9570 step 1: blocking edge e (flipped to the move side), v=e*speed*|dot(move,e)| (speed = |walk slot vel| or |knock slot vel|), cand=from+v*dt*n until it moves one world unit (eps 0.0216919746, n<100), accepted by 0x6AE610 -> walk slot vel=v, force 0, body+0x2AC=1, heading set to v when |dot|>0.707; radius max(body+0x27E,+0x282) for kinds 9,10,0xB,0xE,0xF,0x11, /3.0 for kinds 6,7, else 0 (edge test 0x664C60); step 2 fan: -0.01, +0.21, -0.21, +0.41 ... rad until > pi/2, n=trunc(eps/max(|vx dt|,|vy dt|)) | 0x6A9570 | C | i34#3.1
- i34: projectile dirVec unit+0x365 is unit length: AI 0x50ACA0 normalize(target.pos - self.pos) (unit +0x0E feet, item +0x56), no target -> model forward with z+=0.15 for BodyShape 4/5; hero 0x42BA40 normalize(target.pos+(0,0,60) - cameraPos) or camera forward; 0x431480 only finds the projectile record and calls 0x5133E0; muzzle offset (5.337,0,7.5) when item +0x1BF has +0x50==0xC | 0x431480,0x50ACA0,0x42BA40 | C | i34#3.2
- i34: footprint record writer 0x6AD270(idA,idB,offX,offY,bounds): +0 idA, +4 idB, +8/+0xC int offsets, +0x10/+0x14 float offsets, +0x18 0, +0x1C AABB 6 floats; stage loader 0x4F2F80 idA = MAP\<stage>.PFD nav, idB = <stage>m.PFD nav or idA; remove 0x6AD450, reset 0x6AD5D0; no m.PFD among the 38 shipped files | 0x6AD270,0x4F2F80 | C | i34#3.3
- i34: collision shape block (0x40 bytes) at model+0xB8 = item type+0x1E9 = unit type+0x1C3: kind, sphere centre +4 radius +0x10, box min +0x14 max +0x20, cylinder centre +0x2C radius +0x38 height +0x3C; keys CollisionType None/Sphere/Box3d/Cylinder then Box3dInf*/Sup* or CylinderCenter*/Radius/Height; shipped: units Cylinder (0,0,40) r15 h80, horses and engines Box3d, no Sphere (corrects "type+0x1C3 default model state") | 0x6A1BB0,0x4A0160,0x525080 | C | i34#3.6
- i34: interact search 0x4D6320 ladder returns need facing: bottom dot(L,hero-item)>=0 && dot(L,H)<=0, top dot(L,hero-top)<=0 && dot(L,H)>0 (L ladder forward, H hero forward), both within 90.0; foreign gates pass only from behind (|0x41AF80|>=90), +0xC6>0, type+0x1C!=5; ladders need 0x42D690()==0 | 0x4D6320 | C | i34#3.5
- i34: melee auto-target apply: 0x433F40 both alive and 3-D dist <= 150.0, 0x434080 snaps hero+0x1E to atan2 toward the target and in FPS adds (new - trunc(old))*deg2rad to the camera yaw; 0x433C20 needs ctl+0xC4==0 (not mounted), so trigger 0x49 is dead; forward = model row 0 | 0x433C20,0x433F40,0x434080 | C | i34#4

Correct:
- Line 141 / 659 (Open i1): capped servo force line and TURN_ANG closed by i34#2.1, #2.3; KNOCKDN looping still S. (corrected by i40#3.1: KNOCKDN non-looping is [C].)
- Line 148 (interact search): S -> C, add the facing conditions (i34#3.5).
- Line 147 (ladder attach): confirmed C; names compared with `_strcmp` (case-sensitive) (i34#3.4).
- Line 224 (wall slide): S -> C, add the edge-slide step (i34#3.1).
- Line 242 (family 0 arrow): "normalisation unread" -> dirVec is unit length (i34#3.2).
- Line 246 (footprint record): fields S -> C (i34#3.3).
- Line 248 (capped servo): replace "servoVel'=dir*(cap-s), servoTarget'=dir*accel" by the i34#2.1 line; S -> C.
- Line 249 / 250 (collision shapes): cylinder centre at +0xE4; "shape offsets vs model file S" -> C against `unit.res` / `.pro` (i34#3.6).
- Line 265 and 294 (LARGE_WEAPON_PUSH): completion wording wrong, see i34#1.4; slot geometry U -> C.
- Line 288 (archer engage): add `fromLeader=1` in the idle re-search and "type 7 has no leader block".
- Line 292 / 293 (siege): sub-handlers S -> C; trebuchet is not "the same dispatch shape" (task 1 and 19 differ).
- Line 295 (`DAT_A3CC90`): it is BLOCKPER (50), `0x512070` = trunc(BLOCKPER * difficulty factor).
- Line 320 (type record): `+0x1C3` is the collision kind (block to `+0x202`), not a default model state.
- Line 328 (`anim+0x50`): cross-fade duration, not a loop flag. (corrected by i40#3.1: it is the loop flag.)
