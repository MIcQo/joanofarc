# i8: mission population, cut-scene state 7, modal timings, 3 unregistered built-ins

Sources: `~/ghidra-dump/joan` via `dq.py` (no live Ghidra: no local project exists, so the disassembly-only points are marked [S]/[H]). Builds on g1, i3, i6; conflicts with earlier reports are listed in section 5. Built-in ids are decimal in the Go table and equal the `case` labels of `0x649920`.

Clocks used below (FACTS 65/78/79): `DAT_A500BA` game clock (frozen by pause), `DAT_A500BE` scaled step, `DAT_A500B6` real dt, `DAT_A500B2` real clock.

---------------------------------------------------------------------------

## Q1. How a mission's unit population is built

### 1.1 Load sequence (new game, kind 0) [C]

1. Menu `0x70ACB0` sets `DAT_A58F95 = 0` and calls `0x41CC80(step, 1, 0)` (before any world exists):
   - parses the step's main script `SCRIPT\SCENARIO\<step+0x82>.SCE` into `step+0x186` (step stride `0x1B2`, `DAT_A58FB7`);
   - parses the step's description script `<step+0xC3>.SCE` (`DescriptionFileName`, e.g. `S1L1_des`), runs it once (`vtbl+0xC(0)`) and frees it. It only holds end-condition, time-limit and name calls (grep of all `S*_des.sce`: `set_end_condition_*`, `add_end_condition`, `set_game_time_limit`, `set_scenario_name/description`, `get_scenario_stage`), no unit calls, so its order relative to units is irrelevant.
2. Loader state machine `0x75F180` (obj `0xA58F90`), kind `+0x8F == 0` and state 5, calls `0x41C810`. The order inside it:
   1. `0x6CA170` (cut-scene object reset), `0x6F5E90`.
   2. `0x44E8C0(1, step, step, 0)`: world header, reads `MAP\<world>.WOR` header and the `.TER` territories (`0x547590`, `CreateTerritory`).
   3. `0x561350(stage)` -> `0x49AE00` -> `0x442D30`: nav `.PFD` (`0x670980`), then the `.WOR` body `0x54A6C0`: for each `CreateNode` -> `0x47AD40` -> `0x439FF0(name, bounds, ox, oy)`. Per node `0x439FF0` loads, in this order, the three entries of the zone bank `MAP\<dir>\<zone>.res`: `<node>_STG` (`0x44E5F0`, scene objects/triggers), `<node>_UNI` (`0x558890`: the `CreateUnit` loop, the map-object units), `<node>_PLA` (`0x559FF0`, places/facilities).
   4. `0x5615C0`, `0x42DE70` (camera and controller init).
   5. Script first pass: `if (0x4CA290() != 0)` { `0x4728F0`, `0x472C40`; script `vtbl+0x24()`, `0x63ED40`, **`vtbl+0xC(...)` = run(0) of the main script**, i.e. `init{}` runs now, after all map units and places exist }. Then camera clip `0x547630`, `0x5639F0(DAT_A47C36)` (hero camera), `0x429860(0)`, `DAT_A58F96 = 1`. `0x4CA290` returns the campaign/carry-over record (fields `+0x28/+0x2C/+0x38/+0x3C/+0x40`); its `this` was not recovered from the decompile [H: non-null in normal play; the first pass is gated on it].
3. From then on `0x471620` runs the script each tick (g1).

Kind 1 (load save) uses `0x41EA60` (section 6 saves, scripts re-parsed, `init{}` re-runs, unit table restored from the `.SAV`, no `.UNI` pass). Kind 2 (next mission) sets `DAT_A58F95 = 1` (`0x720CA0`, line 89) after `0x4C8810` stored the hero and retinue in the carry-over table.

### 1.2 The map-object loader: `0x558890` / `0x558A60` [C]

