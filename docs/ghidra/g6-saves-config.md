# g6 - Saves / CONFIG (Ghidra headless findings)

Scope: Q1.4, Q2.8, Q3.9, Q3.8, Q3.11, Q2.9 remainder. All addresses are VAs in `joan.exe`.
Method: decompiled writers/readers (Ghidra), then **checked every section grammar against the 3 retail samples** with an independent Python parser (`/private/tmp/claude-501/s/253830098305/scratchpad/agent6/p.py`): sections 3, 4, 11, 14, 18, 19, 20 each consume exactly to the next `0x2FACEBEE` marker in `Mission1-AutoSave.SAV`, `Mission2-AutoSave.SAV` and `joan0000.SAV`.

Notation: `rec(n)` = record-mode `write_rec` (`u16 n` + n bytes). `long` = 4 raw bytes, `short` = 2 raw bytes. "this+X" offsets are inside the in-memory object being dumped.

---------------------------------------------------------------------------
## Q3.8 - auto-save naming  (RESOLVED, confirmed-by-code + sample)

ANSWER. Both names exist; they are two different mechanisms.
1. **Mission auto-save = `SAVE\Mission%d-AutoSave.SAV`**, description `Mission %d Auto Save`. The names are NOT hard-coded in the exe. They come from the localized text resource `Resource\t_interf.txr` section `AUTOSAVE`:
   `80|AUTOSAVE|1|Mission%1d-AutoSave` and `81|AUTOSAVE|2|Mission %1d Auto Save` (found in the file at offset 0x0A3F).
   Code: `0x472D10(mission)` = `0x65BED0( name=0x4DD0E0(mission), desc=0x4DD120(mission), flag=1 )`; `0x4DD0E0` = `0x5A3090(this,"AUTOSAVE",1,arg)`, `0x4DD120` = same with variant 2 (string-table lookup + printf). `0x65BED0` appends `.SAV` (`0x9CFB78` = ".SAV"), finds-or-creates the slot object, writes `SAVE\` + name into slot+3, the description into slot+0x11A, `slot+0x19A = DAT_00A58FA7` (current mission), `slot+0x19E = flag`, then calls `0x478180` (save) and `0x4731E0` (preview BMP) and `0x477B10` (refresh list).
   `0x472D10` is called from `0x4D48F0` (mission start path); `0x65BED0` is also called from the script built-in dispatcher `0x649920` (a script save command). The existing file name in the samples (`Mission1-AutoSave`, `Mission2-AutoSave`) and saved description `Mission 1 Auto Save` match exactly.
2. **`_AUTO%03d.SAV`** (`0x9D35C4`) is used only by `0x477770(out, autoFlag=1)`: a **15-slot rotating** auto-save (`_AUTO000.SAV` .. `_AUTO014.SAV`; picks the first non-existing slot, else the one with the oldest FILETIME at slot+0x108). Its wrapper `0x4779E0` builds the slot, calls `0x478180`, deletes the file if saving failed. `0x4779E0` has **no direct callers** in the binary (no xref even through thunks): dead code or reached only through a pointer. Not observed in samples.
   `0x477770(out, autoFlag=0)` is the manual-save namer: format `SAVE\%s%%04d.%s` with `.SAV`, first free `NNNN` in 0..9999 (`joan0000.SAV`).
3. Quick-save/quick-load (`0x42E1A0`, game keys 0x35 / 0x36) saves to a slot found by `0x477640(name)`; `0x477640` matches a slot by full path or by file-name part (case-insensitive `FUN_007C07B0`).

GO CHANGE. `internal/savecompat` (new `names.go`) or the M12 save-service:
- `AutoSaveFileName(mission) = fmt.Sprintf("Mission%d-AutoSave.SAV", mission)`; description `fmt.Sprintf("Mission %d Auto Save", mission)`. Read both formats from the `t_interf.txr` entries (ids 80/81) so localisations still work. Path = `SAVE\` + name.
- Manual saves: `SAVE\<base>%04d.SAV`, first unused 0..9999 (the original also accepts index 9999 even if the file exists - overwrites).
- `_AUTO%03d.SAV` rotation is optional (dead code) - do not implement unless a caller turns up.
- Header trailing byte (`slot+0x19E`) = `flag` argument: **1 when written by `0x472D10`**, whatever the script passes for the script built-in, 0 for manual/quick saves. In the samples: M1 auto-save 0 (script path), M2 auto-save 1, joan0000 0.

---------------------------------------------------------------------------
## Q3.9 - header bytes and loader header checks  (RESOLVED, confirmed-by-code)

The header is the **save-slot descriptor object** (size 0x1A7, `memset` 0 by `0x477CF0`) serialized by `0x478CC0` and read by `0x478520`. Writer fill (`0x478480`, called at the start of `0x478180`):

| Header rec | Slot field | Value written | Notes |
|---|---|---|---|
| rec[4] magic | local | `0x76615352` ("RSav") | the ONLY header check in the loader |
| rec[4] "\0SAV" | slot+2..+5 | `slot[2] = 0` (flags), `slot[3..5]` = first 3 chars of the path `"SAV"` (path at slot+3 starts with `SAVE\`) | **resolves the `\0SAV` mystery**: it is a flags byte plus the first 3 path characters. Loader reads only 1 byte (`slot+2`); `0x477D80` then rejects the save if `flags & 0x80`. Go writes `00 53 41 56`. |
| rec[8] | slot+0x108 | `GetSystemTimeAsFileTime` (UTC) | |
| rec[8] | slot+0x110 | `FileTimeToLocalFileTime` of the above | |
| rec[1] | slot+0x118 | `DAT_00A500C2` = sys-object game mode byte (sys+0x3A) | 9 = in-mission play mode in all samples |
| rec[1] | slot+0x119 | `DAT_00A500C3` = sys+0x3B | 0x0C in all samples; no consumer found (not applied on load). Write 0x0C. |
| rec[4] | slot+0x19F | `DAT_00A47BB0` = **game-date object + 8** (i32 current game day number) | NOT a build stamp. 0x00223A26 in all samples = day of 1429-04-29 (the date record starts `26 3A 22 00 | 95 05 00 00 (=1429) | 26 3A 22 00 | f32 | 1D (=29) | 04 (=April) | 1429`). |
| rec[4] | slot+0x1A3 | `DAT_00A47BB4` = game-date object + 0xC (f32 time of day, minutes) | |
| rec[128] | slot+0x11A | save description, NUL-padded, **Windows-1252** | |
| rec[4] | slot+0x19A | `DAT_00A58FA7` = current mission number (= first dword of the scenario record, `B+0x17`) | |
| rec[1] | slot+0x19E | autosave flag (see Q3.8) | |

Loader `0x478520` (called from `0x477D80` header list scan and from `0x477E80` real load, which then calls `0x4735C0` for the 20 sections): reads each record with `min(prefix, expected)` semantics into the slot object, checks only `magic == 0x76615352` ("Invalid file format."). Nothing else in the header is validated. **The `0x2FACEBEE` section markers are also not validated** by `0x4735C0` (each is read with `read_rec(4)` into a stack dummy; only the I/O success is tested). Go may stay strict when reading retail files but must write all markers exactly.

GO CHANGE (`internal/savecompat/sav.go`, `SAVHeader`):
- Rename `FileType` -> `Flags byte` + `PathPrefix [3]byte` (write `0,'S','A','V'`), `ModeByte1` -> `GameMode`, `ModeByte2` -> `SysByte3B` (write 0x0C), `BuildStamp` -> `DayNumber uint32` (= date record `+8`, i.e. bytes 8..11 of section 1's `rec[0x50]`), `InGameTimeMin` = date record `+0xC`, `TrailingFlag` = autosave flag. For a fresh save fill these from section 1's record so header and body agree (they always do in samples).
- `SaveTimeUTC/Local`: current FILETIME (100 ns ticks since 1601) UTC and local; the game's own list sorts by `slot+0x108`.

---------------------------------------------------------------------------
## Q2.8 - the 7 remaining `.SAV` sections  (RESOLVED, confirmed-by-code AND by sample parse)

Writers and readers (reader twin order from `0x4735C0`: 1 `4767C0`, 2 `476990`, 3 `4855B0`, 4 `4848A0`, 5 `483B50`, 6 `4831C0`, 7 `47FB30`, 8 `47FF50`, 9 `480CE0`, 10 `4820D0`, 11 `482C60`, 12 `482F70`, 13 `47D8F0`, 14 `4839C0`, 15 `485930`, 16 `485BF0`, 17 `4845A0`, 18 `485DC0`, 19 `485F50`, 20 `486280`).
`DynArrayB trailer` = `put_long(emptyCount)` + (if >0) `rec(emptyCount*8)` of `{i32 recno, u32 0xEEEEEEEE}`, LIFO bottom to top (S12 §3.2a).

### Section 3 `world_array` (writer 0x4854C0, element 0x485070, reader 0x4855B0/0x485130)
```
put_long(arr+0x2E); put_long(arr+0x32); put_long(slotCount)
for recno 1..slotCount:  empty -> put_short(0)
                         else  -> put_short(1); element
