# S10 — Audio (deep dive, milestone M10)

> Phase 3 (banks and tables) + Phase 4B (stereo/3D rule, random variants, §3.1; device roles and music, §3.2) + Ghidra i7 (original sound system, §3.3) + **M10 implemented 2026-12-09** (§4).
> **Corrections from i7:** `0x41B640` spawns particle emitters (not a sound player); combat sound is the action row `SOUND`/`SOUND2` columns posted at action start through `0x50DB80`; `TRIGGER_PLAY_SOUND` / `TRIGGER_PLAY_AMB_SOUND` are stage `.stg` `CreateTrigger` blocks, not animation clips; `set_dialog_voice` is built-in 322 in the Go table (321 is `dialog_text`) and its key is `atoi(arg+1)` of the `[0014N]...` dialog text.

## 1. Sources [C]
| Source | Container | Content |
|--------|-----------|---------|
| `Resource\WAVE.RES` (80 MB) | RES38, 503 entries | Sound effects: PCM WAV, 22.05 kHz mono 16-bit (234), 11.025 kHz stereo 16-bit (234), 44.1 kHz mono 16-bit (35) |
| `Resource\A_WAVE1.RES`, `A_WAVE2.RES` | RES38 | Additional effects (22.05 kHz mono; one 11.025 kHz 8-bit) |
| `Resource\SnL1_tactic.RES`, `S2L1_finish.RES`, `S7L1_finish.RES` | RES38, entries named by dialogue line id (`0037` …) | **Voice-over**, 11.025 kHz stereo 16-bit; subtitles in `script\scenario\SnL1_*EX.res` |
| `music\*.wma` (40) | ASF/WMA | Music and ambience beds (`JOA_*`, `env_*`) → ADR-002 |
| `movie\*.wmv` | ASF/WMV | Videos with sound → ADR-002 |

## 2. Tables [C]
- `SOUND` (505 rows): `SOUND_CODE` → `WAVE_FILE` (bank entry name), `WF_RANDMAX` (number of variants, byte at record `+0x68`; **deterministic per unit, not random**, §3.1), `GAIN`, `MIN_PITCH`, `MAX_PITCH`, `MIN_DIST`, `MAX_DIST`, `ROLLOFF` (OpenAL distance model), `SOUNDTIME`, `LOOP_FLAG`, `SPEED_INDE` (independent of game speed [S]), `DELAY_BEG`/`DELAY_END` (random start delay [S]), `MAIN_CHAR` (only for the controlled hero [S]).
- `MUSIC` (42 rows): `CODE`, `FILENAME`, `TYPE`, `STARTMIN`/`ENDMIN` (in-game minute window), `STARTSCE`/`ENDSCE` (scenario range), `E_TYPE` (environment type).
- Action tables reference sounds per action (`SOUND`/`SOUND1`, `SOUND2` with `SOUNDTIME` delays); `SOUND_TIME` -1 marks a terrain footstep row (§3.3).
- Terrain footstep sets `TS_*` (`TS_JOAN`, `TS_WALKL`, `TS_SIDEL`, `TS_JUMP`).
- `GAMEPLAY.RES {MUSIC}[BATTLE_R]=1500`.

## 3. Stereo vs. 3D positioning (important for OpenAL) [C] data / [S] interpretation
- **OpenAL (and OpenAL Soft) only spatialises mono buffers.** A stereo buffer plays non-positionally: source position, `MIN_DIST`, `MAX_DIST` and `ROLLOFF` have no effect.
- In `WAVE.RES`, **all 234 stereo entries are `RTS_*` voice barks** (e.g. `RTS_POLE_012`, `RTS_OTHER_RICHEMONT_010`): unit acknowledgements in RTS mode. The voice banks (`SnL1_*.RES`, story speech) are also stereo. Every other effect is mono (22.05/44.1 kHz).
- So stereo appears exactly where 2D (UI/narration) playback is expected. **Resolved in Phase 4B (§3.1):** every stereo-data `SOUND` row uses the un-attenuated 10000/15000 profile, so stereo = 2D and mono = 3D.
- **Go rule:** play stereo sources as 2D (listener-relative, no attenuation) (no downmix; confirmed in §3.1).

