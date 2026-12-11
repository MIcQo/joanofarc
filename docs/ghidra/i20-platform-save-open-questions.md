# i20 — Platform, resource and save questions

Static inspection used the existing `joan.exe` dump, a private Ghidra project for the launcher, local Go sources and read-only files from the mounted install. The launcher and game were never executed.

## Q1.3 — `fastflip.sys`

**Answer [U].** The file is an empty marker of unknown provenance. A case-insensitive byte search for `fastflip` and `fast_flip` in ASCII and UTF-16LE found no hits across the ten mounted PE files. The search covered the launcher, the main executable, the patch wrapper, both V3D DLLs, the audio DLLs, the shader linker and the bundled media installer. The mounted INI and log had no hits either. This bounds the negative result to that install and literal references. The retail media's installer data has not been checked.

**Go.** `DetectDevFlags` exposes the marker as `DevFlags.FastFlip`. The available evidence establishes no runtime behavior for it.

## Q1.8 — Seven Kingdoms resource and array comparison

**Answer [C] for the compared serialization paths.** The released library and Joan share the RES13 directory layout and the idea of a set as a bank of database files. Array serialization shares the slot and free-list concepts, with different framing.

| Area | Comparison |
|---|---|
| RES13 | Seven Kingdoms' `ResourceIdx` reads a 16-bit count and count + 1 packed entries, each with a nine-byte name and a 32-bit file offset. The sentinel supplies the final payload end. That agrees with the Joan containers documented in [doc 04 §2.1](../04-file-formats.md). The released lookup scans names linearly. Joan builds a sorted name index. [Reader and lookup](https://raw.githubusercontent.com/the3dfxdude/7kaa/master/src/ORESX.cpp) · [Packed header](https://github.com/the3dfxdude/7kaa/blob/master/include/ORESX.h) |
| `.SET` | `GameSet::open_set` opens a set through `ResourceIdx` and `open_db` opens a named payload as a database. Joan's two checked sets contain DBF payloads. [Released GameSet source](https://github.com/the3dfxdude/7kaa/blob/master/src/OGAMESET.cpp) · [Joan format evidence](../04-file-formats.md) |
| RES38 | Joan's bank layout has its own wider index and bank header. The inspected Seven Kingdoms `ResourceIdx` reads RES13. This comparison establishes no equivalent for RES38 in that reader. [Joan format evidence](../04-file-formats.md) · [Released index reader](https://raw.githubusercontent.com/the3dfxdude/7kaa/master/src/ORESX.cpp) |
| `DynArray` and `DynArrayB` | The released `DynArray` generic writer serializes array metadata and the buffer. Its `DynArrayB` pointer-array writer emits a 16-bit slot count, 16-bit liveness flags, live records and a 16-bit free-list count. Joan's section-specific writers typically use a 32-bit slot count and 16-bit liveness flags. Trailer writer `0x585B40` writes a 32-bit free-list count and a framed block of eight bytes per entry. [Released DynArray](https://sources.debian.org/src/7kaa/2.14.3-1/src/client/ODYNARR.cpp) · [Released DynArrayB](https://sources.debian.org/src/7kaa/2.14.3-1/src/client/ODYNARRB.cpp) · [Joan save grammar](../subsystems/S12-save-load.md) |

**Go.** The local RES13, RES38 and save codecs have independent data evidence. The comparison provides historical context and requires no codec change.

## Q1.15 — Launcher V3D slot handling

**Answer [C].** Launcher entry `0x40CF80` calls `0x408540`. That function invokes the launcher-local slot installer at `0x4085D0` before `WinExec`. It launches `JOAN.EXE` for an empty argument tail and otherwise passes the supplied string to `WinExec`.

The installer finds the active `V3D_87.DLL` and checks candidates in SSE, K3D, X87 order, as shown by the pointer table at `0x437EAC`. It checks for the `vertexf_check_cpu` export and a passing return value. It copies into a missing slot, compares existing slot contents by length and bytes, and on a differing candidate attempts a backup move and copy. Its helpers at `0x405BA0`, `0x41DC20` and `0x40C9B0` provide file existence, removal and move operations. The caller proceeds to `WinExec` after the installer returns. This confirms the inference in [doc 01 §5.1](../01-executable-overview.md).

**Go.** This is a Windows launcher compatibility behavior. The Go engine has no V3D DLL slot dependency.

