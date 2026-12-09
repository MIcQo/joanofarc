#!/bin/bash
# usage: clone-project.sh <base_project_dir> <new_project_dir>
# Ghidra locks a project while a headless run uses it, so every parallel agent needs its own copy.
set -e
[ -d "$1" ] || { echo "base project $1 missing; run import.sh first"; exit 1; }
rm -rf "$2"; cp -R "$1" "$2"; find "$2" -name '*.lock*' -delete; echo "cloned to $2"
