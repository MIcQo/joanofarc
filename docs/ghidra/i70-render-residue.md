# i70: render residue (stencil shadow volumes, weapon slash trail, stage point lights)

Sources: text dump via `dq.py`, raw disassembly via `dis.sh`, shipped `data/map/scenario*/*.stg` (read-only).
Earlier facts reused without re-deriving: g7 Q3.12 / Q5.4 7 (`#S`/`#V` loader, stencil states), FACTS 1574 (0x5F1CC0 gates), i30c Gap 5 and i35 2.9 (trail spline), i33 6 (BlurVertexCtr offsets), FACTS 1548 (D3DLIGHT fill).

---

## Q1. Stencil shadow volumes (0x5E3040 and its use from 0x5F1CC0)

### ANSWER

**Who casts and for which light.**
- Only lights with light `+0x54 != 0` ("casts shadow", getter `0x5C6770`) and type != 0 take part (0x5EE1D0 at 0x5EE4DA, 0x5F0F80 at 0x5F15FB). The only writer of `+0x54 = 1` is the stage weather light builder `0x4A5020` (type 1 = directional entries); the setter `0x5C6740` has no caller; the light ctor `0x5C58A0` leaves `+0x54 = 0`. So **only the stage's directional weather lights cast shadows**; stage point lights (0x49B970) and item lights (0x49B7A0) never do.
- Pass structure (`0x5EBAC0` -> `0x5EE1D0(view, sectors, nSectors, stencilBits)`):
  1. Before the sector draw, 0x5EBAC0 (0x5EC6C4..0x5EC77A) sets STENCILENABLE 1, FUNC ALWAYS (8), PASS REPLACE (3), FAIL/ZFAIL KEEP, masks 0xFFFFFFFF, **without setting STENCILREF**; every drawn scene pixel gets the REF left over from the previous frame's last shadow quad, i.e. `1 << (bits-1)` (= 128 for 8-bit stencil). The frame clear (0x614760) sets stencil 0, so pixels not drawn (sky behind nothing) stay 0.
  2. Global loop (scene light list `+0x54`, count `+0x4C`): per qualifying light: REF 1, FUNC ALWAYS, FAIL/ZFAIL KEEP, masks -1, COLORWRITEENABLE 0 (if caps & 0x80); for each active sector (`0x5F0370`: sector `+0xDF` and `*sector != 0`) call `0x5F1CC0`. If any caster drew: shadow quad (below).
  3. Then per active sector `0x5F0F80(view, sceneLights, nSceneLights, bits)`: same loop over the **sector** light list (`+0xDA`, count `+0xD2`) with the `+0x54` filter, plus a per-light `Clear(0, NULL, STENCIL, 0, 0.0, 1 << (bits-1))` (0x5F161E..0x5F1637). Since no sector light has `+0x54`, this pass never draws in shipped data.
- Caster selection in `0x5F1CC0` (per render node of the sector actor list `sector+0xCA`, next `+0x20`): visible (0x5AD030, 0x5AB620, 0x5D0480), bounding sphere (0x5ACC80) in frustum with radius x 3.0 (`0x9CF798`); `d = |actorPos - cameraPos(view+0xA4)|`; height gate (RTS mode `DAT_00A5B9F8 == 4`, or `actorZ - camZ <= 100 / 300 / 0`, FACTS 1574).
  - Dynamic `#S` volume when `d <= 1000` (`0x9CF778`) **and** (level `0xA58054 == 3`, or level 2 and node type `0xB` whose unit id or unit `+0x1E6` equals `DAT_00A5B9E8`); otherwise dynamic only under the `DAT_00A5272B > 3 && DAT_00A58FA7 == 1 && DAT_00A5D384 != 0` override. `0x5AD830` returns 0 when the model has no `#S` mesh.
  - Else static `#V` when `d <= 2000` (`0x9CFB6C`) and the model has a `#V` (`0x5D7380`).
  - `ZBIAS 1` is set once per call (0x5F1D05); CULL CW (2) restored at the end.

