# S12 — Save / Load, Profile and Config (deep dive, milestone M12)

> **Scope: byte-exact compatibility (ADR-003 (c), accepted).** The Go port must read and write retail `.SAV`, `Player.dat` and `CONFIG.DAT` (plus the `.BMP` save previews) such that the original game accepts them and an unmodified load→save cycle reproduces the input bytes.
> Status (Ghidra g6 update): **container, primitives, header semantics, all 20 section grammars (the 7 formerly opaque ones verified by exact consumption of the 3 samples), auto-save naming, ignored-bytes table, `Player.dat`, and the `CONFIG.DAT` raw-dump field map.** Wave 2 (`docs/ghidra/h6-saves-assets.md`, `h5-ui.md` §2) added: exact grammars for sections 6/8/12 (§3.7), the residue/float resolution for sections 18/19 (§3.6, §3.5a), profile-name encoding (§5a) and the option-to-byte map of `CONFIG.DAT` (§4a). Authoritative sources: `docs/ghidra/g6-saves-config.md`, `h6-saves-assets.md`, `h5-ui.md`. Go status: §8. **M12 parts 1-2 (2026-12-10):** fresh-save recipes for all 20 sections from i11/i12 (`docs/ghidra/i11-save-state.md`, `i12-save-world.md`) are in §8.1.
> Evidence: sample files in `SAVE\` (`Mission1-AutoSave.SAV` 150,041 B, `Mission2-AutoSave.SAV` 343,543 B, `joan0000.SAV` 347,505 B, `Player.dat` 3,418 B), code `gamefile*/gamefil2/gfile3/profile`, spike `src/tools/spikes/sav`.

## 1. Files and names [C]
| File | Written by | Notes |
|------|------------|-------|
| `SAVE\<name><NNNN>.SAV` | `0x478180` (save) | Format string `SAVE\%s%04d.%s`. Manual saves e.g. `joan0000.SAV`. |
| `SAVE\MissionN-AutoSave.SAV` | same (`0x472D10` → `0x65BED0`) | Mission auto-saves; see §1a (Q3.8 resolved). |
| `SAVE\<same>.BMP` | save path | 512×256 24-bit preview; skipped when `no_save_preview_pict.sys` exists. |
| `SAVE\Player.dat` | `0x4C8810` (profile) | Profile and persistent hero data. |
| `CONFIG.DAT` (install root) | `0x45A9F0` → `0x45AD80` (reader `0x45AAF0` → `0x45ADC0`) | Raw dump of the options object, §4. |

### 1a. Save naming [C] (Q3.8)
- **Mission auto-save = `SAVE\Mission%d-AutoSave.SAV`**, description `Mission %d Auto Save`. The names are **not in the exe**: they come from `Resource\t_interf.txr` section `AUTOSAVE` (`80|AUTOSAVE|1|Mission%1d-AutoSave`, `81|AUTOSAVE|2|Mission %1d Auto Save`) via `0x4DD0E0`/`0x4DD120` (`0x5A3090`). `0x472D10(mission)` = `0x65BED0(name, desc, flag=1)`: appends `.SAV` (`0x9CFB78`), finds-or-creates the slot, writes `SAVE\`+name to slot+3, description to slot+0x11A, `slot+0x19A` = current mission (`0xA58FA7`), `slot+0x19E` = flag, then save `0x478180`, preview `0x4731E0`, list refresh `0x477B10`. Callers: `0x4D48F0` (mission start) and the script built-in dispatcher `0x649920` (script save command).
- **`_AUTO%03d.SAV`** (`0x9D35C4`): used only by `0x477770(out, autoFlag=1)`, a 15-slot rotating auto-save (`_AUTO000`..`_AUTO014`; first missing slot, else the oldest FILETIME at slot+0x108). Its wrapper `0x4779E0` has **no callers**: dead code. Not observed in samples; do not implement.
- **Manual saves** (`0x477770(out, 0)`): `SAVE\%s%04d.SAV`, first free `NNNN` in 0..9999 (index 9999 overwrites). Quick-save/load (`0x42E1A0`, keys 0x35/0x36) uses the slot found by `0x477640(name)` (full path or case-insensitive file-name part).
- Header trailing flag byte = the `flag` argument: 1 from `0x472D10`, script-supplied from the built-in, 0 for manual/quick saves (samples: M1 auto 0 (script path), M2 auto 1, joan0000 0).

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
header: 11 framed records (writer 0x478CC0, reader 0x478520) = the save-slot descriptor object (0x1A7 bytes, zeroed by 0x477CF0; filled by 0x478480)
  rec[4]   magic 0x76615352 "RSav"              ; the ONLY header check in the loader ("Invalid file format.")
  rec[4]   slot+2..+5: flags byte + first 3 path chars  ; bytes 00 'S' 'A' 'V' (path at slot+3 starts "SAVE\"). Loader reads only slot+2; 0x477D80 rejects the save if flags & 0x80
  rec[8]   slot+0x108 FILETIME, save time UTC (GetSystemTimeAsFileTime); the game's list sorts by it
  rec[8]   slot+0x110 FILETIME, local (FileTimeToLocalFileTime)
  rec[1]   slot+0x118 = sys+0x3A game mode (`0xA500C2`); 9 = in-mission play in all samples
  rec[1]   slot+0x119 = sys+0x3B (`0xA500C3`); 0x0C in all samples, no consumer found (display only). Write 0x0C
  rec[4]   slot+0x19F = game-date object +8: i32 current game DAY NUMBER (`0xA47BB0`). 0x00223A26 in all samples = 1429-04-29. NOT a build stamp
  rec[4]   slot+0x1A3 = game-date object +0xC: f32 time of day, minutes (`0xA47BB4`)  (900.00 at the Mission 2 auto-save, 902.94 in a save 29.6 s later)
  rec[128] slot+0x11A description, NUL-padded, Windows-1252
  rec[4]   slot+0x19A = current mission number (`0xA58FA7`) (1 / 2 / 2)
  rec[1]   slot+0x19E autosave flag (0 / 1 / 0, §1a)
body (writer 0x474EC0), 20 times:
  rec[4]   marker 0x2FACEBEE        (bytes 04 00 EE EB AC 2F)
  section k
rec[4]    marker 0x2FACEBEE        (end marker; file ends here)
```
The header is 0xBD (189) bytes in every sample. The loader reads each record with `min(prefix, expected)`, validates only the magic (plus the `flags & 0x80` reject), and **does not validate the `0x2FACEBEE` markers** (each is `read_rec(4)` into a dummy, only I/O success is tested). The other header fields (`+0x118/+0x119/+0x19A/+0x19E/+0x19F/+0x1A3`) are display info only. Go may stay strict on retail input but must write every marker exactly. The date record is `{i32 day=0x223A26, i32 year=1429, i32 day, f32 minutes, i32 29, i32 4, i32 1429, …}`.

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

