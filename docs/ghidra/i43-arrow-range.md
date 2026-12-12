# i43 - Arrow range (THROWI DL, RANGE_DISTANCE) and the removal sweep

Question: how far does an arrow from a plain bow (no `RANGE_DISTANCE`, effect 0x10) fly in the original, given that `0x507FC0` rewrites the arrow `DL` as `fold(0x10) * DL / 100`?

## Headline

The DL formula from i33 section 1 point 4 is correct, and a plain bow really does get `DL = 0`. **But the DL test in the sweep `0x4913C0` never removes an arrow.** It measures the distance from the launch point to the item object's stored position (`obj+0x56..+0x5E`). That field is written once at launch (`0x41FF50` inside `0x5133E0`) and is never updated during flight. The physics body moves the model (`obj+0x86`, body at model `+0x5C`), not that field. So the planar length is always 0, `0 <= DL` holds for every DL >= 0, and the arrow is never removed by distance. Arrows (plain bow, premium bow, AI) end only by a hit (body hit flag) or by the lifetime `TL` = 7000 ms. `RANGE_DISTANCE` changes the stored `DL` value and has no effect on flight.

This corrects i33 section 1 point 4 ("A bow without effect 0x10 gives 0, so the arrow is removed on the first sweep outside distance 0") and FACTS line 280 (i33 DL rule) as it applies to the removal outcome. The task premise "only 3 premium bows carry 25/50/75" is also wrong: seven bows and crossbows plus the Bkstar gem carry effect 0x10 (table below).

## Q1 Where is the arrow DL computed, and what is the fold?

**ANSWER.**
- The arrow DL is computed in `0x507FC0`, the throw-record init called from `0x4EA700`. Family 0 (ARW) only:
  - `ecx = shooter+0x1C1` (the equipment object; no null check)
  - `fold = 0x497E10(0x10, shooterRecno)`
  - `rec.DL(+0x36) = fold * rec.DL / 100`: signed `imul`, `cltd`, `idiv 100`, so truncation toward zero.
- There is no default and no `100 +` base. The fold for 0x10 starts at **0**.
- Fold `0x497E10(effect, recno)`, `this = equipment`:
  - Start value: 0 for effects 1-0x12, 0x14, 0x16, 0x17; 100 for 0x13 and 0x15.
  - Effect 0x10 combines compoundly: `c += (c + 100) * v / 100` (integer).
- Sources, in order:
  1. Only if equipment mode `*(short*)equip == 1` (melee set active):
     - weapon slot A (`equip+2`) and weapon slot B (`equip+6`), each skipped if it is the same pointer as the bow slot;
     - then the bow slot `equip+0xA`.
     - No requirement check on any of these.
  2. Always, if `equip+0x12` (the belt/carried container) is non-null: every carried instance whose type has the effect (best level per item type only; ties go to the higher index). It counts only when its `EffectiveRequirement` entries pass (`0x4A42F0`).
- Per-item value comes from `0x4A4200` (this = item type):
  - The type's primary effect `DamageType` (+0x4A) counts when it equals the effect id. The value is then `Damage(+0x4E) + (level - MinLevel(+0x36)) * IncDamage(+0x52)`.
  - Otherwise each `AdditionalEffectType` entry (+0x251 list, count +0x24D, stride 0xC) gives `V + (level - MinLevel) * I`.
  - Bows have no `DamageType` key, so only their `AdditionalEffectType` rows count.
- Equipment mode (`*(short*)equip`) is written only at spawn (`0x4F8550`) and by `0x50C680`:
  - weapon A from unit type +0x171 sets it to 1;
  - a bow from +0x175 sets it to 2 only when it is still 0.
  - So a bow-only unit is in mode 2, and the equipped block (including the bow slot) is skipped; only carried enhancers count.
  - `0x50C680` is reached only through `0x43AB80`, which has no code caller in the dump.

**CONFIDENCE.** [C].

**EVIDENCE.**
- `0x507FC0` disassembly:
  - `0x50808B..0x5080B6`: `push recno; push 0x10; mov ecx,[eax+0x1C1]; call 0x401E29` (thunk to `0x497E10`); `mov edx,[ecx+0x36]; imul eax,edx; cltd; mov ecx,0x64; idiv ecx; mov [edx+0x36],eax`.
  - `0x508069`: `mov ecx,[eax+0x1C1]; call 0x406CC1` (thunk to `0x497580`, returns `equip+0xE`, the ammo slot, used for the arrow item type).
- `0x497E10` initial value:
  - `0x497E28..0x497E3F`: `idx = effect-1`, `movb dl,[0x498383+idx]`, `jmp [0x49837B+dl*4]`.
  - Index bytes at `0x498383`: indices 0x00..0x11 all 0. Index 0xF (effect 0x10) = 0, which jumps to `0x497E46` and sets `local_c = 0`. Indices 0x12 and 0x14 (effects 0x13, 0x15) = 1, which jumps to `0x497E4F` and sets `local_c = 0x64`.
