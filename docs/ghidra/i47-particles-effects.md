# i47 - Particle systems, effect triggers, selection, thunder bolts

Evidence: dq.py decompiles of the addresses named; [C] read in code, [S] strong
inference, [H] guess. Go: internal/rendering/particle_sim.go,
particle_system.go; internal/engine/particles*.go, render_select.go,
render_lightning.go.

## 1. Emitter object and manager

- Emitter object 0xA3 bytes, created by 0x41BAF0 (or 0x41A2A0), initialised by
  0x41A740(this, sys, id, offset*, base*, follow, yaw, delay, dur) [C]:
  start = now + delay (+0x1B), end = now + dur (+0x23, 0 = never), pos = base +
  Rz(yaw) * offset, follow/lock byte +0x2D. Clock is DAT_00A500BA (ms).
- 0x41AB50 steps one emitter: not started before start; ended after end (checked
  before and after the step). An emitter that was not visible in the last frame
  is updated only every `ID * 100 + 10000` ms, with the whole elapsed time as dt
  when it has no end time (lazy catch-up) [C].
- 0x41AB50 -> 0x675E90: each sequence last to first through 0x67F380 (update),
  then 0x67FAF0 (quad draw). System +0x44 is the emitter world position (set by
  0x41B2A0); free-mode particles live in world space [C].

## 2. Sequence (pscript) fields, E offsets

| E off | field | E off | field |
|---|---|---|---|
| +1/+5 | Life min/max | +0x9F | Has_Rotation |
| +9/+0xD | Rate min/max | +0xA0/+0xA4 | Rotation_Speed |
| +0x19.. | velocity (unused by update) | +0xA8 | rotation centre |
| +0x31/+0x3D | Radius | +0xB4 | rotation axis |
| +0x49/+0x55 | Gravity = per-frame velocity noise | +0xE1 | Texture |
| +0x69 | FollowCamera = quad mode | +0x123 | RChange |
| +0x6A | Orientation | +0x124 | Period |
| +0x76 | OriR | +0x128 | Frames |
| +0x7A | Offset | +0x134 | NumParticles |
| +0x86 | TimeDelay (s, x1000 to ms) | +0x138 | Loop |
| +0x8A | SelfRotation, +0x8B axis | +0x13C | IsSmo |
| +0x97/+0x9B | SelfRotSpeed | +0x141 | Model |

- Loop != 0: spawns are counted and the sequence stops at NumParticles (burst).
  Loop 0: continuous, capped by the live count [C 0x67F380].
- Particle update 0x662F60, spawn 0x681070, event walk 0x681B10 [C].

## 3. Events

- Factory 0x677730: SIZE (apply 0x67D9A0), COLOR (0x67DAA0), VELOCITY
  (0x67E210). Events are appended and qsorted (compare 0x681C50) by time [C].
- Linker 0x680F70: next = first later event of the same kind with the fade flag.
- Event times are absolute seconds compared with the particle event timer P+0x10.
  A non-fade event snaps the value; the rate is then set toward a fresh draw of
  the next fade event over (Tnext - T), 0 counting as 1 [C].
- Colour draw: one weight w = rand(256) shared by R, G, B: `(min*w +
  max*(256-w)) >> 8`; alpha randInt(min, max) [C 0x67DAA0].
- Spawn pre-warm uses fmod of the emission time [S].

## 4. RNG

Every particle random draw (0x6810C4 sites, 0x67DAC6, the noise in 0x67F380)
uses the gameplay generator 0xA45FA8, per render frame and only for visible
emitters [C]. The port deliberately does NOT: drawing per frame from the sim
stream would make gameplay depend on frame rate and camera. Particles use a
private stream `rng.New(CosmeticSeed ^ 0x50415254)` stepped in fixed 33 ms
ticks (deviation, documented).

## 5. Triggers

