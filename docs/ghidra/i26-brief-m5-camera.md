# i26 - brief BACK button, M5 black screen, cut-scene camera track

## 1. Brief (objective_menu 0x71D2D0) BACK button [C]

Ctor widgets (rect = x1,y1,x2,y2 passed to 0x621540): +0x54..+0x6C seven 512x48 buttons at (256,62) (page-0 menu rows, moved by 0x721A60 to x=256, y = 210 + 63k, k = 0..6, staggered 50 ms fades); **+0x70 BACK (462,664)-(562,694) = 100x30**; +0x74/+0x78/+0x7C (162/412/662, y 664, 200x30); +0x20D (387,664) and +0x171 (537,664) 100x30. Page byte +0x80 switches the visible set (0x721A60).

- Page 0, brief mode (+1 == 0): polled BACK `+0x70` with key 0x1B (Esc) closes; the three 200x30 buttons are hidden. In debrief mode (+1 != 0) they are Restart (+0x74), Load (+0x78), Next (+0x7C); BACK is not polled.
- Page 1 (0x724210, `dis 0x72451e`: ecx = +0x70, key 0x1B): BACK returns to page 0. Widget +0x70 stays at (462,664) on every page; page 5 shows +0x171 at x=537 (moved from 0x219) and page 9 shows +0x20D at x=387.
- The original never overlaps BACK with another live button (pages show disjoint sets), so 462 is true and the Go "BACK right of the tabs" (x=874) was wrong.

Go: `briefBackX = 462`, size 100x30, on the bottom bar row (y 664 + Shift); same for the debrief BACK. The Go Background/Objectives/Battleground selector has no original counterpart (the original uses the page-0 menu + sub-pages); it moved to the top bar row y=132 so it does not overlap BACK **[H]**. Goldens `brief_*`, `debrief` and `TestBriefButtonsAndClicks` (no-overlap assertion) updated.

## 2. M5 "black screen after LaHire's speech" [C]

The premise "camera aims outside the loaded stage" is false for Event 0: S5L1_tactic.sce lines 3194-3206 aim at (20252,30594) .. (20828,30531), all inside S5L1_1 (origin 14080,28160), the stage Joan starts on. Cameras at other stages exist elsewhere in M5 (Jargeau 5731,7226 = S5L1_8; 15520,22996 = S5L1_10) but are not in this scene.

Real cause (reproduced headless, HUD on, Joan teleported into Event0): the script ends the scene with `end_cut_scene_2(0,1)`, `WAIT{is_cut_scene_status_black_screen}`, `WAIT{show_scenario_brief}`. The brief pauses the game clock (state 7 needs `DAT_A500BA - +0x36 > 749`), the wipe quad is drawn last, so the cut scene stays in state 7 (full black quad over the brief) until the player blindly closes the brief.

Original: `show_scenario_brief` (0x65EE60: `DAT_A52934 = 6`, `0x6F5CC0`) opens the page through the page manager. Its per-frame `0x6F2340` (called from 0x4E5FC0), when the opening page's alpha reaches 1.0, calls **0x6CDFA0 (UI abort)**: if the cut-scene object `+4` is set -> state 6 then 0, restore camera slot (0x429860), `+4=0`, `0x49B5E0(0)`, `0x4725F0(0)` (clears ctl+0x744), free the wipe texture. So any pause page ends a running cut scene.

Go: `abortCutScene(ws)` (engine/cutscene_camera.go) is called when the brief modal is shown (engine/screens.go). **[H]** it runs at open instead of after the open transition; buy and letter modals are separate openers and are not changed. Test `TestM5LaHireSpeechBriefNotBlack` (needs JOA_DATA_DIR): Joan inside Event0, run until the brief opens; asserts the black hold was seen, then cut scene inactive, no overlay, and >= 100 draw calls for the scene. Fails without the abort.

The single-stage engine still ignores a change_camera aimed outside the loaded stage (keeps the view); the original renders neighbouring streamed stages. Not changed **[H]**.

## 3. cut_scene_move 15-key track [C fill, H interpolation]

0x6CCF00 (move flag != 0) copies times from template `cut_scene_move` (Resource/cutscene.cm, 15 keys) into `cut_scene_play` and fills (cur = current camera, tgt = args, `0x6CDF70(a,b,f) = (b-a)*f + a`):

| keys | x, y | z | heading | pitch | dist | roll |
|---|---|---|---|---|---|---|
| 0-4 | cur | cur + tpl | cur | max(tpl, cur) | max(tpl, cur) | cur |
| 5-9 | lerp(cur, tgt, (k-5)/4) | cur + tpl | cur | tpl | tpl | cur |
| 10-14 | tgt | tgt + tpl | lerp(cur, tgt, (k-10)/4) | tpl | max(tpl, tgt) | cur |

Then key 0 pitch/dist = cur, last key pitch/dist = tgt (+0x2C, +0x24). Move 0 sets camera slot 5 at once. State 3 lasts the track (5200 ms).

Go: `buildCutTrack` + `input.TrackPlayer` replace the smoothstep blend; the template is read from the file (`loadCutTemplate`, field `playSession.cutTpl`); without it a move cuts at once. **[H]** linear interpolation between keys in Go (corrected by i30a: the original uses a cubic Hermite with Catmull-Rom tangents for position, `0x427D90` / `0x4279B0`, and linear interpolation only for angles and distance), raw (unwrapped) heading lerp as the original's 0x6CDF70. Tests `TestBuildCutTrack`, `TestCutCameraTrackFrameIndependent` (2 ms vs 33 ms steps equal).
