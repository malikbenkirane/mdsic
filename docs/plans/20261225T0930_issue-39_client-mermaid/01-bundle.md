# Bundle Build and Embed Implementation Plan (issue 39, sub-plan 01)

> **For agentic workers:** REQUIRED SUB-SKILL: Use supervised-plan-execution to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. Commit steps use the `caveman-commit` message style with the `core-commands` commit sequence (mktemp → Read → Write → `jj describe --stdin` → `jj new`; never inline the message into bash).

**Issue:** docs/issues/39.md (sub-plan 01 of 5; see `00-index.md`)

**Goal:** Produce the committed client-side mermaid bundle (mermaid@12.3.0 + dompurify@3.5.0 in one esbuild IIFE), embed it in the `style` package, and have every workspace carry it next to the CSS.

**Architecture:** A committed bundle source (`style/bundle/entry.js` plus a minimal DOM shim) is built by a one-command recipe into a versioned dist file (`style/mermaid-bundle-12.3.0.js`, classic script, ES5-safe wrapper because ES modules are CORS-blocked under `file://`). The `style` package embeds and exposes both it and the CSS; `workspace.CopyStyle` copies the bundle into every temp workspace so client-rendered pages can reference it by filename.

**Tech Stack:** Go embed (existing pattern in `style/github.go`), npm + esbuild at build time only (never needed at runtime), no new Go deps.

**Boundary:** This sub-plan does NOT touch transformers, flags, or the HTML shell (covered by sub-plans 02–04). It only ensures the asset exists, ships, and lands in workspaces.

---

### Task 1: Bundle source entry with minimal DOM shim

**Files:**
- Create: `style/bundle/entry.js`
- Create: `style/bundle/dshim.js`
- Create: `style/bundle/README.md`

- [ ] **Step 1: Write `style/bundle/entry.js`**

```js
// mdsic mermaid client bundle entry.
// Pin: mermaid@12.3.0, dompurify@3.5.0 (GitHub parity at issue 39 filing
// time, see docs/issues/assets/39_HANDOFF.md).
//
// The bundle must never be fetched from a CDN and must run as a classic
// script under file://: no bare module imports survive the build.

function mermaidConfig() {
  const dark = document.documentElement
    .matches("[data-color-mode=dark]");
  return {
    startOnLoad: false,
    securityLevel: "strict",
    theme: dark ? "dark" : "default",
  };
}

function failuresNear(node, lines, message) {
  // Two plain <pre><code> blocks, the same shape as static mode's
  // fail-fences (see docs/issues/39.md, Diagnostics): numbered source,
  // then the error as plain text. textContent only — no sanitizer
  // surface of its own.
  const fence = (text) => {
    const pre = document.createElement("pre");
    const code = document.createElement("code");
    code.textContent = text;
    pre.appendChild(code);
    return pre;
  };
  node.after(fence(numbered), fence(message));
}

const mermaid = window.__mdsicMermaid;
const dompurify = window.__mdsicDomPurify;
mermaid.initialize(mermaidConfig());

async function renderAll() {
  const shells = document.querySelectorAll("div.mermaid");
  for (const [index, shell] of shells.entries()) {
    const source = shell.textContent;
    let svg;
    try {
      const { svg: rendered } = await mermaid.render(
        "mermaid-" + index, // anchor id, unique per diagram
        source,
      );
      svg = rendered;
    } catch (err) {
      shell.hidden = true;
      failuresNear(
        shell,
        source.replace(/\n$/, "").split("\n"),
        String(err && err.message ? err.message : err),
      );
      continue;
    }
    shell.innerHTML = dompurify.sanitize(svg);
  }
}

renderAll();
```

- [ ] **Step 2: Write `style/bundle/dshim.js`**

```js
// Minimal DOM shim for the headless parse path (issue 58 executes this
// bundle under node). In a browser it is a no-op.
export default function shimGlobals(target) {
  if (typeof document === "undefined") {
    // node only: fall back to the smallest global surface the parse
    // path touches; issue 58 owns deepening it.
    return { document: { createElement: () => ({}), forms: {} } };
  }
  return target;
}
```

