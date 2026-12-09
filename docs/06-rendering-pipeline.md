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
| Back buffers | 1, no multisampling; swap effect by `sys+0x18` (`0xA500A0`), which is **always 1 = D3DSWAPEFFECT_FLIP** [C] (DISCARD only if 0, never) | Default swap chain |
| Vsync | **Off** (`PresentationInterval = IMMEDIATE`); pacing by the **500 fps (2 ms) variable-step limiter** (doc 01 §6.1; the 30 fps branch is dead) | Vsync optional; Go keeps a 30 Hz simulation step (deliberate deviation) |
| Depth/stencil | Auto depth-stencil; the format is chosen by `0x5FFC90`. Stencil bits recorded: D15S1 → 1, D24S8 → 8, D24X4S4 → 4 | 24/8 depth-stencil |
| Vertex processing | Hardware T&L by default, software if the caps lack HW T&L. Marker files override it: `MIXEDVP.SYS` = mixed, `SOFTVP.SYS` = software. `SOFTBONE.SYS` disables hardware skinning | Always GPU |
| Lost device | `0x5FF4A0` recreates the extra surfaces/targets and resets cached render states (`0x5F7CA0`, `0x5F8110`, `0x5F8250`) | Not needed (GL contexts are not "lost") |
| Extra targets | A **512×256 render-target texture** (always, `0x603400`). A **1024×1024 depth-stencil** only when config byte `0xA58055 == 2` (`0x6032D0`) | Framebuffer objects |

**Graphics options validated at start-up (`0x45B240`, config bytes `0xA58054–0xA58056`) [C]:**

| Byte | Option [S name] | Requirement checked |
|------|-----------------|---------------------|
| `0xA58054` | shadows (levels 0–3); the only one with a UI (graphics page `0x74A700`, 4 radio buttons -> 0..3). Default by CPU MHz: 1 (<1001), 2 (<1501), else 3 | levels 2–3 need ≥ 4 stencil bits, else level 1 |
| `0xA58055` | water reflection (0 static / 1 env-map / 2 real-time). **No options UI**: defaults from CPU MHz (`0x45A010`: 0 if < 1001 MHz, else 1) or a hand-edited CONFIG.DAT; **level 2 is only reachable via CONFIG.DAT** [C] | level 2 needs a test 64×64 render target + depth surface, else 1; level 1 → 0 if a capability flag (`0xA52633`) is missing |
| `0xA58056` | bump-mapped water (EMBM); no options UI, default 1 | texture-op cap `0x200000`, V8U8 256×256 texture, ≥ 2 texture stages; off with reflection level 2 on "geforce3" |

