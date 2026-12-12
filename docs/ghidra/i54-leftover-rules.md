# i54: leftover rules from i50 to i53 (tranche W1)

This report covers the items i50 to i53 settled but the Go did not yet apply. It also records the new facts found while applying them, and the places where those reports were wrong. Evidence comes from `dq.py` (decompile text), `dis.sh` (raw disassembly) and the shipped data, read read-only.

## Report errors

| Report | Claim | Correct rule | Evidence |
|---|---|---|---|
| i53 (siege aim) | the heading is subtracted twice | It is subtracted once. 0x505A00 computes rel = heading - bearing through 0x5775B0(this=heading, bearing). 0x653000 then computes a = ftol(heading_deg - rel), which equals the bearing. The port's `AimDiffItem` follows this. | 0x505A00, 0x5775B0, 0x653000 |
| i29 / FACTS | 0x6FFD90 picks the unit under the cursor | It is the HUD hero-strip portrait picker (this = 0xA4D618). A portrait hits when it lies within radius 36 of its centre (115 + 92*i - 800 + W, H - 58), with i = 8 - n + k. The card switch and the inventory give-to both use it. | 0x6FFD90, dis 0x6F7B1A, dis 0x6DB59B |
| i31 section 4.6 | every box fades for 2000 ms and is then deleted | Only OpenWithInteract boxes fade (0x48BA70). Broken boxes are deleted when their clip ends (0x48B900). Broken-box content is not re-rolled: a unique that has been handed out is skipped without a draw. | 0x48BA70, 0x48B900, 0x48A1F0 l.99-102 |
| i52 (minimap neighbours) | the down-right r3 x and y are inconsistent | Down-right r3 is (W - 211, 10 + nw - u4), where nw is the neighbour's width (+0x34). The right and down crops use the neighbour's size without clamping. The gates test the size of the most recently looked-up sprite (local_24 is reused). | 0x7141A0 l.218-766 |
| i51 #25 (garrison) | the script's place (arg 4) feeds the order | 0x654D70 pushes arg 4 but never reads it. The shipped S5L1, S6L1 and S9L1 calls therefore give APPROACH_PLACE with p1 = 0 and timeout 0. | 0x654D70, dis 0x64ADBC-0x64AE3B |

## New facts

