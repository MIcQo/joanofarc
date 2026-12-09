# g7-render: render states, mesh variants, attachments (Ghidra, joan.exe)

Scope: Q5.4, Q1.5 (render options only), Q3.12, Q2.17 remainder. All findings are from decompiled/disassembled code; D3D8 vtable offsets used: `+0xC8` SetRenderState, `+0xFC` SetTextureStageState, `+0x94` SetTransform, `+0x98` GetTransform, `+0xF4` SetTexture, `+0x130` SetVertexShader, `+0x160` SetPixelShader.

Enum cheat-sheet (D3D8): TOP 1 DISABLE, 2 SELECTARG1, 3 SELECTARG2, 4 MODULATE, 5 MODULATE2X, 6 MODULATE4X, 7 ADD, 8 ADDSIGNED, 11 ADDSMOOTH, 12 BLENDDIFFUSEALPHA, 13 BLENDTEXTUREALPHA, 22 BUMPENVMAP, 23 BUMPENVMAPLUMINANCE, 24 DOTPRODUCT3, 26 LERP. TA: 0 DIFFUSE, 1 CURRENT, 2 TEXTURE, 3 TFACTOR, 4 SPECULAR, 5 TEMP, 0x10 COMPLEMENT. BLEND: 1 ZERO, 2 ONE, 3 SRCCOLOR, 5 SRCALPHA, 6 INVSRCALPHA. CMP: 2 LESS, 4 LESSEQUAL, 5 GREATER, 7 GREATEREQUAL, 8 ALWAYS. STENCILOP: 1 KEEP, 3 REPLACE, 4 INCRSAT, 5 DECRSAT. CULL: 1 NONE, 2 CW, 3 CCW.

---------------------------------------------------------------------------
## Q5.4  Texture-stage setup / render states per plane (RESOLVED, confirmed-by-code)

### 1. Mechanism (a 4-field material and a dirty-flag cache)
`en3d\sysen` keeps pending vs applied copies of 6 state words in the device object; setters only write the pending word and set the dirty flag `+0x163`:

| Material field (0x54-byte record, stride 0x54) | Setter (thunk) | Pending / applied (device) | Applier | Meaning |
|---|---|---|---|---|
| `+0x38` | `0x5F8250` | `+0x14B` / `+0x131` | `0x5F82E0` | **RS mode** (lighting, Z, blend, alpha test, specular, address) |
| `+0x34` | `0x5FA250` | `+0x14F` / `+0x135` | `0x5FA360` | **Combine mode** (texture-stage ops/args) |
| `+0x3C` | `0x5FEC10` | `+0x153` / `+0x139` | `0x5FEC90` | **Filter mode** |
| `+0x20` | `0x6026A0` | `+0x15F` / `+0x145` | `0x602750` | **Flags**: cull, z-bias, alpha ref |
| plane flags (`0x5D5F60 | 0x616FE0`) | `0x602080` | `+0x15B` / `+0x13D` | `0x602120` | extra (bit0 dot3 shader, bit 0x20 env, 0x40, 0x80 2nd light pass, bits 4/8 extra layers) |
| `+0x1C..1F` RGBA bytes x plane colour | `0x5FEB50` | TFACTOR `+0x157` | in `0x5FA360` | TEXTUREFACTOR |

The master apply is `0x6014D0` (after `0x601380` vertex-shader init): if dirty it calls `0x5F82E0`, `0x5FA360`, `0x5FEC90`, `0x602750`, `0x602120`, clears the dirty flag. It also **demotes** modes that the device cannot run: RS 8 -> 0 and RS 9 -> 1 and combine 9 -> 1 unless the dot3 path is available (device caps `+0x207`, vertex kind 5 and extra flag bit0); it clears flag bits that are not valid for the current mode (e.g. 0x20 only valid with RS 0xF; 0x40 only with combine 0xF/0x10). Remaining stages are disabled via a fallback table (device `+0x16F/+0x173` = number of stages for first/second pass); `+0xE4`/`+0xE8` = MaxTextureBlendStages / MaxSimultaneousTextures. A multi-pass fallback exists for devices with fewer stages. **Go (GL) does not need this**; only the final per-mode semantics below.

Device reset defaults (`0x5F8110`, also at lost-device): `CULLMODE=2`(CW), every stage `MAG/MIN/MIPFILTER = LINEAR(2)`, **`ALPHAREF=0x80`, `ALPHAFUNC=7` (GREATEREQUAL)**. Initial material (`0x5D52A0`, used at device creation `0x5F6C00`): combine 1, RS 0, filter 0, flags 0, `+0x40`=1, colour white. `0x5D52A0` default plane material: combine=1, RS=0.

