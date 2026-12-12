# I1 - knock-down stand-up (Q2.26 CLOSED), mounted control, hero+0x213, K-centre ease and camera init, J pad

All addresses are VAs in joan.exe. Floats were read with `m:`. `unit` = 0x432-byte unit record, `ctl` = controller object, `dt` = `DAT_00A500BE` (ms since previous frame, int; it is the same timer that decrements `unit+0x1DD`).
Method note: h3 scanned for `[reg+0x1D1]` and found the decrement missing because it lives in `0x7C7AB0` (a per-action clip-end state machine that h3 filed as "unit copy/serialise"). It is called every frame from the unit update `0x52C490` phase 1 (`param_2 == 1`, only when `unit+0x2F5` animation object exists) BEFORE `0x52DAA0`.

---------------------------------------------------------------------------
## 1. Q2.26 - what ends the fallen state

**ANSWER (resolved).** The per-frame action state machine `0x7C7AB0(unit)` ends it. It has three switches on `unit+0x215` (action id):

```
0x7C7AB0(unit):
  if unit+0x356 != 0:                      # "pending clip start"
      row = 0x504010(unit); if row==0 return
      0x4FF9F0(row, now, -1); unit+0x356 = 0; return
  row = 0x504010(unit)                      # action-table row
  rem = 0x5045F0(unit)                      # REMAINING ms of the current clip (0.0 when finished or no anim; _DAT_009CF5C4 = 0.0)
  switch(action) { ...first switch: idle/turn/jump/guard/shoot/climb cases... }
  if (unit != mainChar || unit+0x102 != 0):          # every AI unit, and a hero NOT under direct control
      switch(action) {
        case 0x29 DNATKED, 0x40, 0x41, 0x42 KNOCKDN*, 0x4E H_DROP:
            if rem != 0: return                       # clip still playing: lock does NOT tick
            0x50D0D0(unit)                            # clear combo buffer (+0x227..+0x22C, +0x233 (unless -1), +0x235)
            unit+0x1D1 -= dt                          # LOCK COUNTDOWN (int32 ms)
            if unit+0x1D1 >= 0: return                # still down (clip holds its last frame)
            0x4FEA80(unit, 100)                       # stability := 100
            if !dead(0x42D0E0):  0x501190(unit, 0x3C STANDUP, 0, 1);  unit+0x1E1 = 0
            else: unit+0x219 = unit+0x215; unit+0x215 = 0x2A (DIE, written directly); unit+0x356 = 0
            return
        case 0x3B:  if rem==0 && !dead: anim+0xB8 = 3; 0x4FEA80(100); 0x501190(0x3C)
        case 0x25..0x28, 0x3C STANDUP, 0x4A..0x4D:
            if rem==0: 0x50D0D0(); 0x508B90(0,1)      # request IDLE
      }
  # fallthrough only for main character under direct control (unit == mainChar && unit+0x102 == 0):
  if anim+0x50 (cross-fade duration, not a loop flag; corrected by i34) != 0 return;  if unit+0x235 == 1 return
  switch(action) { case 0x29,0x40,0x41,0x42,0x4E:
        unit+0x1D1 -= dt                              # EVERY frame, even while the clip plays
        if rem != 0 return
        if dead(0x42D0E0) return
        0x4FEA80(100); 0x501190(0x3C,0,1); unit+0x1E1 = 0;  return }
```
`0x42D0E0` (dead) = `unit+0x135 (HP) < 1 && unit+0x120 == 0`. `0x4FEA80(100)` restores the stability meter to 100 (no knock-down is triggered; the zero case only fires at 0).
`0x5045F0` = clip remaining time: `now - anim+0x4C` is elapsed; when `anim+0x50` (called a loop flag here; corrected by i34 2.4: it is the cross-fade duration, KNOCKDN looping is not settled) is set elapsed is taken modulo the clip length (never 0), else `len - elapsed`, and 0.0 after the end. So `rem == 0` means "the clip has finished and is holding its last frame".

**Why the lock never seemed to expire:** `0x501190` (set action) refuses any new request except hit-reactions while in 0x29/0x40-0x42/0x4E when `unit+0x1D1 > 0 && unit != mainChar && unit+0x102 != 0` (`+0x102 == 1` for every spawned unit: all unit constructors write 1, e.g. `0x4C0AE6`, `0x79389D`; 0 only for the directly controlled hero), and DIE (0x2A) is rejected in that state too (`param_1 == 0x2A` -> return after the lock test, so a unit killed while down dies only when it gets up, via the direct `+0x215 = 0x2A` write above). Hit reactions (0x23, 0x26, 0x27, 0x28, 0x40-0x42) are rewritten to 0x29 DNATKED. The clip-end idle request of `0x52DAA0` is therefore discarded; the countdown in `0x7C7AB0` is the only exit.

