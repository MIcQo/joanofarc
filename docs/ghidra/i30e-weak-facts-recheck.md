# gaps_E: re-verification of weak facts in docs/ghidra/FACTS.md

Method: text dump via `dq.py` (f / x / callers / g), raw x86 via `dis.sh` where x87 or `__ftol` arguments mattered, and raw data bytes read from the private exe copy that `dis.sh` creates (`$TMPDIR/joa-dis/joan.exe`, read-only PE section lookup) for tables the dump does not carry. Shipped `Resource/GAMEPLAY.RES` was read (read-only) for runtime values of loader-written globals. No live Ghidra session was needed.

Verdicts: CONFIRMED (can be promoted to [C]), REFUTED (doc line wrong or materially incomplete), PARTIAL (the named sub-claim settled, remainder still weak), STILL OPEN (with the blocker), NOT ATTEMPTED (listed so nothing is skipped silently).

Line numbers are FACTS.md line numbers as printed by the selection awk.

## 1. Weak facts (confidence column not plain C)

| Line | Fact (short) | Verdict | Evidence | Corrected value / Go impact |
|---|---|---|---|---|
| 22 | init{} run-once, 0x41CC80 re-parse callers | PARTIAL | `callers 0x41CC80` = 0x471620, 0x70ACB0, 0x6F3C90, 0x6B7D50, 0x755D80, 0x52F930, 0x720CA0, 0x70A370 | Caller list in the doc is short by three (0x70ACB0, 0x52F930, 0x70A370). Flag +0x70 lifetime not re-read. No Go impact. |
| 23 | AST node type numbers | NOT ATTEMPTED | - | Needs the per-vtable ctor walk again. |
| 28 | give_task names -> ids, SPECIAL atoi offset | CONFIRMED | 0x4E4610: strcmp chain ATTACK_PLACE=1 ... RTS_ATTACK_ITEM=0x11, APPROACH_PLACE=0xE, LARGE_WEAPON_PUSH=0xF, DEFEND_UNIT=0x12; tail `FUN_007b1800(p,"SPECIAL")` then `FUN_007b15cb(param_1 + 7) + 100` | SPECIALn = atoi(name+7)+100, only when the name contains "SPECIAL"; otherwise 0. |
| 31 | token -0x2E = pow, source char '^' | CONFIRMED | Token table at 0xA214C8, 8-byte entries {char*, i32}: `0x9DBB44 "^" -> -46 (0xFFFFFFD2)` | Char is '^' by table, no longer inferred. |
| 34 | operator string table, '^' adjacency | CONFIRMED (address corrected) | Strings start at 0x9DBB14 (':'), not 0x9DBB28 (that is '&&'). Lexer table 0xA214C8: + -50, - -49, * -48 (string 0x9D36EC), / -47, ^ -46, < -45, > -44, <= -43, >= -42, == -41, != -40, && -39, \|\| -38, ( -37, ) -36, { 4, } 5, = 6, ',' 7, ':' 8, newline 9 | '*' is in the same table (not "matched separately"). No Go impact if the Go lexer already maps '^' to pow. |
| 35 | exit inside SCRIPT include | NOT ATTEMPTED | - | Exit chain needs 0x645D40/0x648C50 re-read. |
| 36 | scenario flag banks _2/_3 | NOT ATTEMPTED | - | - |
| 45 | search_for_unit arg order | CONFIRMED | 0x6517C0 forwards 6 args to 0x54B480(this=unit, char* filter, int range, int fromLeader, place, int angA, int angB): `if (param_3 == 0) param_3 = 0x640`; `param_4==0 \|\| leader==0 \|\| leader==self` -> centre on self else on leader; `param_2[1]=='P'` uses `0x456ca0(param_5)`; `param_6 < abs(ftol(0x505960(..)))` skip; `param_7 < abs(ftol(0x505B50(..)))` skip | Same as plain-C line 347; line 45 is superseded. Example call in 0x544CB0: `("E",3000,0,0,10,0x41)`. |
| 47 | CreateUnit 0x558A60 | NOT ATTEMPTED | - | - |
| 50 | skip flags A5D3C0/A5D3BF have no writer | CONFIRMED | `x 0xA5D3C0`: READ only (0x65AF50, 0x65F600, 0x660E60); `x 0xA5D3BF`: READ only (0x661CA0) | No absolute-address writer. (Object-relative writers on 0xA5D380 cannot be excluded by xref.) |
| 52 | is_all_attached / is_unit_parked / get_item_rotation | CONFIRMED | 0x656BB0: mask 'M'=1 'F'=2, loop `type+0x1AD` slots with `(type+0x1B9)[i] & mask`, occupant `engine+0x378[i] < 1` -> 0, stale ref -> zero +0x378/+0x37C and return 0, invalid engine -> -1, also 0 if `engine+0x38C == 0`. 0x65D560: `length < 10.0 (0x9CFC20)` and `0x427D60(unit+0x1A - slotDir) < 0.1` (0x9D7270 is a double 0.1). 0x653000 -> 0x5059B0 -> `0x505A00(0x425D20(arg) + 0x56)` then `__ftol` | is_unit_parked reads unit+4 (engine recno) and unit+6 (slot, 1-based, must be <= engine+0xC2). get_item_rotation result is truncated to int. |
| 56 | one-arg end_cut_scene reads saved EDI | STILL OPEN | - | Needs a runtime capture; static code cannot give the EDI value. |
| 63 | mode roles (12, 13) | NOT ATTEMPTED | - | - |
| 66 | mode graph | NOT ATTEMPTED | - | - |
| 68 | deactivate/activate | NOT ATTEMPTED | - | - |
| 71 | sys+0x18 always 1 | PARTIAL | `x 0xA500A0`: one absolute READ (0x5F703F in 0x5F6C00), no absolute write; 0x499960 picks `0x58A830(500,500,0,..)` when `+0x18 != 0` | "No other writer" still rests on this-relative stores; not provable from xrefs. |
| 82 | no timeBeginPeriod | CONFIRMED | No "timeBeginPeriod" in strings.tsv, functions.tsv, xrefs.tsv or any decompile | Real granularity still needs a runtime measurement. |
| 84 | frame dt = timeGetTime diff, >1000 -> 1000 unsigned | CONFIRMED | 0x499960: `+0x2E = local_30 - local_28; if (1000 < (uint)+0x2E) +0x2E = 1000;` 0x591050 is a bare `timeGetTime()` | Also `DAT_00A3A30C != 0` forces dt = 0x21 (already in line 73). |
| 88 | k at sys+0x40 has no reader | CONFIRMED (xref level) | `x 0xA500C8`: no xrefs at all. dis 0x499CBB: `fild dt; fmul [ecx+0x44]; call __ftol; mov [edx+0x36]` (uses +0x44, not +0x40) | Go may keep ignoring k. |
| 119 | guard states 0x18 / 0x1A | PARTIAL | 0x4352F0: state 0x1A branch gated `180.0 < param_3`; `body+0x21C/+0x220 = unitvec * (param_2 * 0x578)` | param_2 is the caller's "moving"/class integer (0x432D30 passes iVar11, 0x4343E0 local_88); its range per controller not re-read. |
| 120 | J controller 0x432D30 | PARTIAL | 0x433AF0: axis centred -> -1.0; x==0,y<0 -> 90.0; x==0,y>0 -> 270.0; else angle of (dx,-dy) | Angle source confirmed; gait-code table not re-read. |
| 128 | Open h1 list | STILL OPEN | - | See 161 for the ease step. |
| 133 | mounted move 0x43D7A0 | NOT ATTEMPTED | - | - |
| 134 | mounted turning 0x43DAB0 | NOT ATTEMPTED | - | - |
| 139 | Open i1 list | PARTIAL | Stop skid: 0x4533E0 `fVar3 = 0x590660()` (rand15 * 3.051851e-5, 0..1); `if (STOP_CC < r) actions 0x47 (hero) + 0x3F (horse) else 0x48 + 0x3E`; 0xA3CCE4 is loaded from key "STOP_CC" (0x51C680) and GAMEPLAY.RES has `[STOP_CC]0.3`. rand(FELL_DUR): dis 0x5020C3 `push [0xA3CC88]; mov ecx,0xA45FA8; call rand` | Skid: 70% -> 0x47/0x3F, 30% -> 0x48/0x3E (only for mount actions 9/0xB; 0xA/0x10 go to 0x43 + 1). FELL range is [0, FELL_DUR). Servo force line, axis range, button table still open. |
| 144 | camera slots, slot 1 role | NOT ATTEMPTED | - | - |
| 147 | follow camera, no lag | CONFIRMED | 0x563A20: pose read, `0x4FEDB0(pos)`, `z += 50.0 (0x9CFC18)`, pitch 0.19198622 / 0.2617994, dist 187.5 for both branches, written straight back with 0x423EC0 | Pitch is written only when `DAT_00A5B9F8 != 3`. No smoothing in this function. |
| 149 | yaw follow, semantics of a | CONFIRMED | 0x4352F0: `a<180 ? a-90 : 270-a`, `* dt * 3.4906585e-5`, wrap +-pi. 0x433AF0 gives a = 90 for stick forward, 270 for back, -1 centred | a = movement angle in degrees, 0 right, 90 forward, 180 left, 270 back. Drift is zero when moving straight forward or back, +-90 deg/s-equivalent at pure strafe. |
| 160 | ',' '.' not read in action mode | STILL OPEN | `callers 0x447740` = 0x440B30 only (RTS controller); formula `h +-= dt_ms * 0.15 * 0.017453292` confirmed | Conflicts with plain-C line 150 (manual yaw ',' '.' in 0x42BCD0 via hold-ramp). One of the two is mislabelled; needs the key-id read sites of ids 0x32/0x33 enumerated. |
| 161 | shift-centre ease | CONFIRMED | 0x436190: `ctl+0x74` 0/1 -> 2, `ctl+0x75 = heading`. 0x4384E0: `0x5773E0(h/0.017453292); 0x5773E0(ctl+0x75); 0x5773E0(0x42200000)`; when `0x577A20` reports reached and `ctl+0x74 == 1` -> 0 | 0x577A20 snaps when within the step, else steps toward the target by the shorter way (compare against 0.5 turn). Step value 40.0 confirmed; unit is degrees (h is divided by rad-per-deg first). |
| 168 | initial FPS pitch 0 | PARTIAL | 0x563A20 skips the pitch write when `DAT_00A5B9F8 == 3`; ctor 0x616D50 zeroes +0x10/+0x14/+0x18 | "Nothing else writes slot-0 v_dir in FPS before mouse input" not exhaustively audited. |
| 172 | RTS command points never spent | CONFIRMED | `x 0xA5B9F0`: writes 0x41CB37 (profile load), 0x456971 (set MAX), 0x522B24/0x522B3D (add XP, cap); reads 0x522B1B/0x522B2A, 0x720F5A. No subtracting writer | GAMEPLAY.RES `[MAX_COM]2000`. |
| 178 | RTS terrain follow | PARTIAL | 0x445990: `z += (h - z) * DAT_00A500BE / 1000.0`; `+ 40.0 (0x9CFF38)` lift; `obj+8 == 1` test; probe span +-1000.0 | Probe filters still unread. |
| 182 | minimap click | NOT ATTEMPTED | - | - |
| 188 | right-click kinds 6/7/8 | PARTIAL | 0x44AC60 writes kinds 0, 1, 2, 4, 6, 7, 8, 9, 10, 0xB | Kinds exist; the conditions for 6/7/8 not re-read. |
| 191 | Open h4 | STILL OPEN | - | - |
| 198 | Ctrl+digit groups persist | STILL OPEN | - | Needs every writer of ctl+0xF9.. enumerated (this-relative, not xref-searchable). |
| 207 | speed mods | CONFIRMED (address corrected) | Code is in 0x4F0B50, not 0x52DAA0 (`g a3cc70` hits only 0x4F0B50:156 and the loader). Lines 122-158: dex bonus `((min(dex,MAXDEXS)-MINDEXS)/(MAXDEXS-MINDEXS) + 1.0) * speed` when `dex > MINDEXS`; `if (unit+0x102 != 0) speed *= AI_MOVE`; `speed *= 1.3`; then, when 0x428B70 reports no valid ref: `unit+0x22 >= 3 -> *1.8 (0x9D7498)`, `== 2 && speed < 20.0 -> *1.4 (0x9D7494)` | Dex source: if 0x44A660()==0 and the unit has a leader (0x4216D0) the LEADER's dex is used, otherwise own. GAMEPLAY.RES `[AI_MOVE]1.2`, `[MINDEXS]30`. |
| 209 | gravity, tolerances | CONFIRMED (constants) | 0x6A45A0:957 `-9.81 (0x9DD75C) * g_level`; 0x9DD760 = 0.0015f, 0x9DD768 = 0.021691974f (=1/46.1) | 0x9DD768 is the world-units-to-metres factor, not a tolerance. Ground clamp helpers still unread. |
| 210 | wall slide | PARTIAL | 0x6A9570 constants: 0.2f (0x9CFBB4), 46.1, 2.0, 3.0, 180/360, rad-per-deg, limit `_DAT_00A6A4E8` with 2.0 divisor; 0x9DD780 is a double 0.021691974687620966 and 0x9DD770 a double | Loop structure not re-read. |
| 212 | waypoint arrival radius | REFUTED (resolved) | 0x52DAA0:403-432, see Refuted R1 | Radius table differs from the doc. |
| 224 | knock-back slot | CONFIRMED | 0x6B12A0: `+0x236..+0x23E = vec; +0x242 = start; +0x24A = start+dur; +0x246 = (float)dur; +0x24E(short) = 0; 0x6AD980(*this,1)`; callers 0x68EE50, 0x6A45A0 | Setter fully confirmed; consumer in 0x6A45A0 not re-read. |
| 229 | projectile families, TL use | PARTIAL | 0x5133E0:427 `param_5 += (float)0.1 (double 0x9D7270)`; six 0x496D40 call sites | TL use not re-read. |
| 232 | footprint lookup | CONFIRMED (lookup) | 0x4A2B20: `if (id != 0) for i<count: rec[i*0x34+0]==id \|\| rec[i*0x34+4]==id` | Record fields beyond +0/+4 still S. |
| 234 | capped servo 0x6B1D80 | NOT ATTEMPTED | - | Force line needs the 0x6A5472-0x6A5916 block in disassembly. |
| 239 | LD_FM_DT role | PARTIAL | `x 0xA3CC74`: readers 0x4FA0F0, 0x45DE50, 0x4BE770, writer 0x51C680 key "LD_FM_DT" (int, atoi). GAMEPLAY.RES `[LD_FM_DT]160000` | 160000 = 400 units squared. Role in each reader not re-read. |
| 246 | RTS_MOVE_TO arrival gate | REFUTED (resolved) | dis 0x545F82-0x545F9C, see Refuted R2 | The "mangled" gate is a height check. |
| 248 | LARGE_WEAPON_PUSH completion | CONFIRMED | 0x535020: `0x65DDB0(u) <= REACH_DT` -> `+0x388=0, +0x384=0, +0x380=-1`, 0x528300, 0x50A480(0,0,0,0), 0x65B9B0, stop orders | Slot geometry (0x657110/0x657240/0x657370) still unread. |
| 253 | order executor table | NOT ATTEMPTED | - | - |
| 254 | team propagation | NOT ATTEMPTED | - | - |
| 273 | citizen FOLLOW_UNIT / wander | NOT ATTEMPTED | - | - |
| 276 | AUTOBOW / BATTERRAM handlers | PARTIAL | 0x533370 task 0 -> 0x544CB0: `search("E",3000,0,0,10,0x41)`, state "ATTACK"/"ACTIVE", `-10 < 0x652F80(u,e) < 10` -> `0x544E00(u,1,e)` else clear +0x2D7 | Search carries angle limits 10 and 65 (args 6, 7) that the doc line omits. Other sub-handlers not re-read. |
| 277 | LARGE_WEAPON_PUSH slot choice | CONFIRMED | 0x535020: `task_para(2)==0` -> pickSlot "M" (0x9D006C) then fallback "F" (0x9D0068) which also sets `unit+0x2AE = 1`; non-zero -> "F" then fallback "M" setting `+0x2AE = 0`; slot cached at +0x380 while != -1; `0x661340(u,7,10,0,x,y,z,0,10000)` then `0x657670(u,w,kind,REACH_DT)` | Fallback rewrites the stored preference byte. |
| 283 | INVC_DUR / FELL_DUR | REFUTED (offset) | 0x501190:483-490, see Refuted R4 | Gate is unit+0x104 > 3, not +0x208. |
| 287 | stand-up delay | CONFIRMED | 0x501190:484-487 `+0x1D1 = FELL_DUR/5 + rand(FELL_DUR)`; rand 0x590540 = `n * ((seed*0x15A4E35+1) >> 16 & 0x7FFF) >> 15`; GAMEPLAY.RES `[FELL_DUR]2500` | 500 + [0, 2500). |
| 295 | potions, Green/Yellow inert | PARTIAL | 0x6D8AC0 handles only item types 0x15 (0x50B4F0), 0x17 (0x50BA00), 0x19 (0x50BCD0), twice (two use paths) | Inertness of 0x16/0x18 across the whole binary not proven. |
| 299 | morale drop/base | CONFIRMED (code) | 0x4FE8C0 matches the doc exactly: `drop = 0x497E10(0x13, leaderRecno); if 0 return; floor = 0x497E10(0x12,..); if floor < morale return; if new < floor morale = floor; else clamp(new,0,100)` | Equipment data values still unread. |
| 304 | knock-down lock | CONFIRMED | Same lines as 287; `(3 < unit+0x104) && (+0x1DD < INVC_DUR) -> +0x1DD = INVC_DUR`; `x 0xA3CC88` readers only in 0x501190 | GAMEPLAY.RES `[INVC_DUR]6000`. |
| 308 | unit +0x2E, crew fields | CONFIRMED | 0x653640: recno 0 -> every unit `+0x2E = v`; else unit and each valid member of `unit+0x33` (count char +2, i16 recnos from +3). Crew fields per 0x535020 / 0x656BB0 | - |
| 349 | citizen flee operand order | CONFIRMED (closed) | dis 0x54561A-0x545626 (`de f9`), see Refuted R3 | Go civil.go already matches; line 349 is stale. |
| 350 | is_died / is_in_danger | CONFIRMED | 0x653C60 `+0x215 == 0x2A`; 0x652A40 -> `0x4FD980(0)`; 0xA3CD24 loaded from section "DANGER" key "INDANGER" (0x51C680:353-356), GAMEPLAY.RES `[INDANGER]0.2` | Runtime value 0.2. |
| 351 | get_distance / get_rotation | CONFIRMED (code) | 0x65B800: invalid -> -1, else `__ftol(length(pos - (x,y,z)))` (3-D, truncation). 0x652EE0: both valid -> `__ftol(0x505960(target))` else 0 | Sign convention against Go axes is a Go-side check, not a binary question. |
| 352 | scenario count timers | STILL OPEN | Absolute xrefs: writes only in setters (=0) and reset 0x65F6A0; reads in 0x704810 `(DAT_00A591CC - DAT_00A59171/1000)/60` and 0x6DF180, 0x734A30 | Incrementer is object-relative (not found by xref); needs a pointer-offset search or runtime watchpoint. **Correction 2026-12-13 (i55 Q6):** settled; the object-relative incrementer is 0x4CD5D0 (counters at 0xA58FA7 + 0x1CA/0x1CE/0x1D2). See [i55](i55-open-rules.md). |
| 374 | sec18 residue | NOT ATTEMPTED | - | - |
| 380 | CONFIG fields | NOT ATTEMPTED | - | - |
| 381 | CONFIG +0x98.. | NOT ATTEMPTED | - | - |
| 383 | CONFIG remaining defaults | NOT ATTEMPTED | - | - |
| 386 | sec6 news array | PARTIAL | 0x4830B0 `0x5872E0(rec,0x52)` | Element size confirmed; body fields not validated. |
| 389 | sec18 territory record | NOT ATTEMPTED | - | - |
| 417 | fog colour | NOT ATTEMPTED | - | - |
| 423 | other planes | NOT ATTEMPTED | - | - |
| 426 | RS 0xF dead | NOT ATTEMPTED | - | - |
| 427 | ZBIAS / GL scale | STILL OPEN | - | GL polygon-offset scale is a port decision, not in the binary. |
| 428 | D3DRS numbers | NOT ATTEMPTED | - | - |
| 429 | draw order | NOT ATTEMPTED | - | - |
| 430 | misc render | NOT ATTEMPTED | - | - |
| 431 | Open h7 | STILL OPEN | - | - |
| 438 | bone table | CONFIRMED | Bytes at 0x9F7488, stride 0x38: 1 "bip01 head", 2 "bip01 R Hand", 3 "bip01 L Hand", 4 "bip01 Pelvis", 5 "cannon", 6 "box07", 7 "cylinder01", 8 "box01", 9 "box05", 10 "box07", then a zero terminator entry | Table content exact; "mount" use still S. |
| 441 | .AM2 trailer | NOT ATTEMPTED | - | - |
| 442 | .MDA layout | NOT ATTEMPTED | - | - |
| 451 | MDA vertex order | NOT ATTEMPTED | - | - |
| 457 | sys+0x151 conflict | CONFIRMED | `x 0xA501D9`: single absolute WRITE at 0x4D7F02 (0x4D7EF0). 0x4E5FC0:16 `(sys+0x44 != 0.0) && (sys+0x151 == 0)` gates the world update | g2 is right: written by WM_CLOSE path; it is read (as a world-update gate), so "dead flag" in g8 is wrong. |
| 460 | pause openers/closers | NOT ATTEMPTED | - | - |
| 465 | in-game menu close | NOT ATTEMPTED | - | - |
| 469 | main HUD table | NOT ATTEMPTED | - | - |
| 473 | main menu | NOT ATTEMPTED | - | - |
| 474 | other panels | NOT ATTEMPTED | - | - |
| 479 | pause-capable interfaces | NOT ATTEMPTED | - | - |
| 485 | game page polarity | NOT ATTEMPTED | - | - |
| 488 | options layout | NOT ATTEMPTED | - | - |
| 492 | h5 appendix pointer | NOT ATTEMPTED | - | Pointer line, nothing to verify. |
| 493 | t_interf / fonts | NOT ATTEMPTED | - | - |
| 494 | character details | NOT ATTEMPTED | - | - |
| 495 | inventory | NOT ATTEMPTED | - | - |
| 497 | mission brief | NOT ATTEMPTED | - | - |
| 499 | workshop | NOT ATTEMPTED | - | - |
| 504 | .map loader | NOT ATTEMPTED | - | - |
| 505 | minimap draw | NOT ATTEMPTED | - | - |
| 515 | Open i2 map | STILL OPEN | - | - |
| 526 | WAVE.RES bank | NOT ATTEMPTED | - | - |
| 535 | voice bank | NOT ATTEMPTED | - | - |
| 536 | set_dialog_voice handler | STILL OPEN | String "set_dialog_voice" at 0xA1ED90 has no code xref (name table entry) | Handler must be reached through the id dispatcher; not located. |
| 543 | movies audio | NOT ATTEMPTED | - | - |
| 544 | audio follow-up | STILL OPEN | - | - |
| 554 | portrait rule | NOT ATTEMPTED | - | - |
| 557 | wipe | NOT ATTEMPTED | - | - |
| 561 | minimap tiles | NOT ATTEMPTED | - | - |
| 564 | SMS ticker | NOT ATTEMPTED | - | - |
| 567 | HUD box A | NOT ATTEMPTED | - | - |
| 570 | Open i9/i10 | PARTIAL | Dialog gate: `x 0xA5D38B` = one absolute WRITE (0x47104E, `= 0`) and reads in 0x63B830 (`DAT_00A5D38F == 2 && DAT_00A5D38B == 0x437F0000`) and 0x63B5E0 | The value is raised by methods of object 0xA5D380 (field +0xB, this-relative). Other items open. |
| 582 | sec18 / sec19 | NOT ATTEMPTED | - | - |
| 583 | sec15 fields | NOT ATTEMPTED | - | - |
| 584 | Open i11/i12 | STILL OPEN | - | - |
| 588-592, 594, 595 | Known-open pointer lines | STILL OPEN | - | Duplicates of 128, 139, 191, 431, 515 and the audio list; see those rows. |

