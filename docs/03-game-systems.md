# 03 — Game Systems (Phase 2, part 2)

> Status: **Phase 2, revised after reviews 1–2** (exact keys, [sic] markers, grid sizing, S8, UI gaps, full matrix; now a summary index for deep dives S01–S13). Confidence: **[C]** confirmed · **[S]** strong inference · **[H]** hypothesis · **[?]** unknown.
> Each section has the same layout: **Purpose · Observable behavior · Inputs → Outputs · Dependencies / relations · Evidence · Confidence**.
> Numbers are taken from the game's own data files (`GAMEPLAY.RES`, `STD.SET`) unless noted. Behavior that has not yet been checked in the running game is marked [S]/[H].
> Constants are cited as `[KEY]=value` from `GAMEPLAY.RES` (section in braces). The file's own trailing comment is quoted where it states a unit. Values in the comments often differ from the active value (the comments keep older defaults). **The active value is the one before the comment.** Original misspellings are kept and marked **[sic]**.
>
> **This document is a summary index.** The authoritative detail for each subsystem goes into the deep dives listed in `00-plan.md` §2:
>
> | § here | Deep dive |
> |--------|-----------|
> | 1 | S01 engine foundation |
> | 2 | S02 window and rendering |
> | 3, 4, 16 | S03 input and camera (incl. Action/RTS control) |
> | 5 | S05 animation and skinning |
> | 6, 13, 14 | S06 entity system (incl. items, progression data) |
> | 7, 10, 11, 12 | S07 world, map, collision and path-finding (movement integration with S09) |
> | 15, 14 | S08 scenario scripting (incl. economy and progression rules) |
> | 8, 9 | S09 combat and native AI |
> | 18 | S10 audio |
> | 19 | S11 UI |
> | 17 | S12 save / load |
> | 20 | S02 (visuals) + S07 (world state) |
> | — | S04 resource loading; S13 compatibility and testing |

---

## 1. Game loop and game-mode controller
- **Purpose:** drive the frame cadence and switch between top-level screens.
- **Behavior:** targets 30 fps. Each frame: render → input → update → present (one tick of display latency; doc 02 §3.3). `dt` is clamped to 1 s and the speed factor to 5×. Modes: logo movies (14) → main menu (3) → scenario loading (12) → mission (9) → credits (15). A pause flag freezes world updates but keeps the UI running.
- **Inputs → Outputs:** OS messages and wall-clock time → per-frame calls into every subsystem.
- **Dependencies:** Win32, `timeGetTime`, every subsystem.
- **Evidence:** `0x499960` (loop), `0x499540` (mode switch), `0x4E5FC0` (update dispatcher), `0x58A830` (frame limiter).
- **Confidence:** [C] structure · [S] mode names.

## 2. Rendering engine (summary; full analysis in doc 06)
- **Purpose:** draw the 3D world (terrain sectors, skinned characters, items, sky, weather, particles) and the 2D UI.
- **Behavior:** Direct3D 8, full-screen 1024×768 (fixed in the original). Software / mixed / hardware vertex processing. Vertex shaders (`.nvo` NVIDIA fragments: transform, lighting, fog, hardware skinning, scatter) and pixel shaders (`clip_am.pso`, `clip_at.pso`). Atmospheric scattering (Rayleigh / in-scattering parameters), anti-portal occlusion, scene sectors, lens flare, dynamic grass, low/high texture sets.
- **Inputs → Outputs:** scene graph, camera, lights → frame buffer.
- **Dependencies:** `en3d`, `en2d`, `uti3d`, V3D math DLL, D3DX8.
- **Evidence:** module anchors; shader file names; debug overlay strings (`Triangle per frame`, `DrawPrimitive calls per frame`, `Scene Sector Rendered`).
- **Confidence:** [C] components · [S] pipeline order.

