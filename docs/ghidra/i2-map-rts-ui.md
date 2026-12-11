# i2 - `.map` marker loader (Q3.21/Q3.5), RTS exit / edge scroll / formation, UI interpretation (Q4.13)

Ghidra headless on `joan.exe` (read-only). All addresses are VAs. Float constants were read from the exe bytes (`m:`/direct file read) before citing.
Tags: **C** confirmed in decompiled/disassembled code, **S** strong inference, **U** unresolved.
Corrections to earlier docs are collected in section 4.

---------------------------------------------------------------------------------------------------

## 1. Q3.21 / Q3.5: the `.map` loader, units and placement  (CONFIDENCE: loader + field meaning **C**; screen placement formula **C/S**)

### 1.1 Where it lives
**ANSWER.** The loader is `FUN_0071BF10(stageId)` in `d:\ww\interfac\minires.cpp` (called by `0x71B020`, which runs on mission/stage start; `0x71B080` frees). The extension literal is `".MAP"` at **`0x9DEE60`** (4 bytes, below the 5-char string-search floor, which is why earlier string searches missed it; xrefs `0x71C05D`, `0x71C1A5`). The path is assembled as `dirOfStage + zone[+0x20] + ".MAP"`, one file per **zone** of the stage (`FUN_00420240(stageId)` = stage record; zone count at `+0x72`, zone pointer array at `+0x7A`, zone name at `zone+0x20`, zone origin ints at `zone+0x44` / `zone+0x48`). Pass 1 only sums the `u32 count` of every zone file (`obj+9` total, `+1` for a trailing synthetic cursor record); pass 2 allocates `total * 0xAE` bytes at `obj+0xD` and reads every record.

### 1.2 File layout (all 37 shipped files validated, see 1.6)
File reader = `FUN_00588000` memory-file with the **length-prefixed string** mode on: `FUN_00588A80(buf, cap)` = `u16 len`, then `min(len,cap)` bytes, rest skipped, tail zero-padded; `FUN_005893C0` = raw `i32`.
```
u32 count
record[count] (stride 164 bytes; the only non-empty `*w.map` with stride 162 (S2L1w) is the same minus the two trailing flag bytes (corrected by i35 3.3: the reader always uses 164 and mis-parses this file); S4L1w is stride 164):
  +0   u16 0x40, char name[64]      script handle (strcmp with set_minimap_icon_display_enable arg)   -> mem +0x00
  +66  u16 0x08, char icon[8]       sprite name in MAPICON (minimap) AND model name MODEL\<icon>.SMO  -> mem +0x40
  +76  i32 type                     stored as u16 at mem +0x49: 0 = fixed point, 1 = follow named unit, 2 = follow the controlled hero
  +80  u16 0x40, char label[64]     for type 1: unit handle to follow (FUN_0051FDD0(label))          -> mem +0x4B
  +146 i32 x                        mem +0x8B  float = (float)x + zone.originX (zone+0x44)
  +150 i32 y                        mem +0x8F  float = (float)y + zone.originY (zone+0x48)
  +154 i32 v                        mem +0x93  float = (float)v     (NOT a radius, see 1.4)
  +158 i32 w                        mem +0x97  float, runtime heading in degrees for types 1/2 (written each frame); file value ignored
  +162 u8 flag0, u8 flag1           mem +0xA0 / +0xA1; flag0 != 0 = "pulsing" icon (drawn through the animated path); all shipped files: 0
```
Runtime-only fields set by the loader: `+0x9F` **enabled = 1**, `+0xA2` blink phase = 0, `+0xA6/+0xAA` per-icon quad geometry objects (built here from the MAPICON sprite: quad of `spriteW x spriteH` centred on the point, vertex alpha `0x33`, texcoords from the sprite rect), `+0x9B` radius = `spriteW/2 - 3.0` for type 0 else `sqrt(w^2+h^2)/2` (`_DAT_009CF794 = 2.0`, `_DAT_009CF798 = 3.0`); it is only used to cull icons that are fully outside the panel. A final synthetic record `"Cursor"/"CURSOR"` (type 2) is appended.
Note: with the prefixed reader the two 1-byte flag reads would consume 3 bytes each; the shipped files have only 2 trailing bytes. Treat the stride as `(len-4)/count` (164 or 162, as g8 already did) and the flags as always 0.

### 1.3 Enable/disable (script)
`set_minimap_icon_display_enable(name, on)` = script id `0x17A` calls `FUN_0071D150(name, on)`: loops the record array, `stricmp(record.name, name)` (`FUN_007C07B0`), sets `+0x9F = on`, returns 1/0. **Default after load is ENABLED (1)**; scripts switch markers off (e.g. S1L1 sets `ecampS1L1` off and keeps `fcampS1L1`). This corrects h5 ("keep markers hidden until enabled"). Every consumer tests `+0x9F != 0`.

