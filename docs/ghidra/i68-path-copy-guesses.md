# i68: share-mode path copy guesses (0x6AC050 / 0x6736E0 / 0x505DD0)

Inputs: i66 Q1/Q2, i67 Q1/Q3a/Q3b, i55 Q1/Q3, i4 §armour, and the [H] comments in `internal/engine/path_share.go` and `internal/world/navwalk.go`.
Tools: `dq.py`, `dis.sh`, and a read-only grep of the shipped `unit/unit.res`.
Tags: [C] read from code with constants resolved; [S] strongly supported; [H] inferred; [PORT] a port-only choice. A tag on a bullet also covers its sub-bullets. EVIDENCE lists carry the CONFIDENCE of their section.

## Surprises first

1. [C] **Port regression: on attach the original sets A to the unit point P.** i66 Q2 already states "On attach, `A = P`" [C]. i67's pseudo-code omits it, and `copyGuidePath` does not implement it. This is a fact the port dropped, not a new finding about the original.
   - Re-checked in the decompile, l.188-192: `local_48 = 1; 0x66A380(&local_30)`.
   - Re-checked in dis 0x6AC28F..0x6AC296: `lea edx,[ebp-0x2c]` (P) is pushed, `lea ecx,[ebp-0x14]` (A), then `call 0x402C98`, which is `jmp 0x66A380` (`*this = *arg`, an int2 copy).
   - `last` is then set from A (l.115-116), so `last = P` as well.
   - [S] Impact on the port: the Go first cast starts at the shifted guide node A. The attach test uses the infinite line, so P can lie beyond the ends of [A, B].
     - When A is outside the unit's polygon and the cast misses it, the result is r == 2 with last == A: an empty copy and status 3.
     - Otherwise the walk proceeds, but the first appended points differ slightly.
2. [C] **`src` is the guide's whole planned list, not `[guidePos] + Remaining()`.** This settles i67 Q3a's [H] on `src[0]`.
   - Index 0 is the list header +0x1D, the start point stored when the list was built.
   - Indices 1..count are every node, including the ones already passed. The walker only advances an index (unit +0x1F3) and clears the list when that index reaches count.
3. [C] **A unit whose world node is unloaded is off-mesh.** Unloading zeroes body +0x212 / +0x20E (0x42AC40 → 0x449780 → 0x6AD450), so share mode fails its first gate (0x50AC20). The whole request is then normal, not just "no copy".
4. [C] **The original clears the unit's path before copying** (step 5, 0x422F10). The port keeps the old mover when the copy is empty.
5. [C] **Guide == unit is not excluded.** The step-5 clear empties unit +0x432, which is also `src`, so the copy is empty: status 3, and the unit stops. The port returns a normal request instead. Whether a share order can carry issuer == executor was not checked [H].
6. [C] **There is no iteration cap** in 0x6736E0 or in the copy loop. The port's `len(Polys)+2` guard is [PORT].

---

## Q1. Guide list `src[0]`

### ANSWER
- [C] **Guide**: `src = guide +0x432`, where guide = `0x41B3C0(param_7)`, the order issuer (order +0x36, i65). It is taken only when `0x428B70(param_7) == 0` (valid record).
- [C] **List layout** (path-list object: dynarr at +0..+0x19, header +0x1D):
  - `0x66E8A0()` = count (dynarr +0xC).
  - `0x66E8D0(0)` = `list + 0x1D`, the 9-dword start record (float xyz plus two int copies).
  - `0x66E8D0(k)`, 1 <= k <= count, = dynarr element `count + 1 - k` (`0x417200`, 1-based).
  - Append `0x66E870` = `0x5848D0(1, p)` inserts at dynarr slot 1 and shifts the rest up.
  - Net order: 0 = start, 1..count = nodes in walk order, count = goal. This matches `0x66E940()` = slot 1 = the last node, which the share step uses as the goal.
