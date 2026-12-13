# Remaining Go integration and research

Workflow (query the text dump first, `FACTS.md` grep-first): see `docs/ghidra/README.md`.

The [question register](../10-unresolved-questions.md) tracks 144 questions, with 99 resolved, 9 mostly resolved, 2 in progress and 34 open after i42.
G = closable by more Ghidra reading (targets known); RT = needs a runtime capture/test of the original; GO = Go-side work (the spec already exists in the g/h reports).
i1/i2 settled: knock-down stand-up (Q2.26: decrement in `0x7C7AB0`), mounted control (horse 5/10 m/s), modal handler = ladder, `hero+0x213` = jump, K Shift-centre ease (40 deg/call), initial FPS pitch 0.0, J pad maths, `.map` loader/format (Q3.21/Q3.5), RTS exit triggers, edge scroll formula, formation `ceil(sqrt n)`, `this+0xED` = 700.0, UI geometry of the F1 card/inventory/message log/objective menu/victory/workshop/load menu. Go ports of these landed in commit 1abe514.
i3/i4 settled (2026-12-09): `exit` in an include ends only the include pass, scenario flag banks (32-bit, 1-based, setters return 1, 4-dword backup), `random_number` formula/RNG, the 11 blocking FUNC predicates and `give_order` completion, edge-scroll corner angle (-53.13 deg), RTS groups persist, damage chain (k1 = 10/11, pierce 0/20/40, weapon P+S), block (0x2B/0x2D, no roll), knock-back force (F/600 m/s), melee hit window (one event at StartTime), hostility `0x4B6860`, hero combo window, `search_for_unit` filter incl. `K`. Go M9 combat landed in 0cc3b1f/4c08ad4.
i5/i6/i7 settled (2026-12-09): the main loop (clock seeding, limiter remainder, event pump, speed-0 pause, real and scaled dt; Go D1-D5 fixed), the i6 script audit (Q4.15 hostility byte, `is_died`, `get_distance`/`get_rotation`, count timers, inventory removal quantity, place/item/region offsets) and the original audio system (OpenAL linear-clamped model, 12 slots with steal-farthest, `0x50DB80` action sounds incl. footsteps, stage `.stg` sound triggers, voice RES `0x4001+`, music director and options). Corrections: `0x41B640` spawns particle emitters, not sounds; `set_dialog_voice` is built-in 322 (321 is `dialog_text`). Go: M10 in `internal/audio` (gaps Q1.18-Q1.22).
i8 settled (2026-12-10): mission population order (`.UNI` before `init{}`, recnos 1..N then N+1), `load_unit` and `set_main_character` globals, cut-scene states 6/7/8 and their timings, dialog typewriter vs voice, player-closed brief/buy/letter, title timing, the end-delay cut-scene gate, `is_all_attached` / `is_unit_parked` / `get_item_rotation`, and the case-insensitivity of `0x7C07B0` (corrects g1). Applied in Go in 1f8f2d6 (doc 10 Q4.24). Leftovers: Q4.28.
i9/i10 settled (2026-12-10, applied in Go in a300dbe and eb532ba): fonts per interface (all `[H]` Go fonts but `FontTarget` were wrong), XP shown as `NN%`, the 30-row `LEVEL` table and level-up loop, dialog 892x105 with typewriter 40 chars/s, the dialog drawn only on the letterbox bar (88 px at W=1024), wipe texture 512x1024 and its mirrored return sweep, `cut_scene_move` 15 keys over 0..5200 ms, minimap extents `grid<<11 / tiles`, the message log (dialog and attention lines only, dedupe by mission and text, SMS ticker for pickups and area names), level-up refill and the `LEVELUP`/`EXPUP` sounds (not messages), HUD box A = ranged ammo, potion keys F3/F4, portrait = `CFileName`+`1`, minimap tile transform. i11/i12 settled: load never restores the VM (re-parse, `_des` only, `init{}` re-runs, stage value `+0x19A` guard), the fresh-save recipes for all 20 sections, section 3 from `.wor`/`.stg`, section 20 `+0x36` = current mission, section 11 index semantics; Go M12 parts 1-2 in b562670 and 39db2c1. The RTS command bar does not exist.
i29/i30 settled / new work (2026-12-11): [i29](i29-inventory-card.md) specifies the whole F1 inventory and combo page (one page toggle, `#M` = hovered icon, drag and click-carry, right-click use, LEARN/ADD). The [i30](i30-doc-gaps.md) doc-gap audit triaged the 618 uncited functions below `0x760000` and re-checked the weak `FACTS.md` lines: 26 confirmed (melee auto-target polarity, `^` token, `search_for_unit` arguments, stop-skid `STOP_CC` 0.3, `sys+0x151`, citizen flee order among them) and 19 earlier claims corrected (path turn is rate-limited, waypoint radius table, `RTS_MOVE_TO` height gate, type-2 tasks 11/12/14, Hermite camera tracks, MDA delta vectors, parent-space keys, `0x46A040` = workshop tick, minimap markers and fog, buy grid origins; see the corrections table of doc 10). New behaviour found with no Go counterpart: destructible structures, fog of war, melee auto-target, the `.txr` formatter and the items listed under A7-A15 (doc 10 Q2.31-Q2.34, Q3.28, Q3.29, Q4.30-Q4.37, Q5.9).
i28, i31..i39 settled (2026-12-11): [i28](i28-ui-fonts.md) found that the red text of the Go port is a DDS decode bug (44 of the 47 font sheets are A4R4G4B4 files with a malformed red mask) and lists every wrong `[H]` font. [i31](i31-gameplay-systems.md) fixed the item classes (GATE 1, OBSTACLE 2, HOUSE 3, WALL 4, BOX 10, KEG 18; the h3 HP offsets were right), the `.pro` level block, fog reveal slots, type-2 tasks 11/12/14, gates, garrison (no timers), workshop, barrack, selling and the detour angle (pi/2). [i32](i32-ui-screens.md) and [i37](i37-ui-remainder.md) settled the generic popup, help popups, save menu, level-up banner, victory and game over (one 50 ms state machine, one victory button), the debrief grade, options controls (464x52), loading ramps, HOLD / RESUME, the RTS 2-D layer and the `.txr` format mode. [i33](i33-string-features.md) and [i36](i36-small-functions.md) triaged the string-only features and 403 small functions (THROWI `DL` = distance limit, TRIGGER bits, script keyword nodes, debug prompt, hero interact searches, facility tick). [i34](i34-ai-mounted-physics.md) read the archer and siege handlers, the LARGE_WEAPON_PUSH seated branch, the side-on knock-back, the capped horse servo, the wall slide, collision shapes and the melee auto-target. [i35](i35-render-saves-audio.md) and [i39](i39-saves-render-leftovers.md) closed the screen fade (no damage tint exists), fog colour, particle quads, save sections 7/9/10/13, the unit task block pair (Q4.5), the environment stream player, dyngrass, selection indicators, morph and `.AM3` maths, lightning and the aux CONFIG bytes (Q1.16). [i38](i38-weak-facts-remainder.md) rechecked the last 40 weak FACTS lines: 27 confirmed, 11 refuted (node type 9 is `GOTO`, `exit` is type 10 and returns -1; team propagation; citizen follow; grass default; pause openers; F1 boxes; brief and workshop buttons; movie audio; missing minimap neighbours). Doc 10 gained 42 correction rows; Q1.4, Q1.16, Q2.8, Q2.11, Q2.22, Q2.33, Q3.11, Q3.17, Q3.25, Q4.5, Q4.37 and Q5.7 are resolved, Q4.31 is mostly resolved.
i40..i42 settled (2026-12-11): [i40](i40-gameplay-leftovers.md) closed Q2.32 (`,` and `.` are read only in RTS mode and on the 2-D map page) and Q3.29 (`CreatePlace` is a positional `.pla` record; `RECRUIT.RES` decoded), read the six type-2 task bodies and their attack chain `0x538340`, the reach test `0x49A010`, the garrison cadence (every world frame, one unit per place), the mounted links (a ridden horse copies the rider's heading), nation `+0x10` (a member counter that a death does not decrement), the throw-item and news gaps, the `LG_*` values (`GAMEPLAY.RES`, not `STD.SET`) with the bolt position, and the CRITICAL banner; it withdrew the i34 claim about `anim+0x50` (it is the loop flag; KNOCKDN is non-looping [C]). [i41](i41-ui-leftovers.md) read the strategic command page (a help browser with `/S`, `/T`, `/N`, `~` and `_red_` markup), workshop mode 2 (same as mode 1), and re-read credits, ending and main menu: the bad ending does show "Fin", several ending fades were mapped to the wrong widget by i22, the main menu has leave animations and the credits period is 16.02 s; it also closed the 56 skim-only functions of i36 (4 gaps: script delete of a unique item, minimap toggle key, THROW / THROWN, static-object glow) and found all 66 `[H]` markers of `internal/ui` stale. [i42](i42-tiny-functions.md) triaged 495 tiny functions: 24 rules kept (order pre-empt table `0x4BB3E0`, idle variants `IDLE2_CH` / `IDLE3_CH`, voice-slot tests, combo letter packing, mount gate) and 17 dead; `0x46A040` plays `RTS_SIEGE_008` unless `RTS_SIEGE_009` is sounding (i24 / i30a had the roles reversed). New residue rows: Q4.44, Q4.45, Q4.46; Go differences: Q4.47.
Wave 2 settled: the controller (Q2.20, Q2.15, Q2.30), arrow/ground/turn/footprint (Q2.21-Q2.23, Q3.25), AI families and think intervals (Q4.10-Q4.12), RTS camera/FOV/selection/orders (Q2.24/Q2.25, Q2.13), saves sections 6/8/12 and residue (Q3.22-Q3.24), AM2 effects and MDA (Q3.19/Q3.20), mount socket (none), Gryphon ring (inert), `^` pow, options widgets and Esc/pause (Q1.16/Q1.17, Q4.8/Q4.14), render passes (Q5.7/Q5.8, Q5.1 both paths).

## A. Go-side work (ranked list of every Go divergence found by i28, i31..i45)
Each line: Go file as the report names it, the fix, the report section. Doc 10 rows: Q4.42 (AI and rules), Q4.43 (UI), Q4.47 (i40..i42 differences), plus the older Go-gap rows named in the lines.
1. **DDS A4R4G4B4 mask** (`internal/format/image/dds.go:57-60, 182-212`): classify 16-bit sheets with flags 0x41 and alpha mask 0xF000 as A4R4G4B4 (red mask 0x0F00) instead of trusting the header masks; this removes all red text. i28 Q1, Q4. **Status: done 5d29ed7.**
2. **About 25 wrong `[H]` fonts** (`internal/ui/letter.go:51,64`, `gameover.go:97,100-104`, `victory.go:141,228-260`, `screens.go:100`, `menu.go:178,183`, `brief.go:140,166,180`, `quitfade.go:79`, `options.go:276,301`, `saveload.go:267-313`, `msglog.go:173`, `credits.go:112`): apply the i28 Q4 table (MBUT/SBUT buttons `Goudy12(18) black` with tint 0xFF003366 and no hover colour, result sentence `Goudy18(27) white`, page titles `Goudy_bold_18`, labels `Goudy12 Bold Black` with black tint). i28 Q4. **Status: done 5d29ed7.**
3. **Team order propagation** (`internal/ai/queue.go` `Issue`): keep `p4`, carry the issuer in its own field, issue to the leader too, make the order-12 skip test the current order only. i38 2.3. **Status: done 21253e1.**
4. **Order pre-empt gate** (`internal/ai/queue.go` pre-empts on priority alone): before a strictly higher-priority head replaces the running order, apply the per-order action-set table of `0x4BB3E0` (order 1 / 0x13 not in actions 0x1C, 0x49; order 2 not in 0x30, 0x32-0x34, 0x36, 0x38, 0x39; order 3 not airborne or clip done; 4, 5, 0x14, 0x15 likewise; 0x0A-0x12 by deadline); a hit cancels a running order 0x0C or 0x0F. i42 2.1. **Status: done 21253e1.**
5. **Citizen and cart follow** (`internal/ai/civil.go` `followUnit`, `citizenWander`): priority 5 plus clear-target belongs to `d >= 401`; below 401 order only when no target; cart timeout 5000; wander has no `p3` guard. i38 2.4. **Status: done 21253e1.**
6. **LARGE_WEAPON_PUSH inverted branch** (`internal/ai/push.go`): use the distance to the own slot; farther than REACH_DT dismisses the crew member and clears the queue; inside it clear the slot fields only when the engine is dead or gone; attach rules of `0x657670`. i34 1.4. **Status: done 21253e1.**
7. **`APPROACH_PLACE` timeout 3000** (`internal/ai/civil.go:158`, Go has 30000): also pass team flag `task_para(2)`; RETREAT uses team flag 1 and calls `0x656410` + `0x657610` before ending. i31 3. **Status: done 21253e1.**
8. **`RTS_MOVE_TO` height gate** (`internal/ai/civil.go:175`): end when `abs(trunc(p3 - z)) <= 30` and planar `dist2 <= r*r`; drop the "mangled gate" comment. i31 3, i34 1.8. **Status: done 21253e1.**
9. **Type-2 tasks 11/12/14, 0 and 1** (`internal/ai/dispatch.go` `type12Task`): 11/12/14 go to the shared handlers, task 0 to the engage arm `0x536390`, task 1 to its own handler. i31 3. **i40 1.1:** now covered in full by the next item. **Status: done 21253e1.**
10. **Type-2 own attack chain and bodies** (`internal/ai/dispatch.go` `type12Task`, `internal/ai/melee.go` `profileFor` and the TODO at `:215`, `ids.go`): no leader preamble for type 2; `attackLG` `0x538340` (DOWN_ATTACK, combos `A` / `AA` / `AAA` / `AAB` picked by `rand(14)`, 90 % SHIFT 3, ENERGY_ATTACK) instead of `attackLight`; per-task idle tails for tasks 1, 6, 10/18 and 19; circling targets the nearest in `range1`; `ang1 = 135` without a target. i40 1.1. **Status: done 21253e1.**
11. **`ScenarioIndex() == 0`, MARTINGOUGH** (`internal/engine/ai_play.go:534`): return the mission number so the mission 7 EP refill and rush branch can run. i34 1.5. **Status: done 21253e1.**
12. **Archer task differences** (`internal/ai/archer.go`, `dispatch.go`): one function per task row; no leader block for type 7; idle re-search with `fromLeader = 1`; DEFEND_PLACE filter "EP"; task 8 shoots unit and structure in one think; type 7 RTS_ATTACK_ITEM shoots without a roll; `World.Search` needs `fromLeader`, `place`, `ang1`, `ang2`. i34 1.1. **Status: partial dea36f5: item search returns 0; the unit search target rules of `0x54B480` (i44 Q2) are ported in 05fa942 (see item 53); `T` search, queue dedupe and the on-hit path are not.**
13. **Siege task differences** (`internal/ai/siege.go`): cannon without the prio -2 order; trebuchet has its own dispatch (no follow order, no TURN, no roll, 1600 / 3200, `ang1 = 90`); cannon task 19, tasks 13/17, trebuchet task 1, ram tasks 17/101 are stubs; `HasSlot != 0`; hit-action gate; autobow `+0x2D7 = 0`. i34 1.2. **Status: partial dea36f5: item search returns 0.**
14. **Attack-chance gate** (`internal/engine/ai_play.go` `onHit`): gate on the AI-run flag `+0x102`, not on "not hero with an AI row"; the 0x4000 path has no gate. i34 1.7. **Status: done 21253e1.**
15. **Action-id loop table and idle variants** (`internal/animation/actions.go` `LoopsByDefault`, `internal/engine/ai_play.go:650`, `internal/resources/gameplay.go`): replace the `[H]` name guess and the hand-passed flag with `LoopForAction(id)` / `BlendForAction(id, prev)` from the `0x4FF9F0` table (KNOCKDN stays non-looping, now [C]); idle start offset `rand(5) * 200` ms for non-hero units; load `IDLE2_CH` 0.2 and `IDLE3_CH` 0.4 and pick IDLE2 / IDLE3 / IDLE as 20 / 20 / 60 % on return to idle (also for a ridden mount). i40 3.1, i42 2.2. **Status: done e307d2a.**
16. **Path turn rate** (`internal/physics/movement.go`, `TurnRate 0`): rate per body shape with the AI move stall. i30b G2, i31 5.1. **Status: done 47a09cc (live AI movers use `TurnRateForShape` / `BodyTurn`; the hero ride path too).**
17. **Blocked-path detour** (`internal/physics/movement.go`, none today): wait counters `INIT_W_C` / `MAX_W_C`, heading travel +- (90 deg + rand(25) deg), phases 2/3 with rand(45), second leg from the last path node. i31 5.2. **Status: done 47a09cc (`internal/engine/path_block.go`: wait counters, detour, second leg on live AI movers).**
18. **Waypoint radius table** (`physics.Mover`, `aiRuntime.reach`): 15 / 75-30 / 150-30 by mounted, class 8 and distance class; task 15 last radius 15. i34 1.8. **Status: done 47a09cc (`physics.ReachRadii` used by the AI executors).**
19. **Wall slide** (`internal/physics/drive.go` `Displace`): slide along the blocking edge at `speed * |cos|`, then the fan; not x-only / y-only retries. i34 3.1. **Status: done 47a09cc (`MoveResult.SlideTurn` feeds the live movers and the ridden horse).**
20. **Side-on knock-back** (`internal/engine/combat_play.go` `knockBack`): add the +-90 degree branch and the byte-angle quantisation. i34 1.6. **Status: done aac35f0.**
21. **THROWI `DL` / `ZE`** (`internal/resources/gameplay.go` `ProjectileParams`, `internal/physics/projectile.go` `LaunchPoint`): `DL` is a planar distance limit with a removal sweep (arrows `effect0x10 * DL / 100`), `ZE` is not a launch offset; parse `MXD`, `MND`, `TR` as integers. i33 1. **Status: done 2d1395c: i43 shows `DL` is parsed and stored but inert (the sweep measures from a position that never moves), so projectiles end on a hit or `TL`; `ZE` is look-ahead only. The earlier hazard is closed.**
22. **Destructibles** (`builtins_units.go:1560-1565`, `builtins_m8b.go:698` hold HP only): item classes, level block, damage rules per class, fades (3333 / 5000 / 2000 ms), tower fire, BOX and KEG. i31 1, 4.6 (Q4.30). The reach test is settled: `ReachItem(att, item, mode)` per i40 1.2 (gates mode 1, OBSTACLE and BOX mode 0; the +-90 degree rays only for windows wider than +-90 degrees). **Status: done 47a09cc, 038db87: siege shot damage (`shot_hits.go`), interact key, AI GATE_OPEN, nav blockers (`structure/blockers.go`), per-level model swap and fades (`structure/visual.go`), tower fire and box and treasure contents (`world_objects.go`).**
23. **Fog of war** (state-only built-ins today): 200x200 mask rebuilt every frame, 1-based reveal slots, relation-status reveal, overlay, marker gating, territory ping; no script `enable_fog_of_war`. i31 2, i32 4.1-4.2 (Q4.32). **Status: done 5750b1b.**
24. **Gates, garrison, workshop, barrack, selling** (no Go counterpart): gate state machine and close blockers, spawner without timers, workshop confirm and fund modes, barrack pending list, sell price formula. i31 4 (Q4.34, Q4.35). **i40 2, i41 1.2, i42 2.3:** the spawner runs every world frame for every live place (`World.TickPlaces()` after the facility tick, before the territory ping and the script VM; one unit per place per frame, no timer); workshop mode 2 (wood) shares the mode 1 path with only the unit word and icon changed; the build-start voice is `RTS_SIEGE_008`, skipped while `RTS_SIEGE_009` is playing. **Status: done 47a09cc, 038db87: garrison hooks, place spawner tick, barrack, workshop and armory screens with the sell path, all reachable in play (`facility_play.go`, `facility_screens.go`).**
25. **Interact searches** (`engine/attention_hooks.go` cites only the hire gate): `nearestInFront` for talk (100), hire (200), free prisoner (100), `acceptTalk`, ladder and gate facing rules of `0x4D6320`. i36 3.1, 3.3, i34 3.5 (Q4.36). **Status: done 47a09cc (`interact_play.go`, `interact_search.go`: talk, hire, free prisoner, gates, ladders, mounting).**
26. **Script delete of a unique item, minimap toggle key** (`internal/gameplay/script/builtins_units.go:607` `deleteUnit`; no `MAP_BUTTON` reference in Go): deleting a unit of level > 3 runs the unique drop when no ground item of its unique type exists (mount deleted first); action 0x2D flips the minimap with cue `MAP_BUTTON`, ignored with Alt. THROW / THROWN (action 0x3A, event 0x10) is specified but has no known starter; low priority. i41 G1-G3. **Status: done 47a09cc: unique drop wired (`unique_drop.go`, `DropUnique`); minimap key is the zoom flip with `MAP_BUTTON`, ignored with Alt (`minimap_play.go`). Open: the THROW / THROWN starter (action 0x3A), unknown, low priority.**
27. **Recruit pool timer** (no 60000 ms regen in Go; `resources/world_assets.go` reads the key only): facility tick `pool++` every 60000 ms up to max, slot release, `PayKind` NORMAL / IRON / WOOD, 4 recruit rows. i36 3.2, 3.5. **Status: done 47a09cc, 038db87 (`recruit_pool.go`: 60000 ms regen, pay kinds, rows; ticked from `facility_play.go`).**
28. **Inventory and combo page** (`internal/ui/charcard.go` `cardModel`; `charcard.go:127` second button does not exist): i29 section 4 checklist, add-item `0x495F40`, ground drop `0x512830`, minimap-window gate. i29, i32 3 (Q4.33). **Status: done 47a09cc (`ground_drop.go`, `card_switch.go`); item pickup from the ground landed in 038db87 (`ground_pickup.go`); a6251ad reports picked-up weapons to the armory (`armoryAcquired`), 0e05266 uses the item radius for the pickup test and gives spawned units their equipment (`0x4F8550`), inventory icons at native size and the original tooltip layout.**
29. **Ending slideshow** (`internal/ui/ending.go:197, 243-264, 392, 471, 520`): the bad ending shows Fin (`C.Fade(1, 0.5)` on entering state 15, fade out from 4000 ms, done when C is 0; Go ends at once); fade mapping per widget: good3 no text fade, good4 picture 8750 / text 6750 (Go has them swapped), bad2 picture 18900 / text 23900, bad1 text rate 0.2, good7 sound on the first frame, bad3 idle zoom; good Fin fades when `A.Alpha == 0` with no 4000 ms hold; masks are drawn before the text and Fin, tinted black. i41 2.2. **Status: done b31336b.**
30. **Main menu leave animations** (`internal/ui/mainmenu.go:387, 402, 412-426`): do not return the action at the click; rows leave first, Load / Options fade Joan and the stripe and open the page over the decor, Credits and a difficulty choice run the intro cascade backwards, Quit waits for the rows; `MENU_SLIDE_OUT` belongs to the difficulty step, not to Cancel / Esc. i41 2.3. **Status: done b31336b.**
31. **Credits period and masks** (`internal/ui/credits.go:16-17, 36, 64, 76, 105, 112`): background period 16.021 s (fades at 13.25-16.27, 29.27-32.29, 45.29-48.31 s) instead of 13 s; scroll starts at 250 ms and a strip is hidden once it arrives; mask cross-fade through a second texture stage, no mask in the fades; title `goudy_bold_14`. i41 2.1. **Status: done b31336b.**
32. **Save menu geometry** (`internal/ui/saveload.go:12,22,51-63`): spinner at (116,236), eight buttons at y 712 (BACK 437 / 612, SAVE NEW 262, SAVE or LOAD 237, DELETE 437, CANCEL 637, CONFIRM 262, CANCEL 612), lift 52 px, no autosave protection. i32 2, i37 9. **Status: done b31336b (save-menu items missing there, later done 2b1de7d).**
33. **Brief buttons** (`internal/ui/brief.go:78-180`): drop the `[H]` tab selector; BACK (462,664), RESTART / LOAD / NEXT (162 / 412 / 662), 2D VIEW (387), HELP (537); rows use `box_p/c/f`; art at the rect origin. i38 2.8, i37 3. **Status: done b31336b.**
34. **Victory, debrief and game over** (`internal/ui/victory.go:28-262`, `gameover.go:11,12,54,78`): 50 ms 15-step sequence, ring sizes and alphas, one De-brief button, grade formula, rewards only as the objectives hover panel, no dim rectangle. i37 1, 2, 4. **i40 4:** the debrief percentage needs `Nation.Members` (`++` on assignment, `--` only for the old nation in `SetNation`, never on death or delete). **Status: done b31336b.**
35. **Options geometry** (`internal/ui/options.go:11,156,164,212,291`): 464x52 slider and spinner art, right-aligned labels at `x2 - 40`, title box on the top bar, bottom rows 212 / 437 / 662. i37 6. **Status: done b31336b.**
36. **Minimap border tile** (`internal/ui/minimap_draw.go:80,152`): draw the border record for a missing neighbour; neighbour order left, up, down, right, diagonals; `z<n>b` replaces the hero tile, no background tiling. i38 3.3, i37 11.3. **Status: done b31336b.**
37. **Level-up banner and SMS** (`internal/ui/levelbanner.go:18-124`, `sms.go:44`): 300 ms swaps, table `MGEXP`, digit sprites `L<d>_<n>` at 80 px pitch; `QLC_BAR` from `QSAVE`. i32 2. **Status: done b31336b.**
38. **HUD HOLD / RESUME and buy screen** (`internal/ui/hud.go:69,70`, `buy.go:12,30,36,158`): always draw for non-controlled strip heroes, art by hold state; only `o_out` closes; drag and drop; detail text is the hover tooltip. i37 7, 8, i32 2. **i40 6.2:** the CRITICAL banner (no Go counterpart): sprite `CA` with `GLOW01..03`, layer 10 except `GLOW02` on layer 2, started on combo completion; do not port `CK` / `CF`. **Status: done 47a09cc (`hud_hold.go`: HOLD click and voice cue), 038db87 (`critical_armer.go`: CRITICAL banner armer, `CA` only).**
39. **RTS 2-D layer** (`internal/ui/rtscmd.go:16,39,111,135,143`): cursor hot spots, attack family by unit type id, 1 px white outline drag box, no read-out. i37 10. **Status: done 2b1de7d.**
40. **Loading ramps** (`internal/ui/loading.go:15,118,153`): alpha ramps per phase, cropped bar background, no kind-2 transition. i37 5; percentage formula i36 3.8. **Status: done 2b1de7d; e500a08 crops the phase 4 bar as the original does (`0x75974A`), so it no longer shows full before resetting.**
41. **`.txr` formatter** (`internal/ui/text.go:119`): `%N,Md` is a format mode (1 grouped, 2 `$`, 3 `%`, 4 plain), `(n)` negatives, `z`, `q`, `?`, `j`, `p`, roman `r`, `f`. i35 5, i37 11.4 (Q3.28). **Status: done aac35f0.**
42. **Popup, help and strategic screens** (`internal/ui/menu.go:87` and missing pages): generic popup auto size and absolute button x, siege and workshop help popups, strategic page input. i32 1, i37 12 (Q4.26). **i41 1.1, 1.3:** the strategic page is page 8 of the objective menu: 16 titles (10 visible), popup 611x468, title `Goudy_bold_20`, body from `DES\strategic_<n>.txt` with per-line fonts `/S` `goudy_bold_14`, `/T` `goudy_12`, `/N` `goudy_italic_12`, `~` blank line, key-name substitution for actions 0x17 and 0x30..0x33, pictures `ST<n>_<k>`; `internal/ui/text.go` needs the `_text_` red highlight (255,51,51) of the wrapped draw. **Status: done 47a09cc (strategic page, siege and workshop help popups, `_text_` red markup, `brief_nav.go`); CRITICAL banner see item 38.**
43. **Stale `[H]` markers** (`internal/ui/*.go`, 66 comment lines in `buy.go`, `brief.go`, `charcard.go`, `hud.go`, `gameover.go`, `letter.go`, `loading.go`, `mainmenu.go`, `levelbanner.go`, `menu.go`, `minimap_draw.go`, `options.go`, `rtscmd.go`, `saveload.go`, `sms.go`, `text.go`, `screens.go`, `victory.go`): every one is settled by i28, i29, i32 or i37; delete each marker as its item above is applied (the only [S] left is the x of `LEVELn`). i41 section 3. **Status: done 5d29ed7.**
44. **Save item and facility tables** (`internal/savecompat/items.go` `DefaultItemExtraSizes`, `facilities.go` `DefaultFacilityWriters`): add item classes 13 (0x45), 14 (0x0C), 18 (size 0 with prefix) and facilities 3 and 16; unknown classes fall back to base only; zero the stale offsets; typed gate / wall accessors. i39 1.1, 1.2. **i40 5.1, 5.2:** `savecompat.ThrowItem` gets `Finished()` (`+0x24`), `HitTarget()` (`+0x26`, a recno) and `ImpactPosted()` (`+0x6A`); `NewsSnapshot` name is `[21]byte` at `+0x2C`. **Status: done e307d2a.**
45. **Horse servo and stop** (`internal/physics/mounted.go`; `physics.FellTimerMs`): add `HorseServo` (re-aim plus constant accel, friction-limited), instant stop for walk / back, use the `rules` fell timer. i34 2.1, 2.2, 2.5, i38 2.2. **i40 3.2, i42:** a ridden horse copies the rider's body heading every tick (no turner of its own; a refused horse rotation reverts the rider); mount gate by rider class (class 2 needs mount `+0x173`, class 3 `+0x17B`). **Status: done 47a09cc, 038db87 (`ride_play.go` uses `HorseServo`, `mount_play.go` mount and dismount with the class gate).**
46. **Grass model** (`internal/world/grass.go`): replace with the 3x3-cell patch system, texture vote, wind spring and distance alpha. i39 2.1. **Status: done 038db87 (`internal/world/grass.go` patch system, `engine/world_grass.go`).**
47. **Cloud scroll** (`internal/rendering/scene.go` `CloudScrollSpeed = 0.01`): use the `texteff.res` V shifts -0.018 and -0.012 per second; `CL_SPD` is dead. i39 2.5. **Status: done aac35f0.**
48. **Melee auto-target and projectile shapes** (`internal/world/collision.go`, hero control): apply rules of `0x433F40` / `0x434080`; projectile hits against Cylinder and `Box3d` shapes. i34 4, 3.6 (Q2.34). **Status: done 47a09cc (`auto_target.go`, `shot_hits.go`, `physics/shape.go`).**
49. **Quit fade and CONFIG aux fields** (`internal/ui/quitfade.go`, `config.go`): accumulate `dt / 1000 * 6` instead of 166 ms, single black frames; name `+0x37`, `+0x40`, `+0x7E`, `+0x92`, `+0x96` and honour the texture folder order. i39 2.9, 1.6. **Status: done 47a09cc (`quitfade.go` rate 6 per second; CONFIG offsets `+0x37 +0x40 +0x7E +0x92 +0x96` in `savecompat/config.go`, texture folder order in `engine/textureq.go`).**
50. **Data tables and comments** (`internal/resources/banks.go`, `internal/format/mesh/mda.go`, `internal/format/script/parser.go`, `internal/ui/dialog.go:139`): missing item `.pro` flags, weapon-class name table, V3/V4 comment, unused script keywords, red speech flag `entry+0x335`. i33 3, 6, i36 3.11, i39 2.4, i28 Q4. **i40 6.1, 7.2, i42:** `HasAntiPortal` / `AntiPortalPercentage` are dead (ignore and comment); `internal/resources/world_assets.go:316` must convert `HD` and `PARKING_DIR` from degrees, compare `PLACE_SCALE` case-insensitively with four kinds and map `KINGDOM:UNKNOWN` to nation 0; anim-group sound columns starting `TS_` store -99; light keyword `RANDOM_ATTENUATION`. **Status: done e307d2a.**
51. **Render fidelity** (partial): particles, selection rings and lightning bolts are wired and confirmed by capture (i47; `internal/rendering/particle_sim.go`, `particle_system.go`, `internal/engine/particles*.go`, `render_select.go`, `render_lightning.go`). Done now as well: footstep dust, weapon slots 2/3, sector fade, camera translucency, light flicker (wired, but the stages have no point lights so it is not visible) and the grass morph (unit test only). Done in i49: unit ghosts, morph flags, crossbow bolt in hand, gamma on the front end. Done in i50 to i54: RTS camera translucency `0x452D20` and the static-object lantern glow `0x49C710` (2db8d3a; the item.res key is `HasLight2d` / `Light2dRange` / `X` / `Y` / `Z`), movies gamma-ramped (i54, eca8426). Still open: splash and ripple (they never fire in shipped data), bow arrow in-hand placement unchecked; the lens flare is already ported. i35 2.6, 2.7, i39 2.2-2.8, i40 5.3, 5.4, i41 G4, i47, i48, i49, i50, i54.
52. **Small nits** (`internal/ai/civil.go` `citizenIdle`): subtract in float64 before `atan`; environment stream intervals (Q1.22, i35 4.1); attention dismiss and reflow (i36 3.4); linked-unit action mirror (i36 3.10; the linked-unit mirror `0x459970` runs at every AI action start since a6251ad, but is not hooked for the hero). **i42 (not yet checked against Go):** quick-save notice 3000 ms, max EP raise-by-delta, scenario unit list cap 31, save list sort by file time, friendly filter `F` (relation > 3), order cancel bodies for orders 13 and 0x16. **Status: open (linked-unit mirror done for AI units only, a6251ad).**
53. **Enemy search target rules** (`internal/engine/ai_search.go`): the search writes `+0x2D7` itself: a failed 96% keep clears the target (one draw), the scan uses a shrinking 3-D distance gate in record order, a final 51% roll stores the best candidate. i44 Q2. **Status: done 05fa942** (test expectations updated with the report section cited). Done in i48: `T` search, queue dedupe and the on-hit path. The i44 note on class-0 candidates at `r >= 400` was corrected on 2026-12-12: they are auto-taken as the first candidate, so check `ai_search.go` does not skip them.
54. **Camera boom collision and bow aim mode** (`internal/engine/camera_collide.go`, `bow_aim.go`): boom collides with terrain, props and structures (`0x424010`), pitch-up refused under the terrain (`0x431790`), first-person bow aim with crosshair, movement, draw timing and ammo. i45. **Status: done 0e05266.**
55. **Settled guesses, i50 fixes** (`internal/engine/*`, `internal/ui/*`; [i50](i50-guesses-settled.md)): rules the first guess audit found wrong or confirmed, plus RTS camera translucency `0x452D20` and the lantern glow `0x49C710`. **Status: done 2db8d3a.**
56. **Settled guesses, i51 fixes** (search gates, prisoners, siege hits, item search `0x503680`, approach-place rules; [i51](i51-guesses-settled-2.md)). **Status: done 5d23479.** Correction from i54: the script's place (arg 4) of the garrison call is never read by `0x654D70`.
57. **Settled guesses, i52 and i53 fixes** (remaining settled rules, unit tracks, the long S2L1 camera track, minimap neighbour tiles, siege aim, box fade, collision scale, default game clock; [i52](i52-guesses-settled-3.md), [i53](i53-guesses-settled-4.md)). **Status: done 5bd8f96.** Corrections from i54: the siege aim subtracts the heading once, and `0x6FFD90` is the HUD portrait picker.
58. **i54 leftover rules** ([i54](i54-leftover-rules.md); tranche W1, eca8426): sell price with 24-bit x87 rounding and no `maxQty` guard, item 0 drops, box content and NeedKey, projectile sound stop, RTS cursor attack class, fog quad and rect winding, speech morph weights, garrison order template and barrack tick, treasure and unique rolls on the gameplay stream `0xA45FA8`, movies under the gamma ramp, structure clip lengths, unit track A* tie keys, env loop rows, enemy-search alive tests. **Status: done.** Not applied: UI slides and the combo widget (see Open after playtest).
59. **i55 open rules** ([i55](i55-open-rules.md)): enemy-search same-building rule as a walk-mesh room label (`NavMesh.RecomputeRooms`, applied in the keep pass and the scan's common loop), mount gate from unit.res HorseRiding / ElephantRiding with no dead-mount test plus the 10 s corpse deletion, FindPolygon query box and nav tree centroid comparator, NearestPolygon with blocked polygons, window close as the quit-to-Windows fade with no confirm, grass tilt about local Y, IsSmo model particles, looping-clip emitters stepped by the actor draw, count-timer gates, and 14 WRONG rows of the guess sweep (item scale from the .stg, 'S' needs `TRIGGER_STONE_ATTACK`, `0x67FAF0` ascending draw, hit-script fallback removed, particle terrain checks on the unit's own body). **Status: done (tranches X2 to X4).**
60. **i56 guess sweep 2, search line of sight, pause, RTS right-click kinds** ([i56](i56-guess-sweep-2.md)): 16 WRONG rows: quit fade also for credits (`frontend.go:77`; movies and loading unchecked) and the quit tail closes the armory and `0x6F7E90` (`frontend.go:428`); shooter aim uses the bow node origin (`ai_shoot.go:41`); bow range mode end paths (`bow_aim.go:444`); keg blast only hits TRIGGER_EXPLOSIVE_KEG_ATTACK types with the cylinder or box test and the equipment factor (`destructible.go:128`); both facility openers run (`facility_screens.go:26`); dismount action 0x51 / 0x52 (`mount_play.go:201`); unknown gate clip plays nothing (`world_objects.go:527`); SMS and type +0x18 are MessageName (`builtins_units.go:68, 1821`); particle slots LIFO (`particle_sim.go:185`); `+0x7B` = 2 for every category 0xB item (`fresh_entities.go:90`, keep the observed default); brief pages 5 and 9 (`brief.go:59`); combo thumb and empty rows (`combo.go:134, 141`); item targets re-aimed (`shot_aim.go:40`); carry-over refill adds the equipment bonus to current HP/EP only (`carry_over.go:177`). New work: search LOS 0x560D80 over anti-portal quads (`.POR` corners reordered 0, 1, 3, 2, plus sector origin; `format/level.ParsePOR`, `resources.LoadPOR`) and gate quads from the walk polygon under the gate, test 0x530F20, eye height `ftol(type +0x109 * 0.8)` (applies to the AI search, the script search, the battle-music search and `audio_play.go:154`); one pause gate `speed == 0 || closing` around world, particle, camera, physics and script updates while UI, quit fade, music director, sound reaper, input and the real-time play counter keep running, movement input tests the running flag, `pause_script` must not freeze the world; RTS right-click kinds 0xB (talk event, not a switch), 6 (siege crew), 8 (follow), 9, 7 with the test order 0xB, 1, 6, 8, 9, 7 (h4-rts 3.4 corrected); party table 0x9F861C is static (`mission_script.go:118`, `card_switch.go:19` keep `heroTypeCodes`); `0x50D550` polarity inverted in i36; i8 `+0x16F` blob is 0x3B bytes; mission-start command points = profile `P+0x40`. Seven rows NOT JUDGED (ping scale, options arrows and spinner, save/load spinner and naming draw, `particle_sim.go:73`). **Status: done (tranches X2 to X4).**

Carried over (not from these reports): M8b scenario integration gaps (Q4.27, [S08 §9](../subsystems/S08-scenario-scripting.md#9-go-status)); live consumers of script state (pause in world handlers is specified in i56 Q5); hero combo scaling and equipment (Q4.19-Q4.23); engine wiring of mounted paths, jump state, pad polling and RTS exit animation; audio inputs for footsteps, rain, city and church (Q1.18); fresh-save fidelity and the manual load proof (Q3.26, Q3.27); level-up skill unlock and MESSAGE refusals (Q4.29); Hermite camera tracks and translucent occluders (Q2.34).

## Playtest faults fixed
Each line: fault, root cause, commit.
- Scripted FOLLOW_UNIT followed the wrong record (enemies ran away, companions did not follow): `give_task` stored its priority argument as the first task parameter; arguments now decode as priority, p1..p3, timeout with the validator `0x527F10` and the team member loop. e500a08.
- Idle units stayed idle when struck and units did not think while busy; type-3 follow `0x5392D0` was missing. Added. e500a08.
- Most placed objects were not drawn (mission 1: 11 of 762): the static bake loaded object files without the item root and never read the `.pro` model; props now resolve through the `.pro` model. e500a08.
- Animated props such as tents were not drawn: drawn live now. e500a08.
- Loading bar showed full before resetting: drawn uncropped in phase 4; now cropped as in the original (`0x75974A`). e500a08.
- Slow frames: several poses per unit per frame, fresh buffers for fog, grass, actor lists and sampling, uncached GL uniforms, repeated bone uploads; one pose per unit, reused buffers, cached uniforms. e500a08.
- 968 draw calls per frame in mission 1 and costly posing of off-screen units: no frustum culling; units, structures, grass and static planes are culled, units before posing (243 calls). 05fa942.
- Stutter when HUD atlases and weapon models were first read from disk during play: loaded at mission load. 05fa942.
- Off-screen draws changed on-screen unit pixels: bone buffer not orphaned before re-upload. 05fa942.
- Enemies kept stale or wrong targets: the enemy search did not write the target itself as the original does (`0x54B480`, i44). 05fa942.
- Swing stuck and later clicks ignored: a finished attack clip was replaced by idle before the combat tick; short mouse taps are now latched. 0e05266.
- Combo steps ran without their skill, guard replayed instead of playing once and holding, units showed weapons of every mode (now only the current mode, `0x52B970`), a killed walker kept walking (now stops and falls). 0e05266.
- Ground pickup used the wrong radius: now the item radius. 0e05266.
- Camera clipped through terrain, props and structures: no boom collision and no pitch-up refusal under the terrain (`0x424010`, `0x431790`). 0e05266.
- No bow aim mode: first-person aim, crosshair, movement, draw timing and ammo added (i45). 0e05266.
- Missions lit as night: the stage file was used instead of the world `.day` file. 0e05266.
- Terrain wrong: texture and sector indices were 0-based (1-based in the original), blend alpha inverted, sector maps not loaded, UVs off. 0e05266.
- Simulation jitter: raw frame deltas fed the simulation; they are averaged now (a guess, see Open after playtest). 0e05266.
- Inventory icons scaled, tooltips laid out differently, spawned units without equipment (`0x4F8550`), dialogue lines advanced by a click that also reached play, minimap marker fixed to north. 0e05266.
- Menu silent: audio device now opens for the menu, with music and click cues. 0e05266.
- Battle music used the wrong filter and range and decoded on the main thread: original search filter and range, background decode. 0e05266.
- Looping arrow flight sound kept playing after the arrow was removed. 0e05266.

## Open after playtest
- Done (i46): dialogue camera glide to the saved pose (`0x6CC6A0`, end of cut scene) is read and ported; the port always hands back to the follow camera [H].
- Done (i46): game clock runs at 0.4 min/s from the start date (`set_game_start_date`); a mission at 720 shows Normal_12 until 900 (settled).
- Done (i46): special-attack gates (`0x500D40`, `0x50D4B0`, `0x50D320`, `0x50D3D0`) read; the light-key rush stays ungated as in the original. AAAA question answered: it is learned at creation, so it is open at the start in the original.
- Done (i48): per-unit saved skill table (`unit+0x1AA`), filled at creation for every unit and saved per unit.
- Done (i48): enemy search `T`, queue dedupe and the on-hit path.
- Done (i48): hero linked-unit mirror (`0x459970`); the argument is the action id, and shipped data links only cart drivers, so it is a no-op for the hero.
- Done (i48): unique re-roll (`0x472740`).
- Done (i48): save list sort uses the header FILETIME (entry `+0x108`, comparator `0x477BD0`).
- Done (i48): shot swap `0x7C7AB0`.
- Done (i48): battle music line of sight is the search's own test.
- Done (i48): `fd_bread_meat` is neither a DROPITEM list nor an item, so the original box drops nothing; the port matches.
- Done (i47 additions): particle randomness is drawn from the gameplay stream `0xA45FA8`; the lightning gamma flash is a gamma ramp (`0x602CD0`).
- Done (i49): unit ghosts (horse drop alpha 0xAA, `0x48B460` action 0x4E and `0x5174E0`; `internal/engine/unit_ghost.go`).
- Done (i49): morph flags (MORPH rows of STD.SET, `0x42F210` copy; `render_morph.go`).
- Done (i49): crossbow bolt in hand (`0x7C7AB0` cases 0x30 / 0x32, bone tag 3, `SetLevel(3)`).
- Done (i49): shop unique check (`0x4697C0`, `0x4699F0`; `shopSkipsUnique` in `screens.go`).
- Done (i49): gamma ramp on the front end (`0x602CD0` applies to every presented frame).
- Done (i49): save list tie order (`0x7B2D55` qsort replicated as `msvcQsort`; three ties come out B C A).
- Open (guess): frame pacer. The original feeds the raw whole-ms frame delta with no vsync (`0x499960`, PresentationInterval IMMEDIATE). The port keeps a pacer that smooths vsync timing only; with vsync off it feeds raw dt. That pacer is port-side and remains a guess [H].
- Done (i50): RTS camera translucency `0x452D20` (2db8d3a).
- Done (i50): static object lantern glow `0x49C710` (key `HasLight2d`, white with alpha = trunc(fade * 255); 2db8d3a).
- Done (i54): movies are gamma-ramped; they draw on the same D3D device, so the ramp `0x602CD0` applies.
- Done (i54): treasure and unique drop rolls use the gameplay stream `0xA45FA8`; the port's private stream is gone.
- Done (i53, i54): box fade settled: only OpenWithInteract boxes fade (`0x48BA70`); broken boxes are deleted when the clip ends and are not re-rolled.
- Done (i50 to i54): save and search leftovers: default game clock and weather seed (i52, i53), enemy-search alive tests and unit tracks (i52 to i54), sell price, speech morph weights, fog quad winding, garrison templates, env loop rows (i54).
- Open: UI slide timings are not applied (armory, barrack, workshop at 3500 px/s; the panels have no per-widget slide offset; i54).
- Open: combo-page rows are not applied (the combo widget geometry is known, the widget is not ported; i54).
- Done (i55 Q1, applied in Go): the same-building rule of the enemy search (`0x54B480` l.318-340) is a walk-mesh connected-component label (`0x675660`); the port needs a room label on `NavMesh` recomputed after every polygon state write.
- Done (i55 Q2, applied in Go): mount dead gate: no HP test exists on the mount path, a dead horse can be mounted and the horse of a dead rider stays taken until the rider is deleted 10 s after death; the corpse deletion cycle must exist in the port.
- Done (i55 Q6, applied in Go): scenario count timers (`0xA59171/75/79`) are incremented by `0x4CD5D0` only while the world runs, the game is not paused, no cut scene runs and the mission is open (was UNDECIDABLE in i52).
- Done (i56 Q2, applied in Go): the search line of sight is the anti-portal quads of the step `.POR` file plus the gate quads, tested by 0x530F20 with eye height `ftol(type +0x109 * 0.8)`; the port's `rt.los` stand-in needs these obstacles.
- Done (i56 Q5, applied in Go): pause handlers: one gate `speed != 0 && !closing` around the world block, projectiles, events, facilities, garrison, territory, script VM, dialogs, particles, lightning, camera and physics; UI blocks, quit fade, music director, sound reaper, input and the real-time play counter keep running; `pause_script` is only a VM deadline.
- Done (i56 Q4, applied in Go): RTS right-click kinds: 0xB talk event, 6 siege crew, 8 follow, 9 no order, 7 squad join, tested in the order 0xB, 1, 6, 8, 9, 7 (earlier h4-rts 3.4 wrong for 6 and 0xB).
- Open (i56, 6 UNDECIDABLE rows): matrix_inverse singular case (DLL export), mission-preview bow palette, select-ring attach frame, hand-slot warm-up, lightning `+0x1C` start value, card `+0x370`; each needs a capture, a watchpoint or a DLL disassembly.
- Open: bow arrow in-hand placement is unchecked against the original (i48 6 hand model, i49 3, i54): there is no shot driver for captures.
- Open: x87 24-bit precision mode is unverified (the sell price rounds every step to float32; the port assumes the original runs at 24 bit).
- Open: 27 UNDECIDABLE rows of i50 to i53 need a running original, a capture or a data read (i50 2, i51 18, i52 6, i53 1; 3 of them wait on data only), plus the three i54 not-settled items above.

## B. Ghidra leftovers (only what is still open)
1. **Mounted and AI residue (Q2.35, Q4.44):** horse steady speeds (derived, RT capture), scheme 3 target angle, `unit+0x2D7`, `0x42D690`; the place helpers `0x6547A0`, `0x6547E0`, `0x653F30` and the segment helper `0x664C60` (called, not opened); the variable key id at `0x430480:96`.
2. **Gameplay residue (Q4.38, Q4.31 remainder, Q4.44):** SWITCH and PATH item classes, the `__ftol` target of `0x4BB950`, relation status 4, `0x432B90`, `0x594360`, wall `+0xE4`, `0x46CA50`; whether a loaded save resets nation `+0x10`; `RECRUIT.RES` row numbers; `0x596DB0(DAT_00A4860C)` on activation.
3. **UI residue (Q4.39, Q4.45, Q4.9, Q4.13, Q4.25):** upgrade (dead), kill, intro and military balance (stub) closed by i55 Q4; `%N?` / `%Nq` / `%Nj` order, reward text alignment, main menu widget 2, `LEVELn` x, overhead name colours, dialog gate `DAT_00A5D38B`, six minimap edge constants, goal counter tint, dialog `entry+0x335`; starter of action 0x3A, item `+0x10A`, unit `+0x114`, the `ST<n>_<k>` sprite set, other callers of the `0x626320` highlight flag.
4. **Save residue (Q3.30):** item classes 4, 13, 14, 18 and facilities 3, 16 are from code only (no sample save); throw-item `+0x56..+0x65` "unused" is [S]; the widget-less CONFIG bytes.
5. **Render residue (Q5.10):** merged decoration actor, speech-script source (gust cos/sin, grass tilt axis, the three `0x5AE590` callers and height fog are closed by i55 Q5); the slash trail "combine 1" literal.
6. **Audit residue (Q4.40, Q4.41, Q4.46):** reachability of the Seven Kingdoms legacy functions, minimap order mouse-button gate, draw-order sentence of h7 5.2, widget labels tied by call order; from i42: `unit+0x217`, the consumer of the -99 sound id, owners of the 13 / 8 / 2 point lists, the two qsort sites of `0x44F6B0`, shop facility in shipped stages, built-in cases 0xF8 / 0xF9.
7. **Runtime checks:** ambience listen test (Q1.22), Go-written save in the original (Q3.27), credits mask blend and the frame after the ending Fin fade-in (Q4.45).

## C. Not worth closing, and confirmed dead code
Q1.3 (`fastflip.sys`) and Q5.6 (bone palette fallback). [i20](i20-platform-save-open-questions.md) covers the released resource library comparison, launcher V3D setup and the `S3L1_2.PLN` coordinate mismatch.

Confirmed dead in the original (do not port):
- Flock system (`flocksys.cpp`, `0x46E6B0`, `0x46E610`, `0x420890`): no call, jump or pointer; no data file with `NUMFLOCK`. i33 5.
- Diplomacy and reputation text (`0x4E0030..0x4E0EF0`, `0x480FF0-0x4E3F00` Seven Kingdoms heritage): linked but never produced [S]. i33 8.4, i36 1.
- Script nodes `ID`, `RESET`, `GOTO`, `SPEAKER`, `UNIT`, `OBJECT`, `CHOICE`, `EVENTSYSTEM`: parsed by the executable, used by none of the 353 shipped scripts. i33 3, i38 2.1.
- Triggers `TRIGGER_FADEIN`, `TRIGGER_FADEOUT`, `TRIGGER_FOG`, stage `GATE` and `PLAY_SOUND`: no shipped data file uses them. i33 2.
- `0x4A9D40` (restaurant-game music names); `FADE_DUR`, `FADE_OUT`, `CL_SPD`, `CL_MND`, `CL_MXD` (write-only keys); loading kind 2 (no writer); victory buttons `VICT 2..5`; buy `c_out`; auto-target trigger 0x49; news kinds 5, 6, 7, 12, 13. i33 8.3, i35 2.2, i39 2.5, i37 1, 5, 8, i34 4, i39 1.4.
- Item `.pro` keys `HasAntiPortal` (`T+0x1E2`) and `AntiPortalPercentage` (`T+0x1E5`): stored by the loader, no reader in the image (linear sweep). i40 6.1.
- Nation `+0x10` is not a live strength system: one writer (set-nation `0x509250`) and one reader (debrief `0x72A620`); death and delete never touch it. Port only the counter for the debrief. i40 4.
- CRITICAL banner variants `CK` / `CKGLOW0n` and `CF` / `CFGLOW0n` (only `CA` is started); throw-item bytes `+0x56..+0x65`; news bytes `+0x20..+0x2B`. i40 5, 6.2.
- Tiny unreferenced functions: `0x416D10`, `0x45AD00`, `0x4CF8C0`, `0x4C6620`, `0x4DA3C0`, `0x48ED60`, `0x48EDF0`, `0x4B4F70`, `0x46EF50`, `0x4CFFA0`, `0x4D9DC0`, `0x707230`, `0x4715A0`, `0x428A20`, flock helpers `0x421BA0`, `0x422BD0`, `0x422C30`; from the i36 skim list `0x427BE0`, `0x428910`, `0x4978F0`, `0x49C970`. i42 4, i41 4.

## Guesses in Go code
Every `[H]` marker in `internal/**/*.go` that marks a guessed value or rule (175 entries; two markers that only quote the doc tag convention, `internal/ui/screens.go:9` and `internal/audio/system.go:6`, are skipped). Each line: file:line, the guessed value or rule as the comment states it, and what would settle it. "Ghidra" names addresses taken from the comment block; "runtime capture" means the comment names none, so the original has to be read further or captured at run time. Regenerated 2026-12-12 against the working tree after 5bd8f96 (i50 to i54 changes included). Regenerate with `grep -rn "\[H\]" internal/ --include=*.go`.

Settled by i50 to i54: 111 markers (286 before, 175 now). i56 judged 51 more marker lines (9 CONFIRMED, 16 WRONG, 6 UNDECIDABLE, 13 PORT, 7 NOT JUDGED; applied in Go; 61 [H] and 96 [PORT] markers now) and re-judged `carry_over.go:177` (WRONG) and `hero_t5.go:145` (PORT stands); rows with an `| i56:` tag below carry its verdict. Rows i56 judged that this list no longer shows (`frontend.go:428` CONFIRMED, `frontend.go:77` WRONG, `play.go:462` CONFIRMED, `destructible.go:127/128` PORT / WRONG, `savegame.go:135` PORT, `shot_aim.go:40` WRONG for the item half, `carry_over.go:177`, `hero_t5.go:145`) are covered by item 60.

### internal/animation
- `internal/animation/morph.go:212`: without a track would read before a null array. [H] 0 here. | runtime capture
- `internal/animation/rebase.go:141`: singular matrix returns identity. [H] the DLL's singular-case result. | runtime capture | i56: UNDECIDABLE, matrix_inverse lives in v3d_87.dll; disassemble its export
- `internal/animation/rebase.go:251`: original; [H] here both ends are key 0. | runtime capture | i56: PORT, the original reads past the array

### internal/audio
- `internal/audio/music.go:300`: [H] The original starts the row drawn on the update the fade ends; the | runtime capture

### internal/audio/movie
- `internal/audio/movie/player.go:26`: output queue does not run dry between frames [H]. | runtime capture

### internal/engine
- `internal/engine/ai_exec_t3.go:384`: 0x505DD0 the original still issues after it [H]. | Ghidra 0x4BDF90, 0x41B3F0, 0x60D5F0, 0x44A660, 0x45E620, 0x4C2540, 0x4FA0F0, 0x43DA10, 0x4C24B0, 0x448870, 0x505DD0
- `internal/engine/ai_play.go:376`: recno order as a stand-in for the grid order [H], and a final 51% roll | Ghidra 0x54B480
- `internal/engine/ai_play.go:439`: priority are assumed [H]. | runtime capture
- `internal/engine/ai_play.go:751`: held while the shot chain runs [H] | runtime capture
- `internal/engine/ai_play.go:800`: end. A unit lacking the variant row plays plain IDLE [H]. | Ghidra 0x508B90, 0x429EC0, 0x4FF9F0
- `internal/engine/ai_play.go:1067`: action leaving 0x1A, and the DOWN clip is not played [H]. | Ghidra 0x52DAA0
- `internal/engine/ai_play.go:1081`: the unit's shift speed (JUMP_B twice that [H]). | Ghidra 0x4BF780
- `internal/engine/ai_play.go:1385`: think happens inside the give_task call once 1 + interval < clock. [H] A | Ghidra 0x527FB0, 0x528300, 0x49D810
- `internal/engine/ai_search.go:148`: model; it is not applied [H]. | Ghidra 0x54B480, 0x432B90, 0x54C056 | i55 Q1: rule [C], port it
- `internal/engine/ai_search.go:166`: (no body building/room data) [H]. | Ghidra 0x54B480 | i55 Q1: rule [C], port it
- `internal/engine/ai_search.go:192`: ascending stands in for the grid cell / body list order of 0x5EF610 [H]. | Ghidra 0x5EF610
- `internal/engine/ai_search.go:264`: 'S': class 8 with type mask 0x40 (not modelled [H]) and LOS. | runtime capture
- `internal/engine/ai_search.go:537`: ItemSize is short(item type +0x24): not loaded [H], 0. | runtime capture
- `internal/engine/ai_shoot.go:39`: [H]. A missing clip in the chain is skipped to the next step [H]; a unit | Ghidra 0x4BD090, 0x508AB0, 0x505960, 0x5059B0, 0x501190, 0x7C7AB0, 0x4EA700, 0x431480
- `internal/engine/ai_shoot.go:41`: test uses the direction from the unit's position, not the hand point [H]. | Ghidra 0x4BD090, 0x508AB0, 0x505960, 0x5059B0, 0x501190, 0x7C7AB0, 0x4EA700, 0x431480 | i56: WRONG, use the bow node world origin (0x7C7AB0 case 0x32), not the unit position
- `internal/engine/audio_play.go:96`: pitch sign convention [H] | runtime capture
- `internal/engine/audio_play.go:123`: load and play nothing. [H] The headless front end has no menu-track | Ghidra 0x4E6FE0
- `internal/engine/audio_play.go:196`: ray is clear and the result is unchanged [H]. The candidate filter is the | Ghidra 0x5094D0, 0x4E6FE0, 0x54B480, 0x560D80
- `internal/engine/audio_play.go:259`: terrain texture of the grid cell (the first of the GRI texture pair). [H] | Ghidra 0x50DB80, 0x41BF10
- `internal/engine/audio_play.go:335`: that contains the hero, so the lowest containing recno wins. [H] the 4000 | Ghidra 0x509590, 0x4E4BB0 | i56: CONFIRMED, heroPlace needs no throttle (the 4000 ms stamp gates only the enter/leave messages)
- `internal/engine/bow_aim.go:353`: [H] the original re-stamps to now; this keeps 2 ms == 33 ms | runtime capture
- `internal/engine/bow_aim.go:416`: runs). [H] J (0x432D30) not read; taken as K. | Ghidra 0x430480, 0x5124B0, 0x4343E0, 0x42A810, 0x432D30 | i56: CONFIRMED, 0x432D30 l.319 runs only 0x42A810 like K
- `internal/engine/bow_aim.go:444`: when RTS, a cut scene or a track took the camera the range mode ends [H]. | runtime capture | i56: WRONG (incomplete), range mode also ends via 0x42B6E0, 0x42A770 and per frame 0x42AD50; camera tracks do not end it
- `internal/engine/brief_nav.go:15`: the help popup; the six unit rows are not ported [H]). Townships (3) and | Ghidra 0x721A60
- `internal/engine/camera_collide.go:32`: [H] march step of the terrain ray (the original tests the sector polygons) | runtime capture
- `internal/engine/camera_collide.go:34`: [H] height of a structure footprint for the ray (as the arrows' band) | runtime capture
- `internal/engine/camera_collide.go:294`: [H] the footprint face normal: against the ray in the plane | runtime capture
- `internal/engine/camera_collide.go:388`: [H] the original does not clamp | runtime capture
- `internal/engine/camera_collide.go:401`: [H] The sector-cell pre-cull (0x5EF610 cells against the six planes) is | Ghidra 0x452D20, 0x563DC0, 0x5AE590, 0x4258F0, 0x6141A0, 0x43F940, 0x6169D0, 0x5634E0, 0x5EF610 | i56: PORT, no original counterpart
- `internal/engine/card_inventory.go:500`: (0x45B720 / 0x45BBA0). The setters' 1..999 clamps are not applied [H]. | Ghidra 0x50D640, 0x45B720, 0x45BBA0
- `internal/engine/card_switch.go:19`: l.99-106; [H] heroTypeCodes stands in for the run-time table 0x9F861C). | Ghidra 0x6F7780, 0x6F7F20, 0x42FF90, 0x9F861C, 0x6FFD90, 0xA4D618, 0x6F7B1A
- `internal/engine/combat_kill.go:245`: where the attach built-ins write it [H]). | runtime capture
- `internal/engine/combat_kill.go:531`: (strength and dexterity, which the record does not type, read 0 [H]). | runtime capture
- `internal/engine/combat_play.go:698`: collision kind 0 never overlaps: a ghosted horse does not block. [H] The | Ghidra 0x693170, 0x6AAE70, 0x6A31D0, 0xA570AA
- `internal/engine/combat_play.go:812`: (sw.hit != nil). [H] the horse's action as the mount cunit's action (no | Ghidra 0x75D540
- `internal/engine/combat_play.go:1369`: [H] no hit script: a frontal window over the middle of the clip | runtime capture
- `internal/engine/critical_armer.go:98`: [H] see critMaxRedraws | runtime capture
- `internal/engine/critical_armer_test.go:60`: No available row: the original hangs; the port gives up [H]. | runtime capture
- `internal/engine/cutscene_camera.go:160`: the scene, not under the state-7 black quad [C i26]. [H] applied when the | Ghidra 0x6CDFA0, 0x6F2340
- `internal/engine/cutscene_camera.go:202`: [H] only one stage is loaded: a camera aimed at another stage keeps | runtime capture
- `internal/engine/daytime.go:195`: the saved light blocks, which the port approximates with a snap [H]. | runtime capture
- `internal/engine/destructible.go:21`: maps with walls or kegs [H]). Melee swings and | runtime capture | i56: PORT
- `internal/engine/destructible.go:205`: arrowZBand is the height above a structure in which an arrow hits it [H]. | runtime capture
- `internal/engine/enhance.go:161`: 1 + valid members; a leader with an empty list keeps its own. [H] An | Ghidra 0x5103C0, 0x4216D0
- `internal/engine/facility_play.go:444`: (0x4E4520 + 0x527FB0) [C: 0x467590 l.78-105, 150-181]. [H] not ported: | Ghidra 0x51DFC0, 0x467590, 0x467FD0, 0x523190, 0x4BAC60, 0x4E4520, 0x527FB0, 0x4A95A0, 0x4CD510
- `internal/engine/facility_play.go:509`: pool are charged with the screen's pending totals. [H] the barrack screen | Ghidra 0x6BDC00 | i56: PORT
- `internal/engine/facility_screens.go:26`: workshop after the barrack. [H] a workshop request replaces a barrack one | Ghidra 0x4343E0, 0x43BFE0, 0x43C080, 0x6C0310, 0x514B80, 0x5156D0 | i56: WRONG, both openers run independently in 0x4343E0 l.148-149; no precedence
- `internal/engine/frontend.go:627`: would jump the 2000 ms fade [H]. | runtime capture
- `internal/engine/glow_play.go:26`: [H] The stage props are the port's world items here: the heading is the | Ghidra 0x42F210, 0x49C710, 0x4877E0, 0x635260, 0x487960, 0x486910, 0x486DE0, 0x486D10
- `internal/engine/ground_drop.go:100`: [H] key name: no shipped type uses Sphere | runtime capture
- `internal/engine/ground_pickup.go:45`: [H] Both model scales are 1; the unit radius and height (+0xF0 / +0xF4) | Ghidra 0x50AFE0, 0x48A1F0, 0x49DA30, 0x52C490, 0x50B4F0, 0x495F40, 0x4729C0, 0x6BBC90, 0x41E850, 0x41B3F0
- `internal/engine/ground_pickup.go:236`: sphere; [H] that model +0xC8 is this header field and the scale is 1). No | Ghidra 0x41E850
- `internal/engine/hero_actions.go:195`: between the two forward taps cancels the tap. [H] "a keyboard event" | Ghidra 0x430480, 0x4367C0
- `internal/engine/hero_actions.go:250`: anyPressed reports a frame with a key press (DAT_00A51D5E != 0 [H]). | runtime capture
- `internal/engine/hero_combo.go:114`: kind with taken == slots (0 when none). [H] JUMP_ATTACK_B and | Ghidra 0x50D3D0
- `internal/engine/hero_t5.go:76`: locomotion keeps its own air control [H]. | Ghidra 0x437B60, 0x500BA0
- `internal/engine/hero_t5_test.go:63`: 8000 over 80 ms on mass 60 [H]: about 10.7 m/s | runtime capture
- `internal/engine/hud_hold.go:82`: [H] RTS moves are not task records in the port (IssueOrder starts the | runtime capture
- `internal/engine/interact_play.go:191`: 0x438F80). [H] the cell-list walk is taken over every unit; the weapon | Ghidra 0x43BE40, 0x4E8500, 0x509250, 0x42FCB0, 0x448080, 0x438F80
- `internal/engine/interact_play.go:319`: [H] an OpenWithInteract box is interactable | runtime capture
- `internal/engine/key_names.go:30`: is the stored one (the RTS mode keeps the scheme it was entered with) [H]. | Ghidra 0x4CB5B0
- `internal/engine/ladder_play.go:32`: [H] The clip root motion is not read: each A/B step moves the hero by one | Ghidra 0x4D6320, 0x4FAB10, 0x4AC910, 0x42D5C0, 0x518890, 0x445000
- `internal/engine/ladder_play.go:67`: [H] a climb clip missing from the table | runtime capture
- `internal/engine/ladder_play.go:311`: [H] the top entry goes on to the A grip | runtime capture
- `internal/engine/loadwarm_test.go:68`: reads the install cold from disk and is just logged [H]. | runtime capture
- `internal/engine/loop_pace.go:44`: paceWindow is the averaging window in frames. [H] 16 frames: 133 ms | runtime capture
- `internal/engine/loop_pace.go:49`: passes through unsmoothed. [H] | runtime capture
- `internal/engine/loop_pace.go:52`: paceMaxCorrMS caps the per-frame pay-back of the raw/fed difference. [H] | runtime capture
- `internal/engine/minimap_play.go:300`: character) and for nation 0, else the nation relation. [H] the two effect | Ghidra 0x7190B0, 0x5094D0
- `internal/engine/mission_preview.go:55`: pose at the attach bone [H]. | runtime capture | i56: UNDECIDABLE, trace the SHTLOAD clip on the bow item actor
- `internal/engine/mission_preview.go:427`: uses the soft reference so the fade is not cut at 0x80 [H]. | runtime capture | i56: CONFIRMED [S], ALPHAREF 4
- `internal/engine/mission_script.go:117`: [H] The party table 0x9F861C is filled at run time; heroTypeCodes stands | Ghidra 0x471620, 0x42FF90, 0x5229A0, 0x9F861C
- `internal/engine/mount_play.go:29`: [H] The gate's rider | Ghidra 0x43C7D0, 0x43C920, 0x4FC220, 0x42A4D0, 0x482930, 0x44F0B0, 0x4FC6CB, 0x4FC6FF, 0x505960, 0x693170 | i55 Q2: WRONG, read HorseRiding / ElephantRiding from unit.res
- `internal/engine/mount_play.go:63`: [H] see the file comment | runtime capture | i55 Q2: WRONG, same
- `internal/engine/mount_play.go:75`: (+0x1E6 != 0) instead of trying the next one. [H] A dead first hit is | Ghidra 0x43C7D0, 0x44F0B0, 0x4F8550, 0x4FC220 | i55 Q2: WRONG, no dead-mount test exists
- `internal/engine/mount_play.go:201`: [H] on foot the clip plays without the action lock | runtime capture | i56: WRONG, the dismount action is 0x51 / 0x52 (0x4FC220 via 0x501190)
- `internal/engine/movies.go:119`: [H] the original resolves it through 0x6099C0; the loose file lookup is the | Ghidra 0x6D62A0, 0x6099C0
- `internal/engine/particles.go:181`: when it has ended. [H] the gates 0x4AEDE0 and emitter +0x1A == 2 are not | Ghidra 0x41BC60, 0x41AB50, 0x41BBF0, 0x4AEDE0 | i55 Q7: gates settled, port must skip looping-clip emitters in the walk
- `internal/engine/particles.go:216`: emitter plane sphere. [H] the occluder test 0x615ED0 is not modelled. | Ghidra 0x5AB470, 0x6159F0, 0x615ED0
- `internal/engine/particles.go:256`: create no GPU object after the loading screen. [H] pool size. | runtime capture
- `internal/engine/particles.go:325`: [H] model particles (IsSmo) are simulated but not drawn | runtime capture | i55 Q7: WRONG, IsSmo particles are drawn as models
- `internal/engine/particles_hooks.go:112`: item with an actor, 0x501190 gate local_48 / +0x86) [H]. | Ghidra 0x501190
- `internal/engine/particles_hooks.go:132`: success the unit's terrain clock is set (0x41A2A0 writes +0x3A4). [H] the | Ghidra 0x41B640, 0x469D10, 0x41BF10, 0x560EE0, 0x41A2A0
- `internal/engine/particles_hooks.go:272`: roll). [H] the kind 4 shelter areas (0x60D5F0) are not modelled (never | Ghidra 0x68A170, 0x60D5F0
- `internal/engine/path_block.go:295`: [H] AI movers carry no horse velocity: the walk branch's velocity clear | Ghidra 0x52DAA0, 0x430190, 0x4533E0
- `internal/engine/play.go:723`: the UP clip plays on; the jump has no locomotion clip [H] | runtime capture
- `internal/engine/render_flicker.go:17`: [H] Not visible yet: the port does not draw the stage point lights, so | Ghidra 0x4B0780, 0x4E5FC0, 0x4AFD60, 0xA45FA8
- `internal/engine/render_lightning.go:70`: ground plane, Dist = pose distance. [H] the sign of the original right | Ghidra 0x60C180
- `internal/engine/render_lightning.go:94`: 0x4E5FC0 l.67-80); the bolt tick runs on the game clock. [H] the kind 4 shelter | Ghidra 0x4E5FC0, 0x68A170, 0x68C2A0, 0x4E624D, 0x4E6257
- `internal/engine/render_select.go:16`: frame. [H] the indicator is drawn with the actor's root matrix (position, | runtime capture | i56: UNDECIDABLE, trace the child attach matrix (0x51DCC0)
- `internal/engine/ride_play.go:82`: the walk slot restarts in the new direction [H] | runtime capture | i56: CONFIRMED [S]
- `internal/engine/ride_play.go:106`: [H] H_BACK never gallops | runtime capture | i56: CONFIRMED, back always uses walk cap 5 / accel 40
- `internal/engine/savefresh.go:189`: gates [H]: Mission2-AutoSave has 10 for classes 2 and 3, 300 for the bridges | runtime capture
- `internal/engine/savefresh.go:287`: mission start is not saved anywhere, so the start minute is a [H] value | runtime capture
- `internal/engine/savefresh_test.go:231`: bytes that are open ([H]: extra +0xF/+0x11.., sub record pointers). | runtime capture
- `internal/engine/savefresh_test.go:293`: (pointer, sell list: script state [H]); one y coordinate differs by 1 ulp | runtime capture
- `internal/engine/savegame.go:123`: "section 15: only mode, main character, command points, +0xED and the camera slot are modelled (the rest is transient or zeroed by the loader 0x485990); section 16: the light stage record follows the .day/.lgt/.sca (sun direction within 3e-4: the original normalizes with an rsqrt estimate), the eight dwords follow the .day rain/snow parameters plus a roll with the engine RNG (the original's seed is process state, open [H]), the two weather records are zero for a first-frame save and defaults-only later (a transition in flight is not modelled); section 17: the objective banner list is replayed from the script's end-condition calls (WorldState.EndLog), the banner state machine follows 0x704810 (fade-in 2000 ms, shown to 12000 ms, fade-out 2989 ms [C: i52]; Finish notifications and pinning not modelled)", | Ghidra 0x485990, 0x704810
- `internal/engine/savegame.go:125`: "sections 9/10 (fresh start): when no save was loaded and the live game holds no items/facilities they are synthesized from the stage files: items = gameplay CreateObject blocks (classes with a decoded layout: 1, 2, 3, 10, 17, 20; WALL, LADDER and other classes are skipped), class 1 extra/sub-record tails and +0x7B are [H], heap pointers are zero/constant; facilities = BARRACK (1) and SHOP (2) from the .pla, RECRUIT/WORKSHOP class ids are open and skipped, shop sell lists are script state and not written; unit equipment items (class 6) are not part of the synthesized array", | runtime capture
- `internal/engine/savegame.go:733`: Section 1: the calendar (date and time of day) is restored. [H] section 2 | runtime capture
- `internal/engine/unique_drop.go:17`: tail record plus the port's floor table). [H] the heading (0x499FD0), | Ghidra 0x50AFE0, 0x50B390, 0x499FD0, 0x42CF20
- `internal/engine/unit_ghost.go:35`: (collision kind 0). [H] Unit bodies do not otherwise block each other in | Ghidra 0x5AE590, 0x424010, 0x4258F0, 0x452D20, 0x681070, 0x6BA4B0, 0x48B460, 0x482930, 0x5E95B0, 0x5174E0, 0x693170 | i56: PORT
- `internal/engine/unit_ghost.go:74`: mount (+0x1E2) is u. [H] The original unhooks the rider (0x482930(0)), so | Ghidra 0x482930
- `internal/engine/unit_ghost.go:80`: clearGround: kind-0 (ghosted) bodies never block; living only [H] | runtime capture
- `internal/engine/unit_tracks.go:82`: on the nav mesh so a cart given a plain MOVE still moves [H]. | Ghidra 0x4EB810
- `internal/engine/units_host.go:106`: A type without the key uses its own code [H]. | Ghidra 0x531DF0, 0x531E70
- `internal/engine/units_host.go:425`: no draw stream: no list draw [H] | runtime capture
- `internal/engine/units_host.go:540`: attach built-ins test first. Nothing else in the port writes it [H]. | runtime capture
- `internal/engine/units_host.go:817`: (1 gate, 4 wall, 7 consumable, 10 box; others unused by the built-ins) [H]. | runtime capture
- `internal/engine/units_world.go:87`: sight is not modelled here [H]: every candidate is visible. | runtime capture
- `internal/engine/weaponwarm.go:17`: SRangeWeaponId is not drawn [H]: the original shows it only while shooting, | runtime capture | i56: UNDECIDABLE, trace the 0x50A480 hand-slot writes in SHTLOAD
- `internal/engine/weaponwarm.go:42`: palette is the rest pose of a skinned item: identity per bone [H]. The | runtime capture
- `internal/engine/world_objects.go:54`: the stage bake already draws them [H]. | runtime capture
- `internal/engine/world_objects.go:100`: [H] engine without streams (tests): a fixed generator | runtime capture
- `internal/engine/world_objects.go:417`: [H] the script offsets are not rotated by the item yaw. | runtime capture
- `internal/engine/world_objects.go:527`: [H]); an unknown clip shows the library's first frame [H]. | runtime capture | i56: first half CONFIRMED, second half WRONG: an unknown clip plays nothing (0x5B4A60 returns 0, error logged)

