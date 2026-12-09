# i5 - Verification of the Go default (original variable-timestep) main loop

Source: text dump via `dq.py f` of 0x499960 (main loop), 0x58A830/0x58AA90/0x58AB10/0x58AC80/0x58ACB0/0x58ACE0 (limiter),
0x591050, 0x4E5FC0 (world update), 0x4D48F0 (render), 0x5A1E20 (WndProc), 0x4D6C50, 0x42F930.
Go reviewed: internal/engine/{engine.go,clock.go,timesource.go}.
Overall: the Go loop matches the original in structure and clamp/rounding. Real differences are listed in the last section.

## Q1 Where is the loop and what does one iteration do, in order?
ANSWER: FUN_00499960(param_1) (the only message loop; reached from the app entry). Setup: limiter ctor 0x58A830(500,500,0,now)
(sys+0x18 is always 1, FACTS g2 Q1.6), renderFrames sys+0x26=0, `sys+0x32 = sys+0x2A = timeGetTime()`, `sys+0x2E = 0`, `prev = sys+0x2A`.
Per iteration:
 1. if sys+0x10 (quit) -> exit.
 2. `PeekMessageA`; if a message: GetMessage (0 -> quit), Translate/Dispatch, `continue` (all pending messages drained before any frame work).
 3. else `MsgWaitForMultipleObjectsEx(0,NULL,timeout=0x58AA90(now),0xFF,MWMO_ALERTABLE)`; only if it returns WAIT_TIMEOUT (0x102) a frame runs.
 4. frame: `now = timeGetTime()`; profiler (0x45C990/0x45CEF0, QPC, no game effect); `0x58AB10(now)` (limiter stamp); 0x421B60 (audio/stream housekeeping x3);
    0x490EB0; if sys+0x3C != sys+0x3A -> 0x499540(sys+0x3C) (deferred mode switch).
 5. RENDER block iff sys+0x0C(active) && !sys+0x0D(suspended) && (0x58ACB0()!=0 [always true] || sys+0x11 force): 0x4D48F0 render, ++sys+0x26, bVar1=1, sys+0x11=0, 0x421B60,
    0x52F930 (hotkeys/controller input), 0x4D8560 (zero mouse sums), copy keys DAT_A51800->A51802, copy last-event mouse deltas A516DC/E0/E4 -> A516E8/EC/F0 and zero them.
 6. dt: `sys+0x2E = now - prev` (UNSIGNED compare: `if (sys+0x2E > 1000) = 1000`); if DAT_00A3A30C (video capture) `= 0x21` (33);
    `k = sys+0x40 = (dt==0) ? 1.0 : min(5.0, dt/1000.0*30.0)`; `sys+0x36 = __ftol(dt * float(sys+0x44))`; `sys+0x2A += dt`; `sys+0x32 += sys+0x36`.
 7. UPDATE 0x4E5FC0 iff 0x58AC80()!=0 [always true] && active && !suspended; then ++sys+0x22.
 8. PRESENT 0x603AF0 iff active && !suspended && rendered (then, if capture flag, 0x4D7F80 writes a frame).
 9. 0x58ACE0 (counters), `prev = now`.
CONFIDENCE: C (decompile read in full; constants 0x9CF778=1000.0, 0x9CFC04=30.0, 0x9CF878=5.0 resolved by dq).
Go spec: StepFrame order (mode switch, render, poll+input, AdvanceFrame, update, present) already matches; see differences D1-D6.

## Q2 How is frame dt measured, units?
ANSWER: `timeGetTime()` (0x591050, WINMM, integer ms, wraps at 2^32). dt = difference of two consecutive stamps taken at the top of each frame (before render), so it contains
render+update+wait of the previous iteration. Stored as 32-bit integer ms in sys+0x2E (= DAT_00A500B6). There is NO timeBeginPeriod anywhere in the exe (strings/imports and code grep empty),
so the real timer granularity is the OS default (about 15.6 ms unless another process raised it): real dt is then quantised, not 2 ms. [S, cannot be observed statically]
CONFIDENCE: C (timeGetTime, int ms); S (no timeBeginPeriod).
Go spec: Run uses `now.Sub(start).Milliseconds()` differences (integer ms) - matches. Keep it.