## 2. Sample audit of plain [C] facts (drift check)

Forty plain-C lines re-read; all constants were resolved from the annotated decompile.

| Line | Fact (short) | Verdict | Evidence |
|---|---|---|---|
| 30 | get_game_minute fmod 60 | OK | 0x659790 `FUN_007b2920((double)DAT_00a47bb4, 0, 0x404e0000)` (60.0) |
| 32 | set_scenario_mode names | OK | 0x4CD790 NORMAL 0, INTERACT 1, TRAINING 2, BATTLE 3, default 3 |
| 72 | limiter period 1000/fps | OK | 0x58A830 `[2] = 1000 / fpsA; [4] = 1000 / fpsB` |
| 73, 76 | sys timing fields | OK | 0x499960 and dis 0x499CBB (`fild dt; fmul [+0x44]; ftol -> +0x36`) |
| 97 | jump impulse | OK | 0x437B60:77 `5000.0 * min(hold,JUMPMAXD) / JUMPMAXD + 5000.0 -> +0x361` |
| 122 | range look 0.08 | OK | 0x42BCD0:37 `* 0.08 (0x9CF9E8)` |
| 126 | mouse sens clamp | OK | 0x432250 clamp to [-1.0, 1.0] at +0xE1 |
| 127 | mounted mouse look | OK | 0x43F000:70-72 `(s+1.0)*0.7+0.2`, `* 0.005 * dt` |
| 137 | J magnitude class | OK | 0x433930 `<2 -> 0, 2 -> 1, 3..4 -> 2, >=5 -> 3`, `(abs << 4) / (max - min)` |
| 150 | manual yaw steps | OK | 0x42BCD0 -0.017453292 / -0.034906585 / -0.05235988 |
| 155 | mouse yaw scale | OK | 0x431790:79-83 0.7 / 0.2 doubles, k 0.2 or 0.4 |
| 163, 167 | default pose | OK | 0x616D50 memset 0x28, +0x1C = 100.0, +0x20 = 1.0, +0x24 = 1.0 |
| 166 | follow cam | OK | see row 147 |
| 176 | RTS zoom | OK | 0x447960 `-+ (float)(dt << 1)`, clamp [DAT_00A0BBF0 187.5, 2500.0], store +0xED |
| 181 | hero jump camera | OK | 0x451530:241-264 v = 0x3F490FDB, step 200.0, floor DAT_00A0BBF0 |
| 204 | projectile substeps | OK (partial) | 0x6A8060 `0.001`, `-9.81 * GL`; cap constants not re-matched |
| 218 | physics constants | OK | 46.1, 1.0, 1000.0, 0.5, 2.0 all seen with these addresses |
| 222 | vertical substep tolerance | OK | 0x6A45A0:941 `<= local + 0.0015` |
| 238 | CLB_IDLE | OK | 0x500BA0 `now < stamp(+0x20F) + CLB_IDLE -> not ready` |
| 243 | type-2 task table | REFUTED (incomplete) | see R5 |
| 249 | FOLLOW_UNIT 0x5377B0 | OK | default 0xB4, `0x6592C0() + 200 < dist`, `0x661340(u,0x10,0,1,target,p2,r,0,5000)` |
| 272 | citizen flee offsets | REFUTED (stale) | see R3 |
| 292 | energy attack cost | OK | dis 0x437990-0x4379EE: `maxEP * EGATK_MP / 100.0`, `* epConsume / 100.0`, ftol; `maxHP * EGATK_HP / 100.0`, ftol |
| 297 | AI auto-heal | OK | 0x4FD980:40 `HP(+0x135) / maxHP(+0x13D) < INDANGER`; INDANGER = 0.2 in GAMEPLAY.RES |
| 319 | ranged value | OK | 0x510BF0:37-50 `(DEX*DEX_DAM + 100) * sum / d`, d 100.0 or 200.0, `(enh+100) * 0.01` |
| 325 | AI attack chance += 10 / 5 | REFUTED (address and gate) | see R6 |
| 347 | search_for_unit signature | OK | see row 45 |
| 363 | shadows UI writer | OK | 0x74A700 cases 1..4, 0x45B240 call |
| 367 | loader ignores 0x2FACEBEE | OK | 0x4735C0 contains no 0x2FACEBEE compare |
| 385 | sec 6 element 0x52 | OK | 0x4830B0 |
| 391 | profile name strncpy 0x20 | OK | 0x4C7E20 |
| 399 | cull mapping | OK | 0x602750 RS 0x16 with 2/3/1, swapped under the mirror flag |
| 421 | sun/moon billboards | OK | 0x4A7BA0 `* 1500.0`, 0x42C80000 twice, combine 0x20002, `+0x170 >= 0` |
| 439 | SOUND variant select | OK | 0x50DB80:49-50, 278-279 `base + unitId % rec+0x68` when `> 1` |
| 458 | world update gate | OK (one term missing) | 0x4E5FC0:16-18; the gate also requires `sys+0x151 == 0`, which line 458 does not list (see row 457) |
| 481 | music gain v*0.01 | OK | 0x59B150 `(float)v * 0.01 (0x9D5344)` |
| 522 | 12 SFX slots stride 0x18 | OK | 0x4CF690 `base - 4 + i * 0x18` |
| 527 | SOUND record 0x8F | OK | 0x4D0DE0 `n * 0x8F + 4`, +0x68, +0x69, +0x6D, +0x81, +0x85 bit 2 |
| 555 | dialog gate state 2 alpha 255 | OK | 0x63B830:30 |

