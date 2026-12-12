# i44 - AI target field +0x2D7: writers, search, formation and engagement

Scope: every write to unit `+0x2D7` (AI enemy target, i16 recno), the enemy search `0x6517C0 -> 0x54B480`, the FOLLOW_FORMATION / engage interplay for team members, and target sharing. Sources: text dump decompiles, `dis.sh` for x87 arguments, raw reads of `joan.exe` for doubles. Go files read for comparison only: `internal/engine/ai_search.go`, `internal/engine/ai_exec_t3.go`, `internal/ai/queue.go`, `internal/ai/melee.go`, `internal/engine/ai_play.go`.

## Summary (surprises first)

1. **The search itself writes the target.** For every filter whose first letter is `E` (`"E"`, `"EP"`, `"EK"`, `"EGC"`), `0x54B480` clears `+0x2D7` whenever the current target fails the keep test. After the scan it draws `rand(100) < 51` and, on success, writes `+0x2D7 = best`, where best may be 0. It returns `best` whatever that roll gives. Callers never write the search result back; only `set_unit_target_unit_recno(u, 0)` (`0x6558D0`) and the hit handler write the field.
2. **Every `E` search draws from the game RNG.** A successful keep costs exactly one draw (the 96% roll) and returns before the final roll. Every other `E` search draws the final 51% roll, plus the keep roll when the old target was alive and in range, plus any replace rolls.
3. **The scan's distance gate shrinks.** The first gate compares the candidate's d2 with `bestD`. `bestD` starts at r^2 but is overwritten with the chosen candidate's distance in modes 1 (NEAREST), 4 and 5. Later candidates farther than the current best are skipped before LOS, before the filters and before they count toward the cap.
4. **Narrower searches clear a valid target.** A unit with a target 180 away that calls `search("E",150)` loses the target (cleared, then 49% left at 0), even though the next call `search("E",200)` in the same think finds it again.
5. **The keep test is not the scan test.** It does not re-check hostility, type mask or class 8. It skips `angle1` but applies `angle2`. It needs `+0x339 != 0` and clear line of sight; with `+0x339 == 0` the target is always cleared.
6. **Members never copy the leader's target.** The FOLLOW_FORMATION executor finishes the order as soon as the member's own `+0x2D7` is alive and planar-nearer than its frozen slot. The port never writes the target, so `T` is 0 at every think and members keep walking to the slot frozen at order start. That is the observed drift.
7. **The cached formation slot is frozen per order instance.** Re-issuing FOLLOW_FORMATION while one is current or pending is a no-op (`0x4BAC60` de-duplication), so the slot refreshes only when the order ends.
8. **Two of the four tests encode wrong expectations** (Stickiness96, ExPlaceNoDraw). The other two use an invariant ("target != 0 at the last tick") that the original does not hold. See section 6.

---

## Q1. Every write to `+0x2D7`

**ANSWER.** Complete list. The search was `dq.py g '0x2d7'` over all 18.8k functions, plus a check that no `[0x2d7]` or byte/short-array alias exists (0x2D7 is odd, so no short- or int-indexed alias is possible).

| # | Function | Condition | Value |
|---|---|---|---|
| W1 | `0x54B480` search, keep pre-pass (lines 170-234 of the decompile) | filter[0]=='E' and current `+0x2D7` is a valid recno, and the keep test fails (any reason, see Q2) | 0 |
| W2 | `0x54B480` search, after the scan (line 301) | filter[0]=='E' and `rand(100) < 51` (0x33) | `best` (0 when nothing found) |
| W3 | `0x54B480` line 297 | same block, but only reachable when `+0x2D7` is still valid and alive after the pre-pass, which never happens for `E` (every pre-pass failure clears it, every success returns early) | dead code |
| W4 | `0x6558D0` = script built-in 0x60 `set_unit_target_unit_recno` (string `0xA1B898`) and native AI | unit valid | arg 2 |
| W5 | `0x75D540` hit handler, event 1 (melee) and 0x10 (throw, sub 1) | **victim**: own `+0x2D7` invalid (`0x428B70` true; a dead-but-existing target does NOT count) and victim action `+0x215` not in {0x1C,0x49,0x30,0x32,0x36,0x33,0x39,0x38} | attacker recno (event `+0xE`) |
| W6 | `0x75D540`, events 1 and 0x10 | **attacker**: own `+0x2D7` invalid or dead (`0x42D0E0`) | victim recno |
| W7 | `0x75D540`, events 2/0x40 (projectile) and 0x2000 (area, second damage pass) | **victim**: own target invalid or dead; no action gate | attacker |
| W8 | same | **attacker**: own target invalid or dead | victim |
| W9 | same (projectile and area only, not melee/throw) | **victim's leader** `0x4216D0` (self when the victim leads): leader's `+0x2D7` invalid (no dead test) | attacker |
| W10 | `0x544CB0` AUTOBOW (type 9) | target found, attack mode, `|0x652F80(u,e)| >= 10` | 0 |
| W11 | `0x4E8500` bribe (nation change) | always: own `+0x2D7/+0x2D9/+0x2DB = 0`; when own `+0x339 != 0`, every unit in the list `0x54EE10` (linked by `+0x33D`) whose `+0x2D7` or `+0x2DB` equals the bribed recno gets it zeroed | 0 |
| W12 | `0x4C9930` unit read from a 0x432-byte record (spawn/load) | always | 0 (also `+0x2D9`, `+0x2DB`, `+0x2DD`) |

