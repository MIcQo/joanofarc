# g3-movement: movement / physics / nav (Ghidra, joan.exe)

All addresses are VAs in joan.exe. Method: headless Ghidra decompile and disassembly. "Body" below means the record of the original's own physics engine (see Q2.11). Nothing was run.

## NEW discoveries (contradict or extend the docs)

1. **There IS a rigid-body-style physics engine** (`0x6A....`). It is in `0x6AD660` (per-frame driver), `0x6A8060` (projectile bodies), `0x6A45A0` (character bodies) and `0x6A9570` (wall slide). S07 and 03-game-systems say "there is no general rigid-body physics [S]". That is wrong for movement. Characters, arrows and stones are all integrated by it. Positions are in **metres**, converted with `×46.1` (`0x9CF780` = 0x42386666) to world units. Velocities are in m/s. Time is **real milliseconds** from the game clock (`0xA500BA`), not a fixed per-tick constant.
2. **`0x553AA0` is NOT the projectile step.** It is a scenario/object-script loader. The projectile step is `0x6A8060`.
3. **Unit speeds are m/s, not units per tick.** Walk speed in world units per second is `WalkSpeed × 1.3 × dexFactor × 46.1`. For WalkSpeed 3 that is about 180 u/s, about 6.0 units per 33 ms tick. The Go `physics.Speed` (3 units/tick) is about 2× too slow. See Q2.11.
4. **The spatial index is a median-split AABB tree.** It is built by `0x6747A0` (`pathsp.cpp`). The "highest polygon id wins" rule in Go is wrong: the winner is the last matching leaf in tree DFS order (Q3.17).
5. **Launch-solver min-elevation floors:** `0x4945C0` passes a floor per family index 0..5. The values are 0, 0.25, 0.25, 0, 0.25 and **0.1** (`0x3dcccccd`). The docs only knew 0 and 0.25. Family 5 uses 0.1.
6. `JUMPMIND` (`0xA33748`) is **dead**. It is written once and never read. `TURN_ANG` is only read in the hero direct-control function `0x43DAB0`. `CHAINPRO` is read only in `0x438820`.
7. `REACH_DT` (`DAT_00A3CC28`) = waypoint arrival radius in world units. `FELL_DUR` (`DAT_00A3CC88`) = knocked-down duration in ms. `MINDEXS` / `MAXDEXS` (`DAT_00A3CD00` / `DAT_00A3CBDC`) = dexterity bounds for the speed bonus.

---

## Q2.11 Movement integrator

### 2.11a Projectile per-tick step (`0x6A8060`, called from `0x6AD660`)

**ANSWER:** confirmed-by-code. The Go constant-gravity step is right in form. These are the exact constants and semantics.
- **Driver.** `0x6AD660` runs once per frame. `dt_ms = DAT_00A500BA − body.lastTime(+0x586)`. Bodies with type 2, 3, 4, 5 or 0x12 go to `0x6A8060`. These are the projectile families, set in `0x507FC0`: family 0 → type 2, 1 → 3, 2 → 4, 3 or 4 → 5, 5 → 0x12. All other bodies go to the character integrator `0x6A45A0`.
- **Substeps.** If `dt_ms > cap` (cap = 2.0 for type 2, else 5.0), the frame is split into `cap` substeps of `dt = dt_ms·0.001/cap` seconds. Otherwise it runs `dt_ms` substeps of 1 ms. Each substep is:
  - `F = (0, 0, G · GL)` with **G = −9.81** (`0x9DD75C` = 0xC11CF5C3). `GL` is the family `THROWI` GL value (`DAT_00A39CFC` etc.). Z is up, in metres.
  - Plus a launch force `+0xDA`. It is applied while its remaining time `+0xEA` > 0, as `accel = F/mass` (`mass = body+0x27A`). The remaining time is reduced by `dt·1000` per substep.
  - `v_new = v_old + F·dt` (the damping coefficient is 0 for projectile types).
  - `pos += 0.5·(v_old + v_new)·dt`. This is the exact constant-acceleration update, so Go's closed-form parabola is equivalent.
  - **There is no drag** for types 2..5 and 0x12. Drag (0.3, `0x3E99999A`) is only added for bodies outside that set.