### internal/format/level
- `internal/format/level/stg.go:43`: frame [H]). | runtime capture

### internal/format/script
- `internal/format/script/lexer.go:40`: payloads) ends the input. The pow operator is written '^' ([H], g1 Q4.7); | runtime capture

### internal/gameplay/script
- `internal/gameplay/script/builtins_m8b.go:482`: returned. [H] for the target selection. | runtime capture
- `internal/gameplay/script/builtins_units.go:68`: +0x18 display name (item.res Name [H]) | runtime capture | i56: WRONG, type +0x18 is MessageName
- `internal/gameplay/script/builtins_units.go:1821`: with the quantity. [H] the quantity formatting of 0x5A6660 is | Ghidra 0x65C770, 0x5A6660 | i56: WRONG, SMS formats MessageName with the quantity (0x5A6660)
- `internal/gameplay/script/builtins_world.go:475`: never writes them outside the resets, so the port counts game time, [H]). | runtime capture | i55 Q6: WRONG, count timers are gated (world runs, not paused, no cut scene, mission open)
- `internal/gameplay/script/builtins_world.go:1498`: (S2L1 "joan_cut_scene_1", speed 1.0) runs 52000 ms. [H] a missing | Ghidra 0x428850, 0x4288AB, 0x4288D4 | i56: PORT

