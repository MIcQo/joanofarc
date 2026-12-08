# 06 — Rendering Pipeline (Phase 5)

> Status: **Phase 5 done** (follow-ups folded in during Phase 6). Confidence tags: [C] confirmed from code or data, [S] strong inference, [H] hypothesis, [?] unknown.
> Deep dives: **S02** (window, device, renderer), S05 §runtime (skinning), S11 §drawing (UI), S07 (terrain data).
> Rule: behavior and data only. No decompiled code is reproduced here; addresses are cited as evidence.

## 1. Summary
The original renders with **Direct3D 8**, fullscreen **1024×768 only**, without vsync. It uses a mixed fixed-function / programmable pipeline:
- **Vertex shaders are linked at run time** from NVIDIA NVLink fragments (`SHADER\*.nvo` + `SHADER\nvlinker.dll`). The fragments cover transform, lighting, fog, hardware skinning, clip plane and **atmospheric scattering**.
- Two tiny **`ps.1.0` pixel shaders** (`clip_am.pso`, `clip_at.pso`).
- **Stencil shadow volumes** for actors.

The world is organised in scene sectors (1024-unit squares from `.stg`), culled with **anti-portals** (`.por`) and drawn in a fixed pass order. Lighting comes from named, time-of-day **light stages** (`map\common.lgt`) and **scattering stages** (`map\common.sca`), selected by each map's `.day` schedule.

For Go this maps cleanly onto OpenGL 3.3 (ADR-001): write GLSL equivalents of the fragment set, draw the passes in the same order, and use a depth-stencil buffer for shadow volumes.

## 2. Device and presentation [C] (`0x5F6B60` create D3D, `0x5F6C00` create device; details in S02)
| Item | Original behaviour | Go port |
|------|--------------------|---------|
| Resolution | Enumerates adapter modes and requires **exactly 1024×768**; prefers 32-bit formats and the refresh rate stored in config (`0xA58046`, adapter `0xA58036`) | Any window size. Internal 1024×768 UI layout, scaled (S11) |
| Window | Always fullscreen (window style popup; `Windowed = 0`) | Windowed and fullscreen |
| Back buffers | 1, no multisampling; swap effect DISCARD or FLIP by a config flag (`0xA500A0`) | Default swap chain |
| Vsync | **Off** (`PresentationInterval = IMMEDIATE`); pacing by the 30 fps limiter (doc 01) | Vsync optional; keep the 30 Hz simulation step |
| Depth/stencil | Auto depth-stencil; the format is chosen by `0x5FFC90`. Stencil bits recorded: D15S1 → 1, D24S8 → 8, D24X4S4 → 4 | 24/8 depth-stencil |
| Vertex processing | Hardware T&L by default, software if the caps lack HW T&L. Marker files override it: `MIXEDVP.SYS` = mixed, `SOFTVP.SYS` = software. `SOFTBONE.SYS` disables hardware skinning | Always GPU |
| Lost device | `0x5FF4A0` recreates the extra surfaces/targets and resets cached render states (`0x5F7CA0`, `0x5F8110`, `0x5F8250`) | Not needed (GL contexts are not "lost") |
| Extra targets | A **512×256 render-target texture** (always, `0x603400`). A **1024×1024 depth-stencil** only when config byte `0xA58055 == 2` (`0x6032D0`) | Framebuffer objects |

**Graphics options validated at start-up (`0x45B240`, config bytes `0xA58054–0xA58056`) [C]:**

| Byte | Option [S name] | Requirement checked |
|------|-----------------|---------------------|
| `0xA58054` | shadows (levels 0–3) | levels 2–3 need ≥ 4 stencil bits, else level 1 |
| `0xA58055` | water reflection (0 static / 1 env-map / 2 real-time) | level 2 needs a test 64×64 render target + depth surface, else 1; level 1 → 0 if a capability flag (`0xA52633`) is missing |
| `0xA58056` | bump-mapped water (EMBM) | texture-op cap `0x200000`, V8U8 256×256 texture, ≥ 2 texture stages; off with reflection level 2 on "geforce3" |