`0x558890` loops tokens until no more `CreateUnit` (stricmp, `0x7C07B0` is case-insensitive, see 5.2) and calls `0x558A60` per block, **in file order**. Per block `0x558A60` does, in order (keys are consumed positionally; the Go parser keys by name, equal on shipped files):

| step | call | field |
|---|---|---|
| `scene_name` | skipped | |
| `UnitName` | `0x589F10(buf,0x40)` | -> unit `+0x3D` (64 B) |
| `UnitShortName` (optional token) | | -> unit `+0x7F` if non-empty |
| `UnitFile` (+`Path`) | `0x5270B0(code)` = type id; **`0x51DFC0(typeId)` creates the unit** (allocates a `0x4B4` record, slot index from `0x5857A0`, `0x4F8550(typeId)` allocates the equipment object); `0x41B3C0(recno)` | `+0x3B` type id |
| | `0x5089E0(type+0x149)` (type default), **`unit+0x102 = 1`** (every spawned unit; the hero later gets 0) | |
| `0x4FED00(sector)` | region ref (FACTS: `+0x335`) | |
| `X`,`Y`,`Z` | `atof`; `x += sector.ox`, `y += sector.oy` (ints at sector `+0x44/+0x48`), Z raw; `0x4FEDF0(x,y,z)` | pos `+0x0E/+0x12/+0x16` |
| `HD` | token compared to `"HD"` (`DAT_9D4234`): factor `0.017453292` (double `0x3F91DF46A2529D39`) else 1.0; `0x4FF870(HD*f)` | heading rad `+0x1A`; raw degrees `0x50ABD0(HD)` -> `+0x1E` |
| `WIDTH`,`LENGTH`,`HEIGHT` | read and discarded | |
| `Kingdom` | `0x4B91A0(name)` = nation index (1-based, stricmp over `0x4E`-byte names); `0x4B67E0(idx)` = highest nation-array slot whose record `+2 == idx` and valid; `0x509250(slot)` | unit `+2` = nation slot (also updates the nation's unit count `+0x10`) |
| `Group` | `atoi` | unit `+0x31` (short) team/group id |
| optional keys until `}` | `Task` (`0x4E4610(name)` task id; "none" gives 0), `Range` (`atoi`), `Treasure` (`0x463ED0` item by code, else `0x4A36C0` by name), `TreasureLevel` (-1 = item default `rec+0x36`), `UnitLevel` (`atoi`, default 1) | |
| finish | if task!=0: `0x4E4520(task,1,range,...)` (`0x4E4520(8,1,range,0,0,0)` for task 8) + `0x527FB0`; treasure -> `+0x1C5` item id (short), `+0x1C7` level; `0x523190(level)`; if `unit+0x104 < 4`: `0x4A95A0` (level stats); `0x523320` -> `0x4FE510`, `0x523700` -> `0x4FE5D0` (HP/EP init, order not decoded) | |

Team post-pass at the end of `0x558890` (over the sector's unit list head `this+0x8C`, link `unit+0x33D`) [S]: pass 1: every unit with `+0x104 > 2` and `+0x31 != 0` calls `0x447600`; pass 2: every unit with `+0x104 < 3` and `+0x31 != 0` scans the list and, for each unit passing `0x44A660` with the same `+0x31`, calls `0x438F80(recno)`. (Group-leader / member formation; Go's `gscript.SeedUnitTeam(tier, group)` is the counterpart. Verify that Go scopes `Group` per stage and handles `tier` in the same order. Which of the two roles `+0x104 > 2` is was not decoded [H].)

Per-unit fields therefore: recno (slot index), type id `+0x3B`, nation `+2`, position, heading rad `+0x1A` / deg `+0x1E`, group `+0x31`, names `+0x3D/+0x7F`, treasure `+0x1C5/+0x1C7`, level, task. There is no hero flag and no AI id in the `.uni`: the AI is chosen from the type (`0x5089E0(type+0x149)`), tasks from `Task`.

### 1.3 Script-created units [C]

`add_unit` (id 85, `0x655150`): `0x5270B0(code)` -> `0x51DFC0(typeId)` (same creator as above) -> `0x4B91A0(nation)` -> `0x4B67E0` -> `0x509250` (nation) -> `unit+0x102 = 1`; returns the new recno (no pos; the script sets it).

`load_unit` (id 86, `0x655200`): returns **0 immediately when `DAT_A58F95 == 0`** (new game; mission 1) and when `0x4CA290()==0`. Otherwise allocates a unit (slot taken), looks the code up in the carry-over table (`0x4C91C0`: table `+0x20` count, `+0x24` array stride `0x77`, stricmp on the name; entry `+0x21` = saved hero data, `+0x25` = follower count, `+0x23+4i` = follower data) and `0x4C96F0` copies type, names `+0x3D/+0xC1`, `+0x104/+0x108/+0x10A`, `+0x31`, blobs `+0x11C` (0x53 B), `+0x16F` (0x38 B), `+0x1AA`, `+0x1C1`, `+0x3C5`; then **creates one new unit per saved follower** (`0x438F80(hero)` joins them to the hero's team). On a miss it frees the slot (`0x51E1F0`), which goes to the array's free list, and the next allocation pops it, so recnos stay dense. `0x51DFC0` itself also restores from the table whenever `DAT_A58F95 != 0` (applies to map-placed units of a saved code, too) [S].

> Correction 2026-12-13 (i56 Q3b, [C]): the blob at `+0x16F` copied by `0x4C96F0` is 0x3B bytes (14 dwords + short + byte; 0x16F + 0x3B = 0x1AA, the next field), not 0x38.

`set_main_character(unit, slot)` (id 157, `0x658F70`): slot 1: `unit+0x102 = 0`, **`DAT_A47C36 = recno`**, `0x42F9C0(recno)` (controller), `DAT_A57FAE = unit+2` (player nation slot), `0x70FB70(recno)` (UI), camera slot 0 pose reset to the unit heading (`+0x1A`); slot 2: `DAT_A5B9EC = recno`. Returns 1. The player slot/hero is simply whatever recno the script passes; nothing else assigns it.

### 1.4 Recno assignment [C]

`0x5857A0` (dynamic array add): if the free-list count (`+0x25`) > 0 pop the last freed slot, else `count+1`; unit `+0` = slot. A fresh array gives recnos 1..N in creation order. For S1L1: `S1L1.uni` has 71 `CreateUnit` blocks -> recnos 1..71 in file order (single node `S1L1`); then `init{}`: `load_unit` x2 -> 0 (mission 1), `add_unit JOAN_OF_ARC` -> **72**, `add_unit JEAN_DE_METZ` -> **73**; `set_main_character(72, 1)`. (Matches the Mission 2 autosave layout recorded in `population.go`: S3L1_1's 46 units in slots 1-46, S3L1_2's 88 in 47-134, then Joan.) Nations: records created before the world (`0x4B31C0`/`0x4CCF40` at `0x41CC80`), so `Kingdom` resolves at load.

`S1L1.sce` `init{}` is guarded by `get_scenario_stage == 0` (fresh game); the rest of the first pass runs the tactic/finish scripts and sets stage 1; tick 2 sets stage 2 and `exit`s.

### 1.5 Why script-only gives 2 units vs 71 [C, Go side]

`unitsHost.SeedMission(w)` (`internal/engine/units_host.go:77`, which calls `w.Populate` = the `.UNI` pass) is referenced only by `units_host_test.go:33`. Both script entry points build a fresh `newUnitsHost` and go straight to `newMissionScript` (`stage_preview.go:86-90`, `script_playthrough.go:123-130`), so the 71 map objects are never created and `add_unit` hands out recnos 1 and 2. The default no-script path (`mission_preview.go:201`) calls `Populate` but runs no script.

### Go spec (merge 1:1)

Order inside one mission start, for both the preview/play path and the playthrough harness:
1. `newUnitsHost` (nations seeded, like `0x4B31C0`).
2. Parse main script; run the description script once with the same `Config` (already done in `newMissionScript`, matches `0x41CC80`).
3. **`host.SeedMission(w)` before the first `Driver` tick** (units in `.WOR` node order then `.UNI` file order = recno 1..N; places `.PLA`). Apply in `SeedMission` the missing per-unit steps: `unit+0x102 = 1`; `Group` -> `+0x31`; `Kingdom` stricmp -> nation slot; treasure `+0x1C5/+0x1C7`; `Task`/`Range` as an initial task order; `UnitLevel` default 1; `HD` -> degrees and radians.
4. `m.tick(0)` = first pass: `init{}` (guard `get_scenario_stage==0`) `add_unit` continues numbering at N+1 (72/73 in S1L1); `LoadUnit` returns 0 while the carry-over flag (`DAT_A58F95`) is false; when true, restore from the carry-over table plus followers, else 0 with no slot consumed.
5. `set_main_character` slot 1 must clear `+0x102`, set the main recno (Go field `main`, `DAT_A47C36`), nation (`DAT_A57FAE`), camera slot 0 heading; slot 2 -> `DAT_A5B9EC`. (The Go comment names `DAT_00A5B9E8`; the decompile shows `A47C36` for slot 1 and `A5B9EC` for slot 2.)
6. `-actor CODE` selection (`selectHero`) should pick the unit returned by the script's `set_main_character`, not re-create one. `scenario.main` is excluded from the drawn-map-actor loop (`mission_preview.go:193`); after merging, the 71 map units go through `newActor` normally.
7. Test: S1L1 script+map => 73 live units, hero recno 72, Jean 73, `search_unit_by_code("JOAN_OF_ARC") == 72`.

---------------------------------------------------------------------------

## Q2. Cut-scene "black screen" state 7

**ANSWER [C].** The cut-scene object (`DAT_`-global, ctor reset `0x6CA170`) has: `+4` active byte, `+5` start-wipe flag, `+6` end-wipe flag, `+0xB` float alpha (0..255), `+0xF` state, `+0x13` camera-move flag, `+0x34` short wipe offset, `+0x36` timestamp, `+0x3A` texture ("cut_scene_texture", a screen capture), `+0x3E` toggle, `+0x3F` direction flag (1 = closing, 0 = opening). States: 0 idle, 1 camera track playing, 2 cut-scene on (no animation), 3/4 end/change-camera variants, 6 wipe A, **7 black hold**, 8 wipe B.

Who sets it (only `0x6CA660`, the per-frame update called from `0x4E5FC0`):
- Entering the wipe: `start_cut_scene` (296, `0x65AEF0` -> `0x6CB9E0`) and `start_cut_scene_2` (297, `0x65AE60` -> `0x6CAD50`) with last argument 1 set `+5=1`, state 6, `+0x34 = DAT_A4885C` (screen width 1024), `+0x3F=1`. `end_cut_scene` / `end_cut_scene_2` (298/299, `0x65AFF0` -> `0x6CC6A0(now, -128.0, camFlag, wipeFlag)`) with wipe flag 1 set `+6=1`, state 8, `+0x34 = -texWidth(+0x3C)`, `+0x3F=0`, `+0x3E=1`. `0x6CDFA0` (UI abort) sets 6 then 0.
- Transitions in `0x6CA660`:
  - state 6, `+0x3F` set (closing): `+0x34 -= (tex+0x3C + W) * dt / 1500` (unsigned 32-bit product, `dt = DAT_A500BE`, divisor `0x5DC`); when `-(tex+0x3C) >= +0x34` -> **state 7**, `+0x36 = DAT_A500BA`, alpha `+0xB = 255.0` (`0x437F0000`). With `+0x3F` clear it counts up toward `W` and then ends (state 0, or 1 when `+0x13`), clearing `+4` and calling `0x49B5E0(0)`, `0x4725F0(0)`.
  - state 7: waits `(DAT_A500BA - +0x36) > 0x2ED` (749, so at least 750 ms); then `+0x3F==0` -> state 6, `+0x34=0xFFFF`, camera slot restored (`0x429860(+0x30)`); `+0x3F==1` -> state 8, `+0x34 = W`; toggles `+0x3E`.
  - state 8: opening wipe, then 2 (or 1 when `+0x13`), `+0x3F=0`, texture freed (`0x60A550`); with `+0x3F==0` it counts up to `W` and then goes to 7 (alpha 0).
  - other states (no wipe: the plain fade): alpha `+0xB += dt*(+7 float)/1000` with `+7 = +128.0` for start and `-128.0` for end (`0x43000000` / `0xC3000000`); `dt` replaced by 30.0 when `DAT_A500BE >= 1000`; clamp [0,255]; at 255 and `0x428AA0()==0` (no camera-track playing) -> state 2; at 0 with `0x428AA0()==0` -> the cut scene ends (`+4=0`, state 0, camera slot restored). 255/128 = 1992 ms for a fade.
- Esc (`DAT_A51D5E == 0x1B`) in the modal chain `0x52F930` -> `0x6CA5C0` skips: ignored while `(+5==1 || +6==1) && state != 2`, otherwise `0x6CC6A0(now, -128.0, 0, +6)`.

What ends it: the state machine above (state 7 lasts >= 750 ms, then the wipe reverses). Scripts use `WAIT{ FUNC("is_cut_scene_status_black_screen") }` (id 303, `0x65B0E0`): true when `(+4 == 0) || state == 7`, i.e. immediately when no cut scene is active. Typical S7L1 use: `end_cut_scene_2(0,1)` then `WAIT{ black_screen }` then `del_unit`/`change_camera_in_cut_scene` hidden behind the black frame, then `WAIT{ is_cut_scene_finished }`.

Effect on other predicates (all [C]):
- `is_cut_scene_finished` (390, `0x65F600(0)`): true when `!ctl+0x744 && !obj+4` or the skip flag.
- `start_cut_scene*` / `change_camera_in_cut_scene` WAIT (`0x65AF50`): true when state is 0 or 2 (a wipe start therefore blocks through 6, 7, 8 until 2, about 1.5 + 0.75 + 1.5 s at 1024 px, depending on dt) or skip.
- `give_order` WAIT (`0x661CA0`): the force-complete shortcut applies in states 0, 6, 7, 8 while `DAT_A5D3BF == 0`.
- **End conditions**: `0x471620` fires the "win/lose after delay" block (flag `+0x308`, delay `+0x738` = `set_delay_before_win` ms from timestamp `+0x73C`) only when `0x4301C0() == 0`, i.e. `ctl+0x744` (cut-scene control byte) is clear. A cut scene therefore postpones the end sequence; the byte is set by `0x4725F0(1)`/`0x49B5E0(1)` at cut-scene start and cleared at the end of state 6/0.
- `DAT_A5D3C0` / `DAT_A5D3BF`: reads only (`0x65AF50`, `0x65F600`, `0x660E60`, `0x661CA0`, `0x52F96C`...), no writer found by xref: the skip flags are effectively always 0 in the shipped game [C xrefs, U whether a pointer write exists].

**CONFIDENCE:** C for the state numbers, `0x2ED`, `/1500`, 128/s, predicate wiring. [S] for what `+0x3C` is (texture width assumed; `W = 1024`, `DAT_A4885C`, FACTS g8).

**Go spec.** Add a `CutScene` host object with `Active`, `State`, `Alpha`, `WipeOffset`, `StateStart` and per tick `Step(dtScaled int)`:
```
wipe step = uint32((texW + 1024) * dt) / 1500   // dt = scaled ms, integer, truncating
state 6/8 with Closing: offset -= step ; state 6/8 not Closing: offset += step
6, Closing: when offset <= -texW: state=7, alpha=255, t7=clock
7: when clock - t7 > 749: Closing? state=8, offset=1024 : state=6, offset=-1 ; toggle
8, Closing: when offset <= -texW: state = camMove?1:2, Closing=false
plain fade: dt' = dt>=1000 ? 30 : dt ; alpha += dt'*rate/1000 (rate +128 start, -128 end), clamp 0..255
```
(`texW` = 1024 or the capture width; use 1024 until measured.) `is_cut_scene_status_black_screen` = `!Active || State==7`; `start_cut_scene*` WAIT = `State in {0,2}`; add the `ctl+0x744` gate to the end-condition timer. The wipe is drawn with the captured frame; a plain black quad at the same alpha/offset is acceptable. Esc skip as above. Go today never produces state 7 so S7L1 `WAIT{black_screen}` after `end_cut_scene_2(0,1)` only works if `!Active` is already true; produce state 7 on the wipe path.

---------------------------------------------------------------------------

## Q3. Dialog / cut-scene / title / letter / brief / buy waits

| wait | done when [C] | timing source |
|---|---|---|
| `add_dialog` (316) DIALOG | `0x660E60`: blocks only when `!0x63D7B0() && ctl+0x744 (cut-scene byte) && !DAT_A5D3C0`; **outside a cut scene it returns done at once**. `0x63D7B0`: true when the dialog list is empty (`0x63D210()==0`) or when every non-free entry has `+0x334 != 0` | per-dialog `+0x334`, see below |
| dialog `+0x334` | `0x63B830` (draw; runs only when `DAT_A5D38F == 2 && DAT_A5D38B == 255.0`, i.e. the panel is fully opaque): unvoiced: text progress `+0x330 += DAT_A500B6 * rate / 1000` (real dt, `rate` = float at manager `+2`, unresolved), set to 1 when `ftol(progress) >= strlen(text)` (`0x58C190` = `strlen`, `0x58C1C0`); voiced (`+0x336 == 1`): progress = full length at once and `+0x334 = (voice object +0x130 == 4)` (`0x4D1BB0`, playing finished) | typewriter rate [U], voice length = actual audio |
| `add_choice_dialog` / `get_choice` | `0x660E60` id `0x13F` -> `0x63D860`: done when the player clicked a choice (hit test `0x5940F0`, stores `+0x353`) | input |
| id `0x142` | returns constant `0x101` (nonzero) | |
| `display_title_screen` (0x149 = 329) | `0x7616F0`: `*obj == 0`. `0x761680(now=A500BA, text, hold, fadeIn, fadeOut)` stores `+1 start, +5 total, +9 fadeIn, +0xD fadeOut`; `0x761630` clears the byte when `start + total < DAT_A500BA`; alpha ramps in over `+9` ms and out over the last `+0xD` ms (`0x761340`). Script `("Relieving...", 6000, 2000, 2000)` = 6000 ms total on the game clock, no input skip (`0x7615E0` tests Enter but its result is discarded) | fixed ms (script args) |
| `pause_script` | `DAT_A6A254 < DAT_A500BA` (strict), game clock | arg |
| `show_scenario_brief` (0x181) | `0x65EEA0`: `*briefObj == 0`; `0x65EE60` sets `DAT_A52934 = 6` and opens the objective menu (`0x6F5CC0`). Closed by the player (UI button/Esc) | input, no timer |
| `start_buy_interface` (0x130) | `0x653C20` -> `*(buyUI+0x10) == 0`; opened by `0x653890` (`0x6C8D00(1)`), closed by the player | input |
| `show_letter_interface` (0x18E) | `0x65F950` -> `*(letterUI+8) == 0`; opened `0x6E0B70`/`0x6E0900`, closed by the player | input |
| `start_cut_scene*` / `change_camera_in_cut_scene` | state in {0,2} (Q2) | wipe: 1.5 s + >=0.75 s + 1.5 s; plain: instant (state 2); camera move: state 1 until the `cut_scene_play` track ends (`0x428AA0()==0`), track built from the `cut_scene_move` template |
| `start_cut_scene_camera` (0x12D) | `0x653A90` (g1/i3) | track end |

Corrections: i6's "spoken-dialog timing = result of audio call `0x58C190`" is wrong: `0x58C190` is `strlen`. Dialog timing is a typewriter reveal on the real clock (unvoiced) or the voice object's finished state (voiced). The "Go uses 1000 ms / 500 ms" cut-scene values have no counterpart: the camera move length comes from the `cut_scene_move` template track (key times not extracted here [U]); the wipe is the table above; plain fades are +-128 alpha/s.

**CONFIDENCE:** C for predicates and the strlen/typewriter structure, title args, wipe timing; U for the typewriter rate (manager `+2`), the `cut_scene_move` key times, `texW`.

**Go spec.**
- Dialog: `done = !(CutSceneActive && !allDialogsFinished)`; a dialog is finished when `ceil(chars) >= len(text)` with `chars += realDtMs * rate / 1000` (rate [U]; use the current Go rate) after the panel is opaque, or, if voiced, when the voice finished. Outside cut scenes never block. `ModalMs` auto-close for brief/buy/letter stays a harness-only fallback; real behaviour is player-closed. Keep Go's brief/buy/letter timeouts only when no UI is attached (tests, headless), and document them as non-original.
- Title: `total = arg2`, fade-in `arg3`, fade-out `arg4`, all on the game clock, done at `now > start + total`.
- Skip: Esc only, as in Q2; no Enter skip for titles.

---------------------------------------------------------------------------

## Q4. The three unregistered built-ins

Usage in shipped scripts: `is_all_attached` is active only in `S6L1_tactic.sce:3990-3991` (mission 8, `scenario_08.scr` = `S6L1`; evaluated every tick, which explains the 13.8k runtime calls; the "S9L1" label is the 8th scenario step), commented out in `S3L1_tactic.sce:2874` and `S6L1:3989`. `is_unit_parked` is used only in `S3L1_tactic.sce`. `get_item_rotation` only in `S4L1_tactic.sce` (4637, 4657, 4677).

### 4.1 `is_all_attached(unit, "M"|"F")` (id 131 = 0x83, `0x656BB0`) [C]
Return -1 if `unit` invalid (`0x428B70`). `typ = 0x42D0A0(unit+0x3B)`; `mask = 1` for arg `'M'`, `2` for `'F'`, else 0 (case-sensitive first char). If `unit+0x38C (short) == 0` or `typ+0x1AD` (slot count) < 1 -> 0. Else for `i = count-1 .. 0`: skip slots whose flag byte `(typ+0x1B9)[i] & mask == 0`; `occ = unit+0x378[i]` (int array); `occ < 1` -> return 0; `occ` not a live unit -> clear `unit+0x378[i]` and `unit+0x37C[i]`, return 0; occupant `+0x384 (900)` (its engine recno) must equal `unit`, otherwise clear both entries, return 0. After the loop return 1. (mask 0 -> 1.) Side effect: stale crew references are cleared.
Go: `IsAllAttached(unit int, kinds string) int` over the crew-slot arrays (engine `+0x378` occupants, `+0x37C` reservations, `+0x38C` flag, type slot table `+0x1AD/+0x1B9`); return -1/0/1 as above, with the cleanup. Cheap (13.8k calls); no allocation.

### 4.2 `is_unit_parked(unit)` (id 352 = 0x160, `0x65D560`) [C]
`u = unit record`; require `u+4 (short) != 0` (parking place recno) and `u+6 (short) != 0` (slot index, 1-based), place `P` valid (`0x456CA0(u+4)==0`, record `0x456C70`), `1 <= u+6 <= P+0xC2` (slot count). `slotPos = P + 0xC6 + (slot-1)*12` (3 floats), `slotDir = *(float*)(P + 0x15E + slot*4)`. `d = 0x60CC90(unitPos(u+0xE), slotPos)`; parked iff `length(d) < 10.0` (`_DAT_009CFC20 = 0x41200000`) **and** `|u+0x1A - slotDir| < 0.1` (`0x427D60` = `fabs`; `_DAT_009D7270` is the double `0x3FB999999999999A` = 0.1, read from the exe). Returns 1 or 0.
Go: `UnitParked(u)`: place/slot from the unit's parking fields (Go side `uPlace = 0x04` already exists in `builtins_units.go`), world units 10.0 (3-D vector length), radians 0.1 (no wrap normalisation in the original; an angle difference across the 0/2pi seam fails).

### 4.3 `get_item_rotation(unit, target)` (id 6, `0x653000`) [S]
`unit = 0x41B3C0(arg1)` (unit array; `S4L1` passes cannon recnos), `pos = target record + 0x56` (`0x5059B0`: `0x425D20(arg2)` + `0x56`, the item/place position pointer; S4L1 passes `abtower_recno`), result `ftol(0x505A00(pos))`, where `0x505A00` is the same relative-angle helper as `get_rotation` (i6): `heading = unit+0x1A`, unit position `0x4FEDB0` (x,y), if `(x,y) == (pos.x,pos.y)` the result is 0, otherwise `atan2(dy,dx)` expressed as a turn fraction, minus the unit heading fraction, scaled by 360 (`0x577450`), wrapped into [-180, 180] (`> 180 -> -360`, `< -180 -> +360`; constants `0x9CFA10 = 180.0`, `0x9CF9C8 = 360.0`, `0x9D3E28 = -180.0`). No validity checks in this handler (`get_rotation` has them): an invalid recno is undefined behaviour in the original. The S4L1 script feeds the value to `TURN` and compares it with `get_unit_dir` (+-5), so treat it as the degree angle to the target; the sign convention is the same unresolved one as `get_rotation` (i6 Q4.16 [U]). The exact distinction of which array `0x425D20` indexes (item vs place) and the bit-exact operand order of the turn-fraction subtraction need disassembly (no live project available) [H].
Go: implement as `GetRotation(unit, pos-of-target)` with the target resolved from the item array first (`+0x56` position); share the helper with `get_rotation`; return int truncation toward zero.

---------------------------------------------------------------------------

## 5. Conflicts with earlier reports and open points

1. i6 "spoken-dialog timing = audio call `0x58C190`": wrong (`strlen`), see Q3. i3 section 3 "DIALOG" predicate was not listed there; added above.
2. FACTS contradicts itself on `0x7C07B0`: g1 says case-sensitive `strcmp`, i2 says `stricmp`. The decompile folds case (`+0xBF`/`& 0x20`), so it is **case-insensitive** (when `DAT_A6B2B8 == 0`, the single-threaded path). Hence `Task:none`/`Kingdom:english`/`English` and the call-parser name lookup `0x661E10` (use `0x7C07B0`) are case-insensitive. The g1 line 59 "case-sensitive" is wrong.
3. Task wording "S9L1" for `is_all_attached`: it is S6L1 (mission 8).
4. `DAT_00A5B9E8` in the Go `unitsHost.main` comment vs `DAT_A47C36` (slot 1) / `DAT_A5B9EC` (slot 2) in `0x658F70`.
5. Still unresolved: typewriter rate (manager `+2`), `cut_scene_move` template key times, `texW` of `cut_scene_texture`, which array `0x425D20` indexes, the identity of `0x4CA290`'s `this`, the role split of `+0x104 > 2 / < 3` in the team post-pass, the single-argument form of `end_cut_scene` (which of camFlag/wipeFlag it fills; `end_cut_scene_2(0,1)` is the shipped S7L1 form). A live `gq.sh a:` batch on a private clone would settle the last four.
