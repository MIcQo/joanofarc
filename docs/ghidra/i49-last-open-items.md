# i49: last open items (unit ghosts, morph flags, crossbow bolt, shop uniques, gamma, pacing, save ties)

Tranche U1. Read with `dq.py` and raw image bytes (vtables, the bone tag
table). Confidence tags as in FACTS: [C] read in code, [S] strong inference,
[H] guess.

## 1. Unit ghosts (translucent actor mode on units)

- `0x5AE590` has nine call sites: camera collision `0x424010` (two),
  camera list refresh `0x4258F0`, RTS camera pass `0x452D20`, item preview
  actor `0x681070`, UI model preview `0x6BA4B0`, unit event handler
  `0x48B460`, unit tick `0x5174E0` (two) [C]. Only the last two touch units.
  Nothing draws a unit translucent behind geometry, near the camera, for
  stealth or for selection. The corpse fade is a separate alpha path.
- `0x48B460`, action 0x4E (H_DROP): `param_1` is a `short*`, so
  `param_1 + 0xF1` is byte `+0x1E2`, the rider's mount. When the mount exists
  (`0x428B70 == 0`): `0x482930(mount, 0)` unhooks it from the rider (mount
  `+0x1E6 = 0`, `+0x102 = 1`, anim state 6), the mount is turned to its
  heading (`0x4FF850` / `0x50ABD0`), and the mount's actor `+0xB8` (body
  collision) is set to 0. Then `0x5AE590(1)`, mount `+0x1ED = game clock +
  3000`, `+0x1EC = 1`, and the body colour is `ARGB(0xAA, FF, FF, FF)`
  (`0x42A260` / `0x5E95B0`) [C]. The rider's own `+0x1E2` is not cleared
  here [C].
- `0x5174E0`: the unit's type has `+0x118 == 2` (body shape 2, HORSE), with
  `+0x1EC != 0` and `+0x1ED < game clock` (strict). Collision is restored
  (`+0xB8 = type +0x1C3`). Then if `0x693170(actor, +0x102)` fails, alpha
  0xAA is applied again and collision is turned off. Otherwise
  `0x5AE590(0)` runs and `+0x1EC` and `+0x1ED` are cleared [C].
- Port: `internal/engine/unit_ghost.go`. The port keeps the mount's rider
  link and does not model unit body collision [H]. Because the rider stays
  linked, the end probe leaves out units whose `+0x1E2` is the horse, so the
  fallen rider alone cannot keep it translucent [H].

## 2. Morph users

- `0x5ADF50` (actor morph from a file) is called by the unit builders
  `0x52B970`, `0x511060` and `0x50CC70` and by the sector decoration merge
  `0x560120`. Units read their morph list from the model resource row
  (`+0x23` count, `+0x27` entries of 0xA4: name `+0x00`, MDA file `+0x20`,
  MA name `+0x60`, morph object `+0xA0`) [C].
- The row list is filled by `0x4B18D0` from the STD.SET `MORPH` table, which
  has the columns MODEL_NAME, MORPH_NAME, MORPH_FILE and MORPH_ANIM. Each row
  whose MODEL_NAME equals the model code (`+10`) is used [C]. `0x4B0F40`
  loads `<model dir>\<MORPH_FILE>.MDA` (`0x5C6820`) and
  `ANIM\<MORPH_ANIM>.MA` (`0x5CAE80`) into entry `+0xA0` / morph `+0x80`
  [C].
