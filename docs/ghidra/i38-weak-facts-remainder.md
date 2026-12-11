# i38 - Weak FACTS lines left over by i30e and i35

Scope: the 40 rows that both `i30e-weak-facts-recheck.md` and `i35-render-saves-audio.md` list as NOT ATTEMPTED. Rows that i35 marked PARTIAL or SUPERSEDED are out of scope, except where a row here settles one of them (noted).

Method: text dump through `dq.py`, `dis.sh` where the dump hides arguments (x87 values, `ECX`, pushed immediates), raw image bytes for vtables and pointer tables, and the shipped data files read-only (`CONFIG.DAT`, `Resource/t_interf.txr`, `Resource/WAVE.RES`, `map/*/S*w.ter`, `script/scenario/*.sce`, `SAVE/*.SAV`).

Line numbers: "old" is the number used by i30e/i35 (committed `FACTS.md`), "now" is the line in the working copy. All 40 lines still have their committed text.

Verdicts: CONFIRMED (promote to C), REFUTED (wrong or materially wrong sub-claim; details in section 2), PARTIAL, STILL OPEN.

Totals: 27 confirmed, 11 refuted in whole or in part, 2 partial, 0 still open.

---

## 1. Verdict table

| old / now | Fact (short) and pointer | Verdict | Evidence | Corrected value / Go impact |
|---|---|---|---|---|
| 23 / 23 | AST node type numbers, g1#NEW DISCOVERIES | REFUTED (type 9) | Constructors write `node[2] = type`; statement dispatcher `0x6488D0` maps token to type; keyword table at `0xA21560` | Type 9 is `GOTO`, type 10 is `EXIT`. Full table in 2.1. No behaviour change in Go. |
| 35 / 35 | `exit` inside SCRIPT include, i3#1 | REFUTED (mechanism), conclusion holds | `0x6409D0` returns -1; `0x645D40` maps every non-zero result to 1; `dis 0x649060` | `exit` never returns 2. Root does not map 2 to 1. See 2.1. Go result is the same. |
| 36 / 36 | Scenario flag banks `_2`/`_3`, i3#2 | CONFIRMED | `0x649920` cases `0x11A..0x11D` -> `0x65A960/990/9C0/9F0` -> `0x4722A0`, `0x472370`, `0x4723F0`, `0x4724C0`; step record `+0x192` and `+0x196`, no-campaign `battle+0x1BD` and `+0x1C1` | Same shape as bank 1: `(idx-1) & 31`, set `old & ~(1<<b) | ((v & 0xFF) << b)`. |
| 47 / 47 | CreateUnit `0x558A60`, i8#Q1 | CONFIRMED | `0x558A60:71` `unit+0x102 = 1`; heading factor is the double `0x3F91DF46A2529D39` (0.017453292519943295) only when the key equals `"HD"` (`0x9D4234`), otherwise 1.0; post-pass at the end of `0x558890` | Post-pass exactly as written: pass 1 `+0x104 > 2 && +0x31 != 0` -> `0x447600`; pass 2 `+0x104 < 3 && +0x31 != 0` -> every unit passing `0x44A660` with equal `+0x31` -> `0x438F80(recno)`. |
| 63 / 64 | Mode roles 12 and 13, g2#Q1.1 | CONFIRMED | `0x755840` `*obj = 1`; `0x755860` `*obj = 0; 0x42FEF0()`; `0x755D80` `0x41CC80(DAT_00A58FA7 + 1, 1, 1); 0x4D7E70(0xC)`; `0x755E30` loads `SL_BG1`, `SL_COM`; `0x75F180:41` `0x4D7E70(9)`; `0x720CA0:91` `0x499540(0xD)` | Promote roles to C. |
| 133 / 135 | Mounted move `0x43D7A0`, force line, i1#2.3 | REFUTED (force line) | `dis 0x6A573A..0x6A5873` | Velocity is re-aimed at its own magnitude, not `cap - s`. See 2.2. Also closes the open part of row 234 (i35 PARTIAL). Go: not wired yet. |
| 134 / 136 | Mounted turning `0x43DAB0`, i1#2.5 | CONFIRMED, one addition | `dis 0x43DCCF..0x43DE4B` | Clamp is `min(|gap|, TURN_ANG)` (`fcomps 0xA33740` after the abs helper `0x4010F0`). Addition for the scheme 3 horse-locked branch: the new heading is then limited to +-15.0 degrees around `ctl+0xC9` (`0x9CFC54` = 15.0, `0x9CFC74` = 345.0). |
| 144 / 154 | Camera slot 1 role, g4#0 | CONFIRMED, role named | Only caller of `0x429860(1)` is `0x42B3C0:46` (range-mode entry: sets `ctl+0xB1`/`+0xAD`, then `0x563C80(1)`) | Slot 1 is the range (aim) mode camera, not a generic target lock. |
| 182 / 196 | Minimap click, h4#2.3 | CONFIRMED (geometry and order call), button gate not traced | `0x717650` hit rect `(W-211, 10)-(W-211+w, h+10)`; `0x717700` per-rotation mapping and `0x71B520` lookup, returns 1 only when tile `+0x1F == 0`; `0x440B30:730..732` `0x44CFB0(x, y, z, DAT_00A51800 & 0xC)` | World point: `wx = lx * mapW / w + originX`, `wy = originY - ly * mapH / h` (integer division before the float convert). Camera jump `0x717240` runs only in mode 4. |
| 253 / 270 | Order executor table, g5#E | CONFIRMED | `0x4BAF80:34` `switch (*(queue + 0x1D))`, 22 cases | Table exact. Case 8 passes `p1 + unit.x`, case 12 passes `p1`. |
| 254 / 271 | Team propagation, g5#E | REFUTED (three sub-claims) | `0x661340`, `0x4BAC60`, `0x4BB950` | `p4` is not overwritten; the leader also receives the order; the order-12 skip tests the current order only. See 2.3. Go: `internal/ai/queue.go` `Issue`. |
| 273 / 290 | Citizen FOLLOW_UNIT and wander, h3 | REFUTED (branch structure) | `0x545900`, `0x545430`, `0x545A60` | The priority 5 order belongs to `d >= 401`, not to "target found". See 2.4. Go: `internal/ai/civil.go` `followUnit`, `citizenWander`. |
| 380 / 398 | CONFIG fields, g6#Q1.4 | CONFIRMED | `0x45ACB0` writes `+0x0A`; `0x511F80`, `0x512070` switch on `DAT_00A57FC2` (0..3); `0x459FB0` `"Player"` at `+0x17`; `0x45A010` `+0x37 = 2`, `+0x3A = 0x4D` | Default difficulty is 1. `0x45ACB0(d)` also sets `+0x00 = i16 table 0x9FB1CA[d]` and `+0x04 = u8 table 0x9FB1DB[d]` (both 1 for d = 1). `+0x2E` is written as an i32 (value 1). |
| 381 / 399 | CONFIG `+0x98..`, g6#Q1.4 | REFUTED (grass default) | `0x45A010`, `0x74A700:230`, `0x4644D0` | `+0x98` and the slider formula are right. The grass count default is not 800. See 2.5. |
| 383 / 401 | CONFIG remaining defaults, g6#Q1.4 | CONFIRMED | `0x459EC0`, `0x459FB0`, `0x45A010` and the shipped `CONFIG.DAT` (2821 bytes) | Every listed default matches. `+0x53` is written 5 and then 0. Semantics still unknown. |
| 389 / 407 | Sec18 territory record, "never read", h6#Q3.22 | CONFIRMED | Readers `0x4E4BB0` (hero inside territory) and `0x70EC50` (minimap) loop `i < rec+0x27` and switch on `rec+0x48+i` | Unused slots are never read. Additions: terrain keywords 0..2 are `camp`, `town`, `city`; the allocator `0x4E4A50` zero-fills the 0xE0 record and the copy loop stops at the shape count, so shapes `i >= n` are zero, not residue. |
| 428 / 446 | D3DRS numbers used, h7#5.1 | CONFIRMED, list incomplete | grep of every `vtbl+0xC8` call in the dump | Missing from the list: 40 (`0x5BB2E0`), 60 TEXTUREFACTOR (`0x5FA360`, value `0x80808080` at one site), 128 (`0x788B81`), 136 CLIPPING, 151 VERTEXBLEND (`0x602120` sets 1 or 0), 164, 167. |
| 429 / 447 | Draw order; fog skipped for `+0x100` planes, h7#5.2 | CONFIRMED (the H part) | `0x5D5F60` flag `0x40`; applier `0x6014D0:16..25`; shader linker `0x618E40` | Now C, with a condition. See 3.1. Draw order itself was not re-read. |
| 430 / 448 | Misc render, h7#6 | CONFIRMED | `0x9CFB6C` = 2000.0; `0x5D5F60` (`+0xF8` -> 1, `+0x100` -> 0x40, `+0x104` -> 0x80); `0x616FE0` (`view+0x58` when `view+0x5C != 0`, `0x20` when `+0xD8 != 0`); `0x45B240` tail (`+0x9D == 2` and the adapter test -> `+0x9E = 0`) | Promote to C. |
| 441 / 472 | `.AM2` trailer grammar, g9#Q3.3 | CONFIRMED | `0x5B5350`: tag loop, tag 1 -> N, per material colour keys 16 bytes and alpha keys 8 bytes, effect list stride 0x3C in memory (59 bytes on disk: 4 + 4 + 0x32 + 1), ref -1 stored as `0xFFFFFC19` | The "effects firing U" part is already closed by the AM2 effect line (`0x5ABE30`, now line 480). Unknown tags carry no payload: the loop just reads the next tag. |
| 460 / 496 | Pause openers and closers, g8#Q4.8 | REFUTED (classification) | Every writer of `DAT_00A500D2` | Three listed "closers" are openers. Complete lists in 2.6. No Go change. |
| 465 / 501 | In-game menu close path, g8#Q4.8 | CONFIRMED | `0x6F43E0`: `+0x24 != 0 && 0x4303F0() == 0` -> `+0x24 = 0; 0x6F2AC0(..); if (DAT_00A500D2 == 0) { = 1; 0x42F930((float)DAT_00A500D0) }; DAT_00A52934 == 0 ? 0x6F5E90() : 0x6F5CC0()` | Promote to C. |
| 473 / 509 | Main menu, decor pairing, g8#Q4.9 | CONFIRMED, pairing now C, one constant corrected | `dis 0x709090` and `dis 0x70D670` (`ECX` offsets) | `0x44778000` is 990.0, not 1000.0. Pairing table in 3.2. |
| 474 / 510 | Other panels, g8 | CONFIRMED | `0x6C4070:166`, `0x6C3690:64,79`, `0x6E05A0:32,48,65`, `0x6D23B0:116,131,149`, `0x6DF180:41` | All values are centred expressions: `(W-800)/2`, `(H-600)/2`, `(W-628)/2`, `(H-742)/2`. All on layer 6. |
| 479 / 515 | Pause-capable interfaces, h5 | CONFIRMED | Same writer list as row 460 | Every interface named there is in the list of 2.6. |
| 488 / 524 | Options layout, "which button which y", h5#4.1 | CONFIRMED, now C | `dis 0x73CDD7..0x73CED4`; ctor `0x73BA80:142..208` | `obj+0x34` VIDEO (`OPTMENU 35`) y 320 delay 650; `+0x38` AUDIO (36) y 400 delay 600; `+0x3C` INPUT (37) y 480 delay 550; `+0x40` GAME (38) y 560 delay 500. Go `internal/ui/options.go` already has this order; drop its `[S]`. |
| 493 / 529 | `t_interf` format and fonts, i9#Q1 | CONFIRMED, header added | Shipped file; `0x4D6FE0:80` `"Goudy14(22) white"` | The file starts with two count lines (`367`, `367`), then 31 `SECTION|count` lines, then a `#` line, then the `id|SECTION|index|text` rows. CRLF confirmed. The English file has no byte above 0x7F, so latin-1 cannot be checked from it. |
| 494 / 530 | Character details F1, labels, i2#3.1 | REFUTED (troop boxes) | `0x6F6280:388..415`; `0x509950:95..103`; i14 kill handler | The four boxes are kill statistics, not squad counts. See 2.7. Go already has them as kills. |
| 497 / 533 | Mission brief, names, i2#3.4 | REFUTED (bottom button names) | Ctor `0x71D2D0` with the label getter that follows each widget | See 2.8. Go: `internal/ui/brief.go`. |
| 499 / 535 | Workshop, names, i2#3.6 | REFUTED (one name) | Ctor `0x6E8F40:174..228` | `(38,702)-(194,746)` is HELP (`WORKSHOP 18`), not BACK. See 2.9. Go has no workshop page yet. |
| 505 / 553 | Minimap draw, h5#3 | PARTIAL | `0x70E500:101,125`; `0x716BE0` | FRAME at `(W-215, 6)` layer 8 and the blit at `(W-211, 10)` layer 9 are right; rotation constants are 10.0, 200.0, 199.5, 210.0. The zoom factor clause is not in this code: zoom (`obj+0xF`) is 0 or 1 and selects the window size pair `+0x21/+0x25` or `+0x29/+0x2D`. Superseded by the tile line (now 615). Go already uses a 0/1 zoom. |
| 526 / 580 | `WAVE.RES` bank, i7#2 | CONFIRMED | `0x4D09C0` loads when `rec+0x8B == 0`; `0x4D0A60` opens `RESOURCE\WAVE.RES` with the upper-cased name; `0x59BE20` binary search with `_strcmp` over 0x26-byte entries; `0x59F0B0` one `alBufferData` | File check: count 503, entry = `char[0x22]` name plus `u32` at `+0x22`. |
| 535 / 589 | Voice bank, i7#2, #4 | CONFIRMED | `0x639560`: `count * 0x93 + 4`, name at `+6`, bank name at `+0x37`, `+0x8F = atoi(name)`, gains 1.0 at `+0x69`, `+0x6D`, `+0x7D`, sort, ids from `0x4001`; `0x6391C0` | Addition: the search key is `(stricmp(bank, rec+0x37), hash)`, so records are ordered by bank name first and several banks share one array. |
| 543 / 597 | Movie audio, i7#7 | REFUTED | `0x684650`, `0x685DD0`, `0x6D6370` | Movie audio is pulled and queued by the game. See 2.10. Go already does this. |
| 554 / 608 | Portrait rule `0x639B40`, i9#5, i10#5 | CONFIRMED | `0x639B40:16..45` and the string list | Addition: when the named hero is not found (`0x51FD50(...) == 0`) the name is `<NAME>1`. `JEAN_DE_METZ_2` looks up the hero `JEAN_DE_METZ`. |
| 561 / 615 | Minimap tiles, seven neighbours S, i10#7 | CONFIRMED, now C; conflicts with i24 section 3 | `0x7141A0:219..705`; `0x71B3B0` | Order: left, up, down, right, up-left, up-right, down-left, down-right. A missing neighbour is not skipped: `0x71B3B0` returns the border tile of the zoom level. See 3.3. |
| 564 / 618 | SMS ticker, i10#1c | CONFIRMED | `0x6E5700`: node 0x14 bytes `{text, kind, flag, prev, next}`, flag 1 drops queued flag 1 nodes, kind 1 or 2 calls `0x6E5D00`; `0x6E5E60:9` `+0x178 = 3000` | Promote to C. |
| 567 / 621 | HUD box A = ammo, i10#3 | CONFIRMED | `0x497580` returns `equip+0xE`; `0x497490(n)`: `item+2 -= n`, below 1 -> `0x497440`; `0x5133E0:275,482`; `0x43B490` type 0x15, `0x43B990` type 0x17, both `abs(item+0x4E - missing)` | Promote to C. |
| 582 / 652 | Sec18 sorted by name; sec19 triggers, i11#7, i12 | CONFIRMED | `0x547590`: after the `CreateTerritory` loop `0x4E5960(cmp)`; comparator `0x4E59D0` = `_stricmp(a+4, b+4)`; then `rec[0] = index` for every record; `0x44E5F0:60` -> `0x450EA0`; `0x450EA0:101..113` type 0x100 uses `item+6` | Sort is case-insensitive and the recnos are renumbered after it. Go `internal/engine/savegame.go` already sorts. |
| 583 / 653 | Sec15 fields, i11#3.1 | CONFIRMED | `0x485990` zeroes `+0x8F..+0x91`, `+0x82`, `+0x86`, `+0x9B`, `+0x126A`, `+0x18`, `+0x1261`, `+0x1265`, `+0x7C` and sets `+0x92..+0x95 = 1`; `0x42DE70:14` `+0xED = 0x442F0000` (700.0) | Promote to C. |

