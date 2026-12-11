# i35: render, saves and audio leftovers, `.txr` grammar, weak FACTS lines

Method: text dump (`dq.py f / x / callers / g / s`), raw x86 (`dis.sh`) where x87 or `__ftol` arguments mattered, raw bytes read from the private exe copy that `dis.sh` creates (doubles and pointer tables the dump does not carry), and read-only checks of shipped files (`Resource\*.txr`, `Resource\GAMEPLAY.RES`, `map\**\*.map`, `model\select*.SMO`). No live Ghidra session was needed. Two helper scrapers walked every call of `0x633500` and `0x632A70` in the dump and resolved the literal arguments.

Scope note. The task list was wider than one pass could close. Everything below marked [C] was read from code with constants resolved. Items that were not reached are listed as such in section 6 and in the table of section 1; nothing is silently skipped.

Confidence tags: [C] read from code, [S] strongly supported, [H] inferred, [?] unknown.

---

## 1. Weak FACTS lines not attempted by i30e

Line numbers are those of i30e (the committed `FACTS.md`), so the rows can be matched to its table. Verdicts: CONFIRMED, REFUTED, SUPERSEDED (another [C] line already replaces it), PARTIAL, STILL OPEN (with blocker), NOT ATTEMPTED (not reached in this pass).

| Line | Fact (short) | Verdict | Evidence | Corrected value / Go impact |
|---|---|---|---|---|
| 23 | AST node type numbers | NOT ATTEMPTED | - | Needs the per-vtable ctor walk. |
| 35 | `exit` inside SCRIPT include | NOT ATTEMPTED | - | Exit chain `0x645D40`/`0x648C50`. |
| 36 | scenario flag banks `_2`/`_3` | NOT ATTEMPTED | - | - |
| 47 | CreateUnit `0x558A60` | NOT ATTEMPTED | - | - |
| 63 | mode roles 12, 13 | NOT ATTEMPTED | - | - |
| 66 | mode graph | PARTIAL | `0x6E4A20` state 5: `+0xBD == 0 -> 0x4D7E70(3)`, `+0xBD == 1 -> DAT_00A50098 = 1; 0x70D670()` | The 9 -> 3 edge through the end fade is confirmed (section 2.1). Other edges not re-read. |
| 68 | deactivate / activate | PARTIAL | `callers 0x586620` = `0x603EB0`, `0x603F20`, `0x7413E0` (two sites), `0x586210` | The environment-volume call in both paths is confirmed; the rest was not re-read. |
| 133 | mounted move `0x43D7A0` | NOT ATTEMPTED | - | Force line still open. |
| 134 | mounted turning `0x43DAB0` | NOT ATTEMPTED | - | - |
| 144 | camera slots, slot 1 role | NOT ATTEMPTED | - | - |
| 182 | minimap click | NOT ATTEMPTED | - | - |
| 234 | capped servo `0x6B1D80` | PARTIAL | `0x6B1D80:8` `*(param_1 + 0x2a8) = param_4`; `0x6B08E0` clears `+0x2AC` (i16) and `+0x2AE` (i32) | Setter offsets confirmed on the physics body. Force line `0x6A5472-0x6A5916` not disassembled. |
| 253 | order executor table | NOT ATTEMPTED | - | - |
| 254 | team propagation | NOT ATTEMPTED | - | - |
| 273 | citizen FOLLOW_UNIT / wander | NOT ATTEMPTED | - | - |
| 374 | sec18 residue | SUPERSEDED | Line 389 (h6 Q3.22) already explains the residue as uninitialised stack words | Write 0. Nothing new. |
| 380 | CONFIG fields | NOT ATTEMPTED | - | See section 3.5. |
| 381 | CONFIG `+0x98..` | NOT ATTEMPTED | - | - |
| 383 | CONFIG remaining defaults | NOT ATTEMPTED | - | See section 3.5. |
| 389 | sec18 territory record | NOT ATTEMPTED | - | - |
| 417 | fog colour | CONFIRMED and completed | `0x614760` lines 30-150; `dis 0x614BAF` `fimul dword [0xA19174]`; constants in section 2.3 | Promote to [C]; full formula in section 2.3. |
| 423 | other planes (slash, markers, decals) | PARTIAL | Slash trail geometry settled in section 2.9; materials not re-read | - |
| 426 | RS 0xF dead; fades [H] | REFUTED (fade part) | `FADE_IN1`/`FADE_IN2` are read only by `0x45FAE0` (HUD "CRITICAL" banner); `FADE_DUR` (`0xA3CC98`) and `FADE_OUT` (`0xA3CD2C`) have a writer and no reader | The screen fade is `0x6E47B0`, not script driven (section 2.1). The RS 0xF part was not re-read. |
| 428 | D3DRS numbers | NOT ATTEMPTED | - | - |
| 429 | draw order | NOT ATTEMPTED | - | - |
| 430 | misc render | NOT ATTEMPTED | - | - |
| 441 | `.AM2` trailer | NOT ATTEMPTED | - | - |
| 442 | `.MDA` layout, v3/v4 meaning U | SUPERSEDED | i30c Gap 4 and docs-wrong 1: v3/v4 are the position and normal deltas | Already corrected in the working copy. |
| 451 | MDA vertex order, "unused vec3" | SUPERSEDED | Same as 442 | Same. |
| 460 | pause openers / closers | NOT ATTEMPTED | - | - |
| 465 | in-game menu close | NOT ATTEMPTED | - | - |
| 469 | main HUD table | PARTIAL | `callers 0x45FAE0` = `0x6F9B60` only; 41 sprite calls in `0x6F9B60`, all RS 3 | The HUD also draws the critical banner (section 2.2), which the table lacks. |
| 473 | main menu | NOT ATTEMPTED | - | - |
| 474 | other panels | NOT ATTEMPTED | - | - |
| 479 | pause-capable interfaces | NOT ATTEMPTED | - | - |
| 485 | game page polarity | SUPERSEDED | i30a settled `+0x75` (On = 0) | - |
| 488 | options layout | NOT ATTEMPTED | - | - |
| 492 | h5 appendix pointer | n/a | Pointer line | - |
| 493 | `t_interf` / fonts | NOT ATTEMPTED | - | - |
| 494 | character details | NOT ATTEMPTED | - | - |
| 495 | inventory | SUPERSEDED | i29 | - |
| 497 | mission brief | NOT ATTEMPTED | - | - |
| 499 | workshop | NOT ATTEMPTED | - | - |
| 504 | `.map` loader "not located" | SUPERSEDED | Line 554 (i2): loader is `0x71BF10` | Delete or mark the line as historical. |
| 505 | minimap draw | NOT ATTEMPTED | - | - |
| 526 | `WAVE.RES` bank | NOT ATTEMPTED | - | - |
| 535 | voice bank | NOT ATTEMPTED | - | - |
| 543 | movie audio | NOT ATTEMPTED | - | - |
| 554 | portrait rule | NOT ATTEMPTED | - | - |
| 557 | wipe | PARTIAL | `0x6CA230`: five untextured quads `0x632A70(..., layer 10, tex 0, RS 3, 0, 0, 0)` and two `0x6332B0` blits at layer 10 | Layer and RS confirmed; timings not re-read. |
| 561 | minimap tiles | NOT ATTEMPTED | - | - |
| 564 | SMS ticker | NOT ATTEMPTED | - | - |
| 567 | HUD box A | NOT ATTEMPTED | - | - |
| 582 | sec18 / sec19 | NOT ATTEMPTED | - | - |
| 583 | sec15 fields | NOT ATTEMPTED | - | - |

