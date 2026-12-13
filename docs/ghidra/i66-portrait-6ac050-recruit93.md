# i66: hero-strip portrait names, 0x6AC050 path copy, RECRUIT +0x93

Tools: `dq.py` text dump, `dis.sh` raw disassembly, and a read-only parse of `joan.exe` data (tables 0x9DE64C..0x9DE6AC, the strip type-name table 0xA27D48). Shipped data was read read-only: `Resource/INTERFAC.SET`, `unit/unit.res`, and `unit/*_p.am1`.
Tags: [C] read from code with constants resolved; [S] strongly supported; [H] inferred.

Surprises first:
- Joan's strip portrait swaps two names: `JOAN_ARMOR_LV1` gives `JOANC2` and `JOAN_ARMOR_LV2` gives `JOANC1` (dis 0x6FC2BD..0x6FC356) [C]. Joan starts with `EArmorCode JOAN_ARMOR_LV1` (unit.res) [C], so the original shows `JOANC2` at mission start. Go hardcodes `JOANC1`.
- The `_P.AM1` portrait model is dead. 0x42F9C0 builds the name and passes it to 0x6FE480, which is an empty function (dis 0x6FE480..0x6FE491: prologue, epilogue, nothing else) [C].
- The HUD face state (hud +0x30 = 0 / 3 / 5) is also dead. The only reader, the player-panel builder, appends the same `"1"` in all three branches (dis 0x6FA72F, 0x6FA74D, 0x6FA75F: `push 0x9D8DE4`) [C].
- Share mode in 0x505DD0 needs the unit's own body to stand on a walk-mesh polygon (`0x50AC20` = body +0x20E != 0), in addition to the guide tests (dis 0x505EED `cmp [ebp-0x18],0; je normal`) [C]. i23, i65 and `internal/engine/path_share.go` do not mention this gate.
  - [S] Its scope is small. Every stage loads `MAP\<stage>.PFD` as a mesh record (0x4F2F80, FACTS i34), so grounded walkers are normally on-mesh. The gate only drops units that are off-mesh (+0x20E == 0, i55).
- In 0x6AC050 the cross-mesh hand-over has no effect: every exit of that block reaches 0x6AC6CF, which clears the continue flag and returns [C].

---

## Q1. Hero-strip slot sprite name builder

### ANSWER
- [C] There is no format string. For each strip slot, 0x6F9B60 (main HUD draw, strip block when `param_1 & 1`) fills a 401-byte name buffer at `ebp-0x418`:
  - it resets the buffer to `""` (`0x5A1440(0x9CFB9C)`, an empty string);
  - it then runs a case-insensitive full-string compare chain (`0x7C07B0`) of the unit type's **CFileName** (type record `0x42D0A0(unit+0x3B)` + 0x100) against fixed names;
  - for the four armoured heroes it also compares the code of the equipped armour item (item type `0x425CE0(unit+0x15F)` +0x10, table 0xA58F50, stride 0x2BF) with `<HERO>_ARMOR_LV1..3`.
- [C] The mapping, in chain order (the first match wins):

| CFileName | armour item code | sprite (MAINGAME) |
|---|---|---|
| JOAN | JOAN_ARMOR_LV1 | **JOANC2** |
| JOAN | JOAN_ARMOR_LV2 | **JOANC1** |
| JOAN | JOAN_ARMOR_LV3 | JOANC3 |
| JEAN | JEAN_ARMOR_LV1 / LV2 / LV3 | JEANC1 / JEANC2 / JEANC3 |
| LAHIRE | LAHIRE_ARMOR_LV1 / LV2 / LV3 | LAHIREC1 / LAHIREC2 / LAHIREC3 |
| ALENCON | ALENCON_ARMOR_LV1 / LV2 / LV3 | ALENCOC1 / ALENCOC2 / ALENCOC3 |
| RICHEMON | (none) | RICHEMON |
| CHARLES | (none) | CHARLES |
| FLAVY | (none) | FLAVY |
| BASTARD | (none) | BASTARD |

