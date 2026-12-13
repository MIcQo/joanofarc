# i58 - mission-1 playtest questions (floating XP, combo widget, overhead bars, arrows, navmesh radius, task builtins, root motion, ranking, lightning, knock-back)

Sources: text dump (`dq.py f/x/s/c`), raw disassembly (`dis.sh`), lldb reads of the image for constants not in `consts.tsv`, and the shipped `Resource/INTERFAC.SET` and `item/item.res` (read-only). Coordinates are for the fixed 1024x768 virtual screen (`W = DAT_00A4885C`, `H = DAT_00A48860`). Times are real milliseconds from the clock `DAT_00A500BA`. "Per frame" means per rendered frame (about 500 fps in the original).

Corrections to earlier reports are flagged **CORRECTS**.

---

## Q1. Floating +XP (`0x6FE520` push, `0x6FE660` draw)

**ANSWER.** The +XP number is not a world-space float. It is a HUD odometer in the bottom-right corner. It has a sliding "EXP" label (`EXPTEXT`/`EXPTEXT2`) and big digit sprites `E<d>_<k>` from table `MGEXP`, and it runs a 5-state animation. Gains are queued (up to 9) and shown one at a time.

**CONFIDENCE.** [C] for storage, state machine, positions, constants and sprite names. [S] that atlas `hud+0x14` is `MGEXP`: i32 already showed this for the level-up banner, and every sprite named here exists only in `MGEXP`.

**EVIDENCE.**
- Caller: `0x5229A0` l.49 `if (*unit == DAT_00A5B9E8) 0x6FE520(amount)`, with ECX = `0xA4D618` (main HUD object, dis `0x522B08`). The other caller is the debug key handler `0x52F930` case 0x6C: `0x6FE520(rand(10000))`.
- Storage in the HUD object `0xA4D618`:
  - `+0xBE` i16 queue count;
  - `+0x3C + 4i` target value;
  - `+0x60 + i` digit count = `strlen(0x58FCA0(v, 4))`. Mode 4 is plain decimal with no commas (`0x58FCA0`: commas only when mode != 4);
  - `+0x69 + 4i` displayed value;
  - `+0x8D + i` state byte;
  - `+0x96 + 4i` state timer;
  - `+0xBA` label timer;
  - `+0xC0` enable byte (1 from init `0x6F94F0` and reset `0x707DF0`).
- Push `0x6FE520(v)`: only if count < 9 (the 10th and later pushes are dropped). If count == 0, `+0xBA = clock`. Then append `{v, len, shown 0, state 0, timer 0}`, set `+0xC0 = 1`, count++.
- Draw `0x6FE660` is called from the main HUD `0x6F9B60` l.576, after PLVLBAR and before the level banner `0x6FFED0` and the combo widget `0x702740`. It is skipped when `DAT_00A5B9F8 == 4` (RTS), count == 0, or `+0xC0 == 0`. Only queue slot 0 animates (`for (i = 0; i < 1; ...)`). Every sprite is drawn with `0x633500(..., layer 9, atlas hud+0x14, colour, RS 3, ci 0, ai 2, fi 1, ...)`.
- Label (dis `0x6FE6A4..0x6FE85A`):
  - `t = min(clock - +0xBA, 200)` (unsigned compare, 0xC8), `f = t / 200.0` (`0x9CFCA0` = 200.0).
  - If slot 0 is in state 0 or 4: if `count == 1 && state == 4` then `f = 1 - t/200` (slide out).
  - `x = ftol(W - (W - (W - 0x7D)) * f) = ftol(W - 125*f)`, `y = H - 0x104 (260)`.
  - The sprite is `EXPTEXT2` when `f == 1.0` exactly (`cmp 0x3F800000`), else `EXPTEXT`.
  - In states 1-3 the label is `EXPTEXT2` at `x = W - 125`.
  - Colour is (255,255,255,255) throughout. The alpha `ftol(t/200*255)` computed at `0x6FE6EF` is stored to `-0x8(%ebp)` and never read (dead code).
- Digits: sprite name = `"E"` (`0x9CFC2C`) + digit + `"_"` (`0x9CF774`) + `"1"`/`"2"`/`"3"` (`0x9D8DE4`/`0x9D8DE0`/`0x9D8DD0`). Digit i (0 = least significant) is drawn at `x = W - 0x50 - 0x50*i`, `y = H - 0x140 (320)`.
  - Data, `INTERFAC.SET`, table `mgexp`: `e0_1..e9_3` are 80x52; `exptext` and `exptext2` are 124x32; `exptext1` and `exptext3` exist but are unused here.
- State machine for slot 0:
  - **0, odometer roll, sprite `_1`:** for i = 0..len-1, draw `E<digit_i(shown)>_1`. At the first i where `digit_i(shown) != digit_i(target)`:
    - `shown += 10^i` if `target_i - shown_i < 2` (signed, so negative differences add 10^i and carry), else `shown += 2*10^i`;
    - then **break**: higher digits are not drawn this frame.
    - When every digit matches through the last one, state = 1.
    - The `while` loop before the draw loop computes a start digit that is never used (dead code).
    - Colour alpha `ftol(255 - 0/10*255)` = 255.
  - **1, sprite `_2`:** after the last digit is drawn, state = 2 (one frame).
  - **2, sprite `_3`:** if timer == 0, timer = clock. When `clock - timer > 0x5DB (1499)`, state = 3. The check runs per digit, so with several digits the later digits of the same frame already see state 3.
  - **3, sprite `_2`:** at the last digit: if count == 1, `+0xBA = clock` (label slide-out starts); timer = clock; state = 4.
  - **4, fade and fly, sprite `_1`** (dis `0x6FF157..0x6FF4F9`):
    - `a = ftol(255 - min(clock - timer, 300)/300*255)` (`0x9D7280` = 300.0), `f = a/255`.
    - `x0 = W - 80 - 80*(len-1)` (leftmost digit). `Xc = 1024 - (1024 - x0)/2` (integer, truncating). `Ys = H - 0x126 (294)`.
    - `X = ftol(Xc + (0x3FC - Xc)*(1-f))` with 0x3FC = 1020. `Y = ftol(Ys + (0x212 - Ys)*(1-f))` with 0x212 = 530. **1020 and 530 are absolute, not W/H-relative.**
    - `w = ftol(f*80.0)` (`0x9CFC38`); `h = ftol(f*52.0)` (`0x9DE8E4` = 0x42500000 = 52.0, read from the image).
    - Digit i: `x = ftol(X - (i + 1 - len/2.0)*w)`, `y = Y - h/2` (integer division), drawn stretched to `(x + w, y + h)` with colour (255,255,255,a).
    - When `a == 0`: pop slot 0 (shift slots 1.. down), count--, return. The next entry starts the following frame in state 0 with shown 0. Its label stays `EXPTEXT2`, because `+0xBA` is not reset unless count was 1.