DynArrayB trailer
element:  rec[0x92] e
          if e[+0x6E] != 0: rec[0xD5]            ; 0x484AD0 (sub-object)
          repeat e[+0x72] times: rec[0xAC]       ; 0x484E00
```
Samples: hdr (1,1,1), one element, `e[+0x6E]` nonzero (stale pointer used only as a "present" flag), `e[+0x72]` = 1 / 2 / 2.
Reader: `e[+0x6E]` is only tested for non-zero; `e[+0x7A]`, `e[+0x82]` (pointers) are re-allocated with `e[+0x76]*4` bytes each (**+0x76 = capacity, must be >= +0x72**; samples 17); `e[+0x72]` is zeroed and re-incremented while the 0xAC items are re-created (`item[+0x43]` forced 0). `arr+0x36` (pointer) is recomputed from `arr+0x32` (recno) via `0x420240`; it is not in the file.
Go: write `+0x6E` = any non-zero (retail stale heap value is irrelevant) iff the `0xD5` sub-record is present; `+0x7A`,`+0x82` = 0; `+0x76` = 17 (retail value) or >= count.

### Section 4 battle/scenario state (writer 0x484780, reader 0x4848A0)
Object `B` = `0xA58F90`; `S = B + 0x17` (`S+0` = mission number `DAT_00A58FA7`, so the scenario record is nested inside B's own dump).
```
rec[0x745]  B                                   ; includes S at +0x17
rec[0x289]  S          (0x483E00, this=S)        ; yes: S is written twice
repeat S[+0xC] (i32) times: elem1B2(ptr S[+0x10] + i*0x1B2)
elem1B2(S+0x14)                                  ; one more, embedded in S
repeat i16(S[+0x287]) times: unit element 0x47DBE0(*(S[+0x283] + i*4))   ; same grammar as section 13 element, NO slot flag, NO free list; count = 0 in all samples
repeat i16(B[+0x309]) times: obj1A(B + 0x30B + i*0x1A)
write_block(B[+0x71C], B[+0x720], 2)             ; u16 w=count, u16 h=2, count*2 bytes   ("u16 list A")
write_block(B[+0x728], B[+0x72C], 2)             ; "u16 list B"
elem1B2(e) = rec[0x1B2] e
             if e[+0x19E] != 0: put_short(strlen(p1)+1); rec(p1, strlen(p1)+1)
             if e[+0x1A2] != 0: put_short(strlen(p2)+1); rec(p1 /* sic */, strlen(p2)+1)
