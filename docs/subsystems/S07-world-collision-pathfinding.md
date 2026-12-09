# S07 — World, Map, Collision and Path-finding (deep dive, milestone M7)

> Phase 3/3B portion (**level file formats and the terrain/navigation data flow**), Phase 4B behaviour, and the **M7 implementation** (`internal/world`, `internal/world/particles`, `internal/physics`; §5).
> Byte layouts: `04-file-formats.md` §4.2–4.5 and §7. Codecs: `internal/format/level` (`.pfd` added in M7), `internal/format/text` (pscript). The `level` spike was retired in M7.

## 1. Scenario → world → stage chain [C]
```
scenario\scenario_0N.scr      (code, StepNo, WorldFileName, UnitFileName, ScriptFileName, …)
  └─ map\scenarioN\SnL1w.wor  CreateGrid{X:8;Y:8} + CreateNode{NodeName, NodeFile:<stage>.STG, Path:Terrain\, X,Y,Z, HD, WIDTH, LENGTH, HEIGHT}
       └─ stage (e.g. S5L1_3): loader 0x4F2F80 opens MAP\<stage> + each of:
            .STG  (or the <stage>_STG entry in scenarioN.res): CreateGrid{X,Y} + CreateSceneSector{…}
                  + ~760–970 CreateObject-style blocks (ObjectName, ObjectFile, Path, X,Y,Z, HD, VD, Scale, Kingdom,
                    InitState, FinalState, Treasure, TreasureLevel): props such as trees, bushes, rocks
            .GRI  terrain grid  → terrain geometry is BUILT from it (0x4F6EB0 → 0x55B720)
            .PLN  optional precompiled terrain cache, used instead only if flag 0xA0B6AC is set, the file exists,
                  AND it is newer than the .GRI (only S1, S3 ship one)
            .PFD  path-finding data (navigation polygons + lookup grid); an "m" + .PFD variant is also probed [?]
            .POR  anti-portal occluders;   .cm / .trk  camera tracks (S03)
  SnL1.uni (units), .pla (places), w.ter (territories), .pth (paths), .day/.lgt (environment), .map (markers), .wav (ambient tracks)
```
- **Campaign order vs data directory [C]:** the step file number is the campaign order; its `code` names the data directory, and they differ: `scenario_02.scr` is `SCENARIO_03` (world `scenario3\S3L1w`), `scenario_03.scr` is `SCENARIO_02`, and steps 5 and 6 share the `scenario5` world. `UnitFileName` (`SnL1.uni`) does not exist for multi-stage worlds; units come from each node's `<NodeName>.uni`.
- **World nodes and stage origins [C] (M7):** `CreateNode` `X`/`Y` (node centre) and `WIDTH`/`LENGTH` are counted in **32-unit steps** (a 256-cell stage is 512 steps). Stage files use stage-local coordinates; **world = local + ((X − WIDTH/2)·32, (Y − LENGTH/2)·32)**. Example: `S3L1_2` (X 220, Y 660, 440×440) has origin (0, 14080). Checked against the Mission 2 autosave (below). `.wor` files also hold other block kinds, which the world loader ignores.
- **Entity population [C] (M7):** at mission start every node's `.uni` is loaded, nodes in `.wor` order and units in file order, and that order is the slot order. The retail `Mission2-AutoSave.SAV` holds S3L1_1's 46 units in slots 1–46 and S3L1_2's 88 in slots 47–134, every one at exactly its float32 `.uni` X/Y (+ origin), Z and `HD`; slot 135 is Joan, spawned by the script. Nation ids by `Kingdom` (case-insensitive): `English` 1, `French` 2, `Mercen` 3, `none`/empty 0. Across all 8 steps the `.uni` files hold 6,113 placements; `.pla` files hold 610 `CreatePlace` + 910 `CreateFacility` blocks; `.ter` files 63 territories (areas: `circle` with centre/radius, `rectangle`/polygon corners `TerritroyAreaXn/Yn` [sic]).