**Static `#V` path (0x5F1CC0).** World matrix = actor frame (`node[0x23]`, `0x60EC70`); all materials of the `#V` object get flags `0x10`, draw (`0x5D0570(view,1,0)`) with STENCILPASS INCRSAT (4); then flags `0x11`, draw with DECRSAT (5). The `#V` mesh is a pre-built closed volume; it does **not** depend on the light direction (same volume for every light).

**Dynamic `#S` path: `0x5E3040(view, light, &verts, &nVerts, &idx, &nTris, &flag, outWorld, extra)` (thiscall on the `#S` mesh instance).**
1. Mesh vertex formats accepted: `mesh+4` in {1, 2, 5}; vertex count `mesh+0x10 >= 3` (or the shared-source variant `mesh+0x0B` copying counts/pointers from `mesh+0x0C`).
2. Light position / direction (game types: 0 ambient, 1 directional, 2 spot, 3 point; `0x5C5C30` maps them to D3D 3/3/2/1):
   - light attached to a frame (`light+4`): pos = frame world translation (`0x60C310`, matrix +0x30), dir = frame world row 2 (`0x60C220`, +0x20..+0x28);
   - else pos = `light+0x0C..+0x14`, dir = row 2 of the rotation built by `0x60BD00(heading +0x18, pitch +0x1C, 0, roll +0x20)`.
   - Types 2 and 3 with a mesh frame (`*mesh != 0`): `dir = normalize(meshFramePos - lightPos)` (0x5E31C0..0x5E3206), **one direction per mesh, not per vertex**.
3. Space: if the mesh has a frame and `mesh+0x18 == 0`, pos and dir are taken into mesh-local space with the inverse frame matrix and `outWorld = frame world`; else `outWorld = identity` (`0xA18A78`).
4. Weld map (built once, `mesh+0x108`, shorts): vertex `i` maps to the first earlier vertex with bit-identical position (`0x60CED0` exact float compare).
5. For each triangle (indices `mesh+0x48`, count `mesh+0x40`) with welded indices `a,b,c` all different: `N = (b - a) x (c - b)`; if light type is 1 or 3 and `N . dir < 1e-7` (double `0x9D9748`) the triangle is **light-facing**: it is emitted unchanged (front cap) and its three edges are toggled into a sorted edge set (`0x5E2C80`, stored reversed: edge a->b is inserted as (b,a); an edge already present in either orientation is removed). Spot lights (type 2) emit nothing (no shadow). No back cap.
6. Each remaining (silhouette) edge `(p, q)` adds two side triangles `(p, q, p+V)` and `(q, q+V, p+V)` where `V` = vertex count (`+V` = extruded copy).
7. Vertex output (stride 0x24, deduplicated through a remap table): `i < V`: position of source vertex `i`; `i >= V`: `src[i-V] + dir * (300 + extra)` (`0x9D7280` = 300.0, 0x5E3C9A..0x5E3E3E). The source read for this step uses stride 0x24 (0x5E3C90). Diffuse bytes `+0x18..+0x1B` = 0,0,0,0xFF.
   `extra` = `model->bsphere(+0x0C)` `+0x40 + +0x3C` (radius + centre z of the model bounding sphere; the same object gets radius 150 in 0x687CC0) [S on the field names].
8. Draw (0x5F1CC0): RS 0xD, combine 1, flags 0, `SetTransform(WORLD, outWorld)`; CULL CW (2) + PASS INCRSAT, `DrawIndexedPrimitive(TRIANGLELIST, nTris)`; CULL CCW (3) + PASS DECRSAT, draw again.

