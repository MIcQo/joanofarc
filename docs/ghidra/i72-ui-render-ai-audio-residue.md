# i72 - UI / render / AI / audio residue (GAPS 5.1 / 5.2)

Static research only (text dump `dq.py`, raw disassembly `dis.sh`, read-only reads of `data/joan.exe` and `data/map/common.sca`). Labels: **[C]** = proven from code with constants resolved; **UNDECIDABLE-STATIC** = needs the named runtime capture. No [H] statements.

Surprises first:
- **FOLLOW_UNIT wait predicate 0x508AB0 is the idle-family action test** (unit +0x215 in {1..6, 8, 0x43, 0x59, 0x5A}). FOLLOW_UNIT (0x4BED40) does nothing (no re-plan, no finish tests) unless the executing unit stands in an idle-family action. That is not an unknown predicate: Go already ports it in four other places.
- **The 0x505DD0 budget is an A* expansion cap, applied per call.** It is not a time interval. It is the 12th argument of 0x66CE30 (`ebp+0x34`), and the loop decrements it per expanded polygon. When it runs out, the planner returns a partial path to the node with the lowest `h + g/16`. In addition, **0x505DD0 never re-plans while the unit's own path list +0x432 is non-empty**: it returns 0 in that case.
- **The Go fog colour is invented.** `rendering/lighting.go:382-389` blends ambient with the .sca RGB. The original computes it with the scatter formula below. The Go scatter base coefficients (`lighting.go:405-406`) are also invented. The original betas come from 0x617EE0 defaults that no file overrides.
- **Footstep events are posted with cull radius 0 (no range cull).** Go posts them with `row.MaxDist` (`audio/system.go:446`). For normal action sounds Go already matches the original: base-row MAX_DIST is the cull radius and the variant row sets up the source.
- The CRITICAL banner and the attention pop-up maths are fully [C] and already match in Go (`ui/critical.go` per i39#1.7, `engine/attention.go` + `ui/attention.go`). The GAPS 5.1 "Alpha / scale maths of the CRITICAL banner" row is stale.

---

## Q5. Fog colour 0x614760: per-term constants and stage vectors

**ANSWER [C].** Only runs when the sky plane exists and its material combine (`*(*(*(view+4)+0x18)+0x6C)+0x34`) is 0x10. `S` is the live scatter block `0xA47F40`. When `0x68C570() != 0`, `S` is instead the "Lightning" stage record `*(0xA47E10) + 300 + (0x4A9530("Lightning") - 1) * 0x18C` (dis 0x614860-0x614885: `ECX = 0xA47E08`, `imul 0x18C`, `lea 0x12C(ecx,eax)`).

```
v      = view forward (0x60C220 of 0x60EF80()), v.z := 0, normalised (vector_normalize)
c      = dot(v, S+0x30)                                    // sun direction
bR     = S+0x0C(vec3) * (S+0x4C * 100.0)                    // 0x60CD60, 100.0 = 0x9CF9C4
bM     = (S+0x18 + S+0x24)(vec3) * (S+0x50 * 100.0)          // 0x60CC20 add, 0x60CD60
ext    = (bR + bM) * S+0x5C                                // 0x60CC20, 0x60CD00
bR1    = S+0x0C * (5.9683104 * S+0x4C)                      // 0x9D9D38 = 0x40BEFC66
bM1    = S+0x18 * (7.957747  * S+0x50)                      // 0x9D9D34 = 0x40FEA5DD
g      = S+0x58
hg     = (1.0 - g*g) / pow(2.0*g*c + 1.0 + g, 1.5)          // 1.0 0x9CF784, 2.0 0x9CF794, 1.5 literal 0x3FC00000, pow 0x428810 -> 0x7B2719 (double)
phase  = bR1 * (c*c + 1.0) + bM1 * hg                      // vec3
col_i  = (1.0 - exp(-ext_i * 2000)) / ext_i * S[0x3C + 4i] * phase_i     // exp 0x615160 -> 0x7B70E0 (double); x87 80-bit chain
col   *= S+0x54 * S+0x48                                   // 0x60CE80 in place
b_i    = col_i*255 > 255 ? 255 : (col_i*255 >= 0 ? ftol(col_i*255) : 0)   // 255.0 = 0x9CFB68, 0.0 = 0x9CF5C4; ftol = truncation
fog    = bytes {R=b0, G=b1, B=b2, A=0xFF} -> 0x616C10 (fog colour + clear colour)
```

The constant `2000` is the int global `0xA19174` (`fimul`, i35 dis 0x614BAF). It is initialised data in the exe (file read: i32 = 2000) and has no writer.

**Stage vectors S, every term [C].** `S = record + 0x12C`. The records come from the lightsys loader `0x4A5BF0` (`d:\ww\lightsys.cpp`, stride 0x18C, records at `*(mgr+2)`). The live block `0xA47F40 = 0xA47E08 + 0x138` lies in the light-system object, current record at `+0xC`. Per record, 0x4A5BF0 first calls `0x617EE0` with `ECX = record + 0x12C` (dis 0x4A616E-0x4A6187) to write the defaults. It then reads the .sca keys positionally (label token skipped by an extra `0x589C70(1)` per key, values by `0x7B2110` atof):

| S offset | Meaning | Source | Default (0x617EE0) |
|---|---|---|---|
| +0x00..+0x08 | terrain reflectance (shader only) | default only | 0.0138, 0.0113, 0.008 |
| +0x0C..+0x14 | Rayleigh beta (vec3) | default only | 6.95e-6, 1.18e-5, 2.44e-5 |
| +0x18..+0x20 | Mie beta (vec3) | default only | 2.0e-5, 3.0e-5, 4.0e-5 |
| +0x24..+0x2C | second Mie term added to +0x18 in `bM` | default only | 3.7e-5, 4.4e-5, 6.5e-5 |
| +0x30..+0x38 | sun direction | .sca DirectionX/Y/Z (record +0x15C..+0x164), then `vector_normalize` | 0, 0.0628, -0.998 |
| +0x3C..+0x44 | per-channel multiplier (sun colour) | .sca Red, Green, Blue (record +0x168..+0x170) | 0.8764, 0.8328, 0.7375 |
| +0x48 | intensity | constant `0x42C80000` = 100.0 stored by the loader (record +0x174) | 100.0 |
| +0x4C | Rayleigh multiplier | .sca Rayleigh (record +0x178) | 0.2 |
| +0x50 | Mie multiplier | .sca Mie (record +0x17C) | 0.01 |
| +0x54 | in-scattering multiplier | .sca Inscattering (record +0x180) | 0.3 |
| +0x58 | Henyey-Greenstein g | .sca G (record +0x184) | 0.8 |
| +0x5C | distance modifier | .sca DistanceModifier (record +0x188) | 1.0 |

The key order matches `data/map/common.sca` (Rayleigh, Mie, Inscattering, G, DistanceModifier, Red, Green, Blue, DirectionX/Y/Z). The debug overlay `0x4D48F0` labels `0xA47F8C/90/94/98/9C` as "Rayleigh", "Mie", "Inscattering", "G", "Distance Modifier". The developer slider code in `0x52F930` writes those same five globals.

**Interpolation [C]** (0x4A7F70, `param_1 = 0xA47E08`). Day blend: `S+0x3C..0x44` and `S+0x4C..0x5C` move by `min(timer, dt) * rate * delta`. `S+0x30..0x38` moves at weight 1 (`local_3c`, unscaled). `S+0x48` and `S+0x00..0x2C` are never interpolated. On an empty timer the delta record is reset with `0x617EE0` (ECX = obj+0x2C4, dis 0x4A82BB). These obj offsets equal record offsets + 0xC, so they agree with i63's record offsets.

**Reference values** (double maths; flattened view with the shipped sun direction (0,0,-1) gives c = 0 exactly): Day stage -> RGB (34, 58, 63); Sunny01 -> (63, 169, 224). These are within ±1 of the x87 result.

**EVIDENCE.** `dq f 0x614760` lines 102-230. Helpers: `0x60CD60(dst, s, v)` = s*v, `0x60CD00(dst, v, s)` = v*s, `0x60CE80(v, s)` in place, `0x60CC20` add. `dq f 0x4A5BF0` lines 98-142. `dq f 0x617EE0`. dis 0x614860, 0x4A616E, 0x4A82BB.

**Go spec.** Replace the blended `st.FogColor` in `rendering/lighting.go:382-396` with the formula above. Evaluate it per frame from the live S block (day-blended, weather-blended) and the camera forward vector flattened to z = 0. Use it as both the fog colour and the clear colour. Use the 0x617EE0 betas (`+0x0C/+0x18/+0x24`) instead of the invented `rayleighBase` / `mieBase` (`lighting.go:405-406`). The same S fields feed the `scatter.nvo` constants (FACTS i30c / i35#2.4). Do not clamp g (Raining has G = 1.0: hg = 0 / pow(2c+2, 1.5), finite unless c = -1). Truncate with `int32()` after the 255 clamp, so NaN goes to the `>= 0` false branch and becomes 0.

---

## Q6. Attention pop-up 0x4D8C10 and the CRITICAL banner: `__ftol` arguments

### 6a. Attention pop-up renderer 0x4D8C10 [C]

The renderer does no arithmetic. Every `__ftol` (`0x7B26CC`, truncation) loads one float field of the pop-up record (dis 0x4D8C73-0x4D8D2A, 0x4D8F86-0x4D8F98, 0x4D923C-0x4D92F2):

| Local | Field | Used by |
|---|---|---|
| `ebp-0x8` | `ftol(+0x57)` (whole pop-up alpha) | states 4/5: every sprite and the text. State 3: the `M000*` portrait |
| `ebp-0xC` | `ftol(+0x47)` | state 3 CORN_TL, CORN_TR |
| `ebp-0x10` | `ftol(+0x4B)` | state 3 CORN_BL, CORN_BR |
| `ebp-0x14` | `ftol(+0x4F)` | state 3 ICON_1, ICON_2, named portrait at (28,564) |
| `ebp-0x18` | `ftol(+0x53)` | state 3 PANEL |
| x, y | `ftol(+0x09)`, `ftol(+0x0D)` | portrait position when `+8 == 0` or the name starts with "M000" (`strncmp(+0x2E,"M000",4)`, dis 0x4D8EF9-0x4D8F11) |
| typewriter | `ftol(+0x3B)` | the char at that index is NULed during `0x627D80` measure and `0x626320` draw, then restored |
| draw count | `ftol(+0x3B) - (first - 1) * 0x5E` | last argument of `0x626320` (dis 0x4D92EC-0x4D9303); `first = lines < 5 ? 1 : lines - 3` (lines from `0x627D80`, `ebp-0x1C`) |

Colour: `0x42A260(255, 255, 255, alpha)`. Draw order: state 3 draws PANEL, the four corners, ICON_1, ICON_2, then the portrait. States 4/5 draw PANEL, the corners, ICON_1, the portrait, then ICON_2. Text rect `(0x68, H-0xCC)-(W-0x1C, H-0x84)`, layer 9. Any other state draws only the portrait, and only when `+8 == 0`. That never happens, since both ctors set +8 (FACTS 1554).

### 6b. Time ramps: the per-frame step 0x4ACE90 [C]

`dt = DAT_00A500BE` (frame ms), `now = DAT_00A500BA`. Ctor `0x4AA3C0`: +9 = 38.0, +0xD = 414.0, +0x57 = 255.0, +0x3B/+0x47/+0x4B/+0x4F/+0x53 = 0, +4 = 0.

- **State 0:** state = 1, `+0x43 = now`.
- **State 1 (slide):** runs while `+0xD < H - 0xC2`. When `+0xD >= (float)i16 +0x15`: if `0x4AF2B0()` or `0x4AE710(rec)` is false, it only refreshes `+0x43` and returns; else `+0x15 = H - 0xC2`. Then `+0xD += dt * 0.3 * (+8 ? 10.0 : 1)` (0x9CFC4C, 0x9CFC20), clamped to `+0x15` and to `H - 0xC2`. When `+0xD >= H-0xC2`: state = 2.
- **State 2:** state = 3, sound `0x4CEEF0("ATTENTION_CALL")`.
- **State 3 (fade in).** At entry, if `+0x4B >= 255.0`: state = 4. Otherwise, in order:
  1. `+0x4F += dt * 0.5` (0x9CF77C), capped at 255.
  2. If `+0x4F >= 200.0` (0x9CFCA0): `+0x53 += dt * 0.7` (0x9CFC7C), cap 255.
  3. If `+0x53 >= 230.0` (0x9D51EC): `+0x47 += dt * 1.3` (0x9D51E8), cap 255.
  4. If `+0x47 >= 255.0`: `+0x4B += dt * 1.3`, cap 255.
  5. Portrait animation: if `+0x2E != "M0009"` and (`+8 == 0` or the name starts "M000") and `now > +0x43 + 30`: `M000n -> M000(n+1)`, `+0x43 = now`.
- **State 4:** the voice +0x19 starts once (`0x4CF0F0`, +0x1D = 1). While `+0x3B < (float)i16 +0x17` (length): `+0x43 = now`, `+0x3B += dt * 0.04` (0x9D51D4), clamped to the length. Otherwise, if `now > +0x43 + len * 0x21` and the voice is not playing (`0x4CFEE0 == 0`): state = 5.
- **State 5:** if `+0x57 <= 0`: state = 6 and `0x499E40` (reflow). Then `+0x57 -= dt * 1.0` (0x9CF784), floored at 0. State 6 is entered the frame after the alpha reaches 0.

Shipped timing at constant dt: icons reach 255 after 510 ms, the panel starts at 400 ms (reaching 230 about 329 ms later), the top corners take 197 ms, then the bottom corners another 197 ms.

### 6c. CRITICAL banner 0x45FAE0 [C] (re-verified i39#1.7)

dis 0x45FE8E-0x46000E: `x1 = ftol(cx - p * 1.1 * w / 2.0)`, `y1 = ftol(cy - p * 1.1 * h / 2.0)`, `x2 = ftol(cx + ...)`, `y2 = ftol(cy + ...)`. Instruction sequence: `fild cx; fld p; fmul [0x9D0680]; fimul w; fdiv [0x9D0670]; fsubrp|faddp; call 0x7B26CC`. `p = min(t / FADE_IN1, 1.0)` (`fild 0xA3CCFC; fdivr t; fcomp [0x9CF5E8]`). Double constants read from the file: `0x9D0680` = 1.1, `0x9D0670` = 2.0, `0x9CF5E8` = 1.0, `0x9D0328` = 255.0. The remaining ramps (phase 2 `s = 1.1 - q/10`, alpha 255; glow cross-fades `trunc(f*255)` / `trunc((1-f)*255)`; T0 = FADE_IN1 + FADE_IN2; end after + GLOW_IN1..3) are as in FACTS 712 / 718 / 1460 / 1472. Nothing new is open.

**Go spec.** `engine/attention.go` already carries every constant above (attnFadeRate*, gates 200/230, 0.04, 0x21, 1.0, slide 0.3 x10, 30 ms icon step). `ui/attention.go` reads alphas with `uint8(int32(v))`. `ui/critical.go` follows i39. The only cleanup is to drop the GAPS 5.1 rows "Alpha / scale maths of the CRITICAL banner" and "G5 fade alpha formulas".

---

## Q7. AI residue

### 7a. 0x508AB0: FOLLOW_UNIT wait predicate [C]

`0x508AB0(ECX = unit)` returns 1 when `i16 unit+0x215` is in {1, 2, 3, 4, 5, 6, 8, 0x43, 0x59, 0x5A}, else 0. In 0x4BED40 (dis 0x4BEDFD-0x4BEE1D), `ECX = [ebp+8]` is the **executing** unit for both calls: thunk 0x40A227 -> 0x510F80 and thunk 0x407E82 -> 0x508AB0. So the order is:
1. Down actions 0x40/0x41/0x42/0x3C/0x29/0x4E finish the order.
2. If the deadline `+0x3A` has passed, finish (0x4C14E0).
3. If the followed recno is invalid, finish.
4. If `0x510F80()` (action in {8, 0x19, 0x1C..0x22, 0x46, 0x49, 0x53}) is true, **return** (order kept).
5. If `0x508AB0() == 0`, **return** (order kept).
6. Only then come the goal maths, the finish tests and the `0x505DD0(..., 500|1000, share, guide)` request.

A follower that is walking (0x0A / 0x0B), turning or doing anything outside the idle family is left alone until its walk ends and it returns to idle. The 0x505DD0 "own path non-empty -> 0" rule (7c) gives the same effect for a walker.

**Go spec.** In `engine/ai_exec_t3.go` followUnit (line 662), after the attack test add `if !idleFamily(action) { return }` (order kept), using the existing `standingAction` / `idleAction` set (`engine/trigger_tick.go:78`, `ai/push.go:29`). Remove the [H] comment.

### 7b. src[0] of the guide list in 0x6AC050 [C] (confirms i67/i68)

`0x66E8D0(list, k)`: `k == 0` returns `list + 0x1D` (header start point). `0 < k <= count` returns dynarray element `count + 1 - k`. Any other k returns NULL (`dq f 0x66E8D0`). 0x6AC050 calls `0x66E8D0(0)` (decompile l.72) on the guide's `+0x432` list. So src[0] is the guide's stored path start, which 0x66E640 writes at plan time. It is not the guide's current position and not its first waypoint.

### 7c. 0x505DD0 return codes [C]

Signature `char __thiscall 0x505DD0(unit, x, y, z, budget, share(u8), guideRecno)`. Paths (dis 0x505F17-0x505FA7, 0x506B14-0x506B6D):

| Code | When |
|---|---|
| **1** | `unit+0x3B8 != 0` (physics off): goal stored at +0x3CD, turn to it. Normal plan with non-empty result (`2 - (count != 0)`). Track route (0x4EB760 / 0x4EB810, class 9 or kind 0xB). Share copy (0x6AC050) with non-empty result |
| **0** | Non-share: own `+0x432` list non-empty (**no re-plan while a path exists**). Unit position == goal (0x60CED0 exact xyz). Share: unit x,y exactly at the guide-end goal. Share with `0x50AC20 == 0` after the copy gate. Share on-track with no node track set |
| **2** | Non-share: unit has no node (`+0x339 == 0`). Normal plan produced an empty list |
| **3** | Share only: guide list empty (dis 0x505F31-0x505F3A). Unit has no node (0x505F9C-0x505FA5). Share copy produced an empty list (`(-(n != 0) & 0xFE) + 3`) |

Share mode is entered when all hold: share flag, body polygon `0x50AC20 != 0`, guide valid and alive (`0x42D0E0 == 0`), and `|unit - guide|^2 <= 102400.0` (0x9D7510 = 320^2). Otherwise the normal path runs. Callers (FACTS 1407) clear order `+0x32` on 1 and 2, and keep it on 0 and 3. So "3" means "share pending / guide not ready", not "lock-step".

### 7d. Planner budget [C]

0x505DD0 passes `budget` as the 10th argument of `0x66CB40` (param_11). 0x66CB40 passes it as the 12th argument of `0x66CE30` (`[ebp+0x34]`, dis 0x66CFA5-0x66CFB8 decrement and `cmp $0`). Loop: `for (; open != NULL && budget > 0; budget--)` with one polygon expanded per iteration. The goal polygon reached in the loop returns 1 with the full path. Start polygon == goal polygon returns 1 at once. Exhaustion or an empty open list picks the node with the minimum `node[0x18] + node[0x16] / 16` (signed `>> 4` with rounding toward 0): closed list first, then open, ties keep the first. It writes the partial path toward that node and returns 0, which 0x66CB40 ignores. Budgets seen: 100 (scheme-2 move 0x43A580, FACTS 172), 500 / 1000 (`d^2 >= 2250000.0`, 0x9D565C) in 0x4BE770 / 0x4BED40; other callers per FACTS 1407 / i16. The budget is per call, not per frame and not time.

**Go spec.** `world.SearchOptions.MaxIterations` already implements the cap and the `h + g/16` partial (`world/path.go:213, 271-278`). The engine should pass the order's budget (100 / 500 / 1000 / 2000) as `MaxIterations` for the 0x505DD0 request instead of the default 4096. It should drop the `replanAt = clock + budgetMs` interval (`engine/ai_exec_t3.go:150-171`). Replace it with the original rule: request only when the unit's path list is empty (code 0 otherwise). For FOLLOW_UNIT, request only when idle-family (7a).

---

## Q8. Audio MaxDist and the BuggyStr2 strings

### 8a. Which MAX_DIST [C]

`0x50DB80(unit, actionRec, flag)` (`dq f 0x50DB80` l.31-80):
- Base row: `iVar9 = 0x4D0820(id & 0xFFFF)` (base id from actionRec+0x76).
- MAIN_CHAR test on the base row (+0x8A).
- Variant: `if (char)row+0x68 > 1: id += (int)i16 unit[0] % (int)(char)row+0x68`.
- Event: `0x4EEF00(0x800, 4, variantId, 1, unit, 1, x, y, z, *(base row + 0x79), 0, now+delay, now+delay, 1, 0, 0)`. **The event radius (+0x1F) is the BASE row MAX_DIST.**

Drain `0x4C0680` (dis 0x4C06D0-0x4C0767): `local_10 = 0x4D0820(event +8 = variant id)`. If `+0x2A == 0` and the duplicate test `0x4D00E0(pos)` passes, return 1 (dropped). If `+0x1F != 0` and `|listener(0xA57EF8+5) - pos| > +0x1F`, return 1 (culled). The source is then set up from the **VARIANT** row: loop bits `+0x85 & 3`, gain `vol * +0x69 * 0.01` (0x9D5344), max distance `+0x79`, reference `+0x75`, rolloff `+0x7D`.

Footsteps (id -99 path, l.159-188 of the dump) post `0x4EEF00(0x800, 4, rowId, 1, unit, 1, x, y, z, **0**, 0, now, now, 1, 0, 0)`, so **radius 0 = no range cull**. The cooldown test is the unsigned `row+0x81 < (uint)(now - unit+0x1D6 | +0x1D0)`. 0x509D70 has nothing to do with audio: it is `*(ECX+0x1B) = 1` (CK banner flag, FACTS 1460).

**Go spec.** `audio/system.go:425` (`s.post(v, a.Pos, row.MaxDist, ...)`) is correct: base MaxDist as the cull radius, variant row for the source. `audio/system.go:446` (footsteps) must pass radius `0`, not `row.MaxDist`.

### 8b. BuggyStr2 original counterpart [C], string content (part undecidable)

- **Writer** `0x483B90` (elem1B2) is called only by `0x483E00` (section 4: the S[+0xC] list loop at 0x483E5A and the embedded S+0x14 at 0x483E73). For `+0x1A2 != 0` it writes `put_short(strlen(+0x1A2)+1)` then `0x5872E0(*(+0x19E), strlen(+0x1A2)+1)`. That is the first string's pointer with the second string's length, so when the second string is shorter the bytes have no NUL. Go `BuggyStr2` reproduces this byte for byte (`copy(out, first)` into `len(second)+1`).
- **Reader** `0x483CA0` loads both strings with the stored length, so after an original load `+0x1A2` holds the first string's bytes. Those bytes are unterminated when the second string was shorter.
- **Setters:** `+0x19E` by `0x4CDE30` (`set_scenario_name`, built-in at 0x65AB10, VM case at 0x64CA8F); `+0x1A2` by `0x4CDF00` (`set_scenario_description`, 0x65AB50, 0x64CBEB). Both use `malloc(strlen+1)` and `strcpy`. The argument is VM node `+0x10` copied by `0x5A1440` (`strncpy(buf, s, 400); buf[400] = 0`) and returned unchanged by `0x417D90` (identity). The chain is byte-wise C strings, so lengths are CP1252 byte counts and a string is truncated at 400 bytes.
- **Data:** the only shipped callers are `script/scenario/S1L1_des.sce` and `S2L1_des.sce`, with `"[0009N]Arrive at the City of Orl\xE9ans."` (byte 0xE9). The matching `*EX.res` text is CP1252 too (`Orl\xE9ans`). **Byte-wise handling matters:** UTF-8 "é" is 2 bytes and would shift `strlen+1` by one.
- **UNDECIDABLE-STATIC:** whether VM node `+0x10` holds the raw literal (with the `[0009N]` prefix) or text already replaced from `<script>EX.res`. EX.res is loaded at runtime by `0x63F580` from 0x41CC80 / 0x41EA60. FACTS 787 shows raw `[nnnnN]` literals reaching `dialog_text`, but no static proof covers this built-in. To settle it, break at 0x4CDE30 and 0x4CDF00 entry in mission 1 (S1L1_des) and dump the C string at `[esp+4]`. Alternatively, hex-dump section 4 of a retail save made in S1L1 and check whether elem1B2 string 1 starts with `[0008N]`.

**Go spec.** `savecompat/views.go:420` already encodes with `EncodeCP1252` before `BuggyStr2`. Keep that. Also truncate to 400 bytes (`0x5A1440`). `engine/savegame.go:168-180` `saveText` replaces `[nnnnN]` keys with EX.res text before saving. Keep that only if the watchpoint above shows the original stores translated text; otherwise store the raw literal.

---

## FACTS lines

- [C] fog colour 0x614760 S terms: S = 0xA47E08+0x138 (live) or Lightning record +0x12C; per record 0x4A5BF0 calls 0x617EE0 (ECX = rec+0x12C) for defaults then reads .sca positionally: +0x00..+0x08 reflectance 0.0138/0.0113/0.008, +0x0C Rayleigh beta 6.95e-6/1.18e-5/2.44e-5, +0x18 Mie beta 2e-5/3e-5/4e-5, +0x24 3.7e-5/4.4e-5/6.5e-5 (defaults only, no file key), +0x30 DirectionXYZ normalised, +0x3C RGB = Red/Green/Blue, +0x48 = 100.0 constant, +0x4C Rayleigh, +0x50 Mie, +0x54 Inscattering, +0x58 G, +0x5C DistanceModifier | 0x614760,0x4A5BF0,0x617EE0 | C | i72#Q5
- [C] fog colour formula (closes h7 per-term open): ext = (S0C*S4C*100 + (S18+S24)*S50*100)*S5C; phase = S0C*5.9683104*S4C*(c^2+1) + S18*7.957747*S50*(1-g^2)/pow(2gc+1+g,1.5); col = (1-exp(-2000*ext))/ext*S3C..44*phase*S54*S48; byte = clamp then ftol; c = dot(flattened camera forward, S30); Day stage reference RGB (34,58,63) | 0x614760 | C | i72#Q5
- [C] 0x4A7F70 interpolates S+0x3C..0x44 and S+0x4C..0x5C at rate, S+0x30..0x38 at weight 1, never S+0x48 or S+0x00..0x2C; empty timer resets the delta record via 0x617EE0 (ECX obj+0x2C4) | 0x4A7F70 | C | i72#Q5
- [C] attention pop-up 0x4D8C10 draws with alpha ftol(float field): state 3 PANEL +0x53, CORN_TL/TR +0x47, CORN_BL/BR +0x4B, ICON_1/ICON_2/named portrait +0x4F, M000* portrait +0x57 at (ftol +9, ftol +0xD); states 4/5 everything +0x57; text count arg = ftol(+0x3B) - (first-1)*0x5E | 0x4D8C10 | C | i72#Q6
- [C] attention step 0x4ACE90 state 3: +0x4F += dt*0.5; if +0x4F>=200 +0x53 += dt*0.7; if +0x53>=230 +0x47 += dt*1.3; if +0x47>=255 +0x4B += dt*1.3 (each cap 255); state 4 when +0x4B>=255 at entry; state 4 typewriter +0x3B += dt*0.04, hold len*0x21 ms after last char and voice idle; state 5 +0x57 -= dt, state 6 the frame after 0 | 0x4ACE90 | C | i72#Q6
- [C] FOLLOW_UNIT 0x4BED40 acts only when the executing unit is in an idle-family action (0x508AB0: +0x215 in {1..6,8,0x43,0x59,0x5A}) and not in 0x510F80 {8,0x19,0x1C..0x22,0x46,0x49,0x53}; otherwise it returns with the order kept (no finish tests, no request) | 0x4BED40,0x508AB0,0x510F80 | C | i72#Q7a
- [C] 0x505DD0 non-share returns 0 without planning while the unit's own +0x432 list is non-empty, or when position == goal exactly; 2 when unit +0x339 == 0 or the plan is empty; share returns 3 for an empty guide list, a missing unit node or an empty copy | 0x505DD0 | C | i72#Q7c
- [C] 0x505DD0 budget arg = A* expansion cap per call: -> 0x66CB40 param_11 -> 0x66CE30 arg 12 ([ebp+0x34]) decremented per expanded polygon; on exhaustion the partial path goes to the min node[0x18] + node[0x16]/16 (closed list first) and 0x66CE30 returns 0 | 0x505DD0,0x66CB40,0x66CE30 | C | i72#Q7d
- [C] action sound events: cull radius event +0x1F = BASE row MAX_DIST (0x50DB80), source params gain/ref/max/rolloff/loop from the VARIANT row (0x4C0680 0x4D0820(event id)); cull only when +0x1F != 0 and distance > radius; footstep events post radius 0 (never range-culled) | 0x50DB80,0x4C0680 | C | i72#Q8a
- [C] elem1B2 strings: +0x19E set_scenario_name 0x4CDE30 / +0x1A2 set_scenario_description 0x4CDF00 via VM 0x5A1440 strncpy 400 + identity 0x417D90: raw byte C strings (CP1252, shipped "Orl\xE9ans"); writer 0x483B90 only from 0x483E00; reader 0x483CA0 restores str2 = first string's bytes | 0x483B90,0x483CA0,0x4CDE30,0x4CDF00 | C | i72#Q8b
