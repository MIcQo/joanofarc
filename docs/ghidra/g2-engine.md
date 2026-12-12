# g2-engine: engine loop / modes (Q1.1, Q1.9, Q1.6, Q1.11, Q1.7, Q1.5)

Method: Ghidra headless decompile of `joan.exe`, plus a full-program disassembly dump grepped for immediate stores and absolute addresses. The sys object is the global at **0xA50088**, so sys+N is the absolute address 0xA50088+N (for example sys+0x10 = 0xA50098, sys+0x18 = 0xA500A0, sys+0x151 = 0xA501D9). Its base-class vtable is 0x9D8F08. The derived (game) vtable is 0x9D5D68, constructed at 0x4D6B90.

---------------------------------------------------------------------------
## Q1.1 Game modes 1, 2, 11, 13 and the full mode graph

**ANSWER:** every mode has a name and role below. Modes 2 and 11 are never requested anywhere in the binary (dead code). Mode 1 is a one-frame "return to menu" hop. Mode 13 is a mission-transition stub that is entered by a direct, immediate switch, not by the deferred setter.

**CONFIDENCE:** confirmed-by-code for the mechanism and call sites. Role names for 12 and 13 are strong-inference.

### Mechanism
- **Setter 0x4D7E70:** `sys[+0x3C] = arg`, requested mode only.
- **Loop 0x499960**, in the `WAIT_TIMEOUT` branch, before render: `if (sys+0x3C != sys+0x3A) FUN_00499540(sys+0x3C)`.
- **0x499540(new):**
  1. Switch on the OLD `+0x3A` and call its **exit** handler.
  2. If `+0x3A != new`: `+0x3B = +0x3A; +0x3A = new; +0x3C = new`.
  3. Switch on the NEW `+0x3A` and call its **enter** handler.
- **Enter handlers run even if new == old.** Direct calls to 0x499540 (not the setter) therefore re-run exit and enter.
- **Direct (immediate) callers of 0x499540:**
  - 0x4D6DA3, in shutdown: `499540(0)` runs the exit of the current mode.
  - 0x751750: `499540(0xC)`.
  - 0x720CA0: `499540(0xD)`.
- **Setter callers pass only {0xE, 0xF, 1, 3, 9, 0xC}.** Nobody passes 2, 0xB or 0xD to the setter.

### Per-mode handler table
Enter and exit come from the 0x499540 switch. Render comes from the `0x4D48F0` switch on `+0x3A`. Input comes from the `0x52F930` jump table at 0x530BD0, indexed by mode-1. Update comes from `0x4E5FC0`.

| Mode | Enter / exit | Render | Input (0x52F930) | Update (0x4E5FC0) | Role |
|---|---|---|---|---|---|
| 0 | none | none | none | none | Boot value. `499540(0)` at shutdown only runs the exit of the current mode. |
| 1 | none | `0x47B7A0` (empty) | `0x47B7C0`: requests mode 3 | none | One-frame hop "go to main menu". |
| 2 | enter `0x4797A0` builds a debug "sample" world; exit `0x47B2B0` tears it down | none (`4D48F0` has special mode-2 cases) | none | none | Dead debug sample scene (see below). |
| 3 | none (empty) | `0x47B830` | `0x405231` | `0x70ACB0`, `0x751750`, `0x73DB40`, `0x6E5280` | Main menu. |
| 4-8 | empty (no enter/exit) | empty | table entries exist | none | Unused legacy. |
| 9 | none | `0x44C800` (world; `0x6F97D0` instead of `0x6F98A0` for the clear) | `0x40774D` (obj 0xA48CC0) | huge mission block | In mission. |
| 10 | none | none | none (table entry = fall-through) | none | Unused. |
| 11 | enter `0x75F580`: `*0xA58F90 = 1`; exit `0x75F5A0`: `*0xA58F90 = 0; FUN_0042FEF0()` | `0x75F600` (empty) | `0x75FA50`: `FUN_0041C810(); setter(9)` | none | Dead "skip to mission" stub. |
| 12 | enter `0x755E30`; exit `0x756190` | `0x756430` | `0x47BD40` -> `0x75F180` | none | Scenario loading screen. |
| 13 | enter `0x755840`: `*0xA58F90 = 1`; exit `0x755860`: `*0xA58F90 = 0; FUN_0042FEF0()` | `0x7558C0` (empty) | `0x47BE30` -> `0x755D80` | none | Next-mission transition stub. |
| 14 | enter `0x6D61D0`; exit `0x6D6230` | `0x47BEF0` | `0x40946C` (skip) | `0x6D6370` | Logo / intro movies. |
| 15 | enter `0x6B56B0`; exit `0x6B5880` | `0x47BFD0` | `0x408DD2` | `0x6B5900` | Credits. |

