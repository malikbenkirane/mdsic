# Fix prose issue refs missed by Text-node fragmentation (issue 28)

> **For agentic workers:** REQUIRED SUB-SKILL: use complete-plan-execution to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Issue:** docs/issues/28.md

**Goal:** Make prose linkification (`issue NN`, `#NN`, path refs) survive goldmark's Text-node fragmentation, so `see issue 8.` links even when Linkify splits the paragraph into sibling Text nodes.

**Architecture:** Extend the existing per-Text-node rewrite in `internal/issues/refs.go` to process *runs* of adjacent bare Text siblings: concatenate their values, run the same three regex tiers over the concatenated bytes (order and semantics unchanged), and replace the whole run with the `[String, Link, String…]` sequence. Extend the deferred `edit` record to also drop the non-first Text nodes of a replaced run. Line-break-flagged Text nodes terminate runs (they render their own newline).

**Tech stack:** Go, goldmark v1.8.2, existing repo test harness (`renderIssues` helper in `internal/issues/refs_test.go`).

---

## Background the implementer needs

- `internal/issues/refs.go` transforms `*ast.Text` nodes today: `rewriteText` takes `n.Segment.Value(src)` and regexes it. goldmark v1.8.2's Linkify splits `see issue 8.\n` into two sibling Text nodes (`see issue`, ` 8.`), so no single node contains `issue 8` and the regex silently matches nothing (no warning, no link).
- The transform collects `edit{parent, old, new []ast.Node}` records during the walk and applies them **after** the walk (mutating the AST mid-walk is unsafe). `drop` nodes must use the same deferred flow.
- goldmark `ast.Text` has exported `SoftLineBreak bool` / `HardLineBreak bool` fields; the renderer emits the newline from those flags, not from the segment bytes.
- Existing helper for tests: `renderIssues(t *testing.T, ix *issues.Index, src string) (string, []issues.Warning)` in `internal/issues/refs_test.go:14`. Tests are table-driven where natural.
- Commands: `go test ./internal/issues/`, full gate `go test ./... && go vet ./... && golangci-lint run ./...`.
- VCS is **jj** (core-commands skill): every commit step is mktemp → Read → Write → `jj describe --stdin < <path> && rm <path>` — never `jj describe -m`, never git, never heredocs.
- Commit messages follow caveman-commit: conventional commits, `≤50` chars subject, body only if the "why" is not obvious.

---

### Task 1: Reproduce the fragmentation miss in a failing test

**Files:**
- Modify: `internal/issues/refs_test.go`

- [ ] **Step 1: Write the failing test**

Append to `internal/issues/refs_test.go`:

```go
func TestFragmentedTextRuns(t *testing.T) {
	ix := issues.NewIndex([]issues.Row{{Number: 2}, {Number: 8}}, nil)

	t.Run("trailing period, match at end of node", func(t *testing.T) {
		out, warns := renderIssues(t, ix, "see issue 8.\n")
		if !strings.Contains(out, `<a href="8.html">issue 8</a>.`) {
			t.Fatalf("fragmented prose ref not linked:\n%s", out)
		}
		if len(warns) != 0 {
			t.Fatalf("unexpected warnings: %v", warns)
		}
	})

	t.Run("fragmented around inline markup, karen corpus shape", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "([mint-at-betty], detailed in issue 2).\n")
		if !strings.Contains(out, `<a href="2.html">issue 2</a>`) {
			t.Fatalf("fragmented karen-shape ref not linked:\n%s", out)
		}
	})

	t.Run("unresolvable ref still warns when fragmented", func(t *testing.T) {
		_, warns := renderIssues(t, ix, "see issue 9 currently, and later.\n")
		if len(warns) != 1 || warns[0] != (issues.Warning{Source: "9.md", Ref: "9"}) {
			t.Fatalf("fragmented miss away from matching node must still warn, got: %v", warns)
		}
	})
}
```

