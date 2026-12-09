# S02 — Window and Rendering (deep dive, milestone M2)

> Phase 5. Primary document: `06-rendering-pipeline.md`. This file keeps the evidence index and the Go component plan. Confidence: [C]/[S]/[H]/[?].

## 1. Modules [C] (source paths from the binary)
| Module | Range | Role |
|--------|-------|------|
| `en3d\sysen.cpp` and neighbours | `0x5F6B60`–`0x603670` | D3D creation (`0x5F6B60`), device creation and caps (`0x5F6C00`), render-state cache (`0x5F7CA0`, `0x5F8110`, `0x5F8250`), device reset (`0x5FF4A0`), Present (`0x5FF0E0`), extra depth/RT surfaces (`0x6032D0`, `0x603400`) |
| `en3d\plane.cpp`, `plane_sh.cpp` | `0x5CBBF0`–`0x5E3040` | mesh batches (material, stages, dynamic/static buffers, hardware skin submit), render-to-texture (`0x5D8650`) |
| `en3d\pshader.cpp` | `0x5E5960` | pixel shaders (`SHADER\*.pso`) |
| `en3d\reorder.cpp` | `0x5E61C0` | RenderOrder: key-sorted late queue |
| `en3d\scene_s.cpp` | `0x5EF900` | scene, sectors, sort and render passes |
| `en3d\actor*.cpp`, `animdef`, `bonetree`, `skin`, `morph` | `0x5AAF10`–`0x5CA5D0`, `0x5F46A0` | actors, animation, bones, skinning, morph targets (S05) |
| `en3d\texdir.cpp`, `texturea.cpp` | `0x604150`, `0x609260` | texture directories (§2), texture objects |
| `en3d\vgabuf.cpp`, `vgalock.cpp` | `0x6123F0`, `0x613210` | surfaces and locking; view entry with weather flash (`0x614760` → `0x617370`) |
| `en2d\*` | `0x620AB0`–`0x630F50` | 2D: bitmaps, fonts, images, popups, text boxes (S11) |
| `uti3d\lflare.cpp` | `0x6626A0` | lens flare |
| `lightsys.cpp` | `0x4A5970` | light stages |
| static D3DX | `0x7648BA` (`D3DXCreateTexture`) … | texture creation and loading |

## 2. Device creation details [C] (`0x5F6C00`)
1. Vertex-processing preference: hardware (2). Marker file `MIXEDVP.SYS` → mixed (1). `SOFTVP.SYS` → software (0). It drops to software if `D3DDEVCAPS_HWTRANSFORMANDLIGHT` is missing.
2. Mode enumeration over all adapters and modes: keep **1024×768** modes with a usable format. Prefer the configured adapter, the configured refresh rate (`0xA58046`) and **32-bit** formats (`0x5FFE60` ranks D3D formats: X8R8G8B8/A8R8G8B8 = 4 bytes, R5G6B5 class = 2, …).
3. Present parameters: back buffer = the mode size and format, count 1, no multisample, swap effect = **FLIP always** (`0xA500A0` = `sys+0x18` is always 1; DISCARD only if 0, never) [C], the main window, **Windowed = FALSE**, auto depth-stencil with a format from `0x5FFC90`, the mode's refresh rate, **interval IMMEDIATE**.
4. Window: style/extended style set for a popup fullscreen window (`SetWindowLong` + `AdjustWindowRectEx` + topmost `SetWindowPos`).
5. `CreateDevice` behavior flags: SOFTWARE (0x20) / MIXED (0x80) / HARDWARE (0x40) vertex processing.
6. After creation: query caps. **Hardware vertex shaders** are enabled when the VS version is non-zero under HW/mixed processing. A second flag also requires caps bits `0x800000`, `0x400` and a version ≥ 3 [?]. **Hardware skinning** is enabled when VS ≥ 1.x support exists, unless `SOFTBONE.SYS` is present. Three capability bytes come from `0x602610`, `0x602540`, `0x602660` [?]. The back buffer and depth surface are fetched, and the depth format's stencil bits recorded (1 / 8 / 4).
7. It then probes texture-format support in a loop over 6 candidate formats (`0x5F6C00` tail) [S].

## 3. Marker files (behaviour switches by file presence) [C]
`MIXEDVP.SYS`, `SOFTVP.SYS`, `SOFTBONE.SYS` (rendering), alongside the Phase 1 ones (`fastflip.sys`, …). The Go port can map them to config flags for parity testing; they are not needed for normal play.

