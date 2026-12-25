package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/malikbenkirane/mdsic/internal/transformers"
)

func TestIssuesMermaidFlagSetsMode(t *testing.T) {
	t.Setenv("MDSIC_NO_OPEN", "1")
	root := fixtureRepo(t, ".jj")
	chdirToRoot(t, root)
	prev := openPage
	openPage = func(path string) error { return nil }
	t.Cleanup(func() { openPage = prev })
	prevClient := transformers.Client
	t.Cleanup(func() { transformers.Client = prevClient })

	cmd := newCmd()
	cmd.SetArgs([]string{"--mermaid=sandbox"})
	if _, err := cmd.ExecuteC(); err == nil {
		t.Fatal("unknown --mermaid value must be rejected")
	}
	if transformers.Client {
		t.Fatal("mode must not change on invalid flag")
	}

	cmd = newCmd()
	cmd.SetArgs([]string{})
	if _, err := cmd.ExecuteC(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	if !transformers.Client {
		t.Fatal("mdsic-issues default must be client mode")
	}

	cmd = newCmd()
	cmd.SetArgs([]string{"--mermaid=static"})
	if _, err := cmd.ExecuteC(); err != nil {
		t.Fatal(err)
	}
	if transformers.Client {
		t.Fatal("--mermaid=static must clear transformers.Client")
	}
}

func TestIssuesFlagsWiringDefaults(t *testing.T) {	cmd := newCmd()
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
