# i60 - Allied companions: hero target, follow leash, engagement

Scope: why allied companions (Jean de Metz in mission 1, others on `FOLLOW_UNIT` the hero) stay near the hero in the original, and the leftovers listed with the task. Sources: text dump (`dq.py`), `dis.sh` for argument order, shipped scripts and `unit/unit.res` (read-only). Go read for comparison only: `internal/ai/type2.go`, `internal/ai/dispatch.go`, `internal/ai/melee.go`, `internal/ai/queue.go`, `internal/ai/archer.go`, `internal/ai/civil.go`, `internal/engine/ai_teams.go`, `internal/engine/ai_search.go`, `internal/engine/ai_play.go`, `internal/engine/ai_exec_t3.go`, `internal/engine/auto_target.go`.

## Summary (surprises first)

1. **The Go think cadence counts the running order as pending.** `0x49D810` returns early only when the pending list of the order queue is non-empty (`0x417AD0` = queue `+0x0C`). The running order is moved out of that list by `0x4BAF10` (copy to queue `+0x1D`, then `0x4BAEE0(1)` removes it). So in the original a unit keeps thinking every `ScriptDuration` (250 ms for special generals) while an APPROACH_ENEMY, FOLLOW_UNIT, TURN or combo runs. Go keeps the running order in `OrderQueue.items` (`internal/ai/queue.go:24-26`, `internal/engine/ai_play.go:850-855`), and `ai.Update` returns on `q.Len() != 0` (`internal/ai/dispatch.go:190`). In Go a companion therefore never re-checks the follow leash while an order runs.
2. **The leash is a think-time check, not an executor check.** The first thing `0x5392D0` (Jean, type 3) and `0x5377B0` (types 1/2 without a leader) do is measure the planar distance to the followed unit. When it exceeds `R + 200` they queue FOLLOW_UNIT (prio 0, team 1, 5000 ms), clear their own target and return. `R = 0x6592C0(followed)`. For the hero this is 300 in every mission where she has no team members, so the leash is **500**. Nothing in APPROACH_ENEMY (`0x4BD420`) measures the distance to the hero.
3. **A running APPROACH_ENEMY is never cut short by the leash.** The approach has prio 1 and FOLLOW_UNIT prio 0. The pre-empt test in `0x4BAF80` is `current.prio < head.prio`, signed and strict, so FOLLOW_UNIT waits. Its only effect while it is pending is to suppress further thinks (no new attack orders) and to have cleared the target. The approach ends on its own conditions (ring reached, slot reached, path end, target gone/dead, 30 s). Then FOLLOW_UNIT runs before any fighting.
4. **The original also charges.** The range-1 search is centred on the companion itself: `search(u,"E",range1, fromLeader=1)`. Jean leads his own team, so `fromLeader` falls back to self. Jean is LIGHT_INFANTRY, so `range1` is 800. Any enemy within 800 of Jean triggers APPROACH_ENEMY 70/70 for 30 s. When the hero has a "T" target, Jean also searches 1600 (range 2) and approaches with team 1. The original keeps allies near by the 500 leash at the next think after the approach ends, not by a short search range.
5. **Hero `+0x2D7` is never cleared by death or range.** It is set only by the hit handler: as attacker when the old target is gone or dead, as victim when it is gone (melee) or gone/dead (projectile), and as the victim's team leader on projectile/area hits. A killed target stays in the field. `"T"` (existence only) keeps returning it until the corpse record is deleted 10 s after death. After that, the raw value stays non-zero (a stale recno). So companions escalate to range 2 for up to 10 s after the hero's last victim dies.
6. **The hero is never a companion's leader in mission 1.** `S1L1.sce` puts Joan in team 1 and Jean in team 2. Both are GENERAL, so each owns a team object (`0x5089E0` -> `0x447600`), and Jean gets `FOLLOW_UNIT p1 = joan`. Because `0x4216D0(Jean)` returns Jean himself, type 3 runs `0x5392D0`. Only S6L1 gives the hero members: 9 "Joan Guard" units in team 1.
7. **No hero exemption in team propagation.** `0x661340` queues an APPROACH_ENEMY from a member of the hero's team on the hero as leader, when her raw `+0x2D7 == 0` and her current order is not 12. It has no `+0x102` test. In practice her raw `+0x2D7` is non-zero after her first exchange of blows. The hit handler's leader write (projectile/area) also has no hero test.
8. **Go member preamble runs for leaders.** `leaderPreamble` (`internal/ai/melee.go:28-42`) gates on `w.Leader(u)` (`0x4216D0`, which returns self for a leader). The original gates on `0x6569F0(u) > 0`, which is 0 for a self-led unit. A type-1/4/5 captain in Go issues FOLLOW_FORMATION prio -2 (team) whenever it has no target, because `"L"` returns -1 for a leader. The same applies to the archer block at `internal/ai/archer.go:130-138`.
9. **Leftovers.**
   - MARTINGOUGH rush **returns 1**; the Go branch continues.
   - Type-5 combo `p3` is the letter count (1/2/3/1), which Go already does.
   - `pushOut(0)` stays 0, unlike Go.
   - "unit `+0x1C2`" is a short-indexed view of byte `+0x384`, the engine crew link.