### 1.4 Units and meaning of x, y, v
- **x, y are world coordinates in the same unit as unit positions** (`0x4FEDB0` floats) [C]: type 1/2 markers read the live unit position from the same slot, and the placeholder (12000, 14000) in S1L1 is simply off-play-area. Validated: `S2L1w.map` (162-byte records) holds exactly the `S2L1_2.map` numbers e_camp (7413,3505,700) / fcamp (7415,3456,700) with `w = 0` at +158, i.e. the same world coordinates, no per-file transform.
- **v is the third world coordinate (height Z), not a radius** [C]: minimap draw passes it to the 2-D transform `FUN_0070FA70(out, x, y, z)` which ignores it (it overwrites `arg4 = 0`); the world-map 3-D marker pass (`0x730BE0`) uses `pos = (x, y, v) * 0.01220703125` (`_DAT_009DF420`) and then probes the terrain with a vertical segment `v +/- 1000.0` (`_DAT_009CF778`), snapping `z` to the first hit. Typical values (50, 500, 1500, 2000...) are therefore "probe start height" hints, not sizes. The earlier "castle 2000 / camps 170 radius" reading is wrong.
- `w` (+0x97): unit heading in degrees (`FUN_004FF850 / (pi/180)`, `_DAT_009CF884 = 0.017453292`), only meaningful for types 1/2; used as icon rotation.

### 1.5 Placement on the minimap and big map
Minimap panel (`0x70E500` -> `0x716010(flagged)`, called twice: `716010(1)` pulsing icons first, then `716010(0)` static; i30d adds what this list misses: the half-black vision overlay quad `0x6332B0(W-211, 10, layer 9, mask texture, 199, 199)` between the markers and `FRAME`, gold markers and territory pings):
```
panel rect:  x = W-211 (0xD3), y = 10, size 199 x 199 (FRAME sprite at (W-215, 6); _DAT_009CFC20 = 10.0; clip bounds W-11 .. W-211, 10 .. 210 (_DAT_009DEDDC = 210.0))
view window (0x714040, per frame, centred on the controlled hero hx,hy):
    ex,ey = (minires+0x21, +0x25)   if zoomLevel == 0     (world units covered by the window)
            (minires+0x29, +0x2D)   if zoomLevel == 1      [+0x21/+0x25 = worldSize / tile counts, set in 0x71B6A0]
    view.x0 = round(hx - ex/2)   (obj+0x1D)      view.yTop = round(hy + ey/2)   (obj+0x21)
marker -> panel:  fx = round(x) - view.x0 ;  fy = view.yTop - round(y)          (FUN_0070FA70; round = FUN_00590740(x,0,mode 0) = round half away from zero)
    lx = 199 * fx / ex ;  ly = 199 * fy / ey           (panel size shorts obj+0xA/+0xC; 0x715EA0 sets them)
    rotation r = obj.short(+0x2B) mod 4 (set_minimap_rotation):
        r=0: sx = (W-211) + lx          sy = 10 + ly
        r=1: sx = (W-211) + ly          sy = 10 + 200 - lx          (_DAT_009CFCA0 = 200.0)
        r=2: sx = (W-11)  - lx          sy = 210 - ly
        r=3: sx = (W-211) + 199.5 - ly  sy = 10 + lx                (_DAT_009DEDD8 = 199.5)
draw only if the circle (sx,sy,radius +0x9B) is fully inside the clip rect.
```
Sprite selection: the `icon` string is looked up as a MAPICON sprite (`FUN_00620B40`; names seen: fcamp, e_camp, fcastle, e_castle, ftown, e_town, fbarrack, fpotion, fweapon, ironmill, sawmill, workshop, siege; case-insensitive, `Fcamp`/`Ftown` occur). Static icons use the prebuilt quad (`0x6349B0(x,y,layer 9|10,quad,rotation,0,0,1.0)`), rotation = `(-w - 180) deg` (type 2: `(-w - 180) * pi/180 - r*90*pi/180`; `_DAT_009CFA10 = 180.0`, `_DAT_009CFBA8 = 90.0`, `_DAT_009CFBBC = 270.0` for the non-type-2 case). Pulsing icons (flag0): `phase = (phase + dt*512/1000) % 512` (`DAT_00A500BE` = tick ms), alpha byte = `phase <= 256 ? phase : -phase` (triangle, 1 s period), drawn as a plain sprite (`0x633500`) clipped to the panel.
Big map (`0x72E480`, page byte `+0x80 == 5`) draws the same records with the same type rules in screen space (tile-scrolled), and `0x730BE0` additionally instantiates `MODEL\<icon>` (the SMOs `fcamp, e_camp, fcastle, e_castle, ftown, e_town, fbarrack, fpotion, fweapon, ironmill, sawmill, siege` exist in `model/`) as 3-D markers at `(x,y,v)*0.01220703125`.

### 1.6 Validation against the real data (`/Volumes/WDBLACK/.../map`)
All 37 files parse: stride 164 (33 files), stride 162 (`scenario2/S2L1w.map`, 2 records `e_camp`/`fcamp`, last field `w` at +158..162 = 0), count 0 (3 files); `S1L1w`, `S3L1w`, `S5L1w` = `count 0` (4 bytes). Every record: both u16 prefixes `0x40`/`0x08`, `type = 0`, flags 0, `x,y` in 726..15354, all inside 16384. Examples: `S1L1.map` = fcastle_s1l1 `fcastle` (8116, 726, 2000), fcampS1L1 `fcamp` and ecampS1L1 `e_camp` both (12000, 14000, 170); `S4L1w.map` has 11 records (stride 164). friendly/enemy pairs (`fcamp*`/`ecamp*`, `ftown`/`e_town`, `fcastle`/`e_castle`) sit ~50-90 units apart so that the script can toggle which colour shows.

