#!/bin/bash
# usage: import.sh <exe> <new_project_dir>   one-time: import + auto-analyse (slow, minutes). Then clone the project per agent.
export JAVA_HOME="${JAVA_HOME:-/opt/homebrew/opt/openjdk@25/libexec/openjdk.jdk/Contents/Home}"
GH="${GHIDRA_HOME:-/opt/homebrew/Cellar/ghidra/12.2/libexec}"
mkdir -p "$2"
"$GH/support/analyzeHeadless" "$2" "${GHIDRA_PROJNAME:-joan}" -import "$1" -overwrite
