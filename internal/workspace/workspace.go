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
// PageTitle composes an indexed page's title from its base name and the
// run title. An empty run title keeps the plain base: brackets without
// content read as malformed, and the result matches the pre-change title.
func PageTitle(base, runTitle string) string {
	if runTitle == "" {
		return base
	}
	return base + " [" + runTitle + "]"
}
