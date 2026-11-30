# PR: `mdsick` → `mdsic` — project rename (issue 21)

## Summary

Renames the project from `mdsick` to `mdsic` so the name carries the
intended Latin wordplay — *sic* ("markdown ? and so ?") — instead of
accidentally reading as "markdown is sick". The GitHub repository was
renamed first; this change brings the Go module path and every
user-visible string in line with it. No runtime behavior changes: the
same three binaries do the same things under new names.

## What changed

### 1. Module path
`go.mod` module `github.com/malikbenkirane/mdsick` →
`github.com/malikbenkirane/mdsic`. All import lines across the
`internal/` tree and `cmd/` binaries swept in the same atomic change,
so every intermediate state compiles.

### 2. Binary directories and names
- `cmd/mdsick` → `cmd/mdsic`
- `cmd/mdsick-issues` → `cmd/mdsic-issues` (cobra `Use` string updated)
- `cmd/mdsick-reflow` → `cmd/mdsic-reflow` (usage error text and its
  test's literal assertion updated together)

Install lines become:

    go install github.com/malikbenkirane/mdsic/cmd/mdsic@latest
    go install github.com/malikbenkirane/mdsic/cmd/mdsic-issues@latest
    go install github.com/malikbenkirane/mdsic/cmd/mdsic-reflow@latest

### 3. Literals
- `cmd/mdsic/root.go` error prefixes read `mdsic:` (no markdown files,
  mmdc not found on PATH, both preflight variants).
- `cmd/mdsic/mermaidfail_test.go` builds the test helper binary under
  the new name.
- README title, `go install` paths, and usage lines updated.
- AGENTS.md rewritten to describe reality post-rename.

### 4. Deliberately untouched
- `docs/plans/**` and existing issue files keep spelling `mdsick` as
  factual history (plans are re-planned, never edited in place). The
  issues-tool prose-ref tiers do not match bare words, so this raises
  no warnings on the landing page.
- The issues landing page title is derived from the on-disk checkout
  path at runtime; it may still spell the old name on hosts whose outer
  directory says `mdsick`. Host-specific, out of scope.

## Testing
- `go build ./...`, `go vet ./...`, `go test ./...` — all green after
  the rename (14 packages).
- `rg -l 'mdsick' -g '!docs/**'` returns nothing.
- Smoke: `printf 'x\ny\n' | go run ./cmd/mdsic-reflow` → `x y`.

## Migration notes
- GitHub redirects the old repo URL, so old `go install` paths keep
  resolving temporarily; the module proxy may serve the stale path for
  up to ~29 days to anyone who fetched `@latest` before the rename.
- Nothing else migrates: no persisted state, no flags, no output
  format changes — only names.

## Follow-ups
- Close #21 after this lands.

Closes #21
