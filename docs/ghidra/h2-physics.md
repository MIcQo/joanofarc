# h2-physics: ground snap, arrow launch, turning, model footprint (Ghidra, joan.exe)

All addresses are VAs. Method: headless Ghidra decompile and disassembly of `joan.exe`; nothing was run.
Constants were read from the file image (little-endian floats unless noted).
Positions are metres x 46.1 (`_DAT_009cf780` = 0x42386666 = 46.1). `_DAT_009cf784` = 1.0, `_DAT_009cf778` = 1000.0, `_DAT_009cf77c` = 0.5, `_DAT_009cf794` = 2.0.

---

## Q2.23 Turn-in-place threshold `_DAT_009D0758`

**ANSWER:** `0x9D0758` is a **double (8 bytes) = 3.0** (bytes `00 00 00 00 00 00 08 40`). The earlier read of it as a float 0.0 was wrong. The 8-byte compare is shown by `0052f056 FCOMP double ptr [0x009d0758]`.

Path-following turn (`0x52DAA0`, the per-unit move/steer function, the block that selects the next waypoint):
```
target = atan2(dy, dx)  (degrees, 0 = +X; via 0x577450, 0x577b90)
cur    = unit.heading   (float at unit+0x1E; getter 0x50AC00, setter 0x50ABD0)
if fabs(cur - target) > 3.0:          // FUN_007b1f6b = fabs, plain difference, no wrap
    unit.heading = target             // 0x50ABD0 sets the DESIRED heading only (corrected by i30b)
    body.slot(+0x142/+0x146/+0x260) = 0   // zero the walk velocity (vx, vy, remaining time)
    return                            // this tick the unit does not move
else:
    heading unchanged (kept within 3 deg of target); walk velocity uses the unit heading
```
So for AI and path-following units, turning is **instantaneous**, with a one-tick stall when the error exceeds 3 degrees. (Corrected by i30b: not instantaneous. `0x50ABD0` writes the desired heading `+0x1E`; the body heading `+0x1A` is eased by `0x4F2190` at `dt/33 * k` degrees per tick, k = 20 by default and 1, 2 or 5 for heavy body shapes, capped at 25 or 90, and AI units skip `0x52DAA0` while the turn is in progress.)
There is no per-tick turn rate. There is no turn-in-place animation in `0x52DAA0`.
No wrap handling: a 359 to 1 degree change reads as a 358 degree error and snaps (harmless: it snaps to the correct heading).

Other heading writers:
- `0x74A700` (`0x74ac4f`) and `0x464740` also read `0x9D0758` (UI/effect code, not unit turning). Not examined.
- **Hero direct control, camera-relative (`0x4352F0`, mode `unit+0x213 == 1` and `ctrl+0xA6 == 2`)**: heading approaches the wanted angle by at most **30.0 deg per call** (`_DAT_009cfc04` = 0x41F00000 = 30.0). The wrap threshold is 180.0 (`_DAT_009cfa10` = 0x43340000), the full circle is 360.0 (`_DAT_009cf9c8`). If the shortest-way difference is <= 30 it snaps to the target; otherwise it steps +/-30 the shortest way. Pseudocode in the Go spec below.
- Hero direct control `0x43DAB0` uses `TURN_ANG` = 6 deg per call (already known).
- Other `0x4352F0` paths (actions 0x18, 0x1A) set the heading directly from the input angle (`0x42FE30`) plus a mouse-yaw term (`DAT_00A500B6 * _DAT_009cfc24 * (angle - 180 or 360 - angle)`). They are instantaneous.

**CONFIDENCE:** confirmed (threshold 3.0 deg and the snap) for `0x52DAA0`. Confirmed for the 30-degree step in `0x4352F0` (disassembly 0x435bd7 to 0x435d64).
Unresolved: which unit field holds a "turn speed". No such field was found. Gradual turning exists only for the hero in this mode.

**GO SPEC:**
```go
// path-following / AI (every tick, when choosing the next waypoint farther than r)
target := atan2deg(wy-uy, wx-ux)
if math.Abs(u.Heading-target) > 3.0 {
    u.Heading = target
    u.WalkVel = 0; u.WalkRemainingMs = 0
    return // no movement this tick
}
// else keep heading, velocity = speed*(cos h, sin h)

// hero, camera-relative state (unit mode 1, ctrl state 2), per call:
d := target - u.Heading
if target > u.Heading {          // cur < target
    if d <= 180 { if d <= 30 { h = target } else { h = u.Heading + 30 } }
    else { if d-360... } // i.e. shortest way, step min(|diff|,30), then wrap h into [0,360)
}
```
Simplest equivalent: `diff = shortestSigned(target - cur)` in (-180,180]; `h = cur + clamp(diff, -30, 30)` (snap when |diff| <= 30); wrap to [0,360).

