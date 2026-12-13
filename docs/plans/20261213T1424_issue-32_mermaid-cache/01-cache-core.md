# 01 — Cache core: key, atomic store, `CompileCached` (issue 32)

> **For agentic workers:** REQUIRED SUB-SKILL: Use supervised-plan-execution to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A `mermaid.Cache{Dir}` type that renders diagram sources through a
persistent on-disk cache: SHA-256 key over (source, embedded `mmdc-config.json`,
`mmdc --version`), lookup of `<key>.svg`, atomic store (temp + `os.Rename`),
plus `UserDir()` (default location) and `Prune(dir)` (wipe-all with count/bytes).

**Architecture:** `Compile(src io.Reader, dst io.Writer)` in
`internal/mermaid/compile.go` stays pure. New `internal/mermaid/cache.go` adds
`Cache` with `CompileCached(code []byte, ignore bool) (key string, svg [] byte, err error)`:
lookup first, miss → `Compile`, store, return bytes; `*mermaid.Failure` passes
through uncached. The version probe runs `mmdc --version` once per process,
lazily, before the first key can be computed. Package-level `config` bytes
(embedded via `go:embed` in `compile.go`) feed the hash directly.

**Tech Stack:** Go stdlib (crypto/sha256, encoding/hex, os, os/exec), fake
`mmdc` shell shims on PATH for hermetic tests.

---

## Legend decisions carried by this sub-plan

- [**key contents**] hash covers code + embedded config + version string in that order, NUL-separated (no ambiguity from concatenation).
- [**probe**] `mmdc --version` once per process: `Cache` memoizes after the first successful probe; a failed probe is retried until documented otherwise (a wrong mmdc on PATH should surface loudly).
- [**atomicity**] `Store` writes to `os.CreateTemp(c.Dir, "tmp-*.svg")`, closes, then `os.Rename` over `<key>.svg`; readers never observe partial files. Orphaned `tmp-*.svg` files from killed processes are harmless: `Lookup` only ever reads `<key>.svg` names.
- [**failures**] `CompileCached` returns `*Failure` untouched and stores nothing.
- [**ignore-cache**] `ignore=true` skips lookup and store but keeps the key (the workspace filename must still be `<hash>.svg`); rendered bytes always come fresh from `Compile`.
- [**prune**] `Prune(dir)` deletes every regular file in `dir`, returns (count, total bytes); missing dir returns (0, 0, nil).

## Shared test machinery

**Shim with version dispatch and a persistent invocation counter.** Same shape
as `internal/mermaid/compile_test.go`'s shim, extended: when the first argument
is `--version` the shim prints a fixed version and exits; otherwise it dispatches
on `FAIL` in the source like the existing shim, and **appends a line to a
counter file** pointed at by `$MMDCCOUNT`. The counter is how tests
distinguish cache hits (no extra invocation) from misses.

```sh
#!/bin/sh
if [ "$1" = "--version" ]; then
  printf '10.9.1\n'
  exit 0
fi
echo "$1" >> "$MMDCCOUNT"
tmp=$(mktemp)
cat > "$tmp"
if grep -q FAIL "$tmp"; then
  printf 'mermaid: parse error\n' >&2
  exit 1
fi
printf '<svg xmlns="x"/>\n'
```

**Cache dir injection.** All tests construct `&Cache{Dir: t.TempDir()}` manually.
`UserDir()` is covered by its own small test that only checks the path shape
(`os.UserCacheDir()` is not test-redirectable on macOS).

### Task 1: Version probe and `Key`

**Files:**
- Create: `internal/mermaid/cache.go`
- Create: `internal/mermaid/cache_test.go`

- [ ] **Step 1: Write the failing tests**

Append to `internal/mermaid/cache_test.go`:

```go
package mermaid

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func versionShim(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	script := []byte(`#!/bin/sh
if [ "$1" = "--version" ]; then
  printf '10.9.1\n'
  exit 0
fi
tmp=$(mktemp)
cat > "$tmp"
if grep -q FAIL "$tmp"; then
  printf 'mermaid: parse error\n' >&2
  exit 1