obj1A(o)   = rec[0x1A] o
             if o[+1] != 0: put_short(L1=strlen(s1)+1); rec(s1, L1)
             if o[+5] != 0: put_short(L2=strlen(s2)+1); rec(s2, L2)
```
**ORIGINAL BUG, reproduced in the retail files [loud]:** in `0x483B90` the second string of an `elem1B2` is written from the FIRST string's pointer (`+0x19E`) but with the second string's length. Sample (M1): first string `"The Arrival\0"` (12 bytes), second string written as `"The Arrival\0" + 19 bytes of heap bytes` (31 bytes). The loader `0x483CA0` just reads the bytes back into `e[+0x1A2]`. Go must emit `first_string_bytes` padded with zeros to `len(second)+1` (deterministic choice for the heap bytes). When only the first pointer is set there is no issue. (`0x4841D0`, used for obj1A, has no such bug.)
Reader details: `B` is read first, then `B[+0x71C]`, `B[+0x728]` (pointers) and capacities `B[+0x724]`, `B[+0x730]` are **overwritten**: new buffers of `count+10` u16 are allocated and filled from the two blocks, so the stale pointer/capacity bytes inside the 0x745 dump are ignored; `B[+0x720]`, `B[+0x72C]` (counts) must be the real counts. `S[+0x10]` and `S[+0x283]` pointers are re-allocated; `S[+0xC]`, `S[+0x287]`, `B[+0x309]` are real counts. The non-null tests on `+0x19E/+0x1A2/+1/+5` use the stored bytes: write any non-zero for "present".
Content seen: elem1B2 = stage title/subtitle (`"The Arrival"`), obj1A = mission objective lines (`"Safely reach and enter Orl\xE9ans."`, location in second string), blocks empty in M1, 1 entry each (`0x0048`) in M2/joan0000. Strings are **Windows-1252, NUL-terminated, length includes the NUL**.

### Section 11 `modify_item_array` (writer 0x482B50, reader 0x482C60)
```
put_long(slotCount)
for recno 1..slotCount:
    if slot empty / not saved: put_short(0)
    else: put_short(1); put_short(element[+4] as i16)      ; only when 0x4A4050()!=0 for the element's item (element[+10] i16 selects the item via 0x425CE0)