### GO SPEC (`internal/format/mapmarker`, `internal/ui/minimap`)
```go
type Marker struct { Name, Icon, Label string; Type int32; X, Y, V, W float32; Pulse bool; Enabled bool }
// file: u32 count; records stride=(len-4)/count (must be 162 or 164)
// name: u16 len(0x40)+64B; icon: u16 len(8)+8B; type: i32; label: u16 len(0x40)+64B; x,y,v,w: i32 x4; [flag0,flag1 u8 only when stride==164]
// Enabled defaults TRUE. SetIconEnabled(name, on) = case-insensitive name match (script ids 0x17A set / 0x17B get).
// minimap window: centre on hero, ex,ey = world units per window (zoom 0/1), scale 199px; clip to (W-211,10,199,199); rotation cases 0..3 as above.
// type 1: position of the unit whose handle == Label; type 2: controlled hero; W = unit heading deg. v is Z (ignore in 2-D).
```
Open **U**: values of `minires+0x21/0x25/0x29/0x2D` (computed in `0x71B6A0` from the INTERFAC tile table: world size / tile counts) and `zone+0x44/+0x48` (assumed 0 for the single-zone `*.map`).

---------------------------------------------------------------------------------------------------

## 2. RTS (Q2.24 / Q2.25 leftovers)

### 2.1 What ends RTS mode  (CONFIDENCE: **C**)
Control modes: 0..3 = on-foot schemes, 4 = RTS (`ctl[4]` current, `ctl[5]` previous mode). The only entry/exit primitive is `FUN_0042E040(newMode, allow)`:
```
guard:  ctl+0x81 == 0 (no switch pending)  &&  DAT_00A48CEF != 2  &&  *(short)(ctl+0xCD) == 0
        &&  (ctl[4] != 4 || newMode == ctl[5])      // from RTS you can ONLY go back to the previous mode
        &&  ctl[4] != newMode
body:   0x42DF50(1) (leave old mode, animated) ; if leaving 4: cancel hero order (0x528300) ; ctl[5]=ctl[4]; ctl[4]=newMode; ctl+0x81=1 (pending)
```
Exit triggers, all verified:
1. **Toggle key** (action id `0x17`, DEFAULTK "action/RTS" = F2): `0x42E1A0`: if `(DAT_00A58FA7 > 4 || ctl+0x79 != 0) && DAT_00A48CEF != 1 && != 2` -> `mode == 4 ? 0x42E040(ctl[5]) : 0x42E040(4)`. So RTS is available from **scenario index >= 5** (`DAT_00A58FA7`, the current scenario number) unless `ctl+0x79` (the `allow` flag) is set.
2. **Hero death**: every control tick `0x42F700`: `mode == 4 && hero(ctl[0]) exists && FUN_0042D0E0(hero)` where `0x42D0E0 = (unit+0x135 < 1 && unit+0x120 == 0)` (HP < 1 and not "undead/lingering" state) -> `0x42E040(ctl[5], 0)` (animated exit).
3. **Script `quit_rts_mode`** (builtin id `0x106`, `0x65A320`) = `0x42E040(DAT_00A5B9FC, 0)`. `DAT_00A5B9FC` is the stored on-foot scheme (written by the options handler `0x73CA80`: radio 1 -> 0, 2 -> 3, 3 -> 1, `DAT_00A58023` mirrors it). Because of the guard, it only works when that stored scheme equals the previous mode; otherwise it is a no-op. (`is_rts_mode` = id `0x17D`.)
4. **Hard reset without animation** (`0x42DF50(0)`): mission teardown `0x471010`, stage cleanup `0x42D900` (from `0x56D900`), controller reset `0x42DE70` (called from the six save-load / mission-init paths `0x41BF40, 0x41C810, 0x41D400, 0x41DFE0, 0x41EA60`; it also sets `this+0xED = 0x442F0000 = 700.0` = **initial remembered RTS distance**, answering the h4 "init of this+0xED" item). Hard exit = `0x4404C0(0)`: `ctl+0xF5 = 4`, camera slot 0, `0x6169D0(1)`.
There is no "mission end" check inside RTS itself: victory/defeat go through the mission teardown (4) or the UI pause; RTS has no timer.

### 2.2 The exit routine `FUN_004404C0(animate)` (h4 mislabelled it "rts_aim")  (**C**)
If `FUN_00447860()` (phase already 4) it just finalises. Otherwise: frees the cursor sprite (`this+0x1265`), restores far plane `DAT_00A48CD4 = DAT_00A58050`. `animate == 0` or no camera/controller object -> `+0xF5 = 4` immediately. With `animate`:
- if `this+0x1237` (last selected hero 1..8) is non-zero and that hero is alive/valid (`0x42FF90`), **control switches to that hero** (`0x432300(index)`);
- the (new) controlled hero: `unit+0x102 = 0`, `+0x23F = 0` (AI control off, player control on), current order interrupted (`0x4BB660`, `0x584580(1)`), its order slot `+0x2A5..+0x2BD` is copied to `+0x2BE` and the order cleared (`0x4E4520(0,...)`); **every squad follower of the hero (`unit+0x33` list) also gets its order interrupted and cleared**;
- builds the track `rts_play` from template **`rts_aim`** (keys 0/400/800/1200/1600 ms, pitch 45/45/45/40/45, dist 800): per key `i`, `x,y = lerp(cameraXY, heroXY, i/(n-1))` (`FUN_00447930`), `z = camZ + template z`, heading/pitch = current, dist key0 = current; if `|hero - camera| > 200.0` (`_DAT_009CFCA0`) the track is played in slot 2 (`0x429860(2)`, `0x428850("rts_play")`); `this+0xF5 = 2`, `DAT_00A5704D = 0`, selection cleared (`0x451430`).
- Then `0x442EF0` (phase 2) plays `rts_deinit` (h4 section 2.3) and hands back to slot 0.
So the real exit is two chained camera animations (centre on hero, then the deinit pull-back) and it *always* clears the squad's orders and may switch the controlled hero.

