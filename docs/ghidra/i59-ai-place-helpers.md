# i59: AI place helpers, RETREAT end, segment helper

Scope: `0x6547E0`, `0x6547A0`, `0x653F30` (place helpers called by the type-2 task 6 handler `0x5370D0`, the archer DEFEND_PLACE handlers `0x540640` / `0x541B10` and RETREAT `0x545D50`), `0x656410` (called at the RETREAT end) and the segment helper `0x664C60`. Sources: text dump (`dq.py f`, `callers`, recursive grep of the dump for `+ 0x1d2)`), raw disassembly (`dis.sh`) of `0x6547A0`, `0x6547E0`, `0x653F30`, `0x656410` and the thunks it calls.

## Headline

1. `0x656410` is the script built-in **`set_unit_dead` (id 121)**, not a "clear task" or "particle cleanup" helper. RETREAT therefore **kills the retreating unit** when it is inside the place (or at once when task parameter 3 < 1): HP goes to 0, the actor and the weapon/shield models start the normal 10 s corpse fade, collision and shadow are switched off, and the per-frame pass `0x51E280` deletes the unit 10 s later. No death clip, no death hit-script event. This corrects the FACTS RETREAT lines (299, 336) and the net effect of i50#1 ("the unit stands still in task 11"): the re-given RETREAT never runs, because the type handler preamble `0x42D0E0` returns at once for a unit with HP < 1 and no extra life.
2. The three place helpers are the script built-ins `is_unit_inside_place` (170, `0x653F30`), `get_place_unit_view_angle` (183, `0x6547A0`), `set_place_unit_view_angle` (184, `0x6547E0`). The switch cases in the built-in dispatcher `0x649920` are 0x79 / 0xAA / 0xB7 / 0xB8 = the table ids 121 / 170 / 183 / 184.
3. Place `+0x1D2` (the "unit view angle", float radians) has exactly one writer (`0x6547E0`) and one reader (`0x6547A0`) in the whole program. The AI calls of both are gameplay no-ops (the getter's result is discarded; the setter writes 0.0 to a field nothing else reads).
4. Go bug: `get_place_unit_view_angle` (builtins_m8b.go:1098) returns `ftol(radians)`; the original divides by 0.017453292 first and returns truncated **degrees**. Because of float32 storage and truncation, a set/get round trip returns `d - 1` for about half of the integer degrees (171 of 361 in 0..360; e.g. 5, 10, 13, 17, 20).

## Q1. Place helpers

### 0x6547E0 set_place_unit_view_angle(place, deg)

**ANSWER.** `place +0x1D2 = (float32)(deg * 0.017453292)`; returns 1. No validity check: the place pointer comes from `0x456C70` (`0x41B3F0` on the place manager `0xA484D0`), so an invalid place id writes through a null base (address 0x1D2) and would fault. In the AI it is called as `0x6547E0(place, 0)` on attack, which resets the field to 0.0; no other code reads the field except the getter below, so the call has no gameplay effect.

**CONFIDENCE.** [C]

**EVIDENCE.** dis `0x6547E9 fildl 0xc(%ebp); fmuls 0x9cf884; fstps -0x4(%ebp)`, then `call 0x4072CA` (place lookup) with ECX = `0xA484D0`, store at `+0x1D2`; `0x9CF884` = 0x3C8EFA35 = 0.017453292 (float32, exactly 0.01745329238474369). Callers: `0x5408B2` (`0x540640`), `0x53E37A`, `0x534A22`, `0x53720D` (`0x5370D0`), `0x53A196`, `0x541D2B` (`0x541B10`), `0x53C04F`, and the built-in dispatcher `0x64AB7F` (case 0xB8 = id 184). Recursive grep of the dump for `+ 0x1d2)`: the only float access is this write (`0x41B640:40` reads `+0x1D2` of a different object kind, `0x4CD5D0` is the battle object's timer); the place loader `0x55A090` and the place section reader `0x47FD00` do not touch `+0x1D2`, so it is 0 after the constructor and travels in the 0x1F6-byte place save record.

### 0x6547A0 get_place_unit_view_angle(place)

**ANSWER.** Returns `__ftol(place+0x1D2 / 0.017453292)`: the stored angle in degrees, truncated toward zero. No side effects. In the AI (type 6 leader block of `0x5370D0` l.40, `0x540640`, `0x541B10`, the other type handlers) the return value is discarded; the only effect is the lookup (which, like the setter, would fault on an invalid place id).

**CONFIDENCE.** [C]

**EVIDENCE.** dis `0x6547B2 call 0x4072CA` (ECX `0xA484D0`); `0x6547B7 flds 0x1d2(%eax)`; `0x6547BD fdivs 0x9cf884`; `0x6547C3 call 0x7B26CC` (`__ftol`, truncation); result in EAX. Callers: the same seven AI handlers plus the dispatcher `0x64AB50` (case 0xB7 = id 183). Round trip simulated exactly (store rounded to float32, quotient by the float32 constant, truncation; the quotient error is ~1e-5, far above x87 rounding, so 53- or 64-bit precision control gives the same result): of 0..360 only 190 values survive; the rest return `d - 1` (negative values return `d + 1`, toward zero). Survivors: 0-4, 6-9, 11, 12, 14-16, 18, 19, 21, 22, 24, 25, 28, 30, 32, 33, 35, 36, 38, 39, 41, 42, 44, 45, 47, 48, 50, 53, 56, 59, 60, 61, 64-66, 70-72, 76-78, 82-84, 88-90, 94-96, 99-101, 105-107, 111-113, 115, 118, 120, 122, 123, 125, 127, 128, 130, 132, 135, 137, 139, 140, 142, 144, 147, 149, 151, 152, 154, 156, 159, 161, 164, 166, 168, 169, 171, 173, 176, 178, 180, 181, 183, 185, 188, 190, 192, 193, 195, 197, 198, 200, 202, 205, 207, 209, 210, 212, 214, 217, 219, 221, 222, 224, 226, 227, 229-231, 235, 236, 240, 241, 244-246, 249-251, 254-256, 259, 260, 264, 265, 269, 270, 273-275, 278-280, 283, 284, 288, 289, 293, 294, 298, 299, 302-304, 307-309, 312, 313, 317, 318, 322, 323, 327, 328, 331-333, 336-338, 341, 342, 346, 347, 351, 352, 356, 357, 360.

### 0x653F30 is_unit_inside_place(place, unit)

**ANSWER.** Returns 1 when the place id is valid (`0x456CA0 == 0`), the unit id is valid (`0x428B70 == 0`; dead units still in the table count) and the unit position `+0xE/+0x12/+0x16` (x, y, z, the same vector `0x4FEDB0` returns) lies inside the place box at `place +0x3A` (min x,y,z then max x,y,z) with inclusive bounds on all three axes (`0x60D5F0`); else 0. No side effects. It is the same test search filter letter 2 `P` uses in `0x54B480` (l.172-179, l.389-396), and the same raw world box test (the HD != 0 places keep a local box, quirk of i53). Gameplay meaning: in DEFEND_PLACE / type-2 task 6 the defender approaches its target T only while T stands inside the defended place; in RETREAT it is the arrival test (the unit itself inside the place box, z included: box z runs from place Z - 64 to Z + H + 64).

**CONFIDENCE.** [C]

**EVIDENCE.** dis `0x653F3D` ECX `0xA484D0` call `0x40269E` (`0x456CA0`), `0x653F53` ECX `0xA47C08` call `0x408A8A` (`0x428B70`), `0x653F69` place lookup, `0x653F7A` unit lookup `0x4022AC` (`0x41B3C0`), `lea ecx,[unit+0xE]` pushed, `ECX = place+0x3A`, `call 0x409368` (`0x60D5F0`: `p[0] <= q[0] <= p[3]`, `p[1] <= q[1] <= p[4]`, `p[2] <= q[2] <= p[5]`), byte result mapped to 1/0. Callers: `0x540A4E`, `0x545DB2` (RETREAT), `0x53E7AC`, `0x534DF8`, `0x5375B1` (`0x5370D0` l.117-118: `uVar3 != 0 && 0x653F30(place, T) != 0` gates the T approach), `0x53A508`, `0x541EC7`, `0x53C4B9`, dispatcher `0x64A8DA` (case 0xAA = id 170).

### Go spec (Q1)

- `internal/engine/ai_play.go:679` `PlaceReached` is a stub returning false. Make it the real test: `cu := rt.get(u); return cu != nil && rt.searchInPlace(place, cu)` (`ai_search.go:88` already is `0x456C70 + 0x60D5F0` with the inclusive 3-D box and `searchPlaceValid` covers `0x456CA0`). Consequences: the type-2 task 6 / archer DEFEND_PLACE T approach (`type2.go:137`, `archer.go:204`), RETREAT arrival (`civil.go:159`) and the generic `searchForUnit` `P` path (`search_unit.go:296`, used for filters other than E/S/T) start to work.
- The AI calls of `0x6547E0(place, 0)` and `0x6547A0(place)` need no Go code (no reader besides the getter). Optionally, for script parity, write `pView = 0` on the attack branch of task 6 and DEFEND_PLACE so a later `get_place_unit_view_angle` returns 0; the comments at `type2.go:151`, `archer.go:89`, `archer.go:193` can be upgraded from [S] "not modelled" to [C] "no gameplay reader".
- `builtins_m8b.go:1098` `get_place_unit_view_angle`: return `ftol(float64(pr.f32(pView)) / float64(float32(0.017453292)))` (divide in float64, truncate toward zero), not `ftol(radians)`.
- `builtins_units.go:1399` `set_place_unit_view_angle`: store `float32(float64(deg) * float64(float32(0.017453292)))` (the float32 constant, not the float64 literal `degToRad = 0.017453292`), so the round-trip loss above is reproduced bit for bit.

## Q2. 0x656410 = set_unit_dead(unit)

**ANSWER.** For a valid unit (`0x428B70 == 0`, else return 0) it does, in order:

1. Actor (`+0x2F5`) present: actor `+0xB8 = 0` (collision kind none). Then, only when `+0x102 != 0` (not the played hero): actor fade `+0x30 = -0.1` (0xBDCCCCCD), fade start `+0x38 = DAT_A500BA` (game clock), alpha `+0x34 = 0xFF` when `+0x114 != -1`, else the top byte of the colour dword at `(actor+0x90)+0x3C` (`0x5D5EB0`). If `+0x319` exists it gets the same three writes.
2. For each of the item ids `+0x1BD` and `+0x1BF` (item manager `0xA460A0`, valid `0x425D50 == 0`, model `item+0x86 != 0`) and `+0x102 != 0`: model `+0x38 = clock`, `+0x30 = -0.1`, `+0x34` as above (the carried weapon/shield models fade with the body).
3. `+0x31D` object: scalar-deleting destructor `0x416640(1)`, field = 0.
4. `+0x319` object: if its `+0x18` (scene node) is set, `0x5EFDB0` detaches it; destructor `0x420840(1)`; field = 0.
5. Actor present: `0x5AD000(0)`: actor `+0xFD = 0` (stencil shadow caster flag; the shadow pass `0x5F1CC0` only draws casters with `0x5AD030() != 0`, and `0x5AAB70` sets it to 1 at actor creation).
6. `0x4FE510(0)` on the unit (dis `0x6567BE push 0; mov ecx,[ebp-4]; call 0x406023` -> `0x4FE510`): current HP `+0x135 = 0` (clamped); with an extra life (`+0x120 != 0`) the setter consumes the life and refills HP to the maximum.
7. Return 1.

It is the fade and cleanup half of the death routine `0x7C6240` (l.505-590 do the same writes: `+0xB8 = 0`, `-0.1`, clock, alpha rule on `+0x114`, `+0x319`, items `+0x1BD/+0x1BF`, delete `+0x31D` and `+0x319`, `0x5AD000(0)`), plus the HP write, minus the death clip, the death hit-script event `0x501190(0x2A, 0, 1)`, the body impulse and the counters. Differences from death: here the actor shadow flag is cleared even for the played hero, and the item models keep their shadow flag.

State changed / gameplay meaning: the unit is dead (HP 0) without a death animation and fades out over 10 s, cannot collide or cast a shadow, and the per-frame pass `0x51E280` deletes it once `clock - actor+0x38 > 1000.0 / |actor+0x30|` = 10000 ms (gate `+0x102 != 0 && HP < 1 && +0x120 == 0 && +0x114 != -2`, i55 Q2). Dead units do not think: every type handler starts with `0x42D0E0` (HP < 1 && `+0x120 == 0` -> return 1), so the RETREAT task re-given by `0x545D50` never runs again. In RETREAT this is the "escaped off the map" exit: the unit walks to the place, and on entering the box (or immediately, if task parameter 3 is below 1) it vanishes.

Edge cases: a unit with an extra life (`+0x120 != 0`) is refilled by `0x4FE510` and stays alive, faded and without collision, and keeps thinking; its RETREAT now has p3 = 0, so the next think calls `0x656410` again and consumes another life, until the lives are gone [S: derived from the read code, not run]. The played hero (`+0x102 == 0`) gets HP 0 and collision/shadow off but no fade.

**CONFIDENCE.** [C] for the body and the RETREAT path; [S] for the extra-life loop.

**EVIDENCE.** Full disassembly `0x656410..0x6567D3`; thunks `0x406023 -> 0x4FE510`, `0x40722F -> 0x5AD000`, `0x409BFB -> 0x416640`, `0x402ACC -> 0x420840`, `0x405272 -> 0x5EFDB0`, `0x4075B8 -> 0x5D5EB0`. Callers: `0x545DC3`, `0x545E0E` (both RETREAT branches) and the dispatcher `0x64B636` (case 0x79 = id 121 `set_unit_dead`, `internal/format/script/builtins_table.go:146`). Death routine `0x7C6240` l.505-590. Think gate: `0x531F90` l.18 `0x42D0E0()` (`HP +0x135 < 1 && +0x120 == 0`), FACTS line 295. Deletion: `0x51E280` l.54-73, constant `0x9D0338` = double 1000.0 (i31#1.4).

**Conflicts.** FACTS line 299 ("clear task (0x656410)"), line 336, and i50#1 / FACTS line 1046 ("the unit stands still in task 11 [S for the net effect]") are wrong about the effect: the unit dies and is removed after 10 s. The order of calls quoted by i50 (0x656410, 0x657610, 0x652370, 0x6619D0) is right.

### Go spec (Q2)

- `internal/ai/civil.go:151-163` `retreat`: on `PlaceReached(p1, u) || p3 < 1` call a new `World.SetUnitDead(u)` first, then `StopUnit`, `EndTask`, `GiveTask(u, TaskRetreat, 99, 0, 0, 0, 0)` (keep the order). Fix the comment ("actor fade and particle cleanup" -> set_unit_dead; the unit dies and is deleted 10 s later; it does not stand in task 11).
- `World.SetUnitDead(u)` (engine, `ai_play.go`) and the script built-in `set_unit_dead` (`builtins_units.go:791`, today HP only) should share one engine routine: HP = 0 through the existing life-consuming setter (`setHP`); if the unit is still at HP 0 (no extra life): mark it dead for the corpse path with `diedAt = clock` (`combat_kill.go` `corpseAlpha` / `reapCorpses` already implement the -0.1 fade and the 10000 ms removal), without the death clip, kill XP, counters, death drop or death script event; switch off its collision and its shadow; fade the weapon/shield item models with it. If the unit has a target-less extra life, keep it alive but apply the fade start, collision off and shadow off anyway (original writes them before the HP setter). Not for the played hero: no fade (hero is `corpseProtected` already), but collision and shadow off and HP 0.
- Each call restarts the fade (`diedAt = clock`); since dead units do not think, this only matters for repeated script calls.

## Q3. 0x664C60 segment helper

**ANSWER.** Pure 2-D segment-intersection setup (the z arguments 3, 6, 9, 12 are ignored). With segment 1 A -> B (args 1-2, 4-5) and segment 2 C -> D (args 7-8, 10-11) and `cross(u, v) = u.x*v.y - u.y*v.x`:

- `*den = cross(D - C, B - A)`
- `*nA = cross(D - C, C - A)` (t on A->B = nA / den)
- `*nB = cross(B - A, C - A)` (s on C->D = nB / den)
- if `den < 0.0` all three are negated; returns `den != 0.0` (0.0 = `0x9CF5C4`).

The callers do the range test in the scaled form: the gate ray test `0x444A20` accepts `ret && 0 <= nA <= den && 0 <= nB <= den` (inclusive at both ends) for each of the four rectangle edges `(+-T+0x24/2, +-T+0x26/2)` (integer halves), and returns the hit in the low byte (high byte `nB < den`). The wall slide `0x6A9570` (l.173-177) keeps the crossing with the largest t among accepted edges (i34). All arithmetic is float32.

**CONFIDENCE.** [C]

**EVIDENCE.** `dq.py f 0x664C60` (whole body above); callers `0x6A98E9` (`0x6A9570`), `0x672500` x4, `0x444A20` x4, `0x6739C0`; `0x444A20` l.31-60.

### Go spec (Q3)

`internal/gameplay/structure/reach.go:127` `segCross` computes the same t and u by division (float64) with `d == 0 -> false` and inclusive [0, 1] bounds: equivalent to the original except float32 rounding at exact edge touches; change only the `[S: the helper 0x664C60 is not opened]` tag to `[C i59 Q3]`. `internal/world/navedge.go:11` is consistent.

## Go change list

1. `ai_play.go:679` `PlaceReached` -> `searchInPlace` (inclusive 3-D box of place `+0x3A`, valid place and unit). [C]
2. `civil.go` `retreat`: call `SetUnitDead(u)` before stop / end / re-give; new `World.SetUnitDead`; fix the comment. [C]
3. `builtins_units.go:791` `set_unit_dead`: add the corpse fade start, collision off, shadow off, item model fade (shared with item 2). [C]
4. `builtins_m8b.go:1098` `get_place_unit_view_angle`: return truncated degrees (`/ float32(0.017453292)`), not radians. [C]
5. `builtins_units.go:1399` `set_place_unit_view_angle`: multiply by `float64(float32(0.017453292))`. [C]
6. Comments only: `type2.go:17,151`, `archer.go:89,183,193` (0x6547A0 / 0x6547E0 have no gameplay reader, [C]); `reach.go:126` tag.
