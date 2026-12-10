# i14: kill/death handler 0x7C6240, corpse lifetime, AI small constants (G1, G2, G8 of m9-audit §5)

Method: text dump (`dq.py`) plus raw disassembly of the original exe with lldb (`disassemble -s/-e`, `memory read` on a private copy of joan.exe in the scratchpad). This resolved every hidden `__ftol`/x87 argument. No Ghidra project was available; nothing was run.
Notation: `V` = victim = `this` of 0x7C6240 (ECX), `K` = killer = `FUN_0041b3c0(param_1)`, `T(V)` = victim type record = `0x42D0A0(V+0x3B)`. Offsets are record offsets. Ghidra `local_N` = `ebp-(N-4)`; this is why `local_c` is the killer and `local_10` the type.

## 0. Corrections to earlier docs (read first)

1. 0x7C6240 is `Unit::OnDeath(this = victim, killerRecno)`. It is NOT where HP reaches 0 (damage code does that, then calls it, see callers) and it does not delete the record.
2. The audit's "kill counters at +0x35C..+0x364" are wrong. Real fields are `short` at K+0x1AE, +0x1B0, +0x1B2 (disasm 0x7C6D7F..0x7C6DC8).
3. `DAT_00A5BA62` is NOT a down-attack counter. It is the main character's HIT-COMBO counter (+1 per landed melee hit by mainChar, events 0x400 and 1 in 0x75D540; the HUD widget 0x702740 resets it to 0 after 2000 ms with no new hit).
4. `unit+0x1DE` / `DAT_A3CC24` / `0x4A95A0` are NOT corpse mechanics. `+0x1DE` is the level-up "upgrade glow" stamp (written by 0x522C40 = now); `DAT_A3CC24` = UPG_TIME (gameplay.res); 0x52C490 phase 1 clears it after UPG_TIME and runs 0x4A95A0 = skill-unlock scan (`unitlvl.cpp`). 0x4974F0 is just `equipment weapon slot getter` (0/1).
5. `0x4FE510(unit, hp)` is "set HP": `hp=clamp(hp,0,0x523320 maxHP)`; if the result is 0 and `unit+0x120 != 0` (extra "Life" count, unit.res `Life`): `+0x120--`, HP=maxHP, `+0x139=maxHP` (a revive). Dead = `0x42D0E0` = `HP(+0x135)<1 && +0x120==0`. So `+0x120=0; 0x4FE510(0)` means "kill for sure".
6. m9-audit says "morale delta MORALE_*": the delta uses `MOR_CH_T` only (see Q1.5). `MOR_CH_U` is used only by the script kill 0x64F320.

## G1. Kill handler

### Q1.1 Callers and arguments
**ANSWER [C].** `0x75D540` (damage-event dispatcher) calls `0x7C6240(attackerRecno = *(short*)(event+0xE))` at 0x75DD79, 0x75DF1E, 0x75E41C, 0x75E932, 0x75ED67 (after HP update, only when `0x42D0E0(V)` says dead; for the 0x400 down-attack event also when dead), `0x75E9FB` calls the sibling `0x64F320` (script-style kill). 0x455340/0x4557E0/0x4558F0/0x455A60/0x455B30 (misc) and 0x658AD0 (script builtins: kill_unit etc.) also call it, as do the cascades inside itself (0x7C67B2, 0x7C6AC8, 0x7C6CF0).
**Skip condition [C]** (0x7C627A..0x7C629C): if game type (`0xA58FA7`) == 2 and `V+0x10C==1` and `K+0x10C != 0` the whole handler returns immediately (no XP, no death). Otherwise runs the body below.
**CONFIDENCE** C.

