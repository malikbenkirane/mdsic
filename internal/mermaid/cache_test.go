package mermaid

import (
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
	os.Remove(filepath.Join(dir, "mmdc"))
	v2, err := c.version()
	if err != nil {
		t.Fatalf("memoized probe failed: %v", err)
	}
	if v2 != v1 {
		t.Fatalf("version changed between probes: %q vs %q", v1, v2)
	}
}
