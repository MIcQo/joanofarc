# h7-render-passes: render states for the passes g7 did not cover (Ghidra, joan.exe)

Scope: Q5.7 (particles, billboards, sky, clouds, sun/moon/flares, glows, UI/2D, cursors, health bars, trails), fog, lights, clear/viewport/projection, ZBIAS, RS 0xF, Q5.8.
Method: decompile + disassembly only. D3D8 vtable offsets as in g7 (`+0xC8` SetRenderState, `+0xFC` SetTextureStageState, `+0x90` Clear, `+0x94` SetTransform, `+0xA0` SetViewport, `+0xA8` SetMaterial, `+0xB0` SetLight, `+0xB8` LightEnable, `+0xC0` SetClipPlane). Material words, RS modes, combine modes, filter modes and the 0x54-byte record layout are those of `g7-render.md` Q5.4 (not repeated). Confidence tags: [C] confirmed in code, [S] strong inference, [H] hypothesis.

## 0. Key structural answer (why g7 found "no setters outside plane.cpp")
There is **no separate particle / sky / UI / flare pipeline**. Every one of these is a `plane` (`FUN_005cbaf0(type, ...)`) with a 0x54-byte material record whose words `+0x38` (RS mode), `+0x34` (combine), `+0x3C` (filter), `+0x20` (flags), `+0x40` (pass key) are written **by the creating code**, then drawn by the generic `FUN_005d0570` -> `0x6014D0` applier (g7 section 1). Direct `SetRenderState` calls outside `sysen` exist only for: fog (`0x5C0460`), ambient (`0x5C6110/0x5C6250`, RS 139), stencil/shadow (`0x5EE1D0 0x5F0F80 0x5F1CC0 0x5EF430 0x5F3340 0x5EBAC0`), planar-reflection setup (`0x5D6050`, `0x5D8650`), clip planes (`0x617AF0`, RS 152), debug fill mode (`0x52F930`, RS 8), and a statically linked library at `0x788xxx` (video/UI, not game rendering). So Q5.7 reduces to a table of "who creates which material", below. [C]

### 0.1 `material +0x40` = pass key (Q5.8, resolved) [C]
`FUN_005d0570` skips a material unless `FUN_00600B30(mat+0x40, pass)` is true, and that function is just `a == b`. `pass` is the 3rd argument: **1 = opaque pass, 2 = transparent pass**. Scene driver `FUN_005EBAC0` runs pass 1 (sky, clouds, sectors front-to-back, actors, billboards via `0x68C440`, shadow volume/quad), then pass 2: actors/emitters collected per light group are sorted by **distance to camera, farthest first** (comparator `FUN_005F0780` on `obj+0xA8`; back-to-front) and drawn, then sectors back-to-front. Order of planes inside one object is the material order. Materials with `+0x40==1` draw only in pass 1, `==2` only in pass 2. (So "1 default, 2 alpha" in the old note is exactly this.)

## 1. Frame setup (Q5.7 clear/z/stencil/viewport/projection/fog)

### 1.1 Order (`FUN_00614760`, per frame) [C]
1. `SetTransform(VIEW=2, view+0x1EE)`, `SetTransform(PROJECTION=3, view+0x26E)`, `SetViewport(view+0x2AE)`.
2. If the sky plane's material combine == 0x10 (shader sky) and the **scatter stage** exists: recompute fog colour from the day/lightning stage (1.4).
3. `Clear(0, NULL, flags, color, 1.0f, 0)`: flags = `TARGET(1)` if `view+0xCE` | `ZBUFFER(2)` if `view+0xCF` | `STENCIL(4)` added when `DAT_00A5272B != 0` (stencil bits). **Z clear 1.0, stencil clear 0.** Colour = `D3DCOLOR_ARGB(a,r,g,b)` of the **current fog colour** (`view+0x74`, packed by `0x5E93B0`). View ctor default: both flags 1; mission init (`0x5615C0`, `0x613D30(HWshader?1:0, 1, 0xFF74B7FE)`): **colour buffer cleared only when `DAT_00A52623 != 0` (vertex-shader HW)**, depth+stencil always. So the sky background is the fog/horizon colour.
4. Scene render `FUN_005EBAC0` (passes), then `BeginScene/EndScene` wrap is in the caller; `SetMaterial(identity-ish)` and `SetTransform(WORLD? 0x100 = D3DTS_WORLD)` once.
5. Per-light-group stencil shadows are inside pass 1/2 (g7 section 7). **New detail:** the per-light shadow pass `FUN_005F0F80` clears the stencil to **1** (`Clear(0,0,4,0,0.0f,1)` at `0x5F1637`: stencil=1), while the other two shadow paths (`0x5EF430`, `0x5F3340`) clear it to **0**. (Last Clear argument pushed first: `PUSH 1`/`PUSH 0`.) [C]
6. Planar water reflection RTT (`0x5D6050`): `Clear(flags=4 stencil? no: 0x5D6829 flags 4, stencil 0; 0x5D69CB flags 2 (Z), z=1.0)`; water RTT (`0x4F5210`, `0x553AA0`) clear flags 1 (colour) with fog colour; `0x5D8650` (RTT for models/minimap) clears 7 (all) z=1.0 stencil 0.