## Q3 Min/max clamp, k, rounding
ANSWER: dt clamp [0,1000] (unsigned: a negative/wrapped difference becomes 1000, not 0); video capture flag forces 33. k = dt/1000*30 capped at 5.0, dt==0 -> 1.0 (k stored at sys+0x40; no reader of sys+0x40 / DAT_A500C0 found in the dump, so k appears unused [S]).
Scaled step sys+0x36 = (int)truncate(dt * sys.float[+0x44]); +0x44 init 1.0 (0x4D6C50), pause sets 0.0 (0x42F930), speeds 0/1/2 only.
CONFIDENCE: C.
Go spec: Clock.AdvanceFrame / SpeedFactor match (clamp 1000, `int64(float32(dt)*TimeScale)` truncation). Only the negative case differs (D7, harmless with a monotonic clock). Video-capture 33 ms not implemented (n/a).

## Q4 Sleep / fps cap
ANSWER: limiter(500,500,0): period = 1000/500 = 2 ms (integer). Wait timeout = 0x58AA90(now) = max(0, 2 - (now - lastStamp)) where lastStamp (limiter+0x18) is the `now` stored by 0x58AB10 of the previous frame
(lag counter +0x20 is 0 in this path). So the cap is "at most one frame per 2 ms measured stamp-to-stamp", i.e. the wait is the REMAINDER of 2 ms after the frame's work; a frame longer than 2 ms
waits 0 ms (only the message pump runs between). 0x58AB10 zeroes the accumulator (+0x1C) every frame so 0x58AC80 (logic due) and 0x58ACB0 (render due) are always true: no frame skipping, no catch-up.
CONFIDENCE: C.
Go spec: after StepFrame wait `max(0, 2ms - (Now()-stampOfThisFrame))`, not a fixed 2 ms (D2).