Callers of `0x6558D0(u,0)` (W4): leader preambles `0x534090` (type 1), `0x53B610` (type 4), `0x540070` (archer 6), `0x543800` (cannon), all when `search("L",1000) == 0`. Follow-unit preambles `0x5377B0`, `0x5392D0` (`d > R+200`), `0x542820` and `0x53E9D0` (`d > R+150`), `0x545430` (cart, `d >= 401`) and `0x545900` (citizen). Script `0x649920` case 0x60 writes an arbitrary value.

Excluded look-alikes: `0x5F6770`, `0x600C20` and `0x600E50` store 4-byte values at `+0x2D7` of a different class (it has a vtable at `param_1[2]` and D3D-style release calls), so they are not unit fields.

**Clearing on death:** there is none. A dead target stays in `+0x2D7`. Every reader validates lazily: `0x428B70` checks that the record exists, and `0x42D0E0` (dead = `HP +0x135 < 1 && +0x120 == 0`). `"T"` checks existence only, not death.

**Paired fields.** The original has **no target timestamp and no stickiness counter**. Stickiness is a fresh `rand(100) < 96` on each search call. Related fields:
- `+0x2D9`: item target. It is the `"T"` of the item search `0x6519D0 -> 0x503680`.
- `+0x2DB`: shoot target unit, written by the SHOOT executor `0x4BD090` from order p2 and read by projectile aim `0x50ACA0`.
- `+0x2DD`: shoot target item.

None of them is touched by the unit search.

**CONFIDENCE.** [C] for the list and conditions. [S] for the event names of the `0x75D540` branches (switch cases 1, 0x10, 2/0x40, 0x2000 read from the decompile).

**EVIDENCE.**
- `0x54B480:170-234,297,301`; `0x6558D0` body: `if valid: unit+0x2D7 = param_2`.
- `0x75D540` decompile lines 108-125 (case 0x10), 240-266 (0x2000), 370-395 (2/0x40) and 515-540 (case 1). Leader write: `iVar5 = 0x4216D0(); if 0x428B70(leader+0x2D7) != 0: leader+0x2D7 = event+0xE`.
- `0x544CB0:34`; `0x4E8500:107-120`; `0x4C9930:74-77`.

**Go spec.**
- `onHit` (`internal/engine/ai_play.go`) overwrites the victim's target unconditionally whenever `!noRetargetAction`. The original keeps the victim's current target if the record still exists. For melee and throw it requires `invalid(victim.target)`. For projectile and area it requires `invalid || dead`, with no action gate.
- Add the leader write for projectile and area hits.
- The hero is not excluded in the original; the write is harmless.

---

## Q2. The enemy search `0x54B480` (wrapper `0x6517C0`)

**ANSWER.** Signature `search(u, filter, r, fromLeader, place, ang1, ang2)`; returns 0 when `u+0x335 == 0`; `r == 0 -> 1600`.

**Order of operations (filter[0] == 'E'):**