fi
printf '<svg xmlns="x"/>\n'
`)
	if err := os.WriteFile(filepath.Join(dir, "mmdc"), script, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func TestKeyDeterministic(t *testing.T) {
	versionShim(t)
	c := &Cache{Dir: t.TempDir()}
	k1, err := c.Key([]byte("graph TD; A-->B"))
	if err != nil {
		t.Fatalf("Key: %v", err)
	}
	k2, err := c.Key([]byte("graph TD; A-->B"))
	if err != nil {
		t.Fatalf("Key second call: %v", err)
	}
	if k1 != k2 {
		t.Fatalf("same source, different keys: %s vs %s", k1, k2)
	}
	if len(k1) != 64 {
		t.Fatalf("key is not 64 hex chars: %s", k1)
	}
}

func TestKeyDiffersOnSourceAndVersion(t *testing.T) {
	versionShim(t)
	c := &Cache{Dir: t.TempDir()}
	ka, err := c.Key([]byte("A"))
	if err != nil {
		t.Fatal(err)
	}
	kb, err := c.Key([]byte("B"))
	if err != nil {
		t.Fatal(err)
	}
	if ka == kb {
		t.Fatal("different sources must produce different keys")
	}

	c2 := &Cache{Dir: t.TempDir(), version: "different", probed: true}
	kc, err := c2.Key([]byte("A"))
	if err != nil {
		t.Fatal(err)
	}
	kd, err := c2.Key([]byte("A"))
	if err != nil {
		t.Fatal(err)
	}
	if kc == kd {
		t.Fatal("different versions must produce different keys")
	}
}

func TestVersionProbedOnce(t *testing.T) {
	dir := versionShim(t)
	c := &Cache{Dir: t.TempDir()}
	v1, err := c.version()
	if err != nil {
		t.Fatal(err)
	}
	if v1 != "10.9.1" {
		t.Fatalf("unexpected version %q", v1)
	}
	// second call must not re-run mmdc: remove the shim to prove it
	t.Setenv("PATH", dir)
	os.Remove(filepath.Join(dir, "mmdc"))
	v2, err := c.version()
	if err != nil {
		t.Fatalf("memoized probe failed: %v", err)
	}
	if v2 != v1 {
		t.Fatalf("version changed between probes: %q vs %q", v1, v2)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/mermaid/ -run 'TestKey|TestVersionProbedOnce' -v`
Expected: FAIL — `undefined: Cache`.

- [ ] **Step 3: Write the minimal implementation**

Create `internal/mermaid/cache.go`:

```go
package mermaid

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Cache renders mermaid diagrams through a persistent on-disk cache keyed
// by a hash of everything the output depends on: the diagram source, the
// embedded mmdc config, and the mmdc version.
type Cache struct {
	Dir string

	version string
	probed  bool
}

// version lazily runs `mmdc --version` once per cache.
func (c *Cache) version() (string, error) {
	if c.probed {
		return c.version, nil
	}
	var out bytes.Buffer
	cmd := exec.Command("mmdc", "--version")
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("mermaid cache: probe mmdc version: %w", err)
	}
	c.version = strings.TrimSpace(out.String())
	c.probed = true
	return c.version, nil
}

// Key hashes code, the embedded config, and the mmdc version.
func (c *Cache) Key(code []byte) (string, error) {
	version, err := c.version()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	h.Write(code)
	h.Write([]byte{0})
	h.Write(config)
	h.Write([]byte{0})
	h.Write([]byte(version))
	return hex.EncodeToString(h.Sum(nil)), nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/mermaid/ -v`
Expected: PASS (all tests, including the pre-existing `Compile` ones).
Note: `TestKeyDiffersOnSourceAndVersion` swaps memoized fields directly —
that is fine while `probed`/`version` are unexported; the second call in
`TestVersionProbedOnce` must run without mmdc on PATH to prove memoization.

- [ ] **Step 5: Commit with caveman-commit**

Use `caveman-commit` for the message content, then the commit sequence from
`core-commands`:

1. `mktemp`
2. Read the temp file (required even though empty)
3. Write the commit message to the temp file
4. `jj describe --stdin < "/tmp/tmp.XXXXXX" && rm "/tmp/tmp.XXXXXX" && jj new`

---

### Task 2: Atomic `Store` and `Lookup`

**Files:**
- Modify: `internal/mermaid/cache.go`
- Modify: `internal/mermaid/cache_test.go`

- [ ] **Step 1: Write the failing tests**

Append to `internal/mermaid/cache_test.go`:

```go
func TestStoreLookupRoundTrip(t *testing.T) {
	c := &Cache{Dir: t.TempDir()}
	key := "abc123"
	svg := []byte("<svg xmlns=\"x\"/>")
	if err := c.Store(key, svg); err != nil {
		t.Fatalf("Store: %v", err)
	}
	got, ok := c.Lookup(key)
	if !ok {
		t.Fatal("expected lookup hit after store")
	}
	if !bytes.Equal(got, svg) {
		t.Fatalf("lookup:\ngot %q\nexp %q", got, svg)
	}
}

func TestLookupMissAndPartialFiles(t *testing.T) {
	dir := t.TempDir()
	c := &Cache{Dir: dir}
	if _, ok := c.Lookup("nosuch"); ok {
		t.Fatal("expected miss")
	}
	// A leftover temp file from a killed process must be invisible to Lookup.
	if err := os.WriteFile(filepath.Join(dir, "tmp-junk.svg"), []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Lookup("tmp-junk"); ok {
		t.Fatal("temp-named leftovers must not be served as hits")
	}
	// Empty entry: treat as a miss so a truncate-only file never wins.
	if err := os.WriteFile(filepath.Join(dir, "empty.svg"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Lookup("empty"); ok {
		t.Fatal("an empty entry must be treated as a miss")
	}
}

func TestStoreOverwritesAtomically(t *testing.T) {
	c := &Cache{Dir: t.TempDir()}
	if err := c.Store("k", []byte("old")); err != nil {
		t.Fatal(err)
	}
	if err := c.Store("k", []byte("new")); err != nil {
		t.Fatal(err)
	}
	got, ok := c.Lookup("k")
	if !ok || string(got) != "new" {
		t.Fatalf("overwrite failed: %q, %v", got, ok)
	}
	entries, err := os.ReadDir(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected exactly one file, got %d", len(entries))
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/mermaid/ -run 'Test(Lookup|Store)' -v`
Expected: FAIL — `c.Store undefined`.

- [ ] **Step 3: Write the minimal implementation**

Append to `internal/mermaid/cache.go`:

```go
import "path/filepath" // merge into the existing import block

// Lookup returns the cached SVG for key; empty files count as misses.
// Leftover tmp-*.svg files (interrupted stores) are never served.
func (c *Cache) Lookup(key string) ([]byte, bool) {
	b, err := os.ReadFile(filepath.Join(c.Dir, key+".svg"))
	if err != nil || len(b) == 0 {
		return nil, false
	}
	return b, true
}

// Store writes svg into the cache atomically: a temp file in the same
// directory, then a rename over <key>.svg. Concurrent writers may duplicate
// the work; identical source under an identical key produces identical
// bytes, so last-writer-wins is safe.
func (c *Cache) Store(key string, svg []byte) error {
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return fmt.Errorf("mermaid cache: mkdir %s: %w", c.Dir, err)
	}
	tmp, err := os.CreateTemp(c.Dir, "tmp-*.svg")
	if err != nil {
		return fmt.Errorf("mermaid cache: temp file: %w", err)
	}
	name := tmp.Name()
	defer func() {
		err = os.Remove(name)
	}()
	if _, err = tmp.Write(svg); err != nil {
		return fmt.Errorf("mermaid cache: write: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("mermaid cache: close: %w", err)
	}
	if err = os.Rename(name, filepath.Join(c.Dir, key+".svg")); err != nil {
		return fmt.Errorf("mermaid cache: rename: %w", err)
	}
	return err
}
```