- [C] **The walker never drops nodes.**
  - 0x52DAA0 (l.351-485) only calls 0x66E8A0, 0x66E8D0 and 0x4EECA0 on the list.
  - It advances `unit+0x1F3` while the next node is within reach, and clears the list (0x4EECA0: count = 0) only when `+0x1F3 == count`.
  - The element delete 0x584A10 has no path caller except the list smoother inside the builder 0x66ECE0. The full caller list was checked; 0x4EEE10 is an element-freeing teardown loop, called from 0x471010 / 0x485F50 / 0x4EED80.
- [C] **Who writes `src[0]`.** 0x66E640 (clear, then `+0x1D = float(int x, int y, int z)` plus the int copies) is called by:
  - the planner 0x66CB40 (call 0x66CC8D), with the truncated plan start;
  - 0x505DD0 (0x5068D5, 0x507D44), the legged plan;
  - the track router 0x4D3790 (0x4D3995 / 0x4D3F95);
  - 0x4EC5F0 and 0x66E970.
  - Its arguments are ints, so **a planner-built start is integral** [C].
  - The share copy 0x6AC050 writes `dst+0x1D` = the unit's exact float position at copy time (l.80-91) [C].
- [C] **0x505DD0 plans +0x432 in the node frame.**
  - Start = unit position minus the node origin (`+0x339 +0x44 / +0x48`, ints). The list is then shifted back by 0x66FA00 (l.359-376).
  - The /32 coarse plan (l.116-122, l.461-467) goes to the other list, **+0x473**, not to `src`.
  - [S] So for a guide on a normal plan, `src[0]` = (integer node-local start + node origin) of the guide's position when it last planned. Which point the legged branch (l.195-242) truncates was not traced.
- [C] **Edge cases** (0x505DD0 l.75-95, l.433-440):
  - share flag clear, unit off-mesh (0x50AC20 == 0), guide invalid, guide dead (0x42D0E0), or `|unit - guide|^2 > 102400.0` (0x9D7510): normal request;
  - guide list empty (count 0, which includes a guide that has arrived): status 3;
  - guide == unit: there is no self test, so share mode runs with offset 0. If the unit is not on the goal and has a node:
    - step 5 calls `0x422F10`, which clears +0x432 and +0x473 (dis 0x422F1F / 0x422F3A, `call 0x40876F` = clear);
    - in the copy branch (+0x3C9 == 0, so the track exception never applies) `src` is empty, the copy loop exits at once (`0x66E8A0() < 1`), and the status is 3;
    - outside the copy branch, the normal plan heads to the goal computed before the clear.

### CONFIDENCE
[C] for the layout, the order, the walker and the edge cases. [S] for which point a legged plan truncates into `src[0]`. [H] for whether issuer == executor ever occurs.

### EVIDENCE
- 0x66E8D0, 0x66E8A0, 0x417200 and 0x5848D0 decompiles.
- 0x66E640 head (int args, `+0x1D` copy).
- 0x52DAA0 l.351-485.
- `callers 0x584A10` (full list); 0x4EEE10 decompile.
- 0x505DD0 l.75-95, 116-122, 345-376, 433-470; 0x6AC050 l.80-91.
- dis 0x422F10..0x422F55.

### Go spec
- [C] `physics.Mover` must expose the full list and its start: `func (m *Mover) PlanList() (start [3]float32, nodes [][3]float32)` returns everything from index 0, not `m.path[m.next:]`.
  - `Follow` puts the start first when `points[0]` is the unit position (`next = 1`). In that case `start = points[0]` and `nodes = points[1:]`.
  - Otherwise record `start` at `Follow` time and set `nodes = points`.
  - An arrived mover returns `nodes == nil`, because the original clears the list at the end.
- [S] A planner-built start is integral in the stage-local frame: `start = (trunc(x - Origin.x) + Origin.x, ...)` of the position at plan time. A path made by the copy keeps the exact float position.
  - The copy truncates `src + trunc(off)` anyway, so a float start moves A by at most 1 unit.
- [C] In `copyShare`: `nodes := append([][3]float32{start}, planNodes...)` replaces `[gp] + Remaining()`. `shareGoal` keeps using the last node.
- [C] In `copyGuidePath`, on attach set `ax, ay = px, py` and `lastX, lastY = px, py` for that segment only. Later segments start at the shifted `src[k-1]`.
  - The attach test itself still uses the shifted A.
  - The `A == B` skip on the attach segment compares P with B.
