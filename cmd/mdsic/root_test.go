package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malikbenkirane/mdsic/internal/markdown"
	"github.com/malikbenkirane/mdsic/internal/transformers"
)

func TestHasMermaid(t *testing.T) {
	for _, test := range []struct {
		name string
		doc  string
		want bool
	}{
		{name: "fence", doc: "x\n\n```mermaid\ngraph TD\n```\n", want: true},
		{name: "tilde fence does not count", doc: "~~~mermaid\ngraph TD\n~~~\n", want: false},
		{name: "no mermaid", doc: "# hi\n\nbody\n", want: false},
		{name: "inline mention", doc: "use ```mermaid fences\n", want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := hasMermaid([]byte(test.doc)); got != test.want {
				t.Fatalf("hasMermaid:\ngot %v\nexp %v", got, test.want)
			}
		})
	}
}

func TestGateBehaviors(t *testing.T) {
	dir := t.TempDir()

	t.Run("missing mmdc errors", func(t *testing.T) {
		t.Setenv("PATH", dir)
		err := checkMmdc([]byte("```mermaid\ngraph TD\n```\n"))
		if err == nil {
			t.Fatal("expected error with mmdc missing")
		}
		if !strings.Contains(err.Error(), "mmdc") {
			t.Fatalf("error must mention mmdc:\n%v", err)
		}
	})

	t.Run("shim present passes", func(t *testing.T) {
		shim := filepath.Join(dir, "mmdc")
		if err := os.WriteFile(shim, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir)
		if err := checkMmdc([]byte("```mermaid\ngraph TD\n```\n")); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("no mermaid skips the gate", func(t *testing.T) {
		t.Setenv("PATH", dir)
		if err := checkMmdc([]byte("# hi\n\nbody\n")); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestDocTitle(t *testing.T) {
	for _, test := range []struct {
		name string
		doc  string
		want string
	}{
		{name: "leading h1", doc: "# Hello World\n\nbody\n", want: "Hello World"},
		{name: "inline markup", doc: "# *Bold*, `code` and [link](http://x)\n", want: "Bold, code and link"},
		{name: "entity", doc: "# Q &amp; A\n", want: "Q & A"},
		{name: "escaped punctuation", doc: "# A \\* B\n", want: "A * B"},
		{name: "h2 first", doc: "## Not a title\n", want: ""},
		{name: "paragraph first", doc: "intro\n\n# Later\n", want: ""},
		{name: "empty", doc: "", want: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := markdown.DocTitle([]byte(test.doc)); got != test.want {
				t.Fatalf("unexpected title:\ngot %q\nexp %q", got, test.want)
			}
		})
	}
}

func resetMermaidMode(t *testing.T) {
	t.Helper()
	prevMode := mermaidMode
	mermaidMode = "client"
	transformers.Client = false
	t.Cleanup(func() {
		mermaidMode = prevMode
		transformers.Client = false
	})
}

func TestMermaidFlagDefaultsClient(t *testing.T) {
	resetMermaidMode(t)
	t.Setenv("MDSIC_NO_OPEN", "1")
	stdin = os.Stdin
	cmd := newCmd()
	cmd.SetArgs([]string{})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !transformers.Client {
		t.Fatal("default must be client mode; transformers.Client stayed false")
	}
}

func TestMermaidFlagStaticSwitchesMode(t *testing.T) {
	resetMermaidMode(t)
	t.Setenv("MDSIC_NO_OPEN", "1")
	stdin = os.Stdin
	cmd := newCmd()
	cmd.SetArgs([]string{"--mermaid=static"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if transformers.Client {
		t.Fatal("--mermaid=static must clear transformers.Client")
	}
}

func TestMermaidFlagRejectsUnknownValue(t *testing.T) {
	resetMermaidMode(t)
	cmd := newCmd()
	cmd.SetArgs([]string{"--mermaid=sandbox"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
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

func TestWriteIndex(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Fatal(err)
		}
	})

	files := []indexedFile{
		{name: "1.md", title: "First & <Best>"},
		{name: "13.md"},
		{name: "my file.md", title: "Spaced"},
	}
	if err := writeIndex("My & Index", files); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}

	want := `<!doctype html>
<html>
	<head>
		<title>My &amp; Index</title>
		<link rel="stylesheet" href="github-markdown.css">
		<style>
			body {
				padding-left: 6.47rem;
				padding-right: 6.47rem;
				padding-top: 4rem;
				padding-bottom: 4rem;
			}
			.file-title {
				color: #656d76;
				font-weight: normal;
				margin-left: 0.5rem;
			}
		</style>
	</head>
	<body class="markdown-body">
		<h1>My &amp; Index</h1>
		<ul>
			<li><a href="1.html">1.md</a> <span class="file-title">First &amp; &lt;Best&gt;</span></li>
			<li><a href="13.html">13.md</a></li>
			<li><a href="my%20file.html">my file.md</a> <span class="file-title">Spaced</span></li>
		</ul>
	</body>
</html>`
	if string(got) != want {
		t.Fatalf("unexpected index:\ngot:\n%s\nexp:\n%s", got, want)
	}
}

func TestRunDirPageTitles(t *testing.T) {
	writeCountingShim(t)
	t.Setenv("MDSIC_NO_OPEN", "1")

	run := func(t *testing.T, title string) string {
		t.Helper()
		if err := os.Chdir(t.TempDir()); err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{
			"bob.md": "# Bob doc\n\nbody\n",
			"fap.md": "# Fap doc\n\nbody\n",
		} {
			if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var opened string
		prev := openPage
		openPage = func(p string) error { opened = p; return nil }
		t.Cleanup(func() { openPage = prev })
		if err := runDir(title); err != nil {
			t.Fatalf("runDir(%q): %v", title, err)
		}
		return filepath.Dir(opened)
	}

	tmp := run(t, "some title")
	for base, want := range map[string]string{
		"bob": "<title>bob [some title]</title>",
		"fap": "<title>fap [some title]</title>",
	} {
		page, err := os.ReadFile(filepath.Join(tmp, base+".html"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(page), want) {
			t.Fatalf("unexpected page title in %s:\n%s", base+".html", page)
		}
	}
}

func TestRunDirEmptyTitleFallsBack(t *testing.T) {
	writeCountingShim(t)
	t.Setenv("MDSIC_NO_OPEN", "1")

	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("bob.md", []byte("# Bob doc\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var opened string
	prev := openPage
	openPage = func(p string) error { opened = p; return nil }
	t.Cleanup(func() { openPage = prev })

	if err := runDir(""); err != nil {
		t.Fatal(err)
	}

	page, err := os.ReadFile(filepath.Join(filepath.Dir(opened), "bob.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "<title>bob</title>") {
		t.Fatalf("unexpected bare-base fallback:\n%s", page)
	}
}