- Mode gate: `0x497E59 movswl (%ecx)`, `jle 0x498151`, `cmp 1`, `jg 0x498151`.
- `0x4974F0(slot)`: mode 1 returns `equip+2` / `+6`; mode 2 returns `+0xA`.
- Slot meanings (`+2` A, `+6` B, `+0xA` bow, `+0xE` ammo, `+0x12` belt) are from i29 (FACTS line 815).
- Spawn `0x4F8550`: `equip = 1` after weapon +0x171; `if (equip == 0) equip = 2` after bow +0x175.
- Item loader `0x4A0160`:
  - `DamageType` maps through `0x4A45F0` to +0x4A, `Damage` to +0x4E, `IncDamage` to +0x52, `MinLevel` to +0x36.
  - `AdditionalEffectType/Value/IncValue` go to the +0x251 list.

## Q2 The removal sweep comparison

**ANSWER.**
- `0x4913C0` runs per frame from `0x4E5FC0`. For each live record with launch stamp `rec+0x14 != 0`, finished flag `rec+0x24 == 0`, item object alive and body present:
  1. `p = obj.pos(+0x56..+0x5E)` (via `0x499930`), then `p.z = 0`.
  2. `d = |p - rec.launch(+0x18..+0x20, z already 0)|` (`0x60CC90` subtract, `D3DXVec3Length`).
  3. If `!(d <= (float)DL)`, remove. This is strict `d > DL`; a NaN also removes.
  4. Otherwise, if `rec+0x26 == 0` and (`body+0x298 != 0` or `stamp + TL < clock`, unsigned), remove.
  5. Otherwise step `0x4FCC00`.
- `rec+0x18` is the launch point.
- `DL = 0` is not special-cased: no "0 = unlimited" rule.
- **The key fact:** `obj+0x56` is the item object's stored position. It is set by `0x41FF50` at launch and has no writer during flight, so `d == 0` for the whole flight.

**CONFIDENCE.**
- [C] for the comparison and the origin.
- [S+] for "obj+0x56 never moves in flight". This rests on an exhaustive text-dump writer search (below). A runtime capture of `obj+0x56` on a flying arrow would make it [C].

**EVIDENCE.**
- Disassembly at `0x4914B7..0x491508`:
  - `mov ecx,[obj]; call 0x404908` (thunk to `0x499930`, which copies `+0x56/+0x5A/+0x5E`);
  - `mov [ebp-0x18],0` (z = 0);
  - `push rec+0x18; call 0x40A010` (thunk to `0x60CC90`);
  - `call [0xA6DDFC]` (length);
  - `fildl [rec+0x36]; fcompp; fnstsw ax; test ah,1; je keep`. C0 set means `DL < d`, which removes.
- TL branch at `0x49151D..0x49154F`: `cmp [rec+0x26],0`, `movswl body+0x298`, `mov ecx,[rec+0x14]; add ecx,[rec+0x32]; cmp ecx,[0xA500BA]; jae keep`.
- Launch `0x5133E0`:
  - `0x41FF50(local_28..20)` sets `obj+0x56` to the launch point;
  - the family-0 case then stores the same point to `rec+0x18..+0x20` with z = 0;
  - `0x6AF370` / `0x6B11A0` start the physics body.
- Writer search for `obj+0x56` (all decompiled functions):
  - Writers of 4-byte `+0x56`: `0x41FF50` (setter); `0x420890` (copy from +0x1A, called from `0x46DC20`); `0x469380`; `0x488AC0`; `0x487960`; `0x6BD4B0`; `0x61Exxx`/`0x61F120`/`0x61DE00` (other classes, zeroing); `0x5AC310`/`0x5AC4B0` (they write `+0x56` of a different, model-side struct).
  - Address-of uses (`obj + 0x56` passed as an argument): `0x54A2C0`, `0x60D5F0`, `0x5AC310`, `0x60CC90`, `0x4991E0`, `matrix_multiply_translation`. All read it as input.
  - Callers of `0x41FF50`: spawn, script builtins (`0x649920`), drop, stage loader (`0x4F3DF0` reads TriggerType/InitState), weapon attach (`0x50AFE0`), and `0x5133E0` itself.
  - The thunk table has no DATA (vtable) reference to `0x41FF50`.
  - None of these is a per-frame body-to-object sync.
- `0x4FCC00` (the step called from the sweep) does nothing for family 0. For family 1 it copies the body velocity into heading and pitch (`0x499FD0`/`0x49AB00`), never into the position.
- Consistency check: every shipped AI bow lacks effect 0x10 (see Q3). If DL were live, all AI archery in the shipped game would vanish one frame after release.

## Q3 Shipped data

**ANSWER.**
- GAMEPLAY.RES THROWI ARW row (from i33, re-confirmed): TL 7000, DL 3000, M 1, MXD 0, MND 0, FC 200, TR 0, AV 0, GL 0, ZE 20.
- Range weapons in `item\item.res` and their effect 0x10 (`AdditionalEffectType RANGE_DISTANCE`, value / inc):