- [H] `guide == en.rec`: the 1:1 behaviour is to clear the unit's path, then return status 3 (copy gate) or plan to the old last node (otherwise). Keep `ok = false` only if such orders cannot occur.

---

## Q2. Multi-node gap

### ANSWER
- [C] **0x505DD0 share order** (i66 steps, sharpened):
  1. the body has a polygon (0x50AC20 = body +0x20E != 0), else normal;
  2. the guide list is empty → 3;
  3. goal = guide last node + (unit - guide) in x and y, with the node's z; a unit already on the goal → 0;
  4. `+0x339 == 0` → 3;
  5. clear the unit path (0x422F10) unless on a running track route; set `+0x3F6 = +0x3FA`;
  6. copy when the goal is inside `+0x339`'s box (0x60D5F0, inclusive, 3-D) **and** `+0x3C9 == 0` **and** node `+0x43 != 0`; else normal coarse plan.
- [C] **The gate tests the world node +0x339 (sticky, i67). The copy walks the mesh record of the body's polygon.**
  - `recIdx = (0x4A2B20(0xA57636, [0xA57BB2], body+0x212) - 0xA57636) / 0x34` (0x505DD0 l.632-642).
  - `0xA57636` holds every mesh record of every loaded node.
  - The walk never leaves that record: after a wall exit, the cross-record search always ends at 0x6AC6CF (stop), per i66.
- [C] **Unloaded node.**
  - Unload 0x42AC40 l.19 calls 0x449780, which (l.52) calls `0x6AD450(node+0x54, node+0x58)`.
  - 0x6AD450 removes the record and sets `+0x212 = +0x20E = 0` on every body whose mesh is either id.
  - So a unit in an unloaded node is off-mesh. Gate 1 fails, and the request is normal: no share goal at all.
  - [S] Gate 6's `+0x43` test only matters when the body's polygon lies in a loaded record while the sticky +0x339 names an unloaded node.
- [C] **Goal in another node**: gate 6 fails. The shared goal is planned normally (coarse 0x66CB40, cut at the first node outside the box or on an unloaded node, i67), status `2 - (n != 0)`.
- [C] **Guide points in another node.**
  - They become ints in the unit's record frame (`ftol(src + float(off) - rec.origin)`).
  - The attach test uses the infinite line, so such a segment can still attach.
  - The walk leaves the record at a border side with no neighbour (`next == 0`), appends C and stops. The copy is always clipped at the edge of the unit's mesh record.
- [S] Each node loads its own `<node>.pfd` (i67), and node box and record extents coincide. So "record of the body" = "stage of the unit", except on shared borders.

### CONFIDENCE
[C] for the gate order, the record choice, the unload clear and the clipping. [S] for record = stage at borders.

### EVIDENCE
- 0x505DD0 l.75-95, 433-470, 630-650.
- 0x42AC40 l.16-20.
- 0x449780 l.51-53.
- 0x6AD450 (whole function).
- 0x6AC050 l.138-160, 196-259 (cross-record search, exit 0x6AC6CF).

### Go spec
- [C] `onMesh(en)` = the stored body polygon is non-nil (Q3). Unloading a stage clears the polygons of the bodies on it.
- [C] `shareOwnMesh(en, goal)` = `sectorOf(en)` (sticky) is loaded **and** its box contains the goal (inclusive, z -5000..5000), combined with `!onTrack(en)`.
- [C] `loaded` follows the i67 hysteresis: per frame `loaded' = overlaps(pivot ± 8000) || (loaded && overlaps(pivot ± 16000))`, seeded with the hero position at mission start.
  - [PORT] While only `mp.stage` is simulated, `loaded ⇔ stage == mp.stage` is the stand-in.
  - [S] If all stages are simulated, use the hysteresis. Treating every stage as loaded would give copies to units far from the camera, which the original does not.
- [C] Copy: `nav` = the NavMesh of the stage that owns the body polygon. Guide nodes go into that stage's local frame (`trunc(world - Origin)`). Walk only that mesh, never switch stage, and return `len(nodes) > 0 ? 1 : 3`.
- [S] Go today uses `rt.ps.mp.stage.Nav`, which matches for single-stage play. The "no nav object → on-mesh" case is test-only, because every shipped node has a PFD.