### 2.3 Edge scroll  (**C**, replaces the h4 `*3.0` / "U" part)
`0x445990` (this = controller, `W/H` = `DAT_00A4885C/60`, cursor `(cx,cy) = _DAT_00A516C4/C8`, tests `0x593980(x0,y0,x1,y1)` = cursor inside rect). Margin 10 px. Rect order and the exact per-edge data (read from the push order, not the decompiler):

| edge | rect (x0,y0,x1,y1) | v = (v.x, v.y) | K (rad) | base vector b |
|---|---|---|---|---|
| top | (0,0,W,10) | (cx - W/2, -H/2 - cy) | `_DAT_009CFF34` = 1.5707964 | camera forward xy = renderCam `(+0x78,+0x7C)` |
| bottom | (0,H-10,W,H) | (W/2 - cx, cy - H/2) | 1.5707964 | forward xy (same) |
| left | (0,10,10,H-10) | (cx - W/2, -H/2 - cy) | `_DAT_009CFF28` = 0x400BA058 = 2.18166 | `FUN_0060CBC0(right)` = -right, right = renderCam `(+0x58,+0x5C)` |
| right | (W-10,10,W,H-10) | (cx - W/2, -H/2 - cy) | `_DAT_009CFF24` = 0x3F75BE0B = 0.96032 | right xy |
dead zone: cursor in (10,10,W-10,H-10) -> no scroll, `this+0xE9 = 0`.

```
theta = -(atan2(v.y, v.x) + K)                 // FUN_00421020 = atan2(y,x); matrix = FUN_0060BC50(theta) = rotation about Z
dir   = normalize(b.x, b.y, 0)                 // D3DXVec3Normalize
dir   = TransformNormal(dir, rotZ(theta))      // CCW by theta (D3D row-vector convention: x' = x cos - y sin, y' = x sin + y cos)
speed (this+0xE9): if it is 0.0 and (mouse dx != 0 || dy != 0):
        s = ftol( this+0xED / 2500.0 * 35.0 + 5.0 )     // (0x9CFF30=2500.0, 0x9CFF2C=35.0, 0x9CF878=5.0)
        this+0xE9 = s   (the |dx,dy|*0.3 (0x9CFC4C = 0x3E99999A) value written first is clamped both ways to s, i.e. discarded)
      else keep this+0xE9
pos.xy += dt * (dir * this+0xE9) / 10.0         // dt = DAT_00A500B6 ms
```
There is **no `*3.0`** (h4 misread an unrelated constant). Sanity (1024x768): cursor centred on the top edge gives theta = 0 (pure forward), bottom centre gives theta = -pi (backward), right edge centre `theta = +0.0225` rad (right), corner top-right rotates the forward vector 33.7 deg clockwise (toward right). The K values are the rounded edge-slope angles for 4:3 (atan(1.5) = 0.9828 vs 0.9603), so a 16:9 window slightly skews the diagonal blend; keep the constants for fidelity. Pan keys (same function): bit1 forward, bit2 = -forward... (`FUN_0060CBC0`), bit4 = -right, bit8 = right, each normalised, speed 5.0, `pos += dt*v*5/10` (unchanged from h4). Speed persists while the cursor stays on an edge and is reset to 0 when the cursor returns to the dead zone (the else branch writes `this+0xE9 = 0` and pitch `0x3F490FDB`).

### 2.4 Formation columns  (**C**, corrects h4 `ftol(sqrt n)`)
Both `cols` computations in `0x44CFB0` call `FUN_00590740(sqrt(n), digits=0, mode=2)` then `__ftol`. `FUN_00590740(x, digits, mode)` splits `x*10^digits` with `modf` (`FUN_007B42C2`): **mode 2 = ceil** (`frac > 0 ? int+1 : int`), mode 1 = floor, mode 0 = round half away. So
```
cols(n) = ceil(sqrt(n))      // n=1:1, 2:2, 3:2, 4:2, 5:3, 9:3, 10:4, 16:4, 17:5
```
Layout (unchanged otherwise, constants re-read): bucket spacing 400 (`0x190`), unit spacing 80 (`0x50`) or 200 (`0xC8`) when the unit class (`FUN_0042D0A0(unit+0x3B)+2`) == 8, centring divisor `_DAT_009CF794 = 2.0`:
```
bcols = ceil(sqrt(numBuckets));  b_lat(j)  = ((bcols-1)*400)/2 - (j % bcols)*400 ;  b_row(j) = -(j / bcols)*400      (C int division, trunc)
ucols = ceil(sqrt(n_j));         u_lat(k)  = ((ucols-1)*sp)/2   - (k % ucols)*sp  ;  u_row(k) = -(k / ucols)*sp
local = (row = b_row+u_row, lat = b_lat+u_lat)
world = click + ( c*row - s*lat , s*row + c*lat ),  (c,s) = (cos,sin) of heading = atan2(click - selectionCentroid)  // rows trail behind the click, lat is left of heading
```
(Single-group branch at the top of `0x44CFB0` uses the same `ceil(sqrt(count))` with sp = 80.) Units that are dead (`0x42D0E0`) or have `unit+0x2A5 == 0xC` are skipped; a squad follower (`0x4216D0 != 0`) in a bucket of >= 2 is handled through its leader. Order args: `ftol(x), ftol(y)`, deadline `DAT_00A500BA + 180000`.

