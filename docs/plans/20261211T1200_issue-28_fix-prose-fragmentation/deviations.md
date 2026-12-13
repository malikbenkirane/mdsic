# Deviations — issue 28 plan execution

## goldmark flag accessors (Task 2)

In goldmark v1.8.2 `ast.Text` exposes `SoftLineBreak()`/`HardLineBreak()` as
methods, not exported bool fields as the plan's code snippets assumed. Code
adjusted mechanically.

## `edits[len-1]` contract, replaced with `pendingDrop` (Task 2)

The plan's `fork` attached drops to `t.edits[len(t.edits)-1]`, but the edit is
appended by `Transform` only *after* `rewriteText` returns, so at fork time the
last edit is a prior one (or none). Implemented as a `pendingDrop` field on
`Transformer`: `fork` records the drops, and the `*ast.Text` case consumes
them into the freshly pushed edit.

## Line-break-flagged Texts merge instead of terminating runs (Task 3 fallout)

The plan said a break-flagged Text terminates a run and the boundaries test
expected the ref across a hard break to link *and* the `<br>` to survive —
mutually exclusive as specced: with "ref issue 8\⏎" goldmark splits the
paragraph into `ref issue` + flagged ` 8`, so terminating at the flagged node
leaves no single node containing `issue 8`. Test is authoritative: flagged
Texts now merge into the run (their bytes participate in matching) and the
run ends after them; a flagged node is kept (not dropped) with its segment
emptied so the renderer still emits its newline. The flags-on-prev-sibling
"continuation is inert" check still works unchanged.

## Commit grouping (Tasks 2 & 3)

The flagged-node keep-and-empty change to `refs.go` landed in the Task 3
commit (test + fix) rather than Task 2, since it was driven by the boundaries
test; Task 3's test message commit therefore also carries that fix.