## 3. Refuted

### R1. Line 212, waypoint arrival radius (0x52DAA0)

Doc: "r = REACH_DT*5 intermediate, *2 last, *10 player-side variant (which block applies S)".

Evidence, 0x52DAA0 lines 403-432 (REACH_DT = int DAT_00A3CC28, GAMEPLAY.RES 15):

```
local_ac = REACH_DT;
if (0x430190() == 0 && typeRec+2 != 8) { if (1 < unit+0x22) local_ac = REACH_DT * 5; }
else if (unit+0x22 < 2)                 local_ac = REACH_DT * 5;
else                                    local_ac = REACH_DT * 10;
while (cursor(+0x7CC) < count) {
  if (cursor + 1 == count) {
    if (0x430190() != 0 || typeRec+2 == 8 || 1 < unit+0x22) local_ac = REACH_DT << 1;
    if (unit+0x2A5 == 0xF) local_ac = REACH_DT;
  }
  if ((float)(local_ac*local_ac) < dx*dx + dy*dy) { ...steer...; break path }   // else advance
```

Go spec. Let M = mounted (0x430190) or type class == 8; S = int at unit+0x22.

| Case | Intermediate waypoint | Last waypoint |
|---|---|---|
| not M, S <= 1 | REACH_DT (15) | REACH_DT (15) |
| not M, S >= 2 | REACH_DT*5 (75) | REACH_DT*2 (30) |
| M, S <= 1 | REACH_DT*5 (75) | REACH_DT*2 (30) |
| M, S >= 2 | REACH_DT*10 (150) | REACH_DT*2 (30) |
| any, task (+0x2A5) == 15 LARGE_WEAPON_PUSH | as above | REACH_DT (15) |

