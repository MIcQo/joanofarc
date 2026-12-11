# i16: teams and formation (G3), hero action set (G4), enhancers and items (G5)

Method: text dump (`dq.py`) plus raw disassembly (`dis.sh`) for hidden x87/`__ftol` arguments and constants; shipped `.UNI` files grepped read-only. No Ghidra project, nothing run. Notation: Ghidra `local_N` = `ebp-(N-4)`. `U` = unit record. Offsets are record offsets. Tags: [C] code read with constants resolved, [S] strongly supported, [H] inferred, [U] unknown.

## 0. Surprises and corrections (read first)

1. **Event kind 0x200 is NOT energy-attack damage.** `0x200` is the "interact/talk" trigger (posted by `0x452720` at the hero with radius 100.0; `0x75D540` case 0x200 only stores `attacker+0x2E3 = victim` and jumps to the no-damage default). `0x501190` posts a 0x200 (radius 100.0) only for hit-action units with no anim controller (`U+0x2F5 == 0`). i4's "energy attacks use event 0x200" is wrong. Energy actions 0x1E-0x21 use the SAME kind 1 (units) / kind 2 (items) hit events as melee (Q4.1).
2. **There is no cached `enh[]` array.** `0x497E10(type, recno)` recomputes the combined enhancer value of one type on every query (weapons, bow, carried rings). Because `0x4A42F0` tests live HP/EP, ring bonuses switch on and off as HP/EP change. Go must compute per query, not once on equip (Q5.2). `0x523320` (max HP) even calls `0x497E10(1)` which calls `0x4A42F0` which calls `0x523320`: a latent infinite recursion if a MAX_HIT_POINT ring had a MAX_HIT_POINT requirement; shipped data avoids it, Go needs a guard.
3. **Formation geometry uses a 256-step byte-angle LUT** (`0x576240` truncates `rad * 40.7437` into a byte; `0x576ac0`/`0x5768d0` are table cos/sin). The RTS move command `0x44CFB0` uses float sin/cos instead. Quantise only in the `0x4FA0F0` path.
4. **Recruited troops are raised to the leader's level** (`0x523190(leader.level)`), team size cap is 20 (`count < 0x14`).
5. **AI auto-heal (`0x4FD980`)**: tier<3 members heal from the LEADER's second bag (`equip+0x1A`); tier>=3 try their own inventory (`equip+0x16`) first, then fall back to `equip+0x1A`. FACTS line 295 ("needs +0x16/+0x1A, tier>=3") is only half of it. Trigger ratio uses base max HP `U+0x13D`, amount fit uses effective max HP (`0x523320`).
6. **.UNI initial task**: `Task` is only `none` (5910), `TOWER_ATTACK` (182), `idle` (21) in the shipped data; params are the spawn coordinates, not a place id (see Q3.5).
7. **Crit flag `+0x1B4`** is set by a typed-sequence minigame (`0x462810`/`0x462970`), armed by a big HP loss of the main character; it is only read by the kill XP (`0x7C6240`, CRITEXP) and the hero damage x2 (i4).

---

# G3 teams and formation

## Q3.1 Leader record `+0x33`: the team/formation object

**ANSWER [C].** `U+0x33` is a pointer to a 0x58-byte zeroed object (ctor `0x528660` = memset 0x58, allocated by `0x447600` MakeLeader). Non-null = this unit is a leader (`0x44A660`). A member has `U+0x37` (i16) = leader recno, `U+0x31` (i16) = group id, `U+0x39` (i16) = 0 (set to 1 when the team is disbanded, `0x42DD70`). `0x4216D0` returns the unit itself if it has `+0x33`, else the unit `U+0x37` points at (0 if invalid): "leader of a leader = itself".

Formation object layout:
| off | type | meaning |
|---|---|---|
| +0x00 | i16 | leader recno (set by `0x447600`) |
| +0x02 | u8 | member count (max 20: join refuses when `count >= 0x14`) |
| +0x03.. | i16[count] | member recnos (byte offset `3 + 2*i`) |
| +0x2B + 2*rank | i16[] | per-rank counters (`rank = member U+0x104`), `++` on join (`0x5287D0`) |
| +0x37 | u8 | formation mode, always 1 (grid) from `0x447600` (mode 2 in a UI-side object `0x45A010`) |
| +0x38,+0x3C,+0x40 | f32 | formation anchor x,y,z = leader position at last recentre |
| +0x44 | f32 | anchor heading, RADIANS (copied from `leader U+0x1A`, `0x4FA0F0`) |
| +0x48,+0x4C,+0x50 | f32 | previous anchor (x,y,z) |
| +0x54 | f32 | previous heading |

**Who becomes a leader / member (`0x558890`, after the `CreateUnit` pass; `0x5089E0`; `0x438F80`):**
```
for every unit: if U.+0x104 (rank, set from the type's Ranking, 0x5089E0) > 2 && U.group(+0x31) != 0:
    MakeLeader(U)                       // 0x447600: alloc object, count=0, mode=1, anchor=prev=U pos/heading,
                                         // also registers the unit with its nation (0x47B600/0x4B5E40)
for every unit with rank < 3 && group != 0:
    for every unit L that has +0x33 && L.group == U.group:  JoinTeam(U, L)   // 0x438F80
```
Note: a unit that gets rank > 2 later (`0x5089E0(rank)`) leaves any team (`0x42FCB0`) and becomes a leader if not already.
`JoinTeam(U, Lrecno)` (`0x438F80`): `Lrecno==0` -> leave (`0x42FCB0`: `0x5288F0` removes from list, `U+0x37 = U+0x31 = 0`, `U+0x2F = 0`). Else first `0x42DD70` (U dissolves its own team if it was a leader: every member `0x42FCB0` + `+0x39=1`, frees the object, `+0x33 = 0`), then if `leader.count < 20` and (`leader.nation == 0` or `U.nation == 0` or equal): `U+0x37 = L; U+0x39 = 0; U+0x31 = L.group`; add to list (`0x5287D0`: dedupe by recno, append, `rankCounter[U.rank]++`, recompute formation `0x4FA0F0(1,1)`); `0x523190(L.level)` raises U to the leader's level (via `0x5229A0(rec(L).exp - U.exp)` then skill scan).
`0x42FCB0` leave also frees the slot assignment indirectly through `0x5288F0` (ends in `0x4FA0F0(1,1)`).

**Leader power** (`LeaderLeadership` wiring) is outside this question.

## Q3.2 FOLLOW_FORMATION (order 15, `0x4BE770`) and slot geometry

**ANSWER [C].** Two parts: (a) the leader recomputes per-member offsets (`0x4FA0F0`), (b) each member's executor walks to `leaderAnchor + its offset`.

