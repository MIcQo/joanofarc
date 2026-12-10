# i10 - Message sources, level-up, ammo/quick-use, armour, portrait, panel fill, letterbox/wipe, minimap tile rotation

Method: text dump (`scripts/dq.py` via the skill, `f/x/callers/c/s/g`), plus read-only disassembly of `joan.exe` with Homebrew `llvm-objdump -d --x86-asm-syntax=intel` for the x87 values the decompile hides (letterbox, minimap tiles, level-up banner). Strings read from `Resource/t_interf.txr` (read-only). Addresses are VA (base 0x400000). Confidence tags: [C] code read + constants resolved, [S] strongly supported, [H] inferred, [U] unknown.

## Surprises (read first)
1. **The message log is NOT an event log.** It stores only (a) dialog lines shown by `add_dialog` and (b) "attention call" pop-up messages. There are no combat, kill, hit, pickup or level-up lines in it. Pickups/gold/"entering X"/"Loading map..." go to a different, non-persistent ticker (the SMS / `i_sms.cpp` queue).
2. `0x494810("LEVELUP"/"EXPUP"/"PICKUP"/"ARROW", x, y, z)` (called from level-up, XP add, pickup, arrow fire) is a **3-D sound play by name**, not a message. i9's "the LEVELUP message is posted" is wrong; it is the LEVELUP sound.
3. HUD box A is the **ammo count of the equipped ranged weapon** (arrows/bolts), not a "quick-use potion count". The potion quick-use keys are **F3 (HP) / F4 (EP)**, they have no HUD counter.
4. The HUD never shows the armour level. HUD portrait = `<unit-type CFileName>` + `"1"` (not armour dependent). Armour (unit+0x15D/0x15F) matters for damage and the *dialog* portrait only.
5. The dialog has **no panel of its own**: it only draws while the cut-scene/letterbox object (`0xA5D380`) is in state 2 with alpha 255 (`DAT_A5D38F==2 && DAT_A5D38B==255.0`), so its backdrop is the **bottom black letterbox bar** (88 px at W=1024; portrait (28,689) and text at H-75 lie inside it). Go's dark translucent rectangle has no original counterpart [C].
6. **Level-up fully refills HP and EP** (`0x4FE510(maxHP)`/`0x4FE5D0(maxEP)` set current = clamp(value, 0, max)); earlier note "no refill" was wrong. Letterbox bars: height = `ftol((W*55/640) * alpha/255)` (88 px max at W=1024, black, layer 10), alpha fades at 128/s; i9's "bar height unknown" is closed.

---------------------------------------------------------------------------------------------------
## Q1. Message sources (log, attention messages, SMS ticker)

**ANSWER [C structure / S coverage].** Three separate systems:

### 1a. Message log ("msglog.cpp", book UI opened with M, key row "Message Log" scancode 0x32)
- Store object (save section 20: writer `0x486110`, element `0x486420`, reader `0x486280/0x4864B0`). Fields: `+0x2E` total count, `+0x32` last-added id, `+0x36` last cleared mission, `+0x3A+4m` head id per mission group (9 groups), `+0x5E+4m` entry count per group. Items live in a generic list (count via `0x417AD0` = `[this+0xC]`).
- **Record (0x1F bytes, new at `0x4B2D30`/init `0x4B2940`)**: `+0 i16 mission`, `+2 u8 kind` (0 = dialog line, 1 = attention message), `+3 own id`, `+7 prev id`, `+0xB next id`, `+0xF u32 (param_5, a lookup of the portrait/name via 0x4AEF10 for kind 1)`, `+0x13 i16 textLen`, `+0x15 i16 portraitLen`, `+0x17 char* text` (malloc copy), `+0x1B char* portrait sprite name (0 if empty)`.
- **Append `0x4B2D30(mission, kind, text, x, portrait)`**: first scans the whole list; if a record with the same `mission` AND `stricmp(text)==0` already exists it returns 0 (**duplicate suppressed**, no new line). Otherwise allocates, links at the tail of the global chain, `+0x2E++`, if the group count was 0 sets the group head, `group count++`. **No capacity limit and no eviction** (only `0x4B3160(mission)` clears a group, `0x4B31F0(mission)` deletes the group's records; it is called from the in-game menu `0x6F3C90` when page byte `+0x25==3` and `DAT_00A58FA7 != 0`, i.e. when the player leaves a mission via the menu).
- `mission` argument is always `(short)DAT_00A58FA7` (current scenario number).
- **Producers** (all of them; callers of `0x4B2D30`):
  1. `0x63CDC0` (dialog manager add entry, reached from script built-ins `add_dialog`/`add_choice_dialog` via `0x65FD70` at 0x6600C4/0x6601E2/0x66058D): `append(mission, 0, dialogText, ..., speakerSprite)`, `speakerSprite` = the 9-char name chosen by `0x639B40` (the same sprite shown beside the dialog box).
  2. `0x4AD710` (script-less attention message, see 1b) and `0x4AD9A0` (script built-in `attention_call_message` wrapper `0x65CF40`): `append(mission, 1, popupText, nameLookup, popupName)`, popup name `"M0000"` is replaced by `"M0009"`.
- **Display** (`0x6E1130` -> `0x6E22E0(page)` twice, left page `this+0x47`, right page +1): see i2 3.3 for geometry. Re-verified details: page background `page_l` (104,152) / `page_r` (512,152), page counter text `MSGLOG 1` ("Page %1d/%2d") at (164,652)/(857,652) with colour `0x42A260(0,0,0,0xBB)` (black alpha 187), heading `MSGLOG 2` "Mission %1d" (124,160) / right-aligned x=900, entries: frame `ICON_1`, portrait sprite (`+0x1B`; names beginning `M000` drawn at +10,+10 instead of 0,0), `ICON_2` on top, text rect `(x+0x50, y)-(x+0x15E, y+100)` with `0x626320` flags (2,1,1,1,2,0,1.0,1.0,1,-1), `x = 124/532`, `y = 0xCA + 0x70*i = 202 + 112*i`, max 4 entries per page, entries of one mission are chained by `+0xB`. Total pages = sum over groups of `ceil(count/4)` (`0x6E2910`: `(n - n%4)/4.0` rounded up with `n%4!=0`, `_DAT_009CF79C = 4.0`). Both pages pause the game; opening only from keyboard M (no on-screen button).
- **No text ids**: entries hold the already-resolved string (script text / popup text); only the chrome uses `t_interf.txr` `MSGLOG|1|Page %1d/%2d`, `MSGLOG|2|Mission %1d`.
- No scroll: paging by two (arrows at x=120/868,y=652), `page -= 2` / `+= 2`; prev shown if `this+0x47 > 0`, next if `this+0x47 < this+0x4B - 10` (i2).

### 1b. Attention-call messages (stacked pop-ups, close key "Close Attention Message" = 0x1D Ctrl)
- `0x4AD710(text, speaker, voice)` and the scripted `0x4AD9A0` build a 0x5B-byte popup, reject it if an active popup already has the same text (`stricmp(+0x21)`), set its Y = `H - 0x112 - n*0x28` where n = number of already visible type 0/1 popups above that line (shifted by one if the "max" count `0x4AEDE0` equals n), append the log record (1a) and show it.
- Non-script producers of `0x4AD710` [C]: level-up of a **non-controlled** hero (`0x522C40`, see Q2), `0x49DA30` (picking up an `S7_food*` item when the produce flag `DAT_00A591C6==0`: `t_interf MESSAGE 3` "The produce is intended for the villagers - you cannot pick these items up."), `0x4E8500` (`MESSAGE 2` "You must first acquire some gold from enemy locations first!" when `DAT_00A596C4 < price` and `DAT_00A591B5==0`), `0x6DE590` (socketing the cross into the Saint-Catherine-de-Fierbois sword: `MESSAGE 4` "You have socketed %1s to the St-Catherine-de-Fierbois sword.", wrapper `0x4DD5E0`, call `0x6DE942`). `MESSAGE 1` "You do not have enough gold to bribe the enemy!" has no direct xref (wrapper `0x4DD550` unreferenced; its use is indirect) [H].

### 1c. SMS ticker (`i_sms.cpp`, NOT logged)
Text table section is `0x9D6300` = `SMS` (15 rows, wrappers `0x4DD620..0x4DD980`): 1 "You are now entering %1s." 2 "...leaving %1s." 3 "You have picked up %1s." 4 "You have been given %1s!" 5 "the town of %1s" 6 "Camp %1s" 7 "the church of %1s" 8 "the forest of %1s" 9 "the castle of %1s" 10 "the City of %1s" 11 "You have collected %1d barrel of gold" 12 "...%1d barrels of gold" 13 "Loading map..." 14 "Map loaded." 15 "The %1s has been destroyed."
- Producers: pickup `0x49DA30` (gold/items: SMS 3 with `0x5A6660(name,count)`, SMS 11/12 for the barrel-of-gold quest counter `DAT_00A591B6`, only when the hero is the controlled one `*unit == DAT_00A5B9E8`), script give-item `0x65C5F0/0x65C770` (SMS 4), area name enter/leave `0x4E4BB0` (SMS 5-10 name templates), map load `0x44C800` (SMS 13/14).
- Queue `0x6E5700(text, kind, flag)`: node {char* text,kind,flag,prev,next} (0x14 bytes), list head `+0x184`, tail `+0x188`, count `+0x18C`. If `flag==1` all queued nodes with `flag==1` are first dropped. `kind` 1 or 2 = interrupt: dismiss the current head (`0x6E5D00`) and insert the new node at the head; other kinds append at the tail. `0x6E5E60(ms)` shows it for 3000 ms by default (`+0x178=3000`). State machine per frame (`0x6E5280`, `+0x176` 0..5): 0 slide in from off-screen via `0x61F1B0/0x61E020` offsets (0x4528C000 = 2700.0, -1000.0), 1->2->3 hold while `+0x178 < +0x17C` (accumulating `DAT_00A500B6` real ms), 4/5 slide out, then pop. Not drawn while `DAT_00A5D384`, `DAT_00A4FCA8`, `DAT_00A48950`, `DAT_00A48564` are set (cut-scene/modal flags). Exact y/colour of the ticker are in the interface draw (`0x6E5140` input hit test only) [U].
- GMSG rows ("Press %%1s to talk to %1s." etc.) are world prompts, not log lines.

**CONFIDENCE:** C for record layout, dedup, producers of the log, SMS table; S for "no other producer" (xref closure of `0x4B2D30` is 5 call sites: `0x4AD710` x2, `0x4AD9A0` x2, `0x63CDC0`); U for SMS visuals.

**Go spec.**
```go
type MsgRec struct{ Mission int16; Kind uint8 /*0 dialog,1 attention*/; Text, Portrait string }
func (l *MsgLog) Add(mission int, kind uint8, text, portrait string) bool {
    for _, r := range l.recs { if int(r.Mission)==mission && strings.EqualFold(r.Text, text) { return false } }
    l.recs = append(l.recs, MsgRec{...}); return true     // unbounded, no eviction
}
func (l *MsgLog) ClearMission(m int)  // 0x4B31F0, only from the in-game menu "leave mission"
// pages: group by mission (9 groups), 4 per page, page count = sum(ceil(n/4)); two-page spread.
```
Hook points: every `add_dialog` entry (speaker sprite name), every `attention_call_message(_2)`, level-up notice of a non-controlled hero, the three MESSAGE refusals above. Do not log combat/pickup/XP. Go currently has `ui/msglog.go` drawing from a caller-supplied list: fine, just feed it from these hooks; add the dedup. Pickups/"entering/leaving"/"Loading map" belong to a separate ticker with the 15 `SMS` strings.

---------------------------------------------------------------------------------------------------
## Q2. Level-up

**ANSWER [C].** Confirms and extends i9 Q3. Rules:
- XP add `0x5229A0(unit, amount, propagate, kind)`: skipped when game type 2 (`0x4CD510()==2`) or unit-type `+2 == 8`. `unit+0x126 += amount` (the +0x126 i32 is `*(int*)(u+0x93 shorts)`), for the controlled hero (`*unit == DAT_00A5B9E8`) also floating +XP (`0x6FE520`), and if `DAT_00A5B9F8 != 4` (not RTS mode) command points `DAT_00A5B9F0 += amount`, clamped to `DAT_00A3CC64` (= GAMEPLAY.RES `MAX_COM`, 2000). Then `0x522C40(kind)`; then sound `"EXPUP"`. With `propagate != 0` and a team list the amount is also forwarded to team members through the recursive call with `ftol(amount * ratio)` (two `__ftol` arguments hidden) [S].
- **Command points have no level-up gain**; they only rise with XP gained (+amount, same number) and are capped at 2000. They are consumed elsewhere (profile load/store), no display (i9).
- **Level-up `0x522C40`**: `rec(L)=0x4A4E60(L)` (7-byte record `{i8 lvl, i32 exp, i8 att, i8 ski}`), `L = unit+0x124 (i16)`. If `rec(L)==0` or `rec(L+1)==0` return 0 (level 30 never advances). If `xp (unit+0x126) < rec(L).exp` return 0. Loop (do-while):
  1. `0x523240(L)`: unlock learned skills whose requirement level == L (iterates the skill table of the unit type, calls `0x5313D0(skillIdx)` for entries with `rec.level == L`) - **level-up grants skills from the combo table**.
  2. `unit+0x124++`.
  3. If it is the controlled hero: `0x703680()` = start the HUD banner (`hud+0xC1=1, +0xC2=1, +0xC4=now(DAT_00A500BA), +0xC3 = level byte`).
  4. `unit+0x130 = 1` (level-up pending flag), `unit+0x131 = now`.
  5. `unit+0x12C += (i8)rec(L).att` (attribute points), `unit+0x12A += (i8)rec(L).ski` (combo points) - old level's row.
  6. `L'=new level; rec = 0x4A4E60(L')`; continue while `rec!=0 && xp >= rec.exp`.
  After the loop: `unit+0x3BC (0x1DE shorts) = now`; for a **non-controlled** unit whose `+0x1B0 (0xD8 shorts)` is set and `0x509400()` equal for both and control mode `unit+0x104 == 4`: text `CHARMOVE|2` (male, unit-type +0x117 != 'F') / `CHARMOVE|3` (female) = "%1s has advanced to level %2d. You may now increase his/her character attributes from the character detail window." formatted with the unit name (`unit+0x3D`) and new level, shown via `0x4AD710` (attention popup -> also logged as kind 1).
  Recompute: `maxHP = 0x523320()` stored to `unit+0x139` and `0x4FE510`; `maxEP = 0x523700()` -> `0x4FE5D0`. `0x523320 = unit+0x13D (base maxHP) + 0x497E10(1, unit-type)` (equipment bonus), `0x523700 = unit+0x149 + 0x497E10(2, ...)`. **No automatic attribute gain, but current HP and EP are set to the new maxima**: `0x4FE510(v)` does `hp(+0x135) = clamp(v, 0, 0x523320())` (and if that is 0 with `+0x120` revives left, uses one and sets full), `0x4FE5D0(v)` does `ep(+0x145) = clamp(v, 0, 0x523700())`; level-up passes `v = max` for both. Attributes only change via the spend rules in i9 Q3.
  Effects: if `unit+0x2F5` (model) exists and not suppressed (`param_1==0`): particle `flash.txt` (`0x4C2060("flash.txt",1)`, duration 5000 ms) at the unit; for the controlled hero the sound `"LEVELUP"` (`0x494810`); team buff refresh when `0x44A660()` (RTS team) loops team members `0x523190(L)`.
- **HUD banner `0x6FFED0`** (layer 9, only when `DAT_00A5B9F8 != 4` and controlled unit alive): state `hud+0xC2` runs 1..: state 1 = sprite `LEVELUP0`, alpha `a = ftol(min(now-stamp,500)/500.0*255)`, scale `a/255.0` (the sprite is drawn scaled from its own size), centred at x via `0x400 - w/2 - sw/2`, y = `H-400 + h/2 - sh/2` (`0x400`,`0x190` immediates, as read: the horizontal anchor is a hard-coded `1024 - w/2`, scaled about that centre, so at full scale the right edge sits at x=1024; it is NOT screen-centred), advances when a==255; then `LEVELUP1`, `LEVELUP2`, `LEVELUP3` (full alpha) one state each, then `LEVEL1`,`LEVEL2`,`LEVEL3` (number sprites, built from `hud+0xC3` = the level at start) with `LEVELUP3` repeated; frame advance logic per state is in the function (not fully decoded: per-state durations [U]). Sound at start: `"LEVELUP"`.

**CONFIDENCE:** C for rule/formulas/messages; S for banner geometry, U for banner per-state timing.

**Go spec.** Keep i9's `LevelUp` loop; add: (1) step 1 skill unlock by `rec.level == oldLevel`; (2) after recompute set `HP = newMaxHP`, `EP = newMaxEP` (full heal); (3) recompute maxHP/maxEP as `base(+0x13D/+0x149) + equipment bonus`; (4) controlled hero: sound LEVELUP + banner `LEVELUP0..3`/`LEVEL<n>`; non-controlled hero in control mode 4: CHARMOVE 2/3 attention popup (`%1s`=name, `%2d`=level) + log entry; (5) XP add also emits the EXPUP sound, command points += amount capped at MAX_COM (not in RTS mode 4). Do not post any text "level up" line to a combat log.

---------------------------------------------------------------------------------------------------
## Q3. Quick-use slot / HUD box A

**ANSWER [S/C].**
- HUD box A (BOX `(0x68,H-0x18)-(0x7B,H-0xD)`, layer 9, `0x626130`) prints `0x4E1360(count)` where `count = *(i16*)(equip.item + 2)`, `equip = *(unit+0x1C1)`, `equip.item = *(equip+0x0E)` (`0x497580`), or the string `"0"` (`DAT_009CFCF8`) when `equip.item == 0`. `0x497490(n)` decrements `item.count` (frees the stack when it hits 0) and its only callers are the two ranged-fire cases in `0x5133E0` (`if shooter == DAT_00A5B9E8: 0x497490(1)`); the crosshair `0x42A8A0` turns blue-ish `(0xAA,0,0,0xFF)` when `equip.item == 0` or `count == 0`; the inventory (`0x6D8AC0`) copies/frees this slot (`+0xE` item stack `{i16 type,i16 count,...}`). So **box A = remaining ammo of the equipped ranged weapon (the "Range Weapon" slot), only the controlled hero's shots consume it**.
- Potion quick-use is a separate thing: input action ids (DEFAULTK row+1) `0x13` = "Use HP recovery item", `0x14` = "Use EP recovery item" (STD.SET DEFAULTK rows: HP `K_KEY 0x3D (F3)`, EP `0x3E (F4)`; joystick column 5/6). Handlers `0x43B490` (HP, type 0x15 Red) and `0x43B990` (EP, type 0x17 Blue); gate for EP also `!(DAT_00A51800 & 0x30)`. Selection: scan the personal inventory list (`0x417AD0` count down to 1); candidate = items whose item-type (`0x425CE0(type)+2`) equals 0x15 (HP) / 0x17 (EP); score = `abs(itemRec+0x4E (Damage/amount) - missing)` where `missing = maxHP - unit+0x135` for HP (`0x523320() - hp`) and `maxEP - unit+0x145` for EP (`0x523700() - ep`), best = smallest score (ties go to the lower list index since it scans downward with `<=`); use `0x50B4F0`/`0x50BA00` heal, `count--`, remove stack at 0, play particle `spiritual.txt` (EP). No HUD counter exists for potions.

**CONFIDENCE:** C that `0x497580` = `equip+0xE` and the decrement site; S for naming it "ranged ammo" (every consumer is ranged-fire / aiming / inventory range-weapon slot); C for keys/ids.

**Go spec.** `PlayerStats.Items` = ammo count: `hero.RangedAmmo` (decrement by 1 per arrow fired by the controlled hero; show "0" when none). Potion keys F3/F4 -> action ids 0x13/0x14 (bind the DEFAULTK names "Use HP recovery item"/"Use EP recovery item"), selection rule above. Go currently leaves `Items` at 0 forever.

---------------------------------------------------------------------------------------------------
## Q4. Armour level display

**ANSWER [C].** No HUD or F1 field displays the armour level. `unit+0x15D (i16)` = armour **level** and `unit+0x15F (i16)` = **item id of the equipped armour**; both are initialised from the unit-type record (`0x4F8550`: `+0x16D`/`+0x16F`, from unit.res `EArmorId`/`EArmorCode`) and changed only by the inventory equip code `0x6D8AC0` (item class `*item == 0x10` armour; allowed when `item+0x255 == 0 || item+0x255 == unit.type`; **only when `item.level (+0x56) > unit+0x15D`**: `+0x15D = item.level; +0x15F = item.id`; model switch `0x511060(item+0x4E...)`). Readers of `+0x15D`: damage `0x509950/0x509E90` (armour 3 vs kinds 0x40/0x2000 uses AMREXDEF per i4), `0x49D5F0` (damage reduction `armour * DAT_00A3CC00`), `0x501190`. Readers of `+0x15F`: the dialog portrait rule `0x639B40` (compares the item's code string `item.+0x10` with `ALENCON_ARMOR_LV1/2/3` etc.).
Subtle: `0x639B40` only writes the portrait name when one of LV1/LV2/LV3 matches (ALENCON: default `ALENCON1` only when the hero lookup fails or LV1 matches; otherwise the previous buffer content is kept [S]).

**Go spec.** Replace `PortraitFor(unit, 1)` constant (`internal/engine/hud.go:246`) by the unit's equipped armour item code -> `ALENCON/LAHIRE/JEAN(METZ)` `_ARMOR_LV1..3` -> suffix 1..3. Keep `hero.Armour` for damage only; show nothing in the HUD.

---------------------------------------------------------------------------------------------------
## Q5. HUD portrait name and dialog panel fill

**ANSWER.**
- **HUD portrait [C]** (`0x6F9B60`, after `PANEL` at (0,H-0x6C)): `name = *(char*)(unitType + 0x100)` (8-char field read by the unit.res loader `0x525080` as `strncpy(+0x100, 8)` right before `Name` (+0xB4) = the `CFileName` key, e.g. Joan `JOAN`, i.e. unit.res line `CFileName : JOAN`) followed by the constant `"1"` (`DAT_009D8DE4`); the three branches on `hud+0x30` (0, 3, other) all append the same `"1"`. Drawn at **(0xF, H-0x6C)** layer 9 from atlas MAINGAME (sprite lookup is case-insensitive). So Joan = `JOAN1` (== Go's `Joan1`, only the source of the name changes); no armour or mode dependence. Go's `"Joan1"` literal [H] is right for Joan; derive it from `CFileName` for other controlled heroes.
- **Dialog portrait** (unchanged from i9): `0x639B40` rule table, drawn at (28,689) layer 5 with `ICON_1`, `ICON_2` frames; the entry's name is also what the message log stores.
- **Dialog panel fill [C]**: `0x63B830` (per entry draw), `0x63C8A0` (manager draw, called from `0x4D48F0` with flags 7 when game state byte `+0x3A == '\t'`), `0x63DA60` (layout), `0x63B5E0` contain **no fill/quad call**: only `ICON_1`, `ICON_2`, the speaker sprite, the text (`0x626320`, layer 5) and the "dot" next marker. The gate globals `DAT_00A5D38F == 2` and `DAT_00A5D38B == 255.0f` are `+0xF` (state) and `+0xB` (alpha) of the **cut-scene/letterbox object at `0xA5D380`** (`DAT_00A5D384` = its `+4` active byte; `0x471010` resets them then calls `0x6CA0D0/0x6CA090`). So the dialog is only drawn while the cinematic bars are fully on (state 2, alpha 255), and its backdrop is the **bottom black bar** (`h = 88` at W=1024, y from H-88): panel y=H-105, text y=H-75, portrait (28,689) all fall inside/over it. The same object's `+4` also suppresses the SMS ticker (`DAT_00A5D384`). Text colour: white `0x42A260(255,255,255,255)` for ordinary lines, `(255,0,0,255)` red for choice lines (`entry+0x335==0` branch).
- **Portrait armour owner (conflict with i9/portrait.go comment)**: `0x639B40` reads `+0x15F` from the unit returned by `0x5270B0("ALENCON")` -> `0x51FD50` (the **named hero's own unit**, e.g. Alencon's armour for ALENCON1/2/3), not "the main character's" armour; the key is the *speaker* unit-type name.

**CONFIDENCE:** C for the portrait string build, the absence of fill calls and the letterbox gate; S that nothing else fills the panel (callers of the panel getters `0x63E340/0x63E380` are only layout/marker code).

**Go spec.** `HUD.Portrait = strings.ToUpper(cfileName)+"1"` (any case works), position (15, H-108). Dialog: draw only while the cut-scene letterbox is in state 2 with alpha 255 (`cutscene.state==2 && alpha==255`); remove `dialogBack` (18,23,30,235); the backdrop is the bottom bar `Rect(0,H-h,W,h)`, `h = W*55/640*255/255 = 88` at W=1024; then `ICON_1`, `ICON_2`, speaker sprite, text.

---------------------------------------------------------------------------------------------------
## Q6. Wipe flip and letterbox bars

**ANSWER [C].** Object at **`0xA5D380`** (`mov ecx,0xA5D380` before `0x6CA230` in `0x4D48F0`; `0xA46128` seen inside `0x6CA230` is the 2-D draw manager `this`) (`0x6CA230` draw each frame from `0x4D48F0` before the message log, `0x6CA660` update, reset `0x6CA170`). Fields: `+4` active, `+5/+6` wipe-in/out flags, `+7` fade rate f32 (+128/-128), `+0xB` alpha f32 0..255, `+0xF` state, `+0x13` camera-track flag, `+0x34` wipe x (i16), `+0x36` stamp, `+0x3A` texture (`cut_scene_texture`, 512x1024 DXT5), `+0x3E` flip, `+0x3F` closing.
- **Letterbox bars [C, disasm 6CA457..6CA4FE]** drawn in every state except state 6, whenever `+4 != 0` (colour alpha = `ftol(alpha)` in the default states; in states 7 and 8 the decompile sets `local_10 = 0xFF000000` before the bars, so **bar colour alpha is forced to 255 there**, only the height still follows `+0xB`):
  `a = (u8) ftol(alpha)` (colour `0xAA000000`-style: black RGB 0, alpha byte `a`), `base = (W*0x37)/0x280` (signed int division, i.e. `W*55/640`), `h = ftol( float(base) * alpha / 255.0 )` (`_DAT_009CFB68 = 255.0`); if `h > 1`: fill rects `(0,0)-(W-1,h-1)` and `(0,H-h)-(W-1,H-1)` at layer 10 with that colour (mode 3, no texture). At W=1024: base 88 px, so bars grow linearly 0..88 px while alpha goes 0..255 (128 alpha/s = ~2 s), hold 88 px in state 2, fade out in the end phase. During the wipe states 7/8 alpha is 255 so bars are the full 88 px.
- **Alpha ramp** (`0x6CA660` default states 1..5): `alpha += dt*(+7)/1000` with `dt=DAT_00A500BE` (frame ms; 30.0 substituted if dt >= 1000), `+7 = +128.0` entering, `-128.0` leaving; clamp 0..255; at 255 with `0x428AA0()==0` (no camera track playing) -> state 2; at 0 with `0x428AA0()==0` -> inactive.
- **Wipe (states 6,7,8), when**: `start_cut_scene(_2)` with the wipe flag -> state 6 (closing wipe), `+0x34 = W`, `+0x3F = 1`; `end_cut_scene(_2)` with wipe flag -> state 8 (opening wipe), `+0x34 = -texW`, `+0x3F = 0`, `+0x3E = 1`. Geometry (`0x6CA230`): state 6 and 8 blit the texture (src (0,0)-(texW-1,texH-1), dest top-left `(+0x34, 0)`, dest bottom `H-1`, layer 10, flip arg `-(flag != 0) & 2`); state 6 additionally fills black `(+0x34+texW, 0)-(W-1,H-1)` while `+0x34+texW < W`; state 8 fills black `(0,0)-(+0x34-1,H-1)` while `+0x34 > 0` (i.e. black on the side the sweep has already passed); state 7 = full black fill `(0,0)-(W-1,H-1)` alpha 255 layer 10. Step per frame `+0x34 += (texW + W) * DAT_00A500BE / 1500` (uint32 product, `/0x5DC`), sign by `+0x3F`.
- **Flip**: `+0x3E` is set to 0 at wipe start (state 6) and to 1 by `end_cut_scene` (state 8); every time state 7 expires (`now - +0x36 > 0x2ED = 749` ms) it is toggled (`+0x3E = 1 - (+0x3E != 0)`), so the texture is mirrored horizontally for the sweep out of black compared with the sweep into black (the mirrored image makes the soft edge face the sweep direction). Flag 2 in the sprite call = horizontal flip.
- Camera-track state (`+0x13`): `+0xF == 1` while `cut_scene_play` track runs (`0x428850("cut_scene_play")`), 2 = bars fully on.

**Go spec.** In `ui/wipe.go` replace letterbox height with `h := int(float32(w*55/640) * alpha/255)` (integer division first, then truncate), draw two black rects with alpha `uint8(alpha)` at layer 10 whenever the cut-scene object is active and state != 6; wipe step `(512+W)*dtMs/1500` (uint32), flip toggling per above. Alpha rate 128/s, `dt=30` when `dtMs >= 1000`.

**CONFIDENCE:** C for bars and ramp (instruction-level); S for the visual meaning of the flip.

---------------------------------------------------------------------------------------------------
## Q7. Minimap tile rotation (map image, not markers)

**ANSWER [C structure, S for the 633500 rotation semantics].** `0x7141A0` (called from `0x70E500` after `0x714040`) draws the map tiles into render target 1 (`0x60A740(1)`), later blitted at (W-211,10) 199x199 (clip). Marker/frustum/line transforms (`0x70FA70`, `0x716BE0`, `0x70FBE0`) use the rotation formulas already in i9 (r=0..3, constants 10.0/200.0/210.0/199.5).
Tile algorithm (all values integer pixels, `r = (short)obj+0x2B & 3` with signed-mod fix-up):
1. `HX,HY = round(0x4FEDB0 hero pos)` (`0x590740`, half away from zero).
2. `tile = 0x71B520(zoom, HX, HY)` -> 0x20-byte tile record `{+9 zoom i16, +0xB row i16, +0xD col i16, +0xF x0 i32, +0x13 yTop i32, +0x17 x1 i32, +0x1B yBottom i32, +0x1F border flag}`; match = `x0 <= HX <= x1 && HY <= yTop && yBottom <= HY`; fallback = border tile `z<L>b`. Sprite name resolved by `0x620B40`, `tw=sprite+0x34`, `th=sprite+0x36`.
3. `cx = (i16)ftol(tw * (HX - x0) / (x1 - x0))` (x87: `fild tw; fild (HX... ) ; fidiv int(x1-x0)`), `cy = (i16)ftol(th * (yTop - HY) / (yTop - yBottom))` (`yTop > yBottom`).
4. `u4 = ftol(cx - 100.0)`, `u5 = ftol(cy - 100.0)`, `u6 = ftol(cx + 100.0 - 1.0)`, `u7 = ftol(cy + 100.0 - 1.0)` (`_DAT_009CF9C4 = 100.0`, `_DAT_009CF784 = 1.0`): the 199x199 window around the hero in tile pixels (1 px = 1 panel px at zoom as built by minires).
5. Source crop of the current tile: `sx0 = max(u4,0)`, `sy0 = max(u5,0)`, `sx1 = min(u6, tw-1)`, `sy1 = min(u7, th-1)` passed as the crop offsets (args 11..14 of `0x633500`); rotation `r` is passed as the rotation argument (`param_15`, steps of 90 deg added to the sprite's own rotation; width/height of the output rect are swapped for odd r). `L = W - 211`.
   Destination top-left of the cropped tile:
   - r=0: `(L - min(u4,0), 10 - min(u5,0))`
   - r=1: `(L - min(u5,0), u4 < 0 ? 10 : u4 + 10)`
   - r=2: `(u4 < 0 ? L : L + u4, u5 < 0 ? 10 : u5 + 10)`
   - r=3: `(u5 < 0 ? L : L + u5, u4 < 0 ? 10 - u4 : 10)`
   layer 10, colour white, mode 3.
6. Neighbour tiles: when the window leaves the tile, up to 8 more tiles are drawn the same way with their own crop and the per-case destination tables (blocks at `0x714501..0x71500` : left `col-1` when `u4<0` (`0x71B3B0(zoom,row,col-1)`), up `row-1` when `u5<0`, right `col+1` when `u6 > tw-1`, down `row+1` when `u7 > th-1`, and the four diagonals); a missing neighbour (`0x71B3B0` fails when row/col <= 0 or not found) falls back to the border tile `z<L>b` of the zoom (flag +0x1F). Neighbour crop offsets: left uses `src x [tw + u4, tw-1]`, up uses `src y [th + u5, th-1]` (`iVar14 = tw + u4`, `iVar12 = tw-1` in the decompile), i.e. the part of the neighbour that falls inside the window.
   The exact per-neighbour destination tables mirror step 5 with the neighbour offset added along the rotated axis (e.g. r=1 left neighbour: dest y = `u4 + 0xD2 (=210)`); decoded for the left neighbour; the other seven are the same pattern [S, not individually verified].
- Consistency check with the marker transform (r=1: sx=L+ly, sy=210-lx): a source column `p` of the current tile lands at `sy = 210 - (p - u4)`; the crop's top at `p=u4` -> `sy = 210`, bottom-most pixel row of the cropped tile ends at `210 - (tw-1-u4) = u4 + 11 - ...`, matching dest y `u4 + 10` (+1 px rounding) [C].

**Go spec.** Compute the window in tile pixels (step 3-4), emit up to 9 tile blits using the crop + destination tables above; rotate each tile by `r*90` deg inside the crop rect (swap w/h for odd r); easiest correct implementation: render the unrotated 199x199 window into an offscreen image (tiles placed at `(-u4, -u5)` offsets, neighbours at +/- tw/th) and rotate the whole 199x199 image by r*90 deg (r=1: `sx = L + ly`, `sy = 210 - lx`, i.e. the marker formulas; the decompiled tile destination tables differ from this by at most 1 px (`u4+10` vs `210-(tw-1-u4)`), keep the marker formula) - equivalent output, and keeps tiles and markers aligned. Clamp to clip (W-211..W-12, 10..209).

**CONFIDENCE:** C for steps 1-5; S for the neighbour tables.

---------------------------------------------------------------------------------------------------
## Conflicts with earlier reports
- i9 Q3 ("LEVELUP message is posted") -> it is the LEVELUP/EXPUP **sound** (`0x494810`).
- i9 Q1/Q5 and Go `Items` "quick-use item count" -> it is ranged **ammo** count.
- i9 "letterbox bar height U" -> resolved (Q6).
- i2 3.3 left it open what feeds the log -> Q1.

## Open
SMS ticker draw geometry/colour; level-up banner per-state durations and the 3 trailing `LEVEL1/2/3` states; who raises the dialog gate `DAT_00A5D38B`; any dialog backdrop drawn outside the dialog functions; per-neighbour minimap destination tables (7 of 8).
