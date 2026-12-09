#!/bin/bash
# usage: dump.sh <analysed_project_dir> <outdir> [timeoutSecPerFunc]
# One-time (resumable) full text dump. Run in background; takes a while. Re-running skips finished functions.
DIR="$(cd "$(dirname "$0")" && pwd)"
export JAVA_HOME="${JAVA_HOME:-/opt/homebrew/opt/openjdk@25/libexec/openjdk.jdk/Contents/Home}"
GH="${GHIDRA_HOME:-/opt/homebrew/Cellar/ghidra/12.2/libexec}"
mkdir -p "$2"
"$GH/support/analyzeHeadless" "$1" "${GHIDRA_PROJNAME:-joan}" -process "${GHIDRA_PROG:-joan.exe}" -noanalysis -readOnly \
  -scriptPath "$DIR" -postScript Dump.java "$2" "${3:-30}" 2>&1 | grep -E "SCRIPT|decompiled|done|DUMP|ERROR|Exception" 
