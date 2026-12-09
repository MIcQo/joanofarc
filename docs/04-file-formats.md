# 04 — File Formats (Phase 3)

> Status: **Phase 3 + 3B, pending review.** Phase 3B closed the high-impact binary formats (`.AM2` key streams, `.PLN`, `.gri`, `.pfd`, `.fin`) and added semantic invariants to the spikes. Confidence tags: **[C]** confirmed · **[S]** strong inference · **[H]** hypothesis · **[?]** unknown.
> **"Validated"** means a Go parser spike in `src/tools/spikes/` walked *every* instance of the format in the reference install, with the invariants listed (00-plan §3.1). Results: `src/tools/spikes/README.md`.
> Deep dives: S04 (containers, tables, text, VFS, encodings), S05 (meshes/animation), S07 (level files), S10 (audio banks), S12 (saves/config/profile).
> No original data is reproduced beyond short identifiers and structural examples.

## 1. Global conventions **[C]**
- **Byte order:** little-endian everywhere. Integers are 32-bit unless stated. Floats are IEEE-754 32-bit.
- **Structs are packed** (no alignment padding). This was observed both in memory (doc 01 §8.1) and on disk.
- **Strings** in binary files are fixed-width, NUL-padded fields. **A string that fills its field has no terminator** (e.g. the 20-byte mesh texture name `EnglishCamp3Wall01.b`, cut short of `.bmp`).
- **Text files** use CRLF line endings and Windows-1252 (doc 02 §9.2). Identifier keys are ASCII (validated). Display-text fields may contain Windows-1252 characters, e.g. `DEFAULTK.KEY_ACTION` = "Command the Bastard of Orléans".
- **File names** are case-insensitive, with inconsistent extension casing (doc 02 §9.3).

## 2. Index containers

### 2.1 RES13: "set" container **[C] validated**
Used by `Resource\STD.SET` (140 entries), `Resource\INTERFAC.SET` (81) and `Resource\GAMEPLAY.RES` (6).
```
u16 count
struct { char name[9]; u32 offset; } entry[count + 1]   // name ≤ 8 chars + NUL
payload bytes...
```
Invariants: `entry[0].offset == 2 + 13·(count+1)`; offsets are non-decreasing; `entry[count].offset == file size` (a sentinel entry whose name is ignored). Payload *i* spans `[offset_i, offset_{i+1})`. Lookup is by name (code: `ilib\resx`/`reslx`/`gameset`).

### 2.2 RES38: "resource bank" container **[C] validated**
Used by 31 files: `item\item.res`, `item\dropitem.res`, `Resource\dropitem.res` (two different files with the same name), `sellitem.res`, `DynGrass.res`, `XDynGras.res`, `unit\unit.res`, `recruit.res`, `Resource\animscr.res`, `texteff.res`, `WAVE.RES`, `A_WAVE1/2.RES`, `Resource\SnL1_tactic/finish.RES` (voice), `map\scenarioN\scenarioN.res`, `script\unit\unitAI.res`.
```
u32 count
struct { char name[34]; u32 offset; } entry[count + 1]
payload bytes...
```
Same invariants as RES13 (first offset = end of index, sentinel = file size).
Payload kinds observed **[C]**: `VERSION 1.0` property text (items, units, animation scripts), `Version : …` text (text effects), `Create…` stage text (`scenarioN.res`), quoted script text (`unitAI.res`), **RIFF WAVE** (all sound banks).

### 2.3 Empty placeholders
`Resource\anim_am2.res` and `Resource\ANIM_AM3.RES` are 0 bytes in the shipped install **[C]**.

