# Issue-Page Title Composition Flip Implementation Plan

**Issue:** docs/issues/54.md — Per-issue `<title>` should read `[<run title>] Issue NN` instead of `Issue NN [<run title>]`; empty run title yields plain `Issue NN`.

> **For agentic workers:** REQUIRED SUB-SKILL: Use supervised-plan-execution to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Compose each flattened issue page's browser-tab title as `[<run title>] Issue NN` (brackets dropped when there is no run title), leaving everything else untouched.

**Architecture:** One new issues-specific composer (pure string transform, `func issuePageTitle(number int, runTitle string) string`) living next to its caller in `cmd/mdsic-issues`, table-driven tests beside it. `cmd/mdsic-issues/main.go:70` switches from `workspace.PageTitle` to the composer; the existing `cmd/mdsic-issues/run_test.go:133` assertion flips. `workspace.PageTitle` and `cmd/mdsic` stay exactly as they are.

**Tech Stack:** Go 1.26, stdlib `fmt`; tests via `go test`.

**Scope guards (from the issue):**
- Only the per-issue `<title>` element changes. Page body, `<h1>`s, index page (`index.go` keeps its own `<title>`), and warnings table: untouched.
- `workspace.PageTitle` (`internal/workspace/workspace.go:110`) and its `cmd/mdsic` call site (`cmd/mdsic/root.go:128`): untouched.
- `workspace.PageTitle` import may drop out of `cmd/mdsic-issues/main.go` entirely if it has no other use — check and remove if unused.

---

### Task 1: Add `issuePageTitle` composer with table-driven tests

**Files:**
- Modify: `cmd/mdsic-issues/main.go` (append composer near `defaultTitle`, ~line 107)
- Test: `cmd/mdsic-issues/run_test.go` (append `TestIssuePageTitle`)

- [x] **Step 1: Write the failing test**