DynArrayB trailer
```
Reader: per slot `flag = get_short`; flag 0 -> empty slot; else `id = get_short`, element rebuilt via `0x425D20(id)`; then trailer `0x585BB0`; afterwards for every entity with kind (`+0x4E`) 1 or 2 and virtual `+0x44` true, calls `0x49F370(recno)`. Samples: 101 / 246 / 246 slots (the flagged ids are the dense run 1..N plus higher ranges, M1 `[1..27, 763..]`). The id is the entity/item recno of the modified item.

### Section 14 `profile_array` (writer 0x4838E0, element 0x483250, reader 0x4839C0/0x483430)
```
put_long(slotCount); put_short(arr+0x2E as i16)
for recno 1..slotCount: empty -> put_short(0)
                        else -> put_short(1); profile
DynArrayB trailer
profile:
  rec[0x48] P ; rec[0x20] name
  put_long(P+0x20 = nChars)
  nChars x rec[0x20]                      ; character codes ("JEAN_DE_METZ", "JOAN_OF_ARC")
  nChars x character:  rec[0x20] code ; hero ; put_short(i16 c+0x25 = n) ; for slot 1..n with non-null ptr: hero
  put_long(P+0x28 = n1) ; n1 x put_short   (P+0x2C list)
  put_long(P+0x30 = n2) ; n2 x put_short   (P+0x34 list)
  put_long(P+0x40)                         ; RTS command points (2000 in samples)
hero = rec[0x432]; rec[0x3B]; (rec[4] p; if p!=0: put_long(n)+n*rec[8]); if hero[+0x1C1]!=0: equipment (S12 §3.5, identical to unit element)
```
Samples: 1 slot ("Player"); M1: nChars=0, n1=n2=0, cp=0 (136 bytes); M2/joan0000: nChars=2, 1 and 1 shorts, cp=2000.
**Differences from `Player.dat` (loud):** in `.SAV` the list counts and the tail value `P+0x40` are written with `put_long` (4 bytes) and the lists as `n x put_short`; in `Player.dat` (writer 0x4C8810, reader 0x4C8BB0) they are `put_short(count)` + `block(n*2)` (raw, no prefix) and `put_short(P+0x40)`. S12 §5 is right for `Player.dat`; section 14 must not reuse it. Also section 14 is record-mode so each hero record has its `u16` prefix.
Reader: `P+0x24/+0x2C/+0x34` pointers are re-allocated (`nChars*0x77`, `n1*2`, `n2*2`); counts `+0x20/+0x28/+0x30/+0x40` are overwritten from the longs after the lists, so the copies inside `rec[0x48]` are redundant; stale pointer bytes are ignored. A null character hero slot is simply not written; the reader reads exactly the stored count.

### Section 18 `territory_array` (writer 0x485D30, reader 0x485DC0)
```
put_long(count) ; count x rec[0xE0]       ; plain DynArray: NO slot flags, NO free list
```
Verified: 2 / 3 / 3 territories = 4 + n*226 bytes. Reader: `operator_new(0xE0)`, raw read, no fixups. The 0xE0 record (see sample) starts with the 32-byte name (`"de la belle ombre"`, `"de Blois"`), flags, geometry and then fields holding the identical constant values `0x77xxxxxx` (`2c7a1477`, `e6717b00`, `68f46c77`, `f8791477`) in both sessions: stack/DLL-address residue. [strong-inference] never dereferenced; Go writes 0 and a load test (RT) should confirm.

### Section 19 `trigger_system` (writer 0x485E70, reader 0x485F50)
```
rec[1] (obj+0x1D) ; put_long(count) ; count x rec[0x43]       ; no slot flags / free list
```
Verified: 4 / 2 / 1 triggers: `3+4+69n` = 283 / 145 / 76. Record is `memset` 0 by ctor `0x4EFF60` then read raw. The record created by `0x4EEF00 -> 0x47E200` from script trigger calls; **bytes +0x14 and +0x18 hold `0x0046xxxx`-looking values (`0x463C5C/0x464E44`, `0x461274/0x460E0C`) of unknown meaning** (not code addresses; maybe packed ids/offsets). Unresolved: Go should round-trip them verbatim from the engine's trigger model once the trigger struct is mapped (S08).

### Section 20 message log (writer 0x486110, element 0x486420, reader 0x486280/0x4864B0)
```
put_long(+0x2E); put_long(+0x32); put_long(+0x36)
9 x put_long(+0x3A + 4i) ; 9 x put_long(+0x5E + 4i)
put_long(slotCount)
for recno 1..slotCount: empty -> put_short(0)
                        else -> put_short(1); element
