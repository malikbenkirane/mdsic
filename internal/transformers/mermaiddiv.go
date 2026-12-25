package transformers

import (
	"html"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var mermaidDivKind = ast.NewNodeKind("MermaidDiv")

// mermaidDiv carries an escaped-source shell into the renderer. It is
// only produced in client mode; static mode never sees it, which keeps
// static output byte-identical. The raw fence text rides in `source`
// (goldmark line segments resolve against the render-time buffer, so
// the source cannot live in Lines()); text is escaped with
// html.EscapeString so the browser's textContent decode round-trips
// it.
type mermaidDiv struct {
	ast.BaseBlock
	source []byte
}

func newMermaidDiv(fence *ast.FencedCodeBlock, reader text.Reader) *mermaidDiv {
	return &mermaidDiv{source: fence.Lines().Value(reader.Source())}
}

func (n *mermaidDiv) Kind() ast.NodeKind { return mermaidDivKind }

func (n *mermaidDiv) IsRaw() bool { return true }

func (n *mermaidDiv) Dump(source []byte, level int) {}

// MermaidDivRenderer writes the escaped <div class="mermaid"> shell the
// client bundle reads at view time.
type MermaidDivRenderer struct{}

type mermaidDivRenderer = MermaidDivRenderer

func (MermaidDivRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(mermaidDivKind, renderMermaidDiv)
}

func renderMermaidDiv(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	raw := node.(*mermaidDiv).source
	joined := strings.TrimSuffix(string(raw), "\n")
	_, err := w.WriteString("<div class=\"mermaid\">" + html.EscapeString(joined) + "</div>\n")
	if err != nil {
		return ast.WalkStop, err
	}
	return ast.WalkContinue, nil
}
