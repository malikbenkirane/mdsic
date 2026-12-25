package transformers

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malikbenkirane/mdsic/internal/mermaid"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

func chdirTemp(t *testing.T) {
	t.Helper()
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
}

func writeShim(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	script := []byte(`#!/bin/sh
tmp=$(mktemp)
cat > "$tmp"
if grep -q FAIL "$tmp"; then
	printf 'mermaid: parse error near line 2\n' >&2
	exit 1
fi
printf '<svg xmlns="x"/>\n'
`)
	if err := os.WriteFile(dir+"/mmdc", script, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func convert(t *testing.T, src string) string {
	t.Helper()
	writeShim(t)
	chdirTemp(t)

	md := goldmark.New(goldmark.WithRendererOptions(
		renderer.WithNodeRenderers(util.PrioritizedValue{
			Value: CodeLiteralRenderer{},
		}),
	), goldmark.WithParserOptions(
		parser.WithASTTransformers(util.PrioritizedValue{
			Value: &Mermaid{},
		}),
	))
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestClientModeSkipsCacheAndInlinesShell(t *testing.T) {
	t.Setenv("PATH", "/nonexistent")
	chdirTemp(t)
	saved := Client
	Client = true
	t.Cleanup(func() { Client = saved })
	boom := func() (*mermaid.Cache, error) {
		t.Fatal("client mode must not touch the cache")
		return nil, nil
	}
	savedCache := defaultCacheFn
	defaultCacheFn = boom
	t.Cleanup(func() { defaultCacheFn = savedCache })

	source := "```mermaid\ngraph TD\nA-->B\n```\n"
	got := convertClient(t, source)
	want := "<div class=\"mermaid\">graph TD\nA--&gt;B</div>\n"
	if !strings.Contains(got, want) {
		t.Fatalf("client output:\n%s\nwant line:\n%s", got, want)
	}
}

func TestClientModeSurvivesWithNoMmdc(t *testing.T) {
	// the whole point: broken PATH must not run the pre-flight or spawn
	// mmdc in client mode.
	t.Setenv("PATH", t.TempDir())
	chdirTemp(t)
	saved := Client
	Client = true
	t.Cleanup(func() { Client = saved })

	got := convertClient(t, "```mermaid\ngraph TD\nA-->B\n```\n")
	if !strings.Contains(got, "<div class=\"mermaid\">graph TD") {
		t.Fatalf("client shell missing despite missing mmdc: %q", got)
	}
}

func convertClient(t *testing.T, src string) string {
	t.Helper()
	chdirTemp(t)
	md := goldmark.New(goldmark.WithRendererOptions(
		renderer.WithNodeRenderers(util.PrioritizedValue{
			Value: MermaidDivRenderer{},
		}),
	), goldmark.WithParserOptions(
		parser.WithASTTransformers(util.PrioritizedValue{
			Value: &Mermaid{},
		}),
	))
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestMixedDiagamsRender(t *testing.T) {	html := convert(t, "before\n\n```mermaid\nFAIL: bad\n```\n\n```mermaid\ngraph TD; A-->B\n```\n\nafter\n")
	if !strings.Contains(html, "FAIL: bad") {
		t.Fatalf("failed fence dropped:\n%s", html)
	}
	if !strings.Contains(html, ".svg") {
		t.Fatalf("valid diagram missing SVG reference:\n%s", html)
	}
}

func TestFatalHookInjectable(t *testing.T) {
	var got []error
	saved := fatal
	fatal = func(errs []error) {
		got = append(got, errs...)
	}
	defer func() { fatal = saved }()

	in := []error{errors.New("rand: read"), errors.New("os: create")}
	fatal(in)

	if len(got) != len(in) {
		t.Fatalf("hook lost errors:\ngot %d\nexp %d", len(got), len(in))
	}
}

func TestFailureArtifactShape(t *testing.T) {
	html := convert(t, "```mermaid\nFAIL: bad\n```\n")

	margin := `<pre><code class="language-mermaid">1| FAIL: bad
</code></pre>
<pre><code class="language-text">mermaid: parse error near line 2
</code></pre>`
	if !strings.Contains(html, margin) {
		t.Fatalf("artifact missing or misplaced:\n%s", html)
	}
}

func TestArtifactAdjacencyAndPosition(t *testing.T) {
	html := convert(t, "before\n\n```mermaid\nFAIL: bad\n```\n\n```mermaid\ngraph TD; A-->B\n```\n\nafter\n")

	iArtifact := strings.Index(html, `class="language-text"`)
	iImage := strings.Index(html, ".svg")
	if iArtifact < 0 || iImage < 0 {
		t.Fatalf("missing artifact or image:\n%s", html)
	}
	if iArtifact > iImage {
		t.Fatalf("artifact not before the healthy diagram:\n%s", html)
	}
}

// Note: tests in this package never run with t.Parallel; IgnoreCache and
// defaultCacheFn are process-global hooks they mutate.

func withCache(t *testing.T) *mermaid.Cache {
	t.Helper()
	c := &mermaid.Cache{Dir: t.TempDir()}
	prev := defaultCacheFn
	defaultCacheFn = func() (*mermaid.Cache, error) { return c, nil }
	t.Cleanup(func() { defaultCacheFn = prev })
	return c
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

func parseDoc(t *testing.T, src []byte) (*ast.Document, text.Reader) {
	t.Helper()
	chdirTemp(t)
	doc := goldmark.New().Parser().Parse(text.NewReader(src))
	return doc.(*ast.Document), text.NewReader(src)
}

func TestRenderUsesHashNamesAndCache(t *testing.T) {
	c := withCache(t)
	count := writeCountingShim(t)
	src := []byte("```mermaid\ngraph TD; A-->B\n```\n")

	doc, reader := parseDoc(t, src)
	(&Mermaid{}).Transform(doc, reader, nil)

	matches, err := filepath.Glob("*.svg")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one workspace SVG, got %d", len(matches))
	}
	name := matches[0]
	if len(strings.TrimSuffix(name, ".svg")) != 64 {
		t.Fatalf("workspace SVG should be <64-hex>.svg, got %s", name)
	}
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "<svg") {
		t.Fatalf("workspace SVG is not the rendered diagram: %q", b)
	}

	cb, err := os.ReadFile(filepath.Join(c.Dir, name))
	if err != nil {
		t.Fatalf("cache miss into %s: %v", name, err)
	}
	if !strings.Contains(string(cb), "<svg") {
		t.Fatalf("cache entry is not the rendered diagram: %q", cb)
	}

	doc, reader = parseDoc(t, src)
	(&Mermaid{}).Transform(doc, reader, nil)
	if n := countLines(t, count); n != 1 {
		t.Fatalf("second identical render must be a cache hit, counter: %d", n)
	}

	matches, err = filepath.Glob("*.svg")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("second render must reuse the same file, got %d", len(matches))
	}
}

func TestRenderIgnoreCacheCompilesEveryTime(t *testing.T) {
	_ = withCache(t)
	count := writeCountingShim(t)
	prev := IgnoreCache
	IgnoreCache = true
	t.Cleanup(func() { IgnoreCache = prev })

	src := []byte("```mermaid\ngraph TD; A-->B\n```\n")
	for i := 0; i < 2; i++ {
		doc, reader := parseDoc(t, src)
		(&Mermaid{}).Transform(doc, reader, nil)
	}
	if n := countLines(t, count); n != 2 {
		t.Fatalf("ignore-cache must recompile, counter: %d", n)
	}
}

func TestCacheResolutionFailureIsFatal(t *testing.T) {
	prev := defaultCacheFn
	defaultCacheFn = func() (*mermaid.Cache, error) { return nil, errors.New("no cache root") }
	t.Cleanup(func() { defaultCacheFn = prev })

	var got []error
	prevFatal := fatal
	fatal = func(errs []error) {
		got = errs
	}
	t.Cleanup(func() { fatal = prevFatal })

	src := []byte("```mermaid\ngraph TD; A-->B\n```\n")
	doc, reader := parseDoc(t, src)

	(&Mermaid{}).Transform(doc, reader, nil)
	if got == nil {
		t.Fatal("cache resolution failure must be fatal infra, not per-block")
	}
	if !strings.Contains(fmt.Sprint(got), "no cache root") {
		t.Fatalf("fatal did not carry the resolution error: %v", got)
	}
}

func TestConcurrentRendersSameKey(t *testing.T) {
	_ = withCache(t)
	_ = writeCountingShim(t)

	src := []byte("```mermaid\ngraph TD; A-->B\n```\n")
	render := func(src []byte) (*ast.Document, text.Reader) {
		t.Helper()
		doc, reader := parseDoc(t, src)
		return doc, reader
	}
	_ = render

	done := make(chan struct{})
	var goroutineErr error
	renderedDoc, _ := parseDoc(t, src)
	go func() {
		defer close(done)
		doc, reader := parseDoc(t, src)
		func() {
			defer func() {
				if r := recover(); r != nil {
					goroutineErr = fmt.Errorf("panic: %v", r)
				}
			}()
			(&Mermaid{}).Transform(doc, reader, nil)
		}()
	}()
	(&Mermaid{}).Transform(renderedDoc, text.NewReader(src), nil)
	<-done
	if goroutineErr != nil {
		t.Fatal(goroutineErr)
	}

	matches, err := filepath.Glob("*.svg")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected exactly one sidecar, got %d", len(matches))
	}
	b, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "<svg") {
		t.Fatalf("final sidecar must be the whole SVG, got %q", b)
	}
}
