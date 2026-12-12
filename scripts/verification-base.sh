verification_base() {
    local requested=${VERIFY_BASE:-}
    local base

    if [[ -z "$requested" ]]; then
        printf 'Set VERIFY_BASE to the commit to compare against, for example VERIFY_BASE=main.\n' >&2
        return 1
    fi
    if [[ ${GITHUB_EVENT_NAME:-} == push && "$requested" == 0000000000000000000000000000000000000000 ]]; then
        if ! base=$(git merge-base HEAD origin/main); then
            printf 'Could not determine VERIFY_BASE: no merge base for HEAD and origin/main.\n' >&2
            return 1
        fi
    elif ! base=$(git rev-parse --verify --quiet --end-of-options "$requested^{commit}"); then
        printf 'Could not resolve VERIFY_BASE=%s to a commit. Set VERIFY_BASE to a commit available locally.\n' "$requested" >&2
        return 1
    fi
    printf '%s\n' "$base"
}
