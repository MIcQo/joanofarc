# i12 - .SAV section 3 (world array): complete format and a template-free recipe

Method: text dump via `.claude/skills/ghidra-decompile/scripts/dq.py` (no live Ghidra), the 3 retail saves read-only from `/Volumes/WDBLACK/Wars and Warriors - Joan of Arc/SAVE/` (`Mission1-AutoSave.SAV`, `Mission2-AutoSave.SAV`, `joan0000.SAV`), and the stage's own text files in `MAP\scenarioN\` (`S?L1w.wor`, `<node>.stg`). Scratch scripts (not shipped): `/private/tmp/claude-501/s/253830098305/scratchpad/i12/{p,w,synth3,all}.py` (parser, synthesizer, diff). Addresses are VAs. Confidence: [C] code read + constants/bytes resolved, [S] strong (code + all retail bytes agree), [H] inferred, [?] unknown.
Builds on i11 §5 (which declared section 3 "no template-free recipe") and g6 (framing). **This report closes that gap: the whole section is derivable from the stage's `.wor` + node `.stg` files, and a Python synthesizer built from this recipe reproduces all 3 retail section-3 byte streams exactly (555 / 729 / 729 bytes) except fields the loader provably overwrites.**

## 0. Surprises (read first)
1. **Section 3 holds no live game state at all.** It is the *world/terrain node table* (one world, N "nodes" = map tiles). Units, items, doors, projectiles, weather, territories, triggers are in other sections. Everything inside is either (a) derived from `MAP\<dir>\<world>w.wor` + each node's `<node>.stg` header, or (b) a runtime pointer/counter that the reader zeroes or re-allocates. [C]
2. i11's "scene parts" (0xAC items) are the **`CreateNode` blocks of the `.wor` file**: name = `NodeName`, bounds = node centre/size x32. Its "sector counts" (`+0x68`, `+0x7C`) are **allocation capacities** of growable arrays that the node streamer refills, not data. i11's unresolved `e+0x62`, sub `+0x24/+0x28/+0x4C/+0x50/+0x6C`, item `+0x50/+0x64/+0x68/+0x7C` are all resolved below (ignored or derived). [C]
3. The 0xD5 "sub" record is **discarded by the loader** (only its first 0x18 bytes survive the read, then the object is deleted and rebuilt by `0x49AE00`). It may be written as all-zero except 4 bound floats. [C]
4. **`e+0x60 = 1` ("nodes already created") is load-critical.** If it were 0 the loader would re-parse the `.wor` through `0x442D30 -> 0x54A6C0 -> 0x47AD40 -> 0x439FF0`, which also re-runs `<node>_UNI` (`0x558890` CreateUnit) and `_PLA` = duplicate units/places. So the node list must be written and `+0x60` must be 1 (as retail). [C]
5. Streaming does the rest: the reader forces every node `+0x43 = 0` (unloaded); `0x41EA60` then calls `0x547630` which stream-loads the nodes inside the camera box via `0x4329E0 -> 0x4F2F80` (reads `.pfd`, `.trk`, `.cm`, `.stg`, `.gri`, `.por`). Nothing from the save's heavy fields is used. [C]
6. Mission number != world directory: `scenario\scenario_0N.scr` `WorldFileName` gives M1 `scenario1\S1L1w`, M2 `scenario3\S3L1w`, M3 `scenario2\S2L1w`, M4 `scenario4\S4L1w`, M5 `scenario5\S5L1w`, **M6 `scenario5\S5L1w` again** (script `S9L1`), M7 `scenario7\S7L1w`, M8 `scenario6\S6L1w`. Every mission has `StepNo 1` only (one stage; no retail script calls `change_scenario_step`), so section 3 is always 1 slot. All 7 `.wor` files have `HD:0` on every node and every `CreateNode` is square (WIDTH == LENGTH). [C by data]

