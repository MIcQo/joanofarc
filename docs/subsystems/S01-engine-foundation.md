# S01 — Engine Foundation (deep dive, milestone M1)

> **Finished in Phase 6.** Phase 1/2 findings live in docs 01 and 02. This file collects the foundation facts and the decisions they force for the Go engine core (`internal/engine`, doc 07 §4).

## 1. Facts (pointers)
| Topic | Where |
|-------|-------|
| Process lifetime, startup order, V3D slot mechanism | doc 01 §5 |
| Main loop, frame limiter (30/500 fps), speed factor, Render→Input→Update→Present | doc 01 §6, doc 02 §3.3 |
| Game-mode state machine (deferred switch) | doc 01 §8.1, doc 02 §3.2 |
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
4. The simulation runs at a fixed 30 Hz, k = 1 per tick, with up to 5 catch-up ticks per frame and integer-ms clocks stepped 33/33/34 (doc 07 §4). Rendering is decoupled.
5. Two RNG streams with the original algorithm (§3): gameplay (`Sim`) and cosmetic.

## 6. Open questions & M1 implementation status
- **M1 implemented:** `internal/engine` (fixed 30 Hz accumulator with ≤ 5 catch-up ticks, 33/33/34 integer-ms clocks, deferred game-mode FSM, `*.SYS` devflags, TOML config, `log/slog`), `internal/engine/rng` (bit-exact Borland LCG + `Sim`/`Cosmetic` streams), `internal/rules` (parity defaults), `internal/resources/vfs` (case-insensitive, Windows-1252, read-only install + overlays + user dirs), `internal/format/{res,dbf,text}` (retiring spikes `res` and `dbf`), `internal/platform` (GLFW 3.3 + OpenGL 3.3 core under `cgo` build tag, headless window for non-CGO tests), `cmd/game`, `cmd/joa-tools validate|dump`, and `tests/arch` (doc 07 §3 import-rule check).
- **Carried forward (non-blocking for M1):** Q1.1 (modes 1, 2, 11, 13 preserved as `Mode` constants in `internal/engine/mode.go`), Q1.6 (500 fps flag noted as `Config.HighFPSLimit`), Q1.7 (`GlobalMemoryStatus`, low priority), Q1.9 (`Active`/`Suspended`/`ForceRenderOnce` flags wired in `Engine.StepFrame` pending runtime alt-tab check).
