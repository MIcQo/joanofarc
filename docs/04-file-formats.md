# 04 — File Formats (Phase 3)

> Status: **Phase 3 + 3B, pending review.** Phase 3B closed the high-impact binary formats (`.AM2` key streams, `.PLN`, `.gri`, `.pfd`, `.fin`) and added semantic invariants to the spikes. Confidence tags: **[C]** confirmed · **[S]** strong inference · **[H]** hypothesis · **[?]** unknown.
> **"Validated"** means a Go parser spike in `src/tools/spikes/` walked *every* instance of the format in the reference install, with the invariants listed (00-plan §3.1). Results: `src/tools/spikes/README.md`.
> Deep dives: S04 (containers, tables, text, VFS, encodings), S05 (meshes/animation), S07 (level files), S10 (audio banks), S12 (saves/config/profile).
> No original data is reproduced beyond short identifiers and structural examples.

## 1. Global conventions **[C]**
- **Byte order:** little-endian everywhere. Integers are 32-bit unless stated. Floats are IEEE-754 32-bit.
- **Structs are packed** (no alignment padding). This was observed both in memory (doc 01 §8.1) and on disk.
- **Strings** in binary files are fixed-width, NUL-padded fields. **A string that fills its field has no terminator** (e.g. the 20-byte mesh texture name `EnglishCamp3Wall01.b`, cut short of `.bmp`).
- **Text files** use CRLF line endings and Windows-1252 (doc 02 §9.2). Identifier keys are ASCII (validated). Display-text fields may contain Windows-1252 characters, e.g. `DEFAULTK.KEY_ACTION` = "Command the Bastard of Orléans". **Ghidra g9 [C]:** the 35 `.sce` scripts are Windows-1252 too (146 high bytes: `0xE9` ×116, `0xC9` ×6, `0xE8` ×7, `0xEA` ×5, `0x91/0x92` curly quotes, `0x96` en dash, all inside string literals); the script reader does no code-page conversion, so Go must decode with `charmap.Windows1252`, never as UTF-8. Save-file strings (descriptions, section 4/20 text) are Windows-1252 as well; profile names and character codes are ASCII.
- **File names** are case-insensitive, with inconsistent extension casing (doc 02 §9.3).

## 2. Index containers

### 2.1 RES13: "set" container **[C] validated**
Used by `Resource\STD.SET` (140 entries), `Resource\INTERFAC.SET` (81) and `Resource\GAMEPLAY.RES` (6).
```
u16 count
struct { char name[9]; u32 offset; } entry[count + 1]   // name ≤ 8 chars + NUL
payload bytes...
```
Invariants: `entry[0].offset == 2 + 13·(count+1)`; offsets are non-decreasing; `entry[count].offset == file size` (a sentinel entry whose name is ignored). Payload *i* spans `[offset_i, offset_{i+1})`. Lookup is by name (code: `ilib\resx`/`reslx`/`gameset`). **Lookup is an exact, case-sensitive `strcmp`** [C, Ghidra g9]: binary search over an index sorted at open time (RES13 `0x59CA60`, stride 0xD = 9-byte name + i32 ordinal; RES38 `0x59BE20`, stride 0x26 = 34-byte name + i32 ordinal; the on-disk directory itself is not sorted, 122 inversions in `WAVE.RES`). **Callers pass upper-cased keys** (`_strupr`, `0x7B1800`; `WAVE.RES` names are upper case while `SOUND.WAVE_FILE` is mixed case: 222 of 505 rows differ in case, 0 case-insensitively). Go: `Container.Entry` exact match is faithful; for game-supplied names upper-case the key ASCII-only (or use `EntryFold`), never Unicode folding.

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
`random(a,b)` appears wherever a scalar or vector component is allowed (bounds keep their order; `random(10,-5)` occurs). Keys with spaces (`Initial Velocity`, `Fade So At 0.30 Size`) are part of the grammar; the exporter writes `//// Color N` comments with each channel's key count (two hand-written files, `AttackSword.txt` and `Snow.txt`, lack them; `watersplash.txt` was edited after export). One `ParticleSystem` per file, 567 event sequences in all. The blend modes are D3D blend enums [C, h7]: across the 266 files the pairs are **5/2** (SRCALPHA/ONE) in 191, **5/6** (SRCALPHA/INVSRCALPHA) in 53 and **5/7** (SRCALPHA/DESTALPHA) in 22 (render states `0x10025/0x10065/0x10075`, doc 06 §6b); `ColorOp`/`AlphaOp` keys occur in no file; `FollowCamera` = 0/1/2/3 in 127/404/19/17 sequences. Parser: `internal/format/text` (M7); simulation model: `internal/world/particles` [H].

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
- **Variants [C, Ghidra g9 Q3.2]:** `WF_RANDMAX` (byte at record `+0x68`, `max(v,1)`) selects `soundIndex = baseIndex + unitId % WF_RANDMAX` over the table **sorted by `SOUND_CODE`** (ASCII case-insensitive; id = 1-based sorted position), *not* by incrementing a trailing number in `WAVE_FILE`. 3 rows have `WF_RANDMAX > 1` (`HIT_H` 5, `HIT_L` 4, `HIT_MACE` 12; all variant rows exist). Details: S10 §3.1.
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