### 2. RS modes (`0x5F82E0`), value of `+0x38`
Columns: LIGHTING, ZENABLE, ZWRITE, blend (SRC/DEST, none = ALPHABLENDENABLE 0), ALPHATEST, extras. LOCALVIEWER/SPECULAR = 0 unless noted. "WRAP/CLAMP" refers to stage 0 (stages 0..2 for modes 8,9) U/V address.

| RS | Light | Z | ZW | Blend | ATest | Addr / notes |
|---|---|---|---|---|---|---|
| 0 | 1 | 1 | 1 | off | 0 | WRAP. **Opaque lit (terrain, default models)** |
| 1 | 1 | 1 | 1 | SRCALPHA/INVSRCALPHA | 1 | WRAP. Alpha-tested + blended, lit (**water, fading actors, alpha-texture objects**) |
| 2 | 0 | 0 | 0 | off | 0 | WRAP (overlay, no depth) |
| 3 | 0 | 0 | 0 | SRCALPHA/INVSRCALPHA | 0 | CLAMP (2D-ish UI blend) |
| 4 | 0 | 0 | 0 | SRCALPHA/ONE | 0 | CLAMP (additive glow) |
| 5 | 0 | 1 | 1 | off | 0 | WRAP (unlit opaque) |
| 6 | 0 | 1 | 1 | SRCALPHA/INVSRCALPHA | 1 | WRAP |
| 7 | 0 | 1 | 1 | SRCALPHA/ONE | 1 | WRAP |
| 8 | 0 | 1 | 1 | off | 0 | STENCILENABLE=0; stages 0,1,2 WRAP (dot3 bump, opaque) |
| 9 | 0 | 1 | 1 | SRCALPHA/INVSRCALPHA | 1 | STENCILENABLE=0; stages 0..2 WRAP (dot3 bump, alpha-tested) |
| 10 | 1 | 1 | 1 | SRCALPHA/ZERO | (unchanged) | stages 0,1 WRAP (EMBM water) |
| 0xB | 0 | 0 | 0 | SRCALPHA/ONE | 1 | WRAP |
| 0xC | 0 | 1 | 0 | SRCALPHA/INVSRCALPHA | 0 | (transparent, no Z write) |
| 0xD | 0 | 1 | 0 | if `device+0x70 & 0x80 == 0`: ZERO/ONE (colour-neutral), else leave blend | 0 | **shadow-volume model draw state** (colour untouched) |
| 0xE | 0 | 0 | 0 | SRCALPHA/INVSRCALPHA | 0 | **full-screen shadow quad** |
| 0xF | 1 | 1 | 1 | SRCCOLOR/ZERO | 0 | WRAP (modulate-by-colour; needs flag 0x20) |
| 0x10 | 1 | 0 | 0 | SRCALPHA/INVSRCALPHA | 1 | WRAP |
| 0x11 | 0 | 0 | 0 | SRCALPHA/ONE | 1 | WRAP |
| 0x12 | 1 | 1 | 1 | off | 0 | **LOCALVIEWER=1, SPECULARENABLE=1** |
| 0x13 | 0 | 1 | 0 | SRCALPHA/INVSRCALPHA | 1 | WRAP |
| 0x14 | 1 | 1 | 1 | off | 0 | LOCALVIEWER=1, SPECULARENABLE=1 (**specular models**) |
| `0x1000N` | 0 | 1 | 0 | ALPHABLEND on; SRC = map[N & 0xF], DEST = map[(N>>4) & 0xF] | 0 | custom blend; map = D3DBLEND numbers with index 0 -> 1 (ZERO), else index = D3DBLEND (table at `0xA17EE4`) |

Alpha test is always `ALPHAFUNC >=` against ALPHAREF 0x80, or 4 if flags bit 0x100 is set.

### 3. Flags `+0x20` (applier `0x602750`)
- bits 0-3 (cull): 0 -> CULL CW(2); 1 -> CCW(3); 2 -> NONE(1). If device mirror flag (`+0x30F`, set by `0x5D8650` render-to-texture / reflection, `0x603140`) is on, 0 and 1 swap.
- bits 4-7: `ZBIAS` = value (0..3).
- bits 8-11: 0 -> ALPHAREF 0x80; 1 -> ALPHAREF 4 (soft alpha, used by fading actors and water).
- Observed values: 0x10 (zbias 1; shadow quad, cull CW), 0x11 (shadow volume back faces), 0x100 (default for water and for dying actors), cull NONE (low nibble 2) for two-sided objects.