**Shadow quad.**
- Global pass (0x5EE6FA..0x5EE872): 4 vertices covering the viewport rect (`view+0x10..+0x1C`, +1.0 on right/bottom), colour **black with alpha 0x80** (an alpha is computed from the light colours and immediately overwritten: `movb %al,-0x7d(%ebp)` then `movb $0x80,-0x7d(%ebp)` at 0x5EE751/0x5EE754); RS 0xE, combine 0x20011, flags 0x10; STENCILREF = `(1 << (bits-1)) - count` where `count` is always 0 (0x5E3040 always writes `*flag = 0`); STENCILFUNC LESS (2) i.e. `ref < stencil`; PASS/FAIL/ZFAIL REPLACE; `DrawPrimitive(TRIANGLESTRIP (5), 0, 2)`. All quad pixels are reset to `ref`.
- Sector pass (0x5F0F80, not reached with shipped data): 6-vertex TRIANGLELIST quad (2 triangles), ZFUNC GREATER (5) during the draw then LESSEQUAL (4), alpha byte = low 8 bits of `round(255 * |c| / S1 * (1 - S0 / (S0 + S1)))` where `|c| = trunc(sqrt(r^2+g^2+b^2))` of light bytes `+0x34..+0x36`, `S0` = sum of `|c|` over type-0 lights / 2, `S1` = sum over other lights / 2 (scene list unfiltered + sector lights filtered by 0x5C6070/0x5C6770); `0x9D0328` = 255.0, `0x9D3E18` = 0.5.

