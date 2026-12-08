# 01 — Executable Overview (Phase 1)

> Status: **Phase 1, revised after reviews 1–2** (V3D slot mechanism, sys-struct packing, Present/latency, threading, GDI text, confidence sync). Plan and phase mapping: `00-plan.md`. Deep dive: `subsystems/S01-engine-foundation.md` (planned).
> Analysis date: 2026-12-08. Target: Steam release of *Wars & Warriors: Joan of Arc* (Enlight Software / Ubisoft, 2004).
> Scope: static analysis only. Nothing in the game folder was modified. No decompiled code is reproduced here;
> addresses are given only so findings can be re-verified.

## Confidence legend

| Tag | Meaning |
|-----|---------|
| **[C]** Confirmed | Directly observed in the PE headers, import tables, strings, or disassembly/decompilation. |
| **[S]** Strong inference | Several independent observations agree; small residual doubt about naming or exact semantics. |
| **[H]** Hypothesis | Plausible, with partial evidence; must be validated (usually by observing the running game). |
| **[?]** Unknown | Not yet investigated, or evidence is insufficient. |

---

## 1. Shipped binaries

| File | Role | Format | Built | Notes |
|------|------|--------|-------|-------|
| `joan.exe` (6,680,784 B) | **Game executable** | PE32, i386, GUI subsystem | 2004-01-19 (link timestamp) | Main analysis target. SHA-256 `ad1dd30f…d31c7c`. |
| `JoanofArc.exe` (271,800 B) | **Launcher** | PE32, i386, GUI | 2004-01-02 | Imports file APIs, `CopyFileA`, `WinExec`, `MessageBoxA`, `timeGetTime`. Contains the same V3D module names as `joan.exe` plus `JOAN.EXE` (§5.1). **[C]** imports / **[S]** behavior |
| `v3d_87.dll` / `v3d_sse.dll` | Vector/matrix math + CPU-skinning library (the "V3D" library) | PE32 DLL | 2002-08-20 | Byte-identical **[C]**. `joan.exe` statically imports `V3D_87.DLL`, which is the *active slot*. The game copies the best CPU-specific variant over that slot, so identical files mean the SSE build was installed into the slot (§5.2). |
| `OpenAL32.dll`, `ALut.dll` | OpenAL 1.0-era runtime | PE32 DLL | 2002–2003 | 3D positional audio. |
| `eax.dll`, `EaxAc3.dll` | Creative EAX extensions | PE32 DLL | 2001 | Environmental audio; loaded by OpenAL/game. |
| `d3d8.dll` | **Third-party compatibility patch ("joan_patch"), not original** | PE32 DLL, MSVC 14.36 | 2026-11-22 | A Direct3D 8 proxy that patches resolution, UI scaling and cursor handling at runtime (see `joan_patch.ini`, `joan_patch.log`). **Exclude from original-behavior analysis.** **[C]** |
| `util/wmfdist.exe` | Windows Media Format redistributable installer | — | — | Needed for WMA music and WMV movies. |

### 1.1 Notable non-code markers
- `fastflip.sys` (0 bytes) exists in the install folder, but **no shipped binary references the string** **[C]**. Purpose unknown **[?]**.
- `CONFIG.DAT` (binary settings) and `SAVE/Player.dat` (profile) are created and used by the game.

---

## 2. `joan.exe`: format and architecture **[C]**

| Property | Value |
|----------|-------|
| Format | PE32 (Portable Executable, 32-bit) |
| Machine | `0x14C`, Intel 386 (x86, 32-bit) |
| Subsystem | Windows GUI (2) |
| Image base | `0x00400000` (no ASLR; `DllCharacteristics = 0`) |
| Entry point | RVA `0x3B71E6` → VA `0x007B71E6` (MSVC CRT `WinMainCRTStartup`) |
| Min OS | 4.0 (Windows 95/NT4 era) |
| Stack / heap reserve | 1 MiB / 1 MiB |
| Debug directory | CodeView **NB10** record pointing to `D:\ww\Joan_Release\joan.pdb` (PDB **not** shipped) |
| Signature | Authenticode signature in the overlay (modern certificate chain, added by the re-release) |
| Packing / DRM | No packer and no unusual sections. Normal VC6 section layout. The code section is readable. **[C]** |

### 2.1 Sections