Totals: 1 confirmed, 1 refuted, 7 superseded, 6 partial, 36 not attempted. The not-attempted rows stay on REMAINING B14.

---

## 2. Render

### 2.1 Full-screen fade

**ANSWER.** There is one mission-level screen fade and it is an untextured black quad drawn by `0x6E47B0` and stepped by `0x6E4A20`. It is opened by `0x6E4C00(kind)` and it is the mission-exit transition, not a script-driven effect.

- Draw: `0x632A70(0, 0, W-1, H-1, layer 1, colour ARGB(a,0,0,0), tex 0, RS 3, ci 0, ai 2, fi 0, -1, -1, -1, -1, 0)`.
- `a = trunc(255.0 * obj+0x15)` in states 0..3; states 4 and 5 draw the quad at alpha 255.
- In states 0..3 a text is drawn on top at (1000, 656) through `0x626080`, white with the same alpha, scale 1.0: string `0x4DE0C0()` when `obj+0xBD == 0`, `0x4DE0F0()` when it is 1.
- Opener `0x6E4C00(kind)`: `+0xBE = 1`, `+0xBD = kind`, background name `bg_qm` (kind 0) or `bg_qw` (kind 1), then tween `0x61F1B0(target 1, speed 6.0, 0, 0, delay 0)`.
- State machine (`+0xBB`, i16), one step per frame: 0 waits for value == 1.0; 1 -> 2; 2 calls `0x41C780(0)` and starts the tween back to 0 (`0x61F1B0(0, 6.0, 0, 0, delay 1000)`), -> 3; 3 waits for value == 0.0; 4 -> 5; 5: kind 0 -> `0x4D7E70(3)` (mode 3, main menu), kind 1 -> `DAT_00A50098 = 1; 0x70D670()`; then `0x6E4CC0()` and state 0.
- Callers of the opener: `0x4E5FC0` (world update), `0x70ACB0`, `0x6F3C90` (two sites), `0x6B7D50`.

**CONFIDENCE.** [C] for the quad, alpha formula (`dis 0x6E4808`: `fld 255.0 (0x9CFB68); fmul [ecx+0x15]; __ftol`), states and constants. [S] for the tween unit: the widget stepper `0x61F450` advances by `dt_ms / 1000.0 * speed`, so speed 6.0 means 0 to 1 in about 167 ms; the alpha stepper itself (`0x61F980`) was not read.

**Other full-screen untextured quads** (all `0x632A70` with tex 0; every one is black, RS 3):

| Function | Rect | Layer | Colour | Use |
|---|---|---|---|---|
| `0x6E47B0` | (0,0)-(W-1,H-1) | 1 | (0,0,0,a) | mission-exit fade above |
| `0x761340` | (0,0)-(W-1,H-1) | 1 | (0,0,0,a) | title card: `a` ramps `elapsed*255/inMs`, holds, ramps down over `outMs`; text scale 5.0 centred |
| `0x6B5E60` | (0,0)-(W-1,H-1) | 1 | (0,0,0,255) | game over backdrop (two sites) |
| `0x6CE450` | (0,0)-(1024,768) | 1 | computed | ending sequence |
| `0x70A8B0` | (0,0)-(1024,768) | 10 | (0,0,0,255) | main menu cover |
| `0x732BF0`, `0x737030` | (0,0)-(1024,768) | 9 | (0,0,0,255) | options sub-pages |
| `0x6CA230` | wipe strips | 10 | 0 | cut-scene wipe |
| `0x6E60F0` | (W/2,0)-(W-1,H-1) | 5 | 0x80C86400 | right-half tint panel |

**Go spec.** Add a `ScreenFade` object with the six-state machine above, alpha as a float 0..1 moved at 6.0 per second, drawn as a black quad at UI layer 1 with ordinary alpha blending. Kind 0 ends in the main menu, kind 1 in the `0x70D670` path. The "Loading"-style text fades with the quad.

### 2.2 Damage tint quad

**ANSWER.** No damage tint exists. Every untextured `0x632A70` call in the binary was enumerated (75 direct callers, table above for the full-screen ones) and none uses a red or hit-dependent colour. `FADE_IN1` / `FADE_IN2` (GAMEPLAY.RES section `CRITICAL`, both 200) are the timings of the HUD "CRITICAL" banner drawn by `0x45FAE0` (called only from the HUD draw `0x6F9B60`): sprite atlas `CRITICAL`, key sprite `CRITI_K`, grow-in over `FADE_IN1`, second phase `FADE_IN2`, then three `GLOW_IN1..3` phases with sprite `GLOW02`, centred at (W/2, H/2 - 100), layer 10; the same function draws the `HEAVYOFF` row at (18 + 45 i, H - 161). `FADE_DUR` (600) and `FADE_OUT` (350) are loaded and never read.

