# docs/ghidra - how the reverse-engineering reports are used

Reports `g1..g9`, `h1..h7`, `i1..i55` (later reports win over earlier ones; i30 is an index with parts `i30a..i30e`, followed up by `i31..i55`; `FACTS.md` covers all of them). `REMAINING.md` lists what is still open. `FACTS.md` is a one-line-per-fact index into the reports.

## Workflow (grep first, decompile last)
1. **Grep `docs/ghidra/FACTS.md`** for the constant, address or function name. Line format: `- fact | addr | [C|S|H|U] | report#section`. C = confirmed in code, S = strong inference, H = hypothesis, U = unresolved. Lines ending `...[truncated; see report]` continue in the cited report section. Read the full report section only for truncated, S/H/U lines.
2. **Query the text dump** (no Ghidra launch) at `~/ghidra-dump/joan` (override with `$JOA_DUMP`; files `functions.tsv`, `xrefs.tsv`, `strings.tsv`, `consts.tsv`, `callgraph.tsv`, `funcs/`) with `.claude/skills/ghidra-decompile/scripts/dq.py`:
   - `dq.py f <addr>` decompile with `_DAT_` values annotated; `dq.py x <addr>` xrefs; `dq.py callers|callees <addr>`
   - `dq.py s <regex>` strings and their users; `dq.py g <regex>` grep decompiled code (`-n` caps output, default 60); `dq.py c <addr>...` data constants
   - Addresses are VAs (base 0x400000), hex with or without `0x`; any address inside a function resolves to it.
3. Only if the dump cannot answer (new analysis, disassembly bytes): headless Ghidra via the `ghidra-decompile` skill (`gq.sh`, `Q.java`). Rebuild the dump with `dump.sh <project> ~/ghidra-dump/joan` (resumable, slow).
4. Write findings as a new `iN-*.md` report (evidence + exact Go spec), then append facts to `FACTS.md` in the line format above, tag overridden earlier lines "(corrects gN)" and update `docs/10-unresolved-questions.md` (recount with a script) and `REMAINING.md`.