| Section | VA | Virtual size | Raw size | Purpose |
|---------|----|--------------|----------|---------|
| `.text` | `0x401000` | 5.80 MiB | 5.80 MiB | Code |
| `.rdata` | `0x9CF000` | 147 KiB | 148 KiB | Constants, strings, float literals, vtables |
| `.data` | `0x9F4000` | 484 KiB | 256 KiB | Globals (≈228 KiB is zero-initialized BSS) |
| `.idata` | `0xA6D000` | 9.5 KiB | 12 KiB | Import tables |
| `.rsrc` | `0xA70000` | 5 KiB | 8 KiB | One icon, one dialog (ID 101), one icon group |
| `.reloc` | `0xA72000` | 141 KiB | 144 KiB | Base relocations |

File offsets equal `VA − 0x400000` for `.text`, `.rdata` and `.data`, which makes static constant reads easy.

---

## 3. Compiler and runtime

| Finding | Evidence | Confidence |
|---------|----------|------------|
| **Microsoft Visual C++ 6.0** (linker 6.00, C/C++ compiler build 8168 = VC6 SP5/SP6), C++ | Optional header linker version 6.0; Rich-header entries for cl/c2 build 8168 (≈580 objects) and MASM 6.15 (build 8803–9044) | **[C]** |
| Statically linked MSVC C runtime (single-threaded-safe variant with TLS) | CRT code from `0x7B1000` upward; `HeapCreate`/`TlsAlloc` imports; `_beginthread`-style wrapper used by game code | **[C]** |
| **Incremental linking left on in the release build** | 6,308 `jmp` thunks (an incremental-link table, ILT) at the start of `.text`. Almost every call goes through one. | **[C]** |
| **No C++ RTTI** (`/GR-`), so class names are not recoverable | Ghidra RTTI analysis recovered only `type_info`. | **[C]** |
| SEH frames and C++ exceptions are used (`ExceptionList` prologues, `Unwind@` funclets) | Prologues in most large functions | **[C]** |
| x87 FPU math in game code. SIMD (SSE / 3DNow!) only through V3D module variants | Variant names in `joan.exe` and the launcher: `V3D_SSE.DLL`, `V3D_K3D.DLL` (3DNow!), `V3D_X87.DLL` (plain x87); active slot `V3D_87.DLL`; backup `V3D_OLD.DLL` (§5.2) | **[C]** names / **[S]** instruction sets |
| Source tree root `D:\ww\` with sub-libraries `ilib\`, `elib\`, `en2d\`, `en3d\`, `uti3d\`, `interfac\` | ~119 `__FILE__` strings used by the debug allocator and error reporter | **[C]** |

### 3.1 Engine lineage (hypothesis)
**[S]** The low-level library (`ilib\`) shares file names and runtime strings with Enlight Software's earlier engine, as publicly released in the *Seven Kingdoms* source (e.g. `dynarrb`, `resx`, `resdb`, `gameset`, `vgabuf`, `mousecr`, `filetxt`, `blob`, `se`, `audio`, and the `Mem::del - Free value not found` message). The launcher's data also contains stray source fragments (`err.run(...)`, `GAME_PATH DIR_RES "PAL_STD.RES"`) in the same style.
*Implication:* that public code can guide **interpretation** of container formats (`.RES`, `.SET`), but every format must still be verified against these files (see doc 04). It must **not** be copied (licensing and clean-room policy).

---

## 4. External dependencies **[C]**

From `joan.exe`'s import table (254 imports across 12 DLLs) plus dynamically loaded modules:

| DLL | Used for | Key imports |
|-----|----------|-------------|
| `d3d8.dll` | **Rendering**, Direct3D 8 | `Direct3DCreate8` (rest via COM vtables) |
| `DINPUT8.dll` | **Keyboard and mouse input**, DirectInput 8 | `DirectInput8Create` |
| `DSOUND.dll` | DirectSound (import by ordinal 1 = `DirectSoundCreate`) | Sound fallback / streaming |
| `OpenAL32.dll` | **3D sound effects** | 32 `al*`/`alc*` functions: sources, buffer queuing (streaming), listener, distance model, Doppler |
| `V3D_87.DLL` (or SSE/3DNow! variant) | Math library (vectors, matrices, CPU skinning) | `vector_transform`, `matrix_multiply`, `matrix_inverse`, `SkinVertex::add_bone`, `skin_deform`, `vertexf_check_cpu`, … (C++-mangled names) |
| `WINMM.dll` | `timeGetTime` (main clock), MCI (CD audio / legacy media), mixer (volume control) | `timeGetTime`, `mciSendCommandA`, `mixer*` |
| `ole32.dll` | COM init plus `CoCreateInstance` | Windows Media Format / DirectShow objects |
| `wmvcore.dll` (dynamic) | **WMA music and WMV movie playback** (Windows Media Format 9 SDK) | Error string shown if the runtime is missing |
| `d3dxof.dll` (dynamic) | DirectX `.X` file parsing (used by the statically linked D3DX8) | — |
| `SHADER\nvlinker.dll` (dynamic) | NVIDIA vertex-shader fragment linker (`.nvo` files) | — |
| `USER32` / `GDI32` | Window, message pump, cursor. GDI text: `CreateFontA`/`ExtTextOutA`/`GetTextExtentPoint32A` appear only in `0x5BAAE0` (en3d), which rasterizes a GDI font into a 4444 texture (resembles the DirectX SDK `CD3DFont` helper; probably the debug-overlay font). `DrawTextA/W`/`CreateFontIndirectA` are used only inside the static D3DX region (`ID3DXFont`) **[C]**. Game UI text uses `.fin` bitmap fonts [S] (Q1.12). | — |
| `KERNEL32` | File I/O (incl. overlapped `ReadFileEx`), threads, events, critical sections, QPC timers, memory mapping | — |
| `ADVAPI32` | Registry read/write (DirectX version check, settings) | `RegQueryValueExA`, `RegSetValueExA` |
| `comdlg32` | `GetOpenFileNameA`, used only by **developer/debug hotkeys** (load script/world) | — |

### 4.1 Statically linked third-party code **[C]**
| Library | Version evidence |
|---------|------------------|
| zlib | `1.1.3` string plus zlib error messages |
| libpng | `libpng version 1.0.5 - October 15, 1999` |
| IJG libjpeg | Thomas G. Lane 1996 copyright, full JPEG error table (≈ v6/6a) |
| D3DX8 (static) | `D3DX8 Shader Assembler Version 0.91`, `ID3DXMesh*` errors, `.X` templates (progressive meshes) |
| "TFAnimation" decoder | `TFAnimation_NewFile/NewHandle/NewMem`, `TFFrame_Decode` errors. Origin unidentified **[?]**. |
| FLC animation reader | `ilib\flc.cpp` |

Address-range split (Ghidra, 18,800 functions in total): **~9,480 game/engine functions** below `0x763000`, **~1,135** library functions in `0x763000–0x7B1000` (D3DX, compression and image libraries), **~1,877** CRT/runtime functions above `0x7B1000`, plus 6,308 ILT thunks.

---

## 5. Entry points and startup sequence

### 5.1 Launcher (`JoanofArc.exe`) **[S]**
The launcher contains the same V3D module names (`V3D_87/OLD/SSE/K3D/X87.DLL`), `CopyFileA`, `WinExec` and the string `JOAN.EXE`. This suggests it performs the same slot installation as §5.2 (so the game does not have to restart) and then launches `JOAN.EXE`. The launcher's code was not decompiled; verify if it ever matters. A reimplementation needs none of this.

### 5.1.1 V3D naming (normalized)
| Name | Meaning |
|------|---------|
| `V3D_87.DLL` | **Active slot**, statically imported by `joan.exe` (loaded by the Windows loader before `WinMain`) |
| `V3D_SSE.DLL`, `V3D_K3D.DLL`, `V3D_X87.DLL` | Candidate variants, tried in this order (pointer table at `0xA0C164`) |
| `V3D_OLD.DLL` | Backup name the previous slot file is renamed to before a new variant is installed |

### 5.2 `joan.exe` startup **[C]** (order is confirmed; names are descriptive)

```
entry 0x7B71E6 (CRT startup: heap, TLS, I/O, command line, env, C++ static constructors)
 └─ WinMain 0x420EA0
     1. V3D slot check/install    0x447150  (the slot V3D_87.DLL is already loaded by the PE loader)
                                            a. Locate the loaded slot via GetModuleHandle/GetModuleFileName.
                                            b. For each candidate V3D_SSE → V3D_K3D → V3D_X87:
                                               LoadLibrary + call its vertexf_check_cpu (CPU support test).
                                            c. First passing candidate: if it is byte-identical to the slot → continue startup.
                                               Otherwise rename slot → V3D_OLD.DLL, copy candidate → V3D_87.DLL,
                                               show "Module optimized for CPU has been selected. Please restart",
                                               and EXIT (WinMain returns 0). If the copy fails, ask the user to copy it manually.
                                            d. No candidate passes: test the slot's own vertexf_check_cpu;
                                               on failure show "V3d_87 invalid" and exit.   [C]
     2. Load CONFIG.DAT           0x45AAF0  Raw packed settings struct, accepted only if GetFileSize == 0xB05
                                            (2,821 bytes). 0xB05 is a size check, not a version code (Phase 3, S12 §4).
        If missing/invalid:       set defaults (4 groups) and
                                  0x45C8C0  calibrate CPU clock (QPC + 100 ms Sleep)
     3. GlobalMemoryStatus        memory-size probe (quality / cache decisions [H])
     4. System init               0x4D6C50 → 0x603710
        ├─ create window          0x5A1BD0 / 0x4D6E00  class "JoanOfArc", title "Wars & Warriors: Joan of Arc"
        └─ 0x6037F0 subsystem bring-up:
            ├─ Direct3D 8 device  0x5F6620 → 0x5F6B60 (Direct3DCreate8) / 0x5F6C00 (device):
            │                     enumerates adapter modes, looks for 1024x768 (hard-coded),
            │                     chooses SW / mixed / HW vertex processing (MIXEDVP.SYS / SOFTVP.SYS),
            │                     exclusive full-screen (patched to windowed by the fan d3d8.dll)
            ├─ palette / colour tables   RESOURCE\PAL_STD.RES
            ├─ async file-streaming system 0x578D70: worker threads + 5 events, overlapped
            │                     unbuffered ReadFileEx (sector-size aware)
            ├─ texture directory  0x604110 / 0x608E10: TEXTURE\, TEXTUREL\ (low), TEXTUREH\ (high), INT8X6\
            ├─ 3D scene/plane system 0x631850
            ├─ DirectInput keyboard + mouse 0x592380
            └─ mouse cursor / 2D buffers 0x493EB0, 0x596DB0
     5. Post-init: depth-stencil surface 1024x1024 (only when the config byte at 0xA58055 == 2),
        512x256 render-target texture, game-data init 0x479720
        (purpose of both offscreen surfaces: Q1.10; candidates are shadow/reflection/glow passes [H])
     6. 0x479720 → 0x42CA90: request mode 14 (logo movies), then MAIN LOOP 0x499960
     7. On exit: 0x4D6CE0 shutdown (sound, video, device, window)
