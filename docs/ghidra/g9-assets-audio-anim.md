# g9 - assets / audio / animation formats (Ghidra findings)

Source: joan.exe decompiled with Ghidra headless (private project gproj9). All addresses are VAs. Data checks were done against the shipped install read-only.

## NEW DISCOVERIES THAT CONTRADICT OR EXTEND THE DOCS (read first)

1. **Q3.2 - docs are WRONG about how sound variants are named.** Variants are NOT derived by incrementing the trailing number of `WAVE_FILE`. They are the next **consecutive rows of the SOUND table after it is sorted by `SOUND_CODE`** (case-insensitive). Variant index = `unitId % WF_RANDMAX` (deterministic per unit, not random). All 12 `HIT_MACE` variants exist as rows; there is no "missing file" data bug (see Q3.2).
2. **Q3.3 - the `.AM2` "effect trailer" is not an effect trailer only.** It is `tag=1, N, N x {colour-key list, alpha-key list}, nEffects, effects...`. The two "deviant" files (`Joan_AAAA`, `watersplash`) are simply the first files that have non-empty per-material **alpha** keys. The "shorter" files have no trailer (clean EOF). Grammar is exact and parses all 357 files with 0 leftover bytes.
3. **Q1.2 - "TFAnimation" is an FLC/FLI (Autodesk Animator) decoder** in `ilib\flc.cpp`; it is dead code in this game (no callers, no `.flc`/`.fli` data).
4. **Q3.4 - `.AMT` is a precompiled animation cache** read/written only when three flags (`0xA6768C`, `0xA67688`, `0xA67690`) are non-zero. They are never written, so they are always 0 and the 16 shipped `.AMT` files are never read. **`.NOD` has no loader** (no ".NOD" extension literal exists in the executable).
5. **Q3.7 - RES13/RES38 name lookup is exact, case-sensitive `strcmp`**; callers pass upper-cased keys (`_strupr` at `0x7B1800`). `WAVE.RES` entry names are UPPER case while `SOUND.WAVE_FILE` is mixed case (222 of 505 rows differ in case from the bank entry; 0 differ case-insensitively).
6. **Q3.14 - flag `0xA0B6AC` is a constant 1** (static initial value `01 00 00 00`, one READ, no writers). So `.PLN` is always preferred when present, valid, and newer than the `.GRI`.

---

## Q3.2 - SOUND.WF_RANDMAX variant selection

**ANSWER.** The selection code is in `FUN_0050DB80` (unit/actor action sound player), at two sites (`0x50DB80` body around the first `thunk_FUN_004eef00(0x800,4,...)` block, and a second identical copy later in the same function). Quote:

```
local_1ac = *(uint *)(iVar7 + 0x76);        // sound index from the action record (SOUND row id)
...
iVar9 = thunk_FUN_004d0820(local_1ac & 0xffff);   // SOUND record
if ('\x01' < *(char *)(iVar9 + 0x68))              // WF_RANDMAX (stored byte, max(v,1))
    local_1ac = local_1ac + (int)*param_1 % (int)*(char *)(iVar9 + 0x68);
```

`param_1` is the unit/actor struct; `*param_1` (int16 at +0) is the **unit id**. So:

`soundIndex = baseIndex + (unitId % WF_RANDMAX)` when `WF_RANDMAX > 1`. It is **deterministic per unit** (a given unit always plays the same variant), not a random pick.

The SOUND index is the **1-based position in the table after sorting**: loader `0x4D0DE0` reads rows, then `FUN_007b2d55` (qsort) with comparator `0x4D1400` -> `FUN_007C07B0(rec+6, rec2+6)` = ASCII case-insensitive compare of `SOUND_CODE` (letters folded to lower-case; so `'_'` (0x5F) sorts before letters and after digits), then `rec+4 = i` (1-based id). Record stride 0x8F; `WF_RANDMAX` is a single byte at record `+0x68`.

Consequently the variants of a multi-variant row are the following sorted rows, whatever their `WAVE_FILE`. In the shipped data (computed with that comparator):

