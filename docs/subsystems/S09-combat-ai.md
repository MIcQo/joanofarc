# S09 — Combat and Native AI (deep dive, milestone M9)

> Phase 4. Confidence: [C]/[S]/[H]/[?]. Formulas are described in implementation-independent prose (no decompiled code). Constants are cited by their `GAMEPLAY.RES` key **and the in-memory type the engine actually uses**.
> Code anchors are for re-verification only.
> **Wave 2 (`docs/ghidra/h3-ai.md`, authoritative where it conflicts; its §8 overrides its earlier sections):** the AI type id is **not** the `unitAI.res` row number (§4.0), all 15 native handler families are decoded (§4.2), the think-interval keys are known (§4.3), `ENERGY_PT` has readers beyond RUSH (§3.4), the Gryphon ring is inert, and the stand-up trigger is still unresolved.

## 1. How `GAMEPLAY.RES` values really enter the engine [C]
The `{UNIT}`/`{CHARMOVE}`/… keys are read once by `0x51C680` (the `{GAME}` difficulty keys by `0x472EE0`). Each value is converted with either `atoi` (`0x7B15CB`) or `atof` (`0x7B2110`) and stored in a global. **Integer conversion truncates fractional values from the file.** That changes several documented constants:

| Key | File value | Conversion | **Effective value** | Consequence |
|-----|-----------|------------|---------------------|-------------|
| `STR_DAM` | 3.0 | atoi → `short` | **3** | as intended |
| `DEX_DAM` | 1.5 | atoi → `short` | **1** | dexterity bonus is 1×, not 1.5× |
| `DEF_RAT` | 0.3 | atoi → `short` | **0** | **the defense-stat term of the damage formula is always 0** (§3.2) |
| `HP_PER`, `EP_PER`, `STR_PER`, `DEF_PER`, `DEX_PER`, `LDS_PER` | 4, 3, 1, 1, 1, 1 | atoi → `short` | same | — |
| `AI_MOVE` 1.2, `CRITEXP` 3.0, `MOR_CH_U` 1.0, `MOR_CH_T` 0.3, `AMREXDEF` 0.5, `SIE_UDAM` 1.5, `IDLE_CC` 0.01, `INDANGER` 0.2, `MEM_EXP` 0.4, `LD_EXP` 0.4, `DIST_P` 0.5, `DEF_FALL` 0.2, `DEF_HP_R` 0.1 | — | atof → `float` | as in file | — |
| All other integer keys (`BODY_R`, `INVC_DUR`, `BLOCKPER`, `BLOCKANG`, `F_ATTACK`, `F_DEFEND`, …) | — | atoi → `int` | as in file | — |

**Dead constants [C]** (written by the loader, never read anywhere): `HATK_MP`, `COM_LIM`, `COM_TIME`, `COM_CONS`, and `JUMPMIND`. The commented "command point consumption" mechanic therefore does not exist in the shipped build (`MAX_COM` *is* used; command points are never spent, `add_command_point` is only a debug console command that refills to `MAX_COM`, S03 §4, Ghidra g5 Q4.6). **`EGATK_HP` is NOT dead** (Ghidra g5): it is read at `0x437910`, `0x4BCA60` and `0x652C10`, see §3.4.

**Difficulty keys [C]:** `{GAME}` provides `EASY/NORM/DIFF/VDIFF` × `_D`, `_A`, `_B`. The loader reads the `_D` and `_A` sets, then **reads the `_A` key names a second time** into the slots meant for `_B`. No `*_B` key string exists anywhere in the executable, so the `_B` values in the file are ignored and **the third multiplier set equals `_A`**. Difficulty level: byte at `0xA57FC2` (= `nation_array + 0x42`, saved in `.SAV` section 7), values 0–3.

## 2. Difficulty effects [C] where / [S] who
| Multiplier set | Easy / Normal / Hard / Very hard | Applied in | Effect |
|----------------|----------------------------------|------------|--------|
| `_D` | 0.7 / 1.0 / 1.5 / 2.0 | both attack-power routines (`0x5104F0` melee/strength, `0x510BF0` ranged/dexterity) | **Attack power of units hostile to the player's main character** (test `0x5094D0`: the attacker exists, and its nation is hostile to the main character's nation via `0x4B6860`) |
| `_A` | 0.5 / 1.0 / 1.5 / 2.0 | `0x511F80`: scales a per-unit AI combat parameter (`unit + 0x2DF`), returned as an integer | AI behavior parameter (attack eagerness/frequency [H]); called from the AI task handlers |
| "`_B`" (= `_A` values, bug) | 0.5 / 1.0 / 1.5 / 2.0 | `0x512070`: `BLOCKPER` (50) × factor → integer | **AI block chance** in % (25 / 50 / 75 / 100) [S]; called from AI combat handlers |

## 3. Melee damage [S] (formula structure [C] from `0x509950`; helper semantics [S]/[H])

### 3.1 Attack power (`0x5104F0`)
1. **Weapon value** (heroes with equipment, i.e. `unit + 0x1C1 ≠ 0`): sum of the damage of the equipped weapon(s) (up to two slots), then × `(100 + upgradeBonus[7]) / 100`.
2. `base = weaponValue − WP_DAMG(0) + 100`.
3. `power = (strength × STR_DAM(3) + base) × actionDamage / 100`. `actionDamage` comes from the current action record, the `DAMAGE` column of the character's action table [S].
4. Heroes: × `(100 + upgradeBonus[8]) / 100`.
5. If the attacker is hostile to the player (§2): × the `_D` factor.

**Ranged/dexterity power (`0x510BF0`):** bow/crossbow item value(s) × `(100 + upgradeBonus[7]) / 100`; `power = (dexterity × DEX_DAM(1) + 100) × itemValue / d`, where `d = 200` when a second ranged item is equipped and 100 otherwise. Then the same upgrade and difficulty factors.

### 3.2 Hit resolution (`0x509950`, defender = this, attacker = argument)
1. **Instant-kill roll (heroes):** if the attacker has equipment and `random(100) < upgradeBonus[0x14]`, the damage is the defender's current HP (`+0x135`) [S].
2. `moraleA = (attacker.morale(+0x163) + 100 − MOR_NOR(50)) / 100`; likewise `moraleD` for the defender.
3. `A = attackPower × moraleA × k1`. `k1` (`0x510750`, called on the attacker) is a **skill factor**: it is chosen by the attacker's current action (`+0x215`), e.g. 0x1C, 0x22, 0x1D/0x08/0x19, 0x53, 0x1E–0x21, 0x49. Each action reads a skill level (`0x50D3D0(skill, …)`) and gives `k1 = (skill + 10) / 11`. Heroes then multiply by `(100 + upgradeBonus[0xB…0xF]) × 0.01` (bonus index per action family). Other actions: `k1 = 1` [C] structure / [S] skill names.
4. `D = (defender.morale + 100 − MOR_NOR) / 100 × ( defenseStat × (100 − pierce) × DEF_RAT / 100 + armourLevel(+0x15D) × AMR_DEF(1) )` [C]. There is **one** `/100` on the `DEF_RAT` term (constants verified: `0x9CF9C4` = 100.0, `0x9CF794` = 2.0). The outer `/100` belongs to the morale factor. `defenseStat` (`0x5238C0`, defender) = `+0x159` + (heroes) `upgradeBonus[5]`. `pierce` is a call argument (armour piercing in %) [H]. **Retail: `DEF_RAT` is read with `atoi`, so it is 0 (§1) and only `armourLevel × AMR_DEF` counts.** With `Rules.FixOriginalQuirks` (`DEF_RAT` = 0.3), the term becomes `defenseStat × (100 − pierce) × 0.3 / 100`, i.e. 30% of the defense stat at zero pierce.
5. `dmg = (A / 2 + max(0, (A − D) / 2)) × k2` [C]. **Half of the attack always gets through; armour only reduces the other half.** `k2` (`0x510E80`, called on the **defender**) is **hero damage resistance**: 1.0 for non-heroes, `(100 − upgradeBonus[9]) × (100 − upgradeBonus[0x16]) × 0.0001` for heroes [C].
6. **Player main character as attacker:** × 2 if its critical flag (`+0x1B4`) is set, then × **combo level** [C]. `0x509D40` is called with `ECX = 0xA5B9E8` (the scenario/player controller, S12 §3.1) and returns its signed byte `+0x9D`. That byte is reset to 1 by `0x503FB0`. `0x438820` increments it when the next attack of a chain starts within `CHAINPRO / 1000 × actionDuration / comboLevel`, i.e. 0.2 × duration ÷ level: **each chain step multiplies damage by the step number while the timing window shrinks** [C] formula / [S] gameplay reading.
7. **Side modifiers.** "Main character" = the unit whose recno is stored at `0xA5B9E8` (field `+0x00` of the scenario/player controller saved as `.SAV` section 15; S12 §3.1):
   - normal case: attacker on the player's nation × `F_ATTACK / 100` (1.3); defender on the player's nation × `F_DEFEND / 100` (0.7);
   - when the scenario state byte `0xA58FA7 == 8` [H: a special scenario mode]: the comparisons invert (non-player attacker × `F_ATTACK / 250` = 0.52, non-player defender × 0.7). The `/250` looks like an original quirk.
