# H3 - AI type families, think-interval keys, knock-down stand-up, ENERGY_PT, Gryphon ring, unit-record leftovers

Source: Ghidra headless decompile of `joan.exe` (image base 0x400000), project `gproj3`, plus the shipped data
(`unit/unit.res`, `script/unit/unitAI.res`, `item/item.res`, `Resource/STD.SET`) read read-only through `joa-tools`.
Every constant below was read from the decompile or from `m:` hex dumps (string literals and float constants resolved).
Helper naming used in this file (script built-ins called natively by the AI, from `0x649920`):
`search(unit,filter,range)` = `0x6517C0`; `set_mode` `0x6515D0` (strings `ACTIVE`/`ATTACK`/`IDLE`); `set_behav` `0x651690`;
`task_para(unit,n)` `0x652190`; `range(unit,kind)` `0x65B280` (table in g5 section D); `ORDER(unit,id,prio,teamFlag,p1,p2,p3,p4,timeoutMs)` `0x661340`;
`rotation(unit,target)` `0x652EE0`; `dist` `0x653150`; `leader` `0x6569F0`; `rand(n)` `0x590540` (0..n-1).
Search filter letters (`0x503680`): `"E"` enemy unit, `"T"` current target (`unit+0x2D9`), `"L"` own leader, `"EGC"` enemy structures that are closed gates with HP,
`"EK"` enemy structure objects (anything except object class 0x12), `"S"`/`"EC"` siege-engine variants (see siege section). Data strings: `0x9CFC2C="E"`, `0x9D626C="T"`,
`0x9D7DC8="L"`, `0x9D006C="M"`, `0x9D0068="F"`, `0x9D7E00="EGC"`, `0x9D7DFC="EK"`, `0x9D7E34="S"`, `0x9D7E30="EC"`; modes `0x9CF478="IDLE"`, `0x9CF538="CAMP"`.
Combo strings: `0x9D7DD4="A"`, `0x9D7DD0="AA"`, `0x9CFC70="AAA"`, `0x9D7DE4="AAAA"`, `0x9D7DDC="AAAB"`, `0x9CFC30="B"`.
`combo(str)` = `0x6511F0(str,1,...)` = combo id looked up from the string, passed as `p1` of `COMBO_ATTACK` (order 1).

---------------------------------------------------------------------------
## 0. IMPORTANT CORRECTION to g5/S09: the AI type id is NOT the `unitAI.res` row number

ANSWER: g5's "AI type = `unit+0x26`, 1..18" is wrong. The dispatcher `0x5467B0` is a `__thiscall` on the **unitAI table record**
(`0x484540(idx) = table[+4] + (idx-1)*0x28`), and it switches on **`record+0x26`**, a type id computed at load time by
`0x546520(name)` (string compare, case-insensitive `0x7C07B0`) from the unitAI.res entry name. `0x49D810` calls
`0x484540(unitType.+0x125)` and passes that record. So the 18 unitAI.res rows map onto 15 native handlers (several rows share a handler);
rows are NOT "types 16/17/18 = non-native".
CONFIDENCE: confirmed (0x5462B0 loader, 0x546520 mapping, 0x484540, 0x5467B0, 0x49D810).

Mapping (`0x546520`), AI handler id -> unitAI.res rows / `ScriptFile` names -> units in shipped `unit.res` (117 types):

