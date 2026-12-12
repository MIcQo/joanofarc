# i48 - gameplay leftovers after the playtest (Ghidra, joan.exe)

Scope: the eight "Open after playtest" gameplay items of REMAINING.md: the per-unit skill table, the enemy search remainder, the linked-unit mirror, the unique re-roll, the save list order, the shot swap, the battle music line of sight and unknown treasure names. Sources: `dq.py` decompiles, `dis.sh` where noted, the shipped data. Tags: [C] confirmed from code, [S] strong inference, [H] guess.

## 1. Skill table per unit (`unit+0x1AA`)

- The table is a list object at unit `+0x1AA`: `0x531360` returns 0 when the array pointer is null, else the count; `0x5313D0(item)` searches from the last entry down, `slots++` on a match, else allocates the array on first use (`operator_new(0x1D)`, `0x5843D0(8, 0x1E, 0)`) and appends `{item, 1, 0, 1}` [C].
- Unit creation `0x4F8550:301-305`: `0x523240(0)` then `0x531520(entry.item)` for every entry; `0x523240` reads the list of unit type `+0x169` (set by `0x525080:343` from the UpgradeList column through `0x531DF0`, a case-insensitive match on UPGRADE CODE; 0 when unknown) [C]. Every unit runs it, troops included.
- UPITEM index: `0x531790:22` stores `row + 1` at UPITEM `+2`; `0x531B20` returns the first matching row + 1. The Go 1-based index is the original's [C].
- Save: `0x47E640` writes the 4-byte array pointer, then when non-zero the count and 8-byte entries [C]. The loader only tests the pointer for zero [S].
- Retail check: the JOAN entries taken in `SAVE/Mission1-AutoSave.SAV` equal the creation set the port builds (test `TestUnitSkillsPerUnitLive`).

## 2. Enemy search remainder

- **Correction of the i44 2026-12-12 note.** `0x54B480:455-460` saves the range (`local_c0 = param_3`), then for a class-0 candidate with `r > 399` overwrites `param_3` itself with `trunc(r/1.2)` (`dis 0x54C3CE..0x54C3E5`: `fildl 0xc(%ebp); fdivl 0x9D7568; call __ftol; movl %eax,0xc(%ebp)`); `LAB_0054C916` restores it (`param_3 = local_c0`) after the selection. So the auto-take tests `(param_3*param_3) <= bestD` at lines 483, 519 and 541 use the reduced `rc*rc` for a class-0 candidate. The Go `rc2 <= bestD` is right; the i44 correction that said "unreduced r*r" is wrong [C]. The first candidate of any class is still auto-taken (`rc*rc <= r*r`).
- `"T"`: `valid(+0x2D7) ? +0x2D7 : 0`, existence only, no dead or hostility test (i44 Q1) [C].
- Order insert `0x4BAC60`: `0x4BB9D0` compares the kind dword only. A same-kind running order is ignored, except BLOCK (4), whose deadline `+0x3A` is refreshed, and APPROACH_ENEMY (12) with a changed p1, p2 or p3: `0x4378A0` (stop `0x422F10`, `+0x3F6 = +0x3FA`, idle `0x508B90(0,1)`, kind 0), then p1..p4 are written and the kind is set back to 12, so the executor restarts. A same-kind pending order is ignored; the in-place refresh after the pending scan is unreachable [C].
- Hit handler `0x75D540` target writes (i44 W5-W9), confirmed: case 1 (melee) runs them after the damage `0x5048B0` returned non-zero; case 0x10 (throw) and cases 2/0x40/0x2000 (projectile/area, after `0x5051E0`) as listed in i44 [C].
- `search_for_unit` in scripts is the same `0x54B480`; `set_unit_target_unit_recno` `0x6558D0` writes the same `+0x2D7` the AI reads [C].

## 3. Linked-unit mirror `0x459970`