**Exact timing (AI / non-hero):**
```
enter 0x40/0x41/0x42/0x4E (0x501190 @0x5020B0):  lock = FELL_DUR/5 + rand(FELL_DUR)   # DAT_00A3CC88 = 2500 -> 500..2999 ms
                                                    # (+ unit+0x1DD = max(+0x1DD, INVC_DUR=6000) when unit+0x104 > 3)
down phase    = KNOCKDN clip length                  # lock frozen while the clip plays
lock phase    = until lock <= -1:  lock -= dt each frame once the clip has finished (stays on the last pose)
stand-up      = on the first frame with lock < 0: stability := 100, action 0x3C STANDUP (clip), +0x1E1 := 0
then          = STANDUP clip end (rem == 0) -> 0x508B90(0,1) -> IDLE (1; 4 IDLE_BAT if +0x167 in {1,2}; 7 IDLE_T)
total down time ~ clip(KNOCKDN) + lock + dt overshoot + clip(STANDUP)
```
A DOWN attack (attacker action 0x22) landing on a unit in 0x40-0x42/0x29 sets `lock = 0`, action 0x29 DNATKED, `+0x1E1 = 1` (0x75DE87): the unit then stands up as soon as the DNATKED clip finishes (the lock is then `0 - dt < 0` on the next frame). A hit while down rewrites to 0x29 but does NOT reset the lock (0x501190 only writes `+0x1D1` for 0x40/41/42/4E). A second knock-down request while in 0x29 is also rewritten to 0x29.
**Hero under direct control** (`unit == mainChar && +0x102 == 0`): the lock is not tested by `0x501190`; `+0x1D1` still counts down every frame, but stand-up is simply "clip finished and not dead" (so the hero stands as soon as the KNOCKDN / H_DROP clip ends; the lock value is irrelevant). While the hero is dead (`0x42D0E0`) nothing happens here.
Units with 0x3B (a state reached only through other paths; not set by the player/AI code found): clip end -> `anim+0xB8 = 3`, stability 100, STANDUP.

CONFIDENCE: confirmed (decompile of `0x7C7AB0`, `0x501190`, `0x52C490`, `0x5045F0`, `0x42D0E0`, `0x4FEA80`). The one residual: whether the KNOCKDN clips are non-looping (they must be, or the unit would never stand); `rand(FELL_DUR)` range is `0x590540` (assumed 0..FELL_DUR-1, h3).

**GO SPEC (replaces the h3 safe approximation):**
```go
// per frame, per unit with an animation, before the idle/path logic:
switch u.Action {
case DNATKED, KNOCKDN, KNOCKDN2, KNOCKDN3, HDROP:
    if u.IsAIControlled() { // !(u == main && u.Ctl0x102 == 0)
        if clipRemaining(u) != 0 { return }          // lock frozen while the clip plays
        u.FallLock -= dtMs                           // int32
        if u.FallLock >= 0 { return }
        u.SetStability(100)
        if u.Dead() { u.Action = DIE } else { u.RequestAction(STANDUP); u.DownAtk = false }
    } else { // directly controlled hero
        u.FallLock -= dtMs
        if clipRemaining(u) != 0 || u.Dead() { return }
        u.SetStability(100); u.RequestAction(STANDUP); u.DownAtk = false
    }
case STANDUP, ATTACKED.. (0x25-0x28, 0x4A-0x4D):
    if clipRemaining(u) == 0 { u.RequestIdle() }
}
// RequestAction while in a down state, for AI units: drop everything except hit reactions
// (-> DNATKED) while FallLock > 0; DIE is dropped as well (death is applied by the direct write at stand-up).
// FallLock = FELL_DUR/5 + rand(FELL_DUR) is set when ENTERING 0x40/0x41/0x42/0x4E; DOWN attack sets FallLock = 0.
```

---------------------------------------------------------------------------
## 2. Mounted movement (0x43C5C0, 0x42D270, 0x42D300, 0x43C7D0)

