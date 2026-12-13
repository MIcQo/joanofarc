# i56: second guess sweep, search line of sight, implementer errors, RTS right-click, pause

Static analysis of joan.exe (text dump `~/ghidra-dump/joan`, raw disassembly via `dis.sh`). Nothing was run. Tags: [C] read directly, [S] strong inference, [H] guess.
Line numbers refer to the tree of 2026-12-13. The Go agent is editing `internal/**` in parallel, so identify a row by file plus guess text.

## Q1. Guess sweep

ANSWER: `grep -rn "\[H\]" internal --include='*.go'` lists 183 marker lines. 132 of them were already judged in i50 to i55 (Appendix A), and the remaining 51 are judged below.

| Verdict | Count |
|---|---|
| CONFIRMED | 9 |
| WRONG | 16 |
| UNDECIDABLE | 6 |
| PORT | 13 |
| NOT JUDGED | 7 |
| **Total** | **51** |

Mixed rows count once: row 26 (half confirmed, half wrong) counts as WRONG, row 39 (half confirmed, half open) as UNDECIDABLE. NOT JUDGED rows (33, 43-48) are decidable from the dump but their handlers were not reached in this pass; each names the function to read.

Count check: 51 + 132 = 183 = the marker lines listed. The count is by lines; a few lines carry two [H] tags and count once.

i55 had judged 117 rows. One of them (`particles.go:216`) no longer exists. Two (`carry_over.go:177`, `hero_t5.go:145`) are re-judged here because the last commit (2129ef7) changed them. That leaves 115 i55 rows, plus 17 rows from i50 to i54, for 132.

The last commit's quit-fade markers are in `engine/frontend.go`, not in `engine.go`, which has no marker.

CONFIDENCE: high for the C rows, medium for the S rows.