| base row (sorted id) | WF_RANDMAX | offset -> row -> WAVE_FILE |
|---|---|---|
| `HIT_H` (89) | 5 | +0 HIT_H 64-SwordHitHeavyArmor2, +1 HIT_H2 ..Armor3, +2 HIT_H3 ..Armor4, +3 HIT_H4 ..Armor5, +4 HIT_H5 ..Armor6 |
| `HIT_L` (94) | 4 | +0 HIT_L HitMaceMan5, +1 HIT_L2 ..6, +2 HIT_L3 ..7, +3 HIT_L4 ..8 |
| `HIT_MACE` (98) | 12 | +0 HIT_MACE ClothAndMetal1, +1 HIT_MACE10 MetalCloth2, +2 HIT_MACE11 MetalCloth3, +3 HIT_MACE12 MetalCloth4, +4 HIT_MACE2 ClothAndMetal2, +5 HIT_MACE3 ClothAndMetal3, +6 HIT_MACE4 ClothAndMetal4, +7 HIT_MACE5 ClothMetal1, +8 HIT_MACE6 ClothMetal2, +9 HIT_MACE7 ClothMetal3, +10 HIT_MACE8 ClothMetal4, +11 HIT_MACE9 MetalCloth1 |

Note the order inside HIT_MACE is by sorted `SOUND_CODE` (`HIT_MACE10` right after `HIT_MACE`), which is why the docs' "increment the trailing number of WAVE_FILE" looked plausible but is wrong. Each variant row carries `WF_RANDMAX` 1 and its own gain/pitch/dist values (identical in these rows).

**Missing-variant behaviour:** moot. Every variant row exists and every `WAVE_FILE` resolves in `WAVE.RES` (case-insensitively, see Q3.7). The docs' "HIT_MACE declares 12 but only 4 exist" came from the wrong naming assumption. The file for a row is loaded lazily by `FUN_004D0A60` -> `FUN_0059EF00("RESOURCE\\WAVE.RES", _strupr(name))`; the format string is the raw `WAVE_FILE` text (`FUN_004D0B10` passes `rec+0x37` to a printf-style formatter; none of the 505 values contains `%`).

**Other consumers of the byte:** the only readers of `rec+0x68` found are the two sites above (all six callers of `FUN_004D0820` in `FUN_0050DB80` plus `50BCD0/50B4F0/50BA00/4C0680/4CF0F0/4950A0` were checked; water/step sounds and direct plays use the base index with no variant offset). Sounds played by code `SOUND_CODE` (scripts, UI) do not apply any variant.

**CONFIDENCE:** confirmed-by-code for the formula and sort; strong-inference that `*param_1` is the unit id (it is also compared with the main-character id `DAT_00A5B9E8` in the same condition).

**GO CHANGE** (internal/resources/stdset.go + the future audio package; audio is not implemented yet):
- Build the SOUND index by **sorting rows by `SOUND_CODE` with ASCII-lowercase compare (byte value after folding A-Z to a-z)**; id = 1-based sorted position. Do not use file order for variants.
- `variantRow = baseRow + (unitID % WFRandMax)` only when `WFRandMax > 1`, `unitID` = the actor's int16 id, `WFRandMax = max(value,1)` (cap to a signed byte).
- Applies to action-table sound fields played through the unit action path (`FUN_0050DB80`), and the `MAIN_CHAR` filter in the same condition (`rec+0x8A == 0 || mainCharId == unitId`).
- Delete the "increment trailing number" and "log the gap" text from the doc/plan.

---

## Q3.3 - `.AM2` trailer

**ANSWER (grammar, exact).** Reader = `FUN_005B5350` (called by `FUN_005B4B90` after the key tracks, and by `FUN_005B7930` for `.AMT`). Writer = `FUN_005B4FE0` (same layout). All little-endian:

```
loop:
  i32 tag                      ; 0 = end (also EOF reads as 0)
  if tag == 1:
    i32 N                      ; number of per-material tracks (param_1+0x14F)
    repeat N times:
      i32 nC;  nC x { f32 t; f32 c0; f32 c1; f32 c2 }     ; 16 bytes: colour keys (RGB) for material i
      i32 nA;  nA x { f32 t; f32 a }                      ;  8 bytes: alpha keys for material i
    i32 nE
    nE x effect (59 = 0x3B bytes) {
      f32 time;                ; ms on the timeline (e.g. 366.67 in Joan_AAAA, 100.0 in watersplash)
      i32 ref;                 ; file -1 is stored in memory as -999 (0xFFFFFC19); e.g. 3 in Joan_AAAA, 0 in watersplash
      char script[50];         ; pscript name, e.g. "JoanAAAA.txt", "watersplash.txt"
      u8 flag;
    }
  (any other tag value is skipped; the loop reads the next int)
```