## 3. dBase III tables **[C] validated**
Every RES13 payload in `STD.SET` and `INTERFAC.SET` is a **dBase III `.DBF` file**: version byte `03`, dates 2003-xx-xx, language-driver byte `0x00` or `0x03`. Standalone: `Resource\CURSOR.RES` is also a DBF (fields `HFILENAME C8`, `HHOTSPOT_X N3`, `HHOTSPOT_Y N3`, `HBITMAPPTR C4`; 2 rows).
```
u8  version (3); u8 yy (1900-based); u8 mm; u8 dd
u32 record_count; u16 header_size; u16 record_size; u8 reserved[17]; u8 language_driver (@29); u8 reserved[2]
struct { char name[11]; char type ('C'|'N'); u32 reserved; u8 length; u8 decimals; u8 reserved[14]; } field[] ; 0x0D
record[record_count] { u8 deleted (' ' or '*'); fields concatenated, space-padded }
optional 0x1A end-of-file byte (99 of 221 tables)
```
Validated invariants: `1 + Σ field.length == record_size`; the records fit inside the payload; the tail is empty or a single `0x1A`. **Encoding check [C]:** every column except the six display-text columns (`NAME`, `ADJECTIVE`, `DES`, `DESC`, `KEY_ACTION`, `STRING`) is pure ASCII. That covers 2,590 columns in all 221 tables, including every code, file-name and path column (`DBFNAME`, `WAVE_FILE`, `FILENAME`, `UPPERFILE`, `UPPERNAME`, `SCRIPT`, `SOUND*`, `MODEL_NAME`, `MORPH_NAME`, `CLASS`, `TYPE`, `DATENAME`, …).
Numeric (`N`) fields are right-aligned ASCII decimals; the engine parses them as integers or floats. **Schemas** of the 140 `STD.SET` tables (e.g. per-character action tables, `SOUND`, `MUSIC`, `LEVEL`, `DEFAULTK`, `UPITEM`) are catalogued in S04 §4.

## 4. Text formats

### 4.1 `GAMEPLAY.RES` sections **[C]**
A RES13 container with 6 text payloads (`ECON`, `THROWI`, `UNIT`, `CHARMOVE`, `WEATHER`, `GAME`). Each holds lines of the form:
```
{SECTION}                  ; a group name, may repeat inside one payload (e.g. {CRITICAL}, {R_ATT})
[KEY]value   // comment    ; KEY ≤ 8 chars; value = int or float; trailing // comment ignored
// whole-line comment
```
The comments often quote a **different, older default**. The value is authoritative (doc 03 header).

### 4.2 `Create…{}` block files **[C]** (exporter text; S07)
`.stg`, `.uni`, `.pla`, `.ter`, `.wor`, `.cm`, `.trk`, `.pth`, map-dir `.wav`, `.bm`, and the RES38 payloads of `scenarioN.res`:
```
CreateKind
{
	key:value;          // tab-indented in most files; .pla uses no indentation
	...
	MARKER_END;         // some blocks contain bare markers (ENTRANCE_END; PARKING_END;)
}
```
Kinds seen: `CreateGrid`, `CreateSceneSector`, `CreateNode`, `CreateUnit`, `CreatePlace`, `CreateTerritory`, `CreateCameraTrackArray`, `CreateCameraTrack`, `CreateCameraAnimatedTrack`, `CreateTrackArray`, `CreatePathLineList`, `CreateWaveTrackArray`, `CreateLight`. Values are ints, floats, bare identifiers or free text (Windows-1252). Spelling is preserved verbatim, e.g. `TerritroyAreaX` **[sic]**.

### 4.3 `Key : value` files **[C]**
- **Scenario step** `scenario\scenario_0N.scr`: `code`, `StepNo`, `WorldFileName`, `UnitFileName`, `ScriptFileName`, `DescriptionFileName`, `ObjectiveFileName`, `ObjectiveMapFileName`.
- **Day cycle** `.day`: `StageCount`, `RainProbability`, `RainPercentage`, `SkyMesh`, `CloudTexture1/2`, then repeated `StageName`/`StartTime`/`Duration` (minutes).
- **Lights** `.lgt`: `LightNum`, `StageNum`, then per-light blocks (`IsOn`, `StageName`, …).
- **Item/unit property files** (`.pro` and RES38 payloads of `item.res`/`unit.res`/`recruit.res`/`dropitem.res`/…): first line `VERSION 1.0`, then `Key : value` lines (`ItemClass`, `ItemType`, `ShowArmoryInterface`, `CollisionType`, `Sound`, … see doc 03 §13). 824 loose `.pro` files plus about 530 banked ones (`item.res` 250, `unit.res` 117, `sellitem.res` 47, `recruit.res` 38, `dropitem.res` 37+9, `DynGrass.res` 26+5).
- **Text effects** `texteff.res` payloads: `Version : …` then `Key : value`.
- Separators are a colon, optionally tab- or space-padded.

