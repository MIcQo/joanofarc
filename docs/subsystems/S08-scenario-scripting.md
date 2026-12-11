# S08 — Gameplay and Scenario Scripting (deep dive, milestone M8)

> Phase 4. Confidence: [C]/[S]/[H]/[?]. Grammar validated by spike `src/tools/spikes/script` on **all 35 `.sce` files and all 18 `unitAI.res` scripts**.
> **Go status (M8a done, M8b partly done 2026-12-09):** the VM, about 240 of the 407 built-ins and the engine hosts are implemented; `-mission-script` runs a user-authored script as the population source. See §9 for the status table, guesses [H], remaining built-ins and verification gaps.
> **Ghidra pass (`docs/ghidra/g1-script-vm.md`, authoritative):** resume semantics, `argClass`, ACTION resolution, operator -0x2E and training mode are now resolved [C]; corrections are marked "Ghidra" below.

## 1. Components [C]
| Component | Code | Role |
|-----------|------|------|
| Tokenizer and parser | `0x63EA20`, `0x643C00` (function names), `0x644190` (FUNC/DIALOG/CAMERA/ACTION statements), `0x644680` (assignment), `0x644B10` and `0x647C90` (expressions), `0x6454E0` (conditions), `0x645A40`/`0x648630` (if/else), `0x645DE0` (`SCRIPT(...)` include, opens the file at parse time) | Builds an **AST** of node objects (`0x640DB0` creates a node per statement type; `0x6488D0` maps token types to node types) |
| Built-in table | `0xA1A250`: 407 entries × 60 B `{u32 id; char name[52]; u32 argClass}`; **`argClass` is the built-in's RESULT type (1 int for 395, 2 float for 8, 3 string for 4), not an argument class** [C, Ghidra] (§1.1); lookup `0x661E10` (linear `strcmp`; the original is case-sensitive [S], but see the Go correction below: identifiers in the shipped scripts are used case-insensitively) | `FUNC`/`DIALOG`/`CAMERA` names |
| Built-in dispatcher | `0x649920` (21 KB switch) [S] | Executes the built-ins |
| Expression evaluator | `0x6463F0` | Binary operators (codes −0x32…−0x26), int/float/string operands |
| Per-frame driver | `0x471620` (battle/scenario object, `0xA58F90`) | Each tick: timers, end conditions, rewards, then the active script's `run(0)` (vtable +0xC) |

### 1.1 `argClass` = result type [C, Ghidra Q4.3]
Table entry `+0x38`, copied by `0x643C00` into call-node `+0xC`; the result lives in node `+0x10` (int/float bits, or a pointer to an owned 0x191-byte char buffer for strings; type `0x1B` = 3-int vector). The call wrapper `0x643F80`, the RPN evaluator `0x6463F0`, the comparison node `0x644D80` and the `if` condition (`0x6456F0`: int != 0, float != 0.0, string length > 0) all branch on it. The 12 non-int entries:
- **class 3 (string, 4):** `0x78 get_unit_name`, `0x141 dialog_text`, `0x16B format_string`, `0x16C get_key_string`.
- **class 2 (float, 8):** `0xD3 get_game_hour`, `0xD4 get_game_minute`, `0x161 unit_dist_to_track`, `0x162 get_unit_cur_track_recno`, `0x168 dist_to_attaching_point`, `0x177/0x178/0x179 get_item_pos_x/y/z`.
- Original quirk: `get_game_minute` is typed float but its handler stores an INT (`ftol(fmod(clock, 60))`), so the engine misreads it; unused by every shipped script.
- Shipped use: only `format_string` (34), `get_key_string` (19), `get_unit_name` (2), `dialog_text` (2) are used outside comments; class-2 calls appear only in commented-out lines. **Go:** registrations carry an explicit `ResultType {Int, Float, String}` (default Int); the evaluator is typed 1/2/3.