### internal/gameplay/structure
- `internal/gameplay/structure/set.go:700`: [H] the original deletes on the item-loop pass after the one that set | Ghidra 0x4AFB20, 0x48B900, 0x48BA70
- `internal/gameplay/structure/structure.go:284`: [H] notBlock gates never insert blockers | runtime capture

### internal/input
- `internal/input/camera.go:614`: key time the pose equals that key. [H] the original truncates the track | Ghidra 0x427D90, 0x4279B0, 0x429D00, 0x429A60, 0x427BB0

### internal/physics
- `internal/physics/detour.go:17`: the same game time at any frame length [H]. | runtime capture
- `internal/physics/movement.go:144`: (float accumulation; the port's node list starts at the unit, [H] whether | Ghidra 0x505DD0, 0x506112, 0x5061D8 | i56: CONFIRMED [S], the original list holds the start and the nodes in reverse (0x66E8D0)
- `internal/physics/shape.go:41`: model scale (+0x28) is taken as 1 [H]. | runtime capture

### internal/platform
- `internal/platform/mixer.go:185`: The SFX mute is [H]: 0x5A1D80 sets a sound-system flag that zeroes source | Ghidra 0x603EB0, 0x603F20, 0x5A1D80, 0x59F700
- `internal/platform/openal_device_darwin.go:36`: Windows [H]), creates the context, disables doppler and allocates the | Ghidra 0x7A9420
- `internal/platform/render_gl_cgo.go:261`: reads is then never rewritten in place. [H] Without it, on macOS, the | runtime capture