### Q1.2 XP formula
**ANSWER [C]**, disasm 0x7C6E39..0x7C6F70:
```
m = 1.0
if K.byte(+0x1B4) != 0:  m = CRITEXP            // DAT_A3CBD4 = float 3.0 (gameplay [CRITEXP]); +0x1B4 = "last hit was a critical" flag on the KILLER
if V.level(+0x124,i16) < K.level:                // killer higher level than victim
    m *= 1.0 / (1 << ((K.level - V.level) & 0x1F))   // 1/2^d, 1.0f at _DAT_009CF784
if K.recno == mainChar(DAT_A5B9E8) and DAT_A5B9F8 != 4:   // not in RTS mode(4)
    n = (int16)DAT_A5BA62 / C_BONUSL(DAT_A3CCCC=50)       // signed int idiv, hit-combo steps
    n = min(n, M_BONUSL(DAT_A3CC3C=3))
    m *= (E_BONUSL(DAT_A3CCB4=100) * 0.01 * n + 1.0)       // 0.01f = _DAT_009D5344; so 1.0..4.0
base = T(V).int(+0x15D) * V.level(+0x124)     // +0x15D of the TYPE record = unit.res "Experience" (0 for horses/siege, 40..500 foot, 800..2300 generals)
x    = (float)base * m
xp   = (x <= 10.0f) ? 10 : ftol(x)             // 10.0 = _DAT_009CFC20; __ftol truncates; minimum award is 10 XP
0x5229A0(K, xp, propagate=1, levelupFlag=0)
```
The call is `5229A0(this=K, param_2=xp, param_3=1, param_4=0)`. Note the minimum 10 XP (a unit with Experience 0 still pays 10, scaled by nothing).
Constants: `CRITEXP 3.0`, `C_BONUSL 50`, `E_BONUSL 100`, `M_BONUSL 3` (all read from gameplay.res by 0x51C680, lines 121/399/403/407; Go already parses `CBonusL/EBonusL/MBonusL/CritExp`). `T(V)+0x15D` order proof: loader 0x525080 reads HP(+0x151), EP(+0x155), Life(+0x159), Experience(+0x15D), Gold(+0x161), ... EArmorID(+0x16D); consistent with unit.res key order (HP, EP, Life, Experience, Gold, UpgradeList, EArmorId) [S on the exact column, C on the field read].
**CONFIDENCE** C for the formula, S for "+0x15D = Experience" (column order inference; the distribution of shipped values matches an XP value).

### Q1.3 What 0x5229A0 does with it (team sharing, command points)
**ANSWER [C]** (decompile + disasm 0x5229A0..):
```
skip all if gameType==2 or type(K).class(+2)==8
if propagate:
   if K is NOT a team leader (K+0x33 == 0):                 // 0x44A660 = (+0x33 != 0)
        L = leader(K) (0x4216D0: unit K+0x37 recno)
        if L exists and !dead(L): 5229A0(L, ftol(xp * LD_EXP(DAT_A3CCEC=0.4)), propagate=0, flag)
   else:                                                     // K leads a team: list at K+0x33: count byte +2, short recnos from +3
        share = ftol(xp * MEM_EXP(DAT_A3CCBC=0.4))           // computed ONCE
        for each member m alive (0x408A8A valid, !dead): 5229A0(m, ftol(share / count), 0, flag)   // fildl share / fidivl count, truncating
K.+0x126 (XP, i32) += xp                                      // always the full amount
if K == mainChar: 0x6FE520(xp) (HUD); if DAT_A5B9F8 != 4: DAT_A5B9F0 (command points) += xp; if >= MAX_COM (DAT_A3CC64 = 2000): = MAX_COM
0x522C40(flag)  // level-up loop (done in Go)
if K == mainChar: 0x494810("EXPUP", pos)  // sound
```
Notes: the leader gets 0.4 x xp only when the killer is a plain member; when the killer is the leader the members share 0.4 x xp split by team size (not 0.4 each). `count` includes dead/invalid slots (integer division by the list count byte), members that are dead or invalid are skipped. Members receive `propagate=0` so no chains. Command points are credited from the final per-recipient call only if that recipient is mainChar.
**CONFIDENCE** C.