Notes: the third case uses a source where `issue 9` sits mid-node today (it already warns); it pins the warning behavior so the merge refactor cannot drop it. The first two fail before the fix.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/issues/ -run TestFragmentedTextRuns -v`
Expected: the `trailing period` and `karen shape` subtests FAIL (output shows plain `issue 8` / `issue 2` text), the `still warns` subtest PASSES.

- [ ] **Step 3: Commit with caveman-commit**

Message:

```
test(issues): pin fragmented prose ref misses
```

Sequence: `mktemp` → Read the temp file → Write the message above → `jj describe --stdin < "/tmp/tmp.XXXXXX" && rm "/tmp/tmp.XXXXXX" && jj new`.

---

### Task 2: Merge adjacent bare Text siblings before matching

**Files:**
- Modify: `internal/issues/refs.go` (`edit` struct ~line 30, `Transform` walk ~line 138, `rewriteText` ~line 156)

- [ ] **Step 1: Extend the `edit` record with dropped nodes**

Replace the `edit` struct:

```go
type edit struct {
	parent ast.Node
	old    ast.Node
	new    []ast.Node
	drop   []ast.Node // non-first Text nodes of a merged run, to unlink
}
```

- [ ] **Step 2: Remove the matched run's siblings during application**

In `Transform`, the application loop is currently:

```go
	for _, e := range t.edits {
		parent := e.parent
		parent.ReplaceChild(parent, e.old, e.new[0])
		prev := e.new[0]
		for _, extra := range e.new[1:] {
			parent.InsertAfter(parent, prev, extra)
			prev = extra
		}
	}
```

Change it to:

```go
	for _, e := range t.edits {
		parent := e.parent
		parent.ReplaceChild(parent, e.old, e.new[0])
		prev := e.new[0]
		for _, extra := range e.new[1:] {
			parent.InsertAfter(parent, prev, extra)
			prev = extra
		}
		for _, gone := range e.drop {
			parent.RemoveChild(parent, gone)
		}
	}
```

- [ ] **Step 3: Replace per-node matching with run matching**

Replace `rewriteText` entirely with:

```go
func (t *Transformer) rewriteText(n *ast.Text, reader text.Reader) []ast.Node {
	if prev := n.PreviousSibling(); prev != nil {
		if pt, ok := prev.(*ast.Text); ok && !pt.SoftLineBreak && !pt.HardLineBreak {
			return nil // this node is already inside the run that started earlier
		}
	}
	src := reader.Source()
	run := []*ast.Text{n}
	var val []byte
	val = append(val, n.Segment.Value(src)...)
	for cur := n.NextSibling(); cur != nil; cur = cur.NextSibling() {
		next, ok := cur.(*ast.Text)
		if !ok || next.SoftLineBreak || next.HardLineBreak {
			break
		}
		val = append(val, next.Segment.Value(src)...)
		run = append(run, next)
	}
	nodes := t.splitAndLink(val, hashRe, 2, true)
	if nodes == nil {
		nodes = t.splitAndLink(val, pathRe, 1, false)
	}
	if nodes == nil {
		nodes = t.splitAndLink(val, issueRe, 2, false)
	}
	if nodes == nil || len(run) == 1 {
		return nodes
	}
	return t.fork(nodes, run)
}

// fork records the siblings of a merged run as dropped so the applied
// edit removes them; it returns the replacement nodes unchanged.
func (t *Transformer) fork(nodes []ast.Node, run []*ast.Text) []ast.Node {
	t.edits[len(t.edits)-1].drop = run[1:]
	return nodes
}
```

Two things this preserves that the plan forbids breaking:

1. **Only contiguous bare Text nodes merge.** Any other inline node (Link, CodeSpan, Emphasis, AutoLink) or a line-break-flagged Text terminates the run — the flagged node keeps its own flags and renders its newline.
2. **Continuation nodes are inert.** A Text whose previous sibling is an unflagged Text returns nil (it belongs to an earlier run). The check looks at the *flags of the previous node*, so a run-ending flagged Text correctly starts its own run when the walk reaches it.

The `fork` helper attaches the drops to the edit most recently pushed by the `*ast.Text` case in `Transform`:

```go
		case *ast.Text:
			if nodes := t.rewriteText(n, reader); nodes != nil {
				parent := n.Parent()
				t.edits = append(t.edits, edit{parent: parent, old: n, new: nodes})
			}