```

---

## 6. Main execution loop **[C]** (`0x499960`)

A classic Win32 "idle-time game loop" with a frame limiter:

1. **Message pump.** If `PeekMessage` finds a message, it is processed with `GetMessage`/`TranslateMessage`/`DispatchMessage` and the loop restarts. `WM_QUIT` sets the quit flag.
2. **Wait.** Otherwise the loop blocks in `MsgWaitForMultipleObjectsEx` until the next frame is due (timeout computed by the frame limiter). Input messages wake it early.
3. **Frame (on timeout):**
   - Read the high-resolution timer and update the CPU-usage profiler.
   - **Apply any pending game-mode change** (deferred state switch, see §8.1).
   - If active and the frame is due, **render** (`0x4D48F0`), **process input / hotkeys** (`0x52F930`), then post-input work (`0x4D8560`).
   - Compute the elapsed time `dt` in ms (`timeGetTime`), **clamped to 1000 ms**. During cut-scene recording, `dt` is fixed at 33 ms.
   - Compute a **speed factor** `k = dt / 1000 × 30`, so 1.0 means one 30 Hz tick. It is clamped: values above 5.0 are set to 5.0. Accumulate the game clock.
   - If active, run the **logic update** (`0x4E5FC0`) and count logic frames.
   - **Present** (`0x603AF0`, only in frames that rendered): if the flag at `0xA526FB` is set (device ready [H]), call `0x5FF0E0`. That function calls `IDirect3DDevice8::Present(NULL, NULL, NULL, NULL)` (vtable `+0x3C`) and advances a back-buffer index modulo the swap-chain length **[C]**. Then an optional video-capture frame grab (`0x4D7F80`, when capture is on).
   - **Latency consequence [C] order / [S] effect:** the back buffer is drawn *before* that frame's input and update, but presented *after* them. The image on screen therefore reflects the world state from the previous update: about one frame (≈33 ms at 30 fps) between update and display, in addition to the swap chain.

### 6.1 Frame limiter (`0x58A830`, `0x58AA90`, `0x58AB10`) **[C]**
- Configured with a **target rate of 30 frames/s** (≈33 ms period) when `sys+0x18 == 0`, and **500 frames/s** when it is non-zero **[C]** (disassembly at `0x49998B–0x4999CF`). The meaning of the flag is [H]: an "unlimited"/benchmark option.
- Measures the actual frame rate once per second (shown in the debug overlay as "Frame Rate").
- Implication: **gameplay is variable-timestep scaled to a 30 Hz baseline**, not a fixed-step simulation. Movement and timers use `k` (or `dt`). This matters for faithful reimplementation (doc 05 / 09).

---

## 7. Major subsystems: first map

Labels come from embedded source-file names (`__FILE__`), unique strings, and API use. Detailed in docs 02 and 03.

| Subsystem | Evidence (source files / strings / APIs) | Conf. |
|-----------|------------------------------------------|-------|
| Platform / window / timing | `JoanOfArc` window class, `timeGetTime`, QPC, `cpuusage.cpp` | [C] |
| Memory manager (`Mem`) | `ilib`-style tracked allocator (see §9) | [C] |
| File system / async streaming | `gfile3.cpp`, `filemem.cpp`, `filetxt.cpp`; overlapped I/O thread | [C] |
| Resource containers (`.RES`, `.SET`, `.TXR`) | `ilib\resx.cpp`, `reslx.cpp`, `resdb.cpp`, `db.cpp`, `gameset.cpp`, `txtres.cpp` | [C] |
| 3D renderer (D3D8) | `en3d\*`: `vgabuf`, `vgalock`, `texdir`, `texturea`, `plane`, `plane_sh`, `pshader`, `scene_s`, `reorder`, `sysen` | [C] |
| Skeletal animation and skinning | `en3d\actor`, `actordef`, `animdef`, `bonetree`, `skin`, `morph`; V3D `skin_deform`; `hardware_skin.nvo` | [C] |
| 2D/UI layer | `en2d\font2d`, `image2d`, `bmpres`, `popupwin`, `txtbox2d`, `widget2d`; `interfac\*` (menus, lists, combo boxes, shop, barracks, letters) | [C] |
| World / terrain / environment | `world.cpp`, `world_s.cpp`, `dyngrass.cpp`, `grassres.cpp`, `lightsys.cpp`, `plasma.cpp`, `uti3d\lflare` (lens flare), weather (rain/snow/thunder) | [C] |
| Units, nations, battle | `unit.cpp`, `unitres`, `unitlvl`, `nation.cpp`, `raceres`, `battle.cpp`, `flocksys.cpp` (formations/flocking) | [S] |
| Items / equipment / shop | `itemres`, `ditemres` (dropped items), `f_shop`, `i_buy`, `sellitem.res` | [S] |
| Scenario / script | `scenario.cpp`, `levelres`, `SCRIPT\SCENARIO\*.sce` (script VM, 407 built-ins: doc 03 §15), `SCRIPT\PSCRIPT\*.txt` (**particle-system scripts**, `ParticleSystem{EventSequence{…}}`, confirmed in Phase 2) | [C] |
| Unit AI | Native C++. The per-type scripts in `script\unit\unitAI.res` are all stubs that `exit` (Phase 2) | [C] |
| Camera | `camres.cpp` (anchored), `camman.cpp`/`trackres.cpp` (strings only), `.cm` / `.trk` camera-track files | [S] |
| Path-finding | `uti3d\pathsp.cpp`, `spindex.cpp`, `blkarrb.cpp` | [S] |
| Audio | `ilib\audio.cpp` (music/MCI), `ilib\sound3d.cpp` (OpenAL), `ilib\se.cpp` (sound effects), `speech_s.cpp`, `musicres.cpp` | [C] |
| Video | `uti3d\video.cpp` (WMV via `wmvcore.dll`), `uti3d\videocap.cpp` (capture to `WW_CAP.WMV`) | [C] |
| Save / load | `gamefile.cpp`, `gamefila.cpp`, `gamefil2.cpp`, `SAVE\%s%04d.%s`, `_AUTO%03d.SAV`, `*.SAV`, save preview pictures | [S] |
| Profile / config | `profile.cpp`, `CONFIG.DAT`, `SAVE\Player.dat` | [S] |
| Help / messages | `help.cpp`, `HELP.RES`, `msglog.cpp` | [S] |

---

## 8. Relevant internal data structures

### 8.1 Global "system" object (the main-loop owner) **[C] offsets, [S]/[H] meanings**

**Packing [C]:** the struct is **byte-packed** (`#pragma pack(1)` or equivalent), not naturally aligned. The disassembly stores 32-bit values directly at `[obj+0x22]` and `[obj+0x26]` (e.g. `MOV dword ptr [EAX+0x22],1` at `0x499984`, `MOV dword ptr [EAX+0x26],0` at `0x4999D7`). The base pointer is not shifted: no single base offset would align all of the fields (`+0x22…+0x36` ints, `+0x3A…+0x3C` bytes, `+0x40` float). The bytes `+0x3D…+0x3F` are not accessed in the functions examined [?]. The object reaches the loop through `ECX` (`this`), passed down from WinMain through `0x479720` → `0x42CA90` → `0x499960`.
*Go note:* this only matters for reading original binary blobs (e.g. if `CONFIG.DAT` or saves contain packed records). In-memory Go structs need no packing.