## 4. Go implementation (M2 — implemented)
- Package boundaries follow doc 07 §3 (`internal/platform` holds the sole CGO GLFW/OpenGL 3.3 `RenderDevice`; `internal/rendering` is 100% CGO-free and imports only `internal/platform`, `internal/resources`, and `internal/rules`).
- `internal/platform`: GLFW/GL 3.3 `RenderDevice` (`render_device.go`, `render_gl_cgo.go`, `render_null.go`), `Hidden` window support for headless GPU captures.
- `internal/format/light`, `internal/format/level`, `internal/format/mesh`: `.day`/`.lgt`/`.sca`/`.pso`/`.nvo`, `.gri`/`.pln`/`.por`/`.stg`/`.cm`, and `.SMO` codecs (retiring `tools/spikes/render`).
- `internal/rendering`: `StateCache` (`state.go`), Z-up `Camera`/`Pose`/`Frustum` (`camera.go`), GLSL 330 core permutations from the NVLink vocabulary (`shaders.go`), `LightController` (`EvaluateSnap` at load, linear `Duration` blend at runtime; `Rules.SmoothLightStages` retained but no longer gates the original's blend) (`lighting.go`), `.gri` terrain + dynamic grass (`terrain.go`), `Scene` with sectors, `.por` anti-portal culling, doc 06 §3 pass order, Water levels 0/1/2 + EMBM, z-pass stencil shadows, and 512×256 save preview BMP (`scene.go`), 1024×768 virtual canvas `Batch2D` (`batch2d.go`), and self-contained static stage loader + PNG/BMP capture (`static_scene.go`).
- Capture & live preview CLI: `cmd/joa-tools render-pose --stage … --pose … --out …` and `cmd/game -stage S1L1 [-pose …] [-capture out.png]`.

## 5. Open questions
~~Q1.10~~ (save preview), ~~Q5.1~~ (snap at load, linear blend at runtime), ~~Q5.2~~ (water options), ~~Q5.3~~ (z-pass), ~~Q5.5~~ (link lists), ~~Q5.6~~ (bone palette); ~~Q1.11~~ (Present gate `0xA526FB` = wrapper init flag, base `0xA52420` +0x2DB), ~~Q5.4~~ (state tables in doc 06 §6a), ~~Q5.7/Q5.8~~ (per-pass states, doc 06 §6b); open: Q2.13 (FOV and up-axis, RT5.4), Q4.8.

## 6. Ghidra findings (g2/g7) [C]
- **Present** `0x603AF0` runs iff `+0x0C && !+0x0D` and the frame rendered, and calls `0x5FF0E0` only if the wrapper init flag (`0xA526FB`) is set; `0x5FF0E0` calls `Present(NULL x4)` only when device state `> 2`, then advances back-buffer index `[0x4A]` modulo the swap-chain length. Present parameters (`0x5F6C00`): BackBufferCount 1, MultiSample 0, Windowed 0, auto depth-stencil, interval IMMEDIATE, SwapEffect FLIP; vertex processing flags `0x20/0x80/0x40` for SW/mixed/HW. Lost-device: activate calls Reset (`0x5FF4A0`) on `D3DERR_DEVICENOTRESET`.
- **Render state:** pending/applied state words with a dirty flag; material fields `+0x38` RS, `+0x34` combine, `+0x3C` filter, `+0x20` flags (appliers `0x5F82E0`, `0x5FA360`, `0x5FEC90`, `0x602750`; master `0x6014D0`). Full RS/combine/filter tables, alpha test (`>=` 0x80, or 4 with flag `0x100`), ZBIAS bits, terrain (combine `0x12/0x13`, RS 0), water, shadow states: doc 06 §6a and §7. Config options `0xA58054-56` live in the CONFIG struct (base `0xA57FB8`), not in sys.
- **`texteff.res`** is the **texture**-effect table (records of 0xD51 bytes; combine `0x01000000|id`), not text effects. **`#S`/`#V`** are dynamic/static **shadow volumes**, not LOD or RTS variants; `#2..#5` morph meshes; `_P` portraits; `!x_H/_M` minimap markers.
- **Per-pass states (wave 2, h7) [C]:** sky, clouds, sun/moon, flares, particles, trails, markers, glows, health bars, UI, text and cursor are all ordinary planes whose creators write the material words; there is no separate particle/UI pipeline. **Pass key** `material+0x40` (1 opaque, 2 transparent; equality test `0x600B30`). Particle blends use RS `0x1000N` with the pairs **5/2** (191 pscript files), **5/6** (53), **5/7** (22), Z write off. Frame: `Clear(z 1.0, stencil 0)` to the **fog colour** (colour buffer cleared only on vertex-shader HW), the per-light shadow pass clears stencil to 1; mission projection near 4.0, far = min(view distance option, fogEnd + 200); vertex linear fog with start/end formulas and night/weather ×0.7/×0.8 factors (doc 06 §6b). **ZBIAS** is RS 47, only value 1 is used, mapped to `glPolygonOffset(-1,-1)` [scale H]; **RS 0xF is unused** [S]. Light stages: `0x4A5630` snaps at mission load, `0x4A7F70` blends linearly over `Duration` each frame (supersedes the "hard switch" reading for the runtime path). Full tables: doc 06 §6b, `docs/ghidra/h7-render-passes.md`.
- **Go status:** `internal/rendering/material.go` implements the material model, RS/alpha/cull/ZBIAS/filter decoding and material builders; deviations: ZBIAS via polygon offset (`StateCache.SetZBias`, `platform.RenderDevice.SetPolygonOffset`), RS `0xF` omitted as dead, combine tables (dot3/EMBM/texture-effect) not yet wired to shaders, 30 Hz default sim. Per-pass builders and tables (`passes.go`: particle/sky/cloud/sun/flare/trail/marker/glow/health-bar/UI/text/cursor materials, pass-key `Layer`, fog distance machine, clear constants, polygon offset) are covered in doc 06 §6a/§6b and `material_test.go`.
