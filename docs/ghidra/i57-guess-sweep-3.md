# i57: third guess sweep, data-settled rows, implementer errors, [PORT] audit

Static analysis of joan.exe (text dump `~/ghidra-dump/joan`, raw disassembly via `dis.sh`), plus read-only reads of the shipped install (`/Volumes/WDBLACK/Wars and Warriors - Joan of Arc`: `GAMEPLAY.RES`, `INTERFAC.SET`, `*.ter`, `*.pla`, `*.pfd`, `*.wor`, `*.am2`, `v3d_87.dll`, `v3d_sse.dll`). Nothing was run. Tags: [C] read directly, [S] strong inference, [H] guess. Line numbers are those of the 2026-12-13 tree (HEAD 6dd5e05).

## Q1. Guess sweep (61 marker lines)

`grep -rn "\[H\]" internal --include='*.go'` lists 61 lines. Each line is one row, including lines that carry two tags (`ai_shoot.go:40`, `combat_play.go:707`) and the tag legend (`audio/system.go:6`).

| Verdict | Count |
|---|---|
| CONFIRMED | 10 |
| WRONG | 16 |
| PORT | 3 |
| UNDECIDABLE | 32 |
| **Total** | **61** |

Notes on the counts:
- Mixed row `combat_play.go:707` (overlap half WRONG, ground half UNDECIDABLE) counts as WRONG.
- Rows judged CONFIRMED or WRONG in i50-i56 whose marker is still in the code are restated with a citation, not re-derived.
- Five rows that were UNDECIDABLE before are settled here from data or code: rows 6, 12, 29, 46 and 48 (Q2 below). Row 1 settles i56 D39.