---

## Q3. Body polygon

### ANSWER
- [C] **Fields.** In the physics body (`0x6AF310(unit+0x2F5 → +0x5C)`):
  - `+0x212` = mesh record id (0 = none);
  - `+0x20E` = 1-based polygon id within that record (0 = off-mesh);
  - `+0x218` = floor z.
  - `0x50AC20` returns +0x20E.
- [C] **Writers.**
  - Position set: `0x4FEDF0` → `0x6AEE40` → `0x6AE610` → `0x6AE8E0(&+0x212, &+0x20E, ...)`, for a body with `+0x2AE != 0` (when `+0x2AE == 0`, only the position is stored).
  - Physics: the body step `0x6A45A0` (from 0x6AD660, called by the world update 0x4E5FC0) calls the ground probe `0x6ADFD0` (three call sites) and the slide `0x6A9570` (two call sites).
    - 0x6ADFD0 runs 0x6AE8E0, then sets `+0x218 = 0x66CAE0(poly, x, y)`.
    - On failure it sets `+0x212 = +0x20E = 0` with floor 0 or -5000 (`+0xB1C`).
    - [S] The conditions around the three 0x6ADFD0 calls were not read, so "every physics step" is [S].
  - Placement: `0x6B0450` uses the global lookup `0x6AAE70`.
  - Copies from another body: `0x6B08E0`, `0x6B1350`.
  - Crew sub-units: `0x4FEE60` l.186-194.
  - Clear on record removal: `0x6AD450`.
- [C structure; S acceptance] **Relocation 0x6AE8E0** (point p, previous floor f0 = `param_9`, kind `param_10`):
  1. If a mesh is set, for d = 0, 1, 2, 3 call `0x673D00(&hit, curPoly, p, r, 0, d)`.
     - This is a depth-limited DFS over the neighbour pointers `+0x34[j]` with no visited set. It tests only polygons reached in exactly d steps.
     - The containment test is `0x6718C0(x, y, r, 0)`: the polygon's xy box, then the side tests. With the last argument 0, **blocked polygons (+0x20 == 1) never match**.
     - The first hit in neighbour order wins.
     - [H] The radius r is `param_8`. From 0x6AEE40 it appears to be the body size term (`max(+0x27E, +0x282)`, divided by 1 or by 3 by kind, else 0). The 0x6AE610 argument shuffle was not traced.
  2. On a hit, let `h = 0x66CAE0(hit, p)`. Accept when `h - f0 <= 0` or `h < p.z`.
     - Otherwise accept when the slope probe `0x6ACCF0 > 0`, or, for kinds other than 9-11, 13-17 and 19, when `param_4 != 0`.
     - Otherwise the polygon becomes 0 and the global search runs.
  3. Global search `0x6AAE70`: it scans each record whose xy box contains p. `0x6731D0` returns one floor candidate below the body and one above, and the code keeps the highest below and the lowest above.
     - A result in the same record is discarded when the body already had a polygon.
     - `0x6AB1B0` follows. If everything fails, the polygon is 0.
- [S] **Where this differs from a fresh `FindPolygon(pos, 0)`:**
  - overlapping floors (bridges, ramps, model surfaces with polygon flag 1): the ring search keeps the floor connected to the previous polygon, while `FindPolygon` takes the last spatial-index candidate within ±16 of z;
  - off-mesh edges: the original reaches 0 only after the rings and both global searches fail, while `FindPolygon` is nil as soon as nothing within ±16 contains the point;
  - standing still: there is no relocation, so the polygon cannot flip, while `FindPolygon` is stateless;
  - blocked polygons: neither the ring search nor `Contains(..., false)` selects them.

### CONFIDENCE
[C] for the fields, the writers and the call chains. [S] for the per-step cadence and the acceptance rule. [H] for the containment radius.