---

## 2. Refuted

### 2.1 Script node types: type 9 is GOTO, `exit` is type 10 and returns -1 (rows 23, 35; also FACTS lines 14 and 21)

**ANSWER.** The keyword behind token `0x15` is `GOTO`, not `exit`. `EXIT` is token `0x16`, node type 10, and its run function only returns -1. The function `0x640690`, documented as "exit", is the run function of `GOTO : n`.

**CONFIDENCE.** C.

**EVIDENCE.**
- Keyword table at `0xA21560` (pairs of string pointer and token): `:` 8, `EVENTSYSTEM` 0xA, `ID` 0xB, `INIT` 0xC, `RESET` 0xD, `WAIT` 0xE, `CHOICE` 0xF, `IF` 0x10, `ELSE` 0x11, `SPEAKER` 0x12, `UNIT` 0x13, `OBJECT` 0x14, `GOTO` 0x15, `EXIT` 0x16, `FUNC` 0x17, `DIALOG` 0x18, `CAMERA` 0x19, `ACTION` 0x1A, `XYZ` 0x1B, `SCRIPT` 0x1C, `INT` 0x1D, `FLOAT` 0x1E, `STRING` 0x1F, `VECTOR` 0x20.
- Statement dispatcher `0x6488D0(token)` -> node factory `0x640DB0(type)`: 0xB -> 2, 0xC -> 3, 0xD -> 4, 0xE -> 8, 0xF -> 0xB, 0x10 -> 0xC, 0x11 -> 0xD, 0x12 -> 5, 0x13 -> 6, 0x14 -> 7, 0x15 -> 9, 0x16 -> 10, 0x17..0x1A -> 0x14, 0x1C -> 0x1A, 0x21 -> 0x12.
- Every constructor writes `node[2] = type`. Type, vtable, run (`vtbl+0xC`), parse (`vtbl+0x10`):

