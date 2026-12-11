# h1 - Player controller (Ghidra, joan.exe) - Q2.20, Q2.15, Q2.30, Q4.7

All addresses are VAs in joan.exe. Constants were read with `m:` and are given with their addresses. Notation: `ctl` = the controller object (`this` of `0x42E1A0`); `hero` = the unit record; `pose[4]` = camera `h_dir` (radians), `pose[5]` = `v_dir`; `dt` = `DAT_00A500B6` = `sys+0x2E` (see sec 0.4).

## 0. Corrections to g4 / S03 (read these first)

0.1 **`ctl+0x10` is the control SCHEME, not "normal / aim mode".** `0x42E1A0` switches on it and `FUN_004CB820(mode, id)` / `FUN_004CB6D0(mode, id)` use the same value as the column of the key table (row stride 0x30; DEFAULTK row `id` is 1-based):

| `ctl+0x10` | scheme | handler | key column read by `0x4CB820` / `0x4CB6D0` |
|---|---|---|---|
| 0 | **K** (keyboard) | `0x4343E0` | `row+0x24` (K_KEY) |
| 1 | **J** (joypad) | `0x432D30` | `row+0x28` (J_KEY), `row+0x22` (joypad button) |
| 2 | (none: table returns 0) | `0x438B30` | - |
| 3 | **FPS** (keyboard + mouse) | `0x430480` | `row+0x2C` (FPS_KEY), `row+0x23` (mouse button) |
| 4 | RTS | `0x440B30` | previous scheme kept in `ctl+0x14` |

`4cb820` = "pressed this frame" (edge), `4cb6d0` = "held". The scheme comes from CONFIG `+0x6B` (`DAT_00A58023`, options object 0xA57FB8): `0x42DE70` calls `0x42E040(DAT_00A58023, 0)`; value 1 (J) falls back to 0 if no joystick (`*DAT_00A51806 == 0`); the "Default" button of the options screen sets it to **3** and the shipped CONFIG.DAT has **3**. So **FPS is the default scheme** and `0x430480` is the FPS controller, NOT an aim mode. Mouse look therefore runs in normal play (see sec 3).

0.2 Flags inside the controller (all three scheme handlers test the same ones):
- `ctl+0xAC` (`param_1+0x2B` dwords) = **RANGE / AIM mode** (bow). Set by `0x42B3C0` (the "Range mode toggle" key, DEFAULTK row 18 = id 0x12): hero action 1 (stop), camera slot 1 (`0x429860(1)`), `ctl+0xB1` = hero heading in degrees, `ctl+0xAD` = same in radians, action 0x30 if the hero has a ranged weapon. Left by `0x42B6E0` (same key again) / fire `0x42BA40`.
- `ctl+0xC4` (`param_1+0x31` dwords) = **MOUNTED (horse)**. Set by `0x43C7D0` (Interact key, row 17 = id 0x11, near a free mount; sets hero `+0x1E2` = mount id), by the character switch `0x432300` when the new hero is mounted (`0x430190`), cleared by `0x43C500` / `0x43C920` (dismount). g4's "scoped, x2 sensitivity" is actually "mounted, x2 sensitivity". `0x430190` also selects the mounted camera tuning (pitch 15 deg, dist `DAT_00A0BBF4`) and the mounted gaits 0x43/0x44/0x46.
- `ctl+0xCD` (short) != 0 -> `0x42D270` (modal/transition handler; not decoded; all movement is skipped).
- `ctl+0x74` (byte, `param_1+0x1D` dwords) = camera-centre / strafe-lock state: 0 free, 2 locked (key held), 1 returning. `ctl+0x75` (float) = hero heading deg stored while locked. Written only by `0x436190` and reset to 0 by `0x4384E0` when the camera has eased back (K/J only; FPS calls `0x436190(0)` every frame so the state stays 0).
- Other fields: `ctl+0x82` / `+0x86` = double-tap memory (key id, clock), `ctl+0x9E` = jump hold ms, `ctl+0xA8` = run-start clock (`0x437ED0`), `ctl+0xE1` = mouse sensitivity float (set only by `0x432250`, see sec 3.4).
- Options object (0xA57FB8) fields read by the controller: `+0x6B` scheme, `+0x6F` (`DAT_00A58027`) mouse sensitivity option (float -1..1), `+0x73` (`DAT_00A5802B`) **invert Y** (0/1), `+0x74` (`DAT_00A5802C`) **mounted mouse mode** (1 = camera locked to horse heading, 0 = free camera with a limit), `+0x76` (`DAT_00A5802E`, float) **max angle camera vs horse** (default 90.0). Defaults (options "Default" button, `0x745B10`): sens 0.0, invert 0, `+0x74` unchanged-radio default 0, `+0x76` 90.0 (shipped CONFIG.DAT: scheme 3, sens 0.0, `+0x73`=0, `+0x74`=0, `+0x76`=90.0).

0.3 **Camera drift (`0x4352F0`) is NOT limited to hero states 0x18/0x1A.** The last block applies for any hero state except {0x2B,0x2C,0x2D,0x4F,0x50,0x51,0x52}; the 0x18 / 0x1A blocks (0x18 and 0x1A are the guard/defend states) are extra, duplicated heading code. The reason the camera does not spin in FPS is that FPS only calls `0x4352F0` with a = 90 (W alone) or -1, for which delta = 0. In K and J it applies to every direction (sec 2.2).

