# i64 - residue: i63 open points, mounted/AI, SWITCH/PATH, relation 4, wall nav flag, UI codes, render, save layouts

Tags: [C] read from code or raw bytes with constants resolved; [S] strongly supported; [H] inferred.
Tools: `dq.py` (text dump), `dis.sh` / lldb on a private copy of `joan.exe` (raw disassembly, vtable bytes read with `memory read`), a scratch linear disassembly of `0x40B100..0x7E0000` for operand sweeps, and a read-only parse of the shipped `item/*.SMO`, `.pro`, `.stg` and script files.

## Summary

| Row | Status | Section |
|---|---|---|
| A1 vtable `0x9D0980` slots | settled (raw bytes) | A1 |
| A2 workshop `+0x7D = 12` | settled: panel slot count | A2 |
| A3 arrow model tip axis | settled: tip on local +X | A3 |
| A4 `0x501190` no homing | settled | A4 |
| B scheme 3 target angle | settled | B1 |
| B `unit+0x2D7` | already settled (i44, i48, i60) | B2 |
| B `0x42D690` | already settled (i1 2.1); confirmed `unit+0x1FD` | B3 |
| C SWITCH (13) / PATH (14) | settled (no shipped content uses them) | C1, C2 |
| C relation status 4 | settled | C3 |
| C wall `+0xE4` | settled: nav-box applied flag | C4 |
| D `%N?` / `%Nq` / `%Nj` | settled; `%Nj` out of range corrects i30c / i35 | D1 |
| D reward text alignment | settled: no alignment argument exists | D2 |
| D main menu widget 2 | settled: constructed, never used | D3 |
| E merged decoration actor | settled: no live item is created | E1 |
| E slash trail "combine 1" | settled: from the material reset `0x5D52A0` | E2 |
| F items 13, 14, 18, 4; facilities 3, 16 | settled field by field (18 and 16 already settled) | F |

Surprises:
- `%Nj` with an out-of-range value prints the LAST alternative, not nothing (D1). The Go formatter prints nothing.
- SWITCH and PATH are fully implemented but unused by the shipped data. PATH is the siege-tower walkway: it opens and closes walk polygons when `mount_siege_tower_to_wall` changes the tower state (C2). No shipped script calls that built-in.
- Wall `+0xE4` and PATH `+0xC2` drive the same walk-mesh state writer `0x6AFB10`. It refuses to block polygons that a unit body stands on (C4).
- Workshop `+0x7D = 12` is the number of icon slots in the workshop panel (3 rows of 4). Go already models it as `Capacity` (A2).

---

## A. i63 open points

### A1. Vtable `0x9D0980` (WORKSHOP, facility class 16)

**ANSWER.** [C] The raw bytes are 25 slots, then zero. Thunks were resolved through the `0x401000` jump table.

| slot | thunk | target | role |
|---|---|---|---|
| +0x00 | 0x402455 | 0x469EE0 | scalar deleting destructor (`0x469F30`, then free if flag & 1) |
| +0x04 | 0x40A96B | **0x469FA0** | init (i63 Q3.1); confirms the i63 [S] |
| +0x08 | 0x409025 | 0x46A010 | deinit: `0x46D630` + `0x46C3E0` |
| +0x0C | 0x40AAC9 | **0x46B840** | .pla tail parser (i63 Q3.1); confirms the i63 [S] |
| +0x10 | 0x4083FA | 0x46A040 | per-tick update (production queue) |
| +0x14 | 0x402A4A | 0x46D800 | empty (base) |
| +0x18 | 0x405678 | 0x4692F0 | returns 0 (base) |
| +0x1C | 0x40838C | 0x46CB90 | `return this` (workshop cast, used by the panel draw `0x6EA310`) |
| +0x20..+0x50 | | 0x468140..0x4682C0 | base stubs (return 0 / this) |
| +0x54 | 0x406BB3 | 0x4802F0 | save: base `0x4800A0`, then `rec[0x2E9B]` at obj+0x79 |
| +0x58 | 0x4010E1 | 0x480350 | load: base `0x480110`, `rec[0x2E9B]`, then vtbl+0x5C |
| +0x5C | 0x40899F | 0x4803C0 | post-load: `+0x2F10 = 0x46BA20()` billboard, `+0x2F0E = +0x2F0F = 0` |
| +0x60 | 0x40A303 | 0x46B080 | returns 1 when no unit stands inside the box `[+0x39..+0x45] x [+0x3D..+0x49]` |

**EVIDENCE.** `memory read -s4 0x9D0980` gives `0x402455 0x40A96B 0x409025 0x40AAC9 ...`, and the slot after `0x40A303` is 0. Each thunk is a `jmp` in the thunk table dump.

**Go spec.** Nothing new beyond i63 Q3.1. The slot map only confirms which functions are the init, parser, save, load and post-load.

### A2. Workshop `+0x7D = 12`