| type | vtable | run | parse | statement |
|---|---|---|---|---|
| 1 | `0x9DA9C8` | `0x649060` | `0x649140` | script root |
| 2 | `0x9DAD34` | `0x63F790` | `0x63F8A0` | `ID : n { }` block, label int at `+0x21` |
| 3 | `0x9DAD70` | `0x63FB80` | `0x63FCA0` | `INIT { }` |
| 4 | `0x9DADAC` | `0x63FDE0` | `0x63FF00` | `RESET { }` |
| 5 | `0x9DADE8` | `0x640040` | `0x640060` | `SPEAKER : "..."` |
| 6 | `0x9DAE24` | `0x640150` | `0x640170` | `UNIT : "..."` |
| 7 | `0x9DAE60` | `0x640260` | `0x640280` | `OBJECT : "..."` |
| 8 | `0x9DAE9C` | `0x640370` | `0x6404E0` | `WAIT { }` |
| 9 | `0x9DAED8` | `0x640690` | `0x6408F0` | `GOTO : n` (target int at `+0x14`) |
| 10 | `0x9DAF14` | `0x6409D0` | `0x6409F0` | `EXIT` |
| 0xB | `0x9DAC7C` | `0x640BB0` | `0x640BD0` | `CHOICE { }` |
| 0xC | `0x9DB69C` | `0x6456F0` | `0x645A40` | `IF` |
| 0xD | `0x9DAF50` | `0x648560` | `0x648630` | `ELSE` |
| 0xE, 0xF | `0x9DAF8C`, `0x9DAFC8` | `0x6453A0`, `0x644D80` | `0x6454E0`, `0x645210` | condition terms (created by `0x6454E0`) |
| 0x10 | `0x9DB3BC` | `0x644900` | `0x644B10` | expression operand |
| 0x11 | `0x9DB004` | `0x6439B0` | `0x6439D0` | not created by the statement dispatcher |
| 0x12 | `0x9DB318` | `0x644530` | `0x644680` | assignment |
| 0x13 | `0x9DB150` | `0x643800` | `0x643820` | not created by the statement dispatcher |
| 0x14 | `0x9DB25C` | `0x643F80` | `0x644190` | call statement wrapper |
| 0x15..0x18 | `0x9DB040`, `0x9DB084`, `0x9DB0C8`, `0x9DB10C` | `0x643B60` | `0x643C00` (0x18: `0x643D40`) | FUNC, DIALOG, CAMERA, ACTION |
| 0x19 | `0x9DB18C` | `0x6437B0` | `0x6437D0` | not created by the statement dispatcher |
| 0x1A | `0x9DB1C8` | `0x645D40` | `0x645DE0` | `SCRIPT("file")` include |
| 0x1B | `0x9DB578` | `0x6463F0` | `0x647C90` | expression / vector |

- `EXIT` run `0x6409D0`: `return 0xffffffff;`. Parse `0x6409F0` checks token `0x16` ("Expecting Exit!").
- `GOTO` parse `0x6408F0`: token `0x15` ("Expecting Goto!"), then `:` (token 8), then an int stored at `node+0x14`. Run `0x640690`: walks `+4` to the root, resets the root cursor, scans the root children for the one whose label (`0x642540` = `child+0x21`) equals `node+0x14`; when found it resets the cursor of every enclosing container on the parent chain, sets the root cursor to that child (`0x63EDA0(i)` -> `0x585660`: `list+8 = i` when `1 <= i <= count`) and returns 2. Not found returns -2.
- Root run `0x649060` (disassembly `0x6490B1..0x6490FC`): `r == -1` -> reset cursor, return -1; `r == 0` -> return 0; `r == 1` -> advance, at the end reset and return 1; any other value (so 2) -> `jmp 0x6490FC` -> `jmp 0x649082`, the loop runs again at the current cursor. Code 2 therefore means "the cursor was moved, continue in the same tick", not "end the pass".
- Block `0x63F790` and `IF` `0x6456F0`: `-1` -> reset own cursor, return -1; `2` -> return 2 (the `IF` also resets).
- Include run `0x645D40`: `r == 0` -> 0, everything else -> 1. The included root is a fresh `0x63F190` object (`0x63E550` zero-fills `+4`), stored in the script table record `+0x108`; the include node keeps only the handle at `+0x14`.