- [C] Fallback: if no CFileName matches, or a JOAN / JEAN / LAHIRE / ALENCON hero wears an armour whose code is none of LV1..3, the buffer stays `""`. Nothing is drawn for the portrait: 0x633500 returns 0 when the name's first byte is 0 or the sprite lookup `0x620B40` fails. The frame, CPTOP, the HP bar and the other layers of the slot are still drawn.
- [C] The portrait is drawn at `(tbl68C[i] - 800 + W, H - 0x78)`, layer 9, with the slot tint `local_288`. Table 0x9DE68C = {69, 161, 253, 345, 437, 529, 621, 713}, the same values as 0x9DE64C. Slot index `i = 8 - n + k`.
- [C] The inputs are only CFileName and the armour item code. HP, the hurt or face state, selection and death do not change the name. Other state changes only these:
  - **Tint**: `0xFFFFFFFF` when unit +0x2F == 0 (a raw char; i51 uses the same test in switch_controllable_unit), the prisoner byte +0x2E1 == 0 (0x432B90), and the position test `0x717A90(unit pos)` is true; otherwise `0x80FFFFFF` (dis 0x6FAFC1..0x6FB01B).
    - 0x717A90 runs with ECX = hud+0x1D69, a view-window object.
    - It returns 1 when the object's flag +0xE == 0 or `0x561320(obj+8) != 0`, and 0 when the unit `obj+0x13` is invalid.
    - Otherwise it returns `|ftol(dx)| < (obj+4)->+0x21 / 2 && |ftol(dy)| < (obj+4)->+0x25 / 2`, with d measured from that unit to the point [C structure; the __ftol operands S].
  - **Selected**: CSELECT / MSELECT overlay frames (`(clock - hud+0x147)/100 % 8`, frames 1..3).
  - **Hit**: DSWORD / CHIT / MHIT alerts (i58).
- [C] When it is rebuilt: every drawn frame. The list itself is rebuilt each frame by 0x6FF950, called at the top of the strip block. Nothing is cached, so a hero switch, a companion joining or leaving, a death or an armour change shows on the next drawn frame.
- [C] The list 0x6FF950 does the following:
  - It scans unit recnos from the highest down. A unit is kept when it has the controlled hero's nation (+2), ranking +0x104 > 3, +0x30 == 0, and type id +0x3B in the 8-entry table DAT_00A6A570, and when **0x42D0E0 (dead: HP +0x135 < 1 && +0x120 == 0) is false** (ECX = the candidate, dis 0x6FFA33).
  - The unit goes into the slot of its table index (the lowest recno wins per type).
  - The list is compacted in table order and capped at 8.
  - The table is filled in the HUD ctor 0x6F94F0 from the names at 0xA27D48 (stride 0x21): JOAN_OF_ARC, JEAN_DE_METZ, LAHIRE, ALENCON, ORLEAN, CHARLIE7, arthur_de_richemont, FLAVY.
  - **Conflict with i36:** i36 calls the 0x42D0E0 test "not hidden". It is the dead test. Dead heroes leave the strip.
- [C] unit.res maps those types to CFileName JOAN, JEAN, LAHIRE, ALENCON, BASTARD, CHARLES, richemon, FLAVY. Every strip hero therefore has an entry in the chain. INTERFAC.SET holds all 16 strip sprites (70x88): Joanc1-3, jeanc1-3, lahirec1-3, alencoc1-3, richemon, charles, flavy, bastard.
- [C] Player panel (the other HUD portrait): `CFileName + "1"` at (15, H-0x6C), unchanged (FACTS 812). Its three face-state branches append the same `"1"`.
  - MAINGAME has only Joan1-3, jean1-3, lahire1 and alencon1 as 58x90 panel sprites.
  - So a controlled BASTARD, CHARLES, FLAVY or richemon gets no panel portrait (the name lookup fails), and Joan2/3 and jean2/3 are never used [C].