0.4 **`DAT_00A500B6` = `sys+0x2E` = real frame time in integer milliseconds** (`sys` = 0xA50088; written in the main loop `0x499960`: `dt = now - last`, clamped to <= 1000; **33 when the deterministic flag `DAT_00A3A30C` is set**). `sys+0x36` (`DAT_00A500BE`) = `ftol(dt * sys[+0x44])` = game-clock step (sys+0x44 = game speed 0/1/2...), `sys+0x32` (`DAT_00A500BA`) = game clock += that. So zoom (`0.6`/ms), drift (`3.4906585e-5` rad per ms per degree-of-delta) and every `dt * k` in the camera code are per REAL millisecond. This closes the "dt unit" question of g4.

0.5 **Input step cadence.** `0x499960` runs `Render (0x4D48F0) -> hotkeys + controller (0x52F930 -> 0x42E1A0) -> 0x4D8560 (zero the mouse accumulators) -> copy/zero the last-event deltas` once per loop iteration in which the 2 ms frame timer elapsed (`FUN_0058A830(500,500,0,..)`, `FUN_0058ACB0` is always true because `+0x2C` is 0), i.e. **once per rendered frame, not per 30 Hz tick**. Every `ftol` in the controller therefore truncates the PER-FRAME mouse accumulation (Q2.30).

## 1. DirectInput mouse (writer of the dx/dy globals)

DirectInput object = global at **0xA516B0** (class built by `0x592380`; mouse = `IDirectInputDevice8` at `+0x0C`, buffered `DIPROP_BUFFERSIZE = 200`, axis mode `DIPROPAXISMODE_REL (1)`, cooperative flags 5, keyboard at `+0x10`). The poll `0x594F90` (called from `0x421B60` every loop iteration) calls `GetDeviceData` (vtbl `+0x28`, `0x14`-byte records, max 200) for mouse and keyboard and merges them by timestamp. Per mouse axis event (`case 0` = X, `4` = Y, `8` = wheel) with `v = FUN_00595A70(raw)` (**identity function**: no scaling, no smoothing, no acceleration):

| address | field | semantics |
|---|---|---|
| `0xA516C4/C8/CC` (`obj+0x14/18/1C`) | virtual cursor x/y/z | `+= v`, clamped to the cursor rectangle (used by RTS / UI) |
| `0xA516DC/E0/E4` (`obj+0x2C/30/34`) | **last event's** dx / dy / wheel | `= v` (ASSIGNED, not summed); zeroed after the frame's controller run (`0x499960`), previous frame copied to `0xA516E8/EC/F0` |
| **`0xA516F4 / F8 / FC`** (`obj+0x44/48/4C`) | **sum of all dx / dy / wheel events since the last input step** | `+= v` per event; zeroed by `0x4D8560` right after the controller ran |

So `DAT_00A516F4` / `F8` = per-frame accumulated raw mouse counts (right = +x, down = +y). The mounted look (`0x43F000`) and the zoom wheel read the LAST-EVENT fields (`0xA516DC/E0/E4`); on-foot look (`0x431790`) and range-mode look (`0x42BCD0`) read the accumulated `F4/F8`.

## 2. Q2.20: the controllers