### 4.4 Anti-portals `.por` **[C]**
`Anti-Portal Number: N`, then N blocks `Anti-Portal { ((x,y,z),(x,y,z),(x,y,z),(x,y,z)) Pos1: … Pos2: … Center: … HDir: rad VDir: rad }`. These are occluder quads in world space (S02/S07).

### 4.5 Particle-system scripts `script\pscript\*.txt` **[C]** (266 files)
```
ParticleSystem " name " 1.00
{  Position = XYZ(..); SourceBlending = n; DestBlending = n;
   EventSequence " name " { Offset, LifeTime=random(a,b), EmitRate, EmitRadius, Gravity, FollowCamera,
      Orientation, SelfRotation, SelfRotAxis, SelfRotSpeed, Has_Rotation, IsSmo, Texture=" tex ",
      TextureNumber, TexturePeriod, RChange, NumParticles, TimeDelay, Loop,
      Initial Velocity/Size/Color, "Fade So At t Color/Size/Velocity = ..." keyframes }  ... }
```
`random(a,b)` appears wherever a scalar or vector component is allowed (bounds keep their order; `random(10,-5)` occurs). Keys with spaces (`Initial Velocity`, `Fade So At 0.30 Size`) are part of the grammar; the exporter writes `//// Color N` comments with each channel's key count (two hand-written files, `AttackSword.txt` and `Snow.txt`, lack them; `watersplash.txt` was edited after export). One `ParticleSystem` per file, 567 event sequences in all. The blend modes are D3D blend enums [S]. Parser: `internal/format/text` (M7); simulation model: `internal/world/particles` [H].

### 4.6 Scenario scripts `.sce` **[C] surface**
A C-like script language (`INT` variables, `init {}`, `if/else`, `exit`, `FUNC("name", …)`, `ACTION(...)`, `DIALOG`, `CAMERA`, `SCRIPT("file")`, `WAIT{…}`, `//` comments). Grammar and VM: **S08** (Phase 4).

### 4.7 Dialogue `*EX.res` and help text **[C]**
Despite the extension these are **plain text**, not containers:
```
[0001N]          ; 4-digit line id + one letter (N seen; meaning [?])
text line(s)     ; Windows-1252
~                ; terminator
```
The line id matches the voice-bank entry names in `Resource\SnL1_*.RES` (`0037`, `0004`, …) [S]. `Resource\help.res` uses `code` / `TITLE` / `text…` / `~` records.

### 4.8 Others
- `Resource\T_BASIC.TXR`, `T_INTERF.TXR`: a text table index, `count`, `count`, then `KEY|length` lines [S].
- `script\scenario\SnL1_obj.obj`: objective prose. `SnL1_map.bm`: `CreateLight{…}` text for the objective-map view [S].
- `map\common.sca`, `special.sca`: atmospheric-scattering presets (text, S02) [S].

## 5. Audio **[C]**
- **All sound effects and speech are RIFF WAVE PCM** (format tag 1) inside RES38 banks. `WAVE.RES` (503 sounds): 22.05 kHz mono 16-bit (234), 11.025 kHz stereo 16-bit (234), 44.1 kHz mono 16-bit (35). `A_WAVE1.RES`: 22.05 kHz mono (10) plus one 11.025 kHz 8-bit. Voice banks `SnL1_tactic/finish.RES`: 11.025 kHz stereo 16-bit.
- The `SOUND` table (505 rows) maps codes to `WAVE_FILE` names, gain, pitch range, min/max distance, roll-off, loop flag and delay window (S10).
- **Music:** 40 `music\*.wma` (ASF container, `30 26 B2 75…` GUID header). **Movies:** `movie\*.wmv` (ASF). Decoding: ADR-002.

