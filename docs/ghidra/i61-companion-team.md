# i61 - Companion team and leader (Jean de Metz and the other named companions)

Scope: verify the i60 premise that Jean de Metz in mission 1 leads his own team, so his `search(u,"E",range1,fromLeader=1)` is centred on himself and he runs up to 800 from his own position (not from Joan) to engage. Sources: text dump (`dq.py`), shipped scripts (`script/scenario/*.sce`), map placements (`map/scenario*/*.uni`) and `unit/unit.res`, all read-only. Go read for comparison only: `internal/gameplay/script/builtins_units.go`, `internal/engine/units_host.go`, `internal/engine/mission_script.go`, `internal/engine/ai_teams.go`, `internal/engine/ai_search.go`, `internal/ai/dispatch.go`, `internal/rules/combat.go`.

## Summary (surprises first)

1. **The premise holds, and it holds for every named companion in every mission.** Jean, La Hire, Alencon, Flavy and Joan all have `Ranking: GENERAL` (4) in `unit.res`. Every way they are created ends with a team object (`unit+0x33 != 0`): script `set_unit_ranking GENERAL` (`0x6556E0` -> `0x5089E0`), map placement (`0x558A60` -> `0x5089E0(type+0x149)`), and `load_unit` (`0x4C91C0` calls `0x447600` unconditionally). `0x4216D0` returns the unit itself whenever `+0x33 != 0`, before it looks at `+0x37`. **A unit that owns a team object can never have the hero, or anyone else, as its 0x4216D0 leader.** So `fromLeader` always falls back to the companion's own position.
2. **i60 "only S6L1 gives the hero members" is wrong.** In S2L1 the map gives Joan 3 French light infantry (`S2L1.uni`, sector 58, `Group:1`) and Jean 3 more (`Group:2`). In S1L1, `S1L1_tactic.sce:867-868` / `:908` add the messenger (Marcel Parcheminier, FRENCH_ARCHER) and Gobert Fourmagier (FRENCH_LIGHT_INFANTRY) to team 1, so they join Joan. S2L1 prisoners join team 1 or 2 (`S2L1_tactic.sce:617/621`). The hero's member count raises `0x6592C0(hero)` and so the companion leash: 1 member (count < 2) gives R 300 / leash 500; 2 to 4 members give R 400 / leash 600. This does not change Jean's search centre.
3. **The Go port matches the original for Jean** (team object, self-led, search centred on himself, range1 800). The traced 816 run is original behaviour.
4. **Go divergence found on the way (not Jean):** `SeedMission` writes the type ranking straight into `+0x104` (`internal/engine/units_host.go:303`) instead of running `0x5089E0`. A rank >= 3 map unit with `Group:none` then has no team object in Go, but has one in the original. Shipped data has 10 such units (S4L1_1 2, S4L1_2 1, S4L1_3 1, S4L1_4 2, S5L1_5 2, S7L1_1 1, S7L1_5 1). It changes `Leader` (0 instead of self), `RouteTask` (`internal/ai/dispatch.go:117`), `FollowRadius` (200 instead of 300), team morale and XP share.
5. **Minor Go divergence:** the post-pass second loop of `0x558890` calls `0x438F80` for every leader of the same sector and group, with no break. `0x5287D0` never removes the unit from an earlier leader's list, so with two such leaders the follower ends up in both lists, and `+0x37` = the last leader in list order. Go stops at the first leader (`builtins_units.go:600`). In shipped data this affects S2L1_2 (sector 28, group 89) and S7L1_5 (4 sector/group pairs).

---

## Q1. Jean's team and leader in mission 1; other companions

**ANSWER.** Mission 1, in `init{}` (`S1L1.sce:15-45`; new game, so `load_unit` returns 0 because `DAT_00A58F95 == 0` and `add_unit` runs):
- Map units take recnos 1..71. Joan = 72, Jean = 73 (i8).
- `add_unit` (`0x655150` -> `0x51DFC0` -> `0x4F8550`) leaves ranking `+0x104 = 0`, with no team object and no `0x5089E0` call.
- `set_unit_ranking(joan/jean, "GENERAL")` -> `0x527130` = 4 -> `0x5089E0(4)`. Since `4 != 0`, `+0x37 == 0` and `+0x33 == 0`, `0x447600` allocates the team object (sets `team+0 = recno` and `team+0x37 = 1`).
- `set_unit_team(joan, 1)`, `set_unit_team(jean, 2)` -> `0x657FD0` leader branch: `0x447600` (idempotent), `+0x31 = t`, then every other unit with `+0x31 == t` is passed to `0x438F80(..., leader = u)`. No S1L1 map unit has `Group` 1 or 2 (S1L1.uni groups are 10-36 and none), so both teams start empty.
- `give_task(jean, FOLLOW_UNIT, prio 1, p1 = joan)`; `set_main_character(joan, 1)` (`0x658F70` / `0x42F9C0`: hero globals, `+0x102 = 0`, no team writes).