## 2a. Coordinate and projection conventions (Phase 5 follow-up, Q2.13) [C] unless tagged
| Item | Original | Evidence |
|------|----------|----------|
| Projection | **Left-handed** perspective (D3DX `PerspectiveFovLH` form: `m[2][3] = +1`, `m[2][2] = zf/(zf−zn)`, `m[3][2] = −zn·zf/(zf−zn)`), aspect = viewport w/h. An orthographic mode also exists (`0x767723`) | `0x6141A0` → `0x7674A4` |
| Matrix convention | D3D **row vectors** (`v' = v·M`). World → view = inverse of the camera's world matrix | `0x6141A0` (`matrix_inverse`, `matrix_multiply` order) |
| Near / far | Mission view (`0x5615C0`): **near 4.0, far 4096**; other views: near 1.0, far ≈4096, ortho far 16384; constructor default 1.0 / 8193 | `0x613CA0` callers, `0x613730` |
| Field of view | Vertical FOV derived from the view's FOV field through a CRT call, then halved (`× 0.5`) before cot. The default value was not located [?] | `0x7674A4` |
| Heading 0° / rotation sense | **0° = +X; angles increase toward +Y** (direction = (cos θ, sin θ)). From anti-portal data: `HDir 1.57` on a quad lying along X (normal +Y), `HDir 0` on a quad along Y (normal +X), `HDir 1.92` (110°) perpendicular to its 200° edge | `.por` files [C]; units/camera use the same angle fields [S] |
| Camera basis | At heading 0 the camera basis maps camera-forward to world **+X** (base matrix rows (0,−1,0), (0,0,−1), (1,0,0)), then yaw/pitch/roll rotations | `0x60BD00` [C] matrix / [S] reading |
| World up | Z-up (heights and `.cm` z values) [S]. The sign interplay of the base matrix with pitch needs a screenshot check (RT5.4) | — |
| Scale | 46.1 units = 1 m (S07 §4.1) | `0x9CF780` |

**Go:** use a right-handed GL convention internally and convert at the data boundary with one documented mirror (flip Y in view space, or keep LH and set `glFrontFace` accordingly). Parity screenshots at fixed `.cm` poses decide (RT5.4).

**Bone constant layout (GPU skinning) [C]:** each bone matrix (bone record `+0x58`, stride 0xA0) is **transposed** (`matrix_transpose`) and the first 3 rows of the transpose are uploaded. Register c(17+3b+k) therefore holds **column k of the row-vector D3DMATRIX** (k = 0..2), with the translation in `.w`; the shader evaluates `dp4` against `(x, y, z, 1)`. **GLSL rule:** upload the 16 floats of each D3DMATRIX **unchanged** into a column-major GL `mat4` and compute `mat * vec4(p, 1.0)`. The GL matrix is then Mᵀ, so `Mᵀ·p` equals the original row-vector `p·M`, and no manual transpose is needed. (Transposing again would reproduce the classic row/column bug.)

## 3. Frame structure [C] from the engine's profiler labels + call order (doc 02 §3)
```
View3D::render
  Scene::render
    render sky box                     (sky mesh from .day: model\sky01.smo + two scrolling cloud textures, CL_SPD 0.01)
    turn on light                      (current light stage: 1 directional "sun" + 1 ambient, §5)
    sort sector                        (scene sectors, anti-portal culling with .por)
    render all sector front to back    (opaque)
      render grouped primitive         (batched static geometry)
      render sector → render plane (wall | road | water | 2D | actor | billboard | particles | others)
      render actors in sector → update bones / update skins → disp / flush groupable actor (instanced batches)
    render all sector back to front    (transparent: sector-sorted actors and planes)
    draw shadow → create shadow volume → render shadow volume   (stencil, §7)
    turn off light
  view3d render primitives / render actor / render ordered (RenderOrder: key-sorted queue for late transparent geometry)
  view3d EndScene
view2d render                          (UI, S11)
minimap display
flip (Awaiting GPU to render)          (Present)
```
"Plane" (`en3d\plane.cpp`) is the engine's generic **renderable mesh batch**: material + stage setup ("plane set material / set stage / apply stage / set custom texture"), static or dynamic vertex/index submission, and hardware skin submission. The plane **type** decides the pass and sorting (table above).

**Simulation labels** in the same profiler table confirm the update order inside a tick (doc 02): unit process (action, move, rotate, script), trigger process, physics (pass-through, slope height, path, polygon), collision, weather, particles (emitter, event sequence, update), dynamic grass (generate, merge grid planes, alpha), minimap.

