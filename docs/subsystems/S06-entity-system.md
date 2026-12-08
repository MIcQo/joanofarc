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
| `+0x026` | i16 | **AI type** 1…18 | AI dispatcher `0x5467B0` |
| `+0x02A`, `+0x118`, `+0x151`, `+0x1CD` | u32 | **game-clock timestamps** [S] (all advance by the same 7,360 between A and B; the clock is `0xA500BA`) | diff |
| `+0x02E` | u8 | [?] (0 → 1) | diff |
| `+0x33`, `+0x335` | ptr | optional sub-objects (saved as `rec[0x58]` / `put_short`) | `0x47DBE0` |
| `+0x120`, `+0x135` | i32 | state flag; **current HP** | instant kill and critical-kill tests |
| `+0x126` | i32 | **experience (XP)**; increased by the add-XP routine, which also feeds RTS command points | `0x5229A0` [C] |
| `+0x139`, `+0x13D` | i32 | max HP, base max HP [S] (60 / 60 / 60 for Joan at the start of mission 2) | value pattern |
| `+0x145`, `+0x149` | i32 | **energy** (`EGATK_MP` tested against `+0x145`), max energy [S] (30 / 30) | `0x43ACB0`, `0x43A7D0` |
| `+0x159` | i16 | defense stat (+ hero bonus[5] → `0x5238C0`) | damage formula |
| `+0x15B` | i16 | leadership | leader damage bonus |
| `+0x15D` | i16 | armour level | damage formula |
| `+0x163` | i16 | morale | damage formula |
| `+0x1B4` | u8 | critical-hit flag (player) | ×2 damage |
| `+0x1B5`, `+0x1B7` | i16 | criticals dealt, critical kills (statistics) | `0x509950` |
| `+0x1C1` | ptr | **equipment/inventory object** (non-zero for heroes) → equipment sub-records in saves | `0x47DBE0`, `0x4C9880` |
| `+0x1DD` | i32 | invincibility timer (raised to `INVC_DUR` on knock-down) | `0x501190` |
| `+0x20F` | u32 | climb/idle timestamp (compared with `CLB_IDLE`) | `0x500BA0` |
| `+0x215` | i16 | **current action id** (selects the skill factor `k1`) | `0x510750` |
| `+0x2A1` | ptr | optional extra sub-object (saved if non-zero) | `0x47DBE0` |
| `+0x2A5…+0x2C3` | mixed | [?] order/target state; changed between A and B (`+0x2A5` 0 → 10, `+0x2A9` 0 → 2817, `+0x2AE` 0 → 90, `+0x2C3` 1 → 0) | diff |
| `+0x2DF` | i16 | **AI attack chance** in % (re-drawn from 50/30/90 by `0x511E70`, scaled by `_A` in `0x511F80`; S09 §4.1) | `0x535C20` [C] |
| `+0x378`, `+0x37C` | ptr | two per-unit-type arrays of K longs (K from the type table `+0x1AD`; 0 in all samples) | `0x47DBE0` |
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
| Green / Yellow Potion | [?] no description; `Damage` 50 | Q2.19 remainder |

`UseImmediately: 1` (`IM_CHICKEN`) applies the effect on pickup.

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

Ring requirements (`MAX_HIT_POINT` 50, `LEADERSHIP` 50, `MAX_ENERGY_POINT` …) switch the effect off "once HP/EP/… are over" the threshold according to the descriptions [S]. The check itself was not located (Q2.19 remainder).

**Crosses** socket into Joan's Saint-Catherine-de-Fierbois sword as a chain: `CombineItem` + cross → `ResultItem` (`JOAN_SWORD_LV10` → `…A` (Dex +10) → `…B` (Leadership +10) → `…C` (Str +10) → `…D` (Def +10) → `…E` (all attack +10%)) [C] data.

## 4. Go mapping (preview)
A generic `SlotArray[T]` that reproduces recno slots, the deleted state and free-list order exactly (needed for saves and scripts), with typed views on top. Unit state: an idiomatic struct plus the `retail [0x432]byte` shadow (S12 §7).

## 5. Open questions & M6 implementation status
- **M6 implemented:** `internal/entities` (`SlotArray[T]` with 1-based recno, LIFO free list, `0xEEEEEEEE` poison filler, zeroed deleted slots; `Unit` with typed S06 §2 fields + `0x432` raw shadow + `UnitTypeTable`; `Equipment`/`Container` with fixed dimensions `(1,4,1)`/`(1,6,8)`/`(1,6,4)`; `Item` with class extra-size map and S06 §3.1 enhancer combine rules; `Facility`, `Nation`, `Place`, `Projectile`, `WorldEntities`), `internal/savecompat` bootstrap (record-mode primitives, `.SAV` header + 20-section splitter, full parse+marshal DTOs for sections 7, 9, 10, 13), and `internal/engine/snapshot_entities.go` live ↔ snapshot mappers.
- **Questions:** ~~Q3.10~~ (resolved: container dimensions, S12 §3.5), ~~Q3.13~~ (resolved: LIFO free list + `0xEEEEEEEE`), Q4.5 (in progress: known S06 §2 fields typed and synced; remaining unknown bytes preserved verbatim in `Unit.Raw` shadow and grow with M7/M9/M12).