- **Launch.** The solver's stored value is `v·M·1000`. It is a force applied for 1 ms: `accel = F/M`, so Δv = v. Go's "initial velocity = v" is correct.
- **After the step.** Collision with units (`0x68DE40`) and walls (`0x693750`) is tested on the segment `[pos_old, pos_new]`. Terrain contact compares the ground height (`0x4C7B70`, the same parity-diagonal plane as S07 §3.3) against z. A hit calls the hit handler `0x4FBC90` and ends the flight.
- **GO CHANGE** (`internal/physics/projectile.go`): none for the step. Check these constants.
  - Gravity = `-9.81 * GL` m/s² in metres, with 46.1 units/m.
  - Launch min-elevation floors by family index (`0x4945C0`): 0 → 0, 1 → 0.25, 2 → 0.25, 3 → 0, 4 → 0.25, 5 → 0.1.
  - Family index → body type mapping as above.
  - Family-index to family-name mapping was **not** resolved. It needs the `THROWI` loader `0x5525B0` order. S07 §4.1 says the floor is "0 for arrows". Verify that family 5 (0.1) is not an arrow or generic projectile.

### 2.11b Straight-flight / arrow launch path

Not resolved separately. Arrows go through the same solver call `0x496D40` at `0x4945C0` case 0 (floor 0), and through `0x5133E0` (six more calls). With `AV = 0` and `GL = 0` the divide-by-zero guard was not examined. Family 0 uses a body with `GL = DAT_00A39CFC`, so if that is 0 there is no gravity and the flight is straight. **Confidence: unresolved** for the exact `FC` use.

### 2.11c Character movement: acceleration, speed, turning, slopes

**ANSWER:** confirmed-by-code for the speed formula and the integrator model. Strong-inference for turn behaviour. Not decoded for slope details.

**Speed selection** (`0x52DAA0`, the walk/move-to function). The unit-def floats read by loader `0x525080` are, in file order, `+0x9C` Walk, `+0xA0` Run, `+0xA4` ShiftLeft, `+0xA8` ShiftRight, `+0xAC` ShiftBack. Raw values, no scaling. Action id (`unit+0x215`) → base speed:

| action | base speed (m/s) |
|--------|------------------|
| 9 | 1.0 |
| 10 (walk) | WalkSpeed |
| 11 (run) | RunSpeed |
| 14, 17-20 | ShiftLeft (`+0xA4`) |
| 15 | ShiftRight (`+0xA8`) |
| 16 | ShiftBack (`+0xAC`) |
| 0x44 | 3.0 |
| 0x45 | −3.0 |
| 0x46 | 5.0 |

Then, in order:
1. For actions other than 14/15/16, apply the dexterity bonus. Let `dex = short at unit+0x157`, using the unit itself, or the leader (`0x4216D0`) when one exists. If `dex > MINDEXS`: `speed *= 1 + (min(dex, MAXDEXS) − MINDEXS)/(MAXDEXS − MINDEXS)`.
2. If `unit+0x102` is non-zero (AI-driven move), `speed *= AI_MOVE` (`_DAT_00A3CC70`, 1.2).
3. `speed *= 1.3` (`_DAT_009D51E8` = 0x3FA66666).
4. **Player-side units** (`0x428B70` ≠ 0) get extra tweaks when `unit+0x22 ≥ 2`. For `+0x22 == 2` and `speed < 9.0` (`0x9D5334` = 0x41A00000 is 20.0; the test is `< 20.0`), `speed *= 1.4` (`0x9D7494`). Otherwise `*= 1.8` (`0x9D7498`). The branch structure is partly lost in the decompile. Treat as [S].
5. **Arrival clamp:** let `distM = dist_to_next_waypoint / 46.1`. If `distM·1000/tickMs ≤ speed`, then `speed = distM·1000/tickMs`. `tickMs` is `DAT_00A500BE`. The unit therefore lands exactly on the waypoint in one tick.