### 2.0 Shared helpers
- **Screen angle `a` (degrees, `0x431570(fwd, back, left, right)`)**: `left && right` cancels both; then (L=left, R=right): fwd+L 135, fwd+R 45, fwd 90, back+L 225, back+R 315, L 180, R 360, back 270, none -1. (`a` = CCW from screen-right, forward = 90.)
- **Gait code `g` (`0x431680`, same args)**: left&&right cancel; fwd+L 0x0A, fwd+R 0x0B, fwd 0x25, back+L 0x0C, back+R 0x0D, L 0x1C, R 0x22, back 0x14, none 0.
- **Camera-relative heading (`0x42FE30(pose, a)` -> degrees)**: `hd = pose.h_dir / (pi/180)` (`0x9CF884` = 0.01745329), `while hd < 0: hd += 360`; `r = ftol(hd + a - 90.0)` (`0x9CFBA8` = 90.0; `ftol` truncates toward zero); `r = r % 360` (C remainder); `while r < 0: r += 360`; return float(r). **Integer degrees. Forward (a = 90) gives the camera heading, left (180) camera+90, right (360) camera+270 = camera-90, back (270) camera+180.** `h_dir` is the camera yaw in the same convention as the hero heading (hero forward = (cos h, sin h)), so a camera at h looks along the hero heading h.
- **Hero heading setter `0x50ABD0(deg)`** = `hero+0x1E = deg` (float, degrees, immediate, no turn rate). `0x4FF870(rad)` sets the radian twin at `hero+0x1A`; `0x50AC00` returns `hero+0x1E`.
- **Move task issue `0x501190(task, 0, 1)`** (hero action change): `0x0B` run, `0x0A` walk, `0x01` idle, `0x0E` strafe left, `0x0F` strafe right, `0x10` walk back, `0x11` forward-left, `0x12` forward-right, `0x13` back-left, `0x14` back-right, `0x15` dodge back, `0x16` dodge right, `0x17` dodge left, mounted `0x46` run / `0x44` walk / `0x43` idle, `0x2F` (alternate gait when `0x42D690() != 0`, unresolved flag). Range mode uses `0x5124B0(task)` with the same task ids for the aim stance.
- **Gait chooser `0x4350F0`** (K, FPS, RTS: `ctl+0x10 != 1`): mounted (`0x430190`) -> `0x46`; else `0x42D690() == 0` -> `0x0B` else `0x2F`. J (`ctl+0x10 == 1`): switch on the stick magnitude class `0x433930()`: 0 idle (1, mounted 0x43), 1/2 walk (`10`, mounted `0x44`, alt `0x2F`), 3 run (`0x0B`, mounted `0x46`).
- **`0x437ED0(g, walkModifier)`** (issue the straight move): if `0x500BA0()` (hero can act) fails, nothing. `task = 0x4350F0()`; if walkModifier: `0x0B -> 0x0A`, `0x46 -> 0x44`. If `g == 0` (no direction) or hero state in {0x2B,0x2C,0x2D} or `hero+0x213 == 1`: clear `ctl+0xA8` when task == 1; and if the hero is in a move state {0x0B,9,0x46,0x44,0x45,0x0A} and `g == 0` -> stop: `0x508B90(0,1)` (range mode: `0x5124B0(1)`). Else: `if task == 0x0B && ctl+0xA8 == 0: ctl+0xA8 = clock`; issue `0x501190(task, 0, 1)` (range mode `0x5124B0(task)`).
- **Strafe table `0x438110(fwd, back, left, right)`** (returns 0 and does nothing unless `0x500BA0()` and `hero+0x213 != 1`; not in range mode: `0x501190`, in range mode `0x5124B0`): fwd only -> `0x437ED0(0x0C, 1)` (walk forward, i.e. task 0x0A); back only 0x10; left only 0x0E; right only 0x0F; fwd+left 0x11; fwd+right 0x12; back+left 0x13; back+right 0x14; any other combination (fwd+back, 3 keys) -> no task (return 0). Note the hero HEADING is not touched.
- **`0x436190(held)`**: held == 0: `ctl+0x74: 2 -> 1`; held != 0: `ctl+0x74 = 2` (if it was 0 or 1) and `ctl+0x75 = hero heading deg`.
- **Zoom `0x438720(code)`** (code 1 = in, 2 = out; wheel and keys, all schemes): `dist = dist -/+ dt * 0.6` (double `0x9CFC40` = 0.6, so 0.6 units per real ms), snap to [80.0 (`0x9CFC38`), 350.0 (`0x9CFC1C`)], stored into BOTH `DAT_00A0BBF0` and `DAT_00A0BBF4`. FPS/J decide `code` as: wheel `DAT_00A516E4 > 0 -> 1`, `< 0 -> 2` (last wheel event, magnitude ignored), then keys override: id 0x30 (row 48 "Zoom in") -> 1, id 0x31 -> 2 (0x31 wins).

### 2.1 FPS controller `0x430480` (ctl+0x10 == 3), step by step

Keys (default FPS column): id 4 W (fwd), 5 S (back), 6 A (strafe left), 7 D (strafe right), 10 Shift (Walk, held), 12 Q ("Defend", FPS_KEY 0x10), 13 mouse1 (light, edge), 14 mouse2 (heavy, edge), 15 C ("Energy attack", FPS_KEY 0x2E, edge), 16 Space (Jump, held), 17 Interact (edge), 18 Range toggle (edge), 19/20 HP/EP item (edge), 21 "Chain" (edge), 0x30/0x31 zoom, 3/2 "Center camera" (no FPS key).