---

## Q2.22 Ground snap, slope, gravity, impulses

### Terrain z under a unit (`0x6ADFD0`, `0x6AE2A0`, `0x6AE500`, `0x6AE8E0`/`0x6AE610`)

**ANSWER (ground height).** `0x6ADFD0(normalOut, heightOut, &modelId, &poly, layerFlag, x, y, z, stepArg, bodyType)`:
1. It first calls `0x6AE8E0` to relocate the (modelId, poly) pair for the new (x, y, z). If there is no valid poly it uses the fallback: normal = (0,0,1) and ground = **0.0** (or **-5000.0** when `world+0xB1C != 0`).
2. `h = 0x66CAE0(poly, x - model.offX, y - model.offY)` where `offX/offY` are the int fields at record `+8/+0xC` of the model record found by `0x4A2B20` (see Q3.25). `0x66CAE0` calls `0x664180`, the plane/terrain height already specified in S07 §3.3: the vertex-plane interpolation of the polygon's first 3 vertices, or the terrain grid `0x4C7B70` with the parity diagonal.
3. The normal comes from `0x6645B0`. It is the grid normal, or the cross product of the three vertex heights.
4. **The normal is then forced up.** `0x6ACCF0(n) = nz / sqrt(nx^2 + ny^2)`. If that is `> 0.0` (that is, `nz > 0`; it is +INF when nx = ny = 0, `_DAT_009dd78c` = 0x7F800000), the normal is **overwritten with (0, 0, 1)**. The same code is in both branches (walking body types 9,10,0xB,0xD..0x11,0x13 and others).
5. **Consequence: terrain slope has no effect.** There is no maximum slope, and slope does not slow units or block movement. The "normal.z > 0.9" test in `0x6A45A0` (`_DAT_009cf83c` = 0.9) is always true on any upward-facing poly or terrain. Friction factor and servo gating are those of a flat floor. Only polygons whose computed normal points down (nz <= 0) keep a non-vertical normal (not expected in shipped data).

**Polygon acceptance on move (`0x6AE8E0`):** it tries up to 4 neighbours via `0x673D00` from the current poly. Each candidate gets `hc = ground(candidate, new x, y)`. It is **accepted** if `hc - prevGround <= 0.0` (`_DAT_009dd790` = 0, `prevGround` = cached height `body+0xD6`) or `hc < newZ`. Otherwise it tests the normal as above. Since that is `(0,0,1)` for every ordinary poly, it is accepted anyway. Rejected candidates fall through to the other-model search (`0x6AAE70`, `0x6AB1B0`). There is **no step-up height limit**: a walking unit steps onto any adjacent walkable poly regardless of height difference. (Blocking comes only from `state == 1` blocked polys and wall sides, i.e. the nav polygon and wall tests.)

### Per-substep vertical behaviour (`0x6A45A0`, ~lines 930-960 of the decompile)

Let `z` = body z in metres, `gh` = `ground / 46.1` (ground cached in `body+0xD6`, refreshed through `0x6ADFD0` when the poly pair changes or `body+0x2AC` is set):
```
if gh > z:                  // below ground: HARD SNAP up, no limit
    vz = 0; z = gh
else if z <= gh + 0.0015:   // _DAT_009dd760 = 0x3AC49BA6 = 0.0015 m
    onGround = true         // local_198 (friction/servo multiplier) stays 1
else:
    onGround = false        // airborne: servo and ground friction factor = 0
// gravity every substep (always, even on ground):
F.z += -9.81 * g_level      // _DAT_009dd75c = 0xC11CF5C3 = -9.81; g_level = world+0xB16 (set from unit+0x243 by 0x505CC0, via 0x472EB0) 
```
Falling: free-fall under `-9.81 * g_level` (no drag for the horizontal servo is applied when airborne, because the servo factor is 0). Landing is the snap above: `z = gh`, `vz = 0`. There is **no fall damage and no landing event** in this integrator (damage from falls, if any, is elsewhere and was not found).
The ground cache uses `0x6ADFD0` when `world.modelCount (0xB0A) > 0`. Otherwise (no model records) ground comes from `0x6AE2A0`, the same computation without relocation.
Unit z in the game = body z x 46.1 (body `+0xBC` metres to unit `+0x16`).