- `0x501190` (set action) calls `0x459970` with `lea 0x8(%ebp)` = the address of its own first argument (`dis 0x5011C0..0x5011C7`): the argument is the **new action id**, not an order id. FACTS 168 and i36 3.10 ("order ids") are wrong [C].
- Table: action IDLE 1 -> 0x68 CA_IDLE, WALK 0xA -> 0x6A CA_WALK, RUN 0xB / T_LEFT 0xC / T_RIGHT 0xD -> 0x69 CA_RUN, applied with `0x501190(id, 0, 1)` to the unit at `+0x1F9` when that record is valid [C].
- `0x501190` is the universal set-action, so it runs for every unit, the hero included [C]. `+0x1F9` is set only by `0x51A8A0`, called from `0x51A250` (`set_unit_ride_cart` `0x6559E0`, and `0x461F10`): the cart gets `+0x1F9` = the driver. The shipped scripts (`S4L1`, `S7L1`, `S9L1` tactic) link only cart drivers to carts, so the hero never has `+0x1F9` and its hook is a no-op in shipped data [C data].

## 4. Unique re-roll `0x472740`

- List A at game `+0x71C` / count `+0x720` (i11 6): `0x472620` appends a u16 type id without duplicates; `0x472740` returns whether the id is listed [C].
- Writers: `0x495F40` (unit inventory add) calls `0x472620` after each successful branch when the item type has `+0x25B` (UniqueItem) set [C]. Callers of `0x495F40`: `0x49DA30` ground pick-up, `0x6D8AC0` inventory drop on another unit, `0x50FD90` (from the script give paths `0x65C770`, `0x65C5F0`), `0x456780` (developer console) [C].
- Readers: death drop `0x50AFE0`, box `0x48BA70`, `0x48A1F0` (three sites, not read), shop stock `0x4697C0` / `0x4699F0` (not read) [C callers].
- Re-roll (`0x50AFE0:31-38`, `0x48BA70:33-42`): when the stored type is unique and listed, `0x463ED0("unique_random_list")` -> `0x464100` -> `0x464030(&id, &level)` overwrites the stored id and level. `0x464030` draws `rand(total)+1` from the game stream `0xA45FA8` (`dis 0x464056`: `movl $0xa45fa8,%ecx`) and walks the entries from the last; with no entries it writes id 0 only [C].

## 5. Save list order

- `0x4770A0` scans `*.SAV`, then walks the found files from the last to the first; `0x477440` allocates a 0x1A7 slot descriptor and fills it from the file header (`0x477D80`), so entry `+0x108` is the header FILETIME UTC (FACTS 447), not a file system time [C].
- `0x477B10` sorts with `0x477BD0`: descending on `+0x10C` (high dword), then `+0x108` (low dword); equal keys return -1 [C]. The tie order depends on the CRT qsort [H: not reproduced; equal 100 ns stamps do not occur].

## 6. Shot swap in `0x7C7AB0`

- Slot A `+0x1BD` holds the shot arrow, slot B `+0x1BF` the bow (`0x50A480(item, bone, slot, keep)`: slot 0 = `+0x1BD`, 1 = `+0x1BF`; the old item is deleted unless `keep` receives it) [C].
- Case 0x30 SHTLOAD: the controlled hero, when the clip has ended (`local_14 <= 0`), and any other unit when at most 850 ms remain (`_DAT_009D7488` = 850.0) and slot A is empty, make an item of the ammo type (`0x497580` = ammo slot, `0x49EA90`), call its vtable `+0x18(1)`, attach it to slot A with `0x50A480(item, ammoType+10)` and store `item+0x9E = ammoType+10`. A different ammo type than `+0x329` first swaps the models of slots 1 and 2 (`0x4A39F0`, `0x4A3E30`) [C]. At the SHTLOAD end the unit goes to SHTIDLE 0x36 (or 0x39 when the aim height is >= 0.1); a crossbow (slot B type 0xC) goes to SHTLOAD2 0x32 through `0x50A9E0` [C].
- Cases 0x33 / 0x38: at `remaining <= T` the arrow is launched (`0x431480`), slot A cleared (`0x50A480(0,0,0,0)`) and the hand item deleted (`0x49F370`). T = 0x28A (650); 0 for BodyShape 10; 0x683 (1667) for BodyShape 4, 5, 9; 0x514 (1300) for a non-hero unit with a crossbow in slot B [C].
- [H] the hand model is the ammo item's last ModelName (ARROW: `arrow01_hold.smo`); the effect of the vtable `+0x18(1)` call was not read.

