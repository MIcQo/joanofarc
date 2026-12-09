# 05 — Gameplay Mechanics (Phase 4)

> Status: **Phase 4 draft, pending review.** Confidence: [C]/[S]/[H]/[?]. Implementation-independent descriptions. The authoritative detail is in the deep dives S03 (input/camera), S06 (entities), S08 (scripting), S09 (combat/AI) and S12 (saves).
> **Parity principle:** the Go port reproduces the *effective* behavior of the shipped executable, including its data-loading quirks (§2). Clean-ups are opt-in and off by default.

## 1. Player controls [C] data / [S] behavior
Three binding schemes from `DEFAULTK` (keyboard K, joypad J, keyboard + mouse FPS); **FPS is the default** (CONFIG `+0x6B` = 3). Defaults: FPS W/A/S/D move and strafe, Shift walk, mouse 1/2 light/heavy; K arrows move, Q/W light/heavy, E defend, S energy; Space jump, R interact, Z ranged-mode toggle, F2 Action/RTS toggle, 1–8 hero selection and commands, F3/F4 HP/EP items, F5/F6 quick save/load. Remappable; persisted in `CONFIG.DAT` [S]. Details: S03. **Control model [C] (Ghidra h1, supersedes g4):** controls are camera-relative and run once per rendered frame. FPS: W alone sets the hero heading to the camera heading and runs; A/D/S and diagonals are strafe/back tasks that never change the heading; mouse look runs every frame and turns hero and camera together (`yaw = ftol(dx × k)`, `k = 0.2 × ((sens+1) × 0.7 + 0.2)` = 0.18 deg/count at the default sensitivity 0.0, whole degrees per frame with no carry, pitch [−20°, +35°]). K: arrows are camera-relative runs, Left/Right also swing the camera (up to 180°/s), Shift + arrows strafe; double taps dodge. `,` `.` do not rotate the camera in action mode. Camera: pivot hero z + 50, pitch 11° (15° mounted; mouse pitch persists in FPS), distance 187.5, zoom 80-350 at 0.6/ms, no lag, collision ray, default FOV 45° (S03 §3, §5).

## 2. Effective rule constants (important) [C]
The engine reads `GAMEPLAY.RES` with integer conversion for many keys (S09 §1). Effective values that differ from the file:
- `DEX_DAM` 1.5 → **1**; `DEF_RAT` 0.3 → **0** (the defense stat never reduces melee damage; only armour does).
- The `{GAME}` `*_B` difficulty values are **never read**. The third difficulty set equals `*_A` (0.5 / 1 / 1.5 / 2).
- `HATK_MP`, `COM_LIM`, `COM_TIME`, `COM_CONS` and `JUMPMIND` are **unused**. `EGATK_HP` is **used** (percent of max HP, §5). Command points are never spent.

## 3. Movement [C] constants / [S] behavior
Body radius 32; arrive within `REACH_DT` 15; walk if the path is shorter than 50 (horses 500), else run; blocked-path waits of 5–30 ticks; dexterity scales speed between the bounds 30–200; AI movement ratio 1.2 (float). **Speeds are metres per second [C]:** world units/s = `speed × 1.3 × dexFactor × 46.1` (walk 3 ≈ 180 u/s ≈ 6 units per tick, run 5 ≈ 300 u/s), reached within one frame (velocity servo, no acceleration). Navigation uses `.pfd` polygons and a 64-unit lookup grid (S07 §3); terrain height comes from the `.gri`-built terrain (S07 §2). The original integrates characters, arrows and stones with its own physics engine (`0x6AD660`/`0x6A8060`/`0x6A45A0`/`0x6A9570`, metres × 46.1, real-ms clock; S07 §4.0) [C]; the nav spatial index is an AABB tree (S07 §3.4). **Resolved (h2) [C]:** path/AI turning is instant (error > 3.0° snaps and stalls one tick), the hero's camera-relative turn is ≤ 30° per call; the terrain normal is forced up so **slopes have no effect and there is no step limit**, below-ground bodies hard-snap up, gravity −9.81 × level with no fall damage; arrows fly straight (force × `ARW_FC` for 100 ms), other projectiles use the solver with floors 0.25/0.1; knock-back is a target horizontal velocity (S07 §4.2). Open: jump impulse duration. **Go status:** m/s speeds, launch solver, ground/turn/knock-back helpers, AABB tree and the camera-relative control model (`internal/input`) are ported; the body integrator is not wired (kinematic per tick; S07, S03).