| # | marker (internal/...) | guess | verdict | evidence / Go spec |
|---|---|---|---|---|
| 1 | ui/charcard.go:130 | card +0x370 is set | **CONFIRMED** [C] | Card +0x370 is byte +8 of the toggle widget at card +0x368. ECX = +0x368 for every CB_/WP_ build: dis 0x6F7A2D, 0x6F7A71, 0x6F7ABA; card init 0x6F5FE0 at 0x6F607D. The widget builder 0x6211D0 writes `+8 = param_13` (l.78). Every build of this widget passes 1: the arguments are `(0xF6, 0x13, tbl, "CB_OT", "CB_DW", "CB_OV", 0, 1, 0, 0, 1, 1, 1)`, and the same for WP_. A byte search of the exe for disp32 0x370 finds only the read at 0x6F79E4. Go: keep "+0x370 set". This settles i56 D39. |
| 2 | ui/options.go:259 | left arrow = one step | **CONFIRMED** [C] | Slider input is 0x760DF0. A click on aw_l (+0x80) calls `0x761240(v-1)` only if `v > min (+0x75)`. A click on aw_r (+0x84) calls `v+1` only if `v < max (+0x79)`. So each click is one step, clamped. Not ported: holding an arrow inside its rect auto-repeats. The hold timer +0x95 accumulates real dt (DAT_A500B6) up to 300 ms. After that, one step fires every `ftol(2000.0 / ((max-min) * 0.4))` ms (dis 0x760F2C-0x760F44: `fmull 0x9DF8B0` = 0.4 double, `fdivrl 0x9DF8A0` = 2000.0 double), with the carry kept in +0x91. No reset of +0x95 exists: a byte search finds only the accumulate stores at 0x760FBA and 0x761145. So the 300 ms delay applies once per slider object [S]. |
| 3 | ui/options.go:261 | right arrow = one step | **CONFIRMED** [C] | Same as row 2. |
| 4 | ui/options.go:278 | spinner clamps at its ends | **WRONG** [C] | The options choices use spinner 0x6B29B0 type 2. Its input is 0x6B4280. aw_l is +0x90 (built at x+0x23, dis 0x6B2DFF), aw_r is +0x94 (x+0x186, dis 0x6B2E47). Left at index `< 2` goes to `count (+0xA0)`, else `-1`. Right at `>= count` goes to `1`, else `+1`. Go: wrap at both ends, 1-based: `sel = sel<=1 ? n : sel-1` and `sel = sel>=n ? 1 : sel+1`. |
| 5 | ui/ending.go:478 | cFaded gate | UNDECIDABLE | i52 row 51 (frame timing). |
| 6 | ui/minimap_draw.go:196 | border tile blitted whole at the panel origin | **WRONG** [C] (was i52 "UNDECIDABLE (data)") | See detail D6. |
| 7 | ui/saveload.go:84 | while naming, no buttons show | **WRONG** [C] | 0x74F230 enters sub-state 2 in two places. SAVE NEW (0x286E) goes through dis 0x750DF6-0x750F69. SAVE on a selected row (0x2BB4) goes through 0x750A8F-0x750BCE. Both hide SAVE NEW and the button at 437, and both **show** +0x3C12 (262,712) and +0x3F58 (612,712) with 0x61F1B0(1). They also show and lift (0x61E020) the entry backdrops +0x4355 / +0x429E and the edit box +0x440C to y 670/660/671. State-2 input: the widget poll on +0x3C12 with key 0xD (dis 0x74FB89-0x74FB94) saves. On +0x3F58 key 0x1B cancels. Go: while naming, draw CONFIRM (+0x3C12, 262,712; Enter) and CANCEL (+0x3F58, 612,712; Esc). The text ids CONFIRM(4)/CANCEL(5) are [S] from FACTS i32 (same x). |
| 8 | ui/saveload.go:191 | page spinner clamps | **WRONG** [C] | The page spinner is the same type-2 widget. 0x74F230 calls 0x6B4280 (call at 0x74F38E), then copies its index (+0x2168 = spinner +0x80) to the page +0x4AFD. That is only possible in sub-state 0 with no row selected. Go: Prev on page 0 goes to the last page and Next on the last page goes to page 0. The unmarked Next clamp at saveload.go:193 breaks the same rule. |
| 9 | ui/minimap/ping.go:48 | out-of-range settlement uses scale 1 | **PORT** [C] | 0x71A3B0 (dis 0x71A479-0x71A4BD): `movsbl +0x25; cmp 4; ja` skips the table, so -0x34(%ebp) stays uninitialised stack. The original has no defined value. It cannot happen with shipped data. 0x4F9330 maps settlement / small_camp / large_camp / castle / paris to 0..4, and an unknown name leaves its local uninitialised. All 63 shipped `Scale:` values in `map/*/*.ter` are settlement (18), small_camp (24), large_camp (11) and castle (10). |
| 10 | input/rts.go:502 | the target does not follow itself | **WRONG** [C] | The kind-8 action, 0x44F750 l.340-372, runs over the selected live units with `+0x104 > 2`. For each it runs 0x528300 and the squad leave (0x4BB660 when +0x2A1 is set), then `0x4E4520(10, +0x2A9+1, target)`. There is no `!= target` test. `local_730 != local_c` gates only the voice line. The picker 0x44AC60 (l.471-486) needs *another* selected unit with level > 2, but the action does not exclude the target. Go: give the target task 10 too when it is selected and has level > 2. |
| 11 | platform/mixer.go:185 | SFX mute flag | UNDECIDABLE | i52 row 39. |
| 12 | animation/rebase.go:141 | singular matrix returns identity | **WRONG** [C] (was i56 UNDECIDABLE; settled from the shipped DLLs) | See detail D12. |
| 13 | audio/system.go:6 | (tag legend) | PORT | i55 Q8. |
| 14 | audio/music.go:300 | row start vs fade end | UNDECIDABLE | i55 Q8. |
| 15 | gameplay/script/builtins_m8b.go:482 | switch_controllable_unit target selection | **WRONG** (unchanged) | i53 row 54 has the gates and the cycling rule of 0x432300. The party table 0x9F861C is static (JOAN_OF_ARC, JEAN_DE_METZ, LAHIRE, ALENCON; i56 row 3). |
| 16 | rendering/particle_sim.go:73 | POSITION is added to the spawn origin | UNDECIDABLE (static) | See detail D16. Settle: full disassembly of 0x679300, or a read watchpoint on def +0x2C..+0x40. |
| 17 | rendering/lightning.go:15 | obj+0x1C starts at 0 | UNDECIDABLE | i56 D31 (read watchpoint on 0xA502B4). |
| 18 | rendering/lightning.go:58 | strike roll call rate | UNDECIDABLE | i51 row 95. |
| 19 | rendering/flicker.go:23 | flicker call rate | UNDECIDABLE | i51 row 96. |
| 20 | engine/rts_world.go:105 | RTS 0xB talk = the INTERACT talk effect | **CONFIRMED** [C] | 0x452720 posts `0x4EEF00(0x200, 1, target, 1, leader, 1, leader xyz, 100.0, 0, now, now, 1, 0, 0)`. The INTERACT talk 0x43BD40 makes the same call. Missing in Go: the receiver's acceptor 0x505820 still applies. Its gates are: source +0x2ED (shown) != 0, source == controlled hero, dist² <= 10000.0 (0x9D74F8), relative angle 0x505960 in [-90, 90]. Only then does source +0x2E3 = receiver. Apply the angle gate to the RTS talk as well. |
| 21 | engine/destructible.go:270 | arrow band 300 above a structure | **WRONG** (unchanged) | i53 row 66. 0x68DE40 has no band: shape test 0x6A1BB0 by model +0xB8 kind × model +0x28 scale. |
| 22 | engine/ai_search.go:103 | +0x339 always set | **CONFIRMED** [S], with an edge rule | +0x339 is the sector/cell list owner. It is written only by 0x437770 (from the position update 0x4FEE60) and cleared by hide 0x47E300 and 0x43EB10. In 0x54B480, both the keep pass (l.191) and the scan (l.357, l.422) run 0x560D80 only when `+0x339 != 0`. When it is 0, the keep pass falls through to `+0x2D7 = 0` and the scan accepts no candidate. Go: a searcher that is hidden or outside every sector finds nothing and drops its target. |
| 23 | engine/ai_search.go:190 | recno order for the grid walk | UNDECIDABLE | i51 row 29. Order = cells of 0x5EF610 in array order, then each cell's body list (0x5EFFA0, +0x20 chain) in run-time insertion order. Settle: log the recno sequence visited. |
| 24 | engine/ladder_play.go:32 | one rung per step | UNDECIDABLE | i51 row 63. Settle: capture hero z per C_UP_AB step (climb root motion, 0x4D6320 / 0x4FAB10). |
| 25 | engine/ladder_play.go:311 | C_DN_SC goes on to the A grip | **WRONG** (unchanged) | i53 row 42: for the hero, `n = (i16)type+0x26 / 0x16`; even goes to 0x5E C_DN_CA, odd to 0x5F C_DN_CB. Only the AI/RTS path always goes to 0x5E. |
| 26 | engine/world_objects.go:417 | tower-fire offsets not rotated | UNDECIDABLE (leans WRONG) | i53 row 53. Settle: read how 0x41A740 with follow 1 applies the node rotation (yaw = item +0x62) to the script offsets. |
| 27 | engine/ground_pickup.go:239 | model +0xC8 is the header sphere | UNDECIDABLE | i51 row 62. Settle: trace 0x41E850 (writer of model +0xC8). |
| 28 | engine/interact_play.go:321 | OpenWithInteract box gets +0x7E = 0x200 | **CONFIRMED** (unchanged) | i53 row 41 (0x489FB0). Gates and ladders also get 0x200 at creation; see Q3a. |
| 29 | engine/movies.go:119 | TREVOR from the loose int8x6\trevor.dds | **CONFIRMED** [S] (was i52 "UNDECIDABLE (data)") | 0x6051C0 looks the name up in the run-time texture catalogue and probes each search path of the directory entry (0x605540). The only TREVOR asset shipped is `int8x6/trevor.dds`. No `trevor` string exists in `Resource/t_basic.txr`, `t_interf.txr`, `*.res` or `INTERFAC.SET`, and no other file named trevor.* ships. |
| 30 | engine/cutscene_camera.go:160 | abort applied when the brief opens | **CONFIRMED** (port differs, unchanged) | i52 row 26. The original runs 0x6CDFA0 only when the page manager 0x6F2340 sees the open transition finish. |
| 31 | engine/savegame.go:133 | weather roll seed | UNDECIDABLE | i52 row 24. |
| 32 | engine/mount_play.go:244 | dismount clip-end shift not modelled; hero placed at the start | **WRONG** [C] | See detail D32. |
| 33 | engine/mission_preview.go:58 | skinned items drawn in the rest pose | UNDECIDABLE | i56 row 17. Settle: trace who plays a clip on the bow item actor during SHTLOAD (0x7C7AB0), or capture the preview. |
| 34 | engine/key_names.go:30 | stored scheme | UNDECIDABLE | i51 row 99. Settle: read the scheme argument the RTS callers pass to 0x4CB5B0. |
| 35 | engine/savefresh.go:189 | object HP constants | **WRONG** (unchanged) | i53 row 45: HP = the type's `.pro` `HP` key (T+0x5E). Gate/obstacle/house: +0xC2 = +0xC6. Wall: +0xC6 = +0xCA. |
| 36 | engine/savefresh.go:287 | start minute | UNDECIDABLE | i55 Q8. |
| 37 | engine/particles_hooks.go:113 | one "shows a weapon model" gate | **WRONG** (unchanged) | i52 row 33: each weapon slot k ∈ {0,1} is gated separately, by the action record name at +0xB9 / +0xDA. |
| 38 | engine/ai_shoot.go:40 | SHOOT order held while the chain runs; a missing clip is skipped | UNDECIDABLE | i55 Q8 PRIOR (UNDECIDABLE in i50-i54). Related: the unmarked "aim test is shotHigh" sentence is now known: it is always SHTIDLE (Q3b). |
| 39 | engine/facility_screens.go:443 | the armory takes input alone while open | **CONFIRMED** [C] | Input chain 0x52F930, mode 9: 0x6BB420 (armory) runs first, then 0x720CA0, 0x6C6550, 0x6BF630 (barrack), 0x6EC480 (workshop), 0x6E3890, 0x6FD670, 0x6CA5C0, 0x6F3C90, 0x6F7780 and the rest. 0x6BB420 returns 1 whenever the armory is open (`*this != 0`). 0x52F930 then returns, so no later handler sees input that frame, the hero controls included. See also Conflicts (barrack vs workshop). |
| 40 | engine/path_block.go:295 | AI mover has no horse velocity | UNDECIDABLE | i51 row 64. |
| 41 | engine/weaponwarm.go:17 | SRangeWeaponId arrow not drawn | UNDECIDABLE | i56 row 25. Settle: trace the 0x50A480 hand-slot writes in the 0x7C7AB0 SHTLOAD arm (l.400-408). |
| 42 | engine/combat_play.go:707 | actors always on ground; overlap is a 2-D cylinder | **WRONG** (overlap half; ground half UNDECIDABLE) | i51 rows 41/42. The overlap is 0x6A31D0 by model collision kind +0xB8: 0 none, 1 sphere, 2 box, 3 cylinder. |
| 43 | engine/combat_play.go:821 | horse action as the mount cunit's | UNDECIDABLE | i51 row 44. |
| 44 | engine/hero_combo.go:114 | junk skill entry never created | UNDECIDABLE | i51 row 47. The kind is read from heap memory before the table (run time). |
| 45 | engine/audio_play.go:96 | listener pitch sign | **CONFIRMED** (unchanged) | i53 row 33. |
| 46 | engine/audio_play.go:259 | water regions from the .stg only; .wor blocks not used | **WRONG** [C] (was i51 UNDECIDABLE) | The water list scanned by 0x469D10 is the global object 0xA527C8 (ECX at its callers, e.g. dis 0x4167D0). It has two writers with identical insert code: 0x4F5210 (.STG CreateWater, called from 0x44E5F0; insert at dis 0x4F6E1D/0x4F6E34) and 0x553AA0 (.WOR CreateWater; insert at dis 0x55566D/0x555684, `0x401442` then `0x4095C0` on ECX 0xA527C8). 0x553AA0 is a full twin parser, not a skip. It runs from the world loader 0x442D30 (PFD 0x670980, then `<world>.WOR` via 0x54A6C0: CreateNode → 0x47AD40, CreateWater → 0x553AA0) and from 0x444E70. Difference: 0x4F5210 adds the stage origin (+0x44/+0x48) to x/y; 0x553AA0 keeps the .wor position as world coordinates. Shipped `CreateWater` in `S2L1w.wor` 1, `S4L1w.wor` 1, `S5L1w.wor` 1, `S6L1w.wor` 2. Go: load .wor CreateWater blocks into the same water list (world coordinates, no stage offset), alongside the .stg blocks. |
| 47 | engine/render_lightning.go:70 | right-vector sign | UNDECIDABLE | i51 row 91. |
| 48 | engine/render_lightning.go:94 | shelter gate not applied (no area kinds in the data) | **WRONG** [C + data] (was i51 UNDECIDABLE) | See detail D48. |
| 49 | engine/particles.go:251 | follow byte 0 and yaw 0 for clip effects | **WRONG** (follow), yaw CONFIRMED [C] | See detail D49. |
| 50 | engine/render_select.go:16 | indicator on the root matrix | UNDECIDABLE | i56 row 19. Settle: trace the child attach matrix of the select models loaded by 0x51DCC0 (+0x70..+0x7C). |
| 51 | engine/units_host.go:112 | a type without UpgradeList uses its own code | **PORT** (unreachable) | i50 row 135: all 117 shipped unit.res types carry UpgradeList. |
| 52 | engine/ai_play.go:383 | recno order for the grid walk | UNDECIDABLE | i51 row 29; same settle as row 23. |
| 53 | engine/ai_play.go:759 | SHOOT held while the chain runs | UNDECIDABLE | i55 Q8 PRIOR. |
| 54 | engine/ai_play.go:808 | missing IDLE2/IDLE3 row plays IDLE | UNDECIDABLE | i50 row 127. The 0x501190 missing-row path is not traced. Not settled from data: animscr.res stores action ids, not names. |
| 55 | engine/ai_play.go:1076 | DOWN clip not played | UNDECIDABLE | i55 Q8 PRIOR. |
| 56 | engine/ai_play.go:1090 | JUMP_B at twice the shift speed | UNDECIDABLE | i50 row 128. |
| 57 | engine/render_flicker.go:17 | stage lights not drawn | UNDECIDABLE | i51 row 96. |
| 58 | engine/camera_collide.go:32 | terrain march step 4 | UNDECIDABLE | i55 Q8. |
| 59 | engine/camera_collide.go:34 | structure band 300 | UNDECIDABLE | i55 Q8. |
| 60 | engine/camera_collide.go:294 | footprint face normal | UNDECIDABLE | i55 Q8. |
| 61 | engine/camera_collide.go:388 | distance clamp | UNDECIDABLE | i55 Q8. |

