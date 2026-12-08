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
3. Present parameters: back buffer = the mode size and format, count 1, no multisample, swap effect DISCARD or FLIP (`0xA500A0`), the main window, **Windowed = FALSE**, auto depth-stencil with a format from `0x5FFC90`, the mode's refresh rate, **interval IMMEDIATE**.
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
- `internal/rendering`: `StateCache` (`state.go`), Z-up `Camera`/`Pose`/`Frustum` (`camera.go`), GLSL 330 core permutations from the NVLink vocabulary (`shaders.go`), `LightController` with hard-switch parity and opt-in `Rules.SmoothLightStages` (`lighting.go`), `.gri` terrain + dynamic grass (`terrain.go`), `Scene` with sectors, `.por` anti-portal culling, doc 06 §3 pass order, Water levels 0/1/2 + EMBM, z-pass stencil shadows, and 512×256 save preview BMP (`scene.go`), 1024×768 virtual canvas `Batch2D` (`batch2d.go`), and self-contained static stage loader + PNG/BMP capture (`static_scene.go`).
- Capture & live preview CLI: `cmd/joa-tools render-pose --stage … --pose … --out …` and `cmd/game -stage S1L1 [-pose …] [-capture out.png]`.

## 5. Open questions
~~Q1.10~~ (save preview), ~~Q5.1~~ (hard switch), ~~Q5.2~~ (water options), ~~Q5.3~~ (z-pass), ~~Q5.5~~ (link lists), ~~Q5.6~~ (bone palette); open: Q1.11, Q5.4, Q2.13 (FOV and up-axis, RT5.4), Q4.8.