## 1. Functions
| Role | Address | Notes |
|---|---|---|
| section writer (world array) | `0x4854C0` | `put_long(arr+0x2E); put_long(arr+0x32); put_long(slotCount=0x417AD0)`; per recno 1..n: empty -> `put_short(0)` else `put_short(1)` + elem writer; then free-list trailer `0x585B40` |
| elem writer | `0x485070` | `rec[0x92] e`; `if e[+0x6E]!=0: rec[0xD5]` (`0x484AD0`); `repeat e[+0x72]: rec[0xAC]` (`0x484E00`) |
| section reader | `0x4855B0` (called from `0x4735C0` line 93) | reads the 3 longs; per slot short 0 -> empty slot (`0x584BD0`), else `new 0x92` (ctor `0x41EA20` = memset 0) + elem reader + `0x5857A0` (insert); after the loop: `if arr[+0x32]!=0: arr[+0x36] = 0x420240(arr[+0x32])` (current-world pointer = global `DAT_00A45F3E`); free-list reader `0x585BB0` |
| elem reader | `0x485130` | `rec[0x92]` (`0x5873A0`); `0x485450` zeroes `+0x6A,+0x7E,+0x8E,+0x86,+0x8A`; if `+0x6E!=0`: read `rec[0xD5]` into a stack object (ctor `0x5E9A00`), `0x484B60` zeroes its pointer fields, `new 0xD5` + ctor, **copy only the first 6 dwords (0x18 bytes)**, `0x5EF730(1)`, delete the stack object; then alloc `+0x7A`,`+0x82` = `e[+0x76]*4` bytes each; `n = e[+0x72]; e[+0x72]=0`; repeat n: `0x547BF0(1)` (append node; ctor `0x41B5C0` = memset 0xAC, `node[0] = world`), `0x548600(idx)`, node reader `0x484E40`, `node[+0x43] = 0` |
| node reader | `0x484E40` | keeps `node[0]` (world ptr) across the read, reads `rec[0xAC]`, allocs `+0x6C = [+0x68]*4`, `+0x70 = [+0x68]*0x21`, `+0x74 = [+0x7C]*0x74` (debug allocator `0x58E7B0`, fills 0xEE, size 0 is legal), then `0x484F50` zeroes `+4,+0x54,+0x58,+0x5C,+0x60,+0x78,+0x84..+0xA8 (10 dwords),+0x64` |
| world create (new mission) | `0x44E8C0(kind,name,name2,bounds*)` from `0x41C810` | fills name, bounds from `.wor` CreateGrid, territories from `.ret` |
| world load after SAV | `0x41EA60` lines 367-430 | see §3 |
| scene/PFD/node-list build | `0x49AE00` -> `0x442D30` | allocs fresh `+0x6E` object and `+0x6A` PFD; parses `.wor` only if `e[+0x60]==0` |
| node creation from `.wor` | `0x54A6C0` (CreateNode -> `0x47AD40`, CreateWater -> `0x553AA0`) | defines node bounds, name, `+0x44/+0x48` |
| node stream-in | `0x547630` -> `0x4329E0` -> `0x4F2F80` | per node files; calls `0x44E5F0(stg,1)` which re-reads grid dims |
| node unload | `0x42AC40` | |
| unit-to-world link | unit reader `0x47DE30` line 138: `put_short` world recno (= `e+2`) -> `0x420240` -> `unit+0x335`, then `0x4FED00`, `0x4FEDF0(x,y,z)` (node by position) | so `e+2` must stay equal to the slot (1) and node bounds must be right |

Framing: `.SAV` records are `u16 len + payload` (reader `0x5873A0` accepts a different saved length: copies `min`, skips the rest, zero-pads; Go writes exact sizes). `put_long`/`put_short` are raw 4/2-byte LE. Free-list trailer is `put_long(0)` (n=0) in all 3 files.

## 2. Layout tables
### 2.1 Stream
```
u32 arr+0x2E   = 1            (non-zero = "array owns worlds"; 0x561090 clears it to 0; retail 1,1,1)
u32 arr+0x32   = 1            (current world recno; reader derives arr+0x36 pointer from it)
u32 slotCount  = 1
 u16 1                        (slot 1 live)
 rec[0x92]  elem e
 rec[0xD5]  sub               (present iff e[+0x6E] != 0)
 e[+0x72] x rec[0xAC] node
u32 0                         (free list)
```
Sizes: M1 `12+2+(2+0x92)+(2+0xD5)+1*(2+0xAC)+4 = 555`; M2/joan 2 nodes = 729. [C, equals retail]