- animscr.res emitter slots: 6 per record, name +0x77 + slot*0x21, start +0x13D,
  end +0x155, offset +0x185, LockType +0x1CD, WeaponType +0x1D3; record
  EmitterFlag +0x75 gates them [C].
  - slots 0/1: action start (0x501190); slot 1 attached to the unit.
  - slots 2/3: weapon emitters (0x4991E0) - not ported.
  - slot 4: on the victim of an unblocked melee hit (0x5048B0).
  - slot 5 of the DEFEND record: on block.
  - slot 0 with TerrainEmitterFlag: footstep dust / water splash via 0x416680 -
    not ported.
- Level-up 0x522C40: flash.txt, 5000 ms, lock 1, attached to the unit [C].
- Weather 0x68A170 (object 0x689CA0): rain.txt at hero + 250 z, snow at hero z
  [C]; ripple.txt (0x68B900) and the shelter gate not ported.
- Stage CreateParticle blocks (.stg, parser 0x551930 from 0x44E5F0) [C]:
  ParticleName, X, Y (+ stage origin), Z, HD (degrees, converted to radians when
  the key is "HD"); spawned through 0x41BAF0(sys, id, zero offset, pos, follow 1,
  yaw, delay 0, dur 0) when the loader's create flag is set. S1L1 has
  WaterfallBottom/WaterfallTop; S7 stages up to 26.

## 6. Light flicker source

- 0x4B0780 (per frame, from 0x4E5FC0) walks the light groups (0x417AD0 count,
  0x41B3F0) and runs 0x4AFD60 on each; the effect comes from the CreateLight
  block keys `ModifyEffect` / `ModifyRate` / `ModifyRange` in the .stg [S: key
  names seen in data next to the parser 0x44E5F0, field mapping not traced].
  Shipped data: 816 blocks with an empty effect, 11 with RANDOM_ATTENUATION.
  Port: not wired (needs the stage light list, which lives in the lighting
  inputs owned elsewhere).

## 7. Selection indicator, thunder bolts

- Selection model as in i39 2.2; the port draws it with the unit root matrix
  [H: node transform taken as identity].
- Thunder bolts: billboard thunder0N (texture\misc) of size tex * s * 0.5, RS
  0x11 (SRCALPHA/ONE, alpha test, no Z) [C i39 2.5]. The flash gamma LG_G is
  applied by the port as a full-screen multiply by 2^(1 - 1/g) [H: the ramp
  formula of 0x602B50 was not read].

## 8. Weighted morph

Users are the .MA morph animations of class 6 decoration actors (flags
Eng_Flag/Fre_flag, grass) [C FACTS g9]. The port has no .MDA/.MA loader and
no decoration morph actor, so animation/morph.go stays uncalled.

## 9. T1 follow-up: RNG placement, triggers, flicker, gamma, morph

Supersedes section 4 and the "not ported" notes of sections 5-8.

### 9.1 Where the particle draws happen [C]

- The manager walk 0x41BC60 runs in the WORLD UPDATE 0x4E5FC0, not in the
  render: mode 9 block, after the world block (0x476BB0 clock, 0x4B0780
  light groups, 0x4AFB20, 0x51E280 units, ..., 0x464740 grass, ..., 0x471620
  script VM, 0x63C650), after 0x68A170(kind 1) / 0x68C2A0 bolt tick /
  0x68A170(kind 2) / 0x68A010, and before the camera 0x5634E0 and physics
  0x6AD660. Gates: speed != 0, sys+0x151 == 0, mode 9, 0x4AEDE0 != 0 and
  (in 0x41BC60) DAT_00A45F3E+0x6E and camera DAT_00A48CCC set.
- Walk order: for c = count .. 1 (last to first); skip empty slots and
  emitters with +0x1A == 2; 0x41AB50 == 0 removes the slot (0x41BBF0,
  array compaction 0x5858C0). Emitter ID (+0x00, used by the lazy period)
  = array count right after the insert (0x5857A0 then 0x417520), so IDs
  repeat after removals.
- One 0x41AB50 per update (= per rendered frame in the original loop).
  dt = DAT_00A500BE (scaled frame ms) / 1000, or now - last for an emitter
  with an end time.