**Go spec.**
```
type xpFloat struct{ target, shown int; digits int; state int; timer uint32 }
queue []xpFloat (cap 9; drop pushes beyond 9); labelT uint32
Push(v): if len(q)==0 {labelT=now}; q=append(q, {v,0,len(itoa(v)),0,0})
Draw (layer 9, atlas MGEXP, skip if RTS or empty):
  label as above; digits as above; one odometer step per rendered frame.
```
- Fidelity choice: the roll advances one step per rendered frame, so at 60 fps it is about 8x slower than the original's ~500 fps. To keep the original's look, run N = round(dt_ms/2) steps per frame [H: the 500 fps assumption].
- The `_2` states last one frame each.
- The 1500 ms hold and 300 ms fade are real-time and need no conversion.

---

## Q2. Hit-combo widget (`0x702740`, activator `0x7036F0`, counter `DAT_00A5BA62`)

**ANSWER.** The counter counts the controlled hero's landed hits. The widget appears on the hit that brings the counter to 2 or more. Lifecycle:
1. `COMBO0` grows in (500 ms).
2. One frame of `COMBO1`.
3. `COMBO1` plus the number `c<d>-1` for as long as hits keep coming. It closes 2000 ms after the last increase and resets the counter to 0.
4. One frame of `COMBO0`.
5. `COMBO0` shrinks and fades out (300 ms).

There is no time-based reset outside the widget: one hit, a long pause, then a second hit shows "2".

**CONFIDENCE.** [C].

**EVIDENCE.**
- Increment, `0x75D540` l.176 (melee hit-reaction path) and l.519 (second hit path): `if (attacker(+0xE) == DAT_00A5B9E8) { DAT_00A5BA62++; if (DAT_00A4D6E4 == 0 && DAT_00A5BA62 > 1) 0x7036F0(); }`. `0xA4D6E4` is HUD `0xA4D618 + 0xCC`.
- Activator `0x7036F0`: `+0xCC = 1` (active), `+0xCD = 1` (state), `+0xD0 = clock`, `+0xCE = counter` (shown value).
- Draw `0x702740` is called from `0x6F9B60` l.578 and needs `+0xCC != 0` and a valid hero (`0x428B70`).
  - In RTS (`DAT_00A5B9F8 == 4`): `+0xCE = 0`, counter = 0, state = 0. `+0xCC` stays 1, so nothing draws and the activator's `+0xCC == 0` test never passes again until HUD init `0x6F94F0` (mission load) clears `+0xCC`. **This is an original quirk:** entering RTS while the widget is up disables the widget for the rest of the mission [C, the only writers of `+0xCC` are `0x6F94F0`, `0x7036F0` and state 5].
- Geometry for all states (dis `0x7027D3..`). `S = 0x620B40("COMBO0"/"COMBO1")` gives sprite w/h (`+0x34/+0x36`, both 200x28 in `MGEXP`):
  - `sw = ftol(S.w*f)`, `sh = ftol(S.h*f)`;
  - `x = (0x400 - S.w/2) - sw/2`, `y = (H - 0x1C7 + S.h/2) - sh/2`;
  - drawn to `(x + sw, y + sh)`, layer 9, RS 3, (0,2,1), colour (255,255,255,a).
  - At full size this is (824, H-455)-(1024, H-427), i.e. y 313..341 at H 768.
- State 1, `COMBO0`: `a = ftol(min(clock - +0xD0, 500)/500*255)` (`0x9D5384` = 500.0), `f = a/255`. When `a == 255`, state 2.
- State 2, `COMBO1`: full size; state 3 the next frame.
- State 3, `COMBO1` full size plus digits:
  - `n = +0xCE`, `len = strlen(0x4E1360(n, 4))`.
  - Digit i (0 = units): sprite `"C"` (`0x9D8F4C`) + digit + `"-1"` (`0x9DE958`).
  - `x = ftol(864.0 - (i+1)*80*f)` (`0x9DE95C` = 864.0, read from the image), `x2 = ftol(x + 80*f)`, `y = comboY - 31`, `y2 = comboY + 31` (`0x3E` = 62 tall; the 80x52 sprite is stretched). Here `f = 1`.
  - So the units digit covers x 784..864, tens 704..784, y 282..344 at H 768. The digits overlap the left 40 px of the `COMBO1` art.
  - Then: if `+0xCE < counter`, `+0xCE = counter` and `+0xD0 = clock`. Else, if `clock - +0xD0 > 1999` (unsigned): state 4, `+0xD0 = clock`, `+0xCE = 0`, counter = 0.
  - The 2000 ms runs from activation or from the last increase seen by the widget.