| Code | Type | RANGE_DISTANCE | other |
|---|---|---|---|
| BOW | range | none | Damage 8 (+2/level) |
| ENGLISH_BOW, FRENCH_BOW | range | none | |
| BUR_LONGBOW, bg_longbow, bg_longbow_c, Mer_longbow, mer_longbow_c | range | none | |
| FRENCH_CAP_BOW, ENGLISH_CAP_BOW | range | none | |
| RAPIDFBOW | range | 25 / 0 | RATE_OF_FIRE 20 |
| RECURVEBOW | range | 50 / 0 | RATE_OF_FIRE 40 |
| COMPOUNDBOW | range | 75 / 0 | RATE_OF_FIRE 520 |
| LONGBOW | range | 80 / 0 | RATE_OF_FIRE 25 |
| LONGCBOW | crossbow | 75 / 0 | |
| SENTINELCBOW | crossbow | 15 / 0 | RATE_OF_FIRE 25 |
| DRAGONCBOW | crossbow | 25 / 0 | RATE_OF_FIRE 25 |
| Bkstar (gem) | gemstone | 20 / 5 (MinLevel 7) | |

- The item `Range` key (BOW 10, others 20-70) is read positionally after `Price` into item +0x32. That field is melee reach (`0x49A010`, `0x501190`; FACTS lines 417, 894), not arrow range.

**CONFIDENCE.** [C]. Parsed `item\item.res` read-only; the ARW row matches i33.

## Q4 AI archers

**ANSWER.**
- AI archers have a real equipment object. Spawn `0x4F8550` equips unit-type weapons +0x171/+0x173, bow +0x175 and ammo +0x177.
- Their bows (ENGLISH_BOW, FRENCH_BOW, cap bows, longbow variants) carry no effect 0x10, so `fold = 0` and the stored `DL = 0`.
- This holds even in mode 2 (bow-only), where equipped items are skipped altogether.
- As with the hero, the distance test never fires. AI arrows fly until a hit or `TL` = 7000 ms.

**CONFIDENCE.** [C] for the fold; [S+] for the flight outcome (same basis as Q2).

## Worked examples (ARW DL 3000, TL 7000)

| Shooter | fold | stored DL | removal by distance | actual end |
|---|---|---|---|---|
| Hero, plain BOW, mode 1, no Bkstar carried | 0 | 0 | never (d stays 0, `0 <= 0`) | hit flag or 7000 ms |
| Hero, RAPIDFBOW (+25), mode 1 | 25 | 750 | never | hit flag or 7000 ms |
| Hero, LONGBOW (+80) + Bkstar L7 carried (20) | 80 + 180*20/100 = 116 | 3480 | never | hit flag or 7000 ms |
| AI archer, ENGLISH_BOW | 0 | 0 | never | hit flag or 7000 ms |

## Go spec

- `internal/physics/projectile.go`, the sweep (DL/TL check before the step, `ExactDL`, `stepSwept`, `ExactSweepMs`):
  - Drop the DL distance removal. The original's distance is measured from a position that never leaves the launch point, so the removal never happens.
  - Keep the TL rule: remove when `targetRecno == 0 && (hitFlag || launchStamp + TL < clock)`, otherwise step.
  - `ExactDL`, `stepSwept` and `ExactSweepMs` exist only to make DL 0 kill arrows and should go.
  - If a distance test is kept for documentation, it must compare against the launch point itself (always 0), never against the moving position.
  - The same holds for all families launched through `0x5133E0` (one `0x41FF50` at launch, no flight writer). PROJ/EXPL/STM/STC/CAN DL is therefore also inert [S+].
- `internal/engine/combat_play.go`:
  - `ArrowDistanceLimit` can stay as the 1:1 record value (`fold * DL / 100`, integer, fold from 0), but nothing may remove an arrow by it.
  - In `launchArrow`, remove the `exact` / `pr.ExactDL` wiring.
  - The fold sources in `cb.guarded(s, rules.EnhRange)` should follow Q1:
    - hand slots (excluding the bow-slot pointer) and the bow slot only in equipment mode 1;
    - carried enhancers with requirements always;
    - nothing equipped in mode 2.
- `internal/engine/arrow_dl_test.go`:
  - `TestArrowExactDLZeroSwept` and `TestArrowExactDLFrameIndependent` encode the wrong outcome.
  - Replace them with: a DL-0 arrow from a plain BOW survives past one sweep and dies at TL 7000 ms or on a hit.
  - `TestArrowDistanceLimit` values (fold 116 gives 3480) stay valid as record values.
  - `TestArrowDLLive` should assert that both the hero and AI arrows fly, not their DL.
- Docs to correct later (not edited here): i33 section 1 point 4 and its Go-spec line "For arrows DL = effect0x10 * 3000 / 100" used as a removal limit; FACTS line 280 ("removed on first sweep outside distance 0" is implied by i33); S06 note "only premium bows".

## What would settle the [S+]

A runtime read of the arrow item object's `+0x56..+0x5E` (object from `0x425D20(rec+8)`) on two frames during flight. If it changes, DL is live and plain-bow arrows die on their first move.
