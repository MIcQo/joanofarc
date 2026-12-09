# S03 — Input and Camera (deep dive, milestone M3)

> Phase 4, **implemented in M3** (`internal/input`, engine play session; §6). Confidence: [C]/[S]/[H]/[?]. Camera follow tuning (Q2.6), mouse-look rounding (Q2.15) and the `CONFIG.DAT` binding storage remain open.

## 1. Devices and polling [C]
DirectInput 8 keyboard and mouse (`0x592380`, failure messages for each). Polled once per frame in the input step (`0x52F930`, a 46-case hotkey dispatcher) between render and update (doc 02 §3.3). Joypad buttons come through the `J_*` columns of `DEFAULTK`.

## 2. Bindings [C] (`STD.SET` tables)
- `DEFAULTK` (55 rows): `KEY_ACTION` (display text), `K_KEY` (keyboard scheme, DIK scancode hex), `J_KEY` + `J_JOYPAD` (joypad scheme), `FPS_KEY` + `FPS_MOUSE` (keyboard + mouse scheme; mouse buttons 1/2 = light/heavy attack). The full default map is in doc 03 §3. **M3 [C]:** 9 rows are section headings or carry no key ("Chain", "Combo Window", "Command Guillaume de Flavy"); every other row maps to one action, 118 bindings over the three schemes. `0` or empty means "none" (e.g. `FPS_KEY 0` + `FPS_MOUSE 1` for light attack). `J_JOYPAD` is hex too: "Center camera" uses button `A` (10). "Center camera on main character" appears twice (joypad row, then `K_KEY 2A` = Shift).
- `KEYDESC` (115 rows): `DEVICE`, `EVENT` (scancode), `STRING` (key name shown in the remap UI).
- Remapping: `remapkey.cpp` with the "remap_key_system" interface. The current bindings persist in `CONFIG.DAT` [S]; **M3:** the shipped `CONFIG.DAT` does not contain the scancodes as bytes, 16-bit or 32-bit values (the arrow keys' `C8`/`D0`/`CB`/`CD` never occur), so the stored form (indices into `KEYDESC`, a scheme number, …) needs the RT3.4 diff. The Go port keeps remaps in `joa.toml` (`[controls] scheme`, `bind = "K.LIGHT_ATTACK=key:2C"`).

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

## 6. Go implementation (M3)
- **`platform`:** the key enum now covers every keyboard event `KEYDESC` names (punctuation, numpad, navigation) except the duplicate numpad-Enter and right-Control codes.
- **`input`:** `Scancode` (DirectInput) ↔ platform key table; `KeyNames` from `KEYDESC`; `Action` (45 actions, stable names); `Bindings` from `DEFAULTK` for schemes K/J/FPS with `Set` (a binding triggers one action per scheme: the previous owner loses it [H]), `Reset`, `Overrides`/`ApplyOverrides`.
- **Per-tick frames:** `Sampler.Feed` takes each platform poll (full held state; presses accumulate) and `Tick` returns the `Frame` for the tick: held and newly pressed actions, accumulated mouse look (FPS: 0.25°/pixel [H]; optional whole-degree rounding with carry, `RoundLook`, Q2.15), clicks and the cursor. The engine hands every frame's poll to the mode's `OnInput` hook, also on frames that run no tick: each poll clears key presses and mouse motion, so a tick-only reader loses them at 60 fps. `MoveIntent` turns a frame into forward/back, strafe, turn (K: 6°/tick [H]; FPS: mouse) and walk.
- **Camera:** `Pose` (the original's orbit model), `Camera` with follow mode (yaw offset changed by `,`/`.`, zoom by numpad ±/wheel, centre on Shift/joypad A; pivot and yaw close 25% of the gap per tick; distance 260, pitch 22°, pivot +60 [H: Q2.6]), RTS overview (pans with the movement keys, distance 1400, pitch 55° [H]) and track mode. `TrackPlayer` interpolates every `.cm` field linearly on its raw value (unwrapped `h_dir` turns the long way as authored) and reproduces each key exactly at its frame time; `S2L1.cm`'s 11 keys over 52 s check out.
- **RTS:** `RTS` (F2 toggle, `Quit` for `quit_rts_mode`), click / Shift-click / box selection of friendly units, hero hotkeys, and `Order`: enemy unit → `RTS_ATTACK_UNIT` (13), item → `RTS_ATTACK_ITEM` (17), ground or a friend → `RTS_MOVE_TO` (12). Orders go to an `OrderSink` (gameplay, M9; may refuse, e.g. for command points); command points are only read through `CommandPoints`.
- **`physics.Drive`:** direct control for one tick (turn, then forward `RunSpeed`/`WalkSpeed`, back `ShiftBackSpeed`, strafe `ShiftLeft/RightSpeed`), sliding along polygon borders and pushed out of other units' cylinders [H: Q2.11].
- **Engine (VS1):** `game -mission N -play [-scheme K|J|FPS] [-track name]` (default scheme FPS when `joa.toml` names none; in FPS action mode the cursor is captured for mouse look via `platform.CursorCapturer`, and freed in RTS mode, cut scenes and on focus loss; with a free cursor a right-drag orbits the follow camera): Joan joins the population as the next slot, the player drives her with the bindings (run/walk/back/strafe/idle/guard clips, light/heavy attack one-shots), the follow camera trails her, F2 switches to RTS mode where units are projected for picking, the cursor ray is marched against the ground height, and move orders path-find each selected unit (A* + smoothing + mover). Joypad devices are not polled yet (the J scheme's keyboard hotkeys work).
- **Spawn (interim until the script VM, M8a):** without `-pose`, the hero starts where the mission script's init block puts her, read from its literal `load_unit`/`add_unit` → `set_unit_pos`/`set_unit_dir` statements (S1L1: (15021, 12684), 115°; S3L1: (8951, 8697), 260° = Mission 2 autosave slot 135), and the stage containing that point is rendered. A spawn off the walkable polygons is moved to the nearest one, and `physics.Drive` lets an off-mesh unit walk back onto the mesh.
- **Tests:** bindings from synthetic and shipped `DEFAULTK`, remap/override round trip, frame folding (taps shorter than a tick, rounding carry), camera modes, track interpolation, RTS selection and order mapping; T1: shipped track keys, the end-to-end VS1 run on Mission 1 (run 150 units in 30 ticks, turn 90° in 15, F2, select Joan, right-click → she stops within 1 unit of the ground point) and the S2L1 cut-scene through the play session.

## 7. Open questions
Q2.6 (follow distance, height, damping, collision: RT5.4 captures or `camman` reading; the Go values are [H]), Q2.15 (mouse-look rounding; option off by default), the `CONFIG.DAT` binding layout (RT3.4), joypad polling (platform), Q4.6 (spending path; M9).