Error messages (useful for the Go parser's diagnostics): "Expecting FUNC/DIALOG/CAMERA/ACTION!", "Variable not found ! (%s)", "Wrong function name (%s)!", "Undefined Constant!", "Cannot open script", "Conditions must be ended with )", "Token type does not correspond to a statement!".

## 2. Language (validated grammar) [C]
```
file      := ( STRING? block )+                       ; e.g. "S1L1.sce" { … }   /  "HUMAN_ARCHER" { … }
block     := '{' stmt* '}'
stmt      := 'INT' decl (',' decl)*                    ; integer variables (4,020 declarations); also STRING (1 use)
           | 'init' block                              ; run-once initialisation (48 uses)
           | 'WAIT' block                              ; blocking statement (1,452 uses)
           | 'if' '(' expr ')' stmt ('else' stmt)?     ; 3,005 uses; "else if" chains
           | 'exit'                                    ; leave the script for this tick (43)
           | 'SCRIPT' '(' STRING ')'                   ; include/run a sub-script file (16)
           | call | lvalue '=' expr | block
decl      := IDENT ('=' expr)?
call      := ('FUNC'|'ACTION'|'DIALOG'|'CAMERA') '(' STRING (',' expr)* ')'
lvalue    := IDENT ('[' expr ']')?
expr      := unary (binop unary)*                      ; + - * / == != < > <= >= && ||  (and token -0x2E = pow, see §2.1; there is NO `%` in the engine)
unary     := ('!'|'-')* ( NUMBER | STRING | call | IDENT ('[' expr ']')? | '(' expr ')' )
comments  := '//' … end of line;  text: Windows-1252, CRLF;  banked payloads are NUL-terminated
```
Usage in the shipped scripts: 262 distinct `FUNC` built-ins, 4 `DIALOG` built-ins (`add_dialog`, `del_dialog`, `del_all_dialog`, `set_dialog_voice` …), **no `CAMERA` statements**, and `ACTION` verbs `give_task` (1,183), `give_order` (346), `stop_all_order` (301), `give_team_task` (109), `stop_curr_task` (21). Every `FUNC`/`DIALOG` name used exists in the built-in table. `ACTION` verbs are ordinary entries of the same built-in table (§2.3) [C, Ghidra].

### 2.1 Expression semantics (Phase 4B) [C] from the parser/evaluator
The spike's grammar above is **flat** (`unary (binop unary)*`) and is good enough for syntax checks only. Execution must follow the engine:
- **Conditions** (`0x6454E0`, evaluated by `0x6453A0`): `cond := operand [ ('&&' | '||') operand2 ]`. `operand` is `'(' cond ')'` if the next token is `(`, otherwise a whole **math expression** that runs to the closing `)` of the `if`. `operand2` is either a parenthesised cond or the rest of the expression. **At this level both operands are evaluated before `&&`/`||` is applied (no short-circuit).**
- **Math expressions** (`0x647C90`) are converted to **RPN** with a shunting-yard over this priority table (`0x6484B0`):

  | Priority | Operators (token) |
  |----------|-------------------|
  | 6 | token −0x2E = **pow** [C, Ghidra Q4.7]: int operands `(int)ftol(pow(a,b))` (type 1), float operands `pow(a,b)` (type 2), via CRT `0x7B2719`; no string pow; source character most likely `^` [H] (lexer table not found); used by no shipped script |
  | 5 | `*` (−0x30), `/` (−0x2F) |
  | 4 | `+` (−0x32), `-` (−0x31) |
  | 3 | `<` `>` `<=` `>=` `==` `!=` (−0x2D…−0x28) |
  | 2 | `&&` (−0x27) |
  | 1 | `||` (−0x26) |

  Operators pop while the stack top has priority **≥** the current one, so all operators are **left-associative**. The full operator table is `+` −0x32, `-` −0x31, `*` −0x30, `/` −0x2F, pow −0x2E, `<` −0x2D, `>` −0x2C, `<=` −0x2B, `>=` −0x2A, `==` −0x29, `!=` −0x28, `&&` −0x27, `||` −0x26: **no `%` operator exists** [C, Ghidra], so the `%` once listed in the grammar was spike tolerance only. This is C-like precedence. Errors: "Illegal expression", "Unmatched opening/closing parenthesis".
- **RPN evaluation** (`0x6463F0`): values are typed (1 = int, 2 = float, 3 = string). `int / int` yields a **float** (no integer division). Comparisons and logic yield int 0/1. **Inside a math expression, `&&` short-circuits** (the right operand is not evaluated when the left is 0 / 0.0). **`||` always evaluates both operands.** This matters because operands are often `FUNC(...)` calls with side effects.
- Corpus check: 114 `if` conditions chain ≥ 2 top-level logical operators. 9 mix `&&` and `||`, and none relies on the condition-level split differing from C precedence (checked: no parenthesised first operand followed by mixed operators).

### 2.2 Variables [S]
- Declarations `INT a, b = 1;` (and a single `STRING`). **No `[size]` arrays are declared anywhere, and no `[` occurs outside string literals in any shipped script.** The spike's `IDENT '[' expr ']'` productions are tolerance only, and the Go VM does not need arrays for the shipped content.
- **Identifiers (variables, function names) are CASE-INSENSITIVE in the Go port [C, found by M8a]:** `S7L1` declares/uses `priest_Recno` and `priest_recno` for the same variable, so variable lookup folds case (built-in name lookup does too). This overrides the "case-sensitive `strcmp`" assumption above for variables.
- Unknown identifiers are parse errors ("Variable not found ! (%s)", `0x644B10`), so variables are resolved at parse time to slots.
- Scope: no sub-script (`_tactic`, `_finish`, …) uses a variable that is declared only in its main file. Each file's variables are file-local [S]. Shared state passes through built-ins (`get/set_scenario_stage`, bit flags, `*_recno` getters). Whether a `SCRIPT()`-included file keeps its variables between ticks (expected: yes, the AST persists) is part of RT4.4 / Q2.18.

### 2.3 ACTION verbs and order/task names [C, Ghidra Q4.4]
- `give_task`, `give_order`, `stop_all_order`, `give_team_task`, `stop_curr_task` are **not a separate table**: they are entries of the 407-entry built-in table, found by the shared call parser `0x643C00` -> `0x661E10` (case-sensitive linear `strcmp`; id 0 / not found => "Wrong function name (%s)!"). The four call statements differ only by node class: token 0x17 FUNC `0x643000`, 0x18 DIALOG `0x6430C0`, 0x19 CAMERA `0x643180`, 0x1A ACTION `0x643240` (overrides parse `0x643D40`, exec `0x661060`, done-test `0x6612E0`).
- Ids: `give_order` 0x143, `stop_all_order` 0x144 (0x145 `get_curr_order`), `give_task` 0x146, `give_team_task` 0x147.
- **Names are resolved at parse time**: `ACTION` parse evaluates the 2nd (string literal) argument and stores a `short` in node `+0x22`: ids 0x143 via `0x4BBBC0` (order names), 0x146/0x147 via `0x4E4610` (task names). Unknown name => 0, no error. Arg 1 = unit recno; the id is never taken from the string at run time.
- `give_order` names (`0x4BBBC0`): COMBO_ATTACK=1, SHOOT=2, JUMP=3, BLOCK=4, MOVE=5, SHIFT=6, MOVE_TO_TARGET=7, MOVE_TO_RELATIVE_TARGET=8, MOVE_ON_TRACK=9, TURN=10, IDLE=11, APPROACH_ENEMY=12, APPROACH_ITEM=13, APPROACH_PLACE=14, FOLLOW_FORMATION=15, FOLLOW_UNIT=16, GATE_OPEN=17, RECRUIT_TROOP=18, DOWN_ATTACK=19, ENERGY_ATTACK=20, RUSH_ATTACK=21, SPECIAL_MOVEMENT=22.
- `give_task`/`give_team_task` names (`0x4E4610`): ATTACK_PLACE=1, ATTACK_UNIT=2, RECRUIT_TROOP=3, HELP_TROOP=4, FLEE=5, DEFEND_PLACE=6, IDLE=7, TOWER_ATTACK=8, SCOUT=9, FOLLOW_UNIT=10, RETREAT=11, RTS_MOVE_TO=12, RTS_ATTACK_UNIT=13, APPROACH_PLACE=14, LARGE_WEAPON_PUSH=15, RTS_ATTACK_ITEM=17, DEFEND_UNIT=18 (16 unused). The 17 named compares are case-sensitive; fallback after `_strupr`: a name containing `SPECIAL` yields **`100 + n`** (`SPECIAL1..5` -> 101..105; case-insensitive) [C/S: exact `atoi(name+7)` offset is strong inference], else 0.
- **Go:** after resolving the built-in id, if id is 0x143/0x146/0x147 resolve the arg-2 literal with these tables and store it on the node.

## 3. Execution model [C] driver / [S] semantics
1. **Load:** the scenario step (`scenario_0N.scr`) names the script, which is parsed into an AST once. `SCRIPT("file")` includes are opened during parsing.
2. **Every tick** (mission mode, not paused), the battle/scenario object (`0x471620`) first updates its timers and end conditions, then calls the active script object's `run(0)`.
3. **Resume semantics [C, Ghidra Q2.1] (this replaces the earlier "re-execute from the top" assumption, which was wrong).** Scripts are **not** re-run from the top each tick. Every AST container keeps a persistent 1-based **child cursor** (list `+8` cursor, `+0xC` count; `0x585F20` current child, `0x63EE20` advance, `0x4B9D40` reset). A tick calls `root->run(0)`; the root and every nested block resume at their own saved cursor, **including inside `if` bodies (the condition is not re-evaluated on resume)**. When a block's last child finishes the block resets its cursor and returns 1, so the root starts from the top on the following tick (the "re-entrant state machine" behaviour). Whole-script restart happens only on completion, `exit`, or error.
   - **Run codes of `run`:** **1 = done/continue, 0 = blocked (suspend, keep cursors), 2 = `exit` (unwind), -1 = error (reset and abort).** The root's return value is ignored by `0x471620`. Block variants: root `0x649060` (vtbl `0x9DA9C8`; code 2 ends the pass and returns 1), plain block `0x63F790` (type 2; propagates 2), run-once blocks `0x63FB80`/`0x63FDE0` (types 3/4, flag `+0x70`), else-body list `0x648560` (type 0xD), `if` `0x6456F0` (type 0xC; children `[cond, then..., marker 0xD, else...]`).
   - **WAIT** (`0x640370`, node type 8; the body may hold only FUNC/DIALOG/CAMERA/ACTION calls and assignments): the body statements are executed **once** on first entry (state byte `+0x20`), then on every later tick only the per-call **completion predicates** (vtbl `+0x34`) are polled; if any is false the WAIT returns 0 (blocked), otherwise the flag clears and it returns 1. So the body is *not* re-run while waiting, and a later pass through the same WAIT kicks it off again.
   - **Predicates are `true` by default** (`0x6509E0`), so `WAIT{ FUNC("set_xxx") }` never blocks. Only 11 FUNC ids block: `0x12D start_cut_scene_camera`, `0x130 start_buy_interface`, `0x149 display_title_screen`, **`0x14A pause_script`**, `0x181 show_scenario_brief`, `0x128 start_cut_scene`, `0x129 start_cut_scene_2`, `0x12E change_camera_in_cut_scene`, `0x186 is_cut_scene_finished`, `0x12F is_cut_scene_status_black_screen`, `0x18E show_letter_interface`; among ACTION verbs only `give_order` (0x143, predicate `0x661CA0(unit, orderId)`) blocks.
   - **`pause_script(n)`** (`0x65C4A0`): `DAT_00A6A254 = DAT_00A500BA + n`; done when `DAT_00A6A254 < DAT_00A500BA` (strict). One **global** deadline (two overlapping pauses overwrite each other), not saved; `0xA500BA` is the game-time counter (ms in all evidence; per-tick delta `0xA500BE`) also used by the end-condition timer.
   - **`exit`** (type 10, `0x6409D0`, returns -1; corrected by i38: type 9 / `0x640690` is the unused `GOTO`, the only node that returns 2): walks the parent chain resetting the cursor of every enclosing container, returns 2 and unwinds the pass; the next tick restarts at the root top (run-once blocks with their flag set are skipped). `exit` inside an unfinished `init{}` resets it without setting its flag, so init restarts.
   - **`init{}`** = run-once block (types 3/4): flag set only after a complete traversal; an `init{}` containing a WAIT suspends mid-init and resumes. The flag lives only in the in-memory AST.
   - **Driver gate** (`0x471620`): runs the script when `DAT_00A500C2 != 5 && DAT_00A59298 != 2`; picks the `battle+0x1B1` script when `battle+0x17 == 0`, else the current step's `+0x186` script. If the step changes, `0x41CC80` + `0x4D7E70(9)` reload and re-parse.
4. Sub-scripts: `_tactic.sce` (main mission logic), `_finish.sce` (end conditions), `_des.sce` (description), `_cut_scene_N.sce`. The main script calls them with `SCRIPT(...)` each pass [C] from data. The `.sce` pattern `WAIT{ FUNC("pause_script", 50) }` and `WAIT{ FUNC("display_title_screen", …) }` are the blocking uses.

**Q2.18 (Phase 4B wrap-up) [C] storage / [S] consequence:** all 20 `.SAV` writers are mapped, and none serialises the script-VM object (AST, `INT` variables, `WAIT` position). Script-visible persistent state lives in built-in-backed fields that *are* saved in section 4: the scenario stage (battle `+0x1C5`, `0x65AA20`) and the scenario bit flags (battle `+0x1B5`/`+0x1BD`, `0x472000`/`0x4722A0`), or the per-step 0x1B2-byte records (`0x483B90`, at `+0x19A`/`+0x18A`/`+0x192`). The `pause_script` deadline (`0xA6A254`) is **not** saved. Consequence for the Go VM: after load, the script is re-parsed and starts fresh, re-deriving its position from stage and flags. **`init{}` re-runs after load** [S, strong inference from Ghidra]: `0x41CC80` (from mission start `0x755D80`, continue/restart `0x6F3C90`, `0x6B7D50`, `0x720CA0`, and step change in `0x471620`) always builds a brand-new root (`0x63F190`) and re-parses `SCRIPT\SCENARIO\<name><ext>`, so the init flags are clear, cursors at 1 and the script `INT` variables at their declared initial values. Only which caller the load menu hits is unverified.

## 4. Scenario state owned by the battle/scenario object (`0xA58F90`, save section 4) [C] offsets / [S] meanings
| Offset | Content |
|--------|---------|
| `+0x17`, `+0x1B`, `+0x1F`, `+0x27`, `+0x1B1` | stage-script bookkeeping: current/last stage and the script objects whose `run` is called |
| `+0x2B4` | 4 × 5 countdown timers (ms), decremented each tick by the scaled frame delta (`sys+0x36`); exposed as `set/get_scenario_count_time[_2/_3]`, `objective_count_time` [S] |
| `+0x304` | an additional countdown, used in scenario mode 2 [S] |
| `+0x308` | end-conditions-evaluated flag |
| `+0x309` | number of end-condition records; records of 0x1A bytes at `+0x30B` (status byte), `+0x30C` (active), `+0x314` (completion state), `+0x31A`, `+0x31C` (**gold reward**, added to `0xA596C4`), `+0x320` (**XP reward**, granted via `0x5229A0` to qualifying units), `+0x324` (reward-paid flag) |
These records are exactly the `n × rec[0x1A]` items of `.SAV` section 4 (S12), and the script built-ins `set_end_condition_*` / `get_end_condition_finish` operate on them [S].

## 5. Progression and economy hooks [S]
- Gold: the end-condition rewards plus `add_gold`, gold crates (`get_gold_crates_get`), and `change_mission_gold_to_real_gold`, which converts mission gold into the persistent purse (`profile_array`, S12 section 14).
- XP: `0x5229A0` distributes XP with the leader/member shares `LD_EXP`/`MEM_EXP` (0.4); level thresholds come from the `LEVEL` table; upgrades from `*UP` tables (S04 §4.3).
- Scenario modes [C, Ghidra Q2.7]: `set_scenario_mode` (`0x65AAD0`, parser `0x4CD790`) maps `SCENARIO_NORMAL_MODE`=0, `SCENARIO_INTERACT_MODE`=1, `SCENARIO_TRAINING_MODE`=2, `SCENARIO_BATTLE_MODE`=3 and **any other string = 3** (a typo silently selects BATTLE). It is stored as a dword in the per-step record (`+0x1AE`, or `+0x1C2` without a campaign object; getter `0x4CD510`); the script built-in is the only writer. **TRAINING (2) is unreachable in retail**: no shipped `.sce` uses it (only NORMAL and BATTLE, plus one commented INTERACT) and no menu selects it. Mode 2 would use the single countdown at `battle+0x304` instead of the 4×5 timers and make `0x42E040` refuse unit state changes while byte `0xA48CEF == 2`. **Go:** implement the string table (unknown -> 3); mode-2 behaviour is optional.

## 6. Go mapping (preview)
- `script/parse`: the spike grammar promoted to a real parser producing an AST with line numbers.
- `script/vm` [Ghidra spec]: AST container = `{children; cur}` with `Run(ctx) int` returning {Done=1, Blocked=0, Exit=2, Err=-1}; block advances `cur` on Done and resets at the end; `If` evaluates its condition only at `cur==0`; `WAIT` has a `started` flag, kicks off every statement once and then polls `Predicate()` of each call (true except the 11 FUNC ids and `give_order`); `Exit` resets all ancestors (parent pointers) and returns 2; run-once `init` blocks carry a `done` flag; `pause_script` = global deadline on the battle clock with strict `<`. Explicit cursors, not goroutines. Retail saves do **not** serialise this state (§3, Q2.18 note), so a loaded game re-parses the script, **runs `init{}` again** and re-derives its position from stage and flags; the continuation lives only in memory.
- `script/builtins`: 407 Go functions registered by name, implemented in priority order of usage (262 used by the shipped missions).

## 7. Validation
- ✅ Grammar: all 35 `.sce` and 18 `unitAI.res` scripts parse; all `FUNC`/`DIALOG` names resolve against the exe's built-in table.
- RT4.4 (now optional; Q2.1 is resolved by decompilation): run Mission 1 with a modified copy of `S1L1_tactic.sce` in a scratch install copy (never the original) that logs a counter each tick before and after a `WAIT`. Confirms the re-entry and resume model. *Alternative without modding:* observe that a `display_title_screen` `WAIT` blocks later statements while the world keeps updating.

## 8. Open questions
~~Q2.1~~ (resolved by Ghidra: persistent cursors, §3), ~~Q2.18~~ (resolved: VM state is not saved, §3 note), ~~Q4.7~~ (token −0x2E = pow; source character still [H] `^`), ~~Q4.3~~ (`argClass` = result type, §1.1), ~~Q4.4~~ (ACTION verbs in the shared table, §2.3), ~~Q2.7~~ (training mode unreachable, §5). Remaining: confirm which caller the load-game menu uses to rebuild the script (RT only), and the `give_order` completion predicate `0x661CA0` (not decoded).

## 9. Go status

`internal/format/script` parses scripts into an AST and resolves function and action names. `internal/gameplay/script` runs the AST with typed values, persistent cursors, run-once `init{}` blocks, and `WAIT` bodies that dispatch calls once before polling completion predicates. Identifiers are case-insensitive. `ByID` indexes the 407-entry built-in table by id. Name lookups (built-ins, `Task`, `Kingdom`) are case-insensitive, as in the original (`0x7C07B0`, i8).

M8a added the VM and core handlers. M8b registers all 407 built-ins: the unit and world registries plus `builtins_m8b.go` (109 implemented in that batch, 6 documented stubs, see below) cover units, teams, items, goals, timers, dialogs, camera requests, and UI/economy state. `Core()` combines the core, unit, and world registries. A missing handler or host capability logs once per id and returns the zero value of its declared result type.

- `builtins_world.go` stores objectives, dialogs, timed cut scenes, timers, economy, and UI requests in `WorldState`. `engine.WorldHost.Advance` advances the host clock and count timers before each VM tick. The `WAIT` predicates read host state, including timed dialog, camera and modal UI completion.
- `builtins_units.go` operates through `UnitHost`. The engine adapter in `units_host.go` reads and writes entity records and stores inventory, gates, walls and related state in side tables. Their gameplay effects still need consumers.
- `engine/spawn.go` uses a recording host to obtain the controlled character's starting pose, with a literal reader as fallback. Since i8, `-mission N -play` runs the mission's own script by default: `unitsHost.SeedMission` creates the `.UNI` map units (recnos 1..N) and places first, then `init{}` continues at N+1 and `set_main_character` picks the hero (`-actor CODE` must be spawned by the script, otherwise the map-object path is used). `-no-mission-script` populates from map objects only. Use `-mission-script <VFS path>` with `-mission N -play -actor CODE` to run a user-authored script (a script that does not belong to the mission seeds only the places). Put the script under an `-override` directory and pass its path relative to that directory. The script receives terrain places and creates the unit population, including the selected actor on its first pass. The same host advances with subsequent play ticks.
- The VM now keeps an include's `exit` local, uses 1-based 32-bit flag banks and backs up all four banks. Unit position and direction results follow the i3 corrections. The current VM uses its own seeded RNG. Extended search arguments reach a `SearchHost` when supplied. **`search_for_unit` now has a real host search** (`engine/search_unit.go`, commit 6d5f8cc; `0x54B480`, i4 §7): filter letters `T` (current target), `L` (leader within range, -1 when none), `P` (nearest main character), then the class and hostility filters with a second letter `P` for "inside place", range default 1600 (`0x640`), `from_leader`, the angle arguments, line of sight (`0x560D80`) and the nearest accepted unit; other letters (`K` included) are ignored. The search is a pure function over a `searchPop` interface (`search_unit_test.go`); the engine adapter `aiSearchPop` (AI runtime population, host entry `SearchForUnitEx`) still has placeholders for line of sight (always true), the two angle tests (0), the hidden flag, `IsObject` and the behaviour codes beyond WEAKEST, and the spatial-grid candidate-count cap is not modelled. See [Q4.19](../10-unresolved-questions.md#phase-4--gameplay) for what remains.

### M8b status (2026-12-10)

| Item | State |
|------|-------|
| Registered built-ins | **all 407** (`builtins_world.go`: objectives, dialogs, cut scenes, timers, economy, UI requests; `builtins_units.go`: units, teams, items, goals, camera requests; `builtins_m8b.go`: the last batch, 109 implemented). The playthrough harness runs all 35 shipped scripts and fails on any call that reaches an unimplemented path, so shipped-content coverage is checked by a tool |
| Stubs | 6 documented stubs return the zero value: `is_facing_enemy`, `can_attack_down`, `unit_dist_to_track`, `get_default_weapon`, `get_minimap_icon_display_enable`, `switch_controllable_unit` (doc 10 Q4.27). The earlier "about 167 unregistered" figure was an unverified estimate and is wrong; `is_all_attached`, `get_item_rotation` and `is_unit_parked` are decoded in i8 section 4 |
| Hosts | `engine/world_host.go` (clock, count timers, `WorldState`) and `engine/units_host.go` (entity records plus side tables for gates, walls, inventory and related state, `UnitTypeInfo`) |
| Script-driven population | `engine/mission_script.go`: `SeedMission` (`.UNI` pass plus places) then the script's first pass; default for `-play` (i8, Q4.24), `-no-mission-script` opts out, `-mission-script <VFS path>` overrides; the host advances with play ticks; combat reads live relation and nation changes (`mission_diplomacy_test.go`) |
| Cut scenes and modals (i8) | `CutScene` machine of `0x6CA660` (states 6/7/8, wipe divisor 1500, black hold 749 ms, fades 128 alpha/s, `BlackOverlay` for a renderer); brief, buy and letter wait for `CloseBrief/CloseBuy/CloseLetter` (dismissed on the next tick when `ManualClose` is false, as in the harness); dialogs finish through `FinishDialog` or the typewriter; titles run `total` ms on the game clock |
| End conditions and harness | `gameplay/script/end_conditions.go` = driver `0x471620` (payment, win delay gated by the cut-scene byte, lose, bonus and forced records); `engine/script_playthrough.go` runs all 35 scripts in plain, oracle and force modes: **forced win 13 of 35, plain and oracle 0 of 35 (expected)**; see doc 09 |
| Dialog voice | `set_dialog_voice` is built-in 322 in the Go table (321 is `dialog_text`); the argument key is `atoi(arg+1)` of the `[0014N]...` text, resolved in the scenario voice RES by the audio runtime (S10 §3.3, §4) |
| Audited by i6 | hostility byte (Q4.15), `is_died`, `get_distance` (3-D length), `get_rotation`, count timers, inventory-removal quantity, key-string and recruit lookups, place, item and region offsets (`docs/ghidra/i6-script-audit.md`); some Go defaults still differ (next table) |
| Settled by i9/i10 and applied | typewriter 40 chars/s, `cut_scene_move` = 15 keys over 0..5200 ms read from `Resource/cutscene.cm` (`DefaultCutMoveMs`, overridden by the file value), wipe texture 512 wide (`WipeTexW`), wipe flip, letterbox bars `W*55/640*alpha/255`; XP and level-up through `AddExperience` with the `LEVEL` table (`OnXP`/`OnLevelUp` hooks feed `engine/progress_play.go`); `search_item_sell_list_by_code` via `resources/sellitems.go` |
| Open [U] | the count-timer increment schedule, `is_in_danger` threshold, rotation sign, omitted-quantity handling for inventory removal |

**Guesses [H] in the code** (each is a documented stand-in until Ghidra or a capture settles it; the typewriter rate and the camera-move times are no longer guesses, see the i9 row above; the old `CutFadeMs` and `ModalMs` were removed by i8), the three count timers advancing with the host clock, recruit ids allocated in request order, the two-argument inventory removal quantity 1, `get_key_string` falling back to the action name, the common `0x2443` query mask for known unit types, single-region unit data, place extents derived from map footprints, and the timed camera-path stand-in. The VM's own seeded RNG is also a deviation from the shared simulation RNG (Q4.19).

### Provisional host behavior

| Area | Current Go behavior to verify |
|---|---|
| Dialog and modal UI | Dialogs reveal at `DialogMsPerChar` per character (40 chars/s [C i9]) unless the UI finishes them; they block only inside a cut scene. Buy, briefing and letter stay open until the player closes them (headless: next tick). Title uses the supplied total time. |
| Camera and cut scenes | The moving cut-scene camera lasts `DefaultCutMoveMs` = 5200 ms or the value read from `cutscene.cm` [C i9]. The wipe, black hold and plain fade follow i8. |
| Place and unit data | Place and item box offsets, unit region data and relation defaults need confirmation. Known unit types currently receive a common query mask. Two-argument inventory removal uses quantity 1. |
| Keys, recruitment and timers | `get_key_string` uses a configured override or the action name. Recruit ids follow first request order. The three count timers advance with host clock steps. |
| Unit queries | `get_rotation` uses relative planar bearing. `get_distance` uses 3-D Euclidean distance. `is_died` and `is_in_danger` require host support. See [i6](../ghidra/i6-script-audit.md) for audited query behavior. |
| Stubs | `is_facing_enemy`, `can_attack_down`, `unit_dist_to_track`, `get_default_weapon`, `get_minimap_icon_display_enable`, `switch_controllable_unit`. |

VM tests cover parsing, flags, waits, and the scenario driver. Engine tests cover entity-backed initialization and deterministic bounded script traces. Observing an objective record or a complete VM pass does not establish that a live mission reached a terminal outcome: the harness reaches wins only with forced goals (13 of 35). Save/load mapping of scenario state and live AI order completion remain open.
