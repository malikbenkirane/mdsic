# 02 — Transformer wiring: `<hash>.svg` naming via the cache (issue 32)

> **For agentic workers:** REQUIRED SUB-SKILL: Use supervised-plan-execution to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `Mermaid.Transform` renders every fenced mermaid block through
`mermaid.Cache.CompileCached`: workspace SVG files are named `<hash>.svg`
(replacing `randHex`), cache hits ride the same event/collector/progressbar
discipline, `--ignore-cache` is honored globally, and the dead `svg64`
base64-encoding block is deleted (subset of issue 11).

**Architecture:** `transformers.Mermaid` gains two unexported fields resolved
once per `Transform` call behind an injectable `cacheFn` hook:
`cacheFn func() (*mermaid.Cache, error)` defaults to
`mermaid.UserDir()` → `&Cache{Dir: dir}`; a resolution error is fatal
(infrastructure, not diagram) via the existing `fatal` hook. A package-level
`IgnoreCache bool` flag (readable from `cmd/`) toggles the `ignore` argument.
The per-block `render` path drops `randHex`, `crypto/rand`, and the entire
`svg64` block; the image node's `Destination` becomes `<key>.svg`, written
from the bytes `CompileCached` returns (both hit and miss deliver bytes, so
the "copy into the workspace" invariant is one `os.Create`+`Write` either way).

**Tech Stack:** Go stdlib, goldmark, progressbar/v3, `internal/mermaid`,
fake `mmdc` shell shims on PATH.

---

## Legend decisions carried by this sub-plan

- [**hits**] cache hits flow through the same event/collector/progressbar path as compiles: the transformer never special-cases a hit beyond skipping `Compile`. The user-visible bar behaves identically.
- [**failures**] `*Failure` handling (numbered fail fence + log fence) is untouched; nothing to cache.
- [**svg64**] `internal/transformers/mermaid.go:108-116` (the `svg64`/`bytes.Buffer`/base64 encoder block) is deleted; imports `base64` and `crypto/rand` go with it (`randHex` is deleted together with its only caller).
- [**naming**] SVG filename = `<64-hex key>.svg` relative to cwd. The workspace is chdir'd into **before** parsing, so bare filenames stay valid in image `Destination`s (AGENTS.md order requirement is unchanged).
- [**ignore-cache**] read the flag through `transformers.IgnoreCache` set by the binaries from their cobra flags; transformer tests set the variable in-process (tests in this package never run with `t.Parallel()`; note it in the test file).

## Shared test machinery

Existing `internal/transformers/mermaid_test.go` already chdirs into a temp
dir and PATH-shims `mmdc` (per the issue-10 work). The counting variant from
`01-cache-core.md` is identical here; the counter file path is exported to the
shim through `$MMDCCOUNT`.

**Cache injection in transformer tests.** Every test below closes over a
per-test temp dir through a single helper (put once in `mermaid_test.go`):

```go
func withCache(t *testing.T) *mermaid.Cache {
	t.Helper()
	c := &mermaid.Cache{Dir: t.TempDir()}
	prev := defaultCacheFn
	defaultCacheFn = func() (*mermaid.Cache, error) { return c, nil }
	t.Cleanup(func() { defaultCacheFn = prev })
	return c
}
```

---

### Task 1: `cacheFn`, `IgnoreCache`, and the rewritten `render`

**Files:**
- Modify: `internal/transformers/mermaid.go`
- Modify: `internal/transformers/mermaid_test.go`

- [ ] **Step 1: Write the failing test**

Append to `internal/transformers/mermaid_test.go` (reuse the package's
existing render helpers for building documents; below, `renderDoc(source)`
is whichever helper the file already uses to run `Transform` over a fenced
mermaid doc and return the pre-walk document; wire it to `markdown`-free
direct construction the same way the current tests do):