### (a) `0x4FA0F0(this = formation obj, recentre, mode)` slot table
Called with `(1,1)` on join/leave/disband, with `(0,1)` every frame-ish from the unit update `0x52C490`, `(1,0)` by a script builtin `0x658810`, and with `(1,1)` by `0x4BDF90`/`0x44CFB0`. With `recentre==0` it returns unless the leader has moved `>= LD_FM_DT` (squared 160000 = 400^2 units) from the stored anchor. Steps:
```
if leader.task(+0x2A5) == 12 (RTS_MOVE_TO): return                      // RTS drives the anchor itself
if not (leader task in {1 ATTACK_PLACE, 6 DEFEND_PLACE} && leader.(+4)!=0 && (+6)!=0 && leader.p1(+0x2AA) == leader.(+4)):
     // normal path
     if dist2(leader, anchor(+0x38,+0x3C)) < LD_FM_DT: { if recentre==0 return; }   // else recentre
     else if recentre==0:                                    // moved far: re-anchor
          prevBehind = 0x451DC0()  // point behind PREV anchor (below); store before overwriting
          anchor = leader.pos (x,y,z); anchor.heading = leader.U+0x1A
          curBehind = 0x44A950()
else:  // leader stands on a place slot (U+4 = place id, U+6 = slot index)
     anchor = place.slot[U+6].pos (0x4C2470 = place+0xC6+(slot-1)*12), heading = place.slot angle (place+0x15E+slot*4)
delta = curBehind - prevBehind        // 0x60CC90 = subtract
if mode byte == 1:
   n = count; cols = n<2:1, n<5:2, n<10:3, n<17:4, n<26:5            // 0x4FA0F0 local_3c
   depth = (cols-1)*100                                             // local_248
   for i in 0..n-1:                                                 // slot i
        fwd = -100 - (i / cols) * 100                               // row, behind the anchor
        lat = depth/2 - (i % cols) * 100
        a = byte(anchor.heading)                                    // (u8) trunc(rad * 256/2pi), LUT sin/cos, 256 steps
        off[i].x = cos(a)*fwd - sin(a)*lat
        off[i].y = sin(a)*fwd + cos(a)*lat
        raw[i]   = (fwd, lat)
        classify member i by 0x42D0A0(type).+2:  1,4 -> infantry bucket A;  2,3 -> bucket B;  5,6,8 -> bucket C   (class 0,7,others: no slot count)
   slot indices are consumed in the order A, then B, then C (the first nA slots go to infantry, next nB to classes 2/3, last nC to 5/6/8)
   for each bucket, for each slot k in it:
        j = 0x45DE50(slotWorld = anchor + off[k], raw[k], delta, visited[], bucketType, _, hysteresis 10)  // pick best member
        member[j].+0x412 = off[k].x; +0x416 = off[k].y; +0x41E = depth; +0x422 = raw.fwd; +0x426 = raw.lat
   leader.+0x41E = depth; leader.+0x422 = leader.+0x426 = 0
```
`0x45DE50` (greedy matching, [C]): over members not yet visited and alive of the right class bucket (bucket 1: classes 1,4; bucket 2: classes 5,6,8; bucket 3: classes 2,3 as passed by the three loops, note the call order is A=1, B(2,3)=3, C(5,6,8)=2): candidate position = member pos if its dist2 to the old anchor `(+0x48,+0x4C)` is `>= LD_FM_DT` else member pos + `delta`; `d = sqrt(dist2(candidate, slotWorld))`; best = minimum d (ties go to the later index, `<=`). Stickiness: if some member already has this slot's raw offset (`+0x422/+0x426 == raw`), prefer it when `its d < bestD + 10`. Marks visited, returns the 1-based member index.
`0x44A950` / `0x451DC0` "point behind the formation": `back = -100 - bucket/2` where `bucket = 0,100,200,300,400` for count `<2,<5,<10,<17,<26`; `p = (cos(h)*back + anchor.x, sin(h)*back + anchor.y)` (byte-angle LUT, the lateral term is 0). `+0x38/+0x3C` for the current anchor, `+0x48/+0x4C` and `+0x54` for the previous.
Spacing constants: 100 world units both ways (`local_40 = 100`).
**Member slot world position** (`0x448870`): `anchor(+0x38..+0x40 of leader obj) + (U+0x412, U+0x416, U+0x41A)`; non-members, non-leaders and leaders without an object just use their own position; a leader's own slot is its position (its offset is 0).

### (b) executor `0x4BE770` (order 15; p1,p2,p3 = frozen target, `+0x32` path-share flag, `+0x36` guide recno)
```
if action(U+0x215) in {0x40,0x41,0x42,0x3C,0x29,0x4E}: order done (+0x1D=0)            // knocked/stunned/mount-bump
elif now > deadline(+0x3A):  stop(0x4C1480)   // 0x422F10 stop path, U+0x3F6 = U+0x3FA, 0x508B90(0,1) idle, order done
elif not busy(0x510F80: actions 8,0x19,0x1C-0x22,0x46,0x49,0x53 busy) and can-move(0x508AB0: actions 1-6,8,0x43,0x59,0x5A):
    if order.p3(+0x2A) == 1: target = (p1, p2, U.z)                        // already frozen
    else: target = 0x448870(slot world pos);  p1 = (int)target.x; p2 = (int)target.y; p3 = 1
          if has leader obj: leaderObj.(+0x54) = (+0x44); leaderObj(+0x48..+0x50) = (+0x38..+0x40)   // freeze "previous"
    d2 = dist2(mounted(0x430190) ? mount rider pos(+0x1E2) : U pos, target)
    reach = REACH_DT(DAT_A3CC28=15); if mounted or class 8 or U+0x22 > 1: reach *= 2
    if d2 <= reach^2:                                   // arrived
         stop (0x4C1480); if leader && U+0x102 != 0 (AI): 0x50ABD0(leaderObj.+0x44 / pi * 180)  // face formation heading in degrees
    else:
         if guide(+0x36) valid: if guide dead: +0x32 = 0; if guide's current order id != 15 (or no queue): +0x32 = 0;
              if dist2(U, guide) >= LD_FM_DT: +0x32 = 0                      // too far to share path
         else +0x32 = 0
         if target of attack (+0x2D7) alive and its dist2 < d2: stop (an enemy is nearer than the formation point)
         budget = (d2 >= 2250000 (1500^2)) ? 1000 : 500
         r = 0x505DD0(target, budget, shareFlag(+0x32 != 0), guide recno)   // path-follow primitive; returns 0..3
         if r != 3 and r != 0: +0x32 = 0
```
So the order keeps being re-issued by the AI (FOLLOW_FORMATION prio 2/-2, team flag 1, timeout 10000 ms); it is never "completed", it ends by deadline, hit action, or an AI replacement. The frozen target is refreshed only when the order record is recreated (new queue entry) or when the deadline is hit.
`0x505DD0` (path primitive) [U on exact return-code semantics]: arg 4 is a 500/1000/2000 ms re-plan budget; arg 5 selects "follow the leader's path"; returns 3 when it is stepping in lock-step with the guide (within 320 units), 2 when no route, 0/1 pending/ok. The Go nav can substitute its own path request; the executor semantics above are independent of it.