Result: `0x4216D0(Jean) = Jean` (team object) and `0x6569F0(Jean) = 0`. Jean's team is id 2, with Jean as leader. Joan is never his leader and never in his team. Even if a script put Joan into Jean's team id, `0x438F80` would only set her `+0x37`, and `0x4216D0(Joan)` would still return Joan.

Other missions: every named companion is GENERAL in `unit.res` (JEAN_DE_METZ, JEAN_DE_METZ_2, LAHIRE, ALENCON, ALENCON_2, FLAVY, JOAN_OF_ARC). They are created through `.uni` placements with their own group, always different from Joan's:
- S2L1: Jean 2, Joan 1.
- S3L1_1: Jean 2.
- S4L1: Jean 122, La Hire 123, Alencon 124, Jean_2 990, Alencon_2 991; Joan 125.
- S5L1: Alencon 20, La Hire 21, Jean 22; Joan 19.
- S6L1: La Hire 3, Jean 2, Alencon 6; Joan 1.
- S7L1: Alencon 201, Jean 202, La Hire 203; Joan 205.

`0x5089E0` gives each of them a team object at placement, so each is self-led in every mission. The hero is never any companion's `0x4216D0` leader.

Units that do have the hero as leader (non-generals, i.e. no team object): the 3 S2L1 Group-1 light infantry, the S1L1 messenger and Gobert after the escort cut scene, S2L1 prisoners (team 1 when Joan is the main character, team 2 = Jean otherwise), the 9 S6L1 Joan Guards, and carry-over followers restored by `load_unit` / `0x51DFC0` (`0x4C91C0` joins each to the restored hero).

**CONFIDENCE.** [C] for the code paths and the shipped script/placement data. [S] that no shipped script runs a `set_unit_team` on a general that gathers the hero (only the files grepped above were checked; none does).

**EVIDENCE.**
- `0x4216D0`: `if (0x44A660() == 0) { if (0x428B70(u+0x37)==0) u = 0x41B3C0(u+0x37); else u = 0; } return u;`, where `0x44A660` = `*(int*)(u+0x33) != 0`.
- `0x5089E0`: `if (rank != +0x104) { if (2<rank && +0x37) 0x42FCB0(); +0x104 = rank; if (2<rank && !0x44A660()) 0x447600(); }`.
- `0x527130`: KING 5, GENERAL 4, CAPTAIN 3, ARCHER 1, INFANTRY 0, CAVALRY 2, else 0.
- `0x657FD0`: shown in Q4.
- `0x438F80` (join): `0x42DD70()` dissolves the joiner's own team object; then requires `leader team+2 < 20` and nation 0 or equal; then sets `+0x37 = leader`, `+0x39 = 0`, `+0x31 = leader+0x31`, and calls `0x5287D0(add)` and `0x523190(leader level)`.
- `0x558A60` l.70: `0x5089E0(*(short*)(type+0x149))` for every placed unit. `0x558890` post-pass: loop 1 runs `0x447600` when `+0x104 > 2 && +0x31 != 0`; loop 2 handles `+0x104 < 3 && +0x31 != 0`, and for every unit L in the node list with `0x44A660(L)` and the same `+0x31` it calls `0x438F80(L)` (no break).
- `0x4C91C0` (load_unit restore): `0x4C96F0` copies `+0x104` and `+0x31`, then `0x447600()` runs unconditionally, and each saved follower is created and joined (`0x438F80(hero)`).
- `unit.res`: JEAN_DE_METZ `ScriptFile special_general.scr`, `ScriptDuration 250`, `Ranking GENERAL`, `UnitClass LIGHT_INFANTRY`.

**Go spec.** No change for companions.

## Q2. 0x4216D0 / 0x6569F0 for a unit whose leader is the hero; fromLeader centre

**ANSWER.** For a unit with no team object and `+0x37 = hero recno` (hero record valid):
- `0x4216D0(u)` returns the hero's record.
- `0x6569F0(u)` returns the hero's recno. It is 0 only when the leader is missing (`0x4216D0` returns 0) or is the unit itself.

`0x54B480` (search, non-`T` filters) then uses the hero's position (`+0xE/+0x12/+0x16`) as the range-gate centre when `fromLeader != 0`. Per i44, NEAREST still measures from the unit. The test is `if (fromLeader == 0 || L == 0 || L == u) centre = u.pos, fromLeader = 0; else centre = L.pos`. When the hero record is gone, `0x4216D0` returns 0 and the centre falls back to the unit.

For a unit that owns a team object (every named companion, every captain or general), `L == u`, so the centre is always the unit itself.

**CONFIDENCE.** [C].

