# i18 — Script and population follow-up

This static audit closes the four function-level questions grouped under Q4.28. It uses the Ghidra text dump and `dis.sh` for x86 register and stack arguments. The mounted `.sce` files were checked read-only. `[C]` marks directly observed code or data. `[U]` marks a runtime value that static analysis did not establish.

## Item rotation reads the live item array

**Answer [C].** `get_item_rotation(unit, item)` uses the live item array at `0xA460A0`. Its second argument is a one-based item record number.

`0x653000` obtains the unit and calls `0x5059B0`. At `0x5059C0` the latter loads `ECX = 0xA460A0` and calls the item lookup thunk for `0x425D20`. At `0x425D33` the wrapper adds `4` to the receiver before delegating to the generic pointer-slot lookup `0x41B3F0`. The same base is the section 10 `item_array` in [S12](../subsystems/S12-save-load.md). `0x5059D0` adds `0x56` to the returned item pointer and passes that position to `0x505A00`, the signed heading-minus-bearing helper confirmed in [i17](i17-audio-combat-open-questions.md). The native wrapper returns its integer conversion.

`0x41B3F0` itself returns null for an invalid index or empty slot. The native caller adds `0x56` and continues without a null check. Go's `itemAngle` checks both records and returns zero for invalid inputs. Its `bearing` helper uses bearing minus heading, so the signed result also differs from the native call for off-axis targets.

## Campaign lookup uses the selected profile

**Answer [C].** The receiver of `0x4CA290` is the global profile array object at `0xA47CA8`. It returns the selected profile record, which carries campaign data used by the mission callers.

The calls from `0x4728F0` and `0x655200` explicitly load `ECX = 0xA47CA8` at `0x4728FC` and `0x655230`. `0x4CA290` reads the signed short at receiver `+0x2E`, validates that slot through `0x485900`, and returns its record through `0x485790`. Both helpers use the same receiver. An invalid or empty slot returns zero. The section 14 writer `0x4838E0` serializes that same selector after the array slot count, independently confirming the field's role. See [S12](../subsystems/S12-save-load.md).

## Team post-pass assigns leader and follower roles

**Answer [C].** Units with rank `>= 3` and a nonzero group become team leaders. Units with rank `< 3` and a nonzero group are candidates to join a team in the same sector and group.

The sector list begins at `sector+0x8C` and follows `unit+0x33D`. At `0x55891A` the first pass passes the ranked unit itself as `ECX` to `0x447600`. That function allocates the team object at `unit+0x33` if needed and writes the leader's own record number at its start. The second pass at `0x55898D` checks the candidate leader with `0x44A660`, which tests for a team object. At `0x5589AD`–`0x5589B7` it passes that leader's record number to `0x438F80`, with the lower-ranked unit as `ECX`.

`0x438F80` admits a follower when the leader's member count is below `20` and the nations match or either nation is zero. It writes the leader into the follower's `+0x37`, adds the follower to the team and raises the follower to the leader's level. The second pass scans the sector list through the end. Go's `SeedMission` calls `SeedUnitTeam` during its single placement pass. This uses the script setter's global slot scan, with an early return when a follower finds a leader. The two paths can differ when a group repeats across sectors or several leaders share a group.

## The one-argument cut-scene call supplies the camera flag

**Answer [C].** `end_cut_scene(arg1)` supplies the camera flag. `end_cut_scene_2(arg1, arg2)` supplies both camera and wipe flags. The one-argument dispatcher leaves the wipe slot unsupplied. Its byte is not a guaranteed default.

At `0x64CE94`–`0x64CEA2`, dispatcher case `298` looks up argument 1 through `0x63E9F0`, pushes the value and calls `0x65AFF0`. The argument accessor returns with `ret 4`, so its own index push does not supply a second argument. At `0x64CEB5`–`0x64CED1`, case `299` pushes argument 2 first, then argument 1, and calls the same target. `0x65AFF0` reads bytes at `[EBP+8]` and `[EBP+0x0C]` and forwards them in order to `0x6CC6A0`. There the camera flag controls the camera-return branch, and wipe flag `1` activates state `8`.

The dispatch prologue at `0x649942`–`0x649944` saves `EBX`, `ESI` and `EDI`. On the direct case `298` path the second argument overlaps the saved `EDI` word. Its low byte for any particular invocation remains [U] without runtime evidence. A literal scan of the installed `.sce` files, including comments, found both `0` and `1` in the one-argument spelling and `(0,1)` in the two-argument spelling. Go explicitly supplies wipe only from a second argument, giving deterministic behavior for the one-argument form.

## Q2.22 — Jump-force timing

**Answer [C].** A jump's launch force is scheduled for `clock + action.START_TIME` and lasts `80 ms`. This closes the jump-duration part of Q2.11/Q2.22. The wall-slide details remain open.

The calls at `0x503158` and `0x5031D6` target the `0x6B11A0` thunk. Raw disassembly shows a duration push of `0x50` at `0x503133` and `0x5031B1`, then the start timestamp `DAT_A500BA + unit[0x237]`, then the vector pointer at `unit[0x2F5] + 0x60`. The two branches use the unit's own body or the body of the unit referenced by `unit+0x1E2`. In the action-row lookup `0x504010`, the `UP` action `0x1A` copies row `+0x24` to unit `+0x237` and row `+0x28` to unit `+0x23B`. These are `START_TIME` and `END_TIME`. The installed `STD.SET` `JOAN` jump-up row has `START_TIME = 50 ms`, so that row schedules the force 50 ms after action entry. The end timestamp is set by the force duration, independent of the action row's `END_TIME`.

The force slot uses the body mass and duration to convert a force into a velocity change. Go's `JumpImpulse` returns a force value. The runtime still needs the delayed force-slot path for this behavior.
