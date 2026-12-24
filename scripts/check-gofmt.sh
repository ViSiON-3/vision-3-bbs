#!/usr/bin/env bash
# Check the working tree, or only Go files changed in the index.
set -eo pipefail

if [[ $# == 0 ]]; then
    files=$(gofmt -l . | sed '/^third_party[/\\]/d')
    if [[ -n "$files" ]]; then
        printf 'gofmt required on:\n%s\n' "$files" >&2
        exit 1
    fi
    exit 0
fi
if [[ $# != 1 || $1 != --staged ]]; then
    echo "Usage: $0 [--staged]" >&2
    exit 2
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# Renames become a deletion and an addition, so only the new path is checked.
git diff --cached --no-renames --diff-filter=AMT --raw --no-abbrev -z -- '*.go' > "$tmp/paths"
failed=0
while IFS=' ' read -r -d '' oldmode mode oldid blob status && IFS= read -r -d '' path; do
    [[ $mode == 100* ]] || continue  # skip symlinks and submodules
    [[ $path == third_party/* ]] && continue
    # A file argument makes gofmt parse a complete source file. Stdin also
    # accepts fragments and preserves leading whitespace.
    git cat-file blob "$blob" > "$tmp/staged.go"
    if ! listed=$(gofmt -l "$tmp/staged.go") || [[ -n "$listed" ]]; then
        printf 'gofmt required on staged file: %s\n' "$path" >&2
        failed=1
    fi
done < "$tmp/paths"
if (( failed )); then
    echo "Format the listed files and restage the intended changes before committing." >&2
    exit 1
fi