Append to `cmd/mdsic-issues/run_test.go` (match the file's existing style; it uses plain `if got != want`):

```go
func TestIssuePageTitle(t *testing.T) {
	tests := []struct {
		name     string
		number   int
		runTitle string
		want     string
	}{
		{"run title present", 43, "mdsic/dev Issues", "[mdsic/dev Issues] Issue 43"},
		{"positional override", 21, "Custom", "[Custom] Issue 21"},
		{"empty run title", 43, "", "Issue 43"},
	}
	for _, test := range tests {
		if got := issuePageTitle(test.number, test.runTitle); got != test.want {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
}
```

- [x] **Step 2: Run test to verify it fails**

Run: `go test ./cmd/mdsic-issues -run TestIssuePageTitle -v`
Expected: FAIL — `undefined: issuePageTitle` (compile error).

- [x] **Step 3: Write the composer**

In `cmd/mdsic-issues/main.go`, immediately above `defaultTitle` (line ~107), add:

```go
// issuePageTitle composes a per-issue browser-tab title: the run title
// first, then the issue number. An empty run title drops the brackets
// entirely rather than leaving "[] Issue N" residue.
func issuePageTitle(number int, runTitle string) string {
	if runTitle == "" {
		return fmt.Sprintf("Issue %d", number)
	}
	return fmt.Sprintf("[%s] Issue %d", runTitle, number)
}
```

- [x] **Step 4: Run test to verify it passes**

Run: `go test ./cmd/mdsic-issues -run TestIssuePageTitle -v`
Expected: PASS.

- [x] **Step 5: Commit with caveman-commit**

Use `caveman-commit` for the message content, then the commit sequence from `core-commands`:

1. `mktemp`
2. Read the temp file (required even though empty)
3. Write the commit message to the temp file (subject: `feat(issues): add per-issue title composer`, body explains the `[run] Issue NN` format choice)
4. `jj describe --stdin < "/tmp/tmp.XXXXXX" && rm "/tmp/tmp.XXXXXX"`

---

### Task 2: Wire composer into `build` and update the old-format test

**Files:**
- Modify: `cmd/mdsic-issues/main.go:70`
- Modify: `cmd/mdsic-issues/run_test.go:133`

- [x] **Step 1: Update the existing test expectation first (TDD: it should fail against current code)**

In `cmd/mdsic-issues/run_test.go:133`, change:

```go
	want := fmt.Sprintf("<title>Issue 21 [%s]</title>", defaultTitle(root))
```

to:

```go
	want := fmt.Sprintf("<title>[%s] Issue 21</title>", defaultTitle(root))
```

- [x] **Step 2: Run the test to verify it fails**

Run: `go test ./cmd/mdsic-issues -run TestBuild -v` (if the enclosing test is named differently, run the exact test containing line 133; check its func name first)
Expected: FAIL — page still contains `Issue 21 [<repo>/<two> Issues]`.

- [x] **Step 3: Switch the call site**

In `cmd/mdsic-issues/main.go:70`, change:

```go
			pageTitle := workspace.PageTitle(fmt.Sprintf("Issue %d", row.Number), title)
```

to:

```go
			pageTitle := issuePageTitle(row.Number, title)
```

- [x] **Step 4: Clean up the import if now unused**

`workspace` is still used (`workspace.TempWorkspace()`, `workspace.RenderFile`, `workspace.StyleRef` etc.), so no import change is expected. Verify with: `go vet ./cmd/mdsic-issues`. If `workspace` were somehow unused (it is not), the vet/build error would show it.

- [x] **Step 5: Run full suite + vet + lint**

Run: `go build ./... && go test ./... && go vet ./... && golangci-lint run ./...`
Expected: all pass. `golangci-lint` must show only the one known accepted warning (QF1012 at `internal/workspace/workspace.go:73`).

- [x] **Step 6: Verify end-to-end visually**

Run: `go run ./cmd/mdsic-issues` from the repo root, then check a rendered page in `docs/issues` output or, quicker, grep the emitted HTML:

`grep -h "<title>" /tmp/wanted/NN.html` — confirm titles read `(<repo> Issues") Issue NN]` in the `[...] Issue NN` shape. If `build` prints the temp dir to stderr, use that path.

Expected per issue: `<title>[<parent/repo> Issues] Issue 43</title>`; index title unchanged (`<parent/repo Issues>` plain).

- [x] **Step 7: Commit with caveman-commit**

Use `caveman-commit` for the message content, then the commit sequence from `core-commands`:

1. `mktemp`
2. Read the temp file (required even though empty)
3. Write the commit message to the temp file (subject: `fix(issues): compose per-issue title as [<run title>] Issue NN`)
4. `jj describe --stdin < "/tmp/tmp.XXXXXX" && rm "/tmp/tmp.XXXXXX" && jj new`

---

## Self-Review

**1. Spec coverage:**
- `[<run title>] Issue NN` format → Task 1 Step 3 + Task 2 Step 3. ✓
- Empty run title → `Issue NN`, no `[]` residue → Task 1 test case `"empty run title"`. ✓
- Only `<title>` affected; body/h1/index/warnings untouched → Task 2 keeps all other call sites; run_test.go's non-title assertions (heads, hrefs, warnings) stay and act as regression guards. ✓
- `cmd/mdsic` `PageTitle` unchanged → no edits to `internal/workspace/` or `cmd/mdsic/`. ✓
- Own composer + table-driven tests in `cmd/mdsic-issues` → Task 1. ✓
- Old `Issue NN [repo Issues]` assertions updated → Task 2 Step 1 (`run_test.go:133` is the only such assertion; `index_test.go:43` tests the index title, which intentionally keeps its format). ✓

**2. Placeholder scan:** All steps contain full code or exact commands. No TBDs. ✓

**3. Type consistency:** Composer signature `issuePageTitle(number int, runTitle string) string` is used identically in Task 1 test and Task 2 call site. `fmt` is already imported in both files. ✓