## 6. Meshes and animation (S05)

### 6.1 `.SMO`: rigid mesh, version 500 **[C] validated (1,228 files, all exact except 1 stray byte in `grass03.SMO`)**
```
i32 version (=500)            ; loader also handles 0, 50, 100 (none shipped) [C code]
i32 nObjects; i32 nTextures; i32 reserved (=0 in all files)
f32 sphere[4]                 ; bounding sphere centre xyz, radius
object[nObjects]:
  i32 nTri                    ; triangles in the strip
  i32 nVert
  f32 colourA[4], colourB[4], colourC[4], colourD[4]   ; colour blocks stored alpha-first (A,R,G,B) [C]; order ambient/diffuse/specular/emissive [S] (S05 §5)
  f32 sphere[4]               ; per-object bounding sphere
  i32 textureIndex
  if nTri > 0: u16 strip[2 + nTri]   ; D3DPT_TRIANGLESTRIP: nTri is the primitive count = len(indices) − 2,
                                       ; INCLUDING degenerate triangles (skipped when drawing); alternating winding
  vertex[nVert] { f32 normal[3]; f32 position[3]; f32 uv[2]; }      ; 32 bytes [C]: all 843,923 first vec3s are unit length;
                                       ; all strip indices < nVert; all textureIndex in [−1, nTextures)
texture[nTextures]:
  char name[20]               ; may lack a NUL
  i32 size                    ; ≤0 → load by name from texture dirs; >0 → embedded image of `size` bytes (passed to D3DX)
trailer: repeated { i32 tag; payload } until EOF or tag 0:
  tag 1 → 8 bytes per object (two i32, −1 = none: extra texture layers [S])
  tag 2 → 9 bytes per object (two i32 + u8 flag) [?]
  tag 3 → 8 bytes (fixed) [?]
  tag 0 → end marker (present in 45% of .SMO files and 586 of 588 .AM1 files; otherwise the file just ends)
```

### 6.2 `.AM1`: skinned mesh, version 500 **[C] validated (588 files exact)**
Same as `.SMO` except for these differences:
```
header: i32 version(500); i32 nBones; i32 nObjects; i32 nTextures; i32 reserved(0); f32 sphere[4]
object header: three RGBA colour blocks (48 bytes) instead of four, then sphere, textureIndex, strip
vertex[nVert] {
  f32 uv[2]
  i32 nAdj; i32 nInf
  i32 adjacency[nAdj]                     ; skipped by the loader (neighbour list) [S]
  influence[nInf] { i32 bone; f32 weight; f32 position[3]; f32 normal[3]; }   ; bone-space pos/normal per influence
}
```
Influences per vertex across all files: 1 (88%), 2 (11%), up to 7. CPU skinning uses V3D `skin_deform`; GPU skinning `hardware_skin.nvo` (S05/S02).
Validated invariants **[C]**: `reserved == 0`; bone index < `nBones` in all influences; Σ weights = 1 (±0.01) for all 342,088 skinned vertices; strip and texture indices in range; influence normals unit length, **except** 619 exactly-zero normals and **416 normals filled with `0xCDCDCDCD`** (the MSVC debug-heap pattern left by the exporter, in 6 `english_light_infantry*` files). **Loader rule:** treat zero and `0xCDCDCDCD` normals as missing and recompute them from the geometry.

### 6.3 `.AM3`: skeleton **[C] validated (944 files exact)**
```
i32 nBones
bone[nBones] { i32 index (== position); char name[50]; i32 nChildren; i32 child[nChildren]; }
```
3ds Max Biped naming (`Bip01`, `Bip01 Pelvis`, `Bip01 Spine` …). Validated: child indices are always greater than the parent's index (topological order).

