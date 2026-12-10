# M9 audit: combat and AI, original vs Go port

Date: 2026-12-10. Read-only audit; no code changed. Sources: S09, S06 §3.1, g5, h3, i1, i4, i6, i10, FACTS.md, doc 08 §M9, doc 10; Go in `internal/rules`, `internal/ai`, `internal/entities`, `internal/engine`; original addresses re-checked with `dq.py` and the dump call graph (`~/ghidra-dump/joan`).

Status words: **done** (matches the original as documented), **partial**, **stubbed** (code path exists, returns a fixed value or is skipped), **missing** (nothing in Go). Effort: S under 1 day, M 1-3 days, L over 3 days. Impact is what a player notices in a mission fight.

## 0. Verdict

The formulas are in good shape; the **behaviour around them is not**. Three layers are good: damage, block, hit window, knock-down and stand-up, plus the 15 AI handler bodies as pure functions in `internal/ai` (unit-tested against a fake `World`). The layer that makes a fight feel like the original is mostly absent: the engine adapter `aiRuntime` (`internal/engine/ai_play.go`) stubs most of `ai.World`, executes only 8 of the 22 order types, and the combat sim has no kill consequences (no XP, no morale, no loot, no regen), no hero energy/rush/range/item actions, no mounted or siege combat, and difficulty is fixed to Normal.

Concrete symptoms in play today:

- Enemies never strafe or circle: the engage roll queues SHIFT, but `execute` has no SHIFT executor (`ai_play.go:586-589`, default branch pops it).
- No team or leader behaviour: `Leader()` returns 0 and `TeamMembers()` returns nil (`ai_play.go:234-235`). `FOLLOW_FORMATION`, group tasks and recruit do nothing.
- Killing a unit gives nothing. No XP, no energy refill, no morale ripple, no drop, and no corpse timer. The unit just plays DIE.
- Nobody regenerates HP or EP, and the hero cannot cast an energy attack, rush, jump-attack, shoot or use potions.
- Retaliation is absent: a hit unit does not take its attacker as target, and no attack-chance bump happens.
- Difficulty is hard-wired to Normal (`combat_play.go:145`).

## 1. How the original updates a unit (enumerated)

Per unit per frame, `0x52C490(unit, phase)`. The callee list was taken from the call graph and the body was decompiled.

| Phase | What it does (addr) | In Go |
|---|---|---|
| 0 | clear `+0x2E3/+0x2E5` interact target (cleared every frame), `0x49DA30`, hero `0x416680`, `0x518B90` after-climb idle stamp, auto-stand when `0x432B90` and action != 7 (`0x508B90`, `0x501190(1 or 7)`), BAT_TRK, task 15 push-weapon distance keep (`0x428B70`, `0x693170`) | missing (push stubbed) |
| 1 | `0x5174E0`, `0x454B20`; per-unit clip-end machine `0x7C7AB0`; `0x52DAA0` clip-end idle/locomotion; **EP regen** (every `RECOV_T` 10000 ms, `+RECOV_MP`), **HP regen** (every `RECOV_HP` ms, `max(1, defense x DEF_HP_R)`, gated by `+0x114 != -1`), stability regen (1000 ms), invincibility countdown `+0x1DD`, a place/timer at `+0x1DE` (short idx) that after `DAT_A3CC24` ms runs `0x4A95A0` (purpose [U]; looks like temporary-unit expiry) | stability regen done (`combat_play.go:735`), invincibility done, stand-up `StepDown` done; **HP regen, EP regen, `+0x1DE` timer missing** (`RecovHP/RecovMP/RecovT/DefHPR` are parsed in `resources/gameplay.go` but have no consumer) |
| 2 | `0x4655A0`, `0x4FA0F0`, **order executor `0x4BAF80`**, idle-clip blend rules (`0x6AD980`) | order queue done in `ai.OrderQueue`; executors partial (see §3) |
| 3 | **AI think `0x49D810`** (cadence, dispatcher `0x5467B0`) | done (`rules.ThinkDue`, `ai.Update`) |

