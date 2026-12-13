# i55: open rules (search rooms, mount gate, nav box, raw screens, render residue, count timer, particles, guess sweep)

Read-only study of joan.exe (text dump `~/ghidra-dump/joan`, `dq.py`, `dis.sh`). Tags: [C] read from code with constants resolved, [S] strongly supported, [U] unknown. UNDECIDABLE = only a running original can settle it; the capture that would settle it is named.

## Q1. Enemy search same-building rule (0x54B480 l.140-154 keep pass, l.318-340 scan)

**ANSWER [C].** The "room" is a **connected-component label of the walk mesh**. The rule rejects a candidate that stands on the same walk mesh as the searcher but in a different connected component of open polygons. In practice: no target across a closed gate or in a disconnected walk area.

**EVIDENCE.**
- Keep pass (dis 0x54B7A0..0x54B802, followed at 0x54B805 by the +0x384 'F'-operator test of l.155-166; the scan has the same sequence at 0x54BE65/0x54BE8C): `searcherBody+0x212 == candBody+0x212` (same mesh), then `poly = 0x637DA0(mesh->+0x14, body+0x20E)` for both (ECX = `mesh+0x14`, the polygon pool, arg = 1-based polygon id), then `sete (polyA+0x70 == polyB+0x70)`. Bodies are `0x6AF310(unit+0x2F5 -> +0x5C)`.
- Guard (l.321-327 / keep l.144-149): applied only when `local_20 == 0` (searcher is not class 5/6 and not class 8 with kind 4/5/6/9/10/12, l.119-130), both units have actor +0x2F5 and body +0x5C, **searcher +0x102 != 0** (AI-controlled; the player hero has 0), both bodies have mesh +0x212 != 0 and polygon +0x20E != 0, and the meshes are equal. Any guard failure = rule not applied (candidate kept). Different meshes = kept.
- Polygon record (pfd loader 0x670980 l.103-138): `+0` id, `+4` flag, `+8..+0x1C` bbox, `+0x24` model ref (0x4A36C0), `+0x6C` owning mesh. `+0x70` is not written by the loader.
- Writer of `+0x70`: **0x675660** only. All polygons get `+0x70 = -1`, `+0x44 = 0`. Then for id = count down to 1: a polygon with state `+0x20 != 1` and `+0x70 == -1` seeds a flood fill. The fill uses an intrusive stack through `+0x44`, walks neighbours `+0x34[k]` for k < `+0x28`, skips null and state-1 neighbours, and labels each visited polygon `+0x70 = n`. Then n++. Narrow polygons (state -1) are included.
- 0x675660 runs at the end of the pfd load (0x670980 at 0x671548) and right after every polygon state write in 0x6AF710 (l.53/59/91) and 0x6AFB10. Those are reached from gate insert/remove 0x48D4B0 (gate close/open, FACTS i30a/i31), 0x493060 (generic blockers) and 0x478B40/0x477360/0x510220. So closing a gate re-labels the mesh and can split one room into two.
- Mesh (+0x212): 0x6AAC10 picks footprint id A or B. Stage loader 0x4F2F80 sets idB = idA when no `<stage>m.PFD` exists, and none ships (FACTS i34). So for shipped data the +0x212 equality always holds when both bodies have a polygon.
- Body polygon +0x20E: kept current by the move relocation 0x6AE8E0 / ground 0x6ADFD0 (S07 §3, "relocate the (model, polygon) pair"). 0 = off-mesh, which skips the rule.

**Go spec.**
1. `world.NavMesh`: add `Room []int32` (or a `NavPoly.Room int32`). `RecomputeRooms()`: set all to -1. For i from len-1 down to 0: if `State != PolyBlocked && Room == -1`, flood-fill (stack) over `Neighbors` (>= 0, `State != PolyBlocked`), labelling with n, then n++. Call it after load and after every `State` write (gate block/unblock, nav.go:492/495). Only equality matters, so the label numbering is free. Iterating ids downward reproduces the original numbering exactly.
2. Per unit: the current polygon. The original keeps it in the body (+0x20E), updated on movement. The port has no per-unit polygon. `FindPolygon(pos, 0)` at search time is the closest stand-in [S]: the original keeps the last polygon while the unit stands, so it differs only for off-mesh or edge positions.
3. In `searchKeep` (after the 96% roll, before the 'F' operator rule) and in the scan's **common candidate loop for every search kind** ('E', 'P', 'S', ...: l.321-340 run before the `*param_2` dispatch and before the distance test; not inside `searchEFilter`, which is 'E' only): if the searcher is not exempt (class 5/6, class 8 kinds 4/5/6/9/10/12) and is AI-controlled (+0x102 != 0, i.e. not the directly played hero) and both polygons are non-nil and `room(a) != room(b)` -> keep pass: clear target; scan: skip the candidate.
4. Replaces the [H] at ai_search.go:148/166.

## Q2. Mount dead gate (0x44F0B0 / 0x43C7D0 / 0x4FC220 deeper path)

**ANSWER.**
- **A dead horse can be mounted [C at code level].** No function on the mount path tests the mount's HP. The only dead test is on the **rider**.
- **The horse of a dead rider stays taken until the rider's record is deleted [C].** That happens about 10 s after death for AI riders (the corpse fade). The delete unhooks the horse (+0x1E6 = 0), and after that it can be mounted. A dead horse is deleted by the same rule 10 s after its death, so it is mountable only during its fade and only if riderless.

**EVIDENCE.**
- 0x43C7D0: hero valid, interact edge, 0x500BA0, +0x213 != 1, 0x430190() == 0. Then `id = 0x44F0B0(2)`, `0x428B70(id) == 0` (record exists), `mount+0x1E6 == 0`, then `0x4FC220(id)`. 0x44F0B0 tests only record != 0, recno != hero, byte +0x3C0 != 0, 3-D distance <= 70.0 and kind == 2.
- 0x4FC220 (this = rider, dis 0x4FC6FC `mov -0x4(%ebp),%ecx` = this): `0x42A4D0(this=rider, mountKind)`. 0x42A4D0 starts with `0x42D0E0()` on ECX = **rider** (dead rider -> 0), then kind 2 needs rider+0x173 != 0, kind 3 needs rider+0x17B != 0. Then `0x482930(this=mount, riderRecno)` (dis 0x4FC719 ECX = mount): mount+0x1E6 == 0 and mount actor/body present, otherwise 0. No HP test on the mount anywhere.
- Corpses: death 0x7C6240 l.505-520 (non-main-character, not +0x114 == -2, not the mode-2 +0x10C == 1 case) sets actor+0xB8 = 0, actor fade speed +0x30 = -0.1 (0xBDCCCCCD), fade start +0x38 = clock, alpha +0x34. It does not touch +0x1E2/+0x1E6.
- Per-frame unit pass 0x51E280 (from world block 0x4E5FC0) deletes (0x51E1F0 -> 0x416580 -> 0x461F10) a unit when `+0x102 != 0 && HP +0x135 < 1 && +0x120 == 0 && +0x114 != -2` and (no actor, or fade speed +0x30 == 0, or `clock - +0x38 > 1000.0 / fabs(+0x30)`). With 1000.0 (double 0x9D0338) and fabs 0x7B1F6B, that is **10000 ms** after death.
- 0x461F10 l.141-150: if the deleted unit has a mount (+0x1E2 valid) -> `0x482930(mount, 0)` clears mount+0x1E6, re-enables its collision, sets +0x102 = 1. If it has a rider (+0x1E6 valid) -> `rider.0x4FC220(0)` dismounts the rider.
- Other +0x1E6 clears: H_DROP 0x48B460 (rider knocked off, FACTS i49/i51), hero dismount 0x43C500, 0x4FC220(0). Death 0x7C6240 and 0x501190(0x2A) do not clear it (0x501190 l.344 only returns early for a unit already in 0x2A).
- Mount +0x102 is copied from the rider (0x482930). A horse ridden by the player hero gets +0x102 = 0, so it is never deleted by 0x51E280 while that holds.

