# S12 — Save / Load, Profile and Config (deep dive, milestone M12)

> **Scope: byte-exact compatibility (ADR-003 (c), accepted).** The Go port must read and write retail `.SAV`, `Player.dat` and `CONFIG.DAT` (plus the `.BMP` save previews) such that the original game accepts them and an unmodified load→save cycle reproduces the input bytes.
> Status (Phase 4B): **container, primitives, header, section map, 13 of 20 sections fully schema-validated (93–95% of each sample's bytes), `Player.dat` prefix, `CONFIG.DAT` size rule; byte-identical round-trip spike passing on all samples.** Field semantics of the remaining sections: Phase 4.
> Evidence: sample files in `SAVE\` (`Mission1-AutoSave.SAV` 150,041 B, `Mission2-AutoSave.SAV` 343,543 B, `joan0000.SAV` 347,505 B, `Player.dat` 3,418 B), code `gamefile*/gamefil2/gfile3/profile`, spike `src/tools/spikes/sav`.

## 1. Files and names [C]
| File | Written by | Notes |
|------|------------|-------|
| `SAVE\<name><NNNN>.SAV` | `0x478180` (save) | Format string `SAVE\%s%04d.%s`. Manual saves e.g. `joan0000.SAV`. |
| `SAVE\MissionN-AutoSave.SAV` | same | Mission auto-saves. A separate `_AUTO%03d.SAV` naming also exists in code [?] (Q3.8). |
| `SAVE\<same>.BMP` | save path | 512×256 24-bit preview; skipped when `no_save_preview_pict.sys` exists. |
| `SAVE\Player.dat` | `0x4C8810` (profile) | Profile and persistent hero data. |
| `CONFIG.DAT` (install root) | config writer (reader `0x45AAF0`) | Settings. |

## 2. File-class encodings [C] (code: `0x5872E0`, `0x587510`, `0x587BA0`, `0x587CA0`, `0x587DA0`, `0x585B40`)
A file is opened either in **record mode** (flag `+0x10D` = 1: all `.SAV`) or **raw mode** (flag = 0: `Player.dat`, `CONFIG.DAT`).

| Primitive | Record mode bytes | Raw mode bytes |
|-----------|-------------------|----------------|
| `write_rec(p, n)` | `u16 n` (or `u16 0` when `n ≥ 65536`) + `n` bytes | `n` bytes |
| `write_block(p, w, h)` | `u16 w, u16 h` (or `u16 0, u16 0, u32 w, u32 h` when either ≥ 65536 or both are 0) + `w·h` bytes | `w·h` bytes |
| `put_short(v)` / `put_char(v)` | **2 raw bytes** (`put_char` also writes 2 bytes, confirmed in disassembly at `0x587BB2`) | same |
| `put_long(v)` | 4 raw bytes | same |
| `DynArrayB` trailer (`0x585B40`) | `put_long(emptyCount)`, then `write_rec(emptySlots, emptyCount·8)` if `emptyCount > 0` | same, without prefixes |

**Reader rule [C]** (`0x5873A0`): in record mode the reader takes the `u16` prefix and reads `min(prefix, expected)` bytes. A prefix of 0 means "use the expected size". The reader therefore always knows the expected size from its own schema. **Consequence:** a save cannot be tokenised generically. Raw `put_*` values are indistinguishable from record prefixes without the schema, so the Go codec must be **schema-driven, mirroring the writer order exactly.**

## 3. `.SAV` layout [C]
```
header: 11 framed records (writer 0x478CC0)
  rec[4]   magic "RSav"
  rec[4]   "\0SAV" (file type / id) [S]
  rec[8]   FILETIME: save time, UTC                  [C] (matches the file mtime within 20 ms in all samples)
  rec[8]   FILETIME: same instant, local time        [C] (UTC+1 on the reference machine)
  rec[1]   byte = 9 in all samples (current game mode = mission? [H])
  rec[1]   byte = 12 in all samples (? [H]; 12 = scenario-loading mode)
  rec[4]   u32 0x00223A26 in all samples (build/version stamp [H])
  rec[4]   f32 in-game time of day in minutes [S]  (900.00 at the Mission 2 auto-save, 902.94 in a save 29.6 s real time later)
  rec[128] save name (NUL-padded, or full width without a NUL)
  rec[4]   u32 mission number [S] (1 / 2 / 2)
  rec[1]   byte (0 / 1 / 0) [?]
body (writer 0x474EC0), 20 times:
  rec[4]   marker 0x2FACEBEE        (bytes 04 00 EE EB AC 2F)
  section k
rec[4]    marker 0x2FACEBEE        (end marker; file ends here)
```
The header is 0xBD (189) bytes in every sample.

### 3.1 Section map [C] writer + owner global · names from the engine's own init log ("Loading …", `0x46F3A0`) where the address matches exactly · sizes from samples
The owner is the `this` object passed in `ECX` to each writer from `0x474EC0`. Names marked [C] match an init-log entry at the identical address; the rest are inferred from methods and strings [S]/[H].

| # | Writer | Owner global | Owner (name) | Size M1 / M2 / joan0000 | Schema status |
|---|--------|--------------|--------------|--------------------------|---------------|
| 1 | `0x476890` | `0xA47BA8` | **game date / calendar** [S] (init `(2002,1,1)`, 0x50-byte object, day-number conversion; writer folds elapsed time into `+0x40`) | 82 / 82 / 82 | **typed** `rec[0x50]` |
| 2 | `0x476C40` | `0xA50088` | **sys object** [C] (main-loop owner: `+0x2E` = frame dt at `0xA500B6`, `+0x3A` = game mode at `0xA500C2`): fields `+0x44`, `+0x48`, `+0x4A`, `+0x32` | 19 / 19 / 19 | **typed** `rec[4] rec[2] rec[1] rec[4]` |
| 3 | `0x4854C0` | `0xA45F08` | **`world_array`** [C] | 555 / 729 / 729 | array idiom; element `0x485070` |
| 4 | `0x484780` | `0xA58F90` | **battle / scenario state** [S] (`battle.cpp`, script dir, cut-scene strings) | 3954 / 4349 / 4349 | `rec[0x745]` + `0x483E00` + n × `0x4841D0` + 2 × `write_block` |
| 5 | `0x483B10` | `0xA51294` | **ending / reputation progress** [H] (`good1…good8`, `coronation`) | 6 / 6 / 6 | **typed** `rec[4]` |
| 6 | `0x483130` | `0xA50020` | **`news_array`** [C] | 4 / 4 / 4 | array idiom (empty in samples) |
| 7 | `0x47FA50` | `0xA57F80` | **`nation_array`** [C] | 31205 / 31303 / 31303 | **validated** (§3.5) |
| 8 | `0x47FE80` | `0xA484D0` | **`place_array`** [C] | 16264 / 18804 / 18804 | array idiom; element `0x47FC80` |
| 9 | `0x480C00` | `0xA5D100` | **`facility_array`** [C] (polymorphic, vtable `+0x54`) | 980 / 18628 / 18628 | **validated** (§3.5) |
| 10 | `0x481FB0` | `0xA460A0` | **`item_array`** [C] (polymorphic, vtable `+0x70`) | 17122 / 64266 / 64266 | **validated** (§3.5) |
| 11 | `0x482B50` | `0xA50530` | **`modify_item_array`** [C] | 618 / 992 / 992 | array idiom variant |
| 12 | `0x482EA0` | `0xA48500` | **`throw_item_array`** [C] (live projectiles) | 70 / 8 / 8 | array idiom; element `0x482DC0` |
| 13 | `0x47D7A0` | `0xA47C08` | **`unit_array`** [C] | 67621 / 188071 / 191897 | **validated** (§3.5) |
| 14 | `0x4838E0` | `0xA47CA8` | **`profile_array`** [C] | 136 / 3602 / 3602 | array idiom + extra short |
| 15 | `0x4857C0` | `0xA5B9E8` | **scenario/player controller** [S] (`+0x00` = main-character recno, which other docs cite as "`0xA5B9E8`"; `+0x9D` = combo level, S09 §3.2) (script dir, cut-scene play/move/texture, hero codes, combo strings; branches on scenario mode `0xA48CEF`): prime candidate for **script-VM state** (Q2.18) | 4762 / 4762 / 4762 | **typed** `rec[0x126E] rec[0x28]` |
| 16 | `0x485AB0` | `0xA47E08` | **weather / world environment** [S] (the `rec[0x18C]` is the active light-stage record copied by `0x42E160`, doc 06 §5) (`Lightning`, `free_world_video_memory.sys`) | 1258 / 1258 / 1258 | **typed** 8 × `rec[4]`, `rec[0x18C]`, 2 × `rec[0x194]` |
| 17 | `0x4843D0` | `0xA4D618` | **`main_game_interface`** [C] (HUD state) | 350 / 350 / 350 | **typed** 9 records |
| 18 | `0x485D30` | `0xA52940` | **`territory_array`** [C] | 456 / 682 / 682 | `put_long(n)` + n × record [S] |
| 19 | `0x485E70` | `0xA5CCD0` | **`trigger_system`** [C] | 283 / 145 / 76 | `rec[1]` + `put_long(n)` + n × `0x485F20` + `0x486090` |
| 20 | `0x486110` | `0xA53C28` | **message / letter log** [S] (`M0000…M0009`, page/icon assets; adjacent to `objective_menu_interface`) | 3981 / 5168 / 5373 | `put_long` header + array idiom |

Schema-validated today: sections 1, 2, 5–10, 12, 13, 15, 16, 17 (13 of 20). Still opaque: 3 `world_array`, 4 battle/scenario state, 11 `modify_item_array`, 14 `profile_array`, 18 territories, 19 triggers, 20 message log (≈5–7% of the bytes, §3.4).

### 3.2 Array idiom [C] (sections 3, 6–14, 20 and nested inventories)
```
put_long(…)×k            ; array-specific header values (e.g. sections 3: two longs, 20: 3 + 2×n longs)
put_long(size)           ; number of slots (1-based recno space)
for recno = 1..size:
    if slot is empty: put_short(0)
    else:             put_short(1); element.write(...)   ; element writer (often virtual)
DynArrayB trailer        ; put_long(emptyCount) [+ rec[emptyCount·8]]
```
Recno numbering and the empty-slot list are part of the byte image. The Go model must keep **slot positions and free-list contents** for byte-exactness, not just the live objects.

**Two variants [C] (Phase 4):**
- **`DynArrayB`** (slots + free list), as above: sections 3, 7, 8, 9, 10, 11, 12, 13, 14, 20 and nested inventories. Example from the samples: Mission 1's `throw_item_array` holds 6 slots, all empty, with 6 free-list entries (expired projectiles leave holes).
- **Plain `DynArray`**: `put_long(size)` + `size` elements, with no slot flags and no free list. Section 6 (`news_array`).

**Element records [C]** (element writer → first framed record):
| Section | Element writer | Element bytes |
|---------|----------------|---------------|
| 3 `world_array` | `0x485070` | `rec[0x92]` + sub-lists (`0x484AD0`, `0x484E00`) |
| 6 `news_array` | `0x4830B0` | `rec[0x52]` |
| 7 `nation_array` | `0x47F660` | `rec[0x1545]` + `0x47F5E0` loop + up to 3 optional `u16` lists (pointer flags `+0x1531`, `+0x1539`, `+0x1541`) |
| 8 `place_array` | `0x47FC80` | `rec[0x1F6]` + `put_short` |
| 12 `throw_item_array` | `0x482DC0` | `rec[0x6C]` |
| 13 `unit_array` | `0x47DBE0` | see §3.5 |
| 14 `profile_array` | `0x483250` | `rec[0x48]` `rec[0x20]` + counted lists (same family as `Player.dat`) |
| 20 message log | `0x486420` | `rec[0x1F]` |

### 3.2a Free list and preview (Phase 6) [C]
- The DynArrayB free list is a **LIFO stack** of 8-byte entries `{i32 recno, u32 0xEEEEEEEE}`, bottom to top in file order (M1 section 12: 1, 5, 2, 3, 6, 4, so the next add reuses 4). The second dword is the memory manager's poison fill. **Go writes `0xEEEEEEEE`.**
- The **save preview** `<name>.BMP` (512×256, 24-bit) is rendered at save time into the 512×256 render target (`0x4731E0`), unless `no_save_preview_pict.sys` exists. Go renders the same view and writes a 24-bit BMP of that size. Pixel identity is not required (the image is not read back for gameplay) [S].

### 3.3 Byte-exactness hazards [C]/[S]
1. **Stale pointers and uninitialised bytes.** Records are raw struct dumps. Pointer fields (`Player.dat` profile `+0x24…`; `0x4841D0`'s `+1`/`+5`) hold heap addresses from the writing session, and padding may hold garbage. Round-trip must preserve them. For *new* data, the original writes whatever is in memory. The Go writer must pick a deterministic value (0) and treat these bytes as "don't care" **only after confirming the game ignores them on load** (Phase 4 check per field).
2. **Pointer-as-flag fields.** Some writers emit optional sub-records only when a pointer field in the record is non-zero (e.g. strings after `rec[0x1A]`). The reader must test the same stored bytes.
3. **Large records.** `n ≥ 65536` uses a 0 prefix. The Go writer must reproduce this, not split records.
4. **Write order is the format.** Field order and conditional branches must mirror the writer functions listed above.

### 3.4 Round-trip spike result [C]
`src/tools/spikes/sav`: header (11 records) → marker split (exactly 21 markers, the first at 0xBD, the last at EOF) → sections 1, 2, 5, 15, 16, 17 decoded record by record and consuming their section exactly → re-encode → **byte-identical for all three samples**.
**Phase 4:** sections 6, 8 and 12 validated as whole arrays (9 of 20; 7–15% of bytes).
**Phase 4B:** sections 7, 9, 10 and 13 validated (§3.5). Coverage is now **13 of 20 sections: 139,821 / 150,041 bytes (M1, 93.2%), 327,639 / 343,543 (M2, 95.4%), 331,465 / 347,505 (joan0000, 95.4%)**.
**Marshal scope:** `sav.Marshal()` re-encodes from structs only the 6 fixed-record sections (1, 2, 5, 15, 16, 17). The array sections (6–10, 12, 13) are validated on read and written back from their verbatim `Raw` bytes. The remaining 7 sections are opaque spans copied verbatim. Byte identity therefore proves the container and fixed sections, and proves that the array schemas consume their sections exactly. It does not yet prove a struct → bytes encoder for arrays (production work, M12).
Caveat: splitting at markers relies on the 6-byte marker pattern not occurring inside section data. It held in all samples. The production codec walks sections by schema (§3.5) instead.

### 3.5 Phase 4B array schemas [C] writers / [S] where noted
**Section 13, `unit_array`** (`0x47D7A0`): 9 × `put_short` (`+0x2E`, 4 × `+0x30…`, 4 × `+0x38…`), then `put_long(n)` and n slots `{u16 flag; element}`, then the DynArrayB free list. Element `0x47DBE0`:
```
rec[0x432] unit                     ; S06 §2
if unit[+0x33] ≠ 0: rec[0x58]       ; 0x47E540
rec[0x3B]                           ; 0x47E5C0
rec[4] p; if p ≠ 0: put_long(n) + n × rec[8]          ; 0x47E640
if unit[+0x1C1] ≠ 0: equipment      ; 0x47E850: rec[0x1E] slots; per non-zero pointer at slots+2/+6/+0xA/+0xE: rec[0x12];
                                    ;   per non-zero container pointer at slots+0x12/+0x16/+0x1A: container (0x47EDE0)
if unit[+0x2A1] ≠ 0: rec[0x21] + put_long(n) + n × rec[0x21]      ; 0x47F080
2 × K raw longs                     ; K = the unit type's entry count (type table +0x1AD); K = 0 for every unit in the samples
2 × { rec[0x24] + put_long(n) + n × rec[0x24] }                    ; 0x47F1E0
if unit[+0x335] ≠ 0: put_short
```
Containers: `rows × cols × rec[cellSize]` + `put_long(n)` + n × `{u16 flag; flag=1 → rec[0x18]}` + free list. **Their dimensions are not stored:** constructor `0x457290` is called with the literals (rows, cellSize, cols) = (1,4,1), (1,6,8), (1,6,4) for the three container pointers in order. Exact consumption of all samples confirms the order. **This resolves Q3.10.** The same grammar applies to `Player.dat` heroes in raw mode, so `Player.dat` can be fully parsed next.

**Section 7, `nation_array`** (`0x47FA50`): `put_long(hdr)`, `put_long(n)`, n slots; element `0x47F660` = `rec[0x1545]` + 20 × `rec[0xF4]` + up to three raw u16 lists, each (pointer, i16 count) in the record at (`+0x1531`, `+0x152D`), (`+0x1539`, `+0x1535`), (`+0x1541`, `+0x153D`); then the free list.

**Section 9, `facility_array`** (`0x480C00`): `put_long(n)`; per slot u16 class (0 = empty) + virtual writer; then the free list. Base `0x4800A0` = `rec[0x75]` + (`rec[+0x69]` ≠ 0 → `put_short`). Derived writers add `rec[0xC7]` (`0x480200`), `rec[0x2E9B]` (`0x4802F0`), `rec[0x15]` + list of `rec[0xE]` (`0x480410`), or `rec[0x20]` + up to three lists of `rec[0xA]` (`0x480690`). The class → writer map is not in the file. The spike identifies the writer from the extra record's distinct length (classes 1 → 0xC7, 2 → 0x15 in the samples) [S].

**Section 10, `item_array`** (`0x481FB0`): `put_long(n)`; per slot u16 class (0 = empty or not saved); **no free list**. Base `0x481BA0` = `rec[0xBE]` + `put_short(len)` + `rec[len]` model path (with NUL; omitted when len = 0) + (`rec[+0x9E]` ≠ 0 → `rec[0x12]` + `rec[0x40]` + (`rec40[+0x24]` ≠ 0 → `put_short`)) + (`rec[+0xA2]` ≠ 0 → `put_short`). Derived writers add one record of 0, 0xB, 0xC, 0x18, 0x19, 0x2D or 0x45 bytes. Class map observed [S]: 1 → 0x19, 2 → 0xC, 3 → 0xC, 10 → 0xB, and 6, 17, 20 → base only. An unknown class is a parse error, so new classes surface immediately.


**Spike heuristics that production `savecompat` must NOT copy** [C] risk:
1. `units.go` finds K (the 2×K raw longs) by scanning ahead for the next `0x24` record prefix. That is safe only because K = 0 in every sample. Production code must read K from the unit-type table (`+0x1AD`), as the writer does.
2. `items.go` and `facilities.go` infer the derived writer by peeking at the next u16. If a base-only element were followed by a slot whose class id is 0x0B or 0x0C (classes 11 or 12), the peek would misread that class id as an extra-record length. Production code must use an exact class → writer table extracted from the constructors/vtables (`+0x70` items, `+0x54` facilities). The frozen `ItemExtra` map is a sample-derived stopgap.

## 4. `CONFIG.DAT` [C] rule / [?] fields
- The loader (`0x45AAF0`) opens the file in raw mode and accepts it **only if `GetFileSize == 0xB05` (2,821 bytes)**. Otherwise it falls back to defaults (4 default groups, CPU calibration). The Phase 1 "version code" was really this size check (**R3.a resolved; the field map, Q1.4, is still in progress**).
- Contents: one packed settings struct read by `0x45ADC0` (≈2.6 KB local buffer plus about 40 scalar fields). Observed bytes include the player name `Player`, small enums, a block of zeros, and floats (`0x3FB851EC` ≈ 1.44, `0x3F59999A` = 0.85).
- **Field map (Phase 4 task):** diff `CONFIG.DAT` after changing one option at a time in the options menu. Correlate with the reader's field writes (`0x45ADC0`) and the `sys+0x9C…` options (Q1.5).

## 5. `Player.dat` [C] (fully validated, Phase 4B)
Written by `0x4C8810` in **raw mode** (no prefixes), file `SAVE\` + profile name + `.dat` [S]. Notation: `raw[n]` = n bytes with **no** length prefix (unlike the framed `rec[n]` of `.SAV`).
```
raw[0x48]  profile          ; profile struct; contains stale heap pointers (+0x24, +0x2C, +0x34) and counts (+0x20 = nChars, +0x28, +0x30, +0x40)
raw[0x20]  name             ; "Player"
i32        nChars           ; 2 in the sample (JEAN_DE_METZ, JOAN_OF_ARC)
raw[0x20] × nChars          ; character codes (0x4C93E0)
character × nChars          ; 0x4C9460: raw[0x20] code, hero(), i16 n, then n × hero()   (reader 0x4C9530 reads exactly n; see below)
  hero() (0x4C9880):
    raw[0x432]              ; hero record. NOTE: "+0x1C1" below is an offset INSIDE this 0x432-byte record
    raw[0x3B]               ; 0x47E5C0
    raw[4] p                ; 0x47E640: if p ≠ 0 → i32 n; n × raw[8]
    if hero[+0x1C1] ≠ 0:    ; 0x47E850 (equipment)
      raw[0x1E] slots       ; then, per non-zero pointer field in slots: raw[0x12] item record (up to 4: pointers at slots+2/+6/+0xA/+0xE)
      container × (up to 3) ; 0x47EDE0: rows×cols × raw[cellSize] grid + i32 n + n × {i16 flag; raw[0x18]} + DynArrayB trailer
                            ;   (rows, cols, cellSize are NOT in the file: constructor literals, §3.5)
put_short(n1); block(n1 × 2 bytes)   ; profile +0x28 / +0x2C (block = raw bytes in raw mode, 0x587510)
put_short(n2); block(n2 × 2 bytes)   ; profile +0x30 / +0x34
put_short(cp)                        ; profile +0x40 = RTS command points (2000 in the sample = MAX_COM; S03 §4)
```
The empty profile (114 bytes, seen before any play) matches this grammar with all counts at zero [C]. **Phase 4B: the sample `Player.dat` (3,418 bytes) is fully validated to EOF** (spike `ParseProfileFull`, using the container dimensions of §3.5). It has 2 characters, 0 extra heroes each, and tail shorts 1, 1, 2000. **Hero count rule [C]:** the writer `0x4C9460` writes the i16 slot count and then `hero()` only for non-null slots. The reader twin `0x4C9530` (called from `0x4C8BB0` and `0x483430`) reads the count and then **exactly that many** `hero()` records, allocating any null slot; there is no presence field. A null slot would therefore desync the original's own loader, so in practice the array is dense. **Go must write exactly `count` heroes** (never skip), and the spike now reads strictly (no backtracking). The round-trip spike re-encodes the prefix from structs and the rest verbatim.

## 6. Load path [S]
`0x478180` has four callers **[C]**: `0x42E1A0`, `0x4779E0`, `0x65BED0`, `0x74F230`. Their roles are **[H]** until read in Phase 4: auto-save at mission start/step, quick save (`F5`), the save menu, and the script built-in `save_game`. Loading is the mirror routine in `gamefile`/`gfile3` (`read_file` per section). It verifies the `RSav` magic and the markers (comparison against `0x76615352` in `0x478520`). Phase 4 reads the loader to confirm which header fields are validated.

## 7. Go mapping
- Package `savecompat` with a **declarative schema** per section: primitive sequence, arrays with slot flags and free lists, conditional sub-records keyed on stored bytes, polymorphic elements keyed on class tags.
- Domain types stay idiomatic. Each persisted type keeps a `retail []byte` shadow of its raw record, so unknown and "don't care" bytes survive round-trips.
- Golden tests: every sample save must round-trip byte-identically. Saves written by Go from fresh state must load in the original game (manual check in Phase 8/S13).

## 8. Open questions & implementation status
- **M6 bootstrap implemented:** `internal/savecompat` implements record-mode primitives (`write_rec` incl. ≥ 65,536 zero-prefix, `write_block`, `put_short`/`put_long`, `DynArrayB` free list), `.SAV` 11-record header + 20-section splitter, fixed sections (1, 2, 5, 15, 16, 17), and full struct-based parse + marshal DTOs for entity sections **7 (nations), 9 (facilities), 10 (items), and 13 (units)** with explicit class tables and `KLookup` (no spike peeking heuristics). Remaining sections, `Player.dat`, `CONFIG.DAT`, and fresh-save synthesis land in M12.
- **Open questions:** Q2.8 (in progress), ~~Q2.18~~ (resolved: VM state is not saved; stage and flags live in section 4, S08), Q3.8 (`_AUTO%03d.SAV` vs `MissionN-AutoSave`), Q3.9 (header field meanings), ~~Q3.10~~ (resolved in Phase 4B: container dimensions are constructor literals, §3.5; `Player.dat` now validates to EOF, §5), Q3.11 (which stale/garbage bytes the loader ignores).
