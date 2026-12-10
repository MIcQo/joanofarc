---
name: ghidra-decompile
description: Answer questions about how the original joan.exe (Wars and Warriors - Joan of Arc) works by querying the Ghidra headless project - decompile functions, xrefs, strings, disassembly, hex-dump constants - and write an evidence-backed report with an exact Go spec. Use whenever the user or a doc/register item needs an original behaviour, constant, formula, file layout or address confirmed from the executable, says "check with ghidra", "decompile", "what does the original do", "resolve open question", or when a Go port detail is guessed ([H]/[?]) and should be made 1:1. Also use when spawning a subagent for reverse-engineering work.
---

# Ghidra decompile agent (joan.exe)

Goal: replace guesses in the Go re-implementation with facts read from the original binary, so the port is 1:1.
Original: 32-bit MSVC PE, image base 0x400000, incremental-link thunk table at 0x401000+ (callers show up as `thunk_FUN_` stubs; the xrefs command already follows them). x87 constants appear as `_DAT_xxxxxxxx` in decompiles.

## Tooling: text dump first, Ghidra second
The whole program is already decompiled to text in `~/ghidra-dump/joan` (override with `JOA_DUMP`): `funcs/FUN_<addr>.c` (18.8k functions), `xrefs.tsv`, `strings.tsv`, `callgraph.tsv`, `consts.tsv` (every `_DAT_` with u32/f32/i32 value). Query it with `scripts/dq.py` - instant, no JVM, no locks, safe to run from many agents:
`dq.py f <addr>` decompile with every `_DAT_` annotated by its value · `x <addr>` xrefs (follows thunks) · `callers`/`callees <addr>` · `s <regex>` strings and the functions using them · `g <regex> [-n N]` grep all decompiled code · `c <addr>` constants.
Prefer `dq.py g`/`s` to find code, `dq.py f` to read it. Use plain `grep`/`Read` on the dump for anything else.

Fall back to live Ghidra only for what the dump cannot show (disassembly `a:`, raw bytes `m:` of non-constant data such as tables, a function that failed to decompile): `scripts/gq.sh <project_dir> a:<addr>:<n> m:<addr>:<n>` (~10 s per launch, batch commands; clone a private project first with `scripts/clone-project.sh <base> <mine>` because Ghidra locks projects). Needs JDK 25 (`JAVA_HOME`) and Ghidra 12.x (`GHIDRA_HOME`, Homebrew defaults).
If the dump is missing: `scripts/import.sh <exe> <proj>` once (minutes), then `scripts/dump.sh <proj> ~/ghidra-dump/joan` (resumable, ~10 min).
The game folder is read-only; never run or modify the game.

Token discipline: quote only decisive lines and constants in reports, never whole decompiles; `docs/ghidra/FACTS.md` (~125 KB, one line per verified fact with a pointer to the full report) is too big to read whole: `grep -n -i <keyword> docs/ghidra/FACTS.md` (or read one topic section) before opening any long report.

## Method
1. Read what is already known first: `grep` `docs/ghidra/FACTS.md` by keyword (do not read it whole), then only the report sections it points to, plus `REMAINING.md` and the question register `docs/10-unresolved-questions.md`. Do not re-derive facts already marked [C].
2. Locate: search strings (`s:`), then xrefs (`x:`) to the string or data address, then decompile the containing function and its callers/callees. Searches by string can miss short strings (e.g. `".MAP"`); also try xrefs on file-open calls or table addresses.
3. Resolve every float/int constant before quoting it: `dq.py f` already annotates each `_DAT_xxxx` (data tables still need live `m:`); decompiles hide `__ftol` arguments and rounding, so confirm with live `a:` disassembly when arithmetic matters (truncate vs round, int vs float division, unsigned compares).
4. Cross-check against real data where possible (parse the shipped files read-only) so layouts/units are verified, not just inferred.
5. Beware misattributed functions: a function may be filed under the wrong subsystem (e.g. the stand-up decrement lived in a per-frame clip-end state machine labelled "unit copy"). When a state never changes in the code you found, search writers via xrefs on the field offset.
6. Distinguish confidence: [C] read directly from code with constants resolved; [S] strongly supported; [H] inferred; [?] unknown. Say what would settle an [H] (runtime capture, other function).

## Report format (write only the report file you were given, usually `docs/ghidra/<id>-<topic>.md`)
For every question: **ANSWER**, **CONFIDENCE**, **EVIDENCE** (addresses, decompiled line, constant addresses and values), **Go spec** (exact formulas/constants/ordering/edge cases and what the Go side currently does differently). Note conflicts with earlier reports explicitly instead of silently overriding them. Do not edit Go code or other docs unless the task says so. Final reply to the caller: short summary (<=150 words) with the surprising findings first.

## Pitfalls seen before
- Report prose and formula can disagree (an angle quoted as 33.7 deg vs formula 53.13 deg): recompute from constants and say which you trust.
- Tables are not always sorted by id; identifiers in scripts are case-insensitive; "result type" fields are not argument classes. Verify such assumptions before encoding them.
- Original timing assumes a 500 fps variable-timestep loop; state per-frame vs per-second units explicitly in specs.


## Raw disassembly
`scripts/dis.sh 0x7C6240 [count]` prints raw x86 (via lldb on a private copy of joan.exe). Use it when the dump hides `__ftol`/x87 arguments or constants; do not build ad-hoc capstone/lldb tooling.