```go
import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malikbenkirane/mdsic/internal/mermaid"
)

func TestRenderUsesHashNamesAndCache(t *testing.T) {
	c := withCache(t)
	count := writeCountingShim(t)
	src := []byte("```mermaid\ngraph TD; A-->B\n```\n")
	doc := parseDoc(t, src)

	m := &Mermaid{}
	m.Transform(doc, nil, nil, nil) // adapt to the existing helper's invocation shape

	// Workspace sidecar named by the hash key, not random hex.
	matches, err := filepath.Glob("*.svg")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one workspace SVG, got %d", len(matches))
	}
	name := matches[0]
	if len(strings.TrimSuffix(name, ".svg")) != 64 {
		t.Fatalf("workspace SVG should be <64-hex>.svg, got %s", name)
	}
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "<svg") {
		t.Fatalf("workspace SVG is not the rendered diagram: %q", b)
	}

	// Same bytes landed in the cache dir under the same name.
	cb, err := os.ReadFile(filepath.Join(c.Dir, name))
	if err != nil {
		t.Fatalf("cache miss into %s: %v", name, err)
	}
	if !strings.Contains(string(cb), "<svg") {
		t.Fatalf("cache entry is not the rendered diagram: %q", cb)
	}

	// A second identical document must hit the cache: zero new compiles.
	doc = parseDoc(t, src)
	(&Mermaid{}).Transform(doc, nil, nil, nil)
	if n := countLines(t, count); n != 1 {
		t.Fatalf("second identical render must be a cache hit, counter: %d", n)
	}

	// Still exactly one workspace sidecar (same key, same name, overwritten).
	matches, err = filepath.Glob("*.svg")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("second render must reuse the same file, got %d", len(matches))
	}
}

func TestRenderIgnoreCacheCompilesEveryTime(t *testing.T) {
	_ = withCache(t)
	count := writeCountingShim(t)
	prev := IgnoreCache
	IgnoreCache = true
	t.Cleanup(func() { IgnoreCache = prev })

	src := []byte("```mermaid\ngraph TD; A-->B\n```\n")
	for i := 0; i < 2; i++ {
		doc := parseDoc(t, src)
		(&Mermaid{}).Transform(doc, nil, nil, nil)
	}
	if n := countLines(t, count); n != 2 {
		t.Fatalf("ignore-cache must recompile, counter: %d", n)
	}
}

func TestCacheResolutionFailureIsFatal(t *testing.T) {
	prev := defaultCacheFn
	fatalErrs := make(chan []error, 1) // fatal hook intercepted, see below
	defaultCacheFn = func() (*mermaid.Cache, error) { return nil, errors.New("no cache root") }
	t.Cleanup(func() { defaultCacheFn = prev })

	doc := parseDoc(t, []byte("```mermaid\ngraph TD; A-->B\n```\n"))

	var gotExit bool
	prevFatal := fatal
	fatal = func(errs []error) {
		gotExit = true
		close(fatalErrs)
		fatalErrs <- errs
	}
	t.Cleanup(func() { fatal = prevFatal })

	(&Mermaid{}).Transform(doc, text.NewReader(nil), nil, noopParserCtx())
	if !gotExit {
		t.Fatal("cache resolution failure must be fatal infra, not per-block")
	}
}
```

Adaptation note (do this first, before coding): open
`internal/transformers/mermaid_test.go` and reuse its existing document-parse
and Transform-invocation helpers in place of `parseDoc`/the raw
`Transform(...)` calls shown above — the invocation shape here is
illustrative; the assertion targets (filename shape, cache entry existence,
shim counter) are the contract. `writeCountingShim` and `countLines` come
from `internal/mermaid` tests conceptually; the transform package must have
its own copies (different package, no test reuse) with the same content as
`internal/mermaid/cache_test.go`'s `writeCountingShim`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/transformers/ -run 'TestRenderUsesHashNames|TestRenderIgnoreCache|TestCacheResolution' -v -timeout 60s`
Expected: FAIL — `undefined: IgnoreCache` / `undefined: withCache` (the
current implementation still uses `randHex`).

- [ ] **Step 3: Implement the rewiring**

In `internal/transformers/mermaid.go`:

1. Extend the type and add the package-level flag and helpers:

```go
type Mermaid struct {
	event chan event
	ready chan struct{}
	bar   *progressbar.ProgressBar

	cache *mermaid.Cache
}

// IgnoreCache skips cache lookup and store for the whole process; set from
// the binaries' --ignore-cache flag. Not goroutine-parallel safe; tests set
// it before rendering (never with t.Parallel).
var IgnoreCache bool

// defaultCacheFn resolves the process cache; injectable for tests.
var defaultCacheFn = func() (*mermaid.Cache, error) {
	dir, err := mermaid.UserDir()
	if err != nil {
		return nil, err
	}
	return &mermaid.Cache{Dir: dir}, nil
}
```

2. Replace the top of `Transform` (right after the collect-goroutine setup,
before `ast.Walk`):

```go
	cache, cErr := defaultCacheFn()
	if cErr != nil {
		fatal([]error{cErr})
		return
	}
	m.cache = cache
```

3. Replace the whole `render` body (below, complete function):