```
if filter[0]=='T': return valid(u.2D7) ? u.2D7 : 0              // no dead test
ldr = 0x4216D0(u)            // self if u leads, else unit(u+0x37) or 0
if fromLeader && ldr && ldr != u: C = ldr.pos  else: C = u.pos; fromLeader = 0
skipBld = u.class in {5,6} || (u.class==8 && u.type+0x118 in {4,5,6,9,10,12})

// ---- keep pre-pass (only filter[0]=='E' and valid(u.2D7)) ----
if valid(u.2D7) && filter[0]=='E':
  t = unit(u.2D7)
  if !dead(t) && t+0x114 != -1 && |C - t.pos|^2 (3-D) < r*r && rand(100) < 96:
     ok = true
     if !skipBld && u.model+0x5C && t.model+0x5C && u+0x102 != 0:
        both inside buildings (0x6AF310 ... +0x212/+0x20E) of the same group
        but different building record (+0x70)  -> ok = false
     if t+0x384 slot valid and that engine's type+0x118==0xB and slot kind byte == 2 ('F' operator) -> ok = false
     if ok:
        if filter[1]=='P':
           if place invalid (0x456CA0 != 0) or t not inside place (0x60D5F0): ok = false
        if ok && ang2 != 0 && |trunc(0x505B50(t))| > ang2: u.2D7 = 0; goto scan
        if ok && u+0x339 != 0 && LOS(u, t) clear: return u.2D7      // KEEP, no scan
     u.2D7 = 0
  else: u.2D7 = 0                       // dead, out of range, or the 4% roll
scan:
if filter[0]=='L': ... (leader-in-range branch, unchanged)
best = 0; bestD = r*r; cap = r<200?2 : r<1000?5 : r<2000?10 : r<3000?20 : 100; n = 0
for each grid cell in box C +- r (0x5EF610), while n <= cap:
  for each scene body in the cell list:
    skip own body, bodies with kind != 0xB
    c = unit; skip (c.HP<1 && c+0x120==0) || c+0x114 == -1
    skip building mismatch (same rule as above, unless skipBld)
    d2 = |C - c.pos|^2 (3-D);  skip d2 > bestD        // bestD starts r*r, shrinks in modes 1/4/5
    'E': skip !hostile(u,c) (0x5094D0); skip u+0x339 == 0; skip LOS blocked;
         skip 0x432B90()==2; skip !(c.type+0x11C & 1); skip c.class==8;
         skip c is an 'F' operator of a class-0xB engine;
         'P' second letter: only when the place is valid, skip c outside it
    rc = r; if c.class==0 && r >= 400: rc = trunc(r / 1.2)
    skip d2 > rc*rc
    ang1 != 0: skip |trunc(0x505960(c))| > ang1;  ang2 != 0: skip |trunc(0x505B50(c))| > ang2
    n++
    select by u+0x16B (below)
if filter[0]=='E':
  if rand(100) < 51:                    // ALWAYS drawn for 'E'
     (block for a still-valid target: unreachable, see W3)
     u.2D7 = best
return best
```

**Selection modes** (`u+0x16B`, set by `set_unit_attack_behaviour`):
All of this happens after the first gate `d2(centre) <= bestD` (line 346). `bestD` (local_68) starts at `r*r`. Modes 1, 4 and 5 overwrite it with the chosen candidate's distance; modes 2 and 3 never touch it, so their gate stays `r*r`.
- **1 NEAREST.** With fromLeader, `d2` is **recomputed from u's own position** (`0x60CC90(u+0xE, c+0xE)`) after the range gates. Quirk: `bestD` then holds a self-distance, while the next candidate's first gate compares its centre-distance against it. The first accepted candidate is taken when `rc*rc <= bestD`, which is true while `bestD` is still `r*r`. The comparison uses `r*r` (`param_3 * param_3`), not `rc*rc`, so a class-0 candidate with `r >= 400` is also auto-taken (corrected 2026-12-12, see the note below). Then `d2 < bestD && rand(100) < 51` replaces. Equal distance never replaces.
- **2 WEAKEST.** `hp + extra*maxHP`. The first is taken; strictly lower and `rand < 51` replaces.
- **3 tier** `+0x104`. The first is taken; strictly higher and `rand < 51` replaces.
- **4 class priority.** Archer classes 5/6 are preferred. The first candidate is taken (`bestD == r*r` or `best == 0`). After that:
  - non-archer candidate over an archer best: needs `d2 < bestD/2.0`;
  - non-archer over non-archer: `d2 < bestD && rand < 81`;
  - archer over archer: `d2 < bestD && rand < 81`;
  - archer over non-archer: replaces unconditionally.

  Every case first had to pass the shrinking gate `d2 <= bestD`.
- **5 ranking** `0x527790(type)`. Higher ranking replaces at once, but only among candidates inside the current `bestD`. Equal ranking with `d2 < bestD` needs `rand < 81`.

