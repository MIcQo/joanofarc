# h6 - Saves residue, name encodings, AM2 effects, MDA vectors, mount socket

Method: Ghidra headless decompile of `joan.exe` plus validation against the 3 retail saves (`Mission1-AutoSave.SAV`, `Mission2-AutoSave.SAV`, `joan0000.SAV`) with the g6 parser (`agent6/p.py`) and a small section-6/8/12 parser. Scratch parser: `/private/tmp/claude-501/s/253830098305/scratchpad/h6/t.py`. All addresses are VAs.

Primitives (as g6): `rec(n)` = `u16 n` + n bytes (read with `min(prefix, n)`); `long` = 4 raw bytes, `short` = 2 raw bytes; `DynArrayB trailer` = `long emptyCount` + (if >0) `rec(emptyCount*8)` of `{i32 recno, u32 0xEEEEEEEE}`.

---------------------------------------------------------------------------
## Q3.23 - sections 6, 8, 12

Writer/reader pairs (the g6 "writer 0x4831C0 / 0x47FF50 / 0x482F70" are the READERS; the writers are the neighbours below). Names come from the `"Loading <x>_array"` strings in `0x470D40`:

| Sec | Array | Writer (array / element) | Reader (array / element) | Elem size |
|---|---|---|---|---|
| 6 | `news_array` | `0x483130` / `0x4830B0` | `0x4831C0` / `0x4830F0` | `0x52` |
| 8 | `place_array` | `0x47FE80` / `0x47FC80` | `0x47FF50` / `0x47FD00` | `0x1F6` |
| 12 | `throw_item_array` | `0x482EA0` / `0x482DC0` | `0x482F70` / `0x482E00` | `0x6C` |

All three are called from `0x474ec0` (save) in section order.

### Section 6 `news_array` (plain DynArray)
```
long  count                       ; array size (0x417AD0 = +0xC)
count x rec[0x52]                 ; NO slot flags, NO free list, NO trailer
```
Reader: loop `count` times: append a zeroed 0x52 record (`0x584620(0)`), read `rec(0x52)` into it. Nothing is fixed up.
Content: the on-screen news ticker (the same array is searched by `0x4B95F0`/`0x4B93F0`): `+0x00 u8 kind`, `+0x0C i32`, `+0x14 i32` (game-day-number stamp; entries older than `now - 0x3C` are dropped), `+0x18 i32` (id/recno of subject). Remaining bytes not decoded.
**Validated:** count = 0 in all 3 samples (4 bytes `00 00 00 00` then the next marker), so the record body is unvalidated. **Go: write `count = 0` for fresh saves** (safe: the loader simply appends nothing; news is transient). If preserving a live list, write `count` then each 0x52 bytes verbatim.

### Section 8 `place_array` (DynArrayB) - validated 32 / 37 / 37 slots, all live, consume-to-marker OK in all 3
```
long  slotCount
for recno 1..slotCount:
    short flag                    ; 0 = empty slot (free-list member), non-zero = live
    if flag != 0:
        rec[0x1F6]  place
        if place[+0x1DE] (u32) != 0:
            short linkId          ; = (i16) *(place[+0x1DE] + 2)  ; recno of the linked object
DynArrayB trailer                 ; 0 free entries in all samples
```
Reader (`0x47FD00`): after `rec(0x1F6)` it zeroes `+0x1D6,+0x1DA,+0x1E2,+0x1E6,+0x1EA,+0x1EE,+0x1F2` (so those 7 dwords are stale pointers - write 0). If `+0x1DE != 0` it reads the `short`, looks the object up (`0x420240 -> 0x41B3F0(id)`), stores the pointer to `+0x1DE`, calls `0x4366F0` and `0x42B350(+0x2A,+0x2E,+0x32,+0x3A)` (re-places the object at the place position) and finally `0x44F5C0(+0x26)` (owner-nation hook). The slot flag is the DynArrayB slot-in-use flag; there is NO per-element flag byte other than that.
In the samples every place has `+0x1DE` non-zero and `linkId = 1` (the hero; M1 place 1 `First_Wave_Place`).