Mode 12 detail:
- Enter loads `SL_BG1` and `SL_COM`. It then loads one of 8 per-mission pictures chosen by the mission index. The index comes from `DAT_00A58FA7` (the current mission) or, when `obj+0x8F == 1`, from the save record at `[obj+0x90]+0x19A`.
- `obj+0x8F` is the load kind: 0 new, 1 load save, 2 transition.
- The state machine at `0x75F180` (object at 0xA58F90) ends in state 8 with `setter(9)`.

Mode 2 detail: enter 0x4797A0 reads `map\sample.pfd`, creates world "sampleW" ("sample world"), adds a test sky mesh `test\sky_mesh.SMO`, and so on. It is a developer sample scene.

### Transition graph
```
boot 0x42CA90 --setter(14)--> 14 Movies
14 --0x6D6370 when movie list finished--> 1
1  --input hop 0x47B7C0--> 3 Menu                       (also: 52F930 confirmed "quit mission" -> 1 -> 3)
3  --0x70ACB0 start/continue/load (0x41CC80 loads mission)--> 12
3  --0x70ACB0 credits button--> 15
3  <--0x6E4A20 fade-out end (sub-state 5, +0xBD==0) ;  0x6B5900 credits end (state 6)
12 --0x75F180 state 8 (load finished)--> 9
9  --0x6E4A20 end-of-mission fade--> 3  (or 0x70D670 when +0xBD==1)
9  --in-game menu 0x720CA0--> 12 (kind 1 = restart/reload) ;  --> 13 (kind 2 = next mission, IMMEDIATE 0x499540(0xD), sets DAT_00A58F95=1, DAT_00A59298=3)
13 --input 0x755D80: FUN_0041CC80(DAT_00A58FA7+1,1,1); setter(12)--> 12   (loads mission index+1)
9  --0x6CE450 ending states (END_GOOD_7 / END_BAD_7)--> 15
12 / 3 / 9 <-- 0x52F930 hotkeys: key 0x74 (DAT_00A51D5E==0x74) -> 12 (DAT_00A58F95=1, loads DAT_00A58FA7+1); key via file dialog -> 9
0x751750 (called from the menu/mission-select path) --IMMEDIATE 0x499540(0xC)--> 12
```
The other setter(12) call sites are 0x6F3C90, 0x6B7D50, 0x6539A0, 0x70A370, 0x720CA0 and 0x70ACB0; they are menu/UI result handlers. The setter(9) call sites are 0x471620 (mission pre-start finished), 0x52F930 (file-dialog scenario load), 0x75F180 and 0x75FA50.

**GO CHANGE** (`internal/engine/mode.go`):
- Rename and re-document:
  - `ModeUnknown1` -> `ModeReturnToMenu` (1). It has no enter, exit or render handler; its only behaviour is one input pass that requests mode 3. It lasts exactly one frame.
  - `ModeInitLoading` (2) -> `ModeSampleScene` (dead; the sample world is never requested).
  - `ModeUnknown11` -> `ModeSkipToMission` (11, dead). Enter sets `flag=1`, exit sets `flag=0`, input requests 9.
  - `ModeUnknown13` -> `ModeNextMissionHop` (13). Enter and exit are the same flag set and clear. It is only entered via the immediate switch from the in-game menu. Its input requests mode 12 for mission index+1.
- Modes 4-8 and 10 stay unused. Mode 9 has no enter or exit handler (mission setup happens in the loaders).
- Mode switch semantics to mirror:
  - Apply the pending mode at the top of the frame, before render.
  - Run exit(old), then set `prev = cur` and `cur = new`, then run enter(new).
  - An immediate switch re-runs exit and enter even when new == old.

---------------------------------------------------------------------------
## Q1.9 sys+0x0C / 0x0D / 0x11 flags and WM_ACTIVATE handling

**CONFIDENCE:** confirmed-by-code.