---

## Q1. Hero target `+0x2D7`: writers, clearers, lifetime

**ANSWER.**
- **Not written by the melee auto-target.** `0x434270` (per frame) stores its pick in the controller field `ctl+0xA2`, not in the unit. It writes `0x433C20()` when the hero enters 0x1C/0x1E/0x49/0x53 from another action, else 0. `0x433F40` tests `ctl+0xA2` alive and within 150.0; `0x434080` snaps the heading. None of the three touches unit `+0x2D7`.
- **Writers for the hero** (the hero runs no AI think: `0x49D810` calls `0x4FD630` for `recno == DAT_00A5B9E8 && +0x102 == 0`, so the search writes W1/W2 never happen for her). Only:
  - W5: melee/throw victim, when her target record is gone and her action is not 0x1C/0x49/0x30/0x32/0x36/0x33/0x39/0x38. Value: the attacker.
  - W6: melee/throw/projectile attacker, when her target is gone or dead (`0x42D0E0`). Value: the victim.
  - W7: projectile/area victim, when her target is gone or dead. Value: the attacker.
  - W9: the hero as the leader (`0x4216D0`) of a projectile/area victim in her team. This includes herself, since she owns a team object. Applies when her target record is gone. Value: the attacker.
  - Script built-in 0x60 `set_unit_target_unit_recno` (`0x6558D0`).
  - Clears to 0: bribe `0x4E8500` (refs to the bribed unit), spawn/load `0x4C9930`.
- **No clear on the target's death, distance, time or player input.** A dead target keeps its recno until the corpse record is deleted. The per-frame pass `0x51E280` deletes 10 000 ms after death, because the fade speed is -0.1 (i55 Q2). After deletion the raw short is unchanged. Readers that use `0x428B70` see it as invalid; raw `== 0` tests (`0x661340`) see it as set. A replacement happens only through W6/W7 (gone or dead) or W5/W9 (gone).
- **Stale-recno edge.** DynArrayB reuses freed recnos LIFO (Q3.13). The next unit created after the deletion gets the dead target's recno, and the hero's `+0x2D7` then names that new unit, friend or foe, with no hostility check in `"T"`.

**CONFIDENCE.** [C] for the writer list. It is complete per `dq.py g 0x2d7`; i44 W1-W12 is unchanged, and `0x433F40` / `0x434080` / `0x434270` were read here. [C] for the corpse timing (i55). [S] for the recno reuse consequence, which follows from Q3.13 with no code path in between.

**EVIDENCE.**
- `0x434270`: `ctl+0xA2 = 0x433C20()` / `= 0`. `0x433F40` reads `*ctl` (hero) and `ctl+0xA2`, with gate `_DAT_009CFBE0 = 150.0`.
- `0x75D540` lines 240-266 (0x2000), 369-395 (2/0x40) and 515-540 (case 1). In each, `0x428B70(...) != 0` means invalid.
- `0x49D810` first test: `*param_1 == DAT_00A5B9E8 && param_1[0x81] == 0`.