### 4. Combine modes (`+0x34`, applier `0x5FA360`): stage ops
`st_n` = texture stage n. Missing ALPHAARG2 defaults not touched (stays DIFFUSE from earlier default).

| Mode | Stage setup | Use |
|---|---|---|
| 0 | st0: COLOR SEL2(DIFF), ALPHA SEL2(DIFF); st1 DISABLE | untextured |
| 1 | `0x5FE920(1)`: st0 COLOR MOD(TEX,DIFF), ALPHA SEL1(TEX); st1 DISABLE (if stages exist) | **default single texture** |
| 2,3,4 | `0x5FE920(min(n, MaxSimultaneousTextures))`: st0 as mode 1; st i>=1: COLOR BLENDTEXTUREALPHA(arg1 TEX, arg2 CUR), ALPHA ADDSMOOTH(TEX,CUR) | N-layer alpha-mask blend (grass etc.) |
| 5 | st0 MOD(TEX,DIFF) alpha SEL1(DIFF); st1 MOD(TEX,CUR) alpha SEL1(DIFF) | lightmap-style |
| 6 | st0 MOD(TEX,DIFF) alpha SEL1(DIFF); st1 COLOR SEL1(CUR), ALPHA MOD(TEX,DIFF) | alpha from 2nd tex |
| 7 | st0 MOD2X(TEX,DIFF) alpha SEL1(DIFF); st1 COLOR MOD4X(TEX,CUR), ALPHA SEL1(CUR) | overbright |
| 8 | st0 MOD(TEX,DIFF) alpha SEL1(DIFF); st1 COLOR BLENDDIFFUSEALPHA(TEX,CUR), ALPHA SEL1(TEX) | |
| **9** | st0 COLOR DOT3(TEX, SPEC) RESULTARG=TEMP; TFACTOR=0x80808080; st1 COLOR LERP(arg0=TEMP, arg1=TFAC, arg2=DIFF), ALPHA SEL1(TEX); st2 COLOR MOD(CUR,TEX) | **dot3 normal-map characters** (RS 8/9) |
| 10 | st0 MOD(TEX,DIFF) alpha SEL1(TEX); st1 COLOR BUMPENVMAPLUMINANCE (matrix identity, LSCALE 1, LOFFSET 0), TEX; st2 COLOR MOD(TEX,CUR), TEXCOORDINDEX=CAMERASPACEREFLECTIONVECTOR, TTFLAGS COUNT3 (projected); transform from view matrix * `0xA17E58` | EMBM |
| 0xB | st0 coord0 MOD(TEX,DIFF) alpha SEL1(TEX); st1 coord1 COLOR SEL2(CUR), ALPHA ADDSIGNED(TEX|COMPLEMENT, CUR); sets ALPHABLEND SRCALPHA/ONE | env-map water fallback / old HW |
| 0xC | st0 coord0 SEL2(DIFF)... (COLOR SEL2 arg2 DIFF, ALPHA SEL1(DIFF)); st1 MOD(TEX,CUR) with TEXCOORDINDEX=CAMERASPACENORMAL (0x10000 flag form) TTFLAGS COUNT3 via transform `0xA17E98`; LOCALVIEWER=1 | sphere env map (**plane flags 0xC**, water reflection level 1) |
| 0xD | st0 MOD(TEX,DIFF) alpha SEL1(TEX); st1 COLOR BLENDTEXTUREALPHA(CUR, TEX), ALPHA SEL1(DIFF) | |
| 0xE | st0 COLOR ADD(TFAC, TEX); TFACTOR = RGB bytes at `0xA17ED8..E0`, A=FF | flash/tint |
| 0xF | st0 COLOR SEL1(TEX), ALPHA SEL1(TEX); st1 COLOR MOD(CUR,SPEC) | |
| 0x10 | st0 COLOR MOD(TEX,SPEC), ALPHA SEL1(TEX); st1 COLOR ADDSMOOTH(CUR,SPEC) | |
| 0x11 | st0 SEL1(TEX) alpha SEL1(TEX); st1 COLOR BLENDDIFFUSEALPHA(TEX,CUR), alpha SEL1(TEX), coord 0; st2 COLOR MOD(CUR,DIFF) alpha SEL1(CUR) | |
| **0x12** | st0 COLOR MOD(TEX,DIFF), ALPHA SEL1(TEX); st1 COLOR MOD(CUR,TEX), ALPHA SEL1(CUR), **ADDRESSU/V = CLAMP** | **terrain with 2 textures (base x vertex light, then sector colour map)** |
| **0x13** | st0 COLOR SEL1(TEX), ALPHA SEL1(TEX); st1 coord 0: COLOR BLENDDIFFUSEALPHA(arg1 TEX, arg2 CUR), ALPHA SEL1(TEX); st2 **texcoord set 1**, COLOR MOD(TEX,CUR), ALPHA SEL1(CUR), **ADDRESSU/V = CLAMP**; st3 COLOR MOD(CUR,DIFF), ALPHA SEL1(CUR) | **terrain with 3 textures** |
| `0x1xxxx` | st0 only (then st1 disabled): colour op by `&0xF`: 0 MOD(TEX,DIFF), 1 SEL2(DIFF), 2 SEL1(TEX), 3 MOD2X, 4 MOD4X; alpha op by `(&0xF0)>>4`: 0 MOD, 1 SEL2, 2 SEL1, 3 MOD2X, 4 MOD4X | |
| `0x2xxxx` | st0 only: colour by `&3`: 0 MOD(TEX,DIFF), 1 SEL2(DIFF), 2 SEL1(TEX); alpha by `&0x30`: 0x00 MOD, 0x10 SEL2(DIFF), 0x20 SEL1(TEX) | see known values below |
| `0x01xxxxxx` | **texture-effect** (data driven, see 6): low 16 bits = effect id, bits 16..23 = effect variant | water, animated textures |
| `0x02xxxxxx` | projective multi-layer: st0 SEL1(TEX) clamp BORDER, TTFLAGS 3 + TEXCOORDINDEX CAMERASPACEPOSITION; st1..N-1 COLOR MOD(TEX,CUR), ALPHA ADD(TEX,CUR)... (N = low byte) | blob / projected shadow textures |