| # | file | guess | verdict | evidence / correct rule (Go spec) |
|---|---|---|---|---|
| 1 | engine/frontend.go:428 | the quit tail also closes the armory and the 0x6F7E90 screen | CONFIRMED [C] | 0x4E5FC0 `+0x151` tail: 0x6BA890 -> 0x6BA810 (armory close), 0x430340 -> 0x6F7E90. Not yet ported. |
| 2 | engine/frontend.go:77 | modes without the fade (movies, loading, credits) quit at once | **WRONG** (credits [C]; movies/loading [S]) | The fade start 0x6E4C00(1) in the 0x4E5FC0 `+0x151` tail has no mode test, and 0x6E4A20 (fade tick) runs in every mode. The fade runs states 0..5 (0x61F1B0, 1000 ms fade out), then sets DAT_A50098 = 1 and calls 0x70D670. Credits (mode 0xF, 0x6B5900) run inside 0x4E5FC0, so they fade. Movies and loading fade only if their loops pump 0x4E5FC0, which was not checked. Go: credits fade before quitting; keep movies/loading as they are until their WM_CLOSE path is read. |
| 3 | engine/play.go:462 | the party hero slots 5..8 have no port switch target | CONFIRMED [C] | 0x4404C0 maps idx 5..8 to ORLEAN / charlie7 / arthur_de_richemont / FLAVY. The switch 0x432300 runs only if 0x42FF90(unit) finds the type in the static party table 0x9F861C, which holds JOAN_OF_ARC, JEAN_DE_METZ, LAHIRE and ALENCON (stride 0x104, read-only data with no writer). |
| 4 | animation/rebase.go:141 | matrix inverse behaviour | UNDECIDABLE | `matrix_inverse` lives in v3d_87.dll (shipped, not in the dump). Settle by disassembling its export from the install copy. **Correction 2026-12-13 (i57 D12, [C]):** settled WRONG, not undecidable: a singular matrix (or any det whose float reciprocal overflows) returns all 16 elements 0xCCCCCCCC (-107374176.0f), not identity; the DLL export was disassembled from the install copy. |
| 5 | animation/rebase.go:251 | out-of-range read | PORT | The original reads past the array, which is undefined; the Go guard has no equivalent. |
| 6 | engine/ai_shoot.go:41 | the aim test uses the direction from the unit position, not the hand point | **WRONG** [S] | See detail D6 below. |
| 7 | engine/audio_play.go:335 | heroPlace needs no throttle | CONFIRMED [C] | The 4000 ms throttle (stamp +0x21, l.95) gates only the enter/leave messages 0x4DD720.. ; unit+8 is written every tick. |
| 8 | engine/bow_aim.go:416 | J range branch only toggles | CONFIRMED [C] | 0x432D30 l.319 runs only 0x42A810, like K (0x4343E0 l.289). |
| 9 | engine/bow_aim.go:444 | range-mode end triggers | **WRONG** (incomplete) [C] | See detail D9 below. |
| 10 | engine/camera_collide.go:401 | collision simplification | PORT | No original counterpart. |
| 11 | engine/destructible.go:127 | (port structure) | PORT | |
| 12 | engine/destructible.go:128 | keg blast hits every unit in radius | **WRONG** [C] | See detail D12 below. |
| 13 | engine/destructible.go:21 | (port structure) | PORT | |
| 14 | engine/facility_play.go:509 | port status note | PORT | |
| 15 | engine/facility_screens.go:26 | barrack/workshop opener precedence | **WRONG** [S] | 0x4343E0 l.148-149 calls both openers (0x43BFE0 -> 0x6C0310(1); 0x43C080 -> 0x6ED3E0(1)). Each opens its own screen independently, so there is no precedence. |
| 16 | engine/mission_preview.go:427 | the fading actor uses alpha ref 4 | CONFIRMED [S] | Fading actor material flags \|= 0x100 -> ALPHAREF 4 (FACTS l.204/494/496). |
| 17 | engine/mission_preview.go:55 | bow palette in preview | UNDECIDABLE | Settle by tracing who plays a clip on the bow item actor during SHTLOAD, or by a capture of the preview. |
| 18 | engine/mount_play.go:201 | action 0 during the dismount | **WRONG** [C] | 0x4FC220 plays 0x51/0x52 through 0x501190. Go: the dismount action is 0x51/0x52, not 0. |
| 19 | engine/render_select.go:16 | select-ring attach frame | UNDECIDABLE | The select models are loaded in 0x51DCC0 (+0x70..+0x7C select/select2/3/4). Settle by tracing the child attach matrix or by a capture. |
| 20 | engine/ride_play.go:106 | back uses walk cap | CONFIRMED [C] | 0x470430(0) always uses walk cap 5 / accel 40 for back (H_BACK 0x45, horse 0x10) and clears the gallop stamp +0x1F1. |
| 21 | engine/ride_play.go:82 | slot re-set on direction change | CONFIRMED [S] | Horse action test. +0x1F1 is cleared, so forward re-walks 1000 ms; gallop is in 0x466D50. |
| 22 | engine/savegame.go:135 | (port format) | PORT | |
| 23 | engine/shot_aim.go:40 | re-aim along the facing; an item target keeps the caller's point | **WRONG** (item half) [C] | The facing half is confirmed (Q3a). Item targets are re-aimed too (0x5133E0 +0x2DD branch); spec in Q3a. |
| 24 | engine/unit_ghost.go:35 | (port) | PORT | |
| 25 | engine/weaponwarm.go:17 | hand-slot warm-up | UNDECIDABLE | Settle by tracing the 0x50A480 hand-slot writes in the 0x7C7AB0 SHTLOAD arm (l.400-408), or by a capture of the item attach during SHTLOAD. |
| 26 | engine/world_objects.go:527 | gate clips loop / unknown clip uses the first clip | first half CONFIRMED, second half **WRONG** [S] | Gate clips play with 0x5ABE30(.., loop 0). An unknown name makes 0x5B4A60 return 0 (ids are 1-based) and log "Cannot find a action for ACTION_ID: %s in %s!". Go: no clip plays. |
| 27 | gameplay/script/builtins_units.go:1821 | SMS uses the item Name | **WRONG** [C] | The SMS formats MessageName with qty through 0x5A6660 (%1j/%1p selectors). No item Name contains '%'. Go: `ItemTypeInfo` display text = `Raw["messagename"]`, formatted with the quantity. |
| 28 | gameplay/script/builtins_units.go:68 | type +0x18 is Name | **WRONG** [C] | T+0x18 is the MessageName pointer (0x4A0160 l.1040-1045); 149 shipped items have one. This also corrects i51's "+0x18 display name". |
| 29 | gameplay/script/builtins_world.go:1498 | (port) | PORT | |
| 30 | physics/movement.go:144 | the node list starts at the unit | CONFIRMED [S] | See detail D30 below. |
| 31 | rendering/lightning.go:15 | obj+0x1C starts at 0 | UNDECIDABLE | See detail D31 below. |
| 32 | rendering/particle_sim.go:185 | slots reused lowest first | **WRONG** [C] | See detail D32 below. |
| 33 | rendering/particle_sim.go:73 | Position is added to the spawn origin | NOT JUDGED | "POSITION" is accepted by 0x67A580 (parser 0x677F00). Shipped values are mostly 0; nonzero ones include (0,0,10), (80,0,63), (0,0,150), (0,-8,6). Settle by decompiling the 0x677F00 store offset and its read in spawn 0x681070. |
| 34 | rendering/static_scene.go:276 | the folder classifies trees | PORT | The Go name heuristic (`classifyPropType`) has no original counterpart; the original draws stage meshes through the material pass key (FACTS l.506/525). |
| 35 | rendering/static_scene.go:281 | tree props are meshes in the object frame | PORT | Same as row 34. |
| 36 | resources/stage_particles.go:23 | the scenarioN.res fallback is not searched | PORT | 0x4F2F80 opens "MAP\" + dir + step + ".STG" (DAT_009CF818 / DAT_009D81B8) after a 0x590B80 resource probe. All 32 steps ship a loose .stg, and the scenarioN.res copies hold the same CreateParticle/CreateObject counts (S1 2/762, S5 1/10585). The fallback never changes shipped data. |
| 37 | savecompat/fresh_entities.go:90 | +0x7B = 2 for OpenWithInteract objects and gates without a nation | **WRONG** (condition) [S] | See detail D37 below. |
| 38 | ui/brief.go:59 | Show2DHelp: 2D VIEW and HELP replace BACK (page unknown) | **WRONG** [C] | See detail D38 below. |
| 39 | ui/charcard.go:129 | card +0x370 set, DAT_00A4D4D6 clear | DAT_00A4D4D6 half CONFIRMED [S]; +0x370 UNDECIDABLE | See detail D39 below. |
| 40 | ui/combo.go:134 | thumb geometry | **WRONG** [C] (as i52/i54) | Thumb = 20x20 `sb_bull` on track `sbvb` 758,136-762,354; arrows sbup/sbdw at 748,109 / 748,356; slider 0x62C750. |
| 41 | ui/combo.go:141 | all three row backdrops are drawn even for empty rows | **WRONG** [C] | 0x6EF3D0 creates a LEARN and an ATT_ button for each of the 3 rows. Draw 0x6EF9E0 l.76-80 calls the widget draw 0x622CC0(2,7) with ECX = this+0x10+k*0x346 and this+0x2A9E+k*0x346 (dis 0x6EFAE3-0x6EFB20), that is row k's two buttons, only when the learn slot `+0x44D8 + 2k != -1`; the row text (l.337-360) has the same gate. Go: draw neither the backdrop nor the LEARN button of an empty row. |
| 42 | ui/combo.go:142 | backdrop shows ATT_OV while hovered, also when pressed | CONFIRMED [C] | 0x6EF3D0: 0x6211D0(x 0x15C, y 0x1D4 + 0x28k, normal "ATT_OT", down "ATT_OV", over "ATT_OV"); the same order as charcard WP_OT/WP_DW/WP_OV. |
| 43 | ui/minimap/ping.go:48 | out-of-range settlements use scale 1 | NOT JUDGED | Not read. Settle by decompiling the minimap ping draw (FACTS minimap entry) for the out-of-range branch. |
| 44 | ui/options.go:259 | left arrow = one step | NOT JUDGED | The slider (i37: 0x75FAB0/0x760050) draw 0x75FBA0 and destructor 0x760440 were read; the click handler is a virtual method not reached. Read the slider vtable's input slot for the aw_l/aw_r step. |
| 45 | ui/options.go:261 | right arrow = one step | NOT JUDGED | Same as row 44. |
| 46 | ui/options.go:278 | spinner clamps at its ends | NOT JUDGED | Settle in the 0x73C9D0 options page spinner handler. |
| 47 | ui/saveload.go:191 | page spinner clamps | NOT JUDGED | Settle in the 0x74DA40 save/load page-arrow handler. |
| 48 | ui/saveload.go:84 | naming entry drawn alone, no buttons | NOT JUDGED | Settle in the 0x74DA40 draw while the name edit is active. |
| 49 | world/unit_track.go:198 | re-parent propagation 0x4892D0 is not modelled | PORT (rule read [C]) | 0x4892D0(node) recurses over children (+0x24 array, count short +0x36): child g +0x3C = node g + 0x4EE2E0(child xy +0x2C/+0x30, node xy); f +0x40 = g + h +0x44; +0x4C = node +0x4C + child weight short +0x48; +0x4A = max(child +0x48, node +0x4A). Go spec if modelled: when a closed node's g drops, walk its children recursively with these updates. Since the loader leaves weights 0, only g/f change. |
| 50 | engine/carry_over.go:177 | refill omits the equipment bonus 0x497E10 | **WRONG** [C] | See detail D50 below. |
| 51 | engine/hero_t5.go:145 | (rule [C], not modelled) | PORT stands | |