### 2.1 The "modal" handler is the LADDER/CLIMB mode, not a horse mode
`ctl+0xCD` (short): set to 1 by `0x42D300(interactPressed)` (conditions: hero exists, `+0x1FD`(`0x42D690`) == 0 i.e. not already climbing, interact pressed, hero can act `0x500BA0`, `hero+0x213 != 1`): `0x5183D0(&dir)` finds the nearest object whose class (`obj type +0` ) is **0xB within 100.0 units** (`dir` = 1 near the top end, 0 near the bottom end), then `0x4FAB10(objId, 1, dir)` starts the climb; `ctl+0xCD = 1`, `ctl+0x9E = 0`, `0x42A770` (clear aim target +0x2DB/+0x2DD, +0x357), `0x42D180`. While `ctl+0xCD != 0`, the frame handler `0x42D270(.., centreMod, .., keyAngle, a5, a6)` replaces all movement: `0x436190(centreMod)` (Shift-centre), `0x42D560` (no-op), `0x42D5C0(keyAngle, a5, a6)`: if the hero can act, `task == 0x2F` (CLIMB) and a5/a6 set: key angle `< 0` or `> 180` (down) -> `0x445000` (climb down: actions 0x59/0x5A -> 0x5B/0x5D, or 0x5C at the bottom), else `0x518890` (climb up: 0x59/0x5A -> 0x61/0x63 (finish over the top) or 0x62/0x64; top test uses `_DAT_009D75C0 * 5.0 (4.5 for LAHIRE, ALENCON, JEAN_DE_METZ) + z`). Action ids 0x59-0x66 = C_* climb family. `0x4350F0` returns 0x2F (CLIMB) as task while `+0x1FD != 0`. So Q "modal handler 0x42D270" = ladder climbing; the Go port needs it only with ladder objects (class 0xB).

### 2.2 Mount / dismount (ctl+0xC4)
- **Mount** `0x43C7D0(interactPressed)` (Interact row id 0x11): hero not RTS-controlled, key edge, hero can act, `hero+0x213 != 1`, not mounted (`hero+0x1E2 == 0`); `id = 0x44F0B0(2)` (nearest unit of kind 2 = mount candidate), unit exists, its `+0x1E6 == 0` (free); `0x4FC220(id) == 1` performs the mount (`0x482930(mount, hero)`: `mount+0x1E6 = rider`, rider/mount `+0x102` copied from the rider, anim state 7 `0x6AF370(...)`, `0x6B1D80(1,..)`, `0x508B90`) -> `ctl+0xC4 = 1`, `ctl+0x9E = 0`, `0x42A770`, `0x43C480` (mounted camera). Mount-up animations: hero 0x4F H_MNT_L / 0x50 H_MNT_R (0x51/0x52 dismount side variants); while hero action in {0x4F..0x52} movement/look are skipped.
  > 2026-12-12 correction: i50 corrects the mount search: `0x44F0B0(2)` returns the first kind-2 unit scanning recno from the highest down within radius 70.0 (150.0 for elephants), not the nearest; if that unit has a rider the mount fails (i50 table row mount_play.go).
- **Dismount** `0x43C920(interactPressed)`: requires mounted hero, key edge, hero can act, `hero.action == 0x43` (H_IDLE) and mount action in {1,2,3} (idle), `hero+0x213 != 1`; `0x4FC220(0) == 1` -> `ctl+0xC4 = 0`. Forced dismount `0x43C500` (character switch etc.): `0x482930(mount, 0)` (clears `+0x1E6`, mount `+0x102 = 1`, mount goes AI again) and `ctl+0xC4 = 0`.
- Knock-off: the stability meter hitting 0 on a mounted hero (`0x4FEA80`, `0x430190` = `+0x1E2 != 0`) -> action 0x4E H_DROP instead of KNOCKDN (see sec 1; hero stands up when the clip ends).

### 2.3 Per-frame mounted controller `0x43C5C0(a1..a8)` (FPS and K/J, `ctl+0xC4 != 0`)
```
ctl+0x10 = scheme (1 J, 3 FPS, else K).  centre = 0x42FD60()  (= remaining ms of hero clip, 0 if no anim)
if key 0x13 pressed:               0x43B490(0)        # (item/spell key family) return 1
if key 0x14 pressed && !(DAT_A51800 & 0x30): 0x43B990(0)   # return 1
if key 0x11 (Interact) pressed and any of 0x43BEF0/0x43BD40/0x43BE40/0x43C210/0x43BC50/0x43BFE0/0x43C080 handled it: return 1
else:
   if !(scheme == 3 && DAT_00A5802C != 0):  0x436190(scheme != 3 ? centreMod : 0)      # Shift-centre (not in FPS)
   if 0x43C920(interact) == 0:                       # not dismounting this frame
       0x43CA90(lightKey, heavyKey)                  # mounted attacks (below)
       0x43DAB0(keyAngle, a6, centre, scheme != 3 ? centreMod : 0)   # steering (heading/turn), see 2.5
       0x43D7A0(moveCode, centreMod)                 # issue H_WALK / H_BACK / H_RUN (below)
return 1
```
**Mounted attacks `0x43CA90(light, heavy)`**: hero action `0x49` H_ATTACK with args `0x41` (light, "A" chain letter) and `0x42` (heavy, "B"): requires `hero+0x213 != 1` and an action row for 0x49 with the right chain letters (`0x416E30(0x49, DAT_009CFC30)`); the combo buffer `unit+0x227..` is checked against the action-table keys exactly like the on-foot controller ("AAA"/"BBB" restart the chain); the heavy attack charges `ENERGY_PT` of the 0x49 row `+0x18` scaled by `0x497E10(0x15, hero)/100` when the hero has an item in `+0x1C1`, only if `energy >= cost` (`0x4FE5D0(ep - cost)`), and plays `0x462810(0x42, ..)`; light plays `0x462810(0x41, ..)`. Input latching (`ctl+0x8E/0x8F` 0..3 edge states, `+0x92/+0x93` release flags, `+0x96` window flag, `+0x97` stamp, `+0x9B` 1=A 2=B) and the 250 ms reset of the chain flag (`unit+0x233 == -1` and `now - +0x23F > 250` -> 0) are identical to foot play. Timing window of the follow-up press: `unit+0x237 <= now - ctl+0x97 < unit+0x23B` (row `+0x24/+0x28` = chain window min/max, copied by `0x504010`).

