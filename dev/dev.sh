#!/usr/bin/env bash
# Local development entry point: format check, vet, tests, build.
set -euo pipefail
cd "$(dirname "$0")/.."

case "${1:-check}" in
  check)
    test -z "$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
    go vet ./...
    go test ./...
    ;;
  build)
    mkdir -p bin
    go build -o bin/autonovel ./cmd/autonovel
    echo "built bin/autonovel"
    ;;
  run)
    shift || true
    go run ./cmd/autonovel "$@"
    ;;
  *)
    echo "usage: dev/dev.sh [check|build|run ...]" >&2
    exit 2
    ;;
esac
