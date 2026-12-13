# i63 - research batch: RTS exit, weather end, save gaps, AI melee gap, arrow axis, i62 leftovers, hero switch

Sources: text dump (`dq.py`), raw disassembly (`dis.sh`), shipped `unit/recruit.res`, `map/**/*.pla` and `script/scenario/*.sce` (read-only). Earlier reports used: i2 2.2, h4 2.1-2.3, i13 1.1-1.3 and 2, i30a, i35 3.2, i39, i46, i51, i53, i55, i58 Q4/Q7, i62.
Tags: [C] read from code with constants resolved, [S] strongly supported, [H] inferred.

## Headlines (surprises first)

- **Rain and snow blend only the scattering block, never the lights.** `0x4C02B0` memsets the weather record (which includes its light count at `+0x36C`) and never writes the count again. The per-light loops therefore run 0 times. Only 8 scatter floats move toward the RAIN/SNOW stage: the scatter colour and Rayleigh/Mie/Inscattering/G/DistanceModifier. Light colours, light directions and the sun direction are untouched. The Go `lightAxpy` blends every field. [C]
- **The rain trigger slows the running day blend at once.** `0x4C02B0` writes the day record's rate `+0x328 = 1 - RainPercentage/100` (0.3 in shipped data) at the trigger. Go keeps weight 1 for a day blend already running. [C]
- **A save loaded mid-rain restarts the rain on the first world tick.** It gets a fresh `rand(180)+400` duration and a new 60-minute blend; only a cut-scene lock defers it. [C]
- **F11 hides labels; it does not freeze them.** F11 flips `+0x27`, and the driver then removes both the bar and the name from the scene (`0x522850`). The "freeze" case in i62 (only `+0x2B == 0`) never happens through F11. [C]
- **`set_main_character(x, 0)` is a no-op.** This is the only form the tactic scripts use mid-mission. Slot 1, used only in init blocks, never rebinds the follow-camera target (`camMgr+8`). The live hero switch is `0x432300`. [C]
- **The RTS exit "aim" track zooms out by 800.** Keys 1..4 of the `rts_aim`-based track use `cam_dist = current + 800`, not 800. It plays only when the camera pivot is more than 200 from the hero. The deinit track (1.6 s) then follows. No hero clip is played. [C]
- **AI melee has no gap closer.** Approach parks the unit 60..120 from the target. The swing is TURN + COMBO with no approach. The hit test is centre-to-centre in 3-D against `(Range + weaponRange)^2`. The original can miss from 120..150 too. [C]
- **The WORKSHOP `+0xF0` field is a worker count, not funds.** It holds up to 8 unit recnos at `+0xF2` (corrects i30a). The recruit row column N (`+0xB4`) is the required worker count. [C]

---

## Q1. RTS exit animation (0x4404C0, 0x447930, 0x4FEDB0, rts_aim)

**ANSWER.**
1. Gate [C]:
   - `0x4404C0(animate)` is reached only through `0x42DF50(1)`, i.e. the animated leave of mode 4 inside `0x42E040` (triggers: F2 toggle, hero death, `quit_rts_mode`; i2 2.1). `0x42DF50(0)` (load / teardown) exits at once.
   - Nothing plays when any of these hold: phase is already 4 (`0x447860`), `DAT_00A48CCC == 0` (no render camera), or `ctl+0x18 == 0` (no track player).
2. Order with `animate` [C]:
   - optional control switch to `ctl+0x1237` via `0x432300` (Q7);
   - the hero (`ctl[0]`): `+0x102 = 0`, `+0x23F = 0`, order queue interrupted, task block saved and cleared;
   - the hero's squad (`+0x33` list) has its orders and tasks cleared;
   - the body flag `0x6AF310(actor+0x5C)+4 = 0` (player body, as in `0x42F9C0`);
   - then the track build below; `+0xF5 = 2`, `DAT_00A5704D = 0`, selection cleared (`0x451430`).
3. Track 1, "aim" (built from template `rts_aim` into `rts_play`) [C]:
   - Pose source: the render camera pose (`0x6140A0`, 10 floats at cam+0xA0). `p[1..3]` is the pivot, `p[4]` yaw, `p[6]` rot, `p[7]` dist.
   - For each key i of n = 5, with `t = i/(n-1)`:
     - time = template time (0/400/800/1200/1600 ms);
     - x, y = `lerp(p[1..2], heroXY, t)` (`0x447930(a,b,t) = (b-a)*t + a`; hero position from `0x4FEDB0`, which copies unit `+0xE/+0x12/+0x16`);
     - z = `p[3]` + template z (0);
     - h_dir = `p[4]` in degrees (constant);
     - v_dir = template (45, 45, 45, 40, 45 deg);
     - rot_a = `p[6]` in degrees;
     - cam_dist = `p[7] + 800` (template dist added, dis `0x440A34 flds -0x10(%ebp); fadds 0x9a(...)`).
   - Then key 0 cam_dist is overwritten with `p[7]`. So the camera pans to the hero while pulling out by +800 in 400 ms and holding there.
   - Played only if the planar distance `|heroXY - pivotXY| > 200.0` (`0x9CFCA0`): `0x429860(2)`, slot 2 pose = render pose, `0x428850("rts_play", now)`. Otherwise nothing plays and phase 2 starts on the next frame.
4. Track 2, "deinit" (`0x442EF0`, phase 2) [C]:
   - It starts only when the track player is idle (`0x428AA0() == 0`), i.e. after the 1.6 s aim track, and only while the hero is valid (otherwise it returns and stays in phase 2).
   - Inputs: render pose `p`, slot-0 pose `s0`, hero position `h`, hero heading `hd = 0x4FF850` (rad).
   - Per key i:
     - x, y = h.xy;
     - z = h.z + template z + 50.0 (`0x9CFC18`);
     - h_dir = `lerp(p[4]deg, hd deg, t)` (plain lerp, no angle wrap);
     - v_dir = template (45, 40, 30, 25, 25);
     - rot_a = `p[6]` deg;
     - cam_dist = `min(template dist, p[7])` (dis `0x443187..0x4431C8`).
   - Overrides:
     - key 0: x, y, z = `p[1..3]`, v_dir = `p[5]`, h_dir = `p[4]`, rot = `p[6]`, dist = `p[7]`;
     - last key: dist = `DAT_00A0BBF0` (follow distance, initially 187.5), v_dir = `s0[5]` (follow pitch).
   - Plays in slot 2 (slot 2 gets `p`, slot 0 gets `s0`); `+0xF5 = 3`.
   - At the end: `0x429860(0)`, `+0xF5 = 4`.