Place record (`0x1F6`) fields identified (offsets in the 0x1F6 body, in file; created by script `CreatePlace`, `0x559FF0`):
| off | type | meaning |
|---|---|---|
| +0x00 | i32 | recno (= slot index, 1-based) |
| +0x04 | char[0x20] | name (`"First_Wave_Place"`, `"Place 80"`, `"Defend Gate Place"`), NUL padded |
| +0x26 | i32 | owner nation (value 2 etc.; setter hook `0x44F5C0` updates nation lists) |
| +0x2A, +0x2E, +0x32 | f32 x3 | position (x, y, z) |
| +0x3A | 6 x u32 | orientation/box block copied by `0x42B350` |
| +0x1DE | u32 | non-zero = linked object present (trailing short) |
| +0x1D6..+0x1F2 | 7 x u32 | stale pointers, zeroed on load (write 0) |
All other bytes are zero in the shipped files (the record is `memset(0)` by `0x422B50`). Go spec: keep the 0x1F6 body as opaque `[]byte` with typed accessors for the offsets above; write the stale-pointer dwords as 0 and `+0x1DE` as 1 iff a link exists.

### Section 12 `throw_item_array` (DynArrayB) - validated 6 / 0 / 0 slots (consume-to-marker OK in all 3)
```
long  slotCount
for recno 1..slotCount:
    short flag
    if flag != 0: rec[0x6C]
DynArrayB trailer
```
Reader (`0x482E00`): `rec(0x6C)` then zeroes `+0x04, +0x26, +0x2E, +0x66` (stale pointers). The element is the in-flight projectile/throw effect (created by `0x4EA700 -> 0x507FC0` from attack code; `+0x0C` kind 0/1/2/4/5 from action ids 0x0D-0x14, `+0x08` entity recno, `+0x2A` i32 attacker recno, `+0x2E` ptr, `+0x36` damage%). Samples: M1 has 6 slots, all empty, free list (bottom->top) = `1,5,2,3,6,4`; M2/joan0000 have `count=0`, `trailer 0`.
> 2026-12-12 correction: i51 corrects the `+0x0C` kind source: the key passed to `0x507FC0` is the ammo item class (0x0D-0x14) from `0x4EA700`, not an action id.
**Go: write `slotCount=0` and trailer `0` for fresh saves** (unvalidated beyond the grammar; any projectile in flight at save time is simply lost - the original zeroes its pointers on load anyway, so a restored one would be a dead effect). To round-trip a retail file, keep slotCount, the flags (0) and the free list verbatim (`{recno, 0xEEEEEEEE}`).

---------------------------------------------------------------------------
## Q3.22 - residue words

