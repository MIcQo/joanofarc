# i62 - overhead unit name labels and the building/item target panel

Scope: Q1 the overhead name label (`0x520E80` create, `0x5215F0` per-frame update, driver `0x43B890`); Q2 the item branch of the HUD target panel (setter `0x6FE340`, draw `0x6F9B60`, tick `0x6FD8B0`).
Sources: text dump (`dq.py`), raw disassembly (`dis.sh`, lldb reads of `.rdata`), shipped `unit/unit.res`, `Resource/INTERFAC.SET` and item `.pro` files (read-only).
Tags: [C] read from code with constants resolved, [S] strongly supported, [H] inferred.

## Headlines

- The name label is added to the scene only by `0x5221C0`, and the driver calls that only when the bar object (`label+0x4E`) exists. So a unit shows a name only if it also has an overhead HP bar (the TriggerType mask `0x6443` filter of `0x520270`). [C]
- In RTS mode the name is shown only for units in the current selection group. The bar has no such gate. [C]
- Name text = `name + " (" + level + ")"`. A team leader shows its own `+0x3D` name (type `Name`). A member shows its leader's `+0x7F` (type `ShortName`, or the garrison or population group name). [C]
- Font `verdana12_reg_outline` (`0xA5CDC0`). Colour: hostile to the controlled hero = (245,65,33,255), otherwise (76,127,255,255). There is no rank or nation table. [C bytes; S channel order]
- The label is screen-constant: per frame size = `k * 0.0044 * pixelExtent`, where k = depth/near as for the bar. That is about 1.02 screen px per font px at H = 768. Anchor z = feet + 96 (+30 mounted) + 0.064·k. [C]
- Item target panel: there is **no name text** for items. FACTS 618 "name text (8,130)" applies to units only. [C]
- Item bar width uses the scale **78.0** (`0x9DE8E0`); the unit sword layout uses **94.0** (`0x9DE8B0`). EHPBAR itself is 94 px wide. The Go building path uses the sprite width (94) and is therefore wrong. [C]
- The type icon comes from the item type's `StructionType` (+0x1C): 1 TOWER, 2 WALL, 3 GATE, 4 WOODGATE, 5 **DOOR** (keyword `WOODDOOR`), 6 TRUNK. With kind <= 0 no panel is drawn at all. [C]
- The HP snapshot `+0x2C` is filled and eased only for item class 1 GATE (+0xC2) and class 4 WALL (+0xC6). An OBSTACLE such as the TRUNK keeps a stale `+0x2C`, normally 0, so it shows no bar and no tip. [C]

---

## Q1. Overhead unit name labels

### Q1.1 Which function draws the name; what is 0x44A660

**ANSWER.**
- `0x44A660(unit)` = `unit+0x33 != 0`, i.e. "the unit leads a team (has a team object)". [C]
- `0x4216D0(unit)` returns the leader record:
  - the unit itself when `0x44A660(unit)`;
  - else the unit with recno `unit+0x37`, when that recno is valid (`0x428B70 == 0`);
  - else 0. [C, dis `0x4216D0..0x42171F`]
- The label object (0x53 bytes) is created per unit in the unit-init `0x52B970` and stored at `unit+0x31D`. This happens only when `unit+0x102 != 0` (AI-driven) or the unit is the main character `DAT_00A47C36`. Init `0x5201D0` stores the recno at `+0`, the hostility at `+0x46`, then calls `0x520270` (bar) and `0x520E80` (name). [C]
- `0x520E80` builds the name as a text billboard:
  - `0x6351A0` creates the billboard object, stored at `label+0x4A`;
  - `0x624F00`/`0x625C50` build the glyph mesh;
  - `0x636040` renders it with the font and colour;
  - `0x636AA0` normalises it.
- The billboard is drawn by the generic scene driver (`0x5EBAC0` → `0x635760`, see i59), camera-facing type 0. The glyph quads use RS 6 (FACTS 520). [C create; S RS]
- `0x5215F0` is the per-frame update: position, size, rebuild and hide. [C]

**EVIDENCE.**
- `0x44A660`: `return *(int*)(param_1+0x33) != 0`.
- `0x52B970` l.292-304: `if ((unit[0x81]!=0 && +0x31D==0) || (*unit==DAT_00A47C36 && +0x31D==0)) { new(0x53); 0x520170; +0x31D = obj; 0x5201D0(*unit) }`.