Known combine values written by code: **`0x20011`** (shadow quad: colour = diffuse, alpha = diffuse, RS 0xE, flags 0x10), **`0x20010`** (fading dying actor and real-time reflection water plane: colour MOD, alpha = diffuse alpha, RS 1 or 9, flags |= 0x100, `+0x40`=2), **`0x20022`** (minimap marker models: texture colour and texture alpha, no lighting), **`0x20000`** (alpha-texture objects: MOD colour, MOD alpha, RS 1, `+0x40`=2), 0xB / 10 (EMBM) and 9 (dot3).

### 5. Filter modes (`+0x3C`, applier `0x5FEC90`); T = `DAT_00A5804E != 0 ? LINEAR : POINT` for the mip filter (trilinear option, config byte `0xA5804E`)
| Filter | Stage 0 | Stage 1 | Stages >= 2 (up to MaxSimultaneousTextures) |
|---|---|---|---|
| 0 | MAG/MIN LINEAR, MIP T | same | same |
| 1 | MAG/MIN/MIP **POINT** | LINEAR, MIP T | LINEAR, MIP T |
| 2 | LINEAR, MIP T | LINEAR, **MIP NONE** | LINEAR, MIP T |
Terrain materials in the shipped `.PLN`: filter 0. Combine fallback code also sets MIPFILTER=NONE on stage 0 for mode-0 second pass.

