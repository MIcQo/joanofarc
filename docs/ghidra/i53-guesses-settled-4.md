# i53: settling the `[H]` guesses, part 4 (the 40 "decidable, not done" entries of i52)

This report continues `docs/ghidra/i52-guesses-settled-3.md` Part 2. It gives a verdict for each of the 40 entries i52 listed as "decidable from the code but not done". It also specifies the shipped `.trk` (unit track) and stage `.cm` (camera track) formats, loaders and players.

Static evidence comes from the text dump (`dq.py`), raw disassembly (`dis.sh`), doubles read from the image (`joan.exe` `.rdata`), and the shipped data, read read-only (`unit/unit.res`, `item/**/*.pro`, `map/*/*.stg|.pla|.ter|.trk|.cm`, `script/`). Each Go comment was re-read just before it was judged. The Go was being edited in parallel, so the line numbers are the current ones and REMAINING's line is in brackets where it moved.

Verdict legend (as in i50 to i52):
- **CONFIRMED**: the decompile or disassembly shows the guessed value or rule. "Port differs" means the comment describes the original correctly but the port does something else; such rows also appear in the change list.
- **WRONG**: the original does something else. The correct rule is given and appears in the change list.
- **UNDECIDABLE**: static reading did not settle it. The row says what would settle it.
- **N/A**: the marker is gone or makes no claim about the original.

## Correction to i52 (important for the `.trk` question)

i52 itself describes the 9 `.trk` files as unit tracks (set_unit_track, MOVE_ON_TRACK). The idea that they "hold camera tracks the port never loads", played with Hermite, came from the task brief, which merged two separate findings. They are two different file types:
- **`.trk` files hold unit tracks**, not camera tracks. They are `CreateTrackArray` / `CreateTrack` blocks: node graphs used by `set_unit_track`, `unit_track_to_id`, MOVE_ON_TRACK and the path follower. Loader 0x4EBB40 ("d:\ww\trackres.cpp").
- **Camera tracks live in the stage `.cm` files** (`CreateCameraTrackArray` / `CreateCameraTrack` / `CreateCameraAnimatedTrack`, loader 0x428E90), and in `Resource/cutscene.cm` and `Resource/rts.cm`. The Hermite position interpolation (0x427D90 → 0x4279B0) applies to these camera tracks. Only one stage `.cm` holds a track: `S2L1.cm` (`joan_cut_scene_1`, 11 keys, 0..52000 ms). It is played by `start_cut_scene_camera` in `script/scenario/S2L1_cut_scene_1.sce:123`.

Both are specified in the last section.

## Counts

40 rows for 40 entries: **WRONG 24, CONFIRMED 14** (2 of them port differs: `combat_play.go:990`, `set.go:426`), **UNDECIDABLE 1, N/A 1**. The `[S]` marks of the first draft on `destructible.go:202`, `destructible_test.go:136`, `shot_hits.go:165` and `shape.go:41` were removed after 0x68DE40 and 0x6A1BB0 were read (see those rows).

## Verdict table

