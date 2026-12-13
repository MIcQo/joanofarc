# h4 - RTS camera, FOV default, RTS mouse selection and orders (Ghidra, joan.exe)

Q2.24, Q2.25, Q2.15 (RTS part). All addresses are VAs. Float constants were read with `m:` (little-endian) and are listed with their DAT address.
Tags: **C** = confirmed in decompiled code, **SI** = strong inference, **U** = unresolved. This pass did not edit Go code or other docs.

Notation: `this` = the controller object (the one with `this[4]` = control mode, `this+0xf5` = RTS phase). `pose[i]` = 10-float camera pose (g4 sec 0): `[1..3]` x y z, `[4]` h_dir, `[5]` v_dir, `[6]` roll, `[7]` dist, `[8]` FOV tan, `[9]` ortho. `dt` = `DAT_00a500b6` (read as an integer; ms per frame, g4 still lists the unit as unconfirmed - it is the only per-frame step used by every RTS camera op, so Go should feed it the real frame ms).

---------------------------------------------------------------------------------------------------

## 1. Default FOV (`pose[8]`)  - Q2.24 / Q2.13

**ANSWER: `pose[8] = 1.0` for all six camera slots, so fovY = atan(1.0) = 45 deg (pi/4) and yScale = cot(22.5 deg) = 1 + sqrt(2) = 2.4142136. xScale = yScale / aspect, aspect = viewport width / height (float).** Nothing in the camera classes changes it afterwards (only copies), including RTS and cut-scenes (.cm tracks have no FOV field).
**CONFIDENCE: confirmed.**
**EVIDENCE:**
- The pose default constructor `0x616D50` (thunk `0x406974`): `memset(pose,0,0x28)`, then `+0x1C (pose[7] dist) = 0x42C80000 = 100.0`, `+0x20 (pose[8]) = 0x3F800000 = 1.0`, `+0x24 (pose[9]) = 1.0`.
- Mission init `0x5615C0` (asm `0x56203A..0x5620AA`): constructs one pose (`CALL 0x406974`), writes `[EBP-0x20] = 0x3F800000` (pose[8] = 1.0 again) and applies it with `0x423EC0` to each of the 6 slots (`slot = base + i*0xC8`, loop `i < 6`).
- The slot ctor `0x423600` only zeroes the track array and blend progress `+0x98 = 1.0`; `0x423290`/`0x423400` copy `pose[8]` unchanged to the renderer camera (`+0xC0`), whose matrix is built in `0x6141A0` (g4 Q2.13).
**GO SPEC:**
```
const DefaultFovTan = 1.0            // pose[8]
fovY  := atan(DefaultFovTan)         // 45 deg
yScale := 1/tan(fovY/2)              // 2.41421356
xScale := yScale / (float(w)/float(h))
```
(near 4.0 / far 4096 in missions as already documented.)

Bonus (same init, slot `+0xA4..+0xBC` = follow-camera collision smoothing block of slot 0, previously open in Q2.6; set once in `0x5615C0` after the slot loop; meaning not traced, raw values): `+0xA4 = 0 (int)`, `+0xA8 = 0x3EDF66F3 = 0.43700...`, `+0xAC = 0x41F00000 = 30.0`, `+0xB0 = 0x42C80000 = 100.0`, `+0xB4 = 0x3F490FDB = pi/4`, `+0xB8 = 0x41C80000 = 25.0`, `+0xBC = 0x41200000 = 10.0`. Also `*(camman+0x2F) = 3` (initial current slot index 3 is overwritten at mission start by `0x429860`).

---------------------------------------------------------------------------------------------------

## 2. RTS camera (slot 4) - Q2.24

### 2.1 rts.cm contents  (file exists: `Resource/rts.cm`, 2646 bytes, text)
**CONFIDENCE: confirmed (data read). It holds four ENTRY/EXIT TRANSITION tracks, not a steady RTS pose.** `CreateCameraTrackArray {size:4}` then four `CreateCameraAnimatedTrack` (map `AnyMap`, x/y/z all 0.0, `rot_a` 0; angles in degrees):

| track | key time ms -> (v_dir deg, cam_dist) |
|---|---|
| `rts_init` | 0 -> (25, 200); 500 -> (25, 400); 800 -> (30, 550); 1200 -> (40, 700); 1600 -> (45, 700) |
| `rts_deinit` | 0 -> (45, 700); 400 -> (40, 700); 800 -> (30, 550); 1100 -> (25, 400); 1600 -> (25, 200) |
| `rts_aim` | 0 -> (45, 800); 400 -> (45, 800); 800 -> (45, 800); 1200 -> (40, 800); 1600 -> (45, 800) |
| `rts_play` | times 0, 200, 300, 400, 500; all fields 0 (blank template that is filled at run time, see 2.3) |

