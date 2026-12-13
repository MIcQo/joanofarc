# i67: sector +0x43, unit +0x15F, polygon walk 0x6736E0, onTrack, view test

Inputs: i66 Q2 (share-mode copy 0x6AC050 and its open points), i65 §1 (path share), i12 §2.4 (world node record), i53 (tracks), i32 (0x717A90).
Tags: [C] read from code with constants resolved, [S] strongly supported, [H] inferred. A tag on a bullet covers its sub-bullets and numbered steps. EVIDENCE lists and pseudo-code blocks carry the CONFIDENCE of their section.

Summary of corrections:
- i66 read sector +0x43 as "the sector has its own mesh" [S]. That reading is wrong. +0x43 is the stream state of the **world node record** (the `.wor` CreateNode, record 0xAC). 0 means unloaded and 1 means loaded (stage `.pfd`, `.trk`, `.cm`, `.stg` and the rest read in) [C].
- FACTS l.43 calls `DAT_A45F3E+0x7A` / `+0x72` a "units list", and FACTS l.1168 says "any unit's stage set". Both are the world's node list (pointer array / count) and a loaded node's camera set [C].
- i66 read the 0x6736E0 return value 2 as "blocked" [S]. It is a geometric miss: the segment does not overlap the polygon. "Blocked" is decided by the caller from the neighbour state +0x20 [C].
- Q2's premise does not hold. Unit +0x15F is the armour item id. Neither the share code 0x505DD0 nor the copy 0x6AC050 reads or writes it (grep of both decompiles: 0 hits) [C].

---

## Q1. Sector record +0x43

### ANSWER
- [C] **Owner.** Unit +0x339 points to a **world node record** (0xAC bytes, ctor 0x41B5C0 = memset + `node[0] = world`; layout in i12 §2.4). One node exists per `.wor` CreateNode. Relevant fields:
  - `+0x08` box {minX, minY, minZ, maxX, maxY, maxZ}, with z fixed at -5000 / +5000;
  - `+0x20` name;
  - `+0x43` u8 stream state;
  - `+0x44` / `+0x48` int origin;
  - `+0x4C` / `+0x4E` grid dims;
  - `+0x54` / `+0x58` PFD and PFD-m;
  - `+0x5C` TRK set;
  - `+0x60` CM set;
  - `+0x64` / `+0x6C` scene-sector count and array;
  - `+0x8C` / `+0x90` linked unit list head / tail (unit links +0x33D / +0x341);
  - `+0x94`, `+0x9C`, `+0xA0` other object lists.
  - The world element (`DAT_00A45F3E`) holds the node array at `+0x7A` and the count at `+0x72`.
- [C] **Values.** The field takes four values, all written inside the streamer 0x547630:
  - 0 = unloaded;
  - 1 = loaded;
  - 2 = load pending;
  - 3 = loaded and still wanted.
  - States 2 and 3 exist only while 0x547630 runs. Before it returns, every 2 becomes 0 and is then loaded (→ 1), and every 3 becomes 1. Any other reader therefore sees only 0 or 1.