**Window procedure chain:** 0x4D7D60 -> 0x4D7EF0 -> 0x603E20 -> 0x5A1E20 (base class WndProc).
- **0x4D7EF0:** `WM_CLOSE (0x10)` sets byte `0xA501D9` = **sys+0x151 = 1** and returns 0. This is the "paused" flag, not a destroy. The close button and Alt+F4 therefore do not close the window; they raise a quit-confirm state. **Correction 2026-12-13 (i55 Q4):** not a quit-confirm state; the close request starts the quit-to-Windows fade (0x6E4C00(1)). See [i55](i55-open-rules.md).
- **0x603E20:**
  - `WM_SYSCOMMAND (0x112)` with wParam `0xF170` (`SC_MONITORPOWER`) calls `ShowWindow(hwnd, SW_MINIMIZE=6)`.
  - `WM_INPUTLANGCHANGEREQUEST (0x50)` returns 0.
- **0x5A1E20:**
  - `WM_CREATE (1)`: `+8 = hwnd`.
  - `WM_DESTROY (2)`: `+8 = 0; +0x12 = 1; vtbl[0](); +0x12 = 0; PostQuitMessage(0)`.
  - `WM_PAINT (0xF)`: `+0x11 = 1`.
  - **`WM_ACTIVATEAPP (0x1C)`:** `+0x0C = (byte)wParam`. If 0, call `vtbl+0x10`. Otherwise call `vtbl+0x14` and set `+0x11 = 1`.
  - Everything else goes to `DefWindowProcA`.
  - `WM_ACTIVATE` (6) is not handled.

**Derived vtable 0x9D5D68:** `+0x10 = 0x603EB0` (deactivate), `+0x14 = 0x603F20` (activate), `+0x1C = 0x4D7B70 -> 0x603FD0`.
- **Deactivate (0x603EB0):**
  - Calls `0x5A1D80`, which sets **`+0x0D = 1`** (suspend).
  - Music volume to 0 (`0x59B150(0)`).
  - SFX volume to 0 (`0x586620(0)`).
  - `0x49C080(0)` and `0x63C6D0(0)` pause the unit and actor voice sources.
  - `0x5929F0` unacquires the DirectInput devices.
- **Activate (0x603F20):**
  - `0x5A1DB0` sets **`+0x0D = 0`**.
  - Calls `vtbl+0x1C` = `0x603FD0`. If `0x5FF420() > 0` (the device is `D3DERR_DEVICENOTRESET`), this runs `0x5FF4A0`, a full device **Reset** (vtable `+0x38`) that recreates the resources.
  - `0x592AE0` re-acquires input.
  - Volumes are restored from config bytes `DAT_00A57FF2` (music) and `DAT_00A57FF4` (sfx).
  - `0x49C080(1)` and `0x63C6D0(1)` resume voices.
  - Cursor restored from `DAT_00A4860C`.

**Meaning:**
- `+0x0C` is the "app is active" flag. It is written only by `WM_ACTIVATEAPP` (zero at start from the base-class `memset`).
- `+0x0D` is the suspend flag. It is the exact mirror of active: set on deactivate and cleared on activate.
- `+0x11` is force-render. It is set to 1 on `WM_PAINT`, on activate, and once before the loop (`0x42CABC`: `[0xA50099] = 1`). It is consumed in the frame render gate.
- `+0x10` is quit. It is set when `GetMessage` returns 0, and at shutdown.
- `+0x12` is "inside WM_DESTROY".
- `+0x0F` is "initialised OK".
- `+0x151` is "paused", written by `WM_CLOSE` and by game code.

**Frame gates (0x499960, exact):**
- **Render block** runs iff `+0x0C != 0 && +0x0D == 0 && (0x58ACB0() != 0 || +0x11 != 0)`.
  - `0x58ACB0` is always true, so `+0x11` is never actually needed.
  - Block contents: `0x4D48F0` render, `++renderFrames(+0x26)`, `+0x11 = 0`, `0x52F930` input, `0x4D8560` (zeroes `+0x44/+0x48/+0x4C`), then the frame-edge globals.
- **Update `0x4E5FC0`** runs iff `0x58AC80() != 0 && +0x0C != 0 && +0x0D == 0`.
- **Present `0x603AF0`** runs iff `+0x0C && !+0x0D && rendered-this-iteration`. The `Present` gate flag is covered in Q1.11.
- **dt and the speed factor are still computed every iteration even when inactive.** After the first `timeGetTime` the game clock keeps accumulating while minimised. `dt` is clamped to 1000 ms, so a long alt-tab does not produce a huge step. The first frame after reactivation has `dt <= 1000`, giving `k <= 5.0`.