```

`rewriteText`'s non-nil-but-unmatched-NIL contract is unchanged: nodes are non nil exactly when a tier matched, and the edit push happens right after, so `t.edits[len-1]` is that edit. (If any future code path pushes an edit between the two, fold `drop`s into the same selector explicitly.)

- [ ] **Step 4: Run the tests**

Run: `go test ./internal/issues/ -run TestFragmentedTextRuns -v`
Expected: all three subtests PASS.

Run: `go test ./internal/issues/`
Expected: PASS — the existing `TestRewrites` cases (`hash ref in prose`, `prose issue phrase`, mid-node matches, code-fence skip, code-span rewrite) exercise `len(run) == 1`, i.e. the untouched single-node path.

- [ ] **Step 5: Commit with caveman-commit**

Message:

```
fix(issues): link prose refs across sibling text nodes
```

Sequence: `mktemp` → Read → Write the message → `jj describe --stdin < "/tmp/tmp.XXXXXX" && rm "/tmp/tmp.XXXXXX" && jj new`.

---

### Task 3: Regression table for boundary hazards

**Files:**
- Modify: `internal/issues/refs_test.go`

- [ ] **Step 1: Add the boundary cases**

Append:

```go
func TestFragmentationBoundaries(t *testing.T) {
	ix := issues.NewIndex([]issues.Row{{Number: 8}}, nil)

	t.Run("emphasis breaks a single issue phrase", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "only *issue 8* matters\n")
		if strings.Count(out, `<a href="8.html">`) != 1 {
			t.Fatalf("emphasis-wrapped phrase not linked exactly once:\n%s", out)
		}
	})

	t.Run("hard break stops the merged run", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "ref issue 8\\\nmore prose\n")
		if !strings.Contains(out, `<a href="8.html">issue 8</a>`) {
			t.Fatalf("hard-break split ref not linked:\n%s", out)
		}
		if !strings.Contains(out, "<br />") && !strings.Contains(out, "<br>") {
			t.Fatalf("hard break lost by rewrite:\n%s", out)
		}
	})

	t.Run("autolink sibling does not swallow prose", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "see http://example.com and issue 8.\n")
		if !strings.Contains(out, `<a href="8.html">issue 8</a>`) {
			t.Fatalf("prose after autolink sibling not linked:\n%s", out)
		}
	})

	t.Run("code span sibling unaffected", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "path `8.md` then issue 8.\n")
		if strings.Count(out, `href="8.html"`) != 2 {
			t.Fatalf("code span sibling run disturbed:\n%s", out)
		}
	})
}
```

Rationale per case: emphasis/autolink/code span verify non-Text inline siblings terminate runs without being disturbed; the hard-break case verifies a flagged Text ends one run and its newline survives (renderer `<br/>`). If the hard-break case exposes that goldmark renders the break differently, adjust the expectation to the actual serialized break, not the matching logic.

- [ ] **Step 2: Run the tests**

Run: `go test ./internal/issues/ -run TestFragmentationBoundaries -v`
Expected: PASS. If `autolink` fails, examine the split with the debug dump from the plan's Background (register a priority-50 debug transformer printing Text node values) — do not `break` twice on AutoLink siblings; AutoLink is not a `*ast.Text`, so the existing single break condition already handles it.

- [ ] **Step 3: Commit with caveman-commit**

Message:

```
test(issues): fragmentation boundary regression table
```

Sequence: `mktemp` → Read → Write → `jj describe --stdin < "/tmp/tmp.XXXXXX" && rm "/tmp/tmp.XXXXXX" && jj new`.

---

### Task 4: Full gate and real-corpus verification

**Files:** none modified; verification only.

- [ ] **Step 1: Full test, vet, lint**

Run: `go test ./... && go vet ./...`
Expected: PASS. `golangci-lint run ./...` — exactly the known accepted QF1012 warning at `internal/workspace/workspace.go:73`, nothing new in `internal/issues/`.

- [ ] **Step 2: Verify against the motivating corpus**

Run:

```bash
go build -o /tmp/mdsic-issues ./cmd/mdsic-issues
cd ~/dev/karen/eriny && /tmp/mdsic-issues >/dev/null 2>&1
grep -c 'href="2.html">issue 2</a>' <workspace>/1.html
```

(wrap the workspace path printed by the run on stderr). Expected: the two previously-unlinked `issue 2` occurrences of `docs/issues/1.md` now both match.

- [ ] **Step 3: Close the issue**

When all steps pass: describe with

```
fix(issues): prose refs across fragmented sibling text nodes

goldmark Linkify splits paragraphs into sibling Text nodes, so
the lexical tiers never saw `issue NN`. Merge contiguous bare
Text siblings before matching; flagged Texts end runs.

Closes docs/issues/28.md
```

via the core-commands temp-file sequence (`mktemp` → Read → Write → `jj describe --stdin < <path> && rm <path>`; do **not** `jj new` on the final commit). Record deviations of the actual run from this plan in `deviations.md` inside this plan dir, per `docs/plans/` convention.

---

## Self-review checklist (executed before save)

- Issue 28's success criteria are covered: end-node linking (Task 1), karen corpus contexts (Tasks 1 & 4), code-fence/code-span non-regression (Task 2 existing tests + Task 3), fragmentation-adjacent table (Task 3). Warn-on-unresolved preserved (Task 1 subtest 3).
- No placeholders; every code block is the real replacement content.
- Signatures consistent: `fork(nodes []ast.Node, run []*ast.Text) []ast.Node` defined in Task 2 and only used there.
- Known risk stated in Task 2 for the `edits[len-1]` sequencing assumption, with the remedy if it breaks.