### Q1.2 Which units get a name

**ANSWER.** All of the following must hold:
1. The label object exists: `unit+0x102 != 0` or the unit is the main character (Q1.1). [C]
2. The bar object exists, i.e. the unit type's TriggerType mask has any of `1|2|0x40|0x400|0x2000|0x4000` (i58 Q3). [C]
   - Reason: the only path that adds the label to the scene is `0x5227F0`, whose only caller is `0x5221C0`.
   - `0x43B890` calls `0x5221C0` only when `label+0x4E` (the bar) != 0.
   - `0x5201D0` sets `+0x48 = 0` (not in scene), and `0x520E80` never adds it.
3. The unit leads a team (`0x44A660`) or has a valid leader (`0x4216D0 != 0`). [C]
- Relation and rank do not matter. Enemies, allies, companions and captains are all labelled when they pass 1-3. [C]
- Loners (no team, no leader) never get a name. [C]
- A unit whose leader record disappears has its label destroyed and its cached name cleared on the next update (`0x5215F0` l.83-86). [C]
- The controlled hero is hidden outside RTS (driver). [C]
- Companions (i61 team objects for rank > 2) are leaders, so they show their own name. [S: requires `+0x102 != 0` on them]

### Q1.3 Text

**ANSWER.** [C]
- Name source:
  - `nameSrc = (unit+0x33 != 0) ? unit+0x3D : leader+0x7F` (leader = `0x4216D0`).
- Format:
  - `text = nameSrc + " (" + itoa(unit+0x124, base 10) + ")"`.
  - The level is the labelled unit's own level, not the leader's.
  - `label+6` caches the bare `nameSrc` (copied before the level is appended); `label+2` caches the level.
- Field meanings:
  - Unit `+0x3D` (char[0x40]) is set from type `+0xB4` = unit.res `Name` (`0x4F8550`). It is overwritten by `set_unit_name` (`0x656350`), by the garrison spawner (place `+0x81`, `0x467590`), and by the population loader (`0x558A60`, first name).
  - Unit `+0x7F` (0x20) is set from type `+0xDE` = unit.res `ShortName` (`0x525080`: the third string after `CFileName` and `Name`; confirmed in unit.res: `Name : English Horse A`, `ShortName : English Horse A`). It is overwritten by the garrison (place `+0xC1`, the group name) and by the population loader (second name, only when non-empty).
- So a captain shows e.g. "French Archer Captain (5)", and its members show the captain's ShortName with their own level.

**EVIDENCE.** Dis `0x520F70..0x521012`:
- `strcpy(label+6, 0x9CFB9C "")`;
- `if 0x44A660(unit): strcpy(buf, unit+0x3D) else if leader: strcpy(buf, leader+0x7F)`;
- `strcpy(label+6, buf)`;
- `strcat(buf, 0x9D0540)`, where bytes `20 28 00` = `" ("`;
- `strcat(buf, 0x590130(level))` = `_itoa(v, buf, 10)`;
- `strcat(buf, 0x9D7A84)`, where bytes `29 00` = `")"`.

### Q1.4 Font and colours

**ANSWER.**
- Font object `0xA5CDC0` = `verdana12_reg_outline`. The bitmap grid font is created in `0x4D6FE0` with `(0x10, 0x10, 0x3C, 0x21, 0xFF, 1, 1, 0)`. The same font is used for both relations: both branches at `0x52107D`/`0x521086` load `0xA5CDC0`. [C]
- Colour, via `0x42A260(b0,b1,b2,b3)`:
  - hostile (`0x5094D0(unit, DAT_00A5B9E8) != 0`, hostile to the controlled hero): `(0xF5, 0x41, 0x21, 0xFF)`;
  - otherwise: `(0x4C, 0x7F, 0xFF, 0xFF)`.
  - [C bytes]
- Reading the bytes as (r,g,b,a), the same convention i30b used for the bar (friendly blue / hostile red, FACTS 643 "0x42A260(r,g,b,a)"), gives hostile (245,65,33) orange-red and friendly (76,127,255) blue. [S channel order]
- There is no rank (`+0x120`) or nation dependency, unlike the bar. [C]