### 2.2 World element `rec[0x92]` (object offsets = record offsets; class `world.cpp`, ctor reset `0x440320`)
| Off | Size | Meaning | Source for a fresh save | Loader |
|---|---|---|---|---|
| +0x00 | u8 | "created" flag (`0x44E8C0` end: `*e=1`; dtor clears) | 1 | kept |
| +0x01 | u8 | "scene loaded" flag (`0x49AE00` sets 1, `0x4426A0` clears) | 1 (retail) | **reset to 0** by `0x41EA60` line 428 then re-set by `0x49AE00` |
| +0x02 | i16 | own recno in the world array (`0x5611B0` writes `0x417520()`); used by units (`unit+0x335` saved as this short) and minimap `0x715D50(e+2)` | 1 | kept, **used** |
| +0x04 | i16 | kind (`0x44E8C0` arg 1) | 1 | kept |
| +0x06 | char[0x20]+NUL(+0x26) | world path relative to `MAP\`, e.g. `scenario1\S1L1W`; `0x44E8C0` copies stage rec `+0x00` verbatim (`...w`); `0x49AE00`/`0x41EA60` `strupr` (`0x7B1800`) the basename in place, which is why retail shows `W` | `<dir>\<UPPER basename>` (retail form) | **used** (map/PFD/minimap file names) |
| +0x27 | char[0x20]+NUL(+0x47) | second copy, original case (`scenario3\S3L1w`) | stage rec `+0x00` | kept |
| +0x48 | f32 | bounds minX | 0.0 | **used** (`0x72D6F0` etc.) |
| +0x4C | f32 | minY | 0.0 | used |
| +0x50 | f32 | minZ | -5000.0 (`0xC59C4000`) | used |
| +0x54 | f32 | maxX = `X<<11` from `.wor` `CreateGrid X` | see §4 | used |
| +0x58 | f32 | maxY = `Y<<11` from `.wor` `CreateGrid Y` | see §4 | used |
| +0x5C | f32 | maxZ | 5000.0 (`0x459C4000`) | used |
| +0x60 | u8 | **nodes already created** (`0x54A6C0` end sets 1) | **1** | tested by `0x442D30`: 0 means re-parse `.wor` + re-run `_UNI/_PLA` (duplicate units) |
| +0x61 | u8 | minimap bitmap-set loaded flag (9-byte object `+0x61..+0x69`, ctor `0x620A20`) | 0 | **zeroed** by `0x41EA60` line 372 |
| +0x62 | i32 | bitmap count in that object (retail 8 / 13 = layers of the minimap `INTERFAC` resource) | 0 | **zeroed** (line 370) then rebuilt by `0x620A50(name)` |
| +0x66 | ptr | bitmap array (`0x38`/entry) | 0 | **zeroed** (line 371) |
| +0x6A | ptr | PFD object (`0x664FD0`, 0x38 B) | 0 | zeroed by reader `0x485450` |
| +0x6E | ptr | sub object (see 2.3); **only the "non-zero" test is read from the file** | any non-zero (retail pointer) | deleted + zeroed by `0x41EA60` (`0x4201F0(1)`), rebuilt by `0x49AE00` |
| +0x72 | i32 | node count | N (nodes in `.wor`) | **used** (record count; reset to 0 and re-counted by `0x547BF0`) |
| +0x76 | i32 | node array capacity (`0x547BF0` grows by `count+0x10+k` when full) | 17 (retail) | alloc size of `+0x7A/+0x82` only |
| +0x7A | ptr | node pointer array | 0 | reallocated |
| +0x7E | ptr | | 0 | zeroed |
| +0x82 | ptr | second node-sized array | 0 | reallocated |
| +0x86,+0x8A,+0x8E | ptr | | 0 | zeroed |
Retail bytes outside these (e.g. `+0x03`) are 0.

### 2.3 Sub record `rec[0xD5]` (object `0x5E9A00`, a renderer-scene wrapper; only the first 6 dwords are kept, and then the whole object is deleted)
`+0x00..+0x07` 0 (no vtable: memset ctor); `+0x08..+0x17` = 4 floats {-5000, maxX, maxY, 5000} (= `e+0x50,+0x54,+0x58,+0x5C`; verified in all 3 files); **everything from `+0x18` is dead** (retail: counts 0x105/0x108 or 99/104, `+0x20=1`, `+0x4C=3`, `+0x50=8`, `+0x6C=1`, heap pointers; `0x484B60` zeroes pointer fields). Write zeros from `+0x18`. [C] (`0x485130` copies 6 dwords; `0x41EA60` deletes the object before `0x49AE00` builds a new one). Alternative `e+0x6E=0` (omit the record) is untested; retail-identical shape is lower risk.

### 2.4 Node record `rec[0xAC]` (class created by `0x41B5C0`; fields set by `0x439FF0`/`0x47AD40`/`0x44E5F0`/`0x4F2F80`)
| Off | Size | Meaning | Fresh value | Loader |
|---|---|---|---|---|
| +0x00 | ptr | owning world | 0 | **restored by reader** (`0x484E40` keeps the freshly set value) |
| +0x04 | ptr | | 0 | zeroed |
| +0x08 | 6 x f32 | node bounds {minX,minY,minZ,maxX,maxY,maxZ}; `0x439FF0` copies 24 bytes from the CreateNode box | see §4 | **used** (`0x429090` spatial lookup, unit link `0x4FEDF0`, minimap `0x72D6F0`, streaming `0x547630`) |
| +0x20 | char[0x20] | `NodeName` (`S1L1`, `S3L1_2`); `+0x40` NUL | NodeName | **used** (file names `<dir><name>.stg/.pfd/...`) |
| +0x43 | u8 | stream state 0 unloaded / 1 loaded / 2 pending load / 3 pending unload | 0 | **forced 0** by `0x485130` line 79 |
| +0x44 | i32 | world offset X added to every local coordinate in `.por`/`.pfd` (`0x559470`: `x + *(item+0x44)`) = `ftol(minX)` | int(minX) | used |
| +0x48 | i32 | offset Y = `ftol(minY)` | int(minY) | used |
| +0x4C | u16 | grid width (cells of 64 world units) = node `.stg` `CreateGrid X` | 256 / 220 | used by `0x4F2F80` grid alloc (before `0x44E5F0` re-reads it) |
| +0x4E | u16 | grid height = `.stg` `CreateGrid Y` | same | used |
| +0x50 | u32 | constant 4 in all 5 retail nodes; no reader found | 4 | ? (keep 4) |
| +0x54..+0x60 | 4 x ptr | PFD, PFD-m, TRK, CM objects | 0 | zeroed, rebuilt by stream-in |
| +0x64 | i32 | count of scene-sector + water handles = `#CreateSceneSector + #CreateWater` in the node `.stg` (verified 261 = 256+5, 50 = 49+1, 49 = 49+0) | 0 (retail = live count) | **zeroed**, refilled by `0x42B270` |
| +0x68 | i32 | capacity of the `+0x6C/+0x70` arrays; `0x42B270` grows by 0x100 when `cap <= count` | `(n/0x100+1)*0x100` with n above (512/256/256 verified) | alloc size (`4*cap`, `0x21*cap`) |
| +0x6C | ptr | handle array | 0 | reallocated |
| +0x70 | ptr | name array (0x21 B each) | 0 | reallocated |
| +0x74 | ptr | `.por` record array (0x74 B each, `0x560C70`) | 0 | reallocated |
| +0x78 | i32 | live `.por` record count (retail 13 / 23 / 0; not explained by the `.por` counts 9/19/0) | 0 | **zeroed**, refilled |
| +0x7C | i32 | capacity of `+0x74` array (grows +8 when `cap==count`) | 0 (`malloc(0)` legal; retail node S3L1_2 has 0) | alloc size |
| +0x80 | i32 | number of `.gri` region names (`0x4F6EB0`) | 0 | rewritten by the node load before use (`0x465A20` also guards on `+0x84!=0`) |
| +0x84..+0xA8 | ptr | region name table, region grid, unit/object/facility list heads (node-owned linked lists: unit next at `unit+0xAE`, etc.) | 0 | **zeroed**; lists rebuilt when units are re-linked by position |