**ANSWER.** [C] `+0x7D` (i32) is the number of icon slots in the workshop panel grid.
- Writers: the init `0x469FA0` writes 12. The setter `0x46A6B0(v)` stores `v` only when `0 < v < 13`, but it is unreferenced: its thunk `0x403143` has no caller.
- Reader: the workshop panel draw `0x6EA310` (called from render `0x4D48F0`) is the only one. It gets the workshop through vtbl+0x1C (`0x46CB90`, cast).
  - It first draws one icon per queued or wanted unit of each row type: `N_*` / `R_*` sprites for CANNON, FAUCONNEAU, BATTERRAM and TREBUCHET, counted from `ui+0x52+4i` and `ui+0x62+4i`.
  - It then draws `ICON_1` + `ICON_2` empty frames from the current slot index up to `i < ws+0x7D`.
  - Slot positions: start at `(panel.x + 0x1E, panel.y + 0x9D)`, x step 75 (0x4B). After slot 3 the row moves to `panel.y + 0xED`, after slot 7 to `panel.y + 0x13D`, with x reset to `panel.x + 0x1E`. 12 = 3 rows of 4.
- No other code reads `+0x7D` on a workshop. A sweep of every `0x7D(%reg)` operand intersected with every function that touches workshop fields `+0x2F0x/+0x2F1x` found only the init write. Inside the workshop code `0x469E90..0x46BC00`, the only accesses are the two writes above.

**EVIDENCE.** `0x6EA310` line 674: `for (i = n; i < *(int *)(ws + 0x7d); i++)` draws `"ICON_1"`, `"ICON_2"`, `sx += 0x4B`, and wraps at `n == 3` / `n == 7`. Dis `0x6EBC2A: cmpl 0x7d(%eax), %ecx`.

**Go spec.** `workshopQueue.Capacity = 12` is right [C]. The panel draws exactly `Capacity` slots: filled icons first, then empty frames. The enqueue limit stays the separate 0x50 queue cap and 20 per type (i31 4.3). `Capacity` does not limit enqueues.

### A3. Arrow / bolt model tip axis

**ANSWER.** [C data, S interpretation] Every shipped arrow and bolt model points its tip along local **+X**. Flight orientation maps local +X to the flight direction (i63 Q5 [C]), so the shipped models fly tip first. No axis change is needed.

**EVIDENCE.** Read-only parse of the v500 SMO layout (`internal/format/mesh/smo.go`: header, sphere, then per object 64 B colours + 16 B sphere + texture index + strip + 32-byte vertices with position at bytes 12..23):

| model | x range | end at min x | end at max x |
|---|---|---|---|
| `arrow01_hold.SMO` (ARROW flight model, FACTS i48) | 8.02 .. 69.33 | 18 verts, cross extent 2.9 x 2.9 (fletching) | 3 coincident verts at (69.33, -0.24, 1.02) (point) |
| `arrow01.SMO` | 0.0 .. 61.31 | 9 verts on a ring, extent 3.0 x 2.6 | 3 coincident verts at (61.31, 0, 0) |
| `crossbow_arrow_shootout.SMO` (bolt flight model) | -5.21 .. 5.21 | 8 verts, extent 0.5 x 0.41 | 2 coincident verts at (5.21, 0, 0) |
| `arrow_straight.SMO` | 4.24 .. 34.92 | 9 verts | 1 vert at (34.92, 0, 0) |

In every model the max-x end collapses to a single point and the min-x end is the wide fletching or nock.

Note [C data]: the origin of `arrow01_hold` is 8.02 units behind the fletching, and the tip is 69.33 units ahead of the actor position. The drawn arrow therefore extends about 69 units forward of the projectile point. This is original behaviour, not a port offset.

**Go spec.** Keep `RotZ(yaw)·RotY(-climb)` with model +X forward. Do not shift the model to centre it.

### A4. `0x501190` never homes the attacker

**ANSWER.** [C] The action start `0x501190` writes no position, velocity or heading for any action id.
- Store sweep of the raw code `0x501190..0x503650` (2546 instructions). The only non-stack store targets are:
  - unit `+0x1D1`, `+0x1DD`, `+0x215` (action), `+0x219` (previous action), `+0x233`, `+0x321`, `+0x356`, `+0x373`, `+0x390`, `+0xB8`;
  - crew release `+0x380` / `+0x384` / `+0x388`, for actions 0x4C/0x4D;
  - body `+0x5C`;
  - struct temporaries `+4` / `+8` / `+0xC`.
- Position (`+0xE/+0x12/+0x16`), heading (`+0x1A/+0x1E`) and body velocity (`+0x142/+0x146/+0x14A`) are never written.
- Its 50 callees are clip start (`0x6B11A0`, `0x6ADBF0`, `0x6AD980`), events `0x4EEF00`, sounds `0x50DB80` / `0x50F570`, attach `0x50A480`, footstep marks (`0x41BAF0`, `0x5AAB20`) and getters. None of them moves the unit.
- Attack movement is therefore root motion only (i58 Q7). The i63 Q4 [S] becomes [C].

**Go spec.** No lunge or homing on attack start.

---

## B. Mounted / AI

### B1. Scheme 3 horse-locked target angle (`0x43DAB0`)

**ANSWER.** [C] Branch conditions:
- the controlled hero rides a horse whose action `+0x215` is 1, 2 or 3;
- scheme `ctl+0x10 == 3`;
- `DAT_00A5802C == 1` (horse-locked camera);
- `param_2 == 0` and the input angle `a != -1.0`.

