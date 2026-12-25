package transformers

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/malikbenkirane/mdsic/internal/mermaid"
	"github.com/schollz/progressbar/v3"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

type Mermaid struct {
	event chan event
	ready chan struct{}
	bar   *progressbar.ProgressBar

	cache *mermaid.Cache
}

// IgnoreCache skips cache lookup and store for the whole process; set from
// the binaries' --ignore-cache flag. Not goroutine-parallel safe; tests set
// it before rendering (never with t.Parallel).
var IgnoreCache bool

// Client switches the transformer into client-side mode: no cache, no
// mmdc, fenced mermaid blocks inline as escaped shells the bundle
// renders at view time. Set from the binaries' --mermaid flag.
// Shared process global like IgnoreCache; tests must not parallelize
// across it.
var Client = false

// UserCacheDir resolves the cache location; binaries may point it at their
// own seam so tests can inject directories.
var UserCacheDir = mermaid.UserDir

// defaultCacheFn resolves the process cache; injectable for tests.
var defaultCacheFn = func() (*mermaid.Cache, error) {
	dir, err := UserCacheDir()
	if err != nil {
		return nil, err
	}
	return &mermaid.Cache{Dir: dir}, nil
}

type event struct {
	changes []*change
	err     error
}

type change struct {
	action   int
	oldChild ast.Node
	newChild ast.Node
	parent   ast.Node
}

const (
	setNewChild = iota
	insertAfter
)

func (m *Mermaid) render(code []byte, prepare change) {
	key, svg, err := m.cache.CompileCached(code, IgnoreCache)
	if err != nil {
		var fail *mermaid.Failure
		if errors.As(err, &fail) {
			numbered := &codeLiteral{lang: "mermaid"}
			for i, line := range strings.Split(strings.TrimSuffix(string(code), "\n"), "\n") {
				numbered.lines = append(numbered.lines, fmt.Sprintf("%d| %s", i+1, line))
			}
			numbered.SetBlankPreviousLines(prepare.oldChild.HasBlankPreviousLines())

			logFence := &codeLiteral{lang: "text"}
			out := strings.Split(strings.TrimSuffix(string(fail.Output), "\n"), "\n")
			logFence.lines = append(logFence.lines, out...)
			logFence.SetBlankPreviousLines(true)

			m.event <- event{changes: []*change{
				{
					action:   insertAfter,
					parent:   prepare.parent,
					oldChild: prepare.oldChild,
					newChild: logFence,
				},
				{
					action:   setNewChild,
					parent:   prepare.parent,
					oldChild: prepare.oldChild,
					newChild: numbered,
				},
			}}
			return
		}
		m.event <- event{err: err}
		return
	}

	name := key + ".svg"
	f, err := os.Create(name)
	if err != nil {
		m.event <- event{err: err}
		return
	}

	_, err = f.Write(svg)
	if err != nil {
		m.event <- event{err: err}
		return
	}

	ln := ast.NewLink()
	ln.Destination = []byte(name)
	prepare.newChild = ast.NewImage(ln)
	prepare.newChild.SetAttributeString("style", "max-height: 500px; width: auto;")
	m.event <- event{changes: []*change{&prepare}}
}

func (m *Mermaid) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {

	if Client {
		m.transformClient(doc, reader)
		return
	}

	var wg sync.WaitGroup

	var changes []*change
	var mu sync.Mutex

	m.event = make(chan event, 1)
	m.ready = make(chan struct{})
	defer close(m.event)
	defer close(m.ready)

	cache, cErr := defaultCacheFn()
	if cErr != nil {
		fatal([]error{cErr})
		return
	}
	m.cache = cache

	var count, done, errCount, infraCount int
	var infraErrs []error

	wg.Go(func() {
		_, ok := <-m.ready
		if !ok {
			return
		}
		for {
			event, ok := <-m.event
			if !ok {
				return
			}

			if event.err != nil {
				var fail *mermaid.Failure
				if errors.As(event.err, &fail) {
					errCount++
				} else {
					mu.Lock()
					infraErrs = append(infraErrs, event.err)
					mu.Unlock()
					infraCount++
				}
				_ = m.bar.Add(1)
			} else if len(event.changes) > 0 {
				mu.Lock()
				changes = append(changes, event.changes...)
				mu.Unlock()
				for _, c := range event.changes {
					if c.action == insertAfter {
						errCount++
						break
					}
					if c.action == setNewChild {
						if _, isLiteral := c.newChild.(*codeLiteral); !isLiteral {
							done++
							break
						}
					}
				}
				_ = m.bar.Add(1)
			}

			if done+errCount+infraCount == count {
				if errCount+infraCount > 0 {
					m.bar.Describe(fmt.Sprintf("mermaiding done (%d errors)", errCount+infraCount))
				} else {
					m.bar.Describe("mermaiding done")
				}
				return
			}
		}
	})

	err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.FencedCodeBlock:
			if string(n.Language(reader.Source())) != "mermaid" {
				return ast.WalkContinue, nil
			}
			wg.Go(func() {
				m.render(n.Lines().Value(reader.Source()),
					change{
						parent:   n.Parent(),
						oldChild: n,
					})
			})
			count++
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	if count > 0 {
		m.bar = progressbar.New(count)
		m.bar.Describe("mermaiding...")
		m.ready <- struct{}{}
		wg.Wait()
	}

	for _, change := range changes {
		switch change.action {
		case insertAfter:
			change.parent.InsertAfter(change.parent, change.oldChild, change.newChild)
		default:
			change.parent.ReplaceChild(change.parent, change.oldChild, change.newChild)
		}
	}

	if len(infraErrs) > 0 {
		fatal(infraErrs)
	}

}

// transformClient replaces every fenced mermaid block with an escaped
// div shell. No cache, no goroutines, no progress bar: the render work
// happens in the browser at view time. Mutations still apply after the
// walk completes — mutating the AST mid-walk is unsafe.
func (m *Mermaid) transformClient(doc *ast.Document, reader text.Reader) {
	var changes []*change
	err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.FencedCodeBlock:
			if string(n.Language(reader.Source())) != "mermaid" {
				return ast.WalkContinue, nil
			}
			shell := newMermaidDiv(n, reader)
			if n.HasBlankPreviousLines() {
				shell.SetBlankPreviousLines(true)
			}
			changes = append(changes, &change{
				action:   setNewChild,
				parent:   n.Parent(),
				oldChild: n,
				newChild: shell,
			})
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	for _, c := range changes {
		switch c.action {
		case insertAfter:
			c.parent.InsertAfter(c.parent, c.oldChild, c.newChild)
		default:
			c.parent.ReplaceChild(c.parent, c.oldChild, c.newChild)
		}
	}
}

var fatal = func(errs []error) {
	for _, err := range errs {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(1)
}