5. Finalise (`0x447860`, from `0x42F700` while the switch is pending) [C]:
   - `0x436190(1)` / `0x436190(0)`, then `0x4384E0` runs in a loop until `DAT_00A5BA5C` clears, so the follow yaw snaps to the hero heading;
   - `0x6169D0(1)` (fog clamp back on);
   - then `ctl+0x81 = 0` and the new scheme's enter function.
6. During phases 2..3 the per-frame dispatcher still runs mode 4 (`0x42F700` uses `ctl[5]` while `ctl+0x81` is set). The on-foot controller does not run, so the hero gets no input. [C]
7. Hero clip: none. Neither `0x4404C0` nor `0x442EF0` requests an action. The hero only loses its order and task, so it idles through the order code. [C]

**CONFIDENCE.** [C] (dis-checked dist sum and min).

**EVIDENCE.**
- `0x4404C0` l.137-165 (key loop), l.166-179 (200 test, play, `+0xF5 = 2`).
- `0x442EF0` dis `0x442FA2..0x4432D6`.
- `0x447930`.
- `0x9CFCA0 = 0x43480000 = 200.0`; `0x9CFC18 = 50.0`; `0x9CF884 = 0.017453292`.

**Conflict.** i2 2.2 summarised the template as "dist 800". The built track uses current + 800 for keys 1..4.

**Go spec.**
```
onRTSExit(animate):
  if !animate || phase==4 || noCam || noTrackPlayer { phase=4; slot0; return }
  maybeSwitch(ctl.lastHero)                      // Q7, only when 0x42FF90 finds it
  hero.ai=false; clearOrders(hero); saveTask(hero); clearSquadOrders(hero)
  p := renderPose()
  if hypot(hero.x-p.x, hero.y-p.y) > 200 {
     keys := rtsAim (5 keys)
     for i: t=i/4; k.xy=lerp(p.xy,hero.xy,t); k.z=p.z+tmpl.z; k.h=deg(p.yaw); k.v=tmpl.v; k.rot=deg(p.rot)
            k.dist = p.dist + tmpl.dist (800); k.time=tmpl.time
     keys[0].dist = p.dist
     play slot2
  }
  phase=2
phase2 (track idle):
  build deinit (as above, dist=min(tmpl,p.dist), z=hero.z+tmpl.z+50, h=lerp(deg p.yaw, deg hero.hd, t)),
  key0 = current pose, last.dist=followDist, last.v=followPitch; play slot2; phase=3
phase3 (track idle): slot0; phase=4 -> finalise: snap follow yaw to hero heading, fog clamp on
```
Go (`internal/input/rts.go`) plays only `rts_deinit`. Add the conditional aim track before it, with the +800 zoom and the >200 gate.

---

## Q2. Weather end (rain / snow stop)

**ANSWER.**
1. Flags [C]:
   - The weather object is `0xA50298` (ECX at every call in `0x4A7F70`, dis `0x4A8715`, `0x4A8796`, `0x4A880C`).
   - `+0` = created; `+1+kind` = active (kind 1 rain at `+2`, kind 2 snow at `+3`); `+4` = rain loop sound handle.
   - `0x41BF10(kind)` reads `+1+kind`; `0x689FB0(kind)` sets it; `0x4A9AA0(kind)` clears it.
2. Start (per frame in `0x4A7F70`, rain; snow is identical with `+0x5A4/+0x5A8`/"SNOW") [C]:
   - Condition: `+0x594 != 0 && +0x594 <= clock && !cutsceneLock && !active(1) && +0x598 <= 0 && 0x4A9530("RAIN") != 0`.
   - Action: `0x4C02B0(stage, 60.0, +0x590)`; `+0x598 = rand(180) + 400` (gameplay RNG `0xA45FA8`); `0x689CA0()` creates the three emitters once (rain, snow, ripple; `+0x20 = 1`, `+0x21 = 0`); `0x689FB0(1)` sets the flag and restarts the emitter (`0x677250`: per instance `+0x2E = 0` (emitting), `+0x36 = now`).
   - There is no intensity ramp: the emitter starts at its scripted rate and the screen fills as particles are born (emission rule in i30c). [C for no ramp code]
3. Countdown [C]: `if +0x598 > 0: +0x598 -= elapsed`, where elapsed = game minutes since the previous call (`0x4956A0`, wrapped by the calendar span).
4. Stop [C], same call:
   - Condition: `active(1) && +0x598 <= 0`.
   - `0x4A9940(1)` = `0x4A9AA0(1)` (flag off) + `0x68AB40(1)`. For kinds 0/1 with the object created, `0x68AB40` stops the rain and ripple emitters (`0x677120`) and stops and frees the rain sound `+4`; for kinds 0/2 it stops the snow emitter.
   - `0x677120` resets the emitter's render batch (`0x5CD2D0` on instance `+0x24`: vertex/particle counts 0) and deletes every live entry of the instance list (`0x663740`), with `+0x2E = 1`. So the rain vanishes in one frame; there is no drain. [S: list = particles]
   - `+0x594 = 0`.
   - The weather record `+0x32C..+0x4BF` is memset, and `0x617EE0` defaults go in. This also zeroes the weather rate `+0x4BC`.
   - Then the schedule loop re-issues `0x4B21A0(stage[i], duration[i])` for every entry that matches the clock. The match is the same as the per-frame start test, but **without** the `+0x4C6 != i+1` guard:
     - non-last entries need `start[i] <= clock <= start[i+1]`;
     - the last entry needs `start <= clock`.
   - So it is normally exactly the stage containing the clock. At an exact boundary both entries match and the later one wins. Before `start[0]` (after the midnight wrap) nothing matches and no blend-out starts.
