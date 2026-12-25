# Workspace Shell and Theme Implementation Plan (issue 39, sub-plan 04)

> **For agentic workers:** REQUIRED SUB-SKILL: Use supervised-plan-execution to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. Commit steps use the `caveman-commit` message style with the `core-commands` commit sequence (mktemp → Read → Write → `jj describe --stdin` → `jj new`; never inline the message into bash).

**Issue:** docs/issues/39.md (sub-plan 04 of 5)

**Goal:** Client-rendered pages get a GitHub-like shell: `data-color-mode="auto"` plus `prefers-color-scheme` resolution, hand-minimalized Primer light/dark variable pairs, and the bundle script tag — while static mode's shell bytes stay exactly today's.

**Architecture:** A new `workspace.RenderFileClient` writes the extended shell and is used by the binaries only when `transformers.Client` is true (sub-plan 03 sets it). The existing `RenderFile` is untouched, which is what keeps `--mermaid=static` byte-for-byte. Primer variables are minimal: only the tokens the diagrams' shell styling consumes; the mermaid JS theme itself switches `default`/`dark` from `data-color-mode` inside the bundle (sub-plan 01's `mermaidConfig`).

**Tech Stack:** plain HTML/CSS, no new deps.

**Dependency:** Requires sub-plan 01's `workspace.BundleRef`; independent of 02/03 file scopes (concurrent-eligible with 01 in `00-index.md`).

---

### Task 1: `RenderFileClient`

**Files:**
- Modify: `internal/workspace/workspace.go`
- Test: `internal/workspace/workspace_test.go`

- [ ] **Step 1: Write failing test**

Append to `internal/workspace/workspace_test.go`:

```go
func TestRenderFileClientShell(t *testing.T) {
	tmp, err := TempWorkspace()
	t.Cleanup(func() { os.Chdir("/") })
	if err != nil {
		t.Fatal(err)
	}
	md := goldmark.New()
	source := []byte("# hi\n")
	doc := md.Parser().Parse(text.NewReader(source))
	if err := RenderFileClient("out.html", "test title", md, source, doc); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(tmp, "out.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(got)
	for _, want := range []string{
		"data-color-mode=\"auto\"",
		"fruitlet.BUNDLE_PLACEHOLDER", // templated constant, see step 3
		"prefers-color-scheme: dark",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("client shell missing %q:\n%s", want, html)
		}
	}
}
```

(The actual constant substitutes in step 3; adjust the cookie string to `workspace.BundleRef`.)

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/workspace/ -run TestRenderFileClient -v`
Expected: FAIL (`RenderFileClient` undefined).

- [ ] **Step 3: Implement `RenderFileClient`**

In `internal/workspace/workspace.go`, add a sibling of `RenderFile` reusing its outer quirk (the deliberate double `</body></html>` first-write shape):

```go
// RenderFile is unchanged.
//
// RenderFileClient renders with the issue-39 client shell: color-mode
// plumbed on <html>, the mermaid bundle script tag, and minimal
// Primer light/dark variables. Kept separate so RenderFile's bytes
// stay exactly today's (the --mermaid=static byte-stability ground
// rule).
func RenderFileClient(to, title string, md goldmark.Markdown, source []byte, doc ast.Node) (err error) {
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, f.Close())
	}()

	if _, err = f.WriteString(fmt.Sprintf(`<!doctype html>
<html data-color-mode="auto">
	<head>
		<title>%[4]s</title>
		<link rel="stylesheet" href="%[1]s">
		<script defer src="%[5]s"></script>
		<style>
%[6]s
			body {
				padding-left: %[2]s;
				padding-right: %[2]s;
				padding-top: %[3]s;
				padding-bottom: %[3]s;
			}
		</style>
	</head>
	<body class="markdown-body">`,
		StyleRef, PaddingHorizontal, PaddingVertical, html.EscapeString(title),
		BundleRef, PrimerVariables,
	)); err != nil {
		return err
	}

	if _, err = f.WriteString("\n</body>\n</html>"); err != nil {
		return err
	}

	if err := md.Renderer().Render(f, source, doc); err != nil {
		return err
	}

	_, err = f.WriteString("</body></html>")
	return err
}
```

- [ ] **Step 4: Run to verify it passes (with the placeholder CSS in step 2 below; keep the failing test green only after adding `PrimerVariables`)**

Run: `go test ./internal/workspace/ -run TestRenderFileClient -v`
Expected: still fails on `PrimerVariables` undefined → proceed to Task 2, then re-run: PASS.

---

### Task 2: Minimal Primer variables + `.mermaid` shell CSS

**Files:**
- Modify: `internal/workspace/workspace.go` (add `PrimerVariables` const)
- Test: reuse `TestRenderFileClientShell`

- [ ] **Step 1: Add the const**

```go
// PrimerVariables is the hand-minimalized GitHub Primer token pair the
// client diagrams' shell consumes. Curated, not byte-copied from
// viewscreen (see docs/issues/39.md, Theme): the acceptance gate is
// "palette matches", and upstream drift proof beats parity bytes here.
const PrimerVariables = `
			:root {
				color-scheme: light;
			}
			[data-color-mode=dark], :root {
				[data-color-mode=dark] & {
					color-scheme: dark;
				}
			}
			.markdown-body {
				--color-canvas-default: #ffffff;
				--color-fg-default: #1f2328;
				--color-border-default: #d0d7de;
				--color-accent-fg: #0969da;
			}
			[data-color-mode=dark] .markdown-body {
				--color-canvas-default: #0d1117;
				--color-fg-default: #e6edf3;
				--color-border-default: #30363d;
				--color-accent-fg: #2f81f7;
			}
			@media (prefers-color-scheme: dark) {
				[data-color-mode=auto] .markdown-body {
					--color-canvas-default: #0d1117;
					--color-fg-default: #e6edf3;
					--color-border-default: #30363d;
					--color-accent-fg: #2f81f7;
				}
			}
			.mermaid {
				display: flex;
				align-items: center;
				justify-content: center;
				background: var(--color-canvas-default);
			}
			.mermaid a {
				color: var(--color-accent-fg);
			}
			.mermaid :focus-visible {
				outline: 2px solid var(--color-accent-fg);
			}`
```

- [ ] **Step 2: Re-run the shell test**

Run: `go test ./internal/workspace/ -v`
Expected: PASS.

- [ ] **Step 3: Wire the binaries to pick the right writer**

**Files:** modify `cmd/mdsic/root.go` and `cmd/mdsic-issues/main.go` — but these files belong to sub-plan 03's scope. Per the `00-index.md` concurrency rule, the call-site swap lands here only if 03 already merged; otherwise record the handoff note in `02/03` execution: every `workspace.RenderFile` call site becomes `if transformers.Client { workspace.RenderFileClient(...) } else { workspace.RenderFile(...) }` (two call sites in `cmd/mdsic/root.go`, one in `cmd/mdsic-issues/main.go`). When 03 is not yet merged, commit this sub-plan with the swap included and note it in `00-index.md`.

- [ ] **Step 4: Full suite + vet**

Run: `go test ./... && go vet ./...`
Expected: PASS / clean.

- [ ] **Step 5: Commit with caveman-commit**

```
feat(workspace): client shell with mode plumbing and Primer tokens

Issue 39: diagrams must pick light/dark at view time the way GitHub
does; static pages keep today's shell byte-for-byte via a separate
writer. Variables are hand-minimalized, auditable, and drift-proof.
```

- [ ] **Step 6: Tick 04-shell-theme done in 00-index.md** (separate commit).