---------------------------------------------------------------------------------------------------

## 3. Q4.13: UI interpretation at 1024x768 (`W=1024, H=768`; absolute pixels unless stated; layer = draw layer)
String ids come from `Resource/t_interf.txr` (`id|SECTION|index|text`, CRLF, latin-1) and are quoted verbatim. Sprites are atlas names (`MENU1024`, `COMMELE2`, `IUNITATT`, `INVENT`, ...). Fonts are runtime handles (`DAT_00A51608`, colour objects from `0x42A260(r,g,b,a)`); white (255,255,255,255) unless noted, so font choice is **U** for every table. "Behaviour" cells come from the draw/handler code.

### 3.1 Character details (F1, `unit_attribute`, draw `0x6F6280`, ctor `0x6F5FE0`)  (**C** numbers, **S** labels)
Hero = `DAT_00A5B9E8` (or the RTS-selected hero when `mode == 4`). Two pages share the left card: right panel = attack combo (`0x6EF9E0`, `CB_OT` toggle) or inventory (`0x6D6740`, `WP_OT` toggle) chosen by `this+0x21`; button toggles at (246,19) `CB_OT/CB_DW`, `WP_OT/WP_DW`, `CB_OTG/CB_DWG`. Opens through page 2 of the hotkey dispatcher; hover tooltips appear after 250 ms (`DAT_00A500B2 - ts > 0xFA`).

| element | x | y | w x h / rect | resource | behaviour |
|---|---|---|---|---|---|
| card backdrop | 8 | 8 | sprite `BG` | `IUNITATT` | layer 1 |
| hero name (wrap box) | 36 | 31 | (36,31)-(264,102) | unit name `unit+0x3D`, font id 5 | auto-wrap, shrinks if >2 lines (`0x627D80`) |
| level text box | 26 | 123 | (26,123)-(68,173) | `4E1360(level)` | level = `unit+0x124`, max 30 (`0x1E`) |
| `EXPBAR` | 74 | 168 | width = `barW * (xp - xpPrev)/(xpNext - xpPrev)` | `EXPBAR` | hidden at level 30; table `0x4A4E60(level)+1` = xp threshold |
| XP value (right aligned at 264) | 264 | 122 | | `unit+0x126` | label "Experience" |
| Next-level value | 264 | 143 | | threshold, or `UNITATT 21` "MAX" at level 30 | label "Next Level" |
| coins sprite | 24 | 204 | | `coins1` (<2000) `coins2` (<4000) `coins3` (<6000) `coins4` gold `DAT_00A596C4` | |
| gold value | 264 | 210 | | `DAT_00A596C4` | |
| 6 attribute rows (hit + highlight) | x=8, y = 233, 257, 292, 318, 342, 366 | | hit rect = `highligh` sprite size at (x+8,y+8) minus the 8 px mouse offset; table `DAT_00A277D8`, stride 0x10 = `{x,y,numX,numY,addX,addY,...}` | `highligh` | hover shows tooltip (UNITATT n/n+1 below) |
| row value anchors (x+8,y+8) | 262 | 241,265,306,332,356,380 (= numY+8; numX=254) | | HP `"%d/%d"` (`unit+0x135`, max `0x523320`), Energy `"%d/%d"` (`unit+0x145`, max `0x523700`), Strength `0x5237E0`, Defense `0x5238C0`, Dexterity `0x523860`, Leadership `0x523920` | rows 2..5 are upgradable; the selected row shows the "add" widgets (`ADD_OT/ADD_DW`) at (193,numY..) / (202,..) from the table tail |
| 4 troop-count boxes | 216 | 418, 446, 474, 501 | (216,y)-(283,y+21..23) | `4E1360(unit+0x1B0/0x1B2/0x1B5/0x1B7)` | kill statistics: kills, kills of tier >= 3, critical attacks, critical kills (corrected by i38 2.7; not squad counts) |
| available XP points | 264 | 540 | | `4E1360(unit+0x12C)` | label rect (24,546)-(221,556) |
| available combo points | 264 | 560 | | `4E1360(unit+0x12A)` | label rect (24,566)-(221,576) |

Tooltip hit rects (title id / body id): HP `UNITATT 1/2`, Energy `3/4`, Strength `5/6`, Defense `7/8`, Dexterity `9/10`, Leadership `11/12`; Experience rect (73,126)-(168,137) `13/14`; Next Level (73,150)-(168,161) `15/16`; Available XP (24,546)-(221,556) `17/18`; Available Combo Points (24,566)-(221,576) `19/20`. Tooltips are drawn with `0x6B8DB0(mouseX, mouseY, title, body, 1)`.
Texts: Hit Points "Indicates the available hit points. If your hit points drop to zero, you will die."; Energy Points; Strength; Defense; Dexterity ("relative agility, movement speed, and effectiveness with range weapons"); Leadership ("capacity to lead your troops ... command more units at a time"); Experience; Next Level; Available Experience Points; Available Combo Points; MAX.

