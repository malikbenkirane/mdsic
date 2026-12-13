# PR: prose issue refs linkified across fragmented sibling Text nodes (issue 28)

## Summary

goldmark's Linkify extension splits paragraphs into sibling `*ast.Text` nodes
(`see issue 8.` becomes `see issue` + ` 8.`), so the lexical rewrite tiers in
`internal/issues/refs.go` never saw `issue NN` inside any single node: the
phrase sat silently unlinked with no warning. This PR rewrites prose matching
to operate on *runs* of adjacent bare Text siblings: concatenate their values,
run the same three regex tiers over the concatenated bytes, and replace the
whole run with the `[String, Link, String…]` sequence. The motivating karen
corpus (`docs/issues/1.md`, two "detailed in issue 2" occurrences) now links
both.

## What changed

### 1. Run matching (`internal/issues/refs.go`)
- `rewriteText` first checks whether the previous sibling is an unflagged,
  non-break Text; if so the node is a continuation of a run that started
  earlier and is skipped (inert), preventing double processing.
- Otherwise it collects the run: only contiguous bare `*ast.Text` siblings
  merge; any other inline node (Link, CodeSpan, Emphasis, AutoLink, …) ends
  the run. A run-ending line-break-flagged Text is absorbed into the value
  and the run stops after it (see deviations).
- Tier matching is unchanged in order, regexes, semantics, and warning
  behavior (`#NN`, then `NN.md`/path, then `issue NN`); a single-node run
  behaves byte-identically to the old per-node path.

### 2. Deferred mutation of run siblings
- `edit` gains a `drop []ast.Node` field; the application loop unlinks the
  dropped siblings after the run is replaced, keeping all AST mutation
  post-walk (the mid-walk mutation constraint of issue 10 still holds).
- Drops travel via a `pendingDrop` field set by `fork` and consumed right
  where the edit is pushed (the plan's `t.edits[len-1]` shortcut was
  unreachable; see deviations).

### 3. Break preservation
A run-ending Text that carries `SoftLineBreak`/`HardLineBreak` is kept (not
dropped) with its segment emptied, so the renderer still emits the `\n`/`<br>`
the flags represent while its bytes are covered by the replacement.

### 4. Tests
- `TestFragmentedTextRuns`: the two pre-fix-failing cases (trailing period at
  node end, karen corpus shape with inline markup next door) plus a pinned
  case proving unresolved refs still warn when fragmented.
- `TestFragmentationBoundaries`: emphasis breaks the phrase but links once;
  hard break merges across and the `<br>` survives; autolink siblings don't
  swallow prose; code spans are rewritten exactly once as before.

## Behavior summary

| Input | Render |
|---|---|
| `see issue 8.` (fragmented) | `see <a href="8.html">issue 8</a>.` |
| `([mint-at-betty], detailed in issue 2).` | second occurrence links like the first |
| `only *issue 8* matters` | phrase inside emphasis links exactly once |
| `ref issue 8\⏎more prose` | link + `<br>` both preserved |
| `see issue 9 currently, and later.` | no link — warning ref `9` |
| fenced code, code spans, existing link dests | unchanged from before |

## Verification

- `go test ./internal/issues/` — new and existing suites pass
- `go test ./...` / `go vet ./...` — clean
- `golangci-lint run ./...` — only the accepted `QF1012` warning
- Real corpus: `mdsic-issues` over `~/dev/karen/eriny`; both
  `<a href="2.html">issue 2</a>` occurrences present in the rendered `1.html`

## Deliberate deviations from the plan

Documented in [deviations.md](./deviations.md). In short: goldmark v1.8.2
exposes the break flags as accessor methods, not fields; `fork` records drops
into a `pendingDrop` field instead of touching `t.edits[len-1]` (the edit is
appended after `rewriteText` returns); break-flagged Texts merge into runs
rather than terminating them, because the hard-break boundary case requires
both the link and the `<br>`.

Also merged in this PR branch: the browser opener / `MDSIC_NO_OPEN` env knob
for the test suite (issue 29), which landed on the same stack after issue 28's
commits.

## Issue

Closes #28. Closes #29.