### Q1.4 Kill counters, EP refill, nation strength
**ANSWER [C]** (0x7C6D17..0x7C6FB6, tier = `V+0x104` int):
```
K.EP(+0x145) via 0x4FE5D0(K.EP + c), clamp [0, maxEP(0x523700)]:
    tier < 3  : c = EP_NOR (DAT_A3CC60 = 6)
    tier == 3 : c = EP_CAP (DAT_A3CC48 = 15)
    tier >= 4 : c = EP_GEN (DAT_A3CC50 = 30)           // mapping EP_NOR/CAP/GEN -> 60/48/50 confirmed by loader 0x51C680 lines 411-419
K.short(+0x1AE) += (tier < 3) ? 1 : 10        // weighted score
K.short(+0x1B0) += 1                           // total kills
if tier >= 3: K.short(+0x1B2) += 1             // elite kills
if K is not a team leader and has a leader LK: LK.short(+0x1BB) += 1   // team kills
if V is not a team leader and has a leader LV: LV.short(+0x1B9) += 1   // team losses
if side = 0x509400(V) != 0 (0x509400 = kingdom/nation object of V, 0 for neutral): side.+0x1389 (army strength, floor 0) += -maxHP(V)(0x523320) * w(V)   // 0x4B5520; w = 0x527DD0(T(V))
```
`w(T)` = 0x527DD0: Ranking (`T+0x149`) 0,1,2 -> 1; 3 -> 2; 4,5 -> 3; else 0. `w2(T)` = 0x527E60: 0,1,2 -> 1; 3 -> 2; 4 -> 4 if `T.name == "JOAN_OF_ARC"` else 3; 5 -> 0 (default!); else 0.
Statistics counters (campaign stats, no gameplay effect): `DAT_A591B1++` if `K+0x2EB==2 && V has team && teamName(V.team) == "English"`; at the end `DAT_A5918D++` when `type(V).class(+2)==0 && 0x5094D0(mainChar)==0`, plus `DAT_A59199++` if additionally `type(V)+0x117=='F'`.
**CONFIDENCE** C (stat counters S).

### Q1.5 Morale ripple (args of 0x4FE8C0)
**ANSWER [C]**, disasm 0x7C6FD2..0x7C7147:
```
S = w(T(V)) + w2(T(K))                         // stored -0x7C; 0x527DD0(V type)+0x527E60(K type); range 1..7 (note w2(king)=0)
d = max(1.0f, (float)S * MOR_CH_T)             // DAT_A3CD08 = MOR_CH_T = 0.3 (gameplay.res); compare with 1.0f (_DAT_009CF784)
for each unit U in the world (list 0x417AD0 count, 0x41B3F0(i); includes K and V themselves):
    if K.team(+0x2) != 0 and U.team == K.team:                       // killer's team
         if K.group(+0x31) != 0 and U.group == K.group:  0x4FE8C0(U, ftol(U.morale(+0x163,i16) + d))   // + (raise)
         // else nothing (also for U with V's team: the killer branch wins)
    else if V.team != 0 and U.team == V.team:
         if V.group != 0 and U.group == V.group:         0x4FE8C0(U, ftol(U.morale - d))             // - (lower)
```
So the ripple is within the same TEAM and same GROUP (formation squad id `+0x31`), no distance radius. `ftol` truncates toward zero. `0x4FE8C0(U,new)` = existing set-morale (clamp 0..100; MORALE_DROP/BASE via leader equipment on drops, already in Go `SetMorale`). Typical d = 1.0..2.1 (S=2..7 x 0.3, min 1.0): +/-1 or +/-2 morale per kill.
**CONFIDENCE** C.