`rand` short-circuits: it is drawn only when the distance or value comparison already holds.

**Constants.**

| Name | Value | Note |
|---|---|---|
| default range | 0x640 = 1600 | |
| keep | `< 0x60` = 96% | |
| final write | `< 0x33` = 51% | |
| replace | 51% or `< 0x51` = 81% | 81% in modes 4 and 5 |
| class-0 divisor | double 1.2 at `0x9D7568` | gate `cmp r,0x190; jl` |
| LOS eye height | `trunc(type(u)+0x109 * 0.8f)` | `0x9D727C` = 0.8f, added to u.z |
| mode-4 divisor | 2.0 | `0x9CF794` |

LOS runs from `(u.x, u.y, u.z + eye)` to the candidate's feet. It uses `0x560D80`, `this = u+0x339`, and returns nonzero when blocked.

**Current target vs a nearer candidate:** on the 96% keep path the scan never runs, so a nearer unit is ignored. On the 4% path, or when the keep fails, the target is cleared and the scan picks by the mode. The old target competes as an ordinary candidate, and the result is written only with 51% probability.

**Direct write or return?** Both. The search writes `+0x2D7` itself (W1/W2) and also returns `best`. Callers use the return value (`e`) for their orders and TURN.

**CONFIDENCE.** [C] for the order, constants and write rules. [S] for 0x456CA0 polarity (nonzero = place invalid; `return lookup()==0`). [H] for the grid cell iteration order of `0x5EF610` and the meaning of `+0x339` (scene/sector object pointer with a blocker list at `+0x78`).

**EVIDENCE.**
- `0x54B480` decompile lines 90-304; class-0 adjust `dis 0x54C3C6..0x54C3E5` (`cmpl $0x190; jl; fildl; fdivl 0x9D7568; call __ftol`).
- LOS eye `dis 0x54BFB5..0x54C019` (`movswl 0x109(type); fildl; fmuls 0x9D727C; call __ftol; ... movl 0x339(%edx),%ecx; call 0x560D80`).
- Constants read from the exe: `0x9D7568` = `33 33 33 33 33 33 F3 3F` (1.2), `0x9D727C` = 0.8f.

**Go spec** (`searchEnemy`, `internal/engine/ai_search.go`):
- Implement the pre-pass exactly as above.
  - Use `me.target` as `+0x2D7`.
  - Use the 3-D distance with strict `<`.
  - The 96 roll comes only after the alive and range checks pass.
  - Hostility is not re-checked.
  - Skip `ang1` and keep `ang2`.
  - Apply the place letter only when the place exists, and clear when it does not.
  - LOS is required for the keep.
  - On any failure set `me.target = 0`.
- Scan:
  - 3-D distances. Go uses planar `hypot`, which is a divergence.
  - Gate each candidate first on `d2 <= bestD`, where `bestD` shrinks to the chosen distance in modes 1/4/5. Then apply LOS and every filter **before** counting toward the cap.
  - Cap = first `cap+1` accepted candidates in iteration order, not the nearest N. Go sorts by distance and truncates; that is wrong. Use a deterministic iteration order (recno ascending is the closest stand-in [H]).
  - Class-0 range shrink.
  - NEAREST metric from self when fromLeader.
- After the scan, for `filter[0]=='E'`: `if Rand(100) < 51 { me.target = best }`, and always return `best`.
- `"S"` and other letters: no pre-pass, no write, no final roll.
- `"T"`: return the target when the record exists, even if dead.

---

> **Correction (2026-12-12):** the earlier wording of Q2 mode 1 said class-0 candidates at `r >= 400` are not auto-taken. The decompile of `0x54B480` (dq.py f, line 483) reads `if ((float)(param_3 * param_3) <= local_68) { local_68 = local_ac; local_78 = recno; }`. The left side is the unreduced `r*r`, never `rc*rc` (`rc = trunc(r/1.2)` is used only by the range gate `d2 > rc*rc` before the selection). While `bestD` is still `r*r` the first accepted candidate is therefore taken for every class. Checked against the dump on this date. The Go port should not skip the auto-take for class 0.

## Q3. Formation slot vs own target for a team member

**ANSWER.** The deciding field is the member's own `+0x2D7`. Two independent paths make a member leave formation.

**(a) The type handler** (type 1 `0x534090`; types 4/6/cannon have the same preamble):