**Go spec.** `onHit` (`internal/engine/ai_play.go:503-535`) already matches W5-W9. The auto-target (`auto_target.go`) keeps its own field, which is correct. `rt.ents` deletion after `corpseLifeMs` makes the target "gone", and the raw int stays, which is correct. No change.

---

## Q2. Companion following the hero: ranges, escalation, leash

### Who runs what in shipped missions

- **Mission 1** (`S1L1.sce` lines 36-42):
  - `set_unit_ranking` GENERAL for both units (team object via `0x5089E0` -> `0x447600`, team `+0x37 = 1`).
  - `set_unit_team(joan,1)`, `set_unit_team(jean,2)`.
  - `give_task(jean, FOLLOW_UNIT, prio 1, p1 = joan, p2 = 0)`.
  - Jean's unit.res row: `ScriptFile special_general.scr` (AI 3), `ScriptDuration 250`, `UnitClass LIGHT_INFANTRY` (class 1: range1/2/3 = 800/1600/2500).
  - Type 3 (`0x532520`) routes tasks 10 and 18 to `0x5392D0` with no leader test.
- **Same pattern elsewhere:** S2L1 (Jean -> Joan) and S4L1 (La Hire -> Joan with `p2 = 200`, an angle of 200 degrees).
- **S6L1** is the only mission where the hero leads members: `set_unit_team(joan_team_member_1..9, 1)`. Those guards run the member preamble of their type (`0x534090` for type 1) with Joan as leader.
- **Types 1 and 2:**
  - Type 1, task 10: `0x4216D0(u) == 0` -> `0x5377B0`, otherwise `0x534090`. `0x534090` has no follow logic at all, so a self-led type-1 leader on FOLLOW_UNIT does not follow.
  - Type 2, tasks 10 and 18 -> `0x5377B0` always.

### The follow body (`0x5392D0`, type 3; `0x5377B0` is the same head)

```
f  = task_para(1); fa = task_para(2) or 180          // fa is an ANGLE (degrees from f's heading), not a distance
d  = valid(f) ? trunc(sqrt(planar |u - f|^2)) : 0     // 0x7B2344 sqrt, 0x7B26CC __ftol; no dead test
R  = 0x6592C0(f)                                      // f is the argument (dis 0x537894)
if d > R + 200:
    ORDER(u, FOLLOW_UNIT 16, prio 0, team 1, f, fa, R, 0, 5000); set_target(u, 0); return 1
T = search(u,"T"); e = search(u,"E",150)
if !e: ACTIVE; e = search(u,"E",200); if e && rand(50)==0: ATTACK      (rand = gameplay stream)
if ATTACK: (type 3) block roll, TURN prio 3, attackSG; return
if ACTIVE:
    (type 3) incoming-shot block: 0x467C30("E", range2), not attacking, rand(100) <= 0x512070 -> TURN prio 1 + BLOCK prio 1 2000
    fT = valid(f) ? search(f,"T") : 0                  // the HERO's +0x2D7, existence only
    a  = search(u,"E", range1, fromLeader=1, 0,0,0)    // dis 0x539767: pushes 0,0,0,1 then range
    if a: ORDER(u, APPROACH_ENEMY 12, prio 1, team 0, a, 70, 70, 0, 30000); return 1
    if fT:
        NEAREST_HIGH_PRIORITY
        e2 = search(u,"E", range2, 0,0,0,0)            // type 3: both branches identical (no ang1 135)
        if e2 > 0: ORDER(u, 12, prio 1, team 1, e2, 70, 70, 0, 30000); return 1
        if T:      ORDER(u, 12, prio 1, team 1, T, 70, 70, 0, 30000); return 1   // type 3: no range-3 test
    IDLE
```

The type-2/type-1 body `0x5377B0` differs only in the idle part (i40 1.1). It adds the `range1/2` TURN+SHIFT branch, ang1 135 for the range-2 search without an own T, a range-3 test on the own T, and approach args 60/60 for range 1.

