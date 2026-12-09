# Remaining Go integration and research

Workflow (query the text dump first, `FACTS.md` grep-first): see `docs/ghidra/README.md`.

The [question register](../10-unresolved-questions.md) tracks 108 questions, with 72 resolved, 17 mostly resolved, 2 in progress and 17 open (counts recomputed by script after i5-i7 and M10).
G = closable by more Ghidra reading (targets known); RT = needs a runtime capture/test of the original; GO = Go-side work (the spec already exists in the g/h reports).
i1/i2 settled: knock-down stand-up (Q2.26: decrement in `0x7C7AB0`), mounted control (horse 5/10 m/s), modal handler = ladder, `hero+0x213` = jump, K Shift-centre ease (40 deg/call), initial FPS pitch 0.0, J pad maths, `.map` loader/format (Q3.21/Q3.5), RTS exit triggers, edge scroll formula, formation `ceil(sqrt n)`, `this+0xED` = 700.0, UI geometry of the F1 card/inventory/message log/objective menu/victory/workshop/load menu. Go ports of these landed in commit 1abe514.
i3/i4 settled (2026-12-09): `exit` in an include ends only the include pass, scenario flag banks (32-bit, 1-based, setters return 1, 4-dword backup), `random_number` formula/RNG, the 11 blocking FUNC predicates and `give_order` completion, edge-scroll corner angle (-53.13 deg), RTS groups persist, damage chain (k1 = 10/11, pierce 0/20/40, weapon P+S), block (0x2B/0x2D, no roll), knock-back force (F/600 m/s), melee hit window (one event at StartTime), hostility `0x4B6860`, hero combo window, `search_for_unit` filter incl. `K`. Go M9 combat landed in 0cc3b1f/4c08ad4.
i5/i6/i7 settled (2026-12-09): the main loop (clock seeding, limiter remainder, event pump, speed-0 pause, real and scaled dt; Go D1-D5 fixed), the i6 script audit (Q4.15 hostility byte, `is_died`, `get_distance`/`get_rotation`, count timers, inventory removal quantity, place/item/region offsets) and the original audio system (OpenAL linear-clamped model, 12 slots with steal-farthest, `0x50DB80` action sounds incl. footsteps, stage `.stg` sound triggers, voice RES `0x4001+`, music director and options). Corrections: `0x41B640` spawns particle emitters, not sounds; `set_dialog_voice` is built-in 322 (321 is `dialog_text`). Go: M10 in `internal/audio` (gaps Q1.18-Q1.22).
Wave 2 settled: the controller (Q2.20, Q2.15, Q2.30), arrow/ground/turn/footprint (Q2.21-Q2.23, Q3.25), AI families and think intervals (Q4.10-Q4.12), RTS camera/FOV/selection/orders (Q2.24/Q2.25, Q2.13), saves sections 6/8/12 and residue (Q3.22-Q3.24), AM2 effects and MDA (Q3.19/Q3.20), mount socket (none), Gryphon ring (inert), `^` pow, options widgets and Esc/pause (Q1.16/Q1.17, Q4.8/Q4.14), render passes (Q5.7/Q5.8, Q5.1 both paths).