## 4. Character states and actions [C] data
Each character's action table (`STD.SET`, 81 tables) lists every state: idle variants, walk/run/strafe/back-step, jump/down, attacked (front/back/left/right/down), knock-down, defend (`GUARD1`), shoot (load/idle/finish), combo nodes `A`…`AAAAAB` and `B`…`BBBBB`, rush, down attack, energy attacks 1–3. Per state: animation clip, blend time, hit window (`START_TIME`/`END_TIME`), damage, energy cost, sounds and particle script. Combos marked `COMBOAVAIL=N` unlock through the hero's upgrade table (`JOANUP` …: `NEW_COMBO_*`, `DOWN_ATTACK`, `HORSE_ATTACK_*`).

## 5. Combat and damage [C] structure / [S] helpers
Summary of S09 §3 (melee):
1. **Attack power** = `(strength × 3 + weaponValue − 0 + 100) × actionDamage / 100`, × hero upgrade %, × difficulty `_D` (0.7/1/1.5/2) **only for units hostile to the player**.
2. **Attack** `A` = power × morale factor `(morale + 50) / 100` × combo/action factor.
3. **Defense** `D` = defender morale factor × `armourLevel × 1` (the defense-stat term is 0, §2).
4. **Damage** = `A / 2 + max(0, A − D) / 2`, × hit factor; player criticals ×2 and × combo factor; player-side attacker × 1.3; player-side defender × 0.7; leader bonus up to ×2; truncated to an integer.
5. Ranged and siege: distance fall-off 800 → 2400 (to −50%), explosive vs. armour 0.5, siege vs. unit 1.5 [S].
6. Instant-kill chance for heroes from upgrades [S]. **`ENERGY_PT` [C, h3]:** the hero controllers also charge the action row's `ENERGY_PT` (scaled by `EP_CONSUME`, `cost <= EP`) for heavy "B" attacks and RUSH; ENGATK rows use the percent formula; AI pays nothing. The Gryphon ring is inert (value 0). Block: 50% × difficulty factor for AI defenders, within a 70° half-angle cone. **Energy attack [C]:** costs `maxEP × EGATK_MP/100` EP (× `EP_CONSUME`%) and `maxHP × EGATK_HP/100` HP (strict `HP > cost`); hostile-to-player units pay nothing. **Knock-down [C]:** a stability meter (0..100) loses `(F+V)/250` per melee hit (to 0 on heavy hits) and 25 per arrow, regenerates each second; at 0 the unit falls, stands up after about `FELL_DUR/5 + random(FELL_DUR)` ms [stand-up trigger U]; 6 s of invulnerability to normal hits afterwards for tier `>= 4` units. Morale drops are suppressed by a non-zero MORALE_DROP enhancer, MORALE_BASE is a floor. Potions: Red/Blue/All only, Green/Yellow inert [SI]; ring requirements `BELOW`/`OVER` apply to carried enhancers only. **Go status:** `internal/rules/combat.go` and `internal/entities/combat.go` implement these (S09 §5).