5. Blend-out rule [C]:
   - `0x4B21A0` copies name and count, then sets deltas `(target - current)/duration[i]`, timer = `duration[i]` (the full schedule duration, not the remainder) and rate `+0x328 = 1 - +0x4BC = 1.0`.
   - So S moves linearly from its current (rain-tinted) value to the clock's stage over `duration[i]` game minutes, at weight 1.
6. What the rain blend touches [C]:
   - `0x4C02B0` memsets `+0x32C` (0x194 bytes, covering count `+0x36C`), calls `0x617EE0` on `+0x458`, sets timer `+0x4B8 = 60.0`, rate `+0x4BC = pct`, and the **day** rate `+0x328 = 1 - pct`. It then loops `count(+0x36C) = 0` times. The only `+0x36C` access in its disassembly is the loop's read at `0x4C033E`.
   - Deltas are written only for S `+0x184..+0x194` (stage `+0x178..+0x188`: Rayleigh, Mie, Inscattering, G, DistanceModifier) and S `+0x174..+0x17C` (stage `+0x168..+0x170`: scatter colour R, G, B).
   - In `0x4A7F70` the weather apply loop also runs 0 times and adds only those 8 floats, scaled by `min(timer, elapsed) * rate`.
   - So after 60 minutes, `S_scatter = S0 + pct * (RAIN - S0)`. Lights and the sun direction follow the day schedule only.
7. Day blend weights, for reference [C, `0x4A7F70` l.29-72]:
   - light RGBA, the scatter block and colour use `min(timer, elapsed) * rate(+0x328)`;
   - light vdir / hdir (`+0x60`, `+0x64`) and sun direction (`+0x168..+0x170`) use `min(timer, elapsed)` with no rate, so they always reach the target.
8. `0x4301C0` here [C]:
   - It is called with ECX = `0xA58F90` (battle object; thunk `0x401582` → `0x4301C0`) and returns byte `B+0x744` = `0xA596D4`.
   - This is the cut-scene control lock: set by the cut-scene start functions `0x6CB9E0` / `0x6CAD50` / `0x6CDFA0`, cleared by `0x4725F0(0)` at the fade end in `0x6CA660` and by teardown `0x471010`.
   - It gates only the start. A due rain waits and starts on the first frame after the lock clears, because `+0x594 <= clock` still holds. A stop is never deferred.
9. Residual day weight across a stage boundary [C]:
   - There is no separate weight state. S holds the integrated values.
   - At any later boundary, `0x4B21A0` takes `(target - S)/duration` from the current S, so any residual is folded into the new linear blend and gone at its end if `+0x4BC == 0`.
   - While rain is active (or after a weather record expired with `+0x4BC` kept: the 60-minute expiry memsets but restores `+0x4BC`), every day blend runs at `1 - pct` and leaves a residual of `pct * (target - S)` at its end. That residual carries into the next boundary's blend.
   - The weather-end memset resets `+0x4BC` to 0, so blends started after rain end run at weight 1.
10. Day rollover (`0x45B160`) [C]: a successful roll sets `+0x594 = rand(span) + calStart` and `+0x598 = 0`. If it fires while it is raining, the rain stops on the next tick (active && `+0x598 <= 0`) and is rescheduled.
11. Load mid-rain [C]:
    - `0x41EA60` snapshots the loaded words and records, then re-initialises: `0x4A5970` zeroes `+0x594/+0x598/+0x5A4/+0x5A8` (shorts `0x2CA/0x2CC/0x2D2/0x2D4`) and calls `0x689D00(0)` (stops everything, flags `+1..+3 = 0`, `+0 = 0`); `0x49AE00` → `0x4A5020` re-rolls (consumes RNG) and sets `+0x4C0 = clock`.
    - It then restores the eight words except `+0x598 = +0x5A8 = 0`, plus stage record `+0xC` (99 dwords) and both 0x194 records.
    - The rain flag is off, `+0x594 <= clock` is still set (it is cleared only at the stop) and `+0x598 = 0`. So the first world tick restarts the rain with a new `rand(180) + 400` and a new 60-minute `0x4C02B0` from the loaded S. The weather rate is re-set and the day rate becomes `1 - pct` again.
    - A save taken after the rain ended has `+0x594 = 0`, so no restart.

**CONFIDENCE.**
- [C] for all of the above;
- [S] that `0x663740` deletes particles (instance list `+0x74`, entries freed by `0x663850`).

**EVIDENCE.**
- `0x4A7F70` l.140-176.
- `0x4A9940` → `0x4A9AA0` / `0x68AB40`; `0x689FB0`; `0x41BF10`; `0x677250`; `0x677120`; `0x5CD2D0` via `0x40A754` (ECX instance `+0x24`).
- `0x4C02B0` (dis `0x4C02B0..0x4C0315`, single `0x36C` read); `0x4B21A0`; `0x45B160`.
- `0x41EA60` l.97-104 / 445-452; `0x4A5970`; `0x689D00`.
- `0x401582: jmp 0x4301C0`.

**Go spec** (`internal/rendering/lighting_weather.go`).
- Weather blend: restrict to the scatter colour (3) and the five scatter scalars (stage `+0x168..+0x170`, `+0x178..+0x188`). Leave lights, sun colour/ambient derived from lights, and the sun direction to the day path. Blend the stage parameters, then derive the shader constants (do not blend derived constants).
- At the trigger: the running day blend's remaining part runs at weight `1 - pct` from that minute on. Every later day blend while `+0x4BC != 0` also runs at `1 - pct`. Only the angles and the sun direction keep weight 1.
- Weather end:
  - drop the weather record;
  - rate back to 1;
  - start a linear blend from current S to `stage(i containing clock)` over `Stages[i].Duration`, weight 1, with no `+0x4C6` guard;
  - no blend-out if the clock is before `start[0]`;
  - a later boundary replaces this blend (start from the current S).
  - Go's `case wb.out` keeps lerping past the next boundary and then snaps to `dayEvaluate`. Replace it with "a boundary starts a new blend from the current value".
- Particles: rain and snow emitters clear instantly at the stop; the rain loop sound stops at once.
- Cut-scene lock: start deferred, stop not deferred.
- Day rollover with a successful roll: `remaining = 0`, so the active rain stops.
- Load: flags off, remaining 0, start word kept, so the rain restarts on the first tick with a fresh duration and a 60-minute blend.