**Move issuing `0x43D7A0(moveCode, centreMod)`** (preconditions: hero mounted, `hero+0x1EA != 0`, hero action not 0x4F-0x52, hero can act, not in an action for which `0x508AB0` (idle-ish 1-6, 8, 0x43, 0x59, 0x5A) is true while attacking):
- `task = 0x4350F0()`: scheme != J: **0x46 H_RUN** whenever mounted (K/FPS have no walk key); scheme J: stick class 0 -> 0x43 H_IDLE, class 1-2 -> 0x44 H_WALK, class 3 -> 0x46 H_RUN (not mounted: 0xB RUN for K/FPS, J: 0xA WALK for class 1-2, 0xB for 3). `moveCode < 0` forces 0x45 H_BACK.
- `moveCode == 0` (or task 0x43) -> stop `0x4533E0`: horse WALK 0xA or MOVE_B 0x10 -> hero 0x43 H_IDLE + horse 1 IDLE and the horse velocity zeroed (`anim+0x142/146/14A = (DAT_A69CD8,DAT_A69CDC,DAT_A69CE0)`, `+0x260 = -1.0`); horse RUN 0xB / TIPTOE 9 -> random (`0x590660() > DAT_00A3CCE4` [CHARMOVE value, not static]) hero 0x47 H_STOP_B + horse 0x3F STOP_B else 0x48 + 0x3E STOP; sets `+0x356 = 1` on both.
- walk: `0x470430(1)`: hero 0x44 H_WALK, horse 0xA (WALK), **`0x6B1D80(forward=1, cap 5.0, accel 40.0)`** (floats 0x40A00000 / 0x42200000);
- back: `0x470430(0)`: hero 0x45 H_BACK, horse 0x10 MOVE_B (clip `0x6AD980(.., 1)`), `0x6B1D80(0, 5.0, 40.0)`;
- run `0x466D50`: hero 0x44 (H_WALK anim), horse 0xA, and after the move has been held **1000 ms** (`ctl+...hero+0x1F1` stamp, set on the first call, cleared by every stop `0x4533E0`/`0x470430`) the gallop parameters `0x6B1D80(1, 10.0 (0x41200000), 55.0 (0x425C0000))` and the horse is re-issued action 10; before 1000 ms it uses (5.0, 40.0).
- FPS with the horse-locked camera (`DAT_00A5802C == 1`) uses key codes 0x14/0xC/0xD (back variants) to select `0x470430(0)` vs forward; the stored heading `ctl+0xC9 = hero heading` is refreshed after each issue.
- 0x6B1D80 stores `anim+0x2A2 (short forward flag)`, `+0x2A4 (float cap, m/s)`, `+0x2A8 (float accel)`. In the character servo `0x6A45A0` (0x6A5472-0x6A5916): when `+0x2A2 != 0` the walk-servo velocity term is replaced: `s = |v_h|`; `if cap - s > 0: servoVel' = dir*(cap - s); servoTarget' = dir*accel` (corrected by i34 2.1 / i38 2.2: the velocity is re-aimed at its own magnitude, `vel = dir*s`, `acc = dir*accel`, never `dir*(cap - s)`; steady speeds on flat ground are 4.53 / 6.23 m/s, the caps 5 / 10 are not reached) (`dir` = normalised `body+0x10E` walk direction, z forced 0), otherwise the ordinary servo (target velocity of the unit walk speed) applies; with flag 0 (back) the ordinary servo is used. **Net effect:** a free-accelerating horse with max speed 5.0 m/s (230.5 u/s) walking and 10.0 m/s (461 u/s) after 1 s of continuous movement, accel parameter 40 / 55. CONFIDENCE: strong-inference for the numbers (read from the call sites and floats), medium for the exact force line (the common force expression after the substitution was not re-derived).

