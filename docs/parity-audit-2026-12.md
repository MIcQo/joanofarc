# Parity bug audit (2026-12, against [C] docs, tree at aacbd07 plus uncommitted edits)

Source: external audit pasted by the user. Findings are UNVERIFIED claims. Implementers must check each one against the cited spec and the code before fixing, fix only confirmed ones, and report refuted ones. 80 claims: 30 high, 32 medium, 18 low.

Uncommitted-edit bugs flagged first (fix before committing): loading.go phase 2 name/s5-partN drawn before an opaque black rect; play.go attackMotion early-returns on zero root delta without ps.placeHero(); builtins_world.go unit-targeted start_cut_scene depends on unimplemented WorldUnitInfo, and startCut conflates vdir with the wipe flag.

## 1. Combat, AI, Physics, Hero control
High
- Relative angle inverted: relAngle computes bearing - heading, original 0x505960 is heading - bearing. Swaps 0x27 LATTKED / 0x28 RATTKED for melee and arrows; mirrors cones in downedTargetNear / HitScript.InSwingVolume; InSwingVolume also uses angleInSpan (Start > End becomes wrapped reflex arc instead of [min,max]). Go: combat_play.go, hero_t5.go, hitscript.go. Spec i17 Q4.16, i4.
- reapCorpses deletes unit records without removing them from leader Sub33 teams (0x5288F0). LIFO recno reuse: next spawned unit inherits team slot, XP share, formation slot, healing; team count never drops. Go: combat_kill.go, slotarray.go. Spec i14 G2, i16 Q3.1.
- Downed melee hits (0x22 and heavy B) never enter 0x29 DNATKED or apply 0.7x knock-back (early return before knockBack); v.lock = 0 on a finished KNOCKDN clip makes StepDown stand the victim up next tick; DownStandUp never clears u.downHit (+0x1E1 := 0). Go: combat_play.go. Spec i1, i4.
- updateFormation passes stale pre-reanchor anchor (read at ai_teams.go:246, overwritten 257-259, MatchSlots at 276 gets old anchor). Spec i16 Q3.2.
- ai.FollowRadius off by -100 for every team size: formationBucket(n) returns 0/100/200/300/400, FollowRadius gives 200..600 instead of 300..700 (FormationCols(n)*100 + 200). Go: formation.go. Spec i16 Q3.6.
- aiRuntime.hostile rejects na == 0 (ai_play.go:277). Original 0x5094D0(A,B): B.nation != 0 && 0x4B6860(A.nation,B.nation); nation 0 hostile to every non-zero nation. Spec i4.
- combatSim.addUnit loads cu.maxH from u.MaxHP (+0x139 HP mirror) instead of +0x13D (u.BaseMaxHP) and syncRecord overwrites BaseMaxHP with it (combat_play.go:265,279). Spec i16 Q5.6, i23.
- stepKnock kills hero vertical knock hop: launchVertical sets VZ = 0.83 m/s but stepKnock calls setPos(u, physics.KnockBack(...)) snapping to ground and overwriting cb.ps.body.Z every tick during the 100 ms slot. Spec i23 5.2.
Medium
- Multi-hit light combos AA..AAAAA illegally hit downed units: combat_play.go:487-490 checks act.Row.Combo == "A" instead of sw.letter == 'A' (i4).
- Mounted hero cannot use F3/F4 potions: hero_actions.go:162-177 returns at 170 on cb.mounted(cu) before ActUseHPItem/ActUseEPItem (i1, i16).
- Bow mode leaks Heavy, Energy and Rush into melee: hero_actions.go:186-218,394, play.go:408-415 return light instead of true while bow.phase != bowOff (i16).
- knockDown redirects mounted units to hDrop so energy/rush 50% knockdown unseats riders: combat_play.go:599-602,813-816; 0x509000 skips mounted units (i4, i23).
- Energy/rush 50% knockdown omits +0x2E1 idleMode/prisoner gate (combat_play.go:813-816), knocks down prisoners and consumes sim RNG (i4, i23).
- die/DownDie never sync ActionID = 0x2A; applyDamage skips 0-clamp and +0x120 Life revive: combat_play.go:355-361,572-578,901-910,1142-1145, combat_kill.go:295-318 (i14).
- Non-hero kill level-up heal overwritten by syncRecord; fighter never sets Crit from +0x1B4: combat_kill.go:353-386, combat_play.go:540-552 (i14, i4).
- arrowHit applies stability/knockdown on 0 damage and checks InDownState only after damage: combat_play.go:1028,1047-1056 (i4).
- attackMotion skips ps.placeHero() on mouse turn when root delta is (0,0): play.go:673-699 (i25).
- Stability regen and RefillEnergy bypass enhancer getters (effDef/effMaxE): combat_play.go:1130, ai_play.go:523-527 (i23).
Low
- citizenIdle swaps RNG draw order for flee vector (r before dz): civil.go:45-48 (i17).
- retreat queues OrderIdle 1000 ms instead of immediate non-queued IDLE: civil.go:149, ai_play.go:772-773 (i14).
- orOne turns valid 0.0 multipliers into 1.0: damage.go:48-53,100-111 (i23).
- resolveSwing swaps hostility operands (attacker, victim vs victim, attacker): combat_play.go:1188 (i4).
- recruit deducts nation cost before checking for a recruitable infantry type: ai_exec_t3.go:525-529 (i16).
- Sampler.Tick preserves clamped excess yaw beyond +-45 deg: frame.go:199-203 (i25).
- Potion stack count read/written as uint8 instead of i16 (+2..+3): potions.go:202-203, ai_heal.go:65-66 (i16).