These bytes are fields of the **CONFIG struct at base `0xA57FB8`** (the CONFIG.DAT image), **not** of the sys object: the older "`sys+0x9C/9D/9E`" naming is the same thing as `0xA58054/55/56` (+0x9C/9D/9E from the base) [C, Ghidra g2 Q1.5]. Validation (`0x45B240`, at start-up and after an options apply): shadows 2/3 with `DAT_00A5272B` (stencil bits) < 4 -> 1; reflection 2 -> 1 if `DAT_00A52733 == 0 && DAT_00A5253C == 0` or the 64x64 RT/depth test fails; reflection 1 -> 0 if `DAT_00A52633 == 0`; bump water -> 0 if `(DAT_00A52500 & 0x200000) == 0`, or the 256x256 V8U8 (`0x3C`) test fails, or `DAT_00A52504 < 2` stages; reflection 2 with a "geforce3" adapter string also forces bump 0. Other config defaults: `+0x9F` (0 if < 701 MHz else 1), `+0xA0/+0xA4` (500/30 below 701 MHz, scaled up to 1600/80 at >= 2000 MHz), `+0xA8 = -0.2`, `+0xAC = 1.1`, `+0xB0 = 1.0`. `0xA5804E` = trilinear option (mip filter LINEAR vs POINT), read only in the filter applier. `GlobalMemoryStatus` plays no part (result discarded, doc 01 §5.2); there is no RAM-based quality decision. Capability bytes `DAT_00A52627` (dot3 pixel shader), `0xA5262F` (bump env), `0xA52637` (env map) select material variants (§6a).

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
- **Transitions: snap at mission load, linear blend at runtime** [C] (Q5.1, **corrected by wave 2 / h7 §1.4**). Two paths exist. `0x4A5630` (single caller `0x659550`: mission load / time set; set-up `0x4A5020`) picks the **last** schedule entry whose `StartTime` ≤ the in-game minute (`0xA47BB4`) and `0x42E160` copies that stage's whole 0x18C-byte light record into the active set: a hard snap. The per-frame path `0x4A7F70` (called from `0x5634E0`) detects the clock crossing an entry and starts a transition (`0x4B21A0(stage, Duration)`: per-field deltas, timer at `+0x324`); every frame the values advance by `min(timer, elapsed)*delta`, so the lights (colour, direction, fog) **blend linearly from the previous stage to the new one over `Duration` in-game minutes** from the stage's start time, then hold. The earlier "no interpolation" statement held only for the load-time path. The same 0x18C record is the one saved in `.SAV` section 16 (S12), so the active stage survives a save. The same update rolls weather from `RainProbability` (`random(100)` < probability, start offset randomised) [C].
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
- **Terrain**: from `.gri` (S07 §2). Per vertex: height, base texture (plane 11), second texture (plane 13) with blend weight (plane 4 [H]), and vertex RGB (planes 1–3). Each sector also has a colour map (`SnL1_scene_sector_N.dds`). The `.PLN` cache shows materials with **up to 4 texture layers** (`PMAT`: 0x54-byte material + 4 × optional layer texture) [C]. Reading: layer 0 base, layer 1 second texture blended by vertex alpha, plus the sector colour map modulated in **[C]** (Ghidra g7: all 1,459 shipped terrain materials use combine `0x13` (808, 3 textures) or `0x12` (651, 2 textures), RS 0, filter 0, flags 0; see §6a). Terrain receives the scattering term (`c_terrain_reflectance`).
- **Dynamic grass**: generated per grid from terrain planes ("generate grass", "grass merge grid planes", "change grass alpha"), distance-faded [S].
- **Water (Q5.2) [C] option branches / [S] technique names**. Set up per water object in the stage loader (`0x4F5210`) from the graphics options validated at start-up (`0x45B240`); see the options table below.
  - A special case uses the `icelake` texture.
  - **`0xA58055` = 0**: static `waterpool` texture.
  - **= 1**: environment-mapped texture (plane flags `0xC`).
  - **= 2** (only via a hand-edited CONFIG.DAT, no UI): **real-time planar reflection** rendered into a 1024×1024 texture (`0x608080(1024,1024)`, plane flags `0x20010`), using the **1024×1024 depth-stencil surface** created only for this option (`0x6032D0`) and the clip-plane shaders (`clip_plane.nvo` + `clip_am/at.pso`) to cut geometry below the water plane [S].
  - **`0xA58056`** (bump water) adds an **EMBM** pass: the option requires the texture-op cap `0x200000` (bump-env-map), at least 2 texture stages, and creating a 256×256 **V8U8** (`D3DFMT 0x3C`) texture. It is disabled together with reflection on GeForce3 (driver workaround).

## 6a. Material state tables [C] (Ghidra g7 Q5.4; resolves Q5.4)
**Mechanism.** `en3d\sysen` keeps pending vs applied copies of state words; setters only write the pending word and set dirty flag `+0x163`; the master apply `0x6014D0` then runs the appliers. Material record (0x54 bytes): `+0x38` **RS mode** (setter `0x5F8250`, applier `0x5F82E0`), `+0x34` **combine mode** (`0x5FA250`/`0x5FA360`), `+0x3C` **filter mode** (`0x5FEC10`/`0x5FEC90`), `+0x20` **flags** (`0x6026A0`/`0x602750`), `+0x1C..1F` RGBA colour -> TEXTUREFACTOR, plus plane flags (`0x602080`/`0x602120`: bit0 dot3, 0x20 env, 0x40, 0x80 2nd light pass). The master apply demotes modes the device cannot run (RS 8 -> 0, RS 9 -> 1, combine 9 -> 1 without dot3) and has a multi-pass fallback for devices with few stages (`+0xE4/+0xE8` = MaxTextureBlendStages / MaxSimultaneousTextures); **GL needs none of this**. Device reset defaults (`0x5F8110`): CULLMODE CW, all MAG/MIN/MIP LINEAR, **ALPHAREF 0x80, ALPHAFUNC GREATEREQUAL**; default material combine 1, RS 0, filter 0, flags 0.