## 2. Terrain [C] grammar and height / [S] other planes (Phase 4B)
- **Source of truth: `.gri`**, a `(W+1)×(H+1)` vertex grid (W = H = 256 for most stages, 220 for S3/S5) with a **64-unit spacing on every stage** (220 × 64 = 14,080; the earlier "≈65.2" was wrong). Header: per-sector names, up to 15 terrain textures (`texture\terrain\*_Lnn.dds`, plus per-sector colour maps), and **16 RLE-compressed 8-bit planes**.
- **Plane storage is column-major:** byte index = `x·(H+1) + y` [C].
- **Plane meanings:**

| Plane | Meaning | Evidence |
|-------|---------|----------|
| 7 (low) + 8 (high) | **Height** = `int16(p8 << 8 \| p7)` world units (z) | [C] exact: all 125,513 grid-aligned vertices of `S1L1.PLN` and `S3L1_1.PLN` equal it (spike `TestGRIHeightMatchesPLN`). Linear fit r = 1.0000, slope 1, offset 0 |
| 0 | **Cell present** (0/1) for the cell whose min corner is this vertex. Always 0 on the last row/column. Interior zeros = **terrain holes** (3 each in `S3L1_2`, `S5L1_2`) | [C] border (`TestGRIPlane0Border`) / [S] holes |
| 1, 2, 3 | **Vertex colour RGB** (baked light/tint). Default 200,200,200 (or 254/255 on some maps); equal in 94–99% of vertices; very smooth | [S] |
| 9 | **Scene-sector number** = `x_block·16 + y_block + 1` (mod 256), matching `.stg` `CreateSceneSector` order (`index_x`, `index_y`, 1024-unit sectors) | [S] (checked on S1L1 samples; max = `nSectors` on 49/64-sector maps) |
| 11 | **Base texture index** into the header list (max ≤ `nTex`) | [S] |
| 13 | **Second texture index** (0 = none; max = `nTex`) | [S] |
| 4 | 0–255 painted value, most likely the **blend weight** of the plane-13 layer over plane 11 | [H] |
| 10 | 0/1, rare (only on 256-sector maps) | [?] |
| 5, 6, 12, 14, 15 | always 0 | [C] unused |