Then:
```
T  = camHeadingFor(a)                 // 0x42FE30(camPose, a): int(trunc(camYaw_deg + a - 90)) % 360, wrapped to [0,360)  [C, FACTS h1#2.0]
H  = hero+0x1A / 0.017453292          // 0x4FF850, degrees, not wrapped
d  = frac((H - T)/360) * 360          // angle helpers 0x5773E0 / 0x5775B0 / 0x5771B0 / 0x577450, modf + 1 if < 0, divisor 0x9D8680 = 360.0 (double)
new = H
if 0 < d < 360:
    if d < 180: new = H - min(|d|, TURN_ANG)          // TURN_ANG = DAT_00A33740, abs 0x4010F0
    else:       new = H + min(|360 - d|, TURN_ANG)
d2 = frac((ctl+0xC9 - new)/360) * 360
if 15 < d2 < 180:       new = ctl+0xC9 - 15          // 0x9CFC54 = 15.0
else if 180 < d2 < 345: new = ctl+0xC9 + 15          // 0x9CFC74 = 345.0
hero+0x1E = new                                       // 0x50ABD0 (desired heading, degrees)
```

**EVIDENCE.** Dis `0x43DC1C..0x43DE4B`:
- `0x406118 -> 0x42FE30(&pose, a)` stores T in `-0x38`;
- `0x404250 -> 0x4FF850` on the hero, `fdivs 0x9CF884`;
- `0x407B17 -> 0x5775B0` with `this = H`, `other = T`;
- the clamp compares against `0xA33740`;
- the second difference uses `ctl+0xC9`;
- the final `0x40A911 -> 0x50ABD0`.

The comparisons are strict on both sides: `testb $0x41` gives `<=` skips, `testb $1` gives `>=` skips. Exactly 15, 180 or 345 leaves `new` unchanged.

**Go spec.** `drive.go` does not port `0x43DAB0` (comment line 39). When it is ported, use the pseudo-code above with T from the existing `camHeadingFor`. The ±15° limit is relative to the stored `ctl+0xC9` (hero heading refreshed after each issue, i1). The step is at most TURN_ANG per call.

### B2. `unit+0x2D7`

**ANSWER.** Already settled. It is the i16 current target recno. Writers and readers: i44 (FACTS 913, 916), i48 (FACTS 992), i60 (FACTS 1350); autobow clear in i34 1.2. Nothing new.

### B3. `0x42D690`

**ANSWER.** Already settled by i1 2.1 (FACTS 142); confirmed [C]. `0x42D690` is `__fastcall` and returns `*(i32*)(ECX + 0x1FD)`. The ECX is the hero unit: in the gait chooser `0x4350F0` it is `-0x8(%ebp)`, the result of `0x41B3C0(ctl[0])` (dis `0x43511C`, `0x435128`). The FACTS 119/120 label "alt gait" names only the consequence: gait 0x2F while `unit+0x1FD != 0`.

---

## C. Gameplay

### C1. SWITCH (item class 13): loader, update, interaction

**ANSWER.** [C]
- Object 0x107 bytes, vtable `0x9D3BEC`, ctor `0x434040` (`memset(+0xC2, 0, 0x45)`).
- Every slot except one is the base or an empty stub: +0x04 `0x492370` (base deinit), +0x08 `0x492340` (base init `0x4178E0`), +0x0C update `0x492390` empty, show `0x4227C0` (base, so it has a model), +0x2C / +0x30 / +0x3C / +0x40 empty, +0x60 `0x4925C0` (`return this`, cast).
- The one real method is the event handler +0x48 = `0x479270`.
- Loader (stage item parser `0x4F3DF0` l.263-326, key/value pairs until `}`):
  - `TriggerType <name>` sets item `+0x7E = 0x494DC0(name)` (any class). Values: ATTACK 1, ARROW_ATTACK 2, FADEOUT 4, FADEIN 8, THROW 0x10, GATE 0x20, STONE_ATTACK 0x40, FOG 0x80, PLAY_ANIMATION 0x100, INTERACT 0x200, DOWN_ATTACK 0x400, PLAY_SOUND 0x800, PLAY_AMB_SOUND 0x1000, EXPLOSIVE_ARROW_ATTACK 0x2000, EXPLOSIVE_KEG_ATTACK 0x4000, else 0.
  - `TriggerItemName <name>`, class 13 only: `strcpy(switch+0xC2, name)`. The token is read with a 0x40 limit.
- Handler `0x479270(eventId)`, on every event:
  1. If `+0xC2[0] != 0`: `+0x103 = 0x49F420(+0xC2)` (highest live item recno whose name `item+0xC` matches, case-insensitive `0x7C07B0`, else 0), then `memset(+0xC2, 0, 0x41)`. The name is resolved once, on the first event of any kind.
  2. Only if the event type is 0x200 (INTERACT) and `+0x7E != 0`, the target `+0x103` is a live item (`0x425D50 == 0`), the event source kind `+0xA == 1` (a unit), and `0x428600(unit)` is true:
     - post `0x4EEF00(type = +0x7E, kind 2 (items), target = targetItem+6, 2, source = this+4 (own recno), 1, pos = this+0x56/+0x5A/+0x5E, 1.0, 0, clock, clock, 1, 0, 0)`;
     - i.e. the switch forwards an event of its own trigger type to the named item at once. [S] for the argument roles beyond type, kind, target and position.
  3. It always returns 1.
