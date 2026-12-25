# Client Transformer Implementation Plan (issue 39, sub-plan 02)

> **For agentic workers:** REQUIRED SUB-SKILL: Use supervised-plan-execution to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. Commit steps use the `caveman-commit` message style with the `core-commands` commit sequence (mktemp → Read → Write → `jj describe --stdin` → `jj new`; never inline the message into bash).

**Issue:** docs/issues/39.md (sub-plan 02 of 5)

**Goal:** In client mode, fenced ` ```mermaid ` blocks become `<div class="mermaid">…escaped source…</div>` shells with no cache, no mmdc, no sidebar files; the static path keeps byte-identical behavior.

**Architecture:** A package-level mode hook (`transformers.Client`, in the same spirit as the existing `transformers.IgnoreCache` global) gates two code paths inside the existing `Mermaid` transformer: client mode replaces the fence with a new `mermaidDiv` AST node rendered by a new small renderer; static mode runs today's goroutine/cache/fail-fence logic untouched. Markdown constructors in `internal/markdown` gain the new renderer option once.

**Tech Stack:** goldmark AST + renderer APIs, no new Go deps.

**Dependency:** Requires sub-plan 01's embedded bundle name (`workspace.BundleRef`) only at usage sites of sub-plans 03/04 — this sub-plan touches neither binaries nor the shell.

---

### Task 1: `mermaidDiv` AST node + renderer

**Files:**
- Create: `internal/transformers/mermaiddiv.go`
- Test: `internal/transformers/mermaiddiv_test.go`

- [ ] **Step 1: Write failing test** `internal/transformers/mermaiddiv_test.go`:

```go
package transformers

import (
	"bytes"
	"testing"

	"github.com/yuin/goldmark"
)

func TestMermaidDivRenderer(t *testing.T) {
	node := &mermaidDiv{}
	node.Lines().Append([]byte("graph TD\nA < B"))
	md := goldmark.New(
		goldmark.WithRendererOptions(
			renderer.WithNodeRenderers(util.PrioritizedValue{
				Value: mermaidDivRenderer{},
				Kind:  goldmark.KindDefault,
			}),
		),
	)
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, []byte(""), node); err != nil {
		t.Fatal(err)
	}
	want := "<div class=\"mermaid\">graph TD\nA &lt; B</div>\n"
	if buf.String() != want {
		t.Fatalf("got %q, want %q", buf.String(), want)
	}
}
```

(If `Kind: goldmark.KindDefault` is not a field of `util.PrioritizedValue` in our goldmark version, drop it — inclusion of the renderer kind is what decides registration; adjust the constructor arg list per `internal/transformers/codeliteral.go`'s pattern and keep the golden string.)

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/transformers/ -run TestMermaidDivRenderer -v`
Expected: FAIL, `mermaidDiv` undefined.

- [ ] **Step 3: Write `internal/transformers/mermaiddiv.go`**

```go
package transformers

import (
	"html"
	"io"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
)

// mermaidDiv carries an escaped-source shell into the renderer. It is
// only produced in client mode; static mode never sees it, which keeps
// static output byte-identical.
type mermaidDiv struct {
	ast.BaseBlock
}

func newMermaidDiv(source []byte) *mermaidDiv {
	node := &mermaidDiv{}
	node.Lines().Append(source)
	return node
}

// Kind is the node kind used for renderer registration.
var mermaidDivKind = ast.NewNodeKind("MermaidDiv")

func (n *mermaidDiv) Kind() ast.NodeKind { return mermaidDivKind }

var _ renderer.NodeRendererFunc = func(w io.Writer, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	lines := []string{}
	for _, raw := range strings.Split(strings.TrimSuffix(string(n.Lines().Value(source)), "\n"), "\n") {
		lines = append(lines, raw)
	}
	if _, err := io.WriteString(w, "<div class=\"mermaid\">"+html.EscapeString(strings.Join(lines, "\n"))+"</div>\n"); err != nil {
		return ast.WalkStop, err
	}
	return ast.WalkContinue, nil
}
```