- State 4, `COMBO0`: full size; state 5 the next frame.
- State 5, `COMBO0`: `a = ftol(255 - min(clock - +0xD0, 300)/300*255)`, size scaled by f. When `a == 0`: `+0xCD = 0`, `+0xCC = 0`.
- Hits during states 4-5 still increment the counter (reset at 3→4) but do not reopen the widget until `+0xCC` is 0.
- Data (`INTERFAC.SET`, `mgexp`): `combo0` (1,343)-(200,370) 200x28; `combo1` (451,339)-(650,366) 200x28; `c<d>-0` and `c<d>-1` are 80x52. `-0` is unused.
- Side note: `0x7C6240` l.372 also reads the counter as a damage bonus for the controlled hero: `k = min(counter / DAT_00A3CCCC, DAT_00A3CC3C)`, `dmg *= DAT_00A3CCB4 * _DAT_009D5344 * k + 1`. The GAMEPLAY.RES keys were not resolved here [S].

**Go spec.**
```
combo.count (global, ++ per landed hit by the controlled hero; reset only by state 3->4 and RTS)
widget{active bool; state 1..5; shown int; t0 uint32}
OnHeroHit(): count++; if !active && count>1 { active=true; state=1; t0=now; shown=count }
Draw (layer 9, MGEXP, skip if !active or hero invalid):
  RTS: shown=0; count=0; state=0 (active stays true: widget dead until mission reload)
  1: COMBO0 scaled f=ftol(min(now-t0,500)/500*255)/255; f==1 -> 2
  2: COMBO1 full; -> 3
  3: COMBO1 full + digits; if shown<count {shown=count; t0=now} else if now-t0>=2000 {state=4; t0=now; shown=0; count=0}
  4: COMBO0 full; -> 5
  5: COMBO0 f = ftol(255-min(now-t0,300)/300*255)/255; a==0 -> active=false,state=0
```

---

## Q3. Overhead HP bar / name label, world icons, and the party-strip DICON/DSWORD

**ANSWER.**
- `_DAT_00A48CE7` (bar) and `DAT_00A48CEB` (name) are fields `+0x27` and `+0x2B` of the camera/game object `0xA48CC0`. They are not CONFIG options.
  - Both default to **1** and are reset to 1 at every mission start (`0x5615C0`).
  - **F11** (scan 0x57 → key code 0x5700) toggles both together with `+0x23`, in `0x562F40`, with no cheat gate.
  - Cut scenes save the three bytes and zero them (`0x6CB9E0`, `0x6CAD50`); `0x6CC6A0` restores them.
- Only "attackable" units get a bar: type TriggerType mask `0x6443`, and the unit is AI-driven or is the main character.
- There is **no world-space class icon** (bow/sword) over units. The only per-unit billboards are the life bar, the name text and the selection-ring models.
- **CORRECTS the premise:** DICON/DSWORD in the party strip is not a group assignment. It is a 1-second "under attack" alert: DSWORD1..9 animated at 100 ms per frame plus a CHIT hit flash, shown when the party member was hit. A low-HP variant (CPTOP) shows below INDANGER 0.2.

**CONFIDENCE.**
- [C] flag addresses, defaults, F11 toggle, cut-scene save, creation filter, mesh geometry, textures, alert logic and positions.
- [S] that the `0x635260` billboard scales its unit quad by (16, 2).
- [S] that `+0x120` is "rank" (i30b naming).
- [H] text colours of the name label (unchanged from i30b).

**EVIDENCE (flags).**
- `0x5615C0` l.77-79: `+0x2B = 1; +0x27 = 1; +0x23 = 1`. `this` is `0xA48CC0`: the same function writes `local_14[5] = DAT_00A58050`, i.e. `+0x14` = `0xA48CD4`, the far plane (FACTS 187).
  - Callers: `0x41C810`, `0x41EA60` (load), `0x41DFE0`, `0x41BF40` (mission start paths).
- `0x562F40` l.34-37: `if (DAT_00A51D5E == 0x5700) { +0x23 ^= 1; +0x27 ^= 1; +0x2B ^= 1 }` (as `x = (x == 0)`). This branch comes before the `DAT_00A5BA61` cheat test.
  - The key translator `0x599240` case 0x57 (DIK_F11) gives 0x5700.
  - `0x562F40` is dispatched from the in-mission input `0x52F930` (mode 9 case).
- `0x6CB9E0` l.44-49 and `0x6CAD50` l.45-50: save `+0x23/+0x27/+0x2B` into the cut-scene object `+0x41/+0x43/+0x42`, then write 0. `0x6CC6A0` writes them back.

**EVIDENCE (bar).**
- Driver `0x43B890` (per label object; called from the in-mission render `0x44C800` and from cut-scene start/stop). Hidden via `0x522850` unless all of:
  - the unit's actor is visible this frame (`0x44CEE0` = actor `+0x10A`, ECX = unit `+0x2F5`, dis `0x43B8CF`);
  - no cut scene (`0x42CED0`);
  - `+0x27 != 0`;
  - not (controlled unit and not RTS);
  - unit `+0x22 < 3`.
  - Then: `0x5221C0` (rebuild) if label `+0x4E` exists, projection refresh, `0x4FB320` (bar), `0x5215F0` (name).
- Bar creation `0x520270` runs only if label `+0x4E == 0` and (unit `+0x102 != 0` or unit is the main character `DAT_00A47C36`) and type `+0x11C & (1|2|0x40|0x400|0x2000|0x4000)`, i.e. ATTACK, ARROW_ATTACK, STONE_ATTACK, DOWN_ATTACK, EXPLOSIVE_ARROW_ATTACK, EXPLOSIVE_KEG_ATTACK (i33 bit names).
  - Billboard `0x635260(x, y, z + bodyOffset, 16.0, 2.0, "LifeBarre", type 0, white, ..., RS 6, 0x20000, 1)`, frame material `+0x20 = 0x10`.
  - The unit quad is 4 vertices (stride 0x18 = {x, y, z, ?, u, v}) in the plane x = 0: (y,z,u,v) = (-0.5, 0.5, 0, 0), (-0.5, -0.5, 0, 1), (0.5, 0.5, 1, 0), (0.5, -0.5, 1, 1).
  - Fill texture `"bar_english"` if the unit is hostile to the controlled hero (`0x5094D0(heroRecno) != 0`), else `"bar_french"`, material `+0x20 = 0x20`.
  - Two identical fill quads (vertices 4-7 and 8-11) copy the frame vertices with these offsets:
    - v0 + (y +0.046875, z -0.1875), uv (0, 0)
    - v1 + (+0.046875, +0.46875), uv (0, 0.625)
    - v2 + (-0.171875, -0.1875), uv (0.78125, 0)
    - v3 + (-0.171875, +0.46875), uv (0.78125, 0.625)
  - So in unit-quad space the fill spans y -0.453125..0.328125 and z -0.03125..0.3125.