Advance when `dist2 <= r*r` (strict `<` keeps steering). Integer radius squared as int then converted to float. There is no "player-side" split; the split is mounted/class-8 and the unit+0x22 size value. A plain foot unit with +0x22 <= 1 uses 15 throughout, which the doc's flat "*5" overstates by 5x.

### R2. Line 246, RTS_MOVE_TO end gate (0x545EA0)

Doc: "ends when dist^2 <= r^2 (+abs(radius)<31 gate mangled)".

Evidence, dis 0x545F82-0x545F9C:

```
fild  [ebp-0x14]        ; task_para(3) = target z (int)
fsub  dword [ecx+0x16]  ; unit z
call  __ftol
push  eax ; call 0x7B29A4 (abs)
cmp   eax, 0x1E ; jg skip
```

followed by `(p1 - unit.x)^2 + (p2 - unit.y)^2 <= r*r` with x at +0x0E and y at +0x12.

Go spec: task ends (0x652370) when `abs(trunc(float(p3) - unit.z)) <= 30` AND planar `dist2 <= r*r`, r = REACH_DT, or REACH_DT*5 when mounted, type class 8, or unit+0x22 > 1. The gate is a height-difference test on the third task parameter, not a radius test. If Go ends the task on planar distance alone, a unit standing under or over the target point (bridge, wall, rampart) ends too early.

