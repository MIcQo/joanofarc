# i13 - Remaining fresh-save differences: sections 16, 17, 19, items/facilities (sections 9-11)

Method: text dump via `.claude/skills/ghidra-decompile/scripts/dq.py` (note: `scripts/dq.py` is under `.claude/skills/ghidra-decompile/scripts/`), raw exe bytes read with a Python PE reader for data constants, the 3 retail saves read-only (`/Volumes/WDBLACK/Wars and Warriors - Joan of Arc/SAVE/`), a scratch Go dumper (separate module with `replace joanofarc`, uses `savecompat.ParseSAV`) and Python splitters in `/private/tmp/claude-501/s/253830098305/scratchpad/i13/`. No live Ghidra. Confidence: [C] code+constants+data agree, [S] strong, [H] inferred, [?] open.

## 0. Surprises and reference choice
1. **Fresh-start reference = Mission2-AutoSave only** (minutes 900.0 = S3L1 `set_game_start_date(...,900,0,1440)`, 3 play seconds, stage 1, sec-16 records 9/10 all zero = saved before the first light tick). **Mission1-AutoSave is mid-mission** (minutes 851.4 = 720+131.4, 366 play seconds, stage 6, 22 log lines, 67 items vs 28 stg candidates). joan0000 is later still. "Fresh" claims below are verified on M2 only.
2. Section 17 is **not a HUD/speed-key block**: it is the **objective banner list** (enabled end-conditions + banner state machine). A simulation of the original list code reproduces M2 byte-exact, including stale tail slots.
3. Section 16 "8 dwords" are rain/snow weather parameters read from the world `.day` file plus roll results; the 2 `0x194` records are the day-stage blend and the weather blend records.
4. **Triggers are only created for nodes streamed in** (`0x450EA0` creates only when `param_2 != 0`; mission build `0x439FF0` passes 0, stream-in `0x4F2F80` passes 1). Go's `triggers()` iterating all nodes is wrong for multi-node worlds.
5. 0x100 trigger `+8` id is the **item's section-11 modify slot** (`item+6`), not an animation id (corrects FACTS line 580 wording).
6. M2 items: **119/119 gameplay items = `CreateObject` blocks of gameplay category, in node order then file order, positions = block X/Y + node origin, Z raw** (verified name+order+position on all 119).

## 1. Section 16 (light system obj `0xA47E08`, writer `0x485AB0`, reader `0x485BF0`)
Layout (record framing `u16 len + bytes`): 8 x rec[4] at obj `+0x58C,+0x590,...,+0x5A8`; rec[0x18C] at `+0xC`; rec[0x194] at `+0x198`; rec[0x194] at `+0x32C`; then 2 trailing zero bytes (1260 B total in all 3 files).

### 1.1 The 8 dwords [C]
| obj off | type | meaning | source / writer | M2 | M1 (mid) |
|---|---|---|---|---|---|
| +0x58C | f32 | RainProbability (percent) | `.day` `RainProbability`, parsed in `0x4A7450` | 0.0 | 90.0 |
| +0x590 | f32 | RainPercentage / 100 (intensity weight) | `.day` `RainPercentage` / double 100.0 (`0x9D03C0`, read from exe) | 0.7 (`0x3F333333`) | 0.7 |
| +0x594 | f32 | rain start minute-of-day (0 = none scheduled) | roll below; cleared to 0 when rain stops (`0x4A7F70`) | 0 | 0 |
| +0x598 | f32 | rain remaining minutes | set `rand(180)+400` when rain starts (`0x4A7F70`), decremented by elapsed minutes while >0; reset 0 by the roll | 0 | -238.005 |
| +0x59C | f32 | SnowProbability | `.day` | 0 | 0 |
| +0x5A0 | f32 | SnowPercentage/100 | `.day` | 0 | 0 |
| +0x5A4 | f32 | snow start minute | roll | 0 | 0 |
| +0x5A8 | f32 | snow remaining | | 0 | 0 |
All shipped `.day` files: SnowProbability 0, SnowPercentage 0, RainPercentage 70. RainProbability per world: S1 90, S2 80, S3 0, S4 30, S5 25, S6 15, S7 20 (S6 = mission 8; S5 shared by M5/M6).