Row check: 10 CONFIRMED (1, 2, 3, 20, 22, 28, 29, 30, 39, 45) + 16 WRONG (4, 6, 7, 8, 10, 12, 15, 21, 25, 32, 35, 37, 42, 46, 48, 49) + 3 PORT (9, 13, 51) + 32 UNDECIDABLE = 61.

### Row details

**D6 (`ui/minimap_draw.go:196`).**

The border record has a zero world rect:
- 0x71B6A0 allocates the minimap records with `memset(.., 0, n*0x20)`.
- It fills the world rect +0xF/+0x13/+0x17/+0x1B only for tile records (`+0x1F == 0`).
- A name containing 'b' (`z<n>b`) sets `+0x1F = 1` and keeps the rect (0,0,0,0).

0x7141A0 then runs that record through the tile transform:
- cx = `ftol(tw * (HX - x1) / (int)(x2 - x1))` (dis 0x7142AD-0x7142DB: `fildl 0xF; fsubrs; fmulp; fidivl (0x17-0xF)`).
- cy is the same on y (dis 0x7142FA-0x714328).

With the zero rect:
- The division is by integer 0, which gives ±inf (or NaN when HX is 0).
- `__ftol` returns 0x80000000.
- `movswl %ax` keeps the low 16 bits, so 0.