### 6. Values that the real data carries (scanned from the shipped game)
- **Terrain** (`.PLN` PMAT, 1,459 materials in the 3 caches): only **combine 0x13 (808 materials, 3 textures)** and **combine 0x12 (651 materials, 2 textures)**; RS mode 0, filter 0, flags 0, `+0x40`=1. So: 3 textures = base, second texture blended by **vertex diffuse alpha** (BLENDDIFFUSEALPHA), then the sector colour map (UV set 1, clamp), then modulated by vertex diffuse (baked light/shader lighting). 2 textures = base x diffuse, then sector colour map (clamp). RS 0 = opaque, lit, Z write on, no blend, no alpha test, cull from flags (CW). This confirms doc 06 §6 reading (it was "[S]").
- **Models (.AM1/.SMO)**: loader (`0x5DC420` family; `0x5DB710`) sets material fields from the trailer tags (doc 04): default RS 0, combine 1 (single texture MOD, opaque lit). Tag 1 has two ints per object (A, B): **A != -1** ("alpha"/transparent texture) -> `+0x40=2`, **RS 1**, **combine 0x20000** (alpha test + SRCALPHA blend; ALPHAREF 0x80). **B != -1** = normal-map texture: if `DAT_00A52627` (dot3/pixel-shader HW): stage textures [0]=B, [1]=[2]=base, **RS 8, combine 9** (or **RS 9** when A != -1; also `plane +0xF8` dot3 flag set); else if `DAT_00A5262F` (bump/env HW): **RS 10, combine 0xB** with both stages = base texture. Tag 2 has (C, D, byte E) per object: **C != -1 -> material specular power (`+0x10`) = 50.0 and, if RS==0, RS = 0x14** (specular + local viewer); C == -1 -> default specular; **E != 0 -> flags low nibble = 2 (cull NONE, two-sided)**.
- **Fading actors** (`0x5AB6E0`): combine 1 -> 0x20010, RS 9|8 -> 9 else 1, `+0x40`=2, flags |= 0x100 (ALPHAREF 4): alpha comes from diffuse alpha (vertex-shader material alpha ramp).
- **Water** (`0x4F5210`, water.cpp): base material RS **1**, `+0x40`=2, flags |= **0x100**. Combine: normally `0x01000000 | effectId` (texture effect looked up by name; `waterpool` / `Water` / `icelake` / `BE_WATER*`, see texteff.res); option 0xA58055: level 1 -> combine **0xC** (sphere env map, plane flags 0xC); level 2 (reflection) -> combine **0x20010** with the 1024x1024 render-target texture (flags 0x20010 in doc); bump water (0xA58056 nonzero) -> texture-effect path with **EMBM** (bumpenvmap/luminance effect stages, 256x256 V8U8 map generated at load). Cull mirror flag (`0x603140`) is set while rendering the reflection (cull CW<->CCW swapped).
- **Shadow volume model draw**: RS **0xD**, combine **1**, filter 0 (the "#V" model is forced to exactly 1 material: error string "Shadow volume model %1 does not have exactly 1 material"). Colour writes are additionally masked off through `COLORWRITEENABLE=0` (flag 0x80 in caps: `RS 0xA8`).
- **Shadow quad**: RS **0xE**, combine **0x20011**, flags **0x10**, vertices alpha **0x80**, drawn with `STENCILFUNC=LESS (2)`? see 7.

### 7. Stencil shadow state values (confirms doc 06 §7; exact numbers)
`0x5EE1D0` (shadow pass) -> `0x5F0F80` (per light) -> `0x5F1CC0` (per caster):
- `STENCILENABLE=1`, `STENCILFUNC=ALWAYS(8)`, `STENCILFAIL=KEEP(1)`, `STENCILZFAIL=KEEP(1)`, `STENCILREF=1`, `STENCILMASK=0xFFFFFFFF`, `STENCILWRITEMASK=0xFFFFFFFF`, `COLORWRITEENABLE=0` (0xA8, only if caps flag 0x80; restored to 0xF), `ZBIAS=1` (`0x5F1D05`), `CULLMODE`.
- Volume: **CULL CW(2) + STENCILPASS = INCRSAT(4)**, draw; **CULL CCW(3) + STENCILPASS = DECRSAT(5)**, draw; final `CULLMODE=2`. Z func switches between GREATER(5)/LESSEQUAL(4) around the volume (`0x5F195D/85`, non-wrapping variant for volumes inside the near plane / capped).
- Quad: `STENCILREF=<shadow ref>`, `STENCILFUNC=LESS(2)` (i.e. ref < stencil, "stencil count exceeds the reference"), `STENCILPASS/FAIL/ZFAIL = REPLACE(3)` (clears it), then `STENCILENABLE=0`. Quad uses RS 0xE, combine 0x20011, flags 0x10, 4 verts with `diffuse alpha = 0x80` (colour = lit shadow tint).
This matches the Go z-pass description; Go change only needed for exact constants: ALPHA 0x80, ZBIAS 1 (use `glPolygonOffset`), func LESS vs ref (stencil > ref in GL convention reversed: D3D `LESS` compares `ref < stencil`).

