package markdown

import (
	"bytes"
	"strings"
	"testing"

	"github.com/malikbenkirane/mdsic/internal/transformers"
	"github.com/yuin/goldmark/text"
)

func TestClientShellRenderedThroughPublicCtor(t *testing.T) {
	saved := transformers.Client
	t.Cleanup(func() { transformers.Client = saved })
	transformers.Client = true

	source := []byte("```mermaid\ngraph TD\nA-->B\n```\n")
	md := New()
	doc := md.Parser().Parse(text.NewReader(source))
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, source, doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "<div class=\"mermaid\">graph TD") {
		t.Fatalf("client shell missing from public ctor output: %q", buf.String())
	}
}

func TestNewRendersWithTocAndAutoid(t *testing.T) {
	source := []byte("# Alpha\n\nsome [link](http://x)\n")
	md := New()
	doc := md.Parser().Parse(text.NewReader(source))
	var b strings.Builder
	if err := md.Renderer().Render(&b, source, doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `id="alpha"`) {
		t.Fatalf("auto heading id missing:\n%s", b.String())
	}
	if !strings.Contains(b.String(), `href="http://x"`) {
		t.Fatalf("linkify extension missing:\n%s", b.String())
	}
}