**CONFIDENCE.** [C] for the absence at the en2d call level and for the readers of the four globals (`x 0xA3CCFC`, `x 0xA3CCF8`: reads only in `0x45FAE0`; `x 0xA3CC98`, `x 0xA3CD2C`: one write each in `0x51C680`). [S] that no other path tints the screen, since en2d is the only 2D primitive (FACTS h7#0).

**Go spec.** Do not implement a hit flash. Remove any [H] note that ties `FADE_*` to screen fades. The critical banner is a new HUD element; its scale and alpha ramps were not disassembled (several `__ftol` arguments), so it needs one more pass before porting.

### 2.3 Fog colour (closes FACTS 417)

**ANSWER.** In `0x614760`, only when the sky plane's combine is 0x10, with `S` = the stage scatter record (`DAT_00A47F40`, or the Lightning stage record `DAT_00A47E10 + 300 + (idx-1)*0x18C` when `0x68C570()` is non-zero):

```
view  = camera forward (0x60C220 of view matrix), z := 0, normalised
c     = dot(view, S+0x30)                         // S+0x30 = sun direction
bR    = S+0x0C * (S+0x4C * 100.0)                 // Rayleigh, vec3
bM    = (S+0x18 + S+0x24) * (S+0x50 * 100.0)      // Mie, vec3
ext   = (bR + bM) * S+0x5C                        // extinction, vec3
bR1   = S+0x0C * (5.9683104 * S+0x4C)
bM1   = S+0x18 * (7.957747  * S+0x50)
g     = S+0x58
hg    = (1 - g*g) / pow(2*g*c + 1 + g, 1.5)
phase = bR1 * (c*c + 1) + bM1 * hg                // vec3
col_i = (1 - exp(-ext_i * 2000)) / ext_i * S[+0x3C + 4i] * phase_i     // i = r, g, b
col  *= S+0x54 * S+0x48
byte_i = col_i*255 > 255 ? 255 : (col_i*255 < 0 ? 0 : trunc(col_i*255))
fog   = ARGB(255, r, g, b)  -> 0x616C10
```

**CONFIDENCE.** [C]. Constants: 100.0 `0x9CF9C4`, 5.9683104 `0x9D9D38`, 7.957747 `0x9D9D34`, 1.5 literal `0x3FC00000`, 2.0 `0x9CF794`, 255.0 `0x9CFB68`. The distance 2000 is an integer global `0xA19174` multiplied with `fimul` (`dis 0x614BAF`, `0x614BDB`, `0x614C07`) and has no writer. Helpers: `0x60CC20` add, `0x60CD60` scalar*vec, `0x60CD00` vec*scalar, `0x428810` pow, `0x615160` exp.

**Go spec.** Compute the fog colour per frame with exactly this formula from the stage scatter record and use it as both fog colour and clear colour (FACTS 430). The view direction is flattened to the horizontal plane first, so looking up or down does not change the fog colour.

### 2.4 `scatter.nvo` constants, struct mapping (i30c Gap 7 [S])

**ANSWER.** The mapping is confirmed: scatter-state dword index `k` is stage record byte offset `4k - 0x20`. The same fields carry the same constants in the fixed-function formula of 2.3 and in the shader uploader `0x61D240`: `S[0x0B]` = stage `+0x0C` (Rayleigh, scaled by `S[0x1B]` = `+0x4C` and 5.9683104), `S[0x0E]` = `+0x18` (Mie, scaled by `S[0x1C]` = `+0x50` and 7.957747), `S[0x11]` = `+0x24`, `S[0x14]` = `+0x30` (sun direction), `S[0x17]` = `+0x3C` (sun colour), `S[0x1A]` = `+0x48`, `S[0x1D]` = `+0x54`, `S[0x1E]` = `+0x58` (g), `S[0x1F]` = `+0x5C`, `S[8]` = `+0x00` (terrain reflectance).

**CONFIDENCE.** [C] by cross-consistency of the two functions (identical field and constant pairs). The pointer assignment inside `0x61A8C0` was not read.

**Go spec.** One Go struct serves both the sky shader uniforms (i30c Gap 7) and the fog colour (2.3).

### 2.5 Per-widget render state of the `0x633500` call sites

**ANSWER.** The count in the old note was wrong: there are 846 call sites in 91 functions, not about 80. Signature: `0x633500(x, y, layer, sprite, atlas, colour, RS, ci, ai, fi, du1, dv1, du2, dv2, rot, x2, y2)`; it forwards to `0x632A70`. Every literal call site passes **RS 3**. The only variation is the alpha-op index `ai` and the filter index `fi`:

| (RS, ci, ai, fi) | Sites | Meaning |
|---|---|---|
| (3, 0, 0, 0) | 423 | default sprite |
| (3, 0, 2, 0) | 295 | alpha index 2 (tinted or faded sprites) |
| (3, 0, 2, 1) | 67 | same, filter index 1 (scaled or rotated sprites) |
| (3, 0, 0, 1) | 50 | default, filter index 1 |
| (3, 0, 1, 0) | 2 | `0x732C70`, `0x7370B0` (one each) |
| (4, 3, 3, 1) | 1 | `0x6628A0` |
| object fields | 7 | generic widgets `0x629BD0`, `0x6B4700`, `0x6B49B0` (2), `0x6F8970` (2), wrapper `0x622CC0` |

`ci`, `ai`, `fi` index the tables of FACTS 442 (`A@0xA1977C`, `B@0xA19790`, `C@0xA197A4`).

By interface (function: sites; all RS 3; "mix" = uses both `ai` 0 and 2):

| Interface | Functions (sites) |
|---|---|
| Main HUD, critical banner | `0x6F9B60` (41), `0x6F9970` (1), `0x45FAE0` (28) |
| Minimap | `0x70E500` (1), `0x70FBE0` (20), `0x7141A0` (9), `0x716010` (1), `0x718140` (1), `0x718540` (2), `0x71A3B0` (1) |
| F1 card, inventory, combo | `0x6F6280` (4), `0x6D6740` (2), `0x6EF9E0` (3), `0x6F4C40` (3), `0x6F5200` (4), `0x6F8970` (2, object) |
| Dialog, letter, message log, SMS | `0x63B830` (3), `0x6E05A0` (3), `0x6E1130` (1), `0x6E22E0` (6), `0x6E2AB0` (4), `0x6E6DC0` (11) |
| Brief / objective menu | `0x71F690` (2), `0x722990` (6), `0x723020` (4), `0x723870` (3), `0x7240F0` (1), `0x725870` (18), `0x72A620` (24), `0x72D120` (3), `0x72E480` (7) |
| Options pages | `0x732C70` (19), `0x735930` (3), `0x7370B0` (19), `0x739540` (8), `0x73B770` (3), `0x73E130` (4), `0x73E990` (4), `0x73EE40` (6), `0x73F490` (6), `0x73FDE0` (4) |
| Save / load | `0x753440` (3), `0x7538B0` (6), `0x754220` (4), `0x754A80` (6), `0x755120` (6) |
| Main menu, loading, title | `0x756430` (230), `0x75FBA0` (5), `0x760B70` (2), `0x763530` (7), `0x6FE660` (8), `0x6FFED0` (15), `0x702740` (6), `0x704260` (6), `0x704810` (5), `0x707E30` (8), `0x708760` (8) |
| Game over, victory, kill, ending | `0x6B5E60` (17), `0x6B7160` (11), `0x6B82D0` (6), `0x6B8DB0` (9), `0x6DF180` (14), `0x6CE450` (2), `0x6E80B0` (6) |
| Shop, barrack, armory, workshop, upgrade | `0x6C3690` (2), `0x6C4070` (2), `0x6BBCD0` (4), `0x6BDEA0` (11), `0x6C0570` (6), `0x6C0C00` (4), `0x6C1180` (11), `0x6C1C70` (3), `0x6EA310` (21), `0x6ED650` (6), `0x6EDCE0` (4), `0x6EE210` (4), `0x6EE790` (8), `0x6EEE90` (3) |
| Pop-ups, help, generic | `0x6D23B0` (4), `0x6D3CB0` (17), `0x6D53A0` (6), `0x6B23B0` (5), `0x6B3EC0` (4), `0x6B4700` (1), `0x6B49B0` (2), `0x62A9A0` (9), `0x629BD0` (1), `0x4D8C10` (19), `0x4450F0` (1) |

(Interface names follow the address ranges already named in FACTS and h5; the grouping is [S], the RS value is [C].)

The direct `0x632A70` sites (75) and the raw-texture blit `0x6332B0` (12 callers) also pass RS 3 wherever the argument is a literal.

**CONFIDENCE.** [C] for the literal arguments (scraped from the decompile; a variable argument was resolved to its last literal assignment before the call). [S] for the seven object-driven sites, whose constructors were not read.

**Go spec.** The UI needs one blend state: RS 3 for every sprite. Model the per-call differences as two small enums (`ai` 0/1/2 and `fi` 0/1) on the sprite draw call. Use `fi 1` wherever the original scales or rotates a sprite; the single RS 4 site (`0x6628A0`) is outside the interface code and can be ignored until its owner is identified.

### 2.6 Particle quad orientation and vertex layout (`0x67FAF0`)

**ANSWER.** `0x67FAF0(plane, _, _, emitterMatrix, rs, zbias, dt)` is called from `0x675E90` when the emitter definition's `E+0x13C == 0` (the other branch draws model particles).

Material (one per emitter, 0x54-byte record): texture `E+0xE1`; `+0x38 = rs | 0x10000 | (zbias << 4)` with `rs = I+0x60`, `zbias = I+0x62` (u16 each, emitter instance); `+0x34 = E+0x12C | 0x20000 | E+0x130`; `+0x40 = 2`; `flags &= 0xFFFFF0FF`.

Corner vectors, before scaling. `R` = camera matrix row 0 (`view+0x58`), `U` = row 1 (`+0x10`). Mode byte = `E+0x69`:

| Mode | Corners c0, c1, c2, c3 |
|---|---|
| 1 (face camera) | `-R-U`, `R-U`, `-R+U`, `R+U` |
| 2 | fixed YZ quad `(0,1,1)`, `(0,-1,1)`, `(0,1,-1)`, `(0,-1,-1)`, rotated by a single-axis rotation built from the camera pose (`0x6140A0` pose copy, `0x60BC50`) |
| 3 (velocity aligned, per particle) | default XY quad transformed by the basis rows `side = normalize(vel x (camPos - P.pos - emitterPos))`, `normalize(vel)`, `side x normalize(vel)`; the particle is skipped when the cross product is exactly zero |
| 4 (axis locked, once per draw) | default XY quad transformed by rows `axis x toCam`, `axis = normalize(E+0x6A)`, `(axis x toCam) x axis`; `toCam` from the camera position plus `(cos h, sin h) * 100.0` |
| 0 / other (fixed) | default XY quad `(-1,1,0)`, `(1,1,0)`, `(-1,-1,0)`, `(1,-1,0)` rotated so that +Z maps to `normalize(E+0x6A)`: axis `= (0,0,1) x dir`, applied only when `|axis| > 1e-5` |

All corners are then transformed by `inverse(emitterMatrix)` (the plane is drawn in emitter space).

Self rotation, when `E+0x8A != 0` (not in mode 4's cached branch): `P+0x40 += dt * P+0x44 * 360.0 * 0.017453292`, wrapped into [0, 2 pi); the corners are rotated by that angle about `E+0x8B` (vec3) in mode 0, otherwise about `R x U` (the view axis).

Vertices: stride 0x18 = `{f32 x, y, z; u32 colour; f32 u, v}`, four per particle, `pos = corner * (P+0x1C * 0.5) + P+0x54`. Colour bytes are `P+0x26, P+0x25, P+0x24, P+0x27` in memory order (the particle stores R, G, B, A; the vertex is D3D ARGB). Texture strip: `du = 1 / E+0x128` when the frame count is above 1, else 1; `u0 = P+0x7E * du`. Written order and UVs: `c0 (u0, 0)`, `c2 (u0, 1)`, `c1 (u0+du, 0)`, `c3 (u0+du, 1)`. Indices per particle: `(0,1,2)`, `(2,1,3)` on the written order.

**CONFIDENCE.** [C] for modes 1, 3, 0, the vertex layout, UVs, indices, material and the spin formula (360.0 `0x9CF9C8`, 0.017453292 `0x9CF884`, 2 pi double `0x9D8670`, 1e-5 double `0x9D5368`, 100.0 double `0x9D03C0`, 0.5 `0x9CF77C`). [S] for the rotation axis in mode 2 and the exact `toCam` vector in mode 4 (helpers `0x60C310`, `0x60CE20` not read). Note that `E+0x8A` (quad spin) is a different field from `E+0x9F` of i30c Gap 2 (orbit of the particle position).

**Go spec.** Build quads in emitter space with these five modes, size = half of the particle size per corner unit, byte colours, a horizontal texture strip, and the index pattern above. `dt` is the same value that `0x67F380` receives.

### 2.7 Light flicker `0x4AFD60` (corrects FACTS 459)

**ANSWER.** Record `[0]` mode, `[2]` direction, `[3]` min, `[4]` max, `[5]` speed, `[6]` phase start (ms), `[7]` phase length (ms).

Mode 1:
- `t = elapsed / length`, where elapsed counts up when direction is 1 and down otherwise.
- Phase start (no phase yet, or `t <= 0`): amplitude 0, direction 1. Phase end (`t >= 1`): amplitude `max - min`, direction -1. In both cases a new length is drawn: `base = trunc((max - min) * 1000.0 / speed)`, `length = trunc(base + (rand01 - 0.25) * 0.5 * base)`, so 0.875 to 1.375 times `base`.
- Otherwise amplitude `= (max - min) * t^4`.
- `value = clamp((rand01 - 0.5) * 1.0 * amplitude + min, min, max)`, written to every light of the group (`light+0x4C`) followed by `0x5C5C00`.

Mode 2: `value = clamp(value + dt_ms * speed / 1000.0 * direction, min, max)`; direction becomes 1 at min and -1 at max.

**CONFIDENCE.** [C]. `dis 0x4AFE46-0x4AFEA5`: `(max-min) * 1000.0 / speed -> __ftol`; `rand01 - 0.25 (0x9D525C)`, `* 0.5 (0x9CF77C)`, `fimul base`, `fadd base`, `__ftol`. `dis 0x4AFF5F`: `t*t` stored, squared again (t^4). `rand01` is `0x590660` (0..1), not `rand(min, max)` as FACTS 459 says.

**Go spec.** Because the random term is `rand01 - 0.5` and the result is clamped at `min`, the light sits exactly at `min` about half the time and otherwise flickers up to `min + amplitude / 2`. Use the mission RNG object `0xA45FA8`.

### 2.8 Selection indicator and grass materials

**ANSWER (selection).** `model\select.SMO`, `select2`, `select3`, `select4` are loaded as ordinary item models by `0x47DAC0` (after the unit section of a save is read, `0x47D8F0`) and by `0x51DCC0` (from `0x470D40`), each followed by `0x4B0EC0(id, 0, 0, 0)`. Neither loader writes a material field. The shipped files (read-only) each hold one object and one texture, `Slash_01.tga`, with trailer tags 1 and 2 carrying `-1, -1` and tag 0x300 zeroed. The indicators therefore use whatever the SMO loader assigns by default; no dedicated state exists at load.

**CONFIDENCE.** [C] for the loaders and file contents; [?] for the draw-time owner (the code that places the four models and may override RS was not found).

**ANSWER (grass).** Not re-read. The [S] statement of REMAINING B5 (model materials, no dedicated state) stands.

**Go spec.** Load the four indicators with `mesh.ParseSMO` and the shared `Slash_01` texture; keep the default model material until the placer is traced.

### 2.9 Slash trail (`0x688550` family), remaining [S] parts

**ANSWER.** The tangent helper is `0x6898D0(out, A, B, C, a)`: `T = (1 + a)/2 * (B - A) + (1 - a)/2 * (C - B)`. Every call site passes `a = 0`, so `T = (C - A) / 2` (Catmull-Rom). In the build loop the Hermite call is `0x688FD0(out, P0 = sample point, T0 = sample tangent (+0x3C), P1 = point of sample->next (+0x80), T1 = that sample's tangent, t)`: P0 is the current (newer) sample and P1 the older one.

**CONFIDENCE.** [C] (`0x6898D0` body; four call sites in `0x688550` and `0x6895C0`, last argument 0; argument order at `0x6889C0` lines 76-84).

**Go spec.** Tangents are central differences of neighbouring samples; subdivide from the newer sample toward the older one. The rest is i30c Gap 5.

### 2.10 Items not reached

Particle emission leftovers beyond i30c Gap 2 (only the `dt` hand-off was seen: `0x675E90` passes the same value to `0x67F380` and `0x67FAF0`), translucent actor restore path (`0x5AE590` users), the identity of the sector secondary plane and actor (`0x5F3FE0`), the `.AM3` runtime evaluator (`0x5B6B30`), the timed morph catch-up branch (`0x5C9350`), lightning and cloud use (`0x547140`), and the corona fade (already [C] in FACTS 460). These stay as i30c left them.

---

## 3. Saves

### 3.1 Sections 7 and 13: stale bytes

**ANSWER (section 13, units; reader `0x47D8F0`, element `0x47DE30`).** Header: i16 `+0x2E`, 4 x i16 `+0x30`, 4 x i16 `+0x38`, long slot count, then per slot a short flag and the element. The element is `rec[0x432]` followed by sub-records. After the raw read, `0x47E300` discards these fields:

| Offset | Treatment |
|---|---|
| `+0x22`, `+0x26` (i32) | zeroed |
| `+0x299` (i32) | recomputed: 0 when the unit type's `+0x125` is 0, else `*(0x484540(type+0x125) + 0x22)` |
| `+0x2ED`, `+0x2EE` (u8) | zeroed |
| `+0x2F1 .. +0x331` (17 x i32) | zeroed |
| `+0x339`, `+0x33D`, `+0x341`, `+0x345`, `+0x349`, `+0x34D` (i32) | zeroed |
| `+0x357` (u8) | zeroed |

Pointer fields are presence flags only (non-zero means a sub-record follows) and are replaced: `+0x33` (team object 0x58), `+0x1C1` (0x1E object), `+0x2A1` (order queue 0x3E), `+0x335` (followed by a short id resolved through `0x420240`). `+0x378` and `+0x37C` are re-allocated and filled with `type+0x1AD` longs each when that count is above 0. After the unit records the reader reloads the four selection models (`0x47DAC0`).

**ANSWER (section 7, nations; reader `0x47FB30`, element `0x47F800`).** Header: long `+0x2E`, long slot count; per slot a short flag and `rec[0x1545]`, then 20 x `rec[0xF4]`, then three i16 lists. The stale fields are the three list pointers `+0x1531`, `+0x1539`, `+0x1541` (non-zero test only, then re-allocated with capacities `+0x152F`, `+0x1537`, `+0x153F` and filled with `+0x152D`, `+0x1535`, `+0x153D` shorts).

**CONFIDENCE.** [C] for both readers. Sections 9 (facilities, reader `0x480CE0`, classes created by kind with virtual reader `vtbl+0x58`) and 10 (items, reader `0x4820D0`, object sizes 0xDB, 0xCE, 0xCE, 0xEF, 0xC2, 0xCD, 0x107, 0xCE, 0xC2 by class) were not audited: the per-class virtual readers were not read.

**Go spec.** When writing section 13, emit 0 for every field in the table, any non-zero value (1) for the four presence pointers when the sub-record follows, and 0 for `+0x378`/`+0x37C`. When writing section 7, emit 1 or 0 for the three list pointers according to presence. A byte-compare harness should mask exactly these offsets.

### 3.2 Unit record `+0x2A5 .. +0x2D6` (Q4.5 "padding")

**ANSWER.** These bytes are not padding. They are two 25-byte task blocks:

| Block offset | Type | Field |
|---|---|---|
| +0x00 | i32 | task id |
| +0x04 | i8 | priority (compared in `0x527F10`: a new order wins when the stored value is lower) |
| +0x05, +0x09, +0x0D | i32 | task parameters 1, 2, 3 (`0x652190(unit, n)`) |
| +0x11 | u32 | expiry on the game clock; 0 = none (`0x527F10`: `+0x2B6 != 0 && +0x2B6 < DAT_00A500BA` lets a new order in) |
| +0x15 | i32 | task value (get `0x652280`, set `0x6522F0`) |

The current block is at unit `+0x2A5` (fields `+0x2A5`, `+0x2A9`, `+0x2AA`, `+0x2AE`, `+0x2B2`, `+0x2B6`, `+0x2BA`), the saved block at `+0x2BE` (same layout, ending at `+0x2D6`; `+0x2D7` is the target field already known). `0x432300` (control hand-over) copies current to saved for the unit that is taken over, when `task != 0 || p1 == 0`, and saved to current for the unit that is released, unless `saved.task == 0 && saved.p1 != 0`; both copies are 6 dwords plus 1 byte.

**CONFIDENCE.** [C] for the layout and the copy; [S] for the names "priority" and "expiry".

**Go spec.** Model `Unit.Task` and `Unit.SavedTask` as this struct and serialise them at these offsets. Readers that use the leader's block when the unit's own task is 0 (`0x652190`) already exist in FACTS.

### 3.3 `.map` trailing flag bytes and `*w.map`

**ANSWER.** The "3 bytes per flag" worry is refuted. The record reader `0x588A80` works in length-prefix mode while the file object's byte `+0x105` is set, and the loader `0x71BF10` clears that byte around the two flag reads (`local_1bf = 0; read 1; read 1; local_1bf = 1`, where `local_1bf` is the file object's `+0x105` on the stack). The two flags are therefore two raw bytes, and the 164-byte stride is exact. In prefix mode a read is: u16 `L`; when `L != 0` read `min(n, L)` bytes and skip the rest; zero-fill up to `n`.

Shipped files (37, read-only): 33 with stride 164, three empty (`S1L1w`, `S3L1w`, `S5L1w`, 4 bytes), one with stride 162 (`scenario2\S2L1w.map`, 328 bytes, 2 records). In all 166 records of the 164-byte files the last four bytes (w high word and both flags) are zero.

`S2L1w.map` is a malformed file for this reader. Emulating the original reader on it: record 0 parses (`e_camp`, icon `e_camp`, type 0, (7413, 3505, 700, 0)) but its flags are taken from the first two bytes of record 1, so flag0 = 0x40 (non-zero, the pulsing path) and flag1 = 0; record 1 then starts two bytes late, reads the prefix 0x6366 (`fc`), skips past the end of the file and comes out empty.

**CONFIDENCE.** [C] for the reader and loader; the file survey and the emulation are direct. [S] for the visible effect, because whether a zone named `S2L1w` is ever loaded was not checked.

**Go spec.** Parse `.map` with a fixed 164-byte stride, flags as raw u8. For 1:1 behaviour on `S2L1w.map` reproduce the original result (record 0 pulsing, record 1 empty) rather than the "stride 162" reading of i2; if the zone is never loaded the difference is invisible. flag0 non-zero selects the pulsing icon path (i2 1.5); flag1 has no reader in the loader.

### 3.4 Fog-of-war mask and destructible state

**ANSWER.** The fog mask is not saved: it is a 200x200 buffer owned by the minimap object, cleared and rebuilt on every world tick (`0x70EC50`, FACTS 564), and none of the 20 section writers belongs to the minimap. Destructible state: [?]. Item HP lives at item `+0xC2` in the structure classes (i30a), which is beyond the 0xBE base record but inside the class-sized objects of section 10 (0xC2 to 0x107 bytes); whether the per-class virtual reader stores the tail was not read.

**CONFIDENCE.** [S] for the mask (by construction; the section list is closed); [?] for item HP and damage level.

**Go spec.** Do not serialise the fog mask; rebuild it on the first tick after load. Leave item HP persistence open until the section 10 class readers are read.

### 3.5 News and throw-item bodies, aux CONFIG toggles

Not reached. The element sizes (0x52, 0x6C) and the reader fix-ups in FACTS 404/406 stand; no field was added.

---

## 4. Audio

### 4.1 Environment stream player (`0x586xxx`)

**ANSWER.** The `0x586` object is a three-channel streamed ambience player (devices `DAT_00A5CFA0`, `A4`, `A8`).

- `0x586210(id, channel, mode)`: needs `1 <= id <= DAT_00A45D20` and the channel device; stops the channel (`0x5861A0`), opens `MUSIC\<rec+0x13>` from the music table (`0x4D8BE0(id)`), stores id (`[ch+1]`), mode (`[ch+4]`), start time (`[ch+10]`), fade budget 5000 (`[ch+0xD]`), applies the environment volume (`0x586620`) and plays.
- Modes: 0 one-shot, 1 loop (per frame `0x5866D0` restarts the stream when its state is 3 or 4), 2 fade-out (gain `= volume * 0.01 * remaining / 5000.0`, `remaining -= dt_ms` once per frame).
- `0x5864F0(id, channel)` = "is this id (or anything when id is 0) still playing on the channel".
- `0x586620(v)`: stores the volume and sets gain `v * 0.01` on all three devices.

Channel choice in the music director `0x4E6FE0` (confirms FACTS 595 and adds the numbers): base id = `0x4B3940(4, 4, 0)` when it rains (`0x41BF10(1)`), else `0x4B3C70(4, gameMinute)`.
- Channel 0: the base id, looping (mode 1). No base id stops channel 0.
- Channel 1, one-shot, only when `now > lastStart[1] + interval`: in a city `0x4B3940(5, 7)` during battle else `(5, 6)`; outside a city `(5, 9)` during battle else nothing. Then `interval = 30000 + rand(30000)` ms.
- Channel 2, one-shot: in a city `(5, 8)` when the interval has passed, `interval = 30000 + rand(30000)`; outside a city only when `sys+0x152 != 0` and the interval has passed: `0x4B3940(5, rec(base)+0x60)`, `interval = 60000 + 2 * rand(30000)`.
- The interval variable (`0xA5CD90`) is shared by channels 1 and 2; the start stamps (`0xA5CD9C`, `0xA5CDA0`) are separate.
- When a channel's wanted id differs from the one it is set to, the director calls `0x5868F0(2, channel)` (fade-out mode) instead of cutting.
- All channels stop in game modes 1, 3, 12, 14, 15, on defeat (`DAT_00A59298 == 2`), during the ending, and while the listed UI states are open.

**CONFIDENCE.** [C] for the player and the selection constants; [S] for the meaning of the `0x4B3940` class arguments (rows of the E table, not re-read).

**Go spec.** `internal/audio`: three ambience channels with modes loop, one-shot and 5000 ms linear fade-out; the shared randomised interval; channel 2 outside cities gated by the script flag.

### 4.2 `set_attention_call_message_voice`, `set_music_side_environment_enable`

Already [C] in FACTS 591 (i19); not re-derived. The second handler's flag `sys+0x152` is the gate seen in 4.1 (channel 2 outside cities), which agrees with that line.

---

## 5. `.txr` formatter `0x5A31E0`

### 5.1 Grammar

**ANSWER.** The string is scanned twice. Pass 1 finds the highest argument number and the class of each argument (int, string, double); arguments are then taken from the caller's list in index order 1..max, one dword each (two for a double, one skipped dword for an index that no code references). If the string has no code and no `%%`, it is returned unchanged.

Syntax: `%%` -> `%`. `%` followed by a non-digit -> `%`, and that following character is dropped [S]. Otherwise `%N[,S]T` with decimal `N`, optional decimal style `S` (0 or absent = default), type letter `T`.

| Code | Argument | Output | Example |
|---|---|---|---|
| `%Nd` | int | `0x5A2BF0(v, S or 1)` | `%1d` of 1500 -> `1,500`; of -7 -> `(7)` |
| `%Nz` | int | as `d`, nothing when `v == 0` | `%3z` of 0 -> empty |
| `%Nr` | int | roman numeral `0x5A2D70(v)`; nothing when `v == 0`; valid only for `N` 1..8 | `%1r` of 1949 -> `MCMXLIX` |
| `%Nf` | double | `0x5A29A0(v, S or 1)` | `%1f` of 12.5 -> `12.50`; of 1234.5 -> `1,234` |
| `%Ns` | string | inserted as is | - |
| `%Nj{a\|b\|c}` | int | the v-th alternative, 1-based; out of range -> nothing | `%2j{January\|...}` |
| `%Np{one\|many}` | int | v is 0 or 1 -> first, else second | `%2p{minute\|minutes}` |
| `%Nq{zero\|one\|many}` | int | 0 -> first, 1 -> second, else third | `%3q{\| and \| and }` |
| `%N?{a\|b}` | int | 0 -> second, else first [S] pending decompile re-read (corrected during Go tranche, 2026-12-12); earlier text: 0 -> first, else second | `%5?{her\|...}` |

`N` outside 1..9 for a selector code skips the `{...}` group and prints nothing.

Style number `S` (integer codes `d`, `z`; `f` uses only 2 and 3):

| S | Effect |
|---|---|
| 1 (default) | thousands commas |
| 2 | `$` prefix, commas |
| 3 | `%` suffix, commas |
| 4 | no commas |
| other | as 1 |

Integer formatter `0x5A2BF0` [C]: negative values print the absolute value inside parentheses, `(` first and `)` last (the closing parenthesis is confirmed: `if (local_38 < 0) *p++ = ')'`), order `(` `$` digits `%` `)`.

Float formatter `0x5A29A0` [C for the logic, S that `0x7C616E` is `_fcvt`]: digits from the CRT conversion with 2 decimals; `(`...`)` for negatives (compare against 0.0), `$` for style 2; integer digits with commas always (style 4 does not suppress them here); `0` when there are no integer digits; the two decimals `.dd` (zero padded) are printed only when `-1000.0 < v < 1000.0`; `%` for style 3.

Roman formatter `0x5A2D70` [C]: decimal digits of the value, each looked up in a per-position table (pointer tables at `0xA16894` units, `0xA168BC` tens, `0xA168E4` hundreds, `0xA1690C` thousands; the code indexes with the ASCII digit, hence the bases `0xA167D4` etc. in the decompile). Table contents read from the image: `"", I, II, III, IV, V, VI, VII, VIII, IX`; `"", X, XX, XXX, XL, L, LX, LXX, LXXX, XC`; `"", C, CC, CCC, CD, D, DC, DCC, DCCC, CM`; `"", M, MM, MMM` and six empty strings. Values of 4000 and above lose the thousands digit above 3; digits beyond the fourth position print nothing. Values below 1 print nothing.

**CONFIDENCE.** [C] throughout except the two [S] notes. This closes the [H] items of i30c Gap 1 (`r` is roman; `f` prints two decimals).

### 5.2 Codes used by shipped text

Scan of `Resource\t_basic.txr` and `Resource\t_interf.txr` (read-only):

| Code | Count | Example line |
|---|---|---|
| `%Nd` | 48 | `1\|DATE\|1\|%2j{January\|...\|December} %1d, %3,4d` |
| `%Nq` | 32 | `12\|TSA\|2\|%2d %2p{minute\|minutes}%3q{\| and \| and }%3z%3q{\| second\| seconds}` |
| `%Ns` | 25 | `2\|BUY\|2\|%1s's Inventory` |
| `%Np` | 21 | `11\|TSA\|1\|%3d %3p{second\|seconds}` |
| `%Nz` | 16 | same TSA lines |
| `%%` | 9 | `8\|GMSG\|2\|Press %%1s to talk to %1s.` |
| `%Nj` | 7 | DATE lines, `289\|CHARMOVE\|1` |
| `%N,4d` | 3 | year in the DATE lines |
| `%N?` | 1 | `289\|CHARMOVE\|1\|...%5?{her\|...` |

Not used by shipped text: `r`, `f`, styles 2 and 3. The `%%1s` lines show that some strings are formatted twice (first pass leaves `%1s` for a second pass).

**Go spec.** `internal/ui/text.go`: implement the table of 5.1; `FormatInt(v, style)` with parentheses for negatives; `z`, `q`, `?`, `j` as above; `r` and `f` can be implemented from 5.1 without a runtime check but are dead in shipped data. Keep double expansion working: `%%` must yield a single `%` so that a second call sees a code.

---

## 6. Not reached in this pass

- 36 of the weak FACTS rows (section 1).
- Render: critical-banner ramps, selection indicator placer, grass, particle emission leftovers, `0x5AE590` restore path, `0x5F3FE0` object identity, `.AM3` evaluator, morph catch-up, lightning and cloud use.
- Saves: sections 9 and 10 per-class readers (hence destructible state), news and throw-item bodies, aux CONFIG toggles.

---

## 7. FACTS lines to add / correct

Add:

- i35: mission-exit screen fade = black untextured quad `0x632A70(0,0,W-1,H-1, layer 1, ARGB(a,0,0,0), tex 0, RS 3, ci 0, ai 2, fi 0)`, a=trunc(255.0*obj+0x15); opener 0x6E4C00(kind) tween to 1 at 6.0/s; states +0xBB 0..5: wait 1.0, 1, 0x41C780(0) + tween to 0 (delay 1000), wait 0.0, 4, exit (kind 0 -> mode 3, kind 1 -> 0x70D670); text at (1000,656) with the same alpha | 0x6E47B0,0x6E4A20,0x6E4C00 | C (tween unit S) | i35#2.1
- i35: no damage tint quad exists: all untextured full-screen 0x632A70 sites are black (0x6E47B0, 0x761340 title card, 0x6B5E60, 0x6CE450, 0x70A8B0, 0x732BF0, 0x737030, 0x6CA230); FADE_IN1/FADE_IN2 (200/200) are the HUD CRITICAL banner timings (0x45FAE0, sprites CRITICAL/CRITI_K/GLOW02/HEAVYOFF, called from 0x6F9B60); FADE_DUR and FADE_OUT have no reader | 0x45FAE0,0x51C680 | C | i35#2.2
- i35: fog colour 0x614760: c=dot(flattened view dir, S+0x30); bR=S+0x0C*S+0x4C*100; bM=(S+0x18+S+0x24)*S+0x50*100; ext=(bR+bM)*S+0x5C; phase=S+0x0C*5.9683104*S+0x4C*(c*c+1)+S+0x18*7.957747*S+0x50*(1-g*g)/pow(2*g*c+1+g,1.5), g=S+0x58; col_i=(1-exp(-ext_i*2000))/ext_i*S[+0x3C+4i]*phase_i*S+0x54*S+0x48; byte=clamp(trunc(col*255)); 2000 = int 0xA19174 (fimul, no writer) | 0x614760 | C | i35#2.3
- i35: scatter state dword k = stage record offset 4k-0x20 (cross-checked between 0x61D240 and 0x614760) | 0x61D240,0x614760 | C | i35#2.4
- i35: 0x633500(x,y,layer,sprite,atlas,colour,RS,ci,ai,fi,du1,dv1,du2,dv2,rot,x2,y2) has 846 call sites in 91 functions (not ~80); every literal site uses RS 3; (ci,ai,fi) = (0,0,0) 423, (0,2,0) 295, (0,2,1) 67, (0,0,1) 50, (0,1,0) 2; one RS 4 site (0x6628A0, 3,3,1); 7 sites read RS from widget fields | 0x633500 | C | i35#2.5
- i35: particle quads 0x67FAF0: material +0x38=I+0x60|0x10000|(I+0x62<<4), +0x34=E+0x12C|0x20000|E+0x130, +0x40=2; mode E+0x69: 1 camera (-R-U, R-U, -R+U, R+U), 2 YZ quad turned by camera pose, 3 velocity aligned (side=vel x toCam), 4 axis E+0x6A locked, else XY quad with +Z turned to E+0x6A; corners through inverse(emitter matrix); spin E+0x8A: P+0x40 += dt*P+0x44*360*0.017453292 wrap [0,2pi) about E+0x8B (mode 0) or R x U; vertex 0x18 {pos=corner*size*0.5+P+0x54, ARGB from P+0x24 RGBA, u=frame/E+0x128, v 0/1}; indices (0,1,2),(2,1,3) | 0x67FAF0,0x675E90 | C (modes 2 and 4 details S) | i35#2.6
- i35: slash trail tangent 0x6898D0(out,A,B,C,a): T=(1+a)/2*(B-A)+(1-a)/2*(C-B), all callers a=0 (Catmull-Rom); Hermite 0x688FD0 P0 = newer sample, P1 = sample->next (+0x80) | 0x6898D0,0x688FD0 | C | i35#2.9
- i35: selection indicators model\select, select2, select3, select4 loaded as plain item models (0x47DAC0 after the unit section load, 0x51DCC0), no material write at load; each file = one object, texture Slash_01.tga | 0x47DAC0,0x51DCC0 | C (draw-time owner U) | i35#2.8
- i35: sec13 unit element 0x47DE30: rec[0x432] then 0x47E300 zeroes +0x22,+0x26,+0x2ED,+0x2EE,+0x2F1..+0x331 (17 dwords),+0x339..+0x34D (6 dwords),+0x357 and recomputes +0x299 from the type; presence pointers +0x33,+0x1C1,+0x2A1,+0x335 replaced; +0x378/+0x37C re-allocated with type+0x1AD longs each | 0x47DE30,0x47E300 | C | i35#3.1
- i35: sec7 nation element 0x47F800: rec[0x1545] + 20 x rec[0xF4] + three i16 lists; pointers +0x1531/+0x1539/+0x1541 are presence flags (counts +0x152D/+0x1535/+0x153D, capacities +0x152F/+0x1537/+0x153F) | 0x47F800,0x47FB30 | C | i35#3.1
- i35: unit task blocks (25 bytes: i32 task, i8 priority, i32 p1, p2, p3, u32 expiry, i32 value): current at +0x2A5, saved at +0x2BE..+0x2D6; 0x432300 copies current->saved on take-over (task!=0 || p1==0) and saved->current on release (unless saved.task==0 && saved.p1!=0); corrects Q4.5 "padding" | 0x432300,0x652190,0x527F10,0x652280,0x6522F0 | C (field names S) | i35#3.2
- i35: .map flags are two raw bytes: loader 0x71BF10 clears the file's prefix-mode byte (+0x105) around the two 1-byte reads; prefixed read 0x588A80 = u16 L, read min(n,L), skip rest, zero-fill; stride is always 164; S2L1w.map (stride 162) is mis-parsed by the original: record 0 gets flag0=0x40, record 1 empty | 0x71BF10,0x588A80 | C (whether the zone loads S) | i35#3.3
- i35: env stream player: 0x586210(id,channel,mode) file MUSIC\<rec+0x13>, modes 0 one-shot, 1 loop, 2 fade-out 5000 ms (gain=vol*0.01*remaining/5000); 0x5864F0 playing test; director intervals: channels 1 and city channel 2 30000+rand(30000) ms, non-city channel 2 60000+2*rand(30000) ms, shared interval 0xA5CD90, stamps 0xA5CD9C/0xA5CDA0; id change fades (0x5868F0(2,ch)) | 0x586210,0x5866D0,0x5864F0,0x4E6FE0 | C | i35#4.1
- i35: .txr `r` = roman numerals (tables 0xA16894/0xA168BC/0xA168E4/0xA1690C, thousands up to MMM, only for argument numbers 1..8, nothing for 0); `f` = 0x5A29A0: two decimals only when |v|<1000, commas always, $ style 2, % style 3, parentheses for negatives; neither is used by shipped text | 0x5A2D70,0x5A29A0 | C | i35#5.1
- i35: .txr shipped usage: %Nd 48, %Nq 32, %Ns 25, %Np 21, %Nz 16, %% 9, %Nj 7, %N,4d 3, %N? 1; `%%1s` lines are formatted twice | 0x5A31E0 | C | i35#5.2

Correct:

- FACTS "i30b: light flicker 0x4AFD60": the random term is rand01 (0x590660), not rand(min,max): value=clamp((rand01-0.5)*amplitude+min,min,max); amplitude=(max-min)*t^4; phase length=trunc(base+(rand01-0.25)*0.5*base), base=trunc((max-min)*1000/speed); confidence S -> C | 0x4AFD60 | C | i35#2.7
- FACTS "RS 0xF ... fades: no dedicated quad (FADE_IN1/2, FADE_OUT, FADE_DUR strings, script-driven, RS 3 coloured quad) [H]": replace the fade clause with the two i35 lines above (dedicated function 0x6E47B0; FADE_* are not screen fades).
- FACTS "i30c: .txr integer style 0x5A2BF0 ... C (closing parenthesis S)": closing parenthesis confirmed, plain C.
- FACTS "Fog colour (0x614760 ...) | S": promote to C and point to i35#2.3.
- FACTS ".map loader NOT located by h5": mark superseded by the i2 line (0x71BF10).
- FACTS ".MAP file: ... record stride 164 (S2L1w 162 = no 2 trailing flag bytes ...)": the reader has no 162-byte form; see the i35 .map line.
- FACTS "Open h7" (both copies): remove fog colour constants, per-widget RS, fade/damage tint, particle quad orientation and vertex layout; keep height fog, select*.SMO draw-time materials.
- REMAINING B5: "~80 0x633500 call sites" is 846; B8: Q4.5 padding is the task block pair.
