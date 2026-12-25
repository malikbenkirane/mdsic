package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malikbenkirane/mdsic/style"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/text"
)

func TestTempWorkspaceCopiesStyleAndChdirs(t *testing.T) {
	tmp, err := TempWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(wd)
	if err != nil {
		t.Fatal(err)
	}
	tmpReal, err := filepath.EvalSymlinks(filepath.Clean(tmp))
	if err != nil {
		t.Fatal(err)
	}
	if tmpReal != real {
		t.Fatalf("expected chdir into workspace:\ngot %s\nexp %s", real, tmpReal)
	}
	if _, err := os.Stat(filepath.Join(tmp, "github-markdown.css")); err != nil {
		t.Fatalf("style not copied: %v", err)
	}
}

func TestRenderFileWritesShellAndBody(t *testing.T) {
	tmp, err := TempWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	source := []byte("# hi\n\nbody\n")
	md := goldmark.New()
	doc := md.Parser().Parse(text.NewReader(source))
	if err := RenderFile("out.html", "Out & <Title>", md, source, doc); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(tmp, "out.html"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	if !strings.Contains(s, "<title>Out &amp; &lt;Title&gt;</title>") {
		t.Fatalf("missing escaped title:\n%s", s)
	}
	if !strings.Contains(s, "markdown-body") {
		t.Fatalf("missing body class:\n%s", s)
	}
	if strings.Count(s, "</body>") != 2 {
		t.Fatalf("expected the known double-close rendering quirk, got:\n%s", s)
	}
	if !strings.Contains(s, "body") {
		t.Fatalf("rendered markdown body missing:\n%s", s)
	}
}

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
			t.Fatalf("%s does not byte-match style embed", pair.name)
		}
	}
}

func TestRenderFileClientShell(t *testing.T) {
	tmp, err := TempWorkspace()
	t.Cleanup(func() { _ = os.Chdir("/") })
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
		`data-color-mode="auto"`,
		`<script defer src="` + BundleRef,
		"prefers-color-scheme: dark",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("client shell missing %q:\n%s", want, html)
		}
	}
}

func TestPageTitle(t *testing.T) {
	cases := []struct {
		name string
		base string
		run  string
		want string
	}{
		{name: "run title", base: "bob", run: "some title", want: "bob [some title]"},
		{name: "empty run title", base: "bob", run: "", want: "bob"},
		{name: "issue page", base: "Issue 1", run: "dev Issues", want: "Issue 1 [dev Issues]"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := PageTitle(test.base, test.run); got != test.want {
				t.Fatalf("unexpected page title:\ngot  %q\nexp  %q", got, test.want)
			}
		})
	}
}
