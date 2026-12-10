#!/bin/sh
# One-shot verification: gofmt, build, vet, full tests. Prints only failures, then VERIFY_OK or VERIFY_FAIL.
# usage: scripts/verify.sh [go test pkg pattern, default ./...]
cd "$(dirname "$0")/.." || exit 1
export JOA_DATA_DIR="${JOA_DATA_DIR:-/Volumes/WDBLACK/Wars and Warriors - Joan of Arc}"
fmt=$(gofmt -l internal cmd tests); [ -n "$fmt" ] && { echo "gofmt:"; echo "$fmt"; echo VERIFY_FAIL; exit 1; }
go build ./... && go vet ./... || { echo VERIFY_FAIL; exit 1; }
out=$(go test "${1:-./...}" -count=1 2>&1 | grep -v "^ok\|no test files\|^time=")
[ -n "$out" ] && { echo "$out"; echo VERIFY_FAIL; exit 1; }
echo VERIFY_OK
