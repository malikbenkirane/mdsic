package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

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
	lines := bytes.Split(bytes.TrimSpace(b), []byte("\n"))
	if len(lines) == 1 && len(lines[0]) == 0 {
		return 0
	}
	return len(lines)
}

func TestEndToEndCacheAndFlags(t *testing.T) {
	count := writeCountingShim(t)
	cachedir := t.TempDir()
	prev := cacheDirFn
	cacheDirFn = func() (string, error) { return cachedir, nil }
	t.Cleanup(func() { cacheDirFn = prev })
	t.Setenv("MDSIC_NO_OPEN", "1")

	src := []byte("# doc\n\n```mermaid\ngraph TD; A-->B\n```\n")
	pipe := t.TempDir() + "/src.md"
	if err := os.WriteFile(pipe, src, 0o644); err != nil {
		t.Fatal(err)
	}
	swapStdin := func(t *testing.T) {
		t.Helper()
		f, err := os.Open(pipe)
		if err != nil {
			t.Fatal(err)
		}
		prevStdin := stdin
		stdin = f
		t.Cleanup(func() {
			_ = f.Close()
			stdin = prevStdin
		})
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Fatal(err)
		}
	})

	executeOnce := func(t *testing.T, flags ...string) {
		t.Helper()
		swapStdin(t)
		if err := os.Chdir(t.TempDir()); err != nil {
			t.Fatal(err)
		}
		cmd := newCmd()
		cmd.SetArgs(append([]string{"rendered html title"}, flags...))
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