## 2. Script VM, built-ins, population
High
- WorldUnitInfo never implemented by unitsHost/missionScript; is_died, is_in_danger, get_distance, get_rotation, set_idle and the unit form of start_cut_scene(_2) type-assert c.Host.(WorldUnitInfo) and return 0 / skip. Go: builtins_world.go (x3), cutscene_camera.go. Spec i6, i8.
- SearchHost/SearchForUnit not wired on unitsHost/missionScript: only *aiRuntime implements SearchForUnitEx; search_for_unit and is_enemy_exist_for_unit_team return 0 from scripts. Go: core.go, builtins_units.go, host.go, search_unit.go. Spec i21 Q4.19.
- Inverted angle sign (bearing - heading) in script callers of 0x505A00: get_rotation (builtins_world.go:1070), get_item_rotation, get_item_angle_diff, get_angle_diff, will_be_attacked, is_facing_knock_down_enemy (builtins_m8b.go:232,573-580,1302,1323). Spec i18, i17.
- specialKind (unitType +0x118) maps wrong: Go ANIMAL=3, CART=4, AUTOBOW=5, CANNON=6, FAUCONNEAU=7, CROSSBOW=8, SIEGE_TOWER=12. Original 3=ELEPHANT, 4=CANNON, 5=FAUCONNEAU, 6=CROSSBOW, 7=ANIMAL, 8=SEIGE_TOWER, 9=BOMBARD, 10=TREBUCHET, 11=BATTERING_RAM, 12=AUTOBOW. Breaks crewPose and filters FAUCONNEAU (Kind==7) instead of ANIMAL. units_host.go:547-557, builtins_m8b.go:157-189,1118, builtins_units.go:1329. Spec i24 6, i17.
- unitsHost.initUnit never sets equipment (+0x1C1): all 4 inventory built-ins (give_item_to_unit*, get_item_quantity_in_unit_inventory, remove_item_from_unit_inventory, get_item_class_quantity_in_unit_inventory) return 0 on spawned units. units_host.go:319-349, builtins_units.go:1679,1701,1708, builtins_m8b.go:647. Spec i8.
- Split storage between paired built-ins: get_unit_gold reads Side().Get("gold") (never written) while add_gold writes WorldState.Gold; set_wall_hp writes WorldState.WallHP while get_wall_hp reads Side().Get("wall:<i>:hp"); set_control_flag writes WorldState.Units[u].NoControl while set_team_control_flag/get_control_flag/worldCount use u.Raw[0x2F]; set_prisoner/free_prisoner write WorldState.Units[u].Prisoner while set_team_prisoner/free_team_prisoner use u.Raw[0x2E1]; set_can_bribe_flag/get_can_bribe_flag use WorldState.Units[u].CanBribe while is_unit_bribed/set_units_can_bribe_flag/contain_team_member/set_units_in_place_can_bribe_flag use u.Raw[0x2EB]. (builtins_units.go:1850, builtins_world.go:766,967-1013, builtins_m8b.go:693-700, builtins_units.go:1526)
- remove_item_from_unit_inventory removes 0 for qty == 0 and ADDS items for qty < 0 (builtins_units.go:1711-1721); spec i6: quantity < 1 deletes all matching entries.
Medium
- SCRIPT("file") includes do not share parsed root/cursors/vars/init{} state: parser.go:315-338, vm.go:381-386 (i3, i21).
- GameRNG.Rand uses arithmetic shift (>> 15 on int32) instead of logical SHR 15 and does not share e.RNG.Sim: vm.go:61-64, mission_script.go:48,61,68 (i21).
- SeedMission assigns teams inline globally before SetLevel instead of per-sector two-pass post-pass: units_host.go:184-213; repeated group ids collide across sectors, followers before their leader read leader level 0 (i18).
- SetUnitDir/UnitDir conflates actual heading (+0x1A rad) with desired heading (+0x1E deg): units_host.go:430-443 (i3, i21).
- add_item_box writes heading float to +0x1E (inside iName[0x0C:0x4C]) instead of +0x62, corrupting names >= 19 bytes: builtins_units.go:1587-1591.
- give_item_to_unit* pushes SMS row 4 for every unit instead of only the controlled hero (DAT_00A5B9E8): builtins_units.go:1691-1693 (i24).
- startCut conflates vdir with wipe on 6-arg unit and 8-arg coord calls: builtins_world.go:1360-1371 (i8).
- is_cut_scene_status_black_screen FUNC checks CutsceneActive() instead of CutsceneBusy() and wrongly requires UnitHost: builtins_units.go:710-712 vs core.go:186 (i3).
Low
- get_key_string case-sensitive instead of case-insensitive: builtins_world.go:921-925 (i6).
- CutScene.step sets Alpha = 255 instead of 0 on end-wipe state 8 -> 7: builtins_world.go:500-501 (i8).
- unitsHost.AddUnit allocates a type-0 slot instead of returning 0 on unknown unit code: units_host.go:413-421 (i8).
- Zero-timestamp sentinels: TitleBusy() true at Now == 0 (host.go:118); WinSince == 0 treats a win at now == 0 as unset (end_conditions.go:73-79).