- [C] Portrait model `_P.AM1` (hero switch 0x42F9C0, i63 Q7):
  - `buf = type+0x25` (the model file name); the part from the last `.` is replaced by `_P.AM1`;
  - a second buffer gets the same name without the extension;
  - both go to `0x6FE480(buf, base)`, an empty `__thiscall` stub. 0x9CFBA0 `"_P.AM1"` has no other user.
  - `unit/joan_of_arc_p.am1`, `jean_de_metz_p.am1` and `alencon_p.am1` ship but are never loaded by this path.
- [C] Face state:
  - `0x6FE4A0(s)` stores hud+0x31 = old +0x30 and hud+0x30 = s.
  - Callers: the HUD reset 0x703750 (hero switch) and the per-frame HUD tick 0x6FD8B0. Both pick 5 when HP < max/3, 3 when HP < 2*max/3, else 0, using the displayed HP snapshot +0x20 against max +0x13D.
  - The value has no visible effect, as shown above. No reader of +0x31 was found [S].

### CONFIDENCE
[C] for the chain, the strings, the tables and the stubs. [S] that unit +0x15F is initialised from unit.res `EArmorCode` (FACTS 812 names +0x15F as the armour item id, but its initialiser was not read here).

### EVIDENCE
- 0x6F9B60 l.1112-1266 (decompile), dis 0x6FC269..0x6FC36B: `push 0x9CFB9C; call 0x40245F (strcpy)`; `push 0x9D99E0 "JOAN"`; type +0x100; `call 0x7C07B0`; then the armour compares `0x9DE7F4 JOAN_ARMOR_LV1 -> 0x9DE7EC JOANC2`, `0x9DE7D8 LV2 -> 0x9DE7D0 JOANC1`, `0x9DE7BC LV3 -> 0x9DE7B4 JOANC3`.
- Draw: l.1279-1289 `0x633500(tbl68C[...] - 800 + W, H - 0x78, 9, 0x417D90(buf), ...)`. 0x417D90 returns ECX, the buffer.
- 0x633500 head: `if (... *name == 0 || 0x620B40(...) == 0 ...) return 0`.
- 0x5A1440 = `strncpy(this, s, 400)`, 0x5A1550 = `strncat`, 0x5A1170 = `*this = 0`.
- 0x6FF950 (whole function); table writer 0x6F94F0 l.35-38.
- 0x42F9C0 l.25-32; 0x6FE480 dis; 0x6FE4A0; 0x6FD8B0 l.50-62.

### Go spec
- Add `ui.StripPortrait(cFileName, armourCode string) string` [C]:
  ```
  switch upper(cFileName):
  case "JOAN":    LV1 -> "JOANC2", LV2 -> "JOANC1", LV3 -> "JOANC3"   (codes JOAN_ARMOR_LVn, case-insensitive)
  case "JEAN":    JEAN_ARMOR_LVn    -> "JEANCn"
  case "LAHIRE":  LAHIRE_ARMOR_LVn  -> "LAHIRECn"
  case "ALENCON": ALENCON_ARMOR_LVn -> "ALENCOCn"
  case "RICHEMON", "CHARLES", "FLAVY", "BASTARD": the same name
  default: ""   // no portrait sprite; the rest of the slot is still drawn
  ```
  An armour code outside LV1..3 also gives `""`.
- `internal/engine/hud.go:199` should rebuild `m.Slots` every frame [C]:
  - take the 0x6FF950 list (8 hero types in table order; controlled-hero nation; ranking > 3; +0x30 == 0; not dead; the lowest recno per type);
  - `Controlled` = `recno == controlled hero`;
  - `Portrait = StripPortrait(type CFileName, armour item code)`;
  - `Active` (tint) = `+0x2F == 0 && prisoner +0x2E1 == 0 && 0x717A90(pos)`. Today's "alive and not hidden" does not match, and dead heroes are not in the list at all.
- Do not model `_P.AM1` or a face-dependent portrait: both are no-ops in the original [C]. `PlayerStats.Portrait` stays `CFileName + "1"`. Leave it empty or let the sprite lookup fail silently when the atlas has no such sprite.

---

## Q2. 0x6AC050