Validated with a parser over all 357 `.AM2` files: **357/357 parse with zero leftover bytes.** Variant counts: 197 have `tag=1 ... tag=0`, 76 are just `tag=0` (4 bytes), 84 have no trailer at all (EOF right after the key tracks). The "six deviant files" in the docs are therefore: `Joan_AAAA.AM2` and `watersplash.AM2` (`N=1`, `nC=0`, `nA=4`, `nE=1`, no terminating 0 - the file ends after the effect record), and the `LC_g3_door`/`nd_door`/`paris_watergate`/`bur_heavy_inf_capt#2` "shorter" files = no trailer or bare terminator. The earlier doc grammar `entry[k+1]{flag,x}` was a mis-parse of `(nC,nA)` pairs plus the `nE` count. `N` is not the bone or clip count (N==bones in only 94 files); it is the **material count of the model** (the consumer at `FUN_005B5E40`/`5B62xx` indexes render slots at `param_2+0x6C + i*0x54`).

**Semantics (strong inference from `FUN_005B5xxx` consumers):**
- Per material `i`, at clip time `t`: interpolate the colour keys (`FUN_005B8B40`/`005B8960`, result `__ftol` x3 -> bytes 0..2 of the ARGB at slot `+0x1C`), and the alpha keys (`FUN_005B91C0`/`005B9020` -> byte 3). If the alpha track is non-empty, the slot is switched to alpha-blended: `slot+0x40 = 2`, `slot+0x20 |= 0x100`, `slot+0x38`: 0->1, 5->6, 8->9.
- Alpha keys in the data are 0..1 floats (watersplash: (0,0)... (466.67, 1.0)...); `Joan_AAAA`: (0,0),(432.33,1),(716.67,0.32),(833.33,0). Scaling to a byte is done inside the interpolator (not verified; treat as 0..1 -> 0..255).
- Effect records fire a particle script (`script\pscript\<script>`) when the clip time passes `time` (ref = attach bone/point or -1). **Not verified:** the exact consumer of `+0x15B` (the effect list) was not located; trigger timing semantics are inferred from the data (times lie inside the clip timeline).

**CONFIDENCE:** grammar confirmed-by-code and by a full-corpus parse; track meaning (per-material colour/alpha) strong-inference; effect firing semantic unresolved (consumer not found).

**GO CHANGE** (internal/format/mesh `ParseAM2`): replace the trailer decoding with the grammar above: `type Trailer struct { Materials []struct{ Colour []struct{T,R,G,B float32}; Alpha []struct{T,A float32} }; Effects []struct{Time float32; Ref int32; Script string; Flag byte} }`. Keep byte-exact marshal (state "tag 0 terminator present / absent / no trailer" as three variants: none, tag0only, tag1+optional terminator). Playback of material alpha/colour keys is needed for `watersplash` and `Joan_AAAA` only.

---

## Q3.4 - `.MDA` / `.MA` / `.AMT` / `.NOD`

**`.MDA` (morph target data)** - loader `FUN_005C6820` (extension literal ".MDA" at `0x9D95FC`, error text "Error loading Morph Data : %1s"; callers `4D2B10`, `4B0F40`, `5ADF50` (actor)). A second reader `FUN_005C9B10` appends more frames from another `.MDA` into an existing morph. Layout:

```
i32 nObjects
repeat nObjects:
  i32 nVertsInObject                ; running vertex offset accumulates this
  i32 nMorphed                      ; vertices that move
  repeat nMorphed: { i32 vertexIndex; f32[3] basePos; f32[3] baseNormal }     ; 28 bytes
i32 nFrames
repeat nFrames:
  char name[50]
  repeat nObjects:
    i32 count
    repeat count: { i32 vertexIndex; f32[3] pos; f32[3] normal; f32[3] v3; f32[3] v4 }  ; 4 vec3 per vertex, order: pos(+0x34 array), normal(+0x3C), then +0x38, +0x40 arrays
```
Observed header `1, 121, 48, 59, floats...` = 1 object, 121 verts, 48 morphed, first vertexIndex 59: consistent. (An optional 4x4 transform is applied to positions with `point_transform`, directions with `vector_transform`.) The meaning of the 3rd/4th vec3 (initialised to 0; probably tangent-space deltas) is not established.