```
T = search(u,"T")                                   // raw +0x2D7, existence only
if 0x6569F0(u) > 0:                                 // has a leader other than itself
   L = search(u,"L",1000)                           // leader within 1000, 3-D from u
   if L == 0: ORDER(u,15 FOLLOW_FORMATION, prio 2, team 1, 0,0,0,0, 10000); set_target(u,0); return
   if T == 0: ORDER(u,15, prio -2, team 1, ..., 10000)
e = search(u,"E",150) ...                           // writes +0x2D7 as in Q2
```

FOLLOW_FORMATION at prio -2 is pre-empted by any queued order with a strictly higher signed priority. The pre-empt gate `0x4BAF80` / `0x4BB3E0` always allows order 15. APPROACH_ENEMY (prio 1), TURN (3) and SHIFT (1) therefore replace it at once. FOLLOW_FORMATION at prio 2 (leader farther than 1000) is kept against prio-1 approaches, but the handler returns before issuing them anyway.

**(b) The executor `0x4BE770`** (runs every frame while order 15 is current):

```
if action in {0x40,0x41,0x42,0x3C,0x29,0x4E}: drop order (kind = 0)
if order.deadline (+0x3A) < clock: finish (0x4C1480)
if 0x510F80() (attack action) || 0x508AB0()==0: return
if order.p3 (+0x2A) != 1:                           // first run: freeze slot
   S = 0x448870(u,0) = team.anchor(+0x38) + u.slotOffset(+0x412)
   order.p1 = trunc(S.x); order.p2 = trunc(S.y); order.p3 = 1
   team.prev(+0x48..+0x54) = team.anchor/heading(+0x38..+0x44)
else S = (order.p1, order.p2, u.z)
dS = planar |S - u|^2   (mounted: rider's mount position)
reach = REACH_DT (15); x2 when mounted, class 8 or u+0x22 > 1
if dS <= reach^2: finish; face team heading (+0x44 rad -> deg); return
issuer flag: order.flag(+0x32) = 0 when issuer (+0x36) is gone/dead, has no
   order 15 current or pending, or planar dist^2(u, issuer) >= LD_FM_DT (160000)
if valid(u.2D7) && !dead(target) && planar |target - u|^2 < dS: finish; return   // ENGAGE
move 0x505DD0(S, budget = dS >= 2250000 ? 1000 : 500, flag, issuer)
```

**Slot staleness.**
- The slot is frozen in the order record the first time the executor runs.
- `0x4BAC60` (order insert) ignores a new order whose kind equals the current order's kind; only BLOCK (4) refreshes its deadline and APPROACH_ENEMY (12) restarts on changed args. It also drops one whose kind is already pending. The pending scan calls `0x4BB9D0` with `ECX = &newRecord` (`dis 0x4BAD70`), and `0x4BB9D0` compares the kind dword only (`dis 0x4BB9DC..0x4BB9E4`), so it returns 0 on any same-kind pending order. The in-place refresh branch after it is dead code.
- Re-issuing FOLLOW_FORMATION every think therefore never refreshes the slot. A new slot is computed only after the current order ends, which happens on:
  - arrival;
  - the target-nearer test;
  - the 10 000 ms deadline;
  - a hit (`0x75D540` cancels a running 0x0C/0x0F);
  - pre-emption by a higher-priority order (the pre-empted order is dropped, `0x4BB660`, not re-queued);
  - a guard action.
- The anchor moves independently. Each unit tick `0x52C490` calls `0x4FA0F0(team, 0, 1)` for leaders. When the leader is at planar distance^2 >= 160000 (400) from the anchor and its task is not 12, the anchor becomes the leader's position and heading and the slot offsets `+0x412..` are re-dealt.
- Re-anchoring also happens on member add/remove (`0x5287D0` / `0x5288F0`, mode 1), on APPROACH_PLACE (`0x4BDF90`, mode 1), on script set-formation (`0x658810`) and on RTS move (`0x44CFB0`).
- So a frozen slot can trail the anchor by up to 400 for up to 10 s. That is original behaviour. The engagement comes from (a) and from the target-nearer finish.

**Why the port drifts.**
- The port's target is written only by hits, so `T == 0` at every think.
- Every member therefore keeps a prio -2 FOLLOW_FORMATION.
- The executor's target-nearer finish never fires, so members walk to the frozen slot until arrival or the deadline.
- Once the search writes `+0x2D7`, the finish fires as soon as the enemy is nearer than the slot.