Schema status: sections 1, 2, 5–10, 12, 13, 15, 16, 17 validated earlier (§3.5); sections **3, 4, 11, 14, 18, 19, 20 now have exact grammars (§3.6, Ghidra g6)** verified against the 3 samples, so all 20 sections are schema-known. Section 1 note: the writer first does `+0x40 += time(0) − +0x3C` (accumulated play seconds); `+0x3C` is wall-clock `time()` at save and the reader overwrites it with `time(NULL)`.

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
| 3 `world_array` | `0x485070` | `rec[0x92]` + sub-lists (`0x484AD0`, `0x484E00`), §3.6 |
| 6 `news_array` | `0x4830B0` | `rec[0x52]` |
| 7 `nation_array` | `0x47F660` | `rec[0x1545]` + `0x47F5E0` loop + up to 3 optional `u16` lists (pointer flags `+0x1531`, `+0x1539`, `+0x1541`) |
| 8 `place_array` | `0x47FC80` | `rec[0x1F6]` + `put_short` |
| 12 `throw_item_array` | `0x482DC0` | `rec[0x6C]` |
| 13 `unit_array` | `0x47DBE0` | see §3.5 |
| 14 `profile_array` | `0x483250` | `rec[0x48]` `rec[0x20]` + counted lists; **differs from `Player.dat`** (§3.6, 4-byte counts) |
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
**Marshal scope (spike, historical):** `sav.Marshal()` re-encodes from structs only the 6 fixed-record sections (1, 2, 5, 15, 16, 17). The array sections (6–10, 12, 13) are validated on read and written back from their verbatim `Raw` bytes. The remaining 7 sections are opaque spans copied verbatim. Byte identity therefore proves the container and fixed sections, and proves that the array schemas consume their sections exactly. It does not yet prove a struct → bytes encoder for arrays (production work, M12).
Caveat: splitting at markers relies on the 6-byte marker pattern not occurring inside section data. It held in all samples. The production codec walks sections by schema (§3.5) instead.

### 3.5a Ignored / stale bytes table [C] (Q3.11, Ghidra g6)
What the loaders overwrite or only truth-test, with the deterministic value Go writes:

| Where | Ignored (overwritten or only truth-tested) | Go value |
|---|---|---|
| Header | everything except magic; `slot+2` bit 0x80 rejects; `+0x118/+0x119/+0x19A/+0x19E/+0x19F/+0x1A3` display only | per §3 |
| Markers | not compared | `0x2FACEBEE` |
| Section 1 | `+0x3C` (overwritten with `time(NULL)` on load); writer folds `+0x40 += time(0)−+0x3C` | `+0x3C` = unix now, `+0x40` = accumulated seconds |
| Section 2 | `sys+0x4A` forced to 1 after load | 1 |
| Section 3 | `e+0x6E` (non-zero test only), `e+0x7A`, `e+0x82` (re-allocated), `arr+0x36` (not stored) | `+0x6E` ≠ 0 iff sub-record present; others 0 |
| Section 4 | `B+0x71C/+0x724/+0x728/+0x730` and `S+0x10/+0x283` re-allocated; pointer fields `e+0x19E/+0x1A2`, `o+1/+5` only non-zero tests | 0 (1 for "present") |
| Section 14 / `Player.dat` | profile `+0x24/+0x2C/+0x34` pointers; duplicate counts `+0x20/+0x28/+0x30/+0x40` inside `rec[0x48]` | 0 |
| Section 18 | `0x77xxxxxx` / `0x007B71E6` words in the 0xE0 records = **uninitialised stack residue** of the script parser `0x4F9330` (slots a shape type does not use are never written) [C, h6]; consumers select slots by shape type (`+0x48+i`), so they are not read [S] | 0 in every unused slot (`Territory.ZeroResidue`); used slots per §3.7a; retail round-trip keeps bytes verbatim |
| Section 19 | **not residue**: `+0x13/+0x17/+0x1B/+0x1F` are f32 (x, z, extent a, extent b) for trigger types `0x100/0x1000/0x800`; only arg slots a type does not use (e.g. type `0x20`) hold stack residue [C, h6] | model the fields (§3.7b); 0 in unused args |
| Section 8 | place `+0x1D6,+0x1DA,+0x1E2,+0x1E6,+0x1EA,+0x1EE,+0x1F2` zeroed by the reader (stale pointers) [C, h6] | 0 |
| Section 12 | throw item `+0x04,+0x26,+0x2E,+0x66` zeroed by the reader [C, h6] | 0 |
| Section 20 | `e+0x17`, `e+0x1B` pointers | 0 |
| Free list | second dword of each entry = allocator poison | `0xEEEEEEEE` |
| `CONFIG.DAT` | `+0x14..+0x16` zeroed after load; binding entry bytes `+0..+0x21` | 0 |
Sections 7/9/10/13 were not re-audited here (S06 owns them).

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


### 3.6 The seven formerly opaque sections [C] (Ghidra g6 Q2.8, each verified by exact consumption of all 3 samples)
Notation: `rec(n)` = framed record, `long`/`short` = 4/2 raw bytes. Reader order from `0x4735C0`: 1 `4767C0`, 2 `476990`, 3 `4855B0`, 4 `4848A0`, 5 `483B50`, 6 `4831C0`, 7 `47FB30`, 8 `47FF50`, 9 `480CE0`, 10 `4820D0`, 11 `482C60`, 12 `482F70`, 13 `47D8F0`, 14 `4839C0`, 15 `485930`, 16 `485BF0`, 17 `4845A0`, 18 `485DC0`, 19 `485F50`, 20 `486280`. `DynArrayB trailer` as §3.2a.