**Follow radius `0x6592C0(f)`.**
- `f == 0` or record invalid: 0.
- No team object (`+0x33 == 0`): 200.
- Otherwise: `200 + 100*k`, where k depends on the member count `team+2` (signed byte), and only when `team+0x37 == 1`:

  | members | k |
  |---|---|
  | < 2 | 1 |
  | < 5 | 2 |
  | < 10 | 3 |
  | < 17 | 4 |
  | < 26 | 5 |
  | 26 or more | 0, so R = 200 (quirk) |

- `team+0x37` is written only by `0x447600` (= 1).
- So for the hero with no members R = 300 and the **leash is d > 500**. In S6L1, with 9 members, R = 500 and the leash is 700.

**FOLLOW_UNIT executor `0x4BED40` (order 16; p1 = followed, p2 = angle, p3 = distance R).**

```
if action in {0x40,0x41,0x42,0x3C,0x29,0x4E}: drop (kind = 0)
elif deadline < clock: finish (0x4C14E0)
elif !valid(p1): finish                                // no dead test
elif attack action (0x510F80) or 0x508AB0()==0: return  // WAIT, order kept
else:
  goal = p1.pos + p3 * (cos, sin)(p1.heading_rad + p2 * 0.017453292)
  d2 = planar |goal - u|^2 (mounted: mount position)
  reach = REACH_DT (15), x2 mounted / class 8 / u+0x22 > 1
  if d2 <= reach^2: finish; if 0x4216D0(u) != 0: face p1.heading; return
  df2 = planar |u - p1|^2
  if df2 < p3^2: finish                                 // closer than R to the followed unit
  if valid(u.2D7) && !dead(t) && planar |u - t|^2 < d2: finish   // target nearer than the goal
  move 0x505DD0(goal, budget = df2 >= 2250000.0 ? 1000 : 500, flag +0x32, issuer +0x36); result not 0/3 -> flag = 0
```

The goal is R behind the hero when `p2` = 180.

**APPROACH_ENEMY `0x4BD420` end conditions** (p1 target, p2/p3 ring, p4 slot flag):
- the unit is in a down/stand action: drop;
- target invalid or dead: done (`0x4378A0`);
- `clock > deadline` (30 000 ms): done;
- while in an attack action: return and wait;
- `p2^2 < |u - t|^2 (3-D) <= (p2+p3)^2`: done;
- planar distance to the cached slot `<= reach`: done;
- path end reached (`0x66E8A0` / `0x66E8D0` within reach): done.

None of these involves the leader or the followed unit.

**Think cadence `0x49D810`.**
- The player hero is skipped.
- `if (+0x2A1 != 0 && 0x417AD0(queue) != 0) return`. `0x417AD0` returns queue `+0x0C`, the count of the pending list.
- `0x4BAF80` (per unit update `0x52C490`, `param_2 == 2`) moves the head into the current slot with `0x4BAF10`. That function copies 0x21 bytes to queue `+0x1D` and removes entry 1 (`0x4BAEE0(1)`), so the running order is **not** counted.
- Pre-emption: `current.prio(+0x21) < head.prio` (signed char) and `0x4BB3E0`. FOLLOW_UNIT (16) and APPROACH_ENEMY (12) are always pre-emptible by `0x4BB3E0`.

**What this means for a companion:**
1. **Within the leash (d <= R+200):** every think can start an APPROACH_ENEMY to any enemy within `range1` (800) of the companion itself. While the hero has a T target, it can also start one within 1600 (team 1).
2. **During the approach:** thinks continue every 250 ms.
   - The leash test comes first. Once d > R+200, FOLLOW_UNIT prio 0 is queued and the target is cleared.
   - From then on the pending FOLLOW_UNIT suppresses thinking, so no TURN or combo orders are issued.
   - The approach (prio 1) is not pre-empted and runs to its own end.
3. **After the approach:** FOLLOW_UNIT becomes current at once, and the companion walks back to R behind the hero.
   - Thinks continue during the walk-back. While d > R+200, each one re-queues FOLLOW_UNIT (a no-op, since the same kind is current) and clears the target.
   - Once d <= R+200 (inside 500, before the 300 arrival), the idle part can start a new APPROACH_ENEMY. That order pre-empts FOLLOW_UNIT, because 0 < 1.
