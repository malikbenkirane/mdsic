# Reform per-issue `<title>` to `[<run title>] Issue NN` (issue 54)

## What shipped

Per-issue page `<title>` is now composed as `[<run title>] Issue NN`
(sprintf in `issuePageTitle`, cmd/mdsic-issues/main.go) instead of
`Issue NN [<run title>]`. An empty run title drops the brackets
An empty run title drops the brackets
entirely, yielding plain `Issue NN`.

## Follow-up (post-review)

User feedback: the default run title's trailing "Issues" shouldn't appear
inside the brackets. `issuePageTitle` now trims a trailing ` Issues`
from the run title locally, so per-issue titles read
`[mdsic/dev] Issue NN` and the index title keeps its `mdsic/dev Issues`
form.

## Scope kept
transform beside its caller, with a table-driven test
(`TestIssuePageTitle` in run_test.go) covering the run-title,
positional-override, and empty-run-title cases.

## Scope kept

The composition is a pure string
transform beside its caller, with a table-driven test
(`TestIssuePageTitle` in run_test.go) covering the run-title,
positional-override, and empty-run-title cases.
- `workspace.PageTitle` and the `cmd/mdsic` call site are untouched —
  `cmd/mdsic`/`internal/workspace` behavior is identical.
- The index page still uses the plain run title; page bodies, `<h1>`s
  and the warnings table are unchanged.
- The old-format assertion in `run_test.go` (TestBuild) was flipped to
  `<title>[<run>] Issue 21</title>`.

## Deviations

None from the plan (`20261223T1200_issue-54_issue-page-title-composition.md`).

## Notes

- Default title check was renamed mentally during execution: the TestBuild
  run captured the enclosing test as `TestBuild` (the plan guessed
  `TestBuildRoot`); the failure-then-pass cycle was verified against
  `TestBuild`.
- End-to-end verification rendered the real repo: spot-checks
  (21, 54, 6, 32) all show `<title>[mdsic/dev Issues] Issue NN</title>`.
- Full `go build/test/vet/golangci-lint` green; only the known accepted
  QF1012 warning in `internal/workspace/workspace.go` remains.