## 4. Vertex programs: NVLink fragments [C] files / [S] linking behaviour
The engine links **vertex shaders at run time** from named fragments using NVIDIA's NVLink (`SHADER\nvlinker.dll`, fragment object files `*.nvo` with magic `NVFO`). The fragment and register names are plain strings in the files:

| File | Fragments (`NVFN…`) | Purpose |
|------|---------------------|---------|
| `transform.nvo` | calculate_objectspace_position/normal, transform_to_eyespace, transform_normal_to_eyespace, create_normalized_eye_to_vertex | positions and normals |
| `hardware_skin.nvo` | calculate_skin_vertex | GPU skinning (S05): bone b = 4×3 matrix at c(17+3b) |
| `lighting.nvo` | add_point/directional/spot_light (± `_no_specular`), calculate_dot3_light | per-vertex lights (constants `c_point_light_*`, `c_directional_light_*`, `c_spot_light_*`, `c_dot3_light_direction`) |
| `fog.nvo` | calculate_object_to_eye_vector, calculate_linear_normal_fog_factor, **calculate_height_fog_factor**, write_d3d_fog_factor, write_fog_to_texture_coordinate_1/2 | distance fog **and height fog**; fog can be written to the fog register or to a texture coordinate (`c_fog_constant`) |
| `scatter.nvo` | **scattering** | **Daylight atmospheric scattering** (Rayleigh + Mie with a Henyey-Greenstein phase term): constants `c_beta1_plus_beta2`, `c_beta_dash_1/2`, `c_one_over_beta1_plus_beta2`, `c_f_hg`, `c_term_multpliers` [sic], `c_sun_direction`, `c_sun_color`, `c_terrain_reflectance`; outputs extinction and in-scattering (§5) |
| `clip_plane.nvo` | clip_plane | user clip plane distance (`c_clip_plane`) → texture coordinate for `texkill` |
| `default_shader.nvo` | transform_and_write_position, write_untransformed_position, write_vertex_psize, diffuse/specular from vertex or material, write_default_texture_coordinate_0…7, clear_texture_coordinates | glue and outputs |

**Link lists (Q5.5, `0x618E40`) [C].** The program for a material is assembled from a key: shader kind (kind 7 = skinned), texture-coordinate count, material flags, light counts and the active lights.
- **Skinned** (kind 7): `calculate_skin_vertex`, then `add_point/directional/spot_light_no_specular` for each counted light, then diffuse from the material/vertex/default, `write_default_texture_coordinate_n`, optional `clip_plane`.
- **Normal**: `calculate_objectspace_position/normal`, `create_normalized_eye_to_vertex`, then one `add_*_light` per active light (types 1 point, 2 spot, 3 directional; the `_no_specular` variants when specular is off), optional `calculate_dot3_light`; **`scattering`** after `transform_to_eyespace` for scattering-enabled kinds (terrain/sky); then diffuse/specular writes from the material or the vertex by flags.
- **Fog**: `calculate_height_fog_factor` written to texture coordinate 1 or 2, so **height fog is applied through a texture lookup**; otherwise the D3D fog factor.

When hardware vertex shaders are unavailable (software or mixed vertex processing without shader support), D3D runs them in software or the fixed-function path is used [S]. **Go:** write these as GLSL functions composed per material permutation. They are small and well defined by name; the scattering model follows the published Hoffman–Preetham daylight model that these constant names come from [S].