- [ ] **Step 3: Write `style/bundle/README.md`**

```markdown
# mermaid client bundle

Source entry for the embedded client-side renderer (issue 39).

Build (requires node + npm + esbuild; build-time only, never runtime):

    cd style/bundle
    npm ci
    npm run build

Input pins live in `style/bundle/package.json`: `mermaid@12.3.0`,
`dompurify@3.5.0`. Upgrades are manual pin bumps + rebuild; the dist
output is committed at `../mermaid-bundle-<version>.js`.

The bundle runs as a classic script (one fixed IIFE, no ES modules) so
`file://` pages load it without a CORS exception. Entry reads shell
elements of shape `<div class="mermaid">…source as text…</div>`,
renders client-side, sanitizes through DOMPurify, and inserts plain
fail-fence `<pre><code>` blocks next to the shell on failure (no
styled error node).
```

- [ ] **Step 4: Create `style/bundle/package.json`**

```json
{
  "name": "mdsic-mermaid-bundle",
  "private": true,
  "type": "module",
  "scripts": {
    "build": "node build.mjs"
  },
  "dependencies": {
    "dompurify": "3.5.0",
    "mermaid": "12.3.0"
  },
  "devDependencies": {
    "esbuild": "^0.24.0"
  }
}
```

- [ ] **Step 5: Write `style/bundle/build.mjs`**

```js
import { mkdirSync } from "node:fs";
import esbuild from "esbuild";
import packageJson from "./package.json" with { type: "json" };

const version = packageJson.dependencies.mermaid.replace(/^[^\d]*/, "");
const out = `../mermaid-bundle-${version}.js`;
esbuild.buildSync({
  entryPoints: ["entry.js"],
  bundle: true,
  format: "iife",
  platform: "browser",
  target: ["es2019"],
  outfile: out,
  sourcemap: false,
  minify: true,
  legalComments: "inline",
});
console.log("wrote", out);
```

- [ ] **Step 6: run `cd style/bundle && npm ci && npm run build`**

Expected: `style/mermaid-bundle-12.3.0.js` appears, size on the order of 1–2 MB. Run `head -c 200 style/mermaid-bundle-12.3.0.js` to make sure it's one IIFE.

- [ ] **Step 7: No commit** — commit happens after embed tasks below pass, as one atomic change.

---

### Task 2: Embed bundle in `style` package

**Files:**
- Modify: `style/github.go` (whole file; add embed + exported var)

- [ ] **Step 1: Write failing test** — `style/github_test.go` (new file; every package already tests except `style/`, which now grows a test):

```go
package style_test

import (
	"strings"
	"testing"

	"github.com/malikbenkirane/mdsic/style"
)

func TestMermaidBundleShipped(t *testing.T) {
	if style.Mermaid == "" {
		t.Fatal("style.Mermaid is empty: bundle dist not embedded")
	}
	if !strings.Contains(style.Mermaid, "mermaid") {
		t.Fatal("embedded bundle does not name mermaid; embed directive is picking up the wrong file")
	}
}

