# i65 - call sites for unwired Go rules

Tags: [C] read from code or raw bytes with constants resolved; [S] strongly supported; [H] inferred.
Tools: `dq.py` text dump, `dis.sh`, and a read-only byte scan of `joan.exe` for rel32 calls and absolute pointers. The scan is the evidence for "unreferenced" claims, because the dump xrefs miss calls that go through thunks. Shipped data was parsed read-only (`*EX.res`, `help.res`, `unit/recruit.res`, `STD.SET`, `map/**/*.pla`, scripts).

## Summary

| # | Go function | Status |
|---|---|---|
| 1 | [C] `ai.PathStatus.KeepShare` / `PlanStatus` | settled; **two** share rules, not one |
| 2 | [C] speech weights `0x4D1BE0` | settled; reachable only for dialogue entries flagged `M`, and none ship |
| 3 | [C] `animation.ColourByte` | settled; the per-material colour/alpha track of the skinned-model pose `0x5B5E40` |
| 4 | [C] `text.ParseHelp` | settled; loaded at startup, but the tooltip draw `0x488F00` is dead code |
| 5 | [C] `structure.PostLoad` | settled; per gate, inside the section 10 reader, right after the gate tail |
| 6 | [C] `world.MoveRadius` | settled; unit kind `+0x118` → body type in the unit show `0x442820` |
| 7 | [C] `physics.SecondLegRadius` / `SetRiderHeading` | settled |
| 8 | [C] `BlendForAction` / `IdleStartOffsetMs` | settled; the clip starter `0x4FF9F0`, and the blend time is `BLEND_TIME` |
| 9 | [C] i64 open points | C4 layer meaning settled; B1 caller settled; the script formatter is the UI formatter; RECRUIT `+0x93` meaning settled [S] |
| 10 | [C] workshop workers `+0xF0` | settled; nothing writes it, and every shipped workshop row has N = 0 |

Surprises:
- [C] The path-share flag has two keep rules. FOLLOW_FORMATION and FOLLOW_UNIT keep it on results 0 or 3. Orders 7/8, 9, 12, 13 and 14 keep it only on result 3, and only while the issuer still runs order 15.
- [C] The HELP.RES tooltip box is never drawn. The draw function `0x488F00` is reached only through thunk `0x405C72`, and no call or pointer to that thunk exists.
- [C] Speech lip-sync needs a dialogue entry whose header flag is `M`. All 1158 shipped headers are `[nnnnN]`. **Correction to i8 Q3:** dialog `+0x336` is the speech-script flag, not "voiced". Shipped dialog timing is therefore always the typewriter path.
- [C] Every shipped workshop recruit row has N = 0, so the worker gate never refuses. Go `Workers = 0` already matches.
- [C] The script `format_string` calls the same formatter `0x5A31E0` as the UI, so it supports the same codes.
- [C] Carts become body type 6 (radius / 3) once their driver leaves (`0x51A8A0`).

---

## 1. Path share (`0x505DD0` callers)

**ANSWER.**
- [C] The order record fields are:
  - `+0x32` is the team-copy flag. It is copied from the order record `+0x15` and set when 0x661340 propagated the order to a team member (FACTS 309).
  - `+0x36` is the issuer recno.
- [C] Each executor passes `shareFlag = (+0x32 != 0)` and `guide = +0x36` to `0x505DD0(x, y, z, budget, shareFlag, guide)`. It updates `+0x32` from the result in one of two ways:

| Executor | Order | After the call |
|---|---|---|
| `0x4BE770` FOLLOW_FORMATION | 15 | `r != 3 && r != 0` → `+0x32 = 0` (KeepShare) |
| `0x4BED40` FOLLOW_UNIT | 16 | same as 15 |
| `0x4BFA10` | 7 / 8 | `r == 3`: clear when the issuer is invalid, dead (`0x42D0E0`), or has a queue (`+0x2A1 != 0`) whose current order (`queue+0x1D`) is not 15. `r != 3`: clear |
| `0x4BFD70` MOVE_ON_TRACK | 9 | same as 7/8 |
| `0x4BD420` APPROACH_ENEMY | 12 | same as 7/8 |
| `0x4BDBC0` | 13 | same as 7/8 |
| `0x4BDF90` APPROACH_PLACE | 14 | same as 7/8 |
| `0x43A580` (scheme-2 move), `0x4F7BF0` (detour) | n/a | `0x505DD0(.., 100, 0, 0)`: no share |

