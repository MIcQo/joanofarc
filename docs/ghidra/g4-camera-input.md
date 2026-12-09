# g4 - Camera / input (Ghidra, joan.exe) - Q2.6, Q2.13, Q2.15, RTS

All addresses are VAs in joan.exe. "cos/sin" labels for `FUN_007b24b4` / `FUN_007b2404` and "dt" for `DAT_00a500b6` are inferred from usage, not from their bodies.

## 0. Structure found (new, extends S03 sec 5)

- Control object `FUN_0042e1a0` (input step, `this+0x10` = control mode): `switch` -> 0: `0x4343e0` (normal action input), 1: `0x432d30`, 2: `0x438b30`, 3: `0x430480` (aim / ranged mode; contains the mouse look `0x431790`), 4: `0x440b30` (RTS).
- Camera slots: array of 200-byte (0xC8) slots, `FUN_00563c80(i)` = `base + i*200`; current slot index = `*(this+0x2f)` (`FUN_00563dc0`).
  - Slot 0 = gameplay camera.
  - Slot 2 = cut-scene track player (`0x427d90`, `.cm` keys, 0x2C-byte key stride).
  - Slot 3 = debug free camera (`0x562f40`, key 0x66, debug-gated).
  - Slot 4 = RTS (`0x42d980` / `0x4857c0` call `FUN_00429860(4)`).
  - Slot 1 = target/lock camera (uses a target unit at `this+0xbb`) [role inferred].
- Pose = 10 floats (40 bytes): `[0]` flag/unknown, `[1..3]` x,y,z, `[4]` h_dir, `[5]` v_dir, `[6]` roll, `[7]` dist, `[8]` FOV parameter (see Q2.13), `[9]` ortho scale. Angles are radians. A slot has three poses: current (+0x00), target (+0x28), previous (+0x50); blend progress at +0x98, start time at +0x9c, blend mode at +0x78 (1 = instant, 2 = linear over +0x7c ms, 3 = ease in/out, 4 = callback). `FUN_00423f40` / `FUN_00423ec0` start a blend towards a new pose. **Default blend mode is 1 (instant)**: `0x423e70` sets +0x78 = 1, +0x88 = 1, +0xa4 = 1.
- Pose -> eye (`FUN_00423290`): `eye.x = x - d*cos(v)*cos(h)`, `eye.y = y - d*cos(v)*sin(h)`, `eye.z = z + d*sin(v)` (d = dist, or 1.0 if 0). Look-at target = pivot. This matches Go's "forward = +X at h = 0, camera behind and above".

## Q2.6 - follow camera tuning

**ANSWER (CONFIDENCE: confirmed-by-code for the numbers; strong-inference for "no lag").** The [H] values in Go are wrong. Original follow camera, per frame in `FUN_00563a20` (called from the render step `0x44c800` while the current slot is 0):

| Item | Original | Go [H] now |
|---|---|---|
| pivot x,y | hero position (`FUN_004fedb0`), applied every frame, no smoothing | 25%/tick lag |
| pivot z | hero z + **50.0** (`_DAT_009cfc18` = 0x42480000) | +60 |
| v_dir (pitch) | `DAT_00a0bbe8` = **0.191986 rad = 11.0 deg** (0x3e449809); **15.0 deg** (`DAT_00a0bbec` = 0x3e860a92 = 0.261799) when the hero unit has `+0x1e2 != 0` (`FUN_00430190`, probably mounted) | 22 deg |
| dist | `DAT_00a0bbf0` (and `0a0bbf4` when mounted) initial **187.5** (0x433b8000) | 260 |
| h_dir | not touched by this function (copied from current slot pose) | - |

Pose is installed only if it differs (`memcmp` 0x28 bytes, `FUN_0041a900`) via `FUN_00423ec0`, with the default blend mode 1 = instant. I did not find code that switches slot 0 to blend mode 2/3 during normal play (only grepped the callers of the pose setters), so: **no pivot lag in the original; the pivot snaps to the hero each frame.**