### R3. Lines 272 and 349, citizen flee (0x545590)

Doc line 272: "offset (ftol(cos*r), ftol(sin*r)...", line 349 lists the operand order as unknown.

Evidence:
- dis 0x54561A: `fld self.y; fsub enemy.y; fld self.x; fsub enemy.x;` bytes `de f9` at 0x545626 (fdivp st(1),st, st(1)/st(0)) -> `atan((self.y - enemy.y) / (self.x - enemy.x))` via 0x7B2184 (contains fpatan).
- 0x7B2404 contains `d9 fe` (fsin) at 0x7B2422; 0x7B24B4 contains `d9 ff` (fcos) at 0x7B24D2.
- 0x54567F calls 0x7B2404 -> first order parameter = ftol(sin(ang) * r); 0x5456A1 calls 0x7B24B4 -> second = ftol(cos(ang) * r).
- Draw order: `rand(400) - 400` (third parameter) first, then `r = rand(400)`. Third parameter then `> 0 -> +100`, `< 0 -> -100` (always negative, so -500..-101).
- `rand(5) <= 3` -> `0x661340(u, 8, -1, 0, p1, p2, p3, 0, 2000)` else `0x661340(u, 0x16, 0x14, 0, 1, 0, 1, 0, 2000)`; both after 0x6618F0 (stop orders).