8. **Leader bonus:** if the attacker has a team leader other than itself, × `(100 + min(leader.leadership(+0x15B), 100)) / 100` (up to 2×).
9. The result is truncated to an integer (`ftol`) and applied (`0x4FE510`). Player statistics: the critical-hit counter `+0x1B5`; the critical-kill counter `+0x1B7` plus the `"CRITKILL"` feedback when the defender dies.

### 3.3 Ranged / siege / explosive damage (`0x509E90`) [C] order (Q4.1 resolved)
1. `A = rangedPower(0x510BF0) × (attacker.morale + 100 − MOR_NOR) / 100 × k1r`, where `k1r` = `0x510E40` (ranged skill factor, analogue of `0x510750`) [S].
2. `D` exactly as in melee (§3.2 step 4).
3. `dmg = (A / 2 + max(0, (A − D) / 2)) × k2r` (`0x510F10`, ranged resistance analogue of `0x510E80`) [S].
4. **Distance fall-off**, unless the defender's unit-type class (type table `+2`) is 8 [H: structures/siege]: `d = |defender.pos − attacker.pos|` (positions `+0x0E`). If `d ≥ FALL_E` (2400): × `DIST_P` (0.5). If `FALL_S < d < FALL_E` (800…2400): × `1 − (d − FALL_S) × DIST_P / (FALL_E − FALL_S)`, i.e. linear from 1.0 down to 0.5.
5. If the defender's armour level is 3 and the damage kind argument is `0x40` or `0x2000`: × `AMREXDEF` (0.5).
6. If the damage kind is `0x40` (siege): × `SIE_UDAM` (1.5).
7. Side modifiers and leader bonus exactly as in melee (steps 7–8). **No critical or combo multiplier** for ranged.
8. Truncate (`ftol`) and apply (`0x4FE510`).

### 3.4 Other combat rules
| Rule | Data | Status |
|------|------|--------|
| Block chance | `BLOCKPER` 50% × difficulty (§2, AI only) | [C] value path |
| Block angle | `BLOCKANG` 70: the attack direction relative to facing must satisfy `−70 ≤ angle ≤ 70` (`0x5048B0`, `0x5051E0`), so it is a **half-angle** (140° frontal arc) | [C] (Q2.12 part resolved) |
| Knock-down (stability meter) | `T_FALLF` 6000, `V_FALLF` 3000, `F_FALLR` 250, `ARR_FALL` 25, `DEF_FALL` 0.2, `FELL_DUR` 2500: see **Knock-down model** below | [C] (Ghidra g5 Q2.12) |
| Post-knock-down protection | `INVC_DUR` 6000: in `0x501190`, when the unit enters action 0x40/0x41/0x42/0x4E and its tier **`+0x104`** (int; the earlier "`+0x82`" was a `short*` index = byte `+0x104`) is `>= 4`, the invincibility timer `+0x1DD` is raised to at least 6000 ms. `+0x1DD` is decremented by the frame delta (`DAT_00A500BE`) in `0x52C490` and tested `!= 0` in the hit tests `0x5048B0`/`0x5051E0`/`0x505650`: invulnerable to normal hits while > 0, except against the DOWN attack (action 0x22). The tier value is also `>= 3` for the equipment-driven AI auto-heal | [C] unit = ms |
| Attributes → stats | `HP_PER` 4, `STR_PER` 1, … used in `0x50D640` | [C] |
| Experience sharing | `MEM_EXP`/`LD_EXP` 0.4 and `MAX_COM` used in `0x5229A0` (XP award) | [C] users |
| Kill XP | `EP_NOR`/`EP_CAP`/`EP_GEN`, `CRITEXP` | [S] (6 / 15 / 30; ×3 for a critical kill) |
| Energy attack cost | **Percentages of max, not flat points** (Ghidra g5 Q2.5): `costEP = ftol(epConsume × ((maxEP × EGATK_MP) / 100.0) / 100.0)` and `costHP = ftol(maxHP × EGATK_HP / 100.0)` (float32 intermediates). `maxEP` = `0x523700`, `maxHP` = `0x523320`, `epConsume` = `0x497E10(0x15)` (starts 100, hero enhancers; Yahve ring 30 gives 30%). Joan (30 EP / 60 HP) pays **12 EP and 12 HP**, which matches the config comment "ENERGY_ATTACK_MP 12 / HP 12". See **Energy attack and rush** below | [C] |
| Chain/combo window | `CHAINPRO` 200 (`/1000`), §3.2 step 6 | [C] |
| After-climb idle | `CLB_IDLE` 20: `0x500BA0` returns ready only when `now >= unit+0x20F + CLB_IDLE`; `0x518B90` clears the stamp once `stamp + CLB_IDLE < now`; the clock `0xA500BA` is **real milliseconds**, so the unit is **ms** | [C] |

