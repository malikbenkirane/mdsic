# Page titles in `base [run title]` form (issue 35) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use supervised-plan-execution to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Issue:** docs/issues/35.md

**Goal:** Batch pages get `<title>bob [some title]</title>`, issue pages get `<title>Issue 1 [Repo title]</title>`, page titles are HTML-escaped inside `RenderFile`, and stdin mode keeps its title unchanged.

**Architecture:** One composition helper (`workspace.PageTitle`) shared by both CLIs, one shell fix (`RenderFile` escapes the title it writes), then two call-site updates. No new packages; all behavior changes are in the HTML shell and the two render loops.

**Tech Stack:** Go 1.26, goldmark, Jujutsu VCS (`jj describe --stdin` via core-commands; never git).

**Fact check of current behavior (verified while writing):**

- `internal/workspace/workspace.go:76` writes `<title>%[4]s</title>` **raw** — there is no escaping anywhere for page titles today (the AGENTS.md claim about stdin-mode pre-escaping is stale; `internal/workspace/workspace_test.go:46-54` even asserts the raw form `Out & Title`). Moving escaping into `RenderFile` means adding it, and `workspace_test.go` flips to the escaped expectation.
- `cmd/mdsic/root.go:128`: `workspace.RenderFile(base+".html", base, ...)` — batch page title is the base without extension.
- `cmd/mdsic-issues/main.go:69-70`: `workspace.RenderFile(name, row.Base, ...)` — issue page title is the full filename `NN.md`.
- `cmd/mdsic/root.go:170-171`: `openPage` is a package-level `var`, swappable in tests.
- Batch mode always calls `checkMmdcBatch()` (`cmd/mdsic/root.go:99`), so a `runDir` test needs the fake `mmdc` shim from `cmd/mdsic/e2e_test.go` (same package).
- `issues.defaultTitle` (`cmd/mdsic-issues/main.go:107-109`) is `Base(Dir(root)) + "/" + Base(root) + " Issues"` and is never empty.

**Legend decisions carried in (from the grill-me session):**

- [**bracket-form**] batch page title: `base [run title]`, extension dropped
- [**issues-prefix**] issue page title: `Issue N [title]`
- [**empty-title-fallback**] empty run title → bare base, no brackets
- [**escaping**] `RenderFile` escapes its `<title>`; no call-site escaping anywhere
- [**stdin-scope**] stdin mode untouched in format (it inherits `RenderFile` escaping implicitly)

---

### Task 1: Escape the page title inside `RenderFile`

**Files:**
- Modify: `internal/workspace/workspace.go:73-91` (shell template + imports)
- Test: `internal/workspace/workspace_test.go:38-66`

- [ ] **Step 1: Update the failing test**

In `internal/workspace/workspace_test.go`, change `TestRenderFileWritesShellAndBody` to pass (and expect) hostile markup. Current call is:

```go
if err := RenderFile("out.html", "Out & Title", md, source, doc); err != nil {
```

Replace with:

```go
if err := RenderFile("out.html", "Out & <Title>", md, source, doc); err != nil {
```

And replace the assertion (note the stale "missing escaped title" message now becomes accurate):

```go
if !strings.Contains(s, "<title>Out &amp; &lt;Title&gt;</title>") {
	t.Fatalf("missing escaped title:\n%s", s)
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/workspace -run TestRenderFileWritesShellAndBody -v`
Expected: FAIL — the page contains the raw `<title>Out & <Title></title>` so the `strings.Contains` check misses.

- [ ] **Step 3: Implement escaping in `RenderFile`**

In `internal/workspace/workspace.go`, add `"html"` to the import block, then change the template argument at line 88 from:

```go
StyleRef, PaddingHorizontal, PaddingVertical, title,
```

to:

```go
StyleRef, PaddingHorizontal, PaddingVertical, html.EscapeString(title),
```