h_dir is 0 in every key (the code substitutes the live heading, see below). `rts_aim` is used only by `0x4404C0` (string xref `0x4408BD`, RTS aim / large-weapon aiming [SI], not traced).
Loaded once by `0x43F7C0` (`"RESOURCE\\" + "rts.cm"` via `0x426330`) from `0x42D980` (control-object init / load restore), so it is available at first RTS entry.

### 2.2 Steady-state RTS camera (slot 4, handler `0x440B30` -> `0x445990`/`0x447740`/`0x447960`)
Active only while `this+0xF5 == 1` (`0x440B30` returns 0 otherwise). Each frame the three camera helpers each fetch slot 4's pose (`0x563C80(0x563DC0())` = current slot, `0x423FE0` = read pose), edit it and re-apply it (`0x423EC0`) **only if the validity probe `0x453930(pose)` returns true** (see 2.4). Pose edits (indices verified against the 10-dword copy `LEA ESI,[EBP-0x2C]`):

1. **Pitch is locked**: `pose[5] = 0x3F490FDB = pi/4 = 45 deg` written in every helper on every call (`[EBP-0x18]` in `0x445990`/`0x447740`/`0x447960`). There is no pitch control in RTS.
2. **Rotate** (`0x447740(dir)`, dir 1/2): `pose[4] += dt * 0.15 * (pi/180)` for dir 1, `-=` for dir 2. Constants: `_DAT_009CFF3C = 0x3E19999A = 0.15`, `_DAT_009CF884 = 0x3C8EFA35 = 0.0174532925`. So 0.15 deg per ms of dt (= 150 deg/s if dt is ms). Constant speed, no ease. Input: dir 2 when (`DAT_00A516D8 != 0` [button/drag flag] and `DAT_00A516DC > 0` [mouse dx]) or action id `0x32` held; dir 1 when (`DAT_00A516D8 != 0` and dx < 0) or action id `0x33`. (`DAT_00A516DC/E0/E4` are the per-frame mouse dx/dy/wheel accumulators written and cleared in the main loop `0x499960`.)
3. **Zoom** (`0x447960(dir)`, dir 1/2): `dist = pose[7]`; dir 1 (zoom in): `dist -= 2*dt`; dir 2 (zoom out): `dist += 2*dt` (asm `uint(dt<<1)`). Then `if (dist < DAT_00A0BBF0) dist = DAT_00A0BBF0; if (2500.0 < dist) dist = 2500.0` (`_DAT_009CFF30 = 0x451C4000 = 2500.0`). Result also stored to `this+0xED` (remembered RTS distance). Input: dir 1 when wheel `DAT_00A516E4 > 0` or action `0x30`; dir 2 when wheel < 0 or action `0x31`.
   **The minimum distance is NOT a constant:** `DAT_00A0BBF0` is the shared follow-camera zoom variable (static initial `0x433B8000 = 187.5`; written by the follow-cam zoom `0x438720`, which snaps it to 80..350 - g4 Q2.6). So RTS min zoom = the player's current follow-camera distance (187.5 until the player zooms the follow camera). Go quirk to keep: share one `FollowDist` variable.
