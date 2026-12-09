# S01 — Engine Foundation (deep dive, milestone M1)

> **Finished in Phase 6.** Phase 1/2 findings live in docs 01 and 02. This file collects the foundation facts and the decisions they force for the Go engine core (`internal/engine`, doc 07 §4).

## 1. Facts (pointers)
| Topic | Where |
|-------|-------|
| Process lifetime, startup order, V3D slot mechanism | doc 01 §5 |
| Main loop, frame limiter (always the 500 fps / 2 ms config; the 30 fps branch is dead), speed factor, Render→Input→Update→Present | doc 01 §6, doc 02 §3.3 |
| Game-mode state machine (deferred switch plus immediate switches; modes 2 and 11 dead) | doc 01 §8.1, doc 02 §3.2 |
| Memory manager (`Mem`, poisoning), `DynArray`/`DynArrayB` | doc 01 §8.3, §9; §2 below |
| File class: record mode, primitives, raw vs record files | S12 §2 |
| In-memory reader (`FileMem`) used by mesh loaders | S04 §2 |
| Async streaming (2 threads) | doc 01 §9, S04 §7 |
| Coordinate/projection conventions, scale | doc 06 §2a, S07 §4.1 |

## 2. Recno arrays (`ilib\dynarrb.cpp`, `0x585710`–`0x585BB0`) [C]
- **Add** (`0x5857A0`): if the free list is non-empty, **pop the most recently freed recno (LIFO)**; otherwise append (`size + 1`). Grow storage when needed. Copy the element in, or zero its first byte when adding an empty element.
- **Delete** (`0x5858C0`): **push** the recno onto the free list (grown in blocks), and **zero the element bytes**.
- **Serialisation** (`0x585B40`): `put_long(nFree)` + `rec(nFree × 8)`. Each entry is `{i32 recno, u32 poison}`, where the second dword is never written and keeps the memory manager's fill **`0xEEEEEEEE`** (seen in the samples). **Q3.13 resolved.**
- **Go:** `SlotArray[T]` with the same LIFO behaviour and an explicit `0xEEEEEEEE` filler, so saves stay byte-exact after any create/destroy sequence.

## 3. Random numbers [C]
- **Step** (`0x590540`, instructions verified): `seed = IMUL32(seed, 0x15A4E35) + 1`, i.e. **uint32 wrap** (22,695,477, the Borland multiplier).
- **Range** (`random(n)`): `r = (seed SAR 16) AND 0x7FFF` (0…32767; the arithmetic shift is masked, so it equals a logical shift); `result = uint32(IMUL32(n, r)) SHR 15`, a **32-bit truncated product, then a logical shift**.
  - For `n ≥ 65,536` the product wraps modulo 2³². Go must compute `uint32(int32(n) * int32(r)) >> 15` (or the uint32 equivalent), never in 64 bits.
  - `0x5905A0` returns the raw 15-bit `r` after a step. `0x590660` = that value × a float constant (uniform float).
- **Instances:** start-up (`0x420EA0`) seeds **two** objects with `time(0)` through `0x5904E0` → `0x590510`: **`0xA45FA8`** (the gameplay generator; combat code such as `0x509950` loads it into ECX before `random`) and **`0xA50490`** (a second instance whose users were not visible in the decompile [?]). Whether either seed is saved is [?]. It is not in the 13 decoded `.SAV` sections.
- **Go:** `rng.LCG` with these exact semantics, plus two streams (doc 07 §4): **`Sim`** for all simulation rolls, advanced only inside ticks, and **`Cosmetic`** for render-rate or settings-dependent rolls, so frame rate and options never perturb gameplay.

## 4. Marker files (behaviour switches by presence) [C]
`MIXEDVP.SYS`, `SOFTVP.SYS`, `SOFTBONE.SYS` (S02), `no_save_preview_pict.sys` (S12), `free_world_video_memory.sys`, `super_cheat_mode.sys`, `output_bmp.sys`, `fastflip.sys` (Q1.3). **Go:** read them as config flags in a `devflags` struct; never required for play.

## 5. Constraints for the Go core
1. `DynArrayB` semantics are part of the save format (§2).
2. Packed struct images are written to saves. Every persisted struct needs an explicit byte layout (codec tables), never `unsafe` casts.
3. `CONFIG.DAT` must be exactly 2,821 bytes (S12 §4).
4. The default Go loop (original variable-timestep, verified by [i5](../ghidra/i5-loop-verify.md)) advances once per variable-duration frame; the limiter waits only the remainder of the 2 ms period after the frame's work, and window events are pumped before frame work. Select `-fixed-tick 30` for the accumulator and its 33/33/34 ms clock cadence (doc 07 §4).
5. Two RNG streams with the original algorithm (§3): gameplay (`Sim`) and cosmetic.