> **Correction (i67):** sector byte `+0x43` is not an "own mesh" flag. It is the stream state of the world node record (0 unloaded, 1 loaded), see [i67](i67-sector-43-15f.md) Q1. The "blocked" return value 2 of `0x6736E0` is a geometric miss (i67 Q3a), and unit `+0x15F` is the armour item id that neither `0x505DD0` nor `0x6AC050` touches (i67 Q2). Where this section disagrees, i67 wins.

### ANSWER
- [C] 0x6AC050 is the **share-mode path copy on the walk mesh**. It rebuilds the unit's own path list by tracing the guide's remaining path, shifted by the unit's offset to the guide, through the nav polygons of the unit's placed-model mesh. It starts from the unit's current polygon and clips at the first wall.
- [C] One caller: 0x505DD0 at 0x506107 (the path request; via thunk 0x401D11).
- [C] When it runs: in the share branch of 0x505DD0. The full gate, in order:
  1. Request has share flag (`param_6 & 0xFF`), **unit body polygon `p = 0x50AC20()` != 0** (unit +0x2F5 → +0x5C → 0x6AF310 → +0x20E; 0 = off-mesh, i55), guide (`param_7`) valid, guide not dead (0x42D0E0), and 3-D `|unit - guide|^2 <= 102400.0` (0x9D7510). If any test fails, the request is normal.
  2. The guide path list (guide +0x432) is empty: return **3**.
  3. Goal = guide's last node + (unit - guide) in x and y, with the node's z. If the unit is already exactly on the goal in x and y: return **0**.
  4. Unit sector `+0x339 == 0`: return **3**.
  5. Clear the unit's path unless it is on a running track route (+0x3C9 != 0, task +0x2A5 == 14, a non-empty list, a sector with +0x5C). Set `wait(+0x3F6) = waitInit(+0x3FA)`.
  6. If the goal is inside the sector box (`0x60D5F0`, ECX = sector+8, arg = goal) **and** +0x3C9 == 0 **and** sector byte +0x43 != 0: call 0x6AC050 (below). Then recompute path length +0x40E and return `list non-empty ? 1 : 3` (`(-(n != 0) & 0xFE) + 3`).
  7. Otherwise, plan normally toward the goal with the /32 world grid (0x66CB40) and return `2 - (n != 0)`.
  - The `p == 0` test in step 6 (return 0) is unreachable, because step 1 already requires `p != 0` [C].
- [C] Arguments (13 dwords, cdecl, `add esp, 0x34`):
  `(recs = 0xA57636, count = [0xA57BB2], recIdx = (0x4A2B20(recs, count, body+0x212) - 0xA57636) / 0x34, poly = p, dst = unit+0x432, src = guide+0x432, offX = ftol(dx), offY = ftol(dy), offZ = ftol(dz), unitX, unitY, unitZ (floats, unit +0xE), BODY_R = DAT_00A3CC9C (int))`.
  - `(dx, dy, dz) = unit - guide`.
  - `offZ` is never read.
  - `ftol` truncates.
- [C] Effect:
  1. `rec = recs[recIdx]`, record origin (`rec+8`, `rec+0xC`) as ints (h2 layout). `P = (ftol(unitX - rec.i08), ftol(unitY - rec.i0C))`.
  2. Clear `dst`; start = unit position (dst +0x1D/+0x21/+0x25 floats, +0x29/+0x2D/+0x31 and +0x35/+0x39/+0x3D the ftol ints).
  3. For each guide segment k = 1..count(src):
     - `A = ftol(src[k-1].xy + off - rec.origin)`, `B = ftol(src[k].xy + off - rec.origin)`, both integer and record-local.
     - **Attach**: until attached, a segment is skipped unless `len2 = dx^2 + dy^2 > 0` and `cross^2 / len2 < 9.0` (0x9D56C8). Here `(dx, dy) = B - A` and `cross = dx*(P.y - A.y) - dy*(P.x - A.x)`, in i32 arithmetic with the products as int and the division as float. So the unit must lie within 3 units of the segment's infinite line. On attach, `A = P`.
     - **Walk** from A to B over polygons with `r = 0x6736E0(&next, &C, poly, A, B)`. `last` starts at A.
       - `r == 0` (B inside poly): append `B`; the segment is done; continue with the next segment and keep `poly`.
       - `r == 1` (crossing C into `next`):
         - `next != 0` and that polygon's `+0x20 != 1`: `poly = next`, `last = C`; repeat the walk (stop if `A == C`).
         - Otherwise (no neighbour or a blocked neighbour): append `C` and **stop**.
         - With `next == 0` the code first searches the other records for a polygon at C (`0x6731D0`, nearer z wins, ties go to the second candidate) and may switch record and poly. It still exits through 0x6AC6CF (flag = 0, return). The hand-over has no effect, so treat it as a stop.
       - `r == 2` (blocked): append `last` if it differs from A, then stop.
     - An appended node is `(x + rec.i08, y + rec.i0C, z = 0x664180(poly, x, y))` as float, with the truncated int copies (0x66E870).
  4. Return after the last segment or at the first stop (void).