4. **Keyboard pan** (`0x445990(mask)`; mask from `DAT_00A51804` bits: `bit4 -> 1`, `bit8 -> 2`, `bit1 -> 4`, `bit2 -> 8`, i.e. the four direction keys): for each set bit take a horizontal unit vector in camera space, scale by `5.0` (asm `PUSH 0x40A00000`, checked for bit 1), `pose[1] += dt*v.x/10`, `pose[2] += dt*v.y/10` (`_DAT_009CFC20 = 0x41200000 = 10.0`) => **0.5 world units per ms = 500 u/s**. Basis: bit1 = camera forward projected on XY (`*(renderCam+0x78/0x7C)`), bit8 = camera right (`*(renderCam+0x58/0x5C)`), bits 2 and 4 use `0x60CBC0()` (the opposite directions, back/left [SI]). Diagonals are the sum of the vectors (not renormalised).
5. **Edge scroll** (same function, only if the pan mask did not apply; cursor object `0xA516B0`, rect test `0x403E4F(x0,y0,x1,y1)` = `0x593980`, W = `DAT_00A4885C`, H = `DAT_00A48860`):
   - Dead zone: cursor inside rect `(10,10)-(W-10,H-10)` => no scroll, `this+0xE9 = 0`, pitch locked, nothing else.
   - Otherwise one of the edge rects (margin **10 px**): top `(0,0)-(W,10)`, left `(0,10)-(10,H-10)`, bottom `(0,H-10)-(W,H)`, right `(W-10,10)-(W,H-10)`; tested in the order interior, top (rect `(0,0,W,10)`), left, bottom, right.
   - Direction: build `v = (cx - W/2, -(H/2) - cy)` (left edge uses the mirrored `(W/2 - cx, -H/2 + cy)`), `ang = atan2-helper(0x421020 = FUN_007B2240)(v.y, v.x) + K` with `K = 0.9603 (0x3F75BE0B, _DAT_009CFF24)` for the right edge, `2.1816 (0x400BA058, _DAT_009CFF28)` for the bottom edge, `1.5707964 (0x3FC90FDB, _DAT_009CFF34)` for the left and top edges; the rotation matrix `0x60BC50(ang * 3.0)` (`_DAT_009CF798 = 3.0`) is applied to the camera forward (top/left) or right (bottom/right) horizontal vector (normalised, z = 0). **U:** I decoded the data flow but did not prove the exact meaning of the `*3.0` and the per-edge `K`; treat the edge direction as "pan toward the edge", exact angle formula as SI-low.
   - Speed: scroll speed `this+0xE9` is (re)computed only while it is 0 and a mouse delta exists (`DAT_00A516DC/E0 != 0`): `speed = ftol(dist/2500.0 * 35.0 + 5.0)` (`_DAT_009CFF2C = 0x420C0000 = 35.0`, `_DAT_009CF878 = 5.0`, dist = `this+0xED`); the code clamps `speed` both ways to that value so it is simply that number. With no mouse delta the previous `this+0xE9` is reused. It is reset to 0 whenever the cursor leaves the edge. The direction vector is multiplied by `speed` and applied with the same `pos += dt * v / 10`. So at dist 2500 the speed is 40 -> 4 units per ms, at dist 187.5 it is 7 -> 0.7 per ms.
   - Edge scrolling therefore starts only after the mouse moves while on the edge (a stationary cursor placed on the edge with speed 0 does not scroll) [SI from the zero test; the stored value persists while the cursor stays on the edge].
6. **Terrain height follow**: `0x445990` first probes the ground under the pivot (and the 4 screen-edge rays, `0x5600C0`/`0x469D10`/`0x5EF610`/`0x5D4A80`) and sets `pose[3] (z)`: if the ground/obstacle height `h` is above `z` it snaps `z = h`; if below, `z += (h - z) * DAT_00A500BE / 1000.0` (`DAT_00A500BE` = tick dt, `_DAT_009CF778 = 1000.0`); a second probe lifts `z` by `+ (h + 40.0) - pivotZ` (`_DAT_009CFF38 = 0x42200000 = 40.0`) when a building/wall (`obj+8 == 1`, `+0x1E4 == 2`) is within the view. Exact object filters not decoded [U].
7. Pitch/rotate/zoom/pan edits are re-applied via `0x423EC0` (blend mode 1 = instant, g4).
**No other clamp**: there is NO world-bounds clamp on x/y in `0x445990` itself; the only bound is the validity probe `0x453930`.

