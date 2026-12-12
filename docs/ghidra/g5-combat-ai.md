# g5 - Combat / AI / Stats (Ghidra headless findings)

Scope: Q4.10, Q4.6, Q2.12 remainder, Q2.5 remainder, Q2.19 remainder, Q4.5. Source: `joan.exe` decompiled with Ghidra (VA = repo-doc VA). Confidence tags: C = confirmed-by-code, SI = strong-inference, U = unresolved.
Note: no `internal/combat` or `internal/ai` package exists yet (only `internal/entities`, `internal/physics`, `internal/animation`), so every "GO CHANGE" below is a spec for M9 code or for `internal/entities/unit.go` field names.
Decompiler caveat: stack-passed call arguments are often dropped by Ghidra in this binary. Anything marked "(asm)" was checked against the disassembly.

---------------------------------------------------------------------------
## NEW DISCOVERIES THAT CONTRADICT OR EXTEND THE DOCS (read first)

1. **`EGATK_HP` is NOT dead and `EGATK_MP` is NOT a flat 40 points** (S09 §1, §3.4 and Q2.5 are wrong). Both are PERCENTAGES OF MAX. Energy attack costs `maxEP * EGATK_MP / 100` energy (x EP_CONSUME %) and `maxHP * EGATK_HP / 100` HP. Readers of `EGATK_HP` (global `0xA3CD1C`): `0x437910`, `0x4BCA60`, `0x652C10`. See Q2.5.
2. **AI dispatcher `0x5467B0` only handles types 1..15** (`default: return 0`). Types 16/17/18 (HUMAN_ARCHER_EX / BATTERRAM / CART in the doc list) are not native; they fall to the fallback in `0x49D810` (virtual call on unit `+0x299`). S09 §4 says 18 native types.
3. **AI does NOT run every tick.** Cadence, rate limiting and the "order queue non-empty => no AI" rule are in `0x49D810` (Q4.10 §A).
4. **Task-to-handler table in S09 §4 is wrong for the type-1 handler** `0x531F90`: tasks 3, 4, 5 (RECRUIT_TROOP, HELP_TROOP, FLEE) and 7 (IDLE) are no-ops that `return 1` (idle follows the leader only through task 10). Only task 6 goes to `0x534880`. 2/8 hit the `default` branch (= `0x534090`). See Q4.10 §B.
5. **`get_unit_range` (`0x65B280`) is a pure table keyed by unit-type class** (type-record `+2`), not by the unit; the third and later arguments are ignored (Q4.10 §D).
6. **`SHIFT` direction codes decoded** (1 = MOVE_L, 2 = MOVE_R, 3 = MOVE_B, 4 = JUMP_B) with action ids (Q4.10 §C).
7. **Orders carry a priority** (3rd arg of `0x661340`), live in a per-unit priority queue (`unit+0x2A1`), have deadlines, and a flag arg propagates an order to the whole team (Q4.10 §E).
8. **Unit field `+0x82` in S09 §3.4 is byte offset `+0x104`** (a `short*` index of 0x82 = +0x104, int). It is a unit "tier/class" value (`>= 3` has equipment-driven auto-heal, `>= 4` gets the knock-down invincibility). `+0x139` is not "max HP": potion code sets `+0x139 = new HP` (see Q4.5).
9. **Item use handles only potion sub-types 0x15 (Red), 0x17 (Blue), 0x19 (All).** Green/Yellow (0x16/0x18) have no code path anywhere I looked (Q2.19).
10. **Ring requirement check found** (`0x4A42F0`) with flag strings `BELOW` / `OVER`; it is applied only to carried (inventory) enhancers, not to equipped slots (Q2.19).
11. **`MORALE_DROP` and `MORALE_BASE` are consumed in `0x4FE8C0` (set-morale)**: MORALE_DROP != 0 blocks all morale drops, MORALE_BASE is a floor (Q2.19).
12. **RTS command points are never spent and never displayed through a direct-address read.** `add_command_point` is a debug console command (Q4.6).
13. Knock-down model is a per-unit **stability meter** `unit+0x1CB` (0..100, i16) with the constants wired exactly (Q2.12).
14. Hit-reaction selection by relative angle uses constants +-45 / +-135 degrees (Q2.12 appendix).

Helper scripts (optional re-use): `/private/tmp/claude-501/s/253830098305/scratchpad/agent5/gq5.sh` adds an `o:<regex>` command (scan all instructions whose text matches, e.g. `o:\+ 0x1d1\]`).

---------------------------------------------------------------------------
## Q4.10 - Per-task AI decision rules, cadence, SHIFT codes, range kinds

### A. AI think cadence (`0x49D810`, per-unit update) - C
```
update(unit):
  if (unit.recno == mainChar && unit.+0x102 == 0) || unit.+0x1E6 != 0:   // player controlled / hard-controlled
        playerControl(unit)  [0x4FD630]            ; no AI
  else:
     if unit.+0x2A1 (order queue) != 0 && queue.count(+0x0C) != 0: return   // *** pending orders suppress AI ***
     t = typeTable[unit.+0x3B]
     if unit.+0x247 == 0:                                   // normal case
         if unit.+0x29D == 0: unit.+0x29D = clock + random(500)   // staggered first think
         if unit.+0x29D + t.+0x121 < clock:                 // t.+0x121 = think interval (ms, game clock 0xA500BA)
              0x528440(); 
              if t.+0x125 != 0:                             // AI script/handler id present
                  r = dispatchAI(unit)                      // 0x5467B0
                  if r == 0 && unit.+0x299 != 0: script-object virtual call (+0x0C)
                  unit.+0x29D = clock                        // NB: only assigned when t.+0x125 != 0
     else:                                                  // +0x247 != 0: think every tick, then playerControl(0x4FD630)
```
GO CHANGE (`internal/ai`): per-unit fields `NextThink (+0x29D)`, `ThinkInterval (type +0x121, ms)`, `AIScript (type +0x125)`, `ForceThink (+0x247)`; run `Dispatch` only when the order queue is empty AND `NextThink + interval < clock`. First think is randomised with `random(500)`. The interval itself is data in the type table (`unit.res`, column unknown, loaded by the unit-type loader; `+0x121` / `+0x125` are not yet mapped to a key name: [U], find in `0x4BE...`/unit.res loader).