## 5. Lighting, sky and atmosphere [C] data / [S] blending
- **Day schedule** (`map\<step>.day`, `Key : value`): `StageCount`, `RainProbability`/`RainPercentage`, `SnowProbability`/`SnowPercentage`, `SkyMesh` (e.g. `model\sky01.smo`), `CloudTexture1/2`, then per stage `StageName`, `StartTime`, `Duration` (in-game minutes; e.g. `Normal_06` 120+360 … `Normal_Night` 1400+160; story maps use fixed stages such as `Special_Night_1…3`).
- **Light stages** (`map\common.lgt`; per-map `.lgt` files are empty in S1): `LightNum`, `StageNum` (18), then entries `{IsOn, StageName, Type, Red, Green, Blue, Alpha, HDir, VDir}`. **Type 1 = directional (sun)** with direction from `HDir`/`VDir` in degrees (VDir 45 at 06:00 → 90 at noon → 135 at 18:00). **Type 0 = ambient**. Each stage has one of each.
- **Scattering stages** (`map\common.sca`): per `StageName`: `Rayleigh`, `Mie`, `Inscattering`, `G` (phase asymmetry), `DistanceModifier`, sun colour `Red/Green/Blue`, sun `DirectionX/Y/Z`. These feed the `scatter.nvo` constants.
- **Transitions are hard switches** [C] (Q5.1). Each update (`0x4A5630`, set-up `0x4A5020`) picks the **last** schedule entry whose `StartTime` ≤ the in-game minute (`0xA47BB4`). `0x42E160` then copies that stage's whole 0x18C-byte light record into the active set; this path has no interpolation. The same 0x18C record is the one saved in `.SAV` section 16 (S12), so the active stage survives a save. The same update rolls weather from `RainProbability` (`random(100)` < probability, start offset randomised) [C]. Any visual smoothing would have to come from the sky/cloud layers [?].
- **Weather override stages** [C]: `map\special.lgt` + `map\special.sca` (loaded by `0x4A6840`, the `"special"` set) define **Rain**, **Snow** and **Lightning** stages (2 lights each), which replace the time-of-day stage while that weather is active [S] (validated by spike `render`, `TestSpecialStages`).
- **Weather**: rain/snow chances per map, `Lightning` (flash; the weather module `0x614760` path), cloud speed `CL_SPD` 0.01, ambience coupling (S10 §3.2). Lens flare: `uti3d\lflare.cpp` with sprites in `INTERFAC.SET` table `LFLARE`.