```go
func (m *Mermaid) render(code []byte, prepare change) {
	key, svg, err := m.cache.CompileCached(code, IgnoreCache)
	if err != nil {
		var fail *mermaid.Failure
		if errors.As(err, &fail) {
			numbered := &codeLiteral{lang: "mermaid"}
			for i, line := range strings.Split(strings.TrimSuffix(string(code), "\n"), "\n") {
				numbered.lines = append(numbered.lines, fmt.Sprintf("%d| %s", i+1, line))
			}
			numbered.SetBlankPreviousLines(prepare.oldChild.HasBlankPreviousLines())

			logFence := &codeLiteral{lang: "text"}
			out := strings.Split(strings.TrimSuffix(string(fail.Output), "\n"), "\n")
			logFence.lines = append(logFence.lines, out...)
			logFence.SetBlankPreviousLines(true)

			m.event <- event{changes: []*change{
				{
					action:   insertAfter,
					parent:   prepare.parent,
					oldChild: prepare.oldChild,
					newChild: logFence,
				},
				{
					action:   setNewChild,
					parent:   prepare.parent,
					oldChild: prepare.oldChild,
					newChild: numbered,
				},
			}}
			return
		}
		m.event <- event{err: err}
		return
	}

	name := key + ".svg"
	f, err := os.Create(name)
	if err != nil {
		m.event <- event{err: err}
		return
	}
	_, err = f.Write(svg)
	if err != nil {
		m.event <- event{err: err}
		return
	}

	ln := ast.NewLink()
	ln.Destination = []byte(name)
	prepare.newChild = ast.NewImage(ln)
	prepare.newChild.SetAttributeString("style", "max-height: 500px; width: auto;")
	m.event <- event{changes: []*change{&prepare}}
}
```

Wait — the old code used `f.Name()` for the destination. Relative workspace
behavior is identical with the bare `name` (both reference `<name>.svg`
relative to cwd); use `name`, not `f.Name()`, so the close path is the only
reason to keep `f`.

4. Delete:
   - `randHex` and its `crypto/rand` import;
   - the entire `var svg64 bytes.Buffer { ... }` block (`mermaid.go:108-116`
     in the pre-rewrite tree) and its `encoding/base64` import.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/transformers/ -v -timeout 60s`
Expected: PASS — the new tests plus every pre-existing transformer test
(mixed documents, failure artifacts, progress-bar completion, deadlock
regressions from issue 10) unchanged.

- [ ] **Step 5: Full suite + vet**

Run: `go build ./... && go vet ./... && go test ./... -timeout 120s`
Expected: clean. If `cmd` tests reference `randHex` behavior of random
filenames, update only what the new hash naming breaks — the tests assert
shape, not specific randoms.

- [ ] **Step 6: Commit with caveman-commit**

Use `caveman-commit`, then the `core-commands` mktemp + `jj describe --stdin`
sequence. Subject hint: `feat(mermaid): cache-keyed SVG filenames in renderer`.

---

### Task 2: Concurrency sanity + PR-doc hook

**Files:**
- Modify: `internal/transformers/mermaid_test.go`
- Create later (not in this sub-plan): `docs/plans/.../pr.md` gains the [**races**] rationale entry when the whole issue ships.

- [ ] **Step 1: Write the failing test (two concurrent renders of the same doc)**

Append:

```go
func TestConcurrentRendersSameKey(t *testing.T) {
	_ = withCache(t)
	_ = writeCountingShim(t)
	src := []byte("```mermaid\ngraph TD; A-->B\n```\n")

	done := make(chan struct{})
	go func() {
		defer close(done)
		doc := parseDoc(t, src)
		(&Mermaid{}).Transform(doc, nil, nil, nil) // adapt to existing helpers
	}()
	doc := parseDoc(t, src)
	(&Mermaid{}).Transform(doc, nil, nil, nil)
	<-done

	// The surviving sidecar is byte-identical to a fresh compile of the
	// same source: last-writer-wins under identical keys writes identical
	// bytes, so any interleaving ends at the same result.
	b, err := os.ReadFile(func() string {
		matches, _ := filepath.Glob("*.svg")
		if len(matches) != 1 {
			t.Fatalf("expected exactly one sidecar, got %d", len(matches))
		}
		return matches[0]
	}())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "<svg") {
		t.Fatalf("final sidecar must be the whole SVG, got %q", b)
	}
}
```

- [ ] **Step 2: Run test to verify it passes consistently**

Run: `go test ./internal/transformers/ -run TestConcurrentRendersSameKey -race -count=5 -v -timeout 60s`
Expected: PASS with `-race` clean across runs (`mmdc` double-running is
expected and fine; correctness comes from rename + identical bytes).

- [ ] **Step 3: Full suite + vet + lint**

Run: `go build ./... && go vet ./... && go test ./... -race -timeout 180s && golangci-lint run ./...`
Expected: clean except the accepted QF1012 at
`internal/workspace/workspace.go:73`.

- [ ] **Step 4: Commit with caveman-commit**

Same `caveman-commit` + `core-commands` mktemp sequence. Subject hint:
`test(mermaid): concurrent same-key renders converge under rename`.