- **`.PLN` cache:** per-sector meshes (`PMAT`/`PVTX`/`PTRI`/`PSTP`/`PEX1`/`PEX2`/`PEND`). Built from `.gri`: the heights match exactly in 2 of the 3 caches. `S3L1_2.PLN` does not match its `.gri` and is mostly non-grid-aligned (Q3.18). **The game rewrites `.PLN` files at run time** (all three have the date of the user's last session), so they are a cache and not shipped truth. The Go port builds terrain from `.gri` only.

## 3. Walkability and path-finding [C] (Phase 4B, completed in M7)
Read in M7 from the loader, the search and their helpers (addresses below); behaviour only, no code was copied.

### 3.1 `.pfd` records (loader `0x670980`, object built by `0x664FD0`, stored at world `+0x58`)
- **Models:** paths of obstacle models (`u16` length + NUL-padded bytes).
- **Points:** 3 × **`i32`** each (x, y, z; integers, not floats).
- **Polygons** (1-based ids), 8 ints + vertex list: `i32 flag` (0/1), **`i32` bounding box minX, minY, minZ, maxX, maxY, maxZ** (equals the vertex extremes in all 35,290 polygons), `i32 model reference` (1-based into Models, 0 = none; nothing is read and discarded), then `i32 n` + n × 1-based **point index**. Vertices wind counter-clockwise; side k runs from vertex k to vertex k+1 (mod n). `flag` is 1 exactly for polygons on a model surface (wall walks, bridges, with real z); flag 0 polygons lie at z = 0 and follow the terrain.
- **Class value:** `0x663CB0` stores a per-polygon class (`+0x64`) that the loader always passes as **1**.
- **Edges:** `{polyA, sideA, polyB, sideB}`, each portal stored once; `0x664130` sets `polyA.neighbour[sideA] = polyB` and, when `sideB ≠ 0`, the reverse. All 40,718 portals share their two points (one in `S7L1_2` with both sides in the same direction).
- **Lookup grid = terrain heights [C]:** `x0, y0, W+1, H+1, cellW, cellH`, then `(W+1)×(H+1)` `i32` values **row-major** (index y·(W+1)+x). In 30 of 31 stage files they equal the `.gri` height planes vertex for vertex (S7L1_3 differs at 825 vertices: stale). World maps (`…w.pfd`) use 2-unit cells. Optional refinement tiles (same header + values, stored at `(y/cellH)·W + x/cellW`) do not occur in the shipped data.
- **Post-load narrow rule [C]:** for each polygon not blocked, sum the lengths of its sides that have a neighbour; if the sum is **less than 170 × the number of such sides** the polygon gets state `+0x20 = −1` (narrow). State 1 = blocked (set at run time; a blocked polygon never contains a point and is never entered).
- **Walkable area:** the polygons cover only the regions units use (11% of S1L1), but every unit placement lies in one: 98–99% of the 6,113 placements are on a polygon floor within ±16 of their stored Z.

### 3.2 Path search (`0x66CB40` → `0x66CE30`) [C]
- **Start/goal:** the start polygon is the highest-numbered polygon that contains the start point and whose ground height is within **±16** of the start z (`0x66C020`); otherwise the nearest polygon (`0x66C710`, spatial index). Positions are truncated to integers.
- **Point in polygon (`0x6718C0`, radius 0):** inside the bounding box and, for every side a→b, `(p−a) × (b−a) ≤ 0` (points on an edge count). With a radius it also rejects points too close to walls (details not needed: see below).
- **Radius:** a unit radius below **200** counts as 0; only a non-zero radius skips narrow polygons.
- If the start polygon already contains the goal, the search succeeds at once (no portals).
- **Generation stamps:** the nav object keeps a counter (`+0x20`); on its first use every polygon's stamp is cleared and the counter set to 1; each search uses the counter and increments it. A polygon is "visited" when its stamp equals the search's.
- **Costs (integers):** distance = truncated `sqrt(dx² + dy²)` (`0x5903D0`). On a first visit a polygon's reference point is recomputed as the **integer average of its vertices** (C truncation; `0x664920`), g = parent g + distance(neighbour ref, parent ref — or the start point for the start polygon's neighbours), h = distance(goal, ref), **f = g + h − (|bboxW| + |bboxH|)·(id mod 3 = lane ? 6 : 4)·bias**. The standard caller passes lane −1 and the nav object's bias field, which the constructor zeroes, so f = g + h in practice. Class sum += class, class max = max(class, parent's).
- **Open list:** a linked list kept sorted by **class max first, then f** (`0x66FCA0`); a new node goes before the first node it is ≤ to (ties: new first). A polygon reached again with a smaller (class max, f) is re-parented and its values replaced (the class sum then adds the neighbour's own sum, a quirk); if it is still open it is re-inserted (at the head when its f ≤ the head's f) and its descendants' g/f/class terms are recomputed recursively (`0x66DDB0`) without re-sorting them.
- **Loop:** pop the head (iteration budget from the caller); if it contains the goal, build the route; otherwise relax each side's neighbour (skipping none, the parent, blocked, and narrow if radius > 0), then push the node on the closed list.
- **Route:** points stored **goal-first**: the goal (integer), then the **midpoint of each portal** crossed walking up the parent chain from the goal polygon, then the start (`0x66E640`, `0x66E790`, `0x66E720`). Consumers read from the end.
- **Not reached:** the best node is the one with the smallest **h + g/16** over the closed list (most recent first) then the open list. The route gets that polygon's reference point, then, for each of its sides that the line ref→goal crosses further along than the previous one, the crossing point (integer cross products, `0x66DF30`/`0x66FC50`), then the portals back to the start; no start point is added and the search reports failure.
- **Smoothing (`0x66ECE0`) [S]:** a funnel pass slides the portal points along their portals using the unit width (×2.5) and a lane offset, and drops points closer than 0.5 in x and y to their neighbour. Its geometry helpers were not decoded; the Go port uses an approximation (§5).
- The `pathsp.cpp` triangulator (`0x667190`) is authoring-time `.pfd` generation and is not needed at run time [S].

### 3.3 Ground height (`0x66CAE0` → `0x664180`) [C]
- **Terrain polygons (flag 0)** read the height grid: cx = trunc(x / cellW), cy = trunc(y / cellH); the cell index is clamped to the grid but the fraction is not (outside the grid the edge triangle extrapolates). Each cell is split into two triangles and the **diagonal alternates with cell parity** (`0x4C7B70`): odd cx+cy splits along (1,0)–(0,1), even along (0,0)–(1,1); the height is the plane of the triangle containing the point.
- **Model polygons (flag 1)** use the plane through their first three vertices (barycentric about vertex 1).