### Row details

**D6 (`engine/ai_shoot.go:41`).**

> Correction 2026-12-13 (i57 Q3b, [C]): "dir = target - origin (0x4945C0)" is WRONG. 0x4945C0(out, from, to, family) switches on the family and calls the ballistic solver 0x496D40 with that family's GAMEPLAY.RES globals (case 0x32 passes family 0). With the shipped values ([ARW_MXD]0, [ARW_AV]0, [ARW_GL]0, [ARW_M]1.0) the result is zero or NaN, so dir.z < 0.1 holds and the outcome is always SHTIDLE 0x36 for every non-hero shooter, never SHTIDLEH 0x39.
In 0x7C7AB0 case 0x32 (l.451-472) the aim direction is computed only when all of these hold:
- the unit is not the hero;
- the target unit +0x2DB is valid (0x428B70 == 0);
- the hand item +0x1BD is present.

When it is computed:
- origin = the item model node (0x5BA160(+0x9E clip id, or the default item type +10) -> 0x5CF8F0) origin transformed by its matrix +0x58 (`point_transform`);
- dir = target unit +0xE/+0x12/+0x16 (feet position) − origin (0x4945C0), normalized;
- dir.z < 0.1 (0x9D5340 = 0x3DCCCCCD) -> SHTIDLE 0x36, else SHTIDLEH 0x39.

Otherwise the vector stays zero, which gives SHTIDLE.

Go: use the bow node world origin, not the unit position.

**D9 (`engine/bow_aim.go:444`).**
The end paths are:
- 0x42B6E0, from: cut-scene start 0x6CB9E0/0x6CAD50, hero switch 0x432300, victory 0x6E7900, 0x6B8AF0 (from 0x751750/0x65EBD0), load 0x41EA60, and the toggle 0x42A810. It returns 0 under RTS control (ctl[4] == 4).
- 0x42A770, from: controller clear 0x42DF50(0), mount 0x43C7D0, and the FPS chain 0x42D300.
- Per frame, 0x42AD50 (from 0x42F700) ends it when unit +0x371 != 0 or the hero is dead.

Camera tracks do not end it.

**D12 (`engine/destructible.go:128`).**
0x4EF090 walks units by recno from high to low and stops when 0x75D540 returns 2. It hits a unit only if `(0x4000 & type +0x11C TriggerType) != 0` (TRIGGER_EXPLOSIVE_KEG_ATTACK).

Area test:
- type +0x1C3 != 2: dx² + dy² <= r² and |dz| <= r;
- type +0x1C3 == 2: a local-frame cube of half-size r against the box (0x60D6B0).

0x505650 returns 0 when keg item +0x82 == 0.

Damage = item +0x72 × factor (0x49D5F0 / 0x510F10). The factor is 1.0 without equipment (+0x1C1 == 0), else (100 − 0x497E10(0x16)) × 0.01.

**D30 (`physics/movement.go:144`).**
0x505DD0 sums |node(i−1) − node(i)| for i = 1..count (dis 0x506112-0x5061B6). In the accessor 0x66E8D0:
- index 0 is list +0x1D, the stored start written by 0x66E640 from the unit position;
- index i maps to element (count + 1 − i).

So the original list holds the start point, and its nodes are stored in reverse.

**D31 (`rendering/lightning.go:15`).**
0x68BBB0 l.69-72 rerolls 0x590690(1,4) while the result equals `*(this+0x1C)`. `this` is the global manager 0xA50298 (ECX at 0x4E6252).

No instruction in the dump references 0xA502B4. The bolt constructor 0x68C7D0 memsets only 0x1A bytes of the bolt, not the manager. With static zero-init the first value is 0, which matches the Go guess, but +0x1C may overlap the manager's dynarray fields (+0x19 data / +0x1D free stack).

Settle with a read watchpoint on 0xA502B4 at the first bolt.

**D32 (`rendering/particle_sim.go:185`).**
Spawn 0x663800 -> dynarray alloc 0x5857A0:
- If the free stack is empty (+0x25 < 1), use slot = ++count.
- Else pop the most recently freed id from the stack at +0x1D.

Free (0x663850 -> 0x5858C0) pushes the id on that stack and zeroes the slot.

Go: reuse slots LIFO (last freed first); append a new slot when none is free. The draw loop still stops at the first empty slot (i52).

**D37 (`savecompat/fresh_entities.go:90`).**