**Velocity set.** `vel = speed·(cos h, sin h, 0)`, in m/s, with h the unit heading (`+0x1E`, degrees). It is stored by `0x6B10A0(body, vel, startMs = DAT_A500BA, durationMs = DAT_A500BE)` into body `+0x250`, with the remaining time at `+0x260`. This is a **velocity servo**, not an acceleration ramp. In `0x6A45A0`, while the slot is active and the ground normal z > 0.9 (`0x9CF83C`), the force is `(vel − v_horizontal)/dt`. Each substep the horizontal velocity is driven to `vel` apart from a small ground-friction term. That term is `d = 0.5·μ·|n·g|·dt`, with μ from `0x6AA9E0` (0.9 moving, 1.0 stopped, 0 for other body kinds). The update is `v = ((1−d)·v + F·dt)/(1+d)`, so steady state is about `vel/(1+2d)` (≈ 0.98–0.99 · `vel`).
→ **There is no acceleration phase.** A walking unit reaches full speed within one frame and stops within one frame (the timer expires and horizontal velocity decays through friction `d`).

**Gravity and ground.** Gravity −9.81·`g_level` on z. `g_level` is body `+0xB16` (`0x6AABB0`) or unit `+0x243`. The body is clamped to the ground height `local_c8` via `0x6ADFD0` / `0x6AE2A0`, which are not read. In `0x6A45A0` there is a ≈0.0015 m tolerance (`0x9DD760`) and a ≈0.0217 (1/46.1) scale (`0x9DD768`). The per-substep position update is the same trapezoid as the projectile's. Wall sliding is `0x6A9570`:
- It segment-tests the move against the nav polygon edges (`0x664C60`) or `0x671FB0` (radius test).
- If blocked, it tries rotating the move direction in ±0.01 rad increments (fixed step `+0.2` rad, `0x9CFBB4`) until a free direction is found. It stops when the angle exceeds `_DAT_00A6A4E8/2`. The new direction must satisfy `dot ≥ 0` with the intended direction.
- Then it tries a ×2, ×3 … stepped distance (cap 100 steps) while the step is below `0x9DD780` units. Details of the repeated step were not fully read.

**Turning on foot.**
- In `0x52DAA0` the heading toward the waypoint is `atan2(dy, dx)` in degrees (0 = +X). Units are not rate-limited there: it sets the heading directly via `0x50ABD0`, unless the error exceeds `_DAT_009D0758`. In that case it sets velocity to zero and returns (a turn-in-place; the turn animation changes the heading elsewhere). Value of `0x9D0758` not read.
- Hero direct control (`0x43DAB0`, mode `*(int *)(…+0x10) == 3`): the heading turns toward the camera-relative input angle by at most **`TURN_ANG` (6.0) degrees per call**, with `0x427D60` = |angle difference|.

**GO CHANGE** (`internal/physics/movement.go`, `Speed`, `Mover`, `Drive`):
- Replace the per-tick constant with a per-**second** speed in m/s: `v = base(action) × 1.3 × dexFactor × (AI_MOVE if AI)`. Move per tick `v·46.1·dtSeconds`, with dt the real tick ms (33/33/34 → 0.033…). WalkSpeed 3 gives 3.9 m/s = 179.8 u/s ≈ 5.99 u/tick. RunSpeed 5 gives 6.5 m/s = 299.7 u/s ≈ 9.99 u/tick.
- Remove any acceleration. Apply an arrival clamp (never overshoot the waypoint in a tick).
- Waypoint switch radius = `REACH_DT` (`DAT_00A3CC28`, in world units, from `GAMEPLAY.RES`). The `0x52DAA0` loop advances the route index when `dist² < r²`. `r` = `REACH_DT·5` for the intermediate waypoint of a long path, `·2` for the last, `·10` in the player-side variant. Which of the two blocks applies depends on `0x430190` and the unit type, so treat as [S]. (Corrected by i30e R1: there is no player-side split. With M = mounted or type class 8 and S = `unit+0x22`: not M and S <= 1 uses `REACH_DT` for every waypoint; not M with S >= 2, or M with S <= 1, uses x5 intermediate and x2 last; M with S >= 2 uses x10 intermediate and x2 last; task 15 uses x1 for the last.)
- Steady-state friction factor ≈ 0.985 (negligible; optional).

