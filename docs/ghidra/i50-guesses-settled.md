# i50: settling the `[H]` guesses that name a Ghidra address

Source: `docs/ghidra/REMAINING.md` section "Guesses in Go code" (regenerated 2026-12-12 after f8a183c). 143 of the 286 entries name a Ghidra address. Static evidence comes from the text dump (`dq.py`) and raw disassembly (`dis.sh`). The shipped data was read read-only where noted.

Verdict legend:
- **CONFIRMED**: the decompile or disassembly shows the guessed value or rule.
- **WRONG**: the original does something else. The correct rule is given and appears in the change list.
- **UNDECIDABLE**: static reading cannot settle it. The row names the runtime capture that would.
- **NOT-MODELLED-OK**: the comment marks an original path the port leaves out, and that path cannot be reached with the port's units or the shipped data. Evidence is given; nothing changes.

The task-2 specs come first because they unblock code. The per-entry table follows.

## 2(a) RTS camera translucency 0x452D20

**ANSWER.** `+0x48` belongs to the camera object (class ctor 0x613730, projection rebuild 0x6141A0, pointer `DAT_00A48CCC`). It is the camera's **active far clip plane**. 0x6141A0 writes it on every projection rebuild, and 0x452D20 calls 0x6141A0 itself before reading the field:
- `+0xA0 == 0` (perspective): `+0x48 = +0x4C` (perspective far) [C] (`local_8[0x12] = local_8[0x13]`).
- `+0xA0 == 1` (ortho): `+0x48 = +0x50` (ortho far) [C].
- The ctor 0x613730 applies the same copy: near 1.0, `+0x4C` 8193.0 (0x46000400), `+0x50` 16384.5 (0x46800200).

Earlier greps missed the writer because the decompile indexes the camera as an `int*` (`local_8[0x12]`).

Where `+0x4C` comes from: the per-frame camera update 0x5634E0 calls `0x613CA0(near=4.0, far=F, ortho=16384.0)` on the camera `S[3]`. It makes the call only when `|cam+0x4C - F| >= 1.0` (0x427D60 is fabs). F is computed as follows:
- `S` is the mission render object at 0xA48CC0, so `S[3]` = `DAT_00A48CCC` (camera) and `S[5]` = `DAT_00A48CD4` (view distance D).
- `F = D`.
- If fog is on for the camera (`cam+0x5C != 0`): `F = min(D, S[6] + 200.0)` (S[6] = fog end).

RTS entry 0x43F940 / 0x43FC90 does two things. The disassembly at 0x43FA07 shows ECX = `[0xA48CCC]` before the `+0x5C` setter.
- It calls `0x6169D0(0)`, which writes `cam+0x5C = 0` (fog clamp off).
- It sets `D = 8000.0` (0x45FA0000).

So in RTS mode the far end is a flat **8000.0** world units. It takes effect from the next 0x5634E0 frame and assumes the RTS camera keeps perspective (`+0xA0 == 0`). No writer of `+0xA0 = 1` was found for the mission camera [S]. RTS exit 0x4404C0 restores `D = (float)DAT_00A58050`, the option view distance.