**GO CHANGE** (`internal/engine/engine.go`, `StepFrame`):
- Replace `(e.Active && !e.Suspended) || e.ForceRenderOnce` with `e.Active && !e.Suspended`. `ForceRenderOnce` must not bypass inactive or suspended; it is consumed only inside that branch and is otherwise a no-op, because the frame-due condition is always true.
- Set `Suspended = !Active` on `ActivateApp` transitions (mirror pair). On deactivate: mute music and sfx to 0, pause voices, release input. On activate: restore volumes and re-acquire input.
- Clamp `dt` to 1000 ms. Do not accumulate sim ticks while inactive. The original clamps `dt` and `k <= 5` but still adds the clamped `dt` to the clocks even while inactive.
- Window close request: set `paused` and show the quit confirm, not an immediate exit. **Correction 2026-12-13 (i55 Q4):** no confirm popup; the original runs the quit-to-Windows fade and exits.

---------------------------------------------------------------------------
## Q1.6 sys+0x18 writers and the 500 fps limiter

**ANSWER: the flag is ALWAYS 1.** `0x603710` (system init, `__thiscall` with sys as `this`, called from `0x4D6C50` in WinMain step 4) executes `*(byte*)((int)this+0x18) = 1`. This is the only write to sys+0x18 in the sys-class code; every other `[reg+0x18]` byte store in the binary belongs to unrelated classes. Nothing in the options UI or CONFIG.DAT touches it. The "30 fps" limiter branch in `0x499960` is dead, and the shipped game uses the 500 fps configuration.

**CONFIDENCE:** confirmed for the write at `0x603726` and for readers. strong-inference that no other path clears it. The sys `memset`s at +4..0x13 and +0x20.. exclude +0x18.

**Readers:**
1. `0x499960` start: `if (sys+0x18 == 0) limiter(30,30,1,time) else limiter(500,500,0,time)`.
2. `0x5F6C00` (D3D device creation, `[0xA500A0]`): the presentation parameters' **SwapEffect = 1 (D3DSWAPEFFECT_DISCARD) if the flag is 0, else 2 (D3DSWAPEFFECT_FLIP)**. The full present-parameters block built in that function is:
   - BackBufferCount 1
   - MultiSample 0
   - Windowed = 0
   - EnableAutoDepthStencil = 1
   - PresentationInterval = `0x80000000` (D3DPRESENT_INTERVAL_IMMEDIATE) when fullscreen
   - Vertex-processing flags: `0x20` / `0x80` / `0x40` for 0 / 1 / 2

   So `sys+0x18` is "FLIP swap + 500 Hz limiter".

**Limiter math** (object holds `fpsA, fpsB`; constructed by `0x58A830(this, fpsA, fpsB, flag, time)`):
- `periodA = 1000 / fpsA` (integer divide): **33 ms** for 30 fps, **2 ms** for 500 fps.
- `periodB = 1000 / fpsB`.
- Fields: `[0] = flag` (1 for the 30 configuration, 0 for the 500 configuration), `[5] = set selector = 0`, `[6] = last time`.
- Wait timeout (`0x58AA90`): `0` if `[8] >= 1`, else `max(0, period - (now - last))`. `period = [5] ? periodB : periodA`.
- **Frame-end (`0x58AB10`) zeroes the lag accumulator `[7]` right after updating it.** `frameSkip[0xB]` is therefore always 0, so `0x58ACB0` (render due) and `0x58AC80` (logic due, `[5] == 0`) are **always true**. There is no frame skipping and no catch-up.
- Net effect:
  - Every wake-up of `MsgWaitForMultipleObjectsEx` that times out (about every 2 ms in the real configuration, with `timeGetTime` resolution since there is no `timeBeginPeriod`) runs input, render, update and present with the measured `dt`.
  - `k = dt/1000.0 * 30.0`, clamped to 5.0.
  - If `dt == 0` then `k = 1.0` exactly.
  - Scaled dt: `+0x36 = (int)(dt * sys.float[+0x44])` (`+0x44` init 1.0, `0x4D6C50`).
  - `+0x2E = dt` (clamped to 1000; fixed 33 ms during video capture, `DAT_00A3A30C`).
  - `+0x2A += dt` and `+0x32 += +0x36`.
- The game is a pure variable-timestep loop at roughly 500 Hz, not a 30 Hz limiter. Docs 01 section 6.1 ("30 fps") describes dead code.

