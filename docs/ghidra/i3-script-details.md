# i3 - Script VM details (Ghidra headless)

Addresses are joan.exe VAs. Caveat: the game-data volume was unmounted during this pass, so the "most used in shipped scripts" ranking (task 6) could not be counted; the 8 built-ins below were chosen from doc usage and checked against the original handlers.

## 1. `exit` inside a SCRIPT("file") include  -- CONFIDENCE: medium-high (C for the include node, S for exit's chain)
ANSWER: it ends ONLY the included script's pass; the parent continues with its next statement.
EVIDENCE
- Include node vtbl `0x9DB1C8` (+0x10 parse = `0x645DE0`, +0xC run = `0x645D40`). Parse `0x645DE0` looks up an already parsed script by name (`0x648C50`, refcounted cache) or parses a new root (`0x63F190`, class vtbl `0x9DA9C8`) and stores its handle at node+0x14.
- Run `0x645D40`: `r = includedRoot->run(ctx)` (root run = `0x649060`); stores r in node+0x10; returns **1 for r==1, r==-1, r==2 and other values; 0 only for r==0**. The root `0x649060` maps r==2 to "return 1" (loop break, no reset). So exit's code 2 never propagates through the include.
- `exit` (corrected by i38: `0x640690` is `GOTO`; `EXIT` is `0x6409D0`, returns -1, and the include run maps every non-zero result to 1, so the conclusion holds) walks the parent chain (+4) to the top of ITS tree; the included root is created standalone (parent 0), so only the included script's containers are reset.
- Corollary: the cache is shared by name and refcounted, so two SCRIPT("x") sites share ONE AST and cursor state.
GO SPEC: Include.Run: `r := root.Run(); if r == Blocked {return Blocked}; return Done`. Exit inside the include resets only the include's containers. Share one parsed tree per script name (or accept per-site copies; no shipped script depends on it as far as known).

## 2. Scenario flag banks, random_number
Handlers (dispatcher `0x649920`): ids 0x115 set_scenario_bit_flag `0x65A870`->`0x472000`; 0x116 get `0x65A8A0`->`0x4720D0`; 0x117 set_scenario_event_bit_flag `0x65A8D0`->`0x472150`; 0x118 get `0x65A900`->`0x472220`; 0x119 reset_scenario_event_bit_flag `0x65A930`->`0x472540`; 0x11A..0x11D = _2/_3 pairs (same shape, not decompiled; banks assumed +0x192/+0x196).
ANSWER (CONFIDENCE C for banks 1/event1/backup/restore, S for _2/_3):
- Per scenario step record (stride 0x1B2, `battle+0x27` base, index `battle+0x1B`-1) four 32-bit dwords: +0x18A scenario bit flags, +0x18E event flags 1, +0x192 event flags 2, +0x196 event flags 3. When `battle+0x17 == 0` (no campaign step) the same four live at `battle+0x1B5/1B9/1BD/1C1` (= `0xA59145/49/4D/51`).
- Bit index is **1-based**: bit = `(idx-1) & 31` (shift masked to 5 bits: idx 0 -> bit 31, idx 33 -> bit 0). Bank is 32 bits, not 64.
- set(idx, v): `new = old & ~(1<<b) | ((v & 0xFF) << b)`. v is NOT normalised to 0/1 (v=2 would set the neighbour bit; v=0/1 normal). Returns **1**.
- get(idx): `(old >> b) & 1`, returns int 0/1.
- reset_scenario_event_bit_flag: clears **event bank 1 only** (the +0x18E dword) to 0; returns 1. No args.
- backup_bit_flag (0x123 `0x65AB90`): copies the step's **all four dwords** into the global save slot `DAT_A58F97/9B/9F/A3`; restore_bit_flag (0x124 `0x65ACA0`) copies the four back. Returns 1. One slot, not per script.
- set_scenario_stage (0x11E) / get (0x11F): step record `+0x19A` (no campaign: `DAT_A59155`); set returns 1.
- random_number(n) (id 1): `0x651010` -> `0x590540` on the **gameplay RNG instance 0xA45FA8** (the sim RNG, same one AI/combat use): `s = s*0x015A4E35 + 1` (u32, state at obj+0x7A); `r = (n * ((s >> 16) & 0x7FFF)) >> 15` (signed int mult/arith shift). Range 0..n-1 inclusive-exclusive; n=0 -> 0.
GO MISMATCHES: (a) Go uses 0-based 64-bit banks and errors on idx out of range: use 1-based, `(idx-1)&31`, uint32, setter `old&^bit | uint32(v&0xFF)<<b`, never error. (b) Go setters return 0; original returns 1 (matters in `x = set_...()`). (c) backup/restore in Go only handle Flags; must copy all four dwords. (d) Go reset matches (Event[0]). (e) Host.Rand must be the sim LCG instance (0xA45FA8), formula above.