Per frame, with `ctl+0xAC == 0` (not range) and `ctl+0xC4 == 0` (not mounted) and `ctl+0xCD == 0`:
1. Edge inputs: `lt = edge(13)`, `hv = edge(14)`, `rng = edge(18)`, `chain = edge(21)`, `en = edge(15)`, `defend = held(12)`; held fwd/back/left/right = ids 4/5/6/7; walk = held(10).
2. Jump hold: if held(16): `ctl+0x9E += DAT_00A500BE (ms)`; `jumpNow = ctl+0x9E >= JUMPMAXD (DAT_00A3374C = GAMEPLAY.RES {CHARMOVE}[JUMPMAXD] = 100 ms)`; if jumpNow save `hold = ctl+0x9E`, reset to 0. If not held and `ctl+0x9E > 0`: `jumpNow = true, hold = ctl+0x9E, ctl+0x9E = 0` (release triggers the jump).
3. `a = 0x431570(fwd, back, left, right)`, `g = 0x431680(...)`, `moving = 3 if any of the four held else 0`.
4. **Double-tap**: if `ctl+0x82 != 0 && clock - ctl+0x86 < 300 && edge(ctl+0x82)`: `tap = ctl+0x82` (4/5/6/7). Then if a key event happened this frame (`DAT_00A51D5E != 0`): `ctl+0x82 = first of 4,5,6,7 that is edge-pressed, else 0`; `ctl+0x86 = clock`.
5. Edge items: edge(19) -> `0x43B490(0)` (HP item); edge(20) and `(DAT_00A51800 & 0x30) == 0` -> `0x43B990(0)` (EP item).
6. Interact edge (id 17) and none of `0x43BEF0 0x43BD40 0x43BE40 0x43C210 0x43BC50` consumed it -> `0x43BFE0`, `0x43C080`.
7. If `DAT_00A500D2 == 0` (input locked): return 0.
8. In this order, the first that returns nonzero ends the frame (return 1): `0x42B3C0(rng)` enter range mode; then `0x436190(0)`, zoom `0x438720(code)`; `0x436380(defend)`, `0x4363A0(defend)`, `0x436250(defend)` (guard); `0x437910(energy)` where `energy = en || (lt && hv)`; `0x4367C0(lt, hv, tap == 4)` (light/heavy attacks, forward double-tap = dash/charge variant); if the hero exists and `0x5091D0() == 0`: `0x43C7D0(edge17)` (mount), `0x42D300(edge17)`, `0x437B60(jumpNow, g class, a, hold)` (jump, impulse `5000 + 5000*min(hold,100)/100`).
9. **Dodge on double-tap**: `tap == 5` -> task 0x15, `tap == 7` -> 0x16, `tap == 6` -> 0x17, only if `0x500BA0()`, `hero+0x213 != 1`, `hero state not 5/6`, `hero+0x2F1 != 0`, `0x416DC0(task) != 0`; always return 1 for a recognised tap.
10. `0x438820(chainKey)` (chain/combo continue); if it returned nonzero: return 1.
11. **Movement** (only reached when nothing above consumed the frame):
    ```
    if left || right:                      # A / D (strafe keys)
        if left && right: return 1
        0x438110(fwd, back, left, right)   # strafe tasks, heading untouched
    elif back:                             # S alone (or S+W, see 0x438110: fwd+back -> nothing)
        0x438110(0, back, 0, 0)            # task 0x10 (walk back), heading untouched
    else:                                  # W alone or nothing
        if 0x428b70()==0 and 0x5091D0() != 0: 0x508B90(0,1)   # stop when idle
    if !left && !right && !back:
        0x4352F0(a, moving, heroVal)       # W: heading = camera heading (a = 90) or a=-1 -> no heading change
    0x431790(a)                            # MOUSE LOOK (every frame, see sec 3)
    if !left && !right && !back:
        0x437ED0(g, walk)                  # W alone: task 0x0B run, or 0x0A when Shift (walk) is held
    ```
    **Summary of FPS movement**: hero heading is changed only by (i) mouse look, which rotates the hero AND the camera together, (ii) W alone, which sets heading = trunc(camera_deg) (a = 90, no drift because delta = 0). A/D/S and diagonals never turn the hero: they issue the strafe tasks 0x0E-0x14 (the unit moves relative to its own heading, which equals the camera heading). Walk (Shift) only affects plain forward (task 0x0A instead of 0x0B); it has no effect on strafe/back tasks.

Mounted (`ctl+0xC4 != 0`, FPS): `0x43F000(a)` (mouse look, sec 3.5), zoom `0x438720`, then `0x43C5C0(...)` (mounted movement/dismount/attacks; not decoded). If `DAT_00A5802C != 0` the key angle is rebuilt as `D -> 0, A -> 180`, else mouse-x sign (`DAT_00A516DC > 0 -> 0`, `< 0 -> 180`), else `W -> 270`, `S -> 90` (note: forward = 270 when mounted with the horse-locked camera) and `g = 0x431680(fwd, back, right, left)` (left/right swapped).

### 2.2 K controller `0x4343E0` (ctl+0x10 == 0)

Keys (K column): 4 Up (fwd), 5 Down (back), 8 Left, 9 Right, **3 = Shift ("Center camera on main character", held)**, 12 Defend (K_KEY 0x12 = E), 13 Q light, 14 W heavy, 15 S energy, 16 Space jump, 17 R interact, 18 Z range, 0x30/0x31 keypad +/-. There is NO walk key in K and no strafe key.
- `a = 0x431570(up, down, left(8), right(9))` (same angle table, so Left arrow = a 180, Right = 360), `moving = 3 if any of the 4 held else 0`.
- `g`: 0x25 if `up || left || right`, else 0x14 if `down`, else 0 (diagonals incl. back+left are 0x25).
- Double-tap: id sampling differs: if `DAT_00A51D5E != 0`: `cur = 4 if edge(4)`; else if `shift` held: `5 if edge(5)`, `6 if edge(8)`, `7 if edge(9)`, else 0; if `ctl+0x82 != 0 && clock - ctl+0x86 < 300 && ctl+0x82 == cur`: `tap = cur`; then `ctl+0x82 = cur; ctl+0x86 = clock`. So dodges need **Shift + double-tap of Down/Left/Right** (tap 5 = back 0x15, 6 = left 0x17, 7 = right 0x16); forward double-tap (4) is the dash variant of `0x4367C0` and needs no Shift.
- Same early chain as FPS (items, interact, `0x42B3C0`, `0x436190(shift)`, zoom, guard, attacks `0x4367C0(lt, hv, tap==4)`, energy `0x437910(en)`, mount, interact, jump `0x437B60` only when **exactly one** arrow key is held (`up+down+left+right == 1`, the jump takes `a` = that single direction), dodge).
- **Movement**:
  ```
  if shift && g != 0:  0x436190(1); 0x438110(up, down, left, right)      # Shift + arrows = strafe tasks, camera locked behind hero (ctl+0x74 = 2)
  else:                 stop when idle (0x508B90(0,1));
                        0x4352F0(a, moving, heroVal)                      # heading = camera-relative angle, camera DRIFT (sec 2.3)
                        0x437ED0(g, shiftHeld)                            # task 0x0B (run); shift cannot be held here when g != 0
  ```
  So in K the arrows are camera-relative like WASD in FPS: Up runs along the camera heading; Left/Right (a = 180/360) run perpendicular to the camera while the camera swings around (drift), Down runs towards the camera (heading = camera + 180, a = 270, no drift).

