#!/usr/bin/env bash
set -e -o pipefail

unformatted="$(find . -path './.tmp' -type d -prune -o -name '*.go' -type f -print0 | xargs -0 gofmt -l)"
if [[ -n "$unformatted" ]]; then
    printf '%s\n' "$unformatted"
    exit 1
fi
