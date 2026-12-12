# i39 - saves and render leftovers of i35

Scope: the "not reached" list of `i35-render-saves-audio.md` (section 6 there). Nothing settled by i35 is repeated. Sources: text dump (`dq.py`), raw disassembly (`dis.sh`) for every x87/`__ftol` argument quoted, raw image bytes for vtables and constants, the shipped `SAVE\*.SAV`, `item\DYNGRASS.RES` and `Resource\texteff.res` (read-only), and the exports of `v3d_87.dll` for the matrix conventions.

Offsets written `obj+0xNN` are object offsets; `raw+0xNN` are offsets inside the saved record. Clocks: `DAT_00A500B6` real frame ms, `DAT_00A500BE` scaled frame ms, `DAT_00A500BA` game clock ms.

---

## 1. Saves

### 1.1 Section 10 (items): class readers, stale bytes, destructible state

**ANSWER.** Destructible state is saved. Every item class is `base record + class tail`, and both are written raw.

Reader `0x4820D0` switches on the slot's class short and calls the class virtual reader (`vtbl+0x74`), which is always `0x481CD0` (base) followed by one `read_rec(obj+0xC2, tailSize)` and the class fix-up (`vtbl+0x78`):

| Class | Object size | vtable | Reader | Tail size | Fix-up after load |
|---|---|---|---|---|---|
| 1 (gate, `i_gate.cpp`) | 0xDB | `0x9D388C` | `0x4814D0` | 0x19 | `0x481540`: `+0xD3 = 0`, `+0xD7 = 0`; state `+0xD1`: 2 -> 0, 3 -> 1 |
| 2 | 0xCE | `0x9D3AB4` | `0x481620` | 0x0C | none |
| 3 | 0xCE | `0x9D397C` | `0x481710` | 0x0C | none |
| 4 (wall/tower, `i_wall.cpp`) | 0xEF | `0x9D3C88` | `0x481AD0` | 0x2D | `0x481B40`: `+0xD2`, `+0xDA`, `+0xE7`, `+0xEB` = 0 |
| 10 (container) | 0xCD | `0x9D37CC` | `0x4812F0` | 0x0B | none |
| 13 (0x0D, named trigger) | 0x107 | `0x9D3BEC` | `0x4819E0` | 0x45 | none |
| 14 (0x0E) | 0xCE | `0x9D3B50` | `0x481800` | 0x0C | none |
| 18 (0x12) | 0xC2 | `0x9D3A18` | `0x4813E0` | 0 (see below) | none |
| any other | 0xC2 | `0x9D3D78` | `0x481CD0` | none | none |

Class 18 calls `read_rec(obj+0xC2, 0)`. In prefix mode that still consumes the u16 length prefix (value 0), so a class 18 item is followed by two zero bytes that the default class does not have.

Base reader `0x481CD0`: `rec[0xBE]` into `obj+4`; short `L`; when `L != 0` a `rec[L]` model path, resolved to a type id (`0x4A36C0`) and stored at `obj+0x0A`; when `obj+0xA2 != 0` a new 0x52 object is read by `0x481140` (`rec[0x12]` + `rec[0x40]`, fix-up `0x481220` zeroes sub `+0x3A..+0x4E` (6 dwords), and when sub `+0x36 != 0` a short id resolved through `0x420240`); then `0x481ED0`; when `obj+0xA6 != 0` a short id resolved through `0x420240`, then `0x4994B0` and `0x41FF50(obj+0x56, +0x5A, +0x5E)`.

Stale bytes of the base record, zeroed by `0x481ED0` (object offset, raw offset = object - 4):

| Object | Raw | Type | Meaning |
|---|---|---|---|
| `+0x82` | `0x7E` | u8 | model shown flag |
| `+0x83` | `0x7F` | u8 | |
| `+0x84` | `0x80` | u16 | |
| `+0x86` | `0x82` | ptr | model actor (recreated on stream-in) |
| `+0x8A`, `+0x8E` | `0x86`, `0x8A` | ptr | secondary actors |
| `+0xAA .. +0xBE` | `0xA6 .. 0xBA` | 6 x u32 | runtime pointers |

Presence pointers (non-zero means a sub-record follows, value replaced): `obj+0xA2` (raw `0x9E`), `obj+0xA6` (raw `0xA2`), and in the 0x52 sub-object `+0x36`.

Not reset: the two tower-fire emitter ids `obj+0x96` / `obj+0x98` (raw `0x92` / `0x94`). `0x54FFD0` creates the emitters only when `+0x96 == 0`, so after a load the per-message path finds a stale non-zero id and creates nothing; the fire comes back only through the model-creation path `0x490110`, which overwrites both ids without testing them.

Destructible fields:

| Field | Gate (class 1) | Wall/tower (class 4) |
|---|---|---|
| HP (i32) | `obj+0xC2` (tail +0x00) | `obj+0xC6` (tail +0x04) |
| max HP (i32) | `obj+0xC6` (tail +0x04) | `obj+0xCA` (tail +0x08) |
| type copy | `+0xCE` u8 = type `+0x66` | `+0xCE` i32 = type `+0x67` |
| state | `+0xD1` u8: 0 closed, 1 open, 2 closing, 3 opening, 4 close requested (`0x48C4D0`) | `+0xE2`, `+0xE4` i16 flags, `+0xE6` u8 invulnerable |
| runtime only | `+0xD3` count, `+0xD7` pointer (`i_gate.cpp` allocation) | `+0xD2` fading old model, `+0xD6` its stage, `+0xDA` second fading model, `+0xDE` its stage, `+0xE7`, `+0xEB` |
| damage level | base `obj+0x52` (raw `0x4E`), i32 stage, counts down | same |

The damage level is the base field `obj+0x52`, so it is saved with every class. The model swap is not saved: the model pointer is zeroed and the model is rebuilt for the saved stage on stream-in. A gate caught mid-animation is loaded in its start state (2 -> 0, 3 -> 1).

This closes the open note of FACTS "i30b: tower fire ... OPEN: this +0xC6 HP on class 1 conflicts with the h3 labels": `0x54FFD0` and `0x490110` are methods of the class 4 vtable (`0x9D3C88`), where HP is `+0xC6`. Gates keep HP at `+0xC2` (`0x48C8C0`, `0x48C360`). No conflict.

Other tails: class 10 `+0xC2` i16 content type, `+0xC4` level, `+0xC9` u8 remove flag (i30a); class 13 `+0xC2` char[0x41] target name, resolved once into `+0x103` (i32 recno) and then cleared (`0x479270`); class 14 `+0xC2` i32 set to 1 at init (`0x491B70`).

**CONFIDENCE.** [C] for the table, base reader, fix-ups and field offsets. Verified on the three shipped saves (section index 10, parsed to the last byte with these sizes): 67 / 246 / 246 live items, classes {1, 2, 3, 6, 10, 17, 20}; all eight gates have HP == max HP (300 or 1500) and stage 1; gate 19 has `+0xD1 = 1` in `joan0000` and `3` in `Mission2-AutoSave` (a gate saved while opening); gate 79 carries `+0xD3 = 4` and a heap pointer in `+0xD7`; raw `0x7E`, `0x82`, `0xA6`, `0xAA`, `0xAE`, `0xB2` are non-zero in most records, so the stale fields really hold garbage in files. Classes 4, 13, 14 and 18 do not occur in the samples: [C] from code only. [S] for the gate state names.

**Go spec.** `internal/savecompat/items.go`:
- `DefaultItemExtraSizes` lacks classes 13 (0x45), 14 (0x0C) and 18 (extra size 0, which still emits the 2-byte prefix); unknown classes should fall back to "base only", which is what the original default case does, instead of failing.
- Add typed accessors: gate HP/max at tail +0/+4, wall HP/max at tail +4/+8, stage at raw `0x4E`, gate state at tail +0x0F.
- When writing, emit 0 at raw `0x7E`, `0x7F`, `0x80..0x81`, `0x82`, `0x86`, `0x8A`, `0xA6..0xBD`, gate tail +0x11..+0x18, wall tail +0x10, +0x18, +0x25, +0x29; emit 1/0 for the presence pointers; write gate state 2 as 2 and 3 as 3 only if the port wants the original "snap back" on load, otherwise write the settled state.
- On load apply the same resets and rebuild models from the stage; restart tower fire from the model-creation rule (HP * 100 / max < 50, type `+0x1C == 1`, stage type != 4) and ignore the saved emitter ids.
- A byte-compare harness must mask the stale offsets above.