### 2.4 Horse speeds for the player: summary
Walk 5.0 m/s, gallop 10.0 m/s after 1000 ms held, reverse = ordinary servo of the horse's own walk speed (not capped via 0x6B1D80); stop = instant (WALK/MOVE_B stop) or skid clips (RUN/TIPTOE). The unit-class speeds (`WalkSpeed` x dex x 1.3, g3) apply only to AI-driven horses and to the reverse case.

### 2.5 Turning on the horse
`0x43DAB0(keyAngle, centreMod?, centre, scheme-gated centreMod)` handles the mounted heading (it is the same routine as on foot; `local_c` = hero, `local_10` = mount; skipped unless the mount is not in 0x3E/0x3F stop clips and the hero not in 0x4F-0x52):
- FPS (`ctl+0x10 == 3`) with `DAT_00A5802C == 1` (horse-locked camera) and mount idle (1/2/3): camera pose h_dir follows the hero (`0x4384E0` branch: `h_dir = hero+0x1A`), the mouse-controlled yaw is applied via `0x43F000` (sec h1 3.5).
- K/J/FPS-free: `da = keyAngle - heading` normalised; per call the heading change is clamped to `TURN_ANG` (`DAT_00A33740` from `{CHARMOVE}`; 6 deg per h1) using `0x590B00(clamp)` `[-TURN_ANG*deg, +TURN_ANG*deg]` (`_DAT_009CF884` = 0.0174533 deg->rad; `DAT_00A500B6 * _DAT_009CFC24 * (angle - 90 or 270 - angle)` for the smooth K/J variant), and the new heading is written with `0x50ABD0`. `local_8+0xC5 = hero+0x1E * deg2rad` is stored as `ctl+0x314` heading for the camera. For `scheme == 3` with `DAT_00A5802C == 0` the key angle is first mapped (`0x590B00` mod 360 -> `A-90` / `A-270`) and the hero turns with the same clamp; `keyAngle == 270.0` (pure W) returns without turning.
- While `hero+0x213 == 1` (airborne) the turn is done in sec 3 below (<= 30 deg per call). CONFIDENCE: medium (structure and constants confirmed; the vector helper arguments are hidden).

---------------------------------------------------------------------------
## 3. `hero+0x213 == 1` (and `unit+0x213` in general)

**ANSWER: `unit+0x213` is the action-table "state" column 0 and equals 1 exactly while the unit is IN A JUMP (airborne after action 0x1A UP).** It is the first match key of the action-table row lookup `0x504010`: a row matches when `row+0 == unit+0x213`, `row+4 == unit+0x215` (action), `row+0x10 == unit+0x21B`, `row+0x14 == unit+0x21D` (state index, or 0). Writers (all via `0x500D10(unit, v)`, word): `0x501190`: reset to **0** on every hit/knock/die request (0x23-0x29, 0x2A, 0x3D, 0x40-0x42, 0x4A-0x4D); set to **1** when requesting action `0x1A` (UP = jump) with `+0x213 == 0` (@0x501FFA); set to **0** when requesting action `0x18` (DOWN, landing) with `+0x213 in {0,1}`; AI order executors `0x4BF5F0`/`0x4BF780` clear it; the unit constructors init 0 (`0x4C9A4E`, `0x4F85D0`). In `0x7C7AB0`: action 0x1A with `+0x213 == 1`: when the jump clip ends -> `0x501190(5 IDLEUP)`; in `0x52DAA0`: for non-class-2 units with `+0x213 == 1` and action != 0x1A when the clip has finished -> request DOWN (0x18), which resets it to 0; units with `+0x213 == 0` path-follow with RUN/WALK.
> 2026-12-12 correction: i53 refines this: `+0x213` is a latch, not a live airborne test. It is set by action 0x1A UP, cleared by DOWN 0x18 and by hit/knock/die requests, and stays 1 through IDLEUP until 0x52DAA0 requests DOWN (see i53 table row ai_play.go:555).
Consequences already seen in h1: while `hero+0x213 == 1` the hero cannot start moves/attacks/dodges/interact/mount/climb (`0x438110`, `0x437ED0`, `0x43C7D0`, `0x43C920`, `0x42D300`, `0x43CA90`, `0x470430`, `0x466D50` all test it), mouse look is disabled (`0x43F000` condition list), and the heading is steered in the air: in `0x4352F0`/`0x43DAB0` with `+0x213 == 1` and the anim-body field `+0x14A <= 0` (vertical speed, descending) the hero heading moves toward `0x42FE30(cam, keyAngle)` by at most `_DAT_009CFC04 = 30.0` degrees per call (shorter way around: if the angle gap `< 180` use it, else `gap + 360`; compares with 30.0), after the stick/keys; ground speed is re-projected: `anim+0x142/0x146 = (cos, sin)(heading) * |v_h|`, a per-controller handshake short (0/1/2) makes the re-steer happen once per jump (2 after the first steer).
CONFIDENCE: confirmed for meaning (writers read directly); steering details medium.
**GO:** add `Unit.Air phase` (0 ground, 1 jump), set on UP, cleared on DOWN/hit/die; gate hero input on `Air != 1`; one 30-degree-limited heading steer per jump.