**Energy attack and rush [C] (Ghidra g5 Q2.5).**
- Action 0x1E ENGATK, player/auto start `0x437910(unit, pressed)`: requires `pressed`, `0x500BA0` (can act), `unit+0x213 != 1`, `unit+0x23F == 0`, `EP >= costEP`, **`HP > costHP` (strict)** and a valid action row. Effects: action 0x1E, fx `0x462810(0x45, 0)`, `EP -= costEP`, `HP -= costHP`, `+0x151 = clock`. The action row's `ENERGY_PT` is **not** used here.
- Order 20 `ENERGY_ATTACK` (`0x4BCA60`): same costs, but **units hostile to the main character (`0x5094D0`) pay nothing**. Script `can_energy_attack` (`0x652C10`): hostile units always return 1, others need `EP >= costEP` and `HP > 3 × costHP` plus a hit-script row for action 0x1E.
- The mouse/RTS command object (`0x43A7D0`/`0x43ACB0`, state `+0xDD`) additionally tests/subtracts the **raw** `EGATK_MP` (40 points via `0x4FE5D0`) on the 1→2 state change and falls back to a normal attack below 40 EP: the only place where the raw 40 is used [S].
- **Rush attack** (action 0x53, order 21 `0x4BCDB0`): cost = the action row's `ENERGY_PT` (record `+0x18`); for equipped units (`+0x1C1 != 0`) `cost = epConsume(0x15) × ENERGY_PT / 100` (integer); needs `cost <= EP` and `0x500D40(0x53)` (row `ENERGY_PT < EP` strictly, skill 0xC); then `EP -= cost`. `HATK_MP` is dead. **Other `ENERGY_PT` readers [C, h3 §4]:** the player controllers charge it for **heavy "B" attacks** too (`0x4367C0`: action 0x1C with combo "B", the 0x1D jump attack when the weapon set `+0x213 == 1`, chained "B" steps; `0x43CA90` mounted H_ATTACK 0x49 "B"): `cost = ENERGY_PT`; with equipment `cost = epConsume(0x15) × cost / 100`; allowed when `cost <= EP` (non-strict), then `EP -= cost` (`0x4FE5D0`); RUSH's first path additionally needs the strict `0x500D40(0x53)` check and its fallback path applies no `epConsume`. ENGATK/ENGATK2/3 rows (ENERGY_PT 10 for Joan) are **not** charged from the row (percent formula above) and DOWNATK has 0; `0x500D40` for actions 7, 0x1E, 0x22 only checks that the action exists. **AI order executors for ENERGY_ATTACK (`0x4BCA60`) and RUSH (`0x4BCDB0`) charge nothing for units hostile to the hero**; per-row costs are paid only by the hero's controller. Joan's STD.SET rows: combos B/AB/BB/AAB/BBB/AAAB/BBBB/AAAAB/BBBBB/AAAAAB RUSH have ENERGY_PT 5 each (idle/walk rows show 6, unused).

**Knock-down model [C] (Ghidra g5 Q2.12; `0x75D540` hit-receive, `0x52C490` update, `0x501190` set-action).** Each unit has a **stability meter** `unit+0x1CB` (i16, 0..100, set through `0x4FEA80`: below 0 → 0, above 100 → 100). When it reaches **0** the unit is knocked down: `0x509000(0)` (KNOCKDN family), or for mounted/hero units (`0x430190`) action 0x4E H_DROP (+ `0x4FF9F0`, byte `+0x356` cleared).
- Melee hit (event 1), with the attacker's hit-script values `F` = `AttackForce` (record `+0x4C`) and `V` = `VerticalAttackForce` (`+0x50`), defaults `F` 3000, `V` 500 when there is no hit script: `if (F + V < T_FALLF && V < V_FALLF) stability -= (F + V) / F_FALLR` (integer division) `else stability = 0` (immediate knock-down).
- Arrow / ranged (events 2/0x40/0x2000): `stability -= ARR_FALL` (25).
- Recovery (`0x52C490`, at most once per 1000 ms while below 100, stamp `+0x1CD`): knocked down (action 0x40/0x41/0x42/0x29): `stability = ftol(stability + (defense × DEF_FALL + 1.0) × 10.0)` (defense = `0x5238C0`; DEF_FALL 0.2 and defense 10 gives +30/s); otherwise `ftol((stability + 1) + 10.0 × DEF_FALL)` = +3/s.
- **Stand-up [C, CLOSED by Ghidra i1 (docs/ghidra/i1-hero-states.md §1); the h3 text below is superseded where it says "no decrement"]:** the lock `unit+0x1D1` is decremented in the per-action clip-end state machine `0x7C7AB0` (called each frame from `0x52C490` phase 1). For AI units (and a hero not under direct control) in 0x29/0x40-0x42/0x4E: no tick while the clip plays; afterwards `lock -= dt` (int32 ms); at `< 0`: stability := 100 (`0x4FEA80`), then STANDUP 0x3C (`+0x1E1 = 0`) if alive, else the direct write `+0x215 = 0x2A` DIE. Total down time = clip(KNOCKDN) + lock (500..2999 ms) + clip(STANDUP). A DOWN attack sets lock 0 and 0x29 (stand-up after DNATKED). Directly controlled hero (`unit == mainChar && +0x102 == 0`): stands as soon as the clip ends and not dead (lock irrelevant). `+0x102 == 1` for every constructed unit, 0 only for the controlled hero. STANDUP/0x25-0x28/0x4A-0x4D end with an IDLE request. **Go:** `internal/rules/standup.go` (`StepDown`, `FilterDownRequest`, `InDownState`, `IsDead`), tested; not yet called by the engine (M9 wiring). The old "safe approximation" is wrong for AI units.
- Stand-up delay (h3, history) [C items 1-5 / trigger now resolved above, h3 §3 + §8]: entering 0x40/0x41/0x42/0x4E sets `unit+0x1D1 = FELL_DUR/5 + random(FELL_DUR)` (500..2999). It is read only in `0x501190`: while the unit is knocked down (or in 0x29) a new action request (any, **including DIE 0x2A**; hit reactions 0x23/0x26/0x27/0x28/0x40-0x42 are rewritten to 0x29) is **discarded iff `+0x1D1 > 0 && unit != mainChar && unit+0x102 != 0`**. It is cleared only when a DOWN attack (attacker action 0x22) lands (`0x75DE87`, then action 0x29 DNATKED, `+0x1E1 = 1`). **No decrement exists**; the stability meter recovering at 1000 ms does not re-enter a get-up path; the clip-end path of `0x52DAA0` issues idle/locomotion actions that item 2 would discard. The real STANDUP (0x3C) trigger is **unresolved**; the safe Go model: ignore requests but DIE/DNATKED while the lock is set, treat the get-up as the end of the KNOCKDN clip (set `lock = 0`, issue IDLE) and do **not** implement `+0x1D1` as a countdown. Default of `+0x102` for ordinary AI units not resolved (writers `0x482930` sets 1 or copies, `0x41BF40` sets 0 for the swapped-out amazon main character). Needs runtime capture RT4.1.
- **Hit-reaction direction:** relative angle `a = 0x505960(attacker)` (degrees, −180..180): `|a| <= 45` → 0x23 ATTACKED; `−135 <= a < −45` → 0x27; `45 < a < 135` → 0x28; otherwise (behind) → 0x26 BATTKED. Applies when the attacker is in action 0x1C ATTACK / 0x49 H_ATTACK. If the attacker is in an energy/rush action (0x1E-0x21, 0x53) the victim is knocked down with 50% (`random(2) == 1`) and otherwise not affected by direction.
- `BLOCKANG`: consumers `0x5048B0`/`0x5051E0`, half angle 70. `CHAINPRO`: `0x438820` only; the combo counter (controller `+0x9D`, signed byte) has **no cap** (a byte increment can wrap at 127); a chain is refused when the action row's `+0x0F` char (CHAINAVAIL) is `' '`.
- **Morale (`0x4FE8C0`):** MORALE_DROP != 0 blocks all drops and MORALE_BASE is a floor, see S06 §3.1. **The shipped Gryphon ring is inert [C, h3 §5]:** `AdditionalEffectValue 0` leaves the MORALE_DROP total at 100, so it blocks nothing; in the literal code, with MORALE_BASE 0 and morale > 0 the `base < morale` early return ignores every drop for units whose team leader has an equipment object (every unit allocates one).

## 4. Native AI architecture [C] structure / [S] behavior
The unit-type AI scripts are stubs (`unitAI.res`). The logic they once contained lives in C++ with the same structure.