**Section 3 `world_array`** (writer `0x4854C0`, element `0x485070`, reader `0x4855B0/0x485130`):
```
put_long(arr+0x2E); put_long(arr+0x32); put_long(slotCount)
for recno 1..slotCount: empty -> put_short(0) ; else put_short(1); element
DynArrayB trailer
element: rec[0x92] e ; if e[+0x6E] != 0: rec[0xD5] (0x484AD0) ; repeat e[+0x72] times: rec[0xAC] (0x484E00)
```
Samples: header (1,1,1), one element, `e+0x72` = 1/2/2. Reader: `e+0x6E` only tested non-zero; `e+0x7A/+0x82` re-allocated with `e[+0x76]*4` bytes (`+0x76` = capacity, must be ≥ `+0x72`; samples 17); `e+0x72` is zeroed and re-incremented while 0xAC items are re-created (`item+0x43` forced 0); `arr+0x36` is recomputed from the recno via `0x420240`.

**Section 4 battle/scenario state** (writer `0x484780`, reader `0x4848A0`). `B` = `0xA58F90`; `S = B+0x17` (`S+0` = mission number `0xA58FA7`, so S is nested in B's dump):
```
rec[0x745] B                          ; includes S at +0x17
rec[0x289] S  (0x483E00)              ; S is written twice
S[+0xC] (i32) × elem1B2(ptr S[+0x10] + i*0x1B2)
elem1B2(S+0x14)                       ; one more, embedded in S
i16(S[+0x287]) × unit element 0x47DBE0(*(S[+0x283]+i*4))   ; section-13 element grammar, NO slot flag, NO free list; count 0 in all samples
i16(B[+0x309]) × obj1A(B+0x30B+i*0x1A)
write_block(B[+0x71C], B[+0x720], 2)  ; u16 w=count, u16 h=2, count*2 bytes ("u16 list A")
write_block(B[+0x728], B[+0x72C], 2)  ; "u16 list B"
elem1B2(e) = rec[0x1B2] e ; if e[+0x19E]!=0: put_short(strlen(p1)+1); rec(p1, strlen(p1)+1)
                          ; if e[+0x1A2]!=0: put_short(strlen(p2)+1); rec(p1 /* sic */, strlen(p2)+1)
obj1A(o)   = rec[0x1A] o ; if o[+1]!=0: put_short(L1); rec(s1, L1) ; if o[+5]!=0: put_short(L2); rec(s2, L2)   ; L = strlen+1
```
**Original string bug, reproduced in retail files [C]:** in `0x483B90` the *second* string of an `elem1B2` is written from the **first** string's pointer (`+0x19E`) but with the second string's length. Sample M1: first `"The Arrival\0"` (12 B); second written as `"The Arrival\0"` + 19 stale heap bytes (31 B). The loader (`0x483CA0`) just reads the bytes back. Go must emit the first string's bytes zero-padded to `len(second)+1`. `0x4841D0` (obj1A) has no such bug. Reader: `B` is read first, then `B[+0x71C]`, `B[+0x728]` and capacities `B[+0x724]`, `B[+0x730]` are overwritten (new buffers of count+10 u16 filled from the two blocks; counts `B[+0x720]`, `B[+0x72C]` must be real); `S[+0x10]`, `S[+0x283]` re-allocated; `S[+0xC]`, `S[+0x287]`, `B[+0x309]` are real counts. Content: elem1B2 = stage title/subtitle, obj1A = objective lines (second string = location); blocks empty in M1, 1 entry (`0x0048`) in M2/joan0000. Strings Windows-1252, NUL-terminated, length includes the NUL.

**Section 11 `modify_item_array`** (writer `0x482B50`, reader `0x482C60`):
```
put_long(slotCount)
for recno 1..slotCount: empty/not saved -> put_short(0) ; else put_short(1); put_short(element[+4] as i16)   ; only when 0x4A4050()!=0 for the item (element[+10] i16 selects it via 0x425CE0)
DynArrayB trailer
```
Reader: flag 0 = empty; else `id = get_short`, element rebuilt via `0x425D20(id)`; then trailer `0x585BB0`; afterwards for every entity with kind (`+0x4E`) 1 or 2 and virtual `+0x44` true, `0x49F370(recno)`. Samples: 101 / 246 / 246 slots. The id is the entity/item recno of the modified item.

**Section 14 `profile_array`** (writer `0x4838E0`, element `0x483250`, reader `0x4839C0/0x483430`):
```
put_long(slotCount); put_short(arr+0x2E)
for recno 1..slotCount: empty -> put_short(0) ; else put_short(1); profile
DynArrayB trailer
profile: rec[0x48] P ; rec[0x20] name
  put_long(P+0x20 = nChars) ; nChars × rec[0x20] character codes
  nChars × character: rec[0x20] code ; hero ; put_short(c+0x25 = n) ; for slot 1..n non-null: hero
  put_long(P+0x28 = n1) ; n1 × put_short   ; put_long(P+0x30 = n2) ; n2 × put_short
  put_long(P+0x40)                          ; RTS command points (2000 in samples)
hero = rec[0x432]; rec[0x3B]; (rec[4] p; if p!=0: put_long(n)+n×rec[8]); if hero[+0x1C1]!=0: equipment (§3.5)
```
**Difference from `Player.dat` (§5) [C, loud]:** here the list counts and the tail value are **`put_long` (4 bytes)** and the lists are `n × put_short`; `Player.dat` (`0x4C8810`/`0x4C8BB0`) uses `put_short(count)` + raw `block(n*2)` and `put_short(P+0x40)`. Section 14 is also record-mode (each hero record has its `u16` prefix). Samples: 1 slot ("Player"); M1 nChars=0, n1=n2=0, cp=0 (136 B); M2/joan0000 nChars=2, one short each, cp=2000. Reader re-allocates `P+0x24/+0x2C/+0x34` (`nChars*0x77`, `n1*2`, `n2*2`) and overwrites counts `+0x20/+0x28/+0x30/+0x40` from the longs after the lists.

**Section 18 `territory_array`** (writer `0x485D30`, reader `0x485DC0`): `put_long(count)` + `count × rec[0xE0]` (plain DynArray, no slot flags, no free list; 2/3/3 territories = 4 + n·226 B). The record starts with a 32-byte name (`"de la belle ombre"`, `"de Blois"`), type bytes, geometry, and residue words. **Wave 2 [C, h6]: the `0x77xxxxxx` words are uninitialised stack residue, not pointers**; full record map in §3.7a.

**Section 19 `trigger_system`** (writer `0x485E70`, reader `0x485F50`): `rec[1]` (obj+0x1D), `put_long(count)`, `count × rec[0x43]` (no slot flags/free list); 4/2/1 triggers = `3+4+69n` = 283/145/76 B. Record zeroed by ctor `0x4EFF60` then read raw (no fixup). **Wave 2 [C, h6]: the `+0x14/+0x18` words are f32 coordinates inside the packed, unaligned f32 fields (`00 5C 3C 46` = 12055.0 read one byte late), not residue**; record map in §3.7b.

**Section 20 message log** (writer `0x486110`, element `0x486420`, reader `0x486280/0x4864B0`):
```
put_long(+0x2E); put_long(+0x32); put_long(+0x36) ; 9 × put_long(+0x3A+4i) ; 9 × put_long(+0x5E+4i)
put_long(slotCount) ; slots: empty -> put_short(0) ; else put_short(1); element ; DynArrayB trailer
element: rec[0x1F] e ; rec(e[+0x17] char*, i16(e+0x13)+1) ; if i16(e+0x15) > 0: rec(e[+0x1B] char*, i16(e+0x15)+1)
```
Samples: header `[22,22,1,0,1,0…,22,0…]` (M1), `[29,29,2,…]` (M2), `[30,30,2,0,1,30,…,29,1,…]` (joan0000); text lengths 219/193/…; second text 5 or 6. Strings Windows-1252.

**Spike heuristics that production `savecompat` must NOT copy** [C] risk:
1. `units.go` finds K (the 2×K raw longs) by scanning ahead for the next `0x24` record prefix. That is safe only because K = 0 in every sample. Production code must read K from the unit-type table (`+0x1AD`), as the writer does.
2. `items.go` and `facilities.go` infer the derived writer by peeking at the next u16. If a base-only element were followed by a slot whose class id is 0x0B or 0x0C (classes 11 or 12), the peek would misread that class id as an extra-record length. Production code must use an exact class → writer table extracted from the constructors/vtables (`+0x70` items, `+0x54` facilities). The frozen `ItemExtra` map is a sample-derived stopgap.

### 3.7 Sections 6, 8, 12 and the residue records (Ghidra h6 Q3.23/Q3.22) [C]
**Writer/reader pairs.** The g6 addresses `0x4831C0/0x47FF50/0x482F70` are the **readers**; the writers are their neighbours. All three are called from `0x474EC0` in section order. Names from the `"Loading <x>_array"` strings in `0x470D40`.

| Sec | Array | Writer (array / element) | Reader (array / element) | Elem |
|---|---|---|---|---|
| 6 | `news_array` | `0x483130` / `0x4830B0` | `0x4831C0` / `0x4830F0` | `0x52` |
| 8 | `place_array` | `0x47FE80` / `0x47FC80` | `0x47FF50` / `0x47FD00` | `0x1F6` |
| 12 | `throw_item_array` | `0x482EA0` / `0x482DC0` | `0x482F70` / `0x482E00` | `0x6C` |

**Section 6 `news_array`** (plain DynArray): `long count` then `count × rec[0x52]`; no slot flags, no free list, no trailer. The reader appends a zeroed record (`0x584620(0)`) and reads `rec(0x52)` into it; nothing is fixed up. Content = the on-screen news ticker (searched by `0x4B95F0/0x4B93F0`): `+0x00 u8 kind`, `+0x0C i32`, `+0x14 i32` game-day stamp (entries older than `now - 0x3C` are dropped), `+0x18 i32` subject recno; the rest is undecoded. **Validated:** `count = 0` in all 3 samples, so the body is unvalidated [C for grammar, ? for body]. **Go: write `count = 0` for fresh saves** (the news ticker is transient); a live list is written verbatim.

**Section 8 `place_array`** (DynArrayB; validated 32 / 37 / 37 slots, all live, consume-to-marker exact in all 3):
```
long slotCount
for recno 1..slotCount: short flag (0 = empty/free-list member) ; if flag != 0:
    rec[0x1F6] place
    if place[+0x1DE] (u32) != 0: short linkId        ; = recno of the linked object (the hero = 1 in all samples)
DynArrayB trailer                                    ; 0 free entries in the samples
```
Reader `0x47FD00` zeroes `+0x1D6,+0x1DA,+0x1E2,+0x1E6,+0x1EA,+0x1EE,+0x1F2` (stale pointers). If `+0x1DE != 0` it reads the `short`, resolves the object (`0x420240 -> 0x41B3F0`), stores the pointer at `+0x1DE`, calls `0x4366F0`, re-places it (`0x42B350` over `+0x2A,+0x2E,+0x32,+0x3A`) and calls the owner-nation hook `0x44F5C0(+0x26)`. There is no per-element flag besides the slot flag. Place record (created by script `CreatePlace`, `0x559FF0`; the rest is zero, `memset` by `0x422B50`): `+0x00 i32` recno, `+0x04 char[0x20]` name (`"First_Wave_Place"`, `"Defend Gate Place"`), `+0x26 i32` owner nation, `+0x2A/+0x2E/+0x32 f32 x3` position, `+0x3A 6×u32` orientation/box, `+0x1DE u32` link present, `+0x1D6..+0x1F2` stale pointers. Go: keep the body as opaque bytes with typed accessors; write stale dwords 0 and `+0x1DE` = 1 iff a link exists.

**Section 12 `throw_item_array`** (DynArrayB; validated 6 / 0 / 0 slots, consume-to-marker exact): `long slotCount`; per slot `short flag`, `rec[0x6C]` when non-zero; DynArrayB trailer. Reader `0x482E00` zeroes `+0x04,+0x26,+0x2E,+0x66`. The element is an in-flight projectile/throw effect (`0x4EA700 -> 0x507FC0`; `+0x0C` kind 0/1/2/4/5, `+0x08` entity recno, `+0x2A` attacker recno, `+0x36` damage%). M1 has 6 slots, all empty, free list (bottom to top) `1,5,2,3,6,4`; M2/joan0000 have `count 0`. **Go: write `slotCount = 0` and trailer 0 for fresh saves** (a projectile in flight at save time is lost; the loader zeroes its pointers anyway). Round-trip of retail keeps slots and free list verbatim.

#### 3.7a Section 18 territory record `0xE0` (script `CreateTerritory`, `0x4F9330`) [C]
`0x4F9330` parses a territory into nine stack `u32[4]` arrays (one slot per shape, max 4 shapes) and copies them into the record; slots a shape type does not use are never written, hence the residue words (`0x77147A2C`, `0x007B71E6` = a CRT code address, `0x776CF468`, `0x771479F8`, identical every session because stack depth and DLL image are the same).
| off | type | meaning |
|---|---|---|
| +0x00 | i32 | recno |
| +0x04 | char[0x20] | name (`strncpy 0x20`) |
| +0x25 | u8 | settlement type: settlement 0, small_camp 1, large_camp 2, castle 3, paris 4 |
| +0x26 | u8 | terrain 0..5 from the first keyword (`castle` 3, `church` 4, `forest` 5; 0..2 other keywords) |
| +0x27 | u8 | shape count n (1..4) |
| +0x28,+0x2C,+0x30,+0x34 | i32 x4 | bounding box |
| +0x38 | i32 | owner nation id, -1 = neutral |
| +0x3C | char[8] | `ScrName` |
| +0x45 | u8 | `DisableBeingAttacked` |
| +0x48+i | u8[4] | shape type of shape i: 0 rectangle, 1 circle, 2 quadrilateral |
| +0x4C + 16s + 4i | i32 | coordinate slot s (0..8) of shape i |
Rectangle uses s0..s3, circle s0,s1 and **s8** (radius at `+0xCC+4i`; samples `0x3E8`, `0x578`), quadrilateral s0..s7. `+0x44/+0x46/+0x47` are unwritten residue too. Confidence: high for "stack residue" (code), medium-high for "never read" (consumers pick slots by shape type; not individually audited). **Go:** write 0 in every slot a shape does not use (`Territory.ZeroResidue`), fill used slots per the table; retail round-trip keeps bytes verbatim.

#### 3.7b Section 19 trigger record `0x43` (packed; writer `0x47E200`, created `0x4EEF00`, `memset(0)` by `0x4EFF60`) [C]
| off | type | meaning |
|---|---|---|
| +0x00 | u32 | trigger type bit (`0x100`, `0x1000`, `0x800`, `0x20`, `4`, `8`, `0x80` seen) |
| +0x04 | i32 | arg (2 or 4 in samples) |
| +0x08 | i16 | id (place/territory/unit recno) |
| +0x0A | i32 | |
| +0x0E, +0x10 | i16, i16 | |
| +0x12 | u8 | |
| +0x13, +0x17, +0x1B, +0x1F | 4 x i32/f32 | for types `0x100/0x1000/0x800` **f32: x, z, extent a, extent b** (e.g. `12055.0, 13201.0, 165.0, 60.0`; `3868.0, 10147.0, -462.0, 2000.0`) |
| +0x23 | u8 | |
| +0x26, +0x2A | i32 | |
| +0x2E | u8 | |
| +0x3F | i32 | stored only for types 4, 8, 0x80 |
Type `0x20` (M2 last record) holds uninitialised args (`0x4A37BE, 0x12445CC0 ...`) because the creating script call has no such args (residue, ignored). Verified on 5 of 6 sample records. Go: model the fields, write 0 in args a type does not use (`Trigger.Float/SetFloat`).

## 4. `CONFIG.DAT` [C] raw dump, field map (Q1.4, Ghidra g6; widget names from h5)
- **`CONFIG.DAT` is a raw dump of the options object at `0xA57FB8`, bytes `[0, 0xB05)`** (2,821 B), written by `0x45A9F0 → 0x45AD80` (`write_rec(this, 0xB05)` in raw mode) and read by `0x45AAF0 → 0x45ADC0` (`read_rec(this, 0xB05)`), accepted **only if `GetFileSize == 0xB05`**. **File offset == object offset.** `0x45AAF0` passes `restore = 0`, so everything in the file is loaded; afterwards it clears `+0x14..+0x16`. Size mismatch or missing file → first-run flag `0xA5D871 = 1`, CPU calibration `0x45C8C0`, defaults `0x459E30` (= `0x459EC0`, `0x459F30`, `0x459FB0`, `0x45A010`). After load `0x45B240` downgrades options the hardware cannot do (Go may ignore). The object is the options object, **not** the sys object `0xA50088`; the "`sys+0x9C…`" options of Q1.5 live here. The options object also holds the current profile name/index used by `0x4C9CD0` (`SAVE\<name>.dat`).
- Defaults marked `cpu` depend on CPU MHz `m = DAT_00A485EC / 1e6`. Confidence: **C** confirmed-by-code, **S** strong inference, **M** medium, **?** unknown.

| Off | Size | Default (file if different) | Meaning | Conf |
|---|---|---|---|---|
| 0x00 | i32 | `0x9FB1CA[idx]` → 1 | group-1 value #1 | ? |
| 0x04 | u8 | `0x9FB1DB[idx]` → 1 | group-1 value #2 | ? |
| 0x05, 0x06 | u8, u16 | 1, 0x2D | ? | ? |
| 0x08, 0x09 | u8, u8 | 1, 2 | ? | ? |
| 0x0A | u8 | 1 (file 0) | **Game Level 0..3** = Easy/Normal/Hard/Very Hard (options Game page radio; switch in `0x511F80`, scaling `0x512070`; menus `0x70ACB0`, `0x742C80`); `0x45A010` does not set it | C (h5) |
| 0x0F, 0x10 | u8, i32 | 0, 0x14 | ? | ? |
| 0x14..0x16 | u8×3 | 0 | cleared after load | C |
| 0x17 | char[21] | "Player" | current profile name | C |
| 0x2C, 0x2D | u8, u8 | 0, 1 | ? | ? |
| 0x2E | u16 (i32 slot) | 1 | current profile index | C |
| 0x32..0x36 | u8, u8, u8, u16 | 0, 1, 5, 3 | ? | ? |
| 0x37 | u8 | 2 | **tooltip level** 0/1/2 (`0x489400`, `0x488C00`; 2 enables the second text block after 800 ms) | S |
| 0x38, 0x39 | u8, u8 | 0, 1 | ? | ? |
| 0x3A | u16 | 77 | **Music Volume** 0..100 (`0x59B150`, AL gain v*0.01) | C (h5) |
| 0x3C | u16 | 39 | **Environmental Volume** 0..100 (`0x586620`, 3 environmental sources) | C (h5) |
| 0x3E | u16 | 100 | dead "voice volume" slot: no widget, no reader | C (h5) |
| 0x40 | u8 | 1 | sound/voice enable (`0x490EB0` skips mixing when 0); no widget | M |
| 0x41 | u16 | 100 | **Sound Volume** 0..100 (`0x45F6B0`, 12 SFX loop slots) | C (h5) |
| 0x43 | u8 | 1 | **3D Sound** Off/On (`0x454000`: `alDistanceModel` LINEAR_DISTANCE_CLAMPED vs NONE) | C (h5) |
| 0x44..0x4E | 11×u8 | 1,1,1,1,1,1,0,1,1,1,1 | bit-switch group (likely per-channel enables; `+0x4A` read by `0x608E10`, `+0x4E` by `0x5FEC90`) | ? |
| 0x4F | i32 | 20 | ? | ? |
| 0x53, 0x57, 0x5B, 0x5F, 0x63, 0x67 | 6×i32 | 0,100,100,90,100,70 | HUD/aux values; no widget (h5 §2.6); keep defaults | ? |
| 0x6B | i32 | 3 | **Input Method**: radio Keyboard -> 0, Keyboard & Mouse -> 3, Gamepad -> 1 (page-close handler `0x73CA80` applies it via `0x42E040`) | C (h5) |
| 0x6F | f32 | 0.0 | **Mouse Sensitivity** `(slider-10)/10`, clamped [-1,1] (slider 0..20), into input object `+0xE1` | C (h5) |
| 0x73 | u8 | 0 | **Invert Mouse** 0 normal / 1 inverted | C (h5) |
| 0x74 | u8 | 0 | **Riding Mode** A/B | C (h5) |
| 0x75 | u8 | 0 | **Melee Auto-Targeting**: On = 0, Off = 1 (reader `0x434270` tests `DAT_00A5802D == 0`; confirmed by i30a) | C |
| 0x76 | f32 | 90.0 | **Riding Camera Rotation Angle**, degrees (slider 0..180). **Not the field of view** (earlier "likely FOV" guess is wrong) | C (h5) |
| 0x7A, 0x7E | i32, i32 | 0, 0 | ? | ? |
| 0x82, 0x86, 0x8A, 0x8E | i32×4 | 1024, 768, 32, 60 | screen width, height, colour depth, refresh | S |
| 0x92..0x97 | u8×6 | 1,2,3,5,1,1 | ? | ? |
| 0x98 | i32 | 0x2001 | **Draw Distance**: slider v (0..20) → `v*0x3C00/20 + 0x401` (1025..16385); `_DAT_00A48CD4` (`0x74A700`); also the mission far plane `D` (doc 06 §6b) | C |
| 0x9C | u8 | cpu: m<1001→1, m<1501→2, else 3 (file 2) | **Shadow level** 0..3 = No/Low/Medium/High (radio; `0x5EE140(level != 0)`) | C (h5) |
| 0x9D | u8 | cpu: m<1001→0 else 1 | **water reflection level** 0..2 (2 needs cube/pixel-shader caps, `0x45B240`; forced off on "geforce3" with level 2) | C role (h5/h7) |
| 0x9E | u8 | 1 | **bump water** flag (needs caps bit `0x200000` + 256×256 RT format) | C role (h7) |
| 0x9F | u8 | cpu: m<701→0 else 1 | **Dynamic Grass** Off/On (`0x464600` toggles `dyngrass`); forced 0 when draw distance slider = 0 | C |
| 0xA0 | i32 | 800; cpu: m<701→500; m<2000→`(((m−700)*11/0x514)+5)*100`; else 1600 (file 1600) | **Dynamic Grass Draw Distance** = slider(0..100)×20 (0..2000; `0x4644D0` clamps ≥100) | C |
| 0xA4 | i32 | 50; cpu: m<701→30; m<2000→`(((m−700)*5/0x514)+3)*10`; else 80 (file 80) | **Dynamic Grass Draw Density** raw slider 0..100 (`0xA5805C`, `0x465A20`) | C (h5) |
| 0xA8 | f32 | −0.2 (file 0.0) | **Brightness**: slider 0..100 -> `(s−50)*0.02` (−1..+1), `0x602A50` | C (h5) |
| 0xAC | f32 | 1.1 (file 1.44) | **Contrast**: `s≤50: s*0.01+0.5`, else `(s−50)*0.04+1.0` (0.5..3.0), `0x602AD0` | C (h5) |
| 0xB0 | f32 | 1.0 (file 0.85) | **Gamma**: `s≤50: s*0.01+0.5`; `51..75: (s−50)*0.08+1.0`; `≥76: (s−75)*0.12+3.0` (0.5..6.0), `0x602B50` | C (h5) |
| 0xB4 | u8 | 0 | "use stored key bindings" flag; if non-zero `0x4CC220` applies them | C |
| 0xB5 | 0xA50 B | zeros | **55 × 0x30-byte key-binding entries**: copy of the runtime table (`count = param_1+0x10`); `0x4CC380` sets `+0xB4 = 1` and `memcpy(+0xB5, table, count*0x30)`. `0x4CC220` restores per entry only `+0x22` (u8), `+0x23` (u8), `+0x24`, `+0x28`, `+0x2C` (u32 each); bytes `+0..0x21` (stale name/pointers) are ignored | C |

Total `0xB05 = 0xB5 + 0xA50` = 2,821 bytes. **Wave 2 (h5 §2) mapped every option that has an options-menu widget** (audio, video, input, game pages, §4a). Bytes with no widget and no non-default writer (`0x00–0x10`, `0x2C–0x36`, `0x44–0x4E`, `0x53–0x67`, `0x7A/0x7E`, `0x92–0x97`) are HUD/aux toggles changed by hotkeys or never: keep the `0x45A010` defaults (`+0x33=1 +0x34=5 +0x35=3 +0x37=2 +0x38=0 +0x39=1 +0x3E=100 +0x40=1 +0x44..48=1 +0x49=0 +0x4A..4E=1 +0x4F=20 +0x53=0 +0x57=100 +0x5B=100 +0x5F=90 +0x63=100 +0x67=70 +0x92=1 +0x93=2 +0x94=3 +0x95=5 +0x96=1 +0x97=1`). RT3.4 is no longer needed for the widget bytes.

### 4a. Options menu to `CONFIG.DAT` map [C] (h5 Q1.16/Q1.17; object `0xA57FB8`, file offset == object offset)
Options changes are **applied live**: each widget handler writes the CFG byte and calls the engine setter at once (no deferred apply); CONFIRM/CANCEL exist only on the remap-keys page. Pages: 0 main (VIDEO/AUDIO/INPUT/GAME/BACK), 1 video, 2 audio, 3 input, 4 game, 5 remap keys (7-way category combo + 10 key rows; edits the `+0xB4/+0xB5` blob via `0x4CBA40/0x4CC380/0x4CB410`). DEFAULT resets the page.
| Page | Widget | Byte | Mapping | Default |
|---|---|---|---|---|
| Audio | Music Volume | `+0x3A` u16 | 0..100 -> AL gain v×0.01 | 77 |
| Audio | Environmental Volume | `+0x3C` u16 | 0..100, 3 environmental sources | 39 |
| Audio | Sound Volume | `+0x41` u16 | 0..100, 12 SFX loop slots; re-applied when pause ends | 100 |
| Audio | 3D Sound | `+0x43` u8 | Off 0 / On 1 (`alDistanceModel` NONE / LINEAR_DISTANCE_CLAMPED) | 1 |
| Video | Brightness / Contrast / Gamma | `+0xA8/+0xAC/+0xB0` f32 | see table above | −0.2 / 1.1 / 1.0 |
| Video | Draw Distance | `+0x98` i32 | `s*0x3C00/20 + 0x401` | 0x2001 |
| Video | Dynamic Grass / Distance / Density | `+0x9F` u8 / `+0xA0` i32 / `+0xA4` i32 | Off=0 On=1; `s*20`; raw | CPU-dependent |
| Video | Shadow | `+0x9C` u8 | No/Low/Medium/High = 0..3 | CPU-dependent |
| Input | Input Method | `+0x6B` i32 | Keyboard 0, Keyboard+Mouse 3, Gamepad 1 (only if a joystick exists) | 3 |
| Input | Mouse Sensitivity | `+0x6F` f32 | `(s−10)/10`, [−1,1]; yaw/pitch `k=((sens+1)*0.7+0.2)*0.08`, camera-turn `k=((sens+1)*0.7+0.2)*0.005*dt_ms` | 0.0 |
| Input | Invert Mouse | `+0x73` u8 | 0 normal / 1 inverted | 0 |
| Input | Riding Camera Rotation Angle | `+0x76` f32 | degrees 0..180 | 90.0 |
| Input | Riding Mode | `+0x74` u8 | A 0 / B 1 | 0 |
| Game | Game Level | `+0x0A` u8 | Easy..Very Hard = 0..3 | not set by defaults |
| Game | Melee Auto-Targeting | `+0x75` u8 | On 0 / Off 1 | 0 |
Video defaults are CPU-dependent via `0x45A010` (`mhz = DAT_00A485EC/1e6`): shadow `<1001`→1, `<1501`→2, else 3; reflection `+0x9D = mhz≥1001`; bump water `+0x9E = 1`; grass on `mhz≥701`. Go: `internal/savecompat/config.go` `ConfigOptions` carries these offsets, defaults and ranges (`TestConfigOptionDefaults`). Phase-1 "version code" = the size check (R3.a resolved).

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

### 5a. Profile and save-name encodings [C] (h6 Q3.24)
Names are **raw ANSI bytes**, no conversion anywhere; ASCII in practice, and the game never asks for a profile name (`0x4CA050` has one caller, `0x4C9CD0`, which takes the file name up to the first `.` from the `SAVE\*.dat` list; the other source is CONFIG `+0x17`, default `"Player"` from `0x459FB0`). The profile name is `strncpy(name, x, 0x20)` (a 32-byte name has no NUL). Lookup is case-insensitive (`_stricmp`-style fold, `0x4CA180`). A non-ASCII name can only come from a user renaming `SAVE\<x>.dat` by hand. **Go:** store as `[]byte`/Windows-1252, compare case-insensitively on ASCII only, truncate to 31 chars + NUL on write.

## 6. Load path [S]
`0x478180` has four callers **[C]**: `0x42E1A0` (quick-save, keys 0x35/0x36), `0x4779E0` (dead `_AUTO%03d` wrapper, §1a), `0x65BED0` (named save: mission auto-save via `0x472D10` from `0x4D48F0`, and the script built-in dispatcher `0x649920`), `0x74F230` (save menu). The loader `0x477E80` reads the header with `0x478520` (checks only the `RSav` magic; `0x477D80` also rejects `flags & 0x80`) and then `0x4735C0` reads the 20 sections (marker + body each; markers are not compared). Section 4 holds the stage/flag state; the script VM state is not saved (Q2.18).

## 7. Go mapping
- Package `savecompat` with a **declarative schema** per section: primitive sequence, arrays with slot flags and free lists, conditional sub-records keyed on stored bytes, polymorphic elements keyed on class tags.
- Domain types stay idiomatic. Each persisted type keeps a `retail []byte` shadow of its raw record, so unknown and "don't care" bytes survive round-trips.
- Golden tests: every sample save must round-trip byte-identically. Saves written by Go from fresh state must load in the original game (manual check in Phase 8/S13).

## 8. Open questions & implementation status
- **Go status (Ghidra g6 follow-up):** `internal/savecompat` now has `names.go` (`AutoSaveFileName`/`AutoSaveDescription` from the `t_interf.txr` formats, `ManualSaveFileName`/`NextManualSaveName`, `AutoRotationFileName`), `config.go` (`ConfigDat` raw 0xB05 object with typed accessors, `DefaultConfig(cpuMHz)`, `LoadConfig`, `Bindings`/`SetBindings` over the 55 entries), `encoding.go` (Windows-1252), and `sections_misc.go` (DTOs + parse/marshal for sections 3, 4 incl. the second-string bug via `BuggyStr2`, 11, 14, 18, 19, 20). Header semantics (flags + path prefix, game mode, `sys+0x3B`, day number, autosave flag) are in `sav.go`. **TODO:** confirm a Go-written fresh save loads in the original (T4 checklist, S13), `_AUTO%03d` rotation (dead, skip), save-preview BMP writer (residue zeroing and trigger f32 meaning are now resolved, see below).
- **M6 bootstrap (earlier):** record-mode primitives (`write_rec` incl. ≥ 65,536 zero-prefix, `write_block`, `put_short`/`put_long`, `DynArrayB` free list), `.SAV` header + 20-section splitter, fixed sections (1, 2, 5, 15, 16, 17), full struct-based DTOs for sections **7, 9, 10, 13** with explicit class tables and `KLookup`.
- **Go status (wave 2, h6):** `internal/savecompat/sections_h6.go` implements the exact section 6/8/12 grammars (`ParseNewsSection`, `ParsePlaceSection` with typed place accessors and link short, `ParseThrowItemSection`, `ZeroStale` on place/throw records), the section 18 territory map (`Territory` decode/encode, `ZeroResidue`), and the section 19 trigger map (f32 args via `Trigger.Float`); `config.go` has `ConfigOptions` (offset, kind, default, range per widget byte), `DefaultConfig(cpuMHz)`, slider conversions (`SliderToGamma`, `SliderToDrawDistance`), mouse sensitivity math; `names.go`/`encoding.go` cover §1a and §5a. Tests: `sections_h6_test.go` (`TestH6RetailSectionsRoundTrip` over the retail samples when present, `TestH6Synthetic`, `TestConfigOptionDefaults`). **Still TODO:** a Go-written fresh save loading in the original (T4, S13), the news record body, melee auto-target polarity, save-preview BMP writer.
- **Go status (M12 parts 1-2, commits b562670 and 39db2c1):** `savecompat/synth.go` (`SynthesizeSAV(SynthInput)`: header, 20 sections, markers), `views.go` (typed views and `ViewFrom*`/`*FromView` mappers), `worldsynth.go` (section 3), `lightstage.go` (section 16 stage record); `engine/savegame.go` (`saveSession`: save, load, mission check, shadow) and `engine/screens.go` (`saveDirBackend` behind the F7/F8/F9 pages). Retail tests are byte-exact (doc 09 M12). **Nothing written by Go has been loaded in the original yet.** Still differing from a retail save of the same state: section 16 (the 16 dwords `0xA47E08+0x58C..0x5A8` and the two weather records are carried from a load or defaulted), section 17 (zeros), section 19 (0x100 animation triggers with animation id = item record `+6`, script-posted triggers and consumption), section 15 beyond mode, main character, command points, `+0xED` and the camera slot, B bribed counters and profile lists, calendar roll-over, and the entity sections 4/7-13 where the engine has no live items or facilities (doc 10 Q3.26).

### 8.1 Fresh-save recipes (i11/i12) [C]
- **Load never restores the script VM** (`0x41EA60`): it clears the arrays, reads the 20 sections, re-parses `SCRIPT\SCENARIO\<script>.ECS` into a new VM **without running it**, runs and deletes only the `_des` script, rebuilds renderer/camera/minimap, restores the section-16 light blocks and sets the mission real-time start to now. `init{}` therefore re-runs on the next tick over the loaded world. Go: `saveSession.Load` does the same (re-run `_des`, rebuild the main VM, keep weather).
- **Stage value `+0x19A` of the stage record must be non-zero** (>= 1 once the first tick ran; retail M1 6, M2 1, joan0000 2): every shipped `init{}` wraps its one-time setup in `if FUNC("get_scenario_stage") == 0`, so a zero stage value re-creates Joan and the shops after a load. `ValidateSAV` rejects a zero value (`TestValidateRejectsBadStageValue`).
- **B record (section 4, `0xA58F90`, 0x745 bytes):** `B+5` = heroes available from the profile (0 for mission 1, set from mission 2); `B+6` (autosave pending) is already 0 in the file; gold at `B+0x734` and the profile gold `P+0x38` start at **100** for a fresh profile; play time `B+0x740` and `B+0x1F1`; `B+0x1DD` mission clock is overwritten on load.
- **Section 11 index semantics:** a secondary index over the item array; slot `s` holds the recno of a live item whose own record stores the slot (`item rec[+2] == s`); entries are the live items of section 10 whose type category passes `0x4A4050`, in recno order; the free-list second dword may be `0xEEEEEEEE` or `0xFFFFFFFF` and is never read.
- **Section 20 header:** `+0x2E` total count and `+0x32` last id are the record count; **`+0x36` is the current mission number** (set at mission start by `0x4B3160`), not the last record's mission; group heads/counts are per mission (9 groups); `prev/next` follow the global append order; record `+0xF` is the game-clock timestamp.
- **Section 3 (world)** holds no live state: a node table derived from `MAP\<dir>\<world>w.wor` (`CreateGrid`, `CreateNode` blocks, bounds = centre and size x 32) and each node's `.stg` header; `e+0x60 = 1` ("nodes created") is load-critical; the loader zeroes every node's runtime fields and streams the nodes in. The world name comes from the scenario file (`WorldFileName`; M6 shares M5's world, M8 uses `scenario6`). Recipe and validation: i12 §4-§5; Go: `SynthesizeWorldSection`.
- **Section 18 territories** are sorted by name; **section 19** carries the ambient sound triggers (0x800/0x1000) created from each node's `.stg` `CreateTrigger` blocks, in retail order (`TestStageSoundTriggersMatchRetail`).
- **Section 15 fields** modelled: mode (K 0, J 1, FPS 3), main-character recno `+0`, combo level `+0x9D`, command points `+8`, `+0xED` (700.0) and the camera slot; the rest is transient or zeroed by the loader `0x485990`.
- **Open questions:** ~~Q2.8~~, ~~Q2.18~~, ~~Q3.8~~ (§1a), ~~Q3.9~~ (§3 header), ~~Q3.10~~, ~~Q3.11~~ (§3.5a), ~~Q1.4~~ (widget bytes mapped in §4a), ~~Q3.22~~ (residue/f32, §3.7), ~~Q3.23~~ (§3.7), ~~Q3.24~~ (§5a). Open: `sys+0x3B` role, whether `0x4779E0` is truly unreachable, news record body.