- [S] Sector +0x43 marks a sector whose interior is planned on its own mesh: the normal branch of 0x505DD0 uses the sector-local 0x66CB40 planner when the goal is inside and +0x43 != 0. Its writer was not located.

### CONFIDENCE
[C] for the gate, the arguments, the attach test and the walk outcomes (decompile plus dis 0x6AC050..0x6AC7F9, 0x505EDC..0x505F3C, 0x50604C..0x50610C). [S] for the meaning of the 0x6736E0 return codes (inferred from how each is handled) and for sector +0x43.

### EVIDENCE
- 0x505DD0 l.86-89 (the gate OR-chain) and dis 0x505EDC..0x505F22; l.433-440 (status 3 / 0); l.453-457 and dis 0x50600B..0x50604C: `ecx = [unit+0x339]+8; call 0x60D5F0(&goal)`, `cmp +0x3C9,0`, `movsbl [sector+0x43]`.
- 0x506052 `cmp [ebp-0x18],0` → 0x5061FF (return 0).
- Call 0x50605C..0x506107.
- 0x6AC050: dis 0x6AC05C..0x6AC130 (setup); 0x6AC15B..0x6AC29D (segment loop and attach, `fcomps 0x9D56C8`); 0x6AC2E5..0x6AC7DD (walk); 0x6AC6C6/0x6AC6CF (exit after the record search).

### Go spec
- `shareGoal` (`internal/engine/path_share.go`) must also return `ok = false` (normal request) when the unit has no walk-mesh polygon [C]. That is i55's "off-mesh", body +0x20E == 0. The Go has no per-body polygon id. The nearest equivalent is "the unit stands on a nav polygon"; if the port treats every grounded unit as on-mesh, document that [H]. In shipped stages the stage PFD is itself a mesh record, so this rarely matters for walkers [S].
- After the goal rewrite [C]:
  - `rt.sector(unit) == nil` → status 3;
  - else, if goal inside sector box && no track && sector.ownMesh → `copyGuidePath`, status = `len(path) > 0 ? 1 : 3`;
  - else plan to the goal (1 / 2).
- `copyGuidePath(unit, guide)` [C]:
  - integer record-local coordinates (truncate);
  - attach on the first guide segment with `cross^2 / len2 < 9`;
  - start from the unit point;
  - walk the segments through nav polygons, appending each segment end at polygon height;
  - at the first wall, mesh edge or blocked neighbour, append the crossing point and stop;
  - never switch to another mesh.
- Without a polygon walker, an acceptable approximation is to copy the shifted guide nodes from the attach segment on, truncated to the first segment that the nav mesh rejects [H].

---

## Q3. RECRUIT facility record +0x93