- Sell price (0x6C731F-0x6C7375, 0x5F6C00): x87 at 24-bit, every step rounded to float32: `ftol(((price*ratio) * (qty/maxQty)) * (level-minLevel+1))`. MaxQty 0 gives NaN, so __ftol returns 0x80000000. There is no guard.
- Item 0 drops (0x50AFE0, 0x464030, 0x425CE0): the type record would be base - 0x2BF, which is an undefined read. The shipped unique_random_list never draws id 0.
- Box content (0x48A1F0): an OpenWithInteract box re-rolls its unique (0x48BA70). Any other box drops nothing, and draws nothing, when its unique has already been handed out.
- Box +0xC8 is T+0x66 NeedKey, written only by 0x489FB0. A box with NeedKey != 0 does not open on interact (0x48BA00).
- Projectile sound stop (0x4551F0 l.28-32, 0x4CEA40): the stop runs whenever the slot is non-zero, even if the slot has been reused.
- RTS cursor attack class (0x4450F0, dis 0x445365-0x445487): the unit type decides the class only when exactly one unit is selected.
- Fog quad 0x719E60: scanlines run from trunc(minY + 0.5) to trunc(maxY). An edge with yi < yj raises the left bound to max(trunc); any other edge lowers the right bound to min(trunc(+0.5)). A column >= 200 or < 0 ends the row. A row is filled only when right >= left. Winding matters: a reversed quad reveals nothing. Rect 0x719900 does not normalise its corners, so a reversed rect also reveals nothing.
- Speech morph weights (0x4D1BE0 l.130-150): the field is split with strtok on "|". Each part gives atoi(pct)/100 against a frame name matched with stricmp. A part with an unknown name still adds to the sum, and w[0] += 1 - sum. The shipped data has no duplicate MORPH model rows.
- Garrison: 0x654D70 stores the order template at +0x101..+0x11E: id, prio, p1..p4 (args 5-8) and the timeout (arg 9). 0x654AE0 stores the follow unit at +0x13C. When a garrison spawns a unit it posts the template. Members (leader >= 0) also get FOLLOW_UNIT with the follow unit when that unit is live. The barrack tick writes MOVE_TO_TARGET(7), prio 5, at the barrack position with timeout 5000 into link+0x101 (0x4BB950, dis 0x468700). Not modelled: the 0x4A95A0 skill auto-upgrade (ranking < 4, which draws RNG) and the 0x4CD510 == 2 flags at +0x10C.
- Treasure and unique drops use the gameplay LCG 0xA45FA8 (dis 0x4F8B79, dis 0x464056). The port's private stream is removed.
- Movies (0x6D5AE0) draw on the same D3D device through 0x6332B0 / 0x632A70. The device gamma ramp (0x602CD0) therefore applies to them.
- Structure clip lengths (0x48A070): the clip is looked up on the item's model object +0x86, so a ModelName level swap changes the library. The wall add-model "default" clip is read on the add model +0xDA instead (0x46CA50). No shipped AddModelName (kind 3) level carries an AnimName.
- Unit track A* tie keys (0x45D0F0 -> 0x4EEA00): the key is (the max node weight +0x4A along the path, then f). The node weight short +0x48 is always 0, because the loader 0x4EBD50 memsets the 0x54-byte nodes and writes only recno, type, x, y, z and the adjacency. The order is therefore by f alone, and a new node goes before an equal one.
- Env loop 0x4B3C70 (dis 0x4B3CCD-0x4B3D4C): rows are matched on TYPE only, not E_TYPE. When start < end the row matches start <= m < end. When end <= start it matches m < start || m >= end, which is true at every minute; there is no midnight wrap. The shipped order is MORNING, AFTERNOON, NIGHT (1400-360), then RAIN (0-0). NIGHT is reached only outside 360..1400 and RAIN is never reached, so the shipped result equals a wrap.
- Enemy search alive tests (0x54B480): the keep pre-pass (l.135) uses bare 0x42D0E0 plus body +0x114 != -1. The scan (l.315) skips a unit when HP +0x135 < 1 and +0x120 == 0, or when +0x114 == -1. Both tests run before 0x5094D0, so the main-character exemption inside 0x5094D0 is never reached for a dead unit.
- Mount search 0x44F0B0 has no alive gate. 0x43C7D0 checks only that the unit is valid and has no rider (+0x1E6). The first checks of 0x4FC220 (0x42A4D0 kind, 0x482930) do not test for a dead mount either; the deeper path was not traced.
  - Correction 2026-12-13 (i55 Q2): the deeper path was traced. No function on the mount path tests the mount's HP (only the rider is tested), so a dead horse can be mounted. See [i55](i55-open-rules.md).
- Same-building rule (0x54B480 l.318-340): +0x212 is the walk-mesh model of the body's polygon (0x6AAC10). +0x20E is the polygon (0x6B0450, 0x6A9570). The room is 0x637DA0(poly)+0x70. The port has no building or room model, so the rule stays [H].
  - Correction 2026-12-13 (i55 Q1): this is settled. The room is a connected-component label of the walk mesh written by 0x675660; the rule is [C] and the port must add a room label to the nav mesh. See [i55](i55-open-rules.md).

## Not settled

- The UI slides (armory 0x6BA4B0 / 0x6BB420, barrack 0x6BFE00 and workshop 0x6ECE80, all at 3500 px/s) are not ported. The panels have no per-widget slide offset.
- The combo widget is not ported. Its geometry is known: sbup/sbdw arrows at 748,109 and 748,356, the sbvb track at 758,136-762,354, a 20x20 sb_bull thumb at y 136..349, and the slider 0x62C750 with callback 0x763C90.
- Bow arrow in hand: the real-GL capture (`-play -capture -pose`) works, but play mode cannot be scripted into a bow shot, so the hand never holds an arrow in the frame.