**EVIDENCE.** Dis `0x5211A2..0x5211DD`:
- hostile: `push 0xff; push 0x21; push 0x41; push 0xf5` → args (0xF5, 0x41, 0x21, 0xFF);
- friendly: `push 0xff; push 0xff; push 0x7f; push 0x4c` → args (0x4C, 0x7F, 0xFF, 0xFF).
- Font string: lldb read of `0x9D5F4C` gives `verdana12_reg_outline`. It is pushed with ECX `0xA5CDC0` at `0x4D74BF..0x4D74C9`.

### Q1.5 Size rule (screen-constant)

**ANSWER.** [C]
- `0x636AA0` measures the glyph mesh and normalises it:
  - `+0x2F = (maxY - minY) + 1`;
  - `+0x33 = (maxZ - minZ) + 1`;
  - min and max start at 0;
  - the vertices are then remapped to `(v - min)/extent - 0.5`, so the text box is centred on the anchor.
  - The extents are in glyph-mesh units built at scale 1.0 (`0x625C50(..., 1.0, 1.0)`), i.e. font pixels. [S units]
- Every frame `0x5215F0` computes `k = |anchor - eye| / |X - eye|` exactly as the bar does (i59: k = depth / near). Then:
  - height `+0x19 = k * 0.0044 * (+0x33)`;
  - width `+0x15 = k * 0.0044 * (+0x2F)`.
- The creation-time sizes (text width from `0x405F97`, line height from `0x6253F0(2, 1.0)`) are overwritten on the first update.
- On screen this is `0.0044/near * yScale * H/2` px per font px. With near 4.0 and fovY 45 deg: `0.0013278 * H`, i.e. 1.0198 at H = 768 and 0.797 at H = 600. It is constant at every distance. [S, from the i59 near/fov]

**EVIDENCE.**
- Dis `0x5219D5..0x521A30`:
  - `fld d1; fdiv d2; fmul qword [0x9D7A98]; fmul [label+0x4A]+0x33` → `0x4082B0` (= `0x635DB0`, sets +0x19, height);
  - the same with `+0x2F` → `0x409E3A` (= `0x635D80`, sets +0x15, width).
- `0x9D7A98` = `0x3F7205BC01A36E2F` = 0.0044 (double). `0x9D3E18` = 0.5 (double).

### Q1.6 Anchor relative to the bar

**ANSWER.** [C]
- `z0 = unit.z (+0x16) + 96.0` (`0x9D7A80`), plus 30.0 when mounted (`+0x1E2 != 0`, `0x9CFC04`). x and y are the unit position (`+0xE`, `+0x12`).
- k is measured at `(x, y, z0)`. Then `z = z0 + k * 0.064` (`0x9D7A88` = double 0.064), and the position is set.
- The bar anchor uses the BodyShape table (95 default, 85, 77, 360, 625, 825; i30b), but the name always uses 96.
- For the default BodyShape the name centre is therefore `1 + 0.064k` world units above the bar centre, which is 1.067 bar heights. On screen that is `0.064/near*yScale*H/2` ≈ 14.8 px at H = 768, against a bar height of about 13.9 px. The text therefore sits directly on top of the bar (a 16 px font nearly touches it).
- For BodyShape 8, 10 and 0xB (825/625/360) the name is far below the bar. [C consequence]

**EVIDENCE.** `0x5215F0` l.89-93 and dis `0x521A35..0x521A6B`: `fld z; fld d1; fdiv d2; fmul qword [0x9D7A88]; faddp; fstp z; 0x40A691 (setPos)`.

### Q1.7 Visibility

**ANSWER.** All of the following, in order. [C]
1. Render loop `0x44C800` l.164-171: unit `+0x31D != 0`; if `unit+0x22 >= 3` → hide (`0x522850`).
2. Driver `0x43B890`. Hide (`0x522850` hides both bar and name) unless all hold:
   - actor visible (`0x44CEE0`, actor `+0x10A`);
   - no cut scene (`0x42CED0`);
   - `+0x27` (`_DAT_00A48CE7`) != 0;
   - not (unit is the controlled hero `DAT_00A5B9E8` and not RTS);
   - `unit+0x22 < 3`.
   - If all hold: `0x5221C0` (re-add bar and name to the scene) when the bar exists, `0x6141A0`, `0x4FB320`, `0x5215F0`.