Go spec: p1 = trunc(sin(ang)*r), p2 = trunc(cos(ang)*r). `internal/ai/civil.go` citizenIdle already implements exactly this (and FACTS line 593 states it); only the wording of line 272 (cos, sin) and the open marker on line 349 are stale. No Go change.

### R4. Line 283, INVC_DUR gate offset (0x501190)

Doc: "unit+0x208 stat >3". Code: `if ((3 < *(int *)(local_14 + 0x82)) && ...)` where local_14 is a `short *`, so the field is unit+0x104 (0x82 * 2). Line 304 already says +0x104. Go spec: invincibility floor applies when int unit+0x104 > 3. Doc-only fix unless Go read the +0x208 wording.

### R5. Line 243 (plain C), type-2 task table incomplete (0x5322C0)

Doc lists: 0,3,4 -> 0x536390; 1 -> 0x536A40; 5,7 no-op; 6 -> 0x5370D0; 10,18 -> 0x5377B0; 13 -> 0x537F90; 17 -> 0x538140; 19 -> 0x538730.

The switch also has: `case 0xb: 0x545D50` (RETREAT, shared), `case 0xc: 0x545EA0` (RTS_MOVE_TO, shared), `case 0xe: 0x546050` (APPROACH_PLACE, shared).

Go spec: type-2 units must route tasks 11, 12 and 14 to the shared handlers, as type 1 does (line 242). If the Go type-2 switch was written from line 243 alone, type-2 units ignore RTS move orders, retreat and approach-place. `internal/ai/dispatch.go` routeTable covers types 3..7 only; the type-2 switch should be checked against this list.

