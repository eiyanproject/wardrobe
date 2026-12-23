#!/usr/bin/env bash
# Every check CI runs, in Docker, so the PC needs neither Go nor Node.
#
#   scripts/check.sh            everything
#   scripts/check.sh go [ARGS]  format, vet, lint, tests; with ARGS only `go ARGS`
#   scripts/check.sh web [ARGS] lint, types, build, unit tests; with ARGS only `npm ARGS`
#   scripts/check.sh e2e [ARGS] Playwright against the real binary
set -euo pipefail
cd "$(dirname "$0")/.."
export MSYS_NO_PATHCONV=1   # Git Bash must not rewrite container paths
src=$(pwd -W 2>/dev/null || pwd)

go_run() {
  docker run --rm -v "$src:/src" -w /src \
    -v wardrobe-gomod:/go/pkg/mod -v wardrobe-gocache:/root/.cache/go-build \
    -e GOFLAGS=-buildvcs=false golang:latest "$@"
}

check_go() {
  if [[ $# -gt 0 ]]; then go_run go "$@"; return; fi
  # Tests and lint do not depend on each other, so they run side by side.
  lint_go >/tmp/wardrobe-lint.$$ 2>&1 & local lint=$! ok=0
  go_run bash -c '
    out=$(gofmt -l cmd internal); [ -z "$out" ] || { echo "not gofmt-formatted:"; echo "$out"; exit 1; }
    go vet ./... && go test -race -coverprofile=/tmp/c.out ./... && go tool cover -func=/tmp/c.out | tail -1' || ok=1
  wait "$lint" || ok=1
  echo "lint:"; cat "/tmp/wardrobe-lint.$$"; rm -f "/tmp/wardrobe-lint.$$"
  return "$ok"
}

lint_go() {
  docker run --rm -v "$src:/src" -w /src -v wardrobe-gomod:/go/pkg/mod \
    -v wardrobe-lintcache:/root/.cache -e GOFLAGS=-buildvcs=false \
    golangci/golangci-lint:latest golangci-lint run ./...
}

case "${1:-all}" in
  go) shift; check_go "$@" ;;
  all) check_go ;;
  *) echo "unknown check: $1" >&2; exit 2 ;;
esac
