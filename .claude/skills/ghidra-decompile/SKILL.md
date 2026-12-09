---
name: ghidra-decompile
description: Answer questions about how the original joan.exe (Wars and Warriors - Joan of Arc) works by querying the Ghidra headless project - decompile functions, xrefs, strings, disassembly, hex-dump constants - and write an evidence-backed report with an exact Go spec. Use whenever the user or a doc/register item needs an original behaviour, constant, formula, file layout or address confirmed from the executable, says "check with ghidra", "decompile", "what does the original do", "resolve open question", or when a Go port detail is guessed ([H]/[?]) and should be made 1:1. Also use when spawning a subagent for reverse-engineering work.
---

# Ghidra decompile agent (joan.exe)

Goal: replace guesses in the Go re-implementation with facts read from the original binary, so the port is 1:1.
Original: 32-bit MSVC PE, image base 0x400000, incremental-link thunk table at 0x401000+ (callers show up as `thunk_FUN_` stubs; the xrefs command already follows them). x87 constants appear as `_DAT_xxxxxxxx` in decompiles.

## Tooling (already analysed, read-only)
`scripts/gq.sh <project_dir> cmd...` runs `analyzeHeadless -noanalysis -readOnly` with `scripts/Q.java`:
`d:<addr>` decompile · `x:<addr>` xrefs · `s:<regex>` strings+xrefs · `a:<addr>:<n>` disassemble · `m:<addr>:<n>` hexdump · `c:<addr>` callees.
- Each launch costs ~10 s: **batch many commands in one call**, use Bash timeout up to 600000.
- Ghidra locks a project while running. Parallel agents each need a private copy: `scripts/clone-project.sh <base> <mine>`. Never import again (`scripts/import.sh` exists only for first setup; minutes long).
- Needs a JDK 25 (`JAVA_HOME`) and Ghidra 12.x (`GHIDRA_HOME`); defaults are the Homebrew paths. Existing analysed projects from earlier sessions may live in the session scratchpad (`gproj*`); if none exist, import `joan.exe` from the game folder (path in `JOA_DATA_DIR`), read-only.
- Game data folder is read-only. Never run or modify the game.

## Method
1. Read what is already known first: `docs/ghidra/*.md` (g1..g9, h1..h7, i1..i4, `REMAINING.md`) and `docs/10-unresolved-questions.md`. Do not re-derive facts already marked [C].
2. Locate: search strings (`s:`), then xrefs (`x:`) to the string or data address, then decompile the containing function and its callers/callees. Searches by string can miss short strings (e.g. `".MAP"`); also try xrefs on file-open calls or table addresses.
3. Resolve every float/int constant before quoting it: `m:<addr>:4` on each `_DAT_xxxx`; decompiles hide `__ftol` arguments and rounding, so confirm with `a:` when arithmetic matters (truncate vs round, int vs float division, unsigned compares).
4. Cross-check against real data where possible (parse the shipped files read-only) so layouts/units are verified, not just inferred.
5. Beware misattributed functions: a function may be filed under the wrong subsystem (e.g. the stand-up decrement lived in a per-frame clip-end state machine labelled "unit copy"). When a state never changes in the code you found, search writers via xrefs on the field offset.
6. Distinguish confidence: [C] read directly from code with constants resolved; [S] strongly supported; [H] inferred; [?] unknown. Say what would settle an [H] (runtime capture, other function).

## Report format (write only the report file you were given, usually `docs/ghidra/<id>-<topic>.md`)
For every question: **ANSWER**, **CONFIDENCE**, **EVIDENCE** (addresses, decompiled line, constant addresses and values), **Go spec** (exact formulas/constants/ordering/edge cases and what the Go side currently does differently). Note conflicts with earlier reports explicitly instead of silently overriding them. Do not edit Go code or other docs unless the task says so. Final reply to the caller: short summary (<=150 words) with the surprising findings first.

## Pitfalls seen before
- Report prose and formula can disagree (an angle quoted as 33.7 deg vs formula 53.13 deg): recompute from constants and say which you trust.
- Tables are not always sorted by id; identifiers in scripts are case-insensitive; "result type" fields are not argument classes. Verify such assumptions before encoding them.
- Original timing assumes a 500 fps variable-timestep loop; state per-frame vs per-second units explicitly in specs.
