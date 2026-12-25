# Binary Flag and Preflight Implementation Plan (issue 39, sub-plan 03)

> **For agentic workers:** REQUIRED SUB-SKILL: Use supervised-plan-execution to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. Commit steps use the `caveman-commit` message style with the `core-commands` commit sequence (mktemp → Read → Write → `jj describe --stdin` → `jj new`; never inline the message into bash).

**Issue:** docs/issues/39.md (sub-plan 03 of 5)

**Goal:** Add `--mermaid=client|static` (default `client`) to `cmd/mdsic` and `cmd/mdsic-issues`; wire it into `transformers.Client`; gate the mmdc pre-flight and cache flags per mode.

**Architecture:** One cobra enum flag per binary setting `transformers.Client` in `RunE` before any parsing or workspace creation. In client mode `checkMmdc`/`checkMmdcBatch` are skipped entirely (no mmdc in the client path — ever), `--ignore-cache` is effectively static-only (client never touches the cache), and `--prune-cache` keeps working as a maintenance tool in both modes. Static mode runs today's code untouched.

**Tech Stack:** cobra, no new deps.

**Dependency:** Requires sub-plan 02's `transformers.Client`.

---

### Task 1: Flag in `cmd/mdsic`

**Files:**
- Modify: `cmd/mdsic/root.go`
- Test: `cmd/mdsic/root_test.go`

- [ ] **Step 1: Write failing tests**