### 3.1 Phase 4B cross-check [C] data
- **Stereo ⇔ 2D.** All 234 `SOUND` rows whose `WAVE.RES` data is stereo (`CRITATT`, `CRITKILL`, the `RTS_*` barks, …) use `MIN_DIST` 10000 / `MAX_DIST` 15000 / `ROLLOFF` 1, i.e. effectively un-attenuated. Positional profiles (100/1500 ×126, 100/5000 ×17, 70/5000, 80/4000, …) all use mono data (109 more mono rows also use 10000/15000). **Go rule: play stereo assets as 2D (listener-relative) sources and mono assets as 3D sources.** OpenAL's "stereo is not spatialised" behaviour then matches the original's intent, and no downmix is needed (Q3.15 resolved).
- **Variant selection (Q3.2, resolved by Ghidra g9) [C].** `WF_RANDMAX` is stored as `max(value, 1)` (`0x4893C0`) at record `+0x68` (record stride 0x8F) by the `SOUND` loader `0x4D0DE0`. 502 rows have 1. **The old "increment the trailing number of `WAVE_FILE`" reading is wrong.** The loader qsorts the rows (`0x4D1400` → `0x7C07B0`) by `SOUND_CODE`, ASCII case-insensitive (letters folded to lower case, so `_` sorts after digits and before letters), then assigns the **1-based sorted position as the sound id**. The unit/actor action sound player `0x50DB80` (two identical sites) does:
  ```
  idx = actionRecord.soundIndex                       ; SOUND id
  if WF_RANDMAX(idx) > 1:  idx += int16(unit.id) % WF_RANDMAX      ; unit.id = *param_1 (int16 at +0)
  ```
  so a given unit always plays the same variant, and the variants are the **next consecutive rows of the sorted table**, whatever their `WAVE_FILE`. In the shipped data:
  | base row (sorted id) | `WF_RANDMAX` | offset → row → `WAVE_FILE` |
  |---|---|---|
  | `HIT_H` (89) | 5 | +0 `HIT_H` 64-SwordHitHeavyArmor2, +1 `HIT_H2` …Armor3, +2 `HIT_H3` …Armor4, +3 `HIT_H4` …Armor5, +4 `HIT_H5` …Armor6 |
  | `HIT_L` (94) | 4 | +0 `HIT_L` HitMaceMan5, +1 `HIT_L2` …6, +2 `HIT_L3` …7, +3 `HIT_L4` …8 |
  | `HIT_MACE` (98) | 12 | +0 `HIT_MACE` ClothAndMetal1, +1 `HIT_MACE10` MetalCloth2, +2 `HIT_MACE11` MetalCloth3, +3 `HIT_MACE12` MetalCloth4, +4 `HIT_MACE2` ClothAndMetal2, +5 `HIT_MACE3` ClothAndMetal3, +6 `HIT_MACE4` ClothAndMetal4, +7 `HIT_MACE5` ClothMetal1, +8 `HIT_MACE6` ClothMetal2, +9 `HIT_MACE7` ClothMetal3, +10 `HIT_MACE8` ClothMetal4, +11 `HIT_MACE9` MetalCloth1 |

  The order inside `HIT_MACE` is by sorted code (`HIT_MACE10` right after `HIT_MACE`). **All 12 `HIT_MACE` variants exist as rows and every `WAVE_FILE` resolves in `WAVE.RES`: there is no "missing file" data bug**, so no gap logging is needed. Variant rows each carry `WF_RANDMAX` 1 and identical gain/pitch/dist. The only readers of `+0x68` are the two sites above; water/step sounds, direct plays and sounds played by `SOUND_CODE` (scripts, UI) apply no variant offset. The same condition honours `MAIN_CHAR` (`rec+0x8A == 0 || mainCharId == unitId`). Lazy load: `0x4D0A60` → `0x59EF00("RESOURCE\WAVE.RES", _strupr(name))` (bank lookup is case-sensitive with upper-cased keys, S04 §5); the `WAVE_FILE` text is passed through a printf-style formatter (`0x4D0B10`), none of the 505 values contains `%`. Confidence: formula and sort confirmed-by-code; that `*param_1` is the unit id is strong inference (it is compared with the main-character id `0xA5B9E8` in the same condition).
- `SOUND` columns (loader field order): `SOUND_CODE`, `WAVE_FILE`, `WF_RANDMAX`, `GAIN`, `MIN_PITCH`, `MAX_PITCH`, `MIN_DIST`, `MAX_DIST`, `ROLLOFF`, `SOUNDTIME`, `LOOP_FLAG` (Y/N), `SPEED_INDE` (Y/N), `DELAY_BEG`, `DELAY_END`, `MAIN_CHAR` (Y/N).
- Device roles and music rules: §3.2.