## 7. Battle music line of sight

- `0x4E6FE0:64` calls `0x54B480("E", DAT_00A39180, 1, 0, 0, 0)` directly, with nothing on top [C]. The line-of-sight test is the search's own: `+0x339` must be non-zero and `0x560D80` clear from the hero's eye (i44 Q2) [C].

## 8. Unknown treasure names

- Box treasure (`0x4F3DF0:220-255`) and unit treasure (`0x558A60:142-198`) resolve the name first as a DROPITEM.RES list (`0x463ED0`, case-insensitive `0x7C07B0`), and only when it is no list as an item code (`0x4A36C0`) [C].
- A list draws id and level through `0x464030` (game stream `0xA45FA8`, one draw at load); TreasureLevel is then not read [C].
- A name that is neither leaves the content unset: a box keeps content 0 and drops nothing (`0x48BA70` tests `+0xC2 != 0`); a unit keeps the treasure of its spawn roll [C].
- `fd_bread_meat` (`map/scenario5/S5L1_4.stg`, CylinderBoxDestructable) is neither a list nor an item, so that box drops nothing [C data].
- Shipped box names that are also list names: `fd_apple`, `fd_meat`, `fd_fish`, `fd_bread_l`, `fd_bread_s`, `fd_chicken`, `arrow`. Each of these lists holds one entry of the same item at weight 100, so only the level source and the one draw differ [C data].

## Proposed FACTS lines (not applied)

- i48: per-unit skill table: list at unit +0x1AA (0x531360 count, 0x5313D0 append from the last entry), filled for every unit at creation 0x4F8550 (0x523240(0) on type +0x169 list, then 0x531520 per entry); saved 0x47E640 (pointer, count, 8-byte entries); UPITEM index = row+1 (0x531790) | 0x4F8550,0x47E640 | C | i48#1
- i48: 0x54B480 overwrites param_3 with trunc(r/1.2) for a class-0 candidate (r>399) and restores it after the selection, so the auto-take compares rc*rc (corrects the i44 2026-12-12 note) | 0x54B480 | C | i48#2
- i48: 0x459970 is passed the NEW ACTION id by 0x501190 (lea 0x8(%ebp)), not an order id; runs for every unit; +0x1F9 is set only for cart drivers (set_unit_ride_cart) (corrects FACTS 168, i36 3.10) | 0x459970,0x501190 | C | i48#3
- i48: unique list A (game +0x71C): 0x472620 append on 0x495F40 for type +0x25B; 0x472740 test; death 0x50AFE0 and box 0x48BA70 re-roll through unique_random_list (0x464030, stream 0xA45FA8) | 0x472740 | C | i48#4
- i48: save list: header FILETIME UTC at slot +0x108 (0x477440 -> 0x477D80), files read last to first, 0x477BD0 descending | 0x4770A0,0x477BD0 | C | i48#5
- i48: shot swap 0x7C7AB0: SHTLOAD attaches an ammo-type item to slot A +0x1BD (hero at clip end, AI at <=850 ms left); SHTOUT/SHTOUTH release at <=T (650; 0 shape 10; 1667 shapes 4/5/9; 1300 AI crossbow) clears and deletes it | 0x7C7AB0,0x50A480 | C | i48#6
- i48: Treasure names (box 0x4F3DF0, unit 0x558A60): DROPITEM list first (draw, TreasureLevel ignored), item code second, else nothing | 0x4F3DF0,0x558A60 | C | i48#8