| Go file:line | guess | verdict | correct value / rule | address evidence |
|---|---|---|---|---|
| internal/ai/siege.go:211 | RotationToItem is already relative to the heading, so the aim test uses `wrap360(a)` | **WRONG** | 0x544690 subtracts the heading **again**: `a = 0x653000(u,i)` = trunc(0x505A00 relative angle, deg, [-180,180]); `A = frac(heading_rad / 2π)`, `B = frac(a / 360.0)` (frac = modf, +1 if < 0; 0x577340/0x5773E0), `d = frac(B - A)` (0x5775B0 → 0x5771B0), `diff = round_half_away(d * 360)` (0x590A20). SHOOT when `diff < 2 \|\| diff > 358`, else TURN to `a`. The original thus double-subtracts the heading (a quirk: the test compares against `rel - heading`). **Correction 2026-12-12 (i54): wrong. The heading is subtracted once: 0x505A00 computes rel = heading - bearing through 0x5775B0, and 0x653000 computes a = ftol(heading_deg - rel), which is the bearing. The port's `AimDiffItem` follows this.** Note that the engine's `RotationToItem` (`ai_search.go`) is a stub returning 0 | 0x544690, dis 0x544895-0x544913, 0x505A00, 0x577340/0x5773E0 (doubles 0x9D8670 = 2π, 0x9D8680 = 360.0), 0x5775B0, 0x577450 (×360.0) |
| internal/engine/ai_play.go:555 [546] | +0x213 == 1 means `action == 0x1A && clip not done` | **WRONG** | +0x213 is a per-unit latch: set to 1 when action 0x1A (UP) is requested with +0x213 == 0. It is cleared when DOWN (0x18) is requested (+0x213 in {0,1}), on every hit/knock/die request (0x23-0x2A, 0x3D, 0x40-0x42, 0x4A-0x4D), and by the executors 0x4BF5F0/0x4BF780. It **stays 1 through IDLEUP (5)** after the jump clip ends, until 0x52DAA0 requests DOWN when that clip finishes. Gate 3 of 0x4BB3E0 is `+0x213 != 1 \|\| clipRemaining == 0`. Port: keep an `airborne` flag with these writers instead of deriving it from action 0x1A | 0x501190 (@0x501FFA), 0x7C7AB0, 0x52DAA0, 0x4C0F30; FACTS l.148 [C] |
| internal/engine/ai_play.go:686 [672] | replan a chased target at most every 15×33 ms = 500 ms, when it moved > 150 | **WRONG** | 0x4BD420 (APPROACH_ENEMY) has **no time throttle**. Goal slot = target pos + (p1 + rand(p2)) · (cos, sin)(θ), θ = heading_deg − 0x505960(target) + rand(270) − 135, cached in unit +0x3D9/+0x3DD/+0x3E1 (flag order +0x2E). Each tick: when `p1² < |u−t|² <= (p1+p2)²` → done (0x4378A0). When `|t − goal|² > (p1+p2)²` or `<= p1²` → stop path (0x422F10), `+0x3F6 = +0x3FA`, clear +0x2E (new slot next tick). The path is rebuilt only when the path list is empty (0x505DD0). Budget 500, or 1000 for ranking > 2 with d² >= 2250000 | 0x4BD420, 0x505DD0 l.95-110, 0x9D565C = 2250000.0 |
| internal/engine/ai_search.go:260 [216] | 'S' = class 8 with type mask 0x40 (not modelled) and LOS | **CONFIRMED** | 0x54B480 'S': hostile (0x5094D0), type +2 == 8, `type+0x11C & 0x40` (TRIGGER_STONE_ATTACK), then LOS 0x560D80 only when the searcher has +0x339. All 9 shipped SIEGE_WEAPON types (CANNON, TREBUCHET, Batterram, SIEGE_TOWER, fauconneau, CROSSBOW, bombard, AUTOBOW, AUTOBOW2) carry TRIGGER_STONE_ATTACK, so the missing gate never changes a shipped result | 0x54B480 l.409-430; unit/unit.res TriggerType |
| internal/engine/audio_play.go:96 [87] | pitch sign convention | **CONFIRMED** | 0x5634E0 copies the camera pose (cam+0xA0, 10 floats) and 0x5A0110 uses pose[4] (yaw y) and pose[5] (pitch p, rad): at = (cos p cos y, cos p sin y, −sin p), up = (sin p cos y, sin p sin y, cos p), pos = pose[1..3] − pose[7]·at. Go's VDir has the original's sign (follow cam 11°: 0.191986 rad written to v_dir), and ListenerFromCamera is the same formula | 0x5634E0, 0x5A0110; FACTS l.180, l.759 |
| internal/engine/combat_kill.go:367 [354] | an unset level reads as 1 | **WRONG** (low impact) | 0x7C6E39 reads `(i16) unit+0x124` of the killer and the victim raw, with no clamp. Level 0 gives x = exp·0 → the 10.0 floor; a killer at level 0 above a victim at level ≥ 1 gets no halving. Identical for every level ≥ 1 | dis 0x7C6E57-0x7C6F5D |
| internal/engine/combat_play.go:517 [518] | the 'A' light-hit rule is hero-only | **WRONG** | 0x501190 appends the requested letter to the combo buffer for **every** unit (`buf[+0x227 + (+0x233)] = letter; if letter: +0x233++`), and the AI COMBO executor 0x4BBF20 requests 0x1C with combo-table letters (0x4BBA00). 0x5048B0 refuses a hit on a downed victim (0x40-0x42, 0x4E, 0x29) when the attacker is not 0x22, `+0x233 != 0` and `buf[+0x226 + +0x233] == 'A'`. So `sw.light = sw.letter == 'A'` for any attacker | 0x5048B0 l.61-72, 0x501190 l.436-438, 0x4BBF20 |
| internal/engine/combat_play.go:990 [959] | a block reproduces the GUARDR sound only, leaving the victim's action unchanged | **CONFIRMED** (port differs) | 0x5048B0 block branch: DEFEND emitter (slot 5), sound "GUARD", then when the 0x2D row exists: action == 0x2D → re-request 0x2D only when the clip remaining (0x5045F0) == 0.0; otherwise request 0x501190(0x2D, 0, 1). The victim's action does change | 0x5048B0 l.194-216 |
| internal/engine/combat_play.go:1357 [1320] | no hit script → frontal window over the middle of the clip | **WRONG** | No such fallback exists. With a body (+0x2F5 != 0), 0x501190 reads the hit script 0x416F20(id) = `base + (id−1)·0x21B` with **no null check** (id 0 reads the record before the table). Start = clock + hs+0x28, radius = hs+0x30 + weaponRange. Without a body: events kind 1 (units) and 2 (items) at clock now, radius weaponRange + 50, plus a 0x200 event of radius 100. Settle the reachability by checking that every shipped attack row has a hit script; if one lacks it, the original behaviour is undefined (garbage record) | 0x501190 l.677-850, 0x416F20 |
| internal/engine/facility_play.go:159 | the recruit link +0x91 defaults to the barrack's own facility | **WRONG** | The RECRUIT (class 3) ctor 0x468300 memsets +0x79..+0x98 (so +0x91 = 0). 0x468410 sets +0x97 = +0x98 = 1. The only writer of the i16 +0x91 is barrack_set_recruit_list 0x654F10. The tick 0x468600 calls 0x43C450(+0x91) and dereferences the result **without a null check** (a crash for 0). Port: default link 0, and the tick does nothing until the script sets it | 0x46CEF0 case 3, 0x468300, 0x468410, 0x654F10, 0x468600 l.20-22, 0x41B3F0 |
| internal/engine/facility_screens.go:488 | a hero in group 0 recruits for 9999 | **WRONG** | 0x6BDC00: when the leader recno (screen +0x39) is valid, group = `(i16) leader+0x31`, **even when 0**. 9999 is used only when the leader is invalid (0x428B70 != 0). Go maps group 0 to 9999 in `barrackConfirm` | 0x6BDC00 l.13-16, 45-52 |
| internal/engine/ground_pickup.go:47 | unit height 78 (anim +0xF4) | **WRONG** (value) | 0x49DA30: \|hero.z − item.z\| <= `model(+0x2F5)+0xF4` (unscaled), i.e. the hero type's `CylinderHeight` from unit.res: **80** for JOAN_OF_ARC and the foot heroes. Planar reach = item r·item scale + hero radius·hero scale. Gates: hero +0x82 > 3, +0x339 cell set with +0x43 != 0, +0x11 < 4, model present | 0x49DA30 l.33-71; unit/unit.res CylinderHeight |
| internal/engine/interact_play.go:245 | an OpenWithInteract box is interactable (+0x7E = 0x200) | **CONFIRMED** | Box init 0x489FB0: `+0x52 = T+0x62`, `+0xC8 = T+0x66`, `+0xC9 = 1`, and `if T+0x25E (OpenWithInteract) != 0: +0x7E = 0x200`. Shipped box CreateObject blocks have no TriggerType key, so nothing overwrites it. Script 0x65E930 can toggle +0x7E to 0 / 0x200 | 0x489FB0, 0x65E930, 0x4D6320 |
| internal/engine/ladder_play.go:311 | the top entry C_DN_SC goes on to the A grip | **WRONG** | For the controlled hero (second switch of 0x7C7AB0), 0x60 at clip end → `n = (i16) ladderType+0x26 / 0x16` (signed). `n % 2 == 0` → 0x5E C_DN_CA, else 0x5F C_DN_CB. Only the AI/RTS path (+0x102 != 0) always goes to 0x5E | 0x7C7AB0 l.922-927 (AI), l.1250-1265 (hero) |
| internal/engine/minimap_play.go:125 | vision coordinates truncated to int; ids without a range check | **CONFIRMED** | Setters 0x7196E0/0x719770/0x7197F0 store the script argument dwords raw (`+0x2F7+id` flag, `+0x301+id` kind 0 rect / 1 circle / 2 quad, coords at +0x308.. stride 0x28). The builtin passes node+0x10 raw (dis 0x64E86D-0x64E8B3), and the consumer 0x70EC50 iterates ids 1..10 and calls 0x719900/0x719B40/0x719E60, which `fild` the values as ints. No shipped script calls these (every use is commented out) | 0x7196E0, 0x70EC50 l.203-226, dis 0x71996D |
| internal/engine/rts_cursor.go:33 | attack cursor family from the first selected unit (lowest recno) | **WRONG** | 0x4450F0 hover kinds 1/2: the family is taken from the unit type **only when the current group's count `+0xF9+g == 1`** and that unit (`+0x105 + g·400`) is valid. Then type 1 INFATT00; 2-4 HVYATT00; 5-6 ARCATT00; 7 keep; else INFATT00. With count != 1 (two or more selected) it writes INFATT00 (0x9CFF18) | dis 0x445365-0x445487 |
| internal/engine/savefresh.go:189 | object HP 10 (classes 2, 3), 300 gates, 1500 castle door | **WRONG** | The HP is the type's `.pro` `HP` key (T+0x5E). Gate/obstacle/house: +0xC2 = +0xC6 = T+0x5E. Wall: +0xC6 = +0xCA = T+0x5E. Shipped values vary: GATE −1/0/100/300/1000/1500/3000, WALL 10..2000, HOUSE 10. The Mission2 numbers are those types' keys | 0x48C360, 0x43D730, 0x48EB80, 0x449A30; FACTS l.876 [C]; item/**/*.pro |
| internal/engine/savegame.go:374 | quadrilateral = x0 y0 x1 y1 … in slots 0..7 | **CONFIRMED** | 0x4F9330: area type stricmp "circle" 1, "rectangle" 0, "quadrilateral" 2 (any other name leaves the type byte uninitialised); quad reads 8 atoi values into slots 0..7 (record +0x4C + slot·0x10 + i·4); circle slots 0, 1 and radius slot 8. Shipped `.ter` use only circle (47), rectangle (13), quadrilateral (5) | 0x4F9330 l.171-300 |
| internal/engine/units_host.go:295 [292] | placed task priority 1, no deadline | **CONFIRMED** | 0x558A60: task 8 → 0x4E4520(8, 1, Range, 0, 0, 0); other tasks → 0x4E4520(task, 1, ftol x, ftol y, Range, 0). The byte +4 = 1, +0x11 = 0, +0x15 = 0 | 0x558A60 l.171-181, 0x4E4520 |
| internal/engine/units_host.go:452 [437] | places: vertical extent unbounded, footprint centre ± W/2, L/2 | **WRONG** | 0x55A090 builds the +0x3A box as follows. HD == 0: min = (X − W/2, Y − L/2, **Z − 64**), max = (X + W/2, Y + L/2, **Z + H + 64**) (the \|cos\|/\|sin\| terms reduce to W/2, L/2). HD != 0: the box is stored **local** (−W/2, −L/2, −64)..(W/2, L/2, H + 64) and 0x60D5F0 compares world points with it (quirk: a rotated place only contains points near the world origin). 40 shipped places have HD != 0. Branch polarity checked in the disassembly: `fcomps 0x9CF5C4; fnstsw; test ah,0x40; je 0x55A9C5` (falls through, to the world box, only when HD == 0.0) | dis 0x55A710, 0x55A090 l.199-258, 0x42B350, 0x60D5F0; 0x9D0748 = 64.0, 0x9CF794 = 2.0 |
| internal/engine/units_host.go:614 [599] | get_unit_dir radians derived from the +0x1E degrees | **WRONG** (truncation) | get_unit_dir 0x655680 = `__ftol(+0x1A via 0x4FF850)`: the actual heading in radians **truncated to an integer** (0..6), returned as an int. In the original +0x1E is the desired heading in degrees (0x50AC00). The port's sim stores its actual heading in +0x1E, so deriving from it has the right meaning; the error is the missing truncation: return `float64(int(rad))` | 0x655680, 0x4FF850, 0x50AC00; i3 #4, i21 is_facing_enemy |
| internal/engine/units_host.go:697 | non-siege types get the place-search bits | **N/A** | The marker is gone: `UnitTypeInfo.Flags` now carries the type's TriggerType mask (= 0x525080 +0x11C), which is the original rule | units_host.go:700 (current) |
| internal/engine/units_host.go:775 [761] | item class ids 1 gate, 4 wall, 7 consumable, 10 box; others unused | **WRONG** (incomplete) | T+0 is the STD.SET ITEMCLASS index: 1 GATE, 2 OBSTACLE, 3 HOUSE, 4 WALL, 5 TERRAIN, 6 WEAPON, 7 POTION, 8 GOLD, 9 ENHANCER, 10 BOX, 11 LADDER, 12 WAVE, 13 SWITCH, 14 PATH, 15 MISSION, 16 ARMOR, 17 MISC, 18 KEG, 19 CROSS, 20 PTERRAIN (case-insensitive). There are no "CONSUMABLE", "ITEM_BOX" or "TREASURE_BOX" names | 0x49EA90, 0x4A0160; i31 §1.1 l.29 |
| internal/engine/units_world.go:87 | the script search has no sight: every candidate visible | **WRONG** | search_for_unit uses the same 0x54B480 as the AI, which calls LOS 0x560D80 (searcher +0xE.. to candidate +7.., the third value ftol'd) whenever the searcher has +0x339. Reuse the engine LOS (`searchLOS`) | 0x54B480 l.421-428 |
| internal/engine/world_objects.go:417 [413] | tower-fire script offsets not rotated by the item yaw | **UNDECIDABLE** (leans WRONG) | 0x490110 spawns both emitters via 0x41BAF0(node, effect, zero offset, item+0x56, **follow 1, yaw = item+0x62**, 0, 0). 0x41A740 with follow 1 sets the emitter node rotation 0x5AC6A0(yaw) (matrix 0x60BF40). The sequence Offset (+0x7A) is copied to the emitter (0x679300 → 0x67CA60), but whether the emission applies the node matrix to it was not traced (the decompile of 0x679300 is truncated). The towerfire offsets are (140,140,180) etc., so the effect is visible. Settle by tracing the emitter world transform in 0x67F380, or by a capture of a burning tower at yaw ≠ 0 | 0x490110 l.24-53, 0x41BAF0, 0x41A740, 0x5AC6A0, 0x679300 |
| internal/gameplay/script/builtins_m8b.go:482 | switch_controllable_unit target selection | **WRONG** (Go misses gates) | 0x432300(arg): the current hero type must be one of the 4 codes at 0x9F8B10 (stride 0x104, JOAN_OF_ARC first), else nothing. arg 0: i = (cur+1)&3 … ≠ cur; candidate = 0x51FD50(type) (first unit of the type). Skip when dead, +0x2F != 0, idle mode 0x432B90, +0x114 == −1, or 0x717A90(pos) == 0 (outside the minimap half-extent of the tracked unit, unless the minimap is off). arg 1..4: the same without the idle-mode and minimap tests, and the candidate must differ from the current one; no range check on arg. Go `switchTarget` tests only alive and not-current | 0x432300, 0x717A90 |
| internal/gameplay/script/builtins_m8b.go:1018 [1025] | unit_dist_to_track: only the track lookup is tested | **CONFIRMED** | 0x65D6F0: 0.0 unless the unit is valid with `+0x339 != 0 && (+0x339)+0x5C != 0` (the unit's stage/sector object, present for every placed unit, not a path object). Track 0x49AB40(id & 0xFFFF): node 0 or node count−1 (stride 0x54, xyz at +8); result sqrt(dx² + dy²) (0x4256D0) | 0x65D6F0 |
| internal/gameplay/script/builtins_world.go:31 | start_cut_scene_camera path lasts 3000 ms | **WRONG** | 0x6537A0(unit, name, delay, speed, loop, hold) → stage camera set (unit+0x339)+0x60: +0x44 = loop, +0x46 = speed, +0x4A = hold. 0x428850: track = 0x429C70(name), needs type +2 == 1 (animated); start = now + delay, end = start + **ftol(lastKey.time / speed)** (fild +0x9E, fdivs +0x46). Shipped: "joan_cut_scene_1", speed 1.0 → **52000 ms**. The WAIT completes when no unit's stage set has an active track (0x653A90/0x428AA0) | 0x6537A0, 0x428850, dis 0x4288AB-0x4288D4, 0x428AA0 |
| internal/gameplay/script/builtins_world.go:1282 | a host without recruit.res allocates ids in request order | **WRONG** (port-only fallback) | 0x4CAD00 returns the 1-based index of the stricmp match at entry+2 (0xB4-byte entries), else **0**. Without the list the original returns 0 | 0x4CAD00 |
| internal/gameplay/structure/set.go:426 | the LAHIRE gate-hit effect is rotated by the attacker heading | **CONFIRMED** (port differs) | 0x48CAF0 (event 1, attacker LAHIRE or type +0x118 == 0xB): when T+0x17E != 0, 0x41BAF0(node, T+0x17E, offset T+0x156, **base = event point +0x13**, follow 1, yaw = T+0x16E + attacker+0x1A (rad), delay 0, **dur 5000**). Position = base + Rz(yaw)·offset. Go uses the structure position, an unrotated offset and no end time | 0x48CAF0 l.102-129, 0x41A740 |
| internal/gameplay/structure/set.go:662 | the box fade starts with the break | **WRONG** | The fade lives in the per-frame method 0x48BA70 and runs only for OpenWithInteract boxes (T+0x25E != 0). Level 0 and the level-0 clip remaining (0x48A070) == 0.0 → (content creation if +0xC2 != 0) then fade rate −0.5, stamp = clock, alpha 255. Without a model, +0xC9 = 1 at once. Removal (+0xC9 = 1) when now − stamp > 1000.0/0.5 = **2000 ms**. So boxes broken by attack (OpenWithInteract == 0) never fade and are never removed by this method; this conflicts with i31 §4.6 and needs a check. **Correction 2026-12-12 (i54): i31 §4.6 was the wrong side; only OpenWithInteract boxes fade, broken boxes are deleted when their clip ends (0x48B900), and broken-box content is not re-rolled (a handed-out unique is skipped without a draw, 0x48A1F0 l.99-102).** Also not checked: whether 0x48A1F0's level-0 content spawn is limited to non-interact boxes. If it is not, the port must not spawn the content twice | 0x48BA70, 0x48A070; double 0x9D0338 = 1000.0 |
| internal/gameplay/structure/structure.go:108 | a missing gate/break clip lasts 1000 ms | **WRONG** | The remaining-time helpers return **0.0** when the item has no model (+0x86) or no animation (+4), or (boxes) no clip for the level. The gate per-frame 0x48C4D0 then completes state 2 → 0 / 3 → 1 on the next call | 0x41D280, 0x48C890, 0x48C4D0, 0x48A070 |
| internal/gameplay/structure/structure.go:276 | notBlock gates never insert blockers | **CONFIRMED** | 0x48D4B0(insert) begins `if (T+0x3E == 0) {…} else return 0`: with notBlock set nothing is inserted **or removed**, and the gate collision (model +0xB8) is untouched | 0x48D4B0 l.42, end |
| internal/physics/mounted.go:145 | "any component exceeds 1.5e-4" is an absolute value | **CONFIRMED** | 0x6A45A0: `fabs(c0) > 1.5e-4 \|\| fabs(c1) > … \|\| fabs(c2) > …` (0x427D60 = fabs) selects mu `local_154`, else `local_158`; `d = 0.5·mu·…·dt`, clamp 1.0. Also corrects i52: 0x9D748C is read in 0x6A45A0 (l.296, 652, 684, 814-880, 1002), not only by the timer code | 0x6A45A0 decompile l.1001-1011, 0x427D60 |
| internal/physics/shape.go:40 | Sphere keys read positionally | **CONFIRMED** | The CollisionType parsers (0x4A0160 items, 0x525080 units) read the 4 Sphere values (centre x, y, z, radius) positionally after the kind, so the key names do not matter. No shipped Sphere exists | i34 §3.6 [C] |
| internal/physics/shape.go:41 | model scale +0x28 taken as 1 | **WRONG** (items) | 0x6A1BB0 multiplies every shape size by model +0x28 (l.101-144: radius +200 × +0x28, cylinder +0xF0/+0xF4 × +0x28). Units have no scale key (1.0). Items take the `.stg` CreateObject `Scale` (atof, 0x4F3DF0 l.264), and 9 shipped objects have 0.2..1.2 (32323 are 1.00) | 0x6A1BB0, 0x4F3DF0 l.264-268; map/*/*.stg |
| internal/engine/daytime.go:30 | default game minute 720 without set_game_start_date | **WRONG** | Mission init 0x479720 calls 0x495290(2002, 1, 1) on the calendar 0xA47BA8: memset 0x50, **clock DAT_00A47BB4 = 0.0** (midnight), calStart 0, calEnd 1440.0. The only other writer is set_game_start_date 0x659550 | 0x479720, 0x495290 |
| internal/engine/destructible.go:202 | an arrow hits a structure within 300 above its footprint | **WRONG** | 0x68DE40 item loop (0x54F510 list): item has model +0x86 with +0x5C; item class +0x50 not 8..12; the body (0x6AF310) is not the shooter's and its kind is not 2/3/4/5/0x12 (kind 0x14 skipped against projectile kinds 0/1). Then `0x4A4050() != 0 \|\| T+0x1C2 (NeedCollision) != 0`, planar prefilter \|dx\| <= 1000.0 and \|dy\| <= 1000.0 (double 0x9D0338), then the shape test 0x6A1BB0(projectile, item model): switch on model+0xB8 kind, sizes × model+0x28. There is no 300 band | 0x68DE40 l.139-165, 0x6A1BB0 l.89-170 |
| internal/engine/destructible_test.go:136 | an open gate lets the arrow through | **CONFIRMED** | Opening runs 0x48D4B0(0) from 0x48C4D0 state 3, which sets model +0xB8 = 0 (collision kind none) and disables the body (0x6AD980), and 0x6A1BB0 has no case for kind 0, so the projectile passes. The gate handler also refuses damage unless closed (+0xD1 == 0). Condition: notBlock (T+0x3E) == 0, since 0x48D4B0 returns at once otherwise. No shipped GATE sets notBlock (the only `notBlock : 1` is `Lc_tower/Trapdoor.pro`) | 0x48C4D0, 0x48D4B0 (param 0 branch) |
| internal/engine/shot_hits.go:165 [159] | siege/fire shots pass an open gate as arrows do (the 150-radius rule was settled by i52) | **CONFIRMED** | Same mechanism as the row above (same notBlock condition) (collision kind 0 on an open gate). The "hit structure always included" part follows from i52's footprint test 0x41C5E0: the impact point lies inside the struck item's footprint | 0x48D4B0, 0x41C5E0 |

## Change list for the WRONG and "port differs" rows, by impact

1. **Box fade and gate/break clip timing** (`structure/set.go:662`, `structure/structure.go:108`). Start the box fade only when the level-0 clip has 0 ms left, and only for OpenWithInteract boxes; remove the box 2000 ms later. A missing clip counts as 0 ms (the transition happens on the next tick), not 1000 ms.
2. **Light 'A' hits for every attacker** (`combat_play.go:517`): `sw.light = sw.letter == 'A'`, with no hero test.
3. **Block reaction** (`combat_play.go:990`): on a block request action 0x2D (when the row exists). If the victim is already in 0x2D, re-request it only when its clip has finished.
5. **Cut-scene camera path length** (`builtins_world.go:31`): end = now + delay + trunc(lastKeyTime / speed) of the named stage `.cm` track (52000 ms for the one shipped use). See the camera track spec below.
6. **Place boxes** (`units_host.go:452`): z from Z − 64 to Z + H + 64. For HD != 0 store the local box (origin-centred), as the original does, if strict 1:1 is wanted.
7. **Siege aim test** (`ai/siege.go:211`): `diff = roundAway(frac(frac(a/360) − frac(headingRad/2π)) · 360)`, where `a` is the relative angle (trunc). Also implement `RotationToItem` (currently a stub returning 0) as trunc(0x505A00).
8. **Airborne latch** (`ai_play.go:555`): a per-unit flag, set on a JUMP request from 0 and cleared on DOWN, hit/knock/die requests and executors 5/6. The preempt gate is `!airborne || clipDone`.
9. **Approach replan** (`ai_play.go:686`): drop the 500 ms throttle. Keep a cached ring slot and re-pick it when `|target − slot|²` leaves (p1², (p1+p2)²]; rebuild the path only when it is empty.
10. **Ladder top entry** (`ladder_play.go:311`): `if (int16(ladderH)/22)%2 == 0 → C_DN_CA else C_DN_CB` for the controlled hero.
11. **RTS attack cursor** (`rts_cursor.go:33`): use the unit type only when exactly one unit is selected; otherwise INFATT00.
12. **Recruit link and group** (`facility_play.go:159`, `facility_screens.go:488`): link defaults to 0 (no tick until barrack_set_recruit_list). Group = the leader's +0x31 even when 0; use 9999 only without a valid leader.
13. **Structure HP** (`savefresh.go:189`): use the type's `.pro` HP key.
14. **switch_controllable_unit gates** (`hero_t5.go switchTarget`): add +0x2F, +0x114 != −1 and, in cycle mode, idle-mode and the minimap-range test (0x717A90).
15. **get_unit_dir** (`units_host.go:614`): truncate the radians to an integer, as `__ftol` does.
16. **LAHIRE gate effect** (`set.go:426`): base = hit point, offset rotated by Effect2.Dir + attacker heading, end after 5000 ms.
17. **Script search LOS** (`units_world.go:87`): apply 0x560D80 when the searcher has a cell.
18. **Pickup height** (`ground_pickup.go:47`): the hero type's CylinderHeight (80), unscaled.
19. **Arrow vs structure** (`destructible.go:202`): test the `.pro` collision box (oriented, scaled), gated by NeedCollision / SkipIntersectWithItem.
20. **Item scale in shapes** (`physics/shape.go:41`): multiply item shapes by the `.stg` Scale.
21. **Item class table** (`units_host.go:775`): full STD.SET index.
22. **No hit script** (`combat_play.go:1357`): check the shipped rows. If every attack row has a hit script, drop the fallback, or keep it only as a guard.
23. **Default game clock** (`daytime.go:30`): `defaultDayMinute = 0` (midnight), calendar 2002-01-01, calStart 0, calEnd 1440. This is rarely reached, because every shipped mission calls set_game_start_date (FACTS l.932). Change only the in-play default, not any front-end preview use.
24. **Low impact**: `combat_kill.go:367` (no level clamp), `builtins_world.go:1282` (return 0 without the list).

## Unit tracks: the `.trk` files

**Files.** `map/<scenario>/<stage>.trk`, one per stage (33 shipped; 9 non-empty: S2L1, S2L1_2, S4L1_1, S4L1_2, S5L1_5, S6L1_5, S7L1_1, S7L1_2, S7L1_5). Text, CRLF, tokens separated by `:` / whitespace, values optionally ended by `;`.

**Loading.** The stage loader 0x4F2F80 builds `MAP\` + dir + stage + `.trk` (0x9D81D4 = ".trk"). When the file exists (0x590B80), it sets the origin vector (stage origin x, y as float, z = 0) and calls 0x4EB640 → 0x4EBA90 → **0x4EBB40**. So tracks are loaded once per stage at stage load, into the stage's track set (re-created on each load; 0x4EBA00/0x4EB5F0 free the old one).

**Grammar** (0x4EBB40, 0x4EC240, 0x4EBD50). Keys are positional: the parser skips each key token and reads the value.
```
CreateTrackArray { size:N; }            -> alloc N * 0x52 bytes, zeroed; N == 0 stops the file
CreateTrack {                           -> record k = 1, 2, ... in file order (no check against N)
  map_name:<s>;                         -> rec+0x04 (strcpy, 0x40 read buffer)
  code:<s>;                             -> rec+0x25
  track_point_count:<n>                 -> rec+0x46 (i32); 0 -> skip one token, no nodes
  repeat n times:
    track_point_recno:<r>               -> node index r (1-based) in rec+0x4A[r-1] (0x54 bytes)
    track_point_type:<t>                -> node+0x04 (atoi)
    track_point_pos_x:<f>               -> node+0x08 = f32(atof + originX)
    track_point_pos_y:<f>               -> node+0x0C = f32(atof + originY)
    track_point_pos_z:<f>               -> node+0x10 = f32(atof)          (no z offset)
    adj_point_count:<m>                 -> node+0x14; node+0x18 = new ptr[m] zeroed
  repeat until "}":
    edge_start:<a> edge_end:<b>         -> node a gets &node b in its first null slot, and vice versa
}
```
Node +0 = r, node +0x50 = back pointer to the track record. Record +0 = k (the track id). An edge to a full adjacency list is dropped silently.

**Script access.** `unit_track_to_id(code)` (string to record id, stricmp on +0x25), `set_unit_track` (writes unit +0x3C9), `is_unit_track_exist`, `get_unit_cur_track_recno` (+0x3C9 as float), `unit_dist_to_track` (0x65D6F0, row above). The track lookup is 0x453CC0 / 0x49AB40(id) (1..count, else 0).

**Playback.** MOVE_ON_TRACK (order 9, executor 0x4BFD70; p1 = track id, p2 = end 0 first / 1 last, p3 = ping-pong):
- End the order when p1 == 0, when the unit has no +0x339 / +0x5C, when the deadline (+0x3A) has passed, or when the track has fewer than 2 nodes.
- The goal is node[0] or node[count−1] (array index, i.e. recno 1 and recno count). The unit position is the mount's when riding (0x430190).
- When p3 != 0, d² = planar distance² to the goal. If d² <= REACH_DT² (non-hero, non-class-8, +0x22 < 2) or d² <= (2·REACH_DT)² (others), flip p2 (0 ↔ 1).
- `unit+0x3C9 = p1`. Budget 500, 1000 when ranking (+0x104) > 2 and d² >= 2250000.0. Then 0x505DD0(goal, budget, follow flag +0x32, unit +0x36).
- In 0x505DD0, when the path list must be rebuilt, units whose type is class 9 or kind (+0x118) 0xB (BATTERING_RAM) route through the track graph with 0x4EB810 (else 0x4EB760). Both call 0x4D3790: snap the start and the goal to their track nodes (0x4EC480), graph search 0x4ED040 over the adjacency (visit stamp node+0x1C, track counter +0x4E), then fill the path list with the node positions.
- The cart/ram scripts (CartTrk, moveCartTrack, GoldTrk1/2, Track01, CampTent1-4, ScoutA) use these tracks.

Which units use the graph: class 9 is CART (FACTS l.346, 0x527220), and kind 0xB is the battering ram. So the carts (GoldTrk, CartTrk, moveCartTrack) and the rams (BAT_TRK) walk the node route. Every other unit given MOVE_ON_TRACK walks a normal path to the end node.

Snap 0x4EC480: the start node and the goal node are the nodes with the smallest **3-D** distance to the unit position and to the goal (initial best 999999.0; ties keep the first, lowest index).

Search 0x4ED040 is an **A\*** over the adjacency lists: g(child) = g(parent) + 0x4EE2E0(child, parent), h = 0x4EDA90(node, goal), f = g + h, open list kept sorted by 0x45D0F0. It walks parent links (+0x20) from the goal and appends the node positions to the path list (0x66E790). The step budget is param_5 (500 or 1000). The exact cost functions and the tie order of 0x45D0F0 were not read [S].

The shipped graphs are not all chains: S4L1_1 "default" (35 nodes, up to 5 neighbours), S7L1_1 GoldTrk1 (32, up to 4), S7L1_2 GoldTrk2 (58, up to 3) and S7L1_5 BAT_TRK (10, up to 3) branch, so the search matters. The others are 2-node chains (CampTent1-4, ScoutA, Track01, ics1/2) or simple chains (CartTrk 24, moveCartTrack 11, cartTrack 3, S6 Track01 3, S7L1_2 BAT_TRK 9).

**Go spec.**
```go
type TrackNode struct{ Recno, Type int32; Pos [3]float32; Adj []int /* node indices, len = adj_point_count, -1 = empty */ }
type Track struct{ ID int; Map, Code string; Nodes []TrackNode /* index = recno-1 */ }
// LoadTrk(path, originX, originY): parse as above, x/y += origin (float32 add), z raw.
// MOVE_ON_TRACK goal = Nodes[0] / Nodes[len-1]. For CART (class 9) and battering-ram units the route is
// A* over Adj from the node nearest the unit (3-D) to the node nearest the goal; other units path normally.
// unit_track_to_id: case-insensitive Code match -> ID (1-based), 0 when absent.
```

## Camera tracks: stage `.cm` and `Resource/*.cm`

**Files and loading.** The generic `.cm` loader 0x426330 → 0x428DE0 → **0x428E90** has 3 callers: `Resource/rts.cm` (0x43F7C0, once), `Resource/cutscene.cm` (0x6CABD0) and the stage `.cm` (0x4F2F80 at 0x4F3523, at stage load, into the stage's camera set `stage+0x60`, origin x/y = stage origin). Records are 0xACA bytes (at most 60 keys).

**Grammar** (0x428E90, 0x429110):
```
CreateCameraTrackArray { size:N; }       -> 0x429980 allocs N * 0xACA; N == 0 stops
CreateCameraTrack | CreateCameraAnimatedTrack {   -> rec+0 = k (i16), rec+2 = 0 (CameraTrack) / 1 (Animated)
  map_name:<s>;                          -> rec+0x27 (the trailing ';' is cut)
  [type 1] track_name:<s>;               -> rec+0x06 (looked up by 0x429C70)
  [type 0] two points and shorts         -> +0x48..+0x70 (not in shipped data)
  track_point_count:<n>;                 -> rec+0x72
  n keys (key i at rec+0x76 + i*0x2C):
    [type 1] frame_time:<int ms>         -> +0x28
    x:<f>  -> +0x00 (+originX)   y:<f> -> +0x04 (+originY)   z:<f> -> +0x08
    h_dir:<deg> -> +0x18   v_dir:<deg> -> +0x1C          ("172.2f": atof ignores the f)
    [type 1] rot_a:<deg> -> +0x20   cam_dist:<f> -> +0x24
}
```
After the keys, the tangents are computed: for each i, `m[i] = 0x429A60(P[i−1], P[i], P[i+1], 0)` = (P[i+1] − P[i−1])/2, where a missing neighbour is the key itself (FACTS l.202). `rec+0xAC6 = 1 / ((|P[n−1] − P[n−2]| / (n−1)) / 0.05)`. This is a quirk: only the **last** segment length is used (the loop overwrites it each iteration).

**Trigger.** `start_cut_scene_camera(unit, name, delay, speed, loop, hold)` (0x6537A0). The unit must be valid with a stage set (+0x339 → +0x60), else it returns 0. It writes set +0x44 = loop, +0x46 = speed (float), +0x4A = hold, then calls 0x428850: the track must be animated (type 1). Then `+0x18 = id`, `+0x38 = now + delay`, `+0x40 = 0`, `+0x3C = +0x38 + ftol(key[n−1].time / speed)`. The script WAIT (0x653A90) holds while any unit's stage set reports an active track (0x428AA0: +0x18 != 0 and its type == 1). Shipped: one call, `S2L1_cut_scene_1.sce:123`: ("joan_cut_scene_1", 0, 1.0, 0, 1).

**Playback** (per frame from the camera/render update 0x44C800 → 0x425FC0 → **0x427D90**, also from 0x442EF0 RTS and 0x6CA660 cut-scene):
- Before `+0x38`: nothing.
- After `+0x3C`, without loop (+0x44 == 0): take the slot-2 pose, set +0x18 = 0 and +0x40 = 0, then 0x4297D0. When hold (+0x4A != 0), re-apply the pose with 0x423F40. With loop: shift the window, `+0x3C = (+0x3C − +0x38) + now`, `+0x38 = now`.
- `t = ftol(int64(now − +0x38) · speed) + +0x40`. Then k = the first key with `time >= t`.
- Key 0 (k < 1): pose = key 0.
- Otherwise f = (t − time[k−1]) / (time[k] − time[k−1]) (float).
- **Position** = cubic Hermite 0x4279B0: `(2f³−3f²+1)P0 + (f³−2f²+f)m0 + (f³−f²)m1 + (−2f³+3f²)P1`.
- **h_dir, v_dir, rot_a** = linear 0x427BB0 `(b − a)·f + a`, then × 0.017453292. **cam_dist** = linear.
- The pose goes to camera slot 2 (0x429860(2), 0x563C80(2), 0x423FE0). The target is then raised above the terrain/roof (FACTS l.203).

**Go spec.** Load the stage `.cm` with the stage origin into a per-stage camera-track set, keyed by `track_name` (case-insensitive). `start_cut_scene_camera` sets start/end/speed/loop/hold and the WAIT completes at end. The per-frame evaluation is exactly as above. Port the Hermite position, the linear angles (degrees → radians after the lerp, no shortest-arc wrap: S2L1's h_dir runs 172.2 → 532.2 monotonically) and the linear distance. `cutscene_camera.go` already reads `Resource/cutscene.cm`; reuse that parser for the stage file (type-1 blocks).
