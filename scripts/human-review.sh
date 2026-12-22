#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C
cd "$(dirname "$0")/.."

if [[ $# -ne 1 ]]; then
    printf 'Usage: %s <tag>\n' "$0" >&2
    exit 2
fi
tag=$(git show-ref --hash --verify -- "refs/tags/$1")
base=$(git rev-parse --verify --end-of-options "$tag^{commit}")

tag_go_files() {
    git ls-tree -rz --name-only "$base" | while IFS= read -r -d '' path; do
        if [[ "$path" == *.go ]]; then
            printf '%s\0' "$path"
        fi
    done
}

working_go_files() {
    git ls-files -z -- '*.go' | while IFS= read -r -d '' path; do
        if [[ -f "$path" ]]; then
            printf '%s\0' "$path"
        fi
    done
}

package_dirs() {
    while IFS= read -r -d '' path; do
        case "/$path" in
            */.*|*/_*|*/testdata/*|*/vendor/*) continue ;;
        esac
        case "$path" in
            */*) printf '%s\n' "${path%/*}" ;;
            *) printf '.\n' ;;
        esac
    done | sort -u
}

os_files() {
    local path filename os arch platform
    while IFS= read -r -d '' path; do
        filename=${path##*/}
        filename=${filename%.go}
        filename=${filename%_test}
        if [[ "$filename" != *_* ]]; then
            continue
        fi
        for platform in $platforms; do
            os=${platform%/*}
            arch=${platform#*/}
            if [[ "$filename" == *_"$os" || "$filename" == *_"$os"_"$arch" ]]; then
                printf '%s\n' "$path"
                break
            fi
        done
    done | sort -u
}

lines() {
    if [[ -n "$1" ]]; then
        printf '%s\n' "$1"
    fi
}

changes() {
    local kind=$1 old=$2 current=$3
    comm -23 <(lines "$old") <(lines "$current") | sed "s/^/- $kind /"
    comm -13 <(lines "$old") <(lines "$current") | sed "s/^/+ $kind /"
}

name_status() {
    local paths
    paths=$(git diff --no-renames --name-only "$base" -- "$@")
    git diff --find-renames=100% --name-status "$base" | awk -F '\t' '
        FILENAME == ARGV[1] { listed[$0]; next }
        $2 in listed || $3 in listed
    ' <(lines "$paths") -
}

show_exact_renames() {
    awk -F '\t' '
        FILENAME == ARGV[1] {
            rename[$2] = $0
            dir = $2
            if (!sub(/\/[^\/]*$/, "", dir)) dir = "."
            if ($2 ~ /[.]go$/) package_renames[dir] = package_renames[dir] $0 "\n"
            next
        }
        /^- OS file / && substr($0, length("- OS file ") + 1) in rename {
            print rename[substr($0, length("- OS file ") + 1)]
            next
        }
        { print }
        /^- package / { printf "%s", package_renames[substr($0, length("- package ") + 1)] }
    ' <(lines "$exact_renames") -
}

rule_test_paths() {
    local rules=docs/enforced-rules.md
    {
        if [[ -n $(git ls-tree "$base" -- "$rules") ]]; then
            git show "$base:$rules"
            printf '\n'
        fi
        if [[ -f "$rules" ]]; then
            cat "$rules"
        fi
    } | awk -F '`' '/^\|/ {
        for (i = 2; i < NF; i += 2) {
            if ($i ~ /_test[.]go$/) print $i
        }
    }' | sort -u
}

print_section() {
    if [[ -n "$2" ]]; then
        printf '%s\n%s\n' "$1" "$2"
    fi
}

exact_renames=$(git -c core.quotePath=false diff --find-renames=100% --diff-filter=R --name-status "$base")
platforms=$(go tool dist list)
old_packages=$(tag_go_files | package_dirs)
new_packages=$(working_go_files | package_dirs)
old_os_files=$(tag_go_files | os_files)
new_os_files=$(working_go_files | os_files)

surfaces=$(
    name_status '*.golden' go.mod examples/skills/
    {
        changes package "$old_packages" "$new_packages"
        changes 'OS file' "$old_os_files" "$new_os_files"
    } | show_exact_renames
)

check_paths=(scripts/ .github/workflows/ docs/enforced-rules.md specs/ .agents/skills/ .golangci.yml tools/)
referenced_tests=$(rule_test_paths)
while IFS= read -r path; do
    check_paths+=("$path")
done < <(lines "$referenced_tests")
checks=$(GIT_LITERAL_PATHSPECS=1 name_status "${check_paths[@]}")

exception_pattern='[.]Skip(f|Now)?[(]|// *nolint'
renamed_exceptions=
changed_go_files=('*.go')
while IFS=$'\t' read -r status from to; do
    if [[ "$from" != *.go ]]; then
        continue
    fi
    changed_go_files+=(":(exclude,literal)$from" ":(exclude,literal)$to")
    if git grep -qE -e "$exception_pattern" "$base" -- ":(literal)$from"; then
        renamed_exceptions+="$status"$'\t'"$from"$'\t'"$to"$'\n'
    fi
done < <(lines "$exact_renames")

changed_exceptions=$(git -c core.quotePath=false diff --no-renames --no-ext-diff --no-textconv --no-color \
    --src-prefix=a/ --dst-prefix=b/ --unified=0 "$base" -- "${changed_go_files[@]}" |
    awk -v exception="$exception_pattern" '
        /^--- a\// { path = substr($0, 7); next }
        /^\+\+\+ b\// { path = substr($0, 7); next }
        /^(---|\+\+\+) / { next }
        /^[-+]/ && $0 ~ exception {
            if (path != printed) { print path; printed = path }
            print
        }
    ')

exceptions=$(printf '%s%s' "$renamed_exceptions" "$changed_exceptions")

print_section 'Surfaces' "$surfaces"
print_section 'Checks' "$checks"
print_section 'Exceptions' "$exceptions"
