#!/bin/bash
# usage: gq.sh <ghidra_project_dir> cmd [cmd...]
# cmds: d:<addr> decompile | x:<addr> xrefs (follows thunks) | s:<regex> strings | a:<addr>:<n> disasm
#       m:<addr>:<n> hexdump | c:<addr> callees.  BATCH many cmds per call (each launch costs ~10 s).
# env: GHIDRA_HOME (default brew libexec), JAVA_HOME (needs JDK 21+/25 for Ghidra 12), GHIDRA_PROG (default joan.exe), GHIDRA_PROJNAME (default joan)
DIR="$(cd "$(dirname "$0")" && pwd)"
export JAVA_HOME="${JAVA_HOME:-/opt/homebrew/opt/openjdk@25/libexec/openjdk.jdk/Contents/Home}"
GH="${GHIDRA_HOME:-/opt/homebrew/Cellar/ghidra/12.2/libexec}"
P="$1"; shift
"$GH/support/analyzeHeadless" "$P" "${GHIDRA_PROJNAME:-joan}" -process "${GHIDRA_PROG:-joan.exe}" -noanalysis -readOnly \
  -scriptPath "$DIR" -postScript Q.java "$@" 2>&1 \
  | sed -n '/^INFO  SCRIPT:/,$p' | sed '1d' | grep -v -E "HeadlessAnalyzer\)" | sed 's/^INFO  Q.java> //; s/ (GhidraScript)  *$//'
