# PR: pass `-e svg` to mmdc (issue 22)

## Summary

This PR fixes corrupt mermaid SVG output caused by mmdc's stderr leaking
into diagram files. `Compile` buffers mmdc's stdout and stderr into one
shared buffer, so recent mmdc versions — which warn on stderr whenever no
output format is passed — produced SVGs starting with the warning text;
browsers refuse to parse those files and show an XML error instead of the
diagram. Every rendered diagram was affected, not an isolated one.

The fix is direction 1 of [22](../issues/22.md): append `-e svg` to the
mmdc invocation. This silences the sole known warning at mmdc's boundary
and leaves `Compile`'s merged stdout+stderr semantics and the failure
diagnostics path (`*Failure{Err, Output}`) untouched.

Issue 25 was accordingly narrowed to this fix only; issue 24's
stdout/stderr buffer split (defense-in-depth against hypothetical future
stderr noise) is out of scope and stays open as the fallback.

## What changed

### 1. `-e svg` in the mmdc args
`internal/mermaid/compile.go` extends the args slice to
`-c <config> -b #ffffff -e svg -i - -o -`. The success path now receives
warning-free stdout, so the SVG file written to `dst` starts with `<svg`.
Failure semantics are unchanged: nonzero exit still returns
`*Failure{Err, Output}` with the merged stdout+stderr buffer for the
fail-fence diagnostics.

### 2. Argv-asserting fake `mmdc` shim
`internal/mermaid/compile_test.go`'s shell shim now exits 1 whenever it is
invoked without `-e svg` (matched against the padded `" $* "` so substring
accidents like a hypothetical `-e svgx` cannot pass). This pins the flag
against future refactors: `TestCompileSuccess` and
`TestCompileFailureCarriesOutput` both fail loudly if it disappears. The
indirection also covers the transformer-level and subprocess-level tests,
which rely on the same shim pattern upstream.

### 3. Docs
`AGENTS.md` reflects the new mmdc args. Issue 22 records the chosen
direction, 24 documents its continued-open fallback status, and 25 carries
a Decision section narrowing it to this flag alone (its original
two-fixes acceptance preserved as superseded).

## Behavior summary

| Scenario | Before | After |
|---|---|---|
| Any diagram with a warnings-emitting mmdc | SVG file prefixed with mmdc stderr warning; browser XML parse error | clean SVG from line 1; no warning emitted (`-e svg`) |
| Invalid diagram | unchanged fail-fence artifact with merged diagnostics | unchanged (`Failure.Output` untouched) |
| Future shim/refactor dropping `-e svg` | — | both compile tests fail with `mmdc: expected -e svg, got: ...` |

## Verification

- `go test ./internal/mermaid/ -v` — both shim-driven tests pass after the
  enforced TDD round (they fail first with the argv assertion, pass once
  the flag lands)
- `go build ./... && go vet ./... && go test ./...` — all green, vet clean
- `go run ./cmd/mdsic-issues` — renders without issues/warnings (docs
  sanity pass)

## Issue

Implements issue 22's recommended direction; narrows 25, keeps 24 open as
fallback. Issues are intentionally not moved to `docs/issues/closed/` in
this change.
