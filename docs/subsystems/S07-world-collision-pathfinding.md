# S07 — World, Map, Collision and Path-finding (deep dive, milestone M7)

> Phase 3/3B portion (**level file formats and the terrain/navigation data flow**). Behavior (collision response, path-finding algorithm, streaming) follows in Phase 4.
> Byte layouts: `04-file-formats.md` §4.2–4.4 and §7. Spike: `src/tools/spikes/level` (`.PLN`, `.gri`, `.pfd` all validated).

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

## 3. Walkability and path-finding [C] structure / [S] meaning (Phase 4B)
### 3.1 `.pfd` records (loader `0x670980`, object built by `0x664FD0`, stored at world `+0x58`)
- **Models:** paths of obstacle models.
- **Points:** 3 × 4-byte values each (vertex positions).
- **Polygons** (1-based ids): `i32 flag (0/1)`, 6 × `i32` [?], 1 × `i32` read and discarded, `i32 model reference` (resolved through `0x4A36C0`), then `i32 n` + n × **point index** (the polygon's vertices, **not** a neighbour list; this corrects doc 04 and Q3.17). `0x663CB0` finalises each polygon (reference point at `+0x48/+0x4C`, used as the search node position [S]).
- **Edges:** `{i32 polyA, i32 a, i32 polyB, i32 b}`, linked by `0x664130`: **portals between adjacent polygons** [S].
- **Lookup grid:** `hasGrid`, then 6 header ints (the last two = cell width/height), then `(W+1)×(H+1)` cell values, then optional **refinement tiles** `{x, y, 4 ints, sub-grid}` stored at cell `(y / cellH)·W + x / cellW`.
- **Post-load rule [C]:** a polygon whose connected edges average **< 170 units** in length gets `+0x20 = −1` ("narrow"). The search treats it as blocked for units with a non-zero radius.

### 3.2 Path search (`0x66CB40` → `0x66CE30`) [C] structure / [S] reading
- Start and goal polygons come from the position (`0x66C020`, fallback `0x66C710`).
- Visited marks use a **search-generation counter**: each polygon's `+0x38` is compared with a per-search stamp, so marks are never cleared between searches.
- **A\***: g = accumulated 2D distance between polygon reference points (`0x590410`), h = 2D distance to the goal.
- The open list is a linked list kept **sorted** by (1) a per-polygon class key (the minimum along the path, `+0x66`), then (2) f. f also carries a bias of `(6 or 4) × param` depending on `polygonId mod 3` vs a caller argument [H: lane spreading so groups don't share one corridor].
- Narrow polygons (`+0x20 = −1`) are skipped when the unit radius argument is > 0.
- **Result:** a route object whose points are stored **goal-first** (`0x66E8D0` indexes from the end); `0x66E8A0` returns the count.
- **Ground height** for gameplay comes from the navigation polygons (`0x66CAE0` → `0x664180`), not from the `.gri` mesh [S].
- The `pathsp.cpp` triangulator (`0x667190`, "path lines → triangles") is authoring-time `.pfd` generation and is not needed at run time [S].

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

  Readings: `TL`/`DL` = lifetime / removal delay in ms; `M` = mass; `MXD`/`MND` = max/min range; `FC` = launch force; `AV` = angular/launch speed; `GL` = gravity; `ZE` = launch height offset (20); `TR` = impact radius. When `GL` = 0 the loader sets no arc and uses `TL` directly. Otherwise it precomputes launch terms from `GL × ZE` with a square root (`0x4256D0`). **Launch solver `0x496D40` [C]** (parameters copied into the projectile by `0x498E90`; family chosen in `0x4945C0`):
  1. Clamp the target to `MXD` along the launch direction.
  2. Flight time `t = distance / AV` (seconds; AV = units/s).
  3. Velocity in metres per second: `v = Δ / 46.1 / t`, plus `GL · 9.81 · t² / 2 / t` on the vertical. **World scale: 46.1 units = 1 m** (constant `0x9CF780`, consistent with doc 02's ≈2.2 cm/unit); gravity = 9.81 m/s² × `GL`.
  4. **Minimum elevation:** while the normalised vertical component is below a floor, lengthen `t` by **0.2 s** and recompute, i.e. lob higher. The floor is the family's value (0.25 for the siege/explosive families, 0 for arrows) beyond 800 units horizontal, and `−1.5 + 1.5·d/800` closer in.
  5. Scale by `M` and by 1000.

  The per-tick integrator (position += velocity, gravity applied each tick; around `0x553AA0`) was not read line by line. The solver fixes the physics model (constant gravity, no drag) [S].
- Ranged damage uses the unit position `+0x0E` and the `FALL_S`/`FALL_E` bands (S09 §3.3). Arrow hits use `ARR_ACCU` 50 (accuracy distance) and `ARR_FALL` 25.
- **Still open (Q2.11):** the character movement integrator (acceleration, turning, slope handling; needs RT4.6) and confirmation of the projectile per-tick step.

## 5. Go mapping (preview)
`world/scenario` (step file), `world/stage` (STG grid, sectors, object placements), `world/terrain` (GRI decode + mesh builder; PLN only as a test oracle), `world/nav` (PFD polygons + lookup grid), `world/visibility` (POR). Behavior lives in Phase 4 packages.

## 6. Open questions
Q2.11 (movement integration: still open), Q2.13, ~~Q3.16~~ (resolved; plane 4 [H] and plane 10 [?] remain), Q3.17 (mostly resolved; the 6 polygon ints, the class key `+0x66` and the lookup-grid values remain), Q3.18 (`S3L1_2.PLN` vs `.gri`), Q3.14, Q3.5 (deferred).