**What `exit` does, corrected.** It returns -1. Each enclosing container resets its own cursor while the -1 travels up, the root resets and returns -1, and the driver ignores the value. An include turns the -1 into 1, so the parent script continues. The visible result is what FACTS 35 says; the mechanism (parent chain walk, code 2, "root maps 2 to 1") is the GOTO path and is wrong for `exit`.

**Shipped data.** 35 `exit` statements in `script/scenario/*.sce`. One `GOTO : 999` and its `ID 999` target, both commented out (`S2L1_cut_scene_1.sce:124`).

**Go spec.** `internal/gameplay/script/vm.go`: behaviour of `exitNode` is equivalent (reset every enclosing container, end the pass, include continues). Only names and comments are wrong: `RunExit = 2` is the GOTO code, and the root comment "exit ends the pass with 1" describes neither statement. `GOTO` and `ID` blocks are not parsed by `internal/format/script/parser.go`; no shipped script needs them. If they are ever added: `ID : n { ... }` is a block with an int label; `GOTO : n` resets the cursors of its ancestors, sets the root cursor to the labelled root child and returns 2; the root then continues in the same tick from that child.

### 2.2 Capped horse servo force line (row 133; closes the open part of row 234)

**ANSWER.** In the walk servo of `0x6A45A0`, when `body+0x2A2 != 0` and the speed is below the cap, the velocity is turned onto the walk direction at unchanged magnitude and the acceleration term becomes `dir * accel`. The documented `servoVel' = dir * (cap - s)` is wrong.

**CONFIDENCE.** C for the two scale calls and the cap test. S for the role of the vector at `body+0x00` (read as the first argument of the first normalise).

**EVIDENCE.** `dis 0x6A573A`:
- `0x6A5741 call [0xA6DDFC]` on `-0x11C(%ebp)` (the servo velocity vector) -> `fstps -0x1A4(%ebp)`: `s = length(v)`.
- `0x6A575B` normalise of `body+0x00` into `n`; `0x6A5775` normalise of `body+0x10E` into `dir`; `dir.z = n.z`; `0x6A5791` normalise `dir` again.
- `0x6A579D fld [param_2+0x2A4]; fsub -0x1A4(%ebp); fcomp 0x9CF5C4 (0.0); jne 0x6A5873`: the block runs only when `cap - s > 0`.
- `0x6A57BA mov eax, -0x1A4(%ebp); push eax; lea ecx, -0x180(%ebp); ...; call 0x40231F` (`0x60CD00`, vector times scalar), result stored to `-0x11C..-0x114`: `v = dir * s`.
- `0x6A5818 mov edx, [param_2+0x2A8]; push edx; lea eax, -0x180(%ebp); ...; call 0x40231F`, result stored to `-0xE8..-0xE0`: `a = dir * accel`.
- Ordinary branch (`+0x2A2 == 0`, `0x6A5878`): `a = f(body+0x10E, v) * (1.0 / dt)` with `a.z = 0` (`fld 0x9CF784 (1.0); fdiv -0xC0(%ebp)`).
- Setter `0x6B1D80`: `+0x2A2 = forward (i16)`, `+0x2A4 = cap`, `+0x2A8 = accel`.

**Go spec.** `internal/physics/mounted.go` only returns `(cap, accel)`; nothing consumes them yet. When the servo is wired:

```
if forward != 0 {
    s := length(v)
    dir := normalize(walkDir)            // body+0x10E
    dir.z = normalize(bodyVec0).z        // body+0x00
    dir = normalize(dir)
    if cap - s > 0 {
        v = dir * s                      // speed kept, direction replaced
        a = dir * accel                  // 40 walk, 55 gallop
    }                                    // at or above the cap: v and a are left as they were
} else {
    ordinary servo
}
```

Units are those of the physics body (cap 5.0 and 10.0 are body units per second, as in i1).

### 2.3 Team propagation (row 254)

**ANSWER.** Three sub-claims of the line are wrong: (a) `p4` is not replaced by the issuer recno; (b) the leader itself also receives the order when the issuer is not the leader; (c) the order 12 skip looks at the member's current order, not at the whole queue.

**CONFIDENCE.** C.

**EVIDENCE.**
- `0x4BAC60` has ten arguments: `(unit, id, prio, p1, p2, p3, p4, deadline, flag, issuer)`. `0x4BB950` stores them in a 0x21-byte record: `+0 id`, `+4 prio (i8)`, `+5 p1`, `+9 p2`, `+0xD p3`, `+0x11 p4`, `+0x15 flag`, `+0x19 issuer`, `+0x1D deadline`.
- Issuer's own order: `0x4BAC60(u, id, prio, p1..p4, clock + timeout, 0, 0)`.
- Member order: `0x4BAC60(m, id, prio - 1, p1, p2, p3, p4, clock + timeout, 1, issuerRecno)`. `p4` is passed through unchanged.
- Member conditions: alive (`0x428B70 == 0`); `leader.task == 0 || m.task == 0 || leader.task == m.task` (`+0x2A5`); for order 15 the member's class (`0x42D0A0(m+0x3B)+2`) is not 8; for order 12 `m+0x2D7 == 0` and (`m+0x2A1 == 0` or `*(m.queue + 0x1D) != 12`). `queue+0x1D` is the current order id. The loop does not skip `m == issuer`.
- Leader block, after the member loop: `leader != 0 && leader != issuer && id != 15 && (leader.task == 0 || issuer.task == 0 || leader.task == issuer.task)`, and for order 12 the same two tests on the leader -> `0x4BAC60(leader, id, prio - 1, p1..p4, deadline, 1, issuerRecno)`.
- Order 15 pre-check: only when `teamFlag != 0`; scans members from the last index down and clears the team flag at the first living member that has a queue object and for which `0x4BB8D0(15)` is true (current order or any queued order is 15). The issuer's own order is queued either way.
- De-duplication inside `0x4BAC60` (explains why re-queuing on the issuer is harmless): when the new record matches the current order (`0x4BB9D0`) only two cases act: current id 4 refreshes the deadline; current id 12 with different `p1..p3` calls `0x4378A0(unit)` and replaces `p1..p4`. A queued record with the same id has `p1..p4` and the deadline refreshed; priority and flag stay.

**Go spec.** `internal/ai/queue.go` `Issue`:
1. Remove `mo.P[3] = u`. Add two fields to `Order` (`Team bool`, `Issuer int`) and set them on propagated copies; `P` is copied unchanged.
2. After the member loop add the leader: `if leader != u && id != OrderFollowFormation && taskOK(leader, u) && !(id == OrderApproachEnemy && (w.Target(leader) != 0 || currentID(leader) == OrderApproachEnemy))` queue the copy with `prio - 1` on the leader. Skip this if `w.TeamMembers(leader)` already contains the leader.
3. Order 12 skip: use the current order id, not `Queue.Has`.
4. The `m == u` skip in the member loop is not in the original; it is harmless because of the de-duplication above, so it may stay.