**Why the count works.** Shadowed pixels end at `128 + 1` (front faces of the volume pass the depth test, back faces do not; pass 1 draws the outward faces since the game's normal cull is CW), so `128 < stencil` shades them; the quad's REPLACE puts 128 back for the next light. The very first frame (no previous REF 128) shades nothing.

### CONFIDENCE
[C] for the states, constants, selection, silhouette and extrusion code; [S] for "only weather directional lights cast" (no other `+0x54` writer found, setter uncalled), for `extra` being the bounding-sphere top, and for the winding argument (outward faces drawn in pass 1).

### EVIDENCE
- 0x5E3040: type gate 0x5E3068..0x5E3089; light pos/dir 0x5E3120..0x5E31AD (`0x5C5BE0` = light+4, `0x60C310`, `0x60C220`, `0x60BD00`); point dir 0x5E31B0..0x5E3206; local space 0x5E320F..0x5E3299; `fld 0x9D7280; fadd [ebp+0x28]` 0x5E32C6; weld 0x5E346C..0x5E3678; face test `fcompl 0x9D9748` (0x5E3916, 0x5E3A41), case 1 at 0x5E38A0, case 3 at 0x5E38A9, others skip (0x5E38B6); edge pushes `0x4095A7` -> 0x5E2C80; side quads 0x5E3B5F..0x5E3C14 (`add 0x10(mesh)`); extrusion 0x5E3C9A..0x5E3E3E.
- 0x5F1CC0 decompile: draw 0x5F8250(0xD), 0x5FA250(1), SetTransform(0x100), RS 0x16=2/0x37=4, 0x600A90(4,0,n), RS 0x16=3/0x37=5, draw.
- 0x5EBAC0 0x5EC6C4..0x5EC77A (stencil REPLACE before the sector draw, no REF); 0x5EE1D0 0x5EE4F0..0x5EE586 (REF 1 etc.), quad 0x5EE74C..0x5EE872; 0x5F0F80 Clear 0x5F1611..0x5F1637, `ret 0x10` (4 args, 4th = bits from `DAT_00A5272B`).
- Light `+0x54`: `0x5C6770` reads it; `0x4A5020` writes 1 for type 1; `0x5C58A0` ctor sets `param_1[0x15] = 0`.

### Go spec
- `PlacedModel.ShadowMesh` / `RenderPlane.ShadowMesh` is set nowhere outside tests (scene.go:525/556 only read it). Populate it only for **actors** that have `#S` (dynamic) or `#V` (static); sector/static planes never cast.
- Shadow light: iterate the stage weather lights with type 1 (directional) and the cast flag; skip when none. Item and stage point lights never cast.
- Per caster per frame: `d = |actorPos - eye|`; dynamic if `d <= 1000` and (level 3 or (level 2 and the actor is the controlled hero)); else `#V` if `d <= 2000`; else none. Bounding sphere frustum test with radius x 3.
- Dynamic volume build (CPU, per frame, from the current skinned `#S` positions): `dir` = light direction (directional: the light's forward vector; point: `normalize(meshFramePos - lightPos)`), in mesh space when the mesh has a frame. Weld equal positions; light-facing = `dot(cross(b-a, c-b), dir) < 1e-7`; front cap = those triangles; silhouette = edges that appear once among the light-facing triangles; sides `(p,q,p')`, `(q,q',p')` with `p' = p + dir*(300 + sphereCentreZ + sphereRadius)`. No back cap. Spot lights: no volume.
- Draw: depth test on, depth write off, colour write off, polygon offset (ZBIAS 1); pass 1 cull the faces the game culls normally (D3D CW) with stencil op INCR (saturating) on depth pass; pass 2 the opposite cull with DECR. Keep the order INCR then DECR.
- Stencil baseline and quad: give drawn scene pixels stencil 128 (either write 128 during the opaque draw like the original, or clear the stencil to 128 before the volumes; the original leaves sky pixels at 0, which only matters if a volume could cover the sky). Quad: full viewport, black, alpha 0x80 (constant for the global pass), blend SRCALPHA/INVSRCALPHA, stencil func LESS with ref 128 (GL `GL_LESS` has the same `ref < stencil` meaning), all ops REPLACE.
- Current Go `renderStencilShadows` (scene.go:1117): ref 0 + LESS on a 0 baseline is equivalent while counts only go up then down; it draws for every caster mesh regardless of light/level/distance and receives no meshes. Differences to fix: caster selection, CPU volume build, the `extra` extrusion length, light filter.

---

## Q2. Weapon slash trail

### ANSWER
**Objects.** Trail object (0xAF bytes, ctor 0x687130, init `0x6871F0(item)`):
`+0x00` render actor (type 0x27), `+0x04` model, `+0x08` frame handle, `+0x0C` item recno, `+0x10` first vertex index, `+0x14` active (u8), `+0x15` subdivide flag = 1, `+0x16 + 0x18*i` local blade points i (12 bytes used), `+0x8E` n points (= item type `+0xC3` BlurVertexCtr, copied from type `+0xE6 + 12*i`), `+0x90` rows built, `+0x92` sample rate 60 /s, `+0x94` row capacity 500, `+0x96` dirty, `+0x97` swing start clock, `+0x9B` swing duration ms (default 1300 = 0x514), `+0x9F` last sample clock, `+0xA3/+0xA7/+0xAB` sample list head (newest) / tail (oldest) / count.
Texture: type `+0xC5` name (`0x6099C0(name,1,0)`), empty -> `SLASH_02`. Nothing is drawn when n < 2 (0x687CC0 gate `1 < n`).

**Where trails start.** Units keep two trails at unit `+0x32D` and `+0x331` (created by 0x50A480). `0x501190` starts each non-null trail with `0x687500(dur)` for melee task ids {0x1C, 0x1D, 0x08, 0x19, 0x1E, 0x1F, 0x20, 0x21, 0x49, 0x53, 0x46, 0x44} (block at l.677, calls at 0x502CC9..0x502D10) and for 0x22 (0x502F16..0x502F5D). `dur = trunc(0x504800(unit, actionIdx))` (`call 0x4074CD; call __ftol 0x7B26CC; push eax`): 0 when unit `+0x2F5 == 0` or the index is 0, else the length `clip+0x3C - clip+0x38` (0x42D130) of the clip named at action record `+0x4D` in the library selected by record `+0x6E` (record = `0x4168D0(unit action list, idx)`, stride 0x99). `0x687500(0)` falls back to 1300 ms. Thrown projectiles also get a trail (0x5133E0: new trail, `0x6871F0`, `0x687500(projectile+0x32)`).

**Start `0x687500(dur)`.** If n != 0 and the item exists: clear samples (0x689400), start = now (`DAT_00A500BA`), duration = dur or 1300; pose the item actor (`0x5AD060(DAT_00A48CCC, 1, &mesh, &x)`); matrix M = world matrix (`+0x58`) of the mesh frame (`0x5CF8D0`), or of the actor's attach frame `actor+0x8C` when `actor+4 != 0`; every row of the ribbon is filled with the n points `M * local_i`; actor shown; active = 1.

**Per frame `0x687880` (from actor draw 0x5ABA20 when node type == 0x27).**
1. If `start + duration < now`: start = 0 (swing over, `0x687850`).
2. Trim with lifetime 150 ms (`0x688550(0x96)`).
3. If `lastSample + 1000/60 (=16, integer) < now`: when swing over and count > 2: trim(1) then sample; when swing over otherwise: trim(1); when swinging: sample; sampling sets `lastSample = now`.
4. Swing over and rows == 0: hide actor, inactive.
5. If dirty: rebuild ribbon (`0x6889C0`).

**Sample `0x6883D0`.** If rows >= 500: trim(1). Pose the item actor, take M as above, `P_i = M * local_i` (`point_transform` = D3DX TransformCoord), push (`0x6895C0` on list `+0xA3`): new head with time stamp now; tangents (`0x6898D0(out, A, B, C, 0) = ((B-A) + (C-B))/2`): older neighbour N gets `(NN - head)/2` (NN = N->next or N), head gets `(N - head)/2`. Dirty = 1.
So **the two sample points per frame are the two BlurVertexCtr points of the item type, transformed by the weapon's current world matrix.**

**Trim `0x688550(L)`** (i30c): drop tail samples older than `now - L`; the straddling one is moved to `newer + f*(old - newer)`, `f = (t_newer + L - now) / (t_newer - t_old)` (`0x689A20`), its and its neighbour's tangents recomputed.

**Build `0x6889C0`** (i30c / i35): rows from newest to oldest; when flag `+0x15` and the largest per-point distance `m` to the next sample is `> 2.0` (`0x9CF794`), insert `k = trunc(m/2.0) - 1` Hermite rows at `t = j/k` (`0x688FD0`, P0 = newer, T0 its tangent, P1 = older, T1 its tangent); stop at 500 rows; rows past the last are copies of the last row; `u = row / rowsBuilt` at vertex `+0x10`.

**Mesh and material `0x687CC0`.** One object, `(cap+1) * n` vertices (stride 0x18: pos, diffuse `+0x0C` = 0xFFFFFFFF, u `+0x10`, v `+0x14` = `1 - i/(n-1)`), `(2n-2) * cap` triangles; per row r and column i: `(v(r,i), v(r,i+1), v(r+1,i))` and `(v(r,i+1), v(r+1,i+1), v(r+1,i))`. Material: reset 0x5D52A0 (combine 1), diffuse -1, texture stage 0, RS 7, `+0x40 = 2`, flags `|= 0x102`. Actor `+0xC8 = 10.0`, model bounding radius 150.0.

### CONFIDENCE
[C] for all constants, call arguments and order; [S] for the meaning of unit `+0x2F5` (actor present) and the task-id list being "melee attacks".

### EVIDENCE
0x6871F0 (init: `+0x9B = 0x514`, `+0x92 = 0x3C`, `+0x94 = 500`, `+0x15 = 1`, copy from type `+0xE6`), 0x687500, 0x504800 + 0x42D130, dis 0x502CB8..0x502D15 and 0x502F16..0x502F62, 0x687880, 0x6883D0 (dis 0x688433..0x6884ED: matrix choice `actor+4` / `actor+0x8C`, list at `+0xA3`), 0x6895C0, 0x688550, 0x6889C0, 0x687CC0.

### Go spec
- Trail per weapon hand (and per thrown projectile): fields as above; n = `BlurVertexCtr` (banks.go:48) with the local points of the `BlurVertexCtr` lines; skip when n < 2.
- Start on the listed task ids with `dur = trunc(clipEnd - clipStart)` of the action's clip (ms), 1300 when unknown.
- Each world frame: end swing at `start + dur < now`; trim 150 ms; sample every `> 16 ms` while swinging (points = weapon world matrix x local points; weapon matrix = item model frame, or its attach frame when attached); after the swing, trim(1) per tick until empty, then hide.
- Ribbon build per i30c; UV `u = row/rows`, `v = 1 - i/(n-1)`; material `SlashTrailMaterial()` (passes.go:91) with the type texture or SLASH_02, vertex colour white.

---

## Q3. Stage point lights

### ANSWER
**Live light sources.**
1. Stage script `CreateLight` blocks (`.stg`, parser `0x49B970` from `0x44E5F0`): fields in order scene_name, light_name, light_type (0..3), Red, Green, Blue, Alpha (bytes `+0x34..+0x37`), HD / V (key `HD` = `0x9D4234` resp. `VD` = `0x9D4230` means degrees, factor 0.017453292, any other key radians; stored `+0x18`, `+0x1C`), X + world `+0x44`, Y + world `+0x48`, Z (`+0x0C..+0x14`), ATT0..2 (`+0x48..+0x50`), Radius (`+0x2C`), ModifyEffect (0x4B03E0: `NONE` 0, `RANDOM_ATTENUATION` 1, else 0), then optional Group / ModifyRate / ModifyRange until `}`.
   - scene_name `Main scene`: the light is added to the global list (0x5EB5D0) and then **removed and deleted** before the parser returns (`0x5EB700` -> scalar deleting dtor `0x5EB7D0(1)`, dis 0x49BF2A..0x49BF57; a Group would keep a dangling pointer).
   - any other scene_name: the light goes into that sector's list (`0x54E6A0(name)`, `0x5F0040`: sector `+0xDA`, count `+0xD2`).
   - Shipped data: all 827 CreateLight blocks are `light_type 3` (point) in `scene_sector_N` sectors, 11 with RANDOM_ATTENUATION; none uses `Main scene`. The same light is often repeated for neighbouring sectors (e.g. S1L1 "Light 11" in sector_113 and sector_129).
2. Item lights `0x49B7A0` (called from the item actor builder 0x42F210 when the item has an actor and no light yet `+0x92 == 0`): type record `+0x186` enable, `+0x187` type 0..3 (0x5C58A0), `+0x188` group mode, `+0x189` colour dword (light `+0x34`), `+0x18D..+0x195` position (light `+0x0C..+0x14`), `+0x199/+0x19D` angles (`+0x18/+0x1C`), `+0x1A1..+0x1A9` ATT0..2, `+0x1AD` range. Added to the **global** scene list (0x5EB5D0), a new light group is created (0x4B0640, id stored at item `+0x92`, mode = `+0x188`, light appended), and for spot/point the light frame is parented to the item actor frame `actor+0x8C` (0x60EC70), so it moves with the item.
3. Stage weather lights `0x4A5020` (ambient / directional from the stage record, global list; directional ones get the shadow flag `+0x54 = 1`).
4. Level-load light `DAT_00A48CD0` (0x49AE00): point, white, pos (100,100,200), range 250, ATT 1 / 0.001 / 0, created then `+0x58 = 0` (disabled) - no enabler was found [S].

**Selection for drawing (fixed function and shaders).**
- Global list: `0x5EEBC0` calls `0x5C6110` for each light passing `0x5C6070` (`+0x58` enabled, not culled `+0x59`, type 0/1 or type 2/3 with a frame): type 0 adds its colour to the global AMBIENT render state; others are `SetLight(slot, light+0x5E)` + `LightEnable(slot, TRUE)`. These stay on for the whole view.
- Sector lists: `0x5F07F0` (sector draw) enables the sector's lights the same way before drawing that sector's static mesh, secondary planes and the actors of that sector, and disables them (0x5C6250) afterwards. So a stage point light lights only geometry and actors of the sector(s) it is listed in.
- D3D point light per FACTS 1548: diffuse = colour * intensity / 255, range = Radius, attenuation `1/(a0 + a1 d + a2 d^2)`, zero beyond range.
- `0x61AE30` (vertex-shader path) does not choose lights itself: it walks the device's enabled lights (`GetLightEnable`/`GetLight` for slots `< DAT_00A5259F`) and copies them by D3D type into `c_point_light_*` (position, attenuation = `0x5BD220(a0,a1,a2,range)`, diffuse, specular), `c_spot_light_*` (falloff from cos(theta/2), cos(phi/2)), `c_directional_light_*`; the directional light whose device slot equals the scene's dot3 light (registered by 0x5ED9D0 at scene `+0xB5`, slot from light `+0xC6`) also fills `c_dot3_light_direction` when the material has flag 1; unused slots up to the shader's counts get zero colour and attenuation (1,0,0,0). The shader path therefore sees exactly the fixed-function set above.

**Flicker.** Groups are stepped by `0x4B0780` (world update 0x4E5FC0); mode 1 writes ATT1 (`+0x4C`) of every light in the group and marks it dirty (`0x5C5C00`, `+0x5A = 1`, re-filled by 0x5C5C30 at the next enable). This is what `engine/render_flicker.go` and `rendering/flicker.go` already port; the value takes effect through the per-sector D3D point light (ATT1 term). Item lights use the item type `+0x188` as the group mode with min/max/rate left 0 (no 0x4AFD20 call); a mode-1 item group would then divide 0 by rate 0 for its phase length [H: effect not traced].

### CONFIDENCE
[C] for the parser branches, the Main-scene deletion, sector lists, enable/disable, item light fields and shader upload; [C] data census; [S] for the level-load light being permanently off and for the meaning of world `+0x44/+0x48` (stage part origin).

### EVIDENCE
0x49B970 (decompile + dis 0x49B9C7..0x49B9F2, 0x49BF2A..0x49BF57), 0x5EB700 (dis 0x5EB73B..0x5EB757), 0x5F0040, 0x49B7A0, 0x5C58A0 defaults (`+0x2C` 10000, `+0x48` 1, `+0x4C` 1, `+0x50` 0, `+0x58` 1), 0x5C6070, 0x5C6110, 0x5EEBC0, 0x5F07F0, 0x61AE30, 0x4A5020, 0x49AE00, 0x4AFD60, 0x4B0780; `data/map/scenario*/*.stg`.

### Go spec
- Load every CreateLight with `scene_name != "Main scene"` into the named sector (all shipped ones are type 3); X/Y plus the stage-part origin. Ignore `Main scene` lights.
- When drawing a sector (terrain/static planes and actors assigned to it), add that sector's point lights (max per draw as the device allows) on top of the global lights: global = enabled weather directional + ambient + item lights. Point term `colour/255 * intensity / (ATT0 + ATT1 d + ATT2 d^2)` for `d <= Radius`, 0 beyond.
- Item lights: from the item type fields above, parented to the item model frame, global (all sectors).
- Feed `LightFlicker.Value` to ATT1 of every light of the group each world update (render_flicker.go:17 comment "not visible yet" goes away once the sector point lights are drawn); `CreateLight` in stage_particles.go:56-61 already gives the group values.
- 0x42A2B0 stays dead (FACTS 1572); no day-minute light ramp feeds any light.

---

## Conflicts with earlier reports
- g7 Q5.4 7 / FACTS 511 ("Quad: STENCILREF=<shadow ref>") is completed: ref = `1 << (stencilBits-1)` minus an always-zero count, baseline written by the sector draw with REPLACE; sector-light pass clears to the same value.
- FACTS 534 "shadows per light (stencil clear 1)": the per-light clear (sector pass only) uses `1 << (bits-1)`, not 1; the global pass has no clear.
- FACTS 1574 "dynamic volume 0x5E3040 not decoded": decoded above.
