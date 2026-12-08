# S09 — Combat and Native AI (deep dive, milestone M9)

> Phase 4. Confidence: [C]/[S]/[H]/[?]. Formulas are described in implementation-independent prose (no decompiled code). Constants are cited by their `GAMEPLAY.RES` key **and the in-memory type the engine actually uses**.
> Code anchors are for re-verification only.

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

**Dead constants [C]** (written by the loader, never read anywhere): `HATK_MP`, `COM_LIM`, `COM_TIME`, `COM_CONS`. The commented "command point consumption" mechanic therefore does not exist in the shipped build (`MAX_COM` *is* used, see S03 §4).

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
| Knock-down | `T_FALLF`, `V_FALLF`, `F_FALLR`, `ARR_FALL`, `DEF_FALL` | [S] (doc 03 §8) |
| Post-knock-down protection | `INVC_DUR` 6000: in `0x501190`, when the unit enters a fall/knock-down state (`+0x82` > 3), its invincibility timer `+0x1DD` is raised to at least 6000 | [C] / [S] unit = ms |
| Attributes → stats | `HP_PER` 4, `STR_PER` 1, … used in `0x50D640` | [C] |
| Experience sharing | `MEM_EXP`/`LD_EXP` 0.4 and `MAX_COM` used in `0x5229A0` (XP award) | [C] users |
| Kill XP | `EP_NOR`/`EP_CAP`/`EP_GEN`, `CRITEXP` | [S] (6 / 15 / 30; ×3 for a critical kill) |
| Energy attack cost | `EGATK_MP` 40: `0x43ACB0` refuses the energy attack when energy `+0x145` < 40; `0x43A7D0` subtracts 40 (`0x4FE5D0`). **`EGATK_HP` (20) is loaded but never read (dead).** Per-action `ENERGY_PT` remains a separate (S04) cost [S] | [C] (Q2.5 mostly resolved) |
| Chain/combo window | `CHAINPRO` 200 (`/1000`), §3.2 step 6 | [C] |
| After-climb idle | `CLB_IDLE` 20: `0x500BA0`/`0x518B90` compare `unit+0x20F + CLB_IDLE` with the game clock `0xA500BA`. The comment's default was 1000, so the unit is probably ticks, not ms | [C] users / [H] unit |

## 4. Native AI architecture [C] structure / [S] behavior
The unit-type AI scripts are stubs (`unitAI.res`). The logic they once contained lives in C++ with the same structure:

```
per tick, for each AI-controlled unit
  0x5467B0: switch on unit AI type (unit+0x26) = 1..18 (HUMAN_LIGHT_GENERAL, PIG, HUMAN_ARCHER, HUMAN_LIGHT_INFANTRY,
            HUMAN_HEAVY_GENERAL, HUMAN_CANNON, HUMAN_HORSE, ARCHER_GEN, HUMAN_HEAVY_INFANTRY, CAMP_HORSE, CITIZEN,
            SPECIAL_GENERAL, HUMAN_TREBUCHET, ARCHER_EX_GEN, AUTOBOW, HUMAN_ARCHER_EX, BATTERRAM, CART; unitAI.res order [S])
    → per-type handler (0x531F90 … 0x533920+):
        set default target policy "NEAREST" (script built-in set_unit_attack_behaviour, called natively)
        if unit is attacked / dead → special handling
        switch on current task (get_curr_task):
```

| Task id [C] | Name [C] | Handler (type 1 example) |
|-------------|----------|--------------------------|
| 0 | (none) / `SPECIAL` | general engage handler `0x534090` |
| 1 | `ATTACK_PLACE` | `0x534090` |
| 2 | `ATTACK_UNIT` | (type-specific) |
| 3 | `RECRUIT_TROOP` | `0x534880` (group handler for 3–6) |
| 4 | `HELP_TROOP` | `0x534880` |
| 5 | `FLEE` | `0x534880` |
| 6 | `DEFEND_PLACE` | `0x534880` |
| 7 | `IDLE` | follow own leader if one exists (`0x5377B0`), else `0x534090` |
| 8 | `TOWER_ATTACK` | (type-specific) |
| 9 | `SCOUT` | `0x534090` |
| 10 | `FOLLOW_UNIT` | as 7 |
| 11 | `RETREAT` | `0x545D50` |
| 12 | `RTS_MOVE_TO` | `0x545EA0` |
| 13 | `RTS_ATTACK_UNIT` | `0x535870` |
| 14 | `APPROACH_PLACE` | `0x546050` |
| 15 | `LARGE_WEAPON_PUSH` | `0x535020` |
| 17 | `RTS_ATTACK_ITEM` | `0x535A20` |
| 18 | `DEFEND_UNIT` | `0x534090` |
| 19 | (internal) | `0x535E30` |
| 101–105 | internal sub-states | post-processing branch |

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

**Still open (Q4.10):**
- the unit-class names behind type `+2` (5, 6, 8) and type field `+0x149`;
- the `SHIFT` direction codes;
- `get_unit_range` kinds 1–3;
- the type-specific handlers (2 `ATTACK_UNIT`, 8 `TOWER_ATTACK`), the RTS handlers, `RETREAT` (`0x545D50`) and `FLEE`;
- the AI update cadence (per tick, or throttled by order timeouts).

## 5. Go mapping (preview)
- `combat` package: pure functions `AttackPower(u)`, `ResolveMelee(att, def, ctx)`, `ResolveRanged(…)`, all with an explicit `Rules` struct holding the *effective* constants (`DEF_RAT = 0`, `DEX_DAM = 1`, `_B = _A`). An option flag `Rules.FixOriginalQuirks` defaults to **off** (parity), and turning it on lets a mod restore the file values.
- `ai` package: `Dispatch(unit)` → per-type behavior tree keyed by task id, mirroring §4. Target policies `NEAREST`, `WEAKEST`, `NEAREST_HIGH_PRIORITY`, `NEAREST_ARCHER` as strategy functions.

## 6. Validation (Phase 4 checks, RT4.x in 00-plan §3.2)
- RT4.1: a damage table. With the debug overlay or `super_cheat_mode.sys`, record damage dealt and received by Joan (sword level known) against a known troop at Easy and Very hard. Compare with §3 using the effective constants.
- RT4.2: block frequency of enemies at each difficulty (expected 25/50/75/100%).
- RT4.3: an AI behavior log. Script a skirmish and record task transitions (via `get_curr_task` in a test `.sce`).

## 7. Open questions
Q2.2 (engage/attack rules resolved, §4.1; remaining handlers: Q4.10), Q2.4 (answered, §3; only the skill names behind `0x50D3D0` indices remain [S]), Q2.5 (mostly resolved, §3.4), Q2.12 (`BLOCKANG`, `INVC_DUR`, `CLB_IDLE`, `CHAINPRO` resolved; knock-down constants remain), ~~Q4.1~~ (resolved, §3.3), ~~Q4.2~~ (resolved, §3.2).