## Q3.18 — `S3L1_2.PLN` height discrepancy

**Answer [C].** The previous validation mixed world-space PLN vertices with stage-local GRI indices. The S3L1_2 origin is `(0, 14080)`, from its world node's center `(220, 660)` and size `440 × 440` in 32-unit steps. Subtracting the origin before computing 64-unit grid indices yields an exact match for every height. This corrects the stale-cache interpretation in [S07 §2](../subsystems/S07-world-collision-pathfinding.md) and `TestGRIHeightMatchesPLN`.

| Cache | Total vertices | Applied origin | In-bounds grid vertices | Exact GRI heights |
|---|---:|---|---:|---:|
| S1L1 | 73,984 | (0, 0) | 73,984 | 73,984 |
| S3L1_1 | 51,529 | (0, 0) | 51,529 | 51,529 |
| S3L1_2 | 51,529 | (0, 0) | 227 | 0 |
| S3L1_2 | 51,529 | (0, 14080) | 51,529 | 51,529 |

**Evidence.** A read-only count walked the cache's 49 sector entries and format-2 vertices and decoded GRI planes 7 and 8. The two S3 cache files have matching sector slots and vertex counts, with every corresponding XY differing by exactly `(0, 14080)`. The 227 vertices in the original comparison lie on the shared boundary. The decompile at `0x4F2F80` independently shows the cache branch and falls back to GRI-based construction at `0x4F6EB0` and `0x55B720`.

**Go.** The current renderer builds from GRI. The GRI/PLN validation can derive the node origin from the world definition, apply it before sampling, then remove the known-mismatch exception. No regenerate test is needed for this discrepancy.

## Q3.26 — Fresh-save fidelity

**Answer [C] for current Go behavior.** The register predates parts of the fresh-save implementation. This remains a Go integration item. Current coverage and gaps follow from `saveSession.synthInput`, `freshLight`, `objectives`, `stageTriggers`, `gateTriggers` and `freshEntities`.

| State | Current fresh-save behavior and remaining coverage |
|---|---|
| 16, light and weather | Derives the light record from day, light and scatter data and fills eight weather dwords from day parameters and a session roll. The two weather records start zeroed and later receive defaults. Live transition state and the original process RNG state remain open. |
| 17, objective HUD | Replays the script objective log into banner records. Full fade, finish notifications and pinning remain approximate or absent. |
| 19, triggers | Derives initial streamed-stage sound and animation triggers and writes pending script gate triggers. Animation identifiers use the item modify slot. Later streaming, consumption and tactic-script effects remain incomplete. |
| 9–13, entity state | Fresh item and facility records are synthesized from stage files when the live arrays are empty. There are unsupported item and facility classes and equipment items. The save writer has mappings for live entity arrays. Script-only inventories and side flags require projection into the saved records to persist. Runtime territory ownership remains partial. |
| 15, battle and profile | Mode, hero id, command points and camera are mapped. Other controller fields, bribed counters, mutable profile lists and inter-mission roster state remain incomplete. |
| 1–2, calendar and speed | Save assembly rolls elapsed in-game minutes over into the date and reads the game speed callback when present. It still writes a constant saved speed of 1.0. These code paths supersede the corresponding blanket gaps in the diagnostic text. |

The data-mounted Go engine tests for fresh saves, retail load/resave, world synthesis and the save backend passed. The assertions cover selected sections and fields. Q3.27 tracks runtime acceptance of the output.

## Q3.27 — Original executable loading a Go save

**Answer [RT].** No original-runtime result was produced. [i12 §7](i12-save-world.md#7-unknown--risk) supports the world rebuild from static analysis. `e+0x60=1` makes the loader keep the serialized node descriptors and skip the world placement pass. The node reader clears handles that stream-in rebuilds. The Go writer retains the observed nonzero sub-record flag shape and node `+0x50=4`. The zero sub-record flag variant and the consumer of node `+0x50` remain unverified. In the first mission's script, a nonzero scenario stage bypasses the opening spawn branch, and the Go load path restores that value. These are bounded facts from the file and code paths.

**Acceptance.** Close this item with an original-runtime load, play, save and reload of a Go-generated save on a scratch install. Verify the controlled unit and the restored world across the reload, and check the profile and preview alongside the save. Go-only round trips and retail-input equality do not cover that direction.