### Section 18 territory record (0xE0) - now fully mapped (script command `CreateTerritory`, `0x4F9330`)
The `0x77xxxxxx` words are **uninitialised stack residue**, not pointers: `0x4F9330` parses a territory into stack arrays `auStack_174..1f4` (nine `u32[4]` arrays, one slot per shape, max 4 shapes) and copies each array into the record. Slots a shape type does not use are never written, so they keep whatever was on the stack (`0x77147A2C`, `0x007B71E6` (a CRT code address), `0x776CF468`, `0x771479F8` ... identical in every session because the stack depth/DLL image is the same). The `0x4C+16k` layout is a transposed table.
Record layout (offsets in the 0xE0 body):
| off | type | meaning |
|---|---|---|
| +0x00 | i32 | recno (array add) |
| +0x04 | char[0x20] | name (`strncpy 0x20`) |
| +0x25 | u8 | settlement type: settlement 0, small_camp 1, large_camp 2, castle 3, paris 4 |
| +0x26 | u8 | terrain: 0..5 from the first keyword (`castle`=3, `church`=4, `forest`=5; 0..2 are other keywords at `0x9D80E8/E0/D8`) |
| +0x27 | u8 | shape count n (1..4) |
| +0x28,+0x2C,+0x30,+0x34 | i32 x4 | bounding box (script ints) |
| +0x38 | i32 | owner nation id, -1 = Neutral |
| +0x3C | char[8] | `ScrName` (script name, `strncpy 8`) |
| +0x45 | u8 | `DisableBeingAttacked` |
| +0x46 | u8 | 0 |
| +0x48 + i | u8[4] | shape type of shape i: 0 rectangle, 1 circle, 2 quadrilateral |
| +0x4C + 16*s + 4*i | i32 | coordinate slot s (0..8) of shape i |
Slots used: rectangle uses s0..s3 (x1,y1,x2,y2 order of the script), circle uses s0,s1 and **s8** (radius at `+0xCC+4i`; samples: `0x3E8`, `0x578`), quadrilateral uses s0..s7. The unused slots of the used shapes (and all of shapes i>=n) are the residue words. `+0x47`, `+0x44` bytes are unwritten residue too (sample `0x01000100`).
ANSWER: residue, loader copies it raw and the consumers pick slots by shape type (`+0x48+i`), so zero is safe. CONFIDENCE: high for "it is stack residue" (code), medium-high for "never read" (consumers not individually audited; the shape-type switch pattern in the parser strongly implies it). GO: write 0 in every slot a shape does not use; fill used slots per the table; for retail round-trip keep bytes verbatim.

### Section 19 trigger record (0x43) - the "+0x14/+0x18 words" are float coordinates, not residue
They were misread: `rec` offsets +0x14/+0x18 are inside unaligned f32 fields. The record is packed (written by `0x47E200`, created via `0x4EEF00`, `memset(0)` by `0x4EFF60`):
| off | type | meaning |
|---|---|---|
| +0x00 | u32 | trigger type bit (`0x100`, `0x1000`, `0x800`, `0x20`, `4`, `8`, `0x80` seen) |
| +0x04 | i32 | arg (2 or 4 in samples) |
| +0x08 | i16 | id (place/territory/unit recno) |
| +0x0A | i32 | |
| +0x0E | i16 | |
| +0x10 | i16 | (param_17) |
| +0x12 | u8 | |
| +0x13, +0x17, +0x1B, +0x1F | 4 x i32/f32 | for types 0x100/0x1000/0x800 these are f32: x, z, extent a, extent b (e.g. `12055.0, 13201.0, 165.0, 60.0`; `3868.0, 10147.0, -462.0, 2000.0`) |
| +0x23 | u8 | |
| +0x26, +0x2A | i32 | |
| +0x2E | u8 | |
| +0x3F | i32 | only stored when type is 4, 8 or 0x80 |
The earlier `0x0046xxxx` "words" are the bytes `00 5C 3C 46` = f32 12055.0 read one byte late. For trigger type `0x20` (M2, last record) the four args hold uninitialised values (`0x4A37BE, 0x12445CC0 ...`) because the creating script call has no such args (stack residue; ignored). ANSWER: not residue, not pointers, except unused-arg slots which are residue. The loader reads the record raw (`0x485F50 -> 0x4860D0`), no fixup. GO: model the fields above; write 0 in args a trigger type does not use. CONFIDENCE: high for the f32 reading (verified on 5 of 6 sample records).

---------------------------------------------------------------------------
## Q3.24 - profile/save name encodings

ANSWER: names are raw ANSI bytes (no conversion anywhere), ASCII in practice, and nothing in the game ever asks the user for a profile name.
EVIDENCE:
- `Player.dat` / section 14 name = `rec[0x20]` filled by `strncpy(name, x, 0x20)` (`0x4C7E20`; a 32-byte name has no NUL). Names enter only from (a) the file list `SAVE\*.dat` (`0x4C9CD0`: the file name up to the first `.` is passed to `0x4CA050`, which creates the profile) and (b) the CONFIG.DAT "current profile" string (`config+0x17`, default `"Player"` set in `0x459FB0`, sample `Player.dat` = `Player`, `JEAN_DE_METZ`, `JOAN_OF_ARC` for character codes). `0x4CA050` has exactly one caller (`0x4C9CD0`); there is no text-input path for profile names (corrected by i30c: the save menu description uses the live edit box `0x62DC70`).
- Lookup is case-insensitive (`0x7C07B0` = `_stricmp`-style fold, used in `0x4CA180`).
- So a non-ASCII name can only come from a user renaming `SAVE\<x>.dat` by hand; it is then the ANSI bytes of the file name on that Windows code page. GO: store as `[]byte`/Windows-1252, compare case-insensitively on ASCII only, truncate at 31 chars + NUL when writing. CONFIDENCE: high (code); the exotic-code-page behaviour is by construction.