---

## Q3. Save-format gaps

### Q3.1 WORKSHOP (facility class 16) record `rec[0x2E9B]` at obj+0x79

**ANSWER.**
- Constructor `0x469E90`: base `0x46D520`, vtable `0x9D0980`, `memset(obj+0x79, 0, 0x2E9B)`. [C]
- Init `0x469FA0` (virtual, called by CreateFacility `0x55AE40` l.160 through vtbl+4 after the class lookup): `0x46D5E0(recno, name)`, `+0x2F04 = 0xFFFF`, `+0x7D = 12`, `+0x2F10 = 0x46BA20()` (progress billboard), `+0x2F0E = +0x2F0F = 0`. [C body; S vtable slot]
- Line parser `0x46B840` (vtbl+0xC from `0x55AE40` l.169). The .pla tail is `RECRUIT_LIST:<code>; WORKSHOP_TYPE:<NORMAL|IRON|WOOD>; WORKSHOP_RESOURCE:<int>`. The parser is positional and skips the key tokens. [C code; data `S5L1_3.pla` l.904-906]:
  - `+0xEC` and the rows via `0x46B730(0x4CAD00(code))`, only when the code is found;
  - `+0x79 = 0/1/2` (NORMAL/IRON/WOOD; any other word leaves 0);
  - `+0x2F0A = atoi(value)`.
- `0x46B730(list)`: proceeds only if the RECRUIT.RES list (`0x469520(id)`) has a row array (`+0x23 != 0`). It sets `+0xEC = id`, `+0xA2 = 0`, upserts each row with `0x46A6F0`, then `+0x112 = 0`. [C]
- `0x46A6F0(type, n16, cost16, ms16)` [C, dis `0x46A771..0x46A7E2`]:
  - refused when the count is 4 or type == 0;
  - upsert by type at index i: `+0xA4+2i = type`, `+0xAC+2i = unitType+0x161` (i16; gold cost [S]), `+0xB4+2i = (i16)row.N`, `+0xBC+4i = movsx(i16) ftol(row.F * 1000.0)` (`0x9CF778`; build ms, sign-extended from 16 bits);
  - count++ on insert.
- RECRUIT.RES row = `{i16 type, f32 F, i32 N}`; the shipped workshop rows are e.g. `CANNON : 2 : 0`, so build 2000 ms, N = 0. [C]
- `+0xF0` is not funds [C]:
  - `0x46A8A0(recno)` appends a unit recno to `+0xF2 + 4*i` when the count `+0xF0` (i16) < 8 and the unit is valid and new; `0x46A980` removes (count--).
  - `0x46AB40` refuses an enqueue when `+0xF0 < +0xB4[i]`, so N = required attached units.
  - **Conflict with i30a/FACTS 872 "funds +0xF0"**: it is the attached-unit count; the budget is `+0x2F0A`.

Fresh workshop extra (offsets relative to the 0x2E9B record = obj - 0x79), all other bytes 0:

| rec off | obj off | type | fresh value |
|---|---|---|---|
| 0x00 | 0x79 | i32 | pay mode 0 NORMAL / 1 IRON / 2 WOOD |
| 0x04 | 0x7D | i32 | 12 (meaning not traced [H]) |
| 0x29 | 0xA2 | i16 | row count (<= 4) |
| 0x2B | 0xA4 | i16[4] | unit type ids |
| 0x33 | 0xAC | i16[4] | unitType+0x161 |
| 0x3B | 0xB4 | i16[4] | N (required workers) |
| 0x43 | 0xBC | i32[4] | movsx16(ftol(F*1000)) ms |
| 0x53 | 0xCC | i32[4] | built/queued counters, 0 |
| 0x73 | 0xEC | u32 | RECRUIT.RES list id (1-based), 0 if not found |
| 0x77 | 0xF0 | i16 | attached-unit count 0 |
| 0x79 | 0xF2 | i32[8] | attached recnos 0 |
| 0x99 | 0x112 | i16 | queue length 0 |
| 0x9B | 0x114 | 0x50 x 0x93 | queue rows, 0 (row: +0 type, +2 started, +3 stamp, +7 start clock, +0xB i16 duration, +0xD char[0x42], +0x4F char[0x42], +0x91 i16 group) |
| 0x2E8B | 0x2F04 | i16 | current row 0xFFFF |
| 0x2E8D | 0x2F06 | u32 | last stamp 0 |
| 0x2E91 | 0x2F0A | i32 | WORKSHOP_RESOURCE fund |
| 0x2E95 | 0x2F0E | u8 | bar shown 0 |
| 0x2E96 | 0x2F0F | u8 | 0 |
| 0x2E97 | 0x2F10 | ptr | billboard object (rebuilt on load; write any non-zero, i39) |

**Go spec.** `NewFacility` class 16: `FacilityWriterExtra2E9B`, fill as in the table from the .pla tail and RECRUIT.RES (rows in file order, max 4, upsert by type). Note the 16-bit sign extension of the build ms. Rename the Go "funds" at `+0xF0` to the worker count.

### Q3.2 Weather RNG seed [C]
- Both the gameplay RNG `0xA45FA8` and the second one `0xA50490` are seeded at process start by `0x420EA0` (from CRT `entry` static init) → `0x5904E0` → `0x590510(time(NULL))` (`0x7B33BF` = CRT `time`).
- No save section contains `+0x7A`.
- The weather roll is therefore wall-clock seeded and not reproducible; i13 "[?] seed" is now settled as "time(0), not saved".
- **Go spec:** keep the engine RNG. Any deterministic seed is a port choice.

### Q3.3 In-flight weather layout [C]
- Section 16 already carries both 0x194 records.
- An in-flight weather record (rec 10) has name zero, count `+0x40 = 0`, light block zero, the 24 defaults at `+0x12C`, and deltas only at rec `+0x168..+0x170` (relative `+0x148..+0x150`) and `+0x178..+0x188` (relative `+0x158..+0x168`), timer `+0x18C`, rate `+0x190`.
- Since the loader zeroes `+0x598` and the rain restarts (Q2.11), writing the live record or defaults-only both load identically except for the first 60 minutes of scatter blend. **Go spec:** write the live record when modelled, else defaults-only plus timer 0 and rate kept (`+0x190 = pct` once rain has run).

