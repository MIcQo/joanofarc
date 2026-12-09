# Remaining work after the wave-2 Ghidra pass (h1..h7)

Source of truth: `docs/10-unresolved-questions.md` (94 questions: **68 resolved, 17 mostly resolved, 3 in progress, 6 open**).
G = closable by more Ghidra reading (targets known); RT = needs a runtime capture/test of the original; GO = Go-side work (the spec already exists in the g/h reports).
Wave 2 settled: the controller (Q2.20, Q2.15, Q2.30), arrow/ground/turn/footprint (Q2.21-Q2.23, Q3.25), AI families and think intervals (Q4.10-Q4.12), RTS camera/FOV/selection/orders (Q2.24/Q2.25, Q2.13), saves sections 6/8/12 and residue (Q3.22-Q3.24), AM2 effects and MDA (Q3.19/Q3.20), mount socket (none), Gryphon ring (inert), `^` pow, options widgets and Esc/pause (Q1.16/Q1.17, Q4.8/Q4.14), render passes (Q5.7/Q5.8, Q5.1 both paths).

## A. Go-side work (highest impact now; specs exist)
1. **Make the original 500 fps loop the default** (Q1.6: `sys+0x18` is always 1; variable timestep, input step once per rendered frame). Today `Config.HighFPSLimit` / `OriginalLoop` is opt-in and Go keeps a 30 Hz tick; the exact mouse look (whole degrees per rendered frame, no carry, Q2.15/Q2.30) only matches at the original frame rate.
2. **Wire into `internal/engine`:** `internal/ai` (think cadence `0x49D810`, order queue, per-type handlers; all tested only with fakes), RTS transitions (`rts.cm` entry/exit tracks, hero `+0x102`), AM2 effect scheduling (`animation/effects.go`), ground physics (`physics/ground.go`: snap, gravity, knock-back slot), knock-back, model footprints from level data.
3. **Hero `ENERGY_PT` costs** (Q2.27: heavy "B" chain and RUSH, `epConsume` formula, h3 §4) are not in `internal/rules` yet.
4. **Script VM (M8)** per g1 (cursor-resumed AST, WAIT predicates, `^` pow, 407 built-ins) and **UI (M11)** per g8/h5 (options pages with exact CFG offsets and live apply, hotkey page dispatcher, Esc rules, 48 px mission shift, pause = speed 0): both packages are unwritten. Audio (M10) also unwritten (g9 spec).
5. J (pad) scheme and mounted controller are not ported; range-mode look (`0x42BCD0`) check.

## B. Ghidra leftovers (ranked)
1. **Q2.26 stand-up trigger after knock-down** (G, then RT4.1). Not found: `+0x1D1` has no decrement. Next leads: the six table-driven `0x501190` calls at `0x52DC5B..0x52DE38` (table object `0xA47C08`) and the guards of `0x52DAA0`; the `+0x2F5` animation-state object (`0x6AF370`) next-clip chain; default of `unit+0x102` for ordinary AI units. Go uses the safe approximation (get-up = end of the KNOCKDN clip).
2. **Mounted movement/attacks `0x43C5C0` and mounted look `0x43F000` wiring, modal handler `0x42D270`** (G). M3/M9.
3. **`hero+0x213 == 1` meaning** (blocks input; heading eases <= 30 deg/call in `0x4352F0`), **K Shift-centre ease `0x4384E0`** (step 40.0 per call?, when `ctl+0x74` leaves state 1), **initial FPS camera pitch** (who initialises slot-0 `v_dir`), `0x42D690` alt-gait flag, `0x5045F0` heroVal (G).
4. **RTS leftovers (Q2.24/Q2.25):** the trigger that sets `this+0xF5 = 2` (RTS exit), edge-scroll direction angle (`*3.0`, per-edge constants) and speed persistence, formation column count (`ftol(sqrt n)` vs ceil for 2 units; one RT check), init of `this+0xED`, command-bar icons `0x44A690/0x44A430`, `rts_aim` `0x4404C0`, minimap click `0x717240` (G).
5. **Q3.21 `.map` loader and units** (Q3.5): loader not found; likely via the script-VM handler of id `0x17A`; x/y world units [S], `v` unknown; 162-byte `*w.map` layout. M11.
6. **Q4.13 / Q4.9 UI coordinates: interpret the ~28 interfaces** whose raw rows are only in the h5 appendix (scenario start/end, victory/ending/credits/intro, message log, upgrade, kill, letter, workshop, inventory, unit_attribute detail, attack combo, military balance, RTS icons, help box). M11.
7. **Render leftovers (Q5.7):** full-screen fade / damage-tint quad (probably `0x632A70` RS 3 [H]), grass materials (model materials, no dedicated state [S]), selection indicator materials (`model\select*.SMO`: readable with `internal/format/mesh`), per-widget RS of the ~80 `0x633500` UI call sites, fog-colour scatter formula constants, particle quad orientation (`FollowCamera`), lens-flare details. RT frame capture preferred. M2/M11.
8. **Physics leftovers (Q2.11/Q2.22):** jump launch duration D and `unit+0x237`, rest of `0x6A9570` wall slide, `dirVec` normalisation in `0x431480`, model-record writer (`this+0x58E`, Q3.25/Q3.17: where Go gets footprints).
9. **AI leftovers (Q2.2/Q4.10/Q4.11):** archer task handlers 6/8/13/17/19 and siege sub-handlers (diff line by line), citizen flee operand order, filter letter `K`, LARGE_WEAPON_PUSH slot geometry and `DAT_A3CC28/A3CC90` values, the `DAT_A58FA7 == 7` MARTINGOUGH scenario index.
10. **Saves (Q2.8/Q3.11):** audit sections 7/9/10/13 for stale bytes; bodies of news and throw-item records beyond the named offsets (news count is 0 in all samples). **Q4.5** padding bytes `+0x2A5..+0x2C3`. **Q1.16** meaning of the aux CONFIG toggles (low, kept at defaults). **Q1.17** polarity check of `+0x75` melee auto-target in its reader.
11. **Q3.5** keep in progress until Q3.21 closes.

## C. Not worth closing
Q1.3 (`fastflip.sys`), Q1.8 (public Seven Kingdoms code similarity), Q1.15 (launcher V3D install), Q3.18 (`S3L1_2.PLN` stale cache; delete-and-regenerate test if ever needed), Q5.6 (bone palette fallback, Go uses a 140-bone uniform block).

## Notes
- Open triage items (6): Q1.3, Q1.8, Q1.15, Q2.26, Q3.18, Q3.21; in progress (3): Q3.5, Q4.9, Q4.13.
- Go regression of 2026-12-09 is closed: drift is opt-in (`Camera.StrafeDrift`, K/J only), default Sens is now 0.0 (h1), mouse look carries the remainder at the 30 Hz tick (`Sampler.RoundLook`, deliberate softening; exact 1:1 needs item A1).
- Corrections that override older docs (S03, S05, S07, S09, S11, doc 06): see the corrections table at the top of `docs/10-unresolved-questions.md`; the subsystem docs themselves have not been updated for wave 2.