| Offset | Type | Meaning |
|--------|------|---------|
| `+0x0C` | byte | "active / has focus" gate for rendering and logic [S] |
| `+0x0D` | byte | Suspend flag (blocks render/update) [H] |
| `+0x10` | byte | **Quit requested** [C] |
| `+0x11` | byte | Force-render-once flag [S] |
| `+0x18` | byte | Selects the 30 fps or 500 fps frame-limiter configuration [C] |
| `+0x22` / `+0x26` | int | Logic-frame / render-frame counters [C] |
| `+0x2A`, `+0x32` | int | Accumulated real-time clock / scaled game clock (ms) [S] |
| `+0x2E` | int | Frame delta `dt` in ms, clamped to 1000 [C] |
| `+0x36` | int | Scaled delta, integer [S] |
| `+0x3A` | byte | **Current game mode** [C] |
| `+0x3B` | byte | Previous game mode [C] |
| `+0x3C` | byte | **Requested game mode** (deferred switch, applied at the next frame) [C] |
| `+0x40` | float | **Speed factor** `k` (1.0 at 30 Hz, max 5.0) [C] |
| `+0x151` | byte | Game paused (skips world update; menus still update) [S] |

**Game modes** (`+0x3A`). The handler at `0x499540` calls `exit(old)`, updates the fields, then calls `enter(new)` **[C]**:

| Value | Meaning | Conf. |
|-------|---------|-------|
| 1 | Requested from a single call site; no enter/exit handler | [?] |
| 2 | Loading / initialization screen (`special`, `len03a` assets) | [H] |
| 3 | **Main menu** (menu slide-in/out animations, save list, scenario dir) | [S] |
| 4–8 | Enter/exit handlers are empty, so these are unused/legacy states | [C] (empty) |
| 9 | **In mission** (full world simulation and in-game UI) | [S] |
| 11, 13 | Small handlers, purpose not yet identified | [?] |
| 12 | **Scenario loading screen** (`SL_BG1`, `SL_COM` assets) | [S] |
| 14 | **Logo/intro movies** (`MOVIE\ENLIGHT.WMV`, `TREVOR`); the initial mode at boot | [S] |
| 15 | **Credits** (`credits*` images and masks) | [S] |

### 8.2 Frame-limiter object **[C]**
Holds: target fps A and B with their periods (1000/fps), the active-set selector, last-frame timestamp, accumulated lag, a "frame due" flag, and a one-second fps counter.

### 8.3 Tracked memory block **[C]**
Each allocation made through the game allocator gets a **16-byte header** placed in front of the user pointer. The header has the next and previous links of a global doubly-linked list, the size, and the source file/line tag. On free, the header is unlinked, the user bytes are **filled with `0xFF`** (debug poisoning, still active in release), and the CRT `free` is called. An invalid free reports `Mem::del - Free value not found, File name:%s, line no.:%d`.