### Q1.6 Summoner / crew cascade, JOAN swap
**ANSWER [C/S]**:
- Slot release: if `0x428B70(V+0x1C2)==0` (host valid): host = unit `V+0x1C2`, index `V+0x1C4`; if `host.+0x378[idx] == V.recno`: `host.+0x378[idx]=0; host.+0x37C[idx]=0` (crew slot freed; matches Go push/siege slot arrays).
- Crew of V (V is a vehicle/horse; arrays `V+0x1BE` (occupants) and `V+0x1BC` (reservations), length `T(V)+0x1AD`): for each valid entry unit C: `C.+0x380=-1, +0x388=0, +0x384=0`, cancel orders `0x528300`, free its order queue (`+0x2A1`, 0x4BB660 if current order), `C.+0x21D=0`, `0x508B90(0,1)` (return to idle action), then: if `T(V).+0x118 == 0xB` (siege/engine class) and `slotFlags[i] & 2` (non-mounted crew) and C not dead: `C.+0x120=0; 0x4FE510(0); 0x7C6240(sameKiller)` on C (crew dies with its engine). Otherwise (horse etc.): C's weapon slots are re-drawn: for equipment kind (`C.+0x1C1 -> short`) 1: `0x4974F0(0/1)` -> `0x49EA90` item, `0x50A480(item, itemType+0x0A, slot, 0)`; kind >= 2: `0x497560()`. Then the occupant slot is zeroed.
- Summoner/summoned link: `u = V+0x1F9` (linked unit recno): if valid and `u.+0x1F5 == V.recno`: `u.+0x1F5 = 0; u.+0x120 = 0; 0x4FE510(0)` then recursive `0x7C6240(killer)`; `V.+0x1F9 = 0`. (V's summons die with it; the cascade is recursive.)
- If V == mainChar and `V.type != JOAN_OF_ARC` (0x5270B0 name lookup): `0x432300(0)` (switch the controlled hero away from the dead one).
- If tier >= 4 and V has equipment flags (`equip.+0x16`/`+0x1A` nonzero): detach stuck projectiles of type 0xF from `0x417AD0` list (0x457E90 entries; `0x512830` owner match), then `0x4CDA10(V)`. [S: purpose = remove arrows/bolts stuck in boss; effect minor]
**CONFIDENCE** C (structure), S (purpose labels).

### Q1.7 Drops
**ANSWER [C]** `0x50AFE0` (called at 0x7C6428 once per death, before the corpse fade; skipped when game type == 2):
```
if V.short(+0x1C5) != 0:                       // treasure item id (set by .UNI / script set_unit_drop_item)
    if itemType(id).byte(+0x25B) != 0 and 0x472740(id):     // "random-from-list" flag: id is a placeholder
        list = 0x463ED0("unique_random_list"); pick one: 0x464100(list); 0x464030(&V+0x1C5, &V+0x1C7)  // overwrites item id and variant
    spawn a world item (new 0x52-byte object, 0x456EB0/0x456CD0(id, variant=V+0x1C7, type.+0x2A...))
      at V position (+0xE,+0x12,+0x16), z = body top (+0x218 + _DAT_009CF9F0) when the ragdoll body exists; owner stamp item+0x32 = V.recno; region = V+0x335
    if V.+0x114 == 1 or -2: item/anim fade-state clear (0x42CF20)
```
No probability roll: a unit with `+0x1C5 != 0` always drops it at the moment of death, at the corpse position (not at removal). Weapons: V's equipment weapons are detached as physics props (see crew cascade) only for the horse-crew case; ordinary soldiers keep the weapon model on the corpse (fades with it).
**CONFIDENCE** S (item spawn internals not opened: 0x456CD0/0x464030).

### Q1.8 Death presentation, action 0x2A, script/event hooks
**ANSWER [C]**:
1. Sound (non-silent, tier >= 4, `V.+0x114` not 1/-2): `0x5A1440("RTS_OTHER")` + voice number from `0x453DA0(V.recno)` + `0x590540(3)` variant suffix ("010"/"110"/"210" strings at 0x9D7C58/70, 0x9D0044), positioned `0x494810(..., V.pos)`.
2. Orders: `0x528300(V)` cancel current order; V queue untouched afterwards (dead units never think: type handlers return 1 for `0x42D0E0`).
3. Special `V.+0x114 == 1` ("undying hold", set by script builtin 0x73 via 0x656210): `V.+0x1DD = 0x7FFFFFFF` (invulnerable stamp), `0x4FE510(1)` (HP=1), push order task 7 tag=`V+0x2A9+1`, then `+0x114 = -1, +0x116 = -1`; return without the death presentation.
4. Normal path: ragdoll impulse vector `(sin?,..)`: `(0x576AC0()*mag, 0x5768D0()*mag, 500)` with `mag = 3000` or, if K has a weapon item (`K+0x2F1 != 0`, `0x4168D0(K+0x0A)+0x72`) the weapon's death-blow values `+0x4C` (xy) / `+0x50` (z) from its item row; a heading from `0x4FF850()*180/pi - 0x505960(K)` feeds `0x5762C0`. Applied via `0x6B11A0(vec, now, 100)` to the physics body (skipped for `+0x215 == 0x3B`; a x3 factor `0x60CE80(...,3.0)` if V was in action 0x4E).
5. `0x501190(0x2A, 0, 1)` (DIE action request) unless `V.+0x215 == 0x3B`. 0x501190 itself rejects the request while V is in 0x29/0x40-0x42/0x4E with `+0x1D1 > 0` (FACTS i1); the clip-end state machine 0x7C7AB0 forces `0x2A` whenever a hit/knock-down clip ends and `0x42D0E0` is true (0x7C7B..: lines 705, 774, 884, 1053; also 0x42D980 and 0x48B460 force it), so the DIE action is always eventually entered.
6. Fade: if `V.+0x114 != -2`: anim obj (`V+0x2F5`) `+0xB8=0`; if V != mainChar: `obj+0x30 = -0.1f (0xBDCCCCCD)` fade rate, `obj+0x38 = now`, `obj+0x34 = 255` (or the current colour alpha when `+0x114 == -1`); same for the attached weapon/shield objects (`V+0x319`, items `+0x1BD`, `+0x1BF`). 0x5AD000(0) afterwards. No fade is set for mainChar (corpse never removed, see G2).
7. Script/event hooks: none are posted from 0x7C6240. Scripts poll `is_unit_dead` (0x42D0E0 via builtin) and `is_died` (`+0x215 == 0x2A`, 0x653C60). Dead recno stays valid until removal (G2). `0x8**`: `DAT_A5918D/A59199` stats above; HUD kill counters read `+0x1B0/+0x1B2`.
8. French-mission special (`type(V).+2 == 8` meaning mission/unit class 8): `0x6E5700(0x4DD980(...))` and for `T.+0x118` in {4,5,6,9,10,0xB,0xC}: `0x511060(1)` (reveal/alarm) when V's nation name is "French". [S]
**CONFIDENCE** C for items 1-6; S for 8.

### Go spec G1 (what to build; Go currently only `die()` = play DIE, `combat_play.go:694`)
```
func (cb *combatSim) onDeath(v, killer *cunit):            // call from the damage path when HP<1 && lives==0
    if cb.gameType==2 && v.f10C==1 && killer.f10C!=0 { return }
    // 1 stats, 2 slot release, 3 crew/summon cascade (v.lives=0; setHP(0); onDeath(c, killer))
    m := 1.0; if killer.crit { m = gp.CritExp }
    if v.level < killer.level { m *= 1.0/float32(1<<((killer.level-v.level)&31)) }
    if killer == mainChar && mode != RTS { n := min(hitCombo/gp.CBonusL, gp.MBonusL); m *= float32(gp.EBonusL)*0.01*float32(n)+1 }
    x := float32(v.typeExperience*v.level) * m           // unit.res Experience (needs loading into the type table)
    xp := 10; if x > 10 { xp = int(x) }                  // trunc
    awardXP(killer, xp, propagate=true)                  // see Q1.3; progress_play.wireProgress already has AddExperience/CommandPoints
    killer.EP = min(killer.EP + {EPNor if tier<3; EPCap if tier==3; EPGen if tier>=4}, maxEP)
    killer.kScore += tier<3?1:10; killer.kills++; if tier>=3 {killer.elite++}; leader counters; nation strength
    d := max(1.0, float32(w(vtype)+w2(ktype))*gp.MorChT)
    for u in units: killer-team+group: SetMorale(u, int(float32(u.morale)+d)); else victim-team+group: SetMorale(u, int(float32(u.morale)-d))
    drop item (Q1.7); request DIE (0x2A); impulse; fade rate -0.1/s (obj+0x30 per 1000 ms? see G2)
```
Missing in Go: everything above (XP, EP refill, counters, morale, cascade, drops, fade, hit-combo counter `DAT_A5BA62` + its 2000 ms reset, `+0x1B4` crit flag writer is G4, unit.res `Experience` and `Life` (`+0x120`) not in the entity). Type `Experience`/`Life` must be added to the unit type loader; `Life` revive (0x4FE510) must exist before onDeath is meaningful.

## G2. Corpse lifetime, death clip, hero defeat

**ANSWER [C]** (0x51E280 unit update loop, lines 52-70):
A unit record is removed (`0x51E1F0 -> 0x471530 free -> 0x5858C0 remove recno`, leader bookkeeping `0x5288F0`) on a frame when ALL of:
`+0x102 != 0` (every spawned unit; mainChar/hero-controlled slot has 0), `HP(+0x135) <= 0`, `+0x120 == 0`, `V.+0x114 != -2`, and NOT (anim obj exists and `obj+0x30 != 0` and `(now - obj+0x38) <= 1000.0 / |obj+0x30|`).
With the fade set in Q1.8 (`obj+0x30 = -0.1`, `obj+0x38 = death time`): `1000 / 0.1 = 10000 ms`. (`_DAT_009D0338` = double 1000.0, `FUN_007B1F6B` = fabs.) So: **a dead soldier is deleted 10 s after the 0x7C6240 call**, drawn with alpha fading from 255 (rate -0.1 per ms x ... linear to 0 at the same 10 s; the render side reads `+0x30/+0x34/+0x38`). `V.+0x114 == -2` = never removed (script-protected corpses, e.g. boss bodies); mainChar never gets a fade (`obj+0x30` stays 0) AND has `+0x102 == 0`, so the hero corpse stays forever. A unit whose anim object is missing or whose rate is 0 (non-main) is removed on the next update.
The death clip is NOT frozen by code: action 0x2A has no case in the clip-end machine 0x7C7AB0 (`default: return`), the clip plays once and holds its last pose; dead units skip AI/regen (`HP==0` disables HP/EP regen stamps in 0x52C490) and keep `+0x215 == 0x2A` (`is_died`). Items drop at death time (Q1.7), not at removal. No XP/drop work happens at removal.
**Hero death / defeat [C]:** the engine has NO automatic defeat. Mission `_finish` scripts (`script/scenario/S*L1_finish.sce`) poll `is_unit_dead(joan_recno)` and call `set_end_condition_finish(n,"LOSE")` then `call_gameover_msg("[000xN]...")` (builtin -> 0x649920 case -> `0x65EBD0`): `0x4AE6C0`; if `0x4AF410()==0` (`+0x9EC` flag not yet set) `0x6B8AF0` = game-over interface (sets +0x9EC, `0x6B6FE0` GAMEOVER screen, order 7 tag 0x7F, cancels the queue of every other unit and gives them order-0 idle, mainChar returns to idle), then `0x6B8260(msgText)`; music 6 (game over). Per-mission lose goals are in the .sce files (S1L1: Joan dead, guard dead; others similar). The Go side needs: builtin `call_gameover_msg` -> freeze all units idle, show GAMEOVER with the message, outcome=lost; and `is_unit_dead` for the hero to remain true (corpse never removed).
**Go spec:** removal timer: `dead.fadeStart = now` at onDeath (non-hero, `delete114 != -2`); each frame `if now-fadeStart > 10000 { remove }`; alpha = 255*(1 - 0.0001*(now-fadeStart)) clamp (rate -0.1 x 0.001/ms: reads `+0x34 + rate*(t-start)`; value scale [S]); hero and `+0x114==-2` never removed. Go currently keeps dead actors forever.
**CONFIDENCE** C for the removal condition and 10000 ms (disasm-confirmed constants: 1000.0 double at 0x9D0338, -0.1f at 0x7C73xx `0xBDCCCCCD`); S for the alpha scale.

## G8. Small constants

### Q8.1 0x512070 body and DAT_A3CC90
**ANSWER [C]:** `0x512070() = DefChance`: `switch (byte DAT_A57FC2) { 0: ftol(BLOCKPER * DAT_A391A4); 1: ftol(BLOCKPER * DAT_A39188); 2: ftol(BLOCKPER * DAT_A391A0); 3: ftol(BLOCKPER * DAT_A39198); default: (short)BLOCKPER }`. `DAT_A3CC90` = gameplay.res `BLOCKPER` (50; `fildl` integer, loaded at 0x51C680 line 215). `0x472EE0` loads the 4+4+4 factors: `_D` (EASY_D 0xA391AC, NORM_D 0xA3918C, DIFF_D 0xA391B0, VDIFF_D 0xA39194), attack `_A` (EASY_A 0xA39184, NORM_A 0xA3919C, DIFF_A 0xA391A8, VDIFF_A 0xA39190), and the defence set 0xA391A4/88/A0/98 which is read from the SAME keys `EASY_A..VDIFF_A` (so block factor = attack factor; Go's "parity" Block=AI is correct).
### Q8.2 0x511F80 / 0x511E70
**ANSWER [C]:** `0x511F80(unit) = ftol((short)unit.+0x2DF * {0xA39184, 0xA3919C, 0xA391A8, 0xA39190}[DAT_A57FC2])` (default: raw `+0x2DF`). `0x511E70(unit)`: `Ranking = T+0x149`; `3` or (`<4` or `>5`): `30` if `type.class(+2) in {5,6}` else `50`; `4,5`: `90`. (Matches h3 §8.5; confirmed.)
### Q8.3 Difficulty setter / storage
**ANSWER [C/S]:** `DAT_A57FC2` (byte) is written only in `0x70ACB0` (main/options menu radio buttons at `menu+0x3419..0x341C` -> 0,1,2,3, lines 434-449) and read at `0x742470` (shows `DAT_A57FC2+1` in the save/load UI); per-profile persistence is CONFIG.DAT +0x0A (0x742C80 copies; FACTS CONFIG). Values 0 Easy, 1 Normal, 2 Hard, 3 Very hard. Go `SetDifficulty/loadDifficulty` (combat_play.go:233,247) already does this; nothing missing except a live in-mission change.
### Q8.4 TURN and IDLE order timeouts
**ANSWER [C]** (scan of every `0x661340` call site 0x531000-0x546A00 for order 10): **TURN timeout = 0x9C4 = 2500 ms at all 147 sites found** (prio 1, 3, 4 or 5 as in h3; p2,p3,p4 = 0). The decompiler wrongly attached the `0x9C4` to `0x652EE0(...)`. Go uses 1000 (`melee.go:52`): change to 2500.
IDLE (order 11) is issued with `0x6619D0(unit, 0xB, 99, 0, 0, 0, timeout=0)`: it is NOT queued; `0x4E4520(rec)` + `0x527FB0` execute it immediately with deadline 0 (no timeout); when `p2 == 1` it is also pushed to every team member. So the `order(..., OrderIdle, 99, 1000)` in `civil.go:150` should be "execute IDLE now, no queue entry, no timeout". Other timeouts seen in the same scan: SHIFT (order 6) 1500 ms (0x5DC) at 57+3 sites, 1000 ms (0x3E8) at 5 sites (type 5 attack routine uses 1000), DOWN_ATTACK (0x13) 1500/1000.
### Q8.5 0x538340 (type 2 attack routine) [C]
```
r = rand(100); has = 0x652AA0(u) (0x500D40(0x22)); near = has && 0x652820(u)
if r < 60 && has && near: ORDER(0x13 DOWN_ATTACK, prio 2, p=0, timeout 1500); return 1
if r < atkChance(0x511F80):
    u.+0x2DF = 0x511E70
    k = rand(14)
    k<3 : combo "A"   p3=1 ; k<5: "AA" p3=2 ; k<6: "AAA" p3=3 ; k<13: "AAB" p3=4 ; k==13 && 0x652C10(u): ORDER(0x14 ENERGY_ATTACK prio 2, timeout 1500)
    combo = ORDER(1 COMBO_ATTACK, prio 2, p1=comboId(str), p2=0, p3=N, p4=0, timeout 1500)
    after a combo: if rand(100) < 90: ORDER(6 SHIFT, prio 1, p1=3, timeout 1500)
else if r >= 90: ORDER(6 SHIFT, prio 2, p1=rand(3)+1, timeout 1500)
return 1
```
Differs from type 1 (0x535C20) and type 5: it has no rush/random-24 table and no heroHostile logic; it is a copy of type 5's 0x53F670 with timeout 1500 instead of 1000 and the 4th combo "AAB"/p3=4 instead of "B"/p3=1.
### Q8.6 Type 5 chain p3 (0x53F670) [C]
`ORDER(1, prio 2, p1=comboId(str), p2=0, p3=N, p4=0, timeout 1000)` with `(str,N)`: `("A",1)`, `("AA",2)`, `("AAA",3)`, then `k in 6..12`: `("B",1)`. So `chain = len(string)` as Go assumes; no change except removing the TODO. Strings read from memory: 0x9D7DD4 "A", 0x9D7DD0 "AA", 0x9CFC70 "AAA", 0x9CFC30 "B", 0x9D7DD8 "AAB" (type 2).
### Q8.7 Citizen flee (0x545590) operand order (Q4.17) [C]
Disasm 0x54560E..0x5456B1: `P_enemy = pos(search("E",600))`, `P_self = pos(self)`; `num = self.y - enemy.y; den = self.x - enemy.x; ang = atan(num/den)` (`fdivrp` = DE F9 = st1/st0 = num/den; `0x7B2184` = atan via fpatan; so the Go placeholder `Atan((uy-ey)/(ux-ex))` is RIGHT). But sin/cos are swapped relative to Go: `0x7B2404 = sin`, `0x7B24B4 = cos`; `r = rand(400)`; `p1 = ftol(sin(ang) * r)`, `p2 = ftol(cos(ang) * r)`, `p3 = rand(400) - 400` then `+100` if > 0 or `-100` if < 0 (pushOut). Order: if `rand(5) <= 3`: `0x661340(self, 8 MOVE_TO_REL, prio -1, 0, p1, p2, p3, 0, 2000)` else `0x661340(self, 0x16 SPECIAL_MOVE, prio 0x14, 0, 1, 0, 1, 0, 2000)` (Go matches this part). In both cases `0x409151(self)` (cancel current order) first.
**Go spec:** `dx := int(math.Sin(ang)*r); dy := int(math.Cos(ang)*r)` (Go has them reversed, `civil.go:46-47`). Note `atan` (not atan2) means cos >= 0 always, so dy >= 0 (flee always +y relative offset in the order's frame) - keep as is.

## Open (marked, not settled)
- Q1.7: item spawn internals (0x456CD0, 0x464030 unique list contents) not read.
- Q1.6 projectile-removal block and `0x4CDA10`: purpose [S].
- Alpha scale of the fade (value range of obj+0x34 per ms) read from the render side not verified; removal time (10 s) is exact.
- `0x4C...` who sets `+0x1B4` crit flag on the killer and `+0x1C5` (.UNI treasure) are G4/G5 items.