- Visibility inside 0x41AB50 (0x41AD7E..0x41ADD4): visible = 0x5AB470(plane,
  camera, 1) = plane flag +0x10A, 6-plane frustum 0x6159F0 on the plane
  sphere (centre = emitter position, radius 200 from 0x41A930), not
  occluded (0x615ED0), and 0x5AB620 -> 0x5D0480 (plane mesh vertex count
  +0x10 >= 1). Lazy path (every ID*100 + 10000 ms, camera 0, no quads) only
  when NOT visible AND plane+0x90 mesh +0x10 (vertex count) != 0; every
  other emitter takes the full step with the camera. 0x675E90 begins with
  0x5CD2D0 (vertex count = 0) [S: taken to be the plane mesh], so after a
  lazy step the next update is a full step: an emitter out of view
  alternates lazy catch-up / one full step.
- RNG sites: 0x67F380 (noise 3 x 0x5906F0, RChange 0x590540, rate
  0x5906F0), 0x681070 spawn, 0x67D9A0/0x67DAA0/0x67E210 events. The
  0xA45FA8 references inside 0x662F60 (0x663037, 0x66306D) and 0x67FAF0
  (0x68000F) are thiscall math helpers on the RNG object (0x590340 isqrt,
  0x590B00, 0x591960 = 16-bit memset), not draws.

### 9.2 Weather emitters [C 0x68A170]

- Rain (0x68B380), snow (0x68B600) and ripple (0x68B900) are NOT in the
  manager: 0x68A170 steps them with a direct 0x675E90(DAT_00A500B6 / 1000 =
  real frame dt, camera), no lazy path.
- Kind 1 (rain on, 0x41BF10(1)): only with a hero (0x428B70 == 0), hero
  actor +0x2F5 and not sheltered (kind 4 areas, 0x60D5F0): rain emitter at
  hero + 250 z (mount +0x218 + 250 when riding) -> 0x675E90 -> lightning
  roll rand01 > 0.999 -> 0x68C600(rand(2,5)) -> ripple: water box at the
  hero (0x469D10) with byte +2 set restarts it (0x677250) at water z + 0.1,
  else 0x6771C0 stop -> 0x675E90 (ripple). Sheltered: plane hidden
  (0x42CF20(0)). Kind 2 (snow): step only when not sheltered, at hero z.
- 0x68A010: a kind that is off has its planes detached (frozen, not drawn).
- ripple.txt is a copy of the "spiritual" IsSmo cone script; every shipped
  CreateWater has Ripple:0 [H: byte +2 = Ripple], so the ripple never emits.

### 9.3 Terrain dust and water splash [C 0x416680, 0x41B640]

- 0x416680 (hero frame, after the CRITICAL armer, not in RTS): current
  action record with EmitterFlag, TerrainEmitterFlag == 1 and slot 0 name
  != "none" (stricmp) -> 0x41B640(action, actor node, 0, unit).
- 0x41B640 terrain gates: now - unit+0x3A4 < record +0x16D + slot*4
  (EmitterMinSeparateDist, used as ms) -> none; water box at the unit and
  unit z < water z -> none; unit != controlled hero DAT_00A5B9E8 -> none;
  rain or snow on -> none; ground texture 0x560EE0 == "none" -> none.
  Name = slot name + "_" + ("mud" if strstr mud, else "snow" if strstr snow,
  else "other") + ".txt" (FUN_007B1780 = strstr); missing script -> none;
  mount checks (+0x218/46.1 + 0.5 < +0x1FE; +0x212/+0x20E). 0x41A2A0 then
  sets unit+0x3A4 = now. Shipped: RUN, JOAN_RUN, LA_HIRE_RUN,
  JOAN_BACK_SHIFT, LA_HIRE_BACK_SHIFT (walk_s / walk_l, 0..40000 ms, 250
  ms apart, lock 1); only the *_other.txt scripts exist.
- Splash in 0x416680: water box with unit z < water z, box +0x2C >= 2
  (cmpl $2 at 0x416801), 2000 ms since unit+0x3A8: script = box
  +0x20 + count*4 (the LAST ParticleEffect entry), at (x, y, water z + 5),
  0x41BAF0(..., follow 0, yaw 0, delay 1, dur 50). Boxes are filled by
  0x546BF0 (entry +0x24 + count*4, count +0x2C). No shipped CreateWater has
  a ParticleEffect2, so the splash never fires.