Events: `0x75D540` is the event router (1 melee, 2/0x40/0x2000 arrows and siege, 0x10, 0x200 interact/energy, 0x400 down attack, 0x4000). Its three call sites into **`0x7C6240` are the unit-death/kill handler**, which no doc decodes beyond "death path" (FACTS line 333): see G1. `0x4F3DF0` and `0x450EA0` are map/trigger file loaders (string and atoi parsing), not combat; they are out of scope and need no Go counterpart here. `0x50DB80` is the action-start side effects (sound columns); done via `audio.PostActionSound`.

Action state machine `0x7C7AB0` (13058 instructions, about 60 switch cases): decoded only for the stand-up lock (i1 §1). The rest of its clip-end transitions (cases 0x1A-0x1D jumps, 0x2B-0x2D guard, 0x30-0x39, 0x3A-0x3C, 0x47-0x53 mounted and rush, 0x5B-0x66 siege/special) are not documented; the Go port uses its own `combatSim.updateUnit` with `clipDone` + `toIdle`. See G6.

## 2. Feature table

### 2.1 Damage, hits, reactions

| Feature | Original (addr, behaviour) | Go status | Effort | Impact |
|---|---|---|---|---|
| Melee damage chain | `0x509950`, `0x5104F0`, `0x510750` k1, `0x510E80` k2, `DEF_RAT` atoi = 0 | **done** `rules/damage.go:122`, `combat_play.go:472` | - | - |
| Ranged / siege damage, fall-off | `0x509E90`, `FALL_S/E`, `AMREXDEF`, `SIE_UDAM` | **done** `damage.go:151-180` (only the arrow kind is ever fed; siege/explosive never reached) | - | - |
| Hero enhancer terms in damage (enh[5], 7, 8, 9, 0x14, 0xB-0x10, 0x16) | `0x5104F0/0x510BF0/0x510750/0x510E80/0x509950` read the equipped-item bonus array | **stubbed**: `Fighter` has no enhancer fields; instant-kill draw consumed then ignored (`combat_play.go:500`); weapon value = base unit.res items only (`:179`) | M | high (rings and upgraded weapons do nothing) |
| Hero stats from level-ups | level-up adds ATT/SKI points (`0x522C40`) and `0x50D640` converts attributes to HP/EP/STR/DEF/DEX (`HP_PER` etc.) | **partial**: script host adds points, but `cunit.str/dex/def/maxHP` are read once from unit.res at construction (`combat_play.go:177`); HP/EP re-read only from the record on level-up in `progress_play.go:57` | M | high (leveling does not make Joan stronger) |
| Skill table k1 (learned skills) | `0x50D3D0`: player-global; none learned = 10/11 | **done** (10/11); learned skills missing | M | med |
| Combo level (chain key) and crit x2 | `0x509D40`, `0x438820`, ctl `+0x9D`, flag `+0x1B4` | **stubbed**: `Combo: 1`, crit never set (`combat_play.go:400`). Chain-key (action 0x1B) not bound | M | med |
| Leader leadership bonus | x(100+min(lead,100))/100 when attacker has a team leader | **stubbed**: `LeaderLeadership: -1` always (`combat_play.go:400`) | S once teams exist | med |
| Side modifiers F_ATTACK/F_DEFEND | `0x509950` step 7 | **done**; the `0xA58FA7 == 8` inversion missing | S | low |
| Hit window, range, cone, hostility | i4 §3, `0x5048B0` | **done** `resolveSwing` (`:768`); no `+0x1FD`/`+0x2E1`/`+0x2ED` event gates | S | low |
| Pierce by angle, block (0x2B/0x2D, +-70) | i4 §1 | **done**; re-trigger of 0x2D GUARD on block only plays the sound (`blockSound`, `:543`) | S | low |
| Hit reaction direction 0x23/0x26/0x27/0x28 | `0x75D540` step 2 | **done** (`react`, `:575`); victim turn-to-face-attacker (`0x50ABD0`) missing | S | med |
| Knock-down variants 0x40/0x41/0x42 | i4 §2 step 4: `random(1 + rows)`; then `+0x2DF <<= 1` | **partial**: always action 0x40 (`:431`); no attack-chance doubling (`rules.KnockdownAtkSeed` unused) | S | med |
| Knock-back impulse | step 5: (cos t F, sin t F, V) 100 ms on mass 60; x2 on 0x4E, x0.7 on 0x29 | **partial**: horizontal only, vertical dropped (`:454`), direction sign U (Q4.16) | M | low |
| Stability, stand-up lock, invincibility | `0x75D540`, `0x52C490`, `0x7C7AB0`, `0x501190` | **done** (`rules/combat.go`, `standup.go`) | - | - |
| Victim retaliation | step 1: victim target `+0x2D7` := attacker (unless in 0x1C/0x49/0x30/0x32/0x36/0x33/0x39/0x38); attacker target := victim if empty | **missing** (`SetTarget` never called from combat) | S | high (enemies ignore who hit them) |
| Attack-chance bump | `+0x2DF += 10` per melee hit with damage, `+= 5` per arrow hit, victim AI only (i4 §1) | **missing** | S | med |
| Down attack (0x22) | hero order 19 `0x4BC8A0`; event 0x400; `+0x1E1`, counter `DAT_A5BA62++` | **partial**: AI path + victim handling done; hero cannot start it; counter unused | S | med |
| Energy attack 0x1E-0x21 hit path | event 0x200 / windowed path unverified (Q4.18) | **partial**: windowed approximation (`resolveSwing:787`) | M (needs Ghidra) | high |
| Energy attack cost, hero start | `0x437910`, `EnergyAttackCost` | **partial**: cost fn done (`rules`), **hero never starts it** (`ActEnergyAttack` is bound but no consumer in `play.go`); AI path pays 0 for hero-hostile units (`ai_play.go:546`) | M | high |
| Rush attack (0x53), `ENERGY_PT`, `0x4BCDB0` | cost `epConsume x ENERGY_PT/100`, strict EP check | **partial**: `RushCost` done; AI rush order plays clip but not paid/checked; hero none | S | med |
| Jump attack (0x1D) | `0x4367C0` B-variant, weapon set `+0x213 == 1`, jump-state flag | **missing** (also hero jump itself is M7) | M | med |
| Hero heavy "B" EP cost | `ENERGY_PT` x `epConsume` | **partial**: flat `ENERGY_PT`, no `epConsume` ring scaling (`play.go:442`) | S | low |
| Hero ranged / bow mode | `ActRangeToggle` (aim `0xAC`), `0x497490` ammo, shoot | **missing**: only AI shoots (`cb.shoot` called from `ai_play.go:505`); ammo counter only decremented for hero shots that never occur | M | high |