Append to `cmd/mdsic/root_test.go` (imports follow the file's existing ones):

```go
func TestMermaidFlagDefaultsClient(t *testing.T) {
	resetMermaidMode(t)
	cmd := newRootCmd()
	cmd.SetArgs([]string{},
	)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !transformers.Client {
		t.Fatal("default must be client mode; transformers.Client stayed false")
	}
}

func TestMermaidFlagStaticSwitchesMode(t *testing.T) {
	resetMermaidMode(t)
	cmd := newRootCmd()
	cmd.SetArgs([]string{"--mermaid=static"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if transformers.Client {
		t.Fatal("--mermaid=static must clear transformers.Client")
	}
}

func TestMermaidFlagRejectsUnknownValue(t *testing.T) {
	resetMermaidMode(t)
	cmd := newRootCmd()
	cmd.SetArgs([]string{"--mermaid=sandbox"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "invalid argument") {
		t.Fatalf("unknown value must exit via cobra flag validation, got %v", err)
	}
}

func TestClientModeSkipsMmdcPreflight(t *testing.T) {
	resetMermaidMode(t)
	t.Setenv("PATH", "/nonexistent")
	transformers.Client = true
	source := []byte("```mermaid\ngraph TD\n```\n")
	if err := checkMmdc(source); err != nil {
		t.Fatalf("client mode must not pre-flight mmdc: %v", err)
	}
	transformers.Client = false
	if err := checkMmdc(source); err == nil {
		t.Fatal("static mode must still pre-flight mmdc")
	}
}
```

`resetMermaidMode` is a small local helper: set `transformers.Client = false` today, `t.Cleanup` restore. `newRootCmd` is the cobra command constructor extracted from the current `root.go`'s inline `cobra.Command` literal (sub-plan Task 2 does the extraction; write the tests first so the failure names the seam).

- [ ] **Step 2: Run to verify they fail**

Run: `go test ./cmd/mdsic/ -run TestMermaidFlag -v`
Expected: FAIL (`newRootCmd` undefined).

- [ ] **Step 3: Extract `newRootCmd` and add the flag**

In `cmd/mdsic/root.go`, move the existing `cobra.Command{...}` literal into:

```go
func newRootCmd() *cobra.Command {
	var mermaidMode string
	cmd := &cobra.Command{
		// ...existing Use/Short/Args/RunE fields, byte-copied...
	}
	cmd.Flags().StringVar(&mermaidMode, "mermaid", "client", "mermaid pipeline: client (default, in-browser) | static (frozen mmdc pipeline)")
	_ = cmd.RegisterFlagCompletionFunc("mermaid", cobra.FixedCompletions("client", "static", cobra.ShellCompDirectiveNoFileComp))
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		transformers.Client = mermaidMode == "client"
		if mermaidMode == "static" && ignoreCache {
			// static keeps the cache interaction today's code has; ignore-cache
			// stays meaningful only there. Client mode ignores both flags by
			// construction. No branch needed beyond Client assignment.
			_ = ignoreCache // static path reads it as before
		}
		return run(titleFromArgs(args))
	}
	return cmd
}
```

(Simplify to the single line `transformers.Client = mermaidMode == "client"` in RunE; the `_ =` block above spells out why there is no other branch. Gate the pre-flight call sites: in `run()`, wrap `checkMmdc(source)` as `if !transformers.Client { if err := checkMmdc(source); err != nil { return err } }`; in `runDir()`, wrap `checkMmdcBatch()` the same way.)

- [ ] **Step 4: Run to verify they pass**

Run: `go test ./cmd/mdsic/ -v`
Expected: PASS including pre-existing tests (MDSIC_NO_OPEN flows, cache-dir seams).

- [ ] **Step 5: Commit with caveman-commit**

```
feat(mdsic): add --mermaid=client|static, default client

Issue 39: client mode drops mmdc from the render path entirely, so the
pre-flight is mode-gated. static keeps the frozen pipeline reachable
for byte-identical output; --ignore-cache stays static-only by
construction.
```

---

### Task 2: Flag in `cmd/mdsic-issues`

**Files:**
- Modify: `cmd/mdsic-issues/main.go`
- Test: `cmd/mdsic-issues/main_test.go`

- [ ] **Step 1: Write failing test**

```go
func TestIssuesMermaidFlagSetsMode(t *testing.T) {
	transformers.Client = false
	t.Cleanup(func() { transformers.Client = false })
	cmd := newCmd()
	cmd.SetArgs([]string{"--vcs=off"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !transformers.Client {
		t.Fatal("mdsic-issues default must be client mode")
	}
}
```

(`--vcs=off` placeholder matches the real values supported by `newCmd()`'s `--vcs` flag — check `FindRepo`'s accepted set in `internal/issues` and use a repo-free value so the test runs anywhere; if `newCmd` has no such mode, run `Execute()` only up to flag parsing via `cmd.ParseFlags([]string{})` and assert the default without invoking `RunE`. Keep whichever variant compiles against reality — the assertion contract is the default assignment, not vcs handling.)

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./cmd/mdsic-issues/ -run TestIssuesMermaidFlag -v`
Expected: FAIL (`--mermaid` flag unknown).

- [ ] **Step 3: Add the flag in `newCmd()`**

In `cmd/mdsic-issues/main.go`, inside `newCmd()` next to `--vcs`/`--ignore-cache`/`--prune-cache`:

```go
cmd.Flags().StringVar(&mermaidMode, "mermaid", "client", "mermaid pipeline: client (default, in-browser) | static (frozen mmdc pipeline)")
```

and at the top of the command's `RunE`, before `build(...)`:

```go
transformers.Client = mermaidMode == "client"
```

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./cmd/mdsic-issues/ -v`
Expected: PASS.

- [ ] **Step 5: Commit with caveman-commit**

```
feat(mdsic-issues): add --mermaid=client|static, default client

Issue 39: the issues pages render the same mermaid blocks as stdin
mode; the pipeline choice belongs at the flag surface, set before any
parsing so transformers see the mode.
```

---

### Task 3: README + help-text updates

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Document the flag**

Add under the usage section:

```markdown
### Mermaid pipelines

- `--mermaid=client` (default): fenced ` ```mermaid ` blocks render in
  the browser at view time from an embedded bundle. No `mmdc`, no
  puppeteer, no on-disk cache interaction during render.
- `--mermaid=static`: the pre-39 pipeline (mmdc + SVG cache). Byte
  behavior unchanged; frozen. `--ignore-cache` applies only to this
  mode; `--prune-cache` remains a maintenance tool in both.
- Interactive zoom/pan (sandbox mode) is deferred: see
  `docs/issues/44.md`.
```

- [ ] **Step 2: Compile + full suite + vet**

Run: `go build ./... && go test ./... && go vet ./...`
Expected: clean.

- [ ] **Step 3: Smoke: static behavior identical**

Run:
```bash
printf '# t\n\n```mermaid\ngraph TD\nA-->B\n```\n' > /tmp/m39.md
cd "$(mktemp -d)" && cp /tmp/m39.md .
PATH=$PATH:/nonexistent MDSIC_NO_OPEN=1 go run github.com/malikbenkirane/mdsic/cmd/mdsic --mermaid=static < /tmp/m39.md || true
```
Expected: `mmdc not found` error in static mode with no real mmdc on PATH (preflight still applies); rerun without the broken PATH while a fake `mmdc` shim is on PATH to confirm static mode still compiles. In client mode (`PATH` broken) the same command renders without any mmdc error — that is the breaking change working.

- [ ] **Step 4: Commit + tick 03-binaries in 00-index.md** (separate commits; message `docs(plans): mark 03-binaries done in client-mermaid`).