### Jump impulse `0x505CC0(unit, ix, iy, iz)` (callers `0x437B60`, `0x43D560`)
```
if iz != 0.0: unit.jumpStamp(+0x351) = nowMs
world.gravityLevel(+0xB16) = float(unit.+0x243)        // 0x472EB0
world.flag(+0xB1A) = 1                                  // 0x505D60(1)
unit.body2F5.impulse(+0x60,+0x64,+0x68) = (ix, iy, iz)  // pending launch-force vector, force units
```
It is consumed in `0x501190` when the new action is **0x1A (jump)** and `unit+0x213 == 1` (hero): `0x6B11A0(&body2F5.impulse, start = nowMs + unit.+0x237, duration = ?)`.
`0x6B11A0` copies the vector into the body's launch-force slot (`+0x21C..+0x224`), start (`+0x228`), duration (`+0x22C`), end (`+0x230`), and clears the walk slot.
The slot is applied in `0x6A45A0`/`0x6A8060` as `accel = F * (1/mass)` per substep while remaining time > 0 (mass = `body+0x27A`, a float; remaining time reduced by `dt_ms` per substep).
With a duration of D ms, `dv = F/M * D/1000` (m/s per m... see the arrow case: `F = v*M*1000` for D = 1 ms gives dv = v). So a jump of vertical impulse `Fz in [5000,10000]` gives `vz = Fz/M * D/1000`. The duration argument D of the jump call and `unit+0x237` (take-off delay ms) were not resolved: the disassembly at `0x503138..0x503158` pushes only start and vec, so D is an earlier register/stack argument not read.
**CONFIDENCE:** strong-inference (mechanism confirmed, numeric D and `+0x237` unresolved; need one runtime read or the caller `0x437B60` input of `+0x237`).

### Knock-back slot (`0x6B12A0(body, vec, startMs, durationMs)`, callers `0x68EE50`, `0x6A45A0` internal)
Stores `vec` at `body+0x236..0x23E`, start `+0x242`, duration (float) `+0x246`, end `+0x24A`, flag `+0x24E = 0`, and `0x6AD980(handle, 1)` (wakes the body).
In `0x6A45A0` the slot (`c+0xF4`, remaining `c+0x104`; `c = body+0x142`) works exactly like the walk servo (`c+0x10E`, remaining `c+0x11E`): force = `(slotVec - horizontalVelocity) * (1 / dt)` (via `0x60CC90` subtract and `0x60CD00` scale with a hidden scale argument) on x and y only (**`F.z = 0`**), remaining time `-= dt_ms`. It sets `body+0x29E = 1` (knock-back active flag) and is **not gated** on the ground normal (the walk servo is gated on normal.z > 0.9). The slot vector is a **target horizontal velocity in m/s** held for the duration, not an additive impulse. While the knock-back slot is active it overrides the walk servo (`local_e8/local_ec` are assigned by the knock-back block after the walk block when `local_160 != 0`). Vertical motion is unaffected except for gravity.
**CONFIDENCE:** strong-inference (hidden scale args and the exact order of the walk/knock-back blocks come from the decompile; the pattern is symmetrical).

**GO SPEC (character substep, replacing the flat kinematic move):**
```go
const g = -9.81
const groundEps = 0.0015 // m
gh := groundHeight(poly, x, y) / 46.1   // nav plane or terrain, normal assumed (0,0,1)
if gh > z { vz = 0; z = gh; onGround = true } else if z <= gh+groundEps { onGround = true } else { onGround = false }
accelZ := g * gLevel
// horizontal: servo to walk velocity (if onGround), knock-back target velocity (any), no slope term
// no step limit, no max slope: any adjacent non-blocked poly is accepted
```

### `0x6A9570` wall slide
Not re-read (listed in the task but out of the time budget). Existing S07 text stands.

---

## Q2.21 Arrow and straight-flight projectile launch

