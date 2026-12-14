package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIssuesFlagsWiringDefaults(t *testing.T) {
	cmd := newCmd()
	for _, name := range []string{"ignore-cache", "prune-cache", "vcs"} {
		if f := cmd.Flags().Lookup(name); f == nil {
			t.Fatalf("flag %q missing", name)
		}
	}
	if f := cmd.Flags().Lookup("ignore-cache"); f.DefValue != "false" {
		t.Fatalf("ignore-cache must default false, got %s", f.DefValue)
	}
}

func TestIssuesPruneExitsBeforeRender(t *testing.T) {
	t.Setenv("MDSIC_NO_OPEN", "1")
	dir := t.TempDir()
	prev := cacheDirFn
	cacheDirFn = func() (string, error) { return dir, nil }
	t.Cleanup(func() { cacheDirFn = prev })

	if err := os.WriteFile(filepath.Join(dir, "a.svg"), []byte("123"), 0o644); err != nil {
		t.Fatal(err)
	}
	notarepo := filepath.Join(dir, "notarepo")
	if err := os.Mkdir(notarepo, 0o755); err != nil {
		t.Fatal(err)
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(notarepo); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Fatal(err)
		}
	})

	cmd := newCmd()
	cmd.SetArgs([]string{"--prune-cache"})
	if _, err := cmd.ExecuteC(); err != nil {
		t.Fatalf("prune outside a repo must still succeed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "a.svg")); !os.IsNotExist(err) {
		t.Fatalf("cached SVG must be wiped: %v", err)
	}
}