**RS modes (`+0x38`)**, columns Light / Z / ZWrite / Blend (SRC/DEST) / AlphaTest:
| RS | L | Z | ZW | Blend | AT | Use / notes |
|----|---|---|----|-------|----|-------------|
| 0 | 1 | 1 | 1 | off | 0 | **opaque lit: terrain, default models** (WRAP) |
| 1 | 1 | 1 | 1 | SRCALPHA/INVSRCALPHA | 1 | **water, fading actors, alpha-texture objects** |
| 2 | 0 | 0 | 0 | off | 0 | overlay, no depth |
| 3 | 0 | 0 | 0 | SRCALPHA/INVSRCALPHA | 0 | UI-style blend (CLAMP) |
| 4 | 0 | 0 | 0 | SRCALPHA/ONE | 0 | additive glow (CLAMP) |
| 5 | 0 | 1 | 1 | off | 0 | unlit opaque |
| 6 / 7 | 0 | 1 | 1 | SRCALPHA/INVSRCALPHA / SRCALPHA/ONE | 1 | unlit blended / additive |
| 8 / 9 | 0 | 1 | 1 | off / SRCALPHA/INVSRCALPHA | 0 / 1 | dot3 bump, STENCILENABLE=0, stages 0..2 WRAP |
| 10 | 1 | 1 | 1 | SRCALPHA/ZERO | unchanged | EMBM water |
| 0xB | 0 | 0 | 0 | SRCALPHA/ONE | 1 | |
| 0xC | 0 | 1 | 0 | SRCALPHA/INVSRCALPHA | 0 | transparent, no Z write |
| 0xD | 0 | 1 | 0 | ZERO/ONE if `device+0x70 & 0x80 == 0`, else unchanged | 0 | **shadow-volume model draw** (colour untouched) |
| 0xE | 0 | 0 | 0 | SRCALPHA/INVSRCALPHA | 0 | **full-screen shadow quad** |
| 0xF | 1 | 1 | 1 | **SRCCOLOR/ZERO** | 0 | colour modulate (needs flag 0x20) |
| 0x10 | 1 | 0 | 0 | SRCALPHA/INVSRCALPHA | 1 | |
| 0x11 | 0 | 0 | 0 | SRCALPHA/ONE | 1 | |
| 0x12 / 0x14 | 1 | 1 | 1 | off | 0 | LOCALVIEWER=1, SPECULARENABLE=1 (**specular models**) |
| 0x13 | 0 | 1 | 0 | SRCALPHA/INVSRCALPHA | 1 | |
| `0x1000N` | 0 | 1 | 0 | custom: SRC = map[N&0xF], DEST = map[(N>>4)&0xF] | 0 | D3DBLEND numbers (table `0xA17EE4`, index 0 -> ZERO) |

**Alpha test** is always `ALPHAFUNC >=` with ALPHAREF **0x80**, or **4** when flags bit `0x100` is set; there are no other alpha-test constants.

**Flags (`+0x20`):** bits 0-3 cull (0 CW, 1 CCW, 2 NONE; 0 and 1 swap when the mirror flag `+0x30F` is set during reflection render-to-texture); bits 4-7 **ZBIAS** 0..3; bits 8-11 ALPHAREF selector (0 -> 0x80, 1 -> 4). Seen: `0x10` (shadow quad), `0x11` (volume back faces), `0x100` (water, dying actors), low nibble 2 for two-sided objects.

