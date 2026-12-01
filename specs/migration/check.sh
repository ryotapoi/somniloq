#!/bin/sh
set -eu

if [ "$#" -ne 0 ]; then
    printf 'usage: %s\n' "$0" >&2
    exit 2
fi

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"
tlc=${TLC:-"$HOME/.local/bin/tlc"}
mkdir -p .tmp
work=$(mktemp -d "$root/.tmp/migration.XXXXXX")
printf 'TLC logs: %s\n' "$work"

rules="CopyBoundary RetainedOwners RetainedBody RetiredOwners RetiredBody ReplacementOwner NonemptyReplacement ImportedBodyPreserved EmptyReplacement SearchUsesCurrent SearchUsesLegacy LegacyShowMatchesStorage CurrentShowMatchesStorage"
witnesses="StoppedBeforeCopy Copied PartialFailure MixedSearchOwners ImportedAfterFailure RetryWithOverlap RetryFailedWithOverlap ReplacedAfterRetry FailedAfterSuccess EmptyCommit EmptyCommitAfterImport"

check() {
    name=$1 mutation=$2 invariants=$3 expected=$4
    cfg="$work/$name.cfg"
    log="$work/$name.log"
    {
        printf 'INIT Init\nNEXT Next\nCHECK_DEADLOCK FALSE\n'
        printf 'CONSTANT Mutation = "%s"\nINVARIANTS %s\n' "$mutation" "$invariants"
    } > "$cfg"

    printf '\n%s\n' "$name"
    status=0
    "$tlc" -workers 1 -continue -difftrace -metadir "$work/$name-state" \
        -config "$cfg" specs/migration/Migration.tla > "$log" 2>&1 || status=$?
    if { [ "$status" -ne 0 ] && [ "$status" -ne 12 ]; } ||
       ! grep -Fq 'TLC2 Version 2.19 of 08 August 2024 (rev: 5a47802)' "$log" ||
       ! grep -Eq '^[0-9]+ states generated, [0-9]+ distinct states found, 0 states left on queue\.$' "$log" ||
       grep -E '^(Warning:|Error:)' "$log" | grep -Ev '^Error: (Invariant [A-Za-z]+ is violated\.|The behavior up to this point is:)$'; then
        tail -30 "$log" >&2
        exit 2
    fi
    grep -E '^(.*distinct states found, 0 states left|The depth|Finished in)' "$log"
    findings=$(sed -n 's/^Error: Invariant \([^ ]*\) is violated\.$/\1/p' "$log" | LC_ALL=C sort -u)
    expected=$(printf '%s\n' "$expected" | tr ' ' '\n' | LC_ALL=C sort -u)
    if [ "$findings" != "$expected" ]; then
        printf 'Expected: %s\nObserved: %s\n' "$expected" "$findings" >&2
        exit 2
    fi
    if [ -n "$findings" ]; then
        printf 'Observed: %s\n' "$(printf '%s\n' "$findings" | paste -sd ' ' -)"
    fi
}

check rules none "$rules" ""
for witness in $witnesses; do
    check "$witness" none "Never$witness" "Never$witness"
done

check expose-uncommitted-copy expose-uncommitted-copy CopyBoundary CopyBoundary
check repeat-copy repeat-copy CopyBoundary CopyBoundary
check lose-old-owner lose-old-owner "$rules" RetainedOwners
check lose-old-body lose-old-body "$rules" RetainedBody
check remove-other-owner remove-other-owner "$rules" RetainedOwners
check remove-other-body remove-other-body "$rules" RetainedBody
check keep-replaced-owner keep-replaced-owner "$rules" RetiredOwners
check keep-replaced-body keep-replaced-body "$rules" RetiredBody
check omit-current-owner omit-current-owner "$rules" ReplacementOwner
check omit-replacement-body omit-replacement-body "$rules" NonemptyReplacement
check lose-current-body-on-failure lose-current-body-on-failure "$rules" NonemptyReplacement
check lose-imported-body-on-retry lose-imported-body-on-retry "$rules" ImportedBodyPreserved
check make-empty-nonempty make-empty-nonempty "$rules" EmptyReplacement
check keep-current-body-on-empty keep-current-body-on-empty "$rules" EmptyReplacement
check include-legacy-search-on-overlap include-legacy-search-on-overlap "$rules" SearchUsesCurrent
check hide-other-owner-search hide-other-owner-search "$rules" SearchUsesLegacy
check hide-legacy-show-on-overlap hide-legacy-show-on-overlap "$rules" LegacyShowMatchesStorage
check show-old-through-current-ref show-old-through-current-ref "$rules" CurrentShowMatchesStorage
