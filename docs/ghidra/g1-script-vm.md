# g1 - Script VM (Ghidra headless findings)

Scope: Q2.1, Q4.4, Q4.3, Q4.7, Q2.7. All addresses are joan.exe VAs. "thunk" = incremental-link thunk; the real body is named.
Go status: there is NO script VM in internal/ yet (M8 not started; no script/scenario package, grep for `argClass`/`pause_script` finds nothing), so every "GO CHANGE" below is a spec for the new code.

---------------------------------------------------------------------------
## Q2.1 - WAIT resume semantics  -- RESOLVED, CONFIRMED-BY-CODE

ANSWER (the doc's "assumption to verify" in S08 3.3 is WRONG in its first half).
Scripts are NOT re-executed from the top every tick. Every AST container keeps a persistent 1-based **child cursor** (list object: +8 = cursor, +0xC = count; `0x585f20` = current child, `0x63EE20` = advance (returns 0 at end), `0x4B9D40` = reset cursor to 1). A tick calls `root->run(0)`; the root and every nested block resume at their own saved cursor. A child that returns 0 ("blocked") leaves the cursor on itself, so the next tick resumes INSIDE the same nested statement, including inside `if` bodies (the `if` does NOT re-evaluate its condition when resuming). When a block's last child returns 1, the block resets its cursor to 1 and returns 1; the root therefore starts again from the top on the following tick (that is the "re-entrant state machine" behaviour). Whole-script restart happens only by finishing, by `exit`, or on -1.

Return codes of `run`: **1 = done/continue, 0 = blocked (suspend; keep cursors), 2 = `exit` (unwind), -1 = error (reset and abort)** (corrected by i38: `exit` returns -1 through `0x6409D0`; 2 is returned only by `GOTO`, `0x640690`). The root's return value is ignored by `0x471620`.

EVIDENCE
- Driver `0x471620`: after timers, `if (DAT_00a500c2 != 5 && DAT_00a59298 != 2)` then: if battle+0x17==0 -> `(*battle+0x1b1)->vtbl[+0xC](0)`; else `(*(battle+0x27) + 0x186 + (battle+0x1b - 1)*0x1B2)->vtbl[+0xC](0)`. Return value discarded. (If battle+0x17 != 0 and battle+0x1b != battle+0x1f the whole branch below is skipped and `0x41CC80(+0x17,+0x1f,0)` + `0x4D7E70(9)` reload the step: a new script is parsed then.)
- Block run (vtbl+0xC) variants, all the same shape:
  - `0x649060` (script root, class vtable 0x9DA9C8): loop { r = child.run(0); r==-1 -> reset cursor, return -1; r==0 -> return 0 (cursor kept); r==1 -> advance, if none left -> reset cursor, return 1; r==2 -> leave loop, return 1 (no reset here; `exit` itself resets ancestors) }.
  - `0x63F790` (plain `{}` block, type 2, vtbl 0x9DAD34): same, but r==2 -> return 2 (propagates), end -> reset, return 1.
  - `0x63FB80` / `0x63FDE0` (node types 3 and 4, vtbl 0x9DAD70 / 0x9DADAC; both are "run once" blocks - see init below): flag byte at +0x70; if flag set -> `return 1` immediately; r==0 -> return 0; r==2 -> return 2; r==-1 -> reset, -1; end of list -> reset cursor, **set +0x70 = 1**, return 1.
  - `0x648560` (type 0xD, the else-branch/body list): r==0 -> return 0 (keep cursor), r==2/-1 reset and propagate, end -> reset, return 1.
- `if` node `0x6456F0` (type 0xC, vtbl 0x9DB69C... children: [cond, then-stmts..., marker(type 0xD), else-stmts...]): `if (cursor == child #1 /*the condition*/) { evaluate cond (0x6453A0 style: int !=0, float != 0.0 (_DAT_009cf5c4), string via 0x45E110 > 0, 0x1B -> vector compare); advance; if false skip forward to the first type-0xD marker child and continue after it; if true and the next child is the marker, finish with 1 }` then `while (child.type != 0xD) { r = child.run(); r==0 -> return 0 (cursor kept, condition NOT re-evaluated next tick); r==-1 -> reset,-1; r==2 -> reset,2; advance }`, finally reset cursor, return 1.
- WAIT node `0x640370` (type 8 ctor `0x642A10`, vtbl 0x9DAE9C slot +0xC = thunk 0x40709A; parse `0x6404E0`; body may contain only FUNC/DIALOG/CAMERA/ACTION calls (tokens 0x17-0x1A, wrapped in call-statement nodes type 0x14) and assignments (token 0x21, node type 0x12)):
  ```
  if (child_count != 0) {
    if (this[+0x20] == 0) {           // first entry
        for each child: child.run(ctx)  // executes every call once = "kick off", assignments too
        this[+0x20] = 1; reset cursor
    }
    for each child of type 0x14 or 0x12:
        if (child->vtbl[+0x34] ... via 0x644390 == 0) { reset cursor; return 0 }   // some call not finished -> BLOCK
    reset cursor; this[+0x20] = 0; return 1                                         // all done
  }
  return 1
  ```
  So: the WAIT body statements are executed **once** (flag +0x20), and on each later tick (cursor-resume re-enters this same WAIT node) only the **completion predicates** of the calls are polled; the body is not re-run. When all predicates are true the flag clears (so a later pass through the same WAIT, e.g. after the root loops, kicks off again).
- Completion predicate = call node vtbl +0x34. FUNC nodes: `0x6509E0` returns `true` by default (so `WAIT{ FUNC("set_xxx") }` never blocks) and a real test only for these built-in ids:
  `0x12D start_cut_scene_camera -> 0x653A90`, `0x130 start_buy_interface -> 0x653C20`, `0x149 display_title_screen -> 0x65C470 (-> 0x7616F0)`, **`0x14A pause_script -> 0x65C4D0 = (DAT_00A6A254 < DAT_00A500BA)`**, `0x181 show_scenario_brief -> 0x65EEA0`, `0x128 start_cut_scene` and `0x129 start_cut_scene_2` and `0x12E change_camera_in_cut_scene -> 0x65AF50`, `0x186 is_cut_scene_finished -> 0x65F600(0)`, `0x12F is_cut_scene_status_black_screen -> 0x65B0E0`, `0x18E show_letter_interface -> 0x65F950`.
  ACTION nodes: `0x6612E0`: only `give_order` (0x143) blocks, completion = `0x661CA0(unit, orderId)`; all other ACTION verbs return true (give_task/give_team_task/stop_* never block).
- pause_script (id 0x14A) exec: `0x65C4A0`: `DAT_00A6A254 = DAT_00A500BA + arg; return 1`. Done when `DAT_00A6A254 < DAT_00A500BA` (strictly greater clock; `DAT_00A500BA` is the same game-time counter that `0x471620` uses for the end-condition timer at battle+0x73C, its per-tick delta is `DAT_00A500BE`; unit = whatever that counter counts, ms in all evidence). There is one global deadline, not per node: two overlapping pause_scripts overwrite each other. Not saved.
- `exit` (corrected by i33/i38: token 0x15 / node type 9 / run `0x640690` is `GOTO`; `EXIT` is token 0x16, node type 10, run `0x6409D0`, and returns -1, not 2): walks the parent chain (+4) and **resets the cursor of every enclosing container**, then returns 2, which unwinds the whole pass (`if`->2, blocks->2, root loop breaks and returns 1). Next tick restarts from the top of the root (except run-once blocks whose flag is set). Note: `exit` inside a not-yet-finished run-once (init) block resets that block's cursor and does not set its flag, so init restarts.
- init: 48/35 uses are the run-once block classes (types 3 and 4, flag +0x70, set only on complete traversal; `init{}` containing a WAIT suspends mid-init and resumes). The flag lives in the in-memory AST only.

DOES init{} RE-RUN ON LOAD?  strong-inference: YES. No save writer serialises the AST (Q2.18) and `0x41CC80(world, step, ...)` (called from mission start `0x755D80`, restart/continue paths `0x6F3C90`, `0x6B7D50`, `0x720CA0`, and step change in `0x471620`) always builds a brand-new root (`0x63F190` ctor, `operator new(0x70)`) and parses `SCRIPT\SCENARIO\<name><ext>` into battle step record +0x186 (and a second one from record +0xC3 -> the +0x1B1 script). Those callers pass the current DAT_00A58FA7/DAT_00A58FAB for continue/load. Therefore after load: fresh AST, init flags clear, all cursors at 1, script INT variables at their declared initial values; position is re-derived from stage/flags as the doc says. (Not verified which exact caller the load-game menu hits; RT confirmation would be needed only for that.)

GO CHANGE (new package, e.g. internal/script/vm):
1. AST container node = {children []Node; cur int (0-based index, "reset" = 0)}; `Run(ctx) int` with codes {Done=1, Blocked=0, Exit=2, Err=-1}.
2. Block.Run: `for { r := child[cur].Run(); switch r { case Blocked: return 0; case Err: cur=0; return -1; case Exit: (script root) -> return 1 ; (inner) -> return 2; case Done: cur++; if cur==len { cur=0; return 1 } } }`. Run-once blocks: `if done {return 1}`; on end set `done=true`.
3. If.Run: children = [cond, thenStmts..., else marker, elseStmts...]; on cur==0 evaluate cond, set cur to first stmt of chosen branch (skip to after the marker when false; if branch empty finish with cur=0,return 1). Resume at cur on later ticks WITHOUT re-evaluating cond.
4. WAIT.Run exactly as the pseudo-code above (flag `started`; kick-off executes every statement once; poll `Predicate()` of every call child each tick). Implement `Predicate` = true except the 11 FUNC ids listed above and ACTION give_order.
5. Exit: reset cursors of all ancestors (give nodes a parent pointer), return 2.
6. pause_script: global `pauseDeadline = now + arg`; predicate `pauseDeadline < now` (strict). Use the same time base as the end-condition timer (battle clock).
7. On save-load: discard VM, re-parse, run init again (do not serialise VM state).
8. Driver: run each mission tick only when `!paused` (cond: `DAT_00A500C2 != 5 && DAT_00A59298 != 2`; these two globals are mode/state bytes, meaning to be matched by the main agent); pick `+0x1B1` script when `battle+0x17==0` else the current step's `+0x186` script.

---------------------------------------------------------------------------
## Q4.4 - Where ACTION verbs and order/task names are resolved -- RESOLVED, CONFIRMED-BY-CODE

ANSWER
- ACTION verb names (`give_task`, `give_order`, `stop_all_order`, `give_team_task`, `stop_curr_task`, ...) are NOT a separate table: they are ordinary entries of the same 407-entry built-in table at `0xA1A250`, looked up by the shared call-parser `0x643C00` -> `0x661E10` (case-sensitive `strcmp` via `0x7C07B0`, linear scan of 0x197 entries, returns the id; id 0 / not found => "Wrong function name (%s)!"). The only difference between the four call statements is the node class: token 0x17 FUNC -> node 0x643000/vtbl 0x9DB040, 0x18 DIALOG -> 0x6430C0, 0x19 CAMERA -> 0x643180, 0x1A ACTION -> `0x643240` vtbl 0x9DB10C (`ACTION` overrides parse (+0x10 = `0x643D40`), exec (+0x30 = `0x661060`) and done-test (+0x34 = `0x6612E0`)). So `ACTION("give_task",...)` and `FUNC("give_task",...)` both resolve the name identically; ACTION additionally resolves its 2nd argument.
- Ids: `give_order` = 0x143, `stop_all_order` = 0x144 (0x145 = get_curr_order), `give_task` = 0x146, `give_team_task` = 0x147 (the 2 other ACTION verbs just use the id in `+0x20` and are handled in the `0x649920` switch like FUNCs; `stop_curr_task` is not special-cased in the parser).
- Order/task NAME resolution happens at PARSE time in `ACTION` parse `0x643D40`: after the generic parse, for id 0x143 it evaluates arg #2 (the string literal) and stores `short` result in node `+0x22` via `0x4BBBC0` (order names); for ids 0x146/0x147 (give_task, give_team_task) via `0x4E4610` (task names). Runtime exec `0x661060` passes `(short)node+0x22` to `0x661340` (give_order, with args 3..9), `0x6619D0` (give_task), `0x661B40` (give_team_task); 0x144 -> `0x6618F0(arg1)`. Unknown name => id 0 (order) / 0 (task); no error.
  Arg 1 = unit recno (`vector arg #1 +0x10`); the order id is NOT taken from the evaluated string at run time.

TABLES (strcmp, case-sensitive)
give_order (`0x4BBBC0`): COMBO_ATTACK=1, SHOOT=2, JUMP=3, BLOCK=4, MOVE=5, SHIFT=6, MOVE_TO_TARGET=7, MOVE_TO_RELATIVE_TARGET=8, MOVE_ON_TRACK=9, TURN=10, IDLE=11, APPROACH_ENEMY=12, APPROACH_ITEM=13, APPROACH_PLACE=14, FOLLOW_FORMATION=15, FOLLOW_UNIT=16, GATE_OPEN=17, RECRUIT_TROOP=18, DOWN_ATTACK=19, ENERGY_ATTACK=20, RUSH_ATTACK=21, SPECIAL_MOVEMENT=22, anything else = 0.
give_task / give_team_task (`0x4E4610`): ATTACK_PLACE=1, ATTACK_UNIT=2, RECRUIT_TROOP=3, HELP_TROOP=4, FLEE=5, DEFEND_PLACE=6, IDLE=7, TOWER_ATTACK=8, SCOUT=9, FOLLOW_UNIT=10, RETREAT=11, RTS_MOVE_TO=12, RTS_ATTACK_UNIT=13, APPROACH_PLACE=14, LARGE_WEAPON_PUSH=15, RTS_ATTACK_ITEM=17, DEFEND_UNIT=18. Fallback: `_strupr(name)` (in place) then if `strstr(name,"SPECIAL")` hits -> `100 + atoi(name+7)` (shipped scripts use SPECIAL1..SPECIAL5 -> 101..105); else 0. Note id 16 is unused. The 17 named compares happen BEFORE `_strupr`, so they are case-sensitive; only the SPECIALn fallback is case-insensitive (and mutates the token string).
(Ghidra mis-decoded the `_strupr`/`strstr`/`atoi` arguments of the SPECIAL fallback; behaviour above is the straightforward reading of `0x7B1800`/`0x7B1780`/`0x7B15CB` - strong-inference for the exact offset `+7` being `atoi(name+7)`, which matches "SPECIAL" length.)

GO CHANGE: in the parser, after resolving the built-in id, if id in {0x143,0x146,0x147} resolve arg-2 string literal with the two tables above (store on the node); executor passes that id. Keep the shared FUNC/ACTION name table. Add the `give_order` completion predicate (`0x661CA0`, not decoded here) for WAIT.

---------------------------------------------------------------------------
## Q4.3 - argClass meaning -- RESOLVED, CONFIRMED-BY-CODE

ANSWER: `argClass` (table entry +0x38, copied by `0x643C00` into call-node `+0xC`) is the **result value type of the built-in**: **1 = int, 2 = float, 3 = string**. It is not an argument class. The node's result lives in `+0x10` (int/float bits, or pointer to a char buffer for strings); `+0xC` tells every consumer how to read it: the call-statement wrapper `0x643F80` copies `+0xC/+0x10` (case 3 copies the string into an owned 0x191-byte buffer; case 0x1B = 3-int vector copy), the RPN evaluator `0x6463F0` and the comparison node `0x644D80` branch on it (1 int, 2 float, 3 string via strcmp, 0x1B vector), `if` condition `0x6456F0` uses it (int != 0, float != `_DAT_009CF5C4`, string len>0). Default (395 entries) = int.

The 12 entries with class != 1 (id, name, class):
- class 3 (string result, 4): `0x78 get_unit_name`, `0x141 dialog_text`, `0x16B format_string`, `0x16C get_key_string`.
- class 2 (float result, 8): `0xD3 get_game_hour` (stores float of `0x659760`), `0xD4 get_game_minute`, `0x161 unit_dist_to_track`, `0x162 get_unit_cur_track_recno` (stores `(float)int`), `0x168 dist_to_attaching_point`, `0x177 get_item_pos_x`, `0x178 get_item_pos_y`, `0x179 get_item_pos_z`.
- ORIGINAL BUG / quirk: `get_game_minute` (0xD4) is typed float by the table, but its handler does `ftol(fmod(DAT_00A47BB4, 60.0))` (`0x659790`, 0x404E0000 = high dword of 60.0) and stores an INT in +0x10, so the engine would reinterpret int bits as float. It is unused in every shipped script. get_game_hour is stored as float. 
- Shipped use: only `format_string` (34), `get_key_string` (19), `get_unit_name` (2), `dialog_text` (2) of the 12 are used (non-commented); class-2 functions appear only in commented-out lines (`get_item_pos_x/y/z` in S1L1_tactic.sce). So the Go VM needs string-typed results for those 4; class 2 can be float64.

GO CHANGE: give builtin registrations an explicit `ResultType {Int,Float,String}` instead of argClass; default Int; set the 12 above. Expression evaluator already planned as typed (1/2/3); `get_game_minute`: return int (or float, nobody uses it).

---------------------------------------------------------------------------
## Q4.7 - Operator token -0x2E (priority 6) -- RESOLVED, CONFIRMED-BY-CODE for semantics, source character UNRESOLVED

ANSWER: it is **exponentiation (pow)**, not `%`. In `0x6463F0` case -0x2E: int operands -> result type 1: `(int)ftol(pow((double)a,(double)b))`; float operands -> result type 2 `pow(a,b)`. The CRT routine `0x7B2719` is MSVC `_CIpow`/`pow` (handles NaN/Inf/FPU-control-word, uses `log2`/`f2xm1` path, shares callers with the game's `0x602CD0`, `0x428810`, `0x4B8710`). Priority 6 (`0x6484B0`: 0xFFFFFFD2 -> 6, above `* /` = 5), so it binds tighter than multiplication, still left-associative in the shunting-yard (pop while top priority >= current). I did NOT find the lexer table that produces this token (the tokenizer is not among the decompiled `0x63E000-0x64A000` functions that contain the immediate 0xFFFFFFD2; token codes are probably produced from a table I could not locate), so the source character (most likely `^`) is a [H]. There is NO `%` operator at all in the engine's operator table (-0x32 `+`, -0x31 `-`, -0x30 `*`, -0x2F `/`, -0x2E pow, -0x2D `<`, -0x2C `>`, -0x2B `<=`, -0x2A `>=`, -0x29 `==`, -0x28 `!=`, -0x27 `&&`, -0x26 `||`); the grammar line in S08 2 listing `%` is spike tolerance only. String operands for -0x2E: the string comparison branch (strcmp) covers -0x2D..-0x28 only; no string pow.
Unused by shipped scripts. GO CHANGE: implement `^` as right... (left-assoc, priority 6) using math.Pow with int truncation for int operands; low priority; optionally omit.

---------------------------------------------------------------------------
## Q2.7 - Is SCENARIO_TRAINING_MODE reachable? -- RESOLVED (not reachable in shipped content), CONFIRMED-BY-CODE for the mechanism

ANSWER
- Scenario mode values: `0x4CD790` (only caller: built-in `set_scenario_mode` `0x65AAD0`): `SCENARIO_NORMAL_MODE`=0, `SCENARIO_INTERACT_MODE`=1, `SCENARIO_TRAINING_MODE`=2, `SCENARIO_BATTLE_MODE`=3, **any other string = 3**. `0x65AAD0` then calls `0x4CD570(mode)` which stores it as a dword in the per-step record (`record+0x1AE`, 0x1B2-byte records) or at `+0x1C2` when no campaign object; getter `0x4CD510`. The ONLY writer of that field is the script built-in `set_scenario_mode` (reset to 0 by `0x4CCF40`). Nothing in the menu or campaign code sets it.
- Shipped scripts only ever call `set_scenario_mode` with `SCENARIO_NORMAL_MODE` or `SCENARIO_BATTLE_MODE` (one commented-out `SCENARIO_INTERACT_MODE`, in S2L1/S3L1 `_tactic.sce`); `SCENARIO_TRAINING_MODE` does not occur in any `.sce`. There is no menu entry that selects a training scenario. So training mode (2) is unreachable in the retail game; it is a dormant engine feature.
- Effect of mode 2 (what the code would do): `0x471620` uses ONE countdown (battle+0x304, ms) instead of the 4x5 timers at +0x2B4 (the timers decrement by `DAT_00A500BE`, clamping at 0); `0x42E040` (unit state change) refuses the state change while byte `DAT_00A48CEF == 2`. `DAT_00A48CEF` is a separate byte that is read in 14 places (HUD / selection / `0x4857C0`, values 0,1,2,4,5 choose a UI variant) but has no direct writes in the xref list (presumably it is filled from the scenario mode / save section 15).
- Mode 3 (BATTLE) for unknown strings means a typo in a script string silently selects BATTLE.
GO CHANGE: implement `set_scenario_mode` with the string table above (unknown -> 3); store as int per step; scenario mode 2 behaviour is optional (nothing reaches it). Nothing in the menu should expose training.

---------------------------------------------------------------------------
## NEW DISCOVERIES / DOC CORRECTIONS
1. S08 3.3 assumption "each tick re-executes from the top, except WAIT resumes" is wrong: ALL containers have persistent cursors; nested statements resume where they blocked; the `if` condition is not re-evaluated on resume; the root restarts from the top only after completing or after `exit`.
2. WAIT executes its body statements ONCE (state byte +0x20) then only polls per-call completion predicates; most built-ins have an always-true predicate, so `WAIT{FUNC("x")}` is a plain statement. The blocking built-ins are only the 11 FUNC ids + `give_order` listed in Q2.1.
3. `pause_script(n)`: one global deadline `0xA6A254 = clock(0xA500BA) + n`, done when `deadline < clock`.
4. `argClass` = result type (1 int, 2 float, 3 string), not an argument class. S08 1/8 text should be changed accordingly.
5. ACTION verbs are in the same built-in table; order/task name -> id resolution is at parse time (`0x4BBBC0`, `0x4E4610`), `SPECIALn` = 100+n.
6. Operator -0x2E is pow; no `%` operator exists in the engine's evaluator; the doc grammar's `%` is not supported by the original.
7. `init{}`: run-once block classes (types 3 and 4) keyed by an in-memory flag; re-runs after any re-parse (load/continue).
8. `get_game_minute` is mistyped float with an int result (original quirk, unused).
9. Training mode unreachable; mode value unknown strings -> BATTLE.
10. Run codes (1/0/2/-1) and node-type numbers are available above for the Go AST design: node types: 1 root, 2 block, 3/4 run-once blocks, 5/6/7 = decl nodes (INT/..., run returns... not decoded), 8 WAIT, 9 GOTO, 10 EXIT (corrected by i38; this line said "9 exit"), 0xB/0xC.. `if`-related (0xC if, 0xD else marker), 0x12 assignment stmt, 0x14 call-statement wrapper, 0x15-0x18 FUNC/DIALOG/CAMERA/ACTION, 0x1A SCRIPT(...) include, 0x1B expression. (Type numbers for 5/6/7/0xB/0xE/0xF/0x10/0x11/0x13 were not individually decoded.)
