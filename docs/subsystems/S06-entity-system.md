# S06 — Entity System (deep dive, milestone M6)

> Phase 4. Confidence: [C]/[S]/[H]/[?].

## 1. Containers [C] (names from the engine's init log; addresses = owner globals)
| Container | Global | Kind | Saved in `.SAV` section | Element record |
|-----------|--------|------|--------------------------|----------------|
| `unit_array` | `0xA47C08` | `DynArrayB` (slots + free list) | 13 | **0x432-byte unit record** + sub-records (§2) |
| `item_array` | `0xA460A0` | `DynArrayB`, polymorphic (class tag per element, virtual writer `+0x70`) | 10 | per item class |
| `throw_item_array` | `0xA48500` | `DynArrayB` | 12 | 0x6C-byte projectile record |
| `modify_item_array` | `0xA50530` | `DynArrayB` variant | 11 | [?] |
| `facility_array` | `0xA5D100` | `DynArrayB`, polymorphic (`+0x54`) | 9 | per facility class (gates, walls, towers, siege equipment [S]) |
| `place_array` | `0xA484D0` | `DynArrayB` | 8 | 0x1F6-byte place record + `u16` |
| `territory_array` | `0xA52940` | list | 18 | variable records |
| `nation_array` | `0xA57F80` | `DynArrayB` + header; **difficulty byte at `+0x42`** | 7 | 0x1545-byte nation record + optional `u16` lists |
| `world_array` | `0xA45F08` | `DynArrayB` | 3 | 0x92-byte world-node record + sub-lists |
| `news_array` | `0xA50020` | plain `DynArray` | 6 | 0x52-byte news record |
| `profile_array` | `0xA47CA8` | array | 14 | profile records (0x48 + 0x20 + …; same family as `Player.dat`) |
| `trigger_system` | `0xA5CCD0` | indexed list | 19 | trigger records |
Other runtime-only arrays (not saved): `water_array`, `water_wave_array`, `glowing_light_array`, `modify_light_array`, `animation_particle_effect_array`, `game_file_array`.

**Handles [C]:** objects are addressed by **1-based recno** (slot index). Deleted slots stay in the array (`put_short(0)` in saves) and their indices go onto the free list that is serialised with the array (S12 §3.2). **Recno stability and free-list order are part of the observable state**, through script variables such as `joan_recno` and through byte-exact saves (Q3.13).

## 2. Unit record (0x432 bytes) [C] offsets from code / [S]/[H] meanings
The same record is written to `.SAV` section 13 and to `Player.dat` (heroes persist between missions).