## 3. Blocking FUNC ids and the give_order predicate
WAIT body: call statements are kicked off once, then `call->done()` polled each tick (`0x6509E0` for FUNC, `0x6612E0` for ACTION; default true).
| id | name | done when |
|---|---|---|
| 0x12D | start_cut_scene_camera | `0x653A90`: scan units list (`DAT_A45F3E+0x7A`, count +0x72): while any unit with +0x43 !=0 && +0x60 !=0 and `0x428AA0()` != 0 exists and `ctl+0x744 (cutscene-active byte)` is set -> false; otherwise runs a cleanup (resets camera/hero heading) and returns true |
| 0x130 | start_buy_interface | `*(byte)(buyUI+0x10) == 0` (`0x653C20`/`0x6C9040`): interface closed |
| 0x149 | display_title_screen | `*(byte)titleObj == 0` (`0x7616F0`): title finished |
| 0x14A | pause_script | `DAT_A6A254 < DAT_A500BA` (strict) |
| 0x181 | show_scenario_brief | `*(byte)briefObj == 0` (`0x4303D0`): brief closed |
| 0x128, 0x129, 0x12E | start_cut_scene, start_cut_scene_2, change_camera_in_cut_scene | `0x65AF50`: `cutState (0x65AFB0 = obj+0xF) == 0 \|\| == 2 \|\| DAT_A5D3C0 != 0` (skip flag) |
| 0x186 | is_cut_scene_finished | `0x65F600(0)`: `!(ctl+0x744) && !cutsceneObj+4` (both bytes 0) |
| 0x12F | is_cut_scene_status_black_screen | `0x65B0E0`: `cutsceneObj+4 == 0 \|\| cutState == 7` |
| 0x18E | show_letter_interface | `*(byte)(letterUI+8) == 0` (`0x6E0A90`): letter closed |
ACTION give_order (0x143) `0x661CA0(unit, orderId)`: true if unit invalid or `unit+0x2A1` (current order) == 0; if `cutState` in {0} or {6,7,8 and DAT_A5D3BF == 0}: if current order id (`order+0x1D`) == orderId -> `0x4BB660(unit)` (finalise) and return TRUE; else scan the order queue (`0x417AD0` count, `0x484570(i)` records, first int = id) for orderId and, if found, `0x4BAEE0(i)` (promote/run) and return TRUE. Otherwise returns `!0x4BB8D0(orderId)` i.e. done when orderId is neither the current order nor in the queue. (The first branch is a cutscene "skip" shortcut: during a skippable cutscene the order is force-completed.)
GO SPEC: Predicates map for the 11 ids with these conditions; the cutscene/UI ones need host booleans (`CutsceneActive`, `CutState`, `SkipFlag`, `BuyOpen`, `TitleBusy`, `BriefOpen`, `LetterOpen`); until UI exists host returns "done" immediately so scripts progress. give_order: `done = !(curOrder==id || queued(id))` plus the skip shortcut.

