#!/usr/bin/env bash
# Every check CI runs, in Docker, so the PC needs neither Go nor Node.
#
#   scripts/check.sh            everything
#   scripts/check.sh go [ARGS]  format, vet, lint, tests; with ARGS only `go ARGS`
#   scripts/check.sh web [ARGS] lint, types, build, unit tests; with ARGS only `npm ARGS`
#   scripts/check.sh e2e [ARGS] Playwright against the real binary
#   scripts/check.sh scan       security scan and known vulnerabilities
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

node_run() {  # node_run IMAGE COMMAND...
  local image=$1; shift
  docker run --rm --init -v "$src:/src" -v wardrobe-node:/src/web/node_modules -v wardrobe-npm:/root/.npm \
    -w /src/web -e CI=1 "$image" "$@"
}

check_web() {
  if [[ $# -gt 0 ]]; then node_run node:lts npm "$@"; return; fi
  # The modules live in a volume; they are installed again when the lock changes.
  node_run node:lts sh -c '
    h=$(sha256sum package-lock.json | cut -c1-64)
    [ "$(cat node_modules/.lock-sum 2>/dev/null)" = "$h" ] || { npm ci --no-audit --no-fund && echo "$h" > node_modules/.lock-sum; }
    npm run lint && npm run build && npm test'
}

check_e2e() {  # needs the pages built by check_web
  local version image
  version=$(node_run node:lts node -p 'require("@playwright/test/package.json").version')
  image=wardrobe-e2e:$version
  docker image inspect "$image" >/dev/null 2>&1 ||
    docker build -q -t "$image" --build-arg "PLAYWRIGHT=$version" -f deploy/Dockerfile.e2e deploy
  go_run env CGO_ENABLED=0 go build -o web/e2e/.bin/wardrobe ./cmd/wardrobe
  e2e_run() { node_run "$image" env WARDROBE_BIN=./e2e/.bin/wardrobe npx --no-install playwright test --project=chromium "$@"; }
  if [[ $# -gt 0 ]]; then e2e_run "$@"; return; fi
  # Each file has its own container, server and database, so two can run at a
  # time. More would fill the memory of an 8 GB computer, and tests time out.
  local spec name pids=() names=() ok=0 i
  for spec in web/e2e/*.spec.ts; do
    while (( $(jobs -rp | wc -l) >= 2 )); do sleep 1; done
    name=$(basename "$spec" .spec.ts)
    e2e_run "e2e/$name.spec.ts" --output "test-results/$name" >"web/test-results-$name.log" 2>&1 &
    pids+=("$!") names+=("$name")
  done
  for i in "${!pids[@]}"; do
    if wait "${pids[$i]}"; then echo "e2e ${names[$i]}: $(grep -E '^ +[0-9]+ passed' "web/test-results-${names[$i]}.log")"
    else echo "e2e ${names[$i]}: FAILED"; cat "web/test-results-${names[$i]}.log"; ok=1; fi
  done
  return "$ok"
}

check_scan() {  # side by side: neither needs the other
  docker run --rm -v "$src:/src" -w /src semgrep/semgrep:latest semgrep scan --config p/default --metrics=off --error --quiet . & local sem=$! ok=0
  go_run go run golang.org/x/vuln/cmd/govulncheck@latest ./... || ok=1
  wait "$sem" || ok=1
  [[ $ok = 0 ]] && echo "scan: nothing found"
  return "$ok"
}

case "${1:-all}" in
  go) shift; check_go "$@" ;;
  web) shift; check_web "$@" ;;
  e2e) shift; check_e2e "$@" ;;
  scan) check_scan ;;
  all) check_go; check_web; check_e2e; check_scan ;;
  *) echo "unknown check: $1" >&2; exit 2 ;;
esac