**ANSWER (family table).** The projectile record is filled by `0x498E90` from the `THROWI` globals by family index `+0xC`. The `GAMEPLAY.RES {THROWI}` tags are read in `0x5525B0` in this order, one block of 10 tags per family: `<P>_TL, _DL, _M, _MXD, _MND, _FC, _TR, _AV, _GL, _ZE` with `<P>` = ARW, PROJ, EXPL, STM, STC, CAN. (Within blocks 4 to 6 the file order is `_TL, _DL, _M, _MXD, _MND, _TR, _FC, _AV, _GL, _ZE`: TR and FC swap.)
Family index -> prefix:

| idx | prefix | body type (`0x507FC0`) | action ids (`0x507FC0`) |
|-----|--------|--------------------|------------------|
| 0 | ARW (arrow) | 2 | 0xD, 0x10 |
| 1 | PROJ (projectile/ranged arrow) | 3 | 0xE, 0x11 |
| 2 | EXPL (explosive) | 4 | 0xF, 0x12 |
| 3 | STM (stone man) | 5 | derived from unit type `+0x177` |
| 4 | STC (stone car/trebuchet) | 5 | 0x14 |
| 5 | CAN (cannon) | 0x12 | 0x13 |
> 2026-12-12 correction: i51 corrects the column header: the values 0xD..0x14 are ammo item classes passed by `0x4EA700`, not action ids.

Record field (`0x498E90`) <- tag: `+0x32` <- TL (lifetime, ms), `+0x36` <- DL (planar travel-distance limit, not a delay; i33 section 1), `+0x3A` <- M (mass), `+0x3E` <- MXD (max distance), `+0x42` <- MND (min distance), `+0x46` <- TR, `+0x4A` <- FC (force constant), `+0x4E` <- AV (average velocity), `+0x52` <- GL (gravity level). ZE is stored separately (`DAT_00A39D8C` etc.) and is only used in the loader's derived values (`d48 = sqrt(2*GL*9.81*ZE/46.1)`, `d30 = ftol(...)`, with `GL == 0 -> d48 = 0, d30 = TL`). Those derived values were not traced further.

**Launch (live code is `0x5133E0`; `0x4945C0` is a stale duplicate that has no code callers, only a call from the CRT-adjacent region `0x7C7AB0`, and its family cases do not match `0x498E90`. Do not use its floors.)**

> Correction 2026-12-13 (i57 Q3b, [C]): `0x4945C0` is not dead: the non-hero shooter aim in `0x7C7AB0` case 0x32 (family 0) and case 0x30 (family 1) calls it, and it switches on the family and calls `0x496D40` with that family's GAMEPLAY.RES globals (family 0: ARW_M, ARW_MXD, ARW_MND, ARW_AV, ARW_GL, floor 0). "Stale duplicate" holds only for the projectile launch path (`0x5133E0` is the live one there).
`0x5133E0(proj, targetHandle, dirVec(param_3), yaw(param_4), pitch(param_5), ox, oy, oz)`:
1. Spawn point = the unit's weapon socket (`0x5AC7E0`/`0x60EF80` model matrix) + (ox, oy, oz) (+ extra for hero types 4/5).
2. Per family:
   - **Family 0 (arrow): straight flight, no solver.** `force = dirVec * rec.+0x4A (ARW_FC)`; `launchSlot(vec = force, start = nowMs, duration = 100 ms)` (the call `0x6B11A0(&force, DAT_00A500BA, 100)`). The initial heading is `atan2(dir)/0.0174` etc. (`_DAT_009cf884` = 0x3C8EFA35 = 0.017453 deg-to-rad). Gravity then acts normally (`-9.81 * ARW_GL`, `0x6A8060`). So arrows are a 100 ms push, then free flight: `v0 = (FC/M) * 0.1 s` if `dirVec` is a unit vector. (`dirVec` is built by the caller `0x431480`; its normalisation was not read.)
   - **Families 1, 2 (PROJ, EXPL) and 3, 4, 5 (STM, STC, CAN) with a unit target** (`unit+0x2DB`, else `unit+0x2DD` entity): aim at the target through the ballistic solver `0x496D40` with `(M, MXD, MND, AV, GL)` = record `(+0x3A, +0x3E, +0x42, +0x4E, +0x52)` and `launchSlot duration = 1 ms`. The min-elevation floor argument is **0.25 (`0x3E800000`) for families 1, 2** and **0.1 (`0x3DCCCCCD`) for families 3, 4, 5**. Family 0 has no floor because it does not use the solver. (This corrects g3: the floor list 0, 0.25, 0.25, 0, 0.25, 0.1 came from the stale `0x4945C0`; the live values are -, 0.25, 0.25, 0.1, 0.1, 0.1.)
   - **Aiming noise:** for families 1, 2, when `dist(spawn, target) > 300.0` (`_DAT_009D7280` = 0x43960000), the target point gets `+ rand` in x and y from `0x512130()` (a random short, per axis). The z of the target is raised by `unit.height(+0x109, short) * 0.8` (`_DAT_009D727C` = 0x3F4CCCCD). If the target is a moving unit and the shot direction deviates from its velocity direction by `dot < 0.9`, a lead step is added (a second solver call with the target point offset by `|d| * normalised target velocity`, plus the same random x/y). Targets that are entities (not units) use the model height `+0x40` (or the bbox for `+0x1E9` types 1/2/3) as the z offset.
   - **No target** (target handle 0 or invalid): fallback `force = dirVec * rec.+0x4A (FC)`, duration 1 ms (for 1,2,3,4,5; `_DAT_009D7270` (double 0.1) is added to the pitch for families 1/2).
   - Then `0x6AF370` attaches the body (type from the table above, mass `+0x3A`), `0x6B11A0(&force, nowMs, 1)`, `0x687500(rec.+0x32)` sets the projectile lifetime (TL, ms). Family 0 additionally plays sound "ARROW".