- `0x428600(unit)` (`this` = switch) is true when:
  - the unit exists and `unit+0x2ED != 0`;
  - the switch nation (`+8`) is 0 or the unit's nation (a foreign non-gate item returns false);
  - and `|unit pos - item point(0x499930)|^2 <= 40000.0` (`0x9D3E24`), i.e. within 200.
- The interact search `0x4D6320` only offers items with `+0x7E == 0x200` (FACTS i34). A usable switch therefore has `TriggerType TRIGGER_INTERACT` and forwards 0x200 to its target, e.g. a gate's interact path [S].
- Save: tail 0x45 = `+0xC2 char[0x41]` + `+0x103 i32` (F).

**Shipped data [C].** One type has `ItemClass : Switch` (`item/Object/Models_Unique/Scenario2/MilitaryCampWalls/switch.pro`, model `switch.SMO`). No `.stg` places it and no stage uses `TriggerItemName`. SWITCH is unused content.

**Go spec.** Optional; no shipped mission needs it. If ported, add the class 13 item with the `TriggerItemName` key, lazy name resolution on the first event, and the forward rule above (radius 1.0, immediate, source = switch recno).

### C2. PATH (item class 14): loader, update, interaction

**ANSWER.** [C] A PATH item is an invisible walk-mesh gate. It toggles the walk polygons inside its type's navigation box.
- Object 0xCE, vtable `0x9D3B50`, ctor `0x4352B0` (`memset(+0xC2, 0, 0xC)`).
- Fields:
  - `+0xC2` i32 nav state: 1 = polygons blocked, 0 = open;
  - `+0xC6` i32 link mode: 0 none, 1 siege tower unit, 2 item;
  - `+0xCA` i32 linked recno.
- State writer `0x477360(state)`: builds the item matrix (`0x60BF40(+0x62, +0x66, +0x6A)` and the position `+0x56`), then calls `0x6AFB10(box = type+0x1C7 (6 floats), matrix, layer -1, state, 0)`. On success it stores `+0xC2 = state`. It returns whether the write happened.
- Methods:
  - +0x08 init `0x491B70`: base init, then `+0xC2 = 1`.
  - .stg `InitState <int>` (class 14 branch in `0x4F3DF0`): `0x477360(atoi)`.
  - +0x1C show `0x431650` replaces the base show completely: `0x477360((i8)+0xC2)` only. No model is created, so PATH is invisible.
  - +0x20 hide `0x491D00`: empty, the state is kept.
  - +0x04 deinit `0x43C1C0`: if `+0xC2 == 0`, `0x477360(1)` (re-block), then base deinit.
  - +0x44 finished `0x491E00`: returns 0. +0x48 handler `0x491DE0`: returns 1 (ignores events).
- +0x0C update `0x49CC30`, called each world tick from `0x4AFB20` (`0x4E5FC0`) for every item whose vtbl+0x44 returns 0:
  - mode 1, unit `+0xCA` exists, its type class `+2 == 8` and type `+0x118 == 8` (siege tower):
    - tower `+0x3B4 == 1` and `0x477360(0)` succeeds: tower `+0x3B4 = 2`;
    - tower `+0x3B4 == 3` and `0x477360(1)` succeeds: tower `+0x3B4 = 0`.
  - mode 2: `0x477360(linkedItem.level(+0x52) > 0)`.
- Link writers:
  - `0x4633E0(unit)` (`this` = path): mode 1, `+0xCA = unit recno` (unit 0: mode 0). Its only caller is the built-in `mount_siege_tower_to_wall` `0x65D450(unit, item, flag)`, which also steps the tower state 0→1 / 1→0 / 2→3 / 3→2 by the flag.
  - `0x463C40` (mode 2) has no caller; its thunk `0x404804` is referenced nowhere. Mode 2 is dead.
- `0x6AFB10` semantics [C body, S naming]:
  - It sets walk polygon `+0x20 = state` for polygons inside the oriented box.
  - When `state == 1` and a polygon is not yet 1, it scans unit bodies; one standing on that polygon (`body+0x20E` == polygon, `+0x212` == room) aborts the whole write and returns 0.
  - On success it re-labels rooms (`0x675660`), the same flood fill as i55 FACTS 1230 where state 1 is excluded.
  - So the tower releases the walkway only when nobody stands on it.

**Shipped data [C].** No `.pro` has `ItemClass : PATH`, and no script calls `mount_siege_tower_to_wall`. PATH is unused content.

**Go spec.** Optional. If ported: class 14 item, no model, `InitState` sets the nav state, per-tick siege-tower handshake as above, and the walk-mesh state write refuses to block under a unit. Go `mount_siege_tower_to_wall` (`builtins_m8b.go:980`) skips `0x4633E0`, so it never links the PATH. Harmless while no data uses it.

### C3. Relation status 4

**ANSWER.** [C code, S names] Relation record `R = nation + 0x55 + (other-1)*0xF4` (`0x4B42E0`).
- `R+3` status byte is written only by `0x499770`, from the script `set_relation_status(a, b, s)` (`0x655010`) and from the dead Seven Kingdoms diplomacy `0x4E2A00` (via `0x4B4510`: 3, `0x4B4550`: 4, `0x494CC0`).
- Effects of writing s:
  - `R+4 = day (DAT_00A47BB0)`;
  - `R+0x12 = min(R+0x12, s*20)`;
  - `R+1` (the hostility byte read by `0x4B6860`): s ∈ {1, 3, 4} → 0 (not hostile), s == 0 → 1 (hostile), s == 2 → unchanged;
  - the reverse record gets the same status;
  - status 0 also clears `R+2` on both sides (`0x4B4610`).
