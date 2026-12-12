# i31: gameplay systems that i30 only skimmed

Scope: destructible structures, fog of war, type-2 tasks 11/12/14, gates, garrison spawner, workshop, barrack recruit, shop selling, containers, path turn rate and blocked-path detour.
Sources: text dump (`dq.py`), raw disassembly (`dis.sh`), 8-byte constant reads from a private copy of `joan.exe`, and the shipped `STD.SET` and `.pro` files (read-only).
Facts already marked [C] in FACTS (i30a/i30b/i30d/i30e lines 142-148, 260-263, 542-567, 668-683) are not re-derived; only corrections and completions are listed.

Confidence: [C] read from code with constants resolved, [S] strongly supported, [H] inferred, [?] unknown.

---

## 1. Destructible structures

### 1.1 Item classes, vtables and the HP offset conflict (Q4.31)

**ANSWER.** There is no conflict. The item class is the `ItemClass` index of `STD.SET` stored in the type record word `T+0` (copied to item `+0x4E`). `StructionType` (`T+0x1C`) is a separate attribute. Different classes keep current HP and max HP at different offsets:

| ItemClass (T+0) | STD.SET name | object size | vtable | ctor | event handler (vtbl+0x48) | HP | max HP |
|---|---|---|---|---|---|---|---|
| 1 | GATE | 0xDB | 0x9D388C | 0x48C250 | 0x48CAF0 | `+0xC2` | `+0xC6` |
| 2 | OBSTACLE | 0xCE | 0x9D3AB4 | 0x434380 | 0x493680 | `+0xC2` | `+0xC6` |
| 3 | HOUSE | 0xCE | 0x9D397C | 0x48EA70 | 0x48EF50 | `+0xC2` | `+0xC6` |
| 4 | WALL | 0xEF | 0x9D3C88 | 0x432210 | 0x54FFD0 | `+0xC6` | `+0xCA` |
| 10 | BOX | 0xCD | 0x9D37CC | 0x489EA0 | 0x48A1F0 | none | none |
| 13 | SWITCH | 0x107 | 0x9D3BEC | 0x434040 | not read | | |
| 14 | PATH | 0xCE | 0x9D3B50 | 0x4352B0 | not read | | |
| 18 | KEG | 0xC2 | 0x9D3A18 | 0x48F740 | 0x48FA50 | none | none |
| other | | 0xC2 | 0x9D3D78 | 0x416A50 | base | | |

Full `ITEMCLASS` list in `STD.SET`: 1 GATE, 2 OBSTACLE, 3 HOUSE, 4 WALL, 5 TERRAIN, 6 WEAPON, 7 POTION, 8 GOLD, 9 ENHANCER, 10 BOX, 11 LADDER, 12 WAVE, 13 SWITCH, 14 PATH, 15 MISSION, 16 ARMOR, 17 MISC, 18 KEG, 19 CROSS, 20 PTERRAIN.

So h3 was right (class 1 gate HP `+0xC2`, class 4 wall HP `+0xC6`). The i30a labels "generic destructible" and "wall piece" are really OBSTACLE (class 2) and HOUSE (class 3). The i30b "tower" handler `0x54FFD0` is the WALL class (4); towers are WALL items with `StructionType: Tower`. The `+0xC6 > 0` test in the gate interact check `0x428600` is the gate's MAX HP, not its HP (see 4.1).

**CONFIDENCE.** [C].

**EVIDENCE.**
- Factory `0x49EA90`: `cmp [T+0], 1 / 2 / 3 / 0xA / 0x12 / 4 / 0xD / 0x11 / 0xE / 0xF / 0x13` with `operator new` sizes and constructor calls as in the table (dis `0x49EACC`..`0x49EFFF`). The load twin `0x4820D0` uses the same sizes.
- Init methods (vtbl+8): gate `0x48C360`: `+0xC6 = T+0x5E; +0xC2 = +0xC6; +0x52 = T+0x62; +0xCE = T+0x66; +0xCF = 0; +0xD1 = 0; +0x7E = 0x200`. Obstacle `0x43D730` and house `0x48EB80`: `+0xC6 = T+0x5E; +0xC2 = +0xC6; +0x52 = T+0x62`. Wall `0x449A30`: `+0xCA = T+0x5E; +0xC6 = +0xCA; +0xCE = T+0x67; +0xE6 = 0; +0x52 = T+0x62`. Box `0x489FB0`: `+0x52 = T+0x62; +0xC8 = T+0x66; +0xC9 = 1; if T+0x25E: +0x7E = 0x200`.
- Script: `get_gate_max_hp` `0x650C10` reads `+0xC6` through the gate cast vtbl+0x4C (`0x48E900`), `set_gate_hp` `0x650C90` writes `+0xC2`, `set_gate_max_hp` `0x650CF0` writes `+0xC6`; `get_wall_hp` `0x650D50` and `set_wall_hp` `0x650DB0` use the wall cast vtbl+0x58 (`0x493320`) and `+0xC6`. None of the setters runs a level step or the fire test.
- Shipped data: 23 `.pro` with `ItemClass: WALL` / `ItemType: Castle Wall`, 23 GATE, 11 BOX, 5 HOUSE, 2 OBSTACLE, 1 KEG, 1 Switch; 6 files have `StructionType: Tower`.

### 1.2 HP source, damage levels and the `.pro` level block

**ANSWER.** `HP` in the `.pro` is `T+0x5E`; `ModelLevel` is `T+0x62` (number of levels above 0). An item starts at level `+0x52 = ModelLevel` with full HP and steps DOWN to 0. Level 0 uses the base `Model` of the `.pro`; level `L >= 1` uses `ModelName[L-1]` (`T+0x77+4(L-1)`), falling back to the base model when that entry is empty. The step from level `L` to `L-1` happens when `HP <= LevelMargin[L-1]` (`T+0x67+4(L-1)`), with the transition kind byte `T+0x97+(L-1)`.

`StructionType` values (`T+0x1C`): TOWER 1, WALL 2, GATE 3, WOODGATE 4, WOODDOOR 5, TRUNK 6 (strings `0x9D4464` "WALL", `0x9D445C` "GATE").

Level block key order after the code/name line, by class (`0x4A0160`):

| class | keys in order |
|---|---|
| GATE (1) | `HP`, optional `notBlock` (`T+0x3E`), optional `NeedKey` (`T+0x66`), `ModelLevel`, then per level: `LevelMargin` value, then `AnimName` (kind 0) or `ModelName` (kind 1) optionally followed by `AnimName` (kind 2) |
| OBSTACLE (2), HOUSE (3), ItemType 4 (Castle Wall) | `HP`, `ModelLevel`, then per level: `LevelMargin`, then one of `AnimName` (0), `ModelName` (1) [+ `AnimName` (2)], `AddModelName` (3), `ModelName2` (4) |
| BOX (10), KEG (18) | optional `NeedKey` (`T+0x66`), `ModelLevel`, then per level (no `LevelMargin`): `AnimName` (0) or `ModelName` (1) [+ `AnimName` (2)] |

