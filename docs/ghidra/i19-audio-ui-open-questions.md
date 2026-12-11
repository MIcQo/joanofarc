# i19 — Audio and UI open-question audit

The local executable dump supplies the audio evidence. The UI status comes
from the current Go source and existing reports. No executable, media, or
graphical runtime was launched for this audit.

## Q1.18 — World inputs for audio

**Answer [C for the queries, Go gap for the wiring].** The footstep query
at `0x50DB80` matches [i7 §4](i7-audio.md#4-play-functions-and-callers).
The water helper `0x469D10` scans existing water regions in descending
slot order. It returns the first whose inclusive XY bounds contain the unit
when called with margin 0. The region's height is the float at `+0xC`.
The footstep branch selects water only when the unit is strictly below that
height. It otherwise tests the rain flag (`0x41BF10(1)`) before checking
the sampled terrain texture for grass and snow. This is a local surface
query. A single level for the whole map would miss water boundaries.

The music director `0x4E6FE0` obtains the controlled unit's place using
the short at unit `+8`, validates it via `0x4217E0`, then gets the
record via `0x420FF0`. Church music requires place `+0x47 != 0` and
`+0x25 == 4`. Its city-ambience flag has a separate gate. It requires a
valid place, nonzero `+0x47`, `+0x38 != -1`, and type 3 or 4 at
`+0x25`. An early battle-state branch bypasses both place queries.
Proximity and the place's own battle checks can override the church
track while retaining the city flag.

**Go status.** `engine.AudioRuntime.footEnv` returns the empty
`audio.FootstepEnv`. `playSession.updateAudio` passes the stage minute,
battle and scenario, while rain, church, and city remain at their zero
values. `world.Weather` and rendering water data exist. The missing
piece is the live connection to the per-position surface and place
queries. The original precedence is documented. Keep Q1.18 open as a
Go integration item.

## Q1.22 — Ambience choices and the two script handlers

**Answer [C for branch and timer updates].** The choice code is in
`0x4E6FE0`. `0x586210`, `0x5864F0`, and `0x5866D0` start,
query, and update the voices. The channels have separate last-start
timestamps (`0xA5CD98 + 4*channel`) and share the interval
`0xA5CD90`. Due checks use the real clock `0xA500B2` and strict
expiry. The selector calls `0x590540(n)`, which yields 0 through
`n-1` for the positive bounds used here.

| Channel | Candidate selection in `0x4E6FE0` |
|---|---|
| 0 | Choose an E loop by current minute through `0x4B3C70(4, minute)`. In rain select type 4 with E type 4 (`R`) through `0x4B3940`. The chosen loop is the base candidate for the two other channels. |
| 1 | If due and the base loop exists, choose a type-5 one-shot with E type 7 (`I`) in a city in battle, 6 (`C`) in a city in peace, or 9 (`W`) in battle outside a city. Reset the shared interval to 30,000 plus the draw from `rng(30000)` upon entering a choice branch. Outside a city and at peace there is no candidate. |
| 2 | If due and the base loop exists, choose E type 8 (`B`) in a city and reset the interval to 30,000 plus `rng(30000)`. Outside a city, require the script flag and choose type 5 using the base loop's E type, with interval 60,000 plus twice `rng(30000)`. |

The director visits 0, 1, 2 in order. A candidate branch can reset the
shared interval before the next channel tests it, even when the requested
row is unavailable. A missing candidate stops channel 0 immediately.
For channels 1 and 2, the missing-candidate branch leaves an active
one-shot to finish. A different valid loop starts a fade, tracked in the
player by the 5000 ms constant at `0x9CFC34`. The type-5 arm of
`0x4B3940` filters by a nonzero E type and ignores the scenario
argument. The rain row uses the explicit E-type lookup. Raw disassembly at
`0x4B3CCD`–`0x4B3D4E` confirms the first matching row wins. With
`start < end`, eligibility is `start <= minute < end`. With
`end <= start`, eligibility is `minute < start || end <= minute`, which
is true for every finite minute. The installed `STD.SET` `MUSIC` table
lists the afternoon `[790,1400)` and morning `[360,790)` loops before
the night row `(1400,360)`. The preceding rows therefore leave the night
row as the fallback during the ordinary daily cycle. Go's mathematical
midnight-wrap predicate gives the same choice for that row order and
daily domain. Reordering the rows can change the native fallback.

**Script flag [C].** `set_music_side_environment_enable` (293,
`0x65ADB0`) writes the bool `0xA501DA` and returns 1. Sys starts at
`0xA50088`, so this is the `+0x152` read inside the channel-2
non-city branch. `0x4D6C50` initializes that byte to 1. The flag
does not govern the city bell branch or channel 1. The Go built-in
stores `WorldState.MusicSideEnv`. The Go director does not read it.

**Attention voice [C].** `set_attention_call_message_voice` (346,
`0x65CF80`) uses `0x4AF300` (slot absent) and `0x4AF2D0` (slot
pointer). An existing slot gets the integer at message `+0x19`, and
the setter returns the record pointer. An absent slot returns 0. The
attention record update `0x4ACE90`, state 4, plays a nonzero voice
through `0x4CF0F0` once when `+0x1D` is zero, then sets the latch.
The setter does not reset that latch. It is not a play-now command.
`0x49B5E0` and `0x49C080` show pause/resume paths using the same
voice field. `0x4AEC10` stops those sounds through `0x4CECD0`.
The Go built-in records a pending association and returns 1 for an
existing message. No runtime consumer of this association was located.

**Go status.** The current `audio.EnvDirector` uses independent
countdowns and puts the generic daypart one-shot on channel 1. Its
channel 2 is battle-gated and lacks the city-peace bells and the
script-gated non-city branch. The table above supersedes i7 §5's
tentative channel description. The primary ambience choices are
decoded. Keep the Go integration open. ADR-002's Ogg cache is still
the only Go music path. Native WMA decoding and runtime listening
are separate from the channel-selection findings.

## Q4.26 — Front-end wiring

**Answer [C, Go source].** Main menu/title, scenario loading, game over,
credits, quit fade and mode-14 logo/intro movies are already wired.
`engine.registerFrontEnd` registers menu/loading/credits.
`missionFlow.update/input/overlay` handles the game-over request, pause,
buttons and drawing. `registerMovieModes` and `moviesMode` handle
media-cache playback, missing-cache fallback and skipping. In-game
restart and quit already have menu confirmation. Existing tests
include `TestFrontEndNewGameQuitToMenuAndAgain`,
`TestFrontEndCreditsEscReturnsToMenu`, `TestFrontEndGameOverRestart`,
`TestMoviesPlayBothThenMenu`, and `TestMoviesMouseButtonSkipsAndEscDoesNotQuit`.
These are source and test coverage findings.

**Remaining Go scope.** The ending request falls through to credits
with a warning in `frontEnd.startEnding`. The full scenario-start
presentation and standalone scenario-end overlay are distinct from
mode-12 loading and the implemented victory/debrief flow. Upgrade,
kill, help box, military balance, strategic command, workshop, armory,
barracks, general-purpose popups, broader tooltips, and the original
cursor remain open. Keep Q4.26 open with the stale front-end items
removed.

## Q4.29 — Progression, notices, and minimap details

**Answer [C for prior findings and newly traced state transitions].**
Skill unlock, mission log clearing, and the three MESSAGE producers were
already identified in [i10](i10-messages-levelup.md). The present Go
progress hook restores HP/EP, plays the positive XP and level-up sounds,
and handles a limited non-controlled-unit notice. It does not unlock
skills at the level threshold or start a banner. `ui.MsgLog.ClearMission`
has a direct test, but no production call site was located. The three
separate refusal and notification producers still lack matching Go
attention hooks.

`0x6FFED0` clarifies the overlay lifetime. The first state ramps to
full alpha. States 2 and 3 each increment once per draw. State 3
restamps, and state 4 advances only when elapsed game time is strictly
greater than `0x897` (2199) ms, then restamps. State 5 composites the
first number panel as the prior graphic leaves, and advances at full
alpha. State 6 increments and restamps. A separate `if` immediately
after the opening chain lets state 7 render in that same draw. State 7's
hold also ends at elapsed game time greater than 2199 ms. State 8
increments and restamps. State 9 clears both active and state bytes
when the final alpha reaches 0. The first ramp is covered by i10.
The exact operands for subsequent interpolations are obscured by
`__ftol` in this dump. This audit leaves them unconfirmed.

**Remaining evidence.** `ui/minimap.NeighbourTable` still marks the
seven non-left destination tables as inferred from the left-neighbour
pattern. This audit did not individually verify those branches. Q4.29
remains open for Go wiring and those remaining display details.

## Q4.9 and Q4.13 — Raw UI coordinates vs interpretation

**Answer [C, existing reports].** h5 provides the raw sprite/text/hit/slide
calls for about 34 classes. i2 interprets the mission-time panels. i9/i10
cover font and HUD/dialog detail, and i15 interprets the main menu,
loading, game-over, introduction movies/logo, credits and quitting
flows. Consequently `intro/ending/credits` as a single unresolved
bucket is stale. Intro and credits have interpretations. The ending
has a flow outline but the per-slide transforms remain unresolved
in Q8b of the [front-end report](i15-frontend.md).

**Remaining evidence.** Per-widget roles or effects remain open for
the attack-combo panel, upgrade, kill, help box, military balance,
strategic command and full scenario-start arrangement. The previously
interpreted victory/results and objective/debrief flows answer part of
the scenario-end question. Generic popup and short-message explanations
remain incomplete. Preserve in-progress status for Q4.9/Q4.13 and
avoid carrying forward a raw-class count from before i15.
