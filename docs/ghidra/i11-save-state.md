# i11 - Save state for M12: what a fresh `.SAV` must contain, what the loader rebuilds, script VM state

Method: text dump (`scripts/dq.py`), the three retail saves read-only from `/Volumes/WDBLACK/Wars and Warriors - Joan of Arc/SAVE/` (`Mission1-AutoSave.SAV` 150,041 B, `Mission2-AutoSave.SAV` 343,543 B, `joan0000.SAV` 347,505 B), Go codec tests, and a scratch Python splitter (`/private/tmp/claude-501/s/253830098305/scratchpad/i11/s.py`, `d3.py`, `d4*.py`). Addresses are VAs. Confidence: [C] code+constants read, [S] strong, [H] inferred, [?] unknown.
Builds on S12, g6 (`g6-saves-config.md`), h6, g1/i3 (script VM), i10 (message log). Framing is **not** re-derived (all 20 grammars are [C] in g6/h6); this report adds what is *inside* the records, who owns each field in the original, and what a synthesized save must put there.

## 0. Surprises (read first)
1. **Load never restores the script VM and never re-reads the stage files.** `0x75F180` state 5 with `obj+0x8F==1` calls `0x41EA60`, which (a) clears everything, (b) reads the 20 sections via `0x477E80`, (c) **re-parses** `SCRIPT\SCENARIO\<script>.ECS` into a brand-new VM object (campaign: stage record `+0x82`, VM pointer `+0x186`) WITHOUT running it, and parses+runs once+deletes only the `_des` script (`vtbl+0xC` then `vtbl+0`), (d) stashes the section-16 light/weather blocks before the parse and rewrites them after; this protects the loaded weather from the `_des` script and from the rebuild calls in between (`0x689D00`, `0x4876D0`, `0x464600`, ...), **not** from the main script's `init{}`, which first runs on the next driver tick (`0x4E5FC0` -> `vtbl+0xC`) after the restore, (e) resets the mission clock `B+0x1DD = DAT_A500BA`. `0x41C810` (new-mission load, reads `<node>_STG/_UNI/_PLA`, runs the main VM once) is **not** called for a load. Persisted script-visible state is exactly: per-stage flag banks + stage value (stage records), counters in B, party gold, units/items/places/triggers/territories (their own sections). Script INT variables, cursors, run-once flags, the `pause_script` deadline and `random_number` state are never saved. [C]
2. **`init{}` re-runs after every load and the retail scripts are written for it**: every `S*L1.sce` (16 files with `init`, all 8 main scripts use `get_scenario_stage`) wraps the whole one-time setup (`set_game_start_date`, `load_unit`/`add_unit` of Joan, shops, ...) in `if( FUNC("get_scenario_stage") == 0 )` inside `init`, and the first driver tick afterwards runs `if get_scenario_stage==0 { set_scenario_stage(1) }` (e.g. `S3L1.sce` lines 16, 75-77; `S1L1.sce` 8, 93-95). The guard is the persisted **stage value** (stage record `+0x19A`: M1 6, M2 1, joan0000 2). **A synthesized save must therefore carry a non-zero stage value** (>= 1 once the mission's first tick ran), otherwise `init{}` re-creates Joan and the shops after load. [C by script text + data]
3. **Autosave timing**: `0x41C810` sets `DAT_A58F96 = 1` (B+6) at its end; the first frame in game mode 9 (`0x4D48F0` line 767) clears it and calls `0x472D10(mission)` -> `0x65BED0`. So `MissionN-AutoSave` is taken in the first game frame after a NEW mission start (never after a load, `0x41EA60` does not set it). The saved B+6 is already 0. [C]
4. The gold of the party is `B+0x734` (`DAT_A596C4`, cap 99,999,999 at `0x4566A0`), play time `B+0x740` (`DAT_A596D0`) and `B+0x1F1` (`DAT_A59181`), command points live in section 15 at `+8` (`DAT_A5B9F0`); on mission start they are copied from the profile (`P+0x38`, `P+0x3C`, `P+0x40`, `0x41C810`). A fresh profile has gold 100 (M1 retail: `P+0x38 = 100`). [C]
5. Section 11 (`modify_item_array`, owner `0xA50530`) is a **secondary index over the item array**: slot s holds the recno of a live item, and that item's own record stores its slot (`item rec[+2] == s`, i.e. object `+6`). Verified on all 3 files: the flagged ids are exactly the live item recnos of section 10 in recno order (67 / 246 / 246), and `item.rec[+2]` maps back to the slot in 100% of items. Items enter it in the factory `0x49EA90` (`if 0x4A4050(type category) -> 0x4AFA80(recno)`). Section 3 is the loaded **map/scene** object, not a game-logic object.
6. Free-list second dword is not always `0xEEEEEEEE`: sample M1 section 11 has `0xFFFFFFFF` in the last 11 entries. The reader `0x585BB0` copies the entries verbatim and the second dword is never interpreted [S]. Go may keep writing `0xEEEEEEEE`.

## 1. Load procedure `0x41EA60` (what is restored vs rebuilt) [C]
Order (VM = script virtual machine):
| Step | Code | Effect |
|---|---|---|
| clear | `0x42DE70` controller reset, `0x6E5E00`, `0x41C780(0)`, `0x4C9F00`, `0x470D40` (clear all arrays), `0x6AD950`, `0x6CA170` | empties unit/item/place/... arrays |
| read | `0x477E80` -> header `0x478520` (magic only) -> `0x4735C0` 20 sections (reader order g6) | restores B, S, arrays, controller, light, HUD, triggers, log |
| stash | `local_1c0[99]=DAT_A47E14`, `local_354[101]=DAT_A47FA0`, `local_4E8[101]=DAT_A48134`, 8 dwords `DAT_A48394..B0` | copies of section-16 light/weather blocks (+0xC..) |
| parse | stage idx `S+4` (`DAT_A58FAB`): if 0 -> main script `S+0x96` (`DAT_A5903D`) into `B+0x1B1` (`DAT_A59141`), desc script `S+0xD7` (`DAT_A5907E`); else stage rec `S[+0x10]+(idx-1)*0x1B2`: script name `+0x82`, desc `+0xC3`, VM pointer `+0x186`. `new(0x70)`, ctor `0x63F190`, parse `0x63F580("SCRIPT\\SCENARIO\\"+name)`; only the desc script is executed once (`vtbl+0xC`) and deleted (`vtbl+0`); the main VM is NOT run here | new main VM: INT vars initial, cursors 1, `init{}` pending until the next tick |
| rebuild | `0x70E1D0`, world name (`DAT_A45F3E+6`, after last `\`) -> `0x620A50`, `0x715D50` (minimap), `0x714040`, `0x5615C0`, `0x6AD900(1)`, cameras `0x42F9C0(DAT_A47C36)`, `0x42B6E0`, view bounds +-8000/16000 around the world (`0x60D430`, `0x547630`), `0x4A5970`, `0x4876D0`, `0x464600`, `0x49AE00`, `0x444E70`, `0x45F860(0)`, `0x5639F0`, `0x429860(0)`, `0x42D980` | renderer/camera/minimap derived from loaded objects |
| restore | write the stashed light blocks and 8 dwords back (`DAT_A483A0 = 0`, `DAT_A483B0 = 0` forced). The 8 dwords `0xA48394..B0` = section-16 owner `0xA47E08 + 0x58C..0x5A8` (the 8 x `rec[4]`, writer `0x485AB0` confirms: `+0x58C..+0x5A8`, `+0xC` x0x18C, `+0x198` x0x194, `+0x32C` x0x194) | protects loaded light from the desc script and rebuild calls (not from main `init{}`, which runs after) |
| finish | `0x4AE6C0`, `0x5959C0`, `*prog=10`, **`_DAT_A5916D = DAT_A500BA`** (mission real-time start = now), `0x42F930(1.0)`; then `0x4D7E70(9)` (game mode 9) in `0x75F180` state 8 | |

Section 2 note: `sys+0x4A` forced 1 after load (S12 §3.5a). The 3 retail saves carry `sys+0x32` = game clock ms at save (M1 `0x4A5AD6`, M2 `0x4ECE68`...); the mission-start clock `B+0x1DD` is overwritten on load.

**Rebuilt (never serialized):** VM objects and all script variables/cursors/run-once flags; `pause_script` deadline `DAT_A6A254` (outside every saved owner range: sec1 A47BA8+0x50, sec2 A50088, sec5 A51294, sec15 A5B9E8+0x126E+0x28 record, sec16 A47E08, sec17 A4D618, sec19 A5CCD0+0x1D; B A58F90..A596D4); gameplay RNG `0xA45FA8` (not in any range; continues from process state); renderer, camera, minimap, terrain GPU objects, vtables and every heap pointer.
**Restored:** everything listed in sections 1-20.

Go spec: `LoadSave(f)` = reset world -> decode sections -> **re-run the mission setup path that parses scripts but skips stage/unit/place creation** -> keep weather/light from the save across the init pass -> `MissionStartClock = now`. VM state must not be serialized; flag banks (below) are the only persistence the scripts have. CONFIDENCE [C] for the sequence, [S] for "init{} duplicates nothing" (script content dependent).

## 2. Header and file-level fields (writer `0x478CC0`, filler `0x478480`, reader `0x478520`) [C]
Layout and checks as S12 §3: only `magic 0x76615352` is validated (+`flags & 0x80` reject in `0x477D80`); markers `0x2FACEBEE` are not compared. Fresh values: flags 0, path `"SAV"`, FILETIME UTC and local now, mode byte 9 (`sys+0x3A`), `0x0C` for `sys+0x3B`, description from `t_interf.txr` AUTOSAVE 81 (`Mission %1d Auto Save`) or the typed text, mission number `S+0` (`DAT_A58FA7`), autosave flag (1 for `0x472D10`; 0 manual/quick; the script built-in passes its own flag), day number = calendar `+0` (`0x223A26`), minutes = calendar `+0xC` (f32). Auto-save name `SAVE\Mission%d-AutoSave.SAV` (`0x65BED0`, ids 80/81); manual `SAVE\%s%04d.SAV` (`0x477770`, first free 0..9999). Quick save/load keys F5/F6 in `0x42E1A0`. Validated: header = 189 bytes, 11 records, in all 3 files; 21 markers (first at 0xBD, last at EOF) in all 3 files (Python split + Go `TestRetailSectionPins`, `TestH6RetailSectionsRoundTrip`, `TestRetailSection*` all PASS with `JOA_DATA_DIR` set).

## 3. The 20 sections: fresh-save recipe overview
Sizes M1 / M2 / joan0000 are from the files (my splitter reproduces S12's table exactly).
| # | Section | Writer / reader | Fresh content source | Status for M12 |
|---|---|---|---|---|
| 1 | calendar rec[0x50] | `0x476890` / `0x4767C0` | calendar (see §4.1) | typed, mapped here |
| 2 | sys rec[4] rec[2] rec[1] rec[4] | `0x476C40` / `0x476990` | speed f32 1.0 (`sys+0x44`), `sys+0x48` i16, `sys+0x4A` byte, `sys+0x32` clock ms | typed; M1 `0400 0000803f 0200 0100 0100 01 0400 d65a4900` |
| **3** | world_array | `0x4854C0` / `0x4855B0` | map/terrain (§5) | **write** |
| **4** | battle/scenario | `0x484780` / `0x4848A0` | §6 (the big one) | **write** |
| 5 | ending progress rec[4] | `0x483B10` / `0x483B50` | `0x0000000A` in all 3 samples; mirror = `*local_14` style progress/ending counter (`good1..8`) [H]; write 10 | typed |
| 6 | news | `0x483130` / `0x4831C0` | `count=0` | trivial |
| 7 | nations | `0x47FA50` / `0x47FB30` | rules/nation state (S06 §nation) | validated |
| 8 | places | `0x47FE80` / `0x47FF50` | live place list (§7.3) | typed |
| 9 | facilities | `0x480C00` / `0x480CE0` | live facilities | validated |
| 10 | items | `0x481FB0` / `0x4820D0` | live items | validated |
| **11** | modify_item | `0x482B50` / `0x482C60` | live items + type category (§8) | **write** |
| 12 | throw items | `0x482EA0` / `0x482F70` | `slotCount=0`, trailer 0 | trivial |
| 13 | units | `0x47D7A0` / `0x47D8F0` | live units | validated |
| **14** | profile | `0x4838E0` / `0x4839C0` | profile (§9) | **write** |
| 15 | controller rec[0x126E] rec[0x28] | `0x4857C0` / `0x485930` | command points `+8`, main char recno `+0` | typed |
| 16 | light/weather | `0x485AB0` / `0x485BF0` | light stage record `rec[0x18C]` + 2 x `rec[0x194]` | typed |
| 17 | HUD | `0x4843D0` / `0x4845A0` | HUD (9 records) | typed |
| **18** | territories | `0x485D30` / `0x485DC0` | live territories (§10) | **write** |
| **19** | triggers | `0x485E70` / `0x485F50` | live triggers (§11) | **write** |
| **20** | message log | `0x486110` / `0x486280` | dialog/attention log (§12) | **write** |

### 3.1 Typed sections 1, 2, 5, 15, 16, 17 (fresh defaults) 
- **Section 1** (80 bytes, words): `+0 i32 dayNumber`, `+4 i32 year 1429(0x595)`, `+8 i32 dayNumber (dup)`, `+0xC f32 minutes of day`, `+0x10 i32 day-of-month`, `+0x14 i32 month`, `+0x18 i32 year`, `+0x20 f32 1440.0` (minutes per day, `0x44B40000`), `+0x3C i32 time(NULL)` (the writer first does `+0x40 += time(0)-+0x3C` then stores now; the reader overwrites `+0x3C` with `time(NULL)`), `+0x40 i32 accumulated play seconds`, `+0x48 i32 0x77`, rest 0. Samples: day `0x223A26`, minutes 851.4 / 900.0 / 902.9, play seconds 366 / 3 / 32 [C by data]. Mapping: `0xA47BA8` calendar object; Go `engine/clock.go` has the frame clock but **no calendar day/minutes persisted** (see §13).
- **Section 2**: `sys+0x44` f32 game speed (1.0), `+0x48` i16 saved speed (1), `+0x4A` byte running (forced 1 on load), `+0x32` i32 = `DAT_A500BA` game clock ms. Go: `Clock` already seeds from ms (`Clock.Seed`).
- **Sections 5/15/16/17**: as S12; fresh values are the engine's HUD/light/controller state, 5 = `0x0A`. Section 15 `+0` main-character recno, `+0x9D` combo level, `+8` command points (RTS) [C via `0x41C810` line `DAT_A5B9F0 = P+0x40`].

## 4. Section 4: battle/scenario state - the fields that matter [C where cited]
Framing (g6): `rec[0x745] B; rec[0x289] S (=B+0x17, must equal B[0x17:0x1A0]); S[+0xC] x elem1B2; elem1B2(S+0x14); i16(S[+0x287]) unit elements; i16(B[+0x309]) x obj1A; write_block(B+0x71C list A); write_block(B+0x728 list B)`. Verified here on the data: the tail after the last objective is exactly `00 00 02 00 00 00 02 00` (M1, both lists empty: u16 w=0,h=2, no data) and `01 00 02 00 48 00 01 00 02 00 48 00` (M2/joan: one entry `0x0048` each); `S == B[0x17:0x17+0x289]` in all 3 files.

### 4.1 B (0xA58F90, 0x745 bytes): complete map of what is non-zero or script/UI-visible
Everything not listed is zero in all 3 samples (verified: non-zero B words only at 0x00-0x28, 0x1DC-0x1F0, 0x308-0x3BF, 0x71C-0x740, plus 5 residue bytes at 0x28E-0x292 and `0x237` in joan0000).
| B off | Size | Name / meaning | Evidence (writer/reader) | Fresh value | Go mirror |
|---|---|---|---|---|---|
| 0x00-0x04 | 5 x u8 | constant flags, all `01` in samples (B+4 = 1 too) | no direct xref (thiscall `this=B`) | `01 01 01 01 01` [?] | none |
| 0x05 | u8 | **profile heroes available**: `load_unit` (built-in `0x655200`, `load_unit(code,nation)`) returns 0 immediately when it is 0, otherwise copies the hero from the profile (`0x4C91C0`); `0x51DFC0` likewise. Set 1 by `0x720CA0` (next-mission path, case 0x74), `0x52F930`; cleared by `0x70ACB0` (new game -> `0x41CC80(1,1,0)`) | `0x655200`,`0x720CA0`,`0x70ACB0` | **0 for mission 1, 1 for missions >= 2** (M1 0; M2, joan0000 1; B[0..5] = `01 01 01 01 01 01` in M2/joan, `... 01 00` in M1) | none; needs `Mission>=2` |
| 0x06 | u8 | autosave pending (§0.3) | `0x41C810` w, `0x4D48F0` r/w | 0 | none (autosave trigger) |
| 0x07-0x16 | 4 x u32 | global backup slot written by `backup_bit_flag` (id 0x123 `0x65AB90`), read by `restore_bit_flag` `0x65ACA0` (single slot, saved) | | 0 | `Scenario.FlagBackup [4]uint32` exists |
| 0x17 (S+0) | i32 | mission number `DAT_A58FA7` (0 = non-campaign) | | mission id 1..8 | missing (engine knows mission id) |
| 0x1B (S+4) | i32 | current stage index (1-based, 0 = main script) `DAT_A58FAB` | `0x41C810/0x41EA60` | 1 | partial (`StepRequest`) |
| 0x1F (S+8) | i32 | target stage for `change_scenario_step` `DAT_A58FAF`; `0x471620` reloads when `S+4 != S+8` | `0x659830` | = stage | `MiscState.StepRequest` |
| 0x23 (S+0xC) | i32 | stage count (1 in samples) | | N | missing |
| 0x27 (S+0x10) | ptr | stage array; reader reallocates; write non-zero/0 | | 0 | n/a |
| 0x2B (S+0x14) | 0x1B2 | embedded stage record, used only when mission == 0; all zero in campaign samples | | zeros | n/a |
| 0x1B1 | ptr | main-script VM pointer (mission 0); stale in file, reallocated by `0x41EA60` | | 0 | n/a |
| 0x1B5..0x1C4 | 4 x u32 | the 4 flag banks of the embedded (mission 0) stage record (= S+0x14+0x18A..0x196); `backup_bit_flag` `0x65AB90` reads them and stores into the global slot `B+0x07..0x16`, `restore_bit_flag` `0x65ACA0` copies back (for campaign missions the banks are in stage rec `+0x18A..`) | `0x65AB90` / `0x65ACA0` | 0 | `Scenario.Flags/Event` |
| 0x1C5 | i32 | `set_scenario_stage` value when mission==0 (`DAT_A59155`) | `0x65AA20/0x65AA80` | 0 | `Scenario.Stage` |
| 0x1D1 / 0x1D5 | i32,i32 | game time limit / remaining (mission==0; `-1` = none; campaign uses stage rec `+0x1A6/+0x1AA`) | `0x659610/0x6596A0`, `0x4CD5D0` decrements remaining by `DAT_A500BE` (`<1` -> state 2) | 0 (campaign) | `WorldState.GameTimeLimit [2]` |
| 0x1DD | u32 | mission start clock ms `DAT_A5916D` (get_scenario_passed_real_time = now - this); overwritten on load | `0x41C810`,`0x41DFE0`,`0x41EA60`, `0x65C9B0` | game clock at save | `MiscState.RealStart` |
| 0x1E1/0x1E5/0x1E9 | 3 x u32 | scenario count timers 1..3 ms (setters clear to 0); incremented by `0x4CD5D0` by `DAT_A500BE` while the game runs and no cut-scene (`0x4301C0`==0) | `0x659910..0x6599E0` | 0 | `WorldState.CountTime [3]` |
| 0x1F1 | u32 | mission play time ms `DAT_A59181` (`+= DAT_A500B6` when state 0) shown on victory as h:m:s | `0x4E5FC0`,`0x71F690` | 0 | missing |
| 0x1FD,0x209,0x215 | u32 | citizen killed, female citizen killed, house burnt counters (`0x7C6240` increments; set_* ignore their argument and clear) | | 0 | `CitizenKilled`, `Misc.FCitizenKilled`, `Misc.HouseBurnt` |
| 0x219,0x21D,0x221 | u32 | enemy bribed count, bribed cost sum (`0x4E8500`), bribed-enemy kill count (`0x7C6240`) | | 0 | **missing** |
| 0x226,0x22A,0x22E,0x232 | u32 | gold crates got (`0x49DA30`), total food (set_total_food), food crates got (`0x48A1F0`), food picked up (`0x49DA30`) | | 0 | `GoldCratesGot`, `TotalFood`, `FoodCratesGot`, `FoodPicked` |
| 0x236 / 0x237 | u8 / u8 | food_can_be_picked / objective menu opened (`0x7226A0` sets 1; M? joan0000 = 1) | | 0 / 0 | `FoodCanBePicked`, `ObjectiveMenuOpen` |
| 0x238 | u32 | citizen saved (`0x43BEF0`++) | | 0 | `CitizenSaved` |
| 0x23C,0x240,0x244 | u32 | objective count time, rescue count (limit = set_scenario_rescue_count/limit) | | 0 | `ObjectiveCountTime`, `RescueCount`, `RescueLimit` |
| 0x248 | i32 | reputation (`add_reputation`, `set_reputation`) | `0x659A60/90` | 0 | `Reputation` |
| 0x24C..0x28B | 31 x i16 | scenario general list `DAT_A591DC` (UI health bars `0x728390`), count at 0x28C | | 0 | `MiscState.Generals/GeneralCount` |
| 0x28E..0x292 | 5 B | residue, no code xref (nonzero only in M2/joan) | | 0 | n/a |
| 0x29A,0x29E | ptr,i32 | UI list read by `0x72CAD0`; heap pointer + count | | 0 | n/a |
| 0x29F..0x303 | 0x65 B | challenge block: flags 5 B per stat (STRENGTH, DEXTERITY, LEADERSHIP, DEFENSE) at `+0x29F+5*stat+idx`, restart-duration i32 x5 per stat (+0x2B0/+0x2B4 `+0x14*stat`), per-frame timers decrement at 0x2B4 | `0x65A0E0`,`0x659F40`,`0x4E5FC0` | 0 | `MiscState.Challenge [0x69]byte` |
| 0x304 | i32 | challenge duration | `0x65A2A0` | 0 | in `Challenge` |
| 0x308 | u8 | game finish state: 0 playing, 1 won, 2 lost, 3 restart pending (`0x720CA0`) | `0x6594E0/0x6595E0`, `0x471620` | 0 | `WorldState.Result` |
| 0x309 | i16 | end-condition count | | N | `EndCount` |
| 0x30B | N x 0x1A | end-condition records (§4.3) | | | `EndCond [40]` |
| 0x71B | u8 | stop-unit-process flag (`0x65C500`); hotkey guard `0x42E1A0` | | 0 | missing |
| 0x71C/0x720/0x724 | ptr,i32,i32 | list A ptr, count, capacity | | see lists | n/a |
| 0x728/0x72C/0x730 | ptr,i32,i32 | list B | | | |
| 0x734 | i32 | party gold `DAT_A596C4` (= profile `+0x38` at mission start; `get_unit_gold`, `add_gold`; cap 99,999,999) | `0x4566A0` etc. | profile gold (100 new game) | `WorldState.Gold` |
| 0x738 | u32 | delay before win ms (`set_delay_before_win`) | `0x65FBA0` | 15000 (M1) / 10000 (M2) = script set | `DelayBeforeWin` |
| 0x73C | u32 | clock when all goals first held (0 = no) | `0x471620` | 0 | `WinSince` |
| 0x740 | u32 | total play ms `DAT_A596D0` (= profile `+0x3C` at start) | `0x41C810`,`0x4E5FC0` | profile `+0x3C` | missing |

Rules the writer must keep [C]: `B+0x720`/`B+0x72C` are the real list counts; `B+0x309` the real objective count; `S[+0x287]` = 0 (no embedded units); S written twice and identical; `B+0x71C/+0x728` pointers are re-allocated by the reader (any value); stale pointers inside stage records (`+0x186`, `+0x19E`, `+0x1A2`) are only tested for non-zero.

### 4.2 Lists A and B [S]
`B[+0x71C]` list A (u16 ids) is copied at mission start from the profile (`0x41C810` -> `0x4728F0`: `P+0x28` count, `P+0x2C` list), list B likewise from `P+0x30/+0x34` (`0x472C40`). A is filled by the damage routine `0x495F40` for a target whose unit flag `+0x25B` is set (`0x472620`, de-duplicated insert) and tested by `0x472740`; B is tested in the pickup routine `0x49DA30` (`0x472A90`, gate `psVar5[0xF4]`, then add `0x4729C0`) and in `0x6C5A00/0x6C5F10/0x65C5F0`. Semantics: persistent "already hit / already picked up" ids (shown once-only effects). Retail samples: empty in M1, `[0x48]`, `[0x48]` in M2/joan. **Fresh: both empty** (`00 00 02 00`).

### 4.3 End-condition (objective) record `obj1A`, 0x1A bytes, `end_con.cpp` [C]
`+0 u8 type` (0 required objective: mission can be won only when every enabled type-0 with a description has `finish==1`; 1 lose condition: `finish==2` sets `B+0x308=2`; 2 bonus objective: paid on `finish==1`, left unfinished on win becomes `finish=2`; 3 "must live" flag: forced to 1 on win), `+1 ptr desc` (`0x467300`, non-zero test = present), `+5 ptr desc2/territory link` (`0x467390`), `+9 i16 finish` (0 normal, 1 win, 2 lose), `+0xB i16 para1`, `+0xD i16 para2`, `+0xF i16 enabled`, `+0x11 i32 gold award`, `+0x15 i32 experience award`, `+0x19 u8 reward paid`. Evaluation `0x471620` (win delay `B+0x738`, `B+0x73C`, gold += award into `B+0x734`, XP via `0x5229A0`). Verified on all 7/13/13 records: e.g. M1 obj0 `00 <p1> <p2> 0000 0000 0000 0100 f4010000 e8030000 00` = type 0, finish 0, enabled 1, gold 500, exp 1000. Strings (Windows-1252, NUL-terminated, length incl. NUL) follow each record: `put_short(L1) rec(s1,L1)` if `+1 != 0`, then the same for `+5`. Go: `script.EndCondition` has every field; map `Desc` -> `+1`, `TerritoryLink` -> `+5`, `DescSet` -> non-zero pointer, `Paid` -> `+0x19`.

### 4.4 Stage record `elem1B2`, 0x1B2 bytes [C by code + data]
`+0x00 char[0x41]` world path ("scenario1\S1L1w"), `+0x41 char[0x41]` unit file ("scenario1\S1L1.uni"), `+0x82 char[0x41]` script ("S1L1"), `+0xC3` description script ("S1L1_des"), `+0x104` ("S1L1_obj"), `+0x145` ("S1L1_map"), `+0x186 ptr` VM (reallocated on load), `+0x18A u32` scenario bit bank, `+0x18E/+0x192/+0x196 u32` event banks 1..3 (i3), `+0x19A i32` `set_scenario_stage` value (M1 6, M2 1, joan0000 2), `+0x19E ptr` title, `+0x1A2 ptr` subtitle, `+0x1A6 i32` time limit (-1), `+0x1AA i32` remaining (-1), `+0x1AE i32` scenario mode (0 normal, 1 interact, 2 training, 3 battle). Title and subtitle strings follow as `short L; rec(str,L)` (string bug: second written from first pointer, see g6). Retail data: title "The Arrival" (M1 only; M2/joan have no strings). Go `Scenario{Stage, Mode, Flags, Event[3]}` covers the banks of ONE stage; the port must key banks by stage index to round-trip multi-stage campaigns (all samples have 1 stage).

Fresh stage record for mission n: names from the campaign table (S+0x10 array creation in `0x41CC80`), banks zero (or the live banks), `+0x19A` live, `+0x1A6/+0x1AA = 0xFFFFFFFF` unless the script set a limit, `+0x1AE` live mode. [C] data; [S] that no other field is read after load (script reparse reads only `+0x82/+0xC3`).

## 5. Section 3: world array (map/terrain) [C framing, H for heavy fields]
`put_long(arr+0x2E=1); put_long(arr+0x32=1 (current world recno)); put_long(slotCount=1); short 1; rec[0x92] e; if e+0x6E!=0: rec[0xD5]; e+0x72 x rec[0xAC]; trailer 0`. All three files: `e+0x72` = 1 / 2 / 2 and the stream ends with the free-list long 0.
Created by `0x44E8C0(kind=1, stageRec+0, stageRec+0, 0)` (`0x41C810`): `e+4 i16 kind=1`, `e+6 char[0x20]` name = stage rec `+0x00` ("scenario3\S3L1w"; the same string again at `+0x27`, `+0x47=0`), `e+0x48,+0x4C = 0`, `e+0x50 f32 = -5000.0 (0xC59C4000)`, `e+0x54 f32 = float(w<<11)`, `e+0x58 f32 = float(h<<11)` (w,h = two ints read from `MAP\<name>.WOR`: samples (8,8) and (8,16) -> 16384/16384, 16384/32768), `e+0x5C f32 = 5000.0 (0x459C4000)`, then the world file is loaded (`MAP\<name>.RET`/`.WOR` `0x547590`). `e+0x60..0x63` bytes `01 01 08 00` (M1) / `01 01 0D 00` (M2): `+0x62` = a count (8 / 13) [?]. `+0x6E` sub-object pointer (non-zero test), `+0x72` item count, `+0x76` capacity (0x11 = 17, must be >= `+0x72`), `+0x7A/+0x82` reallocated, `+0x86..0x8E` zeroed by the reader (`0x485450`).
Sub record 0xD5 (`+0x6E`): `+8..+0x17` = the same 4 bounds floats as `e+0x50..`, `+0x20 u32 = 1`, `+0x24,+0x28` counts (M1 `0x105`=261 and `0x108`=264; M2 99 and 104) [?], `+0x4C = 3`, `+0x50 = 8`, `+0x6C = 1`; remaining dwords are heap pointers (`0x13...`, `0x1C..`), ignored. Items 0xAC (`0x484E00` / reader `0x484E40`): `+0x10..+0x1F` bounds again, `+0x20 char name` ("S1L1", "S3L1_1", "S3L1_2" = terrain scene part names, matching `texture\terrain\<name>_scene_sector_N.dds`), `+0x43 u8` forced 0, `+0x4C i16 x2` grid dims (M1 `0x100,0x100`, M2 `0xDC,0xDC`), `+0x50 u32 = 4`, `+0x64 u32` (50/49 = something per scene), `+0x68 u32` sector count (512 / 256: reader allocs `+0x68*4`, `+0x68*0x21`), `+0x7C u32` count x `0x74` bytes; all other words heap pointers (zeroed by `0x484F50`).
**What is known about creation:** the world record header (name, bounds) is filled by `0x44E8C0` (`.WOR` header ints, territories from `.RET` via `0x547590` -> `CreateTerritory` `0x4F9330`). The 0xAC items are scene parts appended by `0x547BF0(world, count)` (callers `0x47AD40` = a map-file parser reading floats*32 and a name, and the reader `0x485130`); the reader allocates `+0x7A/+0x82` buffers of `e+0x76*4` and, per item, three buffers sized from the item's own counts (`0x484E40`: `item+0x68*4`, `item+0x68*0x21`, `item+0x7C*0x74`), then `0x484F50` zeroes the item's runtime pointers (`+4,+0x54..+0x60,+0x78,+0x84..+0xA8,+0x64`).
**Unresolved [H] (not decodable from the dump in reasonable time):** `e+0x62` (8 / 13), sub `+0x24/+0x28/+0x4C/+0x50/+0x6C`, item `+0x4C(i16 x2)/+0x50/+0x64/+0x68/+0x7C`. They size reader allocations, so a wrong value is a load hazard (not cosmetic). **No template-free recipe exists yet.** The retail samples cover only S1L1 and S3L1 and retail bytes must not be shipped (docs/07), so the port cannot copy them. Options in risk order: (1) decode `0x47AD40`/`0x41D400` scene-part creation to derive the counts from the map files the engine already reads (needs one more report); (2) try the minimal image `e+0x6E = 0` (no sub record), `e+0x72 = 0` (no scene parts), `e+0x76 = 17`, bounds from the `.WOR` header, name from the stage record - unverified, the loader then rebuilds the scene through `0x620A50(name)`/`0x70E1D0` only if it needs no saved parts [?]. Treat section 3 as the single largest "does it load" risk and keep a loud TODO. Go mirror: `engine/world_host.go` loads the same map but has no `world_array` image. MISSING: `WorldImage` (name, bounds, scene part list with counts).

## 6. Section 4 fresh recipe (summary)
1. `B` = zero block; set `B+0..4 = 01`, S fields (mission, stage idx, target stage, stage count), counters from `WorldState` (§4.1), end conditions (§4.3), gold/play-time, lists A/B from the profile (empty on a new game).
2. `S := B[0x17:0x17+0x289]` (copy) and write both.
3. Stage records (`S[+0xC]`), each with its 4 flag banks; embedded record all zero.
4. `S[+0x287] = 0` (no units), `B[+0x309]` objectives in script order (their recno-1 = script `set_end_condition_*` index).
5. Lists A/B blocks.
CONFIDENCE [C] layout, [S] fresh defaults (retail files agree for all non-script fields).

## 7. Sections 8, 18, 19: place / territory / trigger (what the game stores)
### 7.1 Section 18 territory (0xE0, `CreateTerritory` `0x4F9330`) [C, h6]
Layout in h6 §3.7a (not repeated). Retail data check: `+0x24..+0x4B`: `00 00 00 01 | bbox x4 | owner | name8 ...`; the ScrName at `+0x3C` (`"s1_1"`, `"s3_3"` = lower-case `s<mission>_<n>`), `+0x45 DisableBeingAttacked`. Fresh: created from the stage `_PLA`/script `CreateTerritory` calls (engine territory table) in recno order (1..N, no slot flags). Zero all unused slots.
### 7.2 Section 19 trigger system (obj `0xA5CCD0`) [C framing, S fields]
`rec[1]` (`obj+0x1D`): 0 in all 3 samples; no reader/writer located (xrefs only through `this`); write 0 [S]. Then `put_long(count)` and `count x rec[0x43]` (record map h6 §3.7b). Triggers are created by `0x4EEF00` from stage `.stg` `CreateTrigger` blocks and **removed when consumed** (M2 had 2, joan0000 1): the saved list is the live list, so a synthesized save must write only triggers still pending. Types: PLAY_ANIMATION `0x100`, ATTACK 1, ARROW_ATTACK 2, FADEOUT 4, FADEIN 8, THROW `0x10`, GATE `0x20`, STONE_ATTACK `0x40`, FOG `0x80`, PLAY_SOUND `0x800`, PLAY_AMB_SOUND `0x1000`, EXPLOSIVE_ARROW `0x2000`, KEG `0x4000` (i7). Retail: M1 types `0x100,0x1000,0x800,0x100`; M2 `0x1000` + `0x20`; joan0000 `0x1000` (the `0x20` gate trigger fired in between).
### 7.3 Section 8 place array: h6 §3.7. Fresh: live `entities.Place` list in recno order with the `+0x1DE` link and trailing `i16` link id.

## 8. Section 11: modify_item_array [C writer/reader, verified on data]
Owner `0xA50530` (xref DATA from `0x474EC0` line 0x47590A). It is a **list of item pointers**: the item factory `0x49EA90(typeId)` creates an item by category (class switch 1,2,3,4,0xA,0xB,0xD,0xE,0xF/0x13,0x11,0x12,...), pushes it into the item array, and **if `0x4A4050(typeRecord)` is true calls `0x4AFA80(itemRecno)`**, which pushes the item pointer into this array and stores the new slot in the item (`item+6 i16`, saved as `rec[+2]` of the section-10 base record, because that record starts at object `+4`; `rec[+0]` = item recno, `rec[+6]` = item type id = object `+10`). Writer `0x482B50`: `put_long(slotCount)`; per slot: empty -> `put_short(0)`; else element = item pointer, type record `0x425CE0(item+10)` (`*(table+0x14) - 0x2BF + id*0x2BF`, record first short = category), if `0x4A4050` true -> `put_short(1); put_short(item recno (+4))`, else `put_short(0)`; trailer = free list of freed slots. `0x4A4050` is true for categories {1,2,3,4,6,7,8,9,10,11,13,14,15,17,18,19,20}; false for 0, 5, 12, 16 and >= 21. Reader `0x482C60`: flag 0 -> empty slot (`0x584BD0`), else `id=i16`, `0x425D20(id)` (item by recno from the item array) pushed (`0x5857A0`), trailer `0x585BB0`; afterwards the loop over the **item array** deletes (`0x49F370`) every item of kind (`+0x4E`) 1 or 2 with virtual `+0x44` true (transient items are not meant to survive a load).
**Verified (script `verify.py`/`d10.py`, 3 files):** flagged ids == live item recnos of section 10, in order (67 / 246 / 246 of 836 / 3003 / 3003 item slots); for every item `modify[item.rec[+2]] == item.recno`. M1 slots 1..27 == recno, then slot 28 holds recno 763 (items 28..762 were created and freed: their slots are in the free list `22 00 00 00` x34 entries); M2/joan: slot == recno, no free list.
**Fresh recipe:** for each live item whose type category passes `0x4A4050`, in recno order: slot = next index 1..K, write `(1, recno)` and set the item's section-10 `rec[+2] = slot`; no free list (`00 00 00 00`). Items whose category fails the predicate have `rec[+2] = 0` (not in the list) [S]. This reproduces M2/joan exactly and M1 up to slot numbering (M1's holes are history). Go: items live in `entities`/`items` DTOs; needs the item type category lookup (type table record `+0`) and the modify slot field in the item DTO (`rec[+2]`); **both missing**. Priority: medium-high (the reader rebuilds the pointer list from it; with an empty section the items exist but the transient-item cleanup and the factory index differ).

## 9. Section 14: profile array [C]
`put_long(slotCount=1); put_short(arr+0x2E = current profile index = CONFIG+0x2E = 1); slot short 1; rec[0x48] P; rec[0x20] name; put_long(nChars); nChars x rec[0x20] code; nChars x {rec[0x20] code; hero; put_short(n); n x hero}; put_long(n1); n1 x i16; put_long(n2); n2 x i16; put_long(P+0x40); trailer`. Verified here: P records of M1 (136 B total), M2/joan (3602 B): `P+0x00 char[0x20]` name = "Player" (= CONFIG `+0x17`), `+0x20 i32 nChars (0 / 2)`, `+0x24 ptr`, `+0x28 i32 n1`, `+0x2C ptr`, `+0x30 i32 n2`, `+0x34 ptr`, **`+0x38 i32 gold (M1 100, M2 2360)`**, **`+0x3C i32 total play ms (0, 768595)`**, **`+0x40 i32 command points (0, 2000)`**, `+0x44 0`. The profile is the cross-mission memory: `0x41C810` copies `+0x38 -> B+0x734`, `+0x3C -> B+0x740`, `+0x40 -> DAT_A5B9F0`, lists `+0x28/+0x30 -> B` lists; the mission-end path writes B values back into P. Character codes: `JEAN_DE_METZ`, `JOAN_OF_ARC` at M2 (heroes that survive mission 1 with their inventories: two `hero` records of `rec[0x432]` + equipment, 3414 bytes after the codes); M1 has none.
Fresh (new game, before mission 1): `nChars=0`, `n1=n2=0`, gold 100, play 0, command points 0 (exactly the M1 bytes). At a later mission: nChars = surviving party heroes (hero grammar = unit element, S12 §3.5, `savecompat.UnitSnapshot`), gold/play ms/cp from B / profile, lists from B. Section 14 uses `put_long` counts and `put_long(P+0x40)` (unlike `Player.dat`). The 4 count/pointer duplicates inside `rec[0x48]` are ignored by the reader. Go: `savecompat.Profile` exists (raw 0x48 record); add typed accessors `Gold`, `PlayMs`, `CommandPoints`. Engine: gold and CP exist (`WorldState.Gold`, controller CP); profile roster/hero persistence missing.

## 10. Section 18 / 19 / 20: DTO spec and engine mapping
(see 7.1, 7.2, 12). All three are "live list" sections: the engine must keep **recno order and creation identity**; no free lists for 18/19 (plain arrays).

## 11. Section 20 message log (obj `0xA53C28`, `msglog.cpp`) [C]
Header 21 longs: `+0x2E` total count (22 / 29 / 30), `+0x32` id of the last added record (22 / 29 / 30), `+0x36` **current mission number**, set by `0x4B3160(mission)` at mission start (it also clears that mission's group if non-empty; i10 called it "last cleared mission"). M2-autosave has `+0x36 = 2` although its newest record belongs to mission 1, so it is NOT the last record's mission (1 / 2 / 2), `+0x3A+4m` head id of group m (9 groups, index = mission number: `[0,1,0..]` M1/M2, `[0,1,30,0..]` joan0000), `+0x5E+4m` entry count per group (`[0,22]`, `[0,29]`, `[0,29,1]`). Then `put_long(slotCount)` (= total count), per slot `short 1` + element (all live, no free list, trailer `00000000`) - consumed exactly in all 3 files (Python parse: 22, 29, 30 elements, tail `00 00 00 00`).
Element rec[0x1F]: `+0 i16 mission`, `+2 u8 kind` (0 dialog, 1 attention), `+3 u32 id` (= slot), `+7 u32 prev id`, `+0xB u32 next id` (0 = none; chain per mission group), `+0xF u32` timestamp = game clock ms at add (M1: `0x445F44`, 163 ms after mission start `0x445EA1`; monotone with id) [S; i10 called it "param_5 lookup"], `+0x13 i16 textLen`, `+0x15 i16 portraitLen`, `+0x17 ptr text`, `+0x1B ptr portrait`; then `rec(text, textLen+1)` and, when `portraitLen>0`, `rec(portrait, portraitLen+1)`. Portraits seen: `METZ1`, `TMESS`, `F_ARCH`, `M0009` (attention) - portraitLen is 5/6 in all samples, so retail always writes the second record.
De-dup (i10 `0x4B2D30`): append is refused when a record with the same mission AND `stricmp(text)==0` exists, so ids are dense and the log accumulates across missions within a campaign (M2 autosave contains mission 1's 29 lines). The saved log is the live log; fresh = the engine's `ui.MsgLog` content with ids/links recomputed: `id = ordinal`, `prev/next` per the chain rule below, group head = first id of that mission, group count = per-mission count, `+0x2E` = `+0x32` = last id (= count), `+0x36` = current mission number (not the last record's mission). Go: `ui.MsgLog{recs []LogEntry}` has mission/kind/text/portrait; **missing:** per-mission chain ids and the clock stamp (derive deterministically; the stamp is display-irrelevant [?], keep monotone).
Chain rule [C by data]: `prev/next` (`+7/+0xB`) follow the **global** append order, not the mission group: joan0000 record 29 (mission 1) has `id 0x1D, prev 0x1C, next 0x1E` and record 30 (mission 2) has `id 0x1E, prev 0x1D, next 0`; the last record always has `next = 0`, the first `prev = 0`. Only the group head/count arrays are per mission. So fresh: `prev = id-1` (0 for the first), `next = id+1` (0 for the last), group head = first id of that mission, group count = per-mission count.

## 12. Engine mapping and missing state (priority list)
Existing live state (Go): `script.WorldState` (end conditions with all fields, count timers, gold, reputation, food, crates, citizen counters, result, win-since, delay, challenge block, real start), `script.Scenario{Stage, Mode, Flags, Event[3], FlagBackup[4]}`, `engine.Clock`, `ui.MsgLog`, `entities` places/units/items, `savecompat` DTOs for all sections (no engine wiring: `internal/engine` does not import `savecompat`).
Missing for a save the original can load (priority order):
1. **Mission/stage metadata**: mission number, stage index/count and per-stage records (names, banks, stage value, limits, mode). Without it `0x41EA60` cannot pick scripts (reads `S+4`, stage `+0x82`).  
2. **Flag banks per stage** (today only one bank set).
3. **Territory/trigger/place live lists with identity and consumption state** (triggers consumed must disappear).
4. **Section 13/10/9/7 images from the engine** (units/items/facilities/nations): already DTO-complete, need engine<->DTO conversion (largest work item, S06).
5. **Calendar** day/year/minutes and play seconds (section 1) plus `B+0x1F1/B+0x740` mission play time and gold/profile cross-mission fields.
6. **Message log chain ids** (§11).
7. **Section 3 world image** (map name, bounds, terrain parts): highest "does it load" risk; recommend a retail-template patch (§5).
8. **Section 11 item index** (item type category + per-item modify slot, §8).
9. Bribed counters (`B+0x219..0x221`), `B+0x71B`, calendar, `sys+0x32`.
10. Sections 6/12 trivially empty; sections 15/16/17 from controller/light/HUD (S12 table).

## 13. Questions asked, answers
**Q1. Does the loader check markers, anything beyond `RSav`?** ANSWER: no (only magic, `flags&0x80`, I/O success). CONFIDENCE [C]. EVIDENCE `0x4735C0` (marker `read_rec(4)` dummy), `0x477E80`, `0x478520`.
**Q2. Is script VM state saved?** ANSWER: no; cursors, run codes, file-local INT variables, run-once flags, pause deadline `DAT_A6A254`, RNG are absent from all 20 sections; persisted script state = per-stage bit/event banks, stage value, mode, counters in B, `B+0x734` gold. CONFIDENCE [C] (range check vs owners + `0x41EA60` re-parse). `init{}` re-runs [S].
**Q3. What does the loader overwrite/ignore?** ANSWER: see S12 §3.5a plus: `B+0x1DD` (clock), VM pointers (`stage +0x186`, `B+0x1B1`), light blocks restored after init, `sys+0x4A`. CONFIDENCE [C].
**Q4. 7 write sections:** ANSWER: §4-§11 above (framing in g6, content map here). CONFIDENCE [C] for framing and the B/stage/objective/profile/log/territory/trigger maps; [C] for section 11 (verified on data); [H] for section 3 heavy fields (§5, no template-free recipe).

## 14. Go DTO spec (names/types, additions to `internal/savecompat`)
```go
type BattleView struct {            // typed view over BattleSnapshot.B
  Mission, Stage, TargetStage, StageCount int32
  GoldParty int32                   // B+0x734
  PlayMs, PlayMs2 uint32            // B+0x740, B+0x1F1
  StartClock uint32                 // B+0x1DD
  CountTime [3]uint32               // B+0x1E1..
  Counters ...                      // §4.1 offsets (CitizenKilled 0x1FD, FCitizenKilled 0x209, HouseBurnt 0x215, Bribed 0x219, BribedCost 0x21D, BribedKills 0x221, GoldCrates 0x226, TotalFood 0x22A, FoodCrates 0x22E, FoodPicked 0x232, CanBePicked 0x236, ObjMenuOpened 0x237, CitizenSaved 0x238, ObjCountTime 0x23C, Rescue 0x240/0x244, Reputation 0x248)
  Result uint8 // 0x308
  StopUnits uint8 // 0x71B
  DelayBeforeWin, WinSince uint32 // 0x738, 0x73C
}
type StageView struct{ World, Uni, Script, Desc, Obj, Map string; Bits, Event [3]uint32; Stage int32; TimeLimit, Remaining int32; Mode int32; Title, Subtitle string }
type EndCondRec struct{ Type uint8; Finish, Para1, Para2, Enabled int16; Gold, Exp int32; Paid bool; Desc, Link string }
type ProfileView struct{ Name string; Gold, PlayMs, CommandPoints int32; Chars []string; ListA, ListB []uint16 }
type MsgEntry struct{ Mission int16; Kind uint8; ID, Prev, Next, Stamp uint32; Text, Portrait string }
type SaveInput interface{ ... }     // engine hands typed state; `SynthesizeSAV(in SaveInput) ([]byte, error)` fills §4-§11
```
`SynthesizeSAV` must write every section in order with markers; reuse `Marshal*` for 3, 4, 11, 14, 18, 19, 20; it must keep the invariants: S twice and equal, second-string bug emulation (first string zero-padded to len(second)+1), lists A/B counts real, world `+0x76 >= +0x72`, section 14 `put_long` counts, free-list second dword `0xEEEEEEEE`.

## 15. Verification against the three retail saves (read-only; `verify.py`, `d3.py`, `d4*.py`, `d10.py` in the scratchpad)
Container: 20 sections + 21 markers split in all 3 files; Go tests with `JOA_DATA_DIR` PASS (`TestRetailSectionPins`, `TestH6RetailSectionsRoundTrip`, `TestSyntheticMiscSectionsRoundTrip`, `TestConfigRetailAndDefaults`: 3/3 files, sections 3, 4, 11, 14, 18, 19, 20 parse to the exact end and re-marshal).
Recipe round-trips (fields taken from the documented model, everything else zero/constant, then diffed against retail bytes):
- **B (0x745)**: residual differences only at heap-pointer fields (`0x27-0x2A` stage array, `0x30C..` objective string pointers (+1/+5 of each obj1A), `0x71C-0x71F`, `0x728-0x72B` list pointers) and the 5 residue bytes `0x28E`, `0x290-0x292` (present only in M2/joan0000, no code references). Every documented scalar field (S header, clocks, counters, gold, delay, results, end-condition scalars, list counts/capacities) matches byte-for-byte in all 3 files.
- **Stage record 0x1B2**: residual only `+0x186..0x189` (VM pointer) and, in M1, the title/subtitle pointers `+0x19E/+0x1A2`.
- **Section 20**: header (count, last id, group heads, group counts) and every record's `id/prev/next` recomputed from the record list: exact match in all 3 files except `+0x36` in M2-autosave (value 2 = current mission, not derivable from the records; hence the correction above). Timestamps `+0xF` are strictly increasing in all files (not derivable; use game clock).
- **Section 14 P (0x48)**: exact match for M1; M2/joan differ only at the three heap pointers `+0x24`, `+0x2C`, `+0x34`.
- **Section 11 vs section 10**: ids == live item recnos, `item.rec[+2]` round-trips (§8).
- **Section 4 tails**: empty list block = `00 00 02 00`, one-entry = `01 00 02 00 48 00` (consumed exactly).

## 16. Open items
`B+0..4` roles; `e+0x62` and the scene-part counts in section 3 (see §5, the main risk); `+0x1D` of the trigger system (0 in all samples, no reader/writer found); exact semantics of section 5 (`0x0A`); which fresh `rec[+2]`/slot assignment the factory gives to items whose category fails `0x4A4050` [S]; whether the original accepts `init`-less loads (n/a). The decisive test (original loads a Go-written save) needs running the game, which is forbidden to this agent.