### 8. Texture-effect resource `Resource\texteff.res` ("Loading texture_effect_res", `0x4DEAE0`/`0x4DEB70`, parser `0x4DF9F0`) -- **doc 04/06 call it "text effects": it is TEXTURE effects**
Text-resource file: name table then records of **0xD51 bytes**; each record is `Version`, `NumMaterial`, `ModelName`, then per `MaterialID` (1..n = effect variant; animated variants differ only in UV shift): `NumLayers`, `AlphaValue`, `AlphaValuePerSecond`, `AlphaArg1/2`, `AlphaOp`, `ColorArg1/2`, `ColorOp` (D3D names: `disable arg1 arg2 modulate modulate2 modulate4 add addsigned addsigned2 subtract addsmooth blenddiffusealpha blendtexturealpha blendfactoralpha blendtexturealphapm blendcurrentalpha premodulate modulatealpha_addcolor modulatecolor_addalpha modulateinvalpha_addcolor modulateinvcolor_addalpha bumpenvmap bumpenvmapluminance dotproduct3 multiplyadd lerp`; args `current diffuse selectmask specular temp texture tfactor complement alphareplicate`), per layer `LayerNumFrames`, `LayerSecondsPerFrame`, `LayerNumTexture`, `LayerTextureName`, `UShiftPerSecond`, `UWrap`, `VShiftPerSecond`, `VWrap`, `IsBump`, `IsCubeMap`, `IsReflective`, `InitialUShift/VShift`, `InitialUScale/VScale`, `TextureCoordinate` (`NORMAL` | sphere/cameraspace variants), bump matrix/lscale/loffset. Effect names present: BIGRED, F_MODEL, N_WATER, MEDIUMBLUE/YELLOW/RED, SMALLRED, BE_WATERRIVER(R), BE_WATERCAUST, CLOUD_LAYER1/2, WATERFALL01, WATERFALL_MOD, RIVER_SECTOR1..4(A/B), ICE, SP_CLIFF. Combine `0x01000000|id` applies this to up to 4 stages (`TTFLAGS` 3 for env/projective, 0x103 for cube map, 2 with a 2x2 `UShift/VShift/UScale/VScale` texture matrix at `0xA18A78` row-adjusted by the pow() of `DAT_00A500BA` time for animation). **Go:** parse texteff.res (key:value after the index) and drive a per-stage uniform set; UV scroll = `shift = initial + t * ShiftPerSecond`.