## 3. Input handling
- **Purpose:** translate keyboard, mouse and joypad into game actions.
- **Behavior:** DirectInput 8 keyboard and mouse (joypad through the "J" scheme). Actions are **remappable** (`remapkey.cpp`, "remap_key_system" interface). The defaults come from the `DEFAULTK` table, which holds **three schemes** per action:
  - **K** (keyboard): arrows move (camera-relative runs, not turns), `Q` light attack, `W` heavy attack, `E` defend, `R` interact, `S` energy attack, `Space` jump, `Z` ranged-mode toggle, `F3`/`F4` HP/EP items.
  - **J** (joypad): button indices.
  - **FPS** (keyboard + mouse): `W/S/A/D` move/strafe, `Shift` walk, **mouse button 1 = light, mouse button 2 = heavy**.
  - Shared: `F2` Action/RTS toggle, `` ` `` switch character, `1–8` select or command heroes, `Esc` menu, `F1` character details, `F7`/`F8`/`F9` save/load/options, `F5`/`F6` quick save/load, `F10` capture, numpad `+`/`-` zoom, `,`/`.` rotate camera, `F11` HP bars, `O` objectives, `M` message log, `Tab` minimap zoom, `F12` mission brief.
  - Key names for display come from the `KEYDESC` table.
- **Control model [C] (Ghidra h1, supersedes g4):** the scheme is selected by `ctl+0x10` (0 K `0x4343E0`, 1 J `0x432D30`, 3 **FPS `0x430480`**, 4 RTS `0x440B30`) from CONFIG `+0x6B`; **FPS (keyboard + mouse) is the default** (options default and shipped `CONFIG.DAT` = 3). Controls are **camera-relative** and the input step runs **once per rendered frame** with `dt` = real frame ms. `0x431570` maps the held direction keys to a screen angle (90 = forward, 180 left, 270 back, 360 right, diagonals 45/135/225/315); `0x42FE30` turns it into an integer-degree hero heading through the camera. **FPS:** W alone sets heading = camera heading and runs (Shift = walk, forward only); A/D/S and diagonals issue strafe tasks 0x0E-0x14 and never change the heading or drift the camera; **mouse look runs every frame and rotates hero and camera together**. **K:** arrows are camera-relative runs (Left/Right run perpendicular and **drift the camera at up to 180 deg/s**, Down runs towards the camera); **Shift (= "center camera") + arrows** = strafe tasks with the camera locked; dodges are double-taps (K: Shift + Down/Left/Right). `,` `.` do not rotate the camera in action mode (S03 §3).
- **Mouse look [C] (Q2.15/Q2.30, h1 §3):** `s = (sens+1)×0.7+0.2`, `k = 0.2×s` (×2 mounted), `yaw = ftol(dx×k)` whole degrees per rendered frame, no carry, clamp ±45 in state 0x1C; heading `ftol(heading − yaw)`, camera yaw `−yaw`; pitch `ftol(dy×k)` clamped [−20°, +35°] (follow-camera pitch is forced to 11°/15° only outside the FPS scheme). **Default sensitivity 0.0** (k = 0.18 deg/count). Aim (range) mode uses a separate continuous look (`k×0.08/0.2`, FPS no yaw limit; K/J ±`AIM_HA` 60°). S03 §3.
- **Inputs → Outputs:** device state → action events for the player character, camera, UI and hotkeys.
- **Dependencies:** UI (focus), camera, character movement, Action/RTS mode.
- **Evidence:** `0x592380` (DirectInput init with failure messages), `0x52F930` (per-frame hotkeys), `DEFAULTK`/`KEYDESC` tables.
- **Confidence:** [C] bindings data · [S] semantics of each scheme.

## 4. Camera system
- **Purpose:** third-person view of the controlled hero, RTS overview, scripted cut-scene cameras.
- **Behavior [C] (Ghidra g4 + h1/h4, S03 §5):** follows the main character with **no lag**: pivot = hero position each frame, pivot z = hero z + 50, pitch 11° (15° when `unit+0x1E2 != 0`, mounted; not forced in the FPS scheme where mouse pitch persists), distance 187.5 initially; zoom `dist ∓= dt_ms × 0.6` (real ms), snapped to **[80, 350]**; no manual yaw keys in action mode; pivot-to-eye collision ray of length `dist + 5` (`dist *= hit fraction`); near plane 4.0 / far 4096 in missions, left-handed projection `fovY = atan(pose[8])` with **default `pose[8]` = 1.0 (fovY 45°, yScale 2.4142)**. Slots: 0 gameplay, 1 aim, 2 cut scenes / track player, 3 debug free camera, 4 RTS. **RTS camera [C, h4]:** pitch locked 45°, distance floor = the follow distance (shared variable) up to 2500, rotate 0.15°/ms, zoom 2 u/ms, pan 0.5 u/ms, 10 px edge scroll at `ftol(dist/2500×35+5)`, bounded only by the four-corner ground-visibility probe; entry/exit are 1.6 s `rts_init`/`rts_deinit` tracks from `Resource/rts.cm` played in slot 2. "Center camera" = Shift (K) / joypad A. Cut-scenes use camera **tracks** (`.cm` `CreateCameraTrackArray`/`CreateCameraAnimatedTrack`, `.trk`) and script calls (`start_cut_scene_camera`, `change_camera_in_cut_scene`, `turn_camera`). Script cut-scene statements also include `CAMERA` commands.
- **Inputs → Outputs:** player position/heading, input, tracks, scripts → view/projection matrices, listener position for 3D audio.
- **Dependencies:** world collision [H] (camera vs. walls), renderer, audio listener.
- **Evidence:** `camres.cpp` anchors (`0x428D50–0x429980`), track file formats, key table, script built-ins.
- **Confidence:** [S] features · [?] exact follow distances and damping (needs runtime measurement).

## 5. Animation system
- **Purpose:** skeletal and morph animation of characters, horses, siege engines and props.
- **Behavior:** bone hierarchies (`Bip01`, a 3ds Max Biped skeleton). Skinned meshes (`.SMO`) deformed on the CPU (`skin_deform` in V3D) or the GPU (`hardware_skin.nvo`). Animation files `.AM1` (clips), `.AM2`/`.AM3` (grouped clip libraries per character), morph/vertex animation `.MDA`/`.MA`/`.AMT` (flags, water waves). **Upper/lower body split**: action tables name a separate upper-body clip (`UPPERFILE`/`UPPERNAME`). **Blend times** are per action (`BLEND_TIME`, ms). Random idle variations (`IDLE2` 20%, `IDLE3` 40%, idle-change chance 1%/frame, stop chance 30%).
- **Inputs → Outputs:** action state + time → bone matrices → skinned vertices.
- **Dependencies:** STD.SET `ANIMATE`, `MODEL`, `MORPH` tables; `Resource\animscr.res` (animation scripts / event timing [H]).
- **Open (Q2.17):** `animscr.res` event semantics; how the upper/lower split masks bones; weapon, shield and horse attachment sockets; whether clips carry root motion or movement is purely code-driven.
- **Evidence:** `en3d\actor/animdef/bonetree/skin/morph` anchors; V3D exports; `.AM3` header contains `Bip01`.
- **Confidence:** [C] components · [S] semantics.

## 6. Entity management
- **Purpose:** own all dynamic objects (units, items, projectiles, effects) and resolve handles.
- **Behavior:** objects live in **record arrays** addressed by integer `recno` (as seen in scripts: `joan_recno`, `search_unit_by_code`). Units and items have string **codes**, resolved through `unit_code_to_id` / `item_code_to_id`. Units belong to a **nation** (FRENCH, ENGLISH, plus at least a Burgundian/mercenary side: codes `B_*`, `M_*`), a **team** (group with a leader), and optionally a **place** (named region) or a **territory**.
- **Unit classes** ([C] string table): `GENERAL`, `CAPTAIN`, `LIGHT_INFANTRY`, `HEAVY_INFANTRY`, `ARCHER`, `CROSSBOW_MAN`, `MACEMAN`, `POLEMAN`, `CAVALRY`, `CITIZEN`, `SIEGE_WEAPON` (`TREBUCHET`, `FAUCONNEAU`, `BATTERING_RAM`, `SEIGE_TOWER` **[sic]**, `CART`), `ANIMAL` (`HORSE`, `PIG`, `ELEPHANT`). Body sizes: `SHORT`, `FAT`.
- Other original spellings to keep verbatim **[sic]**: `TerritroyAreaX/Y/Radius` (`.ter`), `{C_BOUNS}` section (`GAMEPLAY.RES`), `PORJECTILE` (comment only), `Orl?ans` (`?` = a Windows-1252 é rendered in ASCII contexts).
- **Inputs → Outputs:** level `.uni` files, script `add_unit`/`load_unit` → live units; deaths → drops, XP.
- **Dependencies:** STD.SET per-unit tables, `unit\unit.res`, `unit\recruit.res`.
- **Evidence:** script built-in table (407 entries); `.uni` format; enum string tables near `0x9D7D8C`.
- **Confidence:** [C] vocabulary · [S] storage model.

## 7. Character movement
- **Purpose:** move heroes (player-controlled) and soldiers (AI) through the world.
- **Behavior and parameters** (`GAMEPLAY.RES {UNIT}/{CHARMOVE}`):
  - **Speeds are m/s [C] (Ghidra g3):** the unit.res `WalkSpeed`/`RunSpeed`/`Shift*Speed` values are metres per second; world units per second = `speed × 1.3 × dexFactor × 46.1` (×`AI_MOVE` for AI-driven moves). `WalkSpeed` 3 gives about 180 u/s (≈ 6 units per 33 ms tick), `RunSpeed` 5 about 300 u/s (≈ 10/tick). The character is driven by a velocity servo (no acceleration phase) in the original's own physics engine (§11). Dexterity bonus `1 + (min(dex, MAXDEXS) − MINDEXS)/(MAXDEXS − MINDEXS)` above `MINDEXS`.
  - Body radius `[BODY_R]=32` (units). Stop when within `[REACH_DT]=15` units of the target (waypoint arrival radius, multiplied by 2/5/10 in some cases [S]). Formation-related distance `[LD_FM_DT]=160000` is a **squared** distance (400²) [C].
  - Units **walk** if the path is shorter than `[WK_DIST]=50` (horses `[HORSE_WD]=500`), otherwise they **run**. Units: world units. The comment says 500, which shows the default was changed.
  - Blocked path: `[INIT_W_C]=5` initial wait, `[MAX_W_C]=30` maximum. The comment says "wait for 40 frame when the path is blocked", so **frames**.
  - Jump: `[JUMPMAXD]=100` and `[JUMPMIND]=100`, comments "JUMPING_BUTTON_MAX_DURATION 300" / "…MIN_DURATION 100". `JUMPMAXD` (100 ms) is the hold window: vertical impulse `5000 + 5000 × min(hold, JUMPMAXD)/JUMPMAXD` (5000 tap to 10000 full hold, `0x437B60`) [C]. **`JUMPMIND` is dead** (never read) [C].
  - Climb: `[CLB_IDLE]=20`, comment "DEFAULT_AFTER_CLIMBING_IDLE_TIME 1000". Resolved [C]: **ms** on the real-time game clock `0xA500BA` (S09 §3.4).
  - `[TURN_ANG]=6.0`, comment "HORSE_TURN_MAX_ANGLE 5.0f": degrees per call, read only by the hero direct-control function `0x43DAB0` [C].
  - Dexterity affects speed, bounded by `[MINDEXS]=30` / `[MAXDEXS]=200`. AI move ratio `[AI_MOVE]=1.2` (comment 1.3): speed multiplier when unit `+0x102 != 0` [C].
  - Moves include walk, run, strafe L/R, back-step, diagonal shifts, jump, jump-down, climb, and mount/dismount horse.
  - Terrain types `GROUND`, `GRASS`, `WET`, `WATER` change footstep sounds and splashes (water-jump splash particles).
  - Player movement can be blocked by the "charmove detect block" flag (script).
- **Inputs → Outputs:** input or orders → position/heading updates, animation state, footstep sounds.
- **Dependencies:** collision grid, path-finding, animation, terrain sound tables.
- **Evidence:** GAMEPLAY.RES text; `JOAN` action table (`WALK`, `RUN`, `MOVE_L/R/B/FL/FR/BL/BR`, `JUMP_B`, `DOWN`); `TS_*` terrain sound codes.
- **Heading and ground [C, h2]:** path-following and AI units turn instantly (`|Δ| > 3.0°` snaps and stalls one tick); the hero in camera-relative direct control steps ≤ 30° per call; the terrain normal is forced up, so there is **no slope limit or slowdown and no step-up limit**; below-ground bodies hard-snap up (0.0015 m epsilon); gravity −9.81×level every substep; no fall damage (S07 §4.2).
- **Go status:** `internal/input` now ports the camera-relative control model (`ScreenAngle`, `CamHeadingFor`, strafe-task table, FPS/K movement intent, mouse look with default sens 0.0, K/J camera drift) and `internal/physics` has m/s speeds, `SnapTurn`, `HeroCameraTurn`, `GroundSnap`/`GroundNormal`, `KnockSlot` and timers. The real-ms velocity-servo body integrator and `0x6A9570` wall slide are not wired (`Drive`/`Mover` stay kinematic per tick; S07 Go status; S03 Go status).
- **Confidence:** [C] parameter values and speed model · [S] meanings from file comments · [?] slope/ground-snap formulas.

## 8. Combat mechanics (summary; detail in doc 05)
- **Purpose:** melee combos, ranged attacks, energy specials, blocking, knock-down, criticals.
- **Behavior:**
  - **Two attack buttons: A (light) and B (heavy).** Combos are strings of up to 6 presses (`AAAAAB`, `BBBBB`). Each combo node is a row in the character's action table with energy cost, damage, active **hit window** (`START_TIME`/`END_TIME` ms), animation, sound and particle effect. Some combos must be **unlocked** (`COMBOAVAIL=N`, unlocked by level/upgrade: `JOANUP`, `NEW_COMBO_*`).
  - **Chain attacks** (`CHAINAVAIL`): `{CHARMOVE}[CHAINPRO]=200`, comment "CHAIN_ATTACK_TIME_PROPORTION". Resolved [C]: window `elapsed <= (CHAINPRO/1000 × duration) / comboLevel` (0.2 × clip duration ÷ combo level); the combo counter has no cap (S09 §3.4).
  - Rush attack, down attack (on fallen enemies), jump attack, horse attacks A/B.
  - **Energy and MP costs [C] (Ghidra g5 Q2.5):** `[EGATK_MP]=40` and `[EGATK_HP]=20` are **percentages of max EP and max HP** (not flat points; `EGATK_HP` is not dead): an energy attack costs `maxEP × EGATK_MP / 100` EP (× `EP_CONSUME` %) and `maxHP × EGATK_HP / 100` HP, strictly requiring `HP > costHP` (Joan: 12 EP and 12 HP, matching the comments). Hostile-to-player units pay nothing. The per-action `ENERGY_PT` is used only by the rush attack (action 0x53). `[HATK_MP]=6` is dead. MP recovery `[RECOV_MP]=1` per `[RECOV_T]=10000` ms.
  - HP recovery: `[DEF_HP_R]=0.1` (defense → HP recovery), every `[RECOV_HP]=10000` ms.
  - Ranged mode: shoot-load/idle/finish. `{CHARMOVE}[AIM_R]=25.0` (aiming range), `[AIM_MXD]=2500.0` (max aiming distance, units), `[AIM_HA]=60.0` (half-angle, degrees). Arrow damage fall-off `{R_ATT}[FALL_S]=800` → `[FALL_E]=2400` units, `[DIST_P]=0.5` max penalty. `[ARR_ACCU]=50` arrow accuracy distance. Up to `[ARW_ATH]=10` arrows stay attached to a body for `[ARW_TIME]=30000` ms.
  - **Blocking:** `[BLOCKPER]=50` (%) within `[BLOCKANG]=70` (degrees; full or half angle [?], Q2.12).
  - **Knock-down:** `[T_FALLF]=6000` total falling force, `[V_FALLF]=3000` vertical, `[F_FALLR]=250` force-to-falling ratio. Arrows add `[ARR_FALL]=25`. Defense raises tolerance via `[DEF_FALL]=0.2`. Stand up after `[FELL_DUR]=2500`, comment "stand up from knock down after 2.5 sec", so **ms**. **Model [C]:** a per-unit stability meter `+0x1CB` (0..100) drops by `(F+V)/F_FALLR` per melee hit (to 0 when `F+V >= T_FALLF` or `V >= V_FALLF`) and by `ARR_FALL` per arrow; at 0 the unit falls; it regenerates once per second (S09 §3.4).
  - **Post-knock-down protection:** `[INVC_DUR]=6000`, comment "duration for getting rid of enemy attack 3000". So **6000 ms** is active (twice the commented default). [C]: it is invulnerability to normal hits (except the DOWN attack), granted on knock-down only to units with tier `+0x104 >= 4` (S09 §3.4).
  - **Criticals:** `[CRI_DIFF]=10` (show-critical difference), `[CRITEXP]=3.0` (critical-kill XP multiplier), `{CHARMOVE}[CRI_TIME]=10000` ms timeout, and a `{CRITICAL}` fade/glow presentation (`FADE_IN1/2=200`, `FADE_DUR=600`, `FADE_OUT=350`, `GLOW_IN1–3=200` ms).
  - **Damage formula inputs:** `[STR_DAM]=3.0`, `[DEX_DAM]=1.5`, `[DEF_RAT]=0.3`, `[F_ATTACK]=130` / `[F_DEFEND]=70` (friendly bonus, %), `[AMREXDEF]=0.5` (armour vs. explosive), `[SIE_UDAM]=1.5` (siege vs. unit), `[WP_DAMG]=0`, `[AMR_DEF]=1`, `[STR_HP]=0`, `[DEF_HP]=0`. Combo bonuses: `{C_BOUNS}` **[sic]** `[C_BONUSL]=50`, `[E_BONUSL]=100`, `[M_BONUSL]=3`.
- **Dependencies:** action tables, animation timing, collision, projectiles, morale, XP.
- **Evidence:** `GAMEPLAY.RES`; STD.SET character tables; `pscript` names; order enums (`COMBO_ATTACK`, `RUSH_ATTACK`, `ENERGY_ATTACK`, `DOWN_ATTACK`, `BLOCK`, `SHOOT`).
- **`ENERGY_PT` [C, h3 §4]:** also charged by the hero controllers for heavy "B" attacks (not only RUSH): `epConsume×cost/100` with equipment, allowed when `cost <= EP`; ENGATK rows are not charged from the row; AI units hostile to the hero pay nothing. **Gryphon ring** (`MORALE_DROP` 0/0) is inert in the shipped data. **Stand-up after knock-down** is still unresolved (S09 §3.4).
- **Go status:** `internal/rules` (`combat.go`, `ai.go`) implements the energy-attack/rush costs, the stability model, invincibility, chain window, command points and the AI id/interval/reseed helpers; `internal/ai` implements the 15 handler families behind a `World` interface (not yet wired into the engine; S09 §5).
- **Confidence:** [C] constants, data and the energy/knock-down models · [S] melee/ranged damage helpers.

## 9. AI and enemy behavior
- **Purpose:** control non-player units and allied heroes.
- **Cadence and coverage [C] (Ghidra g5, h3):** AI does **not** run every tick: per-unit update `0x49D810` thinks when the order queue is empty and `nextThink + typeInterval < clock` (first think staggered by `random(500)`); the interval is the `unit.res` key `ScriptDuration` (250/500/1000/8000 ms) and the AI row the key `ScriptFile`. The dispatcher `0x5467B0` switches on an id computed from the `unitAI.res` entry **name** (15 native handler families; 18 rows map onto them, only `HUMAN_HORSE` falls to the `+0x299` fallback; `FLEE` has no native code). Per-family rules (generals block and never circle, archers shoot at `rand(10) < chance`, siege crews, citizens/pigs/carts): S09 §4.2. Orders carry a priority, deadline and optional team propagation (S09 §4).
- **Architecture:**
  1. **Task layer** (goal), set by scripts (`give_task`, `give_team_task`) or by AI: `IDLE`, `FOLLOW_UNIT`, `DEFEND_PLACE`, `DEFEND_UNIT`, `ATTACK_PLACE`, `ATTACK_UNIT`, `APPROACH_PLACE`, `TOWER_ATTACK`, `LARGE_WEAPON_PUSH` (siege engines), `SCOUT`, `RETREAT`, `FLEE`, `HELP_TROOP`, `RECRUIT_TROOP`, `RTS_MOVE_TO`, `RTS_ATTACK_UNIT`, `RTS_ATTACK_ITEM`, `SPECIAL`. Usage in the shipped scripts: IDLE 600, FOLLOW_UNIT 146, LARGE_WEAPON_PUSH 134, DEFEND_PLACE 124, APPROACH_PLACE 96, ATTACK_PLACE 77, TOWER_ATTACK 64.
  2. **Order layer** (actions): `MOVE`, `MOVE_TO_TARGET`, `MOVE_TO_RELATIVE_TARGET`, `MOVE_ON_TRACK`, `TURN`, `SHIFT`, `BLOCK`, `FOLLOW_UNIT`, `FOLLOW_FORMATION`, `APPROACH_PLACE/ITEM/ENEMY`, `SHOOT`, `COMBO_ATTACK`, `RUSH_ATTACK`, `ENERGY_ATTACK`, `DOWN_ATTACK`, `GATE_OPEN`, `RECRUIT_TROOP`, `SPECIAL_MOVEMENT`.
  3. **Target selection policies:** `NEAREST`, `WEAKEST`, `NEAREST_HIGH_PRIORITY`, `NEAREST_ARCHER` (`set_unit_attack_behaviour`).
  - **Teams** with leaders and **formations** (`set_formation_pos`). Experience is shared between leader and members (**40%** each way).
  - **Morale** (normal **50**; per-unit change ×1.0; troop change ×0.3). Writes go through `0x4FE8C0`: MORALE_DROP != 0 (enhancer) blocks all drops, MORALE_BASE is a floor (S06 §3.1) [C].
  - "In danger" at **20%** HP.
  - AI spends upgrade points after **600 s**.
  - Bribery: **5** gold per common unit, **10** per captain.
  - Units within a battle radius of **1500** switch the music to battle music.
- **Important finding:** the per-unit-type **AI scripts in `script\unit\unitAI.res` (18 types) all exit immediately**. Their original script logic is commented out. AI is therefore implemented **natively in C++** and must be reconstructed from observable behavior plus code reading. [C]
- **Dependencies:** path-finding, combat, places/territories, teams, scripts.
- **Confidence:** [C] vocabulary and stubbed scripts · [S] layering · [?] decision logic (Phase 4).

## 10. Collision detection
- **Purpose:** keep units out of obstacles and each other; resolve hits.
- **Behavior:**
  - Unit–unit separation by body radius (**32**).
  - World collision through a **stage-wide grid** plus **block arrays** (`uti3d\blkarrb`). Facts **[C]**: `.stg` `CreateGrid{X:256;Y:256}` for S1 spans the whole 0…16384 stage, so **64 units per cell = 2 × `BODY_R`**. S7 is identical (8×8 sectors of 2048, `size_x:32` each → 256 cells). S3/S5 declare a 220×220 grid. **Phase 4B correction:** the cell is still 64 units (the `S3L1_1.PLN` vertices run 0…14,080 in 64-unit steps), so the "14336 / ≈65.2" reading was wrong. The sectors' `size_x:28 × 7 = 196` vs 220 remains unexplained (Q2.14). **Correction (Phase 3B, supersedes the Phase 3 note):** `.gri` is the **terrain grid** (the source the terrain is built from: 16 RLE byte planes per vertex). `.PLN` is an optional precompiled terrain cache. **Walkability lives in `.pfd`** (path-finding data: navigation polygons with neighbour lists + a 64-unit lookup grid). See 04 §7 and S07 §2–§3.
  - Spatial index for queries (`uti3d\spindex`, "SpatialIndex").
  - Item collision primitives from `.pro` files: `CollisionType`, `HasBoundingBox`; unit collision shapes `Sphere`, `Cylinder`, `Box3d`.
  - Attack hit tests during the action's hit window.
- **Dependencies:** world data, movement, combat, projectiles.
- **Evidence:** module anchors; strings; `.stg` grid declarations; stage loader `0x4F2F80` (`.GRI`/`.PLN`/`.PFD`); spike `level`.
- **Confidence:** [S] components · [?] algorithms.

## 11. Physics
- **Purpose:** ballistic projectiles, knock-back/falling, simple dynamics.
- **Behavior:** projectile classes from `GAMEPLAY.RES {THROWI}`: arrow, projectile arrow, explosive, stone-man, stone-car (trebuchet), cannon. Each has a time limit, distance limit, mass, min/max distance, force constant, average velocity, gravity level, and Z-offset `ZE=20`. Example: the cannon has force constant **120000**, average velocity **3000**, gravity **1**. Knock-back uses the falling-force model (§8). Explosive hits come in 3 grades (`EXPLOSIVEHIT1–3`). **Correction [C] (Ghidra g3): the original has its own rigid-body-style physics engine** at `0x6AD660` (per-frame driver), `0x6A8060` (projectile bodies), `0x6A45A0` (character bodies) and `0x6A9570` (wall slide). Characters, arrows and stones are all integrated by it: positions in metres (× **46.1** to world units), velocities in m/s, time in real milliseconds from the game clock `0xA500BA`. Projectiles: constant gravity `−9.81 × GL`, no drag, 1-5 ms substeps; characters: a velocity servo with a small ground-friction term. Launch minimum-elevation floors by family index 0..5 [C, h2 corrects the stale `0x4945C0` list]: none (arrows fly straight: force `dir × ARW_FC` for 100 ms), 0.25, 0.25, 0.1, 0.1, 0.1. Details: S07 §4.0. The spatial index of the nav mesh is a median-split AABB tree (S07 §3.4).
- **Evidence:** GAMEPLAY.RES; `0x4913C0` update (strings `ARROW`, `EXPLOSIVEHIT1–3`).
- **Wave 2 [C, h2]:** slope handling resolved (normal forced to (0,0,1): no slope effect, no step limit; S07 §4.2); knock-back slots are target horizontal velocities (m/s) held for a duration; wall-side pass-through uses 0x34-byte model footprint records (S07 §4.2). Projectile hits: units then walls, skip shooter/dead/body type 9/knocked-down actions, damage only when projectile z is below unit z + height.
- **Go status:** `internal/physics` (`SolveLaunch`, `ArrowLaunch`, `Projectile.Step`, `SpeedMS`, ground/knock-back helpers) and `internal/world/navtree.go` follow this; the character body integrator is not wired (S07 Go status).
- **Confidence:** [C] parameters and projectile/character model, ground snap and slopes · [U] jump impulse duration.

## 12. Map and level management
- **Purpose:** load and stream mission worlds.
- **Structure ([C] file formats, doc 04):**
  - `scenario\scenario_0N.scr` names the **world** (`.wor`), **unit file** (`.uni`), **script**, **description**, **objectives** and **objective map**.
  - The world is a graph of **nodes**. Each node points to a stage file (`.stg`) that declares a **stage-wide grid** (S1/S7: 256×256 cells of 64 units; S5: 220×220) and **scene sectors** (S1: 16×16 sectors of 1024×1024; S7: 8×8 of 2048; S5: 7×7 of 2048), each with Z extent −1000…2000.
  - Terrain is built from the `.gri` terrain grid (`.PLN` is only an optional precompiled cache, shipped for S1/S3). Props are placed by the `.stg` object blocks, and navigation/walkability is in `.pfd` (path-finding data, Phase 3B), places in `.pla`, territories (cities, camps, with circle/rectangle areas) in `.ter`, paths in `.pth`, anti-portals for occlusion in `.por`, lights in `.lgt`, day stages and weather in `.day`, camera tracks in `.cm`/`.trk`.
  - Per-scenario `scenarioN.res` packs stage data.
  - **Eight campaign steps on seven world maps** [C]. The step files `scenario_01…08.scr` map to (world, script) as follows: 1→(S1, S1L1), 2→(S3, S3L1), 3→(S2, S2L1), 4→(S4, S4L1), 5→(S5, S5L1), **6→(S5 map reused, S9L1 script)**, 7→(S7, S7L1), 8→(S6, S6L1). Map numbers are therefore *not* the play order. Shared lighting/scatter presets: `map\common.lgt/.sca`, `map\special.lgt/.sca`. The `SCENARIO_TRAINING_MODE` string exists, but no separate training map was found [?].
  - **"S8" [C] on disk:** there is **no** `map\scenario8`, `S8L1.*` script or `scenario8.res`. "S8" appears only in UI art (`int8x6\S8L1…S8L4.dds`, item icons `int8x6\item\keyS8_01…03`) and in the UI string `S8_SCR` (alongside `S1_SCR…S7_SCR`). Interpretation [S]: UI art is named by **campaign step** (1–8), and step 8 plays on world map S6 with script `S6L1`. So no content is missing. The `S9L1` script (step 6) is the outlier in the opposite direction.
- **Behavior:** scenario loading screen (mode 12) while loading. Async file streaming in the background (doc 01 §9). Low/high texture sets are chosen by settings.
- **Confidence:** [C] files · [S] relationships.

## 13. Inventory and equipment
- **Purpose:** items, weapons, armour, consumables, pick-ups, shop.
- **Behavior:**
  - **Item database:** `ITEMCLAS` (20 classes), `ITEMTYPE` (39 types), per-item `.pro` property files.
  - Item flags: `ShowArmoryInterface`, `OpenWithInteract`, `CombineItem`/`ResultItem`, `CanSell`, `CanDrop`, `UniqueItem`, `UsableUnit`, `RequiredLevel`, `AdditionalEffectType`, `CollisionType`, and lights.
  - **Hero equipment levels:** swords `LV1`–`LV10`, armour `LV1`–`LV3`.
  - **Consumables** with "eaten/heal" effects: apple, bread, chicken, fish, meat, potions, and gems (alexandrite, citrine, diamond, quartz, malachite …) that give stat effects [H]. Potion use handles only Red (0x15, HP), Blue (0x17, EP) and All (0x19); **Green and Yellow potions have no handler [SI]**. Ring requirements use flags `BELOW` / `OVER` (the string is `OVER`), applied only to carried enhancers (S06 §3.1).
  - Drop rates by unit type (infantry **10%**, archer **8%**, heavy infantry **12%**, captains **100%**).
  - **Gold** economy (`add_gold`, gold crates, mission gold vs. real gold). **Armory** (receive weapons), **workshop** (siege weapons: trebuchet, fauconneau, cannon, bombard, battering ram, autobow), **barracks** (recruit troops), **shop** (`f_shop`, `i_buy`, `sellitem.res`).
- **Dependencies:** units, UI, save/load.
- **Confidence:** [C] data · [S] UI flows.

## 14. Character progression
- **Purpose:** hero levelling and upgrades.
- **Behavior:**
  - The `LEVEL` table has 30 levels with an XP curve (1000, 3200, 5800, 10400, 17800, 28500, 45600 …). Each level grants attribute points (5–6) and 1 skill point.
  - Attributes: HP (**4**/point), EP (**3**/point), strength, defense, dexterity, leadership (1/point each).
  - Per-hero upgrade tables (`JOANUP`, `LAHIREUP` …) unlock `NEW_COMBO_*`, `DOWN_ATTACK` and `HORSE_ATTACK_*`.
  - Unit upgrade trees (`UPITEM`, `UPGRADE`, `*UP`/`*UPC` tables) for troops and captains.
  - Kill XP: normal **6**, captain **15**, general **30**. End-of-mission XP and gold awards (`set_end_condition_experience_award`).
- **Confidence:** [C] data · [S] semantics.

## 15. Quest and mission system
- **Purpose:** mission flow, objectives, triggers and cut-scenes.
- **Behavior:**
  - Each mission is a **scenario script** (`.sce`) in a small C-like language.
    - Statement kinds: `FUNC("name", args…)`, `ACTION("give_task"|"give_order"|…)`, `DIALOG`, `CAMERA`, `SCRIPT("file")` (include/call), `WAIT{…}` (block until a condition), plus `if`, `exit`, `INT` variables and an `init` block.
    - It is **re-entered every frame** [H] with persistent variables and a **stage counter** (`get/set_scenario_stage`).
    - Sub-scripts: `_tactic` (main mission logic), `_finish` (end conditions), `_des` (description), `_cut_scene_N`.
  - **407 built-in functions** (table at `0xA1A250`: id, name, argument-type class) cover units, items, places, teams, nations, gates, cut-scenes, dialogue, objectives, timers (three scenario counters plus a game time limit), date/time (calendar starting **29 April 1429**), minimap, weather, fog distance, victory/defeat (`set_game_finish`, `call_gameover_msg`, `set_delay_before_win`), rewards.
  - Scenario modes: `SCENARIO_NORMAL_MODE`, `_BATTLE_MODE`, `_TRAINING_MODE`, `_INTERACT_MODE`.
  - **Level triggers** (`TRIGGER_*`): attack, arrow attack, stone attack, explosive arrow/keg, gate, throw, fog, fade in/out, play animation/sound/ambient sound, interact, down attack.
  - Objectives are text (`_obj.obj`) plus a map (`_map.bm`), shown in an objectives menu.
- **Dependencies:** nearly everything (scripts are the orchestration layer).
- **Confidence:** [C] language surface and built-ins · [H] execution model (re-entry, WAIT semantics) — Phase 4 must confirm.

## 16. Action / RTS mode
- **Purpose:** switch between direct hero control and a tactical command view.
- **Behavior:** toggled with `F2`. In RTS mode the player commands units/teams (`RTS_MOVE_TO`, `RTS_ATTACK_UNIT`, `RTS_ATTACK_ITEM`). Hero switching with `1–4`; commanding non-playable heroes with `5–8`. Scripts can force an exit (`quit_rts_mode`).
- **Command points** (`{UNIT}`): `[MAX_COM]=2000` (comment "MAX_COMMAND_POINT 2000"), `[COM_LIM]=200` ("CHANGE_COMMAND_LIMIT"), `[COM_TIME]=1000` ("CONSUME_COMMAND_POINT_TIME 10000"), `[COM_CONS]=1` ("COMMAND_POINT_CONSUME_PER_TIME 10"). **Resolved [C] (Ghidra g5 Q4.6): command points are never spent.** `COM_LIM`, `COM_TIME` and `COM_CONS` are dead; `MAX_COM` is the cap of an XP-fed profile value (refilled at mission init, +XP of the main character, profile `+0x40`). No code compares, subtracts or draws it; `add_command_point` is a debug console command (refill to `MAX_COM`). RTS mode is not time-limited.
- **Mouse selection and commands [C, h4 §3]:** click-select on press (Shift only adds, never toggles; leaders pull their squad), live box select (no pixel threshold, max 100 units), Ctrl+digit stores / Alt+digit recalls groups 1-9, hero hotkeys 0x19-0x20 (second press centres the camera), right-click orders: ground 12 (Ctrl 19), enemy 13, item 17, friendly leader = squad reassignment, weapon/building 15; group moves form a bucket grid (block spacing 400, unit spacing 80/200) rotated toward the click; no double-click logic. Camera details S03 §5. **Go status:** implemented in `internal/input/rts.go` except squad reassignment (S03 §6).
- **Confidence:** [C] keys and constant values · [H] semantics.

## 17. Save / load system
- **Purpose:** persist mission state and player profile.
- **Behavior:**
  - Profiles in `SAVE\*.dat` (`Player.dat`: player name and settings).
  - Saves `SAVE\<name>NNNN.SAV` (format `SAVE\%s%04d.%s`), auto-saves `_AUTO%03d.SAV`, quick save/load (`F5`/`F6`), and a **preview picture** per save (disabled by `no_save_preview_pict.sys`).
  - Saving serialises every subsystem in sequence (`gamefile`, `gamefila`, `gamefil2` with many per-object "File name" error paths) [S].
  - Scripts can trigger `save_game`.
- **Scope (ADR-003 (c), accepted):** the rewrite reads and writes **byte-exact** retail `.SAV`, `CONFIG.DAT` and `Player.dat`, plus the `.BMP` save previews. Phase 3 decodes the container and section layout and builds a round-trip spike; Phase 4 assigns field semantics (S12).
- **Confidence:** [C] names/paths · layouts: see S12 / doc 04.

## 18. Audio management
- **Purpose:** 3D sound effects, speech, music, ambience.
- **Behavior:**
  - **SFX:** OpenAL 3D sources. The `SOUND` table has 505 entries, each with a wave file, random variants, gain, pitch range, min/max distance, roll-off, loop flag, speed-independence, delay window and a "main character" flag. Sample data is in `WAVE.RES` (80 MB) plus `A_WAVE*.RES`.
  - **Speech:** per-mission voice banks `Resource\SnL1_tactic.RES` / `_finish.RES`, keyed by dialogue line number, with subtitles from `*EX.res`.
  - **Music:** WMA via Windows Media Format. The `MUSIC` table has 42 tracks with type, minute window, scenario range and environment type. Battle music within radius **1500**. Ambient beds (`env_*`: bells, city peace/war, thunder, wolves).
  - Legacy MCI/CD audio code is present.
- **Confidence:** [C] data/APIs · [S] mixing rules.

## 19. UI and menus
- **Purpose:** front-end menus and in-game interfaces.
- **Behavior:**
  - Loaded at startup (`game.cpp` "Loading …" list): intro, main menu, options, save/load and quick-save, help box, **remap-key system**, command prompt, **armory**, **workshop**, **barracks**, **letters**, **short messages**, generic popups and messages, in-game menu background, **victory**, ending, credits, plus a minimap and an objectives screen.
  - Main menu buttons slide in and out (`MENU_SLIDE_IN/OUT`, `BUTTON_SLIDE_MANY`).
  - Assets come from `INTERFAC.SET` tables, `int8x6\` DDS atlases and `.fin` bitmap fonts.
  - **Layout space [C]:** the original layout globals hold **1024×768** (`0xA016A4` = 1024, `0xA016A8` = 768, screen rects 0…1023 × 0…767 at `0xA016B8`/`0xA016D0`, plus a value of 16 next to them, probably colour depth). These are the same globals the fan patch rewrites.
  - **Open gaps (to resolve in S11):**
    - *Folder name `INT8X6\` vs. 1024×768.* The name suggests an "800×600 interface" asset set [H], but its 469 DDS files are power-of-two atlases (up to 1024×1024) and the layout globals are 1024×768. Whether any screen is still authored for 800×600 and scaled, or the name is a legacy leftover, is open (Q2.16). The string `640x480.prx` is used only by the video-capture profile [S].
    - *Text rendering.* GDI font rasterization exists only in `0x5BAAE0` (font-to-texture helper, likely debug overlay) and in D3DX's `ID3DXFont`. UI text is assumed to use `.fin` bitmap fonts (19 files: e.g. `dauphin_14_bold`) [S]. Which screens use which renderer is open (Q1.12).
  - **Size:** the UI is about 1,900 functions (≈20% of game code) in `interfac\` plus `en2d\`. It gets its own deep dive, **S11**.
- **Confidence:** [C] screens and layout size · [S] flows.

## 20. Environment systems
- **Day cycle:** `.day` stages with start/duration in minutes, sky mesh and clouds. Cloud speed **0.01**, cloud distance 100–2000.
- **Weather:** rain (probability and percentage per level), snow (levels), **lightning** (min distance 1500, range 800, height 200–250, durations 300/150 ms, interval 100, gamma 2.0).
- **Dynamic grass** (`dyngrass`, `DynGrass.res`). **Flags and water waves** (morph animation). **Lens flare** (sun, moon).
- **Flocking** (`flocksys`): ambient creatures, e.g. butterflies, with separation, keep-away, max speed and reaction-to-enemy parameters.
- **Plasma / light system** effects.
- **Confidence:** [C] parameters · [S] behavior.

---

## Subsystem relationship matrix [S]

Read a row as "*row subsystem* uses / reads / drives *column subsystem*". `●` = direct dependency; `○` = weak or occasional (e.g. queries only); `[H]` = not yet confirmed.
Abbreviations: **Scr** script VM · **Inp** input · **Cam** camera · **Ent** units/entities · **AI** · **Cmb** combat · **Mov** movement · **Ani** animation · **Col** collision · **Pth** path-finding · **Phy** physics/projectiles · **Wld** world/map · **Env** environment (day, weather, grass, flocks, lights) · **Itm** items/inventory · **Prg** progression/economy · **UI** · **Aud** audio · **Ren** render.

| ↓ uses → | Scr | Inp | Cam | Ent | AI | Cmb | Mov | Ani | Col | Pth | Phy | Wld | Env | Itm | Prg | UI | Aud | Ren |
|----------|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|
| **Script** | – | | ● | ● | ● | ○ | ● | ● | | ○ | | ● | ● | ● | ● | ● | ● | ○ |
| **Input** | | – | ● | ○ | | ● | ● | | | | | | | ○ | | ● | | |
| **Camera** | ○ | ● | – | ● | | | | | ● [H] | | | ● | | | | | ● (listener) | ● |
| **Entity** | | | | – | ● | ● | ● | ● | ● | ○ | ○ | ● | | ● | ● | | ● | ● |
| **AI** | ○ | | | ● | – | ● | ● | | ● | ● | ○ | ● | | ● | ○ | | | |
| **Combat** | | ○ | | ● | ○ | – | ● | ● | ● | | ● | | | ● | ● | ● | ● | ● (FX) |
| **Movement** | | ● | ○ | ● | | | – | ● | ● | ● | | ● | ● (terrain) | | | | ● | |
| **Animation** | | | | ● | | ○ | | – | | | | | | | | | ● (events) | ● |
| **Collision** | | | | ● | | | | | – | | | ● | | ● | | | | |
| **Path-finding** | | | | ● | | | | | ● | – | | ● | | | | | | |
| **Physics** | | | | ● | | ● | | | ● | | – | ● | ○ (wind?) [H] | ● | | | ● | ● |
| **World** | | | | ● | | | | | ● | ● | | – | ● | ● | | | ● | ● |
| **Environment** | | | ● | | | | | | | | | ● | – | | | | ● | ● |
| **Items** | ○ | | | ● | | ● | | ● | ● | | ● | ● | | – | ● | ● | ● | ● |
| **Progression** | | | | ● | | ● | | | | | | | | ● | – | ● | ○ | |
| **UI** | ● | ● | ○ | ● | | | | | | | | ○ | | ● | ● | – | ● | ● |
| **Audio** | | | ● | ● | | | | ● | | | | ● | ● | | | | – | |
| **Save/Load** | ● (VM state [H]) | ○ (bindings → CONFIG) | ● [H] | ● | ● | ● (states, timers) | ● | ● (clip times) | | ○ (cached paths [H]) | ● (live projectiles) | ● | ● (day stage, weather, gates, triggers) | ● | ● (XP, level, gold, upgrades) | ● (objectives, message log) | ● (music/ambience track) | |

**Save/Load coverage checklist** (every item must be located in the retail `.SAV` byte layout in S12; ADR-003 (c)): script VM variables, stage, timers and any mid-`WAIT{}` state; unit records (position, HP/EP, task/order, action state, team, nation); live projectiles and dropped items; gate and trigger states; day-cycle stage and weather; XP, level, attribute/skill points, gold, upgrades and unlocked combos; objectives and message log; current music/ambience; camera position [H].