3. `GL = 0` guard: the loader only guards the derived values (see above). In the solver `0x496D40` there is **no divide-by-zero guard** on GL: `local_34 = (GL*9.81*t^2/2 + dz) / t` with `GL = 0` is just a straight line (no division by GL), so there is no problem. The `while (vz0 < floorTerm)` retry loop with `GL = 0` and a target above the shooter would increase `t` by 0.2 s steps (`_DAT_009CFBB4` = 0x3E4CCCCD = 0.2) until the elevation condition holds; for a flat shot it ends at once. Solver constants: `_DAT_009D72A8` = 0x44480000 = 800.0, `_DAT_009D72A4` = 1.5, `_DAT_009D72A0` = -1.5: `floorTerm = floorArg` if `range >= 800`, else `1.5 * range / 800 - 1.5` (that is, the required minimum is a function of range; `local_40`). The solver starts `t = 0.1` and adds 0.2 per retry. (This matches S07 §4.1.)

**Per-step flight and hit detection (`0x6A8060`, lines 440-545).** After integration, for the segment from the previous position `P0 = body+0xC0 (m)` to the new `P1` (in world units = m * 46.1):
1. Unit test `0x68DE40(world, body, P0*46.1, move = (P1-P0)*46.1, &tHit)` returns the first unit-body hit. The shooter itself (`proj+0x2E`) is ignored. A hit is ignored (and the projectile keeps flying, `body+0x298 = 0`) if the unit is dead/non-hittable (`0x5094D0(unitId) == 0`), the hit body type is 9, or the unit's action is one of 0x40, 0x41, 0x42 (knocked down), 0x3C, 0x29, 0x4E.
2. Wall/object test `0x693750(body, P0*46.1, move, &tWall)`.
3. If a unit was hit and (no wall hit or `tHit >= tWall` fails, i.e. `wall == 0 || tWall < tUnit`... as coded: `unit != 0 && (wall == 0 || tUnit < tWall)`) and `0x514C40(proj, unit)` returns true -> projectile ends (damage trigger, below). If a wall/object was hit -> `0x4FBC90(wallObj)` (impact handler) and the projectile ends.
4. Terrain: air flag `ctrl+0x35` = 1 normally; if the ground height (`0x4C7B70`) at the new xy is `>= z` (z at or below ground), the flag goes to 0 (landed). Landing is handled by the caller (projectile stops/sticks).

**Damage trigger (`0x514C40(proj, targetBody)`):** valid if the target is a unit body (body kind 0xB or 0xC) and the **projectile height is below the target top**: `projZ < unit.z(+0x2C) + unit.height(+0x109 short)`. Then by family: 0, 1 -> hit event `0x4EEF00(kind 2, 1, attackerId, ..., value = rec.+0x46 (TR))` (arrow/projectile damage), family 2 -> two area events (kind 0x2000, radius events) plus a random sound "EXPLOSIVEHIT1/2/3" (`rand(3)`), families 3, 4, 5 -> "CANNONHL" plus events of kind 0x40. Then `0x4E6FB0` (destroy projectile). For hits on a type-1 body (entity/object rather than unit) the same events go to it with its own record.
**Life time:** `rec.+0x32` (TL, ms) through `0x687500` (strong-inference; the consumer was not decompiled).