**`.MA` (morph animation)** - loader `FUN_005CAE80` (literal ".MA" at `0x9D9630`, error "Error loading Morph Animation : %1s"):
```
i32 nTracks
f32 duration (ms)                    ; stored at +0x0C (e.g. 366.67)
repeat nTracks:
  char frameName[50]                 ; looked up in the MDA frame list (FUN_005C90A0, 1-based)
  if found:  i32 nKeys; nKeys x { f32 time; f32 weight }
```
If the name is not found in the MDA, the key block is not consumed (the stream desyncs); shipped data presumably never triggers it.

**`.AMT`** - literal ".AMT" at `0x9D9450` used only in `FUN_005B2AA0`/`FUN_005B23D0`/`FUN_005B3100` (animdef). It is a cache of a compiled animation (header ints = nBones check, then per bone `i32 count` + `count x 0x20-byte` keys, then the same trailer as `.AM2` via `FUN_005B5350`). It is read only if `DAT_00A6768C != 0` and the `.AMT` is newer than the source, and written (to `ANIM_TMP\`) only if `DAT_00A67688 != 0`. Those flags (and `DAT_00A67690`) have no writers and are zero-initialised, so **`.AMT` is never loaded or written by the shipped game**. Go: ignore `.AMT`.

**`.NOD`** - **no loader found**: the executable contains no ".NOD" extension literal (only "CreateNode" at `0x9D8124`). Treat the 46 shipped `.NOD` files as unused editor output. Go: ignore.

**Users of `.MDA/.MA`:** actors (`en3d\actor.cpp` `5ADF50`/`5AE0C0` create a morph object per actor model); shipped morph assets are the flags (`Eng_Flag`, `Fre_flag`), grass (`Grass*`), `joan_hi.mda`. CONFIDENCE: loader layouts confirmed-by-code (read order); field semantics strong-inference.

**GO CHANGE:** if/when flags and grass are implemented (M7), parse `.MDA/.MA` per above. Otherwise nothing needed. Do not implement `.AMT` or `.NOD`.

---

## Q1.2 - TFAnimation decoder

**ANSWER:** `TFAnimation_NewFile` (`0x5A93F0`), `_NewHandle` (`0x5A9610`), `_NewMem` (`0x5A97B0`), `_DeleteAll` (`0x5A9980`) form an FLC/FLI animation decoder. They are wrapped by `ilib\flc.cpp` (`FUN_0058A320` / `FUN_00471420`; both allocate a `w*h` frame buffer and a 0x300-byte (256 x RGB) palette). **No code calls the wrappers** (`FUN_0058A320`, `FUN_00471420`, `FUN_0058A2F0`: zero xrefs, no vtable data refs) and the install contains no `.flc`/`.fli` files (videos are `.wmv`). Dead code from the engine lineage.
**CONFIDENCE:** strong-inference (no static callers; checked data). **GO CHANGE:** none.

## Q1.13 - d3dxof / `.X`

**ANSWER:** Not used. (1) A call-graph scan of all non-thunk functions below `0x763000` found **no call into the D3DX mesh/xof region `0x775000-0x790000`** (the only hits are libjpeg's `FUN_007888F7`/`788919` from `ilib\jpeg.cpp`, and OpenAL wrappers at `0x7A9xxx`); the `d3dxof.dll` string references live inside that dead static D3DX code (`0x78CFE7`, `0x78E991`, `0x78F044`), reachable only through vtables of unused COM objects. (2) No `*.x` files exist in the install and no file contains an `xof 0` header. **CONFIDENCE:** confirmed (code scan + data scan). **GO CHANGE:** none; never implement `.X`.

## Q3.7 - RES13/RES38 name lookup case sensitivity

**ANSWER:** exact **case-sensitive `strcmp`** (byte compare), via binary search over a sorted index.
- RES13 (`ilib\resx.cpp`): `FUN_0059CA60`, entry stride 0xD (9-byte name + i32 ordinal).
- RES38 (`ilib\reslx.cpp`): `FUN_0059BE20`, entry stride 0x26 (34-byte name + i32 ordinal).
Both call the CRT `_strcmp` (not `_stricmp`) on `(index + mid*stride)` vs the key, with the standard `lo/hi` loop, then a final exact compare at `lo` and `hi`. The sorted index (`+0x11A`) is built at open time by `FUN_0059C440`/sibling; the on-disk directory itself is not sorted (122 inversions in `WAVE.RES`).
The **callers normalise the key to upper case** first: e.g. `FUN_004D0A60` runs the SOUND `WAVE_FILE` text through `FUN_007B1800` (= `_strupr`: in-place `a-z -> A-Z`, C locale) before `FUN_0059EF00`. Evidence: `WAVE.RES` stores upper-case names (`HITMACEMAN5`) while `STD.SET SOUND.WAVE_FILE` has `HitMaceMan5`; 222 of 505 rows differ by case, 0 case-insensitively.
**CONFIDENCE:** confirmed-by-code for the comparator and the SOUND path; for other RES38/RES13 callers the key normalisation was not individually audited.
**GO CHANGE:** `res.Container.Entry` exact match is faithful to the engine; for resource lookups by game-supplied names use `EntryFold` / upper-case the key ASCII-only (never Unicode folding). Behaviour is identical for all shipped data.

## Q2.9 remainder - `.sce` encoding

**ANSWER:** `.sce` is a CRLF text file in the **Windows-1252** single-byte encoding, same as the DBF display columns and `*EX.res`. The 146 high bytes across the 35 `.sce` files are exactly: `0xE9` (e-acute) x116, `0xC9` (E-acute) x6, `0xE8` x7, `0xEA` x5, `0x91`/`0x92` x1/x10 (curly quotes), `0x96` x1 (en dash). All inside string literals (`"Orl\xE9ans"`, `"\xC9tienne de Vignolles"`). No UTF-8 sequences and no code-page conversion exists in the script reader; bytes pass straight to the font. Syntax notes from samples: tab indentation, `//` comments, trailing spaces before `\r`, dialogue strings prefixed by a 4-digit id in `[0001N]` form.
Still open: `Player.dat`/save name fields (not examined here).
**CONFIDENCE:** confirmed (data) for the encoding. **GO CHANGE:** decode `.sce` string literals as Windows-1252 -> Unicode (`golang.org/x/text/encoding/charmap.Windows1252`, or a 128-entry table); do not treat as UTF-8.

## Q3.14 - terrain cache flag `0xA0B6AC` and `.PLN`

**ANSWER:** `DAT_00A0B6AC` has a single reader (`0x4F369B` in the stage loader `FUN_004F2F80`) and **no writer**; its static initial value is `01 00 00 00` (and `0xA0B6B0` is 1 too). So it is constant 1: the `.PLN` path is **always attempted**. Logic (stage loader, after `.STG`, `.PFD`, `.trk`, `.cm`, `_STG.res`, `.GRI` strings are built):
```
if flag != 0
   && exists(MAP\<dir><name>.GRI)                           // FUN_00590B80 = FindFirstFile
   && FUN_00590E20(path1, path2) > 0                         // CompareFileTime(path1.mtime, path2.mtime); 2 if only first exists, -2 if only second exists
   && FUN_0055F320(.PLN) ok                                  // "invalid pln format" on failure
   -> load terrain from .PLN, skip the .GRI build
else
   build from .GRI (0x4C58A0 .. 0x4F6EB0 -> 0x55B720)
```
The `.PLN` is used only when it exists, is parseable, and its last-write time is newer than the `.GRI` (consistent with the existing doc line). The nav mesh (`.PFD`) is loaded first from `MAP\<dir><name>.PFD`; the probed variant is `MAP\<dir><name>` + `"m"` + `".PFD"` (string `"m"` at `0x9D81DC`): if it exists it becomes the second mesh (`+0x58`), otherwise the second pointer aliases the first. **No `<name>m.PFD` file exists in the install** (the shipped extras are `<stage>w.pfd`), so the alias case is the only one that occurs.
**CONFIDENCE:** confirmed-by-code. **GO CHANGE:** none required (building from `.GRI` is correct for a fresh install because `.PLN` is a runtime-rewritten cache; the 3 shipped `.PLN` are stale caches, Q3.18). If strict parity with a user's install is ever wanted: prefer a valid newer `.PLN`. Nav mesh: always one mesh per stage; ignore the `m.PFD` variant.

---

## Pending / not resolved
- Q3.3: consumer of the effect list (`animdef+0x15B`), exact alpha scaling.
- Q3.4: meaning of the 3rd/4th per-vertex vec3 in `.MDA` frames.
- Q2.9: `Player.dat`/save name encodings.
