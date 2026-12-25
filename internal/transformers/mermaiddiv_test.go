package transformers

import (
	"bytes"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

func TestMermaidDivRenderer(t *testing.T) {
	node := &mermaidDiv{source: []byte("graph TD\nA < B")}
	md := goldmark.New(
		goldmark.WithRendererOptions(
			renderer.WithNodeRenderers(util.PrioritizedValue{
				Value: mermaidDivRenderer{},
			}),
		),
	)
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, []byte(""), node); err != nil {
		t.Fatal(err)
	}
	want := "<div class=\"mermaid\">graph TD\nA &lt; B</div>\n"
	if buf.String() != want {
		t.Fatalf("got %q, want %q", buf.String(), want)
	}
}