## 3. How the original loader consumes section 3 (`0x41EA60`)
1. `0x477E80` reads all sections; section 3 builds the world and `arr+0x36` (current world).
2. After the VM parse: `0x70E1D0`; name = `strupr(strrchr(world+6,'\\')+1)`; `world+0x62 = world+0x66 = 0; world+0x61 = 0`; `0x620A50(name)` loads the minimap bitmap resource; `0x715D50(world+2)` builds the minimap.
3. `0x4A5970, 0x689D00, 0x4876D0, 0x464600(0), 0x464600(A58057), 0x41BA00` (renderer/physics clears); free `world+0x6A` (`0x4201A0`) and `world+0x6E` (`0x4201F0`) and zero them; `world+1 = 0`.
4. `0x49AE00` (world setup): new sub object, `0x442D30` (PFD from `MAP\<name>.PFD`; **`.wor` re-parse only when `e[+0x60]==0`**), minimap again, light/sky objects, `0x4A5020(name, sub)`, then `world+1 = 1`.
5. `0x444E70` re-parses the `.wor` for `CreateWater` only (so water volumes come from the file regardless of the save), `0x547630(box,box,1)` stream-loads the nodes in the camera box (state byte 0 -> 1) and pending nodes later during play.
6. Units re-link by saved world recno (`e+2`) and position (§1 last row).