### 2.2 Death, XP, progression, regen

| Feature | Original | Go status | Effort | Impact |
|---|---|---|---|---|
| Kill handler `0x7C6240` | on death: killer XP via `0x5229A0` using `EP_NOR/EP_CAP/EP_GEN` by victim tier (`0x527DD0`/`0x527E60`), scaled by 1/2^(victim level < killer level), x`CRITEXP` for crit kill, bonus from main char's down-attack counter; EP refill to killer (`+RECOV` constants by tier <3, 3, >=4, three globals); kill counters (`+0x35C..`, `+0x360`, `+0x364`); group-mates of both sides get a morale change via `0x4FE8C0`; leader kill counters; `RTS_OTHER` sound for tier > 3; summoner/summoned cascade (`+0x1F5/+0x1F9`, `0x64F320`); JOAN_OF_ARC main-char swap check; script death hook, `0x528300` | **missing**: Go `die()` only plays DIE and bumps a counter (`combat_play.go:564`) | L (after decode) | **high** |
| Kill XP and command points | `0x5229A0`: skipped for game type 2 and class 8; `+0x126 += xp`; main char: command points += xp, cap `MAX_COM`, not in RTS mode | **partial**: `AddExperience`, `CommandPoints.AddXP`, `wireProgress` done and hooked to script-awarded XP only; **combat never calls it** | S once G1 known | high |
| Team XP sharing `MEM_EXP`/`LD_EXP` 0.4 | in `0x5229A0` (propagate flag) | **missing** (`units_host.go:526` says "not modelled") | S | low |
| Level-up refill, sounds, pop-up | `0x522C40` | **done** (`progress_play.go`) | - | - |
| Command points: refill at mission start, 1:1 with XP, cap; never spent | `0x456960`, `0x5229A0` | **done** (`rules.CommandPoints`, `progress_play.go:41`); HUD consumer is M11 | - | - |
| HP regen / EP regen | `0x52C490` phase 1 (above) | **missing** | S | high (healing between fights, EP for heavy attacks) |
| Death cleanup / corpse | action 0x2A held; `+0x1DE` timer; item drop `+0x1C5` (treasure id), `0x4974F0` weapon drop | **missing**: dead actors stay forever; `DropItem` field is only script-settable (`builtins_units.go:814`) | M | med |
| Hero death | RTS exit, game-over flow | **partial**: RTS exit only (`play.go:348`); no defeat screen | S | high |
| Morale (`0x4FE8C0`, MORALE_DROP/BASE) | floor/drop rules; consumers in damage (morale term) and kill ripple | **partial**: `entities.SetMorale` and the damage term done; nothing ever changes morale; Gryphon ring inert so nothing to wire for it | S after G1 | med |
| Difficulty | `DAT_A57FC2` index: `_D` damage on hostile-to-hero attackers, `_A` attack chance, `_B` block chance | **stubbed**: tables loaded; **index fixed to Normal** (`combat_play.go:145`); the save carries `Difficulty` (`savegame.go:668`) but combat ignores it | S | high (Easy/Hard play identically) |
| Enhancer combine, requirement check, carried rules | `0x497E10`, `0x4A42F0`, `0x4A41C0` | **partial**: pure functions in `entities` (`CombineEnhancerBonuses`, `RequirementsMet`, `SelectCarriedEnhancers`), **no engine caller**; equip/inventory UI is M11 | L | high |
| Potions / HP-EP items | `0x4A42F0`; Red/Blue/All have handlers, Green/Yellow inert; hero keys `ActUseHPItem/ActUseEPItem` | **missing** (`PotionHasHandler` exists; no consumer; keys unbound in play) | M | high |
| Item pickup / ring effects on stats | `0x4A41C0` | **missing** | L | med |
| AI auto-heal / `is_in_danger` | `0x4FD980`, tier >= 3 equipment-driven auto-heal | **missing** | M | low |

