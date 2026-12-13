# i69: body polygon relocation and share-mode residue

Inputs: i68 (all questions), i67 Q1/Q3b, i66 Q2, i65 #1, i58 Q5, i55 Q1/Q3, i53 (.trk), h2 Q2.22, and the [H]/[PORT] comments of commit 39f0def in `internal/engine/path_share.go`, `internal/world/navbody.go`, `internal/world/navwalk.go`, `internal/physics/movement.go`, `internal/engine/hud_strip.go`, `internal/engine/units_host.go`, `internal/engine/combat_play.go`.
Tools: `dq.py`, `dis.sh`, lldb memory reads of the read-only exe copy for double constants, and a read-only grep of the shipped `map/scenario*/S*L1w.wor`.
Tags: [C] read from code with constants resolved; [S] strongly supported; [H] inferred; [PORT] a port-only choice. A tag on a bullet also covers its sub-bullets.

## Surprises first

1. [C] **AI units on foot (body type 1) are not checked against the walk mesh while they move.** In the physics step 0x6A45A0, a type-1 body skips the per-substep candidate check 0x6AE610 unless it is being knocked back (body +0x246 > 0). Its polygon is re-derived once, at the end of the physics frame, by 0x6ADFD0. The hero (type 0), mounts with riders (6/7) and vehicle types are checked on every substep.
   - Evidence: dis 0x6A6111..0x6A61E5 (`cmpl $1,4(body)`; `flds 0x104(state)`; `fcomps 0x9CF5C4`; then the type list) → skip at 0x6A6246, check at 0x6A626F → call 0x6A62F3.
   - The port blocks AI shift and slide steps at the mesh edge with `FindPolygon` (`ai_play.go:1225`, `ai_exec_t3.go:171`). The executor 0x4BF780 has no mesh test (its callees are 0x5045F0 clip time, 0x501190, 0x508B90 and 0x500D10), so the edge block is not original [S].
2. [C] **A ring hit is always accepted for shipped meshes.** The "slope probe" 0x6ACCF0 is `nz / sqrt(nx² + ny²)` of the polygon normal: +Inf when flat, > 0 for any upward-facing plane.
   - For model polygons the normal is D3DXPlaneFromPoints(p1, p2, p3) (0x6645B0 → 0x60D920). For terrain polygons it is (0,0,1) rotated by the heightmap slope.
   - The containment side test (cross ≤ 0 for every side) forces the winding that gives nz > 0 [S]. So `h <= prevFloor || h < z` is never the deciding test: the first ring hit wins.
   - The port falls through to `FindPolygon` when that test fails. This is wrong.
3. [C] **With a previous polygon, a ring miss never falls back to a polygon of the same mesh record.** 0x6AE8E0 drops the global result when its record equals the body's record and the body had a polygon on entry (`local_40 == local_10 && local_20 == 0`). 0x6AB1B0 only checks a record and never returns a polygon.
   - With one mesh per node, a body that moved beyond ring 3 of its old polygon is off-mesh for that relocation. The next relocation (prev == nil) finds it again with the global search.
4. [C] **The global search is not FindPolygon.** 0x6AAE70 / 0x6731D0 use a 2-D query with no z window. They keep the highest floor at or below z, else the lowest floor above. The floor above is preferred only when it is less than 4.0 above z (double 0x9CF788 = 4.0) and closer than the floor below.
   - 0x6AE8E0 then accepts the result directly when `|h − z| <= 30.0` (double 0x9DD790 = 30.0).
   - **Correction to h2 Q2.22 (FACTS l.263):** `_DAT_009DD790` is not 0. It is a double 30.0, used only in the global branch. The ring test uses the float 0x9CF5C4 = 0.0.
5. [C] **A position set on an awake body can be refused.** 0x4FEDF0 → 0x6AEE40 stores the position only when the relocation (rings from the current polygon, then the global search with the same-record drop) succeeds and the collision test 0x68DE40 passes. On failure the polygon is cleared and the unit stays where it was.
   - This path is used by `set_unit_pos` (0x6554F0) and the dismount (i57).
   - So a script teleport by more than three polygons inside one node mesh is refused while the body is awake (+0x2AE != 0) [C for the code; S that awake bodies are common].
6. [C] **Node +0x5C is the node's track-set object.** It is allocated on every node load (0x4F2F80 l.117-126, with or without a `.trk` file) and freed and zeroed on unload (0x449780 l.66-71). So `node+0x5C != 0` means "node loaded", not "node has tracks".
7. [C] **i68's path index "unit +0x1F3" is a short-pointer artefact.** In 0x52DAA0, `local_8` is `short*`, so `local_8 + 499` is byte **+0x3E6**. 0x422F10 zeroes +0x3E6, which is the walker's node index.
   - The same artefact turns i30b's `+0x1F9` / `+0x1FB` / `+0x1FD` in the walker into bytes +0x3F2 / +0x3F6 / +0x3FA.
   - +0x3F2 is the **detour-active flag**: it is set to 1 by 0x4F7BF0 l.169 and cleared by 0x422F10. It is not the linked unit; that is the real byte +0x1F9 written by 0x51A8A0.
