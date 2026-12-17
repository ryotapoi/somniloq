#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
source scripts/verification-base.sh
base=$(verification_base)

fixture=internal/core/testdata/revision2.sql

if git diff --quiet --no-ext-diff "$base" -- "$fixture"; then
    exit 0
else
    case $? in
        1) printf '%s changed since VERIFY_BASE=%s. Keep the released revision 2 database fixture unchanged.\n' "$fixture" "$base" >&2 ;;
        *) printf 'Could not compare %s with VERIFY_BASE=%s.\n' "$fixture" "$base" >&2 ;;
    esac
    exit 1
fi