### 2.3 AI

| Feature | Original | Go status | Effort | Impact |
|---|---|---|---|---|
| Think cadence, dispatch, 15 handler ids | `0x49D810`, `0x5467B0` | **done** (`ai/dispatch.go`, `rules/ai.go`); drawn-unit cap `maxMissionActors = 400` (`mission_preview.go:20`) | - | - |
| Task handlers per family | h3 §2 tables | **done as pure code** (`ai/melee.go`, `archer.go`, `siege.go`, `civil.go`, `push.go`); 20 TODO notes, main ones: type 2's own attack routine `0x538340`, type 5 chain `p3`, tasks 6/10/18/19 reuse engage, `0x5377B0` preamble, `0x543C10/0x5442D0/0x544690/0x5450B0/0x544E50` | M (needs Ghidra) | med |
| Order executors (22 ids) | `0x4BBF20..0x4C2680` | **partial**: handled in `ai_play.go:497-589`: SHOOT 2, COMBO 1, DOWN 19, ENERGY 20, RUSH 21, BLOCK 4, MOVE_TO_TARGET 7, MOVE_TO_REL 8, APPROACH_ENEMY 12, APPROACH_ITEM 13, IDLE 11, TURN 10 (instant snap). **Missing (popped as no-op):** JUMP 3, MOVE 5, **SHIFT 6**, MOVE_ON_TRACK 9, APPROACH_PLACE 14, FOLLOW_FORMATION 15, FOLLOW_UNIT 16, GATE_OPEN 17, RECRUIT 18, SPECIAL_MOVEMENT 22 | M | **high** |
| COMBO_ATTACK chain steps | `p3` remaining-step counter re-issued per finished clip by `0x4BBF20` | **missing**: one clip per order | S | med |
| SHIFT / strafe / step-back | `0x4BF780`: actions 0x0E/0x0F/0x10/0x15 | **missing executor** (`rules.ShiftAction` unused) | S | high |
| BLOCK order | `0x4BF240`: guard 0x2B, wait, then per-type attack routine | **partial**: guard held to deadline, no follow-up attack call | S | med |
| TURN with deadline | `0x49CEF0` rotates toward target | **stubbed**: adds angle once (`ai_play.go:583`) | S | med |
| Leader / team / formation / recruit | `0x4216D0`, team propagation in `0x4BAC60`, FOLLOW_FORMATION `0x4BE770`, RECRUIT `0x4C09A0` | **stubbed**: `Leader=0`, `TeamMembers=nil`, `TaskPara=0` (`ai_play.go:232-235`) | L | **high** (squads, generals with troops) |
| Places, DEFEND_PLACE, APPROACH_PLACE, ATTACK_PLACE | `.PLA` bounds, `0x4BDF90` | **missing**: `PlaceReached` false | M | high |
| Task source (UNI Task/Range, script `set_unit_task`) | i8 initial task order | **partial**: tasks only from script; `EndTask` sets SPECIAL | M | med |
| Target policies (NEAREST, WEAKEST, NEAREST_HIGH_PRIORITY, NEAREST_ARCHER, class/ranking priority) | `0x54B480`, `+0x16B` | **partial**: `Search` always picks nearest enemy; behaviour string stored but ignored (`ai_play.go:251-277`); no 96 % target stickiness, no LOS (`TerrainBlocked` false), no `"S"`, `"L"`, `"P"`, `"F"`, `"O"`, `"EGC"`, `"EK"`, place or angle filters, no candidate cap | M | high |
| Hostile-projectile defence (`NearestHostileProjectile`) | winding-up and arrow-aimed defensive block | **stubbed** (0) | S | med |
| Winding-up detection `0x651430` | enemy action 0x1C/0x1E-0x21/0x53 within +-90 | **partial** via `EnemyAttackingMe` | S | med |
| Defence chance `0x512070`, `DAT_A3CC90` | difficulty block % | **stubbed** to fixed `DefChance` | S | med |
| Citizens / flee | `0x533810`, flee 80 %/20 %, wander | **partial**: handler done, operand order of flee `atan` unresolved (Q4.17); cart/camp horse/pig done as code; engine hooks (`SPECIAL_MOVEMENT`) no executor | S | med |
| Mounted AI (HUMAN_HORSE, 5 mount types with no AI) | `+0x299` script fallback; mounted combat `0x430190`, 0x4E H_DROP, lance 0x49 | **missing** | L | high (cavalry charge) |
| Siege crews and engines | M/F slots, `0x535020` push, cannon/autobow/ram/trebuchet, `EngineItemClass` | **stubbed**: all 12 slot/engine methods return zero (`ai_play.go:344-394`); no explosive/stone/cannon projectiles (only `ARW` loaded, `combat_play.go:144`) | L | high in siege missions |
| Summons / special attacks / special movement | `+0x1F5/+0x1F9` summon links, order 22 `0x4C2680` (0x16 rear), MARTINGOUGH scripted boss rush | **missing** | M | med |
| Cut-scene gating | `+0x2E` flag, CART skip | **stubbed**: `CanProcessInCutScene` false | S | low |
| Gate/structure targeting (`"EGC"`, `"EK"`, class 8 `"EC"`) | EX archers, rams | **missing** | M | med |

