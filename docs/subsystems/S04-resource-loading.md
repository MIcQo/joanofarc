# S04 — Resource Loading (deep dive, roadmap milestone M4)

> Phase 3, **complete for containers, tables and encodings**; text-format semantics continue in S07/S08. Confidence: [C]/[S]/[H]/[?] as in `00-plan.md`.
> Byte layouts are in `04-file-formats.md`. This document covers *how the engine finds, opens and indexes data*, and how the Go port should do the same.

## 1. Purpose
Locate and decode every data file the game uses: containers, tables, text descriptions, binary assets and media. Present them to the other subsystems by **string code** (e.g. `JOAN_OF_ARC`, `F_ATKAAB`, `WAVE_FILE` names).

## 2. Engine components (code anchors) [C]
| Component | Module (doc 02 §6) | Role |
|-----------|--------------------|------|
| `File` (record-mode file I/O) | `0x586DA0–0x588000` (`ilib`, near `filemem`) | open/create/read/write; `write_rec` with `u16` length prefixes when the record flag (`+0x10D`) is set; `put/get_short/long`; `write_block`; `GetFileSize` |
| `FileMem` (in-memory reader) | `0x588000–0x589600` | same API over a memory buffer (meshes are parsed this way): `get_long 0x5893C0`, `get_short 0x589220/0x5892F0`, `read 0x588A80` |
| Async streaming | `0x578D70` | 2 worker threads, 5 events, overlapped unbuffered `ReadFileEx` (doc 01 §9) |
| `ResourceIdx` / `ResourceDb` | `ilib\resx`, `reslx`, `resdb` | RES13 / RES38 index lookup by name; payload read on demand |
| `GameSet` / `Database` | `ilib\gameset`, `ilib\db` | open a RES13 "set" and expose its DBF tables |
| `TxtRes` | `ilib\txtres` | text tables (`.TXR`) |
| Texture directory | `en3d\texdir` (`0x604110`, `0x608E10`) | maps texture names to files under `TEXTURE\`, `TEXTUREL\`, `TEXTUREH\`, `INT8X6\` |
| Model/animation resources | `modelres`, `animres`, `animgrp`, `animscr`, `itemres`, `unitres`, `raceres`, `levelres`, `musicres`, … | code → record lookups over DBF tables and RES38 banks |

## 3. Load order at startup [C] order / [S] contents
1. `CONFIG.DAT` (size-checked, raw struct; S12).
2. `RESOURCE\PAL_STD.RES` (palette, used by 8-bit images and the cursor).
3. Texture directories are indexed.
4. `RESOURCE\T_BASIC.TXR`, `T_INTERF.TXR` (text tables).
5. `RESOURCE\STD.SET` → `ANIMATE` (character code → action-table name), `MODEL`, `RACE`, `NATION`, `ITEMCLAS`, `ITEMTYPE`, `SOUND`, `MUSIC`, `LEVEL`, `UPGRADE`, `DEFAULTK`, `KEYDESC`, `UPITEM`, `SDATE`, `MORPH`.
6. `RESOURCE\GAMEPLAY.RES` (constants), `RESOURCE\INTERFAC.SET` (UI tables; the 19 "Loading … interface" steps in `game.cpp`).
7. Banks: `item\item.res`, `unit\unit.res`, `RESOURCE\animscr.res`, `RESOURCE\WAVE.RES`, `RESOURCE\texteff.res`, `DynGrass.res`, `dropitem.res`, `sellitem.res`, `recruit.res`.
8. Per scenario: `scenario\scenario_0N.scr` → world `.wor` → stage `.stg` / `scenarioN.res` → `.uni`, `.pla`, `.ter`, `.PLN`, `.gri`, `.pfd`, `.por`, `.day`, `.lgt`, `.cm`, `.trk`, `.pth`, voice banks `SnL1_*.RES`, dialogue `*EX.res`, scripts `.sce` (S07/S08).

## 4. `STD.SET` table catalogue [C] (140 dBase tables, rows in parentheses)

### 4.1 Directory tables
| Table | Columns | Meaning |
|-------|---------|---------|
| `HEADER` (1) | `CODE, DES` | Set identification |
| `ANIMATE` (82) | `CODE, DBFNAME` | Character/unit animation code → name of its **action table** |
| `UPGRADE` (43) | `CODE, DBFNAME` | Character/troop code → name of its **upgrade table** |

### 4.2 Action tables (81): one per character, troop class, siege engine, mount or citizen
Columns: `ANIM_CODE, POSITION, MOVEMENT, COMBO, COMBOAVAIL, CHAINAVAIL, ITEM_USING, SPECIAL, ENERGY_PT, DAMAGE, BLEND_TIME, START_TIME, END_TIME, UPPERFILE, UPPERNAME, SCRIPT, SOUND|SOUND1, SOUND_TIME|SOUNDTIME1, SOUND2, SOUNDTIME2, SHOW_CRIT`. Two column-name variants exist, so **readers must address columns by position or accept both names**.
- *Heroes and generals:* `JOAN`(103) `JEANMETZ`(102) `LAHIRE`(101) `ALENCON`(101) `ORLEAN` `RICHEMON` `CHARLIE7` `FLAVY` `ALEXANDE` `JOHNPOLE` `WILLIAMP` `SWILLIAM` `TALBOT` `SCALES` `BEDFORD` `PHILIP` `WANDOM` `FASTOLF` `LUXEM` `PERRINET` `MATTHEW`.
- *Troops:* `E/F/B/M` = English / French / Burgundian / Mercenary [S]. `LINF/HINF/ARCHER/POLE/MACE/CROSSB`, plus `…CAP`/`…C` variants for captains: `ELINFANT`, `ELINFCAP`, `EHINFANT`, `EHINFCAP`, `FLINFANT`, `FLINFCAP`, `FHINFANT`, `FHINFCAP`, `EARCHER`, `FARCHER`, `BARCHER`, `MARCHER`, `EPOLE`, `EPOLECAP`, `FPOLE`, `FPOLECAP`, `MPOLE`, `MPOLECAP`, `EMACE`, `EMACEC`, `FMACE`, `FMACEC`, `ECROSSB`, `ECROSSBC`, `FCROSSB`, `FCROSSBC`, `BHINFANT`, `BHINFCAP`, `B_INF`, `B_INFCAP`, `MLIGHT`, `MLIGHT_C`.
- *Mounts/animals:* `HORSE`, `JHORSE`, `HOSHARE`, `PIG`, `H_CART`.
- *Siege:* `CANNON`, `CROSSBOW`, `FAUC`, `TREB`, `SIEGETW`, `BATTER`, `BOMBARD`, `AUTOBOW`, `AUTOBOW2`, and `*_B` variants (`TREB_B`, `FAUC_B`, `HCROSS_B`, `CANNON_B`, `BATTER_B`, `BOMB_B`, `AUTOB_B`, `AUTOB2_B`).
- *Other:* `WEAPON`, `POTION` (item-use actions), `CITI1`–`CITI3`, `CITI4A`, `CITI4B` (citizens).

### 4.3 Upgrade tables (42): `LEVEL, CODE`
Per hero: `JOANUP`, `JEANUP`, `LAHIREUP`, `ALENUP`, `ORLEANUP`, `ARTHURUP`, `CHARLEUP`, `FLAVYUP`, `ALEXUP`, `JOHNUP`, `WILLIAUP`, `BEDUP`, `TALBOTUP`, `WANDOMUP`. Per troop class and captain (`…UP`, `…UPC`): `E_INFUP`, `F_INFUP`, `F_ARCUP`, `E_ARCUP`, `E_POLEUP`, `F_HINUP`, `E_HINUPC`, `E_ARCUPC`, `E_HINUP`, `E_INFUPC`, `M_POLUP`, `M_POLUPC`, `B_HINUPC`, `M_LINUPC`, `E_POLUPC`, `E_MACEUP`, `E_MACUPC`, `F_CROSUP`, `F_CROUPC`, `M_LINUP`, `B_LINUPC`, `B_ARCUP`, `B_ARCUPC`, `B_LINUP`, `B_HINUP`, `M_ARCUP`, `M_ARCUPC`, and `DEFUP` (1 row). `CODE` values refer to `UPITEM` codes or move unlocks (`NEW_COMBO_*`, `DOWN_ATTACK`, `HORSE_ATTACK_*`).

### 4.4 Singleton tables
| Table | Columns |
|-------|---------|
| `SDATE` (3) | `DATENAME, YEAR, MONTH, DAY, WEEKDAY` |
| `MORPH` (2) | `MODEL_NAME, MORPH_NAME, MORPH_FILE, MORPH_ANIM` |
| `MODEL` (5) | `MODEL_CODE, FILENAME, MODELTYPE, ANIMGROUP` |
| `RACE` (1) | `RACE_CODE, NAME, ADJECTIVE` |
| `NATION` (3) | `NATIONCODE, NAME, RACE` |
| `ITEMCLAS` (20) | `CODE, NAME` |
| `ITEMTYPE` (39) | `CLASS, TYPE` |
| `LEVEL` (30) | `LEVEL, EXPERIENCE, ATT_POINT, SKI_POINT` |
| `SOUND` (505) | `SOUND_CODE, WAVE_FILE, WF_RANDMAX, GAIN, MIN_PITCH, MAX_PITCH, MIN_DIST, MAX_DIST, ROLLOFF, SOUNDTIME, LOOP_FLAG, SPEED_INDE, DELAY_BEG, DELAY_END, MAIN_CHAR` |
| `MUSIC` (42) | `CODE, FILENAME, TYPE, STARTMIN, ENDMIN, STARTSCE, ENDSCE, E_TYPE` |
| `DEFAULTK` (55) | `KEY_ACTION, K_KEY, J_KEY, J_JOYPAD, FPS_KEY, FPS_MOUSE` (hex DIK scancodes / button numbers; S03) |
| `KEYDESC` (115) | `DEVICE, EVENT, STRING` (display names of keys) |
| `UPITEM` (72) | `TYPE, CODE, DESC, PARA1, PARA12` **[sic]**, `PARA3, COST, REQUIRE` |

`INTERFAC.SET`: 81 dBase tables (`CRITICAL`, `CRITI_F`, `CRITI_K`, `HEADER`, `INVENT`, `LFLARE`, …) describing UI layouts and assets (S11).

## 5. Lookup semantics [S]
- Every record is found by **string code**, resolved once at load time to an integer id or **recno** (1-based record numbers, as used by scripts: `unit_code_to_id`, `item_code_to_id`).
- RES13/RES38 lookups are an **exact, case-sensitive `strcmp`** **[C]** (Q3.7, Ghidra g9): binary search over an index sorted at open time (RES13 `0x59CA60`, entry stride 0xD; RES38 `0x59BE20`, stride 0x26), never `_stricmp`. The on-disk directory is not sorted (122 inversions in `WAVE.RES`). **Callers normalise keys to upper case** (`_strupr`, `0x7B1800`; e.g. `0x4D0A60` upper-cases `SOUND.WAVE_FILE` before `0x59EF00`): `WAVE.RES` stores `HITMACEMAN5` while `STD.SET` has `HitMaceMan5` (222 of 505 rows differ in case, 0 case-insensitively). Other RES callers were not individually audited for key normalisation.
- `SOUND` ids are the **1-based position after sorting by `SOUND_CODE`** (ASCII case-insensitive; loader `0x4D0DE0`, comparator `0x4D1400`), not file order; variants depend on this (S10 §3.1).
- The texture directory resolves a bare texture name (e.g. `EnglishCamp3Wall01.bmp`, `fang`) against the texture folders. The search order between `TEXTURE\`, `TEXTUREL\` and `TEXTUREH\` depends on the quality setting [H].

## 6. Encodings and file system (confirmed in Phase 3)
- Identifier columns in all 221 DBF tables are ASCII **[C] (spike `dbf`)**. Display-text columns may contain Windows-1252 (`DEFAULTK.KEY_ACTION` "…Orléans").
- Text assets are Windows-1252 + CRLF. **`.sce` scripts are Windows-1252** **[C]** (146 high bytes in 35 files, all inside string literals, e.g. `Orléans`, `Étienne de Vignolles`); the script reader performs no conversion, so Go decodes literals with `charmap.Windows1252`, not UTF-8. Save descriptions and section 4/20 strings are Windows-1252 too (S12); `Player.dat` names and character codes are ASCII.
- **Formats the engine never loads [C]:** `.X` (d3dxof; no call reaches the D3DX mesh code, no `.x` data), `TFAnimation` FLC/FLI decoder (dead code, `ilib\flc.cpp`), `.AMT` (cache gated by three never-set flags `0xA6768C/0xA67688/0xA67690`), `.NOD` (no loader). Do not implement them (S05 §1).
- Case-insensitive VFS rule: doc 02 §9.3.

## 7. Go mapping (input for doc 07)
| Concern | Go design |
|---------|-----------|
| File system | `vfs.FS` interface: case-insensitive, read-only, rooted at the user's install. Normalises `\`→`/`, indexes once, deterministic tie-break. |
| Containers | `resources/res`: `Open(name) (Container, error)` auto-detecting RES13/RES38 and exposing `Entry(name) []byte` (zero-copy `io.SectionReader`). The spike `src/tools/spikes/res` is the prototype. |
| DBF | `resources/dbf`: typed row access by column **name or position** (two action-table variants). Windows-1252 → UTF-8 at load. Prototype: spike `dbf`. |
| Text formats | One tokenizer per family: `CreateBlock`, `KeyValue`, `GameplayIni`, `ParticleScript`, `Dialogue`. All are line-oriented. |
| Caching | Load whole small files. Use `mmap` or `ReadAt` for the large banks (`WAVE.RES` 80 MB, voice banks up to 14 MB). |
| Async loading | goroutines + channels replace the 2-thread overlapped-I/O streamer. Determinism: loads must complete before the tick that needs them (S01). |

## 8. Validation (done / planned)
| Check | Status |
|-------|--------|
| All RES13/RES38 containers satisfy the index invariants | ✅ spike `res` |
| All 221 DBF tables parse; identifier columns ASCII | ✅ spike `dbf` |
| `CURSOR.RES` parses as DBF | ✅ |
| Text tokenizers accept every shipped `Create…`/`Key : value`/pscript/dialogue file | Phase 4 (S07/S08) |
| Every `SOUND.WAVE_FILE` and every action-table `UPPERFILE`/`SCRIPT` resolves to an existing entry/file | Phase 4 (cross-reference spike) |

## 9. Open questions & M4 implementation status
- **Go status (Ghidra g9 follow-up):** `internal/resources/stdset.go` builds the `SOUND` catalogue with ids = sorted-by-`SOUND_CODE` position (`SoundRow.ID`) and keeps `WFRandMax`. **TODO:** audit that `res.Container` lookups from game-supplied names upper-case ASCII-only (Q3.7 allowed `EntryFold`); decode `.sce` literals as Windows-1252 when the script loader lands (S08).
- **M4 implemented:** `internal/format/image` (DDS DXT1/3/5 + cube maps + mipmaps + uncompressed A8R8G8B8/A4R4G4B4, TGA Type 2/10, BMP 8/24/32-bit + 24-bit writer, stdlib PNG/JPEG), `internal/resources` (typed catalogues for `STD.SET` 140 tables including both action-table column variants, `INTERFAC.SET` 81 tables, `GAMEPLAY.RES` with exact S09 §1 per-key `atoi`/`atof` typing and `_B` parity quirk, `item.res`, `unit.res`, `animscr.res`, `.scr` steps, `TextureLoader` with doc 06 §6 quality search order and `#M` masks, thread-safe `Cache` + 2-worker `Streamer` with tick-boundary `PollReady()`, ADR-002 `MediaManifest`), and `cmd/joa-import` (ADR-002 FFmpeg conversion + pure-Go `oggvorbis`/`mpeg` verification).
- **Questions:** ~~Q3.1~~ (resolved, implemented in `TextureQuality.SearchDirs()`), ~~Q3.7~~ (resolved: engine is case-sensitive with upper-cased keys; both exact `Entry` and case-insensitive `EntryFold` supported in `format/res`; catalogues index codes case-insensitively), ~~Q1.2~~ (resolved: TFAnimation is dead FLC code), Q1.8 (lineage, low priority). See doc 10.