Example (`Door/WoodGate.pro`): `Model: wood_door_Broken_by_batterram.am1` (level 0), `HP: 1500`, `ModelLevel: 1`, `LevelMargin: 0`, `ModelName: wood_door.am1`, `AnimName: default` (kind 2). Tower `abtower_ext.pro`: `HP 1000`, `ModelLevel 1`, `LevelMargin 0`, `ModelName abtower_ext.SMO` (kind 1).

**CONFIDENCE.** [C]; the WALL branch is selected by `ItemType == 4` in the decompile (`param_2[1] == 4`), consistent with the data, [S] that no WALL uses another ItemType.

**EVIDENCE.** `0x4A0160` lines 180-300 of the dump; `0x4A3F20(level)`: level 0 or empty `T+0x73+4*level` returns the base model id `T+6`, else loads `ITEM\<dir of T+0x10>\<name>`; `0x4A39F0` keeps a per-level reference count at `T+0x9B+4*level` and an animation group at `T+0xAF+4*level` (`ANIM\` + model name, shared between levels using the same model).

**SetLevel `0x4F1760(level)` (vtbl+0x18)** [C]: no-op when the level is unchanged. If the model id differs: the emitters `+0x9A/+0x9C` are detached, the physics body (`model+0x5C`) is unlinked and kept, the model transform fields (`+0x60..+0x74`), collision kind `+0xB8` and its shape data (kind 1: `+0xBC..+0xC8`; 2: `+0xCC` 6 dwords; 3: `+0xE4` 5 dwords) are saved, the model is destroyed and a new one is created (position `+0x56`, yaw `+0x62`, scale `+0x6A`, layer 10 when ItemType 6 else 1), clip `"default"` played when the level has an animation group, the body re-linked and the saved fields restored, emitters re-attached. Then `+0x52 = level`, vtbl+0x40(level), and the old level's model reference is released (`0x4A3E30`). Without a loaded model only `+0x52` changes.

### 1.3 Who can damage what, and by how much

**ANSWER.** (attacker power functions as in FACTS 669: melee `0x5104F0`, ranged `0x510BF0`, both times 0.5.)

| class | melee (event 1, sub 1) | arrow 0x40 (sub 1) | fire/explosive 0x2000 (sub 1) | siege 0x4000 (sub 2) |
|---|---|---|---|---|
| GATE | gate closed, not invulnerable (`+0xCF == 0`), reach `0x49A010(att,1)`, attacker type name "LAHIRE" or BodyShape `+0x118 == 0xB` (ram); `d = power*0.5`, x3.0 for LAHIRE | yes | yes | yes |
| OBSTACLE | reach `0x49A010(att,0)` and LAHIRE only | yes | yes | yes |
| HOUSE | never | never | never | yes |
| WALL | not invulnerable (`+0xE6 == 0`), reach mode 0, BodyShape 0xB (ram) only; LAHIRE cannot | yes | only when mission id `DAT_00A58FA7 == 4` | yes |
| BOX | see 4.6 (no HP) | | | |
| KEG | no | no | yes | yes (FACTS 680) |

Corrections to i30a/FACTS 668:
- GATE: the "closed" (`+0xD1 == 0`) and "not invulnerable" tests apply to ALL four event kinds, not only melee. An open, opening or closing gate takes no damage at all. Every damage event also sets `gate+0xD0 = 1` (was attacked) before the tests.
- OBSTACLE and HOUSE: transition kinds 0 AND 2 both start the fade (`model+0x38 = clock`, `model+0x30 = -0.2`); kind 1 is a plain level change; any other kind aborts. OBSTACLE spawns both hit effects (`T+0x17A`, `T+0x17E`) on every accepted melee hit only; HOUSE spawns them only when a level step happened.
- WALL: all five transition kinds exist (0 anim; 1 old model kept as a fading ghost at `+0xD2`, rate -0.3, then vtbl+0x18, +0x20, +0x1C; 2 SetLevel + anim; 3 `+0xDE = level-1`, `0x492E20(level-1)` then SetLevel; 4 SetLevel). The two effects and the sound `T+0x239` play only when the step reached level 0 with HP 0.
- One step per hit in every class. Zero damage or level 0 aborts.

Destruction (`level == 0 && T+0x62 != 0 && HP == 0`):
- GATE: sound/event `T+0x239` (`0x4950A0`) and `0x48D4B0(0)` (blockers off).
- OBSTACLE: `0x493060(0)`: navigation box `T+0x1C7` (6 floats) removed through `0x6AFB10` (mode by `T+0x1E7`: 0, 1, 2), model collision kind `+0xB8 = 0` and body disabled (`0x6AD980(body, 0)`).
- HOUSE: `0x48F360(0)` is an empty stub (returns 1); nothing else.
- WALL: effects and `T+0x239` only; no blocker change in the handler.

**Rewards / kill handling.** None. No handler grants gold, experience or statistics; the only side effects are the HUD target (`0x6FE340(item+6)` when the attacker is the main character `DAT_00A47C36`; GATE and OBSTACLE on melee and arrows, WALL on arrows only), effects, sounds and blockers. Scripts observe destruction through `get_gate_hp` / `get_wall_hp`.

**CONFIDENCE.** [C] for the tables; reach test `0x49A010` internals stay [S] (FACTS 672, not re-read).

**EVIDENCE.** `0x48CAF0` (all four arms test `+0xCF`, sub-kind, `+0xD1`), `0x493680`, `0x48EF50`, `0x54FFD0`; damage writers `0x48C8C0 / 0x48C990 / 0x48CA30` (gate `+0xC2`), `0x451F20 / 0x492B10 / 0x492BB0` (wall `+0xC6`).

### 1.4 Collapse time constant `0x9D0338`

**ANSWER.** `0x9D0338` is a DOUBLE = 1000.0 (bytes read from the image; `fdivr qword [0x9D0338]` at `0x4A91F1`). The dump shows 0.0 only because it prints the low dword. Fade finished when `clock - model+0x38 > 1000.0 / |model+0x30|` ms:

| rate (`model+0x30`) | used by | duration |
|---|---|---|
| -0.3 (`0xBE99999A`) | gate kind 2, wall ghost (`+0xD2`) and wall flag model (`+0xDA`) | 3333.3 ms |
| -0.2 (`0xBE4CCCCD`) | obstacle, house | 5000 ms |
| -0.5 (`0xBF000000`) | box (FACTS 679) | 2000 ms |

A rate of exactly 0 counts as finished at once.

**CONFIDENCE.** [C].

**EVIDENCE.** `python rd(0x9D0338, 8) = 1000.0`; users `0x48E270` (gate), `0x48F380` (house), `0x4928F0` (obstacle), `0x4A9180` (wall per-frame).

"Finished" predicate (vtbl+0x44; used by the save code to drop dead items, FACTS 390) = level 0, `T+0x62 != 0`, HP 0 and, by `T+0x97` (kind of level 0... the first kind byte): 0 = model gone or (fade done and clip `0x41D280` finished); 1 = at once; 2 = model gone or (fade done and clip finished).

Wall per-frame `0x4A9180` [C]: deletes the ghost `+0xD2` when its fade is done and releases its level model (`0x4A3E30(+0xD6)`); the add-model `+0xDA` (created by kind 3, `0x492E20`: a second model of level `+0xDE` at the same transform, clip "default") is, once `0x46CA50() <= 0` [S meaning: its clip ended], switched to clip `"f_idle"` and faded at -0.3, then deleted; `+0xE4` tracks a registration made by `0x478B40` while level > 0 and visible [S purpose].

### 1.5 Tower fire

**ANSWER.** [C] (FACTS 676 stands, now with the class settled): WALL class only. After every event (even a rejected one) and at model creation `0x490110`: if `DAT_00A58FA7 != 4`, `HP(+0xC6) != 0`, `maxHP(+0xCA) != 0`, `HP*100/maxHP < 50` (integer), `T+0x1C == 1` (TOWER) and the model exists: emitters `towerfire.txt` (id in `+0x96`) and `towerfiresmoke.txt` (`+0x98`) are created once at the item position with the item yaw and attached to the model. A tower at HP 0 does not get the fire (the `HP != 0` test). Nothing removes the emitters when HP rises again. The fire has no gameplay effect (no damage, no AI reaction).

### 1.6 Save fields

**ANSWER.** [C] Section 10 writes each live item through vtbl+0x70: the base record (`0x481BA0`, includes level `+0x52`) followed by a raw class tail starting at `+0xC2`:
- GATE `0x481470`: 0x19 bytes `+0xC2..+0xDA` (HP, max HP, `+0xCA`, locked `+0xCE`, invulnerable `+0xCF`, attacked `+0xD0`, state `+0xD1`, `+0xD2`, blocker cache count `+0xD3` and pointer `+0xD7`). Post-load `0x481540`: `+0xD3 = +0xD7 = 0`; state 2 -> 0 and 3 -> 1 (a closing gate loads closed, an opening gate loads open; state 4 is kept).
- WALL `0x481A70`: 0x2D bytes `+0xC2..+0xEE`. Post-load `0x481B40`: `+0xD2 = +0xDA = +0xE7 = +0xEB = 0` (ghost and add-model pointers dropped).
- Model re-creation after load re-runs the gate pose (4.1) and the tower fire test.

### Go spec (structures)

```go
type ItemClass int // STD.SET ITEMCLASS index: Gate=1 Obstacle=2 House=3 Wall=4 Box=10 Keg=18

type Structure struct {
    HP, MaxHP int32 // .pro HP (T+0x5E); gate/obstacle/house +0xC2/+0xC6, wall +0xC6/+0xCA
    Level     int32 // starts at ModelLevel, 0 = base Model
    Invulnerable bool // gate +0xCF, wall +0xE6
}

// fadeMs = 1000 / |rate|: gate -0.3 (3333 ms), obstacle/house -0.2 (5000 ms), box -0.5 (2000 ms)

func (s *Structure) OnEvent(ev Event) {
    d := float32(0)
    switch s.Class {
    case Gate:
        if ev.Kind is 1, 0x40, 0x2000, 0x4000 { s.Attacked = true }
        if s.Invulnerable || s.GateState != 0 { return }
        // melee: sub 1, reach(att, 1), LAHIRE or shape 0xB; d = power*0.5 (*3 LAHIRE)
        // 0x40/0x2000: sub 1, d = ranged*0.5; 0x4000: sub 2, d = float(proj+0x72)
    case Obstacle: // melee LAHIRE only (reach mode 0); 0x40/0x2000/0x4000 as gate; no closed test
    case House:    // 0x4000 sub 2 only
    case Wall:     // !Invulnerable; melee shape 0xB only; 0x2000 only if missionID == 4; 0x40; 0x4000
    }
    s.HP = int32(max(float32(s.HP)-d, 0)) // truncation
    if s.Level == 0 || d == 0 { return }
    if s.HP <= T.LevelMargin[s.Level-1] { step(T.Kind[s.Level-1]) } // one step only
    if s.Level == 0 && T.ModelLevel != 0 && s.HP == 0 { destroy() } // per class, see 1.3
    // wall: afterwards always run the tower fire test (1.5)
}
```
Go today: only the HP getters/setters exist (`builtins_units.go:1560-1565`, `builtins_m8b.go:698`); no damage, levels, fade, fire or save tail.

---

## 2. Fog of war / vision mask

FACTS 564-567 stand except for the corrections below.

**ANSWER.**
- **Who reveals** [C, relation meaning S]: every live unit that is not dead/hidden (`0x42D0E0`), whose type BodyShape `+0x118` is not 2 or 7 and class `+2 != 0`, and whose nation equals the hero's nation OR whose nation's relation record toward the hero's nation has status byte `+3 == 4`. Correction to FACTS 564: the second test is not a "controller byte"; it is `0x4B42E0(unitNationRecord, heroNation)` = `nationRec + 0x55 + (heroNation-1)*0xF4`, byte `+3` (status 4, presumably allied). Territories owned (`+0x38 > 0`) by the hero's nation or by such a nation also reveal their shapes. Radius per unit `u+0x3C1` (default `VISION_R` 2000; `0x43BEF0` also forces 2000 on one unit [S: debug/spawn helper]).
- **Reveal slots** [C]: ten slots with 1-based ids 1..10 (index = id-1; FACTS 565 "+0x2F8 used, +0x302 kind" are the arrays for index 0..9, the setters write `+0x2F7+id` and `+0x301+id`). Writers: `0x7196E0(id, x1, y1, x2, y2)` rectangle (kind 0), `0x719770(id, x, y, r)` circle (kind 1), `0x7197F0(id, 8 coords)` quad (kind 2), `0x7198D0(id)` clear. They are reached from script built-ins 0x189..0x18C (`0x65F740`, `0x65F780`, `0x65F7D0`, `0x65F820`; Go names `set_minimap_rectangular_vision_area_enable`, `..circular..`, `..quadrilateral..` and the disable) and from the console.
- **`enable_fog_of_war`** [C]: NOT a script built-in. It is a debug console command (`0x454C80` -> `0x456990(arg)`): argument 0 (fog off) sets slot 10 to the whole world rectangle (world bounds at `DAT_00A45F3E+0x48`), any other value or no argument clears slot 10. `toggle_fog_of_war` (`0x456A40`) flips `DAT_00A4F3AE` and does the same. Scripts never call them; a script that wants no fog uses a vision area.
- **Cadence** [C]: `0x70EC50` rebuilds the whole mask whenever the game clock `DAT_00A500BA` is greater than the last rebuild stamp `+0x474`, i.e. once per frame in which the clock advanced; it needs the minimap enabled (`+0xE`), the mask allocated and a valid stage. There is no accumulation.
- **Resolution and mapping** [C]: 200 x 200 cells covering the current minimap WINDOW (not the world): `kx = panelW / ex`, `ky = panelH / ey` with the window extents of the current zoom; cell = `((x - winX) * kx, (winTop - y) * ky)`, unit positions truncated to int first. With the shipped 200-pixel panel one cell is `ex/200` world units.
- **Explored vs visible** [C]: there is no explored state. The mask is cleared and rebuilt each time; what leaves vision is dark again.
- **Effects** [C]: half-black overlay texture (`0x80000000` where hidden), unit and gold markers drawn only on visible cells, other-unit markers only in RTS mode, and in RTS mode hostile unit models with their weapons and effects are hidden when outside the window or on a hidden cell (`0x7190B0`; cheat byte `DAT_00A6A5BC` disables). Outside RTS mode nothing in the 3-D view is hidden.
- **AI** [C at xref level]: no AI or targeting code reads the mask or `u+0x3C1` (readers of `+0x3C1`: `0x70EC50` only; writers `0x4F8550`, `0x43BEF0`, `0x65F980`, `0x65F9E0`). Fog is presentation only.
- **Saved** [S]: not saved. The minimap object is rebuilt on load (`0x70E1D0`, `0x715D50`, i11 line 22), which also clears the ten slots, and the mask is recomputed from units. Unit `+0x3C1` lies inside the unit record and so survives [H]. A script-set vision area is therefore lost by a load unless the script sets it again [S].
- **Territory ping writer** (open in Q4.32) [C structure, S conditions]: `0x4E4BB0` (world update `0x4E5FC0`) checks ONE territory per call (round-robin cursor `+0x1D`), only territories with owner `+0x38 != -1` and `+0x45 == 0`. It scans all units for an intruder: unit `+0x22 < 4`, nation != owner, BodyShape not 2/7, class not 0/8/9, `0x432B90() == 0`, alive, not of a nation whose relation to the owner has status 4, and inside any shape of the territory. `+0x46 = intruded`; on the 0 -> 1 edge `+0xDC = clock` (the 60 s ping of FACTS/i30d G4). Script built-in 0x18D (`0x65F850(territory, nationName)`) sets the owner (`"Neutral"` -> -1 when the name is unknown) and clears `+0x46`. The first half of the same function posts the hero enter/leave territory messages with a 4000 ms cooldown.

**Go spec.**
```go
// per frame (when the game clock advanced), before drawing the minimap:
mask.Clear()                                   // [200][200]bool, window-relative
for u in units (any order):
    if dead(u) || shape(u) == 2 || shape(u) == 7 || class(u) == 0 { continue }
    if u.Nation != hero.Nation && relation(u.Nation, hero.Nation).Status != 4 { continue }
    fillCircle(int(u.X)-win.X, win.Top-int(u.Y), u.VisionR)   // VisionR default 2000
for t in territories: if t.Owner > 0 && (t.Owner == hero.Nation || status 4) { reveal(t.Shapes) }
for id := 1; id <= 10; id++ { if slot[id].Used { reveal(slot[id]) } }   // script areas; cleared on stage change/load
// RTS mode only: hostile unit hidden in 3-D when outside the window or !mask[cell]
```
Go today: the vision-area built-ins and `set_unit_vision_range` exist as state only; no mask, overlay, marker gating or RTS hiding. There is no script `enable_fog_of_war` to add.

---

## 3. Type-2 task handlers 11 / 12 / 14 and dispatcher `0x5322C0`

**ANSWER.** The three handlers are the shared ones already in FACTS 262-263 ([C]); two argument details were missing. The dispatcher table of FACTS 260 is confirmed.

Dispatcher `0x5322C0` (type 2 = light general) [C]: dead (`0x42D0E0`) -> 1; `set_unit_attack_behaviour(u, "NEAREST")`; `task = 0x6520D0(u)`; if in a hit/knock/die action (`0x6512D0`): when `task == 7` and `task_para(1) == 0` end the task and the leader's task if also 7, return 1; else switch: 0, 3, 4 -> `0x536390`; 1 -> `0x536A40`; 6 -> `0x5370D0`; 10, 18 -> `0x5377B0`; 11 -> `0x545D50`; 12 -> `0x545EA0`; 13 -> `0x537F90`; 14 -> `0x546050`; 17 -> `0x538140`; 19 -> `0x538730`; 5, 7 and everything else (2, 8, 9, 15, 16, >= 20 including SPECIALn 100+) -> return 1.

`0x545D50` RETREAT [C, dis `0x545D89`]: `give_order(u, 14, prio 99, teamFlag 1, p1 = task_para(1), 0, 0, 0, timeout 30000)`; then if `0x653F30(p1, u) == 1` or `task_para(3) < 1`: `0x656410(u)`, `0x657610(u)`, `0x652370(u)` (end task), `0x6619D0(u, 11, 99, 0, 0, 0, 0)`.

`0x546050` APPROACH_PLACE [C, dis `0x546077`-`0x5460AA`]: `give_order(u, 14, prio 1, teamFlag = task_para(2), p1 = task_para(1), 0, 0, 0, timeout 3000)`. The timeout is **3000 ms** (`push 0xBB8`), and the team-propagation flag comes from task parameter 2.

`0x545EA0` RTS_MOVE_TO: as FACTS 263 (height gate `abs(trunc(p3 - z)) <= 30` and planar radius).

**Differences in Go (`internal/ai/dispatch.go` `type12Task`, `civil.go`).**

| item | original (type 2) | Go |
|---|---|---|
| tasks 11/12/14 routing | shared handlers | routed (present) |
| APPROACH_PLACE timeout | 3000 ms | 30000 (`civil.go:158`) |
| APPROACH_PLACE team flag | `task_para(2)` | not passed |
| RETREAT team flag | 1 | check `order()` helper; not visible in the call |
| RETREAT end | also calls `0x656410` and `0x657610` before ending | only `EndTask` + queue clear |
| RTS_MOVE_TO end test | height gate on p3 plus PLANAR distance | 3-D distance, no height gate, TODO comment still claims a mangled gate (`civil.go:175`) |
| task 0 | `0x536390` (engage arm) | falls to the bottom, returns 1 for type 2 |
| task 1 ATTACK_PLACE | own handler `0x536A40` | `engage` |
| task 6 DEFEND_PLACE | `0x5370D0` | `engage` |
| tasks 10, 18 | `0x5377B0` | `engage` (TODO noted) |
| tasks 13 / 17 | `0x537F90` / `0x538140` (type-2 own bodies) | `rtsAttack` written from type-1 `0x535870` / `0x535A20` |
| task 19 | `0x538730` | `engage` |
| SPECIALn (100+) | no-op, return 1 | `engage` |
| tasks 2, 8, 9, 15, 16 | no-op | no-op (matches) |

**CONFIDENCE.** [C] for the original side; the Go column was read from the working tree. The type-2 bodies `0x536A40`, `0x5370D0`, `0x5377B0`, `0x537F90`, `0x538140`, `0x538730` were not decoded here [?].

---

## 4. Gates, garrison, workshop, recruit, selling, containers

### 4.1 Gate state machine and interact eligibility

**ANSWER.** State byte `gate+0xD1`: 0 closed, 1 open, 2 closing, 3 opening, 4 close pending (blocked).

| from | trigger | action | to |
|---|---|---|---|
| 0 | event 0x20 (GATE_OPEN order) or 0x200 (interact) | clip `"f_open"`, sound `T+0x231` | 3 |
| 3 | per frame `0x48C4D0`: clip finished (`0x48C890() <= 0`) | `0x48D4B0(0)` blockers off | 1 |
| 1 | event 0x20 or 0x200 | `0x48D4B0(1)`: ok -> clip `"f_close"`, sound | 2 |
| 1 | same, but `0x48D4B0(1)` returns 0 | nothing plays | 4 |
| 4 | per frame: retry `0x48D4B0(1)` every frame; when it succeeds clip `"f_close"`, sound | 2 |
| 2 | per frame: clip finished | | 0 |
| 2, 3, 4 | events 0x20 / 0x200 | ignored | |

New facts [C]:
- State 4 is not a dead end: the gate closes by itself as soon as the gateway is clear.
- The blockers are re-inserted at the START of closing and removed at the END of opening.
- "Occupied" (`0x48D4B0(1)`, only when `T+0x3E` (`notBlock`) is 0): scene objects in the box gate position +-300 (200.0 + 100.0) that are unit actors (`model+8 == 0xB`) whose unit is a class-8 engine, mounted (`0x430190`) or BodyShape 2, within planar distance^2 <= 90000.0 (`0x9D3968`, 300 units). Foot soldiers never block a closing gate.
- Model creation (`0x48C670`): state 1 -> clip `"f_opened"` and blockers off; state 0 -> `"f_closed"` and blockers on. Level change (`0x48C760`): in state 1 or 4 the new model's collision is disabled.
- A gate takes damage only in state 0 (1.3). Destroyed gate: blockers off for good.
- Interact (event 0x200) needs `gate+0x7E != 0`, sub-kind 1 and `0x428600(unit)`; the toggle itself additionally needs `gate+0xCE == 0` (`NeedKey` from the `.pro`, i.e. locked gates ignore interact). If the gate is still in state 0 after the handler (locked or just asked to open... state 3 is not 0, so effectively: locked or refused) the unit's `+0x2E5` is set to the gate id.

`0x428600(unit)` [C]: false in a cut scene (`0x428B70`) or when the unit is not shown (`+0x2ED`). If the gate has a nation (`+8 != 0`) different from the unit's: the item must be class 1, the unit's bearing in the gate frame (`0x41AF80`) must NOT be inside (-90, 90) degrees, the gate's MAX HP (`+0xC6`) must be >= 1 and `T+0x1C != 5` (a foreign WOODDOOR cannot be operated). Then for any gate: a destroyed gate (class 1, max HP > 0, HP `+0xC2 == 0`) is refused; else distance^2 from the gate reference point (`0x499930`) to the unit <= 40000.0 (200 units).

**CONFIDENCE.** [C]; which side "(-90, 90)" is (inside or outside the walls) stays [S].

**Go spec.**
```go
func (g *Gate) Toggle() { // events 0x20 and 0x200
    switch g.State {
    case Closed: play("f_open"); sound(T.Snd231); g.State = Opening
    case Open:   if g.insertBlockers() { play("f_close"); sound(T.Snd231); g.State = Closing } else { g.State = ClosePending }
    }
}
func (g *Gate) Tick() {
    switch g.State {
    case Closing:      if clipDone() { g.State = Closed }
    case Opening:      if clipDone() { g.removeBlockers(); g.State = Open }
    case ClosePending: if g.insertBlockers() { play("f_close"); sound(T.Snd231); g.State = Closing }
    }
}
// insertBlockers fails when !T.NotBlock and an engine, mounted unit or shape-2 unit is within 300 (planar).
// load: Closing -> Closed, Opening -> Open.
```

### 4.2 Camp / barrack garrison spawner `0x467590`

**ANSWER.** [C for the body, S for the call cadence] There are NO timers. Each call (place virtual method, vtable entry `0x9D0790`; per place tick per i30a) spawns at most one unit, and only when the place rectangle is completely empty.

```
if leaderType(+0x7B) == 0 && queueCount(+0x122) == 0: return
if leaderType != 0:
    if leaderRecno(+0x79) == 0:
        if !rectEmpty(): return            // 0x46DA90: no live unit of ANY nation with x in [+0x39,+0x45], y in [+0x3D,+0x49]
        u = createUnit(leaderType)         // 0x51DFC0
        set nation (0x5089E0(type+0x149)), u+0x102 = 1 (AI), names u+0x7F = place+0xC1, u+0x3D = place+0x81
        pos = rect centre, z = terrain height (or place z +0x31); heading = place+0x35 (rad; desired = deg)
        u.group(+0x31) = place+0x7F
        if type+0x149 > 2: make team (0x447600) and add every existing unit with the same group (0x438F80)
        training mode (0x4CD510() == 2): u+0x10C = 2, u+0x10E = 0
        if place+0x101 != 0: queue order (id +0x101, prio +0x105, p1..p4 +0x106/+0x10A/+0x10E/+0x112, deadline clock + (+0x11E))
        place+0x79 = recno; level up to place+0x7D (0x523190); auto-upgrade when u level(+0x104) < 4 (0x4A95A0); full HP
        return
    if leader no longer valid (0x428B70(leaderRecno) != 0): memset(place+0x79, 0, 0xC3); return   // whole garrison block cleared
if queueCount == 0: memset(place+0x79, 0, 0xC3)                  // leader alive, nothing queued: block cleared
elif counts[0](+0x12C) == 0:
    if queueCount < 2: memset(...) else { queueCount--; shift types(+0x124) and counts(+0x12C) down by one }
elif rectEmpty():
    u = createUnit(types[0](+0x124)); AI; group = place+0x7F; join the group leader's team (0x51FE60 -> 0x438F80)
    pos/heading as above; rally order as above
    if followTarget(+0x13C) valid: give_task(u, FOLLOW_UNIT 10, prio 5, target +0x13C) executed at once (0x4E4520 + 0x527FB0)
    level up to levels[0](+0x134); auto-upgrade when level < 4; full HP; training mode: u+0x10C = 2
    counts[0]--
```
Queue capacity 4 entries (`0x467EA0(type, group, n, level)`: refused when `+0x122 >= 4`; sets `place+0x7F = group`; adds `n` to the owner's counter `(+0x6D)+0x1CA`). Because the rectangle must be empty, the next unit appears only after the previous one walked out; that walk is the only pacing. Note the quirk: when the leader is alive and the queue is empty the whole block `+0x79..+0x13B` is zeroed, so the place forgets its leader and rally order.

**Go spec.** As the pseudo-code; do not add a spawn interval. `number_of_people_by_nation_in_place` etc. count `+0x7B != 0` or pending counts as present (FACTS 57).

### 4.3 Workshop production queue

FACTS 681-682 stand, with these completions [C]:
- Stamp rule (dis `0x46AC26`-`0x46AC49`): `stamp = clock; if last(+0x2F06) <= clock { stamp = last + 1 }; last = stamp`. Since `last` starts far below the clock this is in practice a sequence counter `last+1` (i30a had the comparison reversed); the order stays FIFO.
- Enqueue increments the per-type counter `+0xCC+4i`; completion and cancel decrement it; limit 20 per type counts queued plus in-progress, not units alive.
- Payment is done by the UI confirm `0x6EA1A0`: for each type `i` it calls `0x46AB40(type, group 9999, "", "")` `wanted[i]` (`ui+0x62+4i`) times, then `ui.gold(+0x41) -= ui.pending(+0x45)` and writes the result back by workshop fund mode `place+0x79`: 0 -> global gold `DAT_00A596C4`; 1 or 2 -> the workshop's own fund `place+0x2F0A`. Open (`0x6EA020`) loads `ui+0x41` from the same source. The enqueue's own `funds(+0xF0) < cost` test reads a different field (`+0xF0`, i16) that the UI never decrements [S: a per-place budget cap].
- Units built from the UI get group 9999 (unassigned).

**Go spec.** `Confirm(wanted []int)`: enqueue each, then deduct the UI's pending total from the global gold (mode 0) or the workshop fund (modes 1, 2). One build at a time, lowest sequence first.

### 4.4 Barrack recruit

FACTS 544 stands. The queue behind `0x468CD0` is now decoded [C]:
- `0x468CD0(type, group, n)` appends a 10-byte record `{i16 type, i32 group, i32 n}` to the barrack's pending list (`barrack+0x89`, dynamic array created in `0x468410`).
- Consumer `0x468600` (barrack tick): refreshes `+0x93 = ftol(pool ...)`; if the linked facility (`place id barrack+0x91`, vtbl+0x18) has an EMPTY spawn queue (`+0x122 == 0`) and the pending list is not empty: take record 1, `0x467EA0(type, group, 1, level = barrack+0x98)` (one unit into the garrison spawner of 4.2), post `0x4BB950(7, 5, x, y, z, 0, 5000, 0, 0)` [S: a MOVE_TO_TARGET order, priority 5, timeout 5000 ms, target from three hidden `__ftol` values], `record.n--`, and delete the record at 0 (`0x468D20`).
- So recruits are released strictly one at a time: barrack list -> facility queue (one entry of count 1) -> spawner (needs the empty rectangle). Recruit level = `barrack+0x98` (default 1, overridden from the barrack setup record `+0xAC` in `0x468790`).

**Go spec.** `Recruit` appends `{type, group, n}`; each barrack tick moves one unit to the facility queue when that queue is empty; the spawner of 4.2 creates it.

### 4.5 Buy screen: sell path

**ANSWER.** [C for flow and formula; S for two field names] Selling = carrying an item that came from the bag (`+0x241 != 0`) and releasing it (state 1 with button-up `0x594900`, or state 2 with a click `0x594900` / `0x5940F0`) inside the seller rectangle (256,56)-(496,576). A second trigger `0x594360` (another mouse predicate, [S] right click) on a bag cell sells that entry directly without carrying.

Conditions: item type `CanSell` (`T+0x25D`) != 0 and the shop kind byte `shop+0x8D` matches: potions (ItemType 0x15, 0x17, 0x19) are bought back only by a shop with `+0x8D == 0`; everything else only by a shop with `+0x8D == 1`. Otherwise the item stays carried (state 2).

Price (dis `0x6C731F`-`0x6C7375`):
```
gold += ftol( float(T.Price(+0x2E)) * shop.SellingRatio(+0x7D, float)
              * (float(qty(+0x24B)) / float(rec.maxQty))          // rec = temp item record from 0x456CD0(type, level, T+0x2A): its +2 = T.MaxQuantity
              * float(level(+0x249) - T.MinLevel(+0x36) + 1) )
```
Truncation toward zero. Gold is the screen copy `+0x57` (written back to the global on close). The item is not added to the seller's stock: it is destroyed. State returns to 0.

**CONFIDENCE.** [C] formula operands and order; [S] that `-0x9E(%ebp)` is the record's max quantity and that `+0x7D` is `SellingRatio`; `o_out`/`c_out` close roles not read [?].

**Go spec.** `sellPrice = int(float32(price) * ratio * float32(qty)/float32(maxQty) * float32(level-minLevel+1))`; refuse when `!CanSell` or the potion/non-potion class does not match the shop kind; sold items vanish.

### 4.6 Breakable containers (BOX) and explosive chain

**ANSWER.** BOX has no HP: every accepted event drops ONE level, and reaching level 0 opens it. Handler `0x48A1F0` [C for the listed tests, S for the arms not fully read]:
- melee (event 1): only when `T+0x25E` (`OpenWithInteract`) == 0, sub-kind 1, reach `0x49A010(att, 0)`, attacker valid and not in a cut scene, and the attacker's NATION equals the main hero's nation (enemies cannot break boxes); level > 0.
- interact (0x200): only when `0x48BA00()` allows (the OpenWithInteract path) and sub-kind 1; sets `+0xC9 = 0`.
- arrows (0x40 / 0x2000): `OpenWithInteract == 0`, sub-kind 1, attacker of the hero's nation.
- siege (0x4000): sub-kind 2.
- Transition kinds 0 (SetLevel + clip), 1 (SetLevel), 2 (SetLevel + clip); no fade here.
- **Correction 2026-12-12 (i54):** the fade and the content re-roll apply only to OpenWithInteract boxes (0x48BA70). Broken boxes (OpenWithInteract == 0) are deleted when their clip ends (0x48B900); their content is not re-rolled, and a unique that has been handed out is skipped without a draw (0x48A1F0 l.99-102).
- At level 0: if content type `box+0xC2 != 0` and (content not unique `T'+0x25B == 0` or not yet handed out `0x472740`): create the content item at the box position with the box nation and yaw, pick-up sphere from its model, and a 0x52 carried-item record `0x456CD0(type, level box+0xC4, T'+0x2A, 0,0,0)`; then box collision off (`model+0xB8 = 0`, body disabled) and sound `T+0x231`.
- The per-frame method `0x48BA70` (FACTS 679) handles the unique-content re-roll and the -0.5 fade (2000 ms, see 1.4), then `+0xC9 = 1` removes the box. **Correction 2026-12-12 (i54): this holds for OpenWithInteract boxes only; broken boxes are not faded (see the note above).**

Explosive chain (KEG, FACTS 680, [C] not re-read): a keg hit by 0x2000 (sub 1) or 0x4000 (sub 2) while level > 0 steps down and posts two area events of kind 0x4000 at its position, radius 200.0: one for structures (sub 2) and one for units. Consequences from section 1.3: the structure event damages GATE (closed only), OBSTACLE, HOUSE and WALL with `d = float(keg+0x72)` and opens BOXes; another keg inside 200 units receives 0x4000 sub 2 and explodes in turn in the same event pass. The chain is limited only by each keg's level count.

**Go spec.** Box: `Level--` per accepted hit (hero-nation attackers only for melee and arrows); at 0 spawn the content once, disable collision, play the sound, fade 2000 ms, delete (**corrected 2026-12-12 by i54:** the fade is for OpenWithInteract boxes only; broken boxes are deleted when the clip ends). Keg: on 0x2000/0x4000 step and post both radius-200 events.

---

## 5. Path turn rate `0x4F2190` and blocked-path detour `0x4F7BF0`

### 5.1 Turn rate

FACTS 144-145 are confirmed [C]; nothing in them was [S]. Constants re-read: body degrees = `rad / pi * 180` with DOUBLES `0x9CFBF8` = pi and `0x9CFBE8` = 180.0; `0x9D74D0` = 33.0, `0x9D74CC` = 25.0, `0x9CFBA8` = 90.0; elapsed = `clock - unit+0x2A` as unsigned; the cap test is `cap <= step` (a step exactly at the cap is clamped). Rates k: shapes 4, 8, 9, 0xA, 0xB, 0xD -> 1.0; 5 -> 2.0; 6 -> 5.0; default 20.0.

Degrees per second at a steady frame rate: default 606, shape 6 151.5, shape 5 60.6, slow shapes 30.3. The cap (25 or 90 degrees per tick) matters only for frames longer than 41 ms (default rate).

### 5.2 Blocked-path detour

**ANSWER.** FACTS 146 needs one correction and the open parts are now closed.

- **Correction:** the angle constant `0x9D74C0` is a DOUBLE = **pi/2** (1.5707963), not pi (same low dword as pi, which misled i30b). The side-step is roughly PERPENDICULAR to the travel direction: `a = 90 deg + rand(25) deg`, negated when the angle from the travel heading (`+0x40A`) to the body heading (`+0x1A`) is < 180 deg; heading = `travel + a`.
- Phases 2 and 3 (unreachable from this function because the phase is kept modulo 2): `travel - 90 deg - rand(45) deg` and `travel + 90 deg + rand(45) deg`.
- Target = unit position + (cos, sin)(heading) * (rand(100) + 20), with a separate `rand(100)` for X and for Y (so the direction is not exactly the heading); z unchanged. `rand(n)` = `0x590540(n)` on the global generator `0xA45FA8`, range [0, n).
- Requirements: the target must lie in a sector (`0x523E50`), and the move request `0x505DD0(x, y, z, 100, 0, 0)` must succeed with a non-empty path. `0x505DD0` resets `wait(+0x3F6) = waitInit(+0x3FA)`.
- Second leg [C]: from the last node of that path, a point `node + (cos, sin)(travel heading +0x40A) * (rand(100)+20)` (again two rand calls) is searched with `0x66CB40(from, to, sector, radius, 0, 100, 0, 0, k)` and its nodes are appended to the path (`0x66FA00`, loop `0x66E8D0`). Radius = `BODY_R` (`DAT_00A3CC9C`) with `k = -1.0`; for class-8 engines other than BodyShape 0xB: `3.0 * extent` with `k = 0.5`, extent by shape type `T+0x1C3`: 1 -> `+0x1D3`; 2 -> max(|`+0x1D7`|, |`+0x1E3`|, |`+0x1DB`|, |`+0x1E7`|); 3 -> `+0x1FB`; default `2 * BODY_R`. So a detour is "step sideways, then forward along the original direction".
- State: `+0x3F2 = 1` (detour tried) after every call, cleared only by `0x422F10` (path clear, which `0x52DAA0` calls right before the detour and on normal path resets); `phase(+0x3EE) = (phase + 1) % 2`; `waitInit` starts at `INIT_W_C` (`0x4F8550`, also reset in `0x4C9930`), `+0x40A` (travel heading, radians) is written by `0x4360D0`, called from `0x52DAA0`: the body heading when the unit has no physics body, otherwise derived from the body velocity [S].

**CONFIDENCE.** [C]; the meaning of the `0x66CB40` trailing float `k` is [?].

**Go spec.**
```go
// called when wait < 1 and !detourTried, after clearing the path
side := deg2rad(90 + rand(25))
if angleFromTo(travelHeading, bodyHeading) < 180deg { side = -side }
h := travelHeading + side
tx := pos.X + cos(h)*float32(rand(100)+20)
ty := pos.Y + sin(h)*float32(rand(100)+20)      // second rand call
if inSector(tx, ty) && requestMove(tx, ty, pos.Z) && len(path) > 0 {
    n := path.Last()
    fx := n.X + cos(travelHeading)*float32(rand(100)+20)
    fy := n.Y + sin(travelHeading)*float32(rand(100)+20)
    path.Append(search(n, fx, fy, radius))      // radius: BODY_R, or 3*extent for engines except rams
}
detourTried = true; phase = (phase + 1) % 2
waitInit++; if waitInit >= MaxWC { waitInit = InitWC }; wait = waitInit   // in the caller 0x52DAA0
```
Go today: no detour and instant path turns (Q2.31 unchanged).

---

## Conflicts with earlier reports

- i30a "generic destructible / wall piece" are ItemClass OBSTACLE (2) / HOUSE (3); i30b "tower handler" is ItemClass WALL (4). h3's offsets were right.
- i30a/FACTS 678 "HP +0xC6 > 0" in gate interact is the gate MAX HP.
- i30a/FACTS 668: gate closed and invulnerable tests cover all damage kinds.
- i30a/FACTS 670: obstacle and house fade on kinds 0 and 2, not only 2.
- i30b/FACTS 146: detour angle base is pi/2, not pi.
- i30a workshop: stamp comparison reversed; effectively a sequence counter.
- i30d/FACTS 564-565: reveal test is a nation relation status, not a controller byte; reveal slot ids are 1-based; `enable_fog_of_war` is console only.
- i30a/FACTS 683: the garrison spawner has no timers ("timers not decoded" was a wrong expectation).

## Still open

- `0x49A010` reach test internals [S]; type-2 bodies `0x536A40`, `0x5370D0`, `0x5377B0`, `0x537F90`, `0x538140`, `0x538730` [?]; SWITCH (13) and PATH (14) item classes unread.
- Call cadence of the place method `0x467590` (vtable entry `0x9D0790`) and the hidden `__ftol` target of the barrack order `0x4BB950` [S].
- Meaning of relation status 4, of `0x432B90`, of the `0x66CB40` trailing float, and of the buy-screen predicate `0x594360` [S].
- Wall `+0xE4` / `0x478B40` registration and the add-model (`AddModelName`) clip test `0x46CA50` [S].

## FACTS lines to add/correct

Add:
- i31: item class = STD.SET ITEMCLASS index in type word T+0 (factory 0x49EA90): 1 GATE (0xDB bytes, vtbl 0x9D388C, handler 0x48CAF0), 2 OBSTACLE (0xCE, 0x9D3AB4, 0x493680), 3 HOUSE (0xCE, 0x9D397C, 0x48EF50), 4 WALL (0xEF, 0x9D3C88, 0x54FFD0), 10 BOX (0xCD, 0x9D37CC, 0x48A1F0), 13 SWITCH (0x107), 14 PATH (0xCE), 18 KEG (0xC2, 0x9D3A18, 0x48FA50); StructionType T+0x1C is separate: TOWER 1, WALL 2, GATE 3, WOODGATE 4, WOODDOOR 5, TRUNK 6 | 0x49EA90,0x4A0160 | C | i31#1.1
- i31: structure HP: gate/obstacle/house HP +0xC2, max +0xC6; wall HP +0xC6, max +0xCA; all from .pro HP (T+0x5E); level +0x52 starts at ModelLevel (T+0x62) and counts down; level 0 = base Model, level L = ModelName[L-1] (T+0x77+4(L-1)); step when HP <= LevelMargin[L-1] (T+0x67+4(L-1)), kind byte T+0x97+(L-1); resolves Q4.31 (h3 offsets right) | 0x48C360,0x43D730,0x48EB80,0x449A30,0x4A3F20 | C | i31#1.1, #1.2
- i31: .pro level block order: GATE HP, [notBlock T+0x3E], [NeedKey T+0x66], ModelLevel, per level LevelMargin + AnimName(0) | ModelName(1) [+AnimName(2)]; OBSTACLE/HOUSE/ItemType 4: HP, ModelLevel, per level LevelMargin + AnimName | ModelName[+AnimName] | AddModelName(3) | ModelName2(4); BOX/KEG: [NeedKey], ModelLevel, per level AnimName | ModelName[+AnimName], no margins | 0x4A0160 | C | i31#1.2
- i31: 0x9D0338 is a DOUBLE 1000.0: fade done when clock - model+0x38 > 1000/|model+0x30| ms: -0.3 gate/wall ghost 3333 ms, -0.2 obstacle/house 5000 ms, -0.5 box 2000 ms; rate 0 = done | 0x4A9180,0x48E270,0x48F380,0x4928F0 | C | i31#1.4
- i31: WALL (class 4) damage: +0xE6 invulnerable; melee only BodyShape 0xB (ram), arrows 0x40, 0x2000 only when DAT_00A58FA7==4, siege 0x4000 sub 2; five transition kinds (1 = fading ghost +0xD2 at -0.3, 3 = add-model +0xDA via 0x492E20); effects T+0x17A/T+0x17E and event T+0x239 only at level 0 with HP 0; no rewards in any structure handler | 0x54FFD0 | C | i31#1.3
- i31: structure save: section 10 vtbl+0x70 = base record + raw tail from +0xC2: gate 0x19 bytes (post-load 0x481540: +0xD3=+0xD7=0, state 2->0, 3->1), wall 0x2D bytes (post-load 0x481B40 zeroes +0xD2,+0xDA,+0xE7,+0xEB) | 0x481470,0x481A70 | C | i31#1.6
- i31: gate per-frame 0x48C4D0: state 3 -> 1 when clip done (then blockers off), 2 -> 0 when clip done, 4 retries 0x48D4B0(1) every frame and starts closing when clear; model creation 0x48C670 plays f_opened / f_closed | 0x48C4D0,0x48C670 | C | i31#4.1
- i31: gate close blocked (0x48D4B0(1), only when T+0x3E notBlock == 0) by a class-8 engine, mounted unit or BodyShape 2 unit within planar distance^2 <= 90000.0 (0x9D3968) among scene actors in a +-300 box; foot units never block | 0x48D4B0 | C | i31#4.1
- i31: fog reveal slots have 1-based ids 1..10: 0x7196E0 rect, 0x719770 circle, 0x7197F0 quad, 0x7198D0 clear, from script built-ins 0x189-0x18C (0x65F740, 0x65F780, 0x65F7D0, 0x65F820); enable_fog_of_war / toggle_fog_of_war are console commands only (0x454C80), slot 10 = whole world when fog is off | 0x7196E0,0x456990 | C | i31#2
- i31: fog mask rebuilt whenever the game clock exceeds stamp +0x474 (every advancing frame); no explored state; no AI reader of the mask or u+0x3C1; not saved (minimap rebuilt on load, slots cleared) | 0x70EC50 | C (not saved S) | i31#2
- i31: territory intrusion ping 0x4E4BB0 (world update): one territory per call (cursor +0x1D), owner +0x38 != -1 and +0x45 == 0; intruder = unit +0x22 < 4, nation != owner, shape not 2/7, class not 0/8/9, alive, inside a shape; +0x46 = intruded, +0xDC = clock on the 0->1 edge; built-in 0x18D 0x65F850 sets owner and clears +0x46 | 0x4E4BB0,0x65F850 | C (conditions S) | i31#2
- i31: APPROACH_PLACE 0x546050 = give_order(u, 14, prio 1, teamFlag task_para(2), p1 task_para(1), 0,0,0, timeout 3000 ms); RETREAT order uses teamFlag 1, timeout 30000, and calls 0x656410 + 0x657610 before ending the task | 0x546050,0x545D50 | C | i31#3
- i31: garrison spawner 0x467590 has no timers: one unit per call and only while the place rectangle holds no live unit; leader first (team when type+0x149 > 2), then queue entry 0 (types +0x124, counts +0x12C, levels +0x134, max 4 entries via 0x467EA0), member gets FOLLOW_UNIT(10) prio 5 on +0x13C; leader alive with empty queue zeroes +0x79..+0x13B | 0x467590,0x467EA0,0x46DA90 | C (cadence S) | i31#4.2
- i31: barrack pending list barrack+0x89 of {i16 type, i32 group, i32 n} (0x468CD0); tick 0x468600 moves ONE unit to the facility queue (0x467EA0(type, group, 1, level barrack+0x98)) when that queue is empty, n--, record deleted at 0 | 0x468CD0,0x468600 | C | i31#4.4
- i31: workshop confirm 0x6EA1A0: enqueue wanted[i] times with group 9999, then gold -= pending; fund mode place+0x79: 0 global gold DAT_00A596C4, 1/2 workshop fund place+0x2F0A; stamp = last+1 when last <= clock (sequence counter) | 0x6EA1A0,0x46AB40 | C | i31#4.3
- i31: buy screen sell: bag item released on the seller rect (or predicate 0x594360 on a bag cell); needs CanSell T+0x25D and shop+0x8D: 0 buys only potions (types 0x15/0x17/0x19), 1 only other items; gold += ftol(Price(T+0x2E) * SellingRatio(shop+0x7D) * qty/maxQty * (level - MinLevel(T+0x36) + 1)); item destroyed | 0x6C6550 | C (field names S) | i31#4.5
- i31: BOX handler 0x48A1F0: no HP, one level per accepted event; melee and arrows only when OpenWithInteract (T+0x25E) == 0 and the attacker's nation == main hero's nation; at level 0 content spawned (unless unique and already handed out), collision off, sound T+0x231 | 0x48A1F0 | C (arms S) | i31#4.6

Correct:
- line 146 (i30b detour): angle base is pi/2 (0x9D74C0 double 1.5707963), i.e. a = 90 deg + rand(25) deg (phases 2/3: 90 deg + rand(45) deg); second leg from the last path node along the travel heading +0x40A, step rand(100)+20 per axis, 0x66CB40 radius BODY_R or 3*extent for engines; confidence C | i31#5.2
- line 564 (i30d fog): the non-own-nation reveal test is relation record 0x4B42E0(unit nation record, hero nation) byte +3 == 4, not a controller byte | i31#2
- line 565 (i30d fog slots): ids are 1-based (arrays +0x2F8/+0x302 are index id-1); "slot 10" is id 10 | i31#2
- line 668 (i30a): gate closed (+0xD1==0) and invulnerable (+0xCF) tests apply to arrows and siege hits too; every damage event sets gate+0xD0=1; classes are GATE / OBSTACLE / HOUSE | i31#1.3
- line 670 (i30a): obstacle and house fade (-0.2) on kinds 0 and 2 | i31#1.3
- line 676 (i30b): the OPEN note is resolved: 0x54FFD0 is the WALL class (4), HP +0xC6 is correct | i31#1.1
- line 678 (i30a): "+0xC6 > 0" is the gate max HP; a destroyed gate (HP +0xC2 == 0) is refused separately; T+0x1C != 5 = not WOODDOOR | i31#4.1
- line 682 (i30a): stamp rule as above | i31#4.3
- line 683 (i30a): confidence C; "timers not decoded" -> there are none | i31#4.2