### 2.3 Camera drift and heading in `0x4352F0(a, moving, heroVal)` (K, J, and FPS W-alone)

```
if hero state in {0x2B,0x2C,0x2D,0x4F,0x50,0x51,0x52}: return          # also returns when 0x428b70() (RTS-controlled)
cam = pose of current slot (0x563DC0 -> 0x563C80 -> 0x423FE0)
... (state 0x18 block, state 0x1A block: duplicated heading + guard-walk velocity, see below)
if moving != 0 and a != -1:
    if hero+0x213 == 1:  heading eases towards 0x42FE30(cam, a) in steps of at most 30 deg  (_DAT_009CFC04 = 30.0) -- riding/vehicle-style control, exact meaning of +0x213 unresolved
    else:
        0x50ABD0( 0x42FE30(cam, a) )                                  # hero heading, integer degrees, uses h BEFORE the drift
        if ctl+0x74 == 0 and current camera slot == 0:
            delta = (a < 180) ? a - 90 : 270 - a                      # degrees; a=90/270 -> 0; 180 -> +90; 360 -> -90; 135/225 -> +45; 45/315 -> -45
            h += dt_ms * 3.4906585e-5 * delta                         # _DAT_009CFC24 = (pi/180)/500
            wrap h to [-pi, pi] (2*pi = _DAT_009CF9D4), write back to slot 0 (0x423F40)
if param_2(moving) != -1: ctl+0x126A = a                              # remembered
```
Drift rate: 90 deg of delta = 0.0031416 rad per ms = **180 deg/s**; half of that for diagonals. Positive `h` is CCW, so Left makes the camera turn left (CCW), Right right.
Guard states: state 0x18 (guard idle) re-sets the heading from `a` the same way (and drifts the camera); state 0x1A (guard-walk, only if `heroVal > 180.0`) additionally writes the walk velocity `hero_body+0x21C/0x220 = unitvec(heading) * (moving * 0x578 = 1400)` (0x578 = 1400). State 0x1C (aim hold) with `a != -1`: the heading target is `ctl+0x126A +- 45.0` when the stored angle lies outside the +-(50..) window (`_DAT_009CFC10`=315.0, `_DAT_009CFC14`=45.0, `_DAT_009CFC18`=50.0, `_DAT_009CFC20`=10.0, `_DAT_009CFC1C`=350.0, `_DAT_009CFC0C`=-90.0, `_DAT_009CFC08`=450.0): unresolved detail, rarely reached.

### 2.4 J controller `0x432D30` (ctl+0x10 == 1)
Same skeleton as K with the stick instead of keys: `angle = 0x433AF0()` (stick angle in degrees), `class = 0x433930()` (0..3 magnitude), `gait = 0x598040()`, `strafe modifier = held(1, 2)` (joypad "Center camera", button A). Double-taps are recognised from the stick direction ranges (`_DAT_009CFBD8..9CFBC0`, not read). Movement: if `modifier && class != 0` -> `0x436190(modifier)`, `0x438110(...)` built from the gait code (0x25 fwd, 0x14 back, 0x1C left, 0x22 right, 0x0A fwd+left, 0x0B fwd+right, 0x0C back+left, 0x0D back+right); else `0x4352F0(angle, class, heroVal)` + `0x437ED0(gait, modifier)` with the gait chooser's magnitude classes (walk for 1-2, run for 3). Joypad is not in the Go port; implement only if needed.

### 2.5 Range (aim) mode, all schemes (`ctl+0xAC != 0`)
`0x42A810(rngKeyEdge, lightEdge, a, moving)` (if not `0x42D160()`: `0x42B6E0(rngEdge)` exit, `0x42BA40(lightEdge)` fire, else `0x42BCD0(a, moving)` aim). Strafe/back keys still issue `0x438110` tasks via `0x5124B0` (aim stance) and `0x437ED0`; any movement key resets `ctl+0xB9 = 1`, `ctl+0xBB = 0`. Aim camera is slot 1.
`0x42BCD0(a, class)` (`class` 1..3 only matters for K/J): `h, v` = slot-1 pose `pose[4], pose[5]` (radians).
- **FPS (ctl+0x10 == 3)**: `k = ((sens + 1) * 0.7 + 0.2) * 0.08` (`_DAT_009CF9E8` = 0x3DA3D70A = 0.08); `v += dy_acc * (pi/180) * k * (invert ? -1 : 1)`; `h += -dx_acc * (pi/180) * k` (**no truncation, continuous**; `dx_acc/dy_acc = DAT_00A516F4/F8`). With sens 0 that is 0.072 deg per count. No yaw limit in FPS.
- K/J: `h += cos(a)*step`, `v += sin(a)*step` with `step` = -1/-2/-3 deg (`_DAT_009CF9E4` = -0.0174533, `9CF9E0` = -0.0349066, `9CF9DC` = -0.0523599) for class 1/2/3 (class 3 when a direction key is held); limited to +-`AIM_HA` (**60.0 deg**, `DAT_00A33754` from `{CHARMOVE}[AIM_HA]`) of the reference heading `ctl+0xB1` (hero heading when range mode was entered) in yaw and `+0xB5` (0) in pitch; an update that exceeds the limit is dropped entirely.
- `h` is wrapped to within +-pi of `ctl+0xB1` (`_DAT_00A336AC` = pi = `atan(1)*4.0`); on commit: `0x50ABD0(h_deg)`, `0x4FF870(h)`, slot-1 pose written; `ctl+0xB9 = 1`.

