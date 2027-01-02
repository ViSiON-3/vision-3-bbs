# Contributing to ViSiON/3

Contributions are welcome: open an issue or a pull request. This is a small
project run by a handful of people in their spare time, so the process is
light. What follows is the part that saves everyone a review round.

- Building and running a board: the [README](README.md#setup--installation).
- How the code is laid out and the common patterns:
  [developer guide](docs/sysop/reference/developer-guide.md) and
  [architecture](docs/sysop/reference/architecture.md).
- Reporting a vulnerability: [SECURITY.md](SECURITY.md), not a public issue.
- Working with a coding agent: [AGENTS.md](AGENTS.md) gives it the same rules
  in short form.

## What fits

ViSiON/3 is a BBS, and stays one. Before starting something large, open an
issue so we can agree on the shape. These get turned down:

- A rewrite in another language, or a web or React front end. The built-in web
  terminal is not one: it shows the same ANSI screens in a browser.
- Changes that trade the classic feel for convenience.
- A dependency that needs cgo. The build is pure Go on every released
  platform, and the Go toolchain is the only requirement.

The patched packages under `third_party/` are separate modules wired in with
`replace` directives. Change them only when the fix cannot live in our own
code, and say in the pull request what differs from upstream.

## Before you open a pull request

Turn on the [pre-commit hook](.githooks/README.md) once per clone. It builds
the working tree and checks the staged versions of changed Go files outside
`third_party/`.

```bash
git config core.hooksPath .githooks
```

The normal build uses pure Go. For the checks below, install `golangci-lint`
and enable cgo for the race detector. On Linux, install a C compiler such as
GCC or Clang. Check `go env CGO_ENABLED` for a value of `1`, or run
`CGO_ENABLED=1 go test -race ./...` if cgo is disabled by default.

Run these checks from the repository root. The formatting check exits zero
on a clean tree and fails on formatting or tool errors.

```bash
bash scripts/check-gofmt.sh
go vet ./...
golangci-lint run ./...
go test -race ./...
```

CI also does a few things a local run on one machine does not:

- **Windows.** The tests run on Linux and Windows. Use `filepath`, close a
  file before renaming over it, and do not assume `/`.
- **32-bit targets.** The lint runs again for linux/386, windows/386 and
  linux/arm, because a 64-bit atomic in a struct field that is not 8-byte
  aligned panics there at first use. To check locally:
  `GOOS=linux GOARCH=386 golangci-lint run --config .golangci-32bit.yml ./...`
- **Coverage floor.** Statement coverage of `internal/` may not drop below
  the number in `scripts/coverage-floor`. Raise it in the same pull request
  when coverage goes up. Never lower it to get a change through.
- **Command docs.** A new `RUN:` command or `login.json` step has to appear
  in `docs/sysop/reference/menu-commands.md`, or a test fails.

## Branches, commits and pull requests

- Branch from `main` as `<type>/<issue>-<short-name>` when there is an issue
  (`feat/1125-expiring-roles`, `fix/1021-multiline-diz`), or
  `<type>/<short-name>` when there is not.
- Commit subjects are `type(area): what is now true`, where the type is one
  of `feat`, `fix`, `test`, `docs`, `refactor`, `perf`, `ci`, `chore` or
  `art`, and the area is the package or feature. Say what the board does
  after the change, not what you edited:
  `fix(files): edit a multi-line description in place, not as one line`.
- One change per pull request. Link the issue, say how you tested it, and
  include a screenshot or capture when a caller would see the difference.
- Merged branches are not deleted automatically, so delete yours after the
  merge. If other pull requests are stacked on it, point them at `main`
  first; deleting their base closes them.

## Tests

- A bug fix comes with a test that fails without the fix.
- Test what a caller or sysop would notice, at the lowest layer that can show
  it. A test that only restates the implementation does not earn its keep.
- Tests must not need a running board or anything off the machine. Checked-in
  fixtures and a server the test starts on loopback are fine; anything a test
  writes goes in its temporary directory.
- For screen and editor changes, also try a real session in both
  `--output-mode=utf8` and `--output-mode=cp437`. `./dev-setup.sh ~/my-bbs`
  builds a throwaway board outside the checkout.

## Things that catch people out

- **ANSI art is positional.** Never wrap, reflow or trim a line on a path
  that can carry art or absolute cursor positioning; escape sequences take no
  columns, so a width-based break splits a drawing in two. Measure visible
  width with `ansi.VisibleLength`, never `len()`.
- **Art files are binary.** `.ANS` files are CP437. Do not open them in a
  text editor that re-encodes, and do not "fix" their whitespace.
- **Sysop files are not ours to overwrite.** `configs/`, `data/` and
  `menus.d/` belong to the sysop and are not tracked. A new setting goes in
  `templates/configs/` with a default that leaves an existing board working,
  and an upgrade note when the sysop has to do something.
- **Links in `docs/sysop/`** are written from that directory's root
  (`menus/menu-system.md#chat-screens`), even from a file in a subdirectory.
  A `../` link breaks on the published site.

## Comments

### Doc comments

Every package and every exported identifier (type, function, method,
constant, variable) must have a Go doc comment. CI enforces this with
revive's `exported` and `package-comments` rules (see `.golangci.yml`); run
`golangci-lint run ./...` locally before pushing.

The linter only checks that a comment exists and starts with the right name.
Reviewers check that it is worth reading.

#### Style

We follow the standard [Go doc comment](https://go.dev/doc/comment)
conventions:

- Start with the name being documented: `// Package tosser ...`,
  `// FindProtocol returns ...`, `// NodeStatus is ...`.
- Write full sentences ending with a period. Plain text only: no Markdown
  headers and no `@param`/`@return` tags.
- Put a package comment directly above the `package` clause, with no blank
  line in between. Use a separate `doc.go` when it runs longer than a few lines.
- Document a group of related constants with a comment on the `const (...)`
  block, and add a comment to each value whose meaning isn't obvious.
- For a method that only exists to satisfy an interface, name the interface
  and note anything unusual: `// Deadline implements context.Context; telnet
  sessions have no deadline.`

#### What to say

A comment has to tell the reader something the name and signature don't. A
comment like `// Close closes the service.` doesn't count. Depending on the
identifier, cover:

- **Purpose**: what it is for and who calls it.
- **Arguments**: constraints, units, accepted formats, and what nil or empty
  values mean.
- **Results**: what comes back when nothing matches (nil, the zero value, or
  an error), and whether the caller owns or may modify it.
- **Errors**: conditions the caller is expected to handle, and sentinel
  errors to check with `errors.Is`.
- **Side effects**: files written, goroutines started, channels closed, and
  global state touched.
- **Concurrency**: whether it is safe for concurrent use, and which lock the
  caller must or must not hold.
- **Examples**: the input and output formats for parsers and formatters
  (FTN addresses, pipe codes, and so on).

Unexported code doesn't need doc comments, but complex unexported logic
benefits from the same treatment.

### Not in a comment

A comment states something the code cannot show: a constraint, a reason, a
link between two files. The story of the change (what was there before, what
a reviewer asked for, why the fix is right) belongs in the commit message or
the pull request, where it does not go stale.

## Releases

Release notes are not kept here. They are a section of `CHANGELOG.md` in
[vision-3-release](https://github.com/ViSiON-3/vision-3-release), which the
release workflow publishes as written. A release on this side is one
`chore/bump-vX.Y.Z` pull request: `internal/version/version.go`, the
"Current Version" lines in the docs, and a worked example in
`docs/sysop/getting-started/upgrading.md`.