## 3. Gap ranking by "fight feels like the original"

1. **Kill consequences** (`0x7C6240` decoded and ported): XP, EP refill, morale ripple, counters, drops.
2. **Retaliation, target selection and strafing**: victim targets attacker, `+0x2DF` bumps, SHIFT/TURN/FOLLOW_UNIT/APPROACH_PLACE executors, WEAKEST/priority policies, target stickiness.
3. **Teams and places**: leader, members, formation, group tasks. Without them generals and squads stand alone.
4. **Difficulty index** plumbed to the combat sim.
5. **Hero action set**: energy attack, rush, jump attack, down attack, bow mode, potions.
6. **Regen**: HP and EP timers.
7. **Hero stats and enhancers live**: level-up stats, equipment bonuses, rings.
8. **Mounted and siege combat.**

## 4. Implementation plan (tranches)

Each tranche ends with `go test ./...` plus a scripted skirmish check (`-play` on a shipped mission, `Describe()` counters).

### T1: no Ghidra needed, about 1 week. Makes fights react and scale.
- Plumb difficulty (profile/save `Difficulty` to `combatSim.diffD/AIDifficul/DefChance`). S.
- HP and EP regen timers in `combatSim.updateUnit` (constants already parsed). S.
- Victim retaliation target and attacker target fill; `+0x2DF` bumps (+10 melee, +5 arrow, `<<1` on knock-down); knock-down variants 0x41/0x42; victim turn-to-face-attacker. S-M.
- SHIFT executor (0x0E/0x0F/0x10/0x15 clips, deadline, `rules.ShiftAction`), TURN with deadline, COMBO_ATTACK `p3` chain re-issue, BLOCK then attack hand-off. M.
- Target policies in `aiRuntime.Search` (behaviour string honoured; stickiness 96 %, candidate cap, LOS stub through nav). M.
- Hero level-up stats mirrored into `cunit` (recompute from record). S.

