# S08 — Gameplay and Scenario Scripting (deep dive, milestone M8)

> Phase 4. Confidence: [C]/[S]/[H]/[?]. Grammar validated by spike `src/tools/spikes/script` on **all 35 `.sce` files and all 18 `unitAI.res` scripts**.

## 1. Components [C]
| Component | Code | Role |
|-----------|------|------|
| Tokenizer and parser | `0x63EA20`, `0x643C00` (function names), `0x644190` (FUNC/DIALOG/CAMERA/ACTION statements), `0x644680` (assignment), `0x644B10` and `0x647C90` (expressions), `0x6454E0` (conditions), `0x645A40`/`0x648630` (if/else), `0x645DE0` (`SCRIPT(...)` include, opens the file at parse time) | Builds an **AST** of node objects (`0x640DB0` creates a node per statement type; `0x6488D0` maps token types to node types) |
| Built-in table | `0xA1A250`: 407 entries × 60 B `{u32 id; char name[52]; u32 argClass(1 for 395, 2 for 8, 3 for 4)}`; lookup `0x661E10` (linear `strcmp`, case-sensitive [S]) | `FUNC`/`DIALOG`/`CAMERA` names |
| Built-in dispatcher | `0x649920` (21 KB switch) [S] | Executes the built-ins |
| Expression evaluator | `0x6463F0` | Binary operators (codes −0x32…−0x26), int/float/string operands |
| Per-frame driver | `0x471620` (battle/scenario object, `0xA58F90`) | Each tick: timers, end conditions, rewards, then the active script's `run(0)` (vtable +0xC) |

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
expr      := unary (binop unary)*                      ; + - * / % == != < > <= >= && ||
unary     := ('!'|'-')* ( NUMBER | STRING | call | IDENT ('[' expr ']')? | '(' expr ')' )
comments  := '//' … end of line;  text: Windows-1252, CRLF;  banked payloads are NUL-terminated
```
Usage in the shipped scripts: 262 distinct `FUNC` built-ins, 4 `DIALOG` built-ins (`add_dialog`, `del_dialog`, `del_all_dialog`, `set_dialog_voice` …), **no `CAMERA` statements**, and `ACTION` verbs `give_task` (1,183), `give_order` (346), `stop_all_order` (301), `give_team_task` (109), `stop_curr_task` (21). Every `FUNC`/`DIALOG` name used exists in the built-in table. `ACTION` verbs are resolved separately [S].

### 2.1 Expression semantics (Phase 4B) [C] from the parser/evaluator
The spike's grammar above is **flat** (`unary (binop unary)*`) and is good enough for syntax checks only. Execution must follow the engine:
- **Conditions** (`0x6454E0`, evaluated by `0x6453A0`): `cond := operand [ ('&&' | '||') operand2 ]`. `operand` is `'(' cond ')'` if the next token is `(`, otherwise a whole **math expression** that runs to the closing `)` of the `if`. `operand2` is either a parenthesised cond or the rest of the expression. **At this level both operands are evaluated before `&&`/`||` is applied (no short-circuit).**
- **Math expressions** (`0x647C90`) are converted to **RPN** with a shunting-yard over this priority table (`0x6484B0`):

  | Priority | Operators (token) |
  |----------|-------------------|
  | 6 | token −0x2E [H: `^`/power via CRT `0x7B2719`; used by no shipped script] |
  | 5 | `*` (−0x30), `/` (−0x2F) |
  | 4 | `+` (−0x32), `-` (−0x31) |
  | 3 | `<` `>` `<=` `>=` `==` `!=` (−0x2D…−0x28) |
  | 2 | `&&` (−0x27) |
  | 1 | `||` (−0x26) |

  Operators pop while the stack top has priority **≥** the current one, so all operators are **left-associative**. This is C-like precedence. Errors: "Illegal expression", "Unmatched opening/closing parenthesis".
- **RPN evaluation** (`0x6463F0`): values are typed (1 = int, 2 = float, 3 = string). `int / int` yields a **float** (no integer division). Comparisons and logic yield int 0/1. **Inside a math expression, `&&` short-circuits** (the right operand is not evaluated when the left is 0 / 0.0). **`||` always evaluates both operands.** This matters because operands are often `FUNC(...)` calls with side effects.
- Corpus check: 114 `if` conditions chain ≥ 2 top-level logical operators. 9 mix `&&` and `||`, and none relies on the condition-level split differing from C precedence (checked: no parenthesised first operand followed by mixed operators).

### 2.2 Variables [S]
- Declarations `INT a, b = 1;` (and a single `STRING`). **No `[size]` arrays are declared anywhere, and no `[` occurs outside string literals in any shipped script.** The spike's `IDENT '[' expr ']'` productions are tolerance only, and the Go VM does not need arrays for the shipped content.
- Unknown identifiers are parse errors ("Variable not found ! (%s)", `0x644B10`), so variables are resolved at parse time to slots.
- Scope: no sub-script (`_tactic`, `_finish`, …) uses a variable that is declared only in its main file. Each file's variables are file-local [S]. Shared state passes through built-ins (`get/set_scenario_stage`, bit flags, `*_recno` getters). Whether a `SCRIPT()`-included file keeps its variables between ticks (expected: yes, the AST persists) is part of RT4.4 / Q2.18.

## 3. Execution model [C] driver / [S] semantics
1. **Load:** the scenario step (`scenario_0N.scr`) names the script, which is parsed into an AST once. `SCRIPT("file")` includes are opened during parsing.
2. **Every tick** (mission mode, not paused), the battle/scenario object (`0x471620`) first updates its timers and end conditions, then calls the active script object's `run(0)`.
3. Re-entry: scripts are written as **re-entrant state machines**. They test a stage counter (`get_scenario_stage` / `set_scenario_stage`), use `init {}` for one-time set-up, and `exit` to end the current tick's pass. **Assumption to verify (RT4.4):** each tick re-executes from the top, except that **a `WAIT{…}` whose body has not finished suspends the script there**, and the next tick resumes at the same `WAIT`. The pattern `WAIT{ FUNC("pause_script", 50) }` (a timed pause) and `WAIT{ FUNC("display_title_screen", …) }` support this. The "done" condition is the built-in's return value [S].
4. Sub-scripts: `_tactic.sce` (main mission logic), `_finish.sce` (end conditions), `_des.sce` (description), `_cut_scene_N.sce`. The main script calls them with `SCRIPT(...)` each pass [C] from data.

**Q2.18 (Phase 4B wrap-up) [C] storage / [S] consequence:** all 20 `.SAV` writers are mapped, and none serialises the script-VM object (AST, `INT` variables, `WAIT` position). Script-visible persistent state lives in built-in-backed fields that *are* saved in section 4: the scenario stage (battle `+0x1C5`, `0x65AA20`) and the scenario bit flags (battle `+0x1B5`/`+0x1BD`, `0x472000`/`0x4722A0`), or the per-step 0x1B2-byte records (`0x483B90`, at `+0x19A`/`+0x18A`/`+0x192`). The `pause_script` deadline (`0xA6A254`) is **not** saved. Consequence for the Go VM: after load, the script is re-parsed and starts fresh, re-deriving its position from stage and flags. Whether `init{}` re-runs after load is to be confirmed in RT4.4.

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
- Scenario modes (`SCENARIO_NORMAL/BATTLE/TRAINING/INTERACT_MODE`) are stored as a byte (`0xA48CEF`, used in save section 15) [S].

## 6. Go mapping (preview)
- `script/parse`: the spike grammar promoted to a real parser producing an AST with line numbers.
- `script/vm`: a tree-walking interpreter with **resumable WAIT** (per-script continuation: an explicit program counter per block, not goroutines, for the per-tick `WAIT` suspension). Retail saves do **not** serialise this state (§3, Q2.18 note), so a loaded game re-parses the script and re-derives its position from stage and flags; the continuation lives only in memory.
- `script/builtins`: 407 Go functions registered by name, implemented in priority order of usage (262 used by the shipped missions).

## 7. Validation
- ✅ Grammar: all 35 `.sce` and 18 `unitAI.res` scripts parse; all `FUNC`/`DIALOG` names resolve against the exe's built-in table.
- RT4.4 (user): run Mission 1 with a modified copy of `S1L1_tactic.sce` in a scratch install copy (never the original) that logs a counter each tick before and after a `WAIT`. Confirms the re-entry and resume model. *Alternative without modding:* observe that a `display_title_screen` `WAIT` blocks later statements while the world keeps updating.

## 8. Open questions
Q2.1 (resume semantics, now narrowed to RT4.4), ~~Q2.18~~ (resolved: VM state is not saved, §3 note), Q4.7 (operator −0x2E identity; unused by content), Q4.3 (`argClass` 1/2/3 meaning), Q4.4 (`ACTION` verb table location).