### 8.4 Others (to be detailed in later phases)
- `CONFIG.DAT`: one raw packed settings struct of exactly 2,821 bytes (size-checked) **[C]**. Field map: S12 §4.
- Dynamic arrays (`ilib\dynarr`, `dynarrb`) are the generic container for almost all game lists **[S]**.
- Direct3D wrapper object (device, current mode, back-buffer and depth formats, at `0x5F6C00`) **[C]**.

---

## 9. Memory-management patterns **[C]**
1. **Tracked allocator `Mem`** (`0x58ED70` free path; ~2,400 call sites) wraps CRT `malloc`/`free`, with file/line tags, a leak list, and free-poisoning.
2. **CRT heap** (`HeapCreate`/`HeapAlloc`, small-block heap from VC6) underneath. `VirtualAlloc` is used only by the CRT.
3. **Dynamic arrays** of fixed-size records (`DynArray`/`DynArrayB` with a "deleted" bit, `ilib\dynarrb.cpp`) for units, items, effects, etc. **[S]**
4. **Memory-mapped files** (`CreateFileMappingA`/`MapViewOfFile`) inside the library region (D3DX `.X` parsing / libraries) **[S]**.
5. **Video memory** is managed explicitly, with a debug marker file `free_world_video_memory.sys` and on-screen "Free/Init Video Memory" stats.
6. **Threads.** The game itself creates exactly **two** threads, both in the asynchronous file-streaming system (`0x578D70` calls the CRT thread wrapper `0x7B43E3` twice, with thread procs `0x578FD0` and `0x578FF0`, coordinated through 5 events and overlapped `ReadFileEx`) **[C]**: no other call site exists. Simulation, scripts, AI, UI and rendering run on the **main thread** **[C]**. Third-party runtimes (OpenAL/EAX, DirectSound, Windows Media Format) may create their own internal threads, which the game does not manage [S].