### Q3.4 Objective banner: Finish and pinning (section 17, obj `0xA4D618`)
- Finish = `0x707960(idx)` from `set_end_condition_state(n, "WIN")` (`0x65A4A0`; it also plays `OBJECTIVE_FINISH` and sets `0xA592A4 + 0x1A*(n-1) = 1`). LOSE is `0x707B20` (state 2); NORMAL is `0x707400` (state 0). [C]
- Effects of `0x707960` [C]:
  - for every list entry with recno - 1 == idx: `+0x157[i] = strlen(text) + 1`, `+0x1A7[i] = 0`, `+0x1F9[i] = now`;
  - then `+0x153 = now`;
  - state 0: state 1, visible 1, stamp now, unpin;
  - state 2: state 1, stamp = `ftol(now - (255 - e/3000*255)/255*2000)` with `e = now - +0x153`. Because `+0x153` was just set to now, e = 0 and stamp = now - 2000, so the banner jumps to full alpha. Visible 1, unpin.
  - states 1/3 keep their state with stamp = now: fade-in restarts from alpha 0; shown restarts its 12 s hold.
- Banner key, action id `0x2E` in `0x42E1A0` (ignored under the usual hotkey gates) [C, dis `0x42E679..0x42E751`]:
  - state 0: visible, stamp now, state 1;
  - state 3: stamp now, state 2;
  - state 1 → 2 with stamp = `now - (255 - (now-stamp)/2000*255)/255*3000` (same alpha);
  - state 2 → 1 with stamp = `now - (255 - (now-stamp)/3000*255)*2000/255` and visible 1;
  - always `+0x14E = 1` (pinned; this is not a toggle).
  - Constants `0x9CFB6C` = 2000.0, `0x9CFB64` = 3000.0, `0x9CFB68` = 255.0.
  - Pinned holds state 3 (`0x704810`). Every notification push clears the pin.
- **Go spec:** model `+0x14E` as set-on-key and cleared-on-notify, with the alpha-preserving reverse formulas above; Finish/Lose per the list semantics in i13 section 2.

### Q3.5 Bribed counters (battle object B = `0xA58F90`, saved in section 4) [C]
- `B+0x219` (`0xA591A9`) count += 1 and `B+0x21D` (`0xA591AD`) cost sum += cost, in `0x4E8500` on a successful payment (after `+0x2EB = 2`, before `RTS_OTHER_NARRATOR_001`).
- `B+0x221` (`0xA591B1`) += 1 in the kill handler `0x7C6240` l.98-104. Condition: `(scenarioMode != 2 || victim+0x10C != 1 || killer+0x10C == 0) && killer+0x2EB == 2 (bribed) && victim nation != 0 && nationName(victim+2) == "English"`. [C; roles S: ECX = victim, param = killer]
- Script getters `0x659B10` (count), `0x659E40` (cost), `0x659E60` (kills); `0x659B30` zeroes only the count.
- **Go spec:** increment live in the bribe payment and in the kill handler; persist in the B record.

