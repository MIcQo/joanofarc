# i30 - gaps between the docs and the decompiled joan.exe (2026-12-11)

Method: every address cited anywhere in `docs/` was mapped to its function in the text dump. Docs cite 2,128 of 12,492 real functions (49.6% of code bytes; `0x760000+` is library code: zlib, libpng, D3DX, CRT). The 618 uncited functions of 400 bytes or more below `0x760000` were triaged per address range, and the weak (non-`C`) lines of `FACTS.md` were re-verified. Facts from these reports are not yet merged into `FACTS.md` or doc 10.

| Part | Scope | Result |
|---|---|---|
| [i30a](i30a-gaps-401000-4a0000.md) | `0x401000-0x4A0000`, 122 functions | 47 gaps (8 high), 2 wrong, 30 covered, 43 irrelevant |
| [i30b](i30b-gaps-4a0000-560000.md) | `0x4A0000-0x560000`, 87 functions | 11 top gaps, 2 wrong, about 25 dormant nation/diplomacy/plasma leftovers |
| [i30c](i30c-gaps-560000-690000.md) | `0x560000-0x690000`, 255 functions | 10 top gaps, 1 wrong |
| [i30d](i30d-gaps-690000-760000.md) | `0x690000-0x760000`, 154 functions | 41 gaps, 73 covered, 40 irrelevant |
| [i30e](i30e-weak-facts-recheck.md) | weak `FACTS.md` lines and a 40-line sample of plain `C` lines | 6 refuted, 26 confirmed, 44 not attempted |

## Docs wrong (fix first)
- Path turning is not instant (`FACTS.md` line 219, Go `movement.go`): `0x52DAA0` only sets the desired heading `+0x1E`; `0x4F2190` eases the body heading `+0x1A` and the AI skips the move while turning (i30b G2).
- Unit `+0x2A` is a last-tick stamp and `+0x1A` the heading, not padding (`FACTS.md` line 308; i30b).
- Camera-track position is a cubic Hermite with Catmull-Rom tangents (`0x427D90`, `0x429A60`), not linear (S03 line 61, i26 section 3; i30a).
- Waypoint arrival radius: foot units use `REACH_DT` x1; x5/x10 apply only to mounted, class 8 or size >= 2 (`FACTS.md` line 212; i30e R1).
- `RTS_MOVE_TO` end gate is a height check `abs(trunc(p3 - unit.z)) <= 30` (line 246; i30e R2).
- Type-2 task table omits tasks 11/12/14 (line 243; i30e R5). AI attack chance increment and its `0x4000` path (line 325; i30e R6). `INVC_DUR` gate offset is `+0x104` (line 283; i30e R4). Citizen flee sin/cos are swapped in the doc; Go is already right (line 272).
- MDA vec3 #3/#4 are position/normal deltas of the weighted morph used by lip-sync, not unused (S05 line 77; i30c).
- `0x46A040` is mislabelled in i24 line 88 (workshop queue; i30a). Minimap other-unit markers are RTS-only (i9 line 126 misleading; i30d).
- `0x690000-0x6B8000` is a collision library, not `videocap`; the lens-flare attribution of `0x66xxxx-0x68xxxx` is also wrong (particles, slash trail).

## Undocumented behaviour (high)
- Destructible structures: HP, damage levels, model swap, tower fire below 50%, who may damage what (gate melee only LAHIRE x3 or battering ram, walls siege only), `dmg = power*0.5` (i30a 1, i30b G1). Go has none.
- Fog of war: 200x200 vision mask (`0x70EC50`), `VISION_R` 2000, dims the minimap, gates markers, hides hostile models in RTS mode (i30d G1).
- Melee auto-target: range 150, front half, minimum perpendicular distance, snaps heading and camera yaw (i30a 3).
- Buy screen drag and drop; grid origins (256,56)/(528,56) versus Go 257,57/528,57 (i30d G2).
- `.txr` formatter `%N{d,z,r,f,s,j,p,q,?}` with thousands grouping and `(n)` negatives; Go handles d/s/p only (i30c 1).
- Particle update and emission, translucent actors (camera occluders alpha 0x60), animation keys re-based to parent space for `.AM3`, sector secondary plane/actor fade 1450..3072 (i30c 2, 3, 9, 10).

## Undocumented behaviour (medium)
Gate state machine, breakable container drops, workshop queue (80 rows, 20 per type), garrison spawner [S], explosive chain r=200 (i30a); blocked-path detour, overhead HP bar and name, attention pop-up and portrait table, ladder offsets, interact search, lightning/cloud tuning (i30b); slash trail, edit box, scatter shader constants (i30c); barrack recruit, minimap gold/territory pings, projectile collision shapes, victory open, brief voice-over `MISSION_BRIEF_n`, remap category ranges (i30d).

## Strings in the executable that neither docs nor Go mention
`0x5525B0` 56 projectile parameters (`CAN_*`, `STC_*`, `STM_*`, `EXPL_*`); `0x454560` debug command prompt (`kill_all`, `unit_add_hp`, `enable_fog_of_war`); `0x494DC0` `TRIGGER_*` type names; `0x46E950`/`0x46E6B0` flock parameters; `0x63FF00-0x640BD0` script nodes `Reset`, `Speaker`, `Goto`, `Choice`; `0x73A320` siege help texts; `0x6B5900` credits backgrounds. Not yet triaged individually.

## Open
Collapse-time divisor `0x9D0338` reads 0; tower HP offset conflicts with the h3 class labels; i30b G5/G8/G10 partly [S]; minimap ping stamp writer and the sell path; collision shape offsets unverified against a model file; 44 weak `FACTS.md` lines (mostly UI, render, saves) not attempted.

## Follow-up reports
- [i28](i28-ui-fonts.md): UI font and colour audit (red text = DDS mask bug, 47 fonts).
- [i29](i29-inventory-card.md): F1 inventory and combo page.
- [i31](i31-gameplay-systems.md): destructible structures, fog of war, type-2 tasks, gates, garrison, workshop, detour.
- [i32](i32-ui-screens.md): missing screens, remaining `[H]` markers, inventory leftovers, minimap, banner.
- [i33](i33-string-features.md): features found only through strings (Q4.37).
- [i34](i34-ai-mounted-physics.md): AI, mounted and physics leftovers.
- [i35](i35-render-saves-audio.md): render, saves and audio leftovers, `.txr` grammar.
- [i36](i36-small-functions.md): triage of the small undocumented functions.
- [i37](i37-ui-remainder.md): UI remainder left open by i32.
- [i38](i38-weak-facts-remainder.md): the weak FACTS lines left over by i30e and i35.
- [i39](i39-saves-render-leftovers.md): saves and render leftovers of i35.
- [i40](i40-gameplay-leftovers.md): gameplay, AI and save leftovers of i31, i33, i34, i35, i37 and i39 (Q2.32, Q3.29).
- [i41](i41-ui-leftovers.md): strategic page, workshop mode 2, credits / ending / main menu re-read, the 56 skim-only functions of i36.
- [i42](i42-tiny-functions.md): triage of the 495 tiny undocumented functions.