4. **While fighting (combo orders prio 2/3):** thinks continue. If the hero moves beyond R+200, FOLLOW_UNIT is queued and no further attack orders are issued. The companion disengages after the current combo or TURN finishes.

**CONFIDENCE.** [C] for every formula, constant and branch above. Argument order was checked with `dis.sh` at `0x537894` (`0x6592C0` takes f) and at `0x539767` / `0x5397E6` (search args). [S] that `0x4BAF80` runs for every unit in `0x52C490` branch 2; the player hero is not tested there.

**EVIDENCE.**
- `0x5392D0` and `0x5377B0` (whole); `0x6592C0`; `0x447600:32` (`team+0x37 = 1`); `0x4216D0` / `0x44A660` (self when `+0x33 != 0`); `0x5089E0` (rank > 2 -> `0x447600`); `0x657FD0` (`set_unit_team`).
- `0x4BED40`; `0x4BD420`; `0x49D810`; `0x417AD0`; `0x4BAF10`; `0x4BAF80`.
- `unit.res` lines 896-919 (Jean): class LIGHT_INFANTRY, `special_general.scr`, 250 ms, GENERAL.
- Constants: `0xB4` = 180, `0xC8` = 200, `0x1388` = 5000, `0x7530` = 30000, `0x46` = 70, `0x96` = 150, `_DAT_009D565C` = 2250000.0, `_DAT_009CF884` = 0.017453292.

**Go spec and divergences.**
1. **Think gate** (`internal/ai/dispatch.go:189-192`). Suppress the think only when a **pending** order exists:
   ```go
   if q.Len() - btoi(q.Cur != nil) != 0 { return false }
   ```
   (or an explicit `Pending()` that excludes `Cur`). The running order must not count. This makes the leash fire mid-approach, mid-combo and mid-walk-back, as in the original. It also lets a returning companion re-engage once back inside R+200. With the extra thinks, de-duplication matters: same-kind current orders are ignored by `Add`, except BLOCK (deadline refresh) and APPROACH_ENEMY (restart on changed args). That rule already exists (`queue.go Add`).
2. **FOLLOW_UNIT executor** (`internal/engine/ai_exec_t3.go:593-634`):
   - In an attack action (`0x510F80`) or when `0x508AB0() == 0`, return **without** ending the order. Go ends it.
   - Do not end on a dead followed unit. Only end when the record is gone.
   - A failed move does not end the order. It clears the movement flag, and the order ends at its 5000 ms deadline. Go ends on `walkFailed`.
3. **Follow bodies** (`internal/ai/melee.go:217-232`, `internal/ai/type2.go:196-212`): compute `d` whenever the followed record exists, dead or not (drop `!w.Dead(f)`).
4. **`FollowRadius`** (`internal/engine/ai_teams.go:160-163`): return 0 only when `f == 0` or the record is gone, not when dead.
5. The range-1 search with fromLeader 1, the range-2 search without angle limits for type 3, the 70/70 args, the prio-1 team-0 approach, and the leash order prio 0 team 1 with `(f, fa, R)` all match Go already.

---

## Q3. Team propagation and the on-hit leader path vs the player hero

**ANSWER.** Neither path exempts the hero. Neither tests `+0x102` or the main-character recno.
- **`0x661340`.** For order 12 (always) or with teamFlag set, `L = 0x4216D0(issuer)`.
  - *Members of L's list:* each gets the order when all of these hold:
    - the record exists (existence only, not alive);
    - the tasks are compatible (equal, or either is 0);
    - for order 15, the member is not class 8;
    - for order 12, the member's raw `+0x2D7 == 0` and its current order is not 12.
  - *L itself:* gets it when L != issuer, the order is not 15, the tasks are compatible, and for order 12 L's raw `+0x2D7 == 0` and its current order is not 12.
  - Copies carry prio - 1, the same params, team flag 1 and issuer = the issuer recno.
  - So when a member of the hero's team (S6L1 guards) issues APPROACH_ENEMY, the hero gets it in her queue as long as her raw `+0x2D7` is 0 (at mission start, or after a bribe/spawn clear). Once she has hit or been hit, the stale non-zero recno blocks it for the rest of the mission.