8. [C] **Issuer == executor cannot occur.** The only source of share-flagged orders is 0x661340. The unit's own non-shared copy of the same order kind is queued first, and 0x4BAC60 drops a second order of the same kind, so the self-copy never enters the queue. The leader branch excludes the unit explicitly.
9. [C] **The legged-plan `src[0]` sits on the /32 coarse grid with z = 0:** `(32·trunc(x/32) + 16, 32·trunc(y/32) + 16, 0)` in world coordinates.

---

## Q1. Body polygon relocation

### ANSWER
- [C] **Functions.** The relocation core is 0x6AE8E0(&mesh +0x212, &poly +0x20E, layer, x, y, z, r, prevFloor, kind). It is reached by:
  - 0x6AE610, a stack-shuffling forwarder (i58 Q5). It is called by the physics substep 0x6A45A0 (call 0x6A62F3), the wall slide 0x6A9570 (0x6A9F2E, 0x6AA511) and the position set 0x6AEE40;
  - 0x6ADFD0, the floor probe: it runs 0x6AE8E0, then sets floor = `0x66CAE0(poly, x − rec.i08, y − rec.i0C)`, or 0.0 / −5000.0 (world +0xB1C) and normal (0,0,1) when the result is nil. It is called by 0x6A45A0 (×3) and 0x6B08E0;
  - also 0x4FEE60 (crew), 0x512830 and 0x4F2190 (×2).
  - Seeds and clears outside 0x6AE8E0:
    - placement 0x6B0450: global 0x6AAE70 with r = 0 and no same-record drop and no 30.0 test, then `+0x218 = floor` and `+0x216 = floor < z`;
    - the unload clear 0x6AD450;
    - the failed-move restore in 0x6A45A0 (block copy body +0xC → +0x142 over 0x4D dwords, which covers +0x20E / +0x212 / +0x218).
- [C] **Radius r.** As settled by i58 Q5 for the substep: `max(+0x27E, +0x282)` for body types 9, 0xA, 0xB, 0xE, 0xF, 0x11; that value / 3.0 (0x9CF798) for types 6 / 7; **0 for every other type, so 0 for the hero (type 0) and AI units on foot (type 1)**. 0x6AEE40 computes the same term (l.39-62). The port's 0 is correct for units on foot.
- [C] **Layer argument** (0x6B1DD0): 0 for the hero (type 0); 1 for other bodies; for type 7 it is the rider's +0x102.
  - It selects footprint id A or B (0x6AAC10). The two are equal in shipped data (i55), so it only matters for the acceptance below.
- [C] **Search order** (0x673D00):
  1. Rings d = 0, 1, 2, 3, in that order.
  2. Each ring is a depth-first walk over the neighbour pointers `poly+0x34[j−1]`, j = 1..n in side order, skipping null pointers. There is no visited set.
  3. Only polygons reached in exactly d steps are tested, with `0x6718C0(x, y, r, 0)`: blocked polygons (+0x20 == 1) never match.
  4. The first hit in that order wins.
  - The point is record-local: `x − rec.f10`, `y − rec.f14`. The port's `ring` matches this.
- [C] **Acceptance of a ring hit** (h = `0x66CAE0(hit, x, y)`):
  - accept when `h − prevFloor <= 0.0` (float 0x9CF5C4), or `h < z`;
  - else accept when `0x6ACCF0(normal) > 0.0`;
  - else, for kinds other than 9, 10, 11, 13, 14, 15, 16, 17 and 19, accept when layer != 0;
  - else the hit is rejected, the polygon becomes 0 and the global search runs.
  - prevFloor = body +0x218, the stored floor in world units (dis 0x6A62B0).
  - [S] The slope probe is > 0 for every polygon that can contain a point (surprise 2), so **the first ring hit is always accepted**.
  - [C] There is no ±16 window and no step-height limit. The ±16/17 z box belongs to 0x66C020 (FindPolygon), which only the path planner uses (fallback when it gets no start polygon).
- [C] **Global search** (when the rings miss, or the body has no mesh):
  1. `G = 0x6AAE70(x, y, z, r, layer, blockedOK = 0)`:
     - for each record whose xy box contains p (plus a z-overlap pre-test), 0x6731D0 does a 2-D spatial query (x ± 1.0, y ± 1.0; dis 0x6732A8..0x6732E0) and visits the results from last to first;
     - each polygon containing p (radius r, blocked excluded) gives h = `0x664180(x, y)`;
     - **below** is the highest h <= z (first one kept on ties); **above** is the lowest h > z (first one kept on ties);
     - across records: highest below, lowest above;
     - result: the below floor, unless both exist and `fabs(above − z) < 4.0 && (z − below) > (above − z)` (dis 0x6AB04A..0x6AB090), in which case the above floor; if only one exists, that one.
     - [C] The cross-record update of "above" compares the record's **below** height with the best above (dis 0x6AB012..0x6AB01D). This is an original quirk; it only matters with several records.
  2. If the body had a polygon on entry and G is in the body's record, G is dropped.
  3. If G exists and `fabs(h(G) − z) <= 30.0` (double 0x9DD790), G is the result.
  4. Otherwise a G with `|h − z| > 30` is kept as a fallback. 0x6AB1B0 finds the nearest record by box distance (a polygon must exist in it, through 0x66C710). The fallback is accepted only when that nearest record equals G's record.
  5. Else the result is off-mesh: mesh = poly = 0 and return 0.
  - [C] 0x6AB1B0 writes only the record (dis 0x6AB427..0x6AB42D). It never supplies a polygon.