### 1.2 Viewport and projection [C]
- Viewport `D3DVIEWPORT8{X=view+0x10, Y=+0x14, Width=+0x20, Height=+0x24, MinZ=0.0, MaxZ=1.0}` (`FUN_006141A0` builds `view+0x2AE`; set via `0x613BF0(x1,y1,x2,y2)`; mission rectangle = `DAT_00A48880..8C`, i.e. the game window rectangle; Width = x2-x1+1).
- View object fields: `+0x44` near, `+0x4C` far (perspective), `+0x50` far (ortho), `+0x28` mode (0 perspective `FUN_007674A4(fovy, w/h, near, far)` = D3DXMatrixPerspectiveFovLH, 1 orthographic `FUN_00767723(w*s, h*s, near, far)` = D3DXMatrixOrthoLH), `+0x30` fov, `+0x31` ortho scale. LH.
- **Mission 3D view** (`FUN_005615C0`): `0x613CA0(near=4.0, far=4096.0, far2=16384.0)`; far is rewritten every frame by `FUN_005634E0` (below) only when it changes by >= 1.0 unit: `0x613CA0(4.0, far, 16384.0)`.
  far = `D` (`D = DAT_00A58050`, the view-distance option, = `slider*768 + 1025`, slider 0..20 => 1025..16385; `0x74A700` / `0x748B10`) clamped to `fogEnd+200` while the "clamp" flag `view+0x5C` is set (set to 1 in `0x5615C0`, also by `0x4404C0`).
- **Menu / interface scenes** (`0x613CA0` pushes `near, far, far2`): `1.0, 8193.0 (0x46000400), 8193.0` (`0x6B9870`, `0x72D380`, `0x738E30`); `1.0, 8097.0 (0x45FD0800), 8097.0` (`0x732580`, `0x7369C0`); `8.0, 520.0 (0x44020000), 520.0` (`0x724E00`); `8.0, 16392.0 (0x46801000), 16392.0` (`0x6C2120`). View ctor default (`0x613730`): near 1.0, far 8193.0, far2 16385.0 (`0x46800200`), mode 0. [C]
- The 2D plane scene (UI quads, vertices at z=0 in pixel units, y flipped by `_DAT_009CF834 = -1.0`, half-pixel shift `0.5` = `_DAT_009CF77C`) uses the orthographic mode of the interface scene. Tolerant Go mapping: ortho (0,W,H,0), z=0, near 1, far 8193.