### T2: needs G1/G2 answered, about 1-2 weeks. Kills pay out.
- Port `0x7C6240`: kill XP, EP refill, counters, group morale ripple, summoner cascade, JOAN swap check, `RTS_OTHER` sound; drop treasure item (`+0x1C5`); corpse expiry (`+0x1DE` timer). L.
- Hero defeat flow (game-over message, `call_gameover_msg` path). S.
- Team XP sharing (`MEM_EXP/LD_EXP`). S.

### T3: teams, places and the executors that need them, about 2 weeks.
- Real `Leader`, `TeamMembers`, `TaskPara` from the unit record (`+0x31` group, `+0x2A5` task, params); FOLLOW_FORMATION, FOLLOW_UNIT, APPROACH_PLACE executors; place bounds search (`"P"` second letter). Needs G3 (formation slot offsets, `0x4BE770`). L.
- Wire the leader bonus (`LeaderLeadership`) once the leader exists. S.
- Raise or remove the 400-actor cap for AI-only units (they do not need clips). M.

### T4: hero action set, about 2 weeks. Needs G4/G5.
- Energy attack (start, cost, event 0x200 hit path), rush, down attack, jump attack, combo-key chain with real combo level and crit flag. M-L.
- Bow mode: aim, shoot, ammo, quiver HUD already present. M.
- HP/EP item use keys (`ActUseHPItem/ActUseEPItem`), potion handlers Red/Blue/All, `0x4A42F0`. M.
- Enhancer/equipment pipeline: equipped items to `CombineEnhancerBonuses`, then into `Fighter` (enh[5], 7, 8, 9, 0xA, 0xB-0x10, 0x14, 0x15, 0x16), `epConsume`. L.

### T5: mounted and siege, about 3 weeks. Needs G6/G7.
- Mounted: `0x430190` mode, H_DROP, lance two-event swing, mounted knock-back x2/x3, mount bump actions 0x4F-0x52. L.
- Siege: crew slots, push, cannon/autobow/ram/trebuchet executors, explosive and stone projectiles (`EXPL/STM/STC/CAN`), siege damage kinds 0x40/0x2000 into `RangedDamage`, structure/gate targets. L.
- Special movement (order 22), summons, boss scripted branches. M.

## 5. Ghidra questions to answer first

Ordered by tranche dependency. Each can be given to the `ghidra-decompiler` agent with a report path.