- [C] **Cadence** (0x6A45A0, once per frame for each awake body in the active list, in substeps):
  - **Hero (0), knocked-back AI (type 1 with +0x246 > 0), mount with rider (6 / 7), vehicles (9-0x11, 0x13):** every substep checks the candidate with 0x6AE610 directly on +0x212 / +0x20E.
    - On failure the result is the wall slide 0x6A9570, which re-checks through 0x6AE610, or the restore of the saved state, which brings back the old polygon, and a return (l.1072-1118).
  - **AI on foot (type 1, not knocked back):** no check. When the truncated int position changes, +0x2AC is set to 1 (l.1147-1152).
    - At the end of the frame (l.569-580): if +0x2AC != 0 or poly == 0, 0x6ADFD0 relocates from the stored polygon at the final position and stores polygon, mesh and floor (+0x218); then +0x2AC is set to 0.
  - **Any body with poly == 0** retries every frame through that end-of-frame call. With mesh == 0 the rings are skipped, so the global search runs.
  - The frame start (l.545-553) clears mesh and polygon of a non-hero body whose +0x2AC is still set, then probes. Within this function only 0x6A45A0 and 0x6A9570 set +0x2AC, so this is the leftover of an early return.
  - **Standing still:** there is no relocation. A sleeping body (+0x2AE == 0, the wake slot of 0x6AD980) is not stepped at all [S for the driver 0x6AD660 walking only the active list].
  - **Position set 0x6AEE40:**
    - awake body: Relocate, then the collision test 0x68DE40; the position is stored only when both pass (surprise 5);
    - sleeping body: the position is stored and the polygon is untouched.
- [C] **When nothing accepts:**
  - mesh = poly = 0;
  - 0x6ADFD0 writes floor 0.0, or −5000.0 when world +0xB1C != 0, and normal (0,0,1);
  - 0x6AEE40 leaves the floor and position unchanged;
  - a rejected substep candidate restores the saved polygon.
- [C] **Hero versus AI:** the layer (0 versus 1) changes only the footprint choice and the last acceptance clause, so it has no effect on shipped data [S]. The real difference is the cadence above.

### CONFIDENCE
[C] for the functions, radius, order, acceptance clauses, global rules, constants, cadence branches and the failure writes. [S] that the slope clause always passes (winding argument), that the driver steps only awake bodies, and the practical weight of surprise 5.

### EVIDENCE
- 0x6AE8E0 decompile, and dis 0x6AEA07 (`fcomps 0x9CF5C4`) and 0x6AEC12 (`fcompl 0x9DD790`).
- 0x673D00; 0x6AAC10; 0x6B1DD0; 0x6ACCF0; 0x6645B0 → 0x60D920 / 0x60D9E0.
- 0x6AAE70 with dis 0x6AAFD3..0x6AB090; 0x6731D0 with dis 0x6732A8..0x67335A.
- 0x6AB1B0 with dis 0x6AB271..0x6AB43A.
- 0x6ADFD0; 0x6AEE40; 0x4FEDF0; 0x6554F0; 0x6B0450.
- 0x6A45A0 l.293, 452-486, 540-610, 920-940, 1040-1160; dis 0x6A6111..0x6A62F3.
- 0x6AD980 (+0x2AE wake slot).
- Constants (lldb `memory read` on the exe): 0x9CF788 = 0x4010000000000000 (double 4.0); 0x9DD790 = 0x403E000000000000 (double 30.0); 0x9CF5C4 = 0x00000000 (float 0.0); 0x9CF784 = 1.0; 0x9CF798 = 3.0.

### Go spec
- [C] `world.NavMesh.Relocate(prev, x, y, z) *NavPoly` for the port's one-mesh-per-stage case:
  ```go
  if prev != nil {
      for d := 0; d <= BodyRingDepth; d++ {
          if hit := m.ring(prev, x, y, d); hit != nil {
              return hit // the slope clause always accepts [S]
          }
      }
      return nil // same-record global result is dropped (0x6AE8E0)
  }
  return m.GlobalPolygon(x, y, z) // single record: the 30.0 test never rejects
  ```
  - Remove the `h <= prevFloor || h < z` gate and the fall-through to `FindPolygon`.
  - With several records, use the full rule above: drop a same-record G when prev != nil; accept G when |h − z| <= 30; else accept it only when the nearest-record test lands on G's record; else nil.