So cx = cy = 0 for every hero position. The window is then u4 = u5 = -100 and u6 = u7 = 99. The crop takes source (0,0)-(99,99) of the border sprite. Rotation 0 places it at (L - u4, 10 - u5) = (W-211+100, 110) = (W-111, 110). That is the panel's lower-right quadrant, top-left at the panel centre. Other rotations use the same table as the tiles (FACTS l.804).

The border sprites are 200x200, for example S2L1W z1b src (766,0)-(965,199).

Go: draw the border as the 100x100 top-left source block at the panel centre (rotated like a tile), not the whole sprite at the panel origin. The 8 neighbours of the border case follow the same tile path.

**D12 (`animation/rebase.go:141`).**

At start-up, 0x447150 copies V3D_SSE.DLL (or V3D_87.DLL) over V3D_87.DLL. Both shipped DLLs export:
- `matrix_inverse(D3DMATRIX&, D3DMATRIX&)` at 0x1000103C, which jumps to 0x10001FD0;
- the one-argument form at 0x10001041, which jumps to 0x10001F20.

Both are debug builds. Their prologues fill the 0xC0-byte frame with 0xCCCCCCCC (`rep stosl`). Then:
1. The input is copied to a temp (0x10002700, a 64-byte copy).
2. The result temp at -0x80 is "constructed" by 0x10001FA0, which writes nothing.
3. `D3DXMatrixInverse(&tmp, NULL, &in)` is called (0x1000339D).
4. The 16 dwords are copied to the output unconditionally (`rep movsl`).