---

## 10. Developer / debug features found (useful for validation)

| Feature | Trigger | Conf. |
|---------|---------|-------|
| Debug overlay: frame rate, frame time, far clip, speed, polygon count, video memory, atmospheric-scattering parameters (Rayleigh, in-scattering, sun direction and colour) | Hotkey in the render path `0x4D48F0` [H] | [C] strings |
| Load arbitrary scenario script (`*.sce`) / world (`*.wor`) through a file dialog | Debug hotkeys in `0x52F930` | [C] |
| Video capture to `WW_CAP.WMV` | Debug hotkey | [C] |
| Logs: `cpuusage.log`, `sys3d.log`, `texture.log` | Debug hotkeys | [C] |
| `super_cheat_mode.sys` | Presence of the file enables cheat hotkeys [S] | [C] string |
| `SOFTVP.SYS` / `MIXEDVP.SYS` / `SOFTBONE.SYS` | Force software / mixed vertex processing, software bone skinning | [C] |
| `output_bmp.sys`, `no_save_preview_pict.sys`, `free_world_video_memory.sys` | Screenshot output format, skip save thumbnails, free world VRAM | [S] |

These are valuable for Phase 8: the debug overlay and cheat modes let us measure the original's behavior (frame time, unit stats) without modifying it.

---

## 11. Methodology and tooling

| Step | Tool |
|------|------|
| PE headers, sections, Rich header | Custom in-process C# parser (read-only) |
| Imports, resources | REA `inspect_pe_imports` / `inspect_pe_resources` (evidence IDs `ev_59d2d08b…`, `ev_c129bd0b…`, `ev_f7bde6fd…`) |
| Disassembly / decompilation, call graph, string cross-references | Ghidra 12.2 headless (analysis of a read-only copy of `joan.exe`). Exports are kept in a private scratch area and are **not** part of the docs. |
| File-format probing | `xxd` header sampling (doc 04) |

**Limitations**
- Static analysis only: no runtime trace or debugger observation yet. Anything that depends on runtime values (which branches execute, actual frame rate, mode transitions in practice) is marked [S]/[H] until checked against the running game.
- Without RTTI or a PDB, all class and function names here are **descriptive labels chosen by the analyst**, not original identifiers (except where taken from strings).
- The fan `d3d8.dll` patch changes window, resolution and UI layout at runtime. Any runtime comparison must be done **both with and without it** to separate original behavior from patch behavior.

---

## 12. Open questions

Phase 1 questions are **Q1.1–Q1.15** in `10-unresolved-questions.md` ("Phase 1 — Executable"), and items resolved in review are recorded there as R1.a–R1.d. That register is the single source of truth. The list is deliberately not repeated here, so the two cannot drift apart.