### 2.3 Entry (`0x43F940` then `0x43FC90`) and exit (`0x442EF0`)
- Phase variable `this+0xF5`: 0 = transition playing, 1 = RTS active, 2 = exit requested, 3 = exit animation playing, 4 = done. `0x42F700` (controller step) calls `0x447860` as the "can enter" test for target mode 4, then `0x43FC90` when mode 4 is entered; `0x442EF0` is the per-frame RTS update (mode 4) and `0x440B30` the input.
- **`0x43F940` / the prologue of `0x43FC90`** (identical code; `0x43F940` is the load-time variant): cursor name `POINT00` (`this+0x1258`), kind `this+0x1254 = 0`, loads the `RTSICON` sprite set once (`this+0x1265`, `0x6099C0`), `0x6169D0(0)` (disables the 3D hero overlay/draw flag [SI]), **`_DAT_00A48CD4 = 0x45FA0000 = 8000.0`** (far-distance / view range override used while in RTS [SI]; global), `0x44CF50(0)`, sets the hero unit `+0x102 = 1` and `+0x23F = 0` (player-controlled flag off, AI takes over), `this+0xF5 = 1/0` as below.
- **`0x43FC90` builds the entry animation**: reads the live camera pose (`0x6140A0`), builds track `rts_play` from the template `rts_init` (indices via `0x429C70("rts_init"/"rts_play")`, track objects `0x428B30`): for every key `i` of `rts_play` (5 keys; key time copied from `rts_init`: 0/500/800/1200/1600 ms):
  - `x,y = pivot x,y` (current slot pose x,y), `z = pose z + template z (0)`;
  - `h_dir = current h_dir` (deg = rad / (pi/180)) for all keys, roll = current roll;
  - `v_dir = template v_dir` (25, 25, 30, 40, 45) except key 0 which is overwritten with the CURRENT pitch;
  - `cam_dist = min(finalDist, template dist)` (200, 400, 550, 700, 700), key 0 overwritten with the CURRENT distance, **last key overwritten with `finalDist`**.
  `finalDist` search: start `d = this+0xED` (remembered RTS distance); `while (DAT_00A0BBF0 < d) { if (0x453930(pose with pivot, v=45 deg, dist=d)) break; d -= 200.0 (_DAT_009CFCA0 = 0x43480000) }`.
  Then `0x429D00` registers the track, `0x423EC0` applies pose to slot 4, `0x429860(2)` switches the camera to **slot 2** (cut-scene track player) and `0x428850(track, clock)` plays `rts_play`; `this+0xF5 = 0`; selection cleared/seeded (`0x451430`, hero added to the selection list, `this+0x1236 = 0`, `this+0x1237 = 0`, `_DAT_00A5704D = 0`, followers of the hero's squad added up to 100).
  The 1.6 s swoop therefore goes from the follow-camera pose to (v 45 deg, dist = finalDist) around the same pivot.
- **`0x442EF0` (RTS per-frame)**: when the track player finishes (`0x428AA0 == 0`) and `+0xF5 == 0`: `0x429860(4)` (switch to slot 4) and `+0xF5 = 1`.
  Exit (`+0xF5 == 2`, set by the mode-switch code on leaving mode 4; trigger key not traced [U]): builds `rts_play` from `rts_deinit` the same way (key 0 = current RTS pose, other keys template dist/pitch, last key: `cam_dist = DAT_00A0BBF0` (the follow-camera distance) and pitch = the follow pitch), plays it in slot 2 (`+0xF5 = 3`), and when it ends (`+0xF5 == 3 -> 4`) hands back to slot 0 (follow camera). Exit duration 1.6 s (0/400/800/1100/1600).
- **Transition from/to the follow camera**: both are camera-track blends in slot 2 around the hero/pivot: entry 0 -> 1600 ms ending at the RTS pose, exit 1600 ms ending at follow dist `DAT_00A0BBF0`. Slot 4's pose is saved/restored with the control object (`this+0x4C`, `0x42D980`).
- **Hero jump** (`0x451530`, hero hotkey or portrait click, see 3.5): sets slot 4 pose `x,y,z = hero position (0x4FEDB0)`, `v_dir = pi/4`, and dist = current dist walked down by 200 until `0x453930` accepts or `dist == DAT_00A0BBF0` (clamp: `if (d < DAT_00A0BBF0) d = DAT_00A0BBF0`), then applies it instantly. Camera moves only when `noShift && (this+0x1237 == heroIdx || clickedFromPortrait)`; otherwise the hero is just selected (voice `...002`) - i.e. pressing the same hero hotkey twice centres the camera.
- **Minimap click** (`0x717240`/`0x717700`/`0x717910`): RMB inside the minimap with `0x717650` true issues a move order to the clicked world point (`0x717700(&pos)` then `0x44CFB0`); minimap camera jump is `0x717240` (reads `DAT_00A0BBF0`, builds the same pose with v = pi/4 and the `0x453930` probe). Not decoded further [U].

### 2.4 Validity probe `0x453930(pose, ...)`  (the only bounds check)
Switches the renderer camera to the candidate pose (`0x6140A0` save, `0x614040` restore, `0x6141A0` rebuild). For the 4 screen corners (0,0), (H-1,0)... (the four `(W-1,H-1)` corner points) it casts a pick ray (`0x6152B0`/`0x6154D0`), requires it to hit scene geometry under a node with a collision shape (`0x5D0480`, `0x5D4A80`), intersect the ground (`0x60E6A0`/`0x60DE40`) and the hit point to be inside the playable map (`0x717910(x,y,z)`); returns 1 only if all four corners are valid. So the camera is bounded by "all four screen corners must see valid map ground", not by a numeric rectangle. A candidate pose that fails is simply not applied (the camera stays where it was) - note this also blocks further zoom-out near map edges.
**GO SPEC (RTS camera):**
```
const RTSPitch = pi/4                      // pose[5], forced each frame
const RTSZoomMax = 2500.0
RTSZoomMin = FollowDist                    // shared var, default 187.5, 80..350 snapped by follow zoom
rotate: h += dt_ms * 0.15 * pi/180 * dir   // dir=+1: action 0x33 or MMB-drag left; -1: action 0x32 / drag right
zoom:   dist = clamp(dist -/+ 2*dt_ms, RTSZoomMin, RTSZoomMax); rtsDist = dist
pan:    pos += dt_ms * (5.0*dirVector) / 10.0     // 0.5 u/ms; dirVector in camera yaw frame, sum of pressed keys
edge:   margin 10 px; speed = int(rtsDist/2500*35 + 5) once per edge-entry after mouse movement; pos += dt_ms*speed*dir/10
apply pose only if allCornersVisible(pose)
entry:  1.6 s track: keys t=[0,500,800,1200,1600] pitch=[cur,25,30,40,45] dist=min([cur,400,550,700,final],..) , final = first of rtsDist, rtsDist-200,... that passes the probe, floor FollowDist
exit:   1.6 s track: t=[0,400,800,1100,1600] pitch 45,40,30,25,(follow pitch) dist 700,700,550,400,FollowDist
```
Camera FOV in RTS = same pose[8] = 1.0.

---------------------------------------------------------------------------------------------------

## 3. RTS mouse selection and orders - Q2.25 (and Q2.15 RTS part)

Handler `0x440B30` (control mode 4), runs only while `this+0xF5 == 1`. Layout (C):
- `this+0xF9` (byte) = current selection count, **`this+0x105 + i*4`** = selected unit ids (slots; ids are 16-bit values stored in int32). Selection limit **100** (loops stop at `count > 'c'(99)` / `< 'd'(100)`).
- **Groups**: group `g` (1..9) stored at `this+0x105 + g*400` (100 ids), count byte at `this+0xF9+g`; `this+0x1236` = active group index (0 = the free selection), `this+0x1237` = last hero index used (1..8), `this+0x1238` = current leader hero, `this+0x104` (byte, via `local_8[0x41]`) = count of units that were selected before the current drag (for shift-box).
- Mouse/keys read by `0x440B30` (`0x5945D0(rect, button)` = button pressed inside the viewport rect `DAT_00A48CCC+0x10..0x1C`, button 0 = left, 1 = right; `0x594360(rect,0)` = left released; `DAT_00A516D0` = left held; `DAT_00A51800` modifier mask: `&3` shift, `&0xC` ctrl, `&0x30` alt (confirmed by `0x4CC570`)). `0x717650()` = pointer is over the minimap/overlay panel [SI].

### 3.1 Click select (C)
LMB press in the viewport with no drag in progress -> cursor `POINT00` and **`0x449B30(noShift)`** at press time: picks the object under the cursor (`0x447AB0`), accepts only a unit of type `+8 == 0xB` that is selectable (`0x453620`) and friendly to the player (`0x5095E0(controlled hero id)` true, or it is the controlled hero). `noShift` = `(DAT_00A51800 & 3) == 0`:
- no shift: if a stored group was active, drop it; clear the selection (`0x451430`, also clears `this+0x1236`, `this+0x48E`); 
- shift: keeps the current selection (if a stored group was active it is first flattened into the free selection).
The clicked unit is added if not already in the list; if it is a squad leader (`0x44A660`) all its squad members (`unit+0x33` list: count at `+2`, ids at `+3`) that are selectable are added too, up to 100. `this+0x48E` (leader) = the unit id if its tier `+0x104 >= 4` and not (shift && previous selection was group 0), else 0. Selected units get the highlight `0x519250(1)`; a voice/text line `RTS_LTINF_00` / `<name>...` is queued (`0x5A11A0/0x5A1550`, random `0x590690(2,4)`). Clicking empty ground or an enemy clears the selection when no shift (the `0x449B30` result is 0 pointer path; nothing is added). Shift-click does NOT toggle an already selected unit (it only adds) [C from code: no remove branch].

### 3.2 Box select (C)
LMB held (`DAT_00A516D0`) with no drag yet -> saves the press cursor in `this+0x48F/0x490`, `this+0x1235 = 1` (dragging), `this+0x7D = 3`. **There is no pixel threshold**: while `this+0x1235 != 0` and the cursor differs from the saved pixel (exact float compare), every frame runs **`0x4489C0(noShift)`**:
1. builds the 4 screen corners of the rect min/max(saved, current) as rays, 6 frustum planes (`0x449AF0`, `0x60D920`);
2. no shift: clears the selection; shift: keeps the pre-drag units (`this+0x104` count) and re-evaluates only units added by this drag (those that left the frustum are removed);
3. loops over all units (`0x54EEC0/0x54EF40`): selectable (`0x453620`) and friendly (`0x5095E0` or the controlled hero), unit position (`0x4FEDB0`) inside all 6 planes (`dot + d >= 0`, `_DAT_009CF5C4 = 0.0`) -> add (max 100); a leader also pulls its squad members.
Release (`DAT_00A516D0 == 0`, `+0x1235 != 0`): `this+0x7D = 0`, `+0x1235 = 0`, selection stays, narrator line queued. The selection rectangle is drawn by the UI code (`0x449AF0` tables), not decoded here.
**Box select is live (re-evaluated every frame while dragging) and includes the squads of any selected leader.**

### 3.3 Group hotkeys (C)
Digit keys '1'..'9' (ASCII `0x31..0x39`, tested with `0x599240(key, mods)`):
- **Ctrl + digit n** -> `0x418310(n)`: if the free selection is non-empty, copy it into group n (`this+0x105+n*400`, count `this+0xF9+n`), narrator line `RTS_NARRATOR_001`.
- **Alt + digit n** -> `0x44AAD0(n)`: if group n is non-empty: deselect the current selection, make group n the active group (`this+0x1236 = n`, units highlighted), line `RTS_LTINF_00`. Returns 0 (no effect) for empty groups.
- Plain digit does nothing in this handler (no recall without Alt). Shift+digit is not special. Ctrl+Alt+digit: Ctrl wins.
- With a group active, a shift-click/shift-drag first flattens it back into the free selection (`0x449B30` / `0x4489C0` copy `this+0x105+g*400` to `this+0x105`).
Hero hotkeys: action ids `0x19..0x20` = hero 1..8 (`1 JOAN_OF_ARC, 2 JEAN_DE_METZ, 3 LAHIRE, 4 ALENCON, 5 ORLEAN, 6 charlie7, 7 arthur_de_richemont, 8 FLAVY`, `0x451530`), plus clicking/right-clicking a hero portrait on the HUD panel (`0x6FFD90` picks the panel icon, LMB -> select, RMB -> select + camera jump).

### 3.4 Right-click orders (C for structure; SI for 6/7/8)
On RMB press in the viewport (`local_1b8`) **`0x44AC60(&kind,&target,&pos)`** classifies what is under the cursor and `0x440B30` dispatches (the same function also sets the cursor sprite/kind while hovering). If no unit is selected (`count == 0`) the classification returns 0 (no order, cursor `POINT00`). Priority: first the nearest pickable scene node under the cursor (units/items), else the ground (`0x452830` ground pick).

| kind | meaning (from `0x44AC60`) | handler | order (task id of `give_task`, g1/g5) |
|---|---|---|---|
| 0 | ground / nothing hit | `0x452830` ground pick, `0x44CFB0(pos, ctrl=(mods&0xC))` | **12 RTS_MOVE_TO** (ctrl up) or **19** (ctrl held: internal task `0x535E30`, the ctrl "move" variant) |
| 1 | hostile unit (`0x5094D0` true) | `0x44EB80(unit)` | **13 RTS_ATTACK_UNIT**, target = unit id, for each selected non-hero-controlled unit |
| 2 | attackable item/prop (types `+0x4E` in {1,4,0x12} with HP, or type 10 with `+0x25E == 0`) | `0x44F1F0(item)` | **17 RTS_ATTACK_ITEM** |
| 4 | object with `+0xA2` flag (approach point, e.g. gate/ladder/siege spot) | `0x44CFB0(obj pos, ctrl)` | 12 / 19 (move to that object's position) |
| 6, 7, 8 | friendly squad leader under cursor while the selection contains non-leader units (6: selection holds a unit of the 3 special siege-crew types `0x5270B0` names; 7: units with tier <3 of another team; 8: tier >= 4 leader and other selected tier >= 3 unit) | `0x44F750(leader, 0)` | **squad reassignment**: units are assigned to the leader's squad (list `+0x33`, capacity `0x448080()`), cursor `ASSIGN01`, `this+0x7D = 7`; when the squad would overflow a dialog (`0x4DE530`, `this+0x1269 = 1`, `this[0x492] == 7` branch at the top of `0x440B30`) asks which units to take |
| 9 | friendly unit that is not assignable (placeholder/blocked) | message only (`CASSTO00`, `RTS_LTINF_0*`), no order | - |
| 10 | interactive building/weapon in range (`+0x4E == 3` -> `BARR01` cursor kind 0xF; `== 0x10` -> `WEAPON00/IRON01/WOOD01` kinds 0x10-0x12, range `_DAT_009CFCC8 = 0x44000000 = 512.0`, `_DAT_009CFC68` for the second case) | `0x440B30` inline | **15 LARGE_WEAPON_PUSH** (arg flag 1/0, `0x44F750` path `4E4520(0xF,...)`) / enter building: sets `this+0x7D = 10`, opens a UI (`0x6C0310(1)` barracks-type, `0x6ED3E0(1)` workshop-type) |
| 0xB | the controlled hero itself (or main character within `_DAT_009CF9C4`) | `0x452720(unit)` | switch control to that hero (effect `0x4EEF00(0x200,...)`, `this+0x7D = 0xB`) |
> Correction 2026-12-13 (i56 Q4, [C]): the kind rows above are partly wrong. Kind 6 is not a squad assignment: it crews a siege engine (target +0x38C != 0, a crew row not full per `0x50D550`, a live non-leader light infantry selected; task 15 LARGE_WEAPON_PUSH, cursor 8 ASSTO_00). Kind 8 is escort / follow (task 10 FOLLOW_UNIT, cursor FOLLOW01). Kind 7 is the squad join (cursor ASSIGN01, overflow dialog 0x4DE530). Kind 9 is the no-order case (different side, or the target has no squad). Kind 0xB is a talk event (0x4EEF00(0x200, radius 100), ctl +0x7D = 0xB; the leader must be the controlled hero, exactly one leader selected, target +0x2E9 != 0, within 100.0), not a control switch. Test order after the hostile pick: 0xB, 1, 6, 8, 9, 7. See FACTS lines i56#Q4.

> Correction 2026-12-13 (i57 Q3d, Q4 row 16, [C]): i56 Q4 is confirmed for kind 6 (crew assignment via target +0x38C, 0x44AC60 l.432-458) and for kind 0xB (talk through 0x452720 event 0x200 sub 1, no switch of control). Further, the kind 10 row is wrong: 0x440B30 case 10 gives no task 15 and no walk; it opens siege-weapon control (ctl +0x7D = 10, 0x6C0310(1)) when the first selected squad unit (or the leader) has the item owner's nation, item +0x97 == 1, distance <= 512.0 and level > 3.

Also issued: **10 FOLLOW_UNIT** (`4E4520(0xA, ...)` in `0x44F750` when the target is a friendly leader and the "follow" branch is taken).

Order record `0x4E4520(rec, taskId, tag, a, b, c, d)`: `{u32 id; u8 tag = unit+0x2A9 + 1; i32 a,b,c,d}`; `0x528300(unit)` first cancels the unit's current order, `0x527FB0` pushes it, `0x4BB660 + 0x584580(1)` interrupts a unit that is mid-order (`unit+0x2A1`). For a move: `a = ftol(x)`, `b = ftol(y)`, deadline = `DAT_00A500BA + 180000` (now + **180 s**), z carried separately. The unit's own timeout then follows the task handlers in g5 (RTS_MOVE_TO 20000 ms per leg).

### 3.5 Group move formation (`0x44CFB0`) (C structure / SI for exact final rotation)
1. Valid only if the target is reachable (`0x693580(x,y,z,1)` ok); otherwise a refusal (`CMOVTO00`/message, `this+0x7D = 5`).
2. Selected units are bucketed by their unit-type id `unit+0x31` (squad/type id), sorted ascending (insertion), per bucket count `n_t`.
3. Block layout of the buckets: `cols = ftol(sqrt(numBuckets))` (`FUN_007B2344` + `0x590740`), block spacing **400**; block `j` offset: `bx = ((cols-1)*400)/2 - (j % cols)*400`, `by = -(j / cols)*400`.
4. Inside a bucket (unit spacing **80**, **200** for units whose type class `+2 == 8` (siege/large units), `_DAT_009CF794 = 2.0` for the centring): `ucols = ftol(sqrt(n_t))`, unit `k` (in unit-slot order): `ux = ((ucols-1)*sp)/2 - (k % ucols)*sp`, `uy = -(k / ucols)*sp`.
5. The whole pattern is rotated by the heading from the selection centroid (`0x60CDC0` accumulation, `1/count` scale `0x60CE80`) to the clicked point: `0x577190` + `0x577B90(clickX - cx, clickY - cy)` (atan2 -> sin/cos `0x577B10/0x577B50`), then `pos = click + R*(bx,by) + R*(ux,uy)`, each unit gets `RTS_MOVE_TO` to its own slot position. If a bucket has more than one unit and the unit is a squad member (`0x4216D0 != 0`) while it is a leader's follower, the leader's squad formation record `squad+0x38/0x3C/0x40/0x44` is also updated with the new anchor and facing (`0x4FA0F0(1,1)`), so followers keep formation after the move.
6. Single-unit selection: just the click point (offsets 0).
7. Feedback: `this+0x7D = 0xC` (ctrl up) / `4` (ctrl), cursor `MOVTO00` (kind 6, or 0xE for ctrl) animated; a bark line chosen by the first selected hero (`RTS_<NAME>` + `001/002` etc. via `0x453DA0`).
**GO SPEC (formation):**
```
func formation(sel []Unit, click Vec2, centroid Vec2, ctrl bool) {
  buckets := groupByTypeAsc(sel, func(u) u.TypeId31)           // +0x31
  heading := atan2(click.Y-centroid.Y, click.X-centroid.X)
  cols := int(math.Sqrt(float64(len(buckets))))
  for j,b := range buckets {
    bx := float32((cols-1)*400)/2 - float32(j%cols)*400; by := -float32(j/cols)*400
    sp := 80.0; if b.class==8 { sp = 200 }
    ucols := int(math.Sqrt(float64(len(b.units))))
    for k,u := range b.units {
      ux := float32((ucols-1))*sp/2 - float32(k%ucols)*sp; uy := -float32(k/ucols)*sp
      p := click + rot(heading, (bx+ux, by+uy)); give(u, ctrl?19:12, p, now+180000)
    }
  }
}
```
(`ftol(sqrt(n))` truncation is inferred from `__ftol` of the hidden `FUN_00590740(sqrt)` return; the 1.0..3 unit case gives `ucols = 1,1,1,2` - if `sqrt` is really `ceil(sqrt)` the 2-unit case differs, **U**, check once in a runtime capture.)

### 3.6 Cursor and UI (C)
Cursor sprite name is an 8-char field `this+0x1258` with kind `this+0x1254`, animated by `0x442EF0` every `0x32 = 50 ms` by incrementing the trailing frame number (`name[:6]+NN`), wrap when the next frame does not exist. Names seen: `POINT00` (idle), `MOVTO00` (kind 6; ctrl: kind 0xE), `CMOVTO00` (kind 7: refused/combat move marker), `ASSIGN01` (kind 9), `CASSTO00` (0xB, controlled-hero warning), `BARR01` (0xF), `WEAPON00/01` (0x10), `IRON01` (0x11), `WOOD01` (0x12); hover over an enemy picks an attack cursor by the first selected unit's class (`0x44EB80`: class 1 -> kind 3, classes 2-4 -> kind 2; names not read). Sprite set `RTSICON` (loaded `0x6099C0("RTSICON",1,0)`) draws the command icons; clicks on RTS icon buttons are handled on LMB RELEASE by `0x44A690` / `0x44A430` (before the world click is processed). Their contents (command bar actions) were not decoded [U].
Other keys in the RTS handler: action `0x13` -> `0x453790(1)` (call `0x43B490` on every selected tier>=4 unit) and `0x14` -> `0x453790(0)` (`0x43B990`, only if Alt is not held) - formation/stance toggles for the selected leaders [SI], not decoded. `DAT_00A51D5E == 0x39` (Space) calls the hero-select path with index 9 (no case, effectively a no-op).
Double-click: **no double-click logic exists** in `0x440B30` (no timestamp compare against `DAT_00A500BA`). The "second press of the same hero hotkey centres the camera" rule above (`this+0x1237`) is the only double-press behaviour.
Command points: unchanged from Q4.6 (never spent); nothing in `0x440B30` checks or spends them (the only `EGATK`-like pre-charge is in other code).

---------------------------------------------------------------------------------------------------

## 4. Open items (U)
- Exact trigger that sets `this+0xF5 = 2` (RTS exit key) and the `0x4404C0` (`rts_aim`) mode.
- Edge-scroll direction angle formula (the `*3.0` and per-edge `K`), whether the stored speed persists while the cursor stays on the edge, and the exact `0x60CBC0` vectors for the 4 pan keys.
- `ftol(sqrt)` vs `ceil` in formation column counts; unit order inside a bucket (slot order assumed).
- RTS icon command bar (`0x44A690`, `0x44A430`), `0x4404C0` aim, `0x717650` minimap-overlay flag meaning, `0x717240` minimap camera jump details.
- `dt` (`DAT_00A500B6`) unit still unproven (assumed ms/frame).
- Init value of `this+0xED` (the remembered RTS distance before the first RTS entry).

## 5. Corrections to existing docs
- g4 "RTS camera UNRESOLVED / 1400 / 55 deg": the Go defaults are wrong. Real: pitch locked to 45 deg (pi/4), distance 187.5 (shared follow min) .. 2500, entry dist found by the 4-corner visibility walk from `this+0xED` stepping -200, rotate 0.15 deg/ms, zoom 2 u/ms, pan 0.5 u/ms, edge margin 10 px.
- Q2.24 default FOV: `pose[8] = 1.0` (fovY 45 deg), see sec 1. g4's "no code writes it" was wrong: the pose constructor `0x616D50` does.
- Q2.15 RTS part: no pixel drag threshold; click select happens on press; ctrl+digit assigns, alt+digit recalls; shift only adds.