### ANSWER
- [C] Writer: the RECRUIT per-frame update **0x468600** (vtable 0x9D07F8, set by ctor 0x468300; slot +0x10 = 0x9D0808 → thunk 0x4021B2). It sets `obj+0x93 = ftol(double(place.pool) - double(place.pop) * 0.95)` every world tick, with `place = obj+0x6D`, `pool = +0x52` (0x469360), `pop = +0x56` (0x4693B0) and 0.95 = double 0x9D0870. `ftol` truncates toward zero, so the value can be negative.
- [C] Call chain: 0x4E5FC0 (world update, skipped while paused) → 0x46D4A0 (every live facility, `vtbl+0x10`), right after the place tick 0x4C55D0 → 0x4C3330 (pool += 1 every 60000 ms while pool < pop).
- [C] Other accesses: the save writer 0x480880 and reader 0x480690 copy it as tail +0x1A (i64 F5).
  - The barrack screen 0x6BDA00 recomputes the same expression from the place and clamps it to 0..20 into its own +0x72; it does not read +0x93.
  - Every other `+ 0x93)` hit in the dump belongs to other objects (UI widget 0x6B4700, minimap marker 0x716010, unit 0x5229A0). None of the 23 remaining hit functions calls a facility getter: they were filtered for `0x43C450`, `0x40953E`, `0xA5D100`, `0x469360` and `0x4693B0`, with no match.
  - So +0x93 has **no gameplay reader**. A loaded value is overwritten on the next world tick.
- [C] Value range:
  - `pool <= pop` in normal play (refill stops at pop, and capture 0x654C80 refills to pop), so the value is at most `trunc(0.05 * pop)` and goes negative once purchases (0x6BDC00) push the pool below 95 %.
  - Place init 0x433EA0 (from the place parser 0x55A090) sets pool = pop = 400 (0x190). barrack_set_recruit_list (0x468790) sets both to the list's Population (RECRUIT.RES +0xB0) when it is > 0.
  - So the steady value is 20 for a default place, `trunc(0.05 * P)` for a list with Population P, and 0 before the first tick (the ctor memsets +0x79..+0x98).
  - [S] Precision: 0.95 is stored slightly below 0.95. When `0.95*pop` is an exact integer and the FPU runs at 64-bit precision, truncation of a negative result can give one more than the exact value (pool 379, pop 400 → 0 instead of -1). At 53-bit or 24-bit precision (D3D) the product rounds to the exact integer. No reader exists and the UI clamps to >= 0, so nothing visible depends on this.
- [S] Meaning: recruits available = troops in the pool above the 95 % reserve of the place Population. The barrack UI shows the same number, clamped 0..20.
- [C] Consistency rule: 0x468600 dereferences `0x43C450(+0x91)` (table 0xA5D100) without a null check (FACTS i53). A RECRUIT with `+0x91 == 0` has therefore never ticked, so +0x93 is 0 in any reachable state with +0x91 == 0.
- [C] The mission autosave is taken in the first frame's render 0x4D48F0 (FACTS 836). 0x499960 calls the render (l.82) before the world update 0x4E5FC0 (l.122) in the same frame, so the first-frame autosave precedes the first 0x468600 call. [S] No world update runs between the mission start (0x41C810) and that render.

### CONFIDENCE
[C] for the formula, the per-tick writer, the absence of readers, the place defaults 400/400 and the frame order. [S] for the meaning and for "no update before the autosave".

### EVIDENCE
- dis 0x46860C..0x468642: `ecx = [obj+0x6D]; call 0x403B16 (→0x469360); fild; fstpl; ecx = [obj+0x6D]; call 0x408AB2 (→0x4693B0); fild; fmull 0x9D0870; fsubrl; call __ftol; mov [obj+0x93], eax`.
- 0x46D4A0 (`(**(code **)(*obj + 0x10))()` per facility), called from 0x4E5FC0 l.30 after 0x4C55D0 l.29.
- 0x433EA0: `0x469330(400); 0x469380(400)` with ECX = this (dis 0x433EE1..0x433EEE).
- 0x468790 dis 0x468910..0x468934 (setters on `[obj+0x6D]`).
- 0x499960 l.82 / l.122.
- 0x468300: `*this = 0x9D07F8`.