---------------------------------------------------------------------------
## 4. K Shift-centre ease `0x4384E0` and the follow-camera initial pose

### 4.1 `0x4384E0(ctl)` (called once per frame from the six controller frame handlers `0x42B6E0, 0x447860, 0x434F40, 0x4338C0, 0x439090, 0x431520, 0x65EEE0`; i.e. per rendered frame at the original 500 fps loop)
```
if hero exists and DAT_00A48CEF == 0:                       # DAT_00A48CEF = cut-scene/pause freeze flag (read only)
    pose = slot[current](0x563C80(0x563DC0()) -> 0x423FE0)   # pose[4] = h_dir (rad) at pose+0x10
    if ctl+0x10 == 3 (FPS) && ctl+0xC4 (mounted) && DAT_00A5802C == 1:   # horse-locked camera
        pose.h_dir = hero.heading (+0x1A);  install 0x423F40;  if ctl+0x74 == 1: ctl+0x74 = 0
    else if ctl+0x74 != 0:                                   # 2 = Shift held, 1 = returning
        cur = turns(pose.h_dir / 0.0174533)                  # 0x5773E0: fraction of a turn = deg/360.0 (double @0x9D8680 = 360.0), +1 if <0
        tgt = turns(ctl+0x75 [deg, stored by 0x436190 as hero heading / 0.0174533])
        step = turns(40.0)                                   # 0x42200000 = 40.0 degrees
        reached = 0x577A20(cur, tgt, step)                   # moves cur toward tgt by min(step, shortest-way gap) (0.5 = half turn test, _DAT_009CF77C); returns 1 when |gap| <= step (snaps to tgt)
        pose.h_dir = cur_turns * 360.0 * 0.0174533
        install pose (0x423F40) if hero anim body +0x60 != 0 and 0x427D10() == 0
        if reached && ctl+0x74 == 1: ctl+0x74 = 0            # leaves "returning"; state 2 (held) keeps easing forever
```
`0x436190(held)`: `held == 0`: if `ctl+0x74 == 2` -> 1; `held != 0`: if `ctl+0x74` in {0,1} -> 2; always `ctl+0x75 = hero heading deg`. **ANSWER: step = 40.0 degrees per call (per frame), snapping when within 40 degrees; the camera yaw rotates the short way to the heading stored at lock time (`ctl+0x75`, updated every frame while Shift is held, so it tracks the live hero heading)**. At 500 fps that is effectively instant; at 30 Hz the max swing from 180 deg is 5 ticks. CONFIDENCE: confirmed (constants read), call frequency from the xrefs.
**GO:** `FollowCam.EaseToHeading(target)`: `d = wrap180(target - h); if |d| <= 40 {h = target; reached} else h += sign(d)*40` per controller call; state machine 0 free / 2 held (`target = live hero heading`) / 1 returning (stop when reached).