- A re-write of status 1 → 0 within 5 days of the last change is refused unless forced (`param_4`).
- Readers of `R+3`:

| reader | test | effect |
|---|---|---|
| fog mask `0x70EC50` | `== 4` | units and territories of that nation reveal for the hero (i31 2) |
| minimap `0x70FBE0` | `== 4` | green "allied" marker |
| territory intrusion `0x4E4BB0` | `== 4` | such units do not trigger the owner's intrusion ping |
| debrief `0x72A620` | `< 2` | counted as enemy (0 and 1) |
| SK AI `0x4A8F20`, `0x4E37F0` | `< 1`, `== 0` | dead diplomacy AI |

- Seven Kingdoms names [S]: 0 war, 1 tense, 2 neutral, 3 friendly, 4 alliance.
- Shipped use [C]: `set_relation_status("ENGLISH","FRENCH",0)` 8 times, `("ENGLISH","MERCEN",4)` once and `("ENGLISH","MERCEN",0)` once. Status 4 is the alliance that turns the mercenaries into English allies, who then share English vision.

**Go spec.** `setRelation` in `builtins_units.go` matches. Remaining consumers: fog and minimap reveal on `== 4`, intrusion exemption on `== 4`, debrief enemy `< 2`. Status 2 must not touch `R+1`.

### C4. Wall `+0xE4`

**ANSWER.** [C] `+0xE4` (i16) = "the wall's navigation box is applied (polygons blocked)".
- Writer function `0x478B40(state)`:
  - acts only if the item type has `+0x1C5 != 0` (HasBoundingBox);
  - builds the item matrix (or uses the model matrix when `+0x86` exists);
  - calls `0x6AFB10(box type+0x1C7, matrix, layer, state, 1)`, where layer = 1 / 0 / -1 for `type+0x1E7` = 1 / 2 / 0.
- Wall per-tick `0x4A9180`:
  - `level(+0x52) > 0 && +0xE4 == 0 && shown(+0x82)`: `0x478B40(1)`, `+0xE4 = 1`. The return value is ignored, so a unit standing in the box leaves the flag set without a block.
  - When the destroyed add-model `+0xDA` finishes its fade: `0x478B40(0)`, `+0xE4 = 0`.
- Wall show hook (vtbl+0x2C = `0x4386B0`, called at the end of the base show `0x4227C0`):
  - `+0xE4 == 0`: `0x478B40(0)`;
  - else HP `+0xC6 == 0`: `+0xE4 = 0`, `0x478B40(0)`;
  - else `0x478B40(1)`.
- `0x4691F0` (wall vtbl+0x14) clears `+0xE4` after releasing the ghost models.
- `+0xE4` is saved in the class tail and is not reset by the post-load `0x481B40`. The show hook re-applies or clears the block after a load.

**Go spec.** A standing wall (level > 0, shown) blocks its navigation box. The block is lifted when the destruction fade ends, or on show with HP 0. The block request is skipped while a unit stands in the box, but the flag is still set (no retry until hide or show). `world/nav.go` already writes the polygon state; drive it from these three triggers.

---

## D. UI

### D1. `%N?`, `%Nq`, `%Nj` alternative order (formatter `0x5A31E0`)

**ANSWER.** [C] The cursor helpers are `0x58BBC0` advance, `0x58BA70` current char, `0x58CEB0` find char, `0x58C120(n)` copy then advance n, `0x58CE80` non-null.

| code | value | output |
|---|---|---|
| `%N?{a\|b}` | 0 | **b** (find `\|`, skip it, copy to `}`) |
| | != 0 | **a** (copy to `\|`) |
| `%Nq{z\|o\|m}` | 0 / 1 / else | z / o / m |
| `%Nj{a1\|...\|an}` | 1..n | the v-th, 1-based |
| | v < 1 or v > n | **an, the last alternative** |

- The `%N?` row confirms the i35 correction ([S] → [C]).
- `%Nj` out of range corrects i30c and i35, which said "nothing".
- An arg index outside 1..9 prints nothing and skips to `}`.

**EVIDENCE.** `%Nj` (dis `0x5A43C5..0x5A4509`):
- `-0x110` holds "start of the current alternative" and starts after `{`;
- the loop exits on `}` (`0x5A43EA`) or `count == v` (`0x5A43FF`);
- each pass skips to the next `|` / `}`;
- on `|` it sets `-0x110 = cursor+1` (`0x58C120(…,1)`) and increments the count;
- on `}` it breaks without updating `-0x110`;
- after the loop the cursor is set to `-0x110` and the text is copied up to `|` or `}`.

`%N?` zero branch (decompile l.324-345): `0x58CEB0('|')`, `0x58C120(1)`, copy to `}`.

**Go spec.** `internal/ui/text.go:263`: for `'j'` out of range write `alts[len(alts)-1]` when `len(alts) > 0`. `'?'` and `'q'` are already right.

### D2. Reward text alignment