**GO CHANGE:**
- `Config.HighFPSLimit`: document as "always true in the original, not user-reachable". The Go fixed 30 Hz plus decoupled render is a deliberate deviation. No change in behaviour is required unless we want a 1:1 mode.
- If a 1:1 mode is added: loop with period 2 ms (`1000/500`), no skipping, `k = clamp(dt*0.03, max 5)`, `dt == 0 -> k = 1`.
- Update doc 01 section 6.1 and S01 section 1 accordingly.

---------------------------------------------------------------------------
## Q1.11 Present gate flag 0xA526FB

**ANSWER:** `0xA526FB` is a field of the D3D wrapper object whose base is **0xA52420**. Its offset is **+0x2DB**, a dword meaning **"device created and initialised"**.
- **Set to 1** at the end of `FUN_005F6620` (D3D init: `0x5F6B60` Direct3DCreate8 + `0x5F6C00` CreateDevice succeeded; `0x5F6677`).
- **Cleared to 0** in the device release function `FUN_005F6770` (`0x5F6920`), at the end of the "inited" branch.
- No other writes. Lost-device and reset do **not** touch it: `0x5FF4A0` Reset does not clear it.
- **Readers:** `0x603AF0` Present (`if (flag) 0x5FF0E0`) and `0x603B20` screenshot (`output_bmp.sys` flow, `if (!flag) return`).
- Real Present is `0x5FF0E0`: only `if (*this > 2)` (state >= 3, set by CreateDevice) call `Present(NULL,NULL,NULL,NULL)` (vtbl +0x3C), then advance the back-buffer index `[0x4A]` modulo `0x5FF060()` (swap-chain length).

**CONFIDENCE:** confirmed-by-code.

**GO CHANGE:** none. The Present gate is simply "renderer initialised". The Go window and renderer already assume this.

---------------------------------------------------------------------------
## Q1.7 GlobalMemoryStatus

**ANSWER:** the result is discarded. In `FUN_00420EA0` (start-up, after the CONFIG.DAT check and before `0x4D6C50`), the `_MEMORYSTATUS local_24` structure is passed to `GlobalMemoryStatus(&local_24)` and **never read**. It is the only call site; the IAT entry is used once. There is no low/high texture-set decision based on RAM size. The low/high choice comes from CONFIG.DAT (default from CPU MHz, see Q1.5).

**CONFIDENCE:** confirmed-by-code.

**GO CHANGE:** none. Do not implement a RAM probe.

---------------------------------------------------------------------------
## Q1.5 Options -> "sys+0x9C/0x9D/0x9E" and config byte 0xA58055

**ANSWER:** these are **not in the sys object**. `+0x9C/0x9D/0x9E` are fields of the CONFIG struct whose base is **0xA57FB8** (the CONFIG.DAT image): `0xA58054` = shadows, `0xA58055` = water reflection, `0xA58056` = bump water (EMBM). The earlier "sys+0x9C" naming in docs is wrong; it is the same thing as the `0xA58054-56` bytes already documented in doc 06.

**CONFIDENCE:** confirmed-by-code.

### Defaults (`FUN_0045A010`, config init when there is no CONFIG.DAT)
`mhz = cpuClockHz / 1_000_000` (`DAT_00A485EC` is the 64-bit counter value from `0x45C8C0`, `__aulldiv` by 1e6).

| Field | Rule |
|---|---|
| `+0x9C` shadows | `mhz < 1001` -> 1; `mhz < 1501` -> 2; else 3 |
| `+0x9D` water reflection | `mhz < 1001` -> 0; else 1 |
| `+0x9E` bump water | 1 |
| `+0x9F` | `mhz < 701` -> 0; else 1 |
| `+0xA0` / `+0xA4` | `mhz < 701` -> 500 / 30; `mhz < 2000` -> `(((mhz-700)*11)/0x514+5)*100` / `(((mhz-700)*5)/0x514+3)*10`; else 1600 / 80 |

These values are then validated by `0x45B240` (below). Other defaults set in the same function include `+0xA8 = -0.2` (0xBE4CCCCD), `+0xAC = 1.1` (0x3F8CCCCD), and `+0xB0 = 1.0`.

### Validation (`FUN_0045B240`, run at start-up and after an options "apply")
1. If shadows is 2 or 3 and `DAT_00A5272B` (stencil bits) `< 4`, set shadows = 1.
2. If water reflection == 2:
   - If `DAT_00A52733 == 0 && DAT_00A5253C == 0`, set it to 1.
   - Otherwise create a test 64x64 render target and a 64x64 depth surface; if either fails, set it to 1.