- The item actor builder `0x42F210` (item vtable `+0x10`) copies every row
  morph into the actor with `0x5AE0C0`. That calls `0x5C7370`, which copies
  the MA and sets `+0x7C = game clock` and `+0x78 = 1` (looping from the
  actor's creation) [C]. The actor draw `0x5AD060` steps every morph with
  `0x5C8960` [C].
- MISC items (class 0x11, the flags' class) are built in `0x49EA90` by
  `0x416A50`, which sets the base item vtable `0x9D3D78`. Its `+0x10` entry
  is a stub `0x403751` that jumps to `0x42F210` (read from the image bytes),
  so the stage flags reach the morph copy [C].
- The shipped MORPH rows are `english_flag -> eng_flag / eng_flag` and
  `french_flag -> Fre_flag / Fre_flag`. The stage flags of S2L1, S2L1_2,
  S3L1_1, S4L1_1, S5L1_1, S5L1_5, S5L1_7 and S6L1_2 wave. Each MDA has 48
  morphed vertices of the single SMO object, 12 frames and a 367 ms .MA
  [C, data].
- `unit\joan_hi.mda` (speech lip-sync for `0x4D1BE0`) is named by no MORPH
  row, no data file and no exe string, so it has no shipped user [S].
- Port: `internal/engine/render_morph.go` matches the row on the SMO file
  name [H].

## 3. Crossbow bolt in the hand (`0x7C7AB0` case 0x30 / 0x32)

- At the end of SHTLOAD a non-hero unit whose slot B type `+0x50 == 0xC`
  (crossbow) calls the slot A item's vtable `+0x18(3)` and
  `0x50A9E0(slotA, 1)`, then requests SHTLOAD2 (0x32) [C]. The controlled
  hero returns earlier (`0x50D0D0`), so the hero never loads a crossbow.
  `0x50A9E0` has no other caller [C].
- Item vtable `0x9D3D78` (base items, `0x416A50`): slot `+0x18` is a jump
  stub at `0x4029E1` to `0x4F1760`, SetLevel, read from the image bytes
  (`dq.py f` on a stub address falls through to the thunk before it; the raw
  bytes are authoritative) [C]. The level model is
  `0x4A3F20(level)`: level 0 or an empty entry gives the base model `T+6`,
  level L gives `T+0x73+4L` [C]. For ItemClass 6 (WEAPON), `0x4A0160`
  stores the ModelLevel count at `T+0x62` and the ModelName lines in file
  order at `T+0x77+4i` [C]. So SHTLOAD's `SetLevel(1)` uses the first
  ModelName (ARROW: `arrow01.smo`, not `arrow01_hold.smo`), and the
  crossbow load `SetLevel(3)` uses the third (CROSSBOW_ARROW:
  `crossbow_arrow_loaded.smo`).
- `0x50A9E0(item, 0/1)` attaches the item to bone tag 2 / 3. Tags are the
  global bone-name registry (`0x5BA8B0`, `bonetree.cpp`), fed first by the
  10-entry table `0x9F7488` {tag, name[0x34]}: 1 `bip01 head`, 2
  `bip01 R Hand`, 3 `bip01 L Hand`, 4 `bip01 Pelvis`, 5 `cannon`, 6
  `box07`, 7 `cylinder01`, 8 `box01`, 9 `box05`, 10 `box07` (read from the
  image) [C]. Skeleton bones carry the tag of their name (`0x5B9AF0`), and
  `0x5BA160(tag)` finds the bone [C]. The loaded bolt therefore sits on the
  left hand, which holds the crossbow.

## 4. Shop stock and the unique registry

- `0x4697C0` (from `shop_set_sell_item_list` `0x654E30`) builds the stock
  from the shop list (`0x469E60`, entries of 0xE bytes: type id, `+2`,
  `+6` quantity, `+10`). It skips an entry when the type has UniqueItem
  (`+0x25B`) and `0x472740(type)` is true [C].
- `0x4699F0` (restock, from `0x469710`) applies the same filter. When
  `+0x81` (regen allowed) is set or shop kind `+0x8D == 0`, and every
  3,600,000 ms of the step `DAT_00A500BE`, the quantity becomes
  `round(list / 2) + remaining`, capped at the list value. -1 means
  unlimited [C].
- Buying does not register a unique (no buy-screen caller of `0x495F40`,
  i48 4) [S].
- Port: `shopSkipsUnique` in `internal/engine/screens.go`. The port rebuilds
  the stock at each opening, so it also filters at each opening [H].

## 5. Gamma ramp on the whole screen

- `0x602CD0` is `IDirect3DDevice8::SetGammaRamp`, a device state. It is set
  from CONFIG at start-up (`0x748B10`) and changed live by the video page
  (`0x74A700`) and the thunder flash (i47 9.5). Every presented frame goes
  through it: front end, loading screen, credits and the mission with its
  HUD [C].
- The port already ramped the mission HUD: the 2-D batch is flushed into the
  ramp target before the ramp pass (confirmed by capture). The front-end
  canvas now flushes through the same pass, with the CONFIG ramp read every
  frame.
- Movies (mode 14) use their own batch and are not ramped [H, left].

## 6. Frame pacing of the original loop (`0x499960`)

- dt is the difference of two `timeGetTime()` readings taken at the top of
  consecutive frames. It is in whole milliseconds, with no
  `timeBeginPeriod`. It is compared unsigned, so a wrapped value becomes
  1000, and it is clamped to 1000. It is 33 under the capture flag
  `DAT_00A3A30C` [C, i5, g2].
- The game step is `ftol(dt * speed)` [C].
- There is no smoothing, no minimum step, no fixed sub-step and no catch-up.
  The 500 fps limiter `0x58AA90` sleeps `max(0, 2 - (now - stamp))` ms, and
  `0x58AB10` zeroes its lag, so render, input, update and present run once
  per loop [C].
- The device is full screen (`Windowed = 0`) with PresentationInterval
  IMMEDIATE (`0x5F6C00`). Present never waits for the vertical blank, so the
  measured dt is the time between shown frames [C].
- Port: with vsync off the loop feeds raw whole-ms dt, as the original does.
  With vsync on (a compositor window) the pacer averages over 16 frames,
  pays back the drift and lets stalls pass through. This is port-side [H].
- Measured windowed run, S1L1 at 120 Hz, 3998 frames, 2 stalls excluded:
  raw 8.33 ± 3.47 ms, fed 8.33 ± 0.64 ms. The recorded-delta test gives raw
  8.30 ± 2.92 ms, fed 8.32 ± 0.64 ms.

## 7. Save list ties

- `0x4770A0` reads the `*.SAV` files from the last one found down to the
  first and sorts them with `0x5850B0`, which calls the CRT `qsort`
  `0x7B2D55` with comparator `0x477BD0`. The comparator orders by `+0x10C`
  then `+0x108` descending and returns -1 on ties [C].
- `0x7B2D55` is the MSVC qsort [C]:
  - Partitions of 8 or fewer elements go to the shortsort `0x7B2EA9`. Each
    pass moves the first maximum (`cmp > 0`) to the end.
  - Larger partitions swap the middle element to the front. The scan goes up
    while `cmp(x, pivot) <= 0` and down while `cmp(x, pivot) >= 0`, swaps,
    then swaps the pivot into place.
  - It pushes the larger side and loops on the smaller.
- Three ties come out B C A. The port runs the same algorithm (`msvcQsort`).

## 8. Other open items

- RTS camera pass `0x452D20` (camera slot 4): CanTransparent items whose
  bounding sphere lies in the view volume between camera distances
  `+0x44` (near, 4.0 from `0x5634E0` -> `0x613CA0`) and `+0x48` are made
  translucent at alpha 0x60 [C]. The writer of camera `+0x48` was not found,
  so the volume's far end is unknown. Not ported.
- The sun lens flare `0x6628A0` is already ported (`internal/rendering/passes.go`).
- Static object glow `0x49C710` (i41 G4) is not ported. The item.res key
  that fills type `+0x1B1..+0x1BE` is not identified. The three
  `DAT_00A69CD8..E0` arguments are a zero vector that many functions read,
  not a colour, so the decal's tint is unknown.
  > 2026-12-12 correction: i50 corrects the two entries above: `+0x48` is the camera's active far clip plane written by 0x6141A0 (RTS far end 8000.0, section 2(a)), and the glow key is `HasLight2d` with a white tint (section 2(b)).
- Movies (mode 14) are not ramped because the port draws them with their own
  batch, outside the scene ramp target. The original presents them through
  the same D3D device, so they should be ramped [H, left].
- Splash and ripple are never fired by the shipped data.