## Q5 SpeedFactor / slow motion / pause
ANSWER: slow-motion/pause is only sys+0x44 (float, 0/1/2). Pause (all pausing interfaces, FACTS g8 Q4.8) = SetSpeed(0.0) 0x42F930: sys+0x36 becomes 0, so the game clock sys+0x32 (DAT_A500BA) freezes while real clock sys+0x2A (DAT_A500B6 dt) keeps advancing;
0x4E5FC0 additionally skips the world update block when sys+0x44==0.0 or sys+0x151!=0 or DAT_A500C2==5 or !(9 < *obj). Interface per-frame code (menus, mode 3/9 UI) still runs while paused (block after the world block gated only on +0x151).
WM_CLOSE sets sys+0x151=1 (quit-confirm) which does NOT stop the clocks (only gates per-frame world/UI blocks and 0x4D48F0's first block).
CONFIDENCE: C (code), S (which callers set speed 0, FACTS g8).
Go spec: Clock.TimeScale must be driven by the speed setter (0 on pause, restore saved speed on close); do not use Clock.Paused for WM_CLOSE (D5).

## Q6 Alt-tab / WM_ACTIVATEAPP
ANSWER: WndProc 0x5A1E20 case 0x1C: sys+0x0C = (byte)wParam; 0 -> vtbl+0x10 (0x603EB0: sys+0x0D=1, music/sfx volume 0, pause voices, unacquire input), else vtbl+0x14 (0x603F20: sys+0x0D=0, D3D reset if lost, reacquire input, restore volumes) and sys+0x11=1 (force render).
WM_PAINT(0xF) also sets +0x11. While inactive the loop keeps running at the same cadence: timeGetTime stamps, dt (clamped 1000) and BOTH clocks keep advancing; only render, input step (0x52F930), update and present are skipped.
After re-activation the next dt is a normal small dt (not a catch-up): there is no time-freeze while inactive, so timers/deadlines expire in the background.
CONFIDENCE: C.
Go spec: ActivateApp/StepFrame already do this (AdvanceFrame while inactive, update gated). Verify OnDeactivate/OnActivate also mute audio and drop input state (not checked here).

## Q7 Integer vs float dt; fixed sub-steps
ANSWER: logic receives integer ms in globals: DAT_00A500B6 (real dt) and DAT_00A500BE (scaled dt), clock DAT_00A500BA (scaled game ms) / sys+0x2A (real ms). Consumers divide as needed (`(float)DAT_00A500B6/1000.0` to 0x68A170 effects, zoom dt*0.6, yaw follow etc., per REAL ms; physics uses DAT_A500BA - body.lastTime).
Sub-steps: only the rigid-body physics 0x6AD660 (FACTS g3 Q2.11a: projectile dt_ms split into cap substeps or 1 ms steps; characters use dt_ms). No fixed 30 Hz tick exists; nothing else runs on a fixed sub-step.
CONFIDENCE: C (loop), C (physics via FACTS).
Go spec: Update(dtMS) passes the REAL dt only; also expose scaled dt (Clock.ScaledDeltaMS) and game clock to subsystems that use DAT_A500BE / A500BA.

## Q8 Order inside the update 0x4E5FC0 (for reference)
ANSWER: (a) if DAT_A59298==0 && 9<*obj: DAT_A596D0 += dt, DAT_A59181 += dt (real, not scaled); (b) if speed!=0 && !+0x151: [if 9<*obj && DAT_A500C2!=5: 0x476BB0, 4B0780, 4AFB20, 51E280, 487960, 547030, 431F20, 464740, 4913C0, 4EF090, 4C55D0, 46D4A0, 4E4BB0, 471620 (script VM), 63C650];
mode 9: mission block (6FD8B0 ... 68A170(dt/1000.0, ctx, 1/2), 68A010, ...), then mode 9: 5634E0 then 6AD660 (physics) ; modes 0xD/0xE/0xF specials; (c) mode 9 && !+0x151: 6BFE00,6ECE80,6F2340,6E3A90,751750,6E5280,6F43E0,73DB40,721270,6E13C0,6BB750 ; mode 3: 70ACB0,751750,73DB40,6E5280;
(d) always: 6E4A20, 6D1980; if !+0x151: 470F80, 4E6FE0. Go's per-mode handlers cannot be compared function-by-function here.
CONFIDENCE: C for the sequence as listed (decompile), S for roles.

## Differences Go vs original (action list)
D1 First frame: original sets clocks to the ABSOLUTE `timeGetTime()` (sys+0x2A = sys+0x32 = now, never 0) and waits about 2 ms before frame 1 (dt of frame 1 about the wait, not 0).
   Go: clocks start at 0 and StepFrame runs immediately with dt=0 (lastMS == nowMS). Risk: game code that treats clock stamp 0 as "unset" (e.g. 0x437ED0 `ctl+0xA8==0`) behaves differently in the first seconds. Fix: seed RealTimeMS/GameTimeMS with a nonzero base (e.g. 0 + large epoch like boot time or at least > 1000), and sleep the limiter timeout before the first frame.
D2 Frame wait: Go sleeps a fixed 2 ms after each frame (period = work + 2 ms); original waits `max(0, 2 - (now - stamp))` (period = max(2 ms, work)). Fix per Q4.
D3 Message pump: original drains all window messages before every frame; Go renders BEFORE PollEvents each frame (input seen one frame later). Minor; call PollEvents at the loop top (before dt sample) to match.
D4 Pause: Go has no speed-0 pause (TimeScale never changed; only caller sets Clock.Paused on WM_CLOSE equivalent which freezes GameTimeMS). Original: pause = sys+0x44 = 0 (game clock frozen, real clock keeps running, world update skipped, UI per-frame still runs); WM_CLOSE (+0x151) does not freeze clocks. Fix: SetSpeed(f) setter, saved speed (DAT_A500D0/A500D2), drop Clock.Paused for close-request.
D5 Scaled dt: Go's Update gets only the real dt; original has both (A500B6 real, A500BE scaled) plus A500BA game clock. Pass ScaledDeltaMS as well.
D6 k/SpeedFactor: Go computes it but nothing uses it; original computes sys+0x40 but no reader found. Keep unused.
D7 Negative/wrapped dt: original unsigned compare gives 1000; Go gives 0. Irrelevant with monotonic time.
D8 Capture flag DAT_00A3A30C (dt=33) absent: acceptable (debug feature).
D9 Timer granularity: original uses default Windows timer resolution (no timeBeginPeriod) so real dt is quantised and the 500 fps cap is nominal; Go with 1 ms clock gives smoother dt. Not a logic error; a runtime capture of dt histogram would settle [S].
D10 MaxTicks/e.Clock.Tick use in Go (test hook) counts frames; original has sys+0x22 (logic frames) and +0x26 (render frames) - equal to Go's LogicFrames/RenderFrames. No change.

## Go follow-up

The pre-fix comparison above records the findings at the time of review. `Engine.Run` now seeds wall-clock runs, waits before their first frame, waits only the remainder of the limiter period, and pumps events before frame work. `SetPaused` freezes the scaled clock, while gameplay handlers are responsible for honoring the pause. `FrameUpdater` can read real and scaled delta. `-fixed-tick 30` and `-synthetic-clock` are available for deterministic stepping. Wall-clock runs use the host's monotonic time.
