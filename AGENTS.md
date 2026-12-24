# ViSiON/3 Agent Instructions

Rules for coding agents (Claude Code, Codex and the like) working in this
repository. `CLAUDE.md` only points here. Keep this file short: anything a
human contributor also needs lives in [CONTRIBUTING.md](CONTRIBUTING.md), and
this file links to it instead of repeating it.

## What this is

ViSiON/3 is a pure-Go BBS: a modern rebuild of ViSiON/2, served over SSH and
telnet, configured in JSON, with JAM message bases. It is a small open source
project run by a few people in their spare time. It is pre-alpha, but real
boards run it, so an upgrade must not break a sysop's existing board.

## Read before working

Read these lazily, when the task touches them.

- [CONTRIBUTING.md](CONTRIBUTING.md): checks, branch and commit conventions,
  doc comments, and the gotchas (ANSI art, sysop-owned files, docs links).
  Mandatory.
- [Developer guide](docs/sysop/reference/developer-guide.md): code standards
  and patterns (terminal output, input, paths, logging with `slog`).
- [Architecture](docs/sysop/reference/architecture.md): components and
  module boundaries.
- `docs/sysop/`: the published sysop guide. Behaviour a sysop can see or
  configure is documented here, in the same change.
- `go doc ./internal/<pkg>`: every package and exported name has a doc
  comment, enforced by CI. Read it before changing a package.

## Scope

- No rewrite in another language, no web or React front end, nothing that
  trades the classic BBS feel for convenience.
- Pure Go, no cgo. Think twice before adding a dependency, and say so when
  you do.
- Small, reviewable changes. No broad rewrites or while-here cleanup unless
  asked. If a task grows past what was asked, stop and say so.
- `configs/`, `data/` and `menus.d/` are the sysop's. New settings go in
  `templates/configs/` with defaults that leave an existing board working.

## Working rules

- Never `git checkout`, `git restore` or delete a change in the working tree
  that you did not make. Ask. People edit files, often art in an ANSI
  editor, while an agent is working, and an unstaged edit cannot be
  recovered. If a clean tree is needed, stash the path.
- Never reflow, wrap or re-encode ANSI art, even when a review bot suggests
  it. See CONTRIBUTING.md.
- A code comment states what the code cannot show. Never commit a comment
  that narrates the diff or a review.
- No planning, spec or decision files in the repo. Plans go in the GitHub
  issue; durable facts go in the tracked docs.

## Done means

Run these before saying a change is finished, and report which ran.
See [test prerequisites](CONTRIBUTING.md#before-you-open-a-pull-request)
for the race detector’s cgo and compiler requirements.

```bash
bash scripts/check-gofmt.sh
go vet ./...
golangci-lint run ./...
go test -race ./...
```

- A bug fix has a test that fails without it. Each test should name the bug
  it would catch.
- Coverage of `internal/` must stay above `scripts/coverage-floor`. Raise the
  floor when coverage rises; never lower it.
- Code that uses 64-bit atomics, file renames or paths also has to hold on
  Windows and 32-bit targets. CI checks both; CONTRIBUTING.md has the local
  command.
- For screen, editor or sysop-console changes, unit tests are not enough.
  Drive a real session on a throwaway board (`./dev-setup.sh <dir>`) in
  UTF-8 and CP437.
- If a check could not run, say which and why.

## Git and GitHub

- Branch from `main`: `<type>/<issue>-<short-name>`. Commit subjects are
  `type(area): what is now true`.
- Commits, pull requests and comments carry no tool trailers or session
  links.
- Commit and push only when the person you are working for asks.
- Work is tracked in GitHub issues. Follow-up work becomes an issue, not a
  TODO in the code.
- Release notes live in the `vision-3-release` repo, not here.

## Memory and local files

Agent memory and notes are fine for what does not belong in a public repo:
one machine's setup, one person's preferences, the state of work in flight.
Keep them out of the tree; `.claude/`, `.codex/` and the like are
gitignored. When a note turns out to be a rule every contributor needs, move
it into CONTRIBUTING.md or the sysop docs.
