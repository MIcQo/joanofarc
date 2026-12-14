# i71: combat and world residue (GAPS §5.1)

Static research on joan.exe (text dump via `dq.py`, raw x86 via `dis.sh`, shipped data read-only from `data/`).
Every finding is labelled [C] (read from code with constants resolved) or UNDECIDABLE-STATIC (with the
runtime capture that settles it). No Go code or other doc was changed.

Summary of surprises:

- ARW_ATH / ARW_TIME are dead keys: the loader stores them in 0xA3CC40 / 0xA3CC68 and nothing reads either
  global. joan.exe has no stuck-arrow feature. Doc 03 §8 (line 115) and GAPS §4 row 209 describe a feature that does not exist.
- The i14 "tier >= 4 stuck-projectile detach" is a MISSION-item drop. A dead unit of ranking > 3 drops every
  inventory item of ItemClass 15 (MISSION) through 0x512830. 0x4CDA10 then appends a snapshot of the dead
  unit to the battle-state unit list (S+0x283 / S+0x287). There are no projectiles involved.
- The i14 "French-mission special" has nothing to do with missions. It runs on the death of a SIEGE_WEAPON
  (UnitClass 8). If the unit's nation is "French", SMS row 15 "The %1s has been destroyed." is queued with
  the unit's Name. Separately, Special in {CANNON, FAUCONNEAU, CROSSBOW, BOMBARD, TREBUCHET, BATTERING_RAM,
  AUTOBOW} calls 0x511060(1), which swaps the unit to its ModelLevel-1 model (for example broken_cannon.am1).
  The swap runs for every nation.
- PEFF_R is not a hit-particle threshold. It sets the distance between water-wake particle emissions of a
  unit wading in a water box. The threshold is PEFF_R * WalkSpeed (RunSpeed for action 0x0B).
- The default item shape 0x41E850 is item vtable slot +0x7C. The show 0x4227C0 (vtable +0x1C) runs it for
  every item, the flying arrow item included. A flying arrow is therefore a sphere of radius 10 at its origin.
- The 0x54AD90 tree is a BVH over the world nodes, built lazily by 0x44A260 -> 0x548880. Its leaf order is
  produced by an in-place swap-with-last partition. Streaming loads and unloads still go in node-list order.
  Only the 0x429090 candidate lists, such as the sector lookup 0x54A2C0, use the tree order.
- Hidden units keep ticking. The unit loop 0x51E280 and every phase of 0x52C490 test only the world
  (+0x335), the distance class (+0x22) and the ranking (+0x104), never +0x2ED. The hide does destroy the
  unit's models (0x4F07F0 zeroes +0x2F5 / +0x309), so model-dependent sub-steps go dormant.

---

## Q1. 0x41E850 default item shape (arrow-vs-structure test)

**ANSWER [C].** 0x41E850 is the item virtual method at vtable offset +0x7C. Thunk 0x403C01 sits at slot +0x7C
of all nine item vtables: 0x9D388C GATE, 0x9D3AB4 OBSTACLE, 0x9D397C HOUSE, 0x9D3C88 WALL, 0x9D37CC BOX,
0x9D3A18 KEG, 0x9D3D78 (the base item vtable, i49), 0x9D3B50 and 0x9D3BEC. Raw vtable dwords were read at
0x9D3D78+0x7C = 0x9D3DF4 -> 0x403C01 (`jmp 0x41e850`). The only caller is the item show 0x4227C0
(vtable +0x1C; 0x9D3D94 -> thunk 0x408C33 = `jmp 0x4227c0`). The show runs it once per first show,
guarded by item +0x82 == 0, as `(**(code **)(*local_8 + 0x7c))()`. This happens right after vtable +0x10 and
before the physics body is created. The shape is written on the item model (`item+0x86`):

1. ItemType (type row +2, short) in 0x0D..0x12, the arrow and bolt ammo types (ui.ItemTypeArrowMin..AmmoMax):
   `model+0xB8 = 1` (sphere), centre `+0xBC..+0xC4 = (0,0,0)` (DAT_00A69CD8..E0 are 0.0), radius
   `model+0xC8 = 0x41200000 = 10.0`.
2. Every other item: `model+0xB8 = 1`. Centre and radius come from the model definition's geometry object:
   `geo = *(*(item+0x86)) + 0xC`, centre `+0xBC..+0xC4 = geo+0x34..+0x3C`, radius `+0xC8 = geo+0x40`.
3. Then, if the .pro CollisionType `T+0x1E9 != 0`, it overrides the shape: `model+0xB8 = T+0x1E9`. Kind 1
   copies sphere centre and radius from `T+0x1ED..+0x1F9`. Kind 2 copies the box, 6 dwords from `T+0x1FD`
   to `+0xCC`. Kind 3 copies the cylinder, 5 dwords from `T+0x215` to `+0xE4`.

