# S08 — Gameplay and Scenario Scripting (deep dive, milestone M8)

> Phase 4. Confidence: [C]/[S]/[H]/[?]. Grammar validated by spike `src/tools/spikes/script` on **all 35 `.sce` files and all 18 `unitAI.res` scripts**.
> **Go status (M8a, 2026-12-09):** done, see §9.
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
   - **`exit`** (type 9, `0x640690`): walks the parent chain resetting the cursor of every enclosing container, returns 2 and unwinds the pass; the next tick restarts at the root top (run-once blocks with their flag set are skipped). `exit` inside an unfinished `init{}` resets it without setting its flag, so init restarts.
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

## 9. Go status (M8a done, 2026-12-09)
Packages: `internal/format/script` (lexer, AST, parser with `SCRIPT()` includes, `builtins_table.go` = the 407-entry built-in table, `actions.go` = `Lookup`/`ByID`, `OrderID`/`TaskID` name tables) and `internal/gameplay/script` (`vm.go` interpreter with persistent cursors and run codes 1/0/2/-1, `value.go` typed values int/float/string, `host.go` the `Host` interface plus no-op `BaseHost`, `core.go` the 34 core built-ins, `driver.go` per-tick driver). Tests: `format/script/parser_test.go` (parser) and `gameplay/script/vm_test.go` (VM semantics, built-ins, driver).
- **Implemented [C]:** expression semantics of §2.1 (`^` pow, no `%`), file-local variables, `SCRIPT()` includes, `WAIT` kick-off-once-then-poll, `pause_script` global deadline (strict `<`), `exit`, run-once `init{}`, parse-time ACTION name resolution (`SPECIALn` = 100+n), typed `ResultType`. **34 core built-ins** (query/mode/task/order/spawn/placement, scenario stage/mode/flags, `random_number`, timers); the other **373 built-ins are stubs that log once per id** (`Config.Unimpl`) and return 0; they are M8b.
- **Spawn:** `internal/engine/spawn.go` now runs the mission script's first pass in the VM against a recording `Host` (`placementHost`: `add_unit`/`set_unit_pos`/`set_unit_dir`) to place the hero; the literal-statement reader (`scriptStartLiteral`) stays as a fallback when the VM places nothing or the script cannot be loaded.
- **Corrections found while implementing [C]:**
  - Identifiers are **case-insensitive** (`S7L1`: `priest_Recno` vs `priest_recno`), see §2.2.
  - The built-in table is **not sorted by id**: the exe's table order differs from id order, so `ByID` uses an index map and nothing may binary-search it.
  - Only `pause_script` actually blocks at present: the other **11 blocking FUNC ids** (cut scenes, buy interface, title screen, brief, letter, camera change) are registered in the blocking set but do **not** block until M8b implements them (their predicates report done at once).
- **Guesses flagged [H] in M8a, now settled by Ghidra i3 [C] (Go still to be corrected, Q4.19):**
  - `exit` inside a `SCRIPT()` include ends **only the included pass**: the include node returns 1 for run code 2 (`0x645D40`) and the included root is a standalone tree, so only its containers are reset; the parent continues with its next statement. Go (`vm.go`) still propagates code 2 and ends the whole pass. The parsed include tree is shared by script name.
  - **Flag banks:** four 32-bit dwords per step record (scenario bits, event banks 1..3); bit index is **1-based**, `bit = (idx-1) & 31`, set = `old & ~(1<<b) | ((v&0xFF)<<b)`, setters **return 1**, never error. Go uses 0-based 64-bit banks and setters return 0.
  - `reset_scenario_event_bit_flag` clears **event bank 1 only** (Go matches: `Event[0]`); backup/restore copy **all four** dwords into one global slot (Go copies only `Flags`).
  - `random_number(n)` = `(n * ((s>>16)&0x7FFF)) >> 15` on the **sim RNG** `0xA45FA8` (`s = s*0x015A4E35 + 1`), range `0..n-1`; Go `Host.Rand` must be that LCG instance.
  - **Blocking predicates (`i3#3`):** the 11 FUNC ids and `give_order` completion are decoded (cut-scene camera, buy interface, title, brief, letter, cut-scene finished/black screen, `pause_script`); Go reports done at once until the UI/cutscene host exists.
  - Other mismatches: `set_unit_pos` returns the recno on success, `set_unit_dir` returns 1/0, `get_unit_dir` returns the heading in **radians** truncated to int, `search_for_unit` takes six parameters after the unit (Go reads three).
- **Remaining:** M8b (373 built-ins incl. cut scene, dialogue, economy, UI hooks; real blocking predicates), mapping `Scenario` to save section 4 (M12), `give_order` completion predicate `0x661CA0` against live AI, engine `Host` over entities/world (today only the spawn recorder implements it).
