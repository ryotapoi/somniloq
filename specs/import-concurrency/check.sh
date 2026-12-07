#!/bin/sh
set -eu

if [ "$#" -ne 0 ]; then
    printf 'usage: %s\n' "$0" >&2
    exit 2
fi

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"
tlc=${TLC:-"$HOME/.local/bin/tlc"}
mkdir -p .tmp || exit 2
work=$(mktemp -d "$root/.tmp/import-concurrency.XXXXXX") || exit 2
printf 'TLC logs: %s\n' "$work"

required_witnesses='Busy MixedModeBusy BusyWhileReporting FileAddedAfterScan GrowthAfterRead
FullCommitted DeltaCommitted RetryCommitted Skipped Rollback'
required_witness_set=$(printf '"%s"\n' $required_witnesses | paste -sd, -) || exit 2

result=0
check() {
    source=$1 mutation=$2 expected=${3:-}
    name="$source-$mutation"
    cfg="$work/$name.cfg"
    log="$work/$name.log"
    cat > "$cfg" <<CONFIG || exit 2
INIT Init
NEXT Next
CHECK_DEADLOCK FALSE
CONSTANTS
    Source = "$source"
    Mutation = "$mutation"
    RequiredWitnesses = {$required_witness_set}
INVARIANTS BodyPreserved CursorPreserved SessionTimePreserved CursorTimePreserved SkipHasBody Coverage
CONFIG

    printf '\n%s\n' "$name"
    "$tlc" -workers 1 -continue -difftrace -metadir "$work/state" \
        -config "$cfg" specs/import-concurrency/ImportConcurrency.tla > "$log" 2>&1 || {
        tail -30 "$log" >&2
        exit 2
    }
    if ! grep -Fq 'TLC2 Version 2.19 of 08 August 2024 (rev: 5a47802)' "$log" ||
       ! grep -Eq '^[0-9]+ states generated, [0-9]+ distinct states found, 0 states left on queue\.$' "$log" ||
       grep -q '^Warning:' "$log"; then
        tail -30 "$log" >&2
        exit 2
    fi
    errors=$(sed -n '/^Error:/p' "$log" | sed '/^Error: Invariant /d; /^Error: The behavior up to this point is:/d')
    if [ -n "$errors" ]; then
        printf '%s\n' "$errors" >&2
        exit 2
    fi

    findings=$(sed -n 's/^Error: Invariant \([^ ]*\) is violated\.$/\1/p' "$log" | sed '/^Coverage$/d' | sort -u)
    grep -E '^(.*distinct states found, 0 states left|The depth|Finished in)' "$log"
    if [ -n "$expected" ]; then
        printf 'Violated invariants: %s\n' "$(printf '%s\n' "$findings" | paste -sd ' ' -)"
        if ! printf '%s\n' "$findings" | grep -Fxq "$expected"; then
            printf 'Mutation missed: %s\n' "$expected" >&2
            result=1
        fi
        return
    fi

    if [ -n "$findings" ]; then
        printf 'Violated invariants:\n%s\n' "$findings" >&2
        result=1
    fi
    witnesses=$(sed -n 's/^\/\\ audit = "\([^"]*\)"$/\1/p' "$log" | sed '/^none$/d' | sort -u)
    printf 'Witnesses: %s\n' "$(printf '%s\n' "$witnesses" | paste -sd ' ' -)"
    for witness in $required_witnesses; do
        if ! printf '%s\n' "$witnesses" | grep -Fxq "$witness"; then
            printf 'Missing witness: %s\n' "$witness" >&2
            result=1
        fi
    done
}

for source in Codex Claude; do
    check "$source" none
    check "$source" body BodyPreserved
    check "$source" cursor CursorPreserved
    check "$source" session-time SessionTimePreserved
    check "$source" cursor-time CursorTimePreserved
    check "$source" skip SkipHasBody
done
exit "$result"
