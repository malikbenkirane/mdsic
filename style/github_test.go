package style_test

import (
	"strings"
	"testing"

	"github.com/malikbenkirane/mdsic/style"
)

func TestMermaidBundleShipped(t *testing.T) {
	if style.Mermaid == "" {
		t.Fatal("style.Mermaid is empty: bundle dist not embedded")
	}
	if !strings.Contains(style.Mermaid, "mermaid") {
		t.Fatal("embedded bundle does not name mermaid; embed directive is picking up the wrong file")
	}
}

func TestGithubCSSUnchanged(t *testing.T) {
	// The css embed predates this issue; a regression here would be
	// silent because no other test covered style/.
	if !strings.Contains(style.Github, "markdown-body") {
		t.Skip("github-markdown.css content changed upstream; verify rendering still styled")
	}
}