### EVIDENCE
- 0x50AC20.
- 0x4FEDF0 and 0x6AEE40 (the 0x6AE610 call with `local_18 + 0x212 / + 0x20E`).
- 0x6AE610 → 0x6AE8E0.
- 0x6AE8E0 l.44-159.
- 0x673D00 and 0x6718C0 head.
- 0x6ADFD0 l.19-40.
- `callers 0x6AE8E0`, `callers 0x6ADFD0`, `callers 0x6A45A0` / `0x6AD660`.
- 0x6B0450 l.20-34.
- 0x6AD450.
- 0x6AAE70 l.38-90.

### Go spec
- [S] Add `bodyPoly *world.NavPoly` (plus its stage) to `missionActor`.
  - Spawn: `FindPolygon(pos, 0)`.
  - After every position change (mover step, `moveRequested`, teleports): `bodyPoly = nav.Relocate(bodyPoly, pos, prevFloor)`.
  - `Relocate`:
    1. Search rings d = 0..3 from the old polygon by neighbour DFS with `Contains(p, x, y, r, false)` [H r: 0 until the radius is traced] and take the first hit.
    2. Accept the hit when `h <= prevFloor || h < z`.
    3. Otherwise, or with no hit, fall back to `FindPolygon(pos, 0)` [S stand-in for 0x6AAE70 / 0x6AB1B0].
- [C] Stage unload sets `bodyPoly = nil` for its bodies. `onMesh` is `bodyPoly != nil`. `copyGuidePath` starts from `bodyPoly`.
- [S] Until this exists, `FindPolygon` at the unit position is an acceptable stand-in. It is exact on single-floor terrain and differs only at floor overlaps, blocked seams and off-mesh edges.

---

## Q4. Walk result 2 with last == A

### ANSWER
- [C] 0x6AC050 l.164-183: `r == 2` appends `last` only when `last != A`. It always clears the continue flag (`local_8c = 0`) and jumps to 0x6AC7E2, which returns.
  - Nothing else is tested. The `A == C` test (l.184) is reached only after a free `r == 1`.
- [C] Nodes appended for earlier segments remain. The caller 0x505DD0 (l.642-650) sums the length +0x40E over `dst` and returns `n != 0 ? 1 : 3`. The unit's old path was already cleared in step 5, so with n == 0 the unit stands, status 3.
- [C] With A = P on the attach segment, `last == A` means `last == P`. A miss on the first cast gives an empty copy.

### CONFIDENCE
[C].

### EVIDENCE
- 0x6AC050 l.112-186 (`local_94/local_90 = A` at l.115-116, the r == 2 branch at l.164-183).
- 0x505DD0 l.630-650 and the return `(-(n != 0) & 0xFE) + 3` (i66).
- 0x422F10 (dis).

### Go spec
- [C] The current Go r == 2 handling (stop without appending; `len(out) == 1` → nil → `PathFollowing`) matches.
- [C] Missing: the step-5 clear. When the share branch reaches step 5 (the goal is not reached and the unit has a node), stop the unit's mover before copying or planning, unless on a running track route (`+0x3C9 != 0 && task == 14 && list non-empty && node +0x5C != 0`).
  - An empty copy then leaves the unit standing with status 3.
  - Go `copyShare` today returns `PathFollowing` and keeps the old mover.

---

## Q5. Walk pass cap

### ANSWER
- [C] 0x6736E0 has one loop, over the polygon's `n` sides (`+0x28`).
- [C] The copy loop runs `k = 1..count(src)` with the count re-read each pass (l.98). The inner `do { } while (A != C)` (l.117-184) has **no counter**. It ends only on:
  - r == 0 (append B, next segment);
  - r == 1 into a wall or blocked neighbour (append C, stop);
  - r == 2 (stop);
  - `C == A` after a free crossing (stop).
- [S] It terminates on a convex mesh. Each recast enters the next polygon at the previous exit t, so tOut strictly grows or the cast returns 0 (`tOut <= tIn` → append B). Each polygon on the line is visited at most once.

### CONFIDENCE
[C] for "no cap". [S] for termination.

### EVIDENCE
- 0x6736E0 (i67 Q3a).
- 0x6AC050 l.97-101, 117-186.