**Open (Q2.11 remainder):** the ground-snap formulas of `0x6ADFD0` / `0x6AE2A0` (slope handling), the jump impulse application `+0x359`, and the `0x9D0758` turn threshold were not read.

---

## Q3.17 remainder

### 3.17a Radius > 0 wall-clearance test (`0x6718C0`, recursion `0x671CB0`)

**ANSWER:** confirmed-by-code. Signature `0x6718C0(poly, x, y, radius, ignoreBlocked)`:

1. If `!ignoreBlocked` and `poly.state(+0x20) == 1` → false.
2. Bounding box: `minX ≤ x ≤ maxX` and `minY ≤ y ≤ maxY`, with ints converted to float. The poly ints are at `+0x08 minX`, `+0x0C minY`, `+0x10 minZ`, `+0x14 maxX`, `+0x18 maxY`, `+0x1C maxZ`. Z is not tested here.
3. For each side k (vertex k to vertex k+1 mod n): `cross = (x−ax)·(by−ay) − (y−ay)·(bx−ax)`. If `cross > 0` → false. Edge points count as inside (the same as the doc).
4. Radius clearance (only when `radius > 0`). Per side, with `nb = poly.neighbour[k]` (array at `+0x34`, 0 = none) and `d² = 0x664D70(a, b, p)` (squared point-to-segment distance; it clamps to the endpoints, using the nearer endpoint's squared distance, else cross²/len²):
   - **Side with a passable neighbour** (`nb != 0` and `nb.state != 1`): if `d² < radius²`, increment the global stamp `DAT_00A57632`, set `poly.visited(+0x2C) = stamp`, and call `0x671CB0(x, y, stamp, radius)` on the neighbour (`0x671CB0` is the same walk over a polygon, which skips if `visited == stamp`). Any false result → the whole test is false.
   - **Wall side** (no neighbour, or the neighbour is blocked): if `d² < radius²`, then look up `m = 0x4A2B20(&DAT_00A57636, DAT_00A57BB2, poly.modelRef(+0x6C))`. If `m` is null → false. If the edge is vertical (`ax == bx`), it is allowed only when `ax` equals `m.f[0x1C] − m.i[8]` or `m.f[0x28] − m.i[8]`; any other vertical wall edge → false. If the edge is horizontal (`ay == by`), it is allowed only when `ay` equals `m.f[0x20] − m.i[0xC]` or `m.f[0x2C] − m.i[0xC]`. A **diagonal** wall edge → false. Meaning: wall edges that are not exactly the axis-aligned footprint boundary of the polygon's model block the unit if within `radius`.
   - If `radius ≤ 0` all sides skip step 4.
5. All checks passed → true.

The same logic, for polygons whose class is 1 and "wall" sides, is repeated in `0x671FB0` (segment test used by `0x6A9570`).

**GO CHANGE** (`internal/world/nav.go`, `Contains`): add the radius argument. Implement `0x664D70` as the point-segment squared distance. `radius < 200` stays "0" for the search per S07 §3.2, but `Contains(r > 0)` as above. The model-footprint exception needs the model's bounding box (instance record at `0x4A2B20`, not decoded). A conservative Go version treats every wall side within `radius` as blocking except when `ax == bx` or `ay == by` and the edge lies on the model's bbox edge. If the bbox is unavailable, treat all walls as blocking.

### 3.17b Spatial index order (`0x66C020`, `0x66C710`, tree built by `0x6747A0`)

**ANSWER:** confirmed-by-code. **S07 and the Go port (highest polygon id, nearest centroid) are wrong in detail.**

> **Correction 2026-12-13 (i55 Q3):** the partition comparator uses the box built from the centroid min/max (not the node polygon box), so both sides are always non-empty and the "no guard" remark below is a case that cannot occur. The FindPolygon query box is q0 = (ftol(x-1), ftol(y-1), ftol(z-17)), q1 = (ftol(x+1), ftol(y+1), ftol(z+17)) with the radius used only by 0x6718C0. NearestPolygon has no state test: blocked polygons are candidates. See [i55](i55-open-rules.md).

**Tree build** (`0x6745E0` → `0x6747A0(parent, 0, n)`): lazily on the first query.
- Elements = polygons 1..n in id order (array index i−1). Node bbox = union of the element bboxes.
- Centroid of a polygon = `((min+max)/2` per axis, C integer division`)`. Node centroid range `d` = (max − min) of the centroids per axis.
- Axis: `if (dx < dy || dx < dz) axis = (dy < dz) ? 2 : 1 else axis = 0`.
- Leaf: when the count is 1 (leaf holds exactly that polygon; inner nodes hold none).
- Otherwise split. If all three centroid extents are 0: `mid = (lo+hi)/2`. Else partition with `0x674FC0`: scan `i` from 0, for the element at `i` compute `c = 2·centroid[axis] − (nodeMin[axis] + nodeMax[axis])`. If `c < 0` keep it and `i++`. Otherwise swap it with the last unprocessed element and shrink the count (the swapped-in element is re-tested at the same `i`). The returned count is the size of the lower half. Child 1 = `[lo, lo+count)`, child 2 = `[lo+count, hi)`. This is an unstable in-place partition, so element order inside halves depends on the swaps.
- If a partition puts everything on one side the recursion degenerates (no guard was seen). It evidently does not happen in the shipped `.pfd` files.

**Containing-polygon query `0x66C020(x, y, z, radius?, flag)`:**
1. Gather candidates with `0x6752C0`. Visit a node if, per axis, the query box overlaps the node box using `(nodeMin ≤ q0 ≤ nodeMax) || (q0 ≤ nodeMin ≤ q1)`. Visit **node first, then child 1, then child 2**, appending leaf polygons to a list.
2. Iterate the list **from the last element to the first**. For each polygon call `0x6718C0(x, y, radius, flag=0)`. On a hit, compute the ground height (`0x664180` → `iVar2 = ftol(height)`) and return the polygon if `iVar2 − 16 ≤ z ≤ iVar2 + 16` (both inclusive).
3. So the winner is the **last matching leaf in DFS order**, not the highest id.

**Nearest polygon `0x66C710(x, y)`:** depth-first search over the tree with the best distance starting at `0x7FFFFFFF` and best = none.
- Node distance `0x663AD0` = squared point-to-box distance in x/y (ints).
- A node is visited only if its box distance `≤ best` so far.
- At a leaf the polygon's distance is `ftol(0x6730D0)`, the minimum over all sides of the point-to-segment squared distance (`0x664D70`). It replaces the best only if `best == none || d < best` (strictly smaller, so earlier-visited wins ties).
- Visit order: the node's own polygon, then the child with the smaller box distance first. If child 2's distance `<` child 1's, visit child 2 first, else child 1 first.
- Returns the polygon id (0 if none).

**GO CHANGE** (`internal/world/nav.go`, `FindPolygon` / `NearestPolygon`):
- Replace "highest id" with the DFS-leaf order above. Simplest is to build the identical tree. Or, if there are overlaps, pick the matching polygon appearing latest in DFS preorder.
- `NearestPolygon`: use min over sides of the squared point-to-segment distance. Not the vertex centroid.
- `FindPolygon` z test: `floor`-like truncation of the ground height (`ftol` = truncate toward zero), then `h−16 ≤ z ≤ h+16`.

---

## Q2.12 remainder

| Key | Global | Units / semantics | Confidence |
|-----|--------|-------------------|------------|
| `CLB_IDLE` | `_DAT_00A3CCE8` | **Milliseconds on the game clock** (`DAT_00A500BA`). `unit+0x20F` holds a timestamp. `0x500BA0` returns "ready/idle" only when `now ≥ stamp + CLB_IDLE`. `0x518B90` clears the stamp once `stamp + CLB_IDLE < now`. Read by `0x500BA0` and `0x518B90`. | confirmed-by-code |
| `LD_FM_DT` | `_DAT_00A3CC74` | **Squared distance in world units** (compared against `dx²+dy²` of the unit and its leader). Readers: `0x4FA0F0`, `0x45DE50`, `0x4BE770`. Followers within this squared distance of the leader stop or hold formation. | confirmed-by-code for squared-distance units; role [S] |
| `JUMPMAXD` | `DAT_00A3374C` | Milliseconds of jump-button hold. In `0x437B60`: `vertical = 5000·min(hold, JUMPMAXD)/JUMPMAXD + 5000` (constant `0x9CFC34` = 5000.0), stored at `unit.ctrl+0x361`. So jump impulse ranges 5000 (tap) to 10000 (full hold). Other readers: `0x4343E0`, `0x432D30`, `0x430480`. | confirmed-by-code |
| `JUMPMIND` | `_DAT_00A33748` | **Dead**, never read. | confirmed-by-code |
| `CHAINPRO` | `_DAT_00A33744` | Read only by `0x438820` (combo window). The existing docs' formula stands. | strong-inference |
| `INVC_DUR` | `DAT_00A3CBE4` | Used in `0x501190`: when the action is a knock-down (`0x40, 0x41, 0x42, 0x4E`) and the unit's `+0x104` int (corrected by i30e; was written `+0x208`, the code indexes a `short*` by 0x82) is `> 3`, `+0x1DD` (invincibility timer) is raised to at least `INVC_DUR`. The unit is ms like all timers. | confirmed-by-code for the condition |
| `FELL_DUR` | `DAT_00A3CC88` | Knocked-down duration, ms. For knock-down actions `0x40, 0x41, 0x42, 0x4E`, `unit+0x1D1 = FELL_DUR/5 + rand(…)` (`0x590540`). | strong-inference |
| `REACH_DT` | `DAT_00A3CC28` | Waypoint arrival radius (world units), see Q2.11. | confirmed-by-code |
| `TURN_ANG` | `DAT_00A33740` | Degrees per call, hero direct-control turn clamp in `0x43DAB0`, see Q2.11. | confirmed-by-code |

**GO CHANGE:**
- Make `CLB_IDLE` and `INVC_DUR` millisecond timers against the game clock. If the Go clock is in ticks, convert with the real tick ms.
- Treat `LD_FM_DT` as squared distance (do not `sqrt`).
- Drop `JUMPMIND`.
- Jump vertical impulse = `5000 + 5000·min(holdMs, JUMPMAXD)/JUMPMAXD`. The units are the engine force units that go through `0x505CC0`. Its conversion to velocity was not read.
- Knock-down fall bands (`FALL_S` / `FALL_E`) are still per S09 §3.3. Knock-back motion itself is a timed force slot `+0x236..+0x24E` set by `0x6B12A0(body, vec, startMs, durationMs)`. It is applied as `accel = vec/dt` over `durationMs`, so Δv = vec. Impulse value × duration conventions are per caller (`0x5133E0`, `0x68EE50`), not decoded.

---

## Q3.18

Not attempted (low priority, needs a game-side test).

---

## Confidence summary

| ID | Status |
|----|--------|
| Q2.11 projectile step | resolved (confirmed-by-code) |
| Q2.11 character speed and integrator model | resolved (confirmed-by-code speed; strong-inference friction and turn) |
| Q2.11 arrow launch path | unresolved |
| Q2.11 slope and ground snap | unresolved (`0x6ADFD0` / `0x6AE2A0`) |
| Q3.17 radius test | resolved (model-footprint lookup `0x4A2B20` not decoded) |
| Q3.17 spatial index order | resolved (confirmed-by-code) |
| Q2.12 CLB_IDLE / LD_FM_DT / JUMP* / INVC_DUR | resolved |
| Q3.18 | not attempted |

Helper scripts (not part of the repo): `/private/tmp/claude-501/s/253830098305/scratchpad/agent3/Scan.java` and `scan.sh`. They find functions containing given operand scalars.
