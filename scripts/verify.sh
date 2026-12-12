#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

step() {
    printf '==> %s\n' "$*"
}

step goimports -l
unformatted="$(find . -path './.tmp' -type d -prune -o -name '*.go' -type f -print0 | xargs -0 go run golang.org/x/tools/cmd/goimports@v0.43.0 -l)"
if [[ -n "$unformatted" ]]; then
    printf '%s\n' "$unformatted"
    printf 'run goimports -w on the files above\n' >&2
    exit 1
fi

step go vet ./...
go vet ./...

step lint
go tool -modfile=tools/go.mod golangci-lint run

step go build -o bin/somniloq ./cmd/somniloq
go build -o bin/somniloq ./cmd/somniloq

step python3 scripts/update-third-party-notices.py --check
python3 scripts/update-third-party-notices.py --check

step go test -count=1 ./...
go test -count=1 ./...