## 3. UI, front end, movies, rendering
High
- loading.go:125-165 (golden loading_m6_name.golden:5-6): name (y=352) and s5-partN (y=428) drawn before opaque black rect (0,194,1024,388,a=255) at line 149, fully covering them; title (phase 1) and name (phase 2) snap to alpha 255 instead of fading in over 1000 ms; phase 6 only fades SL_COM instead of fading everything over 2000 ms. Spec i22 3, i15 Q7. NOTE: another agent rebuilt BuildLoading this session from the original phases; re-verify against the committed code before changing.
- Mode 14 skip during ENLIGHT.WMV enters TREVOR hold instead of skipping straight to INTRO.WMV: movies.go:202-214, case 1 sets m.state = 2 instead of 3. Spec i15 Q3 (state++; if state == 2 { state++ }).
- Game Over GGLOW blanks every alternate 51 ms tick: gameover.go:48-51,90-93 gates on mask&0x20 != 0; loop alternates 0x40 -> 0x60 -> 0x40 so 0x40 skips gglow; should gate on mask&0x60 != 0. Spec i15 Q8a.
- Quit fade fades the black backdrop transparent and snaps QUIT art/text off early: quitfade.go:51-81. Original keeps black solid, fades art/text out while +0xBB < 4, then holds solid black. Spec i15 Q9.
- Cut-scene flipped wipe (state 8 opening sweep) crops wrong edge: wipe.go:83-89; with m.Flip SrcX should be texW - (x1 - m.Offset). Spec i10 Q6.
- Ending slideshow wraps text using absolute x2 as BoxW: ending.go:239-270,513; T4074a0 args are bottom-right coords (x2 - x1 == 550 on all 14 text slides), line 513 passes e.B.W (x2) so G3/G5/G9 reach x=1450 and B1 x=1350. Spec i22 Appendix A.
- Save/Load next-page arrow hit rect is 80 px from the drawn sprite: saveload.go:152 (x=500) vs saveload.go:289 (x=420).
- Esc cannot close the in-game menu (PageMenu): hud.go:404-428, screens.go:589-635; hud.go:404 toggles only when Current == PageNone, screens.go:633 excludes PageMenu; hud.go:416-423,461-462 call h.pages.Close() instead of h.closePage(), failing to return to PageMenu when PageLog/PageCard opened from it. Spec 0x6F5A70 hotkey toggle (pages.go:9,63-88).
- Scene renders transparent geometry and grass before z-pass stencil shadow volumes: scene.go:366-393 (and PlaneWater in opaque pass scene.go:329-339); shadow volumes and tint quad run after pass 5, darkening transparents and grass. Spec h7 0.1, 5.2 FUN_005EBAC0.
- Debrief values use digit-only "18pt dark numbers" font instead of goudy_bold_italic_18: victory.go:245,257,272; lacks ':' and letters (TimeText "M:SS", OBJMENU 40 "%1,4d (rewarded)"). Spec i9, i22.
Medium
- Ending slides stall waiting for Tween.Idle() instead of Alpha == 0, and bad slide B7 omits its secondary zoom: ending.go:264,426-427,460 (i15, i22).
- Dialog typewriter advances before letterbox gate opens (state == 2 && alpha == 255): hud.go:299-309 (i9).
- Planar water reflection keeps linear fog active and clears with SkyTint instead of FogColor: scene.go:712-726 (h7).
- Main menu sub-menu transition overlaps incoming and outgoing rows: mainmenu.go:284-293 (i22).
- Game Over Quit/Restart does not hide f.over: frontend.go:780-807 (i15).
- UI font mismatches: options.go:291-307 Audio sub-page uses Goudy_bold_18 vs Goudy14(22) white, Video/Input/Game draw text where original has sprites only (i22) [NOTE: an earlier hand-back said these pages draw no text]; saveload.go:282-312 slot list Goudy_bold_18 vs Goudy14(22) white, details Goudy12(18) inner emboss vs Goudy12 Bold Black (i9); brief.go:175 objective rows Goudy12(18) inner emboss vs Goudy_bold_18 (i9); victory.go:141,144 heading/buttons Goudy14(22) white / Goudy_bold_18 vs Goudy18(27) white / Goudy12(18) black (i9); menu.go:192 confirm popup OK/Cancel Goudy_bold_18 vs Goudy14(22) white (i22).
Low
- Movie audio plays at gain 0.77 even when music volume is 0: movies.go:319-331 (i15).
- FitRect uses math.Round instead of float32-product truncation / signed int /2: video.go:62-73 (i15).
- Ambient lights overwrite instead of summing: lighting.go:268-269 (h7).
- Message log does not remap attention portrait "M0000" -> "M0009": msglog.go:60-71, hud.go:327 (i10).
- UI 2D atlases upload with bilinear filtering instead of POINT: atlas2d.go:27-30 (h7).