### 3.2 Device roles and music rules (Phase 4B wrap-up, Q1.14)
**Device roles** [C] imports/callers / [S] roles:

| API | Used by | Role |
|-----|---------|------|
| **OpenAL** (`alGen*`, `alSource*`, `alSourceQueueBuffers`; device setup `0x7A9420`) | sound manager (`0x4907E0`, `0x48D120`) and source wrappers `0x59F460…0x59FC20` | **Primary**: all game sound effects (2D/3D, §3.1); queued buffers stream music and ambience |
| **Windows Media Format** (`wmvcore`, `0x684650`) | music/ambience decoder | Decodes the `.wma` files in `MUSIC\` (the error text says background and environmental music is lost without it). Go: FFmpeg conversion cache (ADR-002) |
| **DirectSound** (`DirectSoundCreate` in `0x57A740`, cooperative level NORMAL) | legacy `ilib/audio.cpp` class (`0x57A440`; loads `RESOURCE\A_WAVE2.RES`) | **Secondary/legacy path**: `0x490EB0` (main loop) and `0x59EBD0` play through DirectSound buffers when the option byte `0xA57FF8` is 0; when it is non-zero, the OpenAL path (`0x59DD30`) is used [S]. `0xA57FF8` is zero-initialised and set through a struct pointer, most likely from `CONFIG.DAT` (RT3.4) |
| **MCI** (`mciSendCommand`, `"close cdaudio"`) | `ilib/audio.cpp` | Legacy **CD-audio** support from the engine lineage. No shipped content is CD audio [S]. Not needed in Go |
| **WINMM mixer** (`mixerOpen`/`SetControlDetails`, `0x57E780`/`0x57E9D0`/`0x57EBF0`) | audio init and options | Reads and sets the **system mixer volume** (wave/CD lines) for the volume sliders. Go: use in-engine gain instead of touching the OS mixer |
| **EAX** | none found | Only OpenAL's EAX extension could apply; no EAX property calls were located. **Optional** for Go |

**Music table `MUSIC`** (`STD.SET`, loader `0x4B3360`), 42 rows: `CODE, FILENAME, TYPE, STARTMIN, ENDMIN, STARTSCE, ENDSCE, E_TYPE`.

| `TYPE` | Id | Meaning |
|--------|----|---------|
| N | 1 | normal background |
| B | 2 | battle |
| M | 3 | main menu / title |
| E | 4 | ambience loop |
| S | 5 | ambience one-shot/side sound |
| G | 6 | game over |
| W | 7 | scenario won |
| C | 8 | church |
| 1 / 0 | (9/10 [S]) | good / bad ending |

`E_TYPE` codes: M=1 morning, A=2 afternoon, N=3 night, R=4 rain, S=5, C=6 city peace, I=7 city war, B=8 bells, W=9 war. `STARTMIN`/`ENDMIN` are in-game clock minutes (morning 360–790, afternoon 790–1400, night 1400–360 wrapping midnight). `STARTSCE`/`ENDSCE` limit a track to campaign scenarios.

**Track choice** (`0x4B3940`) [C]: uniform random among the rows of the requested type whose scenario range contains the current scenario (`0xA58FA7`), filtered by `E_TYPE` when one is given.

**Music director `0x4E6FE0`** (called from `0x4E5FC0`) [C] control flow / [S] meaning:
1. Game modes 0, 1, 3 (menu) and 15 (credits) play type **M**, unless an M track is already playing.
2. Mode 12 (loading) stops the music.
3. In a mission:
   - The default type is **N**.
   - It switches to **B** when any of these holds: the battle state `+0x1AE` is 3; an enemy is found within radius `0xA39180` of the main character (`search_for_unit("E")`); or the main character's team or target is engaged.
   - **C** plays inside a place of type 4 (church).
   - **G** plays on game over (`0xA59298 == 2`) and **W** on victory (`== 1`).
   - The ending types 9/10 play when an ending interface flag is set (`0xA57ECB` selects good/bad).
   - While a UI flag is set (`0x6E8D20`), the music stops and **M** plays.
4. **Switching:** a new type fades the old track out over **8000 ms** (`0x59B330`). Going from **B back to N** waits until the battle condition has been false for **8 s** (timestamp `0xA5D0E4`) before fading: battle-music hysteresis. Won/game-over switch immediately.
5. Three ambience channels then follow time of day and weather (E loops + S one-shots by `E_TYPE`; `set_music_side_environment_enable` lets scripts turn side sounds off).

The music-player strings `MusicCookingContest*`, `MusicRestaurant%d` (`0x4A9D40`) belong to an unrelated title on the same engine and are dead in this game [S].

### 3.3 Original sound system (i7, `docs/ghidra/i7-audio.md`) [C] unless tagged
- **API:** OpenAL opened by device name `DirectSound3D`; doppler off (factor 0, velocity 343); distance model `AL_LINEAR_DISTANCE_CLAMPED` when `CONFIG+0x43` ("3D Sound", default 1), else none. Per play: ref distance `MIN_DIST`, max distance `MAX_DIST`, rolloff `ROLLOFF`, looping `LOOP_FLAG`, not source-relative, position in world units, no velocity or direction. `MIN_PITCH`/`MAX_PITCH`, `DELAY_BEG`/`DELAY_END` and `SPEED_INDE` have no reader. Listener per frame from the camera block (`0x5A0110`).
- **Slots:** 12 SFX slots, 1 music source, 3 environment sources. Only the positional queue player `0x4C0680` steals (the slot whose source is farthest from the listener, ties to the later slot); the 2D players fail when no slot is free (and fail in game mode 12). Duplicate suppression: an active slot at the same position (not stopped) skips the new play. Range cull by the event's radius (`MAX_DIST`).
- **Gain:** `sfx volume (CFG+0x41) * GAIN * 0.01`; a volume change re-volumes every active slot to `v*0.01` without the row `GAIN`. Voices use the sfx volume (`CFG+0x3E` has no reader). Focus loss sets music/env/sfx volumes to 0 and restores them (not a pause).
- **Action sounds** (`0x50DB80`, called at action start): the action row's `SOUND` id (`+0x76`) and delay (`+0x83`), variant `id + int16(unit.id) % WF_RANDMAX`, `MAIN_CHAR` rows only for the controlled hero; posted as a delayed event `0x800` at the unit position with cull radius `MAX_DIST`. **This is the only combat sound path** (hit, block, hurt, death, battle cries are `SOUND` ids in action rows; there is no separate hit-script sound). `0x41B640` spawns particle emitters only.
- **Footsteps:** `SOUND` id -99 (`SOUND_TIME` -1): row code = action prefix (`TS_JOAN`, `TS_WALKL`, ...) + `_` + `WATER` (unit below water height), else `WET` (raining), else `GRASS`/`SNOW` (terrain texture name contains it), else `GROUND`. Main character only; cooldown `SOUNDTIME` ms against the per-unit land/water stamps (`unit+0x1D6` / `+0x1D0`); no variant offset.
- **Stage triggers:** `TRIGGER_PLAY_SOUND` (0x800) and `TRIGGER_PLAY_AMB_SOUND` (0x1000) are `CreateTrigger` blocks in the stage `.stg` (`0x44E5F0` -> `0x450EA0`), posted as persistent events at the trigger position with its radius. The 0x1000 consumer was not located [H].
- **Voices:** `RESOURCE\<script>.RES` per scenario; entries are dialogue line ids; records get ids `0x4001 + index` after sorting by `atoi(name)`. `set_dialog_voice(dialog, "[0014N]text")` resolves line `atoi(arg+1)`; the dialog's voice plays once when it first shows and stops when it closes. Stereo 2D at the listener, un-attenuated.
- **Music:** director rules as in §3.2 (types, 8000 ms fades, 8000 ms battle hysteresis, church in place type 4, battle radius 69). Option offsets: music `CFG+0x3A` (77), environment `+0x3C` (39), sfx `+0x41` (100), 3D `+0x43` (1). Ambience: three channels with 5000 ms fades, one-shots after `random(0..30000) + 30000` ms.

## 4. Go mapping (M10 implemented 2026-12-09; original-driven)

The port follows i7 rather than a cue map of its own. Gaps are listed at the end of the section.

| Layer | Package | Role |
|-------|---------|------|
| Decoder | `internal/format/wave` | 8- and 16-bit mono/stereo PCM WAV (`Parse`); `joa-tools dump wave`, `joa-tools play-wave` (macOS CGO) |
| Banks | `internal/resources/sound_bank.go`, `stage_triggers.go`, `music_decode.go`, `stdset.go` | `SoundBank` over `Resource/WAVE.RES` (upper-cased exact-key lookup, lazy decode, cached); `VoiceBank` over `Resource/<script>.RES` (ids `0x4001+index` sorted by `atoi(name)`, `Find(LineID(arg))`); `LoadStageTriggers` parses `.stg` `CreateTrigger` blocks (sound types, position, radius, code); `DecodeMusic` reads the ADR-002 Ogg conversion through the VFS media layer; `STDSet` sorts `SOUND` by code and exposes `SoundByID/SoundByCode/SoundVariant` |
| Mixer | `internal/platform/mixer.go`, `mixer_fake.go`, `openal_device_darwin.go`, `openal_device_stub.go` | 12 SFX slots (`FreeSlot`, `FarthestSlot`, `ActiveAt`), music source, 3 env sources; linear-clamped or no distance model from the 3D option; gain `sfx * rowGain * 0.01`; volume change re-volumes slots without the row gain; mute on focus loss; listener from the camera (`ListenerFromCamera`). OpenAL device on macOS (system framework, CGO); a recording fake device for tests; the stub returns no device elsewhere |
| System | `internal/audio/system.go` | `System.PostActionSound` (`0x50DB80`: variant rule, `MAIN_CHAR`, delay, terrain footsteps with the `SOUNDTIME` cooldown), the delayed `0x800` event queue (`0x4C0680`: due order, range cull, duplicate-position skip, steal-farthest), persistent stage triggers (`AddTrigger`), `PlayVoice`/`StopVoice` (2D at the listener) |
| Directors | `internal/audio/music.go`, `env.go` | `Situation.Desired` (types N/B/M/C/G/W/9/10), `Director` with 8000 ms fade-out and 8000 ms battle hysteresis, `ChooseTrack` (uniform random by type, scenario range and `E_TYPE`), `ChooseEnvLoop` (clock window, wraps midnight), `EnvDirector` with 3 channels and 5000 ms fades |
| Engine | `internal/engine/audio_runtime.go`, `audio_play.go`, `dialog_voice.go` | `AudioRuntime` (nil-safe; silent for headless runs, captures and missing devices), CONFIG.DAT audio options (`+0x3A/+0x3C/+0x41/+0x43`), stage trigger registration per play session, per-tick `updateAudio` (hero footsteps, listener, battle test within radius 69, directors); combat posts the action row sound at action start (`combat_play.go` `play`) |

- **Dialog voices:** `set_dialog_voice` (id 322) stores the argument on the dialog. The voice plays once when the dialog first shows and stops when it closes. A key such as `[0014N]text` resolves line 14 in the scenario voice RES. An argument ending in `.wav` is kept as a mod hook: the clip is read from the VFS override directory, decoded with `format/wave` and played through the same voice slot.
- **Determinism:** the audio clock follows the game clock and event order is by due time; track choice uses a cosmetic-stream LCG so it cannot shift combat determinism [H].
- **Tests:** `internal/audio` (variants, `MAIN_CHAR`, delayed events, duplicates and cull, footsteps, directors, fades, hysteresis, data tests against the install), `platform/mixer_test.go` (distance model, steal rules, gain, volume, mute), `resources/sound_bank_test.go`, `engine/audio_play_test.go`, `engine/dialog_voice_test.go`. See doc 09 §4.

**Open [H] items (doc 10 Q1.18-Q1.22):**
- Footstep inputs: the world layer does not yet expose the terrain texture, water height, rain state or place type at the unit, so `footEnv` always yields `GROUND`; rain and church inputs to the directors are likewise unwired.
- The `0x1000` (`TRIGGER_PLAY_AMB_SOUND`) consumer was not located; both trigger kinds are treated alike.
- The ranged `0x33`/`0x38` target body-kind gate of `0x50DB80` is not reproduced (ranged sounds always post).
- Blocking (action `0x2D`) re-triggers no extra sound beyond its action row, unchanged from the original reading.
- Music comes only from the media cache (`joa-import` Ogg conversion); without it the directors run silently. Ambience channel choices beyond the structure are [H] (rain selects `E_TYPE R`, the city flag is unwired).
- Movies (Mode 14, the media stream player) are not implemented; headless runs and captures stay silent.

## 5. Open questions
~~Q1.14~~ (resolved, §3.2; confirm the `0xA57FF8` option via RT3.4), ~~Q3.2~~ (resolved, §3.1: `baseIdx + unitId % WF_RANDMAX` over sorted `SOUND_CODE` rows), ~~Q3.15~~ (resolved, §3.1). Open: Q1.18-Q1.22 (M10 [H] items, §4).