### 4.2 Who calls `0x563A20` first, and the initial pose
- `0x563A20(this=camManager 0xA48CC0, heroId)` has ONE caller, `0x44C800` (the per-frame render/world update), executed every frame only while `0x563DC0()` (current slot index, `camMgr+0x2F`) `== 0`, and only when `camMgr+0x2F` ... `param_1+0x2F`-style guard `*(this+0x2F) == 0`. It: loads slot-0 pose (`0x423FE0`), sets position = hero position (`0x4FEDB0`) with `z += _DAT_009CFC18 = 50.0` (pivot height), **if `DAT_00A5B9F8 != 3` (not FPS): `v_dir = DAT_00A0BBE8` (0x3E449809 = 0.191986 rad = 11 deg; `DAT_00A0BBEC` = 0x3E860A92 = 15 deg when `hero+0x1E2 != 0` mounted)**, and always `dist = DAT_00A0BBF0` (0x433B8000 = **187.5**; mounted `DAT_00A0BBF4` = 187.5), then writes it as the TARGET pose (`0x423EC0(slot+0xA0.., pose)` if `0x41A900` says it changed).
- Camera manager construction `0x5615C0` (mission/world init): all 6 slots get the default pose from `0x616D50`: `memset 0x28`, then **h_dir (pose[4]) = 0, v_dir (pose[5]) = 0, roll = 0, dist (pose[7]) = 100.0 (0x42C80000), FOV tan (pose[8]) = 1.0, ortho (pose[9]) = 1.0**, x y z = 0; `0x423E70` blend modes 1 (instant); current slot `camMgr+0x2F = 3` (debug camera) at construction; per-slot collision smoothing params `+0xA4 = 0, +0xA8 = 0x3EDF66F3 (0.4373), +0xAC = 30.0 (0x41F00000), +0xB0 = 100.0, +0xB4 = 0x3F490FDB (pi/4), +0xB8 = 25.0, +0xBC = 10.0` on slot 0 (`camMgr+4` base). The mission loader `0x41BF40` then calls `0x429860(0)` (switch slot 3 -> 0; only 3 -> 0 is allowed from slot 3), `0x5639F0(heroId)` (follow target id into `camMgr+8`), `0x561350`, `0x5615C0` ... and `0x405xxx` `DAT_00A47C36 = main character id`.
- **ANSWER for the initial FPS pitch:** nothing sets slot-0 `v_dir` in FPS (`DAT_00A5B9F8 == 3`) at mission start, so it stays at the default-pose value **0.0 rad (horizon-level)** until the first mouse movement (pitch range -20..+35 deg); h_dir starts 0.0 and is then driven by the hero heading (`0x4352F0` writes `pose.h_dir` with `0x423F40` each frame). In K/J mode the pitch is 11 deg (15 mounted) from the first frame and distance 187.5. The follow pivot is the hero origin + 50.0 in z every frame (no lag). Caveat: a cut-scene or `0x42B3C0` range-mode entry can replace slot 0 pose; script `camera` built-ins were not rechecked. CONFIDENCE: strong-inference (default-pose constructor + absence of any other writer; no runtime capture).
- Reset on mission start for the Go port: `Pose{h:0, v:0 (FPS) | 11deg (K/J), dist:187.5 after the first 0x563A20, pivot hero+50}`; the camera "reset" is just that first frame.

---------------------------------------------------------------------------
## 5. J (joypad) mapping in `0x430480` / `0x432D30`

