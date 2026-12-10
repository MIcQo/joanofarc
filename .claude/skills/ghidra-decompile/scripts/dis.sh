#!/bin/sh
# Raw x86 disassembly of joan.exe (reveals __ftol/x87 args the decompiler text hides).
# usage: dis.sh 0x7C6240 [instruction-count=60]   (read-only; copies the exe to a temp dir)
set -e
A="${1:?addr}"; N="${2:-60}"
EXE="${JOA_EXE:-${JOA_DATA_DIR:-/Volumes/WDBLACK/Wars and Warriors - Joan of Arc}/joan.exe}"
T="${TMPDIR:-/tmp}/joa-dis"; mkdir -p "$T"; [ -f "$T/joan.exe" ] || cp "$EXE" "$T/joan.exe"
lldb -b -o "target create $T/joan.exe" -o "disassemble -s $A -c $N" 2>&1 | grep -v "^(lldb)\|^Current executable"
