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