Inside 0x1000339D:
- The determinant is computed and `1/det` is stored as a float.
- `_finite` 0x10006D10 tests the exponent for 0x7FF0.
- If 1/det is not finite, it returns without writing the output (dis 0x1000367F-0x10003699).

So a singular matrix, or any det whose float reciprocal overflows, yields **all 16 elements = bit pattern 0xCCCCCCCC = -107374176.0f**. It does not yield the identity. v3d_sse.dll has the same wrapper (dis 0x10001FD0..0x1000200C identical).

Go: on a singular input, return a matrix with every element `math.Float32frombits(0xCCCCCCCC)`.

**D16 (`rendering/particle_sim.go:73`).**

POSITION is parsed and stored:
- 0x677F00 token 0x17 reads it.
- 0x67CDF0 parses `XYZ(a, b, c)` as three 2-dword scalars.
- 0x67AD10 stores the 6 dwords at def +0x2C..+0x43.

No reader was found by offset in any of these:
- the step 0x675E90, the update 0x67F380, the spawn 0x681070 and the quad draw 0x67FAF0. In 0x67FAF0, `param_4 + 0x30` is the D3DMATRIX translation, not the def.
- the emitter init 0x41A740 and 0x41A930, or the def-share code 0x679300. The 0x679300 decompile is truncated.
- an all-dump grep for `+0x6C) + 0x2C..0x40`.

So whether POSITION is added, or ignored, is open. Settle with a read watchpoint on def +0x30 of a pscript whose POSITION is non-zero (for example (0,0,150)) while it spawns, or by reading 0x679300 in full disassembly.

**D32 (`engine/mount_play.go:244`).**

0x7C7AB0 case 0x51 / 0x52 runs when the clip ends (remaining == 0):
1. 0x6AD980(body +0x5C, 0).
2. `p = unit pos`, `s = body matrix row 2 (+0x8C → +0x10/+0x14/+0x18)`, scaled by 30.0 (0x41F00000).
   - Case 0x51: `p += s` (0x60CDC0).
   - Case 0x52: `p -= s` (0x60CE20).
   - Then set the position (0x4FEDF0).
3. Set the heading through 0x4FF870 and 0x50ABD0 (degrees = rad / 0.017453292):
   - case 0x51: heading = heading − π/2;
   - case 0x52: heading = heading − 3π/2.
   - π = DAT_A3CB6C = `atan(1.0) * 4.0`, from 0x4F4F10 (0x7B2184 contains `fpatan`) and the double 4.0 at 0x9CF788.
4. Collision shape from the unit type: kind +0x1C3 → body +0xB8.
   - kind 1: +0x1C7..+0x1D3 → +0xBC..+0xC8.
   - kind 2: 6 dwords +0x1D7 → +0xCC.
   - kind 3: 5 dwords +0x1EF → +0xE4.
5. +0x1EB = 1.
6. Control scheme 3 → 0x436190(1). +0x319 → 0x42CF20(1).
7. Alive → 0x508B90(0,1) (idle). Dead → 0x501190(0x2A,0,1).
8. Clip restart 0x504010 / 0x4FF9F0. +0x1AB = 0, +0x101 = 1.

Go: keep the hero on the horse's spot during the clip. At the clip end, shift it 30 units along the body's row-2 axis (+ for 0x51, − for 0x52) and apply the heading change.

**D48 (`engine/render_lightning.go:94`).**

The shelter test in 0x68A170 (l.63-82):
- It walks the place list count..1 (0x456C70). A place counts when it is valid (0x456CA0 == 0) and its byte +4 == 4.
- If place +0x36 (HD) != 0, the hero position is moved into place space by `inverse(Rz(HD) · T(+0x2A))` (0x60BC50, 0x60C360, matrix_inverse).
- Then 0x60D5F0 tests the box.
- Any hit clears the "not sheltered" flag.