**AI think cadence [C] (Ghidra g5 Q4.10 §A; per-unit update `0x49D810`).**
```
if (unit.recno == mainChar && unit.+0x102 == 0) || unit.+0x1E6 != 0: playerControl (0x4FD630), no AI
else:
  if unit.+0x2A1 (order queue) != 0 && queue.count(+0x0C) != 0: return      // pending orders suppress AI
  t = typeTable[unit.+0x3B]
  if unit.+0x247 == 0:
     if unit.+0x29D == 0: unit.+0x29D = clock + random(500)                 // staggered first think
     if unit.+0x29D + t.+0x121 < clock:                                     // t.+0x121 = think interval, ms
         0x528440()
         if t.+0x125 != 0:                                                  // AI id present
             r = dispatch(unit) (0x5467B0); if r == 0 && unit.+0x299 != 0: script-object virtual call
             unit.+0x29D = clock                                            // only assigned when t.+0x125 != 0
  else: think every tick, then playerControl
```
The interval and id are type-table fields `+0x121`/`+0x125`, loaded from `unit.res` keys `ScriptDuration` and `ScriptFile` (§4.3). Every handler preamble: dead unit (`0x42D0E0`: HP < 1 and `+0x120 == 0`) → return 1; `set_unit_attack_behaviour(unit, "NEAREST")`; `task = get_curr_task` (`+0x2A5`, the leader's if own is 0); **if the unit is in a hit/knock/die action (`0x6512D0`: 0x23-0x28, 0x40-0x42, 0x29, 0x2A) → return 1 (no AI).**

### 4.0 AI type id and dispatch [C, h3 §0 and §8.1] (corrects the earlier "type = `unit+0x26`, 1..18")
The dispatcher `0x5467B0` is a `__thiscall` on the **unitAI table record** (`0x484540(type+0x125)` = `table[+4] + (idx-1)*0x28`) and switches on **`record+0x26`**, an id computed at load time by `0x546520(name)` (case-insensitive string compare of the `unitAI.res` entry name). The 18 `unitAI.res` rows therefore map onto **15 native handlers** (several rows share one). `0x5467B0` returns 0 only for id 0, and only then does `0x49D810` fall back to the `unit+0x299` script object. Types with `ScriptFile : NONE` (5 horse/mount types) have `type+0x125 = 0` and no AI dispatch at all.

| AI id | unitAI.res name(s) | handler | attack routine (`0x546970`) | behaviour | shipped unit types |
|---|---|---|---|---|---|
| 1 | HUMAN_LIGHT_INFANTRY | `0x531F90` | `0x535C20` | NEAREST | 7 |
| 2 | HUMAN_LIGHT_GENERAL | `0x5322C0` | `0x538340` | NEAREST | 8 |
| 3 | SPECIAL_GENERAL | `0x532520` | `0x53ABD0` | NEAREST | 28 (all GENERAL-rank, incl. Joan's allies) |
| 4 | HUMAN_HEAVY_INFANTRY | `0x532780` | `0x53CB10` | NEAREST | 7 |
| 5 | HUMAN_HEAVY_GENERAL | `0x532A00` | `0x53F670` | NEAREST | 9 |
| 6 | HUMAN_ARCHER, HUMAN_ARCHER_EX | `0x532C60` | `0x541270` | WEAKEST | 8 |
| 7 | ARCHER_GEN, ARCHER_EX_GEN | `0x532EF0` | `0x5432A0` | WEAKEST | 8 |
| 8 | HUMAN_CANNON | `0x533170` | `0x544C40` | WEAKEST | 5 |
| 9 | AUTOBOW | `0x533370` | `0x544E00` | WEAKEST (+`NEAREST_ARCHER`) | 2 |
| 10 | BATTERRAM | `0x533440` | `0x545380` | WEAKEST | 1 |
| 11 | CAMP_HORSE | `0x5335E0` | returns 1 | NEAREST | 1 |
| 12 | CART | `0x5336E0` | returns 1 | NEAREST | 3 |
| 13 | CITIZEN | `0x533810` | returns 1 | NEAREST | 19 |
| 14 | HUMAN_TREBUCHET | `0x533920` | `0x545D00` | WEAKEST | 1 |
| 15 | PIG | `0x533B10` | returns 1 | NEAREST | 3 |
| 0 | HUMAN_HORSE (stub row) | none | - | - | 1 -> `+0x299` fallback |

(AUTOBOW is unitAI row 15 [h3 §8.8].) Go: `aiIDByName` map (`rules.AIIDByName`), `type.AIRow` = 1-based row whose name equals `ScriptFile` minus its extension, dispatch id = `aiIDByName[lower(unitAI[row].name)]`.

Common preamble [C]: dead unit (`0x42D0E0`) -> return 1; the type's behaviour string is set natively; types 1-7 then read `curr_task`, and if the unit is in a hit/knock/die action (`0x6512D0`) a task-7 unit without a parameter ends its task (and its idle leader's) and returns 1. **FLEE (task 5) has no native code in any type** (types 1-7 return 1, types 8-15 never switch on it); RECRUIT_TROOP/HELP_TROOP are no-ops in types 1, 4, 6, 7 and run the engage handler in types 3, 5; IDLE (7) is a no-op in types 1-7; RETREAT 11, RTS_MOVE_TO 12, APPROACH_PLACE 14 are shared by all families.

**Task → handler table, type 1 (`0x531F90`) and type 2 (`0x5322C0`) [C] (corrected by Ghidra g5 Q4.10 §B; the earlier table assigned `0x534880` to tasks 3-5 and a leader-follow to task 7, which is wrong).**
| Task id [C] | Name [C] | Type 1 handler `0x531F90` | Type 2 `0x5322C0` |
|-------------|----------|---------------------------|-------------------|
| 0, 1, 9, 18 and the `default` branch (2, 8, …) | `SPECIAL`, `ATTACK_PLACE`, `SCOUT`, `DEFEND_UNIT`, `ATTACK_UNIT`, `TOWER_ATTACK` | general engage handler `0x534090` | 0, 3, 4: `0x536390`; 1: `0x536A40`; default: return 1 |
| 3, 4, 5 | `RECRUIT_TROOP`, `HELP_TROOP`, `FLEE` | **no-op, return 1** (FLEE is not implemented natively for types 1/2) | 5: no-op |
| 6 | `DEFEND_PLACE` | `0x534880` (the only task routed there) | `0x5370D0` |
| 7 | `IDLE` | **no-op, return 1** (a tiny leader probe has no effect) | no-op |
| 10 | `FOLLOW_UNIT` | no leader: `0x5377B0`; leader (`0x4216D0` != 0): `0x534090`. (Idle follows the leader only through task 10.) | 10 and 18: `0x5377B0` |
| 11 | `RETREAT` | `0x545D50` (shared by all types) | same |
| 12 | `RTS_MOVE_TO` | `0x545EA0` (shared) | same |
| 13 | `RTS_ATTACK_UNIT` | `0x535870` | `0x537F90` |
| 14 | `APPROACH_PLACE` | `0x546050` (shared) | same |
| 15 | `LARGE_WEAPON_PUSH` | `0x535020` | none |
| 17 | `RTS_ATTACK_ITEM` | `0x535A20` | `0x538140` |
| 19 | (internal) | `0x535E30` | `0x538730` |
| 101–105 | internal sub-states | return 0 | - |

Every AI type has its own copy of the engage/group/attack handlers (type 3 `0x53ABD0`, 4 `0x53CB10`, 5 `0x53F670`, 6 `0x541270`, 7 `0x5432A0`, 8 `0x544C40`, 9 `0x544E00`, 10 `0x545380`, 14 `0x545D00`); types 1 and 2 were decoded in wave 1; **types 3-15 are decoded in wave 2 (§4.2)**. The "attack finished" dispatcher `0x546970` maps AI type → attack routine (table in §4.0; ids 11, 12, 13, 15 return 1).

The name → id mapping comes from `0x4E4610`. Task handlers run order queues (`MOVE`, `TURN`, `COMBO_ATTACK`, `SHOOT`, `BLOCK`, …; doc 03 §9) and consult script-module helpers (about 80 call sites into `0x661340`), plus the difficulty-scaled parameters of §2. **Decision rules inside each handler** (when to attack, retreat or block; target re-selection cadence): Q2.2, to be finished by reading the handlers and observing enemies (RT4.3).

### 4.1 Decision rules (Phase 4B) [C] control flow / [S] meaning of helper arguments
The handlers are written **in terms of the script built-ins**: the native AI calls the same functions as `.sce` scripts. Helper → built-in mapping, from the dispatcher `0x649920` cases:

| Helper | Built-in | Helper | Built-in |
|--------|----------|--------|----------|
| `0x6517C0` | `search_for_unit(unit, filter, range, …)` | `0x65B280` | `get_unit_range(unit, kind, …)` |
| `0x6515D0` | `set_unit_mode` (`ACTIVE`, `ATTACK`, `IDLE`) | `0x652190` | `get_curr_task_para` |
| `0x651690` | `set_unit_attack_behaviour` | `0x652EE0` | `get_rotation` (facing toward a unit) |
| `0x651590` / `0x651550` | `is_attack_mode` / `is_idle_mode` | `0x653150` | `get_unit_dist` |
| `0x6569F0` | `get_leader_recno` | `0x6558D0` | `set_unit_target_unit_recno` |

`0x661340(unit, order, …, timeoutMs)` queues an **order**. Order ids from `0x4BBBC0`: 1 `COMBO_ATTACK`, 2 `SHOOT`, 3 `JUMP`, 4 `BLOCK`, 5 `MOVE`, 6 `SHIFT`, 7 `MOVE_TO_TARGET`, 8 `MOVE_TO_RELATIVE_TARGET`, 9 `MOVE_ON_TRACK`, 10 `TURN`, 11 `IDLE`, 12 `APPROACH_ENEMY`, 13 `APPROACH_ITEM`, 14 `APPROACH_PLACE`, 15 `FOLLOW_FORMATION`, 16 `FOLLOW_UNIT`, 17 `GATE_OPEN`, 18 `RECRUIT_TROOP`, 19 `DOWN_ATTACK`, 20 `ENERGY_ATTACK`, 21 `RUSH_ATTACK`, 22 `SPECIAL_MOVEMENT`. `search_for_unit` filters seen: `"E"` enemy, `"L"` leader, `"T"` [S: the current task target].

**General engage handler `0x534090`** (tasks 0/1/9/18, and 7/10 without a leader), run on each AI update of the unit:
1. `t = search_for_unit(self, "T")`. If the unit has a leader: `L = search_for_unit(self, "L", 1000)`. If the leader is not within 1000: `FOLLOW_FORMATION` (timeout 10 s) and clear the target. If there is also no `t`: `FOLLOW_FORMATION` with mode −2.
2. `e = search_for_unit(self, "E", 150)`. If no enemy is within 150: mode `ACTIVE`, then look within 200, and only with a **1-in-50 chance** switch to `ATTACK`. If an enemy is within 150: mode `ATTACK`.
3. **Not in attack mode:** attack behaviour `NEAREST_HIGH_PRIORITY`. The engage radius `r = get_unit_range(self, 1, 1)` is halved when the task parameter is set. If an enemy closer than `range(1,0) / 2` exists and is not a class-5/6 unit [S: siege weapons], roll `random(10)`:

   | Roll | Action |
   |------|--------|
   | 0 | `APPROACH_ENEMY` (60/60, 30 s) |
   | 1–4 | `TURN` toward it + `SHIFT` direction 1 for 1.5 s |
   | 5–8 | `TURN` + `SHIFT` 2 |
   | 9 | `TURN` + `SHIFT` 3 |

   So enemies mostly circle or strafe before closing in. Then `APPROACH_ENEMY` the nearest enemy in range. Without a leader (or with the leader close), repeat with range kind 2. If the task target `t` is within `get_unit_range(self, 3)`, approach `t`. Finally set mode `IDLE`.
4. **In attack mode with an enemy:** `TURN` toward it, then the **attack routine `0x535C20`**.

**Attack routine `0x535C20`:** skipped while the unit is mid-attack (action `+0x215` ∈ {8, 0x19, 0x1C–0x22, 0x46, 0x49, 0x53}; `0x510F80`). Otherwise:
1. Roll `random(100)` against the **attack chance** `unit+0x2DF × _A` (`0x511F80`, §2).
2. On success, re-draw `+0x2DF` from `0x511E70`:
   - 90 when the unit type's field `+0x149` is 4 or 5;
   - otherwise 30 for class 5/6 types;
   - otherwise 50.
   
   Then `COMBO_ATTACK` with combo string `"A"` (1 in 3) or `"AA"` (2 in 3), and with 90% probability also `SHIFT` 3 for 1.5 s.
3. On failure with roll < 90: wait. Otherwise (≈10%): `SHIFT` in a random direction 1–3 for 1.5 s.

**Group / place handler `0x534880`** (tasks 3–6): the same skeleton, anchored on the task's place (`get_curr_task_para`). Enemies are searched with a place-relative filter, and the handler ends with `APPROACH_PLACE` (order 14, mode −3, 30 s) back to the place.

**Shared secondary handlers [C] (Ghidra g5 Q4.10 §C).**
- **RETREAT `0x545D50`** (11): queue `APPROACH_PLACE` (14) priority 99, place = task param 1, timeout 30000 ms; if `0x653F30(p1, unit) == 1` (arrived) or `p3 < 1`: clear the task (`0x656410`) and queue `IDLE` (11) priority 99.
- **APPROACH_PLACE `0x546050`** (14): queue `APPROACH_PLACE` priority 1 with the task's place.
- **RTS_MOVE_TO `0x545EA0`** (12): ends the task if hit-reacting; else queue `MOVE_TO_TARGET` (7), priority 99, target = task params 1..3, timeout 20000 ms; arrival radius `REACH_DT` (15) × 5 when `0x430190(unit)` or class 8 or `unit+0x22 > 1`, ends when the squared distance <= radius² (an extra `abs(radius) < 31` gate is garbled [U]).
- **RTS_ATTACK_UNIT `0x535870` / RTS_ATTACK_ITEM `0x535A20`** (13 / 17): end if hit-reacting, the target is gone (`0x428B70`) or dead-ish (`0x65C8D0`). Distance >= 200 (unit) / > 149 (item): queue `APPROACH_ENEMY` (12, priority 1, args (target, 100, 100), 30 s) / `APPROACH_ITEM` (13, args (target, 100, 50)). In range: mode ATTACK, `TURN` (10, priority 4), then `0x535C20`.
- **LARGE_WEAPON_PUSH `0x535020`** (15): walks to the weapon's handle slot (index in `unit+0x380`, `MOVE_TO_TARGET` priority 10, 10 s); finishes when the weapon distance (`0x65DDB0`) <= `REACH_DT`, clearing `+0x380/+0x384/+0x388` [slot geometry U].
- **`0x5377B0`** (FOLLOW_UNIT without leader): p1 target recno, p2 follow distance (default 180); if the distance > `0x6592C0() + 200` queue `FOLLOW_UNIT` (16) priority 0, flag 1, 5000 ms; else the `0x534090` engage logic.
- Order priorities: approach/place 1, `TURN` 1 (engage) / 3 / 4 (RTS), `FOLLOW_FORMATION` 2 (mode −2, 10 s), RETREAT/MOVE 99.

**`get_unit_range(unit, kind)` `0x65B280` [C]:** returns 0 if the unit does not exist; otherwise a pure table keyed by the unit-type record's class (`type+2`); further arguments are ignored.
| class | kind 1 | kind 2 | kind 3 | kind 4 |
|-------|--------|--------|--------|--------|
| 1 | 800 | 1600 | 2500 | 0 |
| 2 | 600 | 1200 | 2500 | 0 |
| 3 | 600 | 800 | 2500 | 0 |
| 4 | 1000 | 2000 | 2500 | 0 |
| 5 | 250 | 1200 | 1600 | 0 |
| 6 | 250 | 1400 | 1800 | 0 |
| 8 | 400 | 1600 | 1600 | 3200 |
| other | 0 | 0 | 0 | 0 |
Kind 1 = engage/sight radius, 2 = place-defence/search radius, 3 = target keep-up distance, 4 = class 8 only. Classes 5/6 are close-range-only (siege/ram/heavy [H]); 8 = structures/siege (also special in damage fall-off).

**SHIFT order (6, executor `0x4BF780`) [C]:** direction code 1 = MOVE_L (action 0x0E), 2 = MOVE_R (0x0F), 3 = MOVE_B (0x10), 4 = JUMP_B (0x15), via `0x501190(action, 0, 1)` after `0x500D10(0)` (stop). It ends at once in hit/knock/stand-up/dizzy/energy actions; while in 0x0E/0x0F/0x10/0x15/0x16/0x17 it waits for clip progress 0 or the deadline, restores idle (`0x508B90(0,1)`) and clears the order. So the engage roll above is: 1-4 strafe left (1.5 s), 5-8 strafe right, 9 step back, 0 approach. `BLOCK` (4, `0x4BF240`): no block for knocked/standing-up units or `0x430190` units; plays 0x2B GUARD1, waits for the deadline, then calls the per-type attack routine (`0x546970`).

**Order queue [C]:** `0x661340(unit, order, priority, teamFlag, p1, p2, p3, p4, timeoutMs)` → `0x4BAC60`: per-unit queue object (`unit+0x2A1`, 0x3E bytes, count at `+0x0C`); stored form `+0x1D` id, `+0x21` priority (signed char), `+0x22/+0x26/+0x2A/+0x2E` params, `+0x3A` deadline = `clock + timeoutMs`. An identical id refreshes its params, otherwise it is inserted sorted by priority (`0x4BAE70`). Executor `0x4BAF80` each unit tick: drop expired entries, promote the queue head if there is no current order, pre-empt when a head has higher priority and `0x4BB3E0` allows (`0x4BB660`). Executors by id: 1 `0x4BBF20`, 2 `0x4BD090`, 3 `0x4BF510`, 4 `0x4BF240`, 5 `0x4BF5F0`, 6 `0x4BF780`, 7/8 `0x4BFA10`, 9 `0x4BFD70`, 10 TURN `0x49CEF0`, 11 IDLE `0x4C25A0`, 12 `0x4BD420`, 13 `0x4BDBC0`, 14 `0x4BDF90`, 15 `0x4BE770`, 16 `0x4BED40`, 17 `0x4A71F0`, 18 `0x4C09A0`, 19 `0x4BC8A0`, 20 `0x4BCA60`, 21 `0x4BCDB0`, 22 `0x4C2680`; each aborts (id := 0) in hit/knock/stand-up actions {0x40, 0x41, 0x42, 0x3C, 0x29, 0x4E}. **Team propagation:** with `teamFlag != 0` (or order 12) the order is also queued on every living member of the leader's team (leader `0x4216D0`, list at leader `+0x33`) with `priority − 1`, the same deadline and `p4` = issuer recno, provided member and leader tasks are equal or either is 0; members already approaching or with a target (`+0x2D7`) are skipped for order 12, class-8 members for order 15 (FOLLOW_FORMATION), and an existing queued order 15 on a teammate suppresses re-issue (`0x4BB8D0`).

### 4.2 Per-family handlers (Ghidra h3 §2) [C]
Search filters (`0x503680`): `"E"` enemy unit, `"T"` current target (`unit+0x2D9`), `"L"` own leader, `"EGC"` enemy closed gate with HP, `"EK"` enemy structure object, `"S"`/`"EC"` siege variants, `"M"`/`"F"` crew slot kinds. Combos: `A`, `AA`, `AAA`, `AAAA`, `AAAB`, `B`; `COMBO_ATTACK` `p3` = remaining chain-step counter re-issued by `0x4BBF20` per finished clip (generals pass 1/2/3/1/4/4 by roll; types 1, 4 pass 0).
**Task tables** (task -> handler): type 3: 0/3/4 `0x538C90`, 1 `0x539A40`, 6 `0x53A060`, 9 no-op / 18, 10 `0x5392D0`, 13 `0x53A6D0`, 17 `0x53A9D0`, 19 `0x53B1B0`; type 4: engage `0x53B610`, 6 `0x53BEB0`, 13 `0x53C700`, 17 `0x53C960`, 19 `0x53CDA0`; type 5: 0/3/4 `0x53D3B0`, 1 `0x53DB10`, 6 `0x53E240`, 10/18 `0x53E9D0`, 13 `0x53F260`, 17 `0x53F4C0`, 19 `0x53FA60`; type 6: engage `0x540070`, 6 `0x540640`, 8 `0x540C10`, 13 `0x540E80`, 17 `0x5410B0`, 19 `0x541300`; type 7: `0x541600`, 1 `0x5420A0`, 6 `0x541B10`, 8 `0x5425D0`, 10 `0x542820`, 13 `0x542E60`, 17 `0x543090`, 19 `0x543330`.
- **Type 3 SPECIAL_GENERAL** (28 types, think 250 ms): engage radii 150 (ATTACK) / 200 with `rand(50) == 0`; **never circles or strafes**; blocks. In attack mode: if an enemy is winding up on me (`0x651430`: enemy action in {0x1C, 0x1E-0x21, 0x53} and relative angle within +-90) and I am not in 0x1E-0x21: `rand(200) > atkChance` then `rand(100) <= defChance` -> `TURN` prio 3 + `BLOCK` prio 2 (p1 = enemy, 1000 ms); `rand(200) <= atkChance` forces `+0x2DF = 200` (next attack). Then `TURN` prio 3 + `attackSG` (`0x53ABD0`): `r = rand(100)`; `r < 60` with a DOWNATK weapon action and a downed hostile unit (action 0x40-0x42, angle +-90, distance² <= 3600) -> `DOWN_ATTACK` prio 2 (1500 ms); the MARTINGOUGH scripted boss branch (`RUSH`, level index 7, refills EP first); `r < atkChance` -> roll (`rand(24)` while `+0x2DF < 100/120` else forced 21 with chance ×1.3 for hero-hostile units) -> 0-4 "A", 5-8 "AA", 9-12 "AAA", 13-16 "B", 17-18 "AAAA", 19-20 "AAAB", 21 energy attack (if `0x652C10`) else "B", 22-23 rush else "A", >= 24 nothing; reseed `+0x2DF` (`0x511E70`). Idle: approach by `range(1)` (halved when the task parameter is set), take a defensive `TURN`+`BLOCK` against a hostile projectile aimed at the target, `NEAREST_HIGH_PRIORITY` search at `range(2)`, then the target; task 1 ends with `APPROACH_PLACE` prio 0.
- **Type 5 HUMAN_HEAVY_GENERAL** (9): radii **100 / 150**; keeps the circling roll; on a winding-up enemy `rand(100) <= defChance` -> `TURN`+`BLOCK` prio 4; `attackHG` (`0x53F670`): `r < 60` + downed enemy -> `DOWN_ATTACK` (1000 ms); `r < atkChance`: `k = rand(14)`: <3 "A", <5 "AA", <6 "AAA", <13 "B", 13 energy attack; each combo then 90 % `SHIFT` dir 3 (prio 1, 1000 ms); else `r >= 90` -> `SHIFT` random dir. Timeouts 1000 (types 1/3/4 use 1500).
- **Type 4 HUMAN_HEAVY_INFANTRY** (7): type-1 skeleton with radii **100 / 150**, circling kept, winding-up enemy -> `TURN`+`BLOCK` prio 4; `attackHI` (`0x53CB10`): `rand(100) < atkChance`: `rand(5)`: 0 "A", 1-2 "AA", 3-4 "B" (+ 90 % `SHIFT` 3), else `r >= 90` strafe.
- **Types 6 / 7 archers** (WEAKEST): leader preamble (`FOLLOW_FORMATION`); `e = search("E", range(2))`, `nr = search("E", range(1))` (close ring, class ARCHER 250). If `nr != 0`: `APPROACH_ENEMY` to melee distance. Else attack mode with an enemy not blocked by terrain (`0x5130A0` ray): `TURN` prio 3 + `shoot` (`rand(10) < atkChance`, reseed, `SHOOT` prio 2, 1500 ms; class ARCHER reseed 30 so it shoots nearly every think). **Only `ENGLISH_EX_ARCHER` / `ENGLISH_EX_ARCHER_CAPTAIN` search `"EGC"` / `"EK"` structures** (h3 §8.4; the first draft had it inverted; the `K` filter semantics are unverified). Idle: approach `range(2) - 400`, radius 400; else back to IDLE.
- **Siege types** (crew-operated; `has_slot("M"|"F")` = all pusher/operator slots occupied, via type `+0x1AD` count, `+0x1B9` flag bytes 1 = M, 2 = F, unit `+0x378` occupants, `+0x37C` reservations, `+0x380/+0x384/+0x388` crew slot / engine / second slot): type 8 CANNON (`0x543800` engage radius 1600, or 2500 for an engine item of class 0xB; `"EC"` structure at 3000; `fire` = 40 % `SHOOT` 1500 ms), type 9 AUTOBOW (task 0 only, `NEAREST_ARCHER`, `"E"` at 3000, shoots when the aim error is under 10 deg), type 10 BATTERRAM (crewed `COMBO_ATTACK "A"` at 50 %, task 17 gates (class 1, limit 300) / walls (class 4, limit 400)), type 14 TREBUCHET (`SHOOT` every 5000 ms).
- **LARGE_WEAPON_PUSH (task 15, `0x535020`, only type 1 handles it):** the unit picks a free slot of kind M (param 2 == 0) or F in the engine's type record (position `+0x1B1`, facing `+0x1B5`, flags `+0x1B9`, animation `+0x1BD`), nearest by squared XZ distance, reserves it (`engine+0x37C[i] = recno`), `MOVE_TO_TARGET` prio 10 (10000 ms), and occupies it within the reach radius `DAT_A3CC28` (runtime global from `0x51C680`, value unresolved).
- **Non-combat families:** CITIZEN (13, intervals 500/1000/8000 ms, tasks 0 `0x545590`, 10 `0x545900`, 14, 101 `0x545A60`; no RETREAT/RTS): enemy within 600 -> flee (80 %: `MOVE_TO_RELATIVE_TARGET` prio -1 2000 ms at a random offset up to 400 away along `atan` of the separation, 20 %: `SPECIAL_MOVEMENT` 0x16), else 10 %/think wander (`rand(200)-100` per axis pushed 80 further from zero, 5000 ms). CART (12): skipped during cut scenes when `unit+0x2E == 0`; task 10 `0x545430`. CAMP_HORSE (11): rears (`SPECIAL_MOVEMENT` 0x16 prio 7) when an enemy is within 100 and `rand(100) > 70`. PIG (15): states `"DEFAULT"`/`"CAMP"` (`unit+0x21D`), flees on hit / enemy within 100 (>= 81) / food within 100 (>= 96), wanders at `rand(100) >= 80`.

### 4.3 Think interval, unit-record leftovers [C, h3 §1, §6]
- **Keys:** `unit/unit.res` `ScriptFile : <name>.scr` -> type `+0x125` (unitAI row; `NONE` or a name without `.` -> 0) and the next key `ScriptDuration : <ms>` -> type `+0x121` (atoi, ms on the game clock). Shipped values: 250 ms (26 `special_general` types; 2 more use 500), 500 ms for every other AI type, citizens 500 / 1000 (12) / 8000 (5), pig 1000, one CART 1000. A unit thinks when `NextThink(+0x29D) + interval < clock` (strict), so the effective period is the interval plus at least one tick.
- Other loader keys: `UnitClass` -> type `+2` (CITIZEN 0, LIGHT_INFANTRY 1, HEAVY_INFANTRY 2, POLEMAN 3, MACEMAN 4, **ARCHER 5, CROSSBOW_MAN 6**, CAVALRY 7, **SIEGE_WEAPON 8**, CART 9, else 1: this names the classes behind `get_unit_range`), `Ranking` -> `+0x149` (KING 5, GENERAL 4, CAPTAIN 3, ARCHER 1, INFANTRY 0, CAVALRY 2; the reseed uses it: 4/5 -> 90), `Special` -> `+0x118` (NORMAL 84 types, MAIN 10, HORSE 7, ANIMAL 3, CART 3, AUTOBOW 2, one each of CANNON, FAUCONNEAU, CROSSBOW, BOMBARD, TREBUCHET, BATTERING_RAM, SEIGE_TOWER; the earlier "BodyShape" reading was this key), `BodyShape` -> `+0x10B` (all NORMAL, irrelevant), `RaceId` -> `+0x14D`.
- **Attack chance/defence:** `+0x2DF` (i16) reseeded by `0x511E70` (90 for ranking 4/5, 30 for class 5/6, else 50), `atkChance = ftol(+0x2DF × difficultyMul)` (`0x511F80`, multipliers set in `0x472EE0`), doubled when knock-down starts, set to 200 by the generals' winding-up branch; defence chance `0x512070` uses `DAT_A3CC90` (loaded once by `0x51C680`).
- `unit+0x2E` (byte): "can process in cut scene" flag, written by script built-in `0x4A` (propagated to the team), read by the CART handler. `+0x02A`/`+0x01A` have no unit-record reader or writer found (treat as padding). `unit+0x21D` = state index of `set_state` ("DEFAULT", "CAMP").

**Still open (Q4.10) after wave 2:** `FLEE` has no native code (resolved: scripts only); the `K` structure filter semantics; the bodies of the secondary task handlers of types 6-8 (`0x540C10`, `0x5425D0`, ... copy the same skeleton, not diffed line by line), `0x543C10`/`0x5442D0`/`0x544690` (siege crew move / RTS attack), `0x512070` body, `DAT_A3CC28`/`DAT_A3CC90` values, which operand is self in the citizen flee `atan`.

## 5. Go status (wave-2 update) and mapping
- **`internal/rules` (implemented [C]):** `combat.go`: `EnergyAttackCost`, `CanEnergyAttack`, `ScriptCanEnergyAttack`, `EnergyAttackFree`, `RushCost`/`CanRush`, the stability model, `FellLock`, `InvincibilityOnKnockdown`/`TickInvincibility`, `ChainAllowed`/`NextCombo`, `CommandPoints`, `ShiftAction`, `UnitRange(class, kind)`, `HitReactionAction`, `ThinkDue`/`StaggeredFirstThink`, `NativeAIType`. **`ai.go` (new):** `AIIDByName`, `AIRow` (`ScriptFile` -> unitAI row), `AIDispatchID`, `ParseScriptDuration`, `AttackReseed` (90/30/50), `AtkChance`, `KnockdownAtkSeed`, `HeroActionCost`/`HeroCanPay` (ENERGY_PT for heavy/rush), `FleeHasNativeCode = false`.
- **`internal/ai` (new, imports only `internal/rules`):** a `World` interface (units, tasks, modes, search, orders, RNG) so handlers are testable without the engine; `OrderQueue`/`Issue` (priority-sorted queue, deadlines, team propagation); `Dispatch`/`RouteTask`/`Update` (cadence + dispatcher); `melee.go` (types 1-5: engage, defence, `attackLight`/`attackHI`/`attackHG`/`attackSG`, circling roll); `archer.go` (types 6-7, `structureShooter` for the two EX archers); `siege.go` (types 8-10, 14); `civil.go` (citizen, cart, camp horse, pig, retreat, RTS move/attack); `push.go` (`PickSlot`, LARGE_WEAPON_PUSH). Not yet wired: `internal/engine` does not call `ai.Update`, so no live unit thinks.
- **Documented gaps (Go TODO comments):** type 2's own attack routine (`0x538340`, type 1's used), type 5 chain-step `p3`, task 6/10/18/19 bodies reuse the engage handlers, `0x5377B0` follow-distance preamble, `0x543C10`/`0x5442D0`/`0x544690`/`0x5450B0`/`0x544E50`, `0x512070` defence chance supplied by the engine, `DAT_A3CC28` reach, citizen flee operand order, IDLE order timeout, TURN timeout (1000 ms placeholder), the `K` filter. `internal/entities` holds the unit offsets and potion/ring/morale helpers (S06 §4.1). **Stand-up (i1):** `rules/standup.go` implements the real countdown (`StepDown`) and the request filter; the engine does not call it yet (earlier "not a countdown" note is obsolete).