3. If water reflection == 1 and `DAT_00A52633 == 0`, set it to 0.
4. If bump water != 0:
   - If `(DAT_00A52500 & 0x200000) == 0`, set it to 0.
   - Otherwise try a 256x256 V8U8 (fmt `0x3C`) texture; on failure, or if `DAT_00A52504 < 2` texture stages, set it to 0.
   - If water reflection == 2 and the adapter description contains "geforce3" (`0x5A1340` lowercased, `strstr`), set bump water = 0.

### Who writes them
- The only UI writer is the graphics options page (`0x74A700`). It writes **shadows (`0xA58054`)** from 4 radio buttons: `case 1..4 -> 0,1,2,3`, followed by `0x45B240`.
- **There is no UI for water reflection or bump water** (`0xA58055/56`). They come only from the defaults above or a hand-edited CONFIG.DAT, through the loader `0x45ADC0` and the copy `0x45A4D0`.
- Reflection level 2 is therefore only reachable via CONFIG.DAT.
- `0xA58055 == 2` triggers the 1024x1024 depth-stencil (`0x6032D0` at start-up, and again on device reset through `0x5FF4A0`).

**GO CHANGE:**
- In the Go graphics config: default shadows/reflection from a CPU-speed proxy do not apply. Use a fixed default. Take `shadows = 3`, `water reflection = 1`, `bump = 1` on modern hardware, which matches the `mhz >= 1501` row.
- Validation rules above are all driver-capability driven. In Go: shadows 0..3 settable in the options UI; water reflection and bump water are config-only (read from `CONFIG.DAT` import if present); reflection 2 gives the extra 1024x1024 depth buffer in the original but is only a GL FBO choice in Go. "geforce3" is irrelevant on modern GPUs, so ignore it.

---------------------------------------------------------------------------
## NEW discoveries that contradict or extend the docs

1. **The original frame limiter is always the 500 fps one** (doc 01 section 6.1 says 30). `sys+0x18` is set to 1 in `0x603710`, so the 30 fps branch is dead. Frame skip and catch-up are also dead: `0x58AB10` zeroes the lag accumulator. The loop is variable-timestep at about 2 ms.
2. `sys+0x18` = **D3DSWAPEFFECT_FLIP** selector (SwapEffect 2 vs DISCARD 1) with PresentationInterval IMMEDIATE in `0x5F6C00`.
3. `sys+0x151` ("paused") is set by **WM_CLOSE** (`0x4D7EF0` writes `0xA501D9 = 1` and does not call `DefWindowProc`). While it is set, `0x4D48F0` renders nothing and `0x4E5FC0` runs only the quit-confirm popups (`0x6E4D30` / `0x6E4C00(1)`, `0x6BA890`, `0x430340`). **Correction 2026-12-13 (i55 Q4):** there is no quit-confirm popup. With sys+0x151 set, 0x4E5FC0 stops the world, mission and UI blocks and runs only the quit fade (0x6E4C00(1) when 0x6E4D30 == 0, stepper 0x6E4A20).
4. `+0x0D` is a pure mirror of `+0x0C` (both come from `WM_ACTIVATEAPP`); `+0x11` is set on `WM_PAINT` as well.
5. Deactivation mutes music and sfx to 0, pauses voices, and unacquires input. Activation restores the volume from config bytes `0xA57FF2` / `0xA57FF4` and runs a D3D device `Reset` if `TestCooperativeLevel == D3DERR_DEVICENOTRESET`.
6. Mode 13 is entered by an **immediate** `FUN_00499540(0xD)` from `0x720CA0` (in-game menu), not by the deferred setter. Modes 2 and 11 are never requested. Mode 1 is a one-frame hop to mode 3.
7. `GlobalMemoryStatus` result is dead.
8. `sys+0x9C/9D/9E` are CONFIG fields at base `0xA57FB8` (not sys). Water reflection and bump water have no options UI; reflection == 2 needs a hand-edited CONFIG.DAT.
9. `dt == 0` gives `k = 1.0`. A scaled dt `+0x36 = (int)(dt * float[+0x44])` exists (time-scale multiplier, init 1.0).
10. `GetMessage` returning 0 sets quit (`+0x10 = 1`); `WM_DESTROY` calls vtbl[0], which on the `+0x12` path with `+0x0F` set runs `0x499540(0)`, `0x41C780(0)`, `0x470630`, `0x46F200`, `0x4D7890`, `0x603780`.