**Combine modes (`+0x34`)** (stage ops; TEX/DIFF/CUR/SPEC/TFAC = texture/diffuse/current/specular/tfactor):
| Mode | Setup | Use |
|------|-------|-----|
| 0 | st0 colour+alpha SEL2(DIFF); st1 off | untextured |
| 1 | st0 colour MOD(TEX,DIFF), alpha SEL1(TEX); st1 off | **default single texture** |
| 2,3,4 | st0 as 1; st i>=1 colour BLENDTEXTUREALPHA(TEX,CUR), alpha ADDSMOOTH | N-layer alpha-mask blend (grass) |
| 5 / 6 / 7 / 8 | lightmap-style MOD / alpha from 2nd tex / MOD2X then MOD4X overbright / BLENDDIFFUSEALPHA | |
| **9** | st0 DOT3(TEX,SPEC) -> TEMP, TFACTOR 0x80808080; st1 LERP(TEMP,TFAC,DIFF); st2 MOD(CUR,TEX) | **dot3 normal-map characters** (RS 8/9) |
| 10 | st0 MOD; st1 BUMPENVMAPLUMINANCE; st2 MOD with CAMERASPACEREFLECTIONVECTOR, TTFLAGS COUNT3 | EMBM |
| 0xB | st0 MOD(TEX,DIFF); st1 alpha ADDSIGNED(TEX\|COMPLEMENT,CUR); SRCALPHA/ONE | env-map water fallback / old HW |
| 0xC | st1 MOD(TEX,CUR) with CAMERASPACENORMAL, COUNT3, LOCALVIEWER=1 | **sphere env map** (water level 1) |
| 0xD-0x11 | blend / ADD(TFAC,TEX) flash tint (0xE) / specular add (0xF, 0x10) / 3-stage (0x11) | misc effects |
| **0x12** | st0 MOD(TEX,DIFF); st1 MOD(CUR,TEX), ADDRESS CLAMP | **terrain, 2 textures** |
| **0x13** | st0 SEL1(TEX); st1 BLENDDIFFUSEALPHA(TEX,CUR); st2 texcoord set 1, MOD(TEX,CUR), CLAMP; st3 MOD(CUR,DIFF) | **terrain, 3 textures** |
| `0x1xxxx`, `0x2xxxx` | st0 only, colour op by `&0xF` (or `&3`), alpha op by `(&0xF0)>>4` (or `&0x30`) | simple data-coded ops |
| `0x01xxxxxx` | **texture effect** (low 16 bits id, bits 16-23 variant), see below | water, animated textures |
| `0x02xxxxxx` | projective multi-layer (st0 SEL1 clamp BORDER, CAMERASPACEPOSITION; st1..N-1 MOD/ADD) | blob / projected textures |

Known values written by code: **`0x20011`** (shadow quad), **`0x20010`** (fading dying actors and real-time water reflection plane, flags |= 0x100, `+0x40`=2), **`0x20022`** (minimap markers), **`0x20000`** (alpha-texture objects: RS 1, `+0x40`=2).

**Filter modes (`+0x3C`)**; T = LINEAR if config byte `0xA5804E != 0` else POINT: filter 0 = LINEAR/LINEAR, MIP T on every stage; filter 1 = stage 0 all POINT, others LINEAR + MIP T; filter 2 = stage 1 MIP NONE, others LINEAR + MIP T. Shipped terrain uses filter 0.