**Go: lacks** the whole object (Leader and TeamMembers are `0` / `nil` stubs in `ai_play.go:244-247`), the slot table, the 3-class greedy matching, the frozen target, and the 400^2 re-anchor rule. Port as `type formation struct{leader,count,members[20],rankCount[...],mode,anchor,ang,prevAnchor,prevAng}` plus per-unit `slotOff, depth, raw`.

## Q3.3 RECRUIT (order 18, `0x4C09A0`)

**ANSWER [C structure, H on resource semantics].** Executes once and ends (`+0x1D = 0` at every exit).
```
nation = 0x47B600(U.nation) (0x509400) ; if none: end
if U not a leader (no +0x33): end
find type T: for t = typeCount (DAT_A48D8C) down to 1: first with T.race(+0x14D) == U.+0x10A (race of the leader) && T.ranking(+0x149) == 0
if none: end
n = 0
while leader.count < 20 && 0x4B5BF0(nation) pays:           // nation money >= 2.0, nation+0x14A5 >= 1.0 and nation+0x1385 >= 1
        // pays: 0x4B5010(9, 2.0, 0): nation.+0x1371 -= 2.0; stats[9] += 2.0; +0x1475 += 2.0; +0x138D -= 2.0; then +0x14A5 -= 1.0; +0x1385 -= 1
    id = 0x51DFC0(T)  (spawn);  r = rec(id)
    0x5089E0(0) rank 0; 0x509250(U.nation) ; 0x4FED00(U.+0x335) (region/model id of the leader)
    JoinTeam(r, U)   (0x438F80: sets group, raises level to the leader's level)
    r.+0x102 = 1  (AI controlled);  newRecno[n++] = id
leader pos P = 0x4FEDB0, leader heading h = 0x4FF850
for each new unit k: pos = P + (r.+0x412, r.+0x416, r.+0x41A)  (offset assigned by the 0x4FA0F0(1,1) inside the join); heading = h
```
The nation fields `+0x1371`/`+0x14A5`/`+0x1385` and the amounts 2.0/1.0/1 are [C] as constants; their meaning (gold, a supply float, a population count) is [H]. Cost applies per recruited soldier, loop recruits as many as are affordable up to the team cap. Spawn point is the leader position plus formation offset (so the troop appears in its slot behind the leader).
**Go: lacks** everything (task RECRUIT_TROOP=3 routes to handlers that issue order 18, but no executor exists).

## Q3.4 Task parameter storage, `get_curr_task_para` (`0x652190`) and `curr_task` (`0x6520D0`)

**ANSWER [C].** The unit's own task record is `U+0x2A5` (i32 task id, 0 = none), `U+0x2A9` (u8 priority, set to 1 by the loader), `U+0x2AA` p1, `U+0x2AE` p2, `U+0x2B2` p3, `U+0x2B6` p4 (i32 each; p4 is treated as an absolute-ms deadline by the validator `0x527F10`, 0 = none), `U+0x2BA` = 0. Written by `0x527FB0(task)` (validates `0x527F10`, runs `0x528300` (clears slot reservation when the previous task was 0xF), copies the record, resets the temp record, and for task 0xF sets `U+0x29D = 1` + `0x49D810`).
```
get_curr_task_para(u, n):   // 0x652190
    if u.task(+0x2A5) != 0: return u.p_n                       // own task
    else if leader exists:   return leader.p_n                   // inherits the leader's params
    return 0
curr_task(u):  // 0x6520D0
    if dead(u)=0
    t = u.task; if t != 0 return t
    leader=0x4216D0(u); if !leader or leader.task==12: return 0   // RTS move task does not propagate
    u.+0x3C9 = leader.+0x3C9 ; return leader.task
```
`0x527F10(unit, newTask)` returns 1 = ACCEPT (the caller `0x527FB0` returns 0 without storing when it returns 0): if `0x432B90()` is true (a global lock, presumably cut scene/script hold) it rejects; else it accepts when `cur.id(+0x2A5) == 0`, or `cur.prio(+0x2A9) < new.prio`, or (`cur.p4(+0x2B6) != 0` and `cur.p4 < now`); otherwise rejects. [C]
**Go: lacks** `TaskPara` (returns 0), leader inheritance, `U+0x3C9` copy.

## Q3.5 How `.UNI` Group/Task/Range becomes the initial task

**ANSWER [C].** In `CreateUnit` (`0x558A60`): `Group:` -> `atoi` -> `U+0x31` (short; `none` -> 0). `Task:` is looked up by `0x4E4610` (names of `give_task`: ATTACK_PLACE=1, ATTACK_UNIT=2, RECRUIT_TROOP=3, HELP_TROOP=4, FLEE=5, DEFEND_PLACE=6, IDLE=7, TOWER_ATTACK=8, SCOUT=9, FOLLOW_UNIT=10, ... unknown/`none` = 0). `Range:` -> int. After the block (`0x5590B7/0x5590EE`, disasm):
```
if task != 0:
    if task == 8 (TOWER_ATTACK):  newTask(8, prio 1, p1 = Range, p2 = 0, p3 = 0, p4 = 0)
    else:                          newTask(task, prio 1, p1 = ftol(unitX), p2 = ftol(unitY), p3 = Range, p4 = 0)   // unitX/Y = spawn coords incl. sector origin
    0x527FB0(newTask)               // stores into U+0x2A5.. as above
```
Shipped data: Task is `none` for 5910 units, `TOWER_ATTACK` for 182, `idle`/`Idle` for 21 (nothing else). So the initial task params for IDLE are (spawn x, spawn y, Range) and for TOWER_ATTACK just Range in p1. (Disasm push order at `0x5590C0-0x5590E8`: `0, Range, ftol(-0x1dc), ftol(-0x1e0), 1, task` with `-0x1e0` = X and `-0x1dc` = Y from `local_1e4/local_1e0`.) Note `0x4FA0F0` compares a leader's `p1(+0x2AA)` with its place id `U+4` only for tasks 1/6 (place-based tasks issued at run time through scripts/AI, not from `.UNI`).
Also in CreateUnit: `Treasure`/`TreasureLevel` -> `U+0x1C5/+0x1C7`; `UnitLevel` (default 1) -> `0x523190(level)` (level up to it); if rank<4: `0x4A95A0` skill scan; HP set to maxHP. The group id only matters for the team pass of Q3.1.