**CONFIDENCE.** [C] for the executor, the de-duplication and the anchor update. [S] for order record field names (`+0x32` team flag, `+0x36` issuer, `+0x3A` deadline), from the copy layout in `0x4BAC60` / `0x4BB950` (record +0x15 flag, +0x19 issuer, +0x1D deadline mapped to current +0x32/+0x36/+0x3A).

**EVIDENCE.** `0x4BE770` (whole); `0x4BAC60` (same-kind branch); `0x4BAF80` (pre-empt: `current prio < head prio` signed and `0x4BB3E0`); `0x4FA0F0` lines 70-105; `0x52C490:301-303`; `0x448870`; `DAT_00A3CC74` = 160000; `_DAT_009D565C` = 2250000.0.

**Go spec.** `followFormation` (`ai_exec_t3.go`) already freezes the slot and has the target-nearer finish. It needs `me.target` to be written by the search (Q2). Check two details:
- `Queue.Add` must ignore a same-kind order when that kind is current or pending (except kinds 4 and 12).
- The issuer flag clears on `>= 160000` from the **issuer** (order `+0x36`), not from the slot.

---

## Q4. Do members inherit or share the leader's target?

**ANSWER.** There is no copy of the leader's `+0x2D7` into members. Sharing happens through three mechanisms:

1. **Order propagation `0x661340`.** APPROACH_ENEMY (12) is always propagated, even with team flag 0. Each member of the issuer's leader list gets the same order (`prio-1`, same target and args, team flag 1, issuer recno) when:
   - its raw `+0x2D7 == 0` (not "invalid": any non-zero value blocks);
   - its current order is not 12;
   - its task `+0x2A5` matches the leader's, or either task is 0.

   The leader gets it under the same test when the leader is not the issuer. FOLLOW_FORMATION (15) with team flag 1 propagates only when no member of the list (the issuer included) has order 15 current or pending. Class 8 members are skipped.
2. **Leader target as a gate.** In the idle branch of `0x534090`, a member with a leader runs `local_28 = search(leader,"T")`. The long-range search `search("E", range2)` runs only when `leader == 0 || local_28 > 0`, and only when `task_para(1) == 0`. A member therefore escalates to range 2 only while its leader has a target. Range 1 and the `T`-based approach do not depend on the leader.
3. **Hit handler W9.** Projectile and area hits give the victim's leader the attacker when the leader's target is invalid.

A leader is not a member: `0x6569F0` returns 0 when the leader is the unit itself, so leaders skip the preamble.

**CONFIDENCE.** [C].

**EVIDENCE.** `0x661340` lines 37-130; `0x534090` (`local_24 = search(u,"L",1000)` holds the leader recno; `local_28 = search(local_24,"T")`); `0x6569F0`.

**Go spec.** `ai.Issue` (`internal/ai/queue.go`) matches the order-12 skip (`Target(m) != 0 || CurrentOrder(m) == 12`). One small difference: the FOLLOW_FORMATION no-propagation check skips the issuer and dead members. The original counts the issuer too, and checks only that the record exists and has a queue. So once the issuer itself has order 15, a re-issue does not propagate again.

---

## Q5. Earlier claims that are wrong

| Source | Claim | Correction |
|---|---|---|
| i4 section 7, FACTS 429 | "fromLeader: search centre **and nearest-distance metric** use the leader position" | The centre is used for the range gates only. NEAREST recomputes `d2` from the unit itself (`0x54B480:474-481`). Other modes use the centre distance. |
| i4 section 7, FACTS 429 | "keeps the current target 96% if it is still hostile, alive and within range" | Hostility is not re-checked. The extra conditions are: same-building rule, not an 'F' operator, place letter, `ang2` (not `ang1`), `+0x339 != 0`, and clear LOS. The distance is 3-D and strict. On failure the target is **cleared** before the scan. |
| i4 section 7, FACTS 428/429 | (silent) the search only returns | The search writes `+0x2D7 = best` with 51% after every `E` scan and always draws that roll. |
| i4 section 7 | "candidates ... capped by a count" (read as nearest N in Go) | The cap counts accepted candidates in grid/list order (`cap+1` accepted), after LOS and all filters. |
| i4 hit step 1, FACTS 411 "set AI targets" | "Victim AI target := attacker (unless victim is in 0x1C/...)" | Only when the victim's target is invalid (melee/throw). For projectile/area hits: invalid or dead, with no action gate, plus the victim's leader. |
| FACTS 312 | "LD_FM_DT ... FOLLOW_FORMATION executor drops formation target beyond" | It clears the order's team/issuer movement flag `+0x32` when the issuer is 400 or more away (or gone, dead, or not on order 15). The frozen slot is kept. In `0x4FA0F0`, 160000 is the leader-to-anchor re-anchor threshold. |
| FACTS 334 | "Search filter letters (0x503680) ... 'T' current target (unit+0x2D9)" | `0x503680` is the **item** search (`0x6519D0`), and its `T` is the item target `+0x2D9`. The unit search `0x54B480` `T` is `+0x2D7`. |
| Go `ai_search.go` comments | "fromLeader: centre (and nearest metric)"; "The first E pass keeps the current target 96% of the time when it still passes every filter" | Same corrections as above. |

