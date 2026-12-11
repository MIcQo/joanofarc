# i33 - Executable features found only through strings (Q4.37)

Scope: the eight string clusters listed under Q4.37 that no doc or Go file described. Method: text dump (`dq.py`), raw disassembly (`dis.sh`) for x87 arguments, a raw PE scan for thunk, call and pointer references (dead-code checks), and read-only parsing of the shipped files in `Resource\`, `item\`, `script\`, `scenario\`.

Confidence tags: [C] read from code with constants resolved, [S] strongly supported, [H] inferred, [?] unknown.

Dead-code checks use this rule: a function is dead when the exe holds no `call`/`jmp` to it or to its incremental-link thunk and no 4-byte pointer to either (scan of the whole file). This is stronger than the dump's `xrefs.tsv`, which misses vtable slots.

Summary of what changed versus earlier reports:

| Item | Result |
|---|---|
| 1 THROWI | Already mapped in h2. New: `DL` is a distance limit (not a delay), `ZE` is not a launch offset, derived look-ahead values and their consumer, arrow `DL` scaled by an item effect. Go has two wrong field meanings. |
| 2 TRIGGER_* | Type ids were listed in i7. New: runtime rule per type. FADEIN, FADEOUT, FOG, GATE (stage form) and PLAY_SOUND are parsed but no shipped file uses them. |
| 3 Script nodes | `ID`, `RESET`, `SPEAKER`, `UNIT`, `OBJECT`, `GOTO`, `CHOICE` are live grammar, unused by all 353 shipped scripts. **Conflict:** `0x640690` is `GOTO.run`, not `exit`; `EXIT.run` is `0x6409D0` and returns -1. |
| 4 Debug prompt | Reachable in the release build: type `coronation` in the main menu, then `~` in game. 25 commands. |
| 5 Flock | Dead code. No caller, no pointer, no data file. |
| 6 Item keys | Offsets and consumers for 20 keys; shipped value histogram. Go loads 4 of them. |
| 7 Clip names | Full 0..0x6A table plus `EXTRA<n>`; mood table 0..0xF. |
| 8 Misc | Bribe cost formula, level-arrow timers, CRITICAL banner timeline; `0x4A9D40` dead (foreign leftover); diplomacy text statically linked to the day tick but never triggered. |

---

## 1. `0x5525B0` - `{THROWI}` projectile parameters

**ANSWER.** The 60 tags (6 families x 10) come from `Resource\GAMEPLAY.RES`, RES13 entry `THROWI`. Family mapping, tag order, record offsets and launch use are already in h2 section Q2.21 and stay valid. The new facts:

1. Parse types [C]: `TL`, `DL`, `MXD`, `MND`, `TR` use `atoi` (`0x7B15CB`); `M`, `FC`, `AV`, `GL`, `ZE` use `atof` (`0x7B2110`). `MXD`/`MND`/`TR` are converted to float when copied into the record (`0x498E90`).
2. Shipped values (the trailing comment in the file is the older value):

| family | TL | DL | M | MXD | MND | FC | TR | AV | GL | ZE |
|---|---|---|---|---|---|---|---|---|---|---|
| 0 ARW | 7000 | 3000 | 1.0 | 0 | 0 | 200 | 0 | 0 | 0 | 20 |
| 1 PROJ | 7000 | 3000 | 1.0 | 4000 | 0 | 30000 | 0 | 1800 | 0.5 | 20 |
| 2 EXPL | 7000 | 3000 | 1.0 | 4000 | 0 | 30000 | 150 | 1800 | 0.5 | 20 |
| 3 STM | 8000 | 4000 | 1.0 | 200 | 20 | 15000 | 100 | 750 | 3 | 20 |
| 4 STC | 20000 | 20000 | 1.0 | 20000 | 500 | 30000 | 100 | 2150 | 1 | 20 |
| 5 CAN | 8000 | 4000 | 1.0 | 4000 | 500 | 120000 | 150 | 3000 | 1 | 20 |

3. `TL` and `DL` consumer [C]: the per-frame projectile sweep `0x4913C0`. For every live record with a launch stamp (`rec+0x14 != 0`): remove (`0x4EA9C0`) when the body is gone, when `rec+0x24 != 0`, or when `length(pos_now with z forced to 0 - launchPos(rec+0x18..+0x20)) > DL`. Inside the limit: remove when `rec+0x26 == 0` and either the body hit flag `body+0x298 != 0` or `launchStamp + TL < gameClock`; otherwise run the normal step `0x4FCC00`. So **`DL` is a travel-distance limit in world units and `TL` a lifetime in ms.** The file's own legend says the same ("DL = DISTANCE LIMIT").
4. Arrow range scaling [C]: for family 0 only, `0x507FC0` rewrites `rec.DL = itemEffect(0x10, shooter) * DL / 100` (integer), where `0x497E10(0x10, unit)` sums the bow's effect value of kind `0x10` (`AdditionalEffectType`, combined as `c += (c + 100) * v / 100` from a start of 0). A bow without effect `0x10` gives 0, so the arrow is removed on the first sweep outside distance 0 [S: the name of effect `0x10` and the shipped bow values were not read; settle by listing `AdditionalEffectType` in the bow `.pro` files].
5. `ZE` [C]: stored in its own global and used **only** inside the loader for two derived values per family: `v = sqrt(2 * GL * 9.81 * ZE / 46.1)` (m/s) and `T = ftol((sqrt(2*GL*9.81*ZE/46.1 + v*v) + v) / GL / 9.81 * 1000.0)` (ms, truncating; disassembly `0x5527A4..0x55283C`). With `GL == 0`: `v = 0`, `T = TL`. Shipped: ARW `v 0, T 7000`; PROJ and EXPL `v 2.063, T 1015`; STM `v 5.053, T 414`; STC and CAN `v 2.918, T 717`.
6. Consumer of `v`, `T` [C/S]: only the projectile object test `0x693750` (called from the projectile body step `0x6A8060`). It casts a cached look-ahead ray from the current point to `P + T * (vel - (0,0,v)) * 46.1 * 0.001` (double `0.001` at `0x9D9538`), tests scene objects on it, stores the predicted hit time and object in `rec+0x5E`/`rec+0x62`, and reports the hit when the clock reaches it. Family 3 (STM) has no case in that switch, so its derived pair is never read.
7. Other consumers [C]: `M` also read directly in `0x507FC0` (body mass on creation); `GL` read in `0x6A8060` (gravity scale); `TR` passed as the event value in `0x514C40`; `MXD`, `MND`, `AV`, `GL`, `M` passed to the solver in `0x5133E0`; `0x4945C0` is the stale duplicate noted in h2.

**CONFIDENCE.** [C] for types, values, `DL`/`TL` rule, derived formulas and the reader list (every global written by `0x5525B0` was cross-referenced). [S] for the meaning of the look-ahead ray and for arrow effect `0x10`.

**EVIDENCE.** `0x5525B0` (tags, `atoi`/`atof`), disassembly `0x552776..0x552842` (constants `0x9CF794` 2.0, `0x9D402C` 9.81, `0x9CF784` 1.0, `0x9CF780` 46.1, `0x9CF778` 1000.0), `0x498E90`, `0x4913C0` lines 43-46, `0x507FC0` line 39 with call site `0x50808B..0x5080A8`, `0x693750` lines 74-118.

**Go spec.**
- `internal/resources/gameplay.go` `ProjectileParams`: the comments are wrong. `DL` is "max travel distance (world units, planar)", not "removal delay (ms)"; `ZE` is "look-ahead height for the object test", not "launch Z offset"; `MXD`, `MND`, `TR` should be parsed with `cAtoi` then converted (the loader currently uses `cAtof32` for `TR`; same result for the shipped integers).
- `internal/physics/projectile.go` `LaunchPoint` adds `ZE` to the shooter position. The original never does this (spawn point = weapon socket, h2). Remove the offset or keep it behind the documented deviation.
- Add removal: `if hypot(pos.xy - launch.xy, launch.z) > DL || (age > TL) { remove }` in the per-frame sweep, checked before the step. For arrows `DL = effect0x10 * 3000 / 100`.
- Optional: `lookAheadMs[f]` = 7000, 1015, 1015, (unused), 717, 717 and `sink[f]` = 0, 2.063, 2.063, -, 2.918, 2.918.

---

## 2. `0x494DC0` - `TRIGGER_*` type names

**ANSWER.** `0x494DC0(name)` maps a name (case-insensitive compare `0x7C07B0`) to a bit; unknown names give 0:

| name | bit | name | bit |
|---|---|---|---|
| TRIGGER_ATTACK | 0x1 | TRIGGER_PLAY_ANIMATION | 0x100 |
| TRIGGER_ARROW_ATTACK | 0x2 | TRIGGER_INTERACT | 0x200 |
| TRIGGER_FADEOUT | 0x4 | TRIGGER_DOWN_ATTACK | 0x400 |
| TRIGGER_FADEIN | 0x8 | TRIGGER_PLAY_SOUND | 0x800 |
| TRIGGER_THROW | 0x10 | TRIGGER_PLAY_AMB_SOUND | 0x1000 |
| TRIGGER_GATE | 0x20 | TRIGGER_EXPLOSIVE_ARROW_ATTACK | 0x2000 |
| TRIGGER_STONE_ATTACK | 0x40 | TRIGGER_EXPLOSIVE_KEG_ATTACK | 0x4000 |
| TRIGGER_FOG | 0x80 | | |

It has three users:

1. **Unit type masks** (`unit.res`, `0x525080`, own copy of the names, list ended by `TRIGGER_END`): builds the type's accept mask `+0x11C` (already in FACTS).
2. **Stage item instances** (`0x4F3DF0`, key `TriggerType` inside an item block of the stage file): stores the bit in `item+0x7E`. Constructors of interactable classes preset `0x200` (`0x489FB0`, `0x48C360`, `0x49EA90`). Key `TriggerItemName` (class `0xD` only) names the item to drive.
3. **Stage `CreateTrigger` blocks** (`0x450EA0`, from `0x44E5F0`). Line layout: type name, x, y (both get the sector origin added), z, radius, then per type: FADEOUT/FADEIN one name; GATE/FOG one integer; PLAY_ANIMATION an item name; PLAY_SOUND/PLAY_AMB_SOUND a sound name. Each posts one persistent record through `0x4EEF00` (record layout: h6 section 3.7b, 0x43 bytes).

Runtime rule per record, from the trigger-system tick `0x4EF090` [C]:

| type | rule |
|---|---|
| 0x4 FADEOUT | when the main character is within `radius` (`rec+0x1F`) of the point (`rec+0x13..`): `0x5F0340(obj = rec+0x3F, 0)`, i.e. object byte `+0xDF = 0` |
| 0x8 FADEIN | same test, `+0xDF = 1`. The object is looked up by name in the stage's list (`0x54E6A0`); `+0xDF` is tested by the sector renderer `0x5EE1D0` through `0x5F0370` ("enabled and has data"). So the pair switches a named scene sector on and off [S for "scene sector"]. |
| 0x80 FOG | same test, `_DAT_00A48CDC = (float)(i16 rec+0x24)`, the same global the script built-in `0x659890` writes (a fog distance override [S]; its reader is reached through a struct pointer and was not located) |
| other, `arg(rec+4) == 2` (items) | after `rec+0x26 <= clock`: with a target id, call that item's handler (vtable `+0x48`); with id < 1, call the handler of every item whose position is inside the radius (`0x41C5E0`) |
| other, `arg == 1` (units) | with a target id: the unit must accept the bit (`type+0x11C & bit`), then `0x75D540`. Without: every unit except the source (when `rec+0x0A == 1`) that accepts the bit and lies inside the radius (sphere, or a box test in the target's local frame for 0x2000/0x4000/0x40 against structures `type+0x1C3 == 2`) |
| `arg == 4` (sound) | `0x4C0680` positional audio (0x800, 0x1000; see i17) |

Extra gates in the unit and item branches [C]: bits 0x1 and 0x400 with `rec+0x0A == 1` need the source unit alive and `0x510F80` true, and a mounted attacker (action 0x49) must be at least 0x50 ms into its clip unless `rec+0x10 != 0`; bit 0x10 (THROW) with `rec+0x0A == 1` needs the source in action 0x3A.

Who posts what [C]: 0x1/0x2 melee and arrow hits (`0x501190`, `0x514C40`); 0x10 throw (`0x501190` lines 965/990, target `unit+0x2D7`); 0x20 gate open/close (`0x43B2D0`, `0x4A71F0`, RTS click `0x44A430`, script `0x65C530`); 0x40 stones and cannon (`0x514C40`); 0x200 interact (`0x501190`, `0x452720`, `0x43BD40`, `0x43BC50`, `0x44A430`); 0x400 down attack (`0x501190`); 0x2000/0x4000 explosives (`0x514C40`, `0x48FA50`).

Shipped data (grep over the whole game folder): `TRIGGER_FADEIN`, `TRIGGER_FADEOUT`, `TRIGGER_FOG`, `TRIGGER_GATE` and `TRIGGER_PLAY_SOUND` appear **only inside the two executables**. Data files use ATTACK, ARROW_ATTACK, DOWN_ATTACK, STONE_ATTACK, EXPLOSIVE_ARROW_ATTACK, EXPLOSIVE_KEG_ATTACK, THROW, INTERACT (all `unit.res` masks), PLAY_ANIMATION (230) and PLAY_AMB_SOUND (44).

**CONFIDENCE.** [C] for the table, parse layout, the three callers and the tick branches. [S] for the FADE target being a scene sector and for the fog global's meaning.

**EVIDENCE.** `0x494DC0`; `0x450EA0` lines 30-130; `0x4F3DF0` lines 303-322; `0x4EF090` lines 86-350 with call sites `0x4EF1AC` (`push 0`) and `0x4EF275` (`push 1`); `0x5F0340`, `0x5F0370`, `0x54E6A0`; `0x48CAF0` (item handler checks `item+0x7E` for 0x200).

**Go spec.** Nothing shipped needs FADE/FOG/stage GATE; do not implement them. Keep the bit table as constants. For parity of the live types the Go trigger tick should apply the accept-mask test (`type+0x11C & bit`) and the THROW gate (source in action 0x3A).

---

## 3. Script grammar nodes `ID`, `INIT`, `RESET`, `SPEAKER`, `UNIT`, `OBJECT`, `GOTO`, `EXIT`, `CHOICE`

**ANSWER.** These are statement nodes of the one script language (the mission VM of g1), not a second dialog format. Keyword table at `0xA21528` (stride 8, `{char* text, int token}`, upper case, the lexer folds case):

`{` 4, `}` 5, `=` 6, `,` 7, `:` 8, newline 9, EVENTSYSTEM 10, ID 11, INIT 12, RESET 13, WAIT 14, CHOICE 15, IF 16, ELSE 17, SPEAKER 18, UNIT 19, OBJECT 20, GOTO 21, EXIT 22, FUNC 23, DIALOG 24, CAMERA 25, ACTION 26, XYZ 27, SCRIPT 28, INT 29, FLOAT 30, STRING 31, VECTOR 32.

Statement dispatch `0x6488D0(token)` -> node factory `0x640DB0(kind)`; vtable slot 3 (`+0xC`) is `run`, slot 4 (`+0x10`) is `parse`:

| token | kind | vtable | parse | run | grammar and behaviour |
|---|---|---|---|---|---|
| ID | 2 | 0x9DAD34 | 0x63F8A0 | 0x63F790 | `ID <int> { stmts }`. Stores the id at `+0x21` and registers the block in the root's id list (`root+0x1C`, created on first use). Runs as a plain block (g1). |
| INIT | 3 | 0x9DAD70 | 0x63FCA0 | 0x63FB80 | `INIT { stmts }`, run-once block (flag `+0x70`), g1. |
| RESET | 4 | 0x9DADAC | 0x63FF00 | 0x63FDE0 | `RESET { stmts }`. The run body is byte-for-byte the same shape as INIT: a second run-once block with its own flag. No code that clears the flag was found [S]. |
| WAIT | 8 | 0x9DAE9C | 0x6404E0 | 0x640370 | g1. |
| CHOICE | 0xB | 0x9DAC7C | 0x640BD0 | 0x640BB0 | `CHOICE { "s" [, "s"]... }`: string tokens appended to a list at `+0x14` (list capacity argument 0x191). `run` returns 1 and does nothing. |
| SPEAKER | 5 | 0x9DADE8 | 0x640060 | 0x640040 | `SPEAKER : "name"`: interned string at `+0x14`. `run` returns 1, no effect. |
| UNIT | 6 | 0x9DAE24 | 0x640170 | 0x640150 | `UNIT : "name"`, same. |
| OBJECT | 7 | 0x9DAE60 | 0x640280 | 0x640260 | `OBJECT : "name"`, same. |
| GOTO | 9 | 0x9DAED8 | 0x6408F0 | **0x640690** | `GOTO : <int>`. Walks to the root (`+4` chain), resets its cursor, scans the root's children for a block whose id (`0x642540`) equals the operand. Found: resets every ancestor that is mid-way, positions the root (and the enclosing containers of the target) on that block, returns **2**. Not found: returns **-2**. |
| EXIT | 10 | 0x9DAF14 | 0x6409F0 | **0x6409D0** | `EXIT`. `run` is a 24-byte stub that returns **-1**. |

**Conflict with g1 and i3.** Both label `0x640690` as `exit` and code 2 as "exit". The vtables show `0x640690` belongs to kind 9 (parse message "Expecting Goto!", token 0x15), and kind 10 (parse "Expecting Exit!", token 0x16) runs `0x6409D0`, which returns -1. So: **-1 is what `exit` returns; 2 is the "goto taken" code.** I trust the vtable reading (resolved thunk targets of ten vtables, consistent slot layout across all of them). The practical effect is close to what Go does: -1 makes every container on the way up reset its cursor and return -1 (g1 lists this for root, block, run-once, if and else lists), the root returns -1 (ignored by `0x471620`), and an include node turns it into 1 (i3). A run-once block that is left by `exit` does not set its done flag, with either code.

**Shipped use** (353 files under `script\` and `scenario\`, comments excluded): `exit` 40 times, `INIT` 35; `ID`, `RESET`, `GOTO`, `SPEAKER`, `UNIT`, `OBJECT`, `CHOICE`, `EVENTSYSTEM`: **0**. `ID 999 {` survives only inside comments (for example `S2L1_cut_scene_1.sce`).

**CONFIDENCE.** [C] for the token table, grammar, and run bodies. [S] for "RESET flag is never cleared" and for the equivalence of the exit paths in nested `WAIT` (not re-read).

**EVIDENCE.** Table bytes at `0xA21528..0xA21628`; `0x6488D0`; vtables `0x9DAD34..0x9DAF14`, `0x9DAC7C` (slots resolved through the thunk table); decompiles of the parse and run functions named above.

**Go spec.** `internal/format/script/parser.go` handles `init`, `WAIT`, `exit`, `if`, `SCRIPT`, calls and assignments; the seven unused keywords fall through to the assignment path and raise "Variable not found". That is acceptable because no shipped script uses them; if they are added: `ID n {}` = block with id, `RESET {}` = run-once block, `SPEAKER/UNIT/OBJECT : "s"` and `CHOICE { ... }` = no-ops returning 1, `GOTO : n` = jump to the root-level `ID n` block (code 2), unknown id = -2. In `internal/gameplay/script/vm.go` rename the comment on `RunExit = 2`: the original `exit` returns -1 (`RunErr` path); behaviour needs no change as long as the Go exit keeps resetting all ancestors and does not mark an enclosing `init` block as done.

---

## 4. `0x454560` - debug command prompt

**ANSWER.** The prompt is compiled into the release executable and is reachable.

- **Unlock:** in the main menu handler `0x70A370`, while no popup is open (`0x4303A0`, `0x430370` false) and the flag is still clear, every typed character in `0x41..0x7A` is appended to a 32-byte buffer (`menu+0x342E`, length `+0x344E`); the buffer is cleared whenever it stops being a prefix of `"coronation"` (case-insensitive). A full match sets `DAT_00A59A6C = 1` and plays sound `OBJECTIVE_ADD`. The flag has no other writer and is not saved, so it lasts until the process ends.
- **Open:** in the in-game input handler `0x52F930`, `DAT_00A59A6C != 0 && lastChar(DAT_00A51D5E) == 0x7E` (`~`) calls `0x45B8B0`: prompt active, text field focused, game paused (the time scale `DAT_00A500D0` is saved and `0x42F930(0)` applied).
- **Keys** (`0x45BC10`, consumes all input while active): Enter (0x0D) stores the line in a history ring, executes it (`0x45BF30` -> `0x454560`) and clears the field; Esc (0x1B) closes and restores the time scale (`0x45B930`); Up (0x4800) and Down (0x5000) walk the history.
- **Parsing** (`0x454560`): the line is trimmed and lower-cased helpers applied (`0x58F680`, `0x58F610`), the first word is the command, then up to two arguments, integer (`0x4542F0`) or word (`0x4543C0`) depending on the command. Execution in `0x454C80`.

| command | args | effect (function) |
|---|---|---|
| `ep` | - | main character EP = max EP (`0x455550`: `0x523700` -> `0x4FE5D0`) |
| `hp` | - | main character HP = max HP (`0x4555C0`: `0x523320` -> `0x4FE510`) |
| `invincible` | `1`/`0` [nation] | `unit+0x1DD` (invincibility timer) = 999999999 or 0, for the main character or every unit of the named nation (`0x455630`) |
| `unit_level_up` | n [unit name] | n clamped to 1..30, level-ups through `0x523190` (`0x455CC0`) |
| `unit_add_all_att` / `unit_add_strength` (parsed only) | n [name] | `0x455D90` |
| `unit_add_hp`, `unit_add_ep`, `unit_add_str`, `unit_add_def`, `unit_add_dex`, `unit_add_lea`, `unit_add_gold` | n [name] | `0x455E30`, `0x455F50`, `0x4561D0`, `0x456330`, `0x456480`, `0x456590`, `0x4566A0` |
| `unit_add_item` | item name [count] | `0x456780` |
| `enable_fog_of_war` | 0/1 | 1 (default): `0x7198D0(10)`; 0: reveal the whole map rectangle (`0x7196E0(10, ...)`) (`0x456990`) |
| `toggle_fog_of_war` | - | flips `DAT_00A4F3AE` and does the same (`0x456A40`) |
| `add_command_point` | - | `DAT_00A5B9F0 = DAT_00A3CC64` (command points to `MAX_COM`) (`0x456960`) |
| `kill_all` | nation or `others` | zero HP for every unit of the nation that accepts TRIGGER_ATTACK and is not protected (`0x42D0E0`); `others` = every nation except `english` and `french` (`0x455340`) |
| `kill_team` | n | `0x4557E0` |
| `kill_unit_in_place` | place name | kills attackable units of other nations inside the place (`0x4558F0`) |
| `kill_unit` | unit name | `0x455A60` |
| `kill_unit_recno` | n | `0x455B30` |
| `objective_finish` | n | objective n done (`DAT_00A592A4[(n-1)*0x1A] = 1`); when all are done `DAT_00A59298 = 1` (mission won) (`0x455C00`) |
| `capture_place` | place name | place `+0x1CE = 1` (`0x456AE0`) |
| `del_item` | name | parsed with a word argument; executor branch not read |

`unit_add_strength` is accepted by the parser but has no executor branch (`unit_add_str` is the working name). The object is created in the interface loader `0x46F3A0` ("Loading command_prompt", `0x45B590`).

**CONFIDENCE.** [C] for unlock, open key, key handling and the command list; [S] for the effect of the commands whose executor was read only at call level (`unit_add_*`, `kill_team`, `kill_unit`, `kill_unit_recno`, `unit_add_item`).

**EVIDENCE.** `0x70A370` lines 15-34 (string `coronation`, sound `OBJECTIVE_ADD`); xrefs of `DAT_00A59A6C` (one writer, two readers); `0x52F930` line 40; `0x45B8B0`, `0x45B930`, `0x45BC10`; `0x454560`, `0x454C80`; short command strings `ep` (`0x9D02F8`) and `hp` (`0x9D02F4`).

**Go spec.** No Go counterpart exists and none is needed for parity of normal play. If a developer console is wanted, mirror it: unlock word `coronation` typed on the main menu (prefix match, reset on mismatch), `~` to open, pause while open, Enter/Esc/Up/Down as above, and the table as the command set.

---

## 5. `0x46E950` / `0x46E6B0` - flock system (`d:\ww\flocksys.cpp`)

**ANSWER.** The flock ("butterfly"/"bird") system is **dead code**. The parameters and update rule recorded by i30a (Top gaps 8) describe code that never runs.

- No reference of any kind exists to the file parser `0x46E6B0`, the system init `0x46EDE0`, `0x46EED0`, `0x46E430`, or the per-frame update-all `0x46E610` (the only caller chain of the member step `0x420890` is `0x46DC20` <- `0x46E610`). Their thunks exist (`0x4077A2`, `0x4026DA`, `0x40A920`, `0x404CAF`, `0x40177B`) but nothing calls or points at them. The only live piece is the static destructor `0x46EC30` (registered by `0x56B080`).
- No shipped file contains `NUMFLOCK`, `NUMENTITY` or `MAXURGEN` (grep of `Resource`, `map`, `scenario`, `util`, `unit`, `item`), and the exe holds no file name for the loader.
- One addition to i30a for completeness: the parser accepts `TYPE BUTTERFLY` (kind 0) and `TYPE BIRD` (kind 1) (`0x9D0BD0` "TYPE", `0x9D0BBC` "BIRD").

**CONFIDENCE.** [C] (raw PE scan for calls, jumps and pointers; data grep).

**EVIDENCE.** PE scan results above; `0x46E6B0` lines 23-34; `dq.py callers` of `0x420890`, `0x46DC20`, `0x46EC30`.

**Go spec.** Do not implement. Shipped values do not exist.

---

## 6. `0x4A0160` - item type property keys (`item\*.pro`)

**ANSWER.** `0x4A0160(file, typeRec)` parses one `key : value` text file per item type (819 `.pro` files under `item\`) into the item type record (the getter is `0x425CE0`). Damage levels, ring requirements and the bone id are already in FACTS. The keys named in the task, with byte offsets in the type record (the decompile indexes a `short*`, so `param_2 + 0xF0` is byte 0x1E0):

| key | offset, type | shipped values | consumer |
|---|---|---|---|
| `BlurVertexCtr` | `+0xC3` i16 count, `+0xC5` char[0x20] name, then `count` x 3 floats at `+0xE6 + 12*i` | 0 x943, 2 x114 | copied to the model object `+0x8E` in `0x6871F0` (weapon slash-trail control points) [S] |
| `HasEmitter` | flag; when non-zero 4 slots: emitter name id `+0x122 + 4*i` (`NONE` = skip), offset xyz `+0x132 + 12*i`, float `+0x162 + 4*i`, byte `+0x182 + i` | 0 x877, 1 x191 | item effect spawn (see FACTS i30b, offsets `+0x14A`, `+0x16A`, `+0x17A`) |
| `NeedCollision` | `+0x1C2` i16 | 1 x33 | projectile unit test `0x68DE40` line 155 (an object with it set takes projectile hits) |
| `Pickable` | `+0x1C4` u8 | - | cursor/order classifier `0x44AC60`, script `0x651AD0` |
| `HasBoundingBox` | `+0x1C5` i16, six floats `+0x1C7..+0x1DB` | - | - |
| `CanTransparent` | `+0x1DF` bool | 0 x905, 1 x165 | camera collision `0x424010` line 256 and `0x452D20` line 142: the object may be made translucent instead of blocking the camera |
| `ModifyCamera` | `+0x1E0` bool | 0 x701, 1 x368 | camera collision `0x424010` line 206: the object takes part in the pivot-to-eye ray test |
| `EnlargeSceneSector` | `+0x1E1` bool | 1 x258 | stage item placement `0x4F3DF0` line 364: grows the bounds of every scene sector that contains the item by half its size times `_DAT_009D8290` |
| `HasAntiPortal` | `+0x1E2` bool | 1 x35 | reader not located [?] |
| `SkipIntersectWithItem` | `+0x1E3` bool | 1 x7 | projectile object test `0x693750` (objects with it set are skipped) |
| `HasPath` | `+0x1E4` u8 (0, 1, 2) | 0 x569, 1 x253, 2 x7 | RTS ground click `0x452830` line 62 (non-zero); camera track player `0x427D90` and RTS camera `0x445990` test for value 2 |
| `AntiPortalPercentage` | `+0x1E5` i16 | 70 x18, 80 x2, 75 x2, 50 x2, 60 x1 | no reader in the dump [S: unused] |
| `ItemUsage` | `+0x1E7` u8: `BOTH` 0, `AI` 1, `MAIN` 2 | BOTH x49 | blocker insertion `0x48D4B0`, `0x493060`, `0x478B40`: 1 = blocks only AI path-finding, 2 = only the main character |
| `ShowArmoryInterface` | `+0x1E8` u8 | 1 x63 | shop `0x6C5A00` line 108, script `0x65C5F0` |
| `CollisionType` | `+0x1E9` i32, 15 floats `+0x1ED..+0x225` | - | physics shapes (h2) |
| `HasLight` | `+0x186` enable, `+0x187` type, colour and range fields to `+0x1AD`, sub-keys `HD`, `VD` | - | item light `0x49B7A0` (i30a) |
| `HasLight2d` | `+0x1B1` u8, then int `+0x1B2`, floats `+0x1B6`, `+0x1BA`, `+0x1BE` | 1 x1 | `0x49C710` line 20 (ground glow decal, `glow2dlight`) |
| `TerrainSound` | `+0x229` sound id (`0x4D12F0`), `+0x22D` i32 | never used in files | - |
| `Sound`, `Sound2`, `Sound3` | `+0x231`, `+0x235`, `+0x239` sound ids | - | gate/destruction sounds (FACTS i30a) |
| `OpenWithInteract` | `+0x25E` u8 | 1 x4 | interact handlers `0x448340`, `0x44A430`, `0x48BA00` |
| `MessageName` | `+0x18` string id | - | pickup message |
| `AddModelName`, `ModelName2` | damage-level transitions 3 and 4 | 21 files each | FACTS i30b |

Other enums in the same function: `StructionType` TOWER, WALL, GATE, WOODGATE, WOODDOOR, TRUNK; colour `BLUE`/`GREEN`/`YELLOW`; requirement flag `BELOW`/`OVER`.

**CONFIDENCE.** [C] for keys, offsets and value encodings; [S] for each consumer (identified by the type-record getter followed by the same offset; unit records reuse some of these offsets, so only readers that go through `0x425CE0` or an item object were accepted). [?] `HasAntiPortal` reader.

**EVIDENCE.** `0x4A0160` lines 462-640, 853-870, 1018-1060; value histogram from the 819 shipped `.pro` files; reader lines quoted in the table.

**Go spec.** `internal/resources/banks.go` loads `Pickable`, `ShowArmoryInterface`, `OpenWithInteract`, `CollisionType`, `Sound`, `MessageName` and the stat keys. Missing and behaviour-relevant: `ItemUsage` (BOTH/AI/MAIN blocker filter), `NeedCollision` (projectile hits), `SkipIntersectWithItem` (projectile pass-through), `CanTransparent` and `ModifyCamera` (camera collision set), `HasPath` (0/1/2), `EnlargeSceneSector` (sector bounds), `HasEmitter` slots, `BlurVertexCtr`. `AntiPortalPercentage` and `TerrainSound` can be ignored.

---

## 7. `0x415820` clip names, `0x416AA0` mood names, `0x416910` weapon classes

**ANSWER.** All three use case-sensitive `strcmp` and are called from the animation script loader `0x414A30` (`0x416AA0` also from script `0x65C050`).

`0x415820` action name -> id (complete; ids in hex):

0 DEFAULT, 1 IDLE, 2 IDLE2, 3 IDLE3, 4 IDLE_BAT, 5 IDLEUP, 6 IDLEDN, 7 IDLE_T, 8 JATTBI, 9 TIPTOE, A WALK, B RUN, C T_LEFT, D T_RIGHT, E MOVE_L, F MOVE_R, 10 MOVE_B, 11 MOVE_FL, 12 MOVE_FR, 13 MOVE_BL, 14 MOVE_BR, 15 JUMP_B, 16 JUMP_R, 17 JUMP_L, 18 DOWN, 19 JATTBD, 1A UP, 1B CHAIN, 1C ATTACK, 1D JATTACKB, 1E ENGATK, 1F ENGATK2, 20 ENGATK3, 21 ENGATK4, 22 DOWNATK, 23 ATTACKED, 24 ATTKED2, 25 ATTKEDR, 26 BATTKED, 27 LATTKED, 28 RATTKED, 29 DNATKED, 2A DIE, 2B GUARD1, 2C GUARD2, 2D GUARDR, 2E BACK, 2F CLIMB, 30 SHTLOAD, 31 SHTLOADC, 32 SHTLOAD2, 33 SHTOUT, 34 SHTOUT2, 35 SHTOUTC, 36 SHTIDLE, 37 SHTIDLEC, 38 SHTOUTH, 39 SHTIDLEH, 3A THROW, 3B THROWN, 3C STANDUP, 3D DIZZY, 3E STOP, 3F STOP_B, 40 KNOCKDN, 41 KNOCKDN2, 42 KNOCKDN3, 43 H_IDLE, 44 H_WALK, 45 H_BACK, 46 H_RUN, 47 H_STOP_B, 48 H_STOP, 49 H_ATTACK, 4A H_HITED, 4B H_BHITED, 4C H_LHITED, 4D H_RHITED, 4E H_DROP, 4F H_MNT_L, 50 H_MNT_R, 51 H_DMNT_L, 52 H_DMNT_R, 53 RUSH, 54 PUSH, 55 PUSH2, 56 PUSH_L, 57 PUSH_R, 58 BATTER_C, 59 C_IDLE_A, 5A C_IDLE_B, 5B C_DN_AB, 5C C_DN_AS, 5D C_DN_BA, 5E C_DN_CA, 5F C_DN_CB, 60 C_DN_SC, 61 C_UP_AB, 62 C_UP_AC, 63 C_UP_BA, 64 C_UP_BC, 65 C_UP_CS, 66 C_UP_SA, 67 C_DROP, 68 CA_IDLE, 69 CA_RUN, 6A CA_WALK.

Details: the source order is not id order (`JATTBI` 8 is tested after `IDLE3`; `STOP_B`/`STOP` after `JUMP_L`; `H_MNT_L`/`H_MNT_R` before `H_IDLE`). `C_UP_BC` is compared twice, both giving 0x64 (a copy-paste slip; no `C_UP_CA`/`C_UP_CB` exists). Any other name: if it contains `EXTRA` (`strstr`, `0x7B1800`), id = `0x6B + atoi(name + 5)`; otherwise -1.

`0x416AA0` mood/variant name -> id: 0 DEFAULT, 1 TIRED, 2 HAPPY, 3 POISON, 4 CAMP, 5 CANNON, 6 FAUCONN, 7 BOMBARD, 8 CROSSBOW, 9 SIEGET, A TREB_L, B TREB_R, C TREB_F, D BATTER, E BATTER_L, F BATTER_R, else -1.

`0x416910` weapon class: already recorded by i36 section 3.11 (DEFAULT 0, 1SWORD 1, 2SWORD 2, 2HAMMER 3, 2SPEAR 4, 2STAFF 5, 2FLAIL 6, BOW 7, CROSSBOW 8, SHIELD 9, else -1). Confirmed, nothing to add.

**CONFIDENCE.** [C].

**EVIDENCE.** `0x415820` (107 distinct ids 0..0x6A, tail lines 560-575 for `EXTRA`), `0x416AA0`, `0x416910`.

**Go spec.** Use the table verbatim (FACTS line "Action id names" is truncated after 0x20). Add `EXTRA<n>` -> `0x6B + n` and the -1 fallback. Mood ids 0..0xF as listed.

---

## 8. Remaining clusters

### 8.1 `0x51C680` keys `BRI_CAPT`, `BRI_COMM`, `LEVELARR`, `LEVSTEP`, `PEFF_R`, `GLOW_IN*`, `FADE_IN*`

**ANSWER.** All are `GAMEPLAY.RES` integers (`atoi`). Section names as the loader asks for them: `LEVELARR`, `LEVSTEP`, `PEFF_R`, `BRI_COMM`, `BRI_CAPT` in `{UNIT}`; `FADE_IN1/2`, `GLOW_IN1/2/3` in `{CRITICAL}`.

| key | value | global | consumer |
|---|---|---|---|
| `LEVELARR` | 5000 | `0xA3CC58` | unit tick `0x52C490` line 199: the unit's level-up arrow flag (`unit+0x130`) is cleared when `clock - unit+0x131 > LEVELARR` ms |
| `LEVSTEP` | 300 | `0xA3CC14` | HUD `0x704260` line 94: animation frame of the level arrow = `((clock - stamp) / LEVSTEP) % 4` (unsigned 64-bit divide) |
| `PEFF_R` | 7 | `0xA3CCC8` | hit handler `0x501190` line 1046: threshold `PEFF_R * weaponRec(+0x9C, or +0xA0 for action 0xB)`; the hit particle effect is spawned when the measured value reaches it, or always for actions 0x1A and 0x18 [S: the compared quantity was not traced] |
| `BRI_COMM` | 5 | `0xA3CD10` | bribe cost, below |
| `BRI_CAPT` | 10 | `0xA3CC54` | bribe cost, below |
| `FADE_IN1`, `FADE_IN2` | 200, 200 | `0xA3CCFC`, `0xA3CCF8` | banner timeline, 8.2 |
| `GLOW_IN1..3` | 200 each | `0xA3CBFC`, `0xA3CBF8`, `0xA3CBF4` | banner timeline, 8.2 |

**Bribe cost** `0x4E8500(target, briber)` (called from the interact handler `0x43BE40`; needs `target+0x2EB == 1`) [C, disassembly `0x4E854F..0x4E86A9`]:

```
f    = (level(target+0x124, i16) - 21) / 10.0 + 1.0
if f < 0.5 { f = 0.5 }
rate = BRI_COMM if target.tier(+0x104) < 3 else BRI_CAPT
cost = ftol(float(target.HP(+0x135) * rate) * f)            // truncating
if target type name is MER_EX_ARCHER or MER_EX_ARCHER_CAPTAIN { cost = ftol(cost * 1.6) }   // 0x9D7590
if gold(DAT_00A596C4) < cost { one-time attention message; return 0 }
gold -= cost; ...
```

The readers in the letter/dialog screen `0x6D23B0` (`0x6D2E8D`, `0x6D2F31`) show the same cost to the player [S].

**CONFIDENCE.** [C] values, globals, readers; [C] bribe formula; [S] `PEFF_R` meaning.

**Go spec.** Add the five `{UNIT}` keys and five `{CRITICAL}` keys to `GameplayConfig` (none is loaded today). Bribe: the formula above with integer truncation twice.

### 8.2 `0x45FAE0` - combo/critical banner (`GLOW*`, `CKGLOW*`, `CFGLOW*`, `HEAVY(OFF)`, `LIGHT(OFF)`)

**ANSWER.** HUD element drawn from `0x6F9B60` while `obj+0x38 != 0`. Two parts [C for structure, S for alpha maths]:

- **Input strip:** while `obj+0x18 != 0` (cleared when `clock >= obj+0x27 + _DAT_00A33750`), the combo letters at `obj+0x1F[i]` are drawn at `x = 18 + 45*i`, `y = screenH - 161`, layer 10: entries `i < obj+0x1D` use sprite `LIGHT` for `'A'` and `HEAVY` for `'B'`; entries from `obj+0x1D` up to `obj+0x25` use `LIGHTOFF` / `HEAVYOFF` (the part of the combo not entered yet).
- **Banner:** three variants selected by flags `+0x19` (sprite `CA`, glow `GLOW01..03`), `+0x1B` (`CK`, `CKGLOW01..03`), `+0x1A` (`CF`, `CFGLOW01..03`); texture sets `CRITICAL` and `CRITI_K` are loaded on first use. Centre `(screenW/2, screenH/2 - 100)`. With `t = clock - obj+0x2F` (double):
  - `t <= FADE_IN1`: first intro step (scaled draw); `FADE_IN1 < t <= FADE_IN1 + FADE_IN2`: second intro step; later: plain draw.
  - Glow, `T0 = FADE_IN1 + FADE_IN2`: `(T0, T0+GLOW_IN1]` blends `01` and `02`; `(.., +GLOW_IN2]` blends `02` and `03`; `(.., +GLOW_IN3]` fades `03`; after `T0 + GLOW_IN1 + GLOW_IN2 + GLOW_IN3` (= 1000 ms shipped) the variant flag is cleared.

i35 already notes that `FADE_DUR` and `FADE_OUT` have no reader. The exact scale and alpha expressions sit in hidden `__ftol` arguments and were not disassembled.

**Go spec.** Sprite names, positions and the 200/200/200/200/200 ms timeline as above; treat per-step alpha as linear until disassembled ([H]).

### 8.3 `0x4A9D40` - foreign leftover: dead

**ANSWER.** The function maps event names of another game to music/sound ids (`MusicRestaurant%d`, `MusicCookingContestIntro`, `BuildNewRestaurant`, `FinancialReport`, `CustomerSatisfaction`, ...). Its thunk is `0x409CEB`; the exe contains no call, jump or pointer to the function or the thunk. **Dead** [C].

### 8.4 `0x4E0030..0x4E0EF0` - diplomacy text: linked, never triggered

**ANSWER.** The seven functions build talk-message sentences ("You propose ... treaty", "requests a cease-fire", "to declare war on", "units of food") for a nation-level message system (handler table at `0xA018BC`, stride 5 bytes `{fn, u8 flag}`, dispatcher `0x4BA320`; entry 1 = `0x4BA3F0` -> `0x4E0030`).

They are **not dead by pure reachability**: a static chain exists from the frame loop, `0x4E5FC0 -> 0x476BB0 -> 0x4953D0 (day tick) -> 0x4B68D0 -> 0x4B4920 -> 0x4B7CB0 -> 0x480FF0 -> 0x4B9E20 (add message type 1)`. They are dead in practice [S]: `0x4B7CB0` only *answers* pending talk messages (state byte `+0x11 == 1`) already in the talk list, and the only creators of a talk message are `0x4E3BB0` <- `0x492720` (no callers) and `0x4E2A00`, which is itself called only from the answer path (`0x480FF0`, `0x4E3BB0`). The list therefore starts empty and stays empty, so no diplomacy sentence can be produced. The direct creators of message types 5, 6, 7, 0xC, 0xD (`0x4B9EB0..0x4BA040`) have no callers at all. This agrees with i30b's "dormant nation layer".

**CONFIDENCE.** [C] for the chain and the caller sets; [S] for "never triggered" (rests on the talk list having no other writer; a runtime check that the count `0x4B8C40()` stays 0 would settle it).

**Go spec.** Do not implement.

---

## FACTS lines to add/correct

Add:

- i33: THROWI DL = planar travel-distance limit (world units), TL = lifetime ms: sweep 0x4913C0 removes a projectile when length(pos(z=0)-launch(rec+0x18)) > DL(rec+0x36), or when rec+0x26==0 and (body+0x298!=0 or launch stamp(rec+0x14)+TL < clock); arrows only: DL = 0x497E10(0x10,shooter)*DL/100 (0x507FC0) | 0x4913C0,0x507FC0 | C (effect 0x10 name S) | i33#1
- i33: THROWI ZE is not a launch offset: used only in loader 0x5525B0 for v=sqrt(2*GL*9.81*ZE/46.1) and T=ftol((sqrt(2*GL*9.81*ZE/46.1+v*v)+v)/GL/9.81*1000) ms (GL==0: v=0, T=TL); shipped v/T: ARW 0/7000, PROJ and EXPL 2.063/1015, STM 5.053/414 (unread), STC and CAN 2.918/717; only reader 0x693750 (projectile object look-ahead ray P+T*(vel-(0,0,v))*46.1*0.001) | 0x5525B0,0x693750 | C (ray meaning S) | i33#1
- i33: THROWI parse types: TL, DL, MXD, MND, TR atoi; M, FC, AV, GL, ZE atof; shipped rows TL/DL/M/MXD/MND/FC/TR/AV/GL/ZE: ARW 7000/3000/1/0/0/200/0/0/0/20, PROJ 7000/3000/1/4000/0/30000/0/1800/0.5/20, EXPL same with TR 150, STM 8000/4000/1/200/20/15000/100/750/3/20, STC 20000/20000/1/20000/500/30000/100/2150/1/20, CAN 8000/4000/1/4000/500/120000/150/3000/1/20 | 0x5525B0 | C | i33#1
- i33: TRIGGER_* bits (0x494DC0, stricmp): ATTACK 1, ARROW_ATTACK 2, FADEOUT 4, FADEIN 8, THROW 0x10, GATE 0x20, STONE_ATTACK 0x40, FOG 0x80, PLAY_ANIMATION 0x100, INTERACT 0x200, DOWN_ATTACK 0x400, PLAY_SOUND 0x800, PLAY_AMB_SOUND 0x1000, EXPLOSIVE_ARROW_ATTACK 0x2000, EXPLOSIVE_KEG_ATTACK 0x4000, else 0; callers: stage CreateTrigger 0x450EA0 and stage item key TriggerType -> item+0x7E (0x4F3DF0); unit.res has its own copy (0x525080) | 0x494DC0 | C | i33#2
- i33: trigger tick 0x4EF090: FADEOUT/FADEIN set named stage object (0x54E6A0) byte +0xDF to 0/1 when the main character is within radius; FOG writes _DAT_00A48CDC=(float)i16 rec+0x24; no shipped data file uses FADEIN, FADEOUT, FOG, stage GATE or PLAY_SOUND (names only in the exes) | 0x4EF090,0x450EA0 | C (sector meaning S) | i33#2
- i33: script keyword tokens (table 0xA21528): EVENTSYSTEM 10, ID 11, INIT 12, RESET 13, WAIT 14, CHOICE 15, IF 16, ELSE 17, SPEAKER 18, UNIT 19, OBJECT 20, GOTO 21, EXIT 22, FUNC 23, DIALOG 24, CAMERA 25, ACTION 26, XYZ 27, SCRIPT 28, INT 29, FLOAT 30, STRING 31, VECTOR 32; statement dispatch 0x6488D0 -> node kinds ID 2, INIT 3, RESET 4, SPEAKER 5, UNIT 6, OBJECT 7, WAIT 8, GOTO 9, EXIT 10, CHOICE 0xB | 0x6488D0,0x640DB0 | C | i33#3
- i33: script nodes: `ID n {}` block registered in root+0x1C; `RESET {}` second run-once block (0x63FDE0); `SPEAKER/UNIT/OBJECT : "s"` and `CHOICE {"s",...}` parse only, run returns 1; `GOTO : n` run 0x640690 jumps to the root-level ID block, returns 2, or -2 when missing; none of ID, RESET, GOTO, SPEAKER, UNIT, OBJECT, CHOICE, EVENTSYSTEM occurs in the 353 shipped scripts | 0x640690,0x63F8A0 | C | i33#3
- i33: debug prompt: typing `coronation` in the main menu (0x70A370, sound OBJECTIVE_ADD) sets DAT_00A59A6C; then `~` (char 0x7E) in game (0x52F930) opens the prompt 0x45B8B0 (pauses), Enter runs 0x454560/0x454C80, Esc closes, Up/Down history; commands ep, hp, invincible, unit_level_up, unit_add_all_att/hp/ep/str/def/dex/lea/gold/item, enable_fog_of_war, toggle_fog_of_war, add_command_point, kill_all, kill_team, kill_unit_in_place, kill_unit, kill_unit_recno, objective_finish, capture_place, del_item | 0x70A370,0x45BC10,0x454C80 | C | i33#4
- i33: flock system (flocksys.cpp: 0x46E6B0 parser, 0x46EDE0 init, 0x46E610 update, member step 0x420890) is dead code: no call, jump or pointer to the functions or their thunks, no data file with NUMFLOCK; parser types BUTTERFLY 0, BIRD 1 | 0x46E6B0,0x46E610 | C | i33#5
- i33: item .pro flags (0x4A0160, type record byte offsets): BlurVertexCtr +0xC3 count/+0xC5 name/+0xE6 3 floats each; NeedCollision +0x1C2 (projectile hits, 0x68DE40); Pickable +0x1C4; CanTransparent +0x1DF and ModifyCamera +0x1E0 (camera collision 0x424010); EnlargeSceneSector +0x1E1 (0x4F3DF0); HasAntiPortal +0x1E2; SkipIntersectWithItem +0x1E3 (0x693750); HasPath +0x1E4 (0,1,2); AntiPortalPercentage +0x1E5 (no reader); ItemUsage +0x1E7 BOTH 0, AI 1, MAIN 2 (blockers 0x48D4B0); ShowArmoryInterface +0x1E8; HasLight2d +0x1B1; TerrainSound +0x229; Sound/2/3 +0x231/+0x235/+0x239; OpenWithInteract +0x25E | 0x4A0160 | C (consumers S) | i33#6
- i33: action names 0x415820 tail: 0x1F ENGATK2, 0x28 RATTKED, 0x31 SHTLOADC, 0x39 SHTIDLEH, 0x3B THROWN, 0x4B H_BHITED, 0x51 H_DMNT_L, 0x52 H_DMNT_R, 0x58 BATTER_C, 0x59 C_IDLE_A, 0x5A C_IDLE_B, 0x5B..0x60 C_DN_AB/AS/BA/CA/CB/SC, 0x61..0x66 C_UP_AB/AC/BA/BC/CS/SA, 0x67 C_DROP, 0x68 CA_IDLE, 0x69 CA_RUN, 0x6A CA_WALK; name containing EXTRA -> 0x6B+atoi(name+5); else -1; strcmp (case-sensitive) | 0x415820 | C | i33#7
- i33: anim mood names 0x416AA0: DEFAULT 0, TIRED 1, HAPPY 2, POISON 3, CAMP 4, CANNON 5, FAUCONN 6, BOMBARD 7, CROSSBOW 8, SIEGET 9, TREB_L 0xA, TREB_R 0xB, TREB_F 0xC, BATTER 0xD, BATTER_L 0xE, BATTER_R 0xF, else -1 | 0x416AA0 | C | i33#7
- i33: bribe cost 0x4E8500: f=(level(+0x124)-21)/10+1, min 0.5; cost=ftol(HP(+0x135)*(tier(+0x104)<3 ? BRI_COMM 5 : BRI_CAPT 10)*f); types MER_EX_ARCHER and MER_EX_ARCHER_CAPTAIN: cost=ftol(cost*1.6); needs gold DAT_00A596C4 >= cost | 0x4E8500 | C | i33#8.1
- i33: GAMEPLAY.RES {UNIT} LEVELARR 5000 (level arrow flag unit+0x130 cleared after that many ms, 0x52C490), LEVSTEP 300 (arrow frame = ((clock-stamp)/LEVSTEP)%4, 0x704260), PEFF_R 7 (hit particle threshold factor, 0x501190) | 0x51C680 | C (PEFF_R meaning S) | i33#8.1
- i33: combo banner 0x45FAE0: input strip sprites LIGHT/HEAVY (entered) and LIGHTOFF/HEAVYOFF (pending) at x=18+45*i, y=H-161; banner variants CA/CK/CF with GLOW/CKGLOW/CFGLOW 01..03 at (W/2, H/2-100); timeline FADE_IN1, FADE_IN2, GLOW_IN1, GLOW_IN2, GLOW_IN3 (200 ms each), flag cleared at 1000 ms | 0x45FAE0 | C (alpha maths S) | i33#8.2
- i33: 0x4A9D40 (restaurant-game music event names) is dead: no call, jump or pointer | 0x4A9D40 | C | i33#8.3
- i33: diplomacy sentences 0x4E0030..0x4E0EF0 are linked through the day tick (0x4953D0 -> 0x4B68D0 -> 0x4B4920 -> 0x4B7CB0 -> 0x480FF0 -> 0x4B9E20) but never produced: 0x4B7CB0 only answers pending talk messages and their only creators are 0x492720 (no callers) and the answer path itself | 0x4B7CB0,0x4E0030 | S | i33#8.4

Correct:

- g1/i3 lines that call `0x640690` "exit" and code 2 "exit": `0x640690` is GOTO.run (returns 2, or -2 when the id is missing); EXIT.run is `0x6409D0` and returns -1, so `exit` unwinds through the "-1: reset cursor and propagate" path of every container (include nodes turn it into 1) | 0x6409D0,0x640690 | C | i33#3
- h2 line "THROWI ... +0x36 DL": add "DL = distance limit (not a delay); ZE feeds only the look-ahead pair" | 0x4913C0 | C | i33#1
- i30a flock line: append "dead code, never called (i33#5)" | 0x46E610 | C | i33#5
