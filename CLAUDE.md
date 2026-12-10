
## Working rules (token economy, measured: ~99% of session tokens were context re-reads)
- Batch work: one agent per milestone or tranche, not per small item. Fewer, bigger turns beat many small ones.
- Agents send exactly ONE hand-back, caveman-terse. Do not re-send reports.
- Use `scripts/verify.sh` (not hand-typed gofmt/build/vet/test chains); commit groups after it prints VERIFY_OK.
- Use `go-implementer` for Go tasks and `ghidra-decompiler` for original-behaviour questions; prompts name only task, spec files, files to avoid.
- Use `dq.py` and grep `docs/ghidra/FACTS.md` by keyword; never read FACTS.md, doc 10 or h5-ui.md whole. Use `dis.sh` for x87 args.
- After a milestone lands and is pushed, compact or start a fresh session so the context stops being re-read every turn.
- Caveman terse prose in chat; code, commits and docs in normal prose.