### 6.4 `.AM2`: animation clip library **[C] validated (key streams: all 357 files; trailer: 351/357)**
```
i32 nBones; i32 nClips; i32 reserved(0); f32 totalTimeMs
clip[nClips] { char name[50]; f32 flags(=0 so far); f32 startMs; f32 endMs; }   ; clips placed on one timeline with 1000 ms gaps
track[nBones] {                                   ; one per skeleton bone, in .AM3 order [S]
  i32 nKeys
  key[nKeys] { f32 timeMs; f32 m[3][4]; }         ; 52 bytes; row-major 3×4 affine: rows = [r0 r1 r2 | t]
}
optional effect trailer (to EOF):
  (nothing) | i32 0 | i32 1, i32 k, entry[k+1]{ i32 flag; i32 x }, effect[#entries with flag==1]{ i32; char script[50]; i32; u8 }
```
Validated **[C]**: key times never decrease (2,134,315 keys in all files; 2,132,313 outside the six deviant-trailer files) and all values are finite. **Keys are model-space bone transforms** applied to column vectors (p' = R·p + t, t = M[:,3]); no hierarchy composition (S05 §3a, M5). **Keys are general affine transforms, not pure rotations:** 99.2% are orthonormal, 0.46% are uniformly scaled, and 0.35% have non-uniform scale or shear (flags, carts, breaking walls, `Flavy`, `lordscales`). Playback must therefore interpolate full matrices (or decompose into TRS with shear), not just quaternions.
Effect scripts referenced: `weapon_heal.txt`, `exparrowfire.txt`, … (13 distinct, `script\pscript\`). Six files deviate from the trailer grammar (`Joan_AAAA`, `watersplash` carry timed float pairs; `LC_g3_door`, `nd_door`, `paris_watergate`, `bur_heavy_inf_capt#2` are shorter): Q3.3 (trailer only).
Clip names map to the action tables' `UPPERNAME` columns, case-insensitively (`F_IDLE`, `f_run`, `h_engatk`, …) [C, M5]. `LC_g3_door`, `nd_door` and `paris_watergate` also ship a well-formed copy with a lower-case `.am2` extension; the truncated copies are the `.AM2` ones.

### 6.5 Morph, node and texture-animation formats **[?]** (headers only, S05)
| Ext | Files | First fields (observed) | Interpretation |
|-----|-------|-------------------------|----------------|
| `.MDA` | 17 | `1, 121, 48, 59, …` then floats | Morph (vertex) animation data: count, vertices, frames? |
| `.MA` | 15 | `11, f32 366.67, name "english_flag2"[…], 33, 33, …` | Morph-animation clip list |
| `.AMT` | 16 | `3, 0, 1, 0, 0, 16, 0, f32 0.7071…` | Texture/UV animation (matrices) [H] |
| `.NOD` | 46 | `13, (3, 0xE0, 0x66), (5, 0x106, 0x7C), …` | Node/attachment hierarchy for buildings [H] |

## 7. Level binaries (S07)

**Terrain pipeline [C] (stage loader `0x4F2F80`):** for each stage, `MAP\<stage>` + `.PFD`, `.POR`, `.STG` (or the `_STG` entry of `scenarioN.res`), `.GRI`, `.cm`, `.trk` are opened. Terrain comes from **`.GRI`**: the loader builds per-cell records (0x54 bytes) and terrain meshes from it (`0x4F6EB0` → `0x55B720`). **`.PLN` is an optional precompiled cache**, loaded instead only if a flag (`0xA0B6AC`) is set, the `.PLN` exists, **and** it is newer than the `.GRI` (file-time comparison). Only S1 and S3 ship `.PLN` files.

| File | Structure | Conf. |
|------|-----------|-------|
| `.gri` (**terrain grid**; 32 files) | `i32 W, H` (256 or 220), `i32 4`, `i32 nSectors`; `char sectorName[32] × nSectors`; `i32 nTex` (≤15); `nTex × {char tex[32]; char tex2[32]}` (terrain textures in `texture\terrain\`, e.g. `drygrass_L01`, `canyon_L09`; tex2 = same or `none`); then **16 RLE streams, each decoding to exactly (W+1)×(H+1) bytes** (one 8-bit plane per grid vertex). **RLE:** a byte ≠ `0xFF` is a literal; `0xFF n v` repeats `v` `n` times; `0xFF 0x00` ends the stream. **Planes are column-major (index `x·(H+1)+y`). Phase 4B semantics (S07 §2):** height = `int16(p8<<8 | p7)` [C, exact vs `.PLN`]; p0 cell-present/hole flag; p1–3 vertex RGB; p9 scene-sector number; p11/p13 base/second texture index; p4 blend weight [H]; p5/6/12/14/15 unused (Q3.16 resolved). Per-sector colour maps: `texture\terrain\SnL1_scene_sector_N.dds`. | [C] grammar (spike `level`, all 32 exact); [C] height / [S] other planes |
| `.PLN` (terrain cache; 3 files) | Header `i32 flag(1), i32 3, i32 nEntries(256), i32 nLoad(256)`; `(nEntries+1) × {char name[34]; i16 sectorIndex; u32 offset}`, with the last entry a sentinel at EOF. Sector payload: `i32 1; char name[33]; i32 vertexFormat; i32 nMatrices; f32[16]×nMatrices;` then chunks **`PMAT`** (`i32 n; n×{u8[0x54] material; 4 × {i32 layerFlag; if ≠0 char tex[33]}}`), **`PVTX`** (`i32; i32 nVert; nVert × stride`), **`PTRI`** (`i32; i32 nTri; nTri × 3 × u16 indices; nTri × u16 per-triangle attribute`), **`PSTP`** (`i32 flag`; strips if ≠0, never set in the data), **`PEX1`** `i32`, **`PEX2`** `i32`, **`PEND`**. Vertex stride by format: 1→36, 2→60, 3→28, 4→24, 5→72, 6→20, 7→72, 8→40 (all shipped sectors use format 2, 60 B). | [C] (354 sectors exact; tri indices < nVert) |
| `.pfd` (**path-finding data**; 38 files) | `i32 nModels; nModels × {u16 len; char path[len]}` (obstacle models, NUL-padded); `i32 nPoints; nPoints × i32[3]` (integer x, y, z); `i32 nPolys; nPolys × {i32 flag; i32 bbox[6] (minX,minY,minZ,maxX,maxY,maxZ); i32 modelRef; i32 n; i32 pointIndex[n]}` (1-based, counter-clockwise; flag 1 = on a model surface); `i32 nEdges; nEdges × {i32 polyA, sideA, polyB, sideB}` (portals, each stored once, linked both ways); `i32 hasGrid`; if set: `i32 x0, y0, W+1, H+1, cellW, cellH` + `i32[(W+1)×(H+1)]` **row-major terrain heights** (equal to the `.gri` heights in 30 of 31 stages) + `i32 nTiles` + tiles in the same layout (none shipped). Stage files use 64-unit cells (257×257 or 221×221); world files 2-unit cells. Walkability lives here (S07 §3). | [C] grammar (all 38 byte-exact, `internal/format/level`) / [C] semantics (M7, S07 §3) |
| `.map` (per level) | `i32 count`, entries `{u16 64; char name[64]; char type[…]; …}`: minimap/place markers (`fcastle_s1l1`, `fcampS1L1`, `ecampS1L1`) | [S] |
| `SnL1w.map` (world) | 4 bytes, value 0 | [C] |
| `scenarioN.res` | RES38 of stage `Create…` text (one per world node/stage) | [C] |

## 8. Textures **[C]**
| Format | Count | Details |
|--------|-------|---------|
| DDS | 4,346 | DXT1 3,540 (+3 cube maps); DXT3 490; DXT5 192; A8R8G8B8 73; A4R4G4B4 48. Mipmaps in 4,104 files. |
| TGA | 99 | Type 2 (raw) 97, type 10 (RLE) 2, all 32-bit. Mostly `int8x6\item\*` UI icons. |
| BMP | 106 | 8-bit 97 — **all with an embedded greyscale palette** (none equals `pal_std.res`), i.e. 8-bit luminance images (lightmaps/masks [S]); 24-bit 9 (unique building textures). |
- **`#M` mask files** (183): a companion image `name#M.ext` next to `name.ext`. They are **full RGBA images, not binary colour keys** [C]: 117 DXT3 + 5 DXT5 DDS, plus 61 32-bit TGA with multi-level, non-grey pixels. Role: a highlight/selection overlay for UI icons and items [S] (S11).
- Code references `TEXTURE\`, `TEXTUREL\` (low), `TEXTUREH\` (high) and `INT8X6\`. The install contains only `texture\` and `int8x6\` [C], so the L/H sets were not shipped.
- Save previews `SAVE\*.BMP`: 512×256, 24-bit (393,270 bytes) [C].

## 9. UI and system resources
| File | Structure | Conf. |
|------|-----------|-------|
| `font\*.fin` (19) | Raw file (reader `0x624810`): `char name[32]; u16 first(32); u16 last(255); u16 m0, m1, m2, m3` (height-related metrics); `u32` ignored; then `(last−first+1) × u16[7]` glyph records **`{yOffset, x1, y1, x2, y2, width = x2−x1+1, height = y2−y1+1}`** in atlas pixels [C] (Phase 5; all 4,238 glyphs). Fonts without a `.fin` are **grid fonts** registered with explicit cell sizes in `0x4D6FE0` (S11 §7). **No bitmap inside:** glyph images live in a DDS atlas in `int8x6\` (e.g. `dauphin_14_bold.fin` ↔ `int8x6\dauphin_14_bold.dds`). Size = 48 + 14·224 = 3,184 bytes for every file. | [C] grammar (all 19) / [S] glyph fields / [?] atlas binding for the Goudy/Times fonts (Q3.6) |
| `Resource\I_CURSOR.RES` | `u16 0x0404?`, `u16 0`, `u16 w=32`, `u16 h=32`, 8-bit pixels with `0xFF` as transparent [H] | [H] |
| `Resource\pal_std.res` | 8-byte header (`u32 776` = file size, `u32 0xB123`) + 256 × RGB [S] | [S] |
| `Resource\CURSOR.RES` | dBase table (§3) | [C] |

## 10. Configuration, profile and saves (S12)
| File | Mode | Structure | Conf. |
|------|------|-----------|-------|
| `CONFIG.DAT` | raw | **Exactly 2,821 bytes** (`0xB05`). The game checks `GetFileSize == 0xB05` (the Phase 1 "version code" is really this size check) and then reads one packed settings struct. Field map: S12 §4. Key bindings are not stored as raw DirectInput scancodes (S03 §2, M3). | [C] size / [?] fields |
| `SAVE\Player.dat` | raw (no record prefixes) | `profile[0x48]` (contains stale heap pointers), `name[0x20]`, `i32 nChars`, `code[0x20] × nChars`, then per-character records and inventories (S12 §5) | [C] prefix, round-trip validated |
| `SAVE\*.SAV` | record mode | 11 framed header records (`"RSav"`, id, **save time UTC and local FILETIMEs**, 2 bytes, build stamp, in-game time of day (minutes), 128-byte save name, mission number, flag), then 20 body sections each preceded by the framed marker `0x2FACEBEE`, and a final marker. Section owners (all 20 identified), primitive encodings and fixed-section schemas: S12 §3. | [C] container, round-trip validated; only 6 of 20 sections (≈2% of the bytes) are schema-parsed so far |
| `SAVE\*.BMP` | — | Save preview, 512×256×24 | [C] |

## 10a. Rendering data (Phase 5; S02, doc 06) **[C]**
| Format | Grammar | Confidence |
|--------|---------|------------|
| `SHADER\*.pso` (2) | D3D8 pixel-shader bytecode, version token `0xFFFF0100` (ps.1.0), instruction tokens, end `0x0000FFFF`. `clip_am` = tex, texkill, mul, add, mul. `clip_at` adds `mov r0.a, t0` | [C] (spike `render`) |
| `SHADER\*.nvo` (7) | NVIDIA NVLink fragment objects: magic `NVFO`, named fragments `NVFN<name>`, register/constant names (`r_*`, `c_*`), linked at run time by `SHADER\nvlinker.dll`. 47 fragments | [C] names (spike `render`) / internal layout not needed |
| `map\<step>.day` (9) | `Key : value`: `StageCount`, `RainProbability`, `RainPercentage`, [`SnowProbability`, `SnowPercentage`], `SkyMesh`, `CloudTexture1/2`, then `StageCount` × {`StageName`, `StartTime`, `Duration`} (minutes) | [C] (all stage names resolve) |
| `map\common.lgt`, `map\*.lgt` | `LightNum`, `StageNum`, then entries {`IsOn`, `StageName`, `Type` (1 directional / 0 ambient), `Red`, `Green`, `Blue`, `Alpha`, `HDir`, `VDir`} (degrees). Per-map files are empty (`LightNum: 0`) | [C] (18 stages × 2 lights) |
| `map\common.sca` | per `StageName`: `Rayleigh`, `Mie`, `Inscattering`, `G`, `DistanceModifier`, `Red`, `Green`, `Blue`, `DirectionX/Y/Z` | [C] (18 stages) |
| `map\<step>.por` | `Anti-Portal Number: N`, then N × `Anti-Portal { ((x,y,z) × 4 corners) Pos1: … Pos2: … Center: … HDir: rad VDir: rad }` (occluders; angles in **radians**) | [C] grammar / [S] use |
| `map\<step>.cm` | camera tracks (S03 §5) | [C] |

## 10b. Animation hit scripts (Phase 5; S05 §3c) **[C]**
| Format | Grammar |
|--------|---------|
| `Resource\animscr.res` (RES38, 347 entries) | `VERSION 1.0`, `Key : value` lines, `END`: `Code`, `StartTime`, `EndTime` (ms hit window), `Range`, `StartForceTime` (ms), `StartVerticalAngle`, `EndVerticalAngle`, `StartHorizontalAngle`, `EndHorizontalAngle` (degrees, hit cone), `SoundScriptName`, `AttackForce`, `VerticalAttackForce`, `EmitterFlag`, `TerrainEmitterFlag`, then repeated emitter blocks starting at each `EmitterFileName` (`EmitterStartTime`, `EmitterEndTime`, `EmitterMinSeparateDist`, `EmitterX/Y/Z`, `EmitterLockType`, `EmitterWeaponType`). Referenced by action-table `SCRIPT` |

## 11. Status matrix

| Format | Structure | Semantics | Spike |
|--------|-----------|-----------|-------|
| RES13, RES38 | [C] | [C] | ✅ all files |
| DBF (SET, CURSOR) | [C] | per table, S04 §4 | ✅ all tables |
| GAMEPLAY text | [C] | doc 03 / S09 | — (trivial) |
| `Create…` / `Key : value` / `.por` / pscript / `*EX.res` | [C] | S07/S08/S02 | Phase 4 |
| WAV in banks | [C] | S10 | ✅ (format survey) |
| `.SMO`, `.AM1`, `.AM3` | [C] | [C] vertex field order (invariants) · [S] material blocks | ✅ all files + invariants |
| `.AM2` | [C] keys · [S] trailer (351/357) | [C] affine keys | ✅ all files |
| `.MDA/.MA/.AMT/.NOD` | [?] | [?] | Q3.4 (deferred, secondary) |
| `.PLN` (cache), `.gri` (terrain), `.pfd` (navigation) | [C] | [C] height, [S] other planes / [S] `.pfd` records | ✅ all files |
| `.map` (markers) | [S] | [S] | Q3.5 (deferred, secondary) |
| `.fin` | [C] | [S] glyph fields | ✅ all files |
| `I_CURSOR.RES`, `pal_std.res`, `.txr` | [S]/[H] | [?] | Q3.6 (deferred, secondary) |
| `CONFIG.DAT` | [C] size | [?] fields | ✅ size |
| `Player.dat` | [C] prefix | [?] rest | ✅ round-trip |
| `.SAV` | [C] container + 6 sections | [?] 14 sections | ✅ round-trip |
| DDS/TGA/BMP/WMA/WMV | standard | — | survey |