## 6. Enemy behavior (native AI) [C]
Per AI unit think (not every tick: empty order queue and the type's `ScriptDuration` interval elapsed, 250/500/1000/8000 ms): the dispatcher switches on an id derived from the **name** of the unit's `unitAI.res` entry (`ScriptFile`): 15 native handler families (light/heavy infantry, light/heavy/special generals, archers, archer generals, cannon, autobow, battering ram, camp horse, cart, citizen, trebuchet, pig; `HUMAN_HORSE` alone falls to a script-object fallback; horse/mount types with `ScriptFile NONE` have no AI). Each handler sets a target policy (`NEAREST`, `WEAKEST`, `NEAREST_ARCHER`) and switches on the current task (`ATTACK_PLACE` 1, `RECRUIT_TROOP` 3, `HELP_TROOP` 4, `FLEE` 5 (**no native code in any type**), `DEFEND_PLACE` 6, `IDLE` 7, `TOWER_ATTACK` 8, `SCOUT` 9, `FOLLOW_UNIT` 10, `RETREAT` 11, `RTS_MOVE_TO` 12, `RTS_ATTACK_UNIT` 13, `APPROACH_PLACE` 14, `LARGE_WEAPON_PUSH` 15, `RTS_ATTACK_ITEM` 17, `DEFEND_UNIT` 18). Scripts assign tasks (`give_task` 1,183 calls in the shipped missions). Difficulty scales the AI attack chance and block chance. Behaviour by family (S09 §4.2): foot soldiers engage within 150/200 (heavy 100/150) with a circling/strafing roll; special generals (28 unit types) never circle, block incoming attacks and pick combos by a 24-way roll including down, energy and rush attacks; archers shoot at `rand(10) < chance` and close to melee only inside the 250 ring; siege engines need crew in their M/F slots; citizens flee or wander, pigs and camp horses react to enemies within 100. **Go status:** `internal/ai` implements all families against a `World` interface (S09 §5); it is not yet wired into the engine.

## 7. Interaction [S]
`Interact` key (R) on items and facilities (`OpenWithInteract`, gates `gate_open`, letters, armory). Item pick-up and use (`ShowArmoryInterface`, consumables with `*_eaten`/`*_heal` particle effects). Drop chances per troop type (infantry 10%, archers and crossbowmen 8%, heavy infantry 12%, captains 100%). Bribery (5 gold per common unit, 10 per captain). Details of item effects: Q2.19.

## 8. Progression and economy [C] data / [S] flow
XP from kills (6 / 15 / 30 for normal / captain / general, ×3 for a critical kill [S]) and from mission end conditions (gold and XP rewards paid by the scenario object when an end-condition record completes, S08 §4). Leader and member XP sharing at 0.4. 30 levels (`LEVEL` table: XP thresholds, 5–6 attribute points and 1 skill point per level). Attribute → stat: +4 HP and +3 EP per point; STR/DEF/DEX/LDS +1. Gold: mission gold vs. persistent gold (`change_mission_gold_to_real_gold`), shop, workshop (siege engines), barracks (recruits). Heroes persist across missions in `Player.dat` (0x432-byte records, S06 §2).

## 9. Mission structure [C]
8 campaign steps on 7 maps (doc 03 §12). Each step: world + units + main script (`_tactic`) + end conditions (`_finish`) + description, objectives and objective map. Scripts drive cut-scenes, dialogue (subtitled voice-over), tasks, timers (4 × 5 countdowns + one more) and victory/defeat (`set_game_finish`, `call_gameover_msg`, `set_delay_before_win`). The calendar starts 29 April 1429. In-game time runs at about 1 game minute per 10 s of real time (RT3.1) [S].

## 10. Menus and flow [S]
Mode machine: logo movies → main menu → scenario loading → mission → credits (doc 01 §8.1). In mission: in-game menu (Esc), save/load/options (F7–F9), character details (F1), objectives (O), message log (M), armory, workshop, barracks, letters. UI flows: S11 §1–2 (Phase 4B, written); drawing and coordinates follow in Phase 5.

## 11. Difficulty [C]
Four levels (byte `nation_array + 0x42`, saved). Effects: hostile units' attack power × 0.7/1/1.5/2; AI combat parameter × 0.5/1/1.5/2; AI block chance 25/50/75/100%. No other readers of the difficulty byte outside the menus were found (`0x70ACB0`, `0x742470`, `0x742C80`, `0x743170` = UI) [C].

## 12. Phase 4 coverage and gaps
| Area | Status |
|------|--------|
| Effective constants, difficulty | **done** [C] |
| Melee damage formula | **done** [C] structure, [S] helpers |
| AI architecture, task table | **done** [C]; all 15 handler families decoded (S09 §4.2, Ghidra h3); stand-up after knock-down open (Q2.26) |
| Script language, grammar, driver | **done** [C]; WAIT resume semantics: RT4.4 |
| Entities: containers, unit record core fields | partial (Q4.5) |
| Input bindings | done [C]; camera-relative control, mouse look, follow and RTS camera, FOV, RTS selection/orders decoded (Ghidra h1/h4, S03); joypad stick, mounted controller bodies open |
| Save sections | 13 of 20 schema-validated, 93–95% of bytes; `Player.dat` fully validated (S12) |
| UI flows (S11), audio mixing (S10), movement integration (S07) | **Phase 4B:** S11 flows, S10 device roles + music director, projectile launch solver, items/enhancers done. Character movement integrator, ground snap/slopes, arrow launch, camera and RTS camera decoded from Ghidra (S07 §4.0/§4.2, S03 §5); jump impulse duration open. S11 options widgets, pause and Esc rules decoded (S11 §2.1, §7.2). S11 *drawing* is Phase 5 |