### B. Per-type handler task table (type 1 `0x531F90`, type 2 `0x5322C0` compared) - C
Preamble of every type handler: if unit dead (`0x42D0E0`: HP<1 and +0x120==0) return 1; call `set_unit_attack_behaviour(unit,"NEAREST")`; `task = get_curr_task` (unit `+0x2A5`, falls back to leader's task if own is 0; helper `0x6520D0`); **if unit is in a hit/knock/die action (`0x6512D0`: action in {0x23-0x28,0x40,0x41,0x42,0x29,0x2A}) -> return 1 (no AI)**.

| Task | Type 1 handler (`0x531F90`) | Type 2 (`0x5322C0`) |
|------|------------------------------|----------------------|
| 0 SPECIAL, 1 ATTACK_PLACE, 9 SCOUT, 18 DEFEND_UNIT, default (2, 8, ...) | `0x534090` | 0,3,4: `0x536390`; 1: `0x536A40`; default 1 |
| 3 RECRUIT, 4 HELP, 5 FLEE | **no-op (return 1)** | 5 no-op |
| 6 DEFEND_PLACE | `0x534880` | `0x5370D0` |
| 7 IDLE | **no-op (return 1)** (plus a tiny leader probe with no effect) | no-op |
| 10 FOLLOW_UNIT | no leader: `0x5377B0`; has leader (`0x4216D0`!=0): `0x534090` | 10 and 18: `0x5377B0` |
| 11 RETREAT | `0x545D50` (shared by all types) | same |
| 12 RTS_MOVE_TO | `0x545EA0` (shared) | same |
| 13 RTS_ATTACK_UNIT | `0x535870` | `0x537F90` |
| 14 APPROACH_PLACE | `0x546050` (shared) | same |
| 15 LARGE_WEAPON_PUSH | `0x535020` | (none) |
| 17 RTS_ATTACK_ITEM | `0x535A20` | `0x538140` |
| 19 internal | `0x535E30` | `0x538730` |
| 101..105 | return 0 | - |

So every AI type has its own copy of the engage/group/attack handlers (type 3 `0x53ABD0`, 4 `0x53CB10`, 5 `0x53F670`, 6 `0x541270`, 7 `0x5432A0`, 8 `0x544C40`, 9 `0x544E00`, 10 `0x545380`, 14 `0x545D00` per the per-type "attack finished" dispatcher `0x546970`). I decoded type 1 (and compared 2); the other 13 families are structurally the same switch with different engage handlers and were **not** decoded one by one [U for per-class differences].

The dispatcher `0x546970` (called when an attack order finishes, from `0x4BF240` etc.) maps AI type -> attack routine (1: `0x535C20`, 2: `0x538340`, 3: `0x53ABD0`, 4: `0x53CB10`, 5: `0x53F670`, 6: `0x541270`, 7: `0x5432A0`, 8: `0x544C40`, 9: `0x544E00`, 10: `0x545380`, 14: `0x545D00`, others return 1).

### C. Shared secondary handlers - C
- **RETREAT `0x545D50`** (task 11): `p1 = task param 1 (place)`, `p3 = task param 3`. Queue `APPROACH_PLACE` (order 14) priority 99, arg p1, timeout 30000 ms. If `0x653F30(p1, unit) == 1` (arrived) or `p3 < 1`: clear task (`0x656410`) and queue `IDLE` (order 11) priority 99. Always returns 1.
  > 2026-12-12 correction: i50 corrects RETREAT end: after clearing, `0x545D50` calls `0x6619D0(u, 11, 99, 0,0,0,0)`, i.e. give_task RETREAT prio 99 with all params 0, so the unit stays in task 11 instead of going idle.
- **APPROACH_PLACE `0x546050`** (task 14): queue `APPROACH_PLACE` priority 1 with place = task param 1. Nothing else.
- **RTS_MOVE_TO `0x545EA0`** (task 12): if the unit is in a hit action (`0x6512D0`) end the task (`0x652370`). Else queue `MOVE_TO_TARGET` (order 7), priority 99, target (x,y,z) = task params 1..3, timeout 20000. Arrival: radius = `REACH_DT` (15), multiplied by 5 when `0x430190(unit)` (hero/mounted [S]) or type class == 8 or `unit.+0x22 > 1`; task ends when squared distance <= radius^2 (corrected by i30e R2: the extra gate is a height check, `abs(trunc(float(p3) - unit.z)) <= 30` on the third task parameter, tested before the planar distance).
- **RTS_ATTACK_UNIT `0x535870`** (task 13), **RTS_ATTACK_ITEM `0x535A20`** (task 17): end the task if the unit is hit-reacting, the target is gone (`0x428B70`) or dead-ish (`0x65C8D0`). If target distance >= 200 (unit) / > 149 (item, `0x95`): queue `APPROACH_ENEMY` (order 12) priority 1, args (target,100,100), 30 s (item: `APPROACH_ITEM` order 13, args (target,100,50)). In range: mode ATTACK, `TURN` (order 10, priority 4) toward target, then the attack routine `0x535C20` (S09 §4.1).
- **LARGE_WEAPON_PUSH `0x535020`** (task 15): siege-weapon pushing; walks the unit to handle slot positions of the weapon (slot index in unit `+0x380`, `MOVE_TO_TARGET` priority 10, 10 s), finishes when the weapon distance (`0x65DDB0`) <= `REACH_DT` and clears the slot fields (`+0x380/+0x384/+0x388`). Details of the slot geometry [U].
- **FOLLOW_UNIT/IDLE with a target, `0x5377B0`**: params p1 = target recno, p2 = follow distance (default 180 when 0). If distance to target > `0x6592C0()` + 200: queue `FOLLOW_UNIT` (order 16) priority 0, flag 1, args (target, p2, `0x6592C0()`), 5000 ms and return. Otherwise run the same engage logic as `0x534090` (including the 0..9 roll below).
- **FLEE**: no code in type 1 (task 5 returns 1). Fleeing is not implemented natively for type 1/2.

### D. `get_unit_range(unit, kind)` `0x65B280` - C
Returns 0 if the unit does not exist. Otherwise a table keyed by the **unit-type record's `+2` field ("class")**; `kind` selects the column; third and later arguments are ignored.

| class (`type+2`) | kind 1 | kind 2 | kind 3 | kind 4 |
|---|---|---|---|---|
| 1 | 800 | 1600 | 2500 | 0 |
| 2 | 600 | 1200 | 2500 | 0 |
| 3 | 600 | 800 | 2500 | 0 |
| 4 | 1000 | 2000 | 2500 | 0 |
| 5 | 250 | 1200 | 1600 | 0 |
| 6 | 250 | 1400 | 1800 | 0 |
| 8 | 400 | 1600 | 1600 | 3200 |
| other | 0 | 0 | 0 | 0 |

Hex check: 800=0x320, 0x640=1600, 0x9C4=2500, 0x4B0=1200, 0xFA=250, 0x578=1400, 0x708=1800, 0xC80=3200. Class meanings: 5 and 6 are excluded from circling (they are close-range-only classes, range 250: siege/ram/heavy [H]); 8 = structures/siege (also special in damage fall-off, `0x509E90`). Kind semantics from the callers: kind 1 = engage/sight radius, kind 2 = place-defence/search radius, kind 3 = "target keep-up" distance, kind 4 = class 8 only.

### E. SHIFT order, order queue and team propagation - C
`SHIFT` (order 6, executor `0x4BF780`): param1 = direction code. The executor sets the action via `0x501190(action,0,1)`:

| code | action id | action name (`0x415820` table) |
|---|---|---|
| 1 | 0x0E | MOVE_L (strafe left) |
| 2 | 0x0F | MOVE_R (strafe right) |
| 3 | 0x10 | MOVE_B (step back) |
| 4 | 0x15 | JUMP_B (backward jump) |

Before acting it calls `0x500D10(0)` (stop movement). The order ends (id cleared) immediately if the unit is in a hit/knock/stand-up/dizzy/energy-attack action (0x40,0x41,0x42,0x3C,0x29,0x4E,0x22,0x1E,0x1F,0x20,0x21). While the unit is already in action 0x0E/0x0F/0x10/0x15/0x16/0x17 it just waits until the clip progress (`0x5045F0`) reaches 0 or the deadline expires, then restores idle (`0x508B90(0,1)`) and clears the order. The engage handler's `random(10)` roll therefore means: 1-4 strafe left (1.5 s), 5-8 strafe right, 9 step back (S09 §4.1 table codes 1/2/3 are now named), roll 0 approach.

Action-id names recovered from `0x415820` (partial; regexp-extracted, ids in hex): 0 DEFAULT, 1 IDLE, 2 IDLE2, 3 IDLE3, 4 IDLE_BAT, 5 IDLEUP, 6 IDLEDN, 7 IDLE_T, 8 JATTBI, 9 TIPTOE, A WALK, B RUN, C T_LEFT, D T_RIGHT, E MOVE_L, F MOVE_R, 10 MOVE_B, 11 MOVE_FL, 12 MOVE_FR, 13 MOVE_BL, 14 MOVE_BR, 15 JUMP_B, 16 JUMP_R, 17 JUMP_L, 18 DOWN, 19 JATTBD, 1A UP, 1B CHAIN, 1C ATTACK, 1D JATTACKB, 1E ENGATK, 20 ENGATK3, 21 ENGATK4, 22 DOWNATK, 23 ATTACKED, 24 ATTKED2, 25 ATTKEDR, 26 BATTKED, 29 DNATKED, 2A DIE, 2B GUARD1, 2C GUARD2, 2D GUARDR, 2E BACK, 2F CLIMB, 32 SHTLOAD2, 33 SHTOUT, 34 SHTOUT2, 35 SHTOUTC, 36 SHTIDLE, 37 SHTIDLEC, 38 SHTOUTH, 3C STANDUP, 3D DIZZY, 3E STOP, 3F STOP_B, 40 KNOCKDN, 41 KNOCKDN2, 42 KNOCKDN3, 43 H_IDLE, 44 H_WALK, 45 H_BACK, 46 H_RUN, 47 H_STOP_B, 48 H_STOP, 49 H_ATTACK, 4C H_LHITED, 4D H_RHITED, 4E H_DROP, 4F H_MNT_L, 50 H_MNT_R, 53 RUSH, 54 PUSH, 55 PUSH2, 56 PUSH_L, 57 PUSH_R, 59.. C_IDLE_A/B and the C_* climb family (0x59-0x67). Missing from the regexp extraction (names exist in the function, ids 0x1F, 0x27, 0x28, 0x30, 0x31, 0x39-0x3B, 0x4A, 0x4B, 0x51, 0x52, 0x58): re-extract with a better parser if needed. Note `0x27`/`0x28` are the side hit reactions (below).

Order queue (`0x661340(unit, order, priority, teamFlag, p1, p2, p3, p4, timeoutMs)` -> `0x4BAC60`): a per-unit queue object (`unit+0x2A1`, 0x3E bytes; count at queue `+0x0C`). Order record: `+0x00 id`? (stored/executed form: `+0x1D` id, `+0x21` priority (signed char), `+0x22/+0x26/+0x2A/+0x2E` params, `+0x3A` deadline = `clock + timeoutMs`). `0x4BAC60` de-duplicates an identical order id (refreshes params) else inserts sorted by priority (`0x4BAE70`). Executor `0x4BAF80` each unit tick: drop expired entries (deadline < clock); if no current order, promote queue head (`0x4BAF10`); if a queued head has higher priority than the current one and `0x4BB3E0` allows, pre-empt (`0x4BB660`). Executors by id: 1 `0x4BBF20`, 2 `0x4BD090`, 3 `0x4BF510`, 4 `0x4BF240`, 5 `0x4BF5F0`, 6 `0x4BF780`, 7/8 `0x4BFA10` (8 = relative to own position), 9 `0x4BFD70`, 10 TURN `0x49CEF0`, 11 IDLE `0x4C25A0`, 12 `0x4BD420`, 13 `0x4BDBC0`, 14 `0x4BDF90`, 15 `0x4BE770`, 16 `0x4BED40`, 17 `0x4A71F0`, 18 `0x4C09A0`, 19 `0x4BC8A0`, 20 `0x4BCA60`, 21 `0x4BCDB0`, 22 `0x4C2680`. Every executor first aborts (id := 0) if the unit is in hit/knock/stand-up actions {0x40,0x41,0x42,0x3C,0x29,0x4E}.

Team propagation: when `teamFlag != 0` (or order 12 APPROACH_ENEMY), the same order is also queued on every living member of the leader's team (leader `0x4216D0`, member list at leader `+0x33`: count at `+2`, recnos at `+3`), with `priority - 1`, deadline unchanged, order param `p4` = the issuer's recno (corrected by i38 2.3: `p4` is passed unchanged, the issuer is a separate record field `+0x19`; the leader also receives the order; the order-12 skip tests the current order only), provided member and leader tasks (`+0x2A5`) are equal or either is 0, members already approaching (order 12) or with a target set (`+0x2D7`) are skipped for order 12, and class-8 members are skipped for order 15 (FOLLOW_FORMATION). Order 15 with the flag first checks whether any teammate already has an order 15 queued (`0x4BB8D0`) and skips re-issuing.

BLOCK order (4, `0x4BF240`): ends for knocked/standing-up units and for units for which `0x430190` is true (heroes/mounted: no block); otherwise plays action 0x2B (GUARD1); while in 0x2B/0x2D it waits for the deadline, then restores idle and calls the per-type attack routine (`0x546970`).

### F. Generic engage handler `0x534090` - re-verified, with additions - C
- `0x590540(0x32)` = `random(50)`: `ATTACK` mode switch from `ACTIVE` happens when `random(50) == 0` (confirmed S09 §4.1).
- The engage radius uses `get_unit_range(kind 1)` and the keep-away test `get_unit_range(kind 1, ..)/2`; "class 5/6" = type-record `+2` in {5,6}.
- The `random(10)` table (S09 §4.1) is now fully decoded: 0 approach (60/60, 30000); 1-4 TURN + SHIFT 1; 5-8 TURN + SHIFT 2 (turn target computed with `0x652EE0`); 9 TURN + SHIFT 3. SHIFT timeout 1500 ms (0x5DC), TURN priority 1 in this handler (`TURN` args = target rotation) and 4 in the RTS handlers.
- Order priorities used by the handlers: approach/place orders 1, TURN 1/3/4, FOLLOW_FORMATION 2 (mode -2) with timeout 10000, RETREAT/MOVE 99.

GO CHANGE summary (new `internal/ai`): implement `OrderQueue` (priority, deadline, team flag as above), `Dispatch` with the type table (types 1..15 only; fallback for other types), the shared handlers above, `UnitRange(class, kind)` as the table in §D, and SHIFT mapping 1->MOVE_L(0x0E), 2->MOVE_R(0x0F), 3->MOVE_B(0x10), 4->JUMP_B(0x15).

Not resolved: per-class differences of the 13 other type handler families; exact `FLEE` for types >2; type-record field `+0x121`/`+0x125` key names; class names behind `+2` (5/6/8).

---------------------------------------------------------------------------
## Q4.6 - How RTS command points are spent

ANSWER: they are **not spent** by any code path that references `0xA5B9F0`. CONFIDENCE: strong-inference (xrefs complete for the absolute address; controller methods scanned).
EVIDENCE: complete reference list of `0xA5B9F0`: WRITE `0x41CB37` (profile load, `0x41C810`: `= profile[+0x40]`), WRITE `0x456971` (`0x456960`: `= MAX_COM`), READ+WRITE `0x522B1B/0x522B24/0x522B2A/0x522B3D` (add-XP `0x5229A0`: `if (unit==mainChar && controllerMode(0xA5B9F8) != 4) { cp += xp; if (cp >= MAX_COM) cp = MAX_COM }`), READ `0x720F5A` (`0x720CA0` profile store: `profile[+0x40] = cp`). No other read exists, so the points are never compared, subtracted or drawn via a direct read (the 18 controller-method thunks at `0x455340..0x456780` and the other `0xA5B9E8` users were scanned for `+8`; none touch it). `0x456960` is reached from the debug console command **`add_command_point`** (`0x454C80`, parse list in `0x454560`, alongside `toggle_fog_of_war`, `kill_team`, `unit_level_up`, `invincible`...): that command just refills to `MAX_COM`.
The dead keys `COM_LIM/COM_TIME/COM_CONS` confirm the original design (drain over time) was removed.
GO CHANGE: keep `commandPoints` only as an XP-fed, capped (`MAX_COM`=2000) profile field (+0x40 in the profile record). Implement no spending and no regeneration over time. Expose a console cheat `add_command_point` = set to `MAX_COM`. Do not render a command bar from it unless a later capture shows one (the HUD never reads it through the global).

---------------------------------------------------------------------------
## Q2.12 remainder

### Knock-down constants - C (users `0x75D540` hit-receive and `0x52C490` per-unit update, `0x501190` set-action)
Model: each unit has a **stability meter** `unit+0x1CB` (i16, 0..100; set through `0x4FEA80(v)`: `v<0 -> 0`, `v>100 -> 100`, else `v`). When it becomes **0** the unit is knocked down: non-mounted: `0x509000(0)` (play KNOCKDN family), mounted/hero (`0x430190`): action `0x4E` H_DROP (+ `0x4FF9F0`, clear byte `+0x356`).
Hit-receive `0x75D540`, melee case (event 1), attacker's animation hit script values (`animscr` rows: `AttackForce` = record `+0x4C`, `VerticalAttackForce` = record `+0x50`; defaults `F=3000`, `V=500` when the attacker has no hit script):
```
if (F + V < T_FALLF  &&  V < V_FALLF)      // T_FALLF = 6000 total force, V_FALLF = 3000 vertical
        stability = stability - (F + V) / F_FALLR       // F_FALLR = 250, integer division; 0x4FEA80 clamps to 0..100
else    stability = 0                                    // immediate knock-down
```
Arrow/ranged (events 2/0x40/0x2000, final branch): `stability = stability(+0x1CB) - ARR_FALL (25)`.
Stability recovery (`0x52C490`, update phase 1, executed at most once per 1000 ms while `stability < 100`, timestamp `+0x1CD`):
- knocked down (action in {0x40,0x41,0x42,0x29}): `stability = ftol(stability + (defense * DEF_FALL + 1.0) * 10.0)`, defense = `0x5238C0` (so `DEF_FALL` 0.2 and defense 10 gives +30 per second);
- otherwise: `stability = ftol((stability + 1) + 10.0 * DEF_FALL)` = +3 per second with `DEF_FALL`=0.2 (the constant `0x9CFC20` = 10.0, `0x9CF784` = 1.0).
- Stand-up delay: when entering KNOCKDN/2/3 or H_DROP (`0x501190`): `unit+0x1D1 = FELL_DUR/5 + rng(FELL_DUR)` (asm: `FELL_DUR/5` + `method(0xA45FA8).random(FELL_DUR)`, i.e. 500 + [0,2500) at 2500). The field `+0x1D1` is only tested `> 0` as a lock in `0x501190` (blocks leaving the down state for non-main living units except by DIE/hit), cleared to 0 when a DOWN attack lands (`0x75DE87`), and **I found no code that decrements it** (opscan for `+0x1D1`: only the sites above and copy code `0x7C7ab0`). The actual stand-up trigger (STANDUP 0x3C) therefore comes from another path; unresolved [U].
GO CHANGE (`internal/combat`, hit-receive): add `Stability int16` (+0x1CB), `StabilityStamp`; implement exactly the three formulas above; constants as int (`atoi`): `T_FALLF=6000`, `V_FALLF=3000`, `F_FALLR=250`, `ARR_FALL=25`, `FELL_DUR=2500`; `DEF_FALL` float 0.2.

### Hit-reaction direction selection (found alongside) - C
Relative angle `a` = `0x505960(attacker recno)` (degrees, -180..180): `|a| <= 45` -> action `0x23` ATTACKED; `-135 <= a < -45` -> `0x27`; `45 < a < 135` -> `0x28`; otherwise (behind) -> `0x26` BATTKED. Applies to melee hits when the attacker is in action 0x1C ATTACK / 0x49 H_ATTACK. If the attacker is in an energy/rush action (0x1E-0x21, 0x53) the victim is only knocked down with 50% (`random(2)==1`, `0x509000(0)`), otherwise unaffected by direction. (Constants `0x9D7C64` -45.0, `0x9D7C60` -135.0, `0x9D7C5C` 135.0, `0x9CFC14` 45.0.)

### `INVC_DUR` - C
In `0x501190`, entering action 0x40/0x41/0x42/0x4E: `if (unit.+0x104 >= 4 && unit.+0x1DD < INVC_DUR) unit.+0x1DD = INVC_DUR (6000)`. `+0x1DD` is decremented by the frame delta (`DAT_00a500be`) in `0x52C490` and tested `!= 0` in the hit tests `0x5048B0`/`0x5051E0`/`0x505650` (invulnerable to normal hits while > 0, except against DOWN attack action 0x22). **Correction to S09 §3.4: the gate is `+0x104 >= 4` (int), documented as `+0x82`.** The unit is ms (delta timer).

### `BLOCKANG` - consumers verified, unchanged: `0x5048B0`/`0x5051E0` (half angle 70 deg) - C (previously resolved).

### `CHAINPRO` - C
Global `_DAT_00A33744` (loaded by `0x454090` from `{CHARMOVE}`), read in `0x438820` (player chain input): `elapsed(0x42FD60) <= (CHAINPRO / 1000.0 * duration(0x42FDD0)) / comboLevel(controller +0x9D, signed byte)`; `0x9CF778` = 1000.0 verified. If the action row's `+0x0F` char (CHAINAVAIL) == ' ' the chain is refused. On success: action `0x1B` CHAIN, `combo++` (**no cap**; signed byte), controller `+0x96 = 1`, `+0x97 = clock`. Matches S09 §3.2 step 6; add: no upper cap on the combo counter (a byte increment can wrap at 127).

### `LD_FM_DT`, `CLB_IDLE` (additional users)
`LD_FM_DT` (`0xA3CC74`, 160000): read in `0x4BE770` (FOLLOW_FORMATION executor, squared distance to the leader beyond which the formation target is dropped), `0x4FA0F0`, `0x45DE50`: it is a **squared** distance (400^2). `CLB_IDLE` unchanged. `REACH_DT` (15) users: movement executors `0x4BD420/0x4BDF90/0x4BE770/0x4BED40/0x4BFA10/0x4BFD70`, `0x52DAA0`, `0x545EA0`, `0x535020` (arrival radius, doubled for class-8/hero cases in `0x4BE770`: `2*REACH_DT` when hero or class 8 or `unit.+0x22 > 1`).
`FELL_DUR`, `T_FALLF`, `V_FALLF`, `F_FALLR`, `ARR_FALL`, `DEF_FALL`: see above.

---------------------------------------------------------------------------
## Q2.5 remainder - how ENERGY_PT combines with EGATK_MP

ANSWER (C): they do not combine; they pay for different actions.
1. **Energy attack (action 0x1E ENGATK)**: cost does NOT use the action row's `ENERGY_PT`. `costEP = ftol( epConsume * ((float)(maxEP * EGATK_MP) / 100.0) / 100.0 )`, `costHP = ftol( maxHP * EGATK_HP / 100.0 )` (asm `0x437997`: `FILD maxEP; FIMUL [0xA3CD28]; FDIV 100.0f`, then `FILD epConsume; FMUL; FDIV 100.0f; ftol`; `0x4379E2`: `FILD maxHP; FIMUL [0xA3CD1C]; FDIV 100.0f; ftol`). `maxEP = 0x523700`, `maxHP = 0x523320`, `epConsume = 0x497E10(0x15, recno)` (starts 100, hero enhancers only, Yahve ring 30 gives 30%). So with maxEP 30 and EGATK_MP 40: 12 EP; with maxHP 60 and EGATK_HP 20: 12 HP (the config comment "ENERGY_ATTACK_MP 12 / HP 12" matches exactly the starting Joan values!).
   - Player/auto start `0x437910(unit, pressed)`: requires `pressed`, `0x500BA0` (can act), `unit.+0x213 != 1`, `unit.+0x23F == 0`, `EP >= costEP`, **`HP > costHP`** (strict), a valid action row (`0x500D40(0x1E)` or `0x50D4B0` skill != 0). Effects: action `0x1E`, `0x462810(0x45,0)` (sound/fx), `EP -= costEP`, `HP -= costHP`, EP-regen timestamp `+0x151 = clock`.
   - Order 20 ENERGY_ATTACK executor `0x4BCA60` (AI/orders): same costs; **units hostile to the main character (`0x5094D0` true) pay nothing** (EP/HP not deducted, `bVar1=false`).
   - Script `can_energy_attack` (`0x652C10`): hostile-to-player units always return 1; others need `EP >= costEP` and `HP > 3 * costHP`, and a hit-script row for action 0x1E with skill/flag conditions.
   - The mouse/RTS command object (`0x43A7D0` / `0x43ACB0`, state field `+0xDD`) additionally tests/subtracts the **raw** value `EGATK_MP` (40 points, `0x4FE5D0(EP - 40)`) when the command moves from state 1 to 2, and falls back to a normal attack if `EP < 40`; this is a separate pre-charge in that UI object and the only place the raw 40 is used. State 3 then calls `0x437910(1)` (percent costs above). [S for the UI semantic, C for the arithmetic.]
2. **RUSH attack (action 0x53, order 21 `0x4BCDB0`)**: cost = the action row's `ENERGY_PT` (action record `+0x18`), scaled for equipped units: `if (unit.+0x1C1 != 0) cost = epConsume(0x15) * ENERGY_PT / 100` (integer), requires `cost <= EP` (and `0x500D40(0x53)`: row `ENERGY_PT < EP` strictly, plus skill 0xC); then `EP -= cost` (`0x4FE5D0`).
3. `ENERGY_PT` for other actions (e.g. `JOAN` ENGATK 10, `B` 5): no consumer found in the scanned code (`0x500D40`, `0x437910`, `0x4BCA60`, `0x4BCDB0`). Treat it as unused for them [U: a full scan for readers of action-record `+0x18` was not done].
4. `HATK_MP` (6): confirmed dead (only the loader writes `0xA3CBD0`).
GO CHANGE: replace the "subtract EGATK_MP=40" model by the percent formulas above (both as `ftol` truncation, float32 intermediates); add `EP_CONSUME` multiplier; the HP cost and the strict `HP > cost` precondition are required; enemy hostile-to-player units are free; `RushCost = ENERGY_PT * epConsume / 100` for heroes only. Remove "EGATK_HP dead" from S09.

---------------------------------------------------------------------------
## Q2.19 remainder - potions, ring requirements, MORALE_DROP

### Potions
ITEMTYPE rows in `STD.SET` appear in the order R, G, B, Y, A under CLASS POTION, matching item-type codes 0x15, 0x16, 0x17, 0x18, 0x19 (the code uses 0x15/0x17/0x19 for Red/Blue/All) [SI].
- Use paths (`0x6D8AC0` inventory use, `0x43B990` EP quick-use, `0x4FD980` AI auto-heal): **only sub-types 0x15 (Red -> `0x50B4F0` HP), 0x17 (Blue -> `0x50BA00` EP), 0x19 (All -> `0x50BCD0` HP+EP)** are handled. **Green (0x16) and Yellow (0x18) have no effect in code** [SI: not handled in any of the three consumers; they fall through to the generic "UseImmediately/mission item" branch]. GO: treat as inert (consumable but no stat change), `Damage` 50 unused.
- Amount = item record `+0x4E` (the item.res `Damage` field). `0x50B4F0` Red: `HP = min(maxHP, HP + v)`; sets `unit.+0x139` to the new HP too; overflow `v - applied`: if the user is a team member (`unit.+0x33 == 0`, i.e. not a leader) the overflow is given repeatedly to the living teammate of its leader (`0x4216D0`) with the lowest HP fraction that is below max; if the user is a leader (`+0x33 != 0`) every living team member gets `v/2` (capped). `0x50BA00` Blue does the same on EP (`0x4FE5D0`, cap `0x523700`), team members get `v/2` each. `0x50BCD0` All applies both (HP overflow redistribution, EP to everyone as `v/2`).
- Fails (not consumed) when the user is dead (unless forced `param_3`), or when `param_4 == 0` and HP/EP is already full: Red/All always pass `param_4 = 1` from inventory (consumed even at full HP), Blue passes 0 (refused at full EP).
- AI auto-heal `0x4FD980`: only for units that are not the player-controlled main character (the main character is skipped unless controller mode `0xA5B9F8 == 4`); trigger `HP / unit.+0x13D < INDANGER (0.2)`; picks the Red potion (type 0x15) whose `v - missingHP` (abs, `0x7B29A4`) is smallest, falls back to All (0x19); consumes one, plays `spiritual.txt` effect. Requires equipment container slots `+0x16`/`+0x1A` populated and unit tier `+0x104 >= 3`.

### Ring requirement check - C (`0x4A42F0`, called from `0x497E10`)
Each enhancer has requirement entries `{type, V, I, flag}` (16 bytes, item `+0x249`, count `+0x245`), loaded by `0x4A0160` from `EffectiveRequirementType/Value/IncValue` plus a flag word: **`BELOW` -> 0, `OVER` -> 1** (string at `0x9D41E0` is `"OVER"`, not ABOVE). Threshold `thr = V + (itemLevel - MinLevel) * I`.
Types: 1 HP -> compare `HP` with `maxHP * thr / 100` (percent); 2 EP -> `EP` with `maxEP * thr / 100`; 3 STR (`0x5237E0`), 4 DEX (`0x523860`), 5 DEF (`0x5238C0`), 6 LEADERSHIP (`0x523920`), 0x12 (18) morale (`0x5103C0`), raw values vs `thr`.
Result: `flag == 0 (BELOW)`: effect is **active only while current <= thr**; `flag == 1 (OVER)`: active only while current >= thr. All entries must pass. (The "off once HP over 50" text matches BELOW.)
Where it applies: `0x497E10` combines (1) the two equipped slots and the weapon socket with NO requirement check, then (2) **carried (inventory) enhancer instances**: for each instance only the best level of its item type counts (an instance is skipped if another with the same type id has a higher level, or equal level and a higher index), and the requirement check `0x4A42F0` is applied. GO: implement exactly this (S06 §3.1 combine rules unchanged).

### MORALE_DROP / MORALE_BASE - C for the code, U for item data
`0x4FE8C0` set-morale(unit, new): if `new < unit.morale(+0x163)` and the unit has a team (`+0x31 != 0`) and its leader exists with equipment: `drop = 0x497E10(0x13)`; **if `drop == 0` return (no change)**; `floor = 0x497E10(0x12)` (MORALE_BASE, rule max, default 0); if `floor < morale` return (no change); if `new < floor` then `morale = floor` and return. Else `morale = clamp(new, 0, 100)`. In `0x497E10` the combine for 0x13 is "start at 100, `return 0` as soon as any active enhancer has a non-zero value". So MORALE_DROP (Gryphon ring) is a protection flag: with a non-zero value in an active enhancer, morale drops are suppressed (result 0 => `return`). The shipped Gryphon ring V=0/I=0 would never zero it; the real effect depends on its item.res value [U: re-read the ring's `AdditionalEffectValue`]. Caveat: the call passes the unit's own `+0x1C1` equipment object while the guard tests the leader's; non-hero followers appear to hit a null equipment pointer unless every unit has a (possibly empty) equipment object [U].

---------------------------------------------------------------------------
## Q4.5 - Unit-record field map additions (offsets confirmed in code)

| Offset | Type | Meaning | Evidence |
|---|---|---|---|
| `+0x00` | i16 | recno | everywhere |
| `+0x02` | i16 | nation id | `0x4B6860` hostility |
| `+0x0E/+0x12/+0x16` | f32 | position x, y, z | `0x4BE770`, `0x75D540` |
| `+0x22` | i32 | unit "group/size" counter (`>1` selects larger arrival radius) [H] | `0x545EA0`, `0x4BE770` |
| `+0x26` | i16 | AI type 1..18 (only 1..15 native) | `0x5467B0` |
| `+0x31` | i16 | team id (0 = none) | `0x4FE8C0`, `0x64F320` |
| `+0x33` | ptr | team member list (leader only): `+2` u8 count, `+3` i16 recnos; `+0x38..+0x54` formation state | `0x661340` |
| `+0x37` | i16 | team leader recno (self = leader) | `0x4216D0` |
| `+0x3B` | i16 | unit-type id -> `0x42D0A0` type record | many |
| `+0x102` | i16 | "ai-controlled/alive" flag (0 + main char => player control) | `0x49D810` |
| `+0x104` | i32 | unit tier (>=2/3/4 gates: auto-heal, INVC_DUR) | `0x4FD980`, `0x501190` |
| `+0x114` | i32 | HP-regen enable (-1 disables) | `0x52C490` |
| `+0x118` | u32 | HP-regen timestamp (every `RECOV_HP` ms; HP += max(1.0, defense*DEF_HP_R), asm `0x52CEBB`: `HP + (defense*0.1 > 1.0 ? defense*0.1 : 1.0)`) | `0x52C490` |
| `+0x120` | i32 | state flag (dying/alive; dead = HP<1 and `+0x120==0`) | `0x42D0E0` |
| `+0x135` | i32 | HP | |
| `+0x139` | i32 | **HP mirror** (set equal to the new HP by potions), not max HP (correct S06 §2) | `0x50B4F0` |
| `+0x13D` | i32 | max-HP used by INDANGER test | `0x4FD980` |
| `+0x145` | i32 | energy (EP) | |
| `+0x151` | u32 | EP-regen timestamp (every `RECOV_T`=10000 ms: EP += `RECOV_MP`; `+0x151` also reset to clock when an energy attack is paid) | `0x52C490`, `0x437910` |
| `+0x15D` | i16 | armour level | |
| `+0x163` | i16 | morale 0..100 | `0x4FE8C0` |
| `+0x1BC/+0x1BE` | ptr | arrays of the unit's slaved units (K = type `+0x1AD`) | `0x64F320` |
| `+0x1C1` | ptr | equipment object | |
| `+0x1CB` | i16 | **stability (balance) meter 0..100** | `0x4FEA80` |
| `+0x1CD` | u32 | stability-regen timestamp (1000 ms) | `0x52C490` |
| `+0x1D1` | i32 | knock-down lock (see Q2.12) | `0x501190` |
| `+0x1DD` | i32 | invincibility timer (ms, decremented by frame delta) | `0x52C490` |
| `+0x1E1` | u8 | "down attack taken" flag | `0x75D540` |
| `+0x1E6` | i32 | hard-control flag (skips AI) | `0x49D810` |
| `+0x1F5/+0x1F9` | i16 | summoner/summoned recno links (death cascade) | `0x64F320` |
| `+0x213/+0x21B/+0x21D/+0x219` | i16 | current action's position/movement/combo selectors and previous action id (`+0x219`) | `0x500D40`, `0x501190` |
| `+0x215` | i16 | current action id | |
| `+0x226..+0x233` | char[] / u8 | combo string buffer (`+0x226 + index` char), index at `+0x233` | `0x5048B0`, `0x4BCA60` |
| `+0x23F` | i32 | energy-attack lockout | `0x437910` |
| `+0x247` | i16 | force-think-every-tick flag | `0x49D810` |
| `+0x299` | ptr | script-object fallback for non-native AI types | `0x49D810` |
| `+0x29D` | u32 | next AI think stamp | `0x49D810` |
| `+0x2A1` | ptr | order queue object (0x3E bytes, count at `+0x0C`) | `0x661340` |
| `+0x2A5` | i32 | current task id (0 = inherit leader's) | `0x652190`, `0x6520D0` |
| `+0x2AA/+0x2AE/+0x2B2` | i32 | task parameters 1..3 (target recno / place / x,y,z) | `0x652190` |
| `+0x2D7` | i16 | current target recno (last attacker / chosen target) | `0x75D540` |
| `+0x2DF` | i16 | AI attack chance % | `0x535C20` |
| `+0x2E3` | i16 | last attacker recno (energy hit) | `0x75D540` |
| `+0x2F1` | ptr | action table / hit-script set | |
| `+0x2F5` | ptr | model/animation object | |
| `+0x371` | i16 | "reaction handled" flag, set to 1 at end of hit-receive | `0x75D540` |
| `+0x378/+0x37C` | ptr | slot arrays | |
| `+0x380/+0x384/+0x388` | i32 | siege-weapon handle slot index and flags (`-1` = none) | `0x535020`, `0x64F320` |
| `+0x3C9` | i32 | controller/rts-group tag | `0x6520D0` |

Type record (`0x42D0A0(unit+0x3B)`): `+2` class (1..8, drives ranges, damage fall-off, siege), `+4` name string (`"AUTOBOW"` compare), `+0x118` unit kind (0xB,0xC,0xD special, 4/5/6/9/10 mounts-ish), `+0x120` flag byte, `+0x121` AI think interval (ms), `+0x125` AI id, `+0x1AD` slot count, `+0x1B9` slot flags, `+0x1C3` default model state.
Existing doc fields verified: `+0x135` HP, `+0x145` energy, `+0x159` defense (via `0x5238C0`), `+0x163` morale, `+0x1C1` equipment, `+0x215` action, `+0x2DF` attack chance, `+0x118/+0x151/+0x1CD` timestamps are the HP/EP/stability regen stamps (their identical deltas in the saves are explained).
GO CHANGE (`internal/entities/unit.go`): add typed constants for the offsets above (`UnitOffTeam=0x31`, `UnitOffLeader=0x37`, `UnitOffType=0x3B`, `UnitOffStability=0x1CB`, `UnitOffInvincible=0x1DD`, `UnitOffTask=0x2A5`, `UnitOffTaskP1/2/3`, `UnitOffOrderQueue=0x2A1`, `UnitOffNextThink=0x29D`, ...) and reclassify `+0x139` as HP mirror (keep `Raw`).

---------------------------------------------------------------------------
## Resolved / unresolved summary
- Q4.10: partially resolved. Cadence, dispatcher coverage, type-1/2 task tables, RETREAT/RTS/APPROACH/FOLLOW handlers, SHIFT codes, `get_unit_range` table, order-queue semantics: resolved. Unresolved: other 13 type families' differences, FLEE for types >2, LARGE_WEAPON_PUSH geometry, class names, think-interval key.
- Q4.6: resolved (no spending).
- Q2.12: knock-down constants, INVC_DUR gate, CHAINPRO resolved; stand-up trigger unresolved.
- Q2.5: resolved for ENGATK and RUSH; ENERGY_PT of other actions unresolved (no consumer found).
- Q2.19: Green/Yellow = inert (SI), ring requirement resolved, MORALE_DROP semantic resolved (data value unresolved).
- Q4.5: extended (table above); still [U]: `+0x02A`, `+0x02E`, `+0x01A`, `+0x2A5..+0x2C3` partly.
