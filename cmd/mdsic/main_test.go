package main

import (
	"testing"

	"github.com/malikbenkirane/mdsic/internal/mermaid"
)

func TestTitleFromArgs(t *testing.T) {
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
	_ = mermaid.Cache{}
}