| AI id | name (rows of unitAI.res, in file order) | handler `0x5467B0` | attack routine (`0x546970`) | behaviour string | shipped unit types using it |
|---|---|---|---|---|---|
| 1 | HUMAN_LIGHT_INFANTRY (row 4) | `0x531F90` | `0x535C20` | NEAREST | 7 (INFANTRY class, MACEMAN) |
| 2 | HUMAN_LIGHT_GENERAL (row 1) | `0x5322C0` | `0x538340` | NEAREST | 8 (light/mace captains) |
| 3 | SPECIAL_GENERAL (row 12) | `0x532520` | `0x53ABD0` | NEAREST | **28** (all GENERAL-rank light and heavy generals incl. Joan's allies/heroes) |
| 4 | HUMAN_HEAVY_INFANTRY (row 9) | `0x532780` | `0x53CB10` | NEAREST | 7 |
| 5 | HUMAN_HEAVY_GENERAL (row 5) | `0x532A00` | `0x53F670` | NEAREST | 9 (heavy/pole captains) |
| 6 | HUMAN_ARCHER (row 3) **and** HUMAN_ARCHER_EX (row 16) | `0x532C60` | `0x541270(u,mode,target)` | WEAKEST | 8 |
| 7 | ARCHER_GEN (row 8) **and** ARCHER_EX_GEN (row 14) | `0x532EF0` | `0x5432A0(u,mode,target)` | WEAKEST | 8 (archer/crossbow captains) |
| 8 | HUMAN_CANNON (row 6) | `0x533170` | `0x544C40(u,mode,target)` | WEAKEST | 5 (cannon, fauconneau, crossbow engines, ...) |
| 9 | AUTOBOW (row 14) | `0x533370` | `0x544E00(u,mode,target)` | WEAKEST (+ `NEAREST_ARCHER`) | 2 |
| 10 | BATTERRAM (row 17) | `0x533440` | `0x545380` | WEAKEST | 1 |
| 11 | CAMP_HORSE (row 10) | `0x5335E0` | (returns 1) | NEAREST | 1 |
| 12 | CART (row 18) | `0x5336E0` | (returns 1) | NEAREST | 3 |
| 13 | CITIZEN (row 11) | `0x533810` | (returns 1) | NEAREST | **19** |
| 14 | HUMAN_TREBUCHET (row 13) | `0x533920` | `0x545D00(u,mode,target)` | WEAKEST | 1 |
| 15 | PIG (row 2) | `0x533B10` | (returns 1) | NEAREST | 3 |
| 0 (default, returns 0) | HUMAN_HORSE (row 7, 23-byte stub entry) | - | - | - | 1 (`HUMAN_HORSE1`) -> falls to script-object fallback `unit+0x299` (= unitAI record `+0x22`, freed by `0x546200`) |

`ScriptFile : NONE` (5 horse/mount types) gives `type+0x125 = 0`: no AI dispatch at all (0x49D810 skips it).
`0x5467B0` returns 0 only for id 0, so the "fallback to unit+0x299 script object" applies to HUMAN_HORSE units only.

GO SPEC (data):
```
aiIDByName = { "human_light_infantry":1, "human_light_general":2, "special_general":3, "human_heavy_infantry":4,
  "human_heavy_general":5, "human_archer":6, "human_archer_ex":6, "archer_gen":7, "archer_ex_gen":7, "human_cannon":8,
  "autobow":9, "batterram":10, "camp_horse":11, "cart":12, "citizen":13, "human_trebuchet":14, "pig":15 }   // anything else -> 0
// type.aiRow = 1-based index of the unitAI.res entry whose name (case-insens.) equals ScriptFile with the ".ext" stripped; 0 if ScriptFile == "NONE" or no '.'.
// dispatch id = aiIDByName[lower(unitAI[aiRow].name)]
```

---------------------------------------------------------------------------
## 1. Q4.12 - think-interval keys (unit-type loader `0x525080`, called from `0x524E30`; type record = 0x203 bytes)

ANSWER: in `unit/unit.res` entries: **`ScriptFile : <name>.scr`** -> type `+0x125` (AI row, see section 0; value `NONE` (`0x9D4350`) or a name without '.' -> 0)
and the immediately following **`ScriptDuration : <ms>`** -> type `+0x121` (atoi `0x7B15CB`, stored as int, ms on the game clock `0xA500BA`).
CONFIDENCE: confirmed (key order in the loader: `... TriggerType ... ScriptFile, ScriptDuration, Ranking, Title, KingdomId, RaceId ...`; the loader reads
values positionally, the key names match the shipped files).
Other loader keys decoded on the way (type record offsets): `UnitClass` -> `+2` (class id: CITIZEN 0, LIGHT_INFANTRY 1, HEAVY_INFANTRY 2, POLEMAN 3, MACEMAN 4, ARCHER 5,
CROSSBOW_MAN 6, CAVALRY 7, SIEGE_WEAPON 8, CART 9, anything else (e.g. ALL) 1) - **names behind class 5/6/8 = ARCHER / CROSSBOW_MAN / SIEGE_WEAPON**;
`Ranking` -> `+0x149` (KING 5, GENERAL 4, CAPTAIN 3, ARCHER 1, INFANTRY 0, CAVALRY 2, other 0; the `0x511E70` attack-chance reseed uses it: 4/5 -> 90);
`BodyShape` -> `+0x118` (NORMAL 0, SPECIAL 0xE (+flag 0x200), HORSE 2, ELEPHANT 3, CANNON 4, FAUCONNEAU 5, CROSSBOW 6, ANIMAL 7, SEIGE_TOWER 8, BOMBARD 9,
TREBUCHET 10, BATTERING_RAM 0xB, AUTOBOW 0xC, else 0xD); `RaceId` -> `+0x14D`; `Name`-like string -> `+4`; `Code`, models etc.

Shipped values (117 types): `ScriptDuration` 250 ms for the 26 `special_general` generals using 250 (2 more use 500); citizens 500 / 1000 (12) / 8000 (5);
pig 1000; every other AI type 500.
Effective period: think when `NextThink(+0x29D) + interval < clock` (strict) then `NextThink = clock`, i.e. interval + at least one tick.
GO SPEC: `UnitTypeDef.AIRow int; ThinkIntervalMs int` parsed from `ScriptFile`/`ScriptDuration` as above (g5 section A cadence unchanged).

---------------------------------------------------------------------------
## 2. Q4.11 - per-type handlers (preamble common to all, then task switch)

Common (types 1-7 and 8-15 each): attack behaviour string set natively (`set_behav`, table above); dead unit (`0x42D0E0`) -> return 1;
types 1-7 additionally: task = `curr_task` (`0x6520D0`); if the unit is in a hit/knock/die action (`0x6512D0`): if task==7(IDLE) && `0x652190(u,1)==0` (no
param) it ends the task (`0x652370`) and, if the leader (`0x6569F0`) is also on task 7, ends that one too; return 1.
`FLEE` (task 5): **no native code in any type**. Types 1-7: task 5 -> `return 1` (no-op) (type 2 likewise). Types 8-15 never switch on task 5 (default -> 1).
Tasks 3 (RECRUIT_TROOP), 4 (HELP_TROOP): no-op in type 1, 4, 6, 7; in types 3, 5 they run the same engage handler as task 0 (see below); in type 2 per g5.
Task 7 IDLE: no-op in 1-7. Shared handlers in every family: RETREAT(11) `0x545D50`, RTS_MOVE_TO(12) `0x545EA0`, APPROACH_PLACE(14) `0x546050`.
CONFIDENCE: confirmed for the switch tables (decompiled), confirmed for rules below unless marked.

### 2.1 Task tables (handler addresses) - confirmed

| task | type 3 `0x532520` | type 4 `0x532780` | type 5 `0x532A00` | type 6 `0x532C60` | type 7 `0x532EF0` |
|---|---|---|---|---|---|
| 0 SPECIAL | `0x538C90` | `0x53B610` | `0x53D3B0` | `0x540070` | `0x541600` |
| 1 ATTACK_PLACE | `0x539A40` | `0x53B610` | `0x53DB10` | `0x540070` | `0x5420A0` |
| 3,4 | `0x538C90` | 1 | `0x53D3B0` | 1 | 1 |
| 5 FLEE, 7 IDLE | 1 | 1 | 1 | 1 | 1 |
| 6 DEFEND_PLACE | `0x53A060` | `0x53BEB0` | `0x53E240` | `0x540640` | `0x541B10` |
| 8 | 1 | `0x53B610` (default) | 1 | `0x540C10` | `0x5425D0` |
| 9 SCOUT, 18 DEFEND_UNIT | 1 (9) / `0x5392D0` (18) | `0x53B610` | 1 (9) / `0x53E9D0` (18) | `0x540070` | `0x541600` |
| 10 FOLLOW_UNIT | `0x5392D0` | leader(`0x4216D0`)? `0x53B610` : `0x53E9D0` | `0x53E9D0` | leader? `0x540070` : `0x542820` | `0x542820` |
| 11 RETREAT / 12 RTS_MOVE / 14 APPROACH_PLACE | shared | shared | shared | shared | shared |
| 13 RTS_ATTACK_UNIT | `0x53A6D0` | `0x53C700` | `0x53F260` | `0x540E80` | `0x542E60` |
| 17 RTS_ATTACK_ITEM | `0x53A9D0` | `0x53C960` | `0x53F4C0` | `0x5410B0` | `0x543090` |
| 19 internal | `0x53B1B0` | `0x53CDA0` | `0x53FA60` | `0x541300` | `0x543330` |
| other (2, 15, 16, 20+) | 1 | `0x53B610` | 1 | `0x540070` | `0x541600` |
Behaviour strings: types 3/4/5 `NEAREST`; types 6/7 `WEAKEST`. (Type 1: g5; tasks 0/1/9/18 -> `0x534090`.)

### 2.2 Type 1 template (g5/S09, for diffing)
engage radii: enemy "E" at 150 -> ATTACK else ACTIVE + enemy at 200 and `rand(50)==0` -> ATTACK; not attacking: circle roll `rand(10)` (0 approach 60/60 30000 ms, 1-4 TURN+SHIFT 1, 5-8 TURN+SHIFT 2, 9 TURN+SHIFT 3, TURN prio 1, SHIFT prio 1 1500 ms);
attack routine: `rand(100) < atk_chance()`; reseed `+0x2DF=0x511E70`; `rand(3)`: 0 -> combo "A", 1-2... see g5 (type 1 = `rand(3)`: 0 "A", 1 "AA", 2 none; each followed with 90 % by `SHIFT 3`).

### 2.3 Type 3 SPECIAL_GENERAL (28 shipped types, think 250 ms): engage `0x538C90` (tasks 0/3/4), `0x539A40` (task 1) - confirmed
```
engage(u):                       // no leader/FOLLOW_FORMATION preamble in 0x538C90; no circling roll
  t = search("T"); e = search("E",150)
  if e==0: set_mode(ACTIVE); e = search("E",200); if e!=0 && rand(50)==0: set_mode(ATTACK)
  else set_mode(ATTACK)
  if is_attack():
      if e==0: return 1
      if enemyAttackingMe(e) && u.action not in {0x1E,0x1F,0x20,0x21}:       // 0x651430: enemy action in {0x1C,0x1E,0x1F,0x20,0x21,0x53} AND 0x505960 relative angle in (-90,+90)
          if rand(200) > atkChance():                    // atkChance = 0x511F80 = ftol(u.+0x2DF * difficultyMul[DAT_A57FC2]) ; difficultyMul at 0xA39184/A3919C/A391A8/A39190 (runtime globals, from gameplay config)
              if rand(100) <= defChance():               // 0x512070 = ftol(difficultyMulDef * ...) ; default branch uses DAT_A3CC90
                  ORDER(TURN(10) prio 3 -> rotation(u,e)); ORDER(BLOCK(4) prio 2, p1=e, timeout 1000); return 1
          else: u.+0x2DF = 200                           // force next attack
      ORDER(TURN prio 3 toward e); return attackSG(u)                      // 0x53ABD0 below
  if is_idle():
      e = (task_para(1)==0) ? search("E", range(1)) : search("E", range(1)/2)      // 0x538C90; 0x539A40 uses plain range(1)
      if e>0: ORDER(APPROACH_ENEMY(12) prio 1 team 0, e, 60, 60, 0, 30000); return 1
      p = nearestHostileProjectile(range(2))   // 0x467C30("E",range2): iterates the projectile list, hostile owner, only those aimed at my current target; returns shooter recno  [strong-inference]
      if p && !inAttackAction(0x510F80: actions {8,0x19,0x1C-0x22,0x46,0x49,0x53}) && rand(100) <= defChance():
           ORDER(TURN prio 1 toward p); ORDER(BLOCK prio 1, timeout 2000)
      if task_para(1)==0 (0x538C90) / always (0x539A40):
           set_behav("NEAREST_HIGH_PRIORITY"); e = search("E", range(2)); if e>0: ORDER(APPROACH_ENEMY prio 1 team 1, e,60,60,0,30000); return
           if t!=0 [0x538C90: also dist(u,t)<=range(3)]: ORDER(APPROACH_ENEMY prio 1 team 1, t, ...)
           0x539A40 only: set_mode(IDLE); ORDER(APPROACH_PLACE(14) prio 0 team 1, task_para(1), timeout 30000)
```
Special generals NEVER circle/strafe while approaching (the random(10) block is absent) and block incoming melee/arrows.
`attackSG` (`0x53ABD0`), the combo repertoire - confirmed:
```
if inAttackAction(u) return 0
r = rand(100); canDown = 0x652AA0(u) [= 0x500D40(0x22): current weapon has a DOWNATK action]; downedEnemyNear = canDown && 0x652820(u)
   // 0x652820: any other unit (list 0x417AD0) in action 0x40/0x41/0x42, hostile (0x5094D0) to me, with 0x505960 angle in [-90,90] and squared distance <= 3600 (=60^2; consts 0x9CFC0C=-90.0, 0x9CFBA8=90.0, 0x9CFC28=3600.0)
if r<60 && canDown && downedEnemyNear: ORDER(DOWN_ATTACK(19) prio 2, timeout 1500); return 1
if r<60 && DAT_A58FA7==7 [global, scenario/level index, unresolved] && type.name == "MARTINGOUGH" && canRush(0x652B00): ORDER(RUSH(21) prio 2, 5000)   // scripted boss special; canRush = hostile-to-hero shortcut OR has RUSH action && (0x416ED0 || 0x50D320(0xC))
if r < atkChance():
    heroHostile = hero alive && u != hero && 0x5094D0 (u is hostile to the hero) && (u.+0x114 == 0 || u.+0x114 == -2)
    roll = r; prio = 2
    if u.+0x2DF < (heroHostile ? 100 : 120): roll = rand(24)
    else: mul = heroHostile ? 1.3 : 1.0; if rand(200) <= atkChance()*mul: roll = 21; prio = 3   (else roll stays r)
    u.+0x2DF = reseed(0x511E70)            // 90 if type.+0x149 in {4,5}; 30 if class 5/6; else 50
    roll 0-4 "A"; 5-8 "AA"; 9-12 "AAA"; 13-16 "B"; 17-18 "AAAA"; 19-20 "AAAB";
    roll 21: canEnergyAttack(0x652C10: EP>=cost, HP > 3*costHP(0x523320)...) ? ORDER(ENERGY_ATTACK(20) prio, 5000) : combo "B"
    roll 22-23: canRush ? ORDER(RUSH_ATTACK(21) prio, 5000) : combo "A"
    (combos: ORDER(COMBO_ATTACK(1) prio, p1=combo(str)); roll >=24 does nothing)
return 1
```
Tasks 6 `0x53A060`, 10/18 `0x5392D0`, 13 `0x53A6D0`, 17 `0x53A9D0`, 19 `0x53B1B0`: same bodies as type 1's `0x534880/0x5377B0/0x535870/0x535A20/0x535E30` with (a) the circling block removed, (b) the defensive BLOCK logic above in attack mode (prio 3/4 for RTS handlers), (c) `attackSG` instead of `0x535C20`.

### 2.4 Type 5 HUMAN_HEAVY_GENERAL (9 types) - confirmed (`0x53D3B0`, `0x53F670`)
engage `0x53D3B0`: radii **100** (-> ATTACK) then **150** (`rand(50)==0` -> ATTACK) (type 1/3: 150/200). In attack mode with an enemy: TURN prio 3 then `attackHG`. If `enemyAttackingMe(e)`: `rand(100) <= defChance()` -> TURN prio **4**, BLOCK prio **4** (p1=e, 1000 ms), return (no `atk_chance` gate, no `+0x2DF=200`).
Idle: keeps the type-1 circling roll `rand(10)` (0 approach 60/60/30000; 1-4 SHIFT1; 5-8 SHIFT2; 9 SHIFT3; only when the nearest enemy within `range(1)/2` is not class 5/6), then approach by `range(1)`/`range(2)` searches, then target `t` if `dist(u,t) <= range(3)`.
`attackHG` `0x53F670`:
```
r=rand(100); if r<60 && canDown && downedEnemyNear: ORDER(DOWN_ATTACK prio 2, 1000 ms); return 1     // 1000, not 1500
if r < atkChance():                                     // same single draw r
    +0x2DF = reseed; k = rand(14)
    k<3:  "A"; k<5: "AA"; k<6: "AAA"; k<13: "B"            // each: ORDER(COMBO_ATTACK prio 2, combo) then 90%: ORDER(SHIFT 6, prio 1, dir 3, 1000 ms)
    k==13 && canEnergyAttack(0x652C10): ORDER(ENERGY_ATTACK prio 2, 1000)
else if r >= 90: ORDER(SHIFT prio 2, dir rand(3)+1, 1000 ms)
```
(all timeouts 1000 here; types 1/3/4 use 1500.)

### 2.5 Type 4 HUMAN_HEAVY_INFANTRY (7 types) - confirmed (`0x53B610`, `0x53CB10`)
Type-1 engage skeleton (leader preamble: leader present and no "L" within 1000 -> FOLLOW_FORMATION(15) prio 2 team 1 10000 ms + clear target; no target -> FOLLOW_FORMATION prio -2) with radii **100 / 150** (type 1: 150 / 200), circling roll kept (`rand(10)`), and in attack mode:
`enemyAttackingMe(e)` -> `rand(100) <= defChance()` -> TURN prio 4 + BLOCK prio 4 (1000 ms); else TURN prio 3 + `attackHI`.
`attackHI` `0x53CB10`: `if rand(100) < atkChance(): +0x2DF=reseed; k=rand(5): 0 "A"; 1-2 "AA"; 3-4 "B"` (each COMBO prio 2 + 90 %: SHIFT 3 prio 1 1500 ms); else if `r>=90`: SHIFT prio 2 dir `rand(3)+1` 1500 ms.

### 2.6 Type 6 ARCHER / ARCHER_EX and type 7 ARCHER_GEN / ARCHER_EX_GEN (WEAKEST) - confirmed structure (`0x540070`/`0x541600`)
```
engage(u):  (WEAKEST)
  t = search("T")
  if leader exists: if search("L",1000)==0: ORDER(FOLLOW_FORMATION prio 2 team 1, 10000); set_target(0); return
                    if t==0: ORDER(FOLLOW_FORMATION prio -2 team 1, 10000)
  e  = search("E", range(2))          // sight, kind 2
  nr = search("E", range(1))          // close, kind 1  (class ARCHER range 250)
  if unit type name != "ENGLISH_EX_ARCHER" (type 7: "ENGLISH_EX_ARCHER_CAPTAIN"):   // these two never shoot gates/structures
       s = search2("EGC", range(2)); if s==0: s = search2("EK", range(2))              // enemy closed gate / enemy structure
  if nr == 0:
      if e || s: set_mode(ATTACK); if !e && !s: set_mode(ACTIVE)
      if is_attack():
          if e: if !terrainBlocked(e) [0x5130A0 ray test vs height map, true = blocked]: ORDER(TURN prio 3); shoot(u, mode 1, e); return
                else set_mode(ACTIVE)
          if s: ORDER(TURN prio 3 toward s); shoot(u, mode 2, s); return
      if is_idle(): if task_para(1)==0: e2 = search("E", range(2)); if e2>0: ORDER(APPROACH_ENEMY prio 1 team 0, e2, range(2)-400, 400, 0, 30000); return
                                       if t && dist(u,t) <= range(3): ORDER(APPROACH_ENEMY prio 1 team 1, t, range(2)-400, 400, 0, 30000); return
                    set_mode(IDLE)
  else: ORDER(APPROACH_ENEMY prio 1 team 0, nr, range(1), 400, 0, 30000)        // enemy inside the close ring: close to melee distance
shoot(u,mode,target) = 0x541270 / 0x5432A0:  if rand(10) < atkChance(): u.+0x2DF = reseed(0x511E70); ORDER(SHOOT(2) prio 2, p1=mode, p2=target, 1500 ms); return 1
```
(the four ORDER args `p2 = range-400, p3 = 400` were recovered from the call frame: ORDER(unit,12,1,0,target, range-400, 400, 0, 30000).) For class ARCHER (5) the reseed is 30, so unless the difficulty multiplier is below 1/3 the archer shoots every think.
Other task handlers (6, 8, 13, 17, 19) copy the same skeleton. Not diffed line by line [strong-inference].

### 2.7 Type 13 CITIZEN (19 types, think 500/1000/8000 ms) - `0x533810`
Behaviour `NEAREST`; `set_state(unit,"DEFAULT")` (`0x65C050`: unit `+0x21D` = state index of the name). Dead -> 1. Task switch: **0 -> `0x545590`**, 7 -> 1, 10 FOLLOW_UNIT -> `0x545900` (result discarded; returns 1), 14 -> `0x546050`, **101 (0x65) -> `0x545A60`**, everything else -> 1 (no RETREAT/RTS_MOVE for citizens).
`0x545590` (idle/flee): `e = search("E", 600)`; if an enemy exists: `ang = atan((dy)/(dx))` between self and enemy (corrected by i30e R3: `atan((self.y - enemy.y) / (self.x - enemy.x))`, then the first planar parameter is `ftol(sin(ang) * r)` and the second `ftol(cos(ang) * r)`; note `atan`, not `atan2`);
`r = rand(400)`; offset `(ftol(cos(ang)*r), ftol(sin(ang)*r), z = rand(400)-400 pushed 100 further from 0)`; then `rand(5) <= 3` (80 %): clear the order queue (`0x6618F0`) and `ORDER(MOVE_TO_RELATIVE_TARGET(8) prio -1, dx,dy,dz, 2000 ms)`; else (20 %) clear queue and `ORDER(SPECIAL_MOVEMENT(0x16) prio 20, 1,0,1,0, 2000 ms)`.
No enemy: `rand(100) >= 90` (10 %): `d{x,y,z} = rand(200)-100`, each pushed 80 further from 0 (positive +80, negative -80); `ORDER(MOVE_TO_RELATIVE_TARGET prio -1, dx,dy,dz, 5000 ms)` (wander).
`0x545900` (FOLLOW_UNIT, task params p1=target recno, p2=distance default 180): `d=dist(u,p1)`, `t=search("T")`; `d < 401`: if `t==0` `ORDER(FOLLOW_UNIT(16) prio -1, p1, p2, 200, 0, 20000)`; else `ORDER(FOLLOW_UNIT prio 5, p1,p2,200, 20000)` and clear target. (Corrected by i38 2.4: the priority 5 order belongs to `d >= 401`, not to "target found"; with `d < 401` and a target nothing is ordered.)
`0x545A60` (task 101): `rand(100) >= 90` -> `MOVE_TO_TARGET(7) prio -1` to `(p1 + (r1-p3), p2 + (r2-p3), 0)` where `r = 0x651010(2*p3)` random in [0,2*p3), 30000 ms (wander inside radius p3 around place (p1,p2)).
Type 12 CART (`0x5336E0`, 3 types): skipped entirely (`return 1`) when `unit+0x2E == 0` AND the global cut-scene flag (`0x4301C0`, byte `+0x744` of the game controller) is set; task 0/7 -> 1; **10 -> `0x545430`** (same as citizen follow but 5000 ms timeouts), 14 -> `0x546050`, 12 -> `0x545EA0`.
Type 11 CAMP_HORSE (`0x5335E0`): if not in action 0x2A (DIE), not in a hit action, enemy within 100 and `rand(100) > 70` (0x46 < r): `ORDER(SPECIAL_MOVEMENT(0x16) prio 7, 2,0,1,0, 10000)` (rear/flee). Nothing else.
Type 15 PIG (`0x533B10`, 3 types): not dead: if in a hit action: `set_state("CAMP")` + wander. Else `e=search("E",100)`: if `e!=0 && rand(100) >= 81`: `set_state("CAMP")` + wander. Else `f=search("F",100)`: if `f!=0 && rand(100) >= 96`: CAMP + wander; else (no f or 96 %) `rand(100) >= 80`: wander (state unchanged).
wander = `d{x,y,z} = rand(200)-100`, each pushed 50 further from 0 (positive: +50, negative: -50), `ORDER(MOVE_TO_RELATIVE_TARGET(8) prio -1, dx,dy,dz, 0, 5000 ms)`.

### 2.8 Siege types 8, 9, 10, 14 (crew-operated engines; weapon slot flags `"M"` = pusher/mover slot, `"F"` = fire/operator slot)
`0x656BB0(u,"M"|"F")` = all slots of that kind on this engine are occupied by living crew (type `+0x1AD` slot count, `+0x1B9` per-slot flag bytes (1 = M, 2 = F), unit `+0x378` slot occupant array, `+0x37C` reservations; returns -1 when the engine is gone, 0 if a slot is empty or invalid (clears dead occupants)).
- Type 8 CANNON (`0x533170`, WEAKEST): `m = has_slot("M"); f = has_slot("F")`. If neither crewed: clear queue (`0x6618F0`), return. task 7 -> 1. If `m`: task 12 -> `0x545EA0`, 14 -> `0x546050`, 19 -> `0x543C10`. If `f`: task 0 or 11 or 1 -> `0x543800`, 13 -> `0x5442D0`, 17 -> `0x544690`.
  `0x543800` (engage): leader preamble (as archers); `R = 1600`, but `2500` when the engine's item `+0x309`'s class id `==0xB` (`0x6AF310(...)+4`); requires `has_slot("F")`; `tgt = search2("S",R)` then `search("E",R)`; `ec = search2("EC",3000)` (enemy closed gate/structure); either -> ATTACK else ACTIVE; attack: if `ec`: TURN prio 3 + `ORDER(SHOOT prio 2, p1=2, p2=ec, 1500)`; else if `tgt` and not `terrainBlocked`: TURN prio 3 + `fire(u,1,tgt)`; idle: `task_para(1)==0` and `search2("EC",4000)>0` -> `ORDER(APPROACH_ITEM(13) prio 1, ec, 800, 400, 0, 30000)` else IDLE.
  `fire` = `0x544C40(u,mode,target)`: `rand(10) < 4` (40 %) -> `ORDER(SHOOT prio 2, mode, target, 1500)`.
- Type 9 AUTOBOW (`0x533370`, WEAKEST): task 0 only -> `0x544CB0`: behaviour `NEAREST_ARCHER`; `e = search("E",3000)`; ATTACK if found else ACTIVE; if attacking and `abs(0x652F80(u,e)) < 10` (aim error under 10 degrees) -> `0x544E00` = `ORDER(SHOOT prio 2, mode, target, 1500)` always.
- Type 10 BATTERRAM (`0x533440`, WEAKEST): `m=has_slot("M")`,`f=has_slot("F")`; neither -> clear queue. task 12/19 -> if `m`: `0x545EA0`; task 17 and `f` -> `0x5450B0`; task 101 -> `0x544E50`. Attack routine `0x545380`: `has_slot("F") && rand(10) < 5` -> `COMBO_ATTACK prio 2` with combo "A".
  `0x5450B0` (task 17 RTS_ATTACK_ITEM on a gate/wall): target obj class 1 (gate: dist limit 300, HP `+0xC2`) or 4 (wall piece, limit 400, `+0xC6`); within the limit and facing (|angle| <= 30 via `0x65F0F0`, or `m` crew turns the engine with TURN prio 4): mode ATTACK + `0x545380`; else if `m`: ORDER(APPROACH_ITEM prio 1, item, 100, 100, 30000). `0x544E50` (task 101): path-following variant using `ORDER(MOVE_ON_TRACK(9) prio 1, ...)`.
- Type 14 TREBUCHET (`0x533920`): same dispatch shape as type 8 with `0x543FD0/0x545B80/0x544500/0x544AA0`; attack `0x545D00` = `ORDER(SHOOT prio 2, mode, target, 5000 ms)` always (5 s cadence).
  (Engine internals for 8/10/14 sub-handlers other than listed are the same skeleton; not diffed individually [strong-inference].)

### 2.9 LARGE_WEAPON_PUSH (task 15, `0x535020`; used by types 1/2 foot soldiers recruited to push engines) - confirmed
```
w = task_para(1) (engine recno); if u has no engine yet (0x656AF0(u) < 1) and engine valid (0x656B50(w) == its slot-count flag, 1):
    pref = task_para(2)==0 ? "M" : "F"; other = the other kind
    slot = u.+0x380 (cached slot) ; if -1: slot = pickSlot(u,w,pref)
    pickSlot (0x656DC0): over slots i in [0, type(w).+0x1AD): kind flag (type+0x1B9)[i] & kindMask != 0 && occupant[i]<1 && reservation[i]<1;
        slot world pos = engine transform * type(w).slotPos[i] (vec3 at type+0x1B1? entries; engine transform at engine+0x2F5? else translation(engine+0xE));
        choose min squared XZ distance to u; reserve: w.+0x37C[i] = u.recno
    if pref slot unavailable (slot<0): try other kind (and set u.+0x15E/+0x160 flags 1/0 ...) 
    ORDER(MOVE_TO_TARGET(7) prio 10, slotWorldPos(x,y,z) (ftol), 10000 ms);  then 0x657670(u,w,kind,DAT_A3CC28): if within radius DAT_A3CC28 (runtime global, value 0 in the image = set at load; read from config, not resolved) of the slot:
        occupy: w.+0x1BC[i]=u, u.+0x384=w, u.+0x388=i, set unit orientation = engine heading + slotAngle[i] (type+0x1B5[i]), start slot animation (type+0x1BD[i] word id) ...
else (already assigned): if dist(u, w) (0x65DDB0) <= DAT_A3CC28: if engine dead/gone: clear u.+0x380..0x388, 0x528300(), 0x50A480(0,0,0,0), 0x65B9B0; clear queue; else 0x657CC0(w, 0x65DFA0(u)) (update engine from crew); clear queue
```
Slot data are in the unit-type record of the engine: `+0x1AD` count, `+0x1B1` position vectors (12 bytes), `+0x1B5` facing angles (floats), `+0x1B9` flag bytes (1 = M pusher, 2 = F operator), `+0x1BD` per-slot animation word. The exact slot offsets per engine come from the `unit.res` attach/slot keys (loader tail `0x525080` lines ~550+: `AttachPointCount`, ...); [unresolved: key names of the slot arrays].
CONFIDENCE: strong-inference for geometry details (decompiler hid vector args), confirmed for flow.

---------------------------------------------------------------------------
## 3. Q2.26 - stand-up after knock-down: PARTIALLY RESOLVED, trigger still not found

What is confirmed (`0x501190`, `0x75D540`, `0x52C490`, `0x4FEA80`, `0x509000`):
1. `+0x1D1` (i32) is set ONLY in `0x501190` when entering action 0x40/0x41/0x42/0x4E: `+0x1D1 = DAT_A3CC88/5 + rand(DAT_A3CC88)` (`FELL_DUR` 2500 -> 500..2999), plus `+0x1DD = max(+0x1DD, DAT_A3CBE4 = INVC_DUR)` when `unit+0x104 > 3`.
2. It is read ONLY in `0x501190` (twice, lines at `0x501BF0`/`0x501C97`): while the unit is in 0x40-0x42/0x4E (or 0x29 DNATKED) and a new action is requested that is not DIE (0x2A) and not a hit reaction (0x23,0x26,0x27,0x28,0x40,0x41,0x42 are rewritten to 0x29), the request is **discarded** iff `+0x1D1 > 0 && unit != mainChar && unit.+0x102 != 0`. (`+0x102` = 1 for normally AI-run units, 0 only for the hero under direct control.)
3. It is cleared (set 0) ONLY in `0x75D540` (hit receive, `0x75DE87`) when a DOWN attack (attacker action 0x22) lands on a unit in 0x40-0x42/0x29; then action 0x29 (DNATKED) is set and `+0x1E1 = 1`.
4. **There is NO decrement of `+0x1D1`, no write other than the two above (full instruction scan of every `[reg+0x1D1]`/`+0x1D0`/`+0x1D3` access; `FUN_007c7ab0` hits are the unit copy/serialise routine).** `0x52C490` phase 1 does not touch it.
5. The stability meter `+0x1CB` recovers in `0x52C490` once per 1000 ms (stamp `+0x1CD`) ONLY while `< 100`; it reaches 0 -> `0x4FEA80` -> `0x509000` picks KNOCKDN 0x40 / 0x41 / 0x42 (random among the three if the rows exist, `rand(1..3)`) and doubles the AI attack chance `+0x2DF <<= 1`. Nothing re-enters a "get up" path when it recovers; the code does not call `0x501190(0x3C)` with an immediate anywhere outside AI order executors (the only `PUSH 0x3C` immediates are AI order timeouts 60/0x3C `APPROACH_ENEMY` args). No action-table column chains KNOCKDN to STANDUP (STD.SET has no NEXT column).
6. The clip-end path: `0x52DAA0` (called every unit tick when the anim object exists) calls `0x508B90(0,1)` = request IDLE (action 1, or 4 IDLE_BAT / 7 IDLE_T / 6 IDLEDN...) when the playing clip has finished (anim instance `+0x216 == 0`, flag `unit+0x355`), but for a downed AI unit that request is exactly what item 2 discards while the lock is > 0.
ANSWER: unresolved. What can be asserted: a downed AI unit leaves 0x40-0x42 only through (a) DIE, (b) a DOWN attack reaction, or (c) a mechanism that zeroes/ignores the lock which I could not locate (suspect: the animation-state object `+0x2F5`/`0x6AF370` next-clip chain, i.e. the get-up is inside the KNOCKDN clip and the object, not 0x501190, releases the pose). The Go port should therefore NOT implement `+0x1D1` as a countdown timer.
CONFIDENCE: confirmed for items 1-5 (instruction scans), unresolved for the real stand-up trigger.
GO SPEC (safe approximation until RT capture): knocked-down AI unit: ignore every action request except DIE/DNATKED while `lock > 0`; model the get-up as the end of the KNOCKDN clip: when the clip finishes set `lock = 0` and issue IDLE; keep `lock = FELL_DUR/5 + rand(FELL_DUR)` ms as an upper bound on how long after the fall hit-reactions are refused. Needs one runtime capture (RT4.1) to pin the real delay.

---------------------------------------------------------------------------
## 4. Q2.27 - readers of action-record `+0x18` (`ENERGY_PT`) for non-RUSH actions - RESOLVED (corrects g5)

Action record layout (list at `unit+0x2F1`, count `+0x2C`, record getter `0x4168D0`): `+0` anim code, `+4` action id, `+0x10/+0x14` combo/weapon keys, `+0x18` ENERGY_PT.
Readers: `0x500D40` (only the RUSH case 0x53 compares `+0x18 < EP`, strict), `0x4367C0` (player combat controller), `0x43CA90` (mounted player controller), `0x4BCDB0` (RUSH order executor), `0x501190` (reads the record pointer only).
**ENERGY_PT is charged by the player controllers for HEAVY ("B") attacks and RUSH**, not only for RUSH:
```
cost = ENERGY_PT_of_row
if unit.+0x1C1 (equipment) != nil: cost = (0x497E10(0x15) /*epConsume %*/ * cost) / 100
need cost <= EP   (non-strict) ; EP -= cost via 0x4FE5D0(EP - cost)   [0x4FE5D0 = set EP]
```
- `0x4367C0` (on foot): RUSH (action 0x53, first path additionally needs `0x500D40(0x53)` i.e. `ENERGY_PT < EP`, strict; fallback path non-strict); heavy attack chain: row of action 0x1C with combo `"B"` (string `0x9CFC30`) -> `FUN_00501190(0x1C, 0x42, 1)` pays that row's ENERGY_PT; jump attack 0x1D combo `"E"`-row (`0x9CFC2C`, only when weapon-set `+0x213 == 1`) -> `0x501190(0x1D,0x45,1)` pays ENERGY_PT; chained "B" step (variant `+0x9B == 2`) pays the chain record's ENERGY_PT.
- `0x43CA90` (mounted): H_ATTACK (0x49) with combo "B": cost `ENERGY_PT` of the row, same formula.
- Energy attack ENGATK/ENGATK2/3 rows (ENERGY_PT 10 for Joan) are NOT charged from the row (they use the EGATK_MP/EGATK_HP percentage formula in `0x437910`), and DOWNATK has ENERGY_PT 0; `0x500D40` for actions 7, 0x1E, 0x22 only checks the action exists for the current weapon (and for hostile units `0x50D320/0x416ED0` shortcuts).
- AI units: the order executors for ENERGY_ATTACK (`0x4BCA60`) and RUSH (`0x4BCDB0`) charge nothing for units hostile to the hero (g5); the per-row costs above are paid only by the hero's own controller.
Joan's table (STD.SET `JOAN`): combo rows B/AB/BB/AAB/BBB/AAAB/BBBB/AAAAB/BBBBB/AAAAAB RUSH have ENERGY_PT 5 each; idle/walk rows show 6 (unused); ENGATK* 10; DOWNATK 0.
CONFIDENCE: confirmed (asm/decompile reads at `0x4367C0` lines using `+0x18`, `0x43CA90`).
GO SPEC: `func HeroActionCost(row, epConsumePct, hasEquip) int { c := row.EnergyPt; if hasEquip { c = epConsumePct*c/100 }; return c }`; allow when `c <= ep` (RUSH start additionally `row.EnergyPt < ep` strict via `CanRush`); on fire `ep -= c`. Apply to hero B-heavy chain attacks (action 0x1C "B" combos and 0x49), not to AI units.

---------------------------------------------------------------------------
## 5. Q2.28 - Gryphon ring - RESOLVED

Data (`item/item.res` row `RG_GRYPHON`, code `Gryphon`): `AdditionalEffectType : MORALE_DROP`, **`AdditionalEffectValue : 0`, `AdditionalEffectIncValue : 0`**, `MinLevel 1`, `MaxLevel 1`; requirements `MAX_HIT_POINT 50 OVER` and `MAX_ENERGY_POINT 50 OVER`; Defense 30, Damage 9999 (inert), Price 5000.
Effect combine `0x497E10` case 0x13: default 100; for each equipped/enhancer source with the effect: **`if (value != 0) return 0`**. With value 0 the ring leaves the result at 100 => **the ring does NOT block morale drops** in the shipped data (the description is aspirational).
`0x4FE8C0(newMorale)`: when `new < morale && unit.+0x31 (team flag) != 0 && leader(0x4216D0)!=nil && leader.+0x1C1 != nil`: `drop = 0x497E10(0x13, leaderRecno)` called with ECX = **this unit's own** `+0x1C1` (the guard tests the leader's); `drop == 0` -> return (blocked); `base = 0x497E10(0x12)`; `if base < morale: return` (no change); `if new < base: morale = base; return`; else fall to clamp(new,0,100) via `0x590AA0`. Null risk: every unit allocates its equipment object in `0x4F8550` (`new 0x1E`), so `this+0x1C1` is never null; no crash path.
Net effect of the literal code: with MORALE_BASE default 0 and morale > 0, `base(0) < morale` returns early, so morale drops are ignored for every unit whose leader has an equipment object (ring or not); morale can only rise or fall through paths that bypass `0x4FE8C0` or when `unit.+0x31 == 0`/no leader. The existing Go `SetMorale` (`internal/entities/combat.go`) already mirrors this order.
CONFIDENCE: confirmed.