---------------------------------------------------------------------------
## Q3.19 - AM2 effect list and alpha scaling

Memory layout (loader `0x5B5350`): `animdef+0x15B` -> `{i32 count; ptr -> count x 0x3C}`; record `+0x00 f32 time`, `+0x04 i32 ref` (file `-1` -> memory `-999 = 0xFFFFFC19`), `+0x08 char[0x32] script`, `+0x3B u8 flag`.
**Consumer: `0x5ABE30`** (animation instance start / set-clip; `this+0x4 = animdef`). Steps:
1. Resolve the clip: `(clipIdx, subIdx) = 0x5B4A60(actionId)`, clip descriptor `c = 0x5B5DD0` = `animdef+0x138 + (clip-1)*0x41`; `c+0x38 = start time`, `c+0x3C = end time` (same time axis as the effect `time` and the alpha/colour keys: ms-like units, e.g. 466.67).
2. Only when `this+8 != -1` and the animdef has an effect list: iterate effects in file order and stop at the first with `time > c.end`. An effect fires iff `c.start <= time <= c.end` (loop `FLD time / FCOMP end` and `FLD start / FCOMP time`). So the file must keep effects sorted ascending; effects outside the clip window never fire.
3. Script lookup: `0x4C2060(name, load=1)` = case-insensitive search of the list built from `SCRIPT\PSCRIPT\*.txt` (`0x4C1B40`), 1-based id, lazy-parsed (`0x4C1D80`). Unknown name -> effect skipped silently.
4. Spawn (`0x41BAF0`, 0xA3-byte emitter object, handle in array `0xA57078`): normal case (`this+0x50 == 0`): `delay = (int)(time - c.start)` (x87 `__ftol`, truncation, ms), `endTime = delay + 5000`, i.e. the particle emitter is scheduled `delay` ms after the clip starts and auto-expires 5 s after that; `flag` byte (`+0x3B`) passed as the emitter's 5th arg. If `this+0x50 != 0` (instance flagged "immediate/looped"), delay 0, handle stored in `this+0x3C` and `emitter+0x1A = 2` if it is not alive.
5. Attachment: `ref == -999` -> world-positioned effect (`0x41B0D0(emitter, 0)`); otherwise `bone = animdef->+0x14 ? animdef->+0x14[ref] : ref` (optional bone remap table), `bone node = boneArray(this+0x90) + bone*0xA0` (`0x5CF8F0`), and `0x41B0D0(emitter, boneNode)` makes the emitter follow that bone. So `ref` = bone index of the animdef skeleton.
So effects are fired once at clip start, scheduled by timeline offset (not polled per frame). Only `Joan_AAAA` and `watersplash` carry one with the 59-byte records (effects in other files are zero-length).

Alpha/colour scaling (`0x5B5E40`, per material every frame, time `= current clip time`): colour = linear interpolation (`0x5B91C0` bracket search + lerp factor, clamped to first/last key, `0x5B9020` lerp: `a*(1-f)+b*f`) then `byte = (int)(v * 255.0f)` (`__ftol` truncation; constant `0x9CFB68 = 255.0f`): B = `vec+0xC`, G = `vec+0x8`, R = `vec+0x4` (keys are `{t,r,g,b}`), alpha = lerp of `{t,a}` -> `(int)(a*255.0f)` into byte 3 of the material ARGB at `mat+0x1C`. With an alpha track: `mat+0x40 = 2`, `mat+0x20 = (mat+0x20 & 0xF0FF) | 0x100` (then the g9 render-state mapping). Single key: that key's value constantly. CONFIDENCE: high.
Go: `fireEffects(clip)` at clip start: for e in effects with `clip.start<=e.time<=clip.end`: schedule particle script `e.script` at `t0 + int(e.time-clip.start)` ms, expiry +5000 ms, attached to bone `remap[e.ref]` unless ref == -999 (`-1` in file).