### 2.4 Citizen and cart FOLLOW_UNIT (row 273)

**ANSWER.** The priority 5 order is issued when the target is far (`d >= 401`), whatever the search returns. Near the target (`d < 401`) the order is issued only when no threat is found, at priority -1.

**CONFIDENCE.** C.

**EVIDENCE.** `0x545900` (citizen, timeout 20000) and `0x545430` (cart, timeout 5000), identical shape:

```
p1 = task_para(u, 1); p2 = task_para(u, 2); if p2 == 0 { p2 = 180 }
d = 0x653150(u, p1)
t = 0x6517C0(u, "T", 0, 0, 0, 0, 0)        // called in both cases
if d < 0x191 {
    if t == 0 { ORDER(u, 16, -1, 0, p1, p2, 200, 0, timeout) }
} else {
    ORDER(u, 16, 5, 0, p1, p2, 200, 0, timeout)
    0x6558D0(u, 0)                          // clear target
}
return 1
```

`0x545A60` (task 101): `0x590540(100) > 0x59` -> `p1..p3 = task_para(u, 1..3)`, `r1 = 0x651010(2 * p3)`, `r2 = 0x651010(2 * p3)` (x first), `ORDER(u, 7, -1, 0, p1 + (r1 - p3), p2 + (r2 - p3), 0, 0, 30000)`. There is no test on `p3`.

**Go spec.** `internal/ai/civil.go`:
- `followUnit`: today it returns when `d >= 401` and issues priority 5 plus clear-target when `d < 401` and a target is found. Replace with the block above (keep the search call before the branch because it runs in both cases).
- `citizenWander`: remove the `if p3 < 1 { return }` guard; with `p3 == 0` both random values are 0 and the unit is ordered to `(p1, p2)`.

### 2.5 CONFIG grass defaults (row 381)

**ANSWER.** `+0xA0` (grass count) is never left at 800. `0x45A010` writes 800 and 50 and then always overwrites both from the CPU speed `mhz = (u64 at 0xA485EC) / 1000000`.

**CONFIDENCE.** C.

**EVIDENCE.** `0x45A010` tail:

| `mhz` | `+0x9C` | `+0x9D` | `+0x9F` | `+0xA0` | `+0xA4` |
|---|---|---|---|---|---|
| `< 700` | 1 | 0 | 0 | 500 | 30 |
| `700..1000` | 1 | 0 | 1 | `((mhz-700)*11/1300 + 5) * 100` | `((mhz-700)*5/1300 + 3) * 10` |
| `1001..1499` | 2 | 1 | 1 | same formula | same formula |
| `1500..1999` | 3 | 1 | 1 | same formula | same formula |
| `>= 2000` | 3 | 1 | 1 | 1600 | 80 |

Integer division. `+0x9E = 1`, `+0xA8 = -0.2`, `+0xAC = 1.1`, `+0xB0 = 1.0`, `+0x98 = 0x2001`. The shipped `CONFIG.DAT` has `+0xA0 = 0x640`, `+0xA4 = 0x50`.
Still right in the line: `+0x98` slider `v * 0x3C00 / 20 + 0x401` (`0x74A700:230`), and the setter clamp `count < 101 -> 100` (`0x4644D0`).

**Go spec.** A default config on a modern machine is the last row: shadows 3, reflect 1, bump 1, grass on, grass count 1600, `+0xA4` 80. No Go constant uses 800 today (`grep` found none), so this is a spec value for the config writer.

### 2.6 Pause openers and closers (row 460)

**ANSWER.** `0x73C9D0`, `0x74DA40` and `0x7226A0` are openers (they set `DAT_00A500D2 = 0`), not closers. Their closers are `0x73DB40`, `0x751750` and `0x721270`.

**CONFIDENCE.** C (every function that writes `DAT_00A500D2`).

- Openers (write 0): `0x44F750`, `0x45B8B0`, `0x65F6A0`, `0x6BA4B0`, `0x6C0310`, `0x6C8D00`, `0x6D19E0`, `0x6E0900`, `0x6E19B0`, `0x6E4360`, `0x6ED3E0`, `0x6F3730`, `0x6F3C90`, `0x6F7D80`, `0x7226A0`, `0x73C9D0`, `0x74DA40`.
- Closers (write 1): `0x440B30` (RTS input), `0x45B930`, `0x6BA810`, `0x6BFE00`, `0x6C8D00`, `0x6D1D30`, `0x6E09D0`, `0x6E13C0`, `0x6E3890`, `0x6E3A90`, `0x6ECE80`, `0x6F43E0`, `0x6F7E90`, `0x721270`, `0x73DB40`, `0x751750`.

**Go spec.** None. `internal/ui/pages.go` models the pause per interface.

### 2.7 F1 card lower boxes (row 494)

**ANSWER.** The four boxes at x 216, y 418 / 446 / 474 / 501 show the hero's kill statistics, not squad counts by unit type.

**CONFIDENCE.** C.

**EVIDENCE.** `0x6F6280:388..415`: `0x4E1360(unit+0x1B0)`, `(+0x1B2)`, `(+0x1B5)`, `(+0x1B7)`, first box rect `(216,418)-(283,439)`. Writers: `+0x1B0` total kills and `+0x1B2` kills of tier 3 and above (i14, `0x7C6240`); `0x509950:95..103`: when the attacker is the controlled hero (`*attacker == DAT_00A5B9E8`) and its critical flag `+0x1B4` is set, `+0x1B5 += 1`; when in addition the victim's `+0x135 == 0` and `+0x120 == 0`, sound `CRITKILL`, `0x509D70()`, `+0x1B7 += 1`. Both counters are zeroed by `0x4F8550` and `0x471010`.

Other numbers of the card re-read and right: BG `(8,8)` layer 1, `EXPBAR` `(74,168)`, coins `(24,204)`, values right-aligned at x 264 on y 122, 143, 210, 540, 560, tooltip delay `> 0xFA` ms, `UNITATT 21` = "MAX".

**Go spec.** `internal/ui/charcard.go` already draws "Enemy Units Killed, Enemy Generals Killed, Critical Attacks, Critical Kills" from `+0x1B0/+0x1B2/+0x1B5/+0x1B7`; change its `[S]` to `[C]`. Engine side: count `+0x1B5` and `+0x1B7` only for the controlled hero, as above.

### 2.8 Mission brief buttons (row 497)

**ANSWER.** The three 200 x 30 buttons on the bottom bar are RESTART MISSION, LOAD GAME and NEXT MISSION. The page names are seven title widgets that share one rectangle. The second small button is HELP.

**CONFIDENCE.** C for rectangles (pushed immediates). S for the label of each widget: read as the `OBJMENU` text getter that follows each widget constructor in `0x71D2D0`; the pattern is the same for all 13 widgets.

| rect | label |
|---|---|
| `(256,62)-(768,110)`, seven widgets | `OBJMENU 4` Background, `5` Objectives, `6` Townships, `7` Commanders, `8` Battleground, `44` Strategic Command, `63` Siege Weapon |
| `(462,664)-(562,694)` | `OBJMENU 9` BACK |
| `(162,664)-(362,694)` | `OBJMENU 10` RESTART MISSION |
| `(412,664)-(612,694)` | `OBJMENU 11` LOAD GAME |
| `(662,664)-(862,694)` | `OBJMENU 12` NEXT MISSION |
| `(387,664)-(487,694)` | `OBJMENU 26` 2D VIEW |
| `(537,664)-(637,694)` | `OBJMENU 75` HELP |