- Per frame `0x4FB320`:
  - rebuild when hostility `0x5094D0` differs from label `+0x46`;
  - position = unit feet + z offset by BodyShape (4: 95, 5: 85, 6: 77, 8: 825, 10: 625, 0xB: 360, default 95), +30 when mounted (`+0x1E2`);
  - right fill vertices `y = left + HP * (right - left) / maxHP` with `left = v0.y + 0.046875`, `right = v2.y - 0.171875`; `u = HP * 0.78125 / maxHP` (`0x9D0A7C`);
  - colour by hostility and `+0x120`, alpha 0x80 (table in FACTS 657);
  - hidden when camera distance > 1000.0 outside RTS, or type class 0 with label `+0x52 == 1`.
- h7 row "Health bars (overhead)": RS 6 (no light, Z test+write, SRCALPHA/INVSRCALPHA, alpha test), camera-facing, 16x2 world units.

**EVIDENCE (name label).**
- `0x520E80` requires label `+0x4A == 0`, the same `+0x102`/main-character test, and (`0x44A660()` or a leader record `0x4216D0`).
- The text is built (name, then level `+0x124`) into a text billboard via `0x624F00` / `0x6253F0`. No `0x6099C0` texture load and no string other than the text exists in `0x520E80` / `0x522940` (`0x522940` only stores `+5`). Anchor as in FACTS 657.

**EVIDENCE (no class icon).** Callers of the billboard maker `0x635260` are:
- `0x520270`, `0x46BA20`: life bars (`bar_workshop` for workshops);
- `0x68BBB0`: thunder;
- `0x486720`: glow decals;
- `0x4A7980`, `0x4A7BA0`: `moon01`;
- `0x42A050`: order/target markers.

Selection rings are models (`MODEL\select`, `select2..4`, `0x51DCC0`). None is a class icon.

**EVIDENCE (party strip, `0x6F9B60` l.680-960).**
- Slot `s = 8 - count(+0x145) + idx`. Base x `B = table 0x9DE64C[s]` = {69, 161, 253, 345, 437, 529, 621, 713} (read from the image).
- Frame `HR_FRAME` at `(B - 800 + W, H - 90)`, colour `0x80FFFFFF` when the member is unavailable (`+0x2F`, idle mode `0x432B90`, or off-minimap `0x717A90`), else white.
- **Healthy branch** (`HP/maxHP >= INDANGER` `0xA3CD24`, GAMEPLAY.RES {DANGER} 0.2):
  - If the member's event list (`+0x247` count, `+0x249` entries of 8 bytes, written by `0x414F50`) holds event 1 (`0x414FE0(1)`; `0x75D540` posts event 1 on every hit reaction and event 2 at l.133): set flag `+0x11D + s` = 1 and timer `+0xFD + 4s` = clock.
  - Otherwise, while the flag is set, draw:
    - `DICON` at `(B - 780 + W, H - 140)`;
    - `DSWORD<frame % 9 + 1>` at the same point;
    - for frame%9+1 in 1..3, `CHIT<n>` at `(B - 800 + W, H - 100)`, plus `MHIT<n>` at `(B - 794 + W, H - 21)` when the member leads a team object with members (`+0x33` and member count `> 0`).
    - Update `frame = ((clock - timer)/100) % 9`; clear the flag when `clock - timer > 999`.
- **Low-HP branch:** `CPTOP` at `(B - 800 + W, H - 100)`; `DICON` only when `frame % 3 != 0` (blink); `DSWORD<frame % 9 + 1>`; `CHIT`/`MHIT` as above; frame++ every 100 ms (`clock - (timer + frame*100) > 99`), wrapping after 8.
- All of these are layer 9, atlas `MAINGAME`. Sizes: Dicon and Dsword1-9 48x44; cptop and chit1-3 92x100; mhit1-3 65x19.
- **CORRECTS** g5 / FACTS 294's "`+0x247` force-think flag": `+0x247` is the count of a 10-entry per-unit event list `{i32 kind, i16, i16}` (`0x414F50`). The AI think test "`+0x247 == 0`" therefore means "no pending events".

**Go spec.**
- Overhead pass (world billboard, after opaque):
  ```
  showBars := hudFlags.bars (default true, F11 toggles bars+names+flag23, cut scene forces off)
  for each unit u with a bar (created iff (u.AI || u is main character) && type.TriggerMask&0x6443 != 0):
    skip if !actorVisible || cutscene || !showBars || (u==controlled && !RTS) || u.LOD>=3
    skip if camDist>1000 && !RTS
    anchor = feet + z(BodyShape) (+30 mounted)
    quad 16x2 world units camera-facing, frame texture LifeBarre; fill texture bar_english if hostile to hero else bar_french,
    fill rect in unit space y in [-0.453125, -0.453125+0.78125*hp/max], z in [-0.03125,0.3125], u in [0,0.78125*hp/max], v [0,0.625]
    colour table by hostility x rank(+0x120), alpha 128
  names: same gate plus hudFlags.names; only for team leaders / heroes (0x44A660 or leader record)
  ```
- Party strip: replace any "group number" reading of DSWORD with the hit alert above (100 ms frames, 1000 ms life, retriggered by each hit event).

---

## Q4. Arrow / ammo model in flight and its orientation

