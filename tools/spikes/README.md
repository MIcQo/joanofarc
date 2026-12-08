# Phase 3–5 parser spikes (throw-away)

Validation instruments for `src/docs/04-file-formats.md` and the deep dives S04, S05, S07, S10, S11 and S12.
They are **not** engine code (`src/docs/00-plan.md` §3 rule 1, §3.1). They open game files **read-only**.

| Package | Validates | Result on the reference install (2026-12-08) |
|---------|-----------|-----------------------------------------------|
| `res` *(retired in M1)* | RES13 / RES38 index containers (all `.res`/`.set`) | Promoted to `internal/format/res` (3 RES13 + 31 RES38 invariants carried over) |
| `dbf` *(retired in M1)* | dBase III tables in `STD.SET` (140) and `INTERFAC.SET` (81), `CURSOR.RES`; truncation safety | Promoted to `internal/format/dbf` (all tables + 2,590 non-display ASCII invariants carried over) |
| `mesh`  | `.SMO` (1,228), `.AM1` (588), `.AM3` (944), `.AM2` (357) + semantic invariants | all exact (1 stray byte in `grass03.SMO`); unit normals, weight sums, index ranges; `.AM2` trailer deviations in 6 known files |
| `level` | `.PLN` (3 files / 354 sectors), `.gri` (32), `.pfd` (38); Phase 4B semantics: `.gri` height = `int16(p8<<8\|p7)` column-major vs `.PLN` z, plane-0 border | all exact; heights match all 125,513 grid vertices of `S1L1`/`S3L1_1` (`S3L1_2.PLN` = known exception, Q3.18) |
| `font`  | `.fin` (19); Phase 5 glyph-record rule vs DDS atlases | all exact; 4,238 glyphs follow `{yOff,x1,y1,x2,y2,w,h}` (1 outside its atlas) |
| `sav`   | `.SAV` header + 20-section split + 6 fixed-schema sections + array sections 6, 7 (nations), 8, 9 (facilities), 10 (items), 12, 13 (units); `Player.dat` prefix; `CONFIG.DAT` size | byte-identical round-trip for all 3 sample saves and `Player.dat`; 13/20 sections schema-validated (93–95 % of bytes). `Marshal` re-encodes only the 6 fixed sections; array sections are validated on read and written back verbatim. Diagnostics with `DIAG=1`: `TestDiffMainCharacter`, `TestSectionSizes` |
| `script` | `.sce` scenario scripts (35) and `unitAI.res` scripts (18); `FUNC`/`DIALOG` names checked against the 407-entry built-in table read from `joan.exe` | all parse; all names resolve |
| `render` | `SHADER\*.pso` (ps.1.0 bytecode), `SHADER\*.nvo` (NVLink fragment names), `.day` / `common.lgt` / `common.sca` (stage cross-references) | both pixel shaders decode; 47 fragments; all 9 `.day` schedules resolve against 18 light and 18 scatter stages; `special.lgt`/`.sca` = Rain, Snow, Lightning |

## Running

```powershell
$env:JOA_DATA_DIR = "C:\Program Files (x86)\Steam\steamapps\common\Wars and Warriors - Joan of Arc"
# Windows Application Control on this machine blocks test binaries built in %TEMP%:
$env:GOTMPDIR = "C:\Users\<you>\gotmp"
cd src\tools\spikes
go test ./...
```

Without `JOA_DATA_DIR` every test skips. Local copies of user-generated files for runtime checks (RT3.3/RT3.4) go to `src/tests/testdata-local/` (never committed or redistributed).