> Correction 2026-12-13 (i57 Q3a, [C]): "category 0xB" is item class LADDER (STD.SET ITEMCLASS 11), not the gate category. Gates get 0x200 unconditionally from the gate class init 0x48C360. Rule for save record +0x7B at creation: 2 for every GATE (class 1), every LADDER (class 11) and every box whose type has OpenWithInteract, otherwise 0. "Whether category 0xB is the gate category was not proven" below is now settled: it is not.
Record +0x7B is object +0x7F, the second byte of dword +0x7E, which is written as 0x200. The writers are:
- 0x489FB0: when type +0x25E (OpenWithInteract) != 0;
- 0x48C360: class init, unconditional;
- 0x49EA90 l.221-224: every created item of category 0xB, with no nation test;
- script `set_item_can_interact_flag` 0x65E930: sets 0x200 or 0;
- 0x485450: clears it to 0.

The clear path 0x485450 is called only from 0x485130 (a 0x92-byte record read, called from 0x4855B0), so it is a load-time reset, not a nation rule. That category 0xB is the gate category was not proven.

Go: keep the observed rule (OpenWithInteract, plus gates without a nation) as the default so the Mission2-AutoSave bytes still match. The original rule is [S]: 2 for every category-0xB item at creation, cleared by script `set_item_can_interact_flag 0` or the load reset. The nation-gate zeros in M2 are not explained statically; settle with a write watchpoint on gate object +0x7E during S2 load.

**D38 (`ui/brief.go:59`).**
The page switch 0x721A60 stores the page at +0x80 and jumps through the table at 0x7223F9.

Default arms (dis 0x721CE4 / 0x721D40): BACK = widget +0x70 at x 462 (0x1CE); 2D VIEW (+0x20D) and HELP (+0x171) are hidden.

| Page | BACK (+0x70) | Other button |
|---|---|---|
| 5 (dis 0x7220D5) | moved to x 537 (0x219) | 2D VIEW (+0x20D) shown at 387 |
| 9 (dis 0x722382) | moved to x 387 (0x183) | HELP (+0x171) shown at 537 |

Callers: 0x720CA0 polls the title buttons in order and calls 0x721A60 with 1 (or 7 when card +1 is set), 2, 3, 4, 5, 8 and 9; 0x722950 passes 6, and the closers pass 0. The poll order matches the seven title buttons of 0x71D2D0 (OBJMENU 4, 5, 6, 7, 8, 44, 63) [S; ECX of each 0x6218C0 poll not read]. So page 5 is the fifth title button (OBJMENU 8), and page 9 is the seventh (OBJMENU 63).

Go: `Show2DHelp` = the fifth title tab (page 5), with BACK at 537 and 2D VIEW at 387 and no HELP. BACK is never replaced.

The existing `HelpOnly` comment ("HELP moved to 387 replaces BACK") is also contradicted [S]. It is not a marker row; the y argument is 0x298 = 664.

**D39 (`ui/charcard.go:129`).**

> Correction 2026-12-13 (i57 Q1 row 1, [C]): +0x370 is SET. It is byte +8 of the toggle widget at card +0x368, written by the widget builder 0x6211D0 (+8 = param_13) with 1 for every CB_/WP_ build. The "no writer found by pattern search" below was a miss; no watchpoint is needed.
0x6F7780 l.76-78 blinks CB_OTG/CB_OT every 500 ms only if all of these hold:
- +0x21 != 0;
- +0x370 != 0;
- the unit's +0x12A != 0;
- DAT_00A4D4D6 == 0.

No write to DAT_00A4D4D6 exists in the dump, so it stays 0. No writer of +0x370 was found by pattern search.

Settle with a write watchpoint on card object +0x370 (card object at ECX 0xA56398, the 0x52FB84 call).

**D50 (`engine/carry_over.go:177`).**
0x523320 returns +0x13D + 0x497E10(1, unit), and 0x523700 returns +0x149 + 0x497E10(2, unit). In both, the bonus is added only when an equipment object is present (l.10).

0x655200 (l.56) refills through these functions.

0x655200 l.53-56 calls 0x4FE510(0x523320()) and 0x4FE5D0(0x523700()). 0x4FE510 writes only current HP +0x135 (clamped to [0, 0x523320()]); 0x4FE5D0 writes only current EP +0x145. The max fields +0x13D/+0x149 stay at base.

Go: current HP = base max + bonus(1) and current EP = base max EP + bonus(2). `MaxHP`, which mirrors +0x13D, stays at base, so the combat model's read-side bonus is not doubled.

## Q2. Search line of sight (0x560D80)

ANSWER: the search ray is tested only against the obstacle quads of the searcher's own sector/zone object (searcher +0x339). There are two sources of quads:
- **Anti-portals** from the per-step text file `map\scenarioN\<step>.por`.
- **Gate quads** built from the walk-mesh polygon under a gate (0x48D4B0).

A hit with 0 < t < 1 inside the quad blocks sight.

CONFIDENCE: high [C]. Height at the other three call sites is [S].

### Ray caller

0x54B480 (enemy search) calls 0x560D80 at 0x54B97B, 0x54BA6E, 0x54C019 and 0x54C2D4 with:
- ECX = searcher +0x339;
- from = searcher +0xE/+0x12/+0x16;
- to = candidate +0xE/+0x12/+0x16;
- int height = ftol(searcher type +0x109 × 0.8) (dis 0x54B91A-0x54B936, site 1).

### 0x560D80

- from.z += (float)height (fild).
- For i = count(+0x78) − 1 down to 0, take record = +0x74 base + i × 0x74 (dis 0x560DDE `imul $0x74`).
- If 0x530F20(record, from, to) hits, return 1 (blocked).
- Return 0.

### Record (0x74 bytes)