## 3. Q2.15 / Q2.30 / conflict (5): mouse look `0x431790`

### 3.1 Verdict on the conflict
**g4 was wrong.** `0x431790` is called unconditionally every frame from the FPS controller (normal on-foot play) - step 11 above - and is NOT limited to aim mode. It rotates the **hero heading and the camera yaw together**, by the same integer number of degrees. (The "aim mode" mouse look is the separate continuous `0x42BCD0` of sec 2.5; the mounted one is `0x43F000`.) CONFIDENCE: confirmed (call chain `0x42E1A0 -> 0x430480 -> 0x431790`, no flag test).

### 3.2 Gate (all must hold)
`0x428B70() == 0` (hero exists, not RTS-controlled); `0x500BA0() != 0` (hero can act) OR hero state in {0x49, 0x1C, 0x1D}; AND `hero+0x213 != 1`; AND hero state not in {0x4F,0x50,0x51,0x52}. Hero action states (e.g. attacking) that make `0x500BA0` false disable mouse look (the mouse counts of that frame are lost: the accumulator is zeroed after the step).

### 3.3 Computation (per frame; `dx = DAT_00A516F4`, `dy = DAT_00A516F8`, accumulated since the previous step)
```
s = (ctl_sens + 1.0) * 0.7 + 0.2            # doubles 0x9CFA00 = 0.7, 0x9CF9F0 = 0.2, 0x9CF784 = 1.0
k = s * 0.2                                 # float 0x9CFBB4 = 0.2
if ctl+0xC4 (mounted): k = s * 0.4          # 0x9CFBB8 = 0.4   (0x431790 is only reached on foot in FPS, so this is moot there)
if dx != 0:
    yaw = ftol(dx * k)                      # TRUNCATION toward zero, integer degrees, no carry (`__ftol` at 0x7B26CC)
    if hero state == 0x1C: yaw = clamp(yaw, -45, 45)         # 0x2D
    heading = ftol(hero.heading_deg - yaw)  # 0x50AC00 then FISUB; int
    if heading < 0: heading += 360 ; elif heading > 360: heading -= 360   (exact: dx>0 branch adds 360 when < 0; dx<0 branch subtracts 360 when > 360)
    0x50ABD0(float(heading)); 0x4FF870(heading_adj * pi/180)    # hero +0x1E (deg) and +0x1A (rad)
    if ctl+0x74 == 0 and current camera slot == 0:
        cam.h_dir -= yaw * (pi/180)                                # 0x9CF884; NOT wrapped here
if dy != 0:
    old = cam.v_dir
    cam.v_dir += ftol(dy * k) * (pi/180) * (invert ? -1 : +1)      # invert = DAT_00A5802B
    cam.v_dir = clamp(cam.v_dir, -0.34906584 (-20 deg, 0x9CFBAC), +0.61086524 (+35 deg, 0x9CFBB0))
    if dy * sgn < 0 (camera moving down):
        ray test: eye position with the new pitch; if it is below the terrain height -> cam.v_dir = old
commit camera slot 0 (0x423F40) when ctl+0x74 == 0 and slot == 0
```
Mouse right (dx > 0) turns the hero and camera clockwise (heading decreases). Mouse up (dy < 0, non-inverted) lowers `v_dir` = camera goes lower, looking up.
In the follow camera `0x563A20`, `v_dir` is overwritten each frame with 11 deg (mounted 15 deg) **only when `DAT_00A5B9F8 != 3`** (control scheme not FPS); in FPS the mouse-controlled pitch persists. Distance is always overwritten by `DAT_00A0BBF0` (mounted `BBF4`). Initial FPS pitch = whatever slot 0 holds at mission start (unresolved).

### 3.4 Sensitivity default (Q2.30) and truncation (Q2.15)
`ctl_sens` = `ctl+0xE1` (`FUN_004322D0` just returns it). It is set only by `0x432250(v)` (clamps to [-1.0, 1.0], `0x9CF834` = -1.0) from the options screen: slider `(int - 10) / 10.0` (`0x9CFC20` = 10.0) stored in `DAT_00A58027` (CONFIG +0x6F), and when the options menu is constructed (`0x7435E0`). **Default `DAT_00A58027 = 0.0` (options default button and shipped CONFIG.DAT: 00 00 00 00)** -> `s = 0.9`, `k = 0.18` deg per mouse count (0.36 mounted). The controller object is zero-initialised, so `ctl+0xE1` is 0.0 until the options menu is opened; the same value. **Sens default = 0.0, not 0.5.**
Because `yaw = ftol(dx * 0.18)` per rendered frame, a frame needs |dx| >= 6 counts to produce 1 degree and slower motion is DISCARDED (accumulator cleared every frame): original behaviour depends on frame rate. At sens +1: `k = 0.34`, at sens -1: `k = 0.04` (needs |dx| >= 25).

