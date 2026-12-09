# Phase 3–5 parser spikes (throw-away)

Validation instruments for `src/docs/04-file-formats.md` and the deep dives S04, S05, S07, S10, S11 and S12.
They are **not** engine code (`src/docs/00-plan.md` §3 rule 1, §3.1). They open game files **read-only**.

| Package | Validates | Result on the reference install (2026-12-08) |
|---------|-----------|-----------------------------------------------|
| `res` *(retired in M1)* | RES13 / RES38 index containers (all `.res`/`.set`) | Promoted to `internal/format/res` (3 RES13 + 31 RES38 invariants carried over) |
| `dbf` *(retired in M1)* | dBase III tables in `STD.SET` (140) and `INTERFAC.SET` (81), `CURSOR.RES`; truncation safety | Promoted to `internal/format/dbf` (all tables + 2,590 non-display ASCII invariants carried over) |
| `mesh` *(retired in M5)* | `.SMO` (1,228), `.AM1` (588), `.AM3` (944), `.AM2` (357) + semantic invariants | Promoted to `internal/format/mesh` (`.SMO` in M2; `.AM1`/`.AM2`/`.AM3` in M5, byte-exact round-trip on every shipped file; invariants carried over) |
| `level` *(retired in M7)* | `.PLN` (3 files / 354 sectors), `.gri` (32), `.pfd` (38); Phase 4B semantics: `.gri` height = `int16(p8<<8\|p7)` column-major vs `.PLN` z, plane-0 border | Promoted to `internal/format/level` (`.gri`/`.PLN`/`.por`/`.stg`/`.cm` in M2, `.pfd` in M7 with byte-exact round-trip on all 38 files; PLN, height and border invariants carried over) |
| `font`  | `.fin` (19); Phase 5 glyph-record rule vs DDS atlases | all exact; 4,238 glyphs follow `{yOff,x1,y1,x2,y2,w,h}` (1 outside its atlas) |
| `sav` *(partial M6)* | `.SAV` header + 20-section split + 6 fixed-schema sections + array sections 6, 7 (nations), 8, 9 (facilities), 10 (items), 12, 13 (units); `Player.dat` prefix; `CONFIG.DAT` size | Framing + entity sections 7/9/10/13 promoted with full DTO marshal into `internal/savecompat` (M6); spike remains for remaining sections + `Player.dat`/`CONFIG.DAT` until M12 |
| `script` | `.sce` scenario scripts (35) and `unitAI.res` scripts (18); `FUNC`/`DIALOG` names checked against the 407-entry built-in table read from `joan.exe` | all parse; all names resolve |
| `render` *(retired in M2)* | `SHADER\*.pso`, `SHADER\*.nvo`, `.day` / `common.lgt` / `common.sca` / `special.*` | Promoted to `internal/format/light` (all `.day`/`.lgt`/`.sca`/`.pso`/`.nvo` invariants carried over) |

## Running

```powershell
$env:JOA_DATA_DIR = "C:\Program Files (x86)\Steam\steamapps\common\Wars and Warriors - Joan of Arc"
# Windows Application Control on this machine blocks test binaries built in %TEMP%:
$env:GOTMPDIR = "C:\Users\<you>\gotmp"
cd src\tools\spikes
go test ./...
```

Without `JOA_DATA_DIR` every test skips. Local copies of user-generated files for runtime checks (RT3.3/RT3.4) go to `src/tests/testdata-local/` (never committed or redistributed).