### Go spec
- `internal/savecompat/fresh_entities.go` case 3 [C]: keep **+0x93 (tail +0x1A) = 0** for the fresh first-frame autosave. It is consistent with +0x91 = 0 and the null lists that the writer already emits, because the record has never ticked.
- If the Go writer ever emits a linked RECRUIT (+0x91 != 0, lists present), which is a mid-mission save, write `int32(trunc(float64(pool) - float64(pop) * 0.95))` from the owning place [C]. With no recruit-list Population that is 20 (400/400); with Population P > 0 it is `trunc(P - 0.95*P)`.
- Runtime [C]: recompute every world tick after the place pool tick. Nothing reads it, so it matters only for save byte parity. The barrack UI keeps its own `clamp(value, 0, 20)`.

---

## FACTS lines

- i66: hero-strip portrait name (0x6F9B60, per slot, every frame): buffer reset to "" then a case-insensitive chain on the type CFileName (+0x100): JOAN by armour item code (+0x15F → item type +0x10) LV1 → JOANC2, LV2 → JOANC1, LV3 → JOANC3 (swap of 1 and 2); JEAN/LAHIRE/ALENCON LVn → JEANCn/LAHIRECn/ALENCOCn; RICHEMON/CHARLES/FLAVY/BASTARD fixed; no match or other armour → "" → no portrait draw (0x633500 returns on an empty name); drawn at (tbl 0x9DE68C[i] - 800 + W, H - 0x78) layer 9 | 0x6F9B60,0x633500 | C | i66#Q1
- i66: hero list 0x6FF950 is rebuilt every drawn frame; it excludes dead heroes (0x42D0E0 on the candidate; corrects i36 "not hidden"); table DAT_00A6A570 = JOAN_OF_ARC, JEAN_DE_METZ, LAHIRE, ALENCON, ORLEAN, CHARLIE7, arthur_de_richemont, FLAVY (0xA27D48 stride 0x21, ctor 0x6F94F0); slot tint full when +0x2F == 0 && +0x2E1 == 0 && 0x717A90(pos), else 0x80FFFFFF | 0x6FF950,0x6F94F0 | C | i66#Q1
- i66: Joan starts with EArmorCode JOAN_ARMOR_LV1, so the strip shows JOANC2 at mission start | unit.res | C (init of +0x15F S) | i66#Q1
- i66: HUD face state (hud +0x30 = 0/3/5 by HP thirds, 0x6FE4A0) has no visible effect: the panel appends "1" in all three branches; portrait model "<model>_P.AM1" from 0x42F9C0 goes to the empty stub 0x6FE480 (shipped *_p.am1 unused) | 0x6FE4A0,0x6FE480,0x42F9C0 | C | i66#Q1
- i66: share mode in 0x505DD0 also requires the unit body polygon 0x50AC20 (+0x20E) != 0; then guide path empty → 3; goal = guide last node + offset; on goal → 0; no sector → 3; goal in sector box && +0x3C9 == 0 && sector +0x43 → 0x6AC050 copy, return n ? 1 : 3; else normal grid plan | 0x505DD0 | C | i66#Q2
- i66: 0x6AC050(recs 0xA57636, count, recIdx, poly, dst unit+0x432, src guide+0x432, offX, offY, offZ (unused), unit xyz, BODY_R): dst = unit start; skip guide segments until the unit is within 3 of the segment line (cross^2/len2 < 9.0, ints, record-local); A = unit; walk polygons (0x6736E0): 0 append B and continue, 1 into a free neighbour continue, wall / edge append the crossing and stop, 2 append the last crossing and stop; node z = 0x664180; the cross-mesh search never takes effect (exit 0x6AC6CF) | 0x6AC050 | C | i66#Q2
- i66: RECRUIT +0x93 written every world tick by vtbl+0x10 0x468600 (from 0x46D4A0 after 0x4C55D0) = trunc(pool - 0.95*pop) of place +0x6D; no reader besides save copy; place init 0x433EA0 pool = pop = 400 → 20; list Population P → trunc(0.05P); 0 before the first tick; fresh autosave (render before update in 0x499960) → 0 | 0x468600,0x46D4A0,0x433EA0,0x499960 | C (meaning S) | i66#Q3