### R6. Line 325 (plain C), AI attack chance increment

Doc: "+0x2DF += 10 (melee and event 0x4000) / 5 (arrow) when damage != 0 and victim is AI (+0x102 != 0) | 0x509950".

Evidence: 0x509950 (109 lines) has no +0x2DF store; it is the damage function called from 0x5048B0. The three stores are:
- 0x5048B0:189-190 `if (dmg != 0.0 && unit+0x102 != 0) +0x2DF += 10;` (melee)
- 0x5051E0:97-98 `if (dmg != 0.0 && unit+0x102 != 0) +0x2DF += 5;` (arrow)
- 0x505650:35-36 `if (dmg != 0.0) +0x2DF += 10;` (event 0x4000 path, called from 0x75D540) with NO +0x102 test.

Go spec: values stand; the event-0x4000 path increments for any victim, including the player's unit. Harmless if +0x2DF is only read by AI code, but the gate should not be applied on that path if state is compared against the original.

## 4. Side findings

- Lines 150 and 160 disagree about whether ',' and '.' rotate the camera outside RTS mode. Not settled here.
- 0x5377B0 (FOLLOW_UNIT) calls `search("E",200,0,0,0,0)`; 0x544CB0 calls `search("E",3000,0,0,10,0x41)`. The two angle limits are compared against `abs(trunc(0x505960(candidate)))` and `abs(trunc(0x505B50(candidate)))`; 0 disables each.
- In 0x54B480 the scan grid step depends on range: `<200 -> 2, <1000 -> 5, <2000 -> 10, <3000 -> 20, else 100`.
