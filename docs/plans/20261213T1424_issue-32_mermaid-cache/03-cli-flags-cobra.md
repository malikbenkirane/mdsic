# 03 — Cobra migration and the cache flags (issue 32)

> **For agentic workers:** REQUIRED SUB-SKILL: Use supervised-plan-execution to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `cmd/mdsic` moves from stdlib `flag` to cobra (no subcommands,
positional title preserved); both `cmd/mdsic` and `cmd/mdsic-issues` gain
`--ignore-cache` (bypass lookup and store for the run) and `--prune-cache`
(wipe all cache entries, print count and bytes freed, exit without
rendering). Backward compatibility: `mdsic <title>` and piped-stdin
rendering behave exactly as before.

**Architecture:** `cmd/mdsic/root.go` keeps its mode selection
(`stdinIsTerminal()` → batch) but owns its flags through a cobra command.
`transformers.IgnoreCache` (from sub-plan 02) is set from the flag in the
command's `RunE` before any rendering. Pruning uses `mermaid.Prune(mermaid.UserDir())`
(from sub-plan 01) and exits before touching the workspace. The cache dir is
resolved behind the same injectable-hook pattern the rest of the repo uses
(`cacheDirFn`), so tests never write into the real user cache —
`os.UserCacheDir()` is not env-redirectable on macOS.

**Tech Stack:** Go stdlib, cobra (`github.com/spf13/cobra`, already the
`mdsic-issues` dependency and now also a `cmd/mdsic` dependency),
`internal/mermaid`, `internal/transformers`.

---

## Legend decisions carried by this sub-plan

- [**prune**] flag-based prune-and-exit on **both** binaries; wipe-all with `count + bytes freed` printed; no age/size policy.
- [**location**] both binaries resolve the dir with `mermaid.UserDir()`; the injected hook exists for tests.
- [**ignore-cache**] both binaries; wiring is `transformers.IgnoreCache = flagsBool` in `RunE` before parsing/rendering.
- [**prune+help**] cobra migration chosen for the generated `--help` text; backward compat is a hard requirement: no flags ⇒ identical output filenames, titles, and `open` behavior as before.
- [**cli-out**] prune output goes to stdout; prune happens before `TempWorkspace()`/chdir, so the cache dir resolution uses no cwd-dependent path.

## Compatibility contract (verify in Task 3)

Run without flags, stdin piped: renders `rendered.html`, title is the
positional arg, opens the page, `index.html` title defaults to `Index`.
Flags shift nothing: registered flags only, title = `strings.Join(args, " ")`
but through cobra (`cmd.Flags().Args()`).

---

### Task 1: Migrate `cmd/mdsic` to cobra

**Files:**
- Modify: `cmd/mdsic/root.go`
- Create: `cmd/mdsic/main_test.go` (or extend the existing test file for this package)

- [ ] **Step 1: Write the failing test (backward-compatibility shape)**

The test drives the cobra command object directly (no `os.Exit`, no `open`
thanks to `MDSIC_NO_OPEN=1`). Where the current package tests call `run()`,
this test calls `execute(args…)` — a small indirection Task 1 introduces.

```go
package main

import (
	"errors"
	"testing"

	"github.com/malikbenkirane/mdsic/internal/mermaid"
)

// extractTitle runs the command in parse-title dry-run mode: it must not
// render. Assert the positional title logic through a tiny exported seam
// (titleFromArgs) introduced in Task 1 Step 3.
func TestTitleFromArgs(t *testing.T) {
	t.Setenv("MDSIC_NO_OPEN", "1")
	got := titleFromArgs([]string{"A", "very", "long", "title"})
	if got != "A very long title" {
		t.Fatalf("title:\ngot  %q\nexp  %q", got, "A very long title")
	}
	if got := titleFromArgs(nil); got != "" {
		t.Fatalf("empty args must yield empty title, got %q", got)
	}
}

func TestCacheDirHook(t *testing.T) {
	dir := t.TempDir()
	prev := cacheDirFn
	cacheDirFn = func() (string, error) { return dir, nil }
	t.Cleanup(func() { cacheDirFn = prev })

	got, err := cacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != dir {
		t.Fatalf("cacheDir:\ngot  %s\nexp  %s", got, dir)
	}
	_ = mermaid.Cache{} // linkage smoke: the mermaid package is the provider
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./cmd/mdsic/ -run 'TestTitleFromArgs|TestCacheDirHook' -v`
Expected: FAIL — `undefined: titleFromArgs` / `undefined: cacheDirFn`.

