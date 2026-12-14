# PR: page titles in `base [run title]` form (issue 35)

## Summary

Batch pages titled themselves with the bare filename (`bob`) and issue pages
with the full source filename (`21.md`), so a rendered page carried no trace of
which run produced it. This PR moves both to a shared bracket form —
`bob [some title]` for batch pages, `Issue 21 [dev Issues]` for issue pages —
composed by one new helper (`workspace.PageTitle`) and, along the way, fixes a
real escaping gap: page titles were written raw into the HTML shell, so any
title carrying markup produced malformed documents.

## What changed

### 1. Escaping moves into the shell (`internal/workspace/workspace.go`)
- `RenderFile` now writes `html.EscapeString(title)` for its `<title>` element;
  no call site escapes anything, ever. Stdin mode keeps its format untouched
  and picks up escaping implicitly, like every other mode.
- `workspace_test.go` flips to hostile markup (`Out & <Title>`) and asserts the
  escaped form `Out &amp; &lt;Title&gt;` — the test previously asserted the
  *raw* title while carrying a message claiming to check the escaped one
  (documented as stale in the plan's fact check).
- AGENTS.md's stale claim that stdin-mode titles are "HTML-escaped before
  use" is corrected to "escaped inside `workspace.RenderFile`".

### 2. Title composition helper (`workspace.PageTitle`)
`PageTitle(base, runTitle string) string` returns `base [runTitle]`, or plain
`base` when the run title is empty — brackets without content read as
malformed, and the fallback matches the pre-change title exactly
(`TestRunDirEmptyTitleFallsBack` pins this).

### 3. Call sites
- Batch mode (`cmd/mdsic/root.go`) renders each page as
  `PageTitle(base, title)`; tests drive `runDir` through the fake `mmdc` shim
  and the swappable `openPage` var, asserting `<title>bob [some title]</title>`
  in the workspace output.
- Issues mode (`cmd/mdsic-issues/main.go`) composes
  `PageTitle(fmt.Sprintf("Issue %d", row.Number), title)`. `Row.Base` is now
  unused for page titles but stays — `internal/issues` relies on it for sorting
  and duplicate detection, and the `Row` contract is unchanged.

## Behavior summary

| Mode | Before | After |
|---|---|---|
| stdin | `rendered.html` (or arg), escaped | same format, now escaped |
| batch | `<title>bob</title>` | `<title>bob [some title]</title>` |
| batch, empty run title | `<title>bob</title>` | unchanged (explicit fallback) |
| issues | `<title>21.md [dev Issues]</title>` | `<title>Issue 21 [dev Issues]</title>` |

## Verification

- `go test ./...`, `go vet ./...` — clean
- `golangci-lint run ./...` — only the accepted `QF1012` warning
- Headless smoke (batch over a scratch dir with `MDSIC_NO_OPEN=1`): index
  titled `some title`, `bob.html` titled `bob [some title]`

## Deliberate deviations from the plan

None in implementation. One deviation in verification: Task 5's manual smoke
expected a real browser session (`go run ./cmd/mdsic some title`); it was run
headless through `MDSIC_NO_OPEN=1` with `<title>` strings asserted by grep
instead, since a browser open is not observable in the agent environment.

## Issue

Closes #35.