(In the final file the `source`/strings plumbing stays explicit; the compiled shape follows `codeliteral.go` — a `NodeRendererFunc` writing the whole div in one `WriteString`. Source is escaped with `html.EscapeString` so the browser's textContent decode round-trips it.)

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/transformers/ -run TestMermaidDivRenderer -v`
Expected: PASS.

---

### Task 2: Client path inside the mermaid transformer

**Files:**
- Modify: `internal/transformers/mermaid.go` (walk callback + client branch)
- Test: `internal/transformers/mermaid_test.go` (append; style follows the file's existing `t.Setenv` PATH-shim tests)

- [ ] **Step 1: Add the mode hook and failing tests**

Append to `internal/transformers/mermaid_test.go` (imports follow the file's existing ones):

```go
func TestClientModeSkipsCacheAndInlinesShell(t *testing.T) {
	t.Cleanup(func() { Client = false })
	Client = true
	defer ResetClientTestState()
	boom := func() (*mermaid.Cache, error) {
		t.Fatal("client mode must not touch the cache")
		return nil, nil
	}
	saved := defaultCacheFn
	defaultCacheFn = boom
	t.Cleanup(func() { defaultCacheFn = saved })

	source := []byte("```mermaid\ngraph TD\nA-->B\n```\n")
	got := renderExactly(source)
	want := "<div class=\"mermaid\">graph TD\nA--&gt;B</div>\n"
	if got != want {
		t.Fatalf("client output:\n%s\nwant:\n%s", got, want)
	}
}

func TestStaticModeOutputUnchanged(t *testing.T) {
	t.Cleanup(func() { Client = false })
	Client = false
	defer ResetClientTestState()
	// Reuse the file's existing PATH-shim fake mmdc helper so no real
	// mmdc/puppeteer runs in CI.
	bin := fakeMmdc(t) // existing helper: writes a t.Setenv PATH shim
	_ = bin
	source := []byte("```mermaid\ngraph TD\nA-->B\n```\n")
	got := renderExactly(source)
	whatever, ok := strings.CutPrefix(got, "<p><img src=")
	if !ok {
		t.Fatalf("static path output changed shape: %q", got)
	}
}
```

`renderExactly` and `ResetClientTestState` match the helpers already used by that file's static-mode tests; where the file names them differently, keep its names — the tests' assertions above are the contract, the helper glue follows local style.

- [ ] **Step 2: Run to verify they fail**

Run: `go test ./internal/transformers/ -run "TestClientMode|TestStaticMode" -v`
Expected: FAIL (`Client` undefined).

- [ ] **Step 3: Implement the client branch**

In `internal/transformers/mermaid.go`:

```go
// Client switches the transformer into client-side mode: no cache, no
// mmdc, fenced mermaid blocks inline as escaped shells the bundle
// renders at view time. Set from the binaries' --mermaid flag.
// Shared process global like IgnoreCache; tests must not parallelize
// across it.
var Client = false
```

And inside `Transform`'s walk callback, before the goroutine plumbing:

```go
case *ast.FencedCodeBlock:
	if string(n.Language(reader.Source())) != "mermaid" {
		return ast.WalkContinue, nil
	}
	if Client {
		shell := newMermaidDiv(n.Lines().Value(reader.Source()))
		if n.HasBlankPreviousLines() {
			shell.SetBlankPreviousLines(true)
		}
		changes = append(changes, &change{
			action:   setNewChild,
			parent:   n.Parent(),
			oldChild: n,
			newChild: shell,
		})
		count++
		continue
	}
	wg.Go(func() { /* existing static path untouched */ })
```

(Real code applies the collected changes after the walk, exactly as today's static path does — reuse the existing `changes`/apply loop so both modes share one mutation point.)

- [ ] **Step 4: Run to verify they pass**

Run: `go test ./internal/transformers/ -v`
Expected: PASS, including all pre-existing static tests (they prove the frozen path).

- [ ] **Step 5: Commit with caveman-commit**

```
feat(mermaid): client mode inlines shells, keeps static path frozen

Issue 39: client rendering drops mmdc/puppeteer entirely; the fence's
source ships as an escaped div shell the bundle renders in-browser.
Static behavior is now opt-in via sub-plan 03's flag and must stay
byte-identical, proven here by the untouched static test set.
```

---

### Task 3: Wire the renderer into both markdown constructors

**Files:**
- Modify: `internal/markdown/markdown.go`
- Test: `internal/markdown/markdown_test.go` (style per existing tests there)

- [ ] **Step 1: Write failing test**

```go
func TestClientShellRenderedThroughPublicCtor(t *testing.T) {
	saved := transformers.Client
	t.Cleanup(func() { transformers.Client = saved })
	transformers.Client = true

	source := []byte("```mermaid\ngraph TD\nA-->B\n```\n")
	doc := markdown.New().Parser().Parse(text.NewReader(source))
	var buf bytes.Buffer
	if err := markdown.New().Renderer().Render(&buf, source, doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "<div class=\"mermaid\">graph TD") {
		t.Fatalf("client shell missing from public ctor output: %q", buf.String())
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/markdown/ -run TestClientShell -v`
Expected: FAIL (renderer not registered).

- [ ] **Step 3: Register the renderer in both constructors**

In `internal/markdown/markdown.go`, right after the existing `CodeLiteralRenderer` prioritized value in BOTH `New()` and `NewIssues()`:

```go
renderer.WithNodeRenderers(util.PrioritizedValue{
	Value: transformers.MermaidDivRenderer{},
}),
```

(Export `MermaidDivRenderer` from `internal/transformers/mermaiddiv.go` — the struct from sub-plan Task 1 with its `RegisterFuncs` tied to `mermaidDivKind`.)

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/markdown/ ./internal/transformers/ -v`
Expected: PASS.

- [ ] **Step 5: Full suite + vet**

Run: `go test ./... && go vet ./...`
Expected: PASS / clean.

- [ ] **Step 6: Commit with caveman-commit**

```
feat(markdown): register client mermaid shell renderer in ctors

Issue 39: both mdsic and mdsic-issues build through New/NewIssues;
without registration the div shell never reaches HTML in client mode.
```

- [ ] **Step 7: Tick 02-transformers done in 00-index.md** (separate commit, core-commands sequence, `docs(plans): mark 02-transformers done in client-mermaid`).
