package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/malikbenkirane/mdsic/internal/issues"
	"github.com/malikbenkirane/mdsic/internal/markdown"
	"github.com/malikbenkirane/mdsic/internal/mermaid"
	"github.com/malikbenkirane/mdsic/internal/transformers"
	"github.com/malikbenkirane/mdsic/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/yuin/goldmark/text"
)

var (
	vcs               string
	issuesIgnoreCache bool
	issuesPruneCache  bool
	issuesMermaidMode = "client"
	cacheDirFn        = mermaid.UserDir
)

// build renders every issue page flat in the workspace (NN.md ->
// NN.html regardless of open/closed side), writes the landing page,
// and hands the workspace directory plus page path to `show`.
// rootPath is the repo root; cwd may have changed to the workspace by
// the time show runs, so sources are read via their absolute paths.
func build(rootPath string, titleArgs []string, show func(page string) error) (string, error) {
	original, err := os.Getwd()
	if err != nil {
		return "", err
	}

	open, closed, err := issues.List(rootPath)
	if err != nil {
		return "", err
	}

	title := defaultTitle(rootPath)
	if len(titleArgs) > 0 {
		title = strings.Join(titleArgs, " ")
	}

	tmp, err := workspace.TempWorkspace()
	if err != nil {
		return "", err
	}

	ix := issues.NewIndex(open, closed)
	var warns []issues.Warning

	for _, rows := range [][]issues.Row{open, closed} {
		for _, row := range rows {
			srcPath := filepath.Join(original, "docs", "issues", row.Base)
			if row.Side == "closed" {
				srcPath = filepath.Join(original, "docs", "issues", "closed", row.Base)
			}
			source, err := os.ReadFile(srcPath)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				continue
			}

			md := markdown.NewIssues(ix, row.Base, &warns)
			doc := md.Parser().Parse(text.NewReader(source))
			name := fmt.Sprintf("%d.html", row.Number)
			pageTitle := issuePageTitle(row.Number, title)
			if transformers.Client {
				if err := workspace.RenderFileClient(name, pageTitle, md, source, doc); err != nil {
					fmt.Fprintln(os.Stderr, err)
					continue
				}
			} else if err := workspace.RenderFile(name, pageTitle, md, source, doc); err != nil {
				fmt.Fprintln(os.Stderr, err)
				continue
			}
			setHead(open, closed, row.Number, markdown.DocTitle(source))
		}
	}

	page := filepath.Join(tmp, "index.html")
	if err := os.Chdir(tmp); err != nil {
		return tmp, err
	}
	if err := writeIssuesIndex(title, open, closed, warns); err != nil {
		return tmp, err
	}
	if show != nil {
		if err := show(page); err != nil {
			return tmp, err
		}
	}
	return tmp, nil
}

func setHead(open, closed []issues.Row, number int, head string) {
	for i := range open {
		if open[i].Number == number {
			open[i].Head = head
		}
	}
	for i := range closed {
		if closed[i].Number == number {
			closed[i].Head = head
		}
	}
}

// issuePageTitle composes a per-issue browser-tab title: the run title
// first, then the issue number. An empty run title drops the brackets
// entirely rather than leaving "[] Issue N" residue. A trailing
// " Issues" is dropped from the run title here so the default
// `parent/repo Issues` form reads as [parent/repo]; other titles pass
// through verbatim.
func issuePageTitle(number int, runTitle string) string {
	runTitle = strings.TrimSuffix(runTitle, " Issues")
	if runTitle == "" {
		return fmt.Sprintf("Issue %d", number)
	}
	return fmt.Sprintf("[%s] Issue %d", runTitle, number)
}

// defaultTitle: path/to/repo -> "to/repo Issues" (last two components).
func defaultTitle(rootPath string) string {
	return filepath.Base(filepath.Dir(rootPath)) + "/" + filepath.Base(rootPath) + " Issues"
}

// issuesMermaidPipeline validates the --mermaid enum at the flag layer.
type issuesMermaidPipeline struct{ s *string }

func (m issuesMermaidPipeline) String() string {
	if *m.s == "" {
		return "client"
	}
	return *m.s
}
func (m issuesMermaidPipeline) Type() string { return "pipeline" }
func (m issuesMermaidPipeline) Set(v string) error {
	if v != "client" && v != "static" {
		return fmt.Errorf("invalid argument %q: allowed values are client, static", v)
	}
	*m.s = v
	return nil
}

func newCmd() *cobra.Command {	cmd := &cobra.Command{
		Use:  "mdsic-issues [Title]",
		Long: "Render docs/issues and docs/issues/closed into one GitHub-styled landing page with flat per-issue pages.",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if issuesPruneCache {
				dir, err := cacheDirFn()
				if err != nil {
					return err
				}
				n, size, err := mermaid.Prune(dir)
				if err != nil {
					return err
				}
				fmt.Printf("removed %d cache entries (%d bytes)\n", n, size)
				return nil
			}
			transformers.Client = issuesMermaidMode == "client"
			transformers.IgnoreCache = issuesIgnoreCache
			transformers.UserCacheDir = cacheDirFn

			rootPath, err := issues.FindRepo(vcs)
			if err != nil {
				return err
			}
			if _, err := os.Stat(filepath.Join(rootPath, "docs", "issues")); err != nil {
				return fmt.Errorf("issues: docs/issues missing under %s", rootPath)
			}
			_, err = build(rootPath, args, openPage)
			return err
		},
	}
	cmd.Flags().StringVar(&vcs, "vcs", "auto", "repo marker preference: auto (jj first, then git), jj, git")
	cmd.Flags().Var(issuesMermaidPipeline{&issuesMermaidMode}, "mermaid", "mermaid pipeline: client (default, in-browser) | static (frozen mmdc pipeline)")
	_ = cmd.RegisterFlagCompletionFunc("mermaid", cobra.FixedCompletions([]string{"client", "static"}, cobra.ShellCompDirectiveNoFileComp))
	cmd.Flags().BoolVar(&issuesIgnoreCache, "ignore-cache", false, "render without reading or writing the mermaid SVG cache")
	cmd.Flags().BoolVar(&issuesPruneCache, "prune-cache", false, "delete all cached mermaid SVGs, print what was freed, then exit")
	return cmd
}

func main() {
	if err := newCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

// openPage launches the rendered page unless MDSIC_NO_OPEN is set in the
// environment; tests and browser-less runs use it to skip the open call.
var openPage = func(path string) error {
	if os.Getenv("MDSIC_NO_OPEN") != "" {
		return nil
	}
	return exec.Command("open", path).Run()
}