---------------------------------------------------------------------------
## 6. Q4.5 leftovers (unit record)

- **`+0x02E` (byte)**: "can process in cut scene" flag, written by script built-in case 0x4A (`0x653640`): `unit.+0x2E = value`, propagated to every living member of the unit's team (`unit+0x33` list), recno 0 = all units. Read in the CART AI handler (`0x5336E0`: when `+0x2E == 0` and the cut-scene global (`0x4301C0` byte `+0x744`) is set, the cart does not think). The built-in names `set_unit_can_process_in_cut_scene` / `set_unit_team_can_process_in_cut_scene` exist; this one propagates to the team [strong-inference which of the two]. Default 0 (not set by `0x4F8550`/`0x47E300`).
- **`+0x02A` and `+0x01A`**: every instruction hit on `[reg+0x2A]` / `[reg+0x1A]` belongs to other records (order records, projectile records, equipment object `+0x1A` in `0x497A10/0x4FD980`); no unit-record reader/writer found. Treat as unused padding (unresolved, low value). (Corrected by i30b: `+0x1A` is the body heading in radians, getter `0x4FF850`, setter `0x4FF870`; `+0x2A` is the previous-tick timestamp written at the end of `0x52C490` and read by the heading turner `0x4F2190`.)
- Type record (`unit.res`): `+2` UnitClass (ids above), `+0x118` BodyShape code, `+0x121` ScriptDuration, `+0x125` AI row, `+0x149` Ranking tier, `+0x14B/+0x14D` race ids, `+0x1AD..+0x1BD` siege slot arrays (section 2.9).
- unit `+0x380/+0x384/+0x388` (short-indexed as `0x1C0/0x1C2/0x1C4` in the decompile): crew slot index / engine recno / second slot index, `-1` = none; engine unit `+0x378` occupants (i32 array), `+0x37C` reservations, `+0x38C` (short) crew-slot-present flag, `+0x1BC` second occupant array (via `0x657670`).
- unit `+0x2DF` (i16): AI attack chance (reseeded 90/30/50 by `0x511E70`; atk chance = `ftol(+0x2DF * diffMul)`; doubled on knock-down start; set to 200 by the generals' "enemy winding up" branch).
- unit `+0x21D`: state index set by `0x65C050` (`"DEFAULT"`, `"CAMP"` used by citizens/pigs/carts).
CONFIDENCE: +0x2E strong-inference; others as stated.

---------------------------------------------------------------------------
## 7. Impact summary for the Go port (priority order)

1. Replace the `unitAI.res`-order type numbering by `aiIDByName` (section 0); `NativeAIType` = ids 1..15; id 0 (HUMAN_HORSE) is the only fallback.
2. Implement per-type engage/attack as in sections 2.3-2.5 (types 3, 5, 4 + existing 1/2 cover ~59 of 117 shipped unit types), archers 2.6 (16), citizens/pig/cart/camp horse 2.7 (26), siege 2.8 (9).
3. Add `ScriptFile`/`ScriptDuration` parsing; shipped intervals 250/500/1000/8000 ms.
4. Q2.26 remains an open runtime question; do not model `+0x1D1` as a decrementing timer.

---------------------------------------------------------------------------
## 8. CORRECTIONS after review pass (these override sections above where they conflict)

1. Section 0 CONFIRMED in asm: `0x49D9D1 CALL 0x404f0c` (-> 0x484540, args type.+0x125 word, table 0xA48CF8), `MOV ECX,EAX`, `CALL 0x4011db` (-> 0x5467B0). `this` = unitAI record. Fallback `unit+0x299` object only when handler returns 0.
2. Q2.26: struck "(a) DIE" as an exit: 0x501190 also rejects DIE (0x2A) while locked. Lock applies only when `unit+0x102 != 0`. `+0x102` writers: `0x482930` (sets 1; or copies from record `0x41B3C0(param_2)+0x102`), `0x41BF40` (sets 0 for the swapped-out amazon main char, then 1). Default for ordinary AI units NOT resolved. Clip-end path `0x52DAA0` issues `0x501190(0x18|0x0B|0x0A, 0, 1)` at `0x52E5A5/0x52E6F0/0x52E74B/0x52EAD4/0x52EAE4/0x52EBB2/0x52EBC2/0x52F130/0x52F140` (ids 0x18, 0xB, 0xA = locomotion/idle-type actions, not STANDUP); the six `0x52DC5B..0x52DE38` calls take the action from a table object `0xA47C08` indexed by local var. Next lead: disassemble those six and `0x52DAA0` guard conditions; capture `+0x102` at runtime for a spawned enemy. Still UNRESOLVED; GO SPEC in section 3 stands (clip-end releases pose; no countdown).
3. Q2.28 CONFIRMED inert: second loop of `0x497E10` (inventory enhancers, `+0x9` list) has the same case 0x13 `if (value != 0) return 0`. Ring value 0 => never blocks.
4. Archer gate/structure shooting: `0x7C07B0` returns 0 on equal. So ONLY `ENGLISH_EX_ARCHER` (type 6) / `ENGLISH_EX_ARCHER_CAPTAIN` (type 7) run the `"EGC"`/`"EK"` structure search; all other archers skip it (section 2.6 text had it inverted). Filter `'K'` semantics (class 0x12 only vs. everything but) NOT re-verified; treat as unresolved.
5. COMBO_ATTACK `p3` (order `+0x2A`) = remaining chain-step counter: `0x4BBF20` re-issues `0x501190(0x49,0x41,1)` and decrements `+0x2A` each time a combo step's clip ends (>= 1 left), else ends the order. Generals pass 1/2/3/1/4/4 by roll; types 1,4 pass 0. Timeouts: type 3 = 1500 ms, type 5 = 1000 ms. Add `p3` to the combo ORDER spec.
6. Q2.27 add readers: `0x5048B0` (hit/block path) passes action-record `+0x18` to `0x41B640` (a particle-emitter spawner, not a sound player, per i7) at two sites (via `unit+0x2F5` anim object `+0x18`, the heading/energy slot, not the action row) - `0x504E31/0x504F1E` read the anim object field `+0x18`, NOT the ENERGY_PT; so no new ENERGY_PT reader. RUSH fallback path in `0x4367C0` does not apply epConsume.
7. Key names: `+0x118` is the `Special` key (values seen: NORMAL 84, MAIN 10, HORSE 7, ANIMAL 3, CART 3, AUTOBOW 2, CANNON, FAUCONNEAU, CROSSBOW, BOMBARD, TREBUCHET, BATTERING_RAM, SEIGE_TOWER 1 each); `BodyShape` is a different key (`+0x10B`: FAT/NORMAL/SHORT; every shipped type is NORMAL, so irrelevant). Section 1 BodyShape list is really the `Special` list.
8. Typos: AUTOBOW unitAI row 15 (not 14); type 1 `rand(3)`: 0 "A", 1-2 "AA"; `0x538C90` has NO `dist<=range(3)` check; MARTINGOUGH branch first refills EP to max (`0x523700` -> `0x4FE5D0`); LARGE_WEAPON_PUSH task param 2 = byte `+0x2AE`, only type 1 handles task 15; type 3 task 17 has no BLOCK logic; one CART type uses interval 1000.
9. Citizen flee: `atan((a.y-b.y)/(a.x-b.x))` (FDIV of two FSUB results at `0x54561A..0x545626`; which operand is self vs enemy not resolved), so `cos >= 0` and dx offset is always `>= 0`. Unverified which of `0x7B2404/0x7B24B4` is cos.
10. Runtime globals (unnamed): `DAT_A3CC28` and `DAT_A3CC90` are written once in `0x51C680` (gameplay-config loader), read by `0x52DAA0`, `0x545EA0`, `0x4BD420..0x4BFFD0` (order executors, ie. an arrival/reach distance) and `0x535020`; `DAT_A3CC90` is read only by `0x512070` (defence chance; i34: `DAT_A3CC90` is `BLOCKPER` 50 and `0x512070` = trunc(BLOCKPER * difficulty factor)). Difficulty multipliers `0xA39184/0xA3919C/0xA391A8/0xA39190` are written in `0x472EE0` (difficulty setup), read by `0x511F80`. `0x512070` body not dumped.
