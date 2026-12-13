package issues_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/malikbenkirane/mdsic/internal/issues"
	"github.com/malikbenkirane/mdsic/internal/markdown"
	"github.com/yuin/goldmark/text"
)

func renderIssues(t *testing.T, ix *issues.Index, src string) (string, []issues.Warning) {
	t.Helper()
	var warns []issues.Warning
	md := markdown.NewIssues(ix, "9.md", &warns)
	doc := md.Parser().Parse(text.NewReader([]byte(src)))
	var b bytes.Buffer
	if err := md.Renderer().Render(&b, []byte(src), doc); err != nil {
		t.Fatal(err)
	}
	return b.String(), warns
}

func TestRewrites(t *testing.T) {
	ix := issues.NewIndex([]issues.Row{{Number: 21}, {Number: 8}, {Number: 43}}, nil)

	t.Run("hash ref in prose", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "fixes #21 now\n")
		if !strings.Contains(out, `<a href="21.html">#21</a>`) {
			t.Fatalf("hash ref not linked:\n%s", out)
		}
	})

	t.Run("code fence skipped, code span rewritten", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "```\nsee #21 raw\n```\n\nref `43.md` inline\n")
		if strings.Contains(out, `<a href="21.html">`) {
			t.Fatalf("fenced code was rewritten:\n%s", out)
		}
		if strings.Contains(out, "<code>21") {
			t.Fatalf("hash inside code span unexpectedly rewritten:\n%s", out)
		}
		if !strings.Contains(out, fmt.Sprintf("<code>%s", "43")) && !strings.Contains(out, `href="43.html"`) {
			t.Fatalf("code span path not linked:\n%s", out)
		}
	})

	t.Run("link destination with directory part", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "[8](closed/8.md) and [epic](21.md)\n")
		if !strings.Contains(out, `<a href="8.html">8</a>`) {
			t.Fatalf("dir dest not rewritten:\n%s", out)
		}
		if !strings.Contains(out, `<a href="21.html">epic</a>`) {
			t.Fatalf("epic label link not rewritten:\n%s", out)
		}
	})

	t.Run("unresolvable flows to warnings", func(t *testing.T) {
		out, warns := renderIssues(t, ix, "see #44 and [9](9.md)\n")
		if !strings.Contains(out, "9.md") {
			t.Fatalf("unresolvable references must stay intact:\n%s", out)
		}
		if len(warns) != 2 {
			t.Fatalf("expected 2 warnings, got %v", warns)
		}
		for _, w := range warns {
			if w.Source != "9.md" || (w.Ref != "#44" && w.Ref != "9.md") {
				t.Fatalf("bad warning: %+v", w)
			}
		}
	})

	t.Run("prose issue phrase", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "we address issue 8 here (not issue 44)\n")
		if !strings.Contains(out, `href="8.html"`) {
			t.Fatalf("issue phrase not linkified:\n%s", out)
		}
	})

	t.Run("full path in prose", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "see docs/issues/closed/21.md fully\n")
		if !strings.Contains(out, `href="21.html"`) {
			t.Fatalf("path not linkified:\n%s", out)
		}
	})
}

func TestFragmentedTextRuns(t *testing.T) {
	ix := issues.NewIndex([]issues.Row{{Number: 2}, {Number: 8}}, nil)

	t.Run("trailing period, match at end of node", func(t *testing.T) {
		out, warns := renderIssues(t, ix, "see issue 8.\n")
		if !strings.Contains(out, `<a href="8.html">issue 8</a>.`) {
			t.Fatalf("fragmented prose ref not linked:\n%s", out)
		}
		if len(warns) != 0 {
			t.Fatalf("unexpected warnings: %v", warns)
		}
	})

	t.Run("fragmented around inline markup, karen corpus shape", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "([mint-at-betty], detailed in issue 2).\n")
		if !strings.Contains(out, `<a href="2.html">issue 2</a>`) {
			t.Fatalf("fragmented karen-shape ref not linked:\n%s", out)
		}
	})

	t.Run("unresolvable ref still warns when fragmented", func(t *testing.T) {
		_, warns := renderIssues(t, ix, "see issue 9 currently, and later.\n")
		if len(warns) != 1 || warns[0] != (issues.Warning{Source: "9.md", Ref: "9"}) {
			t.Fatalf("fragmented miss away from matching node must still warn, got: %v", warns)
		}
	})
}

func TestFragmentationBoundaries(t *testing.T) {
	ix := issues.NewIndex([]issues.Row{{Number: 8}}, nil)

	t.Run("emphasis breaks a single issue phrase", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "only *issue 8* matters\n")
		if strings.Count(out, `<a href="8.html">`) != 1 {
			t.Fatalf("emphasis-wrapped phrase not linked exactly once:\n%s", out)
		}
	})

	t.Run("hard break stops the merged run", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "ref issue 8\\\nmore prose\n")
		if !strings.Contains(out, `<a href="8.html">issue 8</a>`) {
			t.Fatalf("hard-break split ref not linked:\n%s", out)
		}
		if !strings.Contains(out, "<br />") && !strings.Contains(out, "<br>") {
			t.Fatalf("hard break lost by rewrite:\n%s", out)
		}
	})

	t.Run("autolink sibling does not swallow prose", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "see http://example.com and issue 8.\n")
		if !strings.Contains(out, `<a href="8.html">issue 8</a>`) {
			t.Fatalf("prose after autolink sibling not linked:\n%s", out)
		}
	})

	t.Run("code span sibling unaffected", func(t *testing.T) {
		out, _ := renderIssues(t, ix, "path `8.md` then issue 8.\n")
		if strings.Count(out, `href="8.html"`) != 2 {
			t.Fatalf("code span sibling run disturbed:\n%s", out)
		}
	})
}