### 1.3 Fog (`FUN_005C0460`, driven by `FUN_00616B80`) [C]
Mode word `view+0x58` = **2 everywhere** (`0x616A60(2)` in `0x5615C0`, `0x4797A0`, `0x5D6050`, `0x5D8650`, `0x5E45A0`) = D3D fixed-function fog. (Modes 4 = pixel-shader fog texture, 8 = vertex-shader fog `c_fog_constant` + `height fog` params from `0x616A90(0.01, 20.0, 0)` exist but are never selected; they are gated by `FUN_005C09F0`.)
D3D states in mode 2:
| RS | value |
|---|---|
| FOGENABLE (28) | 1 (once; turned off by `0x5C09A0` when a pass wants no fog) |
| FOGCOLOR (34) | fog colour D3DCOLOR (`view+0x74`) |
| FOGVERTEXMODE (140) | `LINEAR (3)`, or `NONE (0)` while rendering the planar reflection (`DAT_00A52569 != 0`) |
| FOGTABLEMODE (35) | `NONE (0)` |
| FOGSTART (36) / FOGEND (37) | floats passed as DWORDs: `view+0x60` / `+0x64`, written by `0x616A00(start,end)` |
| RANGEFOGENABLE (48) | 1 if `(DAT_00A52494 & 0x10000) != 0` and the material RS != 0x14, else 0 |
(The second `(DAT_00A52494 & 1)` branch of the decompile, table fog, is unreachable as decompiled; vertex linear fog is the live path.)
**Per-frame fog distances (`FUN_005634E0`)**, `S=` the mission render object, `D=S[5]` (view distance option), `F=S[7]` (fog distance from the day/scatter stage, `FUN_004A7F70` interpolation target), `E=S[6]` (current fog end, init 4096):
1. `t = F`; `t *= 0.7` if game minute `DAT_00A47BB4 > 1080 || <= 360` (night); `t *= 0.7` if weather type 1 or 2 is active (`FUN_0041BF10(1|2)`).
2. `target = min(D - 200, t)`. Move `E` toward `target` by `step = clamp(DAT_00A500BE (frame ms), 20, 50)/1000 * 500` per frame (only when `|E-target| > 100`).
3. If clamp flag set: `E = min(E, D-200)`-style limit (`E <= far-200`).
4. `fogEnd = E`. `fogStart = (E < 2000.0) ? max(900.0 - (2000.0-E)*0.5, 1.0) : 900.0`; `fogStart *= 0.8` for night, `*= 0.8` for weather; `if fogStart < 1 -> 1`. Then `0x616A00(fogStart, fogEnd)`; `view+0xC8 (LOD distance) = E/4.0`.
Initial values (`0x5615C0`): start 900.0, end 4096+500 = 4596.0, colour white (`FF FF FF FF` as R,G,B,A bytes).
**Fog colour** (`FUN_00614760`, only when the sky plane has combine 0x10 and a scatter stage struct S exists: `DAT_00A47F40` or the "Lightning" stage `DAT_00A47E10+300+(idx-1)*0x18C`): per channel `c = (1-exp(-k_i*(-v_i)))/v_i * stageMul_i * horizon_i` with `k = 1/ _DAT_00A19174`-style constants, assembled from the stage vectors at `S+0x0C/+0x18/+0x24/+0x30` (sun direction), multipliers `S+0x3C/+0x40/+0x44`, and `S+0x48/+0x4C/+0x50/+0x54/+0x58/+0x5C`; the constants `5.968310` (`0x9D9D38`) and `7.957746` (`0x9D9D34`) are the Rayleigh/Mie phase factors (3/(16 pi)*?; 5.968 = 3/(16pi)*100). Result clamped to [0,255], A=255, then `0x616C10` (also stores it as the clear colour). Full re-derivation of the colour formula is [S] (structure confirmed, per-term constants not all decoded); the resulting colour is the clear colour and fog colour. `Q5.1` note below.

### 1.4 Lights (`0x5C58A0` ctor, `0x5C5C30` fill, `0x5C6110` enable, `0x5C6250` disable, `0x5F07F0` per group) [C]
- Light object type `+0`: **0 ambient, 1 directional, 2 spot, 3 point**. Defaults: range 10000.0 (`0x461C4000`), falloff 1.0, attenuation (1.0, 1.0, 0.0), theta = phi = pi/2 (`0x3FC90FDB`), intensity 1.0.
- Fixed-function path (D3DLIGHT8 at `light+0x5E`, 0x68 bytes): Type = 3 (DIRECTIONAL) for ambient/directional, 2 (SPOT) for type 2, 1 (POINT) for type 3; **ambient lights** (type 0) are not sent through SetLight: they are summed (byte add, clamp 255, alpha 255) into **RS AMBIENT (139)**; types 1-3 set Diffuse and Specular = colour*intensity (Ambient = 0), type 0 only sets D3DLIGHT Ambient. Position/direction come from the light's matrix (`+0x92`, `+0x9E`).
- **Slots**: `FUN_005F8030` returns the first free slot index (probing `GetLightEnable`, 0xBC), growing the count (`dev+0x17F`); `SetLight(slot)`+`LightEnable(slot,1)` before a light group, `LightEnable(slot,0)` after (per group, per pass, `FUN_005F07F0`).
- `D3DMATERIAL8` per plane material (`FUN_005D56F0`): Diffuse/Ambient/Specular/Emissive all zero, Power = `material+0x10` (50.0 for tag-2 specular models). The game normally lights in the vertex-shader path (`lighting.nvo`, doc 06 §4); fixed-function lights only exist as the non-HW fallback. View ctor SetMaterial = white diffuse/ambient. [C]
- The day/lightning stage arrays (`FUN_004A7F70`) are **interpolated linearly** when the transition timer (`stage+0x324`, `+0x4B8`) is > 0: each frame values advance by `min(remaining, elapsed)*rate`. **This contradicts the Q5.1 "hard switch" resolution for scripted transitions** (the hard switch may still be what the clock-driven path does); flag for the lightsys owner.

## 2. Per-pass material assignments (who writes `+0x38/+0x34/+0x3C/+0x20/+0x40`)
RS/combine numbers refer to g7 sections 2 and 4. "Z test/Z write/light" = the g7 RS column.