The geometry sphere is the mesh bounding sphere. 0x5B02F0 makes `def+0xC` a 0x69-byte geometry object
(0x5C0EC0) and calls 0x5C4E60. Each model loader (0x5C0EF0 l.122, 0x5C3110 l.164) calls 0x5C51B0, which does
the following:

- `geo+0x28` is the mesh and `mesh+0x10` its vertex count. With 0 vertices the centre is (0,0,0) and the radius 0.
- Otherwise the AABB of all vertices is built (0x60D430 init with vertex 0, 0x60D490 extend). The centre is
  the AABB midpoint (0x60D3A0: `(min+max)*0.5`, 0x9CF77C = 0.5).
- The radius is `sqrt(max_i |v_i - centre|^2)` over all vertices (FUN_007B2344 = sqrt). It is a float
  compare and is not truncated.

Units are model-local, before the model scale.

How the test uses it [C] (0x6A1BB0, sphere case `switch(model+0xB8)`): the centre `+0xBC` is point-transformed
by the model world matrix (0x60EE60 / 0x60EF80). The radius is `+0xC8 * model+0x28` (the model scale). Kind 0
is "no shape" and returns false. In the projectile-vs-item path 0x68DE40 l.151-162 the projectile model is
`param_2[2]`, the arrow item model. That model went through the same show: 0x507FC0 case 0 calls `0x49EA90`,
vtable +0x18 SetLevel(2), vtable +0x1C show. So the arrow itself is a sphere of radius 10 x arrow scale at the
arrow model origin, unless the ammo .pro has a CollisionType.

Other writers of the item shape [C]:

- Box / container content spawns 0x48A1F0 l.110-119 and 0x48BA70 l.50-58 set the mesh-bounds sphere
  (`geo+0x34..+0x40`) on the spawned item, with no ammo special case and no CollisionType.
- The world drop 0x512830 sets `+0xB8 = 0` after placing. Its placement offset reads the shape:
  sphere `-= +0xC8`, box `-= max(|+0xCC|, |+0xD8|)`, cylinder `-= +0xF0`, then `-15.0` (0x9CFC54).
- SetLevel 0x4F1760 saves and restores `+0xB8` and the shape across the model swap (i31 §1.2). A structure
  therefore keeps the sphere computed from the model shown first.

**CONFIDENCE.** [C] for all of the above.

**Go spec.** `engine/destructible.go:275-283` (`arrowZBand = 300`) is wrong in form. Replace it with:

```
structShape(item):
  if pro.CollisionType != 0 -> that shape (sphere +0x1ED.., box +0x1FD.., cylinder +0x215..)
  else if itemType(item) in 0x0D..0x12 -> sphere{centre (0,0,0), r 10.0}
  else -> sphere{centre = AABB midpoint of the level-shown mesh vertices,
                 r = sqrt(max |v - centre|^2)}   // model-local
  world centre = modelWorld * centre; world r = r * modelScale (+0x28)
arrowShape = sphere{origin, 10.0 * arrowScale} (ammo class), unless the ammo .pro has a CollisionType
candidate items (0x68DE40): has model +0x86 and body +0x5C, class not 8..12,
  (0x4A4050(type) != 0 || NeedCollision T+0x1C2 != 0), |dx| <= 1000 && |dy| <= 1000
hit = swept 0x6A1BB0(arrowShape, structShape) over the substep
```

The shape is fixed at first show and survives level changes. The ".pro-only shape would drop arrow hits on
every wall" concern in the Go comment is answered: every item has a shape (the default sphere), so no item is
shape-less.

---

## Q2. ARW_ATH / ARW_TIME stuck arrows

**ANSWER [C]: the feature does not exist in joan.exe.**

- Loader 0x51C680 (GAMEPLAY.RES, section `UNIT` = DAT_009D7A44) l.90-97 stores
  `_DAT_00A3CC40 = atoi(ARW_ATH)` and `_DAT_00A3CC68 = atoi(ARW_TIME)`.
- `xrefs.tsv` shows one WRITE each (0x51C9F8 and 0x51CA24, both inside 0x51C680) and no READ of either
  address. The neighbours 0xA3CC3C, 0xA3CC44, 0xA3CC64 and 0xA3CC6C all have readers, so the dump is not missing
  this region. A grep of the whole decompile for `a3cc40` / `a3cc68` finds only the loader.
- GAMEPLAY.RES l.125-126: `[ARW_ATH]10 //#define MAX_ARROWS_ATTACHED 10` and
  `[ARW_TIME]30000 //#define ARROW_ATTACHED_TIME 30000`. The comments name the intended feature, but the
  shipped exe never consults the values.
