#!/bin/sh
# One-shot verification: gofmt, build, vet, FMA fence, full tests. Prints only failures, then VERIFY_OK or VERIFY_FAIL.
# usage: scripts/verify.sh [go test pkg pattern, default ./...]
cd "$(dirname "$0")/.." || exit 1
export JOA_DATA_DIR="${JOA_DATA_DIR:-$(pwd)/data}"
fmt=$(gofmt -l internal cmd tests); [ -n "$fmt" ] && { echo "gofmt:"; echo "$fmt"; echo VERIFY_FAIL; exit 1; }
go build ./... && go vet ./... || { echo VERIFY_FAIL; exit 1; }
# FMA-contraction fence (docs/09 §6): simulation float32 multiply-adds must be float32(a*b) + c.
fma=$(go run ./cmd/joa-tools fmafence ./internal/gameplay/... ./internal/physics/... ./internal/world/... ./internal/animation/... 2>&1) || { echo "$fma"; echo VERIFY_FAIL; exit 1; }
out=$(go test "${1:-./...}" ${VERIFY_NOCACHE:+-count=1} 2>&1 | grep -v "^ok\|no test files\|^time=")
[ -n "$out" ] && { echo "$out"; echo VERIFY_FAIL; exit 1; }
echo VERIFY_OK