- [C] Add `GlobalPolygon(x, y, z)` (0x6AAE70 for one record):
  - candidates = polygons whose xy box overlaps (x ± 1, y ± 1), visited from last to first in spatial-index order, kept when `Contains(p, x, y, 0, false)`;
  - `h = PolyHeight(p, x, y)`;
  - below = highest h <= z (strict `>` to replace, so the first one kept on ties); above = lowest h > z (strict `<` to replace);
  - return below, unless `above != nil && (below == nil || (abs(ha − z) < 4 && z − hb > ha − z))`.
  - No ±16 window.
- [C] Floor: `bodyFloor = PolyHeight(poly)` when non-nil, else 0 (or −5000 when the world flag +0xB1C is set; not modelled).
- [S] Cadence in the port:
  - AI on foot: relocate once per frame after movement, only when `int32(pos)` changed or the polygon is nil. This is what `missionPreview.bodyPolygon` does now, minus the int-change condition; both give the same result.
  - Hero: per substep from the stored polygon (`physics/drive.go`).
  - Spawn: `GlobalPolygon`.
  - Unload: nil.
- [C] Remove the AI mesh-edge block in `ai_play.go:1225` and `ai_exec_t3.go:171`; AI type-1 steps are not mesh-checked. [S] Keep it only as a [PORT] guard if units visibly leave the mesh, because the original's building collision 0x68DE40 is not ported.

---

## Q2. Where the port uses FindPolygon for a stored polygon