### Original mapping (preview)
- `combat` package: pure functions `AttackPower(u)`, `ResolveMelee(att, def, ctx)`, `ResolveRanged(…)`, all with an explicit `Rules` struct holding the *effective* constants (`DEF_RAT = 0`, `DEX_DAM = 1`, `_B = _A`). An option flag `Rules.FixOriginalQuirks` defaults to **off** (parity), and turning it on lets a mod restore the file values.
- `ai` package (now `internal/ai`): `Dispatch(unit)` → per-type handler keyed by task id, mirroring §4. Target policies `NEAREST`, `WEAKEST`, `NEAREST_HIGH_PRIORITY`, `NEAREST_ARCHER` as strategy functions.

### 5.1 Go status of M9 (2026-12-09, commits 0cc3b1f and 4c08ad4; i3/i4 constants applied)
- **Implemented:** `internal/engine/combat_play.go` (a `combatSim` stepped on the 30 Hz tick in play mode) + `internal/rules/damage.go`. Melee: one hit event per swing at hit-script `StartTime` (radius `Range + weaponRange`, 3D sphere then horizontal cone, no vertical test, void if the attacker left the attack action); gates of `0x5048B0` (dead, untouchable actions, downed victims refuse 'A' hits, invincibility, hostility); block = victim action 0x2B/0x2D within +-`BLOCKANG`, no roll; damage `MeleeDamage` with `k1 = 10/11`, `k2`, pierce 0/20/40, instant-kill RNG draw, `F_ATTACK/F_DEFEND`, leader bonus; flinch only for attacker actions 0x1C/0x49; energy/rush 50% knock-down coin; stability and knock-down (`FellLock`, invincibility), stand-up via `rules.StepDown`; knock-back as force `(F, V)` held 100 ms on mass 60 (`F/600` m/s); arrows with body test, no friendly fire, same pierce table; death; hero attacks; hostility (same nation never, nation 0 hostile to all; in authored missions the live relation status set by scripts, i6/Q4.15) and tier = `Ranking`. Combat sounds are the action row `SOUND` columns posted at action start through `audio.System.PostActionSound` (S10 §3.3), not hit-script slots. AI is driven through `engine/ai_play.go` (`ai.Update`).
- **Formulas now [C] (were [S]/[H] in section 3):** attack power incl. weapon = P + S item damage, `k1` (player-global skill table: 10/11 for every attacker with no learned skill), `k2`, pierce thresholds 45/135 (random 50..100 for the 0x22 down attack), block rule, hit window, combat sound = the action row `SOUND`/`SOUND2` columns posted at action start by `0x50DB80` (S10 §3.3; the earlier "hit-script slot 4/5 sound" reading was wrong: `0x41B640` spawns particle emitters and its `SoundScriptName` is `none`), knock-down variants and `+0x2DF` bumps, `search_for_unit` filter set.
- **Mission diplomacy:** `set_relation_status` and `set_unit_nation` change combat hit eligibility, AI targeting and RTS orders during authored play. Allied units outside the player's nation remain outside player control. `set_nation_friendship` updates its own field. Map-populated play uses the default nation rules. `TestMissionDiplomacyUpdatesCombatAndTargeting` covers a truce, resumed combat and a unit changing sides.
- **Hero combo chain lookup (done, commit 6d5f8cc):** `engine/play.go` keeps a combo string (max 6 letters, `+0x227..`) and an accepted press letter (`A` light, `B` heavy); the next attack is the hero `STAND/ATTACK` action row whose `COMBO` equals the current string plus the queued letter (`nextComboRow`, `0x4367C0/0x438820`), looked up in the hero's own action table; a press during an attack is accepted only inside `START_TIME <= dt < END_TIME` and starts at `END_TIME`; no row, no clip, or too little EP for a heavy row's `ENERGY_PT` ends the chain; a hit, knock-down or death clears the string. `search_for_unit` now has a real host search (S08 §9; Q4.19). The earlier "pressed clip is replayed" shortcut is gone. Tests: `engine/combo_play_test.go`.
- **Remaining [H] / gaps (Q4.19–Q4.23, Q4.16–Q4.18):** combo level and EP consumption scaling, mounted knock-back scaling and vertical movement, knock-down variants, AI attack-chance bumps, knock direction sign, energy-attack posting and timing, and citizen flee direction.