---------------------------------------------------------------------------
## Q3.20 - MDA per-vertex vec3s

Loader `0x5C6820`. Per frame, per morphed vertex, the file order is: `+0x34 array` (target position, `point_transform` if a matrix is supplied), `+0x3C` (target normal, `vector_transform`), `+0x38` and `+0x40` (two more vec3, `vector_transform`, `memset(0)` first so vertices absent from a frame are zero). The runtime never uses the latter two: blend code `0x5C8360` / set-frame `0x5C7FF0` copy and lerp only `+0x34`/`+0x3C` (current buffers `obj+0x58/+0x5C`, deltas `obj+0x60/+0x64`); `+0x38/+0x40` are only loaded, transformed and copied by the clone constructor `0x5C7370`. ANSWER: the third and fourth vec3 are unused (probably tangent/binormal deltas from the authoring tool). CONFIDENCE: medium-high (no consumer found in the morph class; Ghidra field xrefs unavailable, so another reader elsewhere is not strictly excluded).
**Original bug worth reproducing:** `0x5C8360` builds the normal delta from the frame's **position** array: both `iVar1` and `iVar2` index `frame+0x34` (disassembly `005C83EC` / `005C8402`, both `+0x34`), so `obj+0x64[i] = targetPOSITION[i] - currentNormal[i]` instead of the normal target. Go: replicate if exact vertex normals during flag/grass morph blends matter; otherwise correct behaviour is invisible (normals are unnormalised and flags/grass are low-impact).

---------------------------------------------------------------------------
## Q2.29 - mount socket

ANSWER: there is no mount/rider socket; a mounted unit is one skeleton. Rider and horse bones coexist in the same `.AM3`: `joan_horse#s.AM3`, `Joan_horse_#s.AM3`, `enghorseA.AM3`, `horse_share.am3` all contain `Bip01 / Pelvis / Spine / Spine1 / Neck / Head / L,R Clavicle / UpperArm / Forearm / Hand / Finger0 / L,R Thigh / Calf / HorseLink / Foot / Toe0 / Tail / Tail1` (`horse.am3` adds Spine2, Neck1, Tail2); the `Bip01 L/R HorseLink` bones are the horse legs' root link. The horse-only mesh (`horse_body.AM1`, texture `joan-horse.tga`) and the rider mesh are skinned onto that one skeleton. Code evidence: bone-name table `0x9F7488` (looked up by `0x423220`, callers only `0x4A0160` item DBF load and `0x658EA0` script "attach item to unit bone", ending in `0x50A480`) has no horse/rider entry; `+0x1E2/+0x1E6/+0x1EA` is a generic intrusive child list (parent `+0xA8` head / `+0xA4` tail; `0x43EDB0` unlinks, `0x54FB20` unlinks all) used for attachments, with `unit+0x1BD/+0x1BF` = right/left-hand item recno; unit class `HORSE = 2` (`0x525080`) with `HORSE_*` actions. Script ids: `set_unit_ride_horse = 0x61`, `get_unit_riding_recno = 0x62`, `get_unit_horse_recno = 0x63`, `set_unit_ride_cart = 0x64` (table at `0xA1B8CC`, dispatched by id) only link records. CONFIDENCE: high for "no socket"; the skeleton contents were read directly from the shipped `.AM3` files.
GO: render mounted units as a single skinned model with the combined skeleton; animate with the `H_*` / `HORSE_*` actions; no attach transform.