Place kind 4 is the place type string UMBRELLA (0x55A090: VILLAGE 1, TOWN 2, CASTLE 3, UMBRELLA 4; strings 0x9D8460/58/50/44).

Shipped data: `PLACE_SCALE:umbrella` appears in 21 `.pla` files, 167 lines in total (S2L1_2 6, S3L1_1 13, S4L1_1/2/3/4 11, S5L1_1/4/5/8/9/10 83, S6L1_1/2/3/5/6/7 30, S7L1_1/2/5 24). Example: S2L1_2 "Place 22", (6865.37, 2363.29, 690), HD 79, 462×347×500.

Go: parse PLACE_SCALE umbrella as kind 4, and gate the rain, snow and lightning on the hero being outside every such place box (with the 0x55A090 box: HD 0 is world, HD != 0 is local, i53). The same applies to the [PORT] note at particles_hooks.go:282.

**D49 (`engine/particles.go:251`).**

0x5ABE30 spawns each effect with 0x41BAF0(sys, id, &zero, &zero, follow, yaw, delay, dur). The push order is dis 0x5AC00A-0x5AC02A (loop) and 0x5AC059-0x5AC083 (one-shot).

| Branch | follow | yaw | delay | dur |
|---|---|---|---|---|
| Looping clip (anim +0x50 != 0) | effect byte +0x3B | 0 | 0 | 0 |
| One-shot | effect byte +0x3B | 0 | t = ftol(effect time − clip +0x38) | t + 5000 (0x1388) |

In the looping branch the emitter handle is also stored at anim +0x3C, and the attach state is 2.

The +0x3B byte is the AM2 file's 59th record byte (loader 0x5B5350 l.109: `read(rec + 0x3B, 1)`). Go `AM2Effect.Flag` / `ScheduledEffect.Flag` already holds it. Shipped values in all `*.am2`: 1 ×96, 0 ×6, 2 ×2, 4 ×2.

Go:
- Pass `e.Flag` as the follow byte (non-zero = emitter-local particles, via 0x5AC6A0 / 0x5AC310 in 0x41A740).
- Keep yaw 0.
- Looping clips start their emitters with delay 0. The current code passes `e.DelayMs` for both kinds.

## Q2. Data-only UNDECIDABLE rows

Rows settled by reading shipped files:

| Row | Data read | Result |
|---|---|---|
| 12 `rebase.go:141` (i56 r4) | `v3d_87.dll`, `v3d_sse.dll` | WRONG: 0xCCCCCCCC fill (D12). |
| 6 `minimap_draw.go:196` (i52) | `INTERFAC.SET` S*L1W tables plus code 0x71B6A0 | WRONG (D6). The i52 pointer to MINIINFO WORLD_* was wrong: the border's rect is zero by memset, and MINIINFO in the shipped INTERFAC.SET holds only DEMO rows. |
| 29 `movies.go:119` (i52) | install tree, `.txr`, `.res`, `INTERFAC.SET` | CONFIRMED [S]. |
| 46 `audio_play.go:259` (i51) | `*w.wor` (CreateWater in S2/S4/S5/S6) plus the reader code | WRONG [C]: .wor water is loaded into the same list 0xA527C8. |
| 48 `render_lightning.go:94` (i51) | `*.pla` | WRONG: 167 umbrella places (D48). |
| Q3b (D6 of i56) | `Resource/GAMEPLAY.RES` | ARW_MXD 0, ARW_AV 0, ARW_GL 0, ARW_M 1.0. |
| Q3c | `map/**/*.pfd` | terrain polygon z (below). |

Remaining UNDECIDABLE rows and what would settle them:
- The run-time rows are 5, 11, 14, 17, 18, 19, 31, 36, 38, 40, 43, 47, 53, 55, 56, 57, 58-61. They need a running original.
- Row 44 needs a heap dump of the skill table: the junk entry is read before a heap array.
- Rows 16, 23/52, 24, 26, 27, 33, 34, 41, 50 and 54 are questions in unread code (or run-time order). Each row's own cell names the read or capture that settles it.

## Q3. Implementer-found report errors

### (a) i56 D37: "kind 0xB = LADDER, not talk"

Two different enums are both called "kind 0xB".

**Item class 0xB is LADDER: implementer CONFIRMED [C].**
- 0x49EA90 l.221-224 tests `*type == 0xB` (T+0 = STD.SET ITEMCLASS index, 11 = LADDER; FACTS i53) and sets item +0x7E = 0x200.
- i56 D37's "category 0xB" therefore means ladders, not gates.
- Gates get 0x200 unconditionally too, from the GATE class init 0x48C360 (`+0x7E = 0x200`, l.17). It is reached through the gate vtable 0x9D388C slot 2 (0x9D3894 → thunk 0x409269), which the factory calls as `(*vtbl+8)(type)`.

Correct rule for save record +0x7B (= object +0x7F) at creation:
- 2 for every GATE (class 1), every LADDER (class 11) and every box whose type has OpenWithInteract (0x489FB0);
- otherwise 0.

Later writers: script `set_item_can_interact_flag` (0x65E930) and the load reset 0x485450. The Mission2-AutoSave zeros on nation gates still need a write watchpoint on gate +0x7E during the S2 load (i56 D37).