i27, i31, i34 and i40 contain no wrong statement about `+0x2D7`. i34 line 95 (autobow clear) is confirmed as W10. i40 lists `+0x2D7` as open; this report closes it.

---

## Go spec (implementation)

**Fields.**
- `aiEnt.target` = `+0x2D7`: i16 recno, 0 = none. No timestamp, no counter.
- `"T"` returns it when the record exists, even if dead. The dead test belongs to the readers that use `0x42D0E0`.

**Constants.**

| Constant | Value |
|---|---|
| KeepPct | 96 |
| WritePct | 51 |
| ReplacePct | 51; 81 for modes 4/5 |
| DefaultRange | 1600 |
| Class0Div | 1.2 (when r >= 400, `rc = trunc(r/1.2)`) |
| EyeFactor | 0.8 (`trunc(height*0.8)`) |
| Caps | 2/5/10/20/100 (+1 accepted) |
| LeaderRange | 1000 |
| LD_FM_DT | 160000 |
| REACH_DT | 15 (x2 mounted / class 8 / `+0x22 > 1`) |
| Move budget | 500, or 1000 when dist^2 >= 2.25e6 |
| FOLLOW_FORMATION timeout | 10000 ms |
| APPROACH_ENEMY | timeout 30000, args 60/60 (type 1) |

**Per think (type-1 member)**, exactly in this order:
1. `T = Search(T)`.
2. If it has a leader other than itself: `L = Search(L,1000)`. If `L == 0`: FOLLOW_FORMATION prio 2 team, `SetTarget(0)`, return. Else if `T == 0`: FOLLOW_FORMATION prio -2 team.
3. `e = Search(E,150)` (pre-pass, scan, 51% write). If `e == 0`: ACTIVE; `e = Search(E,200)`; ATTACK when `e != 0 && Rand(50) == 0`. Else ATTACK.
4. ATTACK branch: TURN prio 3 and attack. Otherwise run the idle searches in the original order. Each is an independent call that can clear or rewrite the target.

**Per frame (executor).** Order 15 follows the pseudocode in Q3; the target-nearer finish uses `me.target` with an alive check and planar distances. Order insert applies same-kind de-duplication. Hits follow W5-W9.

**RNG draw count per `E` search:**
- Successful keep: exactly 1 (the 96 roll), then return. No final roll.
- Otherwise:
  - 1 for the keep roll, when the target existed, was alive and was in range;
  - plus 1 for each replace comparison that passes its value test;
  - plus 1 for the final 51% roll, always.

## 6. Expected outcome of the four tests under the original rules

- **TestSearchStickiness96** (`combat_t1_test.go:286`). The expectation is wrong as written. The loop sets `me.target = 100` once and then searches 4000 times. In the original, the first 4% miss clears the target. On a miss it becomes `best` with 51% (100 or 101) and stays 0 with 49%. From then on 101, which is nearer, wins about half of the rescans and is then itself kept 96% of the time, so the long-run fraction of 100 falls well below 0.94.
  - Fix: set `me.target = 100` before every call.
  - Expected fraction = `0.96 + 0.04 * P(scan returns 100)`. With recno order (100 first, 101 nearer, replaced with 51%) that is `0.96 + 0.04*0.49` = **0.9796**. The current upper bound 0.985 is about 2.4 sigma at n=4000; use `[0.965, 0.995]`.
  - After a miss, assert `me.target` is in `{0, best}`.
  - The dead-target half stays valid: it returns 101, and the target ends as 101 (51%) or 0.