**Go spec.**
- `mountCandidate` (mount_play.go:69-104): **drop `!ps.cb.alive(cu)`**. Keep the rider test (`rider != 0 -> return 0`).
- Rider gate fields (0x4F8550 l.234/236 via setters 0x4FE7D0 / 0x4FEB80; columns from the unit.res parser 0x525080): rider +0x173 = type +0x185 = **HorseRiding**, rider +0x17B = type +0x189 = **ElephantRiding** (JOAN_OF_ARC 10 / 0). `mountGateFor` should read these from unit.res instead of the H_IDLE-row stand-in.
- The corpse life cycle must exist for the rest to match. An AI unit (+0x102 != 0) that died is deleted 10000 ms after death (actor fade speed -0.1 from the death time; the alpha drawing itself is the actor fade of i30c and is not re-read here). Deletion of a rider frees its horse (mount +0x1E6 = 0, +0x102 = 1). Deletion of a horse dismounts its rider (0x4FC220(0)). The main character and +0x114 == -2 units are never deleted this way.
- If the port has no corpse deletion, a dead rider's horse stays refused forever, which matches the original only for the first 10 s.
- WRONG row: mount_play.go:75 "[H] A dead first hit is refused as well".

## Q3. Navmesh query box (Q3.17b)

**ANSWER [C].** FindPolygon 0x66C020(x, y, z, radius) queries the AABB tree with the integer box
`q0 = (ftol(x - 1.0), ftol(y - 1.0), ftol(z - 16.0 - 1.0))`, `q1 = (ftol(x + 1.0), ftol(y + 1.0), ftol(z + 16.0 + 1.0))`.
The radius is not used for the box. It goes only to the per-polygon test 0x6718C0.

> Correction 2026-12-13 (i57 Q3c, [C]): z is boxed (0x6752C0 tests all three axes), but shipped terrain (flag 0) polygons have every point at z = 0 in 23,918 of 24,849 cases (the PFD loader 0x670980 rebuilds the box from the points via 0x663CB0), so a 1:1 FindPolygon finds terrain only when the query z is within 17 of 0; its only caller 0x66CB40 falls back to NearestPolygon 0x66C710 (no box). The z box in the Go spec below must not be added to the terrain query: the `nav.go:429` [PORT] (z not boxed) is a justified deviation, and the ±17 box stays only in a 1:1 port that keeps the fallback.

**EVIDENCE.** dis 0x66C0FA..0x66C1B2: `flds 0x10(%ebp); fsubs 0x9DBE90 (16.0); fsubs 0x9CF784 (1.0); call __ftol` (z min), `flds 0xC; fsubs 1.0; ftol` (y), `flds 0x8; fsubs 1.0; ftol` (x). Pushed z, y, x, then `0x4EEB80(x, y)` + `0x66A4B0(x, y, z)` build q0 at -0x20. The same with `fadds` builds q1 at -0x2C. Then `0x6752C0(q0, q1, list)` on root `0x637DA0(tree, 1)`. __ftol truncates toward zero. x87 extended precision, then truncated.
0x6752C0 tests all three axes: `(nmin <= q0 <= nmax) || (q0 <= nmin <= q1)` per axis.

**Bonus [C]: tree build split (navtree.go).** 0x6747A0 partitions with 0x674FC0 and comparator 0x6750B0: `c = ((pmin+pmax)/2)*2 - (box+8 + box+0x14)`. The box passed (dis 0x674C65 `lea -0xD4(%ebp)`) is built at 0x674AB9..0x674AE4 from the **centroid** min (-0x34) and max (-0x40) via vec3 copy 0x663F30, not from the node's polygon AABB. The node's stored box (+0x10/+0x1C) is the polygon AABB, and +0x28 is the centroid midpoint.
- The split axis is the largest centroid extent (ties: x unless y or z is larger, then z if dz > dy). When all extents are 0, split at the middle index.
- Consequence: with extent > 0 on the chosen axis, the min-centroid polygon gives c = cmin - cmax < 0 and the max-centroid one gives c > 0, so **both sides are always non-empty**. The original has no one-sided guard because it cannot occur.

**NearestPolygon 0x66C710 / 0x675430 [C]:** no state test. **Blocked polygons are candidates.** The first leaf reached replaces unconditionally (`*best == 0 ||`), later ones only when strictly smaller.

**Go spec.**
- nav.go:392 FindPolygon: `q0 = {int32(x-1), int32(y-1), int32(z-17)}`, `q1 = {int32(x+1), int32(y+1), int32(z+17)}`, computed in float64 as `z - 16 - 1` and truncated toward zero. Then a 3-axis overlap test. Drop the radius widening and floor/ceil.
- navtree.go:~82: comparator `c := (pmin[axis]+pmax[axis])/2*2 - (cmin[axis]+cmax[axis])` (centroid box, not nmin/nmax). Delete the one-sided fallback at :91, or keep it as an unreachable assert. This changes the DFS order, and therefore which polygon wins where polygons overlap.
- navtree.go NearestPolygon (nav.go:434): do **not** skip `PolyBlocked`.

## Q4. Raw screens (REMAINING B.3) and the quit-confirm popup

**ANSWER.** Most of B.3 was already closed by i15/i22. The remaining rows read here change two claims.

| screen | status | where |
|---|---|---|
| kill (class 0x6DF0F0, object 0xA50518) | [C] fully specified: script-driven goal counter, not a combat screen | i22 §5 + Addendum C (font `Celtic 10pt English` 0xA48F70) |
| upgrade (object 0xA58F75, draw 0x6E60F0, click 0x6E6490) | [C at xref level] **dead**: draw and click run only while byte +0 (getter 0x6E6810) is set, and every reference to 0xA58F75 is listed (ctor 0x6E6080 empty, 0x6E6050 = memset 0 from 0x56BB30, getter at 0x4E615B / 0x52FB9A, empty update 0x6E67B0, draw at 0x4D611D, click at 0x52FBAB, 0x56BB79); none writes 1. Do not port | i22 §5 |
| intro (class 0x6D5A70, object 0xA46030; update 0x6D6370, methods 0x6D5AB0/0x6D5AE0/0x6D6130/0x6D61D0/0x6D6230) | [C] the boot movie sequence ENLIGHT -> TREVOR card 4001 ms -> INTRO -> mode 1 | i15 Q1-Q5 |
| military balance (class 0x4AF4C0, object 0xA5CCF0) | [C] **stub**, re-checked here | see below |
| quit confirm | exists only in the **in-game menu** (0x6F3C90, already in Go `ui/menu.go`); **WM_CLOSE has none** and runs the "quit to Windows" fade | see below |

**Military balance [C].** Methods reached from the object: 0x4AF4F0 (free texture +5), draw 0x4AF530 (`if (!cutscene) 0x42CED0()`; 0x42CED0 only returns byte +4, so nothing is drawn), update 0x4AF590 (empty), 0x4AF5D0 (returns byte +0 = open flag), 0x4AF8A0 (empty, from 0x6E0900/0x6E09D0), 0x4AF4A0 (identity). i22 §0.2 stands. Go: nothing to draw.

**0x6E3890 is the quick-LOAD confirmation, not a quit confirm [C].** It belongs to quick_save (0x6E33E0..0x6E4650, object +0x45E open, +0x45D mode, +0x458 popup shown).
- Opener 0x6E4360(mode) is called from the key handler 0x42E1A0. Mode 1 opens the popup with `0x6E4420(1)`: generic popup (i32 §1.2, already in `ui/popup.go`) with no title (`0x6D52C0(0,0)`) and body `QSAVE|1` "Load the last Quick Save game now?" (0x4DCCE0 -> 0x5A3090(.,"QSAVE",1)) in the default font 0xA51608 `Goudy14(22) white`. Flags 3 = OK (Enter, result 1) + Cancel (Esc, result 2), table `GPOPUP`. It also pauses (DAT_A500D2 = 0, saved speed, speed 0) and calls 0x592C30 (DAT_A4860A = 0).
- Draw 0x6E39A0 -> 0x6D5080: fixed width 0x1C8 = 456 (`0x6D50E0(456, -1)`, height automatic), then `0x6D3CB0(layer 1, x -1, y -1)`: centred, `x = (W - w)/2`, `y = (H - h)/2`. Mode 0 (quick save) draws two bar widgets and mode 1 with the popup closed draws four (0x629BD0(5,7)): these are the `qs_bar`/`qlc_bar`/`ql_bar` slides of h5.
- Input 0x6E3890: result 1 -> close the popup (0x6E4420(0)), DAT_A4860A = 1 (0x592BD0), and the load proceeds in update 0x6E3A90. Result 2 -> close everything (0x6E44B0), unpause (DAT_A500D2 = 1, restore speed), DAT_A4860A = 1.