### Go spec
- [PORT] Keep the `len(nav.Polys)+2` guard. It is unreachable for convex PFD polygons. On hitting it, stop the copy and keep the appended nodes, as now. Retag the code comment from [H] to [PORT].

---

## Q6. Type +0x16D → unit +0x15D

### ANSWER
- [C] **Key**: unit.res `EArmorId`.
  - Parser 0x525080 l.344-347 reads it positionally: the key token is skipped, and the value goes through `0x7B15CB` → `0x7B1540` (CRT `atol`: leading whitespace, sign, digits) into an i16 at type +0x16D.
  - It is read after +0x169 and before the optional `EArmorCode` (+0x16F). The shipped order `EArmorId : 1` / `EArmorCode : JEAN_ARMOR_LV1` (unit.res l.637-638) confirms this.
  - Shipped values: 113 types `1`, 4 types `NONE` (`atol` → 0).
- [C] **Seed**: 0x4F8550 l.85 `unit+0x15D = type+0x16D` (i16). The carry-over restore 0x4C96F0 overrides it (block copy +0x11C..+0x16E, i67).
- [C] **Meaning**: armour level (i4, FACTS l.401).
  - Damage readers: 0x509E90 (`+0x15D * DAT_00A3CC00` = AMR_DEF; level `== 3` changes events 0x40 / 0x2000), 0x509950 and 0x49D5F0.
  - Equip compare 0x6D8AC0 l.196-197 / l.263-264: take the armour when `+0x15D < item level (+0x2B)`, then `+0x15D = item level`.
  - Not used by path or share code.
- [C] Go state:
  - `combat_play.go:304` already reads `atoi(r["earmorid"])` for the damage sim;
  - `entities.UnitOffArmorLevel = 0x15D` exists;
  - only the spawn seed is missing (`units_host.go:655`).

### CONFIDENCE
[C].

### EVIDENCE
- 0x525080 l.318-360.
- 0x7B1540.
- 0x4F8550 l.85.
- `dq.py g '0x15d\)'` hits: 0x509E90 l.36/70, 0x509950 l.35, 0x49D5F0 l.24, 0x6D8AC0 l.196/263.
- unit.res grep (read-only).

### Go spec
- [C] In `units_host.go`, after the +0x15F seed: `putU16(u.Raw[:], entities.UnitOffArmorLevel, uint16(int16(atoiC(r["earmorid"]))))`.
  - Use C `atol` semantics, as `recruit_pool.go`'s `atoiC` does: `NONE` → 0.
  - Carry-over units take the carry-over value instead.
- [S] Make the damage sim read `+0x15D` instead of re-parsing the type, so that equip upgrades count.

---

## Q7. Hero-strip tint source

### ANSWER
- [C] dis 0x6FAFC1..0x6FB024 runs, for the strip unit:
  1. `movsbl [unit+0x2F]; jne dim`;
  2. `call 0x4068E3` (= `jmp 0x432B90`, prisoner byte +0x2E1) `jne dim`;
  3. push unit +0xE (x, y, z);
  4. `ecx = hud + 0x1D69`; `call 0x4059BB` (= `jmp 0x717A90`) `je dim`.
  - The tint byte is `-1` (full) when all tests pass, else `-0x80`.
- [C] 0x717A90 is the minimap-window test (i32 §3.1): `d = ftol(p - pos([obj+0x15]))` per axis, and the result is `|d| < ext / 2` with signed truncating division.
  - dis 0x717AEE..0x717B28: `flds 0x8(%ebp); fsubs -0x10(%ebp); call __ftol`, then `abs`, then `cltd; sub; sar`.
  - This upgrades i66 Q1's "[__ftol operands S]" to [C].
  - The bound unit (+0x13 index, +0x15 pointer) is the controlled hero (i32, i63 minimap 0x70FB70).
- [C] **Confirmed**: `hudRuntime.minimapWindow`, through `heroStrip(..., onMap)`, is the right source.
- [C] Small deltas:
  - the original returns 1 when the minimap object is off (`+0xE == 0`) or the stage index is invalid (`0x561320 != 0`), and 0 when the bound hero is invalid (`0x428B70 != 0`);
  - the port returns true only when the extents are missing.