## 4. Audio, main loop, saves
High
- Won / Game Over music enters an 8 s fade instead of switching immediately: music.go:239-246, audio_runtime.go:237-243; Director.Update calls beginFade() (8000 ms) for TrackGameOver/TrackWon, and gameOverMusic calls Update(0, ...) once so the director stalls in musicFading forever. Spec i7 5 (types 6/7 skip the fade-wait). NOTE: tranche 4 added "game-over freeze + music 6"; re-verify.
- heroPlaceAudio reads church/city fields from Section 8 place_array (0x1F6) instead of Section 18 territory_array (0xE0), and reads +0x38 as int8 instead of int32: audio_play.go:179-195 (i19, h6, i24).
- Queued positional audio applies ActiveAt duplicate suppression to one-shot action sounds: system.go:183-186; only persistent entries (entry+0x2A == 0) should check ActiveAt (i7, i17).
- platform.Mixer overwrites slot Gain with 0 while muted so focus regain never restores SFX volume: mixer.go:171-175,189-196,277-282 (g2, i7).
- saveSession.Load skips Sections 1 and 2, keeps stale territory overrides, resets play-time, afterLoad does not rebind Audio.Sys.SetMainChar: savegame.go:199,208,268,514,540-568,659-770, mission_script.go:249-262 (i11 0x41EA60); lightView then overwrites light stage from stale minute on re-save; applyBattle resets RealStart = clock.
Medium
- EnvDirector.drive fades channel 0 for 5 s on missing candidate instead of stopping immediately: env.go:157-159 (i19).
- ChooseTrack applies scenario filtering to type-5 (side ambience) rows: music.go:72-85 (i19).
- Hero footsteps not suppressed in RTS mode (DAT_00A5B9F8 == 4): audio_play.go:65-67 (i7).
- PostActionSound passes base row MaxDist instead of variant v.MaxDist for range culling: system.go:330-334 (i7).
- Music and ambience directors freeze when paused (speed == 0): play.go:353-355 returns before updateAudio, violating real-dt fades (i5, i19).
- CalendarRec hard-codes day-of-year +0x48 to 0x77: views.go:95 (i13).
- Clock.StepTick (fixed-tick) ignores TimeScale == 0 set by Engine.SetPaused(true): clock.go:141-150, engine.go:164-176,321-334 (i5).
- DefaultItemExtraSizes omits WALL (4: 0x2D) and LADDER (11: -1), FacilityClassID omits RECRUIT (3) and WORKSHOP (16): items.go:16-24, facilities.go:24-27 (i23).
Low
- Engine.StepFrame increments LogicFrames (sys+0x22) while inactive/suspended: engine.go:300-303 (i5).
- savecompat.BuggyStr2 operates on UTF-8 bytes/length instead of Windows-1252: sections_misc.go:199-203 (g6).