**RTS right-click kind 0xB is still talk [C].**
- 0x44AC60 l.410-424 picks it when: target short +0x2E9 != 0 (the "talkable" flag, as in 0x46C1F0), exactly one selected leader who is the controlled hero, alive, and |target − hero| <= 100.0.
- 0x452720 posts interaction event 0x200 sub 1 (row 20).
- No ladder is involved.

### (b) i56 D6: "0x4945C0 is the family solve; crossbow always SHTIDLE"

**0x4945C0 is the family solve: CONFIRMED [C].** 0x4945C0(out, from, to, family) switches on the family and calls the ballistic solver 0x496D40 with that family's GAMEPLAY.RES globals, which 0x5525B0 loads. For family 0 these are ARW_M → A39DAC, ARW_MXD → A39D74, ARW_MND → A39D84, ARW_AV → A39D5C and ARW_GL → A39CFC, with floor 0. i56 D6's "dir = target − origin" is WRONG.

In case 0x32 the family argument is the constant 0 (`pushl $0x0` at 0x7C8B2F). Case 0x30 passes 1.

**"Always SHTIDLE": CONFIRMED [C], for every non-hero shooter, not only crossbows.** The shipped GAMEPLAY.RES has `[ARW_MXD]0`, `[ARW_AV]0`, `[ARW_GL]0`, `[ARW_M]1.0`. 0x496D40 has no zero guard on these:
1. The clamp is a plain compare (dis 0x496DC7-0x496DD2: `flds dist; fcomps MXD; test ah,0x41; jne`). Any dist > 0 is clamped onto the origin, so to = from and dist = 0.
2. `t = 0 / AV` and then each component `0 / t` gives NaN (masked invalid).
3. The loop test `local_34 < local_40` (dis 0x496FA4-0x496FAF: `fcomps; test ah,1; je exit`) takes NaN as "less", so the loop runs once: t = 0.3, the components are 0 (GL 0, zero offset), and the D3DX normalise of a zero vector gives zero. Then 0 < floor (-1.5, since the horizontal distance 0 < 800.0 gives 1.5·0/800 − 1.5) is false and the loop exits.
4. The output is (0,0,0) × ARW_M × 1000 = 0. (If the normalise kept NaN, the result is the same below.)

In 0x7C7AB0, `fcomps 0.1 (0x9D5340); fnstsw; test ah, 1; je SHTIDLEH` (dis 0x7C8BB4-0x7C8BC5): z = 0 (or NaN) sets C0, so the branch falls to SHTIDLE 0x36. When the vector is not computed (hero, invalid target or no hand item) it is zero too.

Go: SHTIDLE 0x36 is the only outcome of case 0x32 with shipped data. Drop shotHigh there, or keep it behind the exact NaN-producing solve.

### (c) i55 Q3: does the ±17 z box miss terrain polygons with box z = 0?

**Is z boxed? Yes [C].**
- 0x6752C0 tests all three axes: `(nmin <= q0 <= nmax) || (q0 <= nmin <= q1)` on x (+0x10/+0x1C), y (+0x14/+0x20) and z (+0x18/+0x24).
- 0x66C020 builds q0.z = ftol(z − 17) and q1.z = ftol(z + 17) (i55 Q3).

**Are terrain polygon boxes at z = 0? Yes [C code + data].**
- The PFD loader 0x670980 reads the file box into poly +8..+0x1C, then calls 0x663CB0, which rebuilds the box from the point list (min/max of point x, y, z).
- In all shipped `map/**/*.pfd`, flag-0 polygons have every point at z = 0 in 23,918 of 24,849 cases.
- Flag-1 polygons have real z (10,257 of 10,340 have non-zero z).

So 0x66C020 finds a terrain polygon only when the query z is within 17 of 0. Its only caller, the path request 0x66CB40, falls back to 0x66C710 (NearestPolygon, no box).