**Full rule of 0x452D20.** It runs only while camera slot `0x563DC0() == 4`.
1. `0x4258A0` clears the mark byte of every entry in the camera manager's ghost list (`+0xC0`).
2. Projection `P = 0x616F80()`: `hx = P._34 / P._11 * 0.5`, `hy = P._34 / P._22 * 0.5`. `local_e0` is index 11 (`_34`), `local_10c[0]` is `_11` and `local_f8` is `_22`. The volume is therefore the **central half** of the view (half the frustum's width and height), not the whole frustum.
3. It builds eight corners in view space: `(±n*hx, ±n*hy, n)` with `n = cam+0x44` (near, 4.0 in mission), and `(±f*hx, ±f*hy, f)` with `f = cam+0x48`. These are transformed by the inverse view (0x60EF80) and turned into six planes (0x60D920, three points each).
4. Sector cells from 0x5EF610 are culled against the six planes (0x60DC80 box test): a cell is skipped when any plane puts it fully outside.
5. For each body in each surviving cell, the body must have kind `[2] == 1` (world item) and an item type (0x425CE0 on `item+10`) with `+0x1DF` (CanTransparent) != 0.
6. Sphere test. The centre is the model bounding centre (`model+0x34..0x3C`) plus the actor position (0x5AC270). The radius is `r = __ftol(model+0x40 * actor[10])`, truncated to int (disassembly 0x453254 calls `__ftol` at 0x7B26CC).
   - The sphere is outside if any plane distance `< -r`.
   - Otherwise (inside or intersecting) it counts as a hit.
7. On a hit:
   - If the actor is not yet translucent (`actor[0x3E] == 0`): `0x5AE590(1)`, colour ARGB (0x60, FF, FF, FF) (0x42A260 → 0x5E95B0), 0x5D5E80, then `0x425720` appends the actor to the ghost list, marked. The entry stores the item recno from `model+4`.
   - Otherwise: `0x425840` re-marks its list entry.
8. Finally `0x4258F0` walks the list. Each unmarked entry is unlinked and freed. Before that, its actor gets `0x5AE590(0)` (opaque again), but only if the item recno is still valid (0x425D50 == 0) and the item's model is loaded (`+0x86 != 0`).

**Go spec.**
```
if camMode == 4:
  for e in ghostList: e.mark = false
  hx := 0.5 / P11; hy := 0.5 / P22                 // P34 == 1 for the D3D perspective
  n := 4.0; f := 8000.0                             // RTS far; general: cam.Far (see above)
  planes := frustumPlanes(view^-1, n, f, hx, hy)    // 6 planes, inward normals
  for each world item it in visible sector cells:
    if !itemType(it).CanTransparent: continue
    c := model.BoundCentre + it.Pos; r := float32(int32(model.BoundRadius * it.Scale))
    out := false; for p in planes: if dot(p, c) < -r { out = true; break }
    if out: continue
    if !it.Translucent { it.SetTranslucent(true, alpha 0x60); ghostList.add(it, marked) } else { ghostList.mark(it) }
  for e in ghostList: if !e.mark { if itemValid(e) && modelLoaded(e) { e.SetTranslucent(false) }; remove(e) }
```
The ghost list is the same `+0xC0` list that the camera collision 0x424010 and 0x4258F0 use: one list per camera manager.

## 2(b) Static object glow 0x49C710

**ANSWER.** The key is the item `.pro` key **`HasLight2d`**, parsed by the item resource reader 0x4A0160 (itemres.cpp). `param_2` is `short*`, so `param_2 + 0xd9` is byte offset 0x1B2. After the key matches, the reader takes the following values **positionally**: the intermediate label tokens are skipped by extra `0x589C70(1)` calls and their names are never compared.

| order | .pro line (shipped) | field | type |
|---|---|---|---|
| 1 | `HasLight2d : 1` | +0x1B1 | byte (atoi) |
| 2 | `Light2dRange : 300` | +0x1B2 | int (atoi), billboard size |
| 3 | `X : 0` | +0x1B6 | float (atof) |
| 4 | `Y : -15` | +0x1BA | float |
| 5 | `Z : 4` | +0x1BE | float |

Shipped data: only `item/Object/Models_Items/Buildings/Houses/lantern01.pro` has `HasLight2d` (values 1, 300, 0, -15, 4).

**Rule.** 0x49C710 is called from the per-item setup 0x42F210.
1. Gate: `item+0x94 == 0` (no glow yet), the model is loaded (`+0x86 != 0`), and type `+0x1B1 != 0`.
2. Position:
   - `x = px + c*X - s*Y`
   - `y = py + s*X + c*Y`
   - `z = pz + Z`

   p is the item position (+0x56/+0x5A/+0x5E). The rotation uses a 256-step angle:
   - `yaw` = item `+0x62`, in radians (0x499E20).
   - 0x576240 stores `b = (byte)__ftol(yaw * 40.743665431525)`, where the double at 0x9D8640 is 256/2π.
   - `s` comes from 0x5768D0, a lookup in the 64-entry quarter sine table 0xA640EC (filled by 0x576CB0 with `sin(i * 2π/256)`).
   - `c` comes from 0x576AC0, the same table read at `64 - i`.

   The angle is therefore truncated to 1/256 of a turn, wrapping through the byte.
3. Creation: `0x4877E0(1, x, y, z, DAT_A69CD8, DAT_A69CDC, DAT_A69CE0, (float)range, "glow2dlight")`, and the handle goes to `item+0x94`.

**Tint (corrects FACTS i49#8 line 1035).** The three `DAT_00A69CD8..E0` values are stored only at glow object `+0x14..+0x1C` (0x486720). Neither the create path nor the draw path 0x486D10 reads them; they are not the billboard colour. The draw 0x486D10 (from 0x487B00) runs when `+0x45 >= 0`. It sets the material colour `0x42A260(0xFF, 0xFF, 0xFF, (byte)__ftol(+0x45 * 255.0))` (dis 0x486D32-0x486D47; 255.0 = 0x9CFB68), then draws the plane: **white, alpha = trunc(fade * 255)**. The billboard is created by `0x635260(x, y, z, size, size, "glow2dlight", 0, ARGB(FF,FF,FF,FF), 0,0,0,0, 0xB, 1, 2)`: **white**, **size = Light2dRange for both width and height**, render state 0xB, mode 2. The draw also sets `+0x6C+0x20 = 0x100` and passes 4 / 1 / -1 to 0x5CDC70 / 0x5D6E80 / 0x5CF920.

**Fade (0x486910, driven by 0x487960 every frame).**
- Target alpha by camera distance d from the glow (`+8`):
  - `d <= 1000`: 1.0
  - `1000 < d <= 2500`: `1 - (d - 1000)/1500`
  - `d > 2500`: 0
- Current alpha `+0x45` moves toward the target at `0.007 * (DAT_00A500BA - last)` per call. `DAT_00A500BA` is the **game clock** in ms: it freezes on pause (FACTS l.95). That is 0.007 per game ms, so a full fade takes about 143 ms, and nothing fades while paused.
- When the visible flag `+0x44` is set, the alpha rises and is clamped to the target. When it is clear, the alpha falls to 0.
- Visibility: 0x487960 first updates every glow without an occlusion test. It then runs the occlusion test round-robin, `0x486910(1)` → `0x486DE0(camera)`, which sets or clears `+0x44`. It stops after the first glow that owns a billboard, so one occlusion test runs per frame.

A second creator, 0x52F930, spawns a size-1000 glow at the controlled hero.

**Go spec.** On item placement, if `type.HasLight2d != 0 && glow == nil`, create a white `glow2dlight` billboard of size `Light2dRange` at `pos + rotZ(yaw)*(X,Y) + (0,0,Z)`. Each frame:
```
target = d<=1000 ? 1 : d<=2500 ? 1-(d-1000)/1500 : 0
```
Move alpha toward the target (when visible) or toward 0 (when not) by `0.007*gameDtMs`. Run one occlusion ray per frame, round-robin. Draw with ARGB(trunc(alpha*255), FF, FF, FF).

## Per-entry verdicts (task 1)

Coverage: **26 of the 143** address-named entries were checked against the decompile or disassembly. Continuation pairs count as two entries but share one row. The other 118 are listed at the end as open. They were not decompiled in i50, and no verdict is claimed for them. Three entries from the "runtime capture" group were settled statically (task 3); they are marked *(rc)*.

| Go file:line | guess | verdict | correct value / rule | address evidence |
|---|---|---|---|---|
| internal/ai/civil.go:160 | RETREAT end: queue cleared, unit "IDLE at once" and re-thinks next tick | **WRONG** | 0x545D50 ends with `0x6619D0(u, 11, 99, 0,0,0,0)` = **give_task RETREAT (11) prio 99 with all params 0**, after 0x656410, stop 0x657610 and end task 0x652370 (= 0x528300). The unit is put back in RETREAT with place 0 and p3 = 0. On every later think, APPROACH_PLACE(0) is issued and then cancelled at once, because `p3 < 1` stops it, ends it and re-gives it. The unit therefore stands still in task 11 permanently instead of returning to its family behaviour. The new task is accepted:
- 0x652370 → 0x528300 clears the task record (0x4E4520 with all zeros).
- 0x527F10 accepts whenever the current task is 0, unless `0x432B90() != 0` (the player-control gate).

[C for the calls and the accept; S for the net "stands still"] | 0x545D50, 0x6619D0 (pushes via 0x4E4520 + 0x527FB0), FACTS l.29 (task 11 = RETREAT) |
| internal/audio/env.go:62 | ambience interval 0xA5CD90 starts at `nextCooldown()` | **WRONG** | 0xA5CD90 is zero-initialised (.bss, no writer outside 0x4E6FE0), so the first channel-1/2 pick fires on the first tick with `last + 0 < clock`. Every later value is `random(30000) + 30000` from the **gameplay** RNG 0x590540 | consts 0xA5CD90 = 0; 0x4E6FE0 l.184-205 |
| internal/audio/music.go:72 | rows with STARTSCE = ENDSCE = 0 have no scenario limit | **WRONG** (non-type-5 rows) | Outside type 5, a row passes only when `scenario == 0 \|\| START <= scenario <= END` (shorts +0x5C/+0x5E), so a 0/0 row is **excluded** in any mission. The type-5 arm tests only E_TYPE (+0x60) == arg and needs arg != 0, which the Go already does. Also: `random(count)` (0x590540, gameplay stream) is drawn **even when count == 1**, whereas the Go skips the draw | 0x4B3940 |
| internal/audio/music.go:107 | rain selects the E row with E_TYPE R | **CONFIRMED** rule, details WRONG | Rain branch: `0x4B3940(4, 4, 0)` = uniform random among **type-4 rows with E_TYPE code 4 (R)**, drawn from the gameplay RNG even for one row. It is not "first R row". With one shipped R row the result is the same, but one gameplay RNG draw is missing. Without rain: `0x4B3C70(4, minute)` returns the first row in table order. Note that its end <= start test is `m < start \|\| m >= end`, which matches at every minute (FACTS l.781) | 0x4E6FE0 l.168-173, 0x4B3940, 0x4B3C70 |
| internal/engine/ai_play.go:757 | unit lacking the IDLE2/IDLE3 row plays plain IDLE | **UNDECIDABLE** (static, partial) | 0x429EC0 is confirmed: `r = rand01 (0x590660)`; `r <= IDLE2_CH` gives action 2; `r <= IDLE3_CH` gives 3; otherwise 1, all through 0x501190(a, 0, 1). The missing-row fallback lives inside 0x501190 (1142 lines) and was not traced. Capture: a unit type without IDLE2, logging its action after 0x429EC0 | 0x429EC0, 0x501190 |
| internal/engine/ai_play.go:1043 | JUMP_B slides at twice the shift speed | **UNDECIDABLE** statically in 0x4BF780 | 0x4BF780 only starts actions 0x0E / 0x0F / 0x10 / 0x15 for P[0] 1..4 and ends the order when 0x5045F0 == 0 or `deadline < clock` (back to idle via 0x508B90(0, 1)). It contains no speed. The displacement comes from the clip / movement layer. Capture: the per-frame position delta during JUMP_B vs MOVE_B | 0x4BF780 |
| internal/engine/ai_play.go:1254 | LARGE_WEAPON_PUSH think is due next tick | **WRONG** | When the stored task id is 15, 0x527FB0 sets `+0x29D = 1` and calls **0x49D810 synchronously**, so the think runs in the same call | 0x527FB0 l.65-67 |
| internal/engine/ai_search.go:57 | elevation measured from the stage position instead of the anchor 0x4FEDB0 | **CONFIRMED** | 0x4FEDB0 copies unit +0xE/+0x12/+0x16, which is the unit position, and 0x505B50 passes the target's +0xE. Both ends are the position fields. The planar distance is 0 → 90; otherwise the angle is wrapped to ±180 | 0x505B50, 0x505BA0, 0x4FEDB0 |
| internal/engine/combat_play.go:1228 | regen HP truncated to whole points | **CONFIRMED** | `hp = __ftol((float)hp + max(1.0, (float)def * DEF_HP_R))`: the sum is truncated. Two extra gates: the byte `DAT_00A5D384` must be 0, and the stamp is set to the clock (no whole-interval advance, a known port deviation) | dis 0x52CEBB-0x52CF26, `__ftol` 0x7B26CC |
| internal/engine/combat_play.go:240 + combat_kill.go:334 *(rc)* | death voice variant rolled on a cosmetic stream; suffixes "010", "110", "210" | **WRONG** (twice) | The roll is `0x590540(3)`, the **gameplay** RNG 0xA45FA8. The suffixes are **"010", "011", "012"** (DAT_009D7C58 = 0x00303130, DAT_009D7C70 = 0x00313130, DAT_009D0044 = 0x00323130). Gate: tier int +0x104 (`local_8[0x82]`) > 3. The address 0x444541 cited in the Go is unrelated (a strcpy into RTS +0x1258) | 0x7C6240 l.430-444 |
| internal/engine/mount_play.go:38 + :26 | mountReach = 100 (0x43C210(100)); nearest free horse | **WRONG** | 0x43C210 is not the mount search (it calls 0x48DFB0(100), a same-nation troop search). The mount controller 0x43C7D0 calls **0x44F0B0(2)**: radius **70.0** (150.0 for kind 3, elephant). It scans recno **from the highest down**, skipping the hero itself and records with byte `+0x3C0 == 0`, and requires a **3-D** distance <= r and type +0x118 == kind. The **first** hit is returned, not the nearest. The mount then proceeds only if that unit's `+0x1E6 == 0`; if the first hit already has a rider, the mount fails and no further unit is tried | 0x44F0B0, 0x43C7D0 l.16-20 |
| internal/engine/units_host.go:707 | Special MAIN = 1 | **CONFIRMED** | Mapping, case-insensitive (0x7C07B0): NORMAL 0, SPECIAL 14, MAIN 1, HORSE 2, ELEPHANT 3, CANNON 4, AUTOBOW 12, FAUCONNEAU 5, CROSSBOW 6, ANIMAL 7, SEIGE_TOWER 8, BOMBARD 9, TREBUCHET 10, BATTERING_RAM 11, CART 13. Any other value leaves +0x118 unchanged. The Go's "any other → 13" and the "SIEGE_TOWER" alias differ from the original but have no effect on shipped data: the shipped values are NORMAL, MAIN, HORSE, ANIMAL, AUTOBOW, BATTERING_RAM, BOMBARD, CANNON, CART, CROSSBOW, FAUCONNEAU, SEIGE_TOWER, TREBUCHET | 0x525080 l.105-200; unit/*.res |
| internal/engine/units_host.go:101 | a type without UpgradeList uses its own code | **NOT-MODELLED-OK** | 0x525080 l.342 reads the UpgradeList token positionally (`0x531DF0(token)`). All 117 shipped unit.res types have an `UpgradeList` line (117 `Special`, 117 `UpgradeList`), so the "type without the key" case cannot occur with shipped data | 0x525080; unit/unit.res |
| internal/engine/units_world.go:44 | dead also at HP <= 0 | **CONFIRMED** original rule, port addition | is_died is **only** `action +0x215 == 0x2A`; the HP test is port-only. It is harmless only if the sim always sets 0x2A on death | 0x653C60 |
| internal/engine/enhance.go:142 | requirement type 0x12 compares own morale | **WRONG** | 0x5103C0 is the **team morale**:<br>- no team (+0x31 == 0): own +0x163<br>- team but no team object (+0x33 == 0): the leader's 0x5103C0 (via 0x4216D0)<br>- otherwise: `(own +0x163 + Σ valid members' +0x163) / (1 + valid members)`, integer division | 0x5103C0 |
| internal/engine/card_inventory.go:473 | the setters' 1..999 clamps are not applied | **NOT-MODELLED-OK** (premise wrong) | 0x45B720 / 0x45BBA0 have no 1..999 clamp: they store the max and, on a raise, add the delta to the current value. The current-value setter 0x4FE510 clamps HP to `[0, 0x523320()]` (effective max), and HP 0 with lives (+0x120) consumes a life. A raise never exceeds the max, so the outcome is the same | 0x45B720, 0x45BBA0, 0x4FE510 |
| internal/resources/sound_bank.go:131 | comparator 0x40431D is a plain integer compare | **CONFIRMED** (within a bank) | 0x40431D → 0x6394B0: `stricmp(rec+0x37 bank name)`, then int `+0x8F` (= atoi(entry name)). One bank has one name, so the order is by hash. qsort is not stable: ties between duplicate names have no defined order | 0x6394B0, 0x639560 l.68-71 |
| internal/resources/ui_assets.go:267 | glyph box uses alpha != 0 | **CONFIRMED** for 32-bit surfaces | 0x628490 tests `(char)0x628940(px, fmt) != 0`. Per format: 0x15 A8R8G8B8 → byte A; 0x19 A1R5G5B5 → A bit; 0x1A A4R4G4B4 → A nibble; formats without alpha → 0xFF (whole cell) | 0x628940, 0x628490 |
| internal/rendering/particle_quads.go:131 | 0x7B2564 is asin | **CONFIRMED** | `fpatan(x, sqrt((1-x)(1+x)))` = asin(x) (CRT asin) | 0x7B2564 |
| internal/engine/combat_kill.go:400 | morale ripple visits only drawn units | **WRONG** | The loop visits **every unit record** (0x417AD0 count down to 1, 0x41B3F0), with no draw or alive filter. U in the killer's nation (killer nation != 0) and killer team +0x31 != 0 and U.team == killer team → gain. Otherwise, U in the victim's nation and victim team != 0 and same team → drop. Each goes through 0x4FE8C0 with `__ftol` | 0x7C6240 l.392-407 |
| internal/engine/combat_kill.go:401 (+ :490) | leader MORALE_DROP/BASE equipment not consulted | **WRONG** (reachable gap) | 0x4FE8C0 consults the leader's equipment enhancers 0x497E10(0x13) / (0x12) on every drop (FACTS l.373/381). The Gryphon ring ships with AdditionalEffectType MORALE_DROP (FACTS l.380), so the path is reachable. The port needs the leader's equipment list from the unit record, not from the drawn cunit | 0x4FE8C0, 0x497E10 |
| internal/engine/ground_drop.go:27 | unit radius = cylinder radius; item radius = sphere | **WRONG** in general, right for the shipped cylinder case | Offset `x = -(Ru + Ri + 15)`.<br>Ru by unit type CollisionType +0x1C3: 1 → -(+0x1D3); 2 → +0x1D7 (taken without negation; probably a negative box minimum [H]); 3 → -(+0x1FB). Shipped unit.res has 100 Cylinder and 17 Box3d types. The mapping of these names to the enum values 1..3 was not read, so which branch heroes take is [H].<br>Ri by item model +0xB8: 1 → +0xC8; 2 → max(\|+0xCC\|, \|+0xD8\|); 3 → +0xF0 | 0x512830 |
| internal/engine/ground_drop.go:29 + :32 | nation, heading, 0x52 record not written; tail untouched | **WRONG** | On success:<br>- the **world item record** (`0x425D20(recno)`, not the item type) gets nation `+8` = hero +2 and heading 0x499FD0(hero +0x1A)<br>- a 0x52-byte pickup record is created (0x456CD0 with the drop args, `+0x34` = world item, `+0x32` = hero nation, then position, heading and sector +0x335) and stored at item `+0xA2`<br>- the item model's collision kind `+0xB8` is set to 0 |  0x512830 tail |
| internal/engine/ground_drop.go:31 *(rc)* | drop angle on a private stream | **WRONG** | `0x590540(360)` is the gameplay RNG, one draw per attempt | 0x512830 |
| internal/engine/audio_runtime.go:113 *(rc)* | music and ambience picks on their own stream | **WRONG** | 0x4B3940 and the 0x4E6FE0 interval draw from 0x590540 = gameplay RNG 0xA45FA8 | 0x4B3940, 0x4E6FE0 |

### Exact Go change list (WRONG verdicts, by impact)

1. `internal/ai/civil.go` retreat (around :157-162): replace `w.Queue(u).Clear()` with re-giving task RETREAT (11), prio 99, params 0 (the give_task path, which also cancels orders). Make sure the next think with p1 = 0 issues APPROACH_PLACE(0), then stops, ends and re-gives the task, so the unit stays put. Add a test: after the end condition, the task is RETREAT and the unit does not move.
2. `internal/engine/mount_play.go`: replace `mountReach = 100` with `mountReachHorse = 70.0` (`mountReachElephant = 150.0` for kind 3). Change the search (around :70) to iterate recno from the highest down, skip the hero, use 3-D distance <= 70 and type kind == 2, and **stop at the first hit**. If that unit has a rider (+0x1E6 != 0), fail the mount; do not keep searching. The `+0x3C0` byte gate is set to 1 at unit creation (0x4F8550 l.309) and changed only by a script built-in (0x65E9A0, called from the exec 0x649920). Treat it as true unless that built-in is ported [S].
3. `internal/engine/ai_play.go` `onTaskSet` (:1254): for task 15, set the +0x29D flag and run the think immediately (synchronously) instead of marking it due next tick.
4. `internal/engine/combat_kill.go` `moraleRipple` (:401) and `setMorale` (:427): iterate all unit records in `ents.Units` (descending recno), not only drawn cunits. Apply the nation + team rule from the table to the records (and to the cunit copy if one is drawn).
5. `internal/engine/enhance.go:142`: replace `cu.morale` with a `teamMorale(rec)` implementing 0x5103C0 (integer average of the leader and its valid members; recurse to the leader when the team object is absent).
6. `internal/engine/combat_kill.go:347-350` and `combat_play.go:240`: roll `Range(3)` on the **sim/gameplay** RNG stream and use the suffixes `{"010", "011", "012"}`. Drop the cosmetic `0x44454154` stream if nothing else uses it.
7. `internal/engine/ground_drop.go`: draw the angle from the sim RNG (`rand(360)` per attempt). Write the nation (hero nation), the heading, a pickup record and the `+0xA2` link, and clear the model collision kind (+0xB8 = 0). Pick Ru and Ri per collision kind as in the table.
8. `internal/audio/env.go:62`: start `interval` at 0; later intervals are `Range(30000) + 30000`.
9. `internal/engine/audio_runtime.go:113`: pass the gameplay RNG stream to the music and ambience directors.
10. `internal/audio/music.go` `ChooseTrack`: remove the `!(StartSce == 0 && EndSce == 0)` exemption for non-type-5 rows, and always draw `r.Range(len(match))`, even for one match. `ChooseEnvLoop` rain: call `ChooseTrack(rows, TrackEnvLoop, "R", 0, r)` with **scenario 0**, because the original calls `0x4B3940(4, 4, 0)`. Passing the mission scenario would drop the 0/0 rain row once the exemption is removed.
11. `internal/engine/setMorale` / `combat_kill.go:427`: read the leader's equipment from its unit record (MORALE_DROP 0x13 / MORALE_BASE 0x12 via the enhancer query) even when the leader is not drawn.

### Not covered in i50 (117 entries, no verdict claimed)

Partial notes from reads done in i50:
- `structure/reach.go:162`: 0x499930 is only the item-position getter (+0x56/+0x5A/+0x5E). The distance is computed in the caller, which was not read.
- `ui/workshop.go:138`: 0x590A20 is round-half-away-from-zero (floor(|x| + 0.5), with the double 0.5 at 0x9D3E18; the sign is restored). The pressed scale value passed to it was not read.


`internal/ai/world.go:116`; `internal/animation/morph.go:255`; `internal/audio/system.go:323`; `internal/audio/system.go:451`; `internal/engine/ai_exec_t3.go:364`; `internal/engine/ai_exec_t3.go:365`; `internal/engine/ai_play.go:334`; `internal/engine/ai_play.go:427`; `internal/engine/ai_play.go:833`; `internal/engine/ai_search.go:126`; `internal/engine/ai_search.go:148`; `internal/engine/ai_search.go:221`; `internal/engine/ai_search.go:222`; `internal/engine/ai_search.go:307`; `internal/engine/ai_search_test.go:148`; `internal/engine/ai_teams.go:276`; `internal/engine/audio_play.go:154`; `internal/engine/audio_play.go:155`; `internal/engine/audio_play.go:203`; `internal/engine/audio_play.go:278`; `internal/engine/bow_aim.go:414`; `internal/engine/bow_aim.go:452`; `internal/engine/brief_nav.go:15`; `internal/engine/card_inventory.go:295`; `internal/engine/card_inventory.go:305`; `internal/engine/card_inventory.go:364`; `internal/engine/card_switch.go:19`; `internal/engine/combat_play.go:678`; `internal/engine/combat_play.go:694`; `internal/engine/combat_play.go:695`; `internal/engine/combat_play.go:721`; `internal/engine/combat_play.go:774`; `internal/engine/combat_play.go:1157`; `internal/engine/cutscene_camera.go:19`; `internal/engine/cutscene_camera.go:80`; `internal/engine/facility_play.go:231`; `internal/engine/facility_play.go:403`; `internal/engine/facility_play.go:462`; `internal/engine/facility_play.go:487`; `internal/engine/facility_screens.go:25`; `internal/engine/facility_screens.go:171`; `internal/engine/ground_pickup.go:38`; `internal/engine/ground_pickup.go:186`; `internal/engine/hero_actions.go:191`; `internal/engine/hero_combo.go:114`; `internal/engine/hero_shot_swap.go:37`; `internal/engine/hero_t5.go:76`; `internal/engine/hero_t5.go:262`; `internal/engine/hud_hold.go:40`; `internal/engine/interact_play.go:17`; `internal/engine/interact_play.go:135`; `internal/engine/interact_play.go:181`; `internal/engine/interact_play.go:200`; `internal/engine/interact_search.go:64`; `internal/engine/key_names.go:30`; `internal/engine/ladder_play.go:32`; `internal/engine/minimap_play.go:51`; `internal/engine/minimap_play.go:253`; `internal/engine/minimap_play.go:286`; `internal/engine/mission_script.go:108`; `internal/engine/movies.go:118`; `internal/engine/particles.go:181`; `internal/engine/particles.go:216`; `internal/engine/particles_hooks.go:112`; `internal/engine/particles_hooks.go:132`; `internal/engine/particles_hooks.go:175`; `internal/engine/particles_hooks.go:272`; `internal/engine/particles_hooks.go:305`; `internal/engine/path_block.go:281`; `internal/engine/render_flicker.go:17`; `internal/engine/render_lightning.go:70`; `internal/engine/render_lightning.go:93`; `internal/engine/render_lightning.go:94`; `internal/engine/render_morph.go:36`; `internal/engine/savegame.go:123`; `internal/engine/screens.go:570`; `internal/engine/sell_price.go:12`; `internal/engine/shot_hits.go:16`; `internal/engine/shot_hits.go:25`; `internal/engine/siege_push.go:220`; `internal/engine/unique_drop.go:18`; `internal/engine/unique_drop.go:95`; `internal/engine/unit_ghost.go:32`; `internal/engine/unit_ghost.go:68`; `internal/engine/units_host.go:337`; `internal/engine/workshop.go:22`; `internal/gameplay/script/builtins_m8b.go:634`; `internal/gameplay/script/builtins_m8b.go:1545`; `internal/gameplay/script/builtins_units.go:1810`; `internal/gameplay/structure/reach.go:162`; `internal/gameplay/structure/set.go:624`; `internal/physics/drive.go:188`; `internal/platform/mixer.go:185`; `internal/platform/mixer.go:324`; `internal/platform/openal_device_darwin.go:36`; `internal/rendering/flicker.go:23`; `internal/rendering/lightning.go:58`; `internal/rendering/particle_quads.go:193`; `internal/rendering/particle_sim.go:517`; `internal/rendering/scene.go:143`; `internal/rendering/video.go:56`; `internal/savecompat/fresh.go:116`; `internal/ui/armory.go:13`; `internal/ui/barrack.go:14`; `internal/ui/brief.go:234`; `internal/ui/combo.go:70`; `internal/ui/combo.go:72`; `internal/ui/ending.go:478`; `internal/ui/minimap_draw.go:196`; `internal/ui/minimap_draw.go:342`; `internal/ui/minimap_draw.go:343`; `internal/ui/minimap_draw.go:379`; `internal/ui/text.go:177`; `internal/ui/workshop.go:17`; `internal/ui/workshop.go:138`; `internal/ui/minimap/fog.go:150`; `internal/ui/minimap/tiles.go:6`;

Suggested order for the next pass: internal/engine/ai_*.go (0x54B480 grid order, 0x45E620 slots), combat_play.go (0x693170 / 0x6A31D0, 0x509000, 0x75D540), hero_*.go, then UI and rendering.