### 6.4 `.AM2`: animation clip library **[C] validated (key streams and trailer: all 357 files)**
```
i32 nBones; i32 nClips; i32 reserved(0); f32 totalTimeMs
clip[nClips] { char name[50]; f32 flags(=0 so far); f32 startMs; f32 endMs; }   ; clips placed on one timeline with 1000 ms gaps
track[nBones] {                                   ; one per skeleton bone, in .AM3 order [S]
  i32 nKeys
  key[nKeys] { f32 timeMs; f32 m[3][4]; }         ; 52 bytes; row-major 3×4 affine: rows = [r0 r1 r2 | t]
}
trailer (grammar exact, Ghidra g9 Q3.3: reader `0x5B5350`, writer `0x5B4FE0`; parses all 357 files with 0 leftover bytes):
  loop: i32 tag                       ; 0 = end (EOF also reads as 0); any other tag value (not 1) is skipped
    tag 1: i32 N                      ; per-MATERIAL track count of the model (not bones/clips; N == nBones in only 94 files)
           N × { i32 nC; nC × { f32 t; f32 c0; f32 c1; f32 c2 }     ; colour keys (RGB), 16 B each
                 i32 nA; nA × { f32 t; f32 a } }                    ; alpha keys, 8 B each
           i32 nE; nE × effect(59 B) { f32 timeMs; i32 ref; char script[50]; u8 flag }
                                      ; ref: file -1 is held as -999 in memory; script = pscript name ("JoanAAAA.txt")
  Variants in the shipped set: 197 files `tag 1 … tag 0`, 76 files a bare `tag 0` (4 B), 84 files no trailer (EOF right after the tracks).
```
Validated **[C]**: key times never decrease (2,134,315 keys in all files) and all values are finite. **Keys are model-space bone transforms** applied to column vectors (p' = R·p + t, t = M[:,3]); no hierarchy composition (S05 §3a, M5). **Keys are general affine transforms, not pure rotations:** 99.2% are orthonormal, 0.46% are uniformly scaled, and 0.35% have non-uniform scale or shear (flags, carts, breaking walls, `Flavy`, `lordscales`). Playback must therefore interpolate full matrices (or decompose into TRS with shear), not just quaternions.
Effect scripts referenced: `weapon_heal.txt`, `exparrowfire.txt`, … (13 distinct, `script\pscript\`). **Corrects the earlier 'six deviant files' claim [C]:** `Joan_AAAA` and `watersplash` are simply the first files with non-empty per-material alpha keys (`N=1, nC=0, nA=4, nE=1`, file ends after the effect record, no tag 0); `LC_g3_door`, `nd_door`, `paris_watergate`, `bur_heavy_inf_capt#2` have no trailer or a bare `tag 0`. The old `entry[k+1]{flag,x}` reading was a mis-parse of `(nC,nA)` pairs plus `nE`. Semantics [C, Ghidra h6 Q3.19]: per material every frame, colour keys are linearly interpolated (clamped to first/last key) and stored as bytes `(int)(v*255.0f)` (truncation; keys are `{t,r,g,b}`), alpha keys `{t,a}` likewise into byte 3 of the material ARGB; a non-empty alpha track sets the material to alpha-blended (`+0x40 = 2`, flags `|= 0x100`). Effects are consumed by `0x5ABE30` at clip start: walked in file order, stop at the first `time > clipEnd`, fire iff `clipStart <= time <= clipEnd`, particle script looked up case-insensitively in `script\pscript\*.txt` (unknown = skipped), scheduled `int(time - clipStart)` ms after the clip start and **expiring 5000 ms later**, attached to bone `ref` (through the optional animdef bone remap) or world-positioned for `ref -1` (held as -999). Effects therefore **fire once, not per frame**. Only `Joan_AAAA` and `watersplash` carry non-empty records (S05 §3d). **Go status:** `internal/format/mesh` `ParseAM2` implements this grammar (trailer kinds none / tag0-only / tag1 with optional terminator, byte-exact marshal); `internal/animation/effects.go` (`EffectsForClip`, `ColourByte`) implements the consumer rules above but is not yet wired to the animator/particles; material colour/alpha key playback is needed only for `watersplash` and `Joan_AAAA`.
Clip names map to the action tables' `UPPERNAME` columns, case-insensitively (`F_IDLE`, `f_run`, `h_engatk`, …) [C, M5]. `LC_g3_door`, `nd_door` and `paris_watergate` also ship a well-formed copy with a lower-case `.am2` extension; the truncated copies are the `.AM2` ones.

### 6.5 Morph, node and texture-animation formats **[C] layouts (Ghidra g9 Q3.4) / [S] field meaning**
Little-endian, read order confirmed in the loaders; shipped morph assets: flags (`Eng_Flag`, `Fre_flag`), grass (`Grass*`), `joan_hi.mda`. Users: `en3d\actor.cpp` (`0x5ADF50`/`0x5AE0C0`, one morph object per actor model) and `en3d\morph`.

**`.MDA` (17 files)** — morph target data, loader `0x5C6820` (".MDA" at `0x9D95FC`, "Error loading Morph Data : %1s"; a second reader `0x5C9B10` appends frames from another `.MDA` to an existing morph):
```
i32 nObjects
nObjects × { i32 nVertsInObject            ; running vertex offset accumulates this
             i32 nMorphed                  ; vertices that move
             nMorphed × { i32 vertexIndex; f32 basePos[3]; f32 baseNormal[3] } }     ; 28 B
i32 nFrames
nFrames × { char name[50]
            nObjects × { i32 count; count × { i32 vertexIndex; f32 pos[3]; f32 normal[3]; f32 v3[3]; f32 v4[3] } } }   ; 52 B
```
Observed head `1, 121, 48, 59, floats…` = 1 object, 121 verts, 48 morphed, first index 59. An optional 4×4 transform is applied to positions (`point_transform`) and directions (`vector_transform`). The 3rd/4th vec3 (zeroed first so absent vertices read 0) are the **per-vertex position and normal deltas** read by the weighted morph `0x5C9120` / `0x5C9350` for speech lip-sync [C] (corrected by i30c; the earlier text said they were never used); the morph blend `0x5C8360` has an original bug computing the normal delta from the position array (S05 §3d).

**`.MA` (15 files)** — morph animation, loader `0x5CAE80` (".MA" at `0x9D9630`, "Error loading Morph Animation : %1s"):
```
i32 nTracks; f32 durationMs                ; stored at +0x0C (e.g. 366.67)
nTracks × { char frameName[50]             ; looked up in the .MDA frame list (1-based, 0x5C90A0)
            if found: i32 nKeys; nKeys × { f32 time; f32 weight } }
```
If the name is not found, the key block is not consumed (the stream desyncs); shipped data never triggers it.

**`.AMT` (16 files) — unused [C].** Precompiled animation cache (`0x5B2AA0`/`0x5B23D0`/`0x5B3100`): header ints (bone-count check), per bone `i32 count` + `count × 0x20-byte` keys, then the same trailer as `.AM2` (`0x5B5350`). It is read only if `DAT_00A6768C != 0` (and the `.AMT` is newer than the source) and written to `ANIM_TMP\` only if `DAT_00A67688 != 0`; these flags (and `0xA67690`) have no writers, so the shipped game never reads or writes `.AMT`. Not texture/UV animation as earlier hypothesised. Go: ignore.

**`.NOD` (46 files) — no loader [C].** No ".NOD" literal exists in the executable (only "CreateNode" at `0x9D8124`); the files are unused editor output. Go: ignore.

**Dead code, never implement [C/S]:** `TFAnimation_*` (`0x5A93F0`..`0x5A9980`, wrappers in `ilib\flc.cpp`) is an FLC/FLI (Autodesk Animator) decoder with no callers and no `.flc`/`.fli` data (videos are `.wmv`). **`.X`/d3dxof is not used**: no call reaches the D3DX mesh/xof code (`0x775000–0x790000`) and no `.x` file or `xof 0` header exists.

**Go status:** `internal/format/mesh` has `ParseMDA`/`ParseMA` (`mda.go`) with the layouts above; wiring into flags/grass is M7 work.

## 7. Level binaries (S07)

**Terrain pipeline [C] (stage loader `0x4F2F80`):** for each stage, `MAP\<stage>` + `.PFD`, `.POR`, `.STG` (or the `_STG` entry of `scenarioN.res`), `.GRI`, `.cm`, `.trk` are opened. Terrain comes from **`.GRI`**: the loader builds per-cell records (0x54 bytes) and terrain meshes from it (`0x4F6EB0` → `0x55B720`). **`.PLN` is an optional precompiled cache**, loaded instead if the `.PLN` exists, parses (else "invalid pln format" and fall back), **and** is newer than the `.GRI` (`CompareFileTime`). The guarding flag `0xA0B6AC` has one reader and no writer and its static initial value is 1, so it is **constant 1 [C, Ghidra g9 Q3.14]**: a valid, newer `.PLN` is always preferred; otherwise the terrain is built from `.GRI`. Only S1 and S3 ship `.PLN` files (stale caches). The nav mesh probes `MAP\<dir><name>m.PFD` as an optional second mesh; none ships, so the second pointer aliases the first (one mesh per stage; ignore `m.PFD`).

| File | Structure | Conf. |
|------|-----------|-------|
| `.gri` (**terrain grid**; 32 files) | `i32 W, H` (256 or 220), `i32 4`, `i32 nSectors`; `char sectorName[32] × nSectors`; `i32 nTex` (≤15); `nTex × {char tex[32]; char tex2[32]}` (terrain textures in `texture\terrain\`, e.g. `drygrass_L01`, `canyon_L09`; tex2 = same or `none`); then **16 RLE streams, each decoding to exactly (W+1)×(H+1) bytes** (one 8-bit plane per grid vertex). **RLE:** a byte ≠ `0xFF` is a literal; `0xFF n v` repeats `v` `n` times; `0xFF 0x00` ends the stream. **Planes are column-major (index `x·(H+1)+y`). Phase 4B semantics (S07 §2):** height = `int16(p8<<8 | p7)` [C, exact vs `.PLN`]; p0 cell-present/hole flag; p1–3 vertex RGB; p9 scene-sector number; p11/p13 base/second texture index; p4 blend weight [H]; p5/6/12/14/15 unused (Q3.16 resolved). Per-sector colour maps: `texture\terrain\SnL1_scene_sector_N.dds`. | [C] grammar (spike `level`, all 32 exact); [C] height / [S] other planes |
| `.PLN` (terrain cache; 3 files) | Header `i32 flag(1), i32 3, i32 nEntries(256), i32 nLoad(256)`; `(nEntries+1) × {char name[34]; i16 sectorIndex; u32 offset}`, with the last entry a sentinel at EOF. Sector payload: `i32 1; char name[33]; i32 vertexFormat; i32 nMatrices; f32[16]×nMatrices;` then chunks **`PMAT`** (`i32 n; n×{u8[0x54] material; 4 × {i32 layerFlag; if ≠0 char tex[33]}}`), **`PVTX`** (`i32; i32 nVert; nVert × stride`), **`PTRI`** (`i32; i32 nTri; nTri × 3 × u16 indices; nTri × u16 per-triangle attribute`), **`PSTP`** (`i32 flag`; strips if ≠0, never set in the data), **`PEX1`** `i32`, **`PEX2`** `i32`, **`PEND`**. Vertex stride by format: 1→36, 2→60, 3→28, 4→24, 5→72, 6→20, 7→72, 8→40 (all shipped sectors use format 2, 60 B). | [C] (354 sectors exact; tri indices < nVert) |
| `.pfd` (**path-finding data**; 38 files) | `i32 nModels; nModels × {u16 len; char path[len]}` (obstacle models, NUL-padded); `i32 nPoints; nPoints × i32[3]` (integer x, y, z); `i32 nPolys; nPolys × {i32 flag; i32 bbox[6] (minX,minY,minZ,maxX,maxY,maxZ); i32 modelRef; i32 n; i32 pointIndex[n]}` (1-based, counter-clockwise; flag 1 = on a model surface); `i32 nEdges; nEdges × {i32 polyA, sideA, polyB, sideB}` (portals, each stored once, linked both ways); `i32 hasGrid`; if set: `i32 x0, y0, W+1, H+1, cellW, cellH` + `i32[(W+1)×(H+1)]` **row-major terrain heights** (equal to the `.gri` heights in 30 of 31 stages) + `i32 nTiles` + tiles in the same layout (none shipped). Stage files use 64-unit cells (257×257 or 221×221); world files 2-unit cells. Walkability lives here (S07 §3). | [C] grammar (all 38 byte-exact, `internal/format/level`) / [C] semantics (M7, S07 §3) |
| `.map` (per zone, `map\scenarioN\*.map`) | `u32 count`; `count` records, **stride 164** (`(len-4)/count`; 162 for `S2L1w.map`): `+0 u16 0x40, char name[64]` (script handle) · `+66 u16 8, char icon[8]` (MAPICON sprite / `MODEL\<icon>.SMO`) · `+76 i32 type` (0 fixed, 1 follow unit `label`, 2 follow hero) · `+80 u16 0x40, char label[64]` · `+146 i32 x`, `+150 i32 y` (world units) · `+154 i32 v` (world Z, not a radius) · `+158 i32 w` (runtime heading) · `+162 u8 flag0, u8 flag1` (pulse; only when stride is 164). Loader `0x71BF10` (`".MAP"` at `0x9DEE60`); markers default enabled, scripts toggle by name (S11 §9). **Go:** `internal/format/mapmarker` parses by stride (162/164), tested | [C] (Ghidra i2) |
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
| `CONFIG.DAT` | raw | **Exactly 2,821 bytes** (`0xB05`): a **raw dump of the options object at `0xA57FB8`, bytes `[0,0xB05)`** (writer `0x45A9F0→0x45AD80`, reader `0x45AAF0→0x45ADC0`; file offset == object offset). Accepted only if `GetFileSize == 0xB05`, else defaults (`0x459E30`) and the first-run flag. Loader zeroes `+0x14..+0x16` after reading. Layout: scalar options `+0x00..+0xB3` (profile name `+0x17` char[21], profile index `+0x2E`, difficulty `+0x0A`, tooltip level `+0x37`, audio volumes `+0x3A` music / `+0x3C` environmental / `+0x41` sound (`+0x3E` dead), 3D sound `+0x43`, input method `+0x6B`, mouse sensitivity `+0x6F` f32, invert `+0x73`, riding mode `+0x74`, melee auto-target `+0x75`, riding camera angle `+0x76` f32 (degrees; **not** FOV), resolution `+0x82/+0x86/+0x8A/+0x8E` = 1024/768/32/60, Draw Distance `+0x98`, shadow level `+0x9C`, water reflection `+0x9D`, bump water `+0x9E`, grass `+0x9F/+0xA0/+0xA4`, gamma ramp `+0xA8/+0xAC/+0xB0` f32), `+0xB4` u8 "use stored bindings", then **`+0xB5`: 55 × 0x30-byte key-binding entries** (0xA50 B; only per-entry bytes `+0x22`,`+0x23` (u8) and `+0x24/+0x28/+0x2C` (u32) are restored, bytes `+0..0x21` are stale and ignored). Every option with an options-menu widget is mapped (Ghidra h5, S12 §4a); only unwidgeted HUD/aux bytes remain at their `0x45A010` defaults. Full map: S12 §4/§4a. | [C] size, layout and all widget-backed options / [?] meaning of unwidgeted aux bytes (keep defaults) |
| `SAVE\Player.dat` | raw (no record prefixes) | `profile[0x48]` (contains stale heap pointers), `name[0x20]`, `i32 nChars`, `code[0x20] × nChars`, then per-character records and inventories (S12 §5) | [C] prefix, round-trip validated |
| `SAVE\*.SAV` | record mode | 11 framed header records = the save-slot descriptor (size 0x1A7): `"RSav"` magic (`0x76615352`, the only header check in the loader), `\0SAV` = flags byte + first 3 path chars (`slot+2` bit 0x80 rejects the load), **save time UTC and local FILETIMEs**, game-mode byte (`sys+0x3A`, 9 in-mission), `sys+0x3B` byte (0x0C), **game-day number** (`0x00223A26` = 1429-04-29; *not* a build stamp), in-game time of day (minutes), 128-byte Windows-1252 description, mission number, autosave-flag byte; then 20 body sections each preceded by the framed marker `0x2FACEBEE` (markers are never validated by the loader), and a final marker. Section owners, primitive encodings and all 20 section schemas: S12 §3 (wave 2, h6: sections 6/8/12 grammars with writers `0x483130/0x47FE80/0x482EA0` and readers `0x4831C0/0x47FF50/0x482F70`; section 18 `0xE0` records contain uninitialised stack residue in unused shape slots; section 19 `+0x13/+0x17/+0x1B/+0x1F` are f32 coordinates; names are raw ANSI, S12 §3.7/§5a). | [C] container, round-trip validated, all 20 section grammars verified by exact consumption of the 3 samples |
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
| `.AM2` | [C] keys · [C] trailer (exact grammar, 357/357) | [C] affine keys | ✅ all files |
| `.MDA/.MA` | [C] layouts (§6.5) | [S] | Q3.4 resolved; `.AMT` unused, `.NOD` no loader |
| `.PLN` (cache), `.gri` (terrain), `.pfd` (navigation) | [C] | [C] height, [S] other planes / [S] `.pfd` records | ✅ all files |
| `.map` (markers) | [C] | [C] | Q3.5 resolved (Ghidra i2); Go `internal/format/mapmarker` |
| `.fin` | [C] | [S] glyph fields | ✅ all files |
| `I_CURSOR.RES`, `pal_std.res`, `.txr` | [S]/[H] | [?] | Q3.6 (deferred, secondary) |
| `CONFIG.DAT` | [C] size + raw-dump layout | [C] all widget-backed options (h5), [?] unwidgeted aux bytes | ✅ size, S12 §4/§4a |
| `Player.dat` | [C] prefix | [?] rest | ✅ round-trip |
| `.SAV` | [C] container + 20 sections | [C] all 20 (Ghidra g6) | ✅ round-trip; Go codec S12 §8 |
| DDS/TGA/BMP/WMA/WMV | standard | — | survey |