**Per-pass assignment (shipped data and loaders):**
| Pass / plane | RS | Combine | Flags |
|--------------|----|---------|-------|
| Terrain sector | 0 | 0x13 / 0x12 | 0 |
| Static meshes, default models | 0 | 1 (or file value) | 0 |
| Alpha-textured models (leaves, fences, banners) | 1 | 0x20000 | `+0x40`=2 |
| Actors with normal map (HW dot3) | 8 / 9 | 9 | |
| Specular actors (tag 2: C != -1 -> power 50.0, RS 0x14; E != 0 -> two-sided) | 0x14 | 1 | |
| Dying / fading actors (`0x5AB6E0`) | 1 or 9 | 0x20010 | \|= 0x100 |
| Water static / env (level 1) / reflection (level 2) | 1 | `0x01000000\|id` / 0xC / 0x20010 | 0x100 |
| Shadow volumes (#V and dynamic #S) | 0xD | 1 | cull 2/3 (flags 0x10 / 0x11) |
| Shadow quad | 0xE | 0x20011 | 0x10 |
| Minimap markers | 0 | 0x20022 | |
Model loader (`0x5DC420` family): tag 1 (A, B): A != -1 -> `+0x40`=2, RS 1, combine `0x20000`; B != -1 (normal map) -> with dot3 HW (`DAT_00A52627`) RS 8, combine 9 (RS 9 if A != -1), else with bump HW (`0xA5262F`) RS 10, combine 0xB. Water (`0x4F5210`): RS 1, `+0x40`=2, flags 0x100; combine `0x01000000|effectId` normally, level 1 -> 0xC, level 2 -> 0x20010 with the 1024x1024 target, bump water -> EMBM texture-effect path. Particles, billboards, sky, lens flares and UI have no setter calls outside the creating code: they are ordinary planes whose material words are written by their creators. **Resolved in wave 2: §6b.**

## 6b. Per-pass render states (Ghidra h7, resolves Q5.7/Q5.8) [C] unless tagged
**Key structural answer:** there is no separate particle / sky / UI / flare pipeline. Each is a `plane` (`FUN_005cbaf0`) with a 0x54-byte material whose words `+0x38` RS, `+0x34` combine, `+0x3C` filter, `+0x20` flags and `+0x40` pass key are written by the **creating code** and drawn by the generic applier (§6a). Direct `SetRenderState` calls outside `sysen` exist only for fog (`0x5C0460`), ambient (RS 139, `0x5C6110/0x5C6250`), stencil/shadow (`0x5EE1D0 0x5F0F80 0x5F1CC0 0x5EF430 0x5F3340 0x5EBAC0`), planar reflection setup (`0x5D6050`, `0x5D8650`), clip planes (`0x617AF0`, RS 152) and debug fill mode (`0x52F930`, RS 8).

**Pass key = `material+0x40`.** `FUN_005d0570` skips a material unless `mat+0x40 == pass` (`FUN_00600B30` is plain equality). **Pass 1 = opaque, pass 2 = transparent.** The scene driver (`FUN_005EBAC0`) runs pass 1 (sky, clouds, sectors front-to-back, actors, billboards, shadow), then pass 2: actors/emitters per light group sorted **farthest first** (`FUN_005F0780` on `obj+0xA8`), then sectors back-to-front.

**Summary of per-pass materials** (RS / combine / flags / `+0x40`; RS and combine numbers as §6a):
| Pass | RS | Combine | Flags | Key | Notes |
|---|---|---|---|---|---|
| Sky mesh (shader HW) | 2 | 0x10 | 0 | 1 | centred on the camera, Z-less; fallback sky box of 6 faces (`SKY11..16`, half-size 500, RS 2, combine 1) or cube `SKY1` |
| Cloud layers 1/2 | 0x10 | `0x01000000\|CLOUD_LAYER1/2` | 0x100 | 2 | 42×42 grids, spacing 50, z +20 / +50, radial alpha fade; drawn right after the sky, only with the shader sky |
| Sun / moon billboard | 4 | 0x20002 | 0 | 1 | 100×100 at camera + sunDir×1500 |
| Lens flare (2D) | 4 | 0x10033 | 0 | 1 | filter idx 1 -> LINEAR |
| **Particle quads / model emitters** | `0x10000 \| SRC \| DST<<4` | `0x20000` | `&= 0xFFFFF0FF` | 2 | Z test on, **Z write off**, light off |
| Slash trail | 7 | 1 | `0x102` | 2 | cull none, ALPHAREF 4 |
| Order markers | 3 | 0x20021 | 0 | 2 | |
| Glow decals | 0xB | 1 | 0x100 | 2 | |
| Lightning flash | 0x11 | 1 | 0 | 2 | |
| Health bars | 6 | 0x20000 | frame `0x10` (ZBIAS 1) | **1** | 16×2 camera-facing billboard |
| 2D UI image (`en2d`) | caller-supplied, 3 for default/edge | `0x10000 \| A[ci] \| B[ai]` (default 0x10002) | 0 | 2 | filter id 0 -> POINT; RS 3 = no light/Z, SRCALPHA/INVSRCALPHA, CLAMP |
| 2D text glyph quads | 6 | 0x20000 / 0x20001 | 0 / 0x100 | 1 | |
| Cursor | 3 | 0x10002 | 0 | 2 | software quad in the interface scene |
Tables for `en2d`: colour op `A@0xA1977C = [2,1,0,3,4]` and alpha op `B@0xA19790 = [0x20,0x10,0,0x30,0x40]` (SEL1(TEX), SEL2(DIFF), MOD, MOD2X, MOD4X), filter `C@0xA197A4 = [1,0,0,0,0,0,0]`. Mission UI is drawn after the 3D scene with Z off and no colour clear. The full per-row table with creators and sizes is `docs/ghidra/h7-render-passes.md` §2; the state table the Go code implements is §5.1 there.

**Particle blend pairs** (`script\pscript\*.txt`, 266 files; `SourceBlending`/`DestBlending` are D3DBLEND numbers): **5/2** (SRCALPHA/ONE, additive) in 191 files, **5/6** (SRCALPHA/INVSRCALPHA) in 53, **5/7** (SRCALPHA/DESTALPHA) in 22; RS values `0x10025`, `0x10065`, `0x10075`. `ColorOp`/`AlphaOp` keys occur in no file, so combine is always `0x20000` (colour and alpha MOD(TEX,DIFF)). `FollowCamera` = 0 in 127 sequences, 1 in 404, 2 in 19, 3 in 17 (orientation decode is open).

**Frame setup** (`FUN_00614760`, per frame): SetTransform VIEW/PROJECTION and viewport (`MinZ 0, MaxZ 1`), then `Clear(flags, colour, z = 1.0, stencil = 0)` with flags TARGET if `view+0xCE`, ZBUFFER if `view+0xCF`, STENCIL when the depth format has stencil bits. **Clear colour = the current fog colour**; the mission view clears the colour buffer only on vertex-shader hardware (`DAT_00A52623`), depth and stencil always. The per-light shadow pass `0x5F0F80` clears the stencil to **1**; the other shadow paths clear it to 0. Mission projection: LH perspective, **near 4.0**, far = `D` (the Draw Distance option, `slider*768 + 1025`, 1025..16385) clamped to `fogEnd + 200`, rewritten when it changes by ≥ 1.0. Menu scenes: near 1.0 / far 8193 (8.0 / 520 or 8.0 / 16392 for two scenes). The 2D scene is orthographic with a 0.5 pixel shift.

**Fog (vertex linear, mode 2 everywhere)** (`FUN_005C0460`): FOGENABLE 1, FOGCOLOR = fog colour, FOGVERTEXMODE LINEAR (NONE while rendering the planar reflection), FOGTABLEMODE NONE, RANGEFOG when `(DAT_00A52494 & 0x10000)` and RS != 0x14. Modes 4/8 (pixel/height fog) exist but are never selected. Per-frame distances (`FUN_005634E0`; `D` = view distance, `F` = stage fog distance, `E` = current fog end, initial 4096): `t = F`, `×0.7` at night (minute > 1080 or ≤ 360) and `×0.7` during rain/snow; `target = min(D − 200, t)`; `E` moves toward `target` by `clamp(frame ms, 20, 50)/1000 × 500` per frame when `|E − target| > 100`; **`fogEnd = E`; `fogStart = (E < 2000) ? max(900 − (2000 − E)×0.5, 1) : 900`, `×0.8` at night and `×0.8` in weather, floor 1**; LOD distance `= E/4`. Initial values: start 900, end 4596, white. The fog colour is derived from the scatter stage (Rayleigh/Mie phase constants 5.968310 and 7.957746); structure confirmed [C], per-term constants [S].

**ZBIAS and RS 0xF.** `D3DRS_ZBIAS` = RS 47, `(flags>>4)&0xF`; the only value used is **1** (shadow-volume faces `0x10/0x11`, the shadow quad, the health-bar frame; direct `SetRenderState(47,1)` at `0x5F1D05`). **GL mapping: `glPolygonOffset(-1,-1)` with `GL_POLYGON_OFFSET_FILL` for ZBIAS 1 (and `-n,-n`) [scale H]**: D3D8 ZBIAS has no slope term and a vendor-specific scale; raise units to −2..−4 only if shadow-volume z-fighting remains, and never apply it to the Z-off shadow quad. **RS 0xF (SRCCOLOR/ZERO) is dead** [S]: no code or data stores RS or combine `0xF` into a material (all 360 stores of the material words enumerated); Go can omit it.

**Lights.** Types 0 ambient (summed into RS AMBIENT 139, never `SetLight`), 1 directional, 2 spot, 3 point; defaults range 10000, falloff 1, attenuation (1,1,0). Fixed-function lights exist only as the non-HW fallback; normal lighting is the vertex-shader path. Light **stages**: snap at mission load (`0x4A5630`) and linear blend over `Duration` per frame at runtime (`0x4A7F70`), §5.

**Q5.8 answers:** `material+0x40` = pass key (above); `_DAT_009CFB6C` = **2000.0** (fog-distance threshold and the `#V` static-shadow cutoff); the "geforce3" string site `0x45B240` forces bump water off when the adapter contains "geforce3" and reflection level is 2, and downgrades shadows to 1 below 4 stencil bits; plane-flag bits for the shader permutation: `0x01` dot3, `0x40` sky/cloud plane (+`0x100`), `0x80` fading/glow (+`0x104`), fog mode bit when `view+0x5C`, `0x20` planar reflection [S].
**Still open:** fog colour per-term constants, particle quad orientation (`FollowCamera`, `SelfRotation`), full-screen fade quad [H: RS 3 coloured 2D quad], per-widget RS of the ~80 `0x633500` call sites (default RS 3), selection model materials (`model\select*.SMO`).

**Texture-effect table `Resource\texteff.res`** [C]: this is the **texture**-effect table (earlier docs called it "text effects"). Loaded by `0x4DEAE0`/`0x4DEB70`, parsed by `0x4DF9F0`. Text resource: name table, then records of **0xD51 bytes**: `Version`, `NumMaterial`, `ModelName`, per `MaterialID` (effect variant; animated variants differ in UV shift): `NumLayers`, `AlphaValue`, `AlphaValuePerSecond`, `AlphaArg1/2`, `AlphaOp`, `ColorArg1/2`, `ColorOp` (D3D op/arg names parsed verbatim), per layer `LayerNumFrames`, `LayerSecondsPerFrame`, `LayerNumTexture`, `LayerTextureName`, `UShiftPerSecond`, `UWrap`, `VShiftPerSecond`, `VWrap`, `IsBump`, `IsCubeMap`, `IsReflective`, `InitialUShift/VShift`, `InitialUScale/VScale`, `TextureCoordinate` (NORMAL or sphere/cameraspace), bump matrix/lscale/loffset. Effect names: BIGRED, F_MODEL, N_WATER, MEDIUMBLUE/YELLOW/RED, SMALLRED, BE_WATERRIVER(R), BE_WATERCAUST, CLOUD_LAYER1/2, WATERFALL01, WATERFALL_MOD, RIVER_SECTOR1..4(A/B), ICE, SP_CLIFF. Combine `0x01000000|id` applies it to up to 4 stages (TTFLAGS 3 env/projective, 0x103 cube map, 2x2 UV matrix at `0xA18A78` animated by time). UV scroll: `shift = initial + t * ShiftPerSecond`.

**Go status (`internal/rendering/material.go`, `scene.go`; `internal/engine`):** implemented: `Material{RS, Combine, Filter, Flags}` mirroring `+0x38/+0x34/+0x3C/+0x20`, `DecodeRS`, alpha ref (0x80 / 4), cull and ZBIAS bit decode, `StageFilter`, `ClassifyCombine`/`SimpleCombine`, model-tag materials, fade/water/terrain/shadow/minimap material builders, `#S/#V/#2..#5/_P/!x_H/_M` name probing, z-pass stencil shadow constants. Still deviating or open: the **30 Hz** default sim (original 500 Hz variable step); **Wave-2 Go status:** `internal/rendering/passes.go` has the builders for every §6b row (`ParticleMaterial/Additive/Alpha/DestAlpha` = `0x10025/0x10065/0x10075` with `CustomRS`, `CloudMaterial`, `SkyMaterial`, `SunMoonMaterial`, `LensFlareMaterial`, `SlashTrailMaterial`, `MarkerMaterial`, `GlowMaterial`, `LightningFlashMaterial`, `HealthBarMaterial`, `UIImageMaterial/UIDefaultMaterial/UITextMaterial`, `CursorMaterial`), `Material.Layer` = pass key with `InPass`, `PolygonOffsetForZBias` / `StateCache.SetPolygonOffset` / `SetZBias` (ZBIAS n -> `glPolygonOffset(-n,-n)`, wired to the shadow-volume draws in `scene.go`; `platform.RenderDevice.SetPolygonOffset` exists in the GL and null devices), clear constants (`ClearDepth 1`, `ClearStencil 0`, `ShadowLightClearStencil 1`), `ViewDistanceOption`, `MissionNearPlane 4`, `FogFarMargin 200` and `FogDistance.Update` (the `FUN_005634E0` state machine). `LightController.Evaluate` blends linearly over `Duration`, `EvaluateSnap` is the load-time path. Tests: `material_test.go` (`TestPassMaterialTables`, `TestFogDistance`, `TestShadowZBiasAndClear`). Still deviating or open: the **30 Hz** default sim (original 500 Hz variable step); **RS `0xF`** is omitted as dead (the `GLBlendFactor` SRCCOLOR approximation is unreachable for shipped content); the full **combine tables are not wired** to shaders (only terrain/simple cases; dot3/EMBM/`0x01xxxxxx`/`0x02xxxxxx` and `texteff.res` driving is not applied); fog colour from the scatter stage is not derived term by term, and the §6b pass keys are not yet used to order draws in `Scene`.

## 7. Shadows, clipping, special passes
- **Stencil shadow volumes: z-pass method** [C] (Q5.3; `0x5EE1D0`, per caster `0x5F1CC0`).
  1. Stencil on, ref 1, full masks, colour writes off (when the caps allow).
  2. Per caster, the volume is drawn twice with a z-bias of 1: **front faces (cull CW) with stencil-pass = increment-saturate**, then **back faces (cull CCW) with decrement-saturate**.
  3. Colour writes back on, then a **full-screen quad with alpha 0x80 (50%)** is drawn where the stencil count exceeds the reference, with REPLACE ops resetting the stencil.
  
  Exact states [C, g7 §7]: `STENCILENABLE=1, FUNC=ALWAYS, FAIL=ZFAIL=KEEP, REF=1, MASK=WRITEMASK=0xFFFFFFFF, COLORWRITEENABLE=0` (only if caps flag 0x80; restored to 0xF), `ZBIAS=1`. Volume: CULL CW + STENCILPASS INCRSAT(4), then CULL CCW + DECRSAT(5), final CULLMODE CW; Z func toggles GREATER/LESSEQUAL for volumes that cross the near plane. Quad: `STENCILREF=<shadow ref>, FUNC=LESS` (ref < stencil), PASS/FAIL/ZFAIL = REPLACE, then stencil off; RS `0xE`, combine `0x20011`, flags `0x10`, 4 vertices with diffuse alpha `0x80`.

  The shadow tint is derived from a light-colour magnitude (square root of the summed squared bytes) [S]. Go: the same z-pass algorithm, or a shadow-map option behind a rules switch.
- **`#S` / `#V` are shadow-volume meshes, not LOD/RTS variants** [C, Ghidra g7 Q3.12]: `<name>#S.AM1/.AM3` is the animated silhouette mesh for dynamic volumes (model `+0xEC`), `<name>#V.SMO` the static fallback volume (`+0xF0`, exactly 1 material, RS `0xD`, combine 1). Per caster (`0x5F1CC0`): shadow level 3 = every near-enough caster uses `#S`; level 2 = only the hero unit (type 0xB, `DAT_00A5B9E8`); beyond 1000 units (or no `#S`) the static `#V` is used if within `_DAT_009CFB6C`; else no shadow. Also needs stencil bits >= 4, `DAT_00A58FA7 == 1`, `DAT_00A5D384 != 0`. `#2..#5` are morph meshes, `_P.AM1` portraits, `!x_H/_M` minimap markers (`_H` when `unit+0x2A5 == 0 && unit+0x2AA != 0`, else `_M`; combine `0x20022`).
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
3. **Lighting data**: load `common.lgt`, `common.sca` and per-map `.day` as-is. **Stage handling:** snap at mission load (`EvaluateSnap`), linear `Duration` blend at runtime (§5; this is the original's behaviour, not an enhancement, so `Rules.SmoothLightStages` no longer gates it). A *further* smoothing beyond `Duration` stays an opt-in enhancement (S13 §3.2).
4. **Shadows**: z-pass stencil shadow volumes (§7). Alternative: shadow maps behind the opt-in rule `Rules.ShadowMaps` (doc 07 §9). Parity screenshots will tell.
5. **Resolution independence**: render 3D at native resolution; lay out UI in a 1024×768 virtual space.
6. **No dependency on** NVLink, D3DX or D3D8: data formats only.

## 10. Open questions (Phase 5)
Q2.13 (FOV default, up-axis sign: RT5.4). Remaining small items of Q5.7 are listed at the end of §6b.

~~Q1.10~~ (save preview: `0x4731E0` renders into the 512×256 target and writes the `.BMP` via `0x473550`), ~~Q1.11~~ (Present gate = wrapper init flag), ~~Q5.1~~ (hard switch), ~~Q5.2~~ (water options, §6), ~~Q5.3~~ (z-pass), ~~Q5.4~~ (render-state/combine/filter tables, §6a), ~~Q5.7/Q5.8~~ (per-pass states, pass key, fog, clears, ZBIAS, RS 0xF; §6b), ~~Q5.5~~ (link lists, §4), ~~Q5.6~~ (bone palette: c17 + 3b, chunks of 24; S05 §3b).