Zoom (`FUN_00438720`, action codes 0x30 and 0x31 in `0x4343e0`): `dist = dist -/+ dt * 0.6` (double `_DAT_009cfc40` = 0x3FE3333333333333 = 0.6, `dt` = `DAT_00a500b6` converted from int; its unit is not confirmed, I believe ms of frame time), then `if (dist < 80.0) dist = 80.0; if (dist > 350.0) dist = 350.0` (`_DAT_009cfc38` = 0x42a00000, `_DAT_009cfc1c` = 0x43af0000; note the clamp SNAPS to the limit, it does not stop short). Result is stored into BOTH `DAT_00a0bbf0` and `DAT_00a0bbf4`. Code 0x30 -> subtract (zoom in), 0x31 -> add. The Go zoom range 120..900 should be 80..350.

Yaw follow (`FUN_004352f0`, normal-mode movement; applies when the hero action state `unit+0x215` is 0x18 or 0x1a and a movement direction `a` in degrees is given, -1 = none): `if a < 180: delta = a - 90 else delta = 270 - a; h += dt * 3.4906585e-5 * delta` (constant `_DAT_009cfc24` = 0x381268a9 = (pi/180)/500; 90/180/270 from `_DAT_009cfba8`/`fa10`/`fbbc`), wrapped to [-pi, pi] with 2pi from `_DAT_009cf9d4`. So the camera drifts in yaw while the hero strafes; forward/back (a = 90 / 270) gives 0 drift. This sets h_dir in slot 0 (`FUN_00423f40(slot0)`). Exact semantics of `a` (relative to camera or world) not verified.

Manual yaw (`,` `.`; `FUN_0042bcd0` via `0x42a810`): per tick `h += -1/-2/-3 deg` (floats `_DAT_009cf9e4` = -0.0174533, `_DAT_009cf9e0` = -0.0349066, `_DAT_009cf9dc` = -0.0523599) for speed class 1/2/3 (hold-time ramp from `0x437b60`/`0x4343e0`; class 3 whenever a direction key is held `local_88 = 3`); direction sign depends on the key. Angles wrap to +-pi. Then `h` is clamped to within `+-_DAT_00a33754` of a reference (`this+0xb1/0xb5`; value is 0 at rest so those limits are set at runtime; unresolved).

Collision (`FUN_00424010`, run after every blend step `0x4237a0`): ray from pivot to eye, length `dist + _DAT_009cf878` (= 5.0); tested against world polygons (`FUN_005d4a80` ray/poly, fraction in `local_d4`) and against flagged objects (`+0x1e0 / +0x1df` flags). On hit: `dist *= hit fraction`, and the pivot z / pitch are corrected with smoothing params stored at slot `+0xa8..+0xbc` (their values are set at runtime; NOT resolved). Near plane in missions = 4.0 (`local_c = 4.0`, and `FUN_00613ca0(4.0, 4096.0, 16384.0)` at `0x5615c0`). Also `0x427d90` (cut-scene) clamps the pivot z above terrain / geometry height. Go currently has no camera collision.

**GO CHANGE** (`internal/input/camera.go`, `FollowTuning`): `Dist: 187.5, MinDist: 80, MaxDist: 350, Pitch: 11 (15 if hero mounted), PivotHeight: 50, Lag: 1.0` (no lag, pivot = hero pos every frame), `ZoomStep` = 0.6 * frame_ms per held tick (30 Hz tick = about 20 units/tick if dt = 33 ms, unconfirmed unit; alternatively use 0.6/ms), clamp by snapping to 80/350. `RotateStep` 3 -> 1, 2, 3 deg ramp by hold time (per tick). Optional: implement the yaw drift above and the pivot-to-eye ray collision (dist *= hit fraction, ray length dist + 5).

**UNRESOLVED**: the dt unit of `DAT_00a500b6` (no writer found by xref; the three nearby game-time globals are `a500ba` = clock ms, `a500be` = tick dt); the collision smoothing constants at slot +0xa8..+0xbc; mounted flag meaning.

## RTS camera (slot 4)