- [ ] **Step 3: Rewrite the binary's entry point**

Replace the flag-driven parts of `cmd/mdsic/root.go`. The full new
command/entry code (functions `run`, `runDir` keep their bodies; what
changes is flag ownership and the new seams `titleFromArgs`, `cacheDir`,
`execute`):

```go
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/malikbenkirane/mdsic/internal/mermaid"
	"github.com/malikbenkirane/mdsic/internal/transformers"
)

var (
	ignoreCache bool
	pruneCache  bool
	cacheDirFn  = mermaid.UserDir
)

func cacheDir() (string, error) { return cacheDirFn() }

func titleFromArgs(args []string) string {
	return strings.Join(args, " ")
}
```

and the command wiring (bottom of the file or in `main.go` — one source of
truth only; the existing `cmd/mdsic/main.go` `main()` calls this):

```go
func newCmd(stdinF *os.File) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mdsic [Title]",
		Args:  cobra.ArbitraryArgs,
		Short: "Render Markdown to GitHub-styled HTML and open it in the browser.",
		Long: `mdsic renders the markdown piped on stdin into rendered.html and
opens it in the browser. With a terminal on stdin, batch-renders every
*.md in the current directory into a fresh temp directory with an index.
Use --prune-cache to wipe the mermaid SVG cache, --ignore-cache to render
without using it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if pruneCache {
				dir, err := cacheDir()
				if err != nil {
					return err
				}
				n, size, err := mermaid.Prune(dir)
				if err != nil {
					return err
				}
				fmt.Printf("removed %d cache entries (%d bytes)\n", n, size)
				return nil
			}
			transformers.IgnoreCache = ignoreCache
			return run(titleFromArgs(cmd.Flags().Args()))
		},
	}
	cmd.Flags().BoolVar(&ignoreCache, "ignore-cache", false, "render without reading or writing the mermaid SVG cache")
	cmd.Flags().BoolVar(&pruneCache, "prune-cache", false, "delete all cached mermaid SVGs, print what was freed, then exit")
	return cmd
}
```

Remove the two `flag.Parse()` calls inside `run`/`runDir` (stdin mode keeps
its `dst` default `rendered.html`; batch keeps `Index`), convert both to
parameters where needed:

- `run(title string) error` — stdin path; `runDir(title string) error` —
  batch path. Each consumes the already-computed title.
- Delete the stdlib `flag`/`strings.Join` plumbing and the old `flag.Args()`
  reads.
- In `cmd/mdsic/main.go`, replace `run()`-invoking bootstrap with
  `if err := newCmd(os.Stdin).Execute(); err != nil { os.Exit(1) }`
  (keep the stdout-vs-stderr print quirk unless a test pins it otherwise).

Keep `stdinIsTerminal()` exactly as-is: mode detection stays independent of
`flag.Parse()` ordering (AGENTS.md gotcha about `flag.Parse()` placement
dissolves because cobra gets the positional args for us).

Note: `stdinF *os.File` in `newCmd`'s signature is unused plumbing; drop it
and keep `os.Stdin` usage as before — cobra does not touch stdin.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go build ./... && go test ./cmd/mdsic/ -v`
Expected: PASS (existing package tests still pass; they invoke `run`/`runDir`
or the built binary — adjust only the call sites whose signature changed).

- [ ] **Step 5: Commit with caveman-commit**

Use `caveman-commit`, then the `core-commands` mktemp + `jj describe --stdin`
sequence. Subject hint: `feat(mdsic): cobra CLI entry with cache dir seam`.