- [C] **Writers (complete).**
  - 0x547630 is the streamer:
    1. Nodes overlapping the load box: 0 → 2.
    2. Nodes overlapping the keep box: 1 → 3.
    3. Every node still at 1 is unloaded by 0x42AC40.
    4. Every node at 2 is set to 0 and then loaded by 0x4329E0.
    5. Every node at 3 is set back to 1.
  - 0x4329E0 is the node load. If the value is 0 it sets 1, then runs the stage loader 0x4F2F80 (`.PFD`, `.PFD`-m, `.trk`, `.cm`, `.stg`, `.gri`/`.pln`, `.por`). It then shows the node's objects: the +0x94 list via vtbl+0x1C, the units of +0x8C via 0x442820, and the +0x9C list via 0x456FB0.
  - 0x42AC40 is the node unload. If the value is not 0 it hides the units and objects and frees the stage data, then sets 0. Its callers are 0x547630, the world teardown 0x4426A0 (every node), and the node destructor 0x43D340.
  - 0x485130 is the save reader. It forces 0 on every node, and streaming then rebuilds the state (i12).
  - The ctor memset gives 0.
  - Other `+ 0x43) =` hits in the dump belong to other objects: 0x45A010 / 0x45A4D0 (config CFG+0x43), 0x6CA040 / 0x6CA090 / 0x6CA170 / 0x6CAD50 / 0x6CB9E0 (cut-scene objects), 0x4AA3C0 / 0x4AB330 / 0x4ACE90 (dword timestamps of a talk object), 0x4AF070, 0x59FBB0, 0x6B0D10, 0x462610, 0x7BDC8A / 0x7BE36F (CRT), and 0x4941B0 (mouse cursor). The save node reader 0x484E40 reads the raw 0xAC bytes, so the saved byte sits there briefly until 0x485130 forces 0.
  - Nothing else writes the field. In particular, the gate / polygon-state writer (`SetBlocked`, 0x675660 rooms) and the mesh-change code do not touch it.
- [C] **When it is set: the streaming rule.**
  - The streamer runs with two boxes around a centre point `c`:
    - load box = `c ± 8000.0` in x, y and z (`_DAT_009CF7A4`);
    - keep box = `c ± 16000.0` (`_DAT_009CF7A0`).
  - Node selection is the world spatial query 0x429090 → 0x54AD90. A node matches when its box overlaps the query box: inclusive on every axis, `a.min <= b.max && b.min <= a.max` (0x60D6B0).
  - Mission start 0x41C810 (also 0x41BF40, 0x41D400 and the load path 0x41DFE0 / 0x41EA60): `c` = the controlled unit's position (`0x41B3C0(0x4203C0())+0xE`).
  - Per frame 0x44C800: `c` = the current camera slot's output pivot (`0x563C80(0x563DC0()) + 0x54`, i45: +0x54..+0x5C pivot).
    - The step first asks 0x5479A0 whether anything would change: a node in the load box is unloaded, or a loaded node is outside the keep box.
    - If something would change, it sets a pending flag and opens the loading screen (0x6E5700). The load itself runs on a later frame, when `DAT_00A48C5E == 3` [C for the branch, S for the frame count].
    - In debug state `DAT_00A5D384` it loads at once.
  - Result: a node is loaded when the pivot is within 8000 of its box. It stays loaded until the pivot is more than 16000 from it.
  - Shipped nodes are 16384 × 16384 (512 × 32) or 14080 × 14080 (440 × 32). So the node under the camera plus every neighbour closer than 8000 is loaded, and a node is unloaded only after the pivot moves more than 16000 away from its box [C by data].
- [C] **Readers (complete sweep).** Searched: functions reading 0x339 and `+ 0x43)`, functions reading `DAT_00a45f3e` and `+ 0x43)`, and node-array indexing patterns.
  - 0x505DD0: share step 6 (gate for 0x6AC050), plus the normal branch. In the normal branch, a goal outside the node box or an unloaded node selects the coarse planner (0x66CB40 on /32 cells), and the planned nodes are cut at the first one outside the box or on an unloaded node (l.112, 137, 457, 485).
  - 0x4FEE60: unit relink / visibility. It shows or hides the unit body on node change by the state of +0x43 and unit +0x2ED.
  - 0x49DA30: ground pickup (FACTS i51/i53).
  - 0x5130A0: terrain-grid line of sight. It needs a loaded node for the height grid.
  - 0x653400: `unit_track_to_id`. It searches the tracks of loaded nodes only.
  - 0x653A90: WAIT of start_cut_scene_camera. It scans the camera sets of loaded nodes.
  - 0x44C800: per-frame camera tracks of loaded nodes.
  - 0x547630 / 0x5479A0: the streamer itself.