## 4. Grid facts [C]
- Every stage grid uses 64-unit cells: S1/S2/S4/S6/S7 256×256 (16,384 units), S3/S5 220×220 (14,080 units). `.stg` scene sectors are 1024 units (16 cells) square. The `.pfd` grid uses 64-unit cells on stages and 2-unit cells on world maps.
### 4.1 Movement and projectile parameters (Phase 4B wrap-up) [C] data / [H] semantics
- **Units** (`unit\unit.res`, 117 definitions): `WalkSpeed` (e.g. 3), `RunSpeed` (5), `ShiftLeftSpeed`/`ShiftRightSpeed`/`ShiftBackSpeed` (1), `PowerJump`, `CylinderRadius` (15, collision cylinder). `GAMEPLAY.RES`:
  - `WK_DIST` 50: the comment says a unit walks when the path is shorter than 500, otherwise runs, so the stored value may be in tens [H].
  - `AI_MOVE` 1.2: AI movement ratio [H].
  - `TURN_ANG` 6.0: maximum horse turn per step, in degrees.
  - `BODY_R` 32.
  - `JUMPMAXD`/`JUMPMIND` 100 ms: jump-button hold window.
  - `IDLE_CC`/`STOP_CC`: [?].
- **Projectiles** (`THROWI` section, loader `0x5525B0`) come in six families, each with `TL, DL, M, MXD, MND, FC, TR, AV, GL, ZE` (plus `ARW_ATH` 10 max arrows stuck in a unit and `ARW_TIME` 30 s):

| Family | MXD/MND | FC | AV | GL | TR | Reading [H] |
|--------|---------|----|----|----|----|-------------|
| `ARW` arrows | 0/0 | 200 | 0 | 0 | 0 | straight flight (no gravity) |
| `PROJ` generic | 4000/0 | 30000 | 1800 | 0.5 | 0 | ballistic |
| `EXPL` explosive arrow/bolt | 4000/0 | 30000 | 1800 | 0.5 | 150 | ballistic + blast radius 150 |
| `STM` thrown stone | 200/20 | 15000 | 750 | 3 | 100 | short lob |
| `STC` siege stone | 20000/500 | 30000 | 2150 | 1 | 100 | trebuchet/catapult |
| `CAN` cannon | 4000/500 | 120000 | 3000 | 1 | 150 | cannon |

  Readings: `TL`/`DL` = lifetime / removal delay in ms; `M` = mass; `MXD`/`MND` = max/min range; `FC` = launch force; `AV` = average launch speed (units/s); `GL` = gravity multiplier; `ZE` = launch height offset (20); `TR` = impact radius. **Launch solver `0x496D40` [C]** (parameters copied into the projectile by `0x498E90`; family chosen in `0x4945C0`; re-read in M7):
  1. d = **3D** distance from launch point to target; if d > `MXD`, the target moves to `MXD` along that line.
  2. Flight time `t = d / AV` (s).
  3. Velocity in metres per second: `v = Δ / 46.1 / t`, with the vertical `(GL · 9.81 · t² / 2 + Δz / 46.1) / t`. **World scale: 46.1 units = 1 m** (constant `0x9CF780`); gravity = 9.81 m/s² × `GL`.
  4. **Minimum elevation:** the floor is a caller-supplied family value (0.25 for the siege/explosive families, 0 for arrows [S]) when the **horizontal** distance is ≥ 800, else `−1.5 + 1.5·d_h/800`. If the normalised vertical component of v is below it, **t restarts at 0.1 s** and grows by 0.2 s (0.3, 0.5, …) until it is not — the lob time does not continue from step 2.
  5. The stored value is v · `M` · 1000.

  With `AV` = 0 and `GL` = 0 (arrows) this solver would divide by zero, so straight-flying families take another path (not decoded; the Go port flies them straight at `FC` m/s [H]).
  The per-tick integrator (position += velocity, gravity applied each tick; around `0x553AA0`) was not read line by line. The solver fixes the physics model (constant gravity, no drag) [S].