| Pass / object | Creator (address) | RS | Combine | Filter | Flags | `+0x40` | Notes |
|---|---|---|---|---|---|---|---|
| **Sky mesh (shader HW)** | `0x49AE00` (mission setup) loads the level sky `.SMO` (name from level, `DAT_00A48354`) | **2** (no light, no Z test/write, opaque, WRAP) | **0x10** (st0 MOD(TEX,SPEC), alpha SEL1(TEX); st1 ADDSMOOTH(CUR,SPEC)) | 0 | 0 | 1 | plane flag `+0x100`=1 (`0x5D6E20`: sky plane); drawn first in pass 1 centred on the camera (matrix translation = camera position); Z-less, so painter order |
| Sky (no shader, no cube) | `0x49AE00` | 2 | 1 | 0 | 0 | 1 | 6 textures `"SKY1"+'1'..'6'` (string `SKY11` at `0x9D8030`, face digit from 1) via `FUN_005F5240(500.0, firstMat, 0x3F)`: a 6-face box of half-size 500 centred on the camera |
| Sky (cube map HW) | `0x49AE00` | 2 | 1 | 0 | 0 | 1 | cube texture `"SKY1"` (type 2), `FUN_005F51B0(1)` |
| **Cloud layer 1 and 2** | `FUN_00458720` | **0x10** (light on, Z off, ZW off, SRCALPHA/INVSRCALPHA, ATest 1) | `0x01000000 | texture-effect id` (`CLOUD_LAYER1`/`CLOUD_LAYER2`, `FUN_004DFF70`) | 0 | **0x100** (ALPHAREF 4) | **2** | two 42x42 vertex grids (spacing 50, from -1000..1000), layer 1 at z=+20 (`0x41A00000`), layer 2 at z=+50 (`0x42480000`) relative to the camera; per-vertex alpha = `clamp((F - d/1000)*255)` radial fade (`_DAT_009CF5E8` - dist/`_DAT_009D0338`=1000, * 255); plane flag +0x100 (sky). Drawn by `FUN_00459CD0` right after the sky mesh via `0x5D0570(scene, pass 2, 0)`, only when the sky combine is 0x10 (shader path); plane matrix translation = camera position |
| **Sun / moon billboard** | `FUN_004A7980` (moon), `FUN_004A7BA0` (sun) via `FUN_00635260` | **4** (no light, no Z, SRCALPHA/ONE) | **0x20002** (colour MOD(TEX,DIFF), alpha SEL1(TEX)) | 0 | 0 | **1** | 100x100 world units (`0x42C80000`), position = camera + sunDir*1500.0 (`_DAT_009D3778`), mode 0 (camera facing), colour white; drawn only when elevation `+0x170 >= 0`; texture name `moon01` / `sun01a`. The sun additionally spawns the lens-flare chain when `FUN_004D30F0` (line of sight) passes and `FUN_0041BF10(1)` (rain) is false |
| **Lens flare sprites** | `FUN_006628A0` -> `FUN_00633500` -> `FUN_00632A70` (2D) | **4** | **0x10033** (colour idx 3 = MOD2X(TEX,DIFF), alpha idx 3 = MOD2X) | idx1 -> 0 (LINEAR) | 0 | 1 | screen-space 2D sprites from the `LFLARE` interface set (texture `LFlare`, 2D image set), size `sprite+0x1B8`, centred at the projected sun, drawn only if the sprite rectangle intersects the screen; colour/alpha animated per sprite (`FUN_00662CB0`) |
| **Particles (quad emitters)** | `FUN_0067FAF0` (called from `FUN_00675E90`) | **`0x10000 | SRC | DST<<4`** (custom: LIGHT 0, Z test 1, **Z write 0**, ALPHABLEND on, ATest 0, LOCALVIEWER 0, SPECULAR 0) | `emitter+0x12C | 0x20000 | emitter+0x130` = **0x20000** in all shipped data (COLOROP/ALPHAOP never specified; defaults 0): colour MOD(TEX,DIFF), alpha MOD(TEX,DIFF) | 0 | `&= 0xFFFFF0FF` (ALPHAREF idx 0; cull CW) | 2 | transparent pass |
| **Particles (model emitters, `IsSmo=1`)** | `FUN_00681070` (creates actor with the emitter's model) | same custom RS | same `| 0x20000` | 0 | untouched | 2 | all materials of the model are overwritten |
| Particle blend pairs (shipped `script\pscript\*.txt`, 266 files, one pair per system) | `SourceBlending` / `DestBlending` are D3DBLEND numbers | **5/2** (SRCALPHA/ONE additive) in 191 files, **5/6** (SRCALPHA/INVSRCALPHA) in 53, **5/7** (SRCALPHA/DESTALPHA) in 22 | | | | | RS values: `0x10025`, `0x10065`, `0x10075`. `FollowCamera` (per sequence) = 0 in 127, 1 in 404, 2 in 19, 3 in 17 sequences; `Orientation` present everywhere; `ColorOp`/`AlphaOp` keys occur in no file |
| **Weapon slash trail** | `FUN_00687CC0` (texture `SLASH_02` or caller's) | **7** (no light, Z test+write, SRCALPHA/ONE, ATest 1) | 1 | 0 | `|= 0x102` (cull NONE + ALPHAREF 4) | 2 | 2-vertex-strip ribbon |
| **Order/target markers (3D billboards)** | `FUN_0042A050` via `FUN_00635260` | **3** (no light, no Z, SRCALPHA/INVSRCALPHA, WRAP/CLAMP) | **0x20021** (colour SEL2(DIFF), alpha SEL1(TEX)) | 0 | 0 | 2 | 0.9x0.9 (`0x3F666666`) scale |
| **Hit/glow decals (billboards)** | `FUN_00486720` (called by `0x4877E0`; e.g. `glow2dlight` torches) | **0xB** (no light, no Z, SRCALPHA/ONE, ATest 1) | 1 | 0 | `0x100` | 2 | plane flags `0x5D6E80(1)` (`+0x104`), additive glow |
| **Lightning flash billboard** | `FUN_0068BBB0` (`thunder`) | **0x11** (no Z, SRCALPHA/ONE, ATest 1) | 1 | 0 | 0 | 2 | |
| **Health bars (overhead)** | `FUN_00520270`, `FUN_0046BA20` via `FUN_00635260` (texture `LifeBarre`, then `bar_french`/`bar_english`/`bar_workshop`) | **6** (no light, Z test+write, SRCALPHA/INVSRCALPHA, ATest 1) | **0x20000** | 0 | frame material `0x10` (ZBIAS 1); bar material `0x20` (cleared by the applier, only valid with RS 0xF) | **1** | camera-facing billboard (mode 0), size 16x2 (`0x41800000, 0x40000000`) world units |
| **2D UI image (en2d batch, `FUN_00632A70`)** | all `en2d` widgets (`0x633500`, `0x633070`, `0x6332B0`, `0x6338B0`...) | **caller-supplied, `3` for the border/edge helpers and default images**; lens flares 4 | `0x10000 | colourTbl[ci] | alphaTbl[ai]<<4`; defaults seen: `ci=0, ai=2` -> **0x10002** (colour = SEL1(TEX), alpha = MOD(TEX,DIFF)); `ci=0, ai=0` -> 0x10022 (SEL1/SEL1) | `filterTbl[fi]`; **`fi=0` -> filter 1 (POINT mag/min/mip)**, other indices 0 (LINEAR) | 0 | 2 | tables below |
| **2D text glyph quads** | `FUN_006360F0` (`param_12==0` -> `0x20000`; `==1` -> `0x20001`), `FUN_00636FF0` (adds flag `0x100`, ALPHAREF 4) | **6** | **0x20000** (colour MOD(TEX,DIFF), alpha MOD) or **0x20001** (colour = diffuse SEL2, alpha MOD(TEX,DIFF); for alpha-only font bitmaps) | 0 | 0 or 0x100 | 1 | quads at pixel coordinates -0.5/+0.5, y flipped (`*-1.0`) |
| **Mouse cursor** | `FUN_0071BF10` (`CURSOR.RES`, name "Cursor"), `FUN_007069F0` (`test_sm`) | **3** | **0x10002** | default | 0 | 2 | software cursor quad in the interface scene |
| UI 3D models in interfaces | `FUN_00628ED0`, `FUN_00629230` | 3 | `0x10002` (if no 0x1/0x2 family already) or `0x10022` (`FUN_00629230`) | 0 | 0 | 2 | |
| Interface backgrounds / masks | `FUN_006B5E60` (`bg1..bg4_mask`, `border`) | (images through `0x632A70`, RS param) | **0x11** per mask material | | | | UI-specific blend masks |
| Minimap markers `!x_H/_M` | `FUN_00730BE0` | per g7 | **0x20022** | | | | colour+alpha from texture |
| **Grass** (dynamic) | `FUN_00466560` (`dyngrass.cpp`): batches of actor models named by `grass.res` into a type-8 plane merged up to 0x3332 indices; materials are copied (`FUN_005D53E0`) from the model's own materials; `FUN_005AC4B0(0,0,0)` zero tint | model-defined: for alpha-texture blades **RS 1 + combine 0x20000** (g7 tag 1), opaque blades RS 0/combine 1 | | | | 2 (alpha) | no dedicated grass state exists [S] |
| **Selection indicators** (units, RTS) | `FUN_0047DAC0` loads `MODEL\select`, `select2`, `select3`, `select4` | model materials (no overrides found) | | | | | ordinary models |
| **Decals / shadow blobs** | none exist; shadows = stencil volumes + quad only (g7 section 7) [C] | | | | | | |
| **Water edge / foam / splash / ripple** | particle scripts `ripple.txt`, `watersplash`, `snow.txt`, `rain.txt` (`0x68B380/0x68B600/0x68B900`) -> particles row; rivers use texteff `BE_WATERRIVER*`/`RIVER_SECTOR*` (g7 section 8) | | | | | | |
| **Full-screen fades** | (corrected by i35 2.1/2.2: the fade is the dedicated function `0x6E47B0`, a black RS 3 quad; `FADE_IN1/2` are CRITICAL banner timings and `FADE_OUT`/`FADE_DUR` have no reader) no dedicated fade quad found; fades are script-driven (`FADE_IN1/2`, `FADE_OUT`, `FADE_DUR` strings) and use the 2D image path (RS 3 coloured quad) [H] | 3 | | | | | unresolved |

### 2.1 en2d blend tables (data at fixed addresses) [C]
`FUN_00632A70(x1,y1,x2,y2, scene, color, tex, RS, ci, ai, fi, u1,v1,u2,v2, rot)` fills a material copy: `+0x38 = RS` (param_8), `+0x34 = A[ci] | 0x10000 | B[ai]`, `+0x3C = C[fi]`, `+0x40 = 2`, then vertices (pos, diffuse = `color`, uv; `rot` = texture-coordinate rotation 0..3). Tables (dwords):
- `A` at `0xA1977C` (colour op): `[2, 1, 0, 3, 4]` = SEL1(TEX), SEL2(DIFF), MOD(TEX,DIFF), MOD2X, MOD4X.
- `B` at `0xA19790` (alpha op, pre-shifted): `[0x20, 0x10, 0x00, 0x30, 0x40]` = SEL1(TEX), SEL2(DIFF), MOD, MOD2X, MOD4X.
- `C` at `0xA197A4` (filter id): `[1, 0, 0, 0, 0, 0, 0]` (index 0 -> filter 1 = POINT).
- Immediate callers seen: border/edge helper wrappers hard-code RS 3; `FUN_006628A0` (lens flare) passes RS 4, ci 3, ai 3, fi 1; many widget calls pass RS 3, ci 0, ai 2 (or 0), fi 0. RS 3 = LIGHTING 0, Z test 0, Z write 0, SRCALPHA/INVSRCALPHA, ATest 0, **CLAMP** addressing.
- Mission UI is rendered with Z off, UI in the 2D scene after the 3D scene (the interface scene's `Clear` flags are only depth; the colour buffer is not cleared, so UI draws over the 3D frame).

### 2.2 Billboard generic (`FUN_00635260(x,y,z,w,h,textureName,mode,color,...,RS,combine,passKey)`) [C]
Creates a 4-vertex type-4 plane, `+0x70 = 5`, first material = (RS=`param_14`, combine=`param_15`, `+0x40=param_16`); `mode` (`plane+0x1D`) selects orientation in `FUN_00635760`: 0 camera-aligned (copies the camera rotation), 1 and 2 camera yaw only, 3 axis-locked towards the camera around Z. Texture loaded by name at the time of creation. Call sites and their (RS, combine, passKey): sun/moon `(4, 0x20002, 1)`, markers `(3, 0x20021, 2)`, glow decals `(0xB, 1, 2)`, thunder `(0x11, 1, 2)`, health bars `(6, 0x20000, 1)`.

## 3. SRCCOLOR (RS 0xF) usage
RS mode 0xF = LIGHTING 1, Z test 1, Z write 1, **SRCBLEND = SRCCOLOR(3), DESTBLEND = ZERO(1)**, ALPHATEST 0 (g7 section 2). It requires flag `0x20` and pairs with combine `0xF` / `0x10` and flag `0x40`. **No code path stores RS 0xF or combine 0xF into a material**: no immediate store of `0xF` to `+0x38` exists anywhere in the executable (all 360 stores of the material words were enumerated; the only RS immediates are 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 0xA, 0xB, 0xD, 0x10, 0x11, 0x14, `0x1000N`), the shipped `.PLN` materials are RS 0, and no data field feeds the model loader any RS other than 1/8/9/0xA/0x14. Conclusion: **RS 0xF is dead (never used by shipped content)**; `FUN_005C0460`'s `0xF` hits are a different `0xF` (RS 15 = ALPHATESTENABLE and the 0xF colour-write mask). A Go implementation can omit it. Confidence: strong [S] (static enumeration; a computed RS from data could escape it, but no data path was found). The "SRCCOLOR/ZERO" blend does appear in the 2D tables above only as nibble 3 of the particle/custom blend (`SourceBlending=3`), which no shipped script uses.
Note also: combine `0xF/0x10` family as a **combine** value is used as `0x10` by the sky mesh (above); that is the only use.

## 4. ZBIAS and the shadow-volume mechanism
- D3D8 `D3DRS_ZBIAS` = RS 47 (0x2F). Applier (g7 section 3): flags bits 4-7 -> `ZBIAS = (flags>>4)&0xF` (0..3 observed). Direct set `SetRenderState(ZBIAS, 1)` at `0x5F1D05` at the start of each shadow caster (`FUN_005F1CC0`). Users of ZBIAS 1: shadow volume faces (flags `0x10` front/INCRSAT-cull-CW, `0x11` back/DECRSAT-cull-CCW), the full-screen shadow quad (flags 0x10), and the frame material of health bars (flags 0x10). No code uses ZBIAS > 1. [C]
- Effect: DX8 ZBIAS "moves polygons n steps toward the camera" (higher = closer, depth-only offset, no slope term). It is used (a) to stop z-fighting of the volume faces against the receiver geometry they were extruded from (volume faces coplanar with receiving ground are pushed toward the camera and so pass the depth test, keeping the z-pass count consistent), (b) to keep the dark quad / bar frame in front of coplanar surfaces.
- **GL emulation:** `glEnable(GL_POLYGON_OFFSET_FILL); glPolygonOffset(-1.0, -1.0)` for ZBIAS 1 (and `-n,-n` for n; negative = toward the camera). The original has no slope term; use `glPolygonOffset(0, -n)` for an exact "constant bias" match, but a slope term (`-1`) avoids acne at grazing angles and is harmless; with a 24-bit depth buffer one unit is the smallest resolvable step, i.e. `ZBIAS 1 ~ units -1`. The exact hardware scale of D3D8 ZBIAS is vendor specific [H]; if z-fighting remains raise units to -2..-4 but keep it for shadow volumes only (do **not** apply to the shadow quad depth-test-off path: quad has Z test off).
- The volume passes also switch `ZFUNC` between `GREATER(5)` and `LESSEQUAL(4)` (g7 section 7); z-pass (stencil op on depth PASS) is confirmed again: CW faces INCRSAT(4), CCW faces DECRSAT(5), `STENCILFAIL/ZFAIL = KEEP`/`INCRSAT/DECRSAT` as in g7. Color writes masked (`COLORWRITEENABLE` RS 168 = 0, restored 0xF).

## 5. Go spec (state tables to implement)

### 5.1 Pass state tables (apply once per material, GL equivalents)
| Name | RS | Combine | Filter | flags | Depth test | Depth write | Blend | Alpha test | Cull |
|---|---|---|---|---|---|---|---|---|---|
| sky mesh/box | 2 | 0x10 or 1 | 0 | 0 | off | off | off | off | CW |
| cloud layer | 0x10 | texeff(CLOUD_LAYER1/2) | 0 | 0x100 | off | off | SRCALPHA,INVSRCALPHA | a>=4/255 | CW |
| sun/moon | 4 | 0x20002 | 0 | 0 | off | off | SRCALPHA,ONE | off | CW |
| lens flare | 4 | 0x10033 | 0 (LINEAR) | 0 | off | off | SRCALPHA,ONE | off | CW |
| particle (add) | 0x10025 | 0x20000 | 0 | 0 | on LEQUAL | **off** | SRCALPHA,ONE | off | CW |
| particle (alpha) | 0x10065 | 0x20000 | 0 | 0 | on | off | SRCALPHA,INVSRCALPHA | off | CW |
| particle (dest-alpha) | 0x10075 | 0x20000 | 0 | 0 | on | off | SRCALPHA,DESTALPHA | off | CW |
| slash trail | 7 | 1 | 0 | 0x102 | on | on | SRCALPHA,ONE | a>=4/255 | none |
| glow decal | 0xB | 1 | 0 | 0x100 | off | off | SRCALPHA,ONE | a>=4/255 | CW |
| lightning flash | 0x11 | 1 | 0 | 0 | off | off | SRCALPHA,ONE | a>=0.5 | CW |
| marker | 3 | 0x20021 | 0 | 0 | off | off | SRCALPHA,INVSRCALPHA | off | CW |
| health bar | 6 | 0x20000 | 0 | frame 0x10 | on | on | SRCALPHA,INVSRCALPHA | a>=0.5 | CW + ZBIAS1 on frame |
| UI image (default) | 3 | 0x10002 | POINT | 0 | off | off | SRCALPHA,INVSRCALPHA | off | CW |
| UI text | 6 | 0x20000/0x20001 | 0 | 0/0x100 | on (z=0, LEQUAL) | on | SRCALPHA,INVSRCALPHA | a>=0.5 (0.5 -> 4/255 with 0x100) | CW |
| cursor | 3 | 0x10002 | 0 | 0 | off | off | SRCALPHA,INVSRCALPHA | off | CW |
`ZFUNC` is never set outside shadows (default LESSEQUAL). Alpha test: `ALPHAFUNC=GREATEREQUAL`, `ALPHAREF=0x80` (`0x04` when flags bit 0x100). D3D blend enums: 1 ZERO, 2 ONE, 3 SRCCOLOR, 4 INVSRCCOLOR, 5 SRCALPHA, 6 INVSRCALPHA, 7 DESTALPHA. D3DRS numbers used: 7 ZENABLE, 8 FILLMODE, 14 ZWRITE, 15 ALPHATEST, 19/20 SRC/DESTBLEND, 22 CULL, 23 ZFUNC, 24/25 ALPHAREF/FUNC, 27 ALPHABLEND, 28 FOGENABLE, 29 SPECULAR, 34 FOGCOLOR, 35 FOGTABLEMODE, 36/37 FOGSTART/END, 47 ZBIAS, 48 RANGEFOG, 52-59 stencil, 137 LIGHTING, 139 AMBIENT, 140 FOGVERTEXMODE, 142 LOCALVIEWER, 152 CLIPPLANEENABLE, 168 COLORWRITEENABLE.

### 5.2 Frame
```
clear: color = fogColor (only when vertex-shader HW; otherwise skip), depth 1.0, stencil 0   (flags 1|2|4)
mission proj: LH perspective, near 4.0, far = min(viewDistOption(1025+768*slider), fogEnd+200)
menu/UI: ortho, near 1.0 (8.0 for two scenes), far 8193 (see 1.2)
fog (linear vertex fog): start/end per 1.3, colour = scatter horizon colour; fog off for sky/clouds? (planes with +0x100 skip fog) [H]
order: sky -> clouds -> opaque sectors (front-to-back) -> opaque actors -> shadows (per light, stencil clear 1) -> transparent actors/emitters (back-to-front by object distance) -> transparent sectors -> billboards/health bars -> 2D UI
```

## 6. Q5.8 resolved/answered
| Item | Answer |
|---|---|
| `material+0x40` | pass key: 1 opaque pass, 2 transparent pass; comparison in `FUN_00600B30` [C] |
| `_DAT_009CFB6C` | **2000.0** (used here as the fog-distance threshold; same constant used by g7 for the `#V` static-shadow distance cutoff, so `#V` is used up to 2000 units) [C] |
| "geforce3" string site | `FUN_0045B240` (options validation): if the adapter description contains "geforce3" and reflection level (`+0x9D`) == 2, the bump-water option (`+0x9E`) is forced to 0; it also downgrades shadow level 2/3 to 1 when stencil bits < 4 [C] |
| `0x602080` plane-flag bits | argument = `FUN_005D5F60(plane) | FUN_00616FE0(view)`; bit **0x01** = plane+0xF8 (dot3 normal-map), **0x40** = plane+0x100 (set by `0x5D6E20`: sky mesh, cloud layers), **0x80** = plane+0x104 (set by `0x5D6E80`: fading/transparent actors, glow billboards), from the view: `view+0x58` (fog mode=2 -> bit 0x02) when `view+0x5C != 0`, and **0x20** when the scene's `+0xD8` (planar-reflection render) is set. They select vertex-shader fragments (nvlinker permutation) and are not D3D states [S] (semantics of 0x40/0x80: "no fog (sky)" / "additive-blended"; the fog.nvo permutation not decompiled) |
| Planes with flag +0x100 | sky and cloud planes skip the lighting/fog fragments [H] |

## 7. Open / not resolved
- Fog-colour formula per-term constants (scatter), height-fog (modes 4/8, unused with mode 2). **Correction 2026-12-13 (i55 Q5):** height fog is dead (mode word 2 everywhere; the 0x616A90 parameters are only cached for the never selected mode 8). Nothing to port.
- Exact RS argument of the many `0x633500` UI call sites (default RS 3 holds for the edge helpers; per-widget values need an extractor over the ~80 call sites; sampled: RS 3, ci 0, ai 0|2, fi 0).
- Full-screen fade quad and tinted-damage overlays (UI screen) not located; probably `FUN_00632A70` with a solid texture.
- Particle quad orientation (`FollowCamera` 0..3, `SelfRotation`) and the particle vertex layout in `FUN_0067FAF0` not decoded here.
- Selection model materials (`model\select*.SMO`) are file-defined (could be read with `internal/format/mesh`).
- Q5.1 correction candidate: `FUN_004A7F70` interpolates stage arrays (see 1.4).
- Helper tooling used (read-only): `/private/tmp/claude-501/s/253830098305/scratchpad/scripts/gq2.sh gproj7 r:<vtableOff> w:<fieldOff> f:<a>:<b>` (call-site, field-write and function-list scans).