**UNRESOLVED (no 1400 / 55 deg found).** Leads: handler `FUN_00440b30` (RTS input, ~790 lines; uses cursor `_DAT_00a516c4/c8`), entry `FUN_0043f940` / `FUN_0043fc90` (sets `_DAT_00a48cd4 = 8000.0` (0x45fa0000), loads `RESOURCE\rts.cm` through `0x426330` - **a `rts.cm` track file is loaded for the RTS camera; Go's S03 only lists `S2L1.cm`**), minimap click -> camera move `FUN_00717240`, `FUN_00442ef0` (reads `DAT_00a0bbf0`), `0x447960`, `0x451530`. Slot 4's pose is saved/restored in `FUN_0042d980` (`this+0x4c`). Not decompiled in depth; needs another pass.

## Q2.13 - FOV / projection

**ANSWER (CONFIDENCE: confirmed-by-code for the structure; default FOV value unresolved).** `FUN_006141a0` (view/projection rebuild when the dirty flag `+0xeb` is set):
- Perspective mode (`+0xa0` mode field `[0x28]` == 0): `fovY = atan(pose[8])` (`FUN_007b2184` = `FLD1; FPATAN`), then `FUN_007674a4(out, fovY, aspect, near, far)` = D3DXMatrixPerspectiveFovLH-style: `yScale = cot(fovY * 0.5)` (0.5 from `_DAT_009e2ff0`), `xScale = yScale / aspect`, `m[10] = far/(far-near)`, `m[11] = 1`, `m[14] = -near*far/(far-near)` (**left-handed, row vectors**). `aspect` = viewport width / height as floats (`+0x20/+0x24` set by `FUN_00613bf0`). Mode 1 = orthographic (`FUN_00767723` with `w*pose[9], h*pose[9]`).
- `pose[8]` (`+0xc0` of the camera, copied unchanged from the slot pose in `0x423290`/`0x423400`) is the FOV parameter; its default value was NOT found (no code writes it in the camera classes; probably runtime/initial pose data). Treat the Go FOV as still unknown; if a default is needed, `yScale = cot(atan(p)/2)`.
- near = 4.0, far = 4096.0 (mission, `0x5615c0`: `FUN_00613ca0(0x40800000, 0x45800000, 0x46800000)`; `+0x4c = far = 4096`, `+0x50 = 16384` used for ortho). Ctor defaults (`0x613730`): near 1.0, far 8193.0 (0x46000400), ortho far 16384.5 (0x46800200). Per frame `FUN_005634e0` also adjusts the far value (`+0x18` of its object, steps toward `min(this[5]-200, this[7])` by `dt-scaled` amount) and fog start/end (`FUN_00616a00`), so the effective far plane varies; not matched in Go.
- Up axis: Z up (eye.z = z + d*sin(v) with v > 0 above); `FUN_00423290` confirms. Roll `[6]` rotates about the view axis (applied in `FUN_0060bd00`; sign not checked).

**GO CHANGE**: none verifiable beyond what doc 06 sec 2a says (LH, near 4, far 4096 in missions); keep FOV [?]. Do NOT use near 4 / far 4096 for non-mission scenes (ctor default near 1.0 / far 8193).

## Q2.15 - mouse look rounding

**ANSWER (CONFIDENCE: confirmed-by-code that the original truncates to whole degrees, with no carry).** Mouse look exists only in control mode 3 (aim / ranged camera) - `FUN_00431790`, called from `FUN_00430480`. It is NOT in the normal action mode 0 (`0x4343e0` has no mouse axis reads; the only readers of the mouse deltas `DAT_00a516f4` (dx) / `DAT_00a516f8` (dy) are `0x431790` and the mode-3 camera rotate `0x42bcd0`).
- Gate: hero can act (`FUN_00500ba0`) or action state 0x49/0x1c/0x1d, and state not in {0x4f,0x50,0x51,0x52}, and `unit+0x213 != 1`.
- Scale: `s = ((sens + 1.0) * 0.7 + 0.2)` where `sens` = float at `(options object + 0xe1)` (`FUN_004322d0`; `_DAT_009cfa00` = 0.7 double, `_DAT_009cf9f0` = 0.2 double, `_DAT_009cf784` = 1.0). Then `k = s * 0.2` (`_DAT_009cfbb4` = 0x3e4ccccd = 0.2), or `s * 0.4` (`_DAT_009cfbb8`) when the control flag at `this+0xc4` (`*(char*)(this+0x31 dwords)`) is set (probably zoomed / scoped).
- Yaw: `yawDeg = ftol(dx * k)` (**`__ftol` = truncation toward zero to an integer; the fractional part is discarded each frame, no carry**). In the state-0x1c/0x1d branch the integer is clamped to `[-45, 45]` (0x2d). The hero heading is then set from an integer-degree value (`ftol` of heading +- yawDeg, wrapped by 360 = 0x168) via `FUN_0050abd0`, and the camera `h_dir` changes by `-yawDeg * (pi/180)` (`local_34 -= local_18 * _DAT_009cf884`). So the heading moves in whole degrees per frame - this is the "rounds to whole degrees" claim, confirmed (and the sensitivity of 0.25 deg/px [H] in Go is replaced by `trunc(dx * 0.2 * ((sens+1)*0.7+0.2))` degrees).
- Pitch (only when `dy != 0`): `v += ftol(dy * k) * (pi/180) * (invert ? -1 : 1)` (invert = `DAT_00a5802b`), clamped to **[-20 deg, +35 deg]** (`_DAT_009cfbac` = -0.34906584, `_DAT_009cfbb0`: literal 0.61086524 on clamp), with a collision test after the change (if the new eye position is below terrain height, the pitch change is reverted).
- Unit of dx/dy: the DirectInput relative mouse deltas (buffered, size 200, `FUN_00592380`, relative axis mode), accumulated per frame into `DAT_00a516f4/f8`.

**GO CHANGE** (`internal/input/frame.go`, `Sampler`): in aim/ranged (FPS) mode, yaw per frame = `int(math.Trunc(dx * k))` degrees with `k = 0.2 * ((sens + 1) * 0.7 + 0.2)` (`sens` default unknown, assume option slider value; with `sens = 0` k = 0.18; with `sens = 1` k = 0.32), `RoundLook` on by default with NO carry, clamp 45 deg per frame in state 0x1c/0x1d; pitch range [-20, +35] deg; no mouse look at all in plain action mode (the keyboard scheme turns with the arrow keys). Note the original truncates per DirectInput frame (render frame), not per 30 Hz tick: dx is accumulated over the frame and truncated once per input step `0x42e1a0`; matching exactly needs the Go sampler to truncate on each poll rather than on each tick (or accumulate integer degrees per tick).

**UNRESOLVED**: default `sens` value; whether `FUN_0050abd0` takes degrees or radians (the ftol'd value is in degrees before `* pi/180` is applied separately for the camera).

## RTS mouse selection / orders

Not reached beyond identification of the RTS handler (`0x440b30`) and cursor globals. See RTS section for leads.

## New discoveries (contradict / extend docs)

1. Follow camera defaults are 187.5 / 11 deg / pivot +50 and instant (no lag); Go's 260 / 22 / +60 / 25% lag are wrong. Zoom range 80..350 snapped.
2. Camera pose has 10 floats; `[8]` is a FOV parameter (`fovY = atan(p)`, projection = `cot(fovY/2)`), `[9]` ortho scale; slots 0..5 of 200 bytes; slot 2 = cut scenes, 4 = RTS, 3 = debug free cam.
3. `RESOURCE\rts.cm` is loaded at RTS entry (`0x43f7c0`); S03 says only `S2L1.cm` has a track and the RTS camera is an overview - check whether `rts.cm` exists in the data and what it holds.
4. Mouse look exists only in aim/ranged mode (control mode 3), truncates to whole degrees per frame (no carry), scale `((sens+1)*0.7+0.2)*0.2` (x2 when scoped), pitch limited to [-20, +35] deg.
5. Camera collision exists (ray pivot->eye, length dist+5, `dist *= hit fraction`), near plane 4.0.
6. Manual camera yaw steps are 1/2/3 deg per tick by hold time, not a fixed 3.
7. Debug hotkeys (need `DAT_00a5ba61`): scan 0x37 prints the camera pose (`camera:` block), 0x26 prints slot 1 pose; `0x562f40` free camera with 0x66.