### 3.2 Inventory / equipment (right panel of F1, draw `0x6D6740`, 40 px cells)  (**C** geometry, **S** slot names)
Backdrop `PANEL` (324,8) layer 1, `INVENTBG` (340,32). Items are drawn as sprites named by `itemType+0x10` with a **cell size of 40 px**; held item follows the cursor centred (`cursor - w*20`, `cursor - h*20`) and is drawn with the plain icon; the `#M` suffix variant marks the hovered item (corrected by i29). Special name: item `Saint-Catherine-de-Fierbois` is drawn as sprite `JOAN_SWORD_LV10[_n]` (n = sword level suffix; `INVENT 14` socketing a cross).

| zone | origin (hit grid) | cells | icon origin | contents / tooltip |
|---|---|---|---|---|
| Weapon heading | rect (342,26)-(520,46) | | | tooltip `INVENT 2/3` "Weapon ... primary melee weapon" |
| Weapon area (drop highlight) | (351,60)-(511,220) | 4x4 | melee slot icon (343,52), second weapon slot icon (423,52) | item types in `+0x2` / `+0x6` of the equip block (`unit+0x1C1`) |
| Range weapon heading | (342,272)-(520,292) | | | `INVENT 4/5` |
| Range weapon slot | (351,298)-(431,460) | 2x4 | icon (343,290) (equip `+10`), types 0xB/0xC | |
| Ammo slot | (468,304)-(508,464) | 1x4 | icon (460,296) (equip `+14`); count text at (468,304) | item types 0xD..0x12 |
| Enhancers heading | (342,511)-(520,531) | | | `INVENT 6/7` |
| Enhancer belt | (351,544)-(511,584) | 4x1 | icon (343,536) | item type 9 |
| Personal inventory | (538,62)-(778,382) | 6x8 | icon (530 + 40c, 54 + 40r) | heading rect (539,35)-(799,55) `INVENT 8/9` |
| Troop inventory | (538,422)-(778,582) | 6x4 | icon (530 + 40c, 414 + 40r) | heading rect (539,395)-(799,415) `INVENT 10/11` |
Numbers at the cell origin (corrected by i29): the count when `count >= 2` or the item is ammunition, otherwise for enhancers (class 9) the `INVENT 1` text with `level - MinLevel + 1`; drawn (`006255D0`, layer 2); level of wearable items as `INVENT 1` "Lv%1d". Right-click hints on hover: `INVENT 12` "Right click to eat", `13` "Right click to equip", `14` "... insert cross to the Saint-Catherine-de-Fierbois sword", `15` "Right click to view". Item record: `+0 u16 type`, `+0x15 col`, `+0x16 row` (cell units), `+4 u16 stack`; item w,h in cells at itemType `+0x24/+0x26`.

### 3.3 Message log (M, `message_log` ctor `0x6E0E40`, draw `0x6E1130`/`0x6E22E0`, open `0x6E19B0`)  (**C**)
A two-page book, pauses the game (saved speed `DAT_00A500D0`). Layer 2, sprite sets `MSGLOG`, `MSGLOG_B`, `COMMELE2`, `MESSAGE`.

| element | x | y | resource | behaviour |
|---|---|---|---|---|
| book cover | 72 | 136 | `cover` | |
| left page marker | 104 | 152 | `page_l` | |
| right page marker | 512 | 152 | `page_r` | |
| left page: "Mission n" title | 124 | 160 | `4DE160(mission)` = `MSGLOG 2` "Mission %1d" | left aligned |
| right page: "Mission n" | 900 | 160 | same | right aligned (NUM) |
| entry i (0..3), left page | x=124 | y = 202 + 112*i | `ICON_1` frame, portrait sprite (message record `+0x1B`; `M000*` portraits are drawn at +10,+10), `ICON_2` overlay | text box (x+80, y)-(x+350, y+100), message string `+0x17` |
| entry i, right page | x=532 (0x214) | y = 202 + 112*i | same | same |
| left page number | 164 | 652 | `MSGLOG 1` "Page %1d/%2d" (`4DE120(page, total)`) | |
| right page number | 857 | 652 | same | |
| prev arrow | 120 | 652 | `aw_l_ot/aw_l_dw/aw_l_ov` | shown only if `this+0x47 > 0`; page -= 2 |
| next arrow | 868 | 652 | `aw_r_*` | shown if `this+0x47 < this+0x4B - 10`...(`total-10` as coded); page += 2 |
| BACK | hit (462,712)-(561,742) | | `LONGBAR` (1024,712) slides to (0,712) (also left half from (0,712)); 3500 px/s, decel -1500, delay 150 ms | closes (also Esc) |
Pages: left page index = `this+0x47` (odd start), right = +1; consecutive entries of the same mission group are chained through record `+0x0B` while `mission` id matches; max 4 entries per page. Total pages = sum of `0x6E2910(i)` for 9 mission groups.

