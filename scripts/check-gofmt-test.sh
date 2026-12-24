#!/usr/bin/env bash
# Run from the repository root with bash scripts/check-gofmt-test.sh.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp scripts/check-gofmt.sh "$tmp/"
cd "$tmp"
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
git init -q
git config core.hooksPath .git/hooks-disabled

expect_failure() {
    if bash check-gofmt.sh "$@" >log 2>&1; then
        echo "Expected formatting failure ($*)" >&2
        exit 1
    fi
    grep -q 'sample file.go' log || { cat log >&2; exit 1; }
}

mkdir third_party
echo 'package  example' > third_party/skip.go
echo 'package  example' > 'sample file.go'
git add -f third_party/skip.go 'sample file.go'
expect_failure
gofmt -w 'sample file.go'
bash check-gofmt.sh
expect_failure --staged
git add 'sample file.go'
bash check-gofmt.sh --staged
git -c user.name=Fixture -c user.email=fixture@example.invalid -c commit.gpgsign=false commit -qm fixture

# Unstaged and untracked formatting errors must not block the staged snapshot.
echo 'package  example' > local.go
echo 'var Count int' >> 'sample file.go'
gofmt -w 'sample file.go'
git add 'sample file.go'
echo 'package  example' > 'sample file.go'
bash check-gofmt.sh --staged
git add 'sample file.go'
git mv 'sample file.go' 'renamed sample file.go'
expect_failure --staged
git rm -qf 'renamed sample file.go'
bash check-gofmt.sh --staged