(Layer is the DirectInput joystick wrapper at `0x597xxx`; `DAT_00A516E4`/`E0`/`DC` are the MOUSE accumulators (wheel / dy / dx), not pad data. The pad is read through the helpers below. `0x432D30` is the J key pass; `0x430480` dispatches on `ctl+0x10 == 1`.)
Raw device model: for logical axis `i` (0 = X, 1 = Y, 4 = POV-X, 5 = POV-Y) `0x597E00(i, &min, &max)` returns the calibrated range (axis 4/5: fixed -127..127); `0x597C80(i)` is the raw value: axes 0/1 straight from the DI state; axes 4/5 are the **POV hat** converted to +-127 from hundredths of a degree (hat 4500, 9000, 13500 -> X +127; 22500, 27000, 31500 -> X -127; Y: 31500, 0, 4500 -> -127; 13500, 18000, 22500 -> +127; centred (-1) -> 0), so the hat acts as a second 8-way stick. A negative axis mapping (`char at dev+0xB2+i < 0`) means a keyboard-emulated axis.
Functions (all constants read with `m:`):
- **Stick angle `0x433AF0`**: `cx = (min0+max0)/2`, `cy = (min1+max1)/2` (int division), `dx = x - cx`, `dy = y - cy`; `dx==0 && dy<0` -> 90.0; `dx==0 && dy>0` -> 270.0; both 0 -> -1.0 (no direction); else `angle = atan2(-dy, dx)` in degrees [0, 360). So 90 = stick up (forward), 0 = right, 180 = left, 270 = down. (Same angle convention as the K/FPS key angles: W = 270 in the horse-locked FPS table is a different layer.)
- **Magnitude class `0x433930`**: `m = max( |dx|*16 / (max0-min0), |dy|*16 / (max1-min1) )` (integer math, abs via `0x7B29A4`); class **0 if m < 2** (dead zone: |d| < 12.5% of the full axis range, i.e. 25% of half-range), **1 if m == 2** (12.5-18.75%), **2 if m == 3 or 4** (18.75-31.25%), **3 if m >= 5** (>= 31.25% of full range = 62.5% of half-range, "full tilt"). Class 1/2 = walk (H_WALK 0x44 / WALK 0xA), class 3 = run (H_RUN 0x46 / RUN 0xB); class 0 = idle.
- **Digital 8-way code `0x598040`** (gait/direction code): `dxd = 0x597F70(0)`, `dyd = 0x597F70(1)` (each -1/0/+1; if both 0 the POV hat axes 4/5 are used). `0x597F70(a)`: `c = (min+max)/2`, `lo = (min-c)*13/100`, `hi = (max-c)*13/100` (`0x592170` = a*b/c, 64-bit); `-1 if raw < c+lo`, `+1 if raw > c+hi`, else 0 (**13% digital dead zone** of the half range). Code table `(dx,dy)`: (-1,-1) 0x0A, (-1,+1) 0x0C, (-1,0) 0x1C, (+1,-1) 0x0B, (+1,+1) 0x0D, (+1,0) 0x22, (0,-1) 0x25, (0,+1) 0x14, (0,0) 0. (y = +1 is screen-down/back: 0x14/0x0C/0x0D are the back variants tested by `0x43D7A0`; 0x1C/0x22 = pure left/right turn.)
- **Buttons**: `0x4CB820(1, id)` edge/state and `0x4CB6D0(1, id)` held for device 1 (the J scheme): id 2 = button A = "Center camera" (strafe/dodge modifier, `iVar8` in `0x432D30`), 0xC = Defend, 0xD/0xE = light/heavy attacks (both together -> energy attack flag `local_24`), 0x10 = Space/jump (hold-time `ctl+0x9E += dt`, released/held >= `DAT_00A3374C` threshold -> jump size), 0x11 = Interact, 0x12 = (key 0x12 -> `uVar7` range-mode toggle), 0x13/0x14 = item keys, 0x30/0x31 = zoom +/-.
- **Double-flick (dodge/dash) recogniser** in `0x432D30` (angle `a`, class `c`, button A held `b`): `85 <= a <= 95 && c == 3` -> tap code **4** (forward dash/charge; no button needed); `265 <= a <= 275 && c == 3 && b` -> **5** (back jump 0x15 JUMP_B); `175 <= a <= 185 && c == 3 && b` -> **6** (left, 0x17 JUMP_L); `(a <= 5.0 || a >= 355) && c == 3 && b` -> **7** (right, 0x16 JUMP_R) (`9CFBD8` 85.0, `9CFBD4` 95.0, `9CFBD0` 175.0, `9CFBCC` 185.0, `9CFBC8` 265.0, `9CFBC4` 275.0, `9CFBC0` 355.0, `9CF878` 5.0). A flick counts as the **second tap** if the same code was seen within **300 ms** (`now - ctl+0x86 < 300`) and the stick returned to class < 2 in between (`ctl+0x8A` set when `class < 2` while a code is pending). The pending code is `ctl+0x82`, stamp `ctl+0x86`.
- Movement from the stick: `angle` (0x433AF0) is passed as the key angle to the same chain as K (camera-relative heading `0x42FE30`), `class != 0` = move (class 3 = run/H_RUN), `class 0` = stop; with the centre modifier (button A) held and `class != 0` -> `0x436190(1)` + strafe table `0x438110` (h1 sec 2.2) exactly as K.
**Go wiring spec:** read axes 0/1 as integers with a calibrated min/max (centre = integer midpoint); `class = |d|*16/range` thresholds {<2:0, 2:1, 3-4:2, >=5:3}; angle = `atan2(-dy, dx)` deg [0,360) with the special cases above (dy>0,dx==0 -> 270; dy<0,dx==0 -> 90; centred -> none); flicks per the 85/95/175/185/265/275/355/5 windows with the 300 ms second-tap rule; POV hat = second digital stick (+-127); digital dead zone 13%.
CONFIDENCE: confirmed for 0x433AF0/0x433930/0x598040/0x597F70/0x597E00/0x597C80 and the tap windows; the DirectInput range acquisition (`*(dev+0x5E/0x86)` filled from the DI axis caps) was not traced and the exact button-id-to-physical-button mapping is a config table.

---------------------------------------------------------------------------
## 6. Corrections / status updates for other docs
- Q2.26: **closed** (sec 1). The earlier statements "there is no decrement" (h3 sec 3, S09, REMAINING B1, doc 10) are wrong: the decrement is in `0x7C7AB0` (switch case 0x29/0x40/0x41/0x42/0x4E, two copies). The Go "safe approximation" (stand at clip end, lock ignored) is wrong for AI units: they lie for `clip + lock` ms.
- Modal handler `0x42D270` = ladder climbing (class 0xB objects), not a horse/transition mode.
- `hero+0x213 == 1` = jump phase (action-table column 0).
- `0x5045F0` ("heroVal") = remaining ms of the current action clip (0 at end/no anim; loops never reach 0).
- Initial FPS pitch = 0 (default pose), K/J pitch 11/15 deg from frame 1.
- Still open: exact force line of the horse cap/accel servo (sec 2.3), `DAT_00A3CCE4` (stop-skid probability), `0x42D690`'s role (it is `unit+0x1FD` = "attached ladder/climb object id", not an alt-gait flag), TURN_ANG exact use on the horse.