- Ranged damage uses the unit position `+0x0E` and the `FALL_S`/`FALL_E` bands (S09 §3.3). Arrow hits use `ARR_ACCU` 50 (accuracy distance) and `ARR_FALL` 25.
- **Still open (Q2.11):** the character movement integrator (acceleration, turning, slope handling; needs RT4.6) and confirmation of the projectile per-tick step.

## 5. Go implementation (M7)
- **`format/level`:** `ParsePFD`/`MarshalPFD`, byte-exact on all 38 files (model paths kept raw); tests carry the retired spike's `.PLN` (354 sectors), `.gri` height and border invariants. **`format/text`:** `ParseParticleSystem` (all 266 pscript files, no unknown statements; the exporter's `//// Color N` key counts match except in two hand-written files and one hand-edited one).
- **`resources`:** `.wor` nodes with `Origin()`, `.uni` placements, `.pla` places/facilities, `.ter` territories, `LoadPFD`, `LoadParticleSystems`, `item\DynGrass.res` grass lists.
- **`world`:** `LoadMission(n)` / `LoadWorld` (step → world → stages with origins, nav meshes, placements, day schedules, territories); `Populate` (slot order as above); `NavMesh` with the §3 rules (`Contains`, `FindPolygon` ±16, `NearestPolygon` [H: nearest vertex centroid], `PolyHeight`/`GridHeight`, `SetBlocked`, `FindPath` with generation stamps, sorted open list, class key, narrow rule, partial routes); `Route.Smooth` [H: approximates `0x66ECE0` by sliding each portal point to where the line between its neighbours crosses the portal, kept width/2 from the ends]; collision cylinders (overlap, push-out [H], segment hits); `DayCycle` + `Weather` (rain/snow rolled on `Sim` when the light stage changes [H]; 1 game minute per real second [H]); `GrassField` (DynGrass models per 1024-unit sector on cells whose base texture matches, per-sector seed, distance fade [H]). `world/particles`: systems → event sequences → particles on the `Cosmetic` stream (emission/keyframe model documented in the package [H]), output as billboards.
- **`physics`:** `SolveLaunch` (exact §4.1 solver, including the lob restart), `SolveStraight` [H], `Projectile.Step` (constant gravity, no drag, exact for constant acceleration so tick positions lie on the solver's parabola [S]); `Mover` (per-tick speed `WalkSpeed`/`RunSpeed` in units/tick [S], turn limit, ground snap [H: integrator undecoded]); `ChooseGait` (`WK_DIST` × 10 [H]); `KnockBack` (push along the ground, stopping at the last walkable point [H]).
- **Engine demo:** `game -mission N [-stage S] [-actor JOAN_OF_ARC -walk-to x,y]` populates the step, draws the stage's units with their idle animations and runs the actor along a smoothed A* route on the 33/33/34 ms tick.
- **Tests:** T0 synthetic meshes (detours, trivial and partial routes, budget, narrow vs radius, generation stamps, open-list order, grid parity and plane heights), solver vs an independent derivation, integration landing on target, particle determinism per seed; T1: all missions load and populate (6,113 units), 98%+ of units on a polygon floor, 376 of 389 searches between Mission 1–2 placements reach the goal polygon with neighbour-linked routes, every shipped family's shot passes its target at the solved time, **Mission 2 population equals the autosave's slots 1–134 exactly** (doc 08 M7 acceptance).

## 6. Open questions
- **Reference paths (doc 08 acceptance):** comparing A* routes with paths recorded from the original needs an RT capture; the search itself is now decoded, the smoothing pass is approximated.
- Q2.11: the character movement integrator (acceleration, turning on foot, slopes) and the per-tick projectile step remain undecoded (RT4.6); the arrow (straight) launch path is a guess.
- Q3.17 remainder: the radius > 0 wall-clearance test in `0x6718C0`/`0x671CB0` and the spatial index order used by `0x66C020`/`0x66C710`.
- Day-cycle speed, weather roll timing, DynGrass line fields, particle emission semantics, knock-back motion: [H] in the Go port.
- Q3.14, Q3.18 (`.PLN` cache), Q3.5 (`.map` markers, deferred to the minimap), Q2.13 (FOV, RT5.4).