### CONFIDENCE
[C].

### EVIDENCE
- dis 0x6FAFC1..0x6FB024.
- dis 0x4059BB and 0x4068E3 (thunks).
- 0x717A90 decompile and dis 0x717AE0..0x717B2E.

### Go spec
- [C] Keep the current source.
- [S] Add "minimap hidden → true" and "no valid hero → false" to `minimapWindow` if the port models those states.

---

## FACTS lines

- i68: 0x6AC050 attach sets A = P and last = P (decompile l.188-192, dis 0x6AC28F..0x6AC296: ecx = ebp-0x14 A, arg ebp-0x2C P, 0x402C98 → 0x66A380 int2 copy; as i66 Q2 already said); later segments start at the shifted src[k-1]; Go copyGuidePath dropped this (casts the attach segment from the shifted guide node) | 0x6AC050,0x66A380 | C | i68#surprises
- i68: path list (unit +0x432): 0x66E8D0(0) = header +0x1D start, 0x66E8D0(k) = dynarr element count+1-k, append 0x66E870 inserts at slot 1, so 0 = start, 1..count = walk order, 0x66E940 = goal; walker 0x52DAA0 keeps passed nodes (index unit+0x1F3) and clears the list only at the end; planner starts written by 0x66E640 (int args, integral), copy start = exact unit position; share src = the guide's full planned list (settles i67 Q3a src[0] [H]) | 0x66E8D0,0x66E870,0x52DAA0,0x66E640 | C | i68#Q1
- i68: 0x505DD0 fine plan goes to +0x432 in the node frame (start - node origin, then 0x66FA00); the /32 coarse plan goes to +0x473 | 0x505DD0 | C | i68#Q1
- i68: 0x505DD0 share has no self test: guide == unit → step-5 clear 0x422F10 (+0x432, +0x473) empties src, so the copy is empty → 3 | 0x505DD0,0x422F10 | C | i68#Q1
- i68: node unload 0x42AC40 → 0x449780 → 0x6AD450(node+0x54, +0x58) zeroes body +0x212/+0x20E for that record, so units of unloaded nodes fail the share gate 0x50AC20 (normal request); the copy walks only the body's mesh record (recIdx from +0x212) and clips guide points at its edge | 0x6AD450,0x449780,0x6AC050 | C | i68#Q2
- i68: body polygon +0x20E (mesh +0x212, floor +0x218) re-derived on position set (0x4FEDF0 → 0x6AEE40 → 0x6AE610 → 0x6AE8E0) and in the physics step (0x6A45A0 → 0x6ADFD0 / 0x6A9570); 0x6AE8E0 searches rings 0..3 by neighbour DFS (0x673D00, 0x6718C0 skips blocked), accepts h <= previous floor or h < z (else slope 0x6ACCF0), then global 0x6AAE70 / 0x6AB1B0, else 0; placement 0x6B0450 | 0x6AE8E0,0x673D00,0x6ADFD0,0x6B0450 | C (cadence and acceptance S) | i68#Q3
- i68: 0x6AC050 r == 2 appends last only if != A, then returns; the caller returns n ? 1 : 3 with the unit path already cleared (step 5); no iteration cap in 0x6736E0 or the copy loop | 0x6AC050,0x505DD0 | C | i68#Q4,Q5
- i68: type +0x16D = unit.res EArmorId (0x525080 l.347, atol 0x7B1540; 113 types 1, 4 NONE → 0) → unit +0x15D armour level (0x4F8550), read by damage 0x509E90 / 0x509950 / 0x49D5F0 (× AMR_DEF DAT_00A3CC00) and equip 0x6D8AC0 | 0x525080,0x4F8550,0x509E90 | C | i68#Q6
- i68: strip tint = +0x2F == 0 && 0x432B90 == 0 && 0x717A90(unit +0xE) with ECX = hud+0x1D69 (dis 0x6FAFC1..0x6FB024); 0x717A90 d = ftol(p - bound hero pos) (dis 0x717AEE, upgrades i66 S); the Go minimapWindow source is correct; missing: minimap off → true, invalid hero → false | 0x6F9B60,0x717A90 | C | i68#Q7