Re-read and right: LONGBAR `(0,132)` from x -1024 and `(0,664)` from x 1024, `TXT_FV` `(25,184)` from x -356, rows `(23, 220 + 40*i)-(383, 259 + 40*i)`.

**Go spec.** `internal/ui/brief.go`: the `[H]` tab selector (`briefTabX`, labels 4, 5, 8 on the top bar) has no counterpart. The page is chosen elsewhere and shown by one of the seven title widgets at `(256,62)` 512 x 48. Bottom bar: keep BACK; on the debrief page add RESTART MISSION, LOAD GAME, NEXT MISSION at x 162, 412, 662 (the file's comment already says so); add 2D VIEW at 387 and HELP at 537 (100 x 30) where the original shows them. Which pages show which bottom buttons was not re-read here.

### 2.9 Workshop bottom buttons (row 499)

**ANSWER.** `(38,702)-(194,746)` is the HELP button. There is no BACK widget in the constructor; the page is left with CANCEL.

**CONFIDENCE.** C for rectangles, S for labels (same method as 2.8).

| rect | label | callback |
|---|---|---|
| `(651,702)-(807,746)` | `WORKSHOP 1` BUILD | `0x40934F` |
| `(814,702)-(970,746)` | `WORKSHOP 2` CANCEL | `0x40934F` |
| `(38,702)-(194,746)` | `WORKSHOP 18` HELP | `0x4074FA` |

Re-read and right: detail pane `(1024,91)-(1384,671)`, title `(312,7)-(708,35)`, list hit `(36,-100)-(548,0)`.

**Go spec.** No workshop page exists in `internal/ui` yet. Use the table when it is built.

### 2.10 Movie audio (row 543)

**ANSWER.** Movies are decoded by the game's own stream class (`video.cpp`) with `IWMSyncReader`, and the game queues the decoded PCM on an OpenAL source. The decoder plays nothing by itself.

**CONFIDENCE.** C.

**EVIDENCE.**
- `0x684650:62..63`: `LoadLibraryA("wmvcore.dll")`, `GetProcAddress(.., "WMCreateSyncReader")`. The same class serves music (`0x59AE60`) and the environment streams (`0x586210`).
- `0x6D6370` (movie mode update): `0x684650("MOVIE\\ENLIGHT.WMV" + (state - 1) * 0x20, DAT_00A5CF9C)` then `0x59B150(0x4D)` (music volume 77).
- Pump `0x685DD0(.., &timeMs, copyVideo)`: `reader->vtbl[0x1C]` (GetNextSample) returns the buffer, the sample time and the output number. Failure or `0xC00D0BCF` returns 0. Output equal to the video stream (`obj+0xC`) returns 1 with `timeMs = t / 10000` and, when asked, copies the frame bottom-up into the locked texture, `width * 2` bytes per row (16-bit). Output equal to the audio stream (`obj+0xE`) returns 2: a new AL buffer (`0x48D120`), `0x59F1A0(data, len, channels obj[6], rate obj[7], bits obj+0x1A)`, `0x59F460(buffer)` (queue).

**Go spec.** `internal/engine/movies.go` and `internal/audio/movie/player.go` already queue PCM on the music source and force volume `0x4D`. Nothing to change; only the FACTS line is stale.

---

## 3. Confirmed rows that add something

### 3.1 Fog and lighting for `+0x100` planes (row 429)

`0x5D5F60` sets plane flag `0x40` when `plane+0x100 != 0`. The applier `0x6014D0` keeps the flag only when the material combine mode (`+0x14F`) is `0xF` or `0x10`, and then reduces the whole flag word to exactly `0x40`. The vertex shader linker `0x618E40` then:
- replaces the lighting fragments by `calculate_objectspace_position`, `transform_to_eyespace`, `create_normalized_eye_to_vertex`, `scattering`;
- skips every diffuse and specular write (`(key[1] & 0x40) == 0` guards them);
- adds no fog fragment, because fog needs key bit 2 (`write_d3d_fog_factor`), 4 (linear fog to a texture coordinate) or 8 (height fog), and those bits were cleared.

So sky and cloud planes get the scattering shader and no fog, provided their material uses combine mode `0xF` or `0x10`. With any other combine mode the `0x40` flag is dropped and the plane is fogged like everything else. CONFIDENCE C.

### 3.2 Main menu widgets (row 473)

Constructor `0x709090` (start values) and reset `0x70D670` (what each widget is sent to). Button stride `0x346`, sprite stride `0xB7`.

| offset | widget | constructor | `0x70D670` |
|---|---|---|---|
| `+0x6C5`, `+0xA0B`, `+0x13DD`, `+0x1097`, `+0x2781` | main rows | y 224, 300, 376, 452, 528 | to x -512 at the same y, 700.0 |
| `+0x1723`, `+0x1A69`, `+0x1DAF`, `+0x20F5`, `+0x243B` | sub rows | y 224, 276, 328, 380, 432 | to x -512 at the same y, 700.0 |
| `+0x2AC7` | `main` | (0, 0) | alpha to 0, 3.75 |
| `+0x2B7E` | `alab_l` | (-188, 0) | to x -188, 705.0 |
| `+0x2C35` | `alab_r` | (1024, 0) | to x 1024, 705.0 |
| `+0x2CEC` | `alab_s` | (0, 0) | alpha to 0, 3.75 |
| `+0x2DA3` | `gold_l` | (45, 0) | alpha to 0, 3.75 |
| `+0x2E5A` | `gold_r` | (755, 0) | alpha to 0, 3.75 |
| `+0x2F11` | `lea_l` | (-264, 0) | to x -264, 990.0 |
| `+0x2FC8` | `lea_r` | (1024, 0) | to x 1024, 990.0 |
| `+0x307F` | `sphere` | (32, 0) | alpha to 0, 3.75 |
| `+0x3136` | `stripe` | (240, 744) | alpha to 0, 3.75 |
| `+0x31ED` | `logo_bar` | (1024, 16) | to (1024, 16), 3840.0 |
| `+0x32A4` | `logo` | (288, 26) | alpha to 0, 3.75 |
| `+0x335B` | `joan` | (-45, 150) | alpha to 0, 1.0714 (`0x3F89249E`) |

Note the main row order in memory: the third row on screen (y 376) is the widget at `+0x13DD` and the fourth (y 452) is the one at `+0x1097`.

Go: `internal/ui/mainmenu.go` uses 1200.0, 1600.0 and 7680.0 for the slide-in from `0x70ACB0`; those were not re-read. The values above are the reset path only. If the Go menu animates leaving, compare it with this table.

### 3.3 Minimap neighbours (row 561)

`0x7141A0`, with `(s1, s2)` = tile record `+0xB`, `+0xD` and the window `u4..u7`, `tw = +0x34`, `th = +0x36`:

| # | condition | lookup `0x71B3B0(zoom, a, b)` |
|---|---|---|
| 1 | `u4 < 0` | `(s1, s2-1)` |
| 2 | `u5 < 0` | `(s1-1, s2)` |
| 3 | `u7 >= th` | `(s1+1, s2)` |
| 4 | `u6 >= tw` | `(s1, s2+1)` |
| 5 | `u4 < 0 && u5 < 0` | `(s1-1, s2-1)` |
| 6 | `u5 < 0 && u6 >= tw` | `(s1-1, s2+1)` |
| 7 | `u7 >= th && u4 < 0` | `(s1+1, s2-1)` |
| 8 | `u7 >= th && u6 >= tw` | `(s1+1, s2+1)` |

`0x71B3B0`: when `a > 0 && b > 0` it returns the record with `+9 == zoom`, `+0xB == a`, `+0xD == b` and `+0x1F == 0`. Otherwise, or when there is no such record, it returns the first record with `+9 == zoom` and `+0x1F != 0`, the border tile. It returns 0 only when the zoom level has no border record. Every caller draws on a non-zero result.

Conflict with i24 section 3 ("a missing neighbour draws nothing"): that sentence is wrong; the FACTS line (i10) is right.

Go: `internal/ui/minimap_draw.go` skips a missing neighbour (`continue`, with a comment citing i24). It also fills the panel with the border sprite first, so the picture may already match. To be exact, draw the border tile `z<zoom>b` at the neighbour's destination, cropped with the border tile's own size.

---

## 4. FACTS lines to add or correct

Replace (same position, new text):

- Node types (vtbl / run): 1 root 0x9DA9C8/0x649060; 2 `ID:n{}` labelled block (label +0x21) 0x63F790; 3 INIT 0x63FB80; 4 RESET 0x63FDE0; 5/6/7 SPEAKER/UNIT/OBJECT; 8 WAIT 0x640370; 9 GOTO 0x640690; 10 EXIT 0x6409D0; 0xB CHOICE; 0xC IF 0x6456F0; 0xD ELSE; 0x12 assignment; 0x14 call wrapper; 0x15-0x18 FUNC/DIALOG/CAMERA/ACTION 0x643B60; 0x1A SCRIPT include 0x645D40; 0x1B expr/vector; type written at node+8 by each ctor | 0x6488D0,0x640DB0 | C | i38#2.1
- `EXIT` (token 0x16, node type 10, run 0x6409D0) returns -1: every enclosing container resets its own cursor on -1, root 0x649060 resets and returns -1 (ignored); in an unfinished INIT block the flag is not set | 0x6409D0,0x649060 | C | i38#2.1 (corrects g1: 0x640690 is GOTO)
- `GOTO : n` (token 0x15, node type 9, parse 0x6408F0, run 0x640690): finds the root child with label +0x21 == n, resets ancestor cursors, sets the root cursor to it (0x585660), returns 2 (-2 when not found); root 0x649060 loops again on any result other than -1/0/1, so the jump continues in the same tick; unused by shipped scripts | 0x640690,0x6408F0 | C | i38#2.1
- run() codes: 1 done, 0 blocked (keep cursors), -1 EXIT or error (containers reset, pass ends), 2 GOTO (cursor moved, root continues); root return ignored by driver | 0x649060,0x471620 | C | g1#Q2.1, i38#2.1
- `exit` inside SCRIPT("file") include ends only the included pass: EXIT returns -1, include run 0x645D40 returns 0 only for r==0 and 1 for everything else; included root is a standalone 0x63F190 object in script record +0x108 (parent 0), include node keeps the handle at +0x14 | 0x645D40,0x645DE0,0x6409D0 | C | i38#2.1
- Scenario flag banks: 4 dwords per step record (stride 0x1B2, base battle+0x27, idx battle+0x1B-1): +0x18A scenario bits, +0x18E event1, +0x192 event2 (ids 0x11A/0x11B -> 0x4722A0/0x472370), +0x196 event3 (0x11C/0x11D -> 0x4723F0/0x4724C0); no campaign: battle+0x1B5/1B9/1BD/1C1; bit (idx-1)&31 | 0x472000,0x4722A0,0x4723F0 | C | i3#2, i38
- Order record 0x21 bytes (0x4BB950): +0 id, +4 prio i8, +5/+9/+0xD/+0x11 p1..p4, +0x15 team-copy flag, +0x19 issuer recno, +0x1D deadline; queue current order at queue+0x1D (+0x32 flag, +0x36 issuer); 0x4BAC60(unit,id,prio,p1..p4,deadline,flag,issuer) | 0x4BAC60,0x4BB950 | C | i38#2.3
- Team propagation 0x661340: teamFlag!=0 or order 12: every living member of the leader's list gets 0x4BAC60(m,id,prio-1,p1..p4 unchanged,deadline,1,issuer) if tasks (+0x2A5) equal or either 0; order 15 skips class 8; order 12 skips m+0x2D7!=0 or current order 12; then the leader itself (if != issuer, id != 15, same task rule, same order-12 test); order 15 with flag: flag cleared if a living member already has 15 (0x4BB8D0) | 0x661340 | C | i38#2.3 (corrects g5: p4 is not the issuer)
- 0x545900 citizen / 0x545430 cart FOLLOW_UNIT (p1 target, p2 dist default 180, timeout 20000 / 5000): d=0x653150, t=search "T" (always called); d<401: t==0 -> ORDER(16,prio -1,p1,p2,200,0); d>=401: ORDER(16,prio 5,...) + clear target 0x6558D0; 0x545A60 (task 101): rand(100)>=90 -> MOVE_TO_TARGET(7) prio -1 to (p1+(r1-p3),p2+(r2-p3),0), r=0x651010(2*p3) x first, 30000, no p3 guard | 0x545900,0x545430,0x545A60 | C | i38#2.4
- 0x6B1D80 stores body+0x2A2 i16 forward, +0x2A4 f32 cap, +0x2A8 f32 accel; servo 0x6A45A0 (0x6A573A-0x6A5873) when +0x2A2!=0: s=|v|, dir=normalize(body+0x10E) with z taken from normalize(body+0), renormalised; if cap-s>0: v=dir*s, a=dir*accel; else unchanged; +0x2A2==0 ordinary servo a=f(walkDir,v)/dt, z=0 | 0x6B1D80,0x6A45A0 | C | i38#2.2 (corrects i1: not dir*(cap-s))
- Mounted turning 0x43DAB0: clamp min(|gap|,TURN_ANG DAT_00A33740) per call; scheme 3 with DAT_00A5802C==1: result limited to +-15.0 deg around ctl+0xC9 (0x9CFC54, 0x9CFC74=345.0); 270.0 with scheme 3 returns; airborne (+0x213==1) 30.0 deg per call | 0x43DAB0 | C | i1#2.5, i38
- Camera slots: 200-byte (0xC8) each, 0x563C80(i)=base+i*200, current idx *(this+0x2F); 0 gameplay, 1 range/aim mode (only 0x42B3C0 selects it), 2 cut-scene track player 0x427D90, 3 debug free cam 0x562F40, 4 RTS | 0x563C80,0x42B3C0 | C | g4#0, i38
- Minimap click: hit rect 0x717650 (W-211,10)-(W-211+w,10+h); 0x717700 maps the cursor per rotation, wx=lx*mapW/w+originX, wy=originY-ly*mapH/h, valid only on a non-border tile (+0x1F==0); RTS input 0x440B30 then 0x44CFB0(x,y,z,DAT_00A51800&0xC); camera jump 0x717240 only in mode 4 | 0x717650,0x717700,0x440B30 | C (mouse-button gate not traced) | i38
- CONFIG +0x0A difficulty 0..3, default 1 (0x45ACB0(d) also sets +0x00 = i16 0x9FB1CA[d], +0x04 = u8 0x9FB1DB[d]); read as DAT_00A57FC2 by 0x511F80/0x512070 (scale floats 0xA39184/0xA3919C/0xA391A8/0xA39190 for 0/1/2/3) | 0x45ACB0,0x511F80 | C | i38
- CONFIG hardware defaults 0x45A010, mhz=(u64 0xA485EC)/1e6: +0x9C shadows 1 (<=1000) / 2 (<1500) / 3; +0x9D 0 (<=1000) else 1; +0x9E 1; +0x9F 0 (<700) else 1; +0xA0 grass count 500 (<700), ((mhz-700)*11/1300+5)*100 (<2000), else 1600; +0xA4 30 / ((mhz-700)*5/1300+3)*10 / 80; +0xA8 -0.2, +0xAC 1.1, +0xB0 1.0 | 0x45A010 | C | i38#2.5 (corrects "grass default 800")
- Sec18 territory readers 0x4E4BB0 (hero inside) and 0x70EC50 (minimap) loop i<rec+0x27 and switch on rec+0x48+i: rect s0<=x<=s2 && s1<=y<=s3, circle (x-s0)^2+(y-s1)^2 < s8^2, quad four cross products <0 over s0..s7; unused slots never read; terrain keywords 0 camp, 1 town, 2 city; allocator 0x4E4A50 zero-fills the record | 0x4E4BB0,0x70EC50 | C | i38
- Territory load 0x547590: after all CreateTerritory records, qsort by _stricmp(name) (0x4E5960, cmp 0x4E59D0) and recno = sorted index | 0x547590 | C | i38
- D3DRS also used: 40 (0x5BB2E0), 60 TEXTUREFACTOR (0x5FA360), 128 (0x788B81), 136 CLIPPING, 151 VERTEXBLEND (0x602120), 164, 167 | see addr | C | i38
- Planes with +0x100 (flag 0x40 from 0x5D5F60): applier 0x6014D0 keeps 0x40 only for combine mode 0xF/0x10 and reduces the flag word to 0x40; shader linker 0x618E40 then links the scattering fragments, no diffuse/specular write and no fog fragment (fog needs key bit 2, 4 or 8) | 0x6014D0,0x618E40 | C | i38#3.1
- Pause flag DAT_00A500D2 writers: openers (=0) 0x44F750,0x45B8B0,0x65F6A0,0x6BA4B0,0x6C0310,0x6C8D00,0x6D19E0,0x6E0900,0x6E19B0,0x6E4360,0x6ED3E0,0x6F3730,0x6F3C90,0x6F7D80,0x7226A0,0x73C9D0,0x74DA40; closers (=1) 0x440B30,0x45B930,0x6BA810,0x6BFE00,0x6C8D00,0x6D1D30,0x6E09D0,0x6E13C0,0x6E3890,0x6E3A90,0x6ECE80,0x6F43E0,0x6F7E90,0x721270,0x73DB40,0x751750 | see addr | C | i38#2.6 (corrects g8: 0x73C9D0,0x74DA40,0x7226A0 open)
- Main menu reset 0x70D670 (widget offsets from ctor 0x709090): rows +0x6C5/+0xA0B/+0x13DD/+0x1097/+0x2781 (y 224/300/376/452/528) and sub rows +0x1723.. (y 224..432 step 52) to x -512 at 700.0; alab_l -188 / alab_r 1024 at 705.0; lea_l -264 / lea_r 1024 at 990.0; logo_bar (1024,16) at 3840.0; main, alab_s, gold_l, gold_r, sphere, stripe, logo alpha to 0 at 3.75; joan at 1.0714 | 0x70D670,0x709090 | C | i38#3.2
- Options main page buttons: obj+0x34 VIDEO (OPTMENU 35) y 320 delay 650; +0x38 AUDIO (36) y 400 delay 600; +0x3C INPUT (37) y 480 delay 550; +0x40 GAME (38) y 560 delay 500; all x 256, 3500.0 / -1500.0; BACK (462,712) | 0x73CC00,0x73BA80 | C | i38
- t_interf.txr layout: two count lines, N `SECTION|count` lines, a `#` line, then `id|SECTION|index|text` rows, CRLF | | C | i38
- F1 card boxes (216, 418/446/474/501): unit+0x1B0 kills, +0x1B2 kills of tier>=3, +0x1B5 critical attacks, +0x1B7 critical kills; +0x1B5/+0x1B7 counted in 0x509950 only for the controlled hero with critical flag +0x1B4 (kill: victim +0x135==0 and +0x120==0, sound CRITKILL) | 0x6F6280,0x509950 | C | i38#2.7 (corrects i2: not troop counts)
- Mission brief widgets 0x71D2D0: seven title buttons at (256,62)-(768,110) OBJMENU 4,5,6,7,8,44,63; BACK (462,664) 100x30 OBJMENU 9; RESTART MISSION (162,664), LOAD GAME (412,664), NEXT MISSION (662,664) 200x30 OBJMENU 10/11/12; 2D VIEW (387,664) OBJMENU 26 and HELP (537,664) OBJMENU 75, 100x30 | 0x71D2D0 | C (labels S) | i38#2.8
- Workshop bottom buttons 0x6E8F40: BUILD (651,702)-(807,746) WORKSHOP 1; CANCEL (814,702)-(970,746) WORKSHOP 2; HELP (38,702)-(194,746) WORKSHOP 18; no BACK widget | 0x6E8F40 | C (labels S) | i38#2.9
- Minimap neighbours 0x7141A0 in test order: left (u4<0), up (u5<0), down (u7>=th), right (u6>=tw), up-left, up-right, down-left, down-right; 0x71B3B0(zoom,row,col) returns the border record (+0x1F!=0) of the zoom when the tile is missing or an index is <=0, and it is drawn | 0x7141A0,0x71B3B0 | C | i38#3.3 (corrects i24 s3)
- WAVE.RES index: count, then 0x26-byte entries {char[0x22] name, u32}, sorted, binary search with strcmp (0x59BE20) | 0x59BE20 | C | i38
- Voice records ordered by (stricmp bank name +0x37, hash +0x8F); several banks share one array (0x639560 appends and re-sorts) | 0x639560,0x6391C0 | C | i38
- Movies: stream class 0x684650 (video.cpp, IWMSyncReader from wmvcore.dll, shared with music); pump 0x685DD0 returns 1 video (frame copied bottom-up, 16-bit rows, time = t/10000 ms), 2 audio (PCM into an AL buffer 0x59F1A0, queued 0x59F460), 0 end; music volume forced to 0x4D | 0x684650,0x685DD0,0x6D6370 | C | i38#2.10 (corrects i7#7)
- Portrait rule 0x639B40: named hero not found (0x51FD50==0) -> <NAME>1; JEAN_DE_METZ_2 uses hero JEAN_DE_METZ | 0x639B40 | C | i38

Promote to C without text change (old / now): 47 / 47, 63 / 64, 253 / 270, 383 / 401, 430 / 448, 441 / 472, 465 / 501, 474 / 510, 479 / 515, 526 / 580, 535 / 589, 554 / 608, 564 / 618, 567 / 621, 582 / 652, 583 / 653.

Mark as historical: 505 / 553 (zoom factor clause; the tile line 615 replaces it) and 543 / 597 (replaced by the movie line above).

Not settled inside the rows above (small residues, stated so they are not lost):
- Row 182: which mouse-button variable gates the minimap order in `0x440B30`.
- Row 134: the target angle used by the scheme 3 horse-locked branch before the clamp.
- Row 429: the draw order sentence itself (only the fog clause was re-read).
- Rows 497 and 499: the label of each widget is tied by call order in the constructor, not by a disassembled `ECX`.
- Row 383: the meaning of the listed defaults.