### 1.2 Roll at mission start [C code, ? seed]
`0x4A5020` (world setup), `0x4A5630` (called by `set_game_start_date` handler `0x659550`) and `0x45B160` (called from the day rollover `0x4953D0`, which increments the day, derives month/year and updates calendar `+0x48`) all do:
```
if rand(100) < RainProbability:  start = rand(ftol(calEnd - calStart)) + calStart ; remaining = 0   (+0x594, +0x598)
if rand(100) < SnowProbability:  same for +0x5A4/+0x5A8
```
`rand(n)` = `0x590540`: `state = state*0x15A4E35 + 1; return n * ((state>>16)&0x7FFF) >> 15`, state at `0xA45FA8+0x7A` (`0xA46022`). `calStart/calEnd` = calendar `+0x1C/+0x20` (`0xA47BC4/BC8`) = args 5 and 6 of `set_game_start_date(year, month, day, minute, min, max)`; all 8 shipped scripts pass `0, 1440` (`+0x20` default 1440.0 is the ctor value). The clock `0xA47BB4` = clamp(arg4, arg5, arg6) (`0x590b00`). So a fresh roll is: `r1=rand(100)`; if `r1 < prob` then `+0x594 = rand(1440)` (`ftol(1440-0)`). The roll runs twice at mission start (world setup with old/zero window, then set_game_start_date), second wins.
**Seed:** no static WRITE xref to `0xA46022` exists in the dump; the seed is process state (not saved; sec-1..20 do not cover it). Go must use its own gameplay RNG. [?] for bit-exactness, [C] for distribution.
**M1 `-238.005` explained [S]:** `0x4A5630` does not update the previous-clock `+0x4C0`; the first `0x4A7F70` after set_game_start_date sees elapsed = 720 (`0x4956A0`: `cur-prev`, wrapped by `calEnd-calStart` when negative), starts rain, sets `+0x598 = rand(180)+400 = 482`, then decrements by 720 in the same call = -238; rain stops and `+0x594 = 0`. That is a mission-1 quirk (start 720), not generally reproducible.
Rain trigger per frame (`0x4A7F70`): needs `+0x594 != 0`, `+0x594 <= clock`, no cut-scene (`0x4301C0`==0), rain inactive, `+0x598 <= 0`, and a "RAIN" stage in `special.lgt` (`0x4A9530`); then `0x4C02B0(stage, 60.0 min, +0x590)`; Snow same with `special.lgt` "SNOW". Rain-active flags live in the weather object (`0x689FB0`, `this+1+type`) and are **not saved**; on load rain is not active, and `+0x594/+0x598` words are restored (loader forces `+0x598`/`+0x5A8` = 0, `0xA483A0/B0`, so those two words are don't-care; write 0).

### 1.3 The two 0x194 records [C]
Each = a 0x18C stage-shaped delta record + `f32 timer` at rec `+0x18C` + `f32 rate` at rec `+0x190`:
- `+0x198` day-stage blend: filled by `0x4B21A0(stage, durationMin)` at a stage boundary (name `+0`, light count `+0x40`, on-flags `+0x43+0x1A*j`, per-light deltas at `+0x44..` = (target-current)/duration, sun/scatter deltas, `timer(+0x324)=duration`, `rate(+0x328)=1-weatherRate`). Applied per frame by `0x4A7F70` (`min(timer, elapsed)*rate`).
- `+0x32C` weather blend: `0x4C02B0`, timer(+0x4B8)=60.0, rate(+0x4BC)=RainPercentage/100; zeroed (rate kept) when timer<=0.
- When timer<=0 each record is `memset 0` then `0x617EE0` writes the 24 default dwords at rec `+0x12C..+0x18B` (`lightStageDefaults` in Go `lightstage.go`; confirmed present in M1 rec 10 and joan0000 recs 9/10).
- **Fresh (M2, first frame, before any light tick): both records ALL ZERO** (`0x4A5970` memsets). After the first light tick: zeros + the 24 default dwords (joan0000). M1 rec 9 in flight: name "Normal_12", count 2, flags, `timer=48.6=900-851.4`, `rate=1.0`, deltas 0.
Go spec: `LightView.Weather` = zero records for a save taken before the first world tick (the autosave); otherwise defaults-only records (`+0x12C` 24 dwords); transition-in-flight (rare) may be approximated by defaults-only because the current stage record `+0xC` already holds the blended values (loader does not need the delta). `Words = {RainProbability, RainPercentage/100, 0 or rolled start, 0 or remaining, snow x4}` with the roll above; snow always 0. Go currently writes `DefaultLightWords = {0, 0.7, 0...}`: correct only for S3 (prob 0). Needs `.day` probabilities.
CONFIDENCE [C] fields/units, [S] roll order, [?] RNG seed.

## 2. Section 17 (object `0xA4D618`, writer `0x4843D0`, reader `0x4845A0`) [C]
Records: `u8 +0x14D`, `u8 +0x14E`, `i32 +0x14F`, `i32 +0x153`, `0x28 B +0x157` (i16 x20), `0x28 B +0x1A7` (i16 x20), `u16 +0x1F7`, `0x50 B +0x1F9` (u32 x20), `0xA0 B +0x299` (i32 x40); sizes 1,1,4,4,40,40,2,80,160, then 0-length tail.
Meaning (objective banner list, UI class around `0x70xxxx`):
| field | meaning | writers |
|---|---|---|
| +0x14D | banner visible | set 1 by notification pushes (`0x707400/0x707960/0x707B20/0x707CE0`, plus `0x7076C0` for script `0x65A400`, added by i30d), cleared by `0x704810` fade end and `0x6F9720` (UI reset) |
| +0x14E | user-pinned (key `0x2E` toggles in `0x42E1A0`), cleared 0 on notification | |
| +0x14F | state 0 hidden, 1 fade-in, 2 fade-out, 3 shown 12000 ms (`0x704810`: 3 -> 2 when `clock-ts >= 12000` and not pinned) | |
| +0x153 | game-clock ms of last state change | |
| +0x1F7 | entry count | `0x7078C0` (append), `0x7072C0` (remove), `0x707400` (insert front) |
| +0x299[i] | end-condition recno of entry i (index+1) | |
| +0x157[i] | `strlen(notification text)+1`, 0 = none | |
| +0x1A7[i] | kind: 0 WIN-finished (`0x707960`), 1 LOSE (`0x707B20`), 2 NORMAL/new (`0x707400`) | |
| +0x1F9[i] | clock ms of the notification | |
List ops: `add_end_condition` (`0x471E20`) appends (`+0x299[n]=recno`, `+0x157[n]=0`, `+0x1F9[n]=0`, `+0x1A7` untouched); `set_end_condition_enabled(n,0)` (`0x65A720` -> `0x7072C0`) removes entry n, sets slot to 0 then shifts `+0x299/+0x157/+0x1F9` left (**not** `+0x1A7`; the last slot keeps its stale old value); enabled 0 -> non-0 (`0x707400`) inserts at front shifting everything incl. `+0x1A7`, sets len/time/kind 2 and starts the banner (state 1, `+0x14D=1`).
**Verification (M2):** appending 13 end conditions then disabling 1-5 and 10-13 (script `S3L1_des.sce` lines 12-124) gives count 4, list `[6,7,8,9,0,13,13,13,13,13,13,13,13,0,...]` = retail `+0x299` exactly (index 4 = 0, indices 5..12 = 0xD). All of `+0x157/+0x1A7/+0x1F9` zero, `+0x14D=0,+0x14E=0`, `+0x1F7=4`. `+0x14F = 3` and `+0x153 = 0x4E7702` in M2 are **stale** from mission 1's banner (`0x6F9720` clears `+0x14D`/`+0x1F7` but not `+0x14F`; `0x704810` rewrites `+0x14F=0` next frame when `+0x14D==0`) -> fresh Go value 0/0.
Go spec: keep an ordered `ObjectiveList` in the engine: replay the end-condition builtins (`add`, `enabled`) with the exact array semantics (40 i32 slots, stale tail, 20-entry i16/u32 arrays). Fresh start = replay of the `_des` script calls. Mid-mission: banner fields from the UI banner (state/timestamp) or 0 if the banner is not modelled. Note the `_des` script re-runs on load (`0x41EA60`) and the loader's list reset `0x6F9720` clears count first, so section 17 content is rebuilt by that rerun [S]; exactness matters only for banner/ordering cosmetics. CONFIDENCE [C].

## 3. Section 19 (trigger_system `0xA5CCD0`)
Framing: `rec[1]` (obj+0x1D, always 0), `put_long(count)`, `count x rec[0x43]`, list is a plain array (delete shifts). Per-frame processor `0x4EF090` scans triggers vs units; time gate `+0x26 <= clock`.
### 3.1 Creation sites
| type | created by | at mission start? |
|---|---|---|
| 0x100 PLAY_ANIMATION | `.stg` `CreateTrigger` (`0x450EA0` line 99-113): `0x4EEF00(0x100, 2, id, 1, 0, 1, x, y, z, radius, 0,1,0,0,0,0)`; id = `*(i16*)(0x425D20(item)+6)` where item = `0x49F420(target_item)` (item by name); skipped when the item is missing or that short is 0 | yes, if the node is streamed in; **id = the item's modify slot (section 11)**; M1 ids 13/12 = tentS1L1a/b |
| 0x800 PLAY_SOUND, 0x1000 PLAY_AMB_SOUND | `.stg` CreateTrigger: `(type,4,soundId,3,0,1,x,y,z,radius,0,0,0,0,0,0)` | yes (node streamed in) |
| 4/8 FADEOUT/FADEIN, 0x80 FOG, 0x20 GATE (stg form) | `.stg`: `(type,1,0,1,0,1,x,y,z,radius,0,1,0,0,...)`, 0x80/0x20 `+0x24` = extra int | stg-defined |
| 0x20 GATE (runtime) | `0x65C530(item, delay)` (builtin around `0x535640`; also `0x4A71F0`, `0x43B2D0`, `0x44A430`): `(0x20,2,itemSlot,1,mainChar,1,0,0,0,1.0,0,clock+delay,clock+delay,1,0,0)` | script-posted, M2 has one at first frame (id 19, `+0x0E`=135 main char, `+0x26/+0x2A` = clock) |
| 0x800 (runtime) | unit action sounds `0x50DB80`: `(0x800,4,soundId,...,pos,cullRadius,now+delay)` | runtime only (M1 had one) |
| 1,2,0x10,0x40,0x200,0x2000,0x4000 | combat/throw code | runtime only |
### 3.2 Record `0x43` (retail, verified on 6 records)
`+0 u32 type`, `+4 i32 arg (2 for 0x100/0x20, 4 for sounds, 1 for stg fade/fog)`, `+8 i16 id`, `+0xA i32` (1 for 0x100, 3 for sounds), `+0xE i16` (target unit/main char; 0 for stg), `+0x10 i16`, `+0x12 u8 = 1`, `+0x13 f32 x`, `+0x17 f32 y`, `+0x1B f32 z`, `+0x1F f32 radius` (M1: 12055,13201,165,60; 3868,10147,-462,2000), `+0x23 u8 0`, `+0x26 u32 fire time` (1 for 0x100 stg ones; 0 for 0x1000; clock for runtime ones), `+0x2A u32` (= `+0x26` for runtime ones), `+0x2E u8` cleared by `0x4EF090`.
Retail M1 trigger positions: stg X/Y plus the node origin (`+0x44/+0x48`), z raw (Go already does this for sounds).
### 3.3 Fresh-start content and order
- M2 (fresh): `[0x1000 (9373,9091,0,400) from S3L1_1.stg][0x20 gate posted by init]`. S3L1_1.stg has exactly 1 trigger, S3L1_2 none -> file order holds.
- **Only nodes streamed in contribute** (initial camera box via `0x547630`). Go must restrict to the nodes the engine has loaded at save time (initial box at the autosave), not all nodes (counts per world: S4 34/13/0/4, S7 6/8/26/..., S5 1/0/1/...).
- M1 (mid-mission) order `[tentA(0x100), amb(0x1000), 0x800 runtime, tentB(0x100)]` is not stg order `[tentB, tentA, amb]` (stg order b,a,amb): consistent with a node unload/reload re-creating triggers (new ones append) [H]; **do not claim file order beyond M2**. Whether `0x42AC40` (node unload) deletes a node's triggers or the re-stream duplicates them is **open [?]**.
Go spec: 0x100: look up the item named `target_item` among created gameplay items, take its modify slot (section 11 slot = rank among live gameplay items in recno order, see §4) and write the record above; if the item is absent/slot 0 write nothing. Script-posted gates: record them when the gate builtin runs (`+0x26 = clock + delay`). Consumption tracking remains missing. `+0x1D` stays 0 [?: no reader/writer].

## 4. Items and facilities at fresh start
### 4.1 Items (sections 10, 11) [C]
- Created in the **mission build** (`0x439FF0 -> 0x44E5F0(stg, 0)` per node, in `.wor` node order, `.stg` file order) by `0x4F3DF0` for each `CreateObject`: type found by name (`0x4A36C0(Path+ObjectFile)`, error text "object %1s not found!"); item created via factory `0x49EA90(type)` **iff `0x4A4050(type) != param_2`** and `type[1] != 6` and `type[0] != 0xC`. With `param_2 = 0` (mission build) only gameplay categories (1,2,3,4,6..11,13..15,17..20, per i11 §8) become items; the same call with `param_2 = 1` (stream-in `0x4F2F80`) creates the decor (non-gameplay) objects, which are transient and are never present in a save's live set (all live items in all 3 files are flagged in section 11 or class 6 weapons).
- Fields applied from the block: position `X+nodeOx, Y+nodeOy, Z` (`+0x52` rec offset f32 x3), HD degrees x pi/180 as rotation, `Scale`, `Kingdom` -> nation slot (`+8`) via `0x4B91A0/0x4B67E0`, `Treasure` / `TreasureLevel` for container items (category 10: `0x463ED0` code else `0x4A36C0` name -> extra record: `i16 treasureItemId`, level; `-1` = item default `type+0x36`), `InitState` (category-1 items: `+0xD1` byte of extension; category 0xE: virtual `+0x64`), `ObjectName` -> name copy at obj `+0xC`. Check: M2 slot 1 goldTreasurebox treasure `jean_sword_lv2` -> extra `a0 00 01 00...` (`0xA0 = 160` = item.res row 160 jean_sword_lv2, level 1) [C].
- **Verification (M2):** 3148 `CreateObject` blocks in S3L1_1 + S3L1_2, 119 of gameplay types; retail has 119 non-weapon items; names and order match 119/119, positions match (e.g. node 2 offset Y +14080: `(5879,2018) -> (5879,16098)`). recnos 1..119 dense in this order; modify slot = recno for these (slots 1..119).
- Class-6 weapons (127 in M2) are **unit equipment created with each unit** (`0x4F8550`), recnos 1433..3003 with gaps and slots 120.. (modify slot continues the gameplay run). Their recnos depend on how many decor items were created and freed between (free-list reuse), which Go cannot reproduce without emulating stream-in order. **Spec:** assign recnos densely `N+1..` after gameplay items; the game never compares them with the original numbering (units reference equipment by recno, so keep internal consistency) [S]. Modify slot = rank among live category-passing items in recno order (i11 §8).
- Item record `0xBE` offsets (by variance across 54 class-10 / 57 class-3 / 127 class-6 items in M2): varying `+0 recno`, `+2 modify slot`, `+6 type id` (catalogue ids go beyond item.res's 250 rows: objects such as houses/boxes use the object table of `0x4A36C0`, e.g. goldtreasurebox 289, squbox 283), `+0x4A category u16` (10/3/6), `+0x52..+0x61` position and rotation f32s, `+0x7B`, `+0x82..+0x85` state/HP, `+0xA6..+0xB5` heap pointers (stale residue, loader zeroes pointer fields). Constant non-zero: `+7 = 1`, `+0x4C = 0x1E`, `+0x4E = 1/2/1`, `+0x6C..+0x6D = 0x3F80 (1.0f)`, `+0x72 = 0x14`, `+0x7E = 1`. Full per-field semantics are in S06 section 3.1; treat unlisted bytes as 0 until an item-factory decode (`0x49EA90`) is done [H].
### 4.2 Facilities (section 9) [C for source/order, S for class ids]
Created by the `.pla` loader `0x559FF0` (per node, after `.uni`) from `CreateFacility` blocks (`FACILITY_CLASS`, `PLACE_NAME`, `FACILITY_NAME`, `X,Y,Z,HD,WIDTH,LENGTH,HEIGHT`, `ENTRANCE_END`); recnos in node order then file order. M2: 52 (S3L1_1) + 6 (S3L1_2) = 58 = retail 58 slots; class ids: `BARRACK -> 1` (56), `SHOP -> 2` (2); record `+0 class`, `+2 i16 recno`, `+4 char name` ("Additional Spawn 9" = `FACILITY_NAME`), position f32 at `+0x1F..`-style corner triples (x,y at `+0x24..`, rotation `+0x2C`, derived from X/Y/HD/WIDTH/LENGTH). `RECRUIT` (10 blocks) and `WORKSHOP` (13) appear in other missions; their class ids and derived writers are **open [?]** (`DefaultFacilityWriters` has only 1 and 2) and block synthesis for those missions until decoded from `0x559FF0`/`0x480xxx`.
Places (section 8) come from the same `.pla` (`CreatePlace`) in file order.

## 5. i11 partials
- Calendar `+0x48` = `0x57FEF0(year, month, day)` = day-of-year (29 Apr = 119 = `0x77`) [C]. `+0x1C/+0x20` = set_game_start_date min/max minutes (§1.2).
- Autosave timing: the M2 file is a first-frame snapshot (light records zero, banner stale) confirming i11 §0.3.
- Still open: `B+0..4` roles, section-5 `0x0A`, trigger `+0x1D`, section 17 on load (`_des` rerun is not guarded by stage in the loader: if scripts' `_des` is unguarded, load duplicates nothing only because `0x6F9720`/clear runs first [S]), RNG seed, `RECRUIT/WORKSHOP` class ids, node-unload trigger handling, item factory field defaults.

## 6. Go changes summary
1. `lightView`: words from `.day` (prob, pct/100, roll with Go RNG over `[calStart, calEnd)=[0,1440)`), weather records zero for autosave else defaults-only.
2. Section 17: objective list replay with the exact array semantics of §2; zero banner state at fresh start.
3. Section 19: streamed-node-only `.stg` triggers incl. 0x100 (id = item modify slot), runtime gate posts with `+0x26/+0x2A = clock+delay`.
4. Entities: items from `CreateObject` of gameplay types (node origin added), facilities and places from `.pla`, equipment items dense after them; facilities RECRUIT/WORKSHOP blocked on class ids.