**ANSWER.** [C] There is no alignment argument. `0x6255D0(this=font, x, y, layer, str, color, maxX, caseMode, ci, ai, fi, scaleX, scaleY)`:
- it always draws left to right from `x` (FACTS 791);
- `maxX < 0` means the screen width - 1 (`DAT_00A4885C - 1`);
- `caseMode == 1` maps characters through `0x58E380`;
- `ci, ai, fi` go straight to the quad call `0x632A70` as colour op, alpha op and filter.

The reward amounts (`0x732C70` l.337-426) call `(0x2E6 = 742, y, 2, text, white*alpha, -1, 0, 2, 2, 0, 1.0, 1.0)`:
- y is `0x9DF47C[k] + 10` (530 + 10 for gold, then 582 + 10);
- "2, 2" = colour op A[2] = MODULATE and alpha op B[2] = MODULATE, the standard text blend (FACTS 519).

The text is left-aligned at x = 742.

**Go spec.** `brief.go:259/266` (`742, 540` and `742, y+10`, left) is right. Close the item.

### D3. Main menu widget 2 (`+0xD51`)

**ANSWER.** [C] Unused.
- The main menu holds 11 buttons of stride 0x346 from `+0x6C5` (`+0x6C5, +0xA0B, +0xD51, +0x1097, +0x13DD`, sub rows `+0x1723..+0x243B`, then `+0x2781`).
- A sweep of the whole code for the operand 0xD51 finds only the two exception-unwind funclets `0x7DFA75` and `0x7DFC25`, which destroy the member. Init `0x709090`, input, update `0x70ACB0`, draw and reset `0x70D670` never name it.
- No `imul $0x346` indexing exists in `0x709000..0x70E000`.
- It is a default-constructed button that is never positioned, drawn or hit-tested.

**Go spec.** Do not create it.

---

## E. Render

### E1. Merged decoration actor

**ANSWER.** [C] A decoration whose type has `type+0x02 == 6` never gets a live item. In the stage item parser `0x4F3DF0` l.114:
```
if (pass(0x4A4050) == param_2 || type+0x02 == 6 || type+0x00 == 0xC) item = NULL   // no 0x49EA90 call
```
- On the load pass (`param_2 == 1`) such a decoration is only merged into the sector plane or actor (i39 2.7).
- WAVE (`T+0 == 0xC`) is likewise only registered through `0x41A650`.

The "46 / 127 / 127 live class 6 items" in the samples (i39) are item class `T+0 == 6` (WEAPON). That is a different field from `T+0x02` (the ItemType index [S]), so there is no conflict.

**Go spec.** Merged decorations exist only in the sector batches. Do not spawn per-item actors or save records for them.

### E2. Slash trail "combine 1"

**ANSWER.** [C] The value is not a literal in `0x687CC0`. The trail resets its material with `0x5D52A0`, which writes `memset 0x54`, `+0x34 (combine) = 1`, `+0x38 = 0`, `+0x3C = 0`, `+0x40 = 1`, `+0x20 = 0` and white. `0x687CC0` then sets only the texture (`0x5D5650(0, SLASH_02 or caller's)`), `+0x38 = 7`, `+0x40 = 2` and `+0x20 |= 0x102`. Combine stays 1.

**Go spec.** Unchanged (combine 1).

---

## F. Save record layouts (section 10 items, section 9 facilities)

General framing is in i39 1.1 / 1.2: a base record, then the class tail; prefix mode writes a u16 length before each `rec[]`. Offsets below are object offsets. The tail starts at `+0xC2` for items and `+0x79` for facilities.

### F1. Item class 4 WALL, tail 0x2D (`+0xC2..+0xEE`), writer `0x481A70`, reader `0x481AD0`, post-load `0x481B40`

| obj off | tail off | type | field | init (`0x449A30`) | post-load |
|---|---|---|---|---|---|
| +0xC2 | 0x00 | i32 | unused [S] (no wall method touches it) | 0 | kept |
| +0xC6 | 0x04 | i32 | HP | type `+0x5E` | kept |
| +0xCA | 0x08 | i32 | max HP | type `+0x5E` | kept |
| +0xCE | 0x0C | i32 | type `+0x67` copy | | kept |
| +0xD2 | 0x10 | ptr | ghost (old level) actor | 0 | **0** |
| +0xD6 | 0x14 | i32 | ghost stage (level when hit, `0x54FFD0`) | 0 | kept |
| +0xDA | 0x18 | ptr | add-model actor (`AddModelName`) | 0 | **0** |
| +0xDE | 0x1C | i32 | add-model stage (level - 1) | 0 | kept |
| +0xE2 | 0x20 | i16 | add-model switched to `f_idle` and fading | 0 | kept |
| +0xE4 | 0x22 | i16 | nav box applied (C4) | 0 | kept (re-applied by the show hook) |
| +0xE6 | 0x24 | u8 | invulnerable | 0 | kept |
| +0xE7 | 0x25 | i32 | i_wall.cpp buffer flag: never non-zero [C sweep] | 0 | **0** |
| +0xEB | 0x29 | ptr | i_wall.cpp buffer: never non-zero, freed in `0x487460` | 0 | **0** |

Base `+0x52` = level, initialised from type `+0x62` [C].
Go: write 0 at tail 0x10, 0x18, 0x25 and 0x29. A fresh standing wall has `+0xE4 = 0` until its first tick (it then becomes 1); either value loads the same way through the show hook [S].