**CONFIDENCE:** confirmed for the family mapping, tag order, force/duration split (100 ms vs 1 ms), floors 0.25/0.1, hit test order and the z gate. Strong-inference for lifetime use of TL and for `dirVec` normalisation. Unresolved: exact accuracy spread of family 0 (arrows have none in `0x5133E0`; any spread comes from the shooter's aim direction before this call, `0x431480`).

**GO SPEC:**
```go
// launch (per projectile family f; rec from THROWI block f)
switch f {
case 0: // arrow
    F := dir.Scale(rec.FC)                 // dir unit vector from caller
    applyLaunchForce(F, startMs=now, durMs=100)
default: // 1..5
    floor := 0.25; if f >= 3 { floor = 0.1 }
    if target != nil {
        tp := target.Pos; tp.Z += unitHeight*0.8
        if f is 1 or 2 && dist(spawn,tp) > 300 { tp.X += rand16(); tp.Y += rand16() }   // random shorts via 0x512130
        F := solve(spawn, tp, rec.M, rec.MXD, rec.AV, rec.GL, floor, rec.FC?) // 0x496D40, already in Go
        // lead: if target moving and dot(dirToTarget, targetVelDir) < 0.9, re-solve at tp' = tp + |tp-spawn_target|*vdir (+ random again)
        applyLaunchForce(F, now, 1)
    } else {
        applyLaunchForce(dir.Scale(rec.FC), now, 1)
    }
}
// body accel = F/rec.M while remaining ms > 0; gravity -9.81*rec.GL; no drag; substeps 2.0 (type 2) else 5.0 ms
// hit: segment test units then walls; skip shooter, dead units, actions {0x40,0x41,0x42,0x3C,0x29,0x4E}, body type 9;
// damage if projZ < unit.z + unit.height; remove projectile; lifetime rec.TL ms.
```

> Correction 2026-12-13 (i56 Q3a, [C]): the "lead" re-solve in the pseudocode above is not a velocity lead. When dist > 300 and the dot of the solved horizontal velocity with the shooter facing (shooter +0x2F5 -> +0x8C -> matrix `_11`, `_12`) is below 0.9 (`0x9CF83C`), the target point is replaced by `base + |noisy target - base| * facing` (base = shooter position, z += type +0x109 * 0.8), with new x/y noise, and the solve runs again. Item targets (+0x2DD) take the same path; families 3-5 add a z offset by type +0x1E9 and have no noise.
(`MXD`, `MND`, `AV`, `GL`, `M` as in `0x496D40(.., param_8 = M, param_9 = MXD, param_10 = MND (unused), param_11 = AV, param_12 = GL, floor)`.)

---

## Q3.25 Model-footprint lookup `0x4A2B20`

**ANSWER.** `0x4A2B20(array, count, id)` is a linear search over fixed-size records, stride **0x34 (52) bytes**:
```
if id == 0 return null
for i in 0..count-1: if rec[i].+0x00 == id || rec[i].+0x04 == id { return &rec[i] }
return null
```
The array lives in the physics world object (`0xA570A8`): `array = world+0x58E` (= `DAT_00A57636`), `count = world+0xB0A` (= `DAT_00A57BB2`), so at most (0xB0A - 0x58E) / 0x34 = 26 records. The `id` is the polygon's model reference (`poly+0x6C`, or the model id kept in the unit/body at `+0xD0`).

**Record layout (stride 0x34), deduced from all readers (`0x6AAE70`, `0x6ADFD0`, `0x6AE8E0`, `0x6AC050`, `0x6718C0`, `0x671CB0`, `0x671FB0`):**

| off | type | meaning |
|-----|------|---------|
| 0x00 | i32 | model id A (the nav-model handle used for the "layer 0"/primary side) |
| 0x04 | i32 | model id B (alternate handle; `0x6AAC10(flag)` returns A or B, preferring the non-zero one) |
| 0x08 | i32 | local-origin X offset (integer) |
| 0x0C | i32 | local-origin Y offset (integer) |
| 0x10 | f32 | origin X (world-to-local subtract in `0x6AAE70`, `0x6AE8E0`) |
| 0x14 | f32 | origin Y |
| 0x18 | ? | not read by anything seen (padding or rotation) |
| 0x1C | f32 | world bbox minX |
| 0x20 | f32 | world bbox minY |
| 0x24 | f32 | world bbox minZ (compared with the query z, `0x6AAE70`) |
| 0x28 | f32 | world bbox maxX |
| 0x2C | f32 | world bbox maxY |
| 0x30 | f32 | world bbox maxZ |

Local coordinates of a world point for polygon queries: `local = world - (rec.+0x10, rec.+0x14)` (floats; used in `0x6AAE70`/`0x6AE8E0`) or `- (rec.+0x08, +0x0C)` (ints; used in `0x6ADFD0`/`0x6AE2A0` and in the wall test).
The records are placed-model instances (movable structures that carry their own nav polygons). The writer (instance registration) was not located (the array is filled through `this+0x58E`, so no static xref exists; `0x4797A0` loads `map\sample.pfd` and `0x6AD270`/`0x68DBF0` set up the world, but neither writes the records directly). The bbox fields are inferred from their use as an overlap test; the record is written elsewhere. **Strong-inference for field meanings; confirmed for stride 0x34, the id match on +0 or +4, and the offsets used.**

**Pass-through rule (`0x6718C0` and its copies `0x671CB0`, `0x671FB0`), restated precisely.** For a wall side (no neighbour, or neighbour poly `state == 1`) with `d2 = distSqPointSegment < radius^2`:
```
m := lookup(poly.modelRef)            // 0x4A2B20 over the world records
if m == nil: return false             // blocks
if a.x == b.x (vertical edge):   allowed iff a.x == m.f1C - m.i08  || a.x == m.f28 - m.i08   (floats compared against int ax; ax converted to float)
elif a.y == b.y (horizontal edge): allowed iff a.y == m.f20 - m.i0C  || a.y == m.f2C - m.i0C
else (diagonal): return false         // blocks
// not allowed -> return false (blocks)
```
So within the radius, a wall side is tolerated only when it lies exactly on the axis-aligned footprint rectangle of its own model (the record's bbox in the polygon's local frame `bbox - intOffset`): the unit may touch a model's own outer wall. Anything else within `radius` blocks.

**GO SPEC (`internal/world` Contains):**
```go
type ModelRec struct { IDA, IDB int32; OffI [2]int32; OffF [2]float32; BBox [6]float32 /* minX,minY,minZ,maxX,maxY,maxZ at +1C,+20,+24,+28,+2C,+30 */ }
func findModel(recs []ModelRec, id int32) *ModelRec { if id==0 {return nil}; for i := range recs { if recs[i].IDA==id || recs[i].IDB==id { return &recs[i] } }; return nil }
// wall side within radius:
m := findModel(recs, poly.ModelRef); if m == nil { return false }
switch {
case ax == bx: ok = float32(ax) == m.BBox[0]-float32(m.OffI[0]) || float32(ax) == m.BBox[3]-float32(m.OffI[0])
case ay == by: ok = float32(ay) == m.BBox[1]-float32(m.OffI[1]) || float32(ay) == m.BBox[4]-float32(m.OffI[1])
default: ok = false
}
if !ok { return false }
```
Until model records exist in Go (they come from the level/scenario instance data, not the `.pfd`), keep the conservative rule: nil model -> every wall within radius blocks.

---

## Summary of confidence

| Item | Status |
|------|--------|
| Q2.23 threshold = double 3.0 deg, snap + stall; hero 30 deg/call | confirmed |
| Q2.22 ground snap (hard snap up, 0.0015 m on-ground epsilon, gravity -9.81*g_level, no step limit) | confirmed |
| Q2.22 no slope effect (normal forced to (0,0,1) when nz > 0) | confirmed (code); data assumption: no downward-facing polys |
| Q2.22 knock-back slot = target horizontal velocity (m/s) for duration | strong-inference |
| Q2.22 jump impulse duration D and `unit+0x237` | unresolved |
| Q2.21 family map ARW/PROJ/EXPL/STM/STC/CAN = 0..5; arrow = 100 ms force `dir*FC`; floors 0.25 (1,2), 0.1 (3,4,5) | confirmed |
| Q2.21 hit test order, z gate, damage events | confirmed (structure); TL lifetime consumer strong-inference |
| Q3.25 record stride/search | confirmed; field meanings strong-inference; writer not found |

Open follow-ups: `0x6A9570` repeat-step details, the jump launch duration, the instance-record writer (to know where the Go side gets bbox/offset data), the `dirVec` normalisation in `0x431480`.