- [C] **Unit → node mapping.** 0x4FEE60 is the unit position commit, reached from the position setter 0x4FEDF0. It calls `0x54A2C0(&node, &sector, pos)` when unit +0x335 is non-zero. +0x335 is the unit's world element: dis 0x4FEEAE..0x4FEEB7 passes `ECX = [unit+0x335]` to 0x54A2C0, which uses it as the world (+0x72 / +0x7E / +0x82 in 0x429090). It is set by 0x4FED00 from CreateUnit 0x558A60 and the other spawners. This sharpens FACTS i6 "unit region ref" [C]. The lookup, checked against the disassembly:
  1. If the current node and the current scene sector (+0x345) are both set and the point is inside that sector's box (`sector+0x20`), nothing changes (return 1).
  2. Otherwise, query the world's node tree with the point box. If the current node's box (`node+8`) contains the point, the current node is scanned first.
  3. In each candidate node, scan the scene sectors (`+0x6C[i]`, count `+0x64`) for one whose box (`+0x20`) contains the point. The first hit sets node and sector (return 2).
  4. Otherwise the result is the current node if its box contains the point, else the first overlapping node, else **0** (return 0).
  - In 0x4FEE60, a non-zero result that differs from +0x339 relinks the unit (0x437770: unlink from the old node's +0x8C / +0x90 list, append to the new one, set +0x339).
  - A **0 result leaves +0x339 unchanged** (`if (local_c != 0) 0x437770`): a unit that leaves every node box keeps its last node.
  - +0x339 is cleared only by 0x43EB10 (unlink, from 0x4FED00 when the world element changes, and on unit removal) and by the save-section reader 0x47E300 (then relinked on the first position commit).
  - Every point box test uses 0x60D5F0. It is inclusive on both ends and 3-D: `min <= p <= max` per axis, with node z ±5000.
- [C by data] All 32 shipped CreateNodes have a `<NodeName>.pfd` (7 worlds checked read-only). So "loaded" implies "has a walk mesh" for shipped data, and no node loads without a mesh.

### CONFIDENCE
[C] for the writers, values, streamer boxes, readers and the lookup (decompile plus dis 0x54A2C0..0x54A3EC, 0x5477F1 ECX = node). [S] for the number of frames the deferred load takes under the loading screen.

### EVIDENCE
- 0x547630 l.17-58 (states 0 → 2, 1 → 3, 1 → 0x42AC40, 2 → 0 then 0x4329E0 with ECX = node at dis 0x5477F1, 3 → 1).
- 0x4329E0 l.15-16 (`if +0x43 == 0: +0x43 = 1; 0x4F2F80`). 0x42AC40 (`if +0x43 != 0 ... +0x43 = 0`).
- 0x485130 l.79 (`+0x43 = 0`). 0x41B5C0 memset (i12).
- 0x44C800: `local_74` = 10 dwords from slot+0x50, `0x60D430(local_70 = slot+0x54)`, ±8000.0 at 0x9CF7A4 and ±16000.0 at 0x9CF7A0, then 0x5479A0 / 0x547630.
- 0x41C810 l.71-86 (centre = unit +0xE).
- 0x60D6B0 (overlap). 0x60D5F0 (inclusive containment).
- 0x54A2C0 dis: `ecx = [sector]+0x20` at 0x54A2EC; `ecx = [node]+8` at 0x54A340; `ecx = node+0x6C[i] + 0x20` at 0x54A3E6.
- 0x4FEE60 l.37-41, 81-103. 0x437770. 0x4FED00.
- Other readers: 0x5130A0 l.52/70, 0x653400 l.19, 0x653A90 l.20.

### Go spec
- **The rule** (`aiRuntime.shareOwnMesh(en, goal)`) [C]: `n := sectorOf(en); n != nil && n.loaded && n.box contains goal`. The box test is inclusive and 3-D: `minX <= gx <= maxX && minY <= gy <= maxY && -5000 <= gz <= 5000`. The goal z is the guide node's z.
  - `world.Stage.Contains` is 2-D and half-open (`x < Origin+Size`). Use an inclusive variant for this test.
  - The box is `Origin .. Origin+Size`, the same numbers as the node box (`cx ± w/2`).
- **`sectorOf(unit)`** [C]: the stage whose box contains the unit position (inclusive); ties go to the current stage. Keep the last stage when the unit is outside every stage (sticky). Return nil only for a unit never linked.
  - With the square non-overlapping shipped nodes, `World.StageAt` plus stickiness gives the same answer. The scene-sector tie-break only matters on shared edges [S].
- **`loaded`** [C]: one flag per stage, recomputed by the stream step:
  - `loaded' = overlaps(c ± 8000) || (loaded && overlaps(c ± 16000))`;
  - `c` = the hero position at mission start, then the camera pivot each frame;
  - overlap is inclusive per axis, with node z ±5000.
- **Port mapping** [S]: the port loads and plays only `mp.stage` (the stage the main character starts on). The equivalent today is `loaded ⇔ stage == mp.stage`, so `shareOwnMesh = sectorOf(en) == mp.stage && inclusiveContains(mp.stage, goal)`.
  - When the port starts streaming neighbour stages, switch to the hysteresis rule above.
  - Units outside `mp.stage` would get the copy in the original when their node is within 8000 of the pivot. The single-stage port cannot do that [H: divergence only for multi-node worlds S2, S3, S4, S5, S6, S7].
- **`no sector → status 3`** (i66 step 4) [C]: with stickiness this happens only for a unit never linked. The Go `shareGoal` lacks this test. Add `sectorOf(en) == nil → PathFollowing (3)` after the "on goal" test.
- **The normal planning branch** [C, context]: off-node or unloaded goals use the coarse planner and cut the result at the first node outside the box or on an unloaded node. That is outside this question's scope, but it is the same `loaded` flag.

---

## Q2. Unit +0x15F

### ANSWER
- [C] **Owner and type.** The unit record. +0x15F is an i16 **armour item id** (1-based index into the item table 0xA58F50, stride 0x2BF; 0 = none). Next to it, +0x15D = armour level (i16).
- [C] **Initial value.** 0x4F8550 (unit type setup, called by unit create 0x51DFC0 from CreateUnit 0x558A60 and other spawners, and by the carry-over restore 0x4C96F0) writes `+0x15F = type +0x16F` and `+0x15D = type +0x16D`.
  - Type +0x16F is set by the unit.res parser 0x525080 only when the key reads `EArmorCode`. The value is `0x4A36C0(code)`: a case-insensitive search of the item codes, returning index + 1, or **0 when the code is unknown**.
  - The type table is memset to 0 at allocation (0x524E30 l.37), so a type without `EArmorCode` gives **0**.
  - This settles i66's "init of +0x15F [S]" as [C].
- [C] **Writers.**
  - 0x4F8550: create / type set, as above.
  - 0x4C96F0: carry-over restore. It calls 0x4F8550 first, then block-copies `+0x11C..+0x16E` (0x53 bytes) from the carry-over record, which covers +0x15D and +0x15F. The previous mission's armour therefore wins.
  - 0x6D8AC0: inventory equip, l.199 and l.266, `+0x15F = item +4` when the item level beats +0x15D (FACTS i29).
  - 0x6562B0: script `set_unit_armor_id` (builtin 117 = 0x75, dispatcher 0x649920). It writes an i16 when the unit is valid (`0x428B70 == 0`).
  - The save section reader copies the record verbatim (0x47DE30 rec[0x432]).
- [C] **Readers.**
  - 0x656300 `get_unit_armor_id` (118);
  - 0x639B40 (portrait rule);
  - 0x6F9B60 (hero strip, i66 Q1);
  - 0x4AA3C0 / 0x4AB330 (talk-portrait pickers: speaker name → `<HERO>1..3` by the named hero's `<HERO>_ARMOR_LVn`);
  - 0x6D8AC0 (equip compare).
  - The other `+0x15f` hits belong to other objects: the material record (0x5FF4A0, 0x6014D0, 0x6026A0, 0x602750; FACTS l.491), a UI coordinate constant in 0x6D6740, and the credits widget array in 0x6B56B0 (`param_1 + i*0xB7 + 0x15F`).
- [C] **Path use.** None. 0x505DD0 and 0x6AC050 contain no `0x15f` reference, and none of their callees in the share branch touches the unit's armour. No path or share open point is tied to +0x15F.

### CONFIDENCE
[C] (decompiles of 0x4F8550 l.85-86, 0x525080 l.349-353, 0x4A36C0, 0x524E30 l.35-37, 0x4C96F0, 0x6562B0, 0x656300; `dq.py g "0x15f\)"` hit list).

### Go spec
- [C] At unit creation, `+0x15F = itemIndex1(type.EArmorCode)`: 1-based, case-insensitive, 0 when the key is absent or the code is unknown. `+0x15D = type +0x16D`.
- [C] For carry-over units, take both fields from the carry-over record, not from the type.
- [C] The Go `uArmorID = 0x15F // i16` in `internal/gameplay/script/builtins_units.go` matches.
- [S] `hud_strip.go` falls back to `t.Def.Raw["earmorcode"]` when nothing was worn. That is equivalent only while +0x15F is never written elsewhere. The 1:1 form is to seed +0x15F at spawn and always read it.

---

## Q3a. Polygon walk 0x6736E0

### ANSWER
- [C] **Signature.** `int __thiscall walk(mesh, int *next, int2 *C, int poly, int Ax, int Ay, int Bx, int By)` (ret 0x1C). ECX is the mesh object (`0x6AAC10(1)`), and polygons come from `mesh+0x14 → 0x637DA0(id)` (`+0x24[id-1]`).
  - Polygon record fields: `+0x28` vertex count n, `+0x30` vertex pointer array (vertex +0 x, +4 y, ints), `+0x34` neighbour pointer array (neighbour +0 = id), `+0x20` state.
- [C] **Algorithm** (all integer except t):
  ```
  *next = 0
  tIn  = +1e10   (0x501502F9)
  tOut = -1e10   (0xD01502F9)
  for j = 0 .. n-1:                     // original k = j+1
      V0 = vert[j]; V1 = vert[(j+1) % n]; nb = nbr[j]
      // 0x664B70, int32 arithmetic (wraps)
      den  = (By-Ay)*(V1x-V0x) - (Bx-Ax)*(V1y-V0y)
      num  = (V0y-Ay)*(V1x-V0x) - (V0x-Ax)*(V1y-V0y)   // t numerator
      sNum = (Bx-Ax)*(V0y-Ay) - (By-Ay)*(V0x-Ax)       // edge parameter numerator
      if den < 0 { den, num, sNum = -den, -num, -sNum }
      if den == 0 || sNum < 0 || sNum > den: continue
      t = float32(float64(num) / float64(den))   // fild/fidiv, fstps
      cr = (Bx-Ax)*(V1y-V0y) - (By-Ay)*(V1x-V0x)        // int32
      if cr < 0 { tIn = t }                              // overwrite, not min
      else { tOut = t; if nb != nil { *next = nb.id } }  // overwrite; next kept if nb nil
  if !(tOut > tIn)            return 0
  if tOut < 0.0 || tIn > 1.0  return 2
  if tOut <= 1.0 {
      C.x = Ax + int32(trunc(float32(Bx-Ax) * tOut))   // fild * fmuls, __ftol
      C.y = Ay + int32(trunc(float32(By-Ay) * tOut))
      return 1
  }
  return 0
  ```
- [S] Precision: t is `fild num / fidiv den` stored as float32, and C uses `fild dx; fmuls t; __ftol`. The Go float32 forms above equal the original only when the FPU runs at 24-bit precision (D3D default, as assumed in i66 Q3). At 53-bit precision, compute `num/den` and `dx*t` in float64 and round only t to float32. The difference is at most one unit in C on rare products.
- Meaning of the result [C]:
  - 0: B lies inside the polygon (exit beyond B), or degenerate (no exit side, or tOut <= tIn).
  - 1: the segment leaves through a side at C. `*next` = that side's neighbour id, or 0 for a wall.
  - 2: the segment does not overlap the polygon at all (A is past the exit, or B is before the entry).
- Details [C, except where tagged]:
  - "Last side wins". With a convex polygon, at most one entry and one exit side match, except at a vertex, where both adjacent sides match with the same t. Then the later side's neighbour is taken. If that later side is a wall, the earlier neighbour is kept, because `*next` is only written for a non-null neighbour.
  - The `cr` sign convention is the original's [C]. With the PFD's counter-clockwise polygons (Go `NavPoly.Verts`), `cr >= 0` is the leaving [S] side.
  - Side j joins `Verts[j]` and `Verts[(j+1)%n]` and has neighbour `nbr[j]`. This is the Go `Neighbors[j]` convention (dis 0x673749..0x673789, `+0x34[k-1]` at 0x673852).
  - The extra `0x4EEB80(A - V0)` per side builds an unused temporary.

### Use in 0x6AC050 (completes i66; i66 already had `last = C`)
- [C] Per segment (A, B), with `last = A` and the flag set:
  ```
  loop:
      if poly == 0 || A == B: next segment (flag stays set)
      r = walk(poly, A, B)
      r == 0: append B (z = PolyHeight(poly, B)); next segment
      r == 1:
          if next == 0 || poly(next).state == 1 (blocked):
              append C (z = PolyHeight(poly, C)); STOP the copy
              (when next == 0, the cross-record search 0x6731D0 runs first,
               but every exit goes through 0x6AC6CF = stop)
          poly = next; last = C      // dis 0x6AC6E1: ECX = -0x90 (last); A is NOT moved
      r == 2: if last != A: append last (z = PolyHeight(poly, last)); STOP
      if A == C: STOP                // dis 0x6AC7C1..0x6AC7D4
      goto loop                      // recast the same A→B in the new polygon
  ```
- [C] A never advances inside a segment. Each pass recasts A→B against the next polygon, and the entry side then shows up as `tIn` (`cr < 0`).
- [C] Narrow polygons (state -1) pass. Only state 1 blocks.
- [C] Appended nodes are `(float(x + rec.i08), float(y + rec.i0C), PolyHeight)`, plus ftol copies (i66). Their x and y are integral; they are not `guideNode + floatOffset`.
- [C] Segment endpoints use the truncated offset (i66: `offX = ftol(dx)`, an int argument): `A = ftol(src[k-1].x + float(offX) - rec.i08)`, and the same for y and for B. That is `trunc(a + trunc(d))`, not `trunc(a + d)`.
- [H, open] Which node is `src[0]`: the guide list as stored in guide +0x432, whose first node may be the plan-time start or an already-passed node. The Go builds `[guidePos] + Remaining()`. That changes which segment attaches first. Settle it by reading how 0x66E8D0 indexes the list and what 0x505DD0 / the walker store at index 0.
- Coordinates are record-local ints. Shipped stage origins are multiples of 32 and units inside the stage have local coordinates >= 0, so `trunc(world) - origin == trunc(world - origin)` [S].

### Go spec (replaces the inMesh approximation in `copyGuidePath`)
- [C] Add `func (m *NavMesh) Walk(poly *NavPoly, ax, ay, bx, by int32) (r int, next int32, cx, cy int32)` following the pseudo-code exactly, with int32 products, a float32 t and the multiply plus truncation for C (precision per the [S] note above). `next` is the 1-based polygon id or 0.
- `copyGuidePath` [C, except where tagged]:
  - Work in stage-local ints: `trunc(world - Origin)` [S: equal to the record-local frame for shipped data].
  - Offset: `offX = int32(dx)` and `offY = int32(dy)` first, then `A = int32(node.x + float32(offX) - Origin.x)`, and the same for y and B.
  - Start polygon = the body polygon +0x20E in the original. The port has none; `FindPolygon` at the unit is the stand-in [H]: its ±16 z window can pick another floor where the original keeps the body's polygon.
  - Per attached segment, run the loop above.
  - Append B, C or `last` as `float32(x) + Origin.x`, `float32(y) + Origin.y`, z = `m.PolyHeight(poly, x, y)`.
  - Stop on a blocked or missing neighbour, on r == 2, or when C == A.
  - Never switch stage.
- [C] Delete the `inMesh` node filter. It accepts nodes the walk would clip, and it never appends the crossing point.

---

## Q3b. View test 0x717A90 and `onTrack`

### ANSWER
- [C] **0x717A90** (`__fastcall`, ECX = minimap / view object hud+0x1D69) is already settled by i32. It returns:
  - 1 when the minimap is off (`+0xE == 0`) or the stage index is invalid (`0x561320(+8) != 0`);
  - 0 when the hero (`+0x13`) is invalid;
  - otherwise `abs(ftol(x - heroX)) < ext.x/2 && abs(ftol(y - heroY)) < ext.y/2`, where ext = the zoom-0 extents at `[+4]+0x21` / `+0x25` and `/2` is integer division.
  - It is **not** used by the share or path code.
  - Go already has it as `hudRuntime.minimapWindow` (card_inventory.go, `ps.onMap`). `hud_strip.go` still counts it as true [H in the code comment]. Wire `Active = ... && ps.onMap(pos)` (nil → true).
- [C] **`onTrack`** in share step 6 is exactly `unit +0x3C9 != 0` (track id field). It has no task or +0x5C test (dis 0x50600B..0x50604C, l.456).
  - Step 5's path-clear exception is a separate test: `+0x3C9 != 0 && task +0x2A5 == 14 && list non-empty && node +0x5C != 0` keeps the path.
  - **Writers of +0x3C9:**
    - 0x427B50 `set_unit_track` (script);
    - 0x4BFD70 MOVE_ON_TRACK (order 9) = p1;
    - 0x4BFA10 orders 7/8: `= order+0x2E` (4th parameter) when non-zero, before 0x505DD0; set to 0 when the action is 0x40/0x41/0x42/0x3C/0x29/0x4E (hit, knock or die);
    - 0x6520D0 `curr_task`: a member with task 0 copies the leader's +0x3C9 when the leader's task != 12.
  - **Clears:**
    - 0x4C1670 (order end; clears when the order's +0x2E != 0; from 0x4BB660 and 0x4BFA10);
    - 0x4C17A0 (always; from the order interrupt 0x4BB660 and the 0x4BFD70 end paths).
  - The save copies it verbatim.

### Go spec
- `func (rt *aiRuntime) onTrack(en *aiEnt) bool { return rt.ps != nil && rt.ps.unitTrackID(en.rec) != 0 }` [C]. Replace the constant `false`.
- The port writes +0x3C9 only from the script builtins (`set_unit_track`, the leader copy in builtins_units.go:1033). Gaps [C]:
  - the MOVE_ON_TRACK executor must store p1;
  - orders 7/8 must store a non-zero 4th parameter;
  - order end and interrupt must clear it (0x4C1670 / 0x4C17A0);
  - the hit, knock and die actions in 7/8 must clear it.
  - Until those exist, `onTrack` is true only for script-assigned tracks.

---

## FACTS lines

- i67: sector +0x43 = world node (rec 0xAC, `.wor` CreateNode, unit +0x339) stream state: 0 unloaded, 1 loaded, 2/3 transient inside 0x547630 only; set by 0x4329E0 (→ 0x4F2F80 stage load), cleared by 0x42AC40 (callers 0x547630, 0x4426A0, 0x43D340) and save read 0x485130; no gate / mesh writer; corrects i66 "own mesh" [S] and FACTS l.43 "units list" (`DAT_A45F3E+0x7A/+0x72` is the node list) | 0x547630,0x4329E0,0x42AC40,0x485130 | C | i67#Q1
- i67: node streaming: load nodes overlapping centre ± 8000.0 (0x9CF7A4), unload loaded nodes outside centre ± 16000.0 (0x9CF7A0), inclusive box overlap 0x60D6B0; centre = controlled unit position at mission start (0x41C810), then camera slot pivot +0x54 per frame (0x44C800, deferred behind the loading screen via 0x5479A0); shipped nodes are 16384 or 14080 square and all 32 have a .pfd | 0x44C800,0x41C810,0x5479A0,0x60D6B0 | C | i67#Q1
- i67: unit → node 0x54A2C0 from 0x4FEE60 (when +0x335 world set): keep while inside the current scene sector box (+0x20); else the first node (current first if its box +8 contains the point) with a scene sector (+0x6C) containing the point; else current if it contains, else first overlapping node, else 0; 0 leaves +0x339 unchanged (sticky); relink 0x437770 | 0x54A2C0,0x4FEE60,0x437770 | C | i67#Q1
- i67: node +0x43 readers: 0x505DD0 (share copy gate and normal-plan cut), 0x4FEE60 (show/hide), 0x49DA30, 0x5130A0 (grid LOS), 0x653400 (unit_track_to_id), 0x653A90 (cutscene wait), 0x44C800 (camera tracks), 0x5479A0 | see addr | C | i67#Q1
- i67: Go share own-mesh rule: sectorOf(unit) loaded && goal inside its box (inclusive, z ±5000); port with one loaded stage: sectorOf(unit) == mp.stage; add "no sector → 3" | 0x505DD0 | C (port mapping S) | i67#Q1
- i67: unit +0x15F = armour item id i16 (1-based, 0 none): init 0x4F8550 = type +0x16F (0x525080 EArmorCode via 0x4A36C0, unknown/absent → 0; type table memset 0x524E30), carry-over 0x4C96F0 block copy +0x11C..+0x16E overrides; writers 0x6D8AC0, 0x6562B0 set_unit_armor_id (117); readers 0x656300 (118), 0x639B40, 0x6F9B60, 0x4AA3C0/0x4AB330 talk portraits; not read by 0x505DD0/0x6AC050 | 0x4F8550,0x525080,0x4C96F0,0x6562B0 | C | i67#Q2
- i67: polygon walk 0x6736E0(mesh; &next,&C,poly,A,B ints): per side j (verts j→j+1, nbr j) with den != 0 and 0 <= s <= den: t = float32(num/den); cr = (B-A)×(V1-V0) < 0 → tIn = t else tOut = t, next = nbr id if non-null (last side wins, inits ±1e10); return 0 if tOut <= tIn, 2 if tOut < 0 or tIn > 1 (miss, not "blocked"), 1 with C = A + trunc((B-A)*tOut) if tOut <= 1, else 0 | 0x6736E0,0x664B70,0x663A30 | C | i67#Q3
- i67: 0x6AC050 walk keeps A fixed per segment: after a free crossing poly = next and last = C (dis 0x6AC6E1), recast A→B; stop when C == A; blocked = neighbour +0x20 == 1 (narrow passes); r 2 appends last only if last != A | 0x6AC050 | C | i67#Q3
- i67: 0x6AC050 endpoints use the truncated offset A = ftol(src.x + float(ftol(dx)) - rec.i08); appended x, y are integral (local int + record origin), z = 0x664180; src[0] identity open [H] | 0x6AC050 | C (src[0] H) | i67#Q3
- i67: share onTrack = unit +0x3C9 != 0 only; writers 0x427B50, 0x4BFD70 (p1), 0x4BFA10 (order +0x2E, cleared on actions 0x40-0x42/0x3C/0x29/0x4E), 0x6520D0 (leader copy); clears 0x4C1670, 0x4C17A0; Go: unitTrackID(rec) != 0 | 0x505DD0,0x4BFA10,0x4C1670,0x4C17A0 | C | i67#Q3