### internal/rendering
- `internal/rendering/flicker.go:23`: once per simulation tick. [H] call rate (per sim tick, not per render frame). | Ghidra 0x4AFD60, 0xA45FA8, 0x4B01E0
- `internal/rendering/lightning.go:15`: [H] its constructor value is taken as 0 (any first texture allowed). | runtime capture | i56: UNDECIDABLE, read watchpoint on 0xA502B4
- `internal/rendering/lightning.go:58`: so the strike rate per second is tied to the 30 Hz tick. [H] call rate. | Ghidra 0x68A170
- `internal/rendering/particle_sim.go:73`: [H] added to the spawn origin | runtime capture | i56: NOT JUDGED, read the 0x677F00 store and the spawn 0x681070
- `internal/rendering/particle_sim.go:185`: MaxLive, slots reused lowest first [H]) and the emission state I. | runtime capture | i56: WRONG, slots are reused LIFO (last freed first)
- `internal/rendering/particle_sim.go:517`: highest first like the draw loop of 0x67FAF0 [H]). | Ghidra 0x67FAF0
- `internal/rendering/static_scene.go:276`: [H] the folder (Vegetation\Trees\...) classifies the | runtime capture | i56: PORT
- `internal/rendering/static_scene.go:281`: [H] tree props are 3D meshes in the object frame: keep the | runtime capture | i56: PORT