Note the deferred `os.Remove`: harmless after a successful rename (the temp
name no longer exists), and it cleans up on every failure path.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/mermaid/ -v`
Expected: PASS.

- [ ] **Step 5: Commit with caveman-commit**

Same `caveman-commit` + `core-commands` mktemp sequence as Task 1.

---

### Task 3: `CompileCached` — hit, miss, and ignore

**Files:**
- Modify: `internal/mermaid/cache.go`
- Modify: `internal/mermaid/cache_test.go`

- [ ] **Step 1: Write the failing tests**

Append to `internal/mermaid/cache_test.go`:

Full version:

```go
func writeCountingShim(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	count := filepath.Join(t.TempDir(), "count")
	script := []byte(`#!/bin/sh
if [ "$1" = "--version" ]; then
  printf '10.9.1\n'
  exit 0
fi
echo compiled >> "$MMDCCOUNT"
tmp=$(mktemp)
cat > "$tmp"
if grep -q FAIL "$tmp"; then
  printf 'mermaid: parse error\n' >&2
  exit 1
fi
printf '<svg xmlns="x"/>\n'
`)
	if err := os.WriteFile(filepath.Join(dir, "mmdc"), script, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MMDCCOUNT", count)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return count
}

func countLines(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return len(bytes.Split(bytes.TrimRight(b, "\n"), []byte("\n")))
}

func TestCompileCachedMissThenHit(t *testing.T) {
	count := writeCountingShim(t)
	c := &Cache{Dir: t.TempDir()}
	src := []byte("graph TD; A-->B")

	_, svg1, err := c.CompileCached(src, false)
	if err != nil {
		t.Fatalf("first CompileCached: %v", err)
	}
	if string(svg1) != "<svg xmlns=\"x\"/>\n" {
		t.Fatalf("unexpected svg %q", svg1)
	}
	if n := countLines(t, count); n != 1 {
		t.Fatalf("first render must compile once (miss), counter: %d", n)
	}

	_, svg2, err := c.CompileCached(src, false)
	if err != nil {
		t.Fatalf("second CompileCached: %v", err)
	}
	if !bytes.Equal(svg1, svg2) {
		t.Fatalf("hit diverges from miss:\n%q\n%q", svg1, svg2)
	}
	if n := countLines(t, count); n != 1 {
		t.Fatalf("hit must not re-run mmdc, counter: %d", n)
	}

	entries, err := os.ReadDir(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected exactly one cached SVG, got %d", len(entries))
	}
}

func TestCompileCachedIgnoresCache(t *testing.T) {
	count := writeCountingShim(t)
	c := &Cache{Dir: t.TempDir()}
	src := []byte("graph TD; A-->B")

	for i := 0; i < 2; i++ {
		_, svg, err := c.CompileCached(src, true)
		if err != nil {
			t.Fatal(err)
		}
		if string(svg) != "<svg xmlns=\"x\"/>\n" {
			t.Fatalf("unexpected svg %q", svg)
		}
	}
	if n := countLines(t, count); n != 2 {
		t.Fatalf("ignored renders must recompile every time, counter: %d", n)
	}

	// Nothing must land in the cache while ignoring it.
	entries, err := os.ReadDir(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("ignore mode must not store, found %d entries", len(entries))
	}
}

```go
func TestCompileCachedFailureNotCached(t *testing.T) {
	_ = writeCountingShim(t)
	c := &Cache{Dir: t.TempDir()}
	broken := []byte("FAIL")

	k, _, err := c.CompileCached(broken, false)
	if err == nil {
		t.Fatal("expected *Failure")
	}
	var fail *Failure
	if !errors.As(err, &fail) {
		t.Fatalf("expected *Failure, got %T: %v", err, err)
	}
	if k != "" {
		t.Fatalf("failed render must not yield a key, got %q", k)
	}
	entries, err := os.ReadDir(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("failures must not be cached, found %d entries", len(entries))
	}
	// Retrying the same broken source re-compiles (no negative cache).
	_, _, err = c.CompileCached(broken, false)
	var fail2 *Failure
	if !errors.As(err, &fail2) {
		t.Fatalf("retry must re-attempt, got %v", err)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/mermaid/ -run TestCompileCached -v`
Expected: FAIL — `c.CompileCached undefined`.

- [ ] **Step 3: Write the minimal implementation**

Append to `internal/mermaid/cache.go`:

```go
import (
	"errors"
	"io"
)

// CompileCached renders code through the cache. ignore skips lookup and
// store but still returns the key (workspace filenames stay hash-named).
// Failures (*Failure) are returned untouched and nothing is stored: a fixed
// source or fixed environment must succeed on the next run without ceremony.
func (c *Cache) CompileCached(code []byte, ignore bool) (key string, svg []byte, err error) {
	key, err = c.Key(code)
	if err != nil {
		return "", nil, err
	}
	if !ignore {
		if b, ok := c.Lookup(key); ok {
			return key, b, nil
		}
	}
	var buf bytes.Buffer
	if err := Compile(bytes.NewReader(code), &buf); err != nil {
		return "", nil, err
	}
	svg = buf.Bytes()
	if !ignore {
		if stErr := c.Store(key, svg); stErr != nil {
			return key, svg, fmt.Errorf("mermaid cache: store: %w", stErr)
		}
	}
	return key, svg, nil
}
```

Drop the `io` import if the edit leaves it unused (the bytes-based API above
needs neither `io` nor a reader plumbing).

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/mermaid/ -v`
Expected: PASS.

- [ ] **Step 5: Run the full package suite and vet**

Run: `go vet ./internal/mermaid/ && go test ./internal/mermaid/`
Expected: clean.

- [ ] **Step 6: Commit with caveman-commit**

Same `caveman-commit` + `core-commands` mktemp sequence.

---

### Task 4: `UserDir` default location

**Files:**
- Modify: `internal/mermaid/cache.go`
- Modify: `internal/mermaid/cache_test.go`

- [ ] **Step 1: Write the failing test**

Append:

```go
func TestUserDirShapeOnDarwin(t *testing.T) {
	got, err := UserDir()
	if err != nil {
		// A headless CI may have no cache dir; shape-checking is then skipped.
		t.Skipf("os.UserCacheDir unavailable: %v", err)
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if exp := filepath.Join(dir, "mdsic", "mermaid"); got != exp {
		t.Fatalf("UserDir:\ngot  %s\nexp  %s", got, exp)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/mermaid/ -run TestUserDirShapeOnDarwin -v`
Expected: FAIL — `undefined: UserDir`.

- [ ] **Step 3: Implement**

Append to `internal/mermaid/cache.go`:

```go
// UserDir returns the shared cache location as chosen by the grill session:
// os.UserCacheDir()/mdsic/mermaid. Not test-redirectable on macOS — tests
// inject Cache.Dir instead.
func UserDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("mermaid cache: resolve user cache dir: %w", err)
	}
	return filepath.Join(base, "mdsic", "mermaid"), nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/mermaid/ -run TestUserDirShapeOnDarwin -v`
Expected: PASS (or SKIP if no XDG cache root on this runner).

- [ ] **Step 5: Commit with caveman-commit**

Same `caveman-commit` + `core-commands` mktemp sequence.

---

### Task 5: `Prune`

**Files:**
- Modify: `internal/mermaid/cache.go`
- Modify: `internal/mermaid/cache_test.go`

- [ ] **Step 1: Write the failing tests**

Append:

```go
func TestPrune(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.svg"), []byte("123"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.svg"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tmp-c.svg"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	n, size, err := Prune(dir)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if n != 3 {
		t.Fatalf("expected 3 entries removed, got %d", n)
	}
	if size != 3+5+1 {
		t.Fatalf("expected 9 bytes freed, got %d", size)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("only the subdirectory must survive, got %d entries", len(entries))
	}

	// Missing dir is a no-op.
	n, size, err = Prune(filepath.Join(t.TempDir(), "absent"))
	if err != nil || n != 0 || size != 0 {
		t.Fatalf("pruning an absent dir must be a clean no-op: %d %d %v", n, size, err)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/mermaid/ -run TestPrune -v`
Expected: FAIL — `undefined: Prune`.

- [ ] **Step 3: Implement**

Append to `internal/mermaid/cache.go`:

```go
// Prune deletes every regular file in dir and returns how many it removed
// and how many bytes they held. Subdirectories are skipped; a missing dir
// is a no-op.
func Prune(dir string) (n int, size int64, err error) {
	entries, derr := os.ReadDir(dir)
	if os.IsNotExist(derr) {
		return 0, 0, nil
	}
	if derr != nil {
		return 0, 0, fmt.Errorf("mermaid cache: prune %s: %w", dir, derr)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, iErr := e.Info()
		if iErr != nil {
			return n, size, fmt.Errorf("mermaid cache: prune stat %s: %w", e.Name(), iErr)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if rErr := os.Remove(filepath.Join(dir, e.Name())); rErr != nil {
			return n, size, fmt.Errorf("mermaid cache: prune remove %s: %w", e.Name(), rErr)
		}
		n++
		size += info.Size()
	}
	return n, size, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/mermaid/ -v`
Expected: PASS.

- [ ] **Step 5: Full suite + vet + lint**

Run: `go build ./... && go vet ./... && go test ./... && golangci-lint run ./...`
Expected: build clean, vet clean, all tests pass, lint shows exactly the one
accepted QF1012 warning at `internal/workspace/workspace.go:73`.

- [ ] **Step 6: Commit with caveman-commit**

Same `caveman-commit` + `core-commands` mktemp sequence. Subject:
`feat(mermaid): hash-keyed on-disk SVG cache`.
