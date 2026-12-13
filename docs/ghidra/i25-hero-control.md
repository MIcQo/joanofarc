# i25 - hero control: movement speed per direction, diagonal clips, attack root motion

Method: `dq.py f` on 0x4F0B50, 0x52DAA0, 0x417F20, 0x418A00/0x418820, 0x431790; `dis.sh 0x4F0B50` for the x87 constants; doubles read from the PE data. Confidence tags: [C] code read and constants resolved, [S] strong, [H] inferred.

## 1. Velocity per move task (0x4F0B50) [C]
The function reads the task (`unit+0x215`, or `+0x217` when `+0x357` is set), takes a base speed in m/s from the unit def, scales it, and applies it as the direction `heading + offset` (heading in radians):

| task | name | base speed | direction offset |
|---|---|---|---|
| 0x0A | WALK | +0x9C Walk | 0 (heading) |
| 0x0B | RUN | +0xA0 Run | 0 |
| 0x0E | MOVE_L | +0xA4 ShiftL | +90 deg |
| 0x0F | MOVE_R | +0xA8 ShiftR | -90 deg |
| 0x10 | MOVE_B | +0xAC ShiftBack | 180 deg |
| 0x11 | MOVE_FL | **+0xA4 ShiftL** | +45 deg |
| 0x12 | MOVE_FR | **+0xA4 ShiftL** | -45 deg |
| 0x13 | MOVE_BL | **+0xA4 ShiftL** | +135 deg |
| 0x14 | MOVE_BR | **+0xA4 ShiftL** | -135 deg |
| 0x15/0x16/0x17 | dodge back/R/L | (no base speed; root motion) | 180 / -90 / +90 |

Constants: 0x9D74C0 = pi/2, 0x9D74B0 = pi/4, 0x9D74A0 = 3pi/4, 0x9CFBF8 = pi. The 45/135 sign mapping is read from the order of the jump-table blocks (0x11 +45, 0x12 -45, 0x13 +135, 0x14 -135) [S].

Scaling after the base: dexterity bonus `(min(dex,MAXDEXS)-MINDEXS)/(MAXDEXS-MINDEXS)+1` when dex > MINDEXS, **skipped only for tasks 0x0E/0x0F/0x10** (so diagonals get it); then *1.3 (0x9D51E8); the hero (0x428B70 != 0) additionally *1.4 / *1.8 by `unit+0x22` class (not ported, [S]). The body then follows the velocity with a servo (no acceleration ramp), so release stops at once.

Go was using the run speed for all four diagonals and played the RUN clip. Now: `physics.Diagonal` gait = ShiftLeft speed, direction 45 deg off the heading, the hero's dex factor applies to walk/run/diagonal, and the clips MOVE_FL/FR/BL/BR (0x11-0x14) play.

## 2. Attack root motion (0x417F20, 0x418820, 0x418A00, 0x52DAA0) [C]
- At clip load 0x417F20 walks the **Bip01** root track of the clip window and builds a table `(t, dx, dy)` of cumulative x/y travel from the first key (collinear points merged by 0x418820), then **overwrites the x/y of every Bip01 key with the first key's x/y** (z is kept). The rendered clip is therefore in place.
- At runtime the first branch of 0x52DAA0 (actions 0x1B-0x25, 0x3A-0x3C, 0x53, 0x15-0x17, i.e. attacks, energy, rush, down attack, dodges) takes `t_now = clock - anim_start`, `t_prev = max(0, t_now - dt)`, looks both up linearly (0x418A00), rotates the difference by the heading, scales by `1000/46.1/dt` (0x9D7490 = 21.69) and sets it as the body velocity (0x6B10A0). The body physics (0x6A45A0, wall slide 0x6A9570, radius clearance 0x6718C0/0x671FB0) then moves the unit, so attack lunges stop at walls.
- The shipped hero clips carry large root travel: LIGHT about 25 units, HEAVY about 30-50 units in model +x (forward). Go played them with the unit fixed, so the mesh slid 25-50 units forward through walls and props (symptom c).
- Go now: `Animator.PlayOptions.PinRoot` removes the root x/y travel from every bone (keys are model space, so the pelvis and all bones carry it; [H] that subtracting it from all bones equals the original's net on-screen result), and `playSession.attackMotion` applies `RootDelta(prev, now)` rotated by the heading through `physics.Displace` (same wall/slide/push-out rules as walking). Telescoping sum, so 2 ms and 33 ms frames travel the same distance.
- The `Mother` bone matrix (0x417F20 applies it to the key positions if the skeleton has one) is not applied [H].

## 3. Wall clearance [C/H]
**CORRECTED by i58 Q5:** the radius test (0x6718C0: a wall side within `radius` of the point fails) applies only to body types 6/7 (max extent / 3) and 9/0xA/0xB/0xE/0xF/0x11 (max extent). The hero (body type 0) and AI units on foot (type 1) move with radius 0: a point-in-polygon test, and the wall slide uses the segment crossing 0x664C60. `Displace`/`Drive` therefore take the wall clearance from `Cylinder.WallRadius` (0 for on-foot units); `Cylinder.Radius` is only the unit-to-unit push-out. The earlier claim that units test walls with their `CylinderRadius` blocked the 12-25 unit wide Watchtower01 ramps of S1L1.

## 4. Mouse look (0x431790) [C, unchanged]
Already documented in FACTS (h1#3.1-3.4): yaw = ftol(dx*k) per frame, k = ((sens+1)*0.7+0.2)*0.2, hero and camera turn together. Differences found and fixed:
- Mouse look stays active in attack states **0x1C and 0x1D** (clamp +-45 deg per frame only in 0x1C). Go ignored the mouse during a swing; now `attackMotion` turns the heading, and the root-motion lunge follows the new heading.
- Not changed [H]: Go carries the sub-degree remainder (`RoundLook`, documented deviation); the original truncates each frame's `dx*k` with no carry, which at 2 ms frames makes slow mouse moves produce 0 deg.

## 5. Not done
- Hero-class speed multipliers 1.4/1.8 (`unit+0x22`).
- Dodge actions 0x15-0x17 and jump are not given root motion (only attack clips started by `heroAttack`/`heroStart`).
- `Mother` bone transform; mounted movement 0x43C5C0.