- **`0x75D540` leader path** (W9, projectile 2/0x40 and area 0x2000 only). `0x4216D0(victim)`: if its `+0x2D7` record is gone, set it to the attacker. A guard hit by an arrow therefore gives Joan the archer as target when Joan's target is gone. This then turns on the range-2 escalation of every companion following Joan (Q2). The melee case 1 has no leader write.
- **Order queue for the player hero.** `0x52C490` runs `0x4BAF80` for any unit with `+0x2A1 != 0` and no player test, so a propagated order would execute on the hero. The visible effect on the player hero depends on how `0x505DD0` and the hero controllers interact. That was not read here [H]; settle it with a runtime capture in S6L1 (guards engaging before Joan has fought).

**CONFIDENCE.** [C] for both code paths and the absence of a hero test. [H] for the visible effect of a queued order on the controlled hero.

**EVIDENCE.** `0x661340` (whole, lines 37-130); `0x75D540:260-266`, `:389-395`; `0x52C490:305-306`.

**Go spec.** `ai.Issue` (`internal/ai/queue.go:149-209`) matches: there is no hero exemption, and the leader block uses `approachBusy` on the raw target. The one remaining nit is that Go skips dead members, whereas the original checks only that the record exists. The hit-handler leader write matches (`ai_play.go:527-531`). No change, except the nit if exactness for dead-but-present members matters.

---

## Q4. Leftovers

### 4.1 `0x53ABD0` MARTINGOUGH branch: return

**ANSWER.**
```
if r < 60 && DAT_00A58FA7 == 7 && stricmp(type+4, "MARTINGOUGH") == 0:
    0x4FE5D0(0x523700())          // EP = max
    if 0x652B00(u):               // can rush
        ORDER(u, RUSH_ATTACK 0x15, prio 2, 0, 0,0,0,0, 5000); return 1
    // else fall through to the attack-chance block
```
The refill happens whether or not the rush is possible. CONFIDENCE [C] (`0x53ABD0` lines 37-48).

**Go spec.** In `internal/ai/melee.go:398-402`, add `return 1` after the RUSH order and remove the TODO. The refill must run even when `CanRush` is false. Go currently folds `CanRush` into the condition, so a MARTINGOUGH that cannot rush gets no refill. Correct order:
```go
if r < 60 && w.ScenarioIndex() == 7 && strings.EqualFold(w.TypeName(u), "MARTINGOUGH") {
    w.RefillEnergy(u)
    if w.CanRush(u) { order(w, u, OrderRushAttack, 2, 5000); return 1 }
}
```

### 4.2 Type-5 COMBO_ATTACK chain-step counter `p3`

**ANSWER.**
- `0x53F670` issues `0x661340(u, 1, prio 2, team 0, p1 = 0x6511F0(str, 1), p2 = 0, p3 = N, p4 = 0, 1000)` with N = 1 for `"A"`, 2 for `"AA"`, 3 for `"AAA"` and 1 for `"B"`.
- That is the letter count, read from the pushes at `0x53F73E..0x53F763` (`push 0x3E8, 0, 1, 0, eax, 0, 2, 1, u`) and `0x53F7AF` (`... 2 ...`).
- The decompile shows the extra args on `0x6511F0` by mistake. `0x6511F0` takes only `(str, part)`.

CONFIDENCE [C].

**Go spec.** `combo(w, u, s, 2, len(s), 1000)` (`internal/ai/melee.go:377`) is already right. Remove the TODO at `:376`.

### 4.3 `pushOut` at exactly 0 (`internal/ai/civil.go:5-12`)

**ANSWER.** Both tests are strict. Code: `v = rand - 100; if 0 < v: v = rand - 100 + by; if v < 0: v -= by`. So **0 stays 0**.
- Citizen wander (`0x545590`): by = 80.
- Pig (`0x533B10`): by = 50.
- Citizen flee third parameter `rand(400) - 400`: always negative, so always `-100`.

CONFIDENCE [C] (`0x545590:30-47`, `0x533B10:47-60`).

**Go spec.**
```go
func pushOut(v, by int) int { if v > 0 { return v + by }; if v < 0 { return v - by }; return 0 }
```

### 4.4 Writers of "unit `+0x1C2`" (seated in an engine)

