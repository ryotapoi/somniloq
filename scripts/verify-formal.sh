#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
source scripts/verification-base.sh
base=$(verification_base)

if ! changed=$(git diff --name-only --no-renames "$base" HEAD -- \
    specs/import-concurrency/ \
    ':(glob)internal/core/import*.go' \
    ':(glob)internal/core/operation_lock*.go' \
    ':(glob)internal/core/db*.go' \
    internal/core/input.go \
    internal/core/types.go \
    internal/ingest/ \
    cmd/somniloq/config.go cmd/somniloq/import.go cmd/somniloq/main.go); then
    printf 'Could not compare HEAD with VERIFY_BASE=%s for the import concurrency model.\n' "$base" >&2
    exit 1
fi
if [[ -z "$changed" ]]; then
    printf 'Skipping TLC: no import concurrency paths changed between %s and HEAD.\n' "$base"
    exit 0
fi

exec specs/import-concurrency/check.sh