## A. Go-side work (highest impact now; specs exist)
1. **M8b scenario integration.** The unit and world registries and engine hosts exist. See [S08 §9](../subsystems/S08-scenario-scripting.md#9-go-status) for the provisional behavior inventory, remaining handlers and test scope.
2. **Pause and live consumers.** `SetPaused` and the default variable-step loop are implemented. World handlers need to honor pause. Script-side gate, wall, inventory, territory and barracks state needs gameplay consumers.
3. **Combat and unit search.** See Q4.16–Q4.23 for combo scaling, knock-back, AI chance and the extended target search adapter.
4. **Engine wiring.** Mounted paths, jump state, pad polling, RTS exit animation, remaining effects and terrain integration.
5. **Audio (M10 landed 2026-12-09) and UI.** Audio gaps: wire footstep terrain/water/rain and church/city inputs from `world` (Q1.18), ranged `0x33/0x38` gate (Q1.20), media-stream player for movies. UI (M11) has its own subsystem and roadmap entries.

## B. Ghidra leftovers (ranked)
0. **Combat items (Q4.16–Q4.18):** knock-back direction, energy-attack events, citizen flee and the target mask. Q4.15 is resolved by [i6](i6-script-audit.md).
1. **Minimap window extents (Q3.21 remainder):** `minires+0x21/0x25/0x29/0x2D` (world units per window at zoom 0/1), computed in `0x71B6A0` from the INTERFAC tile resources (world size / tile counts), plus zone origins `zone+0x44/+0x48` (G).
2. **`.map` trailing flag bytes (Q3.21 remainder):** the prefixed reader would consume 3 bytes per flag but files hold 2; confirm `flag0/flag1` semantics and the `*w.map` 162-byte layout with the reader (G, low).
3. **Q4.13 / Q4.9 UI coordinates:** about 14 interfaces still raw (attack combo right panel `0x6EF9E0`, upgrade, kill, letter, intro/ending/credits, help box, military balance, strategic command, RTS command-bar icons `0x44A690/0x44A430`); fonts remain runtime handles. M11.
4. **Mounted/horse leftovers (i1):** exact force line of the capped servo `0x6A45A0`, `DAT_00A3CCE4` stop-skid probability, `TURN_ANG` use on the horse, KNOCKDN clips being non-looping (assumed), `rand(FELL_DUR)` range (assumed 0..FELL_DUR-1) (G/RT).
5. **Render leftovers (Q5.7):** full-screen fade / damage-tint quad (probably `0x632A70` RS 3 [H]), grass materials (model materials, no dedicated state [S]), selection indicator materials (`model\select*.SMO`: readable with `internal/format/mesh`), per-widget RS of the ~80 `0x633500` UI call sites, fog-colour scatter formula constants, particle quad orientation (`FollowCamera`), lens-flare details. RT frame capture preferred. M2/M11.
6. **Physics leftovers (Q2.11/Q2.22):** jump launch duration D and `unit+0x237`, rest of `0x6A9570` wall slide, `dirVec` normalisation in `0x431480`, model-record writer (`this+0x58E`, Q3.25/Q3.17: where Go gets footprints).
7. **AI leftovers (Q2.2/Q4.10/Q4.11):** archer task handlers 6/8/13/17/19 and siege sub-handlers (diff line by line), citizen flee operand order, LARGE_WEAPON_PUSH slot geometry and `DAT_A3CC28/A3CC90` values, the `DAT_A58FA7 == 7` MARTINGOUGH scenario index.
8. **Saves (Q2.8/Q3.11):** audit sections 7/9/10/13 for stale bytes; bodies of news and throw-item records beyond the named offsets (news count is 0 in all samples). **Q4.5** padding bytes `+0x2A5..+0x2C3`. **Q1.16** meaning of the aux CONFIG toggles (low, kept at defaults). **Q1.17** polarity check of `+0x75` melee auto-target in its reader.

9. **Audio leftovers (Q1.18-Q1.22, i7 section 8):** the `TRIGGER_PLAY_AMB_SOUND` (`0x1000`) consumer, body-kind table `0x42D0A0 +0x118` behind the ranged `0x33/0x38` sound gate, any sound on the block branch of `0x5048B0`, ambience channel choices (`0x586xxx`), `set_attention_call_message_voice` / `set_music_side_environment_enable` handlers (G, low; listen test RT for the ambience rules).

## C. Not worth closing
Q1.3 (`fastflip.sys`), Q1.8 (public Seven Kingdoms code similarity), Q1.15 (launcher V3D install), Q3.18 (`S3L1_2.PLN` stale cache; delete-and-regenerate test if ever needed), Q5.6 (bone palette fallback, Go uses a 140-bone uniform block).

## Notes
- Open items (17) are Q1.3, Q1.8, Q1.15, Q1.18–Q1.22, Q3.18 and Q4.16–Q4.23. Q4.9 and Q4.13 are in progress.
- [i5](i5-loop-verify.md) records the loop audit. The default Go loop uses variable steps. Fixed 30 Hz remains available for capture and tests.
- Corrections that override older docs (S03, S05, S07, S09, S11, doc 06): see the corrections table at the top of `docs/10-unresolved-questions.md`; the subsystem docs S03, S07, S08, S09, S11 and doc 04 now carry the i1/i2 and M8a updates.