- What actually happens to an arrow [C], from the sweep 0x4913C0 over the throw list:
  - The record is removed (0x4EA9C0) when the body is gone (0x6AF310 == 0), when the item is gone
    (0x425D50 != 0) or when `rec+0x24 != 0`.
  - It is also removed when the hit target `rec+0x26 == 0` and either the body hit flag `body+0x298 != 0`
    (set by 0x68DE40 on a unit / item hit, `param_2 + 0xa6` as int*) or `rec+0x14 + TL(rec+0x32) < clock`.
  - It is also removed when the planar distance exceeds DL (FACTS i43).
  - Otherwise the per-frame 0x4FCC00 runs.
  - An arrow that hits a unit disappears on the next sweep. An arrow in the ground stays until TL
    (7000 ms shipped). No arrow model is ever parented to a unit bone. The FACTS search for `+0x298` / 0x4913C0
    agrees (FACTS 289, 923).

**CONFIDENCE.** [C].

**Correction.** `docs/03-game-systems.md:115` "Up to [ARW_ATH]=10 arrows stay attached to a body for
[ARW_TIME]=30000 ms" and `docs/subsystems/S07-world-collision-pathfinding.md:111` describe unused keys.
GAPS §4 row 209 / checklist line 443 should be closed as "dead in the original". The "3000 / 30000"
alternative does not exist; 30000 is the only value, and it is unused.

**Go spec.** Keep `ArwAth` / `ArwTime` parsed and unused (`resources/gameplay.go:143-144`). Do not implement
stuck arrows.

---

## Q3a. 0x511060 and the "French-mission special" (0x7C6240 l.468-484)

**ANSWER [C].** The block runs in the death handler on the normal (non-`+0x114 == 1`) path:

```
T = unitType(V)
if T+2 (UnitClass) == 8 (SIEGE_WEAPON):
    if stricmp(nationRecord(V+2)+0x14, "French") == 0:
        0x6E5700(0x4DD980(T+0xB4), 0, 0)        // SMS ticker
    if T+0x118 (Special) in {4,5,6,9,10,0xB,0xC}:
        V.0x511060(1)                             // ECX = V (dis 0x7C74A4 mov ecx,[ebp-4])
```

- `0x4DD980(name) = 0x5A3090(txr, "SMS", 0xF, name)`, row SMS 15 of `Resource/t_interf.txr` l.313:
  `The %1s has been destroyed.` `T+0xB4` is the unit.res `Name` (0x525080 l.95, 0x28 chars), for example "Cannon".
- The Special codes (h3 §1 line 69, key `Special` per h3 l.311) are 4 CANNON, 5 FAUCONNEAU, 6 CROSSBOW,
  9 BOMBARD, 10 TREBUCHET, 0xB BATTERING_RAM and 0xC AUTOBOW. The excluded codes are 0 NORMAL, 2 HORSE,
  7 ANIMAL, 8 SEIGE_TOWER, 0xE SPECIAL and 0xD MAIN / others.
- `0x511060(v)` is the unit model-variant swap. No-op when `+0x3C5 == v`; otherwise it does the following:
  - When the type's model resource for v (`T+0x84 + 4v`) differs from the current one and an actor
    exists, it saves the actor transform (`+0x60..+0x74`) and the collision shape (`+0xB8` and its data).
  - It unlinks the body, detaches the weapon models and destroys the old actor.
  - It sets `+0x3C5 = v` and builds the new actor from `T+0x84[v]` with anim `T+0x90[v]` and morphs.
  - It restores the transform and shape and re-links the body.
  - If the anim group changed it restarts the current action, or action 1 when the new group lacks it.
  - It re-attaches the weapon models.
- unit.res `ModelLevel` (`T+0x74`) lists the variants, for example CANNON `ModelLevel 1`,
  `ModelName broken_cannon.am1`, `AnimationName BROKEN_CANNON` (data/unit/unit.res l.375-377). So variant 1
  is the wreck model.

**CONFIDENCE.** [C]. Labels taken from shipped data.

**Correction to i14 §Q1.8 item 8.** It is not a mission check, and the "French" test gates only the SMS; the
model swap runs for every nation.

**Go spec (`onDeath`).** When `UnitClass == SIEGE_WEAPON`:

1. If the victim's nation name equals "French" (case-insensitive, FUN_007C07B0 = stricmp), push SMS
   `"The " + Name + " has been destroyed."` (txr row SMS 15, kind 0).
2. If Special is one of the seven codes and the type has ModelLevel >= 1, switch the unit's model to
   ModelName[1] / AnimationName[1], keeping its pose and collision shape.

This happens before the ragdoll impulse and the DIE request.

## Q3b. Tier >= 4 block and 0x4CDA10 (0x7C6240 l.106-152)

**ANSWER [C].**

