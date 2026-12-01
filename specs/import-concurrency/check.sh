#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"
tlc=${TLC:-"$HOME/.local/bin/tlc"}
mode=${1:-matrix}
case "$mode" in
    matrix|strict) ;;
    *) printf 'usage: %s [matrix|strict]\n' "$0" >&2; exit 2 ;;
esac
mkdir -p .tmp
work=$(mktemp -d "$root/.tmp/import-concurrency.XXXXXX")
printf 'TLC logs: %s\n' "$work"

result=0
check() {
    source=$1 lock=$2 guard=$3 mutation=$4
    name="$source-lock-$lock-cursors-$guard-$mutation"
    cfg="$work/$name.cfg"
    log="$work/$name.log"
    cat > "$cfg" <<CONFIG
INIT Init
NEXT Next
CHECK_DEADLOCK FALSE
CONSTANTS
    Source = "$source"
    Locked = $lock
    CheckCursors = $guard
    Mutation = "$mutation"
INVARIANTS BodyPreserved CursorPreserved TimePreserved SkipHasBody Coverage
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
    tags=$(sed -n 's/^\/\\ audit = "\([^"]*\)"$/\1/p' "$log" | sed '/^none$/d' | sort -u)
    findings=$(printf '%s\n' "$tags" | sed '/^Busy$/d; /^Overlap$/d; /^MixedOverlap$/d; /^Rollback$/d; /^CursorRejected$/d; /^FullCommitted$/d; /^DeltaCommitted$/d; /^Retained$/d; /^Skipped$/d')
    printf '%s\n' "$tags" | paste -sd ' ' -
    grep -E '^(.*distinct states found, 0 states left|The depth|Finished in)' "$log"

    required='FullCommitted DeltaCommitted Skipped Rollback'
    if [ "$lock" = TRUE ]; then
        required="$required Busy"
        forbidden='Overlap MixedOverlap CursorRejected'
    else
        required="$required Overlap MixedOverlap"
        forbidden='Busy'
        if [ "$guard" = TRUE ]; then
            required="$required CursorRejected"
        else
            forbidden="$forbidden CursorRejected"
        fi
    fi
    if [ "$source" = Codex ] && [ "$lock" = FALSE ]; then
        required="$required Retained"
    fi
    for tag in $required; do
        if ! printf '%s\n' "$tags" | grep -Fxq "$tag"; then
            printf 'Missing witness: %s\n' "$tag" >&2
            result=1
        fi
    done
    for tag in $forbidden; do
        if printf '%s\n' "$tags" | grep -Fxq "$tag"; then
            printf 'Unexpected witness: %s\n' "$tag" >&2
            result=1
        fi
    done
    case "$mutation" in
        body) expected=BodyVersionDelta ;;
        cursor) expected=CursorVersionDelta ;;
        session-time) expected=SessionTimeDelta ;;
        cursor-time) expected=CursorTimeDelta ;;
        skip) expected=SkipPair ;;
        none)
            if [ "$lock" = TRUE ] || [ "$mode" = strict ]; then
                if [ -n "$findings" ]; then result=1; fi
            else
                known='BodyPathDelta BodyPathFull CursorPathFull CursorTimeDelta CursorTimeFull SessionTimeDelta SessionTimeFull SkipRetryMixed SkipRetrySame'
                if [ "$source" = Claude ]; then
                    known="$known BodyVersionFull CursorVersionFull"
                fi
                if [ "$guard" = FALSE ]; then
                    known="$known BodyVersionDelta CursorVersionDelta"
                fi
                expected_findings=$(printf '%s\n' $known | sort -u)
                if [ "$findings" != "$expected_findings" ]; then
                    printf 'Counterexample labels changed. Expected: %s\n' "$known" >&2
                    result=1
                fi
            fi
            return 0
            ;;
    esac
    if ! printf '%s\n' "$findings" | grep -Fxq "$expected"; then
        printf 'Mutation missed: %s\n' "$expected" >&2
        result=1
    fi
}

for source in Codex Claude; do
    for lock in TRUE FALSE; do
        for guard in TRUE FALSE; do
            check "$source" "$lock" "$guard" none
        done
    done
done
for mutation in body cursor session-time cursor-time skip; do
    check Codex TRUE TRUE "$mutation"
done
exit "$result"