The implementer is right. The nav.go:429 [PORT] (z not boxed, because Go's FindPolygon also stands in for the body polygon) is a justified deviation. A 1:1 FindPolygon would box z and leave the fallback to the callers.

### (d) h4-rts 3.4: kind 6 = crew assignment via +0x38C

**CONFIRMED [C].** 0x44AC60 l.432-458: `local_1c4[0x1C6]` with `short*` indexing is target +0x38C. Then:
- either crew row (0x50D550(1) / (2)) is not full;
- the selection holds a live squadless (0x44A660 == 0) unit whose type +0x3B is one of the three 0x5270B0 light-infantry codes.

The 0x44F750 crew branch gives task 15. As i56 Q4 says, h4-rts 3.4's "squad" reading is wrong for kind 6.

## Q4. [PORT] spot audit (25 of 96)

Chosen for AI, combat, movement and script impact. "OK" means the original has no equivalent rule, or the tag already states it. **Hides rule** means a decidable original rule sits behind a tag that says "no counterpart", "never" or "not read".

| # | tag | verdict |
|---|---|---|
| 1 | input/rts.go:421 (ground ray misses → unit feet) | OK: port ray artefact. |
| 2 | world/unit_track.go:198 (re-parent 0x4892D0 not modelled) | OK: rule stated (i56 r49). |
| 3 | world/nav.go:429 (z not boxed) | OK: justified (Q3c). |
| 4 | gameplay/script/builtins_units.go:1832 (no MessageName → Name) | OK: the original passes a null +0x18 to 0x5A6660 (undefined). |
| 5 | gameplay/script/builtins_world.go:1509 (missing track → 0) | OK: garbage record in the original. |
| 6 | gameplay/structure/set.go:700 (delete in the same pass) | OK: frame-independence choice; rule stated. |
| 7 | engine/rts_world.go:97 (refusal voices not played) | OK: rule stated. |
| 8 | engine/rts_world.go:124 (over capacity refuses) | OK: rule stated (0x4DE530 dialog). |
| 9 | engine/rts_world.go:176 (crew eviction not modelled) | OK: rule stated (i56 Q4). |
| 10 | engine/destructible.go:133 (keg box test, stop, +0x82) | OK: rules stated (i56 D12). |
| 11 | engine/ai_search.go:630 (body polygon by FindPolygon) | OK: stand-in; +0x212 always matches (i55). |
| 12 | engine/bow_aim.go:365 (crosshair re-stamp) | OK: rule stated. |
| 13 | engine/ground_pickup.go:49 (nation test 0x41B3F0()+2 taken as passed) | **Hides rule**: 0x49DA30 scans only when `0x41B3F0()+2 == unit nation` (FACTS i51 ground pickup). Go: gate the scan on that nation match instead of passing it. |
| 14 | engine/interact_play.go:192 (cell walk over every unit) | OK: rule stated. |
| 15 | engine/hud_hold.go:82 (RTS moves are not tasks) | OK: port data model. |
| 16 | engine/play.go:861 (kind 10 large weapon "task site was not read") | **Hides rule** [C]: 0x440B30 `case 10` (l.622-700) gives no task and no walk. For item +0x494 (alive, class 3 with +0x79 != 0 and crew +0x91 alive): take the first selected unit with a squad (0x452570 → 0x44A660 != 0). If its nation +2 == item owner nation (+0x6D → +0x26), item +0x97 == 1, distance to the item point (+0x6D +0x2A) <= 512.0 (0x9CFCC8) and level +0x104 > 3, set mode +0x7D = 10, A48959 = unit, A48955 = item and open the weapon control UI 0x6C0310(1). With no squad unit, the leader (*this) is tested the same way without the distance test, and A48959 = 0. Item class 0x10 has a parallel branch (l.668+). Go: kind 10 enters siege-weapon control, not a walk. |
| 17 | engine/mount_play.go:33 (rider snaps on at once) | **Hides rule**, partly. At the mount clip end (0x7C7AB0 case 0x4F/0x50) the rider takes the mount's heading (0x4FF850 of +0xF1 → 0x4FF870 / 0x50ABD0), sets +0xF5 = 1 and idles. When the snap happens is still unread (0x4FC220). |
| 18 | engine/particles_hooks.go:282 (shelter "never sheltered") | **Hides rule**: reachable. There are 167 UMBRELLA places (D48). |
| 19 | engine/combat_kill.go:532 (dismount side placement not modelled) | **Hides rule**, now decided: 0x51/0x52 clip, then the 30-unit side shift and heading change at clip end (D32). |
| 20 | engine/unit_ghost.go:35 (bodies never block each other) | **Hides rule**: 0x6A31D0 overlap by collision kind +0xB8 (1 sphere, 2 box, 3 cylinder; i51 r42). Units do block in the original. |
| 21 | engine/combat_play.go:1378 (missing hit script) | OK: garbage read in the original. |
| 22 | engine/units_world.go:87 (script-side search: no line of sight) | **Hides rule**: 0x54B480 uses 0x560D80 behind searcher +0x339 (i56 Q2, row 22). The port has it in search_los.go. |
| 23 | engine/ai_exec_t3.go:384 (no move after the no-slot stop) | OK: rule stated. |
| 24 | engine/ai_play.go:1394 (script task one tick behind) | OK: tick-order artefact. |
| 25 | engine/search_los.go:24 (every stage quad) | OK: one loaded stage = the searcher's sector quads. |

## Conflicts with earlier docs

- **i56 D37:** "category 0xB" is LADDER. Gates get 0x200 from the gate init 0x48C360 (Q3a).
- **i56 D6:** the aim direction is the family-0 ARW solve (NaN with shipped data), not target − origin (Q3b).
- **i56 D39 / row 39:** +0x370 is settled as set (row 1).
- **i56 row 4 / rebase.go:** singular → 0xCCCCCCCC, not undecidable (D12).
- **i52 row 52 (minimap border):** the rect is not MINIINFO data. It is zero, so the border is drawn from the panel centre (D6).
- **i51 rows 38 and 93:** settled (rows 46 and 48).
- **facility_screens.go comment below row 39** ("one key reaches both [S]") is contradicted. 0x6BF630 returns 1 whenever the barrack is open and 0x44CF80(+0x35) passes. 0x52F930 then returns before the workshop 0x6EC480, so the workshop gets no input that frame.
- **saveload.go:193 (Next clamp, unmarked)** has the same wrap error as row 8.