- [C] Before the call, `0x4BE770` already clears `+0x32` in these cases:
  - the issuer is invalid;
  - the issuer is dead (`0x42D0E0`);
  - the issuer has no queue, or `0x4BB8D0(order id) == 0`;
  - the planar distance from issuer to unit is >= `LD_FM_DT` (`0xA3CC74`).
- [C] Budget argument:
  - orders 15 and 16: 500, or 1000 when the squared distance is >= 2250000.0 (`0x9D565C`);
  - order 13: 500, or 1000 when `unit+0x104 > 2` and the squared distance to the goal is >= 2250000.0.
- [C] `0x505DD0` forwards its `param_5` (the budget) to `0x66CB40` argument 10, which goes to `0x66CE30` as its 12th argument.
- [S] That argument is the search's iteration cap. The name comes from the Go port of `0x66CE30` (`world.SearchOptions.MaxIterations`); the `0x66CE30` decompile does not show its stack arguments.

**EVIDENCE.** [C] `0x4BE770` l.100-147, `0x4BED40` l.90-94, `0x4BDBC0` l.77-98, `0x4BD420` l.150-170, `0x4BDF90` l.178-199, `0x4BFA10` l.65-86, `0x4BFD70` l.83-104. Share mode semantics are in i23 §1. `0x505DD0` l.116-120 passes `param_5` to `0x66CB40`. `0x66CB40` passes its `param_11` (the caller's 10th argument) on to `0x66CE30`.

**Go spec.**
- [C] `walkTo` must take `share bool, guide int` from `ai.Order.Team` / `Order.Issuer` and return a `PathStatus`.
- [C] Add a second predicate: `func (s PathStatus) KeepShareStrict(issuerOK bool) bool { return s == PathFollowing && issuerOK }`, where `issuerOK` = issuer valid, alive, and its current order is 15 or it has no queue.
  - Use `KeepShare` for orders 15 and 16.
  - Use `KeepShareStrict` for orders 7, 8, 9, 12, 13 and 14.
- [C] When the flag clears, set `Order.Team = false` for the rest of that order.
- [S] The Go move request has no share mode. It never returns `PathFollowing`, so wiring `KeepShare` alone would only clear the flag after every successful plan. Port the share branch of `0x505DD0` first:
  - copy the guide's path when the guide is within 320 (102400.0 squared, `0x9D7510`);
  - return 3 when the guide is standing.
- [S] The budget (100 / 500 / 1000) is `SearchOptions.MaxIterations` for that request. Go currently uses it as a replan interval in ms (`ai_exec_t3.go` `walkTo` `budgetMs`). That is probably a different meaning; confirm with a `dis.sh` read of `0x66CE30`'s loop bound before changing it.

## 2. Speech morph `0x4D1BE0`

**ANSWER.**
- [C] Dialogue resource loader `0x6381A0` (`dlgres.cpp`): for each `[nnnnX]` header, if the flag character (header index 5) is `M` or `m`, a **second** `~`-terminated block follows the text. That block is the speech script. The entry is 16 bytes:

| Offset | Field |
|---|---|
| +0 | id |
| +2 | has-speech byte |
| +4 | text pointer |
| +8 | speech pointer |
| +0xC | text length |
| +0xE | speech length |

- [C] `add_dialog` (script 0x13C, `0x65FD70`) looks the entry up (`0x6380B0`). If entry `+2 != 0` it passes the speech pointer and length to the dialog constructor `0x63CDC0`.
- [C] `0x63CDC0` builds the 0x357-byte dialog record on its stack (`local_36c..local_15`, 0x357 bytes, the same size as the `0x639AF0` memset). Ghidra's local names are frame offsets, so with base `local_36c`: `local_4a` = +0x322, `local_46` = +0x326, `local_36` = +0x336, `local_2c` = +0x340, `local_29` = +0x343, `local_21` = +0x34B:

| Offset | Field |
|---|---|
| +0x322 | speech text |
| +0x326 | length |
| +0x336 | speech-flag byte = (pointer != 0) |
| +0x340 | voice SOUND id |
| +0x343 | speaker unit recno |
| +0x34B | (param_4) |

- [C] Per frame: world update `0x4E5FC0` → `0x63C650` (every live dialog) → `0x63B5E0`. Only when the panel is opaque (`DAT_A5D38B == 255.0f`, `DAT_A5D38F == 2`) and `+0x336 == 1`:
  - first time:
    - create the speech object (`0x4D15B0`, 0x138 bytes);
    - parse the CSV (`0x4D1770`);
    - bind the morph to the speaker's animation object `unit+0x2F5` (`0x4D1AF0`);
  - every frame while the dialog is not done (`+0x334 == 0`):
    - if the speech state (`+0x130`) is not 2 or 3, call `0x4D1B20` (forces 2 unless 4);
    - then call `0x4D1BE0`.
- [C] `0x63C1C0` (dialog advance / skip, from `0x52F930`) creates the same objects and calls `0x4D2930` for speech dialogs, and sets the typewriter progress for the others.
- [C] Shipped data has no `M` entry: 1158 `*EX.res` headers, all `[nnnnN]`. `0x4D1620`, the "Error loading Speech Script" file loader, has no caller. `0x4D1BE0` is unreachable with shipped data, which confirms i49.

**Correction.** [C] i8 Q3 names `+0x336 == 1` "voiced". It is the speech-script flag. Voice playback is `+0x340` (i7). Shipped dialogs always use the unvoiced typewriter completion (`+0x330` progress). Voice and typewriter run together.

**Go spec.**
- [C] Leave `SpeechWeights` unwired for shipped data. If wired:
  - `ParseDialogue` must read the second block for an `M` flag;
  - the dialog object owns a speech player bound to the speaker's morph;
  - the speaker's morph is ticked from the dialog tick while the panel is fully shown.
- [C] Dialog completion for `+0x336 == 1` is speech object (`+0x347`) state `+0x130 == 4` (i8 `0x4D1BB0`), not the voice.

## 3. `ColourByte` (`0x5B5E40` material tracks)

**ANSWER.**
- [C] `0x5B5E40(animdef, model, clip, sub, t, loop, ...)` is the skinned pose evaluator. Clip time:
  - not looping: `clip.start + t` clamped to [start, end];
  - looping: `fmod(t, end - start) + start`.
- [C] After the bones, if the animdef has a colour table `+0x153` or an alpha table `+0x157`, then for every material `i < animdef+0x14F` (material record = `model+0x6C + i*0x54`):
  1. Start from white opaque: `0x42A260(255, 255, 255, 255)`.
  2. Colour track (8-byte table entry, both words non-null): interpolate (`0x5B8B40` / `0x5B8960`, single key = constant), then `R, G, B = ColourByte(v)`.
  3. Alpha track: `0x5B91C0` bracket, then `0x5B9020` lerp, then `A = ColourByte(a)`. Then:
     - set `mat+0x40 = 2`;
     - set `mat+0x20 = (mat+0x20 & 0xFFFFF0FF) | 0x100`;
     - map `mat+0x38`: 0→1, 5→6, 8→9.
  4. Write the ARGB to `mat+0x1C`. This rewrites every material each evaluated frame, including materials without a track, which become white.
- [C] Callers: `0x5AD060` (two calls; reached from `0x5AB6A0`, `0x5AB6E0`, `0x687500`, `0x6883D0`, `0x687A60`, `0x6C2DD0`), `0x5AD830` (from `0x5F1CC0`) and `0x5B1180` (from `0x5F07F0`). The block is skipped when the sub-index argument `param_4 != 0`.
- [S] All three callers are the per-frame model animate / draw paths.
- [S] The track time is the same evaluated clip time as the bones. The x87 arguments of the interpolation helpers are hidden in the dump.

**Go spec.**
- [S] In the per-frame skinned-model update, after `Pose(t)`: if `len(lib.Materials) > 0`, for each material compute RGB and A from `Library.Materials[i]` at the clip time with clamped lerp. Use `ColourByte` for each channel and white (255) where a track is missing.
- [C] An alpha track switches that material to alpha blending.
- [S] Only models whose AM2 has material tracks are affected. The Go library comment names `watersplash` and `Joan_AAAA`.

## 4. `ParseHelp` (`Resource\HELP.RES`)

**ANSWER.**
- [C] The resource/font init `0x4D6FE0` calls `0x488400("HELP.RES")` with ECX = help object `0xA5D190` (`dis 0x4D767B`).
- [C] The loader `0x488590` makes 0x70-byte records in a 0x8340-byte buffer (max 300):

| Offset | Field |
|---|---|
| +0 | code (first line cut to 8 characters) |
| +0x2D | title (0x3C) |
| +0x6A | text pointer |
| +0x6E | text length |

- [C] A record whose first line starts with a digit is a rect record instead: 18 i16 at `+9..+0x2B` (`+0x21..+0x2B` = rect and offsets), with a separate index range (`+0x14E..+0x150` vs `+0x14A..+0x14C` for code records). Shipped `help.res` has 15 `~` records, all keyed by code (e.g. `CompCol`).
- [C] Widgets register hover through `0x489920` (code from widget `+0x104`) or `0x489B30` (inline title/text, widget `+0x10D` / `+0x15E`). These are called from the button updates `0x6218C0`, `0x622730` and `0x6255D0` when widget `+0x8E` is 1 or 2. They store the code at help `+0x11B` and the rect at `+0x124..+0x132`.
- [C] The tooltip gate `0x488C00` needs CONFIG `+0x37` (`DAT_A57FEF`) != 0. It reports visible (state `+0x15E = 1`) once the hover target and cursor have been unchanged for 200 ms. With `+0x37 == 2` it moves to state 2 at 800 ms; the 800 ms is not a show delay.
- [C] The draw `0x488F00` (only caller of `0x488C00` and of the record search) has no caller. Its thunk `0x405C72` is referenced by no rel32 call or absolute pointer in the image (byte scan). **HELP.RES tooltips are never shown.**
- [C] The visible "help" screens are different: `help_box` `0x6B9420` with `DES\*_help.txt` (siege, workshop; FACTS 669).

**Go spec.** [C] No consumer to wire. Keep `ParseHelp` as a loader only, or delete it. Do not show HELP.RES tooltips. If ported for completeness:
- the code is cut to 8 characters and the title to 60;
- digit-first records are rect-keyed;
- the gate is CONFIG `+0x37`: visible after 200 ms, state 2 at 800 ms when `+0x37 == 2`.

## 5. `structure.PostLoad` (`0x481540`)

**ANSWER.**
- [C] The gate vtable starts at `0x9D388C`:
  - `+0x70` writer `0x481470`;
  - `+0x74` reader `0x4814D0`;
  - `+0x78` fix-up `0x481540` (through thunk `0x407A5E`; pointer at `0x9D3904`).
- [C] The reader reads the base record (`0x481CD0`, which calls the base fix-up `0x481ED0`), then the 0x19-byte tail at `+0xC2`, then calls `vtbl+0x78` **immediately, on the same object**. Every class reader in `0x4813E0..0x481AD0` has the same shape (the wall's fix-up is `0x481B40`, pointer `0x9D3D00`).
- [C] Order: save loader `0x4735C0` section 10 (`0x4820D0`, per item `vtbl+0x74`). This is after sections 1-9 (facilities in 9 [C FACTS]; units in 5/6 [S]) and before sections 11-20.
- [C] `0x481540` only does: `+0xD7 = +0xD3 = 0` (blocker cache count / pointer), state `+0xD1`: 2 (closing) → 0, 3 (opening) → 1. State 4 (close pending) is kept.
- [H] Go `PostLoad` also sets the clip name, the blockers and the wall ghost. The gate fix-up has none of these: clips and blockers are rebuilt later by the show / tick path, and the ghost fields belong to the wall fix-up `0x481B40`.

**Go spec.**
- [C] Call `PostLoad` per gate right after its section 10 tail is applied, before sections 11+ and before the first tick.
- [C] Go has no section-10 structure restore yet (`engine/destructible.go`: "structure save tails (section 10) are not written"). Wire it together with that restore.

## 6. `world.MoveRadius`: body type per unit

**ANSWER.**
- [C] Body creation `0x6ADBF0(model, mass 60.0, type = unit+0x102, ...)` gives every unit body type 0 (main character) or 1 (others). The callers are `0x50CC70`, `0x4F0B50`, `0x52DAA0`, `0x5102A0`, `0x501190` (dis `0x5030DD`) and `0x442820`.
- [C] The unit show `0x442820` (callers `0x4FEE60`, `0x4329E0`, `0x655870`, `0x658730`) then overwrites body `+4` from the unit kind `type+0x118` (unit.res Special):

| Special (`+0x118`) | Body type | Wall radius |
|---|---|---|
| NORMAL 0, MAIN 1, SPECIAL 14 | unchanged (0 or 1) | 0 |
| HORSE 2 | 6 | max(ex, ey) / 3 |
| ELEPHANT 3 | 8 | 0 |
| CANNON 4 | 9 | max(ex, ey) |
| FAUCONNEAU 5 | 0xA | max |
| CROSSBOW 6 | 0xB | max |
| ANIMAL 7 | 0xC | 0 |
| SEIGE_TOWER 8 | 0xD | 0 |
| BOMBARD 9 | 0xE | max |
| TREBUCHET 10 | 0xF | max |
| BATTERING_RAM 11 | 0x10 | 0 |
| AUTOBOW 12 | 0x11 | max |
| CART 13 | 0x13 | 0 |

- [C] Re-registrations through `0x6AF370` change the type:
  - horse `0x482930`: rider attached → 7 (still / 3), rider removed → 6;
  - cart `0x51A8A0` (set_unit_ride_cart): driver removed → **6** (radius / 3);
  - main-character switch `0x42F9C0` / `0x43F940`: 0 / 1.
- [C] Other re-registrations keep the current `+4`.
- [C] Extents `body+0x27E / +0x282 / +0x286` are written by `0x6B08E0` from `0x6ADBF0`'s shape, using model `+0xB8` (set from type `+0x1C3`):
  - 1 sphere: `(r, r, r)`, r = `+0xC8`;
  - 2 box: per axis `max(|min|, |max|)` of `+0xCC..+0xE0`;
  - 3 cylinder: `(r, r, h/2)`, r = `+0xF0`, h = `+0xF4`.
- [C] The extents are not scaled.
- [C] Formula (`0x6A45A0` l.462-486): `max(+0x27E, +0x282) / 1.0`, or `/ 3.0` (`0x9CF798`) for types 6 / 7.

**Go spec.**
- [C] `bodyType(u)`: start from the Special mapping above; else 0 for the main character and 1 for the rest. A ridden horse is 7, a horse that lost its rider is 6, a cart that lost its driver is 6.
- [C] `ex, ey` from the unit.res collision shape (Cylinder r → r, r; Box3d → per axis max |min|, |max|).
- [C] `Cylinder.WallRadius = MoveRadius(bodyType, ex, ey)`.

## 7. `SecondLegRadius` and `SetRiderHeading`

**SecondLegRadius: ANSWER.**
- [C] `0x4F7BF0` has one caller, the blocked-move countdown in `0x52DAA0` (FACTS 157).
- [C] In phases 0/1, when:
  - the side-step target passes the sector test `0x523E50`,
  - `0x505DD0(target, 100, 0, 0) != 0`,
  - and the path has nodes (`0x66E8A0`),

  it takes the last node (`0x66E940`), builds the second-leg goal, and calls `0x66CB40(node - meshOffset, goal - meshOffset, list, radius, startPoly 0, maxIter 100, 0, 0, factor)`:
  - radius `BODY_R` (`DAT_A3CC9C`), factor -1.0;
  - or, for class 8 (`type+2 == 8`) with kind `+0x118 != 0xB`: radius `3 * extent`, factor 0.5.
- [C] The resulting nodes are appended (`0x66FA00`, `0x66E8D0` / `0x66E870`).
- [C] `factor` is argument 4 of the smoothing pass `0x66ECE0`, which scales it by 2.5 (`0x9DBE94`).
- [C] The radius is subject to the `0x66CE30` rule `radius < 200 → 0`, so `BODY_R` (32) searches with radius 0. Only engines with `3 * extent >= 200` search with a radius.

**SecondLegRadius: Go spec.** [C] In `engine/path_block.go` `detour`:
- replace `world.DefaultSearch` with `SearchOptions{Radius: r, MaxIterations: 100, Lane: -1}`, where `r, f := physics.SecondLegRadius(BODY_R, class == 8 && kind != 0xB, extent(type))`;
- pass `f` to the smoothing step in place of `2 * CylinderRadius` ([H] the exact smoothing mapping, see `0x66ECE0`).

**SetRiderHeading: ANSWER.**
- [S] `0x4FF870(unit, rad)` is the body-heading setter used for every unit (19 callers; the horse tick `0x5174E0` also reverts the rider through it). Direct `+0x1A` stores outside it were not audited. Its body:
  - no body: store `+0x1A`;
  - mounted (`0x430190`), mount valid with a body, rider action not 0x4F..0x52: rotate the mount body first (`0x6AF190`); a refusal returns 0;
  - then rotate its own body; on success store `+0x1A`.
- [C] 19 callers, including:
  - the per-tick turner `0x4F2190` (4 calls; every unit tick after `0x7C7AB0`);
  - FPS mouse look `0x431790`;
  - range look `0x42BCD0`;
  - clip-end machine `0x7C7AB0` (5 calls: mount / dismount);
  - mount start `0x4FC220`;
  - horse tick `0x5174E0`;
  - cart `0x51A250`;
  - spawn `0x558A60`, garrison `0x467590`, workshop `0x46A040`;
  - ladder `0x4AC910`;
  - `set_unit_dir` `0x655590`;
  - hit receive `0x75D540`;
  - RECRUIT order `0x4C09A0`.

**SetRiderHeading: Go spec.** [C] Every Go write of a unit's body heading (turner, controller, script, spawn) goes through one setter that calls `SetRiderHeading` when the unit is mounted. The rider's heading changes only when it returns true. The per-tick `FollowRider` stays in the horse tick.

## 8. `BlendForAction` / `IdleStartOffsetMs`

**ANSWER.**
- [C] Clip starter `0x4FF9F0(unit, row, clock, blend = -1)`. It runs when the row changes or the current action is a hit / knock action, or when the clip remainder is 0.
- [C] Callers:
  - `0x7C7AB0` (16 calls: the pending-clip flag `+0x356`, processed at the start of each unit tick);
  - `0x4FC220` (mount);
  - `0x4FEA80` (stability 0);
  - `0x50C8A0`, `0x511060`, `0x52B970` (model create / swap);
  - `0x42D980`;
  - `0x4797A0` (debug).
- [C] Steps:
  1. `+0x21F = clock`.
  2. For actions 1/4/7: `r = rand(5) * 200` (**the draw happens even for the main character**, then r = 0 for the main character `DAT_A5B9E8`); `+0x21F += r`.
  3. Play `0x5ABE30(set, clip = row+0x4D, start = clock + r, loop, blend, blendDur = (float)row+0x20)`.
- [C] An explicit `blend != -1` from a caller overrides the default.
- [C] `row+0x20` is `BLEND_TIME`: the row loader `0x414A30` stores `atoi(record+1+0x4E, 4)`, and the STD.SET action DBF layout puts BLEND_TIME at record byte 0x4F.
- [C] Weapon models in slots `+0x1BD` / `+0x1BF` get their own `0x5ABE30` with the same start.

**Go spec.**
- [C] At `engine/ai_play.go:908` / `943` (and the hero path). Go needs two additions first [C]: a start-offset field in `animation.PlayOptions`, and the per-unit previous action (`+0x219`). Then:
  - `start = clock + IdleStartOffsetMs(rng(5), isMain)`, calling the RNG before the main-character test;
  - `BlendMs = BlendForAction(id, prevAction) ? row.BlendTime : 0`.
- [C] Go currently always blends `BLEND_TIME` and starts at the clock.
- [H] With a start in the future, the original's elapsed time is unsigned. The exact phase of a looped idle is not settled.

**Side finding.** [C] Row `+0` is POSITION (record +0x20 → `0x4157C0`), not ANIM_CODE, and row `+4` is MOVEMENT. `engine/critical_armer.go` [S] says "+0 ANIM_CODE". ANIM_CODE (record +0..0x1F) is not stored in the row.

## 9. i64 open points

**C4 / `0x6AB4E0` (walk-mesh box query and layers).**
- [C] `0x6AB4E0(footprints world+0x58E, count +0xB0A, box6, matrix, layer, &cursorRec, &cursorPoly, 1, allVerts)` is a cursor iterator. It yields the next polygon of footprint records whose box overlaps.
- [C] Polygon test: `allVerts == 0` (PATH) means **any** vertex inside the box; `allVerts == 1` (wall) means **all** vertices inside.
- [C] Vertex z is the terrain height `0x664180` for flag-0 polygons, else the vertex z.
- [C] A non-identity matrix takes an oriented-box branch.
- [C] `0x6AAC10(layer)`:
  - layer 0 → footprint id B (`<stage>m.PFD`), falling back to A;
  - layer 1 → id A, falling back to B.
- [C] `0x6AFB10` with layer -1 runs both passes. Pass 0 checks bodies with `0x6B1DD0 == 0` (main character, or a horse ridden by it); pass 1 checks the others.
- [S] So the two layers are a "player mesh" and an "AI mesh" (naming inferred from which bodies each pass tests). A wall's `type+0x1E7` = 1 / 2 / 0 blocks the AI mesh, the player mesh, or both.
- [C] No `m.PFD` ships (i55), so both layers are the same mesh in shipped data. This settles i64's open "layer meaning".

**B1 `0x43DAB0` caller.**
- [C] One caller: the mounted controller step `0x43C5C0`, called per frame by the K (`0x4343E0`), J (`0x432D30`) and FPS (`0x430480`, two branches by `DAT_A5802C`) controllers in their mounted branch.
- [C] Order inside `0x43C5C0`: key gates 0x13 / 0x14 / 0x11 → `0x436190` (unless scheme 3 with lock) → if `0x43C920` == 0: `0x43CA90`, then `0x43DAB0(angle, ...)`, then `0x43D7A0`.
- [C] `ctl+0xC9` is written:
  - at mount by `0x43C480`: hero `+0x1A` in degrees, or 0 without a hero;
  - by `0x43D7A0` after it issues a ride action (= hero `+0x1E`, `0x50AC00`).

**Script `format_string`.**
- [C] Built-in 0x16B (in `0x649920`) resolves the first argument through the dialogue table when it starts with `[` (the `0x6380B0` path). It then calls `0x65E060(fmt, va...)` → the same `0x5A31E0` the UI uses, with 2..7 arguments (`case 2..7`).
- [C] Each argument is pushed as its 4-byte node value: int, float bits, or string pointer.
- [C] The script side therefore supports every UI code: `%%`, `%N[,S]d`, `z`, `r`, `f`, `s`, `j{}`, `p{}`, `q{}`, `?{}`.
- [S] `%Nf` reads 8 bytes (`0x5A31E0` l.243) from a 4-byte argument, which gives garbage.
- [C] Shipped scripts use only `%1d`, `%1s` and `%2s` (34 calls).
- **Go spec.** [C] `format_string` should call `ui.Format(f, args...)`, passing `Value` ints as int and strings as string. Today it substitutes only `%N` as text and ignores style and selector codes.

**RECRUIT `+0x93`.**
- [C] Formula: `trunc(owner+0x52 - owner+0x56 * 0.95)` (dis `0x468612..0x468642`). Owner = `+0x6D`, the place record. The place fields:
  - `+0x56` = Population from the recruit list (`0x469380`, set by `barrack_set_recruit_list`);
  - `+0x52` = current pool (`0x469330`).
- [C] The place tick `0x4C3330` (from `0x4C55D0`) adds 1 to the pool every 60000 game ms up to the max.
- [C] The barrack confirm `0x6BDC00` subtracts the bought count.
- [C] The script `0x654C80` (capture) refills the pool to the max.
- [C] The barrack screen `0x6BDA00` computes the same value clamped to 0..20 as its slot count `+0x72`.
- [S] Meaning: "recruits available now" = pool above 95% of Population.
- [S] No reader of facility `+0x93` was found besides the save writer.
- **Go spec.** [C] Section 9 `+0x93 = trunc(pool - pop*0.95)` each facility tick. The barrack UI cap is `clamp(value, 0, 20)`.

## 10. Workshop worker count `+0xF0`

**ANSWER.**
- [C] The only writers are:
  - the ctor memset (0);
  - the save reader (raw record);
  - `0x46A8A0` / `0x46A980`. Their thunks `0x401E38` / `0x401104` have no rel32 call and no pointer anywhere in the image (byte scan). They are dead.
- [C] So `+0xF0` is always 0 in the original.
- [C] The enqueue `0x46AB40` refuses when `+0xF0 < +0xB4[i]`.
- [C] Every shipped workshop recruit list has N = 0 on every row: DEFAULT/IRON/WOOD_WORKSHOP and every `S*_workshop` / `_iron_workshop` / `_wood_workshop` list, rows `CANNON|FAUCONNEAU|TREBUCHET|BATTERRAM : 2 : 0`. [S] The `.pla` `RECRUIT_LIST` codes of the 13 workshop places match those lists by prefix (the grep cut the codes, e.g. `S5L3_i`, `s7l4_wood_wo`); every workshop list in recruit.res has N = 0 either way [C].
- [C] Barrack lists carry N = 50, but barracks do not use the worker gate.

**Go spec.** [C] Nothing to wire. `Workers = 0` is 1:1, and no shipped row is blocked. Keep the gate.

---

## FACTS lines (to be merged by the FACTS owner)

- i65: path share: 0x4BE770 (15) / 0x4BED40 (16) clear order +0x32 unless 0x505DD0 returns 0 or 3; 0x4BFA10 (7/8), 0x4BFD70 (9), 0x4BD420 (12), 0x4BDBC0 (13), 0x4BDF90 (14) keep it only when r == 3 and issuer +0x36 valid, alive (0x42D0E0) and its current order (+0x2A1 -> +0x1D) is 15 (or no queue); 0x505DD0 param_5 (100/500/1000) is the planner iteration cap [S] | 0x4BE770,0x4BDBC0,0x505DD0 | C | i65#1
- i65: dialogue entries with header flag 'M' (0x6381A0) carry a second '~' block = speech script; add_dialog 0x65FD70 -> 0x63CDC0 stores it at dialog +0x322/+0x326, +0x336 = speech flag (not "voiced", corrects i8 Q3), +0x340 voice, +0x343 speaker; 0x63C650 -> 0x63B5E0 runs 0x4D1BE0 per frame when the panel is opaque; all 1158 shipped headers are N, so unreachable | 0x6381A0,0x63CDC0,0x63B5E0 | C | i65#2
- i65: 0x5B5E40 writes every material ARGB (mat = model+0x6C + i*0x54, +0x1C) per evaluated frame when animdef +0x153/+0x157 exist: white base, colour/alpha lerp -> (int)(v*255); alpha sets mat+0x40 = 2, +0x20 |= 0x100, +0x38 0->1/5->6/8->9 | 0x5B5E40 | C | i65#3
- i65: HELP.RES (0x4D6FE0 -> 0x488400, object 0xA5D190, 0x70-byte records, code 8 chars, title 0x3C, digit-first rect records) is loaded and widgets register hover via 0x489920/0x489B30, but the tooltip draw 0x488F00 (thunk 0x405C72) has no caller: tooltips never show | 0x488F00,0x488590 | C | i65#4
- i65: gate vtable 0x9D388C: +0x70 save 0x481470, +0x74 load 0x4814D0, +0x78 fix-up 0x481540 called by the reader right after the 0x19-byte tail (section 10, 0x4820D0); state 4 kept | 0x4814D0,0x481540 | C | i65#5
- i65: unit show 0x442820 sets body type from type +0x118: 2->6, 3->8, 4->9, 5->0xA, 6->0xB, 7->0xC, 8->0xD, 9->0xE, 10->0xF, 11->0x10, 12->0x11, 13->0x13 (else +0x102 0/1); horse 0x482930 rider 7 / none 6; cart 0x51A8A0 driver removed -> 6; extents 0x6B08E0 from model +0xB8 shape unscaled | 0x442820,0x482930,0x51A8A0,0x6B08E0 | C | i65#6
- i65: 0x66CB40 args (start, goal, list, radius, startPoly, maxIter [S], -, -, smoothFactor -> 0x66ECE0 x2.5); detour second leg maxIter 100, radius BODY_R (factor -1) or 3*extent for class 8 non-ram (0.5) | 0x4F7BF0,0x66CB40 | C | i65#7
- i65: 0x4FF870 is the shared body-heading setter (19 callers incl. turner 0x4F2190, 0x431790, 0x7C7AB0, 0x655590, spawns; direct +0x1A stores not audited) | 0x4FF870 | S | i65#7
- i65: action row (0x414A30, 0x99 bytes) +0 POSITION id, +4 MOVEMENT id, +0x20 BLEND_TIME; 0x4FF9F0 plays with blendDur = row+0x20; idle 1/4/7 draws rand(5) even for the main character, then zeroes it | 0x414A30,0x4FF9F0 | C | i65#8
- i65: 0x6AB4E0 polygon iterator: allVerts 0 = any vertex in box (PATH), 1 = all (wall); 0x6AAC10 layer 0 = footprint id B (m.PFD) else A, layer 1 = A else B; 0x6AFB10 pass 0 tests bodies with 0x6B1DD0 == 0 (main char / its horse), pass 1 the rest: layers = player mesh / AI mesh [S naming], identical in shipped data | 0x6AB4E0,0x6AAC10,0x6B1DD0 | C | i65#9
- i65: 0x43DAB0 only caller 0x43C5C0 (mounted step from K 0x4343E0, J 0x432D30, FPS 0x430480); ctl+0xC9 written by 0x43C480 at mount and 0x43D7A0 (= hero +0x1E) | 0x43C5C0,0x43C480,0x43D7A0 | C | i65#9
- i65: script format_string (0x649920 case 0x16B, 2..7 args) -> 0x65E060 -> 0x5A31E0, the UI formatter; args pushed as 4-byte node values | 0x65E060 | C | i65#9
- i65: place +0x52 troop pool, +0x56 Population; 0x4C3330 pool += 1 every 60000 ms up to max; RECRUIT +0x93 = trunc(pool - 0.95*Population) = recruits available (barrack UI 0x6BDA00 clamps 0..20 into +0x72) | 0x468600,0x4C3330,0x6BDA00 | C (meaning S) | i65#9
- i65: workshop +0xF0 is never written (0x46A8A0/0x46A980 thunks 0x401E38/0x401104 unreferenced) and every shipped workshop recruit row has N = 0 | 0x46AB40 | C | i65#10