3. `0x5215F0`:
   - `if (DAT_00A5B9F8 == 4 /*RTS*/ && !0x453590(controller 0xA5B9E8, recno))` → remove the name from the scene (`0x5228E0`).
   - `0x453590` scans the current selection group: count `ctl+0xF9+grp`, entries `ctl+0x105+grp*400+i*4`, grp = `ctl+0x1236`.
   - So in RTS only selected units show names. [C]
4. `0x5215F0` processing needs `+0x2B` (`DAT_00A48CEB`) != 0. When it is 0 the label is neither updated nor hidden. F11 (`0x562F40`) toggles `+0x23`/`+0x27`/`+0x2B` together, so in practice F11 hides both. [C]
5. Distance: if `|anchor - eye| > 1000.0` (`0x9CF778`) and not RTS, both sizes are set to 0.01 (`0x3C23D70A`), which makes the label invisible. [C]
6. Rebuild triggers in `0x5215F0` (each one destroys the label with `0x5213B0` and recreates it with `0x520E80`): [C]
   - hostility vs `label+0x46` changed;
   - `unit+0x124` (level) != `label+2`;
   - the leader is not the unit itself and `strcmp(label+6, leader+0x7F) != 0`. A leader's own `+0x3D` rename does not trigger a rebuild. [C]
   - Lazy create: label missing, leader record present and `label+6` empty → `0x520E80`.

### Q1 Go spec

```
// per unit with a bar (overhead pass, after the bar; same gates as the bar first)
if !unit.AIDriven(+0x102) && unit != mainChar { no label }
if !barExists(unit) { no label }                    // TriggerType & 0x6443
leader := unit.TeamObj != nil ? unit : validUnit(unit.LeaderRec /*+0x37*/)
if leader == nil { no label }
if RTS && !selectedInCurrentGroup(unit) { hide name }
if !flagNames(+0x2B) { keep previous state }        // F11 flips it with the bar flag
name := unit.TeamObj != nil ? unit.Name /*+0x3D*/ : leader.ShortName /*+0x7F*/
text := name + " (" + strconv.Itoa(unit.Level /*+0x124*/) + ")"
font := "verdana12_reg_outline"
col  := hostile(unit, controlledHero) ? RGBA(245,65,33,255) : RGBA(76,127,255,255)
pw, ph := glyphMeshExtent(text) + (1,1)              // font px, as 0x636AA0
z0  := unit.Z + 96 + (mounted ? 30 : 0)
k   := depth(unit.X,unit.Y,z0) / near                // same k as the bar (i59)
w, h := 0.0044*k*pw, 0.0044*k*ph                     // world units, camera-facing, centred
anchor := (unit.X, unit.Y, z0 + 0.064*k)
if |(unit.X,unit.Y,z0) - eye| > 1000 && !RTS { hidden }
```

- Equivalent screen form: draw the text at native font size times `0.0044/near*yScale*H/2` (about 1.02 at 1024x768), centred on the projected anchor. The depth is the anchor's depth.
- Rebuild the text when hostility, level or the leader's `+0x7F` changes. Unit-level renames of a leader do not refresh it until another trigger fires.
- Unit init must copy type `ShortName` to `+0x7F` (and garrison/population group names over it). The Go unit record needs this field if it is not there yet.
- Go today: no overhead names.

---

## Q2. Building / item target panel

### Q2.1 Setter 0x6FE340(itemRecno), ECX = HUD object