| Offset | Content |
|---|---|
| +0x00..+0x2F | corners c0..c3 (float x, y, z each) |
| +0x30 | plane (nx, ny, nz, d) = D3DXPlaneFromPoints(c0, c1, c2) (0x60D920 -> 0x768FF8), then D3DXPlaneNormalize (0x7680A8) |
| +0x40..+0x6F | edges e0 = c1−c0, e1 = c2−c1, e2 = c3−c2, e3 = c0−c3 |
| +0x70 | enabled int (anti-portals 1 via 0x530EB0; gates 1 closed / 0 open) |

### Test 0x530F20

```
if !enabled: return false
dir = to - from
den = n·dir; if den == 0: return false
t = -(n·from + d) / den; if !(0 < t && t < 1): return false
P = from + dir*t
for i in 0..3: if dot(cross(e_i, P - c_i), n) < 0: return false
return true
```

All arithmetic is float32.

### Anti-portals

- The stage loader 0x4F2F80 calls 0x5593E0, which opens "MAP\" + scenario dir + step + ".POR".
- Every "Anti-Portal" block is read by 0x559470 (this = sector):
  - one "{" line;
  - 4 point lines `((%f, %f, %f),` .. `(%f, %f, %f)),`;
  - x += sector int +0x44, y += sector int +0x48;
  - text points T0, T1, T2, T3 are stored as c0 = T0, c1 = T1, **c2 = T3, c3 = T2**;
  - they are also registered with the occluder 0x5CB860/0x5CB880;
  - the remaining 6 lines (Pos1, Pos2, Center, HDir, VDir, "}") are skipped.
- 0x559A90 (the same without the occluder) has no callers.
- Shipped data: 32 files with header `Anti-Portal Number: N`. Examples: S1L1 9, S2L1 4, S3L1_1 19, S3L1_2 and S4L1_* 0, S7L1_5 23.
- S1L1 quad 1:
  - T0 = (6609.30, 8924.91, 287.94)
  - T1 = (4244.24, 8926.79, 287.94)
  - T2 = (6609.30, 8925.55, −508.76)
  - T3 = (4244.24, 8927.43, −508.76)

Go already has `format/level.ParsePOR` (`AntiPortal.Corners` in text order) and `resources.LoadPOR`. The corners must be reordered 0, 1, 3, 2 and offset by the sector origin.

### Gates

- 0x48D4B0 builds quads only when gate type +0x3E (notBlock) == 0 and +0x1C5 (HasBoundingBox) == 0. Box gates get a nav box (+0x1C7 via 0x6AFB10) and no quads.
- 0x6AF710(item +0x56/+0x5A/+0x5E, mode, insert, &mesh) finds the walk polygon under the gate and sets poly +0x20 = insert.
- On the first insert into sector item +0xAA (with +0xD3 == 0):
  - poly = 0x637DA0(id); count +0xD3 = poly +0x28; ids at +0xD7.
  - For each edge (v_i, v_(i+1 mod n)), take int vertices from poly +0x30, add the sector +0x44/+0x48 offset, and build:
    - c0 = (v_i.xy, v_i.z − 50)
    - c1 = (v_next.xy, v_next.z − 50)
    - c2 = (v_next.xy, v_next.z + 50 + type short +0x26)
    - c3 = (v_i.xy, v_i.z + 50 + type +0x26)
    - (dis 0x48DA16-0x48DCE5)
  - The plane and edges are built as for anti-portals.
- Later inserts set +0x70 = 1 (closed); open (param 0) sets +0x70 = 0.
- Gate type +0x1E7: BOTH 0, AI 1, MAIN 2.

## Q3. Implementer's reported errors

### (a) h2 Q2.21 "lead re-solve" is a re-aim along the shooter's facing

CONFIRMED [C]. 0x5133E0, unit target +0x2DB, families 1/2:
- target = 0x4FEDB0 position.
- If dist > 300 (0x9D7280): x and y += noise 0x512130.
- z += target type +0x109 × 0.8 (0x9D727C).
- Solve 0x496D40 (floor 0.25).

Then the solved horizontal velocity (body +0x86 -> +0x60/+0x64, z = 0) and the shooter facing (shooter +0x2F5 -> +0x8C -> matrix `_11`, `_12`, the world X axis) are both normalized. If dist > 300 and dot < 0.9 (0x9CF83C):
- base = shooter position, z += target type +0x109 × 0.8;
- point = base + |noisy target − base| × facing;
- new x/y noise; re-solve.

It is not a velocity lead.

**Item targets (+0x2DD)** follow the same path, so `shot_aim.go:40`'s "item keeps the caller's point" is WRONG:
- Families 1/2:
  - target = item position 0x499930, z += model bound (\*\*(item+0x86)+0xC)+0x40, or type short +0x26 without a model;
  - noise above 300; solve;
  - same dot < 0.9 re-aim, with base z += the shooter's own model bound.
- Families 3-5: z += by type +0x1E9:
  - 1 -> +0x1F9
  - 2 -> (+0x211 − +0x205)/2
  - 3 -> +0x225/2
  - else model bound/4 or +0x26
  - no noise; floor 0.1.

### (b) i8 `+0x16F` is 0x3B bytes

CONFIRMED [C]. 0x4C96F0 copies 14 dwords + short + byte = 0x3B (0x16F + 0x3B = 0x1AA, the next field). i8's 0x38 is wrong.

### (c) Carry-over command points start = P+0x40

CONFIRMED [C].
- At mission start, 0x41C810 l.96 (0x41CB37) sets `DAT_00A5B9F0 = profile(0x4CA290) + 0x40`.
- 0x720CA0 stores cp back to P+0x40.
- MAX_COM (DAT_00A3CC64) is set only by 0x456960, which is called only by the debug console `add_command_point` (0x454C80).
- XP gain 0x5229A0 caps at MAX_COM.

## Q4. RTS right-click kinds (0x44AC60, dispatch 0x440B30)

ANSWER: these kinds are tested after the hostile/target pick, with a non-empty selection of the current group (+0x1236; ids at +0x105 + group × 0x190). The test order is 0xB, 1, 6, 8, 9, 7.

CONFIDENCE: high [C]. The polarity of 0x50D550 is [S].

### 0xB (talk)