## 6. Validation (Phase 4 checks, RT4.x in 00-plan §3.2)
- RT4.1: a damage table. With the debug overlay or `super_cheat_mode.sys`, record damage dealt and received by Joan (sword level known) against a known troop at Easy and Very hard. Compare with §3 using the effective constants.
- RT4.2: block frequency of enemies at each difficulty (expected 25/50/75/100%). **i4 correction:** there is no block roll in the hit path; `BLOCKPER` only sets how often the AI enters guard (0x2B/0x2D), so measure guard-entry frequency, not per-hit block frequency.
- RT4.3: an AI behavior log. Script a skirmish and record task transitions (via `get_curr_task` in a test `.sce`).

## 7. Open questions
Q2.2 / Q4.10 (engage/attack rules for all 15 families resolved, §4; remaining listed at the end of §4.3), Q4.12 (think-interval keys: resolved, §4.3), ~~Q2.27~~ (`ENERGY_PT` readers: §3.4), ~~Q2.28~~ (Gryphon ring inert), ~~Q2.26~~ (stand-up trigger: resolved by Ghidra i1, §3.4, `rules/standup.go`), Q2.4 (damage chain closed by i4 [C]; only the skill names behind `0x50D3D0` indices remain [S]), ~~Q2.5~~, ~~Q2.12~~, ~~Q4.6~~, ~~Q4.1~~, ~~Q4.2~~.