---

### Task 2: Wire `--ignore-cache` and `--prune-cache` into `cmd/mdsic-issues`

**Files:**
- Modify: `cmd/mdsic-issues/main.go`

- [ ] **Step 1: Write the failing test**

Append to `cmd/mdsic-issues/main_test.go` (extend the existing test file;
search for the file that covers `build`; if it is `index_test.go`, add
there):

Search `grep -rn "build(" cmd/mdsic-issues/ --include=*_test.go` first to
find the right test file, then add:

```go
func TestIssuesFlagsWiring(t *testing.T) {
	t.Setenv("MDSIC_NO_OPEN", "1")
	dir := t.TempDir()
	prev := cacheDirFn
	cacheDirFn = func() (string, error) { return dir, nil }
	t.Cleanup(func() { cacheDirFn = prev })

	if err := newIssuesCmd().Execute(); err != nil {
		t.Fatalf("plain run in a repo without docs/issues: %v", err)
	}
	if IgnoreCacheFlag {
		t.Fatal("ignore-cache must default false")
	}
}
```

Do not over-mock: this test exists to pin the flag wiring and the prune
early-exit path; the render path has its own tests.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./cmd/mdsic-issues/ -run TestIssuesFlagsWiring -v`
Expected: FAIL — `undefined: newIssuesCmd` / `IgnoreCacheFlag`.

- [ ] **Step 3: Implement**

In `cmd/mdsic-issues/main.go` add the same seams (`cacheDirFn`/`cacheDir` —
if you find duplication distasteful, promote both to
`internal/mermaid/cache_default.go` with a package-level hook there instead;
choose whichever keeps test seams test-owned):

```go
var (
	issuesIgnoreCache bool
	issuesPruneCache  bool
	cacheDirFn        = mermaid.UserDir
)
```

and inside `main()` extend the existing command:

```go
cmd.Flags().BoolVar(&issuesIgnoreCache, "ignore-cache", false, "render without reading or writing the mermaid SVG cache")
cmd.Flags().BoolVar(&issuesPruneCache, "prune-cache", false, "delete all cached mermaid SVGs, print what was freed, then exit")
```

with the `RunE` starting with:

```go
RunE: func(cmd *cobra.Command, args []string) error {
	if issuesPruneCache {
		dir, err := cacheDirFn()
		if err != nil {
			return err
		}
		n, size, err := mermaid.Prune(dir)
		if err != nil {
			return err
		}
		fmt.Printf("removed %d cache entries (%d bytes)\n", n, size)
		return nil
	}
	transformers.IgnoreCache = issuesIgnoreCache
	// ... existing body unchanged
},
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./cmd/mdsic-issues/ -v`
Expected: PASS.

- [ ] **Step 5: Commit with caveman-commit**

Same `caveman-commit` + `core-commands` mktemp sequence. Subject hint:
`feat(mdsic-issues): --ignore-cache and --prune-cache flags`.

---

### Task 3: E2E flags test and manual verification

**Files:**
- Modify: `cmd/mdsic/root_test.go` (or the package's main test file)

- [ ] **Step 1: Write the failing e2e test**

The full pipeline test: render the same stdin twice with the flag OFF, then
twice with the flag ON, through `newCmd().Execute()` against a piped stdin,
with `MMDCCOUNT` on the shim and an injected cache dir:

```go
func TestEndToEndCacheAndFlags(t *testing.T) {
	count := writeCountingShim(t)
	dir := t.TempDir()
	prev := cacheDirFn
	cacheDirFn = func() (string, error) { return dir, nil }
	t.Cleanup(func() { cacheDirFn = prev })
	t.Setenv("MDSIC_NO_OPEN", "1")

	src := []byte("# doc\n\n```mermaid\ngraph TD; A-->B\n```\n")

	executeOnce := func(t *testing.T, flags ...string) {
		t.Helper()
		cmd := newCmd()
		cmd.SetArgs(append([]string{"rendered html title"}, flags...))
		cmd.SetIn(bytes.NewReader(src))
		cmd.SetOut(io.Discard)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("run %v: %v", flags, err)
		}
	}

	executeOnce(t)
	if n := countLines(t, count); n != 1 {
		t.Fatalf("first run must compile once, counter: %d", n)
	}

	executeOnce(t)
	if n := countLines(t, count); n != 1 {
		t.Fatalf("second identical run must hit the cache, counter: %d", n)
	}

	executeOnce(t, "--ignore-cache")
	if n := countLines(t, count); n != 2 {
		t.Fatalf("--ignore-cache must recompile, counter: %d", n)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./cmd/mdsic/ -run TestEndToEndCacheAndFlags -v -timeout 60s`
Expected: FAIL — counter drifts (probe + compile + double compile), meaning
the wiring is not in place yet.

- [ ] **Step 3: Implement (only what the test demands)**

In `cmd/mdsic/root.go` (prune flag is already in Task 1; here the missing
piece is usually the stdin reader plumbing in `executeOnce` → `run`):

- Read stdin from an injected reader, not `os.Stdin`, so the test can pipe:

```go
var stdin = os.Stdin // command reads this; tests swap it

func run(title string) error {
	if stdinIsTerminal() {
		return runDir(title)
	}
	var b bytes.Buffer
	if _, err := io.Copy(&b, stdin); err != nil {
		return err
	}
	source := b.Bytes()

	if err := checkMmdc(source); err != nil {
		return err
	}

	md := markdown.New()
	tmp, err := workspace.TempWorkspace()
	if err != nil {
		return err
	}
	r := text.NewReader(source)
	doc := md.Parser().Parse(r)

	const dst = "rendered.html"
	if err := workspace.RenderFile(dst, title, md, source, doc); err != nil {
		return err
	}
	return openPage(filepath.Join(tmp, dst))
}
```

- The shim counts compiles, and the version probe uses the same shim, so the
  counter should increment by exactly one for one compile (the version probe
  is a separate process invocation of `mmdc` but exits before the increment —
  verify the shim's counter fires only for compile-style invocations as in
  sub-plan 01).

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./cmd/mdsic/ -v -timeout 60s`
Expected: PASS.

- [ ] **Step 5: Manual flag verification (browser-less)**

```sh
cd /tmp && mkdir -p mdsic-manual && cd mdsic-manual
printf '# doc\n\n```mermaid\ngraph TD; A-->B\n```\n' > doc.md
MDSIC_NO_OPEN=1 go run ./cmd/mdsic --prune-cache
MDSIC_NO_OPEN=1 go run ./cmd/mdsic --prune-cache
```

From the repo root (`/Users/malikbenkirane/swarm/mdsic/dev`):

Run: `GOCACHE=off go run ./cmd/mdsic --prune-cache` — expected output shape:
`removed N cache entries (M bytes)` (twice: second run shows the same count
as the first only if a render happened in between; against a fresh cache the
first shows the real count and the second shows 0 after it).

Then the real pipeline check (still from the repo root):

```sh
printf '# doc\n\n```mermaid\ngraph TD; A-->B\n```\n' | MDSIC_NO_OPEN=1 go run ./cmd/mdsic "A cached render"
printf '# doc\n\n```mermaid\ngraph TD; A-->B\n```\n' | MDSIC_NO_OPEN=1 go run ./cmd/mdsic --ignore-cache --prune-cache
```

Expected: the second command prints the prune line (`removed 1 cache entries
(…)` — whatever the cache held) without rendering, exits 0, and leaves the
temp workspace untouched because prune exits before `TempWorkspace()`.

- [ ] **Step 6: Full suite + vet + lint**

Run: `go build ./... && go vet ./... && go test ./... -timeout 180s && golangci-lint run ./...`
Expected: only the accepted QF1012 at `internal/workspace/workspace.go:73`.

- [ ] **Step 7: Commit with caveman-commit**

Same `caveman-commit` + `core-commands` mktemp sequence. Subject hint:
`feat(mdsic): end-to-end cache flags with back-compat runtime`.