### 3.4 Mission brief / debrief (objective_menu, `0x71D2D0`, open `0x7226A0(fromMenu)`, page byte `+0x80`)  (**C** geometry, **S** page naming)
Title string by mode: `0x7226A0(1)` -> `OBJMENU 4` "Background"? **U** (title ids `4DBB20` = `OBJMENU 4`, `4DBD60` = `OBJMENU 16` "De-brief", `4DBA60` = `VICT 5` "CONTINUE"); `DAT_00A58FA7 == 8` shows a special title. Pauses the game. Static layout:

| element | x | y | w x h | resource | behaviour |
|---|---|---|---|---|---|
| top LONGBAR | 0 (slides in from -1024) | 132 | | `LONGBAR` | |
| bottom LONGBAR | 0 (slides in from 1024) | 664 | | `LONGBAR` | |
| list frame | 25 (from -356) | 184 | | `TXT_FV` | |
| section list rows (10) | 23 | 220 + 40*i | (23,y)-(383,y+39) hit; fancybar at (103, y), icon at (31, y-3) (`icon_f`/`icon_e`/`icon_m` = friendly/enemy/mercenary, `box_bg`; corrected by i37 section 3: the `icon_*` sprites belong to the commanders page, objective rows use `box_p`/`box_c`/`box_f`), name text box (103,y)-(303,y+36) | `fancybar`, `icon_*` | selects commander/township entry |
| title hit | 256 | 62 | 512 x 48 | | slide target of the page title |
| bottom tab buttons | (162,664) (412,664) (662,664) | | 200 x 30 each | `CS_OT/CS_OV/CS_DW/CS_DS` + `DIAMOND` ornaments | RESTART MISSION / LOAD GAME / NEXT MISSION, `OBJMENU 10/11/12` (corrected by i38 2.8: not tab buttons) |
| small buttons | (387,664) (537,664) | | 100 x 30 | | 2D VIEW (`OBJMENU 26`) and HELP (`OBJMENU 75`) (corrected by i38 2.8) |
| BACK / main | 462 | 664 | 100 x 30 | | `OBJMENU 9` "BACK"; Esc closes |
| detail image | 1024 -> 550 | 182 | | `IMG_F` | slides in from the right at 3500 px/s |
| detail text | 1024 -> 550 | 482 | text box (550,502)-(906,552) | `TXT_FH` | |
| scroll arrows | 478 / 169 | 192, 609 / 194, 620 | | `aw_u_ot/aw_d_ot` | page scroll of long text |
| commander card | 570 | 202 | | `BG_F/BG_E/BG_M` (friendly/enemy/mercenary) | portrait + `hp_bg` at +(13,44), text at (630,622), number at (826,622) |
Sub-pages (switched by `+0x80`): list/brief text pages (`0x725870`), debrief statistics (`0x72A620`), big map (`0x72E480`, page 5; draws the `.map` markers), siege-weapon help. Debrief statistics (`0x72A620`, layer 7, all x relative to 484): bars at y = 204, 244, 284 (`largebar` + `large_la/large_ra` caps) holding "MISSION COMPLETION TIME" (`OBJMENU 35`, centred at 206), "ENEMIES SLAIN" (`36`), "SIDE GOALS COMPLETED" (`37`); gold bars `goldbar` at (488,327) and (488,436); `smallbar` rows at y = 336, 368, 400 with numbers right-aligned at x = 854 (y 338, 370, 402); "GRADE:" (`38`) text at (568,468) and the grade sprite `grade_f/d/c/b/a/ap` at (672,448); `fancybar` header (528,164)-(816,204).
Strings: OBJMENU 1-3 Objectives/Brief/Map; 4-8 Background/Objectives/Townships/Commanders/Battleground; 9 BACK; 10-12 RESTART MISSION/LOAD GAME/NEXT MISSION; 13 In-Game Menu; 14 Mission De-brief; 15 Mission Brief; 16 De-brief; 17-21 MAIN OBJECTIVES/SIDE GOALS/IMPERATIVES/None/SUPPORTING UNITS; 22-24 ENGLISH/FRENCH/MERCENARY; 28 "Level: %1d"; 29-34 unit class names; 35-43 debrief labels (MISSION COMPLETION TIME, ENEMIES SLAIN, SIDE GOALS COMPLETED, GRADE:, REWARDS:, "%1,4d (rewarded)", "Enemies slain by units under your command:", "Surviving units:", "Deceasing units:"); 44-74 strategic-command help topics.

### 3.5 Victory / results (`vict` ctor `0x6E68F0`, `victory` `0x6E89A0`, draw `0x6E6DC0`, button `0x6E80B0`)  (**C** geometry)
Centred 800x600 panel, origin (112,84) (= `(W-800)/2, (H-600)/2`). (Corrected by i37 section 1: only the `VICT 1` De-brief button at row 520 is ever shown; the other three need `+0xD29 == 8`, which is never written.) Four 200x24 hit rects at `x = 412..612`, `y = 604, 614, 654, 694` (+520/530/570/610 from the origin; rows 520..544 and 530..554 overlap = two alternative button sets) bound to `VICT 1..5`: "Mission De-brief", "Restart Mission", "Load Game", "Next Mission", "CONTINUE". Buttons are drawn with `MBUT_OT/OV/DW` + `MBUT_CON` outline at -4 px and `MBUT_MOT` side ornaments; `GGLOW`, `G50`, `G100` glow sprites; result text wrap box (172,450)-(852,586) (origin + (60,366)-(740,502)) holding `VICTS 1..8` (the per-scenario success sentences). Full-screen victory screen (`victory`): buttons `ENEXT_OT` / `1NEXT_OT` / `2QUIT_OT` at (888,720), `2ES_OT` at (28,680), `2JOA_OT` at (316,696), all with no pressed sprite (`0`). Scenario end (`scenario_end`, `0x755840`): `scr` (0,194), `bg` (0,0), `title` (416,72), `name` (276,352)/(152,352), `s5-part1..4` (320,428), progress `frame` (410,712) / `bg` (408,710) with the loading `bar` sprite at x = `405 + 2*progress` (y 708), loading text at (450,744).