DynArrayB trailer
element: rec[0x1F] e
         rec(e[+0x17] (char*), i16(e+0x13) + 1)                    ; always
         if i16(e+0x15) > 0: rec(e[+0x1B] (char*), i16(e+0x15) + 1)
```
Samples: header `[22,22,1, 0,1,0..., 22,0...]` (M1), `[29,29,2,...]` (M2), `[30,30,2, 0,1,30,..., 29,1,...]` (joan0000); element text lengths 219/193/..., second text length 5 or 6. Reader re-allocates `+0x17`/`+0x1B` (stale), uses i16 lengths at `+0x13`/`+0x15`. Strings are Windows-1252.

GO CHANGE. In `internal/savecompat` add DTOs + `Parse/Marshal` for sections 3, 4, 11, 14, 18, 19, 20 mirroring the grammars above, using the existing `recordio.go` primitives (`DynArrayB` trailer helper already exists for 7/9/12/13). Keep the retail 0x92/0xD5/0xAC/0x745/0x289/0x1B2/0x1A/0x1F/0xE0/0x43 records as opaque `[]byte` with typed accessors only for the count/pointer-flag/length fields named above (they decide the grammar). Section 4's `S` record must be written both as part of `B` and standalone (keep them consistent). Remove sections 3, 4, 11, 14, 18, 19, 20 from the "opaque span" list; `TestRoundTrip` should then cover 20/20 sections. All seven schemas were verified against the samples with exact consumption.

---------------------------------------------------------------------------
## Q3.11 - stale/garbage bytes the loaders ignore  (mostly confirmed-by-code)

| Where | Ignored (overwritten or only truth-tested) | Go deterministic value |
|---|---|---|
| Header | everything except magic. `slot+2` bit 0x80 rejects the load. `+0x118/+0x119/+0x19A/+0x19E/+0x19F/+0x1A3` are display info only. | as in Q3.9 |
| Markers | not compared | write `0x2FACEBEE` |
| Section 1 (date) | `+0x3C` (real `time(NULL)` at save; **reader overwrites it with `time(NULL)`**); the writer first does `+0x40 += time(0) - +0x3C` (accumulated play seconds). | write `+0x3C = unix now`, `+0x40 = accumulated seconds` |
| Section 2 (sys) | `sys+0x4A` is forced to 1 after load | 1 |
| Section 3 | `e+0x6E` (non-zero test only), `e+0x7A`, `e+0x82` (re-allocated), `arr+0x36` (not stored) | `+0x6E` != 0 iff sub-record present; others 0 |
| Section 4 | `B+0x71C`,`B+0x724`,`B+0x728`,`B+0x730` re-allocated; `S+0x10`,`S+0x283` re-allocated; pointer fields at `e+0x19E/+0x1A2`, `o+1/+5` only non-zero tests | 0 (or 1 as "present") |
| Section 14 / Player.dat | profile `+0x24/+0x2C/+0x34` pointers, and the duplicate counts `+0x20/+0x28/+0x30/+0x40` inside rec[0x48] | 0 |
| Section 20 | `e+0x17`, `e+0x1B` pointers | 0 |
| Section 18 | `0x77xxxxxx` residue words in the 0xE0 record (see above) | 0 (confirm by load test) |
| Free list | second dword of each entry is the allocator poison | `0xEEEEEEEE` |
| CONFIG.DAT | `+0x14..+0x16` are zeroed by the loader after reading; per key-binding entry bytes `+0..+0x21` ignored | 0 |
Sections 7/9/10/13 (units etc.) were not re-audited here (S06 owns them).

---------------------------------------------------------------------------
## Q2.9 remainder - encodings  (RESOLVED, confirmed-by-sample + code)

- Save description (`slot+0x11A`, 128 bytes) and all strings in sections 4 and 20: **Windows-1252**, NUL-terminated, NUL padded; samples contain `0xE9` ("Orl\xE9ans"). Descriptions for auto-saves come from `t_interf.txr` (also Windows-1252).
- `Player.dat` and section 14 profile name (`rec[0x20]`), character codes: ASCII identifiers (`Player`, `JEAN_DE_METZ`, `JOAN_OF_ARC`), NUL padded to 0x20. The profile name doubles as the file name (`SAVE\<name>.dat`, `0x4C8810`/`0x4C8BB0`/`0x4C9CD0`), so it is limited to what the OS accepts in the ANSI code page. Go: store `string` as bytes in windows-1252 (never UTF-8) when writing, decode with the same table when reading.
- Scenario text in section 4 (objectives, titles) is the localized text of the mission scripts, same code page.

---------------------------------------------------------------------------
## Q1.4 - CONFIG.DAT field map  (largely RESOLVED; semantics [S] where marked)

Facts (confirmed-by-code):
- **`CONFIG.DAT` is a raw dump of the options object at `0xA57FB8`, bytes `[0, 0xB05)`**, written by `0x45A9F0 -> 0x45AD80` (`write_rec(this, 0xB05)` in raw mode; raw mode = no prefix) and read by `0x45AAF0 -> 0x45ADC0` (`read_rec(this, 0xB05)`), accepted only if `GetFileSize == 0xB05`. **File offset == object offset.** The object also holds the current profile name and index (which `0x4C9CD0` uses: name at `0xA57FCF`, index at `+0x2E`).
- `0x45ADC0(this, _, restore)`: saves a copy of fields, reads the file, and (only if `restore != 0`) writes the saved copies back; `0x45AAF0` passes `restore = 0`, so everything in the file is loaded. After a successful load it clears bytes `+0x14,+0x15,+0x16`. Size mismatch or missing file -> `DAT_00A5D871 = 1` (first-run flag), CPU calibration `0x45C8C0`, defaults `0x459E30` (= `0x459EC0`, `0x459F30`, `0x459FB0`, `0x45A010`).
- After load, `0x45B240` downgrades options the hardware can't do (e.g. `+0x9C` 2/3 -> 1 when `DAT_00A5272B < 4`; `+0x9D` 2 -> 1 -> 0, `+0x9E` -> 0 depending on D3D caps). Go can ignore this.

Field map (offset, size, default from the ctor functions, meaning). Defaults marked `cpu` depend on CPU MHz `m = DAT_00A485EC / 1e6`. The retail file in the install dir equals defaults except where noted ("file"):

| Off | Size | Default | File | Meaning | Confidence |
|---|---|---|---|---|---|
| 0x00 | i32 | table `0x9FB1CA[idx]` (idx=1 -> 1) | 1 | group-1 value #1 | unknown |
| 0x04 | u8 | table `0x9FB1DB[idx]` -> 1 | 1 | group-1 value #2 | unknown |
| 0x05 | u8 | 1 | 1 | ? | unknown |
| 0x06 | u16 | 0x2D (45) | 45 | ? | unknown |
| 0x08 | u8 | 1 | 1 | ? | unknown |
| 0x09 | u8 | 2 | 2 | ? | unknown |
| 0x0A | u8 | idx = 1 | 0 | **difficulty level 0..3** (switch on it in `0x511F80`, `0x512070` scales gameplay values; written by menus `0x70ACB0`, `0x742C80`) | strong-inference |
| 0x0F | u8 | 0 | 0 | ? | unknown |
| 0x10 | i32 | 0x14 (20) | 20 | ? | unknown |
| 0x14..0x16 | u8 x3 | 0 | 0 | cleared after load by `0x45AAF0` | confirmed |
| 0x17 | char[21] | "Player" | "Player" | current profile name (`0xA57FCF` is read by `0x4C9CD0` to build `SAVE\<name>.dat`) | confirmed |
| 0x2C | u8 | 0 | 0 | ? | unknown |
| 0x2D | u8 | 1 | 1 | ? | unknown |
| 0x2E | i32 (+0x2E i16 used) | 1 | 1 | current profile index (`0x4C9CD0` writes `+0x2E` as u16) | confirmed |
| 0x32 | u8 | 0 | 0 | ? | unknown |
| 0x33 | u8 | 1 | 1 | ? | unknown |
| 0x34 | u8 | 5 | 5 | ? | unknown |
| 0x35 | u16 | 3 | 3 | ? | unknown |
| 0x37 | u8 | 2 | 2 | **tooltip level** 0 off / 1 / 2 (read by tooltip drawing `0x489400`, `0x488C00`; 2 enables the second text block after 800 ms) | strong-inference |
| 0x38 | u8 | 0 | 0 | ? | unknown |
| 0x39 | u8 | 1 | 1 | ? | unknown |
| 0x3A | u16 | 0x4D (77) | 77 | audio volume #1 (`0x59B150(+0x3A)`, set in `0x59AD30`, `0x603F20`, `0x6D6310`) | strong-inference |
| 0x3C | u16 | 0x27 (39) | 39 | audio volume #2 (`0x586620(+0x3C)`, `0x585FD0`) | strong-inference |
| 0x3E | u16 | 100 | 100 | audio volume #3 (no direct reader found) | unknown |
| 0x40 | u8 | 1 | 1 | sound/voice enable (`0x490EB0` skips mixing when 0) | medium |
| 0x41 | u16 | 100 | 100 | effect/ambient volume (`0x4CEB20 -> 0x45F6B0(+0x41)`, `0x42F930`) | medium |
| 0x43 | u8 | 1 | 1 | 3D sound / EAX (`0x5A0330`: `-(b!=0) & 2`) | medium |
| 0x44..0x4E | 11 x u8 | 1,1,1,1,1,1,0,1,1,1,1 (later `0x45A950` sets 0x4A..0x4E = 1; `0x45A8B0` sets 0x45..0x48 = 1, 0x49 = 0) | 1,1,1,1,1,1,0,1,1,1,1 | bit-switch group (likely per-channel mute/enable flags: `+0x4A` read by `0x608E10`, `+0x4E` by `0x5FEC90`; `+0x36/+0x46` by `0x5F6C00`) | unknown |
| 0x4F | i32 | 0x14 (20) | 20 | ? | unknown |
| 0x53 | i32 | 0 (after `0x45A8B0` sets 1, ctor resets 0) | 0 | ? | unknown |
| 0x57 | i32 | 100 | 100 | ? | unknown |
| 0x5B | i32 | 100 | 100 | ? | unknown |
| 0x5F | i32 | 0x5A (90) | 90 | ? | unknown |
| 0x63 | i32 | 100 | 100 | ? | unknown |
| 0x67 | i32 | 0x46 (70) | 70 | ? | unknown |
| 0x6B | i32 | 3 | 3 | ? | unknown |
| 0x6F | i32 | 0 | 0 | ? | unknown |
| 0x73 | u8 | 0 | 0 | ? | unknown |
| 0x76 | f32 | 90.0 (`0x42B40000`) | 90.0 | likely field of view / angle (degrees) | medium |
| 0x7A | i32 | 0 | 0 | ? | unknown |
| 0x7E | i32 | 0 | 0 | ? | unknown |
| 0x82 | i32 | 0x400 (1024) | 1024 | screen width | strong-inference |
| 0x86 | i32 | 0x300 (768) | 768 | screen height | strong-inference |
| 0x8A | i32 | 0x20 (32) | 32 | colour depth | strong-inference |
| 0x8E | i32 | 0x3C (60) | 60 | refresh rate | strong-inference |
| 0x92 | u8 | 1 | 1 | ? | unknown |
| 0x93 | u8 | 2 | 2 | ? | unknown |
| 0x94 | u8 | 3 | 3 | ? | unknown |
| 0x95 | u8 | 5 | 5 | ? | unknown |
| 0x96 | u8 | 1 | 1 | ? | unknown |
| 0x97 | u8 | 1 | 1 | ? | unknown |
| 0x98 | i32 | 0x2001 (8193) | 8193 | **view / far-clip distance**: options slider `v` (0..20) -> `v*0x3C00/20 + 0x401` (range 1025..16385); `_DAT_00A48CD4 = value` (`0x74A700`) | confirmed |
| 0x9C | u8 | cpu: m<1001 -> 1; m<1501 -> 2; else 3 | 2 | detail/quality level 0..3 (4 radio buttons in the options dialog map to 0..3; `0x74A700` case 1..4 -> 0..3) | confirmed (role) / medium (name) |
| 0x9D | u8 | cpu: m<1001 -> 0 else 1 | 1 | shader/texture tier 0..2 (2 requires cube/pixel-shader caps, `0x45B240`) | medium |
| 0x9E | u8 | 1 | 1 | feature flag requiring D3D caps bit `0x200000` and a 256x256 render-target format (`0x45B240`) - effect (e.g. reflection) | medium |
| 0x9F | u8 | cpu: m<701 -> 0 else 1 | 1 | **grass on/off** (`0x464600(flag)` toggles `dyngrass`) | confirmed |
| 0xA0 | i32 | 800, always overwritten (corrected by i38); cpu: m<701 -> 500; m<2000 -> `(((m-700)*11/0x514)+5)*100`; else 1600 | 1600 | **grass count / density** (`0x4644D0` clamps to >= 100; slider value*20) | confirmed |
| 0xA4 | i32 | 0x32 (50); cpu: m<701 -> 30; m<2000 -> `(((m-700)*5/0x514)+3)*10`; else 80 | 80 | grass range (`DAT_00A5805C`, read by `0x465A20`) | medium |
| 0xA8 | f32 | -0.2 (`0xBE4CCCCD`) | 0.0 | screen gamma-ramp parameter #1, clamped to [-1,1] by `0x602A50` (renderer +0x2EF) - brightness | medium |
| 0xAC | f32 | 1.1 (`0x3F8CCCCD`) | 1.44 (`0x3FB851EC`) | #2, clamped to [0.5,3.0] by `0x602AD0` (renderer +0x2F3) - contrast | medium |
| 0xB0 | f32 | 1.0 | 0.85 (`0x3F59999A`) | #3, clamped to [0.5,6.0] by `0x602B50` (renderer +0x2F7) - gamma | medium |
| 0xB4 | u8 | 0 (ctor `0x459EC0`) | 0 | "use stored key bindings" flag. If non-zero, `0x4CC220` applies the stored bindings | confirmed |
| 0xB5 | 0xA50 B | zeros | zeros | **55 x 0x30-byte key-binding entries** (0xA50 = 55*48), copy of the runtime binding table (`param_1+8`, `count = param_1+0x10` entries): `0x4CC380` sets `+0xB4 = 1` and `memcpy(+0xB5, table, count*0x30)`. `0x4CC220` restores per entry only bytes `+0x22` (u8), `+0x23` (u8), `+0x24`, `+0x28`, `+0x2C` (u32 each); bytes `+0..0x21` (stale name/pointers) are ignored | confirmed |

Total: 0xB5 + 0xA50 = 0xB05 = 2,821 bytes.

Mapping to the Go side (Q1.5 `sys+0x9C..`): the object at `0xA57FB8` is the options object, not the sys object `0xA50088`. The `+0x9C..+0xB0` options are the *video/vegetation/gamma* group above; `+0x98` is the view distance.

GO CHANGE (new `internal/savecompat/config.go`, M12):
- `type ConfigDat struct{ Raw [0xB05]byte }` with typed accessors for the confirmed/strong fields; `Load(b)`: `len(b) != 0xB05` -> use `DefaultConfig(cpuMHz)` (above defaults) and set first-run flag; else copy, then zero bytes 0x14..0x16. `Marshal`: the 0xB05 bytes (raw, no prefixes). Keep unknown bytes verbatim (round-trip).
- `DefaultConfig`: apply the table's defaults in the order `0x459EC0, 0x459F30, 0x459FB0, 0x45A010` (note ctor `0x459EC0` sets `+5=1`, `+6=0x2D`, `+8=1`, `+9=2`, `+0xF=0`, `+0x10=0x14`, `+0xB4=0`, `+0=table[1]`, `+4=table[1]`, `+0xA=1`).
- Bindings: if `+0xB4 != 0`, overlay per entry `{u8 @0x22, u8 @0x23, u32 @0x24, u32 @0x28, u32 @0x2C}` onto the input binding table for `min(count,55)` entries; when saving bindings write `+0xB4 = 1` and the full entries (bytes 0..0x21 may be 0). This is the "DEFAULTK" bindings table of S03/M3.

---------------------------------------------------------------------------
## New discoveries (contradict or extend the docs)

1. **S12 §3 header: `0x223A26` is not a build stamp.** It is the game-date object's current day number (`date+8`, header `+0x19F`); the f32 is `date+0xC`. The date record is `{i32 day=0x223A26, i32 year=1429, i32 day=0x223A26, f32 minutes, i32 29, i32 4, i32 1429, ...}` so the campaign date in the samples is 1429-04-29.
2. S12 header bytes `09`/`0C` = `sys+0x3A` (game mode) and `sys+0x3B`; the "`\0SAV`" record = flags byte + first 3 chars of the slot path.
3. Q3.8: the `MissionN-AutoSave` names come from `t_interf.txr` `AUTOSAVE|1`/`|2`, not the exe; `_AUTO%03d` is a 15-slot rotation with no callers.
4. **Original serialization bug** in `0x483B90` (section 4 second string written from the first string's pointer). Must be reproduced.
5. `.SAV` section 14 uses `put_long` counts and a `put_long` tail value, unlike `Player.dat` (`put_short`).
6. Section 1 `+0x3C` is wall-clock `time()` at save and is overwritten at load; `+0x40` accumulates play seconds (S12 §3.1 mentions only folding).
7. CONFIG.DAT == raw dump of the 0xB05-byte options object at `0xA57FB8`; `+0xB5..` is the 55-entry key-binding table with enable flag `+0xB4`; `+0x98` is view distance, `+0x9F/+0xA0/+0xA4` are grass options (the `sys+0x9C..` options of Q1.5 live in this object, not in the sys object).
8. Loader never validates the section markers.
9. Trigger records (`rec[0x43]`) contain two `0x0046xxxx` words at `+0x14`/`+0x18` whose meaning is still open; territory records contain constant `0x77xxxxxx` residue words (likely irrelevant).

## Unresolved
- Semantics of CONFIG fields marked unknown (about 40 bytes of small enums: 0x00-0x10, 0x2C-0x36, 0x44-0x4E, 0x53-0x73, 0x92-0x97). Best next step: diff `CONFIG.DAT` after flipping single options (RT3.4) against this table.
- `sys+0x3B` role; trigger `+0x14/+0x18`; whether `0x4779E0` is truly unreachable.