## 4. Synthesize section 3 from typed Go state (recipe)
Inputs (all already loaded by `internal/world.LoadWorld`: `World.Name` = `scenario3\S3L1w`, `World.Def` = parsed `.wor`; plus each node's `.stg` `CreateGrid` and scene-sector/water counts):
1. `dir = prefix before '\'`, `wor = MAP\<Name>.wor`. `CreateGrid X,Y` -> `gw,gh`. `CreateNode` blocks in file order -> nodes (order matters: slot order = file order, S3: `_1` then `_2`; S5 order is `_1,_2,_3,_6,_4,_5,...`).
2. Header: `put_long(1)`, `put_long(1)`, `put_long(1)`, `put_short(1)`.
3. Elem (0x92 zero-init): `e[0]=1; e[1]=1; i16(e+2)=1; i16(e+4)=1`; `e+6` = `<dir>\` + upper(basename) (NUL padded, 0x20 max), `e+0x27` = Name as given; f32 at `+0x48..+0x5C` = `{0,0,-5000, gw<<11, gh<<11, 5000}`; `e[0x60]=1; e[0x61]=1` (loader zeroes `+0x61`; keep 1 like retail); `u32(e+0x6E)=` any non-zero marker (Go `NewWorldElem` uses 1); `u32(e+0x72)=N; u32(e+0x76)=17`; rest 0 (this includes `+0x62/+0x66`: retail 8/13 and a heap pointer, ignored).
4. Sub (0xD5 zero-init): f32 at `+8..+0x17` = `{-5000, gw<<11, gh<<11, 5000}`.
5. Per node, for `CreateNode` keys `X,Y,WIDTH,LENGTH` (HD is 0 and every node square in all retail data; if non-zero `0x47AD40` uses the rotated box with half-extents `|f(a)|*W/2 + |g(a)|*L/2` (f=`0x7B24B4`, g=`0x7B2404`; which is cos/sin and which of WIDTH/LENGTH sits on which axis are [H]: the decompile hides the x87 op and every retail node has WIDTH==LENGTH), angle = HD degrees x pi/180): `cx=X*32, cy=Y*32, w=WIDTH*32, l=LENGTH*32` (float32), bounds `{cx-w/2, cy-l/2, -5000, cx+w/2, cy+l/2, 5000}` at `+8`; name = `NodeName` at `+0x20`; `i32(+0x44)=int(minX), i32(+0x48)=int(minY)`; `u16(+0x4C)=stg.CreateGrid.X, u16(+0x4E)=stg.CreateGrid.Y` (from `MAP\<dir>\<NodeName>.stg`, **not** `NodeFile`); `u32(+0x50)=4`; `n = count(CreateSceneSector)+count(CreateWater)` in that `.stg`; `u32(+0x68) = (n/0x100+1)*0x100`; everything else 0 (including `+0x43`, `+0x64`, `+0x78`, `+0x7C` = 0 is legal; `+0x7C = 0`).
6. Trailer `put_long(0)`.
Every number in steps 3-5 is derived from game files; no retail bytes are copied. Defaults for unmodelled fields = 0 (all ignored/zeroed/reallocated by the loader as tabulated).

Go spec: add `savecompat.SynthesizeWorldSection(name string, def *resources.WorldDef, nodeStg func(node string) (gridX, gridY, nSectors, nWater int)) *WorldArraySnapshot` filling `WorldSlot{Live:true, Elem, Sub, Items}`; reuse `NewWorldElem`/`MarshalWorldSection` (record sizes and the `+0x6E`/`+0x72` grammar already match). The Go side currently only has `NewWorldElem` (sub flag, count, cap 17) and no bounds/name/nodes.

## 5. Validation against the retail saves (byte-for-byte)
Synthesizer = §4 applied to `scenario1\S1L1w` (M1 autosave) and `scenario3\S3L1w` (M2 autosave, joan0000). Compared with the parsed retail section 3, masking only the loader-overwritten fields (`e+1`, `e+0x61..+0x71`, `e+0x7A..`; node `+0..+7`, `+0x43`, `+0x54..+0x64`, `+0x6C..+0xAC`):
| File | total bytes retail / synth | elem outside mask | sub first 0x18 | nodes | node diffs outside mask |
|---|---|---|---|---|---|
| Mission1-AutoSave | 555 / 555 | 0 | equal | 1 (S1L1) | 0 (incl. `+0x68`=512, `+0x4C`=256x256) |
| Mission2-AutoSave | 729 / 729 | 0 | equal | 2 (S3L1_1, S3L1_2) | 0 (`+0x44/+0x48` = (0,0),(0,14080); `+0x68`=256) |
| joan0000 | 729 / 729 | 0 | equal | 2 | 0 |
Extra consistency: `+0x64` = sector+water counts (261/50/49) match `.stg` counts; `+0x7C` caps 16/24/0 are allocation hints only (growth when `cap==count` -> +8; the 0 case is live in retail) and the recipe writes 0.

Predicted section 3 per mission (synthesizer run on every mapped world; all `.wor`/`.stg` parse; only M1-M3 validated against retail bytes):
| Mission | World | Nodes | Section 3 bytes | Notes |
|---|---|---|---|---|
| 1 | scenario1\S1L1w | 1 (S1L1, grid 256, cap 512) | 555 | validated |
| 2 | scenario3\S3L1w | 2 (S3L1_1, S3L1_2, grid 220) | 729 | validated (M2 autosave, joan0000) |
| 3 | scenario2\S2L1w | 2 (S2L1 min (16384,0), S2L1_2 min (0,0), grid 256) | 729 | world 32768x16384 |
| 4 | scenario4\S4L1w | 4 | 1077 | 32768x32768 |
| 5 | scenario5\S5L1w | 10 (grid 220; file order `_1,_2,_3,_6,_4,_5,...`) | 2121 | 32768x81920 |
| 6 | scenario5\S5L1w | 10 | 2121 | same world as M5 |
| 7 | scenario7\S7L1w | 5 | 1251 | 65536x32768 |
| 8 | scenario6\S6L1w | 8 | 1773 | 98304x49152 |

## 6. Q&A in the requested format
**Q1. Writer/reader addresses and framing?** ANSWER: writer `0x4854C0` (elem `0x485070`, sub `0x484AD0`, node `0x484E00`), reader `0x4855B0` (elem `0x485130`, node `0x484E40`, zeroing `0x485450/0x484F50/0x484B60`); framing §2.1. CONFIDENCE [C]. EVIDENCE decompiles above; 3/3 files parse to the exact end.
**Q2. Which parts are terrain/stage derived vs live state?** ANSWER: 100% stage-derived (name, bounds, node list, grid dims, capacities) or runtime pointers; zero live state (units/items/projectiles/weather/doors/territories/triggers live in sections 4, 8-13, 16, 18, 19). CONFIDENCE [C]. EVIDENCE §2, §5 (synth equals retail).
**Q3. Pointer/handle fields and re-linking?** ANSWER: world ptr in each node is re-set by the reader; node pointer arrays re-alloc'd by capacity; node-owned lists (`+0x84..+0xA8`) rebuilt from unit/object readers via recno `e+2` + position; sub/PFD/minimap objects rebuilt by `0x49AE00`/`0x620A50`. CONFIDENCE [C]. EVIDENCE `0x484E40`, `0x484F50`, `0x41EA60`, unit reader `0x47DE30`.
**Q4. Size fields/checks?** ANSWER: no checks. `e+0x72` is the record count (framing), `e+0x76`/node `+0x68`/`+0x7C` only size allocations (any value works because `0x547BF0`, `0x42B270`, `0x560C70` grow on demand and `0x58EB30` accepts NULL/0). CONFIDENCE [C] code, [S] "any value" (retail has cap 0 for `+0x7C` and 17 for `e+0x76`). 
**Q5. Per-mission variation?** ANSWER: slot count always 1; node count/names/bounds/grid come from the mission's `.wor`/`.stg`; world path and grid from the stage record. CONFIDENCE [C].
**Q6. Fields read vs ignored?** ANSWER: used: `e+2,+4,+6,+0x27(+0x48..+0x5C),+0x60,+0x6E(non-zero test),+0x72,+0x76(alloc)`; node `+8..+0x1F,+0x20,+0x44,+0x48,+0x4C,+0x4E,+0x68,+0x7C`. Zero/ignored: `e+1,+0x61..+0x69,+0x6A,+0x7A..+0x8E`, sub `+0..+7,+0x18..`, node `+0,+4,+0x43,+0x50?,+0x54..+0x64,+0x6C..+0x78,+0x80..+0xAB`. CONFIDENCE [C].

## 7. Unknown / risk
- Nothing was run in the original: "loads in the original" is proven only by code reading plus byte-identity with retail on the three maps. Highest-risk assumption: stream-in (`0x4F2F80`) fully rebuilds a node from files, so the zeroed runtime fields are safe. Supported by the fact that retail saves have those pointers zeroed by the reader anyway (heap pointers in a file are meaningless). [S]
- `e+0x6E`: retail-shaped record written; the `e+0x6E=0` variant is untested. [H]
- Node `+0x50` (constant 4) has no located reader; kept at 4. [?]
- `e+0x62` 8/13 = minimap bitmap count (derived from the `INTERFAC` resource, ignored); not reproduced. [S]
- `HD != 0` bounds and the WIDTH/LENGTH axis assignment are [H] (all 7 worlds HD 0, square nodes; `0x7B24B4/0x7B2404` are x87 wrappers whose op the decompile hides). Irrelevant for shipped data.
- Worlds other than the current one (`change_scenario_step`, multi-slot arrays with `e+1=0`, no sub, nodes unloaded) are not exercised by retail scripts and not specified. [?]
- Mission 8 maps to `scenario6\S6L1w` (no `scenario8` dir); M6 shares M5's world. Both synthesize like the others but have no retail save to diff.
- Unit `unit+0x335` and node-owned lists depend on correct bounds; a node whose bounds do not contain a unit leaves that unit unlinked (section 13 concern, not 3).