### Q3.6 Node unload and triggers [C by xref, S behaviour]
- Node unload `0x42AC40` calls:
  - `0x68AA10` (weather, if this node holds the weather focus);
  - `0x44CDD0` on `0xA48500` (deletes throw-item/projectile records whose item is in the node: `0x4EA370` is the projectile record destructor);
  - per-unit `0x41FCC0`;
  - `0x466F40` on `0xA45D30`;
  - `0x449780` (deletes the node's items).
- None of these, nor `0x49F370`, is in the xref list of the trigger system `0xA5CCD0`. Triggers survive the unload.
- The next stream-in re-runs the .stg parse `0x450EA0` (via `0x44E5F0`), which posts its triggers again with no duplicate check. So a re-stream appends a fresh set; this explains the M1 order noted in i13 3.
- **Go spec:** keep triggers across unload; append stage triggers on each stream-in.

---

## Q4. AI melee: attack at 150 vs reach about 105

**ANSWER.** The original has no mechanism that closes the gap. [C]
- Engage body `0x534090`:
  - mode = ATTACK when `search("E", 150)` finds an enemy (or 200 with `rand(50) == 0`);
  - `0x651590` = `unit+0x167 == 1` = ATTACK (`0x6515D0`: IDLE 3, ATTACK 1, ACTIVE 2);
  - in ATTACK with an enemy it issues only TURN (order 10, prio 3, 2500 ms) and the attack routine (`0x535C20`: COMBO prio 2, then 90 % SHIFT 3).
  - The approach orders are only in the non-ATTACK branch: APPROACH_ENEMY (12) with p2 = p3 = 60.
- APPROACH_ENEMY `0x4BD420`:
  - goal slot at `60 + rand(60)` from the target;
  - done when `60^2 < d^2 <= 120^2`;
  - the order suppresses the AI think while queued (FACTS 294).
  - So an approaching unit stops at 60..120 and only then re-evaluates, normally into ATTACK.
- COMBO executor `0x4BBF20`:
  - starts the first swing as soon as the unit is in an idle-class action (`0x508AB0`);
  - stops path following (`0x422F10`) and resets the detour wait;
  - it never moves toward the target.
- Movement during the swing is the attack clip root motion only (i58 Q7, AI included, skipped while turning).
- Hit test at the hit-script StartTime (`0x4EF090` → `0x5048B0`):
  - live centre-to-centre 3-D `|attacker - victim|^2 <= (R + w)^2`, with R = hit script `+0x30` (int) and w = max item `+0x32` of slots `0x1BD` and `0x1BF` (the later slot overwrites, then `max(w, 0)`);
  - plus the horizontal cone `[min(+0x40, +0x44), max]`;
  - no unit radius terms.
- The search distance (`0x54B480` l.141-142, 247-248) is 3-D centre `length_sq < range^2`.
- So a swing begun 120..150 away whose root motion is shorter than the deficit misses in the original too.

**CONFIDENCE.** [C] code; [S] that nothing else (e.g. action start code `0x501190`) homes the attacker. That was not exhaustively checked; `0x501190` is known to set no velocity for attack ids other than through root motion.

**Go spec.** Keep 150 as the ATTACK-mode search radius.
- APPROACH_ENEMY must use p2 = 60, p3 = 60 (ring 60..120, goal `60 + rand(60)`) and block the think until done.
- The hit test is 3-D centre distance against R + w at StartTime, with no radii.
- Do not add a lunge. Misses from 120..150 are original behaviour.
- If playtests show more misses than the original, check that the port's approach really ends inside 120, and that TURN (prio 3) runs before COMBO and that the unit does not root-move while turning.

---

## Q5. Arrow / bolt model forward axis in flight

**ANSWER.** Local +X maps to the flight direction. [C code]
- `0x499FD0` (heading `+0x62`) and `0x49AB00` (pitch `+0x66`) forward to the actor setters `0x5AC6A0` / `0x5AC810`. These rebuild the rotation with `0x60BF40(yaw = actor+0xFE, pitch = +0x102, roll = +0x106)`, scale by actor `+0x28` and write it through `0x60C270`.
- `0x60BF40` = `RotZ(yaw) · RotY(pitch) · RotX(roll)` in column-vector form (i55 Q5).
- Launch sets yaw = `atan2(dy, dx)` and pitch = `asin(-dz)` (i58 Q4). So `M · (1,0,0) = (cos p cos y, cos p sin y, -sin p) = d`.
- Go `shot_draw.go` `RotZ(yaw) · RotY(-climb)` with `climb = atan2(vz, |vxy|)` is the same matrix.

**CONFIDENCE.** [C] for the matrix. [H] that the shipped `arrow01_hold.SMO` has its tip on +X: no SMO bbox dump exists in the tools, and the check was not run.

**Go spec.** No change to the axis. The open difference (i58 Q4) is cadence: families 0 and 3..5 keep the launch orientation; only families 1/2 re-orient from velocity per frame.

---

## Q6. i62 open points

1. **Colour channel order** [C]:
   - `0x42A260` stores bytes `[b0, b1, b2, b3]`.
   - The glyph quad builder `0x6360F0` writes each vertex (stride 0x18: xyz, diffuse, uv) through `0x5E95B0`, which stores `out[0] = b2, out[1] = b1, out[2] = b0, out[3] = b3`. That is a little-endian D3DCOLOR (B, G, R, A).
   - So `0x42A260(r, g, b, a)`: hostile (245, 65, 33, 255), friendly (76, 127, 255, 255). The i62 [S] is now [C].
2. **Glyph units** [C]:
   - `0x625C50(..., 1.0, 1.0)` multiplies the font's per-glyph pixel metrics (glyph `[5]`, `[6]`, `[0]`, line `+0x36`) by these scales (rounded by `0x590A20`). One glyph-mesh unit = one font pixel.
   - Quads lie in the local YZ plane (x = 0): width along Y (`+0x2F`), height along Z (`+0x33`).
   - Size rule unchanged from i62: `h = k * 0.0044 * (+0x33)`, `w = k * 0.0044 * (+0x2F)`, with `k = depth/near`. This is screen-constant at `0.0044/near * yScale * H/2` px per font px.
3. **Companions** [C]:
   - Every spawn path sets `+0x102 = 1`: map `0x558A60`, `add_unit 0x655150`, `load_unit 0x4C91C0`.
   - Only the controlled hero is `0`: `0x42F9C0` sets the old hero to 1 and the new hero to 0 (1 in RTS).
   - The label object is made when the unit is first shown (`0x442820` → `0x52B970`), so companions have one.
   - Companions are team leaders (i61), so they show their own `Name (level)`, subject to the bar mask and to the "controlled hero hidden outside RTS" rule.
4. **F11** [C]:
   - `0x562F40` with key `0x5700` flips `+0x23`, `+0x27` and `+0x2B` of the camera manager (`0xA48CC0`) together. It is not debug-gated.
   - The driver `0x43B890` calls `0x522850` when `+0x27 == 0`. That is `0x423540` (bar `0x5EDED0` remove, `+0x49 = 0`) plus `0x5228E0` (name remove, `+0x48 = 0`), so **both are hidden**.
   - The `+0x2B`-only freeze in i62 needs `+0x27 != 0 && +0x2B == 0`, which F11 cannot produce.
   - Cut-scene start (`0x6CB9E0`, `0x6CAD50`) saves the three flags and zeroes them; `0x6CC6A0` restores them.
5. **RTS kind 2 → item target panel** [C]:
   - The hover pick `0x44AC60` sets kind 2 for the nearest picked item when the current selection group is not empty and:
     - class 1 GATE, 4 WALL or 18 KEG with `0x509590(item nation)` true (= `0x4B6860` hostile test of the ECX unit's nation `+2` against the item's nation, 0 for nation 0; ECX not traced, [S] the selection/controlled unit), plus GATE: HP `+0xC2 > 0`, `+0xD2 == 1` and `+0xD1 != +0xD2`; WALL: HP `+0xC6 > 0`; KEG: no extra test;
     - or class 10 BOX with type `+0x25E == 0` (no hostility test).
   - `0x4450F0` then, every frame while the cursor animation kind `+0x1254 == 0`, sets the cursor (INFATT/HVYATT/ARCATT by the single selected unit's class, else INFATT00) and calls `0x6FE340(item recno)` unconditionally (even when the recno became invalid). This refreshes the panel. `0x6FD8B0` clears it 3000 ms after the last set.
   - Kind 1 (unit) calls `0x6FE280(unit)` the same way.
   - `+0x2C` HP is set only for GATE/WALL (i62), so KEG and BOX show the icon panel with a stale `+0x2C`.

**Go spec.**
- Colours as RGBA bytes above.
- Labels: F11 removes bars and names.
- Companions are labelled.
- RTS hover kind 2 feeds the item panel per frame with the class filter above.

---

## Q7. Hero switch (controlled main character)

**ANSWER.**
1. Entry points [C]:
   - `0x432300(arg)`: DEFAULTK switch keys (0x18 cycle = arg 0; the direct rows pass arg n, and only n = 1..4 index the 4-entry party table at `0x9F8B10`), script `switch_controllable_unit` (`0x65A2F0`), and RTS exit (Q1).
   - `set_main_character(recno, 1)` (`0x658F70`) only in the init blocks of S1..S7 L1.
   - The mid-mission script uses `set_main_character(x, 0)` (S5L1_tactic l.3089, S9L1_tactic l.2682 and l.5773) hit neither branch and **do nothing**. Slot 2 writes `DAT_00A5B9EC` only.
2. `0x432300` order on success (dis `0x4324AD..0x4326D0`; candidate rules in FACTS 1084/1193) [C]:
   1. `0x42B6E0(1)`: end the bow / aim mode of the old hero.
   2. `ctl+0x31 = mounted(new hero)` (`0x430190` with ECX = new unit).
   3. `0x42F9C0(new)` with ctl = `0xA5B9E8`:
      - `ctl[0] = new`, `DAT_00A47C36 = new`;
      - HUD `0x703750(new)` on `0xA4D618`: HP/EP/XP snapshot `+0x20/+0x24/+0x28` from unit `+0x135/+0x145/+0x126`, face state `0x6FE4A0(0 | 3 | 5)` by HP above 2/3, between, or below 1/3 of maxHP `+0x13D`, `+0x33 = 0`;
      - HUD portrait model `0x6FE480(typeModel(+0x25) with ".xxx" → "_P.AM1", base name)`;
      - world stream focus: `*(world(+0x339)+0x60) = new` when present;
      - **old hero**: `+0x102 = 1` (AI on); body `0x6AF310(actor+0x5C)+4 = 1` and rebuilt by `0x6AF370(..., +0x27A, 1, 0, 2, 1)` and `0x6B0450`; idle `0x508B90(0, 1)` unless `0x42D690()` (clip time left) != 0;
      - **new hero**: `+0x23F = 0`, `+0x102 = 0` (1 when `ctl[4] == 4`), body `+4 = 0` and rebuilt (not in RTS).
   4. `DAT_00A57FAE = new nation (+2)`.
   5. HUD `0x703750(new)` again.
   6. Minimap `0x70FB70(ctl[0])` on `0xA4F381`: tracked recno `+0x13`, unit `+0x15`, nation info `+0x19 = 0x509400()`.
   7. Camera manager `0xA48CC0`: `0x5639F0(DAT_00A47C36)` sets the follow target `+8` (the follow camera `0x563A20` reads it every frame through `0x44C800`). The pivot jumps to the new hero (no smoothing) at the current yaw.
   8. FPS scheme (`ctl[4] == 3`): `0x436190(1)` starts the yaw ease to the new hero's heading.
   9. New hero: order queue interrupted (`0x4BB660`, `0x584580(1)` on `+0x2A1`), idle `0x508B90(0, 1)`.
   10. If `ctl[4] == 4` (RTS): return here (cycle path) or skip 11-13 (direct path).
   11. New hero's task block `+0x2A5` saved to `+0x2BE` when `task != 0 || p1 == 0`, then cleared `0x4E4520(0, ...)`.
   12. Every member of the new hero's squad (`+0x33` list, valid units): orders interrupted and task cleared.
   13. Old hero: unless `saved.task == 0 && saved.p1 != 0`, saved block copied back to `+0x2A5` and the saved block reset `0x4E4520(0, 0, 1, ...)`. So the old hero resumes the task it had before it was taken over.
   14. Direct path only: `DAT_00A48CE2 = 1`, `DAT_00A48CE0 = 0` (hotkey block released). In the cycle path these two writes sit in the "candidate rejected" step of the loop, so a successful cycle does not write them (quirk). [C]
3. `set_main_character(recno, 1)` [C]:
   - `+0x102 = 0`, `DAT_00A47C36 = recno`, `0x42F9C0(recno)` (all of step 3), nation, minimap;
   - slot-0 camera yaw = unit heading `+0x1A` (`0x423F40`, instant);
   - it does **not** call `0x5639F0`, so `camMgr+8` keeps the old target.
   - This is harmless in shipped data because the init call runs inside `0x41C810` before that function sets `camMgr+8 = DAT_00A47C36` (l.62-64 script vtbl `+0x24` / `0x63ED40` / vtbl `+0xC`, then l.91). [S for the script-run reading of l.62-64]

**CONFIDENCE.** [C] for order and fields; [S] for the body-flag meaning (`+4` = AI/player body kind, also passed as `+0x102` to `0x6ADBF0`).

**Go spec.**
```
switchHero(new):
  endAim(old); ctl.mounted = new.mounted
  ctl.hero = new; mainChar = new
  hud.Reset(new)   // HP/EP/XP snapshot, face 0/3/5 by HP thirds, portrait "<model>_P.AM1"
  stream.focus = new
  old.ai = true; old.body = aiBody; if !old.clipBusy { old.idle() }
  new.ai = (mode==RTS); new.+0x23F=0; if mode!=RTS { new.body = playerBody }
  nation = new.nation; minimap.track(new); camera.followTarget = new
  if scheme==FPS { easeYawToHeading() }
  new.orders.interrupt(); new.idle()
  if mode==RTS { return }
  saveAndClearTask(new); clearSquadOrders(new); restoreSavedTask(old)
```
`set_main_character(x, 0)` is a no-op. Slot 1 does the core rebind plus an instant yaw snap but no camera retarget.

---

## Conflicts with earlier reports
- i2 2.2: the `rts_aim` track uses dist = current + 800 (keys 1..4), and it is conditional on > 200 (i2 had this) and followed by deinit only after it ends.
- i30a / FACTS 872: workshop `+0xF0` is the attached-unit count (max 8, recnos at `+0xF2`), not funds; `+0xB4` is the required-unit count N from RECRUIT.RES; `+0xAC` is the unit type `+0x161`.
- i62: F11 hides labels (driver `+0x27` gate), it does not freeze them; the channel order is [C].
- `lighting_weather.go` header: a running day blend does not keep weight 1 at the trigger; the weather blend does not touch lights.
- i13 1.2 "seed [?]": the seed is `time(NULL)` at process start.

## Open points
- The `0x9D0980` vtable slots (+4 = `0x469FA0`, +0xC = `0x46B840`) were inferred from the call shape, not read with `m:`.
- The meaning of workshop `+0x7D = 12`.
- The `arrow01_hold.SMO` long-axis data check.
- Exhaustive "no homing" check of `0x501190` for attack ids.

## FACTS lines (to be merged by the FACTS owner)

- i63: RTS exit 0x4404C0(1): track rts_play from rts_aim only if planar |hero - pivot| > 200.0 (0x9CFCA0): keys t=i/4 xy=lerp(pivot,hero) (0x447930), z=pivot z, h=yaw, v=template, dist = cur + 800 (key 0 = cur), slot 2; then phase 2 waits for the track player idle and builds rts_deinit (z = hero z + tmpl + 50, h = lerp(yaw, hero heading) deg no wrap, dist = min(tmpl, cur), key0 = current pose, last = follow dist/pitch); no hero clip | 0x4404C0,0x442EF0,0x447930 | C | i63#Q1
- i63: weather blend 0x4C02B0 memsets +0x32C (count +0x36C = 0, never set) so only scatter colour (stage +0x168..+0x170) and Rayleigh/Mie/Inscattering/G/DistanceModifier (+0x178..+0x188) blend toward RAIN/SNOW; it also sets the day rate +0x328 = 1 - pct at the trigger; day blend light angles and sun direction ignore the rate | 0x4C02B0,0x4A7F70 | C | i63#Q2
- i63: weather end (0x4A7F70): flag off (0xA50298 +1+kind), 0x68AB40 stops emitters (instant clear 0x677120) and the rain sound +4, +0x594 = 0, weather record memset (+0x4BC = 0), 0x4B21A0(stage[i], duration[i]) for every entry bracketing the clock, no +0x4C6 guard (full duration, rate 1); none before start[0] | 0x4A7F70,0x4A9940,0x68AB40 | C | i63#Q2
- i63: rain start gated by B+0x744 (0x4301C0 on 0xA58F90 = cut-scene lock), start only; load (0x41EA60) clears flags and +0x598 so a mid-rain save restarts rain on the first tick with new rand(180)+400 and 60-minute blend; day rollover roll sets +0x598 = 0 (stops active rain) | 0x4A7F70,0x41EA60,0x45B160 | C | i63#Q2
- i63: gameplay RNGs 0xA45FA8 and 0xA50490 seeded with time(NULL) at startup (0x420EA0 -> 0x5904E0 -> 0x590510), not saved | 0x420EA0,0x5904E0 | C | i63#Q3.2
- i63: WORKSHOP (class 16): ctor 0x469E90 memsets obj+0x79..; init 0x469FA0 +0x2F04 = 0xFFFF, +0x7D = 12, +0x2F10 billboard; .pla RECRUIT_LIST:code; WORKSHOP_TYPE:NORMAL|IRON|WOOD -> +0x79; WORKSHOP_RESOURCE:int -> +0x2F0A; rows 0x46A6F0: +0xA4 type, +0xAC unitType+0x161, +0xB4 N (required attached units), +0xBC movsx16(ftol(F*1000)) ms; +0xF0 attached-unit count (max 8, recnos +0xF2), not funds | 0x469E90,0x469FA0,0x46B840,0x46A6F0,0x46A8A0,0x46AB40 | C | i63#Q3.1
- i63: banner key 0x2E: 0 -> fade-in, 3 -> fade-out, 1 <-> 2 reversal keeping alpha (2000/3000 ms), always pins +0x14E = 1; Finish 0x707960 (WIN): entry kind 0 + time, stamp = now, state 0 -> 1, state 2 -> 1 at full alpha (stamp reused), unpins | 0x42E1A0,0x707960,0x65A4A0 | C | i63#Q3.4
- i63: bribed counters B+0x219 count and B+0x21D cost += on payment (0x4E8500); B+0x221 += when a bribed (+0x2EB == 2) killer kills an "English" unit (0x7C6240) | 0x4E8500,0x7C6240 | C | i63#Q3.5
- i63: node unload 0x42AC40 does not touch triggers (0xA5CCD0); it deletes projectile records (0xA48500, 0x44CDD0) and node items; stream-in re-posts .stg triggers without a dedupe | 0x42AC40,0x44CDD0,0x450EA0 | C (xref) | i63#Q3.6
- i63: AI melee has no gap closer: ATTACK mode issues only TURN + COMBO; approach is APPROACH_ENEMY 60/60 (stop 60 < d <= 120); COMBO 0x4BBF20 stops the path at swing start; hit = 3-D centre distance <= R + w at StartTime, no radii | 0x534090,0x4BBF20,0x4BD420,0x5048B0 | C | i63#Q4
- i63: label colour 0x42A260(r,g,b,a) confirmed by vertex packer 0x5E95B0 (D3DCOLOR BGRA); glyph mesh units = font px (0x625C50 scale 1.0), quads in local YZ | 0x5E95B0,0x6360F0,0x625C50 | C | i63#Q6
- i63: F11 (key 0x5700, 0x562F40) flips camMgr +0x23/+0x27/+0x2B; driver 0x43B890 with +0x27 == 0 calls 0x522850 (remove bar and name), so F11 hides labels | 0x562F40,0x43B890,0x522850 | C | i63#Q6
- i63: RTS hover kind 2 (0x44AC60): selection non-empty and item GATE (HP > 0, +0xD2 == 1, +0xD1 != +0xD2), WALL (HP > 0), KEG (class 18) hostile by 0x509590, or BOX with type +0x25E == 0; 0x4450F0 then calls 0x6FE340(item) every frame while cursor anim kind == 0 | 0x44AC60,0x4450F0 | C | i63#Q6
- i63: hero switch 0x432300 order: end aim, ctl+0x31 = new mounted, 0x42F9C0 (ctl[0], A47C36, HUD snapshot/face/portrait, stream focus, old +0x102 = 1 + AI body + idle, new +0x102 = 0 (1 in RTS), +0x23F = 0), nation, HUD, minimap 0x70FB70, camera target 0x5639F0, FPS yaw ease, new hero orders cleared, RTS returns; else save/clear new task, clear squad orders, restore old saved task | 0x432300,0x42F9C0,0x5639F0 | C | i63#Q7
- i63: set_main_character slot 0 is a no-op (the only mid-mission script uses); slot 1 does 0x42F9C0 + instant slot-0 yaw but not the camera target 0x5639F0 | 0x658F70 | C | i63#Q7