### 3.6 Workshop (`0x6E8F40`, shares the barracks list layout)  (**C** geometry, **S** names)
Page background `bg` (0,0). List column: row `i` (0..4) button `ia_ov` at (472, 104 + 100*i) (slides in from 548, 300 px/s; arrows `aw_r_ot`/`aw_l_ot` at (492, y+20) and (492, y+52)); list hit (36,-100)-(548,0) slides to (36, 104+100*i); detail pane hit (1024,91)-(1384,671) slides to **x = 635** (3500 px/s); title hit (312,7)-(708,35); bottom hit rects (38,702)-(194,746) = HELP (`WORKSHOP 18`; corrected by i38 2.9, there is no BACK widget), (651,702)-(807,746) and (814,702)-(970,746) = `WORKSHOP 1` BUILD / `2` CANCEL (156x44). Row text at (rowX+96, rowY+16), `ICON_1/ICON_2` frame + siege-weapon sprite; attack/defense/mobility bars `att_r/att_y/att_b`. Detail pane (origin P = (635,91)): `FRAME` at P, `titlebar` (P+19,15) with title text (P+23,17) `WORKSHOP 16`; `goldbar` (P+19,115), `titlebar` (P+19,127) text (P+23,129) "Attack:/Defense:/Mobility:/Siege Type:" (`WORKSHOP 8-11`); `goldbar` (P+19,386), `titlebar` (P+19,398) text (P+23,400) "COST" (`14`); `goldbar` (P+19,466), `titlebar` (P+19,478) text (P+23,480) "RESOURCE" (`15`); resource sprites `gold`/`iron`/`wood` (+ `B_OT/B_OV/B_DW` build button, `I_*` info) at P+(256,388) and P+(256,468); required-unit text uses `RTS 1` ("%1d light infantry units are required to operate the %2s"); table headers GOLD/IRON/WOOD/MELEE/RANGE = `WORKSHOP 3..7`, "TOTAL SIEGE WEAPONS" `13`, "LOCATION" `12`, success "Siege weapon built." `17`, HELP `18`, "SIEGE PRODUCTION HELP" `19`. Resource row sprites (`0x6ED650`): `B_*` button states with `CHECK`/`CROSS` marker at +(5,8) and label at +(40,10) (+ the fixed column offsets +96/+200/+304/+408 at y+48 of `0x6EE210`).

### 3.7 Load / save menu (`save_menu` ctor `0x74CB10`, page 3 = save, 4 = load; texts `SAVEMENU`)  (**C** geometry)
Frame `FRAME` slides from (128,-648) to y = 152 (3500 px/s); `LONGBAR` (-1024,180)->(0,180) and (1024,712)->(0,712); description entry `IN_FRAME` (228,712), `IN_BG` (286,722), text input rect (116,70)-(580,106). Slot list: 10 `SLOT_OT/OV/DW` rows at x = 116, y = 300 + 40*i (page "PAGE %1d OF %2d"); arrow hit rects (237,712)/(437,712)/(612,712)/(637,712)/(262,712) of width 150, height 30 = [BACK, SAVE/LOAD, DELETE, ...]. Info pane x = 612..912: `INFO` at (612,360), `PIC` thumbnail at (580,-168 -> 232), labels at y = local+560/574 (SAVED DATE), 600/614 (SAVED TIME), 640 (MISSION), description wrap (612,657)-(912,713); the confirm hit (612,480)-(912,508). Buttons are `MBUT_*` (large) or `SBUT_*` (small) with the `*_CON` outline at -4 px. Texts per h5 4.1.

Fonts: none of the above are resolvable statically (font handle `DAT_00A51608` + `0x42A260` colours); take sizes from the sprite heights and use the HUD font. **U**.

---------------------------------------------------------------------------------------------------

## 4. Corrections to earlier docs
- **h5 section 3 / g8 / S11 / doc 10 Q3.21, Q3.5:** loader = `0x71BF10`; `v` is Z not a radius; markers default **enabled**; fourth int `w` and two flag bytes exist; `*w.map` has no flag bytes; minimap view is a hero-centred window, not the whole map; icons are also `MODEL\<icon>.SMO` on the big map.
- **h4 2.3:** `0x4404C0` is the RTS exit routine (not "rts_aim aim mode"); exit clears the hero's and its squad's orders and may switch the controlled hero; `this+0xED` initial value 700.0.
- **h4 2.2.5:** edge scroll angle has no `*3.0`; formula in 2.3 above; **h4 3.5:** `cols = ceil(sqrt(n))`, not truncation.
- Q4.13 can be closed for the mission-time interfaces (F1 card, inventory, message log, mission brief/debrief geometry, victory, workshop, load); still raw: attack-combo right panel (`0x6EF9E0`), upgrade, kill, letter, intro/ending/credits, help box, military balance, strategic command.