### 3.5 Mounted mouse look `0x43F000` (FPS, `ctl+0xC4`)
`s' = (sens+1) * 0.7f + 0.2f` (floats `0x9CFC7C` = 0.7f, `0x9CFBB4` = 0.2f); `yaw = ftol(DAT_00A516DC * s' * 0.005f * dt_ms)` (`_DAT_009CFC78` = 0.005f; `DAT_00A516DC` = LAST-event dx, `dt` in ms). If `DAT_00A5802C == 1`: camera h_dir = horse heading (`hero+0x1A`) every frame. Else if yaw != 0: camera h rotated by `-yaw*pi/180`; the camera is kept within `+-DAT_00A5802E` (default 90 deg) of the horse heading (when it would exceed it, it is re-pinned to the limit). Pitch from `DAT_00A516E0` (last-event dy): `v += ftol(dy_last * s'*0.005*dt) * pi/180 * (+-1)`, same clamp [-20, +35] deg and terrain test. (`0x4384E0` also forces camera h = horse heading each frame when mode 3, mounted and `DAT_00A5802C == 1`.)

## 4. Q2.20 (3): camera keys, Shift-centre, slots
- `,` `.` (ids 0x32/0x33 "Rotate Camera CW/CCW"): **not read by any action-mode controller** (`0x4343E0`, `0x430480`, `0x432D30` contain no read of ids 0x32/0x33). They are consumed only by the RTS/map camera `0x447740` (h += dt_ms * 0.15 deg, see h4-rts) and `0x730150`. g4's "manual yaw 1/2/3 deg per tick via `0x42BCD0`" was the AIM camera (sec 2.5), not the `,` `.` keys. Strong inference.
- **Shift-centre (K: id 3 = Shift, J: id 2 = button A)**: while held (and a direction key held) it is the strafe modifier of sec 2.2; additionally `0x436190(1)` sets `ctl+0x74 = 2` and stores the hero heading to `ctl+0x75`. `0x4384E0` (per frame, render path, slot 0) then eases the camera yaw towards `ctl+0x75` (vector-angle helper `0x577A20`/`0x577450` with max step `40.0` = 0x42200000 per call, exact per-call semantic not decoded) and, once reached while `ctl+0x74 == 1` (key released), sets it to 0 so the K drift is enabled again. During states 1/2 the drift of sec 2.3 is disabled. FPS never uses it.
- Camera slot manager `0xA48CC0`: `0x563DC0()` = current slot index (`+0x2F`), `0x563C80(i)` = slot pointer (200 bytes), `0x423FE0(buf)` copies the current pose (10 dwords: `[0]`flag, `[1..3]` x y z, `[4]` h_dir, `[5]` v_dir, `[6]` roll, `[7]` dist, `[8]` FOV tan, `[9]` ortho), `0x423F40(buf)` installs a pose (instant). Slot 0 gameplay, 1 aim, 2 cut-scene, 3 debug, 4 RTS.

## 5. `0x42FE30` argument structure (Q2.20 (4))
`FUN_0042FE30(pose[10] by value on the stack, float a)` (`RET 8`... copies 10 dwords then reads `pose[4]` = `[EBP-0x1C]` after the copy and `a` = `[EBP+0xC]`; Ghidra hid the second argument). The pose is the 10-dword camera pose (x,y,z at `[1..3]` unused). Formula in sec 2.0. Returns the float result in ST0.

## 6. Q4.7: pow operator source character - RESOLVED (strong inference)
The script tokenizer's operator string table at **0x9DBB28** (corrected by i30e: the strings start at `0x9DBB14` with `:`, `0x9DBB28` is `&&`; the lexer table is `0xA214C8`, 8-byte `{char*, i32}` entries, and `*` is in it too) (4-byte-aligned, NUL-padded) is, in order: `:`, `=`, `{`, `(`, `||`, `&&`, `!=`, `==`, `>=`, `<=`, `>`, `<`, **`^`**, `/`, `-`, `+` (then the "Expecting int." strings). Token values run -0x26 (`||`), -0x27 (`&&`), -0x28 (`!=`), -0x29 (`==`), -0x2A (`>=`), -0x2B (`<=`), -0x2C (`>`), -0x2D (`<`), **-0x2E (`^`)**, -0x2F (`/`); `*` (-0x30) is matched separately (not in this table). `^` sits exactly between `<` (-0x2D) and `/` (-0x2F), the slot of token -0x2E = pow. CONFIDENCE: strong inference (table adjacency; the code consuming it was not decompiled).

## 7. GO SPEC (what to implement 1:1)

