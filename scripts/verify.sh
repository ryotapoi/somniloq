#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

step() {
    printf '==> %s\n' "$*"
}

step go mod tidy -diff
if ! go mod tidy -diff; then
    printf 'keep product module metadata in sync with its imports by running go mod tidy\n' >&2
    exit 1
fi

step CGO_ENABLED=0 go build -o bin/somniloq ./cmd/somniloq
if ! CGO_ENABLED=0 go build -o bin/somniloq ./cmd/somniloq; then
    printf 'somniloq ships a cgo-free binary. Use pure-Go dependencies or provide a cgo-free implementation.\n' >&2
    exit 1
fi

step verify comment budget and released database fixture against VERIFY_BASE
bash scripts/verify-baseline.sh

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

step python3 scripts/update-third-party-notices.py --check
python3 scripts/update-third-party-notices.py --check

step go test -count=1 ./...
go test -count=1 ./...
