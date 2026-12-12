#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
source scripts/verification-base.sh
base=$(verification_base)

budget=internal/conventions/testdata/comment-budget.golden
fixture=internal/core/testdata/revision2.sql
initial_budget=944bd0c691bf659fa09a4fbc727b09c12c04dcdd
budget_base=$base

if ! base_entry=$(git ls-tree --name-only "$base" -- "$budget"); then
    printf 'Could not locate %s at VERIFY_BASE=%s.\n' "$budget" "$base" >&2
    exit 1
fi
if [[ -z "$base_entry" ]] &&
   git merge-base --is-ancestor "$base" "$initial_budget" &&
   git merge-base --is-ancestor "$initial_budget" HEAD; then
    budget_base=$initial_budget
fi
if ! base_budget=$(git show "$budget_base:$budget"); then
    printf 'Could not read %s from %s for VERIFY_BASE=%s.\n' "$budget" "$budget_base" "$base" >&2
    exit 1
fi

awk -F '\t' '
    FILENAME == ARGV[1] { limits[$1] = $2; next }
    $2 + 0 > limits[$1] + 0 {
        printf "%s: comment budget increased from %s to %s. Remove comment lines and lower the budget.\n", $1, limits[$1] + 0, $2
        failed = 1
    }
    END { exit failed }
' <(printf '%s' "$base_budget") "$budget" >&2

if git diff --quiet --no-ext-diff "$base" -- "$fixture"; then
    exit 0
else
    case $? in
        1) printf '%s changed since VERIFY_BASE=%s. Keep the released revision 2 database fixture unchanged.\n' "$fixture" "$base" >&2 ;;
        *) printf 'Could not compare %s with VERIFY_BASE=%s.\n' "$fixture" "$base" >&2 ;;
    esac
    exit 1
fi