The `<title>%[4]s</title>` template line itself stays as is. Leave the `WriteString(fmt.Sprintf(...))` form alone — the QF1012 warning there is the one accepted lint finding.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/workspace -run TestRenderFileWritesShellAndBody -v`
Expected: PASS. Also run `go test ./...` — `cmd/mdsic` and `cmd/mdsic-issues` tests are unaffected (their fixture titles contain no markup) and this proves it before either call site changes.

- [ ] **Step 5: Fix AGENTS.md's stale escaping claim**

In `AGENTS.md`, find the bullet reading "…the title is HTML-escaped before use." (in the `cmd/mdsic` title-gotchas bullet) and replace that clause with: "the title is HTML-escaped inside `workspace.RenderFile`." Keep the rest of the bullet intact.

- [ ] **Step 6: Commit**

Use `caveman-commit` for message content, then the core-commands sequence: `mktemp`, Read the temp file, Write the message, `jj describe --stdin < "/tmp/tmp.XXXXXX" && rm "/tmp/tmp.XXXXXX" && jj new`.

Subject: `fix(workspace): escape page titles in RenderFile`

Body:
```
Page titles were written raw into the HTML shell; titles carrying
markup produced malformed documents. Escaping now lives in the one
place every page shell is written.
```

---

### Task 2: Add `workspace.PageTitle(base, runTitle)`

**Files:**
- Modify: `internal/workspace/workspace.go` (new exported func, after `RenderFile` ends near line 105)
- Test: `internal/workspace/workspace_test.go` (new table-driven test, matching `toc/toc_test.go` style)

- [ ] **Step 1: Write the failing test**

Append to `internal/workspace/workspace_test.go`:

```go
func TestPageTitle(t *testing.T) {
	cases := []struct {
		name string
		base string
		run  string
		want string
	}{
		{name: "run title", base: "bob", run: "some title", want: "bob [some title]"},
		{name: "empty run title", base: "bob", run: "", want: "bob"},
		{name: "issue page", base: "Issue 1", run: "dev Issues", want: "Issue 1 [dev Issues]"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := PageTitle(test.base, test.run); got != test.want {
				t.Fatalf("unexpected page title:\ngot  %q\nexp  %q", got, test.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/workspace -run TestPageTitle -v`
Expected: FAIL — `PageTitle` is undefined (compile error).

- [ ] **Step 3: Implement the helper**

Append to `internal/workspace/workspace.go` (documented why, not what):

```go
// PageTitle composes an indexed page's title from its base name and the
// run title. An empty run title keeps the plain base: brackets without
// content read as malformed, and the result matches the pre-change title.
func PageTitle(base, runTitle string) string {
	if runTitle == "" {
		return base
	}
	return base + " [" + runTitle + "]"
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/workspace -run TestPageTitle -v`
Expected: PASS.

- [ ] **Step 5: Commit**

`mktemp`, Read, Write, `jj describe --stdin < "/tmp/tmp.XXXXXX" && rm "/tmp/tmp.XXXXXX" && jj new`.

Subject: `feat(workspace): add PageTitle helper`
No body needed — subject is self-explanatory.

---

### Task 3: Batch mode composes per-file titles

**Files:**
- Modify: `cmd/mdsic/root.go:123-131` (the render loop)
- Test: `cmd/mdsic/root_test.go` (new `TestRunDirPageTitles`)

- [ ] **Step 1: Write the failing test**

Append to `cmd/mdsic/root_test.go`. It reuses the package-level fake `mmdc` shim `writeCountingShim` from `cmd/mdsic/e2e_test.go` and swaps the `openPage` var to learn the temp workspace path. `runDir` returns before the caller chdirs back, so file reads go through the captured path. Add `strings` to the import block if missing (`os`, `path/filepath`, `testing` are already there):

```go
func TestRunDirPageTitles(t *testing.T) {
	writeCountingShim(t)
	t.Setenv("MDSIC_NO_OPEN", "1")

	run := func(t *testing.T, title string) string {
		t.Helper()
		if err := os.Chdir(t.TempDir()); err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{
			"bob.md": "# Bob doc\n\nbody\n",
			"fap.md": "# Fap doc\n\nbody\n",
		} {
			if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var opened string
		prev := openPage
		openPage = func(p string) error { opened = p; return nil }
		t.Cleanup(func() { openPage = prev })
		if err := runDir(title); err != nil {
			t.Fatalf("runDir(%q): %v", title, err)
		}
		return filepath.Dir(opened)
	}

	tmp := run(t, "some title")
	for base, want := range map[string]string{
		"bob": "<title>bob [some title]</title>",
		"fap": "<title>fap [some title]</title>",
	} {
		page, err := os.ReadFile(filepath.Join(tmp, base+".html"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(page), want) {
			t.Fatalf("unexpected page title in %s:\n%s", base+".html", page)
		}
	}
}

func TestRunDirEmptyTitleFallsBack(t *testing.T) {
	writeCountingShim(t)
	t.Setenv("MDSIC_NO_OPEN", "1")

	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("bob.md", []byte("# Bob doc\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var opened string
	prev := openPage
	openPage = func(p string) error { opened = p; return nil }
	t.Cleanup(func() { openPage = prev })

	if err := runDir(""); err != nil {
		t.Fatal(err)
	}

	page, err := os.ReadFile(filepath.Join(filepath.Dir(opened), "bob.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "<title>bob</title>") {
		t.Fatalf("unexpected bare-base fallback:\n%s", page)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./cmd/mdsic -run 'TestRunDir' -v`
Expected: FAIL — batch pages are titled `<title>bob</title>`, so the `some title` assertions miss.

- [ ] **Step 3: Compose the title at the render site**

In `cmd/mdsic/root.go`, change lines 123 and 128 within the loop:

```go
		base := strings.TrimSuffix(file, filepath.Ext(file))

		md := markdown.New()
		doc := md.Parser().Parse(text.NewReader(source))

		if err := workspace.RenderFile(base+".html", workspace.PageTitle(base, title), md, source, doc); err != nil {
```

`markdown`, `strings`, `filepath`, and `workspace` are already imported; nothing new is needed.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./cmd/mdsic -run 'TestRunDir' -v`
Expected: PASS (both tests).

- [ ] **Step 5: Run the full suite**

Run: `go test ./...`
Expected: PASS — `TestWriteIndex` (index rows, unrelated to page titles) and the stdin e2e tests are untouched.

- [ ] **Step 6: Commit**

`mktemp`, Read, Write, `jj describe --stdin < "/tmp/tmp.XXXXXX" && rm "/tmp/tmp.XXXXXX" && jj new`.

Subject: `feat(cmd): batch pages titled base [run title]`

Body:
```
Indexed batch pages previously carried only the filename, losing all
trace of which run produced them.
```

---

### Task 4: Issue pages titled `Issue N [title]`

**Files:**
- Modify: `cmd/mdsic-issues/main.go:67-73`
- Test: `cmd/mdsic-issues/run_test.go` (`TestBuild`, assertions added after line 130)

- [ ] **Step 1: Write the failing test**

In `cmd/mdsic-issues/run_test.go`, after the existing `page10` assertions (line 130) and before the closing brace of `TestBuild`, add:

```go
	want := fmt.Sprintf("<title>Issue 21 [%s]</title>", defaultTitle(root))
	if !strings.Contains(page21, want) {
		t.Fatalf("unexpected issue page title, want %q in:\n%s", want, page21)
	}
```

If `fmt` is not already imported in the file, add it to the import block (the file already imports `strings`; `defaultTitle` is package-local).

Also extend `cmd/mdsic-issues/index_test.go`'s row-fixture expectations? No: `Row.Base` ("NN.md") is only used for page titles today, and this change removes that use — leaving the fixture as `Base: "21.md"` keeps `Row` contract unchanged and `TestWriteIssuesIndex` untouched.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./cmd/mdsic-issues -run TestBuild -v`
Expected: FAIL — the page title is `<title>21.md [...Issues]</title>`.

- [ ] **Step 3: Compose the title at the render site**

In `cmd/mdsic-issues/main.go`, change lines 69-70 from:

```go
			name := fmt.Sprintf("%d.html", row.Number)
			if err := workspace.RenderFile(name, row.Base, md, source, doc); err != nil {
```

to:

```go
			name := fmt.Sprintf("%d.html", row.Number)
			pageTitle := workspace.PageTitle(fmt.Sprintf("Issue %d", row.Number), title)
			if err := workspace.RenderFile(name, pageTitle, md, source, doc); err != nil {
```

`fmt` and `workspace` are already imported (`title` is the in-scope index title from `build`'s line 42-44; it is never empty, so `Row.Base` becomes unused here but the `Row` struct field stays — other tiers rely on `Base` for sorting and duplicate detection in `internal/issues/list.go`).

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./cmd/mdsic-issues -run TestBuild -v`
Expected: PASS.

- [ ] **Step 5: Run the full suite plus vet and lint**

Run: `go test ./... && go vet ./... && golangci-lint run ./...`
Expected: tests and vet PASS; lint shows exactly the one accepted QF1012 at `internal/workspace/workspace.go:73` and nothing new.

- [ ] **Step 6: Commit**

`mktemp`, Read, Write, `jj describe --stdin < "/tmp/tmp.XXXXXX" && rm "/tmp/tmp.XXXXXX" && jj new`.

Subject: `feat(issues): issue pages titled Issue N [title]`

Body:
```
Issue pages previously titled themselves with the full filename
(`21.md`); the bracket form now names the run, matching batch mode.
```

---

### Task 5: Close the loop

**Files:**
- Modify: `docs/issues/35.md` (tick the acceptance criteria implicitly satisfied; no checklist exists there, so no edit — skip unless a run fails)

- [ ] **Step 1: Final verification**

Run: `go test ./... && go vet ./... && golangci-lint run ./...`
Expected: clean, modulo the accepted QF1012.

- [ ] **Step 2: Manual smoke (macOS)**

Run: `cd $(mktemp -d) && printf '# Bob\n' > bob.md && printf '# Fap\n' > fap.md && go run ./cmd/mdsic some title`
(absolute path from a clone of the repo)
Expected: browser opens `index.html` titled `some title`; following `bob` opens a page titled `bob [some title]`.

- [ ] **Step 3: No commit for this task** — verification only. If a defect appears, fix it in the owning task's file and amend that task's change via the core-commands sequence.

---

## Self-review notes (done at writing time)

- **Spec coverage:** bracket form (Task 3), `Issue N` form (Task 4), empty-title fallback (Task 2 helper + Task 3 second test), escaping once (Task 1), stdin scope (no task — untouched by construction; `TestEndToEndCacheAndFlags` and the workspace test guard regressions).
- **Type consistency:** `workspace.PageTitle(base, runTitle string) string` is the only new API; both call sites use it with the same argument order.
- **No placeholders:** every code step carries the full code it needs.