- **TestSearchExPlaceNoDraw** (`ai_search_test.go:48`). Both assertions are wrong for the original.
  - (1) RNG: target 101 exists, is alive and is 100 < 1000 away, so the keep roll is drawn. The keep then fails on the missing place, so the final 51% roll follows. That makes **2 draws**, plus up to one replace roll.
  - (2) Result: place 7 does not exist. The keep pre-pass clears the target (invalid place => clear). In the scan the place test is applied **only when the place exists** (`0x456CA0(place) == 0`), so both units are accepted (`ang2 = 0x41` = 65 deg passes at equal height). The search returns 101 or 100 (NEAREST: 100 first, 101 replaces with 51%), not 0.
  - Rewrite: expect a non-zero result and at least 2 draws for a missing place. Add a separate case with an existing place that contains neither unit: result 0, target 0 or unchanged-0, still at least 1 draw.
  - (The [S] polarity of `0x456CA0` is the only assumption here; it mirrors `0x428B70`'s `lookup()==0`.)
- The numbers for Stickiness96 and ExPlaceNoDraw assume ascending-recno iteration (100 before 101). If 101 came first, the shrinking gate would skip 100 with no replace roll, and P(scan returns 100) would be 0.
- **TestPlayGroupedEnemiesEngage** and **TestPlayAIManyEngageHero.**
  - Behaviour: all placed units engage in the original. Members break formation through APPROACH_ENEMY pre-empting the prio -2 order, and through the target-nearer finish.
  - The assertion "`en.target != 0` at the final tick" is not an invariant of the original. While fighting, each think has about a 2% chance (4% keep miss x 49% no-write) of ending with target 0. In ACTIVE/idle phases several `E` calls per think each clear and re-roll the target. With 5-6 units, one zero at an arbitrary tick is likely, and the result depends on the seed.
  - Change the criterion to "engaged at any tick during the run": `target != 0`, or mode ATTACK, or an APPROACH_ENEMY / COMBO_ATTACK / TURN order executed (`ps.ai.Executed`), or the unit died. The existing loop already treats death as engaged.
  - With that criterion, the original rules should pass both tests.
  - Grouped test, members: the first think queues a team FOLLOW_FORMATION prio -2. The hero at 250-450 is inside range1 (800 for class 1), so the idle branch issues APPROACH_ENEMY prio 1, or TURN+SHIFT when `search(E, range1/2)` finds the hero. Either pre-empts the formation order, and the search write enables the executor's finish.

## Proposed FACTS lines (not applied)

- i44: search 0x54B480 writes +0x2D7 itself: 'E' keep pre-pass (valid target, alive, 3-D dist < r, rand(100)<96, building/operator/place/ang2 tests, +0x339 and LOS) returns it (1 draw), any failure sets +0x2D7=0; after every other 'E' search, rand(100)<51 -> +0x2D7=best (may be 0); always returns best | 0x54B480 | C | i44#Q2
- i44: search scan: 3-D distance; first gate d2 <= bestD, where bestD starts at r^2 and shrinks to the chosen distance in modes 1/4/5 (farther candidates skipped before filters and cap); cap counts accepted candidates (cap+1) in grid order after all filters incl. LOS (eye z + trunc(type+0x109*0.8)); class-0 candidates use trunc(r/1.2) when r>=400; NEAREST metric from self even with fromLeader; 'P' place test only when the place exists | 0x54B480 | C | i44#Q2
- i44: +0x2D7 writers: search, 0x6558D0 (set_unit_target_unit_recno, builtin 0x60), hit 0x75D540 (melee/throw victim only if target invalid and not attacking; projectile/area victim if invalid|dead + victim's leader if invalid; attacker if invalid|dead), autobow 0x544CB0 clear, bribe 0x4E8500 clear + others' refs, spawn 0x4C9930 clear; no death clear, no timestamp/counter | see report | C | i44#Q1
- i44: FOLLOW_FORMATION 0x4BE770 freezes slot (anchor+offset) in p1/p2 (p3=1) on first run; same-kind re-issue is ignored by 0x4BAC60, so slot refreshes only when the order ends; finishes when own +0x2D7 alive and planar-nearer than the slot; LD_FM_DT clears the issuer flag +0x32, not the slot (corrects FACTS 312) | 0x4BE770,0x4BAC60 | C | i44#Q3
- i44: leader anchor re-set each tick by 0x52C490 -> 0x4FA0F0(0,1) when leader >= 400 from it (task != 12) | 0x4FA0F0 | C | i44#Q3
- i44: no target inheritance; APPROACH_ENEMY always propagates (0x661340) to members with raw +0x2D7==0 and current order != 12; members escalate to the range-2 search only while the leader has a "T" target | 0x661340,0x534090 | C | i44#Q4