```
if V+0x104 (ranking) > 3:                          // dis 0x7C62F4 cmp [eax+0x104],3 ; jle skip
    if equipment V+0x1C1 != 0:
        for list in (equip+0x16, equip+0x1A):     // the two inventory containers (ECX = list, dis 0x7C632D)
            for i = count(0x417AD0) .. 1:
                if slot i used (0x457F60 == 0):
                    e = entry(0x457E90(i))        // e[0] item type id, e[1] qty, e[2] level, +6/+0xA/+0xE extra
                    if itemTypeRow(e[0])[0] == 0xF (ItemClass MISSION):
                        it = V.0x512830(e[0], e[2], e[1], e+6, e+0xA, e+0xE)   // drop into the world
                        if it && item model && V+0x114 in {1,-2}: 0x42CF20(0)
                        list.0x458430(e[0], 0)    // remove all entries of that type
    0xA58FA7.0x4CDA10(V)                           // dis 0x7C656F mov ecx,0xA58FA7; runs even without equipment
```

- 0x512830 drops item `id` at the unit's side. It makes up to 10 tries (`local_74 = 10`) at offset
  `x = -(type side radius by +0x1C3 kind) - item shape radius - 15.0`, rotated by `rand(360)` degrees
  (0x590540(0x168) x 0x9CF884) about the unit. It keeps the first spot with a walk polygon (0x6AE8E0),
  where z = polygon height + 0.2 (0x9CFBB4). If all ten fail, the item is deleted (0x49F370). The dropped
  item gets a 0x52 record (0x456CD0 with the entry's level / qty / extra), item `+0xB8 = 0`, and the nation
  and region of the unit.
- 0x4CDA10 (this = battle state S = 0xA58FA7) appends a new 0x4B4-byte unit record (ctor 0x4155E0) to
  `S+0x283` (count `S+0x287`), filled by 0x4C96F0. It copies the names `+0x3D` / `+0xC1`, ranking `+0x104`,
  `+0x108/+0x10A`, `+0x31`, 0x53 bytes at `+0x11C`, `+0x16F..`, `+0x1AA`, the equipment `+0x1C1`
  (0x497A10) and `+0x3C5`, plus `+0x1B0` (kills), `+0x1B9` and `+0x1BB`. This is the Sec4 "unit elem 0x47DBE0"
  list (FACTS 460, 0 in all samples). The only other caller is 0x64F320 (script path).

**CONFIDENCE.** [C] for the code. The consumer of the S+0x283 list was not traced in this pass.

**Correction to i14 §Q1.6.** No stuck projectiles. The ranking > 3 death drops the MISSION-class inventory
items and records the dead unit in the battle-state list. The equipment pointer is not gated by
`+0x16`/`+0x1A` for 0x4CDA10.

**Go spec.** On the death of a unit with Ranking > 3, iterate both inventory containers from the last slot to
the first. For each used slot whose item class is MISSION, spawn the item with the 0x512830 placement and
remove every entry of that item type from the container. Then append a copy of the unit to the battle-state
dead-unit list, which the save writes in Sec4 if Go mirrors it.

## Q3c. THROW / THROWN (0x75D540, action 0x3A)

**ANSWER [C].** Already settled by FACTS 1515 (gaps5): none of the call sites of 0x501190 passes 0x3A, and
nothing writes `+0x215 = 0x3A`. Re-checked here:

- The variable-argument call sites are 0x4343E0, 0x432D30 and 0x430480 (constants 0x15 / 0x16 in
  temporaries), 0x508B90 (1 / 0x68), 0x42D980 (1), 0x437ED0 (gait 1/10/0xB/0x2F/0x43/0x44/0x46), 0x4F2190
  (0x54 / 0x56), current-action restarts (0x4BF5F0, 0x657670, 0x65F160) and order 22 0x4C2680
  (`action = order+0x22 + 0x6B`).
- Order 22 is posted with constant operands 0xB, 0xD and 1 (0x535640 l.35/41, 0x545590 l.79, 0x5335E0 l.18,
  giving actions 0x76 / 0x78 / 0x6C). The operand of `0x4BAC60` param_4 becomes `+0x22` (0x4BAC60 l.55).
- The script ACTION statement 0x661060 (token 0x143) can post any order with script operands. 0x3A would
  need order 22 with operand -49. That is data, not code (see the watchpoint below).

THROWN victim (unreachable, recorded for completeness), dis 0x75EC02-0x75ECC3:

- `h = attacker.heading()`: 0x4FF850 with ECX = `[ebp-0x84]`, the attacker unit from event `+0xE`.
- `victim.heading = h + pi` (0x9CF9D0) and `victim.desiredDeg = h/0.017453292 + 180.0` (0x9CFA10).
- `victim.xy = attacker.feet.xy + dir(h) * 60.0` (0x9CF9CC; dir from 0x576120 / 0x576240(h), components
  0x406E0B / 0x40880A). The victim z is kept.
- `0x501190(0x3B)`.

So the heading owner is the attacker: the victim is thrown 60 units in front of the attacker and faces it.

**CONFIDENCE.** [C] code. The script-data residual is UNDECIDABLE-STATIC. To settle it, break at 0x4C2680
with `[ecx+0x22] == -49` across all missions, or scan the compiled .sce ACTION nodes for order type 22 with
operand -49.

**Go spec.** No THROW / THROWN in Go is correct for shipped data.

## Q3d. PEFF_R at 0x501190 (~l.1046)

**ANSWER [C].** This is the water-wake emitter in the action request 0x501190, dis 0x5031F0-0x503629:

```
if unit dead (0x42D0E0) || 0x508AB0() != 0: skip
box = waterList(0xA527C8).0x469D10(&unit.pos, margin 0)     // rect x [+4,+0x10], y [+8,+0x14] inclusive
if box == 0 || !(unit.z(+0x16) < box.z(+0xC)):  unit+0x390 = 0; skip      // strict
speed = (action == 0x0B) ? T+0xA0 (RunSpeed) : T+0x9C (WalkSpeed)        // raw unit.res floats
thr = (float)(int16)PEFF_R(0xA3CCC8, movswl) * speed                     // shipped 7 -> 21 / 35
emit = box.id(+0) != unit+0x390
       || |unit.pos - unit+0x394| >= thr || action == 0x1A || action == 0x18   // 3-D length, float
if emit:
    n = box+0x2C; if n > 1: n -= 1                  // the last entry is the 0x416680 splash
    for i in 0..n-1: 0x41BAF0(actor+0x18 node, sys(box+0x24+4i)+0x24,
                              offset (unit.x, unit.y, box.z), base zero, follow 0, yaw 0, delay 1, dur 50)
    unit+0x394..+0x39C = unit.pos
unit+0x390 = box.id
```

The literal compare at 0x503305 is `fcomps [thr]; test ah,1; je emit`, so the code emits when
`length >= thr`. Comment in GAMEPLAY.RES l.189: `#define PARTICLE_EFFECT_RATIO 10`; the shipped value is 7.

**CONFIDENCE.** [C]. 0x508AB0 is settled [C] in `i72-ui-render-ai-audio-residue.md` §7a: the idle-family
action test (unit +0x215 in {1..6, 8, 0x43, 0x59, 0x5A}).

**Correction.** FACTS 397 / i33 "hit particle threshold factor" is wrong. The compared quantity is the 3-D
distance from the last wake-emission position `unit+0x394`, against PEFF_R x Walk/RunSpeed.

## Q3e. Aim assist 0x42C260 / 0x42C830 (AIM_R / AIM_MXD / AIM_HA)

**ANSWER [C].** Keys (0x454090, section CHARMOVE, floats): AIM_R -> `0xA3373C` = 25.0, AIM_MXD -> `0xA33758`
= 2500.0, AIM_HA -> `0xA33754` = 60.0 (GAMEPLAY.RES l.244-246). Also `X = _DAT_00A336AC = atan(1.0) * 4.0`
(0x42CF70: FUN_007B2184 = FLD1/FPATAN atan per g4, x 0x9CF788 double 4.0) = pi.

The aim per-frame 0x42AD50 l.137-141 runs this when `ctl+0xB9 == 0` (no manual look):
`t = 0x42C260(); 0x42C7C0(t); 0x42C830()`.

0x42C260 (pick), on ctl `this`:

```
best = AIM_MXD; pick = 0
pose = cameraSlot(1) (0x563C80(1) -> 0x423FE0): h = pose[4], v = pose[5], roll = pose[6], eye = pose[1..3]
wrap h into [B1*k - pi, B1*k + pi] by +-2pi steps (k = 0.017453292, B1 = ctl+0xB1 deg)
dh = |h/k - B1|, dv = |v/k - B5|                 // degrees, fabs 0x427D60
if (ctl+0x10 == 3 (FPS) || dh <= AIM_HA) && dv <= AIM_HA:
    f = row 2 of yawPitchRoll(h, v, roll) (0x60BD00, 0x60C220 = m[0x20..0x28])
    for rec = count .. 1:
        u = unit(rec); skip if none, rec == hero, not a valid target (0x5094D0), dead (0x42D0E0),
             Special == 2 (HORSE) or 7 (ANIMAL)
        p = u.feet (0x4FEDB0); p.z += Height(T+0x109, int16) * 0.5
        d = p - eye
        perp = sqrt(|d|^2 - pow(d.f, 2.0) / |f|^2)
        L = |d|
        if perp <= L / 100.0 + AIM_R && L < best: pick = rec; best = L
return pick
```

Ties go to the higher recno, because of the descending scan and the strict `<`.

0x42C830 (keep lock `ctl+0xBB`): if the 3-D feet-to-feet distance `> AIM_MXD`, or after the same h-wrap
`(not FPS && dh > AIM_HA) || dv > AIM_HA`, then `ctl+0xBB = 0`, `hero+0x2DB = 0`. Otherwise the camera pose
is re-applied (0x423F40).

**CONFIDENCE.** [C]. Constants: 0x9CF884 = 0.017453292, 0x9CF794 = 2.0, 0x9CF9C4 = 100.0, 0x9CF77C = 0.5.

**Go spec.** Implement it exactly as above. The cone is the cylinder-cone `perp <= L/100 + 25` (a radius of
25 units that grows by 1 per 100 units of range), not an angular cone. AIM_HA gates only the camera-vs-hero
reference angles.

---

## Q4a. 0x54AD90 node tree (build and order)

**ANSWER [C].** World object W (DAT_00A45F3E: node list `+0x7A`, count `+0x72`, tree root `+0x7E`,
candidate buffer `+0x82` sized like the node list).

- **Invalidation:** 0x54A040 frees the tree (0x427930(3)) and sets `+0x7E = 0`. It is called when nodes are
  added (0x547BF0) and by 0x5482C0.
- **Lazy build** 0x44A260 (called first by every 0x429090 query): if `+0x7E == 0 && count > 0`:
  - Copy the node pointers to the temp array A (DAT_00A3CE04).
  - Allocate `2n-1` tree nodes of 0x38 bytes (ctor 0x54AA90: parent 0, left 0, right 0, axis 3, `+0x34` 0).
  - Build `root = 0x548880(0, 0, n)` with the bump allocator DAT_00A3CE0C.
- **0x548880(parent, a, b)**, recursive, over `A[a..b)`:
  - `box` = union of `A[i]+8` (node boxes, 6 floats, 0x60D030).
  - `cbox` = AABB of the node box centres (0x60D3A0 midpoints, 0x60D430 / 0x60D490).
  - `ext = cbox.max - cbox.min`; `axis = (ext.x < ext.y || ext.x < ext.z) ? (ext.y < ext.z ? 2 : 1) : 0`.
  - The tree node gets `+0xC = axis`, `+0x10 = box`, `+0x28 = centre(cbox)`.
  - If `b - a == 1`: the node is a leaf with `+0x34 = A[a]`, and the world node `+4` gets the leaf.
  - Otherwise the split is `m = (a+b)/2` when `ext == 0` on all axes. Else
    `m = a + partition(A[a..b), centre(node box)[axis] < centre(cbox)[axis])`
    (0x5499B0 with comparators 0x549C30 / 0x549DC0 / 0x549F90 on offsets 0 / 4 / 8).
  - Then `left = build(a, m)` (+4) and `right = build(m, b)` (+8), each with child `+0 = node`.
- **Partition 0x5499B0:**
  ```
  i = 0
  while i < n:
      if cmp(A[i]) < 0:
          i++
      else:
          swap(A[i], A[n-1]) (if distinct)
          n--
  return n
  ```
  It is unstable: elements equal to the pivot go right.
- **Query 0x429090(box q, &count)** with ECX = W: builds the tree if needed, sets count = 0, and returns 0 if
  `+0x72 == 0` or `+0x7E == 0`. Otherwise `root.0x54AD90(q, &count, W+0x82)` returns W+0x82. The walk
  0x54AD90 is pre-order: if `node.box` overlaps q (0x60D6B0, inclusive per-axis interval overlap), it emits
  `+0x34` when non-zero, then recurses left, then right.
- **Streaming order:** 0x547630 uses 0x429090 only to mark states (`+0x43`: 0 -> 2 for the load set, 1 -> 3
  for the keep set). The unloads (0x42AC40 on state 1) and the loads (0x4329E0 on state 2) run in node-list
  order (`W+0x7A[0..n)`). Tree order matters only for consumers that take the first match from the
  candidates: the sector lookup 0x54A2C0, the camera / RTS probes (0x445990, 0x427D90 and others), pickup
  0x49DA30, and projectile tests 0x68DE40 / 0x6A8060.

**CONFIDENCE.** [C].

**Go spec.** `engine/node_stream.go:431` should build the BVH once per node set exactly as above (same
partition, same tie rules, float32 maths) and produce candidates by the pre-order overlap walk. For a point
query the "box" is a degenerate box, which 0x54A2C0 passes. The load / unload loops at `node_stream.go:611`
stay in node-list order. Results differ from node-list order only where loaded node boxes overlap (S2-S7).

## Q4b. Hidden units (0x41FCC0) and the per-frame unit update

**ANSWER [C]: hidden units keep ticking.**

- The hide 0x41FCC0 (when `+0x2ED != 0`) does the following:
  - Sets `+0x2ED = 0`.
  - If `+0x345` is set, detaches every model from its scene sector (0x5EFDB0 on the weapons `+0x1BD` /
    `+0x1BF`, `+0x325`, `+0x319`, `+0x2F5`; 0x6891D0 on `+0x331` / `+0x32D`) and sets `+0x345 = 0`.
  - With a node `+0x339`, unlinks the weapon items (0x54F110).
  - Runs **0x4F07F0**, which:
    - unequips and deletes both weapon items (0x50A480, then 0x49F370);
    - frees `+0x325`, `+0x321` and `+0x319`;
    - zeroes `+0x2F5` / `+0x2F1` without freeing them, frees `+0x2F9`, zeroes `+0x305`;
    - frees `+0x309` (the actor model), zeroes `+0x30D`, and calls 0x527690(+0x3C5);
    - frees the label `+0x31D`.
  - It leaves `+0x335` (the world), orders, AI state and position untouched.
- The frame loop 0x4E5FC0 calls 0x51E280 (inside the speed gate, FACTS 1314). 0x51E280 loops over every
  recno and keeps units with `+0x335 == DAT_00A45F3E`.
  - It writes the distance class `+0x22 = 0x508880()`: 1 is the hero or `d^2 <= 4e6`, 2 is `<= 1.6e7`,
    3 is `<= 6.4e7`, 4 is beyond, with the reference point being the hero or the RTS camera.
  - Class 1 runs the phases `0x52C490(0)` and `(1)` every frame.
  - Classes 2 and >2 run round-robin with budgets `+0x58` / `+0x5A` computed from frame timing
    (0x45E7F0, __ftol).
  - The later round-robin loops (cursors `+0x44..+0x4A`, budgets `+0x5C..`) run phases 2 (orders 0x4BAF80)
    and 3 (AI think 0x49D810), split by class and ranking `+0x104`.
- No `+0x2ED` read exists in 0x51E280, 0x52C490, 0x52DAA0, 0x7C7AB0, 0x4F2190, 0x49D810, 0x4BAF80,
  0x518B90, 0x4FA0F0, 0x4655A0 or 0x416680 (grep count 0 each).
- All readers of `+0x2ED` in the exe: 0x41FCC0, 0x442820, 0x461F10, 0x47E300 (writers / reset); 0x4FEE60
  (re-show on the position commit); 0x49A010 (reach); 0x5048B0 (melee hit); 0x5051E0 (arrow hit); 0x505820
  (interact); 0x428600 (switch / gate unit check, callers 0x479270 / 0x48CAF0); 0x50CBC0 and 0x65C2E0
  (script setters). Not one of them is in the update path. 0x6E3A90 reads a different object's `+0x2ED`.
- In practice a hidden unit still runs its AI think, orders, action requests, path following and the heading
  turner, because 0x52C490 phase 1 still calls 0x7C7AB0, 0x4F2190 and 0x52DAA0. Every sub-step that needs the
  actor goes dormant because `+0x2F5 == 0`: the body velocity at 0x52DAA0 l.171/323/354/450, the BAT_TRK
  sound, the clip-end machine at 0x7C7AB0 l.601, and the pickup 0x49DA30, which also needs node `+0x43 != 0`.
  Units on unloaded nodes are normally class 4 (> 8000 from the hero, since streaming loads within 8000 of the
  pivot, FACTS 1458), so they are ticked in the budgeted round-robin, not every frame.

**CONFIDENCE.** [C] that nothing skips on `+0x2ED`. How far a modelless unit actually moves (the
`+0x2F5 == 0` branches of 0x52DAA0 / 0x4F0B50, which FACTS 1471 says re-create a missing body only when the
model exists) is UNDECIDABLE-STATIC from this pass. To settle it, hide a walking AI unit by unloading its node
and log `+0x0E/+0x12` and `+0x215` every 100 ms for 10 s (watchpoint on unit `+0x0E` write while
`+0x2ED == 0`).

**Go spec.** `parkActor` (`engine/node_stream.go:611` area) should keep the parked unit in the AI / order /
action tick, at the class-4 round-robin cadence, while dropping the model-dependent parts: no body
displacement, no clip events, no pickups, no hit / reach / interact eligibility. Weapon items of a hidden
unit are deleted by the hide and recreated by the show 0x442820. That is a real state change Go should
mirror if items are tracked.

---

## FACTS lines

- [C] item default shape 0x41E850 = item vtable slot +0x7C (thunk 0x403C01 in all 9 item vtables), called only by the first show 0x4227C0 (vtable +0x1C, item +0x82 guard) before the body: ItemType 0x0D..0x12 (ammo) -> sphere centre (0,0,0) r 10.0 (0x41200000); else sphere centre/radius = model def geometry (+0xC) +0x34..+0x40 = mesh AABB midpoint and sqrt(max |v - c|^2) (0x5C51B0); then .pro CollisionType T+0x1E9 overrides (1 sphere +0x1ED, 2 box +0x1FD -> +0xCC, 3 cylinder +0x215 -> +0xE4); 0x6A1BB0 uses world(centre) and r * model +0x28; flying arrows (0x507FC0 shows the ammo item) are r 10 spheres | 0x41E850,0x4227C0,0x5C51B0,0x6A1BB0,0x507FC0 | C | i71#Q1
- [C] box content spawns 0x48A1F0 / 0x48BA70 give the spawned item the mesh-bounds sphere (no ammo case, no CollisionType); SetLevel keeps the first-show shape | 0x48A1F0,0x48BA70,0x4F1760 | C | i71#Q1
- [C] ARW_ATH / ARW_TIME are dead: 0x51C680 writes 0xA3CC40 / 0xA3CC68 and no code reads them; no stuck-arrow feature exists (arrow hitting a unit is removed by the sweep 0x4913C0 via body +0x298; ground arrows live until TL); doc 03 §8 / S07:111 are wrong | 0x51C680,0x4913C0 | C | i71#Q2
- [C] death 0x7C6240 ranking > 3 block: for both inventory containers (equip +0x16, +0x1A) every ItemClass 15 (MISSION) entry is dropped by V.0x512830(id, level, qty, ...) (10 tries, rand(360) around the unit, 15.0 + shape radius out, z = polygon + 0.2) and removed (0x458430); then 0xA58FA7.0x4CDA10(V) appends a 0x4B4 copy of V (0x4C96F0) to battle state S+0x283/+0x287; not stuck projectiles (corrects i14 Q1.6) | 0x7C6240,0x512830,0x4CDA10,0x4C96F0 | C | i71#Q3b
- [C] death 0x7C6240 siege block: UnitClass 8 -> if nation name stricmp "French" SMS row 15 "The %1s has been destroyed." with T+0xB4 Name (0x4DD980 -> 0x6E5700); Special in {4,5,6,9,10,0xB,0xC} -> V.0x511060(1) = model variant swap to unit.res ModelLevel 1 (e.g. broken_cannon.am1), any nation (corrects i14 Q1.8 "French-mission") | 0x7C6240,0x511060,0x4DD980 | C | i71#Q3a
- [C] 0x511060(v): no-op if +0x3C5 == v; if T+0x84[v] differs: save actor transform +0x60..+0x74 and shape +0xB8.., unlink body, destroy actor, build new actor from T+0x84[v] / anim T+0x90[v] with morphs, restore transform / shape / body, restart the action (or action 1 if missing), re-attach weapon models | 0x511060 | C | i71#Q3a
- [C] THROWN (unreachable) heading owner = attacker: victim heading = attacker heading + pi, desired deg = h/k + 180, victim xy = attacker feet + dir(h) * 60.0, z kept (dis 0x75EC02-0x75ECC3); order 22 operands in code are 0xB / 0xD / 1 only | 0x75D540,0x4C2680 | C | i71#Q3c
- [C] PEFF_R (0xA3CCC8, int16) is the water-wake spacing in 0x501190: unit in water box (0x469D10, z < box z strict); emit when box id != unit+0x390, or 3-D |pos - unit+0x394| >= PEFF_R * (action 0xB ? RunSpeed T+0xA0 : WalkSpeed T+0x9C), or action 0x1A / 0x18; emits box ParticleEffect entries 0..n-2 (all if n == 1) at (x, y, water z), follow 0, delay 1, dur 50; corrects i33 "hit particle" | 0x501190,0x469D10 | C | i71#Q3d
- [C] aim pick 0x42C260: camera slot 1 h wrapped within pi (4*atan(1)) of ctl+0xB1; gate (FPS ctl+0x10 == 3 || |h/k - B1| <= AIM_HA) && |v/k - B5| <= AIM_HA; candidates hostile (0x5094D0), alive, Special not 2/7, aim point feet + Height*0.5; perp = sqrt(|d|^2 - (d.f)^2/|f|^2) from the camera eye; accept perp <= |d|/100 + AIM_R and |d| < best (start AIM_MXD 2500), recno descending, strict; lock drop 0x42C830 when feet distance > AIM_MXD or angle gate fails | 0x42C260,0x42C830,0x42CF70 | C | i71#Q3e
- [C] world node BVH: 0x44A260 builds lazily (W+0x7E == 0) 2n-1 nodes of 0x38 via 0x548880: box = union of node boxes, split axis = longest extent of the centre AABB (ties x > y > z), pivot = centre-AABB midpoint, in-place swap-with-last partition 0x5499B0 (< goes left), all-equal -> (a+b)/2; leaves +0x34 = world node; 0x54A040 invalidates on node add (0x547BF0); query 0x429090 = pre-order inclusive-overlap walk 0x54AD90 into W+0x82 | 0x44A260,0x548880,0x5499B0,0x54AD90,0x429090 | C | i71#Q4a
- [C] stream 0x547630 marks states through 0x429090 but unloads (0x42AC40) and loads (0x4329E0) in node-list order | 0x547630 | C | i71#Q4a
- [C] hidden units keep ticking: 0x51E280 filters only +0x335 == world and distance class +0x22 (plus ranking +0x104 in the phase-2/3 loops), and 0x52C490 phases 0-3 never read +0x2ED; the hide 0x41FCC0 -> 0x4F07F0 deletes both weapon items and the actor (+0x309 freed, +0x2F5 / +0x2F1 zeroed), so model-dependent sub-steps go dormant | 0x51E280,0x52C490,0x41FCC0,0x4F07F0 | C | i71#Q4b