```
const (
  schemeK=0; schemeJ=1; schemeFPS=3 // default FPS
  dragDegPerMsPerDeg = 3.4906585e-5 // (pi/180)/500
)
type Ctl struct { rangeMode, mounted bool; lockState uint8 /*0/1/2*/; lockHeading float32;
                  lastTap, lastTapClock int; jumpHold int; sens float32 /*0.0*/; invertY bool }

// per RENDER frame (not per 30 Hz tick), dtMs = real frame ms (<=1000), clock = game clock ms
func Step():
  keys: fwd=4 back=5 (K: left=8 right=9) (FPS: left=6 right=7, walk=10 held)
  a := screenAngle(fwd, back, left, right)          // table in 2.0 (-1 if none)
  switch scheme:
  case FPS:
     tap := doubleTap(...)                            // 300 ms, ids 4/5/6/7, remembered per key event
     ... shared actions (sec 2.1 items 5..10) ...
     if left || right { if left && right {return}; strafeTask(fwd, back, left, right) }
     else if back      { strafeTask(0, back, 0, 0) }  // task 0x10
     if !left && !right && !back { if a != -1 { hero.heading = camHeadingFor(a) }  // a == 90 -> trunc(cam.h_deg)
                                   issue run (0x0B) or walk (0x0A if Shift) when fwd }
     mouseLook(dxAcc, dyAcc)                           // sec 3.3, every frame, whole-degree truncation, NO carry
  case K:
     if shift && any arrow { lock = 2; strafeTask(up, down, left, right) /*tasks 0x0E-0x14*/ }
     else { if a != -1 { hero.heading = camHeadingFor(a); drift(a) }   // drift applies for every direction
            issue run 0x0B if any arrow }
  strafeTask(f,b,l,r): f only -> walk(0x0A); b -> 0x10; l -> 0x0E; r -> 0x0F; f+l 0x11; f+r 0x12; b+l 0x13; b+r 0x14; else none.

func camHeadingFor(a) int {  // 0x42FE30
   hd := cam.h / (pi/180); for hd < 0 { hd += 360 }
   r := int(trunc(hd + a - 90)) % 360 ; for r < 0 { r += 360 }
   return r  // degrees, hero.heading (+0x1E)
}
func drift(a) { // only if lockState == 0 and current camera slot == 0, uses cam.h BEFORE this frame's update
   delta := a - 90 if a < 180 else 270 - a
   cam.h += dtMs * 3.4906585e-5 * delta ; wrap to [-pi, pi]
}
func mouseLook(dx, dy) {   // 0x431790, gate in 3.2
   s := (sens + 1)*0.7 + 0.2 ; k := s*0.2 ; if mounted {k = s*0.4}
   yaw := int(trunc(dx * k)) ; if state == 0x1C { yaw = clamp(yaw,-45,45) }
   if dx != 0 { hero.heading = wrap360(int(trunc(hero.heading - yaw))) ; if lockState==0 && slot==0 { cam.h -= yaw*pi/180 } }
   if dy != 0 { dv := int(trunc(dy*k)) * pi/180 * (invert? -1:1); v := clamp(cam.v+dv, -20deg, +35deg); (revert if dy*sgn<0 and eye below terrain) }
}
Zoom (all schemes): wheel (last event) >0 -> in, <0 -> out, keypad +/- override; dist -/+= 0.6*dtMs; snap to [80, 350].
Follow camera: pitch forced to 11 deg (15 mounted) EVERY frame except in FPS scheme (mouse pitch persists); dist = DAT_00A0BBF0.
```

Go port diffs (vs current `internal/input`, `internal/physics/drive.go`): (1) default scheme FPS, Sens default **0.0** (k = 0.18), whole-degree truncation per rendered frame with NO carry is the 1:1 behaviour (the current carry is a deliberate softening; keep as option); (2) FPS mouse look rotates hero and camera together (not camera only), pitch in [-20, 35] deg; (3) FPS W-alone sets heading = camera heading (a = 90); A/D/S/diagonals are strafe tasks 0x0E-0x14, heading untouched, no camera drift; (4) K: arrows are camera-relative runs with continuous camera drift `dt*3.49e-5*delta` (180 deg/s when pressing Left/Right) - the drift must be ENABLED in K/J and not in FPS (the "regression" drift problem came from applying it in FPS strafe); Shift+arrows = strafe tasks with camera centring; (5) no `,` `.` rotate in action mode; (6) follow pitch fixed 11 deg only in K/J; (7) zoom 0.6 u per real ms, snap 80..350; (8) the range mode mouse look is continuous (0.072 deg/count at sens 0), FPS has no yaw limit, K/J limited to +-60 deg (`AIM_HA`).

## 8. Open items
- `0x42D270` (`ctl+0xCD != 0` modal), `0x43C5C0` (mounted action set), `0x4363x0`/`0x4367C0`/`0x437910`/`0x437B60` (guard / attack / energy / jump bodies) not decoded here (not movement).
- Exact meaning of `hero+0x213 == 1` (blocks most input; eases heading by <= 30 deg/call in `0x4352F0`).
- `0x4384E0` centring ease step (40.0 per call?) and when `ctl+0x74` leaves state 1 in K.
- Initial FPS camera pitch / who initialises slot-0 `v_dir` at mission start.
- `0x42D690` ("alt gait 0x2F" condition) and `0x5045F0` (`heroVal`, guard-walk threshold 180).
