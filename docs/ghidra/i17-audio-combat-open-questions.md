# i17 — Audio and combat follow-up

Static audit using the Ghidra text dump and the repository's `dis.sh` for x86 call arguments and x87 operations. Resource checks used the installed `unit.res`, `STD.SET` and `animscr.res` read-only. `[C]` denotes evidence visible in the executable or confirmed by resource data. This pass updates the question register and leaves runtime code untouched.

## Q1.19 — Stage ambience trigger consumer

**Answer [C].** `TRIGGER_PLAY_AMB_SOUND` (`0x1000`) and `TRIGGER_PLAY_SOUND` (`0x800`) both reach the queued positional audio handler.

`0x450EA0` posts both through `0x4EEF00` with dispatcher kind `4`, owner kind `3`, sound ID from `0x4D12F0`, and zero start and expiry timestamps. `0x47E200` stores those fields at `+0x04`, `+0x0A`, `+0x08`, `+0x26` and `+0x2A` respectively. The dispatcher `0x4EF090` tests the kind at `+0x04` and calls `0x4C0680` for kind `4` at `0x4EFC2F`. Both trigger types take that branch. The expiry test in `0x43A530` leaves zero-expiry events alive.

`0x4C0680` first checks the sound row and listener. With zero expiry it suppresses an already active sound at the same position via `0x4D00E0`. A nonzero radius limits 3D listener distance. The source is then allocated, with a farthest-source fallback when necessary. The trigger remains eligible for a later update. This confirms the shared dispatch and persistence model already used by `internal/audio.System.AddTrigger`.

## Q1.20 — Ranged action sound gates

**Answer [C].** The body-kind check reads the firing unit's own type. The equipment fallback reads an item class. `SOUND` and `SOUND2` use different conditions.

In `0x50DB80`, actions `0x33` and `0x38` take these branches for resolved sound codes:

| Action column | Gate |
| --- | --- |
| `SOUND` at action row `+0x76` | Shooter type `+0x118` is `4`, `5`, `6`, `9`, `10` or `12`, or the equipped bow item's definition has class `0x0B`. |
| `SOUND2` at action row `+0x87` | The equipped bow item's definition has class `0x0C`. |

The first branch passes the shooter's unit type ID at unit `+0x3B` to `0x42D0A0`. Both bow checks use `0x497560`, which returns equipment slot `+0x0A`, followed by `0x425CE0`, which looks up the item definition and reads its class at `+0x02`. `0x525080` reads the `Special` column into type `+0x118`. The six admitted values are `CANNON`, `FAUCONNEAU`, `CROSSBOW`, `BOMBARD`, `TREBUCHET` and `AUTOBOW` respectively. A read-only count of the installed `unit.res` confirms all six `Special` names occur. The exact item class tests are numeric in the executable. Go's `PostActionSound` currently omits these gates.

## Q1.21 — Block impact sound

**Answer [C].** A successful melee block requests a separate positional `GUARD` sound. A successful arrow block requests `GUARDARR`.

The melee branch calls `0x494810` at `0x504E68`. The arrow branch calls the same handler at `0x505441`. Each passes the defender's position before testing whether action `0x2D` can start or restart. `0x494810` resolves the sound row through `0x4D0D80`, finds a buffer and source, and starts playback through `0x59F620`. Both codes resolve in the installed `STD.SET` `SOUND` table. The adjacent `0x41B640` call remains the particle path described in i7. The direct audio call corrects the earlier claim that block audio comes entirely from the action row. Go's combat branches currently lack the direct guard sound call.

## Q4.16 — Relative angle and knock-back direction

**Answer [C].** In the ordinary melee branch, the horizontal force points from attacker to defender, quantized to a byte angle. The signed result of `0x505960` is heading minus bearing.

`0x505960` forwards the target position to `0x505A00`. At `0x505A64`–`0x505A84` that function computes the target-minus-self coordinate differences and sends `dx, dy` to `0x577B90`. That wrapper reverses the arguments for the two-argument arctangent at `0x7B2240`, yielding the target bearing. At `0x505A9C`–`0x505AC0` the heading angle is the receiver of `0x5775B0`, which subtracts the target angle. `0x505A23` converts the heading to degrees before the subtraction path, and the result wraps to `[-180, 180]`. Coincident horizontal positions return zero.

In `0x75D540` at `0x75DBEC`–`0x75DC28`, the receiver is the attacker and the argument to `0x505960` is the defender. Subtracting the returned relative angle from the attacker's heading recovers the attacker-to-defender bearing. `0x5762C0` converts it to a byte before the cosine and sine lookup calls at `0x75DC39` and `0x75DC53`. For example, an east-facing attacker and a defender directly north give relative angle `−90°` and force bearing `90°`. Go's normalized defender-minus-attacker vector matches the ordinary direction. Go's signed `relAngle` uses the opposite subtraction order, which matters for asymmetric tests. A separate branch at `0x75DB74` uses a fixed heading offset for action `0x46` and a mounted-lance case. That offset and per-action application remain follow-up work.

## Q4.17 — Citizen flee and type target mask

**Answer [C].** The two original questions are covered by [i14 Q8.7](i14-kill-handler.md#q87-citizen-flee-0x545590-operand-order-q417-c) and [i6](i6-script-audit.md#findings). The per-type trigger list supplies the target mask, and the flee order uses sine for its first planar parameter and cosine for its second.

The raw disassembly adds a correction to i14's RNG description. `0x545647` draws the third parameter first (`rand(400) − 400`), then `0x54565E` draws the shared planar magnitude. `0x54567F` and `0x5456A1` apply sine and cosine to the same `atan(dy/dx)` result. The signed adjustment at `0x5456B4`–`0x5456CF` extends negative values by `−100`. The zero branch is unreachable with `0x590540`'s `0..399` output. Go's `citizenIdle` has the planar components in the confirmed order and draws the planar magnitude first, changing deterministic traces.

## Q4.18 — Energy attack hit timing

**Answer [C].** Energy actions use the same timed hit postings as melee. `0x501190` posts dispatcher kinds `1` and `2` with start and end equal to clock plus hit-script `StartTime`. `0x200` is an interaction event. The immediate fallback for units without an animation controller also posts that interaction pulse alongside the hit events. See [i16 Q4.1](i16-teams-hero-items.md#q41-energy-attack-start-gating-and-damage-path).

The installed `STD.SET` `JOAN` table points to the three suffixed hit scripts below. `joa-tools dump kv` confirmed the values directly from `Resource/animscr.res`. Ranges are the row values before weapon reach is applied.

| Action row | Hit script | `StartTime` (ms) | `EndTime` field (ms) | Range |
| --- | --- | ---: | ---: | ---: |
| `ENGATK` | `JOAN_ATK_ENERGY_A` | 1150 | 0 | 120 |
| `ENGATK2` | `JOAN_ATK_ENERGY_B` | 233 | 0 | 80 |
| `ENGATK3` | `JOAN_ATK_ENERGY_C` | 233 | 0 | 80 |

`EndTime` is unused by this posting path. The current Go window in `combatSim.resolveSwing` still differs from the original one-shot event.
