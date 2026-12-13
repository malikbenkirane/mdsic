package mermaid

import (
	"bytes"
	"errors"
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

	c2 := &Cache{Dir: t.TempDir(), mmdcVersion: "different", probed: true}
	kc, err := c2.Key([]byte("A"))
	if err != nil {
		t.Fatal(err)
	}
	if kc == ka {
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
	if err := os.Remove(filepath.Join(dir, "mmdc")); err != nil {
		t.Fatal(err)
	}
	v2, err := c.version()
	if err != nil {
		t.Fatalf("memoized probe failed: %v", err)
	}
	if v2 != v1 {
		t.Fatalf("version changed between probes: %q vs %q", v1, v2)
	}
}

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