func TestGithubCSSUnchanged(t *testing.T) {
	// The css embed predates this issue; a regression here would be
	// silent because no other test covered style/.
	if !strings.Contains(style.Github, "markdown-body") {
		t.Skip("github-markdown.css content changed upstream; verify rendering still styled")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./style/`
Expected: FAIL, `style.Mermaid is empty` (embed stash-first configuration).

- [ ] **Step 3: Modify `style/github.go`**

Replace the whole file with:

```go
package style

import (
	_ "embed"
)

//go:embed github-markdown.css
var Github string

// Mermaid is the committed classic-script IIFE rendering fenced
// mermaid diagrams client-side at view time (see style/bundle/README.md
// for the build recipe and version pins).
//
//go:embed mermaid-bundle-12.3.0.js
var Mermaid string
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./style/`
Expected: PASS.

- [ ] **Step 5: go vet**

Run: `go vet ./style/`
Expected: no output.

---

### Task 3: Copy bundle into workspaces

**Files:**
- Modify: `internal/workspace/workspace.go` (add const + copy)
- Test: `internal/workspace/workspace_test.go` (read the file first; extend the existing test-only-if-it-exists; if missing, create one minute placeholder styling in `workspace.go`)

- [ ] **Step 1: Write failing test in `internal/workspace/workspace_test.go`** (create the file; the package has no tests today):

```go
package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/malikbenkirane/mdsic/style"
)

func TestCopyStyleCarriesBundle(t *testing.T) {
	tmp := t.TempDir()
	if err := CopyStyle(tmp); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{StyleRef, BundleRef} {
		if _, err := os.Stat(filepath.Join(tmp, name)); err != nil {
			t.Fatalf("%s not copied into workspace: %v", name, err)
		}
	}
}

func TestStyleStringsMatchOnDisk(t *testing.T) {
	tmp := t.TempDir()
	if err := CopyStyle(tmp); err != nil {
		t.Fatal(err)
	}
	for _, pair := range []struct{ name, want string }{
		{StyleRef, style.Github},
		{BundleRef, style.Mermaid},
	} {
		got, err := os.ReadFile(filepath.Join(tmp, pair.name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != pair.want {
			t.Fatalf("%s does not byte-match style.%s", pair.name, pair.name)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/workspace/ -run TestCopyStyleCarriesBundle -v`
Expected: FAIL, `BundleRef undefined` (bundle name not yet wired).

- [ ] **Step 3: Modify `internal/workspace/workspace.go`**

Add below the existing `StyleRef` const:

```go
const (
	StyleRef  = "github-markdown.css"
	BundleRef = "mermaid-bundle-12.3.0.js"
)
```

Extend `CopyStyle` so it copies both files. Replace the whole function with:

```go
func CopyStyle(to string) (err error) {
	pairs := []struct{ name, content string }{
		{StyleRef, style.Github},
		{BundleRef, style.Mermaid},
	}
	for _, pair := range pairs {
		dst, err := os.Create(filepath.Join(to, pair.name))
		if err != nil {
			return err
		}
		if _, err = io.Copy(dst, strings.NewReader(pair.content)); err != nil {
			return errors.Join(err, dst.Close())
		}
		if err = dst.Close(); err != nil {
			return err
		}
	}
	return nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/workspace/ -v`
Expected: PASS, both copied files exist and byte-match the embeds.

- [ ] **Step 5: Commit with caveman-commit**

Message (subject ≤72, body carries why):

```
feat(style): embed client mermaid bundle and copy it into workspaces

Issue 39: client-side rendering needs the bundle present next to the
CSS in every workspace, or pages reference a missing script under
file://. The dist is built from style/bundle pins; npm and esbuild are
build-time only.
```

Use the `core-commands` sequence: `mktemp`; Read the temp file; write the message above; `jj describe --stdin < "/tmp/tmp.XXXXXX" && rm "/tmp/tmp.XXXXXX" && jj new`.

---

### Task 4: Full-repo checkpoint

- [ ] **Step 1: build all binaries**

Run: `go build ./...`
Expected: compiles cleanly (no callers of `CopyStyle` break; existing signature unchanged).

- [ ] **Step 2: run the whole test suite**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 3: go vet the whole module**

Run: `go vet ./...`
Expected: clean.

- [ ] **Step 4: sanity-render a doc with a mermaid fence**

Run: `printf '# t\n\n```mermaid\ngraph TD\nA-->B\n```\n' | MDSIC_NO_OPEN=1 go run ./cmd/mdsic`
Expected: stderr prints the temp dir; `rendered.html` contains the fenced source inline (transformer-level wiring lands in sub-plan 02 — the fence may pass through unchanged here; the point is the binary still builds and runs with the new embed in place).

- [ ] **Step 5: Mark sub-plan done in 00-index.md** with a checkbox tick in a separate commit (`docs(plans): mark 01-bundle done in client-mermaid`, core-commands sequence).