**EVIDENCE.**
- `0x6569F0`: `if 0x428B70(r)==0 { p = 0x4216D0(rec(r)); return (p==0 || *p==r) ? 0 : *p; } return 0`.
- `0x54B480` lines 104-116 as quoted above (`local_18 = 0x4216D0()`; `param_4` = fromLeader).

**Go spec.** `searchCentre` (`internal/engine/ai_search.go:47`) does `if fromLeader && Leader(u) != 0 && != u -> leader pos`. This matches. `Leader` (`internal/engine/ai_teams.go:71`) matches `0x4216D0`.

## Q3. range1 for Jean's type

**ANSWER.** `0x65B280(u, kind)` switches on the class short at `type+2`, which is `UnitClass` (`0x527220`; LIGHT_INFANTRY = 1). Class 1 gives kind 1 = 800, kind 2 = 0x640 = 1600, kind 3 = 0x9C4 = 2500, kind 4 = 0. The value is hard-coded in the function: it is not a `STD.SET` or `.res` column. Jean is LIGHT_INFANTRY, so range1 = **800**. `0x5392D0` l.100-101: `0x6517C0(u, "E", 0x65B280(u, 1), 1, 0, 0, 0)`.

Caveat (i44/i48): inside the search, a class-0 (CITIZEN) candidate with r > 399 has the radius cut to `trunc(r / 1.2)` = 666. This does not apply to the English soldiers of mission 1.

**CONFIDENCE.** [C].

**Go spec.** `rules.UnitRange` (`internal/rules/combat.go:177`) has the same table, including kind 4 = 0 outside class 8. It matches.

## Q4. Go comparison

**ANSWER.** For Jean the port matches.
- `unitsHost.AddUnit` (`internal/engine/units_host.go:751`) -> `initUnit` writes tier 0 (`:667`), like `0x4F8550` l.70.
- `set_unit_ranking` -> `setRanking` (`builtins_units.go:515`) = `0x5089E0` (leave team, tier, `makeLeader` for rank > 2).
- `set_unit_team` -> `setUnitTeam` (`:531`) = `0x657FD0`. The non-leader branch scans recnos downward for the first leader with the id and calls `joinTeam`, else takes the id. The leader branch runs `makeLeader`, sets the id and gathers every other unit with that id.
- `joinTeam` (`:468`) = `0x438F80`, including the cap of 20, the nation test and the level raise.
- `Leader` = `0x4216D0`; `searchCentre` = `0x54B480`.

So Jean owns a team object, `Leader(Jean) == Jean`, and his range-1 search is centred on himself at 800. The `-ai-trace` run to 816 is expected.

Divergences found (not affecting Jean):
1. `internal/engine/units_host.go:296-305` (`SeedMission`): `putU32(UnitOffTier, tier)` bypasses `0x5089E0`. `SeedSectorTeams` (`builtins_units.go:579-590`) creates the team object only when `Group != 0`. Original: `0x558A60` -> `0x5089E0(type+0x149)` creates it for every rank > 2 unit, group or not. 10 shipped units are affected (Summary 4). Consequences in Go for those units:
   - `Leader(u)` returns 0 instead of u.
   - `RouteTask(..., Leader != 0)` (`internal/ai/dispatch.go:117`) can pick the other type-1 task-10 body: original `0x534090` when self-led, Go `0x5377B0`.
   - `FollowRadius` is 200 instead of 300.
   - Team morale, XP share and HP overflow take the no-team paths.
2. `builtins_units.go:593-601` (`SeedSectorTeams`, second loop): `break` after the first leader. The original joins every same-sector, same-group leader in node-list order with no removal (`0x5287D0` only appends; `0x42DD70` only dissolves the joiner's own team object). The follower ends up in each leader's list, and its `+0x37` points at the last one. Affects S2L1_2 (sector 28, group 89) and S7L1_5 (sectors 11, 43, 52 and one more). [S] for the effect. [H] for the node-list order (`param_1+0x8c`, linked by `+0x33D`): Go uses file order. A read of the list insert (`0x5857A0`) would settle it.

**CONFIDENCE.** [C] for the Go reading and for the original paths; [S]/[H] as marked for item 2.

**Go spec (change list).**
1. `SeedMission`: replace the raw tier write with the `0x5089E0` semantics, e.g. call `gscript.SeedUnitTeam`-style `setRanking(h, u, r, tier)` before the post-pass, so that every tier > 2 unit gets `makeLeader`, whatever its group. Keep `SeedSectorTeams` loop 1 (`+0x31 = Group`; `makeLeader` is then idempotent).
2. `SeedSectorTeams` loop 2: drop the `break`. For each rank < 3 unit with a group, call `joinTeam` for every leader of the same sector and group in sector order. Go's `joinTeam` already matches here: `dissolve` (`builtins_units.go:419`) frees only the joiner's own team object, like `0x42DD70`, and leaves other memberships alone, so dropping the `break` is enough.
3. No change for Jean or the other companions.