### internal/resources
- `internal/resources/stage_particles.go:23`: [H] the scenarioN.res fallback of LoadSTG is not searched. | runtime capture | i56: PORT, the res fallback never changes shipped data

### internal/savecompat
- `internal/savecompat/fresh.go:128`: 0. [H] the original stamps the frame that crossed 11999; the port uses | Ghidra 0x704810
- `internal/savecompat/fresh_entities.go:90`: +0x7B = 2: OpenWithInteract objects and (M2: 3 of 3) gates without a nation [H]. | runtime capture | i56: WRONG (condition) [S], 2 for every category 0xB item at creation, cleared by script or the load reset 0x485450; keep the observed rule as default
- `internal/savecompat/fresh_entities.go:166`: sell list (the sell lists are script state [H]). | runtime capture

### internal/ui
- `internal/ui/armory.go:77`: [H] the hit widget has no sprite; the hover tint is a guess | runtime capture
- `internal/ui/brief.go:59`: [H] show 2D VIEW and HELP instead of BACK (page not identified) | runtime capture | i56: WRONG, page 5 shows 2D VIEW at 387 with BACK at 537; page 9 shows HELP at 537 with BACK at 387
- `internal/ui/charcard.go:129`: (card +0x370 and DAT_00A4D4D6 are taken as set / clear [H]). | runtime capture | i56: DAT_00A4D4D6 half CONFIRMED (never written), +0x370 UNDECIDABLE (watchpoint)
- `internal/ui/combo.go:70`: tall [H]; the widget class 0x761990 was not decompiled, so the thumb (a | Ghidra 0x761990
- `internal/ui/combo.go:72`: drag mapping are Go-side [H]. | Ghidra 0x761990
- `internal/ui/combo.go:134`: thumb [H] | runtime capture | i56: WRONG, thumb 20x20 sb_bull on sbvb 758,136-762,354
- `internal/ui/combo.go:141`: [H] all three backdrops are drawn, even for empty rows | runtime capture | i56: WRONG, empty rows draw no backdrop and no LEARN button (0x6EF9E0 l.76-80)
- `internal/ui/combo.go:142`: [H] the row backdrop shows ATT_OV while hovered (also when pressed). | runtime capture | i56: CONFIRMED, ATT_OV for over and down
- `internal/ui/crosshair.go:56`: does not load is drawn 32 x 32 [H] so the renderer reports it missing. | runtime capture
- `internal/ui/ending.go:478`: first frame from ending the show at once [H]. | Ghidra 0x6D0CC0
- `internal/ui/ending_test.go:19`: doc i22 says 1822 x 1323: a one pixel [H] rounding difference | runtime capture
- `internal/ui/inventory_input.go:288`: [H] the original re-equips without testing; refusing keeps the slot's item | runtime capture
- `internal/ui/minimap_draw.go:196`: that one tile replaces the hero tile [C: i37 sec 11.3]. [H] the border has | Ghidra 0x71B520
- `internal/ui/options.go:259`: left arrow [H]: one step | runtime capture | i56: NOT JUDGED, slider input slot (0x75FAB0/0x760050)
- `internal/ui/options.go:261`: right arrow [H] | runtime capture | i56: NOT JUDGED, same as :259
- `internal/ui/options.go:278`: [H] the spinner clamps at its ends. | runtime capture | i56: NOT JUDGED, 0x73C9D0 spinner handler
- `internal/ui/popup.go:44`: popupBtnX is the absolute x (the (l.W-1024)/2 shift for other canvases is [H]) of button i of n [C]: (473 - n*189)/2 + 284 + i*189 (n=1: 426; n=2: 331, 520; n=3: 237, 426, 615). | runtime capture
- `internal/ui/popup.go:83`: [H] title box height = wrapped lines | runtime capture
- `internal/ui/popup.go:144`: popupFrame draws the nine-patch frame at r with 48 px corners (edges and centre stretched [H]). | runtime capture
- `internal/ui/saveload.go:84`: [H] the entry is drawn only here and no buttons show; the spec only gives the 52 px lift | Ghidra 0x74F230 | i56: NOT JUDGED, 0x74DA40 draw while the name edit is active
- `internal/ui/saveload.go:191`: [H] the spinner clamps; the wrap rule was not read | runtime capture | i56: NOT JUDGED, 0x74DA40 page arrows
- `internal/ui/strategic.go:170`: [H] Go-only highlight | runtime capture
- `internal/ui/text.go:241`: [H] missing argument: keep the code | runtime capture
- `internal/ui/text_test.go:53`: [H] missing argument stays verbatim | runtime capture

### internal/ui/minimap
- `internal/ui/minimap/ping.go:48`: ex(current zoom). Out-of-range settlements use 1 [H]. | runtime capture | i56: NOT JUDGED, read the minimap ping draw

### internal/world
- `internal/world/unit_track.go:198`: [H] the re-parent propagation 0x4892D0 (closed nodes with children | Ghidra 0x4D3790, 0x4ED040, 0x590410, 0x4EE2E0, 0x4EDA90, 0x45D0F0, 0x4EEA00, 0x4EBD50, 0x4892D0, 0x66E640 | i56: PORT, rule read: 0x4892D0 recurses over children (g, f, weights); only g/f change

### internal/world/particles
- `internal/world/particles/particles.go:8`: is mostly [H] (S02/S07 open item). The model used here: | runtime capture

## Notes
- Open items (34) are Q1.3, Q1.18, Q1.22, Q2.31, Q2.34, Q2.35, Q3.26–Q3.28, Q3.30, Q4.19–Q4.21, Q4.26, Q4.27, Q4.29, Q4.30, Q4.32–Q4.36, Q4.38–Q4.47, Q5.9 and Q5.10. Q4.9 and Q4.13 remain in progress.
- [i5](i5-loop-verify.md) records the loop audit. The default Go loop uses variable steps. Fixed 30 Hz remains available for capture and tests.
- Corrections that override older docs (S03, S05, S07, S09, S11, doc 06): see the corrections table at the top of `docs/10-unresolved-questions.md`; the subsystem docs S03, S06, S07, S08, S09, S11 and doc 04 now carry the i1/i2, M8a and i8 updates.
