# S03 — Input and Camera (deep dive, milestone M3)

> Phase 4. Confidence: [C]/[S]/[H]/[?]. **Partial:** input bindings and the RTS-mode resources are established; camera internals are still open (Q2.6, Q2.15).

## 1. Devices and polling [C]
DirectInput 8 keyboard and mouse (`0x592380`, failure messages for each). Polled once per frame in the input step (`0x52F930`, a 46-case hotkey dispatcher) between render and update (doc 02 §3.3). Joypad buttons come through the `J_*` columns of `DEFAULTK`.

## 2. Bindings [C] (`STD.SET` tables)
- `DEFAULTK` (55 rows): `KEY_ACTION` (display text), `K_KEY` (keyboard scheme, DIK scancode hex), `J_KEY` + `J_JOYPAD` (joypad scheme), `FPS_KEY` + `FPS_MOUSE` (keyboard + mouse scheme; mouse buttons 1/2 = light/heavy attack). The full default map is in doc 03 §3.
- `KEYDESC` (115 rows): `DEVICE`, `EVENT` (scancode), `STRING` (key name shown in the remap UI).
- Remapping: `remapkey.cpp` with the "remap_key_system" interface. The current bindings persist in `CONFIG.DAT` [S] (map via RT3.4).

## 3. Control schemes [S]
| Scheme | Movement | Facing | Attacks |
|--------|----------|--------|---------|
| K (keyboard) | arrows: forward/back; left/right turn | keys | Q light, W heavy, E defend, S energy, Z ranged mode |
| J (joypad) | stick [H] | stick | buttons 4/3/2 |
| FPS (keyboard + mouse) | W/S, A/D strafe, Shift walk | **mouse look** | mouse 1/2 |
Under the FPS scheme, mouse look is simulation input (it turns the hero), so it is snapshotted per 30 Hz tick (doc 02 §8.1). Whether the original rounds mouse deltas to whole degrees: Q2.15.

## 4. Action / RTS mode [C]/[S]
- Toggle `F2` (`DEFAULTK`); scripts can force an exit (`quit_rts_mode`) or query it (`is_rts_mode`).
- RTS tasks map to task ids 12 (`RTS_MOVE_TO`), 13 (`RTS_ATTACK_UNIT`) and 17 (`RTS_ATTACK_ITEM`) (S09 §4).
- **Command points:** only `MAX_COM` (2000) is used by code. The consumption constants `COM_LIM`, `COM_TIME` and `COM_CONS` are **dead** (never read; S09 §1). So the "1 point per 1000 ms" consumption from the file comments does not happen as written. **Regeneration is resolved (Phase 4B, §5):** points live at `0xA5B9F0` (controller `+0x08`), are refilled to `MAX_COM` at mission init and grow 1:1 with the main character's XP gains, capped at 2000. They persist in `Player.dat` (last tail short, S12 §5). Only the spending path is open (Q4.6, RT4.5).
- RTS barks: stereo `RTS_*` sounds (S10 §3).

## 5. Camera [C] model / [?] follow tuning
**Pose model [C].** A camera pose is an orbit: pivot `x, y, z`, `h_dir` (yaw), `v_dir` (pitch), `rot_a` (roll) and `cam_dist`. Angles are degrees in data and **radians internally**: the developer pose dump in the in-mission input handler `0x42E1A0` (scan code `0x37`, gated by the debug byte `0xA5BA61`) divides by π/180 (`0x9CF884`) and prints exactly the `.cm` syntax, so `.cm` files were authored by dumping live poses.

**Cut-scene tracks: `.cm` [C].** One per map step (32 files). Grammar: `CreateCameraTrackArray { size:N; }`, then N × `CreateCameraAnimatedTrack { map_name; track_name; track_point_count:K; K × { frame_time (ms); x; y; z; h_dir; v_dir; rot_a; cam_dist } }` (floats may carry an `f` suffix). Only `S2L1.cm` holds a track (`joan_cut_scene_1`, 11 keys over 52 s, `cam_dist` 200). `h_dir` is **unwrapped** (it climbs past 360°, up to 532°), so interpolation must be linear on the raw value, not shortest-arc. Interpolation mode (linear vs spline) [?]. Loaded by `0x428E90` (`camres.cpp`); script control via `start_cut_scene_camera`, `change_camera_in_cut_scene`, `turn_camera` (no `CAMERA` statements in shipped scripts, S08).

**Gameplay camera [?].** Keys: numpad +/− zoom, `,`/`.` rotate, Shift centre. The input object's `+0x10` holds a camera/control mode, and mode 4 is a special mode entered via key `0x17` [S]. Follow distance, height, damping and collision (Q2.6) and mouse-look rounding (Q2.15) are still open. They need `camman.cpp` reading plus RT measurement.

**RTS command points [C] (Q4.6).** Stored at `0xA5B9F0` (controller `+0x08`). Set to `MAX_COM` (2000) at mission init (`0x456960`). The add-XP routine `0x5229A0` (unit XP at `+0x126`) adds **the same amount** whenever the main character gains XP, capped at `MAX_COM` and skipped when the controller mode `0xA5B9F8` is 4. The value is carried in the profile record (`+0x40`; `0x41C810` reads it, `0x720CA0` stores it). Spending is not a direct write to the global [?], so RT4.5 observes the bar.

## 6. Go mapping (preview)
An `input` package with an action map loaded from `DEFAULTK` (and later from the user's `CONFIG.DAT`), three schemes, and per-tick snapshots. A `camera` package with third-person follow, RTS and track playback modes.

## 7. Open questions
Q2.6, Q2.15, Q4.6.