## 6. Materials, textures and terrain [C] data / [S] stage mapping
- **Texture search order** (`0x608E10`, quality setting `0xA5804A`) [C]:

  | Quality | Search order |
  |---------|--------------|
  | low | `TEXTUREL\`, `TEXTURE\`, `TEXTUREH\` |
  | medium | `TEXTURE\`, `TEXTUREL\`, `TEXTUREH\` |
  | high | `TEXTUREH\`, `TEXTURE\`, `TEXTUREL\` |

  Only `TEXTURE\` ships, so every quality loads from it (**Q3.1 resolved**). Terrain textures live in `TEXTURE\TERRAIN\`.
- Formats: DDS (DXT and uncompressed), BMP, TGA, PNG (libpng 1.0.5), JPEG (doc 04). D3DX is statically linked for loading and for `D3DXCreateTexture`.
- **Terrain**: from `.gri` (S07 §2). Per vertex: height, base texture (plane 11), second texture (plane 13) with blend weight (plane 4 [H]), and vertex RGB (planes 1–3). Each sector also has a colour map (`SnL1_scene_sector_N.dds`). The `.PLN` cache shows materials with **up to 4 texture layers** (`PMAT`: 0x54-byte material + 4 × optional layer texture) [C]. Reading: layer 0 base, layer 1 second texture blended by vertex alpha, plus the sector colour map modulated in [S]. Terrain receives the scattering term (`c_terrain_reflectance`).
- **Dynamic grass**: generated per grid from terrain planes ("generate grass", "grass merge grid planes", "change grass alpha"), distance-faded [S].
- **Water (Q5.2) [C] option branches / [S] technique names**. Set up per water object in the stage loader (`0x4F5210`) from the graphics options validated at start-up (`0x45B240`); see the options table below.
  - A special case uses the `icelake` texture.
  - **`0xA58055` = 0**: static `waterpool` texture.
  - **= 1**: environment-mapped texture (plane flags `0xC`).
  - **= 2**: **real-time planar reflection** rendered into a 1024×1024 texture (`0x608080(1024,1024)`, plane flags `0x20010`), using the **1024×1024 depth-stencil surface** created only for this option (`0x6032D0`) and the clip-plane shaders (`clip_plane.nvo` + `clip_am/at.pso`) to cut geometry below the water plane [S].
  - **`0xA58056`** (bump water) adds an **EMBM** pass: the option requires the texture-op cap `0x200000` (bump-env-map), at least 2 texture stages, and creating a 256×256 **V8U8** (`D3DFMT 0x3C`) texture. It is disabled together with reflection on GeForce3 (driver workaround).

## 7. Shadows, clipping, special passes
- **Stencil shadow volumes: z-pass method** [C] (Q5.3; `0x5EE1D0`, per caster `0x5F1CC0`).
  1. Stencil on, ref 1, full masks, colour writes off (when the caps allow).
  2. Per caster, the volume is drawn twice with a z-bias of 1: **front faces (cull CW) with stencil-pass = increment-saturate**, then **back faces (cull CCW) with decrement-saturate**.
  3. Colour writes back on, then a **full-screen quad with alpha 0x80 (50%)** is drawn where the stencil count exceeds the reference, with REPLACE ops resetting the stencil.
  
  The shadow tint is derived from a light-colour magnitude (square root of the summed squared bytes) [S]. Go: the same z-pass algorithm, or a shadow-map option behind a rules switch.
- Shadow-volume set-up [C labels + error string]: "create shadow volume", "render shadow volume". The shadow model must have exactly one material ("Shadow volume model %1 does not have exactly 1 material"). The stencil bit depth is recorded at device creation. Shadow casters are actors (shadow models per item: `ShadowModel` in `item.res`, often `none`) [S].
- **Pixel shaders** (`ps.1.0`) [C] (disassembled with the Phase 5 tool):
  - `clip_am.pso`: sample t0; **`texkill` t3** (discard pixels on the negative side of the clip plane written by `clip_plane.nvo`); colour = (t0 × diffuse + specular) × c0.
  - `clip_at.pso`: as above, but alpha comes from the texture (alpha-tested materials).
  
  Use: user-clip-plane rendering (render-to-texture/reflection [S]).
- **Render-to-texture** [C]: a generic path (`0x5D8650`) binds a texture's surface plus a depth surface, sets view/projection and renders. The 512×256 target always exists and the 1024×1024 depth surface depends on config. The **512×256** target is the **save-game preview** [C]: on every save `0x4731E0` switches to it, renders the current view (`0x614760`), copies it out through a 512×256 surface (`CopyRects`) and writes `<name>.BMP` (24-bit) via `0x473550`. It is skipped when `no_save_preview_pict.sys` exists (S12 §3.2a).
- **Anti-portals** (`.por`, occluder quads `{4 corners, Pos1/Pos2 extents, Center, HDir/VDir}`): sectors or objects fully behind an anti-portal are culled [S].
- **Billboards and particles**: plane types "billboard" and "particles". Particle systems come from the pscript text files `script\pscript\*.txt` (266 files, doc 04) and are updated in the simulation tick (emitter → event sequence → particles).

## 8. 2D / UI drawing (summary; S11 §7)
`view2d render` runs after `EndScene` of the 3D view. Sprites come from `INTERFAC.SET` atlas rectangles on `int8x6\` DDS textures; text uses `.fin` glyph metrics + DDS atlas; the debug overlay uses GDI text. Screen positions are hard-coded for 1024×768 (Q4.9).

## 9. Go rendering design implications (input to doc 07 / ADR-001)
1. **Renderer core**: pass order as in §3; a `Plane` (mesh batch) abstraction with material + stage state; front-to-back opaque, back-to-front transparent, plus a key-sorted ordered queue.
2. **Shaders**: one GLSL "uber" program per permutation (skin on/off, light count, fog mode, scatter on/off, clip plane on/off, alpha test), generated from the fragment list in §4.
3. **Lighting data**: load `common.lgt`, `common.sca` and per-map `.day` as-is. **Hard-switch stages by default** (parity, §5). Smooth interpolation is an opt-in enhancement (`Rules.SmoothLightStages`), off in parity tests (S13 §3.2).
4. **Shadows**: z-pass stencil shadow volumes (§7). Alternative: shadow maps behind the opt-in rule `Rules.ShadowMaps` (doc 07 §9). Parity screenshots will tell.
5. **Resolution independence**: render 3D at native resolution; lay out UI in a 1024×768 virtual space.
6. **No dependency on** NVLink, D3DX or D3D8: data formats only.

## 10. Open questions (Phase 5)
Q2.13 (FOV default, up-axis sign: RT5.4), Q4.8 (2D widget/blend model).

~~Q1.10~~ (save preview: `0x4731E0` renders into the 512×256 target and writes the `.BMP` via `0x473550`), Q1.11, ~~Q5.1~~ (hard switch), ~~Q5.2~~ (water options, §6), ~~Q5.3~~ (z-pass), Q5.4 (fixed-function texture-stage setup per plane type, including the terrain layer combine), ~~Q5.5~~ (link lists, §4), ~~Q5.6~~ (bone palette: c17 + 3b, chunks of 24; S05 §3b).