### 1.2 Section 9 (facilities)

**ANSWER.** Reader `0x480CE0` switches on the class short and calls `vtbl+0x58`; every class reader starts with the base reader `0x480110`.

| Class | Object size | vtable | Reader | After the base |
|---|---|---|---|---|
| 1 | 0x140 | `0x9D0780` | `0x480260` | `rec[0xC7]` at `obj+0x79` |
| 2 | 0x8E | `0x9D08F8` | `0x4804F0` | `rec[0x15]`; if tail `+0x00 != 0`: long n + n x `rec[0x0E]` |
| 3 | 0x99 | `0x9D07F8` | `0x480880` | `rec[0x20]`; lists of `rec[0x0A]` (long n + n records) for each non-zero pointer at tail `+0x00`, `+0x04`, `+0x10` |
| 16 (0x10) | 0x2F14 | `0x9D0980` | `0x480350` | `rec[0x2E9B]`; fix-up `0x4803C0` |
| other | 0x79 | `0x9D0A80` | `0x480110` | nothing |

Base `0x480110`: `rec[0x75]` at `obj+4`; `0x4801D0` zeroes `obj+0x71` and `obj+0x75` (raw `0x6D`, `0x71`); when `obj+0x6D != 0` (raw `0x69`) it is cleared, a short id is read, the load fails if `0x456CA0(id)` is non-zero, otherwise the place is fetched (`0x456C70`) and attached (`0x4C39D0`).

Class 16 fix-up: `obj+0x2F10 = 0` (tail +0x2E97, pointer), a new 0x37 billboard object is built by `0x46BA20` and stored there, then `obj+0x2F0E = 0` and `obj+0x2F0F = 0` (tail +0x2E95, +0x2E96). The list pointers of classes 2 and 3 are presence flags and are replaced by new arrays (`0x5843D0`).

**CONFIDENCE.** [C] (code). The samples only hold classes 1 and 2 (already validated by the Go tests).

**Go spec.** `DefaultFacilityWriters` in `facilities.go` maps only 1 and 2. Add 3 -> `FacilityWriterExtra20`, 16 -> `FacilityWriterExtra2E9B`, and make every other class base-only instead of an error. Write 0 at raw `0x6D`, `0x71`, class 16 tail +0x2E95..+0x2E9A, and 1/0 for raw `0x69` and the list pointers.

### 1.3 Fog-of-war mask

Unchanged from i35 3.4: not saved, rebuilt every world tick. None of the item or facility readers touches the minimap. [S].

### 1.4 News record (section 6, 0x52 bytes)

**ANSWER.** Records are built in the static template `0xA39E20` by `0x4B9A90(kind, sub, nationA, nationB)` and appended when the array's enable byte (`array+0x1F`) is set; at 2000 entries the oldest is dropped.

| Offset | Type | Field |
|---|---|---|
| `+0x00` | u8 | kind |
| `+0x01` | u8 | sub-kind (always 0 from the creators) |
| `+0x02`, `+0x03` | u8 | colour of nation A / nation B (`0x4B4120`) |
| `+0x04`, `+0x08` | i32 | nation A / B record `+0x0C` |
| `+0x0C`, `+0x10` | i32 | nation A / B recno (0 = none) |
| `+0x14` | i32 | day stamp `DAT_00A47BB0`; shown while `stamp + 60 > today`, at most 5 lines |
| `+0x18` | i32 | subject id (objective recno for kind 1) |
| `+0x1C` | i32 | parameter (kinds 12/13: 1 when a second party exists) |
| `+0x2C` | char[20] | name text (kinds 12/13, `0x58F050(dst, src, 1, 0x14)`) |
| `+0x41` | u8 | location type (`0x4B9C80`; 3 = unit id in `+0x42`), cleared on create |
| `+0x42`, `+0x44` | i16 | location ids |
| `+0x46`, `+0x4A`, `+0x4E` | 3 x u32 | location x, y, z |

Kinds and creators: 1 `0x4B9E20` (objective; nations from objective `+0x0E` / `+0x0F`), 5 `0x4B9EB0`, 6 `0x4B9EF0`, 7 `0x4B9F30`, 12 `0x4B9F70`, 13 `0x4BA040`, 0x30 `0x4BA170`, 0x31 `0x4BA1F0`, 0x32 `0x4BA270`. Only kind 1 (from `0x4E3D60` and `0x480FF0`) and kinds 0x30..0x32 (from the order function `0x527FB0`) have callers; 5, 6, 7, 12 and 13 are dead. The text of a kind comes from the 5-byte table at `0xA018BC` (`{handler, enabled byte}` per kind); kind 2 is shown only when `+0x0C` equals the player nation.

**CONFIDENCE.** [C] for layout and creators; not validated against data (count 0 in all samples). Bytes `+0x20..+0x2B` and `+0x40` have no writer found.

**Go spec.** Give `NewsSnapshot` records typed accessors for the table. Fresh saves keep count 0.

### 1.5 Throw-item record (section 12, 0x6C bytes)

**ANSWER.** Allocated zeroed (`0x420110`), filled by `0x507FC0`, `0x498E90` and the launch `0x5133E0`.