| # | Question | Needed for | Starting points |
|---|---|---|---|
| G1 | Decode the kill handler `0x7C6240` completely: XP formula (`0x527DD0`, `0x527E60`, the level-ratio `1/2^d` term, `DAT_A3CC...` constants, `EP_NOR/EP_CAP/EP_GEN` mapping, `CRITEXP`, the `DAT_A5BA62 / DAT_A3CCCC` kill-streak bonus), EP refill constants for tier <3 / 3 / >=4 (`DAT_A3CC60/48/50`), kill counters at record `+0x35C..+0x364`, morale delta (arguments of `0x4FE8C0`) for same-group units, summoner cascade, drops, script/event hooks, what `0x4FE510(0)` does to action state (who writes action 0x2A and when). | T2 | `dq.py f 0x7C6240` lines 330-603; callers `0x75D540` x3, `0x455xxx` |
| G2 | Corpse lifetime: the short-index `+0x1DE` timer in `0x52C490` phase 1 (`DAT_A3CC24`, `0x4A95A0`) and what removes a dead unit from the world; does the death clip freeze and does the item drop (`+0x1C5/+0x1C7`) spawn at death or at removal? | T2 | `0x52C490`, `0x4A95A0`, `0x4974F0` |
| G3 | Team and formation mechanics: leader record `+0x33` team list, `0x4BE770` FOLLOW_FORMATION slot geometry, `0x4C09A0` RECRUIT, task param storage for `get_curr_task_para` (`0x652190`), how the `.UNI` `Group/Task/Range` becomes the initial task order, `0x5377B0` preamble. | T3 | h3 §2.9, g5 §E |
| G4 | Hero action set: event `0x200` energy-attack damage path and window (Q4.18), `0x437910` start gating, `0x4367C0` jump-attack condition, `0x4BC8A0` down-attack order, ranged aim/shoot controller (`0xAC` mode, `0x497490`), `0x438820` chain key and the crit flag `+0x1B4` writer. | T4 | i4 §6, FACTS 0x437910 |
| G5 | Enhancer and item pipeline: the equipment object layout (`+0x1C1`), the `enh[]` array index meanings 0..0x16 and where it is rebuilt (`0x497E10` caller set), `0x4A42F0` requirement flow, potion handlers (Red/Blue/All), `0x4A41C0` item value with level, the keys F3/F4 handler. Also `0x4FD980` (`is_in_danger`) and the tier >= 3 AI auto-heal. | T4 | g5 §Q2.19, S06 §3.1 |
| G6 | Action clip-end state machine `0x7C7AB0`: transitions for 0x1A-0x1D, 0x2B-0x2D, 0x30-0x39, 0x3A-0x3C, 0x47-0x53 and 0x5B-0x66 (the siege/special family): which end in idle, which chain. Plus mounted combat `0x43CA90`, `0x430190` and 0x4E H_DROP knock-back x2/x3. | T5 | `dq.py f 0x7C7AB0` switch cases |
| G7 | Siege: open handler bodies `0x543C10`, `0x5442D0`, `0x544690`, `0x5450B0`, `0x544E50`, crew slot geometry and `DAT_A3CC28` (reach), explosive and stone projectile hit/blast radius in event 0x2000/0x40, `AUTOBOW` aim tolerance. | T5 | h3 §2.8, §8.10 |
| G8 | Small constants: `0x512070` body and `DAT_A3CC90`, `0x511E70`/`0x511F80` (confirm), TURN and IDLE order timeouts, `0x538340` (type 2 attack routine), type 5 chain `p3`, citizen flee `atan` operand order (Q4.17), the `DAT_A57FC2` difficulty setter (where Easy/Normal/Hard/Very hard is stored per profile). | T1/T3 | h3 §8, FACTS |
| G9 | Runtime capture (not static): knock-back direction sign (Q4.16), RT4.1 damage table, RT4.3 AI trace. | tuning | doc 10 line 91 |

## 6. Doc inconsistencies found

- `docs/subsystems/S09-combat-ai.md` §5 still says "Not yet wired: `internal/engine` does not call `ai.Update`". It is wired (`ai_play.go:425`).
- doc 08 §M9 lists as deliverables "XP and command points ... difficulty factors, enhancer combine rules", and its Status line reads as if M9 were complete. Difficulty is fixed to Normal, kill XP is never awarded by combat, and the enhancer rules have no engine caller. M9 status should read "partial" until T1 and T2 land.
- Items marked "likely" or "[U]" above (the `+0x1DE` timer purpose, the EP-refill-per-tier reading of `0x7C6240`) come from a skim of the decompile, not a full decode; G1 and G2 exist to settle them.
- `FACTS.md` calls `0x7C6240` only the "death path"; it is the whole kill/XP handler (G1).
