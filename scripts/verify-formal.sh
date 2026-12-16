#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

if changes=$(git status --porcelain --untracked-files=all -- specs/import-concurrency/) && [[ -z "$changes" ]]; then
    printf 'Skipping TLC: no uncommitted changes in specs/import-concurrency/.\n'
    exit 0
fi

exec specs/import-concurrency/check.sh