### ANSWER
| Port site | Original source | Spec |
|---|---|---|
| `mission_preview.go:84` (seed) | placement 0x6B0450: global 0x6AAE70, r = 0 [C] | `GlobalPolygon(pos)` [C] |
| `navbody.go:43` (Relocate fallback) | 0x6AE8E0 global branch [C] | see Q1 [C] |
| `ai_search.go:661` (searchRoomSplit) | body +0x20E as stored (0x54B480, i55) [C] | `mp.bodyPolygon(a)` [C] |
| `mission_preview.go:598` (orderMove start) | 0x505DD0 l.302-312 passes body +0x20E when body +0x212 == the node mesh id (0x5600C0), else 0; then 0x66CB40 falls back to 0x66C020 (box ±1, ±17) and 0x66C710 (nearest) [C] | start = `bodyPolygon(a)`, else `FindPolygon`, else `NearestPolygon` [C] |
| `path_block.go:185` (detour second leg) | 0x4F7BF0 passes startPoly 0 → 0x66C020 → 0x66C710 [C] | `FindPolygon`, then `NearestPolygon`; today a nil start aborts [C] |
| `particles_hooks.go:417` (terrainBodySkips) | 0x41B640 reads body +0x20E and the stored floor +0x218 [C i52/i55] | `bodyPolygon(a)` and `a.bodyFloor` [C] |
| `physics/drive.go` (hero step) | 0x6A45A0 per-substep 0x6AE610: rings from the stored polygon [C] | `Relocate(stored, candidate)`; nil → slide or reject [C] |
| `ai_play.go:1225`, `ai_exec_t3.go:171` | no mesh test for type 1 (surprise 1) [C] | drop the test [C] |
| `copyShare` start polygon | the `local_1c = 0x50AC20()` read at request entry (l.78), i.e. stored +0x20E [C] | already `bodyPolygon` [C] |
- [C] Not body sites: `path_block.go:169` (the detour target), `search_los.go:103` (the gate structure's polygon), `spawn.go`, `ground_drop.go`, `facility_play.go` and `mount_play.go` (placement-style lookups) are out of scope.

### CONFIDENCE
[C] for every original source listed. [S] for the drive.go rejection handling (slide versus restore follows the type rules in Q1).

### EVIDENCE
- 0x505DD0 l.302-312, 355-375 (`local_a8` → 0x66CB40 arg 9).
- 0x66CB40 l.24-40.
- 0x4F7BF0 l.113-124 (arg 9 = 0).
- 0x6B0450 l.20-34.
- 0x505DD0 l.78 and l.630-640 (copy call with `local_1c`).

### Go spec
See the table. `bodyPolygon` stays the single owner of +0x20E. Every listed body site reads it, and only spawn, unload and the planner fallbacks do fresh lookups.

---

## Q3. Can issuer == executor occur?

### ANSWER
- [C] **The only writer of share-flagged orders** (`0x4BAC60(..., flag = 1, issuer)`) is 0x661340 (ORDER), at l.89 and l.117. The other flagged callers 0x46A040 and 0x467590 pass `0, 0`.
- [C] **Issuer** = `*psVar4`, the record number of the unit the order was issued to.
  1. 0x661340 first queues the order on that unit with flag 0 (l.56).
  2. When the team flag is set, or for order 12, it queues the order with flag 1 on every member of the unit's leader's list (`0x4216D0` = leader via +0x37) whose task matches (l.58-91). The unit itself is not skipped.
  3. It then queues it on the leader itself when the leader differs from the unit (l.94 `psVar7 != psVar4`).
- [C] **Dedupe.** When the unit is a member of its leader's list, it is offered a flag-1 copy with issuer = itself. 0x4BAC60 compares the kind dword only (0x4BB9D0):
  - a running order of the same kind is not replaced (only BLOCK refreshes its deadline, and order 12 with changed params restarts);
  - a pending order of the same kind drops the new one.
  - The unit's own flag-0 copy was queued just before, so the self-copy is always dropped, and the stored flag and issuer stay 0 [C, i48 #3].
- [C] Save and restore copy stored records only, so no new pair appears.
- **Result:** a queue entry with Team set and Issuer == executor is never created.

### CONFIDENCE
[C].

### EVIDENCE
- 0x661340 l.28-118.
- 0x4BAC60; 0x4BB9D0 (`*this == *other`).
- `dq.py g 'thunk_FUN_004bac60\('`: the only non-zero flag arguments are in 0x661340.
- 0x4216D0.

### Go spec
- [C] `ai.Issue` already skips `m == u`; that is equivalent because the dedupe would drop the copy anyway.
- [C] `shareGoal` needs no self test. Retag i68's "[H] guide == en.rec" as unreachable. Keep the clear-then-3 behaviour only as the faithful fallback.

---

## Q4. Field +0x5C and the legged `src[0]`

### ANSWER
- [C] **Owner.** +0x5C belongs to the **world node** (unit +0x339 → node record, i67 layout), not to the track or the unit. It points to the node's track-set object.
  - Writer, load: 0x4F2F80 (l.117-126) allocates it with `operator_new(0x10)` → 0x4EB4F0 on every node load. When `<stage>.trk` exists, it sets the origin and loads the file through 0x4EB640 → 0x4EBA90 → 0x4EBB40 (i53).
  - Writer, unload: 0x449780 (l.66-71) frees it (0x41DFA0) and sets 0.
  - **Meaning:** non-zero ⇔ the node is loaded. For shipped data this is equivalent to stream state +0x43 == 1 [C by data: every node loads a stage].
- [C] **Readers in the path code (0x505DD0):**
  - normal branch, l.103-106: `0x422F10()` (clear) unless `+0x3C9 != 0 && node != 0 && node+0x5C != 0` (no task or list test);
  - coarse planner choice, l.113-115 and 457: plan on the /32 grid only when that same track condition is false, else route through the track graph (l.381-, 0x4EB760 / 0x4EB810);
  - share step 5, l.447-452: clear unless `+0x3C9 != 0 && task +0x2A5 == 14 && count(+0x432) != 0 && node != 0 && node+0x5C != 0`;
  - also the walker's detour clear (0x52DAA0 l.297-302, same as the normal branch), 0x4BFD70 MOVE_ON_TRACK and 0x65D6F0 `unit_dist_to_track` (i53).
  - The copy 0x6AC050 does not read it.
- [C] **Legged `src[0]`.** In the normal branch, when the goal is outside the node box or the node is unloaded (l.112):
  1. The coarse plan 0x66CB40 runs on (x/32, y/32, **0**) into +0x473; the header is the truncated start, `(trunc(x/32), trunc(y/32), 0)`.
  2. 0x66FAA0(32.0, 1.0) scales it (dis 0x5062D4..0x5062E7), and 0x66FA00(16.0, 16.0, 0) shifts it (0x41800000 ×2, 0; dis 0x5062EC..0x506301).
  3. The fine leg (start node c0 to end node c4) goes to the temporary list 0xA3CB28 and is shifted by the node origin (dis 0x506800..0x506822).
  4. 0x66E640 on +0x432 is called with `ftol(+0x473 header)` as the start and `ftol(+0x473 last)` (or the fine leg's last node when c4 == count) as the goal (dis 0x506827..0x5068D5).
  - So `src[0] = (32·trunc(ux/32) + 16, 32·trunc(uy/32) + 16, 0)` in **world** coordinates, with u = the unit position at plan time (0x4FEDB0).
  - Walk order then: coarse nodes 1..c0, the fine leg, coarse nodes c4+1..count−1, the goal.

### CONFIDENCE
[C].

### EVIDENCE
- 0x4F2F80 l.117-139; 0x449780 l.60-72; 0x4EB640.
- 0x505DD0 l.96-270, 425-460.
- dis 0x5062CF..0x506306 and 0x506800..0x5068D5.
- 0x66E640; 0x66FAA0; 0x66FA00.

### Go spec
- [C] `trackRouteRuns`: `onTrack(en) && RawTask == 14 && mover non-empty && sectorLoaded(sectorOf(en))`. With one stage the last term is always true. Replace the "[H] node +0x5C is not modelled" note with: +0x5C = node track set, non-zero ⇔ node loaded.
- [C] When the port plans a legged route (goal off the stage, coarse leg), set the `PlanList` start to `(32·trunc(wx/32)+16, 32·trunc(wy/32)+16, 0)` in world coordinates, then convert to stage-local. Today the port has no coarse planner, so this is a note for when one exists.

---

## Q5. Walk and copy iteration caps

### ANSWER
- [C] There is no counter in 0x6736E0 (one pass over the n sides), in the copy's segment loop (`k = 1..count(src)`, the count re-read each pass), or in the inner `do {} while (A != C)` of 0x6AC050.
- [C] **Proof that the inner loop is bounded by data.** Each pass recasts the same A→B in the next polygon N across the exit side.
  - t is an exact ratio of i32 cross products: `(float)num / (float)den`, with signs normalised. Reversing a side negates both num and den, so N's entry t on the shared side is bit-identical to the previous exit t.
  - For N to return r == 1, its exit t must be strictly greater than its entry t (`tOut > tIn`); otherwise it returns 0 (append B, next segment) or 2 (stop).
  - So the exit t strictly increases from pass to pass. A polygon has one exit t along a fixed line, so no polygon repeats. **Passes per segment <= number of polygons in the record.**
  - A vertex hit cannot cycle either: `tOut <= tIn` returns 0.
- [C] The outer loop is bounded by `count(src)`, which is the guide's list length.

### CONFIDENCE
[C].

### EVIDENCE
- 0x6736E0 decompile (single side loop; `local_18 <= local_14` → 0).
- 0x664B70 (int products); i68 Q5.
- 0x6AC050 l.97-186.

### Go spec
- [C] A cap of `len(nav.Polys)` passes per segment is exact. The current `len(nav.Polys)+2` is a superset and stays a [PORT] guard; it is unreachable. Retag its comment from "[S] terminates on convex polygons" to "[C] bounded by the polygon count (strictly increasing exit t)".
- [C] The outer loop needs no cap.

---

## Q6. Cleared path with no new path

### ANSWER
- [C] **What 0x422F10 resets** (dis 0x422F10..0x422F65):
  - clears +0x432 and +0x473 (0x40876F);
  - **+0x3E6 = 0**, the walker's node index (surprise 7);
  - **+0x3EA = 0**;
  - **+0x3F2 = 0**, the detour-active flag (set by 0x4F7BF0 l.169).
  - It does **not** touch the detour phase +0x3EE or waitInit +0x3FA.
  - Share step 5 also sets `wait +0x3F6 = +0x3FA` (0x505DD0 l.453).
  - **So the clear does reset the detour state**, and the port's `moveRequested(en.act, true)` matches [C].
- [C] **Actions.**
  - Neither 0x422F10, nor 0x505DD0's share branch, nor the executors' status-3 handling sets an action. 0x4BE770 l.143-147 and 0x4BED40 l.90-93 only clear +0x32 on other results; 0x4BFA10 only tests the issuer.
  - The walker 0x52DAA0 runs its node-follow block only when `count(+0x432) != 0 && +0x3E6 != count` (l.352-353). Its end-of-path idle (`0x508B90(0, 1)`, l.479-491) is inside that block, so an emptied list does not trigger it.
  - The walk speed 0x4F0B50 uses the list only to cap speed near the next node (l.170-205). It does not stop the action.
  - [S] So the original leaves the unit in its current action. A unit that was walking keeps the walk action with no path.
  - **Open:** whether some other per-frame routine returns such a unit to idle, or whether it keeps walking straight. Static reading of 0x52C490 / 0x52DAA0 did not find one.

### CONFIDENCE
[C] for the resets and for the functions that do not change the action. [S] for "the action persists". Open for the visible result.

### EVIDENCE
- dis 0x422F10..0x422F65.
- 0x4F7BF0 l.169; 0x51A8A0 (+0x1F9 is the link, a different field).
- 0x52DAA0 l.285-302, 352-353, 476-491.
- 0x4BE770 l.140-147; 0x4F0B50 l.165-205.

### Go spec
- [C] Keep the detour-flag reset in the step-5 clear. Add nothing for +0x3EE / +0x3FA. Set the wait counter from waitInit; the port already does this through `moveRequested`.
- [S] The 1:1 action is "no change". The port's `standAfterClear` idle is a [PORT] choice: a nil mover with the walk clip playing would be "walk in place", which the original cannot show, because its walk action still moves the body.
- **Runtime check that settles it:** break at 0x4BEBE9 (the return of `call 0x505DD0` at 0x4BEBE4 in 0x4BE770) with AL == 3 for a follower that was walking and whose guide has a non-empty list. Then watch, for the next 60 frames:
  - unit +0x215 (action) and +0x432 count;
  - body (+0x2F5 → +0x5C → 0x6AF310) +0x22C / +0x260 (walk slot speed);
  - unit +0xE / +0x12 (position).

---

## Q7. Node stream hysteresis

### ANSWER
- [C] **Tested point** (i67, re-checked):
  - per frame (0x44C800): the current camera slot's output pivot, `0x563C80(0x563DC0()) + 0x54` (x, y, z);
  - at mission start and load (0x41C810, 0x41BF40, 0x41D400, 0x41DFE0 / 0x41EA60): the controlled unit's position.
  - The box test is 3-D against the node box: z −5000..+5000, load ±8000.0 (0x9CF7A4), keep ±16000.0 (0x9CF7A0).
- [C] **How often:** 0x5479A0 runs every frame and only reports a pending change. The change itself (0x547630: load 0x4329E0 / unload 0x42AC40) runs on a later frame behind the loading screen (`DAT_00A48C5E == 3`), or immediately in debug state [S for the frame count].
- [C by data] **Shipped worlds with more than one node:**

  | World | Nodes |
  |---|---|
  | S1L1w | 1 |
  | S2L1w | 2 (S2L1, S2L1_2) |
  | S3L1w | 2 |
  | S4L1w | 4 |
  | S5L1w | 10 |
  | S6L1w | 8 |
  | S7L1w | 5 |

  Total 32, as in i67.
  - Example: S2L1 has centre x 768·32 = 24576 and width 16384, so its box is 16384..32768. S2L1_2 spans 0..16384. Whenever the pivot is in S2L1 with x < 16384 + 8000 = 24384, both nodes are loaded.
- [C] **The single-stage port diverges in scenarios 2-7.** The original loads (0x4329E0 shows the node's units) and simulates the neighbour nodes within 8000 of the pivot:
  - their units have body polygons;
  - they pass the share gate and get guide copies;
  - they appear in `unit_track_to_id` and camera-track scans.
  - The port simulates only `mp.stage`.

### CONFIDENCE
[C] for the rule, the point and the node counts. [S] for the deferred-frame count.

### EVIDENCE
- i67 Q1 (0x547630, 0x5479A0, 0x44C800, 0x41C810).
- Read-only grep `CreateNode` in `map/scenario{1..7}/S?L1w.wor`; the S2L1w X / Y / WIDTH fields.

### Go spec
- [C] Per frame: `loaded' = overlaps(box, pivot ± 8000) || (loaded && overlaps(box, pivot ± 16000))`, 3-D with node z −5000..5000, seeded with the hero position at mission start.
- [PORT] Until neighbour stages are simulated, keep `loaded ⇔ stage == mp.stage`. Retag the [H] in `path_share.go` as [C] divergence for S2-S7, not a guess.

---

## Q8. Strip tint deltas and "damage sim reads type"

### ANSWER
- [C] **Strip tint (0x717A90 on hud+0x1D69):**
  - returns 1 when minimap +0xE == 0, or when the stage index +8 is invalid (0x561320 = `0x41B3F0(i) == 0`);
  - returns 0 when the bound unit +0x13 is not a valid record (0x428B70 != 0);
  - else runs the window test.
  - +0xE is written only through the setter 0x6E0DC0:
    - 1 by 0x715D50 (minimap stage set) when the stage is valid (dis 0x715DE3..0x715DE8);
    - 0 by 0x70F9B0 (invalid-stage branch; dis 0x70F9BC..0x70F9C1) and by the reset 0x70E1D0.
  - So "+0xE == 0" ⇔ the minimap has no stage map. That is the port's "extents missing" case, which already returns true [S].
  - The bound unit is the controlled hero: set by 0x70E1D0 from DAT_00A47C36 and by 0x70FB70 on hero switch. 0x428B70 tests record validity, not death, so false only arises when the controlled record is missing.
- [C] **Damage armour.** 0x509E90 reads unit **+0x15D** at hit time: `(short)+0x15D * DAT_00A3CC00` (AMR_DEF) at l.36, and the level-3 event rule at l.70. 0x509950 and 0x49D5F0 also read the unit field (i68 Q6).
  - The port's combat sim seeds `cunit.armour` from the type row `earmorid` (`combat_play.go:304`). `syncRecord` (l.412) then writes it back over `u.ArmorLevel`.
  - This overwrites the equip upgrade (`card_inventory.go:378`), the spawn seed (`units_host.go:655`) and the carry-over value.

### CONFIDENCE
[C].

### EVIDENCE
- 0x717A90; 0x561320; 0x6E0DC0 and its callers (0x715D50, 0x70F9B0, 0x6E0900, 0x6E09D0); 0x70E1D0; 0x70FB70.
- 0x509E90 l.36, l.70.
- Go: `combat_play.go:296-304, 380-413`; `card_inventory.go:375-386`.

### Go spec
- [C] `minimapWindow`: keep `!ok → true`. Add `if the controlled unit's record is missing → false` before the window test. No other delta.
- [C] Combat sim:
  - seed `cu.armour = int(u.ArmorLevel)` from the record in `addUnit`, and refresh it in `refreshStats` from `u.ArmorLevel`, as is done for defense;
  - drop the type re-parse `atoi(r["earmorid"])` except as the fallback when no record exists;
  - stop `syncRecord` from writing `ArmorLevel` (the sim never changes armour).

---

## FACTS lines

- i69: AI bodies on foot (type 1) skip the per-substep mesh check 0x6AE610 in 0x6A45A0 unless knocked back (+0x246 > 0) (dis 0x6A6111..0x6A61E5); their polygon is re-derived only at frame end by 0x6ADFD0 when the int position changed (+0x2AC) or poly == 0; hero, mounts with rider and vehicles check every substep and restore the saved polygon on reject | 0x6A45A0,0x6ADFD0,0x6AE610 | C | i69#Q1
- i69: 0x6AE8E0 ring hit acceptance: h − prevFloor(+0x218) <= 0.0 (float 0x9CF5C4) || h < z || slope 0x6ACCF0 = nz/|nxy| > 0 || (layer && kind not in 9-11, 13-17, 19); for containable polygons nz > 0, so the first ring hit (d = 0..3, DFS in side order) always wins; no ±16 window, no step limit | 0x6AE8E0,0x6ACCF0,0x6645B0 | C (always-accept S) | i69#Q1
- i69: 0x6AE8E0 global branch: G = 0x6AAE70 (2-D query x ± 1, y ± 1, no z window; per record highest floor <= z else lowest above; above preferred only if |above − z| < 4.0 (double 0x9CF788) and closer); G dropped when the body had a polygon and G is in the same record; accepted if |h − z| <= 30.0 (double 0x9DD790); else kept only when 0x6AB1B0's nearest record equals G's (0x6AB1B0 returns a record, never a polygon); CORRECTS h2 Q2.22 "_DAT_009DD790 = 0" | 0x6AE8E0,0x6AAE70,0x6731D0,0x6AB1B0 | C | i69#Q1
- i69: position set 0x4FEDF0 → 0x6AEE40 on an awake body (+0x2AE wake slot, 0x6AD980) stores the position only if relocation (rings, same-record drop) and the collision test 0x68DE40 pass; else the polygon is cleared and the unit stays put (set_unit_pos 0x6554F0, dismount); a sleeping body is moved without relocation; placement 0x6B0450 = 0x6AAE70, r = 0 | 0x6AEE40,0x6554F0,0x6B0450 | C | i69#Q1
- i69: body-polygon consumers: planner start 0x505DD0 passes body +0x20E when +0x212 == node mesh, else 0x66CB40 falls back to 0x66C020 then 0x66C710; the detour second leg 0x4F7BF0 passes 0; copy start = 0x50AC20 at request entry; 0x41B640 and 0x54B480 read the stored +0x20E / +0x218 | 0x505DD0,0x66CB40,0x4F7BF0 | C | i69#Q2
- i69: share-flagged orders come only from 0x661340 (issuer = the ordered unit); its own flag-0 copy is queued first, so 0x4BAC60's same-kind dedupe drops the self-copy and the leader branch excludes it: issuer == executor never occurs | 0x661340,0x4BAC60 | C | i69#Q3
- i69: node +0x5C = the node's track-set object, allocated on every node load 0x4F2F80 (with or without .trk) and freed and zeroed by unload 0x449780, so non-zero ⇔ node loaded; path code keeps the path / routes by track when +0x3C9 != 0 && node+0x5C != 0 (share step 5 also needs task 14 and a non-empty list) | 0x4F2F80,0x449780,0x505DD0 | C | i69#Q4
- i69: legged plan src[0] = ftol(+0x473 header after 0x66FAA0(32,1) and 0x66FA00(16,16,0)) = (32·trunc(x/32)+16, 32·trunc(y/32)+16, 0) world, coarse start z = 0 | 0x505DD0,0x66FAA0,0x66FA00,0x66E640 | C | i69#Q4
- i69: 0x6AC050 inner walk loop is bounded by the record's polygon count: exit t is an exact i32 ratio, identical on the shared side and strictly increasing, else r = 0/2; the outer loop is bounded by count(src) | 0x6736E0,0x6AC050 | C | i69#Q5
- i69: 0x422F10 clears +0x432 / +0x473 and zeroes +0x3E6 (walker node index; i68 "+0x1F3" was short*-scaled), +0x3EA and +0x3F2 (detour-active flag, set by 0x4F7BF0); i30b walker fields +0x1F9/+0x1FB/+0x1FD are bytes +0x3F2/+0x3F6/+0x3FA; no action is set by the clear, the share branch or the executors' status-3 path (visible result open) | 0x422F10,0x52DAA0,0x4F7BF0 | C | i69#Q6
- i69: multi-node shipped worlds: S2 2, S3 2, S4 4, S5 10, S6 8, S7 5 nodes (S1 1); neighbours within 8000 of the camera pivot are loaded and simulated, so the single-stage port diverges in scenarios 2-7 | 0x547630,0x44C800 | C | i69#Q7
- i69: 0x717A90 returns 1 when minimap +0xE == 0 (only written by setter 0x6E0DC0: 1 by 0x715D50 for a valid stage, 0 by 0x70F9B0 and reset 0x70E1D0) or the stage index is invalid, 0 when the bound hero record is invalid; damage 0x509E90 reads unit +0x15D, so the Go combat sim must seed armour from the record, not the type | 0x717A90,0x6E0DC0,0x509E90 | C | i69#Q8