| Offset | Type | Meaning | Evidence |
|--------|------|---------|----------|
| `+0x000` | i16 | unit recno | compared with the main-character recno: the i16 at `0xA5B9E8`, i.e. field `+0x00` of the scenario/player controller struct (`.SAV` section 15, S12 §3.1). Docs write "`0xA5B9E8`" for that field |
| `+0x002` | i16 | nation id | side checks in damage and difficulty code |
| `+0x005` | ptr | current action/animation record (gives action `DAMAGE`) | attack power `0x5104F0` [S] |
| `+0x00E`, `+0x012` | f32 ×2 | **world position x, y** | `0x509E90` distance; Joan in the samples: 8951.0 / 8697.0 [C] use / [S] |
| `+0x016` | f32 | z / height component [S] | changed 2.0 → 1.5 between saves A and B |
| `+0x01A` | f32 | [?] animation/phase value (4.54 → 4.95) | diff |
| `+0x01E` | f32 | **heading, degrees** [S] | 260.0 → 283.6 between saves; matches the degree convention (doc 02 §9) |
| `+0x026` | i16 | **not the AI type [C, Ghidra h3 §0]**: the dispatcher `0x5467B0` switches on `record+0x26` of the **unitAI table record** (`0x484540(type+0x125)`), an id 1..15 derived from the `unitAI.res` entry *name* by `0x546520`; id 0 (HUMAN_HORSE only) falls to the `+0x299` script object. See S09 §4.0. The meaning of the unit record's own `+0x026` is not established; the AI id is looked up from the type (`+0x125`) | AI dispatcher `0x5467B0` |
| `+0x02A`, `+0x118`, `+0x151`, `+0x1CD` | u32 | **game-clock timestamps**: `+0x118` HP-regen stamp (every `RECOV_HP` ms: `HP += max(1.0, defense·DEF_HP_R)`), `+0x151` EP-regen stamp (every `RECOV_T` ms, also reset when an energy attack is paid), `+0x1CD` stability-regen stamp (1000 ms) [C]; `+0x02A` [?] (all advance by the same 7,360 between A and B; the clock is `0xA500BA`; h3 §6: every instruction hit on `[reg+0x2A]` / `[reg+0x1A]` belongs to other record kinds, so `+0x02A` and `+0x01A` have no unit-record reader or writer: treat as unused padding) | diff; `0x52C490`, `0x437910` |
| `+0x02E` | u8 | **"can process in cut scene" flag** [S, h3 §6]: written by script built-in `0x4A` (`0x653640`; value propagated to every living member of the unit's team, recno 0 = all units), read by the CART AI handler (a cart with `+0x2E == 0` does not think while the cut-scene global `0x4301C0+0x744` is set); default 0 | diff, h3 |
| `+0x33`, `+0x335` | ptr | optional sub-objects (saved as `rec[0x58]` / `put_short`) | `0x47DBE0` |
| `+0x120`, `+0x135` | i32 | state flag; **current HP** | instant kill and critical-kill tests |
| `+0x126` | i32 | **experience (XP)**; increased by the add-XP routine, which also feeds RTS command points | `0x5229A0` [C] |
| `+0x139` | i32 | **HP mirror**: potion code sets it equal to the new HP (`0x50B4F0`); **not max HP** (Ghidra g5 correction; equals max in fresh saves only because HP is full) [C] | `0x50B4F0` |
| `+0x13D` | i32 | max HP used by the `INDANGER` test (`HP / +0x13D < 0.2`, `0x4FD980`); real max HP is `0x523320` [C] (60 for Joan at the start of mission 2) | `0x4FD980` |
| `+0x145`, `+0x149` | i32 | **energy** (`EGATK_MP` tested against `+0x145`), max energy [S] (30 / 30) | `0x43ACB0`, `0x43A7D0` |
| `+0x159` | i16 | defense stat (+ hero bonus[5] → `0x5238C0`) | damage formula |
| `+0x15B` | i16 | leadership | leader damage bonus |
| `+0x15D` | i16 | armour level | damage formula |
| `+0x163` | i16 | morale 0..100; written only through set-morale `0x4FE8C0` (§3.1 morale rules) [C] | damage formula |
| `+0x022` | i32 | unit "group/size" counter; `> 1` selects the larger arrival radius and the player-side speed tweaks [H] | `0x545EA0`, `0x4BE770`, `0x52DAA0` |
| `+0x031` / `+0x037` | i16 | team id (0 = none) / team leader recno (self = leader). `+0x033` (leader only) = member list: `+2` u8 count, `+3` i16 recnos, `+0x38..+0x54` formation state [C] | `0x661340`, `0x4216D0` |
| `+0x03B` | i16 | unit-type id → type record `0x42D0A0` (`+2` class 1..8, `+4` name, `+0x118` kind, `+0x120` flag, `+0x121` AI think interval ms, `+0x125` AI id, `+0x1AD` slot count) [C] | many |
| `+0x102` | i16 | AI-controlled flag (0 on the main character = player control; also gates the `AI_MOVE` speed factor) [C] | `0x49D810`, `0x52DAA0` |
| `+0x104` | i32 | **unit tier/class** (byte offset `+0x104`; S09 earlier wrote it as `+0x82`, a `short*` index): `>= 3` equipment-driven auto-heal, `>= 4` knock-down invincibility (`INVC_DUR`) [C] | `0x4FD980`, `0x501190` |
| `+0x114` | i32 | HP-regen enable (−1 disables) [C] | `0x52C490` |
| `+0x157` | i16 | dexterity (speed bonus, S07 §4.0) [C] | `0x52DAA0` |
| `+0x1B4` | u8 | critical-hit flag (player) | ×2 damage |
| `+0x1B5`, `+0x1B7` | i16 | criticals dealt, critical kills (statistics) | `0x509950` |
| `+0x1C1` | ptr | **equipment/inventory object** (non-zero for heroes) → equipment sub-records in saves | `0x47DBE0`, `0x4C9880` |
| `+0x1BC`, `+0x1BE` | ptr | arrays of the unit's slaved units [C] | `0x64F320` |
| `+0x1CB` | i16 | **stability (balance) meter 0..100** (set via `0x4FEA80`: <0 → 0, >100 → 100); at 0 the unit is knocked down (S09 §3.4) [C] | `0x75D540`, `0x52C490` |
| `+0x1D1` | i32 | knock-down lock: `DAT_A3CC88/5 + rand(DAT_A3CC88)` (`FELL_DUR` 2500: 500..2999) set only in `0x501190` when entering 0x40/0x41/0x42/0x4E; read only there (a new action request, DIE included, is **discarded iff `+0x1D1 > 0 && unit != mainChar && unit+0x102 != 0`**); cleared only by a landed DOWN attack (`0x75DE87`); **no decrement exists**, real stand-up trigger unresolved (S09 §3.4) [C]/[U] | `0x501190`, `0x75D540` |
| `+0x1DD` | i32 | invincibility timer in ms (raised to at least `INVC_DUR` on knock-down when tier `+0x104 >= 4`; decremented by the frame delta `DAT_00A500BE` in `0x52C490`; > 0 blocks normal hits except DOWN attack 0x22) [C] | `0x501190`, `0x52C490` |
| `+0x1E6` | i32 | hard-control flag (skips AI) [C] | `0x49D810` |
| `+0x1E1` | u8 | "down attack taken" flag [C] | `0x75D540` |
| `+0x1F5`, `+0x1F9` | i16 | summoner / summoned recno links (death cascade) [C] | `0x64F320` |
| `+0x20F` | u32 | climb/idle timestamp (compared with `CLB_IDLE`) | `0x500BA0` |
| `+0x215` | i16 | **current action id** (selects the skill factor `k1`) | `0x510750` |
| `+0x23F` / `+0x247` / `+0x299` / `+0x29D` | i32 / i16 / ptr / u32 | energy-attack lockout / force-think-every-tick flag / script-object fallback for non-native AI types / next AI think stamp (`clock + random(500)` first) [C] | `0x437910`, `0x49D810` |
| `+0x2A1` | ptr | **order queue object** (0x3E bytes, count at `+0x0C`; saved if non-zero); pending orders suppress AI [C] | `0x47DBE0`, `0x661340`, `0x49D810` |
| `+0x2A5`, `+0x2AA/+0x2AE/+0x2B2` | i32 | current task id (0 = inherit leader's) and task params 1..3 (target recno / place / x,y,z) [C] | `0x652190`, `0x6520D0` |
| `+0x2D7`, `+0x2E3` | i16 | current target recno / last attacker recno [C] | `0x75D540` |
| `+0x380/+0x384/+0x388` | i32 | **crew side [C, h3 §6]:** crew slot index / engine recno / second slot index (−1 = none) | `0x535020`, `0x64F320` |
| `+0x2A5…+0x2C3` | mixed | [?] remaining order/target state; changed between A and B (`+0x2A5` 0 → 10, `+0x2A9` 0 → 2817, `+0x2AE` 0 → 90, `+0x2C3` 1 → 0) | diff |
| `+0x2DF` | i16 | **AI attack chance seed** (re-drawn by `0x511E70`: 90 if type ranking `+0x149` is 4/5, 30 for class 5/6, else 50; `atkChance = ftol(+0x2DF × difficultyMul)` in `0x511F80`; doubled when knock-down starts; set to 200 by the generals' winding-up branch; S09 §4.3) | `0x535C20` [C] |
| `+0x378`, `+0x37C` | ptr | two per-unit-type arrays of K longs (K = type `+0x1AD` slot count; 0 in all samples). **On an engine (siege) unit [C, h3 §6]:** `+0x378` crew slot occupants (i32 array), `+0x37C` slot reservations, `+0x38C` (i16) crew-slot-present flag, `+0x1BC` second occupant array | `0x47DBE0`, `0x656BB0` |
| `+0x21D` | i16 | AI state index set by `0x65C050` (`set_state`: `"DEFAULT"`, `"CAMP"` for citizens, pigs, carts) [C, h3] | `0x65C050` |
### 2.1 Unit-type record (from `unit/unit.res`, loader `0x525080`, 0x203 bytes) [C, Ghidra h3]
`+2` `UnitClass` (CITIZEN 0, LIGHT_INFANTRY 1, HEAVY_INFANTRY 2, POLEMAN 3, MACEMAN 4, **ARCHER 5, CROSSBOW_MAN 6**, CAVALRY 7, **SIEGE_WEAPON 8**, CART 9, else 1); `+4` name; `+0x10B` `BodyShape` (all NORMAL); `+0x118` the `Special` key (NORMAL, MAIN, HORSE, ANIMAL, CART, AUTOBOW, CANNON, FAUCONNEAU, CROSSBOW, BOMBARD, TREBUCHET, BATTERING_RAM, SEIGE_TOWER; g5's "BodyShape" list was this key); **`+0x121` `ScriptDuration`** (AI think interval ms: 250 / 500 / 1000 / 8000 in shipped data); **`+0x125` `ScriptFile`** (unitAI row, 0 for `NONE` or a name without `.`); `+0x149` `Ranking` (KING 5, GENERAL 4, CAPTAIN 3, ARCHER 1, INFANTRY 0, CAVALRY 2); `+0x14B/+0x14D` race ids; `+0x1AD..+0x1BD` siege crew slot arrays (count, position vectors, facings, kind flags 1 = pusher M / 2 = operator F, animation words). The `ScriptFile`/`ScriptDuration` pair is read positionally (`... ScriptFile, ScriptDuration, Ranking, Title, KingdomId, RaceId ...`).
**Action record** (list at `unit+0x2F1`, count `+0x2C`, getter `0x4168D0`): `+0` animation code, `+4` action id, `+0x10/+0x14` combo/weapon keys, **`+0x18` `ENERGY_PT`**, charged by the hero controllers for heavy "B" attacks and RUSH (S09 §3.4); Joan's combo rows pay 5, ENGATK rows list 10 (not charged), DOWNATK 0.

**Phase 4B diff method:** Joan's record (recno 135) in `Mission2-AutoSave.SAV` vs `joan0000.SAV`, parsed through the validated section-13 schema (spike `sav`, diagnostic `TestDiffMainCharacter`, `DIAG=1`). Joan did not move between the two saves (x, y identical), so movement fields beyond heading are still [?]. **RT4.6** (a save after walking) will pin velocity and state fields.

Stale pointer fields (`+0x5`, `+0x1C1`, `+0x2A1`, …) are written raw. The Go codec keeps their bytes (S12 §3.3).

## 3. Identity and data binding [S]
- Codes (`JOAN_OF_ARC`, `ENGLISH_ARCHER`) map to unit definitions in `unit\unit.res` (RES38 property text) and to their `ANIMATE` action tables; `.uni` placements give `UnitFile`, kingdom, group, task, range, treasure and level.
- Teams: `Group` in `.uni` plus `set_unit_team`; a team leader (`0x4216D0` returns it) drives `FOLLOW_UNIT`/`IDLE` behavior and the leader damage bonus.
- Nations: `NATION` table (`FRENCH`, `ENGLISH`, third side; troop prefixes `B_`/`M_` = Burgundian/Mercenary [S]); hostility via `0x4B6860` and `set_nation_friendship`/`set_relation_status`.

## 3.1 Items, consumables and enhancers (Phase 4B wrap-up, Q2.19) [C] data / [C] combine rules
**Source:** `item\item.res` (RES38, 250 `Key : value` definitions; also `sellitem.res`, `dropitem.res`). Classes: `WEAPON` (≈140, by `ItemType`: right/left/two-hand, range, crossbow, arrows, bolts, cannonball, rock), `MISSION` (26 + 11 letters), `ARMOR` (12), `GOLD` (10), `POTION` (19), `ENHANCER` (7 gemstones, 6 amulets, 5 rings), `CROSS` (5), `TERRAIN` (1). Common fields: `Width`/`Height` (inventory cells), `Weight`, `Quantity`/`MaxQuantity` (stacking), `Price`, `Damage`, `IncDamage`, `MinLevel`/`MaxLevel`, `Defense`, `Duration`, `Pickable`, `UsableUnit`, `Sound`, `MessageName` (plural-aware message template).

**Consumables (`POTION`)** [S] from data descriptions:

| `ItemType` | Effect | Amount |
|------------|--------|--------|
| Red Potion | restore HP | `Damage` (bread 50/100, fish 200, medium red 150, big red 300, meat 9999 = full) |
| Blue Potion | restore EP | `Damage` (apple 50) |
| All Potion | restore HP and EP | full (`CHICKEN`, 9999) |
| Green / Yellow Potion | **inert in code [SI]**: the use paths (`0x6D8AC0`, `0x43B990`, `0x4FD980`) handle only sub-types 0x15 Red, 0x17 Blue, 0x19 All; 0x16/0x18 have no handler, `Damage` 50 is unused | Ghidra g5 Q2.19 |

`UseImmediately: 1` (`IM_CHICKEN`) applies the effect on pickup.

**Potion use [C] (Ghidra g5):** `ITEMTYPE` rows order R, G, B, Y, A = codes 0x15..0x19. Amount = item record `+0x4E` (`Damage`). Red `0x50B4F0`: `HP = min(maxHP, HP + v)` and sets `+0x139` to the new HP; the overflow `v − applied` goes, for a non-leader user (`+0x33 == 0`), repeatedly to the living teammate of its leader with the lowest HP fraction below max; for a leader every living member gets `v/2` (capped). Blue `0x50BA00` does the same on EP (`0x4FE5D0`, cap `0x523700`); All `0x50BCD0` does both (HP overflow redistribution, EP `v/2` to everyone). Not consumed when the user is dead (unless forced) or when `param_4 == 0` and the stat is full; from the inventory Red/All pass 1 (consumed at full HP), Blue passes 0 (refused at full EP). **AI auto-heal `0x4FD980`:** skipped for the player-controlled main character (unless controller mode `0xA5B9F8 == 4`); trigger `HP/+0x13D < INDANGER (0.2)`; picks the Red potion with the smallest `|v − missingHP|`, else All; plays `spiritual.txt`; needs equipment slots `+0x16`/`+0x1A` populated and tier `+0x104 >= 3`.

**Enhancers (gems, amulets, rings)** carry `AdditionalEffectType`, `AdditionalEffectValue` (V), `AdditionalEffectIncValue` (I) and rings also `EffectiveRequirementType`/`Value`. The effect name → index table is `0x4A45F0` [C]. **These indices are exactly the `upgradeBonus[n]` used by the combat formulas (S09 §3).** Per item: **value = V + (itemLevel − MinLevel) × I** (`0x4A4200`). Totals over the equipped slots (two enhancer slots plus the main weapon's socket) are computed by `0x497E10` [C]:

| Index | Effect | Combine rule | Shipped items (V / I) |
|-------|--------|--------------|------------------------|
| 1 | MAX_HIT_POINT | add | (ring requirements) |
| 2 | MAX_ENERGY_POINT | add | — |
| 3 | STRENGTH | add | Warrior amulet 10 / 5 |
| 4 | DEXTERITY | add | Citrine amulet 10 / 5 |
| 5 | DEFENSE | add | YHWH amulet 10 / 5 |
| 6 | LEADERSHIP | add | Antiquelis amulet 10 / 5 |
| 7 | WEAPON_DAMAGE (%) | compound: `c += (c+100)·v/100` | Quartz 20 / 10 |
| 8 | WEAPON_DAMAGE_MULTIPLIER (%) | compound | Tiger 10 / 5 |
| 9 | REDUCE_MELEE_DAMAGE_SUSTAINED (%) | diminishing: `c += (100−c)·v/100` | Diamond 15 / 5 |
| 10 | ARROW_DEFLECT_OFF (%) | compound | Malachite 20 / 10 |
| 11–15 | A / B / JUMP_B / RUSH / DOWN attack damage (%) | compound | Blood (B) 20 / 5 |
| 16 | RANGE_DISTANCE (%) | compound | Black Star 20 / 5 |
| 17 | RATE_OF_FIRE (%) | compound | Alexandrite 80 / 20 |
| 18 | MORALE_BASE | max | Living God amulet 25 / 5 |
| 19 | MORALE_DROP | starts at 100; flag-like [?] | Gryphon ring 0 / 0 |
| 20 | FATAL_KILL (%) | add | Dragon ring 5 |
| 21 | EP_CONSUME (%) | starts at 100; multiply `c·v/100` | Yahve ring 30 |
| 22 | DAMAGE_SUSTAINED (%) | diminishing | Holy ring 20 |
| 23 | TROOP_SIZE (%) | compound | Empire ring 25 |

**Ring requirement check [C] (`0x4A42F0`, called from `0x497E10`).** Each enhancer has 16-byte requirement entries `{type, V, I, flag}` (item `+0x249`, count `+0x245`, loader `0x4A0160` from `EffectiveRequirementType/Value/IncValue` plus a flag word): **`BELOW` → 0, `OVER` → 1** (the string at `0x9D41E0` is `"OVER"`, not ABOVE). Threshold `thr = V + (itemLevel − MinLevel)·I`. Types: 1 HP (`HP` vs `maxHP·thr/100`), 2 EP (`EP` vs `maxEP·thr/100`), 3 STR (`0x5237E0`), 4 DEX (`0x523860`), 5 DEF (`0x5238C0`), 6 LEADERSHIP (`0x523920`), 0x12 morale (`0x5103C0`), raw values vs `thr`. **BELOW: the effect is active only while current ≤ thr; OVER: only while current ≥ thr**; all entries must pass (so "off once HP over 50" = BELOW). **It applies only to carried (inventory) enhancer instances**, not to the two equipped slots or the weapon socket: `0x497E10` first combines the equipped slots and the socket with no requirement check, then the carried instances, counting for each item type only its best level (an instance is skipped if another with the same type id has a higher level, or equal level and a higher index) and applying `0x4A42F0`. Combine rules in the table above are unchanged.

**Morale enhancers [C] (`0x4FE8C0` set-morale):** if `new < morale(+0x163)` and the unit has a team with a leader with equipment: `drop = 0x497E10(0x13)` (MORALE_DROP: starts at 100, returns 0 as soon as any active enhancer has a non-zero value) and **if `drop == 0` the call returns with no change** (a non-zero MORALE_DROP value blocks all drops); `floor = 0x497E10(0x12)` (MORALE_BASE, rule max, default 0); if `floor < morale` return unchanged; if `new < floor` then `morale = floor`; else `morale = clamp(new, 0, 100)`. **Resolved [C, Ghidra h3 §5, §8.3]:** the shipped Gryphon ring (`RG_GRYPHON`: `MORALE_DROP`, V 0, I 0) is **inert**: case 0x13 of `0x497E10` returns 0 only when an active value is non-zero (both the equipped and inventory-enhancer loops), so it leaves 100 and **does not block drops** in the shipped data (the description is aspirational). The call passes the unit's own `+0x1C1` object while the guard tests the leader's; every unit allocates an equipment object (`0x4F8550`), so there is no null path. In the literal code, with MORALE_BASE 0 and morale > 0 the `base < morale` early return makes morale drops no-ops for every unit whose leader has equipment.

**Crosses** socket into Joan's Saint-Catherine-de-Fierbois sword as a chain: `CombineItem` + cross → `ResultItem` (`JOAN_SWORD_LV10` → `…A` (Dex +10) → `…B` (Leadership +10) → `…C` (Str +10) → `…D` (Def +10) → `…E` (all attack +10%)) [C] data.

## 4. Go mapping (preview)
A generic `SlotArray[T]` that reproduces recno slots, the deleted state and free-list order exactly (needed for saves and scripts), with typed views on top. Unit state: an idiomatic struct plus the `retail [0x432]byte` shadow (S12 §7).

## 4.1 Go status (wave-2 update)
`internal/entities/unit.go` has typed offset constants from the Ghidra field map (`UnitOffTier` 0x104, `UnitOffHPMirror` 0x139 with `UnitOffMaxHP` kept as a deprecated alias, `UnitOffStability` 0x1CB, and others). `internal/entities/combat.go` implements `PotionHasHandler` (Red/Blue/All only), the `BELOW`/`OVER` `Requirement` check, `SelectCarriedEnhancers` (best-level-per-type rule of `0x497E10`) and `SetMorale` (`0x4FE8C0`); `item.go`'s combine makes MORALE_DROP a zeroing protection flag (so the Gryphon ring with V 0 stays inert). `internal/rules/ai.go` carries the data-side AI helpers of §2.1 (`AIRow`, `AIIDByName`, `ParseScriptDuration`, `AttackReseed`, `HeroActionCost`) and `internal/ai` the handlers (S09 §5). **TODO:** parsing `ScriptFile`/`ScriptDuration`/`Ranking`/`UnitClass` into the unit-type definition and the unit's `+0x2DF`/`+0x2A5` fields from live data; wiring the requirement check and carried-enhancer selection into the live `0x497E10` totals, the potion use handlers (HP/EP application and team overflow), the `+0x1D1` lock (modelled as clip end, not a countdown); `+0x02A`, `+0x01A` stay in `Raw`, `+0x02E` is a plain flag.

**Population note (i8, doc 10 Q4.24) [C]:** recnos come from the dynamic array add `0x5857A0` (pop the last freed slot, else `count+1`). A mission start creates the `.UNI` units of every node first (`0x51DFC0`, file order, recnos 1..N; every spawned unit gets `+0x102 = 1`, `Group` -> `+0x31`, `Kingdom` -> `+2`, `HD` -> `+0x1A`/`+0x1E`), then the script's `init{}` continues at N+1 (S1L1: 71 map units, Joan 72, Jean 73). `load_unit` returns 0 on a new game and, in later missions, restores the hero and one new unit per saved follower from the carry-over table. Go: `unitsHost.SeedMission` (`engine/units_host.go`), covered by `engine/population_test.go`.

## 5. Open questions & M6 implementation status
- **M6 implemented:** `internal/entities` (`SlotArray[T]` with 1-based recno, LIFO free list, `0xEEEEEEEE` poison filler, zeroed deleted slots; `Unit` with typed S06 §2 fields + `0x432` raw shadow + `UnitTypeTable`; `Equipment`/`Container` with fixed dimensions `(1,4,1)`/`(1,6,8)`/`(1,6,4)`; `Item` with class extra-size map and S06 §3.1 enhancer combine rules; `Facility`, `Nation`, `Place`, `Projectile`, `WorldEntities`), `internal/savecompat` bootstrap (record-mode primitives, `.SAV` header + 20-section splitter, full parse+marshal DTOs for sections 7, 9, 10, 13), and `internal/engine/snapshot_entities.go` live ↔ snapshot mappers.
- **Questions:** ~~Q3.10~~ (resolved: container dimensions, S12 §3.5), ~~Q3.13~~ (resolved: LIFO free list + `0xEEEEEEEE`), Q4.5 (in progress: known S06 §2 fields typed and synced; remaining unknown bytes preserved verbatim in `Unit.Raw` shadow and grow with M7/M9/M12).
