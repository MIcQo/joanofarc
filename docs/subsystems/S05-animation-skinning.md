# S05 — Animation and Skinning (deep dive, milestone M5)

> Phase 3 portion (**asset formats**). Runtime behavior (blending, upper/lower split, root motion, sockets) follows in Phase 5.
> Byte layouts: `04-file-formats.md` §6. Validation: spike `src/tools/spikes/mesh`.

## 1. Asset families [C]
| Asset | Role | Status |
|-------|------|--------|
| `.SMO` (1,228) | Rigid meshes: props, buildings, terrain pieces, sky (`model\sky01.smo`), weapons | grammar validated |
| `.AM1` (588) | **Skinned meshes** (vertices carry bone influences), plus a bone count in the header | grammar validated |
| `.AM3` (944) | **Skeletons** (bone names and child lists, 3ds Max Biped naming) | grammar validated |
| `.AM2` (357) | **Clip libraries**: named clips on one timeline (ms) + one key track per bone; key = `f32 timeMs` + row-major 3×4 **affine** matrix; optional effect trailer (particle-script events) | key streams validated in all 357 files; trailer in 351 (Q3.3, trailer only) |
| `.MDA` / `.MA` | Morph (per-vertex) animation and its clip list: flags, water waves (`Object\Models_Items\Flags\…`, `WaterWave\SmallWave\anim\`) | headers only (Q3.4) |
| `.AMT` | Texture/UV animation [H] | headers only |
| `.NOD` | Node hierarchy for composite objects (buildings) [H] | headers only |
| `Resource\animscr.res` | RES38 bank (347 entries) of `VERSION 1.0` text: animation event scripts (sounds/effects per frame) [S] | container validated; text semantics Phase 4/5 |

## 2. Naming conventions [C] (from `unit\`, `anim\`, `model\`)
- `<Name>.AM1` / `<Name>.AM3` / `<Name>.am2`: skinned mesh, skeleton and clip library of one character.
- `#S` suffix (e.g. `Joan_of_Arc#S.AM1/.AM3`) and `#V` suffix (`Joan_of_Arc#V.SMO`) mark variant meshes: `#S` skinned, `#V` a rigid version [H] (used for LOD or the RTS view? Q3.12).
- Armour variants: `joan_armorB#S.AM1`, `…armorC…` (equipment levels change the body mesh).
- `model\!joan_H.SMO`, `!joan_M.SMO`: `!` prefix + `_H`/`_M` = high/medium detail portraits or LODs [H].
- `_P.AM1` suffix appears in code (`0x42F9C0`) [?].

## 3. Skinning model [C] data / [S] runtime
- Each skinned vertex stores, per influence, the **bone index, weight, and the vertex position and normal in that bone's space**. The skinned position is `Σ wᵢ · (Mᵢ · pᵢ)`, with no separate inverse-bind matrices needed. This matches V3D `SkinVertex::add_bone(int, D3DVECTOR&, D3DVECTOR&, float)` and `skin_deform` [S].
- Influence counts across all `.AM1` vertices: 1 (235,678), 2 (29,902), 3 (952), 4 (140), 5 (58), 7 (5). GPU skinning (`hardware_skin.nvo`, vs1.1) must therefore handle up to 7 influences, or fall back to CPU skinning as the original does (`SOFTBONE.SYS` forces software) [S].
- The per-vertex adjacency list (`nAdj` ints) is skipped by the loader [C]. Its use is unknown [?].
- **Data hygiene [C]:** 619 influence normals are zero and 416 hold `0xCDCDCDCD` (MSVC debug fill) in 6 `english_light_infantry*` files. The Go loader must recompute these normals.

## 3a. Animation keys [C]
- One track per bone (count = `.AM3` bone count). Key times are monotonic in ms on the library's shared timeline, and a clip is the `[startMs, endMs]` window of its table entry.
- Keys are **general affine** 3×4 matrices: 99.2% rotations, 0.46% uniformly scaled, 0.35% with non-uniform scale or shear (flags, carts, breaking walls, some characters). Interpolation must therefore handle scale and shear: decompose into translation, rotation (quaternion slerp) and scale-shear (lerp), or lerp the matrix rows and re-orthogonalise only when the key was orthonormal. Parity with the original's interpolation method is checked in Phase 5 (Q2.17).

## 3b. Runtime skinning and animation (Phase 5) [C] structure / [S] details
- **Per frame, per visible actor:** "update bones for actor" (evaluate `.AM2` keys → bone matrices via the `.AM3` hierarchy), then "update skins for actor", then draw. Actors that share a model are batched ("disp / flush groupable actor") [C labels].
- **Two skinning paths:**
  - **Hardware** skinning in the vertex shader (`hardware_skin.nvo`, fragment `calculate_skin_vertex`; "plane submit hardware skin"). Enabled when the device has hardware vertex shaders and `SOFTBONE.SYS` is absent (S02 §2).
  - **Software** skinning on the CPU otherwise, using the V3D math DLL slot (doc 01 §V3D) for the vector work [S].
  
  **Bone palette (Phase 5, Q5.6) [C] upload / [S] limit:** bone b is a 4×3 matrix in vertex-shader constants **c(17 + 3b)**, uploaded in chunks of 24 bones (`0x5D0570`, `0x5D2B80`, `0x5E67B0`; `SetVertexShaderConstant`). With vs_1_1's 96 constants, one draw holds at most 26 bones. But **92 shipped `.AM1` models exceed 26 bones** (units up to 46, items up to 133), so those must use the software path or a larger constant file [H]. **Go:** pass bones in a uniform buffer (≥ 133 bones), with no batch splitting needed.
- **Morph targets** (`en3d\morph.cpp`, `.MDA`/`.MA`, Q3.4) run alongside skinning (facial/door/cloth animation [H]).
- **Shadow volumes** use per-actor shadow meshes (S02 / doc 06 §7).
- **Go:** GPU skinning only (GLSL), with a bone-palette size chosen per model. The CPU path is unnecessary. Animation sampling follows §3a (affine keys, linear interpolation [S]).

## 3c. Animation data binding (Phase 5 follow-up, Q2.17) [C] data / [S]/[H] runtime
- **Action → clip:** each row of a character's action table (`STD.SET`, e.g. `JOAN`, `EHINFCAP`) names its clip with **`UPPERFILE`** (the `.AM2` file, e.g. `joan_of_arc`) and **`UPPERNAME`** (the clip inside it, e.g. `F_ATKA`). **These are not an upper-body mask.** All 103 `JOAN` rows use them, and there is no separate lower-body column. Locomotion vs action layering by bone subset (Bip01 spine) is therefore [H] and not visible in the data; treat each action as a full-body clip until a capture proves otherwise.
- **`BLEND_TIME`** (ms) = the cross-fade into the action. `JOAN` values: 10 (attacks, 58 rows), 50 (32), 250 (7), 200 (idles), 100, 40, 5, 150. Blend shape: linear over that time [S]. `START_TIME`/`END_TIME` sub-range the clip.
- **Key interpolation:** `.AM2` stores 3×4 affine keys per bone at millisecond times (§3a). Sampling interpolates between neighbouring keys [S] (linear on the affine components; quaternion decomposition is not indicated anywhere).
- **Hit scripts:** `Resource\animscr.res` (RES38, **347** `Key : value` entries, referenced by the action table's `SCRIPT` column). Fields: `Code`, `StartTime`/`EndTime` (ms window where the hit is active), `Range`, `StartForceTime` (ms when the knock-back force applies), `StartVerticalAngle`/`EndVerticalAngle` and `StartHorizontalAngle`/`EndHorizontalAngle` (hit cone, typically ±45°), `SoundScriptName`, `EmitterFlag` [C].
- **Attachments:** items attach by **bone name** (`item.res` `AttachBoneName`): `bip01 R Hand` (123), `bip01 L Hand` (30), `NONE` (89), plus named nodes on siege models (`box07`, `cannon`, `cylinder01`, …) [C]. Riders and horses use the `H_*` actions (`H_MNT_L/R`, `H_DMNT_*`) [C names]; the mount socket is [?].
- **Root motion:** unit speed comes from data (`WalkSpeed`/`RunSpeed`, S07 §4.1) and code moves the unit. Clip root translation is not used for locomotion [S].

## 4. Mesh topology [C]
Triangle **strips** with 16-bit indices: two seed indices, then one index per triangle. A triangle is degenerate (skipped) when any two of its indices are equal. Winding alternates per triangle. The loader also converts strips into a triangle list for collision/picking (`0x5CE800` per triangle) [S].

## 5. Materials [S]
Per object: four RGBA float blocks (`.SMO`; three in `.AM1`), a bounding sphere, and a texture index into the file's texture table. Trailer tag 1 gives two extra texture indices per object (multi-texture layers, −1 = none). Texture names are 20-byte fields, possibly unterminated. A positive size means an embedded image, loaded through D3DX from memory.

## 6. Go mapping (preview)
`asset/mesh`: decode to `Mesh{Objects []SubMesh{Indices []uint16 (converted to list), Vertices, Material, TexIdx}}`. `asset/skel` (AM3), `asset/clip` (AM2). The skinning shader takes up to 8 influences, or uses CPU skinning for parity tests.

## 7. Open questions
~~Q5.6~~ (resolved, §3b; the fallback for >26 bones is [H]). Q3.3 (AM2 effect-trailer variants only; key streams are resolved), Q3.4 (MDA/MA/AMT/NOD), Q3.12 (`#S`/`#V`/`!…_H/_M` variant usage), Q2.17 (animscr events, bone masks, sockets, root motion).