## 4. RTS edge-scroll corner angle  -- CONFIDENCE: C (disasm re-read)
ANSWER: i2's formula is right, its prose 33.7 deg is wrong. Re-read at `0x4466EB..0x446774`: rect (0,0,W,10); `vx = cx - W/2` (int, W/2 via CDQ/SAR), `vy = -cy - H/2`; `atan2(vy, vx)` (`0x40AB14`, pushes x then y, so atan2(y,x)) `+ [0x9CFF34]=0x3FC90FDB=1.5707964`; `FCHS` -> theta = -(atan2 + K). Other edges use `0x9CFF28 = 0x400BA058 = 2.18166` (left) and `0x9CFF24 = 0x3F75BE0B = 0.96032` (right), same vx/vy form. Values are consistent; speed `ftol(ctl+0xED/2500*35+5)`, `pos += dt*speed*dir/10`.
Top-right pixel (1024,0) hits the top rect first: v=(512,-384), atan2=-0.6435, theta = -(-0.6435+1.5708) = -0.9273 rad = **-53.13 deg** (forward vector rotated clockwise towards the right). Right-edge centre theta = +0.0225; right-edge top (1024,10) = -0.304 rad (-17.4 deg). 33.7 deg = atan(2/3) matches none of these. Go: keep the constants, no change if rts.go uses the table; assert 53.13 in a test for the top-right pixel.

## 5. RTS exit/reset and stored groups  -- CONFIDENCE: medium (no clearing found; not every writer of +0xF9 xref-audited)
Groups: counts `ctl+0xF9+g`, ids `ctl+0x105+g*400` (g 1..9; assign `0x418310` accepts 1..9). Checked: `0x42DE70` (controller reset), `0x42DF50` (leave mode), `0x4404C0` exit path, `0x451430` (clear selection: only un-highlights all 10 lists and zeroes +0x1237/+0x1238; it does NOT zero any count), `0x43F7C0`, `0x42A770`, `0x43C500`, `0x42D1D0`: none writes the group counts. ANSWER: reset/exit does NOT clear Ctrl+digit assignments; they persist in the controller across RTS exit, mission teardown and load for the process lifetime. Stale ids are tolerated (validity test `0x428B70` before use). Matches Go's current "groups kept" comment; consider also keeping them across `Reset()` as it does (only clear on new process). Residual risk: an xref audit of +0xF9 writers (not done) could still find a constructor-time memset.

## 6. Core built-in spot checks (Go: internal/gameplay/script/core.go)
OK: random_number exclusive range; load_unit/add_unit (2 args: code, nation; return recno, 0 on failure `0x655200`); set_scenario_mode string table; set_scenario_stage/get semantics (value store); pause_script (deadline = clock+arg, return 1, strict `<`); give_order arg1=unit, arg2 name resolved at parse.
MISMATCHES
1. Flag built-ins (see 2): 1-based/32-bit/return 1/backup of 4 dwords.
2. set_unit_pos (0x58, `0x6554F0`): returns the unit recno on success, 0 if unit invalid (`0x428B70`); Go returns 0 always. Args: (unit, x, y, z).
3. set_unit_dir (0x59, `0x655590`): returns 1 if unit valid else 0 (Go 0). Stores `deg * 0.0174533` (`0x9CF884`=0x3C8EFA35) as heading via `0x4FF870` (unit+0x1A) and raw `deg` as float at unit+0x1E (`0x50ABD0`).
4. get_unit_dir (0x5B, `0x655680`): `ftol(unit+0x1A)`, i.e. the heading in RADIANS truncated to an int (0..6), not degrees; 0 if the unit is invalid. Go's `Int(int(UnitDir))` is only right if the host returns radians; the Host doc says degrees (SetUnitDir takes deg) - make UnitDir return the +0x1A radian value.
5. search_for_unit (0x35, `0x6517C0(unit, p2..p7)` -> `0x54B480`): original passes SIX parameters after the unit (script args 2..7, missing ones filled with defaults); returns 0 if unit invalid (`0x428B70`). Go only reads (unit, filter string, range); extra optional args are dropped. Arg order beyond 3 not decoded (disasm needed).
6. Setters generally (`set_unit_mode`, give_task, stop_*): not individually re-verified this pass.