| Offset | Type | Field |
|---|---|---|
| `+0x00` | i32 | own recno (`0x4EA700`) |
| `+0x04` | ptr | physics body (stale, zeroed on load) |
| `+0x08` | i32 | projectile item recno (`0x49EA90`) |
| `+0x0C` | i32 | family 0..5 (action 0x0D/0x10 -> 0, 0x0E/0x11 -> 1, 0x0F/0x12 -> 2, 0x13 -> 5, 0x14 -> 4) |
| `+0x10` | i32 | looping `ARROW` sound handle (`0x494810`, only when `DAT_00A57FFB`) |
| `+0x14` | u32 | launch time on the game clock |
| `+0x18`, `+0x1C`, `+0x20` | f32 | aim vector, z forced to 0 |
| `+0x26` | i32 | hit target recno, 0 = flying, zeroed on load (corrected by i40#5.1; was "ptr, stale") |
| `+0x2A` | i32 | attacker recno |
| `+0x2E` | ptr | attacker actor body (stale) |
| `+0x32` | i32 | TL lifetime ms |
| `+0x36` | i32 | DL; family 0: `rank(0x497E10(0x10, attacker)) * DL / 100` |
| `+0x3A` | u32 | M |
| `+0x3E`, `+0x42`, `+0x46` | f32 | MXD, MND, TR |
| `+0x4A`, `+0x4E`, `+0x52` | u32 | FC, AV, GL |
| `+0x66` | ptr | stale, zeroed on load |

The projectile item's actor gets tag `actor+8` = 6, 7, 8 or 9 (family 0, 1, 2, others) and `actor+0x0C` = the record.

**CONFIDENCE.** [C] for the listed fields. [?] for `+0x24..+0x25` and `+0x56..+0x65` (no writer found in the creator, launch or init). No sample holds a live record.

**Go spec.** Add the accessors to `ThrowItem`; keep the existing `ZeroStale`. A reloaded projectile has no body pointer, so dropping in-flight projectiles on load (count 0) stays equivalent.

### 1.6 Aux CONFIG toggles (Q1.16)

**ANSWER.** CONFIG object base `0xA57FB8`. Of the bytes without a widget, five have readers:

| Offset | Default | Meaning | Reader |
|---|---|---|---|
| `+0x37` u8 | 2 | tooltip mode: 0 off; 1 = level 1 after 200 ms hover; 2 = level 1 after 200 ms and level 2 (`widget+0x15E = 2`) after 800 ms | `0x488C00`, `0x489400` |
| `+0x40` u8 | 1 | sound effects master switch: 0 stops the SFX queue and makes every play call return 0 | `0x490EB0`, `0x59EBD0`, `0x59E400`, `0x59E460` |
| `+0x7E` i32 | 0 | D3D adapter ordinal preferred in the mode search (with `+0x8E` refresh rate) | `0x5F6C00` |
| `+0x92` u8 | 1 | texture detail = search order of the texture folders: 0 `TEXTUREL, TEXTURE, TEXTUREH`; 1 `TEXTURE, TEXTUREL, TEXTUREH`; 2 `TEXTUREH, TEXTURE, TEXTUREL` | `0x608E10` |
| `+0x96` u8 | 1 | mip filter: D3DTSS_MIPFILTER = `(value != 0) + 1`, so 0 = point, non-zero = linear (trilinear) | `0x5FEC90` |

Every other listed byte (`+0x00..+0x09`, `+0x0B..+0x10`, `+0x2C..+0x36`, `+0x38`, `+0x39`, `+0x3E`, `+0x44..+0x4E`, `+0x4F`, `+0x53..+0x67`, `+0x7A`, `+0x93`, `+0x94`, `+0x95`, `+0x97`) has no direct-address reference at all in `xrefs.tsv`.

**CONFIDENCE.** [C] for the five readers. [S] that the rest are dead: a read through a computed pointer would not appear in the xref table.

**Go spec.** `config.go`: name these five fields. Honour `+0x92` in the texture resolver (folder order), `+0x96` in the sampler, `+0x40` in the SFX mixer and `+0x37` in tooltips; keep the others as opaque defaults.

### 1.7 `FADE_DUR` / `FADE_OUT` and the CRITICAL banner ramps

**ANSWER.** `FADE_OUT` (`0xA3CC98`) and `FADE_DUR` (`0xA3CD2C`) have exactly one reference each, the write in `0x51C680`. They are dead; i35 is confirmed.

The banner ramps left open by i35 (`0x45FAE0`, `t` = game clock - start, start is a double at `obj+0x2F`; `w`, `h` = sprite size; centre `(cx, cy) = (W/2, H/2 - 100)`):

1. `t <= FADE_IN1`: `p = min(t / FADE_IN1, 1.0)`; stretched rect `x1 = trunc(cx - p*1.1*w/2)`, `y1 = trunc(cy - p*1.1*h/2)`, `x2 = trunc(cx + p*1.1*w/2)`, `y2 = trunc(cy + p*1.1*h/2)`; alpha `trunc(255.0 * p)`; `(ci, ai, fi) = (0, 2, 1)`.
2. `FADE_IN1 < t <= FADE_IN1 + FADE_IN2`: `q = min((t - FADE_IN1) / FADE_IN2, 1.0)`, `s = 1.1 - q / 10.0`; rect `cx -/+ w*s/2`, `cy -/+ h*s/2` (each truncated); alpha 255.
3. Later: unscaled sprite at `(cx - w/2, cy - h/2)`, alpha 255, `(0, 0, 0)`.

Glow, with `T0 = FADE_IN1 + FADE_IN2` and `G1, G2, G3 = GLOW_IN1..3` (`0xA3CBFC`, `0xA3CBF8`, `0xA3CBF4`), each sprite centred on `(cx, cy)`, `(ci, ai, fi) = (0, 2, 0)`:
- `T0 < t <= T0+G1`: glow 1 alpha `trunc(min((t-T0)/G1, 1) * 255)`.
- `T0+G1 < t <= T0+G1+G2`: glow 1 alpha `trunc((1 - f) * 255)`, glow 2 alpha `trunc(f * 255)`, `f = min((t-T0-G1)/G2, 1)`.
- next `G3` ms: glow 2 fades out and glow 3 fades in the same way.
- after `T0+G1+G2+G3` the banner flag is cleared.

Two variants share the code: flag `obj+0x1A` draws sprite `CF` with `CFGLOW01..03`, flag `obj+0x19` draws sprite `CA` with `CAGLOW01..03`. (corrected by i40#6.2: three variants exist, `CA` / `GLOW0n` (`+0x19`), `CK` / `CKGLOW0n` (`+0x1B`), `CF` / `CFGLOW0n` (`+0x1A`); only `CA` is ever started; all sprites use layer 10 except `GLOW02` of `CA`, layer 2.)

**CONFIDENCE.** [C] for the formulas (`dis 0x45FE8E..0x4601AE`, `0x4602AE..0x460827`; constants `0x9D0680` = 1.1 double, `0x9D0670` = 2.0, `0x9D0328` = 255.0, `0x9CFC20` = 10.0, `0x9CF794` = 2.0, `0x9CFB68` = 255.0). [S] for the glow layers (the decompile shows layer 2 for the outgoing and 10 for the incoming glow) and for the meaning of the two variants (critical finish / critical attack).

**Go spec.** Implement the banner as above on the game clock, with `FADE_IN1 = FADE_IN2 = 200`. Do not read `FADE_DUR` / `FADE_OUT`.

---

## 2. Render

### 2.1 Dynamic grass (`dyngrass.cpp`): placement, wind, materials

**ANSWER.** The Go model (1024-unit sectors, private LCG) does not match. The original works on 192-unit patches, uses the gameplay RNG, merges every instance of a patch into one two-bone skinned mesh, and animates it with one global wind vector.

Resource `ITEM\DYNGRASS.RES` (`0x487D60`, `0x487F70`): one record per `Code`; each model line `path : a : b : c : d` becomes a 14-byte entry `{i16 itemType (0x4A36C0(path)); i16 a; i16 b; f32 c * pi/180; f32 d * pi/180}` (`0x9D37A8` = 0.017453292519943295 double). `a` = instances per patch at density 100, `b` = percent chance that the model is used in a patch, `c` = yaw in degrees (negative = random), `d` = tilt in degrees (0 = none).

Object (`0x4641A0`): `+0x00` f32 radius `R = max(count option, 100)` (CONFIG `+0xA0`, default 800), `+0x04` u8 enabled (CONFIG `+0x9F`), two patch arrays of `trunc(R) * 0x66` bytes (`+0x05` current, `+0x0D` next), wind offset `W` at `+0x1A9` (start (10, 0, 0)), wind velocity `V` at `+0x1B5` (0), gust `G` at `+0x1C1` (0), gust timer `T` at `+0x1CD` (0).

Per world tick (`0x464740`, called from `0x4E5FC0`), only when enabled and a terrain is loaded (`DAT_00A48CCC != 0`):

1. Grid. With camera position `(cx, cy, cz)`, cell size 64 and patch size 3 cells:
   `gx0 = ceil(floor((cx - R)/64) / 3) * 3`, `gx1 = floor(floor((cx + R)/64) / 3) * 3`, same for y. Patches are every `(gx, gy)` in steps of 3. (`0x7B32BB` = floor, control word `0x173F`; `0x7B31EC` = ceil, `0x1B3F`; `0x9D0758` = 3.0 double.)
2. A patch already in the current array is moved to the next array unchanged. A missing patch is built only while the frame budget lasts: budget = 1 per tick, or `trunc((R/192*2 + 2)^2)` when the current array holds fewer than 2 patches (first fill). Patches left in the current array are destroyed; the arrays swap.
3. New patch record (0x66 bytes): `+0x00` terrain (`0x429090`), `+0x08..+0x1C` box `(gx*64, gy*64, cz-5000)` to `(gx*64+192, gy*64+192, cz+5000)`, `+0x20`/`+0x22` i16 `gx`/`gy`, `+0x24` scene sector whose box contains the patch box (first candidate otherwise), `+0x28` actor. After generation every material of the patch gets `flags &= 0xFFFFF0FF`.

Patch generation (`0x465A20`):
- Texture vote: the terrain texture index of the 3 x 3 cells (clipped to the terrain) is counted; the most frequent index wins only if its count >= `cells / 2` (integer division); otherwise the patch stays empty.
- Grass record: name `<texture>_M<stage type DAT_00A58FA7>` first, plain `<texture>` as fallback (`0x488210`, `0x488190`), case-insensitive.
- For each model entry in file order: skip when `rand(100) >= b`; load the model on first use; `n = max(1, a * density / 100)` (density = CONFIG `+0xA4`, integer division).
- For each of the `n` instances, in this RNG order:
  1. rotation: `c >= 0, d == 0`: yaw `c + (rand(10) - 20)` degrees; `c >= 0, d != 0`: tilt `d + (rand(5) - 10)` degrees drawn first, then yaw `c + (rand(10) - 20)` degrees; `c < 0, d == 0`: yaw `rand(32) * 2*pi/32` (table `0xA38790`, built once), no tilt; `c < 0, d != 0`: tilt `d + (rand(5) - 10)` degrees first, then yaw `rand(360)` degrees. Matrix `0x60BF40(yaw, tilt)`.
  2. `x = rand(192) + patch.x0`, then `y = rand(192) + patch.y0`.
  3. `u = (x - terrain.originX) / cellW`, `v = (y - terrain.originY) / cellH`, `ci = trunc(u)`, `cj = trunc(v)`; rejected when `ci > gridW` or `cj > gridH`.
  4. `z = 0x4C7B70(u, v, ((ci + cj) & 1) == 0)`; slopes `(sx, sy) = 0x4C7100(u, v)`; rejected unless `|sx| < 0.4 * cellW` and `|sy| < 0.4 * cellH`; when `|sx| >= 0.3 * cellW` (the y test compares against the 0.4 limit and can never fire) `z -= 10.0`.
  5. merge (`0x466560`).
- All `rand(n)` are `0x590540` on the gameplay RNG object `0xA45FA8` (`dis 0x465E0C`), values `0..n-1`. Grass generation therefore advances the gameplay random sequence.

Merge and sway weight (`0x466560`): the patch actor owns one plane of type 8 (`0x5CBAF0(8, 1)`), vertex stride 0x28 `{pos f32[3]; weight f32 at +0x0C; normal at +0x10; ...}`, bone 1 set to identity. Each source vertex is transformed by the instance matrix (position and normal) and gets
`weight0 = 1 - k * (z / H)^2`, `z` = model-space height of the vertex, `H = max(1.0, highest vertex z of the model)`,
`k = 0` for `H >= 80`, `(80 - H) / 40` for `40 <= H < 80`, `H / 40` for `0 <= H < 40` (constants `0x9CFC38` = 80.0, `0x9CFF38` = 40.0).
A patch stops accepting instances above 0xCCB (3275) vertices or 0x3332 (13106) indices. Materials are the source model's materials, copied on first use and shared when equal (`0x5D5500`); no grass-specific RS, combine or pass key is written.

Wind (same tick, `dt = min(DAT_00A500BE * 0.001, 0.05)` seconds):
```
W += V * dt;  if |W|^2 > 100: W = normalize(W) * 10
acc = W * -4.38 + V * -0.15                      // 0xC08C28F6, 0xBE19999A
if T <= 0:
    if T >= -10: T -= rand01range(0, dt + 0.001) * 5.0
    else:  strong = rand(10) < 3
           mag = strong ? randf(20, 30) : randf(15, 25)
           ang = randf(0, 6.2831855)
           G = (f1(ang) * mag, f2(ang) * mag, 0)  // 0x7B24B4 then 0x7B2404, sine/cosine order not identified
           T = strong ? randf(5, 10) : randf(10, 15)
else:
    step = min(T, dt);  T -= step;  acc += G * (step / dt)
V += acc * dt
```
Then, for every patch with an actor: the translation of bone node 1 (`node+0x30..+0x38`) is set to `W`, so a vertex moves by `(1 - weight0) * W = k * (z/H)^2 * W`. All patches share the same `W`.

Distance fade per patch, `d` = planar distance from the camera to the patch centre:
- `d > R`: hidden.
- `100 < d <= R`: visible, plane flag `+0x104 = 1`, colour `ARGB(a, 255, 255, 255)` with `a = trunc((d - 100) / (R - 100) * -128.0 + 255.0)` (255 down to 127 at the edge, then it pops out).
- `d <= 100`: visible, flag 0, alpha 255.

Turning grass off (`0x464600(0)`) destroys every patch; shrinking the radius only changes `R`.

**CONFIDENCE.** [C] for the grid, budget, vote, RNG order and ranges, weight formula, wind integration and fade (`dis 0x4647DC..0x4648FC`, `0x464F1E..0x46531E`, `0x465518..0x465542`, `0x465E0A..0x466144`; constants `0x9D0748` = 64.0, `0x9D0754` = 192.0, `0x9D074C` = -128.0, `0x9CF9C4` = 100.0, `0x9CFBB8` = 0.4, `0x9CFC4C` = 0.3, `0x9CF878` = 5.0, `0x9D0750` = -10.0). Resource layout checked against the shipped `DYNGRASS.RES` (for example `grass01_M : 120 : 100 : -1 : 30`). [S] for the axis convention of `0x60BF40` (rotation about Z, then about a local axis) and for which of the two gust components is the cosine.

**Go spec.** Replace `internal/world/grass.go`:
- patches of 3 x 3 cells keyed by `(gx, gy)`, bounds and budget as above, radius from the grass-distance option, density from the density option;
- texture majority vote and `_M<stage type>` lookup;
- draw from the gameplay RNG in the exact order above (this matters for replay parity of everything else that uses that RNG);
- per-vertex sway weight `k * (z/H)^2`, one global wind state integrated on the scaled clock, displacement `weight * W`;
- alpha `255 - 128 * (d - 100) / (R - 100)` beyond 100 units, hidden beyond `R`;
- model materials unchanged, alpha-test nibble of the flags cleared.
Current Go divergences: sector size 1024, private LCG, fade band 600..1200 to zero, radius 2048, `a`/`b`/`c`/`d` uninterpreted, no wind.

### 2.2 Selection indicators

**ANSWER.** Placer `0x52B970` (unit actor creation, called from `0x442820`). When `unit+0x325 == 0` it picks the model by the unit type's body shape (`type+0x118`):

| Body shape | Model |
|---|---|
| 4, 5, 6, 9 | `select2` (`0xA47C7C`) |
| 8, 11 | `select3` (`0xA47C80`) |
| 10 | `select4` (`0xA47C84`) |
| other | `select` (`0xA47C78`) |

The item-type id is stored at `unit+0x42E`; a plain actor (`0x5AAB20`, 0x10C bytes) is created at `unit+0x325`, its node is parented to the unit actor's root node (`0x60EC70(unitActor+0x8C)`), it is added to the scene and hidden (`0x42CF20(0)`).

Show/hide `0x519250(unit, show)`: always hidden for body shapes 2 and 7 and when the unit has no actor; `show != 0` re-parents, re-adds to the scene and shows. It is called (corrected by i41#4: also through `0x452BE0` by cut-scene start with 0 and cut-scene end with 1) only from the RTS selection functions (`0x43F940`, `0x43FC90`, `0x4489C0`, `0x449B30`, `0x44AAD0`, `0x44F750`, `0x451430`, `0x451530`, `0x452BE0`). The actor is detached when the unit model changes (`0x511060`) and destroyed with the unit (`0x461F10`, `0x4F07F0`).

No function writes a material field of the indicator at any time, so the materials are the SMO loader defaults for `Slash_01.tga` with trailer tags `-1, -1` (i35 2.8). There is no animation or scaling code; the indicator inherits the unit root transform only.

**CONFIDENCE.** [C].

**Go spec.** One child node per unit, model chosen by body shape as in the table, visible only while the unit is RTS-selected and never for body shapes 2 and 7, default model material, no pulsing.

### 2.3 `.AM3` key re-basing `0x5B6B30` and runtime composition

**ANSWER.** Key layout (0x20 bytes): `{f32 time; f32 quat[4] at +0x04; f32 pos[3] at +0x14}`.

- Key to matrix `0x5B8910`: `M = quatToMatrix(q)` (`0x60C880`), then `matrix_multiply_translation(M, pos)`, which adds `pos` to row 3 (`M[3][0..2] += pos`; `v3d_87.dll 0x10002370`).
- `matrix_multiply(out, A, B)` is `out[i] = sum_k A[i][k] * B[k]`, the plain product `A * B` (`v3d_87.dll 0x100021E0`). Vectors are rows, translation is row 3, so `A` acts first.
- Re-basing, children before the bone itself, for every key of a bone that has a parent:
  `K' = M(child key) * inverse(M(parent pose at child.time))`, i.e. `matrix_multiply(out, childM, matrix_inverse(parentM))`, stored back with `0x5B8770` (time kept, quat from `0x60C840`, pos = row 3 via `0x60C310`). Because children are converted first, the parent keys are still model space when they are used.
- Parent pose at the child key time: `lower = parent.key[0]`, `upper = parent.key[1]`, `i = 1`; for each child key in order, advance while `upper.time < child.time && i + 1 < parentKeyCount`; `f = (child.time - lower.time) / (upper.time - lower.time)`; `f <= 0.001` -> lower key, `f >= 0.999` -> upper key, otherwise `0x5B8840(lower, upper, f)` = linear time, `0x60C8B0` on the quaternion, linear position. The cursor is not reset between child keys (child keys are assumed ascending). A NaN fraction (two parent keys with the same time) falls into the "lower" branch. A parent with a single key makes `upper` read one key past the array.
- Runtime composition: bones are scene nodes of 0xA0 bytes (`model+0x28`). `0x5C56D0` (once per model, guard `+0x48`) sets each bone node's parent from the `.AM3` tree (`0x60EC70`; roots get parent 0). `0x60EE60` resolves a node lazily: `world(+0x58) = local(+0x00) * parent.world`, or `world = local` without a parent; a node made dirty marks its children dirty.

So `v_model = v_bone * K'_bone * K'_parent * ... * K'_root`, and the round trip `K' * M(parent)` returns the file's model-space key exactly at key times.

**CONFIDENCE.** [C] for the maths and order (`dis 0x5B6CCC..0x5B6D0C`, DLL disassembly). [S] that `0x60C8B0` is a spherical interpolation (not opened). The i30c "runtime composition S" is now [C]. **Correction 2026-12-13 (i55 Q5):** 0x60C8B0 is now [C] (0x767EEB D3DXQuaternionSlerp).

**Go spec.** `internal/animation` has no re-basing. For libraries with an `.AM3`: build 4 x 4 row-vector matrices from each key, convert child-first with the parent search above (same thresholds and cursor behaviour), keep keys as quat + translation in parent space, interpolate and cross-fade per bone in parent space, then compose `world = local * parentWorld` in bone index order with parents resolved first. Libraries without `.AM3` stay in model space.

### 2.4 Weighted morph and lip-sync

**ANSWER.** Morph object fields: `+0x34` frame count, `+0x38` frame array (stride 0x44: `+0x34` absolute positions, `+0x3C` absolute normals, `+0x38` position deltas = MDA vec3 #3, `+0x40` normal deltas = MDA vec3 #4), `+0x40` vertex count, `+0x44` vertex index map, `+0x48` start, `+0x4C` end, `+0x50` duration, `+0x54` last update time, `+0x58`/`+0x5C` current pos/normal, `+0x60`/`+0x64` pending delta, `+0x68`/`+0x6C` base pos/normal, `+0x70` settled frame, `+0x74` target frame, `+0x78` attached `.MA`, `+0x7C` its start time. All times are on the game clock.

MDA vec3 #3 and #4 are used only by the weighted paths; the single-frame morph `0x5C8360` uses the absolute arrays.

- Instant weighted set `0x5C9120(w)`: `cur = base + sum_i w[i] * frame[i].delta`, `+0x70 = 0`.
- Timed weighted set `0x5C9350(w, start, dur)`: with `dur == 0` or `start + dur <= now` it is the instant set. Otherwise:
  1. Catch-up of a pending blend (`+0x50 != 0 && last < end`): `f = 0` when `start_old >= start`; else if `start < end_old`: `f = (start - max(last, start_old)) / dur`; else `f = 0` when `end_old < last`, otherwise `f = (end_old - max(last, start_old)) / dur`. The divisor is the NEW duration, not the old one. `cur += f * delta`.
  2. `delta = (base - cur) + sum_i w[i] * frame[i].delta` (terms with `w[i] == 0` skipped).
  3. `last = min(start, now - 1)`, `+0x70 = 0`, `+0x74 = 0`, `start/end/dur` stored.
- Per draw `0x5C8960` (from `0x5AD060`), skipped when `last == now`:
  1. an attached `.MA` is evaluated first: `0x5CB3D0(ma, morph, now - maStart, loop = 1)`;
  2. while `+0x70 == 0`: if `now < end` and `start <= now`: `cur += ((now - max(last, start)) / dur) * delta`; if `now >= end` and `last < end`: `+0x70 = +0x74`, and when that is non-zero `cur` is overwritten with the target frame's absolute arrays. A weighted blend has `+0x74 == 0`, so its last partial step is never applied here; it is only made up by the catch-up of the next timed call;
  3. write-out: positions copied to the vertex buffer through the index map. Unskinned planes: normal = `normalize(cur normal)`. Skinned planes: position transformed by the vertex's bone world matrix and normal = `normalize(transformed POSITION)`; vertex type 7: normal = `normalize(cur position)`. The last two are original defects;
  4. `last = now`.

Weights sources:
- `.MA` (`0x5CB3D0`): weight array of `morph+0x34` floats indexed by MDA frame (loader `0x5CAE80` stores each track at `frameIndex - 1`; frames without a track have key count 0 and weight 0). `t = fmod(t, duration)` when looping. Per track: `j` = last key with `key.time <= t`; none -> 0; last key -> its weight; otherwise `f = (key[j+1].time - t) / (key[j+1].time - key[j].time)`, `w = (1 - f) * key[j+1].weight + f * key[j].weight`. Non-looping with `t >= duration`: every weight is the last key's weight, read at `keys[count - 1]` without a count check (a frame without a track would read before a null array). Applied with the instant set.
- Speech script (`0x4D1BE0`): a comma-separated table, first field of a row is a time, one field per model column plus one text column (`obj+0x28`, `<comma>` is an escaped comma). A model field is `FRAME[pct]|FRAME[pct]|...`; `w[frame - 1] = pct / 100.0` (1.0 without brackets), and frame 1 receives the remainder: `w[0] += 1 - sum`. The current row is applied with the instant set; when a following row exists it is applied with the timed set, `start = obj+0x18 + (rowTime - obj+0x14)`, `dur = nextRowTime - rowTime`.

**CONFIDENCE.** [C] for both functions including the catch-up branch, the stepper, the `.MA` evaluator and the script weights. [S] for the name "speech script" (the file source was not traced).

**Go spec.** `internal/format/mesh/mda.go` documents V3/V4 as probable tangent deltas: they are the per-frame position and normal deltas. No morph evaluator exists in Go. Implement the three entry points and the per-draw stepper above, including the new-duration divisor and the dropped last step, if 1:1 lip motion is wanted; the two normal defects affect lighting only and may be reproduced or documented.

### 2.5 Lightning and cloud tuning (`0x547140`)

**ANSWER.** Globals: `LG_MND 0xA3CDDC`, `LG_R 0xA3CDF0`, `LG_MNH 0xA3CDD4`, `LG_MXH 0xA3CDE0`, `LG_T 0xA3CDD8`, `LG_LT 0xA3CDCC`, `LG_ITV 0xA3CDEC` (ints), `LG_V 0xA3CDE4`, `LG_G 0xA3CDC8` (floats), `CL_SPD 0xA3CDF4`, `CL_MND 0xA3CDD0`, `CL_MXD 0xA3CDE8` (floats).

Trigger (`0x68A170`, weather update in rain mode, weather object enabled): every frame, `rand01() > 0.999` starts a burst of `randInt(2, 5)` bolts (`0x590690`), so the rate is per frame, not per second. A debug key in `0x42E1A0` (`DAT_00A5BA61`, key 0x37) calls the same function.

Burst `0x68C600(n)`: `t = now`; n times: `bolt = 0x68BBB0(t)`; `t = bolt.end + trunc(randf(1 - LG_V/2, 1 + LG_V/2) * LG_ITV)`.

Bolt `0x68BBB0(start)`: texture `thunder01..04`, never the same as the previous one; `s = randf(1 - LG_V/2, 1 + LG_V/2)`; size = texture size `* s * 0.5`; position as in FACTS i30b#G11; record `{billboard; +0x08 start; +0x0C end = start + trunc(LG_T * s); +0x10 flashEnd = start + trunc(LG_LT * s); +0x14 saved gamma; +0x18 i16 flashing}`. Billboard RS 0x11, pass key 2, plane flags 0x100.

Draw `0x68C440` (scene pass): bolts with `start <= now` are drawn; when no bolt is flashing and `now <= flashEnd`, the current gamma (`DAT_00A52717`) is saved, gamma `LG_G` is set (`0x602B50`, `0x602CD0`) and the bolt is marked flashing.

Tick `0x68C2A0` (world update `0x4E5FC0`): a flashing bolt with `flashEnd < now` restores the saved gamma and plays sound `Thunder<rand(3)+1>` (`0x492C40`); a bolt with `end < now` is deleted. `0x68C6C0` restores gamma and deletes every flashing bolt (shutdown).

Rain emitter in the same function: placed at the hero position with `z + 250.0` (or body `z + 250.0`), camera-only mode `z + 50.0`; switched off while the hero stands inside any area of kind 4.

Clouds: `CL_SPD`, `CL_MND` and `CL_MXD` have one reference each, the write in `0x547140`. They are dead. The cloud scroll comes from the texture-effect records in `Resource\texteff.res` (h7): `cloud_layer_1` = texture `sky01`, `VShiftPerSecond -0.018`, `UShiftPerSecond 0`; `cloud_layer_2` = texture `sky01a`, `VShiftPerSecond -0.012`; both `AlphaValue 100`, alpha `modulate(texture, diffuse)`, colour `arg1 = texture`, wrap on.

**CONFIDENCE.** [C] (`dis 0x68C63A..0x68C689`, `0x68C0CF..0x68C10A`; shipped `texteff.res` lines 2200-2250). `STD.SET` is not plain text, so the LG values themselves were not read.

**Go spec.** `internal/rendering/scene.go` scrolls the clouds with `CloudScrollSpeed = 0.01` taken from `CL_SPD`; use V shifts of -0.018 and -0.012 texture units per second for layers 1 and 2 and drop `CL_SPD`. Lightning: per-frame 0.001 chance while raining, burst of 2..5 bolts chained by `LG_ITV`, gamma flash for `LG_LT * s` ms starting at the first draw, thunder sample when the flash ends, bolt removed after `LG_T * s` ms.

### 2.6 Translucent actor mode `0x5AE590`

**ANSWER (restore path).** `0x5AE590(actor, 0)`: body plane flag `+0x104 = 0` (`0x5D6E80(0)`), body colour `ARGB(255, 255, 255, 255)`; for the body plane and for every attachment plane (`0x5AEDE0` count, `0x5AEE10` array) each material's RS (`+0x38`) and pass key (`+0x40`) are copied back from the model definition plane (`*actor -> +0x0C -> +0x28`), index for index when the material counts match, otherwise all from definition material 0. The material flags (`+0x20`) are not restored: after the first translucent episode the alpha-test nibble stays `0x100` whatever the model had. Attachment plane colours are not restored either (their alpha byte stays 0x60, without effect once the flag is 0).

`0x5AE590(actor, 1)`: body plane flag 1; every material RS = 1, pass key = 2, `flags = (flags & 0xFFFFF0FF) | 0x100`; the same for each attachment plane, whose colour keeps its RGB and gets alpha 0x60; body colour `ARGB(0x60, 255, 255, 255)` last. Nothing happens when the actor has no plane (`actor[0x24] == 0`) beyond storing the mode in `actor[0x3E]`.

`0x693170(actor, id)` (the test that ends the unit kind 2 ghost state): a physics query at the actor position (`0x6AAE70`) must find ground, and no other registered body may overlap the actor (`0x6A31D0`); it returns 1 when the place is free.

Other users: `0x4258F0` (camera list refresh, mode off for items no longer in the way), `0x681070` (a preview actor built from item type `+0x141`), `0x6BA4B0` (UI model preview: mode on, then colour `0x00FFFFFF`), `0x452D20` (mode on with colour alpha 0x60 when a height test passes).

**CONFIDENCE.** [C] for both branches. [S] for the roles of the three extra callers and for "place is free".

**Go spec.** Keep per-actor original RS and pass key and restore only those two; reproduce the sticky `0x100` flag if alpha-test parity after a fade matters (it changes the alpha reference of that actor's materials for the rest of the mission).

### 2.7 Sector secondary plane and actor (`0x5F3FE0`)

**ANSWER.** The objects are the per-sector merges of class 6 decoration items. In the stage item parser `0x4F3DF0` (load pass, `param_2 == 1`), an item whose type has `type+0x02 == 6` is merged with the transform `rotZ(heading)` + position into the scene sector whose box contains the position:
- model without morph tracks (`itemModel+0x23 == 0`): `0x55FA40` appends its geometry to the sector plane `sector+0x40` (created on demand with the model's vertex type; limit 0xFFD vertices);
- model with morph tracks: `0x560120` appends it to the sector actor `sector+0x3C` (same 0xCCB vertex / 0x3332 index limits as grass) and appends the transformed `.MDA` frames (`0x5C9B10`), so all animated decorations of a sector share one morph object.

Both are released with the sector (`0x5EF900`). The switch `DAT_00A03834` (image value 1) is toggled by a debug key (case 0x47 in `0x52F930`); when it is 0 `0x5AB620` also hides every actor with tag `actor+8 == 10`. The same two objects are drawn in the reflection pass (`0x5F03B0`) under the same switch.

**CONFIDENCE.** [C] for the builders and the condition. [S] for the relation to live items: the shipped saves hold 46 / 127 / 127 live class 6 items, so whether a merged decoration also keeps its own hidden item instance was not followed.

**Go spec.** Batch class 6 decorations per scene sector into one static mesh and one morph-animated mesh, apply the i30c distance fade (1450 / 3072) to those two batches only, and exclude them from per-item drawing.

### 2.8 Corona and lens-flare visibility

**ANSWER.** The light corona fade is FACTS i30a (`0x486910`), unchanged. The sun lens flare has no temporal fade:

- Condition per frame (`0x4A7BA0`): projected depth below 1.0, no rain (`0x41BF10(1)`), line of sight to the sun (`0x4D30F0`). Otherwise nothing is drawn.
- `0x6628A0(sx, sy, fade)` is always called with `fade = 1.0`.
- Flare object (`0x662640(100, 0.0, 1.0, W/2, H/2)`): with `ox` = pixels by which `sx` is outside `[0, W]`, `oy` likewise for `[0, H]`, `d = max(ox, oy)`: `t = min((1.0 - 0.0) / 100 * d + 0.0, 1.0)`, `k = 1 - t`. The flare is at full strength while the sun is on screen and fades linearly over the first 100 pixels off screen.
- Elements (`0x4A5020`), all colour `(170, 170, 170)` with base alpha 0x55, RS 4, `(ci, ai, fi) = (3, 3, 1)`, layer 9:

| Sprite | Size (px) | Axis position p |
|---|---|---|
| `sun01a` | 220 | 1.0 |
| `len03a` | 198 | 0.62 |
| `len02a` | 352 | 0.37 |
| `len03a` | 462 | 0.11 |
| `len01a` | 330 | -0.2 |

  Centre `x = W/2 + trunc((sx - W/2) * p)`, `y = H/2 + trunc((sy - H/2) * p)`; square of `size` pixels around it; alpha `trunc(0x55 * k * fade)`; an element is skipped when its rectangle is fully off screen.

**CONFIDENCE.** [C] (`dis 0x6628C5..0x662AC5`; constants `0x3F1EB852` = 0.62, `0x3EBD70A4` = 0.37, `0x3DE147AE` = 0.11, `0xBE4CCCCD` = -0.2).

**Go spec.** Five sprites on the line through the screen centre, binary visibility from the occlusion test, strength `1 - clamp(d / 100, 0, 1)`; no time smoothing.

### 2.9 Screen fade `0x6E47B0`: tween timing

**ANSWER.** The widget is the sub-object at `obj+4` (`dis 0x6E4A3F`: `add ecx, 4`), so the alpha `obj+0x15` is `widget+0x11`. The alpha tween is `0x620810` (not `0x61F980`, which is the size tween):

```
if !active: return
if target(+0x60) == value(+0x11): stop
elif delay(+0x1D) > dt: delay -= dt            // dt = DAT_00A500B6, real ms
else:
    rem = dt - delay;  delay = 0
    if rem != 0:
        if accel(+0x6C) != 0: speed += rem / 1000 * accel
        acc(+0x64) += rem / 1000.0 * speed(+0x68)
        step = clamp(acc, 0, |target - value|)
        acc -= step;  value += sign * step
```
`0x61F1B0(target, speed, accel, instant, delayMs)` does nothing but stop when the target already equals the value, and sets the value at once when `instant != 0`.

Timeline with speed 6.0 per second: fade-in 0 -> 1 in 166.7 ms of real time; state 0 leaves on the first frame that finds the value exactly 1.0; state 1 lasts one frame; state 2 (one frame) calls `0x41C780(0)` (mission shutdown: `0x5624C0` unless stage type 5, then `0x471010(0)`) and starts the tween to 0 with a 1000 ms delay; state 3 waits for exactly 0.0 (1000 + 166.7 ms); states 4 and 5 are one frame each and draw the quad at alpha 255 again; state 5 switches mode. Long frames shorten nothing: the delay and the ramp consume `dt` in sequence within one frame.

**CONFIDENCE.** [C]. The i35 "[S] tween unit" is now [C].

**Go spec.** `internal/ui/quitfade.go` already follows this shape (i15). Differences: it uses an integer 166 ms ramp (use `dt / 1000 * 6` accumulation), has no single-frame states 1, 2, 4, 5, does not redraw full black in the two frames after the fade-out, and draws at layer 9 where the original uses UI layer 1. Run it on the real clock.

---

## 3. FACTS lines to add / correct

Add:

- i39: sec10 item classes = base 0x481CD0 + raw tail at obj+0xC2: class 1 gate 0x19, 2 0xC, 3 0xC, 4 wall 0x2D, 10 0xB, 13 0x45, 14 0xC, 18 size 0 (still a u16 prefix), others none; base fix-up 0x481ED0 zeroes obj+0x82, +0x83, +0x84 (u16), +0x86, +0x8A, +0x8E, +0xAA..+0xBE; presence pointers obj+0xA2 (0x52 sub-object, 0x481140) and +0xA6; gate fix-up 0x481540 zeroes +0xD3/+0xD7 and maps state +0xD1 2->0, 3->1; wall fix-up 0x481B40 zeroes +0xD2, +0xDA, +0xE7, +0xEB; verified on the three shipped saves | 0x4820D0,0x481CD0,0x481ED0,0x481540,0x481B40 | C | i39#1.1
- i39: destructible state is saved: stage = base obj+0x52 (raw 0x4E); gate HP/max obj+0xC2/+0xC6; wall HP/max obj+0xC6/+0xCA; model pointer is zeroed and rebuilt from the stage; tower-fire emitter ids obj+0x96/+0x98 are saved stale and only renewed by the model-creation path 0x490110 | 0x48C360,0x449A30,0x54FFD0,0x490110 | C | i39#1.1
- i39: sec9 facility classes: base 0x480110 = rec[0x75] at obj+4, zero obj+0x71/+0x75, presence obj+0x6D + short place id; class 1 +rec[0xC7]; 2 +rec[0x15] + list rec[0xE]; 3 +rec[0x20] + up to three lists rec[0xA] (pointers at tail +0, +4, +0x10); 16 +rec[0x2E9B] with obj+0x2F10 rebuilt (0x46BA20) and +0x2F0E/+0x2F0F zeroed; others base only | 0x480CE0,0x480110,0x480880,0x4803C0 | C | i39#1.2
- i39: news record 0x52 (template 0xA39E20, 0x4B9A90): +0 kind, +1 sub, +2/+3 nation colours, +4/+8 nation +0xC, +0xC/+0x10 nation recnos, +0x14 day stamp, +0x18 subject, +0x1C parameter, +0x2C char[20] name, +0x41 location type, +0x42/+0x44 ids, +0x46 xyz; kinds 1 (objective), 0x30-0x32 (orders 0x527FB0) live; 5, 6, 7, 12, 13 have no callers; cap 2000 | 0x4B9A90,0x4B9C80,0x4B9E20 | C (unvalidated on data) | i39#1.4
- i39: throw-item record 0x6C: +0 recno, +4 body ptr, +8 item recno, +0xC family, +0x10 ARROW sound handle, +0x14 launch time, +0x18 aim vec3 (z 0), +0x2A attacker, +0x32..+0x52 family values (TL, DL, M, MXD, MND, TR, FC, AV, GL), +0x26/+0x2E/+0x66 stale pointers; +0x24..+0x25 and +0x56..+0x65 unknown | 0x507FC0,0x498E90,0x5133E0 | C/U | i39#1.5
- i39: aux CONFIG bytes with readers: +0x37 tooltip mode (0 off, 1 after 200 ms, 2 adds level 2 after 800 ms), +0x40 SFX master switch, +0x7E preferred D3D adapter, +0x92 texture folder order (0 L/std/H, 1 std/L/H, 2 H/std/L), +0x96 mip filter linear when non-zero; all other widget-less bytes have no direct reference | 0x488C00,0x59EBD0,0x5F6C00,0x608E10,0x5FEC90 | C (others dead S) | i39#1.6
- i39: CRITICAL banner 0x45FAE0: phase 1 (t<=FADE_IN1) rect = centre +/- p*1.1*size/2, alpha trunc(255*p); phase 2 scale 1.1-q/10, alpha 255; glow 1..3 cross-fade over GLOW_IN1..3 with alpha trunc(f*255) / trunc((1-f)*255); variants CF/CFGLOW0n (+0x1A) and CA/CAGLOW0n (+0x19); FADE_DUR/FADE_OUT write-only | 0x45FAE0,0x51C680 | C | i39#1.7
- i39: dyngrass 0x464740: patches of 3x3 cells (192 units) for gx,gy in [ceil(floor((c-R)/64)/3)*3, floor(floor((c+R)/64)/3)*3]; one new patch per tick (first fill trunc((R/192*2+2)^2)); texture majority vote (>= cells/2), record <tex>_M<stageType> else <tex>; per model rand(100)<b, n=max(1,a*density/100); yaw/tilt and x,y=rand(192) drawn from the gameplay RNG 0xA45FA8; slope limit 0.4*cell, z-=10 at 0.3 | 0x464740,0x465A20,0x488210 | C | i39#2.1
- i39: dyngrass mesh 0x466560: one type 8 skinned plane per patch, weight0 = 1-k*(z/H)^2, k = H/40 below 40, (80-H)/40 to 80, 0 above; bone 1 translation = wind offset W; wind: W+=V*dt (|W|<=10), acc=-4.38*W-0.15*V + gust, gusts 15..25 for 10..15 s or (30 %) 20..30 for 5..10 s, idle timer -= 5*rand(0,dt+0.001) down to -10, dt=min(scaled ms*0.001,0.05); alpha trunc(255-128*(d-100)/(R-100)) beyond 100, hidden beyond R; materials = copied model materials with flags&=0xFFFFF0FF | 0x466560,0x464740 | C | i39#2.1
- i39: DYNGRASS.RES entry (14 bytes): i16 item type, i16 a (count at density 100), i16 b (percent), f32 c yaw rad (negative = random), f32 d tilt rad (0 = none) | 0x487F70 | C | i39#2.1
- i39: selection indicator placer 0x52B970: body shape 4,5,6,9 -> select2; 8,11 -> select3; 10 -> select4; else select; actor at unit+0x325 parented to the unit actor node, hidden; 0x519250(unit, show) shows it (never for body shapes 2 and 7), called from RTS selection code only; no material write anywhere | 0x52B970,0x519250 | C | i39#2.2
- i39: .AM3 re-basing maths: key = {time, quat +4, pos +0x14}; M = quatToMatrix then row 3 += pos; K' = M(child) * inverse(M(parent at child time)) with matrix_multiply(out,A,B) = A*B (row vectors); parent cursor starts at keys 0/1 and only advances; runtime: bone nodes parented once by 0x5C56D0, world(+0x58) = local * parent.world (0x60EE60, lazy dirty flag) | 0x5B6B30,0x5B8910,0x5C56D0,0x60EE60 | C | i39#2.3
- i39: timed weighted morph catch-up 0x5C9350: pending blend advanced by f = (start - max(last,startOld))/NEW dur when start < endOld, (endOld - max(last,startOld))/NEW dur otherwise (0 when endOld < last or startOld >= start); stepper 0x5C8960: cur += (now-max(last,start))/dur*delta while now < end; at end only a single-frame target snaps, a weighted blend drops its last step; skinned write-out sets normal = normalize(position) | 0x5C9350,0x5C8960 | C | i39#2.4
- i39: morph weights: .MA 0x5CB3D0 array indexed by MDA frame, t=fmod(t,dur) when looping, linear between keys, 0 before the first key, last key after; speech script 0x4D1BE0 cells FRAME[pct]|..., w=pct/100 (1.0 default), frame 1 += 1-sum, current row instant, next row timed over the row gap | 0x5CB3D0,0x5CAE80,0x4D1BE0 | C | i39#2.4
- i39: lightning: per frame rand01>0.999 while raining -> burst randInt(2,5) (0x68C600: next start = prev end + trunc(randf(1-V/2,1+V/2)*LG_ITV)); bolt end = start+trunc(LG_T*s), flash end = start+trunc(LG_LT*s); draw 0x68C440 sets gamma LG_G once per flash; tick 0x68C2A0 restores gamma and plays Thunder1..3 at flash end, deletes at end | 0x68A170,0x68C600,0x68BBB0,0x68C440,0x68C2A0 | C | i39#2.5
- i39: CL_SPD, CL_MND, CL_MXD are write-only (dead); cloud scroll = texteff.res cloud_layer_1 (sky01) VShiftPerSecond -0.018, cloud_layer_2 (sky01a) -0.012 | 0x547140 | C | i39#2.5
- i39: translucent off-path 0x5AE590(actor,0): restores RS +0x38 and pass key +0x40 from the model definition (per index, or material 0 when counts differ), body colour opaque white, plane flag +0x104 = 0; material flags stay (flags&~0xF00)|0x100; 0x693170 = ground found and no overlapping body | 0x5AE590,0x693170 | C (0x693170 S) | i39#2.6
- i39: sector +0x40 / +0x3C = merges of class 6 decoration items (type+2 == 6) built by the stage item parser 0x4F3DF0: static models -> plane via 0x55FA40 (limit 0xFFD vertices), morph models -> actor via 0x560120 with frames appended by 0x5C9B10; DAT_00A03834 is a debug toggle (0x52F930 case 0x47) | 0x55FA40,0x560120,0x4F3DF0 | C | i39#2.7
- i39: sun lens flare 0x6628A0(sx,sy,1.0): no time fade; k = 1-min(d/100,1), d = pixels off screen; 5 elements (sun01a 220 p 1.0, len03a 198 p 0.62, len02a 352 p 0.37, len03a 462 p 0.11, len01a 330 p -0.2) at centre + trunc((sun - centre)*p), colour (170,170,170), alpha trunc(0x55*k), RS 4 (3,3,1), layer 9 | 0x6628A0,0x4A5020,0x4A7BA0 | C | i39#2.8
- i39: alpha tween 0x620810 (widget = obj+4, value +0x11, target +0x60, delay +0x1D, acc +0x64, speed +0x68, accel +0x6C): delay consumed first, acc += rem/1000*speed, step = clamp(acc,0,remaining), real clock; mission-exit fade = 166.7 ms in, 1 frame, shutdown 0x41C780(0), 1000 ms hold, 166.7 ms out, 2 full-black frames | 0x620810,0x61F1B0,0x6E4A20 | C | i39#2.9

Correct:

- FACTS "i30b: tower fire ... OPEN: this +0xC6 HP on class 1 conflicts with the h3 labels ... C (class labels U)": drop the OPEN clause; `0x54FFD0` / `0x490110` belong to class 4 (vtable `0x9D3C88`), plain C.
- FACTS "i30c: animation keys are re-based ... C (runtime composition S)": plain C, point to i39#2.3.
- FACTS "i30c: weighted morph 0x5C9120 ... C (catch-up branch S)": plain C, point to i39#2.4.
- FACTS "i30c: translucent actor 0x5AE590 ... C (restore path S)": plain C; add that flags are not restored.
- FACTS "i30c: sector group draw 0x5F07F0 ... C (object identity H)": identity is the class 6 decoration merge, C.
- FACTS "i30b: STD.SET WEFFECTS ... C keys, S use": use is C for lightning; the three CL_ keys are dead.
- FACTS "i35: selection indicators ... C (draw-time owner U)": owner is `0x52B970` / `0x519250`, C.
- FACTS "i35: mission-exit screen fade ... C (tween unit S)": plain C; the stepper is `0x620810`.
- FACTS "Sec6 news_array ... C (body unvalidated)" and "Sec12 throw_item_array": add the field tables of i39#1.4 / #1.5.
- FACTS ".MDA morph data ... (v3/v4 ...)": v3/v4 are used only by the weighted paths; absolute arrays serve the single-frame morph.
- Q1.16 (doc 10): "names of the aux toggles unknown" -> five named (i39#1.6).
- REMAINING B5: grass and selection-indicator materials are settled (model defaults); the grass system itself is specified in i39#2.1.

---

## 4. Still unsettled

- Throw-item `+0x24..+0x25`, `+0x56..+0x65` and news `+0x20..+0x2B`, `+0x40`: no writer in the creators; no sample record exists to compare (all three saves hold zero live records).
- Aux CONFIG bytes without a direct reference: "dead" is [S] only; a pointer-relative read cannot be excluded from the xref table.
- Gust direction: which of `0x7B24B4` / `0x7B2404` is sine (irrelevant statistically, the angle is uniform).
- `0x60BF40` axis order for the grass tilt and `0x60C8B0` (quaternion interpolation type): not opened. **Correction 2026-12-13 (i55 Q5):** opened. The grass tilt is a rotation about the yawed local Y axis (use RotY, not RotX), gust is (cos, sin), and 0x60C8B0 is D3DXQuaternionSlerp.
- Lightning position term `fwd * local_1c8` in `0x68BBB0`: the scalar is not visible in the decompile; the FACTS i30b position formula stays [S].
- LG_* numeric values: `Resource\STD.SET` is not plain text and was not decoded here.
- Whether a merged class 6 decoration also keeps a separate live item actor (saves hold live class 6 items).
- Item classes 4, 13, 14, 18 and facility classes 3, 16 are not present in the shipped saves: layouts are from code only.
- Glow sprite layers of the CRITICAL banner (2 vs 10 in the decompile) and the meaning of its two variants. (settled by i40#6.2.)
- Speech-script file source for `0x4D1BE0` and the identity of the three extra `0x5AE590` callers (`0x681070`, `0x6BA4B0`, `0x452D20`).