**Quit confirmations that do exist [C].** 0x6E4C00 (start quit fade) has four callers: 0x4E5FC0 (WM_CLOSE, below), 0x70ACB0 (main menu Quit), 0x6B7D50 (game over) and 0x6F3C90 (in-game menu). The in-game menu opens the generic popup first: no title, body `IGAMEMNU|10` + "\n" (0x9D0564 = 0x0A) + `IGAMEMNU|11` ("Do you really want to quit? / (you will lose all unsaved progress)"), restart uses `IGAMEMNU|12`, flags 3. Result 1 with +0x25 == 1 -> `0x6E4C00(1)` (Windows), +0x25 == 2 -> `0x6E4C00(0)` (main menu), +0x25 == 3 -> restart (0x4B31F0). Go `ui/menu.go:9/194` already has this.

**Window close (WM_CLOSE) [C].** 0x4D7EF0 sets DAT_A501D9 (sys+0x151) = 1 and returns 0 (no DefWindowProc, no destroy). Readers are only 0x4E5FC0 and render 0x4D48F0.
- Update: the world block, mission block, UI blocks, 0x470F80 and the music director stop. Every frame 0x6E4A20 (quit fade stepper) and 0x6D1980 still run. If the quit fade is not active (0x6E4D30 == 0), `0x6E4C00(1)` starts it. The armory (0x6BA810) and the ctl+0x6AE window (0x6F7E90) are closed if open.
- Render: only 0x6E47B0 (quit fade) and present. The scene and HUD are not drawn.
- 0x6E4C00(1): widget sprite `bg_qw` (kind 0 uses `bg_qm`), alpha -> 1 at 6.0/s.
- 0x6E47B0 while state +0xBB < 4: black quad `0x632A70(0,0,W-1,H-1, layer 1, ARGB(trunc(255*a),0,0,0), RS 3)`, then the widget, then the text `QUIT|2` "Quit to Windows..." (0x4DE0F0; kind 0 = `QUIT|1` "Quit to Main Menu...") through 0x626080(1000, 656, 1, ...) in white (0x42A260(255,255,255)). State >= 4: opaque black quad.
- Stepper 0x6E4A20: 0 -> 1 when alpha == 1.0; 1 -> 2; 2: 0x41C780(0), alpha -> 0 at 6.0/s after a 1000 ms delay, -> 3; 3 -> 4 when alpha == 0; 4 -> 5; 5: kind 1 sets DAT_A50098 (sys+0x10) = 1 (the main loop's quit) and resets the menu (0x70D670); kind 0 requests mode 3. Then the state returns to 0.
- About 0.17 s + 1.0 s + 0.17 s plus three frames, then the process exits.

**Go spec.** `engine.go:83-91` `CloseConfirm` / `OnCloseRequest`: **no confirm popup**. On a window close request: freeze the world/UI updates and the music director, draw only the quit fade (kind 1: `bg_qw`, "Quit to Windows...", 6.0/s in, 1000 ms hold, 6.0/s out), then exit. Ignore further close requests while it runs: the fade is only restarted when it is not active. The quick-load popup is a separate feature (QSAVE key, generic popup above).

## Q5. Render residue (Q5.10)

**Gust [C].** In 0x464740, dis 0x46520C..0x465284: `ang = rand(0, 6.2831855)` (0x40C90FDB) on stream 0xA45FA8. Then `G.x (+0x1C1) = cos(ang) * mag` (call 0x7B24B4) and `G.y (+0x1C5) = sin(ang) * mag` (call 0x7B2404), `G.z = 0`. The stubs are `fcos` at 0x7B24D2 and `fsin` at 0x7B2422. FACTS l.430 (citizen flee: p1 = sin via 0x7B2404) agrees. Go `world/grass.go:478` already uses (cos, sin): **CONFIRMED**.

**Grass tilt axis order [C].** Grass placement 0x465A20 calls `0x60BF40(out, yaw, tilt, 0)` (the 8-byte push is `CONCAT44(0, tilt)`: param_3 = tilt, param_4 = 0). 0x60BF40(yaw, a, b) does:
1. `M = RotZ(yaw)` (0x767085: D3DX row-major, row0 = (c, s, 0), row1 = (-s, c, 0)).
2. `axis = M.row1` (0x60C1D0 reads `M+0x10..0x18`, the **yawed local Y** axis). `M = M ⊗ RotAxis(axis, a)` (0x76883C = rotation about a normalised axis).
3. `axis = M.row0` (0x60C180, the new local X). `M = M ⊗ RotAxis(axis, b)`.

The multiply is the CPU-dispatched pointer `*0xA6DE00(M, R)` (two arguments, in place; no writer found by xref). Independent check of the convention: the IsSmo spawn (Q7) sets yaw from (ox, oy) and the **second** angle from oz (oz > 0 -> -π/2). That only makes sense if the second angle tilts the model's X axis toward Z, i.e. a rotation about the yawed local **Y** with post-multiply (column form `RotZ(yaw)·RotY(a)`; RotY(-π/2) maps +X to +Z). A rotation about local X would leave the X axis in the ground plane.
- Column-vector Go equivalent (post-multiply): `T · RotZ(yaw) · RotY(tilt) · RotX(roll)`, rotation senses as mgl32.
- **WRONG** in Go: `engine/world_grass.go:228` uses `HomogRotate3DX(in.Tilt)`. Use `HomogRotate3DY(in.Tilt)`. Fix the comments at `world/grass.go:63-64` ("local X").
- The same 0x60BF40 is every actor's rotation (yaw +0xFE, pitch +0x102, roll +0x106 via 0x5AC6A0 / 0x5AC810 / 0x5AC980), which matters for Q7.

**0x60C8B0 [C]** = `0x767EEB`, D3DXQuaternionSlerp: `cos = dot(q1, q2)`, negated with sign -1 when < 0 (shortest arc). When `1 - cos <= 1e-5` (0x9E2FE0) it lerps with weights (1-t, t). Otherwise `θ = atan2(sqrt(1-cos²), cos)`, weights `sin((1-t)θ)/sinθ` and `sign·sin(tθ)/sinθ`. i39's [S] is now [C].

**Height fog [C]: dead.** The fog mode word view+0x58 is set to 2 (D3D vertex linear fog) by all five 0x616A60 callers (dis 0x561719 `push 2`, 0x5615C0 l.70). The height-fog parameters `0x616A90(0.01, 20.0, 0)` (pushes 0x3C23D70A, 0x41A00000, 0 at 0x561753) are only cached by 0x5C0A70 for the vertex-shader fog mode 8, which is never selected (h7 §1.3). Go: keep `HeightFogDens = 0` (`rendering/lighting.go:93`) or drop the uniforms. Nothing to port.

**Three extra 0x5AE590 callers.** Already [C] in FACTS l.1008 (i49#1): 0x452D20 RTS camera, 0x681070 particle spawn (the IsSmo actor, Q7), 0x6BA4B0 armory/UI preview. None is a unit stealth effect.

## Q6. Count-timer increment (0xA59171 / 75 / 79)

**ANSWER [C] (overrides i52 "UNDECIDABLE" and i6 "unread").** The incrementer is 0x4CD5D0, reached object-relative:
- World block 0x4E5FC0 (dis 0x4E60D6 `mov ecx, 0xA58F90`) calls 0x471620 (battle object 0xA58F90). At 0x47181A..0x471820 it does `lea ecx, [this+0x17]` = **0xA58FA7** and calls 0x4CD5D0.
- 0x4CD5D0 adds DAT_A500BE to `this+0x1CA`, `+0x1CE` and `+0x1D2`, which are 0xA58FA7 + 0x1CA = **0xA59171**, 0xA59175 and 0xA59179.

**Schedule (all [C]):**
1. The world block must run: game speed sys+0x44 != 0, sys+0x151 == 0 (no WM_CLOSE), `*(0xA51294) > 9` (0x41C7E0) and mode != 5.
2. In 0x471620 l.50: `battle+0x17 == 0` (no campaign record) **or** `battle+0x1B == battle+0x1F` (the current step index equals the field at +0x1F).
3. In 0x4CD5D0: `DAT_A59298 == 0` (mission not ended/won/lost), `0x41C7E0(0xA51294)`, **DAT_A500D2 != 0** (not paused by an interface) **and not in a cut scene** (`0x4301C0()` = ctl+0x744 == 0).
4. Step: `+= DAT_A500BE` (sys+0x36, the speed-scaled frame ms), every world update. The same function first runs the per-step time limit (+0x1BE or record +0x1AA, `-= DAT_A500BE`, <1 sets DAT_A59298 = 2: mission lost).

**Go spec** (`gameplay/script/builtins_world.go:474 AdvanceTimers`): add the scaled frame ms only when the world updates, the game is not paused, **no cut scene is running** and the mission result is still open. Keep the order: time limit first, then the three counters. Verdict for the [H] row: **WRONG (missing gates)**; the "counts game time" part is CONFIRMED.

## Q7. Particle residue

**0x4AEDE0 gate [C]: harmless.** `0x4AEDE0(this) = count(+0xC) - freeSlots(+0x25)` on the emitter dynarray 0xA57078 (dis 0x4E62E6). +0x25 is the free-slot counter of the DynArrayB (incremented by delete 0x5858C0, zeroed by 0x5856A0/0x585D20). So the gate means "at least one live emitter". The port can always walk: **CONFIRMED no-op**.

**Emitter +0x1A == 2 [C].** +0x1A is the attach state: 0x41B0D0(owner, x) sets 1 when owned by an actor animation, else 0. 0x5ABE30 (clip play, i40) sets **2** for emitters created from a clip's effect list when the clip **loops** (`local_8[0x14]` = +0x50 LOOP flag = param_5). Timed emitters of non-looping clips get end = effect time + 5000 ms instead.
- The manager walk 0x41BC60 skips +0x1A == 2: they are neither stepped nor removed there.
- They are stepped by the owning actor's draw 0x5AD060 (l.140-145: when the clock or frame changed since the last draw, `0x41AB50` on the actor's emitter +0x3C). So **looping-clip emitters advance only while their actor is drawn**.
- They are deleted when the actor's animation is reset (0x5AAF10: the emitter whose owner +0x12 is this actor is unowned and removed).

Go spec (`engine/particles.go:181`): tag emitters started by a looping clip; skip them in `tick`; step them from the unit draw when visible; remove them on clip change/reset.

**IsSmo model particles [C structure, S for sub-details].** 71 of 534 shipped sequences have `IsSmo = 1` (hero special attacks: `Joan_B`, `Jean_B*`, `Alencon_B`, `converge*`, `bow_heal`, ...). They are drawn as **one model actor per particle**:
- Spawn 0x681070 l.113-238: `new actor(0x10C)` via 0x5AAB20 with model = sequence `Model` (+0x141). Translucent mode on (0x5AE590), actor kind +8 = 2. For every plane material: RS `+0x38 = 0x10000 | srcBlend | dstBlend << 4` (the emitter's blend pair), combine `+0x34 = seq+0x12C | 0x20000 | seq+0x130`, pass key `+0x40 = 2`. Colour 0x5E95B0 from the particle colour.
- Initial orientation from `Orientation` (ox, oy, oz) = seq +0x6A/+0x6E/+0x72 (x87 compares, dis 0x6814F9..0x6818C1). Each setter overwrites:
  1. ox > 0: yaw 0; ox < 0: yaw π.
  2. oy > 0: yaw π/2; oy < 0: yaw -π/2.
  3. oz > 0: pitch -π/2; oz < 0: pitch +π/2.
  4. ox != 0 && oy != 0: `a = acos(ox / sqrt(ox² + oy²))` (angle between (1,0,0) and (ox,oy,0); 0x7B2274 = acos [S]), yaw = -a if oy < 0 else a.
  5. If ox == 0 or oz == 0, and oy != 0 && oz != 0: `a = acos(|oy| / sqrt(oy² + oz²))` (angle between (0,oy,0) and (0,oy,oz)), pitch = -a if oz > 0 else a. Otherwise (ox != 0 && oz != 0): `a = acos(|ox| / sqrt(ox² + oz²))` (angle between (ox,0,0) and (ox,0,oz)), pitch = -a if oz > 0 else a.
  6. `OriR` (+0x76) != 0: roll = OriR · π/180.
  Rotation matrix = 0x60BF40(yaw, pitch, roll) (Q5).
- Update 0x662F60 l.74-95, 155-164 (per particle each step):
  - Velocity offset (+0x48..+0x50) is rotated by `RotZ(actor yaw)` before being added to the emitter origin.
  - Actor position = particle position (+0x54), actor scale +0x28 = particle size (+0x1C).
  - Yaw re-applied (0x5AC6A0(yaw)), so the pitch/roll stay; actor colour = particle RGBA bytes +0x24..+0x27 (0x5E95B0).
  - The actor is then drawn by the normal model path in the transparent pass (key 2).

Go spec (`engine/particles.go:325`): for `IsSmo` sequences, draw `Model` per live particle with world matrix `T(pos) · R(yaw, pitch, roll as above) · S(size)`, vertex colour = particle colour, the sequence's blend pair, Z write off, transparent pass. Do not build quads.

## Q8. Guess sweep (`grep -rn "\[H\]" internal --include='*.go'`, 181 lines on 2026-12-12)

Verdicts:
- **CONFIRMED**: the stated original rule is right. "Rule known, UNPORTED" rows are still Go work.
- **WRONG**: the correct rule is given in the row.
- **UNDECIDABLE**: the capture that would settle it is given.
- **PORT**: a Go-side note with no claim about the original (tests, platform, conventions, stated deviations, undefined behaviour of the original such as null reads or endless loops).
- **PRIOR**: judged UNDECIDABLE in i50-i54 and skipped as asked. Matched by guess text; line numbers have shifted. builtins_world.go:475 and particles.go:181 were PRIOR but are settled here by Q6 / Q7.
- **NOT JUDGED**: decidable but not read in this pass.

Counts: CONFIRMED 20, WRONG 14, UNDECIDABLE 8, PORT 54, PRIOR 22, **NOT JUDGED 63**.

**WRONG rows (correct rule in short):**
- `engine/mount_play.go:29`, `:63`: the gate reads unit.res **HorseRiding** (unit +0x173, from type +0x185) / **ElephantRiding** (+0x17B, from type +0x189), not the H_IDLE row.
- `engine/mount_play.go:75`: no dead-mount test exists (Q2).
- `engine/combat_play.go:1374`: there is no frontal-window fallback for a missing hit script (i53).
- `engine/ground_pickup.go:45`, `:236`: the item model scale is the .stg Scale, not 1.
- `gameplay/script/builtins_world.go:475`: the count timers skip cut scenes, pauses and the ended mission (Q6).
- `engine/particles.go:325`: IsSmo particles are drawn as models (Q7).
- `engine/particles_hooks.go:132`: the terrain-emitter checks use the unit's own body, not the mount.
- `engine/ai_search.go:264`: 'S' needs TRIGGER_STONE_ATTACK (0x40), not just any class 8.
- `rendering/particle_sim.go:517`: 0x67FAF0 draws ascending.
- `engine/loop_pace.go:44/49/52`: the original uses raw ms with no smoothing (deliberate deviation).
- Not [H]-tagged, from Q3/Q5:
  - `world/nav.go:392`: query box ±1 x/y, ±17 z, truncated, no radius.
  - `world/navtree.go:~82`: the split uses the centroid box.
  - `world/nav.go:434`: NearestPolygon must not skip blocked polygons.
  - `engine/world_grass.go:228`: tilt about the local **Y** axis.

**Confirmed rules still unported:** the Q1 room rule (`ai_search.go:148/166`), `ai_search.go:537` (ItemSize = type +0x24), `unique_drop.go:17`, `particles.go:216` (occluder 0x615ED0), `particles_hooks.go:272` (shelter areas), `particles.go:181` (looping-clip emitters).

| file:line | guess | verdict | evidence / correct rule |
|---|---|---|---|
| ui/charcard.go:129 | (card +0x370 and DAT_00A4D4D6 are taken as set / clear [H]). | NOT JUDGED | card +0x370 / DAT_00A4D4D6 writers not traced |
| ui/options.go:259 | case rel < optDragX0-5: // left arrow [H]: one step | NOT JUDGED | options arrow widget 0x7619xx not decompiled |
| ui/options.go:261 | case rel > optDragX1+5: // right arrow [H] | NOT JUDGED | same |
| ui/options.go:278 | [H] the spinner clamps at its ends. | NOT JUDGED | same |
| ui/armory.go:77 | c = facGrey // [H] the hit widget has no sprite; the hover tint is a guess | PORT | hover tint of a sprite-less hit widget: no draw exists to compare |
| ui/ending.go:478 | first frame from ending the show at once [H]. | PRIOR |  |
| ui/text_test.go:53 | {"%1d %2d", []any{1}, "1 %2d"}, // [H] missing argument stays verbatim | PORT | test of the port formatter |
| ui/popup.go:44 | popupBtnX is the absolute x (the (l.W-1024)/2 shift for other canvases is [H]) of button i | PORT | canvas shift for non-1024 widths: the original canvas is 1024x768 only |
| ui/popup.go:83 | titleH = len(lines) * f.LineHeight() // [H] title box height = wrapped lines | CONFIRMED | 0x6D3CB0: title height = 0x6253F0(2, 1.0) (wrapped-text height of the title at width w-96) + 20 added to the 48 base, i.e. wrapped lines x line height [S for 0x6253F0 = height] |
| ui/popup.go:144 | popupFrame draws the nine-patch frame at r with 48 px corners (edges and centre stretched  | CONFIRMED | [S] 0x6D3CB0 draws FRAME_T/FRAME_L/... once each with source du2 = min(span, sprite size) - 1 and destination right/bottom edge x2/y2 = span end (0x633500 signature, i35): source cropped to the span, then stretched |
| ui/text.go:241 | b.WriteString(tmpl[start:i]) // [H] missing argument: keep the code | NOT JUDGED | formatter 0x5A6660 missing-argument path not read |
| ui/brief.go:59 | Show2DHelp bool // [H] show 2D VIEW and HELP instead of BACK (page not identified) | NOT JUDGED | page not identified **Update 2026-12-13 (i56 D38): judged WRONG; page 5 (fifth title tab) shows 2D VIEW at x 387 with BACK moved to 537, page 9 shows HELP at 537 with BACK at 387; BACK is never replaced.** |
| ui/strategic.go:170 | out.Rect(2, strategicRowX, y, strategicRowW, strategicRowH, selRow) // [H] Go-only highlig | PORT | Go-only highlight |
| ui/minimap_draw.go:196 | that one tile replaces the hero tile [C: i37 sec 11.3]. [H] the border has | PRIOR |  |
| ui/ending_test.go:19 | if w.W != 1821 // w.H != 1323 { // doc i22 says 1822 x 1323: a one pixel [H] rounding diff | PORT | test tolerance |
| ui/saveload.go:84 | Naming bool // [H] the entry is drawn only here and no buttons show; the spec only gives t | NOT JUDGED | naming widget not read |
| ui/saveload.go:191 | m.Page = max(0, m.Page-1) // [H] the spinner clamps; the wrap rule was not read | NOT JUDGED | page spinner wrap not read |
| ui/crosshair.go:56 | does not load is drawn 32 x 32 [H] so the renderer reports it missing. | PORT | missing-asset fallback |
| ui/screens.go:9 | named constant with an [H] comment (settled values: i28 Q4, i32, i37, i41). | PORT | convention note |
| ui/combo.go:70 | tall [H]; the widget class 0x761990 was not decompiled, so the thumb (a | NOT JUDGED | widget class 0x761990 not decompiled |
| ui/combo.go:72 | drag mapping are Go-side [H]. | NOT JUDGED | same |
| ui/combo.go:134 | if span := len(m.Known) - ComboKnownRows; span > 0 { // thumb [H] | NOT JUDGED | same |
| ui/combo.go:141 | for k := 0; k < ComboLearnRows; k++ { // [H] all three backdrops are drawn, even for empty | NOT JUDGED | 0x6EF9E0 row backdrop loop not re-read |
| ui/combo.go:142 | [H] the row backdrop shows ATT_OV while hovered (also when pressed). | NOT JUDGED | same |
| ui/inventory_input.go:288 | return false // [H] the original re-equips without testing; refusing keeps the slot's item | PORT | port refuses where the original re-equips (stated deviation) |
| ui/minimap/ping.go:48 | ex(current zoom). Out-of-range settlements use 1 [H]. | NOT JUDGED | out-of-range settlement index: 0x71xxxx table read past end, not checked |
| input/camera.go:614 | key time the pose equals that key. [H] the original truncates the track | CONFIRMED | stated rule (ftol of the track time) matches i26/i53 track player; port keeps the fraction (deviation) |
| resources/stage_particles.go:23 | [H] the scenarioN.res fallback of LoadSTG is not searched. | NOT JUDGED | LoadSTG fallback not read |
| platform/openal_device_darwin.go:36 | Windows [H]), creates the context, disables doppler and allocates the | PORT | platform note |
| platform/mixer.go:185 | The SFX mute is [H]: 0x5A1D80 sets a sound-system flag that zeroes source | PRIOR |  |
| animation/morph.go:212 | without a track would read before a null array. [H] 0 here. | PORT | original reads out of bounds (undefined); port picks 0 |
| platform/render_gl_cgo.go:261 | reads is then never rewritten in place. [H] Without it, on macOS, the | PORT | platform note |
| world/unit_track.go:198 | [H] the re-parent propagation 0x4892D0 (closed nodes with children | NOT JUDGED | 0x4892D0 re-parent not read |
| animation/rebase.go:141 | singular matrix returns identity. [H] the DLL's singular-case result. | NOT JUDGED | D3DX singular inverse result not read (D3DXMatrixInverse returns NULL and leaves out untouched [S]) |
| animation/rebase.go:251 | original; [H] here both ends are key 0. | NOT JUDGED | not read |
| audio/system.go:6 | Confidence tags follow i7: [C] code read, [S] strong, [H] inferred. Every [H] | PORT | convention note |
| world/particles/particles.go:8 | is mostly [H] (S02/S07 open item). The model used here: | PORT | package note; rules in i47 / Q7 |
| audio/music.go:300 | [H] The original starts the row drawn on the update the fade ends; the | UNDECIDABLE | row start vs fade end is frame timing: capture the music row index around a fade end |
| audio/movie/player.go:26 | output queue does not run dry between frames [H]. | PORT | decoder buffering |
| gameplay/script/builtins_m8b.go:482 | returned. [H] for the target selection. | NOT JUDGED | switch_controllable_unit target pick not re-read |
| gameplay/structure/structure.go:284 | s.Blockers = !p.NotBlock // [H] notBlock gates never insert blockers | CONFIRMED | i53 0x48D4B0: T+0x3E notBlock set -> nothing inserted or removed (FACTS l.1199) |
| gameplay/script/builtins_units.go:68 | Name string // +0x18 display name (item.res Name [H]) | NOT JUDGED | item +0x18 name source not re-read |
| gameplay/script/builtins_units.go:1821 | with the quantity. [H] the quantity formatting of 0x5A6660 is | NOT JUDGED | 0x5A6660 quantity format not read |
| format/script/lexer.go:40 | payloads) ends the input. The pow operator is written '^' ([H], g1 Q4.7); | CONFIRMED | token table 0xA214C8: "^" -> -46 pow (FACTS l.32, i30e) |
| gameplay/script/builtins_world.go:475 | never writes them outside the resets, so the port counts game time, [H]). | WRONG | Q6: 0x4CD5D0 adds the scaled frame ms only while the world runs, not paused (A500D2), not in a cut scene (ctl+0x744), mission open (A59298 == 0) |
| gameplay/script/builtins_world.go:1498 | (S2L1 "joan_cut_scene_1", speed 1.0) runs 52000 ms. [H] a missing | NOT JUDGED | cut-scene length fallback not read |
| gameplay/structure/set.go:700 | [H] the original deletes on the item-loop pass after the one that set | PORT | frame-order deviation, rule stated |
| rendering/particle_sim.go:73 | Position [3]float32 // [H] added to the spawn origin | NOT JUDGED | Position offset semantics not re-read |
| rendering/particle_sim.go:185 | MaxLive, slots reused lowest first [H]) and the emission state I. | NOT JUDGED | slot reuse order of the particle pool not read |
| rendering/particle_sim.go:517 | highest first like the draw loop of 0x67FAF0 [H]). | WRONG | [S] 0x67FAF0 l.258 walks particles 1..count ascending (0x6638B0 count), not highest first |
| format/level/stg.go:43 | frame [H]). | PORT | stage-local frame, origin 0 by construction |
| rendering/static_scene.go:276 | [H] the folder (Vegetation\Trees\...) classifies the | NOT JUDGED | tree classification rule not read |
| rendering/static_scene.go:281 | [H] tree props are 3D meshes in the object frame: keep the | NOT JUDGED | same |
| rendering/lightning.go:15 | [H] its constructor value is taken as 0 (any first texture allowed). | NOT JUDGED | ctor value not read |
| rendering/lightning.go:58 | so the strike rate per second is tied to the 30 Hz tick. [H] call rate. | PRIOR |  |
| rendering/flicker.go:23 | once per simulation tick. [H] call rate (per sim tick, not per render frame). | PRIOR |  |
| physics/shape.go:41 | model scale (+0x28) is taken as 1 [H]. | CONFIRMED | i53: units have no scale key, model +0x28 = 1.0 (FACTS l.1202) |
| physics/movement.go:144 | (float accumulation; the port's node list starts at the unit, [H] whether | NOT JUDGED | node list start not re-read |
| physics/detour.go:17 | the same game time at any frame length [H]. | PORT | frame-independence choice |
| engine/glow_play.go:26 | [H] The stage props are the port's world items here: the heading is the | PORT | port data mapping |
| savecompat/fresh.go:128 | 0. [H] the original stamps the frame that crossed 11999; the port uses | PORT | frame stamp deviation, rule stated |
| engine/mission_script.go:118 | [H] The party table 0x9F861C is filled at run time; heroTypeCodes stands | UNDECIDABLE | party table 0x9F861C is filled at run time: dump 0x9F861C after mission load **Correction 2026-12-13 (i56): the party table 0x9F861C is static read-only data (JOAN_OF_ARC, JEAN_DE_METZ, LAHIRE, ALENCON, no writer); the table is not filled at run time, so `heroTypeCodes` is the right model (CONFIRMED, not UNDECIDABLE).** |
| engine/brief_nav.go:15 | the help popup; the six unit rows are not ported [H]). Townships (3) and | PORT | not ported |
| savecompat/fresh_entities.go:90 | +0x7B = 2: OpenWithInteract objects and (M2: 3 of 3) gates without a nation [H]. | NOT JUDGED | +0x7B for gates without nation not read |
| savecompat/fresh_entities.go:166 | sell list (the sell lists are script state [H]). | PORT | script state |
| engine/world_objects.go:54 | the stage bake already draws them [H]. | PORT | port bake |
| engine/world_objects.go:100 | g := rng.New(0) // [H] engine without streams (tests): a fixed generator | PORT | test generator |
| engine/world_objects.go:417 | [H] the script offsets are not rotated by the item yaw. | PRIOR |  |
| engine/world_objects.go:527 | [H]); an unknown clip shows the library's first frame [H]. | NOT JUDGED | unknown-clip frame not read |
| engine/ladder_play.go:32 | [H] The clip root motion is not read: each A/B step moves the hero by one | PRIOR |  |
| engine/ladder_play.go:67 | climbFallbackMs = 600 // [H] a climb clip missing from the table | PORT | missing-asset fallback |
| engine/ladder_play.go:311 | ps.climbPlay(actCDnCA) // [H] the top entry goes on to the A grip | NOT JUDGED | top entry grip not re-read |
| engine/bow_aim.go:353 | b.frameAt += crosshairStep + 1 // [H] the original re-stamps to now; this keeps 2 ms == 33 | PORT | stated deviation (re-stamp) |
| engine/bow_aim.go:416 | runs). [H] J (0x432D30) not read; taken as K. | NOT JUDGED | J scheme 0x432D30 range branch not read |
| engine/bow_aim.go:444 | when RTS, a cut scene or a track took the camera the range mode ends [H]. | NOT JUDGED | range-mode end triggers not read |
| engine/shot_aim.go:40 | uses the heading]. Item targets (s +0x2DD) keep the caller's point [H]. | NOT JUDGED | item-target re-aim not read |
| engine/hero_t5.go:145 | that go with it are not modelled [H]. | PORT | rule [C], not modelled |
| engine/destructible.go:21 | maps with walls or kegs [H]). Melee swings and | NOT JUDGED | not read |
| engine/destructible.go:127 | auto-heal that follow stay with the counted KegBlasts [H]; the area test is | NOT JUDGED | not read |
| engine/destructible.go:128 | a 3D distance <= radius [H] and the damage is non-zero when the keg's item | NOT JUDGED | keg area test: i52 gives 0x41C5E0 for item blasts; whether kegs use it not checked |
| engine/destructible.go:248 | arrowZBand is the height above a structure in which an arrow hits it [H]. | NOT JUDGED | arrow band for structures not read |
| engine/ground_pickup.go:45 | [H] Both model scales are 1; the unit radius and height (+0xF0 / +0xF4) | WRONG | units scale 1.0 is right; items use the .stg CreateObject Scale on model +0x28 (0x4F3DF0, 9 shipped objects 0.2..1.2), reach = itemR*itemScale + unitR (i51/i53) |
| engine/ground_pickup.go:236 | sphere; [H] that model +0xC8 is this header field and the scale is 1). No | WRONG | same: item model scale = .stg Scale, not 1 |
| engine/hud_hold.go:82 | [H] RTS moves are not task records in the port (IssueOrder starts the | PORT | port structure |
| engine/ai_search.go:148 | model; it is not applied [H]. | CONFIRMED | Q1: rule now [C] (walk-mesh component labels 0x675660); apply it |
| engine/ai_search.go:166 | (no body building/room data) [H]. | CONFIRMED | Q1: same, keep pass |
| engine/ai_search.go:192 | ascending stands in for the grid cell / body list order of 0x5EF610 [H]. | NOT JUDGED | 0x5EF610 cell walk order not read |
| engine/ai_search.go:264 | 'S': class 8 with type mask 0x40 (not modelled [H]) and LOS. | WRONG | 0x54B480 l.409-431: 'S' needs hostile 0x5094D0, class 8 and type +0x11C & 0x40 = TRIGGER_STONE_ATTACK (CANNON, TREBUCHET, SIEGE_TOWER have it; engines without it are never 'S' targets), then LOS; the port takes any class 8 |
| engine/ai_search.go:537 | ItemSize is short(item type +0x24): not loaded [H], 0. | CONFIRMED | rule known, UNPORTED: item type +0x24 is the width (i52 #5, W/L at +0x24/+0x26); ItemSize returns 0 |
| engine/movies.go:119 | [H] the original resolves it through 0x6099C0; the loose file lookup is the | PRIOR |  |
| engine/play.go:727 | the UP clip plays on; the jump has no locomotion clip [H] | PORT | port clip choice |
| engine/cutscene_camera.go:160 | the scene, not under the state-7 black quad [C i26]. [H] applied when the | NOT JUDGED | open transition wait not read |
| engine/cutscene_camera.go:202 | [H] only one stage is loaded: a camera aimed at another stage keeps | PORT | port loads one stage |
| engine/mission_preview.go:55 | pose at the attach bone [H]. | NOT JUDGED | attach bone pose not read |
| engine/mission_preview.go:427 | uses the soft reference so the fade is not cut at 0x80 [H]. | NOT JUDGED | fade reference not read |
| engine/minimap_play.go:300 | character) and for nation 0, else the nation relation. [H] the two effect | PORT | no per-unit effect objects in the port; rule stated |
| engine/loadwarm_test.go:68 | reads the install cold from disk and is just logged [H]. | PORT | test |
| engine/unique_drop.go:17 | tail record plus the port's floor table). [H] the heading (0x499FD0), | CONFIRMED | rule known, UNPORTED: FACTS l.1097 (i51 0x50AFE0): heading 0x499FD0(+0x1A), z = +0x218 + 0.1 with a building, +0x114 tail |
| engine/mount_play.go:29 | [H] The gate's rider | WRONG | 0x4F8550 l.234/236: rider +0x173 = type+0x185 = unit.res HorseRiding, +0x17B = type+0x189 = ElephantRiding (0x525080 column order); gate kind 2 needs HorseRiding != 0, kind 3 ElephantRiding != 0 (JOAN 10 / 0) |
| engine/mount_play.go:63 | horse = 1 // [H] see the file comment | WRONG | same: read HorseRiding from unit.res, not the H_IDLE row |
| engine/mount_play.go:75 | (+0x1E6 != 0) instead of trying the next one. [H] A dead first hit is | WRONG | Q2: no dead-mount test anywhere; drop the alive filter (keep the rider test) |
| engine/mount_play.go:201 | cu.action = 0 // [H] on foot the clip plays without the action lock | NOT JUDGED | on-foot clip lock not read |
| engine/interact_play.go:192 | 0x438F80). [H] the cell-list walk is taken over every unit; the weapon | PORT | port walk scope |
| engine/interact_play.go:321 | it.Kind7E = 0x200 // [H] an OpenWithInteract box is interactable | NOT JUDGED | box +0x7E for OpenWithInteract not traced (i51 0x48BA00 gives the interact test itself) |
| engine/frontend.go:634 | would jump the 2000 ms fade [H]. | PORT | port fade timing |
| engine/daytime.go:195 | the saved light blocks, which the port approximates with a snap [H]. | PORT | stated approximation |
| engine/particles_hooks.go:112 | item with an actor, 0x501190 gate local_48 / +0x86) [H]. | NOT JUDGED | 0x501190 local_48 gate not re-read |
| engine/particles_hooks.go:132 | success the unit's terrain clock is set (0x41A2A0 writes +0x3A4). [H] the | WRONG | i52 #1 (FACTS l.1126): 0x41B640 checks the unit's OWN body (+0x2F5 -> +0x5C), not the mount: skip when body+0x218*1.0/46.1+0.5 < body+0x1FE, or when body +0x212 and +0x20E are set and polygon 0x637DA0(+0x20E)+0x24 (model ref) != 0 |
| engine/particles_hooks.go:272 | roll). [H] the kind 4 shelter areas (0x60D5F0) are not modelled (never | CONFIRMED | rule known, UNPORTED: i47 9.2 kind 4 shelter areas 0x60D5F0 |
| engine/key_names.go:30 | is the stored one (the RTS mode keeps the scheme it was entered with) [H]. | PRIOR |  |
| engine/savegame.go:133 | "section 15: only mode, main character, command points, +0xED and the camera slot are mode | PRIOR | i52/i53 savegame section row (shifted) |
| engine/savegame.go:135 | "sections 9/10 (fresh start): when no save was loaded and the live game holds no items/fac | NOT JUDGED | sections 9/10 synthesis: not re-judged (only one prior savegame row exists) |
| engine/savegame.go:745 | Section 1: the calendar (date and time of day) is restored. [H] section 2 | PORT | port clock is monotonic |
| engine/enhance.go:161 | 1 + valid members; a leader with an empty list keeps its own. [H] An | PORT | original dereferences a null record (undefined); port picks own morale |
| engine/critical_armer.go:98 | return false // [H] see critMaxRedraws | PORT | original loops forever (no row); port gives up |
| engine/path_block.go:295 | [H] AI movers carry no horse velocity: the walk branch's velocity clear | PRIOR |  |
| engine/combat_kill.go:248 | where the attach built-ins write it [H]). | PORT | port stores the crew link at +0x384/+0x388 |
| engine/combat_kill.go:534 | (strength and dexterity, which the record does not type, read 0 [H]). | PORT | port record view |
| engine/card_inventory.go:500 | (0x45B720 / 0x45BBA0). The setters' 1..999 clamps are not applied [H]. | CONFIRMED | behaviour right, comment wrong: 0x45B720/0x45BBA0 have no 1..999 clamp (i50 #1); only unit_add_* clamp |
| engine/ai_shoot.go:39 | [H]. A missing clip in the chain is skipped to the next step [H]; a unit | PRIOR |  |
| engine/ai_shoot.go:41 | test uses the direction from the unit's position, not the hand point [H]. | NOT JUDGED | aim-test origin (hand point) not re-read |
| engine/savefresh.go:189 | gates [H]: Mission2-AutoSave has 10 for classes 2 and 3, 300 for the bridges | NOT JUDGED | gate HP values per save not derived |
| engine/savefresh.go:287 | mission start is not saved anywhere, so the start minute is a [H] value | UNDECIDABLE | mission start minute is not stored: capture the clock at mission start |
| engine/unit_ghost.go:35 | (collision kind 0). [H] Unit bodies do not otherwise block each other in | NOT JUDGED | unit-unit body blocking not read |
| engine/unit_ghost.go:74 | mount (+0x1E2) is u. [H] The original unhooks the rider (0x482930(0)), so | CONFIRMED | i51: H_DROP 0x48B460 -> 0x482930(mount,0) clears mount +0x1E6; port keeps the link (deviation) |
| engine/unit_ghost.go:80 | if o == u // o.ghost // !cb.alive(o) { // clearGround: kind-0 (ghosted) bodies never block | CONFIRMED | [S] death 0x7C6240 l.509 sets actor+0xB8 = 0, so a dead body has collision kind 0 and never blocks (0x6A31D0), although 0x693170 has no alive filter |
| engine/weaponwarm.go:17 | SRangeWeaponId is not drawn [H]: the original shows it only while shooting, | NOT JUDGED | SRangeWeaponId draw rule not read |
| engine/weaponwarm.go:42 | palette is the rest pose of a skinned item: identity per bone [H]. The | PORT | renderer note |
| engine/units_world.go:87 | sight is not modelled here [H]: every candidate is visible. | PORT | adapter without LOS; rule is the search LOS 0x560D80 (i48) |
| engine/hero_combo.go:114 | kind with taken == slots (0 when none). [H] JUMP_ATTACK_B and | PRIOR |  |
| engine/critical_armer_test.go:60 | No available row: the original hangs; the port gives up [H]. | PORT | test |
| engine/hero_actions.go:195 | between the two forward taps cancels the tap. [H] "a keyboard event" | CONFIRMED | i51 0x430480: DAT_00A51D5E = any keyboard event this frame |
| engine/hero_actions.go:250 | anyPressed reports a frame with a key press (DAT_00A51D5E != 0 [H]). | CONFIRMED | same |
| engine/audio_play.go:96 | Yaw: p.HDir * rad, Pitch: p.VDir * rad, // pitch sign convention [H] | NOT JUDGED | listener pitch sign not read |
| engine/audio_play.go:123 | load and play nothing. [H] The headless front end has no menu-track | PORT | headless front end |
| engine/audio_play.go:196 | ray is clear and the result is unchanged [H]. The candidate filter is the | PRIOR |  |
| engine/audio_play.go:259 | terrain texture of the grid cell (the first of the GRI texture pair). [H] | NOT JUDGED | GRI texture choice for footsteps not re-read |
| engine/audio_play.go:335 | that contains the hero, so the lowest containing recno wins. [H] the 4000 | NOT JUDGED | place pick order not read |
| engine/render_lightning.go:70 | ground plane, Dist = pose distance. [H] the sign of the original right | PRIOR |  |
| engine/render_lightning.go:94 | 0x4E5FC0 l.67-80); the bolt tick runs on the game clock. [H] the kind 4 shelter | PRIOR |  |
| engine/ride_play.go:82 | st.move = physics.HorseMove{} // the walk slot restarts in the new direction [H] | NOT JUDGED | walk-slot restart on direction change not read |
| engine/ride_play.go:106 | capMS, accel = physics.HorseWalkCap, physics.HorseWalkAccel // [H] H_BACK never gallops | NOT JUDGED | H_BACK gait cap not read (0x43D7A0 sets H_BACK 0x45 for moveCode<0) |
| engine/facility_screens.go:26 | workshop after the barrack. [H] a workshop request replaces a barrack one | NOT JUDGED | request precedence not read |
| engine/card_switch.go:19 | l.99-106; [H] heroTypeCodes stands in for the run-time table 0x9F861C). | UNDECIDABLE | same run-time table 0x9F861C as mission_script.go:118 **Correction 2026-12-13 (i56): the party table 0x9F861C is static read-only data (JOAN_OF_ARC, JEAN_DE_METZ, LAHIRE, ALENCON, no writer); the table is not filled at run time, so `heroTypeCodes` is the right model (CONFIRMED, not UNDECIDABLE).** |
| engine/facility_play.go:444 | (0x4E4520 + 0x527FB0) [C: 0x467590 l.78-105, 150-181]. [H] not ported: | PORT | not ported, rule [C] |
| engine/facility_play.go:509 | pool are charged with the screen's pending totals. [H] the barrack screen | NOT JUDGED | barrack pending totals not read |
| engine/particles.go:181 | when it has ended. [H] the gates 0x4AEDE0 and emitter +0x1A == 2 are not | CONFIRMED | Q7: 0x4AEDE0 = live-emitter count (no-op); +0x1A == 2 = looping-clip emitters stepped by the actor draw 0x5AD060 -> port must skip them in the walk |
| engine/particles.go:216 | emitter plane sphere. [H] the occluder test 0x615ED0 is not modelled. | CONFIRMED | rule known, UNPORTED: i52 0x615ED0 occluder (sphere r=200 vs anti-portal planes) |
| engine/particles.go:256 | create no GPU object after the loading screen. [H] pool size. | PORT | pool size |
| engine/particles.go:325 | continue // [H] model particles (IsSmo) are simulated but not drawn | WRONG | Q7: IsSmo particles are drawn as one model actor each (0x681070 / 0x662F60); port skips them |
| engine/savefresh_test.go:231 | bytes that are open ([H]: extra +0xF/+0x11.., sub record pointers). | PORT | test |
| engine/savefresh_test.go:293 | (pointer, sell list: script state [H]); one y coordinate differs by 1 ulp | PORT | test |
| engine/loop_pace.go:44 | paceWindow is the averaging window in frames. [H] 16 frames: 133 ms | WRONG | FACTS i49 #6: the original feeds the raw whole-ms dt, no averaging (deliberate port deviation) |
| engine/loop_pace.go:49 | passes through unsmoothed. [H] | WRONG | same |
| engine/loop_pace.go:52 | paceMaxCorrMS caps the per-frame pay-back of the raw/fed difference. [H] | WRONG | same |
| engine/render_select.go:16 | frame. [H] the indicator is drawn with the actor's root matrix (position, | NOT JUDGED | select model node transform not read |
| engine/combat_play.go:703 | collision kind 0 never overlaps: a ghosted horse does not block. [H] The | PRIOR |  |
| engine/combat_play.go:817 | (sw.hit != nil). [H] the horse's action as the mount cunit's action (no | PRIOR |  |
| engine/combat_play.go:1374 | if hs == nil { // [H] no hit script: a frontal window over the middle of the clip | WRONG | i53 0x501190 l.677-850: no frontal-window fallback; with a body 0x416F20(id) is read unchecked, without a body events kind 1/2 at clock now radius weaponRange + 50 plus a 0x200 event radius 100 |
| engine/ground_drop.go:100 | return at("sphereradius") // [H] key name: no shipped type uses Sphere | CONFIRMED | key SphereRadius (i34 3.6, 4 positional values) |
| engine/units_host.go:111 | A type without the key uses its own code [H]. | NOT JUDGED | 0x531DF0 default not read |
| engine/units_host.go:431 | return // no draw stream: no list draw [H] | PORT | port draw stream |
| engine/units_host.go:546 | attach built-ins test first. Nothing else in the port writes it [H]. | PORT | port writer note |
| engine/units_host.go:821 | (1 gate, 4 wall, 7 consumable, 10 box; others unused by the built-ins) [H]. | NOT JUDGED | type +0 class tags not verified |
| engine/carry_over.go:177 | (max HP +0x13D), EP = 0x523700 (max EP +0x149). [H] the equipment bonus of | PORT | combat model adds the bonus |
| engine/ai_exec_t3.go:384 | 0x505DD0 the original still issues after it [H]. | PORT | stated deviation |
| engine/ai_play.go:377 | recno order as a stand-in for the grid order [H], and a final 51% roll | PRIOR |  |
| engine/ai_play.go:440 | priority are assumed [H]. | CONFIRMED | i52 0x651690: NEAREST_ARCHER = 4 archer-class block, NEAREST_HIGH_PRIORITY = 5 ranking 0x527790 |
| engine/ai_play.go:752 | en.queue.ExpireKeep(rt.clock, ai.OrderShoot) // held while the shot chain runs [H] | PRIOR |  |
| engine/ai_play.go:801 | end. A unit lacking the variant row plays plain IDLE [H]. | NOT JUDGED | 0x501190 with a missing variant row not read |
| engine/ai_play.go:1068 | action leaving 0x1A, and the DOWN clip is not played [H]. | PRIOR |  |
| engine/ai_play.go:1082 | the unit's shift speed (JUMP_B twice that [H]). | NOT JUDGED | JUMP_B shift speed not read |
| engine/ai_play.go:1386 | think happens inside the give_task call once 1 + interval < clock. [H] A | PORT | port tick order |
| engine/unit_tracks.go:82 | on the nav mesh so a cart given a plain MOVE still moves [H]. | PORT | stated deviation |
| engine/render_flicker.go:17 | [H] Not visible yet: the port does not draw the stage point lights, so | PRIOR |  |
| engine/hero_t5_test.go:63 | if peak < 1.5 // peak > 10 { // 8000 over 80 ms on mass 60 [H]: about 10.7 m/s | PORT | test |
| engine/camera_collide.go:32 | boomTerrainStep float32 = 4 // [H] march step of the terrain ray (the original tests the s | UNDECIDABLE | runtime capture (FACTS / triage 17b) |
| engine/camera_collide.go:34 | structCameraBand float32 = 300 // [H] height of a structure footprint for the ray (as the  | UNDECIDABLE | runtime capture |
| engine/camera_collide.go:294 | hd := [3]float32{-d[0], -d[1], 0} // [H] the footprint face normal: against the ray in the | UNDECIDABLE | runtime capture |
| engine/camera_collide.go:388 | p.Dist = float32(max(nd, 0)) // [H] the original does not clamp | UNDECIDABLE | runtime capture |
| engine/camera_collide.go:401 | [H] The sector-cell pre-cull (0x5EF610 cells against the six planes) is | NOT JUDGED | sector-cell pre-cull 0x5EF610 not read |