**ANSWER.** Every hit is a `short *` index: `param[0x1C2]` / `(short*)p + 0x1C2` is **byte `+0x384`**, the engine recno of the crew link (`+0x388` = slot index, `+0x380` = cached slot, -1 none). There is no byte `+0x1C2` seated field in the unit. The scenario-record `+0x1C2` (`0x4CD510` / `0x4CD570`) is a different struct.

| Kind | Function | Effect |
|---|---|---|
| Writer | `0x657670` (AI slot attach) | `+0x384` = engine, `+0x388` = slot |
| Writer | `0x65F160` (script built-in case 0x185, instant attach with placement) | `+0x384` = engine, `+0x388` = slot |
| Clearer | `0x501190` entering actions 0x23-0x29, 0x2A, 0x3D, 0x40-0x42, 0x4A-0x4D | engine slot freed, `+0x384..+0x38B` = 0, `+0x380` = -1 |
| Clearer | `0x535020` LARGE_WEAPON_PUSH (two places) | `+0x384` = 0 |
| Clearer | `0x4E8500` bribe | `+0x384` = 0 |
| Clearer | `0x44A690` RTS crew release | `+0x384` = 0 |
| Clearer | `0x44F750` RTS crew branch | `+0x384` = 0 |
| Clearer | `0x7C6240` death | a dead crewman's slot is freed; a dead engine's crew get `+0x380` = -1, `+0x384` = `+0x388` = 0 |

The readers `0x52DAA0` (`+0x384 < 1`), `0x4F2190`, `0x52C490` and `0x54B480` all use this same link.

CONFIDENCE [C] (the pointer types were read in every listed function).

**Go spec.** The Go comment "seated in an engine (+0x1C2 >= 1)" (`internal/engine/ai_root_motion.go:26`, `:94`) should say `+0x384 >= 1`. The test already reads `unitOffAttEngine` (`+0x384`). Check that the action-start clear (`0x501190` list above) exists in Go. `combat_kill.go` covers the death path.

---

## Go change list

1. `internal/ai/dispatch.go:190`: the think is suppressed only by **pending** orders; exclude `q.Cur` (Q2 1). This is the main companion-leash divergence.
2. `internal/ai/melee.go:28-42` and `internal/ai/archer.go:130`: gate the member preamble on "leader other than self" (`0x6569F0`), not `Leader(u)` (`0x4216D0`). Self-led captains must skip it (Q3 / Summary 8). `siege.go:80` / `:249` are harmless (an `"L"` search of -1 never equals 0), but use the same helper for clarity.
3. `internal/engine/ai_exec_t3.go:595`: the FOLLOW_UNIT executor waits during attack actions (and `0x508AB0 == 0`), ignores death of the followed unit (record gone only), and keeps the order on move failure (Q2 2).
4. `internal/ai/melee.go:224`, `internal/ai/type2.go:202`, `internal/engine/ai_teams.go:161`: no dead test for the followed unit's distance and radius (Q2 3-4).
5. `internal/ai/melee.go:398-402`: MARTINGOUGH refill unconditional within the branch, RUSH then `return 1` (4.1).
6. `internal/ai/melee.go:376`: drop the TODO; `len(s)` is right (4.2).
7. `internal/ai/civil.go:5-12`: `pushOut(0) == 0` (4.3).
8. `internal/engine/ai_root_motion.go:26,94`: the comment `+0x1C2` should be `+0x384`; verify the `0x501190` action-start crew clear (4.4).

## Conflicts with earlier reports

- FACTS 303 / 349 call `task_para(2)` the "follow dist (default 180)". In the executor it is the **angle** offset in degrees from the followed unit's heading (`+0x26 * 0.017453292 + heading`). The distance is `p3 = R` from `0x6592C0`. The same holds for 0x545900 / 0x545430 (FACTS 328, which call `p2` "dist").
- FACTS 294 ("if order queue count != 0 return (pending orders suppress AI)") is correct. The count excludes the running order, which the Go port missed.
- i44 section Q3 ("FOLLOW_FORMATION at prio -2 ... the handler returns before issuing them anyway") is unaffected.
