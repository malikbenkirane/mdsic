package workspace

import (
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/malikbenkirane/mdsic/style"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
)

const (
	StyleRef          = "github-markdown.css"
	BundleRef         = "mermaid-bundle-12.3.0.js"
	PaddingHorizontal = "6.47rem"
	PaddingVertical   = "4rem"
)

// TempWorkspace creates a fresh temp dir, prints its path to stderr,
// copies the embedded github-style sheet into it, and chdirs into it.
// Both binaries must call this BEFORE parsing any document so that
// mermaid-generated sidecar files (svg) land in the workspace.
func TempWorkspace() (string, error) {
	tmp, err := os.MkdirTemp("", "")
	if err != nil {
		return "", err
	}

	fmt.Fprintln(os.Stderr, tmp)

	if err := CopyStyle(tmp); err != nil {
		return "", err
	}

	if err := os.Chdir(tmp); err != nil {
		return "", err
	}

	return tmp, nil
}

func CopyStyle(to string) (err error) {
	pairs := []struct{ name, content string }{
		{StyleRef, style.Github},
		{BundleRef, style.Mermaid},
	}
	for _, pair := range pairs {
		dst, err := os.Create(filepath.Join(to, pair.name))
		if err != nil {
			return err
		}
		if _, err = io.Copy(dst, strings.NewReader(pair.content)); err != nil {
			return errors.Join(err, dst.Close())
		}
		if err = dst.Close(); err != nil {
			return err
		}
	}
	return nil
}

// RenderFile renders a parsed markdown document into `to` using the
// shared GitHub-styled shell. The double `</body></html>` writing is a
// long-standing rendering quirk; keep it.
func RenderFile(to, title string, md goldmark.Markdown, source []byte, doc ast.Node) (err error) {
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, f.Close())
	}()

	if _, err = f.WriteString(fmt.Sprintf(`<!doctype html>
<html>
	<head>
		<title>%[4]s</title>
		<link rel="stylesheet" href="%[1]s">
		<style>
			body {
				padding-left: %[2]s;
				padding-right: %[2]s;
				padding-top: %[3]s;
				padding-bottom: %[3]s;
			}
		</style>
	</head>
	<body class="markdown-body">`,
		StyleRef, PaddingHorizontal, PaddingVertical, html.EscapeString(title),
	)); err != nil {
		return err
	}

	if _, err = f.WriteString(`
	</body>
</html>`); err != nil {
		return err
	}

	if err := md.Renderer().Render(f, source, doc); err != nil {
		return err
	}

	_, err = f.WriteString("</body></html>")
	return err
}
// RenderFileClient renders with the issue-39 client shell: color-mode
// plumbed on <html>, the mermaid bundle script tag, and minimal
// Primer light/dark variables. Kept separate so RenderFile's bytes
// stay exactly today's (the --mermaid=static byte-stability ground
// rule). The double `</body></html>` quirk shape from RenderFile is
// preserved: write `</body></html>` before the body, and once more
// after it.
func RenderFileClient(to, title string, md goldmark.Markdown, source []byte, doc ast.Node) (err error) {
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, f.Close())
	}()

	if _, err = f.WriteString(fmt.Sprintf(`<!doctype html>
<html data-color-mode="auto">
	<head>
		<title>%[4]s</title>
		<link rel="stylesheet" href="%[1]s">
		<script defer src="%[5]s"></script>
		<style>
%[6]s
			body {
				padding-left: %[2]s;
				padding-right: %[2]s;
				padding-top: %[3]s;
				padding-bottom: %[3]s;
			}
		</style>
	</head>
	<body class="markdown-body">`,
		StyleRef, PaddingHorizontal, PaddingVertical, html.EscapeString(title),
		BundleRef, PrimerVariables,
	)); err != nil {
		return err
	}

	if _, err = f.WriteString("\n</body>\n</html>"); err != nil {
		return err
	}

	if err := md.Renderer().Render(f, source, doc); err != nil {
		return err
	}

	_, err = f.WriteString("</body></html>")
	return err
}

// PrimerVariables is the hand-minimalized GitHub Primer token pair the
// client diagrams' shell consumes. Curated, not byte-copied from
// viewscreen (see docs/issues/39.md, Theme): the acceptance gate is
// "palette matches", and upstream drift proof beats parity bytes here.
const PrimerVariables = `
			:root {
				color-scheme: light;
			}
			[data-color-mode='auto'] {
				@media (prefers-color-scheme: dark) {
					& {
						color-scheme: dark;
					}
				}
			}
			@media (prefers-color-scheme: dark) {
				[data-color-mode=auto] {
					color-scheme: dark;
				}
			}
			.markdown-body {
				--color-canvas-default: #ffffff;
				--color-fg-default: #1f2328;
				--color-border-default: #d0d7de;
				--color-accent-fg: #0969da;
			}
			[data-color-mode=dark] .markdown-body {
				--color-canvas-default: #0d1117;
				--color-fg-default: #e6edf3;
				--color-border-default: #30363d;
				--color-accent-fg: #2f81f7;
			}
			@media (prefers-color-scheme: dark) {
				[data-color-mode=auto] .markdown-body {
					--color-canvas-default: #0d1117;
					--color-fg-default: #e6edf3;
					--color-border-default: #30363d;
					--color-accent-fg: #2f81f7;
				}
			}
			.mermaid {
				display: flex;
				align-items: center;
				justify-content: center;
				background: var(--color-canvas-default);
			}
			.mermaid a {
				color: var(--color-accent-fg);
			}
			.mermaid svg a,
			.mermaid svg a span,
			.mermaid svg a text {
				/* svg anchors paint with fill, not color, and mermaid's
				   own id-scoped rules set fill:#333; only !important
				   wins there. Scoped under .mermaid so nothing else is
				   affected. */
				color: var(--color-accent-fg) !important;
				fill: var(--color-accent-fg) !important;
			}
			.mermaid :focus-visible {
				outline: 2px solid var(--color-accent-fg);
			}`

// PageTitle composes an indexed page's title from its base name and the
// run title. An empty run title keeps the plain base: brackets without
// content read as malformed, and the result matches the pre-change title.
func PageTitle(base, runTitle string) string {
	if runTitle == "" {
		return base
	}
	return base + " [" + runTitle + "]"
}