**ANSWER.** [C]
- `+0x38 = clock (DAT_00A500BA)` on every call.
- `item == 0`: `+0x33 = 0`, `+0x2C = 0` (`+0x37` unchanged).
- Otherwise, if `(+0x33 != item || +0x37 != 0)` and the item is valid (`0x485410 == 0`):
  - `+0x33 = item`;
  - `obj = 0x4853E0(item)`;
  - if `obj+0x4E == 1` (class GATE): `+0x2C = vtbl[0x4C](obj)+0xC2` (gate HP);
  - else if `obj+0x4E == 4` (class WALL): `+0x2C = vtbl[0x58](obj)+0xC6` (wall HP);
  - **any other class: `+0x2C` is left unchanged** (stale; 0 after a clear, or the previous target's HP);
  - `+0x37 = 0` (item mode).
- The unit setter `0x6FE280` sets `+0x37 = 1`. The re-set test differs: the unit setter fires when `+0x37 == 0`, the item setter when `+0x37 != 0`.

### Q2.2 Callers (when the panel is set) and clearing

**ANSWER.** [C]
- `0x48CAF0` (GATE handler), only when the message sender (`msg+0xE`) == main character `DAT_00A47C36`:
  - l.100: melee message 1 (sub 1), after a non-zero damage `0x48C8C0`/hit test;
  - l.204: arrow messages 0x40/0x2000 (sub 1) with non-zero damage `0x48C990` and hit test `0x48E430`.
  - Siege 0x4000 does not set it.
- `0x493680` (OBSTACLE handler) l.107 and l.154: hits by the main character.
- `0x54FFD0` (WALL handler) l.297: hits by the main character.
- `0x4450F0` (RTS cursor): cursor kind 2 (item under the attack cursor) → `0x6FE340(ctl+0x1250)`.
- Clear: `0x6FD8B0` (HUD tick): `if (+0x33 != 0 && (unsigned)(clock - +0x38) > 3000) 0x6FE280(0)` → `+0x33 = +0x2C = 0`. This is the same 3000 ms hold as for units.
- Ease in `0x6FD8B0`, item mode (`+0x37 != 1`), only for valid class 1 / class 4 items:
  - `real` = the same getter as in the setter;
  - if `shown < real`: `shown += min(real - shown, 40)` (`< 0x29` → snap);
  - if `shown > real`: `real == 0 ? 0 : shown - min(shown - real, 40)`.
  - Other classes are not eased.

### Q2.3 Draw: item branch of 0x6F9B60 (pass mask 1 only)

**ANSWER.**
- Outer gates (whole target panel): `!0x4301C0`, no cut scene (`0x42CED0`), `DAT_00A48A38 == 0`, `DAT_00A46048 == 0`.
- The item branch runs when the unit branch is not taken. Its own gates: [C]
  - `0x425D50(+0x33) == 0` (item valid);
  - `+0x37 == 0`;
  - `T = itemType(item+0xA)` (`0x425CE0`: base `+0x14` + (id-1)*0x2BF);
  - `T+0x1C (StructionType kind) > 0`;
  - `mask & 1`.
- Bar width w (short), dis `0x6FA1CD..0x6FA2A3`: [C]
  - `w = ftol( (float)(int)+0x2C / (int)T+0x5E * 78.0f )`, with `fild +0x2C; fidivl T+0x5E; fmuls [0x9DE8E0]=78.0`, truncating. T+0x5E = the `.pro` `HP` key.
  - `if (+0x2C != 0 && (short)w <= 1) w = 1`.
  - Kind 3 (GATE) only: `w = ftol( (float)+0x2C / (int)(vtbl[0x4C](obj)+0xC6) * 78.0f )`, with `fild +0x2C; fstp f32; ...; fild obj+0xC6; fdivr f32; fmuls 78.0`. The max HP comes from the gate object, not the type. The same `<= 1 → 1` clamp follows.
- Sprites (all layer 9, HUD atlas `+0x1C` = TUI, white, RS 3), in draw order: [C]
  1. `EHPBAR` at (0x43=67, 0x72=114), cropped `du1=0, dv1=0, du2=w, dv2=8`. The colour comes from `0x5E9640(-1)`. A width of 0 draws nothing: du2 is relative, -1 means full (`0x633500`).
  2. `EHPTIP` at (67 + w, 114), only if w != 0.
  3. `SBASE` at (0, 0x50=80).
  4. Icon at (8, 0x3C=60), chosen by T+0x1C: 1 `TOWER`, 2 `WALL` (`0x9D4464`), 3 `GATE` (`0x9D445C`), 4 `WOODGATE`, 5 `DOOR` (`0x9DE8A8`), 6 `TRUNK`. Any other value draws no icon (the switch has no default).
- No text. Neither the pass-1 branch nor the pass-4 text code draws anything for items. The name `(8,130)` `Goudy12(18) target unit` is unit-only. [C; dis range `0x6FA163..0x6FA651` contains no `0x403F30`/`0xA56DA0` call]

**StructionType parse** (`0x4A0160` l.94-130, keyword `StructionType`, compared with `0x7C07B0` = case-insensitive):
- `TOWER` 1, `WALL` 2, `GATE` 3, `WOODGATE` 4, `WOODDOOR` 5, `TRUNK` 6. Otherwise the kind stays 0 (no panel). [C]
- Data: the GATE-class `.pro` files use Gate / WOODGATE / WoodDoor; WALL-class files use Wall / Tower; `TreeTrunk01.pro` is OBSTACLE / Trunk HP 10; `Door_orlean.pro` is TERRAIN / Gate (it can never be a target, since no handler calls the setter for TERRAIN). [C data]
- Sprite rects from INTERFAC.SET (tui): `ehpbar` 94x8; `ehptip` 6x8; `sbase` 176x60; `tower`, `wall`, `gate`, `woodgate`, `Door`, `trunk` 64x68. [C data]

**Consequences.** [C]
- A TRUNK (OBSTACLE) target shows SBASE and the TRUNK icon, with a bar only if the stale `+0x2C` is non-zero. It is normally 0 after a timeout; after switching from a unit target it holds that unit's HP, divided by T+0x5E = 10, so the crop exceeds the 94 px sprite.
- The full item bar is 78 px, i.e. 83 % of the 94 px EHPBAR.

### Q2 Go spec

```
// setter 0x6FE340
func (t *hudTarget) setItem(ps, item) {
  t.stamp = clock
  if item == 0 { t.rec, t.shownHP = 0, 0; return }          // isUnit unchanged
  if (t.rec != item || t.isUnit) && itemValid(item) {
    t.rec = item
    switch obj.Class { case GATE(1): t.shownHP = obj.HP /*+0xC2*/
                       case WALL(4): t.shownHP = obj.HP /*+0xC6*/ }   // others: keep stale value
    t.isUnit = false
  }
}
// tick: same 3000 ms clear (via the unit setter(0)); ease +-40 only for GATE/WALL items, snap 0 when real HP is 0
// draw (sprite pass), when !isUnit && itemValid && T.StructionKind > 0:
w := int16(trunc(float32(shownHP) / float32(T.HP /*+0x5E*/) * 78))
if T.StructionKind == 3 { w = int16(trunc(float32(shownHP) / float32(obj.MaxHP /*gate +0xC6*/) * 78)) }
if shownHP != 0 && w <= 1 { w = 1 }
SpriteCrop(TUI "EHPBAR", 67, 114, w, 8)     // w == 0 draws nothing
if w != 0 { Sprite(TUI "EHPTIP", 67+w, 114) }
Sprite(TUI "SBASE", 0, 80)
Sprite(TUI icon[kind], 8, 60)  // {1:"TOWER",2:"WALL",3:"GATE",4:"WOODGATE",5:"DOOR",6:"TRUNK"}
// no name text for items
```

Go differences (`internal/ui/hud.go` l.157-191, `internal/engine/hud_target.go`):
- `hud.go` computes `hpw` from `spriteW("EHPBAR")` = 94 for every layout. The original uses 94.0 only for the unit sword layout (`0x9DE8B0`, bar at x = 47). It uses **78.0** for both SBASE layouts: the unit-building layout (type `+0x118` not in {0,1}, x = 67) and items. [C]
- `hud.go` draws `out.Text(..., t.Name, 8, 130)` for buildings too. Items must draw no text. [C]
- `hud.go` crops with height 0 (whole height). The original passes dv2 = 8, which equals the sprite height, so there is no visible change. [C]
- The original's width is truncated float (`ftol`), not integer division. It is not clamped to max; the Go `min(val, max)` differs only when HP > max. [C]
- `0x6FE340` is not ported (`hud_target.go` header). Hook it from the GATE, OBSTACLE and WALL hit handlers when the attacker is the main character, and from the RTS attack-cursor hover on an item.

---

## Side note (unit branch, not asked)

- `0x6F9B60` pass 4: when the target unit's team leader (`**(short**)(unit+0x33)`) has `+0x104 == 4`, the target name is the overhead label's bare name `*(unit+0x31D)+6`, with no level. Otherwise it is type `+0xB4` + " (" + `0x4E1360(level,1)` + ")". [C]
- `hud_target.go:103` uses the type `name` [H], which is right for the second case only.

## Conflicts with earlier reports

- FACTS 657 / i30b G4 / i58 Q3: the label text colours were [H]; they are now (245,65,33) hostile and (76,127,255) friendly, with the same font for both. The gate "leader record `0x4216D0` or `0x44A660`" is refined: `0x44A660` = team leader, `0x4216D0` = self-or-leader. Corrections to the visibility rules:
  - names show only on units with a bar;
  - in RTS only selected units show names;
  - `+0x2B` freezes rather than hides.
- FACTS 618: "type icon TOWER/WOODGATE/TRUNK (8,60); name text (8,130)". The icon set is TOWER/WALL/GATE/WOODGATE/DOOR/TRUNK, and the name text is unit-only. The item bar is at x = 67 (the second bar position), scale 78.
- i59 Q2 note "name label probably screen-constant": confirmed, with constant 0.0044 per font px.

## Open points

- The (r,g,b,a) channel order of `0x42A260` is taken from the i30b/FACTS 643 convention and was not re-derived from the vertex packer. [S]
- That glyph-mesh units equal font pixels at scale 1.0 (`0x625C50`) is [S]. The 16x16 cell grid font gives a line height of about 16 px.
- `+0x102` on companion heroes was not checked here (it decides whether they have a label object at all).

## FACTS lines (to be merged by the FACTS owner)

- i62: overhead name label 0x520E80/0x5215F0: label object unit+0x31D made in 0x52B970 only for +0x102 != 0 or main char; added to the scene only via 0x5221C0 (driver, needs bar +0x4E), so names only on units with a bar; needs team leader (0x44A660 = unit+0x33 != 0) or valid leader (0x4216D0 = self if leader else unit(+0x37)); text = (leader ? unit+0x3D Name : leader+0x7F ShortName) + " (" + itoa(unit+0x124) + ")"; font verdana12_reg_outline (0xA5CDC0); colour 0x42A260 hostile-to-controlled (F5,41,21,FF) else (4C,7F,FF,FF), no rank table | 0x520E80,0x5215F0,0x44A660,0x4216D0,0x52B970 | C (channel order S) | i62#Q1
- i62: name label per frame: k = depth/near (as bar), h = k*0.0044*(+0x33), w = k*0.0044*(+0x2F) (glyph extents +1 from 0x636AA0, text centred); anchor z = feet + 96 (+30 mounted) + 0.064*k; hidden > 1000.0 outside RTS; in RTS only for units in the current selection group (0x453590 on 0xA5B9E8); rebuild on hostility/level/leader +0x7F change | 0x5215F0,0x636AA0 | C | i62#Q1
- i62: item target 0x6FE340: +0x37 = 0, +0x2C HP only for class 1 GATE (+0xC2 via vtbl+0x4C) or class 4 WALL (+0xC6 via vtbl+0x58), other classes keep stale +0x2C; set by GATE 0x48CAF0 (melee, arrows), OBSTACLE 0x493680, WALL 0x54FFD0 hits by main char DAT_00A47C36 and RTS cursor kind 2 0x4450F0; cleared after 3000 ms by 0x6FD8B0; ease +-40 for GATE/WALL only | 0x6FE340,0x6FD8B0 | C | i62#Q2
- i62: HUD item panel (pass 1, kind T+0x1C > 0): w = ftol(+0x2C / T+0x5E(HP) * 78.0) (GATE kind 3: / gate obj +0xC6), w = 1 if +0x2C != 0 && w <= 1; EHPBAR (67,114) crop w x 8, EHPTIP (67+w,114) if w, SBASE (0,80), icon (8,60) by StructionType 1 TOWER 2 WALL 3 GATE 4 WOODGATE 5 DOOR (key WOODDOOR) 6 TRUNK; no item name text; unit sword layout scale is 94.0 (0x9DE8B0), SBASE layouts 78.0 (0x9DE8E0) | 0x6F9B60,0x4A0160 | C | i62#Q2