## Q3.6 `0x5377B0` and the type-handler preamble

**ANSWER [C].** Shared preamble of the type-1..7 handlers (FACTS, `0x6512D0`): dead -> return 1; behaviour string "NEAREST"; `task = 0x6520D0`; hit/knock/die action set `{0x23-0x28,0x40,0x41,0x42,0x29,0x2A}` -> if `task == 7` and `0x652190(u,1) == 0` end the task (`0x652370`, and the leader's if also 7); return 1. `0x5377B0` itself (types 1/2 tasks 10 and 18, FOLLOW_UNIT/RECRUIT hand-off):
```
tgt = p1 = get_curr_task_para(u,1);  dist = p2 = get_curr_task_para(u,2) or 180 if 0
d = sqrt(dist2(u, target(p1)))  (0 if target missing)
R = 0x6592C0(tgt)                // follow radius: 200 if tgt is not a leader; if leader: bucket*100+200 with bucket 1,2,3,4,5 for count <2,<5,<10,<17,<26 (mode 1) else 200
if d > R + 200:   give_order(u, FOLLOW_UNIT 16, prio 0, team 1, p1=tgt, p2=dist, p3=R, p4=0, 5000 ms); 0x6558D0(u,0) (clear target); return 1
else behave as the generic engage template 0x534090 (E@150 -> ATTACK else ACTIVE + enemy@200 and rand(50)==0 -> ATTACK ... see FACTS)
```
[C]. The bucket radii are 300/400/500/600/700 for team sizes 1/2-4/5-9/10-16/17-25.

## Q3.7 Executors

Common: order record `this`: `+0x1D` id (0 = finished), `+0x21` priority, `+0x22/+0x26/+0x2A/+0x2E` p1..p4, `+0x32` path-share flag (set by team propagation `0x661340`: 1 for members, 0 for the issuer), `+0x36` guide recno (the issuer), `+0x3A` absolute deadline ms. "Hit set" H = actions `{0x40,0x41,0x42,0x3C,0x29,0x4E}`. Almost every executor ends (`+0x1D = 0`) when the unit's action is in H.

| order | executor | params | rules [C unless noted] |
|---|---|---|---|
| 3 JUMP | `0x4BF510` | none | H -> end. If `U+0x213 == 1` (airborne): wait; end when `now > deadline`. Else start jump `0x501190(0x1A,0,1)` (so it re-issues the jump every tick the unit is grounded until the deadline; there is no landing check). |
| 5 MOVE | `0x4BF5F0` | p1 = speed code (0,1 -> action 0x0A walk; 2 -> 0x0B run) | H -> end. If current action is 9, 0x0A or 0x0B: if remaining clip time `0x5045F0() == 0.0` restart that action, else if `now > deadline` end. Otherwise `0x500D10(0)` then start action by p1. No target: it moves forward with the unit heading (ends by deadline only). |
| 9 MOVE_ON_TRACK | `0x4BFD70` | p1 = track id (`0x49AB40`, 0 or `unit+0x339` path missing -> end), p2 = which end (0 = first node, 1 = last node `+0x4A + (n-1)*0x54 + 8`), p3 = loop flag | end if no track / `track.nodeCount(+0x46) < 2` / deadline passed (`0x4C17A0`: stop + clear `U+0x3C9`). Target = node position; `d2` to it; if p3 != 0 and `d2 <= reach^2` (reach = REACH_DT 15, x2 for mounted/class 8/`U+0x22>1`): flip p2 (0<->1), i.e. ping-pong; with p3 == 0 it never completes on arrival. Sets `U+0x3C9 = p1`; budget 500 ms, 1000 ms for rank>2 (`U+0x104 > 2`) when `d2 >= 2250000`; calls `0x505DD0`; result 3 clears `+0x32` if the guide is dead or its order id != 0xF. |
| 14 APPROACH_PLACE | `0x4BDF90` | p1 = place id (table `0xA484D0`; invalid -> end), p2 = optional second region id (table `0xA5D100`), p3 = unused | H or `now > deadline` or place invalid -> `0x43DA10` (stop). Needs no busy action (`0x510F80`) and can-move (`0x508AB0`) and no current path (`U+0x3C9 == 0` or path empty). Branch R (p2 resolves): if unit inside place bounds -> stop; else target = random point in the region rect: `x = rand(ftol(rect.w)) + rect.minX(+0x39)`, `y = rand(ftol(rect.h)) + rect.minY(+0x3D)`, rect size from `0x46D670` (rect `+0x29,+0x2D`) [S: the `__ftol` args are the rect dimensions]. Branch S (slot mode): leaders reserve a slot (`0x45E620`: the slot already holding me, else the free slot nearest to me; sets occupant `place+0x192+4*i`, writes `U+4 = place`, `U+6 = slot`, re-runs formation `0x4FA0F0(1,1)` when it changed) and walk to the slot position `place+0xC6+(i-1)*12` (heading `place+0x15E+4*i`); members whose leader owns a slot use `0x448870` (slot + formation offset); anyone with no slot picks a random point around the place centre (`place+0x3A bounds`, x=`place+0x3A`...). Arrival: `d2 <= reach^2` with reach = REACH_DT (x2 mounted/class 8/`+0x22>1`) -> stop (`0x43DA10`) and face the slot heading (`0x50ABD0(angle/pi*180)`). Re-plan budget 500, 800 (`> 250000`), 1000 (`> 2250000`), 1500 (`> 6250000`), 2000 (`> 12250000`) ms by squared distance. Place bounds test `0x60D5F0`: inclusive AABB `{min xyz, max xyz}` at `place+0x3A`. |
| 15 FOLLOW_FORMATION | `0x4BE770` | see Q3.2 | |
| 16 FOLLOW_UNIT | `0x4BED40` | p1 = target unit, p2 = bearing offset in degrees, p3 = distance | H -> end; `now > deadline` -> `0x4C14E0` (stop). Target invalid or `0x510F80` -> stop. Needs can-move. Goal = `target.pos + p3 * (cos, sin)(targetHeading + p2*pi/180)` (`0x577340`/`0x577B50/10` = degrees helpers; `U+0x1A` heading). `d2` goal from me (mounted: from rider). If `d2 <= reach^2` (REACH_DT 15, x2 mounted/class 8/`+0x22>1`): stop and `0x50ABD0(target.heading/pi*180)` if I have a leader; else if my distance to the target is `< p3` (already closer than the follow distance) stop; if my target (+0x2D7) alive and nearer than the goal stop; else `0x505DD0(goal, budget 500, 1000 when my distance to target >= 1500, share flag, guide)`; non-3/0 result clears `+0x32`. |
| 17 GATE_OPEN | `0x4A71F0` | p1 = item (gate) id, p2 = 0 open / 1 close | Always ends the same tick (`+0x1D = 0`). p2 == 0: if the gate's state byte (`obj+0xD1` of `vtbl+0x4C`) == 1 post event 0x20 (kind 2, count 1, gate id, 1.0f scale, start=end=now, pos = unit pos). p2 != 0: same when the state byte == 0. So "toggle to desired state". |
| 18 RECRUIT | `0x4C09A0` | none | see Q3.3 |
| 22 SPECIAL_MOVEMENT | `0x4C2680` | p1 = clip index (action `0x6B + p1`), p2 = effect/item id, p3 = repeat count | `now > deadline` -> clear `U+0x233 = U+0x227 = 0` (combo string), stop `0x508B90(0,1)`, end. If the current action is `0x6B+p1`: when the clip finished (`0x5045F0 == 0.0`): `p3 < 1` -> clear combo, stop, end; else restart the clip (`0x501190(0x6B+p1)`), `--p3`, play effect `0x5ABE30` at the id's anim. Else if can-move (`0x508AB0`) and `p3 > 0`: start the clip, set order id to 0x16 (itself), `--p3`, effect. [S on the `+0x86` effect test, mis-decompiled `||`] |

**Priorities/timeouts** are chosen by the AI (FACTS Q4.10: APPROACH_PLACE prio 1/99 30000 ms, FOLLOW_FORMATION prio 2/-2 10000 ms, FOLLOW_UNIT 16 prio -1/0/5 5000/20000 ms, MOVE_ON_TRACK prio 1).

**Go lacks** (T3): all of the executors above except what `queue.go` already hosts; `TaskPara`, `Leader`, `TeamMembers`; place objects with slots (+bounds AABB, occupant array); region rect; the `+0x32/+0x36` share flag.

---

# G4 hero action set

(Existing facts reused: FACTS 290-292, 303, 343-344, i1 §2-3, i4 §3, §6.)

## Q4.1 Energy attack: start gating and damage path

**ANSWER [C].** Start `0x437910(ctl, pressed)`, from the FPS chain, key = energy button or light+heavy together:
```
unit = ctl.unit; if dead: return 0
if 0x4CD510() == 1 (script-forced/cutscene): return pressed ? 1 : 0       // no action, consumes
costEP = ftol(epConsume * (float)(maxEP * EGATK_MP) / 100.0 / 100.0)      // 0x523700, epConsume = 0x497E10(0x15,recno) (starts 100), EGATK_MP 0xA3CD28
costHP = ftol(maxHP * EGATK_HP / 100.0)                                    // 0x523320, EGATK_HP 0xA3CD1C
fail if !pressed || !canAct(0x500BA0) || U+0x213 == 1 (airborne) || U+0x23F != 0 (lockout) || EP < costEP || HP <= costHP
need action row for 0x1E: 0x500D40(0x1E) or (skill 0x50D4B0 != 0)
0x501190(0x1E,0,1); ctl+0xA8 = 0 ; 0x462810(key 'E' = 0x45, reset 0) (feeds the crit minigame); EP -= costEP (0x4FE5D0); HP -= costHP (0x4FE510); U+0x151 = now (EP regen stamp); ctl+0x96 = 0
```
**Damage path:** NOT event 0x200. `0x501190` for actions `{0x1C,0x1D,8,0x19,0x1E,0x1F,0x20,0x21,0x49,0x53,0x46,0x44}` posts the same hit events as melee: with an anim controller (`U+0x2F5 != 0`) two events (kind 1 = units, kind 2 = items/structures) with `start = end = now + hitScript.StartTime (+0x28)`, radius = `hitScript.Range(+0x30) + max(weapon slot item +0x32 of slots +0x1BD,+0x1BF)`, repeat count 1 (2 for action 0x49, the mounted lance), owner = attacker recno, position = attacker pos. Without a controller (AI units that have no model) the hit is posted immediately: radius `maxWeaponReach + 0x32 (50)`, plus a 0x200 interaction pulse of radius 100.0. Energy/rush hits reach `0x75D540` event 1/2 -> `0x509950` (kind D for 0x1E-0x21; k1 etc. in FACTS 319), victims in 0x1E-0x21/0x53 are untouchable, and stability: energy/rush give a 50% knock-down (i4 line 72). Actions 0x1E-0x21 are the four energy variants; which one plays follows the row key `U+0x21B/0x21D` (the clip table), the start always asks 0x1E. What is NOT verified: the `StartTime` of the JOAN_ATK_ENERGY hit script (it sits in the action/hit script resource `0x416F20(id)+0x28`); read it from the shipped anim script to complete the window. [U on that number only]
**Q4.18 "window (Q4.18)":** no separate window: the energy hit is the clip's hit script instant (EndTime unused, FACTS 334).
**Go: present** `EnergyAttackCost/CanEnergyAttack` (`rules/combat.go:20-35`). **Lacks:** the start function (action 0x1E, lock `+0x23F`, EP/HP deduction, regen stamp) and the unified hit-event posting for 0x1E-0x21/0x53.

## Q4.2 Rush

**ANSWER [C].** Two entry points. (1) In `0x4367C0` when a rush chord is pressed (`param_4 != 0`, "tap == 4") and `U+0x23F == 0`, can act, `U+0x213 != 1`: row for action 0x53 exists (`0x416DC0(0x53)`) and `0x500D40(0x53)` ok (skill 0xC, `ENERGY_PT < EP` strict in that check): `cost = row.ENERGY_PT(+0x18)`; if `U+0x1C1 != 0`: `cost = epConsume(0x497E10(0x15)) * cost / 100` (int); if `cost <= EP`: `EP -= cost; 0x501190(0x53,0,1); ctl.+0xA8 = 0; return 1`. (2) The fallback inside the light-press branch when no combo is playing and the unit is not airborne and `param_4 != 0`: same without the `0x500D40`/skill test (charges the raw row cost, scaled by epConsume only in branch (1)). Order 21 (`0x4BCDB0`) = the AI/script version (FACTS 292). Action 0x53 posts the kind-1/2 hit events as in Q4.1; rush damage enhancer = type 0xE.

## Q4.3 Jump attack (`0x4367C0`) and the down attack order

**ANSWER [C].** `0x4367C0(ctl, lightPressed, heavyPressed, rushChord)` is the on-foot combo controller (per-frame, after energy). While **airborne** (`U+0x213 == 1`, the jump phase) and `canAct`:
- light: if the combo string empty (`U+0x227 == 0`), current action not 0x1A (jump-up) and not 0x18, and `now - U+0x351 > 0x32` (50 ms since the last jump-phase stamp): `0x501190(0x1C, 0x44, 1)` (attack action with key 0x44 = 'D' jump attack light), ctl+0x96 = 0.
- heavy: needs an action row `0x416E30(0x1D, 'E')` (jump energy attack), and (`0x416ED0` requirement true or skill `0x50D3D0(10,0)`): `cost = row.ENERGY_PT * epConsume/100`; `cost <= EP` -> `EP -= cost; 0x501190(0x1D, 0x45, 1)`; stamps ctl+0x97 = now.
Jump-B damage enhancer = type 0xD (`JUMP_ATTACK_B_DAMAGE`), k1 kind 0xA for actions 0x1D/8/0x19.
**On the ground** the same function implements the A/B chain (FACTS 343) and chords. **Down attack**: order 19 (`0x4BC8A0`, also used by AI and the "down" keystroke): ends if action already 0x22, deadline passed, or H; otherwise requires not mounted (`0x430190 == 0`), not on a ladder (`0x42D690 == 0`), canAct and an action row for 0x22 (`0x500D40(0x22)`); if the unit is mid-attack 0x1C with a combo string and its clip finished, clear the combo (`U+0x233 = U+0x227 = 0`); `0x501190(0x22,0,1)` and the order stays until it observes action 0x22 (then ends). Action 0x22 posts event kind 0x400 (the "hit a downed unit" event; radius from the clip, start now+0 / hit script) which `0x75D540` treats as the down-attack damage (also calls the kill handler on death). Down damage enhancer = type 0xF. No energy cost [C].
**Go lacks:** jump attack branches (0x44/0x45 keys, `U+0x351` 50 ms gate), down-attack executor, 0x400 post.

## Q4.4 Ranged aim/shoot controller (ctl `+0xAC` mode)

**ANSWER [C structure; aim-assist U].**
Enter (`0x42B3C0(ctl, pressedEdge)`; Range key id 0x12): needs hero with a controller (`U+0x2F5`), not script-forced, edge, canAct, `U+0x213 != 1`, not dead: `0x501190(1,0,1)` (idle), `U+0x371 = 0`, `ctl+0xAC = 1` (field `+0x2B*4 = +0xAC`), `ctl+0xBF = 1`, `ctl+0xC0 = now`, `ctl+0x97 = now`, camera slot 1 (`0x429860(1)`), aim state zeroed (`+0xB9`, `+0xBB` target = 0, `+0x96 = 0`, `+0xB5 = 0`), aim heading `+0xB1 = U heading/ (pi/180)` (+360 if negative), `+0xAD = +0xB1 * pi/180`; if the bow item (`equip+0xE`, `0x497580`) has ammo (`item+2 != 0`) start the draw action `0x501190(0x30,0,1)`; `0x42C260`/`0x42C7C0` aim cone using `AIM_MXD`(DAT_A33758) and `AIM_HA`(_DAT_A33754) from `{CHARMOVE}`.
Per frame in range mode (`0x42A810`, FACTS 119): if `!0x42D160()` -> leave (`0x42B6E0`) or fire (`0x42BA40`) else aim (`0x42BCD0`).
Fire (`0x42BA40(ctl, pressed)`): requires `pressed`, action exactly `0x36` (aim-ready), equipment present (`U+0x1C1`), bow slot (`equip+0xA`, `0x497560`) and ammo slot (`equip+0xE`, `0x497580`) non-null. Direction: if a lock target (`ctl+0xBB`) is alive: `normalize((target.pos + (0,0,+60.0 z)) - camera/aim origin 0x423FE0)` else camera ray `0x60C220(0x60BD00(...))`; store `U+0x365/+0x369/+0x36D = dir`; `0x501190(0x33,0,1)` (shoot), `ctl+0x97 = now`, `ctl+0x96 = 0`. Ammo: `0x497490(equipItem, 1)` decrements `item+2` by 1 in the projectile launch (`0x5133E0` ranged-fire cases) and drops the item (`0x497440`) at `<= 0`.
Leave (`0x42B6E0`): `0x5124B0(1)`, `U+0x357 = 0`, `ctl+0xAC = 0`, `+0xBB = 0`, `U+0x371 = 0`, camera slot back (`0x4297D0`, `0x427CC0(1)`), restore the main-hand weapon slot, idle `0x508B90(0,1)`, `0x436190`.
**Go lacks** (T4 "Bow mode"): all of it. Projectile families and ARW_FC exist (FACTS 225-227). [U: the exact aim-assist cone math in `0x42BCD0/0x42C260`.]

## Q4.5 Chain key `0x438820` and the crit flag `+0x1B4`

**Chain key** (FACTS 289, 344): confirmed unchanged: needs row CHAINAVAIL != ' ', `elapsed <= (CHAINPRO/1000 * clipDuration) / comboLevel` (CHAINPRO 200), action 0x1B, `comboLevel++` (signed byte `ctl+0x9D`, no cap), `ctl+0x96 = 1`, `ctl+0x97 = now`.
**Crit flag [C]:** mainChar `+0x1B4` is written ONLY by `0x462810(key, reset)` (the "critical attack" interface object, `this` at `0x45F860`). Mechanic:
```
arm  0x462970 (called from the hero per-frame 0x416680 when mainChar.prevHP(+0x139) - HP(+0x135) > CRI_DIFF (DAT_A3CC78, 10) and not RTS mode 4;
              then prevHP := HP):
     now stamp +0x27 = now; pick a random entry of the hero's action list (0x417AD0 count, 0x590540) until 0x416ED0 (requirement) ok;
     copy its combo letters (row+8, up to 6) into obj+0x1F; len(+0x25) = number of 'A'/'B' letters; idx(+0x1D)=0; +0x37=0; +0x18=1 (active); +0x19=0
expire: UI 0x45FAE0: when now >= stamp + CRI_TIME (_DAT_A33750, 10000 ms) active(+0x18) = 0
input  0x462810(key, reset): every call first mainChar.+0x1B4 = 0; if active:
        if reset: idx = 0
        if idx != len: if key == seq[idx]: idx++ ; if idx == len: play "CRITATT", +0x37 = 1, +0x18 = 0, +0x19 = 1, mainChar.+0x1B4 = 1, +0x2F = now
                       else idx = 0
     keys fed: 'A' 0x41 light, 'B' 0x42 heavy, 'C' 0x43, 'E' 0x45 energy (calls from 0x4367C0, 0x437910, 0x43CA90 mounted, 0x437B60 jump release, 0x436250 defend)
```
So the crit flag is true for the one hit sequence right after the player completes the displayed combo, and is cleared by the very next input event (every `0x462810` call clears it first). Readers: kill XP `CRITEXP` (i14 Q1.2), damage x2 (i4 line 17).
**Go lacks** the minigame (`CriDiff`/`CriTime` parsed but unused).

---

# G5 enhancers and items

## Q5.1 Equipment object (`U+0x1C1`) layout

**ANSWER [C layout, S on slot semantics].** Every unit gets a 0x1E-byte equipment object (`0x4F8550`, `new 0x1E`, `memset 0` by `0x495950`; `0x4959B0(0)` creates nothing, `0x495B40()` is called for rank > 2 and creates the three containers):
| off | meaning |
|---|---|
| +0x00 i16 | weapon-set kind: 0 none, 1 = two weapon pointers valid, 2 = single slot (bow) |
| +0x02 / +0x06 | `i32*` equipped item entries (primary / secondary, kind 1); entry = `{i16 itemId, i16 count-or-ammo (+2), i16 level (+4)}`. Getter `0x4974F0(slot)`: kind 0 -> 0; kind 2 -> `+0x0A`; kind 1 -> pointer at `+2 + 4*slot` (byte offset `kind*8 + slot*4 - 6`) |
| +0x0A | bow / ranged weapon entry (`0x497560`) |
| +0x0E | ammo entry (`0x497580`): `item+2` = remaining ammo (HUD box A); decremented by `0x497490` |
| +0x12 | container "rings/enhancers" (`0x457290(1,4,1)`: 4x1) |
| +0x16 | container "inventory" (`0x457290(1,6,8)`: 6x8 = 48 cells), rank>2 units have it |
| +0x1A | container "second bag" (`0x457290(1,6,4)`: 6x4 = 24 cells), leader's shared bag |
Containers are 0x3E-byte objects (`0x4571E0`): count `0x417AD0`, element getter `0x457E90(i)` (`{id,count,level}`), empty test `0x457F60`, remove `0x457EC0`. Item type record (`0x425CE0(id)`): `+2` item type (0x15 Red .. 0x19), `+0x36` MinLevel, `+0x4A` AdditionalEffectType (1..0x17), `+0x4E` value, `+0x52` inc, `+0x245` requirement count / `+0x249` requirement array (16 B `{type, V, I, flag}`), `+0x24D` secondary-effect count / `+0x251` array (12 B `{type, value, inc}`), `+0x32` weapon reach, `+0x231` potion sound id.
Go `entities/equipment.go` has `ContainerDim` (4x1 etc.), partial.

## Q5.2 `enh[]` indices and where "rebuilt"

**ANSWER [C].** The index is the enhancer type id of `0x4A45F0` (name parser): 1 MAX_HIT_POINT, 2 MAX_ENERGY_POINT, 3 STRENGTH, 4 DEXTERITY, 5 DEFENSE, 6 LEADERSHIP, 7 WEAPON_DAMAGE, 8 WEAPON_DAMAGE_MULTIPLIER, 9 REDUCE_MELEE_DAMAGE_SUSTAINED, 0xA ARROW_DEFLECT_OFF, 0xB A_ATTACK_DAMAGE, 0xC B_ATTACK_DAMAGE, 0xD JUMP_ATTACK_B_DAMAGE, 0xE RUSH_ATTACK_DAMAGE, 0xF DOWN_ATTACK_DAMAGE, 0x10 RANGE_DISTANCE, 0x11 RATE_OF_FIRE, 0x12 MORALE_BASE, 0x13 MORALE_DROP, 0x14 FATAL_KILL, 0x15 EP_CONSUME, 0x16 DAMAGE_SUSTAINED, 0x17 TROOP_SIZE, 0x18 "NONE" (0 = unknown). Matches Go's `EnhancerEffect` numbering exactly (`entities/item.go:80-98`).
`0x497E10(this = equip, type, recno)` is a query (no cache): `c = base (100 for 0x13 and 0x15, else 0)`; then fold, in this order, (a) weapon slot 0 (`0x4974F0(0)`), (b) slot 1, if kind is 1 and the pointer differs from the bow slot, (c) the bow slot `+0x0A`: each via `0x4A4200(item, level)` (primary effect when `item.+0x4A == type`, else the secondary list `+0x251` by type) giving `v = value + (level - MinLevel)*inc`; weapons/bow slots are only folded when kind is 1 (`0 < kind < 2`); NO requirement test for them; (d) then the ring container `+0x12`: for each entry `i` from count down to 1 (non-empty): skip it unless it is the highest-level entry of its item id (ties: the later index wins); `v = (item.+0x4A == type) ? 0x4A41C0(level) : 0x4A4200(...)` (skip if the item has no such effect); accepted only if `0x4A42F0(level, recno)` passes.
Fold per type: types 1-6 and 0x14: `c += v`; 7, 8, 0xA-0x11, 0x17: `c += (c+100)*v/100`; 9 and 0x16: `c += (100-c)*v/100`; 0x12: `c = max(c, v)`; 0x13: if `v != 0` RETURN 0 immediately (blocks everything); 0x15: `c = c*v/100` (integer, order of items matters).
Callers/consumers of each index [C from callers]: 1 `0x523320` max HP; 2 `0x523700` max EP; 3,4,5,6 `0x5237E0/0x523860/0x5238C0/0x523920` (STR/DEX/DEF/LEAD getters); 7, 8 `0x5104F0` (melee weapon value), `0x510BF0` (ranged value, 8); 9 + 0x16 `0x510E80` (k2) and `0x510F10` (0x16); 0xA `0x75D540` (arrow deflect) and `0x5051E0`; 0xB, 0xC, 0xD, 0xE, 0xF `0x510750` (k1 per action kind); 0x10 `0x507FC0` (bow range); 0x11 `0x42AD50` (rate of fire / draw time); 0x12, 0x13 `0x4FE8C0` (morale floor/drop); 0x14 `0x509950` (instant kill); 0x15 `0x437910/0x4367C0/0x43CA90/0x4BCA60/0x4BCDB0/0x652C10` (EP cost scaler); 0x17 `0x448080` (troop size / team capacity of a leader, ctor of a squad) [S on the semantics of 0x17: callers read the type].
Because there is no cache, "rebuild" = the next query. Go: `CombineEnhancerBonuses` already implements the fold table. **Differences:** it takes a flat list (no slot-kind gate, no highest-level dedupe, no `0x4A42F0` requirement gate, 0x13 should return 0 immediately and ignore later items, 0x15 order-dependent integer divisions) and it is not called from the engine yet (`MORALE_DROP` and friends have no caller).

## Q5.3 `0x4A42F0` requirement flow and `0x4A41C0`

**ANSWER [C].** `0x4A41C0(item, level) = item.+0x4E + (level - item.+0x36)*item.+0x52` (primary effect value). `0x4A4200(item, type, level, &out)`: primary if `item.+0x4A == type` else linear search of `+0x251` list (12-byte `{type,value,inc}`), same formula; returns 0 if absent.
`0x4A42F0(item, level, recno)`: for every requirement `{type, V, I, flag}` (`+0x249`, 16 B): `thr = V + (level - MinLevel)*I`; compare against the unit `U = rec(recno)` current state: type 1 HP: `cur = U.+0x135`, `need = maxHP(0x523320) * thr / 100`; 2 EP: `cur = U.+0x145`, `need = maxEP(0x523700)*thr/100`; 3 STR (`0x5237E0`), 4 DEX (`0x523860`), 5 DEF (`0x5238C0`), 6 LEAD (`0x523920`), 0x12 morale-base query (`0x5103C0`), `need = thr`; flag 0 (BELOW): fail when `need < cur`... literally `flag == 0` -> fail if `need < cur`; `flag != 0` (OVER) -> fail if `cur < need`. Return 1 only if all pass. It is applied only to the ring container `+0x12` entries (not to weapon/bow slots) [C]. Gryphon ring: effect MORALE_DROP with requirements MAX_HIT_POINT 50 OVER and MAX_ENERGY_POINT 50 OVER: it only protects while HP and EP are at least 50% of max (FACTS 304).
**Go lacks** the gate and the live HP/EP state input.

## Q5.4 Potions and the F3/F4 keys

**ANSWER [C].** Item types (STD.SET order R,G,B,Y,A): 0x15 Red, 0x16 Green (inert), 0x17 Blue, 0x18 Yellow (inert), 0x19 All. Amount = item `+0x4E` (not level scaled).
- **F3 (ctl key 0x13, `0x43B490(ctl, recno=0 -> self)`)**: unit with equipment; `missing = maxHP - HP`; scan the container (hidden ECX, inventory) from last to first for type 0x15 minimising `|amount - missing|` (ties: lower index, `<=` replaces); if none, same for 0x19. Use `0x50B4F0(item, 0, 0)` / `0x50BCD0(item,0,0)`; on success `count--` (remove at 0), play particle `spiritual.txt` (5000 ms) at the unit if it has a controller. `param_4 == 0` -> refuses when HP is already max.
- **F4 (key 0x14, `0x43B990`)**: same with type 0x17 and `missing = maxEP - EP`, handler `0x50BA00`. (Mounted per-frame `0x43C5C0` also routes both keys; F4 is blocked while `DAT_A51800 & 0x30`.)
- **Red `0x50B4F0(unit, item, allowDead, ignoreFull)`**: dead && !allowDead -> 0; `HP' = min(maxHP, HP + v)`, `U+0x139 = HP'`; `overflow = v - (HP' - HP)`; non-leader (`+0x33 == 0`): while overflow > 0, give to the living teammate of its leader with the lowest HP fraction (`HP/maxHP < 1`; ties first-found, scanning from the last member) up to its max, loop; leader: EVERY living member gets `+v/2` (integer `v/2`, capped at their max, regardless of overflow; `v` here is `maxHP - HP_before`-adjusted: code uses `iVar2/2` where `iVar2` = item amount); returns 1; if the drinker is the main char and `item+0x231` sound id nonzero play it (UI sound or at pos when `_DAT_A500CC > 0`).
- **Blue `0x50BA00`**: same on EP (`0x4FE5D0`, cap `0x523700`), the same overflow rule with EP.
- **All `0x50BCD0`**: HP like Red (full overflow logic) AND `EP' = min(maxEP, EP + v)` for the drinker (no EP overflow); sets `U+0x139`.
**Go lacks** the three handlers, the best-fit scan, the keys (`ActUseHPItem/ActUseEPItem` not wired), the overflow distribution and the particle.

## Q5.5 Item value `0x4A41C0` with level

Covered in Q5.3 (`value + (level - MinLevel) * inc`); weapon-value uses (FACTS 316: sum of slots `Damage + (level-MinLevel)*IncValue`, x(100+enh[7])/100, heroes only).

## Q5.6 `is_in_danger` and the tier >= 3 AI auto-heal (`0x4FD980(unit, allowDead)`)

**ANSWER [C].** Returns 0 when it used a potion (or is not applicable: dead and `!allowDead`, or the unit is the player-controlled main char and not RTS mode 4), 1 when it could not heal. Trigger: `HP / U.+0x13D (base max HP, float) < INDANGER (_DAT_A3CD24, 0.2 per FACTS)`; `missing = 0x523320(effective max) - HP`.
```
if rank(+0x104) >= 3:
     if no equip or equip.+0x16 == 0: return 1
     best Red in container +0x16 (|amount - missing| minimal, lower index on ties), else best All (0x19)
     use via 0x50B4F0 / 0x50BCD0 (item, allowDead, 1)   // 4th arg 1: allowed even at full HP
     on success: count--, remove at 0, spiritual.txt particle; return 0
leader = rank >= 3 ? self : leader(0x4216D0); if none: return 1
if leader has no equip or leader.equip.+0x1A == 0: return 1
best Red in leader.equip.+0x1A, else best All; use (same); return 0
```
Tier>=3 units that find nothing in their own bag fall through to the same `+0x1A` lookup of themselves as the leader. `is_in_danger` (script builtin `0x652A40`) calls `0x4FD980(0)`. INDANGER's runtime value 0.2 is from FACTS (gameplay.res), not re-read here.
**Go lacks** `0x4FD980` and the AI call; `aiRuntime` has no inventory.

---

## Appendix: evidence addresses

`0x447600` MakeLeader, `0x438F80` JoinTeam, `0x42FCB0` leave, `0x42DD70` disband, `0x5287D0` add, `0x5288F0` remove, `0x4FA0F0` slots, `0x45DE50` matching, `0x451DC0/0x44A950` behind point, `0x448870` slot world pos, `0x558890` team pass, `0x558A60` CreateUnit (Task/Range disasm at `0x5590B7-0x5590F9`), `0x527FB0/0x527F10` task store, `0x652190/0x6520D0` accessors, `0x6592C0` follow radius, `0x5377B0`, executors `0x4BF510 0x4BF5F0 0x4BFD70 0x4BDF90 0x4BE770 0x4BED40 0x4A71F0 0x4C09A0 0x4C2680 0x4BC8A0`, hero `0x437910 0x4367C0 0x438820 0x462810 0x462970 0x416680 0x42B3C0 0x42B6E0 0x42BA40 0x497490`, items `0x497E10 0x4A45F0 0x4A4200 0x4A41C0 0x4A42F0 0x43B490 0x43B990 0x50B4F0 0x50BA00 0x50BCD0 0x4FD980 0x495950 0x4959B0 0x495B40`. Angle constants (disasm, little-endian doubles): `0x9D8640 = 0x40445F306DC9C883 = 40.7437 (256/2pi)`, `0x9D8650 = pi/128`, `0x9D8670 = 2pi`, `0x9CFBF8 = pi`, `0x9CFBE8 = 180.0`; thresholds `_DAT_9D565C = 2250000.0`, `9D5668 = 250000.0`, `9D5664 = 6250000.0`, `9D5660 = 12250000.0`.