**ANSWER.**
- Every family (ARW, PROJ, EXPL, STM, STC, CAN) creates a world item from the ammo type and calls **SetLevel(2)**. The in-flight model is the ammo item's **second `ModelName`**.
- Orientation is set once at launch from the aim vector for families 0 (ARW) and 3/4/5 (siege). Only families 1 (PROJ) and 2 (EXPL) re-orient from the body velocity every frame.

**CONFIDENCE.** [C] for code. [C, data] for model names.

**EVIDENCE.**
- `0x507FC0` (from `0x4EA700`): each family case does `item = 0x49EA90(ammoType)`, `obj = 0x425D20(item)`, `obj->vtbl[+0x18](2)`, `obj->vtbl[+0x1C]()`, body type 6/7/8/9.
  - The ammo type is `0x497580()` (equipped ammo) for families 0-2 and unit type `+0x177` for 3-5.
  - Vtable `+0x18` = SetLevel `0x4F1760`. Level L uses `T + 0x73 + 4L`, i.e. `ModelName[L-1]` (i49#3).
- Shipped `item\item.res` ModelName lists; level 2 is the second entry:

| Code | ModelName 1 | ModelName 2 (in flight) |
|---|---|---|
| ARROW | arrow01.smo | **arrow01_hold.smo** |
| ENGLISH_ARROW | eng_archer_arrow.smo | eng_archer_arrow.smo |
| ENGLISH_EXPLOSIVE_ARROW | eng_archer_arrow.smo | eng_archer_arrow.smo |
| ARROW_EXPLOSIVE | explosivearrow_hold.AM1 | explosivearrowd.AM1 |
| CROSSBOW_ARROW | crossbow_arrow.smo | crossbow_arrow_shootout.smo (third: crossbow_arrow_loaded.smo) |
| HEAVY_CROSSBOW_ARROW | heavy_crossbow_arrow02.smo | heavy_crossbow_arrow.smo |
| CROSS_ARROW2 | cross02arrow.smo | cross02arrow.smo |
| AUTOBOW_ARROW | ab_arrow.smo | ab_arrow.smo |
| CANNONBALL | cannonball.smo | cannonball.smo |
| Bombard_BALL | bombard_ball.smo | bombard_ball.smo |
| FAUC_BALL | fauc_ball.smo | fauc_ball.smo |
| TREB_ROCK | treb_rock02.smo | treb_rock.smo |
| fallstone01 | fallstone01.smo | fallstone01.smo |

  - The names are counterintuitive (ARROW flies as `arrow01_hold.smo`, while SHTLOAD's SetLevel(1) puts `arrow01.smo` in the hand), but the code is unambiguous. This parse lists only the ModelName fields; class fields were not cross-checked.
- Launch `0x5133E0`, family 0, l.232-252: `item heading (+0x62) = atan2(dirY, dirX)` (`0x421020` = atan2) via `0x499FD0`, `item pitch (+0x66) = asin(-dirZ)` (`0x425610` → `0x7B2564` = asin, FACTS 1061) via `0x49AB00`. The shooter's heading is also set to the force direction (`0x50ABD0`). Families 3/4/5 (l.543-546) do the same. Families 1/2 (l.447-462) set heading/pitch from the solved launch direction.
- Per frame `0x4FCC00` l.41-59 (family 1) and l.88-104 (family 2): while the body is flying (`+0x216 == 0 && +0x298 == 0 && +0x234 != 0`): `n = normalize(body velocity +0x142)`, heading = `atan2(n.y, n.x)`, pitch = `asin(-n.z)`. Family 0 and families 3-5 have no such update. ARW GL is 0 (GAMEPLAY.RES THROWI), so a fixed orientation stays tangent to the path.

**Go spec.**
- `inFlightModel(ammo) = ammo.ModelNames[1]` (fall back to the base model if there are fewer than 2 entries; SetLevel's "level 0 or empty" rule).
- `orient = (atan2(d.y, d.x), asin(-d.z))` at launch for families 0, 3, 4, 5.
- For families 1 and 2, recompute from the body velocity each frame while airborne.

---

## Q5. Navmesh radius in the per-frame body move

**ANSWER.**
- **Hero (body type 0) and AI units on foot (body type 1) move with radius 0.**
  - Both the candidate validation (`0x6AE610 → 0x6AE8E0 → 0x673D00 → 0x6718C0`) and the wall slide (`0x6A9570`) take radius = `max(body+0x27E, body+0x282)` only for body types 9, 0xA, 0xB, 0xE, 0xF, 0x11, the same value /3 for types 6 and 7 (mount [S]), and **0 for every other type**.
  - With radius 0, `0x6718C0` is a pure point-in-polygon test, and `0x6A9570` uses the segment-crossing branch (`0x664C60`), never `0x671FB0`.
  - **The port's radius-15 clearance is not original.**
- The `0x66CE30` "radius < 200 → 0" rule belongs only to the path search (`0x66CB40`).
- Step 4 of `0x6718C0` (radius > 0 only): a side is a wall side when it has no neighbour or the neighbour polygon has state `+0x20 == 1`.
  - State 1 is "blocked/non-walkable" (excluded from containment unless `ignoreBlocked`, and from the room flood fill, FACTS 1230). It is not an object/ramp flag.
  - A wall side within the radius fails unless it lies exactly on the x or y side of the mesh's footprint AABB (seam rule).
- The footprint compare is in the **mesh-local frame**: polygon ints vs `AABB - integer offset`.
- Footprint records are written once per stage mesh load by `0x4F2F80 → 0x6AD270`.

**CONFIDENCE.**
- [C] radius rule, branches, seam rule, writer.
- [C] hero type 0 / AI type 1: `0x42F9C0` writes body `+4` = 1 for the old hero and 0 for the new one and re-registers with `0x6AF370(..., (short)body+4, ...)`. Unit bodies are created with `0x6ADBF0(model, 60.0, unit+0x102, ...)` (`0x50CC70`, `0x4F0B50`, `0x52DAA0`). Projectile families pass their types 2-5 in the same slot.
- [S] type 6 = horse (`0x6A45A0` reads `body+8 → +0xC` unit `+0x1E6` for types 6/7).

**EVIDENCE.**
- `0x6A45A0` l.462-486: the type list above → `local_16c`. It is passed as argument 11 of `0x6AE610` (l.554, 576, 934, 1077).
- `0x6AE610` (dis `0x6AE61C..0x6AE644`) forwards `(a1, a2, a3, a8, a9, a10, a11, a7, a12)` to `0x6AE8E0`. So `0x6AE8E0.param_8 = a11` = radius, and `param_9 = a7 = body+0x218` (a height tolerance used in `local_34 - param_9 <= 0`).
- `0x6AE8E0` → `0x673D00(&out, poly, x - rec+0x10, y - rec+0x14, z, param_8, depth, maxDepth)` → `0x6718C0(x, y, param_6, 0)`.
- `0x6A9570` l.136-161: the same type rule, giving `local_78`. `if (local_78 == 0.0)` uses the edge-crossing loop with `0x664C60` (l.164-196), else `0x671FB0(..., local_78, 0)` (l.198).
- `0x6718C0` body (dump):
  - `if (!ignoreBlocked && poly+0x20 == 1) return false`;
  - bbox test;
  - per side `cross > 0 → false`;
  - `if ((neigh != 0 && neigh+0x20 != 1) || r <= 0) { if (r > 0 && dist2 < r*r) recurse 0x671CB0 } else if (dist2 < r*r) { m = 0x4A2B20(world+0x58E, count, poly+0x6C); m == 0 → false; vertical side passes only if ax == m.f1C - m.i08 || ax == m.f28 - m.i08; horizontal only if ay == m.f20 - m.i0C || ay == m.f2C - m.i0C; diagonal → false }`.
- `0x671FB0` uses the same wall-side definition and seam rule, returning false with the intersection from `0x672E40`.
- Frame: `0x6A9570` l.130-135 and `0x6AE8E0` l.25-27 subtract the record's float offset `+0x10/+0x14` from world positions (`pos * 46.1`). Polygon vertices are mesh-local ints, and `m.f1C - m.i08` turns the stage-space AABB into mesh-local coordinates.
- Writer `0x6AD270(idA, idB, offX, offY, bounds)` (dedupe on (idA, idB); +0 idA, +4 idB, +8/+0xC int offsets, +0x10/+0x14 float offsets, +0x18 0, +0x1C six floats) is called by:
  - `0x4F2F80` l.113 (stage load from `0x4329E0`; idA = `MAP\<dir>\<stage>.PFD` mesh, idB = `<stage>m.PFD` or idA, offsets = stage record `+0x44/+0x48`, bounds = record `+8..`);
  - `0x4797A0` (dead debug world).
  - Remove `0x6AD450`, reset `0x6AD5D0` (i34#3.3).
- **CORRECTS i25 §3** ("the original tests walls with the body radius"): true only for body types 6/7/9/0xA/0xB/0xE/0xF/0x11; unit bodies (0/1) use radius 0. The Go change that passes `CylinderRadius` to `Displace`/`Drive` should be reverted for on-foot units.

**Go spec.**
```
func moveRadius(bodyType int, sx, sy float32) float32 {
  switch bodyType { case 9,10,11,14,15,17: return max(sx,sy); case 6,7: return max(sx,sy)/3 }
  return 0 // hero (0), AI units (1), projectiles
}
```
- Radius 0: `Contains` = point in polygon (state-1 polygons excluded).
- Wall slide: find the crossed edge of the current polygon (segment test), no clearance band.
- Unit-to-unit separation is a separate system and is not part of this test.

---

## Q6. `stop_curr_task`, `stop_all_order`, `set_idle`

**ANSWER.**
- `stop_curr_task` (builtin id 166 = 0xA6) → `0x652370(unit)` → `0x528300(unit)`. It zeroes the **current (`+0x2A5`) and the saved (`+0x2BE`)** task blocks and releases a siege-crew seat when the task is 15. It does **not** touch the order queue, and it does **not** end the leader's task: there is no leader logic in this path.
- `stop_all_order` (id 324 = 0x144) → `0x6618F0`. If an order queue exists (`+0x2A1`): run the current order's stop handler (`0x4BB660` switch on order kind), destroy the queue (`0x415220(1)`), set `+0x2A1 = 0`, clear the path/detour fields (`0x422F10`). It does not touch tasks.
- `set_idle` (id 140 = 0x8C) → `0x657610` → `0x508B90(0, 1)`. It only changes the action to the right idle variant. Tasks, orders and the body velocity slot are not touched.

**CONFIDENCE.** [C] for the call chains and fields. [S] for the AI consequences below.

**EVIDENCE.**
- Built-in table `0xA1A250` entries `{u32 id; char name[]}`: ids read from the image at `0xA1C8FC` = 166 (stop_curr_task), `0xA1C2E4` = 140 (set_idle), `0xA1EE04` = 324 (stop_all_order). Dispatcher `0x649920`: case 0xA6 → `0x652370`, case 0x8C → `0x657610`.
- `0x528300`:
  - if task == 15 and seat `+0x380 >= 0` and the engine `+0x2AA` is valid: clear the engine seat arrays `+0x37C/+0x378[seat]`, `+0x384 = 0`, `+0x388 = 0`, `+0x380 = -1`;
  - then `0x4E4520(0, ...)` on `unit+0x2A5` and on `unit+0x2BE` (dis `0x5283C7`, `0x5283E1`); returns 1.
  - **CORRECTS FACTS 227** ("0x528300 cancels current order"): it cancels the current and saved **task**, not the order.
- `0x6618F0`: shown in the dump (l.10-20). `0x4BB660` dispatches per order kind (for example 0xC APPROACH_ENEMY → `0x4378A0`, which stops and idles, FACTS 993; 0xE → `0x43DA10` stop).
- `0x508B90(play=0, 1)`:
  - no-op if the current action is already in {1,2,3,4,5,6,8,0x43,0x59,0x5A};
  - mounted → the mount's idle variant `0x429EC0`;
  - on a ladder/engine (`+0x1F5`/`+0x1F9`) → climb idles 0x59 / 0x68;
  - action 5/0x1A → 6;
  - `+0x167` in {1,2} → 4;
  - idle mode (`0x432B90`) with `+0x2E2` → 7;
  - else action 1.
- AI consequence [S]:
  - after stop_curr_task the next think runs with task 0, so the type handler's default behaviour applies. Any queued orders keep running first, because the AI think returns while the queue is non-empty (FACTS 294);
  - after stop_all_order the task (if any) re-issues orders on the next think;
  - set_idle is overwritten by the next order/task tick.
- Hero: stop_curr_task also wipes the saved task block, so a later control switch (`0x432300`) has nothing to restore.

**Go spec.**
- `StopCurrTask(u)`: crew release if task 15; `u.Task = {}`; `u.SavedTask = {}`.
- `StopAllOrder(u)`: if `u.Orders != nil { u.Orders.Current.Stop(u); u.Orders = nil; u.clearDetour() }`.
- `SetIdle(u)`: `u.PlayIdleVariant()` (the rules above). No queue or task side effects.

---

## Q7. Root-motion branch of `0x52DAA0` for AI units

**ANSWER.** Yes. The branch has no `+0x102` test and runs for AI units (`+0x102 = 1`) exactly as for the hero.

Action ids: 0x1B, 0x1C, 0x1D, 0x1E, 0x1F, 0x20, 0x21, 0x22, 0x23, 0x24, 0x25, 0x3A, 0x3B, 0x3C, 0x53, 0x15, 0x16, 0x17 (attacks, energy, rush, down attack, dodges).

Two outer limits apply:
- `0x52C490` calls `0x52DAA0` for AI units only when they are not turning (FACTS 156);
- the common gate at l.136-141 below.

**CONFIDENCE.** [C].

**EVIDENCE.** `0x52DAA0` l.170-232:
- Condition: `unit+0x2F5 != 0 && action ∈ {list}`.
- Clip root table (`0x4174F0()+300`, `0x418400`); `t = clock - anim+0x4C`, `tPrev = max(0, t - DAT_00A500BE)`; two `0x418A00` lookups.
- Rotate by the heading `0x4FF850`; scale by `21.691975 / dt` (`0x9D7490`).
- Only when the frame dt `DAT_00A500B6 != 0` and `+0x355 == 0`: create the body if missing (`0x6ADBF0(model, 60.0, unit+0x102, 0, 2, 1)`), double it for BodyShape 2, and set the velocity `0x6B10A0`.
- Enclosing gate (l.136-141): `unit+0x1C2 < 1` (not seated in an engine); action != 0x2A and not dead (`0x42D0E0`), or action 0x3B; and the detour wait gate `+0x3FA <= +0x3F6 || +0x1E6 != 0 || --(+0x3F6) < 1`.

**Go spec.** Apply `attackMotion` root motion to every unit (AI included) whose action is in the list, subject to the same gates. AI units do not get it on frames where they are still turning toward their desired heading.

---

## Q8. Spawn ranking for `add_unit` / `load_unit`

**ANSWER.**
- **`add_unit` (id 85, `0x655150`) does not call `0x5089E0`.** `0x4F8550` sets `+0x104 = 0`, so a GENERAL/CAPTAIN added by script has rank 0 and **no team object**, unless the script later calls `set_unit_ranking` (id 92, `0x6556E0` → `0x527130(name)` → `0x5089E0`).
- **`load_unit` (id 86, `0x655200`)** restores the carried-over hero:
  - `0x4C96F0` copies `+0x104` raw, with no `0x5089E0`;
  - `0x4C91C0` then calls `0x447600` (team object) **unconditionally** on the restored unit and links every restored follower with `0x438F80`.

**CONFIDENCE.** [C].

**EVIDENCE.**
- Builtin ids from the image: `0xA1B600` = 85 add_unit, `0xA1B63C` = 86 load_unit, `0xA1B7A4` = 92 set_unit_ranking. Dispatcher `0x649920` case 0x55 → `0x655150`, case 0x56 → `0x655200`.
- `0x655150`: `0x5270B0(code)`, `0x51DFC0(type)` (→ `0x4F8550`, l.70 `+0x104 = 0`), nation `0x509250`, `+0x102 = 1`. No ranking or team call.
- `0x4C91C0` l.31-55: `0x4C96F0(rec, unit)`, `0x447600()`, then per follower `0x4C96F0` + `0x438F80(leader)`. `0x4C96F0` l.14 copies `+0x104`.
- All callers of `0x5089E0`:
  - `0x558A60` (map CreateUnit, type Ranking);
  - `0x6556E0` (set_unit_ranking);
  - `0x6584E0` (builtin id 146, case 0x92: creates up to N troops for a leader);
  - `0x467590` (x2), `0x46A040`, `0x4B5630`, `0x4C09A0` (recruit / promotion paths, not opened here).
- `0x5089E0(rank)`:
  - if the rank changes and the new rank is > 2 with an existing team (`+0x37`), first `0x42FCB0`;
  - store `+0x104`;
  - if rank > 2 and `0x44A660() == 0`, create the team object `0x447600`;
  - then `0x4B5E40` for a new nation registration.

**Go spec.**
- `add_unit`: rank 0, no team object (do not apply the type Ranking).
- Apply the Ranking and team only for map-spawned units (sector post-pass, FACTS 48/56) and via `set_unit_ranking` / the troop builtins.
- `load_unit`: keep the saved rank and always give the restored hero a team object with its followers.

---

## Q9. Lightning: who uses `0x68C570`, and when the "Lightning" stage applies

**ANSWER.**
- `0x68C570` returns a bolt record whose flash flag `+0x18` is set (or whose `+4` handle is non-zero; no writer of `+4` was found, so in practice it is the flash flag). It has four callers:
  - `0x614760`: fog/clear colour stage swap;
  - `0x5EBAC0`: sky-plane scatter constants swap;
  - `0x68C440`: gamma flash; starts a flash only if no other is active;
  - `0x68C6C0`: forced cleanup.
- **None swaps the D3D sun/ambient light.** The only `"Lightning"` string users are `0x614760` and `0x5EBAC0`.
- The "Lightning" stage applies **only while a flash is active**: from the frame the bolt's start time is reached (flash flag set in `0x68C440`) until its flash end `start + trunc(LG_LT*s)` (cleared in `0x68C2A0`). It is not active for the whole storm, nor for the bolt's longer visible life.

**CONFIDENCE.** [C] callers, swap sites, flag lifetime. [S] that `+4` is never written (search covered `0x68B000-0x68D000` and the record ctor `0x68C7D0`, which memsets 0x1A bytes; the destructor `0x68C840` removes `+4` from a scene list via `0x5EB700`).

**EVIDENCE.**
- `0x68C570`: walks the list from last to first and returns a record if `(short)rec+0x18 != 0` or `rec+4 != 0`.
- `0x614760` l.108-115 and `0x5EBAC0` (after `0x60EE10`): `S = 0x68C570() ? DAT_00A47E10 + 300 + (0x4A9530("Lightning") - 1)*0x18C : &DAT_00A47F40`, only when the sky plane material combine `+0x34 == 0x10`. `0x5EBAC0` copies S (0x60 bytes) into the sky material via `0x61D200`.
- `0x68C440` (per bolt with object `+0`, start `+8 <= clock`): draws the billboard. If no flash is active and `+0x18 == 0` and `clock <= flashEnd (+0x10)`: save gamma `+0x14 = DAT_00A52717`, set gamma LG_G (`DAT_00A3CDC8`) via `0x602B50` + `0x602CD0`, `+0x18 = 1`.
- `0x68C2A0`: when `+0x18 && flashEnd < clock`: restore gamma, `+0x18 = 0`, play `Thunder<rand(3)+1>`. When `boltEnd (+0xC) < clock`: delete.
- Record fields (`0x68BBB0` tail): `+0` billboard, `+8` start, `+0xC` start + trunc(LG_T*s), `+0x10` start + trunc(LG_LT*s).
- `0x68C6C0` (from render `0x4D48F0`): while `0x68C570()` returns a record, restore its gamma and delete it.

**Go spec.**
```
lightningActive := any bolt with flashOn
flashOn set when now >= bolt.start && now <= bolt.flashEnd && no other bolt flashOn (sets gamma LG_G)
flashOn cleared when now > bolt.flashEnd (restore gamma, thunder sound)
while lightningActive: fog colour and sky scatter use the "Lightning" stage record; sun/ambient unchanged
```

---

## Q10. Knock-back on AI bodies

**ANSWER.**
- **Yes, the hop is original for every body type.** The knock from `0x75D540` uses the `0x6B11A0` force slot (`+0x21C` vec, `+0x228` start, `+0x22C` duration, `+0x230` end), and `0x6A45A0` applies all three components, including z.
  - Only the other slot (`0x6B12A0`, `+0x236`, used by `0x68EE50` and `0x6A45A0` itself) and the walk servo slot zero z.
  - `0x6B11A0` also cancels the walk servo (`+0x250..+0x268 = 0`).
- **Wall handling differs by body type:**
  - The hero (type 0) always goes through candidate validation `0x6AE610`. When that fails and the body has a polygon (`+0x20E != 0`), the branch at l.1116-1131 calls the wall slide `0x6A9570` (radius 0, Q5) unconditionally when `local_c8 <= local_10c` (a z test). So a knocked hero slides along walls like a walking one. Only a body without a polygon takes the l.1082-1091 path, which skips the slide when the walk and `0x6B12A0` slots are empty and reverts the move [S].
  - An AI unit (type 1) takes the validated path only while its `0x6B12A0` slot (`+0x246`) has time left. The melee knock does not fill that slot, so **an AI body's knock displacement is set directly** (l.1137-1143), with no navmesh validation and no wall slide [S].

**CONFIDENCE.** [C] z kept / zeroed per slot, slot setters, the l.1063 type gate. [S] the exact net behaviour of the validated branch (several nested conditions); a runtime capture of an AI knocked into a wall would settle it.

**EVIDENCE.**
- `0x75D540` l.358, 467, 661: `0x6B11A0(&vec, clock, 100)`.
- `0x6B11A0` writes `+0x21C..+0x234` and zeroes the servo slot. `0x6B12A0` writes `+0x236..+0x24E` and wakes the body.
- `0x6A45A0` l.809-841:
  - if `+0x22C > 1.5e-4` and the slot has started: `F = scale(+0x21C)` with all three components (`local_e4 = local_370`); `+0x22C -= dt*1000`.
  - l.856-876 (the `0x6B12A0` slot): `local_e4 = 0.0`.
  - l.880-897 (servo slot): `local_e4 = 0.0`.
- l.1063: `if (((type != 1 || +0x246 > 0) && (type != 6 || rider...)) || type in {9..0xF, 0x10, 0x11, 0x13}) { 0x6AE610(...) ... 0x6A9570 } else { position = candidate }`.
- l.773-793: on collision with another body (`length(+0x21C)` > 0), the force is re-applied to the hit unit, and the victim staggers (action 0x23 when `|F| > 3000`, `0x509000` knock-down when `|F| >= 6000` or `F.z >= 3000`; skipped for heroes/mounted via `0x430190`).

**Go spec.**
- Knock: `body.Force = {vec (x, y, z), start: now, dur: 100 ms}`; keep z (V=500 → Δv.z = 500/600 = 0.83 m/s ≈ 38 units/s, a visible hop); cancel the walk servo.
- For AI bodies (type 1) move by the integrated velocity without navmesh/wall checks while only the knock slot is active [S].
- For the hero, validate with radius 0 and wall-slide as when walking (`0x6A9570`) [S].