Condition, all of:
- exactly one squad leader in the selection (0x4524C0);
- that leader is alive (0x42D0E0: dead = HP +0x135 < 1 && +0x120 == 0) and is the controlled hero ctl[0];
- target +0x2E9 != 0;
- target alive;
- |target − hero| <= 100.0.

Action 0x452720:
- event 0x4EEF00(0x200, …, radius 100) at the leader;
- ctl +0x9E = 0;
- ctl +0x7D = 0xB.

### 6 (crew a siege engine, not a squad)

Condition, all of:
- target +0x38C != 0;
- 0x50D550(1) == 0 or 0x50D550(2) == 0 (a crew row is not full);
- the selection has a live non-leader ENGLISH_/FRENCH_/MER_LIGHT_INFANTRY.

Action 0x44F750, crew branch, per selected live light infantry:
- evict any non-selected crew;
- clear the old engine link (+0x384/+0x388, +0x1C2);
- cancel 0x528300 and interrupt;
- task 15 LARGE_WEAPON_PUSH 0x4E4520(0xF, tag, engine, a = mask-1 rows full ? 1 : 0);
- 0x519250(0);
- remove from the selection.

Then: ctl +0x7D = 6; cursor 8 "ASSTO_00"; voice RTS_SIEGE_001/002.

h4-rts.md 3.4 (squad) is wrong for this kind.

### 8 (escort / follow)

Condition, all of:
- same side as the hero (0x509400);
- target +0x104 >= 4;
- some other selected live unit has +0x104 >= 3.

Action, per selected live unit with level > 2:
- cancel and interrupt;
- task 10 FOLLOW_UNIT 0x4E4520(10, tag, target).

Then: ctl +0x7D = 8; cursor 10 "FOLLOW01".

Voice:
- CHARLIE7: RTS + name + "014"/"013";
- level < 4: RTS_LTINF_00 + rand(5,7).

### 9 (no target)

Condition: different side, or the target has no squad (0x44A660 == 0).

Dispatch: cursor 0xB "CASSTO00"; voice RTS + name + "015"-style, or RTS_LTINF_0 + rand(0xB,0xD).

### 7 (join squad)

Condition, all of:
- same side;
- target is a leader;
- no selected unit has level > 2;
- some selected live non-leader other than the target, with class not 8/9 and group +0x31 different from the target's.

Action 0x44F750 squad branch:
1. Count candidates.
2. If capacity 0x448080() < candidates + members, with param 0 and a non-empty squad:
   - pause (speed 0);
   - open dialog 0x4DE530(name, cap, cand, drop, isJoan);
   - ctl +0x1269 = 1;
   - return.
3. Otherwise join (0x438F80) nearest first.

Then: ctl +0x7D = 7; cursor 9 "ASSIGN01"; voice RTS + name + "005" (leader level < 4) / "012".

### Note on 0x50D550

My reading: it returns 1 iff matching skill rows exist and all have +0x378 > 0. FACTS l.237 may state it inverted; check before porting.

## Q5. Pause and per-frame handlers (0x4E5FC0)

ANSWER: there is one global gate: `speed (sys +0x44) != 0 && WM_CLOSE flag (+0x151) == 0`.

- Menu pause = SetSpeed(0) with A500D2 = 0.
- Script `pause_script` is a VM deadline on the game clock, not a world pause.

CONFIDENCE: high [C].

### Always run

These run even while paused:
- Mission play-time counters A596D0 / A59181 += real dt (when mission open and 0x41C7E0).
- Quit fade 0x6E4A20 and 0x6D1980.
- Sound reaper 0x470F80 and music director 0x4E6FE0 (only +0x151 == 0). Music keeps running in the menu pause.
- Mode 9 UI blocks (mode 9 && +0x151 == 0): 0x6BFE00, 0x6ECE80, 0x6F2340, 0x6E3A90, 0x751750, 0x6E5280, 0x6F43E0, 0x73DB40, 0x721270, 0x6E13C0, 0x6BB750. Mode 3: 0x70ACB0.
- Input 0x499960 -> 0x52F930 -> 0x42E1A0 runs every rendered frame while the window is active. The scheme handlers 0x4343E0 / 0x432D30 / 0x438B30, plus 0x42A8A0 and 0x4450F0 (render 0x42F620), skip movement when A500D2 == 0.

### Frozen by speed 0

These run only inside the gate.

World block (also needs 0x41C7E0 and mode != 5), in order:
- day clock 0x476BB0 (+0xC += 24/60/1000 × scaled dt; it also tests speed itself)
- flicker 0x4B0780
- 0x4AFB20
- unit loop / AI think / corpse delete 0x51E280
- glow 0x487960
- 0x547030
- 0x431F20
- dyngrass 0x464740
- projectiles 0x4913C0
- event dispatcher 0x4EF090 (combat events)
- facilities 0x4C55D0
- garrison 0x46D4A0
- territory 0x4E4BB0
- script VM 0x471620
- dialogs 0x63C650

Mode 9 block:
- 0x6FD8B0, cut scene 0x6CA660, title 0x761630, 0x6D3590, 0x721270, game over 0x6B7F20, 0x6E7CF0
- conditional 0x6F7D40 / 0x6E67B0 / 0x6C8C00 / 0x4AF590 / 0x46E8D0
- particles 0x68A170 (real dt / 1000, kinds 1 and 2)
- lightning 0x68C2A0
- 0x68A010
- particle walk 0x41BC60

Also in the gate:
- camera 0x5634E0 and physics 0x6AD660 (mode 9);
- intro 0x6D6370 (mode 0xE);
- credits 0x6B5900 (mode 0xF).

Game clock A500BA and scaled dt A500BE do not advance, so animation (driven by A500BA) freezes.

### Other speed readers

- 0x4ACE90 (letter voice pause)
- 0x50B4F0 / 0x50BA00 / 0x50BCD0 (pickup sound path)
- 0x4D48F0

### Go spec

- One `paused = speed == 0 || closing` gate around the world, particle, camera, physics and script updates.
- Keep running during pause: UI pages, quit fade, music director and sound reaper, input, and the real-time play counter.
- Player movement input must test the running flag.
- `pause_script` must not freeze the world.