- Weapon slots 2/3 (0x501190 -> 0x4991E0): weapon picked by +0x1D5/+0x1D6
  (0 = 0x425D20 unless 0x425D50, 1 = the other hand); two handles per
  weapon item (+0x9A), the oldest is detached (0x41B0D0(0,0)) when both are
  busy; spawn 0x41BAF0(weapon node, script +0x203 + slot*4, offset +0x185 +
  slot*0xC, base weapon +0x56, yaw 0, start, end) then attached to the
  weapon node.

### 9.4 Light groups [C 0x49B970]

- CreateLight float order: +0x18, +0x1C, X +0x0C, Y +0x10, Z +0x14, ATT0
  +0x48, ATT1 +0x4C, ATT2 +0x50, Radius +0x2C; then ModifyEffect keyword
  (0x4B03E0), and Group / ModifyRate / ModifyRange keys until "}".
- With the create flag and Group >= 0: group found by id (0x4B0810, walk
  last to first) or appended (0x4B0640, 0x24 bytes zeroed); record [0] =
  this light's mode (every light overwrites it), the light joins the list
  (0x4B0250); mode 1 sets [3] = ATT1 - Range*ATT1, [4] = ATT1 + Range*ATT1,
  [5] = Rate (0x4AFD20). The flicker value goes to light +0x4C = ATT1.
- 0x4B0780 walks groups last to first: 0x4AFD60 then 0x4B01E0 == 0 removes
  the group (0x4B0700). It is the second call of the world block.

### 9.5 Gamma ramp [C 0x602B50, 0x602CD0, 0x5F6C00]

- 0x602B50(g): renderer +0x2F7 = g clamped (g < 0 -> 0.5, g > 6 -> 6).
- 0x602CD0: for i in 0..255 and channel c: x = 128 * bright(+0x2EF) +
  (i + off_c) * contrast(+0x2F3), x < 0 -> 0; v = 65535 * pow(x / 255,
  1 / gamma(+0x2F7)) clamped to 0..65535; off_c = +0x2FB / +0x2FF / +0x303;
  IDirect3DDevice8 vtable +0x48 (SetGammaRamp).
- Device creation 0x5F6C00: bright 0, contrast 1, gamma 1, offsets R 20,
  G 15, B 7. 0x602CD0 callers: video page 0x748B10 / 0x74A700 (CONFIG
  +0xA8/+0xAC/+0xB0), debug keys 0x52F930, thunder 0x68C440 (flash on,
  gamma = LG_G DAT_00A3CDC8), 0x68C2A0 / 0x68C6C0 / 0x68C840 (restore to
  the saved DAT_00A52717 = renderer +0x2F7). Start-up: the resource load
  0x46F3A0 builds the option menu (0x73BA80, "Loading option_menu_interface"),
  whose video page constructor 0x748B10 applies the CONFIG values
  DAT_00A58060/64/68 (CONFIG +0xA8/+0xAC/+0xB0) via 0x602A50 (brightness,
  outside -1..1 -> -1/1), 0x602AD0 (contrast, < 0 -> 0.5, > 3 -> 3) and
  0x602B50, then 0x602CD0. So the CONFIG ramp (with the device offsets) is
  on from the start; the flash only swaps the gamma. The install's
  CONFIG.DAT holds 0 / 1.44 / 0.85 (a bright table). 0x590B00 (used by
  0x662F60) is a pure clamp of three doubles.

### 9.6 Morph write-out [C 0x5C9120]

- 0x5C9120 (instant weighted set) ends with start +0x48 = end +0x4C = now,
  duration +0x50 = 0. 0x5C8960 calls 0x5CB3D0 (MA, loop 1) first, so an
  .MA-driven morph passes the end test and writes its vertices out on every
  new clock value.
- Decoration models with morph data: Grass01_B / _M / _M_M1.._M7, Grass_C,
  Grass_M (item\Object\Models_Items\Vegetation\Grass*), .MA under anim\;
  frame vertex +0x00 index = SMO vertex index, matched to the object base
  list. The flags' .MDA belong to Normal Terrain Object types (not class 6).