### F2. Item class 13 SWITCH, tail 0x45, writer `0x481980`, reader `0x4819E0`, fix-up `0x481A50` (empty)

| obj off | tail off | type | field |
|---|---|---|---|
| +0xC2 | 0x00 | char[0x41] | `TriggerItemName`, zeroed once resolved (C1) |
| +0x103 | 0x41 | i32 | resolved target item recno (0 until the first event) |

### F3. Item class 14 PATH, tail 0x0C, writer `0x4817A0`, reader `0x481800`, fix-up `0x481870` (empty)

| obj off | tail off | type | field |
|---|---|---|---|
| +0xC2 | 0x00 | i32 | nav state 0 open / 1 blocked (init 1, `InitState`) |
| +0xC6 | 0x04 | i32 | link mode 0 / 1 (2 dead) |
| +0xCA | 0x08 | i32 | linked unit recno |

### F4. Item class 18 KEG

Already settled (i39 1.1): no tail. `read_rec(obj+0xC2, 0)` still consumes the zero u16 prefix in prefix mode.

### F5. Facility class 3 RECRUIT (name from `0x46D820`: "RECRUIT" → 3), record `rec[0x20]` at obj+0x79, writer `0x480690`, reader `0x480880`, post-load vtbl+0x5C `0x480BE0` (empty)

| obj off | rec off | type | field | fresh |
|---|---|---|---|---|
| +0x79 | 0x00 | ptr | list A (allowed recruit rows), presence flag | 0 |
| +0x7D | 0x04 | ptr | list B (second row list), presence flag | 0 |
| +0x81 | 0x08 | i32 | list A id (RECRUIT.RES) | 0 |
| +0x85 | 0x0C | i32 | list B id | 0 |
| +0x89 | 0x10 | ptr | pending recruit list (rows `{i16 type, i32 group, i32 n}`, i31 4.4), presence flag | **non-zero** (created by init `0x468410`) |
| +0x8D | 0x14 | u32 | list A record `+0x27` | 0 |
| +0x91 | 0x18 | i16 | linked spawner facility id (only writer `0x654F10`, i53) | 0 |
| +0x93 | 0x1A | i32 | `trunc(owner+0x52 - owner+0x56 * 0.95)` each tick (`0x9D0870` = 0.95 double; owner = `+0x6D`) [C formula, H meaning] | 0 |
| +0x97 | 0x1E | u8 | 1 at init, no other reader found | 1 |
| +0x98 | 0x1F | i8 | recruit level (list A `+0xAC` if > 0, setter `0x468CA0`) | 1 |

After the record, for each non-null pointer in the order +0x79, +0x7D, +0x89: `long n` followed by `n x rec[10]` rows. List A/B rows are RECRUIT.RES `{i16 type, f32 F, i32 N}`; pending rows are `{i16 type, i32 group, i32 n}`. The reader allocates a fresh array (`0x5843D0(10, 0x1E, 0)`) per present list.

`barrack_set_recruit_list` (`0x654F10` → `0x468790(listA, listB)`):
- rebuilds lists A and B from RECRUIT.RES (only when list A has rows, `+0x23 != 0`);
- sets `+0x81` / `+0x85`, `+0x8D`, `+0x98`;
- when list `+0xB0 > 0`, sets owner `+0x56` and `+0x52` to that value;
- stores `+0x91`.

Go: `FacilityWriterExtra20` must write the pending list (`long 0`) for every live RECRUIT, because `+0x89` is never null after init.

### F6. Facility class 16 WORKSHOP

Already settled by i63 Q3.1 (record table). A1 now confirms the vtable slots from raw bytes and A2 settles `+0x7D`.

---

## Still open

- `R+0x12`, `R+2` and the SK diplomacy fields: not needed (dead SK code), not read.
- RECRUIT `+0x93` meaning and the owner `+0x52/+0x56` pool: the formula is [C]. The meaning needs reading the owner object (`+0x6D`) consumers, starting from the readers of `+0x93` in `0x6C...` (barracks UI).
- C1 forwarded-event argument roles beyond type, kind, target and position: read `0x4EEF00` (i13 1 has the record layout).
- The `0x6AFB10` layer argument (`T+0x1E7` → 1 / 0 / -1): the meaning of the two walk-mesh layers is [S].

## FACTS lines (to be merged by the FACTS owner)