## Conflicts with earlier docs

- **Party table 0x9F861C** is static data (JOAN_OF_ARC, JEAN_DE_METZ, LAHIRE, ALENCON), with readers only. This contradicts i55's "filled at run time" UNDECIDABLE for `mission_script.go:118` and `card_switch.go:19`.
- **FACTS l.237, 0x50D550 polarity:** see the note at the end of Q4.
- **h4-rts.md 3.4:** kind 6 is the siege crew; kinds 9 and 0xB are described in Q4.
- **i51 "+0x18 display name"** is MessageName (row 28).
- **brief.go `HelpOnly` comment:** page 9 moves BACK to 387 and shows HELP at 537 (row 38, D38). The Go `HelpOnly` code is wrong for the same reason: page 9 keeps BACK (at 387) and shows HELP at 537.

## Appendix A: marker lines already judged (132)

These marker lines were judged in i50 to i55 and are not re-judged here. Line numbers are those of the 2026-12-13 tree; "as :N" gives the line number the earlier report used.

| # | marker line (internal/...) | judged in | verdict there |
|---|---|---|---|
| 1 | animation/morph.go:212 | i55 Q8 | PORT |
| 2 | audio/movie/player.go:26 | i55 Q8 | PORT |
| 3 | audio/music.go:300 | i55 Q8 | UNDECIDABLE |
| 4 | audio/system.go:6 | i55 Q8 | PORT |
| 5 | engine/ai_exec_t3.go:384 | i55 Q8 | PORT |
| 6 | engine/ai_play.go:1068 | i55 Q8 | PRIOR |
| 7 | engine/ai_play.go:1082 | i50 (as :1043) | UNDECIDABLE |
| 8 | engine/ai_play.go:1386 | i55 Q8 | PORT |
| 9 | engine/ai_play.go:377 | i55 Q8 | PRIOR |
| 10 | engine/ai_play.go:440 | i55 Q8 | CONFIRMED |
| 11 | engine/ai_play.go:752 | i55 Q8 | PRIOR |
| 12 | engine/ai_play.go:801 | i50 (as :757) | UNDECIDABLE |
| 13 | engine/ai_search.go:148 | i55 Q8 | CONFIRMED |
| 14 | engine/ai_search.go:166 | i55 Q8 | CONFIRMED |
| 15 | engine/ai_search.go:192 | i51 | UNDECIDABLE |
| 16 | engine/ai_search.go:264 | i55 Q8 | WRONG |
| 17 | engine/ai_search.go:537 | i55 Q8 | CONFIRMED |
| 18 | engine/ai_shoot.go:39 | i55 Q8 | PRIOR |
| 19 | engine/audio_play.go:123 | i55 Q8 | PORT |
| 20 | engine/audio_play.go:196 | i55 Q8 | PRIOR |
| 21 | engine/audio_play.go:259 | i51 | UNDECIDABLE |
| 22 | engine/audio_play.go:96 | i53 | CONFIRMED |
| 23 | engine/bow_aim.go:353 | i55 Q8 | PORT |
| 24 | engine/brief_nav.go:15 | i55 Q8 | PORT |
| 25 | engine/camera_collide.go:294 | i55 Q8 | UNDECIDABLE |
| 26 | engine/camera_collide.go:32 | i55 Q8 | UNDECIDABLE |
| 27 | engine/camera_collide.go:34 | i55 Q8 | UNDECIDABLE |
| 28 | engine/camera_collide.go:388 | i55 Q8 | UNDECIDABLE |
| 29 | engine/card_inventory.go:500 | i55 Q8 | CONFIRMED |
| 30 | engine/card_switch.go:19 | i55 Q8 | UNDECIDABLE |
| 31 | engine/combat_kill.go:248 | i55 Q8 | PORT |
| 32 | engine/combat_kill.go:534 | i55 Q8 | PORT |
| 33 | engine/combat_play.go:1374 | i55 Q8 | WRONG |
| 34 | engine/combat_play.go:703 | i55 Q8 | PRIOR |
| 35 | engine/combat_play.go:817 | i55 Q8 | PRIOR |
| 36 | engine/critical_armer.go:98 | i55 Q8 | PORT |
| 37 | engine/critical_armer_test.go:60 | i55 Q8 | PORT |
| 38 | engine/cutscene_camera.go:160 | i52 (as :80) | CONFIRMED |
| 39 | engine/cutscene_camera.go:202 | i55 Q8 | PORT |
| 40 | engine/daytime.go:195 | i55 Q8 | PORT |
| 41 | engine/destructible.go:248 | i53 (as :202) | WRONG |
| 42 | engine/enhance.go:161 | i55 Q8 | PORT |
| 43 | engine/facility_play.go:444 | i55 Q8 | PORT |
| 44 | engine/frontend.go:661 | i55 Q8 | PORT |
| 45 | engine/glow_play.go:26 | i55 Q8 | PORT |
| 46 | engine/ground_drop.go:100 | i55 Q8 | CONFIRMED |
| 47 | engine/ground_pickup.go:236 | i55 Q8 | WRONG |
| 48 | engine/ground_pickup.go:45 | i55 Q8 | WRONG |
| 49 | engine/hero_actions.go:195 | i55 Q8 | CONFIRMED |
| 50 | engine/hero_actions.go:250 | i55 Q8 | CONFIRMED |
| 51 | engine/hero_combo.go:114 | i55 Q8 | PRIOR |
| 52 | engine/hero_t5_test.go:63 | i55 Q8 | PORT |
| 53 | engine/hud_hold.go:82 | i55 Q8 | PORT |
| 54 | engine/interact_play.go:192 | i55 Q8 | PORT |
| 55 | engine/interact_play.go:321 | i53 | CONFIRMED |
| 56 | engine/key_names.go:30 | i55 Q8 | PRIOR |
| 57 | engine/ladder_play.go:311 | i53 | WRONG |
| 58 | engine/ladder_play.go:32 | i55 Q8 | PRIOR |
| 59 | engine/ladder_play.go:67 | i55 Q8 | PORT |
| 60 | engine/loadwarm_test.go:68 | i55 Q8 | PORT |
| 61 | engine/loop_pace.go:44 | i55 Q8 | WRONG |
| 62 | engine/loop_pace.go:49 | i55 Q8 | WRONG |
| 63 | engine/loop_pace.go:52 | i55 Q8 | WRONG |
| 64 | engine/minimap_play.go:300 | i55 Q8 | PORT |
| 65 | engine/mission_script.go:118 | i55 Q8 | UNDECIDABLE |
| 66 | engine/mount_play.go:29 | i55 Q8 | WRONG |
| 67 | engine/mount_play.go:63 | i55 Q8 | WRONG |
| 68 | engine/mount_play.go:75 | i55 Q8 | WRONG |
| 69 | engine/movies.go:119 | i55 Q8 | PRIOR |
| 70 | engine/particles.go:182 | i55 Q8 | CONFIRMED |
| 71 | engine/particles.go:266 | i55 Q8 | PORT |
| 72 | engine/particles.go:335 | i55 Q8 | WRONG |
| 73 | engine/particles_hooks.go:112 | i52 | WRONG |
| 74 | engine/particles_hooks.go:132 | i55 Q8 | WRONG |
| 75 | engine/particles_hooks.go:272 | i55 Q8 | CONFIRMED |
| 76 | engine/path_block.go:295 | i55 Q8 | PRIOR |
| 77 | engine/play.go:734 | i55 Q8 | PORT |
| 78 | engine/render_flicker.go:17 | i55 Q8 | PRIOR |
| 79 | engine/render_lightning.go:70 | i55 Q8 | PRIOR |
| 80 | engine/render_lightning.go:94 | i55 Q8 | PRIOR |
| 81 | engine/savefresh.go:189 | i53 | WRONG |
| 82 | engine/savefresh.go:287 | i55 Q8 | UNDECIDABLE |
| 83 | engine/savefresh_test.go:231 | i55 Q8 | PORT |
| 84 | engine/savefresh_test.go:293 | i55 Q8 | PORT |
| 85 | engine/savegame.go:133 | i55 Q8 | PRIOR |
| 86 | engine/savegame.go:745 | i55 Q8 | PORT |
| 87 | engine/unique_drop.go:17 | i55 Q8 | CONFIRMED |
| 88 | engine/unit_ghost.go:74 | i55 Q8 | CONFIRMED |
| 89 | engine/unit_ghost.go:80 | i55 Q8 | CONFIRMED |
| 90 | engine/unit_tracks.go:82 | i55 Q8 | PORT |
| 91 | engine/units_host.go:111 | i50 (as :101) | NOT-MODELLED-OK |
| 92 | engine/units_host.go:431 | i55 Q8 | PORT |
| 93 | engine/units_host.go:546 | i55 Q8 | PORT |
| 94 | engine/units_host.go:821 | i53 (as :775) | WRONG |
| 95 | engine/units_world.go:87 | i55 Q8 | PORT |
| 96 | engine/weaponwarm.go:42 | i55 Q8 | PORT |
| 97 | engine/world_objects.go:100 | i55 Q8 | PORT |
| 98 | engine/world_objects.go:417 | i55 Q8 | PRIOR |
| 99 | engine/world_objects.go:54 | i55 Q8 | PORT |
| 100 | format/level/stg.go:43 | i55 Q8 | PORT |
| 101 | format/script/lexer.go:40 | i55 Q8 | CONFIRMED |
| 102 | gameplay/script/builtins_m8b.go:482 | i53 | WRONG |
| 103 | gameplay/script/builtins_world.go:475 | i55 Q8 | WRONG |
| 104 | gameplay/structure/set.go:700 | i55 Q8 | PORT |
| 105 | gameplay/structure/structure.go:284 | i55 Q8 | CONFIRMED |
| 106 | input/camera.go:614 | i55 Q8 | CONFIRMED |
| 107 | physics/detour.go:17 | i55 Q8 | PORT |
| 108 | physics/shape.go:41 | i55 Q8 | CONFIRMED |
| 109 | platform/mixer.go:185 | i55 Q8 | PRIOR |
| 110 | platform/openal_device_darwin.go:36 | i55 Q8 | PORT |
| 111 | platform/render_gl_cgo.go:261 | i55 Q8 | PORT |
| 112 | rendering/flicker.go:23 | i55 Q8 | PRIOR |
| 113 | rendering/lightning.go:58 | i55 Q8 | PRIOR |
| 114 | rendering/particle_sim.go:517 | i55 Q8 | WRONG |
| 115 | savecompat/fresh.go:128 | i55 Q8 | PORT |
| 116 | savecompat/fresh_entities.go:166 | i55 Q8 | PORT |
| 117 | ui/armory.go:77 | i55 Q8 | PORT |
| 118 | ui/combo.go:70 | i52 | WRONG |
| 119 | ui/combo.go:72 | i52 | WRONG |
| 120 | ui/crosshair.go:56 | i55 Q8 | PORT |
| 121 | ui/ending.go:478 | i55 Q8 | PRIOR |
| 122 | ui/ending_test.go:19 | i55 Q8 | PORT |
| 123 | ui/inventory_input.go:288 | i55 Q8 | PORT |
| 124 | ui/minimap_draw.go:196 | i55 Q8 | PRIOR |
| 125 | ui/popup.go:144 | i55 Q8 | CONFIRMED |
| 126 | ui/popup.go:44 | i55 Q8 | PORT |
| 127 | ui/popup.go:83 | i55 Q8 | CONFIRMED |
| 128 | ui/screens.go:9 | i55 Q8 | PORT |
| 129 | ui/strategic.go:170 | i55 Q8 | PORT |
| 130 | ui/text.go:241 | i52 (as text.go:177) | CONFIRMED |
| 131 | ui/text_test.go:53 | i55 Q8 | PORT |
| 132 | world/particles/particles.go:8 | i55 Q8 | PORT |