## 6. Open questions & M1 implementation status
- **M1 implemented:** `internal/engine` (variable-step loop, optional fixed 30 Hz accumulator with ≤ 5 catch-up ticks, integer-ms clocks, deferred game-mode FSM, `*.SYS` devflags, TOML config, `log/slog`), `internal/engine/rng` (bit-exact Borland LCG + `Sim`/`Cosmetic` streams), `internal/rules` (parity defaults), `internal/resources/vfs` (case-insensitive, Windows-1252, read-only install + overlays + user dirs), `internal/format/{res,dbf,text}` (retiring spikes `res` and `dbf`), `internal/platform` (GLFW 3.3 + OpenGL 3.3 core under `cgo` build tag, headless window for non-CGO tests), `cmd/game`, `cmd/joa-tools validate|dump`, and `tests/arch` (doc 07 §3 import-rule check).
- **Carried forward (non-blocking for M1):** Q1.1, Q1.6, Q1.7, Q1.9 (all resolved by Ghidra, see §7).

## 7. Ghidra findings (g2-engine) [C]
- **Frame limiter (Q1.6):** `sys+0x18` is written once, always to 1, in `0x603710`, so the loop always uses the **500 fps** limiter (period `1000/500` = 2 ms) and D3DSWAPEFFECT_FLIP. The 30 fps branch is dead. Frame end (`0x58AB10`) zeroes the lag accumulator, so render-due and logic-due are always true: no skipping, no catch-up. `k = dt/1000*30` clamped to 5.0, `dt == 0` gives `k = 1.0`, `dt` clamped to 1000 ms (33 ms during capture); scaled `dt` `+0x36 = (int)(dt * float[+0x44])` (time scale, init 1.0).
- **Modes (Q1.1):** setter `0x4D7E70` writes `+0x3C`; the loop applies it before render via `0x499540` (exit old, `prev = cur`, `cur = new`, enter new; direct calls re-run exit/enter even if new == old). Roles: 1 one-frame return-to-menu hop (input requests 3), 2 dead debug sample scene (`sampleW`), 11 dead skip-to-mission stub, 13 next-mission transition stub entered only by an immediate `0x499540(0xD)` (requests 12 for mission+1), 4-8/10 unused, 9 has no enter/exit. Full table in doc 01 §8.1.
- **Active/suspend (Q1.9):** `+0x0C` active (only `WM_ACTIVATEAPP`), `+0x0D` its exact mirror (suspend), `+0x11` force-render (WM_PAINT, activate, pre-loop; never really needed), `+0x10` quit, `+0x12` in WM_DESTROY, `+0x0F` init OK, `+0x151` paused (set by `WM_CLOSE`, which shows a quit confirm instead of closing). Render/update/present run only while `+0x0C && !+0x0D`. Deactivate mutes music/sfx to 0, pauses voices, unacquires input; activate restores volumes (config `0xA57FF2`/`0xA57FF4`), D3D Reset if `DEVICENOTRESET`, re-acquires input. `dt`/`k` keep being computed while inactive.
- **Present gate (Q1.11):** `0xA526FB` = D3D wrapper (base `0xA52420`) `+0x2DB`, "device created and initialised": set at end of `0x5F6620`, cleared only in `0x5F6770`; Reset does not touch it. Go: nothing needed.
- **`GlobalMemoryStatus` (Q1.7):** called once in `0x420EA0`, result never read. Do not implement a RAM probe.
- **Config bytes (Q1.5):** "`sys+0x9C/9D/9E`" are CONFIG-struct fields at base `0xA57FB8` (shadows `0xA58054`, water reflection `0xA58055`, bump water `0xA58056`), not sys fields. Only shadows has a UI (`0x74A700`); reflection 2 needs a hand-edited CONFIG.DAT. Defaults by CPU MHz and validation: doc 06 §2.

**Go status (`internal/engine`):** `Engine.Run` pumps events before the default variable-step frame and waits for the remaining part of its 2 ms limiter period. Clocks start at a wall-time-derived millisecond value and advance while the window is inactive. `FrameUpdater` can read real and scaled delta through `FrameInfo` (`RealDTMS` sys+0x2E clamped to 0..1000, `ScaledDTMS` sys+0x36, `RealTimeMS`, `GameTimeMS`, `SpeedFactorK`, which nothing reads, like the original). `SetPaused` sets scale to zero (game clock frozen, real clock running) and restores the previous speed on resume. The first frame waits the limiter period before running, so frame 1 does not see dt 0 or a zero clock stamp (i5 D1). World handlers must check `Paused()`. The fixed mode uses the 30 Hz accumulator, and `-synthetic-clock` supplies virtual time in either mode. See [i5](../ghidra/i5-loop-verify.md) for the loop audit.