- i64: workshop vtable 0x9D0980 raw slots: +0 dtor 0x469EE0, +4 init 0x469FA0, +8 deinit 0x46A010, +0xC .pla parser 0x46B840, +0x10 tick 0x46A040, +0x1C cast 0x46CB90, +0x54 save 0x4802F0, +0x58 load 0x480350, +0x5C post-load 0x4803C0, +0x60 box-empty test 0x46B080 | 0x9D0980 | C | i64#A1
- i64: workshop +0x7D (init 12; setter 0x46A6B0 1..12 unreferenced) = icon slot count of the workshop panel 0x6EA310: filled N_/R_ icons then ICON_1+ICON_2 empty frames up to +0x7D, start (x+0x1E, y+0x9D), step 75, rows of 4 (wrap after slot 3 -> y+0xED, 7 -> y+0x13D) | 0x469FA0,0x6EA310 | C | i64#A2
- i64: shipped arrow/bolt SMOs have the tip on local +X (single apex vertex at max x; fletching at min x); arrow01_hold spans x 8.02..69.33 so the tip is 69 units ahead of the projectile point | item/*.SMO | C | i64#A3
- i64: 0x501190 stores no position, heading or body velocity for any action (raw store sweep 0x501190..0x503650); attack movement is root motion only | 0x501190 | C | i64#A4
- i64: scheme 3 horse-locked turn 0x43DAB0: T = 0x42FE30(cam,a); d = frac((H-T)/360)*360 (H = hero+0x1A deg); new = H - min(d,TURN_ANG) if d<180 else H + min(360-d,TURN_ANG); then d2 = frac((ctl+0xC9-new)/360)*360: 15<d2<180 -> ctl+0xC9-15, 180<d2<345 -> ctl+0xC9+15; hero+0x1E = new | 0x43DAB0,0x42FE30,0x5775B0 | C | i64#B1
- i64: SWITCH (13): .stg TriggerItemName -> +0xC2 (class 13 only), TriggerType -> item +0x7E (0x494DC0 table); handler 0x479270 resolves the name once (0x49F420, case-insensitive) into +0x103, and on event 0x200 from a unit passing 0x428600 (nation 0/own, dist <= 200) posts 0x4EEF00(type +0x7E, kind 2, target item) at the switch position; one shipped .pro, never placed | 0x479270,0x4F3DF0,0x428600 | C | i64#C1
- i64: PATH (14): invisible nav gate, +0xC2 state (1 blocked, init 1, .stg InitState), +0xC6 link mode, +0xCA unit; 0x477360(s) -> 0x6AFB10(type box +0x1C7, matrix, layer -1, s, 0), stores s on success; tick 0x49CC30: siege tower (type class 8, +0x118 8) state 1 -> open -> 2, 3 -> block -> 0; link only via mount_siege_tower_to_wall 0x65D450 -> 0x4633E0; mode 2 setter 0x463C40 dead; unused by shipped data | 0x477360,0x49CC30,0x4633E0,0x65D450 | C | i64#C2
- i64: 0x6AFB10 sets walk polygon +0x20 = state inside an oriented box; state 1 is refused (returns 0, no change) when a unit body stands on an affected polygon; re-labels rooms 0x675660 on success | 0x6AFB10 | C | i64#C2
- i64: relation status R+3 written only by 0x499770 (script set_relation_status 0x655010, dead SK 0x4E2A00); s in {1,3,4} -> R+1 = 0, s == 0 -> R+1 = 1, s == 2 keeps R+1; readers: ==4 fog 0x70EC50, minimap green 0x70FBE0, territory intrusion exemption 0x4E4BB0; <2 debrief enemy 0x72A620; shipped: ENGLISH-MERCEN 4 once | 0x499770,0x4B44E0 | C | i64#C3
- i64: wall +0xE4 = nav box applied: tick 0x4A9180 level>0 && shown && !+0xE4 -> 0x478B40(1), +0xE4 = 1 (result ignored); add-model fade end -> 0x478B40(0), +0xE4 = 0; show hook vtbl+0x2C 0x4386B0 re-applies (HP 0 -> clear); 0x478B40 needs type +0x1C5, layer from type +0x1E7 (1->1, 2->0, 0->-1) | 0x4A9180,0x4386B0,0x478B40 | C | i64#C4
- i64: formatter %Nj{...}: value outside 1..n prints the LAST alternative (corrects i30c/i35 "nothing"); %N?{a|b}: 0 -> b, else a [C, confirms i35 correction] | 0x5A31E0 | C | i64#D1
- i64: 0x6255D0 has no alignment argument (x, y, layer, str, color, maxX, caseMode, colourOp, alphaOp, filter, sx, sy); reward amounts are left-aligned at x 742 with ops 2,2 (modulate) | 0x6255D0,0x732C70 | C | i64#D2
- i64: main menu button +0xD51 (button 2 of 11, stride 0x346) is never referenced except by unwind funclets: unused | 0x709090,0x70ACB0 | C | i64#D3
- i64: stage items with type+0x02 == 6 (merged decorations) and WAVE (T+0 == 0xC) never create a live item (0x4F3DF0 l.114); saved "class 6" items are T+0 WEAPON | 0x4F3DF0 | C | i64#E1
- i64: slash trail combine 1 comes from the material reset 0x5D52A0 (+0x34 = 1), not from 0x687CC0 | 0x5D52A0,0x687CC0 | C | i64#E2
- i64: wall tail +0xE7/+0xEB (i_wall.cpp buffer) are never written non-zero (only zeroed by 0x487460/0x481B40); wall +0xC2 unused [S] | 0x487460,0x481B40 | C | i64#F1
- i64: RECRUIT (facility 3) rec[0x20]: +0x79 list A ptr, +0x7D list B ptr, +0x81/+0x85 list ids, +0x89 pending list ptr (always set after init), +0x8D listA+0x27, +0x91 link id, +0x93 trunc(owner+0x52 - owner+0x56*0.95), +0x97 = 1, +0x98 level; then per present list (+0x79, +0x7D, +0x89) long n + n x rec[10] | 0x480690,0x480880,0x468410,0x468790 | C | i64#F5