### 9. Pass-to-state summary for Go
| Pass / plane | RS | Combine | Flags | Notes |
|---|---|---|---|---|
| Terrain sector (opaque, front to back) | 0 | 0x13 / 0x12 | 0 | 3-/2-texture (see 6) |
| Static sector meshes / walls / roads / default models | 0 | 1 (or file value) | 0 | |
| Alpha-textured models (leaves, fences, banners) | 1 | 0x20000 | `+0x40`=2 | ALPHAREF 0x80, SRCALPHA/INVSRCALPHA |
| Actors with normal map (HW dot3) | 8 / 9 | 9 | | 3 stages, TFACTOR 0x80808080 |
| Actors specular | 0x14 | 1 | | SPECULAR + LOCALVIEWER |
| Dying/fading actors | 1 or 9 | 0x20010 | |= 0x100 | diffuse alpha ramp |
| Water static | 1 | 0x01000000|waterpool id | 0x100 | |
| Water env (level 1) | 1 | 0xC | 0x100 | plane flags 0xC |
| Water reflection (level 2) | 1 | 0x20010 | 0x100 | mirror cull flag during RTT |
| Shadow volumes (#V and dynamic #S) | 0xD | 1 | cull 2/3 | colour write off, stencil INCRSAT/DECRSAT |
| Shadow quad | 0xE | 0x20011 | 0x10 | alpha 0x80, stencil ref compare |
| Minimap models (!x_H/_M) | (0) | 0x20022 | | 2D overlay |
| Particles, billboards, sky, UI | **no direct setter calls outside plane.cpp**; they go through the same material record (RS 3/4/0xB/0x11 style blends); the exact assignment is data/engine-type dependent: **unresolved here** (no caller of the setter thunks outside `plane.cpp`, `scene.cpp`, `sysen`; UI `en2d` has none). |

**GO CHANGE:** in `internal/rendering/state.go` / `scene.go` add a `Material{RS, Combine, Filter, Flags uint32}` mirroring `+0x38/+0x34/+0x3C/+0x20` and a table-driven `ApplyRS()`/`ApplyCombine()` as above; terrain should use combine 0x13/0x12 semantic exactly (base, vertex-alpha-blended 2nd tex, colour map UV1 clamped, x vertex colour). Alpha test = `a >= 0.5` (0x80/255) by default, `a >= 4/255` when flags bit 0x100. Cull default CW in D3D left-handed space (mirror for GL as the repo's handedness mapping decides).

---------------------------------------------------------------------------
## Q1.5 remainder: options that drive render states (partially resolved)
- **`0xA5804E`** (read only in the filter applier `0x5FEC90`): **trilinear / mipmap filtering option**. nonzero -> MIPFILTER LINEAR(2), zero -> POINT(1). (confirmed-by-code).
- **`0xA5804A`**: texture quality (search order; doc 06 §6, already known).
- **`0xA58054` shadow level** also gates shadow quality in `0x5F1CC0`: level **3** = all casters near enough use the dynamic (animated, `#S`) volume; level **2** = only hero unit (type 0xB, own side/player unit `DAT_00A5B9E8`) does; otherwise (or beyond 1000 units) the cheap static `#V` volume is drawn; requires stencil bits >= 4 (`DAT_00A5272B > 3`), `DAT_00A58FA7 == 1`, `DAT_00A5D384 != 0`. Writers: options menu `0x74A700` (so the options UI exists in the 0x74xxxx range, M11), validated at `0x45B240`.
- **`0xA58055` reflection level** read in `0x4F5210`, `0x553AA0` (water), `0x5D0570` (plane render), `0x614760` (view), `0x420EA0`; **`0xA58056` bump water** read in `0x4F5210`, `0x553AA0`. Behaviour per level is in Q5.4 section 6 (water). Still open: the exact "geforce3" string site (not re-derived here).
- `DAT_00A52627`/`DAT_00A5262F`/`DAT_00A52637` = capability bytes (dot3 pixel shader, bump env, env map) selecting the material variants in Q5.4.

---------------------------------------------------------------------------
## Q3.12  Mesh variant suffixes (RESOLVED, confirmed-by-code for roles, usage conditions confirmed)
Filename construction (`0x5C0EF0`, actor model loader; two branches: `param_2 == 0` = rigid `.SMO` path, else skinned `.AM1` path; strings `"#V"`@0x9D95B0, `"#S"`@0x9D95B4, `"#"`@0x9D0BD8):
1. Base mesh: `<name>.AM1` (+ same-named `.AM3` skeleton) or `<name>.SMO`.
2. **`#2` .. `#5` (loop i = 1..4: `name + "#" + (i+1) + ext`)** loaded **only if the file exists**: morph/alternate-pose meshes (same topology), stored in model slots 1..4 (`0x5CFA10`, morph engine `en3d\morph`, used by `0x5AD830`/`0x5B5E40` with a blend time). Shipped: `alencon_armorA#2/#3.AM1` etc.
3. **`#S`**: `<name>#S.AM1/.AM3` (skinned): the **animated silhouette mesh used to build dynamic stencil shadow volumes**: stored in the model object `+0xEC` (`0x5D7310`, getter `0x5D72E0`), consumed by `0x5AD830` ("get current mesh to render": returns `#S` mesh if present, else 0, i.e. no dynamic shadow) in the shadow caster `0x5F1CC0`.
4. **`#V`**: `<name>#V.SMO` (rigid): the **static fallback shadow-volume mesh** stored at `+0xF0` (`0x5D73B0`, getter `0x5D7380`, used only by `0x5F1CC0`). Must have exactly 1 material (error string above); forced to RS 0xD, combine 1. Drawn with the actor matrix, flags 0x10 (cull CW + INCRSAT) then 0x11 (cull CCW + DECRSAT).
   Selection (per caster, `0x5F1CC0`): if `#S` available and the shadow level/distance rules in Q1.5 pass -> dynamic volume from the animated `#S` mesh (silhouette extrusion `0x5E3040`, drawn with ZBIAS 1, cull 2 then 3, INCRSAT then DECRSAT); else if distance <= `_DAT_009CFB6C` and `#V` exists -> static `#V`; else no shadow.
5. **`<name>_P.AM1`** (`0x42F9C0`): portrait/close-up mesh ("_P.AM1" appended to the unit file name): used for hero portraits (and unit dialog/cutscene views), loaded via `0x6FE480`. Shipped: `joan_of_arc_p.am1/.am3`.
6. **`!joan_H/_M`, `!metz_*`, `!alen_*`, `!lahi_*`, `!bast_*` (+`!bast_B` data only), `!flav_*`, `!char_*`, `!rich_*`, `!capt`, `!siege`, `!enemy`, `!outbox` (`model\` dir, `.SMO`)**: **minimap (radar) marker models** drawn by `0x730BE0` / `0x70FBE0` / `0x72E480` (UI range). Name chosen from the unit's name: Joan_of_Arc->`!joan`, Jean_de_Metz->`!metz`, Alencon->`!alen`, LaHire->`!lahi`, Orlean->`!bast`, FLAVY->`!flav`, CHARLIE7->`!char`, arthur_de_richemont->`!rich`; suffix **`_H` when `unit+0x2A5 == 0 && unit+0x2AA != 0`, else `_M`** (`+0x2A5` is the current order id, `+0x2AA` the order target unit; so `_H` = idle with a recorded target; semantics of H/M letters not otherwise named in code). Models are placed at `unit_xy * _DAT_009DF420` with `model Z` snapped via the minimap collision, materials forced to **combine 0x20022**.
**GO CHANGE:** (internal/resources, internal/rendering) add a loader that probes `name#S.AM1`, `name#V.SMO`, `name#2..#5`; use them only for shadows/morphs (not LOD, not RTS view). Minimap markers: implement the `_H/_M` rule above in M11. Update S05 line "#S skinned, #V rigid version [H]" to: `#S` animated shadow-silhouette mesh, `#V` static shadow-volume mesh.

---------------------------------------------------------------------------
## Q2.17 remainder (partially resolved)
- **Attachment bones:** `item.res` `AttachBoneName` is resolved through a **static 10-entry table at `0x9F7488`** (`{u32 id; char name[0x34]}`, stride 0x38, loader `0x5BA570` "Loading bone_name_res"; lookup `0x423220`, `FUN_004A0160` item parser stores `item+0x0A = id`): **1 `bip01 head`, 2 `bip01 R Hand`, 3 `bip01 L Hand`, 4 `bip01 Pelvis`, 5 `cannon`, 6 `box07`, 7 `cylinder01`, 8 `box01`, 9 `box05`, 10 `box07`** (name match is `_stricmp`-style; `Box05/Box01/box04` appear in data: **`box04` has no table entry (id 0, never attached)**). So: weapons right hand = id 2, shield/left-hand weapons = id 3 (SHIELD handled by a separate sub-model; `WEAPON0/00/01/09` strings are script/item ids), head items = 1, pelvis (sheath/quiver) = 4. Siege models attach nodes by the box/cylinder names. (confirmed-by-code)
- **Mount socket:** **unresolved.** No separate rider/mount socket in code: rider and mount have no entry in the bone table and no `Bip01` lookup is tied to horses (`"Bip01"` @ `0x417F67` is the generic skeleton-root name match in animation load). Horses are a unit class (`unit.res` class `HORSE` = 2, `HORSE_ATTACK_A/B`, `HORSE_WD`) and mounted heroes use whole combined meshes (`Joan_Horse.AM1`) with `H_*` actions; script commands `set_unit_ride_horse`/`get_unit_horse_recno` only link unit records (+0x2A5 order id, +0x2AA target) with no transform socket found. Keep treating the rider+horse as one skinned mesh [strong-inference].
- **Layering:** no bone mask exists (confirmed earlier); the only layering is the `UPPERFILE/UPPERNAME` second clip (doc S05) and the morph slots `#2..#5` above (mesh-level, not animation-level).

---------------------------------------------------------------------------
## NEW DISCOVERIES / corrections to docs
1. **`texteff.res` is the TEXTURE-effect table**, not text effects (doc 04 §3 line "Text effects"; doc 06 §6 does not mention it). It drives animated water, rivers, clouds, waterfalls, ice via combine `0x01000000|id` (Q5.4 §8). Record size 0xD51; D3D op names are parsed verbatim.
2. Doc 06 §6 terrain reading is now confirmed: all shipped terrain materials are combine **0x12/0x13**, RS 0.
3. Doc S05 "#S skinned / #V rigid LOD/RTS?" is wrong: `#S`/`#V` are **shadow volumes** (dynamic/static); `#2..#5` are morph meshes; `_P` is portrait; `!x_H/_M` are minimap icons (S11/Q3.5 relevance).
4. Doc 06 §7 "full-screen quad with alpha 0x80": confirmed (alpha 0x80, RS 0xE, combine 0x20011, flags 0x10, STENCILFUNC LESS vs ref, pass REPLACE).
5. `ALPHAFUNC` is GREATEREQUAL with `ALPHAREF` 0x80 (4 for soft: flag 0x100); no other alpha-test constants exist.
6. Shadow quality option byte `0xA58054` has a **distance/hero rule** (level 2 = hero only, 3 = all, >1000 units uses `#V`).
7. Terrain/others rely on MaxSimultaneousTextures (`+0xE8`) with a multi-pass fallback; GL does not need it.
8. Specular models: RS 0x14 and material power 50.0 come from tag 2 (`C != -1`); two-sided from tag 2 byte `E`.

## Open / not resolved
- Per-pass states for particles, billboards, sky box, lens flares, UI (no direct callers outside plane/scene/sysen code; values are carried by material records or `en2d` own path).
- `+0x40` material field meaning (set to 2 for alpha/transparent materials, 1 default); "geforce3" string site; exact distances `_DAT_009CFB6C` for `#V`.
- Mount socket (see above).
